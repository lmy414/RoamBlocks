package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerLivePage(13, liveMemoryPageDraw)
	registerLivePage(6, livePlansPageDraw)
	registerLiveMessageAction(func(a *App, lc *liveClient, light bool, p Colors, m liveMessage) {
		if m.Hidden || strings.TrimSpace(m.Text) == "" {
			return
		}
		liveInlineAction(p, "提出记忆候选", func() {
			projID := ""
			if m.ProjectID != nil {
				projID = *m.ProjectID
			} else if lc != nil {
				projID = lc.ProjectID()
			}
			sessID := m.SessionID
			if sessID == "" && lc != nil {
				sessID = lc.SessionID()
			}
			liveMemoryProposeFromMessage(a, projID, sessID, m.ID, m.Text)
			a.GoTo(13)
		})
	})
}

const (
	liveMemoryPlansLocalKey = "live.memory.plans"
	liveMemPageNarrowMax    = 768
)

type liveMemoryRecord struct {
	ID        string   `json:"id"`
	ProjectID *string  `json:"projectId"`
	Revision  int64    `json:"revision"`
	CreatedAt int64    `json:"createdAt"`
	UpdatedAt int64    `json:"updatedAt"`
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	SessionID string   `json:"sessionId"`
	Source    *string  `json:"source"`
	Shares    []string `json:"shares"`
	Pinned    bool     `json:"pinned"`
	State     string   `json:"state"`
}

type liveMemoryHistoryRecord struct {
	ID        string           `json:"id"`
	ProjectID *string          `json:"projectId"`
	Revision  int64            `json:"revision"`
	CreatedAt int64            `json:"createdAt"`
	UpdatedAt int64            `json:"updatedAt"`
	Record    liveMemoryRecord `json:"record"`
}

type livePlanRecord struct {
	ID         string  `json:"id"`
	ProjectID  *string `json:"projectId"`
	Revision   int64   `json:"revision"`
	CreatedAt  int64   `json:"createdAt"`
	UpdatedAt  int64   `json:"updatedAt"`
	Text       string  `json:"text"`
	At         int64   `json:"at"`
	IntervalMs *int64  `json:"intervalMs"`
	Action     string  `json:"action"`
	SessionID  string  `json:"sessionId"`
	State      string  `json:"state"`
	NextAt     *int64  `json:"nextAt"`
	Override   *int64  `json:"override"`
	LastRun    *string `json:"lastRun"`
}

