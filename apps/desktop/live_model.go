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

var liveModelThinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"}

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
		return "仅提醒 (notify)"
	case "record":
		return "仅记录 (record)"
	case "block":
		return "超额暂停 (block)"
	default:
		return policy
	}
}

// liveModelState holds the cached service model, usage, and budget state for one App.
type liveModelState struct {
	app *App
	lc  *liveClient

	mu             sync.Mutex
	disposed       bool
	unsub          func()
	loadSeq        uint64
	loading        bool
	selectedProjID string
	selectedSessID string

	projects       []liveModelProject
	sessions       []liveSession
	catalog        []liveModelOffer
	catalogErr     string
	catalogCode    string
	globalChoices  []liveModelChoice
	projectChoices []liveModelChoice
	globalPolicy   *liveModelPolicy
	projectPolicy  *liveModelPolicy
	effective      *liveModelEffective
	effectiveErr   string

	budget       *liveModelBudgetGetResult
	budgetErr    string
	usageSummary *liveModelUsageSummary
	usageItems   []liveModelUsageItem
	usageErr     string

	actionMsg string
	actionErr bool

	// UI signals
	rev               *ui.Signal[uint64]
	scopeSig          *ui.Signal[int]
	budgetLimitInput  *ui.Signal[string]
	budgetThreshInput *ui.Signal[string]
	budgetPolicySig   *ui.Signal[string]
	budgetDirty       bool
}

func liveModelStateOf(a *App, lc *liveClient) *liveModelState {
	if a == nil || lc == nil {
		return nil
	}
	if st, ok := a.locals[liveModelLocalKey].(*liveModelState); ok && st != nil && st.lc == lc {
		return st
	}
	st := &liveModelState{
		app:               a,
		lc:                lc,
		selectedProjID:    lc.ProjectID(),
		selectedSessID:    lc.SessionID(),
		rev:               ui.NewSignal(uint64(0)),
		scopeSig:          ui.NewSignal(0),
		budgetLimitInput:  ui.NewSignal("10.00"),
		budgetThreshInput: ui.NewSignal("80"),
		budgetPolicySig:   ui.NewSignal("notify"),
	}
	st.unsub = lc.SubscribeEvents(func(raw json.RawMessage) {
		var env struct {
			Type string `json:"type"`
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
			st.refresh()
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
	st.loading = true
	projID := st.selectedProjID
	if projID == "" && snap.ProjectID != "" {
		projID = snap.ProjectID
		st.selectedProjID = projID
	}
	sessID := st.selectedSessID
	if sessID == "" {
		sessID = snap.SessionID
		if sessID == "" {
			sessID = liveDefaultSession
		}
		st.selectedSessID = sessID
	}
	st.mu.Unlock()
	st.bump()

	if !snap.Status.Connected {
		st.mu.Lock()
		if st.loadSeq == seq {
			st.loading = false
		}
		st.mu.Unlock()
		st.bump()
		return
	}

	// Load projects
	st.lc.Call("project.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res struct {
			Items []liveModelProject `json:"items"`
		}
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.loadSeq == seq {
				st.projects = res.Items
				if st.selectedProjID == "" && len(res.Items) > 0 {
					st.selectedProjID = res.Items[0].ID
					projID = st.selectedProjID
				}
			}
			st.mu.Unlock()
			st.bump()
			st.refreshProjectScoped(seq, st.currentProjectID(), st.currentSessionID())
		}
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

	// Load global model.list
	st.lc.Call("model.list", "", map[string]any{"limit": 200}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res struct {
			Items []liveModelChoice `json:"items"`
		}
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.loadSeq == seq {
				st.globalChoices = res.Items
			}
			st.mu.Unlock()
			st.bump()
		}
	})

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

	st.refreshProjectScoped(seq, projID, sessID)
}

