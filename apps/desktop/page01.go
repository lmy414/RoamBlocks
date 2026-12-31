package main

// 第 1 页「Mio · 工具调用与无框看板」（#71）。
//
// 定稿：design/mio-ui v12 的 01-bunny-main-light/01-Bunny-Main-Light.html 与
// 本机参考实图 1.webp（1440×900，浅色）。#61 提供外壳与 Inset 双卡片，#62 提供
// 主区顶栏与右栏工具标签，#63 提供输入器与本地新增消息，本页只画：
//
//   - 主区（浅色）：Mio 主会话的定稿消息（站长提问、工具步骤、可展开的工具
//     输出、上下文压缩提示、统筹会话入口、正文与复制/重试）；
//   - 底部运行中浮条（展开正在进行的任务）与 #63 的输入器；
//   - 右栏：任务 #12 的看板摘要（标题可进详情、关联会话、负责人/关联/完成
//     标准、活动时间线、底部本地备注）。
//
// 数据全部来自 #60 的 a.Demo()：发送、停止、补充备注、打开任务/会话都写同一份
// 本地演示状态，不读写任何真实会话、服务、文件或网络。页面 08 会用 DrawPage(1)
// 把本页作为暗色背景绘制，所以所有色板都按 a.Page()==1 选择：只有当前路由确实
// 是 01 时用浅色，其余（含 08 背景）用深色。

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(1, "Mio · 工具调用与无框看板", p01Draw)
	registerPanel(1, p01DrawPanel)
}

const (
	// p01ChatWidth 是聊天列的最大宽度（定稿 .chat-col max-width:680px）。
	p01ChatWidth = 680
	// p01UserBubbleMax 是站长气泡的最大宽度（680 的 78%）。
	p01UserBubbleMax = 530
	// p01ToolFoldHeight 是折叠工具输出的最大高度（定稿 inline max-height:126px）。
	p01ToolFoldHeight = 126
	// p01SummaryFoldHeight 是右栏「完成标准」折叠态的 max-height:92px。
	p01SummaryFoldHeight = 92
	// p01FoldFade 是定稿 .fold-mask 在底部的 72px 渐隐窗口。
	p01FoldFade = 72
	// p01InitialEvents 是右栏活动时间线默认显示的头两条。
	p01InitialEvents = 2
	// p01TaskID 是 01 页右栏对应的任务；会话未记录的 TaskID 时回落到它。
	p01TaskID = "#12"
)

// p01RetryReply 是本地「重试」追加的模拟回复正文。它明确说明只是前端演示，
// 不连接真实模型，与定稿的合成数据边界一致。
const p01RetryReply = "本地模拟重试：仅追加演示回复，未连接真实模型，也不会改动真实会话或文件。"

// p01ExtraToolOutput 是定稿工具块「展开全部输出（剩余 24 行）」对应的 24 行
// 本地合成检查明细：测试项、尺寸与结果均为前端演示数据，不来自真实项目或命令。
var p01ExtraToolOutput = []string{
	"PASS  sidebar  row height 36px, touch row 44px",
	"PASS  sidebar  nested indent 21px + 10px rule",
	"PASS  sidebar  fold 240px -> 0px in 580ms",
	"PASS  sidebar  folded state ignores focus and Tab",
	"PASS  panels   tab height 30px, radius 9px",
	"PASS  panels   close button 24px hit area",
	"PASS  panels   long title truncated at 328px pane",
	"PASS  tabs     session label truncated at 200px max",
	"PASS  overflow 1024×768 / 1280×720 / 1366×768 / 1920×1080 / 2560×1440  no page scroll, 0 clipped controls",
	"PASS  overflow 390×844 mobile drawer 84vw, max 360px",
	"PASS  layout   main card min 560px with pane open",
	"PASS  layout   pane floats over stage below 560px main",
	"PASS  focus    ring 2px, offset -2px, visible on 14 controls",
	"PASS  focus    Esc closes overlay and restores prior focus",
	"PASS  contrast body ink #F4F4F5 on #141416 passes AA",
	"PASS  contrast muted #B4B4BC on #141416 passes AA",
	"PASS  contrast subtle #8E8E96 on #141416 passes AA",
	"PASS  motion   hover wash 140ms ease, press scale 0.96",
	"PASS  motion   reduced motion fades 150ms, no transform",
	"PASS  icons    Kubai Line 24px viewBox, 1.5px stroke",
	"PASS  icons    42 symbols resolved, 0 missing glyphs",
	"PASS  avatar   Mio 88% portrait on 96px source, 1px ring",
	"PASS  avatar   engineering bot 32px vector, 16px radius",
	"PASS  history  pager 42px fixed, 25 rows per page",
}

// p01ToolLines 返回工具块要显示的完整输出：定稿记录的 Output 行加 MoreLines 行
// 本地合成检查明细。
func p01ToolLines(b Block) []string {
	lines := make([]string, 0, len(b.Output)+len(p01ExtraToolOutput))
	lines = append(lines, b.Output...)
	if b.MoreLines > 0 {
		n := min(b.MoreLines, len(p01ExtraToolOutput))
		lines = append(lines, p01ExtraToolOutput[:n]...)
	}
	return lines
}

