package main

// 第 18 页「移动端 390px 套页 · 对话、抽屉与折叠看板」（#82）。
//
// 定稿：design/mio-ui v12 的 18-mobile-responsive-kit/18-Mobile-Responsive-Kit.html
// 与参考实图 18.webp（1440×900，深色）。本页不套 #61 外壳，自行画整个窗口：
//
//   - 顶部 44px 说明栏：手机图标、标题、副标题与「390 × 796」标签；
//   - 宽窗口（> 768px）：三幅 390×796 手机并排对照，分别是对话与工具流、
//     会话抽屉（84% · 328px）和任务详情（72px 渐隐折叠），间距 36px。窗口
//     比 1290×866 更小时整体等比缩放居中，不横向溢出；
//   - 窄窗口（<= 768px）：只显示一幅 390×796 手机，顶部三段切换「对话 /
//     抽屉 / 详情」，三个状态都能到达；手机内部按钮也能切换：对话左上菜单
//     打开抽屉，右上按钮进入任务详情，详情左上返回对话，抽屉遮罩 / Esc 关闭；
//   - 交互：模拟审批走 #60 共享的 hot-update-14（批准热更新调
//     Demo.ResolveApproval，与 03/14 页同步；「稍后」只记本页状态）；任务
//     详情读共享任务 #12，退回修改 / 验收结案 / 返回看板都写回 Demo；说明可
//     折叠展开；抽屉搜索只过滤本地演示行；发送消息只追加本页的合成气泡。
//
// 全部为 MyGo 原生 UI，无 WebView、无 Web 资源、无真实数据读写；重启后只
// 保留演示默认值。

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(18, "移动端 390px 套页 · 对话、抽屉与折叠看板", p18Draw)
}

const (
	// p18NarrowMax 是单幅 390px 布局的窗口宽度上限，与 #61 外壳的窄窗口一致。
	p18NarrowMax = 768
	// p18PhoneW / p18PhoneH 是定稿手机的尺寸 390×796。
	p18PhoneW = float32(390)
	p18PhoneH = float32(796)
	// p18DrawerW 是手机内会话抽屉的宽度：390 的 84% ≈ 328（上限 360）。
	p18DrawerW = float32(328)
	// p18PhoneGap 是三幅手机的横向间距、p18PhoneLabelH 是上方标签行高。
	p18PhoneGap    = float32(36)
	p18PhoneLabelH = float32(18)
	// p18WideRowW / p18WideRowH 是三幅手机加标签的整体尺寸 1242×822。
	p18WideRowW = 3*p18PhoneW + 2*p18PhoneGap
	p18WideRowH = p18PhoneLabelH + 8 + p18PhoneH

	// p18ApprovalID 与共享演示审批 hot-update-14 同名（#60）。
	p18ApprovalID = "hot-update-14"
	// p18TaskID 与共享演示任务 #12 同名（#60）。
	p18TaskID = "#12"

	// p18NarrowControlsH 是窄窗口三段切换行的高度。
	p18NarrowControlsH = float32(40)

	// 三种手机状态。
	p18ModeChat = iota
	p18ModeDrawer
	p18ModeDetail
)

// p18Slot 是一幅手机的本地状态。宽屏三幅与窄屏一幅各自保存，切页后保留。
type p18Slot struct {
	mode     *ui.Signal[int]    // p18ModeChat / p18ModeDrawer / p18ModeDetail
	expanded *ui.Signal[bool]   // 验收说明是否展开（去掉 72px 渐隐）
	moreOpen *ui.Signal[bool]   // 详情右上「更多」菜单
	query    *ui.Signal[string] // 抽屉搜索框
	draft    *ui.Signal[string] // 对话输入草稿
}

func newP18Slot(mode int) *p18Slot {
	return &p18Slot{
		mode:     ui.NewSignal(mode),
		expanded: ui.NewSignal(false),
		moreOpen: ui.NewSignal(false),
		query:    ui.NewSignal(""),
		draft:    ui.NewSignal(""),
	}
}

// p18State 是本页状态，挂在 App.Local("page18") 上。草稿、抽屉搜索、说明
// 展开与更多菜单由宽屏样例和窄窗共用，缩放或切换宽度时不丢失；选中会话与
// 任务来自共享 Demo，不保存在本页私有状态中。
type p18State struct {
	wide   [3]*p18Slot
	narrow *p18Slot
}

func newP18State(draft string) *p18State {
	narrow := newP18Slot(p18ModeChat)
	narrow.draft = ui.NewSignal(draft)
	wide := [3]*p18Slot{newP18Slot(p18ModeChat), newP18Slot(p18ModeDrawer), newP18Slot(p18ModeDetail)}
	// 宽屏对话手机与窄窗对话共用草稿，抽屉搜索和详情折叠也共用同一状态。
	wide[0].draft = narrow.draft
	wide[1].query = narrow.query
	wide[2].expanded = narrow.expanded
	wide[2].moreOpen = narrow.moreOpen
	return &p18State{wide: wide, narrow: narrow}
}

// p18SessionID 返回第 18 页当前沿用的共享会话身份。第 18 页没有自己的外壳
// 会话映射，跟随 App.CurrentSessionID 并在无效时回落到 Mio 主聊。
func p18SessionID(a *App) string {
	if a != nil {
		if id := a.CurrentSessionID(); id != "" {
			if d := a.Demo(); d != nil && d.Session(id) != nil {
				return id
			}
		}
	}
	return SessionMioMain
}

func p18StateOf(a *App) *p18State {
	draft := ""
	if a != nil && a.Demo() != nil {
		draft = a.Demo().Draft(p18SessionID(a))
	}
	st, _ := a.Local("page18", func() any { return newP18State(draft) }).(*p18State)
	return st
}

// p18AllSlots 返回所有手机状态，供 Esc 统一处理。
func (st *p18State) all() []*p18Slot {
	return []*p18Slot{st.wide[0], st.wide[1], st.wide[2], st.narrow}
}

// p18Escape 是 Esc 键的统一处理：先收起「更多」菜单，再关闭所有打开的抽屉。
// 只读 Peek，避免在事件处理里建立绑定。
func p18Escape(st *p18State) {
	for _, sl := range st.all() {
		if sl.moreOpen.Peek() {
			sl.moreOpen.Set(false)
			return
		}
	}
	for _, sl := range st.all() {
		if sl.mode.Peek() == p18ModeDrawer {
			sl.mode.Set(p18ModeChat)
		}
	}
}

// p18ModeLabel 返回某个手机状态的外部标签与图标（定稿的 phone-label）。
func p18ModeLabel(mode int) (iconName, text string) {
	switch mode {
	case p18ModeDrawer:
		return "sidebar", "侧栏抽屉（84% · 328px）"
	case p18ModeDetail:
		return "kanban", "任务详情与 72px 渐隐折叠"
	default:
		return "message-square", "对话与工具流"
	}
}

// p18ModeAria 返回手机容器的无障碍名称（定稿的 aria-label）。
func p18ModeAria(mode int) string {
	switch mode {
	case p18ModeDrawer:
		return "移动端侧栏抽屉"
	case p18ModeDetail:
		return "移动端任务详情"
	default:
		return "移动端对话"
	}
}

