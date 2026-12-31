package main

// 聊天交办场景服务（#140）。
//
// 本文件实现「从聊天交办到工程 Bot 执行和进度回报」的本地模拟模型层：
//   - 只有明确交办（/交办、/delegate、交办：等显式命令，或界面上的交办操作）
//     才会建单；普通聊天只返回本地模拟回复，不创建任务、会话或派单记录；
//   - 交办时基于当前会话与项目绑定原任务上下文，由项目统筹安排一条独立执行
//     会话（RoleExecutor），任务默认排队中；同一消息或请求键重复派单只命中
//     原任务，不重复创建任务、执行会话或事件；
//   - 交办、开始、提交、退回返工、待验收、验收结案、重新打开与取消都生成带
//     稳定去重键的进度回报，写入原会话、Mio 主会话与项目 Bot 主会话，且同一
//     依据文本一致；退回后沿用原执行会话、工作树与分支；
//   - 后台推进只改任务与回报消息，不占用主会话的生成状态或清空草稿；独立审查
//     通过后停在待验收，必须满足 TaskAcceptance 与站长验收才会结案；
//   - 附属状态通过 #130 的 WorkspaceExtension（Key "delegate"）注册一次并随
//     工作台保存恢复；只存本地模拟编号、绑定与去重回报，不含凭据或终端输入。
//     恢复时不重放事件、不操作已不存在的旧任务或旧会话。
//
// 全部数据只存在本地演示状态里，不连接真实模型、终端、文件、后端或会话，
// 不访问网络，不安装或热更新。

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	delegateLocalKey = "delegate.scene.store"

	// DelegateExtKey 是工作台扩展里保存交办绑定与进度回报的键。
	DelegateExtKey = "delegate"
	// DelegateSchemaVersion 是交办扩展状态版本。
	DelegateSchemaVersion = 1

	// 交办来源：Mio 主对话或项目 Bot 会话。
	DelegateOriginMio     = "mio-chat"
	DelegateOriginProject = "project-chat"

	// 回报类型。每类回报使用 <任务>|r<轮次>|<类型> 的稳定去重键。
	DelegateReportDispatched         = "dispatched"
	DelegateReportStarted            = "started"
	DelegateReportSubmitted          = "submitted"
	DelegateReportReturned           = "returned"
	DelegateReportAwaitingAcceptance = "awaiting_acceptance"
	DelegateReportAccepted           = "accepted"
	DelegateReportReopened           = "reopened"
	DelegateReportCancelled          = "cancelled"

	// DelegateOrdinaryChatReply 是普通聊天触发的本地模拟回复，不创建任务。
	DelegateOrdinaryChatReply = "本地模拟回复：这句话按普通聊天处理，没有创建任务，也不会连接真实模型。明确交办请使用 /交办 或「交办任务」操作。"
)

// DelegateIntent 是显式交办命令解析结果。只识别固定显式标记，不做自然语言猜测。
type DelegateIntent struct {
	Title    string   `json:"title,omitempty"`
	Criteria []string `json:"criteria,omitempty"`
	Explicit bool     `json:"explicit,omitempty"`
}

// DelegateBinding 把一条任务绑定到来源会话、项目、统筹会话与独立执行会话。
type DelegateBinding struct {
	ID                   string `json:"id"`
	TaskID               string `json:"taskId"`
	ProjectID            string `json:"projectId"`
	ProjectName          string `json:"projectName,omitempty"`
	Origin               string `json:"origin"`
	SourceSessionID      string `json:"sourceSessionId"`
	SourceMessageID      string `json:"sourceMessageId,omitempty"`
	CoordinatorSessionID string `json:"coordinatorSessionId"`
	ExecSessionID        string `json:"execSessionId"`
	RequestKey           string `json:"requestKey"`
	Title                string `json:"title"`
	CreatedAt            string `json:"createdAt,omitempty"`
}

// DelegateReport 是一条去重后的本地模拟进度回报，记录它投递到的会话与消息。
type DelegateReport struct {
	ID                string            `json:"id"`
	TaskID            string            `json:"taskId"`
	ProjectID         string            `json:"projectId"`
	Round             int               `json:"round"`
	Kind              string            `json:"kind"`
	Text              string            `json:"text"`
	Time              string            `json:"time,omitempty"`
	SourceSessionID   string            `json:"sourceSessionId,omitempty"`
	BotSessionID      string            `json:"botSessionId,omitempty"`
	ExecSessionID     string            `json:"execSessionId,omitempty"`
	DedupeKey         string            `json:"dedupeKey"`
	DeliveredSessions []string          `json:"deliveredSessions,omitempty"`
	MessageIDs        map[string]string `json:"messageIds,omitempty"`
}

// DelegateProgress 是供界面和后续模块读取的统一任务进度快照。
type DelegateProgress struct {
	TaskID               string `json:"taskId"`
	Title                string `json:"title,omitempty"`
	ProjectID            string `json:"projectId,omitempty"`
	ProjectName          string `json:"projectName,omitempty"`
	OwnerID              string `json:"ownerId,omitempty"`
	OwnerName            string `json:"ownerName,omitempty"`
	Status               string `json:"status,omitempty"`
	Round                int    `json:"round"`
	SourceSessionID      string `json:"sourceSessionId,omitempty"`
	SourceSessionTitle   string `json:"sourceSessionTitle,omitempty"`
	CoordinatorSessionID string `json:"coordinatorSessionId,omitempty"`
	ExecSessionID        string `json:"execSessionId,omitempty"`
	ExecSessionTitle     string `json:"execSessionTitle,omitempty"`
	Worktree             string `json:"worktree,omitempty"`
	Branch               string `json:"branch,omitempty"`
	CriteriaDone         int    `json:"criteriaDone"`
	CriteriaTotal        int    `json:"criteriaTotal"`
	ChecksPassed         int    `json:"checksPassed"`
	ChecksTotal          int    `json:"checksTotal"`
	FilesChanged         int    `json:"filesChanged"`
	Commits              int    `json:"commits"`
	ReviewPassed         bool   `json:"reviewPassed"`
	Accepted             bool   `json:"accepted"`
	Summary              string `json:"summary,omitempty"`
}

// SummaryText 返回任务、状态、轮次与验收检查数量的统一摘要。
func (p DelegateProgress) SummaryText() string {
	if strings.TrimSpace(p.TaskID) == "" {
		return ""
	}
	return fmt.Sprintf("任务 %s · %s · 第 %d 轮 · 验收 %d/%d · 检查 %d/%d",
		p.TaskID, p.Status, p.Round, p.CriteriaDone, p.CriteriaTotal, p.ChecksPassed, p.ChecksTotal)
}

// DelegateChatRequest 是一次显式交办请求。SessionID 必须是真实存在且未归档的会话。
type DelegateChatRequest struct {
	SessionID  string
	ProjectID  string
	MessageID  string
	RequestKey string
	Text       string
	Title      string
	Criteria   []string
}

// DelegateChatResult 是显式交办结果，区分新建与去重命中。
type DelegateChatResult struct {
	Created bool
	Deduped bool
	Binding *DelegateBinding
	Task    *Task
	Reply   string
}

// DelegateChatReply 是聊天输入器的本地回复与交办结果。
type DelegateChatReply struct {
	Reply    string
	Task     *Task
	Binding  *DelegateBinding
	Created  bool
	Deduped  bool
	Explicit bool
}

