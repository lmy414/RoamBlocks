package main

// 定时计划（#135）：统一一次性与周期计划的本地模拟模型。
//
// 只使用本地模拟时钟 ScheduleStore.Now，不启动系统定时器，不执行真实任务、
// 不访问真实会话或文件。计划的新建、编辑、暂停、恢复、撤销、仅调整下一次、
// 取消和立即模拟执行都由用户的明确操作触发；模拟执行结果写入共享的
// Demo 会话消息（OriginMock），可在对应会话中读到。
//
// 持久化通过 #130 的 WorkspaceExtension 注册一次（Key "schedule"），只保存
// 模拟时间、计划、执行历史和撤销快照，不保存凭据或终端输入。重启恢复时不会
// 自动追加结果消息，也按安排标识去重，避免同一次安排重复执行或重复发消息。

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	scheduleLocalKey   = "schedule.store"
	scheduleExtKey     = "schedule"
	scheduleSchemaVer  = 1
	scheduleKindRepeat = "recurring"
	scheduleKindOnce   = "once"
	scheduleOutcomeOK  = "ok"
	scheduleOutcomeErr = "fail"
	scheduleStatusOK   = "ok"
	scheduleStatusErr  = "failed"
	scheduleResultOK   = "通过"
	scheduleResultErr  = "失败：模拟中断"
)

// SchedulePlan 是一项本地模拟计划。一次性计划没有 Cron，只在 NextAt 执行一次。
type SchedulePlan struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Owner      string    `json:"owner"` // "mio" | "eng"，只用于本地头像
	Kind       string    `json:"kind"`  // recurring | once
	Cron       string    `json:"cron,omitempty"`
	At         time.Time `json:"at,omitempty"`     // 一次性计划的设定时间
	NextAt     time.Time `json:"nextAt,omitempty"` // 下次执行时间
	SessionID  string    `json:"sessionId"`        // 执行结果回传的会话
	Outcome    string    `json:"outcome"`          // ok | fail，模拟结果
	Paused     bool      `json:"paused,omitempty"`
	Cancelled  bool      `json:"cancelled,omitempty"`
	Completed  bool      `json:"completed,omitempty"`
	LastAt     time.Time `json:"lastAt,omitempty"`
	LastResult string    `json:"lastResult,omitempty"`
	LastStatus string    `json:"lastStatus,omitempty"` // ok | failed | ""
}

// ScheduleRun 是一条本地模拟执行记录。MessageID 指回写到 Demo 会话的消息。
type ScheduleRun struct {
	ID           string    `json:"id"`
	PlanID       string    `json:"planId"`
	PlanTitle    string    `json:"planTitle"`
	PlanKind     string    `json:"planKind,omitempty"`
	SessionID    string    `json:"sessionId"`
	OccurrenceID string    `json:"occurrenceId"`
	Status       string    `json:"status"` // ok | failed
	Note         string    `json:"note"`
	At           time.Time `json:"at"`
	MessageID    string    `json:"messageId,omitempty"`
	Delivered    bool      `json:"delivered,omitempty"`
	Retried      bool      `json:"retried,omitempty"`
	RetryOf      string    `json:"retryOf,omitempty"`
}

// ScheduleUndo 是最近一次可撤回操作；只保存一项计划的前一状态。
type ScheduleUndo struct {
	Text   string        `json:"text"`
	Kind   string        `json:"kind"` // toggle | update | adjust | cancel | create
	PlanID string        `json:"planId"`
	Prev   *SchedulePlan `json:"prev,omitempty"`
}

type scheduleSnapshot struct {
	Version  int             `json:"version"`
	Now      time.Time       `json:"now"`
	NextPlan int             `json:"nextPlan"`
	NextRun  int             `json:"nextRun"`
	Plans    []*SchedulePlan `json:"plans"`
	Runs     []*ScheduleRun  `json:"runs"`
	Undo     *ScheduleUndo   `json:"undo,omitempty"`
}

// ScheduleStore 是一个 App 内的定时计划模块状态。
type ScheduleStore struct {
	app     *App
	version *ui.Signal[uint64]
	active  map[string]*ui.Signal[bool]

	Now      time.Time
	NextPlan int
	NextRun  int
	Plans    []*SchedulePlan
	Runs     []*ScheduleRun
	Undo     *ScheduleUndo

	loadErr      error
	initializing bool
}

