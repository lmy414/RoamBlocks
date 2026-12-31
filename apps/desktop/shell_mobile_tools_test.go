package main

// Narrow-window current-page tools and details tests (#94).

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mobileTestToolsChrome mimics #62's 52px tools row: its title and the close
// control wired to App.TogglePanel (which closes the narrow sheet).
func mobileTestToolsChrome(a *App) {
	p := palette(false)
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Padding(8, 10), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Text("TOOLS-CHROME").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.TextColor(p.Muted),
		)
		closeBtn := ui.Row().Style(s.Of(
			s.Width(24), s.Height(24), s.Radius(kitRadiusInner), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer),
		)).Role(ui.RoleButton).Focusable().Label("收起右侧栏").OnClick(a.TogglePanel)
		closeBtn.Children(func() { icon("x", 13, p.Muted) })
	})
}

// mobileRoutes returns synthetic shell routes; page 12 also gets a panel so
// the test proves overlays stay excluded even when a panel is registered.
func mobileRoutes() routeTable {
	routes := shellTestRoutes()
	routes.panels[12] = func(a *App) {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Label("panel-12")
	}
	return routes
}

func mobileNewTest(t *testing.T, routes routeTable, page, width, height int) (*App, *ui.Tester) {
	t.Helper()
	a := newApp(routes)
	a.startAt(page)
	tt := ui.NewTester(a.View, float32(width), float32(height))
	t.Cleanup(tt.Close)
	return a, tt
}

func mobileCountText(tt *ui.Tester, want string) int {
	n := 0
	for _, s := range tt.Texts() {
		if s == want {
			n++
		}
	}
	return n
}

func mobileHasToolText(tt *ui.Tester) (string, bool) {
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "本页工具 · ") || strings.HasPrefix(s, "本页详情 · ") {
			return s, true
		}
	}
	return "", false
}

// mobileOpenTool opens the narrow drawer and chooses entry, landing in the
// tools/details sheet. It returns after the posted turn has rendered the
// sheet.
func mobileOpenTool(t *testing.T, a *App, tt *ui.Tester, entry string) {
	t.Helper()
	if !a.DrawerOpen() {
		a.ToggleDrawer()
		tt.Frame()
	}
	if !a.DrawerOpen() {
		t.Fatalf("drawer should be open")
	}
	if err := tt.Click(entry); err != nil {
		t.Fatalf("click entry %q: %v (texts %q)", entry, err, tt.Texts())
	}
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatalf("drawer should close when the tools sheet opens")
	}
	if !shellStateFor(a).toolViewOpen.Peek() {
		t.Fatalf("tools sheet should open after choosing %q", entry)
	}
}

// TestMobileToolEntries checks the drawer entry labels on the pages with a
// reachable right panel and the absence of an entry everywhere else.
func TestMobileToolEntries(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	cases := []struct {
		page  int
		entry string
	}{
		{1, "本页工具 · 看板"},
		{2, "本页工具 · 历史"},
		{5, "本页工具 · 浏览器"},
		{6, "本页详情 · 长期记忆"},
		{9, "本页工具 · 终端"},
		{10, "本页工具 · 文件"},
		{11, "本页详情 · 交付与检查"},
		{17, "本页工具 · 历史"},
	}
	for _, tc := range cases {
		for _, width := range []int{390, 768} {
			a, tt := mobileNewTest(t, mobileRoutes(), tc.page, width, 844)
			// The narrow first screen stays the design's: main card fills the
			// window above the five-tab bar, no entry text before the drawer.
			// (Page 2's synthetic route draws an extra text input above its box;
			// page 1's box fills the whole card, so it carries the geometry.)
			if tc.page == 1 {
				shellWantRect(t, tt, shellTestPageLabel(tc.page), 0, 52, float32(width), 844-52-shellMobileBarH)
			}
			if _, ok := tt.Find(tc.entry); ok {
				t.Errorf("page %d width %d: drawer entry should not show before opening the drawer", tc.page, width)
			}
			a.ToggleDrawer()
			tt.Frame()
			if _, ok := tt.Find(tc.entry); !ok {
				t.Errorf("page %d width %d: missing drawer entry %q; texts %q", tc.page, width, tc.entry, tt.Texts())
			}
			if _, other := mobileHasToolText(tt); !other {
				t.Errorf("page %d width %d: entry should be visible inside the drawer", tc.page, width)
			}
		}
	}

	// Excluded pages: overlays 08/12, inline-detail 13/14 and the independent
	// page 18, plus settings/pages without a right panel.
	for _, page := range []int{3, 4, 7, 8, 12, 13, 14, 15, 16} {
		a, tt := mobileNewTest(t, mobileRoutes(), page, 390, 844)
		a.ToggleDrawer()
		tt.Frame()
		if entry, ok := mobileHasToolText(tt); ok {
			t.Errorf("page %d should not offer a narrow tools entry, got %q", page, entry)
		}
	}
	a18, tt18 := mobileNewTest(t, mobileRoutes(), 18, 390, 844)
	_ = a18
	if entry, ok := mobileHasToolText(tt18); ok {
		t.Errorf("page 18 should have no tools entry, got %q", entry)
	}
	for _, gone := range []string{"打开导航菜单", "收起侧栏", "搜索"} {
		if _, ok := tt18.Find(gone); ok {
			t.Errorf("page 18 should draw no shell element %q", gone)
		}
	}

	// A page whose route snapshot has no registered panel gets no entry.
	routes := mobileRoutes()
	delete(routes.panels, 1)
	a, tt := mobileNewTest(t, routes, 1, 390, 844)
	a.ToggleDrawer()
	tt.Frame()
	if entry, ok := mobileHasToolText(tt); ok {
		t.Errorf("page without a registered panel should have no entry, got %q", entry)
	}
}

