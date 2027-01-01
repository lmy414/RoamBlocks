package main

// The shell's navigation parts: the 52px workbench rail, the 240px sidebar
// (sessions or settings), the narrow-window drawer and the five-tab mobile
// bar, built from the shared kit palette and controls (#58).

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// demoRead returns a binding that reads fn over the app's demo state and
// follows DemoVersion, so the sidebar shows live titles and running counts
// without a Dynamic that would remake rows (and steal focus) on every demo
// change such as a composer draft edit.
func demoRead[T any](a *App, fn func(*Demo) T) func() T {
	return func() T {
		d := a.Demo()
		_ = a.DemoVersion().Get()
		var zero T
		if d == nil {
			return zero
		}
		return fn(d)
	}
}

func demoContactName(a *App, contactID, fallback string) func() string {
	return demoRead(a, func(d *Demo) string {
		if c := d.Contact(contactID); c != nil && c.Name != "" {
			return c.Name
		}
		return fallback
	})
}

func demoSessionTitle(a *App, sessionID, fallback string) func() string {
	return demoRead(a, func(d *Demo) string {
		if s := d.Session(sessionID); s != nil && s.Title != "" {
			return s.Title
		}
		return fallback
	})
}

func demoRunningCount(a *App) int {
	return demoRunningCountFor(a, ContactBotID)
}

func demoRunningCountFor(a *App, contactID string) int {
	d := a.Demo()
	_ = a.DemoVersion().Get()
	if d == nil {
		return 0
	}
	return d.RunningCount(contactID)
}

func demoRunningText(a *App) func() string {
	return demoRunningTextFor(a, ContactBotID)
}

func demoRunningTextFor(a *App, contactID string) func() string {
	return demoRead(a, func(d *Demo) string {
		return strconv.Itoa(d.RunningCount(contactID))
	})
}

// botSidebarState keeps per-window expand/collapse state of the project Bot
// trees (#133). Expanded is the default so restored and new Bots are visible
// without extra clicks.
type botSidebarState struct {
	collapsed map[string]bool
	rev       *ui.Signal[uint64]
}

func botSidebarStateFor(a *App) *botSidebarState {
	st, _ := a.Local("shell.bots", func() any {
		return &botSidebarState{collapsed: map[string]bool{}, rev: ui.NewSignal(uint64(0))}
	}).(*botSidebarState)
	if st == nil {
		return &botSidebarState{collapsed: map[string]bool{}, rev: ui.NewSignal(uint64(0))}
	}
	if st.collapsed == nil {
		st.collapsed = map[string]bool{}
	}
	if st.rev == nil {
		st.rev = ui.NewSignal(uint64(0))
	}
	return st
}

func botExpandedNow(a *App, botID string) bool {
	return !botSidebarStateFor(a).collapsed[botID]
}

func botToggleExpanded(a *App, botID string) {
	st := botSidebarStateFor(a)
	if st.collapsed[botID] {
		delete(st.collapsed, botID)
	} else {
		st.collapsed[botID] = true
	}
	st.rev.Set(st.rev.Peek() + 1)
}

// botSidebarKey changes only when the Bot list, their names/avatars/pause or
// archive state, session rows, active identity or expansion state change, so
// typing a draft never remakes the sidebar rows (#133).
func botSidebarKey(a *App, page int) string {
	d := a.Demo()
	if d == nil {
		return ""
	}
	_ = a.DemoVersion().Get()
	st := botSidebarStateFor(a)
	_ = st.rev.Get()
	var b strings.Builder
	fmt.Fprintf(&b, "%d|%d|%s|", page, st.rev.Peek(), workspaceActiveSessionID(a))
	if page == 12 {
		fmt.Fprintf(&b, "e:%s|", p12EditingIDNow(a))
	}
	for _, c := range d.Contacts {
		if c == nil || c.Kind != ContactKindBot {
			continue
		}
		archived := d.ProjectArchived(c.ID)
		paused := d.ProjectListenerPaused(c.ID)
		fmt.Fprintf(&b, "b:%s:%s:%s:%t:%t:%t;", c.ID, c.Name, c.Avatar, paused, archived, botExpandedNow(a, c.ID))
		if archived {
			continue
		}
		for _, s := range d.ActiveSessionsOfProject(c.ID) {
			if s == nil {
				continue
			}
			fmt.Fprintf(&b, "s:%s:%s:%s:%s;", s.ID, s.Title, s.Kind, s.Role)
		}
	}
	return b.String()
}

// shellBotRow draws one project Bot row with its expand/collapse chevron as a
// separate accessible overlay button, preserving the full-width row geometry
// while keeping the name, running count and chevron from overlapping (#133).
func shellBotRow(a *App, th shellColors, rowH float32, page int, bot *Contact, open func(string), openMenu func(string, float32, float32)) ui.Element {
	name := bot.Name
	if name == "" {
		name = "项目 Bot"
	}
	activeSess := workspaceActiveSessionID(a)
	active := false
	if s := a.Demo().Session(activeSess); s != nil && s.ContactID == bot.ID && (s.Role == RoleMain || s.Kind == SessionKindBot) {
		active = true
	}
	if page == 12 && p12EditingIDNow(a) == bot.ID {
		active = true
	}
	mainID := ""
	if s := a.Demo().PrimarySession(bot.ID); s != nil {
		mainID = s.ID
	}
	botID := bot.ID
	return shellBotBranch(a, th, rowH, botID, name, true, func(spacerW float32) {
		row := shellRow(th, rowH, active, name, func() {
			if mainID != "" {
				open(mainID)
			}
		}, func() {
			shellIconSlot(18, func() {
				ui.Dynamic(func() {
					_ = a.DemoVersion().Get()
					p12ContactAvatar(a, botID, 18)
				})
			})
			shellRowLabelDynamic(demoContactName(a, botID, name), func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
				)).Children(func() {
					ui.Dynamic(func() {
						_ = a.DemoVersion().Get()
						d := a.Demo()
						if d != nil && d.ProjectListenerPaused(botID) {
							ui.Text("已暂停").Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(th.p.Subtle), s.NoWrap(true),
							)
						}
						if d != nil && d.RunningCount(botID) > 0 {
							kitCount(th.light, func() string {
								_ = a.DemoVersion().Get()
								return strconv.Itoa(a.Demo().RunningCount(botID))
							})
						}
						// Spacer reserves the overlay toggle's footprint inside
						// the row padding so the count never sits under it.
						ui.Box().Style(s.Width(spacerW), s.Height(1), s.NoShrink(true))
					})
				})
			})
		})
		row.Label(demoContactName(a, botID, name))
		row.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 1 {
				openMenu(botID, ev.Window.X, ev.Window.Y)
			}
		})
	})
}