// p01ToolMask 是工具输出折叠态的 72px 底部渐隐（定稿 .fold-mask，
// mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%)）。
var p01ToolMask = ui.LinearGradient{
	Angle: 180,
	Stops: []ui.GradientStop{
		{Color: s.RGB(0, 0, 0), At: 0},
		{Color: s.RGB(0, 0, 0), At: float32(p01ToolFoldHeight-p01FoldFade) / float32(p01ToolFoldHeight)},
		{Color: s.Transparent, At: 1},
	},
}

// p01SummaryMask 是右栏完成标准折叠态的同一 72px 渐隐，折叠高度 92。
var p01SummaryMask = ui.LinearGradient{
	Angle: 180,
	Stops: []ui.GradientStop{
		{Color: s.RGB(0, 0, 0), At: 0},
		{Color: s.RGB(0, 0, 0), At: float32(p01SummaryFoldHeight-p01FoldFade) / float32(p01SummaryFoldHeight)},
		{Color: s.Transparent, At: 1},
	},
}

// p01Wash 是定稿 140ms 的底色与文字色过渡（hover / active / 折叠按钮）。
var p01Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// p01State 是本页的本地交互状态，挂在 App.Local("page01") 上，切页后保留。
type p01State struct {
	note        *ui.Signal[string] // 右栏底部「添加备注…」的草稿
	descOpen    *ui.Signal[bool]   // 完成标准是否展开
	eventsAll   *ui.Signal[bool]   // 活动时间线是否已显示全部
	runningOpen *ui.Signal[bool]   // 运行中浮条的任务弹层
	toolOpen    map[string]*ui.Signal[bool]
	popOpen     map[string]*ui.Signal[bool]
}

func p01StateOf(a *App) *p01State {
	st, _ := a.Local("page01", func() any {
		return &p01State{
			note:        ui.NewSignal(""),
			descOpen:    ui.NewSignal(false),
			eventsAll:   ui.NewSignal(false),
			runningOpen: ui.NewSignal(false),
			toolOpen:    map[string]*ui.Signal[bool]{},
			popOpen:     map[string]*ui.Signal[bool]{},
		}
	}).(*p01State)
	return st
}

// p01BlockOpen 返回某个工具块输出是否展开的信号，第一次用到时创建。
func (st *p01State) blockOpen(key string) *ui.Signal[bool] {
	if sig, ok := st.toolOpen[key]; ok {
		return sig
	}
	sig := ui.NewSignal(false)
	st.toolOpen[key] = sig
	return sig
}

// p01Popover 返回某个步骤/工具行弹层是否打开的信号。
func (st *p01State) popover(key string) *ui.Signal[bool] {
	if sig, ok := st.popOpen[key]; ok {
		return sig
	}
	sig := ui.NewSignal(false)
	st.popOpen[key] = sig
	return sig
}

// p01Draw 画第 1 页主区：浅色对话流与底部输入器。外层 Dynamic 只订阅当前页
// （决定浅/深色板，并让同时用 DrawPage(1) 的 08 页得到深色背景）；消息、输入器
// 与浮条各自绑定所需信号，输入草稿时不会重建输入框。
func p01Draw(a *App) {
	ui.Dynamic(func() {
		light := a.Page() == 1
		p := palette(light)
		st := p01StateOf(a)
		sess := a.Demo().Session(SessionMioMain)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(p.Card), s.MinHeight(0),
		).Children(func() {
			p01Chat(a, light, p, st)
			p01Dock(a, sess, light, p, st)
		})
	})
	ui.Dynamic(func() {
		chatMemoryDialog(a, a.Page() == 1)
	})
}

// p01Chat 是可滚动对话区：680 宽的居中列内先画定稿消息，再调用 #63 的
// chatTurns 画本地新发送的站长消息与模拟回复。
func p01Chat(a *App, light bool, p Colors, st *p01State) {
	memoryRevealWatch(a)
	sessionChatScroll(a, SessionMioMain, ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(20, 28, 12),
	).Label("对话消息")).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(18),
		).Children(func() {
			if sess := a.Demo().Session(SessionMioMain); sess != nil {
				for _, m := range sess.Messages {
					if m == nil || m.Origin != OriginSeed {
						continue
					}
					p01SeedMessage(a, m, light, p, st)
				}
			}
			chatTurns(a)
		})
	})
}

// p01Dock 是底部输入区：运行中浮条在上、#63 输入器在下，保留定稿
// .composer-dock 的 8px 顶部内边距与 8px 间距（输入器自带 16px 底部内边距与
// 左右 28px 边距）。
func p01Dock(a *App, sess *Session, light bool, p Colors, st *p01State) {
	placeholder := "发消息，@ 或 /"
	if sess != nil && sess.Placeholder != "" {
		placeholder = sess.Placeholder
	}
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.PaddingTop(8), s.Gap(8),
	).Children(func() {
		p01RunningPill(a, light, p, st)
		chatMemoryDock(a, light)
		composer(a, placeholder)
	})
}