// TestMobileToolSheetToolsPages opens the tools sheet for 01/02/05/09/10/17:
// it reuses #62's tools row (or the fallback row) and App.DrawPanel, shows
// the panel once, closes by its close button, Escape and the scrim, and gives
// focus back while keeping drafts.
func TestMobileToolSheetToolsPages(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	for _, page := range []int{1, 2, 5, 9, 10, 17} {
		entry := ""
		for _, tc := range []struct {
			p int
			e string
		}{
			{1, "本页工具 · 看板"}, {2, "本页工具 · 历史"}, {5, "本页工具 · 浏览器"},
			{9, "本页工具 · 终端"}, {10, "本页工具 · 文件"}, {17, "本页工具 · 历史"},
		} {
			if tc.p == page {
				entry = tc.e
			}
		}
		a, tt := mobileNewTest(t, mobileRoutes(), page, 390, 844)
		mobileOpenTool(t, a, tt, entry)
		if !tt.HasText("TOOLS-CHROME") {
			t.Errorf("page %d: tools sheet should reuse the #62 tools row", page)
		}
		if n := mobileCountText(tt, "panel-"+shellTwoDigits(page)); n != 1 {
			t.Errorf("page %d: panel mounted %d times in the sheet, want 1; texts %q", page, n, tt.Texts())
		}
		// The sheet occupies the drawer's footprint (84vw at 390 ≈ 327.6)
		// and the panel body fills it under the 52px tools row.
		panel := shellMustFind(t, tt, "panel-"+shellTwoDigits(page))
		if !shellNear(panel.X, 0) || !shellNear(panel.Y, 52) || !shellNear(panel.W, 390*0.84) {
			t.Errorf("page %d: sheet panel rect = %+v, want x=0 y=52 w=%.1f", page, panel, 390*0.84)
		}
		// The tools row's close control returns to the page (App.TogglePanel
		// closes the narrow sheet) and the desktop panel state is untouched.
		if err := tt.Click("收起右侧栏"); err != nil {
			t.Fatalf("page %d: click close: %v", page, err)
		}
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Errorf("page %d: close should close the tools sheet", page)
		}
		if _, ok := tt.Find("panel-" + shellTwoDigits(page)); ok {
			t.Errorf("page %d: panel should unmount after closing the sheet", page)
		}
		if !a.PanelOpen() {
			t.Errorf("page %d: narrow close must not change the desktop panel state", page)
		}
		// Reopen and close with Escape.
		mobileOpenTool(t, a, tt, entry)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Errorf("page %d: Escape should close the tools sheet", page)
		}
		if _, ok := tt.Find("panel-" + shellTwoDigits(page)); ok {
			t.Errorf("page %d: panel should unmount after Escape", page)
		}
		// Reopen and press the scrim to the right of the sheet.
		mobileOpenTool(t, a, tt, entry)
		tt.ClickAt(ui.Point{X: 380, Y: 300})
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Errorf("page %d: pressing the scrim should close the tools sheet", page)
		}
	}

	// With no #62 tools chrome registered, the shell's fallback tools row
	// (with its 收起右侧栏 button) keeps the sheet usable.
	shellSaveChrome(t, nil, nil)
	a, tt := mobileNewTest(t, mobileRoutes(), 1, 390, 844)
	mobileOpenTool(t, a, tt, "本页工具 · 看板")
	if !tt.HasText("右侧面板") {
		t.Errorf("fallback tools row should show in the sheet")
	}
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatalf("fallback close: %v", err)
	}
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("fallback close should close the sheet")
	}
}

