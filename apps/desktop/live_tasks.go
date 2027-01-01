package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func init() {
	registerLivePage(4, liveBoardPageDraw)
	registerLivePage(11, liveTaskPageDraw)
	registerLivePanel(PaneBoard, liveBoardPanelDraw)
}

const (
	liveTaskPageSize = 10
)

type liveTaskProject struct {
	ID           string   `json:"id"`
	Revision     int64    `json:"revision"`
	Name         string   `json:"name"`
	BotName      string   `json:"botName"`
	Description  string   `json:"description"`
	State        string   `json:"state"`
	Permissions  []string `json:"permissions"`
	Roots        []string `json:"roots"`
	GrantVersion int64    `json:"grantVersion"`
	ReviewMode   string   `json:"reviewMode"`
	Release      string   `json:"release"`
	MaxReworks   int      `json:"maxReworks"`
}

type liveTask struct {
	ID              string  `json:"id"`
	ProjectID       string  `json:"projectId"`
	Revision        int64   `json:"revision"`
	CreatedAt       int64   `json:"createdAt"`
	UpdatedAt       int64   `json:"updatedAt"`
	Title           string  `json:"title"`
	Text            string  `json:"text"`
	Criteria        string  `json:"criteria"`
	Write           bool    `json:"write"`
	BotID           string  `json:"botId"`
	SessionID       string  `json:"sessionId"`
	OriginID        string  `json:"originId"`
	OriginMessageID *string `json:"originMessageId"`
	Round           int     `json:"round"`
	State           string  `json:"state"`
	Paused          bool    `json:"paused"`
	Reason          *string `json:"reason"`
	JobID           string  `json:"jobId"`
	Branch          *string `json:"branch"`
	Tree            *string `json:"tree"`
	Head            *string `json:"head"`
	ReviewSessionID *string `json:"reviewSessionId"`
	Report          *string `json:"report"`
	Evidence        *string `json:"evidence"`
	Review          *string `json:"review"`
	Verdict         *string `json:"verdict"`
	Acceptance      *string `json:"acceptance"`
	Source          *string `json:"source"`
	GrantVersion    int64   `json:"grantVersion"`
}

