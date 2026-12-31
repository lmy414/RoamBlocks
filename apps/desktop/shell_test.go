package main

// Shell tests (#61). They build an App over a synthetic route table with their
// own pages and panels, so they exercise the real router, shell, kit and
// artwork without depending on which page files have been integrated yet.

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func shellTestPageLabel(page int) string { return "page-" + shellTwoDigits(page) }

func shellTwoDigits(n int) string {
	return string([]byte{byte('0' + (n/10)%10), byte('0' + n%10)})
}

// testShellRoutes registers all 18 pages as labeled boxes (page 02 also holds a
// text input to check the fold shortcut in a typing focus) and panels for the
// eleven panel pages of the design: tools pages 01/02/05/08/09/10/17 and
// self-titled pages 06/11/13/14.
func shellTestRoutes() routeTable {
	pages := map[int]pageDef{}
	for id := 1; id <= PageCount; id++ {
		p := id
		pages[p] = pageDef{
			id:    p,
			title: "Page " + shellTwoDigits(p),
			draw: func(a *App) {
				if p == 2 {
					val := a.Local("shell-test-input", func() any { return ui.NewSignal("") }).(*ui.Signal[string])
					ui.TextInput(val).Label("page-input")
				}
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
				)).Label(shellTestPageLabel(p))
			},
		}
	}
	panels := map[int]func(*App){}
	for _, p := range []int{1, 2, 5, 6, 8, 9, 10, 11, 13, 14, 17} {
		id := p
		panels[id] = func(a *App) {
			if id == 6 || id == 11 || id == 13 || id == 14 {
				// Self-titled panels draw their own 52px head.
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 16),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(palette(false).Line),
				)).Children(func() {
					ui.Textf("PANEL-OWN-HEAD-%02d", id)
				})
			}
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
			)).Label("panel-" + shellTwoDigits(id))
		}
	}
	// #137 owner (19) and workbench preferences (20) reuse the shell and
	// settings layout; register them so the rail and settings entries can open.
	for _, p := range []int{ownerPage, prefsPage} {
		id := p
		pages[id] = pageDef{
			id:    id,
			title: "Page " + shellTwoDigits(id),
			draw: func(a *App) {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
				)).Label(shellTestPageLabel(id))
			},
		}
	}
	return routeTable{pages: pages, panels: panels, shell: shellView}
}

func shellNewTest(t *testing.T, page, width, height int) (*App, *ui.Tester) {
	t.Helper()
	a := newApp(shellTestRoutes())
	a.startAt(page)
	tt := ui.NewTester(a.View, float32(width), float32(height))
	t.Cleanup(tt.Close)
	return a, tt
}

// saveChrome swaps the chrome callbacks for the test and restores whatever
// was registered before (for example #62's chrome in the merged package).
func shellSaveChrome(t *testing.T, top, tools func(*App)) {
	t.Helper()
	shellRegMu.Lock()
	prevTop, prevTools := shellTopChrome, shellToolsChrome
	shellTopChrome, shellToolsChrome = top, tools
	shellRegMu.Unlock()
	t.Cleanup(func() {
		shellRegMu.Lock()
		shellTopChrome, shellToolsChrome = prevTop, prevTools
		shellRegMu.Unlock()
	})
}

// saveOverlay registers fn for page and restores the previous registration.
func shellSaveOverlay(t *testing.T, page int, fn func(*App)) {
	t.Helper()
	shellRegMu.Lock()
	prev, had := shellOverlayFns[page]
	if fn == nil {
		delete(shellOverlayFns, page)
	} else {
		shellOverlayFns[page] = fn
	}
	shellRegMu.Unlock()
	t.Cleanup(func() {
		shellRegMu.Lock()
		if had {
			shellOverlayFns[page] = prev
		} else {
			delete(shellOverlayFns, page)
		}
		shellRegMu.Unlock()
	})
}

func shellTestTopChrome(a *App) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Padding(8, 12), s.Direction(s.Horizontal), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(palette(false).Line),
	)).Children(func() {
		ui.Text("TOP-CHROME")
	})
}

func shellTestToolsChrome(a *App) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Padding(8, 10), s.Direction(s.Horizontal), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(palette(false).Line),
	)).Children(func() {
		ui.Text("TOOLS-CHROME")
	})
}

func shellMustFind(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("element %q not found; texts %q", label, tt.Texts())
	}
	return r
}

func shellNear(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= 1.5
}

func shellWantWidth(t *testing.T, tt *ui.Tester, label string, want float32) {
	t.Helper()
	r := shellMustFind(t, tt, label)
	if !shellNear(r.W, want) {
		t.Errorf("%s width = %.1f, want %.1f (rect %+v)", label, r.W, want, r)
	}
}

func shellWantRect(t *testing.T, tt *ui.Tester, label string, x, y, w, h float32) {
	t.Helper()
	r := shellMustFind(t, tt, label)
	if !shellNear(r.X, x) || !shellNear(r.Y, y) || !shellNear(r.W, w) || !shellNear(r.H, h) {
		t.Errorf("%s rect = %+v, want x=%.1f y=%.1f w=%.1f h=%.1f", label, r, x, y, w, h)
	}
}

func shellAdvance(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Advance(750 * time.Millisecond)
}

// shellAdvanceTo moves the Tester's clock until the frame at start+elapsed
// is drawn. Advance ends with a frame 16ms after the time it moves to, so the
// caller asks for elapsed-16ms less than the gap to the frame.
func shellAdvanceTo(t *testing.T, tt *ui.Tester, start time.Time, elapsed time.Duration) {
	t.Helper()
	want := start.Add(elapsed)
	now := tt.Now()
	if !want.After(now) {
		return
	}
	d := want.Sub(now) - 16*time.Millisecond
	if d < 0 {
		d = 0
	}
	tt.Advance(d)
	if got := tt.Now(); !got.Equal(want) {
		t.Fatalf("tester clock = %v, want %v", got.Sub(start), want.Sub(start))
	}
}