func shellBotBranch(a *App, th shellColors, rowH float32, botID, name string, hasChildren bool, draw func(float32)) ui.Element {
	toggleW := float32(22)
	if rowH >= kitTouchHeight {
		toggleW = 36
	}
	spacerW := toggleW - 6
	if spacerW < 8 {
		spacerW = 8
	}
	stack := ui.ZStack().Style(s.Of(
		s.Width(s.Fill), s.Height(rowH), s.NoShrink(true),
	)).Children(func() {
		if !hasChildren {
			draw(0)
			return
		}
		draw(spacerW)
		expanded := botExpandedNow(a, botID)
		iconName := "chevron-down"
		tip := "收起 " + name
		if !expanded {
			iconName = "chevron-right"
			tip = "展开 " + name
		}
		toggle := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Right(2), s.Top(0),
			s.Width(toggleW), s.Height(rowH), s.Radius(kitRadiusInner), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer), shellHoverMotion,
			s.Hover(s.Background(th.p.Hover())),
		)).Role(ui.RoleButton).Focusable().Label(tip).Tooltip(tip).OnClick(func() {
			botToggleExpanded(a, botID)
		})
		toggle.Children(func() { icon(iconName, 13, th.p.Muted) })
	})
	return stack
}

// shellBotTree draws the indented active sessions of one project Bot:
// coordinator/listener rows at the top level and executor/reviewer rows in
// the nested workers column, matching the v12 tree geometry (#133).
func shellBotTree(a *App, th shellColors, rowH float32, botID string, open func(string)) {
	p := th.p
	d := a.Demo()
	if d == nil {
		return
	}
	activeSess := workspaceActiveSessionID(a)
	shellSessionTree(p, func() {
		var workers []*Session
		hasTop := false
		for _, sess := range d.ActiveSessionsOfProject(botID) {
			if sess == nil {
				continue
			}
			role := sess.Role
			if role == "" {
				role = defaultRoleForKind(sess.Kind)
			}
			switch role {
			case RoleExecutor, RoleReviewer:
				workers = append(workers, sess)
				continue
			case RoleMain:
				continue
			}
			rowSess := sess
			r := role
			title := rowSess.Title
			if title == "" {
				title = SessionRoleDisplay(r)
			}
			iconName := "git-branch"
			if r == RoleListener {
				iconName = "clock"
			}
			hasTop = true
			shellSubRow(th, rowH, activeSess == rowSess.ID, title, func() { open(rowSess.ID) }, func() {
				icon(iconName, 14, p.Muted)
				ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
			})
		}
		if len(workers) == 0 {
			return
		}
		_ = hasTop
		shellSessionWorkers(p, func() {
			for _, sess := range workers {
				rowSess := sess
				role := rowSess.Role
				if role == "" {
					role = defaultRoleForKind(rowSess.Kind)
				}
				title := rowSess.Title
				if title == "" {
					title = SessionRoleDisplay(role)
				}
				shellSubRow(th, rowH, activeSess == rowSess.ID, title, func() { open(rowSess.ID) }, func() {
					if role == RoleReviewer {
						kitBeacon(th.light, kitToneWarn)
					} else {
						kitSpinRing()
					}
					ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
				})
			}
		})
	})
}

func shellSessionTree(p Colors, draw func()) {
	ui.Column().Style(s.Of(
		s.MarginLeft(21), s.PaddingLeft(10), s.MarginTop(2), s.MarginBottom(4),
		s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		s.Direction(s.Vertical), s.Gap(2), s.Overflow(s.Clip), s.NoShrink(true),
	)).Children(draw)
}

func shellSessionWorkers(p Colors, draw func()) {
	ui.Column().Style(s.Of(
		s.MarginLeft(14), s.PaddingLeft(10),
		s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		s.Direction(s.Vertical), s.Gap(2), s.NoShrink(true),
	)).Children(draw)
}

// drawSidebarBots renders every active project Bot (row + expandable tree),
// restore rows for removed Bots and the new-Bot entry. Desktop and drawer
// share it with their own row height and callbacks (#133).
func drawSidebarBots(a *App, th shellColors, page int, rowH float32, open func(string), menu func(string, float32, float32), restore func(string), newBot func()) {
	ui.DynamicOn(func() string { return botSidebarKey(a, page) }, func(string) {
		d := a.Demo()
		if d == nil {
			return
		}
		for _, bot := range d.ProjectBots() {
			if bot == nil {
				continue
			}
			botID := bot.ID
			shellBotRow(a, th, rowH, page, bot, open, menu)
			if botExpandedNow(a, botID) {
				shellBotTree(a, th, rowH, botID, open)
			}
		}
		for _, bot := range d.ArchivedProjectBots() {
			if bot == nil {
				continue
			}
			botID := bot.ID
			name := bot.Name
			if name == "" {
				name = "项目 Bot"
			}
			label := "恢复 " + name
			if botID == ContactBotID {
				label = "恢复 RoamBlocks 工程 Bot"
			}
			shellRow(th, rowH, false, label, func() { restore(botID) }, func() {
				shellIconSlot(18, func() { icon("rotate-ccw", 18, th.p.Muted) })
				shellRowText(label)
			})
		}
		shellRow(th, rowH, false, "新建项目 Bot", newBot, func() {
			shellIconSlot(18, func() { icon("plus", 18, th.p.Muted) })
			shellRowText("新建项目 Bot")
		})
	})
}

// shellIconSlot is the 18×18 (or 14×14) square that holds an icon or avatar
// at the start of a sidebar row.
func shellIconSlot(size float32, draw func()) ui.Element {
	return ui.Row().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
	)).Children(draw)
}

// shellGroupTitle is .sb-group-title: a 32px group heading in 12px medium
// subtle ink.
func shellGroupTitle(p Colors, title string) ui.Element {
	return ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(32), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 10),
	)).Children(func() {
		ui.Text(title).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(p.Subtle), s.NoWrap(true),
		)
	})
}

