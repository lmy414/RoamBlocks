package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func titlebarTester(t *testing.T, a *App, actions *windowTitleBarActions, w, h float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() { drawWindowContentWith(a, actions) }, w, h)
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt
}

func TestTitleBarControlsAndDrag(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(1)

	var minCalls, maxCalls, closeCalls int
	maxSig := ui.NewSignal(false)
	actions := &windowTitleBarActions{
		minimize:       func() { minCalls++ },
		toggleMaximize: func() { maxCalls++; maxSig.Set(!maxSig.Peek()) },
		close:          func() { closeCalls++ },
		maximized:      maxSig,
	}

	tt := titlebarTester(t, a, actions, 960, 640)

	// 标题文字与三枚控制按钮均存在且位于标题栏内。
	titleBounds, ok := tt.Find("Mio")
	if !ok {
		t.Fatalf("titlebar Mio text missing; texts=%q", tt.Texts())
	}
	if titleBounds.Y < 0 || titleBounds.Y+titleBounds.H > desktopTitleBarHeight+1 {
		t.Errorf("titlebar Mio text outside titlebar height: %+v", titleBounds)
	}

	minInfo, ok := tt.AccessNamed("最小化")
	if !ok || minInfo.Role != ui.RoleButton {
		t.Fatalf("minimize button missing or wrong role: ok=%v info=%+v", ok, minInfo)
	}
	maxInfo, ok := tt.AccessNamed("最大化")
	if !ok || maxInfo.Role != ui.RoleButton {
		t.Fatalf("maximize button missing or wrong role: ok=%v info=%+v", ok, maxInfo)
	}
	closeInfo, ok := tt.AccessNamed("关闭")
	if !ok || closeInfo.Role != ui.RoleButton {
		t.Fatalf("close button missing or wrong role: ok=%v info=%+v", ok, closeInfo)
	}

	// MaximizeButton 矩形必须与最大化按钮一致，以支持 Windows 11 贴靠布局。
	if got := tt.MaximizeButton(); got != maxInfo.Bounds {
		t.Errorf("MaximizeButton() = %+v, want %+v", got, maxInfo.Bounds)
	}

	// 按钮互不重叠且在标题栏右侧。
	if appearanceOverlap(minInfo.Bounds, maxInfo.Bounds) || appearanceOverlap(maxInfo.Bounds, closeInfo.Bounds) {
		t.Errorf("caption buttons overlap: min=%+v max=%+v close=%+v", minInfo.Bounds, maxInfo.Bounds, closeInfo.Bounds)
	}
	if closeInfo.Bounds.X+closeInfo.Bounds.W > 960.5 {
		t.Errorf("close button overflows window: %+v", closeInfo.Bounds)
	}

	// DragWindow：空白标题栏区域可拖移、不可误触按钮；按钮区域不是拖移区。
	dragPt := ui.Point{X: titleBounds.X + titleBounds.W + 40, Y: desktopTitleBarHeight / 2}
	if !tt.DragRegionAt(dragPt) {
		t.Errorf("expected DragRegionAt(%+v) = true", dragPt)
	}
	btnPt := ui.Point{X: closeInfo.Bounds.X + closeInfo.Bounds.W/2, Y: closeInfo.Bounds.Y + closeInfo.Bounds.H/2}
	if tt.DragRegionAt(btnPt) {
		t.Errorf("expected DragRegionAt over close button (%+v) = false", btnPt)
	}

	tt.PressButton(dragPt, 0, 1)
	tt.ReleaseButton(dragPt, 0)
	if tt.WindowDrags() == 0 {
		t.Errorf("expected WindowDrags > 0 after pressing drag region")
	}

	tt.PressButton(dragPt, 0, 2)
	tt.ReleaseButton(dragPt, 0)
	if tt.TitleBarDoubleClicks() == 0 {
		t.Errorf("expected TitleBarDoubleClicks > 0 after double-clicking titlebar")
	}

	// 点击三枚实用按钮并验证最大化/还原状态切换，且节点 ID 在焦点与状态变化时保持稳定（供 UIA Invoke 复用句柄）。
	origMaxID := maxInfo.ID
	origMinID := minInfo.ID
	origCloseID := closeInfo.ID
	tt.SetFocused(false)
	tt.Frame()
	if info, ok := tt.AccessNamed("最大化"); !ok || info.ID != origMaxID {
		t.Errorf("maximize ID changed when window unfocused: got=%d want=%d ok=%v", info.ID, origMaxID, ok)
	}
	tt.SetFocused(true)
	tt.Frame()
	if info, ok := tt.AccessNamed("最大化"); !ok || info.ID != origMaxID {
		t.Errorf("maximize ID changed when window refocused: got=%d want=%d ok=%v", info.ID, origMaxID, ok)
	}

	tt.Click("最小化")
	if minCalls != 1 {
		t.Errorf("minCalls = %d, want 1", minCalls)
	}
	tt.Click("最大化")
	if maxCalls != 1 || !maxSig.Peek() {
		t.Errorf("maxCalls = %d maximized = %v, want 1 / true", maxCalls, maxSig.Peek())
	}
	tt.Frame()
	restoreInfo, ok := tt.AccessNamed("还原")
	if !ok {
		t.Fatalf("expected 还原 label after maximize")
	}
	if restoreInfo.ID != origMaxID {
		t.Errorf("maximize/restore ID changed across toggle: got=%d want=%d", restoreInfo.ID, origMaxID)
	}
	if info, ok := tt.AccessNamed("最小化"); !ok || info.ID != origMinID {
		t.Errorf("minimize ID changed: got=%d want=%d ok=%v", info.ID, origMinID, ok)
	}
	if info, ok := tt.AccessNamed("关闭"); !ok || info.ID != origCloseID {
		t.Errorf("close ID changed: got=%d want=%d ok=%v", info.ID, origCloseID, ok)
	}
	tt.Click("还原")
	if maxCalls != 2 || maxSig.Peek() {
		t.Errorf("maxCalls = %d maximized = %v, want 2 / false", maxCalls, maxSig.Peek())
	}
	tt.Frame()
	if err := tt.Focus("最大化"); err != nil {
		t.Fatalf("focus maximize button: %v", err)
	}
	tt.Key(0, ui.KeySpace)
	if maxCalls != 3 || !maxSig.Peek() {
		t.Errorf("space key on maximize button: maxCalls=%d maximized=%v, want 3 / true", maxCalls, maxSig.Peek())
	}
	tt.Click("关闭")
	if closeCalls != 1 {
		t.Errorf("closeCalls = %d, want 1", closeCalls)
	}
}