func (st *liveModelState) refreshProjectScoped(seq uint64, projID, sessID string) {
	if st == nil || st.lc == nil {
		return
	}
	// Sessions in current scope (global or project)
	st.lc.Call("session.list", projID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res struct {
			Items []liveSession `json:"items"`
		}
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.loadSeq == seq {
				st.sessions = res.Items
				found := false
				for _, s := range res.Items {
					if s.ID == st.selectedSessID {
						found = true
						break
					}
				}
				if !found && len(res.Items) > 0 {
					st.selectedSessID = res.Items[0].ID
					sessID = st.selectedSessID
				}
			}
			st.mu.Unlock()
			st.bump()
		}
	})

	// Effective model for selected session
	if sessID != "" {
		st.lc.Call("model.effective", projID, map[string]any{"sessionId": sessID}, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			if st.loadSeq != seq {
				st.mu.Unlock()
				return
			}
			if err != nil {
				st.effective = nil
				st.effectiveErr = err.Error()
			} else {
				var eff liveModelEffective
				if uErr := json.Unmarshal(raw, &eff); uErr != nil {
					st.effective = nil
					st.effectiveErr = uErr.Error()
				} else {
					st.effective = &eff
					st.effectiveErr = ""
				}
			}
			st.mu.Unlock()
			st.bump()
		})
	}

	if projID == "" {
		st.mu.Lock()
		if st.loadSeq == seq {
			st.projectChoices = nil
			st.projectPolicy = nil
			st.budget = nil
			st.budgetErr = ""
			st.usageSummary = nil
			st.usageItems = nil
			st.usageErr = ""
			st.loading = false
		}
		st.mu.Unlock()
		st.bump()
		return
	}

	// Project model overrides
	st.lc.Call("model.list", projID, map[string]any{"limit": 200}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res struct {
			Items []liveModelChoice `json:"items"`
		}
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.loadSeq == seq {
				st.projectChoices = res.Items
			}
			st.mu.Unlock()
			st.bump()
		}
	})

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
		if st.loadSeq == seq {
			st.projectPolicy = pol
		}
		st.mu.Unlock()
		st.bump()
	})

	// Project budget.get
	st.lc.Call("budget.get", projID, map[string]any{"taskId": nil}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.loadSeq != seq {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.budget = nil
			st.budgetErr = err.Error()
		} else {
			var res liveModelBudgetGetResult
			if uErr := json.Unmarshal(raw, &res); uErr != nil {
				st.budget = nil
				st.budgetErr = uErr.Error()
			} else {
				st.budget = &res
				st.budgetErr = ""
				if !st.budgetDirty && res.Config != nil {
					st.budgetLimitInput.Set(fmt.Sprintf("%.2f", float64(res.Config.LimitMicros)/1e6))
					st.budgetThreshInput.Set(strconv.Itoa(res.Config.Threshold))
					st.budgetPolicySig.Set(res.Config.Policy)
				}
			}
		}
		st.mu.Unlock()
		st.bump()
	})

	// Project usage.summary
	st.lc.Call("usage.summary", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.loadSeq != seq {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.usageSummary = nil
			st.usageErr = err.Error()
		} else {
			var sum liveModelUsageSummary
			if uErr := json.Unmarshal(raw, &sum); uErr != nil {
				st.usageSummary = nil
				st.usageErr = uErr.Error()
			} else {
				st.usageSummary = &sum
				st.usageErr = ""
			}
		}
		st.loading = false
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
			if st.loadSeq == seq {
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
	st.selectedProjID = projID
	st.budgetDirty = false
	st.mu.Unlock()
	st.refresh()
}

func (st *liveModelState) selectSession(sessID string) {
	st.mu.Lock()
	if st.selectedSessID == sessID {
		st.mu.Unlock()
		return
	}
	st.selectedSessID = sessID
	st.mu.Unlock()
	st.refresh()
}

func (st *liveModelState) setRoleModel(projID, role, sessID string, model *liveModelRef, revision int64) {
	if st == nil || st.lc == nil {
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
		if err != nil {
			st.setFeedback("保存模型失败："+err.Error(), true)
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
	params := map[string]any{
		"allowed":  allowed,
		"auto":     auto,
		"revision": revision,
	}
	st.lc.Call("model.policy", projID, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		if err != nil {
			st.setFeedback("保存选型规则失败："+err.Error(), true)
			return
		}
		st.setFeedback("已保存模型允许清单与自动选型规则", false)
		st.refresh()
	})
}

func (st *liveModelState) saveBudget() {
	if st == nil || st.lc == nil {
		return
	}
	projID := st.currentProjectID()
	if projID == "" {
		st.setFeedback("请先选择项目后再保存预算", true)
		return
	}
	usd, err := strconv.ParseFloat(strings.TrimSpace(st.budgetLimitInput.Peek()), 64)
	if err != nil || math.IsNaN(usd) || math.IsInf(usd, 0) || usd <= 0 {
		st.setFeedback("预算上限请输入大于 0 的美元金额（如 10.00）", true)
		return
	}
	limitMicros := int64(math.Round(usd * 1e6))
	if limitMicros <= 0 {
		limitMicros = 1
	}
	thresh, err := strconv.Atoi(strings.TrimSpace(st.budgetThreshInput.Peek()))
	if err != nil || thresh < 1 || thresh > 100 {
		st.setFeedback("提醒阈值请输入 1 到 100 的整数百分比", true)
		return
	}
	policy := st.budgetPolicySig.Peek()
	if policy == "" {
		policy = "notify"
	}
	var rev int64
	st.mu.Lock()
	if st.budget != nil && st.budget.Config != nil {
		rev = st.budget.Config.Revision
	}
	st.mu.Unlock()

	params := map[string]any{
		"taskId":      nil,
		"revision":    rev,
		"limitMicros": limitMicros,
		"threshold":   thresh,
		"policy":      policy,
	}
	st.lc.Call("budget.set", projID, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		if err != nil {
			st.setFeedback("保存预算失败："+err.Error(), true)
			return
		}
		st.mu.Lock()
		st.budgetDirty = false
		st.mu.Unlock()
		st.setFeedback(fmt.Sprintf("已保存月度预算：$%.2f（阈值 %d%%）", float64(limitMicros)/1e6, thresh), false)
		st.refresh()
	})
}

func (st *liveModelState) releaseBudget() {
	if st == nil || st.lc == nil {
		return
	}
	projID := st.currentProjectID()
	if projID == "" {
		st.setFeedback("请先选择项目", true)
		return
	}
	st.lc.Call("budget.release", projID, map[string]any{"taskId": nil}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		if err != nil {
			st.setFeedback("解除暂停失败："+err.Error(), true)
			return
		}
		st.setFeedback("已解除预算暂停并重新核验额度", false)
		st.refresh()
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

func liveModelID(ref *liveModelRef) string {
	if ref == nil || ref.Provider == "" || ref.Model == "" {
		return ""
	}
	return ref.Provider + "/" + ref.Model
}

func liveParseModelID(id string) (string, string, bool) {
	idx := strings.IndexByte(id, '/')
	if idx <= 0 || idx >= len(id)-1 {
		return "", "", false
	}
	return id[:idx], id[idx+1:], true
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
	msg := st.actionMsg
	msgErr := st.actionErr
	st.mu.Unlock()

	if !snap.Status.Connected {
		tone := kitToneWarn
		title := "服务未连接"
		detail := "尚未连接到本机 Mio 服务，真实模式下不展示演示数据。"
		if snap.Status.Connecting {
			title = "正在连接 Mio 服务..."
			detail = "正在读取服务契约与模型配置。"
		} else if snap.Status.LastError != "" {
			tone = kitToneErr
			detail = "连接失败：" + snap.Status.LastError
		}
		liveModelNoticeBox(tone, title+" · "+detail, "重新连接", func() {
			lc.Refresh()
			st.refresh()
		}, c)
	} else if !snap.Status.Available || catalogCode == "UNAVAILABLE" {
		reason := strings.TrimSpace(snap.Status.Reason)
		if reason == "" {
			reason = catalogErr
		}
		if reason == "" {
			reason = "运行时离线，模型目录暂不可用"
		}
		liveModelNoticeBox(kitToneWarn, "无运行时 · "+reason+"（可继续查看与调整已保存策略和预算）", "刷新状态", func() {
			lc.Refresh()
			st.refresh()
		}, c)
	} else if catalogErr != "" {
		liveModelNoticeBox(kitToneErr, "读取模型目录失败："+catalogErr, "重试", func() {
			st.refresh()
		}, c)
	} else if catalogLen == 0 {
		liveModelNoticeBox(kitToneWarn, "无可用模型 · 运行时已连接，但当前未返回可用模型目录。", "刷新目录", func() {
			st.refresh()
		}, c)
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
	if cur := ui.Current(); cur != nil {
		lc.SetPostMain(cur.Post)
	}
	st := liveModelStateOf(a, lc)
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
			ui.Text("按服务端目录为全局、项目、角色与会话分配模型，并核对实际继承来源。").Style(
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
				ui.Text("优先级：会话指定 > 项目覆盖 > 全局默认").Style(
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
			ui.Text("正在核对当前会话生效模型...").Style(
				s.FontSize(kitFont(12)), s.TextColor(c.Subtle),
			)
			return
		}

		srcLabel := liveModelSourceLabel(eff.Source)
		modelLabel := "未指定（由服务默认或自动选型决定）"
		availOK := true
		availReason := ""
		if eff.Model != nil {
			modelLabel = eff.Model.Provider + " / " + eff.Model.Model
			if eff.Model.Thinking != "" {
				modelLabel += " · 推理 " + liveModelThinkingLabel(eff.Model.Thinking)
			}
			if snap.Status.Available && len(catalog) > 0 {
				availOK, availReason = liveCheckModelAvailable(eff.Model, catalog, allowed, hasAllowed)
			} else if !snap.Status.Available {
				availOK = false
				availReason = "运行时离线，暂无法校验模型可用性"
			}
		}

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text("当前生效："+modelLabel).Style(
					s.FontSize(kitFont(13)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
				)
				ui.Text("继承来源："+srcLabel).Style(
					s.FontSize(kitFont(12)), s.TextColor(c.Subtle),
				)
				if !availOK && availReason != "" {
					ui.Text("不可用模型："+availReason).Style(
						s.FontSize(kitFont(12)), s.TextColor(kitToneText(false, kitToneWarn)),
					)
				}
			})

			// Session override controls
			var curSessRole = "main"
			for _, ss := range sessions {
				if ss.ID == sessID && ss.Role != "" {
					if ss.Role == "topic" || ss.Role == "private" {
						curSessRole = "private"
					} else {
						curSessRole = ss.Role
					}
					break
				}
			}
			choices := gChoices
			if projID != "" {
				choices = pChoices
			}
			sessChoice := liveFindChoice(choices, curSessRole, sessID)
			var sessRev int64
			if sessChoice != nil {
				sessRev = sessChoice.Revision
			}
			if eff.Source == "session" {
				kitButton(false, kitBtnSecondary, "清除会话覆盖", func() {
					st.setRoleModel(projID, curSessRole, sessID, nil, sessRev)
				})
			} else if snap.Status.Available && len(catalog) > 0 {
				first := catalog[0]
				think := ""
				if len(first.Thinking) > 0 {
					think = first.Thinking[0]
				}
				kitButton(false, kitBtnSecondary, "为当前会话单独指定", func() {
					st.setRoleModel(projID, curSessRole, sessID, &liveModelRef{
						Provider: first.Provider,
						Model:    first.Model,
						Thinking: think,
					}, sessRev)
				})
			}
		})
	})
}

