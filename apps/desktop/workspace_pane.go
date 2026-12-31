package main

// #127 · 独立右栏工作区。
//
// 看板、历史、浏览器、终端和文件五个右栏工具不再绑定在固定的会话页上：
// 每个会话在 Demo 里各自保存当前工具（Session.PaneTab），点击右栏工具只切换
// 当前会话的右栏内容，不改变主页面、消息、滚动位置和草稿。切换回会话时恢复
// 该会话上次选中的工具与草稿。单页截图和原生交互回归仍通过 -page、Ctrl+K
// 页码和 App.GoTo 的样例入口恢复定稿默认工具。
//
// 右栏面板复用 01/02/05/09/10 注册的绘制函数；面板与整窗浮层按当前工具解析，
// 不依赖 current page 等于工具样例页。全部状态只在内存中，不连接真实服务。

import "github.com/egoist/mygo/ui"

// workspacePaneState is the per-App revision signal bumped when the right-pane
// tool changes. It is separate from DemoVersion so typing in the composer (which
// bumps DemoVersion on every keystroke) does not rebuild the right pane; only a
// tool switch redraws the right card header and body.
type workspacePaneState struct {
	rev *ui.Signal[uint64]
}

func workspacePaneStateFor(a *App) *workspacePaneState {
	st, _ := a.Local("workspace.pane", func() any {
		return &workspacePaneState{rev: ui.NewSignal(uint64(0))}
	}).(*workspacePaneState)
	if st == nil {
		return &workspacePaneState{rev: ui.NewSignal(uint64(0))}
	}
	if st.rev == nil {
		st.rev = ui.NewSignal(uint64(0))
	}
	return st
}

// workspaceWatch subscribes the calling binding to right-pane tool changes.
func workspaceWatch(a *App) {
	_ = workspacePaneStateFor(a).rev.Get()
}

func workspaceBump(a *App) {
	st := workspacePaneStateFor(a)
	st.rev.Set(st.rev.Peek() + 1)
}

// workspaceToolByPane returns the tool tab spec of a pane key.
func workspaceToolByPane(pane string) (tabsToolSpec, bool) {
	for _, spec := range tabsToolSpecs {
		if spec.pane == pane {
			return spec, true
		}
	}
	return tabsToolSpec{}, false
}

// workspaceValidTool reports whether pane is one of the five right-pane tools.
func workspaceValidTool(pane string) bool {
	_, ok := workspaceToolByPane(pane)
	return ok
}

// workspaceSampleTool is the design's default tool for a page's single-page
// sample (-page, Ctrl+K page number, direct App.GoTo sample entry).
func workspaceSampleTool(page int) string {
	switch page {
	case 1, 8:
		return PaneBoard
	case 2, 17:
		return PaneHistory
	case 5:
		return PaneBrowser
	case 9:
		return PaneTerminal
	case 10:
		return PaneFiles
	}
	return ""
}

// workspaceActiveSessionID resolves the one active conversation for the
// current page. Every right-pane and screenshot path uses this resolver: the
// page's session mapping first (so Back and leaving Ctrl+K land on the right
// session), then Demo's active session on pages without a session tab.
func workspaceActiveSessionID(a *App) string {
	if a == nil {
		return ""
	}
	d := a.Demo()
	page := a.page.Peek()
	if d != nil {
		// Dynamic sessions share the design shells (page 5 for main/listener,
		// 2 for planner, 10 for executor, 3 for reviewer). When the current
		// Demo session maps to this page it wins over the page's fixed sample
		// identity, so same-shell switches such as two bots on page 5 update
		// live (#133).
		if sess := d.Session(d.SessionID); sess != nil && !sess.Archived && !sessionProjectArchived(d, sess) {
			if p, ok := workspaceSessionPage(d, sess.ID); ok && p == page {
				return sess.ID
			}
		}
	}
	if id := tabsActiveSession(page); id != "" && d != nil && d.Session(id) != nil {
		return id
	}
	if d != nil {
		if d.SessionID != "" && d.Session(d.SessionID) != nil {
			return d.SessionID
		}
		if sess := d.ActiveSession(); sess != nil {
			return sess.ID
		}
	}
	return tabsActiveSession(page)
}

// workspaceActiveToolNow reads the active tool of the current conversation.
// It uses no signal Get so callers can render outside a binding; bindings that
// must follow tool switches call workspaceWatch first. Tool pages derive the
// selected tool from the active session's PaneTab, never from page == fixed.
func workspaceActiveToolNow(a *App, page int) string {
	if !shellPageHasTools(page) {
		return ""
	}
	if a != nil {
		if id := workspaceActiveSessionID(a); id != "" {
			if d := a.Demo(); d != nil {
				if sess := d.Session(id); sess != nil && validPaneTab(sess.PaneTab) {
					return sess.PaneTab
				}
			}
		}
	}
	return workspaceSampleTool(page)
}