// shellRow is .sb-row: a 36px (44px in the drawer) rounded navigation row with
// an icon slot, a truncated label and optional trailing content. label is the
// accessible name; onClick nil makes it a quiet, non-interactive row.
func shellRow(th shellColors, height float32, active bool, label string, onClick func(), content func()) ui.Element {
	p := th.p
	txt := p.Muted
	bg := s.Transparent
	hoverBg := p.Hover()
	cursor := s.Cursor(s.CursorPointer)
	if active {
		txt = p.Ink
		bg = p.Active()
		hoverBg = p.Active()
	}
	if onClick == nil {
		cursor = s.Cursor(s.CursorDefault)
	}
	style := s.Of(
		s.Width(s.Fill), s.Height(height), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center),
		s.Padding(0, 10), s.Radius(kitRadiusInner),
		s.Background(bg), s.TextColor(txt),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.NoWrap(true), s.Overflow(s.Clip),
		cursor, shellHoverMotion,
	)
	if onClick != nil {
		style = s.Of(style, s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)))
	}
	el := ui.Row().Style(style).Label(label).Role(ui.RoleButton).Focusable()
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	return el.Children(content)
}

// shellSubRow is .sb-sub: the indented 12px rows of the Bot session tree
// (统筹, 开发, 独立审查), 36px high (44px in the drawer).
func shellSubRow(th shellColors, height float32, active bool, label string, onClick func(), content func()) ui.Element {
	p := th.p
	txt := p.Muted
	weight := s.Regular
	bg := s.Transparent
	hoverBg := p.Hover()
	if active {
		txt = p.Ink
		weight = s.Medium
		bg = p.Active()
		hoverBg = p.Active()
	}
	return ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(height), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(0, 10), s.Radius(kitRadiusInner),
		s.Background(bg), s.TextColor(txt),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(weight), s.LineHeight(1.5),
		s.NoWrap(true), s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)).Label(label).Role(ui.RoleButton).Focusable().OnClick(onClick).Children(content)
}

// shellRowLabel is the .sb-lbl area next to a row's icon slot.
func shellRowLabel(label string, draw func()) ui.Element {
	return ui.Row().Style(s.Of(
		s.MarginLeft(10), s.Grow(1), s.MinWidth(0),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
	)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
		if draw != nil {
			draw()
		}
	})
}

// shellRowLabelDynamic is shellRowLabel whose text comes from a binding (the
// demo's contact and session names).
func shellRowLabelDynamic(text func() string, trailing func()) ui.Element {
	return ui.Row().Style(s.Of(
		s.MarginLeft(10), s.Grow(1), s.MinWidth(0),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4),
	)).Children(func() {
		ui.Text(text).Style(
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true), s.Ellipsis("…"),
		)
		if trailing != nil {
			trailing()
		}
	})
}

// shellRowText is a plain single-line label next to an icon slot.
func shellRowText(text string) ui.Element {
	return ui.Text(text).Style(s.MarginLeft(10), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
}

// ---------------------------------------------------------------------------
// Workbench rail (52px)

// shellRailButton is one 36×36 rail icon button with hover wash and tooltip.
func shellRailButton(th shellColors, active bool, label, iconName string, onClick func()) ui.Element {
	p := th.p
	col := p.Muted
	bg := s.Transparent
	hoverBg := p.Hover()
	if active {
		col = p.Ink
		bg = p.Active()
		hoverBg = p.Active()
	}
	return ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(bg), s.TextColor(col),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)).Label(label).Role(ui.RoleButton).Focusable().OnClick(onClick).Tooltip(label).Children(func() {
		icon(iconName, 18, col)
	})
}

// drawRail draws the leftmost 52px workbench rail: the fold button, the four
// workbench entries and the global tools (updates with a live dot, settings,
// the owner chip).
func drawRail(a *App, th shellColors, st *shellState, page int, geom func() shellGeom) {
	p := th.p
	section := shellNavSection(a, page)
	folded := func() bool { return geom().folded }
	foldLabel := func() string {
		if folded() {
			return "展开侧栏"
		}
		return "收起侧栏"
	}
	foldKey := shortcutBindingOptionalFunc(a, shortcutActionFoldSidebar)
	foldTip := func() string {
		if key := foldKey(); key != "" {
			return foldLabel() + " (" + key + ")"
		}
		return foldLabel()
	}
	foldColor := p.Muted

	ui.Column().Style(s.Of(
		s.Width(kitRailWidth), s.Height(s.Fill), s.NoShrink(true),
		s.Direction(s.Vertical), s.Align(s.Center),
		s.Padding(8, 8, 12, 8), s.ZIndex(6),
	)).Children(func() {
		fold := ui.Row().Style(s.Of(
			s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
			s.MarginBottom(12),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.TextColor(foldColor),
			s.Cursor(s.CursorPointer), shellHoverMotion,
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		))
		fold.Label(foldLabel).Role(ui.RoleButton).Focusable().OnClick(a.ToggleFold).Tooltip(foldTip)
		fold.Children(func() { icon("sidebar", 18, foldColor) })

		ui.Column().Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Center), s.Gap(4),
		)).Children(func() {
			shellRailButton(th, section == "chat", "对话", "message-square", func() {
				tabsActivate(a, SessionMioMain)
			})
			shellRailButton(th, section == "board", "看板", "kanban", func() { a.GoTo(4) })
			shellRailButton(th, section == "schedule", "定时", "clock", func() { a.GoTo(6) })
			shellRailButton(th, section == "memory", "记忆", "brain", func() { a.GoTo(13) })
		})
		ui.Spacer()
		ui.Column().Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Center), s.Gap(4),
		)).Children(func() {
			release := desktopReleaseFor(a)
			if release != nil || liveFor(a) == nil {
				// 版本更新: download icon with the 6px live dot at the corner.
				updateCol := p.Muted
				updateBg := s.Transparent
				updateHoverBg := p.Hover()
				if section == "update" {
					updateCol = p.Ink
					updateBg = p.Active()
					updateHoverBg = p.Active()
				}
				update := ui.Row().Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Background(updateBg),
					s.TextColor(updateCol), s.Cursor(s.CursorPointer), shellHoverMotion,
					s.Hover(s.Background(updateHoverBg), s.TextColor(p.Ink)),
				)).Label("版本更新").Role(ui.RoleButton).Focusable().OnClick(func() {
					if release != nil {
						release.panel.Set(true)
					} else {
						a.GoTo(14)
					}
				}).Tooltip("版本更新")
				update.Children(func() {
					icon("download", 18, updateCol)
					ui.Show(func() bool {
						if release == nil {
							return liveFor(a) == nil
						}
						_ = release.rev.Get()
						return release.latest != nil
					}, func() {
						ui.Box().Style(s.Of(
							s.Position(s.Absolute), s.Right(6), s.Top(6),
							s.Width(6), s.Height(6), s.Radius(kitRadiusPill),
							s.Background(kitLiveColor),
						))
					})
				})
			}

			shellRailButton(th, section == "settings", "设置", "settings", a.openSettings)
			if liveFor(a) == nil {
				drawOwnerButton(a, th, page)
			}
		})
	})
}

