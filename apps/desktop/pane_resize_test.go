package main

// #212 / #252 · 右侧工具栏拖动调整宽度回归测试。
//
// 典型复现：Windows 1920×1080 工程 Bot 终端右栏边界。
// 覆盖：
//   - 可发现手柄与悬停光标（s.CursorResizeEW）；
//   - 按下、移动、释放调整右栏宽度，跨边界向右/向左钳位；
//   - 右栏可延展到工作区约八成，跨过会话栏自动折叠阈值时保持跟手；
//   - 看板、历史、浏览器、终端和文件五个右栏工具共用与保持宽度；
//   - 兼顾折叠、浮层、窄窗（<=768px）、界面缩放（125%）和全宽浮层；
//   - 双击分隔线重置为默认 328px；
//   - 拖动后重启恢复（MIO_DESKTOP_PREFS 独立偏好持久化，不写业务到演示档，
//     且 MIO_CLIENT_DIR 下真实模式偏好独立存储）；
//   - 内嵌工具（工程 Bot 终端等）滚轮不被分隔线挡住，主聊滚轮正常；
//   - MIO_CAPTURE_212 输出原生脱敏实图。

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func paneResizeNear(a, b float32) bool {
	return math.Abs(float64(a-b)) <= 1.5
}

func paneResizeCenter(r ui.Rect) ui.Point {
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func paneResizeHandleRect(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := tt.Find("调整右侧栏宽度")
	if !ok {
		t.Fatalf("resize handle %q not found", "调整右侧栏宽度")
	}
	return r
}

func paneResizeDrag(t *testing.T, tt *ui.Tester, dx float32) {
	t.Helper()
	hr := paneResizeHandleRect(t, tt)
	start := paneResizeCenter(hr)
	end := ui.Point{X: start.X + dx, Y: start.Y + 40}
	tt.MoveTo(start)
	tt.Frame()
	tt.PressButton(start, 0, 1)
	tt.Frame()
	tt.MoveTo(ui.Point{X: start.X + dx/2, Y: start.Y + 20})
	tt.Frame()
	tt.MoveTo(end)
	tt.Frame()
	tt.ReleaseButton(end, 0)
	shellAdvance(t, tt)
}

func TestPaneResizeDragMoveReleaseAndBounds(t *testing.T) {
	a := NewApp()
	a.startAt(9) // 工程 Bot 终端右栏（1920×1080 典型复现）
	tt := ui.NewTester(a.View, 1920, 1080)
	defer tt.Close()
	tt.Frame()

	// 1. 悬停光标与可发现手柄。
	hr := paneResizeHandleRect(t, tt)
	if hr.W < 8 {
		t.Fatalf("handle width = %.1f, want >= 8", hr.W)
	}
	tt.MoveTo(paneResizeCenter(hr))
	tt.Frame()
	if got := tt.Cursor(); got != s.CursorResizeEW {
		t.Fatalf("hover cursor = %v, want %v", got, s.CursorResizeEW)
	}
	if !paneResizeNear(a.PaneWidth(), kitPaneWidth) {
		t.Fatalf("initial pane width = %.1f, want %d", a.PaneWidth(), kitPaneWidth)
	}

	// 2. 按下 -> 向左移动（跨出分隔线边界 140px） -> 释放，右栏加宽。
	paneResizeDrag(t, tt, -140)
	if want := float32(kitPaneWidth + 140); !paneResizeNear(a.PaneWidth(), want) {
		t.Fatalf("after drag -140: pane width = %.1f, want %.1f", a.PaneWidth(), want)
	}

	// 3. 切换五个右栏工具（看板/历史/浏览器/终端/文件），均保留调整值。
	for _, tool := range []string{PaneBoard, PaneHistory, PaneBrowser, PaneFiles, PaneTerminal} {
		if !workspaceSelectTool(a, tool) {
			t.Fatalf("workspaceSelectTool(%q) failed", tool)
		}
		tt.Frame()
		if want := float32(kitPaneWidth + 140); !paneResizeNear(a.PaneWidth(), want) {
			t.Fatalf("tool %q pane width = %.1f, want %.1f", tool, a.PaneWidth(), want)
		}
	}

	// 4. 跨边界向右大步拖动超出最小宽度，钳位到 shellPaneMinWidth (280)。
	paneResizeDrag(t, tt, 400)
	if !paneResizeNear(a.PaneWidth(), shellPaneMinWidth) {
		t.Fatalf("clamped min pane width = %.1f, want %d", a.PaneWidth(), shellPaneMinWidth)
	}

	// 5. 左拖过上限，右栏取工作区八成，仍与主区并排。
	paneResizeDrag(t, tt, -1600)
	wantMax := float32((1920 - kitRailWidth - 2*kitInsetGap) * 0.8)
	g := shellStateFor(a).geomNow(a, a.Page())
	if !paneResizeNear(a.PaneWidth(), wantMax) || !g.folded || g.paneOverlay {
		t.Fatalf("wide drag: saved width=%.1f geometry=%+v, want %.1f folded and docked", a.PaneWidth(), g, wantMax)
	}
	assertPaneTracksHandle(t, tt, a, 1920, "安全终端输出", wantMax)
	if err := tt.Click("消息"); err != nil || !tt.Focused("消息") {
		t.Fatalf("main composer lost pointer access at maximum width: %v", err)
	}
	if err := tt.Click("浏览器"); err != nil || workspaceActiveToolNow(a, a.Page()) != PaneBrowser {
		t.Fatalf("wide pane lost tool switching: %v", err)
	}
	if err := tt.Click("终端"); err != nil || workspaceActiveToolNow(a, a.Page()) != PaneTerminal {
		t.Fatalf("switch back to terminal: %v", err)
	}

	// 6. 在 1280×800 下用一次拖动跨过会话栏折叠阈值，再原路拖回。
	a.ResetPaneWidth()
	tt.Resize(1280, 800)
	shellAdvance(t, tt)
	start := paneResizeCenter(paneResizeHandleRect(t, tt))
	tt.PressButton(start, 0, 1)
	for _, dx := range []float32{-60, -95, -180, -475, -800, -180, -60, 0} {
		point := ui.Point{X: start.X + dx, Y: start.Y}
		tt.MoveTo(point)
		tt.Frame()
		want := min(328-dx, (1280-kitRailWidth-2*kitInsetGap)*0.8)
		assertPaneTracksHandle(t, tt, a, 1280, "安全终端输出", want)
		g := shellStateFor(a).geomNow(a, a.Page())
		if g.paneOverlay || g.folded != (want > 412) {
			t.Fatalf("drag %.1f: layout=%+v, want docked and fold only past 412", dx, g)
		}
	}
	tt.ReleaseButton(start, 0)
	shellAdvance(t, tt)
}

func assertPaneTracksHandle(t *testing.T, tt *ui.Tester, a *App, winWidth float32, panel string, width float32) {
	t.Helper()
	hr := paneResizeHandleRect(t, tt)
	pr := shellMustFind(t, tt, panel)
	if !paneResizeNear(pr.W, width) || !paneResizeNear(a.EffectivePaneWidth(winWidth), width) ||
		!paneResizeNear(hr.X+hr.W, pr.X) || !paneResizeNear(pr.X+pr.W, winWidth-kitInsetGap) {
		t.Fatalf("panel=%+v handle=%+v effective=%.1f, want width %.1f and adjoining handle", pr, hr, a.EffectivePaneWidth(winWidth), width)
	}
}

func TestPaneResizeDoubleClickReset(t *testing.T) {
	prefsFile := filepath.Join(t.TempDir(), "desktop-prefs.json")
	t.Setenv("MIO_DESKTOP_PREFS", prefsFile)

	a := NewApp()
	a.startAt(9)
	tt := ui.NewTester(a.View, 1920, 1080)
	defer tt.Close()
	tt.Frame()

	paneResizeDrag(t, tt, -120)
	if !paneResizeNear(a.PaneWidth(), kitPaneWidth+120) {
		t.Fatalf("dragged pane width = %.1f, want %d", a.PaneWidth(), kitPaneWidth+120)
	}

	// 双击分隔线重置为默认 328px。
	hr := paneResizeHandleRect(t, tt)
	tt.ClickCount(paneResizeCenter(hr), 2)
	shellAdvance(t, tt)
	if !paneResizeNear(a.PaneWidth(), kitPaneWidth) {
		t.Fatalf("after double-click reset: pane width = %.1f, want %d", a.PaneWidth(), kitPaneWidth)
	}

	// 重启后仍为默认宽度。
	a2 := NewApp()
	a2.startAt(9)
	if !paneResizeNear(a2.PaneWidth(), kitPaneWidth) {
		t.Fatalf("restarted after reset: pane width = %.1f, want %d", a2.PaneWidth(), kitPaneWidth)
	}
}

func TestPaneResizeResponsiveFoldOverlayNarrowZoomFull(t *testing.T) {
	a := NewApp()
	a.startAt(5) // 工程 Bot，可切换终端/浏览器全宽
	tt := ui.NewTester(a.View, 1920, 1080)
	defer tt.Close()
	tt.Frame()

	if !workspaceSelectTool(a, PaneTerminal) {
		t.Fatal("switch to terminal failed")
	}
	tt.Frame()

	// 拖动右栏到 480px。
	paneResizeDrag(t, tt, -152)
	if !paneResizeNear(a.PaneWidth(), 480) {
		t.Fatalf("pane width = %.1f, want 480", a.PaneWidth())
	}

	// 1. 手动折叠/展开侧栏，右栏宽度保留。
	a.ToggleFold()
	shellAdvance(t, tt)
	if !a.SidebarFolded() || !paneResizeNear(a.PaneWidth(), 480) {
		t.Fatalf("folded=%v paneWidth=%.1f, want true and 480", a.SidebarFolded(), a.PaneWidth())
	}
	a.ToggleFold()
	shellAdvance(t, tt)
	if a.SidebarFolded() || !paneResizeNear(a.PaneWidth(), 480) {
		t.Fatalf("unfolded=%v paneWidth=%.1f, want false and 480", !a.SidebarFolded(), a.PaneWidth())
	}

	// 2. 浮层模式（中宽 900×900）：右栏变为浮层，主区受保护且浮层可用。
	tt.Resize(900, 900)
	shellAdvance(t, tt)
	g900 := shellStateFor(a).geomNow(a, a.Page())
	if !g900.paneOverlay || !g900.paneShown || !paneResizeNear(g900.paneWidth, 480) {
		t.Fatalf("900px overlay=%v shown=%v width=%.1f, want true/true/480", g900.paneOverlay, g900.paneShown, g900.paneWidth)
	}

	// 3. 窄窗（390×796）单栏，再拉回 1920×1080，右栏保留 480px。
	tt.Resize(390, 796)
	shellAdvance(t, tt)
	if g390 := shellStateFor(a).geomNow(a, a.Page()); !g390.narrow {
		t.Fatalf("expected narrow layout at 390px")
	}
	tt.Resize(1920, 1080)
	shellAdvance(t, tt)
	if gBack := shellStateFor(a).geomNow(a, a.Page()); gBack.narrow || !paneResizeNear(gBack.paneWidth, 480) {
		t.Fatalf("back to 1920: narrow=%v width=%.1f, want false/480", gBack.narrow, gBack.paneWidth)
	}

	// 4. 全宽浮层（打开终端全屏再 Esc 关闭），右栏宽度保留。
	if err := tt.Click("全宽打开"); err != nil {
		t.Fatalf("open full terminal: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !paneResizeNear(a.PaneWidth(), 480) {
		t.Fatalf("after full-screen exit: pane width = %.1f, want 480", a.PaneWidth())
	}

	// 5. 缩放（125% 界面缩放），拖动仍精准跟手：窗口移动 40px 对应逻辑 DIP 增量 40/1.25 = 32。
	ap := appearanceFor(a)
	ap.SetZoomPercent(125)
	tt.Frame()
	paneResizeDrag(t, tt, -40)
	if !paneResizeNear(a.PaneWidth(), 512) {
		t.Fatalf("after drag under 125%% zoom: pane width = %.1f, want 512", a.PaneWidth())
	}
}

func TestPaneResizePersistAndRestartWithClientDir(t *testing.T) {
	tmp := t.TempDir()
	prefsFile := filepath.Join(tmp, "prefs.json")
	demoFile := filepath.Join(tmp, "desktop-demo.json")
	t.Setenv("MIO_DESKTOP_PREFS", prefsFile)
	t.Setenv("MIO_DEMO_PATH", demoFile)

	a1 := NewApp()
	a1.startAt(9)
	tt1 := ui.NewTester(a1.View, 1920, 1080)
	tt1.Frame()

	paneResizeDrag(t, tt1, -560)
	want := float32(kitPaneWidth + 560)
	if !paneResizeNear(a1.PaneWidth(), want) {
		t.Fatalf("a1 pane width = %.1f, want %.1f", a1.PaneWidth(), want)
	}
	tt1.Close()

	// 演示档不应被 UI 偏好写入。
	if _, err := os.Stat(demoFile); !os.IsNotExist(err) {
		t.Fatalf("demo file %q should not be created by UI preference persist", demoFile)
	}

	// 重启新实例后保留调整宽度。
	a2 := NewApp()
	a2.startAt(1)
	tt2 := ui.NewTester(a2.View, 1920, 1080)
	defer tt2.Close()
	tt2.Frame()
	if !paneResizeNear(a2.PaneWidth(), want) {
		t.Fatalf("a2 restarted pane width = %.1f, want %.1f", a2.PaneWidth(), want)
	}

	// 窗口变窄只钳位当前布局，不覆盖重启后恢复的宽度偏好。
	tt2.Resize(900, 800)
	shellAdvance(t, tt2)
	if w := a2.EffectivePaneWidth(900); !paneResizeNear(w, (900-52-16)*0.8-2) {
		t.Fatalf("floating content width = %.1f", w)
	}
	tt2.Resize(1920, 1080)
	shellAdvance(t, tt2)
	if !paneResizeNear(a2.EffectivePaneWidth(1920), want) {
		t.Fatal("wide preference not restored after returning to the wider window")
	}

	// 真实模式：MIO_CLIENT_DIR 优先于旧 UserConfigDir，且不落入旧 Demo 偏好。
	clientDir := filepath.Join(tmp, "real-client")
	legacyCfg := filepath.Join(tmp, "legacy-appdata")
	gotClient := shellPrefsPathFor(func(k string) string {
		if k == "MIO_CLIENT_DIR" {
			return clientDir
		}
		return ""
	}, false, false, func() (string, error) { return legacyCfg, nil })
	if wantClient := filepath.Join(clientDir, "desktop-prefs.json"); gotClient != wantClient {
		t.Fatalf("real mode prefs path = %q, want %q", gotClient, wantClient)
	}

	// 显式 MIO_DESKTOP_PREFS 仍优先用于样例与隔离测试。
	gotExplicit := shellPrefsPathFor(func(k string) string {
		switch k {
		case "MIO_DESKTOP_PREFS":
			return prefsFile
		case "MIO_CLIENT_DIR":
			return clientDir
		}
		return ""
	}, true, false, func() (string, error) { return legacyCfg, nil })
	if gotExplicit != prefsFile {
		t.Fatalf("explicit prefs path = %q, want %q", gotExplicit, prefsFile)
	}
}

func TestPaneResizeTerminalScrollNotBlocked(t *testing.T) {
	a := NewApp()
	a.startAt(5) // 工程 Bot
	rpsLongChat(a.Demo(), SessionBotMain)
	if !workspaceSelectTool(a, PaneTerminal) {
		t.Fatal("switch to terminal failed")
	}
	tt := ui.NewTester(a.View, 1920, 1080)
	defer tt.Close()
	tt.Frame()

	// 先拖动调整右栏宽度，确认调整后滚轮依然不被挡。
	paneResizeDrag(t, tt, -132)
	if !paneResizeNear(a.PaneWidth(), kitPaneWidth+132) {
		t.Fatalf("pane width = %.1f, want %d", a.PaneWidth(), kitPaneWidth+132)
	}

	hr := paneResizeHandleRect(t, tt)
	anchor := "长对话本地模拟回复，内容只存在本机内存中，不连接真实模型或服务。"

	// 1. 鼠标在主聊区（分隔线左侧）：滚轮正常滚动主聊。
	chatPt := ui.Point{X: hr.X - 180, Y: 420}
	if !rpsWheelScrolls(t, tt, chatPt, 300, anchor) {
		t.Fatalf("main chat wheel did not scroll after pane resize")
	}

	// 2. 鼠标在工程 Bot 终端右栏内（紧靠右栏左边界内侧 16px）：
	//    分隔线不得遮挡或吞掉终端滚轮，且不得误滚主聊。
	termInnerLeft := ui.Point{X: hr.X + hr.W + 16, Y: 420}
	if rpsWheelScrolls(t, tt, termInnerLeft, 300, anchor) {
		t.Fatalf("wheel inside terminal right pane scrolled main chat")
	}

	// 3. 当终端右栏内容可滚动时，终端内侧区域的滚轮必须能直接滚动内嵌终端内容。
	tt.Resize(1920, 320)
	shellAdvance(t, tt)
	termLine, ok := tt.Find("demo@local ~/app $ systemctl status pi-roam")
	if !ok {
		t.Fatalf("terminal line not found")
	}
	termPt := ui.Point{X: termLine.X + 12, Y: termLine.Y + termLine.H/2}
	if !rpsWheelScrolls(t, tt, termPt, -120, "demo@local ~/app $ systemctl status pi-roam") &&
		!rpsWheelScrolls(t, tt, termPt, 120, "demo@local ~/app $ systemctl status pi-roam") {
		t.Fatalf("wheel inside terminal right pane was blocked")
	}
}

func TestPaneResizeCapture212(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_212")
	if out == "" {
		return
	}
	a := NewApp()
	a.startAt(9) // 1920×1080 工程 Bot 终端右栏
	tt := ui.NewTester(a.View, 1920, 1080)
	defer tt.Close()
	tt.Frame()

	paneResizeDrag(t, tt, -132)
	hr := paneResizeHandleRect(t, tt)
	tt.MoveTo(paneResizeCenter(hr))
	tt.Frame()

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
