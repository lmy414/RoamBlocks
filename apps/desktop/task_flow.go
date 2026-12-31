package main

// 本文件是 #128 的本地任务生命周期模型：
//   - 新任务默认进入排队（TaskQueued），显式开始执行后才进入进行中（TaskDoing）；
//   - 独立审查通过后进入待验收（TaskAwaitingAcceptance），验收有条件且可阻止结案；
//   - 暂停保留原状态，恢复回到原状态，暂停期间不推进任何执行、审查或验收；
//   - 取消是终态，已完成任务可通过重新打开进入下一轮排队；
//   - 每轮执行记录、检查、改动文件、提交与审查按轮次隔离，返工/退回沿用同一执行会话；
//   - 状态转换与记录写入幂等，过期轮次或重复事件不产生二次变更。
//
// 所有状态只保存在内存中的 Task 与 Task.Flow 里，不读写真实文件、终端、会话、网络或后端。
// Task 与其他结构全部使用导出字段，可直接随 Demo 做 encoding/json 往返。

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// 任务状态与看板筛选的扩展值。既有 TaskDoing / TaskReviewing / TaskDone 保持不变。
const (
	TaskQueued             = "排队中"
	TaskPaused             = "已暂停"
	TaskAwaitingAcceptance = "待验收"
	TaskCancelled          = "已取消"

	FilterQueued             = TaskQueued
	FilterPaused             = TaskPaused
	FilterAwaitingAcceptance = TaskAwaitingAcceptance
	FilterCancelled          = TaskCancelled

	// TaskFlowVersion 是 TaskFlowState 的结构版本，便于 JSON 恢复时核对。
	TaskFlowVersion = 1
)

// 每轮执行记录的状态；UI 可据此区分排队、执行、提交、审查、退回与结案。
const (
	ExecutionQueued       = "queued"
	ExecutionRunning      = "running"
	ExecutionSubmitted    = "submitted"
	ExecutionReviewPassed = "passed"
	ExecutionReviewFailed = "failed"
	ExecutionReturned     = "returned"
	ExecutionAccepted     = "accepted"
	ExecutionCancelled    = "cancelled"
)

// TaskFlowState 是新任务生命周期的可序列化状态，挂在 Task.Flow 上。
// 旧演示任务初始为 nil，继续使用原有的 ReturnTask / AcceptTask 行为；
// 一旦通过新流程操作使用，会自动从当前 Task 字段建立当前轮记录。
type TaskFlowState struct {
	Version int `json:"version"`

	// FromLegacy 表示流程状态是从旧演示任务按当前字段补建的；旧的 ReturnTask/AcceptTask 仍保留原行为。
	FromLegacy bool `json:"fromLegacy,omitempty"`

	Executions []*TaskExecutionRecord `json:"executions,omitempty"`

	PausedFrom   string `json:"pausedFrom,omitempty"`
	PauseReason  string `json:"pauseReason,omitempty"`
	CancelReason string `json:"cancelReason,omitempty"`
	CancelledAt  string `json:"cancelledAt,omitempty"`

	AcceptedAt     string `json:"acceptedAt,omitempty"`
	AcceptedBy     string `json:"acceptedBy,omitempty"`
	AcceptanceNote string `json:"acceptanceNote,omitempty"`

	LastReturnFrom   int    `json:"lastReturnFrom,omitempty"`
	LastReturnReason string `json:"lastReturnReason,omitempty"`

	ReopenFrom   int    `json:"reopenFrom,omitempty"`
	ReopenReason string `json:"reopenReason,omitempty"`
	ReopenedAt   string `json:"reopenedAt,omitempty"`
}

// TaskExecutionRecord 是一轮模拟执行记录，包含该轮的执行步骤、检查、改动文件、
// 提交、审查、退回与结案信息。返工时创建新的 Round 记录，旧轮记录原样保留。
type TaskExecutionRecord struct {
	ID        string `json:"id"`
	Round     int    `json:"round"`
	ContactID string `json:"contactId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Worktree  string `json:"worktree,omitempty"`
	Branch    string `json:"branch,omitempty"`
	State     string `json:"state"`

	StartedAt   string `json:"startedAt,omitempty"`
	SubmittedAt string `json:"submittedAt,omitempty"`
	EndedAt     string `json:"endedAt,omitempty"`
	Summary     string `json:"summary,omitempty"`

	Steps   []*TaskExecutionStep `json:"steps,omitempty"`
	Checks  []*TaskCheckRecord   `json:"checks,omitempty"`
	Files   []*TaskFileRecord    `json:"files,omitempty"`
	Commits []*TaskCommit        `json:"commits,omitempty"`

	Review *TaskReview `json:"review,omitempty"`

	ReturnReason string `json:"returnReason,omitempty"`
	ReturnedBy   string `json:"returnedBy,omitempty"`
	ReturnedAt   string `json:"returnedAt,omitempty"`

	AcceptedAt     string `json:"acceptedAt,omitempty"`
	AcceptedBy     string `json:"acceptedBy,omitempty"`
	AcceptanceNote string `json:"acceptanceNote,omitempty"`
}

// TaskExecutionStep 是模拟执行记录里的一步操作。
type TaskExecutionStep struct {
	ID    string `json:"id"`
	Round int    `json:"round"`
	Time  string `json:"time"`
	Text  string `json:"text"`
	Kind  string `json:"kind,omitempty"`
}

// TaskCheckRecord 是某一轮的一项自动检查，可按任务、轮次和名称定位。
type TaskCheckRecord struct {
	ID     string `json:"id"`
	Round  int    `json:"round"`
	Name   string `json:"name"`
	Result string `json:"result"`
	OK     bool   `json:"ok"`
	Time   string `json:"time,omitempty"`
}

// TaskFileRecord 是某一轮的一个改动文件，可按任务、轮次和路径定位。
type TaskFileRecord struct {
	ID       string `json:"id"`
	Round    int    `json:"round"`
	Path     string `json:"path"`
	Add      int    `json:"add"`
	Del      int    `json:"del"`
	Change   string `json:"change,omitempty"`
	CommitID string `json:"commitId,omitempty"`
	Time     string `json:"time,omitempty"`
}

// TaskCommit 是某一轮的一次模拟提交，可按任务与提交编号定位。
type TaskCommit struct {
	ID        string   `json:"id"`
	Round     int      `json:"round"`
	TaskID    string   `json:"taskId,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	Worktree  string   `json:"worktree,omitempty"`
	SessionID string   `json:"sessionId,omitempty"`
	Message   string   `json:"message"`
	Files     []string `json:"files,omitempty"`
	Time      string   `json:"time,omitempty"`
}

// TaskReview 是某一轮的独立审查结论。
type TaskReview struct {
	Round      int    `json:"round"`
	ReviewerID string `json:"reviewerId,omitempty"`
	Reviewer   string `json:"reviewer,omitempty"`
	Passed     bool   `json:"passed"`
	Note       string `json:"note,omitempty"`
	Time       string `json:"time,omitempty"`
}

// TaskAcceptanceCondition 是一项验收前提的检查结果，供 UI 展示阻止原因。
type TaskAcceptanceCondition struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// TaskAcceptanceState 是当前轮验收条件汇总；Ready 为 true 时 AcceptTask 才会结案。
type TaskAcceptanceState struct {
	TaskID     string                    `json:"taskId"`
	Round      int                       `json:"round"`
	Ready      bool                      `json:"ready"`
	Conditions []TaskAcceptanceCondition `json:"conditions"`
	Blockers   []string                  `json:"blockers,omitempty"`
}

