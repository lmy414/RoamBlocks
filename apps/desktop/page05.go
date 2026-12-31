package main

// #74 · 第 5 页「内置浏览器与终端入口」。
//
// 定稿：design/mio-ui v12 的 05-server-terminal/05-Server-Terminal.html（1440×900
// 深色）与本机参考实图 5.webp。01 浅色、其余深色，本页固定深色。
//
// #61 提供 52px 工作台栏、可折叠侧栏、主卡片与 328px 右栏卡片；#62 画主区 52px
// 会话标签和右栏 52px 工具页签（看板/历史/浏览器/终端/文件）；本页画主卡片的
// 工程 Bot 对话（定稿消息 + #63 的本地发送消息与底部输入器）和右栏「浏览器」的
// 本地模拟预览；#61 的整窗浮层钩子用来展开全宽预览。
//
// 右栏全部是本地模拟：地址栏、前进后退、刷新、桌面/手机视口、截屏回传、全宽
// 预览和切到安全终端都在内存里完成，不加载网页、不发请求、不打开终端、不读写
// 磁盘。切到安全终端只切换当前会话的右栏工具（#127）。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p05Page      = 5
	p05Title     = "内置浏览器与终端入口"
	p05SessionID = SessionBotMain

	// 定稿几何（05-Server-Terminal.html 的 CSS）。
	p05ChatMaxWidth    = 680
	p05ChatPadTop      = 20
	p05ChatPadH        = 28
	p05ChatPadBot      = 12
	p05ChatGap         = 18
	p05BodyIndent      = 32 // .msg-body padding-inline-start
	p05AvatarSize      = 24 // .msg-head avatar
	p05UserBubbleMax   = 530
	p05TextLineHeight  = 1.55 // .msg-user line-height
	p05ProseLineHeight = 1.65 // .prose line-height
	p05ActionHeight    = 30   // 定稿消息内联 .floating-pill 高
	p05ActionPadH      = 11
	p05ActionRadius    = 7
	p05ActionGap       = 7

	p05BarHeight        = 40 // .br-bar
	p05BarPadH          = 10
	p05ToolButtonSize   = 26 // .br-bar .icon-btn
	p05UrlHeight        = 26 // .url-pill
	p05ViewportPad      = 16 // .br-viewport
	p05PreviewNavH      = 36 // .br-page-nav
	p05PreviewBodyPad   = 18 // .br-page-body
	p05PreviewGap       = 14
	p05RowPadV          = 10 // .br-row padding-block
	p05FooterPadTop     = 12
	p05StatusHeight     = 32 // .br-status-bar
	p05StatusPadH       = 12
	p05MobileMaxW       = 230 // 右栏里的手机视口宽度
	p05FullMobileMaxW   = 390 // 全宽预览里的手机视口宽度
	p05PreviewVersion   = "v0.3.16"
	p05OverlayInset     = 24
	p05OverlayHeaderH   = 52
	p05PreviewTitleSize = 15
)

// 定稿里固定的深色数值（#E4E4E7 正文、#141417 预览底、#19191D 预览页）。
var (
	p05ProseColor    = s.Hex("#E4E4E7")
	p05ViewportColor = s.Hex("#141417")
	p05PreviewColor  = s.Hex("#19191D")
)

// p05Wash 是行、工具栏按钮与预览内控件的 140ms 颜色过渡。
var p05Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// p05PreviewRow 是本地预览页里的一行键值。
type p05PreviewRow struct {
	Label string
	Value string
	OK    bool // 定稿 CLS 行的成功色（--dot-ok）
}

// p05PreviewRoute 是本地模拟预览的一条合成地址；不访问任何真实服务。
type p05PreviewRoute struct {
	Path     string
	Title    string
	Subtitle string
	Rows     []p05PreviewRow
}

