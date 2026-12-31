package main

// Page 02 right-hand 历史 panel (#72).
//
// Under the shell's 52px tools row (#62) it draws the design's history card:
//   - hist-tools: the 当前 Bot / 全部 segmented scope, the filtered count
//     (128 条 initially), and the 搜索会话… field;
//   - hist-list: the 25 rows of the current page from Demo.HistoryView() over
//     the 128 real synthetic entries, with row selection and opening entries
//     that carry a SessionID through App.GoTo;
//   - pager: the fixed 42px bottom navigation (1–25 / 128, 1 2 3 4 5 … 6).
//
// Scope, query, page and archive undo all live in Demo (#60); this file only
// keeps the input signals in step and redraws from DemoVersion.

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func drawP02Panel(a *App) {
	p := palette(false)
	st := p02StateFor(a)

	// Mirror Demo into the local input signals when something else changes
	// the query or scope (for example another page or a test).
	ui.Watch(func() uint64 { return a.DemoVersion().Get() }, func(_, _ uint64) {
		cur := a.Demo()
		if cur == nil {
			return
		}
		if st.query.Peek() != cur.HistoryQuery {
			st.query.Set(cur.HistoryQuery)
		}
		want := 0
		if cur.HistoryScope == HistoryScopeAll {
			want = 1
		}
		if st.scope.Peek() != want {
			st.scope.Set(want)
		}
	})
	// The segmented control updates its signal; push real changes into Demo.
	ui.Watch(func() int { return st.scope.Get() }, func(idx, _ int) {
		scope := HistoryScopeCurrentBot
		if idx == 1 {
			scope = HistoryScopeAll
		}
		if cur := a.Demo(); cur != nil && cur.HistoryScope != scope {
			cur.SetHistoryScope(scope)
		}
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Background(p.Card),
	)).Children(func() {
		p02HistoryTools(a, p, st)
		p02HistoryList(a, p, st)
		ui.Dynamic(func() {
			a.DemoVersion().Get()
			p02Pager(a, p)
		})
	})
}

func p02HistoryTools(a *App, p Colors, st *p02State) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 14, 10, 14), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			kitSegmented(false, []string{HistoryScopeCurrentBot, HistoryScopeAll}, st.scope)
			ui.Text(func() string {
				a.DemoVersion().Get()
				return fmt.Sprintf("%d 条", a.Demo().HistoryView().Total)
			}).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
			))
		})
		p02HistorySearch(a, p, st)
	})
}

func p02HistorySearch(a *App, p Colors, st *p02State) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitInputHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(0, 10), s.Radius(kitRadiusField), s.Background(p.Veil(0.04)),
	)).Children(func() {
		icon("search", 14, p.Subtle)
		in := ui.TextInput(st.query).Placeholder("搜索会话…")
		in.Label("搜索会话")
		in.Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Height(30), s.MinHeight(0), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Hover(s.BorderColor(s.Transparent)),
			s.Focused(s.BorderColor(s.Transparent)),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
			s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
		))
		in.OnChange(func() {
			a.Demo().SetHistoryQuery(st.query.Peek())
		})
	})
}

func p02HistoryList(a *App, p Colors, st *p02State) {
	key := func() string {
		a.DemoVersion().Get()
		d := a.Demo()
		v := d.HistoryView()
		contactID := ContactBotID
		if s := d.Session(d.SessionID); s != nil {
			if c := d.Contact(s.ContactID); c != nil && c.Kind == ContactKindBot {
				contactID = c.ID
			}
		}
		return fmt.Sprintf("%s|%s|%s|%d", contactID, v.Scope, v.Query, v.Page)
	}
	ui.DynamicOn(key, func(_ string) {
		v := a.Demo().HistoryView()
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
		)).Focusable().Label("会话历史列表").Children(func() {
			if len(v.Items) == 0 {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(24, 14))).Children(func() {
					ui.Text("没有匹配的会话").Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					))
				})
				return
			}
			ui.For(func() []HistoryEntry {
				a.DemoVersion().Get()
				return a.Demo().HistoryView().Items
			}, func(e HistoryEntry) string {
				return e.ID
			}, func(e HistoryEntry) {
				p02HistoryRow(a, p, st, e)
			})
		})
	})
}

func p02HistoryRowLabel(e HistoryEntry) string {
	return e.Title + " · " + e.Desc + " · " + e.Time
}

func p02HistoryRow(a *App, p Colors, st *p02State, e HistoryEntry) {
	active := p.Veil(0.04)
	rowBg := func() s.Color {
		if st.selected.Get() == e.ID {
			return active
		}
		return s.Transparent
	}
	entry := e
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(4),
		s.Padding(12, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		s.Background(rowBg), p02HoverMotion,
		s.Hover(s.Background(p.Hover())),
		s.Cursor(s.CursorPointer),
	)).Role(ui.RoleButton).Focusable()
	row = row.Label(p02HistoryRowLabel(e)).
		Checked(func() bool { return st.selected.Get() == entry.ID }).
		OnClick(func() { p02SelectHistory(a, st, entry) })
	row.Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(10),
		)).Children(func() {
			ui.Text(e.Title).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Ink),
				s.Grow(1), s.Shrink(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
			))
			ui.Text(e.Time).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
			))
		})
		ui.Text(e.Desc).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
			s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
	})
}