type liveTaskStep struct {
	ID        string  `json:"id"`
	ProjectID string  `json:"projectId"`
	Revision  int64   `json:"revision"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
	TaskID    string  `json:"taskId"`
	SessionID string  `json:"sessionId"`
	Round     int     `json:"round"`
	State     string  `json:"state"`
	Text      string  `json:"text"`
	Evidence  *string `json:"evidence"`
	Head      *string `json:"head"`
	Verdict   *string `json:"verdict"`
	JobID     string  `json:"jobId"`
}

type liveTaskProgress struct {
	TaskID    string  `json:"taskId"`
	ProjectID string  `json:"projectId"`
	Round     int     `json:"round"`
	State     string  `json:"state"`
	Paused    bool    `json:"paused"`
	Reason    *string `json:"reason"`
	Verdict   *string `json:"verdict"`
	StepID    string  `json:"stepId"`
	UpdatedAt int64   `json:"updatedAt"`
}

type liveDelivery struct {
	ID       string  `json:"id"`
	TaskID   string  `json:"taskId"`
	Round    int     `json:"round"`
	Mode     string  `json:"mode"`
	State    string  `json:"state"`
	Head     *string `json:"head"`
	SourceID *string `json:"sourceId"`
}

type livePendingTaskOp struct {
	Label     string
	Method    string
	ProjectID string
	Params    any
	Key       string
	TaskID    string
	noteKey   string
	noteValue string
}

type liveTaskSnapshot struct {
	Projects         []liveTaskProject
	Tasks            []liveTask
	BoardHasMore     bool
	LoadingMore      bool
	ActiveTask       *liveTask
	ActiveSteps      []liveTaskStep
	ActiveProgress   *liveTaskProgress
	ActiveDeliveries []liveDelivery
	BoardFilter      string
	BoardPage        int
	DetailMode       string // "detail" | "assign"
	AssignProjectID  string
	LoadingBoard     bool
	LoadingDetail    bool
	OpInFlight       bool
	Error            string
	PendingOp        *livePendingTaskOp
}

// liveTaskStore manages real-mode task.*, project.list, and delivery.list state
// for one App window, synchronized across chat PaneBoard, Page 04, and Page 11.
type liveTaskStore struct {
	app *App

	mu               sync.Mutex
	subLC            *liveClient
	unsub            func()
	projects         []liveTaskProject
	tasks            []liveTask
	boardNext        *int64
	loadingMore      bool
	activeTask       *liveTask
	activeSteps      []liveTaskStep
	activeProgress   *liveTaskProgress
	activeDeliveries []liveDelivery
	boardFilter      string
	boardPage        int
	detailMode       string
	assignProjectID  string
	lastSessionScope string
	loadingBoard     bool
	loadingDetail    bool
	opInFlight       bool
	lastError        string
	pendingOp        *livePendingTaskOp
	boardGen         uint64
	detailGen        uint64

	rev *ui.Signal[uint64]
}

func liveTasksFor(a *App) *liveTaskStore {
	if a == nil {
		return nil
	}
	st, ok := a.Local("live.tasks", func() any {
		return &liveTaskStore{
			app:         a,
			boardFilter: FilterAll,
			boardPage:   1,
			detailMode:  "assign",
			rev:         ui.NewSignal(uint64(0)),
		}
	}).(*liveTaskStore)
	if !ok || st == nil {
		return nil
	}
	st.ensureSubscribed()
	return st
}

func (st *liveTaskStore) Watch() uint64 {
	if st == nil || st.rev == nil {
		return 0
	}
	return st.rev.Get()
}

func (st *liveTaskStore) bump() {
	if st == nil || st.rev == nil {
		return
	}
	if lc := liveFor(st.app); lc != nil {
		lc.dispatchUI(func() {
			st.rev.Set(st.rev.Peek() + 1)
		})
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveTaskStore) ensureSubscribed() {
	lc := liveFor(st.app)
	st.mu.Lock()
	if lc == st.subLC {
		st.mu.Unlock()
		return
	}
	if st.unsub != nil {
		st.unsub()
		st.unsub = nil
	}
	st.subLC = lc
	if lc != nil {
		st.unsub = lc.SubscribeEvents(st.onEvent)
	}
	st.mu.Unlock()
	if lc != nil {
		st.RefreshBoard()
	}
}

func (st *liveTaskStore) onEvent(raw json.RawMessage) {
	var env liveEventEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	switch env.Type {
	case "task.created", "task.changed", "step.created", "step.changed",
		"project.created", "project.changed", "delivery.created", "delivery.changed":
		st.RefreshBoard()
		st.mu.Lock()
		active := st.activeTask
		st.mu.Unlock()
		if active != nil {
			var d struct {
				ID     string `json:"id"`
				TaskID string `json:"taskId"`
			}
			_ = json.Unmarshal(env.Data, &d)
			if d.ID == active.ID || d.TaskID == active.ID || strings.HasPrefix(env.Type, "delivery.") ||
				(env.Type == "project.changed" && d.ID == active.ProjectID) {
				st.OpenTask(active.ProjectID, active.ID)
			}
		}
	}
}

func (st *liveTaskStore) Snapshot() liveTaskSnapshot {
	st.mu.Lock()
	defer st.mu.Unlock()
	var activeCopy *liveTask
	if st.activeTask != nil {
		t := *st.activeTask
		activeCopy = &t
	}
	var progCopy *liveTaskProgress
	if st.activeProgress != nil {
		p := *st.activeProgress
		progCopy = &p
	}
	var pendingCopy *livePendingTaskOp
	if st.pendingOp != nil {
		op := *st.pendingOp
		pendingCopy = &op
	}
	return liveTaskSnapshot{
		Projects:         append([]liveTaskProject(nil), st.projects...),
		Tasks:            append([]liveTask(nil), st.tasks...),
		BoardHasMore:     st.boardNext != nil,
		LoadingMore:      st.loadingMore,
		ActiveTask:       activeCopy,
		ActiveSteps:      append([]liveTaskStep(nil), st.activeSteps...),
		ActiveProgress:   progCopy,
		ActiveDeliveries: append([]liveDelivery(nil), st.activeDeliveries...),
		BoardFilter:      st.boardFilter,
		BoardPage:        st.boardPage,
		DetailMode:       st.detailMode,
		AssignProjectID:  st.assignProjectID,
		LoadingBoard:     st.loadingBoard,
		LoadingDetail:    st.loadingDetail,
		OpInFlight:       st.opInFlight,
		Error:            st.lastError,
		PendingOp:        pendingCopy,
	}
}

func (st *liveTaskStore) SetBoardFilter(filter string) {
	st.mu.Lock()
	st.boardFilter = filter
	st.boardPage = 1
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) SetBoardPage(page int) {
	if page < 1 {
		page = 1
	}
	st.mu.Lock()
	st.boardPage = page
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) syncSessionScopeLocked(lc *liveClient) {
	if lc == nil {
		return
	}
	scope := liveScopeKey(lc.ProjectID(), lc.SessionID())
	if scope != st.lastSessionScope {
		st.lastSessionScope = scope
		st.assignProjectID = lc.ProjectID()
	}
}

func (st *liveTaskStore) SetDetailMode(mode string) {
	if mode != "assign" && mode != "detail" {
		return
	}
	lc := liveFor(st.app)
	st.mu.Lock()
	st.syncSessionScopeLocked(lc)
	st.detailMode = mode
	st.lastError = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) SetAssignProjectID(projectID string) {
	nextProj := strings.TrimSpace(projectID)
	st.mu.Lock()
	prevProj := st.assignProjectID
	st.assignProjectID = nextProj
	st.mu.Unlock()
	if prevProj == "" && nextProj != "" {
		if lc := liveFor(st.app); lc != nil {
			lc.dispatchUI(func() {
				liveTaskPromoteUnselectedAssignForm(st.app, nextProj)
			})
		} else {
			liveTaskPromoteUnselectedAssignForm(st.app, nextProj)
		}
	}
	st.bump()
}

func (st *liveTaskStore) RefreshBoard() {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.mu.Lock()
	st.syncSessionScopeLocked(lc)
	st.boardGen++
	gen := st.boardGen
	st.loadingBoard = true
	st.mu.Unlock()
	st.bump()

	lc.Call("project.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.boardGen {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.lastError = formatLiveError(err)
		} else {
			var res struct {
				Items []liveTaskProject `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				st.projects = res.Items
				if st.assignProjectID == "" {
					if curProj := lc.ProjectID(); curProj != "" {
						st.assignProjectID = curProj
					}
				}
			}
		}
		st.mu.Unlock()
		st.bump()
	})

	lc.Call("task.board", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.boardGen {
			st.mu.Unlock()
			return
		}
		st.loadingBoard = false
		st.loadingMore = false
		if err != nil {
			st.lastError = formatLiveError(err)
		} else {
			var res struct {
				Items []liveTask `json:"items"`
				Next  *int64     `json:"next"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				st.tasks = mergeDedupTasks(nil, res.Items)
				st.boardNext = res.Next
			}
		}
		st.mu.Unlock()
		st.bump()
	})
}

func mergeDedupTasks(existing, incoming []liveTask) []liveTask {
	out := make([]liveTask, 0, len(existing)+len(incoming))
	idxByID := make(map[string]int, len(existing)+len(incoming))
	for _, t := range existing {
		if t.ID == "" {
			continue
		}
		if idx, ok := idxByID[t.ID]; ok {
			out[idx] = t
			continue
		}
		idxByID[t.ID] = len(out)
		out = append(out, t)
	}
	for _, t := range incoming {
		if t.ID == "" {
			continue
		}
		if idx, ok := idxByID[t.ID]; ok {
			out[idx] = t
			continue
		}
		idxByID[t.ID] = len(out)
		out = append(out, t)
	}
	return out
}

func (st *liveTaskStore) LoadMoreBoard() {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.mu.Lock()
	if st.boardNext == nil || st.loadingMore || st.loadingBoard {
		st.mu.Unlock()
		return
	}
	gen := st.boardGen
	after := *st.boardNext
	st.loadingMore = true
	st.mu.Unlock()
	st.bump()

	lc.Call("task.board", "", map[string]any{"limit": 100, "after": after}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.boardGen {
			st.mu.Unlock()
			return
		}
		st.loadingMore = false
		if err != nil {
			st.lastError = formatLiveError(err)
		} else {
			var res struct {
				Items []liveTask `json:"items"`
				Next  *int64     `json:"next"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				st.tasks = mergeDedupTasks(st.tasks, res.Items)
				st.boardNext = res.Next
			}
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveTaskStore) OpenTask(projectID, taskID string) {
	st.openTask(projectID, taskID, true)
}

func (st *liveTaskStore) openTask(projectID, taskID string, clearError bool) {
	lc := liveFor(st.app)
	if lc == nil || strings.TrimSpace(taskID) == "" || strings.TrimSpace(projectID) == "" {
		return
	}
	st.mu.Lock()
	st.detailGen++
	gen := st.detailGen
	st.loadingDetail = true
	st.detailMode = "detail"
	if clearError {
		st.lastError = ""
	}
	if st.activeTask == nil || st.activeTask.ID != taskID || st.activeTask.ProjectID != projectID {
		st.activeTask = nil
		st.activeSteps = nil
		st.activeProgress = nil
		st.activeDeliveries = nil
	}
	st.mu.Unlock()
	st.bump()

	lc.Call("task.get", projectID, map[string]any{"id": taskID}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.detailGen {
			st.mu.Unlock()
			return
		}
		st.loadingDetail = false
		var task liveTask
		if err == nil {
			err = json.Unmarshal(raw, &task)
			if err == nil && (task.ID != taskID || task.ProjectID != projectID) {
				err = errors.New("服务返回的任务与请求不匹配")
			}
		}
		if err != nil {
			st.activeTask = nil
			st.lastError = formatLiveError(err)
		} else {
			st.activeTask = &task
		}
		st.mu.Unlock()
		st.bump()
	})

	lc.Call("task.steps", projectID, map[string]any{"id": taskID, "limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.detailGen {
			st.mu.Unlock()
			return
		}
		if err == nil {
			var res struct {
				Items []liveTaskStep `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				st.activeSteps = res.Items
			}
		}
		st.mu.Unlock()
		st.bump()
	})

	sessID := lc.SessionID()
	if sessID != "" {
		lc.Call("task.progress", "", map[string]any{"sessionId": sessID, "taskId": taskID}, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			if gen != st.detailGen {
				st.mu.Unlock()
				return
			}
			if err == nil {
				var p liveTaskProgress
				if uErr := json.Unmarshal(raw, &p); uErr == nil {
					st.activeProgress = &p
				}
			}
			st.mu.Unlock()
			st.bump()
		})
	}

	lc.Call("delivery.list", projectID, map[string]any{"limit": 50}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.detailGen {
			st.mu.Unlock()
			return
		}
		if err == nil {
			var res struct {
				Items []liveDelivery `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				var filtered []liveDelivery
				for _, d := range res.Items {
					if d.TaskID == taskID {
						filtered = append(filtered, d)
					}
				}
				st.activeDeliveries = filtered
			}
		}
		st.mu.Unlock()
		st.bump()
	})
}

