package main

// Mio desktop top chrome (#62): the session tabs in the main card header and
// the tool tabs in the right card header.
//
// Design reference: design/mio-ui v12 (1440×900, 01 light, 02–18 dark):
//
//   - 01/08  Mio tab active, right tools 看板 active;
//   - 02    统筹 active, right tools 历史 active;
//   - 05    RoamBlocks 工程 Bot active, right tools 浏览器 active;
//   - 09    RoamBlocks 工程 Bot active, right tools 终端 active;
//   - 10    开发 · 侧栏重构 active, right tools 文件 active;
//   - 17    RoamBlocks 工程 Bot active, right tools 历史 active;
//   - 12    RoamBlocks 工程 Bot active, no right card;
//   - 03    独立审查 · #14 active, no right card;
//   - 04/06/11/13/14 no session tab active;
//   - 07/15/16 (settings) and 18 draw their own header, never this one.
//
// The shell (#61) owns the layout, the cards, the sidebar, the panel open
// state and the narrow drawer; it calls the two rows registered here:
// top draws the full 52px main-card header (narrow menu button, Mio home
// tab, the four session tabs with close buttons, the new-session menu and
// the right-panel toggle), tools draws the full 52px right-card header
// (看板/历史/浏览器/终端/文件 plus the panel close button).
//
// Everything is local demo state: opening a tab routes with App.GoTo and
// keeps the shared demo (#60) session/panel selection in step; closing a
// closable session hides its tab until the page is reached again or the
// session is restored from the plus menu. No Pi session, service or file
// is touched.

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// tabsNarrowMax is the shell's <= 768px single-column layout: the
	// header keeps only the 44px drawer menu button.
	tabsNarrowMax = 768
	// tabsHeaderH is the card header height including its hairline rule.
	tabsHeaderH = 52
	// tabsTabH is .mio-home-tab / .tab height.
	tabsTabH = 36
	// tabsToolH is .rp-tab height.
	tabsToolH = 30
)

// tabsState is the per-App tab state kept in App.Local: which closable
// sessions were closed from the tab strip, and a revision signal the header
// binds to so closing or restoring a tab redraws it.
type tabsState struct {
	rev *ui.Signal[uint64]
}

func newTabsState() *tabsState {
	return &tabsState{rev: ui.NewSignal(uint64(0))}
}

func tabsStateFor(a *App) *tabsState {
	st, ok := a.Local("tabs.state", func() any { return newTabsState() }).(*tabsState)
	if !ok || st == nil {
		return newTabsState()
	}
	if st.rev == nil {
		st.rev = ui.NewSignal(uint64(0))
	}
	return st
}