// p18Draw 画第 18 页。本页不套外壳，自己铺满整窗并应用深色主题。
func p18Draw(a *App) {
	updateFlowBind(a)
	st := p18StateOf(a)
	c := palette(false)
	size := ui.Current().Size()

	ui.Shortcut(0, ui.KeyEscape, func() { p18Escape(st) })

	// 共享草稿与当前会话保持一致：题头/侧栏草稿修改会写入 Demo，外部
	// 改动（其他页或重置）也会同步回本页输入框。
	ui.Watch(func() string {
		_ = a.DemoVersion().Get()
		return p18SessionID(a) + "|" + a.Demo().Draft(p18SessionID(a))
	}, func(cur, _ string) {
		parts := strings.SplitN(cur, "|", 2)
		if len(parts) != 2 {
			return
		}
		if sl := st.narrow; sl != nil && sl.draft.Peek() != parts[1] {
			sl.draft.Set(parts[1])
		}
	})

	ui.Themed(kitTheme(false)).Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Ground),
	).Children(func() {
		ui.Dynamic(func() {
			// 整页只跟随窗口尺寸重建；共享演示状态在各自区块内订阅，避免
			// 输入草稿或更新用量时重建输入框。
			sz := size.Get()
			narrow := sz.Width <= p18NarrowMax
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
				s.Background(c.Ground), s.Font(kitFontSans), s.TextColor(c.Ink),
				s.Overflow(s.Clip),
			).Children(func() {
				p18Header(c, narrow)
				if narrow {
					p18NarrowStage(a, st, c, sz)
				} else {
					p18WideStage(a, st, c, sz)
				}
			})
		})
	})
}

// p18Header 是顶部 44px 说明栏：左侧手机图标、标题、副标题，右侧 390 × 796 标签。
func p18Header(c Colors, narrow bool) {
	p := palette(false)
	ui.Row().Style(
		s.Width(s.Fill), s.Height(44), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		s.Background(p.Ground),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
			s.PaddingLeft(14), s.Grow(1), s.MinWidth(0),
		).Children(func() {
			icon("smartphone", 15, c.Ink)
			ui.Text("移动端 390px 响应式套页").Style(
				s.FontSize(kitFont(13)), s.FontWeight(s.Semibold), s.LineHeight(1.5),
				s.TextColor(c.Ink), s.NoWrap(true), s.MaxLines(1), s.NoShrink(true),
			)
			if !narrow {
				ui.Text("桌面会话实时同步 · 触控目标 ≥ 44px · 输入字号 16px").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.NoWrap(true), s.MaxLines(1), s.MinWidth(0),
				)
			}
		})
		ui.Row().Style(s.PaddingRight(6), s.NoShrink(true)).Children(func() {
			ui.Row().Style(
				s.Height(20), s.Padding(0, 7), s.Radius(4),
				s.Background(c.Veil(0.05)), s.Direction(s.Horizontal), s.Align(s.Center),
			).Children(func() {
				ui.Text("390 × 796").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
					s.FontFeatures("tnum"), s.NoWrap(true),
				)
			})
		})
	})
}

// p18WideStage 是宽窗口的三幅对照。整体 1242×822，居中；窗口不足时等比缩小。
// 缩放以行盒中心为原点：先算好视觉目标位置，再反推布局左上角，避免溢出时
// 居中失效把第三幅挤出右边界。
func p18WideStage(a *App, st *p18State, c Colors, sz ui.Size) {
	p := palette(false)
	availW := sz.Width - 48
	availH := sz.Height - 44 - 32
	scale := float32(1)
	if availW > 0 && availW/p18WideRowW < scale {
		scale = availW / p18WideRowW
	}
	if availH > 0 && availH/p18WideRowH < scale {
		scale = availH / p18WideRowH
	}
	if scale < 0.1 {
		scale = 0.1
	}
	targetLeft := float32(24) + (availW-p18WideRowW*scale)/2
	targetTop := float32(16) + (availH-p18WideRowH*scale)/2
	left := targetLeft - p18WideRowW/2*(1-scale)
	top := targetTop - p18WideRowH/2*(1-scale)
	ui.Box().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Position(s.Relative), s.Background(p.Ground), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Position(s.Absolute), s.Left(left), s.Top(top),
			s.Width(p18WideRowW), s.Height(p18WideRowH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(p18PhoneGap),
			s.Scale(scale),
		).Children(func() {
			for _, slot := range st.wide {
				sl := slot
				mode := sl.mode.Get()
				ui.Column().Style(
					s.Width(p18PhoneW), s.Direction(s.Vertical), s.Align(s.Center), s.Gap(8),
					s.NoShrink(true),
				).Children(func() {
					p18PhoneLabel(mode, c)
					p18Phone(a, sl, mode, c)
				})
			}
		})
	})
}

// p18PhoneLabel 是手机上方的 12px 小标签。
func p18PhoneLabel(mode int, c Colors) {
	iconName, text := p18ModeLabel(mode)
	ui.Row().Style(
		s.Height(p18PhoneLabelH), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.NoShrink(true),
	).Children(func() {
		icon(iconName, 13, c.Subtle)
		ui.Text(text).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.NoWrap(true),
		)
	})
}

// p18NarrowStage 是窄窗口的单幅布局：顶部三段切换，下面的手机高度适应剩余
// 可用高度（390×796 时为 708，390×900 时封顶 796），不产生整页滚动；手机内
// 的输入区与底部导航固定，正文自己滚动。
func p18NarrowStage(a *App, st *p18State, c Colors, sz ui.Size) {
	p := palette(false)
	p18NarrowControls(st, c)
	availH := sz.Height - 44 - p18NarrowControlsH - 4
	phoneH := availH
	if phoneH > p18PhoneH {
		phoneH = p18PhoneH
	}
	if phoneH < 240 {
		phoneH = 240
	}
	phoneW := float32(p18PhoneW)
	if sz.Width < phoneW {
		phoneW = sz.Width
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(p.Ground),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Start), s.PaddingBottom(4),
	).Children(func() {
		sl := st.narrow
		mode := sl.mode.Get()
		p18PhoneSized(a, sl, mode, c, phoneW, phoneH)
	})
}

// p18NarrowControls 是窄窗口顶部的 对话 / 抽屉 / 详情 三段切换。
func p18NarrowControls(st *p18State, c Colors) {
	p := palette(false)
	sl := st.narrow
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p18NarrowControlsH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(p.Ground),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2),
			s.Radius(kitRadiusField), s.Background(c.Veil(0.04)), s.NoShrink(true),
		).Children(func() {
			options := []struct {
				mode int
				text string
			}{
				{p18ModeChat, "对话"},
				{p18ModeDrawer, "抽屉"},
				{p18ModeDetail, "详情"},
			}
			for _, o := range options {
				opt := o
				el := ui.Button("").Style(
					s.Height(28), s.Padding(0, 16), s.Radius(5), s.NoShrink(true),
					s.BorderWidth(0), s.BorderColor(s.Transparent),
					s.Background(s.Transparent), s.TextColor(p.Subtle),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.Cursor(s.CursorPointer), kitButtonMotion,
					s.Hover(s.Background(s.Transparent), s.TextColor(p.Muted)),
					s.Pressed(s.Background(c.Veil(0.06))),
					s.Checked(s.Background(p.Elevated), s.TextColor(p.Ink)),
				).Checked(func() bool { return sl.mode.Get() == opt.mode }).
					Label("切换状态：" + opt.text).
					OnClick(func() { sl.mode.Set(opt.mode) })
				el.Children(func() {
					ui.Text(opt.text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5))
				})
			}
		})
	})
}

