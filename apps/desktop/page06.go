package main

// 第 6 页「定时与记忆」：左侧定时计划与执行记录，右栏长期记忆。
//
// 定稿：design/mio-ui v12 的 06-Memory-Schedule.html（1440×900，深色）。
// 主卡片顶栏由 #62 绘制（52px），本页在其下画页面标题区、可滚动的计划与
// 执行历史，以及底部的撤销提示条；右栏由本页 registerPanel 注册，自绘
// 52px「长期记忆」标题行、搜索框和记忆列表（#61 不对 06 页绘制工具页签）。
//
// 所有状态都是本页的本地模拟状态：3 项示例计划、16 条执行记录和共享记忆
// 存储里的 18 条模拟记忆。新建、暂停/恢复、撤回、搜索和展开更多只改
// App.Local 里的内存状态，不启动定时器、不执行计划、不读写真实文件。
// 与 13 页共用的记忆模型见 page06_memory.go。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(6, "定时与记忆 · 计划任务与长期记忆", p06Draw)
	registerPanel(6, p06Panel)
}

// p06Plan 是一项示例定时计划。真正改变状态的只有 paused 信号；其余文字
// 来自定稿或新建计划时的本地输入。
type p06Plan struct {
	ID       string
	Title    string
	Owner    string // "mio" | "eng"
	Cron     string
	LastTime string           // 上次执行时间，如「今天 09:00」；空表示尚未执行
	Result   string           // 上次结果，如「通过」「归档 4 条」
	active   *ui.Signal[bool] // 开关打开表示计划启用，关闭即暂停
}

// p06Toast 是底部撤销提示条的状态；Text 为空表示不显示。
type p06Toast struct {
	Text          string
	PlanID        string
	RestoreActive bool
}

// p06State 是第 6 页的本地状态，保存在 App.Local 中。
type p06State struct {
	plans       []*p06Plan
	rev         *ui.Signal[int] // 新建计划后让列表和计数重绘
	nextID      int
	showAllRuns *ui.Signal[bool]
	showAllMem  *ui.Signal[bool]
	query       *ui.Signal[string]
	newOpen     *ui.Signal[bool]
	newName     *ui.Signal[string]
	newCron     *ui.Signal[string]
	toast       *ui.Signal[p06Toast]
}

func newP06State() *p06State {
	st := &p06State{
		rev:         ui.NewSignal(0),
		nextID:      1,
		showAllRuns: ui.NewSignal(false),
		showAllMem:  ui.NewSignal(false),
		query:       ui.NewSignal(""),
		newOpen:     ui.NewSignal(false),
		newName:     ui.NewSignal(""),
		newCron:     ui.NewSignal(""),
		toast: ui.NewSignal(p06Toast{
			Text: "已暂停 1 项计划", PlanID: "plan-weekly", RestoreActive: true,
		}),
	}
	st.plans = []*p06Plan{
		{ID: "plan-build", Title: "每日构建与依赖检查", Owner: "eng", Cron: "0 9 * * 1-5",
			LastTime: "今天 09:00", Result: "通过", active: ui.NewSignal(true)},
		{ID: "plan-archive", Title: "会话归档与记忆整理", Owner: "mio", Cron: "0 23 * * *",
			LastTime: "昨天 23:00", Result: "归档 4 条", active: ui.NewSignal(true)},
		{ID: "plan-weekly", Title: "周报摘要与待验收汇总", Owner: "mio", Cron: "0 18 * * 5",
			LastTime: "上周五", Result: "已生成周报", active: ui.NewSignal(false)},
	}
	return st
}

func p06StateOf(a *App) *p06State {
	if st, ok := a.Local("page06", func() any { return newP06State() }).(*p06State); ok && st != nil {
		return st
	}
	return newP06State()
}

// metaText 是计划标题下方的状态文字：运行中显示上次时间与结果，暂停时
// 以「已暂停」结尾，新建未执行的计划显示「等待首次运行」。
func (p *p06Plan) metaText() string {
	if !p.active.Get() {
		if p.LastTime != "" {
			return p.LastTime + " · 已暂停"
		}
		return "已暂停"
	}
	if p.LastTime == "" {
		return "等待首次运行"
	}
	return p.LastTime + " · " + p.Result
}

