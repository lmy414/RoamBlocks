package main

// The main-card headers of the shell: the settings header (07/15/16), the
// fallback header used when #62 has not registered its chrome yet, and the
// fallback tools header of the right card. The #62 chrome callbacks draw the
// full 52px rows themselves; the shell never wraps them in extra padding.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// drawMainHeader draws the 52px header inside the main card.
//
//   - settings pages (07/15/16): the shell draws 返回工作台 / 设置 here;
//   - other pages (except 18): #62's top chrome draws the whole row (menu
//     button on narrow windows, Mio home tab, session tabs, pane toggle);
//   - before #62 registers its chrome (isolated shell tests, early capture),
//     a minimal fallback row keeps the layout and the panel toggle usable.
func drawMainHeader(a *App, page int, th shellColors, size ui.Reader[ui.Size]) {
	if shellIsSettingsPage(a, page) {
		drawSettingsHeader(a, page, th, size)
		return
	}
	if top, _ := shellChromeFns(); top != nil {
		ui.Dynamic(func() { top(a) })
		return
	}
	drawTopFallback(a, th, size)
}

// drawSettingsHeader is the settings card header of screens 07/15/16: a back
// button labelled 返回工作台, a slash and the 设置 title. On narrow windows a
// 44px menu button precedes it.
func drawSettingsHeader(a *App, page int, th shellColors, size ui.Reader[ui.Size]) {
	p := th.p
	title := "设置"
	switch {
	case liveFor(a) != nil:
	case page == ownerPage:
		title = "站长"
	case page == prefsPage:
		title = "工作台偏好"
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Show(func() bool { return size.Get().Width <= shellNarrowMax }, func() {
			shellMenuButton(a, th, kitTouchHeight)
		})
		ui.Row().Style(s.Of(
			s.Grow(1), s.MinWidth(0),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.PaddingLeft(4),
		)).Children(func() {
			back := ui.Row().Style(s.Of(
				s.Height(36), s.Padding(0, 10), s.Radius(kitRadiusInner), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.TextColor(p.Muted), s.Cursor(s.CursorPointer), shellHoverMotion,
				s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			)).Label("返回工作台").Role(ui.RoleButton).Focusable().OnClick(func() { shellReturnToWorkbench(a) })
			if liveFor(a) != nil {
				back.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
			back.Children(func() {
				icon("arrow-left", 15, p.Muted)
				ui.Text("返回工作台").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.NoWrap(true),
				)
			})
			ui.Text("/").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Strong), s.NoWrap(true),
			)
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Semibold), s.TextColor(p.Ink), s.NoWrap(true),
			)
		})
		ui.Spacer()
		if liveFor(a) == nil {
			notificationBellButton(a, th.light)
			connectionToggle(a, th.light)
		}
	})
}

// drawTopFallback draws a minimal 52px main header when #62's top chrome is
// not registered: menu button on narrow windows, the Mio home tab, and the
// panel toggle when the page has a panel.
func drawTopFallback(a *App, th shellColors, size ui.Reader[ui.Size]) {
	p := th.p
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Show(func() bool { return size.Get().Width <= shellNarrowMax }, func() {
			shellMenuButton(a, th, kitTouchHeight)
		})
		ui.Row().Style(s.Of(
			s.Height(36), s.Padding(0, 12), s.Radius(kitRadiusInner), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
			s.Background(p.Active()),
		)).Children(func() {
			avatar(true, 16)
			ui.Text("Mio").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(p.Ink), s.NoWrap(true),
			)
		})
		ui.Spacer()
		notificationBellButton(a, th.light)
		connectionToggle(a, th.light)
		ui.Show(func() bool { return a.HasPanel() }, func() {
			shellPanelToggleButton(a, th)
		})
	})
}

// shellPanelToggleButton is the 36×36 pane toggle with a reactive active wash
// (Checked binds to App.PanelOpen) for the fallback header. #62 draws its own
// toggle in the real chrome with the same App.TogglePanel/PanelOpen API.
func shellPanelToggleButton(a *App, th shellColors) ui.Element {
	p := th.p
	el := ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		shellHoverMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Checked(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Label("切换右侧面板").Role(ui.RoleButton).Focusable().OnClick(a.TogglePanel)
	el.Checked(func() bool { return a.PanelOpen() })
	return el.Children(func() {
		icon("panel-right", 18, p.Muted)
	})
}

// drawPaneToolsFallback is a minimal 52px tools row shown at the top of the
// right card only when #62's tools chrome is not registered.
func drawPaneToolsFallback(a *App, th shellColors) {
	p := th.p
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(8, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Text("右侧面板").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(p.Subtle), s.NoWrap(true),
		)
		closeBtn := ui.Row().Style(s.Of(
			s.Width(24), s.Height(24), s.Radius(kitRadiusInner), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer), shellHoverMotion,
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		)).Label("收起右侧栏").Role(ui.RoleButton).Focusable().OnClick(a.TogglePanel)
		closeBtn.Children(func() { icon("x", 13, p.Muted) })
	})
}

// shellMenuButton is the 44px narrow-window menu button that opens the
// session/settings drawer.
func shellMenuButton(a *App, th shellColors, size float32) ui.Element {
	p := th.p
	return ui.Row().Style(s.Of(
		s.Width(size), s.Height(size), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).Label("打开导航菜单").Role(ui.RoleButton).Focusable().OnClick(a.ToggleDrawer).Children(func() {
		icon("sidebar", 18, p.Muted)
	})
}