func (st *tabsState) bump() {
	if st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

// tabsHoverMotion is the design's 140ms ease background/color wash of tabs
// and tool tabs (.tab / .rp-tab transitions); it does not move or scale.
var tabsHoverMotion = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// tabsTarget is the route a session tab opens and the demo pane it selects.
type tabsTarget struct {
	page int
	pane string // "" for a session without a right card (independent review)
}

// tabsSessionTargets maps the five demo sessions to their design pages.
var tabsSessionTargets = map[string]tabsTarget{
	SessionMioMain: {page: 1, pane: PaneBoard},
	SessionBotMain: {page: 5, pane: PaneBrowser},
	SessionCoord:   {page: 2, pane: PaneHistory},
	SessionDev:     {page: 10, pane: PaneFiles},
	SessionReview:  {page: 3, pane: ""},
}

// tabsToolSpec is one right-card tool tab: its demo pane, label, Kubai Line
// icon, the sample page whose panel it reuses and that sample's session. The
// live tool switch no longer routes to page or session (#127).
type tabsToolSpec struct {
	pane    string
	label   string
	icon    string
	page    int
	session string
}

// tabsToolSpecs are the five tool tabs of the right card, in design order.
var tabsToolSpecs = []tabsToolSpec{
	{PaneBoard, "看板", "kanban", 1, SessionMioMain},
	{PaneHistory, "历史", "history", 2, SessionCoord},
	{PaneBrowser, "浏览器", "globe", 5, SessionBotMain},
	{PaneTerminal, "终端", "terminal", 9, SessionBotMain},
	{PaneFiles, "文件", "folder", 10, SessionDev},
}

// tabsActiveSession returns the session whose tab is selected on page, or ""
// when no session tab is active (global board, schedule, task detail, memory
// center and updates).
func tabsActiveSession(page int) string {
	switch page {
	case 1, 8:
		return SessionMioMain
	case 2:
		return SessionCoord
	case 3:
		return SessionReview
	case 5, 9, 12, 17:
		return SessionBotMain
	case 10:
		return SessionDev
	}
	return ""
}

// tabsSelectedSession returns the session tab selected on page: the active
// session resolved through the unified dynamic resolver when the page owns a
// session shell, otherwise the design sample identity; pages without session
// tabs (board, schedule, task detail, memory, updates) select none.
func tabsSelectedSession(a *App, page int) string {
	if tabsActiveSession(page) == "" {
		return ""
	}
	if a != nil && a.Demo() != nil {
		d := a.Demo()
		if s := d.Session(d.SessionID); s != nil && !s.Archived && !sessionProjectArchived(d, s) {
			if p, ok := workspaceSessionPage(d, s.ID); ok && p == page {
				return s.ID
			}
		}
	}
	return tabsActiveSession(page)
}

// tabsActiveTool returns the design page's sample tool tab, or "".
// The live selected tab follows the current session's remembered tool in
// workspaceActiveToolNow (#127); this helper keeps the single-page default
// mapping used by regressions and fallbacks.
func tabsActiveTool(page int) string {
	return workspaceSampleTool(page)
}

func tabsClosable(kind string) bool {
	return kind == SessionKindCoord || kind == SessionKindDev || kind == SessionKindReview
}

func tabsClosableID(id string) bool {
	return id == SessionCoord || id == SessionDev || id == SessionReview
}

// tabsSessionClosable reports whether a session can be closed from the tab
// strip. Dynamic coordinator, executor and reviewer sessions are closable
// like their built-in counterparts; main and listener sessions stay pinned.
func tabsSessionClosable(a *App, sessionID string) bool {
	if a == nil || a.Demo() == nil {
		return tabsClosableID(sessionID)
	}
	return sessionTabClosable(a.Demo().Session(sessionID))
}

func tabsFallbackTitle(kind string) string {
	switch kind {
	case SessionKindMio:
		return "Mio"
	case SessionKindBot:
		return "RoamBlocks 工程 Bot"
	case SessionKindCoord:
		return "统筹"
	case SessionKindDev:
		return "开发 · 侧栏重构"
	case SessionKindReview:
		return "独立审查 · #14"
	case SessionKindListener:
		return "项目监听"
	}
	return ""
}

// tabsSessionSubtitle is the one-line role shown under a session in the
// new-session menu.
func tabsSessionSubtitle(kind string) string {
	switch kind {
	case SessionKindMio:
		return "主对话 · 常驻"
	case SessionKindBot:
		return "项目 Bot"
	case SessionKindCoord:
		return "统筹会话"
	case SessionKindDev:
		return "执行会话"
	case SessionKindReview:
		return "独立审查"
	case SessionKindListener:
		return "监听会话"
	}
	return "会话"
}

// tabsSessionTitle returns a binding for a session's title, following demo
// changes without remaking the tabs around it.
func tabsSessionTitle(a *App, sessionID, fallback string) func() string {
	return func() string {
		d := a.Demo()
		_ = a.DemoVersion().Get()
		if d != nil {
			if sess := d.Session(sessionID); sess != nil {
				// The project Bot tab follows the contact's saved name (#81).
				if sess.Kind == SessionKindBot {
					if c := d.Contact(sess.ContactID); c != nil && c.Name != "" {
						return c.Name
					}
				}
				if sess.Title != "" {
					return sess.Title
				}
			}
		}
		return fallback
	}
}

func tabsTitleNow(a *App, sessionID, fallback string) string {
	d := a.Demo()
	if d != nil {
		if sess := d.Session(sessionID); sess != nil {
			if sess.Kind == SessionKindBot {
				if c := d.Contact(sess.ContactID); c != nil && c.Name != "" {
					return c.Name
				}
			}
			if sess.Title != "" {
				return sess.Title
			}
		}
	}
	return fallback
}

// tabsActivate opens a session tab: it selects the session and routes to the
// session's design page without resetting its remembered right-pane tool or
// draft (#127). Switching back to a session therefore restores its tool.
func tabsActivate(a *App, sessionID string) {
	if a == nil {
		return
	}
	if lc := liveFor(a); lc != nil {
		if sessionID == SessionMioMain || sessionID == liveDefaultSession {
			shellLiveOpenSession(a, liveNavSession{id: liveDefaultSession})
		}
		return
	}
	if a.Demo() == nil || a.Demo().Session(sessionID) == nil {
		return
	}
	workspaceOpenSession(a, sessionID)
}

// tabsOpenTool selects a right-card tool for the current session (#127). It
// changes only the right pane: the main page, session, messages, scroll and
// draft stay as they are. The selection is remembered per session in
// Demo.Session.PaneTab via workspaceSelectTool.
func tabsOpenTool(a *App, pane string) {
	workspaceSelectTool(a, pane)
}

// tabsClose closes a closable session tab through the shared session
// workspace. Closing the active tab moves to the neighboring visible tab (and
// its page) so the strip never sits on a tab that is gone; session, messages,
// draft, attachments, scroll and unread state are kept.
func tabsClose(a *App, st *tabsState, sessionID string) {
	w := sessionWorkspaceFor(a)
	wasActive := w.ActiveSessionID() == sessionID || (a != nil && a.Demo() != nil && a.Demo().SessionID == sessionID)
	if err := w.CloseTab(sessionID); err != nil {
		return
	}
	if wasActive {
		if next := w.ActiveSessionID(); next != "" {
			_ = a.OpenSession(next)
		}
	}
	if st != nil {
		st.bump()
	}
}

// tabsRestore reopens a recently closed tab and routes to its conversation.
func tabsRestore(a *App, st *tabsState, sessionID string) {
	w := sessionWorkspaceFor(a)
	if err := w.RestoreTab(sessionID); err != nil {
		return
	}
	_ = a.OpenSession(sessionID)
	if st != nil {
		st.bump()
	}
}

// ---------------------------------------------------------------------------
// Chrome registration

func init() {
	registerChrome(tabsTopChrome, tabsToolsChrome)
}

// tabsTopChrome draws the 52px main-card header row. The row follows the
// page and the tab state signals in a Dynamic so closing a tab or arriving
// at a closed tab's page (sidebar, Ctrl+K, tool tab) updates the strip.
func tabsTopChrome(a *App) {
	if lc := liveFor(a); lc != nil {
		tabsDrawLiveTop(a, a.page.Peek(), lc)
		return
	}
	sessionManageDialogs(a)
	ui.DynamicOn(func() string {
		page := a.Page()
		st := tabsStateFor(a)
		_ = st.rev.Get()
		_ = a.DemoVersion().Get()
		return tabsTopKey(a, page, st)
	}, func(string) {
		page := a.page.Peek()
		st := tabsStateFor(a)
		tabsDrawTop(a, page, st)
	})
}

// tabsTopKey captures the structural tab-strip state so draft typing never
// remakes the header, while session switches, new dynamic Bots, renames and
// archival do (#133).
func tabsTopKey(a *App, page int, st *tabsState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d|%s|%d|", page, workspaceActiveSessionID(a), st.rev.Peek())
	d := a.Demo()
	w := sessionWorkspaceFor(a)
	for _, s := range w.OpenTabs() {
		if s == nil {
			continue
		}
		title := s.Title
		if s.Kind == SessionKindBot && d != nil {
			if c := d.Contact(s.ContactID); c != nil && c.Name != "" {
				title = c.Name
			}
		}
		fmt.Fprintf(&b, "%s:%s:%s:%d:", s.ID, s.Kind, title, w.Unread(s.ID))
	}
	if d != nil {
		if rem := d.UsageReminder(); rem.Text != "" {
			fmt.Fprintf(&b, "usage:%s:%s|", rem.Level, rem.Text)
		}
	}
	return b.String()
}

// tabsToolsChrome draws the 52px right-card header row of pages
// 01/02/05/08/09/10/17. The shell rebuilds it with the page.
func tabsToolsChrome(a *App) {
	tabsDrawTools(a, a.page.Peek())
}

// ---------------------------------------------------------------------------
// Main-card header

func tabsDrawLiveTop(a *App, page int, lc *liveClient) {
	p := palette(page == 1)
	st := liveProjectsStateOf(a, lc)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= tabsNarrowMax }
	focus := shellStateFor(a).liveFocusWorkbench
	shellStateFor(a).liveFocusWorkbench = false

	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(tabsHeaderH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.MinWidth(0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Show(narrow, func() {
			menu := tabsMenuButton(a, p)
			if focus {
				menu.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
			ui.Text(func() string {
				_ = st.watch()
				_ = lc.Watch()
				return tabsLiveSessionTitle(lc, st)
			}).Style(s.Grow(1), s.MinWidth(0), s.MarginRight(44), s.Font(kitFontSans), s.FontWeight(s.Semibold), s.TextColor(p.Ink), s.TextAlign(s.Center), s.MaxLines(1), s.Ellipsis("…"))
		})
		ui.Show(func() bool { return !narrow() }, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
				s.Grow(1), s.MinWidth(0),
			)).Children(func() {
				mio := liveNavSession{id: liveDefaultSession}
				home := ui.Row().Style(s.Dynamic(func() s.Attr {
					return tabsTabPillStyle(p, page == 1 && lc.WatchScope() == mio.scope(), false)
				})).Role(ui.RoleButton).Label("Mio").Focusable().OnClick(func() { shellLiveOpenSession(a, mio) }).Children(func() {
					avatar(true, 16)
					ui.Text("Mio").Style(s.NoWrap(true))
				})
				if focus {
					home.AutoFocus(ui.FocusOptions{PreventScroll: true})
				}
				tabsDrawLiveSessionStrip(a, lc, st, p, page)
				tabsPlusButtonWith(p, "工作会话", func(m *ui.Menu) {
					m.MaxWidth(300)
					m.Item("新建项目 Bot").OnClick(func() { shellOpenLiveProject(a, "") })
					items := tabsLiveSessions(lc, st)
					if len(items) > 0 {
						m.Separator()
					}
					for _, n := range items {
						m.Item(n.title).Checked(lc.WatchScope() == n.scope()).OnClick(func() { shellLiveOpenSession(a, n) })
					}
				})
			})
		})
		notificationBellButton(a, page == 1)
		ui.Show(func() bool { return !narrow() && a.HasPanel() }, func() { tabsPaneToggle(a, p) })
	})
}