// taskStatusOrder 是看板分组顺序：新建排队在前，结束后取消在最后。
func taskStatusOrder() []string {
	return []string{
		TaskQueued,
		TaskDoing,
		TaskPaused,
		TaskReviewing,
		TaskAwaitingAcceptance,
		TaskDone,
		TaskCancelled,
	}
}

func validTaskFilter(filter string) bool {
	switch filter {
	case FilterAll, FilterQueued, FilterDoing, FilterPaused, FilterReviewing,
		FilterAwaitingAcceptance, FilterDone, FilterCancelled:
		return true
	}
	return false
}

func roundAtLeastOne(round int) int {
	if round < 1 {
		return 1
	}
	return round
}

func taskNumber(id string) string {
	n := strings.TrimPrefix(normalizeTaskID(id), "#")
	if n == "" {
		return "0"
	}
	return n
}

func defaultTaskWorktree(id string) string { return "wt/task-" + taskNumber(id) }
func defaultTaskBranch(id string) string   { return "task/" + taskNumber(id) }

func newExecutionID(taskID string, round int) string {
	return fmt.Sprintf("%s-r%d", normalizeTaskID(taskID), round)
}

func taskCheckID(taskID string, round int, name string) string {
	return fmt.Sprintf("%s:r%d:check:%s", normalizeTaskID(taskID), round, name)
}

func taskFileID(taskID string, round int, path string) string {
	return fmt.Sprintf("%s:r%d:file:%s", normalizeTaskID(taskID), round, path)
}

func executionStateForStatus(status string) string {
	switch status {
	case TaskQueued:
		return ExecutionQueued
	case TaskReviewing:
		return ExecutionSubmitted
	case TaskAwaitingAcceptance:
		return ExecutionReviewPassed
	case TaskDone:
		return ExecutionAccepted
	case TaskCancelled:
		return ExecutionCancelled
	default:
		return ExecutionRunning
	}
}

func checkResultLooksOK(result string) bool {
	lower := strings.ToLower(result)
	if strings.Contains(lower, "失败") || strings.Contains(lower, "未通过") ||
		strings.Contains(lower, "error") || strings.Contains(lower, "fail") {
		return false
	}
	return true
}

func (f *TaskFlowState) execution(round int) *TaskExecutionRecord {
	if f == nil {
		return nil
	}
	for _, rec := range f.Executions {
		if rec != nil && rec.Round == round {
			return rec
		}
	}
	return nil
}

func (f *TaskFlowState) previousExecution(round int) *TaskExecutionRecord {
	if f == nil {
		return nil
	}
	var out *TaskExecutionRecord
	for _, rec := range f.Executions {
		if rec == nil || rec.Round >= round {
			continue
		}
		if out == nil || rec.Round > out.Round {
			out = rec
		}
	}
	return out
}

func (f *TaskFlowState) findCommit(id string) *TaskCommit {
	if f == nil {
		return nil
	}
	for _, rec := range f.Executions {
		if rec == nil {
			continue
		}
		for _, c := range rec.Commits {
			if c != nil && c.ID == id {
				return c
			}
		}
	}
	return nil
}

func (f *TaskFlowState) sortExecutions() {
	if f == nil {
		return
	}
	sort.SliceStable(f.Executions, func(i, j int) bool {
		if f.Executions[i] == nil {
			return false
		}
		if f.Executions[j] == nil {
			return true
		}
		return f.Executions[i].Round < f.Executions[j].Round
	})
}

// executionFromTask 从旧 Task 字段合成一份当前轮执行视图，不修改 Task.Flow。
func executionFromTask(t *Task, round int) *TaskExecutionRecord {
	round = roundAtLeastOne(round)
	rec := &TaskExecutionRecord{
		ID:        newExecutionID(t.ID, round),
		Round:     round,
		ContactID: t.OwnerID,
		SessionID: t.SessionID,
		Worktree:  t.Worktree,
		Branch:    defaultTaskBranch(t.ID),
		State:     executionStateForStatus(t.Status),
		StartedAt: t.Time,
	}
	if t.Flow != nil {
		if prev := t.Flow.previousExecution(round); prev != nil {
			if prev.Branch != "" {
				rec.Branch = prev.Branch
			}
			if prev.Worktree != "" {
				rec.Worktree = prev.Worktree
			}
			if prev.SessionID != "" {
				rec.SessionID = prev.SessionID
			}
			if prev.ContactID != "" {
				rec.ContactID = prev.ContactID
			}
		}
	}
	if rec.Worktree == "" {
		rec.Worktree = defaultTaskWorktree(t.ID)
	}
	for _, c := range t.Checks {
		ok := t.ChecksOK
		if !ok {
			ok = checkResultLooksOK(c.Result)
		}
		rec.Checks = append(rec.Checks, &TaskCheckRecord{
			ID:     taskCheckID(t.ID, round, c.Name),
			Round:  round,
			Name:   c.Name,
			Result: c.Result,
			OK:     ok,
			Time:   t.Time,
		})
	}
	for _, f := range t.Files {
		rec.Files = append(rec.Files, &TaskFileRecord{
			ID:    taskFileID(t.ID, round, f.Path),
			Round: round,
			Path:  f.Path,
			Add:   f.Add,
			Del:   f.Del,
		})
	}
	if t.ReviewLine != "" || t.ReviewOK {
		rec.Review = &TaskReview{
			Round:      round,
			ReviewerID: SessionReview,
			Reviewer:   "独立审查",
			Passed:     t.ReviewOK,
			Note:       t.ReviewLine,
		}
	}
	if t.Status == TaskDone && t.Flow != nil {
		rec.AcceptedAt = t.Flow.AcceptedAt
		rec.AcceptedBy = t.Flow.AcceptedBy
		rec.AcceptanceNote = t.Flow.AcceptanceNote
	}
	return rec
}

// ensureTaskFlow 为需要新流程状态的任务建立或补齐当前轮执行记录。
// 仅由变更方法调用；只读方法通过 executionFromTask 合成视图，不改变旧任务。
func ensureTaskFlow(t *Task) *TaskFlowState {
	if t == nil {
		return nil
	}
	if t.Round < 1 {
		t.Round = 1
	}
	if t.Flow != nil {
		if t.Flow.Version == 0 {
			t.Flow.Version = TaskFlowVersion
		}
		if t.Flow.execution(t.Round) == nil {
			t.Flow.Executions = append(t.Flow.Executions, executionFromTask(t, t.Round))
			t.Flow.sortExecutions()
		}
		return t.Flow
	}
	flow := &TaskFlowState{
		Version:    TaskFlowVersion,
		FromLegacy: true,
		Executions: []*TaskExecutionRecord{executionFromTask(t, t.Round)},
	}
	t.Flow = flow
	return flow
}

func syncTaskEvidenceLocked(t *Task, rec *TaskExecutionRecord) {
	if t == nil || rec == nil {
		return
	}
	t.Checks = make([]Check, 0, len(rec.Checks))
	allOK := len(rec.Checks) > 0
	for _, c := range rec.Checks {
		if c == nil {
			continue
		}
		t.Checks = append(t.Checks, Check{Name: c.Name, Result: c.Result})
		if !c.OK {
			allOK = false
		}
	}
	t.ChecksOK = allOK
	t.Files = make([]ChangedFile, 0, len(rec.Files))
	for _, f := range rec.Files {
		if f == nil {
			continue
		}
		t.Files = append(t.Files, ChangedFile{Path: f.Path, Add: f.Add, Del: f.Del})
	}
}

