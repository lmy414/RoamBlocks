package main

// #74 · 页面 05 的测试：注册、定稿文案与几何、地址截断不遮挡工具栏、视口
// 切换、本地导航（地址菜单/前进后退/刷新/历史截断）、截屏回传、全宽预览浮层、
// 切换第 9 页安全终端，以及 390 窄窗下从「全宽打开浏览器」进入全宽预览。
//
// 全部通过 ui.NewTester 的离屏渲染、点击与像素/几何断言完成：不打开窗口、
// 不加载网页、不发请求、不执行终端命令；数据全部来自本地演示状态。

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func p05TestNow() time.Time {
	return time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)
}

// p05TestPage 只渲染主卡片内容（不带右栏和外壳），用于对话与输入器断言。
func p05TestPage(a *App, width, height float32) *ui.Tester {
	a.GoTo(p05Page)
	return ui.NewTesterWith(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(palette(false).Card),
		).Children(func() {
			p05Draw(a)
		})
	}, width, height, ui.TesterOptions{Now: p05TestNow()})
}

// p05TestWindow 模拟第 5 页在主卡片和 328px 右栏卡片里的布局，并挂上整窗全宽
// 浮层，用来一次点按验证对话、右栏预览和浮层之间的联动（不含外壳顶栏）。
func p05TestWindow(a *App, width, height float32) *ui.Tester {
	a.GoTo(p05Page)
	return ui.NewTesterWith(func() {
		ui.Current().SetTheme(kitTheme(false))
		c := palette(false)
		ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Ground)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Align(s.Stretch),
				s.Gap(kitInsetGap), s.Padding(kitInsetGap),
			).Children(func() {
				ui.Column().Style(s.Of(
					kitCardStyle(false), s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
				)).Children(func() {
					p05Draw(a)
				})
				ui.Column().Style(s.Of(
					kitCardStyle(false), s.Width(kitPaneWidth), s.Height(s.Fill), s.NoShrink(true),
				)).Children(func() {
					p05DrawPanel(a)
				})
			})
			p05DrawOverlay(a)
		})
	}, width, height, ui.TesterOptions{Now: p05TestNow()})
}

func p05WantText(t *testing.T, tr *ui.Tester, where string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !tr.HasText(want) {
			t.Errorf("%s: missing text %q", where, want)
		}
	}
}

func nearp05(got, want float32) bool {
	return got > want-0.75 && got < want+0.75
}

// TestP05RegistersPagePanelAndRoutes 检查页面、右栏和全宽浮层注册，以及默认
// 合成地址与定稿五行检查项。
func TestP05RegistersPagePanelAndRoutes(t *testing.T) {
	a := NewApp()
	if !a.isRegistered(p05Page) {
		t.Fatalf("page %d is not registered", p05Page)
	}
	if got := a.pageTitle(p05Page); got != p05Title {
		t.Errorf("page title = %q, want %q", got, p05Title)
	}
	if _, ok := a.routes.panels[p05Page]; !ok {
		t.Errorf("page %d did not register a panel", p05Page)
	}
	if shellOverlayFor(p05Page) == nil {
		t.Errorf("page %d did not register an overlay", p05Page)
	}
	a.GoTo(p05Page)
	if got := a.Page(); got != p05Page {
		t.Errorf("GoTo(%d) landed on %d", p05Page, got)
	}
	if !a.HasPanel() {
		t.Errorf("page %d reports no panel", p05Page)
	}

	wantRows := []string{"侧栏嵌套边框", "分页条固定底边", "长区块渐隐遮罩", "最小字号核对", "CLS 布局偏移"}
	got := p05Routes[0]
	if got.Path != "127.0.0.1:5173/workbench" || got.Title != "侧栏与分页检查" {
		t.Errorf("default route = %+v", got)
	}
	if len(got.Rows) != len(wantRows) {
		t.Fatalf("default route has %d rows, want %d", len(got.Rows), len(wantRows))
	}
	for i, label := range wantRows {
		if got.Rows[i].Label != label {
			t.Errorf("row %d label = %q, want %q", i, got.Rows[i].Label, label)
		}
	}
	if !got.Rows[4].OK {
		t.Errorf("CLS row should use the ok tone")
	}
}

