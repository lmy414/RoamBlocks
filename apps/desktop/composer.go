package main

// #63 · The shared chat composer and the locally sent turns.
//
// composer draws the bottom input of the seven chat pages (01, 02, 03,
// 05, 09, 10 and 17): the draft field with the system input method, the
// paperclip menu of synthetic local attachments, the model and reasoning
// effort menus, the context usage ring and the send or stop button.
// chatTurns draws the pages' locally sent messages and the simulated
// streaming reply at the end of the conversation.
//
// Every change is local demo state: the draft, messages, model, effort
// and running flag live in a.Demo() (#60), and the composer's own
// a.Local state holds the input signal, pending attachments and the
// chunk timer. Nothing talks to a model, a session, the network or the
// disk. Pages draw their seed messages and their own floating pill or
// toast, call chatTurns at the end of their scroll column, and call
// composer in their bottom dock.
//
// Integration:
//
//	// Once per chat page view, after its dock's floating pill or toast:
//	composer(a, "发消息，@ 或 /")
//	// At the end of the chat column, after the page's own seed messages:
//	chatTurns(a)

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	composerMaxWidth  = 680 // the card's widest, centered in the main card
	composerHeight    = 94  // 12 + 24 input + 12 gap + 36 bar + 8 + 2 borders
	composerGutter    = 28  // the dock's side padding
	composerBottom    = 16  // the dock's bottom padding
	composerRadius    = 12  // the card's corners
	composerBubbleMax = 530 // 78% of the 680 chat column
	composerInputH    = 24  // one line high, scrolls past it
	composerBarH      = 36  // the paperclip's 36px room sets the bar's height
	composerChunkSize = 45 * time.Millisecond
)

// The reasoning effort labels of the composer dropdown share the role
// settings' seven Pi effort levels (#07/#132). Model choices come from
// the shared model catalog of Demo.ModelConfig.
var composerEfforts = []string{"关闭", "极低", "低", "中", "高", "极高", "最大"}

// composerAttachment is a synthetic local file the paperclip can attach.
type composerAttachment struct {
	Name string
	Meta string
}

// composerSamples are the attachments the paperclip menu offers; nothing
// is read from disk.
var composerSamples = []composerAttachment{
	{Name: "截图 · 1440×900.png", Meta: "412 KB"},
	{Name: "guard.log", Meta: "18 KB"},
	{Name: "sidebar.diff", Meta: "6 KB"},
}

// composerUsageByPage is the context usage each design page shows. Pages
// 05, 09 and 17 share the bot-main session but each shows its own value
// (31%, 33%, 34%).
var composerUsageByPage = map[int]int{
	1: 28, 2: 46, 3: 19, 5: 31, 8: 28, 9: 33, 10: 41, 17: 34,
}

// composerSessionID maps a page to the Demo session (#60) whose draft,
// messages, model and effort it shows. Pages 5, 9 and 17 share bot-main.
func composerSessionID(page int) string {
	switch page {
	case 2:
		return SessionCoord
	case 3:
		return SessionReview
	case 10:
		return SessionDev
	case 5, 9, 17:
		return SessionBotMain
	default:
		return SessionMioMain
	}
}

// composerConv is the composer's own state for one Demo session, kept in
// a.Local so pages that share the session (05, 09, 17) share it too.
type composerConv struct {
	app     *App
	session string
	// draft mirrors Demo's session draft for the text area.
	draft *ui.Signal[string]
	// sending mirrors Demo's session Running flag: stop button while true.
	sending *ui.Signal[bool]
	// attach lists the pending synthetic attachments.
	attach *ui.Signal[[]composerAttachment]
	// field is the mounted draft field, to give the focus back after a
	// button or menu action.
	field ui.Element
	// ctx is the window's context, for timers and the clipboard.
	ctx *ui.Context
	// stream is the simulated reply being chunked into Demo, nil at rest.
	stream *composerStream
	// replies counts the simulated replies this session has started.
	replies int
}

// composerStream is one simulated reply being appended to Demo chunk by
// chunk through Context.After, so the UI thread sets every signal.
type composerStream struct {
	full      []rune
	shown     int
	cancel    func()
	done      bool
	requestID string // 关联的发送请求标识（#138），重试回复为空
	targetID  string // 明确流式写入的目标消息编号（#144），空时兼容最后一条流式回复
}

// composerSessionFor resolves the conversation the composer and chat turns
// belong to: the active Demo session (including dynamic #133 sessions that
// share a design shell), falling back to the page's fixed sample session.
func composerSessionFor(a *App, page int) string {
	if a != nil {
		if id := workspaceCurrentSessionID(a); id != "" {
			if d := a.Demo(); d != nil && d.Session(id) != nil {
				return id
			}
		}
	}
	return composerSessionID(page)
}