func findStepByID(rec *TaskExecutionRecord, id string) *TaskExecutionStep {
	if rec == nil {
		return nil
	}
	for _, s := range rec.Steps {
		if s != nil && s.ID == id {
			return s
		}
	}
	return nil
}

func appendStepLocked(rec *TaskExecutionRecord, stepID, kind, text string) (changed, ok bool) {
	if rec == nil {
		return false, false
	}
	stepID = strings.TrimSpace(stepID)
	if stepID == "" {
		for i := len(rec.Steps) + 1; ; i++ {
			candidate := fmt.Sprintf("step-%d", i)
			if findStepByID(rec, candidate) == nil {
				stepID = candidate
				break
			}
		}
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "note"
	}
	if existing := findStepByID(rec, stepID); existing != nil {
		if existing.Text == text && (existing.Kind == kind || existing.Kind == "") {
			return false, true
		}
		return false, false
	}
	rec.Steps = append(rec.Steps, &TaskExecutionStep{
		ID:    stepID,
		Round: rec.Round,
		Time:  "刚刚",
		Text:  text,
		Kind:  kind,
	})
	return true, true
}

func findCheckByName(rec *TaskExecutionRecord, name string) *TaskCheckRecord {
	if rec == nil {
		return nil
	}
	for _, c := range rec.Checks {
		if c != nil && c.Name == name {
			return c
		}
	}
	return nil
}

func recordCheckLocked(t *Task, rec *TaskExecutionRecord, name, result string, ok bool) bool {
	if rec == nil {
		return false
	}
	if existing := findCheckByName(rec, name); existing != nil {
		if existing.Result == result && existing.OK == ok {
			return false
		}
		existing.Result = result
		existing.OK = ok
		existing.Time = "刚刚"
		syncTaskEvidenceLocked(t, rec)
		return true
	}
	rec.Checks = append(rec.Checks, &TaskCheckRecord{
		ID:     taskCheckID(t.ID, rec.Round, name),
		Round:  rec.Round,
		Name:   name,
		Result: result,
		OK:     ok,
		Time:   "刚刚",
	})
	syncTaskEvidenceLocked(t, rec)
	return true
}

func findFileByPath(rec *TaskExecutionRecord, path string) *TaskFileRecord {
	if rec == nil {
		return nil
	}
	for _, f := range rec.Files {
		if f != nil && f.Path == path {
			return f
		}
	}
	return nil
}

func recordFileLocked(t *Task, rec *TaskExecutionRecord, path string, add, del int) bool {
	if rec == nil {
		return false
	}
	if existing := findFileByPath(rec, path); existing != nil {
		if existing.Add == add && existing.Del == del {
			return false
		}
		existing.Add = add
		existing.Del = del
		existing.Time = "刚刚"
		syncTaskEvidenceLocked(t, rec)
		return true
	}
	rec.Files = append(rec.Files, &TaskFileRecord{
		ID:    taskFileID(t.ID, rec.Round, path),
		Round: rec.Round,
		Path:  path,
		Add:   add,
		Del:   del,
		Time:  "刚刚",
	})
	syncTaskEvidenceLocked(t, rec)
	return true
}

func normalizeCommitFiles(files []string) []string {
	out := make([]string, 0, len(files))
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func recordCommitLocked(t *Task, rec *TaskExecutionRecord, commitID, message string, files []string) (changed, ok bool) {
	if rec == nil || t == nil || t.Flow == nil {
		return false, false
	}
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return false, false
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "模拟提交"
	}
	files = normalizeCommitFiles(files)
	branch := rec.Branch
	if branch == "" {
		branch = defaultTaskBranch(t.ID)
	}
	worktree := rec.Worktree
	if worktree == "" {
		worktree = t.Worktree
	}
	if worktree == "" {
		worktree = defaultTaskWorktree(t.ID)
	}
	if existing := t.Flow.findCommit(commitID); existing != nil {
		if existing.Round == rec.Round && existing.TaskID == t.ID &&
			existing.Message == message && existing.Branch == branch &&
			existing.Worktree == worktree && stringSlicesEqual(existing.Files, files) &&
			existing.SessionID == rec.SessionID {
			return false, true
		}
		return false, false
	}
	rec.Commits = append(rec.Commits, &TaskCommit{
		ID:        commitID,
		Round:     rec.Round,
		TaskID:    t.ID,
		Branch:    branch,
		Worktree:  worktree,
		SessionID: rec.SessionID,
		Message:   message,
		Files:     files,
		Time:      "刚刚",
	})
	// 给本轮同路径的改动文件补上提交定位。
	for _, f := range rec.Files {
		if f == nil || f.CommitID != "" {
			continue
		}
		for _, path := range files {
			if f.Path == path {
				f.CommitID = commitID
				break
			}
		}
	}
	return true, true
}

func resetTaskCriteriaForNewRound(t *Task) {
	if t == nil {
		return
	}
	for i := range t.Criteria {
		t.Criteria[i].Done = false
	}
}

func taskOwnerAuthor(t *Task) (string, string) {
	if t.OwnerID != "" || t.Owner != "" {
		id, name := t.OwnerID, t.Owner
		if id == "" {
			id = ContactBotID
		}
		if name == "" {
			name = "RoamBlocks 工程 Bot"
		}
		return id, name
	}
	return ContactBotID, "RoamBlocks 工程 Bot"
}

func normalizeSubmitSummary(summary string, round int) string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return fmt.Sprintf("第 %d 轮执行完成", round)
	}
	return summary
}

func isFreshReworkExecution(rec *TaskExecutionRecord) bool {
	if rec == nil {
		return false
	}
	if rec.State != ExecutionRunning || rec.SubmittedAt != "" || rec.Summary != "" || rec.Review != nil ||
		len(rec.Checks) != 0 || len(rec.Files) != 0 || len(rec.Commits) != 0 {
		return false
	}
	if len(rec.Steps) == 0 {
		return true
	}
	return len(rec.Steps) == 1 && rec.Steps[0] != nil && rec.Steps[0].Kind == "start"
}

func submitExecutionLocked(t *Task, rec *TaskExecutionRecord, summary string) bool {
	if t == nil || rec == nil || rec.SubmittedAt != "" {
		return false
	}
	summary = normalizeSubmitSummary(summary, rec.Round)
	rec.Summary = summary
	rec.SubmittedAt = "刚刚"
	rec.State = ExecutionSubmitted
	if rec.StartedAt == "" {
		rec.StartedAt = "刚刚"
	}
	appendStepLocked(rec, "", "submit", "提交执行结果："+summary)
	t.Status = TaskReviewing
	authorID, author := taskOwnerAuthor(t)
	appendTaskEvent(t, authorID, author, fmt.Sprintf("提交第 %d 轮执行结果：%s", rec.Round, summary), EventViewBoth)
	return true
}