func isRetryableTaskRPCError(err error) bool {
	if err == nil {
		return false
	}
	code := miosvc.Code(err)
	// Explicit server rejections must NOT be retried with stale revision;
	// transport/timeout/5xx/503 errors have unknown outcome and keep Idempotency-Key.
	return code == "" || code == "UNAVAILABLE" || code == "INTERNAL"
}

func (st *liveTaskStore) runTaskMutation(op livePendingTaskOp) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	if op.Key == "" {
		op.Key = lc.NewKey()
	}
	st.mu.Lock()
	if st.opInFlight {
		st.mu.Unlock()
		return
	}
	st.opInFlight = true
	st.lastError = ""
	st.pendingOp = &op
	st.mu.Unlock()
	st.bump()

	lc.Call(op.Method, op.ProjectID, op.Params, op.Key, func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.opInFlight = false
		if err != nil {
			st.lastError = formatLiveError(err)
			if !isRetryableTaskRPCError(err) {
				st.pendingOp = nil
			}
			st.mu.Unlock()
			st.bump()
			if !isRetryableTaskRPCError(err) && op.TaskID != "" {
				st.openTask(op.ProjectID, op.TaskID, false)
			}
			return
		}
		st.pendingOp = nil
		var t liveTask
		if uErr := json.Unmarshal(raw, &t); uErr == nil && t.ID != "" {
			st.activeTask = &t
			st.detailMode = "detail"
		}
		if op.Method == "task.assign" {
			st.assignProjectID = lc.ProjectID()
		}
		st.mu.Unlock()
		if op.Method == "task.assign" {
			liveTaskResetAssignForm(st.app, op.ProjectID)
		}
		clearConfirmedTaskNote(st.app, op)
		st.bump()
		st.RefreshBoard()
		if t.ID != "" {
			st.OpenTask(t.ProjectID, t.ID)
		} else if op.TaskID != "" {
			st.OpenTask(op.ProjectID, op.TaskID)
		}
	})
}

func (st *liveTaskStore) RetryPendingOp() {
	st.mu.Lock()
	if st.pendingOp == nil || st.opInFlight {
		st.mu.Unlock()
		return
	}
	op := *st.pendingOp
	st.mu.Unlock()
	st.runTaskMutation(op)
}

func (st *liveTaskStore) ClearPendingOp() {
	st.mu.Lock()
	st.pendingOp = nil
	st.lastError = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) AssignTask(projectID, title, text, criteria string, write bool) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	projectID = strings.TrimSpace(projectID)
	title = strings.TrimSpace(title)
	text = strings.TrimSpace(text)
	criteria = strings.TrimSpace(criteria)
	if projectID == "" {
		st.mu.Lock()
		st.lastError = "请明确选择目标项目"
		st.mu.Unlock()
		st.bump()
		return
	}
	if title == "" || text == "" || criteria == "" {
		st.mu.Lock()
		st.lastError = "请填写任务标题、委托内容和验收条件"
		st.mu.Unlock()
		st.bump()
		return
	}
	originID := lc.SessionID()
	if originID == "" {
		originID = liveDefaultSession
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "新建交办",
		Method:    "task.assign",
		ProjectID: projectID,
		Params: map[string]any{
			"title":    title,
			"text":     text,
			"criteria": criteria,
			"write":    write,
			"originId": originID,
		},
		Key: lc.NewKey(),
	})
}

func (st *liveTaskStore) EditTask(t liveTask, title, text, criteria string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "编辑委托",
		Method:    "task.edit",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params: map[string]any{
			"id":       t.ID,
			"revision": t.Revision,
			"title":    strings.TrimSpace(title),
			"text":     strings.TrimSpace(text),
			"criteria": strings.TrimSpace(criteria),
		},
		Key: lc.NewKey(),
	})
}

func (st *liveTaskStore) PauseTask(t liveTask) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "暂停任务",
		Method:    "task.pause",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision},
		Key:       lc.NewKey(),
	})
}

func (st *liveTaskStore) ResumeTask(t liveTask) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "核实并恢复",
		Method:    "task.resume",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision},
		Key:       lc.NewKey(),
	})
}

func (st *liveTaskStore) SubmitReview(t liveTask) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "提交独立审查",
		Method:    "task.review",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision},
		Key:       lc.NewKey(),
	})
}

func (st *liveTaskStore) ReworkTask(t liveTask, text string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		st.mu.Lock()
		st.lastError = "请填写退回原会话返工的理由"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "退回原会话返工",
		Method:    "task.rework",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "text": text},
		Key:       lc.NewKey(),
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: text,
	})
}

func (st *liveTaskStore) AcceptTask(t liveTask, evidence string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	evidence = strings.TrimSpace(evidence)
	if evidence == "" {
		st.mu.Lock()
		st.lastError = "请填写验收依据"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "验收结案",
		Method:    "task.accept",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "evidence": evidence},
		Key:       lc.NewKey(),
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: evidence,
	})
}