func liveP07RoleRows(lc *liveClient, st *liveModelState, c Colors) {
	snap := lc.Snapshot()
	st.mu.Lock()
	projID := st.selectedProjID
	catalog := append([]liveModelOffer(nil), st.catalog...)
	gChoices := append([]liveModelChoice(nil), st.globalChoices...)
	pChoices := append([]liveModelChoice(nil), st.projectChoices...)
	gPol := st.globalPolicy
	pPol := st.projectPolicy
	st.mu.Unlock()

	allowed, hasAllowed := liveEffectiveAllowed(gPol, pPol)
	scopeChoices := gChoices
	if projID != "" {
		scopeChoices = pChoices
	}

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for _, role := range liveModelRoleOrder {
			if projID != "" && role.Key == "private" {
				// services/mio/models.mjs: 项目不能配置私人助手
				continue
			}
			role := role
			choice := liveFindChoice(scopeChoices, role.Key, "")
			globalChoice := liveFindChoice(gChoices, role.Key, "")

			var activeModel *liveModelRef
			var rev int64
			isOverride := false
			if choice != nil {
				rev = choice.Revision
				if choice.Model != nil {
					activeModel = choice.Model
					isOverride = true
				}
			}

			// Determine inherited model for display when no override exists at this scope.
			var inheritedModel *liveModelRef
			if projID != "" && !isOverride && globalChoice != nil && globalChoice.Model != nil {
				inheritedModel = globalChoice.Model
			}

			displayRef := activeModel
			if displayRef == nil {
				displayRef = inheritedModel
			}

			modelOpts := make([]p07Choice, 0, len(catalog)+2)
			inheritLabel := "未指定（继承全局/默认）"
			if projID == "" {
				inheritLabel = "未指定（由服务默认）"
			}
			modelOpts = append(modelOpts, p07Choice{Value: "", Label: inheritLabel})
			seen := map[string]bool{}
			for _, offer := range catalog {
				id := offer.Provider + "/" + offer.Model
				seen[id] = true
				lbl := offer.Provider + " / " + offer.Model
				if hasAllowed {
					ok, _ := liveCheckModelAvailable(&liveModelRef{Provider: offer.Provider, Model: offer.Model}, catalog, allowed, true)
					if !ok {
						lbl += "（未在允许清单）"
					}
				}
				modelOpts = append(modelOpts, p07Choice{Value: id, Label: lbl})
			}
			curModelID := liveModelID(activeModel)
			if curModelID != "" && !seen[curModelID] {
				modelOpts = append(modelOpts, p07Choice{Value: curModelID, Label: curModelID + "（不可用）"})
			}

			thinkLevels := liveModelThinkingLevels
			if activeModel != nil {
				for _, offer := range catalog {
					if offer.Provider == activeModel.Provider && offer.Model == activeModel.Model && len(offer.Thinking) > 0 {
						thinkLevels = offer.Thinking
						break
					}
				}
			}
			thinkOpts := make([]p07Choice, 0, len(thinkLevels)+1)
			thinkOpts = append(thinkOpts, p07Choice{Value: "", Label: "默认"})
			for _, lv := range thinkLevels {
				thinkOpts = append(thinkOpts, p07Choice{Value: lv, Label: liveModelThinkingLabel(lv)})
			}

			curThink := ""
			if activeModel != nil {
				curThink = activeModel.Thinking
			}

			modelSig := ui.NewSignal(curModelID)
			thinkSig := ui.NewSignal(curThink)
			lastModelID := curModelID
			lastThink := curThink

			ui.Watch(modelSig.Get, func(nextID, _ string) {
				if nextID == lastModelID {
					return
				}
				lastModelID = nextID
				if !snap.Status.Connected {
					st.setFeedback("服务未连接，无法修改模型配置", true)
					return
				}
				if nextID == "" {
					st.setRoleModel(projID, role.Key, "", nil, rev)
					return
				}
				prov, mod, ok := liveParseModelID(nextID)
				if !ok {
					return
				}
				th := thinkSig.Peek()
				st.setRoleModel(projID, role.Key, "", &liveModelRef{
					Provider: prov,
					Model:    mod,
					Thinking: th,
				}, rev)
			})

			ui.Watch(thinkSig.Get, func(nextThink, _ string) {
				if nextThink == lastThink {
					return
				}
				lastThink = nextThink
				if !snap.Status.Connected {
					return
				}
				mID := modelSig.Peek()
				if mID == "" {
					return
				}
				prov, mod, ok := liveParseModelID(mID)
				if !ok {
					return
				}
				st.setRoleModel(projID, role.Key, "", &liveModelRef{
					Provider: prov,
					Model:    mod,
					Thinking: nextThink,
				}, rev)
			})

			ui.Row().Style(p07RowStyle(c)).Children(func() {
				ui.Column().Style(s.MinWidth(0)).Children(func() {
					ui.Text(role.Title).Style(
						s.FontSize(kitFont(14)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
					)
					ui.Text(role.Desc).Style(
						s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(3),
					)
					if projID != "" && !isOverride && inheritedModel != nil {
						ui.Text("继承全局："+inheritedModel.Provider+" / "+inheritedModel.Model).Style(
							s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Muted), s.MarginTop(3),
						)
					}
					if displayRef != nil && snap.Status.Connected && snap.Status.Available && len(catalog) > 0 {
						if ok, reason := liveCheckModelAvailable(displayRef, catalog, allowed, hasAllowed); !ok {
							ui.Text("不可用模型："+reason).Style(
								s.FontSize(kitFont(12)), s.LineHeight(1.5),
								s.TextColor(kitToneText(false, kitToneWarn)), s.MarginTop(3),
							)
						}
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					p07Select(modelSig, role.Title+"模型", modelOpts, 168, c)
					p07Select(thinkSig, role.Title+"推理档位", thinkOpts, 82, c)
				})
			})
		}
	})
}