type delegateSnapshot struct {
	Version     int                `json:"version"`
	NextBinding int                `json:"nextBinding,omitempty"`
	NextReport  int                `json:"nextReport,omitempty"`
	NextRequest int                `json:"nextRequest,omitempty"`
	Bindings    []*DelegateBinding `json:"bindings,omitempty"`
	Reports     []*DelegateReport  `json:"reports,omitempty"`
}

// DelegateScene 是一个 App 内的交办场景服务状态。
type DelegateScene struct {
	app     *App
	version *ui.Signal[uint64]

	NextBinding int
	NextReport  int
	// NextRequest 是界面显式交办弹层的持久请求序号，重启后继续递增，避免旧
	// 请求键被再次命中而把新交办误判为重复。
	NextRequest int
	Bindings    []*DelegateBinding
	Reports     []*DelegateReport

	loadErr      error
	initializing bool
}

// delegateSceneFor 返回当前 App 的交办场景；首次调用时创建状态并注册一次
// 工作台扩展（不在每次绘制时重复注册）。
func delegateSceneFor(a *App) *DelegateScene {
	if a == nil {
		return nil
	}
	if st, ok := a.Local(delegateLocalKey, func() any { return newDelegateScene(a) }).(*DelegateScene); ok && st != nil {
		return st
	}
	return newDelegateScene(a)
}

func newDelegateScene(a *App) *DelegateScene {
	s := &DelegateScene{app: a, version: ui.NewSignal(uint64(0))}
	s.initializing = true
	err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: DelegateExtKey,
		Save: func() (any, error) {
			return s.snapshot(), nil
		},
		Load: func(raw json.RawMessage) error {
			return s.restore(raw)
		},
		Reset: func() {
			s.reset()
		},
	})
	s.initializing = false
	if err != nil {
		s.loadErr = err
	}
	return s
}

// Version 是交办状态版本信号；界面或测试可读取它在变化后重绘。
func (s *DelegateScene) Version() *ui.Signal[uint64] {
	if s == nil || s.version == nil {
		return ui.NewSignal(uint64(0))
	}
	return s.version
}

// LoadErr 返回注册或加载扩展时的诊断错误，正常为空。
func (s *DelegateScene) LoadErr() error {
	if s == nil {
		return nil
	}
	return s.loadErr
}

func (s *DelegateScene) demo() *Demo {
	if s == nil || s.app == nil {
		return nil
	}
	return s.app.Demo()
}

func (s *DelegateScene) bumpVersion() {
	if s != nil && s.version != nil {
		s.version.Set(s.version.Peek() + 1)
	}
}

func (s *DelegateScene) touch() {
	if s == nil {
		return
	}
	s.bumpVersion()
	if s.app != nil {
		_ = s.app.WorkspaceStore().Touch()
	}
}

func (s *DelegateScene) reset() {
	if s == nil {
		return
	}
	s.NextBinding = 0
	s.NextReport = 0
	s.NextRequest = 0
	s.Bindings = nil
	s.Reports = nil
	if !s.initializing {
		s.bumpVersion()
	}
}

func cloneDelegateBinding(b *DelegateBinding) *DelegateBinding {
	if b == nil {
		return nil
	}
	c := *b
	return &c
}

func cloneDelegateReport(r *DelegateReport) *DelegateReport {
	if r == nil {
		return nil
	}
	c := *r
	if r.DeliveredSessions != nil {
		c.DeliveredSessions = append([]string(nil), r.DeliveredSessions...)
	}
	if r.MessageIDs != nil {
		c.MessageIDs = make(map[string]string, len(r.MessageIDs))
		for k, v := range r.MessageIDs {
			c.MessageIDs[k] = v
		}
	}
	return &c
}

func (s *DelegateScene) snapshot() delegateSnapshot {
	snap := delegateSnapshot{
		Version:     DelegateSchemaVersion,
		NextBinding: s.NextBinding,
		NextReport:  s.NextReport,
		NextRequest: s.NextRequest,
	}
	for _, b := range s.Bindings {
		if b != nil {
			snap.Bindings = append(snap.Bindings, cloneDelegateBinding(b))
		}
	}
	for _, r := range s.Reports {
		if r != nil {
			snap.Reports = append(snap.Reports, cloneDelegateReport(r))
		}
	}
	return snap
}

func delegateSeqNumber(id, prefix string) int {
	if !strings.HasPrefix(id, prefix) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, prefix))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// restore 只恢复仍然有效的绑定与回报；不追加消息，不重放事件，也不触碰旧存档里
// 已不存在的任务或会话。
func (s *DelegateScene) restore(raw json.RawMessage) error {
	var snap delegateSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}
	if snap.Version > DelegateSchemaVersion {
		return fmt.Errorf("delegate: unsupported version %d", snap.Version)
	}
	if snap.Version < 0 {
		return errors.New("delegate: invalid version")
	}
	d := s.demo()
	s.Bindings = nil
	s.Reports = nil
	s.NextBinding = snap.NextBinding
	s.NextReport = snap.NextReport
	s.NextRequest = snap.NextRequest

	seenBindingIDs := map[string]bool{}
	seenTasks := map[string]bool{}
	seenRequests := map[string]bool{}
	for _, b := range snap.Bindings {
		if b == nil {
			continue
		}
		c := cloneDelegateBinding(b)
		c.ID = strings.TrimSpace(c.ID)
		c.TaskID = normalizeTaskID(c.TaskID)
		c.ProjectID = strings.TrimSpace(c.ProjectID)
		c.SourceSessionID = strings.TrimSpace(c.SourceSessionID)
		c.SourceMessageID = strings.TrimSpace(c.SourceMessageID)
		c.CoordinatorSessionID = strings.TrimSpace(c.CoordinatorSessionID)
		c.ExecSessionID = strings.TrimSpace(c.ExecSessionID)
		c.RequestKey = strings.TrimSpace(c.RequestKey)
		c.Title = strings.TrimSpace(c.Title)
		if c.ID == "" || c.TaskID == "" || c.ProjectID == "" || c.SourceSessionID == "" || c.ExecSessionID == "" || c.RequestKey == "" {
			continue
		}
		if seenBindingIDs[c.ID] || seenTasks[c.TaskID] || seenRequests[c.RequestKey] {
			continue
		}
		if d != nil {
			if d.Task(c.TaskID) == nil || d.Session(c.SourceSessionID) == nil ||
				d.Session(c.ExecSessionID) == nil || d.Contact(c.ProjectID) == nil {
				continue
			}
		}
		seenBindingIDs[c.ID] = true
		seenTasks[c.TaskID] = true
		seenRequests[c.RequestKey] = true
		s.Bindings = append(s.Bindings, c)
		if n := delegateSeqNumber(c.ID, "dl-"); n > s.NextBinding {
			s.NextBinding = n
		}
		if n := delegateUISeqFromKey(c.RequestKey); n > s.NextRequest {
			s.NextRequest = n
		}
	}

	seenReportIDs := map[string]bool{}
	seenReportKeys := map[string]bool{}
	for _, r := range snap.Reports {
		if r == nil {
			continue
		}
		c := cloneDelegateReport(r)
		c.ID = strings.TrimSpace(c.ID)
		c.TaskID = normalizeTaskID(c.TaskID)
		c.ProjectID = strings.TrimSpace(c.ProjectID)
		c.Kind = strings.TrimSpace(c.Kind)
		c.DedupeKey = strings.TrimSpace(c.DedupeKey)
		if c.ID == "" || c.TaskID == "" || c.Kind == "" || c.DedupeKey == "" {
			continue
		}
		if seenReportIDs[c.ID] || seenReportKeys[c.DedupeKey] {
			continue
		}
		if d != nil && d.Task(c.TaskID) == nil {
			continue
		}
		seenReportIDs[c.ID] = true
		seenReportKeys[c.DedupeKey] = true
		s.Reports = append(s.Reports, c)
		if n := delegateSeqNumber(c.ID, "dr-"); n > s.NextReport {
			s.NextReport = n
		}
	}
	if !s.initializing {
		s.bumpVersion()
	}
	return nil
}