func (st *liveTaskStore) ReopenTask(t liveTask, text string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		st.mu.Lock()
		st.lastError = "请填写重开理由"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "重开任务",
		Method:    "task.reopen",
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "text": text},
		Key:       lc.NewKey(),
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: text,
	})
}

func liveTaskStateLabel(state string, paused bool) string {
	if paused && state != "uncertain" {
		return "已暂停"
	}
	switch state {
	case "queued":
		return "排队"
	case "running":
		return "执行中"
	case "reviewReady":
		return "已回报，待审查"
	case "reviewQueued":
		return "待独立审查"
	case "reviewing":
		return "独立审查中"
	case "rework":
		return "审查退回"
	case "hold":
		return "审查暂缓"
	case "acceptance":
		return "待站长验收"
	case "closed":
		return "已验收"
	case "uncertain":
		return "待核实"
	default:
		return state
	}
}

func liveTaskStateTone(state string, paused bool) kitTone {
	if paused {
		return kitToneWarn
	}
	switch state {
	case "closed":
		return kitToneOK
	case "uncertain", "rework", "hold":
		return kitToneWarn
	case "running", "reviewing", "reviewReady", "reviewQueued", "acceptance":
		return kitToneLive
	default:
		return kitToneNeutral
	}
}

func liveTaskMatchesFilter(t liveTask, filter string) bool {
	switch filter {
	case "", FilterAll:
		return true
	case FilterQueued:
		return t.State == "queued" && !t.Paused
	case FilterDoing:
		return t.State == "running" && !t.Paused
	case FilterPaused:
		return t.Paused || t.State == "uncertain"
	case FilterReviewing:
		return t.State == "reviewReady" || t.State == "reviewQueued" || t.State == "reviewing" || t.State == "rework" || t.State == "hold"
	case FilterAwaitingAcceptance:
		return t.State == "acceptance"
	case FilterDone:
		return t.State == "closed"
	default:
		return true
	}
}

func liveTaskProjectName(projects []liveTaskProject, projectID string) string {
	for _, p := range projects {
		if p.ID == projectID {
			if p.Name != "" {
				return p.Name
			}
			return p.BotName
		}
	}
	if projectID == "" {
		return "未指定项目"
	}
	return projectID
}

func liveTaskBadge(light bool, label string, tone kitTone) {
	fg := kitToneText(light, tone)
	bg := fg.Alpha(0.14)
	ui.Row().Style(s.Of(
		s.Padding(2, 8), s.Radius(kitRadiusPill),
		s.Background(bg), s.NoShrink(true),
	)).Children(func() {
		ui.Text(label).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(fg), s.NoWrap(true),
		)
	})
}

func liveBoardPanelDraw(a *App) {
	lc := liveFor(a)
	st := liveTasksFor(a)
	if lc == nil || st == nil {
		return
	}
	light := a.Page() == 1
	p := palette(light)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Padding(14), s.Gap(10), s.Background(p.Card),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
		)).Children(func() {
			ui.Text("任务看板").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
			)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				ui.Button("新建交办").Style(s.Of(
					s.Padding(4, 8), s.Radius(kitRadiusInner),
					s.Background(p.Ink), s.TextColor(p.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() {
					st.SetDetailMode("assign")
					a.GoTo(11)
				})
				ui.Button("刷新").Style(s.Of(
					s.Padding(4, 8), s.Radius(kitRadiusInner),
					s.Background(p.Elevated), s.TextColor(p.Ink),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(st.RefreshBoard)
			})
		})

		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = st.Watch()
				snap := st.Snapshot()
				if len(snap.Tasks) == 0 {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(20, 8), s.Gap(6),
					)).Children(func() {
						msg := "暂无任务，点击「新建交办」明确派发到项目。"
						if snap.LoadingBoard {
							msg = "正在同步服务端任务..."
						}
						ui.Text(msg).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
						)
					})
					return
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8),
				)).Children(func() {
					for _, t := range snap.Tasks {
						t := t
						projName := liveTaskProjectName(snap.Projects, t.ProjectID)
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
							s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line),
							s.Gap(6), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(p.Hover())),
						)).OnClick(func() {
							st.OpenTask(t.ProjectID, t.ID)
							a.GoTo(11)
						}).Children(func() {
							ui.Row().Style(s.Of(
								s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
							)).Children(func() {
								liveTaskBadge(light, liveTaskStateLabel(t.State, t.Paused), liveTaskStateTone(t.State, t.Paused))
								ui.Text(fmt.Sprintf("第 %d 轮", t.Round)).Style(
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
								)
							})
							ui.Text(t.Title).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
								s.TextColor(p.Ink), s.SingleLine(true),
							)
							ui.Row().Style(s.Of(
								s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
							)).Children(func() {
								ui.Text(projName).Style(
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted), s.SingleLine(true),
								)
								ui.Button("原会话").Style(s.Of(
									s.Padding(2, 6), s.Radius(kitRadiusInner),
									s.Background(p.Card), s.TextColor(p.Ink),
									s.BorderWidth(1), s.BorderColor(p.Line),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
									s.Cursor(s.CursorPointer),
								)).OnClick(func() {
									lc.OpenSession(t.ProjectID, t.SessionID)
									a.GoTo(1)
								})
							})
						})
					}
					if snap.BoardHasMore {
						ui.Button("加载更多").Disabled(snap.LoadingMore).Style(s.Of(
							s.Width(s.Fill), s.Padding(8, 12), s.Radius(kitRadiusInner),
							s.Background(p.Elevated), s.TextColor(p.Ink),
							s.BorderWidth(1), s.BorderColor(p.Line),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(st.LoadMoreBoard)
					}
				})
			})
		})
	})
}