// composerConvFor returns the composer state of the conversation the
// page shows, making it from Demo's draft and running flag on first use.
func composerConvFor(a *App, page int) *composerConv {
	session := composerSessionFor(a, page)
	return a.Local("composer/"+session, func() any {
		d := a.Demo()
		draft := ""
		running := false
		if sess := d.Session(session); sess != nil {
			draft = sess.Draft
			running = sess.Running
		}
		attach := composerAttachmentsFromWorkspace(sessionWorkspaceFor(a).Attachments(session))
		return &composerConv{
			app:     a,
			session: session,
			draft:   ui.NewSignal(draft),
			sending: ui.NewSignal(running),
			attach:  ui.NewSignalFunc[[]composerAttachment](attach, slices.Equal[[]composerAttachment]),
		}
	}).(*composerConv)
}

// composer draws the page's bottom input: the centered card at most 680
// DIPs wide and 94 high, 16 DIPs above the bottom edge of the main card.
// placeholder is the page's own, such as「发消息，@ 或 /」. The page draws
// its floating pill or undo toast above the call.
func composer(a *App, placeholder string) {
	page := a.page.Peek()
	light := page == 1
	p := palette(light)
	conv := composerConvFor(a, page)
	conv.ctx = ui.Current()
	sess := a.Demo().Session(conv.session)

	// Keep the text area and the stop button in step with the shared
	// Demo state: a draft another component sets, and Running, which
	// page 02 opens true on (the design's stop state).
	ui.Watch(a.DemoVersion().Get, func(_, _ uint64) {
		composerSync(a, conv)
	})
	ui.Watch(sessionWorkspaceFor(a).Version().Get, func(_, _ uint64) {
		composerSync(a, conv)
	})

	// The pills follow the shared model selection resolution (#132):
	// session override, then project override, then global default.
	model := ui.NewMemo(func() string {
		a.DemoVersion().Get()
		if cfg, _ := a.Demo().ResolveSessionModel(conv.session); cfg.Model != "" {
			return cfg.Model
		}
		return a.Demo().GlobalRole(RoleMain).Model
	})
	effort := ui.NewMemo(func() string {
		a.DemoVersion().Get()
		if cfg, _ := a.Demo().ResolveSessionModel(conv.session); cfg.Effort != "" {
			return EffortLabel(cfg.Effort)
		}
		return "高"
	})
	modelDisabled := ui.NewMemo(func() bool {
		a.DemoVersion().Get()
		cfg, _ := a.Demo().ResolveSessionModel(conv.session)
		return cfg.Model != "" && !a.Demo().ModelAvailable(cfg.Model)
	})
	usageBase := composerUsage(page, sess)
	usage := ui.NewMemo(func() int {
		a.DemoVersion().Get()
		return chatUsageForSession(a.Demo(), conv.session, usageBase).Percent
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.PaddingLeft(composerGutter), s.PaddingRight(composerGutter), s.PaddingBottom(composerBottom),
		s.Gap(8),
	)).Children(func() {
		chatBackToLatestButton(a, light, conv.session)
		// Attached samples sit in a wrapping row above the card, so the
		// card keeps its 94 DIPs whether or not anything is attached.
		ui.Show(func() bool { return len(conv.attach.Get()) > 0 }, func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.Wrap(true), s.Gap(6), s.Align(s.Center),
			)).Children(func() {
				ui.For(func() []composerAttachment { return conv.attach.Get() },
					func(at composerAttachment) string { return at.Name },
					func(at composerAttachment) {
						composerAttachmentChip(light, at, func() {
							conv.toggleAttachment(at)
							conv.focusDraft()
						})
					})
			})
		})
		ui.Dynamic(func() {
			ph := placeholder
			if composerOfflineFor(a, page).Get() {
				ph = connectionOfflinePlaceholder
			}
			composerCard(p, func() {
				composerField(a, conv, light, ph)
				composerBar(a, conv, page, light, model, effort, modelDisabled, usage)
			})
		})
	})
}

// composerSync copies Demo's draft and Running flag into the local
// signals, setting only what differs.
func composerSync(a *App, conv *composerConv) {
	sess := a.Demo().Session(conv.session)
	if sess == nil {
		return
	}
	if conv.sending.Peek() != sess.Running {
		conv.sending.Set(sess.Running)
	}
	if conv.draft.Peek() != sess.Draft {
		conv.draft.Set(sess.Draft)
	}
	want := composerAttachmentsFromWorkspace(sessionWorkspaceFor(a).Attachments(conv.session))
	if !slices.Equal(conv.attach.Peek(), want) {
		conv.attach.Set(want)
	}
}

// composerUsage is the context percentage a page shows: the design's
// value for its pages, else Demo's session value.
func composerUsage(page int, sess *Session) int {
	if pct, ok := composerUsageByPage[page]; ok {
		return pct
	}
	if sess != nil && sess.ContextPct > 0 {
		return sess.ContextPct
	}
	return 0
}