func startReworkLocked(t *Task, reason, returnedBy, oldState string, keepReviewLine bool) *TaskExecutionRecord {
	flow := ensureTaskFlow(t)
	if flow == nil {
		return nil
	}
	reason = strings.TrimSpace(reason)
	oldRound := t.Round
	old := flow.execution(oldRound)
	if old == nil {
		old = executionFromTask(t, oldRound)
		flow.Executions = append(flow.Executions, old)
	}
	old.State = oldState
	old.ReturnReason = reason
	old.ReturnedBy = returnedBy
	old.ReturnedAt = "刚刚"
	old.EndedAt = "刚刚"

	newRound := oldRound + 1
	t.Round = newRound
	contactID := old.ContactID
	if contactID == "" {
		contactID = t.OwnerID
	}
	sessionID := old.SessionID
	if sessionID == "" {
		sessionID = t.SessionID
	}
	worktree := old.Worktree
	if worktree == "" {
		worktree = t.Worktree
	}
	if worktree == "" {
		worktree = defaultTaskWorktree(t.ID)
	}
	branch := old.Branch
	if branch == "" {
		branch = defaultTaskBranch(t.ID)
	}
	// 返工沿用同一执行会话、工作树和分支。
	if t.SessionID == "" {
		t.SessionID = sessionID
	}
	if t.Worktree == "" {
		t.Worktree = worktree
	}

	newRec := &TaskExecutionRecord{
		ID:        newExecutionID(t.ID, newRound),
		Round:     newRound,
		ContactID: contactID,
		SessionID: sessionID,
		Worktree:  worktree,
		Branch:    branch,
		State:     ExecutionRunning,
		StartedAt: "刚刚",
	}
	stepReason := reason
	if stepReason == "" {
		stepReason = "返工"
	}
	appendStepLocked(newRec, "", "start", fmt.Sprintf("第 %d 轮开始：%s", newRound, stepReason))
	flow.Executions = append(flow.Executions, newRec)
	flow.sortExecutions()
	flow.LastReturnFrom = oldRound
	flow.LastReturnReason = reason

	// 新一轮不继承上一轮的检查、文件、审查证据与验收标准勾选。
	t.Checks = nil
	t.ChecksOK = false
	t.Files = nil
	t.ReviewOK = false
	resetTaskCriteriaForNewRound(t)
	if !keepReviewLine {
		t.ReviewLine = ""
	}
	t.Status = TaskDoing
	return old
}

// ---------------------------------------------------------------------------
// 读取接口（不修改任务状态，旧任务按当前字段合成视图）
// ---------------------------------------------------------------------------

// TaskFlow 返回任务的新流程状态；旧演示任务未进入新流程时返回 nil。
func (d *Demo) TaskFlow(taskID string) *TaskFlowState {
	t := d.Task(taskID)
	if t == nil {
		return nil
	}
	return t.Flow
}

// ExecutionRecords 返回全部轮次的执行记录；旧任务返回由当前字段合成的当前轮视图。
func (d *Demo) ExecutionRecords(taskID string) []*TaskExecutionRecord {
	t := d.Task(taskID)
	if t == nil {
		return nil
	}
	if t.Flow != nil && len(t.Flow.Executions) > 0 {
		out := make([]*TaskExecutionRecord, len(t.Flow.Executions))
		copy(out, t.Flow.Executions)
		return out
	}
	return []*TaskExecutionRecord{executionFromTask(t, t.Round)}
}

// ExecutionRecord 返回指定轮次的执行记录；不存在返回 nil。
func (d *Demo) ExecutionRecord(taskID string, round int) *TaskExecutionRecord {
	t := d.Task(taskID)
	if t == nil || round < 1 {
		return nil
	}
	if t.Flow != nil {
		return t.Flow.execution(round)
	}
	if round == roundAtLeastOne(t.Round) {
		return executionFromTask(t, round)
	}
	return nil
}

// CurrentExecution 返回当前轮次的执行记录。
func (d *Demo) CurrentExecution(taskID string) *TaskExecutionRecord {
	t := d.Task(taskID)
	if t == nil {
		return nil
	}
	return d.ExecutionRecord(t.ID, roundAtLeastOne(t.Round))
}

// FindTaskCheck 按任务、轮次与检查名称定位检查记录。
func (d *Demo) FindTaskCheck(taskID string, round int, name string) *TaskCheckRecord {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	rec := d.ExecutionRecord(taskID, round)
	if rec == nil {
		return nil
	}
	return findCheckByName(rec, name)
}

// FindTaskFile 按任务、轮次与路径定位改动文件记录。
func (d *Demo) FindTaskFile(taskID string, round int, path string) *TaskFileRecord {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	rec := d.ExecutionRecord(taskID, round)
	if rec == nil {
		return nil
	}
	return findFileByPath(rec, path)
}

// FindTaskCommit 按任务与提交编号在所有轮次中定位提交记录。
func (d *Demo) FindTaskCommit(taskID, commitID string) *TaskCommit {
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return nil
	}
	t := d.Task(taskID)
	if t == nil || t.Flow == nil {
		return nil
	}
	return t.Flow.findCommit(commitID)
}

// TaskAcceptance 汇总当前轮的验收条件；Ready 为 true 时 AcceptTask 才会结案。
func (d *Demo) TaskAcceptance(taskID string) TaskAcceptanceState {
	t := d.Task(taskID)
	if t == nil {
		return TaskAcceptanceState{
			TaskID:   normalizeTaskID(taskID),
			Ready:    false,
			Blockers: []string{"任务不存在"},
		}
	}
	round := roundAtLeastOne(t.Round)
	rec := executionFromTask(t, round)
	if t.Flow != nil {
		if cur := t.Flow.execution(round); cur != nil {
			rec = cur
		}
	}
	state := TaskAcceptanceState{TaskID: t.ID, Round: round}

	statusOK := t.Status == TaskAwaitingAcceptance
	statusDetail := t.Status
	if statusDetail == "" {
		statusDetail = "未设置"
	}
	state.Conditions = append(state.Conditions, TaskAcceptanceCondition{
		Key:    "status",
		Label:  "状态为待验收",
		OK:     statusOK,
		Detail: statusDetail,
	})
	if !statusOK {
		state.Blockers = append(state.Blockers, "当前状态不是待验收（"+statusDetail+"）")
	}

	doneCriteria := 0
	for _, c := range t.Criteria {
		if c.Done {
			doneCriteria++
		}
	}
	criteriaOK := len(t.Criteria) > 0 && doneCriteria == len(t.Criteria)
	criteriaDetail := fmt.Sprintf("%d / %d 项已勾选", doneCriteria, len(t.Criteria))
	state.Conditions = append(state.Conditions, TaskAcceptanceCondition{
		Key:    "criteria",
		Label:  "验收标准全部完成",
		OK:     criteriaOK,
		Detail: criteriaDetail,
	})
	if !criteriaOK {
		if len(t.Criteria) == 0 {
			state.Blockers = append(state.Blockers, "缺少验收标准")
		} else {
			state.Blockers = append(state.Blockers, fmt.Sprintf("验收标准未全部完成（%d / %d）", doneCriteria, len(t.Criteria)))
		}
	}

	passedChecks := 0
	for _, c := range rec.Checks {
		if c != nil && c.OK {
			passedChecks++
		}
	}
	totalChecks := len(rec.Checks)
	checksOK := totalChecks > 0 && passedChecks == totalChecks
	state.Conditions = append(state.Conditions, TaskAcceptanceCondition{
		Key:    "checks",
		Label:  "自动检查全部通过",
		OK:     checksOK,
		Detail: fmt.Sprintf("%d / %d 通过", passedChecks, totalChecks),
	})
	if !checksOK {
		if totalChecks == 0 {
			state.Blockers = append(state.Blockers, "尚未记录自动检查")
		} else {
			state.Blockers = append(state.Blockers, fmt.Sprintf("自动检查未全部通过（%d / %d）", passedChecks, totalChecks))
		}
	}

	reviewOK := rec.Review != nil && rec.Review.Passed && t.ReviewOK
	reviewDetail := "尚未独立审查"
	if rec.Review != nil {
		if rec.Review.Passed {
			reviewDetail = fmt.Sprintf("第 %d 轮独立审查通过", round)
		} else {
			reviewDetail = fmt.Sprintf("第 %d 轮独立审查退回", round)
		}
	}
	state.Conditions = append(state.Conditions, TaskAcceptanceCondition{
		Key:    "review",
		Label:  "当前轮独立审查通过",
		OK:     reviewOK,
		Detail: reviewDetail,
	})
	if !reviewOK {
		if rec.Review == nil {
			state.Blockers = append(state.Blockers, "当前轮尚未通过独立审查")
		} else {
			state.Blockers = append(state.Blockers, "当前轮独立审查未通过")
		}
	}

	state.Ready = len(state.Blockers) == 0
	return state
}