// p05Routes 的默认项逐字取自定稿 05，其余是同一份本地演示内容的导航目标。
var p05Routes = []p05PreviewRoute{
	{
		Path:     "127.0.0.1:5173/workbench",
		Title:    "侧栏与分页检查",
		Subtitle: "本地热更新预览 · 仅监听 127.0.0.1",
		Rows: []p05PreviewRow{
			{Label: "侧栏嵌套边框", Value: "0"},
			{Label: "分页条固定底边", Value: "42 px"},
			{Label: "长区块渐隐遮罩", Value: "72 px"},
			{Label: "最小字号核对", Value: "12 px"},
			{Label: "CLS 布局偏移", Value: "0.00", OK: true},
		},
	},
	{
		Path:     "127.0.0.1:5173/workbench/sidebar",
		Title:    "侧栏折叠与导航",
		Subtitle: "本地热更新预览 · 仅监听 127.0.0.1",
		Rows: []p05PreviewRow{
			{Label: "展开宽度", Value: "240 px"},
			{Label: "折叠宽度", Value: "0 px"},
			{Label: "自动折叠断点", Value: "1024 px"},
			{Label: "工作台栏", Value: "52 px"},
			{Label: "CLS 布局偏移", Value: "0.00", OK: true},
		},
	},
	{
		Path:     "127.0.0.1:5173/workbench/terminal",
		Title:    "终端入口与快捷键",
		Subtitle: "本地热更新预览 · 仅监听 127.0.0.1",
		Rows: []p05PreviewRow{
			{Label: "工具页签高度", Value: "30 px"},
			{Label: "安全终端页", Value: "第 09 页"},
			{Label: "终端页签图标", Value: "terminal"},
			{Label: "按键上下文", Value: "不写入聊天"},
			{Label: "CLS 布局偏移", Value: "0.00", OK: true},
		},
	},
}

// p05State 是一个项目的浏览器本地演示状态（#141 按项目隔离）：由
// projectToolsStore 按项目保存，并随 #130 工作台扩展存档。只被右栏预览、
// 整窗全宽浮层和本页动作读取，不触碰真实浏览器或网络；不保存凭据。
type p05State struct {
	rev        *ui.Signal[uint64]
	fullOpen   *ui.Signal[bool] // 全宽预览浮层的独立开关；不触发右栏重建
	route      int              // 当前合成地址在 p05Routes 的下标
	hist       []int            // 本地前进后退历史
	pos        int              // 当前地址在 hist 的下标
	mobile     bool             // 手机视口；默认桌面
	full       bool             // 全宽预览浮层（与 fullOpen 同步，供测试/读取）
	reloads    int              // 本地刷新次数（状态栏展示）
	shots      int              // 本地截屏回传次数
	shotTarget string           // 最近一次截屏目标会话（按项目保留）
	onChange   func()           // 现场修改后通知工作台存储 Touch
}

func newP05State(shotTarget string, onChange func()) *p05State {
	return &p05State{
		rev:        ui.NewSignal(uint64(0)),
		fullOpen:   ui.NewSignal(false),
		hist:       []int{0},
		shotTarget: shotTarget,
		onChange:   onChange,
	}
}

// p05StateFor 返回当前会话所属项目的浏览器现场（#141）。
func p05StateFor(a *App) *p05State {
	if a == nil {
		return newP05State("", nil)
	}
	return projectToolsStoreFor(a).browserFor(projectToolsProjectID(a))
}

func (st *p05State) normalize() {
	if st.rev == nil {
		st.rev = ui.NewSignal(uint64(0))
	}
	if st.fullOpen == nil {
		st.fullOpen = ui.NewSignal(st.full)
	}
	if len(st.hist) == 0 {
		st.hist = []int{0}
		st.pos = 0
	}
	if st.pos < 0 || st.pos >= len(st.hist) {
		st.pos = len(st.hist) - 1
	}
	if st.route < 0 || st.route >= len(p05Routes) {
		st.route = 0
	}
}

func (st *p05State) bump() {
	if st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *p05State) changed() {
	st.bump()
	if st.onChange != nil {
		st.onChange()
	}
}

func (st *p05State) snapshot() *p05BrowserSnapshot {
	if st == nil {
		return nil
	}
	return &p05BrowserSnapshot{
		Route:      st.route,
		Hist:       append([]int(nil), st.hist...),
		Pos:        st.pos,
		Mobile:     st.mobile,
		Reloads:    st.reloads,
		Shots:      st.shots,
		ShotTarget: st.shotTarget,
	}
}

func p05StateFromSnapshot(snap *p05BrowserSnapshot, defaultTarget string, onChange func()) *p05State {
	target := defaultTarget
	if snap == nil {
		return newP05State(target, onChange)
	}
	if snap.ShotTarget != "" {
		target = snap.ShotTarget
	}
	st := newP05State(target, onChange)
	st.route = snap.Route
	st.hist = append([]int(nil), snap.Hist...)
	st.pos = snap.Pos
	st.mobile = snap.Mobile
	st.reloads = snap.Reloads
	st.shots = snap.Shots
	st.normalize()
	return st
}