func liveBoardPageDraw(a *App) {
	lc := liveFor(a)
	st := liveTasksFor(a)
	if lc == nil || st == nil {
		return
	}
	c := palette(false)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
	)).Children(func() {
		// Header
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(p04WrapWidth), s.AlignSelf(s.Center),
			s.Padding(20, p04SidePadding, 12), s.Gap(12),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
			)).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
					ui.Text("全局看板").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(18)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
					)
					ui.Dynamic(func() {
						_ = st.Watch()
						snap := st.Snapshot()
						ui.Text(fmt.Sprintf("%d 项", len(snap.Tasks))).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
						)
					})
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Button("刷新").Style(s.Of(
						s.Padding(6, 12), s.Radius(kitRadiusInner),
						s.Background(c.Elevated), s.TextColor(c.Ink),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(st.RefreshBoard)
					ui.Button("新建交办").Style(s.Of(
						s.Padding(6, 14), s.Radius(kitRadiusInner),
						s.Background(c.Ink), s.TextColor(c.OnAccent()),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
						s.Cursor(s.CursorPointer),
					)).OnClick(func() {
						st.SetDetailMode("assign")
						a.GoTo(11)
					})
				})
			})

			// Filter chips
			ui.Dynamic(func() {
				_ = st.Watch()
				cur := st.Snapshot().BoardFilter
				filters := []struct {
					key   string
					label string
				}{
					{FilterAll, "全部"},
					{FilterQueued, "排队"},
					{FilterDoing, "执行中"},
					{FilterPaused, "暂停/待核实"},
					{FilterReviewing, "审查/返工"},
					{FilterAwaitingAcceptance, "待验收"},
					{FilterDone, "已验收"},
				}
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6),
				)).Children(func() {
					for _, f := range filters {
						f := f
						active := cur == f.key
						bg := c.Elevated
						fg := c.Muted
						if active {
							bg = c.Ink
							fg = c.OnAccent()
						}
						ui.Button(f.label).Style(s.Of(
							s.Padding(4, 10), s.Radius(kitRadiusPill),
							s.Background(bg), s.TextColor(fg),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(func() { st.SetBoardFilter(f.key) })
					}
				})
			})
		})

		// Task list
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, p04SidePadding, 20),
		)).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(p04WrapWidth), s.AlignSelf(s.Center), s.Gap(6),
			)).Children(func() {
				ui.Dynamic(func() {
					_ = st.Watch()
					snap := st.Snapshot()
					if snap.Error != "" {
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
							s.Background(kitToneText(false, kitToneErr).Alpha(0.12)),
						)).Children(func() {
							ui.Text(snap.Error).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneErr)),
							)
						})
					}
					var filtered []liveTask
					for _, t := range snap.Tasks {
						if liveTaskMatchesFilter(t, snap.BoardFilter) {
							filtered = append(filtered, t)
						}
					}
					if len(filtered) == 0 {
						msg := "当前筛选下暂无任务。"
						if snap.LoadingBoard {
							msg = "正在加载看板任务..."
						}
						ui.Text(msg).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(c.Muted),
							s.Padding(24, 0),
						)
						return
					}
					start := (snap.BoardPage - 1) * liveTaskPageSize
					if start >= len(filtered) {
						start = 0
					}
					end := start + liveTaskPageSize
					if end > len(filtered) {
						end = len(filtered)
					}
					for _, t := range filtered[start:end] {
						t := t
						projName := liveTaskProjectName(snap.Projects, t.ProjectID)
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(12, 14), s.Radius(kitRadiusInner),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
							s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Line),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(c.Hover())),
						)).OnClick(func() {
							st.OpenTask(t.ProjectID, t.ID)
							a.GoTo(11)
						}).Children(func() {
							ui.Row().Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
							)).Children(func() {
								liveTaskBadge(false, liveTaskStateLabel(t.State, t.Paused), liveTaskStateTone(t.State, t.Paused))
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									ui.Text(t.Title).Style(
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
										s.TextColor(c.Ink), s.SingleLine(true),
									)
									sub := fmt.Sprintf("%s · 第 %d 轮", projName, t.Round)
									if t.Reason != nil && *t.Reason != "" {
										sub += " · " + *t.Reason
									}
									ui.Text(sub).Style(
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
										s.TextColor(c.Muted), s.SingleLine(true),
									)
								})
							})
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
								ui.Button("原会话").Style(s.Of(
									s.Padding(4, 10), s.Radius(kitRadiusInner),
									s.Background(c.Card), s.TextColor(c.Ink),
									s.BorderWidth(1), s.BorderColor(c.Line),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
									s.Cursor(s.CursorPointer),
								)).OnClick(func() {
									lc.OpenSession(t.ProjectID, t.SessionID)
									a.GoTo(1)
								})
							})
						})
					}
				})
			})
		})

		// Pager
		ui.Dynamic(func() {
			_ = st.Watch()
			snap := st.Snapshot()
			total := 0
			for _, t := range snap.Tasks {
				if liveTaskMatchesFilter(t, snap.BoardFilter) {
					total++
				}
			}
			pages := (total + liveTaskPageSize - 1) / liveTaskPageSize
			if pages < 1 {
				pages = 1
			}
			cur := snap.BoardPage
			if cur > pages {
				cur = pages
			}
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(p04PagerHeight), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
			)).Children(func() {
				ui.Button("上一页").Disabled(cur <= 1).Style(s.Of(
					s.Padding(4, 10), s.Radius(kitRadiusInner),
					s.Background(c.Elevated), s.TextColor(c.Ink),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				)).OnClick(func() { st.SetBoardPage(cur - 1) })
				ui.Text(fmt.Sprintf("%d / %d", cur, pages)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
				)
				ui.Button("下一页").Disabled(cur >= pages).Style(s.Of(
					s.Padding(4, 10), s.Radius(kitRadiusInner),
					s.Background(c.Elevated), s.TextColor(c.Ink),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				)).OnClick(func() { st.SetBoardPage(cur + 1) })
				if snap.BoardHasMore {
					ui.Button("加载更多").Disabled(snap.LoadingMore).Style(s.Of(
						s.Padding(4, 10), s.Radius(kitRadiusInner),
						s.Background(c.Elevated), s.TextColor(c.Ink),
						s.BorderWidth(1), s.BorderColor(c.Line),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(st.LoadMoreBoard)
				}
			})
		})
	})
}

type liveTaskFormSignals struct {
	title    *ui.Signal[string]
	text     *ui.Signal[string]
	criteria *ui.Signal[string]
	write    *ui.Signal[bool]
	open     *ui.Signal[bool]
}

func liveTaskAssignFormsMap(a *App) map[string]*liveTaskFormSignals {
	if a == nil {
		return nil
	}
	return a.Local("live.task.assignForms", func() any {
		return map[string]*liveTaskFormSignals{}
	}).(map[string]*liveTaskFormSignals)
}

func liveTaskAssignFormFor(a *App, projectID string) *liveTaskFormSignals {
	forms := liveTaskAssignFormsMap(a)
	key := strings.TrimSpace(projectID)
	f, ok := forms[key]
	if !ok || f == nil {
		f = &liveTaskFormSignals{
			title:    ui.NewSignal(""),
			text:     ui.NewSignal(""),
			criteria: ui.NewSignal(""),
			write:    ui.NewSignal(false),
			open:     ui.NewSignal(false),
		}
		if forms != nil {
			forms[key] = f
		}
	}
	return f
}