// TestMobileToolSheetPreservesDraftAndFocus checks that opening and closing
// the sheet keeps the page's draft and returns keyboard focus to it, and
// keeps the panel's own draft across close/reopen (no remount reset).
func TestMobileToolSheetPreservesDraftAndFocus(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	routes := mobileRoutes()
	routes.panels[2] = func(a *App) {
		val := a.Local("mobile-panel-draft", func() any { return ui.NewSignal("") }).(*ui.Signal[string])
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Padding(12), s.Gap(8),
		)).Children(func() {
			ui.Text("PANEL-02-BODY")
			ui.TextInput(val).Label("panel-input")
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Label("panel-02")
		})
	}
	a, tt := mobileNewTest(t, routes, 2, 390, 844)
	mainVal := a.Local("shell-test-input", func() any { return ui.NewSignal("") }).(*ui.Signal[string])

	// Type a draft in the page input and leave the focus there.
	if err := tt.Focus("page-input"); err != nil {
		t.Fatal(err)
	}
	tt.Type("主稿保留")
	if got := mainVal.Peek(); got != "主稿保留" {
		t.Fatalf("main draft = %q, want 主稿保留", got)
	}
	mobileOpenTool(t, a, tt, "本页工具 · 历史")
	if tt.Focused("page-input") {
		t.Errorf("focus should move into the tools sheet while it is open")
	}
	if err := tt.Focus("panel-input"); err != nil {
		t.Fatal(err)
	}
	tt.Type("面板草稿")
	panelVal := a.Local("mobile-panel-draft", nil).(*ui.Signal[string])
	if got := panelVal.Peek(); got != "面板草稿" {
		t.Fatalf("panel draft = %q, want 面板草稿", got)
	}

	// Escape closes the sheet and returns focus to the page input.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() {
		t.Fatalf("Escape should close the sheet")
	}
	if !tt.Focused("page-input") {
		t.Errorf("focus should return to the page input after closing the sheet")
	}
	if got := mainVal.Peek(); got != "主稿保留" {
		t.Errorf("main draft lost: %q", got)
	}

	// Reopen: both drafts are still there (panel state kept in App.Local).
	mobileOpenTool(t, a, tt, "本页工具 · 历史")
	if got := panelVal.Peek(); got != "面板草稿" {
		t.Errorf("panel draft lost across reopen: %q", got)
	}
	if got := mainVal.Peek(); got != "主稿保留" {
		t.Errorf("main draft lost while sheet open: %q", got)
	}
	if !tt.HasText("面板草稿") {
		t.Errorf("reopened panel input should show its draft; texts %q", tt.Texts())
	}
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("page-input") {
		t.Errorf("focus should return to the page input after the close button")
	}

	// Opening the drawer with its menu button also returns to that button
	// after the sheet closes.
	shellSaveChrome(t, nil, nil)
	a2, tt2 := mobileNewTest(t, mobileRoutes(), 1, 390, 844)
	if err := tt2.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	if !a2.DrawerOpen() {
		t.Fatalf("menu button should open the drawer")
	}
	if err := tt2.Click("本页工具 · 看板"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if err := tt2.Click("收起右侧栏"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if !tt2.Focused("打开导航菜单") {
		t.Errorf("focus should return to the menu button after the sheet closes")
	}
}

// TestMobileToolSheetDetailPages checks 06/11 reuse their own self-titled
// heading and body and get a 返回正文 row (no extra #62 tools row).
func TestMobileToolSheetDetailPages(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	for _, tc := range []struct {
		page  int
		entry string
		head  string
		panel string
	}{
		{6, "本页详情 · 长期记忆", "PANEL-OWN-HEAD-06", "panel-06"},
		{11, "本页详情 · 交付与检查", "PANEL-OWN-HEAD-11", "panel-11"},
	} {
		for _, width := range []int{390, 768} {
			a, tt := mobileNewTest(t, mobileRoutes(), tc.page, width, 844)
			mobileOpenTool(t, a, tt, tc.entry)
			if !tt.HasText(tc.head) {
				t.Errorf("page %d width %d: self-titled panel head %q missing", tc.page, width, tc.head)
			}
			if tt.HasText("TOOLS-CHROME") {
				t.Errorf("page %d width %d: detail sheet must not add the #62 tools row", tc.page, width)
			}
			if n := mobileCountText(tt, tc.panel); n != 1 {
				t.Errorf("page %d width %d: panel mounted %d times, want 1", tc.page, width, n)
			}
			if _, ok := tt.Find("返回正文"); !ok {
				t.Errorf("page %d width %d: detail sheet missing 返回正文", tc.page, width)
			}
			if err := tt.Click("返回正文"); err != nil {
				t.Fatalf("page %d width %d: click 返回正文: %v", tc.page, width, err)
			}
			tt.Frame()
			if shellStateFor(a).toolViewOpen.Peek() {
				t.Errorf("page %d width %d: 返回正文 should close the sheet", tc.page, width)
			}
			if _, ok := tt.Find(tc.panel); ok {
				t.Errorf("page %d width %d: panel should unmount after returning", tc.page, width)
			}
			// Reopen and close with Escape.
			mobileOpenTool(t, a, tt, tc.entry)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if shellStateFor(a).toolViewOpen.Peek() {
				t.Errorf("page %d width %d: Escape should close the detail sheet", tc.page, width)
			}
		}
	}
}

// TestMobileToolSheetPageSwitchAndResize checks that switching page or
// widening restores the original layout (sheet and drawer closed, desktop
// right card on >768), and that no panel is ever mounted twice.
func TestMobileToolSheetPageSwitchAndResize(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	a, tt := mobileNewTest(t, mobileRoutes(), 1, 390, 844)
	mobileOpenTool(t, a, tt, "本页工具 · 看板")
	if n := mobileCountText(tt, "panel-01"); n != 1 {
		t.Fatalf("narrow sheet: panel-01 mounted %d times, want 1", n)
	}

	// Switching page (as #62's tool tabs do) closes the sheet and shows the
	// new page's original narrow layout, even though page 6 has a panel.
	a.GoTo(6)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("page switch should close the narrow sheet and drawer")
	}
	if _, ok := tt.Find("panel-06"); ok {
		t.Errorf("new page's right panel should stay hidden in the original narrow layout")
	}
	if _, ok := tt.Find(shellTestPageLabel(6)); !ok {
		t.Errorf("page 6 content missing after switching while the sheet was open")
	}

	// Back to page 1, open the sheet, then widen inside the narrow range:
	// the sheet stays and follows the 84vw/360px width cap.
	a.GoTo(1)
	tt.Frame()
	mobileOpenTool(t, a, tt, "本页工具 · 看板")
	tt.Resize(768, 900)
	tt.Frame()
	if !shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("sheet should stay open when resizing 390 -> 768")
	}
	if r := shellMustFind(t, tt, "panel-01"); !shellNear(r.W, shellDrawerMaxW) {
		t.Errorf("sheet panel width at 768 = %.1f, want %.1f", r.W, float32(shellDrawerMaxW))
	}
	if n := mobileCountText(tt, "panel-01"); n != 1 {
		t.Errorf("760 sheet: panel-01 mounted %d times, want 1", n)
	}

	// 769 is no longer narrow: the sheet and drawer close and the original
	// desktop floating right card takes over, mounting the panel once.
	tt.Resize(769, 900)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("widening past 768 should close the sheet and drawer")
	}
	if _, ok := tt.Find("打开导航菜单"); ok {
		t.Errorf("769 should use the desktop shell, not the narrow menu button")
	}
	if n := mobileCountText(tt, "panel-01"); n != 1 {
		t.Errorf("769 desktop pane: panel-01 mounted %d times, want 1; texts %q", n, tt.Texts())
	}
	if r := shellMustFind(t, tt, "panel-01"); !shellNear(r.W, kitPaneWidth-2) {
		t.Errorf("769 floating pane panel width = %.1f, want %d", r.W, kitPaneWidth-2)
	}

	// 1440 keeps the side-by-side layout, still one panel.
	tt.Resize(1440, 900)
	tt.Frame()
	if n := mobileCountText(tt, "panel-01"); n != 1 {
		t.Errorf("1440: panel-01 mounted %d times, want 1", n)
	}
	shellWantWidth(t, tt, "panel-01", kitPaneWidth)

	// Back to 390: the right card is hidden again, the drawer entry returns
	// and the sheet does not reopen by itself.
	tt.Resize(390, 844)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Errorf("returning to narrow should keep the sheet closed")
	}
	if _, ok := tt.Find("panel-01"); ok {
		t.Errorf("panel should be hidden again at 390")
	}
	a.ToggleDrawer()
	tt.Frame()
	if _, ok := tt.Find("本页工具 · 看板"); !ok {
		t.Errorf("entry should be available again at 390")
	}
}

