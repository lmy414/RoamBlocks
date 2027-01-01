package main

import (
	"encoding/json"
	"fmt"
	"math"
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
	registerLiveMessageAction(func(a *App, _ *liveClient, _ bool, p Colors, m liveMessage) {
		if m.Hidden || m.ID == "" || m.SessionID == "" || strings.TrimSpace(m.Text) == "" {
			return
		}
		liveInlineAction(p, "提出记忆候选", func() {
			projID := ""
			if m.ProjectID != nil {
				projID = *m.ProjectID
			}
			liveMemoryProposeFromMessage(a, projID, m.SessionID, m.ID, m.Text)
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
	Name  string `json:"name"`
	State string `json:"state"`
}

type livePagedList[T any] struct {
	Items []T    `json:"items"`
	Next  *int64 `json:"next"`
}

// liveMemoryPlanStore holds real-service state for Page 13 (memory.*) and Page 6 (plan.*).
type liveMemoryPlanStore struct {
	lc *liveClient

	mu                                         sync.Mutex
	closed                                     bool
	initialized                                bool
	unsub                                      func()
	scopeProjectID                             string
	scopeGen                                   uint64
	sessionRequest, memoryRequest, planRequest uint64
	projects                                   []liveProjectRecord
	sessions                                   []liveSession

	// Memory state
	memories                                          []liveMemoryRecord
	memLoading                                        bool
	memErr                                            string
	memNotice                                         string
	memFilterIdx                                      *ui.Signal[int]
	memSearchSig                                      *ui.Signal[string]
	selectedMemID                                     string
	memSelectGen, memHistoryRequest, memSourceRequest uint64
	memHistory                                        []liveMemoryHistoryRecord
	memHistoryLoading                                 bool
	memHistoryErr                                     string
	memSourceMsg                                      *liveMessage
	memSourceErr                                      string
	memEditTitle                                      *ui.Signal[string]
	memEditActive                                     bool
	memEditRevision                                   int64
	memEditText                                       *ui.Signal[string]
	memForgetArmedID                                  string
	memMergeTargetID                                  string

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
	proposeGen       uint64
	proposeFixed     bool

	// Plan state
	plans                              []livePlanRecord
	planLoading                        bool
	planErr                            string
	planNotice                         string
	selectedPlanID                     string
	planSelectGen                      uint64
	planDetailRequest, planRunsRequest uint64
	planDetailLoading                  bool
	planDetailErr                      string
	planRuns                           []livePlanRunRecord
	planRunsLoading                    bool
	planRunsErr                        string
	planCancelArmID                    string

	// Create/Edit/Once plan modal
	planModalOpen     *ui.Signal[bool]
	planModalMode     string // "create", "edit", "once"
	planEditID        string
	planEditRev       int64
	planFormText      *ui.Signal[string]
	planFormAt        *ui.Signal[string]
	planFormInterval  *ui.Signal[string]
	planFormActionIdx *ui.Signal[int] // 0 reminder, 1 agent
	planFormSessionID *ui.Signal[string]
	planFormGen       uint64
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
			planFormSessionID: ui.NewSignal(""),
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
	st.scopeGen++
	st.sessions = nil
	st.memories = nil
	st.plans = nil
	st.memErr, st.memNotice = "", ""
	st.planErr, st.planNotice = "", ""
	st.memSourceErr, st.memHistoryErr = "", ""
	st.planDetailErr, st.planRunsErr = "", ""
	st.planDetailLoading, st.planRunsLoading = false, false
	st.proposeGen++
	st.planFormGen++
	st.proposeMessages = nil
	st.selectedMemID = ""
	st.memEditActive = false
	st.memHistory = nil
	st.memSourceMsg = nil
	st.memForgetArmedID = ""
	st.memMergeTargetID = ""
	st.selectedPlanID = ""
	st.planSelectGen++
	st.planRuns = nil
	st.planCancelArmID = ""
	st.mu.Unlock()
	st.proposeOpen.Set(false)
	st.planModalOpen.Set(false)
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
	case ev.Type == "message.changed":
		var ref struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &ref) != nil || ref.ID == "" {
			return
		}
		st.mu.Lock()
		var current liveMemoryRecord
		for _, m := range st.memories {
			if m.ID == st.selectedMemID && m.Source != nil && *m.Source == ref.ID {
				current = m
				st.memSourceMsg = nil
				break
			}
		}
		st.mu.Unlock()
		if current.ID != "" {
			st.bump()
			st.loadSourceMessage(curProj, current.ID, current.SessionID, ref.ID)
		}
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
			st.memoryRequest++ // an in-flight list may still contain the forgotten record
			if st.selectedMemID == payload.ID {
				st.selectedMemID = ""
				st.memEditActive = false
				st.memHistory = nil
				st.memSourceMsg = nil
			}
			if st.memForgetArmedID == payload.ID {
				st.memForgetArmedID = ""
			}
			st.mu.Unlock()
			st.bump()
		}
		st.loadMemories()
	case strings.HasPrefix(ev.Type, "memory.") || strings.HasPrefix(ev.Type, "memoryHistory."):
		st.loadMemories()
	case strings.HasPrefix(ev.Type, "plan.") || strings.HasPrefix(ev.Type, "planRun."):
		st.loadPlans()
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
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.sessionRequest++
	req := st.sessionRequest
	st.mu.Unlock()
	st.lc.Call("session.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var res livePagedList[liveSession]
		if json.Unmarshal(raw, &res) == nil {
			st.mu.Lock()
			if !st.closed && st.scopeGen == scope && st.sessionRequest == req {
				st.sessions = res.Items
			}
			st.mu.Unlock()
			st.bump()
		}
	})
}

func (st *liveMemoryPlanStore) loadMemories() {
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.memoryRequest++
	req := st.memoryRequest
	st.memLoading = true
	st.memErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("memory.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope || st.memoryRequest != req {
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
		var previous liveMemoryRecord
		for _, item := range st.memories {
			if item.ID == st.selectedMemID {
				previous = item
				break
			}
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
		if selID != previous.ID {
			st.memSelectGen++
			st.memEditActive = false
			st.memHistory, st.memSourceMsg = nil, nil
			st.memHistoryErr, st.memSourceErr = "", ""
			st.memForgetArmedID, st.memMergeTargetID = "", ""
		} else if sel != nil && sel.Revision != previous.Revision {
			st.memForgetArmedID, st.memMergeTargetID = "", ""
		}
		var selTitle, selText, srcID, srcSession string
		hasSel := sel != nil
		if hasSel {
			selTitle = sel.Title
			selText = sel.Text
			if sel.Source != nil {
				srcID, srcSession = *sel.Source, sel.SessionID
			}
		}
		st.mu.Unlock()
		if hasSel && (selID != previous.ID || (st.memEditTitle.Peek() == previous.Title && st.memEditText.Peek() == previous.Text)) {
			st.memEditTitle.Set(selTitle)
			st.memEditText.Set(selText)
		}
		st.bump()
		if selID != "" {
			st.loadMemoryHistory(selID)
		}
		if srcID != "" {
			st.loadSourceMessage(proj, selID, srcSession, srcID)
		}
	})
}

func (st *liveMemoryPlanStore) selectMemory(m liveMemoryRecord) {
	st.mu.Lock()
	st.selectedMemID = m.ID
	st.memEditActive = false
	st.memSelectGen++
	st.memHistory = nil
	st.memHistoryErr = ""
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
		st.loadSourceMessage(proj, m.ID, m.SessionID, srcID)
	}
}