func (s *DelegateScene) nextBindingID() string {
	if s.NextBinding < 1 {
		s.NextBinding = 1
	}
	for {
		id := fmt.Sprintf("dl-%d", s.NextBinding)
		s.NextBinding++
		if s.bindingByID(id) == nil {
			return id
		}
	}
}

func (s *DelegateScene) nextReportID() string {
	if s.NextReport < 1 {
		s.NextReport = 1
	}
	for {
		id := fmt.Sprintf("dr-%d", s.NextReport)
		s.NextReport++
		if s.reportByID(id) == nil {
			return id
		}
	}
}

// delegateUISeqFromKey 从界面请求键 req:<session>|<project>|ui-<N> 解析序号。
func delegateUISeqFromKey(key string) int {
	i := strings.LastIndex(key, "|ui-")
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(key[i+4:])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// NextUIRequestKey 返回下一次显式交办弹层的持久请求键；跨重启递增，同一次
// 打开内重复确认仍复用同一个键，保证同次双击去重而新交办不被误判重复。
func (s *DelegateScene) NextUIRequestKey() string {
	if s == nil {
		return ""
	}
	if s.NextRequest < 0 {
		s.NextRequest = 0
	}
	s.NextRequest++
	key := fmt.Sprintf("ui-%d", s.NextRequest)
	s.touch()
	return key
}

func (s *DelegateScene) bindingByID(id string) *DelegateBinding {
	if s == nil {
		return nil
	}
	for _, b := range s.Bindings {
		if b != nil && b.ID == id {
			return b
		}
	}
	return nil
}

func (s *DelegateScene) reportByID(id string) *DelegateReport {
	if s == nil {
		return nil
	}
	for _, r := range s.Reports {
		if r != nil && r.ID == id {
			return r
		}
	}
	return nil
}

func (s *DelegateScene) bindingByRequestKey(key string) *DelegateBinding {
	if s == nil || key == "" {
		return nil
	}
	for _, b := range s.Bindings {
		if b != nil && b.RequestKey == key {
			return b
		}
	}
	return nil
}

// BindingForTask 返回任务对应的交办绑定；未通过聊天交办的任务返回 false。
func (s *DelegateScene) BindingForTask(taskID string) (*DelegateBinding, bool) {
	if s == nil {
		return nil, false
	}
	id := normalizeTaskID(taskID)
	for _, b := range s.Bindings {
		if b != nil && b.TaskID == id {
			return b, true
		}
	}
	return nil, false
}

// BindingsForProject 返回某项目的全部交办绑定，保持创建顺序。
func (s *DelegateScene) BindingsForProject(projectID string) []*DelegateBinding {
	if s == nil {
		return nil
	}
	projectID = strings.TrimSpace(projectID)
	var out []*DelegateBinding
	for _, b := range s.Bindings {
		if b != nil && b.ProjectID == projectID {
			out = append(out, b)
		}
	}
	return out
}

// BindingsForSession 返回来源、统筹或执行会话关联的全部交办绑定。
func (s *DelegateScene) BindingsForSession(sessionID string) []*DelegateBinding {
	if s == nil {
		return nil
	}
	sessionID = strings.TrimSpace(sessionID)
	var out []*DelegateBinding
	for _, b := range s.Bindings {
		if b == nil {
			continue
		}
		if b.SourceSessionID == sessionID || b.CoordinatorSessionID == sessionID || b.ExecSessionID == sessionID {
			out = append(out, b)
		}
	}
	return out
}

// ReportsForTask 返回某任务的全部进度回报，按产生顺序排列。
func (s *DelegateScene) ReportsForTask(taskID string) []*DelegateReport {
	if s == nil {
		return nil
	}
	id := normalizeTaskID(taskID)
	var out []*DelegateReport
	for _, r := range s.Reports {
		if r != nil && r.TaskID == id {
			out = append(out, r)
		}
	}
	return out
}

func (s *DelegateScene) reportByKey(key string) *DelegateReport {
	if s == nil || key == "" {
		return nil
	}
	for _, r := range s.Reports {
		if r != nil && r.DedupeKey == key {
			return r
		}
	}
	return nil
}

// Progress 返回任务当前的统一进度快照，包含项目、来源、统筹与独立执行会话。
func (s *DelegateScene) Progress(taskID string) (DelegateProgress, bool) {
	d := s.demo()
	if d == nil {
		return DelegateProgress{}, false
	}
	t := d.Task(taskID)
	if t == nil {
		return DelegateProgress{}, false
	}
	binding, _ := s.BindingForTask(t.ID)
	return delegateProgressOf(d, t, binding), true
}

func delegateProgressOf(d *Demo, t *Task, b *DelegateBinding) DelegateProgress {
	p := DelegateProgress{}
	if t == nil {
		return p
	}
	round := roundAtLeastOne(t.Round)
	rec := executionForRead(t)
	if d != nil {
		if got := d.ExecutionRecord(t.ID, round); got != nil {
			rec = got
		}
	}
	p.TaskID = t.ID
	p.Title = t.Title
	p.OwnerID = t.OwnerID
	p.OwnerName = t.Owner
	p.Status = t.Status
	p.Round = round
	p.Worktree = t.Worktree
	for _, c := range t.Criteria {
		p.CriteriaTotal++
		if c.Done {
			p.CriteriaDone++
		}
	}
	if rec != nil {
		for _, c := range rec.Checks {
			if c == nil {
				continue
			}
			p.ChecksTotal++
			if c.OK {
				p.ChecksPassed++
			}
		}
		p.FilesChanged = len(rec.Files)
		p.Commits = len(rec.Commits)
		p.ReviewPassed = rec.Review != nil && rec.Review.Passed
		if rec.Worktree != "" {
			p.Worktree = rec.Worktree
		}
		p.Branch = rec.Branch
		if rec.SessionID != "" {
			p.ExecSessionID = rec.SessionID
		}
		if rec.State == ExecutionAccepted {
			p.Accepted = true
		}
	}
	if p.Accepted || t.Status == TaskDone {
		p.Accepted = true
	}
	if t.SessionID != "" {
		p.ExecSessionID = t.SessionID
	}
	if b != nil {
		p.ProjectID = b.ProjectID
		p.ProjectName = b.ProjectName
		p.SourceSessionID = b.SourceSessionID
		p.CoordinatorSessionID = b.CoordinatorSessionID
		if b.ExecSessionID != "" {
			p.ExecSessionID = b.ExecSessionID
		}
	}
	if d != nil {
		if p.ProjectID == "" {
			p.ProjectID = d.taskProjectID(t)
		}
		if p.ProjectID != "" {
			if c := d.Contact(p.ProjectID); c != nil {
				if strings.TrimSpace(c.Name) != "" {
					p.ProjectName = c.Name
				}
				if p.OwnerID == "" {
					p.OwnerID = c.ID
				}
				if p.OwnerName == "" {
					p.OwnerName = c.Name
				}
			}
		}
		if p.ExecSessionID != "" {
			if sess := d.Session(p.ExecSessionID); sess != nil {
				p.ExecSessionTitle = sess.Title
			}
		}
		if p.SourceSessionID != "" {
			if sess := d.Session(p.SourceSessionID); sess != nil {
				p.SourceSessionTitle = sess.Title
			}
		}
	}
	p.Summary = p.SummaryText()
	return p
}

// ---------------------------------------------------------------------------
// 显式交办解析与聊天回复
// ---------------------------------------------------------------------------

// ParseDelegateText 只识别固定显式交办标记：
//
//	/交办 <标题>
//	/delegate <标题>
//	交办：<标题> / 交办:<标题> / 请交办：<标题>
//
// 标题后的行可用「- 」「* 」「· 」「验收：」「验收标准：」列验收条件。
// 普通聊天文本一律返回 false，不做自然语言猜测。
func ParseDelegateText(text string) (DelegateIntent, bool) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return DelegateIntent{}, false
	}
	lower := strings.ToLower(raw)
	rest := ""
	matched := false
	for _, prefix := range []string{"/交办", "/delegate", "交办：", "交办:", "请交办：", "请交办:"} {
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		after := raw[len(prefix):]
		if strings.HasPrefix(prefix, "/") {
			boundary := after == "" || strings.HasPrefix(after, "：") || strings.HasPrefix(after, ":") ||
				strings.HasPrefix(after, " ") || strings.HasPrefix(after, "\t") ||
				strings.HasPrefix(after, "\n") || strings.HasPrefix(after, "\r")
			if !boundary {
				continue
			}
			after = strings.TrimLeft(after, ":： \t\r\n")
		}
		rest = strings.TrimSpace(after)
		matched = true
		break
	}
	if !matched || rest == "" {
		return DelegateIntent{}, false
	}
	title := ""
	var criteria []string
	seen := map[string]bool{}
	for _, line := range strings.Split(rest, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if stripped, ok := delegateCriterionLine(line); ok {
			if stripped != "" && !seen[stripped] {
				seen[stripped] = true
				criteria = append(criteria, stripped)
			}
			continue
		}
		if title == "" {
			title = line
		} else {
			title += " " + line
		}
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return DelegateIntent{}, false
	}
	return DelegateIntent{Title: title, Criteria: criteria, Explicit: true}, true
}