// p18Phone 画宽窗口里定稿尺寸的 390×796 手机。
func p18Phone(a *App, sl *p18Slot, mode int, c Colors) {
	p18PhoneSized(a, sl, mode, c, p18PhoneW, p18PhoneH)
}

// p18PhoneSized 画一台手机：圆角 18、1px 强边、裁剪内容。宽窗口传 390×796，
// 窄窗口传适应可用高度的尺寸。
func p18PhoneSized(a *App, sl *p18Slot, mode int, c Colors, width, height float32) {
	p := palette(false)
	phone := ui.Column().Style(
		s.Width(width), s.Height(height), s.NoShrink(true),
		s.Direction(s.Vertical), s.Background(p.Card), s.Radius(18),
		s.BorderWidth(1), s.BorderColor(p.Strong), s.Overflow(s.Clip),
		s.Position(s.Relative), s.Font(kitFontSans),
	).Role(ui.RoleRegion).Label(p18ModeAria(mode))
	phone.Children(func() {
		switch mode {
		case p18ModeDrawer:
			p18DrawerPhone(a, sl, c)
		case p18ModeDetail:
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				p18DetailPhone(a, sl, c)
			})
		default:
			p18ChatPhone(a, sl, c)
		}
	})
}

// p18TopBar 是手机的 48px 顶栏。
func p18TopBar(c Colors, left, title, right func()) {
	p := palette(false)
	ui.Row().Style(
		s.Width(s.Fill), s.Height(48), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		s.Background(p.Ground),
	).Children(func() {
		left()
		title()
		right()
	})
}

// p18TouchButton 是 44×44 的顶栏图标按钮（.m-touch）。
func p18TouchButton(label, iconName string, onClick func()) ui.Element {
	p := palette(false)
	return ui.Button("").Style(
		s.Width(44), s.Height(44), s.MinWidth(44), s.MinHeight(44), s.NoShrink(true),
		s.Radius(8), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.TextColor(p.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.Scale(0.96)),
	).Label(label).OnClick(onClick).Children(func() {
		icon(iconName, 18, p.Muted)
	})
}

// p18ChatPhone 画「对话与工具流」状态：顶栏、消息区、热更新卡、输入区与底部五栏。
func p18ChatPhone(a *App, sl *p18Slot, c Colors) {
	p := palette(false)
	sid := p18SessionID(a)
	name := "Mio"
	avatarMio := true
	if d := a.Demo(); d != nil {
		if sess := d.Session(sid); sess != nil {
			if ct := d.Contact(sess.ContactID); ct != nil {
				if strings.TrimSpace(ct.Name) != "" {
					name = ct.Name
				}
				avatarMio = ct.Kind == ContactKindMio
				if !avatarMio && ct.Avatar != "" {
					avatarMio = false
				}
			}
		}
	}
	p18TopBar(c,
		func() {
			p18TouchButton("打开侧栏", "sidebar", func() { sl.mode.Set(p18ModeDrawer) })
		},
		func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.NoShrink(true),
			).Children(func() {
				if avatarMio {
					avatar(true, 20)
				} else {
					p12ContactAvatar(a, contactIDForSession(a, sid), 20)
				}
				ui.Text(name).Style(
					s.FontSize(kitFont(14)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(p.Ink), s.NoWrap(true),
				)
			})
		},
		func() {
			p18TouchButton("打开看板", "panel-right", func() { sl.mode.Set(p18ModeDetail) })
		},
	)

	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Padding(14, 14, 10, 14), s.Gap(14), s.Overflow(s.Clip),
	).Children(func() {
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14),
			).Children(func() {
				if sid == SessionMioMain {
					p18UserBubble("帮我看下 #12 审查通过没，通过的话发我结论。", c)
					ui.Dynamic(func() {
						_ = a.DemoVersion().Get()
						p18BotMessage(a, c)
					})
				} else {
					ui.Dynamic(func() {
						_ = a.DemoVersion().Get()
						title := name
						if sess := a.Demo().Session(sid); sess != nil && strings.TrimSpace(sess.Title) != "" {
							title = sess.Title
						}
						ui.Column().Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(10),
							s.Background(p.Well), s.BorderWidth(1), s.BorderColor(p.Line),
						).Children(func() {
							ui.Text("当前会话 · "+title).Style(
								s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
								s.LineHeight(1.5), s.TextColor(p.Muted),
							)
						})
					})
					ui.Dynamic(func() {
						_ = a.DemoVersion().Get()
						p18SessionSeedPreview(a, sid, c)
					})
				}
				// 共享输入器产生的本地消息与模拟回复（同一工作台状态）。
				chatTurns(a)
			})
		})
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			p18ApprovalBlock(a, sl, c)
		})
	})

	p18Composer(a, sl, c)
	p18NavBar(a, c)
}

func contactIDForSession(a *App, sid string) string {
	if a != nil && a.Demo() != nil {
		if sess := a.Demo().Session(sid); sess != nil && sess.ContactID != "" {
			return sess.ContactID
		}
	}
	return ContactMioID
}

// p18SessionSeedPreview 在动态会话里显示当前会话已有正文，避免只看到空样机。
func p18SessionSeedPreview(a *App, sid string, c Colors) {
	d := a.Demo()
	if d == nil {
		return
	}
	sess := d.Session(sid)
	if sess == nil {
		return
	}
	shown := 0
	for _, m := range sess.Messages {
		if m == nil || m.Origin == OriginUser || m.Origin == OriginMock {
			continue
		}
		text := composerMessageText(m)
		if strings.TrimSpace(text) == "" {
			continue
		}
		ui.Text(text).Style(s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(s.Hex("#E4E4E7")))
		shown++
		if shown >= 6 {
			break
		}
	}
}

// p18UserBubble 是右对齐的站长消息气泡（.msg-user，最大宽 86%）。
func p18UserBubble(text string, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End),
	).Children(func() {
		ui.Box().Style(
			s.MaxWidth(310), s.Padding(10, 14), s.Radius(12),
			s.Background(c.Elevated), s.Direction(s.Vertical),
		).Children(func() {
			ui.Text(text).Style(
				s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.55), s.TextColor(c.Ink),
			)
		})
	})
}

// p18ReviewReply 按共享审批与模拟执行状态给审查回复文案，结果出现后不再
// 停在等待批准。
func p18ReviewReply(d *Demo) string {
	if d == nil {
		return "已核实：独立审查 #14 全部通过，桌面与手机实测无溢出。现等待你在电脑或手机上点「批准热更新」。"
	}
	current := strings.TrimSpace(d.Update.CurrentVersion)
	ap := d.Approval(p18ApprovalID)
	flow := d.UpdateFlowState()
	if ap != nil && ap.Status == ApprovalRejected {
		return "热更新已拒绝，未执行模拟，版本保持 " + current + "。"
	}
	if ap != nil && ap.Status != ApprovalApproved {
		return "已核实：独立审查 #14 全部通过，桌面与手机实测无溢出。现等待你在电脑或手机上点「批准热更新」。"
	}
	switch flow.Phase {
	case UpdateFlowRunning:
		return "已批准热更新，正在本地模拟执行；不会执行真实命令或改动正式环境。"
	case UpdateFlowFailed, UpdateFlowStale:
		return "已批准热更新，但本地模拟执行失败：版本保持 " + current + "，可重试模拟执行。"
	case UpdateFlowSucceeded:
		return "本地模拟执行成功：已更新到 " + current + "，可在更新与审批队列回退到 " + flow.BaseVersion + "。"
	case UpdateFlowRolledBack:
		return "已回退到 " + current + "，会话、任务与草稿保留。"
	default:
		return "已核实：独立审查 #14 全部通过，桌面与手机实测无溢出。现等待你在电脑或手机上点「批准热更新」。"
	}
}

