package main

// #131 · 审批热更新与模拟执行流程测试。
//
// 覆盖：批准后进入模拟执行，只有成功才更新版本与快照；受控失败、重试、
// 拒绝、稍后、回退；重复点击与过期请求；任务事件一致；草稿、任务与右栏
// 工具保留；真实 UI 点按与键盘操作（宽窗与窄窗）；JSON 往返与旧存档恢复。

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func uftHasEvent(timeline []TaskEvent, substr string) bool {
	for _, ev := range timeline {
		if strings.Contains(ev.Text, substr) {
			return true
		}
	}
	return false
}

func uftCountEvent(timeline []TaskEvent, exact string) int {
	n := 0
	for _, ev := range timeline {
		if ev.Text == exact {
			n++
		}
	}
	return n
}

// TestUpdateFlowApprovalSuccessFailureRetryAndStale 走纯演示流程：失败不改版本
// 与快照，重试成功才更新，过期和重复完成不生效，回退保留草稿与任务事件。
func TestUpdateFlowApprovalSuccessFailureRetryAndStale(t *testing.T) {
	d := newDemo()
	if !d.SetDraft(SessionReview, "审查草稿") || !d.SetDraft(SessionMioMain, "主聊草稿") {
		t.Fatal("set drafts failed")
	}
	initial := d.UpdateFlowState()
	if initial.Phase != UpdateFlowIdle || initial.Outcome != UpdateOutcomeSuccess {
		t.Fatalf("initial flow = %+v", initial)
	}
	if !d.SetUpdateOutcome(UpdateOutcomeFailure) {
		t.Fatal("set failure outcome failed")
	}
	if !d.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("approve failed")
	}
	running := d.UpdateFlowState()
	if running.Phase != UpdateFlowRunning || running.Attempts != 1 || running.RequestID == "" {
		t.Fatalf("running flow = %+v", running)
	}
	req1 := running.RequestID
	if d.Update.CurrentVersion != "v0.3.16" || d.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("approval changed version before execution: %+v", d.Update)
	}
	if len(d.Update.Snapshots) != 3 {
		t.Fatalf("snapshots changed before execution: %d", len(d.Update.Snapshots))
	}
	if d.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("duplicate approve returned true")
	}
	if d.RetryUpdateExecution() {
		t.Fatal("retry while running returned true")
	}
	if d.SetUpdateOutcome(UpdateOutcomeSuccess) {
		t.Fatal("changed outcome while running")
	}
	if !d.CompleteUpdateExecution(req1) {
		t.Fatal("complete failure request returned false")
	}
	failed := d.UpdateFlowState()
	if failed.Phase != UpdateFlowFailed || failed.LastOutcome != UpdateOutcomeFailure || failed.LastError == "" {
		t.Fatalf("failed flow = %+v", failed)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("failure changed version: %+v", d.Update)
	}
	if s := d.Snapshot("v0.3.16"); s == nil || s.State != SnapshotCurrent {
		t.Fatalf("failure changed current snapshot: %+v", s)
	}
	if len(d.Update.Snapshots) != 3 {
		t.Fatalf("failure changed snapshots: %d", len(d.Update.Snapshots))
	}
	if d.CompleteUpdateExecution(req1) {
		t.Fatal("duplicate completion returned true")
	}
	task := d.Task("#14")
	if task == nil || !uftHasEvent(task.Timeline, "批准 正式环境热更新") ||
		!uftHasEvent(task.Timeline, "模拟热更新失败，版本保持 v0.3.16") {
		t.Fatalf("failure task timeline = %+v", task)
	}
	if got := uftCountEvent(task.Timeline, "模拟热更新失败，版本保持 v0.3.16"); got != 1 {
		t.Fatalf("failure event count = %d, want 1", got)
	}
	if !d.SetUpdateOutcome(UpdateOutcomeSuccess) {
		t.Fatal("set success outcome failed")
	}
	if !d.RetryUpdateExecution() {
		t.Fatal("retry after failure returned false")
	}
	retry := d.UpdateFlowState()
	if retry.Phase != UpdateFlowRunning || retry.Attempts != 2 || retry.RequestID == req1 {
		t.Fatalf("retry flow = %+v", retry)
	}
	req2 := retry.RequestID
	if d.CompleteUpdateExecution(req1) {
		t.Fatal("stale request completed after retry")
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.UpdateFlowState().Phase != UpdateFlowRunning {
		t.Fatalf("stale completion changed state: %+v", d.UpdateFlowState())
	}
	if !d.CompleteUpdateExecution(req2) {
		t.Fatal("complete retry returned false")
	}
	succeeded := d.UpdateFlowState()
	if succeeded.Phase != UpdateFlowSucceeded || succeeded.CompletedVersion != "v0.3.17" {
		t.Fatalf("succeeded flow = %+v", succeeded)
	}
	if d.Update.CurrentVersion != "v0.3.17" || d.Update.AvailableVersion != "" {
		t.Fatalf("success version = %+v", d.Update)
	}
	if s := d.Snapshot("v0.3.17"); s == nil || s.State != SnapshotCurrent {
		t.Fatalf("new current snapshot = %+v", s)
	}
	if s := d.Snapshot("v0.3.16"); s == nil || s.State != SnapshotRollback {
		t.Fatalf("previous snapshot = %+v", s)
	}
	if got := uftCountEvent(task.Timeline, "模拟热更新成功：已更新到 v0.3.17"); got != 1 {
		t.Fatalf("success event count = %d, want 1", got)
	}
	if d.CompleteUpdateExecution(req2) {
		t.Fatal("duplicate success completion returned true")
	}
	if d.Upgrade() {
		t.Fatal("Upgrade returned true with nothing available")
	}
	if !d.Rollback("v0.3.16") {
		t.Fatal("rollback to v0.3.16 failed")
	}
	rolled := d.UpdateFlowState()
	if rolled.Phase != UpdateFlowRolledBack || rolled.RolledBackVersion != "v0.3.16" {
		t.Fatalf("rolled back flow = %+v", rolled)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Snapshot("v0.3.17").State != SnapshotRollback {
		t.Fatalf("rollback version/snapshots = %+v", d.Update)
	}
	if d.CompleteUpdateExecution(req2) {
		t.Fatal("old request completed after rollback")
	}
	if !uftHasEvent(task.Timeline, "回退到 v0.3.16（本地模拟）") {
		t.Fatalf("rollback task event missing: %+v", task.Timeline)
	}
	if d.Draft(SessionReview) != "审查草稿" || d.Draft(SessionMioMain) != "主聊草稿" {
		t.Fatal("drafts lost in update flow")
	}
	title, sub := d.UpdateHeadline()
	if title != "v0.3.16 已回退运行" || !strings.Contains(sub, "本地模拟回退") {
		t.Fatalf("headline after rollback = %q / %q", title, sub)
	}
}

// TestUpdateFlowRejectSnoozeAndControlledOutcome 核对拒绝不执行、稍后共享且不
// 改审批、受控结果参数校验。
func TestUpdateFlowRejectSnoozeAndControlledOutcome(t *testing.T) {
	d := newDemo()
	if d.SetUpdateOutcome("invalid") {
		t.Fatal("invalid outcome accepted")
	}
	if !d.SetUpdateSnoozed(true) || !d.UpdateSnoozed() {
		t.Fatal("snooze failed")
	}
	if d.Approval(UpdateApprovalID).Status != ApprovalPending {
		t.Fatal("snooze changed approval status")
	}
	if !d.SetUpdateSnoozed(false) || d.UpdateSnoozed() {
		t.Fatal("restore reminder failed")
	}
	if !d.SetUpdateSnoozed(true) {
		t.Fatal("snooze again failed")
	}
	if !d.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("approve failed")
	}
	if d.UpdateSnoozed() {
		t.Fatal("approval did not clear snooze")
	}

	r := newDemo()
	if !r.SetUpdateSnoozed(true) {
		t.Fatal("reject setup snooze failed")
	}
	if !r.ResolveApproval(UpdateApprovalID, false) {
		t.Fatal("reject failed")
	}
	if f := r.UpdateFlowState(); f.Phase != UpdateFlowRejected {
		t.Fatalf("rejected flow = %+v", f)
	}
	if r.Update.CurrentVersion != "v0.3.16" || r.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("reject changed version: %+v", r.Update)
	}
	if r.RetryUpdateExecution() {
		t.Fatal("retry after reject returned true")
	}
	if r.ResolveApproval(UpdateApprovalID, false) {
		t.Fatal("duplicate reject returned true")
	}
	if task := r.Task("#14"); task == nil || !uftHasEvent(task.Timeline, "拒绝 正式环境热更新") {
		t.Fatalf("reject task event missing: %+v", task)
	}
}