func (st *p05State) resetTo(defaultTarget string) {
	if st == nil {
		return
	}
	st.route = 0
	st.hist = []int{0}
	st.pos = 0
	st.mobile = false
	st.reloads = 0
	st.shots = 0
	st.shotTarget = defaultTarget
	st.full = false
	if st.fullOpen != nil {
		st.fullOpen.Set(false)
	}
	st.bump()
}

func (st *p05State) queryState() ProjectBrowserState {
	if st == nil {
		return ProjectBrowserState{}
	}
	out := ProjectBrowserState{
		RouteIndex:       st.route,
		Position:         st.pos,
		CanBack:          st.canBack(),
		CanForward:       st.canForward(),
		Mobile:           st.mobile,
		Viewport:         st.viewportLabel(),
		ScreenshotTarget: st.shotTarget,
		Reloads:          st.reloads,
		Shots:            st.shots,
	}
	out.Path = st.routeAt().Path
	for _, i := range st.hist {
		if i >= 0 && i < len(p05Routes) {
			out.History = append(out.History, p05Routes[i].Path)
		}
	}
	return out
}

func (st *p05State) routeAt() p05PreviewRoute {
	if st.route < 0 || st.route >= len(p05Routes) {
		return p05Routes[0]
	}
	return p05Routes[st.route]
}

func (st *p05State) canBack() bool    { return st.pos > 0 }
func (st *p05State) canForward() bool { return st.pos < len(st.hist)-1 }

// navigate 在本地合成地址间跳转，记录前进后退历史；同一地址不重复入栈。
func (st *p05State) navigate(idx int) bool {
	if idx < 0 || idx >= len(p05Routes) || idx == st.route {
		return false
	}
	hist := make([]int, st.pos+1, st.pos+2)
	copy(hist, st.hist[:st.pos+1])
	st.hist = append(hist, idx)
	st.pos = len(st.hist) - 1
	st.route = idx
	st.reloads = 0
	st.changed()
	return true
}

func (st *p05State) back() bool {
	if !st.canBack() {
		return false
	}
	st.pos--
	st.route = st.hist[st.pos]
	st.reloads = 0
	st.changed()
	return true
}

func (st *p05State) forward() bool {
	if !st.canForward() {
		return false
	}
	st.pos++
	st.route = st.hist[st.pos]
	st.reloads = 0
	st.changed()
	return true
}

func (st *p05State) refresh() {
	st.reloads++
	st.changed()
}

func (st *p05State) setMobile(on bool) {
	if st.mobile == on {
		return
	}
	st.mobile = on
	st.changed()
}

func (st *p05State) setFull(on bool) {
	if st.full == on {
		return
	}
	st.full = on
	if st.fullOpen != nil {
		// 独立开关让右栏工具栏按钮不被重建，退出全宽时焦点能还给原按钮。
		st.fullOpen.Set(on)
		return
	}
	st.bump()
}

// viewportLabel 是状态栏展示的模拟视口尺寸。
func (st *p05State) viewportLabel() string {
	if st.mobile {
		return "390×844"
	}
	return "1440×900"
}

func init() {
	registerPage(p05Page, p05Title, p05Draw)
	registerPanel(p05Page, p05DrawPanel)
	registerOverlay(p05Page, p05DrawOverlay)
}

// ---------------------------------------------------------------------------
// 主卡片：工程 Bot 对话

// p05Draw 画第 5 页主卡片顶栏以下的内容：可滚动的工程 Bot 会话和 #63 的底部
// 输入器。定稿示例消息由本页负责，本地新消息与模拟回复由 chatTurns 画在末尾。
func p05Draw(a *App) {
	ui.DynamicOn(func() string {
		_ = a.DemoVersion().Get()
		return workspaceCurrentSessionID(a)
	}, func(sessionID string) {
		if sess := dynamicSessionOf(a); sess != nil && sessionID != p05SessionID {
			drawDynamicSession(a, sess)
			return
		}
		c := palette(false)
		sess := a.Demo().Session(p05SessionID)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(c.Card), s.Font(kitFontSans),
		).Children(func() {
			p05Chat(a, c, sess)
			placeholder := "发消息，@ 或 /"
			if sess != nil && sess.Placeholder != "" {
				placeholder = sess.Placeholder
			}
			composer(a, placeholder)
		})
	})
}

