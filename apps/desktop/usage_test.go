package main

// #143 · 共享用量台账、预算策略与页面交互测试。
// 全部使用本地合成数据与临时目录，不读写真实配置、模型或会话。

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func usageTask(t *testing.T, d *Demo, title, ownerID, sessionID string) *Task {
	t.Helper()
	task := d.CreateTaskFlow(title, ownerID, sessionID)
	if task == nil {
		t.Fatalf("CreateTaskFlow(%q, %q, %q) returned nil", title, ownerID, sessionID)
	}
	return task
}

func TestUsageDefaultsSummaryAndCost(t *testing.T) {
	d := newDemo()
	l := d.UsageState()
	if l.MonthlyBudgetTokens != DefaultMonthlyBudgetTokens || l.DefaultTaskBudgetTokens != DefaultTaskBudgetTokens {
		t.Fatalf("默认预算 = %d / %d，期望 %d / %d", l.MonthlyBudgetTokens, l.DefaultTaskBudgetTokens,
			DefaultMonthlyBudgetTokens, DefaultTaskBudgetTokens)
	}
	if l.Month != UsageDemoMonth {
		t.Fatalf("默认月份 = %q，期望 %q", l.Month, UsageDemoMonth)
	}
	st := d.MonthlyBudgetStatus()
	if st.UsedTokens != 12_600_000 || st.LimitTokens != 30_000_000 || st.Percent != 42 || st.State != BudgetStateOK {
		t.Fatalf("月度状态 = %+v，期望 12.6M/30M 42%% ok", st)
	}
	if st.Held || st.Released || st.Hold != nil {
		t.Fatalf("默认不应有预算暂停：%+v", st)
	}
	sum := d.UsageMonthlySummary()
	if sum.Calls != 5 || sum.Failed != 0 || sum.TotalTokens != 12_600_000 ||
		sum.PromptTokens+sum.CompletionTokens != sum.TotalTokens || sum.CostMicros <= 0 || sum.DurationMs <= 0 {
		t.Fatalf("月度汇总 = %+v", sum)
	}
	if sum.ManualCalls != 1 || sum.BackgroundCalls != 4 {
		t.Fatalf("默认手动/后台调用 = %d/%d，期望 1/4", sum.ManualCalls, sum.BackgroundCalls)
	}
	if len(sum.Models) != 3 || len(sum.Efforts) == 0 {
		t.Fatalf("默认模型/推理汇总 = %v / %v", sum.Models, sum.Efforts)
	}
	chat, exec, review := d.UsageCategoryTotals()
	if chat != 4_100_000 || exec != 5_700_000 || review != 2_800_000 {
		t.Fatalf("分类用量 = %d/%d/%d，期望 4.1M/5.7M/2.8M", chat, exec, review)
	}

	if got := d.UsageSummaryForSession(SessionMioMain); got.TotalTokens != 4_100_000 || got.Calls != 1 {
		t.Errorf("Mio 会话汇总 = %+v", got)
	}
	if got := d.UsageSummaryForSession(SessionDev); got.TotalTokens != 5_700_000 || got.Calls != 2 {
		t.Errorf("开发会话汇总 = %+v", got)
	}
	if got := d.UsageSummaryForSession(SessionReview); got.TotalTokens != 2_800_000 || got.Calls != 2 {
		t.Errorf("审查会话汇总 = %+v", got)
	}
	if got := d.UsageSummaryForProject(ContactBotID); got.TotalTokens != 8_500_000 || got.Calls != 4 {
		t.Errorf("项目汇总 = %+v", got)
	}
	ts := d.UsageTaskSummary("#12")
	if ts.Summary.TotalTokens != 8_500_000 || ts.Summary.Calls != 4 {
		t.Fatalf("任务 #12 汇总 = %+v", ts.Summary)
	}
	if ts.ReworkRounds != 1 || ts.ReviewRounds != 2 || ts.ReviewReturned != 1 || ts.ReviewPassed != 1 {
		t.Fatalf("任务 #12 追溯计数 = rework %d review %d returned %d passed %d",
			ts.ReworkRounds, ts.ReviewRounds, ts.ReviewReturned, ts.ReviewPassed)
	}
	if len(ts.Rounds) != 2 {
		t.Fatalf("任务 #12 轮次 = %d，期望 2", len(ts.Rounds))
	}
	if ts.Rounds[0].Round != 1 || ts.Rounds[0].Rework || ts.Rounds[0].ReviewResult != "return" {
		t.Fatalf("第 1 轮追溯 = %+v", ts.Rounds[0])
	}
	if ts.Rounds[1].Round != 2 || !ts.Rounds[1].Rework || ts.Rounds[1].ReviewResult != "pass" {
		t.Fatalf("第 2 轮追溯 = %+v", ts.Rounds[1])
	}
	// 逐条记录都带模型、推理、耗时、模拟 Token 与估算费用。
	for _, r := range d.UsageRecords() {
		if r == nil || r.Model == "" || r.Effort == "" || r.DurationMs <= 0 ||
			r.TotalTokens <= 0 || r.CostMicros <= 0 || !r.Estimated {
			t.Fatalf("记录缺少计量字段：%+v", r)
		}
		if !usageRecordSucceeded(r) {
			t.Fatalf("默认不应有失败记录：%+v", r)
		}
	}
	// 按会话与项目汇总包含模型与推理显示。
	sessions := d.SessionUsageSummaries()
	projects := d.ProjectUsageSummaries()
	if len(sessions) != 3 || len(projects) != 1 {
		t.Fatalf("会话/项目汇总数量 = %d/%d", len(sessions), len(projects))
	}
	if !strings.Contains(UsageSummaryModelsText(projects[0].Summary), "GPT-5") {
		t.Errorf("项目模型文本 = %q", UsageSummaryModelsText(projects[0].Summary))
	}
}