// TestUpdateFlowJSONRecovery 核对 JSON 往返保留流程，旧存档缺 UpdateFlow 时补
// 默认状态，执行中重开后转为可重试失败；坏档空审批项不崩溃。
func TestUpdateFlowJSONRecovery(t *testing.T) {
	d := newDemo()
	d.SetDraft(SessionReview, "恢复草稿")
	d.SetUpdateOutcome(UpdateOutcomeFailure)
	if !d.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("approve failed")
	}
	req := d.UpdateFlow.RequestID
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal demo: %v", err)
	}
	var loaded Demo
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal demo: %v", err)
	}
	if loaded.Draft(SessionReview) != "恢复草稿" {
		t.Fatalf("draft lost in JSON roundtrip: %q", loaded.Draft(SessionReview))
	}
	if loaded.UpdateFlow.Phase != UpdateFlowRunning || loaded.UpdateFlow.RequestID != req {
		t.Fatalf("roundtrip flow = %+v", loaded.UpdateFlow)
	}
	view := loaded.UpdateFlowState()
	if view.Phase != UpdateFlowFailed || !strings.Contains(view.LastError, "中断") {
		t.Fatalf("reopen view = %+v, want retryable failure", view)
	}
	if loaded.Update.CurrentVersion != "v0.3.16" || loaded.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("reopen changed version: %+v", loaded.Update)
	}
	if loaded.CompleteUpdateExecution(req) {
		t.Fatal("old request completed after reopen")
	}
	if loaded.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("stale completion changed version: %+v", loaded.Update)
	}
	if !loaded.SetUpdateOutcome(UpdateOutcomeSuccess) {
		t.Fatal("set success after reopen failed")
	}
	if !loaded.RetryUpdateExecution() {
		t.Fatal("retry after reopen failed")
	}
	newReq := loaded.UpdateFlow.RequestID
	if newReq == "" || newReq == req {
		t.Fatalf("retry request id = %q, old = %q", newReq, req)
	}
	if !loaded.CompleteUpdateExecution(newReq) {
		t.Fatal("complete after reopen retry failed")
	}
	if loaded.Update.CurrentVersion != "v0.3.17" || loaded.Update.AvailableVersion != "" {
		t.Fatalf("reopen retry version = %+v", loaded.Update)
	}

	// 旧存档没有 UpdateFlow 字段：读取补默认，操作入口能正常开始。
	freshRaw, err := json.Marshal(newDemo())
	if err != nil {
		t.Fatalf("marshal fresh demo: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(freshRaw, &fields); err != nil {
		t.Fatalf("unmarshal fields: %v", err)
	}
	delete(fields, "UpdateFlow")
	oldRaw, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal old fields: %v", err)
	}
	var old Demo
	if err := json.Unmarshal(oldRaw, &old); err != nil {
		t.Fatalf("unmarshal old demo: %v", err)
	}
	oldView := old.UpdateFlowState()
	if oldView.Phase != UpdateFlowIdle || oldView.Outcome != UpdateOutcomeSuccess ||
		oldView.ApprovalID != UpdateApprovalID {
		t.Fatalf("old archive default flow = %+v", oldView)
	}
	if !old.NormalizeUpdateFlow() {
		t.Fatal("NormalizeUpdateFlow reported no change for missing flow")
	}
	if !old.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("old archive approve failed")
	}
	if f := old.UpdateFlowState(); f.Phase != UpdateFlowRunning || f.RequestID == "" {
		t.Fatalf("old archive flow after approve = %+v", f)
	}
	if !old.CompleteUpdateExecution(old.UpdateFlow.RequestID) {
		t.Fatal("old archive execution did not complete")
	}

	// 旧存档已批准但缺模拟执行记录（上面已批准的 raw）：转为可重试失败。
	var legacyApproved Demo
	if err := json.Unmarshal(raw, &legacyApproved); err != nil {
		t.Fatalf("unmarshal legacy approved: %v", err)
	}
	legacyApproved.UpdateFlow = UpdateFlow{}
	legacyApproved.Update.CurrentVersion = "v0.3.16"
	legacyApproved.Update.AvailableVersion = "v0.3.17"
	if f := legacyApproved.UpdateFlowState(); f.Phase != UpdateFlowFailed || f.LastError == "" {
		t.Fatalf("approved legacy archive flow = %+v", f)
	}

	// 不可信坏档里的空审批项不能引发崩溃。
	var bad Demo
	if err := json.Unmarshal([]byte(`{"Approvals":[null]}`), &bad); err != nil {
		t.Fatalf("unmarshal bad approvals: %v", err)
	}
	if bad.Approval(UpdateApprovalID) != nil {
		t.Fatal("bad approval lookup should be nil")
	}
	_ = bad.UpdateFlowState()
	bad.NormalizeUpdateFlow()
}

