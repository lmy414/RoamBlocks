package main

// Tests for the session tabs and right-card tool tabs (#62).
//
// Like the shell tests, these build an App over a synthetic route table so
// they exercise the real router, shell, tabs chrome, kit and demo state
// without depending on which design pages have been integrated yet.

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabsTestRoutes builds all 18 pages as empty boxes and the eleven panel
// pages of the design: tool pages 01/02/05/08/09/10/17 and the self-titled
// panels 06/11/13/14.
func tabsTestRoutes() routeTable {
	pages := map[int]pageDef{}
	for id := 1; id <= PageCount; id++ {
		id := id
		pages[id] = pageDef{
			id:    id,
			title: "Tabs test " + tabsTwoDigits(id),
			draw: func(a *App) {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Label("page-" + tabsTwoDigits(id))
			},
		}
	}
	panels := map[int]func(*App){}
	for _, p := range []int{1, 2, 5, 6, 8, 9, 10, 11, 13, 14, 17} {
		id := p
		panels[id] = func(a *App) {
			if id == 6 || id == 11 || id == 13 || id == 14 {
				// Pages 06/11/13/14 let their panel draw its own title row.
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 16),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(palette(false).Line),
				)).Children(func() {
					ui.Text("面板标题")
				})
			}
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Label("panel-" + tabsTwoDigits(id))
		}
	}
	return routeTable{pages: pages, panels: panels, shell: shellView}
}

func tabsTwoDigits(n int) string {
	return string([]byte{byte('0' + (n/10)%10), byte('0' + n%10)})
}

func tabsNewTest(t *testing.T, page, width, height int) (*App, *ui.Tester) {
	t.Helper()
	// Pages 08 and 12 register full-window overlays in the shell registry
	// once they are integrated; keep the synthetic routes free of them so
	// the tabs behind the overlay stay reachable in these tests.
	shellSaveOverlay(t, 8, nil)
	shellSaveOverlay(t, 12, nil)
	a := newApp(tabsTestRoutes())
	a.startAt(page)
	tt := ui.NewTester(a.View, float32(width), float32(height))
	t.Cleanup(tt.Close)
	return a, tt
}

func tabsClickRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v labeled %q in the access tree", role, name)
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
}

func tabsRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v labeled %q in the access tree", role, name)
	}
	return info
}

// tabsHasRole reports whether the access tree holds role with name.
func tabsHasRole(tt *ui.Tester, role ui.AccessRole, name string) bool {
	_, ok := tt.AccessByRole(role, name)
	return ok
}

// testTabsHomeTab finds the Mio home tab in the card header (the sidebar has
// another Mio button at the same time).
func testTabsHomeTab(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleButton && n.Name == "Mio" && n.Bounds.Y < 30 && n.Bounds.H == tabsTabH {
			return n
		}
	}
	t.Fatalf("no Mio home tab in the header")
	return ui.AccessInfo{}
}

func testTabsSessionTitle(id string) string {
	switch id {
	case SessionMioMain:
		return "Mio"
	case SessionBotMain:
		return "RoamBlocks 工程 Bot"
	case SessionCoord:
		return "统筹"
	case SessionDev:
		return "开发 · 侧栏重构"
	case SessionReview:
		return "独立审查 · #14"
	}
	return ""
}

func testTabsToolTitle(pane string) string {
	for _, spec := range tabsToolSpecs {
		if spec.pane == pane {
			return spec.label
		}
	}
	return ""
}