// drawOwnerButton is the 站长 entry: a 22px ink circle with an M in the
// ground color, as .owner-av. It opens the #137 owner page (about, workbench
// preferences and local demo reset) and keeps the active wash while shown.
func drawOwnerButton(a *App, th shellColors, page int) {
	p := th.p
	active := page == ownerPage
	col := p.Muted
	bg := s.Transparent
	hoverBg := p.Hover()
	if active {
		col = p.Ink
		bg = p.Active()
		hoverBg = p.Active()
	}
	owner := ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(bg), s.TextColor(col),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)).Label("站长").Role(ui.RoleButton).Focusable().OnClick(func() { a.GoTo(ownerPage) }).Tooltip("站长")
	owner.Children(func() {
		ui.Row().Style(s.Of(
			s.Width(22), s.Height(22), s.Radius(kitRadiusPill), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(p.Ink),
		)).Children(func() {
			ui.Text("M").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold),
				s.TextColor(p.OnAccent()), s.NoWrap(true),
			)
		})
	})
}

// ---------------------------------------------------------------------------
// Sidebar (240px <-> 0px)

// drawSidebar draws the collapsible sidebar next to the rail. Its width
// animates between 240 and 0 with the 580ms inset curve; its content fades
// out at once over 220ms while folding and in over 240ms after 260ms while
// unfolding, or over 150ms ease both ways when the desktop asks for less
// motion (width jumps at once then). Like the design's inert / aria-hidden on
// the folded sidebar, it is hidden from input and assistive technology at once.
func drawSidebar(a *App, th shellColors, page int, geom func() shellGeom, paneDragging func() bool) {
	p := th.p
	c := ui.Current()
	folded := func() bool { return geom().folded }
	outer := ui.Box().Style(s.Of(
		s.Width(func() float32 { return geom().sidebarWidth }),
		s.Height(s.Fill), s.NoShrink(true), s.Overflow(s.Clip),
		shellSidebarMotion,
		s.When(paneDragging, ui.Animate(nil)),
	))
	outer.Children(func() {
		inner := ui.Column().Style(s.Of(
			s.Width(kitSidebarWidth), s.Height(s.Fill), s.NoShrink(true),
			s.Direction(s.Vertical),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
			s.Opacity(func() float32 {
				if folded() {
					return 0
				}
				return 1
			}),
			// As CSS uses the transition of the rule it goes to, folding keeps
			// the base fold fade-out and unfolding or less motion switches to
			// the transition of the state it enters.
			shellSidebarFadeOutMotion,
			s.When(func() bool { return !c.Preferences().ReduceMotion && !folded() }, shellSidebarFadeInMotion),
			s.When(func() bool { return c.Preferences().ReduceMotion }, shellSidebarReducedFadeMotion),
		))
		inner.IgnoreInput(folded).AccessHidden(folded)
		inner.Children(func() {
			if shellIsSettingsPage(a, page) {
				drawSettingsSidebar(a, th, page)
				return
			}
			if lc := liveFor(a); lc != nil {
				drawLiveSidebar(a, lc, th, page)
				return
			}
			drawSessionsSidebar(a, th, page)
		})
	})
}

// registerLiveProjectEntry is called at init by the project UI. An empty ID
// starts creation. The shell never edits the service record itself.
var liveProjectEntry func(*App, string)

func registerLiveProjectEntry(open func(*App, string)) { liveProjectEntry = open }

func shellOpenLiveProject(a *App, id string) {
	if liveProjectEntry != nil {
		liveProjectEntry(a, id)
	} else {
		a.GoTo(12)
	}
}

// The project settings state owns the catalog and its event refreshes. Warm
// only the additional scopes that its initial selected-project load won't read.
// Run at the shell root so changing page/layout never issues another request.
func watchLiveSidebarProjects(a *App, lc *liveClient) {
	st := liveProjectsStateOf(a, lc)
	requested := a.Local("shell.liveSessionRequests", func() any { return map[string]bool{} }).(map[string]bool)
	ui.Watch(func() uint64 { return st.watch() }, func(_, _ uint64) {
		st.mu.Lock()
		var missing []string
		for _, proj := range st.projects {
			_, cached := st.projectSessions[proj.ID]
			if proj.ID != "" && proj.State != "archived" && proj.ID != st.selectedProjID && !cached && !requested[proj.ID] {
				missing = append(missing, proj.ID)
				requested[proj.ID] = true
			}
		}
		st.mu.Unlock()
		for _, id := range missing {
			st.loadProjectSessions(id)
		}
	})
}

type liveNavSession struct {
	projectID, id, title, role, avatar string
}

func (n liveNavSession) scope() string { return liveScopeKey(n.projectID, n.id) }

func liveNavSessionOf(sess liveSession) liveNavSession {
	n := liveNavSession{id: sess.ID, title: liveSessionDisplayTitle(sess), role: sess.Role}
	if sess.ProjectID != nil {
		n.projectID = *sess.ProjectID
	}
	return n
}

func shellLiveOpenSession(a *App, n liveNavSession) {
	lc := liveFor(a)
	if lc == nil || n.id == "" {
		return
	}
	if lc.ProjectID() != n.projectID || lc.SessionID() != n.id {
		lc.OpenSession(n.projectID, n.id)
	}
	a.GoTo(1)
}