// composerField is the draft text area: the system input method composes
// in it, Enter sends, Shift+Enter breaks the line, and while an input
// method composes its keys stay its own (MyGo's TextArea keeps them from
// OnTextKey).
func composerCard(p Colors, children func()) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.Height(composerHeight), s.NoShrink(true),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong), s.Radius(composerRadius),
		s.PaddingTop(12), s.PaddingRight(12), s.PaddingBottom(8), s.PaddingLeft(12), s.Gap(12),
	)).Children(children)
}

func composerTextArea[V ui.StringValue](draft *ui.Signal[string], p Colors, placeholder V, size float32) *ui.TextAreaElement {
	field := ui.TextArea(draft).Placeholder(placeholder)
	field.Label("消息")
	field.Style(s.Of(
		s.Width(s.Fill), s.Height(composerInputH), s.MinHeight(0), s.MinWidth(0), s.NoShrink(true),
		s.Padding(0, 4), s.Radius(0), s.Overflow(s.Clip),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
		s.Font(kitFontSans), s.FontSize(size), s.LineHeight(1.5), s.TextColor(p.Ink),
		s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
	))
	return field
}

func composerField(a *App, conv *composerConv, light bool, placeholder string) {
	field := composerTextArea(conv.draft, palette(light), placeholder, kitFont(kitSizeBody))
	field.OnChange(func() {
		a.Demo().SetDraft(conv.session, conv.draft.Peek())
	})
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter || (k.Mods != 0 && k.Mods != ui.Cmd) {
			return false
		}
		if composerSubmit(a, conv, k.Text()) {
			k.SetText("")
		}
		return true
	})
	field.Focus()
	conv.field = field.Element
}

// focusDraft gives the keyboard focus back to the mounted draft field,
// so typing goes on after a button or menu action.
func (conv *composerConv) focusDraft() {
	if conv.field.Valid() {
		conv.field.Focus()
	}
}

// composerBar is the card's bottom row: the paperclip on the left, and
// the model, effort, usage ring and send or stop button on the right.
func composerBar(a *App, conv *composerConv, page int, light bool, model, effort *ui.Memo[string], modelDisabled *ui.Memo[bool], usage *ui.Memo[int]) {
	size := ui.Current().Size()
	mode := func() int {
		w := size.Get().Width
		switch {
		case w > 600:
			return 0
		case w > 430:
			return 1
		case w > 360:
			return 2
		default:
			return 3
		}
	}
	ui.DynamicOn(mode, func(m int) {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Height(composerBarH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))).Children(func() {
				composerAttachButton(light, conv)
				delegateComposerButton(a, conv, page, light)
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Grow(1), s.MinWidth(0), s.Justify(s.End),
			)).Children(func() {
				ui.Show(func() bool { return modelDisabled.Get() }, func() {
					ui.Text("模型已停用").Style(s.Of(
						s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(light, kitToneWarn)),
						s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
					))
				})
				if m == 0 {
					composerSelectPill(light, a, conv, "模型", model, true, func() []string {
						return a.Demo().ModelCatalog()
					}, func(name string) {
						composerSetField(a, conv, true, name)
						conv.focusDraft()
					}, false, 150)
					composerSelectPill(light, a, conv, "推理档位", effort, false, func() []string {
						return composerEfforts
					}, func(name string) {
						composerSetField(a, conv, false, name)
						conv.focusDraft()
					}, false, 150)
					composerContextRing(light, usage)
				} else if m == 1 {
					ui.Show(func() bool { return !modelDisabled.Get() }, func() {
						composerSelectPill(light, a, conv, "模型", model, true, func() []string {
							return a.Demo().ModelCatalog()
						}, func(name string) {
							composerSetField(a, conv, true, name)
							conv.focusDraft()
						}, true, 108)
					}, func() {
						composerSelectPill(light, a, conv, "模型", model, true, func() []string {
							return a.Demo().ModelCatalog()
						}, func(name string) {
							composerSetField(a, conv, true, name)
							conv.focusDraft()
						}, true, 72)
					})
				} else if m == 2 {
					ui.Show(func() bool { return !modelDisabled.Get() }, func() {
						composerSelectPill(light, a, conv, "模型", model, true, func() []string {
							return a.Demo().ModelCatalog()
						}, func(name string) {
							composerSetField(a, conv, true, name)
							conv.focusDraft()
						}, true, 100)
					}, func() {})
				}
				composerSendButton(a, conv, light)
			})
		})
	})
}