// TestP05MatchesDesignCopyAndGeometry 检查定稿全部文案、四段定稿消息、右栏
// 预览与输入器默认值，以及关键几何：780 列内用户气泡、30 高动作按钮、26×26
// 工具栏按钮、26 高地址胶囊与 52px 工具栏下的预览区域。
func TestP05MatchesDesignCopyAndGeometry(t *testing.T) {
	a := NewApp()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	p05WantText(t, tr, "page 05", []string{
		"RoamBlocks 工程 Bot",
		"19:22",
		"open_browser · 127.0.0.1:5173/workbench",
		"200 OK",
		"页面已打开在右侧「浏览器」，点顶部工具栏可切手机视口、截屏回传，或全宽展开成顶栏标签。",
		"服务器检查需要输入",
		"sudo",
		"密码，已准备好独立的「终端」标签，按键直连 PTY，不会写入聊天上下文。",
		"切到安全终端",
		"全宽打开浏览器",
		"好，我先看下响应式排版，没问题再去终端输密码。",
		"19:24",
		"行，截屏丢进来我直接帮你核对边距和折叠点。",
		"后退", "前进", "刷新", "桌面视口", "手机视口", "截屏发给对话", "全宽打开",
		"Mio Preview", "v0.3.16", "侧栏与分页检查", "本地热更新预览 · 仅监听 127.0.0.1",
		"侧栏嵌套边框", "分页条固定底边", "42 px", "长区块渐隐遮罩", "72 px",
		"最小字号核对", "12 px", "CLS 布局偏移", "0.00",
		"状态正常", "外部打开", "本地预览 · 1440×900", "切至安全终端 ⌘\\",
		"模型：Claude Sonnet 4", "推理档位：中", "上下文用量 31%", "发送",
	})

	// 定稿示例消息只画 05 自己的四条，不混入共享 bot-main 的 09/17 消息。
	for _, unwanted := range []string{"帮我重启一下服务", "跑一遍 Mio 单元测试"} {
		if tr.HasText(unwanted) {
			t.Errorf("page 05 should not show seed message %q", unwanted)
		}
	}

	// 用户气泡不超过 680 列的 78%。
	bubble, ok := tr.Find("在右侧内置浏览器打开本地预览，顺便看看服务状态需不需要输密码。")
	if !ok {
		t.Fatal("no first user bubble")
	}
	if bubble.W > 531 {
		t.Errorf("user bubble width = %v, want <= 531", bubble.W)
	}
	if bubble.X < 0 || bubble.X+bubble.W > 1440 {
		t.Errorf("user bubble lies outside the window: %+v", bubble)
	}

	// 消息内动作胶囊高 30。
	for _, label := range []string{"切到安全终端", "全宽打开浏览器"} {
		r, ok := tr.Find(label)
		if !ok {
			t.Fatalf("no action pill %q", label)
		}
		if !nearp05(r.H, 30) {
			t.Errorf("%q height = %v, want 30", label, r.H)
		}
	}

	// 工具栏按钮 26×26，当前视口为桌面。
	for _, label := range []string{"后退", "前进", "刷新", "桌面视口", "手机视口", "截屏发给对话", "全宽打开"} {
		r, ok := tr.Find(label)
		if !ok {
			t.Fatalf("no toolbar button %q", label)
		}
		if !nearp05(r.W, 26) || !nearp05(r.H, 26) {
			t.Errorf("%q is %v×%v, want 26×26", label, r.W, r.H)
		}
	}
	if !tr.Checked("桌面视口") || tr.Checked("手机视口") {
		t.Errorf("default viewport should be desktop")
	}

	// 输入器默认聚焦，占位与 bot-main 会话一致。
	if _, ok := tr.Find("消息"); !ok {
		t.Error("no composer field")
	} else if !tr.Focused("消息") {
		t.Error("the page 05 composer field does not start focused")
	}
}

// TestP05URLPillTruncatesWithoutCoveringToolbar 是主对话指出的回归：1440 宽
// 下地址完整文字曾盖住设备、截图与全宽按钮。这里同时做几何与像素断言。
func TestP05URLPillTruncatesWithoutCoveringToolbar(t *testing.T) {
	a := NewApp()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	pill, ok := tr.Find("地址：127.0.0.1:5173/workbench")
	if !ok {
		t.Fatal("no url pill")
	}
	if !nearp05(pill.H, 26) {
		t.Errorf("url pill height = %v, want 26", pill.H)
	}
	if pill.W < 90 || pill.W > 110 {
		t.Errorf("url pill width = %v, want about 98 (remaining toolbar width)", pill.W)
	}

	text, ok := tr.Find("127.0.0.1:5173/workbench")
	if !ok {
		t.Fatal("no url text")
	}
	if text.W > 61 {
		t.Errorf("url text layout width = %v, want <= 60 (truncated inside pill)", text.W)
	}
	if text.X < pill.X || text.X+text.W > pill.X+pill.W+0.5 {
		t.Errorf("url text %+v lies outside the pill %+v", text, pill)
	}

	desktop, _ := tr.Find("桌面视口")
	mobile, _ := tr.Find("手机视口")
	camera, _ := tr.Find("截屏发给对话")
	expand, _ := tr.Find("全宽打开")
	for _, r := range []ui.Rect{desktop, mobile, camera, expand} {
		if r.X < pill.X+pill.W {
			t.Errorf("toolbar control %+v starts before the url pill ends at %v", r, pill.X+pill.W)
		}
	}
	if !(desktop.X < mobile.X && mobile.X < camera.X && camera.X < expand.X) {
		t.Errorf("toolbar buttons out of order: desktop=%+v mobile=%+v camera=%+v expand=%+v",
			desktop, mobile, camera, expand)
	}
	if expand.X+expand.W > 1440 {
		t.Errorf("full-width button runs past the window: %+v", expand)
	}

	// 像素检查：地址胶囊与右侧按钮之间的空隙不允许出现溢出文字（亮像素）。
	img := tr.Image()
	x0 := int(pill.X+pill.W) + 1
	x1 := int(desktop.X) - 1
	y0 := int(pill.Y)
	y1 := int(pill.Y + pill.H)
	for y := y0; y < y1; y++ {
		for x := x0; x <= x1; x++ {
			if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
				continue
			}
			c := img.RGBAAt(x, y)
			if c.R > 80 && c.G > 80 && c.B > 80 {
				t.Fatalf("url text spills into the gap at (%d,%d): %v", x, y, c)
			}
		}
	}
}

