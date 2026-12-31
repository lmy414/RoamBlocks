package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func p18Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1.0 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p18NewTest(t *testing.T, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(18)
	tt := ui.NewTester(a.View, width, height)
	t.Cleanup(tt.Close)
	return a, tt
}

func p18Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v、名称 %q 的控件，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p18CountRegions(tt *ui.Tester, name string) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleRegion && info.Name == name {
			n++
		}
	}
	return n
}

func p18MustFind(t *testing.T, tt *ui.Tester, what string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(what)
	if !ok {
		t.Fatalf("找不到 %q，当前文字 %q", what, tt.Texts())
	}
	return r
}

// TestP18Registry 核对本页注册标题、无右栏、不套外壳。
func TestP18Registry(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	if got, want := a.pageTitle(18), "移动端 390px 套页 · 对话、抽屉与折叠看板"; got != want {
		t.Errorf("第 18 页标题 = %q，期望 %q", got, want)
	}
	if a.HasPanel() {
		t.Error("第 18 页不应有右栏面板")
	}
	// 不套外壳：外壳的设置顶栏与工作台栏不应出现。
	if tt.HasText("返回工作台") {
		t.Error("第 18 页不套外壳，不应出现设置页的外壳顶栏")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "切换右侧面板"); ok {
		t.Error("第 18 页不套外壳，不应出现外壳的面板开关")
	}
}

// TestP18WideLayout 核对 1440×900 的三幅手机、文案与几何位置。
func TestP18WideLayout(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	_ = a

	for _, want := range []string{
		"移动端 390px 响应式套页",
		"桌面会话实时同步 · 触控目标 ≥ 44px · 输入字号 16px",
		"390 × 796",
		"对话与工具流",
		"侧栏抽屉（84% · 328px）",
		"任务详情与 72px 渐隐折叠",
		// 对话与工具流
		"帮我看下 #12 审查通过没，通过的话发我结论。",
		"独立审查 #14 · 通过",
		"已核实：独立审查 #14 全部通过，桌面与手机实测无溢出。现等待你在电脑或手机上点「批准热更新」。",
		"热更新待确认",
		"v0.3.17",
		"稍后",
		"批准热更新",
		"Claude Sonnet 4 · 高",
		"28%",
		"看板", "定时", "记忆", "设置",
		// 会话抽屉
		"项目 Bots",
		"RoamBlocks 工程 Bot",
		"侧栏重构 · 审查中",
		"热更新待你确认",
		"刚刚",
		"统筹",
		"开发 · 侧栏重构",
		"独立审查 · #14",
		// 任务详情
		"#12 任务详情",
		"侧栏与看板去杂乱",
		"进行中 · 第 2 轮",
		"验收说明",
		"展开全部说明",
		"活动记录",
		"第 2 轮补证已提交，等待验收。",
		"19:31",
		"退回修改",
		"验收结案",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q", want)
		}
	}
	if !tt.HasText("物理隔离 Mio 与项目 Bots，执行会话缩进挂在统筹下方。") {
		t.Error("验收说明应显示定稿 5 条")
	}
	if !tt.HasText("独立审查通过后由站长手动确认热更新，自动保留上一版快照。") {
		t.Error("验收说明应包含第 5 条")
	}

	// 三幅手机 390×796，水平位置 99 / 525 / 951，顶部 87。
	p1 := p18MustFind(t, tt, "移动端对话")
	p2 := p18MustFind(t, tt, "移动端侧栏抽屉")
	p3 := p18MustFind(t, tt, "移动端任务详情")
	for i, p := range []ui.Rect{p1, p2, p3} {
		p18Near(t, "手机宽", p.W, 390)
		p18Near(t, "手机高", p.H, 796)
		p18Near(t, "手机顶部", p.Y, 87)
		wantX := float32(99 + i*(390+36))
		p18Near(t, "手机左边", p.X, wantX)
	}
	// 抽屉面板宽 328。
	drawer := p18MustFind(t, tt, "会话抽屉")
	p18Near(t, "抽屉宽", drawer.W, 328)

	// 输入框 16px 原生输入与发送按钮。
	field := p18Access(t, tt, ui.RoleTextField, "发消息")
	if field.Placeholder != "发消息…" {
		t.Errorf("输入框占位 = %q", field.Placeholder)
	}
	send := p18Access(t, tt, ui.RoleButton, "发送")
	if send.Bounds.W < 35 || send.Bounds.H < 35 {
		t.Errorf("发送按钮尺寸 = %v×%v", send.Bounds.W, send.Bounds.H)
	}

	// 触控目标：顶栏按钮 44×44。
	for _, name := range []string{"打开侧栏", "打开看板", "返回看板"} {
		btn := p18Access(t, tt, ui.RoleButton, name)
		if btn.Bounds.W < 44 || btn.Bounds.H < 44 {
			t.Errorf("%s 尺寸 = %v×%v，期望 ≥ 44", name, btn.Bounds.W, btn.Bounds.H)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", u)
	}
}