// p18BotMessage 是 Mio 的回复：头像、时间、工具行与说明文字。
func p18BotMessage(a *App, c Colors) {
	p := palette(false)
	ui.Column().Style(
		s.Direction(s.Vertical), s.Gap(10), s.Width(s.Fill),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			avatar(true, 22)
			ui.Text("Mio").Style(
				s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Ink),
			)
			ui.Text("19:32").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"),
			)
		})
		ui.Column().Style(
			s.Direction(s.Vertical), s.Gap(10), s.Width(s.Fill),
		).Children(func() {
			row := ui.Button("").Style(
				s.Width(s.Fill), s.MinHeight(44), s.Padding(0, 12), s.Radius(6),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.Background(p.Well), s.BorderWidth(1), s.BorderColor(p.Line),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.BorderColor(p.Strong)),
			).Label("独立审查 #14 · 通过").OnClick(func() { _ = a.OpenSession(SessionReview) })
			row.Children(func() {
				icon("shield", 14, p.Muted)
				ui.Text("独立审查 #14 · 通过").Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(p.Muted), s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1),
					s.TextAlign(s.Start),
				)
				icon("chevron-right", 14, p.Subtle)
			})
			ui.Text(p18ReviewReply(a.Demo())).Style(
				s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(s.Hex("#E4E4E7")),
			)
		})
	})
}

// p18ApprovalBlock 是对话底部的热更新确认卡（.tool-block）。审批来自共享的
// hot-update-14，批准后进入模拟执行，与 03/14 页共用同一份流程结果。
func p18ApprovalBlock(a *App, sl *p18Slot, c Colors) {
	p := palette(false)
	d := a.Demo()
	ap := d.Approval(p18ApprovalID)
	flow := d.UpdateFlowState()
	status := ApprovalPending
	version := "v0.3.17"
	if ap != nil && ap.Status != "" {
		status = ap.Status
	}
	if av := strings.TrimSpace(d.Update.AvailableVersion); av != "" {
		version = av
	} else if cv := strings.TrimSpace(d.Update.CurrentVersion); cv != "" {
		version = cv
	}
	title := "热更新待确认"
	switch status {
	case ApprovalApproved:
		title = "热更新已批准"
		switch flow.Phase {
		case UpdateFlowSucceeded:
			title = "热更新已完成"
		case UpdateFlowFailed, UpdateFlowStale:
			title = "热更新模拟失败"
		case UpdateFlowRolledBack:
			title = "热更新已回退"
		}
	case ApprovalRejected:
		title = "热更新已拒绝"
	}

	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Radius(8),
		s.Background(p.Well), s.BorderWidth(1), s.BorderColor(p.Line),
		s.Overflow(s.Clip), s.Direction(s.Vertical),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(40), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		).Children(func() {
			if status == ApprovalApproved && flow.Phase == UpdateFlowRunning {
				kitSpinRing()
			} else {
				switch status {
				case ApprovalApproved:
					switch flow.Phase {
					case UpdateFlowFailed, UpdateFlowStale:
						kitDot(false, kitToneErr)
					default:
						kitDot(false, kitToneOK)
					}
				case ApprovalRejected:
					kitDot(false, kitToneErr)
				default:
					kitBeacon(false, kitToneWarn)
				}
			}
			ui.Text(title).Style(
				s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Ink),
			)
			ui.Spacer()
			ui.Text(version).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"),
			)
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(10, 12), s.Direction(s.Vertical), s.Gap(8),
		).Children(func() {
			if status == ApprovalPending {
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					kitTouchButton(false, kitBtnSecondary, "稍后", func() { d.SetUpdateSnoozed(true) })
					kitTouchButton(false, kitBtnPrimary, "批准热更新", func() {
						updateFlowApprove(a, p18ApprovalID)
					})
				})
				if flow.Snoozed {
					ui.Text("已稍后提醒 · 仍待确认").Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					)
				}
				return
			}
			if status == ApprovalRejected {
				ui.Text("已拒绝（本地模拟，未执行任何命令）").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(kitToneText(false, kitToneErr)),
				)
				return
			}
			note := "模拟执行中（本地演示：未执行任何命令）"
			col := kitToneText(false, kitToneLive)
			switch flow.Phase {
			case UpdateFlowSucceeded:
				note = "模拟执行成功：已更新到 " + d.Update.CurrentVersion + "（本地模拟）"
				col = kitToneText(false, kitToneOK)
			case UpdateFlowFailed, UpdateFlowStale:
				note = "模拟执行失败：版本保持 " + d.Update.CurrentVersion + "（本地模拟）"
				col = kitToneText(false, kitToneErr)
			case UpdateFlowRolledBack:
				note = "已回退：当前运行 " + d.Update.CurrentVersion + "（本地模拟）"
				col = p.Muted
			}
			ui.Text(note).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(col),
			)
			if flow.Phase == UpdateFlowFailed || flow.Phase == UpdateFlowStale {
				kitTouchButton(false, kitBtnSecondary, "重试模拟执行", func() {
					updateFlowRetry(a)
				})
			}
		})
	})
}

// p18Composer 是对话底部的模型条与输入行。草稿绑定到共享会话的 Demo
// 草稿，模型与上下文用量也取当前会话，缩放和切页都不丢失。
func p18Composer(a *App, sl *p18Slot, c Colors) {
	p := palette(false)
	sid := p18SessionID(a)
	model, effort, pct := "Claude Sonnet 4", "高", 28
	if sess := a.Demo().Session(sid); sess != nil {
		if strings.TrimSpace(sess.Model) != "" {
			model = sess.Model
		}
		if strings.TrimSpace(sess.Effort) != "" {
			effort = sess.Effort
		}
		if sess.ContextPct > 0 {
			pct = sess.ContextPct
		}
	}
	conv := composerConvFor(a, 18)
	conv.ctx = ui.Current()
	send := func() { p18Send(a, sl) }

	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(8),
		s.Padding(8, 12, 12, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
		s.Background(p.Ground),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Padding(0, 2),
		).Children(func() {
			ui.Row().Style(
				s.Height(30), s.Padding(0, 8), s.Radius(6),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
			).Children(func() {
				ui.Text(model+" · "+effort).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted), s.NoWrap(true),
				)
				icon("chevron-down", 13, p.Muted)
			})
			ui.Row().Style(
				s.Height(30), s.Padding(0, 6), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			).Children(func() {
				ring := ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true))
				ring.Draw(func(pt *ui.Painter, r ui.Rect) {
					drawComposerRing(pt, r, pct, p.Veil(0.14), p.Subtle)
				})
				ui.Text(fmt.Sprintf("%d%%", pct)).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true),
				)
			})
		})
		ui.Dynamic(func() {
			w := sessionWorkspaceFor(a)
			_ = w.Version().Get()
			atts := composerAttachmentsFromWorkspace(w.Attachments(conv.session))
			if len(atts) == 0 {
				return
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center),
			).Children(func() {
				for _, at := range atts {
					at := at
					composerAttachmentChip(false, at, func() {
						conv.toggleAttachment(at)
						conv.focusDraft()
					})
				}
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.MinHeight(44), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Gap(8), s.Padding(0, 4, 0, 12), s.Radius(12),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		).Children(func() {
			in := ui.TextInput(sl.draft).Placeholder("发消息…")
			in.Style(
				s.Grow(1), s.MinWidth(0), s.Height(36), s.Padding(0),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitFont(16)), s.TextColor(p.Ink),
				s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink),
				s.SelectionColor(p.Ink.Alpha(0.2)),
			)
			in.Label("发消息")
			in.OnChange(func() {
				if d := a.Demo(); d != nil {
					_ = d.SetDraft(p18SessionID(a), sl.draft.Peek())
				}
			})
			in.OnSubmit(send)
			btn := ui.Button("").Style(
				s.Width(36), s.Height(36), s.Radius(kitRadiusPill), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Background(p.Ink), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(p.Ink.Alpha(0.9))),
				s.Pressed(s.Background(p.Ink.Alpha(0.82)), s.Scale(0.96)),
			).Label("发送").OnClick(send)
			btn.Children(func() { icon("arrow-up", 16, p.OnAccent()) })
		})
	})
}

