package main

// Narrow-window current-page tools and details (#94).
//
// At 390..768px the desktop shell hides the right card (design v12), so pages
// whose actions live there lose their entry. The narrow workbench drawer now
// offers one row for the current page's panel:
//
//   - tools pages 01/02/05/09/10/17: 本页工具 · <current session's active tool>,
//     showing #62's tools row and the active tool's panel inside a left sheet;
//     switching tools inside the sheet stays in the sheet and conversation (#127);
//   - self-titled detail panels 06/11: 本页详情 · 长期记忆/交付与检查, reusing
//     their own 52px title and body with a 返回正文 row (they carry no close
//     button of their own).
//
// Pages 13/14 already inline their details at <=768px, 08/12 are full-window
// overlays and 18 draws the whole window itself, so none of them gets an
// entry. Choosing the row closes the drawer first and opens the sheet on the
// next turn, so the sheet starts with the page's focus to give back when it
// closes, no two panels mount together, and the narrow layout restores on
// page switch or widening. Everything is local demo UI state.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shellNarrowToolSpec describes the narrow drawer entry and sheet of one page.
type shellNarrowToolSpec struct {
	label  string // panel/tool name: 看板, 历史, 长期记忆…
	icon   string // Kubai Line icon
	detail bool   // self-titled 06/11: own title row, plus a 返回正文 row
}

// shellNarrowDetailSpecFor maps the self-titled detail pages 06/11, whose
// panels keep their own 52px heading. 13/14 inline their details at narrow
// widths, 08/12 are full-window overlays and 18 draws itself.
func shellNarrowDetailSpecFor(page int) (shellNarrowToolSpec, bool) {
	switch page {
	case 6:
		return shellNarrowToolSpec{label: "长期记忆", icon: "brain", detail: true}, true
	case 11:
		return shellNarrowToolSpec{label: "交付与检查", icon: "shield", detail: true}, true
	}
	return shellNarrowToolSpec{}, false
}

// shellNarrowToolSpecFor returns the design page's sample tool entry. The live
// entry follows the current session's active tool in shellNarrowToolSpecNow
// (#127); this keeps the single-page sample mapping used by tests/fallback.
func shellNarrowToolSpecFor(page int) (shellNarrowToolSpec, bool) {
	switch page {
	case 1:
		return shellNarrowToolSpec{label: "看板", icon: "kanban"}, true
	case 2:
		return shellNarrowToolSpec{label: "历史", icon: "history"}, true
	case 5:
		return shellNarrowToolSpec{label: "浏览器", icon: "globe"}, true
	case 6:
		return shellNarrowToolSpec{label: "长期记忆", icon: "brain", detail: true}, true
	case 9:
		return shellNarrowToolSpec{label: "终端", icon: "terminal"}, true
	case 10:
		return shellNarrowToolSpec{label: "文件", icon: "folder"}, true
	case 11:
		return shellNarrowToolSpec{label: "交付与检查", icon: "shield", detail: true}, true
	case 17:
		return shellNarrowToolSpec{label: "历史", icon: "history"}, true
	}
	return shellNarrowToolSpec{}, false
}

// shellNarrowToolSpecNow resolves the narrow entry from the current page and
// active tool, so after switching a tool the drawer entry names that tool on
// any tool page instead of a fixed page mapping.
func shellNarrowToolSpecNow(a *App, page int) (shellNarrowToolSpec, bool) {
	if spec, ok := shellNarrowDetailSpecFor(page); ok {
		return spec, true
	}
	if page == 8 || !shellPageHasTools(page) {
		return shellNarrowToolSpec{}, false
	}
	if lc := liveFor(a); lc != nil {
		tab := livePanelKey(lc.ActivePanelTab())
		for _, spec := range tabsToolSpecs {
			if spec.pane == tab {
				return shellNarrowToolSpec{label: spec.label, icon: spec.icon}, true
			}
		}
		return shellNarrowToolSpec{label: "历史", icon: "history"}, true
	}
	spec, ok := workspaceToolByPane(workspaceActiveToolNow(a, page))
	if !ok {
		return shellNarrowToolSpec{}, false
	}
	return shellNarrowToolSpec{label: spec.label, icon: spec.icon}, true
}

// shellNarrowToolEntryText is the visible and accessible label of the drawer
// row (and the sheet's dialog label).
func shellNarrowToolEntryText(spec shellNarrowToolSpec) string {
	if spec.detail {
		return "本页详情 · " + spec.label
	}
	return "本页工具 · " + spec.label
}

// appPanelRegistered reports whether page registered a right-card panel.
func appPanelRegistered(a *App, page int) bool {
	_, ok := a.routes.panels[page]
	return ok
}