// shellSidebarWidth reads the sidebar's current width from the rendered
// frame: on page 1 the main card (and its page-01 content) starts at the rail
// plus the sidebar width.
func shellSidebarWidth(t *testing.T, tt *ui.Tester) float32 {
	t.Helper()
	r, ok := tt.Find(shellTestPageLabel(1))
	if !ok {
		t.Fatalf("page-01 not found; texts %q", tt.Texts())
	}
	return r.X - kitRailWidth
}

// shellSidebarAlpha estimates the sidebar content's opacity from the rendered
// frame: the inner column paints a 1px hairline at x=52 over the page-1 ground
// (#F3F3F7), so its red channel goes from ground (opacity 0) to openLine
// (opacity 1). Once the sidebar is fully closed the main card covers x=52, so
// the value is reported as 0; only meaningful while the sidebar still covers
// x=53 (clearly open or fading).
func shellSidebarAlpha(t *testing.T, tt *ui.Tester, openLine, ground uint8) float32 {
	t.Helper()
	img := tt.Image()
	line := img.RGBAAt(kitRailWidth, 450).R
	g := img.RGBAAt(kitRailWidth+1, 450).R
	if g != ground || openLine >= ground {
		return 0
	}
	a := float32(g-line) / float32(g-openLine)
	if a < 0 {
		return 0
	}
	if a > 1 {
		return 1
	}
	return a
}

func shellSidebarLine(t *testing.T, tt *ui.Tester) (openLine, ground uint8) {
	t.Helper()
	img := tt.Image()
	openLine = img.RGBAAt(kitRailWidth, 450).R
	ground = img.RGBAAt(kitRailWidth+1, 450).R
	if openLine >= ground {
		t.Fatalf("open sidebar hairline %d should be darker than ground %d", openLine, ground)
	}
	return openLine, ground
}

// TestShellDesktopLayout checks the 1440×900 desktop shell: rail, sidebar,
// main card, right card with tools header (fallback when #62 is absent), the
// page content inside the main card, and the fold button.
func TestShellDesktopLayout(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	if a.Page() != 1 {
		t.Fatalf("page = %d, want 1", a.Page())
	}
	if !a.HasPanel() || !a.PanelOpen() {
		t.Fatalf("panel should start open on page 1")
	}
	// Rail and sidebar labels.
	for _, want := range []string{"收起侧栏", "对话", "看板", "定时", "记忆", "版本更新", "设置", "站长", "搜索", "Mio", "项目 Bots", "RoamBlocks 工程 Bot", "统筹", "开发 · 侧栏重构", "独立审查 · #14", "新建项目 Bot"} {
		if !tt.HasText(want) && !tt.HasExactText(want) {
			// Buttons carry their names as accessibility labels, not text.
			if _, ok := tt.Find(want); !ok {
				t.Errorf("missing shell element %q; texts %q", want, tt.Texts())
			}
		}
	}
	// Main card and page content: stage 1440-52-240=1148, minus 8 right
	// padding, 8 gap and 328 pane -> 804; height 900-16-52 header = 832.
	shellWantRect(t, tt, "page-01", 292, 60, 804, 832)
	// Right card: 328 wide at x 1104, 8..892; panel body below the fallback
	// 52px tools header.
	shellWantRect(t, tt, "panel-01", 1104, 60, 328, 832)
	// Fallback tools header close button and top pane toggle exist.
	if _, ok := tt.Find("收起右侧栏"); !ok {
		t.Errorf("fallback pane close button missing")
	}
	if _, ok := tt.Find("切换右侧面板"); !ok {
		t.Errorf("fallback pane toggle missing")
	}
	if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
		t.Errorf("untracked %v owned writes %v", u, w)
	}

	// 站长 opens the real owner page 19 (#137) and returns to page 1.
	if err := tt.Click("站长"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page = %d after pressing 站长, want %d", a.Page(), ownerPage)
	}
	if _, ok := tt.Find("page-19"); !ok {
		t.Errorf("owner page content missing")
	}
	a.GoTo(1)
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("page = %d after returning to workspace, want 1", a.Page())
	}

	// Closing the panel restores the main card width to what it is on a page
	// without a panel: 1440-52-240-8 padding = 1140 (no stray 8px gap).
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if a.PanelOpen() {
		t.Fatalf("PanelOpen should be false after closing")
	}
	shellWantWidth(t, tt, "page-01", 1140)

	// Toggling from the fallback top header opens it again.
	if err := tt.Click("切换右侧面板"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if !a.PanelOpen() {
		t.Fatalf("PanelOpen should be true after toggling")
	}
	shellWantWidth(t, tt, "page-01", 804)

	// Folding the sidebar by its rail button widens the main card by 240.
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if !a.SidebarFolded() {
		t.Fatalf("SidebarFolded should be true after folding")
	}
	shellWantWidth(t, tt, "page-01", 1044)
	if _, ok := tt.Find("展开侧栏"); !ok {
		t.Errorf("fold button should announce 展开侧栏 once folded")
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if a.SidebarFolded() {
		t.Fatalf("SidebarFolded should be false after unfolding")
	}
	shellWantWidth(t, tt, "page-01", 804)
}

// TestShellChromeAndPanels checks the #62 chrome slots and the tools/self-titled
// panel split across pages.
func TestShellChromeAndPanels(t *testing.T) {
	shellSaveChrome(t, shellTestTopChrome, shellTestToolsChrome)
	a, tt := shellNewTest(t, 1, 1440, 900)
	for page := 1; page <= 17; page++ {
		if page != a.Page() {
			a.GoTo(page)
			tt.Frame()
		}
		wantTop := !isSettingsPage(page)
		if got := tt.HasText("TOP-CHROME"); got != wantTop {
			t.Errorf("page %d: TOP-CHROME = %v, want %v", page, got, wantTop)
		}
		wantTools := shellPageHasTools(page)
		if got := tt.HasText("TOOLS-CHROME"); got != wantTools {
			t.Errorf("page %d: TOOLS-CHROME = %v, want %v", page, got, wantTools)
		}
		if isSettingsPage(page) {
			if !tt.HasText("设置") {
				t.Errorf("page %d: settings header title missing", page)
			}
		} else if tt.HasText("通用") {
			t.Errorf("page %d: settings navigation should be gone", page)
		}
		// Self-titled panel pages draw their own title bar.
		own := page == 6 || page == 11 || page == 13 || page == 14
		wantOwn := "PANEL-OWN-HEAD-" + shellTwoDigits(page)
		if got := tt.HasText(wantOwn); got != own {
			t.Errorf("page %d: %s = %v, want %v", page, wantOwn, got, own)
		}
		if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
			t.Fatalf("page %d: untracked %v owned writes %v", page, u, w)
		}
	}
	// Page 18 is never wrapped by the shell.
	a.GoTo(18)
	tt.Frame()
	if _, ok := tt.Find("page-18"); !ok {
		t.Errorf("page 18 content missing")
	}
	for _, gone := range []string{"收起侧栏", "搜索", "返回工作台", "TOP-CHROME", "TOOLS-CHROME"} {
		if _, ok := tt.Find(gone); ok {
			t.Errorf("page 18 should have no shell element %q", gone)
		}
	}
	if texts := tt.Texts(); len(texts) != 1 || texts[0] != "page-18" {
		t.Errorf("page 18 texts = %q, want only its own content", texts)
	}
}