// TestP18ApprovalAndFold 核对模拟审批（共享 hot-update-14）、稍后与验收说明折叠。
func TestP18ApprovalAndFold(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	d := a.Demo()
	if ap := d.Approval("hot-update-14"); ap == nil || ap.Status != ApprovalPending {
		t.Fatalf("初始审批应为待确认：%+v", ap)
	}
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	if d.Approval("hot-update-14").Status != ApprovalPending {
		t.Error("稍后不应改动共享审批")
	}
	if !tt.HasExactText("已稍后提醒 · 仍待确认") {
		t.Errorf("稍后缺少本页提示，当前文字 %q", tt.Texts())
	}
	if err := tt.Click("批准热更新"); err != nil {
		t.Fatal(err)
	}
	if got := d.Approval("hot-update-14").Status; got != ApprovalApproved {
		t.Errorf("批准后共享审批状态 = %q，期望 %q", got, ApprovalApproved)
	}
	for _, want := range []string{
		"热更新已批准",
		"模拟执行中（本地演示：未执行任何命令）",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("批准后缺少文字 %q", want)
		}
	}
	if tt.HasExactText("稍后") || tt.HasExactText("批准热更新") {
		t.Error("批准后不应再显示待确认按钮")
	}

	// 折叠：展开后去掉渐隐，按钮换为收起说明。
	if err := tt.Click("展开全部说明"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("收起说明") || tt.HasExactText("展开全部说明") {
		t.Errorf("展开后按钮文案未切换：%q", tt.Texts())
	}
	if err := tt.Click("收起说明"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("展开全部说明") || tt.HasExactText("收起说明") {
		t.Errorf("收起后按钮文案未恢复：%q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", u)
	}
}

// TestP18SharedApprovalRejected 核对别处拒绝 hot-update-14 后本页同步显示。
func TestP18SharedApprovalRejected(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	d := a.Demo()
	if !d.ResolveApproval("hot-update-14", false) {
		t.Fatal("共享审批拒绝失败")
	}
	tt.Frame()
	for _, want := range []string{
		"热更新已拒绝",
		"已拒绝（本地模拟，未执行任何命令）",
		"热更新已拒绝",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("拒绝后缺少文字 %q", want)
		}
	}
	// 抽屉里 Mio 行的副标题同步为已拒绝。
	if !tt.HasExactText("热更新已拒绝") {
		t.Error("抽屉副标题未同步审批结果")
	}
}

// TestP18SharedTaskActions 核对退回修改、验收结案写回共享任务 #12 并更新界面。
func TestP18SharedTaskActions(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	d := a.Demo()
	task := d.Task("#12")
	if task == nil {
		t.Fatal("共享任务 #12 不存在")
	}
	if task.Status != TaskDoing || task.Round != 2 {
		t.Fatalf("初始任务状态 = %s 第 %d 轮", task.Status, task.Round)
	}
	if err := tt.Click("退回修改"); err != nil {
		t.Fatal(err)
	}
	if task.Status != TaskDoing || task.Round != 3 {
		t.Errorf("退回后任务 = %s 第 %d 轮，期望进行中第 3 轮", task.Status, task.Round)
	}
	if !tt.HasExactText("进行中 · 第 3 轮") {
		t.Errorf("退回后页头未显示第 3 轮：%q", tt.Texts())
	}
	if !tt.HasExactText("站长") || !tt.HasText("退回修改") {
		t.Error("活动记录未显示站长退回事件")
	}
	if err := tt.Click("验收结案"); err != nil {
		t.Fatal(err)
	}
	if task.Status != TaskDone {
		t.Errorf("结案后任务状态 = %q，期望 %q", task.Status, TaskDone)
	}
	if !tt.HasExactText("已完成 · 第 3 轮") {
		t.Errorf("结案后页头未显示已完成：%q", tt.Texts())
	}
	accept := p18Access(t, tt, ui.RoleButton, "验收结案")
	if !accept.Disabled {
		t.Error("已完成任务的验收结案按钮应禁用")
	}
	events := len(task.Timeline)
	if err := tt.Click("验收结案"); err == nil && len(task.Timeline) != events {
		t.Error("已禁用的验收结案不应再追加事件")
	}
}