// ---------------------------------------------------------------------------
// 创建、开始执行与重新打开
// ---------------------------------------------------------------------------

func (d *Demo) nextTaskID() string {
	maxID := 0
	for _, t := range d.Tasks {
		if t == nil {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(t.ID, "#")); err == nil && n > maxID {
			maxID = n
		}
	}
	return "#" + strconv.Itoa(maxID+1)
}

func taskIconForSession(sess *Session) string {
	if sess == nil {
		return "git-branch"
	}
	switch sess.Kind {
	case SessionKindMio, SessionKindBot:
		return "message-square"
	case SessionKindReview:
		return "shield"
	default:
		return "git-branch"
	}
}

// CreateTaskFlow 新建一条本地模拟任务，默认进入排队（TaskQueued），并绑定指定联系人与会话。
// ownerID 为空时默认 Mio；sessionID 为空时取负责人的主会话。联系人或会话不存在时返回 nil。
func (d *Demo) CreateTaskFlow(title, ownerID, sessionID string) *Task {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	ownerID = strings.TrimSpace(ownerID)
	sessionID = strings.TrimSpace(sessionID)
	if ownerID == "" && sessionID != "" {
		if sess := d.Session(sessionID); sess != nil {
			ownerID = sess.ContactID
		}
	}
	if ownerID == "" {
		ownerID = ContactMioID
	}
	d.initProjectModel()
	contact := d.Contact(ownerID)
	if contact == nil {
		return nil
	}
	if contact.Kind == ContactKindBot && d.ProjectArchived(ownerID) {
		return nil
	}
	var sess *Session
	if sessionID == "" {
		sess = d.PrimarySession(ownerID)
		if sess == nil {
			return nil
		}
	} else {
		sess = d.Session(sessionID)
		if sess == nil {
			return nil
		}
	}
	if sess.ContactID != ownerID {
		return nil
	}
	if sess.Archived || sessionProjectArchived(d, sess) {
		return nil
	}

	id := d.nextTaskID()
	label := sess.Title
	if label == "" {
		label = sess.ID
	}
	reqID, reqName := ContactMioID, "Mio"
	if c := d.Contact(ContactMioID); c != nil {
		reqName = c.Name
	}
	worktree := defaultTaskWorktree(id)
	branch := defaultTaskBranch(id)
	t := &Task{
		ID:           id,
		Title:        title,
		Status:       TaskQueued,
		Round:        1,
		OwnerID:      ownerID,
		Owner:        contact.Name,
		RequesterID:  reqID,
		Requester:    reqName,
		SessionID:    sess.ID,
		SessionLabel: label,
		RelatedLabel: label,
		SessionIcon:  taskIconForSession(sess),
		Time:         "刚刚",
		Worktree:     worktree,
	}
	rec := &TaskExecutionRecord{
		ID:        newExecutionID(id, 1),
		Round:     1,
		ContactID: ownerID,
		SessionID: sess.ID,
		Worktree:  worktree,
		Branch:    branch,
		State:     ExecutionQueued,
	}
	t.Flow = &TaskFlowState{
		Version:    TaskFlowVersion,
		Executions: []*TaskExecutionRecord{rec},
	}
	appendTaskEvent(t, "owner", "站长", "创建任务："+title, EventViewBoth)
	d.Tasks = append(d.Tasks, t)
	d.bump()
	return t
}

// StartTask 把排队中的任务开始执行（进入进行中）；已在进行中时幂等返回 true。
// 其他状态或暂停中返回 false，不修改状态。
func (d *Demo) StartTask(taskID string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Status == TaskDoing {
		return true
	}
	if t.Status != TaskQueued {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		rec = executionFromTask(t, t.Round)
		flow.Executions = append(flow.Executions, rec)
		flow.sortExecutions()
	}
	if rec.State == ExecutionQueued || rec.State == "" {
		rec.State = ExecutionRunning
	}
	if rec.StartedAt == "" {
		rec.StartedAt = "刚刚"
	}
	appendStepLocked(rec, "", "start", fmt.Sprintf("第 %d 轮开始执行", t.Round))
	t.Status = TaskDoing
	appendTaskEvent(t, "owner", "站长", fmt.Sprintf("开始执行第 %d 轮", t.Round), EventViewBoth)
	d.bump()
	return true
}

// ReopenTask 重新打开已完成任务：保留旧轮已验收记录，开启下一轮排队并沿用同一执行会话。
// 只有已完成状态允许重新打开；重复提交同一重新打开请求不产生二次变更。
func (d *Demo) ReopenTask(taskID, reason string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	reason = strings.TrimSpace(reason)
	if t.Flow != nil && t.Status == TaskQueued &&
		t.Flow.ReopenFrom > 0 && t.Round == t.Flow.ReopenFrom+1 &&
		t.Flow.ReopenReason == reason {
		if rec := t.Flow.execution(t.Round); rec != nil && rec.State == ExecutionQueued {
			return true
		}
	}
	if t.Status != TaskDone {
		return false
	}
	flow := ensureTaskFlow(t)
	oldRound := t.Round
	old := flow.execution(oldRound)
	if old == nil {
		old = executionFromTask(t, oldRound)
		flow.Executions = append(flow.Executions, old)
	}
	// 旧轮保持已验收状态与该轮证据；清掉当前任务的结案标记，准备下一轮。
	flow.AcceptedAt = ""
	flow.AcceptedBy = ""
	flow.AcceptanceNote = ""

	newRound := oldRound + 1
	t.Round = newRound
	contactID := old.ContactID
	if contactID == "" {
		contactID = t.OwnerID
	}
	sessionID := old.SessionID
	if sessionID == "" {
		sessionID = t.SessionID
	}
	worktree := old.Worktree
	if worktree == "" {
		worktree = t.Worktree
	}
	if worktree == "" {
		worktree = defaultTaskWorktree(t.ID)
	}
	branch := old.Branch
	if branch == "" {
		branch = defaultTaskBranch(t.ID)
	}
	if t.SessionID == "" {
		t.SessionID = sessionID
	}
	if t.Worktree == "" {
		t.Worktree = worktree
	}
	newRec := &TaskExecutionRecord{
		ID:        newExecutionID(t.ID, newRound),
		Round:     newRound,
		ContactID: contactID,
		SessionID: sessionID,
		Worktree:  worktree,
		Branch:    branch,
		State:     ExecutionQueued,
	}
	stepText := "重新打开任务"
	if reason != "" {
		stepText += "：" + reason
	}
	appendStepLocked(newRec, "", "reopen", stepText)
	flow.Executions = append(flow.Executions, newRec)
	flow.sortExecutions()
	flow.ReopenFrom = oldRound
	flow.ReopenReason = reason
	flow.ReopenedAt = "刚刚"

	t.Checks = nil
	t.ChecksOK = false
	t.Files = nil
	t.ReviewOK = false
	t.ReviewLine = ""
	resetTaskCriteriaForNewRound(t)
	t.Status = TaskQueued
	eventText := "重新打开任务"
	if reason != "" {
		eventText += "：" + reason
	}
	appendTaskEvent(t, "owner", "站长", eventText, EventViewBoth)
	d.bump()
	return true
}