// TestShellOverlay checks registerOverlay: a page's overlay covers the whole
// window above the shell without clipping, and disappears on other pages.
func TestShellOverlay(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	calls := map[int]int{}
	overlay := func(page int) func(*App) {
		return func(a *App) {
			calls[page]++
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
			)).Label("test-overlay-" + shellTwoDigits(page))
		}
	}
	shellSaveOverlay(t, 8, overlay(8))
	shellSaveOverlay(t, 12, overlay(12))

	a, tt := shellNewTest(t, 1, 1440, 900)
	if _, ok := tt.Find("test-overlay-08"); ok {
		t.Fatalf("overlay 08 should not show on page 1")
	}
	a.GoTo(8)
	tt.Frame()
	shellWantRect(t, tt, "test-overlay-08", 0, 0, 1440, 900)
	// The shell stays beneath the overlay.
	if _, ok := tt.Find("page-08"); !ok {
		t.Errorf("page 08 content should stay beneath its overlay")
	}
	a.GoTo(12)
	tt.Frame()
	shellWantRect(t, tt, "test-overlay-12", 0, 0, 1440, 900)
	if _, ok := tt.Find("test-overlay-08"); ok {
		t.Errorf("overlay 08 should be gone on page 12")
	}
	a.GoTo(2)
	tt.Frame()
	if _, ok := tt.Find("test-overlay-12"); ok {
		t.Errorf("overlay 12 should be gone on page 2")
	}
}

// TestShellOverlayDismiss checks the floating right card at a narrow desktop
// width (920×760, page 11): self-titled panels 06/11/13/14 get a visible close
// control just outside the card, Escape closes it, a press on the uncovered
// stage closes it, and the main header toggle reopens it. The side-by-side
// layout (1440) keeps no extra close control.
func TestShellOverlayDismiss(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	for _, page := range []int{6, 11, 13, 14} {
		a, tt := shellNewTest(t, page, 920, 760)
		if !a.PanelOpen() {
			t.Fatalf("page %d: panel should start open", page)
		}
		// The main card fills the stage (920-52-8 = 860) and the page content
		// sits below the 52px header (y=60, h=760-16-52=692).
		shellWantRect(t, tt, shellTestPageLabel(page), 52, 60, 860, 692)
		// The floating card sits 8px from the top, right and bottom: x = 920-8-328
		// = 584, y = 8, h = 744, with a 1px border; the self-drawn 52px head
		// leaves the panel body at x 585, y 61, 326×690.
		shellWantRect(t, tt, "panel-"+shellTwoDigits(page), 585, 61, 326, 690)
		// The visible close control floats outside the card, 8px to its left.
		closeRect, ok := tt.Find("收起右侧面板")
		if !ok {
			t.Fatalf("page %d: floating close control missing", page)
		}
		if !shellNear(closeRect.X, 540) || !shellNear(closeRect.Y, 16) || !shellNear(closeRect.W, 36) || !shellNear(closeRect.H, 36) {
			t.Errorf("page %d: close control rect = %+v, want x=540 y=16 36×36", page, closeRect)
		}
		// It closes the panel. With the floating card gone, the auto-folded
		// sidebar comes back at 920 (920-52-240-8 = 620 >= 560), so the main
		// card is 920-52-240-8 = 620 wide as on any other page without a panel.
		if err := tt.Click("收起右侧面板"); err != nil {
			t.Fatalf("page %d: click floating close: %v", page, err)
		}
		shellAdvance(t, tt)
		if a.PanelOpen() {
			t.Fatalf("page %d: panel should be closed after the floating close control", page)
		}
		shellWantWidth(t, tt, shellTestPageLabel(page), 620)
		// The main header toggle reopens it at once.
		if err := tt.Click("切换右侧面板"); err != nil {
			t.Fatalf("page %d: click header toggle: %v", page, err)
		}
		shellAdvance(t, tt)
		if !a.PanelOpen() {
			t.Fatalf("page %d: header toggle should reopen the floating card", page)
		}

		// Escape closes the floating card.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.PanelOpen() {
			t.Fatalf("page %d: Escape should close the floating card", page)
		}
		// Reopen, then press the uncovered stage to the left of the card.
		if err := tt.Click("切换右侧面板"); err != nil {
			t.Fatalf("page %d: reopen: %v", page, err)
		}
		shellAdvance(t, tt)
		if !a.PanelOpen() {
			t.Fatalf("page %d: reopen expected", page)
		}
		tt.ClickAt(ui.Point{X: 200, Y: 300})
		tt.Frame()
		if a.PanelOpen() {
			t.Fatalf("page %d: press outside the floating card should close it", page)
		}
	}

	// Side-by-side at 1440 on page 11 keeps the design: no floating close
	// control appears next to the card.
	a, tt := shellNewTest(t, 11, 1440, 900)
	if !a.PanelOpen() {
		t.Fatalf("page 11 panel should be open at 1440")
	}
	if err := tt.Click("收起右侧面板"); err == nil {
		t.Errorf("side-by-side page 11 should have no floating close control")
	}
}