// TestTabsActivePerPage checks the selected session tab, selected tool tab
// and right-panel toggle of every page against the v12 design screens.
func TestTabsActivePerPage(t *testing.T) {
	cases := []struct {
		page    int
		session string
		tool    string
		panel   bool
		tools   bool
	}{
		{1, SessionMioMain, PaneBoard, true, true},
		{2, SessionCoord, PaneHistory, true, true},
		{3, SessionReview, "", false, false},
		{4, "", "", false, false},
		{5, SessionBotMain, PaneBrowser, true, true},
		{6, "", "", true, false},
		{8, SessionMioMain, PaneBoard, true, true},
		{9, SessionBotMain, PaneTerminal, true, true},
		{10, SessionDev, PaneFiles, true, true},
		{11, "", "", true, false},
		{12, SessionBotMain, "", false, false},
		{13, "", "", true, false},
		{14, "", "", true, false},
		{17, SessionBotMain, PaneHistory, true, true},
	}
	a, tt := tabsNewTest(t, 1, 1440, 900)

	sessionIDs := []string{SessionBotMain, SessionCoord, SessionDev, SessionReview}
	for _, c := range cases {
		a.GoTo(c.page)
		tt.Frame()

		if !tabsHasRole(tt, ui.RoleTabList, "工作会话标签") {
			t.Fatalf("page %d: no session tab list", c.page)
		}
		home := testTabsHomeTab(t, tt)
		if got := home.Current == ui.CurrentPage; got != (c.session == SessionMioMain) {
			t.Errorf("page %d: Mio home current=%v, want %v", c.page, got, c.session == SessionMioMain)
		}
		for _, id := range sessionIDs {
			info, ok := tt.AccessByRole(ui.RoleTab, testTabsSessionTitle(id))
			if !ok {
				t.Fatalf("page %d: session tab %q missing", c.page, testTabsSessionTitle(id))
			}
			if info.Selected != (id == c.session) {
				t.Errorf("page %d: tab %q selected=%v, want %v", c.page, testTabsSessionTitle(id), info.Selected, id == c.session)
			}
		}

		if got := tabsHasRole(tt, ui.RoleButton, "切换右侧面板"); got != c.panel {
			t.Errorf("page %d: pane toggle present=%v, want %v", c.page, got, c.panel)
		}
		if got := tabsHasRole(tt, ui.RoleTabList, "Bot 面板"); got != c.tools {
			t.Errorf("page %d: tools tab list present=%v, want %v", c.page, got, c.tools)
		}
		if c.tools {
			for _, spec := range tabsToolSpecs {
				info, ok := tt.AccessByRole(ui.RoleTab, spec.label)
				if !ok {
					t.Fatalf("page %d: tool tab %q missing", c.page, spec.label)
				}
				if info.Selected != (spec.pane == c.tool) {
					t.Errorf("page %d: tool tab %q selected=%v, want %v", c.page, spec.label, info.Selected, spec.pane == c.tool)
				}
			}
		}
	}

	// Settings pages draw their own header; page 18 draws the whole window.
	for _, page := range []int{7, 15, 16, 18} {
		a.GoTo(page)
		tt.Frame()
		if tabsHasRole(tt, ui.RoleTabList, "工作会话标签") || tabsHasRole(tt, ui.RoleMenuButton, "新建工作会话") {
			t.Errorf("page %d should not draw the session tabs", page)
		}
		if tabsHasRole(tt, ui.RoleButton, "切换右侧面板") {
			t.Errorf("page %d should not draw the pane toggle", page)
		}
	}
}

// TestTabsSwitchSessions checks that clicking the session tabs routes to
// their design pages, keeps the demo session and panel in step, and keeps
// per-session drafts while switching.
func TestTabsSwitchSessions(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)
	d := a.Demo()

	if !d.SetDraft(SessionCoord, "草稿保留") {
		t.Fatal("SetDraft failed")
	}

	steps := []struct {
		title   string
		page    int
		session string
		pane    string
	}{
		{"统筹", 2, SessionCoord, PaneHistory},
		{"开发 · 侧栏重构", 10, SessionDev, PaneFiles},
		{"独立审查 · #14", 3, SessionReview, ""},
		{"RoamBlocks 工程 Bot", 5, SessionBotMain, PaneBrowser},
		{"统筹", 2, SessionCoord, PaneHistory},
	}
	for _, st := range steps {
		tabsClickRole(t, tt, ui.RoleTab, st.title)
		if a.Page() != st.page {
			t.Fatalf("click %q: page=%d, want %d", st.title, a.Page(), st.page)
		}
		if d.SessionID != st.session {
			t.Errorf("click %q: demo session=%q, want %q", st.title, d.SessionID, st.session)
		}
		if st.pane != "" {
			if s := d.Session(st.session); s == nil || s.PaneTab != st.pane {
				t.Errorf("click %q: demo pane=%v, want %q", st.title, s, st.pane)
			}
		}
		if info := tabsRole(t, tt, ui.RoleTab, st.title); !info.Selected {
			t.Errorf("click %q: tab not selected", st.title)
		}
	}
	if got := d.Draft(SessionCoord); got != "草稿保留" {
		t.Errorf("coord draft after switching = %q, want 草稿保留", got)
	}

	// Home tab returns to page 01 and selects mio-main.
	tabsClickRole(t, tt, ui.RoleButton, "Mio")
	// There are two Mio buttons (sidebar and header); click the header one
	// directly to be sure.
	home := testTabsHomeTab(t, tt)
	tt.ClickAt(home.Bounds.Center())
	tt.Frame()
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Errorf("home tab: page=%d session=%q, want 1 mio-main", a.Page(), d.SessionID)
	}
	if testTabsHomeTab(t, tt).Current != ui.CurrentPage {
		t.Errorf("home tab not current on page 01")
	}
	// Clicking it again stays on page 01.
	tt.ClickAt(testTabsHomeTab(t, tt).Bounds.Center())
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("second home click page=%d, want 1", a.Page())
	}
}