// scheduleStoreFor 返回当前 App 的计划存储；首次调用时创建默认状态并注册
// 一次工作台扩展（不在每次绘制时重复注册）。
func scheduleStoreFor(a *App) *ScheduleStore {
	if st, ok := a.Local(scheduleLocalKey, func() any { return newScheduleStore(a) }).(*ScheduleStore); ok && st != nil {
		return st
	}
	return newScheduleStore(a)
}

func newScheduleStore(a *App) *ScheduleStore {
	s := &ScheduleStore{
		app: a, version: ui.NewSignal(uint64(0)), active: map[string]*ui.Signal[bool]{},
	}
	s.initializing = true
	s.applyDefaults()
	err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: scheduleExtKey,
		Save: func() (any, error) {
			return s.snapshot(), nil
		},
		Load: func(raw json.RawMessage) error {
			return s.restore(raw)
		},
		Reset: func() {
			s.resetDefaults()
		},
	})
	s.initializing = false
	if err != nil {
		s.loadErr = err
	}
	return s
}

// Version 是模块状态版本信号，页面在绑定中读取它以在变化后重绘。
func (s *ScheduleStore) Version() *ui.Signal[uint64] { return s.version }

// ActiveSignal 是某个计划开关绑定的启用状态信号（暂停或关闭时为 false）。
func (s *ScheduleStore) ActiveSignal(p *SchedulePlan) *ui.Signal[bool] {
	if p == nil {
		return ui.NewSignal(false)
	}
	sig := s.active[p.ID]
	if sig == nil {
		sig = ui.NewSignal(p.isActive())
		s.active[p.ID] = sig
		return sig
	}
	return sig
}

func (s *ScheduleStore) syncSignals() {
	for _, p := range s.Plans {
		if p == nil {
			continue
		}
		sig := s.active[p.ID]
		if sig == nil {
			s.active[p.ID] = ui.NewSignal(p.isActive())
			continue
		}
		if sig.Peek() != p.isActive() {
			sig.Set(p.isActive())
		}
	}
}

func (s *ScheduleStore) touch() {
	s.version.Set(s.version.Peek() + 1)
	if s.app != nil {
		_ = s.app.WorkspaceStore().Touch()
	}
}

func (p *SchedulePlan) isOpen() bool   { return p != nil && !p.Cancelled && !p.Completed }
func (p *SchedulePlan) isActive() bool { return p.isOpen() && !p.Paused }
func (p *SchedulePlan) isSchedulable() bool {
	return p.isActive() && !p.NextAt.IsZero()
}

func cloneSchedulePlan(p *SchedulePlan) *SchedulePlan {
	if p == nil {
		return nil
	}
	c := *p
	return &c
}

func (s *ScheduleStore) resetDefaults() {
	s.applyDefaults()
	s.syncSignals()
	if !s.initializing {
		s.version.Set(s.version.Peek() + 1)
	}
}

func (s *ScheduleStore) applyDefaults() {
	s.Now = time.Date(2026, 12, 31, 9, 30, 0, 0, scheduleZone)
	s.NextPlan = 1
	s.NextRun = 0
	s.Plans = []*SchedulePlan{
		{
			ID: "plan-build", Title: "每日构建与依赖检查", Owner: "eng", Kind: scheduleKindRepeat,
			Cron: "0 9 * * 1-5", SessionID: SessionBotMain, Outcome: scheduleOutcomeOK,
			NextAt:     time.Date(2027, 1, 1, 9, 0, 0, 0, scheduleZone),
			LastAt:     time.Date(2026, 12, 31, 9, 0, 0, 0, scheduleZone),
			LastResult: "通过", LastStatus: scheduleStatusOK,
		},
		{
			ID: "plan-archive", Title: "会话归档与记忆整理", Owner: "mio", Kind: scheduleKindRepeat,
			Cron: "0 23 * * *", SessionID: SessionMioMain, Outcome: scheduleOutcomeOK,
			NextAt:     time.Date(2026, 12, 31, 23, 0, 0, 0, scheduleZone),
			LastAt:     time.Date(2026, 12, 30, 23, 0, 0, 0, scheduleZone),
			LastResult: "归档 4 条", LastStatus: scheduleStatusOK,
		},
		{
			ID: "plan-weekly", Title: "周报摘要与待验收汇总", Owner: "mio", Kind: scheduleKindRepeat,
			Cron: "0 18 * * 5", SessionID: SessionMioMain, Outcome: scheduleOutcomeOK,
			NextAt:     time.Date(2027, 1, 1, 18, 0, 0, 0, scheduleZone),
			LastAt:     time.Date(2026, 12, 25, 18, 0, 0, 0, scheduleZone),
			LastResult: "已生成周报", LastStatus: scheduleStatusOK, Paused: true,
		},
	}
	s.Runs = nil
	weekly := cloneSchedulePlan(s.Plans[2])
	weekly.Paused = false
	s.Undo = &ScheduleUndo{Text: "已暂停 1 项计划", Kind: "toggle", PlanID: "plan-weekly", Prev: weekly}
}