// ReopenTaskRound 按期望轮次重新打开已完成任务；过期轮次不改变当前任务。
func (d *Demo) ReopenTaskRound(taskID string, fromRound int, reason string) bool {
	t := d.Task(taskID)
	if t == nil || fromRound < 1 {
		return false
	}
	reason = strings.TrimSpace(reason)
	if t.Flow != nil && t.Flow.ReopenFrom == fromRound && t.Flow.ReopenReason == reason &&
		t.Round == fromRound+1 && t.Status == TaskQueued {
		if rec := t.Flow.execution(t.Round); rec != nil && rec.State == ExecutionQueued {
			return true
		}
	}
	if t.Round != fromRound {
		return false
	}
	return d.ReopenTask(taskID, reason)
}

// ---------------------------------------------------------------------------
// 录入与编辑：标题与验收标准（供任务编辑入口复用）
// ---------------------------------------------------------------------------

// SetTaskTitle 设置任务标题；空标题或已取消任务返回 false，相同标题幂等返回 true。
func (d *Demo) SetTaskTitle(taskID, title string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	title = strings.TrimSpace(title)
	if title == "" || t.Status == TaskCancelled {
		return false
	}
	if t.Title == title {
		return true
	}
	t.Title = title
	d.bump()
	return true
}

// AddTaskCriterion 追加一条验收标准；重复文本幂等，不新增重复条目。
func (d *Demo) AddTaskCriterion(taskID, text string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" || t.Status == TaskDone || t.Status == TaskCancelled {
		return false
	}
	for _, c := range t.Criteria {
		if c.Text == text {
			return true
		}
	}
	t.Criteria = append(t.Criteria, Criterion{Text: text})
	d.bump()
	return true
}

// EditTaskCriterion 修改指定验收标准的文本；同文幂等且保留勾选状态，
// 改为新标准时清除已勾选并拒绝与清单中其他标准重复，需重新确认后才可验收。
func (d *Demo) EditTaskCriterion(taskID string, index int, text string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" || t.Status == TaskDone || t.Status == TaskCancelled {
		return false
	}
	if index < 0 || index >= len(t.Criteria) {
		return false
	}
	if t.Criteria[index].Text == text {
		return true
	}
	for i, c := range t.Criteria {
		if i != index && c.Text == text {
			return false
		}
	}
	t.Criteria[index].Text = text
	t.Criteria[index].Done = false
	d.bump()
	return true
}

// RemoveTaskCriterion 删除指定验收标准；索引越界或终态返回 false。
func (d *Demo) RemoveTaskCriterion(taskID string, index int) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Status == TaskDone || t.Status == TaskCancelled {
		return false
	}
	if index < 0 || index >= len(t.Criteria) {
		return false
	}
	t.Criteria = append(t.Criteria[:index], t.Criteria[index+1:]...)
	d.bump()
	return true
}

// ---------------------------------------------------------------------------
// 暴露的写接口：执行记录、检查、文件、提交、提交审查与模拟执行
// ---------------------------------------------------------------------------

// RecordExecutionStep 为当前轮追加一条模拟执行步骤；stepID 非空时按编号幂等。
func (d *Demo) RecordExecutionStep(taskID, stepID, text string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" || t.Status != TaskDoing {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	changed, ok := appendStepLocked(rec, stepID, "note", text)
	if !ok {
		return false
	}
	if changed {
		d.bump()
	}
	return true
}

// RecordTaskCheck 记录当前轮的一项自动检查；同名同结果幂等，不重复追加。
func (d *Demo) RecordTaskCheck(taskID, name, result string, ok bool) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	name = strings.TrimSpace(name)
	if name == "" || t.Status != TaskDoing {
		return false
	}
	result = strings.TrimSpace(result)
	if result == "" {
		if ok {
			result = "通过"
		} else {
			result = "未通过"
		}
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	if recordCheckLocked(t, rec, name, result, ok) {
		d.bump()
	}
	return true
}

// RecordTaskFile 记录当前轮的一个改动文件；同路径同增减幂等。
func (d *Demo) RecordTaskFile(taskID, path string, add, del int) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" || add < 0 || del < 0 || t.Status != TaskDoing {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	if recordFileLocked(t, rec, path, add, del) {
		d.bump()
	}
	return true
}