func delegateCriterionLine(line string) (string, bool) {
	for _, marker := range []string{"- ", "* ", "· ", "验收：", "验收:", "验收标准：", "验收标准:"} {
		if strings.HasPrefix(line, marker) {
			return strings.TrimSpace(line[len(marker):]), true
		}
	}
	return "", false
}

func delegateShortTitle(title string, maxRunes int) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(title)), " ")
	if clean == "" {
		return "未命名任务"
	}
	runes := []rune(clean)
	if maxRunes > 0 && len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return clean
}

func delegateOriginForSession(sess *Session) string {
	if sess != nil && sess.Kind == SessionKindMio {
		return DelegateOriginMio
	}
	return DelegateOriginProject
}

func delegateResolveProject(d *Demo, source *Session, requested string) (string, error) {
	if d == nil || source == nil {
		return "", errors.New("来源会话不存在")
	}
	d.initProjectModel()
	req := strings.TrimSpace(requested)
	sourceProject := ""
	if c := d.Contact(source.ContactID); c != nil && c.Kind == ContactKindBot && c.Profile != nil {
		sourceProject = c.ID
	}
	if sourceProject != "" {
		if d.ProjectArchived(sourceProject) {
			return "", errProjectArchived
		}
		if req != "" && req != sourceProject {
			return "", errors.New("不能从项目会话交办到其他项目")
		}
		return sourceProject, nil
	}
	if req == "" {
		return "", errors.New("请在交办时明确选择目标项目")
	}
	c := d.Contact(req)
	if c == nil || c.Kind != ContactKindBot || c.Profile == nil {
		return "", errors.New("目标项目 Bot 不存在")
	}
	if c.Profile.Archived {
		return "", errProjectArchived
	}
	return c.ID, nil
}

func delegateCoordinatorSession(d *Demo, projectID string) *Session {
	for _, sess := range d.ActiveSessionsByRole(projectID, RolePlanner) {
		if sess != nil && !sess.Archived && !sessionProjectArchived(d, sess) {
			return sess
		}
	}
	sess, err := d.CreateSession(projectID, RolePlanner, "")
	if err != nil {
		return nil
	}
	return sess
}

func delegateRequestKey(sourceSessionID, projectID, messageID, requestKey string) string {
	if key := strings.TrimSpace(requestKey); key != "" {
		return "req:" + sourceSessionID + "|" + projectID + "|" + key
	}
	return "msg:" + sourceSessionID + "|" + strings.TrimSpace(messageID)
}

// delegateLastUserMessage 返回会话最新一条站长消息的文字与编号；最新一条不是
// 用户消息或文字不同则返回空，避免把另一条同文指令误判成重复。
func delegateLastUserMessage(source *Session) (string, string) {
	if source == nil {
		return "", ""
	}
	for i := len(source.Messages) - 1; i >= 0; i-- {
		m := source.Messages[i]
		if m == nil || (!m.FromUser && m.Origin != OriginUser) {
			continue
		}
		return strings.TrimSpace(composerMessageText(m)), m.ID
	}
	return "", ""
}

func delegateFindMessage(source *Session, messageID string) *Message {
	messageID = strings.TrimSpace(messageID)
	if source == nil || messageID == "" {
		return nil
	}
	for _, m := range source.Messages {
		if m != nil && m.ID == messageID {
			return m
		}
	}
	return nil
}

// delegateEnsureSourceMessage 绑定当前对话的来源消息：传入编号先校验归属，
// 未传时复用最新一条同文站长消息，否则追加一条本地用户消息作为新指令。
func delegateEnsureSourceMessage(d *Demo, source *Session, messageID, text string) (string, error) {
	messageID = strings.TrimSpace(messageID)
	if messageID != "" {
		if m := delegateFindMessage(source, messageID); m != nil {
			return messageID, nil
		}
		return "", errors.New("绑定的来源消息不存在")
	}
	text = strings.TrimSpace(text)
	lastText, lastID := delegateLastUserMessage(source)
	if lastID != "" && lastText == text {
		return lastID, nil
	}
	if text == "" {
		return "", errors.New("交办内容不能为空")
	}
	msg := &Message{
		Origin:   OriginUser,
		FromUser: true,
		Author:   "站长",
		Time:     "刚刚",
		Blocks:   []Block{prose(text)},
		Kind:     MessageKindDelegateSource,
	}
	if !d.AppendMessage(source.ID, msg) || msg.ID == "" {
		return "", errors.New("无法记录来源消息")
	}
	return msg.ID, nil
}

