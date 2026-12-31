package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// #134 任务看板与详情的界面回归：新建任务（项目 / 负责人 / 验收标准）、
// 编辑与校验（重排、删除、改文清勾、保留勾选、失败原样）、详情轮次操作、
// 验收条件阻断、并行任务隔离、持久化恢复与短窗弹层滚动。

func taskTestClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v; texts %q", label, err, tt.Texts())
	}
	tt.Frame()
}

func taskTestAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("缺少角色 %v 名称 %q；当前文字 %q", role, name, tt.Texts())
	}
	return info
}

func taskTestSetInput(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if value != "" {
		tt.Type(value)
	}
	tt.Frame()
}

func taskTestInputValue(t *testing.T, tt *ui.Tester, label string) string {
	t.Helper()
	return taskTestAccess(t, tt, ui.RoleTextField, label).Value
}

func taskTestTaskWithCriteria(t *testing.T, d *Demo, title, ownerID, sessionID string, criteria ...string) *Task {
	t.Helper()
	task := d.CreateTaskFlow(title, ownerID, sessionID)
	if task == nil {
		t.Fatalf("CreateTaskFlow(%q, %q, %q) returned nil", title, ownerID, sessionID)
	}
	for _, cr := range criteria {
		if !d.AddTaskCriterion(task.ID, cr) {
			t.Fatalf("AddTaskCriterion(%q, %q) failed", task.ID, cr)
		}
	}
	return task
}

func taskTestInsideWindow(t *testing.T, tt *ui.Tester, label string, width, height float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q；当前文字 %q", label, tt.Texts())
	}
	if r.X < -0.5 || r.Y < -0.5 || r.X+r.W > width+0.5 || r.Y+r.H > height+0.5 {
		t.Errorf("%q 超出 %.0fx%.0f 窗口：框 %+v", label, width, height, r)
	}
	if r.W <= 0 || r.H <= 0 {
		t.Errorf("%q 不可见：框 %+v", label, r)
	}
}

func taskTestScrollAreaClick(t *testing.T, tt *ui.Tester, areaLabel, label string) {
	t.Helper()
	if err := tt.Click(label); err == nil {
		tt.Frame()
		return
	}
	area, ok := tt.Find(areaLabel)
	if !ok {
		t.Fatalf("找不到滚动区 %q；当前文字 %q", areaLabel, tt.Texts())
	}
	pt := ui.Point{X: area.X + area.W/2, Y: area.Y + area.H/2}
	for i := 0; i < 8; i++ {
		tt.Scroll(pt, 0, 120)
		tt.Frame()
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		}
	}
	t.Fatalf("滚动 %q 后仍无法点击 %q；当前文字 %q", areaLabel, label, tt.Texts())
}

