package main

// Page 02 · 统筹会话与历史 (#72).
//
// Restores the 1440×900 dark design of design/mio-ui (v12):
//   - the 36px context strip above the conversation: 统筹 · RoamBlocks 工程 Bot,
//     the live equalizer and shimmer of 执行中 while Demo's coord session is
//     Running (it opens true), and the #12 侧栏重构 task link;
//   - the centered 680px chat column with the coord seed turns: the collapsed
//     search_files tool row, the edit_file diff of ui/tone/styles/surface.css
//     (+18 −44) and the node scripts/guard.mjs staged terminal result;
//   - the shared composer (#63) at the foot with its 继续补充统筹要求…
//     placeholder, Claude Opus 4 / 高 / 46%, the stop button while Running and
//     the 已归档 3 条旧会话 undo toast (Demo.HistoryView().Undo, UndoArchive);
//   - the right-hand 历史 panel (page02_history.go): scope, search, pagination,
//     row selection and routing through App.GoTo.
//
// All data comes from the local Demo (#60): no real session, file, service or
// network is touched. The shell (#61), chrome (#62), composer (#63), icons and
// avatars (#59) and kit (#58) are the shared layers; this file only renders
// page 02 around them.

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p02Page         = 2
	p02PageTitle    = "统筹会话与历史"
	p02Placeholder  = "继续补充统筹要求…"
	p02ChatMaxWidth = 680
	p02ChatGutter   = 28
	p02CtxHeight    = 36
	p02VenueHeight  = 42
	p02NarrowMax    = 768
)

type p02State struct {
	scope    *ui.Signal[int]
	query    *ui.Signal[string]
	selected *ui.Signal[string]
}

func p02StateFor(a *App) *p02State {
	return a.Local("p02.state", func() any {
		d := a.Demo()
		scope := 0
		query := ""
		if d != nil {
			if d.HistoryScope == HistoryScopeAll {
				scope = 1
			}
			query = d.HistoryQuery
		}
		return &p02State{
			scope:    ui.NewSignal(scope),
			query:    ui.NewSignal(query),
			selected: ui.NewSignal("h-001"),
		}
	}).(*p02State)
}

var p02HoverMotion = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

func init() {
	registerPage(p02Page, p02PageTitle, drawP02Page)
	registerPanel(p02Page, drawP02Panel)
}

func p02AddInk(light bool) s.Color {
	if effectiveLight(light) {
		return kitToneText(true, kitToneOK)
	}
	return s.Hex("#9EDBB9")
}

func p02DelInk(light bool) s.Color {
	if effectiveLight(light) {
		return kitToneText(true, kitToneErr)
	}
	return s.Hex("#E5A0A0")
}

func p02ProseInk(p Colors) s.Color {
	return proseInkFor(p)
}

// drawP02Page draws the main card body of page 02 under the shell's 52px
// header: context strip, scrolling conversation and the bottom dock.
func drawP02Page(a *App) {
	ui.DynamicOn(func() string {
		_ = a.DemoVersion().Get()
		return workspaceCurrentSessionID(a)
	}, func(sessionID string) {
		if sess := dynamicSessionOf(a); sess != nil && sessionID != SessionCoord {
			drawDynamicSession(a, sess)
			return
		}
		p := palette(false)
		d := a.Demo()
		coord := d.Session(SessionCoord)
		placeholder := p02Placeholder
		if coord != nil && coord.Placeholder != "" {
			placeholder = coord.Placeholder
		}
		size := ui.Current().Size()
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.MinHeight(0),
			s.Background(p.Card),
		)).Children(func() {
			p02ContextStrip(a, p)
			p02ChatScroll(a, p, coord, size)
			p02Dock(a, p, placeholder)
		})
	})
}

func p02ContextStrip(a *App, p Colors) {
	d := a.Demo()
	role := "统筹"
	contactName := "RoamBlocks 工程 Bot"
	taskID := "#12"
	taskLink := "#12 侧栏重构"
	if coord := d.Session(SessionCoord); coord != nil {
		if coord.RoleLabel != "" {
			role = coord.RoleLabel
		}
		if c := d.Contact(coord.ContactID); c != nil && c.Name != "" {
			contactName = c.Name
		}
		if coord.TaskID != "" {
			taskID = coord.TaskID
		}
		if coord.TaskLink != "" {
			taskLink = coord.TaskLink
		}
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p02CtxHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(0, 24), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0),
		)).Children(func() {
			icon("git-branch", 13, p.Muted)
			ui.Text(role).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(p.Ink), s.NoWrap(true), s.MaxLines(1),
			))
			ui.Text("·").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.NoWrap(true), s.MaxLines(1),
			))
			ui.Text(contactName).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
				s.MinWidth(0), s.Shrink(1), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
			))
			ui.Show(func() bool {
				a.DemoVersion().Get()
				sess := a.Demo().Session(SessionCoord)
				return sess != nil && sess.Running
			}, func() {
				p02RunningMark(p)
			}, func() {
				ui.Text("已停止").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.NoWrap(true), s.MaxLines(1),
				))
			})
		})
		p02TaskLink(a, p, taskID, taskLink)
	})
}

