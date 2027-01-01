package main

// 第 1 页（#71）的单元与界面自测。
//
// p01PageView 只画第 1 页主区（804×832，对应 1440×900 窗口里主卡片高 52 顶栏
// 以下的主体），p01PanelView 只画右栏（328×832），p01DarkView 模拟第 08 页
// 用 DrawPage(1) 把本页作为暗色背景绘制。完整 App.View 另外核对与外壳、输入器
// 的集成几何。

import (
	"image/color"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func p01PageView(a *App) func() {
	return func() {
		p := palette(true)
		ui.Themed(kitTheme(true)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card),
		).Children(func() {
			a.DrawPage(1)
		})
	}
}

func p01PanelView(a *App) func() {
	return func() {
		p := palette(true)
		ui.Themed(kitTheme(true)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card),
		).Children(func() {
			a.DrawPanel()
		})
	}
}

func p01DarkView(a *App) func() {
	return func() {
		p := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card),
		).Children(func() {
			a.DrawPage(1)
		})
	}
}

func p01NewPageTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(p01PageView(a), width, height)
	t.Cleanup(tt.Close)
	return a, a.Demo(), tt
}

func p01NewPanelTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(p01PanelView(a), width, height)
	t.Cleanup(tt.Close)
	return a, a.Demo(), tt
}

func p01Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q：%v；当前文字 %q", label, err, tt.Texts())
	}
}

func p01Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树找不到角色 %v 名称 %q；当前文字 %q", role, name, tt.Texts())
	}
	return info
}

func p01Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if got < want-0.75 || got > want+0.75 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p01Box(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q；当前文字 %q", label, tt.Texts())
	}
	return r
}

func p01CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("绑定之外读取了信号：%v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("有不读取信号的静态效果：%v", se)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("在绑定里写了信号：%v", w)
	}
}

func TestP01Helpers(t *testing.T) {
	d := newDemo()
	for id, want := range map[string]int{
		SessionMioMain: 1, SessionCoord: 2, SessionReview: 3, SessionDev: 10, SessionBotMain: 5,
	} {
		got, ok := p01SessionPage(d, id)
		if !ok || got != want {
			t.Errorf("p01SessionPage(%q) = %d,%v，期望 %d", id, got, ok, want)
		}
	}
	if _, ok := p01SessionPage(d, "missing"); ok {
		t.Error("未知会话不应有页面映射")
	}

	spans := p01ProseSpans("改用 `1px` 细线")
	if len(spans) != 3 || spans[0].code || spans[0].text != "改用 " ||
		!spans[1].code || spans[1].text != "1px" || spans[2].code || spans[2].text != " 细线" {
		t.Errorf("p01ProseSpans = %+v", spans)
	}
	if got := p01ProseSpans("没有代码"); len(got) != 1 || got[0].code || got[0].text != "没有代码" {
		t.Errorf("无代码正文 = %+v", got)
	}
	if got := p01ProseSpans("未闭合 `code"); len(got) != 2 || got[0].text != "未闭合 " || got[1].code || got[1].text != "`code" {
		t.Errorf("未闭合反引号 = %+v", got)
	}

	if label, tone := p01TaskStatus(d.Task("#12")); label != "进行中" || tone != kitToneLive {
		t.Errorf("#12 状态 = %q %v", label, tone)
	}
	if label, tone := p01TaskStatus(d.Task("#14")); label != "待审查" || tone != kitToneWarn {
		t.Errorf("#14 状态 = %q %v", label, tone)
	}
	if label, tone := p01TaskStatus(d.Task("#11")); label != "已完成" || tone != kitToneOK {
		t.Errorf("#11 状态 = %q %v", label, tone)
	}
	if got := p01Or(" ", "—"); got != "—" {
		t.Errorf("p01Or 空串 = %q", got)
	}
	if got := p01Or("Mio", "—"); got != "Mio" {
		t.Errorf("p01Or 非空 = %q", got)
	}
}