// p18Send 使用日常共享输入器的提交链路发送当前草稿和待发附件：
// `composerSubmit` 负责离线拦截、模型停用和生成中保护、按请求编号去重、
// 附件随消息写入并清除、用量计费以及场景化流式模拟回复。离线、停用或
// 生成中失败时保留草稿与附件，不改写共享会话。
func p18Send(a *App, sl *p18Slot) {
	if a == nil || sl == nil || a.Demo() == nil {
		return
	}
	orig := sl.draft.Peek()
	text := strings.TrimSpace(orig)
	if text == "" {
		return
	}
	conv := composerConvFor(a, 18)
	conv.ctx = ui.Current()
	composerSync(a, conv)
	if a.Demo().Draft(conv.session) != orig {
		_ = a.Demo().SetDraft(conv.session, orig)
	}
	conv.draft.Set(orig)
	if composerSubmit(a, conv, text) {
		if cur := a.Demo().Draft(conv.session); cur != sl.draft.Peek() {
			sl.draft.Set(cur)
		}
	}
}

// p18NavBar 是手机底部 56px 五栏导航：对话、看板、定时、记忆、设置。
func p18NavBar(a *App, c Colors) {
	p := palette(false)
	tabs := []struct {
		label string
		icon  string
		page  int
	}{
		{"对话", "message-square", 1},
		{"看板", "kanban", 4},
		{"定时", "clock", 6},
		{"记忆", "brain", 13},
		{"设置", "settings", 7},
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(56), s.NoShrink(true),
		s.Direction(s.Horizontal), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
		s.Background(p.Card),
	).Children(func() {
		for i, tab := range tabs {
			t := tab
			active := i == 0 || a.Page() == t.page
			col := p.Subtle
			weight := s.Regular
			if active {
				col = p.Ink
			}
			onClick := func() { a.GoTo(t.page) }
			if t.page == 1 {
				onClick = func() {
					if !a.OpenSession(p18SessionID(a)) {
						_ = a.OpenSession(SessionMioMain)
					}
				}
			}
			el := ui.Button("").Style(
				s.Grow(1), s.Height(55), s.MinHeight(44), s.NoShrink(true),
				s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(2),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.TextColor(col), s.Cursor(s.CursorPointer),
			).Label(t.label).OnClick(onClick)
			el.Children(func() {
				icon(t.icon, 18, col)
				ui.Text(t.label).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(weight), s.LineHeight(1.5),
					s.TextColor(col), s.NoWrap(true),
				)
			})
		}
	})
}

// p18DrawerPhone 是「会话抽屉」状态：顶栏仍在 DOM 里，但被全屏遮罩与 328px
// 抽屉盖住。点遮罩或按 Esc 回到对话。
func p18DrawerPhone(a *App, sl *p18Slot, c Colors) {
	p18TopBar(c,
		func() { p18TouchButton("打开侧栏", "sidebar", func() {}) },
		func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.NoShrink(true),
			).Children(func() {
				avatar(true, 20)
				ui.Text("Mio").Style(
					s.FontSize(kitFont(14)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(palette(false).Ink), s.NoWrap(true),
				)
			})
		},
		func() { p18TouchButton("打开看板", "panel-right", func() {}) },
	)

	closeDrawer := func() { sl.mode.Set(p18ModeChat) }
	scrim := ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
		s.Background(s.RGBA(0, 0, 0, 0.58)), s.Direction(s.Horizontal),
		s.Align(s.Stretch), s.Justify(s.Start), s.ZIndex(5),
	).Label("抽屉遮罩").OnClick(closeDrawer)
	scrim.Children(func() {
		p18DrawerPanel(a, sl, c)
	})
}

// p18DrawerWidth 返回手机内会话抽屉宽度：390 宽手机为 327.6（84%，上限
// 328），更窄窗口按同一比例收窄，不超出客户区。
func p18DrawerWidth(windowW float32) float32 {
	phone := windowW
	if phone <= 0 || phone > p18PhoneW {
		phone = p18PhoneW
	}
	w := phone * 0.84
	if w > p18DrawerW {
		w = p18DrawerW
	}
	return w
}

// p18DrawerPanel 是遮罩上的 328px 会话抽屉面板。
func p18DrawerPanel(a *App, sl *p18Slot, c Colors) ui.Element {
	p := palette(false)
	panel := ui.Column().Style(
		s.Width(p18DrawerWidth(ui.Current().Size().Get().Width)),
		s.Height(s.Fill), s.NoShrink(true),
		s.Direction(s.Vertical), s.Padding(8, 0), s.Background(p.Card),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(p.Strong),
	).Role(ui.RoleRegion).Label("会话抽屉")
	// Blank clicks inside the drawer must not reach the closing scrim.
	panel.OnClick(func() {})
	panel.Children(func() {
		p18DrawerSearch(sl, c)
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			p18DrawerRows(a, sl, c)
		})
	})
	return panel
}

// p18DrawerSearch 是抽屉顶部 38px 搜索框（真实的本地过滤输入）。
func p18DrawerSearch(sl *p18Slot, c Colors) {
	p := palette(false)
	ui.Row().Style(
		s.Height(38), s.NoShrink(true), s.Margin(12, 12, 8, 12), s.Padding(0, 10),
		s.Radius(7), s.Background(c.Veil(0.035)), s.Direction(s.Horizontal),
		s.Align(s.Center), s.Gap(8),
	).Children(func() {
		icon("search", 15, p.Subtle)
		in := ui.TextInput(sl.query).Placeholder("搜索会话或任务…")
		in.Style(
			s.Grow(1), s.MinWidth(0), s.Height(36), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
			s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink),
			s.SelectionColor(p.Ink.Alpha(0.2)),
		)
		in.Label("搜索会话或任务")
	})
}