// p02RunningMark is the design's .bar-eq + .live-shimmer of 执行中: three live
// blue bars in a 1.1s equalizer and a text color shimmer.
func p02RunningMark(p Colors) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
	)).Children(func() {
		p02Equalizer()
		shimmer := ui.Loop(2400*time.Millisecond, ui.Linear)
		ui.Text("执行中").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.NoWrap(true), s.MaxLines(1),
			s.TextColor(func() s.Color {
				t := float64(shimmer.Get())
				k := 0.5 - 0.5*math.Cos(2*math.Pi*t)
				return p.Muted.Mix(p.Ink, float32(0.35+0.65*k))
			}),
		))
	})
}

func p02Equalizer() ui.Element {
	eq := ui.Loop(1100*time.Millisecond, ui.EaseInOut)
	phases := [...]float32{0, 0.318, 0.636}
	return ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
		s.Height(12), s.NoShrink(true), s.MarginLeft(4),
	)).Children(func() {
		for _, ph := range phases {
			phase := ph
			ui.Box().Style(s.Of(
				s.Width(2), s.Height(12), s.Radius(2), s.NoShrink(true), s.Background(kitLiveColor),
				s.ScaleY(func() float64 {
					t := math.Mod(float64(eq.Get())+float64(phase), 1)
					return 0.32 + 0.68*math.Sin(math.Pi*t)
				}),
			))
		}
	})
}

func p02TaskLink(a *App, p Colors, taskID, label string) {
	el := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
		s.Background(s.Transparent), s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		p02HoverMotion,
		s.Hover(s.TextColor(p.Ink)),
		s.Pressed(s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
		d := a.Demo()
		if taskID != "" {
			d.OpenTask(taskID)
		}
		a.GoTo(11)
	})
	el.Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		))
		icon("arrow-up-right", 13, p.Muted)
	})
}

func p02ChatScroll(a *App, p Colors, coord *Session, size ui.Reader[ui.Size]) {
	narrow := func() bool { return size.Get().Width <= p02NarrowMax }
	sessionID := SessionCoord
	if coord != nil && coord.ID != "" {
		sessionID = coord.ID
	}
	sessionChatScroll(a, sessionID, ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(20), s.PaddingBottom(12),
		s.PaddingLeft(func() float32 {
			if narrow() {
				return 14
			}
			return 28
		}),
		s.PaddingRight(func() float32 {
			if narrow() {
				return 14
			}
			return 28
		}),
	))).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(p02ChatMaxWidth), s.AlignSelf(s.Center), s.Gap(18),
		)).Children(func() {
			if coord != nil {
				for _, m := range coord.Messages {
					if m != nil && m.Origin == OriginSeed {
						p02Message(a, p, coord, m, size)
					}
				}
			}
			// Locally sent messages, streaming mock replies and their actions
			// come from #63's chatTurns at the end of the column.
			chatTurns(a)
		})
	})
}

func p02Message(a *App, p Colors, sess *Session, m *Message, size ui.Reader[ui.Size]) {
	if m.FromUser {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.End))).Children(func() {
			ui.Text(p02PlainText(m)).Selectable().Style(s.Of(
				s.MaxWidth(530), s.Background(p.Elevated), s.Padding(10, 14), s.Radius(12),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.55), s.TextColor(p.Ink),
			))
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			avatar(m.Author == "Mio", 24)
			ui.Text(m.Author).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
			))
			ui.Text(m.Time).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"),
			))
		})
		ui.Column().Style(s.Of(
			s.Gap(10),
			s.PaddingLeft(func() float32 {
				if size.Get().Width <= p02NarrowMax {
					return 0
				}
				return 32
			}),
		)).Children(func() {
			for _, b := range m.Blocks {
				p02Block(a, p, sess, b)
			}
		})
	})
}

func p02PlainText(m *Message) string {
	var parts []string
	for _, b := range m.Blocks {
		if b.Kind == BlockProse && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func p02Block(a *App, p Colors, sess *Session, b Block) {
	switch b.Kind {
	case BlockProse:
		if b.Text == "" {
			return
		}
		ui.Text(b.Text).Selectable().Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(p02ProseInk(p)),
		))
	case BlockToolRow:
		p02ToolRow(p, b)
	case BlockToolBlock:
		p02ToolBlock(a, p, sess, b)
	default:
		if b.Text != "" {
			ui.Text(b.Text).Selectable().Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(p02ProseInk(p)),
			))
		}
	}
}

func p02ToolRow(p Colors, b Block) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MinHeight(30), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.Radius(6), s.Background(s.Transparent),
		p02HoverMotion, s.Hover(s.Background(p.Hover())),
	)).Children(func() {
		if b.Icon != "" {
			icon(b.Icon, 14, p.Muted)
		}
		ui.Text(b.Text).Style(s.Of(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		)).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
				))
			}
			icon("chevron-right", 13, p.Subtle)
		})
	})
}

