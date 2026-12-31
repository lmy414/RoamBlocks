package main

import (
	"math"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p11TestView 只画第 11 页主区，画布取定稿主卡片内的高 52 标签栏之下
// 可用区域 804×832（1440×900 窗口减去 52 轨道、240 侧栏、328 右栏和间距）。
func p11TestView(a *App) func() {
	return func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card)).Children(func() {
			a.DrawPage(11)
		})
	}
}

// p11PanelTestView 只画第 11 页右栏「交付与检查」，画布 328×832。
func p11PanelTestView(a *App) func() {
	return func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card)).Children(func() {
			a.DrawPanel()
		})
	}
}

// p11FullTestView 把第 11 页主区与右栏放在同一幅 1440×900 画面里，用于
// 跨区交互测试（勾选、意见输入、退回与结案）。
func p11FullTestView(a *App) func() {
	return func() {
		c := palette(false)
		ui.Row().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Ground),
			s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(8),
		).Children(func() {
			ui.Box().Style(
				s.Width(804), s.Height(832), s.Background(c.Card),
				s.Direction(s.Vertical), s.Overflow(s.Clip),
			).Children(func() { a.DrawPage(11) })
			ui.Box().Style(
				s.Width(328), s.Height(832), s.Background(c.Card),
				s.Direction(s.Vertical), s.Overflow(s.Clip),
			).Children(func() { a.DrawPanel() })
		})
	}
}

func p11NewTestApp(t *testing.T) *App {
	t.Helper()
	a := NewApp()
	a.GoTo(11)
	return a
}

func p11Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v 名为 %q 的控件，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p11Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.6 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p11HasSubstring(tt *ui.Tester, sub string) bool {
	for _, text := range tt.Texts() {
		if strings.Contains(text, sub) {
			return true
		}
	}
	return false
}

// TestP11Helpers 核对页面取任务的回落、状态文案与关联会话页面映射。
func TestP11Helpers(t *testing.T) {
	d := newDemo()
	if d.ActiveTask() != nil {
		t.Fatal("初始没有打开的任务")
	}
	if got := p11Task(d); got == nil || got.ID != "#12" {
		t.Fatalf("ActiveTask 为空时应回落到 #12，得到 %+v", got)
	}
	if !d.OpenTask("#16") {
		t.Fatal("打开 #16 失败")
	}
	if got := p11Task(d); got == nil || got.ID != "#16" {
		t.Fatalf("打开 #16 后应显示 #16，得到 %+v", got)
	}
	d.BackToBoard()
	if got := p11Task(d); got == nil || got.ID != "#12" {
		t.Fatalf("回到看板后应重新回落到 #12，得到 %+v", got)
	}

	if label, tone := p11StatusLabel(d.Task("#12")); label != "进行中" || tone != kitToneLive {
		t.Errorf("进行中任务状态 = %q %v", label, tone)
	}
	if label, tone := p11StatusLabel(d.Task("#14")); label != "待审查" || tone != kitToneWarn {
		t.Errorf("待审查任务状态 = %q %v", label, tone)
	}
	if label, tone := p11StatusLabel(d.Task("#11")); label != "已完成" || tone != kitToneOK {
		t.Errorf("已完成任务状态 = %q %v", label, tone)
	}

	t12 := d.Task("#12")
	if got := p11DoneCount(t12.Criteria); got != 3 {
		t.Errorf("#12 已完成验收标准 = %d，期望 3", got)
	}
	if label, tone := p11ChecksSummary(t12); label != "全部通过" || tone != kitToneOK {
		t.Errorf("#12 检查结论 = %q %v", label, tone)
	}
	if label, tone := p11ChecksSummary(d.Task("#16")); label != "暂无检查" || tone != kitToneNeutral {
		t.Errorf("无检查任务结论 = %q %v", label, tone)
	}

	wantPages := map[string]int{
		SessionMioMain: 1,
		SessionCoord:   2,
		SessionReview:  3,
		SessionDev:     10,
		"missing":      1,
	}
	for id, want := range wantPages {
		if got := p11SessionPage(d, id); got != want {
			t.Errorf("p11SessionPage(%q) = %d，期望 %d", id, got, want)
		}
	}

	// #12 的背景说明约两行（39.6 高，短于 72）：遮罩整段渐隐，无实心前缀；
	// 长于 84 的文本受 84 上限：顶部保留约 12/84 的实心段。
	if got := p11EstimatedLines(t12.Background, 720); got != 2 {
		t.Errorf("#12 背景说明在 720 宽估算行数 = %d，期望 2", got)
	}
	if got := p11EstimatedLines(t12.Background, 358); got != 4 {
		t.Errorf("#12 背景说明在 390 紧凑宽估算行数 = %d，期望 4", got)
	}
	short := p11FoldMask(t12.Background, 720)
	wantTop := float32(2*float32(kitSizeCaption)*1.65) / 72
	if len(short.Stops) != 2 || short.Stops[1].Color != s.Transparent || short.Stops[1].At != 1 {
		t.Errorf("短文本遮罩应整段渐隐：%+v", short.Stops)
	}
	wantA := uint8(math.Round(float64(wantTop) * 255))
	if d := int(short.Stops[0].Color.A) - int(wantA); d < -2 || d > 2 {
		t.Errorf("短文本遮罩顶部不透明度 = %d，期望约 %d", short.Stops[0].Color.A, wantA)
	}
	long := p11FoldMask(strings.Repeat("背景说明文字很长需要折叠。", 40), 720)
	if len(long.Stops) != 3 {
		t.Fatalf("长文本遮罩应有实心前缀：%+v", long.Stops)
	}
	wantSolid := float32(84-72) / 84
	if math.Abs(float64(long.Stops[1].At-wantSolid)) > 0.001 {
		t.Errorf("长文本实心段 = %g，期望 %g", long.Stops[1].At, wantSolid)
	}
}