func liveTaskPromoteUnselectedAssignForm(a *App, projectID string) {
	forms := liveTaskAssignFormsMap(a)
	if forms == nil {
		return
	}
	unselected, ok := forms[""]
	if !ok || unselected == nil {
		return
	}
	hasInput := strings.TrimSpace(unselected.title.Peek()) != "" ||
		strings.TrimSpace(unselected.text.Peek()) != "" ||
		strings.TrimSpace(unselected.criteria.Peek()) != "" ||
		unselected.write.Peek()
	if !hasInput {
		return
	}
	target := liveTaskAssignFormFor(a, projectID)
	targetEmpty := strings.TrimSpace(target.title.Peek()) == "" &&
		strings.TrimSpace(target.text.Peek()) == "" &&
		strings.TrimSpace(target.criteria.Peek()) == "" &&
		!target.write.Peek()
	if targetEmpty {
		target.title.Set(unselected.title.Peek())
		target.text.Set(unselected.text.Peek())
		target.criteria.Set(unselected.criteria.Peek())
		target.write.Set(unselected.write.Peek())
	}
	unselected.title.Set("")
	unselected.text.Set("")
	unselected.criteria.Set("")
	unselected.write.Set(false)
}

func liveTaskResetAssignForm(a *App, projectID string) {
	forms := liveTaskAssignFormsMap(a)
	if forms == nil {
		return
	}
	for _, key := range []string{strings.TrimSpace(projectID), ""} {
		if f, ok := forms[key]; ok && f != nil {
			f.title.Set("")
			f.text.Set("")
			f.criteria.Set("")
			f.write.Set(false)
		}
	}
}

func liveTaskActionNoteKey(t liveTask) string {
	return fmt.Sprintf("%s|%s|%d", t.ID, t.State, t.Round)
}

// Do not leave already accepted notes blocking a subsequent restart. A note
// edited again while the service was saving remains an unsaved draft.
func clearConfirmedTaskNote(a *App, op livePendingTaskOp) {
	if op.noteKey == "" {
		return
	}
	notes, _ := a.locals["live.task.notes"].(map[string]*ui.Signal[string])
	if note := notes[op.noteKey]; note != nil && strings.TrimSpace(note.Peek()) == op.noteValue {
		note.Set("")
	}
}

func liveTaskActionNoteSig(a *App, t liveTask) *ui.Signal[string] {
	notes := a.Local("live.task.notes", func() any {
		return map[string]*ui.Signal[string]{}
	}).(map[string]*ui.Signal[string])
	key := liveTaskActionNoteKey(t)
	sig, ok := notes[key]
	if !ok || sig == nil {
		sig = ui.NewSignal("")
		notes[key] = sig
	}
	return sig
}

func liveTaskEditFormFor(a *App, t liveTask) *liveTaskFormSignals {
	edits := a.Local("live.task.editForms", func() any {
		return map[string]*liveTaskFormSignals{}
	}).(map[string]*liveTaskFormSignals)
	key := fmt.Sprintf("%s|%d", t.ID, t.Revision)
	f, ok := edits[key]
	if !ok || f == nil {
		f = &liveTaskFormSignals{
			title:    ui.NewSignal(t.Title),
			text:     ui.NewSignal(t.Text),
			criteria: ui.NewSignal(t.Criteria),
			write:    ui.NewSignal(t.Write),
			open:     ui.NewSignal(false),
		}
		edits[key] = f
	}
	return f
}

func liveTaskPageDraw(a *App) {
	lc := liveFor(a)
	st := liveTasksFor(a)
	if lc == nil || st == nil {
		return
	}
	c := palette(false)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
	)).Children(func() {
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(24, 32, 32),
		)).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(16),
			)).Children(func() {
				// Top bar
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				)).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
						ui.Button("返回看板").Style(s.Of(
							s.Padding(6, 12), s.Radius(kitRadiusInner),
							s.Background(c.Elevated), s.TextColor(c.Ink),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(func() { a.GoTo(4) })
						ui.Button("返回主聊").Style(s.Of(
							s.Padding(6, 12), s.Radius(kitRadiusInner),
							s.Background(c.Elevated), s.TextColor(c.Ink),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(func() { a.GoTo(1) })
					})
					ui.Dynamic(func() {
						_ = st.Watch()
						snap := st.Snapshot()
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
							if snap.ActiveTask != nil && snap.DetailMode == "assign" {
								ui.Button("查看当前任务").Style(s.Of(
									s.Padding(6, 12), s.Radius(kitRadiusInner),
									s.Background(c.Elevated), s.TextColor(c.Ink),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
									s.Cursor(s.CursorPointer),
								)).OnClick(func() { st.SetDetailMode("detail") })
							}
							if snap.DetailMode != "assign" {
								ui.Button("新建交办").Style(s.Of(
									s.Padding(6, 12), s.Radius(kitRadiusInner),
									s.Background(c.Ink), s.TextColor(c.OnAccent()),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
									s.Cursor(s.CursorPointer),
								)).OnClick(func() { st.SetDetailMode("assign") })
							}
						})
					})
				})

				ui.Dynamic(func() {
					_ = st.Watch()
					snap := st.Snapshot()

					if snap.Error != "" {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
							s.Background(kitToneText(false, kitToneErr).Alpha(0.12)), s.Gap(8),
						)).Children(func() {
							ui.Text(snap.Error).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneErr)),
							)
							if snap.PendingOp != nil {
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
									ui.Text("上次操作结果未知，可按原幂等键重试：").Style(
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
									)
									ui.Button("重试原操作").Disabled(snap.OpInFlight).Style(s.Of(
										s.Padding(4, 10), s.Radius(kitRadiusInner),
										s.Background(c.Ink), s.TextColor(c.OnAccent()),
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
										s.Cursor(s.CursorPointer),
									)).OnClick(st.RetryPendingOp)
									ui.Button("放弃").Style(s.Of(
										s.Padding(4, 10), s.Radius(kitRadiusInner),
										s.Background(c.Elevated), s.TextColor(c.Ink),
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
										s.Cursor(s.CursorPointer),
									)).OnClick(st.ClearPendingOp)
								})
							}
						})
					}

					if snap.DetailMode == "assign" {
						form := liveTaskAssignFormFor(a, snap.AssignProjectID)
						liveTaskAssignView(a, lc, st, c, snap, form.title, form.text, form.criteria, form.write)
						return
					}
					if snap.LoadingDetail {
						ui.Text("正在读取任务详情…").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
						return
					}
					if snap.ActiveTask == nil {
						return
					}
					t := *snap.ActiveTask
					actionNoteSig := liveTaskActionNoteSig(a, t)
					editForm := liveTaskEditFormFor(a, t)
					liveTaskDetailView(a, lc, st, c, snap, t, actionNoteSig, editForm.open, editForm.title, editForm.text, editForm.criteria)
				})
			})
		})
	})
}