func tabsLiveSessionTitle(lc *liveClient, st *liveProjectsState) string {
	active := liveScopeKey(lc.ProjectID(), lc.SessionID())
	for _, n := range tabsLiveSessions(lc, st) {
		if n.scope() == active {
			return n.title
		}
	}
	return liveActiveSessionTitle(lc.Snapshot())
}

func tabsLiveSessions(lc *liveClient, st *liveProjectsState) []liveNavSession {
	cat := readLiveNavCatalog(st)
	rows := cat.topics
	known := make(map[string]bool)
	for _, n := range rows {
		known[n.scope()] = true
	}
	for _, proj := range cat.projects {
		if proj.main.id != "" {
			rows = append(rows, proj.main)
			known[proj.main.scope()] = true
		}
		for _, n := range proj.children {
			rows = append(rows, n)
			known[n.scope()] = true
		}
	}
	// A restored conversation can load before the project list. Use its real
	// session record until the corresponding catalog arrives.
	lc.mu.Lock()
	projectID, sessionID := lc.projectID, lc.sessionID
	var active liveSession
	for _, sess := range lc.sessions {
		if sess.ID == sessionID {
			active = sess
			break
		}
	}
	lc.mu.Unlock()
	if projectID == "" && sessionID == liveDefaultSession {
		return rows
	}
	if projectID != "" {
		st.mu.Lock()
		proj := st.findProjectLocked(projectID)
		st.mu.Unlock()
		if proj != nil && proj.State == "archived" {
			return rows
		}
	}
	if active.ID != "" && !active.Archived {
		n := liveNavSessionOf(active)
		if n.projectID == projectID && !known[n.scope()] {
			rows = append(rows, n)
		}
	}
	return rows
}