// p18DrawerRows 是抽屉里的 Mio 与项目 Bots 行，按搜索词过滤。数据全部
// 来自共享 Demo：Bot 行用 OpenProjectMain，会话行用 OpenSession，身份与
// 权限跟随 #133 的会话模型，不按第 18 页样例写死会话编号。
func p18DrawerRows(a *App, sl *p18Slot, c Colors) {
	p := palette(false)
	d := a.Demo()
	if d == nil {
		return
	}
	q := strings.ToLower(strings.TrimSpace(sl.query.Get()))
	hit := func(parts ...string) bool {
		if q == "" {
			return true
		}
		for _, part := range parts {
			if strings.Contains(strings.ToLower(part), q) {
				return true
			}
		}
		return false
	}

	mioName := "Mio"
	mioID := SessionMioMain
	if ct := d.Contact(ContactMioID); ct != nil && ct.Name != "" {
		mioName = ct.Name
	}
	if s := d.PrimarySession(ContactMioID); s != nil {
		mioID = s.ID
	}
	activeID := p18SessionID(a)
	sub := "热更新待你确认"
	switch ap := d.Approval(p18ApprovalID); {
	case ap != nil && ap.Status == ApprovalApproved:
		switch d.UpdateFlowState().Phase {
		case UpdateFlowSucceeded:
			sub = "已更新到 " + d.Update.CurrentVersion
		case UpdateFlowFailed, UpdateFlowStale:
			sub = "热更新模拟失败"
		case UpdateFlowRolledBack:
			sub = "已回退到 " + d.Update.CurrentVersion
		default:
			sub = "热更新已批准"
		}
	case ap != nil && ap.Status == ApprovalRejected:
		sub = "热更新已拒绝"
	default:
		if d.UpdateFlowState().Snoozed {
			sub = "热更新稍后提醒"
		}
	}
	mioShown := hit(mioName, sub, "刚刚")

	type p18BotGroup struct {
		bot      *Contact
		sessions []*Session
	}
	var groups []p18BotGroup
	for _, bot := range d.ProjectBots() {
		if bot == nil {
			continue
		}
		botName := strings.TrimSpace(bot.Name)
		if botName == "" {
			botName = "项目 Bot"
		}
		botMatch := hit(botName)
		main := d.PrimarySession(bot.ID)
		var sessions []*Session
		for _, sess := range d.ActiveSessionsOfProject(bot.ID) {
			if sess == nil || (main != nil && sess.ID == main.ID) {
				continue
			}
			role := sess.Role
			if role == "" {
				role = defaultRoleForKind(sess.Kind)
			}
			if role == RoleMain {
				continue
			}
			title := strings.TrimSpace(sess.Title)
			if title == "" {
				title = SessionRoleDisplay(role)
			}
			if botMatch || hit(title, SessionRoleDisplay(role)) {
				sessions = append(sessions, sess)
			}
		}
		if botMatch || len(sessions) > 0 {
			groups = append(groups, p18BotGroup{bot: bot, sessions: sessions})
		}
	}

	if !mioShown && len(groups) == 0 {
		ui.Text("没有匹配的会话或任务").Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle), s.Padding(14, 14),
		)
		return
	}

	// Mio 区
	if mioShown {
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(2, 8, 10, 8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line), s.MarginBottom(4),
		).Children(func() {
			rowBg := s.Transparent
			hoverBg := p.Active()
			if activeID == mioID {
				rowBg = p.Active()
			}
			row := ui.Button("").Style(
				s.Width(s.Fill), s.MinHeight(48), s.Padding(8), s.Radius(7),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(9),
				s.Background(rowBg), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(hoverBg)),
			).Label(mioName).OnClick(func() { _ = a.OpenSession(mioID) })
			row.Children(func() {
				avatar(true, 28)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
						s.Justify(s.SpaceBetween), s.Gap(6),
					).Children(func() {
						ui.Text(mioName).Style(
							s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
							s.TextColor(p.Ink), s.NoWrap(true), s.MaxLines(1), s.MinWidth(0),
						)
						ui.Text("刚刚").Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
							s.FontFeatures("tnum"), s.NoShrink(true),
						)
					})
					ui.Text(sub).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
						s.MarginTop(1), s.SingleLine(true), s.MinWidth(0),
					)
				})
			})
		})
	}

	// 项目 Bots 区
	if len(groups) > 0 {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14, 4, 14), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.Text("项目 Bots").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Subtle),
				)
				plus := ui.Button("").Style(
					s.Width(28), s.Height(28), s.Radius(6), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
					s.Cursor(s.CursorPointer), kitButtonMotion,
					s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
				).Label("新建项目 Bot").OnClick(func() { p12OpenCreate(a) })
				plus.Children(func() { icon("plus", 15, p.Muted) })
			})
			ui.ScrollView().Style(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(2, 8, 0, 8), s.Direction(s.Vertical),
				).Children(func() {
					for _, g := range groups {
						bot := g.bot
						botName := strings.TrimSpace(bot.Name)
						if botName == "" {
							botName = "项目 Bot"
						}
						subtitle := "主对话 · 本地模拟"
						if bot.ID == ContactBotID {
							subtitle = "侧栏重构 · 审查中"
						}
						rowBg := s.Transparent
						main := d.PrimarySession(bot.ID)
						if main != nil && activeID == main.ID {
							rowBg = p.Active()
						}
						botRow := ui.Button("").Style(
							s.Width(s.Fill), s.MinHeight(48), s.Padding(7, 8), s.Radius(7),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(9),
							s.Background(rowBg), s.BorderWidth(0), s.BorderColor(s.Transparent),
							s.Cursor(s.CursorPointer), kitButtonMotion,
							s.Hover(s.Background(p.Hover())),
						).Label(botName).OnClick(func() { _ = a.OpenProjectMain(bot.ID) })
						botRow.Children(func() {
							p12ContactAvatar(a, bot.ID, 28)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
								ui.Row().Style(
									s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
									s.Justify(s.SpaceBetween), s.Gap(6),
								).Children(func() {
									ui.Text(botName).Style(
										s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5),
										s.TextColor(p.Ink), s.SingleLine(true), s.MinWidth(0), s.Grow(1),
									)
									ui.Row().Style(
										s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
									).Children(func() {
										kitBeacon(false, kitToneLive)
										ui.Text(fmt.Sprintf("%d", d.RunningCount(bot.ID))).Style(
											s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
											s.FontFeatures("tnum"),
										)
									})
								})
								ui.Text(subtitle).Style(
									s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
									s.MarginTop(1), s.SingleLine(true), s.MinWidth(0),
								)
							})
						})

						shown := g.sessions
						if len(shown) > 0 {
							var top, workers []*Session
							for _, sess := range shown {
								role := sess.Role
								if role == "" {
									role = defaultRoleForKind(sess.Kind)
								}
								switch role {
								case RoleExecutor, RoleReviewer:
									workers = append(workers, sess)
								default:
									top = append(top, sess)
								}
							}
							ui.Column().Style(
								s.Width(s.Fill), s.NoShrink(true), s.Margin(2, 0, 6, 18), s.PaddingLeft(9),
								s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
								s.Direction(s.Vertical), s.Gap(1),
							).Children(func() {
								for _, sess := range top {
									sess := sess
									role := sess.Role
									if role == "" {
										role = defaultRoleForKind(sess.Kind)
									}
									title := strings.TrimSpace(sess.Title)
									if title == "" {
										title = SessionRoleDisplay(role)
									}
									leading := func() {
										if role == RoleListener {
											icon("clock", 13, p.Muted)
										} else {
											icon("git-branch", 13, p.Muted)
										}
									}
									p18SubRowActive(title, activeID == sess.ID, leading, func() {
										_ = a.OpenSession(sess.ID)
									})
								}
								if len(workers) > 0 {
									ui.Column().Style(
										s.Width(s.Fill), s.NoShrink(true), s.Margin(1, 0, 4, 12), s.PaddingLeft(9),
										s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.Line),
										s.Direction(s.Vertical), s.Gap(1),
									).Children(func() {
										for _, sess := range workers {
											sess := sess
											role := sess.Role
											if role == "" {
												role = defaultRoleForKind(sess.Kind)
											}
											title := strings.TrimSpace(sess.Title)
											if title == "" {
												title = SessionRoleDisplay(role)
											}
											leading := func() {
												if role == RoleReviewer {
													kitBeacon(false, kitToneWarn)
												} else {
													kitSpinRing()
												}
											}
											p18SubRowActive(title, activeID == sess.ID, leading, func() {
												_ = a.OpenSession(sess.ID)
											})
										}
									})
								}
							})
						}
					}
				})
			})
		})
	}
}