// TestToolsSwitchPages checks the right-card tool tabs: 看板/历史/浏览器/
// 终端/文件 route to pages 1/2/5/9/10 and select the matching demo session
// and pane.
func TestToolsSwitchPages(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)
	d := a.Demo()
	if !d.SetDraft(SessionMioMain, "Mio 草稿") {
		t.Fatal("SetDraft mio-main failed")
	}

	// Clicking each right-pane tool changes only the active session's tool:
	// page, session and page content stay on page 01, and the panel body
	// reuses panel 01/02/05/09/10 for the selected tool (#127).
	steps := []struct {
		title string
		pane  string
		panel string
	}{
		{"历史", PaneHistory, "panel-02"},
		{"浏览器", PaneBrowser, "panel-05"},
		{"终端", PaneTerminal, "panel-09"},
		{"文件", PaneFiles, "panel-10"},
		{"看板", PaneBoard, "panel-01"},
	}
	for _, st := range steps {
		tabsClickRole(t, tt, ui.RoleTab, st.title)
		if a.Page() != 1 {
			t.Fatalf("click tool %q: page=%d, want 1 (tool must not switch page)", st.title, a.Page())
		}
		if d.SessionID != SessionMioMain {
			t.Errorf("click tool %q: demo session=%q, want %q", st.title, d.SessionID, SessionMioMain)
		}
		if s := d.Session(SessionMioMain); s == nil || s.PaneTab != st.pane {
			t.Errorf("click tool %q: demo pane=%v, want %q", st.title, s, st.pane)
		}
		if info := tabsRole(t, tt, ui.RoleTab, st.title); !info.Selected {
			t.Errorf("click tool %q: tab not selected", st.title)
		}
		if _, ok := tt.Find(st.panel); !ok {
			t.Errorf("click tool %q: right panel %q missing; texts %q", st.title, st.panel, tt.Texts())
		}
		if _, ok := tt.Find("page-01"); !ok {
			t.Errorf("click tool %q: main page-01 content disappeared", st.title)
		}
		if got := d.Draft(SessionMioMain); got != "Mio 草稿" {
			t.Errorf("click tool %q: draft changed to %q", st.title, got)
		}
	}

	// Each session remembers its own tool and draft: Mio keeps 终端 while Bot
	// switches to 文件, and switching back restores both.
	tabsClickRole(t, tt, ui.RoleTab, "终端")
	tabsClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("bot tab: page=%d session=%q, want 5 bot-main", a.Page(), d.SessionID)
	}
	if info := tabsRole(t, tt, ui.RoleTab, "浏览器"); !info.Selected {
		t.Error("bot session should start with its default 浏览器 tool")
	}
	if !d.SetDraft(SessionBotMain, "Bot 草稿") {
		t.Fatal("SetDraft bot-main failed")
	}
	tabsClickRole(t, tt, ui.RoleTab, "文件")
	if a.Page() != 5 {
		t.Fatalf("click 文件 on page 05: page=%d, want 5", a.Page())
	}
	if s := d.Session(SessionBotMain); s == nil || s.PaneTab != PaneFiles {
		t.Errorf("bot pane after 文件 = %+v, want files", s)
	}
	if _, ok := tt.Find("panel-10"); !ok {
		t.Errorf("file panel not shown on page 05; texts %q", tt.Texts())
	}

	tabsClickRole(t, tt, ui.RoleButton, "Mio")
	home := testTabsHomeTab(t, tt)
	tt.ClickAt(home.Bounds.Center())
	tt.Frame()
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("home tab: page=%d session=%q, want 1 mio-main", a.Page(), d.SessionID)
	}
	if info := tabsRole(t, tt, ui.RoleTab, "终端"); !info.Selected {
		t.Error("Mio should restore its remembered 终端 tool")
	}
	if _, ok := tt.Find("panel-09"); !ok {
		t.Errorf("Mio's terminal panel not restored; texts %q", tt.Texts())
	}
	if got := d.Draft(SessionMioMain); got != "Mio 草稿" {
		t.Errorf("Mio draft after switching back = %q", got)
	}

	tabsClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("return bot tab: page=%d session=%q", a.Page(), d.SessionID)
	}
	if info := tabsRole(t, tt, ui.RoleTab, "文件"); !info.Selected {
		t.Error("Bot should restore its remembered 文件 tool")
	}
	if _, ok := tt.Find("panel-10"); !ok {
		t.Errorf("Bot's file panel not restored; texts %q", tt.Texts())
	}
	if got := d.Draft(SessionBotMain); got != "Bot 草稿" {
		t.Errorf("Bot draft after switching back = %q", got)
	}

	// Single-page sample routes still select the design tool: page 17 opens
	// Bot's history tool and page 08 keeps page 01's Mio session.
	a.GoTo(17)
	tt.Frame()
	if info := tabsRole(t, tt, ui.RoleTab, "历史"); !info.Selected {
		t.Errorf("page 17: 历史 not selected")
	}
	if info := tabsRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot"); !info.Selected {
		t.Errorf("page 17: bot tab not selected")
	}
	if got := d.Draft(SessionBotMain); got != "Bot 草稿" {
		t.Errorf("page 17 sample changed bot draft: %q", got)
	}
}