// p01RunningPill 是「2 个运行中」浮条：计数来自 Demo 的进行中任务（工程 Bot
// 初始 #12、#16）。点击展开任务列表，点任务进入详情 11。
func p01RunningPill(a *App, light bool, p Colors, st *p01State) {
	ui.DynamicOn(func() int {
		a.DemoVersion().Get()
		return a.Demo().BackgroundRunningCount()
	}, func(count int) {
		if count <= 0 {
			return
		}
		open := st.runningOpen
		label := fmt.Sprintf("%d 个运行中", count)
		btn := ui.ButtonBase().Label(label).OnClick(func() { open.Set(!open.Peek()) })
		btn.Style(
			kitPillStyle(light),
			s.Cursor(s.CursorPointer), p01Wash,
			s.Hover(s.BorderColor(p.Strong), s.Background(p.Elevated)),
			s.Pressed(s.Scale(0.98)),
		)
		btn.Children(func() {
			kitSpinRing()
			p01Shimmer(label, p, false)
			ui.Show(open, func() {
				icon("chevron-down", 13, p.Muted)
			}, func() {
				icon("chevron-up", 13, p.Muted)
			})
		})
		ui.Popover(btn, open, func(panel ui.Element) {
			p01RunningPanel(a, open, p, panel)
		}, ui.Placement{Side: ui.SideTop, Offset: 8})
	})
}

// p01RunningPanel 是运行中浮条展开的任务列表，读 Demo 的进行中任务并随
// DemoVersion 更新；每行可打开任务详情 11。
func p01RunningPanel(a *App, open *ui.Signal[bool], p Colors, panel ui.Element) {
	panel.Role(ui.RoleDialog).Label("运行中的任务")
	panel.Style(
		s.Width(288), s.Padding(8), s.Radius(10), s.Gap(2),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.35)}),
	)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		tasks := d.BackgroundRunningTasks()
		ui.Text("运行中的任务").Style(
			s.Padding(4, 6), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		if len(tasks) == 0 {
			ui.Text("当前没有进行中的任务。").Style(
				s.Padding(6, 8), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.LineHeight(1.5), s.TextColor(p.Muted),
			)
			return
		}
		for _, t := range tasks {
			t := t
			row := ui.ButtonBase().Label("打开运行中任务 " + t.ID).OnClick(func() {
				open.Set(false)
				d.OpenTask(t.ID)
				a.GoTo(11)
			})
			row.Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.Start), s.Gap(8),
				s.Padding(6, 8), s.Radius(8), s.Background(s.Transparent),
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), p01Wash,
				s.Hover(s.Background(p.Hover())),
				s.Pressed(s.Background(p.Active())),
			).Children(func() {
				kitSpinRing()
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
					ui.Text(t.ID+" "+t.Title).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(p.Ink), s.SingleLine(true),
					)
					ui.Text(t.SessionLabel).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.LineHeight(1.5), s.TextColor(p.Subtle), s.SingleLine(true),
					)
				})
				icon("chevron-right", 13, p.Subtle)
			})
		}
	})
}

// p01Shimmer 是进行中文字的 2.4s 扫光（定稿 .live-shimmer）：在二级与一级
// 文字色之间往复；减少动态时 ui.Loop 停在初始值。
func p01Shimmer(text string, p Colors, tnum bool) ui.Element {
	wave := ui.Loop(2400*time.Millisecond, ui.Linear)
	attrs := []s.Attr{
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(func() s.Color {
			k := 1 - math.Abs(2*float64(wave.Get())-1)
			return p.Muted.Mix(p.Ink, float32(k))
		}),
	}
	if tnum {
		attrs = append(attrs, s.FontFeatures("tnum"))
	}
	return ui.Text(text).Style(attrs...)
}

// p01SeedMessage 画一条定稿示例消息：站长气泡右对齐，Mio 回复带 24px 头像、
// 作者与时间，正文左缩进 32。
func p01SeedMessage(a *App, m *Message, light bool, p Colors, st *p01State) {
	if m.FromUser {
		text := p01MessageProse(m)
		if text == "" {
			return
		}
		focused := memoryFocusSignal(a).Get() == m.ID
		reveal := memoryRevealPending(a, m.ID)
		col := ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6), s.Align(s.End)).Children(func() {
			ui.Text(text).Selectable().Style(
				s.MaxWidth(p01UserBubbleMax), s.Background(p.Elevated), s.TextColor(p.Ink),
				s.Padding(10, 14), s.Radius(12), s.Font(kitFontSans),
				s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.55),
			)
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				if focused {
					memorySourceBadge(light)
				}
				chatMemoryActionButton(a, light, m, SessionMioMain)
			})
		})
		if reveal {
			col.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		}
		return
	}
	reveal := memoryRevealPending(a, m.ID)
	col := ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		focused := memoryFocusSignal(a).Get() == m.ID
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			avatar(m.Author == "Mio", 24)
			ui.Text(m.Author).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Ink),
			)
			ui.Text(m.Time).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Subtle), s.FontFeatures("tnum"),
			)
			if focused {
				memorySourceBadge(light)
			}
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10), s.PaddingLeft(32),
		).Children(func() {
			for i, b := range m.Blocks {
				key := m.ID + ":" + strconv.Itoa(i)
				switch b.Kind {
				case BlockDuration:
					p01StepLink(a, m, b, key, light, p, st)
				case BlockToolRow:
					p01ToolRow(a, b, key, light, p, st)
				case BlockToolBlock:
					p01ToolBlock(a, b, key, light, p, st)
				case BlockCompact:
					p01CompactRule(b, p)
				case BlockCoord:
					p01CoordLine(a, b, light, p)
				default:
					if b.Text != "" {
						p01Prose(b.Text, light, p)
					}
				}
			}
			if len(m.Citations) > 0 {
				renderMemoryCitations(a, light, m.Citations)
			}
			p01MsgActions(a, m, light, p)
		})
	})
	if reveal {
		col.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
	}
}