// p05Chat 画可滚动的会话区（.chat-scroll）：左右 28、上 20、下 12，内容列最大
// 宽 680 居中，块间距 18。
func p05Chat(a *App, c Colors, sess *Session) {
	sessionID := SessionBotMain
	if sess != nil && sess.ID != "" {
		sessionID = sess.ID
	}
	sessionChatScroll(a, sessionID, ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(p05ChatPadTop), s.PaddingLeft(p05ChatPadH),
		s.PaddingRight(p05ChatPadH), s.PaddingBottom(p05ChatPadBot),
	).Label("RoamBlocks 工程 Bot 会话")).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p05ChatMaxWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(p05ChatGap),
		).Children(func() {
			p05SeedMessages(a, c, sess)
			chatTurns(a)
		})
	})
}

// p05SeedMessages 画本页的定稿示例消息（OriginSeed 且编号以 m05- 开头）。
// 05/09/17 共用 bot-main 会话，各页只画自己的定稿消息；新发消息和模拟回复由
// chatTurns 统一画在会话末尾。
func p05SeedMessages(a *App, c Colors, sess *Session) {
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m == nil || m.Origin != OriginSeed || !strings.HasPrefix(m.ID, "m05-") {
			continue
		}
		p05SeedMessage(a, c, sess, m)
	}
}

func p05SeedMessage(a *App, c Colors, sess *Session, m *Message) {
	if m.FromUser {
		p05UserBubble(c, p05MessageText(m))
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			p05Avatar(a, sess, p05AvatarSize)
			ui.Text(m.Author).Style(p05Type(kitSizeBody, s.Medium, c.Ink), s.NoWrap(true))
			ui.Text(m.Time).Style(
				p05Type(kitSizeCaption, s.Regular, c.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true),
			)
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingLeft(p05BodyIndent), s.Gap(10),
		).Children(func() {
			for _, b := range m.Blocks {
				p05Block(a, c, b)
			}
		})
	})
}

// p05MessageText 拼接消息里的正文块，用户气泡只展示正文。
func p05MessageText(m *Message) string {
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

// p05UserBubble 画右对齐的站长消息（.msg-user-wrap / .msg-user）：78% 最大宽、
// 浅色叠加底、12px 圆角、内边距 10×14。
func p05UserBubble(c Colors, text string) {
	if text == "" {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End),
	).Children(func() {
		ui.Text(text).Selectable().Style(
			s.MaxWidth(p05UserBubbleMax), s.Background(c.Elevated), s.Padding(10, 14), s.Radius(12),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(p05TextLineHeight), s.TextColor(c.Ink),
		)
	})
}

// p05Avatar 画消息作者头像：联系人 Avatar 为 "mio" 用 Mio 头像，其余用工程 Bot
// 头像（#59 的 avatar 无返回值，直接加到当前父节点）。
func p05Avatar(a *App, sess *Session, size float32) {
	mio := false
	if sess != nil {
		if ct := a.Demo().Contact(sess.ContactID); ct != nil {
			mio = ct.Avatar == "mio" || ct.Kind == ContactKindMio
		}
	}
	avatar(mio, size)
}

func p05Block(a *App, c Colors, b Block) {
	switch b.Kind {
	case BlockToolRow:
		p05ToolRow(c, b)
	case BlockProse:
		p05Prose(c, b.Text)
	case BlockActions:
		p05Actions(a, c, b.Actions)
	default:
		if b.Text != "" {
			ui.Text(b.Text).Style(p05Type(kitSizeBody, s.Regular, c.Ink))
		}
	}
}

// p05ToolRow 画折叠的工具调用行（.tool-row）：14px 图标、等宽命令、右侧结果与
// 右向箭头；最小高 30、内边距 4×8、圆角 6、悬停浅色底。定稿该行是折叠态且没有
// 可展开内容，本页只还原行外观。
func p05ToolRow(c Colors, b Block) {
	ui.Row().Style(
		s.Width(s.Fill), s.MinHeight(30), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.Radius(6), s.Background(s.Transparent), p05Wash,
		s.Hover(s.Background(c.Hover())),
	).Children(func() {
		iconName := b.Icon
		if iconName == "" {
			iconName = "globe"
		}
		icon(iconName, 14, c.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Muted), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
		)
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(
					p05Type(kitSizeCaption, s.Regular, c.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true),
				)
			}
			icon("chevron-right", 13, c.Subtle)
		})
	})
}