// composerAttachButton is the 36×36 paperclip button: it opens the menu of
// synthetic local files, each a checkable attachment.
func composerAttachButton(light bool, conv *composerConv) {
	p := palette(light)
	ui.Box().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Muted),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label("添加附件").Tooltip("添加本地模拟附件").
		PopoverMenuButton(func(m *ui.Menu) {
			for _, at := range composerSamples {
				at := at
				attached := conv.hasAttachment(at.Name)
				m.Item(at.Name).Subtitle(at.Meta).Checked(attached).OnClick(func() {
					conv.toggleAttachment(at)
					conv.focusDraft()
				})
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Offset: 6}}).Children(func() {
		icon("paperclip", 15, p.Muted)
	})
}

// composerSelectPill is one dropdown pill of the bar: the current value
// and a chevron, opening a menu of options with the current one checked.
// A disabled model keeps its name and shows an explicit note; every menu
// offers "恢复继承" to clear only this session's override.
func composerSelectPill(light bool, a *App, conv *composerConv, label string, value *ui.Memo[string], isModel bool, options func() []string, choose func(string), compact bool, maxText float32) {
	p := palette(light)
	style := s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(28), s.NoShrink(true),
		s.PaddingLeft(8), s.PaddingRight(8), s.Radius(kitRadiusSmall),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Muted),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
		s.Focused(s.Background(p.Active()), s.TextColor(p.Ink)),
	)
	if compact {
		style = s.Of(style, s.MinWidth(0), s.Shrink(1))
	}
	ui.Box().Style(style).Role(ui.RoleButton).Focusable().
		Label(func() string { return label + "：" + value.Get() }).
		PopoverMenuButton(func(m *ui.Menu) {
			names := options()
			current := value.Peek()
			seenCurrent := false
			for _, name := range names {
				name := name
				itemLabel := name
				disabled := false
				if isModel && !a.Demo().ModelAvailable(name) {
					itemLabel = name + "（已停用）"
					disabled = true
				}
				item := m.Item(itemLabel).Checked(current == name)
				if disabled {
					item.Disabled(true)
				} else {
					item.OnClick(func() { choose(name) })
				}
				if current == name {
					seenCurrent = true
				}
			}
			if isModel && current != "" && !seenCurrent {
				m.Item(current + "（已停用）").Checked(true).Disabled(true)
			}
			m.Separator()
			restore := m.Item("恢复继承").Subtitle("清除本会话的模型与推理指定")
			if a.Demo().SessionModelOverridden(conv.session) {
				restore.OnClick(func() {
					_ = a.Demo().InheritSessionModel(conv.session)
					conv.focusDraft()
				})
			} else {
				restore.Disabled(true)
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Offset: 6}}).Children(func() {
		ui.Text(value).Style(s.Of(
			s.FontSize(kitFont(kitSizeCaption)), s.MaxWidth(maxText), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
		icon("chevron-down", 13, p.Muted)
	})
}

// composerSetField sets the session's model (model true) or reasoning
// effort override in the shared model config, so every page of the
// session follows and inherited values stay inherited when restored.
func composerSetField(a *App, conv *composerConv, model bool, name string) {
	if a.Demo().Session(conv.session) == nil {
		return
	}
	if err := a.Demo().SetSessionModelField(conv.session, model, name); err != nil {
		return
	}
}

// composerContextRing is the 16px usage ring and its percentage, from the
// design's .ctx-ring.
func composerContextRing(light bool, usage *ui.Memo[int]) {
	p := palette(light)
	track := p.Veil(0.14)
	if p.IsLight() {
		track = p.Veil(0.16)
	}
	ui.Dynamic(func() {
		u := usage.Get()
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			s.PaddingLeft(6), s.PaddingRight(6), s.NoShrink(true),
		)).Children(func() {
			ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true))).
				Label(fmt.Sprintf("上下文用量 %d%%", u)).
				Draw(func(painter *ui.Painter, r ui.Rect) {
					drawComposerRing(painter, r, u, track, p.Subtle)
				})
			ui.Text(fmt.Sprintf("%d%%", u)).Style(s.Of(
				s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.FontFeatures("tnum"),
			))
		})
	})
}

// drawComposerRing draws the design's ring: a 6-DIP circle at 1.8 DIP
// around the 16px box, the progress arc from the top clockwise.
func drawComposerRing(p *ui.Painter, r ui.Rect, pct int, track, arc s.Color) {
	const (
		stroke float32 = 1.8
		radius float32 = 6
	)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline(ringArc(cx, cy, radius, 0, 2*math.Pi, 40), stroke, track)
	if pct <= 0 {
		return
	}
	if pct > 100 {
		pct = 100
	}
	p.StrokePolyline(ringArc(cx, cy, radius, -math.Pi/2, 2*math.Pi*float64(pct)/100, max(3, pct*36/100)), stroke, arc)
}

// ringArc samples an arc into a polyline for Painter.StrokePolyline, whose
// round caps and joins match the design's stroke-linecap.
func ringArc(cx, cy, radius float32, start, sweep float64, steps int) [][2]float32 {
	pts := make([][2]float32, 0, steps+1)
	for i := 0; i <= steps; i++ {
		a := start + sweep*float64(i)/float64(steps)
		pts = append(pts, [2]float32{
			cx + radius*float32(math.Cos(a)),
			cy + radius*float32(math.Sin(a)),
		})
	}
	return pts
}