func TestP01LightPage(t *testing.T) {
	a, d, tt := p01NewPageTester(t, 804, 832)

	for _, want := range []string{
		"把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。",
		"Mio", "19:04", "工作了 1 分 42 秒",
		"read_file · ui/tone/sidebar.css", "42 行",
		"node scripts/check-tone-ui.mjs --only sidebar,panels", "1.8s",
		"展开全部输出（剩余 24 行）",
		"上下文已压缩 · 184k → 48k",
		"统筹 · RoamBlocks 工程 Bot · 3 条更新",
		"2 个运行中", "Claude Sonnet 4", "高", "28%", "发送",
	} {
		if !tt.HasText(want) {
			t.Errorf("主区缺少文字 %q", want)
		}
	}
	for _, want := range []string{
		"PASS  sidebar  (6 assertions, 412ms)",
		"PASS  panels   (9 assertions, 688ms)",
		"PASS  overflow (1440×900 & 390×844)",
		"INFO  removed nested border wrappers: 11 → 0",
		"INFO  tone audit MUST issues: 0",
		"INFO  layout shift check: 0.00 CLS",
	} {
		if !tt.HasText(want) {
			t.Errorf("工具输出缺少行 %q", want)
		}
	}
	if !tt.HasText("已让工程 Bot 去掉嵌套边框并改用底色差与") || !tt.HasText("1px") || !tt.HasText("细线") {
		t.Errorf("正文或行内代码缺失：%q", tt.Texts())
	}
	if tt.HasExactText("收起输出") {
		t.Error("默认不应显示收起输出")
	}
	outInfo, ok := tt.AccessNamed("工具输出")
	if !ok {
		t.Fatal("找不到工具输出滚动区")
	}
	p01Near(t, "折叠工具输出可见高度", outInfo.Bounds.H, p01ToolFoldHeight)

	// 版面：680 聊天列居中；输入器 680×94，底边距 16，输入框 654×24。
	field := p01Access(t, tt, ui.RoleTextField, "消息")
	p01Near(t, "消息输入框 x", field.Bounds.X, 75)
	p01Near(t, "消息输入框 y", field.Bounds.Y, 735)
	p01Near(t, "消息输入框宽", field.Bounds.W, 654)
	p01Near(t, "消息输入框高", field.Bounds.H, 24)
	send := p01Box(t, tt, "发送")
	p01Near(t, "发送按钮 x", send.X, 701)
	p01Near(t, "发送按钮 y", send.Y, 775)
	p01Near(t, "发送按钮宽", send.W, 28)
	p01Near(t, "发送按钮高", send.H, 28)
	pill := p01Box(t, tt, "2 个运行中")
	p01Near(t, "运行中浮条高", pill.H, 28)
	p01Near(t, "运行中浮条 y", pill.Y, 686)

	// 站长气泡靠聊天列右缘（列 62..742）。
	if r, ok := tt.Find("把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。"); !ok {
		t.Error("找不到站长消息气泡")
	} else if r.X+r.W < 741 || r.X+r.W > 743 {
		t.Errorf("站长气泡右缘 = %g，期望聊天列右缘 742", r.X+r.W)
	}

	// 展开全部输出（剩余 24 行）→ 显示 6 + 24 行本地合成检查明细、可横向滚动，
	// 按钮换成收起输出；滚动到底部后能收起回 126 高的折叠态。
	p01Click(t, tt, "展开全部输出（剩余 24 行）")
	if !tt.HasExactText("收起输出") {
		t.Errorf("展开后缺少收起输出：%q", tt.Texts())
	}
	if tt.HasExactText("展开全部输出（剩余 24 行）") {
		t.Error("展开后仍显示展开按钮")
	}
	for _, want := range []string{
		"PASS  sidebar  row height 36px, touch row 44px",
		"PASS  panels   tab height 30px, radius 9px",
		"PASS  overflow 1024×768 / 1280×720 / 1366×768 / 1920×1080 / 2560×1440  no page scroll, 0 clipped controls",
		"PASS  contrast body ink #F4F4F5 on #141416 passes AA",
		"PASS  icons    42 symbols resolved, 0 missing glyphs",
		"PASS  history  pager 42px fixed, 25 rows per page",
	} {
		if !tt.HasText(want) {
			t.Errorf("展开后缺少检查明细 %q", want)
		}
	}
	expandedInfo, ok := tt.AccessNamed("工具输出")
	if !ok {
		t.Fatal("展开后找不到工具输出滚动区")
	}
	if expandedInfo.UnclippedBounds.H < 500 {
		t.Errorf("展开后工具输出高度 = %g，期望显示完整 30 行", expandedInfo.UnclippedBounds.H)
	}
	if got := len(p01ToolLines(d.Session(SessionMioMain).Messages[1].Blocks[2])); got != 30 {
		t.Errorf("工具输出行数 = %d，期望 6 + 24", got)
	}

	// 横向滚动：长行不折行，向右滚动后内容起点左移。
	beforeScroll, ok := tt.AccessNamed("工具输出文本")
	if !ok {
		t.Fatal("找不到工具输出文本访问节点")
	}
	pt := ui.Point{X: expandedInfo.Bounds.X + 120, Y: expandedInfo.Bounds.Y + 20}
	tt.Scroll(pt, 240, 0)
	afterScroll, ok := tt.AccessNamed("工具输出文本")
	if !ok {
		t.Fatal("横向滚动后找不到工具输出文本访问节点")
	}
	if !(afterScroll.UnclippedBounds.X < beforeScroll.UnclippedBounds.X-10) {
		t.Errorf("横向滚动未移动输出：before=%+v after=%+v", beforeScroll.UnclippedBounds, afterScroll.UnclippedBounds)
	}

	// 纵向滚动到展开块底部，点收起输出回到 126 高折叠态。
	tt.Scroll(ui.Point{X: 400, Y: 360}, 0, 900)
	p01Click(t, tt, "收起输出")
	if !tt.HasExactText("展开全部输出（剩余 24 行）") || tt.HasExactText("收起输出") {
		t.Errorf("收起后按钮未恢复：%q", tt.Texts())
	}
	collapsedInfo, ok := tt.AccessNamed("工具输出")
	if !ok {
		t.Fatal("收起后找不到工具输出滚动区")
	}
	p01Near(t, "收起后工具输出可见高度", collapsedInfo.Bounds.H, p01ToolFoldHeight)

	// 复制把正文写入剪贴板。
	p01Click(t, tt, "复制")
	wantCopy := "已让工程 Bot 去掉嵌套边框并改用底色差与 1px 细线，检查全部通过。右侧可看 #12 看板，点顶栏工作标签可切进去细看。"
	if got := tt.Clipboard(); got != wantCopy {
		t.Errorf("剪贴板 = %q，期望 %q", got, wantCopy)
	}

	// 重试追加一条本地模拟回复，不连接模型。
	before := len(d.Session(SessionMioMain).Messages)
	p01Click(t, tt, "重试")
	msgs := d.Session(SessionMioMain).Messages
	if len(msgs) != before+1 {
		t.Fatalf("重试后消息数 = %d，期望 %d", len(msgs), before+1)
	}
	last := msgs[len(msgs)-1]
	if last.Origin != OriginMock || last.Author != "Mio" || last.FromUser ||
		len(last.Blocks) != 1 || !strings.Contains(last.Blocks[0].Text, "本地模拟重试") {
		t.Errorf("重试追加的消息 = %+v", last)
	}

	// 统筹入口打开会话并切到第 2 页。
	p01Click(t, tt, "统筹 · RoamBlocks 工程 Bot · 3 条更新")
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Errorf("统筹入口后 page=%d session=%q，期望 2 / coord", a.Page(), d.SessionID)
	}

	p01CheckClean(t, tt)
}