// TestUpdateFlowPage03KeyboardFailureRetry 用第 03 页真实控件走通：键盘选择失败，
// 批准后进入执行中且版本不变，失败后可重试成功，草稿保留。
func TestUpdateFlowPage03KeyboardFailureRetry(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()
	tr.Type("审查草稿保留")
	if err := tr.Focus("模拟失败"); err != nil {
		t.Fatalf("focus outcome failure: %v", err)
	}
	tr.Key(0, ui.KeyEnter)
	tr.Frame()
	if got := d.UpdateFlowState().Outcome; got != UpdateOutcomeFailure {
		t.Fatalf("keyboard outcome = %q, want failure", got)
	}
	if err := tr.Click("批准并热更新"); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowRunning || f.Attempts != 1 {
		t.Fatalf("flow after approve = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("approve changed version/snapshots: %+v", d.Update)
	}
	if !tr.HasText("模拟执行中 · 正在模拟应用 v0.3.17") {
		t.Errorf("running status missing: %q", tr.Texts())
	}
	if tr.HasText("重试模拟执行") {
		t.Error("retry shown while running")
	}
	tr.Advance(700 * time.Millisecond)
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowFailed {
		t.Fatalf("flow after failure = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("failure changed version/snapshots: %+v", d.Update)
	}
	for _, want := range []string{
		"模拟执行失败 · 版本保持 v0.3.16 · 插件校验未通过（本地模拟）",
		"重试模拟执行",
	} {
		if !tr.HasText(want) {
			t.Errorf("failure UI missing %q: %q", want, tr.Texts())
		}
	}
	if err := tr.Click("模拟成功"); err != nil {
		t.Fatalf("choose success: %v", err)
	}
	if err := tr.Click("重试模拟执行"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowRunning || f.Attempts != 2 {
		t.Fatalf("flow after retry = %+v", f)
	}
	tr.Advance(700 * time.Millisecond)
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowSucceeded {
		t.Fatalf("flow after retry success = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.17" || d.Update.AvailableVersion != "" {
		t.Fatalf("version after success = %+v", d.Update)
	}
	for _, want := range []string{
		"模拟执行成功 · 当前运行 v0.3.17，v0.3.16 可回退",
		"当前运行 v0.3.17，可在更新与审批队列回退到 v0.3.16",
	} {
		if !tr.HasText(want) {
			t.Errorf("success UI missing %q: %q", want, tr.Texts())
		}
	}
	if tr.HasText("重试模拟执行") || tr.HasText("批准并热更新") {
		t.Errorf("actions still shown after success: %q", tr.Texts())
	}
	if got := d.Draft(SessionReview); got != "审查草稿保留" {
		t.Errorf("draft after flow = %q, want preserved", got)
	}
	if task := d.Task("#14"); task == nil || !uftHasEvent(task.Timeline, "模拟热更新成功：已更新到 v0.3.17") {
		t.Errorf("task timeline missing success event: %+v", task)
	}
}

// TestUpdateFlowPage14WideQueueRollback 用第 14 页右栏队列走通失败、重试成功、
// 回退，核对草稿、任务详情与右栏工具保留；拒绝后隐藏页头主操作并提示状态。
func TestUpdateFlowPage14WideQueueRollback(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	d.SetDraft(SessionMioMain, "主聊草稿")
	d.SetDraft(SessionReview, "审查草稿")
	d.OpenSession(SessionBotMain)
	d.SelectPane(PaneFiles)
	d.OpenTask("#14")
	tr := p14TestPanel(a, 328, 900)
	if err := tr.Click("模拟失败"); err != nil {
		t.Fatalf("click outcome failure: %v", err)
	}
	if err := tr.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("approve in queue: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.UpdateFlowState().Phase != UpdateFlowRunning {
		t.Fatalf("queue approve state = %+v / %+v", d.Update, d.UpdateFlowState())
	}
	if !tr.HasText("模拟执行中 · 正在模拟应用 v0.3.17") {
		t.Errorf("queue running status missing: %q", tr.Texts())
	}
	tr.Advance(700 * time.Millisecond)
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowFailed {
		t.Fatalf("queue failure flow = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("queue failure changed version/snapshots: %+v", d.Update)
	}
	for _, want := range []string{"已批准", "模拟执行失败 · 版本保持 v0.3.16", "重试 #14 模拟热更新"} {
		if !tr.HasText(want) {
			t.Errorf("queue failure UI missing %q: %q", want, tr.Texts())
		}
	}
	if err := tr.Click("模拟成功"); err != nil {
		t.Fatalf("choose success: %v", err)
	}
	if err := tr.Click("重试 #14 模拟热更新"); err != nil {
		t.Fatalf("click queue retry: %v", err)
	}
	tr.Advance(700 * time.Millisecond)
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowSucceeded {
		t.Fatalf("queue retry flow = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.17" || d.Snapshot("v0.3.17").State != SnapshotCurrent {
		t.Fatalf("queue success version/snapshots = %+v", d.Update)
	}
	tr.Close()

	page := p14TestPage(a, 1200, 900)
	defer page.Close()
	if err := page.Click("回退到此版本 v0.3.16"); err != nil {
		t.Fatalf("open rollback confirm: %v", err)
	}
	if err := page.Click("确认回退 v0.3.16"); err != nil {
		t.Fatalf("confirm rollback: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Snapshot("v0.3.17").State != SnapshotRollback {
		t.Fatalf("rollback state = %+v", d.Update)
	}
	if !page.HasText("v0.3.16 已回退运行") {
		t.Errorf("rollback headline still says latest: %q", page.Texts())
	}
	if !page.HasText("已回退 · 当前运行 v0.3.16（本地模拟）") {
		t.Errorf("rollback flow status missing: %q", page.Texts())
	}
	if d.Draft(SessionMioMain) != "主聊草稿" || d.Draft(SessionReview) != "审查草稿" {
		t.Fatal("drafts lost across page 14 flow")
	}
	if d.ActiveSession() == nil || d.ActiveSession().PaneTab != PaneFiles {
		t.Fatalf("pane tool lost: %+v", d.ActiveSession())
	}
	if d.TaskID != "#14" {
		t.Fatalf("selected task lost: %q", d.TaskID)
	}
	task := d.Task("#14")
	if task == nil || !uftHasEvent(task.Timeline, "模拟热更新失败，版本保持 v0.3.16") ||
		!uftHasEvent(task.Timeline, "模拟热更新成功：已更新到 v0.3.17") ||
		!uftHasEvent(task.Timeline, "回退到 v0.3.16（本地模拟）") {
		t.Fatalf("task timeline events = %+v", task)
	}

	// 拒绝路径：提示拒绝状态并隐藏页头主操作。
	b := NewApp()
	bd := b.Demo()
	panel := p14TestPanel(b, 328, 900)
	if err := panel.Click("拒绝 #14 正式环境热更新"); err != nil {
		t.Fatalf("reject in queue: %v", err)
	}
	panel.Close()
	if bd.Approval(UpdateApprovalID).Status != ApprovalRejected || bd.UpdateFlowState().Phase != UpdateFlowRejected {
		t.Fatalf("reject state = %+v / %+v", bd.Approval(UpdateApprovalID), bd.UpdateFlowState())
	}
	if bd.Update.CurrentVersion != "v0.3.16" || bd.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("reject changed version: %+v", bd.Update)
	}
	rejPage := p14TestPage(b, 1200, 900)
	defer rejPage.Close()
	if _, ok := rejPage.Find("升级并热更新"); ok {
		t.Error("rejected update still offers the header upgrade action")
	}
	if !rejPage.HasText("热更新已拒绝，未执行模拟安装") || !rejPage.HasText("已拒绝 · 未进入模拟执行") {
		t.Errorf("rejected state missing: %q", rejPage.Texts())
	}
}

// TestUpdateFlowPage14NarrowFailureRetry 在 390×844 窄窗用内联待批事项走通失败
// 与重试成功，核对控件在窗口内。
func TestUpdateFlowPage14NarrowFailureRetry(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p14TestPage(a, 390, 844)
	defer tr.Close()
	if err := tr.Click("模拟失败"); err != nil {
		t.Fatalf("narrow choose failure: %v", err)
	}
	if err := tr.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("narrow approve: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.UpdateFlowState().Phase != UpdateFlowRunning {
		t.Fatalf("narrow approve state = %+v / %+v", d.Update, d.UpdateFlowState())
	}
	tr.Advance(700 * time.Millisecond)
	if f := d.UpdateFlowState(); f.Phase != UpdateFlowFailed {
		t.Fatalf("narrow failure flow = %+v", f)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("narrow failure changed version/snapshots: %+v", d.Update)
	}
	if !tr.HasText("模拟执行失败 · 版本保持 v0.3.16") {
		t.Errorf("narrow failure status missing: %q", tr.Texts())
	}
	if err := tr.Click("模拟成功"); err != nil {
		t.Fatalf("narrow choose success: %v", err)
	}
	if err := tr.Click("重试 #14 模拟热更新"); err != nil {
		t.Fatalf("narrow retry: %v", err)
	}
	tr.Advance(700 * time.Millisecond)
	if d.Update.CurrentVersion != "v0.3.17" {
		t.Fatalf("narrow retry version = %+v", d.Update)
	}
	if !tr.HasText("模拟执行成功 · 当前运行 v0.3.17，v0.3.16 可回退") {
		t.Errorf("narrow success missing: %q", tr.Texts())
	}
	if u := tr.Untracked(); len(u) != 0 {
		t.Errorf("narrow untracked reads: %v", u)
	}
}

// TestUpdateFlowPage18SharedRetry 核对第 18 页共享稍后与批准后模拟执行失败、
// 重试成功状态。
func TestUpdateFlowPage18SharedRetry(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	defer tt.Close()
	d := a.Demo()
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	if !d.UpdateSnoozed() || d.Approval(UpdateApprovalID).Status != ApprovalPending {
		t.Fatalf("snooze state = %v / %+v", d.UpdateSnoozed(), d.Approval(UpdateApprovalID))
	}
	if !tt.HasExactText("已稍后提醒 · 仍待确认") {
		t.Errorf("snooze note missing: %q", tt.Texts())
	}
	if !d.SetUpdateOutcome(UpdateOutcomeFailure) {
		t.Fatal("set failure outcome failed")
	}
	tt.Frame()
	if err := tt.Click("批准热更新"); err != nil {
		t.Fatalf("click approve on page 18: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.UpdateFlowState().Phase != UpdateFlowRunning {
		t.Fatalf("page 18 approve state = %+v / %+v", d.Update, d.UpdateFlowState())
	}
	if !tt.HasText("模拟执行中（本地演示：未执行任何命令）") {
		t.Errorf("page 18 running note missing: %q", tt.Texts())
	}
	tt.Advance(700 * time.Millisecond)
	if d.UpdateFlowState().Phase != UpdateFlowFailed || d.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("page 18 failure state = %+v / %+v", d.UpdateFlowState(), d.Update)
	}
	for _, want := range []string{"热更新模拟失败", "模拟执行失败：版本保持 v0.3.16（本地模拟）", "重试模拟执行", "本地模拟执行失败：版本保持 v0.3.16"} {
		if !tt.HasText(want) {
			t.Errorf("page 18 failure UI missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("现等待你在电脑或手机上点「批准热更新」") {
		t.Errorf("page 18 still waits for approval after failure: %q", tt.Texts())
	}
	if !d.SetUpdateOutcome(UpdateOutcomeSuccess) {
		t.Fatal("set success outcome failed")
	}
	tt.Frame()
	if err := tt.Click("重试模拟执行"); err != nil {
		t.Fatalf("page 18 retry: %v", err)
	}
	tt.Advance(700 * time.Millisecond)
	if d.Update.CurrentVersion != "v0.3.17" || d.UpdateFlowState().Phase != UpdateFlowSucceeded {
		t.Fatalf("page 18 success state = %+v / %+v", d.Update, d.UpdateFlowState())
	}
	for _, want := range []string{"热更新已完成", "模拟执行成功：已更新到 v0.3.17（本地模拟）", "本地模拟执行成功：已更新到 v0.3.17"} {
		if !tt.HasText(want) {
			t.Errorf("page 18 success UI missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("现等待你在电脑或手机上点「批准热更新」") {
		t.Errorf("page 18 still waits for approval after success: %q", tt.Texts())
	}
	if tt.HasText("重试模拟执行") {
		t.Error("page 18 retry still shown after success")
	}
}

// TestUpdateFlowPage08ToastFollowsFailureAndRetry 核对第 08 页更新提示随模拟
// 执行失败显示重试，并随重试成功消失。
func TestUpdateFlowPage08ToastFollowsFailureAndRetry(t *testing.T) {
	a, tt := p08Open(t)
	defer tt.Close()
	d := a.Demo()
	if !d.SetUpdateOutcome(UpdateOutcomeFailure) {
		t.Fatal("set failure outcome failed")
	}
	if !updateFlowApprove(a, UpdateApprovalID) {
		t.Fatal("start update flow failed")
	}
	tt.Frame()
	if !tt.HasText("正在模拟执行 v0.3.17") {
		t.Errorf("running toast missing: %q", tt.Texts())
	}
	tt.Advance(700 * time.Millisecond)
	for _, want := range []string{"v0.3.17 更新失败", " · 版本保持 v0.3.16", "重试", "查看更新"} {
		if !tt.HasText(want) {
			t.Errorf("failed toast missing %q: %q", want, tt.Texts())
		}
	}
	if d.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("page 08 failure changed version: %+v", d.Update)
	}
	if !d.SetUpdateOutcome(UpdateOutcomeSuccess) {
		t.Fatal("set success outcome failed")
	}
	tt.Frame()
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("toast retry: %v", err)
	}
	tt.Advance(700 * time.Millisecond)
	if d.Update.CurrentVersion != "v0.3.17" || d.UpdateFlowState().Phase != UpdateFlowSucceeded {
		t.Fatalf("toast retry state = %+v / %+v", d.Update, d.UpdateFlowState())
	}
	if tt.HasText("v0.3.17 可用") || tt.HasExactText("重试") || tt.HasText("v0.3.17 更新失败") {
		t.Errorf("toast still shows after success: %q", tt.Texts())
	}
}

// TestUpdateFlowPage08ToastHiddenAfterReject 核对在 14 页拒绝热更新后，经 08
// 命令面板不再显示待处理更新提示（可用/稍后/查看更新）。
func TestUpdateFlowPage08ToastHiddenAfterReject(t *testing.T) {
	a := NewApp()
	a.GoTo(14)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if err := tt.Click("拒绝 #14 正式环境热更新"); err != nil {
		t.Fatalf("reject on page 14: %v", err)
	}
	if a.Demo().Approval(UpdateApprovalID).Status != ApprovalRejected {
		t.Fatalf("approval = %+v, want rejected", a.Demo().Approval(UpdateApprovalID))
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != 14 {
		t.Fatalf("Ctrl+K changed page to %d, want 14", a.Page())
	}
	if !tt.Focused(p08SearchLabel) {
		t.Fatal("Ctrl+K did not focus the in-place command search")
	}
	if p08ToastShown(a, p08StateFor(a)) {
		t.Error("update toast still shown after rejection")
	}
	for _, gone := range []string{"稍后", "查看更新"} {
		if tt.HasExactText(gone) {
			t.Errorf("rejected update still offers %q in page 08", gone)
		}
	}
	if tt.HasText("修复终端缩放") {
		t.Errorf("rejected update toast text still shows: %q", tt.Texts())
	}
}

// TestUpdateFlowCaptureFailure 只在设置 MIO_CAPTURE_UPDATE_FLOW 时运行：整窗
// 1440×900 打开第 14 页，选模拟失败并批准，跨过模拟时长后写出失败态 PNG。
func TestUpdateFlowCaptureFailure(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_UPDATE_FLOW")
	if out == "" {
		t.Skip("set MIO_CAPTURE_UPDATE_FLOW=<path.png> to write the issue 131 screenshot")
	}
	a := NewApp()
	a.startAt(14)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if err := tt.Click("模拟失败"); err != nil {
		t.Fatalf("choose simulated failure: %v", err)
	}
	if err := tt.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("approve in queue: %v", err)
	}
	tt.Advance(700 * time.Millisecond)
	if a.Demo().UpdateFlowState().Phase != UpdateFlowFailed {
		t.Fatalf("flow = %+v, want failed", a.Demo().UpdateFlowState())
	}
	if !tt.HasText("模拟执行失败 · 版本保持 v0.3.16") || !tt.HasText("重试 #14 模拟热更新") {
		t.Fatalf("failure state missing: %q", tt.Texts())
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture directory: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture file: %v", err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture file: %v", err)
	}
}

// TestUpdateFlowDemoCopyTracksVersions 核对 03 页审批前后明确本地演示不执行
// 命令，回退说明按当前与目标版本动态生成，旧档中的样例文案不再误导。
func TestUpdateFlowDemoCopyTracksVersions(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()
	for _, want := range []string{
		"这里只做本地模拟：批准后进入模拟执行，不执行真实命令，也不改动正式环境，只有模拟成功才更新版本与快照。",
		"本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境",
		"模拟成功后才更新到 v0.3.17 并保留 v0.3.16 可回退，失败保持 v0.3.16 不变",
	} {
		if !tr.HasText(want) {
			t.Errorf("default copy missing %q: %q", want, tr.Texts())
		}
	}
	for _, gone := range []string{"该操作会改动正式环境", "失败可一键恢复", "保留上一版 v0.3.15"} {
		if tr.HasText(gone) {
			t.Errorf("misleading copy remains %q", gone)
		}
	}
	// 模拟旧档里不同的版本与旧样例回退说明：界面按字段动态显示。
	tr.Close()
	d.Update.CurrentVersion = "v0.4.1"
	d.Update.AvailableVersion = "v0.4.2"
	d.Approval(UpdateApprovalID).RollbackNote = "保留上一版 v0.3.15（失败可一键恢复）"
	d.Approval(UpdateApprovalID).Hint = "批准前不会写入正式环境"
	if sess := d.Session(SessionReview); sess != nil {
		for _, m := range sess.Messages {
			for i := range m.Blocks {
				if m.Blocks[i].Kind == BlockProse {
					m.Blocks[i].Text = p03LegacyProse
				}
			}
		}
	}
	a.DemoChanged()
	old := p03TestPage(a, 1200, 900)
	defer old.Close()
	if !old.HasText("模拟成功后才更新到 v0.4.2 并保留 v0.4.1 可回退，失败保持 v0.4.1 不变") {
		t.Errorf("dynamic version note missing for old archive: %q", old.Texts())
	}
	if !old.HasText("本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境") {
		t.Errorf("old archive hint not replaced: %q", old.Texts())
	}
	for _, gone := range []string{"保留上一版 v0.3.15", "批准前不会写入正式环境", "该操作会改动正式环境"} {
		if old.HasText(gone) {
			t.Errorf("old misleading sample copy shown %q: %q", gone, old.Texts())
		}
	}
	if !old.HasText("这里只做本地模拟：批准后进入模拟执行，不执行真实命令，也不改动正式环境") {
		t.Errorf("legacy prose not replaced: %q", old.Texts())
	}
}