// TestPaneToggleAndCloseButton checks the top-right panel toggle and the
// right header close button, both bound to App.PanelOpen/TogglePanel.
func TestPaneToggleAndCloseButton(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)

	toggle := tabsRole(t, tt, ui.RoleButton, "切换右侧面板")
	if !toggle.Checked || !a.PanelOpen() {
		t.Fatalf("initial toggle checked=%v PanelOpen=%v, want true", toggle.Checked, a.PanelOpen())
	}
	tt.ClickAt(toggle.Bounds.Center())
	tt.Frame()
	if a.PanelOpen() {
		t.Fatal("PanelOpen still true after toggle click")
	}
	if got := tabsRole(t, tt, ui.RoleButton, "切换右侧面板"); got.Checked {
		t.Error("toggle still checked after closing the panel")
	}
	// The panel content is hidden from input while closed, but the toggle
	// reopens it.
	tabsClickRole(t, tt, ui.RoleButton, "切换右侧面板")
	if !a.PanelOpen() {
		t.Fatal("PanelOpen false after second toggle click")
	}
	if got := tabsRole(t, tt, ui.RoleButton, "切换右侧面板"); !got.Checked {
		t.Error("toggle not checked after reopening the panel")
	}

	// The right-header × closes the panel too.
	tabsClickRole(t, tt, ui.RoleButton, "收起右侧栏")
	if a.PanelOpen() {
		t.Fatal("PanelOpen true after 收起右侧栏")
	}
	if got := tabsRole(t, tt, ui.RoleButton, "切换右侧面板"); got.Checked {
		t.Error("toggle checked after 收起右侧栏")
	}

	// Page 03 has no panel: no toggle, no tools.
	a.GoTo(3)
	tt.Frame()
	if tabsHasRole(tt, ui.RoleButton, "切换右侧面板") || tabsHasRole(tt, ui.RoleButton, "收起右侧栏") {
		t.Error("page 03 should have no panel toggle or close button")
	}
	// Page 06 has a panel with its own title row: toggle yes, tools no.
	a.GoTo(6)
	tt.Frame()
	if !tabsHasRole(tt, ui.RoleButton, "切换右侧面板") {
		t.Error("page 06 should show the pane toggle")
	}
	if tabsHasRole(tt, ui.RoleTabList, "Bot 面板") {
		t.Error("page 06 should not show the tool tabs")
	}
}