// TestP05ViewportSwitch 检查桌面/手机视口切换：状态栏尺寸、按钮选中态和预览
// 页收窄居中（几何位置变化），不加载任何网页。
func TestP05ViewportSwitch(t *testing.T) {
	a := NewApp()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	before, ok := tr.Find("Mio Preview")
	if !ok {
		t.Fatal("no preview brand before switching")
	}

	if err := tr.Click("手机视口"); err != nil {
		t.Fatalf("click mobile viewport: %v", err)
	}
	if !tr.HasText("本地预览 · 390×844") || tr.HasText("本地预览 · 1440×900") {
		t.Errorf("status bar did not switch to 390×844: %q", tr.Texts())
	}
	if !tr.Checked("手机视口") || tr.Checked("桌面视口") {
		t.Errorf("mobile viewport button should be the checked one")
	}
	after, ok := tr.Find("Mio Preview")
	if !ok {
		t.Fatal("no preview brand after switching")
	}
	if after.X <= before.X+20 {
		t.Errorf("mobile preview brand X = %v, want centered and moved in from %v", after.X, before.X)
	}

	if err := tr.Click("桌面视口"); err != nil {
		t.Fatalf("click desktop viewport: %v", err)
	}
	if !tr.HasText("本地预览 · 1440×900") {
		t.Errorf("status bar did not return to 1440×900: %q", tr.Texts())
	}
	back, _ := tr.Find("Mio Preview")
	if !nearp05(back.X, before.X) {
		t.Errorf("desktop preview brand X = %v, want %v", back.X, before.X)
	}
}

// TestP05NavigationHistory 检查本地地址导航：经地址菜单切换合成地址、前进
// 后退启用与切换、刷新提示，以及状态历史在新跳转时截断前进栈（单元）。
func TestP05NavigationHistory(t *testing.T) {
	a := NewApp()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	// 地址菜单：选择第二条合成地址。
	if err := tr.Click("地址：127.0.0.1:5173/workbench"); err != nil {
		t.Fatalf("open address menu: %v", err)
	}
	if err := tr.Click("127.0.0.1:5173/workbench/sidebar"); err != nil {
		t.Fatalf("choose second local route: %v (menu %v, texts %q)", err, tr.Menu(), tr.Texts())
	}
	p05WantText(t, tr, "after address navigation", []string{
		"侧栏折叠与导航", "展开宽度", "240 px", "自动折叠断点", "1024 px",
	})
	if !tr.HasText("地址：127.0.0.1:5173/workbench/sidebar") {
		t.Errorf("url pill did not follow navigation: %q", tr.Texts())
	}

	// 后退回默认地址，再前进。
	if err := tr.Click("后退"); err != nil {
		t.Fatalf("click back: %v", err)
	}
	if !tr.HasText("侧栏与分页检查") || !tr.HasText("地址：127.0.0.1:5173/workbench") {
		t.Errorf("back did not restore the first route: %q", tr.Texts())
	}
	if err := tr.Click("前进"); err != nil {
		t.Fatalf("click forward: %v", err)
	}
	if !tr.HasText("侧栏折叠与导航") {
		t.Errorf("forward did not return to the second route: %q", tr.Texts())
	}

	// 刷新只在状态栏追加本地提示。
	if err := tr.Click("刷新"); err != nil {
		t.Fatalf("click refresh: %v", err)
	}
	if !tr.HasText("本地预览 · 1440×900 · 已刷新") {
		t.Errorf("refresh hint missing: %q", tr.Texts())
	}
	if err := tr.Click("后退"); err != nil {
		t.Fatalf("click back after refresh: %v", err)
	}
	if tr.HasText("已刷新") {
		t.Errorf("refresh hint should clear on navigation: %q", tr.Texts())
	}

	// 单元：后退后再跳转会截断前进历史，且同一地址不重复入栈。
	st := p05StateFor(NewApp())
	if !st.navigate(1) || st.navigate(1) {
		t.Errorf("navigate should ignore the current route and accept a new one")
	}
	if !st.navigate(2) || !st.back() {
		t.Fatalf("setup navigate/back failed: %+v", st)
	}
	if st.canForward() != true {
		t.Errorf("back should leave forward history")
	}
	if !st.navigate(0) {
		t.Errorf("navigate after back failed")
	}
	if st.canForward() || len(st.hist) != 3 || st.pos != 2 || st.route != 0 {
		t.Errorf("navigate after back should truncate forward history: hist=%v pos=%d route=%d", st.hist, st.pos, st.route)
	}
	if st.hist[0] != 0 || st.hist[1] != 1 || st.hist[2] != 0 {
		t.Errorf("history after truncating jump = %v, want [0 1 0]", st.hist)
	}
}

