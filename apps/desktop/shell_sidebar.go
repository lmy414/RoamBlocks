package main

// The shell's navigation parts: the 52px workbench rail, the 240px sidebar
// (sessions or settings), the narrow-window drawer and the five-tab mobile
// bar, built from the shared kit palette and controls (#58).

import (
	"strconv"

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
	d := a.Demo()
	_ = a.DemoVersion().Get()
	if d == nil {
		return 0
	}
	return d.RunningCount(ContactBotID)
}

func demoRunningText(a *App) func() string {
	return demoRead(a, func(d *Demo) string {
		return strconv.Itoa(d.RunningCount(ContactBotID))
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
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium),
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
		s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.LineHeight(1.5),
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
		s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(weight), s.LineHeight(1.5),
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
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
	)).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.NoWrap(true))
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
	section := shellRailSection(page)
	folded := func() bool { return geom().folded }
	foldLabel := func() string {
		if folded() {
			return "展开侧栏"
		}
		return "收起侧栏"
	}
	foldTip := func() string {
		return foldLabel() + " (" + shellFoldKeyLabel() + ")"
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
			shellRailButton(th, section == "chat", "对话", "message-square", func() { workspaceOpenSession(a, SessionMioMain) })
			shellRailButton(th, section == "board", "看板", "kanban", func() { a.GoTo(4) })
			shellRailButton(th, section == "schedule", "定时", "clock", func() { a.GoTo(6) })
			shellRailButton(th, section == "memory", "记忆", "brain", func() { a.GoTo(13) })
		})
		ui.Spacer()
		ui.Column().Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Center), s.Gap(4),
		)).Children(func() {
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
			)).Label("版本更新").Role(ui.RoleButton).Focusable().OnClick(func() { a.GoTo(14) }).Tooltip("版本更新")
			update.Children(func() {
				icon("download", 18, updateCol)
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Right(6), s.Top(6),
					s.Width(6), s.Height(6), s.Radius(kitRadiusPill),
					s.Background(kitLiveColor),
				))
			})

			shellRailButton(th, section == "settings", "设置", "settings", func() { a.GoTo(7) })
			drawOwnerButton(a, th, page)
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
				s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Semibold),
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
func drawSidebar(a *App, th shellColors, page int, geom func() shellGeom) {
	p := th.p
	c := ui.Current()
	folded := func() bool { return geom().folded }
	outer := ui.Box().Style(s.Of(
		s.Width(func() float32 { return geom().sidebarWidth }),
		s.Height(s.Fill), s.NoShrink(true), s.Overflow(s.Clip),
		shellSidebarMotion,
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
			if isSettingsPage(page) {
				drawSettingsSidebar(a, th, page)
				return
			}
			drawSessionsSidebar(a, th, page)
		})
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
		// RoamBlocks 工程 Bot: contact row with the running task count. Its
		// avatar and name follow Demo.Contact (#81), a secondary press opens
		// the page 12 Bot menu overlay in the design's position, and a local
		// demo removal (#81) hides the row and tree until restored.
		ui.Show(func() bool { return !p12BotRemoved(a) }, func() {
			botRow := shellRow(th, 36, page == 5 || page == 9 || page == 12 || page == 17, "RoamBlocks 工程 Bot", func() { workspaceOpenSession(a, SessionBotMain) }, func() {
				shellIconSlot(18, func() {
					ui.Dynamic(func() {
						_ = a.DemoVersion().Get()
						p12ContactAvatar(a, ContactBotID, 18)
					})
				})
				shellRowLabelDynamic(demoContactName(a, ContactBotID, "RoamBlocks 工程 Bot"), func() {
					ui.Show(func() bool { return demoRunningCount(a) > 0 }, func() {
						kitCount(th.light, demoRunningText(a))
					})
				})
			})
			botRow.Label(demoContactName(a, ContactBotID, "RoamBlocks 工程 Bot"))
			botRow.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 1 {
					p12OpenBotMenu(a)
				}
			})
			// Nested sessions: 统筹 → 开发 · 侧栏重构 / 独立审查 · #14.
			tree := ui.Column().Style(s.Of(
				s.MarginLeft(21), s.PaddingLeft(10), s.MarginTop(2), s.MarginBottom(4),
				s.BorderWidth(0, 0, 0, 1), s.BorderColor(th.p.Line),
				s.Direction(s.Vertical), s.Gap(2), s.Overflow(s.Clip), s.NoShrink(true),
			))
			tree.Children(func() {
				drawSessionSubs(a, th, page, 36, func(id string) { workspaceOpenSession(a, id) })
			})
		})
		ui.Show(func() bool { return p12BotRemoved(a) }, func() {
			shellRow(th, 36, false, "恢复 RoamBlocks 工程 Bot", func() { p12RestoreBot(a) }, func() {
				shellIconSlot(18, func() { icon("rotate-ccw", 18, th.p.Muted) })
				shellRowText("恢复 RoamBlocks 工程 Bot")
			})
		})
		shellRow(th, 36, false, "新建项目 Bot", func() { a.GoTo(12) }, func() {
			shellIconSlot(18, func() { icon("plus", 18, th.p.Muted) })
			shellRowText("新建项目 Bot")
		})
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
	search := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10),
		s.Background(p.Hover()), s.TextColor(p.Subtle),
		s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.TextColor(p.Muted)),
	)).Label("搜索").Role(ui.RoleButton).Focusable().OnClick(a.openPalette)
	search.Children(func() {
		shellIconSlot(18, func() { icon("search", 18, p.Subtle) })
		ui.Row().Style(s.Of(
			s.MarginLeft(10), s.Grow(1), s.MinWidth(0),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text("搜索").Style(s.NoWrap(true))
			ui.Text("⌘K").Style(s.FontSize(kitSizeCaption), s.NoWrap(true))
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
		drawBackToWorkspaceRow(a, th, 36, a.GoTo)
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
		s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.LineHeight(1.5),
		s.NoWrap(true), s.Overflow(s.Clip),
	)).Label(item.label)
	return row.Children(func() {
		shellIconSlot(18, func() { icon(item.icon, 18, p.Subtle) })
		shellRowLabel(item.label, func() {
			ui.Text("未开放").Style(
				s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Regular),
				s.TextColor(p.Subtle), s.NoWrap(true),
			)
		})
	})
}

