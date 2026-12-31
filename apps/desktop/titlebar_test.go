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

	// 点击三枚实用按钮并验证最大化/还原状态切换。
	tt.Click("最小化")
	if minCalls != 1 {
		t.Errorf("minCalls = %d, want 1", minCalls)
	}
	tt.Click("最大化")
	if maxCalls != 1 || !maxSig.Peek() {
		t.Errorf("maxCalls = %d maximized = %v, want 1 / true", maxCalls, maxSig.Peek())
	}
	tt.Frame()
	if _, ok := tt.AccessNamed("还原"); !ok {
		t.Errorf("expected 还原 label after maximize")
	}
	tt.Click("还原")
	if maxCalls != 2 || maxSig.Peek() {
		t.Errorf("maxCalls = %d maximized = %v, want 2 / false", maxCalls, maxSig.Peek())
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
	}

	// 默认 v12 深色底（#0A0A0B），无顶部系统白条。
	expectGround(0x0A0A0B, "v12-default")

	// 切换浅色（#F3F3F7）。
	st.SetTheme(appearanceThemeLight)
	tt.Frame()
	expectGround(0xF3F3F7, "light")

	// 切换深色（#0A0A0B）。
	st.SetTheme(appearanceThemeDark)
	tt.Frame()
	expectGround(0x0A0A0B, "dark")

	// 跟随系统：深色与浅色切换。
	st.SetTheme(appearanceThemeSystem)
	tt.SetDark(true)
	tt.Frame()
	expectGround(0x0A0A0B, "system-dark")

	tt.SetDark(false)
	tt.Frame()
	expectGround(0xF3F3F7, "system-light")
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
	tt.Click("浅色")
	tt.Frame()
	r, g, b, _ := tt.Image().At(2, 2).RGBA()
	if (uint32(r>>8)<<16)|(uint32(g>>8)<<8)|uint32(b>>8) != 0xF3F3F7 {
		t.Errorf("UI click 浅色 did not update titlebar background")
	}
	tt.Click("深色")
	tt.Frame()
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