func p02ToolBlock(a *App, p Colors, sess *Session, b Block) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(8), s.Background(p.Well),
		s.BorderWidth(1), s.BorderColor(p.Line), s.Overflow(s.Clip),
	)).Children(func() {
		p02ToolBlockHead(a, p, sess, b)
		switch {
		case len(b.Diff) > 0:
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 0))).Children(func() {
				for _, dl := range b.Diff {
					p02DiffLine(p, dl)
				}
			})
		case len(b.Output) > 0:
			ui.Text(strings.Join(b.Output, "\n")).Selectable().Style(s.Of(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.65),
				s.Padding(10, 12), s.Width(s.Fill), s.TextColor(p.Muted),
			))
		}
	})
}

func p02ToolBlockHead(a *App, p Colors, sess *Session, b Block) {
	light := p.IsLight()
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(34), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 12),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		if b.Icon != "" {
			icon(b.Icon, 14, p.Muted)
		}
		ui.Text(b.Text).Style(s.Of(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		)).Children(func() {
			if len(b.Diff) > 0 || b.Add > 0 || b.Del > 0 {
				if b.Add > 0 {
					ui.Text(fmt.Sprintf("+%d", b.Add)).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.TextColor(p02AddInk(light)), s.FontFeatures("tnum"),
						s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
					))
				}
				if b.Del > 0 {
					ui.Text(fmt.Sprintf("-%d", b.Del)).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.TextColor(p02DelInk(light)), s.FontFeatures("tnum"),
						s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
					))
				}
				return
			}
			if b.Meta != "" {
				ui.Text(b.Meta).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
				))
			}
			switch b.State {
			case "ok":
				icon("check", 13, p.Subtle)
			case "error":
				icon("x", 13, kitToneText(light, kitToneErr))
			}
		})
		if sess != nil {
			if path := projectToolsPathFromText(b.Text); path != "" {
				chatDiffButton(p, path, func() { a.LocateChatFile(sess.ID, path) })
			}
		}
	})
}

// chatDiffButton 是聊天工具调用上的「查看 Diff」入口：在真实聊天界面点开
// 对应项目文件与 Diff（#141），没有匹配路径的调用不显示。
func chatDiffButton(p Colors, label string, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label("查看 Diff").Tooltip(label).OnClick(onClick)
	btn.Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.NoShrink(true),
		s.Height(22), s.Padding(0, 6), s.Radius(5),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
		s.Cursor(s.CursorPointer), p02HoverMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Children(func() {
		ui.Text("查看 Diff").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted), s.NoWrap(true),
		)
	})
	return btn
}

func p02DiffLine(p Colors, dl DiffLine) {
	light := p.IsLight()
	bg := s.Transparent
	fg := p.Subtle
	switch dl.Kind {
	case "add":
		bg = s.RGBA(82, 196, 138, 0.08)
		fg = p02AddInk(light)
	case "del":
		bg = s.RGBA(239, 68, 68, 0.08)
		fg = p02DelInk(light)
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start),
		s.Background(bg), s.Padding(1, 12),
	)).Children(func() {
		ui.Text(dl.Text).Selectable().Style(s.Of(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.6),
			s.TextColor(fg), s.Grow(1), s.MinWidth(0),
		))
	})
}

// p02Dock is the bottom of the main card: the undo toast above the shared
// composer (#63), with the 8px top gap and 8px gap between them of the
// design's .composer-dock.
func p02Dock(a *App, p Colors, placeholder string) {
	ui.Show(func() bool {
		a.DemoVersion().Get()
		return a.Demo().HistoryView().Undo != nil
	}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(8, 28),
		)).Children(func() {
			p02UndoToast(a, p)
		})
	}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(8), s.NoShrink(true)))
	})
	composer(a, placeholder)
}

func p02UndoToast(a *App, p Colors) {
	text := "已归档 3 条旧会话"
	label := "撤回"
	if v := a.Demo().HistoryView(); v.Undo != nil {
		if v.Undo.Text != "" {
			text = v.Undo.Text
		}
		if v.Undo.UndoLabel != "" {
			label = v.Undo.UndoLabel
		}
	}
	toast := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(p02ChatMaxWidth), s.Height(36), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(0, 12), s.Radius(8), s.Background(p.Elevated),
		s.BorderWidth(1), s.BorderColor(p.Strong),
	)).Role(ui.RoleStatus)
	toast.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
		)).Children(func() {
			icon("archive", 14, p.Ink)
			ui.Text(text).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				s.NoWrap(true), s.MaxLines(1),
			))
		})
		undo := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			s.Height(24), s.NoShrink(true), s.Padding(0, 9), s.Radius(5),
			s.Background(p.Veil(0.08)), s.Cursor(s.CursorPointer), p02HoverMotion,
			s.TextColor(p.Ink),
			s.Hover(s.Background(p.Veil(0.14))),
			s.Pressed(s.Background(p.Veil(0.18)), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
			a.Demo().UndoArchive()
		})
		undo.Children(func() {
			icon("undo-2", 12, p.Ink)
			ui.Text(label).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.NoWrap(true), s.MaxLines(1),
			))
		})
	})
}