func (st *liveMemoryPlanStore) setMemoryEdit(m liveMemoryRecord, edit bool) {
	st.mu.Lock()
	st.memEditActive, st.memEditRevision = edit, m.Revision
	st.mu.Unlock()
	st.memEditTitle.Set(m.Title)
	st.memEditText.Set(m.Text)
	st.bump()
}

func (st *liveMemoryPlanStore) loadMemoryHistory(memID string) {
	st.mu.Lock()
	if st.selectedMemID != memID {
		st.mu.Unlock()
		return
	}
	proj, scope, gen := st.scopeProjectID, st.scopeGen, st.memSelectGen
	st.memHistoryRequest++
	req := st.memHistoryRequest
	st.memHistoryLoading = true
	st.memHistoryErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("memory.history", proj, map[string]any{"id": memID, "limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope || st.memSelectGen != gen || st.memHistoryRequest != req || st.selectedMemID != memID {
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

func (st *liveMemoryPlanStore) loadSourceMessage(proj, memID, sessionID, msgID string) {
	st.mu.Lock()
	if st.scopeProjectID != proj || st.selectedMemID != memID {
		st.mu.Unlock()
		return
	}
	scope, gen := st.scopeGen, st.memSelectGen
	st.memSourceRequest++
	req := st.memSourceRequest
	st.mu.Unlock()
	st.lc.Call("message.get", proj, map[string]any{"id": msgID, "sessionId": sessionID}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope || st.memSelectGen != gen || st.memSourceRequest != req || st.selectedMemID != memID {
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
		if json.Unmarshal(raw, &msg) == nil && msg.ID == msgID && msg.SessionID == sessionID && liveRecordProject(msg.ProjectID) == proj && !msg.Hidden {
			st.memSourceMsg = &msg
			st.memSourceErr = ""
		} else {
			st.memSourceMsg = nil
			st.memSourceErr = "来源消息不可用"
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) changeMemory(id string, rev int64, patch map[string]any, notice string) {
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.mu.Unlock()
	params := map[string]any{
		"id":       id,
		"revision": rev,
	}
	for k, v := range patch {
		params[k] = v
	}
	st.lc.Call("memory.change", proj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.memErr = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.memErr = ""
		st.memNotice = notice
		if _, hasText := patch["text"]; hasText && st.selectedMemID == id && st.memEditRevision == rev {
			st.memEditActive = false
		}
		st.mu.Unlock()
		st.loadMemories()
		st.loadMemoryHistory(id)
	})
}

func (st *liveMemoryPlanStore) mergeMemory(m, other liveMemoryRecord) {
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.mu.Unlock()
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
		if st.closed || st.scopeGen != scope {
			st.mu.Unlock()
			return
		}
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
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.mu.Unlock()
	st.lc.Call("memory.forget", proj, map[string]any{
		"id":       id,
		"revision": rev,
	}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope {
			st.mu.Unlock()
			return
		}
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
	st.proposeGen++
	st.proposeFixed = messageID != ""
	st.proposeMessages = nil
	st.proposeSessionID = sessionID
	st.proposeMsgID = messageID
	st.proposeErr = ""
	st.proposeBusy = false
	trimmed := strings.TrimSpace(defaultText)
	title := liveTextPreview(trimmed, 24)
	st.mu.Unlock()
	st.proposeTitle.Set(title)
	st.proposeText.Set(trimmed)
	st.proposeConfirm.Set(false)
	st.proposeOpen.Set(true)
	st.bump()
	if messageID == "" {
		st.loadProposeMessages(sessionID)
	}
}

func (st *liveMemoryPlanStore) loadProposeMessages(sessionID string) {
	if sessionID == "" {
		return
	}
	st.mu.Lock()
	proj, gen := st.scopeProjectID, st.proposeGen
	st.mu.Unlock()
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
			if !st.closed && st.proposeGen == gen && st.scopeProjectID == proj && st.proposeSessionID == sessionID {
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
	if st.proposeFixed && msgID == "" {
		st.proposeErr = "请选择来源消息"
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
	proj, gen := st.scopeProjectID, st.proposeGen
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
		if st.closed || st.proposeGen != gen {
			st.mu.Unlock()
			return
		}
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
			st.memEditActive = false
		}
		if confirm {
			st.memNotice = "已直接录入并确认记忆"
		} else {
			st.memNotice = "已保存记忆候选"
		}
		st.mu.Unlock()
		st.proposeOpen.Set(false)
		st.bump()
		st.loadMemories()
	})
}

func (st *liveMemoryPlanStore) loadPlans() {
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.planRequest++
	req := st.planRequest
	st.planLoading = true
	st.planErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("plan.list", proj, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope || st.planRequest != req {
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
		last := make(map[string]livePlanRecord, len(st.plans))
		for _, p := range st.plans {
			last[p.ID] = p
		}
		for i, p := range res.Items {
			if prev := last[p.ID]; prev.Revision > p.Revision {
				res.Items[i] = prev
			} else if prev.ID == p.ID && prev.Revision != p.Revision && st.planCancelArmID == p.ID {
				st.planCancelArmID = ""
			}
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
			st.planRuns = nil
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
	st.planDetailLoading = true
	st.planDetailErr = ""
	st.planCancelArmID = ""
	st.mu.Unlock()
	st.bump()
	st.loadPlanDetail(planID)
	st.loadPlanRuns(planID)
}

func (st *liveMemoryPlanStore) loadPlanDetail(planID string) {
	st.mu.Lock()
	if planID == "" || st.selectedPlanID != planID {
		st.mu.Unlock()
		return
	}
	proj, gen := st.scopeProjectID, st.planSelectGen
	st.planDetailRequest++
	req := st.planDetailRequest
	st.planDetailLoading, st.planDetailErr = true, ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("plan.get", proj, map[string]any{"id": planID}, "", func(raw json.RawMessage, err error) {
		var latest livePlanRecord
		st.mu.Lock()
		if st.closed || st.selectedPlanID != planID || st.planSelectGen != gen || st.planDetailRequest != req {
			st.mu.Unlock()
			return
		}
		st.planDetailLoading = false
		switch {
		case err != nil:
			st.planDetailErr = formatLiveError(err)
		case json.Unmarshal(raw, &latest) != nil || latest.ID != planID || liveRecordProject(latest.ProjectID) != proj:
			st.planDetailErr = "无法核对计划"
		default:
			for i := range st.plans {
				if st.plans[i].ID == planID && st.plans[i].Revision <= latest.Revision {
					if st.plans[i].Revision != latest.Revision && st.planCancelArmID == planID {
						st.planCancelArmID = ""
					}
					st.plans[i] = latest
					break
				}
			}
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveMemoryPlanStore) loadPlanRuns(planID string) {
	st.mu.Lock()
	if planID == "" || st.selectedPlanID != planID {
		st.mu.Unlock()
		return
	}
	proj, gen := st.scopeProjectID, st.planSelectGen
	st.planRunsRequest++
	req := st.planRunsRequest
	st.planRunsLoading = true
	st.planRunsErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("plan.runs", proj, map[string]any{"id": planID, "limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.selectedPlanID != planID || st.planSelectGen != gen || st.planRunsRequest != req {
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
			st.planRuns = nil
			for _, run := range res.Items {
				if run.PlanID == planID && liveRecordProject(run.ProjectID) == proj {
					st.planRuns = append(st.planRuns, run)
				}
			}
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
	st.planFormGen++
	st.planFormErr = ""
	st.planFormBusy = false
	st.mu.Unlock()
	st.planFormSessionID.Set("")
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
		intervalStr = livePlanIntervalMinutes(*p.IntervalMs)
	}
	actionIdx := 0
	if p.Action == "agent" {
		actionIdx = 1
	}
	st.planFormGen++
	st.planFormErr = ""
	st.planFormBusy = false
	st.mu.Unlock()
	st.planFormSessionID.Set(p.SessionID)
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
		return 0, fmt.Errorf("请输入日期和时间，例如 2027-01-01 09:00")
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
	mins, err := strconv.ParseFloat(s, 64)
	if err != nil || !(mins >= 1 && mins <= 525600) {
		return nil, fmt.Errorf("重复间隔须在 1 分钟至 365 天之间")
	}
	ms := int64(math.Round(mins * 60000))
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
	proj, gen := st.scopeProjectID, st.planFormGen
	sessID := st.planFormSessionID.Peek()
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
		if !liveSessionAvailable(st.sessions, sessID) {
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
		if st.closed || st.planFormGen != gen {
			st.mu.Unlock()
			return
		}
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
			st.planRuns = nil
			st.planDetailLoading = true
		}
		st.planNotice = "计划已保存"
		st.mu.Unlock()
		st.planModalOpen.Set(false)
		st.bump()
		st.loadPlans()
	})
}

func (st *liveMemoryPlanStore) setPlanState(id string, rev int64, nextState string) {
	st.mu.Lock()
	proj, scope := st.scopeProjectID, st.scopeGen
	st.mu.Unlock()
	st.lc.Call("plan.state", proj, map[string]any{
		"id":       id,
		"revision": rev,
		"state":    nextState,
	}, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.scopeGen != scope {
			st.mu.Unlock()
			return
		}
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
	current := st.scopeProjectID
	projects := append([]liveProjectRecord(nil), st.projects...)
	st.mu.Unlock()

	const personal = "@personal" // Not a valid service project ID.
	options := []p06SessionOption{{ID: personal, Label: "私人工作台"}}
	for _, project := range projects {
		if project.ID == "" || project.Name == "" {
			continue
		}
		options = append(options, p06SessionOption{ID: project.ID, Label: project.Name})
	}
	if current == "" {
		current = personal
	}
	value := ui.NewSignal(current)
	ui.Watch(value.Get, func(projectID, _ string) {
		if projectID == personal {
			projectID = ""
		}
		st.setScope(projectID)
	})
	ui.Box().Style(s.Width(s.Fill), s.MaxWidth(240)).Children(func() {
		p06SessionSelect(value, "记忆和计划范围", options, p)
	})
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
					session := ""
					if st.lc.ProjectID() == proj && liveSessionAvailable(sessions, st.lc.SessionID()) {
						session = st.lc.SessionID()
					}
					liveMemoryProposeFromMessage(a, proj, session, "", "")
				})
			})
		})
		liveScopeBar(st, p)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Wrap(true))).Children(func() {
			kitSegmented(false, []string{"全部", "待确认", "已确认", "已归档", "已拒绝"}, st.memFilterIdx)
			ui.Box().Style(s.Width(220)).Children(func() {
				kitSearchInput(false, st.memSearchSig, "搜索记忆")
			})
		})
		if loading {
			kitStatus(false, kitToneLive, "正在载入记忆")
		}
		if errMsg != "" {
			kitStatus(false, kitToneErr, errMsg)
		} else if notice != "" {
			kitStatus(false, kitToneOK, notice)
		}
	})

	ui.Dynamic(func() {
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

		narrow := ui.Current().Size().Get().Width <= liveMemPageNarrowMax
		if narrow {
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(16))).Children(func() {
					liveMemoryListPane(st, p, filtered, sessions, selID)
					if selected != nil {
						liveMemoryDetailPane(a, st, p, *selected, mems, sessions, history, histErr, srcMsg, srcErr, forgetArm, mergeTarget)
					}
				})
			})
			return
		}

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal))).Children(func() {
			ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(16, 24))).Children(func() {
				liveMemoryListPane(st, p, filtered, sessions, selID)
			})
			ui.ScrollView().Style(s.Of(
				s.Width(360), s.Height(s.Fill), s.Padding(16, 18),
				s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
			)).Children(func() {
				if selected != nil {
					liveMemoryDetailPane(a, st, p, *selected, mems, sessions, history, histErr, srcMsg, srcErr, forgetArm, mergeTarget)
				} else {
					kitMuted(false, "未选择记忆")
				}
			})
		})
	})
}