// TestTabsCloseReopen checks closing the three closable session tabs, the
// neighbor switch when the active tab closes, the plus menu's recent-closed
// list, restoring from the menu, and reopening by reaching the page again.
func TestTabsCloseReopen(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)
	d := a.Demo()

	// Closing an inactive tab keeps the current page.
	if err := tt.Click("关闭统筹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("closing inactive 统筹 moved to page %d", a.Page())
	}
	if tabsHasRole(tt, ui.RoleTab, "统筹") {
		t.Fatal("统筹 tab still shown after closing")
	}
	// The sidebar entry stays, and the plus menu lists the closed tab.
	if !tabsHasRole(tt, ui.RoleButton, "统筹") {
		t.Error("sidebar 统筹 entry disappeared")
	}
	tabsClickRole(t, tt, ui.RoleMenuButton, "新建工作会话")
	if !tabsHasRole(tt, ui.RoleMenuItem, "最近关闭") {
		t.Error("plus menu has no 最近关闭 group")
	}
	restore := tabsRole(t, tt, ui.RoleMenuItem, "统筹")
	tt.ClickAt(restore.Bounds.Center())
	tt.Frame()
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Fatalf("restore 统筹: page=%d session=%q, want 2 coord", a.Page(), d.SessionID)
	}
	if info := tabsRole(t, tt, ui.RoleTab, "统筹"); !info.Selected {
		t.Error("restored 统筹 tab not selected")
	}
	if tabsHasRole(tt, ui.RoleMenuItem, "统筹") {
		t.Error("plus menu still open after choosing an item")
	}

	// Closing the active 统筹 tab moves to the next visible tab, 开发.
	if err := tt.Click("关闭统筹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 10 || d.SessionID != SessionDev {
		t.Fatalf("closing active 统筹: page=%d session=%q, want 10 dev", a.Page(), d.SessionID)
	}
	if tabsHasRole(tt, ui.RoleTab, "统筹") {
		t.Error("统筹 tab still shown after active close")
	}

	// Closing active 开发 moves to 独立审查.
	if err := tt.Click("关闭开发 · 侧栏重构"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 3 || d.SessionID != SessionReview {
		t.Fatalf("closing active 开发: page=%d session=%q, want 3 review", a.Page(), d.SessionID)
	}

	// Closing active 独立审查 moves to the fallback Bot tab (Mio/Bot stay).
	if err := tt.Click("关闭独立审查 · #14"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("closing active 独立审查: page=%d session=%q, want 5 bot-main", a.Page(), d.SessionID)
	}

	// All three closable tabs are in the menu's 最近关闭 group.
	tabsClickRole(t, tt, ui.RoleMenuButton, "新建工作会话")
	for _, title := range []string{"统筹", "开发 · 侧栏重构", "独立审查 · #14"} {
		if !tabsHasRole(tt, ui.RoleMenuItem, title) {
			t.Errorf("closed tab %q missing from 最近关闭", title)
		}
	}
	tabsClickRole(t, tt, ui.RoleMenuItem, "统筹")
	if a.Page() != 2 {
		t.Errorf("restore from menu page=%d, want 2", a.Page())
	}
	if !tabsHasRole(tt, ui.RoleTab, "统筹") {
		t.Error("统筹 tab not restored")
	}

	// Reaching a closed tab's page again reopens it. Start from a fresh
	// app on page 01, close the inactive 开发 tab, then open page 10 the
	// way the sidebar does (App.GoTo).
	a2, tt2 := tabsNewTest(t, 1, 1440, 900)
	if err := tt2.Click("关闭开发 · 侧栏重构"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if a2.Page() != 1 {
		t.Fatalf("closing inactive 开发 moved to page %d", a2.Page())
	}
	if tabsHasRole(tt2, ui.RoleTab, "开发 · 侧栏重构") {
		t.Fatal("开发 tab still shown after closing")
	}
	a2.GoTo(10)
	tt2.Frame()
	if info := tabsRole(t, tt2, ui.RoleTab, "开发 · 侧栏重构"); !info.Selected {
		t.Error("开发 tab not reopened and selected after GoTo(10)")
	}
	// Leaving page 10 keeps it open.
	a2.GoTo(1)
	tt2.Frame()
	if !tabsHasRole(tt2, ui.RoleTab, "开发 · 侧栏重构") {
		t.Error("reopened 开发 tab closed again after leaving its page")
	}
	// Closing the inactive 统筹 tab and clicking its sidebar entry also
	// reopens it via the page route.
	if err := tt2.Click("关闭统筹"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if tabsHasRole(tt2, ui.RoleTab, "统筹") {
		t.Fatal("统筹 tab still shown after closing")
	}
	if err := tt2.Click("统筹"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if a2.Page() != 2 {
		t.Errorf("sidebar 统筹 click page=%d, want 2", a2.Page())
	}
	if info := tabsRole(t, tt2, ui.RoleTab, "统筹"); !info.Selected {
		t.Error("统筹 tab not reopened via sidebar navigation")
	}
}

// TestTabsDeleteKeyClosesFocusedTab checks WAI-ARIA's Delete/Backspace close
// on a focused closable tab.
func TestTabsDeleteKeyClosesFocusedTab(t *testing.T) {
	a, tt := tabsNewTest(t, 2, 1440, 900)
	// Focus the 统筹 tab itself (not the sidebar row) before pressing Delete.
	coord := tabsRole(t, tt, ui.RoleTab, "统筹")
	// Click once to focus it through a normal click, then use the keyboard.
	tt.ClickAt(coord.Bounds.Center())
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	tt.Frame()
	if a.Page() == 2 {
		t.Fatalf("Delete on the active 统筹 tab did not close it")
	}
	if tabsHasRole(tt, ui.RoleTab, "统筹") {
		t.Error("统筹 tab still shown after Delete")
	}
	if a.Page() != 10 {
		t.Errorf("after Delete: page=%d, want 10 (neighboring 开发)", a.Page())
	}
}

// TestTabsPlusMenu checks the plus menu is always usable: with nothing
// closed it lists the existing sessions and a disabled 最近关闭：无 row;
// choosing a session switches to it. It never invents a new session.
func TestTabsPlusMenu(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)
	d := a.Demo()
	before := len(d.Tabs())

	tabsClickRole(t, tt, ui.RoleMenuButton, "新建工作会话")
	if !tabsHasRole(tt, ui.RoleMenuItem, "工作会话") {
		t.Error("plus menu missing 工作会话 group")
	}
	empty := tabsRole(t, tt, ui.RoleMenuItem, "最近关闭：无")
	if !empty.Disabled {
		t.Error("最近关闭：无 should be disabled")
	}
	// Every existing session appears as a checkable item; the active one is
	// checked.
	for _, id := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		info, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, testTabsSessionTitle(id))
		if !ok {
			t.Fatalf("plus menu missing session %q", testTabsSessionTitle(id))
		}
		if info.Checked != (id == SessionMioMain) {
			t.Errorf("plus menu %q checked=%v, want %v", testTabsSessionTitle(id), info.Checked, id == SessionMioMain)
		}
	}

	tabsClickRole(t, tt, ui.RoleMenuItemCheckBox, "独立审查 · #14")
	if a.Page() != 3 || d.SessionID != SessionReview {
		t.Fatalf("plus menu switch: page=%d session=%q, want 3 review", a.Page(), d.SessionID)
	}
	if tabsHasRole(tt, ui.RoleMenuItem, "工作会话") {
		t.Error("plus menu still open after choosing a session")
	}
	if len(d.Tabs()) != before {
		t.Errorf("session count changed from %d to %d", before, len(d.Tabs()))
	}

	// The same menu is available with nothing closed and from another tab.
	tabsClickRole(t, tt, ui.RoleMenuButton, "新建工作会话")
	if info, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "独立审查 · #14"); !ok || !info.Checked {
		t.Errorf("plus menu active session not checked: %+v (found=%v)", info, ok)
	}
	tabsClickRole(t, tt, ui.RoleMenuButton, "新建工作会话")
	if tabsHasRole(tt, ui.RoleMenuItem, "工作会话") {
		t.Error("plus button did not close the open menu")
	}
}