// RecordTaskCommit 记录当前轮的一次模拟提交；提交编号在任务内唯一，重复同内容幂等。
func (d *Demo) RecordTaskCommit(taskID, commitID, message string, files []string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	commitID = strings.TrimSpace(commitID)
	if commitID == "" || t.Status != TaskDoing {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	files = normalizeCommitFiles(files)
	if len(files) == 0 {
		for _, f := range rec.Files {
			if f != nil && f.Path != "" {
				files = append(files, f.Path)
			}
		}
	}
	changed, ok := recordCommitLocked(t, rec, commitID, message, files)
	if !ok {
		return false
	}
	if changed {
		d.bump()
	}
	return true
}

// SubmitTaskExecution 提交当前轮执行结果并进入待审查；重复提交相同摘要幂等。
func (d *Demo) SubmitTaskExecution(taskID, summary string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	summary = strings.TrimSpace(summary)
	if t.Flow == nil {
		if t.Status != TaskDoing {
			return false
		}
	} else {
		rec := t.Flow.execution(roundAtLeastOne(t.Round))
		if rec != nil && rec.SubmittedAt != "" {
			if t.Status == TaskPaused || t.Status == TaskCancelled || t.Status == TaskQueued {
				return false
			}
			if summary != "" && summary != rec.Summary {
				return false
			}
			return true
		}
		if t.Status != TaskDoing {
			return false
		}
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	if submitExecutionLocked(t, rec, summary) {
		d.bump()
		return true
	}
	return false
}

// SubmitTaskRound 按期望轮次提交当前轮执行结果；过期轮次返回 false 且不改变当前轮，
// 对已经提交过的旧轮重复同一摘要提交时幂等返回 true。
func (d *Demo) SubmitTaskRound(taskID string, round int, summary string) bool {
	t := d.Task(taskID)
	if t == nil || round < 1 {
		return false
	}
	current := roundAtLeastOne(t.Round)
	if round != current {
		if round < current && t.Flow != nil {
			if old := t.Flow.execution(round); old != nil && old.SubmittedAt != "" &&
				old.Summary == normalizeSubmitSummary(summary, round) {
				return true
			}
		}
		return false
	}
	return d.SubmitTaskExecution(taskID, summary)
}

// SimulateTaskExecution 为当前轮生成一段确定性的本地模拟执行：执行步骤、检查、
// 改动文件、提交，并提交进入待审查。只在进行中生效，排队/暂停/取消不推进；
// 重复调用不追加第二份记录。
func (d *Demo) SimulateTaskExecution(taskID string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	switch t.Status {
	case TaskQueued, TaskPaused, TaskCancelled:
		return false
	case TaskReviewing, TaskAwaitingAcceptance, TaskDone:
		rec := executionForRead(t)
		return rec != nil && rec.SubmittedAt != ""
	}
	if t.Status != TaskDoing {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	if rec.SubmittedAt != "" {
		return true
	}
	// #143：执行前经过用量账本的模型与预算准入，被暂停时真正阻止本次执行。
	if _, decision := d.RecordTaskExecutionUsage(t.ID); !decision.Allowed {
		return false
	}
	num := taskNumber(t.ID)
	commitSeq := 1
	commitID := ""
	for {
		candidate := fmt.Sprintf("sim-%s-r%d-%d", num, t.Round, commitSeq)
		if flow.findCommit(candidate) == nil {
			commitID = candidate
			break
		}
		commitSeq++
	}
	files := []string{
		fmt.Sprintf("apps/desktop/sim/task-%s.go", num),
		fmt.Sprintf("apps/desktop/docs/sim-task-%s.md", num),
	}
	sessionLabel := rec.SessionID
	if sessionLabel == "" {
		sessionLabel = t.SessionID
	}
	if sessionLabel == "" {
		sessionLabel = "默认"
	}
	steps := []struct {
		id   string
		text string
	}{
		{fmt.Sprintf("sim-r%d-1", t.Round), fmt.Sprintf("第 %d 轮模拟执行开始 · 会话 %s", t.Round, sessionLabel)},
		{fmt.Sprintf("sim-r%d-2", t.Round), "核对任务范围与验收标准"},
		{fmt.Sprintf("sim-r%d-3", t.Round), "写入本轮模拟改动并登记文件"},
		{fmt.Sprintf("sim-r%d-4", t.Round), "运行自动检查并记录结果"},
		{fmt.Sprintf("sim-r%d-5", t.Round), fmt.Sprintf("生成模拟提交 %s", commitID)},
	}
	for _, step := range steps {
		appendStepLocked(rec, step.id, "note", step.text)
	}
	recordCheckLocked(t, rec, "typecheck", "通过 · 模拟 1.2s", true)
	recordCheckLocked(t, rec, "guard.mjs all", "0 告警", true)
	recordCheckLocked(t, rec, "go vet", "通过 · 模拟", true)
	recordFileLocked(t, rec, files[0], 42, 6)
	recordFileLocked(t, rec, files[1], 18, 0)
	recordCommitLocked(t, rec, commitID, fmt.Sprintf("第 %d 轮模拟改动：%s", t.Round, t.Title), files)
	summary := fmt.Sprintf("第 %d 轮模拟执行完成，提交 %s", t.Round, commitID)
	submitExecutionLocked(t, rec, summary)
	d.bump()
	return true
}

func executionForRead(t *Task) *TaskExecutionRecord {
	if t == nil {
		return nil
	}
	round := roundAtLeastOne(t.Round)
	if t.Flow != nil {
		if rec := t.Flow.execution(round); rec != nil {
			return rec
		}
	}
	return executionFromTask(t, round)
}

// taskProjectID 返回任务所属项目 Bot 的编号；Mio 或无法归属时返回空串。
func (d *Demo) taskProjectID(t *Task) string {
	if d == nil || t == nil {
		return ""
	}
	projectOf := func(contactID string) string {
		if contactID == "" {
			return ""
		}
		c := d.Contact(contactID)
		if c != nil && c.Kind == ContactKindBot && c.Profile != nil {
			return c.ID
		}
		return ""
	}
	if id := projectOf(t.OwnerID); id != "" {
		return id
	}
	if s := d.Session(t.SessionID); s != nil {
		if id := projectOf(s.ContactID); id != "" {
			return id
		}
	}
	if t.Flow != nil {
		if rec := t.Flow.execution(roundAtLeastOne(t.Round)); rec != nil {
			if id := projectOf(rec.ContactID); id != "" {
				return id
			}
		}
	}
	return ""
}

// reviewIdentity 返回任务审查事件与审查记录使用的身份：
// 所属项目优先选该项目未归档的独立审查会话；没有可用会话时使用该项目独立的
// 模拟审查身份，绝不借用其他项目的固定会话（如 RoamBlocks 的 SessionReview）。
func (d *Demo) reviewIdentity(t *Task) (authorID, author, reviewerID, reviewer string) {
	d.initProjectModel()
	projectID := d.taskProjectID(t)
	if projectID != "" {
		project := d.Contact(projectID)
		authorID, author = projectID, projectID
		if project != nil && strings.TrimSpace(project.Name) != "" {
			author = project.Name
		}
		if !d.ProjectArchived(projectID) {
			for _, s := range d.ActiveSessionsByRole(projectID, RoleReviewer) {
				if s == nil || s.Archived || sessionProjectArchived(d, s) {
					continue
				}
				label := strings.TrimSpace(s.RoleLabel)
				if label == "" {
					label = SessionRoleDisplay(RoleReviewer)
				}
				return authorID, author, s.ID, label
			}
		}
		return authorID, author, "sim-review-" + projectID, "独立审查 · " + author
	}
	authorID, author = taskOwnerAuthor(t)
	if strings.TrimSpace(author) == "" {
		author = authorID
	}
	return authorID, author, "sim-review-local", "独立审查"
}

// ReviewTask 记录指定轮次的独立审查结论。轮次必须是当前轮；通过进入待验收，
// 退回自动开启同一执行会话的下一轮返工。过期轮次或冲突结论不修改状态，
// 相同轮次相同结论重复提交幂等。
func (d *Demo) ReviewTask(taskID string, round int, passed bool, note string) bool {
	t := d.Task(taskID)
	if t == nil || round < 1 {
		return false
	}
	note = strings.TrimSpace(note)
	if t.Flow == nil {
		if round != roundAtLeastOne(t.Round) || t.Status != TaskReviewing {
			return false
		}
	} else {
		if round > t.Round {
			return false
		}
		if round < t.Round {
			old := t.Flow.execution(round)
			if old == nil || old.Review == nil {
				return false
			}
			if old.Review.Passed == passed && old.Review.Note == note {
				return true
			}
			return false
		}
		if rec := t.Flow.execution(round); rec != nil && rec.Review != nil {
			if rec.Review.Passed == passed && rec.Review.Note == note {
				return true
			}
			return false
		}
		if t.Status != TaskReviewing {
			return false
		}
	}
	flow := ensureTaskFlow(t)
	if round > t.Round {
		return false
	}
	if round < t.Round {
		old := flow.execution(round)
		if old == nil || old.Review == nil {
			return false
		}
		if old.Review.Passed == passed && old.Review.Note == note {
			return true
		}
		return false
	}
	rec := flow.execution(t.Round)
	if rec == nil {
		return false
	}
	if rec.Review != nil {
		if rec.Review.Passed == passed && rec.Review.Note == note {
			return true
		}
		return false
	}
	if t.Status != TaskReviewing {
		return false
	}
	authorID, author, reviewerID, reviewer := d.reviewIdentity(t)
	// #143：审查同样计入任务预算与逐轮用量，准入被拒时不改变任务状态。
	if _, decision := d.RecordTaskReviewUsage(t.ID, round, passed, reviewerID); !decision.Allowed {
		return false
	}
	rec.Review = &TaskReview{
		Round:      round,
		ReviewerID: reviewerID,
		Reviewer:   reviewer,
		Passed:     passed,
		Note:       note,
		Time:       "刚刚",
	}
	if passed {
		rec.State = ExecutionReviewPassed
		t.ReviewOK = true
		if note != "" {
			t.ReviewLine = "独立审查通过：" + note
		} else {
			t.ReviewLine = "独立审查通过"
		}
		t.Status = TaskAwaitingAcceptance
		text := fmt.Sprintf("第 %d 轮独立审查通过", round)
		if note != "" {
			text += "：" + note
		}
		appendTaskEvent(t, authorID, author, text, EventViewBoth)
		d.bump()
		return true
	}
	rec.State = ExecutionReviewFailed
	rec.ReturnReason = note
	rec.ReturnedBy = reviewer
	rec.ReturnedAt = "刚刚"
	t.ReviewOK = false
	reason := note
	if reason == "" {
		reason = "需补证"
		t.ReviewLine = "独立审查退回"
	} else {
		t.ReviewLine = "独立审查退回：" + reason
	}
	appendTaskEvent(t, authorID, author,
		fmt.Sprintf("第 %d 轮独立审查退回：%s", round, reason), EventViewBoth)
	startReworkLocked(t, reason, "独立审查", ExecutionReviewFailed, true)
	d.bump()
	return true
}

// ReturnTaskRound 按期望轮次退回修改，开启同一执行会话的下一轮返工。
// fromRound 小于当前轮且旧轮记录的就是同一次退回时幂等返回 true；其他过期轮次返回 false。
func (d *Demo) ReturnTaskRound(taskID string, fromRound int, reason string) bool {
	t := d.Task(taskID)
	if t == nil || fromRound < 1 || fromRound > t.Round {
		return false
	}
	reason = strings.TrimSpace(reason)
	if fromRound < t.Round {
		if t.Flow == nil {
			return false
		}
		old := t.Flow.execution(fromRound)
		if old != nil && old.State == ExecutionReturned && old.ReturnReason == reason {
			return true
		}
		return false
	}
	switch t.Status {
	case TaskDoing, TaskReviewing, TaskAwaitingAcceptance:
	default:
		return false
	}
	ensureTaskFlow(t)
	text := "退回修改"
	if reason != "" {
		text += "：" + reason
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	startReworkLocked(t, reason, "站长", ExecutionReturned, false)
	d.bump()
	return true
}

// acceptTaskFlow 按验收条件结案；重复结案幂等，未满足条件返回 false 且不修改状态。
func (d *Demo) acceptTaskFlow(t *Task, note string) bool {
	if t == nil {
		return false
	}
	if t.Status == TaskDone {
		return true
	}
	if t.Status == TaskCancelled {
		return false
	}
	state := d.TaskAcceptance(t.ID)
	if !state.Ready {
		return false
	}
	flow := ensureTaskFlow(t)
	rec := flow.execution(t.Round)
	note = strings.TrimSpace(note)
	t.Status = TaskDone
	for i := range t.Criteria {
		t.Criteria[i].Done = true
	}
	if rec != nil {
		rec.State = ExecutionAccepted
		rec.EndedAt = "刚刚"
		rec.AcceptedAt = "刚刚"
		rec.AcceptedBy = "站长"
		rec.AcceptanceNote = note
	}
	flow.AcceptedAt = "刚刚"
	flow.AcceptedBy = "站长"
	flow.AcceptanceNote = note
	text := "验收结案"
	if note != "" {
		text += "：" + note
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}

// AcceptTaskRound 按期望轮次验收结案；过期轮次不改变当前任务，
// 对旧轮重复同一备注的验收事件幂等返回 true。
func (d *Demo) AcceptTaskRound(taskID string, round int, note string) bool {
	t := d.Task(taskID)
	if t == nil || round < 1 {
		return false
	}
	note = strings.TrimSpace(note)
	current := roundAtLeastOne(t.Round)
	if round != current {
		if round < current && t.Flow != nil {
			if old := t.Flow.execution(round); old != nil && old.State == ExecutionAccepted && old.AcceptanceNote == note {
				return true
			}
		}
		return false
	}
	return d.AcceptTask(taskID, note)
}

// ---------------------------------------------------------------------------
// 暂停、恢复与取消
// ---------------------------------------------------------------------------

func resumableTaskStatus(status string) bool {
	switch status {
	case TaskQueued, TaskDoing, TaskReviewing, TaskAwaitingAcceptance:
		return true
	}
	return false
}

// PauseTask 暂停非终态任务并保留原状态；重复暂停幂等。暂停后执行、审查与验收不推进。
func (d *Demo) PauseTask(taskID, reason string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	reason = strings.TrimSpace(reason)
	if t.Status == TaskPaused {
		return true
	}
	if t.Status == TaskDone || t.Status == TaskCancelled || !resumableTaskStatus(t.Status) {
		return false
	}
	flow := ensureTaskFlow(t)
	flow.PausedFrom = t.Status
	flow.PauseReason = reason
	rec := flow.execution(t.Round)
	if rec != nil {
		text := "暂停任务"
		if reason != "" {
			text += "：" + reason
		}
		appendStepLocked(rec, "", "pause", text)
	}
	t.Status = TaskPaused
	text := "暂停任务"
	if reason != "" {
		text += "：" + reason
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}

// ResumeTask 恢复暂停中的任务到暂停前的状态；已处于活动状态时幂等返回 true。
func (d *Demo) ResumeTask(taskID string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Status == TaskPaused {
		flow := ensureTaskFlow(t)
		prev := flow.PausedFrom
		if !resumableTaskStatus(prev) {
			prev = TaskDoing
		}
		flow.PausedFrom = ""
		flow.PauseReason = ""
		t.Status = prev
		if rec := flow.execution(t.Round); rec != nil {
			appendStepLocked(rec, "", "resume", "恢复执行 · 继续"+prev)
		}
		appendTaskEvent(t, "owner", "站长", "恢复任务 · 继续"+prev, EventViewBoth)
		d.bump()
		return true
	}
	if resumableTaskStatus(t.Status) {
		return true
	}
	return false
}

// CancelTask 取消任务为终态并保留现场记录；重复取消幂等，已完成任务不允许取消。
func (d *Demo) CancelTask(taskID, reason string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	reason = strings.TrimSpace(reason)
	if t.Status == TaskCancelled {
		return true
	}
	if t.Status == TaskDone {
		return false
	}
	flow := ensureTaskFlow(t)
	flow.PausedFrom = ""
	flow.PauseReason = ""
	flow.CancelReason = reason
	flow.CancelledAt = "刚刚"
	rec := flow.execution(t.Round)
	if rec != nil {
		rec.State = ExecutionCancelled
		rec.EndedAt = "刚刚"
		text := "取消任务"
		if reason != "" {
			text += "：" + reason
		}
		appendStepLocked(rec, "", "cancel", text)
	}
	t.Status = TaskCancelled
	text := "取消任务"
	if reason != "" {
		text += "：" + reason
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}