func (s *ScheduleStore) findPlan(id string) *SchedulePlan {
	for _, p := range s.Plans {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func (s *ScheduleStore) findRun(id string) (*ScheduleRun, int) {
	for i, r := range s.Runs {
		if r != nil && r.ID == id {
			return r, i
		}
	}
	return nil, -1
}

func (s *ScheduleStore) hasOccurrence(occurrenceID string) bool {
	for _, r := range s.Runs {
		if r != nil && r.OccurrenceID == occurrenceID {
			return true
		}
	}
	return false
}

func validScheduleSession(a *App, id string) bool {
	if a == nil || strings.TrimSpace(id) == "" {
		return false
	}
	return a.Demo().Session(id) != nil
}

func normalizeScheduleOutcome(o string) string {
	if o == scheduleOutcomeErr {
		return scheduleOutcomeErr
	}
	return scheduleOutcomeOK
}

func normalizeScheduleOwner(o string) string {
	if o == "eng" {
		return "eng"
	}
	return "mio"
}

// CreatePlan 新建一次性或周期计划；只有显式调用才会新增。
func (s *ScheduleStore) CreatePlan(title, kind, cron string, at time.Time, sessionID, owner, outcome string) (*SchedulePlan, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("计划名称不能为空")
	}
	if !validScheduleSession(s.app, sessionID) {
		return nil, errors.New("回传会话不存在")
	}
	if owner == "" {
		if sess := s.app.Demo().Session(sessionID); sess != nil && sess.Kind == SessionKindMio {
			owner = "mio"
		} else {
			owner = "eng"
		}
	}
	owner = normalizeScheduleOwner(owner)
	outcome = normalizeScheduleOutcome(outcome)
	p := &SchedulePlan{
		ID: fmt.Sprintf("plan-custom-%d", s.NextPlan), Title: title, Owner: owner,
		Kind: kind, Cron: strings.TrimSpace(cron), SessionID: sessionID, Outcome: outcome,
	}
	switch kind {
	case scheduleKindRepeat:
		if err := validateCronField(p.Cron); err != nil {
			return nil, err
		}
		next, ok := nextCronAfterExpr(p.Cron, s.Now)
		if !ok {
			return nil, errors.New("Cron 表达式没有可执行时间")
		}
		p.NextAt = next
		p.At = time.Time{}
	case scheduleKindOnce:
		if at.IsZero() {
			return nil, errors.New("一次性计划需要执行时间")
		}
		at = at.In(scheduleZone)
		if !at.After(s.Now) {
			return nil, errors.New("执行时间需晚于模拟时钟")
		}
		p.At = at
		p.NextAt = at
		p.Cron = ""
	default:
		return nil, errors.New("计划类型无效")
	}
	s.NextPlan++
	s.Plans = append(s.Plans, p)
	s.Undo = &ScheduleUndo{Text: "已新建 1 项计划", Kind: "create", PlanID: p.ID}
	s.syncSignals()
	s.touch()
	return p, nil
}

func validateCronField(expr string) error {
	if strings.TrimSpace(expr) == "" {
		return errors.New("Cron 表达式不能为空")
	}
	if _, err := parseCron(expr); err != nil {
		return err
	}
	return nil
}

// UpdatePlan 保存对计划的编辑；周期计划按模拟时钟重新计算下次执行，一次性
// 计划要求新的执行时间晚于模拟时钟。保存后取消/完成标记清除并重新启用。
func (s *ScheduleStore) UpdatePlan(id, title, kind, cron string, at time.Time, sessionID, owner, outcome string) error {
	p := s.findPlan(id)
	if p == nil {
		return errors.New("计划不存在")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("计划名称不能为空")
	}
	if !validScheduleSession(s.app, sessionID) {
		return errors.New("回传会话不存在")
	}
	if owner == "" {
		if sess := s.app.Demo().Session(sessionID); sess != nil && sess.Kind == SessionKindMio {
			owner = "mio"
		} else {
			owner = "eng"
		}
	}
	owner = normalizeScheduleOwner(owner)
	outcome = normalizeScheduleOutcome(outcome)
	next := cloneSchedulePlan(p)
	next.Title = title
	next.Kind = kind
	next.Cron = strings.TrimSpace(cron)
	next.SessionID = sessionID
	next.Owner = owner
	next.Outcome = outcome
	next.Cancelled = false
	next.Completed = false
	switch kind {
	case scheduleKindRepeat:
		if err := validateCronField(next.Cron); err != nil {
			return err
		}
		n, ok := nextCronAfterExpr(next.Cron, s.Now)
		if !ok {
			return errors.New("Cron 表达式没有可执行时间")
		}
		next.At = time.Time{}
		next.NextAt = n
	case scheduleKindOnce:
		if at.IsZero() {
			return errors.New("一次性计划需要执行时间")
		}
		at = at.In(scheduleZone)
		if !at.After(s.Now) {
			return errors.New("执行时间需晚于模拟时钟")
		}
		next.At = at
		next.NextAt = at
		next.Cron = ""
	default:
		return errors.New("计划类型无效")
	}
	prev := cloneSchedulePlan(p)
	*p = *next
	s.Undo = &ScheduleUndo{Text: "已更新 1 项计划", Kind: "update", PlanID: p.ID, Prev: prev}
	s.syncSignals()
	s.touch()
	return nil
}

// AdjustNext 只调整下一次执行时间，不改变周期规则；执行后仍按 Cron 继续。
func (s *ScheduleStore) AdjustNext(id string, at time.Time) error {
	p := s.findPlan(id)
	if p == nil {
		return errors.New("计划不存在")
	}
	if !p.isOpen() {
		return errors.New("已取消或已完成的计划不能调整下一次")
	}
	if at.IsZero() {
		return errors.New("下次执行时间无效")
	}
	at = at.In(scheduleZone)
	if !at.After(s.Now) {
		return errors.New("下次执行时间需晚于模拟时钟")
	}
	prev := cloneSchedulePlan(p)
	p.NextAt = at
	if p.Kind == scheduleKindOnce {
		p.At = at
	}
	s.Undo = &ScheduleUndo{Text: "已调整下次执行时间", Kind: "adjust", PlanID: p.ID, Prev: prev}
	s.syncSignals()
	s.touch()
	return nil
}

// TogglePaused 暂停或恢复一项计划；已取消或已完成的计划不响应开关。
func (s *ScheduleStore) TogglePaused(id string) bool {
	p := s.findPlan(id)
	if p == nil || !p.isOpen() {
		return false
	}
	prev := cloneSchedulePlan(p)
	p.Paused = !p.Paused
	text := "已恢复 1 项计划"
	if p.Paused {
		text = "已暂停 1 项计划"
	}
	s.Undo = &ScheduleUndo{Text: text, Kind: "toggle", PlanID: p.ID, Prev: prev}
	s.syncSignals()
	s.touch()
	return true
}

// CancelPlan 取消一项计划；取消后的计划不再参与模拟到点执行。
func (s *ScheduleStore) CancelPlan(id string) bool {
	p := s.findPlan(id)
	if p == nil || !p.isOpen() {
		return false
	}
	prev := cloneSchedulePlan(p)
	p.Cancelled = true
	p.Paused = false
	s.Undo = &ScheduleUndo{Text: "已取消 1 项计划", Kind: "cancel", PlanID: p.ID, Prev: prev}
	s.syncSignals()
	s.touch()
	return true
}

// UndoLast 撤回最近一次新建、编辑、暂停/恢复、仅调整下一次或取消操作。
func (s *ScheduleStore) UndoLast() bool {
	u := s.Undo
	if u == nil || u.PlanID == "" {
		return false
	}
	if u.Kind == "create" {
		for i, p := range s.Plans {
			if p != nil && p.ID == u.PlanID {
				s.Plans = append(s.Plans[:i], s.Plans[i+1:]...)
				delete(s.active, u.PlanID)
				break
			}
		}
	} else {
		p := s.findPlan(u.PlanID)
		if p == nil || u.Prev == nil {
			return false
		}
		*p = *cloneSchedulePlan(u.Prev)
	}
	s.Undo = nil
	s.syncSignals()
	s.touch()
	return true
}

func scheduleOccurrenceID(planID string, at time.Time) string {
	return planID + "|" + at.In(scheduleZone).Format(time.RFC3339)
}

func (s *ScheduleStore) executeRun(p *SchedulePlan, at time.Time, occurrenceID string) *ScheduleRun {
	status := scheduleStatusOK
	note := "通过 · 模拟执行"
	result := scheduleResultOK
	if p.Outcome == scheduleOutcomeErr {
		status = scheduleStatusErr
		note = scheduleResultErr
		result = scheduleResultErr
	}
	s.NextRun++
	run := &ScheduleRun{
		ID: fmt.Sprintf("run-%d", s.NextRun), PlanID: p.ID, PlanTitle: p.Title, PlanKind: p.Kind,
		SessionID: p.SessionID, OccurrenceID: occurrenceID, Status: status, Note: note,
		At: at.In(scheduleZone),
	}
	p.LastAt = run.At
	p.LastResult = result
	p.LastStatus = status
	s.Runs = append(s.Runs, run)
	s.deliverRun(run)
	return run
}

// deliverRun 把模拟结果写回计划关联的会话；同一执行记录只追加一条消息。
func (s *ScheduleStore) deliverRun(run *ScheduleRun) {
	if run == nil || s.app == nil {
		return
	}
	d := s.app.Demo()
	sess := d.Session(run.SessionID)
	if sess == nil {
		return
	}
	if run.MessageID != "" {
		for _, m := range sess.Messages {
			if m != nil && m.ID == run.MessageID {
				run.Delivered = true
				return
			}
		}
	}
	if run.Delivered {
		return
	}
	msg := &Message{
		ID:     d.nextMessageID(),
		Origin: OriginMock,
		Author: d.authorForSession(sess),
		Time:   formatScheduleLabel(run.At, s.Now),
		Blocks: []Block{prose(scheduleResultText(run))},
		Kind:   MessageKindScheduleResult,
	}
	run.MessageID = msg.ID
	if d.AppendMessage(run.SessionID, msg) {
		run.Delivered = true
	}
}

func scheduleResultText(run *ScheduleRun) string {
	if run.Status == scheduleStatusErr {
		return fmt.Sprintf("定时计划「%s」模拟执行失败：模拟中断。可在定时页重试。本结果仅写入本地演示会话，不执行真实任务。", run.PlanTitle)
	}
	if run.RetryOf != "" {
		return fmt.Sprintf("定时计划「%s」模拟重试成功：通过。本结果仅写入本地演示会话，不执行真实任务。", run.PlanTitle)
	}
	return fmt.Sprintf("定时计划「%s」模拟执行成功：通过。本结果仅写入本地演示会话，不执行真实任务。", run.PlanTitle)
}

// RunNow 立即模拟执行一项计划；周期计划的下次时间保持不变，一次性计划执行后完成。
func (s *ScheduleStore) RunNow(id string) (*ScheduleRun, bool) {
	p := s.findPlan(id)
	if p == nil || p.Cancelled || p.Completed {
		return nil, false
	}
	occ := fmt.Sprintf("%s|manual|%d", p.ID, s.NextRun+1)
	run := s.executeRun(p, s.Now, occ)
	if p.Kind == scheduleKindOnce {
		p.Completed = true
		p.At = time.Time{}
		p.NextAt = time.Time{}
	}
	s.Undo = nil
	s.syncSignals()
	s.touch()
	return run, true
}

// RetryRun 重试一条失败的模拟执行；按失败记录的原会话、原标题和原类型
// 生成新的重试记录并回传原会话。若当前计划已被编辑到其他会话或其他上下文，
// 只追加历史与消息，不覆盖、也不完成编辑后的新计划。
func (s *ScheduleStore) RetryRun(runID string) (*ScheduleRun, bool) {
	target, _ := s.findRun(runID)
	if target == nil || target.Status != scheduleStatusErr || target.Retried {
		return nil, false
	}
	p := s.findPlan(target.PlanID)
	if p == nil {
		return nil, false
	}
	target.Retried = true
	s.NextRun++
	run := &ScheduleRun{
		ID: fmt.Sprintf("run-%d", s.NextRun), PlanID: target.PlanID,
		PlanTitle: target.PlanTitle, PlanKind: target.PlanKind, SessionID: target.SessionID,
		OccurrenceID: fmt.Sprintf("%s|retry|%d", target.OccurrenceID, s.NextRun),
		Status:       scheduleStatusOK, Note: "通过 · 重试成功", At: s.Now.In(scheduleZone), RetryOf: target.ID,
	}
	s.Runs = append(s.Runs, run)
	s.deliverRun(run)
	if !p.Cancelled && p.Title == target.PlanTitle && p.SessionID == target.SessionID &&
		(target.PlanKind == "" || p.Kind == target.PlanKind) {
		p.LastAt = run.At
		p.LastResult = "通过（重试）"
		p.LastStatus = scheduleStatusOK
		if p.Kind == scheduleKindOnce {
			p.Completed = true
			p.At = time.Time{}
			p.NextAt = time.Time{}
		}
	}
	s.Undo = nil
	s.syncSignals()
	s.touch()
	return run, true
}

// AdvanceToNextDue 推进本地模拟时钟到最早的下次执行时间，并模拟执行所有到点计划。
// 同一安排标识只执行一次，重启后再次推进不会重复执行同一安排或重复发消息。
func (s *ScheduleStore) AdvanceToNextDue() (time.Time, []*ScheduleRun, bool) {
	var target time.Time
	found := false
	for _, p := range s.Plans {
		if p == nil || !p.isSchedulable() {
			continue
		}
		if !found || p.NextAt.Before(target) {
			target = p.NextAt
			found = true
		}
	}
	if !found {
		return time.Time{}, nil, false
	}
	target = target.In(scheduleZone)
	if target.After(s.Now) {
		s.Now = target
	}
	var due []*ScheduleRun
	for _, p := range s.Plans {
		if p == nil || !p.isSchedulable() || p.NextAt.After(s.Now) {
			continue
		}
		occ := p.NextAt.In(scheduleZone)
		occID := scheduleOccurrenceID(p.ID, occ)
		if !s.hasOccurrence(occID) {
			run := s.executeRun(p, occ, occID)
			due = append(due, run)
		}
		if p.Kind == scheduleKindOnce {
			p.At = time.Time{}
			p.NextAt = time.Time{}
			p.Completed = true
		} else if next, ok := nextCronAfterExpr(p.Cron, occ); ok {
			p.NextAt = next
		} else {
			p.NextAt = time.Time{}
			p.Completed = true
		}
	}
	s.Undo = nil
	s.syncSignals()
	s.touch()
	return s.Now, due, true
}

func (s *ScheduleStore) snapshot() scheduleSnapshot {
	out := scheduleSnapshot{
		Version: scheduleSchemaVer, Now: s.Now, NextPlan: s.NextPlan, NextRun: s.NextRun,
		Plans: make([]*SchedulePlan, 0, len(s.Plans)),
		Runs:  make([]*ScheduleRun, 0, len(s.Runs)),
	}
	for _, p := range s.Plans {
		out.Plans = append(out.Plans, cloneSchedulePlan(p))
	}
	for _, r := range s.Runs {
		if r != nil {
			c := *r
			out.Runs = append(out.Runs, &c)
		}
	}
	if s.Undo != nil {
		u := *s.Undo
		u.Prev = cloneSchedulePlan(s.Undo.Prev)
		out.Undo = &u
	}
	return out
}

func (s *ScheduleStore) restore(raw json.RawMessage) error {
	var doc scheduleSnapshot
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("schedule: 解码失败：%w", err)
	}
	if doc.Version != scheduleSchemaVer {
		return fmt.Errorf("schedule: 不支持的版本 %d", doc.Version)
	}
	if doc.Now.IsZero() {
		return errors.New("schedule: 缺少模拟时钟")
	}
	if len(doc.Plans) == 0 {
		return errors.New("schedule: 计划列表为空")
	}
	now := doc.Now.In(scheduleZone)
	planIDs := map[string]bool{}
	planByID := map[string]*SchedulePlan{}
	maxCustom := 1
	for i, p := range doc.Plans {
		if p == nil || strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Title) == "" {
			return fmt.Errorf("schedule: 第 %d 项计划缺少编号或名称", i)
		}
		if planIDs[p.ID] {
			return fmt.Errorf("schedule: 计划编号重复 %q", p.ID)
		}
		planIDs[p.ID] = true
		planByID[p.ID] = p
		if p.Kind != scheduleKindRepeat && p.Kind != scheduleKindOnce {
			return fmt.Errorf("schedule: 计划 %q 类型无效", p.ID)
		}
		if p.Owner != "mio" && p.Owner != "eng" {
			return fmt.Errorf("schedule: 计划 %q 负责人无效", p.ID)
		}
		if p.Outcome != scheduleOutcomeOK && p.Outcome != scheduleOutcomeErr {
			return fmt.Errorf("schedule: 计划 %q 模拟结果无效", p.ID)
		}
		if !validScheduleSession(s.app, p.SessionID) {
			return fmt.Errorf("schedule: 计划 %q 回传会话不存在", p.ID)
		}
		if !p.NextAt.IsZero() {
			p.NextAt = p.NextAt.In(scheduleZone)
		}
		if !p.At.IsZero() {
			p.At = p.At.In(scheduleZone)
		}
		if !p.LastAt.IsZero() {
			p.LastAt = p.LastAt.In(scheduleZone)
		}
		if p.Kind == scheduleKindRepeat {
			if err := validateCronField(p.Cron); err != nil {
				return fmt.Errorf("schedule: 计划 %q Cron 无效：%v", p.ID, err)
			}
			if p.isActive() && p.NextAt.IsZero() {
				n, ok := nextCronAfterExpr(p.Cron, now)
				if !ok {
					return fmt.Errorf("schedule: 计划 %q Cron 没有可执行时间", p.ID)
				}
				p.NextAt = n
			}
		} else {
			if p.At.IsZero() && !p.NextAt.IsZero() {
				p.At = p.NextAt.In(scheduleZone)
			}
			if p.NextAt.IsZero() && !p.At.IsZero() {
				p.NextAt = p.At.In(scheduleZone)
			}
			if p.isActive() && p.NextAt.IsZero() {
				return fmt.Errorf("schedule: 一次性计划 %q 缺少执行时间", p.ID)
			}
		}
		if p.LastStatus != "" && p.LastStatus != scheduleStatusOK && p.LastStatus != scheduleStatusErr {
			return fmt.Errorf("schedule: 计划 %q 上次状态无效", p.ID)
		}
		if strings.HasPrefix(p.ID, "plan-custom-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(p.ID, "plan-custom-")); err == nil && n >= maxCustom {
				maxCustom = n + 1
			}
		}
	}
	runIDs := map[string]bool{}
	msgIDs := map[string]bool{}
	maxRun := 0
	for i, r := range doc.Runs {
		if r == nil || strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("schedule: 第 %d 条执行记录缺少编号", i)
		}
		if runIDs[r.ID] {
			return fmt.Errorf("schedule: 执行记录编号重复 %q", r.ID)
		}
		runIDs[r.ID] = true
		if !planIDs[r.PlanID] {
			return fmt.Errorf("schedule: 执行记录 %q 引用不存在的计划 %q", r.ID, r.PlanID)
		}
		if r.PlanKind == "" {
			r.PlanKind = planByID[r.PlanID].Kind
		}
		if r.PlanKind != scheduleKindRepeat && r.PlanKind != scheduleKindOnce {
			return fmt.Errorf("schedule: 执行记录 %q 计划类型无效", r.ID)
		}
		if r.Status != scheduleStatusOK && r.Status != scheduleStatusErr {
			return fmt.Errorf("schedule: 执行记录 %q 状态无效", r.ID)
		}
		if r.OccurrenceID == "" {
			return fmt.Errorf("schedule: 执行记录 %q 缺少安排标识", r.ID)
		}
		if !validScheduleSession(s.app, r.SessionID) {
			return fmt.Errorf("schedule: 执行记录 %q 回传会话不存在", r.ID)
		}
		if r.MessageID != "" {
			if msgIDs[r.MessageID] {
				return fmt.Errorf("schedule: 结果消息编号重复 %q", r.MessageID)
			}
			msgIDs[r.MessageID] = true
		}
		if !r.At.IsZero() {
			r.At = r.At.In(scheduleZone)
		}
		if strings.HasPrefix(r.ID, "run-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(r.ID, "run-")); err == nil && n > maxRun {
				maxRun = n
			}
		}
	}
	if doc.NextPlan < maxCustom {
		doc.NextPlan = maxCustom
	}
	if doc.NextRun < maxRun {
		doc.NextRun = maxRun
	}
	if doc.Undo != nil {
		if doc.Undo.PlanID == "" || !planIDs[doc.Undo.PlanID] {
			return errors.New("schedule: 撤销记录引用不存在的计划")
		}
		if doc.Undo.Kind != "create" && doc.Undo.Prev == nil {
			return errors.New("schedule: 撤销记录缺少上一状态")
		}
	}
	s.Now = now
	s.NextPlan = doc.NextPlan
	s.NextRun = doc.NextRun
	s.Plans = doc.Plans
	s.Runs = doc.Runs
	s.Undo = doc.Undo
	s.reconcileDelivered()
	s.syncSignals()
	if !s.initializing {
		s.version.Set(s.version.Peek() + 1)
	}
	return nil
}