func TestUsageTaskRoundsDedupeAndRestart(t *testing.T) {
	d := newDemo()
	devCfg, _ := d.ResolveSessionModel(SessionDev)
	reviewCfg, _ := d.ResolveSessionModel(SessionReview)

	task := usageTask(t, d, "核对预算提醒", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatal("第一轮模拟执行失败")
	}
	recs := d.UsageRecordsForTask(task.ID)
	if len(recs) != 1 {
		t.Fatalf("执行后任务记录 = %d，期望 1", len(recs))
	}
	execRec := recs[0]
	if execRec.Round != 1 || execRec.Phase != UsagePhaseExecution || execRec.Model != devCfg.Model ||
		execRec.Effort != devCfg.Effort || execRec.SessionID != SessionDev || execRec.ProjectID != ContactBotID ||
		execRec.TaskID != normalizeTaskID(task.ID) || !execRec.Background || execRec.Manual ||
		execRec.DurationMs <= 0 || execRec.TotalTokens <= 0 || execRec.CostMicros <= 0 || !execRec.Estimated {
		t.Fatalf("执行记录 = %+v", execRec)
	}
	// 重复模拟提交不追加用量。
	rev := d.Revision()
	if !d.SimulateTaskExecution(task.ID) || d.Revision() != rev {
		t.Fatal("重复模拟执行应幂等")
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 1 {
		t.Fatalf("重复执行后记录 = %d，期望 1", got)
	}

	// 第一轮审查退回，第二轮返工与复审都逐轮累计。
	if !d.ReviewTask(task.ID, 1, false, "缺少失败请求覆盖") {
		t.Fatal("第一轮审查退回失败")
	}
	if task.Round != 2 || task.Status != TaskDoing {
		t.Fatalf("退回后任务 = round %d status %q", task.Round, task.Status)
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 2 {
		t.Fatalf("审查后退回记录 = %d，期望 2", got)
	}
	review1 := d.UsageRecordsForTask(task.ID)[1]
	if review1.Phase != UsagePhaseReview || review1.Round != 1 || review1.Verdict != "return" ||
		review1.Model != reviewCfg.Model || review1.Effort != reviewCfg.Effort || !review1.Background {
		t.Fatalf("第一轮审查记录 = %+v", review1)
	}
	if !d.SimulateTaskExecution(task.ID) {
		t.Fatal("第二轮返工模拟执行失败")
	}
	recs = d.UsageRecordsForTask(task.ID)
	if len(recs) != 3 || recs[2].Round != 2 || recs[2].Phase != UsagePhaseRework || recs[2].SessionID != SessionDev {
		t.Fatalf("第二轮返工记录 = %+v", recs)
	}
	if !d.ReviewTask(task.ID, 2, true, "复审通过") {
		t.Fatal("第二轮复审失败")
	}
	recs = d.UsageRecordsForTask(task.ID)
	if len(recs) != 4 {
		t.Fatalf("两轮完成记录 = %d，期望 4", len(recs))
	}
	last := recs[3]
	if last.Round != 2 || last.Phase != UsagePhaseReview || last.Verdict != "pass" {
		t.Fatalf("第二轮复审记录 = %+v", last)
	}
	ts := d.UsageTaskSummary(task.ID)
	if ts.ReworkRounds != 1 || ts.ReviewRounds != 2 || ts.ReviewReturned != 1 || ts.ReviewPassed != 1 {
		t.Fatalf("任务追溯 = %+v", ts)
	}
	wantTokens := execRec.TotalTokens + review1.TotalTokens + recs[2].TotalTokens + last.TotalTokens
	if ts.Summary.TotalTokens != wantTokens || ts.Summary.Calls != 4 {
		t.Fatalf("任务汇总 = %+v，期望 %d tokens / 4 次", ts.Summary, wantTokens)
	}
	if ts.Summary.CostMicros != execRec.CostMicros+review1.CostMicros+recs[2].CostMicros+last.CostMicros {
		t.Fatalf("任务费用未逐轮累加：%+v", ts.Summary)
	}

	// 重复审查和重复模拟不重复计费。
	rev = d.Revision()
	if !d.ReviewTask(task.ID, 2, true, "复审通过") || d.Revision() != rev {
		t.Fatal("重复复审应幂等")
	}
	if !d.SimulateTaskExecution(task.ID) || d.Revision() != rev {
		t.Fatal("审查通过后重复模拟应幂等")
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 4 {
		t.Fatalf("重复结论后记录 = %d，期望 4", got)
	}

	// 重启（JSON 往返）后记录与汇总一致，不重复计算。
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var restored Demo
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	restored.NormalizeProjectState()
	if got := len(restored.UsageRecordsForTask(task.ID)); got != 4 {
		t.Fatalf("恢复后记录 = %d，期望 4", got)
	}
	if got := restored.UsageTaskSummary(task.ID); got.Summary.TotalTokens != wantTokens || got.Summary.CostMicros != ts.Summary.CostMicros {
		t.Fatalf("恢复后汇总 = %+v", got.Summary)
	}
	restRev := restored.Revision()
	if !restored.ReviewTask(task.ID, 2, true, "复审通过") || restored.Revision() != restRev {
		t.Fatal("恢复后重复复审应幂等")
	}
	if !restored.SimulateTaskExecution(task.ID) || restored.Revision() != restRev {
		t.Fatal("恢复后重复模拟应幂等")
	}
	if got := len(restored.UsageRecordsForTask(task.ID)); got != 4 {
		t.Fatalf("恢复后重复调用记录 = %d，期望 4", got)
	}
	// 同一请求编号在恢复后再次提交成功也只保留一次。
	beforeRest := restored.UsageMonthlySummary()
	rec, dec := restored.RecordUsageCall(UsageCall{
		RequestID: execRec.RequestID, SessionID: execRec.SessionID, ProjectID: execRec.ProjectID,
		TaskID: execRec.TaskID, Round: 1, Role: execRec.Role, Phase: execRec.Phase,
		Background: true, PromptTokens: 999, CompletionTokens: 1,
	})
	if !dec.Duplicate || rec == nil || rec.TotalTokens != execRec.TotalTokens {
		t.Fatalf("恢复后重复请求应返回原记录：%+v / %+v", rec, dec)
	}
	if got := restored.UsageMonthlySummary(); got.TotalTokens != beforeRest.TotalTokens || got.Calls != beforeRest.Calls {
		t.Fatalf("恢复后重复请求改变了汇总：%+v -> %+v", beforeRest, got)
	}
}

func TestUsageDuplicateAndFailedRequests(t *testing.T) {
	d := newDemo()
	base := d.UsageMonthlySummary()
	call := UsageCall{
		RequestID: "manual:req-ok", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseChat, Manual: true, Background: false,
	}
	rec, dec := d.RecordUsageCall(call)
	if !dec.Allowed || dec.Duplicate || rec == nil || rec.Failed {
		t.Fatalf("首次记账 = %+v / %+v", rec, dec)
	}
	mioCfg, _ := d.ResolveSessionModel(SessionMioMain)
	if rec.Model != mioCfg.Model || rec.Effort != mioCfg.Effort || rec.TotalTokens <= 0 ||
		rec.CostMicros <= 0 || rec.DurationMs <= 0 || !rec.Manual || rec.Background {
		t.Fatalf("记录字段 = %+v，期望模型 %+v", rec, mioCfg)
	}
	afterOne := d.UsageMonthlySummary()
	if afterOne.Calls != base.Calls+1 || afterOne.TotalTokens != base.TotalTokens+rec.TotalTokens ||
		afterOne.CostMicros != base.CostMicros+rec.CostMicros {
		t.Fatalf("一次记账汇总 = %+v", afterOne)
	}

	// 同一请求编号重复成功：忽略，不再累计。
	dup, dupDec := d.RecordUsageCall(call)
	if !dupDec.Allowed || !dupDec.Duplicate || dup == nil || dup.TotalTokens != rec.TotalTokens {
		t.Fatalf("重复请求结果 = %+v / %+v", dup, dupDec)
	}
	if got := d.UsageMonthlySummary(); got.Calls != afterOne.Calls || got.TotalTokens != afterOne.TotalTokens ||
		got.CostMicros != afterOne.CostMicros || got.DurationMs != afterOne.DurationMs {
		t.Fatalf("重复请求改变汇总：%+v -> %+v", afterOne, got)
	}
	recordCount := len(d.UsageRecords())

	// 失败请求保留失败记录，但不计 Token、费用和调用次数。
	failedCall := UsageCall{
		RequestID: "manual:req-failed", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseChat, Manual: true, Failed: true, FailureReason: "模拟超时",
	}
	failedRec, failedDec := d.RecordUsageCall(failedCall)
	if !failedDec.Allowed || failedRec == nil || !failedRec.Failed || failedRec.TotalTokens != 0 ||
		failedRec.CostMicros != 0 || failedRec.Estimated || failedRec.FailureReason != "模拟超时" {
		t.Fatalf("失败记录 = %+v / %+v", failedRec, failedDec)
	}
	if len(d.UsageRecords()) != recordCount+1 {
		t.Fatalf("失败记录未保留：%d", len(d.UsageRecords()))
	}
	afterFail := d.UsageMonthlySummary()
	if afterFail.Calls != afterOne.Calls || afterFail.Failed != afterOne.Failed+1 ||
		afterFail.TotalTokens != afterOne.TotalTokens || afterFail.CostMicros != afterOne.CostMicros ||
		afterFail.Attempts != afterOne.Attempts+1 {
		t.Fatalf("失败请求改变计费汇总：%+v -> %+v", afterOne, afterFail)
	}
	// 重复失败请求不新增记录。
	failedDup, failedDupDec := d.RecordUsageCall(failedCall)
	if !failedDupDec.Duplicate || failedDup == nil || !failedDup.Failed {
		t.Fatalf("重复失败请求 = %+v / %+v", failedDup, failedDupDec)
	}
	if len(d.UsageRecords()) != recordCount+1 {
		t.Fatalf("重复失败请求新增了记录：%d", len(d.UsageRecords()))
	}

	// 同一请求编号失败后成功重试：替换失败记录，只计一次。
	retryCall := failedCall
	retryCall.Failed = false
	retryCall.FailureReason = ""
	retryRec, retryDec := d.RecordUsageCall(retryCall)
	if !retryDec.Allowed || retryDec.Duplicate || retryRec == nil || retryRec.Failed ||
		retryRec.TotalTokens <= 0 || retryRec.CostMicros <= 0 || retryRec.RequestID != failedCall.RequestID {
		t.Fatalf("失败重试记录 = %+v / %+v", retryRec, retryDec)
	}
	if len(d.UsageRecords()) != recordCount+1 {
		t.Fatalf("失败后成功重试应替换而非追加记录：%d", len(d.UsageRecords()))
	}
	afterRetry := d.UsageMonthlySummary()
	if afterRetry.Failed != afterOne.Failed || afterRetry.Calls != afterOne.Calls+1 ||
		afterRetry.TotalTokens != afterOne.TotalTokens+retryRec.TotalTokens ||
		afterRetry.Attempts != afterOne.Attempts+1 {
		t.Fatalf("重试后汇总 = %+v", afterRetry)
	}
	// 重试成功后再次重复：忽略。
	again, againDec := d.RecordUsageCall(retryCall)
	if !againDec.Duplicate || again == nil || again.TotalTokens != retryRec.TotalTokens {
		t.Fatalf("重试成功后重复请求 = %+v / %+v", again, againDec)
	}
	if got := d.UsageMonthlySummary(); got.TotalTokens != afterRetry.TotalTokens || got.Calls != afterRetry.Calls {
		t.Fatalf("重复成功请求改变汇总：%+v -> %+v", afterRetry, got)
	}
}

func TestUsageMonthlyBudgetPolicyManualVsBackground(t *testing.T) {
	d := newDemo()
	if err := d.SetMonthlyBudgetTokens(13_000_000); err != nil {
		t.Fatal(err)
	}
	st := d.MonthlyBudgetStatus()
	if st.State != BudgetStateWarn || st.Percent != 96 || st.Held {
		t.Fatalf("80%% 提醒状态 = %+v", st)
	}
	rem := d.UsageReminder()
	if rem.Level != UsageLevelWarn || !strings.Contains(rem.Text, "本月用量已达 96%") ||
		!strings.Contains(rem.Text, "12.6M / 13M") {
		t.Fatalf("80%% 提醒 = %+v", rem)
	}
	// 80% 只提醒，不阻止后台。
	warnCall := UsageCall{
		RequestID: "bg:under-limit", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseBackground, Background: true, PromptTokens: 100, CompletionTokens: 10,
	}
	if rec, dec := d.RecordUsageCall(warnCall); !dec.Allowed || rec == nil || rec.TotalTokens != 110 {
		t.Fatalf("80%% 时后台请求应允许：%+v / %+v", rec, dec)
	}
	if len(d.ActiveBudgetHolds()) != 0 {
		t.Fatal("80% 时不应创建暂停")
	}
	// 关闭 80% 提醒后不再提示，但状态仍为 warning。
	cfg := d.ensureModelConfig()
	cfg.Remind80 = false
	d.Touch()
	if rem := d.UsageReminder(); rem.Text != "" {
		t.Fatalf("关闭提醒后仍有提醒：%+v", rem)
	}
	cfg.Remind80 = true
	d.Touch()

	// 调低月度预算到已超限：已有用量超限，不自动创建暂停直到下一步检查。
	if err := d.SetMonthlyBudgetTokens(12_000_000); err != nil {
		t.Fatal(err)
	}
	st = d.MonthlyBudgetStatus()
	if st.State != BudgetStateExceeded || st.Percent != 105 {
		t.Fatalf("超限状态 = %+v", st)
	}
	if rem := d.UsageReminder(); rem.Level != UsageLevelError || !strings.Contains(rem.Text, "已超出预算") {
		t.Fatalf("超限提醒 = %+v", rem)
	}
	beforeBlock := d.UsageMonthlySummary()
	task := usageTask(t, d, "后台预算阻断", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("开始任务失败")
	}
	if d.SimulateTaskExecution(task.ID) {
		t.Fatal("月度超限时后台任务执行应被阻止")
	}
	if task.Status != TaskDoing {
		t.Fatalf("被阻止后任务状态 = %q，期望进行中", task.Status)
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 0 {
		t.Fatalf("被阻止的请求不应记用量：%d", got)
	}
	if got := d.UsageMonthlySummary(); got.TotalTokens != beforeBlock.TotalTokens || got.Calls != beforeBlock.Calls {
		t.Fatalf("被阻止请求改变汇总：%+v -> %+v", beforeBlock, got)
	}
	holds := d.ActiveBudgetHolds()
	if len(holds) != 1 || holds[0].Scope != BudgetScopeMonth || !holds[0].Active ||
		!strings.Contains(holds[0].Reason, "月度预算已超出上限") {
		t.Fatalf("超限暂停记录 = %+v", holds)
	}
	blocked := d.TaskExecutionBudgetBlocked(task.ID)
	if !strings.Contains(blocked, "月度预算已超出上限") {
		t.Fatalf("任务阻断原因 = %q", blocked)
	}
	// 手动请求（日常对话与手动触发）仍可继续，并继续记入手动用量。
	manualRec, manualDec := d.SimulateChatUsage(SessionMioMain, "manual:over-budget")
	if !manualDec.Allowed || manualRec == nil || manualRec.Failed || !manualRec.Manual || manualRec.Background {
		t.Fatalf("超限时手动对话应允许：%+v / %+v", manualRec, manualDec)
	}
	manualBgCall := UsageCall{
		RequestID: "manual:trigger", SessionID: SessionDev, Role: RoleExecutor,
		Phase: UsagePhaseManual, Manual: true, Background: false,
	}
	if rec, dec := d.RecordUsageCall(manualBgCall); !dec.Allowed || rec == nil || !rec.Manual || rec.Background {
		t.Fatalf("超限时手动触发应允许：%+v / %+v", rec, dec)
	}
	if task.Status != TaskDoing {
		t.Fatalf("手动请求不应改变任务状态：%q", task.Status)
	}

	// 调高预算不会自动解除暂停；调高后仍被已生效的暂停阻止。
	if err := d.SetMonthlyBudgetTokens(40_000_000); err != nil {
		t.Fatal(err)
	}
	if d.MonthlyBudgetStatus().State != BudgetStateOK {
		t.Fatalf("调高预算后状态 = %+v", d.MonthlyBudgetStatus())
	}
	if len(d.ActiveBudgetHolds()) != 1 {
		t.Fatal("调高预算不应自动解除暂停")
	}
	afterRaise := warnCall
	afterRaise.RequestID = "bg:after-raise"
	if _, dec := d.RecordUsageCall(afterRaise); dec.Allowed {
		t.Fatal("暂停仍生效时应拒绝后台请求")
	}
	if d.SimulateTaskExecution(task.ID) {
		t.Fatal("暂停仍生效时任务执行应被阻止")
	}
	// 人工解除后记录保留但允许继续执行。
	if !d.ReleaseMonthlyBudgetHold() {
		t.Fatal("人工解除月度暂停失败")
	}
	if !d.ReleaseMonthlyBudgetHold() {
		t.Fatal("重复解除应幂等")
	}
	if len(d.ActiveBudgetHolds()) != 0 {
		t.Fatalf("解除后仍有生效暂停：%+v", d.ActiveBudgetHolds())
	}
	allHolds := d.BudgetHolds()
	if len(allHolds) != 1 || !allHolds[0].Released || allHolds[0].Active || allHolds[0].ReleasedBy != "站长" {
		t.Fatalf("解除后暂停记录应保留为人工解除：%+v", allHolds)
	}
	if !d.SimulateTaskExecution(task.ID) || task.Status != TaskReviewing {
		t.Fatal("人工解除后任务应能继续执行")
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 1 {
		t.Fatalf("解除后执行记录 = %d，期望 1", got)
	}
	// 不调高预算直接人工解除：仍可继续执行，提醒标明已人工解除。
	d3 := newDemo()
	if err := d3.SetMonthlyBudgetTokens(12_000_000); err != nil {
		t.Fatal(err)
	}
	task3 := usageTask(t, d3, "人工解除继续", ContactBotID, SessionDev)
	if !d3.StartTask(task3.ID) {
		t.Fatal("d3 开始任务失败")
	}
	if d3.SimulateTaskExecution(task3.ID) {
		t.Fatal("d3 超限任务应被阻止")
	}
	if !d3.ReleaseMonthlyBudgetHold() {
		t.Fatal("d3 人工解除失败")
	}
	if !d3.SimulateTaskExecution(task3.ID) {
		t.Fatal("d3 人工解除后应能继续执行")
	}
	if rem := d3.UsageReminder(); !strings.Contains(rem.Text, "已人工解除") {
		t.Fatalf("d3 解除后提醒 = %+v", rem)
	}

	// 关闭超额暂停后台开关后，超限只记录不阻止后台。
	d2 := newDemo()
	if err := d2.SetMonthlyBudgetTokens(12_000_000); err != nil {
		t.Fatal(err)
	}
	cfg2 := d2.ensureModelConfig()
	cfg2.PauseOverspend = false
	d2.Touch()
	rec, dec := d2.RecordUsageCall(UsageCall{
		RequestID: "bg:pause-off", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseBackground, Background: true, PromptTokens: 50, CompletionTokens: 5,
	})
	if !dec.Allowed || rec == nil || rec.TotalTokens != 55 {
		t.Fatalf("关闭暂停后台后后台请求应允许：%+v / %+v", rec, dec)
	}
	if len(d2.ActiveBudgetHolds()) != 0 {
		t.Fatalf("关闭暂停后台不应创建暂停：%+v", d2.ActiveBudgetHolds())
	}
}

func TestUsageTaskBudgetBlocksOnlyThatTask(t *testing.T) {
	d := newDemo()
	taskA := usageTask(t, d, "任务 A", ContactBotID, SessionDev)
	taskB := usageTask(t, d, "任务 B", ContactBotID, SessionDev)
	if !d.StartTask(taskA.ID) || !d.StartTask(taskB.ID) {
		t.Fatal("开始任务失败")
	}
	if err := d.SetTaskBudgetTokens(taskA.ID, 1); err != nil {
		t.Fatal(err)
	}
	if got := d.TaskBudgetTokens(taskA.ID); got != 1 {
		t.Fatalf("任务 A 预算 = %d", got)
	}
	if got := d.TaskBudgetTokens(taskB.ID); got != DefaultTaskBudgetTokens {
		t.Fatalf("任务 B 应使用默认预算：%d", got)
	}
	// 先为任务 A 记一笔后台用量触发任务预算超限与暂停。
	if rec, dec := d.RecordUsageCall(UsageCall{
		RequestID: "bg:task-a-setup", SessionID: SessionDev, ProjectID: ContactBotID,
		TaskID: taskA.ID, Round: 1, Role: RoleExecutor, Phase: UsagePhaseExecution,
		Background: true, PromptTokens: 50, CompletionTokens: 5,
	}); !dec.Allowed || rec == nil {
		t.Fatalf("任务 A 预置调用失败：%+v / %+v", rec, dec)
	}
	stA := d.TaskBudgetStatus(taskA.ID)
	if stA.State != BudgetStateExceeded || stA.UsedTokens != 55 || stA.LimitTokens != 1 || !stA.Held {
		t.Fatalf("任务 A 预算状态 = %+v", stA)
	}
	// 任务 A 的实际执行被阻止，任务 B 仍可执行与审查。
	if d.SimulateTaskExecution(taskA.ID) {
		t.Fatal("任务 A 超限后应阻止执行")
	}
	if taskA.Status != TaskDoing {
		t.Fatalf("任务 A 被阻止后状态 = %q", taskA.Status)
	}
	if reason := d.TaskExecutionBudgetBlocked(taskA.ID); !strings.Contains(reason, "任务 "+normalizeTaskID(taskA.ID)+" 预算已超出上限") {
		t.Fatalf("任务 A 阻止原因 = %q", reason)
	}
	if !d.SimulateTaskExecution(taskB.ID) || taskB.Status != TaskReviewing {
		t.Fatal("任务 B 不应受任务 A 预算影响")
	}
	if !d.ReviewTask(taskB.ID, 1, true, "通过") || taskB.Status != TaskAwaitingAcceptance {
		t.Fatal("任务 B 审查不应受任务 A 影响")
	}
	// 手动对话不受任务预算影响。
	if rec, dec := d.RecordUsageCall(UsageCall{
		RequestID: "manual:task-a-owner", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseChat, Manual: true, Background: false,
	}); !dec.Allowed || rec == nil {
		t.Fatalf("任务超限不应阻止手动对话：%+v / %+v", rec, dec)
	}
	// 任务 A 人工解除后继续执行并可审查。
	if !d.ReleaseTaskBudgetHold(taskA.ID) {
		t.Fatal("解除任务暂停失败")
	}
	if len(d.ActiveBudgetHolds()) != 0 {
		t.Fatalf("解除后仍存在暂停：%+v", d.ActiveBudgetHolds())
	}
	if !d.SimulateTaskExecution(taskA.ID) || taskA.Status != TaskReviewing {
		t.Fatal("任务 A 解除暂停后应能继续执行")
	}
	if !d.ReviewTask(taskA.ID, 1, true, "通过") || taskA.Status != TaskAwaitingAcceptance {
		t.Fatal("任务 A 解除暂停后应能通过审查")
	}
	if got := len(d.UsageRecordsForTask(taskA.ID)); got != 3 {
		t.Fatalf("任务 A 最终记录 = %d，期望 3（预置、执行、审查）", got)
	}
	// 清除任务覆盖恢复默认预算。
	if err := d.ClearTaskBudgetTokens(taskA.ID); err != nil {
		t.Fatal(err)
	}
	if got := d.TaskBudgetTokens(taskA.ID); got != DefaultTaskBudgetTokens {
		t.Fatalf("清除覆盖后预算 = %d", got)
	}
	if err := d.SetDefaultTaskBudgetTokens(0); err == nil {
		t.Fatal("默认任务预算 0 应被拒绝")
	}
}

func TestUsageModelNotSilentlyChanged(t *testing.T) {
	d := newDemo()
	beforeCfg, beforeSource := d.ResolveSessionModel(SessionDev)
	if beforeCfg.Model == "" {
		t.Fatal("默认执行会话模型为空")
	}
	if err := d.SetModelDisabled(beforeCfg.Model, true); err != nil {
		t.Fatal(err)
	}
	if d.ModelAvailable(beforeCfg.Model) {
		t.Fatal("模型停用后仍报告可用")
	}
	afterCfg, _ := d.ResolveSessionModel(SessionDev)
	if afterCfg.Model != beforeCfg.Model || afterCfg.Effort != beforeCfg.Effort || afterCfg.Model == "" {
		t.Fatalf("停用模型后指定模型被静默变更：%+v -> %+v (source %s)", beforeCfg, afterCfg, beforeSource)
	}
	task := usageTask(t, d, "停用模型阻断", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("开始任务失败")
	}
	baseSummary := d.UsageMonthlySummary()
	if d.SimulateTaskExecution(task.ID) {
		t.Fatal("指定模型停用时任务执行应被拒绝，不能静默换模型")
	}
	if task.Status != TaskDoing {
		t.Fatalf("拒绝后任务状态 = %q", task.Status)
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 0 {
		t.Fatalf("模型停用拒绝不应计用量：%d", got)
	}
	if got := d.UsageMonthlySummary(); got.Calls != baseSummary.Calls || got.TotalTokens != baseSummary.TotalTokens {
		t.Fatalf("模型停用拒绝改变了用量：%+v -> %+v", baseSummary, got)
	}
	reason := d.TaskExecutionBudgetBlocked(task.ID)
	if !strings.Contains(reason, "指定模型已停用") || !strings.Contains(reason, beforeCfg.Model) ||
		!strings.Contains(reason, "不会自动更换") {
		t.Fatalf("阻断原因 = %q", reason)
	}
	// 直接请求也明确拒绝，手动请求同样不换模型。
	if rec, dec := d.RecordUsageCall(UsageCall{
		RequestID: "manual:disabled-model", SessionID: SessionDev, Role: RoleExecutor,
		Phase: UsagePhaseManual, Manual: true, Background: false,
	}); dec.Allowed || rec != nil || !strings.Contains(dec.Reason, "不会自动更换") {
		t.Fatalf("停用模型手动请求 = %+v / %+v", rec, dec)
	}
	if rec, dec := d.RecordUsageCall(UsageCall{
		RequestID: "explicit:disabled-model", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseChat, Manual: true, Model: beforeCfg.Model,
	}); dec.Allowed || rec != nil || !strings.Contains(dec.Reason, "已停用") {
		t.Fatalf("显式停用模型请求 = %+v / %+v", rec, dec)
	}
	// 恢复模型后继续执行，记录使用原指定模型。
	if err := d.SetModelDisabled(beforeCfg.Model, false); err != nil {
		t.Fatal(err)
	}
	if !d.SimulateTaskExecution(task.ID) {
		t.Fatal("恢复模型后任务执行失败")
	}
	recs := d.UsageRecordsForTask(task.ID)
	if len(recs) != 1 || recs[0].Model != beforeCfg.Model || recs[0].Effort != beforeCfg.Effort {
		t.Fatalf("恢复后记录 = %+v，期望模型 %s", recs, beforeCfg.Model)
	}
}

func TestUsagePersistenceRestartAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop-demo.json")
	a := NewApp()
	st := attachWorkspaceStore(a, path)
	if st.Status().Path != path {
		t.Fatalf("存储路径 = %q，期望 %q", st.Status().Path, path)
	}
	d := a.Demo()
	if err := d.SetMonthlyBudgetTokens(15_000_000); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDefaultTaskBudgetTokens(3_000_000); err != nil {
		t.Fatal(err)
	}
	task := usageTask(t, d, "持久化任务", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatal("持久化前执行失败")
	}
	if !d.ReviewTask(task.ID, 1, false, "需返工") || !d.SimulateTaskExecution(task.ID) {
		t.Fatal("持久化前返工失败")
	}
	wantSummary := d.UsageTaskSummary(task.ID)
	wantMonthly := d.UsageMonthlySummary()
	wantRecords := len(d.UsageRecords())
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace: %v", err)
	}
	if !strings.Contains(string(raw), "持久化任务") || !strings.Contains(string(raw), "\"usage\"") {
		t.Fatalf("工作台文件缺少用量或任务数据")
	}

	// 重启：重新挂载同一路径，预算、用量和轮次恢复且不重复计费。
	b := NewApp()
	stB := attachWorkspaceStore(b, path)
	if !stB.Status().Loaded {
		t.Fatalf("重启未恢复工作台：%+v", stB.Status())
	}
	d2 := b.Demo()
	if d2.MonthlyBudgetTokens() != 15_000_000 || d2.DefaultTaskBudgetTokens() != 3_000_000 {
		t.Fatalf("重启后预算 = %d / %d", d2.MonthlyBudgetTokens(), d2.DefaultTaskBudgetTokens())
	}
	if got := len(d2.UsageRecords()); got != wantRecords {
		t.Fatalf("重启后用量记录 = %d，期望 %d", got, wantRecords)
	}
	if got := d2.UsageTaskSummary(task.ID); got.Summary.TotalTokens != wantSummary.Summary.TotalTokens ||
		got.Summary.CostMicros != wantSummary.Summary.CostMicros || got.ReworkRounds != 1 || got.ReviewRounds != 1 {
		t.Fatalf("重启后任务汇总 = %+v，期望 %+v", got, wantSummary)
	}
	if got := d2.UsageMonthlySummary(); got.TotalTokens != wantMonthly.TotalTokens || got.Calls != wantMonthly.Calls {
		t.Fatalf("重启后月度汇总 = %+v，期望 %+v", got, wantMonthly)
	}
	rev := d2.Revision()
	if !d2.SimulateTaskExecution(task.ID) || d2.Revision() != rev {
		t.Fatal("重启后重复执行应幂等")
	}
	if got := len(d2.UsageRecords()); got != wantRecords {
		t.Fatalf("重启后重复执行新增了记录：%d", got)
	}
	// 重启后进入下一轮继续累计。
	if !d2.ReviewTask(task.ID, 2, true, "复审通过") {
		t.Fatal("重启后复审失败")
	}
	if got := len(d2.UsageTaskSummary(task.ID).Rounds); got != 2 {
		t.Fatalf("重启后轮次 = %d", got)
	}

	// 走 #137 关联的重置入口：用量恢复默认、暂停清空，页面仍可交互。
	_ = p15StateOf(b)
	tt := ui.NewTester(p15TestView(b), 1140, 1100)
	defer tt.Close()
	tt.Frame()
	if err := adminResetDemoData(b); err != nil {
		t.Fatalf("reset: %v", err)
	}
	tt.Frame()
	if d2.MonthlyBudgetTokens() != DefaultMonthlyBudgetTokens || d2.DefaultTaskBudgetTokens() != DefaultTaskBudgetTokens {
		t.Fatalf("重置后预算 = %d / %d", d2.MonthlyBudgetTokens(), d2.DefaultTaskBudgetTokens())
	}
	if got := len(d2.UsageRecords()); got != 5 {
		t.Fatalf("重置后记录 = %d，期望 5 条默认合成记录", got)
	}
	if got := d2.UsageMonthlySummary(); got.TotalTokens != 12_600_000 || got.Calls != 5 {
		t.Fatalf("重置后汇总 = %+v", got)
	}
	if len(d2.ActiveBudgetHolds()) != 0 || len(d2.BudgetHolds()) != 0 {
		t.Fatalf("重置后仍有暂停：%+v", d2.BudgetHolds())
	}
	if !tt.HasExactText("42% · 12.6M / 30M tokens") {
		t.Fatalf("重置后页面未恢复默认用量，文字 %q", tt.Texts())
	}
	// 重置后再次修改与执行正常，不会因扩展重复注册失败。
	old := p15StateOf(b)
	if err := adminResetDemoData(b); err != nil {
		t.Fatalf("second reset: %v", err)
	}
	tt.Frame()
	after := p15StateOf(b)
	if after == old {
		t.Fatal("重置后页面状态应重建")
	}
	if err := d2.SetMonthlyBudgetTokens(20_000_000); err != nil {
		t.Fatal(err)
	}
	task2 := usageTask(t, d2, "重置后任务", ContactBotID, SessionDev)
	if !d2.StartTask(task2.ID) || !d2.SimulateTaskExecution(task2.ID) {
		t.Fatal("重置后执行失败")
	}
	if got := len(d2.UsageRecordsForTask(task2.ID)); got != 1 {
		t.Fatalf("重置后任务记录 = %d", got)
	}
}

func TestUsagePage15BudgetAndHoldsUserPath(t *testing.T) {
	a, st, tt := p15Tester(t, 1140, 1100)
	d := a.Demo()
	if got := p15Access(t, tt, ui.RoleTextField, "月度预算（Token）").Value; got != "30000000" {
		t.Fatalf("默认月度预算输入 = %q", got)
	}
	if got := p15Access(t, tt, ui.RoleTextField, "任务默认预算（Token）").Value; got != "20000000" {
		t.Fatalf("默认任务预算输入 = %q", got)
	}
	if !tt.HasExactText("42% · 12.6M / 30M tokens") {
		t.Fatalf("默认用量文字缺失：%q", tt.Texts())
	}

	// 非法输入不修改预算。
	p15Replace(t, tt, "月度预算（Token）", "abc")
	p15Click(t, tt, "保存月度预算")
	if !tt.HasExactText("请输入大于 0 的整数 Token") || d.MonthlyBudgetTokens() != DefaultMonthlyBudgetTokens {
		t.Fatalf("非法预算应被拒绝：budget=%d texts=%q", d.MonthlyBudgetTokens(), tt.Texts())
	}
	p15Replace(t, tt, "月度预算（Token）", "0")
	p15Click(t, tt, "保存月度预算")
	if d.MonthlyBudgetTokens() != DefaultMonthlyBudgetTokens {
		t.Fatalf("0 预算应被拒绝：%d", d.MonthlyBudgetTokens())
	}

	// 保存低于当前用量的月度预算：页面显示新计算值、超限提示和预算比例。
	p15Replace(t, tt, "月度预算（Token）", "10000000")
	p15Click(t, tt, "保存月度预算")
	if d.MonthlyBudgetTokens() != 10_000_000 {
		t.Fatalf("保存后月度预算 = %d", d.MonthlyBudgetTokens())
	}
	p15WantTexts(t, tt, []string{
		"已保存月度预算：10M tokens",
		"126% · 12.6M / 10M tokens",
		"本月用量已超出预算：12.6M / 10M tokens，后台请求将被暂停",
	})
	if meter := p15Access(t, tt, ui.RoleMeter, "本月已用额度"); meter.Now != 100 {
		t.Errorf("超限进度条读数 = %v，期望钳制为 100", meter.Now)
	}

	// 任务默认预算保存与非法输入。
	p15Replace(t, tt, "任务默认预算（Token）", "500000")
	p15Click(t, tt, "保存任务预算")
	if d.DefaultTaskBudgetTokens() != 500_000 || !tt.HasExactText("已保存任务预算：500K tokens") {
		t.Fatalf("保存任务预算失败：budget=%d", d.DefaultTaskBudgetTokens())
	}

	// 超限时尝试后台执行：被真正阻断并显示暂停记录，手动对话仍可继续。
	task := usageTask(t, d, "预算阻断任务", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("开始任务失败")
	}
	blocked := d.TaskExecutionBudgetBlocked(task.ID)
	if !strings.Contains(blocked, "月度预算已超出上限") {
		t.Fatalf("阻断原因 = %q", blocked)
	}
	if d.SimulateTaskExecution(task.ID) {
		t.Fatal("超限任务应被阻止执行")
	}
	// 模拟通过页面触发被阻断的操作后刷新页面。
	tt.Frame()
	if !tt.HasText("月度预算已超出上限") {
		t.Fatalf("页面未显示暂停原因：%q", tt.Texts())
	}
	manual, dec := d.SimulateChatUsage(SessionMioMain, "manual:page15-over")
	if !dec.Allowed || manual == nil {
		t.Fatalf("超限时手动对话应允许：%+v", dec)
	}
	tt.Frame()

	// 点击人工解除，页面暂停记录消失，任务可继续执行并显示在任务用量。
	p15ClickScrolled(t, tt, "解除月度暂停", 1140, 1100)
	if len(d.ActiveBudgetHolds()) != 0 {
		t.Fatalf("解除后仍有暂停：%+v", d.ActiveBudgetHolds())
	}
	if !d.SimulateTaskExecution(task.ID) || task.Status != TaskReviewing {
		t.Fatal("人工解除后任务应可继续执行")
	}
	tt.Frame()
	p15WantTexts(t, tt, []string{
		task.ID + " 预算阻断任务",
	})
	prefix := "第 1 轮执行 · " + mustResolveModel(t, d, SessionDev) + " · 高"
	if !p15HasPrefixText(tt, prefix) {
		t.Fatalf("任务用量缺少执行行 %q，当前 %q", prefix, tt.Texts())
	}
	// 页面仍可切换提醒开关。
	p15ClickScrolled(t, tt, "80% 用量提醒", 1140, 1100)
	if st.remind80.Get() {
		t.Error("预算变更后提醒开关仍应可切换")
	}
	p15ClickScrolled(t, tt, "80% 用量提醒", 1140, 1100)
	p15CheckClean(t, tt)
}

// p15ClickScrolled 滚动设置页直到目标可点击，再执行一次真实点按。
func p15ClickScrolled(t *testing.T, tt *ui.Tester, label string, width, height float32) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: width / 2, Y: height / 2}, 0, 220)
		tt.Frame()
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("滚动后仍无法点击 %q: %v", label, err)
	}
	tt.Frame()
}