func liveNavSessionIcon(th shellColors, n liveNavSession, size float32) {
	name := "message-square"
	switch n.role {
	case "main":
		p12Avatar(n.avatar, size)
		return
	case "listener":
		name = "clock"
	case "planner", "executor":
		name = "git-branch"
	case "reviewer":
		name = "shield"
	}
	icon(name, size, th.p.Muted)
}

type liveNavProject struct {
	id, title, avatar string
	main              liveNavSession
	children          []liveNavSession
}

type liveNavCatalog struct {
	projects []liveNavProject
	topics   []liveNavSession
}

func readLiveNavCatalog(st *liveProjectsState) liveNavCatalog {
	st.mu.Lock()
	defer st.mu.Unlock()
	var cat liveNavCatalog
	for _, sess := range st.privateSessions {
		if sess.Role == "topic" && !sess.Archived && sess.ID != "" && sess.ProjectID == nil {
			cat.topics = append(cat.topics, liveNavSessionOf(sess))
		}
	}
	for _, proj := range st.projects {
		if proj.State == "archived" || proj.ID == "" {
			continue
		}
		p := liveNavProject{id: proj.ID, title: proj.BotName, avatar: proj.Avatar}
		if strings.TrimSpace(p.title) == "" {
			p.title = proj.Name
		}
		for _, sess := range st.projectSessions[p.id] {
			n := liveNavSessionOf(sess)
			if n.id == "" || n.projectID != p.id || sess.Archived {
				continue
			}
			if n.role == "main" {
				n.title, n.avatar = p.title, p.avatar
				p.main = n
			} else {
				p.children = append(p.children, n)
			}
		}
		cat.projects = append(cat.projects, p)
	}
	return cat
}

func liveNavCatalogEqual(a, b liveNavCatalog) bool {
	return slices.Equal(a.topics, b.topics) && slices.EqualFunc(a.projects, b.projects, func(p, q liveNavProject) bool {
		return p.id == q.id && p.title == q.title && p.avatar == q.avatar && p.main == q.main && slices.Equal(p.children, q.children)
	})
}

// Desktop sidebar and narrow drawer share the same catalog, row components,
// and actions. Settings and search never switch the selected conversation.
func drawLiveSidebar(a *App, lc *liveClient, th shellColors, page int) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 10),
	)).Children(func() { drawSearchRow(a, th) })
	ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Padding(0, 10, 12, 10), s.Gap(2),
	)).Children(func() { drawLiveSessionRows(a, lc, th, page, 36, func() {}) })
}

func drawLiveSessionRows(a *App, lc *liveClient, th shellColors, page int, rowH float32, leave func()) {
	st := liveProjectsStateOf(a, lc)
	bots := botSidebarStateFor(a)
	type sidebarView struct {
		catalog   liveNavCatalog
		scope     string
		branchRev uint64
	}
	ui.DynamicOnFunc(func() sidebarView {
		_ = st.watch()
		scope := lc.WatchScope()
		if page != 1 {
			scope = ""
		}
		return sidebarView{readLiveNavCatalog(st), scope, bots.rev.Get()}
	}, func(v sidebarView) {
		open := func(n liveNavSession) {
			leave()
			if n.role == "topic" && (lc.ProjectID() != "" || lc.SessionID() != n.id) {
				st.openVerifiedSession("", n.id)
				return
			}
			shellLiveOpenSession(a, n)
		}
		mio := liveNavSession{id: liveDefaultSession}
		shellRow(th, rowH, v.scope == mio.scope(), "Mio", func() { open(mio) }, func() {
			shellIconSlot(18, func() { avatar(true, 18) })
			shellRowLabel("Mio", nil)
		}).Checked(v.scope == mio.scope())
		if len(v.catalog.topics) > 0 {
			shellSessionTree(th.p, func() {
				for _, n := range v.catalog.topics {
					drawLiveSessionSubRow(th, rowH, v.scope, n, open)
				}
			})
		}
		shellGroupTitle(th.p, "项目 Bots")
		for _, proj := range v.catalog.projects {
			edit := func() { leave(); shellOpenLiveProject(a, proj.id) }
			shellBotBranch(a, th, rowH, proj.id, proj.title, len(proj.children) > 0, func(spacerW float32) {
				var selectBot func()
				if proj.main.id != "" {
					selectBot = func() { open(proj.main) }
				}
				active := proj.main.id != "" && v.scope == proj.main.scope()
				shellRow(th, rowH, active, proj.title, selectBot, func() {
					shellIconSlot(18, func() { p12Avatar(proj.avatar, 18) })
					shellRowLabel(proj.title, func() {
						if spacerW > 0 {
							ui.Box().Style(s.Width(spacerW), s.Height(1), s.NoShrink(true))
						}
					})
				}).Checked(active).PopoverMenu(func(m *ui.Menu) { m.Item("编辑项目 Bot").OnClick(edit) })
			})
			if botExpandedNow(a, proj.id) && len(proj.children) > 0 {
				drawLiveProjectTree(th, rowH, v.scope, proj.children, open)
			}
		}
		shellRow(th, rowH, false, "新建项目 Bot", func() { leave(); shellOpenLiveProject(a, "") }, func() {
			shellIconSlot(18, func() { icon("plus", 18, th.p.Muted) })
			shellRowText("新建项目 Bot")
		})
	}, func(x, y sidebarView) bool {
		return x.scope == y.scope && x.branchRev == y.branchRev && liveNavCatalogEqual(x.catalog, y.catalog)
	})
}