// TestShellSettingsNavigation checks the settings sidebar and header of pages
// 07/15/16.
func TestShellSettingsNavigation(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 7, 1440, 900)
	for _, want := range []string{"通用", "外观与快捷键", "服务器与登录", "版本与更新", "站长菜单", "模型与额度", "模型供应商", "角色与推理", "用量与预算", "工作区", "Bot 与权限", "渠道与监听"} {
		if !tt.HasText(want) {
			t.Errorf("settings sidebar missing %q", want)
		}
	}
	if _, ok := tt.Find("返回工作台"); !ok {
		t.Errorf("settings sidebar missing 返回工作台")
	}
	// Settings pages have no right card even if a panel were registered.
	if _, ok := tt.Find("panel-07"); ok {
		t.Errorf("settings page 7 should not show a right card")
	}

	// Header back-to-workspace and sidebar back row both go to page 1; click
	// the sidebar row (first in tree order).
	if err := tt.Click("返回工作台"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("page = %d after 返回工作台, want 1", a.Page())
	}

	// Rail 设置 goes to page 7.
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 7 {
		t.Fatalf("page = %d after rail 设置, want 7", a.Page())
	}
	// #137 makes 外观与快捷键 lead to the workbench preferences page and
	// 站长菜单 lead to the owner page; no settings row stays unavailable.
	if tt.HasText("未开放") {
		t.Errorf("settings rows should all be open; texts %q", tt.Texts())
	}
	if err := tt.Click("外观与快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != prefsPage {
		t.Fatalf("page = %d after 外观与快捷键, want %d", a.Page(), prefsPage)
	}
	if _, ok := tt.Find("page-20"); !ok {
		t.Errorf("workbench preferences page content missing")
	}
	a.GoTo(7)
	tt.Frame()
	if err := tt.Click("站长菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page = %d after 站长菜单, want %d", a.Page(), ownerPage)
	}
	a.GoTo(7)
	tt.Frame()
	// The remaining settings rows lead to existing design pages.
	steps := []struct {
		label string
		want  int
	}{
		{"Bot 与权限", 12},
		{"版本与更新", 14},
		{"用量与预算", 15},
		{"渠道与监听", 16},
	}
	for _, step := range steps {
		if a.Page() != 7 {
			a.GoTo(7)
			tt.Frame()
		}
		if err := tt.Click(step.label); err != nil {
			t.Fatalf("click %q: %v", step.label, err)
		}
		tt.Frame()
		if a.Page() != step.want {
			t.Fatalf("page = %d after %s, want %d", a.Page(), step.label, step.want)
		}
	}
	// 用量与预算 targets 15 without stealing the highlight from 模型供应商,
	// and 服务器与登录 still leads to 16.
	a.GoTo(7)
	tt.Frame()
	if err := tt.Click("模型供应商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 15 {
		t.Fatalf("page = %d after 模型供应商, want 15", a.Page())
	}
	if err := tt.Click("服务器与登录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 16 {
		t.Fatalf("page = %d after 服务器与登录, want 16", a.Page())
	}
	if _, ok := tt.Find("page-16"); !ok {
		t.Errorf("page 16 content missing")
	}
}

// TestShellPanelResetOnPageChange checks that the right card resets to open
// when navigating to another page.
func TestShellPanelResetOnPageChange(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	a.TogglePanel()
	tt.Frame()
	if a.PanelOpen() {
		t.Fatalf("panel should be closed on page 1")
	}
	a.GoTo(6)
	tt.Frame()
	if !a.PanelOpen() {
		t.Fatalf("panel should reset to open on page 6")
	}
	a.TogglePanel()
	tt.Frame()
	if a.PanelOpen() {
		t.Fatalf("panel should be closed on page 6")
	}
	a.GoTo(1)
	tt.Frame()
	if !a.PanelOpen() {
		t.Fatalf("panel should reset to open when returning to page 1")
	}
	// A double toggle closes and reopens.
	a.TogglePanel()
	a.TogglePanel()
	tt.Frame()
	if !a.PanelOpen() {
		t.Fatalf("double toggle should leave the panel open")
	}
	// Toggling a page without a panel does nothing.
	a.GoTo(7)
	tt.Frame()
	if a.PanelOpen() {
		t.Fatalf("settings page has no panel")
	}
	a.TogglePanel()
	if a.PanelOpen() {
		t.Fatalf("TogglePanel on a page without a panel should do nothing")
	}
}