// A tab is a window-local handle onto a real conversation, not a synthetic
// session. Closing it hides the handle without archiving the conversation.
type tabsLiveState struct {
	order []string
	rev   *ui.Signal[uint64]
}

func tabsLiveStateFor(a *App) *tabsLiveState {
	return a.Local("tabs.live", func() any { return &tabsLiveState{rev: ui.NewSignal(uint64(0))} }).(*tabsLiveState)
}

func tabsWatchLiveScope(a *App, lc *liveClient) {
	st := tabsLiveStateFor(a)
	ui.Watch(lc.WatchScope, func(scope, _ string) {
		if scope == (liveNavSession{id: liveDefaultSession}).scope() || slices.Contains(st.order, scope) {
			return
		}
		st.order = append(st.order, scope)
		st.rev.Set(st.rev.Peek() + 1)
	})
}

func tabsDrawLiveSessionStrip(a *App, lc *liveClient, st *liveProjectsState, p Colors, page int) {
	local := tabsLiveStateFor(a)
	ui.DynamicOnFunc(func() []liveNavSession {
		_ = st.watch()
		_ = lc.Watch()
		_ = local.rev.Get()
		catalog := tabsLiveSessions(lc, st)
		var items []liveNavSession
		for _, scope := range local.order {
			for _, n := range catalog {
				if n.scope() == scope {
					items = append(items, n)
					break
				}
			}
		}
		return items
	}, func(items []liveNavSession) {
		if len(items) == 0 {
			return
		}
		tabsTabSeparator(p)
		ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Height(tabsTabH),
			s.Shrink(1), s.MinWidth(0), s.Overflow(s.ScrollX),
		)).Scrollbars(false).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Height(tabsTabH), s.NoShrink(true),
			)).Role(ui.RoleTabList).Label("工作会话标签").Children(func() {
				for i, n := range items {
					selected := func() bool { return page == 1 && lc.WatchScope() == n.scope() }
					closable := n.role != "main" && n.role != "listener"
					closeTab := func() {
						local.order = slices.DeleteFunc(local.order, func(scope string) bool { return scope == n.scope() })
						local.rev.Set(local.rev.Peek() + 1)
						if lc.WatchScope() != n.scope() {
							return
						}
						switch {
						case i+1 < len(items):
							shellLiveOpenSession(a, items[i+1])
						case i > 0:
							shellLiveOpenSession(a, items[i-1])
						default:
							shellLiveOpenSession(a, liveNavSession{id: liveDefaultSession})
						}
					}
					tab := ui.Row().Style(s.Dynamic(func() s.Attr { return tabsTabPillStyle(p, selected(), closable) })).
						Role(ui.RoleTab).Label(n.title).Checked(selected).Focusable().OnClick(func() { shellLiveOpenSession(a, n) })
					if closable {
						tab = tab.Group().OnKey(func(k ui.KeyEvent) bool {
							if k.Mods == 0 && (k.Key == ui.KeyDelete || k.Key == ui.KeyBackspace) {
								closeTab()
								return true
							}
							return false
						})
					}
					tab.Children(func() {
						liveNavSessionIcon(shellColors{p: p}, n, 14)
						ui.Text(n.title).Style(s.MinWidth(0), s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"))
						if closable {
							tabsTabClose(a, p, false, func() string { return n.title }, closeTab)
						}
					})
					ui.Watch(selected, func(active, _ bool) {
						if active {
							tab.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						}
					})
				}
			})
		})
	}, slices.Equal)
}