// p05Prose 画正文（.prose）：13px、行高 1.65、深色正文色 #E4E4E7；句子里的
// sudo 按定稿排成行内代码（等宽 12px、6% 浅色底、4px 圆角、1×5 内边距）。
func p05Prose(c Colors, text string) {
	if text == "" {
		return
	}
	codeStyle := s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
		s.Background(c.Veil(0.06)), s.Padding(1, 5), s.Radius(4),
	)
	ui.RichText(func() {
		rest := text
		const code = "sudo"
		for rest != "" {
			idx := strings.Index(rest, code)
			if idx < 0 {
				ui.Text(rest)
				break
			}
			if idx > 0 {
				ui.Text(rest[:idx])
			}
			ui.Text(code).Style(codeStyle)
			rest = rest[idx+len(code):]
		}
	}).Style(
		s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		s.LineHeight(p05ProseLineHeight), s.TextColor(proseInkFor(c)),
	)
}

// p05Actions 画消息底部的内联动作按钮行（定稿 .floating-pill 覆写圆角 7、高 30、
// 左右内边距 11）：第一个「切到安全终端」文字用一级文字色，点击只切换当前会话
// 的右栏工具；第二个「全宽打开浏览器」打开本地全宽预览浮层。
func p05Actions(a *App, c Colors, actions []BlockAction) {
	if len(actions) == 0 {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(8), s.PaddingTop(2),
	).Children(func() {
		for i, act := range actions {
			act := act
			p05ActionPill(a, c, act, i == 0)
		}
	})
}

func p05ActionPill(a *App, c Colors, act BlockAction, strong bool) {
	fg := c.Muted
	iconCol := c.Muted
	if strong {
		fg = c.Ink
		iconCol = c.Ink
	}
	el := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(p05ActionGap),
		s.Height(p05ActionHeight), s.NoShrink(true),
		s.PaddingLeft(p05ActionPadH), s.PaddingRight(p05ActionPadH), s.Radius(p05ActionRadius),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Regular), s.TextColor(fg),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28)), s.TextColor(c.Ink)),
		s.Pressed(s.Scale(0.96)),
	)).Role(ui.RoleButton).Focusable().Label(act.Label).OnClick(func() {
		p05ActionClick(a, act)
	})
	el.Children(func() {
		iconName := act.Icon
		if iconName == "" {
			iconName = "expand"
		}
		icon(iconName, 13, iconCol)
		ui.Text(act.Label).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(fg), s.NoWrap(true),
		)
	})
}

func p05ActionClick(a *App, act BlockAction) {
	st := p05StateFor(a)
	switch {
	case act.Icon == "terminal" || strings.Contains(act.Label, "终端"):
		p05OpenTerminal(a, st)
	case act.Icon == "expand" || strings.Contains(act.Label, "全宽"):
		st.setFull(true)
	}
}

// p05OpenTerminal 把当前会话的右栏切到安全终端工具（#127）：不切换主页面、
// 会话、消息或草稿，也不打开真实终端或 PTY。
func p05OpenTerminal(a *App, st *p05State) {
	if st != nil {
		st.setFull(false)
	}
	projectToolsSelectTool(a, PaneTerminal)
}

// ---------------------------------------------------------------------------
// 右栏：本地模拟预览（#62 已画右栏 52px 工具页签）

// p05DrawPanel 是 registerPanel(5, …) 注册的右栏内容，画在 #62 的 52px 工具页签
// 之下：地址工具栏、模拟预览页和底部状态栏。独立右栏按工具复用本面板，不要求
// 当前页为 05（#127）。
func p05DrawPanel(a *App) {
	st := p05StateFor(a)
	c := palette(false)
	ui.Dynamic(func() {
		_ = st.rev.Get()
		p05PanelBody(a, st, c)
	})
}

func p05PanelBody(a *App, st *p05State, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(c.Card),
	).Children(func() {
		p05BrowserBar(a, st, c, false)
		p05Viewport(a, st, c, false)
		p05StatusBar(a, st, c)
	})
}