// TestP05ScreenshotFeedsBackToChat 检查截屏回传只在本地会话里追加一条站长模拟
// 截屏和一条本地模拟回复，不清空草稿，并随视口显示对应尺寸。
func TestP05ScreenshotFeedsBackToChat(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	if !d.SetDraft(SessionBotMain, "还没发的草稿") {
		t.Fatal("set draft failed")
	}
	before := len(d.Session(SessionBotMain).Messages)
	if err := tr.Click("截屏发给对话"); err != nil {
		t.Fatalf("click screenshot: %v", err)
	}
	sess := d.Session(SessionBotMain)
	if len(sess.Messages) != before+2 {
		t.Fatalf("messages after screenshot = %d, want %d", len(sess.Messages), before+2)
	}
	userMsg := sess.Messages[before]
	mockMsg := sess.Messages[before+1]
	if userMsg.Origin != OriginUser || !userMsg.FromUser {
		t.Errorf("screenshot user message = %+v", userMsg)
	}
	if !strings.Contains(p05MessageText(userMsg), "[本地模拟截屏] 127.0.0.1:5173/workbench · 桌面 1440×900") {
		t.Errorf("screenshot text = %q", p05MessageText(userMsg))
	}
	if mockMsg.Origin != OriginMock || !strings.Contains(p05MessageText(mockMsg), "本地模拟截屏") {
		t.Errorf("screenshot mock reply = %+v", mockMsg)
	}
	if got := d.Draft(SessionBotMain); got != "还没发的草稿" {
		t.Errorf("draft after screenshot = %q, want it kept", got)
	}
	p05WantText(t, tr, "chat after screenshot", []string{"本地模拟截屏", "收到本地模拟截屏"})

	// 手机视口下截屏回传标注手机尺寸。
	if err := tr.Click("手机视口"); err != nil {
		t.Fatalf("click mobile viewport: %v", err)
	}
	if err := tr.Click("截屏发给对话"); err != nil {
		t.Fatalf("click screenshot in mobile viewport: %v", err)
	}
	lastUser := sess.Messages[len(sess.Messages)-2]
	if !strings.Contains(p05MessageText(lastUser), "手机 390×844") {
		t.Errorf("mobile screenshot text = %q", p05MessageText(lastUser))
	}
}

// TestP05FullPreviewOverlay 检查全宽预览浮层：工具栏与对话按钮都能打开，
// 关闭按钮与 Esc 都能退出；浮层里仍可切换视口和导航。
func TestP05FullPreviewOverlay(t *testing.T) {
	a := NewApp()
	tr := p05TestWindow(a, 1440, 900)
	defer tr.Close()

	if tr.HasText("Mio Preview · 全宽预览") {
		t.Fatalf("overlay should start closed")
	}
	if err := tr.Click("全宽打开"); err != nil {
		t.Fatalf("click full width toolbar button: %v", err)
	}
	p05WantText(t, tr, "full preview", []string{"Mio Preview · 全宽预览", "退出全宽", "侧栏与分页检查"})
	if got := p05StateFor(a).full; !got {
		t.Errorf("full state = %v, want true", got)
	}

	if err := tr.Click("退出全宽"); err != nil {
		t.Fatalf("click exit full preview: %v", err)
	}
	if tr.HasText("Mio Preview · 全宽预览") {
		t.Errorf("overlay still shows after 退出全宽")
	}

	// 对话内「全宽打开浏览器」也能打开；Esc 退出。
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("click chat full width action: %v", err)
	}
	if !tr.HasText("Mio Preview · 全宽预览") {
		t.Fatalf("overlay did not open from the chat action")
	}
	tr.Key(0, ui.KeyEscape)
	if tr.HasText("Mio Preview · 全宽预览") {
		t.Errorf("Escape did not close the full preview")
	}

	// 全宽下切换手机视口和后退仍由同一份本地状态驱动。
	if err := tr.Click("全宽打开"); err != nil {
		t.Fatalf("open full preview again: %v", err)
	}
	if err := tr.Click("手机视口"); err != nil {
		t.Fatalf("switch viewport in full preview: %v", err)
	}
	if !tr.HasText("本地预览 · 390×844") {
		t.Errorf("full preview viewport switch missing: %q", tr.Texts())
	}
	tr.Key(0, ui.KeyEscape)
}