func tabsDrawTop(a *App, page int, st *tabsState) {
	light := page == 1
	p := palette(light)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= tabsNarrowMax }

	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(tabsHeaderH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.MinWidth(0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		// Narrow (<=768px): the 44px menu button opens the shell drawer;
		// the session tabs are hidden by the design's mobile rules.
		ui.Show(narrow, func() {
			tabsMenuButton(a, p)
		})

		ui.Show(func() bool { return !narrow() }, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
				s.Grow(1), s.MinWidth(0),
			)).Children(func() {
				active := tabsSelectedSession(a, page)
				tabsHomeTab(a, p, active == SessionMioMain)
				tabsTabSeparator(p)

				// The session tabs keep their natural widths (up to the
				// design's 200px cap) and scroll sideways when the main card
				// narrows, instead of squeezing labels like 统筹 to nothing;
				// the plus button stays fixed after the visible strip.
				strip := ui.Box().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center),
					s.Height(tabsTabH), s.Shrink(1), s.MinWidth(0),
					s.Overflow(s.ScrollX),
				)).Scrollbars(false)
				var activeEl ui.Element
				strip.Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
						s.Height(tabsTabH), s.NoShrink(true),
					)).Role(ui.RoleTabList).Label("工作会话标签").Children(func() {
						for _, sess := range sessionWorkspaceFor(a).OpenTabs() {
							if sess == nil || sess.Kind == SessionKindMio {
								continue
							}
							el := tabsSessionTab(a, p, sess.ID, sess.Kind, active == sess.ID, st)
							if active == sess.ID {
								activeEl = el
							}
						}
					})
				})
				if activeEl.Valid() {
					activeEl.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
				}
				tabsPlusButton(a, p)
			})
		})

		// Global notification entry (#148): visible on wide and narrow windows on
		// every page with the top chrome.
		notificationBellButton(a, light)

		// Global simulated connection toggle (#138): visible on wide and narrow
		// windows on every page with the top chrome.
		connectionToggle(a, light)

		// #143 80% / 超限用量提醒：达到阈值时在顶栏轻提示，不中断当前任务。
		// 窄窗显示紧凑提醒，保持与宽窗相同的无障碍名称和点击进入预算页。
		ui.Show(func() bool { return !narrow() }, func() {
			usageTopReminder(a, p)
		}, func() {
			usageTopReminderCompact(a, p)
		})

		// Right-panel toggle: the shell hides the panel on narrow windows,
		// so the toggle shows only on the wide layout of pages with a panel.
		ui.Show(func() bool { return !narrow() && a.HasPanel() }, func() {
			tabsPaneToggle(a, p)
		})
	})
}