func drawLiveSessionSubRow(th shellColors, rowH float32, scope string, n liveNavSession, open func(liveNavSession)) {
	active := scope == n.scope()
	shellSubRow(th, rowH, active, n.title, func() { open(n) }, func() {
		liveNavSessionIcon(th, n, 14)
		ui.Text(n.title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
	}).Checked(active)
}

func drawLiveProjectTree(th shellColors, rowH float32, scope string, children []liveNavSession, open func(liveNavSession)) {
	shellSessionTree(th.p, func() {
		var workers []liveNavSession
		for _, role := range []string{"listener", "planner"} {
			for _, n := range children {
				if n.role == role {
					drawLiveSessionSubRow(th, rowH, scope, n, open)
				}
			}
		}
		for _, n := range children {
			if n.role != "listener" && n.role != "planner" {
				workers = append(workers, n)
			}
		}
		if len(workers) > 0 {
			shellSessionWorkers(th.p, func() {
				for _, n := range workers {
					drawLiveSessionSubRow(th, rowH, scope, n, open)
				}
			})
		}
	})
}

// drawSessionsSidebar is the session navigation: a search row in the 52px
// head, then Mio, the project Bot row with its running count, the nested
// sessions (统筹 → 开发 / 独立审查) and the new-Bot entry.
func drawSessionsSidebar(a *App, th shellColors, page int) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 10),
	)).Children(func() {
		drawSearchRow(a, th)
	})

	scroll := ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Padding(0, 10, 12, 10), s.Gap(2),
	))
	scroll.Children(func() {
		// Mio: the站长's long-term assistant conversation.
		shellRow(th, 36, page == 1 || page == 8, "Mio", func() { workspaceOpenSession(a, SessionMioMain) }, func() {
			shellIconSlot(18, func() { avatar(true, 18) })
			shellRowLabelDynamic(demoContactName(a, ContactMioID, "Mio"), nil)
		})
		shellGroupTitle(th.p, "项目 Bots")
		drawSidebarBots(a, th, page, 36,
			func(id string) { workspaceOpenSession(a, id) },
			func(botID string, _ float32, _ float32) { p12OpenBotMenuFor(a, botID) },
			func(botID string) { p12RestoreProject(a, botID) },
			func() { p12OpenCreate(a) },
		)
	})
}

// drawSessionSubs draws the indented Bot session rows shared by the sidebar
// and the drawer: 统筹 with a branch icon, then the workers column with the
// spinning ring for 开发 and the warn beacon for 独立审查. open switches to
// the existing session without resetting its remembered right-pane tool (#127).
func drawSessionSubs(a *App, th shellColors, page int, rowH float32, open func(string)) {
	p := th.p
	coord := shellSubRow(th, rowH, page == 2, "统筹", func() { open(SessionCoord) }, func() {
		icon("git-branch", 14, p.Muted)
		ui.Text(demoSessionTitle(a, SessionCoord, "统筹")).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
	})
	_ = coord
	workers := ui.Column().Style(s.Of(
		s.MarginLeft(14), s.PaddingLeft(10),
		s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
		s.Direction(s.Vertical), s.Gap(2), s.NoShrink(true),
	))
	workers.Children(func() {
		shellSubRow(th, rowH, page == 10, "开发 · 侧栏重构", func() { open(SessionDev) }, func() {
			kitSpinRing()
			ui.Text(demoSessionTitle(a, SessionDev, "开发 · 侧栏重构")).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
		})
		shellSubRow(th, rowH, page == 3, "独立审查 · #14", func() { open(SessionReview) }, func() {
			kitBeacon(th.light, kitToneWarn)
			ui.Text(demoSessionTitle(a, SessionReview, "独立审查 · #14")).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
		})
	})
}

// drawSearchRow is the .sb-row.search-row in the sidebar head: search icon,
// 搜索 and the ⌘K hint. It opens the command palette through the router's
// palette action (page 08 once registered, the built-in picker before).
func drawSearchRow(a *App, th shellColors) {
	p := th.p
	searchKey := shortcutBindingOptionalFunc(a, shortcutActionOpenPalette)
	searchTip := func() string {
		if key := searchKey(); key != "" {
			return "打开命令面板（" + key + "）"
		}
		return "打开命令面板"
	}
	search := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10),
		s.Background(p.Hover()), s.TextColor(p.Subtle),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.TextColor(p.Muted)),
	)).Label("搜索").Role(ui.RoleButton).Focusable().OnClick(a.openPalette).Tooltip(searchTip)
	search.Children(func() {
		shellIconSlot(18, func() { icon("search", 18, p.Subtle) })
		ui.Row().Style(s.Of(
			s.MarginLeft(10), s.Grow(1), s.MinWidth(0),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text("搜索").Style(s.NoWrap(true))
			ui.Text(searchKey).Style(s.FontSize(kitFont(kitSizeCaption)), s.NoWrap(true))

		})
	})
}

// ---------------------------------------------------------------------------
// Settings sidebar

type shellSettingsItem struct {
	label  string
	icon   string
	page   int // settings page that highlights this row (0 when none)
	target int // page the row opens (0 when not available in this demo phase)
}

type shellSettingsGroup struct {
	title string
	items []shellSettingsItem
}

// shellSettingsGroups is the settings navigation of design screens 07/15/16
// plus the #137 workbench preferences (20) and owner (19) pages. 外观与快捷键
// and 站长菜单 now lead to their pages; the remaining rows without a screen of
// their own lead to the closest existing design page (14 版本与更新, 15 用量与
// 预算 under 模型与额度, 12 Bot 与权限, 16 渠道与监听 under 服务器与登录)
// without highlighting twice.
var shellSettingsGroups = []shellSettingsGroup{
	{title: "通用", items: []shellSettingsItem{
		{label: "外观与快捷键", icon: "sliders", page: prefsPage, target: prefsPage},
		{label: "服务器与登录", icon: "terminal", page: 16, target: 16},
		{label: "版本与更新", icon: "download", target: 14},
		{label: "站长菜单", icon: "shield", page: ownerPage, target: ownerPage},
	}},
	{title: "模型与额度", items: []shellSettingsItem{
		{label: "模型供应商", icon: "cpu", page: 15, target: 15},
		{label: "角色与推理", icon: "sliders", page: 7, target: 7},
		{label: "用量与预算", icon: "activity", target: 15},
	}},
	{title: "工作区", items: []shellSettingsItem{
		{label: "Bot 与权限", icon: "shield", target: 12},
		{label: "渠道与监听", icon: "git-branch", target: 16},
	}},
}

var shellLiveSettingsGroups = []shellSettingsGroup{
	{title: "通用", items: []shellSettingsItem{
		{label: "外观与快捷键", icon: "sliders", page: prefsPage, target: prefsPage},
		{label: "服务器与登录", icon: "terminal", page: ownerPage, target: ownerPage},
		{label: "版本与更新", icon: "download", page: 14, target: 14},
	}},
	{title: "模型与额度", items: []shellSettingsItem{
		{label: "模型供应商", icon: "cpu", page: 15, target: 15},
		{label: "角色与推理", icon: "sliders", page: 7, target: 7},
		{label: "用量与预算", icon: "activity", page: 15, target: 15},
	}},
	{title: "工作区", items: []shellSettingsItem{
		{label: "Bot 与项目", icon: "shield", page: 12, target: 12},
		{label: "节点与渠道", icon: "git-branch", page: 16, target: 16},
	}},
}