// TestP05NarrowWindowOpensFullPreview 检查 390×844 窄窗（真实外壳，右栏隐藏）
// 仍可从消息里的「全宽打开浏览器」进入全宽预览并退出。
func TestP05NarrowWindowOpensFullPreview(t *testing.T) {
	a := NewApp()
	a.startAt(p05Page)
	tr := ui.NewTesterWith(a.View, 390, 844, ui.TesterOptions{Now: p05TestNow()})
	defer tr.Close()

	if tr.HasText("Mio Preview · 全宽预览") {
		t.Fatalf("overlay should start closed on narrow window")
	}
	p05WantText(t, tr, "narrow page 05", []string{"全宽打开浏览器", "切到安全终端"})
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("click chat full width action on narrow window: %v", err)
	}
	p05WantText(t, tr, "narrow full preview", []string{"Mio Preview · 全宽预览", "退出全宽", "侧栏与分页检查"})
	if err := tr.Click("退出全宽"); err != nil {
		t.Fatalf("exit full preview on narrow window: %v", err)
	}
	if tr.HasText("Mio Preview · 全宽预览") {
		t.Errorf("narrow overlay still shows after exit")
	}
}

// TestP05TerminalSwitchKeepsConversation 检查消息动作与状态栏入口都只切换当前
// 会话的右栏工具（#127）：主页面、会话与聊天内容不变；全宽浮层里切换时也会
// 先收起浮层。
func TestP05TerminalSwitchKeepsConversation(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p05TestWindow(a, 1440, 900)
	if !d.SetDraft(SessionBotMain, "浏览器草稿") {
		t.Fatal("set draft failed")
	}
	if err := tr.Click("切到安全终端"); err != nil {
		t.Fatalf("click chat terminal action: %v", err)
	}
	if got := a.Page(); got != 5 {
		t.Errorf("page after chat terminal action = %d, want 5", got)
	}
	if got := d.Session(SessionBotMain).PaneTab; got != PaneTerminal {
		t.Errorf("bot-main pane after chat terminal action = %q, want %q", got, PaneTerminal)
	}
	if got := d.Draft(SessionBotMain); got != "浏览器草稿" {
		t.Errorf("draft after terminal switch = %q, want kept", got)
	}
	tr.Close()

	a2 := NewApp()
	d2 := a2.Demo()
	tr2 := p05TestWindow(a2, 1440, 900)
	defer tr2.Close()
	if err := tr2.Click("切至安全终端"); err != nil {
		t.Fatalf("click status bar terminal chip: %v", err)
	}
	if got := a2.Page(); got != 5 {
		t.Errorf("page after status chip = %d, want 5", got)
	}
	if got := d2.Session(SessionBotMain).PaneTab; got != PaneTerminal {
		t.Errorf("bot-main pane after status chip = %q, want %q", got, PaneTerminal)
	}

	a3 := NewApp()
	d3 := a3.Demo()
	tr3 := p05TestWindow(a3, 1440, 900)
	defer tr3.Close()
	if err := tr3.Click("全宽打开"); err != nil {
		t.Fatalf("open full preview: %v", err)
	}
	if !p05StateFor(a3).full {
		t.Fatalf("full preview not open")
	}
	if err := tr3.Click("切至安全终端"); err != nil {
		t.Fatalf("click terminal chip inside full preview: %v", err)
	}
	if got := a3.Page(); got != 5 {
		t.Errorf("page after overlay terminal chip = %d, want 5", got)
	}
	if got := d3.Session(SessionBotMain).PaneTab; got != PaneTerminal {
		t.Errorf("bot-main pane after overlay terminal chip = %q, want %q", got, PaneTerminal)
	}
	if p05StateFor(a3).full {
		t.Errorf("full preview should close when switching to the terminal tool")
	}
}

// p05FocusedAccessName 返回辅助功能树里当前聚焦元素的名称。
func p05FocusedAccessName(tr *ui.Tester) string {
	for _, n := range tr.AccessAll() {
		if n.Focused {
			return n.Name
		}
	}
	return ""
}