func TestP01Panel(t *testing.T) {
	a, d, tt := p01NewPanelTester(t, 328, 832)

	for _, want := range []string{
		"看板", "#12", "侧栏与看板去杂乱", "进行中", "18:40",
		"统筹 · 侧栏重构", "负责人", "RoamBlocks 工程 Bot", "关联", "Mio",
		"完成标准", "展开全部说明", "活动",
		"创建任务并同步给工程 Bot", "移除 11 处嵌套边框，UI 检查通过", "再显示 6 条",
	} {
		if !tt.HasText(want) {
			t.Errorf("右栏缺少文字 %q", want)
		}
	}
	if !tt.HasText("左侧与右侧统一为无框文档流") {
		t.Errorf("完成标准内容缺失：%q", tt.Texts())
	}
	if tt.HasText("独立审查 #14 开始复核本轮改动") {
		t.Error("默认只应显示前 2 条活动")
	}

	// 几何：rp-body 左右 16 / 上下 14；标题块在返回看板下方 14。
	back := p01Box(t, tt, "返回看板")
	p01Near(t, "返回看板 x", back.X, 16)
	p01Near(t, "返回看板 y", back.Y, 14)
	title := p01Box(t, tt, "打开任务 #12")
	p01Near(t, "任务标题 x", title.X, 16)
	if title.Y < 44 || title.Y > 48 {
		t.Errorf("任务标题 y = %g，期望约 46", title.Y)
	}

	field := p01Access(t, tt, ui.RoleTextField, "添加备注")
	if field.Placeholder != "添加备注…" {
		t.Errorf("备注占位 = %q", field.Placeholder)
	}
	if field.Bounds.Y < 780 || field.Bounds.Y+field.Bounds.H > 822 {
		t.Errorf("备注输入框应在底部 36px 输入行内，实际 %+v", field.Bounds)
	}
	p01Near(t, "备注输入 x", field.Bounds.X, 55)
	p01Near(t, "备注输入宽", field.Bounds.W, 248)

	// 展开 / 收起完成标准。
	p01Click(t, tt, "展开全部说明")
	if !p01StateOf(a).descOpen.Get() || !tt.HasExactText("收起说明") {
		t.Errorf("展开完成标准后状态或按钮错误：%q", tt.Texts())
	}
	p01Click(t, tt, "收起说明")
	if p01StateOf(a).descOpen.Get() || !tt.HasExactText("展开全部说明") {
		t.Errorf("收起完成标准后状态或按钮错误：%q", tt.Texts())
	}

	// 再显示 6 条：其余 6 条活动出现，按钮消失。
	p01Click(t, tt, "再显示 6 条")
	for _, want := range []string{
		"独立审查 #14 开始复核本轮改动",
		"登记 3 项自动检查结果到任务记录",
		"更新工作树改动文件清单（3 个文件）",
		"键盘焦点复核通过",
		"390×844 窄屏折叠复核通过",
		"复核意见同步给统筹与开发",
	} {
		if !tt.HasText(want) {
			t.Errorf("展开活动后缺少 %q", want)
		}
	}
	if tt.HasExactText("再显示 6 条") {
		t.Error("全部活动显示后不应再有再显示按钮")
	}
	if got := len(d.TaskEvents("#12", EventViewActivity)); got != 8 {
		t.Errorf("Demo #12 活动条数 = %d，期望 8", got)
	}

	p01CheckClean(t, tt)
}