// delegateMarkSourceMessage 把交办来源消息标记为业务记录，已有普通聊天记录
// 被选作交办来源时同样保护，避免后续编辑重发覆盖来源依据。
func delegateMarkSourceMessage(d *Demo, sessionID, messageID string) {
	if d == nil || messageID == "" {
		return
	}
	sess := d.Session(sessionID)
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m != nil && m.ID == messageID && m.Kind == "" {
			m.Kind = MessageKindDelegateSource
			d.Touch()
			return
		}
	}
}

func (s *DelegateScene) dedupedResult(d *Demo, requestKey string) (*DelegateChatResult, bool) {
	existing := s.bindingByRequestKey(requestKey)
	if existing == nil {
		return nil, false
	}
	if task := d.Task(existing.TaskID); task != nil {
		return &DelegateChatResult{
			Created: false,
			Deduped: true,
			Binding: existing,
			Task:    task,
			Reply:   delegateChatReply(task, true),
		}, true
	}
	// 绑定的旧任务不存在时丢弃旧绑定，避免操作已失效的存档。
	s.removeBinding(existing.ID)
	return nil, false
}

func delegateNormalizeCriteria(criteria []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, item := range criteria {
		text := strings.TrimSpace(item)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, text)
	}
	return out
}

// DelegateChat 是显式交办入口：按当前会话与项目创建任务，由项目统筹安排独立
// 执行会话，并立即写入派单回报。同一请求键或同一来源消息重复调用幂等返回原任务。
func (s *DelegateScene) DelegateChat(req DelegateChatRequest) (*DelegateChatResult, error) {
	if s == nil || s.app == nil {
		return nil, errors.New("本地模拟场景不可用")
	}
	d := s.demo()
	if d == nil {
		return nil, errors.New("演示状态不可用")
	}
	source := d.Session(strings.TrimSpace(req.SessionID))
	if source == nil {
		return nil, errors.New("来源会话不存在")
	}
	if source.Archived || sessionProjectArchived(d, source) {
		return nil, errors.New("来源会话已归档")
	}

	title := strings.TrimSpace(req.Title)
	var criteria []string
	textSource := strings.TrimSpace(req.Text)
	if textSource == "" && title == "" {
		if m := delegateFindMessage(source, req.MessageID); m != nil {
			textSource = strings.TrimSpace(composerMessageText(m))
		}
	}
	if title == "" && textSource != "" {
		if intent, ok := ParseDelegateText(textSource); ok {
			title = intent.Title
			criteria = append(criteria, intent.Criteria...)
		} else {
			title = textSource
		}
	}
	criteria = append(criteria, req.Criteria...)
	criteria = delegateNormalizeCriteria(criteria)
	if title == "" {
		return nil, errors.New("交办内容不能为空")
	}
	if len(criteria) == 0 {
		criteria = []string{
			fmt.Sprintf("完成「%s」的本地模拟改动并通过自动检查", title),
			"改动与检查结果已回报到原会话与项目 Bot，可核对执行依据",
		}
	}

	projectID, err := delegateResolveProject(d, source, req.ProjectID)
	if err != nil {
		return nil, err
	}
	project := d.Contact(projectID)
	if project == nil || project.Kind != ContactKindBot || project.Profile == nil {
		return nil, errors.New("目标项目 Bot 不存在")
	}
	if project.Profile.Archived {
		return nil, errProjectArchived
	}

	textForMessage := strings.TrimSpace(req.Text)
	if textForMessage == "" {
		textForMessage = title
	}
	messageID := strings.TrimSpace(req.MessageID)
	requestKey := ""
	if strings.TrimSpace(req.RequestKey) != "" {
		requestKey = delegateRequestKey(source.ID, projectID, "", req.RequestKey)
		if res, ok := s.dedupedResult(d, requestKey); ok {
			return res, nil
		}
	} else if messageID != "" {
		requestKey = delegateRequestKey(source.ID, projectID, messageID, "")
		if res, ok := s.dedupedResult(d, requestKey); ok {
			return res, nil
		}
	} else if lastText, lastID := delegateLastUserMessage(source); lastID != "" && lastText == textForMessage {
		messageID = lastID
		requestKey = delegateRequestKey(source.ID, projectID, messageID, "")
		if res, ok := s.dedupedResult(d, requestKey); ok {
			return res, nil
		}
	}
	if !d.ProjectCanEditSource(projectID) {
		return nil, errors.New("项目仅允许只读，不能交办需要改动的模拟任务")
	}
	resolvedMessageID, err := delegateEnsureSourceMessage(d, source, messageID, textForMessage)
	if err != nil {
		return nil, err
	}
	messageID = resolvedMessageID
	delegateMarkSourceMessage(d, source.ID, messageID)
	if requestKey == "" {
		requestKey = delegateRequestKey(source.ID, projectID, messageID, "")
	}
	if res, ok := s.dedupedResult(d, requestKey); ok {
		return res, nil
	}

	coord := delegateCoordinatorSession(d, projectID)
	if coord == nil {
		return nil, errors.New("无法安排统筹会话")
	}
	// 先取稳定的任务号放进独立执行会话标题，同标题多任务在侧栏可区分。
	plannedTaskID := d.nextTaskID()
	execTitle := fmt.Sprintf("开发 · %s %s", plannedTaskID, delegateShortTitle(title, 16))
	exec, err := d.CreateExecutionSession(projectID, execTitle, coord.ID)
	if err != nil {
		return nil, fmt.Errorf("无法安排独立执行会话：%w", err)
	}
	task := d.CreateTaskFlow(title, projectID, exec.ID)
	if task == nil {
		delegateRemoveSession(d, exec.ID)
		return nil, errors.New("无法创建交办任务")
	}
	if task.ID != plannedTaskID {
		exec.Title = fmt.Sprintf("开发 · %s %s", task.ID, delegateShortTitle(title, 16))
	}
	for _, text := range criteria {
		d.AddTaskCriterion(task.ID, text)
	}
	ownerName := strings.TrimSpace(project.Name)
	if ownerName == "" {
		ownerName = projectID
	}
	task.OwnerID = projectID
	task.Owner = ownerName
	task.SessionID = exec.ID
	task.SessionLabel = exec.Title
	task.RelatedLabel = "统筹 / " + exec.Title
	task.SessionIcon = taskIconForSession(exec)
	task.Standard = strings.Join(criteria, "\n")
	task.Time = "刚刚"
	sourceTitle := strings.TrimSpace(source.Title)
	if sourceTitle == "" {
		sourceTitle = source.ID
	}
	appendTaskEvent(task, ContactMioID, "Mio",
		fmt.Sprintf("从对话「%s」交办给 %s，统筹「%s」安排独立执行会话「%s」", sourceTitle, ownerName, coord.Title, exec.Title),
		EventViewBoth)
	d.bump()

	binding := &DelegateBinding{
		ID:                   s.nextBindingID(),
		TaskID:               task.ID,
		ProjectID:            projectID,
		ProjectName:          ownerName,
		Origin:               delegateOriginForSession(source),
		SourceSessionID:      source.ID,
		SourceMessageID:      messageID,
		CoordinatorSessionID: coord.ID,
		ExecSessionID:        exec.ID,
		RequestKey:           requestKey,
		Title:                title,
		CreatedAt:            "刚刚",
	}
	s.Bindings = append(s.Bindings, binding)
	s.syncTaskProgress(task.ID)
	s.touch()
	return &DelegateChatResult{
		Created: true,
		Binding: binding,
		Task:    task,
		Reply:   delegateChatReply(task, false),
	}, nil
}