func p05AccessCount(tr *ui.Tester, name string) int {
	n := 0
	for _, a := range tr.AccessAll() {
		if a.Name == name {
			n++
		}
	}
	return n
}

// TestP05FullOverlayFocusIsolation 检查 #118：390×796 真实外壳里打开全宽预览，
// 它是独占的 Modal 层：下层聊天输入/发送和按钮不在辅助功能树里，Tab 只在浮层
// 内循环，Esc（含焦点在工具栏按钮上）与关闭按钮都能一次性退出并把焦点还给
// 触发控件；草稿保留、不误发消息。
func TestP05FullOverlayFocusIsolation(t *testing.T) {
	a := NewApp()
	a.startAt(p05Page)
	tr := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: p05TestNow()})
	defer tr.Close()
	d := a.Demo()
	if !d.SetDraft(SessionBotMain, "还没发的草稿") {
		t.Fatal("set draft failed")
	}
	before := len(d.Session(SessionBotMain).Messages)
	if _, ok := tr.AccessNamed("消息"); !ok {
		t.Fatal("composer missing before opening the full preview")
	}
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("open full preview: %v", err)
	}
	if !p05StateFor(a).full {
		t.Fatal("full preview did not open")
	}
	if _, ok := tr.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Errorf("full preview is not a named dialog in the accessibility tree")
	}
	for _, hidden := range []string{"消息", "发送", "全宽打开浏览器", "全宽打开", "切到安全终端", "打开导航菜单", "RoamBlocks 工程 Bot"} {
		if _, ok := tr.AccessNamed(hidden); ok {
			t.Errorf("full preview exposes underlying %q to accessibility", hidden)
		}
	}
	for _, want := range []string{"退出全宽", "刷新", "地址：127.0.0.1:5173/workbench", "手机视口", "切至安全终端"} {
		if _, ok := tr.AccessNamed(want); !ok {
			t.Errorf("full preview missing accessible %q", want)
		}
	}
	if got := p05FocusedAccessName(tr); got != "退出全宽" {
		t.Errorf("initial full-preview focus = %q, want 退出全宽", got)
	}
	allowed := map[string]bool{
		"退出全宽": true, "刷新": true, "地址：127.0.0.1:5173/workbench": true,
		"桌面视口": true, "手机视口": true, "截屏发给对话": true, "切至安全终端": true,
	}
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		tr.Key(0, ui.KeyTab)
		name := p05FocusedAccessName(tr)
		if !allowed[name] {
			t.Fatalf("Tab %d focused %q, outside the full preview", i, name)
		}
		seen[name] = true
		if tr.Focused("消息") || tr.Focused("发送") || tr.Focused("全宽打开浏览器") {
			t.Fatalf("Tab %d reached the chat behind the full preview", i)
		}
	}
	for name := range allowed {
		if !seen[name] {
			t.Errorf("Tab never reached %q inside the full preview", name)
		}
	}
	for i := 0; i < 4; i++ {
		tr.Key(ui.Shift, ui.KeyTab)
		if name := p05FocusedAccessName(tr); !allowed[name] {
			t.Fatalf("Shift+Tab %d focused %q, outside the full preview", i, name)
		}
	}

	// Esc from the focused toolbar control closes in one press (the full
	// overlay omits tooltip layers that would consume Escape first).
	tr.Key(0, ui.KeyEscape)
	if p05StateFor(a).full || tr.HasText("Mio Preview · 全宽预览") {
		t.Error("Esc did not close the full preview")
	}
	if !tr.Focused("全宽打开浏览器") {
		t.Errorf("focus did not return to 全宽打开浏览器 after Esc")
	}
	if _, ok := tr.AccessNamed("消息"); !ok {
		t.Error("composer not accessible again after closing the full preview")
	}
	if got := d.Draft(SessionBotMain); got != "还没发的草稿" {
		t.Errorf("draft after closing full preview = %q", got)
	}
	if got := len(d.Session(SessionBotMain).Messages); got != before {
		t.Errorf("messages after closing full preview = %d, want %d", got, before)
	}

	// Switching the viewport inside the overlay keeps it open; Esc still
	// closes it and restores the chat trigger.
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("reopen full preview: %v", err)
	}
	if err := tr.Click("手机视口"); err != nil {
		t.Fatalf("switch viewport in full preview: %v", err)
	}
	if !tr.HasText("本地预览 · 390×844") {
		t.Errorf("full preview viewport switch missing: %q", tr.Texts())
	}
	tr.Key(0, ui.KeyEscape)
	if p05StateFor(a).full || !tr.Focused("全宽打开浏览器") {
		t.Errorf("Esc after viewport switch: full=%v trigger=%v", p05StateFor(a).full, tr.Focused("全宽打开浏览器"))
	}

	// The close button also returns focus to the chat action and keeps data.
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("reopen full preview for close button: %v", err)
	}
	if err := tr.Click("退出全宽"); err != nil {
		t.Fatalf("close full preview: %v", err)
	}
	if p05StateFor(a).full || !tr.Focused("全宽打开浏览器") {
		t.Errorf("退出全宽: full=%v trigger=%v", p05StateFor(a).full, tr.Focused("全宽打开浏览器"))
	}
	if got := d.Draft(SessionBotMain); got != "还没发的草稿" {
		t.Errorf("draft after full preview interactions = %q", got)
	}
	if got := len(d.Session(SessionBotMain).Messages); got != before {
		t.Errorf("messages after full preview interactions = %d, want %d", got, before)
	}
}