func p06OnToggle(st *p06State, p *p06Plan) {
	active := p.active.Peek()
	text := "已恢复 1 项计划"
	if !active {
		text = "已暂停 1 项计划"
	}
	st.toast.Set(p06Toast{Text: text, PlanID: p.ID, RestoreActive: !active})
}

func p06Undo(st *p06State) {
	t := st.toast.Peek()
	if t.PlanID != "" {
		for _, p := range st.plans {
			if p.ID == t.PlanID {
				p.active.Set(t.RestoreActive)
				break
			}
		}
	}
	st.toast.Set(p06Toast{})
}

func p06OpenNew(st *p06State) {
	st.newName.Set("")
	st.newCron.Set("")
	st.newOpen.Set(true)
}

func p06CreatePlan(st *p06State) {
	name := strings.TrimSpace(st.newName.Peek())
	if name == "" {
		return
	}
	cron := strings.TrimSpace(st.newCron.Peek())
	if cron == "" {
		cron = "0 9 * * 1-5"
	}
	st.plans = append(st.plans, &p06Plan{
		ID:    fmt.Sprintf("plan-custom-%d", st.nextID),
		Title: name, Owner: "mio", Cron: cron,
		active: ui.NewSignal(true),
	})
	st.nextID++
	st.newOpen.Set(false)
	st.rev.Set(st.rev.Peek() + 1)
}

// p06Run 是一条执行历史。
type p06Run struct {
	Tone kitTone
	Name string
	Note string
	Time string
}

const p06RunsInitial = 4

var p06Runs = []p06Run{
	{kitToneOK, "每日构建与依赖检查", "通过 · 42s", "今天 09:00"},
	{kitToneOK, "会话归档与记忆整理", "归档 4 条", "昨天 23:00"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 39s", "昨天 09:00"},
	{kitToneWarn, "会话归档与记忆整理", "跳过 1 条锁文件", "2 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 41s", "3 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 3 条", "3 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 44s", "4 天前"},
	{kitToneWarn, "周报摘要与待验收汇总", "跳过：无待验收项", "4 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 40s", "5 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 5 条", "5 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 43s", "6 天前"},
	{kitToneWarn, "会话归档与记忆整理", "跳过 1 条锁文件", "6 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 38s", "7 天前"},
	{kitToneOK, "周报摘要与待验收汇总", "已生成周报", "7 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 45s", "8 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 2 条", "8 天前"},
}

func p06Avatar(owner string, size float32) {
	if owner == "mio" {
		avatar(true, size)
		return
	}
	avatar(false, size)
}

// p06Draw 画主卡片里第 6 页的内容（顶栏 52px 由 #62 画）。
func p06Draw(a *App) {
	st := p06StateOf(a)
	c := palette(false)

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(c.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	).Children(func() {
		p06Head(st, c)
		p06Scroll(st, c)
		ui.Dynamic(func() {
			if st.toast.Get().Text != "" {
				p06Dock(st, c)
			}
		})
	})

	p06NewDialog(st, c)
}

func p06Head(st *p06State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(22, 28, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Text("定时计划").Style(
				s.FontSize(18), s.FontWeight(s.Semibold), s.LetterSpacing(-0.36),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(func() string {
				st.rev.Get()
				return fmt.Sprintf("%d 项", len(st.plans))
			}).Style(
				s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"),
			)
		})
		btn := kitButtonWith(false, kitBtnPrimary, "新建计划", func() { p06OpenNew(st) }, func() {
			icon("plus", 13, c.OnAccent())
			ui.Text("新建计划")
		})
		btn.Style(s.Height(30), s.Padding(0, 12), s.Gap(5))
	})
}

func p06Scroll(st *p06State, c Colors) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 28, 20),
	).Label("计划与执行记录").Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Direction(s.Vertical),
		).Children(func() {
			ui.Dynamic(func() {
				st.rev.Get()
				for _, p := range st.plans {
					p06PlanRow(st, p, c)
				}
			})
			p06History(st, c)
		})
	})
}