func liveMemoryListPane(st *liveMemoryPlanStore, p Colors, items []liveMemoryRecord, sessions []liveSession, selID string) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p13DocWidth), s.AlignSelf(s.Center), s.Gap(4)).Children(func() {
		if len(items) == 0 {
			kitMuted(false, "没有符合条件的记忆")
			return
		}
		for _, candidateGroup := range []bool{true, false} {
			headingDrawn := false
			for _, item := range items {
				if (item.State == "candidate") != candidateGroup {
					continue
				}
				if !headingDrawn {
					label := "已处理记忆"
					if candidateGroup {
						label = "候选待确认"
					}
					kitSectionTitle(false, label)
					headingDrawn = true
				}
				attrs := liveRecordRowStyle(p, item.ID == selID, 14)
				ui.ButtonBase().Label("选择记忆：" + item.Title).Style(attrs...).OnClick(func() {
					st.selectMemory(item)
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
						ui.Text(item.Title).Style(p13Type(kitSizeBody, s.Medium, p.Ink))
						kitStatus(false, liveMemStateTone(item.State), liveMemStateLabel(item.State))
						if item.Pinned {
							kitTag(false, "置顶")
						}
					})
					kitMuted(false, item.Text).Style(s.MaxLines(2))
					kitSub(false, liveSessionLabel(sessions, item.SessionID))
				})
			}
		}
	})
}