// TestShellNarrowAndResponsive checks the width linkage: auto-fold below
// 1196px, the floating right card below 956px, and the <=768px layout with
// the bottom bar and drawer.
func TestShellNarrowAndResponsive(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	// 1024: the pane open leaves the main card under 560 (1024-52-240-328-16
	// = 388), so the sidebar folds itself; main card gets 1024-52-8-328-8=628.
	tt.Resize(1024, 900)
	shellAdvance(t, tt)
	if !a.SidebarFolded() {
		t.Errorf("sidebar should auto-fold at 1024 with the pane open")
	}
	shellWantWidth(t, tt, "page-01", 628)
	// Closing the panel restores the auto-folded sidebar and, with the closed
	// pane out of flow, the main card fills the stage: 1024-52-240-8 = 724.
	a.TogglePanel()
	shellAdvance(t, tt)
	if a.SidebarFolded() {
		t.Errorf("sidebar should restore when the panel closes")
	}
	shellWantWidth(t, tt, "page-01", 724)
	a.TogglePanel()
	shellAdvance(t, tt)

	// 900: 900-52-328-16 = 504 < 560, so the right card floats over the
	// stage; the main card fills the stage: 900-52-8 = 840 (the page content
	// sits below its 52px header: y=60, h=832). The floating card sits 8px
	// from the right edge: x = 900-8-328 = 564, y = 8, h = 884; its 1px border
	// leaves 326x830 for the panel body under the 52px tools header.
	tt.Resize(900, 900)
	shellAdvance(t, tt)
	shellWantRect(t, tt, "page-01", 52, 60, 840, 832)
	shellWantRect(t, tt, "panel-01", 565, 61, 326, 830)

	// Back to 1440 restores the usual layout.
	tt.Resize(1440, 900)
	shellAdvance(t, tt)
	shellWantRect(t, tt, "page-01", 292, 60, 804, 832)

	// Narrow: 700x800, rail and sidebar gone, page fills the card above the
	// 56px bottom bar.
	tt.Resize(700, 800)
	tt.Frame()
	if _, ok := tt.Find("收起侧栏"); ok {
		t.Errorf("rail should be hidden at 700px")
	}
	if _, ok := tt.Find("搜索"); ok {
		t.Errorf("sidebar should be hidden at 700px")
	}
	if _, ok := tt.Find("panel-01"); ok {
		t.Errorf("right card should be hidden at 700px")
	}
	shellWantRect(t, tt, "page-01", 0, 52, 700, 800-52-shellMobileBarH)
	for _, tab := range []string{"对话", "看板", "定时", "记忆", "设置"} {
		if _, ok := tt.Find(tab); !ok {
			t.Errorf("bottom bar missing %q", tab)
		}
	}
	if _, ok := tt.Find("打开导航菜单"); !ok {
		t.Errorf("narrow header missing menu button")
	}

	// Drawer opens at 84vw capped to 360px (700*0.84=588 -> 360), closes on
	// Escape and returns the focus; scrim presses close it too.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatalf("drawer should be open after the menu button")
	}
	if _, ok := tt.Find("关闭菜单"); !ok {
		t.Errorf("drawer missing close button")
	}
	if !tt.HasText("会话") {
		t.Errorf("drawer missing 会话 group; texts %q", tt.Texts())
	}
	// The drawer panel itself is 360 wide on the left.
	drawerRow := shellMustFind(t, tt, "RoamBlocks 工程 Bot")
	wantDrawerRowW := float32(360 - 24)
	if !shellNear(drawerRow.W, wantDrawerRowW) {
		t.Errorf("drawer row width = %.1f, want %.1f", drawerRow.W, wantDrawerRowW)
	}
	if !shellNear(drawerRow.X, 12) {
		t.Errorf("drawer row x = %.1f, want 12", drawerRow.X)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatalf("Escape should close the drawer")
	}
	// Reopen and click the scrim to the right of the drawer.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.ClickAt(ui.Point{X: 680, Y: 400})
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatalf("pressing the scrim should close the drawer")
	}
	// Navigating from a drawer row closes the drawer.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("独立审查 · #14"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatalf("navigating from the drawer should close it")
	}
	if a.Page() != 3 {
		t.Fatalf("page = %d after drawer row, want 3", a.Page())
	}
	// Opening the drawer and widening past 768 closes it.
	tt.Resize(700, 800)
	tt.Frame()
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Resize(1000, 800)
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatalf("widening past 768 should close the drawer")
	}
}

// TestShellShortcutAndInputFocus checks Ctrl+\ folding and that a focused text
// field keeps the chord (the design ignores editable targets and IME).
func TestShellShortcutAndInputFocus(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	tt.Key(ui.Ctrl, ui.KeyBackslash)
	tt.Frame()
	if !a.SidebarFolded() {
		t.Fatalf("Ctrl+\\ should fold the sidebar")
	}
	tt.Key(ui.Ctrl, ui.KeyBackslash)
	tt.Frame()
	if a.SidebarFolded() {
		t.Fatalf("Ctrl+\\ again should unfold the sidebar")
	}
	// With the text field focused, the chord is left alone.
	a.GoTo(2)
	tt.Frame()
	if err := tt.Focus("page-input"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyBackslash)
	tt.Frame()
	if a.SidebarFolded() {
		t.Fatalf("Ctrl+\\ in a text input should be ignored")
	}
	// Shortcut still works outside the field once focus moves on.
	tt.ClickAt(ui.Point{X: 400, Y: 300})
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyBackslash)
	tt.Frame()
	if !a.SidebarFolded() {
		t.Fatalf("Ctrl+\\ should fold again after leaving the field")
	}
}

// TestShellFoldPersists checks the manual fold preference across App
// instances through the isolated MIO_DESKTOP_PREFS file.
func TestShellFoldPersists(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	t.Setenv("MIO_DESKTOP_PREFS", path)

	readFolded := func() bool {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read prefs: %v", err)
		}
		var prefs shellPrefs
		if err := json.Unmarshal(data, &prefs); err != nil {
			t.Fatalf("decode prefs: %v", err)
		}
		return prefs.SidebarFolded
	}

	a1, tt1 := shellNewTest(t, 1, 1440, 900)
	if a1.SidebarFolded() {
		t.Fatalf("first launch should start unfolded")
	}
	if err := tt1.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt1)
	if !a1.SidebarFolded() || !readFolded() {
		t.Fatalf("folding should be persisted; folded=%v file=%v", a1.SidebarFolded(), readFolded())
	}

	// A fresh App (as a new launch) reads the preference back.
	a2, tt2 := shellNewTest(t, 1, 1440, 900)
	if !a2.SidebarFolded() {
		t.Fatalf("second launch should restore the folded sidebar")
	}
	shellWantWidth(t, tt2, "page-01", 1044)
	if _, ok := tt2.Find("展开侧栏"); !ok {
		t.Errorf("restored folded state should show 展开侧栏")
	}
	if err := tt2.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt2)
	if a2.SidebarFolded() || readFolded() {
		t.Fatalf("unfolding should persist; folded=%v file=%v", a2.SidebarFolded(), readFolded())
	}
	a3, _ := shellNewTest(t, 1, 1440, 900)
	if a3.SidebarFolded() {
		t.Fatalf("third launch should restore the unfolded sidebar")
	}
}

// TestShellPrefsIsolation checks that tests and capture runs never resolve a
// real user preference file.
func TestShellPrefsIsolation(t *testing.T) {
	if got := shellPrefsPath(); got != "" {
		t.Errorf("test binary prefs path = %q, want empty (in-memory)", got)
	}
	if !shellArgsCapture([]string{"-capture", "out.png"}) || !shellArgsCapture([]string{"--capture=out.png"}) {
		t.Errorf("capture args should be detected")
	}
	if shellArgsCapture([]string{"-page", "1"}) {
		t.Errorf("normal window args must not look like capture mode")
	}
	t.Setenv("MIO_DESKTOP_PREFS", filepath.Join(t.TempDir(), "custom.json"))
	if got, want := shellPrefsPath(), os.Getenv("MIO_DESKTOP_PREFS"); got != want {
		t.Errorf("override prefs path = %q, want %q", got, want)
	}
}