func drawBackToWorkspaceRow(a *App, th shellColors, rowH float32, nav func(int)) ui.Element {
	_ = nav
	return shellRow(th, rowH, false, "返回工作台", func() { workspaceOpenSession(a, SessionMioMain) }, func() {
		shellIconSlot(18, func() { icon("arrow-left", 18, th.p.Muted) })
		shellRowText("返回工作台")
	})
}

func drawSettingsGroups(a *App, th shellColors, page int, rowH float32, nav func(int)) {
	p := th.p
	for _, group := range shellSettingsGroups {
		shellGroupTitle(p, group.title)
		for _, item := range group.items {
			it := item
			if it.target == 0 {
				drawUnavailableSettingsRow(th, rowH, it)
				continue
			}
			active := shellSettingsItemActive(page, it)
			col := p.Muted
			if active {
				col = p.Ink
			}
			shellRow(th, rowH, active, it.label, func() { nav(it.target) }, func() {
				shellIconSlot(18, func() { icon(it.icon, 18, col) })
				shellRowText(it.label)
			})
		}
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
	section := shellRailSection(page)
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
			if t.section == "chat" {
				onClick = func() { workspaceOpenSession(a, SessionMioMain) }
			}
			btn := ui.Column().Style(s.Of(
				s.Grow(1), s.MinHeight(kitTouchHeight),
				s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(2),
				s.TextColor(col), s.Cursor(s.CursorPointer),
			)).Label(t.label).Role(ui.RoleButton).Focusable().OnClick(onClick)
			btn.Children(func() {
				icon(t.icon, 18, col)
				ui.Text(t.label).Style(
					s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(weight), s.NoWrap(true),
				)
			})
		}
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
			// Drawer head: Mio avatar + name on the left, 44px close button on
			// the right.
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Padding(0, 4),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					avatar(true, 20)
					ui.Text("Mio").Style(
						s.Font(kitFontSans), s.FontSize(kitSizeHeading), s.FontWeight(s.Semibold),
						s.TextColor(p.Ink), s.NoWrap(true),
					)
				})
				closeBtn := ui.Row().Style(s.Of(
					s.Width(kitTouchHeight), s.Height(kitTouchHeight),
					s.Radius(kitRadiusInner), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Cursor(s.CursorPointer), shellHoverMotion,
					s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
				)).Label("关闭菜单").Role(ui.RoleButton).Focusable().OnClick(closeDrawer)
				closeBtn.Children(func() { icon("x", 18, p.Muted) })
			})

			ui.Dynamic(func() {
				workspaceWatch(a)
				if spec, ok := shellNarrowToolEntry(a, page); ok {
					drawMobileDrawerToolEntry(a, st, page, th, spec)
				}
			})

			if isSettingsPage(page) {
				drawBackToWorkspaceRow(a, th, kitTouchHeight, nav)
				shellGroupTitle(p, "设置")
				drawSettingsGroups(a, th, page, kitTouchHeight, nav)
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
			ui.Show(func() bool { return !p12BotRemoved(a) }, func() {
				botRow := shellRow(th, kitTouchHeight, page == 5 || page == 9 || page == 12 || page == 17, "RoamBlocks 工程 Bot", func() { openSession(SessionBotMain) }, func() {
					shellIconSlot(18, func() {
						ui.Dynamic(func() {
							_ = a.DemoVersion().Get()
							p12ContactAvatar(a, ContactBotID, 18)
						})
					})
					shellRowLabelDynamic(demoContactName(a, ContactBotID, "RoamBlocks 工程 Bot"), func() {
						ui.Show(func() bool { return demoRunningCount(a) > 0 }, func() {
							kitCount(th.light, demoRunningText(a))
						})
					})
				})
				botRow.Label(demoContactName(a, ContactBotID, "RoamBlocks 工程 Bot"))
				botRow.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 1 {
						st.drawerOpen.Set(false)
						p12OpenBotMenuAt(a, ev.Window.X, ev.Window.Y)
					}
				})
				tree := ui.Column().Style(s.Of(
					s.MarginLeft(21), s.PaddingLeft(10), s.MarginTop(2), s.MarginBottom(4),
					s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
					s.Direction(s.Vertical), s.Gap(2), s.Overflow(s.Clip), s.NoShrink(true),
				))
				tree.Children(func() {
					drawSessionSubs(a, th, page, kitTouchHeight, openSession)
				})
			})
			ui.Show(func() bool { return p12BotRemoved(a) }, func() {
				shellRow(th, kitTouchHeight, false, "恢复 RoamBlocks 工程 Bot", func() {
					p12RestoreBot(a)
					st.drawerOpen.Set(false)
				}, func() {
					shellIconSlot(18, func() { icon("rotate-ccw", 18, th.p.Muted) })
					shellRowText("恢复 RoamBlocks 工程 Bot")
				})
			})
			shellRow(th, kitTouchHeight, false, "新建项目 Bot", func() { nav(12) }, func() {
				shellIconSlot(18, func() { icon("plus", 18, p.Muted) })
				shellRowText("新建项目 Bot")
			})
		})
	})
}