func TestTitleBarFollowsThemeAndSystem(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	a.startAt(2)

	tt := titlebarTester(t, a, nil, 960, 640)

	expectGround := func(wantHex uint32, label string) {
		t.Helper()
		img := tt.Image()
		r, g, b, _ := img.At(2, 2).RGBA()
		got := (uint32(r>>8) << 16) | (uint32(g>>8) << 8) | uint32(b>>8)
		if got != wantHex {
			t.Errorf("%s: titlebar pixel(2,2) = #%06X, want #%06X", label, got, wantHex)
		}
		// 标题栏与下方窗口底色必须一致，不允许异色。
		wr, wg, wb, _ := img.At(2, desktopTitleBarHeight+2).RGBA()
		winHex := (uint32(wr>>8) << 16) | (uint32(wg>>8) << 8) | uint32(wb>>8)
		if winHex != got {
			t.Errorf("%s: titlebar #%06X != window ground #%06X", label, got, winHex)
		}
	}

	// #210 默认普通启动为跟随系统：随系统深浅实时切换。
	tt.SetDark(true)
	tt.Frame()
	expectGround(0x0A0A0B, "default-system-dark")

	tt.SetDark(false)
	tt.Frame()
	expectGround(0xF3F3F7, "default-system-light")

	// 切换浅色（#F3F3F7）与深色（#0A0A0B）。
	st.SetTheme(appearanceThemeLight)
	tt.Frame()
	expectGround(0xF3F3F7, "light")

	st.SetTheme(appearanceThemeDark)
	tt.Frame()
	expectGround(0x0A0A0B, "dark")

	// 显式 v12 模式：01 页浅色、02 页深色，切页时标题栏同步跟随。
	st.SetTheme(appearanceThemeV12)
	a.GoTo(1)
	tt.Frame()
	expectGround(0xF3F3F7, "v12-page01-light")

	a.GoTo(2)
	tt.Frame()
	expectGround(0x0A0A0B, "v12-page02-dark")

	// 恢复跟随系统：深色与浅色切换。
	st.SetTheme(appearanceThemeSystem)
	tt.SetDark(true)
	tt.Frame()
	expectGround(0x0A0A0B, "system-dark")

	tt.SetDark(false)
	tt.Frame()
	expectGround(0xF3F3F7, "system-light")
}