// shellSettingsItemActive reports whether a settings row is the current page.
func shellSettingsItemActive(page int, item shellSettingsItem) bool {
	return item.page != 0 && item.page == page
}

func drawSettingsSidebar(a *App, th shellColors, page int) {
	// Head: 返回工作台 in place of the search row.
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 10),
	)).Children(func() {
		drawBackToWorkspaceRow(a, th, 36, func() {})
	})
	scroll := ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Padding(0, 10, 12, 10), s.Gap(2),
	))
	scroll.Children(func() {
		drawSettingsGroups(a, th, page, 36, a.GoTo)
	})
}

// drawUnavailableSettingsRow is a settings destination with no screen in this
// phase: dimmed, with an honest 未开放 caption, and no press action at all.
func drawUnavailableSettingsRow(th shellColors, rowH float32, item shellSettingsItem) ui.Element {
	p := th.p
	row := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(rowH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center),
		s.Padding(0, 10), s.Radius(kitRadiusInner),
		s.Background(s.Transparent), s.TextColor(p.Subtle), s.Opacity(0.55),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.NoWrap(true), s.Overflow(s.Clip),
	)).Label(item.label)
	return row.Children(func() {
		shellIconSlot(18, func() { icon(item.icon, 18, p.Subtle) })
		shellRowLabel(item.label, func() {
			ui.Text("未开放").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Regular),
				s.TextColor(p.Subtle), s.NoWrap(true),
			)
		})
	})
}

func shellReturnToWorkbench(a *App) {
	if liveFor(a) != nil {
		shellStateFor(a).liveFocusWorkbench = true
		a.GoTo(1)
		return
	}
	workspaceOpenSession(a, SessionMioMain)
}

func drawBackToWorkspaceRow(a *App, th shellColors, rowH float32, leave func()) ui.Element {
	return shellRow(th, rowH, false, "返回工作台", func() { leave(); shellReturnToWorkbench(a) }, func() {
		shellIconSlot(18, func() { icon("arrow-left", 18, th.p.Muted) })
		shellRowText("返回工作台")
	})
}

func drawSettingsGroups(a *App, th shellColors, page int, rowH float32, nav func(int)) {
	groups := shellSettingsGroups
	live := liveFor(a) != nil
	if live {
		groups = shellLiveSettingsGroups
	}
	draw := func(budgetSelected bool) {
		for _, group := range groups {
			shellGroupTitle(th.p, group.title)
			for _, it := range group.items {
				if it.target == 0 {
					drawUnavailableSettingsRow(th, rowH, it)
					continue
				}
				budget := it.label == "用量与预算"
				active := shellSettingsItemActive(page, it)
				if live && page == 15 && it.target == 15 {
					active = active && budgetSelected == budget
				}
				col := th.p.Muted
				if active {
					col = th.p.Ink
				}
				row := shellRow(th, rowH, active, it.label, func() {
					if live {
						shellStateFor(a).liveBudgetSelected.Set(budget)
					}
					nav(it.target)
				}, func() {
					shellIconSlot(18, func() { icon(it.icon, 18, col) })
					shellRowText(it.label)
				})
				if live && active {
					row.Current(ui.CurrentPage)
				}
			}
		}
	}
	if live && page == 15 {
		ui.DynamicOn(shellStateFor(a).liveBudgetSelected.Get, draw)
	} else {
		draw(false)
	}
}

// ---------------------------------------------------------------------------
// Narrow layout: five-tab bar and 84vw drawer

type shellMobileTab struct {
	label   string
	icon    string
	page    int
	section string
}

var shellMobileTabs = []shellMobileTab{
	{label: "对话", icon: "message-square", page: 1, section: "chat"},
	{label: "看板", icon: "kanban", page: 4, section: "board"},
	{label: "定时", icon: "clock", page: 6, section: "schedule"},
	{label: "记忆", icon: "brain", page: 13, section: "memory"},
	{label: "设置", icon: "settings", page: 7, section: "settings"},
}

// drawMobileBar is the 56px five-tab bar at the foot of the narrow layout
// (plus the bottom safe-area inset). Each tab is at least 44px tall.
func drawMobileBar(a *App, th shellColors, page int, safe ui.Reader[ui.Insets]) {
	p := th.p
	section := shellNavSection(a, page)
	bar := ui.Row().Style(s.Of(
		s.Width(s.Fill),
		s.Height(func() float32 { return shellMobileBarH + safe.Get().Bottom }),
		s.PaddingBottom(func() float32 { return safe.Get().Bottom }),
		s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line), s.Background(p.Card),
	))
	bar.Children(func() {
		for _, tab := range shellMobileTabs {
			t := tab
			active := section == t.section
			col := p.Subtle
			weight := s.Regular
			if active {
				col = p.Ink
				weight = s.Medium
			}
			onClick := func() { a.GoTo(t.page) }
			switch t.section {
			case "chat":
				onClick = func() { tabsActivate(a, SessionMioMain) }
			case "settings":
				onClick = a.openSettings
			}
			btn := ui.Column().Style(s.Of(
				s.Grow(1), s.MinHeight(kitTouchHeight),
				s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(2),
				s.TextColor(col), s.Cursor(s.CursorPointer),
			)).Label(t.label).Role(ui.RoleButton).Focusable().OnClick(onClick)
			btn.Children(func() {
				icon(t.icon, 18, col)
				ui.Text(t.label).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(weight), s.NoWrap(true),
				)
			})
		}
	})
}

