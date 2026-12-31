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
	usage := composerUsage(page, sess)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.PaddingLeft(composerGutter), s.PaddingRight(composerGutter), s.PaddingBottom(composerBottom),
		s.Gap(8),
	)).Children(func() {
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
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.MinHeight(composerHeight), s.NoShrink(true),
				s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong), s.Radius(composerRadius),
				s.PaddingTop(12), s.PaddingRight(12), s.PaddingBottom(8), s.PaddingLeft(12), s.Gap(12),
			)).Children(func() {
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
func composerField(a *App, conv *composerConv, light bool, placeholder string) {
	p := palette(light)
	field := ui.TextArea(conv.draft).Placeholder(placeholder)
	field.Label("消息")
	field.Style(s.Of(
		s.Width(s.Fill), s.Height(composerInputH), s.MinHeight(0), s.MinWidth(0), s.NoShrink(true),
		s.Padding(0, 4), s.Radius(0), s.Overflow(s.Clip),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
		s.Font(kitFontSans), s.FontSize(kitSizeBody), s.LineHeight(1.5), s.TextColor(p.Ink),
		s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
	))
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

// composerCompactBar 报告输入器是否用两行布局：390×480 及更窄窗口把
// 左侧附件/交办与右侧模型/档位/用量/发送分成两行，避免挤出卡片。
func composerCompactBar(windowW float32) bool {
	return windowW > 0 && windowW <= 480
}

// composerTinyBar 报告更窄窗口（例如 125% 缩放后的 312 宽）：隐藏上下文
// 百分比文字、缩短停用提示，保留完整无障碍名称与全部操作。
func composerTinyBar(windowW float32) bool {
	return windowW > 0 && windowW <= 360
}

// composerModelMaxText 按窗口宽度估算输入器可用宽度并给出模型名的最大
// 文本宽度。下游卡片固定 680、主卡最小 560；这里按最窄情形预留，确保
// 561 边界和桌面主卡 560 时模型、档位、用量与发送都在卡片内。
func composerModelMaxText(windowW float32, disabled bool) float32 {
	if windowW <= 0 {
		return 150
	}
	inner := float32(656)
	switch {
	case windowW <= 768:
		inner = windowW - 80
		if inner < 120 {
			inner = 120
		}
	case windowW < 1300:
		inner = 480
	}
	left := float32(36 + 4 + 28)
	if windowW > 560 {
		left = 36 + 4 + 82
	}
	right := float32(16) // 行内间距
	if disabled {
		if composerTinyBar(windowW) {
			right += 24
		} else {
			right += 60
		}
	}
	right += 60 // 推理档位最长值
	if composerTinyBar(windowW) {
		right += 20 // 只留圆环
	} else {
		right += 51
	}
	right += 28 // 发送/停止
	avail := inner - right
	if !composerCompactBar(windowW) {
		avail -= left + 8
	}
	maxText := avail - 37
	if maxText < 24 {
		maxText = 24
	}
	if maxText > 150 {
		maxText = 150
	}
	return maxText
}

// composerBar is the card's bottom row: the paperclip on the left, and
// the model, effort, usage ring and send or stop button on the right.
func composerBar(a *App, conv *composerConv, page int, light bool, model, effort *ui.Memo[string], modelDisabled *ui.Memo[bool], usage int) {
	win := ui.Current().Size()
	modelMax := func() float32 {
		return composerModelMaxText(win.Get().Width, modelDisabled.Get())
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MinHeight(composerBarH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(8), s.Wrap(func() bool { return composerCompactBar(win.Get().Width) }),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
		)).Children(func() {
			composerAttachButton(light, conv)
			delegateComposerButton(a, conv, page, light)
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Justify(s.End),
			s.When(func() bool { return composerCompactBar(win.Get().Width) }, s.AlignSelf(s.End)),
		)).Children(func() {
			ui.Show(func() bool { return modelDisabled.Get() }, func() {
				ui.Text(func() string {
					if composerTinyBar(win.Get().Width) {
						return "停用"
					}
					return "模型已停用"
				}).Style(s.Of(
					s.FontSize(kitSizeCaption), s.TextColor(kitToneText(light, kitToneWarn)), s.NoWrap(true),
				))
			})
			composerSelectPill(light, a, conv, "模型", model, true, modelMax, func() []string {
				return a.Demo().ModelCatalog()
			}, func(name string) {
				composerSetField(a, conv, true, name)
				conv.focusDraft()
			})
			composerSelectPill(light, a, conv, "推理档位", effort, false, func() float32 { return 150 }, func() []string {
				return composerEfforts
			}, func(name string) {
				composerSetField(a, conv, false, name)
				conv.focusDraft()
			})
			composerContextRing(light, usage, func() bool { return composerTinyBar(win.Get().Width) })
			composerSendButton(a, conv, light)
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
func composerSelectPill(light bool, a *App, conv *composerConv, label string, value *ui.Memo[string], isModel bool, maxText func() float32, options func() []string, choose func(string)) {
	p := palette(light)
	ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(28), s.NoShrink(true),
		s.PaddingLeft(8), s.PaddingRight(8), s.Radius(kitRadiusSmall),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Muted),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
		s.Focused(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().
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
			s.FontSize(kitSizeCaption), s.MaxWidth(maxText), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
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
func composerContextRing(light bool, usage int, compact func() bool) {
	p := palette(light)
	track := p.Veil(0.14)
	if light {
		track = p.Veil(0.16)
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.PaddingLeft(func() float32 {
			if compact() {
				return 0
			}
			return 6
		}), s.PaddingRight(func() float32 {
			if compact() {
				return 0
			}
			return 6
		}), s.NoShrink(true),
	)).Children(func() {
		ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true))).
			Label(fmt.Sprintf("上下文用量 %d%%", usage)).
			Draw(func(painter *ui.Painter, r ui.Rect) {
				drawComposerRing(painter, r, usage, track, p.Subtle)
			})
		ui.Show(func() bool { return !compact() }, func() {
			ui.Text(fmt.Sprintf("%d%%", usage)).Style(s.Of(
				s.FontSize(kitSizeCaption), s.TextColor(p.Subtle), s.FontFeatures("tnum"),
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
	p := palette(light)
	ui.Box().Style(s.Dynamic(func() s.Attr {
		if conv.sending.Get() {
			return s.Of(
				s.Width(28), s.Height(28), s.Radius(999), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Background(p.Veil(0.12)),
				s.Hover(s.Background(p.Veil(0.18))),
				s.Pressed(s.Background(p.Veil(0.22)), s.Scale(0.96)),
			)
		}
		return s.Of(
			s.Width(28), s.Height(28), s.Radius(999), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), kitButtonMotion,
			s.Background(p.Ink),
			s.Hover(s.Background(p.Ink.Alpha(0.9))),
			s.Pressed(s.Background(p.Ink.Alpha(0.82)), s.Scale(0.96)),
		)
	})).Role(ui.RoleButton).Focusable().
		Label(func() string {
			if conv.sending.Get() {
				return "停止生成"
			}
			return "发送"
		}).OnClick(func() {
		if conv.sending.Peek() {
			composerStop(a, conv)
		} else {
			composerSubmit(a, conv, conv.draft.Peek())
		}
		conv.focusDraft()
	}).Children(func() {
		ui.Show(func() bool { return conv.sending.Get() }, func() {
			icon("square", 11, p.Ink)
		}, func() {
			icon("arrow-up", 14, p.Card)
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
		ui.Text(at.Name).Style(s.Of(s.FontSize(kitSizeCaption), s.TextColor(p.Ink)))
		ui.Text(at.Meta).Style(s.Of(s.FontSize(kitSizeCaption), s.TextColor(p.Subtle), s.FontFeatures("tnum")))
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
			conn.connectionRecordUserMessage(req, s.Messages[len(s.Messages)-1].ID)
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
		conn.connectionRecordReply(req, msg.ID)
		// #143：消息只使用合成用量；同一发送请求（含断线重发）只计一次。
		d.SimulateChatUsage(conv.session, "chat:"+req.ID)
		if len(citations) > 0 {
			msg.Citations = append([]MemoryCitation(nil), citations...)
			d.Touch()
		}
		if reply := composerCitationReply(citations); reply != "" {
			conv.startReplyTextRequest(a, reply, req.ID)
		} else {
			conv.startReplyRequest(a, req.ID)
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
	if conv.stream != nil {
		requestID = conv.stream.requestID
	}
	conv.cancelStream()
	a.Demo().StopGeneration(conv.session)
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
	}
	if citationsChanged {
		a.Demo().Touch()
	}
	replyText := composerCitationReply(msg.Citations)
	if interrupted != nil {
		conn.connectionBindRetry(interrupted, msg.ID)
		// #143：断线中断后的重试沿用同一请求编号，重启和重复重试不重复计费。
		a.Demo().SimulateChatUsage(conv.session, "chat:"+interrupted.ID)
		if replyText != "" {
			conv.startReplyTextRequest(a, replyText, interrupted.ID)
		} else {
			conv.startReplyRequest(a, interrupted.ID)
		}
		return
	}
	if replyText != "" {
		conv.startReplyText(a, replyText)
	} else {
		conv.startReply(a)
	}
}

// startReply schedules the chunks of the next canned reply.
func (conv *composerConv) startReply(a *App) {
	conv.startReplyRequest(a, "")
}

func (conv *composerConv) startReplyRequest(a *App, requestID string) {
	conv.replies++
	conv.startStream(a, composerReply(conv.replies), requestID)
}

// startReplyText schedules a reply with a specific local text (for citations).
func (conv *composerConv) startReplyText(a *App, text string) {
	conv.replies++
	conv.startStream(a, text, "")
}

func (conv *composerConv) startReplyTextRequest(a *App, text, requestID string) {
	conv.replies++
	conv.startStream(a, text, requestID)
}

func (conv *composerConv) startStream(a *App, text, requestID string) {
	st := &composerStream{full: []rune(text), requestID: requestID}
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
			a.Demo().AppendMockReplyChunk(conv.session, rest)
		}
		a.Demo().FinishMockReply(conv.session)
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
		if st.shown+n > len(st.full) {
			n = len(st.full) - st.shown
		}
		if n > 0 {
			a.Demo().AppendMockReplyChunk(conv.session, string(st.full[st.shown:st.shown+n]))
			st.shown += n
		}
		if st.shown >= len(st.full) {
			a.Demo().FinishMockReply(conv.session)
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

// composerReply is the canned text of the n-th simulated reply. The
// replies say plainly that they are local demo text.
func composerReply(n int) string {
	replies := [...]string{
		"这是本地模拟的流式回复：界面只演示本机交互，不会连接真实模型，也不会改动真实会话、文件或服务。",
		"已收到。可以试试停止生成、切换模型或推理档位，或者点回形针添加一份本地模拟附件。",
		"本地演示完成：草稿和消息只保存在前端演示状态里，右侧面板和页面正文由对应页面提供。",
	}
	if n < 1 {
		n = 1
	}
	return replies[(n-1)%len(replies)]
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
			b.WriteString(composerMessageText(m))
			b.WriteByte('\n')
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
			composerTurn(a, conv, light, m, focus == m.ID)
		}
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

// composerTurn draws one locally sent turn: the user's message in the
// right-aligned elevated bubble, a mock reply as its author's message
// with the avatar, the streaming text and the copy and retry actions.
func composerTurn(a *App, conv *composerConv, light bool, m *Message, focused bool) {
	p := palette(light)
	text := composerMessageText(m)
	if m.FromUser || m.Origin == OriginUser {
		reveal := memoryRevealPending(a, m.ID)
		row := ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6), s.Align(s.End))).Children(func() {
			ui.Text(text).Selectable().Style(s.Of(
				s.MaxWidth(composerBubbleMax), s.Background(p.Elevated), s.Padding(10, 14), s.Radius(12),
				s.FontSize(kitSizeBody), s.LineHeight(1.55), s.TextColor(p.Ink),
			))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				if focused {
					memorySourceBadge(light)
				}
				if conv.session == SessionMioMain {
					chatMemoryActionButton(a, light, m, conv.session)
				}
			})
		})
		if reveal {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		}
		return
	}
	reveal := memoryRevealPending(a, m.ID)
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			composerAuthorAvatar(a, conv.session, m, 24)
			ui.Text(m.Author).Style(s.Of(s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.TextColor(p.Ink)))
			ui.Text(m.Time).Style(s.Of(s.FontSize(kitSizeCaption), s.TextColor(p.Subtle), s.FontFeatures("tnum")))
			if focused {
				memorySourceBadge(light)
			}
		})
		ui.Column().Style(s.Of(s.PaddingLeft(32), s.Gap(10))).Children(func() {
			switch {
			case m.Streaming && text == "":
				ui.Text("正在生成…").Style(s.Of(s.FontSize(kitSizeBody), s.LineHeight(1.65), s.TextColor(p.Subtle)))
			case m.Streaming:
				ui.Text(text + " ▍").Selectable().Style(s.Of(
					s.FontSize(kitSizeBody), s.LineHeight(1.65), s.TextColor(p.Ink),
				))
			default:
				ui.Text(text).Selectable().Style(s.Of(
					s.FontSize(kitSizeBody), s.LineHeight(1.65), s.TextColor(p.Ink),
				))
				if m.Interrupted {
					ui.Text("连接中断，已保留已输出内容").Style(s.Of(s.FontSize(kitSizeCaption), s.TextColor(p.Subtle)))
				} else if m.Stopped {
					ui.Text("已停止生成").Style(s.Of(s.FontSize(kitSizeCaption), s.TextColor(p.Subtle)))
				}
			}
			if len(m.Citations) > 0 {
				renderMemoryCitations(a, light, m.Citations)
			}
			if !m.Streaming {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					composerActionButton(light, "复制", "copy", func() {
						if conv.ctx != nil {
							conv.ctx.WriteClipboard(text)
						}
						conv.focusDraft()
					})
					composerActionButton(light, "重试", "rotate-ccw", func() {
						composerRetryMessage(a, conv, m)
						conv.focusDraft()
					})
					if conv.session == SessionMioMain {
						chatMemoryActionButton(a, light, m, conv.session)
					}
				})
			}
		})
	})
	if reveal {
		col.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
	}
}

// composerActionButton is a 26px quiet action under a local reply.
func composerActionButton(light bool, label, iconName string, onClick func()) {
	p := palette(light)
	ui.Box().Style(s.Of(
		s.Width(26), s.Height(26), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Subtle),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		icon(iconName, 14, p.Subtle)
	})
}