func p15HasPrefixText(tt *ui.Tester, prefix string) bool {
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func mustResolveModel(t *testing.T, d *Demo, sessionID string) string {
	t.Helper()
	cfg, _ := d.ResolveSessionModel(sessionID)
	if cfg.Model == "" {
		t.Fatalf("会话 %s 未解析模型", sessionID)
	}
	return cfg.Model
}

func TestUsageTopbarReminder(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(a.View, 1280, 800)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("本月用量已达") || tt.HasText("已超出预算") {
		t.Fatalf("默认不应出现用量提醒：%q", tt.Texts())
	}
	if err := a.Demo().SetMonthlyBudgetTokens(15_000_000); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("本月用量已达 84%：12.6M / 15M tokens") {
		t.Fatalf("80%% 顶栏提醒缺失：%q", tt.Texts())
	}
	rem := p15Access(t, tt, ui.RoleButton, "用量提醒：本月用量已达 84%：12.6M / 15M tokens")
	if rem.Bounds.W <= 0 {
		t.Fatal("顶栏提醒应有实际尺寸")
	}
	// 点击顶栏提醒进入 15 页预算设置。
	if err := tt.Click("用量提醒：本月用量已达 84%：12.6M / 15M tokens"); err != nil {
		t.Fatalf("click reminder: %v", err)
	}
	tt.Frame()
	if a.Page() != 15 {
		t.Fatalf("点击用量提醒后页面 = %d，期望 15", a.Page())
	}
	// 超限时顶栏同样提示。
	if err := a.Demo().SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("本月用量已超出预算") {
		t.Fatalf("超限顶栏提醒缺失：%q", tt.Texts())
	}
	// 关闭 80% 提醒后阈值提醒消失。
	b := NewApp()
	cfg := b.Demo().ensureModelConfig()
	cfg.Remind80 = false
	b.Demo().Touch()
	if err := b.Demo().SetMonthlyBudgetTokens(15_000_000); err != nil {
		t.Fatal(err)
	}
	if rem := b.Demo().UsageReminder(); rem.Text != "" {
		t.Fatalf("关闭提醒后仍提示：%+v", rem)
	}
}

func usageRightPanelClick(t *testing.T, tt *ui.Tester, label string, width, height float32) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: width - 160, Y: height / 2}, 0, 240)
		tt.Frame()
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("滚动右栏后仍无法点击 %q: %v", label, err)
	}
	tt.Frame()
}

func TestUsageDelegateProgressBudgetReasonAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delegate-usage.json")
	a := NewApp()
	st := attachWorkspaceStore(a, path)
	d := a.Demo()
	scene := delegateSceneFor(a)
	res, err := scene.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Title: "交办预算与用量核对", RequestKey: "usage-delegate-1",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("DelegateChat: %v", err)
	}
	task := res.Task
	if task.Status != TaskQueued {
		t.Fatalf("交办后状态 = %q，期望排队中", task.Status)
	}
	binding, ok := a.TaskBinding(task.ID)
	if !ok || binding == nil || binding.ExecSessionID == "" || binding.ProjectID != ContactBotID {
		t.Fatalf("交办绑定 = %+v ok=%v", binding, ok)
	}
	if err := d.SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	if reason := d.TaskBlockReason(task.ID); !strings.Contains(reason, "月度预算已超出上限") {
		t.Fatalf("超限后交办任务阻断原因 = %q", reason)
	}
	// 后台推进先从排队进入进行中，再在真正执行前被预算阻止且不计费。
	if scene.AdvanceDelegatedTask(task.ID) {
		t.Fatal("月度超限时后台推进应失败")
	}
	if task.Status != TaskDoing {
		t.Fatalf("受限后任务状态 = %q，期望进行中", task.Status)
	}
	if got := len(d.UsageRecordsForTask(task.ID)); got != 0 {
		t.Fatalf("受限后台推进不应计费：%d", got)
	}
	holds := d.ActiveBudgetHolds()
	if len(holds) != 1 || holds[0].Scope != BudgetScopeMonth || !holds[0].Active {
		t.Fatalf("后台受限暂停记录 = %+v", holds)
	}
	if reason := d.TaskBlockReason(task.ID); !strings.Contains(reason, "月度预算已超出上限") ||
		!strings.Contains(reason, "等待人工解除") {
		t.Fatalf("暂停后阻断原因 = %q", reason)
	}

	// 01 页最近交办给出原因与解除路径，点击进入 15 页预算设置。
	a.GoTo(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("月度预算已超出上限") {
		t.Fatalf("最近交办未显示受限原因：%q", tt.Texts())
	}
	unlockLabel := "前往用量与预算解除 " + normalizeTaskID(task.ID)
	usageRightPanelClick(t, tt, unlockLabel, 1440, 900)
	if a.Page() != 15 {
		t.Fatalf("点击解除路径后页面 = %d，期望 15", a.Page())
	}
	// 站长人工解除后先落盘，再重启继续后台执行与审查各一次。
	if !d.ReleaseMonthlyBudgetHold() {
		t.Fatal("人工解除月度暂停失败")
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	b := NewApp()
	stB := attachWorkspaceStore(b, path)
	if !stB.Status().Loaded {
		t.Fatalf("重启未恢复：%+v", stB.Status())
	}
	d2 := b.Demo()
	task2 := d2.Task(task.ID)
	if task2 == nil || task2.Status != TaskDoing {
		t.Fatalf("重启后任务 = %+v", task2)
	}
	if len(d2.ActiveBudgetHolds()) != 0 {
		t.Fatalf("重启后仍有生效暂停：%+v", d2.ActiveBudgetHolds())
	}
	if got := d2.BudgetHolds(); len(got) != 1 || !got[0].Released {
		t.Fatalf("重启后人工解除记录 = %+v", got)
	}
	scene2 := delegateSceneFor(b)
	if !scene2.AdvanceDelegatedTask(task.ID) {
		t.Fatalf("重启后解除暂停应能后台推进：%s", d2.TaskBlockReason(task.ID))
	}
	if task2.Status != TaskReviewing {
		t.Fatalf("重启后台推进后状态 = %q", task2.Status)
	}
	// 重复推进幂等，不再计费。
	if !scene2.AdvanceDelegatedTask(task.ID) {
		t.Fatal("已提交后的重复后台推进应幂等")
	}
	if got := len(d2.UsageRecordsForTask(task.ID)); got != 1 {
		t.Fatalf("后台推进计费次数 = %d，期望 1", got)
	}
	if !scene2.ReviewDelegatedTaskRound(task.ID, 1, true, "审查通过") {
		t.Fatalf("重启后独立审查失败：%s", d2.TaskReviewBudgetBlocked(task.ID, 1))
	}
	if task2.Status != TaskAwaitingAcceptance {
		t.Fatalf("审查后状态 = %q", task2.Status)
	}
	recs := d2.UsageRecordsForTask(task.ID)
	if len(recs) != 2 {
		t.Fatalf("执行与审查计费次数 = %d，期望 2", len(recs))
	}
	execRec, reviewRec := recs[0], recs[1]
	if execRec.Round != 1 || execRec.Phase != UsagePhaseExecution || execRec.SessionID != binding.ExecSessionID ||
		execRec.ProjectID != ContactBotID || execRec.TaskID != normalizeTaskID(task.ID) ||
		!execRec.Background || execRec.Manual || execRec.TotalTokens <= 0 || execRec.CostMicros <= 0 ||
		execRec.DurationMs <= 0 || !execRec.Estimated {
		t.Fatalf("后台执行用量 = %+v", execRec)
	}
	reviewCfg, _ := d2.ResolveSessionModel(SessionReview)
	if reviewRec.Round != 1 || reviewRec.Phase != UsagePhaseReview || reviewRec.ProjectID != ContactBotID ||
		reviewRec.TaskID != normalizeTaskID(task.ID) || reviewRec.Verdict != "pass" ||
		reviewRec.Model != reviewCfg.Model || reviewRec.TotalTokens <= 0 || reviewRec.CostMicros <= 0 ||
		!reviewRec.Background {
		t.Fatalf("独立审查用量 = %+v", reviewRec)
	}
	ts := d2.UsageTaskSummary(task.ID)
	if ts.Summary.Calls != 2 || ts.Summary.TotalTokens != execRec.TotalTokens+reviewRec.TotalTokens ||
		ts.Summary.CostMicros != execRec.CostMicros+reviewRec.CostMicros || ts.ReviewPassed != 1 {
		t.Fatalf("交办任务用量汇总 = %+v", ts)
	}
	// 重复审查与再次保存重启均不重复计费。
	if !scene2.ReviewDelegatedTaskRound(task.ID, 1, true, "审查通过") {
		t.Fatal("重复审查应幂等")
	}
	if got := len(d2.UsageRecordsForTask(task.ID)); got != 2 {
		t.Fatalf("重复审查后记录 = %d，期望 2", got)
	}
	if err := stB.Flush(); err != nil {
		t.Fatal(err)
	}
	c := NewApp()
	stC := attachWorkspaceStore(c, path)
	if !stC.Status().Loaded {
		t.Fatalf("再次重启未恢复：%+v", stC.Status())
	}
	d3 := c.Demo()
	scene3 := delegateSceneFor(c)
	before := d3.UsageTaskSummary(task.ID)
	scene3.AdvanceDelegatedTask(task.ID)
	scene3.ReviewDelegatedTaskRound(task.ID, 1, true, "审查通过")
	scene3.SyncTaskProgress(task.ID)
	if got := len(d3.UsageRecordsForTask(task.ID)); got != 2 {
		t.Fatalf("重启后重复调用新增计费：%d", got)
	}
	if after := d3.UsageTaskSummary(task.ID); after.Summary.Calls != before.Summary.Calls ||
		after.Summary.TotalTokens != before.Summary.TotalTokens || after.Summary.CostMicros != before.Summary.CostMicros {
		t.Fatalf("重启后重复调用改变汇总：%+v -> %+v", before.Summary, after.Summary)
	}
}

func TestUsageDelegateReworkReviewDedupe(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	scene := delegateSceneFor(a)
	res, err := scene.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Title: "返工复审用量追溯", RequestKey: "usage-delegate-2",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("DelegateChat: %v", err)
	}
	task := res.Task
	binding, _ := a.TaskBinding(task.ID)
	if !scene.AdvanceDelegatedTask(task.ID) || task.Status != TaskReviewing {
		t.Fatal("第一轮后台推进失败")
	}
	if !scene.ReviewDelegatedTaskRound(task.ID, 1, false, "补齐失败请求测试后复审") {
		t.Fatal("第一轮审查退回失败")
	}
	if task.Round != 2 || task.Status != TaskDoing {
		t.Fatalf("退回后任务 = round %d status %q", task.Round, task.Status)
	}
	if !scene.AdvanceDelegatedTask(task.ID) || task.Status != TaskReviewing {
		t.Fatal("第二轮返工后台推进失败")
	}
	if !scene.ReviewDelegatedTaskRound(task.ID, 2, true, "复审通过") {
		t.Fatal("第二轮复审失败")
	}
	if task.Status != TaskAwaitingAcceptance {
		t.Fatalf("复审通过后状态 = %q", task.Status)
	}
	recs := d.UsageRecordsForTask(task.ID)
	if len(recs) != 4 {
		t.Fatalf("两轮交办记录 = %d，期望 4", len(recs))
	}
	want := []struct {
		round   int
		phase   string
		sess    string
		verdict string
	}{
		{1, UsagePhaseExecution, binding.ExecSessionID, ""},
		{1, UsagePhaseReview, "", "return"},
		{2, UsagePhaseRework, binding.ExecSessionID, ""},
		{2, UsagePhaseReview, "", "pass"},
	}
	seen := map[string]bool{}
	for i, w := range want {
		r := recs[i]
		if r.Round != w.round || r.Phase != w.phase || r.Verdict != w.verdict {
			t.Fatalf("第 %d 条记录 = round %d phase %q verdict %q，期望 %+v", i, r.Round, r.Phase, r.Verdict, w)
		}
		if r.TaskID != normalizeTaskID(task.ID) || r.ProjectID != ContactBotID || !r.Background || r.Manual ||
			r.Model == "" || r.Effort == "" || r.DurationMs <= 0 || r.TotalTokens <= 0 ||
			r.CostMicros <= 0 || !r.Estimated {
			t.Fatalf("第 %d 条记录缺少字段：%+v", i, r)
		}
		if w.sess != "" && r.SessionID != w.sess {
			t.Fatalf("第 %d 条记录会话 = %q，期望执行会话 %q", i, r.SessionID, w.sess)
		}
		if seen[r.RequestID] {
			t.Fatalf("请求编号重复：%q", r.RequestID)
		}
		seen[r.RequestID] = true
	}
	ts := d.UsageTaskSummary(task.ID)
	if ts.Summary.Calls != 4 || ts.ReworkRounds != 1 || ts.ReviewRounds != 2 ||
		ts.ReviewReturned != 1 || ts.ReviewPassed != 1 || len(ts.Rounds) != 2 {
		t.Fatalf("返工复审汇总 = %+v", ts)
	}
	if !ts.Rounds[1].Rework || ts.Rounds[0].ReviewResult != "return" || ts.Rounds[1].ReviewResult != "pass" {
		t.Fatalf("轮次追溯 = %+v", ts.Rounds)
	}
	// 重复推进、重复审查与反复同步回报不重复计费。
	before := d.UsageTaskSummary(task.ID)
	beforeRecords := len(d.UsageRecords())
	for i := 0; i < 3; i++ {
		scene.AdvanceDelegatedTask(task.ID)
		scene.ReviewDelegatedTaskRound(task.ID, 2, true, "复审通过")
		scene.SyncTaskProgress(task.ID)
	}
	after := d.UsageTaskSummary(task.ID)
	if after.Summary.Calls != before.Summary.Calls || after.Summary.TotalTokens != before.Summary.TotalTokens ||
		after.Summary.CostMicros != before.Summary.CostMicros || after.Summary.DurationMs != before.Summary.DurationMs {
		t.Fatalf("重复调用改变计费：%+v -> %+v", before.Summary, after.Summary)
	}
	if got := len(d.UsageRecords()); got != beforeRecords {
		t.Fatalf("重复调用新增记录：%d -> %d", beforeRecords, got)
	}
}