// drawMobileDrawerSearchRow is the narrow drawer's touch-height 搜索 entry.
// It mirrors the desktop .search-row (search icon, label and ⌘K hint) and opens
// the same in-place command palette. Focusing the row before opening makes a
// cancelled palette return the focus to this entry while the drawer stays open.
func drawMobileDrawerSearchRow(a *App, th shellColors) {
	p := th.p
	searchKey := shortcutBindingOptionalFunc(a, shortcutActionOpenPalette)
	searchTip := func() string {
		if key := searchKey(); key != "" {
			return "打开命令面板（" + key + "）"
		}
		return "打开命令面板"
	}
	search := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitTouchHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10),
		s.Radius(kitRadiusInner),
		s.Background(p.Hover()), s.TextColor(p.Subtle),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Label("搜索").Role(ui.RoleButton).Focusable().Tooltip(searchTip)
	search = search.OnClick(func() {
		search.Focus()
		a.openPalette()
	})
	search.Children(func() {
		shellIconSlot(18, func() { icon("search", 18, p.Subtle) })
		ui.Row().Style(s.Of(
			s.MarginLeft(10), s.Grow(1), s.MinWidth(0),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text("搜索").Style(s.NoWrap(true))
			ui.Text(searchKey).Style(s.FontSize(kitFont(kitSizeCaption)), s.NoWrap(true))

		})
	})
}

// drawMobileDrawer is the narrow session drawer: a 84vw (at most 360px)
// panel over a 52% scrim, opened by the header menu button. DialogBase keeps
// the keyboard in the drawer, closes it on Escape or a press on the scrim,
// makes the window behind it inert and returns the focus as it closes.
func drawMobileDrawer(a *App, st *shellState, page int, th shellColors, size ui.Reader[ui.Size], safe ui.Reader[ui.Insets]) {
	p := th.p
	closeDrawer := func() { st.drawerOpen.Set(false) }
	nav := func(target int) {
		st.drawerOpen.Set(false)
		a.GoTo(target)
	}
	openSession := func(sessionID string) {
		st.drawerOpen.Set(false)
		workspaceOpenSession(a, sessionID)
	}
	ui.DialogBase(st.drawerOpen, func(backdrop, panel ui.Element) {
		// #147 抽屉是模态层，窗口根快捷入口会让位于它；在抽屉层内按当前绑定
		// 原位打开或关闭命令面板，取消后焦点回到抽屉里的「搜索」入口。
		shortcutBind(a, shortcutActionOpenPalette, a.openPalette)
		if liveFor(a) != nil {
			shortcutBind(a, shortcutActionFoldSidebar, closeDrawer)
		}
		backdrop.Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Background(s.RGBA(0, 0, 0, 0.52)),
			s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Stretch),
		))
		panel.Style(s.Of(
			s.Width(func() float32 {
				w := size.Get().Width * 0.84
				if w > shellDrawerMaxW {
					w = shellDrawerMaxW
				}
				return w
			}),
			s.Height(s.Fill), s.Direction(s.Vertical), s.Overflow(s.Scroll),
			s.Background(p.Card), s.Radius(0),
			s.Shadow(s.BoxShadow{X: 16, Blur: 40, Color: s.RGBA(0, 0, 0, 0.4)}),
		))
		panel.Style(s.Dynamic(func() s.Attr {
			return s.Padding(safe.Get().Top, 12, safe.Get().Bottom, 12)
		}))
		panel.Children(func() {
			// Live puts search (or back) beside the close button. Demo keeps
			// the sample heading and its separate search row.
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Padding(0, 4),
			)).Children(func() {
				if liveFor(a) != nil {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						if shellIsSettingsPage(a, page) {
							drawBackToWorkspaceRow(a, th, kitTouchHeight, closeDrawer)
						} else {
							drawMobileDrawerSearchRow(a, th)
						}
					})
				} else {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						avatar(true, 20)
						ui.Text("Mio").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold),
							s.TextColor(p.Ink), s.NoWrap(true),
						)
					})
				}
				closeBtn := ui.Row().Style(s.Of(
					s.Width(kitTouchHeight), s.Height(kitTouchHeight),
					s.Radius(kitRadiusInner), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Cursor(s.CursorPointer), shellHoverMotion,
					s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
				)).Label("关闭菜单").Role(ui.RoleButton).Focusable().OnClick(closeDrawer)
				closeBtn.Children(func() { icon("x", 18, p.Muted) })
			})

			if liveFor(a) == nil {
				drawMobileDrawerSearchRow(a, th)
			}
			if !shellIsSettingsPage(a, page) || liveFor(a) == nil {
				ui.Dynamic(func() {
					shellNarrowWatchTool(a)
					if spec, ok := shellNarrowToolEntry(a, page); ok {
						drawMobileDrawerToolEntry(a, st, page, th, spec)
					}
				})
			}
			if shellIsSettingsPage(a, page) {
				if liveFor(a) == nil {
					drawBackToWorkspaceRow(a, th, kitTouchHeight, closeDrawer)
					shellGroupTitle(p, "设置")
				}
				drawSettingsGroups(a, th, page, kitTouchHeight, nav)
				return
			}

			if lc := liveFor(a); lc != nil {
				drawLiveSessionRows(a, lc, th, page, kitTouchHeight, closeDrawer)
				if release := desktopReleaseFor(a); release != nil {
					ui.Spacer()
					shellRow(th, kitTouchHeight, false, "版本更新", func() {
						closeDrawer()
						release.panel.Set(true)
					}, func() {
						shellIconSlot(18, func() { icon("download", 18, p.Muted) })
						shellRowLabelDynamic(func() string { return "版本更新" }, nil)
					})
				}
				return
			}

			shellGroupTitle(p, "会话")
			shellRow(th, kitTouchHeight, page == 1 || page == 8, "Mio", func() { openSession(SessionMioMain) }, func() {
				shellIconSlot(18, func() { avatar(true, 18) })
				shellRowLabelDynamic(demoContactName(a, ContactMioID, "Mio"), nil)
			})
			// The narrow drawer's project Bot row mirrors the desktop sidebar
			// (#81): avatar/name follow Demo.Contact, a secondary press opens the
			// page 12 Bot menu, and a local demo removal hides the row until
			// restored. The design has no long-press gesture; only the secondary
			// click (context menu) is wired here.
			drawSidebarBots(a, th, page, kitTouchHeight,
				openSession,
				func(botID string, x, y float32) {
					st.drawerOpen.Set(false)
					p12OpenBotMenuAt(a, botID, x, y)
				},
				func(botID string) {
					st.drawerOpen.Set(false)
					p12RestoreProject(a, botID)
				},
				func() {
					st.drawerOpen.Set(false)
					p12OpenCreate(a)
				},
			)
		})
	})
}