// TestTabsNarrowAndMidsize checks the narrow header (44px drawer menu
// button only) and the midsize layouts: 1024 and 956 keep 统筹 readable and
// scroll the session tab strip rather than squeezing labels away.
func TestTabsNarrowHeader(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 390, 844)

	menu := tabsRole(t, tt, ui.RoleButton, "打开导航菜单")
	if menu.Bounds.W != 44 || menu.Bounds.H != 44 {
		t.Errorf("narrow menu button = %v, want 44x44", menu.Bounds)
	}
	tt.ClickAt(menu.Bounds.Center())
	tt.Frame()
	if !a.DrawerOpen() {
		t.Error("menu button did not open the drawer")
	}
	// While the drawer is open its scrim is the top layer and the header is
	// behind it; its close button returns to the header.
	tabsClickRole(t, tt, ui.RoleButton, "关闭菜单")
	if a.DrawerOpen() {
		t.Error("关闭菜单 did not close the drawer")
	}
	tt.ClickAt(tabsRole(t, tt, ui.RoleButton, "打开导航菜单").Bounds.Center())
	tt.Frame()
	if !a.DrawerOpen() {
		t.Error("menu button did not reopen the drawer")
	}
	tabsClickRole(t, tt, ui.RoleButton, "关闭菜单")

	// The narrow header hides the session tabs, plus menu and pane toggle.
	for _, check := range []struct {
		role ui.AccessRole
		name string
	}{
		{ui.RoleTabList, "工作会话标签"},
		{ui.RoleTab, "统筹"},
		{ui.RoleMenuButton, "新建工作会话"},
		{ui.RoleButton, "切换右侧面板"},
		{ui.RoleTabList, "Bot 面板"},
	} {
		if tabsHasRole(tt, check.role, check.name) {
			t.Errorf("narrow header should not show %v %q", check.role, check.name)
		}
	}
}

