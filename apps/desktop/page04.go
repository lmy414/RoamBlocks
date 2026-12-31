package main

// 第 4 页「全局看板」：跨 Bot 任务与进度（#66）。
//
// 定稿：design/mio-ui v12 的 04-Bunny-Main-Dark.html（看板主体，<title> 为
// 「全局看板 · 跨 Bot 任务与进度」）与本机参考实图 4.webp（1440×900，深色）。
// #61 提供外壳、52px 工作台栏与可折叠侧栏，#62 提供主区顶栏（高 52）；本页只画
// 顶栏以下的看板：页头（标题、项数、状态筛选、新建任务）、按状态分组的任务列表
// 与固定底部 42px 分页条。任务、筛选、页码与新建都读写 #60 的本地演示状态，
// 不读写任何真实任务、会话或服务。
//
// 宽度：列表内容最大 980 居中（.kb-wrap）。任务行的五列按定稿
// 44px / minmax(0,1fr) / 172px / 152px / 54px 排布：行内左右各 8px 内边距、
// 四个 12px 列距后可用 818px，定稿标题列得 494px。标题、负责人和会话三列写成
// 等值比例 Fr(494) / Fr(172) / Fr(152)：内容区满 980 时三列正好是 494 / 172 /
// 152，与定稿一致；窗口变窄时同比例收窄并由 SingleLine 截断省略，固定列不会把
// 行撑出横向溢出。
//
// 正文宽度（列表去掉左右 28px 内边距后的可用宽）小于 560 时改用紧凑行：
// 36px / 1fr / 18px / 26px / 52px，间距 8px，负责人只留头像、会话只留图标，
// 把宽度留给标题；行与会话按钮的可访问名称不变（「打开任务 #N」「打开会话 …」）。

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(4, "全局看板", p04Draw)
}

const (
	// p04WrapWidth 是任务列表的最大内容宽（.kb-wrap max-width:980px），居中。
	p04WrapWidth = 980
	// p04SidePadding 是列表左右内边距（.kb-scroll padding:0 28px 20px）。
	p04SidePadding = 28
	// p04CompactBelow 是紧凑行的门槛：正文宽度小于它时负责人只留头像、会话只留图标。
	p04CompactBelow = 560
	// p04PagerHeight 是固定底部分页条的高度（.pager height:42px）。
	p04PagerHeight = 42
	// p04DisabledOpacity 是禁用分页按钮的不透明度（.pg-btn:disabled opacity:.3）。
	p04DisabledOpacity = 0.3
)

// p04Filters 是状态筛选选项：保留定稿 04 的全部 / 进行中 / 待审查 / 已完成，
// 并补齐 #128 流程状态（排队中、已暂停、待验收、已取消），顺序同看板分组。
var p04Filters = [8]string{
	FilterAll, FilterQueued, FilterDoing, FilterPaused,
	FilterReviewing, FilterAwaitingAcceptance, FilterDone, FilterCancelled,
}

// p04Wash 是行与按钮 140ms 的底色和文字色过渡（定稿 transition 140ms ease）。
var p04Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
})

// p04State 是本页的本地状态，保存在 App.Local 里，切页后保留。
type p04State struct {
	createOpen     *ui.Signal[bool]                // 「新建任务」浮层是否打开
	title          *ui.Signal[string]              // 新建任务的标题输入
	project        *ui.Signal[string]              // 所属项目 Contact.ID
	owner          *ui.Signal[string]              // 负责人 Contact.ID
	criterionInput *ui.Signal[string]              // 新验收标准输入
	criteria       *ui.Signal[*taskCreateCriteria] // 验收标准草稿
	errorMsg       *ui.Signal[string]              // 表单校验提示
}

func newP04State() *p04State {
	return &p04State{
		createOpen:     ui.NewSignal(false),
		title:          ui.NewSignal(""),
		project:        ui.NewSignal(""),
		owner:          ui.NewSignal(""),
		criterionInput: ui.NewSignal(""),
		criteria:       ui.NewSignal(&taskCreateCriteria{}),
		errorMsg:       ui.NewSignal(""),
	}
}

// p04StateOf 取本页状态，第一次调用时由 App.Local 建好。
func p04StateOf(a *App) *p04State {
	if st, ok := a.Local("page04", func() any { return newP04State() }).(*p04State); ok && st != nil {
		return st
	}
	return newP04State()
}