// TestShellAutoFoldOverride checks that expanding an auto-folded sidebar works
// by hand until the width or panel changes.
func TestShellPanelAutoFoldOverride(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	tt.Resize(1024, 900)
	shellAdvance(t, tt)
	if !a.SidebarFolded() {
		t.Fatalf("auto-fold expected at 1024")
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if a.SidebarFolded() {
		t.Fatalf("manual expand should override the auto fold")
	}
	// The sidebar (240) now shows; main card = 1024-52-240-8-328-8 = 388.
	shellWantWidth(t, tt, "page-01", 388)
	// Toggling the panel re-evaluates the auto layout and folds again.
	a.TogglePanel()
	shellAdvance(t, tt)
	a.TogglePanel()
	shellAdvance(t, tt)
	if !a.SidebarFolded() {
		t.Fatalf("panel toggle should clear the manual override")
	}
	// A width change also clears it.
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvance(t, tt)
	if a.SidebarFolded() {
		t.Fatalf("manual expand expected")
	}
	tt.Resize(1026, 900)
	shellAdvance(t, tt)
	if !a.SidebarFolded() {
		t.Fatalf("resize should clear the manual override")
	}
}

// TestShellSidebarMotionTiming checks the v12 sidebar motion rules on page 1
// (light, 1440×900): folding fades the content out over 220ms from 0ms delay
// with cubic-bezier(0.4, 0, 1, 1) while the width keeps its 580ms inset curve;
// unfolding waits 260ms then fades in over 240ms while opening; the fold
// button keeps the focus and stays put, and the folded sidebar leaves the
// accessibility tree at once.
func TestShellSidebarMotionTiming(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	openLine, ground := shellSidebarLine(t, tt)
	alpha := func() float32 { return shellSidebarAlpha(t, tt, openLine, ground) }
	width := func() float32 { return shellSidebarWidth(t, tt) }

	if err := tt.Focus("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("收起侧栏") {
		t.Fatalf("fold button should take the focus")
	}
	foldBtn := shellMustFind(t, tt, "收起侧栏")

	// Fold: fade out starts at once (no delay) and ends by 220ms.
	foldStart := tt.Now()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("展开侧栏") {
		t.Errorf("fold button should keep the focus when folded")
	}
	if !a.SidebarFolded() {
		t.Errorf("sidebar should be folded after clicking 收起侧栏")
	}
	if r, ok := tt.Find("展开侧栏"); !ok || !shellNear(r.X, foldBtn.X) || !shellNear(r.Y, foldBtn.Y) || !shellNear(r.W, foldBtn.W) || !shellNear(r.H, foldBtn.H) {
		t.Errorf("fold button moved while folding: %+v, want %+v", r, foldBtn)
	}
	if _, ok := tt.AccessNamed("搜索"); ok {
		t.Errorf("folded sidebar should leave the accessibility tree at once")
	}

	shellAdvanceTo(t, tt, foldStart, 112*time.Millisecond)
	if got := alpha(); got < 0.50 || got > 0.82 {
		t.Errorf("fold at 112ms: content opacity %.2f, want ~0.67 (220ms from 0ms, not after a 260ms delay)", got)
	}
	if w := width(); w < 50 || w > 150 {
		t.Errorf("fold at 112ms: sidebar width %.1f, want mid-way on the 580ms curve (~115)", w)
	}

	shellAdvanceTo(t, tt, foldStart, 224*time.Millisecond)
	if got := alpha(); got > 0.06 {
		t.Errorf("fold at 224ms: content opacity %.2f, want faded out by 220ms", got)
	}
	if w := width(); w < 8 || w > 48 {
		t.Errorf("fold at 224ms: sidebar width %.1f, want still narrowing on the 580ms curve (~25)", w)
	}

	shellAdvanceTo(t, tt, foldStart, 640*time.Millisecond)
	if w := width(); w > 1.5 {
		t.Errorf("fold settled: sidebar width %.1f, want 0", w)
	}
	shellWantWidth(t, tt, "page-01", 1044)
	if !tt.Focused("展开侧栏") {
		t.Errorf("fold button should still have the focus after settling folded")
	}
	if !a.SidebarFolded() {
		t.Errorf("sidebar should stay folded after settling")
	}

	// Unfold: 260ms delay, then 240ms fade in with the inset curve, while the
	// width opens over 580ms.
	unfoldStart := tt.Now()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("收起侧栏") {
		t.Errorf("fold button should keep the focus when unfolding")
	}
	if _, ok := tt.AccessNamed("搜索"); !ok {
		t.Errorf("unfolded sidebar should return to the accessibility tree at once")
	}

	shellAdvanceTo(t, tt, unfoldStart, 240*time.Millisecond)
	if got := alpha(); got > 0.06 {
		t.Errorf("unfold at 240ms: content opacity %.2f, want still hidden during the 260ms delay", got)
	}
	if w := width(); w < 190 || w > 230 {
		t.Errorf("unfold at 240ms: sidebar width %.1f, want opening on the 580ms curve (~219)", w)
	}

	shellAdvanceTo(t, tt, unfoldStart, 288*time.Millisecond)
	if got := alpha(); got < 0.18 || got > 0.58 {
		t.Errorf("unfold at 288ms: content opacity %.2f, want ~0.33 (fade started after 260ms)", got)
	}

	shellAdvanceTo(t, tt, unfoldStart, 384*time.Millisecond)
	if got := alpha(); got < 0.85 {
		t.Errorf("unfold at 384ms: content opacity %.2f, want near 0.96 (240ms inset fade)", got)
	}

	shellAdvanceTo(t, tt, unfoldStart, 640*time.Millisecond)
	if got := alpha(); got < 0.96 {
		t.Errorf("unfold settled: content opacity %.2f, want 1", got)
	}
	if w := width(); !shellNear(w, 240) {
		t.Errorf("unfold settled: sidebar width %.1f, want 240", w)
	}
	shellWantWidth(t, tt, "page-01", 804)
	if !tt.Focused("收起侧栏") {
		t.Errorf("fold button should still have the focus after settling open")
	}
	if a.SidebarFolded() {
		t.Errorf("sidebar should be unfolded after settling")
	}
	if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
		t.Errorf("untracked %v owned writes %v", u, w)
	}
}