// p05BrowserBar 画地址工具栏（.br-bar）：高 40、左右 10、底部细线、间距 4。
// 前进/后退按本地历史启用；刷新只累加本地计数；桌面/手机切换视口；相机把
// 本地模拟截屏回传到会话；非全宽右栏的全宽按钮打开整窗全宽预览（全宽内只由
// 顶栏「退出全宽」关闭）。
func p05BrowserBar(a *App, st *p05State, c Colors, full bool) {
	// 全宽浮层里的工具按钮不带悬停提示层：键盘焦点上的提示层会先吞掉 Esc，
	// 让浮层不能一次关闭；名称仍由 Label 暴露给辅助技术。
	tip := !full
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p05BarHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.PaddingLeft(p05BarPadH), s.PaddingRight(p05BarPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		p05ToolbarButton("后退", "arrow-left", 14, false, !st.canBack(), tip, func() { st.back() })
		p05ToolbarButton("前进", "arrow-right", 14, false, !st.canForward(), tip, func() { st.forward() })
		p05ToolbarButton("刷新", "rotate-ccw", 13, false, false, tip, func() { st.refresh() })
		p05UrlPill(a, st, c)
		p05ToolbarButton("桌面视口", "monitor", 14, !st.mobile, false, tip, func() { st.setMobile(false) })
		p05ToolbarButton("手机视口", "smartphone", 14, st.mobile, false, tip, func() { st.setMobile(true) })
		p05ToolbarButton("截屏发给对话", "camera", 14, false, false, tip, func() { p05Screenshot(a, st) })
		if !full {
			// 非全宽右栏保留定稿的「全宽打开」；全宽浮层里只由顶栏
			// 「退出全宽」关闭，不再放一个点了没反应的入口。
			p05ToolbarButton("全宽打开", "expand", 14, false, false, tip, func() { st.setFull(true) })
		}
	})
}

// p05ToolbarButton 是 .br-bar 里的 26×26 图标按钮：无底色，悬停浅色叠加，激活
// 或选中时用选中叠加与一级文字色，禁用时降低不透明度且不响应点击。
func p05ToolbarButton(label, iconName string, iconSize float32, active, disabled, tip bool, onClick func()) ui.Element {
	c := palette(false)
	fg := c.Muted
	bg := s.Transparent
	hoverBg := c.Hover()
	if active {
		fg = c.Ink
		bg = c.Active()
		hoverBg = c.Active()
	}
	attrs := []s.Attr{
		s.Width(p05ToolButtonSize), s.Height(p05ToolButtonSize), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(bg), s.Cursor(s.CursorPointer), p05Wash,
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Background(c.Active()), s.Scale(0.96)),
	}
	if disabled {
		attrs = append(attrs, s.Opacity(0.35), s.Cursor(s.CursorDefault))
	}
	el := ui.Box().Style(s.Of(attrs...)).Role(ui.RoleButton).Focusable().
		Label(label).Checked(active).Disabled(disabled)
	if tip {
		el = el.Tooltip(label)
	}
	if !disabled && onClick != nil {
		el = el.OnClick(onClick)
	}
	el.Children(func() {
		icon(iconName, iconSize, fg)
	})
	return el
}

// p05UrlPill 画地址胶囊（.url-pill）：等宽 12px、6px 圆角、4% 浅色底；点击弹出
// 本地合成地址菜单，选择后写入本地历史。地址按可用宽度截断，避免挤压工具栏。
func p05UrlPill(a *App, st *p05State, c Colors) {
	path := st.routeAt().Path
	el := ui.Box().Style(s.Of(
		s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(p05UrlHeight),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.PaddingLeft(10), s.PaddingRight(10), s.Radius(6),
		s.Background(c.Veil(0.04)), s.Cursor(s.CursorPointer), p05Wash,
		s.Hover(s.Background(c.Veil(0.07))),
	)).Role(ui.RoleButton).Focusable().Label("地址："+path).
		PopoverMenuButton(func(m *ui.Menu) {
			for i, route := range p05Routes {
				i, route := i, route
				m.Item(route.Path).Subtitle(route.Title).Checked(st.route == i).OnClick(func() {
					st.navigate(i)
				})
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Offset: 6}})
	el.Children(func() {
		icon("globe", 12, c.Muted)
		ui.Text(path).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
		)
	})
}

// p05Viewport 画预览区（.br-viewport）：#141417 底、内边距 16；手机视口时把
// 预览页收窄居中，右栏 230、全宽 390，用来演示响应式排版。
func p05Viewport(a *App, st *p05State, c Colors, full bool) {
	maxW := float32(0)
	if st.mobile {
		if full {
			maxW = p05FullMobileMaxW
		} else {
			maxW = p05MobileMaxW
		}
	}
	viewportBG := p05ViewportColor
	previewBG := p05PreviewColor
	if c.IsLight() {
		viewportBG = c.Well
		previewBG = c.Card
	}
	ui.Box().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Background(viewportBG), s.Padding(p05ViewportPad),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Direction(s.Horizontal), s.Align(s.Stretch), s.Justify(s.Center),
		).Children(func() {
			attrs := []s.Attr{
				s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
				s.Background(previewBG), s.Radius(8),
				s.BorderWidth(1), s.BorderColor(c.Line), s.Overflow(s.Clip),
			}
			if maxW > 0 {
				attrs = append(attrs, s.MaxWidth(maxW))
			}
			ui.Column().Style(s.Of(attrs...)).Children(func() {
				p05PreviewPage(c, st.routeAt())
			})
		})
	})
}