// composerSendButton is the 28px round button: an arrow up on the ink
// fill at rest, a square on a 12% wash while Demo's session is running
// (the stop state of the design).
func composerSendButton(a *App, conv *composerConv, light bool) {
	composerPrimary(palette(light), conv.sending.Get, func() bool { return true }, "停止生成", 28, func() {
		if conv.sending.Peek() {
			composerStop(a, conv)
		} else {
			composerSubmit(a, conv, conv.draft.Peek())
		}
		conv.focusDraft()
	})
}

func composerPrimary(p Colors, running, enabled func() bool, stopLabel string, size float32, onClick func()) {
	label := func() string {
		if running() {
			return stopLabel
		}
		return "发送"
	}
	ui.ButtonBase().Style(s.Of(s.Width(size), s.Height(size), s.Radius(999),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Dynamic(func() s.Attr {
			if running() {
				return s.Of(s.Background(p.Veil(0.12)), s.Hover(s.Background(p.Veil(0.18))),
					s.Pressed(s.Background(p.Veil(0.22)), s.Scale(0.96)))
			}
			if !enabled() {
				return s.Background(p.Veil(0.08))
			}
			return s.Of(s.Background(p.Ink), s.Hover(s.Background(p.Ink.Alpha(0.9))),
				s.Pressed(s.Background(p.Ink.Alpha(0.82)), s.Scale(0.96)))
		}),
	)).Label(label).Disabled(func() bool { return !enabled() }).OnClick(onClick).Children(func() {
		ui.Show(running, func() {
			icon("square", 11, p.Ink)
		}, func() {
			ui.Box().Style(s.Width(14), s.Height(14)).Draw(func(draw *ui.Painter, r ui.Rect) {
				ink := p.Subtle
				if enabled() {
					ink = p.Card
				}
				draw.Icon(iconSVG("arrow-up"), r, ink)
			})
		})
	})
}

// composerAttachmentChip is one pending attachment above the card: its
// name, size and a remove button.
func composerAttachmentChip(light bool, at composerAttachment, remove func()) {
	p := palette(light)
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(28),
		s.PaddingLeft(8), s.PaddingRight(4), s.NoShrink(true),
		s.Radius(kitRadiusSmall), s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
	)).Children(func() {
		icon("paperclip", 12, p.Muted)
		ui.Text(at.Name).Style(s.Of(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink)))
		ui.Text(at.Meta).Style(s.Of(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.FontFeatures("tnum")))
		ui.Box().Style(s.Of(
			s.Width(22), s.Height(22), s.Radius(kitRadiusSmall), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
		)).Role(ui.RoleButton).Focusable().Label("移除附件 " + at.Name).OnClick(remove).Children(func() {
			icon("x", 11, p.Subtle)
		})
	})
}

// hasAttachment reports whether the sample named name is attached.
func (conv *composerConv) hasAttachment(name string) bool {
	for _, at := range conv.attach.Peek() {
		if at.Name == name {
			return true
		}
	}
	return false
}

// toggleAttachment adds the sample to the pending attachments, or takes
// it off when it is already there.
func (conv *composerConv) toggleAttachment(at composerAttachment) {
	if conv.app != nil {
		w := sessionWorkspaceFor(conv.app)
		if err := w.ToggleAttachment(conv.session, ChatAttachment{Name: at.Name, Meta: at.Meta}); err != nil {
			return
		}
		next := composerAttachmentsFromWorkspace(w.Attachments(conv.session))
		if !slices.Equal(conv.attach.Peek(), next) {
			conv.attach.Set(next)
		}
		return
	}
	conv.attach.Update(func(list []composerAttachment) []composerAttachment {
		out := make([]composerAttachment, 0, len(list)+1)
		removed := false
		for _, have := range list {
			if have.Name == at.Name {
				removed = true
				continue
			}
			out = append(out, have)
		}
		if !removed {
			out = append(out, at)
		}
		return out
	})
}

