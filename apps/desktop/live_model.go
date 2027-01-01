package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func init() {
	registerLivePage(7, livePage07Draw)
	registerLivePage(15, livePage15Draw)
}

const liveModelLocalKey = "live.model.state"

type liveModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Thinking string `json:"thinking,omitempty"`
}

type liveModelOffer struct {
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	Thinking       []string `json:"thinking"`
	EstimateMicros int64    `json:"estimateMicros"`
}

type liveModelChoice struct {
	ID        string        `json:"id"`
	ProjectID *string       `json:"projectId"`
	Revision  int64         `json:"revision"`
	Role      string        `json:"role"`
	SessionID *string       `json:"sessionId"`
	Model     *liveModelRef `json:"model"`
}

type liveModelAllowed struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type liveModelPolicy struct {
	ID        string             `json:"id"`
	ProjectID *string            `json:"projectId"`
	Revision  int64              `json:"revision"`
	Allowed   []liveModelAllowed `json:"allowed"`
	Auto      bool               `json:"auto"`
}

type liveModelEffective struct {
	Model  *liveModelRef `json:"model"`
	Source string        `json:"source"`
}

type liveModelBudgetConfig struct {
	ID          string  `json:"id"`
	ProjectID   *string `json:"projectId"`
	Revision    int64   `json:"revision"`
	TaskID      *string `json:"taskId"`
	LimitMicros int64   `json:"limitMicros"`
	Policy      string  `json:"policy"`
	Threshold   int     `json:"threshold"`
}

type liveModelBudgetState struct {
	Limit        float64 `json:"limit"`
	Spent        float64 `json:"spent"`
	Reserved     float64 `json:"reserved"`
	Remaining    float64 `json:"remaining"`
	UnknownCalls int     `json:"unknownCalls"`
	Overspent    bool    `json:"overspent"`
	Policy       string  `json:"policy"`
	Scope        string  `json:"scope"`
	Key          string  `json:"key"`
	Month        *string `json:"month"`
	Projected    float64 `json:"projected"`
}

type liveModelBudgetGetResult struct {
	Config *liveModelBudgetConfig `json:"config"`
	State  *liveModelBudgetState  `json:"state"`
}

type liveModelUsageCost struct {
	Billed       float64 `json:"billed"`
	Estimated    float64 `json:"estimated"`
	UnknownCalls int     `json:"unknownCalls"`
	Complete     bool    `json:"complete"`
}

type liveModelUsageSummary struct {
	Cost             liveModelUsageCost `json:"cost"`
	Calls            int                `json:"calls"`
	Input            int64              `json:"input"`
	Output           int64              `json:"output"`
	DurationMs       int64              `json:"durationMs"`
	Reviews          int                `json:"reviews"`
	ReworkRounds     []int              `json:"reworkRounds"`
	RevisionRequests int                `json:"revisionRequests"`
}

type liveModelUsageItem struct {
	CallID        string   `json:"callId"`
	At            int64    `json:"at"`
	SessionID     *string  `json:"sessionId"`
	Round         *int     `json:"round"`
	Role          string   `json:"role"`
	Provider      *string  `json:"provider"`
	Model         *string  `json:"model"`
	ThinkingLevel *string  `json:"thinkingLevel"`
	Input         *int64   `json:"input"`
	Output        *int64   `json:"output"`
	DurationMs    *int64   `json:"durationMs"`
	Basis         string   `json:"basis"`
	CostTotal     *float64 `json:"costTotal"`
	TaskID        *string  `json:"taskId"`
	ProjectID     *string  `json:"projectId"`
}

type liveModelProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type liveModelRoleMeta struct {
	Key   string
	Title string
	Desc  string
}

var liveModelRoleOrder = []liveModelRoleMeta{
	{Key: "private", Title: "私人助手", Desc: "全局私人对话与日常事务"},
	{Key: "main", Title: "日常主聊", Desc: "直接对话与常规协作"},
	{Key: "listener", Title: "项目监听", Desc: "后台事件筛选与简短摘要"},
	{Key: "planner", Title: "项目统筹", Desc: "任务拆分、方案规划与推进"},
	{Key: "executor", Title: "任务执行", Desc: "代码改动与隔离任务执行"},
	{Key: "reviewer", Title: "独立审查", Desc: "与执行模型隔离的质量复核"},
}

func liveModelThinkingLabel(level string) string {
	switch level {
	case "off":
		return "关闭"
	case "minimal":
		return "极低"
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	case "xhigh":
		return "极高"
	case "":
		return "默认"
	default:
		return level
	}
}

func liveModelSourceLabel(source string) string {
	switch source {
	case "session":
		return "会话指定"
	case "project":
		return "项目覆盖"
	case "global":
		return "全局默认"
	default:
		return "未配置"
	}
}

func liveModelPolicyLabel(policy string) string {
	switch policy {
	case "notify":
		return "仅提醒"
	case "record":
		return "仅记录"
	case "block":
		return "超额暂停"
	default:
		return policy
	}
}

// liveModelState holds the cached service model, usage, and budget state for one App.
type liveModelState struct {
	lc *liveClient

	mu               sync.Mutex
	disposed         bool
	unsub            func()
	loadSeq          uint64
	scopeSeq         uint64
	lastConnected    bool
	lastRuntime      bool
	lastClientProjID string
	lastClientSessID string
	selectedProjID   string
	selectedSessID   string

	projects                                []liveModelProject
	sessions                                []liveSession
	catalog                                 []liveModelOffer
	catalogErr                              string
	catalogCode                             string
	globalChoices                           []liveModelChoice
	projectChoices                          []liveModelChoice
	globalChoicesReady, projectChoicesReady bool
	choicesErr                              string
	globalPolicy                            *liveModelPolicy
	projectPolicy                           *liveModelPolicy
	effective                               *liveModelEffective
	effectiveErr                            string

	budget       *liveModelBudgetGetResult
	budgetErr    string
	usageSummary *liveModelUsageSummary
	usageItems   []liveModelUsageItem
	usageErr     string

	actionMsg string
	actionErr bool

	// UI signals
	rev               *ui.Signal[uint64]
	budgetLimitInput  *ui.Signal[string]
	budgetThreshInput *ui.Signal[string]
	budgetPolicySig   *ui.Signal[string]
	budgetDirty       bool
	budgetWriting     bool
}