func (s *DelegateScene) removeBinding(id string) {
	if s == nil || id == "" {
		return
	}
	out := s.Bindings[:0]
	for _, b := range s.Bindings {
		if b != nil && b.ID == id {
			continue
		}
		out = append(out, b)
	}
	s.Bindings = out
}

func delegateRemoveSession(d *Demo, sessionID string) {
	if d == nil || sessionID == "" {
		return
	}
	out := d.Sessions[:0]
	for _, sess := range d.Sessions {
		if sess != nil && sess.ID == sessionID {
			continue
		}
		out = append(out, sess)
	}
	d.Sessions = out
}

func delegateChatReply(t *Task, deduped bool) string {
	if t == nil {
		return ""
	}
	if deduped {
		return fmt.Sprintf("本地模拟交办：该请求已派单到任务 %s「%s」，未重复创建任务或执行会话。仅本地模拟，不连接真实模型。",
			t.ID, t.Title)
	}
	done := 0
	for _, c := range t.Criteria {
		if c.Done {
			done++
		}
	}
	owner := strings.TrimSpace(t.Owner)
	if owner == "" {
		owner = t.OwnerID
	}
	return fmt.Sprintf("本地模拟交办：已创建任务 %s「%s」，负责人 %s，当前%s · 第 %d 轮，验收 %d/%d。执行会话「%s」独立推进，进度会回报到 Mio 和工程 Bot；未验收不结案。仅本地模拟，不连接真实模型。",
		t.ID, t.Title, owner, t.Status, roundAtLeastOne(t.Round), done, len(t.Criteria), p01Or(t.SessionLabel, t.SessionID))
}

// ChatTurn 处理一条来自输入器的本地聊天文本：普通文本只返回本地模拟回复且不
// 创建任何任务；显式交办命令才调用 DelegateChat 并返回交办结果与回复。
// Mio 主会话需用 ChatTurnForProject 传入明确选择的项目，不会悄悄派给首个项目。
func (s *DelegateScene) ChatTurn(sessionID, text string) DelegateChatReply {
	return s.ChatTurnForProject(sessionID, text, "")
}

// ChatTurnForProject 是带明确目标项目选择的聊天处理入口。项目会话会校验项目
// 归属，Mio 主会话必须显式传入 projectID。
func (s *DelegateScene) ChatTurnForProject(sessionID, text, projectID string) DelegateChatReply {
	raw := strings.TrimSpace(text)
	if _, ok := ParseDelegateText(raw); !ok {
		return DelegateChatReply{Reply: DelegateOrdinaryChatReply}
	}
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID: sessionID,
		ProjectID: projectID,
		Text:      raw,
	})
	if err != nil {
		return DelegateChatReply{Reply: "本地模拟交办未创建任务：" + err.Error(), Explicit: true}
	}
	return DelegateChatReply{
		Reply:    res.Reply,
		Task:     res.Task,
		Binding:  res.Binding,
		Created:  res.Created,
		Deduped:  res.Deduped,
		Explicit: true,
	}
}

// ---------------------------------------------------------------------------
// 后台推进与进度回报
// ---------------------------------------------------------------------------