func TestUsageBudgetSwitchesDoNotDowngradeModel(t *testing.T) {
	for _, pause := range []bool{true, false} {
		d := newDemo()
		beforeCfg, beforeSource := d.ResolveSessionModel(SessionDev)
		cfg := d.ensureModelConfig()
		cfg.Downgrade = true // 自动降级开关不是超限改换模型的授权
		cfg.PauseOverspend = pause
		d.Touch()
		if err := d.SetMonthlyBudgetTokens(1); err != nil {
			t.Fatal(err)
		}
		rec, dec := d.RecordUsageCall(UsageCall{
			RequestID: "bg:no-downgrade", SessionID: SessionDev, ProjectID: ContactBotID,
			Role: RoleExecutor, Phase: UsagePhaseExecution, Background: true,
		})
		if pause {
			if dec.Allowed || rec != nil {
				t.Fatalf("暂停后台开启时超限应拒绝，不能降级换模型：%+v / %+v", rec, dec)
			}
			if !strings.Contains(dec.Reason, "不会自动更换") && !strings.Contains(dec.Reason, "预算已超出上限") {
				t.Fatalf("拒绝原因 = %q", dec.Reason)
			}
		} else {
			if !dec.Allowed || rec == nil {
				t.Fatalf("暂停后台关闭时超限只记录，不应拒绝或降级：%+v / %+v", rec, dec)
			}
			if rec.Model != beforeCfg.Model || rec.Effort != beforeCfg.Effort {
				t.Fatalf("超限后模型被降级：%+v，期望 %+v (source %s)", rec, beforeCfg, beforeSource)
			}
		}
		afterCfg, _ := d.ResolveSessionModel(SessionDev)
		if afterCfg != beforeCfg {
			t.Fatalf("预算开关改变了指定模型：%+v -> %+v", beforeCfg, afterCfg)
		}
	}
	// 指定模型停用时即使关闭暂停后台、开启自动降级，也必须明确拒绝。
	d := newDemo()
	beforeCfg, _ := d.ResolveSessionModel(SessionDev)
	cfg := d.ensureModelConfig()
	cfg.Downgrade = true
	cfg.PauseOverspend = false
	d.Touch()
	if err := d.SetModelDisabled(beforeCfg.Model, true); err != nil {
		t.Fatal(err)
	}
	rec, dec := d.RecordUsageCall(UsageCall{
		RequestID: "bg:disabled-no-downgrade", SessionID: SessionDev, ProjectID: ContactBotID,
		Role: RoleExecutor, Phase: UsagePhaseExecution, Background: true,
	})
	if dec.Allowed || rec != nil || !strings.Contains(dec.Reason, "已停用") || !strings.Contains(dec.Reason, "不会自动更换") {
		t.Fatalf("停用模型请求 = %+v / %+v", rec, dec)
	}
	afterCfg, _ := d.ResolveSessionModel(SessionDev)
	if afterCfg.Model != beforeCfg.Model {
		t.Fatalf("停用模型被静默替换：%+v -> %+v", beforeCfg, afterCfg)
	}
}