// TestP11Defaults 核对定稿 11 页主区的文字、验收标准勾选态、默认只显示
// 3 条时间线与 720 居中的内容宽度。
func TestP11Defaults(t *testing.T) {
	a := p11NewTestApp(t)
	tt := ui.NewTester(p11TestView(a), 804, 832)
	defer tt.Close()

	d := a.Demo()
	t12 := d.Task("#12")
	for _, want := range []string{
		"看板", "#12 侧栏与看板去杂乱", "进行中 · 第 2 轮", "退回修改", "验收结案",
		"负责人", "RoamBlocks 工程 Bot", "关联会话", "统筹 / 开发 · 侧栏重构",
		"工作树", "wt/sidebar-cleanup", "独立审查", "独立审查 #14 已通过",
		"验收标准（3 / 4）", "展开完整说明", "多轮执行与补证", "再显示 4 条",
		"19:31", "19:18", "18:56",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	for _, cr := range t12.Criteria {
		if !tt.HasExactText(cr.Text) {
			t.Errorf("缺少验收标准 %q", cr.Text)
		}
	}
	if !tt.HasExactText(t12.Background) {
		t.Error("缺少背景说明全文")
	}
	for _, want := range []string{
		"完成第 2 轮补证：附 1440×900 实测截图，独立审查 #14 通过，等待站长验收。",
		"已核对 3 项自动检查并同步给独立审查线程，未触碰正式窗口。",
		"第 1 轮改动完成（+34 -18），沿用工作树 wt/sidebar-cleanup。",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少时间线条目 %q", want)
		}
	}
	// 默认只展示最新 3 条，其余 4 条折叠在「再显示 4 条」里。
	for _, hidden := range []string{"18:52", "18:48", "18:44", "18:40"} {
		if tt.HasExactText(hidden) {
			t.Errorf("默认不应显示折叠的时间线时间 %q", hidden)
		}
	}

	// 验收标准是带勾选状态的原生复选框，前三条完成、第四条未完成。
	for i, cr := range t12.Criteria {
		got := p11Access(t, tt, ui.RoleCheckBox, cr.Text)
		if got.Checked != cr.Done {
			t.Errorf("验收标准 %d 勾选态 = %v，期望 %v", i, got.Checked, cr.Done)
		}
	}
	if got := p11Access(t, tt, ui.RoleButton, "返回看板"); got.Bounds.H != 26 {
		t.Errorf("返回看板按钮高 = %g，期望 26", got.Bounds.H)
	}
	if got := p11Access(t, tt, ui.RoleButton, "退回修改"); got.Bounds.H != 28 {
		t.Errorf("退回修改按钮高 = %g，期望 28", got.Bounds.H)
	}
	if got := p11Access(t, tt, ui.RoleButton, "验收结案"); got.Bounds.H != 28 || got.Disabled {
		t.Errorf("验收结案按钮高 = %g 禁用 = %v，期望 28 / 可用", got.Bounds.H, got.Disabled)
	}

	// 内容区 720 居中：804 宽减两侧 28 内边距为 748，比 720 多 28，
	// 两侧各 14，所以内容左边界 28+14=42（.doc-wrap margin auto）。
	row := p11Access(t, tt, ui.RoleCheckBox, t12.Criteria[0].Text)
	p11Near(t, "验收标准行左边界", row.Bounds.X, 42)
	p11Near(t, "验收标准行宽", row.Bounds.W, 720)

	check := p11Access(t, tt, ui.RoleButton, "返回看板")
	p11Near(t, "返回看板左边界", check.Bounds.X, 28)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("绑定内写了信号 %v", w)
	}
}