// reconcileDelivered 只把已在会话消息里存在的记录标为已回传，绝不追加新消息，
// 保证重启不会重复发消息。
func (s *ScheduleStore) reconcileDelivered() {
	if s.app == nil {
		return
	}
	d := s.app.Demo()
	for _, r := range s.Runs {
		if r == nil || r.MessageID == "" {
			continue
		}
		sess := d.Session(r.SessionID)
		if sess == nil {
			continue
		}
		for _, m := range sess.Messages {
			if m != nil && m.ID == r.MessageID {
				r.Delivered = true
				break
			}
		}
	}
}

func (s *ScheduleStore) metaText(p *SchedulePlan) string {
	if p == nil {
		return ""
	}
	last := ""
	if !p.LastAt.IsZero() {
		last = formatScheduleLabel(p.LastAt, s.Now)
	}
	if p.Cancelled {
		if last != "" {
			return last + " · 已取消"
		}
		return "已取消"
	}
	if p.Paused {
		if last != "" {
			return last + " · 已暂停"
		}
		return "已暂停"
	}
	if last == "" {
		return "等待首次运行"
	}
	return last + " · " + p.LastResult
}

func (s *ScheduleStore) nextLabel(p *SchedulePlan) string {
	if p == nil {
		return ""
	}
	if p.Cancelled {
		return "已取消"
	}
	if p.Completed {
		if p.LastStatus == scheduleStatusErr {
			return "已执行 · 失败，可重试"
		}
		return "已完成"
	}
	if p.NextAt.IsZero() {
		return "未安排"
	}
	label := "下次 " + formatScheduleLabel(p.NextAt, s.Now)
	if p.Kind == scheduleKindOnce {
		label += " · 一次性"
	}
	return label
}

func (p *SchedulePlan) scheduleText() string {
	if p != nil && p.Kind == scheduleKindOnce {
		return "一次性"
	}
	if p == nil {
		return ""
	}
	return p.Cron
}