func TestUsageTaskDetailBlockedNoticeAndReleasePath(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	task := usageTask(t, d, "详情预算阻断", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("开始任务失败")
	}
	if err := d.SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	a.GoTo(11)
	d.OpenTask(task.ID)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("月度预算已超出上限") || !tt.HasText("指定模型不会自动更换") {
		t.Fatalf("任务详情未显示受限原因和说明：%q", tt.Texts())
	}
	label := "前往用量与预算解除 " + normalizeTaskID(task.ID)
	// 主区可滚动，滚到操作区后点击解除路径。
	for i := 0; i < 30; i++ {
		if err := tt.Click(label); err == nil {
			break
		}
		tt.Scroll(ui.Point{X: 720, Y: 520}, 0, 240)
		tt.Frame()
	}
	if a.Page() != 15 {
		t.Fatalf("任务详情解除路径未进入 15 页：%d %q", a.Page(), tt.Texts())
	}
	// 回到任务详情点击模拟提交：原因写入操作提示，不改变状态。
	a.GoTo(11)
	d.OpenTask(task.ID)
	tt.Frame()
	clicked := false
	for i := 0; i < 30; i++ {
		if err := tt.Click("模拟提交"); err == nil {
			clicked = true
			tt.Frame()
			break
		}
		tt.Scroll(ui.Point{X: 720, Y: 520}, 0, 240)
		tt.Frame()
	}
	if !clicked {
		t.Fatalf("滚动后找不到模拟提交：%q", tt.Texts())
	}
	if task.Status != TaskDoing {
		t.Fatalf("受阻后任务状态 = %q", task.Status)
	}
	if !tt.HasText("操作未执行：月度预算已超出上限") && !tt.HasText("月度预算已超出上限") {
		t.Fatalf("模拟提交未给出阻断原因：%q", tt.Texts())
	}
}