func TestP01PanelNavigation(t *testing.T) {
	t.Run("任务标题打开详情 11", func(t *testing.T) {
		a, d, tt := p01NewPanelTester(t, 328, 832)
		p01Click(t, tt, "打开任务 #12")
		if a.Page() != 11 {
			t.Errorf("打开任务后 page = %d，期望 11", a.Page())
		}
		if got := d.ActiveTask(); got == nil || got.ID != "#12" {
			t.Errorf("ActiveTask = %+v，期望 #12", got)
		}
	})
	t.Run("返回看板", func(t *testing.T) {
		a, d, tt := p01NewPanelTester(t, 328, 832)
		p01Click(t, tt, "返回看板")
		if a.Page() != 4 {
			t.Errorf("返回看板后 page = %d，期望 4", a.Page())
		}
		if d.TaskID != "" || d.Nav != NavBoard {
			t.Errorf("返回看板后 TaskID=%q Nav=%q", d.TaskID, d.Nav)
		}
	})
	t.Run("关联会话跳转", func(t *testing.T) {
		a, d, tt := p01NewPanelTester(t, 328, 832)
		p01Click(t, tt, "打开会话 统筹 · 侧栏重构")
		if a.Page() != 2 || d.SessionID != SessionCoord {
			t.Errorf("打开关联会话后 page=%d session=%q", a.Page(), d.SessionID)
		}
	})
}