// TestP11Panel 核对右栏「交付与检查」的标题、检查、改动文件与底部输入。
func TestP11Panel(t *testing.T) {
	a := p11NewTestApp(t)
	tt := ui.NewTester(p11PanelTestView(a), 328, 832)
	defer tt.Close()

	for _, want := range []string{
		"交付与检查", "全部通过", "自动检查",
		"typecheck", "通过 · 2.1s", "guard.mjs all", "0 告警", "tone audit", "MUST 0",
		"改动文件（3）", "ui/tone/sidebar.css", "+18", "-9",
		"ui/tone/pager.tsx", "+12", "-4", "plugins/bridge/client.ts", "+4", "-5",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("右栏缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}

	field := p11Access(t, tt, ui.RoleTextField, "添加验收意见或退回原因")
	if field.Placeholder != "添加验收意见或退回原因…" {
		t.Errorf("输入框占位 = %q", field.Placeholder)
	}
	if field.Bounds.Y < 700 {
		t.Errorf("输入框应在底部，实际 y=%g", field.Bounds.Y)
	}
	if field.Bounds.X < 14 || field.Bounds.X+field.Bounds.W > 328-14+0.6 {
		t.Errorf("输入框越出左右 14 内边距：x=%g w=%g", field.Bounds.X, field.Bounds.W)
	}

	title, ok := tt.Find("交付与检查")
	if !ok {
		t.Fatal("找不到右栏标题")
	}
	if title.Y < 0 || title.Y+title.H > 52 {
		t.Errorf("标题应在高 52 的标题行内，实际 y=%g h=%g", title.Y, title.H)
	}

	// 右栏第一个分组标题位于 52 标题行 + 14 顶部内边距之下。
	sec, ok := tt.Find("自动检查")
	if !ok {
		t.Fatal("找不到自动检查分组标题")
	}
	p11Near(t, "自动检查标题上边界", sec.Y, 52+14)
	p11Near(t, "自动检查标题左边界", sec.X, 16)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP11Interactions 核对勾选、展开说明与历史、填写意见、退回、结案和
// 返回看板：所有写操作都落在 Demo 上并同步到其他页面读取的数据。
func TestP11Interactions(t *testing.T) {
	a := p11NewTestApp(t)
	tt := ui.NewTester(p11FullTestView(a), 1440, 900)
	defer tt.Close()
	d := a.Demo()
	st := p11StateOf(a)

	// 勾选第四条验收标准：Demo 更新、计数刷新、辅助状态同步。
	fourth := d.Task("#12").Criteria[3]
	if err := tt.Click(fourth.Text); err != nil {
		t.Fatalf("点击验收标准：%v", err)
	}
	if !d.Task("#12").Criteria[3].Done {
		t.Fatal("点击第四条的验收标准没有写入 Demo")
	}
	if !tt.HasExactText("验收标准（4 / 4）") {
		t.Errorf("勾选后计数未刷新，当前 %q", tt.Texts())
	}
	if got := p11Access(t, tt, ui.RoleCheckBox, fourth.Text); !got.Checked {
		t.Error("勾选后第四条应为已选状态")
	}
	// 再点一次取消，计数回到 3 / 4。
	if err := tt.Click(fourth.Text); err != nil {
		t.Fatalf("再次点击验收标准：%v", err)
	}
	if d.Task("#12").Criteria[3].Done {
		t.Fatal("再次点击应取消勾选")
	}
	if !tt.HasExactText("验收标准（3 / 4）") {
		t.Errorf("取消勾选后计数未刷新，当前 %q", tt.Texts())
	}

	// 展开完整说明与收起。
	if err := tt.Click("展开完整说明"); err != nil {
		t.Fatalf("展开说明：%v", err)
	}
	if !st.descOpen.Get() || !tt.HasExactText("收起说明") {
		t.Errorf("展开后状态 = %v，收起按钮缺失", st.descOpen.Get())
	}
	if err := tt.Click("收起说明"); err != nil {
		t.Fatalf("收起说明：%v", err)
	}
	if st.descOpen.Get() || !tt.HasExactText("展开完整说明") {
		t.Error("收起后应回到折叠态")
	}

	// 再显示 4 条：其余 4 条时间线出现，按钮消失。
	if err := tt.Click("再显示 4 条"); err != nil {
		t.Fatalf("展开历史：%v", err)
	}
	if !st.eventsAll.Get() {
		t.Error("展开后事件应全部显示")
	}
	for _, want := range []string{"18:52", "18:48", "18:44", "18:40", "创建独立工作树 wt/sidebar-cleanup", "创建任务并同步给工程 Bot"} {
		if !tt.HasExactText(want) {
			t.Errorf("展开后缺少 %q", want)
		}
	}
	if tt.HasExactText("再显示 4 条") {
		t.Error("全部显示后不应再有「再显示 4 条」")
	}

	// 填写意见并提交：新增站长备注，输入清空，时间线出现新条目。
	if err := tt.Focus("添加验收意见或退回原因"); err != nil {
		t.Fatalf("聚焦意见输入：%v", err)
	}
	tt.Type("截图已复核")
	if got := st.note.Get(); got != "截图已复核" {
		t.Fatalf("输入意见后草稿 = %q", got)
	}
	if err := tt.Click("添加验收意见"); err != nil {
		t.Fatalf("提交意见：%v", err)
	}
	if got := st.note.Get(); got != "" {
		t.Errorf("提交后输入应清空，得到 %q", got)
	}
	timeline := d.Task("#12").Timeline
	last := timeline[len(timeline)-1]
	if last.Author != "站长" || last.Text != "截图已复核" || last.AuthorID != "owner" {
		t.Errorf("新增备注事件 = %+v", last)
	}
	if !tt.HasExactText("截图已复核") || !tt.HasExactText("站长") {
		t.Errorf("时间线未显示新备注，当前 %q", tt.Texts())
	}

	// 退回修改：先验证取消不改状态，再确认退回并带原因。
	if err := tt.Focus("添加验收意见或退回原因"); err != nil {
		t.Fatalf("聚焦意见输入：%v", err)
	}
	tt.Type("补截图")
	if err := tt.Click("退回修改"); err != nil {
		t.Fatalf("打开退回弹层：%v", err)
	}
	if !tt.HasExactText("退回修改？") {
		t.Errorf("退回弹层标题缺失，当前 %q", tt.Texts())
	}
	if got := p11Access(t, tt, ui.RoleTextField, "退回原因"); got.Value != "补截图" {
		t.Errorf("退回弹层输入应带当前意见，得到 %q", got.Value)
	}
	if !tt.Focused("取消") {
		t.Error("退回弹层打开后焦点应落在取消")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("取消退回：%v", err)
	}
	if tt.HasExactText("退回修改？") {
		t.Error("取消后弹层应关闭")
	}
	if d.Task("#12").Round != 2 || d.Task("#12").Status != TaskDoing {
		t.Errorf("取消不该改任务：轮次 %d 状态 %q", d.Task("#12").Round, d.Task("#12").Status)
	}
	if got := st.note.Get(); got != "补截图" {
		t.Errorf("取消不应清空意见，得到 %q", got)
	}

	if err := tt.Click("退回修改"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认退回"); err != nil {
		t.Fatalf("确认退回：%v", err)
	}
	if tt.HasExactText("退回修改？") {
		t.Error("确认后弹层应关闭")
	}
	if got := d.Task("#12"); got.Status != TaskDoing || got.Round != 3 {
		t.Errorf("退回后状态 = %q 轮次 = %d，期望进行中 / 第 3 轮", got.Status, got.Round)
	}
	timeline = d.Task("#12").Timeline
	last = timeline[len(timeline)-1]
	if last.Text != "退回修改：补截图" {
		t.Errorf("退回事件 = %+v", last)
	}
	if !tt.HasExactText("进行中 · 第 3 轮") {
		t.Errorf("页头状态未刷新，当前 %q", tt.Texts())
	}
	if got := st.note.Get(); got != "" {
		t.Errorf("退回后意见应清空，得到 %q", got)
	}

	// 验收结案：填写意见后确认，状态改为已完成并同步看板数据。
	if err := tt.Focus("添加验收意见或退回原因"); err != nil {
		t.Fatalf("聚焦意见输入：%v", err)
	}
	tt.Type("验收通过，归档")
	if err := tt.Click("验收结案"); err != nil {
		t.Fatalf("打开结案弹层：%v", err)
	}
	if !tt.HasExactText("验收结案？") {
		t.Errorf("结案弹层标题缺失，当前 %q", tt.Texts())
	}
	if got := p11Access(t, tt, ui.RoleTextField, "验收意见"); got.Value != "验收通过，归档" {
		t.Errorf("结案弹层输入应带当前意见，得到 %q", got.Value)
	}
	if err := tt.Click("确认结案"); err != nil {
		t.Fatalf("确认结案：%v", err)
	}
	if tt.HasExactText("验收结案？") {
		t.Error("确认后弹层应关闭")
	}
	done := d.Task("#12")
	if done.Status != TaskDone {
		t.Errorf("结案后状态 = %q，期望已完成", done.Status)
	}
	for i, cr := range done.Criteria {
		if !cr.Done {
			t.Errorf("结案后第 %d 条验收标准未勾选", i)
		}
	}
	timeline = done.Timeline
	last = timeline[len(timeline)-1]
	if last.Text != "验收结案：验收通过，归档" || last.Author != "站长" {
		t.Errorf("结案事件 = %+v", last)
	}
	if !tt.HasExactText("已完成 · 第 3 轮") || !tt.HasExactText("验收标准（4 / 4）") {
		t.Errorf("结案后页面未刷新，当前 %q", tt.Texts())
	}
	if got := st.note.Get(); got != "" {
		t.Errorf("结案后意见应清空，得到 %q", got)
	}
	// 结案同步回看板读取的同一份数据：进行中计数减一，任务状态已完成。
	if got := d.RunningCount(ContactBotID); got != 1 {
		t.Errorf("工程 Bot 进行中任务数 = %d，期望 1", got)
	}
	board := d.BoardView()
	found := false
	for _, group := range board.Groups {
		for _, task := range group.Tasks {
			if task.ID == "#12" {
				found = true
				if group.Status != TaskDone || task.Status != TaskDone {
					t.Errorf("看板 #12 分组 = %q 状态 = %q，期望已完成", group.Status, task.Status)
				}
			}
		}
	}
	if !found {
		t.Error("看板分组中找不到 #12")
	}
	if accept := p11Access(t, tt, ui.RoleButton, "验收结案"); !accept.Disabled {
		t.Error("已完成任务的验收结案按钮应禁用")
	}
	if err := tt.Click("验收结案"); err == nil && tt.HasExactText("验收结案？") {
		t.Error("已完成后不应再打开结案弹层")
	}

	// 返回看板：清空当前任务并切到第 4 页。
	if err := tt.Click("返回看板"); err != nil {
		t.Fatalf("返回看板：%v", err)
	}
	if a.Page() != 4 {
		t.Errorf("返回后页面 = %d，期望 4", a.Page())
	}
	if d.ActiveTask() != nil || d.Nav != NavBoard {
		t.Errorf("返回后应回到看板：task=%v nav=%q", d.ActiveTask(), d.Nav)
	}
}

// TestP11RelatedSession 核对关联会话入口打开对应会话并切页。
func TestP11RelatedSession(t *testing.T) {
	a := p11NewTestApp(t)
	tt := ui.NewTester(p11TestView(a), 804, 832)
	defer tt.Close()

	if err := tt.Click("打开关联会话 统筹 / 开发 · 侧栏重构"); err != nil {
		t.Fatalf("点击关联会话：%v", err)
	}
	d := a.Demo()
	if d.SessionID != SessionCoord {
		t.Errorf("会话 = %q，期望 %q", d.SessionID, SessionCoord)
	}
	if a.Page() != 2 {
		t.Errorf("页面 = %d，期望 2", a.Page())
	}
	if d.ActiveTask() != nil {
		t.Error("打开会话后应离开任务详情")
	}
}

// TestP11OtherTasks 核对无检查/无改动/无时间线的待审查任务与已完成的
// Mio 任务：空态明确、按钮按状态禁用、头像与标题随任务切换。
func TestP11OtherTasks(t *testing.T) {
	a := p11NewTestApp(t)
	d := a.Demo()
	if !d.OpenTask("#14") {
		t.Fatal("打开 #14 失败")
	}
	tt := ui.NewTester(p11TestView(a), 804, 832)
	for _, want := range []string{"#14 导航焦点与热更新", "待审查 · 第 1 轮", "验收标准（0 / 0）", "暂无验收标准。", "还没有执行记录。"} {
		if !tt.HasExactText(want) {
			t.Errorf("待审查任务缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	if tt.HasExactText("展开完整说明") || tt.HasExactText("再显示 4 条") {
		t.Error("无说明与时间线的任务不应显示展开按钮")
	}
	tt.Close()

	pt := ui.NewTester(p11PanelTestView(a), 328, 832)
	for _, want := range []string{"暂无检查", "暂无检查记录", "改动文件（0）", "暂无改动文件"} {
		if !pt.HasExactText(want) {
			t.Errorf("右栏空态缺少文字 %q，当前 %q", want, pt.Texts())
		}
	}
	pt.Close()

	if !d.OpenTask("#11") {
		t.Fatal("打开 #11 失败")
	}
	tt2 := ui.NewTester(p11TestView(a), 804, 832)
	defer tt2.Close()
	for _, want := range []string{"#11 物理隔离 Mio 与工作会话", "已完成 · 第 1 轮", "Mio"} {
		if !tt2.HasExactText(want) {
			t.Errorf("Mio 任务缺少文字 %q，当前 %q", want, tt2.Texts())
		}
	}
	accept := p11Access(t, tt2, ui.RoleButton, "验收结案")
	if !accept.Disabled {
		t.Error("已完成任务的验收结案按钮应禁用")
	}
	if err := tt2.Click("验收结案"); err == nil && tt2.HasExactText("验收结案？") {
		t.Error("已完成任务不应打开结案弹层")
	}
}

// TestP11Compact 核对 <= 768 紧凑外壳宽度（右栏隐藏）下：页头折成两行、
// 操作按钮在窗内、主区仍能填写意见并退回或结案，弹层输入同样可用。
func TestP11Compact(t *testing.T) {
	a := p11NewTestApp(t)
	tt := ui.NewTester(p11TestView(a), 390, 800)
	defer tt.Close()
	d := a.Demo()
	st := p11StateOf(a)

	for _, want := range []string{
		"看板", "#12 侧栏与看板去杂乱", "进行中 · 第 2 轮", "退回修改", "验收结案",
		"验收意见", "多轮执行与补证",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("紧凑布局缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	back := p11Access(t, tt, ui.RoleButton, "返回看板")
	returnBtn := p11Access(t, tt, ui.RoleButton, "退回修改")
	acceptBtn := p11Access(t, tt, ui.RoleButton, "验收结案")
	for name, info := range map[string]ui.AccessInfo{"返回看板": back, "退回修改": returnBtn, "验收结案": acceptBtn} {
		if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 390.6 {
			t.Errorf("紧凑宽度下 %s 超出窗口：x=%g w=%g", name, info.Bounds.X, info.Bounds.W)
		}
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			t.Errorf("紧凑宽度下 %s 不可见：%+v", name, info.Bounds)
		}
	}
	if returnBtn.Bounds.Y <= back.Bounds.Y {
		t.Errorf("紧凑页头应折成两行：返回看板 y=%g，退回修改 y=%g", back.Bounds.Y, returnBtn.Bounds.Y)
	}

	// 主区意见输入：输入、提交、时间线即时出现。
	if err := tt.Focus("添加验收意见或退回原因"); err != nil {
		t.Fatalf("聚焦紧凑意见输入：%v", err)
	}
	tt.Type("紧凑意见已记录")
	if err := tt.Click("添加验收意见"); err != nil {
		t.Fatalf("提交紧凑意见：%v", err)
	}
	if got := st.note.Get(); got != "" {
		t.Errorf("提交后草稿应清空，得到 %q", got)
	}
	timeline := d.Task("#12").Timeline
	if last := timeline[len(timeline)-1]; last.Text != "紧凑意见已记录" {
		t.Errorf("紧凑备注事件 = %+v", last)
	}

	// 退回弹层：在弹层内输入原因也能退回，且弹层不超出窗口。
	if err := tt.Click("退回修改"); err != nil {
		t.Fatalf("打开退回弹层：%v", err)
	}
	if err := tt.Focus("退回原因"); err != nil {
		t.Fatalf("聚焦退回原因：%v", err)
	}
	tt.Type("紧凑宽度退回")
	if err := tt.Click("确认退回"); err != nil {
		t.Fatalf("紧凑确认退回：%v", err)
	}
	got := d.Task("#12")
	if got.Status != TaskDoing || got.Round != 3 {
		t.Errorf("退回后状态 = %q 轮次 = %d", got.Status, got.Round)
	}
	timeline = got.Timeline
	if last := timeline[len(timeline)-1]; last.Text != "退回修改：紧凑宽度退回" {
		t.Errorf("紧凑退回事件 = %+v", last)
	}

	// 结案弹层：在弹层内填写验收意见后结案，按钮随之禁用。
	if err := tt.Click("验收结案"); err != nil {
		t.Fatalf("打开结案弹层：%v", err)
	}
	if err := tt.Focus("验收意见"); err != nil {
		t.Fatalf("聚焦验收意见：%v", err)
	}
	tt.Type("紧凑宽度结案")
	acceptPop := p11Access(t, tt, ui.RoleButton, "确认结案")
	if acceptPop.Bounds.X < 0 || acceptPop.Bounds.X+acceptPop.Bounds.W > 390.6 {
		t.Errorf("紧凑结案弹层按钮超出窗口：x=%g w=%g", acceptPop.Bounds.X, acceptPop.Bounds.W)
	}
	if err := tt.Click("确认结案"); err != nil {
		t.Fatalf("紧凑确认结案：%v", err)
	}
	got = d.Task("#12")
	if got.Status != TaskDone {
		t.Errorf("结案后状态 = %q，期望已完成", got.Status)
	}
	timeline = got.Timeline
	if last := timeline[len(timeline)-1]; last.Text != "验收结案：紧凑宽度结案" {
		t.Errorf("紧凑结案事件 = %+v", last)
	}
	if !tt.HasExactText("已完成 · 第 3 轮") {
		t.Errorf("紧凑页头未刷新，当前 %q", tt.Texts())
	}
	if !p11Access(t, tt, ui.RoleButton, "验收结案").Disabled {
		t.Error("紧凑宽度下已完成任务的验收结案按钮应禁用")
	}
}