// The native v12 06/13 rows use a divider and a wash for the current row.
func liveRecordRowStyle(p Colors, selected bool, padding float32) []s.Attr {
	bg := s.Transparent
	if selected {
		bg = p.Veil(0.03)
	}
	return []s.Attr{
		s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4),
		s.Padding(padding, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		s.Background(bg), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover())), s.Focused(s.Background(p.Active())),
	}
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

		st.mu.Lock()
		editing, editRev := st.memEditActive, st.memEditRevision
		st.mu.Unlock()
		if editing {
			kitInput(false, st.memEditTitle, "记忆标题").Label("记忆标题")
			kitTextArea(false, st.memEditText, "记忆内容", 96).Label("记忆内容")
			if editRev != m.Revision {
				kitMuted(false, "记忆已更新。取消编辑后可查看最新版。")
			}
		} else {
			kitLabel(false, m.Title)
			kitBody(false, m.Text)
		}
		if m.State != "rejected" {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
				if editing {
					kitButton(false, kitBtnPrimary, "保存修正", func() {
						st.changeMemory(m.ID, editRev, map[string]any{
							"title": strings.TrimSpace(st.memEditTitle.Peek()), "text": strings.TrimSpace(st.memEditText.Peek()),
						}, "已保存记忆修正")
					}).Disabled(editRev != m.Revision)
					kitButton(false, kitBtnGhost, "取消修改", func() {
						st.setMemoryEdit(m, false)
					})
					return
				}
				if m.State == "candidate" {
					kitButton(false, kitBtnPrimary, "确认纳入", func() {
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
					kitButton(false, kitBtnGhost, pinLabel, func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"pinned": !m.Pinned}, "已更新置顶状态")
					})
					kitButton(false, kitBtnGhost, "撤回记忆", func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"state": "archived", "shares": []string{}}, "已撤回记忆")
					})
				} else if m.State == "archived" {
					kitButton(false, kitBtnSecondary, "重新纳入", func() {
						st.changeMemory(m.ID, m.Revision, map[string]any{"state": "active"}, "已重新纳入记忆")
					})
				}
				kitButton(false, kitBtnGhost, "修改", func() { st.setMemoryEdit(m, true) })
			})
		}

		// Source message & jump back
		kitSectionTitle(false, "来源信息")
		ui.Column().Style(s.Of(kitWellStyle(false), s.Padding(10, 12), s.Gap(6))).Children(func() {
			kitLabel(false, liveSessionLabel(sessions, m.SessionID))
			if m.Source != nil && *m.Source != "" {
				if srcMsg != nil {
					kitBody(false, srcMsg.Text).Style(s.MaxLines(4))
				} else if srcErr != "" {
					kitMuted(false, "来源消息不可用")
					kitButton(false, kitBtnGhost, "重试", func() { st.loadSourceMessage(liveRecordProject(m.ProjectID), m.ID, m.SessionID, *m.Source) })
				}
			} else {
				kitMuted(false, "没有来源消息")
			}
			kitButton(false, kitBtnSecondary, "打开来源会话", func() {
				st.lc.OpenSession(liveRecordProject(m.ProjectID), m.SessionID)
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
					kitMuted(false, "没有其他可共享会话")
				} else {
					for _, sess := range targets {
						sess := sess
						shared := liveContainsStr(m.Shares, sess.ID)
						label := liveSessionLabel(sessions, sess.ID)
						if shared {
							label = "撤销授权：" + label
						} else {
							label = "授权给：" + label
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
		kitSectionTitle(false, "遗忘记忆")
		if forgetArm == m.ID {
			kitMuted(false, "遗忘后无法恢复正文和历史版本。")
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
	liveRecordsDialog(st.proposeOpen, p, func() string { return "提出记忆候选" }, func() {
		st.mu.Lock()
		sessions := append([]liveSession(nil), st.sessions...)
		sessID, fixed := st.proposeSessionID, st.proposeFixed
		msgs := append([]liveMessage(nil), st.proposeMessages...)
		msgID := st.proposeMsgID
		busy := st.proposeBusy
		st.mu.Unlock()
		if fixed {
			kitSub(false, "来源 · "+liveSessionLabel(sessions, sessID))
		} else {
			kitLabel(false, "来源会话")
			choice := ui.NewSignal(sessID)
			ui.Watch(choice.Get, func(id, _ string) {
				st.mu.Lock()
				if st.proposeBusy || id == st.proposeSessionID {
					st.mu.Unlock()
					return
				}
				st.proposeGen++
				st.proposeSessionID, st.proposeMsgID = id, ""
				st.proposeMessages = nil
				st.mu.Unlock()
				st.proposeTitle.Set("")
				st.proposeText.Set("")
				st.bump()
				st.loadProposeMessages(id)
			})
			p06SessionSelect(choice, "来源会话", append([]p06SessionOption{{ID: "", Label: "选择来源会话"}}, liveSessionOptions(sessions)...), p)
			if sessID != "" {
				kitLabel(false, "关联消息（可选）")
				message := ui.NewSignal(msgID)
				options := []p06SessionOption{{ID: "", Label: "不关联消息"}}
				for i := len(msgs) - 1; i >= 0; i-- {
					m := msgs[i]
					options = append(options, p06SessionOption{ID: m.ID, Label: liveTextPreview(m.Text, 52)})
				}
				ui.Watch(message.Get, func(id, _ string) {
					if id == "" {
						st.mu.Lock()
						if !st.proposeBusy && st.proposeSessionID == sessID {
							st.proposeMsgID = ""
						}
						st.mu.Unlock()
						return
					}
					for _, m := range msgs {
						if m.ID != id {
							continue
						}
						st.mu.Lock()
						if st.proposeBusy || st.proposeSessionID != sessID || st.proposeMsgID == id {
							st.mu.Unlock()
							return
						}
						st.proposeMsgID = id
						st.mu.Unlock()
						st.proposeTitle.Set(liveTextPreview(m.Text, 24))
						st.proposeText.Set(m.Text)
						st.bump()
						return
					}
				})
				if len(msgs) != 0 {
					p06SessionSelect(message, "来源消息", options, p)
				} else {
					kitSub(false, "暂无可选消息")
				}
			}
		}
		kitInput(false, st.proposeTitle, "记忆标题").Label("记忆标题")
		kitTextArea(false, st.proposeText, "记忆内容", 84).Label("记忆内容")
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			kitLabel(false, "同时纳入记忆")
			kitSwitch(false, st.proposeConfirm).Label("同时纳入记忆").Disabled(busy)
		})
	}, func() (string, bool) {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.proposeErr, st.proposeBusy
	}, st.rev, "保存候选", st.submitPropose)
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
	detailLoading, detailErr := st.planDetailLoading, st.planDetailErr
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
			kitStatus(false, kitToneLive, "正在载入计划")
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
				livePlansListPane(st, p, plans, selID, sessions)
				if selected != nil {
					livePlanRunsPane(a, st, p, *selected, sessions, runs, runsLoading, runsErr, detailLoading, detailErr, cancelArm)
				}
			})
		})
		return
	}

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(16, 24))).Children(func() {
			livePlansListPane(st, p, plans, selID, sessions)
		})
		ui.ScrollView().Style(s.Of(
			s.Width(360), s.Height(s.Fill), s.Padding(16, 18),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		)).Children(func() {
			if selected != nil {
				livePlanRunsPane(a, st, p, *selected, sessions, runs, runsLoading, runsErr, detailLoading, detailErr, cancelArm)
			} else {
				kitMuted(false, "未选择计划")
			}
		})
	})
}