// p01StepLink 是「工作了 1 分 42 秒 ›」步骤入口：点击展开这条回复包含的工具
// 步骤摘要（定稿静态稿只画按钮，这里补上展开交互）。
func p01StepLink(a *App, m *Message, b Block, key string, light bool, p Colors, st *p01State) {
	open := st.popover("step:" + key)
	btn := ui.ButtonBase().Label(b.Text).OnClick(func() { open.Set(!open.Peek()) })
	btn.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.AlignSelf(s.Start),
		s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.TextColor(p.Muted)),
	).Children(func() {
		ui.Text(b.Text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(p.Subtle), s.NoWrap(true),
		)
		icon("chevron-right", 13, p.Subtle)
	})
	ui.Popover(btn, open, func(panel ui.Element) {
		panel.Style(
			s.Width(380), s.Padding(12), s.Radius(10), s.Gap(8),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.35)}),
		)
		panel.Role(ui.RoleDialog).Label("工作步骤")
		ui.Text("工作步骤").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		rows := 0
		for _, bb := range m.Blocks {
			if bb.Kind != BlockToolRow && bb.Kind != BlockToolBlock {
				continue
			}
			rows++
			p01StepRow(bb, p)
		}
		if rows == 0 {
			ui.Text("这条回复没有记录工具步骤。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
			)
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// p01StepRow 是步骤摘要弹层里的一行工具记录。
func p01StepRow(b Block, p Colors) {
	ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
		ic := b.Icon
		if ic == "" {
			ic = "terminal"
		}
		icon(ic, 14, p.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
			s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
		)
		if b.Meta != "" {
			ui.Text(b.Meta).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoShrink(true),
			)
		}
	})
}

// p01ToolRow 是文件工具行「read_file · ui/tone/sidebar.css  42 行 ›」，点击
// 展开这次调用的本地演示说明。
func p01ToolRow(a *App, b Block, key string, light bool, p Colors, st *p01State) {
	open := st.popover("row:" + key)
	btn := ui.ButtonBase().Label(b.Text).OnClick(func() { open.Set(!open.Peek()) })
	btn.Style(
		s.Width(s.Fill), s.MinHeight(30), s.Padding(4, 8), s.Radius(6),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	).Children(func() {
		ic := b.Icon
		if ic == "" {
			ic = "file-code"
		}
		icon(ic, 14, p.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
			s.TextColor(p.Muted), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
		)
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(p.Subtle), s.FontFeatures("tnum"),
				)
			}
			icon("chevron-right", 13, p.Subtle)
		})
	})
	ui.Popover(btn, open, func(panel ui.Element) {
		panel.Style(
			s.Width(360), s.Padding(12), s.Radius(10), s.Gap(6),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.35)}),
		)
		panel.Role(ui.RoleDialog).Label("工具调用")
		ui.Text("工具调用").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
			s.TextColor(p.Ink), s.Width(s.Fill),
		)
		if b.Meta != "" {
			ui.Text(b.Meta).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		}
		if path := projectToolsPathFromText(b.Text); path != "" {
			chatDiffButton01(a, p, path)
		}
		ui.Text("本地演示数据，不访问真实文件系统。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// chatDiffButton01 是 01 页工具调用弹层里的「查看 Diff」入口（#141）。
func chatDiffButton01(a *App, p Colors, path string) {
	btn := ui.ButtonBase().Label("查看 Diff").Tooltip(path).OnClick(func() {
		a.LocateChatFile(SessionMioMain, path)
	})
	btn.Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.AlignSelf(s.Start),
		s.Height(24), s.Padding(0, 8), s.Radius(6),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.BorderColor(p.Ink.Alpha(0.28)), s.TextColor(p.Ink)),
		s.Pressed(s.Scale(0.96)),
	)).Children(func() {
		icon("file-code", 12, p.Muted)
		ui.Text("查看 Diff").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink), s.NoWrap(true),
		)
	})
}