// p18SubRowActive 是抽屉里 44px 的缩进子会话行（.sub-row），当前共享会话
// 使用激活底色。
func p18SubRowActive(label string, active bool, leading, onClick func()) {
	p := palette(false)
	bg := s.Transparent
	col := p.Muted
	if active {
		bg = p.Active()
		col = p.Ink
	}
	row := ui.Button("").Style(
		s.Width(s.Fill), s.Height(44), s.Padding(0, 8), s.Radius(6),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
		s.Background(bg), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(col),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	).Label(label).OnClick(onClick)
	row.Children(func() {
		leading()
		ui.Text(label).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(col),
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextAlign(s.Start),
		)
	})
}

// p18SubRow 是抽屉里 44px 的缩进子会话行（.sub-row）。
func p18SubRow(label string, leading, onClick func()) {
	p18SubRowActive(label, false, leading, onClick)
}

// p18DetailPhone 是「任务详情与 72px 渐隐折叠」状态。
func p18DetailPhone(a *App, sl *p18Slot, c Colors) {
	p := palette(false)
	t := p18Task(a)

	p18TopBar(c,
		func() {
			p18TouchButton("返回看板", "arrow-left", func() {
				a.Demo().BackToBoard()
				sl.mode.Set(p18ModeChat)
			})
		},
		func() {
			ui.Text(t.ID+" 任务详情").Style(
				s.FontSize(kitFont(14)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(p.Ink),
				s.FontFeatures("tnum"), s.NoWrap(true),
			)
		},
		func() {
			p18TouchButton("更多", "more-horizontal", func() {
				sl.moreOpen.Set(!sl.moreOpen.Peek())
			})
		},
	)

	if sl.moreOpen.Get() {
		p18MoreMenu(a, sl, c, t)
	}

	ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical),
			s.Padding(14, 14, 10, 14), s.Gap(12),
		).Children(func() {
			// 标题、状态与负责人。
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
				ui.Text(t.Title).Style(
					s.FontSize(kitFont(15)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(p.Ink),
				)
				statusText, tone := p18TaskStatus(t)
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MarginTop(4),
				).Children(func() {
					switch {
					case t.Status == TaskDoing:
						kitSpinRing()
						shimmer := ui.Loop(2400*time.Millisecond, ui.EaseInOut)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(func() s.Color {
								k := float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(shimmer.Get())))
								return c.Muted.Mix(c.Ink, k)
							}),
							s.NoWrap(true), s.MaxLines(1),
						)
					case t.Status == TaskReviewing:
						kitBeacon(false, kitToneWarn)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					case t.Status == TaskQueued:
						taskQueuedMark(c)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					case tone == kitToneOK:
						kitDot(false, kitToneOK)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					case tone == kitToneLive:
						kitDot(false, kitToneLive)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					case tone == kitToneWarn:
						kitDot(false, kitToneWarn)
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					default:
						ui.Text(statusText).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
						)
					}
					ui.Text("·").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted))
					ui.Text(t.Owner).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
						s.SingleLine(true), s.MinWidth(0),
					)
				})
			})

			// 验收说明：默认 72px 渐隐折叠，点按钮展开 / 收起。
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingTop(10),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
			).Children(func() {
				ui.Text("验收说明").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
					s.TextColor(p.Subtle), s.MarginBottom(6),
				)
				if sl.expanded.Get() {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
						ui.Text(p18DetailText).Style(
							s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(s.Hex("#D4D4D8")), s.Width(s.Fill),
						)
					})
				} else {
					ui.Column().Style(
						s.Width(s.Fill), s.Direction(s.Vertical), s.MaxHeight(256), s.Overflow(s.Clip),
					).Mask(ui.Mask{Image: p18FoldMask(p18DetailText)}).Children(func() {
						ui.Text(p18DetailText).Style(
							s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(s.Hex("#D4D4D8")), s.Width(s.Fill),
						)
					})
				}
				label, chevron := "展开全部说明", "chevron-down"
				if sl.expanded.Get() {
					label, chevron = "收起说明", "chevron-up"
				}
				expanded := sl.expanded
				fold := ui.Button("").Style(
					s.Width(s.Fill), s.Height(44), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
					s.Background(s.Transparent), s.BorderWidth(1, 0, 1, 0), s.BorderColor(p.Line),
					s.Cursor(s.CursorPointer), kitButtonMotion,
					s.Hover(s.Background(p.Hover())),
				).Label(label).OnClick(func() { expanded.Set(!expanded.Peek()) })
				fold.Children(func() {
					icon(chevron, 14, c.Muted)
					ui.Text(label).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
						s.TextColor(c.Muted), s.NoWrap(true),
					)
				})
			})

			// 活动记录。
			author, tm, activity := p18Activity(t)
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
				ui.Text("活动记录").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
					s.TextColor(p.Subtle), s.MarginBottom(8),
				)
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10),
				).Children(func() {
					p18AuthorAvatar(t.OwnerID, 20, c)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
							s.Justify(s.SpaceBetween), s.Gap(8),
						).Children(func() {
							ui.Text(author).Style(
								s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
								s.TextColor(p.Ink), s.SingleLine(true), s.MinWidth(0),
							)
							ui.Text(tm).Style(
								s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
								s.FontFeatures("tnum"), s.NoShrink(true),
							)
						})
						ui.Text(activity).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(p.Muted), s.MarginTop(2),
						)
					})
				})
			})
		})
	})

	// 底部操作条：退回修改 / 验收结案（写回共享任务）。新流程任务按
	// TaskAcceptance 条件阻止不允许的点击，旧样例 #12 保持原行为。
	flow := taskIsFlow(t)
	done := t.Status == TaskDone || t.Status == TaskCancelled
	allowedReturn := true
	acceptReady := true
	if flow {
		switch t.Status {
		case TaskDoing, TaskReviewing, TaskAwaitingAcceptance:
		default:
			allowedReturn = false
		}
		acceptReady = a.Demo().TaskAcceptance(t.ID).Ready
		if !acceptReady {
			blockers := a.Demo().TaskAcceptance(t.ID).Blockers
			ui.Text("未满足验收条件："+strings.Join(blockers, "；")).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(kitToneText(false, kitToneWarn)),
				s.Padding(0, 14, 6, 14),
			)
		}
	}
	acceptDisabled := done || (flow && !acceptReady)
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 14, 12, 14),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line), s.Background(p.Ground),
	).Children(func() {
		returnBtn := kitTouchButton(false, kitBtnSecondary, "退回修改", func() {
			if !allowedReturn {
				return
			}
			if flow {
				if a.Demo().ReturnTaskRound(t.ID, t.Round, "") {
					delegateSyncAfterTask(a, t.ID)
				}
				return
			}
			a.Demo().ReturnTask(t.ID, "")
		})
		if !allowedReturn {
			returnBtn.Style(s.Opacity(0.45))
		}
		returnBtn.Disabled(!allowedReturn)
		accept := kitTouchButton(false, kitBtnPrimary, "验收结案", func() {
			if acceptDisabled {
				return
			}
			if flow {
				if !a.Demo().TaskAcceptance(t.ID).Ready {
					return
				}
				if a.Demo().AcceptTaskRound(t.ID, t.Round, "") {
					delegateSyncAfterTask(a, t.ID)
				}
				return
			}
			a.Demo().AcceptTask(t.ID, "")
		})
		if acceptDisabled {
			accept.Style(s.Opacity(0.45))
		}
		accept.Disabled(acceptDisabled)
	})
}