func livePlansListPane(st *liveMemoryPlanStore, p Colors, plans []livePlanRecord, selID string, sessions []liveSession) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p13DocWidth), s.AlignSelf(s.Center)).Children(func() {
		if len(plans) == 0 {
			kitMuted(false, "暂无定时计划")
			return
		}
		for _, plan := range plans {
			ui.ButtonBase().Label("选择计划：" + plan.Text).Style(liveRecordRowStyle(p, plan.ID == selID, 15)...).OnClick(func() {
				st.selectPlan(plan.ID)
			}).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Text(plan.Text).Style(p13Type(kitSizeBody, s.Medium, p.Ink), s.MaxLines(2))
					kitStatus(false, livePlanStateTone(plan.State), livePlanStateLabel(plan.State))
				})
				frequency := "一次性"
				if plan.IntervalMs != nil {
					frequency = "每 " + livePlanIntervalMinutes(*plan.IntervalMs) + " 分钟"
				}
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					kitSub(false, frequency)
					kitSub(false, liveSessionLabel(sessions, plan.SessionID))
					if plan.Override != nil {
						kitSub(false, "下次改为 "+liveFormatMillis(*plan.Override))
					} else if plan.NextAt != nil {
						kitSub(false, "下次 "+liveFormatMillis(*plan.NextAt))
					}
				})
			})
		}
	})
}

