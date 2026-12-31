package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func tfCreate(t *testing.T, d *Demo, title, ownerID, sessionID string) *Task {
	t.Helper()
	task := d.CreateTaskFlow(title, ownerID, sessionID)
	if task == nil {
		t.Fatalf("CreateTaskFlow(%q, %q, %q) returned nil", title, ownerID, sessionID)
	}
	return task
}

func tfStartSimulate(t *testing.T, d *Demo, id string) {
	t.Helper()
	if !d.StartTask(id) {
		t.Fatalf("StartTask(%s) failed", id)
	}
	if !d.SimulateTaskExecution(id) {
		t.Fatalf("SimulateTaskExecution(%s) failed", id)
	}
}

func tfEventCount(t *Task) int {
	if t == nil {
		return 0
	}
	return len(t.Timeline)
}

// TestTaskFlowCreateAndStart covers 新建默认排队与显式开始执行。
func TestTaskFlowCreateAndStart(t *testing.T) {
	d := newDemo()
	// 旧任务仍不带新流程字段，读取不改变旧任务。
	if d.Task("#12").Flow != nil {
		t.Fatal("seeded #12 should keep legacy Flow nil")
	}
	_ = d.ExecutionRecords("#12")
	_ = d.TaskAcceptance("#12")
	if d.Task("#12").Flow != nil {
		t.Fatal("read helpers must not adopt legacy task")
	}

	task := tfCreate(t, d, "  新流程任务  ", ContactBotID, SessionCoord)
	if task.Status != TaskQueued {
		t.Fatalf("new task status = %q, want %q", task.Status, TaskQueued)
	}
	if task.ID != "#22" || task.Title != "新流程任务" || task.Round != 1 {
		t.Fatalf("unexpected task: %+v", task)
	}
	if task.OwnerID != ContactBotID || task.Owner != "RoamBlocks 工程 Bot" || task.SessionID != SessionCoord || task.SessionLabel != "统筹" || task.SessionIcon != "git-branch" {
		t.Fatalf("unexpected task association: %+v", task)
	}
	if task.Flow == nil || task.Flow.Version != TaskFlowVersion {
		t.Fatalf("missing flow: %+v", task.Flow)
	}
	rec := d.CurrentExecution(task.ID)
	if rec == nil || rec.State != ExecutionQueued || rec.Round != 1 || rec.SessionID != SessionCoord || rec.ContactID != ContactBotID {
		t.Fatalf("unexpected queued execution: %+v", rec)
	}
	if rec.StartedAt != "" {
		t.Fatalf("queued task must not have StartedAt before execution: %q", rec.StartedAt)
	}
	if d.RunningCount(ContactBotID) != 2 {
		t.Fatalf("queued task counted as running: %d", d.RunningCount(ContactBotID))
	}
	if len(d.TaskEvents(task.ID, EventViewRound)) != 1 {
		t.Fatalf("creation timeline = %+v", d.TaskEvents(task.ID, EventViewRound))
	}

	// 排队时不能直接模拟执行、提交、审查、退回或验收。
	rev := d.Revision()
	if d.SimulateTaskExecution(task.ID) || d.SubmitTaskExecution(task.ID, "提前提交") ||
		d.ReviewTask(task.ID, 1, true, "") || d.ReturnTask(task.ID, "提前退回") ||
		d.AcceptTask(task.ID, "") || d.RecordExecutionStep(task.ID, "s1", "提前记录") ||
		d.RecordTaskCheck(task.ID, "go test", "通过", true) || d.RecordTaskFile(task.ID, "a.go", 1, 0) ||
		d.RecordTaskCommit(task.ID, "c1", "提前提交", nil) {
		t.Fatal("queued task should not advance without StartTask")
	}
	if d.Revision() != rev {
		t.Fatal("rejected queued actions changed revision")
	}

	// 开始执行：排队→进行中，重复开始幂等。
	if !d.StartTask(task.ID) {
		t.Fatal("StartTask failed")
	}
	if task.Status != TaskDoing || d.RunningCount(ContactBotID) != 3 {
		t.Fatalf("after start status=%q running=%d", task.Status, d.RunningCount(ContactBotID))
	}
	rec = d.CurrentExecution(task.ID)
	if rec == nil || rec.State != ExecutionRunning || len(rec.Steps) == 0 || rec.StartedAt != "刚刚" {
		t.Fatalf("after start execution=%+v", rec)
	}
	rev = d.Revision()
	events := tfEventCount(task)
	if !d.StartTask(task.ID) || d.Revision() != rev || tfEventCount(task) != events {
		t.Fatal("duplicate StartTask should be idempotent")
	}
	if d.StartTask("#999") {
		t.Fatal("StartTask unknown should fail")
	}

	// 关联校验：未知联系人、未知会话或归属不符都拒绝。
	if d.CreateTaskFlow("   ", ContactMioID, SessionMioMain) != nil {
		t.Fatal("empty title should return nil")
	}
	if d.CreateTaskFlow("x", "missing", SessionMioMain) != nil || d.CreateTaskFlow("x", ContactBotID, "missing") != nil ||
		d.CreateTaskFlow("x", ContactMioID, SessionCoord) != nil {
		t.Fatal("invalid contact/session association should fail")
	}
	// 负责人为空时从会话归属推导。
	if auto := d.CreateTaskFlow("自动归属", "", SessionDev); auto == nil || auto.OwnerID != ContactBotID || auto.SessionID != SessionDev || auto.Status != TaskQueued {
		t.Fatalf("auto owner/session = %+v", auto)
	}
	if auto := d.CreateTaskFlow("默认归属", "", ""); auto == nil || auto.OwnerID != ContactMioID || auto.SessionID != SessionMioMain || auto.SessionIcon != "message-square" {
		t.Fatalf("default owner/session = %+v", auto)
	}
}