func p05PreviewPage(c Colors, route p05PreviewRoute) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p05PreviewNavH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.PaddingLeft(14), s.PaddingRight(14),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
		).Children(func() {
			avatar(true, 16)
			ui.Text("Mio Preview").Style(
				p05Type(kitSizeCaption, s.Medium, c.Ink), s.NoWrap(true),
			)
		})
		ui.Text(p05PreviewVersion).Style(
			p05Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
		)
	})
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Padding(p05PreviewBodyPad), s.Gap(p05PreviewGap), s.Overflow(s.Clip),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(3)).Children(func() {
			ui.Text(route.Title).Style(
				s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(p05PreviewTitleSize)), s.FontWeight(s.Semibold),
				s.TextColor(c.Ink), s.MaxLines(1), s.Ellipsis("…"),
			)
			ui.Text(route.Subtitle).Style(
				s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				s.MaxLines(1), s.Ellipsis("…"),
			)
		})
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			for i, row := range route.Rows {
				p05PreviewRowView(c, row, i == len(route.Rows)-1)
			}
		})
		ui.Spacer()
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.PaddingTop(p05FooterPadTop), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Text("状态正常").Style(
				p05Type(kitSizeCaption, s.Regular, c.Subtle), s.NoWrap(true),
			)
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			).Children(func() {
				ui.Text("外部打开").Style(
					p05Type(kitSizeCaption, s.Regular, c.Muted), s.NoWrap(true),
				)
				icon("external-link", 12, c.Muted)
			})
		})
	})
}

func p05PreviewRowView(c Colors, row p05PreviewRow, last bool) {
	attrs := []s.Attr{
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.PaddingTop(p05RowPadV), s.PaddingBottom(p05RowPadV), s.Gap(8),
	}
	if !last {
		attrs = append(attrs, s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line))
	}
	valueColor := c.Muted
	if row.OK {
		valueColor = kitToneColor(false, kitToneOK)
	}
	ui.Row().Style(s.Of(attrs...)).Children(func() {
		ui.Text(row.Label).Style(p05Type(kitSizeCaption, s.Regular, c.Ink), s.NoWrap(true))
		ui.Text(row.Value).Style(
			p05Type(kitSizeCaption, s.Regular, valueColor), s.FontFeatures("tnum"), s.NoWrap(true),
		)
	})
}

// p05StatusBar 画底部状态栏（.br-status-bar）：高 32、左右 12、顶部分隔线；
// 左侧显示本地预览与视口尺寸（刷新后追加「已刷新」），右侧是切到安全终端的快捷键入口。
func p05StatusBar(a *App, st *p05State, c Colors) {
	status := "本地预览 · " + st.viewportLabel()
	if st.reloads > 0 {
		status += " · 已刷新"
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p05StatusHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.PaddingLeft(p05StatusPadH), s.PaddingRight(p05StatusPadH),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(status).Style(
			p05Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
		)
		chip := ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.NoShrink(true),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer), p05Wash,
			s.Hover(s.TextColor(c.Ink)),
		)).Role(ui.RoleButton).Focusable().Label("切至安全终端").OnClick(func() {
			p05OpenTerminal(a, st)
		})
		chip.Children(func() {
			icon("terminal", 12, c.Muted)
			ui.Text("切至安全终端").Style(
				p05Type(kitSizeCaption, s.Regular, c.Muted), s.NoWrap(true),
			)
		})
	})
}

