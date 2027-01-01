package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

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
	ID              string   `json:"id"`
	ProjectID       string   `json:"projectId"`
	Revision        int64    `json:"revision"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
	Title           string   `json:"title"`
	Text            string   `json:"text"`
	Criteria        string   `json:"criteria"`
	Write           bool     `json:"write"`
	Paths           []string `json:"paths"`
	BotID           string   `json:"botId"`
	SessionID       string   `json:"sessionId"`
	OriginID        string   `json:"originId"`
	OriginMessageID *string  `json:"originMessageId"`
	Round           int      `json:"round"`
	State           string   `json:"state"`
	Paused          bool     `json:"paused"`
	Reason          *string  `json:"reason"`
	JobID           string   `json:"jobId"`
	Branch          *string  `json:"branch"`
	Tree            *string  `json:"tree"`
	Head            *string  `json:"head"`
	ReviewSessionID *string  `json:"reviewSessionId"`
	Report          *string  `json:"report"`
	Evidence        *string  `json:"evidence"`
	Review          *string  `json:"review"`
	Verdict         *string  `json:"verdict"`
	Acceptance      *string  `json:"acceptance"`
	Source          *string  `json:"source"`
	GrantVersion    int64    `json:"grantVersion"`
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

type livePendingTaskOp struct {
	Label     string
	Method    string
	ProjectID string
	Params    any
	Key       string
	TaskID    string
	noteKey   string
	noteValue string
	editKey   string
	editInput [3]string
	viewGen   uint64
	scope     string
}

type liveTaskSnapshot struct {
	Projects        []liveTaskProject
	Tasks           []liveTask
	BoardHasMore    bool
	LoadingMore     bool
	ActiveTask      *liveTask
	ActiveSteps     []liveTaskStep
	BoardFilter     string
	BoardPage       int
	DetailMode      string // "detail" | "assign"
	AssignProjectID string
	LoadingBoard    bool
	LoadingDetail   bool
	OpInFlight      bool
	Error           string
	PendingOp       *livePendingTaskOp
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
	viewGen          uint64
	detailProjectID  string
	detailTaskID     string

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
	case "task.created", "task.changed", "project.created", "project.changed":
		st.RefreshBoard()
		st.mu.Lock()
		projectID, taskID := st.detailProjectID, st.detailTaskID
		showDetail := st.detailMode == "detail"
		st.mu.Unlock()
		if showDetail && taskID != "" {
			var d struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(env.Data, &d)
			if d.ID == taskID ||
				(env.Type == "project.changed" && d.ID == projectID) {
				st.openTask(projectID, taskID, false)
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
	var pendingCopy *livePendingTaskOp
	if st.pendingOp != nil {
		op := *st.pendingOp
		pendingCopy = &op
	}
	return liveTaskSnapshot{
		Projects:        append([]liveTaskProject(nil), st.projects...),
		Tasks:           append([]liveTask(nil), st.tasks...),
		BoardHasMore:    st.boardNext != nil,
		LoadingMore:     st.loadingMore,
		ActiveTask:      activeCopy,
		ActiveSteps:     append([]liveTaskStep(nil), st.activeSteps...),
		BoardFilter:     st.boardFilter,
		BoardPage:       st.boardPage,
		DetailMode:      st.detailMode,
		AssignProjectID: st.assignProjectID,
		LoadingBoard:    st.loadingBoard,
		LoadingDetail:   st.loadingDetail,
		OpInFlight:      st.opInFlight,
		Error:           st.lastError,
		PendingOp:       pendingCopy,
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
		st.viewGen++
	}
}

func (st *liveTaskStore) SetDetailMode(mode string) {
	if mode != "assign" && mode != "detail" {
		return
	}
	lc := liveFor(st.app)
	st.mu.Lock()
	st.syncSessionScopeLocked(lc)
	if st.detailMode != mode {
		st.viewGen++
	}
	st.detailMode = mode
	if st.pendingOp == nil {
		st.lastError = ""
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) SetAssignProjectID(projectID string) {
	nextProj := strings.TrimSpace(projectID)
	st.mu.Lock()
	prevProj := st.assignProjectID
	if nextProj != prevProj {
		st.viewGen++
	}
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

func (st *liveTaskStore) retryDetail() {
	st.mu.Lock()
	projectID, taskID := st.detailProjectID, st.detailTaskID
	st.mu.Unlock()
	st.OpenTask(projectID, taskID)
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
	if clearError {
		st.viewGen++
	} else if st.detailMode != "detail" || st.detailProjectID != projectID || st.detailTaskID != taskID {
		st.mu.Unlock()
		return
	}
	st.detailGen++
	gen := st.detailGen
	st.loadingDetail = true
	st.detailMode = "detail"
	st.detailProjectID, st.detailTaskID = projectID, taskID
	if clearError && st.pendingOp == nil {
		st.lastError = ""
	}
	if st.activeTask == nil || st.activeTask.ID != taskID || st.activeTask.ProjectID != projectID {
		st.activeTask = nil
		st.activeSteps = nil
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
			st.detailGen++
			st.activeTask = nil
			st.activeSteps = nil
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
				st.activeSteps = nil
				for _, step := range res.Items {
					if step.TaskID == taskID && step.ProjectID == projectID {
						st.activeSteps = append(st.activeSteps, step)
					}
				}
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
	if st.opInFlight || (st.pendingOp != nil && st.pendingOp.Key != op.Key) {
		st.mu.Unlock()
		return
	}
	if st.pendingOp == nil {
		op.viewGen = st.viewGen
		op.scope = liveScopeKey(lc.ProjectID(), lc.SessionID())
	}
	st.opInFlight = true
	st.lastError = ""
	st.pendingOp = &op
	st.mu.Unlock()
	st.bump()

	lc.Call(op.Method, op.ProjectID, op.Params, op.Key, func(raw json.RawMessage, err error) {
		var t liveTask
		if err == nil && (json.Unmarshal(raw, &t) != nil || t.ID == "" || t.ProjectID != op.ProjectID ||
			(op.TaskID != "" && t.ID != op.TaskID)) {
			err = errors.New("无法确认任务操作结果")
		}
		st.mu.Lock()
		st.opInFlight = false
		if err != nil {
			st.lastError = formatLiveError(err)
			retryable := isRetryableTaskRPCError(err)
			if !retryable {
				st.pendingOp = nil
			}
			st.mu.Unlock()
			st.bump()
			if !retryable {
				if op.TaskID != "" {
					st.openTask(op.ProjectID, op.TaskID, false)
				} else {
					st.RefreshBoard()
				}
			}
			return
		}
		st.pendingOp = nil
		st.lastError = ""
		follow := st.viewGen == op.viewGen && op.scope == liveScopeKey(lc.ProjectID(), lc.SessionID())
		if follow {
			st.detailGen++ // Fence reads issued before the mutation finished.
			st.activeTask = &t
			st.detailMode = "detail"
			st.detailProjectID, st.detailTaskID = t.ProjectID, t.ID
			if op.Method == "task.assign" {
				st.activeSteps = nil
				st.assignProjectID = lc.ProjectID()
			}
		}
		st.mu.Unlock()
		if op.Method == "task.assign" {
			liveTaskResetAssignForm(st.app, op.ProjectID)
		}
		clearConfirmedTaskNote(st.app, op)
		if op.editKey != "" {
			edits, _ := st.app.locals["live.task.editForms"].(map[string]*liveTaskFormSignals)
			// Remove only the revision and input acknowledged by this save.
			if form := edits[op.editKey]; form != nil && form.input() == op.editInput {
				delete(edits, op.editKey)
			}
		}
		st.bump()
		st.RefreshBoard()
		st.openTask(t.ProjectID, t.ID, false)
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

func (st *liveTaskStore) assignError(message string) {
	st.mu.Lock()
	if st.pendingOp == nil {
		st.lastError = message
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveTaskStore) AssignTask(projectID, title, text, criteria string, write bool, paths ...string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	projectID = strings.TrimSpace(projectID)
	title, text, criteria = strings.TrimSpace(title), strings.TrimSpace(text), strings.TrimSpace(criteria)
	if projectID == "" {
		st.assignError("请选择项目。")
		return
	}
	if title == "" || text == "" || criteria == "" {
		st.assignError("请填写任务标题、委托内容和验收条件。")
		return
	}
	project := liveTaskProjectFor(st.Snapshot().Projects, projectID)
	if !project.canAssign() {
		st.assignError("项目不可交办，请检查项目授权。")
		return
	}
	originID := lc.SessionID()
	if originID == "" {
		originID = liveDefaultSession
	}
	params := map[string]any{"title": title, "text": text, "criteria": criteria, "write": write, "originId": originID}
	if write {
		f := liveTaskAssignFormFor(st.app, projectID)
		v := f.files.Peek()
		if !project.canChooseFiles() || v.grantVersion != project.GrantVersion || v.busy ||
			len(paths) == 0 || len(paths) > liveTaskMaxFiles || !slices.Equal(paths, v.selected) {
			st.assignError("请选择本次允许修改的文件。")
			return
		}
		for _, relative := range paths {
			if !liveTaskValidPath(relative, true) {
				st.assignError("文件路径无效，请重新选择。")
				return
			}
		}
		params["paths"] = slices.Clone(paths)
		params["expectedGrantVersion"] = v.grantVersion
	}
	st.runTaskMutation(livePendingTaskOp{Label: "新建交办", Method: "task.assign", ProjectID: projectID, Params: params})
}

func (st *liveTaskStore) EditTask(t liveTask, title, text, criteria string) {
	lc := liveFor(st.app)
	if lc == nil {
		return
	}
	st.runTaskMutation(livePendingTaskOp{
		Label:     "编辑委托",
		Method:    "task.edit",
		editKey:   liveTaskEditKey(t),
		editInput: [3]string{title, text, criteria},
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
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: text,
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "text": text},
		Key:       lc.NewKey(),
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
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: evidence,
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "evidence": evidence},
		Key:       lc.NewKey(),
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
		noteKey:   liveTaskActionNoteKey(t),
		noteValue: text,
		ProjectID: t.ProjectID,
		TaskID:    t.ID,
		Params:    map[string]any{"id": t.ID, "revision": t.Revision, "text": text},
		Key:       lc.NewKey(),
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
	files    liveTaskFileSignal
	original [3]string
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
			files:    liveTaskFileSignal{ui.NewSignal(&liveTaskFilePicker{})},
		}
		if forms != nil {
			forms[key] = f
		}
	}
	return f
}

func (f *liveTaskFormSignals) input() [3]string {
	return [3]string{f.title.Peek(), f.text.Peek(), f.criteria.Peek()}
}

func (f *liveTaskFormSignals) dirty() bool {
	return f.input() != f.original || (f.files.Signal != nil && (f.write.Peek() || len(f.files.Peek().selected) != 0))
}

func (f *liveTaskFormSignals) reset() {
	f.title.Set(f.original[0])
	f.text.Set(f.original[1])
	f.criteria.Set(f.original[2])
	f.open.Set(false)
	if f.files.Signal != nil {
		f.clearTaskFiles()
		f.write.Set(false)
	}
}

func liveTaskPromoteUnselectedAssignForm(a *App, projectID string) {
	unselected := liveTaskAssignFormsMap(a)[""]
	if unselected == nil || !unselected.dirty() {
		return
	}
	target := liveTaskAssignFormFor(a, projectID)
	if target.dirty() {
		return
	}
	input := unselected.input()
	target.title.Set(input[0])
	target.text.Set(input[1])
	target.criteria.Set(input[2])
	unselected.reset()
}

func liveTaskResetAssignForm(a *App, projectID string) {
	if f := liveTaskAssignFormsMap(a)[strings.TrimSpace(projectID)]; f != nil {
		f.reset()
	}
}

func liveTaskActionNoteKey(t liveTask) string {
	return fmt.Sprintf("%s|%s|%d", t.ID, t.State, t.Round)
}

func liveTaskActionNoteSig(a *App, t liveTask) *ui.Signal[string] {
	notes := a.Local("live.task.notes", func() any {
		return map[string]*ui.Signal[string]{}
	}).(map[string]*ui.Signal[string])
	key := liveTaskActionNoteKey(t)
	sig := notes[key]
	if sig == nil {
		sig = ui.NewSignal("")
		notes[key] = sig
	}
	return sig
}

// Keep any newer content typed after the saved operation was sent.
func clearConfirmedTaskNote(a *App, op livePendingTaskOp) {
	if op.noteKey == "" {
		return
	}
	notes, _ := a.locals["live.task.notes"].(map[string]*ui.Signal[string])
	if note := notes[op.noteKey]; note != nil && strings.TrimSpace(note.Peek()) == op.noteValue {
		note.Set("")
	}
}

func liveTaskEditKey(t liveTask) string { return fmt.Sprintf("%s|%d", t.ID, t.Revision) }

func liveTaskEditFormFor(a *App, t liveTask) *liveTaskFormSignals {
	edits := a.Local("live.task.editForms", func() any {
		return map[string]*liveTaskFormSignals{}
	}).(map[string]*liveTaskFormSignals)
	key := liveTaskEditKey(t)
	f := edits[key]
	if f == nil {
		f = &liveTaskFormSignals{
			title: ui.NewSignal(t.Title), text: ui.NewSignal(t.Text), criteria: ui.NewSignal(t.Criteria),
			write: ui.NewSignal(t.Write), open: ui.NewSignal(false), original: [3]string{t.Title, t.Text, t.Criteria},
		}
		edits[key] = f
	}
	return f
}

// The update page discovers this method without importing task form state.
func (st *liveTaskStore) desktopRestartBlock() string {
	st.mu.Lock()
	busy := st.opInFlight || st.pendingOp != nil
	st.mu.Unlock()
	if busy {
		return "任务操作尚未确认。请处理后再重启。"
	}
	for _, storage := range []string{"live.task.assignForms", "live.task.editForms"} {
		forms, _ := st.app.locals[storage].(map[string]*liveTaskFormSignals)
		for _, f := range forms {
			if f != nil && f.dirty() {
				return "有未保存的任务表单。请先提交或放弃草稿。"
			}
		}
	}
	notes, _ := st.app.locals["live.task.notes"].(map[string]*ui.Signal[string])
	for _, note := range notes {
		if note != nil && note.Peek() != "" {
			return "有未提交的任务备注。请先提交或清空。"
		}
	}
	return ""
}