func livePlanRunsPane(a *App, st *liveMemoryPlanStore, p Colors, pl livePlanRecord, sessions []liveSession, runs []livePlanRunRecord, loading bool, errMsg string, detailLoading bool, detailErr, cancelArm string) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		kitHeading(false, pl.Text)
		action := "系统提醒"
		if pl.Action == "agent" {
			action = "交办会话"
		}
		kitSub(false, action+" · "+liveSessionLabel(sessions, pl.SessionID))
		kitButton(false, kitBtnSecondary, "打开回传会话", func() {
			st.lc.OpenSession(liveRecordProject(pl.ProjectID), pl.SessionID)
			a.GoTo(1)
		})
		if detailLoading {
			kitMuted(false, "正在载入计划")
		} else if detailErr != "" {
			kitStatus(false, kitToneErr, detailErr)
			kitButton(false, kitBtnGhost, "重新读取计划", func() { st.loadPlanDetail(pl.ID) })
		} else if pl.State == "active" || pl.State == "paused" {
			if cancelArm == pl.ID {
				kitMuted(false, "取消后不再执行。已有记录会保留。")
			}
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				kitButton(false, kitBtnSecondary, "编辑", func() { st.openPlanEditModal(pl, "edit") })
				kitButton(false, kitBtnGhost, "仅调下次", func() { st.openPlanEditModal(pl, "once") })
				if pl.State == "active" {
					kitButton(false, kitBtnGhost, "暂停", func() { st.setPlanState(pl.ID, pl.Revision, "paused") })
				} else {
					kitButton(false, kitBtnGhost, "恢复", func() { st.setPlanState(pl.ID, pl.Revision, "active") })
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
		kitSectionTitle(false, "最近执行")
		switch {
		case loading:
			kitMuted(false, "正在载入执行记录")
		case errMsg != "":
			kitStatus(false, kitToneErr, errMsg)
		case len(runs) == 0:
			kitMuted(false, "暂无执行记录")
		}
		for i := len(runs) - 1; i >= 0; i-- {
			run := runs[i]
			ui.Column().Style(s.Width(s.Fill), s.Padding(11, 0), s.Gap(4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					kitStatus(false, liveRunStateTone(run.State), liveRunStateLabel(run.State))
					kitSub(false, liveFormatMillis(run.ScheduledAt)).Style(s.FontFeatures("tnum"))
				})
				if run.Result != nil && *run.Result != "" {
					kitBody(false, *run.Result)
				}
				if run.SessionID != "" && run.MessageID != "" {
					kitButton(false, kitBtnGhost, "查看回传 · "+liveSessionLabel(sessions, run.SessionID), func() {
						st.lc.OpenSession(liveRecordProject(run.ProjectID), run.SessionID)
						a.GoTo(1)
					})
				}
			})
		}
	})
}