type livePlanRunRecord struct {
	ID          string  `json:"id"`
	ProjectID   *string `json:"projectId"`
	Revision    int64   `json:"revision"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
	PlanID      string  `json:"planId"`
	SessionID   string  `json:"sessionId"`
	ScheduledAt int64   `json:"scheduledAt"`
	MessageID   string  `json:"messageId"`
	Action      string  `json:"action"`
	State       string  `json:"state"`
	Result      *string `json:"result"`
}

type liveProjectRecord struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
}

type livePagedList[T any] struct {
	Items []T    `json:"items"`
	Next  *int64 `json:"next"`
}

// liveMemoryPlanStore holds real-service state for Page 13 (memory.*) and Page 6 (plan.*).
type liveMemoryPlanStore struct {
	app *App
	lc  *liveClient

	mu             sync.Mutex
	closed         bool
	initialized    bool
	unsub          func()
	scopeProjectID string
	projects       []liveProjectRecord
	sessions       []liveSession

	// Memory state
	memories          []liveMemoryRecord
	memLoading        bool
	memErr            string
	memNotice         string
	memFilterIdx      *ui.Signal[int]
	memSearchSig      *ui.Signal[string]
	selectedMemID     string
	memHistory        []liveMemoryHistoryRecord
	memHistoryLoading bool
	memHistoryErr     string
	memSourceMsg      *liveMessage
	memSourceErr      string
	memEditTitle      *ui.Signal[string]
	memEditText       *ui.Signal[string]
	memForgetArmedID  string
	memMergeTargetID  string

	// Propose memory from real message modal
	proposeOpen      *ui.Signal[bool]
	proposeSessionID string
	proposeMessages  []liveMessage
	proposeMsgID     string
	proposeTitle     *ui.Signal[string]
	proposeText      *ui.Signal[string]
	proposeConfirm   *ui.Signal[bool]
	proposeErr       string
	proposeBusy      bool

	// Plan state
	plans           []livePlanRecord
	planLoading     bool
	planErr         string
	planNotice      string
	selectedPlanID  string
	planSelectGen   uint64
	planRuns        []livePlanRunRecord
	planRunsLoading bool
	planRunsErr     string
	planCancelArmID string

	// Create/Edit/Once plan modal
	planModalOpen     *ui.Signal[bool]
	planModalMode     string // "create", "edit", "once"
	planEditID        string
	planEditRev       int64
	planFormText      *ui.Signal[string]
	planFormAt        *ui.Signal[string]
	planFormInterval  *ui.Signal[string]
	planFormActionIdx *ui.Signal[int] // 0 reminder, 1 agent
	planFormSessionID string
	planFormErr       string
	planFormBusy      bool

	rev *ui.Signal[uint64]
}

func liveMemoryPlanStoreFor(a *App) *liveMemoryPlanStore {
	if a == nil {
		return nil
	}
	lc := liveFor(a)
	if lc == nil {
		return nil
	}
	v := a.Local(liveMemoryPlansLocalKey, func() any {
		st := &liveMemoryPlanStore{
			app:               a,
			lc:                lc,
			scopeProjectID:    lc.ProjectID(),
			memFilterIdx:      ui.NewSignal(0),
			memSearchSig:      ui.NewSignal(""),
			memEditTitle:      ui.NewSignal(""),
			memEditText:       ui.NewSignal(""),
			proposeOpen:       ui.NewSignal(false),
			proposeTitle:      ui.NewSignal(""),
			proposeText:       ui.NewSignal(""),
			proposeConfirm:    ui.NewSignal(false),
			planModalOpen:     ui.NewSignal(false),
			planFormText:      ui.NewSignal(""),
			planFormAt:        ui.NewSignal(""),
			planFormInterval:  ui.NewSignal(""),
			planFormActionIdx: ui.NewSignal(0),
			rev:               ui.NewSignal(uint64(0)),
		}
		st.unsub = lc.SubscribeEvents(st.handleEvent)
		if lc.ctx != nil {
			go func() {
				<-lc.ctx.Done()
				st.Close()
			}()
		}
		return st
	})
	st, _ := v.(*liveMemoryPlanStore)
	return st
}

func (st *liveMemoryPlanStore) Close() {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.closed {
		st.mu.Unlock()
		return
	}
	st.closed = true
	unsub := st.unsub
	st.unsub = nil
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveMemoryPlanStore) bump() {
	if st == nil || st.rev == nil {
		return
	}
	st.mu.Lock()
	closed := st.closed
	st.mu.Unlock()
	if closed {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveMemoryPlanStore) ensureLoaded() {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.initialized {
		st.mu.Unlock()
		return
	}
	st.initialized = true
	st.mu.Unlock()
	st.refreshAll()
}

func (st *liveMemoryPlanStore) refreshAll() {
	if st == nil || st.lc == nil {
		return
	}
	st.loadProjects()
	st.loadSessions()
	st.loadMemories()
	st.loadPlans()
}

func (st *liveMemoryPlanStore) setScope(projectID string) {
	st.mu.Lock()
	if st.scopeProjectID == projectID {
		st.mu.Unlock()
		return
	}
	st.scopeProjectID = projectID
	st.selectedMemID = ""
	st.memHistory = nil
	st.memSourceMsg = nil
	st.memForgetArmedID = ""
	st.memMergeTargetID = ""
	st.selectedPlanID = ""
	st.planSelectGen++
	st.planRuns = nil
	st.planCancelArmID = ""
	st.mu.Unlock()
	st.bump()
	st.loadSessions()
	st.loadMemories()
	st.loadPlans()
}

func (st *liveMemoryPlanStore) scope() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.scopeProjectID
}

func (st *liveMemoryPlanStore) handleEvent(raw json.RawMessage) {
	var ev liveEventEnvelope
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	evProj := ""
	if ev.ProjectID != nil {
		evProj = *ev.ProjectID
	}
	st.mu.Lock()
	closed := st.closed
	curProj := st.scopeProjectID
	selMem := st.selectedMemID
	selPlan := st.selectedPlanID
	st.mu.Unlock()
	if closed {
		return
	}
	if ev.Type == "project.created" || ev.Type == "project.changed" {
		st.loadProjects()
		return
	}
	if evProj != curProj {
		return
	}
	switch {
	case ev.Type == "session.created" || ev.Type == "session.changed":
		st.loadSessions()
	case ev.Type == "memory.forgotten":
		var payload struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &payload) == nil && payload.ID != "" {
			st.mu.Lock()
			filtered := st.memories[:0]
			for _, m := range st.memories {
				if m.ID != payload.ID {
					filtered = append(filtered, m)
				}
			}
			st.memories = filtered
			if st.selectedMemID == payload.ID {
				st.selectedMemID = ""
				st.memHistory = nil
				st.memSourceMsg = nil
			}
			if st.memForgetArmedID == payload.ID {
				st.memForgetArmedID = ""
			}
			st.mu.Unlock()
			st.bump()
		} else {
			st.loadMemories()
		}
	case strings.HasPrefix(ev.Type, "memory.") || strings.HasPrefix(ev.Type, "memoryHistory."):
		st.loadMemories()
		if selMem != "" {
			st.loadMemoryHistory(selMem)
		}
	case strings.HasPrefix(ev.Type, "plan.") || strings.HasPrefix(ev.Type, "planRun."):
		st.loadPlans()
		if selPlan != "" {
			st.loadPlanDetail(selPlan)
			st.loadPlanRuns(selPlan)
		}
	}
}

func (st *liveMemoryPlanStore) loadProjects() {
	st.lc.Call("project.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res livePagedList[liveProjectRecord]
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			st.projects = res.Items
			st.mu.Unlock()
			st.bump()
		}
	})
}

func (st *liveMemoryPlanStore) loadSessions() {
	proj := st.scope()
	st.lc.Call("session.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res livePagedList[liveSession]
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if st.scopeProjectID == proj {
				st.sessions = res.Items
			}
			st.mu.Unlock()
			st.bump()
		}
	})
}

func (st *liveMemoryPlanStore) loadMemories() {
	proj := st.scope()
	st.mu.Lock()
	st.memLoading = true
	st.memErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("memory.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.scopeProjectID != proj {
			st.mu.Unlock()
			return
		}
		st.memLoading = false
		if err != nil {
			st.memErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res livePagedList[liveMemoryRecord]
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			st.memErr = "解析记忆列表失败"
			st.mu.Unlock()
			st.bump()
			return
		}
		st.memories = res.Items
		var sel *liveMemoryRecord
		for i := range st.memories {
			if st.memories[i].ID == st.selectedMemID {
				sel = &st.memories[i]
				break
			}
		}
		if sel == nil && len(st.memories) > 0 {
			sel = &st.memories[0]
			st.selectedMemID = sel.ID
		} else if sel == nil {
			st.selectedMemID = ""
		}
		selID := st.selectedMemID
		var selTitle, selText, srcID string
		hasSel := sel != nil
		if hasSel {
			selTitle = sel.Title
			selText = sel.Text
			if sel.Source != nil {
				srcID = *sel.Source
			}
		}
		st.mu.Unlock()
		if hasSel {
			st.memEditTitle.Set(selTitle)
			st.memEditText.Set(selText)
		}
		st.bump()
		if selID != "" {
			st.loadMemoryHistory(selID)
		}
		if srcID != "" {
			st.loadSourceMessage(proj, srcID)
		}
	})
}

func (st *liveMemoryPlanStore) selectMemory(m liveMemoryRecord) {
	st.mu.Lock()
	st.selectedMemID = m.ID
	st.memForgetArmedID = ""
	st.memMergeTargetID = ""
	st.memSourceMsg = nil
	st.memSourceErr = ""
	proj := st.scopeProjectID
	var srcID string
	if m.Source != nil {
		srcID = *m.Source
	}
	st.mu.Unlock()
	st.memEditTitle.Set(m.Title)
	st.memEditText.Set(m.Text)
	st.bump()
	st.loadMemoryHistory(m.ID)
	if srcID != "" {
		st.loadSourceMessage(proj, srcID)
	}
}

func (st *liveMemoryPlanStore) loadMemoryHistory(memID string) {
	proj := st.scope()
	st.mu.Lock()
	st.memHistoryLoading = true
	st.memHistoryErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("memory.history", proj, map[string]any{"id": memID, "limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.scopeProjectID != proj || st.selectedMemID != memID {
			st.mu.Unlock()
			return
		}
		st.memHistoryLoading = false
		if err != nil {
			st.memHistoryErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res livePagedList[liveMemoryHistoryRecord]
		if json.Unmarshal(raw, &res) == nil {
			st.memHistory = res.Items
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) loadSourceMessage(proj, msgID string) {
	st.lc.Call("message.get", proj, map[string]any{"id": msgID}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.scopeProjectID != proj {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.memSourceErr = formatLiveError(err)
			st.memSourceMsg = nil
			st.mu.Unlock()
			st.bump()
			return
		}
		var msg liveMessage
		if json.Unmarshal(raw, &msg) == nil && msg.ID != "" {
			st.memSourceMsg = &msg
			st.memSourceErr = ""
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) changeMemory(id string, rev int64, patch map[string]any, notice string) {
	proj := st.scope()
	params := map[string]any{
		"id":       id,
		"revision": rev,
	}
	for k, v := range patch {
		params[k] = v
	}
	st.lc.Call("memory.change", proj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if err != nil {
			st.memErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.memErr = ""
		st.memNotice = notice
		st.mu.Unlock()
		st.loadMemories()
		st.loadMemoryHistory(id)
	})
}

func (st *liveMemoryPlanStore) mergeMemory(m, other liveMemoryRecord) {
	proj := st.scope()
	mergedTitle := strings.TrimSpace(m.Title)
	mergedText := strings.TrimSpace(m.Text)
	if otherText := strings.TrimSpace(other.Text); otherText != "" && otherText != mergedText {
		mergedText = mergedText + "\n" + otherText
	}
	st.lc.Call("memory.merge", proj, map[string]any{
		"id":       m.ID,
		"revision": m.Revision,
		"other": map[string]any{
			"id":       other.ID,
			"revision": other.Revision,
		},
		"title": mergedTitle,
		"text":  mergedText,
	}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if err != nil {
			st.memErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.memErr = ""
		st.memMergeTargetID = ""
		st.memNotice = "已合并两条记忆"
		st.mu.Unlock()
		st.loadMemories()
		st.loadMemoryHistory(m.ID)
	})
}

func (st *liveMemoryPlanStore) forgetMemory(id string, rev int64) {
	proj := st.scope()
	st.lc.Call("memory.forget", proj, map[string]any{
		"id":       id,
		"revision": rev,
	}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		if err != nil {
			st.memErr = formatLiveError(err)
			st.memForgetArmedID = ""
			st.mu.Unlock()
			st.bump()
			return
		}
		st.memErr = ""
		st.memForgetArmedID = ""
		st.memNotice = "已永久删除记忆及其版本"
		st.mu.Unlock()
		st.loadMemories()
	})
}

// liveMemoryProposeFromMessage opens the "从真实消息提出记忆候选" dialog for a specific
// project/session/message, or lets the user pick a session and message if messageID is empty.
func liveMemoryProposeFromMessage(a *App, projectID, sessionID, messageID, defaultText string) {
	st := liveMemoryPlanStoreFor(a)
	if st == nil {
		return
	}
	if projectID != st.scope() {
		st.setScope(projectID)
	}
	st.mu.Lock()
	if sessionID == "" {
		if len(st.sessions) > 0 {
			sessionID = st.sessions[0].ID
		} else {
			sessionID = liveDefaultSession
		}
	}
	st.proposeSessionID = sessionID
	st.proposeMsgID = messageID
	st.proposeErr = ""
	st.proposeBusy = false
	trimmed := strings.TrimSpace(defaultText)
	title := trimmed
	if len([]rune(title)) > 24 {
		title = string([]rune(title)[:24])
	}
	st.mu.Unlock()
	st.proposeTitle.Set(title)
	st.proposeText.Set(trimmed)
	st.proposeConfirm.Set(false)
	st.proposeOpen.Set(true)
	st.bump()
	st.loadProposeMessages(sessionID)
}

func (st *liveMemoryPlanStore) loadProposeMessages(sessionID string) {
	if sessionID == "" {
		return
	}
	proj := st.scope()
	st.lc.Call("message.list", proj, map[string]any{"sessionId": sessionID, "limit": 50}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res livePagedList[liveMessage]
		if json.Unmarshal(raw, &res) == nil {
			var visible []liveMessage
			for _, m := range res.Items {
				if !m.Hidden && strings.TrimSpace(m.Text) != "" {
					visible = append(visible, m)
				}
			}
			st.mu.Lock()
			if st.proposeSessionID == sessionID {
				st.proposeMessages = visible
			}
			st.mu.Unlock()
			st.bump()
		}
	})
}

func (st *liveMemoryPlanStore) submitPropose() {
	st.mu.Lock()
	if st.proposeBusy {
		st.mu.Unlock()
		return
	}
	sessID := st.proposeSessionID
	msgID := st.proposeMsgID
	title := strings.TrimSpace(st.proposeTitle.Peek())
	text := strings.TrimSpace(st.proposeText.Peek())
	confirm := st.proposeConfirm.Peek()
	if sessID == "" {
		st.proposeErr = "请选择来源会话"
		st.mu.Unlock()
		st.bump()
		return
	}
	if title == "" || text == "" {
		st.proposeErr = "标题和记忆内容不能为空"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.proposeBusy = true
	st.proposeErr = ""
	proj := st.scopeProjectID
	st.mu.Unlock()
	st.bump()

	var source any
	if msgID != "" {
		source = msgID
	}
	st.lc.Call("memory.add", proj, map[string]any{
		"title":     title,
		"text":      text,
		"sessionId": sessID,
		"source":    source,
		"confirm":   confirm,
	}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.proposeBusy = false
		if err != nil {
			st.proposeErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var created liveMemoryRecord
		if json.Unmarshal(raw, &created) == nil && created.ID != "" {
			st.selectedMemID = created.ID
		}
		if confirm {
			st.memNotice = "已直接录入并确认记忆"
		} else {
			st.memNotice = "已从消息提出记忆候选"
		}
		st.mu.Unlock()
		st.proposeOpen.Set(false)
		st.bump()
		st.loadMemories()
	})
}

func (st *liveMemoryPlanStore) loadPlans() {
	proj := st.scope()
	st.mu.Lock()
	st.planLoading = true
	st.planErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("plan.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.scopeProjectID != proj {
			st.mu.Unlock()
			return
		}
		st.planLoading = false
		if err != nil {
			st.planErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res livePagedList[livePlanRecord]
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			st.planErr = "解析计划列表失败"
			st.mu.Unlock()
			st.bump()
			return
		}
		st.plans = res.Items
		found := false
		for _, p := range st.plans {
			if p.ID == st.selectedPlanID {
				found = true
				break
			}
		}
		if !found {
			if len(st.plans) > 0 {
				st.selectedPlanID = st.plans[0].ID
			} else {
				st.selectedPlanID = ""
			}
			st.planSelectGen++
		}
		selID := st.selectedPlanID
		st.mu.Unlock()
		st.bump()
		if selID != "" {
			st.loadPlanDetail(selID)
			st.loadPlanRuns(selID)
		}
	})
}

func (st *liveMemoryPlanStore) selectPlan(planID string) {
	st.mu.Lock()
	st.selectedPlanID = planID
	st.planSelectGen++
	st.planRuns = nil
	st.planCancelArmID = ""
	st.mu.Unlock()
	st.bump()
	st.loadPlanDetail(planID)
	st.loadPlanRuns(planID)
}

func (st *liveMemoryPlanStore) loadPlanDetail(planID string) {
	if planID == "" {
		return
	}
	st.mu.Lock()
	proj := st.scopeProjectID
	gen := st.planSelectGen
	st.mu.Unlock()

	st.lc.Call("plan.get", proj, map[string]any{"id": planID}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var latest livePlanRecord
		if json.Unmarshal(raw, &latest) != nil || latest.ID == "" {
			return
		}
		st.mu.Lock()
		if st.scopeProjectID != proj || st.selectedPlanID != planID || st.planSelectGen != gen {
			st.mu.Unlock()
			return
		}
		replaced := false
		for i := range st.plans {
			if st.plans[i].ID == latest.ID {
				st.plans[i] = latest
				replaced = true
				break
			}
		}
		if !replaced {
			st.plans = append([]livePlanRecord{latest}, st.plans...)
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) loadPlanRuns(planID string) {
	st.mu.Lock()
	proj := st.scopeProjectID
	gen := st.planSelectGen
	st.planRunsLoading = true
	st.planRunsErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("plan.runs", proj, map[string]any{"id": planID, "limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.scopeProjectID != proj || st.selectedPlanID != planID || st.planSelectGen != gen {
			st.mu.Unlock()
			return
		}
		st.planRunsLoading = false
		if err != nil {
			st.planRunsErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res livePagedList[livePlanRunRecord]
		if json.Unmarshal(raw, &res) == nil {
			st.planRuns = res.Items
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) openPlanCreateModal() {
	st.mu.Lock()
	st.planModalMode = "create"
	st.planEditID = ""
	st.planEditRev = 0
	st.planFormSessionID = ""
	for _, sess := range st.sessions {
		if !sess.Archived {
			st.planFormSessionID = sess.ID
			break
		}
	}
	if st.planFormSessionID == "" && st.scopeProjectID == "" {
		st.planFormSessionID = liveDefaultSession
	}
	st.planFormErr = ""
	st.planFormBusy = false
	st.mu.Unlock()
	st.planFormText.Set("")
	st.planFormAt.Set(time.Now().Add(10 * time.Minute).Format("2006-01-02 15:04"))
	st.planFormInterval.Set("")
	st.planFormActionIdx.Set(0)
	st.planModalOpen.Set(true)
	st.bump()
}

func (st *liveMemoryPlanStore) openPlanEditModal(p livePlanRecord, mode string) {
	st.mu.Lock()
	st.planModalMode = mode
	st.planEditID = p.ID
	st.planEditRev = p.Revision
	targetAt := p.At
	if mode == "once" {
		if p.Override != nil {
			targetAt = *p.Override
		} else if p.NextAt != nil {
			targetAt = *p.NextAt
		}
	}
	intervalStr := ""
	if p.IntervalMs != nil && *p.IntervalMs > 0 {
		intervalStr = strconv.FormatInt(*p.IntervalMs/60000, 10)
	}
	actionIdx := 0
	if p.Action == "agent" {
		actionIdx = 1
	}
	st.planFormSessionID = p.SessionID
	st.planFormErr = ""
	st.planFormBusy = false
	st.mu.Unlock()
	st.planFormText.Set(p.Text)
	st.planFormAt.Set(time.UnixMilli(targetAt).Local().Format("2006-01-02 15:04"))
	st.planFormInterval.Set(intervalStr)
	st.planFormActionIdx.Set(actionIdx)
	st.planModalOpen.Set(true)
	st.bump()
}

func parseLivePlanTime(raw string) (int64, error) {
	t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(raw), time.Local)
	if err != nil {
		return 0, fmt.Errorf("时间格式须为 YYYY-MM-DD HH:MM")
	}
	ms := t.UnixMilli()
	if ms <= time.Now().UnixMilli() {
		return 0, fmt.Errorf("执行时间须在当前时间之后")
	}
	return ms, nil
}

func parseLivePlanInterval(raw string) (*int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return nil, nil
	}
	mins, err := strconv.ParseInt(s, 10, 64)
	if err != nil || mins < 1 || mins > 525600 {
		return nil, fmt.Errorf("间隔分钟数须在 1 至 525600 之间，留空为一次性")
	}
	ms := mins * 60000
	return &ms, nil
}

func (st *liveMemoryPlanStore) submitPlanModal() {
	st.mu.Lock()
	if st.planFormBusy {
		st.mu.Unlock()
		return
	}
	mode := st.planModalMode
	id := st.planEditID
	rev := st.planEditRev
	proj := st.scopeProjectID
	sessID := st.planFormSessionID
	text := strings.TrimSpace(st.planFormText.Peek())
	atRaw := st.planFormAt.Peek()
	intRaw := st.planFormInterval.Peek()
	action := "reminder"
	if st.planFormActionIdx.Peek() == 1 {
		action = "agent"
	}

	atMs, err := parseLivePlanTime(atRaw)
	if err != nil {
		st.planFormErr = err.Error()
		st.mu.Unlock()
		st.bump()
		return
	}
	var method string
	var params map[string]any
	switch mode {
	case "once":
		method = "plan.once"
		params = map[string]any{"id": id, "revision": rev, "at": atMs}
	case "edit":
		if text == "" {
			st.planFormErr = "请填写计划内容"
			st.mu.Unlock()
			st.bump()
			return
		}
		iv, ivErr := parseLivePlanInterval(intRaw)
		if ivErr != nil {
			st.planFormErr = ivErr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		method = "plan.edit"
		params = map[string]any{"id": id, "revision": rev, "text": text, "at": atMs, "intervalMs": iv, "action": action}
	default:
		if sessID == "" {
			st.planFormErr = "请选择回传会话"
			st.mu.Unlock()
			st.bump()
			return
		}
		if text == "" {
			st.planFormErr = "请填写计划内容"
			st.mu.Unlock()
			st.bump()
			return
		}
		iv, ivErr := parseLivePlanInterval(intRaw)
		if ivErr != nil {
			st.planFormErr = ivErr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		method = "plan.create"
		params = map[string]any{"text": text, "at": atMs, "intervalMs": iv, "action": action, "sessionId": sessID}
	}

	st.planFormBusy = true
	st.planFormErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call(method, proj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.planFormBusy = false
		if err != nil {
			st.planFormErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var saved livePlanRecord
		if json.Unmarshal(raw, &saved) == nil && saved.ID != "" {
			st.selectedPlanID = saved.ID
			st.planSelectGen++
		}
		st.planNotice = "计划已保存"
		st.mu.Unlock()
		st.planModalOpen.Set(false)
		st.bump()
		st.loadPlans()
	})
}

func (st *liveMemoryPlanStore) setPlanState(id string, rev int64, nextState string) {
	proj := st.scope()
	st.lc.Call("plan.state", proj, map[string]any{
		"id":       id,
		"revision": rev,
		"state":    nextState,
	}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		if err != nil {
			st.planErr = formatLiveError(err)
			st.planCancelArmID = ""
			st.mu.Unlock()
			st.bump()
			return
		}
		st.planErr = ""
		st.planCancelArmID = ""
		st.planNotice = "计划状态已更新为 " + livePlanStateLabel(nextState)
		st.mu.Unlock()
		st.loadPlans()
	})
}

// ---------- UI Rendering ----------

func liveScopeBar(st *liveMemoryPlanStore, p Colors) {
	st.mu.Lock()
	curProj := st.scopeProjectID
	projects := append([]liveProjectRecord(nil), st.projects...)
	st.mu.Unlock()

	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true),
	)).Children(func() {
		kitMuted(false, "作用域：")
		liveScopeChip(p, "私人工作台", curProj == "", func() { st.setScope("") })
		for _, proj := range projects {
			proj := proj
			if proj.State != "" && proj.State != "active" {
				continue
			}
			label := proj.Title
			if label == "" {
				label = proj.ID
			}
			liveScopeChip(p, label, curProj == proj.ID, func() { st.setScope(proj.ID) })
		}
	})
}

func liveScopeChip(p Colors, label string, active bool, onClick func()) {
	bg := s.Transparent
	fg := p.Muted
	bd := p.Line
	if active {
		bg = p.Hover()
		fg = p.Ink
		bd = p.Strong
	}
	ui.Button(label).Style(s.Of(
		s.Padding(4, 10), s.Radius(kitRadiusInner),
		s.Background(bg), s.TextColor(fg), s.BorderWidth(1), s.BorderColor(bd),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.Cursor(s.CursorPointer),
	)).OnClick(onClick)
}

func liveMemoryPageDraw(a *App) {
	st := liveMemoryPlanStoreFor(a)
	if st == nil {
		return
	}
	st.ensureLoaded()
	p := palette(false)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(p.Card), s.Font(kitFontSans),
	)).Children(func() {
		ui.Dynamic(func() {
			_ = st.rev.Get()
			liveMemoryPageBody(a, st, p)
		})
	})
	liveMemoryProposeDialog(st, p)
}

func liveMemoryPageBody(a *App, st *liveMemoryPlanStore, p Colors) {
	st.mu.Lock()
	mems := append([]liveMemoryRecord(nil), st.memories...)
	loading := st.memLoading
	errMsg := st.memErr
	notice := st.memNotice
	selID := st.selectedMemID
	history := append([]liveMemoryHistoryRecord(nil), st.memHistory...)
	histErr := st.memHistoryErr
	srcMsg := st.memSourceMsg
	srcErr := st.memSourceErr
	forgetArm := st.memForgetArmedID
	mergeTarget := st.memMergeTargetID
	sessions := append([]liveSession(nil), st.sessions...)
	proj := st.scopeProjectID
	st.mu.Unlock()

	filterStates := []string{"", "candidate", "active", "archived", "rejected"}
	filterIdx := st.memFilterIdx.Get()
	if filterIdx < 0 || filterIdx >= len(filterStates) {
		filterIdx = 0
	}
	wantState := filterStates[filterIdx]
	q := strings.ToLower(strings.TrimSpace(st.memSearchSig.Get()))

	var filtered []liveMemoryRecord
	var selected *liveMemoryRecord
	for i := range mems {
		m := mems[i]
		if m.ID == selID {
			selected = &mems[i]
		}
		if wantState != "" && m.State != wantState {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(m.Title+"\n"+m.Text), q) {
			continue
		}
		filtered = append(filtered, m)
	}

	// Header
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18, 28, 14), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
				kitTitle(false, "记忆中心")
				kitCount(false, fmt.Sprintf("%d 条", len(mems)))
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				kitButton(false, kitBtnGhost, "刷新", func() { st.refreshAll() })
				kitButton(false, kitBtnPrimary, "从消息提出候选", func() {
					liveMemoryProposeFromMessage(a, proj, st.lc.SessionID(), "", "")
				})
			})
		})
		liveScopeBar(st, p)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Wrap(true))).Children(func() {
			kitSegmented(false, []string{"全部", "待确认", "已确认", "已归档", "已拒绝"}, st.memFilterIdx)
			ui.Box().Style(s.Width(220)).Children(func() {
				kitSearchInput(false, st.memSearchSig, "搜索记忆标题或正文...")
			})
		})
		if loading {
			kitStatus(false, kitToneLive, "正在同步服务记忆...")
		}
		if errMsg != "" {
			kitStatus(false, kitToneErr, errMsg)
		} else if notice != "" {
			kitStatus(false, kitToneOK, notice)
		}
	})

	narrow := ui.Current().Size().Get().Width <= liveMemPageNarrowMax
	if narrow {
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(16))).Children(func() {
				liveMemoryListPane(st, p, filtered, selID)
				if selected != nil {
					liveMemoryDetailPane(a, st, p, *selected, mems, sessions, history, histErr, srcMsg, srcErr, forgetArm, mergeTarget)
				}
			})
		})
		return
	}

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(16, 24))).Children(func() {
			liveMemoryListPane(st, p, filtered, selID)
		})
		ui.ScrollView().Style(s.Of(
			s.Width(360), s.Height(s.Fill), s.Padding(16, 18),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		)).Children(func() {
			if selected != nil {
				liveMemoryDetailPane(a, st, p, *selected, mems, sessions, history, histErr, srcMsg, srcErr, forgetArm, mergeTarget)
			} else {
				kitMuted(false, "选择一条记忆查看详情、版本与来源")
			}
		})
	})
}

func liveMemoryListPane(st *liveMemoryPlanStore, p Colors, items []liveMemoryRecord, selID string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4))).Children(func() {
		if len(items) == 0 {
			kitMuted(false, "当前筛选条件下没有记忆记录。")
			return
		}
		for _, m := range items {
			m := m
			selected := m.ID == selID
			bg := s.Transparent
			if selected {
				bg = p.Hover()
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 12), s.Radius(8), s.Gap(6),
				s.Background(bg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() {
				st.selectMemory(m)
			}).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))).Children(func() {
					kitHeading(false, m.Title)
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						if m.Pinned {
							kitTag(false, "置顶")
						}
						if len(m.Shares) > 0 {
							kitTag(false, fmt.Sprintf("共享 %d", len(m.Shares)))
						}
						if m.Source != nil && *m.Source != "" {
							kitTag(false, "有来源")
						}
						kitStatus(false, liveMemStateTone(m.State), liveMemStateLabel(m.State))
					})
				})
				kitMuted(false, m.Text)
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))).Children(func() {
					kitMuted(false, fmt.Sprintf("会话 %s · v%d", m.SessionID, m.Revision))
					if m.State == "candidate" {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
							kitButton(false, kitBtnGhost, "拒绝", func() {
								st.changeMemory(m.ID, m.Revision, map[string]any{"state": "rejected"}, "已拒绝候选记忆")
							})
							kitButton(false, kitBtnPrimary, "确认纳入", func() {
								st.changeMemory(m.ID, m.Revision, map[string]any{"state": "active"}, "已确认纳入记忆")
							})
						})
					}
				})
			})
		}
	})
}

func liveMemoryDetailPane(
	a *App,
	st *liveMemoryPlanStore,
	p Colors,
	m liveMemoryRecord,
	all []liveMemoryRecord,
	sessions []liveSession,
	history []liveMemoryHistoryRecord,
	histErr string,
	srcMsg *liveMessage,
	srcErr string,
	forgetArm string,
	mergeTarget string,
) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(12))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
			kitHeading(false, "记忆详情")
			kitMuted(false, fmt.Sprintf("v%d · %s", m.Revision, liveMemStateLabel(m.State)))
		})

		if m.State != "rejected" {
			kitLabel(false, "标题")
			kitInput(false, st.memEditTitle, "记忆标题")
			kitLabel(false, "内容")
			kitTextArea(false, st.memEditText, "记忆正文", 96)
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true))).Children(func() {
				kitButton(false, kitBtnPrimary, "保存修正", func() {
					st.changeMemory(m.ID, m.Revision, map[string]any{
						"title": strings.TrimSpace(st.memEditTitle.Peek()),
						"text":  strings.TrimSpace(st.memEditText.Peek()),
					}, "已保存记忆修正")
				})
				if m.State == "candidate" {
					kitButton(false, kitBtnSecondary, "确认纳入", func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"state": "active"}, "已确认纳入记忆")
					})
					kitButton(false, kitBtnGhost, "拒绝候选", func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"state": "rejected"}, "已拒绝候选记忆")
					})
				} else if m.State == "active" {
					pinLabel := "置顶"
					if m.Pinned {
						pinLabel = "取消置顶"
					}
					kitButton(false, kitBtnSecondary, pinLabel, func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"pinned": !m.Pinned}, "已更新置顶状态")
					})
					kitButton(false, kitBtnGhost, "归档", func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"state": "archived", "shares": []string{}}, "已归档记忆")
					})
				}
			})
		} else {
			kitMuted(false, "已拒绝的候选不可再修改，仅可查看来源或遗忘删除。")
		}

		// Source message & jump back
		kitSectionTitle(false, "来源信息")
		ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(10, 12), s.Gap(6))).Children(func() {
			kitMuted(false, "归属会话："+m.SessionID)
			if m.Source != nil && *m.Source != "" {
				kitMuted(false, "来源消息编号："+*m.Source)
				if srcMsg != nil {
					kitBody(false, fmt.Sprintf("[%s] %s", srcMsg.Role, srcMsg.Text))
				} else if srcErr != "" {
					kitMuted(false, "来源消息读取失败："+srcErr)
				}
			} else {
				kitMuted(false, "无指定来源消息（直接录入）")
			}
			kitButton(false, kitBtnSecondary, "前往来源会话", func() {
				st.lc.OpenSession(st.scope(), m.SessionID)
				a.GoTo(1)
			})
		})

		// Share authorization (active memories only)
		if m.State == "active" {
			kitSectionTitle(false, "共享授权")
			ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(10, 12), s.Gap(6))).Children(func() {
				var targets []liveSession
				for _, sess := range sessions {
					if !sess.Archived && sess.ID != m.SessionID {
						targets = append(targets, sess)
					}
				}
				if len(targets) == 0 {
					kitMuted(false, "当前作用域没有其他可共享的活跃会话。")
				} else {
					for _, sess := range targets {
						sess := sess
						shared := liveContainsStr(m.Shares, sess.ID)
						label := sess.Title
						if label == "" {
							label = sess.ID
						}
						if shared {
							label = "✓ 已授权 · " + label
						} else {
							label = "+ 授权给 " + label
						}
						kitButton(false, kitBtnGhost, label, func() {
							nextShares := liveToggleStr(m.Shares, sess.ID)
							st.changeMemory(m.ID, m.Revision, map[string]any{"shares": nextShares}, "已更新共享授权")
						})
					}
				}
			})

			// Merge with another active memory in the same session
			var mergeCandidates []liveMemoryRecord
			for _, other := range all {
				if other.ID != m.ID && other.State == "active" && other.SessionID == m.SessionID {
					mergeCandidates = append(mergeCandidates, other)
				}
			}
			if len(mergeCandidates) > 0 {
				kitSectionTitle(false, "合并同会话记忆")
				ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(10, 12), s.Gap(6))).Children(func() {
					for _, other := range mergeCandidates {
						other := other
						if mergeTarget == other.ID {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
								kitButton(false, kitBtnDanger, "确认合并「"+other.Title+"」", func() {
									st.mergeMemory(m, other)
								})
								kitButton(false, kitBtnGhost, "取消", func() {
									st.mu.Lock()
									st.memMergeTargetID = ""
									st.mu.Unlock()
									st.bump()
								})
							})
						} else {
							kitButton(false, kitBtnGhost, "并入："+other.Title, func() {
								st.mu.Lock()
								st.memMergeTargetID = other.ID
								st.mu.Unlock()
								st.bump()
							})
						}
					}
				})
			}
		}

		// Version history
		kitSectionTitle(false, "版本历史")
		if histErr != "" {
			kitMuted(false, "版本加载失败："+histErr)
		} else if len(history) == 0 {
			kitMuted(false, "暂无历史版本")
		} else {
			for i := len(history) - 1; i >= 0; i-- {
				h := history[i]
				ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(8, 10), s.Gap(3))).Children(func() {
					kitLabel(false, fmt.Sprintf("v%d · %s (%s)", h.Record.Revision, h.Record.Title, liveMemStateLabel(h.Record.State)))
					kitMuted(false, h.Record.Text)
				})
			}
		}

		// Delete protection
		kitSectionTitle(false, "删除保护")
		if forgetArm == m.ID {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
				kitButton(false, kitBtnDanger, "确认永久遗忘", func() {
					st.forgetMemory(m.ID, m.Revision)
				})
				kitButton(false, kitBtnGhost, "取消", func() {
					st.mu.Lock()
					st.memForgetArmedID = ""
					st.mu.Unlock()
					st.bump()
				})
			})
		} else {
			kitButton(false, kitBtnGhost, "遗忘此记忆", func() {
				st.mu.Lock()
				st.memForgetArmedID = m.ID
				st.mu.Unlock()
				st.bump()
			})
		}
	})
}

func liveMemoryProposeDialog(st *liveMemoryPlanStore, p Colors) {
	ui.Dialog(st.proposeOpen, func(panel ui.Element) {
		panel.Label("从真实消息提出记忆候选").Style(
			s.Width(s.Fill), s.MaxWidth(480), s.Direction(s.Vertical),
			s.Padding(18), s.Gap(10), s.Radius(16),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Font(kitFontSans),
		).Children(func() {
			kitTitle(false, "从真实消息提出记忆候选")
			ui.Dynamic(func() {
				_ = st.rev.Get()
				st.mu.Lock()
				sessions := append([]liveSession(nil), st.sessions...)
				sessID := st.proposeSessionID
				msgs := append([]liveMessage(nil), st.proposeMessages...)
				msgID := st.proposeMsgID
				errText := st.proposeErr
				busy := st.proposeBusy
				st.mu.Unlock()

				kitLabel(false, "1. 选择来源会话")
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true))).Children(func() {
					for _, sess := range sessions {
						sess := sess
						if sess.Archived {
							continue
						}
						label := sess.Title
						if label == "" {
							label = sess.ID
						}
						liveScopeChip(p, label, sess.ID == sessID, func() {
							st.mu.Lock()
							st.proposeSessionID = sess.ID
							st.proposeMsgID = ""
							st.mu.Unlock()
							st.bump()
							st.loadProposeMessages(sess.ID)
						})
					}
				})

				kitLabel(false, "2. 选择真实消息（可选）")
				if len(msgs) == 0 {
					kitMuted(false, "该会话暂无可用消息，可直接录入或切换会话。")
				} else {
					ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(120))).Children(func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
							for _, msg := range msgs {
								msg := msg
								preview := strings.TrimSpace(msg.Text)
								if len([]rune(preview)) > 48 {
									preview = string([]rune(preview)[:48]) + "…"
								}
								liveScopeChip(p, fmt.Sprintf("[%s] %s", msg.Role, preview), msg.ID == msgID, func() {
									st.mu.Lock()
									st.proposeMsgID = msg.ID
									st.mu.Unlock()
									if strings.TrimSpace(st.proposeText.Peek()) == "" {
										st.proposeText.Set(msg.Text)
									}
									if strings.TrimSpace(st.proposeTitle.Peek()) == "" {
										t := strings.TrimSpace(msg.Text)
										if len([]rune(t)) > 20 {
											t = string([]rune(t)[:20])
										}
										st.proposeTitle.Set(t)
									}
									st.bump()
								})
							}
						})
					})
				}

				kitLabel(false, "3. 候选标题与内容")
				kitInput(false, st.proposeTitle, "记忆标题")
				kitTextArea(false, st.proposeText, "记忆正文（不含密钥或口令）", 84)

				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
					kitLabel(false, "立即确认纳入（不经待确认）")
					kitSwitch(false, st.proposeConfirm)
				})

				if errText != "" {
					kitStatus(false, kitToneErr, errText)
				}
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8))).Children(func() {
					kitButton(false, kitBtnGhost, "取消", func() { st.proposeOpen.Set(false) })
					label := "提交候选"
					if busy {
						label = "提交中..."
					}
					kitButton(false, kitBtnPrimary, label, func() { st.submitPropose() })
				})
			})
		})
	})
}

func livePlansPageDraw(a *App) {
	st := liveMemoryPlanStoreFor(a)
	if st == nil {
		return
	}
	st.ensureLoaded()
	p := palette(false)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(p.Card), s.Font(kitFontSans),
	)).Children(func() {
		ui.Dynamic(func() {
			_ = st.rev.Get()
			livePlansPageBody(a, st, p)
		})
	})
	livePlanModalDialog(st, p)
}

func livePlansPageBody(a *App, st *liveMemoryPlanStore, p Colors) {
	st.mu.Lock()
	plans := append([]livePlanRecord(nil), st.plans...)
	loading := st.planLoading
	errMsg := st.planErr
	notice := st.planNotice
	selID := st.selectedPlanID
	runs := append([]livePlanRunRecord(nil), st.planRuns...)
	runsLoading := st.planRunsLoading
	runsErr := st.planRunsErr
	cancelArm := st.planCancelArmID
	sessions := append([]liveSession(nil), st.sessions...)
	st.mu.Unlock()

	var selected *livePlanRecord
	for i := range plans {
		if plans[i].ID == selID {
			selected = &plans[i]
			break
		}
	}

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18, 28, 14), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
				kitTitle(false, "定时计划")
				kitCount(false, fmt.Sprintf("%d 项", len(plans)))
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				kitButton(false, kitBtnGhost, "刷新", func() { st.refreshAll() })
				kitButton(false, kitBtnPrimary, "新建计划", func() { st.openPlanCreateModal() })
			})
		})
		liveScopeBar(st, p)
		if loading {
			kitStatus(false, kitToneLive, "正在同步定时计划...")
		}
		if errMsg != "" {
			kitStatus(false, kitToneErr, errMsg)
		} else if notice != "" {
			kitStatus(false, kitToneOK, notice)
		}
	})

	narrow := ui.Current().Size().Get().Width <= liveMemPageNarrowMax
	if narrow {
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(16))).Children(func() {
				livePlansListPane(st, p, plans, selID, cancelArm, sessions)
				if selected != nil {
					livePlanRunsPane(a, st, *selected, runs, runsLoading, runsErr)
				}
			})
		})
		return
	}

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(16, 24))).Children(func() {
			livePlansListPane(st, p, plans, selID, cancelArm, sessions)
		})
		ui.ScrollView().Style(s.Of(
			s.Width(360), s.Height(s.Fill), s.Padding(16, 18),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		)).Children(func() {
			if selected != nil {
				livePlanRunsPane(a, st, *selected, runs, runsLoading, runsErr)
			} else {
				kitMuted(false, "选择一项计划查看执行记录与回传会话")
			}
		})
	})
}

func livePlansListPane(st *liveMemoryPlanStore, p Colors, plans []livePlanRecord, selID, cancelArm string, sessions []liveSession) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6))).Children(func() {
		if len(plans) == 0 {
			kitMuted(false, "当前作用域暂无定时计划，点击「新建计划」创建。")
			return
		}
		for _, pl := range plans {
			pl := pl
			bg := s.Transparent
			if pl.ID == selID {
				bg = p.Hover()
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 12), s.Radius(8), s.Gap(6),
				s.Background(bg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() {
				st.selectPlan(pl.ID)
			}).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))).Children(func() {
					kitHeading(false, pl.Text)
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						if pl.Action == "agent" {
							kitTag(false, "交办会话")
						} else {
							kitTag(false, "系统提醒")
						}
						if pl.IntervalMs != nil && *pl.IntervalMs > 0 {
							kitTag(false, fmt.Sprintf("每 %d 分钟", *pl.IntervalMs/60000))
						} else {
							kitTag(false, "一次性")
						}
						kitStatus(false, livePlanStateTone(pl.State), livePlanStateLabel(pl.State))
					})
				})

				sessName := liveSessionLabel(sessions, pl.SessionID)
				nextStr := "无待执行"
				if pl.Override != nil {
					nextStr = "调期：" + liveFormatMillis(*pl.Override)
				} else if pl.NextAt != nil {
					nextStr = "下次：" + liveFormatMillis(*pl.NextAt)
				}
				kitMuted(false, fmt.Sprintf("回传会话：%s · %s · v%d", sessName, nextStr, pl.Revision))

				if pl.State == "active" || pl.State == "paused" {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true))).Children(func() {
						kitButton(false, kitBtnGhost, "编辑", func() { st.openPlanEditModal(pl, "edit") })
						kitButton(false, kitBtnGhost, "仅调下次", func() { st.openPlanEditModal(pl, "once") })
						if pl.State == "active" {
							kitButton(false, kitBtnSecondary, "暂停", func() { st.setPlanState(pl.ID, pl.Revision, "paused") })
						} else {
							kitButton(false, kitBtnSecondary, "恢复", func() { st.setPlanState(pl.ID, pl.Revision, "active") })
						}
						if cancelArm == pl.ID {
							kitButton(false, kitBtnDanger, "确认取消计划", func() { st.setPlanState(pl.ID, pl.Revision, "cancelled") })
							kitButton(false, kitBtnGhost, "保留", func() {
								st.mu.Lock()
								st.planCancelArmID = ""
								st.mu.Unlock()
								st.bump()
							})
						} else {
							kitButton(false, kitBtnGhost, "取消计划", func() {
								st.mu.Lock()
								st.planCancelArmID = pl.ID
								st.mu.Unlock()
								st.bump()
							})
						}
					})
				}
			})
		}
	})
}

func livePlanRunsPane(a *App, st *liveMemoryPlanStore, pl livePlanRecord, runs []livePlanRunRecord, loading bool, errMsg string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
			kitHeading(false, "执行与回传记录")
			kitCount(false, fmt.Sprintf("%d 次", len(runs)))
		})
		kitMuted(false, "计划："+pl.Text)
		kitButton(false, kitBtnSecondary, "打开指定回传会话", func() {
			st.lc.OpenSession(st.scope(), pl.SessionID)
			a.GoTo(1)
		})
		if loading {
			kitStatus(false, kitToneLive, "正在加载执行记录...")
		}
		if errMsg != "" {
			kitStatus(false, kitToneErr, errMsg)
		}
		if len(runs) == 0 && !loading {
			kitMuted(false, "暂无执行记录")
			return
		}
		for _, r := range runs {
			r := r
			ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(10, 12), s.Gap(6))).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
					kitStatus(false, liveRunStateTone(r.State), liveRunStateLabel(r.State))
					kitMuted(false, liveFormatMillis(r.ScheduledAt))
				})
				if r.Result != nil && *r.Result != "" {
					kitBody(false, *r.Result)
				}
				kitMuted(false, fmt.Sprintf("回传会话：%s · 消息 %s", r.SessionID, r.MessageID))
				kitButton(false, kitBtnGhost, "查看回传会话", func() {
					st.lc.OpenSession(st.scope(), r.SessionID)
					a.GoTo(1)
				})
			})
		}
	})
}

func livePlanModalDialog(st *liveMemoryPlanStore, p Colors) {
	ui.Dialog(st.planModalOpen, func(panel ui.Element) {
		panel.Label("计划设置").Style(
			s.Width(s.Fill), s.MaxWidth(460), s.Direction(s.Vertical),
			s.Padding(18), s.Gap(10), s.Radius(16),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Font(kitFontSans),
		).Children(func() {
			ui.Dynamic(func() {
				_ = st.rev.Get()
				st.mu.Lock()
				mode := st.planModalMode
				sessions := append([]liveSession(nil), st.sessions...)
				sessID := st.planFormSessionID
				errText := st.planFormErr
				busy := st.planFormBusy
				st.mu.Unlock()

				title := "新建定时计划"
				if mode == "edit" {
					title = "编辑定时计划"
				} else if mode == "once" {
					title = "仅调整下一次执行"
				}
				kitTitle(false, title)

				if mode != "once" {
					kitLabel(false, "计划内容")
					kitInput(false, st.planFormText, "例如：汇总今日构建状态")
					kitLabel(false, "执行方式")
					kitSegmented(false, []string{"系统提醒", "交办会话"}, st.planFormActionIdx)
				}
				kitLabel(false, "执行时间（YYYY-MM-DD HH:MM）")
				kitInput(false, st.planFormAt, "2027-01-01 09:00")
				if mode != "once" {
					kitLabel(false, "重复间隔（分钟，留空为一次性）")
					kitInput(false, st.planFormInterval, "例如：60")
				}
				if mode == "create" {
					kitLabel(false, "授权回传会话")
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true))).Children(func() {
						var activeCount int
						for _, sess := range sessions {
							sess := sess
							if sess.Archived {
								continue
							}
							activeCount++
							label := sess.Title
							if label == "" {
								label = sess.ID
							}
							liveScopeChip(p, label, sess.ID == sessID, func() {
								st.mu.Lock()
								st.planFormSessionID = sess.ID
								st.mu.Unlock()
								st.bump()
							})
						}
						if activeCount == 0 {
							kitMuted(false, "当前作用域无已授权的活跃会话")
						}
					})
				}
				if errText != "" {
					kitStatus(false, kitToneErr, errText)
				}
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8))).Children(func() {
					kitButton(false, kitBtnGhost, "取消", func() { st.planModalOpen.Set(false) })
					btnLabel := "保存"
					if busy {
						btnLabel = "提交中..."
					}
					kitButton(false, kitBtnPrimary, btnLabel, func() { st.submitPlanModal() })
				})
			})
		})
	})
}

func liveMemStateLabel(state string) string {
	switch state {
	case "candidate":
		return "待确认"
	case "active":
		return "已确认"
	case "archived":
		return "已归档"
	case "rejected":
		return "已拒绝"
	default:
		return state
	}
}

func liveMemStateTone(state string) kitTone {
	switch state {
	case "candidate":
		return kitToneWarn
	case "active":
		return kitToneOK
	case "rejected":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func livePlanStateLabel(state string) string {
	switch state {
	case "active":
		return "启用中"
	case "paused":
		return "已暂停"
	case "cancelled":
		return "已取消"
	case "done":
		return "已完成"
	default:
		return state
	}
}

func livePlanStateTone(state string) kitTone {
	switch state {
	case "active":
		return kitToneOK
	case "paused":
		return kitToneWarn
	case "cancelled":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveRunStateLabel(state string) string {
	switch state {
	case "queued":
		return "已排队"
	case "completed":
		return "已回传"
	case "stopped":
		return "已停止"
	case "uncertain":
		return "结果未知"
	case "failed":
		return "执行失败"
	default:
		return state
	}
}

func liveRunStateTone(state string) kitTone {
	switch state {
	case "completed":
		return kitToneOK
	case "queued":
		return kitToneLive
	case "uncertain":
		return kitToneWarn
	case "failed":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveFormatMillis(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	return time.UnixMilli(ms).Local().Format("2006-01-02 15:04")
}

func liveSessionLabel(sessions []liveSession, id string) string {
	for _, s := range sessions {
		if s.ID == id && s.Title != "" {
			return s.Title
		}
	}
	return id
}

func liveContainsStr(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func liveToggleStr(items []string, target string) []string {
	out := make([]string, 0, len(items)+1)
	removed := false
	for _, item := range items {
		if item == target {
			removed = true
			continue
		}
		out = append(out, item)
	}
	if !removed {
		out = append(out, target)
	}
	return out
}