// p02SelectHistory highlights the chosen history row and opens the session
// associated with that exact original entry. All 144 synthetic entries can be
// opened and continued: entries without a session get one through the shared
// session workspace (never remapped to a fixed sample session), then route to
// the session's design shell through App.OpenSession (#133/#139).
func p02SelectHistory(a *App, st *p02State, e HistoryEntry) {
	st.selected.Set(e.ID)
	sess, err := sessionWorkspaceFor(a).OpenHistory(e.ID)
	if err != nil || sess == nil {
		return
	}
	tabsStateFor(a).bump()
	p02RouteSession(a, sess.ID)
}

func p02RouteSession(a *App, sessionID string) {
	if !workspaceOpenSession(a, sessionID) {
		return
	}
}

type p02PagerSlot struct {
	page     int
	ellipsis bool
}

// p02PagerSlots lays out the compact page slots of the design: 1..5 … 6 for
// the six pages of the 128-entry current-Bot history, and a symmetric window
// for fewer or more pages.
func p02PagerSlots(pages, current int) []p02PagerSlot {
	if pages < 1 {
		pages = 1
	}
	if current < 1 {
		current = 1
	}
	if current > pages {
		current = pages
	}
	span := func(from, to int) []p02PagerSlot {
		out := make([]p02PagerSlot, 0, to-from+1)
		for n := from; n <= to; n++ {
			out = append(out, p02PagerSlot{page: n})
		}
		return out
	}
	switch {
	case pages <= 5:
		return span(1, pages)
	case pages == 6:
		if current == pages {
			out := []p02PagerSlot{{page: 1}, {ellipsis: true}}
			return append(out, span(2, pages)...)
		}
		out := span(1, pages-1)
		out = append(out, p02PagerSlot{ellipsis: true})
		return append(out, p02PagerSlot{page: pages})
	case current <= 3:
		out := span(1, 5)
		out = append(out, p02PagerSlot{ellipsis: true}, p02PagerSlot{page: pages})
		return out
	case current >= pages-2:
		out := []p02PagerSlot{{page: 1}, {ellipsis: true}}
		return append(out, span(pages-4, pages)...)
	default:
		out := []p02PagerSlot{{page: 1}, {ellipsis: true}}
		out = append(out, span(current-1, current+1)...)
		out = append(out, p02PagerSlot{ellipsis: true}, p02PagerSlot{page: pages})
		return out
	}
}

func p02PagerInfo(v HistoryView) string {
	if v.Total == 0 || v.To == 0 {
		return "0 / 0"
	}
	return fmt.Sprintf("%d–%d / %d", v.From, v.To, v.Total)
}

func p02Pager(a *App, p Colors) {
	v := a.Demo().HistoryView()
	pager := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p02VenueHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 10), s.Gap(6),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line), s.Background(p.Card),
	)).Role(ui.RoleNavigation).Label("会话历史分页")
	pager.Children(func() {
		ui.Text(p02PagerInfo(v)).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1), s.NoShrink(true),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
		)).Children(func() {
			p02PagerArrow(a, p, "chevron-left", "上一页", v.Page > 1, func() {
				a.Demo().SetHistoryPage(v.Page - 1)
			})
			for _, slot := range p02PagerSlots(v.Pages, v.Page) {
				if slot.ellipsis {
					ui.Box().Style(s.Of(
						s.Width(12), s.Height(24), s.Direction(s.Horizontal),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					)).Children(func() {
						ui.Text("…").Style(s.Of(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						))
					})
					continue
				}
				p02PagerPage(a, p, slot.page, slot.page == v.Page)
			}
			p02PagerArrow(a, p, "chevron-right", "下一页", v.Page < v.Pages, func() {
				a.Demo().SetHistoryPage(v.Page + 1)
			})
		})
	})
}

func p02PagerArrow(a *App, p Colors, iconName, label string, enabled bool, onClick func()) {
	attrs := []s.Attr{
		s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(kitRadiusSmall),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.Cursor(s.CursorPointer), p02HoverMotion,
	}
	if enabled {
		attrs = append(attrs,
			s.Hover(s.Background(p.Hover())),
			s.Pressed(s.Background(p.Active()), s.Scale(0.96)),
		)
	} else {
		attrs = append(attrs, s.Cursor(s.CursorDefault))
	}
	el := ui.Box().Style(s.Of(attrs...)).Role(ui.RoleButton).Focusable().
		Label(label).Disabled(!enabled).OnClick(onClick)
	if !enabled {
		el.Style(s.Opacity(0.3))
	}
	el.Children(func() {
		icon(iconName, 13, p.Muted)
	})
}

func p02PagerPage(a *App, p Colors, page int, current bool) {
	attrs := []s.Attr{
		s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(kitRadiusSmall),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontFeatures("tnum"),
		s.Cursor(s.CursorPointer), p02HoverMotion,
	}
	if current {
		attrs = append(attrs,
			s.Background(p.Ink), s.TextColor(p.Ground), s.FontWeight(s.Semibold),
		)
	} else {
		attrs = append(attrs,
			s.Background(s.Transparent), s.TextColor(p.Muted),
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Active()), s.Scale(0.96)),
		)
	}
	el := ui.Box().Style(s.Of(attrs...)).Role(ui.RoleButton).Focusable().
		Label(fmt.Sprintf("第 %d 页", page)).Checked(current).
		OnClick(func() { a.Demo().SetHistoryPage(page) })
	el.Children(func() {
		ui.Text(fmt.Sprintf("%d", page))
	})
}