// p05Screenshot 把一次本地模拟截屏回传到当前活动会话（#127）：追加一条站长
// 消息和一条本地模拟回复，明确标注「本地模拟截屏」，不渲染真实画面、不联网、
// 不上传，也不改动草稿。
func p05Screenshot(a *App, st *p05State) {
	if st == nil {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	projectID := projectToolsProjectID(a)
	sessionID := projectToolsActiveSessionID(a)
	// 确保模拟截屏发回当前会话；当前会话不可用时退回本项目保留的截屏目标。
	if sessionID == "" || d.Session(sessionID) == nil || projectToolsKeyForSession(d, sessionID) != projectID {
		if st.shotTarget != "" && d.Session(st.shotTarget) != nil &&
			projectToolsKeyForSession(d, st.shotTarget) == projectID {
			sessionID = st.shotTarget
		} else {
			return
		}
	}
	st.shots++
	st.shotTarget = sessionID
	st.changed()
	route := st.routeAt()
	device := "桌面 1440×900"
	if st.mobile {
		device = "手机 390×844"
	}
	note := fmt.Sprintf("[本地模拟截屏] %s · %s", route.Path, device)
	d.AppendMessage(sessionID, &Message{
		Origin:   OriginUser,
		FromUser: true,
		Author:   "站长",
		Time:     "刚刚",
		Blocks:   []Block{{Kind: BlockProse, Text: note}},
	})
	d.AppendMockReply(sessionID, fmt.Sprintf(
		"收到本地模拟截屏（%s · %s），已在本地核对边距和折叠点，没有联网或上传。", route.Path, device))
}

// ---------------------------------------------------------------------------
// 整窗全宽预览（#61 registerOverlay）

// p05DrawOverlay 是 registerOverlay(5, …) 注册的整窗浮层：只在本地全宽状态打开时
// 出现。它在独立的 Modal 层里盖住外壳并复用同一套地址工具栏、预览区和状态栏，
// 下层聊天输入与按钮因此对键盘、指针和辅助技术都不可达；Esc、关闭按钮或
// Ctrl+K 退出，焦点还给打开它的控件。
//
// 源码依据（MyGo 固定 e7379af5，vendor/mygo）：ui.Overlay 建填充层
// （ui/overlay.go Overlay/pushLayer）、Element.Modal 与 OverlayShortcut
// （ui/inputmore.go）负责焦点圈定/快捷键和还焦（ui/layer.go popLayer），
// accessibility 只从 topModal 起读（ui/access.go accessTreeIn）。细节见 docs/05.md。
func p05DrawOverlay(a *App) {
	st := p05StateFor(a)
	ui.Show(func() bool {
		if st.fullOpen != nil {
			return st.fullOpen.Get()
		}
		_ = st.rev.Get()
		return st.full
	}, func() {
		ui.Overlay(func() {
			p05OverlayModal(a, st)
		})
	})
}

func p05OverlayModal(a *App, st *p05State) {
	// #147 全宽预览是模态层，按当前快捷键绑定先收起浮层再打开命令面板。
	shortcutBind(a, shortcutActionOpenPalette, func() {
		st.setFull(false)
		a.openPalette()
	})
	c := palette(false)
	root := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
	)).Modal().Role(ui.RoleDialog).Label("Mio Preview · 全宽预览").
		OverlayShortcut(0, ui.KeyEscape, func() { st.setFull(false) })
	root.Children(func() {
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(s.RGBA(0, 0, 0, 0.55)),
		))
		ui.Dynamic(func() {
			_ = st.rev.Get()
			if !st.full {
				return
			}
			ui.Column().Style(s.Of(
				s.Position(s.Absolute),
				s.Top(p05OverlayInset), s.Right(p05OverlayInset),
				s.Bottom(p05OverlayInset), s.Left(p05OverlayInset),
				s.Direction(s.Vertical), s.Background(c.Card), s.Radius(kitRadiusCard),
				s.BorderWidth(1), s.BorderColor(c.Strong), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.5)}),
			)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill), s.Height(p05OverlayHeaderH), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
					s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
				).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
					).Children(func() {
						icon("expand", 14, c.Muted)
						ui.Text("Mio Preview · 全宽预览").Style(
							p05Type(kitSizeBody, s.Medium, c.Ink), s.NoWrap(true),
						)
						ui.Text(st.routeAt().Path).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
							s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
						)
					})
					kitIconButton(false, false, "退出全宽", func() { st.setFull(false) }, func() {
						icon("x", 16, c.Muted)
					})
				})
				p05BrowserBar(a, st, c, true)
				p05Viewport(a, st, c, true)
				p05StatusBar(a, st, c)
			})
		})
	})
}

// p05Type 组合字号、字重和文字色，供本页没有专用 kit 样式的小文本使用。
func p05Type(size float32, weight s.Weight, color s.Color) s.Attr {
	return s.Of(s.Font(kitFontSans), s.FontSize(kitFont(size)), s.FontWeight(weight), s.TextColor(color))
}