func TestP01PanelNote(t *testing.T) {
	a, d, tt := p01NewPanelTester(t, 328, 832)
	st := p01StateOf(a)

	if err := tt.Focus("添加备注"); err != nil {
		t.Fatalf("聚焦备注输入：%v", err)
	}
	tt.Type("已核对桌面截图")
	if got := st.note.Get(); got != "已核对桌面截图" {
		t.Fatalf("备注草稿 = %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if got := st.note.Get(); got != "" {
		t.Errorf("提交后备注草稿应清空，得到 %q", got)
	}
	timeline := d.Task("#12").Timeline
	last := timeline[len(timeline)-1]
	if last.Author != "站长" || last.AuthorID != "owner" || last.View != EventViewBoth || last.Text != "已核对桌面截图" {
		t.Errorf("新增备注事件 = %+v", last)
	}
	events := d.TaskEvents("#12", EventViewActivity)
	if got := events[len(events)-1]; got.Text != "已核对桌面截图" {
		t.Errorf("TaskEvents activity 最后一条 = %+v", got)
	}
	if !st.eventsAll.Get() {
		t.Error("补充备注后应展开活动时间线")
	}
	if !tt.HasText("已核对桌面截图") || !tt.HasExactText("站长") {
		t.Errorf("时间线未显示新备注：%q", tt.Texts())
	}
	if tt.HasText("再显示") {
		t.Errorf("自动展开后不应还有再显示按钮：%q", tt.Texts())
	}
	if got := p01Access(t, tt, ui.RoleTextField, "添加备注").Value; got != "" {
		t.Errorf("输入框提交后应清空，得到 %q", got)
	}

	// 加号按钮提交：先取消展开状态，确认按钮也能写入并清空。
	st.eventsAll.Set(false)
	tt.Frame()
	if err := tt.Focus("添加备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二条备注")
	p01Click(t, tt, "提交备注")
	if got := st.note.Get(); got != "" {
		t.Errorf("点加号后草稿应清空，得到 %q", got)
	}
	timeline = d.Task("#12").Timeline
	last = timeline[len(timeline)-1]
	if last.Text != "第二条备注" {
		t.Errorf("加号提交的备注事件 = %+v", last)
	}
	if !tt.HasText("第二条备注") {
		t.Errorf("时间线未显示第二条备注：%q", tt.Texts())
	}
}

func TestP01RunningPill(t *testing.T) {
	a, d, tt := p01NewPageTester(t, 804, 832)

	if !tt.HasExactText("2 个运行中") {
		t.Fatalf("默认应显示 2 个运行中：%q", tt.Texts())
	}
	p01Click(t, tt, "2 个运行中")
	for _, want := range []string{"运行中的任务", "#12 侧栏与看板去杂乱", "#16 独立安全终端 PTY 接入方案"} {
		if !tt.HasText(want) {
			t.Errorf("运行中弹层缺少 %q", want)
		}
	}
	p01Click(t, tt, "打开运行中任务 #16")
	if a.Page() != 11 {
		t.Errorf("打开运行中任务后 page = %d，期望 11", a.Page())
	}
	if got := d.ActiveTask(); got == nil || got.ID != "#16" {
		t.Errorf("ActiveTask = %+v，期望 #16", got)
	}
}

func TestP01RunningCountFollowsDemo(t *testing.T) {
	_, d, tt := p01NewPageTester(t, 804, 832)
	if !d.AcceptTask("#12", "") {
		t.Fatal("验收 #12 失败")
	}
	tt.Frame()
	if !tt.HasExactText("1 个运行中") || tt.HasExactText("2 个运行中") {
		t.Errorf("完成一个任务后运行计数未更新：%q", tt.Texts())
	}
}

func TestP01SendMessage(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	tt := ui.NewTesterWith(p01PageView(a), 804, 832,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	defer tt.Close()

	if !tt.Focused("消息") {
		t.Fatalf("输入框未默认聚焦：%q", tt.Texts())
	}
	tt.Type("请继续检查溢出")
	if got := d.Draft(SessionMioMain); got != "请继续检查溢出" {
		t.Fatalf("输入后草稿 = %q", got)
	}
	if !tt.Focused("消息") {
		t.Fatal("输入一个字符后输入框失去焦点")
	}
	tt.Key(0, ui.KeyEnter)
	if got := d.Draft(SessionMioMain); got != "" {
		t.Errorf("发送后草稿 = %q，期望清空", got)
	}
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) != 4 {
		t.Fatalf("发送后消息数 = %d，期望 4", len(sess.Messages))
	}
	user, reply := sess.Messages[2], sess.Messages[3]
	if user.Origin != OriginUser || !user.FromUser || user.Author != "站长" {
		t.Errorf("站长消息 = %+v", user)
	}
	if reply.Origin != OriginMock || !reply.Streaming || !sess.Running {
		t.Errorf("模拟回复 = %+v, running=%v", reply, sess.Running)
	}
	if !tt.HasText("请继续检查溢出") {
		t.Errorf("界面未显示刚发送的消息：%q", tt.Texts())
	}
	if !tt.HasExactText("停止生成") || tt.HasExactText("发送") {
		t.Errorf("生成中按钮应为停止生成：%q", tt.Texts())
	}
	tt.Advance(3 * time.Second)
	if sess.Running || reply.Streaming {
		t.Errorf("流式结束后 running=%v streaming=%v", sess.Running, reply.Streaming)
	}
	if !tt.HasText("本地模拟回复（Mio）") || !tt.HasText("任务 #12") {
		t.Errorf("界面未显示模拟回复：%q", tt.Texts())
	}
	if !tt.HasExactText("发送") || tt.HasExactText("停止生成") {
		t.Errorf("回复结束后应回到发送按钮：%q", tt.Texts())
	}
}

func TestP01DarkBackgroundFor08(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	appearanceFor(a).SetTheme(appearanceThemeV12)
	a.startAt(8)
	tt := ui.NewTester(p01DarkView(a), 804, 832)
	defer tt.Close()

	if !tt.HasText("已让工程 Bot 去掉嵌套边框并改用底色差与") {
		t.Errorf("暗色背景缺少正文：%q", tt.Texts())
	}
	if !tt.HasExactText("展开全部输出（剩余 24 行）") || !tt.HasText("2 个运行中") {
		t.Errorf("暗色背景缺少对话内容：%q", tt.Texts())
	}
	img := tt.Image()
	if got := img.RGBAAt(5, 5); got != (color.RGBA{R: 0x14, G: 0x14, B: 0x16, A: 0xFF}) {
		t.Errorf("08 背景色 = %+v，期望暗色卡片 #141416", got)
	}

	// 页面本身（page==1）仍是浅色卡片。
	appearanceResetActive()
	lightApp := NewApp()
	appearanceFor(lightApp).SetTheme(appearanceThemeV12)
	lightApp.startAt(1)
	ltt := ui.NewTester(p01PageView(lightApp), 804, 832)
	defer ltt.Close()
	if got := ltt.Image().RGBAAt(5, 5); got != (color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}) {
		t.Errorf("01 浅色背景 = %+v，期望 #FFFFFF", got)
	}
	p01CheckClean(t, tt)
}