func livePlanModalDialog(st *liveMemoryPlanStore, p Colors) {
	liveRecordsDialog(st.planModalOpen, p, func() string {
		st.mu.Lock()
		defer st.mu.Unlock()
		switch st.planModalMode {
		case "edit":
			return "编辑计划"
		case "once":
			return "仅调整下次"
		default:
			return "新建计划"
		}
	}, func() {
		st.mu.Lock()
		mode := st.planModalMode
		sessions := append([]liveSession(nil), st.sessions...)
		st.mu.Unlock()
		if mode != "once" {
			kitInput(false, st.planFormText, "计划内容").Label("计划内容")
		}
		kitLabel(false, "执行时间")
		kitInput(false, st.planFormAt, "年-月-日 时:分").Label("执行时间")
		if mode == "once" {
			return
		}
		kitInput(false, st.planFormInterval, "重复间隔（分钟；留空仅执行一次）").Label("重复间隔（分钟）")
		kitSegmented(false, []string{"系统提醒", "交办会话"}, st.planFormActionIdx)
		if mode == "create" {
			kitLabel(false, "回传会话")
			p06SessionSelect(st.planFormSessionID, "回传会话", liveSessionOptions(sessions), p)
		} else {
			kitSub(false, "回传至 "+liveSessionLabel(sessions, st.planFormSessionID.Peek()))
		}
	}, func() (string, bool) {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.planFormErr, st.planFormBusy
	}, st.rev, "保存", st.submitPlanModal)
}