func p06PlanRow(st *p06State, p *p06Plan, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(15, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4), s.Direction(s.Vertical)).Children(func() {
			ui.Text(p.Title).Style(
				s.FontSize(14), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
				p06Avatar(p.Owner, 16)
				ui.Text(p.Cron).Style(
					kitMonoStyle(false), s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
				)
				ui.Text("·").Style(
					s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				ui.Text(func() string { return p.metaText() }).Style(
					s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
				)
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
			sw := kitSwitch(false, p.active)
			sw.Label(p.Title)
			sw.OnChange(func() { p06OnToggle(st, p) })
		})
	})
}

func p06History(st *p06State, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.PaddingTop(26), s.Direction(s.Vertical),
	).Children(func() {
		ui.Text("最近执行").Style(
			s.Width(s.Fill), s.Padding(0, 4, 8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.LineHeight(1.5),
			s.TextColor(c.Subtle),
		)
		for _, run := range p06Runs[:p06RunsInitial] {
			p06RunRow(run, c)
		}
		ui.Show(st.showAllRuns, func() {
			for _, run := range p06Runs[p06RunsInitial:] {
				p06RunRow(run, c)
			}
		})
		p06FoldButton(false,
			func() bool { return st.showAllRuns.Get() },
			func() string {
				if st.showAllRuns.Get() {
					return "收起"
				}
				return fmt.Sprintf("再显示 %d 条", len(p06Runs)-p06RunsInitial)
			},
			func() { st.showAllRuns.Set(!st.showAllRuns.Peek()) },
			s.Margin(10, 4, 0), s.AlignSelf(s.Start),
		)
	})
}

func p06RunRow(run p06Run, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(11, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Box().Style(s.Width(12), s.NoShrink(true)).Children(func() {
			kitDot(false, run.Tone)
		})
		ui.Text(run.Name).Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true), s.MaxLines(1),
		)
		ui.Text(run.Note).Style(
			s.Width(128), s.NoShrink(true), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
			s.TextColor(c.Subtle), s.TextAlign(s.End), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
		ui.Text(run.Time).Style(
			s.Width(72), s.NoShrink(true), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
			s.TextColor(c.Subtle), s.TextAlign(s.End), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
	})
}

// p06FoldButton 画「再显示 N 条 / 收起」：12px 图标加 12px 中等字重文字，
// 展开时箭头旋转 180 度，与定稿 .fold-btn-plain 一致。
func p06FoldButton(light bool, open func() bool, label func() string, onClick func(), extra ...s.Attr) ui.Element {
	c := palette(light)
	attrs := []s.Attr{
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(4, 0),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium),
		s.TextColor(c.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.TextColor(c.Ink)),
	}
	attrs = append(attrs, extra...)
	el := ui.Button("").Style(attrs...).Label(label).OnClick(onClick)
	el.Children(func() {
		ui.Box().Style(
			s.Width(12), s.Height(12), s.NoShrink(true),
			s.Rotate(func() float64 {
				if open() {
					return 180
				}
				return 0
			}),
		).Children(func() {
			icon("chevron-down", 12, c.Muted)
		})
		ui.Text(label)
	})
	return el
}

// p06Dock 是底部居中的撤销提示条（.composer-dock + .undo-toast）。
func p06Dock(st *p06State, c Colors) {
	t := st.toast.Get()
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(10, 28, 16),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.Height(36),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
			s.Padding(0, 12), s.Radius(8),
			s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				icon("clock", 14, c.Ink)
				ui.Text(t.Text).Style(s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Ink))
			})
			undo := ui.Button("").Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
				s.Height(24), s.Padding(0, 9), s.Radius(5), s.NoShrink(true),
				s.Background(c.Veil(0.08)), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.14))),
			).Label("撤回").OnClick(func() { p06Undo(st) })
			undo.Children(func() {
				icon("undo-2", 12, c.Ink)
				ui.Text("撤回")
			})
		})
	})
}