// p18MoreMenu 是详情右上「更多」的小菜单：复制任务编号或回到对话。
func p18MoreMenu(a *App, sl *p18Slot, c Colors, t *Task) {
	p := palette(false)
	item := func(label, iconName string, onClick func()) {
		row := ui.Button("").Style(
			s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(6),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Cursor(s.CursorPointer), kitButtonMotion,
			s.Hover(s.Background(p.Hover())),
		).Label(label).OnClick(onClick)
		row.Children(func() {
			icon(iconName, 14, p.Muted)
			ui.Text(label).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Ink),
			)
		})
	}
	ui.Column().Style(
		s.Position(s.Absolute), s.Top(44), s.Right(8), s.Width(160), s.ZIndex(20),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Radius(kitRadiusInner), s.Padding(6), s.Direction(s.Vertical), s.Gap(2),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.32)}),
	).Children(func() {
		item("复制任务编号", "copy", func() {
			ui.Current().WriteClipboard(t.ID)
			sl.moreOpen.Set(false)
		})
		item("回到对话", "message-square", func() {
			sl.moreOpen.Set(false)
			sl.mode.Set(p18ModeChat)
		})
	})
}

// p18DetailText 是定稿第 18 页任务详情里的验收说明全文（5 条）。
const p18DetailText = "1. 物理隔离 Mio 与项目 Bots，执行会话缩进挂在统筹下方。\n" +
	"2. 遵循 Tone UI v1.3 90/9/1 无框层级，清理嵌套边框卡片。\n" +
	"3. 长按或右键项目 Bot 直接打开 Bot 设置，不占用顶栏。\n" +
	"4. 长输出与长说明使用 72px 渐隐折叠，确保手机端下一区块开头始终可见，不截断关键验收条件与费用限额。\n" +
	"5. 独立审查通过后由站长手动确认热更新，自动保留上一版快照。"

// p18Task 返回共享选中任务：看板/命令面板/详情选中的任务优先，没有选中
// 时回落到样例 #12；演示数据缺失时退回合成的定稿值，避免空指针。
func p18Task(a *App) *Task {
	if a != nil && a.Demo() != nil {
		if t := a.Demo().ActiveTask(); t != nil {
			return t
		}
		if t := a.Demo().Task(p18TaskID); t != nil {
			return t
		}
	}
	return &Task{ID: p18TaskID, Title: "侧栏与看板去杂乱", Status: TaskDoing, Round: 2, Owner: "RoamBlocks 工程 Bot", OwnerID: ContactBotID}
}

// p18TaskStatus 返回状态文字与语义色；与看板、详情共用同一状态映射。
func p18TaskStatus(t *Task) (string, kitTone) {
	label, tone := taskStatusLabel(t)
	return fmt.Sprintf("%s · 第 %d 轮", label, roundAtLeastOne(t.Round)), tone
}

// p18Activity 返回活动记录。任务保持定稿默认（#12 第 2 轮未改动）时用定稿
// 19:31 的记录文字；在别处被退回 / 结案 / 追加记录后改为显示最新一条事件。
func p18Activity(t *Task) (author, tm, text string) {
	author, tm, text = t.Owner, "19:31", "第 2 轮补证已提交，等待验收。"
	if author == "" {
		author = "RoamBlocks 工程 Bot"
	}
	changed := t.Status != TaskDoing || t.Round != 2 || len(t.Timeline) != 14
	if changed && len(t.Timeline) > 0 {
		ev := t.Timeline[len(t.Timeline)-1]
		if ev.Author != "" {
			author = ev.Author
		}
		if ev.Time != "" {
			tm = ev.Time
		}
		if ev.Text != "" {
			text = ev.Text
		}
	}
	return author, tm, text
}

// p18AuthorAvatar 按作者画活动记录头像：Mio 徽记、工程 Bot 符号，其他用 20px 墨色圆徽。
func p18AuthorAvatar(authorID string, size float32, c Colors) {
	switch authorID {
	case ContactMioID:
		avatar(true, size)
	case ContactBotID:
		avatar(false, size)
	default:
		ui.Box().Style(
			s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(c.Ink),
		).Children(func() {
			ui.Text("M").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ground),
			)
		})
	}
}

// p18FoldMask 复现定稿 .fold-mask 的 72px 渐隐遮罩：遮罩覆盖内容高度 h，
// 最后 72 DIP 由实心渐变到透明（h 不超过 72 时整段按 h/72 透明度淡出）。
func p18FoldMask(text string) ui.LinearGradient {
	const (
		maxHeight = float32(256)
		fade      = float32(72)
		lineH     = float32(kitSizeBody) * 1.65
	)
	h := float32(p18DetailLines(text)) * lineH
	if h > maxHeight {
		h = maxHeight
	}
	if h <= 0 {
		h = fade
	}
	if h > fade {
		solid := (h - fade) / h
		return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: s.RGB(0, 0, 0), At: 0},
			{Color: s.RGB(0, 0, 0), At: solid},
			{Color: s.Transparent, At: 1},
		}}
	}
	return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, h/fade), At: 0},
		{Color: s.Transparent, At: 1},
	}}
}

// p18DetailLines 估算验收说明在 360 宽文档流里的行数，用于决定遮罩比例：
// 中日韩字符按 13 DIP，西文按 6.8 DIP，空格按 3.5 DIP，换行符分段。
func p18DetailLines(text string) int {
	const width = float32(360)
	lines, x := 1, float32(0)
	for _, r := range text {
		if r == '\n' {
			lines++
			x = 0
			continue
		}
		var w float32
		switch {
		case r == ' ':
			w = 3.5
		case r >= 0x2E80:
			w = kitSizeBody
		default:
			w = 6.8
		}
		if x+w > width {
			lines++
			x = 0
		}
		x += w
	}
	return lines
}