// TestP05WideFullOverlayRestoresToolbarFocus 检查 1440 宽窗从右栏工具栏打开
// 全宽预览后，下层输入器对辅助技术隐藏，Esc 关闭并把焦点还给工具栏按钮。
func TestP05WideFullOverlayRestoresToolbarFocus(t *testing.T) {
	a := NewApp()
	a.startAt(p05Page)
	tr := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: p05TestNow()})
	defer tr.Close()
	if err := tr.Click("全宽打开"); err != nil {
		t.Fatalf("open full preview from toolbar: %v", err)
	}
	if _, ok := tr.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Fatalf("wide full preview dialog missing")
	}
	if _, ok := tr.AccessNamed("消息"); ok {
		t.Error("wide full preview exposes the composer to accessibility")
	}
	if _, ok := tr.AccessNamed("全宽打开"); ok {
		t.Error("full preview toolbar should not expose an ineffective 全宽打开 button")
	}
	tr.Key(0, ui.KeyEscape)
	if p05StateFor(a).full {
		t.Error("Esc did not close the wide full preview")
	}
	if !tr.Focused("全宽打开") {
		t.Errorf("focus did not return to the toolbar 全宽打开 button")
	}
	if _, ok := tr.AccessNamed("全宽打开"); !ok {
		t.Error("toolbar 全宽打开 button not accessible again after closing the full preview")
	}
}

// TestP05FullOverlayFromNarrowToolsSheet 检查 #118 与 #94 的联动：390×796
// 抽屉的「本页工具 · 浏览器」中再次打开全宽预览时只有一层在最上，不重复、不
// 串层；Esc 先关全宽并还原焦点到工具浮层按钮，再关工具浮层，草稿保留。
func TestP05FullOverlayFromNarrowToolsSheet(t *testing.T) {
	a := NewApp()
	a.startAt(p05Page)
	tr := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: p05TestNow()})
	defer tr.Close()
	d := a.Demo()
	if !d.SetDraft(SessionBotMain, "工具浮层草稿") {
		t.Fatal("set draft failed")
	}
	if err := tr.Click("打开导航菜单"); err != nil {
		t.Fatalf("open drawer: %v", err)
	}
	if err := tr.Click("本页工具 · 浏览器"); err != nil {
		t.Fatalf("open narrow browser tools sheet: %v", err)
	}
	tr.Frame()
	if !shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("browser tools sheet did not open cleanly: sheet=%v drawer=%v", shellStateFor(a).toolViewOpen.Peek(), a.DrawerOpen())
	}
	if err := tr.Click("全宽打开"); err != nil {
		t.Fatalf("open full preview from tools sheet: %v", err)
	}
	if !p05StateFor(a).full || !shellStateFor(a).toolViewOpen.Peek() {
		t.Fatalf("full preview over tools sheet state wrong: full=%v sheet=%v", p05StateFor(a).full, shellStateFor(a).toolViewOpen.Peek())
	}
	if _, ok := tr.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Error("full preview dialog missing over the tools sheet")
	}
	if p05AccessCount(tr, "退出全宽") != 1 || p05AccessCount(tr, "全宽打开") != 0 {
		t.Errorf("full preview over tools sheet state wrong: 退出全宽=%d 全宽打开=%d, want 1 and 0", p05AccessCount(tr, "退出全宽"), p05AccessCount(tr, "全宽打开"))
	}
	if _, ok := tr.AccessNamed("本页工具 · 浏览器"); ok {
		t.Error("tools sheet behind the full preview is exposed to accessibility")
	}
	if _, ok := tr.AccessNamed("消息"); ok {
		t.Error("chat composer behind the full preview is exposed to accessibility")
	}

	tr.Key(0, ui.KeyEscape)
	if p05StateFor(a).full || !shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("Esc over tools sheet should close only the full preview: full=%v sheet=%v", p05StateFor(a).full, shellStateFor(a).toolViewOpen.Peek())
	}
	if !tr.Focused("全宽打开") {
		t.Error("focus did not return to 全宽打开 inside the tools sheet")
	}
	if _, ok := tr.AccessNamed("本页工具 · 浏览器"); !ok {
		t.Error("tools sheet not accessible again after closing the full preview")
	}
	if p05AccessCount(tr, "全宽打开") != 1 {
		t.Errorf("tools sheet 全宽打开 accessible count after closing overlay = %d, want 1", p05AccessCount(tr, "全宽打开"))
	}

	// Reopen and close by button: still a single top layer, no ineffective
	// toolbar 全宽打开 in the foreground, and focus comes back to the sheet.
	if err := tr.Click("全宽打开"); err != nil {
		t.Fatalf("reopen full preview from tools sheet: %v", err)
	}
	if p05AccessCount(tr, "退出全宽") != 1 || p05AccessCount(tr, "全宽打开") != 0 {
		t.Errorf("reopened full preview over tools sheet: 退出全宽=%d 全宽打开=%d, want 1 and 0", p05AccessCount(tr, "退出全宽"), p05AccessCount(tr, "全宽打开"))
	}
	if err := tr.Click("退出全宽"); err != nil {
		t.Fatalf("close full preview from tools sheet: %v", err)
	}
	if p05StateFor(a).full || !shellStateFor(a).toolViewOpen.Peek() || !tr.Focused("全宽打开") {
		t.Errorf("close button over tools sheet: full=%v sheet=%v focus=%v", p05StateFor(a).full, shellStateFor(a).toolViewOpen.Peek(), tr.Focused("全宽打开"))
	}

	tr.Key(0, ui.KeyEscape)
	tr.Frame()
	if shellStateFor(a).toolViewOpen.Peek() {
		t.Error("second Esc should close the tools sheet")
	}
	if got := d.Draft(SessionBotMain); got != "工具浮层草稿" {
		t.Errorf("draft after tools sheet flow = %q", got)
	}
	if _, ok := tr.AccessNamed("消息"); !ok {
		t.Error("composer not accessible after closing the tools sheet")
	}
}