func liveRecordsDialog(open *ui.Signal[bool], p Colors, title func() string, body func(), status func() (string, bool), rev *ui.Signal[uint64], saveLabel string, save func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Label(title()).Style(
			s.Width(s.Fill), s.MaxWidth(420), s.Direction(s.Vertical), s.Padding(18), s.Gap(10),
			s.Radius(16), s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.MaxHeight(func() float32 { return max(0, ui.Current().Size().Get().Height-p06DialogMargin) }),
		).Children(func() {
			kitTitle(false, title())
			p06DialogScroll(144, title(), func() {
				ui.Dynamic(func() {
					_ = rev.Get()
					body()
				})
			})
			ui.Dynamic(func() {
				_ = rev.Get()
				errText, busy := status()
				if errText != "" {
					kitStatus(false, kitToneErr, errText)
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
					kitButton(false, kitBtnGhost, "取消", func() { open.Set(false) })
					kitButton(false, kitBtnPrimary, saveLabel, save).Disabled(busy)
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

func liveRecordProject(projectID *string) string {
	if projectID != nil {
		return *projectID
	}
	return ""
}

func liveSessionLabel(sessions []liveSession, id string) string {
	for _, session := range sessions {
		if session.ID == id && session.Title != "" {
			return session.Title
		}
	}
	return "会话"
}

func liveSessionAvailable(sessions []liveSession, id string) bool {
	for _, session := range sessions {
		if id != "" && session.ID == id && !session.Archived {
			return true
		}
	}
	return false
}

func liveSessionOptions(sessions []liveSession) []p06SessionOption {
	var options []p06SessionOption
	for _, session := range sessions {
		if session.Archived || session.ID == "" {
			continue
		}
		label := liveSessionLabel(sessions, session.ID)
		if role := liveRoleLabel(session.Role); role != "" && role != label {
			label += " · " + role
		}
		options = append(options, p06SessionOption{ID: session.ID, Label: label})
	}
	return options
}

func liveTextPreview(text string, maxRunes int) string {
	chars := []rune(strings.Join(strings.Fields(text), " "))
	if len(chars) > maxRunes {
		return string(chars[:maxRunes]) + "…"
	}
	return string(chars)
}

func livePlanIntervalMinutes(ms int64) string {
	return strconv.FormatFloat(float64(ms)/60000, 'f', -1, 64)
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