// tabsMenuButton is the 44px narrow-window drawer menu button (.m-menu-btn).
func tabsMenuButton(a *App, p Colors) ui.Element {
	el := ui.Row().Style(s.Of(
		s.Width(44), s.Height(44), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	)).Role(ui.RoleButton).Focusable().Label("打开导航菜单").OnClick(a.ToggleDrawer)
	return el.Children(func() {
		icon("sidebar", 18, p.Muted)
	})
}

// tabsTabPillStyle is the shared .mio-home-tab / .tab look: 36px high, 12px
// corners, 7px gap, 12px medium text; hover wash or the selected wash.
func tabsTabPillStyle(p Colors, active, closable bool) s.Attr {
	bg := s.Transparent
	fg := p.Muted
	hoverBg := p.Hover()
	padRight := float32(12)
	if closable {
		// The 16px close hit box centers the 12px icon with 2px each side,
		// matching .tab-close's 2px inset + 12px icon + 12px padding.
		padRight = 10
	}
	if active {
		bg = p.Active()
		fg = p.Ink
		hoverBg = p.Active()
	}
	return s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
		s.Height(tabsTabH), s.NoShrink(true), s.MaxWidth(200),
		s.PaddingLeft(12), s.PaddingRight(padRight), s.Radius(kitRadiusInner),
		s.Background(bg), s.TextColor(fg),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), tabsHoverMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)
}

// tabsHomeTab is the permanent Mio home tab before the separator. It is a
// plain button with aria-current in the design, not a tab of the session
// tablist.
func tabsHomeTab(a *App, p Colors, active bool) {
	title := tabsSessionTitle(a, SessionMioMain, "Mio")
	el := ui.Row().Style(s.Of(tabsTabPillStyle(p, active, false), s.NoShrink(true))).
		Role(ui.RoleButton).Label(title).Focusable().
		OnClick(func() { tabsActivate(a, SessionMioMain) })
	if active {
		el = el.Current(ui.CurrentPage)
	}
	el.Children(func() {
		tabsSessionIcon(a, SessionMioMain, SessionKindMio, p.Muted)
		ui.Text(title).Style(s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
	})
}

// tabsTabSeparator is the 1×16px rule between the Mio home tab and the
// session tablist (.tab-sep), with its 4px inline margins.
func tabsTabSeparator(p Colors) {
	ui.Box().Style(s.Of(
		s.Width(1), s.Height(16), s.NoShrink(true),
		s.Background(p.Strong), s.MarginLeft(4), s.MarginRight(4),
	))
}

// tabsSessionTab is one closable or permanent session tab of the tablist.
func tabsSessionTab(a *App, p Colors, sessionID, kind string, active bool, st *tabsState) ui.Element {
	closable := tabsSessionClosable(a, sessionID)
	title := tabsSessionTitle(a, sessionID, tabsFallbackTitle(kind))
	col := p.Muted
	if active {
		col = p.Ink
	}
	el := ui.Row().Style(tabsTabPillStyle(p, active, closable)).
		Role(ui.RoleTab).Label(title).Checked(active).Focusable().
		OnClick(func() { tabsActivate(a, sessionID) }).
		ContextMenu(func(m *ui.Menu) { sessionManageMenu(a, sessionID, m) })
	if closable {
		// WAI-ARIA tabs close with Delete/Backspace on the tab itself, as
		// MyGo's own TabsBase does; the × inside the tab is presentational
		// to assistive technology and takes only pointer clicks.
		el = el.Group().OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 || (k.Key != ui.KeyDelete && k.Key != ui.KeyBackspace) {
				return false
			}
			tabsClose(a, st, sessionID)
			return true
		})
	}
	el.Children(func() {
		tabsSessionIcon(a, sessionID, kind, col)
		ui.Text(title).Style(s.MinWidth(0), s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"))
		if closable {
			tabsTabClose(a, p, active, title, func() {
				tabsClose(a, st, sessionID)
			})
		}
	})
	return el
}

// tabsSessionIcon draws the leading icon or avatar of a session tab: the
// Mio avatar, the engineering Bot avatar, the branch for 统筹, the live spin
// ring for 开发, the shield for 独立审查.
func tabsSessionIcon(a *App, sessionID, kind string, col s.Color) {
	switch kind {
	case SessionKindMio:
		avatar(true, 16)
	case SessionKindBot:
		// The project Bot tab follows its own contact avatar (#81/#133).
		contactID := ContactBotID
		if a != nil && a.Demo() != nil {
			if sess := a.Demo().Session(sessionID); sess != nil && sess.ContactID != "" {
				contactID = sess.ContactID
			}
		}
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			p12ContactAvatar(a, contactID, 14)
		})
	case SessionKindCoord:
		icon("git-branch", 14, col)
	case SessionKindDev:
		kitSpinRing()
	case SessionKindReview:
		icon("shield", 14, col)
	case SessionKindListener:
		icon("clock", 14, col)
	default:
		avatar(false, 14)
	}
}