func TestTabsMidsizeKeepsLabelsReadable(t *testing.T) {
	for _, width := range []int{1024, 956} {
		a, tt := tabsNewTest(t, 1, width, 768)
		coord := tabsRole(t, tt, ui.RoleTab, "统筹")
		if coord.Bounds.W < 80 {
			t.Errorf("width %d: 统筹 tab width = %.1f, want >= 80 (readable)", width, coord.Bounds.W)
		}
		if coord.Bounds.X+coord.Bounds.W > float32(width) {
			t.Errorf("width %d: 统筹 tab clipped out of the window: %v", width, coord.Bounds)
		}
		plus := tabsRole(t, tt, ui.RoleMenuButton, "新建工作会话")
		if plus.Bounds.X+plus.Bounds.W > float32(width) {
			t.Errorf("width %d: plus button clipped out of the window: %v", width, plus.Bounds)
		}

		// The active tab scrolls into view when a later tab's page opens.
		a.GoTo(10)
		tt.Frame()
		dev := tabsRole(t, tt, ui.RoleTab, "开发 · 侧栏重构")
		if !dev.Selected {
			t.Errorf("width %d: 开发 tab not active on page 10", width)
		}
		if dev.Bounds.W < 120 {
			t.Errorf("width %d: active 开发 tab squeezed to %.1f", width, dev.Bounds.W)
		}
		if dev.Bounds.X+dev.Bounds.W > float32(width) {
			t.Errorf("width %d: active 开发 tab outside window: %v", width, dev.Bounds)
		}
	}
}

// TestTabsExportLines makes sure no tab label is accidentally empty and the
// tab strip text stays within the design copy.
func TestTabsCopy(t *testing.T) {
	a, tt := tabsNewTest(t, 1, 1440, 900)
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Mio", "RoamBlocks 工程 Bot", "统筹", "开发 · 侧栏重构", "独立审查 · #14", "看板", "历史", "浏览器", "终端", "文件"} {
		if !strings.Contains(texts, want) {
			t.Errorf("texts missing %q: %s", want, texts)
		}
	}
	// Switching pages doesn't drop any of the five session tabs or their
	// titles.
	for _, page := range []int{2, 5, 10, 17} {
		a.GoTo(page)
		tt.Frame()
		for _, title := range []string{"Mio", "RoamBlocks 工程 Bot", "统筹", "开发 · 侧栏重构", "独立审查 · #14"} {
			if title == "Mio" {
				testTabsHomeTab(t, tt)
				continue
			}
			if !tabsHasRole(tt, ui.RoleTab, title) {
				t.Errorf("page %d: tab %q missing", page, title)
			}
		}
	}
}