func TestTitleBarRealModeClientAppearance(t *testing.T) {
	clientDir := t.TempDir()
	a := appearanceTestApp(t)
	if err := attachClientAppearance(a, clientDir); err != nil {
		t.Fatalf("attachClientAppearance: %v", err)
	}
	a.startAt(1)
	tt := titlebarTester(t, a, nil, 960, 640)
	tt.SetDark(true)
	tt.Frame()
	r, g, b, _ := tt.Image().At(2, 2).RGBA()
	if got := (uint32(r>>8) << 16) | (uint32(g>>8) << 8) | uint32(b>>8); got != 0x0A0A0B {
		t.Errorf("real mode default system dark = #%06X, want #0A0A0B", got)
	}

	// 持久化深色偏好后，新 App 挂载同一 MIO_CLIENT_DIR 恢复并与标题栏一致。
	appearanceFor(a).SetTheme(appearanceThemeDark)
	bApp := appearanceTestApp(t)
	if err := attachClientAppearance(bApp, clientDir); err != nil {
		t.Fatalf("attachClientAppearance(bApp): %v", err)
	}
	bApp.startAt(1)
	tt2 := titlebarTester(t, bApp, nil, 960, 640)
	tt2.SetDark(false)
	tt2.Frame()
	r2, g2, b2, _ := tt2.Image().At(2, 2).RGBA()
	if got := (uint32(r2>>8) << 16) | (uint32(g2>>8) << 8) | uint32(b2>>8); got != 0x0A0A0B {
		t.Errorf("real mode restored dark = #%06X, want #0A0A0B", got)
	}
}

func TestTitleBarRoutingAndUISwitch(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(1)
	tt := titlebarTester(t, a, nil, 1280, 800)

	// 路由切换：普通页、设置页、独立整窗页 18 与工作台偏好页 20 均保留标题栏。
	for _, page := range []int{1, 2, 7, 18, 20} {
		a.GoTo(page)
		tt.Frame()
		if _, ok := tt.AccessNamed("最小化"); !ok {
			t.Errorf("page %d: minimize button missing", page)
		}
		if _, ok := tt.AccessNamed("关闭"); !ok {
			t.Errorf("page %d: close button missing", page)
		}
	}

	// 在 20 页通过真实 UI 点按切换外观主题，标题栏同步响应。
	prefsTestChoose(t, tt, "主题模式", "浅色", 1440, 900)
	r, g, b, _ := tt.Image().At(2, 2).RGBA()
	if (uint32(r>>8)<<16)|(uint32(g>>8)<<8)|uint32(b>>8) != 0xF3F3F7 {
		t.Errorf("UI click 浅色 did not update titlebar background")
	}
	prefsTestChoose(t, tt, "主题模式", "深色", 1440, 900)
	r, g, b, _ = tt.Image().At(2, 2).RGBA()
	if (uint32(r>>8)<<16)|(uint32(g>>8)<<8)|uint32(b>>8) != 0x0A0A0B {
		t.Errorf("UI click 深色 did not update titlebar background")
	}
}

func TestTitleBarNarrowZoom390x480(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(appearanceThemeDark)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	a.startAt(1)

	tt := titlebarTester(t, a, nil, 390, 480)
	const contentW, contentH = float32(390), float32(480)

	// 标题栏按钮在 390×480 + 125% 缩放下不溢出且不重叠。
	minInfo, ok := tt.AccessNamed("最小化")
	if !ok {
		t.Fatalf("minimize button missing at 390x480")
	}
	closeInfo, ok := tt.AccessNamed("关闭")
	if !ok {
		t.Fatalf("close button missing at 390x480")
	}
	delegateUIInside(t, "最小化按钮", minInfo.Bounds, contentW, contentH)
	delegateUIInside(t, "关闭按钮", closeInfo.Bounds, contentW, contentH)

	// 底部输入器发送与交办按钮仍完整留在窗口内且可点击发送。
	send := delegateUIButtonBounds(t, tt, "发送")
	delegate := delegateUIButtonBounds(t, tt, "交办任务")
	delegateUIInside(t, "发送按钮", send, contentW, contentH)
	delegateUIInside(t, "交办任务按钮", delegate, contentW, contentH)
	if appearanceOverlap(delegate, send) {
		t.Fatalf("delegate and send overlap at 390x480 with titlebar: delegate=%+v send=%+v", delegate, send)
	}

	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("小窗标题栏回归")
	before := len(a.Demo().Session(SessionMioMain).Messages)
	tt.Click("发送")
	tt.Frame()
	if got := len(a.Demo().Session(SessionMioMain).Messages); got <= before {
		t.Errorf("send did not append message at 390x480 with titlebar: before=%d after=%d", before, got)
	}
}

func TestTitleBarCapture215(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_215")
	if out == "" {
		t.Skip("set MIO_CAPTURE_215 to write the desktop titlebar screenshot")
	}
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(appearanceThemeDark)
	a.startAt(2)
	tt := titlebarTester(t, a, nil, 1440, 900)
	img := tt.Image()
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