// tabsTabClose is the .tab-close × button of a closable tab: a 12px icon in
// a 16×16 hit box, 45% opacity at rest, 75% while the tab is selected or
// hovered. It closes only its own tab (the tab row's click is the parent).
func tabsTabClose(a *App, p Colors, active bool, title func() string, onClose func()) {
	col := p.Muted
	if active {
		col = p.Ink
	}
	style := s.Of(
		s.Width(16), s.Height(16), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(4), s.Cursor(s.CursorPointer),
		s.Opacity(0.45),
		s.Hover(s.Opacity(0.9)),
	)
	if active {
		style = s.Of(style, s.Opacity(0.75), s.Hover(s.Opacity(0.95)))
	} else {
		style = s.Of(style, s.GroupHover(s.Opacity(0.75)))
	}
	el := ui.Box().Style(style).Role(ui.RoleButton).AccessHidden(true).
		Label(func() string { return "关闭" + title() }).
		OnClick(onClose)
	el.Children(func() {
		icon("x", 12, col)
	})
}

// tabsPlusButton is the 36×36 plus button after the tabs. It opens a local
// menu of the existing sessions and recently closed tabs; no session or
// project is created from thin air.
func tabsPlusButton(a *App, p Colors) {
	tabsPlusButtonWith(p, "新建工作会话", func(m *ui.Menu) { tabsBuildPlusMenu(a, m) })
}

func tabsPlusButtonWith(p Colors, label string, fill func(*ui.Menu)) {
	el := ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	)).Role(ui.RoleButton).Focusable().Label(label).
		PopoverMenuButton(fill,
			ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Offset: 6}})
	el.Children(func() {
		icon("plus", 16, p.Muted)
	})
}

// tabsBuildPlusMenu fills the plus button's local menu: creating a new local
// session, switching among open tabs, restoring archived sessions and
// reopening recently closed tabs. With nothing closed the menu still lists
// the open sessions, so it is always usable.
func tabsBuildPlusMenu(a *App, m *ui.Menu) {
	st := tabsStateFor(a)
	d := a.Demo()
	if d == nil || m == nil {
		return
	}
	w := sessionWorkspaceFor(a)
	active := tabsSelectedSession(a, a.page.Peek())
	m.MaxWidth(300)

	m.Item("新建会话").Subtitle("本地模拟 · 执行会话").OnClick(func() { tabsNewSession(a) })
	m.Separator()
	m.Item("工作会话").Disabled(true)
	for _, sess := range w.OpenTabs() {
		if sess == nil {
			continue
		}
		id, kind := sess.ID, sess.Kind
		title := tabsTitleNow(a, id, tabsFallbackTitle(kind))
		m.Item(title).Subtitle(tabsSessionSubtitle(kind)).Checked(id == active).
			OnClick(func() { tabsActivate(a, id) })
	}

	var archived []*Session
	for _, sess := range d.Sessions {
		if sess == nil || !sess.Archived || sessionProjectArchived(d, sess) {
			continue
		}
		archived = append(archived, sess)
	}
	if len(archived) > 0 {
		m.Separator()
		m.Item("已归档会话").Disabled(true)
		for _, sess := range archived {
			id := sess.ID
			title := tabsTitleNow(a, id, tabsFallbackTitle(sess.Kind))
			m.Item(title).Subtitle("已归档").Trailing("恢复").
				OnClick(func() {
					if err := w.RestoreSession(id); err != nil {
						return
					}
					_ = a.OpenSession(id)
					st.bump()
				})
		}
	}

	m.Separator()
	closed := w.ClosedTabs()
	if len(closed) == 0 {
		m.Item("最近关闭：无").Disabled(true)
		return
	}
	m.Item("最近关闭").Disabled(true)
	for _, sess := range closed {
		id := sess.ID
		title := tabsTitleNow(a, id, tabsFallbackTitle(sess.Kind))
		m.Item(title).Subtitle("已关闭").Trailing("恢复").
			OnClick(func() { tabsRestore(a, st, id) })
	}
}