// TestMobileNarrowCloseKeepsDesktopPanelState checks that closing the narrow
// sheet through #62's close control does not change the desktop panel state
// and widening restores whatever the desktop layout had.
func TestMobileNarrowCloseKeepsDesktopPanelState(t *testing.T) {
	shellSaveChrome(t, nil, mobileTestToolsChrome)
	a, tt := mobileNewTest(t, mobileRoutes(), 1, 1440, 900)
	// Close the desktop right card first.
	a.TogglePanel()
	tt.Frame()
	if a.PanelOpen() {
		t.Fatalf("desktop panel should be closed")
	}
	tt.Resize(390, 844)
	tt.Frame()
	mobileOpenTool(t, a, tt, "本页工具 · 看板")
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.PanelOpen() {
		t.Errorf("narrow close should not reopen the desktop panel state")
	}
	tt.Resize(1440, 900)
	tt.Frame()
	if a.PanelOpen() {
		t.Errorf("widening should restore the closed desktop panel state")
	}
}

// TestMobileToolRealPages checks the feature with the real registered pages
// and #62's real tools row on the merged package: page 17's 历史 panel opens
// from the drawer with #62 tabs + close, keeps its search draft, tab clicks
// close the sheet, and page 06's 长期记忆 detail reuses its own heading; page
// 13's inline detail stays without a duplicate entry.
func TestMobileToolRealPages(t *testing.T) {
	// Page 17: tools page with real #62 tools row and panel.
	for _, width := range []float32{390, 768} {
		a := NewApp()
		a.startAt(17)
		tt := ui.NewTester(a.View, width, 844)
		if err := tt.Click("打开导航菜单"); err != nil {
			tt.Close()
			t.Fatalf("width %.0f: menu: %v", width, err)
		}
		if err := tt.Click("本页工具 · 历史"); err != nil {
			tt.Close()
			t.Fatalf("width %.0f: entry: %v (texts %q)", width, err, tt.Texts())
		}
		tt.Frame()
		if !shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
			tt.Close()
			t.Fatalf("width %.0f: sheet should be open and drawer closed", width)
		}
		for _, want := range []string{"看板", "历史", "浏览器", "终端", "文件"} {
			if _, ok := tt.Find(want); !ok {
				t.Errorf("width %.0f: #62 tools tab %q missing from sheet", width, want)
			}
		}
		if _, ok := tt.Find("收起右侧栏"); !ok {
			t.Errorf("width %.0f: #62 close button missing from sheet", width)
		}
		if !tt.HasText("没有匹配的会话记录") {
			t.Errorf("width %.0f: page 17 real panel content missing; texts %q", width, tt.Texts())
		}
		// Type a draft into the real panel's search box, close and reopen.
		if err := tt.Focus("搜索会话"); err != nil {
			t.Fatalf("width %.0f: focus search: %v", width, err)
		}
		tt.Type("保留查询")
		if err := tt.Click("收起右侧栏"); err != nil {
			t.Fatalf("width %.0f: close: %v", width, err)
		}
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Errorf("width %.0f: #62 close should close the sheet", width)
		}
		if err := tt.Click("打开导航菜单"); err != nil {
			t.Fatalf("width %.0f: reopen menu: %v", width, err)
		}
		if err := tt.Click("本页工具 · 历史"); err != nil {
			t.Fatalf("width %.0f: reopen entry: %v", width, err)
		}
		tt.Frame()
		if !tt.HasText("保留查询") {
			t.Errorf("width %.0f: panel search draft lost across reopen; texts %q", width, tt.Texts())
		}
		// A #62 tool tab switches the current session's right-pane tool
		// inside the open sheet (#127): page, session and draft stay, the
		// sheet stays open and its dialog title follows the new tool.
		if err := tt.Click("文件"); err != nil {
			t.Fatalf("width %.0f: click tool tab 文件: %v", width, err)
		}
		tt.Frame()
		if a.Page() != 17 {
			t.Errorf("width %.0f: page after tool tab = %d, want 17", width, a.Page())
		}
		if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneFiles {
			t.Errorf("width %.0f: bot-main pane after 文件 tab = %+v, want files", width, sess)
		}
		if a.DrawerOpen() {
			t.Errorf("width %.0f: drawer should stay closed during in-sheet tool switch", width)
		}
		if !shellStateFor(a).toolViewOpen.Peek() {
			t.Errorf("width %.0f: tool switch should keep the tools sheet open", width)
		}
		if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 文件"); !ok {
			t.Errorf("width %.0f: sheet dialog title did not follow 文件: %q", width, tt.Texts())
		}
		if !tt.HasText("ui/tone/sidebar.css") {
			t.Errorf("width %.0f: file panel did not replace the history panel: %q", width, tt.Texts())
		}
		tt.Close()
	}

	// Page 06: self-titled detail sheet with 返回正文 and its own heading.
	a6 := NewApp()
	a6.startAt(6)
	tt6 := ui.NewTester(a6.View, 390, 844)
	defer tt6.Close()
	if err := tt6.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	if err := tt6.Click("本页详情 · 长期记忆"); err != nil {
		t.Fatalf("page 6 entry: %v; texts %q", err, tt6.Texts())
	}
	tt6.Frame()
	if !tt6.HasText("搜索记忆") {
		t.Errorf("page 6 real memory panel missing; texts %q", tt6.Texts())
	}
	if _, ok := tt6.Find("返回正文"); !ok {
		t.Errorf("page 6 detail sheet missing 返回正文")
	}
	if err := tt6.Click("返回正文"); err != nil {
		t.Fatal(err)
	}
	tt6.Frame()
	if shellStateFor(a6).toolViewOpen.Peek() {
		t.Errorf("page 6 返回正文 should close the sheet")
	}

	// Page 13: narrow inline details, so the drawer offers no duplicate entry.
	a13 := NewApp()
	a13.startAt(13)
	tt13 := ui.NewTester(a13.View, 390, 844)
	defer tt13.Close()
	if err := tt13.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	if entry, ok := mobileHasToolText(tt13); ok {
		t.Errorf("page 13 has narrow inline details and should not offer %q", entry)
	}
}