// TestP18WideControls 核对宽屏里的手机控制：Esc 关抽屉、更多菜单与返回对话。
func TestP18WideControls(t *testing.T) {
	_, tt := p18NewTest(t, 1440, 900)
	if got := p18CountRegions(tt, "移动端对话"); got != 1 {
		t.Fatalf("初始对话手机 = %d，期望 1", got)
	}
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 1 {
		t.Fatalf("初始抽屉手机 = %d，期望 1", got)
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("复制任务编号") || !tt.HasExactText("回到对话") {
		t.Fatalf("更多菜单未打开：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasExactText("复制任务编号") {
		t.Error("Esc 应先关闭更多菜单")
	}
	if p18CountRegions(tt, "移动端任务详情") != 1 {
		t.Error("Esc 只关菜单，不应改变手机状态")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("回到对话"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端任务详情"); got != 0 {
		t.Errorf("回到对话后详情手机 = %d，期望 0", got)
	}
	if got := p18CountRegions(tt, "移动端对话"); got != 2 {
		t.Errorf("回到对话后对话手机 = %d，期望 2", got)
	}
}

// TestP18WideEscClosesDrawer 核对 Esc 关闭抽屉状态回到对话。
func TestP18WideEscClosesDrawer(t *testing.T) {
	a, tt := p18NewTest(t, 1440, 900)
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 1 {
		t.Fatalf("初始抽屉手机 = %d，期望 1", got)
	}
	tt.Key(0, ui.KeyEscape)
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 0 {
		t.Errorf("Esc 后抽屉手机 = %d，期望 0", got)
	}
	if got := p18CountRegions(tt, "移动端对话"); got != 2 {
		t.Errorf("Esc 后对话手机 = %d，期望 2（原对话 + 原抽屉）", got)
	}
	if err := tt.Click("打开侧栏"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 1 {
		t.Errorf("对话手机打开侧栏后抽屉手机 = %d，期望 1", got)
	}
	// 再按 Esc 关闭刚打开的抽屉。
	tt.Key(0, ui.KeyEscape)
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 0 {
		t.Errorf("第二次 Esc 后抽屉手机 = %d，期望 0", got)
	}
	_ = a
}

// TestP18Narrow390x796 回归 390×796：手机适应可用高度，输入与底部导航固定可达，
// 三态可切换、抽屉键盘关闭、搜索过滤、折叠与返回。
func TestP18Narrow390x796(t *testing.T) {
	a, tt := p18NewTest(t, 390, 796)
	if !tt.HasExactText("移动端 390px 响应式套页") || !tt.HasExactText("390 × 796") {
		t.Fatal("窄窗口缺少顶部标题或尺寸标签")
	}
	if tt.HasText("桌面会话实时同步") {
		t.Error("窄窗口应隐藏副标题")
	}
	for _, state := range []string{"对话", "抽屉", "详情"} {
		btn := p18Access(t, tt, ui.RoleButton, "切换状态："+state)
		if btn.Bounds.Y+btn.Bounds.H > 796 {
			t.Errorf("切换状态 %s 超出视口", state)
		}
	}
	if !tt.Checked("切换状态：对话") {
		t.Error("初始应选中对话状态")
	}

	// 手机区域适应去掉标题与切换行的高度，整幅在 390×796 内。
	phone := p18MustFind(t, tt, "移动端对话")
	p18Near(t, "窄窗手机左边", phone.X, 0)
	p18Near(t, "窄窗手机顶部", phone.Y, 84)
	p18Near(t, "窄窗手机宽", phone.W, 390)
	p18Near(t, "窄窗手机高", phone.H, 708)
	if phone.Y+phone.H > 796 {
		t.Errorf("手机底部 %g 超出 796", phone.Y+phone.H)
	}

	// 输入框与发送按钮在视口内。
	field := p18Access(t, tt, ui.RoleTextField, "发消息")
	if field.Placeholder != "发消息…" {
		t.Errorf("输入占位 = %q", field.Placeholder)
	}
	if field.Bounds.Y < 0 || field.Bounds.Y+field.Bounds.H > 796 {
		t.Errorf("输入框超出视口：%+v", field.Bounds)
	}
	if field.Bounds.Y+field.Bounds.H > phone.Y+phone.H {
		t.Errorf("输入框超出手机底部：%+v", field.Bounds)
	}
	send := p18Access(t, tt, ui.RoleButton, "发送")
	if send.Bounds.Y+send.Bounds.H > 796 {
		t.Errorf("发送按钮超出视口：%+v", send.Bounds)
	}
	// 聚焦输入、打字并回车发送。
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗回归")
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if !tt.HasExactText("窄窗回归") {
		t.Errorf("回车发送未追加消息：%q", tt.Texts())
	}
	if got := p18StateOf(a).narrow.draft.Peek(); got != "" {
		t.Errorf("发送后草稿 = %q，期望清空", got)
	}
	// 等共享流式模拟回复完成后再发第二条。
	tt.Advance(3 * time.Second)
	tt.Frame()
	// 再输入并用发送按钮。
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二条")
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("第二条") {
		t.Errorf("点发送未追加消息：%q", tt.Texts())
	}

	// 底部五栏导航都在视口内且可点（≥ 44 高）。
	for _, name := range []string{"对话", "看板", "定时", "记忆", "设置"} {
		btn := p18Access(t, tt, ui.RoleButton, name)
		if btn.Bounds.Y+btn.Bounds.H > 796 {
			t.Errorf("底部导航 %s 超出视口：%+v", name, btn.Bounds)
		}
		if btn.Bounds.H < 44 || btn.Bounds.W < 60 {
			t.Errorf("底部导航 %s 尺寸偏小：%v×%v", name, btn.Bounds.W, btn.Bounds.H)
		}
		if btn.Bounds.Y < phone.Y {
			t.Errorf("底部导航 %s 不在手机底部：%v", name, btn.Bounds.Y)
		}
	}

	// 切换到抽屉：面板 328 宽，整幅可达，搜索可过滤。
	if err := tt.Click("切换状态：抽屉"); err != nil {
		t.Fatal(err)
	}
	if !tt.Checked("切换状态：抽屉") {
		t.Error("切换后应选中抽屉状态")
	}
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 1 {
		t.Errorf("抽屉状态手机 = %d，期望 1", got)
	}
	drawer := p18MustFind(t, tt, "会话抽屉")
	p18Near(t, "抽屉宽", drawer.W, 328)
	if drawer.Y+drawer.H > 796 {
		t.Errorf("抽屉超出视口：%+v", drawer)
	}
	if !tt.HasExactText("项目 Bots") || !tt.HasExactText("统筹") {
		t.Fatalf("抽屉内容缺失：%q", tt.Texts())
	}
	if err := tt.Focus("搜索会话或任务"); err != nil {
		t.Fatal(err)
	}
	tt.Type("审查")
	if !tt.HasExactText("独立审查 · #14") {
		t.Errorf("搜索审查应保留独立审查：%q", tt.Texts())
	}
	if tt.HasExactText("统筹") {
		t.Errorf("搜索审查不应显示统筹：%q", tt.Texts())
	}
	if !tt.HasExactText("RoamBlocks 工程 Bot") {
		t.Error("搜索审查应保留父行上下文")
	}
	p18StateOf(a).narrow.query.Set("不存在")
	tt.Frame()
	if !tt.HasExactText("没有匹配的会话或任务") {
		t.Errorf("无匹配时缺少空态：%q", tt.Texts())
	}
	p18StateOf(a).narrow.query.Set("")
	tt.Frame()
	if !tt.HasExactText("统筹") || !tt.HasExactText("开发 · 侧栏重构") {
		t.Error("清空搜索应恢复全部抽屉行")
	}

	// Esc 关闭抽屉回到对话。
	tt.Key(0, ui.KeyEscape)
	if got := p18CountRegions(tt, "移动端对话"); got != 1 {
		t.Errorf("Esc 后对话手机 = %d，期望 1", got)
	}
	// 对话打开侧栏，再点遮罩关闭。
	if err := tt.Click("打开侧栏"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端侧栏抽屉"); got != 1 {
		t.Errorf("打开侧栏后抽屉手机 = %d，期望 1", got)
	}
	tt.ClickAt(ui.Point{X: 360, Y: 400})
	if got := p18CountRegions(tt, "移动端对话"); got != 1 {
		t.Errorf("点遮罩后对话手机 = %d，期望 1", got)
	}

	// 切换到详情：底部操作可达、折叠、返回对话。
	if err := tt.Click("切换状态：详情"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端任务详情"); got != 1 {
		t.Errorf("详情状态手机 = %d，期望 1", got)
	}
	if !tt.HasExactText("#12 任务详情") {
		t.Error("详情缺少任务编号标题")
	}
	for _, name := range []string{"退回修改", "验收结案"} {
		btn := p18Access(t, tt, ui.RoleButton, name)
		if btn.Bounds.Y+btn.Bounds.H > 796 {
			t.Errorf("详情按钮 %s 超出视口：%+v", name, btn.Bounds)
		}
		if btn.Bounds.H < 44 {
			t.Errorf("详情按钮 %s 高度 = %v，期望 44", name, btn.Bounds.H)
		}
	}
	if err := tt.Click("展开全部说明"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("收起说明") {
		t.Error("详情展开后应显示收起说明")
	}
	if err := tt.Click("返回看板"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端对话"); got != 1 {
		t.Errorf("返回后对话手机 = %d，期望 1", got)
	}
	if a.Demo().ActiveTask() != nil {
		t.Error("返回看板应清空当前打开任务")
	}

	// 对话右侧按钮进入详情，再点详情返回。
	if err := tt.Click("打开看板"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端任务详情"); got != 1 {
		t.Errorf("打开看板后详情手机 = %d，期望 1", got)
	}
	if err := tt.Click("返回看板"); err != nil {
		t.Fatal(err)
	}
	if got := p18CountRegions(tt, "移动端对话"); got != 1 {
		t.Errorf("再返回后对话手机 = %d，期望 1", got)
	}

	// 底部导航可点：看板跳到第 4 页。
	if err := tt.Click("看板"); err != nil {
		t.Fatal(err)
	}
	if got := a.Page(); got != 4 {
		t.Errorf("点底部看板后页面 = %d，期望 4", got)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", u)
	}
}

// TestP18NarrowTallWindow 核对 390×900 时手机封顶 796 高且仍完整可达。
func TestP18NarrowTallWindow(t *testing.T) {
	_, tt := p18NewTest(t, 390, 900)
	phone := p18MustFind(t, tt, "移动端对话")
	p18Near(t, "手机高", phone.H, 796)
	p18Near(t, "手机顶部", phone.Y, 84)
	if phone.Y+phone.H > 900 {
		t.Errorf("手机底部 %g 超出 900", phone.Y+phone.H)
	}
	for _, name := range []string{"对话", "看板", "定时", "记忆", "设置"} {
		btn := p18Access(t, tt, ui.RoleButton, name)
		if btn.Bounds.Y+btn.Bounds.H > 900 {
			t.Errorf("底部导航 %s 超出视口：%+v", name, btn.Bounds)
		}
	}
}

// TestP18WideScalesToFit 核对中等宽窗口三幅手机等比缩小并完整落在窗口内。
func TestP18WideScalesToFit(t *testing.T) {
	_, tt := p18NewTest(t, 1024, 768)
	names := []string{"移动端对话", "移动端侧栏抽屉", "移动端任务详情"}
	prevRight := float32(0)
	for i, name := range names {
		r := p18MustFind(t, tt, name)
		if r.W <= 0 || r.W >= 390 {
			t.Errorf("%s 宽 = %g，期望按比例缩小", name, r.W)
		}
		if r.X < 0 || r.X+r.W > 1024 {
			t.Errorf("%s 超出窗口左右：%+v", name, r)
		}
		if r.Y < 44 || r.Y+r.H > 768 {
			t.Errorf("%s 超出窗口上下：%+v", name, r)
		}
		if i > 0 && r.X <= prevRight {
			t.Errorf("%s 与上一幅重叠：%+v", name, r)
		}
		prevRight = r.X + r.W
	}
}