// TestUsageUICapture143 在 MIO_CAPTURE_143 指定输出路径时生成第 15 页原生截图：
// 展示由账本计算的超限用量、暂停原因、解除入口、预算输入与任务逐轮用量。
func TestUsageUICapture143(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_143")
	if out == "" {
		t.Skip("set MIO_CAPTURE_143=<path.png> to write the issue #143 screenshot")
	}
	a := NewApp()
	a.startAt(15)
	d := a.Demo()
	if err := d.SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	task := usageTask(t, d, "预算阻断后台推进", ContactBotID, SessionDev)
	if !d.StartTask(task.ID) {
		t.Fatal("开始任务失败")
	}
	if d.SimulateTaskExecution(task.ID) {
		t.Fatal("超限任务应被阻止")
	}
	if len(d.ActiveBudgetHolds()) != 1 {
		t.Fatalf("截图状态缺少生效暂停：%+v", d.ActiveBudgetHolds())
	}
	d.Touch()
	tt := ui.NewTester(a.View, 1440, 1500)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{
		"126% · 12.6M / 10M tokens",
		"本月用量已超出预算：12.6M / 10M tokens，后台已暂停，等待人工解除",
		"解除月度暂停",
		"保存月度预算",
		"保存任务预算",
		"任务用量与轮次",
		"会话与项目用量",
	} {
		if !tt.HasExactText(want) && !tt.HasText(want) {
			t.Fatalf("截图状态缺少 %q：%q", want, tt.Texts())
		}
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture dir: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
}

func TestUsageOfflinePendingAttachmentSessionIdentityAndDedupe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issue143-offline-usage.json")
	a, st := sessionWorkspaceAttach(t, path)
	w := sessionWorkspaceFor(a)
	sess, err := w.NewSession(ContactBotID, RoleExecutor, "离线计费会话")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if !a.OpenSession(sess.ID) {
		t.Fatal("open new session failed")
	}
	tt := session139Tester(t, a, 1440, 900)
	session139AttachInput(t, tt, "guard.log")
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("离线待重试计费正文")
	tt.Frame()
	baseMio := a.Demo().UsageSummaryForSession(SessionMioMain)
	baseRecords := len(a.Demo().UsageRecords())
	baseMonth := a.Demo().UsageMonthlySummary()
	composerSetOffline(a, true)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := len(a.Demo().Session(sess.ID).Messages); got != 0 {
		t.Fatalf("离线发送追加了消息：%d", got)
	}
	if got := len(a.Demo().UsageRecords()); got != baseRecords {
		t.Fatalf("离线发送不应计费：%d -> %d", baseRecords, got)
	}
	conn := connectionStoreFor(a)
	req := conn.RequestByID("req-1")
	if req == nil || req.SessionID != sess.ID || req.Status != connectionReqPending {
		t.Fatalf("离线待重试请求 = %+v", req)
	}
	if len(w.Attachments(sess.ID)) != 1 || a.Demo().Draft(sess.ID) != "离线待重试计费正文" {
		t.Fatalf("离线发送未保留草稿或附件：atts=%+v draft=%q", w.Attachments(sess.ID), a.Demo().Draft(sess.ID))
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	tt.Close()

	// 重启直接恢复该会话与离线待重试请求（含附件），不会把计费记到别的会话。
	b, stB := sessionWorkspaceAttach(t, path)
	if stB.Status().ReadOnly || !stB.Status().Loaded {
		t.Fatalf("restart status = %+v", stB.Status())
	}
	openRestoredWorkspacePage(b)
	tt2 := session139Tester(t, b, 1440, 900)
	d2 := b.Demo()
	w2 := sessionWorkspaceFor(b)
	conn2 := connectionStoreFor(b)
	if d2.SessionID != sess.ID {
		t.Fatalf("重启后当前会话 = %q，期望 %q", d2.SessionID, sess.ID)
	}
	if !conn2.Offline() {
		t.Fatal("重启丢失离线状态")
	}
	if got := conn2.RequestByID("req-1"); got == nil || got.SessionID != sess.ID {
		t.Fatalf("重启丢失待重试请求或会话身份：%+v", got)
	}
	if len(w2.Attachments(sess.ID)) != 1 || d2.Draft(sess.ID) != "离线待重试计费正文" {
		t.Fatalf("重启丢失附件或草稿：atts=%+v draft=%q", w2.Attachments(sess.ID), d2.Draft(sess.ID))
	}
	tt2.Frame()
	connectionSetFailNext(b, true)
	if connectionReconnect(b) {
		t.Fatal("模拟重连失败没有失败")
	}
	if d2.SessionID != sess.ID || len(w2.Attachments(sess.ID)) != 1 {
		t.Fatal("重连失败改动了会话身份、草稿或附件")
	}
	if !connectionReconnect(b) {
		t.Fatal("重试重连未恢复")
	}
	tt2.Frame()
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	got := d2.Session(sess.ID)
	if got == nil || len(got.Messages) != 2 {
		t.Fatalf("重连后发送消息数 = %d，期望 2", len(got.Messages))
	}
	if len(w2.Attachments(sess.ID)) != 0 || d2.Draft(sess.ID) != "" {
		t.Fatal("发送成功后未清空该会话的草稿与附件")
	}
	recs := d2.UsageRecordsForSession(sess.ID)
	if len(recs) != 1 {
		t.Fatalf("离线重连后该会话用量记录 = %d，期望 1", len(recs))
	}
	rec := recs[0]
	if rec.RequestID != "chat:req-1" || !rec.Manual || rec.Background || rec.Phase != UsagePhaseManual ||
		rec.Role != RoleExecutor || rec.ProjectID != ContactBotID || rec.Model == "" ||
		rec.Effort == "" || rec.TotalTokens <= 0 || rec.CostMicros <= 0 || !rec.Estimated {
		t.Fatalf("离线重连会话用量记录 = %+v", rec)
	}
	if gotMio := d2.UsageSummaryForSession(SessionMioMain); gotMio.Calls != baseMio.Calls ||
		gotMio.TotalTokens != baseMio.TotalTokens || gotMio.CostMicros != baseMio.CostMicros {
		t.Fatalf("离线重连会话计费误记到 Mio：%+v -> %+v", baseMio, gotMio)
	}
	if got := len(d2.UsageRecords()); got != baseRecords+1 {
		t.Fatalf("重连发送新增记录 = %d，期望 %d", got, baseRecords+1)
	}
	if got := d2.UsageMonthlySummary(); got.Calls != baseMonth.Calls+1 ||
		got.TotalTokens != baseMonth.TotalTokens+rec.TotalTokens ||
		got.CostMicros != baseMonth.CostMicros+rec.CostMicros {
		t.Fatalf("重连发送月度汇总 = %+v，期望只多本次记录", got)
	}
	// 再点发送（生成中/重复请求）以及重启都不重复计费。
	conv := composerConvFor(b, b.Page())
	if composerSubmit(b, conv, "离线待重试计费正文") {
		t.Fatal("生成中重复发送应被拒绝")
	}
	if err := stB.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	c, stC := sessionWorkspaceAttach(t, path)
	if stC.Status().ReadOnly || !stC.Status().Loaded {
		t.Fatalf("second restart status = %+v", stC.Status())
	}
	openRestoredWorkspacePage(c)
	d3 := c.Demo()
	if got := len(d3.UsageRecordsForSession(sess.ID)); got != 1 {
		t.Fatalf("再次重启后该会话记录 = %d，期望 1", got)
	}
	if got := len(d3.UsageRecords()); got != baseRecords+1 {
		t.Fatalf("再次重启后总记录 = %d，期望 %d", got, baseRecords+1)
	}
}

func usageInterruptedMessage(d *Demo, sessionID string) *Message {
	s := d.Session(sessionID)
	if s == nil {
		return nil
	}
	for _, m := range s.Messages {
		if m != nil && m.Interrupted {
			return m
		}
	}
	return nil
}

func TestUsageDisconnectRetryRestartNoDoubleBilling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "retry-usage.json")
	a := NewApp()
	st := attachWorkspaceStore(a, path)
	a.GoTo(1)
	d := a.Demo()
	base := d.UsageMonthlySummary()
	seedMio := d.UsageSummaryForSession(SessionMioMain)

	tt := ui.NewTesterWith(composerTestView(a, 1, composerPlaceholder(1)), 1440, 900,
		ui.TesterOptions{Now: connTestNow()})
	tt.Frame()
	tt.Type("断线重试只计一次")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	req := connectionStoreFor(a).RequestByID("req-1")
	if req == nil || req.ReplyID == "" {
		t.Fatalf("发送请求未记录：%+v", req)
	}
	recs := d.UsageRecordsForSession(SessionMioMain)
	if len(recs) != 2 { // 默认 1 条 + 本次 1 条
		t.Fatalf("发送后 Mio 用量记录 = %d，期望 2", len(recs))
	}
	if recs[1].RequestID != "chat:req-1" {
		t.Fatalf("发送用量请求编号 = %q，期望 chat:req-1", recs[1].RequestID)
	}
	afterSend := d.UsageMonthlySummary()
	if afterSend.Calls != base.Calls+1 || afterSend.TotalTokens != base.TotalTokens+recs[1].TotalTokens ||
		afterSend.CostMicros != base.CostMicros+recs[1].CostMicros {
		t.Fatalf("发送后汇总 = %+v", afterSend)
	}
	// 模拟断线中断流式回复，再落盘重启。
	conn := connectionStoreFor(a)
	conn.SimulateOffline()
	if got := conn.RequestByID("req-1"); got == nil || got.Status != connectionReqInterrupted {
		t.Fatalf("断线后请求状态 = %+v", got)
	}
	if usageInterruptedMessage(d, SessionMioMain) == nil {
		t.Fatal("断线未标记中断回复")
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	tt.Close()

	b := NewApp()
	stB := attachWorkspaceStore(b, path)
	if !stB.Status().Loaded {
		t.Fatalf("重启未恢复：%+v", stB.Status())
	}
	d2 := b.Demo()
	if got := d2.UsageSummaryForSession(SessionMioMain); got.Calls != seedMio.Calls+1 ||
		got.TotalTokens != seedMio.TotalTokens+recs[1].TotalTokens {
		t.Fatalf("重启后 Mio 用量 = %+v，期望只多 1 次", got)
	}
	beforeRetry := d2.UsageMonthlySummary()
	connB := connectionStoreFor(b)
	if got := connB.RequestByID("req-1"); got == nil || got.Status != connectionReqInterrupted {
		t.Fatalf("重启后中断请求 = %+v", got)
	}
	connB.ForceOnline()
	b.GoTo(1)
	convB := composerConvFor(b, 1)
	target := usageInterruptedMessage(d2, SessionMioMain)
	if target == nil {
		t.Fatal("重启后找不到中断回复")
	}
	// 单击和重复点击重试都沿用同一请求编号，不再计费。
	composerRetryMessage(b, convB, target)
	composerRetryMessage(b, convB, target)
	if got := len(d2.UsageRecordsForSession(SessionMioMain)); got != 2 {
		t.Fatalf("断线重试后 Mio 记录 = %d，期望仍为 2", got)
	}
	afterRetry := d2.UsageMonthlySummary()
	if afterRetry.Calls != beforeRetry.Calls || afterRetry.TotalTokens != beforeRetry.TotalTokens ||
		afterRetry.CostMicros != beforeRetry.CostMicros || afterRetry.Attempts != beforeRetry.Attempts {
		t.Fatalf("断线重试重复计费：%+v -> %+v", beforeRetry, afterRetry)
	}
	if got := connectionStoreFor(b).RequestByID("req-1"); got != nil && got.Status != connectionReqSent {
		t.Fatalf("重试成功后请求状态异常：%+v", got)
	}
	if err := stB.Flush(); err != nil {
		t.Fatal(err)
	}
	// 再次重启仍保持一次计费。
	c := NewApp()
	stC := attachWorkspaceStore(c, path)
	if !stC.Status().Loaded {
		t.Fatalf("再次重启未恢复：%+v", stC.Status())
	}
	if got := c.Demo().UsageSummaryForSession(SessionMioMain); got.Calls != seedMio.Calls+1 ||
		got.TotalTokens != seedMio.TotalTokens+recs[1].TotalTokens {
		t.Fatalf("再次重启后用量 = %+v", got)
	}
	if got := len(c.Demo().UsageRecordsForSession(SessionMioMain)); got != 2 {
		t.Fatalf("再次重启后记录 = %d", got)
	}
}