// p04Draw 画整页：页头、可滚动的分组列表和固定底部分页条。页面固定为深色主题
// （01 浅色，其余深色）。
func p04Draw(a *App) {
	st := p04StateOf(a)
	c := palette(false)
	win := ui.Current().Size()

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(c.Card),
	).Children(func() {
		p04Head(a, st, c)
		list := ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Padding(0, p04SidePadding, 20),
		).Label("任务列表")
		listW := list.Size()
		list.Children(func() {
			ui.Dynamic(func() { p04Board(a, c, listW, win) })
		})
		p04Pager(a, c)
	})
}

// p04Compact 报告是否用紧凑行：正文宽度（列表去掉左右 28px 内边距，最大 980）
// 小于 560。listW 为列表实测宽度；首帧为 0 时由 windowW 按 #61 外壳的几何估算。
func p04Compact(listW, windowW float32) bool {
	if listW <= 0 {
		return p04CompactByWindow(windowW)
	}
	body := listW - 2*p04SidePadding
	if body > p04WrapWidth {
		body = p04WrapWidth
	}
	return body < p04CompactBelow
}

// p04CompactByWindow 在列表还没量到宽度（首帧）时按窗口宽估算主卡宽度，沿用
// #61 外壳的几何：≤768 窄窗外壳主卡铺满；768–859 侧栏自动收起，主卡 = 窗口 - 60；
// ≥860 侧栏展开，主卡 = 窗口 - 300。下一帧量到列表宽后以实测为准。
func p04CompactByWindow(windowW float32) bool {
	if windowW <= 0 {
		return false
	}
	main := windowW
	switch {
	case windowW <= 768:
	case windowW < 860:
		main = windowW - 60
	default:
		main = windowW - 300
	}
	body := main - 2*p04SidePadding
	if body > p04WrapWidth {
		body = p04WrapWidth
	}
	return body < p04CompactBelow
}

// p04Board 画当前筛选和页码下的分组列表。它只在 ui.Dynamic 里读取
// DemoVersion：任务、筛选或页码变化时只重画这一块，页头、新建浮层里的输入框和
// 分页条都不在它的重建范围里。
//
// 紧凑行不靠重建：compact 是绑定，读列表实测宽度（listW，首帧为 0 时按窗口宽
// 估算），行的列宽、间距和文字显隐都跟着它走。这样宽度变化只重排已有节点，
// 不会在首帧或换页时把行重建成一帧无尺寸的新节点。
func p04Board(a *App, c Colors, listW, window ui.Reader[ui.Size]) {
	a.DemoVersion().Get()
	d := a.Demo()
	v := d.BoardView()
	compact := func() bool {
		return p04Compact(listW.Get().Width, window.Get().Width)
	}
	ui.Column().Style(
		s.Width(s.Fill), s.MaxWidth(p04WrapWidth), s.AlignSelf(s.Center),
	).Children(func() {
		if len(v.Groups) == 0 {
			p04Empty(c)
			return
		}
		for _, g := range v.Groups {
			p04Group(a, d, g, c, compact)
		}
	})
}

// p04Empty 是筛选后没有任务时的空态。
func p04Empty(c Colors) {
	ui.Text("没有符合筛选条件的任务。").Style(
		s.Width(s.Fill), s.Padding(32, 8), s.TextAlign(s.Center),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(c.Subtle),
	)
}

// p04Head 是页头（.page-head）：左侧「看板」与项数，右侧状态筛选与「新建任务」。
// 窗口过窄时右侧动作换行，不把页头撑出横向溢出。
func p04Head(a *App, st *p04State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Wrap(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(22, 28, 16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Text("看板").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(18)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.36), s.TextColor(c.Ink), s.SingleLine(true),
			)
			ui.Text(func() string {
				a.DemoVersion().Get()
				return strconv.Itoa(len(a.Demo().Tasks)) + " 项"
			}).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.SingleLine(true),
			)
		})
		ui.Row().Style(
			s.Align(s.Center), s.Justify(s.End), s.Gap(10),
			s.Grow(1), s.MinWidth(0), s.Wrap(true),
		).Children(func() {
			p04Seg(a, c)
			p04NewTask(a, st, c)
		})
	})
}