// composerSubmit sends the draft through the shared simulated connection
// (#138): while offline or after a failed reconnect nothing is sent and
// the draft and attachments stay put, while a pending request id is kept
// so a resend after reconnecting in the same request dedupes. Online it
// appends the user message once per request id and starts the local
// streaming reply. It reports whether the message was sent.
func composerSubmit(a *App, conv *composerConv, text string) bool {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return false
	}
	if cfg, _ := a.Demo().ResolveSessionModel(conv.session); cfg.Model != "" && !a.Demo().ModelAvailable(cfg.Model) {
		return false
	}
	ws := sessionWorkspaceFor(a)
	d := a.Demo()
	sess := d.Session(conv.session)
	if sess == nil {
		return false
	}
	if conv.sending.Peek() || sess.Running {
		return false
	}
	attached := ws.Attachments(conv.session)
	names := make([]string, len(attached))
	for i, at := range attached {
		names[i] = at.Name
	}
	conn := connectionStoreFor(a)
	sig := connectionSendSignature(conv.session, raw, names)
	req := conn.RequestForDraft(conv.session, sig)
	if conn.Offline() {
		// Keep the draft and attachments; remember the request id so the
		// same resend after reconnecting is deduped.
		conn.Touch()
		return false
	}
	fullText := raw
	if len(names) > 0 {
		fullText += "\n附件：" + strings.Join(names, "、")
	}
	if req.UserMsgID != "" && connectionFindMessage(sess, req.UserMsgID) == nil {
		// The old delivered message no longer exists (for example reset);
		// allow this request to deliver again exactly once.
		req.UserMsgID = ""
		req.ReplyID = ""
		req.Status = connectionReqPending
	}
	if req.UserMsgID == "" {
		if !d.SetDraft(conv.session, fullText) || !d.SendDraft(conv.session) {
			return false
		}
		if s := d.Session(conv.session); s != nil && len(s.Messages) > 0 {
			last := s.Messages[len(s.Messages)-1]
			if len(attached) > 0 {
				last.Attachments = chatMessageAttachmentsFromChat(attached)
				d.Touch()
			}
			conn.connectionRecordUserMessage(req, last.ID)
		}
	} else {
		// Same request already delivered a user message: never append a
		// duplicate. Clear the matching draft/attachments like a successful send.
		if cur := d.Draft(conv.session); cur == fullText || strings.TrimSpace(cur) == raw {
			_ = d.SetDraft(conv.session, "")
		}
	}
	conv.draft.Set("")
	_ = ws.ClearAttachments(conv.session)
	conv.attach.Set(nil)
	query := raw
	if req.ReplyID == "" || connectionFindMessage(d.Session(conv.session), req.ReplyID) == nil {
		citations := RecallMemories(memoryStoreFor(a), d, conv.session, query, 2)
		msg := d.StartMockReply(conv.session)
		if msg == nil {
			conn.Touch()
			return true
		}
		if src := composerReplySource(d.Session(conv.session), msg); src != nil {
			msg.ReplyTo = src.ID
		}
		conn.connectionRecordReply(req, msg.ID)
		// #143：消息只使用合成用量；同一发送请求（含断线重发）只计一次。
		d.SimulateChatUsage(conv.session, "chat:"+req.ID)
		if len(citations) > 0 {
			msg.Citations = append([]MemoryCitation(nil), citations...)
			d.Touch()
		}
		if reply := composerCitationReply(citations); reply != "" {
			conv.startReplyTextRequestFor(a, reply, req.ID, msg.ID)
		} else {
			conv.startSceneReplyFor(a, query, names, req.ID, msg.ID)
		}
	} else {
		// An earlier reply for this request exists (streaming or interrupted):
		// do not create a second one on duplicate send.
		conn.Touch()
	}
	return true
}

// composerCitationReply 返回带引用记忆的模拟回复正文；没有引用时返回空串，
// 沿用原来的通用模拟回复。
func composerCitationReply(citations []MemoryCitation) string {
	if len(citations) == 0 {
		return ""
	}
	parts := make([]string, 0, len(citations))
	for _, c := range citations {
		parts = append(parts, fmt.Sprintf("《%s》v%d", c.Title, c.Version))
	}
	return "本地模拟回复：按已确认记忆参考了 " + strings.Join(parts, "、") +
		"。未确认的候选记忆不参与引用，也不会连接真实模型或真实会话。"
}

// composerOfflineFor returns the shared simulated connection signal; every
// chat page and session follows the same workstation state (#138).
func composerOfflineFor(a *App, page int) *ui.Signal[bool] {
	_ = page
	return connectionStoreFor(a).OfflineSignal()
}

// composerSetOffline simulates the shared workstation going offline or
// being forced back online. It drives the same state as the global toggle.
func composerSetOffline(a *App, offline bool) {
	c := connectionStoreFor(a)
	if offline {
		c.SimulateOffline()
	} else {
		c.ForceOnline()
	}
}

// composerOffline reports whether the shared composer connection is offline
// (offline or failed reconnect).
func composerOffline(a *App) bool {
	return connectionStoreFor(a).Offline()
}

// composerStop stops the simulated reply: the timer is cancelled and
// Demo marks the streaming message Stopped and the session not Running.
func composerStop(a *App, conv *composerConv) {
	requestID := ""
	targetID := ""
	if conv.stream != nil {
		requestID = conv.stream.requestID
		targetID = conv.stream.targetID
	}
	conv.cancelStream()
	if targetID != "" {
		a.Demo().StopGenerationFor(conv.session, targetID)
	} else {
		a.Demo().StopGeneration(conv.session)
	}
	if requestID != "" {
		connectionStoreFor(a).CompleteRequest(requestID)
	}
}