// tabsNewSession creates a local executor session for the active project Bot
// (or the default RoamBlocks Bot), registers its searchable history entry and
// opens it as a new tab through the unified session entry.
func tabsNewSession(a *App) {
	d := a.Demo()
	if d == nil {
		return
	}
	projectID := ContactBotID
	if sess := d.Session(d.SessionID); sess != nil {
		if c := d.Contact(sess.ContactID); c != nil && c.Kind == ContactKindBot {
			projectID = c.ID
		}
	}
	sess, err := createProjectRoleSession(a, projectID, RoleExecutor)
	if err != nil {
		return
	}
	w := sessionWorkspaceFor(a)
	if _, err := w.AdoptSession(sess.ID); err != nil {
		return
	}
	_ = a.OpenSession(sess.ID)
	tabsStateFor(a).bump()
}

// tabsPaneToggle is the 36×36 top-right panel toggle (.icon-btn): active
// wash while App.PanelOpen, toggling the shell's right card.
func tabsPaneToggle(a *App, p Colors) {
	el := ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
		s.Checked(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label("切换右侧面板").OnClick(a.TogglePanel).Group()
	el.Checked(func() bool { return a.PanelOpen() })
	el.Children(func() {
		ui.ZStack().Style(s.Width(18), s.Height(18)).Children(func() {
			icon("panel-right", 18, p.Muted)
			// The icon takes --ink while the panel is open (design
			// .icon-btn.active) and on hover (.icon-btn:hover), through the
			// same PanelOpen binding as Checked and the button's group.
			ui.Box().Style(
				s.Width(18), s.Height(18),
				s.Opacity(func() float32 {
					if a.PanelOpen() {
						return 1
					}
					return 0
				}),
				s.GroupHover(s.Opacity(1)),
			).Children(func() {
				icon("panel-right", 18, p.Ink)
			})
		})
	})
}

// ---------------------------------------------------------------------------
// Right-card header (tools)

func tabsDrawTools(a *App, page int) {
	light := page == 1
	p := palette(light)
	if lc := liveFor(a); lc != nil {
		ui.Dynamic(func() {
			active := lc.WatchPanelTab()
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(tabsHeaderH), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2),
				s.Padding(8, 10), s.MinWidth(0),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(1),
					s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip),
				)).Role(ui.RoleTabList).Label("Bot 面板").Children(func() {
					for _, spec := range tabsToolSpecs {
						spec := spec
						tabsToolTabWith(p, spec, active == spec.pane, func() {
							lc.SetActivePanelTab(spec.pane)
						})
					}
				})
				tabsPaneClose(a, p)
			})
		})
		return
	}
	active := workspaceActiveToolNow(a, page)

	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(tabsHeaderH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2),
		s.Padding(8, 10), s.MinWidth(0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(1),
			s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip),
		)).Role(ui.RoleTabList).Label("Bot 面板").Children(func() {
			for _, spec := range tabsToolSpecs {
				spec := spec
				tabsToolTab(a, p, spec, active == spec.pane)
			}
		})
		tabsPaneClose(a, p)
	})
}

// tabsToolTab is one .rp-tab: 30px high, 9px corners, 3px gap, 12px medium
// text with a 12px Kubai Line icon.
func tabsToolTab(a *App, p Colors, spec tabsToolSpec, active bool) {
	tabsToolTabWith(p, spec, active, func() { tabsOpenTool(a, spec.pane) })
}

func tabsToolTabWith(p Colors, spec tabsToolSpec, active bool, onClick func()) {
	bg := s.Transparent
	fg := p.Subtle
	hoverBg := p.Hover()
	hoverFg := p.Muted
	iconCol := p.Subtle
	if active {
		bg = p.Active()
		fg = p.Ink
		hoverBg = p.Active()
		hoverFg = p.Ink
		iconCol = p.Ink
	}
	el := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
		s.Height(tabsToolH), s.NoShrink(true),
		s.PaddingLeft(5), s.PaddingRight(5), s.Radius(9),
		s.Background(bg), s.TextColor(fg),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), tabsHoverMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
	)).Role(ui.RoleTab).Label(spec.label).Checked(active).Focusable().
		OnClick(onClick)
	el.Children(func() {
		icon(spec.icon, 12, iconCol)
		ui.Text(spec.label).Style(s.NoWrap(true), s.MaxLines(1))
	})
}

// tabsPaneClose is the 24×24 × button at the end of the right-card header
// (#mio-pane-close) that closes the shell's right card.
func tabsPaneClose(a *App, p Colors) {
	el := ui.Box().Style(s.Of(
		s.Width(24), s.Height(24), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	)).Role(ui.RoleButton).Focusable().Label("收起右侧栏").OnClick(a.TogglePanel)
	el.Children(func() {
		icon("x", 13, p.Muted)
	})
}