// p01ToolBlock 是终端工具输出块：34px 标题行、折叠到 126px 并带 72px 渐隐
// 的输出、底部「展开全部输出（剩余 24 行）」按钮；展开后显示全部已记录输出并
// 换成「收起输出」。
func p01ToolBlock(a *App, b Block, key string, light bool, p Colors, st *p01State) {
	openSig := st.blockOpen(key)
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Background(p.Well),
		s.BorderWidth(1), s.BorderColor(p.Line), s.Radius(8), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Padding(0, 12),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		).Children(func() {
			ic := b.Icon
			if ic == "" {
				ic = "terminal"
			}
			icon(ic, 14, p.Muted)
			ui.Text(b.Text).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
				s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			)
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
			).Children(func() {
				if b.Meta != "" {
					ui.Text(b.Meta).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(p.Subtle), s.FontFeatures("tnum"),
					)
				}
				if b.State == "error" {
					icon("x", 13, kitToneColor(light, kitToneErr))
				} else {
					icon("check", 13, p.Subtle)
				}
			})
		})
		ui.Dynamic(func() {
			open := openSig.Get()
			if open {
				p01ToolOutput(b, p)
			} else {
				ui.Box().Style(
					s.Width(s.Fill), s.MaxHeight(p01ToolFoldHeight), s.Overflow(s.Clip),
				).Mask(ui.Mask{Image: p01ToolMask}).Children(func() {
					p01ToolOutput(b, p)
				})
			}
			label := "展开全部输出"
			if open {
				label = "收起输出"
			} else if b.MoreLines > 0 {
				label = fmt.Sprintf("展开全部输出（剩余 %d 行）", b.MoreLines)
			}
			btn := ui.ButtonBase().Label(label).OnClick(func() { openSig.Set(!openSig.Peek()) })
			btn.Style(
				s.Width(s.Fill), s.Height(32), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
				s.Background(s.Transparent), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
				s.Radius(0), s.Padding(0),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(p.Muted), s.Cursor(s.CursorPointer), p01Wash,
				s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
				s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
			).Children(func() {
				if open {
					icon("chevron-up", 13, p.Muted)
				} else {
					icon("chevron-down", 13, p.Muted)
				}
				ui.Text(label).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(p.Muted),
				)
			})
		})
	})
}

// p01ToolOutput 是工具输出的横向滚动区：12px 等宽、1.65 行高、上下 10/4、
// 左右 12 内边距，长行不折行并可横向滚动（定稿 .tool-out 的 white-space:pre;
// overflow-x:auto）。
func p01ToolOutput(b Block, p Colors) ui.Element {
	out := strings.Join(p01ToolLines(b), "\n")
	return ui.ScrollView().Label("工具输出").Style(
		s.Width(s.Fill), s.Overflow(s.ScrollX), s.NoShrink(true),
	).Children(func() {
		ui.Box().Label("工具输出文本").Style(
			s.Width(s.MaxContent), s.Direction(s.Vertical),
		).Children(func() {
			ui.Text(out).Selectable().Style(p01ToolOutStyle(p))
		})
	})
}

// p01ToolOutStyle 是工具输出的文本样式。
func p01ToolOutStyle(p Colors) s.Attr {
	return s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.65),
		s.TextColor(p.Muted), s.Padding(10, 12, 4), s.Width(s.MaxContent), s.NoWrap(true),
	)
}

// p01CompactRule 是两条细分隔线夹着的「上下文已压缩 · 184k → 48k」。
func p01CompactRule(b Block, p Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(10), s.Padding(2, 0), s.NoShrink(true),
	).Children(func() {
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.Line))
		ui.Text(b.Text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
		)
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.Line))
	})
}

// p01CoordLine 是统筹会话入口「统筹 · RoamBlocks 工程 Bot · 3 条更新 ›」，
// 点击打开目标会话并切到对应页面。
func p01CoordLine(a *App, b Block, light bool, p Colors) {
	btn := ui.ButtonBase().Label(b.Text).OnClick(func() {
		if b.TargetSessionID != "" {
			p01OpenSession(a, b.TargetSessionID)
		}
	})
	btn.Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
		s.Gap(7), s.Padding(2, 0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.TextColor(p.Ink)),
	).Children(func() {
		ic := b.Icon
		if ic == "" {
			ic = "git-branch"
		}
		icon(ic, 13, p.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(p.Muted), s.SingleLine(true),
		)
		icon("chevron-right", 13, p.Muted)
	})
}

// p01Prose 是正文段落：13px、1.65 行高；反引号包住的片段用等宽小底块呈现
// （定稿 .prose code）。浅色正文用 ink，暗色背景用定稿的 #E4E4E7。
func p01Prose(text string, light bool, p Colors) {
	col := proseInkFor(p)
	_ = light
	ui.RichText(func() {
		for _, span := range p01ProseSpans(text) {
			if span.code {
				ui.Text(span.text).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
					s.Background(p.Veil(0.06)), s.Padding(1, 5), s.Radius(4),
				)
				continue
			}
			if span.text != "" {
				ui.Text(span.text)
			}
		}
	}).Selectable().Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(col),
	)
}

// p01ProseSpan 是正文里的一段普通文字或一段行内代码。
type p01ProseSpan struct {
	text string
	code bool
}