// composerRetry starts another simulated reply for the conversation; an
// offline connection keeps it from sending, as it does for the composer.
func composerRetry(a *App, conv *composerConv) {
	composerRetryMessage(a, conv, nil)
}

// composerRetryMessage retries the reply action under a specific turn. It
// binds only to the interrupted request of that reply (so an old message's
// retry button never consumes another interrupted request), preserves the
// original author and memory citations, and cleans the request on success.
func composerRetryMessage(a *App, conv *composerConv, target *Message) {
	if conv.sending.Peek() || composerOffline(a) {
		return
	}
	sess := a.Demo().Session(conv.session)
	if sess == nil || sess.Running {
		return
	}
	if target != nil && !chatMessageCanRetry(a, conv.session, target) {
		return
	}
	conv.cancelStream()
	conn := connectionStoreFor(a)
	var interrupted *connectionRequest
	if target != nil {
		interrupted = conn.InterruptedRequestForReply(conv.session, target.ID)
	} else {
		interrupted = conn.InterruptedRequestForSession(conv.session)
	}
	msg := a.Demo().StartMockReply(conv.session)
	if msg == nil {
		return
	}
	citationsChanged := false
	if target != nil {
		if target.Author != "" && msg.Author != target.Author {
			msg.Author = target.Author
			citationsChanged = true
		}
		if len(target.Citations) > 0 {
			msg.Citations = append([]MemoryCitation(nil), target.Citations...)
			citationsChanged = true
		}
		if target.ReplyTo != "" {
			msg.ReplyTo = target.ReplyTo
		} else if src := composerReplySource(sess, target); src != nil {
			msg.ReplyTo = src.ID
		}
	} else if src := composerReplySource(sess, msg); src != nil {
		msg.ReplyTo = src.ID
	}
	if citationsChanged {
		a.Demo().Touch()
	}
	replyText := composerCitationReply(msg.Citations)
	ctxReply := target
	if ctxReply == nil {
		ctxReply = msg
	}
	query, atts := composerQueryContext(sess, ctxReply)
	if interrupted != nil {
		conn.connectionBindRetry(interrupted, msg.ID)
		// #143：断线中断后的重试沿用同一请求编号，重启和重复重试不重复计费。
		a.Demo().SimulateChatUsage(conv.session, "chat:"+interrupted.ID)
		if replyText != "" {
			conv.startReplyTextRequestFor(a, replyText, interrupted.ID, msg.ID)
		} else {
			conv.startSceneReplyFor(a, query, atts, interrupted.ID, msg.ID)
		}
		return
	}
	if replyText != "" {
		conv.startReplyTextFor(a, replyText, msg.ID)
	} else {
		conv.startSceneReplyFor(a, query, atts, "", msg.ID)
	}
}

// startReply schedules the chunks of the next canned reply.
func (conv *composerConv) startReply(a *App) {
	query, atts := composerQueryContext(a.Demo().Session(conv.session), nil)
	conv.startSceneReply(a, query, atts, "")
}

func (conv *composerConv) startReplyRequest(a *App, requestID string) {
	query, atts := composerQueryContext(a.Demo().Session(conv.session), nil)
	conv.startSceneReply(a, query, atts, requestID)
}

// startReplyText schedules a reply with a specific local text (for citations).
func (conv *composerConv) startReplyText(a *App, text string) {
	conv.replies++
	conv.startStream(a, text, "")
}

func (conv *composerConv) startReplyTextFor(a *App, text, targetID string) {
	conv.replies++
	conv.startStreamFor(a, text, "", targetID)
}

func (conv *composerConv) startReplyTextRequest(a *App, text, requestID string) {
	conv.replies++
	conv.startStream(a, text, requestID)
}

func (conv *composerConv) startReplyTextRequestFor(a *App, text, requestID, targetID string) {
	conv.replies++
	conv.startStreamFor(a, text, requestID, targetID)
}

func (conv *composerConv) startStream(a *App, text, requestID string) {
	conv.startStreamFor(a, text, requestID, "")
}

func (conv *composerConv) startStreamFor(a *App, text, requestID, targetID string) {
	st := &composerStream{full: []rune(text), requestID: requestID, targetID: targetID}
	conv.stream = st
	conv.schedule(a, st)
}