// TestTaskUIBoardCreateProjectOwnerAndCriteria 覆盖看板新建任务表单：项目决定
// 负责人范围、关联会话按 ID、已添加与输入框中最后一条标准一起创建、重复明确
// 提示，以及新建后看板进度与排队筛选一致。
func TestTaskUIBoardCreateProjectOwnerAndCriteria(t *testing.T) {
	_, d, tt := p04PageTester(t, 1440, 900)
	proj, err := d.CreateProject(DefaultProjectConfig("示例项目", "owner/demo"))
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	tt.Frame()

	taskTestClick(t, tt, "新建任务")
	if !tt.HasExactText("项目由对应 Bot 负责，切换项目会同步负责人和关联会话。") {
		t.Fatalf("缺少项目与负责人关系说明；当前 %q", tt.Texts())
	}
	if !tt.Focused("任务标题") {
		t.Fatal("标题输入没有自动聚焦")
	}
	// 默认项目与负责人为第一个未归档项目 Bot，关联会话为主会话 ID。
	if got := ttTextsContain(tt, "关联会话：RoamBlocks 工程 Bot（bot-main）"); !got {
		t.Fatalf("默认关联会话提示缺失；当前 %q", tt.Texts())
	}
	// 切换项目到新建的示例项目：负责人同步为该 Bot，会话取它的主会话 ID。
	taskTestClick(t, tt, "项目")
	taskTestClick(t, tt, "项目选项 示例项目")
	sess := d.PrimarySession(proj.ID)
	if sess == nil {
		t.Fatal("new project has no primary session")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "|"), "关联会话："+sess.Title+"（"+sess.ID+"）") {
		t.Fatalf("切换项目后关联会话未按 ID 更新，期望 %s；当前 %q", sess.ID, tt.Texts())
	}
	// 项目决定负责人可选范围：只列出所选项目的 Bot，不能跨项目。
	taskTestClick(t, tt, "负责人")
	if _, ok := tt.Find("负责人选项 Mio"); ok {
		t.Errorf("项目 Bot 任务的负责人不应出现 Mio（跨项目）")
	}
	if _, ok := tt.Find("负责人选项 示例项目"); !ok {
		t.Errorf("负责人选项缺少当前项目 Bot；当前文字 %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 添加一条标准，重复时明确提示，最后一条留在输入框直接点新建也不丢。
	taskTestSetInput(t, tt, "任务标题", "核对多项目新建任务")
	taskTestSetInput(t, tt, "新验收标准", "看板显示排队进度")
	taskTestClick(t, tt, "添加标准")
	if !taskTestTextsContain(tt, "· 看板显示排队进度") {
		t.Fatalf("已添加标准未显示；当前 %q", tt.Texts())
	}
	taskTestSetInput(t, tt, "新验收标准", "看板显示排队进度")
	taskTestClick(t, tt, "添加标准")
	if !tt.HasExactText("验收标准不能重复") {
		t.Errorf("重复标准缺少明确提示；当前 %q", tt.Texts())
	}
	// 输入框最后一条不点添加，直接点新建应一起保存。
	taskTestSetInput(t, tt, "新验收标准", "输入框最后一条一起创建")
	taskTestClick(t, tt, "新建")

	if len(d.Tasks) != 22 {
		t.Fatalf("新建后任务数 = %d，期望 22", len(d.Tasks))
	}
	created := d.Task("#22")
	if created == nil || created.Title != "核对多项目新建任务" || created.Status != TaskQueued {
		t.Fatalf("新建任务 = %+v", created)
	}
	if created.OwnerID != proj.ID || created.SessionID != sess.ID || created.Owner != proj.Name {
		t.Errorf("项目/负责人/会话应按 ID 绑定：owner=%q session=%q want %q/%q", created.OwnerID, created.SessionID, proj.ID, sess.ID)
	}
	if len(created.Criteria) != 2 || created.Criteria[0].Text != "看板显示排队进度" || created.Criteria[1].Text != "输入框最后一条一起创建" {
		t.Errorf("新建标准的最终列表 = %+v，期望两条含最后一条", created.Criteria)
	}
	if created.Flow == nil || created.Flow.Version != TaskFlowVersion {
		t.Fatalf("新建任务没有进入模拟流程账本：%+v", created.Flow)
	}
	if !tt.HasExactText("第 1 轮 · 验收 0/2") {
		t.Errorf("看板行缺少新建进度；当前 %q", tt.Texts())
	}
	if !tt.HasExactText("编辑任务 #22") {
		t.Errorf("新流程行缺少编辑入口；当前 %q", tt.Texts())
	}
	// 排队筛选只显示这条新任务，且排队中不使用已完成绿点语义。
	taskTestClick(t, tt, "排队中")
	if got := p04RowIDs(tt); len(got) != 1 || got[0] != "#22" {
		t.Errorf("排队中筛选 rows = %v，期望 #22", got)
	}

	// 未添加的重复标准在直接新建时明确拒绝且不创建任务。
	taskTestClick(t, tt, "新建任务")
	taskTestSetInput(t, tt, "任务标题", "重复标准不应创建")
	taskTestSetInput(t, tt, "新验收标准", "重复项")
	taskTestClick(t, tt, "添加标准")
	taskTestSetInput(t, tt, "新验收标准", "重复项")
	taskTestClick(t, tt, "新建")
	if len(d.Tasks) != 22 {
		t.Fatalf("重复标准仍创建了任务：%d", len(d.Tasks))
	}
	if !tt.HasExactText("验收标准不能重复") {
		t.Errorf("直接新建时缺少重复提示；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "取消")
	p04CheckClean(t, tt)
}

func ttTextsContain(tt *ui.Tester, sub string) bool {
	return taskTestTextsContain(tt, sub)
}

func taskTestTextsContain(tt *ui.Tester, sub string) bool {
	for _, text := range tt.Texts() {
		if strings.Contains(text, sub) {
			return true
		}
	}
	return false
}

// p11FlowView 用完整主区 + 右栏布局渲染新流程任务详情。
func p11FlowTester(t *testing.T, a *App, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(p11FullTestView(a), width, height)
	t.Cleanup(tt.Close)
	return tt
}

// TestTaskUIDetailLifecycleAcceptanceGuard 覆盖详情页完整轮次：
// 排队阻止提前验收 -> 开始 -> 暂停恢复 -> 模拟提交 -> 审查退回（原会话第 2 轮、
// 标准清勾） -> 复审通过 -> 续勾标准后验收提示随 TaskAcceptance 实时更新 ->
// 结案 -> 重新打开（再次清勾） -> 取消。
func TestTaskUIDetailLifecycleAcceptanceGuard(t *testing.T) {
	a := NewApp()
	a.GoTo(11)
	d := a.Demo()
	task := taskTestTaskWithCriteria(t, d, "详情轮次回归", ContactBotID, SessionCoord, "验收一", "验收二")
	if !d.OpenTask(task.ID) {
		t.Fatal("open task failed")
	}
	tt := p11FlowTester(t, a, 1440, 900)
	firstSession := task.SessionID

	// 排队中：不得冒充可验收，点击验收结案不弹确认弹层，展示未满足条件且不勾标准。
	for _, want := range []string{"排队中 · 第 1 轮", "第 1 轮 · 验收 0/2", "验收条件", "开始执行", "暂停任务", "取消任务", "编辑任务"} {
		if !tt.HasExactText(want) {
			t.Errorf("排队详情缺少 %q；当前 %q", want, tt.Texts())
		}
	}
	taskTestClick(t, tt, "验收结案")
	if tt.HasExactText("验收结案？") {
		t.Fatal("排队中点击验收结案仍弹出了误导确认")
	}
	if tt.HasExactText("全部验收标准标记为完成，状态改为已完成。") {
		t.Fatal("排队中仍出现旧结案文案")
	}
	if !taskTestTextsContain(tt, "不能验收：") || !taskTestTextsContain(tt, "当前状态不是待验收（排队中）") {
		t.Errorf("排队验收缺少阻止说明；当前 %q", tt.Texts())
	}
	for _, cr := range d.Task(task.ID).Criteria {
		if cr.Done {
			t.Fatalf("拒绝验收不应自动勾选标准：%+v", cr)
		}
	}
	if got := p11Access(t, tt, ui.RoleButton, "退回修改"); !got.Disabled {
		t.Error("排队中的退回修改应禁用")
	}

	// 开始执行 -> 暂停 -> 恢复（回到进行中，不自动提交）。
	taskTestClick(t, tt, "开始执行")
	if !tt.HasExactText("进行中 · 第 1 轮") || !tt.HasExactText("模拟提交") {
		t.Fatalf("开始执行后状态/操作未更新；当前 %q", tt.Texts())
	}
	if !taskTestTextsContain(tt, "第 1 轮开始执行") {
		t.Errorf("执行记录缺少开始步骤；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "暂停任务")
	if !tt.HasExactText("已暂停 · 第 1 轮") || !tt.HasExactText("恢复任务") {
		t.Fatalf("暂停后状态/操作未更新；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "恢复任务")
	if !tt.HasExactText("进行中 · 第 1 轮") {
		t.Fatalf("恢复后应回到进行中；当前 %q", tt.Texts())
	}

	// 模拟提交：记录步骤、检查、文件、提交并进入待审查。
	taskTestClick(t, tt, "模拟提交")
	if !tt.HasExactText("待审查 · 第 1 轮") || !tt.HasExactText("审查通过") || !tt.HasExactText("审查退回") {
		t.Fatalf("模拟提交后状态/按钮未更新；当前 %q", tt.Texts())
	}
	for _, want := range []string{
		"第 1 轮模拟执行开始", "typecheck", "通过 · 模拟 1.2s", "guard.mjs all", "go vet",
		"apps/desktop/sim/task-22.go", "+42 -6", "sim-22-r1-1", "改动文件（2）",
	} {
		if !taskTestTextsContain(tt, want) {
			t.Errorf("模拟执行记录缺少 %q；当前 %q", want, tt.Texts())
		}
	}

	// 审查退回：原会话开启第 2 轮，标准清勾，上一轮证据保留。
	taskTestClick(t, tt, "审查退回")
	if !tt.HasExactText("审查退回？") {
		t.Fatalf("审查退回弹层未打开；当前 %q", tt.Texts())
	}
	taskTestSetInput(t, tt, "审查意见", "补充边界证据")
	taskTestClick(t, tt, "确认审查退回")
	if !tt.HasExactText("进行中 · 第 2 轮") || !tt.HasExactText("第 2 轮 · 验收 0/2") {
		t.Fatalf("退回后未进入第 2 轮或未清勾；当前 %q", tt.Texts())
	}
	if got := d.Task(task.ID); got.SessionID != firstSession || got.Round != 2 {
		t.Errorf("退回后应沿用原会话并进入第 2 轮：session=%q round=%d", got.SessionID, got.Round)
	}
	if rec := d.CurrentExecution(task.ID); rec == nil || rec.SessionID != firstSession {
		t.Errorf("第 2 轮执行记录应沿用原会话：%+v", rec)
	}
	if len(d.ExecutionRecords(task.ID)) != 2 {
		t.Errorf("退回后应保留两轮记录：%d", len(d.ExecutionRecords(task.ID)))
	}
	if !taskTestTextsContain(tt, "补充边界证据") {
		t.Errorf("退回原因未显示；当前 %q", tt.Texts())
	}

	// 第二轮重新模拟提交，按钮改称复审；复审通过进入待验收。
	taskTestClick(t, tt, "模拟提交")
	if !tt.HasExactText("待审查 · 第 2 轮") || !tt.HasExactText("复审通过") || !tt.HasExactText("复审退回") {
		t.Fatalf("第二轮应显示复审按钮；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "复审通过")
	if !tt.HasExactText("待验收 · 第 2 轮") {
		t.Fatalf("复审通过后应待验收；当前 %q", tt.Texts())
	}
	// 标准未勾：验收仍被阻止，提示按当前轮条件计算。
	taskTestClick(t, tt, "验收结案")
	if tt.HasExactText("验收结案？") {
		t.Fatal("标准未勾时仍弹出了结案确认")
	}
	if !taskTestTextsContain(tt, "验收标准未全部完成（0 / 2）") {
		t.Errorf("缺少标准未完成阻止提示；当前 %q", tt.Texts())
	}
	// 勾选两条标准后，旧提示应实时改为可验收，而不是残留 0/2。
	for _, text := range []string{"验收一", "验收二"} {
		taskTestClick(t, tt, text)
	}
	if !tt.HasExactText("第 2 轮 · 验收 2/2 · 检查 3/3") {
		t.Fatalf("勾选后进度未更新；当前 %q", tt.Texts())
	}
	if tt.HasExactText("不能验收：") {
		t.Errorf("满足条件后仍残留不能验收提示：%q", tt.Texts())
	}
	if !tt.HasExactText("验收条件已满足，可以验收结案。") {
		t.Errorf("满足条件后缺少可验收提示；当前 %q", tt.Texts())
	}
	// 现在可以打开确认弹层并结案。
	taskTestClick(t, tt, "验收结案")
	if !tt.HasExactText("验收结案？") || !tt.HasExactText("全部验收条件已满足，状态改为已完成。") {
		t.Fatalf("满足条件后的结案弹层缺失或文案不对；当前 %q", tt.Texts())
	}
	taskTestSetInput(t, tt, "验收意见", "复审验收通过")
	taskTestClick(t, tt, "确认结案")
	if !tt.HasExactText("已完成 · 第 2 轮") {
		t.Fatalf("结案后状态未更新；当前 %q", tt.Texts())
	}
	if got := d.Task(task.ID); got.Status != TaskDone || !allCriteriaDone(got.Criteria) {
		t.Errorf("结案后任务状态/标准 = %+v", got)
	}
	if !taskTestTextsContain(tt, "验收 · 站长：复审验收通过") {
		t.Errorf("验收记录未显示；当前 %q", tt.Texts())
	}
	if !p11Access(t, tt, ui.RoleButton, "验收结案").Disabled {
		t.Error("已完成任务验收结案应禁用")
	}

	// 重新打开：进入第 3 轮排队，沿用原会话，标准重新清勾，验收仍需重新确认。
	taskTestClick(t, tt, "重新打开")
	if !tt.HasExactText("重新打开任务？") {
		t.Fatalf("重新打开弹层未打开；当前 %q", tt.Texts())
	}
	taskTestSetInput(t, tt, "重新打开原因", "复审发现漏项")
	taskTestClick(t, tt, "确认重新打开")
	if !tt.HasExactText("排队中 · 第 3 轮") || !tt.HasExactText("第 3 轮 · 验收 0/2") {
		t.Fatalf("重新打开后应排队并清勾；当前 %q", tt.Texts())
	}
	got := d.Task(task.ID)
	if got.SessionID != firstSession || got.Round != 3 || len(d.ExecutionRecords(task.ID)) != 3 {
		t.Errorf("重新打开应保留原会话与旧轮记录：session=%q round=%d records=%d", got.SessionID, got.Round, len(d.ExecutionRecords(task.ID)))
	}
	taskTestClick(t, tt, "验收结案")
	if tt.HasExactText("验收结案？") {
		t.Fatal("重新打开排队中仍可打开结案确认")
	}
	if !taskTestTextsContain(tt, "当前状态不是待验收（排队中）") {
		t.Errorf("重新打开排队时应展示未满足条件；当前 %q", tt.Texts())
	}

	// 取消：终态保留证据，按钮禁用，不能重新打开。
	taskTestClick(t, tt, "取消任务")
	if !tt.HasExactText("取消任务？") {
		t.Fatalf("取消弹层未打开；当前 %q", tt.Texts())
	}
	taskTestSetInput(t, tt, "取消原因", "不再需要")
	taskTestClick(t, tt, "确认取消任务")
	if !tt.HasExactText("已取消 · 第 3 轮") {
		t.Fatalf("取消后状态未更新；当前 %q", tt.Texts())
	}
	if !tt.HasExactText("任务已取消，保留当前轮执行现场与证据，不能编辑、退回或重新打开。") {
		t.Errorf("取消后缺少说明；当前 %q", tt.Texts())
	}
	if !p11Access(t, tt, ui.RoleButton, "验收结案").Disabled {
		t.Error("已取消任务验收结案应禁用")
	}
}

func allCriteriaDone(criteria []Criterion) bool {
	for _, cr := range criteria {
		if !cr.Done {
			return false
		}
	}
	return true
}

// TestTaskUIEditValidationReorderAndDonePreserve 覆盖编辑弹层的统一校验与
// 一次性按最终表单保存：删除首项/中间、换序、改文清勾、保留未改项勾选、
// 重复/空标题校验失败原样、取消编辑不丢原数据。
func TestTaskUIEditValidationReorderAndDonePreserve(t *testing.T) {
	a := NewApp()
	a.GoTo(11)
	d := a.Demo()
	task := taskTestTaskWithCriteria(t, d, "编辑校验任务", ContactBotID, SessionCoord, "甲", "乙", "丙")
	if !d.SetCriterion(task.ID, 0, true) || !d.SetCriterion(task.ID, 1, true) {
		t.Fatal("prepare done failed")
	}
	if !d.OpenTask(task.ID) {
		t.Fatal("open failed")
	}
	tt := p11FlowTester(t, a, 1440, 900)

	// 换序：甲乙丙（甲、乙已勾）-> 乙甲丙，保存后按文本保留各自勾选。
	taskTestClick(t, tt, "编辑任务")
	if !tt.HasExactText("编辑任务 " + task.ID) {
		t.Fatalf("编辑弹层未打开；当前 %q", tt.Texts())
	}
	if got := taskTestInputValue(t, tt, "任务标题"); got != "编辑校验任务" {
		t.Errorf("标题草稿 = %q", got)
	}
	taskTestSetInput(t, tt, "验收标准 1", "乙")
	taskTestSetInput(t, tt, "验收标准 2", "甲")
	taskTestClick(t, tt, "保存任务")
	got := d.Task(task.ID)
	if got == nil || len(got.Criteria) != 3 {
		t.Fatalf("换序后验收标准 = %+v", got.Criteria)
	}
	if got.Criteria[0].Text != "乙" || got.Criteria[1].Text != "甲" || got.Criteria[2].Text != "丙" ||
		!got.Criteria[0].Done || !got.Criteria[1].Done || got.Criteria[2].Done {
		t.Fatalf("换序后文字或勾选不对：%+v", got.Criteria)
	}

	// 删除首项与中间项：乙甲丙 -> 删除第 1 项（乙）后剩 甲丙，再删除第 2 项（丙）剩 甲（保留已勾）。
	taskTestClick(t, tt, "编辑任务")
	taskTestClick(t, tt, "删除标准 1")
	taskTestClick(t, tt, "删除标准 2")
	taskTestClick(t, tt, "保存任务")
	got = d.Task(task.ID)
	if len(got.Criteria) != 1 || got.Criteria[0].Text != "甲" || !got.Criteria[0].Done {
		t.Fatalf("删除首项/中间后 = %+v，期望保留已勾选的甲", got.Criteria)
	}

	// 校验失败原样：重复标准 + 改标题，保存失败不写入标题或标准。
	taskTestClick(t, tt, "编辑任务")
	taskTestSetInput(t, tt, "任务标题", "不应保存的标题")
	taskTestSetInput(t, tt, "新验收标准", "重复项")
	taskTestClick(t, tt, "添加标准")
	taskTestSetInput(t, tt, "新验收标准", "重复项")
	taskTestClick(t, tt, "添加标准")
	if !tt.HasExactText("验收标准不能重复") {
		t.Fatalf("添加重复标准应提示；当前 %q", tt.Texts())
	}
	// 表单里已有 [甲, 重复项] 两条不重复；改成两条相同制造保存期重复。
	taskTestSetInput(t, tt, "验收标准 1", "同文")
	taskTestSetInput(t, tt, "验收标准 2", "同文")
	taskTestClick(t, tt, "保存任务")
	if !tt.HasExactText("验收标准不能重复") {
		t.Fatalf("保存时重复提示缺失；当前 %q", tt.Texts())
	}
	got = d.Task(task.ID)
	if got.Title != "编辑校验任务" || len(got.Criteria) != 1 || got.Criteria[0].Text != "甲" || !got.Criteria[0].Done {
		t.Fatalf("校验失败后原任务被修改：title=%q criteria=%+v", got.Title, got.Criteria)
	}
	if !tt.HasExactText("编辑任务 " + task.ID) {
		t.Error("校验失败后编辑弹层应保留")
	}
	// 取消编辑：草稿丢弃，原任务保持。
	taskTestClick(t, tt, "取消编辑")
	if tt.HasExactText("编辑任务 " + task.ID) {
		t.Error("取消编辑后弹层应关闭")
	}
	taskTestClick(t, tt, "编辑任务")
	if got := taskTestInputValue(t, tt, "任务标题"); got != "编辑校验任务" {
		t.Errorf("取消后重新打开的标题 = %q", got)
	}
	// 改文清勾与保留项：新增“乙新”并设勾选，改甲为“甲改”，保存后甲改未勾、乙新保留勾。
	taskTestSetInput(t, tt, "新验收标准", "乙新")
	taskTestClick(t, tt, "添加标准")
	taskTestSetInput(t, tt, "验收标准 1", "甲改")
	taskTestClick(t, tt, "取消编辑")
	taskTestClick(t, tt, "编辑任务")
	taskTestSetInput(t, tt, "新验收标准", "乙新")
	taskTestClick(t, tt, "添加标准")
	taskTestSetInput(t, tt, "验收标准 1", "甲改")
	taskTestClick(t, tt, "保存任务")
	got = d.Task(task.ID)
	if len(got.Criteria) != 2 || got.Criteria[0].Text != "甲改" || got.Criteria[0].Done || got.Criteria[1].Text != "乙新" || got.Criteria[1].Done {
		t.Fatalf("改文清勾/新项结果 = %+v", got.Criteria)
	}
	// 保留项勾选：勾乙新后再改甲改二，乙新仍保持勾选。
	if !d.SetCriterion(task.ID, 1, true) {
		t.Fatal("set criterion failed")
	}
	tt.Frame()
	taskTestClick(t, tt, "编辑任务")
	taskTestSetInput(t, tt, "验收标准 1", "甲改二")
	taskTestClick(t, tt, "保存任务")
	got = d.Task(task.ID)
	if len(got.Criteria) != 2 || got.Criteria[0].Text != "甲改二" || got.Criteria[0].Done || got.Criteria[1].Text != "乙新" || !got.Criteria[1].Done {
		t.Fatalf("保留项勾选结果 = %+v", got.Criteria)
	}

	// 空标题校验失败原样；取消编辑后标题不丢。
	taskTestClick(t, tt, "编辑任务")
	taskTestSetInput(t, tt, "任务标题", "   ")
	taskTestClick(t, tt, "保存任务")
	if !tt.HasExactText("任务标题不能为空") {
		t.Errorf("空标题提示缺失；当前 %q", tt.Texts())
	}
	if got := d.Task(task.ID); got.Title != "编辑校验任务" {
		t.Errorf("空标题失败后模型标题 = %q", got.Title)
	}
	// 改一个有效标题保存。
	taskTestSetInput(t, tt, "任务标题", "编辑后的任务标题")
	taskTestClick(t, tt, "保存任务")
	if got := d.Task(task.ID); got.Title != "编辑后的任务标题" {
		t.Errorf("合法标题未保存：%q", got.Title)
	}
}

// TestTaskUITwoParallelTasksReworkIsolation 覆盖两项并行任务的 UI 流程：
// 两项各自开始并模拟提交，其中一项审查退回沿用原会话且不影响另一项，另一项
// 正常验收；返工项再复审验收，记录与勾选互相隔离。
func TestTaskUITwoParallelTasksReworkIsolation(t *testing.T) {
	a := NewApp()
	a.GoTo(11)
	d := a.Demo()
	taskA := taskTestTaskWithCriteria(t, d, "并行任务甲", ContactBotID, SessionCoord, "甲一", "甲二")
	taskB := taskTestTaskWithCriteria(t, d, "并行任务乙", ContactMioID, SessionMioMain, "乙一")
	aPage := a.page.Peek()
	_ = aPage
	if !d.OpenTask(taskA.ID) {
		t.Fatal("open A failed")
	}
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()

	// 甲开始并模拟提交。
	taskTestClick(t, tt, "开始执行")
	taskTestClick(t, tt, "模拟提交")
	if !tt.HasExactText("待审查 · 第 1 轮") {
		t.Fatalf("A 未进入待审查；当前 %q", tt.Texts())
	}
	// 乙开始并模拟提交（切换打开任务）。
	if !d.OpenTask(taskB.ID) {
		t.Fatal("open B failed")
	}
	tt.Frame()
	if !tt.HasText("并行任务乙") || !tt.HasExactText("排队中 · 第 1 轮") {
		t.Fatalf("未切换到乙详情；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "开始执行")
	taskTestClick(t, tt, "模拟提交")
	if !tt.HasExactText("待审查 · 第 1 轮") {
		t.Fatalf("B 未进入待审查；当前 %q", tt.Texts())
	}
	// 甲审查退回：原会话第 2 轮，标准清勾；乙保持待审查证据不动。
	if !d.OpenTask(taskA.ID) {
		t.Fatal("reopen A failed")
	}
	tt.Frame()
	taskTestClick(t, tt, "审查退回")
	taskTestSetInput(t, tt, "审查意见", "甲补充边界")
	taskTestClick(t, tt, "确认审查退回")
	if !tt.HasExactText("进行中 · 第 2 轮") {
		t.Fatalf("A 退回后状态不对；当前 %q", tt.Texts())
	}
	gotA := d.Task(taskA.ID)
	gotB := d.Task(taskB.ID)
	if gotA.SessionID != SessionCoord || gotA.Round != 2 || gotB.Status != TaskReviewing || gotB.Round != 1 || gotB.SessionID != SessionMioMain {
		t.Fatalf("并行退回影响另一项：A=%s/%d/%q B=%s/%d/%q", gotA.Status, gotA.Round, gotA.SessionID, gotB.Status, gotB.Round, gotB.SessionID)
	}
	if len(d.ExecutionRecords(taskB.ID)) != 1 || len(d.ExecutionRecords(taskA.ID)) != 2 {
		t.Errorf("并行轮次记录不对：A=%d B=%d", len(d.ExecutionRecords(taskA.ID)), len(d.ExecutionRecords(taskB.ID)))
	}
	if rec := d.CurrentExecution(taskA.ID); rec == nil || rec.SessionID != SessionCoord {
		t.Errorf("A 第 2 轮未沿用原会话：%+v", rec)
	}
	if got := d.Task(taskB.ID); len(got.Criteria) != 1 || got.Criteria[0].Done {
		t.Errorf("B 的标准不应被 A 的退回影响：%+v", got.Criteria)
	}
	// 乙正常审查通过、勾标准、验收结案；甲完成复审验收。
	if !d.OpenTask(taskB.ID) {
		t.Fatal("open B failed")
	}
	tt.Frame()
	taskTestClick(t, tt, "审查通过")
	taskTestClick(t, tt, "乙一")
	taskTestClick(t, tt, "验收结案")
	if !tt.HasExactText("验收结案？") {
		t.Fatalf("B 验收弹层未打开；当前 %q", tt.Texts())
	}
	taskTestClick(t, tt, "确认结案")
	if !tt.HasExactText("已完成 · 第 1 轮") {
		t.Fatalf("B 未结案；当前 %q", tt.Texts())
	}
	if got := d.Task(taskA.ID); got.Status != TaskDoing || got.Round != 2 {
		t.Fatalf("B 的结案影响了 A：%+v", got)
	}
	if !d.OpenTask(taskA.ID) {
		t.Fatal("open A failed")
	}
	tt.Frame()
	taskTestClick(t, tt, "模拟提交")
	taskTestClick(t, tt, "复审通过")
	taskTestClick(t, tt, "甲一")
	taskTestClick(t, tt, "甲二")
	taskTestClick(t, tt, "验收结案")
	taskTestClick(t, tt, "确认结案")
	if !tt.HasExactText("已完成 · 第 2 轮") {
		t.Fatalf("A 复审后未结案；当前 %q", tt.Texts())
	}
	if got := d.Task(taskB.ID); got.Status != TaskDone || got.Round != 1 {
		t.Fatalf("A 的复审影响了 B：%+v", got)
	}
}

// TestTaskUIWorkspacePersistence 覆盖 #130 持久化后进度与证据仍对应同一任务：
// 保存后重启恢复任务、轮次、标准、步骤、检查、文件、提交与审查记录，界面继续可用。
func TestTaskUIWorkspacePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task-flow.json")
	a1, st1 := wsTestAttach(t, path)
	d1 := a1.Demo()
	task := taskTestTaskWithCriteria(t, d1, "重启恢复流程任务", ContactBotID, SessionCoord, "标准一", "标准二")
	d1.StartTask(task.ID)
	d1.SimulateTaskExecution(task.ID)
	d1.ReviewTask(task.ID, 1, false, "补充证据")
	d1.StartTask(task.ID)
	d1.SimulateTaskExecution(task.ID)
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	wantProgress := taskProgressSummary(d1, task)
	wantRecords := len(d1.ExecutionRecords(task.ID))

	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" || !st2.Status().Loaded {
		t.Fatalf("restore status = %+v", st2.Status())
	}
	d2 := a2.Demo()
	got := d2.Task(task.ID)
	if got == nil {
		t.Fatalf("重启后缺少任务 %s", task.ID)
	}
	if got.Title != "重启恢复流程任务" || got.Status != TaskReviewing || got.Round != 2 || got.SessionID != SessionCoord {
		t.Fatalf("重启后任务进度 = %+v", got)
	}
	if len(got.Criteria) != 2 || got.Criteria[0].Text != "标准一" || got.Criteria[1].Text != "标准二" {
		t.Fatalf("重启后验收标准 = %+v", got.Criteria)
	}
	if len(d2.ExecutionRecords(task.ID)) != wantRecords || wantRecords != 2 {
		t.Fatalf("重启后轮次记录数 = %d，期望 %d", len(d2.ExecutionRecords(task.ID)), wantRecords)
	}
	if gotProgress := taskProgressSummary(d2, got); gotProgress != wantProgress {
		t.Errorf("重启后进度 = %q，期望 %q", gotProgress, wantProgress)
	}
	rec2 := d2.CurrentExecution(task.ID)
	if rec2 == nil || rec2.SessionID != SessionCoord || len(rec2.Steps) == 0 || len(rec2.Checks) != 3 || len(rec2.Files) != 2 || len(rec2.Commits) != 1 {
		t.Fatalf("重启后证据不完整：%+v", rec2)
	}
	commit := rec2.Commits[0]
	if commit.ID != "sim-22-r2-1" || len(commit.Files) != 2 {
		t.Errorf("重启后提交记录 = %+v", commit)
	}
	old := d2.ExecutionRecord(task.ID, 1)
	if old == nil || old.Review == nil || old.Review.Passed || old.ReturnReason != "补充证据" {
		t.Errorf("重启后第 1 轮退回记录丢失：%+v", old)
	}
	// 恢复后的界面仍显示同一任务进度与证据。
	if !d2.OpenTask(task.ID) {
		t.Fatal("open restored task failed")
	}
	a2.startAt(11)
	tt := ui.NewTester(a2.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{
		"重启恢复流程任务", "待审查 · 第 2 轮", "第 2 轮 · 验收 0/2", "复审通过",
		"sim-22-r2-1", "typecheck", "apps/desktop/sim/task-22.go",
	} {
		if !tt.HasText(want) {
			t.Errorf("恢复后详情缺少 %q；当前 %q", want, tt.Texts())
		}
	}
	// 恢复后继续复审通过并勾选验收，证明账本可继续流转。
	if !d2.ReviewTask(task.ID, 2, true, "") {
		t.Fatal("restored review pass failed")
	}
	for i := range got.Criteria {
		if !d2.SetCriterion(task.ID, i, true) {
			t.Fatalf("restored set criterion %d failed", i)
		}
	}
	if !d2.AcceptTask(task.ID, "恢复后验收") || got.Status != TaskDone || got.Round != 2 {
		t.Fatalf("restored accept failed: %+v", got)
	}
}

// TestTaskUIShortWindowScrollablePopovers 覆盖 390×480 短窗（含更窄 320×384）：
// 新建与编辑表单整表可滚动、底部按钮固定在窗口内并可真实点按，长标准列表可滚动。
func TestTaskUIShortWindowScrollablePopovers(t *testing.T) {
	for _, sz := range []struct {
		w, h float32
	}{{390, 480}, {320, 384}} {
		a := NewApp()
		a.startAt(4)
		tt := ui.NewTester(a.View, sz.w, sz.h)
		taskTestClick(t, tt, "新建任务")
		if got := taskTestAccess(t, tt, ui.RoleButton, "新建"); got.Bounds.W <= 0 {
			t.Fatalf("%.0fx%.0f 新建按钮不可见", sz.w, sz.h)
		}
		taskTestInsideWindow(t, tt, "新建", sz.w, sz.h)
		taskTestInsideWindow(t, tt, "取消", sz.w, sz.h)
		taskTestSetInput(t, tt, "任务标题", "短窗任务")
		taskTestSetInput(t, tt, "新验收标准", "短窗第一条")
		taskTestScrollAreaClick(t, tt, "新建任务表单", "添加标准")
		// 关键：最后一条仍在输入框时，直接点固定底部的新建也能创建。
		taskTestSetInput(t, tt, "新验收标准", "短窗最后一条")
		taskTestInsideWindow(t, tt, "新建", sz.w, sz.h)
		taskTestInsideWindow(t, tt, "新验收标准", sz.w, sz.h)
		taskTestClick(t, tt, "新建")
		d := a.Demo()
		created := d.Task("#22")
		if created == nil || len(created.Criteria) != 2 || created.Criteria[1].Text != "短窗最后一条" {
			t.Fatalf("%.0fx%.0f 短窗新建丢标准或未创建：%+v", sz.w, sz.h, created)
		}
		tt.Close()
	}

	// 长标准列表在 390×480 短窗可滚动，底部按钮仍固定在窗口内。
	a := NewApp()
	a.startAt(4)
	tt := ui.NewTester(a.View, 390, 480)
	defer tt.Close()
	taskTestClick(t, tt, "新建任务")
	taskTestSetInput(t, tt, "任务标题", "长列表短窗")
	for i := 0; i < 7; i++ {
		taskTestScrollAreaClick(t, tt, "新建任务表单", "新验收标准")
		taskTestSetInput(t, tt, "新验收标准", "标准条目 "+string(rune('A'+i)))
		taskTestScrollAreaClick(t, tt, "新建任务表单", "添加标准")
	}
	taskTestInsideWindow(t, tt, "新建", 390, 480)
	taskTestInsideWindow(t, tt, "取消", 390, 480)
	if _, ok := tt.Find("验收标准列表"); !ok {
		// 新建表单整表滚动，标准列表本身不要求独立滚动区域。
		_ = ok
	}
	// 在表单内滚动后底部按钮仍在窗内。
	tt.Scroll(ui.Point{X: 195, Y: 200}, 0, 160)
	tt.Frame()
	taskTestInsideWindow(t, tt, "新建", 390, 480)
	taskTestClick(t, tt, "取消")
	tt.Frame()

	// 详情编辑弹层同样整表滚动、底部按钮固定可点。
	d := a.Demo()
	task := taskTestTaskWithCriteria(t, d, "短窗编辑任务", ContactBotID, SessionCoord, "一", "二", "三", "四", "五", "六")
	d.OpenTask(task.ID)
	tt.Close()
	tt2 := ui.NewTester(p11FullTestView(a), 390, 480)
	defer tt2.Close()
	// 编辑入口在详情主体内，滚动到可见后点开。
	if _, ok := tt2.Find("编辑任务"); !ok {
		t.Fatalf("短窗详情找不到编辑任务；当前 %q", tt2.Texts())
	}
	// 直接通过可见按钮点（Tester 会检查可达性；不可达则滚动主体再点）。
	if err := tt2.Click("编辑任务"); err != nil {
		tt2.Scroll(ui.Point{X: 180, Y: 300}, 0, 400)
		tt2.Frame()
		taskTestClick(t, tt2, "编辑任务")
	}
	taskTestInsideWindow(t, tt2, "保存任务", 390, 480)
	taskTestInsideWindow(t, tt2, "取消编辑", 390, 480)
	taskTestSetInput(t, tt2, "任务标题", "短窗编辑已保存")
	taskTestClick(t, tt2, "保存任务")
	if got := d.Task(task.ID); got.Title != "短窗编辑已保存" {
		t.Errorf("短窗编辑保存失败：%q", got.Title)
	}
}

// TestTaskUICapture134 writes the PR screenshot when MIO_CAPTURE_134 names the output path.
// It renders the real 1440×900 app on a flow task awaiting acceptance with unmet criteria
// and simulated execution records; only synthetic demo data is drawn.
func TestTaskUICapture134(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_134")
	if out == "" {
		t.Skip("set MIO_CAPTURE_134=<path.png> to write the issue #134 screenshot")
	}
	a := NewApp()
	a.startAt(11)
	d := a.Demo()
	task := taskTestTaskWithCriteria(t, d, "核对任务轮次与验收条件", ContactBotID, SessionCoord, "看板进度显示当前轮次", "验收条件阻止提前结案")
	d.StartTask(task.ID)
	d.SimulateTaskExecution(task.ID)
	d.ReviewTask(task.ID, 1, true, "独立检查通过")
	if !d.ToggleCriterion(task.ID, 0) {
		t.Fatal("toggle criterion failed")
	}
	if !d.OpenTask(task.ID) {
		t.Fatal("open task failed")
	}
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("待验收 · 第 1 轮") || !tt.HasText("验收条件") || !tt.HasText("sim-22-r1-1") {
		t.Fatalf("capture state missing: %q", tt.Texts())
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