// TestShellSidebarReducedMotion checks the reduced-motion sidebar rules: the
// width jumps at once with no sliding, and the content fades over 150ms ease
// (no delay) both ways.
func TestShellSidebarReducedMotion(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	_, tt := shellNewTest(t, 1, 1440, 900)
	openLine, ground := shellSidebarLine(t, tt)
	alpha := func() float32 { return shellSidebarAlpha(t, tt, openLine, ground) }
	width := func() float32 { return shellSidebarWidth(t, tt) }

	tt.SetReduceMotion(true)
	tt.Frame()
	if err := tt.Focus("收起侧栏"); err != nil {
		t.Fatal(err)
	}

	// Fold: width jumps to 0 at once (nothing slides or scales).
	foldStart := tt.Now()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if w := width(); w > 0.5 {
		t.Errorf("reduce-motion fold width = %.1f right after click, want 0 at once", w)
	}
	if !tt.Focused("展开侧栏") {
		t.Errorf("reduce-motion fold should keep the focus")
	}
	if _, ok := tt.AccessNamed("搜索"); ok {
		t.Errorf("reduce-motion folded sidebar should be hidden from assistive technology at once")
	}
	shellAdvanceTo(t, tt, foldStart, 192*time.Millisecond)
	if w := width(); w > 0.5 {
		t.Errorf("reduce-motion fold width = %.1f later, want 0", w)
	}

	// Unfold: width jumps to 240 at once and the fade runs 150ms ease from
	// the first frame with no delay.
	unfoldStart := tt.Now()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if w := width(); !shellNear(w, 240) {
		t.Errorf("reduce-motion unfold width = %.1f right after click, want 240 at once", w)
	}
	if got := alpha(); got < 0.04 || got > 0.32 {
		t.Errorf("reduce-motion unfold at first frame: content opacity %.2f, want ~0.11 (150ms ease, no delay)", got)
	}

	shellAdvanceTo(t, tt, unfoldStart, 48*time.Millisecond)
	if got := alpha(); got < 0.38 || got > 0.72 {
		t.Errorf("reduce-motion unfold at 48ms: content opacity %.2f, want ~0.55 (150ms ease)", got)
	}
	shellAdvanceTo(t, tt, unfoldStart, 112*time.Millisecond)
	if got := alpha(); got < 0.88 {
		t.Errorf("reduce-motion unfold at 112ms: content opacity %.2f, want ~0.94 of the 150ms fade (not a 220ms one)", got)
	}
	shellAdvanceTo(t, tt, unfoldStart, 160*time.Millisecond)
	if got := alpha(); got < 0.96 {
		t.Errorf("reduce-motion unfold at 160ms: content opacity %.2f, want 1", got)
	}
	if w := width(); !shellNear(w, 240) {
		t.Errorf("reduce-motion unfold width = %.1f, want 240", w)
	}
	if !tt.Focused("收起侧栏") {
		t.Errorf("reduce-motion unfold should keep the focus")
	}
}

// TestShellSidebarRapidToggle checks switching directions mid-motion: the
// width retargets from where it is, the fade settles at the final state, focus
// stays on the fold button, and reversing before the unfold delay ends leaves
// the sidebar folded with no stuck opacity or width.
func TestShellSidebarRapidToggle(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	a, tt := shellNewTest(t, 1, 1440, 900)
	openLine, ground := shellSidebarLine(t, tt)
	alpha := func() float32 { return shellSidebarAlpha(t, tt, openLine, ground) }
	width := func() float32 { return shellSidebarWidth(t, tt) }
	if err := tt.Focus("收起侧栏"); err != nil {
		t.Fatal(err)
	}

	// Fold, then reverse to unfold in the middle of the fade-out.
	foldStart := tt.Now()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvanceTo(t, tt, foldStart, 112*time.Millisecond)
	if got := alpha(); got < 0.45 || got > 0.85 {
		t.Fatalf("before reversing: content opacity %.2f, want mid fade-out (~0.67)", got)
	}
	unfoldStart := tt.Now()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("收起侧栏") {
		t.Errorf("reversing mid-fold should keep the focus on the fold button")
	}
	shellAdvanceTo(t, tt, unfoldStart, 112*time.Millisecond)
	if w := width(); w < 120 || w > 235 {
		t.Errorf("width after reversing mid-fold = %.1f, want retargeted from where it was (~180)", w)
	}
	shellAdvanceTo(t, tt, unfoldStart, 800*time.Millisecond)
	if a.SidebarFolded() {
		t.Errorf("reversing mid-fold to unfold should end unfolded")
	}
	if w := width(); !shellNear(w, 240) {
		t.Errorf("after reversing mid-fold: width %.1f, want 240", w)
	}
	if got := alpha(); got < 0.96 {
		t.Errorf("after reversing mid-fold: opacity %.2f, want 1 (not stuck)", got)
	}
	if !tt.Focused("收起侧栏") {
		t.Errorf("focus should still be on the fold button after settling")
	}
	if _, ok := tt.AccessNamed("搜索"); !ok {
		t.Errorf("unfolded sidebar should be back in the accessibility tree")
	}

	// Fold to settled, unfold, and reverse to fold before the 260ms fade delay
	// lets the content show.
	foldStart2 := tt.Now()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvanceTo(t, tt, foldStart2, 640*time.Millisecond)
	if !a.SidebarFolded() {
		t.Fatalf("expected folded before the next reversal")
	}
	unfoldStart2 := tt.Now()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvanceTo(t, tt, unfoldStart2, 112*time.Millisecond)
	if got := alpha(); got > 0.06 {
		t.Fatalf("before reversing during delay: content opacity %.2f, want still 0", got)
	}
	reverseStart := tt.Now()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvanceTo(t, tt, reverseStart, 704*time.Millisecond)
	if !a.SidebarFolded() {
		t.Errorf("reversing before the unfold fade ends should end folded")
	}
	if w := width(); w > 1.5 {
		t.Errorf("after reversing during delay: width %.1f, want 0", w)
	}
	if got := alpha(); got > 0.06 {
		t.Errorf("after reversing during delay: opacity %.2f, want 0", got)
	}
	if !tt.Focused("展开侧栏") {
		t.Errorf("focus should stay on the fold button when reversing during delay")
	}
	if _, ok := tt.AccessNamed("搜索"); ok {
		t.Errorf("folded sidebar should be hidden from the accessibility tree again")
	}
	shellWantWidth(t, tt, "page-01", 1044)

	// Two toggles back to back (unfold then fold before any fade starts)
	// settle folded and hidden.
	toggleStart := tt.Now()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	shellAdvanceTo(t, tt, toggleStart, 704*time.Millisecond)
	if !a.SidebarFolded() {
		t.Errorf("unfold then immediate fold should end folded")
	}
	if w := width(); w > 1.5 {
		t.Errorf("unfold then immediate fold: width %.1f, want 0", w)
	}
	if got := alpha(); got > 0.06 {
		t.Errorf("unfold then immediate fold: opacity %.2f, want 0", got)
	}
}