// p04Seg 是状态筛选（.seg / .seg-btn）：四个 24px 高的分段按钮，选中项为
// elevated 底与一级文字色。选中态直接读演示状态，点击写回演示状态，所以从其他
// 页面改了筛选再回到看板时仍保持一致。
func p04Seg(a *App, c Colors) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Wrap(true),
		s.Padding(2), s.Radius(kitRadiusField),
		s.Background(c.Veil(0.04)), s.MinWidth(0),
	).Role(ui.RoleTabList).Label("状态筛选").Children(func() {
		for _, filter := range p04Filters {
			filter := filter
			ui.ButtonBase().Label(filter).Style(
				s.Height(24), s.Padding(0, 10), s.Radius(5), s.NoShrink(true),
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Background(s.Transparent), s.TextColor(c.Subtle),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5),
				s.Cursor(s.CursorPointer), p04Wash,
				s.Hover(s.Background(s.Transparent), s.TextColor(c.Muted)),
				s.Pressed(s.Background(c.Veil(0.06))),
				s.Checked(s.Background(c.Elevated), s.TextColor(c.Ink)),
			).Role(ui.RoleTab).Checked(func() bool {
				a.DemoVersion().Get()
				return a.Demo().BoardView().Filter == filter
			}).OnClick(func() {
				a.Demo().SetBoardFilter(filter)
			}).Children(func() {
				ui.Text(filter).Style(s.SingleLine(true))
			})
		}
	})
}

// p04NewTask 是页头的「新建任务」主按钮（.btn-pri，30px 高）和它的就地浮层。
func p04NewTask(a *App, st *p04State, c Colors) {
	btn := kitButtonWith(false, kitBtnPrimary, "新建任务", func() {
		p04CreateOpen(a, st)
	}, func() {
		icon("plus", 13, c.OnAccent())
		ui.Text("新建任务")
	}).Style(s.Height(30), s.Padding(0, 12))
	p04CreatePopover(a, st, btn, c)
}

// p04TaskPage 返回任务在「全部」筛选下所在的页码：按看板状态分组顺序
// （排队中 → 进行中 → 已暂停 → 待审查 → 待验收 → 已完成 → 已取消）与任务先后
// 顺序计算，每页 BoardPageSize（10）项，与 Demo.BoardView 一致。
func p04TaskPage(d *Demo, taskID string) int {
	idx := 0
	for _, status := range taskStatusOrder() {
		for _, t := range d.Tasks {
			if t.Status != status {
				continue
			}
			if t.ID == taskID {
				return idx/BoardPageSize + 1
			}
			idx++
		}
	}
	return 1
}

// p04Group 是一个状态分组：分组头（圆环或圆点、组名、本页条数）和本页的任务行。
func p04Group(a *App, d *Demo, g TaskGroup, c Colors, compact func() bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			s.Padding(18, 8, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				switch g.Status {
				case TaskDoing:
					kitSpinRing()
					p04Shimmer(g.Label, c)
				case TaskReviewing:
					kitBeacon(false, kitToneWarn)
					p04GroupLabel(g.Label, c)
				case TaskQueued:
					taskQueuedMark(c)
					p04GroupLabel(g.Label, c)
				case TaskPaused:
					kitDot(false, kitToneWarn)
					p04GroupLabel(g.Label, c)
				case TaskAwaitingAcceptance:
					kitDot(false, kitToneLive)
					p04GroupLabel(g.Label, c)
				case TaskCancelled:
					kitDot(false, kitToneNeutral)
					p04GroupLabel(g.Label, c)
				default:
					kitDot(false, kitToneOK)
					p04GroupLabel(g.Label, c)
				}
			})
			ui.Text(strconv.Itoa(len(g.Tasks))).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(c.Subtle), s.FontFeatures("tnum"),
			)
		})
		for _, t := range g.Tasks {
			p04Row(a, d, t, c, compact)
		}
	})
}

// p04GroupLabel 是分组标题：12px medium，三级文字色（.kb-head）。
func p04GroupLabel(label string, c Colors) {
	ui.Text(label).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Subtle), s.SingleLine(true),
	)
}

// p04Shimmer 是「进行中」的 live-shimmer：在二级与一级文字色之间往复 2.4 秒，
// 静态帧停在一级文字色（与定稿实图一致）；减少动态时 ui.Loop 停在初始值。
func p04Shimmer(label string, c Colors) {
	wave := ui.Loop(2400*time.Millisecond, ui.Linear)
	ui.Text(label).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.SingleLine(true),
		s.TextColor(func() s.Color {
			k := math.Abs(2*float64(wave.Get()) - 1) // 1 → 0 → 1
			return c.Muted.Mix(c.Ink, float32(k))
		}),
	)
}

// p04TracksWide 与 p04TracksCompact 是宽版与紧凑行的五列轨道：宽版按定稿
// 44 / 494 / 172 / 152 / 54（弹性三列写成等值比例），紧凑行 36 / 1fr / 18 / 26 / 52。
var (
	p04TracksWide    = s.Tracks(s.Fixed(44), s.Fr(494), s.Fr(172), s.Fr(152), s.Fixed(54))
	p04TracksCompact = s.Tracks(s.Fixed(36), s.Fr(1), s.Fixed(18), s.Fixed(26), s.Fixed(52))
)