func liveModelStateOf(a *App, lc *liveClient) *liveModelState {
	if a == nil || lc == nil {
		return nil
	}
	if st, ok := a.locals[liveModelLocalKey].(*liveModelState); ok && st != nil && st.lc == lc {
		return st
	}
	snap := lc.Snapshot()
	st := &liveModelState{
		lc:                lc,
		lastClientProjID:  snap.ProjectID,
		lastClientSessID:  snap.SessionID,
		lastConnected:     snap.Status.Connected,
		lastRuntime:       snap.Status.Available,
		selectedProjID:    snap.ProjectID,
		selectedSessID:    snap.SessionID,
		rev:               ui.NewSignal(uint64(0)),
		budgetLimitInput:  ui.NewSignal("10.00"),
		budgetThreshInput: ui.NewSignal("80"),
		budgetPolicySig:   ui.NewSignal("notify"),
	}
	st.unsub = lc.SubscribeEvents(func(raw json.RawMessage) {
		var env struct {
			Type      string  `json:"type"`
			ProjectID *string `json:"projectId"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return
		}
		switch {
		case strings.HasPrefix(env.Type, "model."),
			strings.HasPrefix(env.Type, "usage."),
			strings.HasPrefix(env.Type, "budget."),
			strings.HasPrefix(env.Type, "project."),
			strings.HasPrefix(env.Type, "session."),
			strings.HasPrefix(env.Type, "service."):
			if env.ProjectID == nil || *env.ProjectID == st.currentProjectID() || strings.HasPrefix(env.Type, "project.") {
				st.refresh()
			}
		}
	})
	if lc.ctx != nil {
		go func(ctx context.Context, s *liveModelState) {
			<-ctx.Done()
			s.dispose()
		}(lc.ctx, st)
	}
	a.locals[liveModelLocalKey] = st
	st.refresh()
	return st
}

func (st *liveModelState) dispose() {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.disposed {
		st.mu.Unlock()
		return
	}
	st.disposed = true
	unsub := st.unsub
	st.unsub = nil
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveModelState) bump() {
	if st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *liveModelState) watch() uint64 {
	if st == nil || st.rev == nil {
		return 0
	}
	return st.rev.Get()
}

func (st *liveModelState) setFeedback(msg string, isErr bool) {
	st.mu.Lock()
	st.actionMsg = msg
	st.actionErr = isErr
	st.mu.Unlock()
	st.bump()
}

func (st *liveModelState) currentProjectID() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.selectedProjID
}

func (st *liveModelState) currentSessionID() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.selectedSessID
}

// watchClient follows the chat identity, not the project listing. A manual
// choice in settings survives page 7 ↔ 15 until the chat identity changes.
func (st *liveModelState) watchClient() {
	type source struct {
		project, session   string
		connected, runtime bool
	}
	ui.Watch(func() source {
		st.lc.Watch()
		snap := st.lc.Snapshot()
		return source{snap.ProjectID, snap.SessionID, snap.Status.Connected, snap.Status.Available}
	}, func(v, _ source) {
		st.mu.Lock()
		identityChanged := v.project != st.lastClientProjID || v.session != st.lastClientSessID
		statusChanged := v.connected != st.lastConnected || v.runtime != st.lastRuntime
		st.lastClientProjID, st.lastClientSessID = v.project, v.session
		st.lastConnected, st.lastRuntime = v.connected, v.runtime
		if identityChanged {
			st.switchScopeLocked(v.project, v.session)
		}
		st.mu.Unlock()
		if identityChanged || statusChanged {
			st.refresh()
		}
	})
}

func (st *liveModelState) switchScopeLocked(projectID, sessionID string) {
	st.scopeSeq++
	st.selectedProjID, st.selectedSessID = projectID, sessionID
	st.sessions, st.effective = nil, nil
	st.effectiveErr = ""
	st.projectChoices, st.projectPolicy = nil, nil
	st.projectChoicesReady = false
	st.budget, st.usageSummary, st.usageItems = nil, nil, nil
	st.budgetErr, st.usageErr, st.actionMsg = "", "", ""
	st.budgetDirty, st.budgetWriting = false, false
}

// Read cursors in the selected scope only. The contract caps each page at 100.
func readLiveModelPages[T any](st *liveModelState, seq uint64, method, projectID string, done func([]T, error)) {
	var all []T
	var request func(int64)
	request = func(after int64) {
		st.lc.Call(method, projectID, map[string]any{"limit": 100, "after": after}, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			current := !st.disposed && seq == st.loadSeq
			st.mu.Unlock()
			if !current {
				return
			}
			var page struct {
				Items []T    `json:"items"`
				Next  *int64 `json:"next"`
			}
			if err == nil {
				err = json.Unmarshal(raw, &page)
			}
			if err != nil {
				done(nil, err)
				return
			}
			all = append(all, page.Items...)
			if page.Next == nil {
				done(all, nil)
			} else if *page.Next > after && len(page.Items) != 0 {
				request(*page.Next)
			} else {
				done(nil, fmt.Errorf("%s 分页游标无效", method))
			}
		})
	}
	request(0)
}

func (st *liveModelState) readChoices(seq uint64, projectID string) {
	readLiveModelPages(st, seq, "model.list", projectID, func(items []liveModelChoice, err error) {
		st.mu.Lock()
		if seq != st.loadSeq {
			st.mu.Unlock()
			return
		}
		if projectID == "" {
			st.globalChoices, st.globalChoicesReady = items, err == nil
		} else {
			st.projectChoices, st.projectChoicesReady = items, err == nil
		}
		if err != nil {
			st.choicesErr = "无法读取模型配置，请重试。"
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveModelState) refresh() {
	if st == nil || st.lc == nil {
		return
	}
	snap := st.lc.Snapshot()
	st.mu.Lock()
	if st.disposed {
		st.mu.Unlock()
		return
	}
	st.loadSeq++
	seq := st.loadSeq
	projID := st.selectedProjID
	st.choicesErr = ""
	st.mu.Unlock()
	st.bump()

	if !snap.Status.Connected {
		return
	}

	// The project list only supplies choices, never a default project.
	readLiveModelPages(st, seq, "project.list", "", func(items []liveModelProject, err error) {
		st.mu.Lock()
		if st.loadSeq == seq && err == nil {
			st.projects = items
		}
		st.mu.Unlock()
		st.bump()
	})

	// Load catalog
	st.lc.Call("model.catalog", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.loadSeq != seq {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.catalog = nil
			st.catalogErr = err.Error()
			st.catalogCode = miosvc.Code(err)
		} else {
			var offers []liveModelOffer
			if uErr := json.Unmarshal(raw, &offers); uErr != nil {
				st.catalog = nil
				st.catalogErr = uErr.Error()
				st.catalogCode = ""
			} else {
				st.catalog = offers
				st.catalogErr = ""
				st.catalogCode = ""
			}
		}
		st.mu.Unlock()
		st.bump()
	})

	st.readChoices(seq, "")

	// Load global model.policyGet
	st.lc.Call("model.policyGet", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var pol *liveModelPolicy
		if len(raw) > 0 && string(raw) != "null" {
			var p liveModelPolicy
			if json.Unmarshal(raw, &p) == nil {
				pol = &p
			}
		}
		st.mu.Lock()
		if st.loadSeq == seq {
			st.globalPolicy = pol
		}
		st.mu.Unlock()
		st.bump()
	})

	st.refreshProjectScoped(seq, projID)
}

func (st *liveModelState) fetchEffective(seq uint64, projID, sessID string) {
	if st == nil || st.lc == nil || sessID == "" {
		return
	}
	st.lc.Call("model.effective", projID, map[string]any{"sessionId": sessID}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.loadSeq != seq || st.selectedProjID != projID || st.selectedSessID != sessID {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.effective = nil
			st.effectiveErr = "请重试，或选择其他会话。"
		} else {
			var eff liveModelEffective
			if uErr := json.Unmarshal(raw, &eff); uErr != nil {
				st.effective = nil
				st.effectiveErr = "请重试。"
			} else {
				st.effective = &eff
				st.effectiveErr = ""
			}
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveModelState) refreshProjectScoped(seq uint64, projID string) {
	// A project change selects a session only from that project's records.
	// An explicit chat/session ID is never silently replaced with another one.
	readLiveModelPages(st, seq, "session.list", projID, func(items []liveSession, err error) {
		st.mu.Lock()
		if st.loadSeq != seq || st.selectedProjID != projID {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.effective, st.effectiveErr = nil, "无法读取当前作用域的会话。"
			st.mu.Unlock()
			st.bump()
			return
		}
		var mainID, target string
		st.sessions = nil
		for _, session := range items {
			id := ""
			if session.ProjectID != nil {
				id = *session.ProjectID
			}
			if id != projID {
				continue
			}
			st.sessions = append(st.sessions, session)
			if session.ID == st.selectedSessID {
				target = session.ID
			}
			if session.Role == "main" && !session.Archived {
				mainID = session.ID
			}
		}
		if st.selectedSessID == "" {
			target = mainID
			if target == "" && len(st.sessions) != 0 {
				target = st.sessions[0].ID
			}
			st.selectedSessID = target
		}
		if target == "" {
			st.effective, st.effectiveErr = nil, "当前作用域没有匹配的会话。"
		} else {
			st.effectiveErr = ""
		}
		st.mu.Unlock()
		st.bump()
		st.fetchEffective(seq, projID, target)
	})

	if projID == "" {
		return
	}

	st.readChoices(seq, projID)

	// Project policy
	st.lc.Call("model.policyGet", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var pol *liveModelPolicy
		if len(raw) > 0 && string(raw) != "null" {
			var p liveModelPolicy
			if json.Unmarshal(raw, &p) == nil {
				pol = &p
			}
		}
		st.mu.Lock()
		if st.loadSeq == seq && st.selectedProjID == projID {
			st.projectPolicy = pol
		}
		st.mu.Unlock()
		st.bump()
	})

	// Project budget.get
	st.lc.Call("budget.get", projID, map[string]any{"taskId": nil}, "", func(raw json.RawMessage, err error) {
		var res liveModelBudgetGetResult
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		st.mu.Lock()
		if st.loadSeq != seq || st.selectedProjID != projID {
			st.mu.Unlock()
			return
		}
		st.budget, st.budgetErr = nil, ""
		if err != nil {
			st.budgetErr = "请重试。"
		} else {
			st.budget = &res
		}
		prefill := err == nil && !st.budgetDirty && !st.budgetWriting
		st.mu.Unlock()
		if prefill {
			limit, threshold, policy := "", "80", "notify"
			if res.Config != nil {
				limit = liveModelBudgetAmount(res.Config.LimitMicros)
				threshold, policy = strconv.Itoa(res.Config.Threshold), res.Config.Policy
			}
			st.budgetLimitInput.Set(limit)
			st.budgetThreshInput.Set(threshold)
			st.budgetPolicySig.Set(policy)
		}
		st.bump()
	})

	// Project usage.summary
	st.lc.Call("usage.summary", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.loadSeq != seq || st.selectedProjID != projID {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.usageSummary = nil
			st.usageErr = "请重试。"
		} else {
			var sum liveModelUsageSummary
			if uErr := json.Unmarshal(raw, &sum); uErr != nil {
				st.usageSummary = nil
				st.usageErr = "请重试。"
			} else {
				st.usageSummary = &sum
				st.usageErr = ""
			}
		}
		st.mu.Unlock()
		st.bump()
	})

	// Project usage.list
	st.lc.Call("usage.list", projID, map[string]any{"limit": 30}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res struct {
			Items []liveModelUsageItem `json:"items"`
		}
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.loadSeq == seq && st.selectedProjID == projID {
				st.usageItems = res.Items
			}
			st.mu.Unlock()
			st.bump()
		}
	})
}

func (st *liveModelState) selectProject(projID string) {
	st.mu.Lock()
	if st.selectedProjID == projID {
		st.mu.Unlock()
		return
	}
	sessionID := ""
	if projID == st.lastClientProjID {
		sessionID = st.lastClientSessID
	} else if projID == "" {
		sessionID = liveDefaultSession
	}
	st.switchScopeLocked(projID, sessionID)
	st.mu.Unlock()
	st.refresh()
}

func (st *liveModelState) selectSession(sessID string) {
	st.mu.Lock()
	if st.selectedSessID == sessID {
		st.mu.Unlock()
		return
	}
	st.scopeSeq++
	st.selectedSessID = sessID
	st.effective, st.effectiveErr, st.actionMsg = nil, "", ""
	st.budgetWriting = false
	st.mu.Unlock()
	st.refresh()
}

// A late mutation reply must not change the status of another view/scope.
func (st *liveModelState) mutationScope(projectID, sessionID string) (uint64, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.scopeSeq, !st.disposed && st.selectedProjID == projectID &&
		(sessionID == "" || st.selectedSessID == sessionID)
}

func (st *liveModelState) sameMutationScope(seq uint64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return !st.disposed && st.scopeSeq == seq
}

func (st *liveModelState) setRoleModel(projID, role, sessID string, model *liveModelRef, revision int64) {
	if st == nil || st.lc == nil {
		return
	}
	scope, ok := st.mutationScope(projID, sessID)
	if !ok || !st.lc.Snapshot().Status.Connected {
		return
	}
	var sid *string
	if strings.TrimSpace(sessID) != "" {
		s := strings.TrimSpace(sessID)
		sid = &s
	}
	params := map[string]any{
		"role":      role,
		"sessionId": sid,
		"revision":  revision,
		"model":     model,
	}
	st.lc.Call("model.set", projID, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		if !st.sameMutationScope(scope) {
			return
		}
		if err != nil {
			st.setFeedback("未保存模型"+liveModelWriteError(err), true)
			st.refresh()
			return
		}
		if model == nil {
			st.setFeedback("已清除该层级模型覆盖，恢复继承", false)
		} else {
			st.setFeedback("已保存模型："+model.Provider+" / "+model.Model, false)
		}
		st.refresh()
	})
}

func (st *liveModelState) savePolicy(projID string, allowed []liveModelAllowed, auto bool, revision int64) {
	if st == nil || st.lc == nil {
		return
	}
	scope, ok := st.mutationScope(projID, "")
	if !ok {
		return
	}
	params := map[string]any{
		"allowed":  allowed,
		"auto":     auto,
		"revision": revision,
	}
	st.lc.Call("model.policy", projID, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		if !st.sameMutationScope(scope) {
			return
		}
		if err != nil {
			st.setFeedback("未保存选型规则"+liveModelWriteError(err), true)
			st.refresh()
			return
		}
		st.setFeedback("已保存模型允许清单与自动选型规则", false)
		st.refresh()
	})
}

func liveModelWriteError(err error) string {
	switch miosvc.Code(err) {
	case "CONFLICT":
		return "：配置已更新，请核对后重试。"
	case "FORBIDDEN", "UNAUTHENTICATED":
		return "：当前没有操作权限。"
	default:
		return "，请重试。"
	}
}

// Budget amounts are integral microdollars on the wire, within the service's
// safe integer range. Avoid rounding a small or overflowing input into a write.
func parseLiveModelBudgetAmount(text string) (int64, bool) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(text), ".")
	if whole == "" || len(frac) > 6 {
		return 0, false
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	micros, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 6-len(frac)), 10, 64)
	return micros, err == nil && micros > 0 && micros <= 1<<53-1
}

func liveModelBudgetAmount(micros int64) string {
	amount := strings.TrimRight(fmt.Sprintf("%d.%06d", micros/1e6, micros%1e6), "0")
	if strings.HasSuffix(amount, ".") {
		return amount + "00"
	}
	return amount
}

func (st *liveModelState) beginBudgetWrite(projID string) (scope uint64, revision int64, ok bool) {
	if projID == "" || !st.lc.Snapshot().Status.Connected {
		return 0, 0, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.disposed || st.selectedProjID != projID || st.budget == nil || st.budgetWriting {
		return 0, 0, false
	}
	if st.budget.Config != nil {
		revision = st.budget.Config.Revision
	}
	st.budgetWriting = true
	return st.scopeSeq, revision, true
}

func (st *liveModelState) finishBudgetWrite(scope uint64, message string, err error, saved bool) {
	st.mu.Lock()
	if st.disposed || st.scopeSeq != scope {
		st.mu.Unlock()
		return
	}
	st.budgetWriting = false
	if err == nil {
		// Wait for a fresh server revision before accepting another write.
		st.budget = nil
		if saved {
			st.budgetDirty = false
		}
	}
	st.mu.Unlock()
	if err != nil {
		st.setFeedback(message+"失败"+liveModelWriteError(err), true)
		if miosvc.Code(err) == "CONFLICT" {
			st.refresh()
		}
		return
	}
	if saved {
		st.setFeedback("已保存项目月度预算", false)
	} else {
		st.setFeedback("已请求解除暂停，服务将重新核验额度", false)
	}
	st.refresh()
}

func (st *liveModelState) saveBudget(projID string) {
	if projID == "" {
		st.setFeedback("请先选择项目后再保存预算", true)
		return
	}
	limitMicros, ok := parseLiveModelBudgetAmount(st.budgetLimitInput.Peek())
	if !ok {
		st.setFeedback("请输入大于 0 的有效美元金额，最多 6 位小数", true)
		return
	}
	thresh, err := strconv.Atoi(strings.TrimSpace(st.budgetThreshInput.Peek()))
	if err != nil || thresh < 1 || thresh > 100 {
		st.setFeedback("提醒阈值请输入 1 到 100 的整数百分比", true)
		return
	}
	policy := st.budgetPolicySig.Peek()
	scope, rev, ok := st.beginBudgetWrite(projID)
	if !ok {
		return
	}
	params := map[string]any{
		"taskId":      nil,
		"revision":    rev,
		"limitMicros": limitMicros,
		"threshold":   thresh,
		"policy":      policy,
	}
	st.bump()
	st.lc.Call("budget.set", projID, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.finishBudgetWrite(scope, "保存预算", err, true)
	})
}

func (st *liveModelState) releaseBudget(projID string) {
	scope, _, ok := st.beginBudgetWrite(projID)
	if !ok {
		return
	}
	st.bump()
	st.lc.Call("budget.release", projID, map[string]any{"taskId": nil}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.finishBudgetWrite(scope, "解除暂停", err, false)
	})
}

// --- Shared helpers for availability, inheritance, and formatting ---

func liveEffectiveAllowed(globalPol, projPol *liveModelPolicy) ([]liveModelAllowed, bool) {
	var gAllowed, pAllowed []liveModelAllowed
	var hasG, hasP bool
	if globalPol != nil && globalPol.Allowed != nil {
		gAllowed = globalPol.Allowed
		hasG = true
	}
	if projPol != nil && projPol.Allowed != nil {
		pAllowed = projPol.Allowed
		hasP = true
	}
	if hasG && hasP {
		out := make([]liveModelAllowed, 0)
		for _, g := range gAllowed {
			for _, p := range pAllowed {
				if g.Provider == p.Provider && g.Model == p.Model {
					out = append(out, g)
					break
				}
			}
		}
		return out, true
	}
	if hasP {
		return pAllowed, true
	}
	if hasG {
		return gAllowed, true
	}
	return nil, false
}

func liveCheckModelAvailable(ref *liveModelRef, catalog []liveModelOffer, allowed []liveModelAllowed, hasAllowed bool) (bool, string) {
	if ref == nil {
		return true, ""
	}
	var found *liveModelOffer
	for i := range catalog {
		if catalog[i].Provider == ref.Provider && catalog[i].Model == ref.Model {
			found = &catalog[i]
			break
		}
	}
	if found == nil {
		return false, "模型不在当前运行时目录中"
	}
	if hasAllowed {
		inList := false
		for _, a := range allowed {
			if a.Provider == ref.Provider && a.Model == ref.Model {
				inList = true
				break
			}
		}
		if !inList {
			return false, "模型不在允许清单内"
		}
	}
	if ref.Thinking != "" {
		okThink := false
		for _, t := range found.Thinking {
			if t == ref.Thinking {
				okThink = true
				break
			}
		}
		if !okThink {
			return false, "所选推理档位不受当前模型支持"
		}
	}
	return true, ""
}

func liveFindChoice(choices []liveModelChoice, role string, sessionID string) *liveModelChoice {
	for i := range choices {
		c := &choices[i]
		if c.Role != role {
			continue
		}
		if sessionID == "" && c.SessionID == nil {
			return c
		}
		if sessionID != "" && c.SessionID != nil && *c.SessionID == sessionID {
			return c
		}
	}
	return nil
}

func liveModelFormatUSD(v float64) string {
	if v == 0 {
		return "$0.00"
	}
	if math.Abs(v) < 0.01 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

func liveModelConnectionBanner(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	catalogErr := st.catalogErr
	catalogCode := st.catalogCode
	catalogLen := len(st.catalog)
	choicesErr := st.choicesErr
	msg := st.actionMsg
	msgErr := st.actionErr
	st.mu.Unlock()

	if !snap.Status.Connected {
		tone := kitToneWarn
		title := "未连接到本机 Mio 服务"
		detail := "请重新连接。"
		if snap.Status.Connecting {
			title = "正在连接本机 Mio 服务"
			detail = ""
		} else if snap.Status.LastError != "" {
			tone = kitToneErr
			detail = "本机服务未响应或未授权。"
		}
		if detail != "" {
			title += " · " + detail
		}
		liveModelNoticeBox(tone, title, "重新连接", func() {
			lc.Refresh()
			st.refresh()
		}, c)
	} else if !snap.Status.Available {
		liveModelNoticeBox(kitToneWarn, "无运行时 · Pi 或模型目录暂不可用。", "刷新状态", func() {
			lc.Refresh()
			st.refresh()
		}, c)
	} else if catalogErr != "" {
		message := "无法读取 Pi 模型目录"
		if catalogCode == "UNAVAILABLE" {
			message = "Pi 模型目录暂不可用"
		}
		liveModelNoticeBox(kitToneErr, message, "重试", func() {
			st.refresh()
		}, c)
	} else if catalogLen == 0 {
		liveModelNoticeBox(kitToneWarn, "无可用模型 · Pi 已连接，目录为空。", "刷新目录", func() {
			st.refresh()
		}, c)
	}

	if snap.Status.Connected && choicesErr != "" {
		liveModelNoticeBox(kitToneErr, choicesErr, "重读模型配置", st.refresh, c)
	}
	if strings.TrimSpace(msg) != "" {
		tone := kitToneOK
		if msgErr {
			tone = kitToneErr
		}
		liveModelNoticeBox(tone, msg, "", nil, c)
	}
}

func liveModelNoticeBox(tone kitTone, text, btnLabel string, onBtn func(), c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(10, 12), s.Radius(kitRadiusSmall), s.Background(c.Well),
		s.BorderWidth(1), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			kitDot(false, tone)
			ui.Text(text).Style(
				s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.LineHeight(1.5), s.TextColor(kitToneText(false, tone)), s.FontFeatures("tnum"),
			)
		})
		if btnLabel != "" && onBtn != nil {
			kitButton(false, kitBtnSecondary, btnLabel, onBtn)
		}
	})
}

// --- Page 7: 角色与推理（实时服务接入） ---

func livePage07Draw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveModelStateOf(a, lc)
	st.watchClient()
	c := palette(false)

	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(36, 40, 160),
		s.Background(c.Card), s.Font(p07FontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
		).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				_ = st.watch()
				liveP07Head(lc, st, c)
				liveModelConnectionBanner(lc, st, c)
				liveP07EffectiveBox(lc, st, c)
				liveP07RoleRows(lc, st, c)
				liveP07Foot(a, st, c)
			})
		})
	})
}

func liveP07Head(lc *liveClient, st *liveModelState, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("角色与推理").Style(
				s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("从 Pi 选择模型，查看会话继承来源。").Style(
				s.FontSize(kitFont(13)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		ui.Row().Style(
			s.Padding(2), s.Radius(7), s.Background(p07Wash(0.04)),
			s.NoShrink(true), s.Align(s.Center),
		).Children(func() {
			st.mu.Lock()
			projects := append([]liveModelProject(nil), st.projects...)
			curProj := st.selectedProjID
			st.mu.Unlock()

			labels := []string{"全局默认"}
			projIDs := []string{""}
			for _, p := range projects {
				name := strings.TrimSpace(p.Name)
				if name == "" {
					name = p.ID
				}
				labels = append(labels, name)
				projIDs = append(projIDs, p.ID)
			}
			for i, name := range labels {
				pid := projIDs[i]
				selected := pid == curProj
				btnStyle := []s.Attr{
					s.Height(24), s.Padding(0, 10), s.Radius(5),
					s.Cursor(s.CursorPointer), s.FontSize(kitFont(12)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Subtle), p07Motion,
					s.Hover(s.TextColor(c.Muted)),
					s.Pressed(s.Background(p07Wash(0.06))),
				}
				if selected {
					btnStyle = append(btnStyle, s.Background(c.Elevated), s.TextColor(c.Ink))
				}
				ui.ButtonBase().Label(name).Role(ui.RoleTab).Selected(selected).Style(btnStyle...).OnClick(func() {
					st.selectProject(pid)
				}).Children(func() {
					ui.Text(name).Style(s.SingleLine(true))
				})
			}
		})
	})
}

func liveP07EffectiveBox(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	if !snap.Status.Connected {
		return
	}
	st.mu.Lock()
	sessions := append([]liveSession(nil), st.sessions...)
	sessID := st.selectedSessID
	projID := st.selectedProjID
	eff := st.effective
	effErr := st.effectiveErr
	catalog := append([]liveModelOffer(nil), st.catalog...)
	gPol := st.globalPolicy
	pPol := st.projectPolicy
	pChoices := append([]liveModelChoice(nil), st.projectChoices...)
	gChoices := append([]liveModelChoice(nil), st.globalChoices...)
	choicesReady := st.globalChoicesReady && (projID == "" || st.projectChoicesReady)
	st.mu.Unlock()

	allowed, hasAllowed := liveEffectiveAllowed(gPol, pPol)

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(10), s.Background(c.Well),
		s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Column().Style(s.MinWidth(0)).Children(func() {
				ui.Text("会话实际生效与继承核对").Style(
					s.FontSize(kitFont(13)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
				)
				ui.Text("会话指定 → 项目覆盖 → 全局默认 → Pi 默认").Style(
					s.FontSize(kitFont(12)), s.TextColor(c.Subtle), s.MarginTop(2),
				)
			})
			if len(sessions) > 0 {
				sessOpts := make([]p07Choice, 0, len(sessions))
				for _, ss := range sessions {
					lbl := ss.Title
					if strings.TrimSpace(lbl) == "" {
						lbl = ss.ID
					}
					if ss.Role != "" {
						lbl += " (" + ss.Role + ")"
					}
					sessOpts = append(sessOpts, p07Choice{Value: ss.ID, Label: lbl})
				}
				sessSig := ui.NewSignal(sessID)
				lastSess := sessID
				ui.Watch(sessSig.Get, func(next, _ string) {
					if next == "" || next == lastSess {
						return
					}
					lastSess = next
					if next != st.currentSessionID() {
						st.selectSession(next)
					}
				})
				p07Select(sessSig, "核对会话", sessOpts, 180, c)
			}
		})

		if effErr != "" {
			ui.Text("无法读取会话生效模型："+effErr).Style(
				s.FontSize(kitFont(12)), s.TextColor(kitToneText(false, kitToneErr)),
			)
			return
		}
		if eff == nil {
			ui.Text("正在读取会话模型……").Style(
				s.FontSize(kitFont(12)), s.TextColor(c.Subtle),
			)
			return
		}

		srcLabel := liveModelSourceLabel(eff.Source)
		modelLabel := "由 Pi 默认模型或执行者选型规则决定"
		if eff.Model == nil {
			srcLabel = "无显式覆盖"
		}
		availOK := true
		availReason := ""
		if eff.Model != nil {
			modelLabel = eff.Model.Provider + " / " + eff.Model.Model
			if eff.Model.Thinking != "" {
				modelLabel += " · 推理 " + liveModelThinkingLabel(eff.Model.Thinking)
			}
			if snap.Status.Available && catalog != nil {
				availOK, availReason = liveCheckModelAvailable(eff.Model, catalog, allowed, hasAllowed)
			}
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			p07RowText("当前生效："+modelLabel, "继承来源："+srcLabel, c)
			if !availOK && availReason != "" {
				ui.Text("不可用模型："+availReason).Style(
					s.FontSize(kitFont(12)), s.TextColor(kitToneText(false, kitToneWarn)),
				)
			}
		})
		if !choicesReady {
			return
		}
		var role string
		for _, session := range sessions {
			if session.ID == sessID {
				role = session.Role
				if role == "topic" {
					role = "private"
				}
				break
			}
		}
		if role == "" || (projID != "" && role == "private") {
			return
		}
		choices := gChoices
		if projID != "" {
			choices = pChoices
		}
		choice := liveFindChoice(choices, role, sessID)
		var configured *liveModelRef
		var revision int64
		if choice != nil {
			configured, revision = choice.Model, choice.Revision
		}
		liveModelEditor("会话", configured, catalog, allowed, hasAllowed, snap.Status.Available, func(model *liveModelRef) {
			st.setRoleModel(projID, role, sessID, model, revision)
		}, c)
	})
}

// An editor only changes local selection until Save. Inherit explicitly writes
// null; closing the editor or changing scope never writes a configuration.
func liveModelEditor(label string, configured *liveModelRef, catalog []liveModelOffer,
	allowed []liveModelAllowed, hasAllowed, available bool, save func(*liveModelRef), c Colors) {
	offers := make([]liveModelOffer, 0, len(catalog))
	options := []p07Choice{{Value: "", Label: "选择 Pi 模型"}}
	var initialModel, initialThinking string
	if available {
		for _, offer := range catalog {
			ref := liveModelRef{Provider: offer.Provider, Model: offer.Model}
			if ok, _ := liveCheckModelAvailable(&ref, catalog, allowed, hasAllowed); !ok {
				continue
			}
			key := strconv.Itoa(len(offers))
			offers = append(offers, offer)
			options = append(options, p07Choice{Value: key, Label: offer.Provider + " / " + offer.Model})
			if configured != nil && configured.Provider == offer.Provider && configured.Model == offer.Model {
				initialModel = key
				for _, level := range offer.Thinking {
					if level == configured.Thinking {
						initialThinking = level
					}
				}
			}
		}
	}
	open := ui.NewSignal(false)
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		if len(offers) != 0 {
			kitButton(false, kitBtnSecondary, "修改"+label+"模型", func() { open.Set(true) }).Expanded(open)
		}
		if configured != nil {
			kitButton(false, kitBtnSecondary, label+"恢复继承", func() {
				open.Set(false)
				save(nil)
			})
		}
	})
	ui.Show(open.Get, func() {
		pick := ui.NewSignal(initialModel)
		ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.PaddingTop(6)).Children(func() {
			p07Select(pick, label+"模型", options, 168, c)
			ui.Dynamic(func() {
				selected := pick.Get()
				index, err := strconv.Atoi(selected)
				valid := err == nil && index >= 0 && index < len(offers)
				thinking := ui.NewSignal("")
				var offer liveModelOffer
				if valid {
					offer = offers[index]
					if selected == initialModel {
						thinking.Set(initialThinking)
					}
					levels := []p07Choice{{Value: "", Label: "默认"}}
					for _, level := range offer.Thinking {
						levels = append(levels, p07Choice{Value: level, Label: liveModelThinkingLabel(level)})
					}
					if len(levels) > 1 {
						p07Select(thinking, label+"推理档位", levels, 108, c)
					}
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					kitButton(false, kitBtnSecondary, "取消", func() { open.Set(false) })
					kitButton(false, kitBtnPrimary, "保存模型", func() {
						if !valid {
							return
						}
						model := &liveModelRef{Provider: offer.Provider, Model: offer.Model, Thinking: thinking.Peek()}
						open.Set(false)
						save(model)
					}).Disabled(!valid)
				})
			})
		})
	})
}

func liveP07RoleRows(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	projID := st.selectedProjID
	catalog := st.catalog
	gChoices, pChoices := st.globalChoices, st.projectChoices
	gPol, pPol := st.globalPolicy, st.projectPolicy
	choicesReady := st.globalChoicesReady && (projID == "" || st.projectChoicesReady)
	st.mu.Unlock()
	if !snap.Status.Connected || !choicesReady {
		return
	}
	allowed, hasAllowed := liveEffectiveAllowed(gPol, pPol)
	scopeChoices := gChoices
	if projID != "" {
		scopeChoices = pChoices
	}

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for _, role := range liveModelRoleOrder {
			if projID != "" && role.Key == "private" {
				continue
			}
			choice := liveFindChoice(scopeChoices, role.Key, "")
			var selected *liveModelRef
			var revision int64
			if choice != nil {
				selected, revision = choice.Model, choice.Revision
			}
			source, shown := "沿用 Pi 默认", selected
			if selected != nil {
				if projID == "" {
					source = "全局默认"
				} else {
					source = "项目覆盖"
				}
			} else if projID != "" {
				if global := liveFindChoice(gChoices, role.Key, ""); global != nil && global.Model != nil {
					source, shown = "继承全局", global.Model
				}
			}
			ui.Column().Style(p07RowStyle(c), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(7)).Children(func() {
				p07RowText(role.Title, role.Desc, c)
				if shown != nil {
					source += "：" + shown.Provider + " / " + shown.Model + " · " + liveModelThinkingLabel(shown.Thinking)
					if snap.Status.Available && catalog != nil {
						if ok, why := liveCheckModelAvailable(shown, catalog, allowed, hasAllowed); !ok {
							source += " · 不可用模型：" + why
						}
					}
				}
				ui.Text(source).Style(s.FontSize(kitFont(12)), s.TextColor(c.Muted), s.LineHeight(1.5))
				liveModelEditor(role.Title, selected, catalog, allowed, hasAllowed, snap.Status.Available, func(model *liveModelRef) {
					st.setRoleModel(projID, role.Key, "", model, revision)
				}, c)
			})
		}
	})
}

func liveP07Foot(a *App, st *liveModelState, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingTop(12),
	).Children(func() {
		kitButton(false, kitBtnSecondary, "刷新模型", func() {
			st.refresh()
		})
		budget := ui.ButtonBase().Label("查看用量与预算")
		budget.Style(
			s.Height(32), s.Padding(0), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent), s.FontSize(kitFont(12)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), p07Motion,
			s.Hover(s.TextColor(c.Muted), s.Underline(true)),
		).OnClick(func() { a.GoTo(15) })
		budget.Children(func() {
			ui.Text("查看用量与预算").Style(s.SingleLine(true))
		})
	})
}

// --- Page 15: 服务用量与预算（实时服务接入） ---

func livePage15Draw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveModelStateOf(a, lc)
	st.watchClient()
	c := palette(false)

	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(32, 40, 48),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
		).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				_ = st.watch()
				liveP15Head(a, st, c)
				liveModelConnectionBanner(lc, st, c)
				liveP15CatalogAndPolicy(lc, st, c)
				liveP15BudgetSection(lc, st, c)
				liveP15UsageSection(lc, st, c)
			})
		})
	})
}

func liveP15Head(a *App, st *liveModelState, c Colors) {
	st.mu.Lock()
	projects := append([]liveModelProject(nil), st.projects...)
	curProj := st.selectedProjID
	st.mu.Unlock()

	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("模型与用量").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(19)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.38), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("查看 Pi 模型、项目用量与预算。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			if len(projects) > 0 {
				opts := make([]p07Choice, 0, len(projects)+1)
				opts = append(opts, p07Choice{Value: "", Label: "私人/全局（未选项目）"})
				for _, p := range projects {
					lbl := strings.TrimSpace(p.Name)
					if lbl == "" {
						lbl = p.ID
					}
					opts = append(opts, p07Choice{Value: p.ID, Label: lbl})
				}
				projSig := ui.NewSignal(curProj)
				lastProj := curProj
				ui.Watch(projSig.Get, func(next, _ string) {
					if next == lastProj {
						return
					}
					lastProj = next
					if next != st.currentProjectID() {
						st.selectProject(next)
					}
				})
				p07Select(projSig, "选择项目", opts, 168, c)
			}
			kitButton(false, kitBtnSecondary, "角色设置", func() { a.GoTo(7) })
		})
	})
}

func liveP15CatalogAndPolicy(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	projID := st.selectedProjID
	catalog := append([]liveModelOffer(nil), st.catalog...)
	gPol := st.globalPolicy
	pPol := st.projectPolicy
	st.mu.Unlock()

	pol := gPol
	if projID != "" {
		pol = pPol
	}
	var polRev int64
	autoExec := gPol != nil && gPol.Auto
	if pol != nil {
		polRev = pol.Revision
		autoExec = pol.Auto
	}
	allowed, hasAllowed := liveEffectiveAllowed(gPol, pPol)

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "Pi 模型目录").Style(s.LineHeight(1.5))
		if !snap.Status.Connected {
			ui.Text("服务未连接，无法读取模型目录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		if !snap.Status.Available {
			ui.Text("运行时离线，暂无可用模型目录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneWarn)), s.Padding(12, 0),
			)
		} else if len(catalog) == 0 {
			ui.Text("暂无可选模型。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneWarn)), s.Padding(12, 0),
			)
		} else {
			for _, offer := range catalog {
				offer := offer
				inAllowed := true
				if hasAllowed {
					inAllowed = false
					for _, a := range allowed {
						if a.Provider == offer.Provider && a.Model == offer.Model {
							inAllowed = true
							break
						}
					}
				}
				tone := kitToneOK
				statusText := "可用"
				if !inAllowed {
					tone = kitToneWarn
					statusText = "不在允许清单"
				}
				priceText := "未报价"
				if offer.EstimateMicros > 0 {
					priceText = fmt.Sprintf("估算 %s/次", liveModelFormatUSD(float64(offer.EstimateMicros)/1e6))
				}
				thinkText := "无推理档位"
				if len(offer.Thinking) > 0 {
					thinkText = "推理：" + strings.Join(offer.Thinking, ", ")
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
					s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
				).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
							kitBeacon(false, tone)
							ui.Text(offer.Provider+" / "+offer.Model).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
							)
						})
						ui.Text(statusText+" · "+priceText+" · "+thinkText).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
							s.MarginTop(3), s.FontFeatures("tnum"),
						)
					})
				})
			}
		}

		// Auto-selection switch for executor
		autoSig := ui.NewSignal(autoExec)
		p15ToggleRow("执行者自动选型", "未显式指定执行者模型时，从允许清单中按最低报价自动选择", autoSig, func(next bool) {
			var nextAllowed []liveModelAllowed
			if pol != nil {
				nextAllowed = pol.Allowed
			}
			st.savePolicy(projID, nextAllowed, next, polRev)
		}, c)
	})
}

func liveP15BudgetSection(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	projID := st.selectedProjID
	b := st.budget
	bErr := st.budgetErr
	writing := st.budgetWriting
	st.mu.Unlock()

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "项目预算与暂停控制").Style(s.LineHeight(1.5))
		if !snap.Status.Connected {
			ui.Text("服务未连接，无法读取项目预算。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		if projID == "" {
			ui.Text("当前处于私人/全局作用域，请在上方明确选择项目后管理项目预算与用量。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		if bErr != "" {
			liveModelNoticeBox(kitToneErr, "读取预算失败："+bErr, "重试", func() { st.refresh() }, c)
			return
		}

		if writing || b == nil {
			message := "正在读取当前项目预算……"
			if writing {
				message = "正在提交预算操作……"
			}
			p07RowText(message, "", c)
			return
		}
		if b.State != nil {
			bs := b.State
			pct := 0
			if bs.Limit > 0 {
				pct = int(math.Round((bs.Spent / bs.Limit) * 100))
			}
			meterNow := pct
			if meterNow < 0 {
				meterNow = 0
			}
			if meterNow > 100 {
				meterNow = 100
			}
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
					ui.Text("本月预算消耗").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
					)
					ui.Text(fmt.Sprintf("%d%% · %s / %s", pct, liveModelFormatUSD(bs.Spent), liveModelFormatUSD(bs.Limit))).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted), s.FontFeatures("tnum"),
					)
				})
				meter := kitMeter(false, float32(pct)/100)
				meter.Style(s.MarginTop(10)).Role(ui.RoleMeter).Label("本月预算消耗").Range(0, 100, meterNow)
				meta := fmt.Sprintf("预留 %s · 剩余 %s · 预计 %s · 策略 %s",
					liveModelFormatUSD(bs.Reserved), liveModelFormatUSD(bs.Remaining), liveModelFormatUSD(bs.Projected), liveModelPolicyLabel(bs.Policy))
				if bs.UnknownCalls > 0 {
					meta += fmt.Sprintf(" · 含 %d 次未计费调用", bs.UnknownCalls)
				}
				ui.Text(meta).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle), s.MarginTop(8), s.FontFeatures("tnum"),
				)
			})

			if bs.Overspent {
				holdText := fmt.Sprintf("已超出预算上限（已消费 %s / 上限 %s），当前策略：%s",
					liveModelFormatUSD(bs.Spent), liveModelFormatUSD(bs.Limit), liveModelPolicyLabel(bs.Policy))
				if bs.Policy == "block" {
					holdText = "超出预算，服务可能暂停执行。" + holdText
				}
				liveModelNoticeBox(kitToneErr, holdText, "", nil, c)
			} else if b.Config != nil && bs.Limit > 0 && bs.Spent >= bs.Limit*float64(b.Config.Threshold)/100 {
				liveModelNoticeBox(kitToneWarn, fmt.Sprintf("已达到 %d%% 预算提醒阈值（已消费 %s / 上限 %s）",
					b.Config.Threshold, liveModelFormatUSD(bs.Spent), liveModelFormatUSD(bs.Limit)), "", nil, c)
			}
			if bs.UnknownCalls > 0 {
				liveModelNoticeBox(kitToneWarn, fmt.Sprintf("存在 %d 次未计费（未知费用）调用，请核对实际账单。", bs.UnknownCalls), "", nil, c)
			}
		} else {
			ui.Text("当前项目尚未配置月度预算上限。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
		}

		// The API does not expose hold status. An earlier hold can remain even
		// after the limit changes, so don't gate the action on Overspent.
		if b.Config != nil {
			kitButton(false, kitBtnSecondary, "解除暂停", func() { st.releaseBudget(projID) })
		}

		// Budget edit form
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
			s.Padding(14, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("月度上限 ($)").Style(s.FontSize(kitFont(12)), s.TextColor(c.Muted))
				limIn := kitInput(false, st.budgetLimitInput, "10.00")
				limIn.Label("月度预算上限美元")
				limIn.Style(s.Width(96))
				limIn.OnChange(func() {
					st.mu.Lock()
					st.budgetDirty = true
					st.mu.Unlock()
				})

				ui.Text("阈值 (%)").Style(s.FontSize(kitFont(12)), s.TextColor(c.Muted))
				thIn := kitInput(false, st.budgetThreshInput, "80")
				thIn.Label("预算提醒阈值百分比")
				thIn.Style(s.Width(64))
				thIn.OnChange(func() {
					st.mu.Lock()
					st.budgetDirty = true
					st.mu.Unlock()
				})

				polOpts := []p07Choice{
					{Value: "notify", Label: "仅提醒"},
					{Value: "record", Label: "仅记录"},
					{Value: "block", Label: "超额暂停"},
				}
				policyChoice := ui.NewSignal(st.budgetPolicySig.Peek())
				ui.Watch(policyChoice.Get, func(next, _ string) {
					if next != st.budgetPolicySig.Peek() {
						st.mu.Lock()
						st.budgetDirty = true
						st.mu.Unlock()
						st.budgetPolicySig.Set(next)
					}
				})
				p07Select(policyChoice, "超额策略", polOpts, 108, c)
			})
			kitButton(false, kitBtnPrimary, "保存预算", func() {
				st.saveBudget(projID)
			})
		})
	})
}

func liveP15UsageSection(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	projID := st.selectedProjID
	sum := st.usageSummary
	items := append([]liveModelUsageItem(nil), st.usageItems...)
	uErr := st.usageErr
	st.mu.Unlock()

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "服务用量汇总与明细").Style(s.LineHeight(1.5))
		if !snap.Status.Connected || projID == "" {
			return
		}
		if uErr != "" {
			liveModelNoticeBox(kitToneErr, "读取用量失败："+uErr, "重试", func() { st.refresh() }, c)
			return
		}
		if sum != nil {
			costDesc := fmt.Sprintf("实付 %s · 估算 %s", liveModelFormatUSD(sum.Cost.Billed), liveModelFormatUSD(sum.Cost.Estimated))
			if sum.Cost.UnknownCalls > 0 || !sum.Cost.Complete {
				costDesc += fmt.Sprintf(" · 未计费 %d 次", sum.Cost.UnknownCalls)
			}
			statsDesc := fmt.Sprintf("调用 %d 次 · 输入 %d / 输出 %d tokens · 审查 %d 次 · 退回 %d 次",
				sum.Calls, sum.Input, sum.Output, sum.Reviews, sum.RevisionRequests)
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line), s.Gap(4),
			).Children(func() {
				ui.Text(costDesc).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
					s.TextColor(c.Ink), s.FontFeatures("tnum"),
				)
				ui.Text(statsDesc).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.TextColor(c.Subtle), s.FontFeatures("tnum"),
				)
			})
		}

		if len(items) == 0 {
			ui.Text("暂无服务用量记录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		for _, it := range items {
			it := it
			modelName := "未知模型"
			if it.Provider != nil && it.Model != nil {
				modelName = *it.Provider + " / " + *it.Model
			} else if it.Model != nil {
				modelName = *it.Model
			}
			var inTok, outTok int64
			if it.Input != nil {
				inTok = *it.Input
			}
			if it.Output != nil {
				outTok = *it.Output
			}
			costStr := "未计费"
			if it.Basis != "unknown" && it.CostTotal != nil {
				prefix := "估算 "
				if it.Basis == "provider" {
					prefix = "实付 "
				}
				costStr = prefix + liveModelFormatUSD(*it.CostTotal)
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
				s.Padding(10, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(it.Role+" · "+modelName).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(c.Ink),
					)
					ui.Text(fmt.Sprintf("输入 %d / 输出 %d tokens", inTok, outTok)).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.FontFeatures("tnum"),
					)
				})
				ui.Text(costStr).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)),
					s.TextColor(c.Muted), s.FontFeatures("tnum"), s.NoShrink(true),
				)
			})
		}
	})
}