// TestTaskFlowExecutionEvidenceAndLocators covers 模拟执行记录、检查/文件/提交定位与幂等。
func TestTaskFlowExecutionEvidenceAndLocators(t *testing.T) {
	d := newDemo()
	task := tfCreate(t, d, "记录与定位", ContactBotID, SessionDev)
	rev := d.Revision()
	if task.ID != "#22" || d.CurrentExecution(task.ID).Round != 1 {
		t.Fatal("unexpected task id/round")
	}
	if d.SimulateTaskExecution(task.ID) || d.Revision() != rev {
		t.Fatal("simulate must not run while queued")
	}
	if !d.StartTask(task.ID) {
		t.Fatal("start failed")
	}

	// 手工记录：stepID/检查名/路径/提交编号各自幂等，不重复追加。
	if !d.RecordExecutionStep(task.ID, "step-a", "核对范围") {
		t.Fatal("record step failed")
	}
	rev = d.Revision()
	if !d.RecordExecutionStep(task.ID, "step-a", "核对范围") || d.Revision() != rev {
		t.Fatal("duplicate step should be idempotent")
	}
	if d.RecordExecutionStep(task.ID, "step-a", "别的内容") {
		t.Fatal("conflicting step ID should fail")
	}
	if d.RecordExecutionStep(task.ID, "", "无编号步骤") == false {
		t.Fatal("auto step id failed")
	}
	if d.RecordExecutionStep(task.ID, "x", "   ") || d.RecordExecutionStep("#999", "x", "y") {
		t.Fatal("invalid step should fail")
	}

	if !d.RecordTaskCheck(task.ID, "go test", "通过 · 1.0s", true) {
		t.Fatal("record check failed")
	}
	rev = d.Revision()
	if !d.RecordTaskCheck(task.ID, "go test", "通过 · 1.0s", true) || d.Revision() != rev {
		t.Fatal("duplicate check should be idempotent")
	}
	if !d.RecordTaskCheck(task.ID, "go test", "失败 · 0.2s", false) || d.Revision() == rev {
		t.Fatal("check update should change record")
	}
	if task.ChecksOK {
		t.Fatal("failed check should clear ChecksOK")
	}
	if !d.RecordTaskFile(task.ID, "apps/desktop/flow.go", 10, 2) {
		t.Fatal("record file failed")
	}
	rev = d.Revision()
	if !d.RecordTaskFile(task.ID, "apps/desktop/flow.go", 10, 2) || d.Revision() != rev {
		t.Fatal("duplicate file should be idempotent")
	}
	if d.RecordTaskFile(task.ID, "x.go", -1, 0) || d.RecordTaskFile(task.ID, "  ", 1, 0) {
		t.Fatal("invalid file should fail")
	}
	if !d.RecordTaskCommit(task.ID, "sim-c-1", "第一轮提交", []string{"apps/desktop/flow.go"}) {
		t.Fatal("record commit failed")
	}
	rev = d.Revision()
	if !d.RecordTaskCommit(task.ID, "sim-c-1", "第一轮提交", []string{"apps/desktop/flow.go"}) || d.Revision() != rev {
		t.Fatal("duplicate commit should be idempotent")
	}
	if d.RecordTaskCommit(task.ID, "sim-c-1", "改了信息", []string{"apps/desktop/flow.go"}) {
		t.Fatal("conflicting commit should fail")
	}
	if d.RecordTaskCommit(task.ID, "", "x", nil) {
		t.Fatal("empty commit id should fail")
	}

	cr := d.FindTaskCheck(task.ID, 1, "go test")
	if cr == nil || cr.OK || cr.Round != 1 || cr.Result != "失败 · 0.2s" || cr.ID == "" {
		t.Fatalf("check locator = %+v", cr)
	}
	if d.FindTaskCheck(task.ID, 2, "go test") != nil || d.FindTaskCheck(task.ID, 1, "missing") != nil {
		t.Fatal("check locator should respect round/name")
	}
	fr := d.FindTaskFile(task.ID, 1, "apps/desktop/flow.go")
	if fr == nil || fr.Add != 10 || fr.Del != 2 || fr.Round != 1 || fr.CommitID != "sim-c-1" {
		t.Fatalf("file locator = %+v", fr)
	}
	if d.FindTaskFile(task.ID, 2, "apps/desktop/flow.go") != nil {
		t.Fatal("file locator should respect round")
	}
	cm := d.FindTaskCommit(task.ID, "sim-c-1")
	if cm == nil || cm.Round != 1 || cm.TaskID != task.ID || cm.SessionID != SessionDev ||
		cm.Branch != defaultTaskBranch(task.ID) || cm.Worktree != defaultTaskWorktree(task.ID) ||
		len(cm.Files) != 1 || cm.Files[0] != "apps/desktop/flow.go" || cm.Message != "第一轮提交" {
		t.Fatalf("commit locator = %+v", cm)
	}
	if d.FindTaskCommit(task.ID, "missing") != nil {
		t.Fatal("missing commit should be nil")
	}

	// 手工提交并进入待审查；重复提交相同摘要幂等。
	if !d.SubmitTaskExecution(task.ID, "第一轮完成") {
		t.Fatal("submit failed")
	}
	if task.Status != TaskReviewing {
		t.Fatalf("status after submit = %q", task.Status)
	}
	rev = d.Revision()
	if !d.SubmitTaskExecution(task.ID, "第一轮完成") || d.Revision() != rev {
		t.Fatal("duplicate submit should be idempotent")
	}
	if d.SubmitTaskExecution(task.ID, "不同摘要") || d.Revision() != rev {
		t.Fatal("conflicting submit should fail without change")
	}
	if len(d.ExecutionRecords(task.ID)) != 1 || d.ExecutionRecord(task.ID, 2) != nil {
		t.Fatalf("unexpected execution records: %+v", d.ExecutionRecords(task.ID))
	}

	// 完整模拟执行幂等：成功后进入待审查，重复调用不追加步骤/检查/提交。
	task2 := tfCreate(t, d, "模拟执行幂等", ContactMioID, SessionMioMain)
	if !d.StartTask(task2.ID) {
		t.Fatal("start task2 failed")
	}
	if !d.SimulateTaskExecution(task2.ID) {
		t.Fatal("simulate task2 failed")
	}
	if task2.Status != TaskReviewing || !task2.ChecksOK || len(task2.Checks) != 3 || len(task2.Files) != 2 {
		t.Fatalf("simulated task2 = %+v", task2)
	}
	simRec := d.CurrentExecution(task2.ID)
	if simRec == nil || simRec.State != ExecutionSubmitted || simRec.SubmittedAt == "" || !strings.Contains(simRec.Summary, "模拟执行完成") {
		t.Fatalf("simulated exec = %+v", simRec)
	}
	steps, checks, files := len(simRec.Steps), len(simRec.Checks), len(simRec.Files)
	commits := len(simRec.Commits)
	rev = d.Revision()
	if !d.SimulateTaskExecution(task2.ID) || d.Revision() != rev {
		t.Fatal("repeat simulate should be idempotent")
	}
	simRec = d.CurrentExecution(task2.ID)
	if len(simRec.Steps) != steps || len(simRec.Checks) != checks || len(simRec.Files) != files || len(simRec.Commits) != commits {
		t.Fatal("repeat simulate duplicated records")
	}
	if d.FindTaskCheck(task2.ID, 1, "typecheck") == nil || d.FindTaskCheck(task2.ID, 1, "guard.mjs all") == nil || d.FindTaskCheck(task2.ID, 1, "go vet") == nil {
		t.Fatal("simulated checks missing")
	}
	if d.FindTaskFile(task2.ID, 1, "apps/desktop/sim/task-23.go") == nil {
		t.Fatal("simulated file missing")
	}
	if d.FindTaskCommit(task2.ID, "sim-23-r1-1") == nil {
		t.Fatal("simulated commit missing")
	}
}