// TestP05FullOverlayCtrlKAndNavigation 检查全宽预览打开时 Ctrl+K 先收起浮层
// 再进入命令面板，返回 05 不会重新弹开或丢草稿；浮层内「切至安全终端」也会
// 先收起再路由到 09。
func TestP05FullOverlayCtrlKAndNavigation(t *testing.T) {
	a := NewApp()
	a.startAt(p05Page)
	tr := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: p05TestNow()})
	defer tr.Close()
	d := a.Demo()
	if !d.SetDraft(SessionBotMain, "CtrlK草稿") {
		t.Fatal("set draft failed")
	}
	before := len(d.Session(SessionBotMain).Messages)
	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatal(err)
	}
	tr.Key(ui.Cmd, ui.KeyK)
	if a.Page() != p05Page || p05StateFor(a).full {
		t.Fatalf("Ctrl+K from full preview: page=%d full=%v", a.Page(), p05StateFor(a).full)
	}
	if !tr.HasText("命令面板") || !tr.Focused("搜索会话、任务或命令") {
		t.Errorf("Ctrl+K did not open the command palette with search focus; texts %q", tr.Texts())
	}
	tr.Key(0, ui.KeyEscape)
	tr.Frame()
	if a.Page() != p05Page || p05StateFor(a).full {
		t.Fatalf("closing command palette: page=%d full=%v", a.Page(), p05StateFor(a).full)
	}
	if tr.HasText("Mio Preview · 全宽预览") {
		t.Error("full preview reappeared after returning from the command palette")
	}
	if _, ok := tr.AccessNamed("消息"); !ok {
		t.Error("composer not accessible after returning from the command palette")
	}
	if d.Draft(SessionBotMain) != "CtrlK草稿" || len(d.Session(SessionBotMain).Messages) != before {
		t.Errorf("Ctrl+K flow changed demo data: draft=%q messages=%d", d.Draft(SessionBotMain), len(d.Session(SessionBotMain).Messages))
	}

	if err := tr.Click("全宽打开浏览器"); err != nil {
		t.Fatalf("reopen full preview: %v", err)
	}
	if err := tr.Click("切至安全终端"); err != nil {
		t.Fatalf("click terminal chip inside full preview: %v", err)
	}
	if a.Page() != 5 || p05StateFor(a).full {
		t.Errorf("terminal switch from full preview: page=%d full=%v", a.Page(), p05StateFor(a).full)
	}
	if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneTerminal {
		t.Errorf("bot-main pane after full-preview terminal switch = %+v, want terminal", sess)
	}
}