// workspaceActiveTool is the binding form used by components that have not
// already subscribed to workspacePaneState.
func workspaceActiveTool(a *App, page int) string {
	workspaceWatch(a)
	return workspaceActiveToolNow(a, page)
}

// workspaceCurrentSessionID returns the session of the current conversation.
// Tool actions such as browser screenshots use the same resolver as the right
// pane and session tabs instead of a fixed session.
func workspaceCurrentSessionID(a *App) string {
	return workspaceActiveSessionID(a)
}

// workspaceSelectTool switches the right-pane tool of the current session
// without changing the main page, conversation, messages, scroll or draft.
// The selection is stored on the Demo session (Session.PaneTab), so switching
// to another session and back restores this session's tool.
func workspaceSelectTool(a *App, pane string) bool {
	if a == nil || !workspaceValidTool(pane) {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	sessionID := workspaceActiveSessionID(a)
	sess := d.Session(sessionID)
	if sess == nil {
		return false
	}
	if sess.PaneTab == pane {
		return true
	}
	if d.SessionID != sessionID || d.Nav != NavChat || d.TaskID != "" {
		if !d.OpenSession(sessionID) {
			return false
		}
	}
	if !d.SelectPane(pane) {
		return false
	}
	workspaceBump(a)
	return true
}

// workspacePanelPageNow resolves which registered panel draw to reuse for the
// current page and active tool. Tool panels come from 01/02/05/09/10; sample
// pages 08 and 17 keep their own simplified panels when their design tool is
// active. Self-titled panels 06/11/13/14 keep their page panel.
func workspacePanelPageNow(a *App, page int) int {
	if a == nil {
		return 0
	}
	if !shellPageHasTools(page) {
		if _, ok := a.routes.panels[page]; ok {
			return page
		}
		return 0
	}
	tool := workspaceActiveToolNow(a, page)
	if page == 8 && tool == PaneBoard {
		if _, ok := a.routes.panels[8]; ok {
			return 8
		}
	}
	if page == 17 && tool == PaneHistory {
		if _, ok := a.routes.panels[17]; ok {
			return 17
		}
	}
	if spec, ok := workspaceToolByPane(tool); ok {
		if _, exists := a.routes.panels[spec.page]; exists {
			return spec.page
		}
	}
	if _, ok := a.routes.panels[page]; ok {
		return page
	}
	return 0
}

// workspaceOverlayPagesNow returns the overlay registrations to draw above the
// shell: the current page's own overlay plus the overlay of the active tool
// (browser full preview on 05, terminal full screen on 09), each once.
func workspaceOverlayPagesNow(a *App, page int) []int {
	ids := make([]int, 0, 2)
	if pageOverlayPage(page) {
		ids = append(ids, page)
	}
	if shellPageHasTools(page) {
		tool := workspaceActiveToolNow(a, page)
		extra := 0
		switch tool {
		case PaneBrowser:
			extra = 5
		case PaneTerminal:
			extra = 9
		}
		if extra != 0 && extra != page && pageOverlayPage(extra) {
			ids = append(ids, extra)
		}
	}
	return ids
}

func pageOverlayPage(page int) bool {
	shellRegMu.RLock()
	defer shellRegMu.RUnlock()
	_, ok := shellOverlayFns[page]
	return ok
}

// OpenSession is the general entry for moving to an existing session without
// resetting its remembered right-pane tool or draft. It is used by session
// tabs, sidebar/drawer rows, session links, Back and #133 dynamic sessions.
func (a *App) OpenSession(sessionID string) bool {
	return a.openSessionAt(sessionID, 0)
}

// OpenSessionAt opens an existing session on an explicit registered page.
// #133 dynamic sessions can supply their own page; the session's PaneTab and
// draft are preserved and no sample defaults are applied.
func (a *App) OpenSessionAt(sessionID string, page int) bool {
	return a.openSessionAt(sessionID, page)
}

func (a *App) openSessionAt(sessionID string, page int) bool {
	if a == nil || sessionID == "" {
		return false
	}
	d := a.Demo()
	if d == nil || d.Session(sessionID) == nil {
		return false
	}
	if page <= 0 {
		resolved, ok := workspaceSessionPage(d, sessionID)
		if !ok {
			return false
		}
		page = resolved
	} else if !a.validTarget(page) {
		return false
	}
	if d.SessionID != sessionID || d.Nav != NavChat || d.TaskID != "" {
		if !d.OpenSession(sessionID) {
			return false
		}
	}
	if !isBuiltInSessionID(sessionID) {
		if sess := d.Session(sessionID); sess != nil && !sess.Archived && !sessionProjectArchived(d, sess) {
			_, _ = sessionWorkspaceFor(a).AdoptSession(sessionID)
		}
	}
	workspaceNoteActiveSession(a, sessionID)
	a.goToPage(page, false)
	return true
}

// workspaceOpenSession keeps the internal call sites readable.
func workspaceOpenSession(a *App, sessionID string) bool {
	return a.OpenSession(sessionID)
}

// workspaceSessionPage maps a session to its design page. Sessions with a
// matching Kind fall back to their page so dynamic Bot sessions (#133) can
// reuse this path.
func workspaceSessionPage(d *Demo, sessionID string) (int, bool) {
	if target, ok := tabsSessionTargets[sessionID]; ok && target.page > 0 {
		return target.page, true
	}
	if d != nil {
		if sess := d.Session(sessionID); sess != nil {
			switch sess.Kind {
			case SessionKindMio:
				return 1, true
			case SessionKindBot, SessionKindListener:
				return 5, true
			case SessionKindCoord:
				return 2, true
			case SessionKindDev:
				return 10, true
			case SessionKindReview:
				return 3, true
			}
		}
	}
	return 0, false
}

// workspaceSetSessionPane opens sessionID (if needed) and selects pane on it.
// Only changes are written, so starting a page sample does not bump Demo when
// the state already matches.
func workspaceSetSessionPane(d *Demo, sessionID, pane string) {
	if d == nil || d.Session(sessionID) == nil {
		return
	}
	if d.SessionID != sessionID || d.Nav != NavChat || d.TaskID != "" {
		if !d.OpenSession(sessionID) {
			return
		}
	}
	if pane != "" {
		if sess := d.Session(sessionID); sess != nil && sess.PaneTab != pane {
			d.SelectPane(pane)
		}
	}
}

// workspaceSyncSessionForPage repairs Demo's active session after Back or
// leaving Ctrl+K, without applying sample tool defaults or resetting PaneTab.
func workspaceSyncSessionForPage(a *App, page int) {
	if a == nil || a.routes.shell == nil {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	// A dynamic session that already maps to this page survives Back and
	// leaving Ctrl+K; only repair when the active session belongs elsewhere.
	if sess := d.Session(d.SessionID); sess != nil && !sess.Archived && !sessionProjectArchived(d, sess) {
		if p, ok := workspaceSessionPage(d, sess.ID); ok && p == page {
			return
		}
	}
	sessionID := tabsActiveSession(page)
	if sessionID == "" || d.Session(sessionID) == nil {
		return
	}
	// Only repair the active session pointer. Do not call OpenSession when it
	// already matches, because that would clear a task selection chosen by a
	// palette action right before Back (for example task #14 -> page 11).
	if d.SessionID != sessionID {
		d.OpenSession(sessionID)
	}
	workspaceNoteActiveSession(a, sessionID)
}

// workspaceSyncSample restores the design page's sample session, pane and nav
// for -page, Ctrl+K page numbers and direct App.GoTo sample entries. Page 08
// is a full-window overlay sample: opening it keeps the current session's
// remembered tool so closing the palette restores it unchanged.
func workspaceSyncSample(a *App, page int) {
	if a == nil || a.routes.shell == nil {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	switch page {
	case 1:
		workspaceSetSessionPane(d, SessionMioMain, PaneBoard)
		workspaceNoteActiveSession(a, SessionMioMain)
	case 2:
		workspaceSetSessionPane(d, SessionCoord, PaneHistory)
		workspaceNoteActiveSession(a, SessionCoord)
	case 3:
		workspaceSetSessionPane(d, SessionReview, "")
		workspaceNoteActiveSession(a, SessionReview)
	case 4:
		if d.Nav != NavBoard || d.TaskID != "" {
			d.BackToBoard()
		}
	case 5:
		workspaceSetSessionPane(d, SessionBotMain, PaneBrowser)
		workspaceNoteActiveSession(a, SessionBotMain)
	case 6:
		if d.Nav != NavSchedule {
			d.SelectNav(NavSchedule)
		}
	case 7, 15, 16:
		if d.Nav != NavSettings {
			d.SelectNav(NavSettings)
		}
	case 9:
		workspaceSetSessionPane(d, SessionBotMain, PaneTerminal)
		workspaceNoteActiveSession(a, SessionBotMain)
	case 10:
		workspaceSetSessionPane(d, SessionDev, PaneFiles)
		workspaceNoteActiveSession(a, SessionDev)
	case 11:
		if d.TaskID == "" {
			d.OpenTask("#12")
		}
	case 13:
		if d.Nav != NavMemory {
			d.SelectNav(NavMemory)
		}
	case 14:
		if d.Nav != NavUpdate {
			d.SelectNav(NavUpdate)
		}
	case 17:
		workspaceSetSessionPane(d, SessionBotMain, PaneHistory)
		workspaceNoteActiveSession(a, SessionBotMain)
	}
}