// p01ProseSpans 按反引号拆分正文，未闭合的反引号按普通文字处理。
func p01ProseSpans(text string) []p01ProseSpan {
	var out []p01ProseSpan
	rest := text
	for rest != "" {
		i := strings.IndexByte(rest, '`')
		if i < 0 {
			out = append(out, p01ProseSpan{text: rest})
			break
		}
		if i > 0 {
			out = append(out, p01ProseSpan{text: rest[:i]})
		}
		after := rest[i+1:]
		j := strings.IndexByte(after, '`')
		if j < 0 {
			out = append(out, p01ProseSpan{text: rest[i:]})
			break
		}
		if j > 0 {
			out = append(out, p01ProseSpan{text: after[:j], code: true})
		}
		rest = after[j+1:]
	}
	return out
}

// p01MessageProse 把一条消息里的普通段落拼成纯文字，供站长气泡与复制使用；
// 反引号已由 Demo 数据去掉，这里只保留文字本身。
func p01MessageProse(m *Message) string {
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

// p01MsgActions 是 Mio 回复下方的复制与重试：复制把正文写入系统剪贴板，
// 重试追加一条明确为本地模拟的回复（不连接模型）。
func p01MsgActions(a *App, m *Message, light bool, p Colors) {
	ctx := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(4), s.MarginTop(2),
	).Children(func() {
		text := p01MessageProse(m)
		p01ActionButton(light, "复制", "copy", func() {
			ctx.WriteClipboard(text)
		})
		p01ActionButton(light, "重试", "rotate-ccw", func() {
			d := a.Demo()
			sess := d.Session(SessionMioMain)
			if sess == nil || sess.Running {
				return
			}
			d.AppendMockReply(SessionMioMain, p01RetryReply)
		})
		chatMemoryActionButton(a, light, m, SessionMioMain)
	})
}

// p01ActionButton 是 26×26 的轻量图标按钮（消息下方的复制/重试）。
func p01ActionButton(light bool, label, iconName string, onClick func()) ui.Element {
	p := palette(light)
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(
		s.Width(26), s.Height(26), s.Radius(8), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	).Children(func() {
		icon(iconName, 14, p.Subtle)
	})
}

// p01SessionPage 返回会话对应的页面：Mio 1、统筹 2、独立审查 3、开发 10、
// 工程 Bot 主会话 5（05/09/17 共用）。
func p01SessionPage(d *Demo, sessionID string) (int, bool) {
	switch sessionID {
	case SessionMioMain:
		return 1, true
	case SessionCoord:
		return 2, true
	case SessionReview:
		return 3, true
	case SessionDev:
		return 10, true
	case SessionBotMain:
		return 5, true
	}
	if sess := d.Session(sessionID); sess != nil {
		switch sess.Kind {
		case SessionKindMio:
			return 1, true
		case SessionKindCoord:
			return 2, true
		case SessionKindReview:
			return 3, true
		case SessionKindDev:
			return 10, true
		case SessionKindBot:
			return 5, true
		}
	}
	return 0, false
}

// p01OpenSession 打开会话并切到它的页面；会话或页面不存在时不做任何事。
// 复用通用会话入口，不重置该会话记住的右栏工具与草稿（#127）。
func p01OpenSession(a *App, sessionID string) bool {
	d := a.Demo()
	if d == nil {
		return false
	}
	if _, ok := p01SessionPage(d, sessionID); !ok {
		return false
	}
	return a.OpenSession(sessionID)
}

// p01DrawPanel 画第 1 页右栏：任务 #12 的看板摘要。工具标签行（看板/历史/
// 浏览器/终端/文件）由 #61/#62 画在 52px 顶行，本面板只画其下的主体与底部
// 备注输入。色板同样按 a.Page()==1 选择。
func p01DrawPanel(a *App) {
	ui.Dynamic(func() {
		light := a.Page() == 1
		p := palette(light)
		st := p01StateOf(a)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(p.Card), s.MinHeight(0),
		).Children(func() {
			d := a.Demo()
			taskID := p01TaskID
			if sess := d.Session(SessionMioMain); sess != nil && sess.TaskID != "" {
				taskID = sess.TaskID
			}
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				descOpen := st.descOpen.Get()
				eventsAll := st.eventsAll.Get()
				d := a.Demo()
				t := d.Task(taskID)
				ui.ScrollView().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(14, 16),
				).Label("任务看板").Children(func() {
					if t == nil {
						ui.Text("未找到任务记录。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
						)
						return
					}
					p01PanelBody(a, d, t, descOpen, eventsAll, light, p, st)
				})
			})
			if t := d.Task(taskID); t != nil {
				p01PanelFoot(a, t, light, p, st)
			}
		})
	})
}