// shellNarrowToolEntry returns the drawer entry when page has an eligible
// right pane for the current tool (or a self-titled detail panel).
func shellNarrowToolEntry(a *App, page int) (shellNarrowToolSpec, bool) {
	spec, ok := shellNarrowToolSpecNow(a, page)
	if !ok {
		return shellNarrowToolSpec{}, false
	}
	if spec.detail {
		if !appPanelRegistered(a, page) {
			return shellNarrowToolSpec{}, false
		}
		return spec, true
	}
	if liveFor(a) != nil {
		return spec, true
	}
	if workspacePanelPageNow(a, page) == 0 {
		return shellNarrowToolSpec{}, false
	}
	return spec, true
}

// shellNarrowToolAvailable reports whether the narrow sheet can show page's
// panel right now.
func shellNarrowToolAvailable(a *App, page int) bool {
	_, ok := shellNarrowToolEntry(a, page)
	return ok
}

// drawMobileDrawerToolEntry adds the current page's tools/details row to the
// narrow drawer, above the session navigation.
func drawMobileDrawerToolEntry(a *App, st *shellState, page int, th shellColors, spec shellNarrowToolSpec) {
	p := th.p
	label := shellNarrowToolEntryText(spec)
	c := ui.Current()
	open := func() {
		// Close the drawer first; the sheet opens on the next main-loop turn
		// (after the drawer layer has closed and given the focus back to the
		// page), so the sheet captures that focus to restore on close and no
		// two panels ever mount together.
		st.pendingTool = page
		st.drawerOpen.Set(false)
		c.Post(func() {
			if st.pendingTool != page || st.drawerOpen.Peek() {
				return
			}
			st.pendingTool = 0
			if a.Page() != page || !shellNarrowToolAvailable(a, page) {
				return
			}
			if c.Size().Get().Width > shellNarrowMax {
				return
			}
			st.toolViewOpen.Set(true)
		})
	}
	shellRow(th, kitTouchHeight, false, label, open, func() {
		shellIconSlot(18, func() { icon(spec.icon, 18, p.Muted) })
		shellRowLabel(label, func() { icon("chevron-right", 16, p.Subtle) })
	})
}

// drawMobileToolSheet draws the narrow tools/details sheet over a scrim. It
// reuses #62's tools row (or the shell's fallback tools row) for 01/02/05/09/
// 10/17 and App.DrawPanel for the body. 06/11 add a 返回正文 row above their
// own self-titled heading because those panels carry no close button.
func drawMobileToolSheet(a *App, st *shellState, page int, th shellColors, size ui.Reader[ui.Size], safe ui.Reader[ui.Insets]) {
	p := th.p
	spec, ok := shellNarrowToolEntry(a, page)
	if !ok {
		return
	}
	closeSheet := func() { st.toolViewOpen.Set(false) }
	ui.DialogBase(st.toolViewOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Background(s.RGBA(0, 0, 0, 0.52)),
			s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Stretch),
		))
		panel.Label(func() string {
			if spec.detail {
				return shellNarrowToolEntryText(spec)
			}
			shellNarrowWatchTool(a)
			if cur, ok := shellNarrowToolEntry(a, page); ok {
				return shellNarrowToolEntryText(cur)
			}
			return shellNarrowToolEntryText(spec)
		})
		panel.Style(s.Of(
			s.Width(func() float32 {
				w := size.Get().Width * 0.84
				if w > shellDrawerMaxW {
					w = shellDrawerMaxW
				}
				return w
			}),
			s.Height(s.Fill), s.Direction(s.Vertical), s.Overflow(s.Clip),
			s.Background(p.Card), s.Radius(0),
			s.Shadow(s.BoxShadow{X: 16, Blur: 40, Color: s.RGBA(0, 0, 0, 0.4)}),
		))
		panel.Style(s.Dynamic(func() s.Attr {
			return s.Padding(safe.Get().Top, 0, safe.Get().Bottom, 0)
		}))
		panel.Children(func() {
			if spec.detail {
				drawMobileToolBackRow(th, closeSheet)
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Direction(s.Vertical), s.Overflow(s.Clip),
				)).Children(a.DrawPanel)
				return
			}
			// Tool pages switch tools inside the sheet without closing it or
			// touching the conversation (#127): the header tabs and the body
			// both follow the current session's active tool.
			ui.DynamicOn(func() string {
				return shellRightPaneKey(a, page)
			}, func(string) {
				if tools := shellToolsFn(); tools != nil {
					// #62 draws the 52px tools row (tabs + close). Its close
					// calls App.TogglePanel, which closes this sheet on narrow
					// windows without touching the desktop panel state.
					tools(a)
				} else {
					drawPaneToolsFallback(a, th)
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Direction(s.Vertical), s.Overflow(s.Clip),
				)).Children(a.DrawPanel)
			})
		})
	})
}

// drawMobileToolBackRow is the 44px 返回正文 row of the self-titled detail
// panels (06/11) in the narrow sheet.
func drawMobileToolBackRow(th shellColors, onClose func()) {
	p := th.p
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(4, 12),
		s.Direction(s.Vertical),
	)).Children(func() {
		shellRow(th, kitTouchHeight, false, "返回正文", onClose, func() {
			shellIconSlot(18, func() { icon("arrow-left", 18, p.Muted) })
			shellRowText("返回正文")
		})
	})
}