// StartDelegatedTask 开始执行排队中的交办任务并同步回报；不触碰主会话草稿或生成状态。
// 只读项目不允许开始会产生模拟改动的执行。
func (s *DelegateScene) StartDelegatedTask(taskID string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !s.delegateTaskWritable(taskID) {
		return false
	}
	if !d.StartTask(taskID) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

// delegateTaskWritable 报告任务的所属项目是否仍允许产生模拟改动。
func (s *DelegateScene) delegateTaskWritable(taskID string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	b, ok := s.BindingForTask(taskID)
	if !ok || b == nil {
		return true
	}
	return d.ProjectCanEditSource(b.ProjectID)
}

// AdvanceDelegatedTask 在后台按确定性模拟推进一轮：排队先开始，再进行中模拟
// 提交进入待审查；不占用主聊的生成状态，重复调用幂等。
func (s *DelegateScene) AdvanceDelegatedTask(taskID string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !s.delegateTaskWritable(taskID) {
		return false
	}
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Status == TaskQueued {
		if !d.StartTask(taskID) {
			return false
		}
	}
	t = d.Task(taskID)
	if t == nil {
		return false
	}
	ok := false
	switch t.Status {
	case TaskDoing:
		ok = d.SimulateTaskExecution(taskID)
	case TaskReviewing, TaskAwaitingAcceptance, TaskDone:
		if rec := d.CurrentExecution(taskID); rec != nil && rec.SubmittedAt != "" {
			ok = true
		}
	default:
		ok = false
	}
	s.syncTaskProgress(taskID)
	return ok
}

// ReviewDelegatedTask 记录当前轮的独立审查结论（通过进入待验收，退回开启原
// 执行会话的下一轮返工）并同步回报。
func (s *DelegateScene) ReviewDelegatedTask(taskID string, passed bool, note string) bool {
	return s.ReviewDelegatedTaskRound(taskID, 0, passed, note)
}

// ReviewDelegatedTaskRound 按期望轮次记录独立审查结论；过期轮次不改变任务。
func (s *DelegateScene) ReviewDelegatedTaskRound(taskID string, round int, passed bool, note string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if round <= 0 {
		round = roundAtLeastOne(t.Round)
	}
	if !d.ReviewTask(taskID, round, passed, note) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

// ReturnDelegatedTask 退回当前任务：新流程任务开启原执行会话的下一轮返工并回报。
func (s *DelegateScene) ReturnDelegatedTask(taskID, reason string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if !d.ReturnTask(t.ID, reason) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

// AcceptDelegatedTask 按 TaskAcceptance 严格验收结案；未满足条件时返回 false
// 且不产生结案回报。
func (s *DelegateScene) AcceptDelegatedTask(taskID, note string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !d.AcceptTask(taskID, note) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

// PauseDelegatedTask、ResumeDelegatedTask、CancelDelegatedTask 与
// ReopenDelegatedTask 包装 #128 的严格流程并同步可能的回报。
func (s *DelegateScene) PauseDelegatedTask(taskID, reason string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !d.PauseTask(taskID, reason) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

func (s *DelegateScene) ResumeDelegatedTask(taskID string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !d.ResumeTask(taskID) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

func (s *DelegateScene) CancelDelegatedTask(taskID, reason string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !d.CancelTask(taskID, reason) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

func (s *DelegateScene) ReopenDelegatedTask(taskID, reason string) bool {
	d := s.demo()
	if d == nil {
		return false
	}
	if !d.ReopenTask(taskID, reason) {
		return false
	}
	s.syncTaskProgress(taskID)
	return true
}

// SyncTaskProgress 按任务当前的单台账本补齐尚未写入的进度回报；已存在的
// 去重键不会重复追加消息，适合直接走 #134 详情操作后调用。
func (s *DelegateScene) SyncTaskProgress(taskID string) bool {
	return s.syncTaskProgress(taskID)
}

func (s *DelegateScene) syncTaskProgress(taskID string) bool {
	if s == nil || s.app == nil {
		return false
	}
	binding, ok := s.BindingForTask(taskID)
	if !ok || binding == nil {
		return false
	}
	d := s.demo()
	if d == nil {
		return false
	}
	t := d.Task(binding.TaskID)
	if t == nil {
		return false
	}
	changed := false
	for _, cand := range s.pendingReports(d, binding, t) {
		if s.reportByKey(cand.key) != nil {
			continue
		}
		if s.emitReport(d, binding, t, cand) != nil {
			changed = true
		}
	}
	if changed {
		s.touch()
	}
	return changed
}

type delegateReportCandidate struct {
	key   string
	round int
	kind  string
	text  string
}

func (s *DelegateScene) pendingReports(d *Demo, binding *DelegateBinding, t *Task) []delegateReportCandidate {
	if d == nil || binding == nil || t == nil {
		return nil
	}
	var out []delegateReportCandidate
	add := func(round int, kind, text string) {
		out = append(out, delegateReportCandidate{
			key:   fmt.Sprintf("%s|r%d|%s", t.ID, round, kind),
			round: round,
			kind:  kind,
			text:  text,
		})
	}
	out = append(out, delegateReportCandidate{
		key:   t.ID + "|dispatched",
		round: 1,
		kind:  DelegateReportDispatched,
		text:  delegateReportText(d, binding, t, DelegateReportDispatched, 1, executionForRead(t)),
	})

	rounds := s.roundRecords(t)
	for _, rec := range rounds {
		if rec == nil {
			continue
		}
		round := roundAtLeastOne(rec.Round)
		if reason, reopened := delegateReopenReason(rec); reopened {
			add(round, DelegateReportReopened, delegateReportText(d, binding, t, DelegateReportReopened, round, recWithReason(rec, reason)))
		}
		if delegateRoundStarted(rec) {
			add(round, DelegateReportStarted, delegateReportText(d, binding, t, DelegateReportStarted, round, rec))
		}
		if strings.TrimSpace(rec.SubmittedAt) != "" {
			add(round, DelegateReportSubmitted, delegateReportText(d, binding, t, DelegateReportSubmitted, round, rec))
		}
		if delegateRoundReturned(rec) {
			add(round, DelegateReportReturned, delegateReportText(d, binding, t, DelegateReportReturned, round, rec))
		}
		if rec.State == ExecutionAccepted {
			add(round, DelegateReportAccepted, delegateReportText(d, binding, t, DelegateReportAccepted, round, rec))
		}
		if t.Status == TaskAwaitingAcceptance && round == roundAtLeastOne(t.Round) {
			add(round, DelegateReportAwaitingAcceptance, delegateReportText(d, binding, t, DelegateReportAwaitingAcceptance, round, rec))
		}
	}
	if t.Status == TaskCancelled {
		round := roundAtLeastOne(t.Round)
		add(round, DelegateReportCancelled, delegateReportText(d, binding, t, DelegateReportCancelled, round, executionForRead(t)))
	}
	return out
}

// recWithReason 返回带重新打开原因的记录副本，仅用于回报文本，不修改原记录。
func recWithReason(rec *TaskExecutionRecord, reason string) *TaskExecutionRecord {
	if rec == nil {
		return nil
	}
	c := *rec
	c.ReturnReason = reason
	return &c
}

func (s *DelegateScene) roundRecords(t *Task) []*TaskExecutionRecord {
	if t == nil {
		return nil
	}
	if t.Flow == nil || len(t.Flow.Executions) == 0 {
		return []*TaskExecutionRecord{executionForRead(t)}
	}
	out := make([]*TaskExecutionRecord, 0, len(t.Flow.Executions))
	for _, rec := range t.Flow.Executions {
		if rec != nil {
			out = append(out, rec)
		}
	}
	// 保持轮次升序；相同轮次按记录顺序。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Round < out[j-1].Round; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func delegateRoundStarted(rec *TaskExecutionRecord) bool {
	if rec == nil {
		return false
	}
	if strings.TrimSpace(rec.StartedAt) != "" {
		return true
	}
	switch rec.State {
	case ExecutionRunning, ExecutionSubmitted, ExecutionReviewPassed,
		ExecutionReviewFailed, ExecutionReturned, ExecutionAccepted:
		return true
	}
	return false
}

func delegateRoundReturned(rec *TaskExecutionRecord) bool {
	if rec == nil {
		return false
	}
	if rec.State == ExecutionReturned || rec.State == ExecutionReviewFailed {
		return true
	}
	if strings.TrimSpace(rec.ReturnReason) != "" {
		return true
	}
	return rec.Review != nil && !rec.Review.Passed
}

func delegateReopenReason(rec *TaskExecutionRecord) (string, bool) {
	if rec == nil {
		return "", false
	}
	for _, step := range rec.Steps {
		if step == nil || step.Kind != "reopen" {
			continue
		}
		reason := strings.TrimSpace(step.Text)
		reason = strings.TrimPrefix(reason, "重新打开任务")
		reason = strings.TrimSpace(strings.TrimLeft(reason, "：:"))
		return reason, true
	}
	return "", false
}

func delegateCheckCounts(rec *TaskExecutionRecord) (passed, total int) {
	if rec == nil {
		return 0, 0
	}
	for _, c := range rec.Checks {
		if c == nil {
			continue
		}
		total++
		if c.OK {
			passed++
		}
	}
	return passed, total
}

func delegateLastCommit(rec *TaskExecutionRecord) string {
	if rec == nil {
		return ""
	}
	for i := len(rec.Commits) - 1; i >= 0; i-- {
		if rec.Commits[i] != nil && strings.TrimSpace(rec.Commits[i].ID) != "" {
			return rec.Commits[i].ID
		}
	}
	return ""
}

func delegateReportText(d *Demo, binding *DelegateBinding, t *Task, kind string, round int, rec *TaskExecutionRecord) string {
	if t == nil {
		return ""
	}
	title := t.Title
	projectName := binding.ProjectName
	if projectName == "" {
		projectName = binding.ProjectID
	}
	if d != nil && binding.ProjectID != "" {
		if c := d.Contact(binding.ProjectID); c != nil && strings.TrimSpace(c.Name) != "" {
			projectName = c.Name
		}
	}
	execTitle := binding.ExecSessionID
	if d != nil {
		if sess := d.Session(binding.ExecSessionID); sess != nil {
			if strings.TrimSpace(sess.Title) != "" {
				execTitle = sess.Title
			}
		}
	}
	criteriaDone, criteriaTotal := 0, len(t.Criteria)
	for _, c := range t.Criteria {
		if c.Done {
			criteriaDone++
		}
	}
	checksPassed, checksTotal := delegateCheckCounts(rec)
	files, commits := 0, 0
	if rec != nil {
		files = len(rec.Files)
		commits = len(rec.Commits)
	}
	switch kind {
	case DelegateReportDispatched:
		return fmt.Sprintf("本地模拟交办：任务 %s「%s」已交给 %s，当前排队中 · 第 1 轮，统筹会话（%s）安排独立执行会话「%s」（%s），验收 %d/%d。仅本地模拟，不连接真实模型。",
			t.ID, title, projectName, binding.CoordinatorSessionID, execTitle, binding.ExecSessionID, criteriaDone, criteriaTotal)
	case DelegateReportReopened:
		reason := ""
		if rec != nil {
			reason = strings.TrimSpace(rec.ReturnReason)
		}
		text := fmt.Sprintf("本地模拟进度：任务 %s 已重新打开第 %d 轮，沿用原执行会话「%s」（%s），验收 %d/%d 已清零，当前排队中。",
			t.ID, round, execTitle, binding.ExecSessionID, criteriaDone, criteriaTotal)
		if reason != "" {
			text += "原因：" + reason + "。"
		}
		return text
	case DelegateReportStarted:
		return fmt.Sprintf("本地模拟进度：任务 %s 第 %d 轮开始执行，独立执行会话「%s」（%s），验收 %d/%d。",
			t.ID, round, execTitle, binding.ExecSessionID, criteriaDone, criteriaTotal)
	case DelegateReportSubmitted:
		text := fmt.Sprintf("本地模拟进度：任务 %s 第 %d 轮已提交独立审查，检查 %d/%d，改动文件 %d 个，提交 %d 个，验收 %d/%d。",
			t.ID, round, checksPassed, checksTotal, files, commits, criteriaDone, criteriaTotal)
		if commit := delegateLastCommit(rec); commit != "" {
			text += "模拟提交 " + commit + "。"
		}
		return text
	case DelegateReportReturned:
		reason := ""
		if rec != nil {
			reason = strings.TrimSpace(rec.ReturnReason)
			if reason == "" && rec.Review != nil {
				reason = strings.TrimSpace(rec.Review.Note)
			}
		}
		if reason == "" {
			reason = "需补充修改"
		}
		return fmt.Sprintf("本地模拟进度：任务 %s 第 %d 轮被退回：%s。沿用原执行会话「%s」（%s）与工作树 %s 开始第 %d 轮返工，验收标准已清零。",
			t.ID, round, reason, execTitle, binding.ExecSessionID, p01Or(recWorktree(rec, t), t.Worktree), round+1)
	case DelegateReportAwaitingAcceptance:
		return fmt.Sprintf("本地模拟回报：任务 %s 第 %d 轮已完成并通过独立审查，检查 %d/%d，验收 %d/%d。当前待站长验收，尚未结案。",
			t.ID, round, checksPassed, checksTotal, criteriaDone, criteriaTotal)
	case DelegateReportAccepted:
		return fmt.Sprintf("本地模拟回报：任务 %s 第 %d 轮已由站长验收结案，验收 %d/%d，检查 %d/%d。",
			t.ID, round, criteriaDone, criteriaTotal, checksPassed, checksTotal)
	case DelegateReportCancelled:
		reason := ""
		if t.Flow != nil {
			reason = strings.TrimSpace(t.Flow.CancelReason)
		}
		text := fmt.Sprintf("本地模拟进度：任务 %s 已取消，第 %d 轮停止推进。", t.ID, round)
		if reason != "" {
			text += "原因：" + reason + "。"
		}
		return text
	}
	return t.ID + " " + kind
}

func recWorktree(rec *TaskExecutionRecord, t *Task) string {
	if rec != nil && strings.TrimSpace(rec.Worktree) != "" {
		return rec.Worktree
	}
	if t != nil {
		return t.Worktree
	}
	return ""
}

func delegateBotSessionID(d *Demo, projectID string) string {
	if d == nil {
		return ""
	}
	if sess := d.PrimarySession(projectID); sess != nil {
		return sess.ID
	}
	return ""
}

func delegateReportTargets(d *Demo, binding *DelegateBinding) []string {
	if d == nil || binding == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || d.Session(id) == nil {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	add(binding.SourceSessionID)
	add(binding.ExecSessionID)
	add(SessionMioMain)
	if bot := d.PrimarySession(binding.ProjectID); bot != nil {
		add(bot.ID)
	}
	return out
}

func delegateMessageAuthor(d *Demo, sess *Session, projectID string) string {
	if sess != nil && sess.Kind == SessionKindMio {
		return "Mio"
	}
	if d != nil {
		if c := d.Contact(projectID); c != nil && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
	}
	return authorForSession(sess)
}

func (s *DelegateScene) emitReport(d *Demo, binding *DelegateBinding, t *Task, cand delegateReportCandidate) *DelegateReport {
	if s == nil || d == nil || binding == nil || t == nil {
		return nil
	}
	if s.reportByKey(cand.key) != nil {
		return nil
	}
	report := &DelegateReport{
		ID:              s.nextReportID(),
		TaskID:          t.ID,
		ProjectID:       binding.ProjectID,
		Round:           cand.round,
		Kind:            cand.kind,
		Text:            cand.text,
		Time:            "刚刚",
		SourceSessionID: binding.SourceSessionID,
		BotSessionID:    delegateBotSessionID(d, binding.ProjectID),
		ExecSessionID:   binding.ExecSessionID,
		DedupeKey:       cand.key,
		MessageIDs:      map[string]string{},
	}
	for _, sessionID := range delegateReportTargets(d, binding) {
		sess := d.Session(sessionID)
		if sess == nil {
			continue
		}
		msg := &Message{
			Origin: OriginMock,
			Author: delegateMessageAuthor(d, sess, binding.ProjectID),
			Time:   "刚刚",
			Blocks: []Block{prose(cand.text)},
			Kind:   MessageKindDelegateReport,
		}
		if d.AppendMessage(sessionID, msg) {
			report.DeliveredSessions = append(report.DeliveredSessions, sessionID)
			report.MessageIDs[sessionID] = msg.ID
		}
	}
	s.Reports = append(s.Reports, report)
	return report
}

// ---------------------------------------------------------------------------
// App 与 Demo 读取入口（供 #141/#143/#148 等后续模块复用）
// ---------------------------------------------------------------------------

// TaskBinding 返回任务对应的聊天交办绑定。
func (a *App) TaskBinding(taskID string) (*DelegateBinding, bool) {
	return delegateSceneFor(a).BindingForTask(taskID)
}

// TaskReports 返回任务的进度回报列表，供通知与用量等模块按稳定 ID 读取。
func (a *App) TaskReports(taskID string) []*DelegateReport {
	return delegateSceneFor(a).ReportsForTask(taskID)
}

// TaskProgress 返回任务统一进度快照（包含项目、会话、轮次与验收计数）。
func (a *App) TaskProgress(taskID string) (DelegateProgress, bool) {
	return delegateSceneFor(a).Progress(taskID)
}

// ProjectTaskBindings 返回项目下的全部聊天交办绑定。
func (a *App) ProjectTaskBindings(projectID string) []*DelegateBinding {
	return delegateSceneFor(a).BindingsForProject(projectID)
}

// SessionTaskBindings 返回与来源、统筹或执行会话相关的交办绑定。
func (a *App) SessionTaskBindings(sessionID string) []*DelegateBinding {
	return delegateSceneFor(a).BindingsForSession(sessionID)
}

// TaskProjectID 返回任务所属项目 Bot 的稳定编号；Mio 或无法归属时返回空串。
func (d *Demo) TaskProjectID(taskID string) string {
	if d == nil {
		return ""
	}
	return d.taskProjectID(d.Task(taskID))
}