// p01PanelBody 是右栏滚动区的内容：返回看板、标题与状态、关联会话、核对
// 信息（含可展开的完成标准）与活动时间线。
func p01PanelBody(a *App, d *Demo, t *Task, descOpen, eventsAll bool, light bool, p Colors, st *p01State) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14)).Children(func() {
		back := ui.ButtonBase().Label("返回看板").OnClick(func() {
			d.BackToBoard()
			a.GoTo(4)
		})
		back.Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.AlignSelf(s.Start),
			s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			s.Cursor(s.CursorPointer), p01Wash,
			s.Hover(s.TextColor(p.Ink)),
		).Children(func() {
			icon("arrow-left", 13, p.Subtle)
			ui.Text("看板").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
			)
		})

		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			title := ui.ButtonBase().Label("打开任务 " + t.ID).OnClick(func() {
				d.OpenTask(t.ID)
				a.GoTo(11)
			})
			title.Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.AlignSelf(s.Start),
				s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), s.Radius(0),
			).Children(func() {
				ui.Text(t.ID).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Medium),
					s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.LineHeight(1.4),
				)
				ui.Text(t.Title).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
					s.LetterSpacing(-0.15), s.TextColor(p.Ink), s.LineHeight(1.4),
					s.SingleLine(true),
				)
			})
			p01TaskStatusRow(t, light, p)
		})

		if t.SessionID != "" && t.SessionLabel != "" {
			p01SessionLink(a, t, light, p)
		}
		p01KVTable(t, descOpen, st, light, p)
		p01PanelTimeline(d, t, eventsAll, st, light, p)
		p01DelegateSection(a, d, light, p)
	})
}

// p01TaskStatus 返回任务状态的文案与语义色，与看板、详情共用同一映射。
func p01TaskStatus(t *Task) (string, kitTone) {
	return taskStatusLabel(t)
}

// p01TaskStatusRow 是标题下的状态行：进行中为旋转环 + 扫光文字，待审查为
// 呼吸点，已完成为常亮点，右侧是任务时间。
func p01TaskStatusRow(t *Task, light bool, p Colors) {
	label, tone := p01TaskStatus(t)
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(8), s.MarginTop(6),
	).Children(func() {
		switch {
		case t.Status == TaskDoing:
			kitSpinRing()
			p01Shimmer(label, p, true)
		case t.Status == TaskReviewing:
			kitBeacon(light, kitToneWarn)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		case t.Status == TaskQueued:
			taskQueuedMark(p)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		case tone == kitToneOK:
			kitDot(light, kitToneOK)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		case tone == kitToneLive:
			kitDot(light, kitToneLive)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		case tone == kitToneWarn:
			kitDot(light, kitToneWarn)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		default:
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.FontFeatures("tnum"),
			)
		}
		ui.Text(t.Time).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(p.Subtle), s.FontFeatures("tnum"),
		)
	})
}

// p01SessionLink 是右栏的关联会话行（如「统筹 · 侧栏重构」），点击打开
// 对应会话并切页。
func p01SessionLink(a *App, t *Task, light bool, p Colors) {
	label := t.SessionLabel
	ic := t.SessionIcon
	if ic == "" {
		ic = "git-branch"
	}
	sessionID := t.SessionID
	btn := ui.ButtonBase().Label("打开会话 " + label).OnClick(func() {
		p01OpenSession(a, sessionID)
	})
	btn.Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Radius(7),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer), p01Wash,
		s.Hover(s.Background(p.Hover())),
		s.Pressed(s.Background(p.Active())),
	).Children(func() {
		icon(ic, 14, p.Muted)
		ui.Text(label).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
		)
		icon("arrow-up-right", 14, p.Subtle)
	})
}

// p01KVRow 是一行核对信息：左标签 72 宽，右值占满剩余宽度，间距 10。
func p01KVRow(label string, p Colors, value func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10),
	).Children(func() {
		ui.Box().Style(s.Width(72), s.NoShrink(true), s.PaddingTop(1)).Children(func() {
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Subtle),
			)
		})
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(value)
	})
}

// p01KVTable 是负责人 / 关联 / 完成标准三行。
func p01KVTable(t *Task, descOpen bool, st *p01State, light bool, p Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(12), s.PaddingTop(4),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	).Children(func() {
		p01KVRow("负责人", p, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			).Children(func() {
				avatar(t.OwnerID == ContactMioID, 18)
				ui.Text(p01Or(t.Owner, "—")).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(p.Ink), s.SingleLine(true),
				)
			})
		})
		p01KVRow("关联", p, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			).Children(func() {
				avatar(t.RequesterID == ContactMioID, 16)
				ui.Text(p01Or(t.Requester, "—")).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(p.Ink), s.SingleLine(true),
				)
			})
		})
		p01KVRow("完成标准", p, func() {
			p01StandardFold(t, descOpen, st, p)
		})
	})
}