func TestP01FullAppIntegration(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()

	field := p01Access(t, tt, ui.RoleTextField, "消息")
	p01Near(t, "整窗消息输入框 x", field.Bounds.X, 367)
	p01Near(t, "整窗消息输入框 y", field.Bounds.Y, 795)
	p01Near(t, "整窗消息输入框宽", field.Bounds.W, 654)
	p01Near(t, "整窗消息输入框高", field.Bounds.H, 24)
	send := p01Box(t, tt, "发送")
	p01Near(t, "整窗发送按钮 x", send.X, 993)
	p01Near(t, "整窗发送按钮 y", send.Y, 835)

	for _, want := range []string{
		"2 个运行中", "展开全部输出（剩余 24 行）", "展开全部说明", "再显示 6 条",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("整窗缺少 %q", want)
		}
	}
	if note := p01Access(t, tt, ui.RoleTextField, "添加备注"); note.Placeholder != "添加备注…" {
		t.Errorf("整窗备注占位 = %q", note.Placeholder)
	}

	// 从整窗点击 #12 标题进入详情 11。
	p01Click(t, tt, "打开任务 #12")
	if a.Page() != 11 {
		t.Errorf("整窗点击任务标题后 page = %d，期望 11", a.Page())
	}
	if got := a.Demo().ActiveTask(); got == nil || got.ID != "#12" {
		t.Errorf("ActiveTask = %+v，期望 #12", got)
	}
}

func TestP01FullAppSessionLinkHover(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()

	// 关联会话行默认没有底色：取行内空白处像素，应与卡片底色一致。
	link := p01Box(t, tt, "打开会话 统筹 · 侧栏重构")
	if link.W < 200 {
		t.Fatalf("关联会话行宽度 = %g，期望铺满右栏内容宽", link.W)
	}
	img := tt.Image()
	pt := ui.Point{X: link.X + link.W - 30, Y: link.Y + 4}
	before := img.RGBAAt(int(pt.X), int(pt.Y))
	card := palette(true).Card
	if before != (color.RGBA{R: card.R, G: card.G, B: card.B, A: 0xFF}) {
		t.Errorf("关联会话行默认底色 = %+v，期望卡片底色 %+v", before, card)
	}
	if err := tt.Hover("打开会话 统筹 · 侧栏重构"); err != nil {
		t.Fatalf("悬停关联会话：%v", err)
	}
	tt.Frame()
	after := tt.Image().RGBAAt(int(pt.X), int(pt.Y))
	if after == before {
		t.Errorf("悬停关联会话行后底色未变化：%+v", after)
	}
}