func liveP07Foot(a *App, st *liveModelState, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingTop(12),
	).Children(func() {
		kitButton(false, kitBtnSecondary, "刷新服务端目录", func() {
			st.refresh()
		})
		budget := ui.ButtonBase().Label("用量与预算请前往左侧独立页管理")
		budget.Style(
			s.Height(32), s.Padding(0), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent), s.FontSize(kitFont(12)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), p07Motion,
			s.Hover(s.TextColor(c.Muted), s.Underline(true)),
		).OnClick(func() { a.GoTo(15) })
		budget.Children(func() {
			ui.Text("用量与预算请前往左侧独立页管理").Style(s.SingleLine(true))
		})
	})
}

// --- Page 15: 服务用量与预算（实时服务接入） ---

func livePage15Draw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	if cur := ui.Current(); cur != nil {
		lc.SetPostMain(cur.Post)
	}
	st := liveModelStateOf(a, lc)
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
			ui.Text("服务目录、用量与预算").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(19)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.38), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("查看服务端模型目录、真实计费与预算提醒，支持人工解除预算暂停。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			if len(projects) > 0 {
				opts := make([]p07Choice, 0, len(projects))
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
					if next == "" || next == lastProj {
						return
					}
					lastProj = next
					if next != st.currentProjectID() {
						st.selectProject(next)
					}
				})
				p07Select(projSig, "选择项目", opts, 148, c)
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
	if projID != "" && pPol != nil {
		pol = pPol
	}
	var polRev int64
	autoExec := false
	if pol != nil {
		polRev = pol.Revision
		autoExec = pol.Auto
	}
	allowed, hasAllowed := liveEffectiveAllowed(gPol, pPol)

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "服务端模型目录与选型规则").Style(s.LineHeight(1.5))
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
			ui.Text("服务端当前无可用模型。").Style(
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
		p15ToggleRow("执行者自动选型 (auto)", "未显式指定执行者模型时，从允许清单中按最低报价自动选择", autoSig, func(next bool) {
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
			ui.Text("当前未选择项目，请在上方选择项目后管理预算与用量。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		if bErr != "" {
			liveModelNoticeBox(kitToneErr, "读取预算失败："+bErr, "重试", func() { st.refresh() }, c)
			return
		}

		if b != nil && b.State != nil {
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
					holdText = "预算已超支并触发暂停：" + holdText
				}
				liveModelNoticeBox(kitToneErr, holdText, "解除暂停", func() {
					st.releaseBudget()
				}, c)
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
				p07Select(st.budgetPolicySig, "超额策略", polOpts, 108, c)
			})
			kitButton(false, kitBtnPrimary, "保存预算", func() {
				st.saveBudget()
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