// p01StandardFold 是完成标准的折叠区：收起时最高 92 并带 72px 底部渐隐，
// 「展开全部说明 / 收起说明」就地切换。
func p01StandardFold(t *Task, descOpen bool, st *p01State, p Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		textStyle := []s.Attr{
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
			s.TextColor(p.Muted), s.Width(s.Fill),
		}
		if t.Standard != "" {
			if descOpen {
				ui.Text(t.Standard).Style(textStyle...)
			} else {
				ui.Box().Style(
					s.Width(s.Fill), s.MaxHeight(p01SummaryFoldHeight), s.Overflow(s.Clip),
				).Mask(ui.Mask{Image: p01SummaryMask}).Children(func() {
					ui.Text(t.Standard).Style(textStyle...)
				})
			}
		}
		label, chev := "展开全部说明", "chevron-down"
		if descOpen {
			label, chev = "收起说明", "chevron-up"
		}
		btn := ui.ButtonBase().Label(label).OnClick(func() {
			st.descOpen.Set(!st.descOpen.Peek())
		})
		btn.Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(4, 0),
			s.AlignSelf(s.Start), s.Background(s.Transparent),
			s.BorderWidth(0), s.BorderColor(s.Transparent), s.Radius(0),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(p.Muted), s.Cursor(s.CursorPointer), p01Wash,
			s.Hover(s.TextColor(p.Ink)),
		).Children(func() {
			icon(chev, 12, p.Muted)
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Muted),
			)
		})
	})
}

// p01PanelTimeline 是「活动」时间线：取 d.TaskEvents("#12","activity")，默认
// 显示前两条，「再显示 N 条」展开其余；补充备注后自动展开以看到新条目。
func p01PanelTimeline(d *Demo, t *Task, eventsAll bool, st *p01State, light bool, p Colors) {
	events := d.TaskEvents(t.ID, EventViewActivity)
	shown := len(events)
	if len(events) > p01InitialEvents && !eventsAll {
		shown = p01InitialEvents
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14), s.PaddingTop(14),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Text("活动").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		for _, ev := range events[:shown] {
			p01TimelineItem(ev, light, p)
		}
		if shown < len(events) {
			label := fmt.Sprintf("再显示 %d 条", len(events)-shown)
			btn := ui.ButtonBase().Label(label).OnClick(func() { st.eventsAll.Set(true) })
			btn.Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(4, 0),
				s.AlignSelf(s.Start), s.MarginTop(2), s.Background(s.Transparent),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.Radius(0),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(p.Muted), s.Cursor(s.CursorPointer), p01Wash,
				s.Hover(s.TextColor(p.Ink)),
			).Children(func() {
				icon("chevron-down", 12, p.Muted)
				ui.Text(label).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(p.Muted),
				)
			})
		}
	})
}

// p01TimelineItem 是一条活动记录：22px 头像、作者与时间、正文。
func p01TimelineItem(ev TaskEvent, light bool, p Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10),
	).Children(func() {
		p01TimelineAvatar(ev, p)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.SpaceBetween), s.Gap(8),
			).Children(func() {
				ui.Text(ev.Author).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(p.Ink), s.SingleLine(true), s.MinWidth(0),
				)
				ui.Text(ev.Time).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoShrink(true),
				)
			})
			ui.Text(ev.Text).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Muted), s.MarginTop(2),
			)
		})
	})
}

// p01TimelineAvatar 按作者画 22px 头像：Mio 用徽记头像、工程 Bot 用工程头像，
// 站长与其他作者用墨色圆形“M”徽标（与任务详情页一致）。
func p01TimelineAvatar(ev TaskEvent, p Colors) {
	switch ev.AuthorID {
	case ContactMioID:
		avatar(true, 22)
	case ContactBotID:
		avatar(false, 22)
	default:
		ui.Box().Style(
			s.Width(22), s.Height(22), s.Radius(11), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(p.Ink),
		).Children(func() {
			ui.Text("M").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold),
				s.TextColor(p.OnAccent()), s.SingleLine(true),
			)
		})
	}
}

// p01PanelFoot 是右栏底部固定备注区：36px 的「+ 添加备注…」输入行，回车或
// 点加号把内容写入 Demo.AddTaskNote 并清空草稿。
func p01PanelFoot(a *App, t *Task, light bool, p Colors, st *p01State) {
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 14),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Radius(8),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line),
		).Children(func() {
			taskID := t.ID
			plus := ui.ButtonBase().Label("提交备注").OnClick(func() {
				p01SubmitNote(a, taskID, st)
			})
			plus.Style(
				s.Width(22), s.Height(22), s.Radius(6), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), p01Wash,
				s.Hover(s.Background(p.Hover())),
				s.Pressed(s.Scale(0.96)),
			).Children(func() {
				icon("plus", 14, p.Subtle)
			})
			input := ui.TextInput(st.note).Placeholder("添加备注…").OnSubmit(func() {
				p01SubmitNote(a, taskID, st)
			})
			input.Label("添加备注").Style(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Radius(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.TextColor(p.Ink), s.PlaceholderColor(p.Subtle),
				s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
			)
		})
	})
}

// p01SubmitNote 把右栏草稿写入任务记录，成功时清空输入并展开时间线以显示
// 新增的站长备注。
func p01SubmitNote(a *App, taskID string, st *p01State) {
	text := strings.TrimSpace(st.note.Peek())
	if text == "" {
		return
	}
	if a.Demo().AddTaskNote(taskID, text) {
		st.note.Set("")
		st.eventsAll.Set(true)
	}
}

// p01Or 在字符串为空时返回回退文案。
func p01Or(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