func liveTaskAssignView(
	a *App,
	lc *liveClient,
	st *liveTaskStore,
	c Colors,
	snap liveTaskSnapshot,
	titleSig, textSig, criteriaSig *ui.Signal[string],
	writeSig *ui.Signal[bool],
) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18), s.Radius(kitRadiusInner),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(12),
	)).Children(func() {
		ui.Text("明确交办到项目").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(16)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)
		ui.Text("必须明确选择目标项目并填写验收条件；不会自动从普通聊天静默建单。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
		)

		ui.Text("目标项目").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
		)
		if curProj := lc.ProjectID(); curProj != "" {
			ui.Text("当前来自项目会话：默认指向「"+liveTaskProjectName(snap.Projects, curProj)+"」").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneLive)),
			)
		} else if snap.AssignProjectID == "" {
			ui.Text("请先明确选择目标项目（私人主聊不会自动代选）。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneWarn)),
			)
		}
		if len(snap.Projects) == 0 {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Text("暂无可用项目，请先在项目页创建或刷新。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
				)
				ui.Button("前往项目").Style(s.Of(
					s.Padding(4, 10), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { a.GoTo(12) })
			})
		} else {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
				for _, proj := range snap.Projects {
					proj := proj
					selected := snap.AssignProjectID == proj.ID
					bg := c.Card
					fg := c.Ink
					if selected {
						bg = c.Ink
						fg = c.OnAccent()
					}
					label := proj.Name
					if label == "" {
						label = proj.BotName
					}
					if proj.State != "active" {
						label += "（" + proj.State + "）"
					}
					ui.Button(label).Style(s.Of(
						s.Padding(6, 10), s.Radius(kitRadiusInner),
						s.Background(bg), s.TextColor(fg),
						s.BorderWidth(1), s.BorderColor(c.Line),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(func() { st.SetAssignProjectID(proj.ID) })
				}
			})
		}

		ui.Text("任务标题").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
		)
		ui.TextInput(titleSig).Placeholder("例如：修复看板状态筛选").Style(s.Of(
			s.Width(s.Fill), s.Padding(8, 10), s.Radius(kitRadiusInner),
			s.Background(c.Card), s.TextColor(c.Ink),
			s.BorderWidth(1), s.BorderColor(c.Line),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		))

		ui.Text("委托内容").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
		)
		ui.TextArea(textSig).Placeholder("描述具体目标、范围与约束...").Style(s.Of(
			s.Width(s.Fill), s.Height(84), s.Padding(8, 10), s.Radius(kitRadiusInner),
			s.Background(c.Card), s.TextColor(c.Ink),
			s.BorderWidth(1), s.BorderColor(c.Line),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		))

		ui.Text("验收条件").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
		)
		ui.TextArea(criteriaSig).Placeholder("明确如何判定完成（单测、截图或证据要求）...").Style(s.Of(
			s.Width(s.Fill), s.Height(68), s.Padding(8, 10), s.Radius(kitRadiusInner),
			s.Background(c.Card), s.TextColor(c.Ink),
			s.BorderWidth(1), s.BorderColor(c.Line),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		))

		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		)).Children(func() {
			write := writeSig.Get()
			wLabel := "只读调研（write=false）"
			if write {
				wLabel = "允许修改工作树（write=true）"
			}
			ui.Button(wLabel).Style(s.Of(
				s.Padding(6, 10), s.Radius(kitRadiusInner),
				s.Background(c.Card), s.TextColor(c.Ink),
				s.BorderWidth(1), s.BorderColor(c.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() { writeSig.Set(!write) })

			canSubmit := !snap.OpInFlight &&
				snap.AssignProjectID != "" &&
				strings.TrimSpace(titleSig.Get()) != "" &&
				strings.TrimSpace(textSig.Get()) != "" &&
				strings.TrimSpace(criteriaSig.Get()) != ""
			ui.Button("确认交办").Disabled(!canSubmit).Style(s.Of(
				s.Padding(8, 16), s.Radius(kitRadiusInner),
				s.Background(c.Ink), s.TextColor(c.OnAccent()),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() {
				st.AssignTask(
					snap.AssignProjectID,
					titleSig.Peek(),
					textSig.Peek(),
					criteriaSig.Peek(),
					writeSig.Peek(),
				)
			})
		})
	})
}