// p04RowStyle 是任务行（.kb-row）的样式：五列网格、至少 46px 高、底部分隔线，
// 以及悬停和按下的浅色底。宽版列宽见文件头；紧凑行（正文宽 < 560）用
// 36 / 1fr / 18 / 26 / 52、间距 8px，把负责人与会话的文字宽度让给标题。
// 列与间距是绑定，跟随 compact 切换，不重建行。
func p04RowStyle(c Colors, compact func() bool) s.Attr {
	return s.Of(
		s.Width(s.Fill), s.MinHeight(46), s.Padding(8, 8),
		s.Columns(func() s.TrackList {
			if compact() {
				return p04TracksCompact
			}
			return p04TracksWide
		}),
		s.Gap(func() float32 {
			if compact() {
				return 8
			}
			return 12
		}),
		s.Align(s.Center), s.AlignContent(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		s.Background(s.Transparent), s.TextColor(c.Ink),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		s.Cursor(s.CursorPointer), p04Wash,
		s.Hover(s.Background(c.Hover())),
		s.Pressed(s.Background(c.Active())),
	)
}

// p04Row 是一条任务行：序号、标题、负责人（头像与名称）、关联会话和时间。
// 整行可点，打开任务详情（#11）；行内的会话按钮单独可点，打开对应会话页。
// 紧凑行只画负责人头像与会话图标，但行的可访问名称和「负责人 …」「打开会话 …」
// 的名称不变：负责人名称隐藏时由负责人格的标签代替，会话按钮始终带「打开会话 …」。
func p04Row(a *App, d *Demo, t *Task, c Colors, compact func() bool) {
	row := ui.ButtonBase().Label("打开任务 " + t.ID).Style(p04RowStyle(c, compact)).OnClick(func() {
		d.OpenTask(t.ID)
		a.GoTo(11)
	})
	row.Children(func() {
		ui.Text(t.ID).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
			s.FontFeatures("tnum"), s.SingleLine(true),
		)
		if taskIsFlow(t) {
			ui.Column().Style(s.Direction(s.Vertical), s.MinWidth(0), s.Gap(0)).Children(func() {
				ui.Text(t.Title).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
					s.TextColor(c.Ink), s.SingleLine(true),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
					ui.Text(taskProgressSummary(d, t)).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
						s.FontFeatures("tnum"), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
					)
					edit := ui.ButtonBase().Label("编辑任务 "+t.ID).Style(
						s.Height(20), s.Padding(0, 6), s.Radius(kitRadiusSmall), s.NoShrink(true),
						s.Background(s.Transparent), s.Cursor(s.CursorPointer),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
						s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
						s.Pressed(s.Background(c.Active())),
					).OnClick(func() { taskEditOpen(a, d, t.ID) })
					edit.Children(func() { ui.Text("编辑").Style(s.SingleLine(true)) })
					taskEditPopover(a, t, edit, c)
				})
			})
		} else {
			ui.Text(t.Title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.SingleLine(true),
			)
		}
		owner := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0))
		owner.Label(func() string {
			if compact() {
				return "负责人 " + t.Owner
			}
			return ""
		})
		owner.Children(func() {
			avatar(t.OwnerID == ContactMioID, 18)
			ui.Text(t.Owner).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
				s.SingleLine(true),
			).Hidden(func() bool { return compact() })
		})
		p04SessionChip(a, d, t, c, compact)
		ui.Text(t.Time).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
			s.FontFeatures("tnum"), s.TextAlign(s.End), s.Width(s.Fill), s.SingleLine(true),
		)
	})
}

// p04SessionChip 是任务行里的关联会话按钮（.kb-sess）：图标加会话名，26px 高、
// 6px 圆角，点击打开该会话并切到对应页面。紧凑行里隐藏会话名，只留 26×26 居中
// 的图标（格子宽 26），可访问名称仍是「打开会话 …」。
func p04SessionChip(a *App, d *Demo, t *Task, c Colors, compact func() bool) {
	if t.SessionLabel == "" {
		ui.Box()
		return
	}
	chip := ui.ButtonBase().Label("打开会话 "+t.SessionLabel).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(5),
		s.Height(26), s.Padding(0, 8), s.Radius(kitRadiusSmall), s.MinWidth(0),
		s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Background(s.Transparent), s.TextColor(c.Subtle),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer), p04Wash,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink)),
		s.When(func() bool { return compact() }, s.Padding(0), s.Justify(s.Center)),
	).OnClick(func() {
		if _, ok := p04SessionPage(t.SessionID); ok {
			workspaceOpenSession(a, t.SessionID)
		}
	})
	chip.Children(func() {
		icon(t.SessionIcon, 12, c.Subtle)
		ui.Text(t.SessionLabel).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.SingleLine(true),
		).Hidden(func() bool { return compact() })
	})
}