// TestMobileToolShowcase renders the narrow drawer entry and the opened
// tools sheet side by side from the real page 17 and #62 tools row, and writes
// the PR screenshot when MIO_MOBILE_SCREENSHOT names the output file. Only
// synthetic demo data is drawn.
func TestMobileToolShowcase(t *testing.T) {
	const w, h = 390, 844
	capture := func(openSheet bool) *image.RGBA {
		a := NewApp()
		a.startAt(17)
		tt := ui.NewTester(a.View, w, h)
		defer tt.Close()
		tt.Advance(200 * time.Millisecond)
		if err := tt.Click("打开导航菜单"); err != nil {
			t.Fatal(err)
		}
		if openSheet {
			if err := tt.Click("本页工具 · 历史"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			// Page 17 seeds deploy-prod; clear it to show the synthetic history
			// list in the real panel (the empty state is covered by tests).
			if err := tt.Click("清空搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		return tt.Image()
	}
	left := capture(false)
	right := capture(true)
	out := os.Getenv("MIO_MOBILE_SCREENSHOT")
	if out == "" {
		return
	}
	const gap = 12
	img := image.NewRGBA(image.Rect(0, 0, 2*w+gap, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 0x0A, G: 0x0A, B: 0x0B, A: 0xFF}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, w, h), left, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(w+gap, 0, 2*w+gap, h), right, image.Point{}, draw.Src)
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