// schedule appends one chunk after composerChunkSize, then schedules the
// next, until the reply is whole or the pointer has moved on.
func (conv *composerConv) schedule(a *App, st *composerStream) {
	if st.done || conv.stream != st {
		return
	}
	if conv.ctx == nil {
		// No window context (a detached test): finish at once.
		rest := string(st.full[st.shown:])
		st.shown = len(st.full)
		if rest != "" {
			a.Demo().AppendMockReplyChunkFor(conv.session, st.targetID, rest)
		}
		a.Demo().FinishMockReplyFor(conv.session, st.targetID)
		st.done = true
		conv.stream = nil
		if st.requestID != "" {
			connectionStoreFor(a).CompleteRequest(st.requestID)
		}
		return
	}
	st.cancel = conv.ctx.After(composerChunkSize, func() {
		if st.done || conv.stream != st {
			return
		}
		n := 2 + (st.shown*5+1)%4
		// 长回复按约 20 步均分输出，避免长消息在演示中拖太久，同时保留
		// 停下来的中途状态与流式观感。
		if step := (len(st.full) + 19) / 20; step > n {
			n = step
		}
		if st.shown+n > len(st.full) {
			n = len(st.full) - st.shown
		}
		if n > 0 {
			a.Demo().AppendMockReplyChunkFor(conv.session, st.targetID, string(st.full[st.shown:st.shown+n]))
			st.shown += n
		}
		if st.shown >= len(st.full) {
			a.Demo().FinishMockReplyFor(conv.session, st.targetID)
			st.done = true
			conv.stream = nil
			if st.requestID != "" {
				connectionStoreFor(a).CompleteRequest(st.requestID)
			}
			return
		}
		conv.schedule(a, st)
	})
}

// cancelStream stops the chunk timer; the Demo message keeps what was
// already appended.
func (conv *composerConv) cancelStream() {
	st := conv.stream
	if st == nil {
		return
	}
	conv.stream = nil
	st.done = true
	if st.cancel != nil {
		st.cancel()
		st.cancel = nil
	}
}

// chatTurns draws the locally sent turns of the page's conversation at
// the end of its scroll column: the user's messages (Origin user) and
// the simulated replies (Origin mock), streaming or settled. Pages draw
// their seed messages above it and call chatTurns last.
func chatTurns(a *App) {
	page := a.page.Peek()
	light := page == 1
	conv := composerConvFor(a, page)
	// The snapshot changes when a local turn changes, and not when the
	// draft does: typing bumps Demo's version on every keystroke.
	snapshot := func() string {
		a.DemoVersion().Get()
		focus := memoryFocusSignal(a).Get()
		st := chatMemoryStateFor(a)
		seq := uint64(0)
		if st.revealSeq != nil {
			seq = st.revealSeq.Get()
		}
		sess := a.Demo().Session(conv.session)
		if sess == nil {
			return ""
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("focus=%s|seq=%d\n", focus, seq))
		for _, m := range sess.Messages {
			if m.Origin != OriginUser && m.Origin != OriginMock {
				continue
			}
			fmt.Fprintf(&b, "%s|%s|%t|%t|%t|%t|%s|%s|%d\n", m.ID, m.Origin, m.FromUser, m.Streaming, m.Stopped, m.Interrupted, m.Author, m.Time, len(m.Citations))
			b.WriteString(chatMessageDisplayMarkdown(m))
			b.WriteByte('\n')
			for _, at := range chatMessageAttachments(m) {
				fmt.Fprintf(&b, "att:%s|%s\n", at.Name, at.Meta)
			}
			for _, c := range m.Citations {
				fmt.Fprintf(&b, "cite:%s|%d|%s\n", c.MemoryID, c.Version, c.Title)
			}
		}
		return b.String()
	}
	ui.DynamicOn(snapshot, func(string) {
		sess := a.Demo().Session(conv.session)
		if sess == nil {
			return
		}
		focus := memoryFocusSignal(a).Peek()
		for _, m := range sess.Messages {
			if m.Origin != OriginUser && m.Origin != OriginMock {
				continue
			}
			chatMessageItem(a, conv, light, m, focus == m.ID)
		}
		chatUsageCompactionNotice(a, light, conv.session, composerUsage(page, sess))
	})
}

// composerMessageText joins the prose blocks of a message; the other
// block kinds belong to the pages' seed messages.
func composerMessageText(m *Message) string {
	if m == nil {
		return ""
	}
	var parts []string
	for _, b := range m.Blocks {
		if b.Kind == BlockProse && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// composerAuthorAvatar follows the session owner's configured avatar so
// local replies of dynamic project Bots keep their identity (#133).
func composerAuthorAvatar(a *App, sessionID string, m *Message, size float32) {
	if m != nil && m.Author == "Mio" {
		avatar(true, size)
		return
	}
	if d := a.Demo(); d != nil {
		if s := d.Session(sessionID); s != nil {
			if c := d.Contact(s.ContactID); c != nil && c.Kind == ContactKindMio {
				avatar(true, size)
				return
			}
			if c := d.Contact(s.ContactID); c != nil && c.Avatar != "" {
				p12Avatar(c.Avatar, size)
				return
			}
		}
	}
	avatar(false, size)
}