// p04SessionPage 返回会话对应的页面：Mio 主对话 1、统筹 2、独立审查 3、
// 开发 10、工程 Bot 主会话 5（内置浏览器与终端入口）。
func p04SessionPage(sessionID string) (int, bool) {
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
	return 0, false
}

// p04Pager 是固定在底部的 42px 分页条（.pager）：左侧「1–10 / 21」范围，
// 右侧上一页、页码和下一页。它在自己的 Dynamic 里读取 DemoVersion，页码或筛选
// 变化时重建页码槽位。
func p04Pager(a *App, c Colors) {
	ui.Dynamic(func() {
		a.DemoVersion().Get()
		d := a.Demo()
		v := d.BoardView()
		ui.Row().Style(
			s.Width(s.Fill), s.Height(p04PagerHeight), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			s.Padding(0, 28), s.Background(c.Card),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Role(ui.RoleNavigation).Label("看板分页").Children(func() {
			ui.Text(p04RangeText(v)).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.SingleLine(true),
			)
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
				p04PagerStep("上一页", "chevron-left", v.Page > 1, c, func() {
					d.SetBoardPage(v.Page - 1)
				})
				for _, slot := range p04PageSlots(v.Page, v.Pages) {
					if slot == 0 {
						ui.Text("…").Style(
							s.Width(12), s.NoShrink(true), s.TextAlign(s.Center),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
						)
						continue
					}
					page := slot
					p04PageButton(page, page == v.Page, c, func() { d.SetBoardPage(page) })
				}
				p04PagerStep("下一页", "chevron-right", v.Page < v.Pages, c, func() {
					d.SetBoardPage(v.Page + 1)
				})
			})
		})
	})
}

// p04RangeText 是分页信息：当前页的范围与筛选后的总数，如「1–10 / 21」。
func p04RangeText(v BoardView) string {
	if v.Total == 0 || v.From == 0 {
		return "0 / 0"
	}
	return strconv.Itoa(v.From) + "\u2013" + strconv.Itoa(v.To) + " / " + strconv.Itoa(v.Total)
}

// p04PageSlots 返回分页条要显示的页码，0 代表省略号。五页以内全部列出（定稿 04
// 的三个页码），更多时保留首尾和当前页两侧，避免页码挤满分页条。
func p04PageSlots(page, pages int) []int {
	if pages <= 5 {
		slots := make([]int, 0, pages)
		for p := 1; p <= pages; p++ {
			slots = append(slots, p)
		}
		return slots
	}
	slots := []int{1}
	if page > 3 {
		slots = append(slots, 0)
	}
	from, to := max(2, page-1), min(pages-1, page+1)
	for p := from; p <= to; p++ {
		slots = append(slots, p)
	}
	if page < pages-2 {
		slots = append(slots, 0)
	}
	return append(slots, pages)
}

// p04PageButton 是 26×26 的页码按钮（.pg-btn）：当前页为前景色底、底面颜色
// 文字和 semibold，其余为二级文字色，悬停有浅色底。
func p04PageButton(page int, current bool, c Colors, onClick func()) {
	ui.ButtonBase().Label(strconv.Itoa(page)).Style(
		s.Width(26), s.Height(26), s.Radius(kitRadiusSmall), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Background(s.Transparent), s.TextColor(c.Muted),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontFeatures("tnum"),
		s.Cursor(s.CursorPointer), p04Wash,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink)),
		s.Checked(s.Background(c.Ink), s.TextColor(c.Ground), s.FontWeight(s.Semibold)),
	).Checked(current).OnClick(onClick).Children(func() {
		ui.Text(strconv.Itoa(page))
	})
}

// p04PagerStep 是分页条的上一页和下一页箭头按钮；到头时禁用并淡到 30%。
func p04PagerStep(label, iconName string, enabled bool, c Colors, onClick func()) {
	ui.ButtonBase().Label(label).Style(
		s.Width(26), s.Height(26), s.Radius(kitRadiusSmall), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Background(s.Transparent),
		s.Cursor(s.CursorPointer), p04Wash,
		s.Hover(s.Background(c.Hover())),
		s.Pressed(s.Background(c.Active())),
		s.Disabled(s.Opacity(p04DisabledOpacity), s.Cursor(s.CursorDefault), s.Background(s.Transparent)),
	).Disabled(!enabled).OnClick(func() {
		if enabled {
			onClick()
		}
	}).Children(func() {
		icon(iconName, 13, c.Muted)
	})
}