// TestTaskFlowReviewAcceptanceAndConditions covers 验收条件、审查状态与幂等。
func TestTaskFlowReviewAcceptanceAndConditions(t *testing.T) {
	d := newDemo()
	task := tfCreate(t, d, "有条件验收", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(task.ID, "行为测试通过") || !d.AddTaskCriterion(task.ID, "文档已更新") {
		t.Fatal("add criteria failed")
	}
	rev := d.Revision()
	if !d.AddTaskCriterion(task.ID, "行为测试通过") || d.Revision() != rev {
		t.Fatal("duplicate criterion should be idempotent")
	}

	if !d.StartTask(task.ID) {
		t.Fatal("start failed")
	}
	// 没有检查、没有提交、没有审查与未勾选标准时不能验收。
	st := d.TaskAcceptance(task.ID)
	if st.Ready || len(st.Blockers) < 4 {
		t.Fatalf("acceptance should be blocked: %+v", st)
	}
	if d.AcceptTask(task.ID, "提前验收") || task.Status != TaskDoing {
		t.Fatal("doing task should not accept")
	}
	// 记录失败检查，提交并审查通过后仍因检查失败与标准未勾选被阻止。
	if !d.RecordTaskCheck(task.ID, "go test", "失败", false) {
		t.Fatal("record fail check failed")
	}
	if !d.RecordTaskFile(task.ID, "apps/desktop/flow.go", 12, 1) {
		t.Fatal("record file failed")
	}
	if !d.RecordTaskCommit(task.ID, "c-r1", "第一轮", []string{"apps/desktop/flow.go"}) {
		t.Fatal("record commit failed")
	}
	if !d.SubmitTaskExecution(task.ID, "提交审查") || task.Status != TaskReviewing {
		t.Fatal("submit failed")
	}
	if !d.ReviewTask(task.ID, 1, true, "审查通过") {
		t.Fatal("review pass failed")
	}
	if task.Status != TaskAwaitingAcceptance || !task.ReviewOK || task.ReviewLine != "独立审查通过：审查通过" {
		t.Fatalf("after review pass task=%+v", task)
	}
	// 重复通过幂等；冲突结论不改状态。
	rev = d.Revision()
	events := tfEventCount(task)
	if !d.ReviewTask(task.ID, 1, true, "审查通过") || d.Revision() != rev || tfEventCount(task) != events {
		t.Fatal("duplicate review pass should be idempotent")
	}
	if d.ReviewTask(task.ID, 1, false, "审查通过") || task.Status != TaskAwaitingAcceptance || d.Revision() != rev {
		t.Fatal("conflicting review verdict should fail without change")
	}
	st = d.TaskAcceptance(task.ID)
	if st.Ready {
		t.Fatalf("criteria/checks should block acceptance: %+v", st)
	}
	if len(st.Conditions) != 4 {
		t.Fatalf("conditions = %+v", st.Conditions)
	}
	foundChecks, foundCriteria := false, false
	for _, c := range st.Conditions {
		if c.Key == "checks" && !c.OK {
			foundChecks = true
		}
		if c.Key == "criteria" && !c.OK {
			foundCriteria = true
		}
	}
	if !foundChecks || !foundCriteria {
		t.Fatalf("missing blockers: %+v", st.Conditions)
	}
	if d.AcceptTask(task.ID, "条件未满足") || task.Status != TaskAwaitingAcceptance {
		t.Fatal("accept should fail while conditions unmet")
	}
	// 检查失败时不能验收：退回后第二轮重新记录通过检查，勾选标准后结案。
	if !d.ToggleCriterion(task.ID, 0) || !d.SetCriterion(task.ID, 1, true) {
		t.Fatal("criteria toggle failed")
	}
	if d.TaskAcceptance(task.ID).Ready || d.AcceptTask(task.ID, "检查失败验收") {
		t.Fatal("failed check must block acceptance")
	}
	if !d.ReturnTask(task.ID, "检查未通过") || task.Round != 2 || task.Status != TaskDoing {
		t.Fatalf("return after failed check = round %d status %q", task.Round, task.Status)
	}
	if len(task.Checks) != 0 || len(task.Files) != 0 || task.ChecksOK {
		t.Fatal("new round should start clean")
	}
	for i, c := range task.Criteria {
		if c.Done {
			t.Fatalf("criterion %d should be unchecked after rework: %+v", i, task.Criteria)
		}
	}
	if !d.RecordTaskCheck(task.ID, "go test", "通过", true) || !task.ChecksOK || len(task.Checks) != 1 {
		t.Fatalf("check update failed: %+v checksOK=%v", task.Checks, task.ChecksOK)
	}
	if !d.SubmitTaskExecution(task.ID, "第二轮提交") || !d.ReviewTask(task.ID, 2, true, "复审通过") {
		t.Fatal("second round submit/review failed")
	}
	st = d.TaskAcceptance(task.ID)
	if st.Ready {
		t.Fatalf("rework round must re-confirm criteria before accept: %+v", st)
	}
	if !d.ToggleCriterion(task.ID, 0) || !d.SetCriterion(task.ID, 1, true) {
		t.Fatal("re-confirm criteria failed")
	}
	st = d.TaskAcceptance(task.ID)
	if !st.Ready {
		t.Fatalf("acceptance should be ready: %+v", st)
	}
	if !d.AcceptTask(task.ID, "验收通过") || task.Status != TaskDone {
		t.Fatal("accept failed")
	}
	if task.Flow == nil || task.Flow.AcceptedAt == "" || task.Flow.AcceptanceNote != "验收通过" {
		t.Fatalf("acceptance metadata = %+v", task.Flow)
	}
	rec := d.CurrentExecution(task.ID)
	if rec == nil || rec.State != ExecutionAccepted || rec.AcceptedBy != "站长" || rec.AcceptedAt == "" || rec.AcceptanceNote != "验收通过" {
		t.Fatalf("accepted execution = %+v", rec)
	}
	// 结案幂等；终态不修改标准，也不产生新的验收事件。
	rev = d.Revision()
	events = tfEventCount(task)
	if !d.AcceptTask(task.ID, "重复验收") || d.Revision() != rev || tfEventCount(task) != events {
		t.Fatal("duplicate accept should be idempotent")
	}
	if !d.AcceptTaskRound(task.ID, 2, "验收通过") || d.Revision() != rev || tfEventCount(task) != events {
		t.Fatal("duplicate AcceptTaskRound should be idempotent")
	}
	if d.AcceptTaskRound(task.ID, 1, "第一轮未验收") || d.AcceptTaskRound(task.ID, 3, "未来") || d.Revision() != rev {
		t.Fatal("stale AcceptTaskRound should fail without change")
	}
	if d.ToggleCriterion(task.ID, 0) || d.SetCriterion(task.ID, 0, false) {
		t.Fatal("done task criteria should be locked")
	}
	if d.TaskAcceptance(task.ID).Ready {
		t.Fatal("done task should not report acceptance ready")
	}
}

// TestTaskFlowPauseResumeAndCancel covers 暂停不推进、恢复原状态与取消终态。
func TestTaskFlowPauseResumeAndCancel(t *testing.T) {
	d := newDemo()

	// 排队中暂停→恢复回排队中。
	queued := tfCreate(t, d, "排队暂停", ContactMioID, SessionMioMain)
	if !d.PauseTask(queued.ID, "先等一下") || queued.Status != TaskPaused {
		t.Fatal("pause queued failed")
	}
	if d.StartTask(queued.ID) || d.SimulateTaskExecution(queued.ID) || d.RecordTaskCheck(queued.ID, "x", "通过", true) {
		t.Fatal("paused queued task should not advance")
	}
	rev := d.Revision()
	events := tfEventCount(queued)
	if !d.PauseTask(queued.ID, "再等") || d.Revision() != rev || tfEventCount(queued) != events {
		t.Fatal("duplicate pause should be idempotent")
	}
	if !d.ResumeTask(queued.ID) || queued.Status != TaskQueued {
		t.Fatalf("resume queued status = %q", queued.Status)
	}
	rev = d.Revision()
	if !d.ResumeTask(queued.ID) || d.Revision() != rev {
		t.Fatal("duplicate resume should be idempotent")
	}
	if !d.StartTask(queued.ID) || queued.Status != TaskDoing {
		t.Fatal("start after resume failed")
	}

	// 进行中暂停：所有推进被拒绝，恢复回进行中后继续。
	if !d.PauseTask(queued.ID, "暂停执行") {
		t.Fatal("pause doing failed")
	}
	rev = d.Revision()
	if d.SimulateTaskExecution(queued.ID) || d.RecordExecutionStep(queued.ID, "s", "x") ||
		d.RecordTaskFile(queued.ID, "a.go", 1, 0) || d.SubmitTaskExecution(queued.ID, "x") ||
		d.RecordTaskCommit(queued.ID, "c", "m", nil) || d.ReturnTask(queued.ID, "x") ||
		d.ReviewTask(queued.ID, 1, true, "") || d.AcceptTask(queued.ID, "") || d.Revision() != rev {
		t.Fatal("paused doing task advanced or changed")
	}
	if !d.ResumeTask(queued.ID) || queued.Status != TaskDoing {
		t.Fatalf("resume doing status = %q", queued.Status)
	}
	if !d.SimulateTaskExecution(queued.ID) || queued.Status != TaskReviewing {
		t.Fatal("simulate after resume failed")
	}

	// 待审查暂停：审查不推进，恢复回待审查。
	if !d.PauseTask(queued.ID, "") {
		t.Fatal("pause reviewing failed")
	}
	if queued.Status != TaskPaused {
		t.Fatalf("paused reviewing status = %q", queued.Status)
	}
	rev = d.Revision()
	if d.ReviewTask(queued.ID, 1, true, "暂停中审查") || d.Revision() != rev {
		t.Fatal("review while paused should fail")
	}
	if !d.ResumeTask(queued.ID) || queued.Status != TaskReviewing {
		t.Fatalf("resume reviewing status = %q", queued.Status)
	}
	if !d.ReviewTask(queued.ID, 1, true, "审查通过") || queued.Status != TaskAwaitingAcceptance {
		t.Fatal("review after resume failed")
	}

	// 待验收暂停：验收不推进，恢复回待验收；暂停中可取消。
	if !d.AddTaskCriterion(queued.ID, "验收项") {
		t.Fatal("add criterion failed")
	}
	if !d.ToggleCriterion(queued.ID, 0) {
		t.Fatal("toggle criterion failed")
	}
	if !d.PauseTask(queued.ID, "等站长") {
		t.Fatal("pause awaiting failed")
	}
	if d.AcceptTask(queued.ID, "暂停中验收") || d.TaskAcceptance(queued.ID).Ready {
		t.Fatal("accept while paused should fail")
	}
	if !d.ResumeTask(queued.ID) || queued.Status != TaskAwaitingAcceptance {
		t.Fatalf("resume awaiting status = %q", queued.Status)
	}
	if !d.AcceptTask(queued.ID, "通过") || queued.Status != TaskDone {
		t.Fatal("accept after resume failed")
	}
	// 已完成不能暂停、恢复或取消。
	rev = d.Revision()
	if d.PauseTask(queued.ID, "x") || d.ResumeTask(queued.ID) || d.CancelTask(queued.ID, "x") || d.Revision() != rev {
		t.Fatal("terminal done task should reject pause/resume/cancel")
	}

	// 取消：排队/暂停/执行中都可取消，重复取消幂等，现场记录保留。
	running := tfCreate(t, d, "取消测试", ContactBotID, SessionDev)
	if !d.StartTask(running.ID) {
		t.Fatal("start failed")
	}
	if !d.RecordTaskCheck(running.ID, "go test", "通过", true) || !d.RecordTaskFile(running.ID, "a.go", 1, 2) ||
		!d.RecordTaskCommit(running.ID, "cancel-c1", "提交", []string{"a.go"}) {
		t.Fatal("record before cancel failed")
	}
	if !d.PauseTask(running.ID, "暂停") {
		t.Fatal("pause before cancel failed")
	}
	if !d.CancelTask(running.ID, "取消原因") || running.Status != TaskCancelled {
		t.Fatal("cancel paused failed")
	}
	rev = d.Revision()
	events = tfEventCount(running)
	if !d.CancelTask(running.ID, "重复取消") || d.Revision() != rev || tfEventCount(running) != events {
		t.Fatal("duplicate cancel should be idempotent")
	}
	if d.StartTask(running.ID) || d.ResumeTask(running.ID) || d.PauseTask(running.ID, "x") ||
		d.SimulateTaskExecution(running.ID) || d.ReviewTask(running.ID, 1, true, "") ||
		d.AcceptTask(running.ID, "") || d.ReturnTask(running.ID, "x") || d.ReopenTask(running.ID, "x") {
		t.Fatal("cancelled task should reject all transitions")
	}
	if rec := d.CurrentExecution(running.ID); rec == nil || rec.State != ExecutionCancelled {
		t.Fatalf("cancelled execution = %+v", rec)
	}
	if d.FindTaskCheck(running.ID, 1, "go test") == nil || d.FindTaskFile(running.ID, 1, "a.go") == nil || d.FindTaskCommit(running.ID, "cancel-c1") == nil {
		t.Fatal("cancelled task evidence should stay locatable")
	}
	if d.CancelTask("#999", "") {
		t.Fatal("cancel unknown should fail")
	}
}

// TestTaskFlowReworkRoundsStayIsolated covers 返工轮次隔离、同一执行会话与退回幂等。
func TestTaskFlowReworkRoundsStayIsolated(t *testing.T) {
	d := newDemo()
	task := tfCreate(t, d, "返工轮次", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("start failed")
	}
	if !d.RecordExecutionStep(task.ID, "r1-step", "第一轮执行") ||
		!d.RecordTaskCheck(task.ID, "go test", "通过", true) ||
		!d.RecordTaskFile(task.ID, "apps/desktop/flow.go", 10, 1) ||
		!d.RecordTaskCommit(task.ID, "c-r1", "第一轮提交", []string{"apps/desktop/flow.go"}) ||
		!d.SubmitTaskExecution(task.ID, "第一轮完成") {
		t.Fatal("round 1 setup failed")
	}
	if !d.ReviewTask(task.ID, 1, false, "缺少边界测试") {
		t.Fatal("review fail failed")
	}
	if task.Round != 2 || task.Status != TaskDoing {
		t.Fatalf("after review fail round=%d status=%q", task.Round, task.Status)
	}
	if task.SessionID != SessionDev || task.Worktree != defaultTaskWorktree(task.ID) ||
		task.SessionLabel != "开发 · 侧栏重构" && task.SessionID != SessionDev {
		t.Fatalf("execution session changed: %+v", task)
	}
	old := d.ExecutionRecord(task.ID, 1)
	if old == nil || old.State != ExecutionReviewFailed || old.Review == nil || old.Review.Passed ||
		old.ReturnReason != "缺少边界测试" || old.ReturnReason == "" {
		t.Fatalf("round 1 record = %+v", old)
	}
	cur := d.ExecutionRecord(task.ID, 2)
	if cur == nil || cur.State != ExecutionRunning || cur.SessionID != old.SessionID || cur.ID != newExecutionID(task.ID, 2) {
		t.Fatalf("round 2 record = %+v", cur)
	}
	if cur.Worktree != old.Worktree || cur.Branch != old.Branch || cur.ContactID != old.ContactID {
		t.Fatalf("rework did not keep session/worktree: old=%+v cur=%+v", old, cur)
	}
	if len(cur.Checks) != 0 || len(cur.Files) != 0 || len(cur.Commits) != 0 || cur.Review != nil {
		t.Fatalf("round 2 inherited round 1 evidence: %+v", cur)
	}
	if len(task.Checks) != 0 || len(task.Files) != 0 || task.ChecksOK || task.ReviewOK || task.ReviewLine != "独立审查退回：缺少边界测试" {
		t.Fatalf("task current evidence leaked: checks=%+v files=%+v review=%q ok=%v", task.Checks, task.Files, task.ReviewLine, task.ReviewOK)
	}
	// 旧轮证据仍可定位，新轮不串。
	if d.FindTaskCheck(task.ID, 1, "go test") == nil || d.FindTaskCheck(task.ID, 2, "go test") != nil {
		t.Fatal("check rounds leaked")
	}
	if d.FindTaskFile(task.ID, 1, "apps/desktop/flow.go") == nil || d.FindTaskFile(task.ID, 2, "apps/desktop/flow.go") != nil {
		t.Fatal("file rounds leaked")
	}
	if c := d.FindTaskCommit(task.ID, "c-r1"); c == nil || c.Round != 1 {
		t.Fatalf("round 1 commit lost: %+v", c)
	}
	// 重复审查退回与过期轮次结论不产生二次变更。
	rev := d.Revision()
	events := tfEventCount(task)
	if !d.ReviewTask(task.ID, 1, false, "缺少边界测试") || d.Revision() != rev || tfEventCount(task) != events {
		t.Fatal("duplicate review fail should be idempotent")
	}
	if d.ReviewTask(task.ID, 1, true, "迟到的通过") || d.Revision() != rev || task.Round != 2 {
		t.Fatal("stale round review should not change current round")
	}
	if d.ReviewTask(task.ID, 1, false, "不同的退回原因") || d.Revision() != rev {
		t.Fatal("stale review conflict should fail")
	}
	if d.ReturnTaskRound(task.ID, 1, "站长的旧退回") || d.ReturnTaskRound(task.ID, 3, "未来轮") {
		t.Fatal("stale/future return should fail")
	}

	// 第二轮重新采集证据；同一路径/检查名在第二轮独立存在，旧提交不能复用。
	if !d.RecordTaskCheck(task.ID, "go test", "通过", true) ||
		!d.RecordTaskFile(task.ID, "apps/desktop/flow.go", 20, 3) ||
		!d.RecordTaskCommit(task.ID, "c-r2", "第二轮提交", []string{"apps/desktop/flow.go"}) ||
		!d.SubmitTaskExecution(task.ID, "第二轮完成") {
		t.Fatal("round 2 setup failed")
	}
	if d.RecordTaskCommit(task.ID, "c-r1", "复用旧提交编号", []string{"apps/desktop/flow.go"}) {
		t.Fatal("old commit id must not be reused in new round")
	}
	if r1 := d.FindTaskCheck(task.ID, 1, "go test"); r1 == nil || r1.Round != 1 {
		t.Fatal("round 1 check changed")
	}
	if r2 := d.FindTaskCheck(task.ID, 2, "go test"); r2 == nil || r2.Round != 2 {
		t.Fatalf("round 2 check = %+v", r2)
	}
	if f2 := d.FindTaskFile(task.ID, 2, "apps/desktop/flow.go"); f2 == nil || f2.Add != 20 || f2.Del != 3 || f2.Round != 2 {
		t.Fatalf("round 2 file = %+v", f2)
	}
	if c1 := d.FindTaskCommit(task.ID, "c-r1"); c1 == nil || c1.Round != 1 || c1.Message != "第一轮提交" {
		t.Fatalf("round 1 commit mutated: %+v", c1)
	}
	if c2 := d.FindTaskCommit(task.ID, "c-r2"); c2 == nil || c2.Round != 2 {
		t.Fatalf("round 2 commit = %+v", c2)
	}
	if !d.ReviewTask(task.ID, 2, true, "复审通过") || task.Status != TaskAwaitingAcceptance {
		t.Fatal("round 2 review pass failed")
	}
	rev = d.Revision()
	if !d.SubmitTaskRound(task.ID, 1, "第一轮完成") || d.Revision() != rev {
		t.Fatal("idempotent old round submit should return true without change")
	}
	if d.SubmitTaskRound(task.ID, 1, "不同旧摘要") || d.SubmitTaskRound(task.ID, 3, "未来轮次") || d.Revision() != rev {
		t.Fatal("stale SubmitTaskRound should fail without change")
	}
	if d.ReviewTask(task.ID, 1, false, "缺少边界测试") == false || task.Status != TaskAwaitingAcceptance {
		t.Fatal("old duplicate review after new pass should not change state")
	}
	if !d.AddTaskCriterion(task.ID, "补充边界测试") || !d.ToggleCriterion(task.ID, 0) {
		t.Fatal("round 2 criteria failed")
	}
	if !d.AcceptTask(task.ID, "复审通过结案") || task.Status != TaskDone {
		t.Fatal("round 2 accept failed")
	}
	if d.ExecutionRecord(task.ID, 1).State != ExecutionReviewFailed || d.ExecutionRecord(task.ID, 2).State != ExecutionAccepted {
		t.Fatalf("final round states = %q / %q", d.ExecutionRecord(task.ID, 1).State, d.ExecutionRecord(task.ID, 2).State)
	}

	// 站长从待验收退回：轮次 +1、沿用同一会话、清掉当前证据并保留旧轮。
	station := tfCreate(t, d, "站长退回", ContactBotID, SessionCoord)
	if !d.StartTask(station.ID) || !d.SimulateTaskExecution(station.ID) {
		t.Fatal("station setup failed")
	}
	if !d.ReviewTask(station.ID, 1, true, "") || station.Status != TaskAwaitingAcceptance {
		t.Fatal("station review failed")
	}
	if !d.ReturnTask(station.ID, "缺少截图") {
		t.Fatal("ReturnTask from awaiting failed")
	}
	if station.Round != 2 || station.Status != TaskDoing || station.SessionID != SessionCoord ||
		station.ReviewOK || station.ReviewLine != "" || len(station.Checks) != 0 || len(station.Files) != 0 {
		t.Fatalf("station return state = %+v", station)
	}
	oldStation := d.ExecutionRecord(station.ID, 1)
	if oldStation == nil || oldStation.State != ExecutionReturned || oldStation.ReturnReason != "缺少截图" || oldStation.ReturnedBy != "站长" {
		t.Fatalf("station old round = %+v", oldStation)
	}
	if cur2 := d.ExecutionRecord(station.ID, 2); cur2 == nil || cur2.SessionID != SessionCoord || cur2.State != ExecutionRunning {
		t.Fatalf("station new round = %+v", cur2)
	}
	if oldStation.Review == nil || !oldStation.Review.Passed {
		t.Fatal("old round review should remain")
	}
	rev = d.Revision()
	events = tfEventCount(station)
	if !d.ReturnTaskRound(station.ID, 1, "缺少截图") || d.Revision() != rev || tfEventCount(station) != events {
		t.Fatal("duplicate return by round should be idempotent")
	}
	if !d.ReturnTask(station.ID, "缺少截图") || d.Revision() != rev || tfEventCount(station) != events || station.Round != 2 {
		t.Fatal("duplicate ReturnTask on fresh rework round should be idempotent")
	}
	if d.ReturnTaskRound(station.ID, 1, "不同原因") || d.Revision() != rev {
		t.Fatal("conflicting return by round should fail")
	}
	if d.SubmitTaskRound(station.ID, 1, "过期轮次提交") || d.SubmitTaskRound(station.ID, 3, "未来轮次") {
		t.Fatal("stale/future SubmitTaskRound should fail")
	}
}

// TestTaskFlowReopen and edit helpers cover 已结案重新打开、标题与验收标准编辑。
func TestTaskFlowReopenAndEdits(t *testing.T) {
	d := newDemo()
	task := tfCreate(t, d, "重开任务", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(task.ID, "初始标准") || !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) ||
		!d.ReviewTask(task.ID, 1, true, "") || !d.ToggleCriterion(task.ID, 0) {
		t.Fatal("reopen setup failed")
	}
	if !d.AcceptTask(task.ID, "首轮通过") || task.Status != TaskDone {
		t.Fatal("accept before reopen failed")
	}
	old := d.ExecutionRecord(task.ID, 1)
	if old == nil || old.State != ExecutionAccepted || old.AcceptanceNote != "首轮通过" {
		t.Fatalf("old accepted record = %+v", old)
	}
	rev := d.Revision()
	if d.ReopenTask("#999", "x") {
		t.Fatal("reopen unknown should fail")
	}
	if !d.ReopenTask(task.ID, "复现旧问题") || task.Status != TaskQueued || task.Round != 2 {
		t.Fatalf("reopen state = %+v", task)
	}
	if d.Revision() == rev {
		t.Fatal("reopen should bump revision")
	}
	if task.SessionID != SessionCoord || task.Worktree != defaultTaskWorktree(task.ID) || task.ReviewOK || task.ReviewLine != "" ||
		len(task.Checks) != 0 || len(task.Files) != 0 || task.Flow.AcceptedAt != "" {
		t.Fatalf("reopened task state = %+v flow=%+v", task, task.Flow)
	}
	for i, c := range task.Criteria {
		if c.Done {
			t.Fatalf("criterion %d should be unchecked after reopen: %+v", i, task.Criteria)
		}
	}
	cur := d.ExecutionRecord(task.ID, 2)
	if cur == nil || cur.State != ExecutionQueued || cur.SessionID != SessionCoord || cur.Round != 2 {
		t.Fatalf("reopened execution = %+v", cur)
	}
	if cur.StartedAt != "" {
		t.Fatalf("reopened queued round must not have StartedAt: %q", cur.StartedAt)
	}
	if d.ExecutionRecord(task.ID, 1) != old && d.ExecutionRecord(task.ID, 1).State != ExecutionAccepted {
		t.Fatal("reopen lost old accepted round")
	}
	if d.FindTaskCommit(task.ID, "sim-22-r1-1") == nil {
		t.Fatal("reopen lost old round commit")
	}
	// 重复重新打开同一请求幂等；不同原因、非已完成或已开始后不再更改。
	rev = d.Revision()
	events := tfEventCount(task)
	if !d.ReopenTask(task.ID, "复现旧问题") || d.Revision() != rev || tfEventCount(task) != events || task.Round != 2 {
		t.Fatal("duplicate reopen should be idempotent")
	}
	if !d.ReopenTaskRound(task.ID, 1, "复现旧问题") || d.Revision() != rev || task.Round != 2 {
		t.Fatal("duplicate ReopenTaskRound should be idempotent")
	}
	if d.ReopenTaskRound(task.ID, 2, "另一原因") || d.ReopenTaskRound(task.ID, 9, "x") || d.Revision() != rev {
		t.Fatal("stale ReopenTaskRound should fail without change")
	}
	if !d.ReopenTaskRound(task.ID, 2, "复现旧问题") || d.Revision() != rev || task.Round != 2 {
		t.Fatal("idempotent ReopenTaskRound should not change state")
	}
	if d.ReopenTask(task.ID, "另一原因") || d.Revision() != rev {
		t.Fatal("reopen with different reason while queued should fail")
	}
	other := tfCreate(t, d, "未结案", ContactMioID, SessionMioMain)
	if d.ReopenTask(other.ID, "x") {
		t.Fatal("queued task should not reopen")
	}
	if !d.StartTask(task.ID) {
		t.Fatal("start reopened failed")
	}
	if rec := d.CurrentExecution(task.ID); rec == nil || rec.State != ExecutionRunning || rec.StartedAt != "刚刚" {
		t.Fatalf("reopened round after start = %+v", rec)
	}
	rev = d.Revision()
	if d.ReopenTask(task.ID, "复现旧问题") || d.Revision() != rev {
		t.Fatal("reopen after start should fail")
	}
	if !d.SimulateTaskExecution(task.ID) || !d.ReviewTask(task.ID, 2, true, "") {
		t.Fatal("second round flow failed")
	}
	if d.TaskAcceptance(task.ID).Ready {
		t.Fatalf("second round must re-confirm criteria before accept: %+v", d.TaskAcceptance(task.ID))
	}
	if !d.ToggleCriterion(task.ID, 0) {
		t.Fatal("reconfirm criterion failed")
	}
	if !d.TaskAcceptance(task.ID).Ready {
		t.Fatalf("second round acceptance should be ready: %+v", d.TaskAcceptance(task.ID))
	}
	if !d.AcceptTask(task.ID, "二轮通过") || task.Status != TaskDone {
		t.Fatal("second round accept failed")
	}

	// 编辑标题与验收标准：录入、编辑、删除、幂等与终态限制。
	edit := tfCreate(t, d, "原标题", ContactMioID, SessionMioMain)
	if !d.SetTaskTitle(edit.ID, "  新标题  ") || edit.Title != "新标题" {
		t.Fatal("SetTaskTitle failed")
	}
	rev = d.Revision()
	if !d.SetTaskTitle(edit.ID, "新标题") || d.Revision() != rev {
		t.Fatal("same title should be idempotent")
	}
	if d.SetTaskTitle(edit.ID, "   ") || d.SetTaskTitle("#999", "x") || d.Revision() != rev {
		t.Fatal("invalid title should fail")
	}
	if !d.AddTaskCriterion(edit.ID, "标准一") || !d.AddTaskCriterion(edit.ID, "标准二") {
		t.Fatal("add criteria failed")
	}
	if len(edit.Criteria) != 2 || edit.Criteria[0].Text != "标准一" || edit.Criteria[1].Done {
		t.Fatalf("criteria after add = %+v", edit.Criteria)
	}
	rev = d.Revision()
	if !d.AddTaskCriterion(edit.ID, "标准一") || d.Revision() != rev {
		t.Fatal("duplicate criterion text should be idempotent")
	}
	if !d.ToggleCriterion(edit.ID, 0) || !edit.Criteria[0].Done {
		t.Fatal("toggle criterion failed")
	}
	// 同文编辑幂等且保留勾选；改为新标准须清勾并拒绝与其他标准重复。
	rev = d.Revision()
	if !d.EditTaskCriterion(edit.ID, 0, "标准一") || !edit.Criteria[0].Done || d.Revision() != rev {
		t.Fatal("same text edit should keep done and not bump")
	}
	if d.EditTaskCriterion(edit.ID, 0, "标准二") || d.Revision() != rev || !edit.Criteria[0].Done || edit.Criteria[0].Text != "标准一" {
		t.Fatal("duplicate criterion edit should fail without change")
	}
	if !d.EditTaskCriterion(edit.ID, 0, "标准一改") || edit.Criteria[0].Done || d.Revision() == rev {
		t.Fatal("changed criterion must clear done")
	}
	if !d.EditTaskCriterion(edit.ID, 1, "标准二改") || edit.Criteria[1].Text != "标准二改" {
		t.Fatal("EditTaskCriterion failed")
	}
	if d.EditTaskCriterion(edit.ID, 9, "越界") || d.EditTaskCriterion(edit.ID, 0, "  ") || d.EditTaskCriterion("#999", 0, "x") {
		t.Fatal("invalid EditTaskCriterion should fail")
	}
	if !d.RemoveTaskCriterion(edit.ID, 0) || len(edit.Criteria) != 1 || edit.Criteria[0].Text != "标准二改" {
		t.Fatalf("RemoveTaskCriterion failed: %+v", edit.Criteria)
	}
	if d.RemoveTaskCriterion(edit.ID, 5) || d.RemoveTaskCriterion("#999", 0) {
		t.Fatal("invalid RemoveTaskCriterion should fail")
	}
	// 取消后标题不可改，验收标准不可增删改。
	if !d.CancelTask(edit.ID, "取消") {
		t.Fatal("cancel edit task failed")
	}
	rev = d.Revision()
	if d.SetTaskTitle(edit.ID, "取消后") || d.AddTaskCriterion(edit.ID, "新标准") ||
		d.EditTaskCriterion(edit.ID, 0, "改") || d.RemoveTaskCriterion(edit.ID, 0) || d.Revision() != rev {
		t.Fatal("cancelled task edits should be rejected")
	}
}

// TestTaskFlowBoardGroupsNewStatuses covers 看板分组容纳排队/暂停/待验收/取消与筛选。
func TestTaskFlowBoardGroupsNewStatuses(t *testing.T) {
	d := newDemo()
	queued := tfCreate(t, d, "排队任务", ContactMioID, SessionMioMain)
	paused := tfCreate(t, d, "暂停任务", ContactMioID, SessionMioMain)
	if !d.PauseTask(paused.ID, "暂停") {
		t.Fatal("pause failed")
	}
	doing := tfCreate(t, d, "执行任务", ContactMioID, SessionMioMain)
	if !d.StartTask(doing.ID) {
		t.Fatal("start failed")
	}
	reviewing := tfCreate(t, d, "审查任务", ContactBotID, SessionCoord)
	if !d.StartTask(reviewing.ID) || !d.SimulateTaskExecution(reviewing.ID) {
		t.Fatal("reviewing setup failed")
	}
	awaiting := tfCreate(t, d, "待验收任务", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(awaiting.ID, "标准") || !d.StartTask(awaiting.ID) || !d.SimulateTaskExecution(awaiting.ID) {
		t.Fatal("awaiting setup failed")
	}
	if !d.ToggleCriterion(awaiting.ID, 0) || !d.ReviewTask(awaiting.ID, 1, true, "") {
		t.Fatal("awaiting review failed")
	}
	done := tfCreate(t, d, "完成任务", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(done.ID, "标准") || !d.StartTask(done.ID) || !d.SimulateTaskExecution(done.ID) {
		t.Fatal("done setup failed")
	}
	if !d.ToggleCriterion(done.ID, 0) || !d.ReviewTask(done.ID, 1, true, "") || !d.AcceptTask(done.ID, "") {
		t.Fatal("done accept failed")
	}
	cancelled := tfCreate(t, d, "取消任务", ContactMioID, SessionMioMain)
	if !d.CancelTask(cancelled.ID, "") {
		t.Fatal("cancel failed")
	}

	v := d.BoardView()
	if v.Filter != FilterAll || v.AllTotal != 28 || v.Total != 28 {
		t.Fatalf("board meta = %+v", v)
	}
	// 全部筛选下按 排队中→进行中→已暂停→待审查→待验收→已完成→已取消 分组；
	// 每页 10 项，跨页汇总分组顺序与条数。
	wantOrder := []string{TaskQueued, TaskDoing, TaskPaused, TaskReviewing, TaskAwaitingAcceptance, TaskDone, TaskCancelled}
	var gotOrder []string
	index := map[string][]string{}
	for page := 1; page <= v.Pages; page++ {
		if page > 1 && !d.SetBoardPage(page) {
			t.Fatalf("SetBoardPage(%d) failed", page)
		}
		pv := d.BoardView()
		for _, g := range pv.Groups {
			if g.Label != g.Status {
				t.Fatalf("group label = %q, status = %q", g.Label, g.Status)
			}
			if len(gotOrder) == 0 || gotOrder[len(gotOrder)-1] != g.Status {
				gotOrder = append(gotOrder, g.Status)
			}
			for _, task := range g.Tasks {
				index[g.Status] = append(index[g.Status], task.ID)
			}
		}
	}
	if strings.Join(gotOrder, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("group order = %v, want %v", gotOrder, wantOrder)
	}
	if len(index[TaskQueued]) != 1 || index[TaskQueued][0] != queued.ID {
		t.Fatalf("queued group = %v", index[TaskQueued])
	}
	if !d.SetBoardPage(1) {
		t.Fatal("reset board page failed")
	}
	// 第一页按分组顺序取前 10 项，包含新建排队任务。
	v = d.BoardView()
	if v.Page != 1 || v.From != 1 || v.To != 10 || len(v.Groups) == 0 || v.Groups[0].Status != TaskQueued ||
		len(v.Groups[0].Tasks) != 1 || v.Groups[0].Tasks[0].ID != queued.ID {
		t.Fatalf("first page = %+v", v)
	}
	for _, id := range []string{queued.ID, paused.ID, doing.ID, reviewing.ID, awaiting.ID, done.ID, cancelled.ID} {
		if d.Task(id) == nil {
			t.Fatalf("missing task %s", id)
		}
	}

	// 新筛选：排队/暂停/待验收/取消各自精确匹配并回到第 1 页。
	for _, tc := range []struct {
		filter string
		want   []string
	}{
		{FilterQueued, []string{queued.ID}},
		{FilterPaused, []string{paused.ID}},
		{FilterAwaitingAcceptance, []string{awaiting.ID}},
		{FilterCancelled, []string{cancelled.ID}},
		{FilterReviewing, []string{reviewing.ID}},
		{FilterDoing, []string{doing.ID}},
	} {
		if !d.SetBoardFilter(tc.filter) {
			t.Fatalf("SetBoardFilter(%q) failed", tc.filter)
		}
		fv := d.BoardView()
		if fv.Filter != tc.filter || fv.Page != 1 {
			t.Fatalf("filter %q view meta = %+v", tc.filter, fv)
		}
		if len(fv.Groups) == 1 {
			if fv.Groups[0].Status != tc.filter {
				t.Fatalf("filter %q group status = %q", tc.filter, fv.Groups[0].Status)
			}
			if len(fv.Groups[0].Tasks) == 0 {
				t.Fatalf("filter %q has no tasks", tc.filter)
			}
			for _, want := range tc.want {
				found := false
				for _, task := range fv.Groups[0].Tasks {
					if task.ID == want {
						found = true
					}
				}
				if !found {
					t.Fatalf("filter %q missing %s: %+v", tc.filter, want, fv.Groups)
				}
			}
		} else if len(fv.Groups) != 0 {
			t.Fatalf("filter %q unexpected groups: %+v", tc.filter, fv.Groups)
		}
	}
	if d.SetBoardFilter("无效") {
		t.Fatal("invalid filter should still fail")
	}
	if !d.SetBoardFilter(FilterAll) {
		t.Fatal("reset filter failed")
	}
}

// TestTaskFlowMultiProjectReviewIdentityAndArchive covers 不同项目的审查身份、事件归属与归档拒绝。
func TestTaskFlowMultiProjectReviewIdentityAndArchive(t *testing.T) {
	d := newDemo()
	projA, err := d.CreateProject(DefaultProjectConfig("Alpha Bot", "owner/alpha"))
	if err != nil {
		t.Fatalf("CreateProject Alpha: %v", err)
	}
	projB, err := d.CreateProject(DefaultProjectConfig("Beta Bot", "owner/beta"))
	if err != nil {
		t.Fatalf("CreateProject Beta: %v", err)
	}
	mainA := d.ActiveSessionsByRole(projA.ID, RoleMain)
	mainB := d.ActiveSessionsByRole(projB.ID, RoleMain)
	if len(mainA) != 1 || len(mainB) != 1 {
		t.Fatalf("project main sessions: A=%d B=%d", len(mainA), len(mainB))
	}
	reviewA, err := d.CreateSession(projA.ID, RoleReviewer, "独立审查 · Alpha")
	if err != nil {
		t.Fatalf("CreateSession reviewer A: %v", err)
	}

	// 项目 A 有未归档 reviewer 会话：退回分支使用 A 的 reviewer 与项目事件作者。
	taskA := tfCreate(t, d, "Alpha 任务", projA.ID, mainA[0].ID)
	if !d.StartTask(taskA.ID) || !d.SimulateTaskExecution(taskA.ID) {
		t.Fatal("Alpha setup failed")
	}
	if !d.ReviewTask(taskA.ID, 1, false, "Alpha 需返工") {
		t.Fatal("Alpha review fail failed")
	}
	recA := d.ExecutionRecord(taskA.ID, 1)
	if recA == nil || recA.Review == nil || recA.Review.Passed ||
		recA.Review.ReviewerID != reviewA.ID || recA.Review.Reviewer != "独立审查" {
		t.Fatalf("Alpha review identity = %+v", recA)
	}
	if recA.Review.ReviewerID == SessionReview || recA.Review.ReviewerID == "" {
		t.Fatalf("Alpha borrowed RoamBlocks reviewer: %+v", recA.Review)
	}
	evA := taskA.Timeline[len(taskA.Timeline)-1]
	if evA.AuthorID != projA.ID || evA.Author != projA.Name || strings.Contains(evA.Author, "RoamBlocks") {
		t.Fatalf("Alpha review event identity = %+v", evA)
	}
	if taskA.Round != 2 || taskA.Status != TaskDoing || taskA.SessionID != mainA[0].ID {
		t.Fatalf("Alpha rework state = %+v", taskA)
	}

	// 项目 B 未建 reviewer 会话：通过分支使用 B 独立的模拟审查身份与项目事件作者。
	taskB := tfCreate(t, d, "Beta 任务", projB.ID, mainB[0].ID)
	if !d.StartTask(taskB.ID) || !d.SimulateTaskExecution(taskB.ID) {
		t.Fatal("Beta setup failed")
	}
	if !d.ReviewTask(taskB.ID, 1, true, "Beta 通过") {
		t.Fatal("Beta review pass failed")
	}
	recB := d.ExecutionRecord(taskB.ID, 1)
	wantSimB := "sim-review-" + projB.ID
	if recB == nil || recB.Review == nil || !recB.Review.Passed ||
		recB.Review.ReviewerID != wantSimB || !strings.Contains(recB.Review.Reviewer, projB.Name) {
		t.Fatalf("Beta review identity = %+v", recB)
	}
	if recB.Review.ReviewerID == SessionReview || recB.Review.ReviewerID == reviewA.ID {
		t.Fatalf("Beta borrowed another project reviewer: %+v", recB.Review)
	}
	evB := taskB.Timeline[len(taskB.Timeline)-1]
	if evB.AuthorID != projB.ID || evB.Author != projB.Name || strings.Contains(evB.Author, "RoamBlocks") {
		t.Fatalf("Beta review event identity = %+v", evB)
	}
	if taskB.SessionID != mainB[0].ID || d.TaskFlow(taskB.ID).Executions[0].SessionID != mainB[0].ID {
		t.Fatalf("Beta session linkage broken: %+v", taskB)
	}
	// 两个项目的任务记录互不串：A 的 reviewer 不应出现在 B，B 的身份也不等于 A。
	if recA.Review.ReviewerID == recB.Review.ReviewerID || recB.Review.ReviewerID == reviewA.ID {
		t.Fatalf("project review identities collided: A=%+v B=%+v", recA.Review, recB.Review)
	}

	// RoamBlocks 项目本身继续使用其未归档 SessionReview 作为审查身份。
	rbTask := tfCreate(t, d, "RoamBlocks 任务", ContactBotID, SessionCoord)
	if !d.StartTask(rbTask.ID) || !d.SimulateTaskExecution(rbTask.ID) || !d.ReviewTask(rbTask.ID, 1, true, "") {
		t.Fatal("RoamBlocks review failed")
	}
	rbReview := d.ExecutionRecord(rbTask.ID, 1).Review
	if rbReview == nil || rbReview.ReviewerID != SessionReview || rbReview.Reviewer != "独立审查" {
		t.Fatalf("RoamBlocks review identity = %+v", rbReview)
	}
	rbEvent := rbTask.Timeline[len(rbTask.Timeline)-1]
	if rbEvent.AuthorID != ContactBotID || rbEvent.Author != "RoamBlocks 工程 Bot" {
		t.Fatalf("RoamBlocks event identity = %+v", rbEvent)
	}

	// 无项目归属的 Mio 任务使用本地模拟审查身份，不借 RoamBlocks 的 SessionReview。
	mioTask := tfCreate(t, d, "Mio 任务", ContactMioID, SessionMioMain)
	if !d.StartTask(mioTask.ID) || !d.SimulateTaskExecution(mioTask.ID) || !d.ReviewTask(mioTask.ID, 1, true, "") {
		t.Fatal("Mio task review failed")
	}
	mioReview := d.ExecutionRecord(mioTask.ID, 1).Review
	if mioReview == nil || mioReview.ReviewerID != "sim-review-local" || mioReview.ReviewerID == SessionReview {
		t.Fatalf("Mio review identity = %+v", mioReview)
	}
	if ev := mioTask.Timeline[len(mioTask.Timeline)-1]; ev.AuthorID != ContactMioID || ev.Author != "Mio" || strings.Contains(ev.Author, "RoamBlocks") {
		t.Fatalf("Mio review event identity = %+v", ev)
	}

	// 归档 A 的 reviewer 会话后：该会话不能被 CreateTaskFlow 绑定，新审查回退到 A 自己的模拟身份。
	if err := d.ArchiveSession(reviewA.ID); err != nil {
		t.Fatalf("ArchiveSession reviewer A: %v", err)
	}
	if d.CreateTaskFlow("归档会话任务", projA.ID, reviewA.ID) != nil {
		t.Fatal("CreateTaskFlow should reject archived session")
	}
	taskA2 := tfCreate(t, d, "Alpha 二次任务", projA.ID, mainA[0].ID)
	if !d.StartTask(taskA2.ID) || !d.SimulateTaskExecution(taskA2.ID) || !d.ReviewTask(taskA2.ID, 1, true, "") {
		t.Fatal("Alpha fallback review failed")
	}
	recA2 := d.ExecutionRecord(taskA2.ID, 1)
	wantSimA := "sim-review-" + projA.ID
	if recA2 == nil || recA2.Review == nil || recA2.Review.ReviewerID != wantSimA ||
		!strings.Contains(recA2.Review.Reviewer, projA.Name) || recA2.Review.ReviewerID == reviewA.ID {
		t.Fatalf("Alpha archived reviewer fallback = %+v", recA2)
	}
	if ev := taskA2.Timeline[len(taskA2.Timeline)-1]; ev.AuthorID != projA.ID || ev.Author != projA.Name {
		t.Fatalf("Alpha fallback event identity = %+v", ev)
	}

	// 归档项目后不能再为它新建任务（即使会话本身未标归档）；恢复后允许。
	if err := d.ArchiveProject(projB.ID); err != nil {
		t.Fatalf("ArchiveProject Beta: %v", err)
	}
	if d.CreateTaskFlow("归档项目任务", projB.ID, mainB[0].ID) != nil {
		t.Fatal("CreateTaskFlow should reject archived project")
	}
	if err := d.RestoreProject(projB.ID); err != nil {
		t.Fatalf("RestoreProject Beta: %v", err)
	}
	if restoredTask := d.CreateTaskFlow("恢复后任务", projB.ID, mainB[0].ID); restoredTask == nil || restoredTask.OwnerID != projB.ID {
		t.Fatalf("CreateTaskFlow after restore = %+v", restoredTask)
	}
}

// TestTaskFlowCriterionEditAndRoundReset covers 编辑标准清勾、同文幂等、去重与返工/重开清勾。
func TestTaskFlowCriterionEditAndRoundReset(t *testing.T) {
	d := newDemo()
	task := tfCreate(t, d, "标准编辑", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(task.ID, "标准一") || !d.AddTaskCriterion(task.ID, "标准二") {
		t.Fatal("add criteria failed")
	}
	if !d.ToggleCriterion(task.ID, 0) || !task.Criteria[0].Done {
		t.Fatal("toggle criterion failed")
	}
	rev := d.Revision()
	if !d.EditTaskCriterion(task.ID, 0, "标准一") || !task.Criteria[0].Done || d.Revision() != rev {
		t.Fatal("same text should be idempotent and keep done")
	}
	if d.EditTaskCriterion(task.ID, 0, "标准二") || d.Revision() != rev || !task.Criteria[0].Done || task.Criteria[1].Text != "标准二" {
		t.Fatal("duplicate criterion text should be rejected without change")
	}
	if !d.EditTaskCriterion(task.ID, 0, "标准一改") || task.Criteria[0].Done || d.Revision() == rev {
		t.Fatal("changed standard must clear done and bump")
	}
	if task.Criteria[1].Text != "标准二" || task.Criteria[1].Done {
		t.Fatalf("other criterion mutated: %+v", task.Criteria)
	}
	// 编辑后重新勾选，再返工：新一轮必须清掉上一轮勾选，重新确认后验收。
	if !d.ToggleCriterion(task.ID, 0) || !d.ToggleCriterion(task.ID, 1) {
		t.Fatal("re-toggle failed")
	}
	if !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) || !d.ReviewTask(task.ID, 1, true, "") {
		t.Fatal("round 1 flow failed")
	}
	if !d.TaskAcceptance(task.ID).Ready {
		t.Fatalf("round 1 should be ready: %+v", d.TaskAcceptance(task.ID))
	}
	if !d.ReturnTask(task.ID, "返工清勾") || task.Round != 2 {
		t.Fatal("return for rework failed")
	}
	for i, c := range task.Criteria {
		if c.Done {
			t.Fatalf("rework round criterion %d kept done: %+v", i, task.Criteria)
		}
	}
	if !d.SimulateTaskExecution(task.ID) || !d.ReviewTask(task.ID, 2, true, "") {
		t.Fatal("round 2 flow failed")
	}
	if d.TaskAcceptance(task.ID).Ready {
		t.Fatal("rework round should require re-confirm")
	}
	if !d.ToggleCriterion(task.ID, 0) || !d.ToggleCriterion(task.ID, 1) {
		t.Fatal("round 2 re-confirm failed")
	}
	if !d.TaskAcceptance(task.ID).Ready || !d.AcceptTask(task.ID, "二轮通过") {
		t.Fatalf("round 2 accept failed: %+v", d.TaskAcceptance(task.ID))
	}
	// 已结案重新打开：标准勾选清空，新轮仍需重新确认后验收。
	if !d.ReopenTask(task.ID, "重开复验") || task.Status != TaskQueued || task.Round != 3 {
		t.Fatalf("reopen state = %+v", task)
	}
	for i, c := range task.Criteria {
		if c.Done {
			t.Fatalf("reopened criterion %d kept done: %+v", i, task.Criteria)
		}
	}
	if !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) || !d.ReviewTask(task.ID, 3, true, "") {
		t.Fatal("round 3 flow failed")
	}
	if d.TaskAcceptance(task.ID).Ready {
		t.Fatal("reopened round should require re-confirm")
	}
	if !d.ToggleCriterion(task.ID, 0) || !d.ToggleCriterion(task.ID, 1) {
		t.Fatal("round 3 re-confirm failed")
	}
	if !d.AcceptTask(task.ID, "三轮通过") || task.Status != TaskDone {
		t.Fatal("round 3 accept failed")
	}

	// 审查退回同样清掉上一轮勾选，需要重新确认。
	reviewTask := tfCreate(t, d, "审查退回清勾", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(reviewTask.ID, "审查标准") || !d.ToggleCriterion(reviewTask.ID, 0) {
		t.Fatal("review task criteria setup failed")
	}
	if !d.StartTask(reviewTask.ID) || !d.SimulateTaskExecution(reviewTask.ID) {
		t.Fatal("review task setup failed")
	}
	if !d.ReviewTask(reviewTask.ID, 1, false, "需重新确认") || reviewTask.Round != 2 {
		t.Fatal("review fail rework failed")
	}
	if reviewTask.Criteria[0].Done {
		t.Fatalf("review-fail rework kept criterion done: %+v", reviewTask.Criteria)
	}
}

// TestTaskFlowLegacyCompat covers 旧演示任务保持原有操作兼容，新流程读取不改旧任务。
func TestTaskFlowLegacyCompat(t *testing.T) {
	d := newDemo()
	t12 := d.Task("#12")
	if t12.Flow != nil {
		t.Fatal("seeded #12 should not have Flow")
	}
	// 只读定位接口为旧任务合成视图，不挂 Flow。
	if all := d.ExecutionRecords("#12"); len(all) != 1 || all[0].Round != 2 || len(all[0].Checks) != 3 || len(all[0].Files) != 3 || all[0].Review == nil || !all[0].Review.Passed {
		t.Fatalf("legacy synthesized execution = %+v", all)
	}
	if d.FindTaskCheck("#12", 2, "typecheck") == nil || d.FindTaskFile("#12", 2, "ui/tone/sidebar.css") == nil {
		t.Fatal("legacy check/file locator failed")
	}
	if t12.Flow != nil {
		t.Fatal("legacy read helpers adopted task")
	}
	// 旧任务的 ReturnTask / AcceptTask 保留原语义（原测试已覆盖）；这里核对未挂 Flow 时读取不改变。
	if !d.ReturnTask("#12", "旧任务退回") || t12.Round != 3 || t12.Status != TaskDoing {
		t.Fatalf("legacy return changed: round=%d status=%q", t12.Round, t12.Status)
	}
	if !d.AcceptTask("#12", "旧任务结案") || t12.Status != TaskDone {
		t.Fatal("legacy accept failed")
	}
	if t12.Flow != nil {
		t.Fatal("legacy Return/Accept should not create Flow")
	}
	// 旧任务也可通过新暂停/取消接口进入新状态，且暂停保留原状态。
	t16 := d.Task("#16")
	if t16.Flow != nil {
		t.Fatal("#16 should start legacy")
	}
	if !d.PauseTask("#16", "旧任务暂停") || t16.Status != TaskPaused {
		t.Fatal("pause legacy failed")
	}
	if !d.ResumeTask("#16") || t16.Status != TaskDoing {
		t.Fatalf("resume legacy failed: %q", t16.Status)
	}
	// 旧任务经过新暂停/恢复后，原 ReturnTask / AcceptTask 仍保持旧行为。
	if t16.Flow == nil || !t16.Flow.FromLegacy {
		t.Fatalf("expected legacy-adopted flow: %+v", t16.Flow)
	}
	if !d.ReturnTask("#16", "旧任务退回") || t16.Status != TaskDoing || t16.Round != 2 {
		t.Fatalf("legacy ReturnTask after pause/resume: status=%q round=%d", t16.Status, t16.Round)
	}
	if !d.AcceptTask("#16", "旧任务结案") || t16.Status != TaskDone {
		t.Fatal("legacy AcceptTask after pause/resume failed")
	}
	// 已完成旧任务取消被拒绝。
	if d.CancelTask("#12", "取消已完成") {
		t.Fatal("cancel done legacy should fail")
	}
	// 被新接口取消的旧任务不能再被原 AcceptTask 复活。
	t13 := d.Task("#13")
	if !d.CancelTask("#13", "取消旧任务") || d.AcceptTask("#13", "") || t13.Status != TaskCancelled {
		t.Fatal("cancelled legacy task should reject AcceptTask")
	}
}

// TestTaskFlowJSONRoundTrip covers Demo 直接 JSON 往返后 Task.Flow 与操作可继续。
func TestTaskFlowJSONRoundTrip(t *testing.T) {
	d := newDemo()
	// 不同状态各放一个任务：排队、进行中、暂停、待验收、已完成、已取消、返工第 2 轮。
	queued := tfCreate(t, d, "往返排队", ContactMioID, SessionMioMain)
	doing := tfCreate(t, d, "往返执行", ContactBotID, SessionDev)
	if !d.StartTask(doing.ID) || !d.RecordTaskCheck(doing.ID, "go test", "通过", true) ||
		!d.RecordTaskFile(doing.ID, "a.go", 3, 1) ||
		!d.RecordTaskCommit(doing.ID, "rt-c1", "执行提交", []string{"a.go"}) {
		t.Fatal("doing setup failed")
	}
	paused := tfCreate(t, d, "往返暂停", ContactBotID, SessionCoord)
	if !d.StartTask(paused.ID) || !d.PauseTask(paused.ID, "等待") {
		t.Fatal("paused setup failed")
	}
	reworked := tfCreate(t, d, "往返返工", ContactBotID, SessionReview)
	if !d.StartTask(reworked.ID) || !d.SimulateTaskExecution(reworked.ID) || !d.ReviewTask(reworked.ID, 1, false, "返工") {
		t.Fatal("reworked setup failed")
	}
	done := tfCreate(t, d, "往返完成", ContactBotID, SessionCoord)
	if !d.AddTaskCriterion(done.ID, "标准") || !d.StartTask(done.ID) || !d.SimulateTaskExecution(done.ID) ||
		!d.ToggleCriterion(done.ID, 0) || !d.ReviewTask(done.ID, 1, true, "") || !d.AcceptTask(done.ID, "通过") {
		t.Fatal("done setup failed")
	}
	cancelled := tfCreate(t, d, "往返取消", ContactMioID, SessionMioMain)
	if !d.CancelTask(cancelled.ID, "取消") {
		t.Fatal("cancelled setup failed")
	}

	data, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("json.Marshal(Demo): %v", err)
	}
	if !strings.Contains(string(data), `"flow"`) || !strings.Contains(string(data), `"executions"`) {
		t.Fatal("JSON snapshot missing Task.Flow/executions")
	}

	var restored Demo
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("json.Unmarshal(Demo): %v", err)
	}
	if restored.Task("#12") == nil || restored.Task("#12").Flow != nil {
		t.Fatal("legacy tasks should round-trip without Flow")
	}
	for _, tc := range []struct {
		id     string
		status string
		round  int
	}{
		{queued.ID, TaskQueued, 1},
		{doing.ID, TaskDoing, 1},
		{paused.ID, TaskPaused, 1},
		{reworked.ID, TaskDoing, 2},
		{done.ID, TaskDone, 1},
		{cancelled.ID, TaskCancelled, 1},
	} {
		got := restored.Task(tc.id)
		if got == nil || got.Status != tc.status || got.Round != tc.round || got.Flow == nil {
			t.Fatalf("restored %s = %+v", tc.id, got)
		}
	}
	// 证据、轮次与定位器往返完整。
	rDoing := restored.Task(doing.ID)
	if rec := restored.CurrentExecution(queued.ID); rec == nil || rec.State != ExecutionQueued || rec.StartedAt != "" {
		t.Fatalf("restored queued exec = %+v", rec)
	}
	if rec := restored.CurrentExecution(doing.ID); rec == nil || rec.State != ExecutionRunning || rec.StartedAt != "刚刚" || restored.FindTaskCheck(doing.ID, 1, "go test") == nil {
		t.Fatalf("restored doing exec = %+v", rec)
	}
	if c := restored.FindTaskCommit(doing.ID, "rt-c1"); c == nil || c.SessionID != SessionDev || c.TaskID != doing.ID {
		t.Fatalf("restored commit = %+v", c)
	}
	if rDoing.SessionID != SessionDev || len(rDoing.Checks) != 1 || len(rDoing.Files) != 1 {
		t.Fatalf("restored doing task = %+v", rDoing)
	}
	rPaused := restored.Task(paused.ID)
	if rPaused.Flow.PausedFrom != TaskDoing || rPaused.Flow.PauseReason != "等待" {
		t.Fatalf("restored paused flow = %+v", rPaused.Flow)
	}
	if rRework := restored.Task(reworked.ID); rRework.SessionID != SessionReview || rRework.Round != 2 {
		t.Fatalf("restored rework task = %+v", rRework)
	}
	if old := restored.ExecutionRecord(reworked.ID, 1); old == nil || old.State != ExecutionReviewFailed || old.Review == nil || old.Review.Note != "返工" {
		t.Fatalf("restored rework round 1 = %+v", old)
	}
	if cur := restored.ExecutionRecord(reworked.ID, 2); cur == nil || cur.State != ExecutionRunning || cur.SessionID != SessionReview {
		t.Fatalf("restored rework round 2 = %+v", cur)
	}
	if old := restored.FindTaskCommit(reworked.ID, "sim-"+taskNumber(reworked.ID)+"-r1-1"); old == nil || old.Round != 1 {
		t.Fatalf("restored rework commit = %+v", old)
	}
	if rDone := restored.Task(done.ID); rDone.Flow.AcceptedAt == "" || rDone.Flow.AcceptedBy != "站长" {
		t.Fatalf("restored done flow = %+v", rDone.Flow)
	}
	if restored.TaskAcceptance(done.ID).Ready {
		t.Fatal("done acceptance should not be ready")
	}

	// 恢复后继续操作：暂停恢复回原状态、返工任务可提交审查、重新打开完成项、新建编号递增。
	if !restored.ResumeTask(paused.ID) || restored.Task(paused.ID).Status != TaskDoing {
		t.Fatal("resume after restore failed")
	}
	if !restored.RecordTaskCheck(reworked.ID, "go test", "通过", true) ||
		!restored.RecordTaskFile(reworked.ID, "apps/desktop/flow.go", 1, 0) ||
		!restored.RecordTaskCommit(reworked.ID, "rt-c2", "二轮提交", []string{"apps/desktop/flow.go"}) ||
		!restored.SubmitTaskExecution(reworked.ID, "二轮完成") ||
		!restored.ReviewTask(reworked.ID, 2, true, "") {
		t.Fatal("continue rework after restore failed")
	}
	if !restored.ReopenTask(done.ID, "恢复后重开") || restored.Task(done.ID).Status != TaskQueued || restored.Task(done.ID).Round != 2 {
		t.Fatal("reopen after restore failed")
	}
	if rec := restored.CurrentExecution(done.ID); rec == nil || rec.State != ExecutionQueued || rec.StartedAt != "" {
		t.Fatalf("restored reopened queued round = %+v", rec)
	}
	if !restored.StartTask(queued.ID) || restored.Task(queued.ID).Status != TaskDoing {
		t.Fatal("start after restore failed")
	}
	next := restored.CreateTaskFlow("恢复后新建", ContactMioID, SessionMioMain)
	if next == nil || next.ID != "#28" || next.Status != TaskQueued {
		t.Fatalf("create after restore = %+v", next)
	}

	// 损坏或非法 JSON 不影响原状态。
	var bad Demo
	if err := json.Unmarshal([]byte("{bad"), &bad); err == nil {
		t.Fatal("invalid JSON should fail unmarshal")
	}
}