// TestShellSidebarFirstMount checks that the first frame draws the target
// sidebar state directly: a persisted folded preference starts with the width
// already 0 and the content hidden (design's prepaint script, no refresh
// flash), and a fresh unfolded launch starts fully open and opaque.
func TestShellSidebarFirstMount(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	data, err := json.Marshal(shellPrefs{Version: 1, SidebarFolded: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIO_DESKTOP_PREFS", path)

	a, tt := shellNewTest(t, 1, 1440, 900)
	if !a.SidebarFolded() {
		t.Fatalf("persisted folded preference should start folded")
	}
	shellWantRect(t, tt, "page-01", 52, 60, 1044, 832)
	img := tt.Image()
	if got := img.RGBAAt(52, 450); got.R != 0xFF || got.G != 0xFF || got.B != 0xFF {
		t.Errorf("folded first frame pixel at x=52 = %v, want main card #FFFFFF (no sidebar drawn)", got)
	}
	if _, ok := tt.AccessNamed("搜索"); ok {
		t.Errorf("folded first frame should hide the sidebar from assistive technology")
	}
	if _, ok := tt.Find("展开侧栏"); !ok {
		t.Errorf("folded first frame should show the fold button labeled 展开侧栏")
	}
	shellAdvance(t, tt)
	shellWantRect(t, tt, "page-01", 52, 60, 1044, 832)

	// A fresh unfolded launch: the first frame is the full 240px sidebar at
	// full opacity, with no fade or width animation in flight.
	t.Setenv("MIO_DESKTOP_PREFS", filepath.Join(t.TempDir(), "fresh.json"))
	a2, tt2 := shellNewTest(t, 1, 1440, 900)
	if a2.SidebarFolded() {
		t.Fatalf("fresh launch should start unfolded")
	}
	shellWantRect(t, tt2, "page-01", 292, 60, 804, 832)
	openLine, ground := shellSidebarLine(t, tt2)
	if got := shellSidebarAlpha(t, tt2, openLine, ground); got < 0.90 {
		t.Errorf("unfolded first frame opacity = %.2f, want fully opaque without a mount fade", got)
	}
	if _, ok := tt2.AccessNamed("搜索"); !ok {
		t.Errorf("unfolded first frame should expose the sidebar to assistive technology")
	}
}

// shellShowcasePage draws a neutral caption in the main card of the shell
// showcase: the shell owns the frame, individual pages draw the body.
func shellShowcasePage(a *App) {
	p := palette(true)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Padding(32), s.Gap(10),
	)).Children(func() {
		ui.Text("主卡片内容区").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeTitle), s.FontWeight(s.Semibold),
			s.TextColor(p.Ink),
		)
		ui.Text("页面内容由各页在此绘制；顶部 52px 为卡片顶栏（此处为回退顶栏）。").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeBody), s.LineHeight(1.5), s.TextColor(p.Muted),
		)
		ui.Text("外壳提供：52px 工作台栏 · 240px 可折叠侧栏 · 8px 内边距 · 20px 圆角卡片 · 右栏 328px。").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.55), s.TextColor(p.Subtle),
		)
	})
}

// shellShowcasePanel draws a neutral caption in the right card of the shell
// showcase (page 01's tools header is the shell fallback here).
func shellShowcasePanel(a *App) {
	p := palette(true)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Padding(24), s.Gap(10),
	)).Children(func() {
		ui.Text("右侧面板内容区").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeHeading), s.FontWeight(s.Semibold),
			s.TextColor(p.Ink),
		)
		ui.Text("顶部 52px 工具行在此接入（此处为回退工具行）；无工具行的面板由面板自绘标题与内容。").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeBody), s.LineHeight(1.5), s.TextColor(p.Muted),
		)
	})
}

// TestShellShowcase renders the desktop shell at 1440×900 on page 01 (light
// theme) with the session sidebar, main card and right card, and with
// MIO_SHELL_SCREENSHOT set writes the screenshot used by the PR
// (docs/images/desktop/issue-61.png). Chrome is the shell fallback so the
// render does not depend on #62.
func TestShellShowcase(t *testing.T) {
	shellSaveChrome(t, nil, nil)
	routes := shellTestRoutes()
	routes.pages[1] = pageDef{id: 1, title: "Mio", draw: shellShowcasePage}
	routes.panels[1] = shellShowcasePanel
	a := newApp(routes)
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Advance(750 * time.Millisecond)
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("image size = %v", img.Rect)
	}
	// Ground (rail/sidebar) is the light #F3F3F7; the main card is #FFFFFF.
	if got := img.RGBAAt(2, 2); got.R != 0xF3 || got.G != 0xF3 || got.B != 0xF7 {
		t.Errorf("ground pixel = %v, want #F3F3F7", got)
	}
	if got := img.RGBAAt(320, 200); got.R != 0xFF || got.G != 0xFF || got.B != 0xFF {
		t.Errorf("main card pixel = %v, want #FFFFFF", got)
	}
	if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
		t.Errorf("untracked %v owned writes %v", u, w)
	}
	if out := os.Getenv("MIO_SHELL_SCREENSHOT"); out != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%dx%d)", out, img.Rect.Dx(), img.Rect.Dy())
	}
}