func liveTaskDetailView(
	a *App,
	lc *liveClient,
	st *liveTaskStore,
	c Colors,
	snap liveTaskSnapshot,
	t liveTask,
	actionNoteSig *ui.Signal[string],
	editOpenSig *ui.Signal[bool],
	titleSig, textSig, criteriaSig *ui.Signal[string],
) {
	projName := liveTaskProjectName(snap.Projects, t.ProjectID)

	// Summary card
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18), s.Radius(kitRadiusInner),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(10),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				liveTaskBadge(false, liveTaskStateLabel(t.State, t.Paused), liveTaskStateTone(t.State, t.Paused))
				ui.Text(fmt.Sprintf("第 %d 轮 · %s", t.Round, projName)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
				)
			})
			kitButton(false, kitBtnGhost, "审批队列", func() { openLiveApprovalQueue(a, t.ProjectID, "") })
			ui.Button("刷新").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(c.Card), s.TextColor(c.Ink),
				s.BorderWidth(1), s.BorderColor(c.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() { st.OpenTask(t.ProjectID, t.ID) })
		})

		ui.Text(t.Title).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(17)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)

		if t.State == "uncertain" {
			ui.Text("状态：待核实（服务端正在或曾经执行/停止该请求，请先核实或恢复，勿盲目重发新任务）。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneWarn)),
			)
		}
		if t.Reason != nil && *t.Reason != "" {
			ui.Text("说明："+*t.Reason).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
		}

		// Session & worktree links
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
			ui.Button("打开执行会话").Style(s.Of(
				s.Padding(5, 10), s.Radius(kitRadiusInner),
				s.Background(c.Card), s.TextColor(c.Ink),
				s.BorderWidth(1), s.BorderColor(c.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() {
				lc.OpenSession(t.ProjectID, t.SessionID)
				a.GoTo(1)
			})
			if t.ReviewSessionID != nil && *t.ReviewSessionID != "" {
				revSess := *t.ReviewSessionID
				ui.Button("打开审查会话").Style(s.Of(
					s.Padding(5, 10), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() {
					lc.OpenSession(t.ProjectID, revSess)
					a.GoTo(1)
				})
			}
			if t.Branch != nil && *t.Branch != "" {
				ui.Text("分支："+*t.Branch).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				)
			}
			if t.Head != nil && *t.Head != "" {
				h := *t.Head
				if len(h) > 10 {
					h = h[:10]
				}
				ui.Text("提交："+h).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				)
			}
		})

		ui.Text("委托说明").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)
		ui.Text(t.Text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(c.Ink),
		)

		ui.Text("验收条件").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)
		ui.Text(t.Criteria).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(c.Muted),
		)

		if t.Report != nil && *t.Report != "" {
			ui.Text("执行回报").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
			)
			ui.Text(*t.Report).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
			)
		}
		if t.Evidence != nil && *t.Evidence != "" {
			ui.Text("执行证据").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
			)
			ui.Text(*t.Evidence).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
		}
		if t.Review != nil && *t.Review != "" {
			vText := "审查意见"
			if t.Verdict != nil && *t.Verdict != "" {
				vText += "（结论：" + *t.Verdict + "）"
			}
			ui.Text(vText).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
			)
			ui.Text(*t.Review).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
			)
		}
		if t.Acceptance != nil && *t.Acceptance != "" {
			ui.Text("验收结案依据").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
			)
			ui.Text(*t.Acceptance).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneOK)),
			)
		}
		if snap.ActiveProgress != nil && snap.ActiveProgress.TaskID == t.ID {
			ui.Text(fmt.Sprintf("实时进度：第 %d 轮 · %s · 依据 %s",
				snap.ActiveProgress.Round,
				liveTaskStateLabel(snap.ActiveProgress.State, snap.ActiveProgress.Paused),
				snap.ActiveProgress.StepID,
			)).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
			)
		}
		if len(snap.ActiveDeliveries) > 0 {
			d := snap.ActiveDeliveries[len(snap.ActiveDeliveries)-1]
			ui.Text(fmt.Sprintf("交付核验：%s（%s · 第 %d 轮）", d.Mode, d.State, d.Round)).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
		}
	})

	// Actions card
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Radius(kitRadiusInner),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(10),
	)).Children(func() {
		ui.Text("流转操作").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)

		needsNote := t.State == "rework" || t.State == "acceptance" || t.State == "hold" || t.State == "closed"
		if needsNote {
			ph := "填写返工理由、验收依据或重开理由..."
			if t.State == "acceptance" {
				ph = "填写验收依据（或退回原会话返工的理由）..."
			} else if t.State == "closed" {
				ph = "填写重开理由（将沿用原会话进入下一轮次）..."
			}
			ui.TextInput(actionNoteSig).Placeholder(ph).Style(s.Of(
				s.Width(s.Fill), s.Padding(8, 10), s.Radius(kitRadiusInner),
				s.Background(c.Card), s.TextColor(c.Ink),
				s.BorderWidth(1), s.BorderColor(c.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			))
		}

		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
			if t.State == "queued" && t.Round == 1 && !t.Paused {
				ui.Button("编辑委托").Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() {
					titleSig.Set(t.Title)
					textSig.Set(t.Text)
					criteriaSig.Set(t.Criteria)
					editOpenSig.Set(!editOpenSig.Peek())
				})
			}
			if !t.Paused && (t.State == "queued" || t.State == "running" || t.State == "reviewQueued" || t.State == "reviewing") {
				ui.Button("暂停").Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.PauseTask(t) })
			}
			if (t.Paused || t.State == "uncertain" || (t.Reason != nil && *t.Reason != "")) &&
				(t.State == "queued" || t.State == "reviewQueued" || t.State == "uncertain") {
				label := "恢复"
				if t.State == "uncertain" {
					label = "核实并恢复"
				}
				ui.Button(label).Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Ink), s.TextColor(c.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.ResumeTask(t) })
			}
			if !t.Paused && (t.State == "reviewReady" || t.State == "hold") {
				ui.Button("提交审查").Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Ink), s.TextColor(c.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.SubmitReview(t) })
			}
			if !t.Paused && (t.State == "rework" || t.State == "acceptance" || t.State == "hold") {
				ui.Button("退回原会话返工").Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(kitToneText(false, kitToneWarn)),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.ReworkTask(t, actionNoteSig.Peek()) })
			}
			if !t.Paused && t.State == "acceptance" && t.Verdict != nil && *t.Verdict == "pass" && t.Evidence != nil && *t.Evidence != "" {
				ui.Button("验收结案").Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Ink), s.TextColor(c.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.AcceptTask(t, actionNoteSig.Peek()) })
			}
			if !t.Paused && t.State == "closed" {
				ui.Button("重开（沿用原会话）").Disabled(snap.OpInFlight).Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink),
					s.BorderWidth(1), s.BorderColor(c.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { st.ReopenTask(t, actionNoteSig.Peek()) })
			}
		})

		if editOpenSig.Get() && t.State == "queued" && t.Round == 1 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 0, 0), s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line))).Children(func() {
				ui.TextInput(titleSig).Style(s.Of(
					s.Width(s.Fill), s.Padding(6, 8), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink), s.BorderWidth(1), s.BorderColor(c.Line),
				))
				ui.TextArea(textSig).Style(s.Of(
					s.Width(s.Fill), s.Height(64), s.Padding(6, 8), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink), s.BorderWidth(1), s.BorderColor(c.Line),
				))
				ui.TextArea(criteriaSig).Style(s.Of(
					s.Width(s.Fill), s.Height(56), s.Padding(6, 8), s.Radius(kitRadiusInner),
					s.Background(c.Card), s.TextColor(c.Ink), s.BorderWidth(1), s.BorderColor(c.Line),
				))
				ui.Button("保存修改").Style(s.Of(
					s.Padding(6, 12), s.Radius(kitRadiusInner),
					s.Background(c.Ink), s.TextColor(c.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				)).OnClick(func() {
					st.EditTask(t, titleSig.Peek(), textSig.Peek(), criteriaSig.Peek())
					editOpenSig.Set(false)
				})
			})
		}
	})

	// Steps & evidence timeline
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Radius(kitRadiusInner),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(10),
	)).Children(func() {
		ui.Text(fmt.Sprintf("步骤与证据（%d 条）", len(snap.ActiveSteps))).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ink),
		)
		if len(snap.ActiveSteps) == 0 {
			ui.Text("暂无步骤记录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
			return
		}
		for _, step := range snap.ActiveSteps {
			ts := time.UnixMilli(step.CreatedAt).Format("15:04:05")
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
				s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Line), s.Gap(4),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				)).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						liveTaskBadge(false, liveTaskStateLabel(step.State, false), liveTaskStateTone(step.State, false))
						ui.Text(fmt.Sprintf("第 %d 轮", step.Round)).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
						)
						if step.Verdict != nil && *step.Verdict != "" {
							ui.Text("结论："+*step.Verdict).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
							)
						}
					})
					ui.Text(ts).Style(
						s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
					)
				})
				if step.Text != "" {
					ui.Text(step.Text).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
					)
				}
				if step.Evidence != nil && *step.Evidence != "" {
					ui.Text("证据："+*step.Evidence).Style(
						s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
					)
				}
			})
		}
	})
}