// p06NewDialog 是「新建计划」的本地模拟弹层：只保存示例计划，不启动定时器。
func p06NewDialog(st *p06State, c Colors) {
	ui.Dialog(st.newOpen, func(panel ui.Element) {
		panel.Label("新建计划").Style(
			s.Width(380), s.Direction(s.Vertical), s.Padding(18), s.Gap(12), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
		)
		ui.Text("新建计划").Style(
			s.FontSize(15), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("仅保存本地示例状态，不启动定时器，也不会执行任务。").Style(
			s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)

		ui.Text("计划名称（必填）").Style(
			s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
		)
		name := kitInput(false, st.newName, "例如：每日依赖巡检")
		name.Style(s.Width(s.Fill))
		name.Label("计划名称")

		ui.Text("执行周期（Cron）").Style(
			s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
		)
		cron := kitInput(false, st.newCron, "例如：0 9 * * 1-5")
		cron.Style(s.Width(s.Fill))
		cron.Label("Cron 表达式")

		ui.Row().Style(
			s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.MarginTop(4),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() { st.newOpen.Set(false) })
			create := kitButton(false, kitBtnPrimary, "创建计划", func() { p06CreatePlan(st) })
			create.Disabled(func() bool { return strings.TrimSpace(st.newName.Get()) == "" })
		})
	})
}

// p06Panel 画右栏「长期记忆」：自绘 52px 标题行、搜索框和可展开的记忆列表。
func p06Panel(a *App) {
	st := p06StateOf(a)
	store := memoryStoreFor(a)
	c := palette(false)

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(c.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				icon("brain", 14, c.Ink)
				ui.Text("长期记忆").Style(
					s.FontSize(13), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(c.Ink),
				)
			})
			ui.Text(func() string { return p06MemCount(store, st) }).Style(
				s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"),
			)
		})

		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 16),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(kitInputHeight), s.Align(s.Center), s.Gap(8),
				s.Padding(0, 10), s.Radius(kitRadiusField), s.Background(c.Veil(0.035)),
			).Children(func() {
				icon("search", 14, c.Subtle)
				in := ui.TextInput(st.query).Placeholder("搜索记忆…")
				in.Style(
					s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0),
					s.Background(s.Transparent), s.BorderWidth(0),
					s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.TextColor(c.Ink),
					s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
					s.SelectionColor(c.Ink.Alpha(0.2)),
				)
				in.Label("搜索记忆")
			})
		})

		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(6, 16, 14),
		).Label("记忆列表").Children(func() {
			ui.Dynamic(func() {
				_ = store.Version().Get()
				q := strings.TrimSpace(st.query.Get())
				if q != "" {
					matches := store.Search(q)
					if len(matches) == 0 {
						ui.Text("没有匹配的记忆").Style(
							s.Padding(13, 0), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
							s.TextColor(c.Subtle),
						)
						return
					}
					for _, m := range matches {
						p06MemItem(m, c)
					}
					return
				}
				items := store.All()
				showAll := st.showAllMem.Get()
				shown := items
				if !showAll && len(shown) > 4 {
					shown = shown[:4]
				}
				for _, m := range shown {
					p06MemItem(m, c)
				}
				if len(items) > 4 {
					p06FoldButton(false,
						func() bool { return st.showAllMem.Get() },
						func() string {
							if st.showAllMem.Get() {
								return "收起"
							}
							return fmt.Sprintf("再显示 %d 条", len(items)-4)
						},
						func() { st.showAllMem.Set(!st.showAllMem.Peek()) },
						s.MarginTop(10), s.AlignSelf(s.Start),
					)
				}
			})
		})
	})
}

func p06MemCount(store *MemoryStore, st *p06State) string {
	_ = store.Version().Get()
	total := store.Count()
	q := strings.TrimSpace(st.query.Get())
	if q == "" {
		return fmt.Sprintf("%d 条", total)
	}
	return fmt.Sprintf("%d / %d 条", len(store.Search(q)), total)
}

func p06MemItem(m *Memory, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
		s.Padding(13, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(m.Title).Style(
			s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(m.Summary).Style(
			s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.MarginTop(2),
		).Children(func() {
			ui.Text(m.ShortCategory()+" · "+m.Recency).Style(
				s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
			)
		})
	})
}
