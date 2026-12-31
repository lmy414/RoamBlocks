package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 第 7 页「角色与推理」设置。
//
// 定稿：design/mio-ui v12 的 07-Settings-Budget.html 与 7.webp（1440×900，
// 深色）。#61 提供设置侧栏和「返回工作台 / 设置」顶栏，本页只画主体：
// 可用区域约 1140×832，内宽 720 居中，内边距上 36、左右 40、下 160。
// 数据全部来自本页的本地模拟状态，不读写真实配置。

func init() {
	registerPage(7, "角色与推理", p07Draw)
}

// p07FontSans 是定稿的 --font 栈，按 DirectWrite 的匹配顺序书写。
const p07FontSans = "Segoe UI, Microsoft YaHei UI, Microsoft YaHei, PingFang SC, Noto Sans SC, sans-serif"

// p07Wash 是定稿里的 rgba(255,255,255,α) 浅色叠加：分段底、次按钮和开关轨道。
// 07 页固定为深色，直接取定稿数值。
func p07Wash(alpha float32) s.Color { return s.RGBA(255, 255, 255, alpha) }

// p07Motion 是 .seg-btn 和 .st-select 的 140ms 颜色与按压过渡。
var p07Motion = ui.Animate(&ui.Transition{
	Colors: true, Pose: true,
	Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
})

// p07Choice 是一个可选项：Value 存进状态，Label 显示给用户。
type p07Choice struct {
	Value string
	Label string
}

// p07Role 是四行角色配置之一。
type p07Role struct {
	Title  string
	Desc   string
	Model  string // 默认模型
	Effort string // 默认推理档位
}

// p07Roles 的顺序与定稿 07 页一致：日常主聊、项目监听、项目统筹、独立审查。
var p07Roles = []p07Role{
	{"日常主聊", "直接对话与常规协作", "Claude Sonnet 4", "medium"},
	{"项目监听", "后台事件筛选与简短摘要", "Claude Haiku 4", "off"},
	{"项目统筹", "任务拆分、源码改动与推进", "Claude Opus 4", "high"},
	{"独立审查", "与执行模型隔离的质量复核", "GPT-5", "high"},
}

// 作用域：全局默认与当前项目 RoamBlocks。只有一个本地模拟项目。
const (
	p07ScopeGlobal = iota
	p07ScopeProject
)

var p07ScopeNames = [2]string{"全局默认", "RoamBlocks"}

// p07ModelOptions 是定稿里出现的四个模型，顺序同 15 页的供应商清单。
var p07ModelOptions = []p07Choice{
	{"Claude Opus 4", "Claude Opus 4"},
	{"Claude Sonnet 4", "Claude Sonnet 4"},
	{"Claude Haiku 4", "Claude Haiku 4"},
	{"GPT-5", "GPT-5"},
}

// p07EffortOptions 是 Pi 的七个推理档位，按从低到高排列。
var p07EffortOptions = []p07Choice{
	{"off", "关闭"},
	{"minimal", "极低"},
	{"low", "低"},
	{"medium", "中"},
	{"high", "高"},
	{"xhigh", "极高"},
	{"max", "最大"},
}

// p07OptionLabel 返回选项的显示文字，找不到时原样返回。
func p07OptionLabel(options []p07Choice, value string) string {
	for _, o := range options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// p07Values 是一行角色的模型与档位信号，按作用域各存一份。
type p07Values struct {
	model  *ui.Signal[string]
	effort *ui.Signal[string]
}

// p07State 是本页的本地状态，保存在 App.Local 里，切页后保留。
type p07State struct {
	scope      *ui.Signal[int]  // 当前作用域
	values     [][]p07Values    // [作用域][角色行]，作用域 0 为全局默认，其余为项目 Bot
	scopeNames []string         // 分段标签
	projectIDs []string         // 与作用域同下标；全局为空串
	downgrade  *ui.Signal[bool] // 预算内自动降级，不随作用域切换
	resetOpen  *ui.Signal[bool] // 重置确认弹层
	syncing    bool
}

// p07Scopes 返回本页作用域标签与对应项目编号：全局默认在前，随后是各活跃项目 Bot。
func p07Scopes(d *Demo) ([]string, []string) {
	labels := []string{"全局默认"}
	ids := []string{""}
	if d != nil {
		for _, c := range d.ProjectBots() {
			label := c.Name
			if c.ID == ContactBotID {
				label = p07ScopeNames[1]
			}
			labels = append(labels, label)
			ids = append(ids, c.ID)
		}
	}
	if len(labels) == 1 {
		labels = append(labels, p07ScopeNames[1])
		ids = append(ids, ContactBotID)
	}
	return labels, ids
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ensureScopes 按当前项目列表调整作用域槽位，保留已有行信号。
func (st *p07State) ensureScopes(labels, ids []string) {
	if sameStrings(st.projectIDs, ids) && len(st.values) == len(ids) {
		st.scopeNames = labels
		return
	}
	old := st.values
	st.scopeNames = labels
	st.projectIDs = append([]string(nil), ids...)
	st.values = make([][]p07Values, len(ids))
	for si := range ids {
		rows := make([]p07Values, len(p07Roles))
		for ri := range p07Roles {
			if si < len(old) && ri < len(old[si]) && old[si][ri].model != nil {
				rows[ri] = old[si][ri]
			} else {
				rows[ri] = p07Values{model: ui.NewSignal(""), effort: ui.NewSignal("")}
			}
		}
		st.values[si] = rows
	}
	if st.scope.Peek() >= len(ids) {
		st.scope.Set(p07ScopeGlobal)
	}
}

func newP07State(a *App) *p07State {
	st := &p07State{
		scope:     ui.NewSignal(p07ScopeGlobal),
		downgrade: ui.NewSignal(true),
		resetOpen: ui.NewSignal(false),
	}
	if a != nil {
		d := a.Demo()
		labels, ids := p07Scopes(d)
		st.scopeNames = labels
		st.projectIDs = append([]string(nil), ids...)
		st.values = make([][]p07Values, len(ids))
		for si, pid := range ids {
			rows := make([]p07Values, len(p07Roles))
			for ri, role := range longTermRoles {
				var cfg RoleConfig
				if si == 0 {
					cfg = d.GlobalRole(role)
				} else {
					cfg, _ = d.ProjectRole(pid, role)
				}
				rows[ri] = p07Values{
					model:  ui.NewSignal(cfg.Model),
					effort: ui.NewSignal(cfg.Effort),
				}
			}
			st.values[si] = rows
		}
		if c := d.ensureModelConfig(); c != nil {
			st.downgrade = ui.NewSignal(c.Downgrade)
		}
		return st
	}
	labels, ids := []string{"全局默认", p07ScopeNames[1]}, []string{"", ContactBotID}
	st.scopeNames = labels
	st.projectIDs = ids
	st.values = make([][]p07Values, len(ids))
	for si := range ids {
		rows := make([]p07Values, len(p07Roles))
		for ri := range p07Roles {
			def := defaultRoles[longTermRoles[ri]]
			rows[ri] = p07Values{
				model:  ui.NewSignal(def.Model),
				effort: ui.NewSignal(def.Effort),
			}
		}
		st.values[si] = rows
	}
	return st
}

// p07StateOf 取本页状态，第一次调用时由 App.Local 建好。
func p07StateOf(a *App) *p07State {
	if st, ok := a.Local("page07", func() any { return newP07State(a) }).(*p07State); ok && st != nil {
		return st
	}
	return newP07State(a)
}

// p07SyncFromDemo 把共享模型配置的作用域、每行生效值与降级开关同步到本页信号。
func p07SyncFromDemo(a *App, st *p07State) {
	if a == nil || st == nil {
		return
	}
	d := a.Demo()
	labels, ids := p07Scopes(d)
	st.ensureScopes(labels, ids)
	wasSyncing := st.syncing
	st.syncing = true
	for si, pid := range ids {
		for ri, role := range longTermRoles {
			var cfg RoleConfig
			if si == 0 {
				cfg = d.GlobalRole(role)
			} else {
				cfg, _ = d.ProjectRole(pid, role)
			}
			v := &st.values[si][ri]
			if v.model.Peek() != cfg.Model {
				v.model.Set(cfg.Model)
			}
			if v.effort.Peek() != cfg.Effort {
				v.effort.Set(cfg.Effort)
			}
		}
	}
	if c := d.ensureModelConfig(); c != nil && st.downgrade.Peek() != c.Downgrade {
		st.downgrade.Set(c.Downgrade)
	}
	st.syncing = wasSyncing
}

// p07OnValuesChanged 在用户从下拉选定模型或档位后写回共享配置对应作用域。
func p07OnValuesChanged(a *App, st *p07State, scope, row int) {
	if a == nil || st == nil || st.syncing {
		return
	}
	if scope < 0 || scope >= len(st.values) || row < 0 || row >= len(st.values[scope]) {
		return
	}
	v := st.values[scope][row]
	role := longTermRoles[row]
	d := a.Demo()
	var cur RoleConfig
	pid := ""
	if scope == 0 {
		cur = d.GlobalRole(role)
	} else {
		if scope >= len(st.projectIDs) {
			return
		}
		pid = st.projectIDs[scope]
		cur, _ = d.ProjectRole(pid, role)
	}
	model, effort := v.model.Peek(), v.effort.Peek()
	if model == cur.Model && effort == cur.Effort {
		return
	}
	if scope == 0 {
		_ = d.SetGlobalRole(role, model, effort)
	} else {
		_ = d.SetProjectRole(pid, role, model, effort)
	}
	p07SyncFromDemo(a, st)
}

// reset 恢复当前作用域的继承/默认值：全局恢复内置默认，项目清除该项目的角色覆盖。
// 降级开关、其他项目作用域与会话显式指定均不受影响。
func (st *p07State) reset(a *App, scope int) {
	if a == nil || scope < 0 || scope >= len(st.values) {
		return
	}
	d := a.Demo()
	if scope == 0 {
		_ = d.ResetGlobalRoles()
	} else if scope < len(st.projectIDs) {
		_ = d.ResetProjectRoleOverrides(st.projectIDs[scope])
	}
	p07SyncFromDemo(a, st)
}

func p07Draw(a *App) {
	st := p07StateOf(a)
	ui.Watch(a.DemoVersion().Get, func(_, _ uint64) {
		p07SyncFromDemo(a, st)
	})
	c := palette(false)
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(36, 40, 160),
		s.Background(c.Card), s.Font(p07FontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
		).Children(func() {
			p07Head(a, st, c)
			p07Rows(a, st, c)
			p07Foot(a, st, c)
		})
	})
}

// p07Head 是标题区和作用域切换。
func p07Head(a *App, st *p07State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("角色与推理").Style(
				s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("按会话角色分配默认模型与推理档位。").Style(
				s.FontSize(kitFont(13)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		p07ScopeTabs(a, st, c)
	})
}

// p07ScopeTabs 是「全局默认 / RoamBlocks」分段切换。用 TabsBase，方向键和
// Home、End 都能切换，选中项带 Checked 状态，外观沿用定稿的 .seg。
func p07ScopeTabs(a *App, st *p07State, c Colors) {
	tabs := ui.TabsBase(st.scope)
	tabs.List.Label("作用域").Style(
		s.Padding(2), s.Radius(7), s.Background(p07Wash(0.04)),
		s.NoShrink(true), s.Align(s.Center),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			for _, name := range st.scopeNames {
				name := name
				tabs.Tab().Label(name).Style(
					s.Height(24), s.Padding(0, 10), s.Radius(5),
					s.Cursor(s.CursorPointer), s.FontSize(kitFont(12)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Subtle), p07Motion,
					s.Hover(s.TextColor(c.Muted)),
					s.Pressed(s.Background(p07Wash(0.06))),
					s.Checked(s.Background(c.Elevated), s.TextColor(c.Ink)),
				).Children(func() {
					ui.Text(name).Style(s.SingleLine(true))
				})
			}
		})
	})
}

// p07Rows 是四行角色加降级开关。切换作用域只重建四行角色，各行绑定到
// 对应作用域的信号上；模型目录变化时重建选项。
func p07Rows(a *App, st *p07State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			scope := st.scope.Get()
			for i := range p07Roles {
				p07RoleRow(a, st, scope, i, c)
			}
		})
		p07DowngradeRow(a, st, c)
	})
}

// p07RowStyle 是角色行的公共样式：上下 18、两侧 0，底部分隔线。
func p07RowStyle(c Colors) s.Attr {
	return s.Of(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(24),
		s.Padding(18, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)
}

// p07RowText 画行左侧的标题与说明。
func p07RowText(title, desc string, c Colors) {
	ui.Column().Style(s.MinWidth(0)).Children(func() {
		ui.Text(title).Style(
			s.FontSize(kitFont(14)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(desc).Style(
			s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(3),
		)
	})
}

// p07ModelChoices 按共享模型目录生成下拉选项；停用或不在目录中的当前模型
// 保留在列表里并标注「已停用」，不静默替换用户选择。
func p07ModelChoices(d *Demo, current string) []p07Choice {
	names := d.ModelCatalog()
	out := make([]p07Choice, 0, len(names)+1)
	hasCurrent := false
	for _, name := range names {
		label := name
		if !d.ModelAvailable(name) {
			label = name + "（已停用）"
		}
		out = append(out, p07Choice{Value: name, Label: label})
		if strings.EqualFold(name, current) {
			hasCurrent = true
		}
	}
	if strings.TrimSpace(current) != "" && !hasCurrent {
		out = append(out, p07Choice{Value: current, Label: current + "（已停用）"})
	}
	return out
}

func p07RoleRow(a *App, st *p07State, scope, i int, c Colors) {
	role := p07Roles[i]
	if scope < 0 || scope >= len(st.values) || i >= len(st.values[scope]) {
		return
	}
	v := &st.values[scope][i]
	ui.Watch(v.model.Get, func(_, _ string) { p07OnValuesChanged(a, st, scope, i) })
	ui.Watch(v.effort.Get, func(_, _ string) { p07OnValuesChanged(a, st, scope, i) })
	ui.Row().Style(p07RowStyle(c)).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text(role.Title).Style(
				s.FontSize(kitFont(14)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(role.Desc).Style(
				s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(3),
			)
			ui.Show(func() bool { return !a.Demo().ModelAvailable(v.model.Get()) }, func() {
				ui.Text("模型已停用，请重新选择").Style(
					s.FontSize(kitFont(12)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneWarn)), s.MarginTop(3),
				)
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			choices := p07ModelChoices(a.Demo(), v.model.Get())
			p07Select(v.model, role.Title+"模型", choices, 136, c)
			p07Select(v.effort, role.Title+"推理档位", p07EffortOptions, 82, c)
		})
	})
}

// p07Select 画一个模型或档位下拉。触发器沿用定稿 .st-select 的 32 高圆角框，
// 弹出层沿用重置弹层的底色、描边和阴影；方向键、Esc 和输入首字母由 SelectBase
// 处理。
func p07Select(sig *ui.Signal[string], label string, options []p07Choice, width float32, c Colors) {
	sel := ui.SelectBase(sig)
	sel.Trigger.Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Height(32), s.MinWidth(width), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(7), s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(p07FontSans), s.FontSize(kitFont(12)), s.TextColor(c.Ink), s.Cursor(s.CursorPointer),
		p07Motion,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
	).Children(func() {
		ui.Text(func() string { return p07OptionLabel(options, sig.Get()) }).
			Style(s.Grow(1), s.SingleLine(true))
		icon("chevron-down", 13, c.Ink)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(4), s.Radius(10), s.Background(c.Elevated), s.Font(p07FontSans),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, opt := range options {
			opt := opt
			sel.Item(opt.Value).Label(opt.Label).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(0, 8), s.MinHeight(28), s.Radius(6),
				s.Cursor(s.CursorPointer), s.FontSize(kitFont(12)), s.LineHeight(1.5),
				s.TextColor(c.Ink), p07Motion,
				s.Focused(s.Background(p07Wash(0.08))),
			).Children(func() {
				ui.Row().Style(
					s.Width(12), s.Height(12), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Opacity(func() float64 {
						if sig.Get() == opt.Value {
							return 1
						}
						return 0
					}),
				).Children(func() {
					icon("check", 12, c.Ink)
				})
				ui.Text(opt.Label).Style(s.SingleLine(true))
			})
		}
	})
}

// p07DowngradeRow 是第五行：预算内自动降级开关。
func p07DowngradeRow(a *App, st *p07State, c Colors) {
	ui.Row().Style(p07RowStyle(c)).Children(func() {
		p07RowText("预算内自动降级", "接近上限时优先切换轻量模型", c)
		sw := kitSwitch(false, st.downgrade).Label("预算内自动降级")
		sw.OnChange(func() {
			if a == nil {
				return
			}
			d := a.Demo()
			cfg := d.ensureModelConfig()
			if cfg.Downgrade != st.downgrade.Peek() {
				cfg.Downgrade = st.downgrade.Peek()
				d.Touch()
			}
		})
	})
}

// p07Foot 是底部的恢复默认配置按钮、预算入口和就地重置弹层。
func p07Foot(a *App, st *p07State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingTop(12),
	).Children(func() {
		reset := kitButtonWith(false, kitBtnDanger, "恢复默认配置", func() {
			st.resetOpen.Set(!st.resetOpen.Peek())
		}, func() {
			icon("rotate-ccw", 14, c.Muted)
			ui.Text("恢复默认配置").Style(s.SingleLine(true))
		}).Style(s.Gap(6), s.FontWeight(s.Regular))
		reset.Expanded(st.resetOpen)

		budget := ui.ButtonBase().Label("用量与预算请前往左侧独立页管理")
		budget.Style(
			s.Height(32), s.Padding(0), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent), s.FontSize(kitFont(12)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), p07Motion,
			s.Hover(s.TextColor(c.Muted), s.Underline(true)),
		).OnClick(func() { a.GoTo(15) })
		budget.Children(func() {
			ui.Text("用量与预算请前往左侧独立页管理").Style(s.SingleLine(true))
		})

		p07ResetPopover(a, st, reset, c)
	})
}

// p07ResetPopover 是恢复默认配置的就地确认弹层，锚在恢复按钮下方 2 DIP，
// 宽 268。Esc、点外面和「取消」都只关闭弹层；「确认重置」才还原当前作用域
// 的四行角色配置。
func p07ResetPopover(a *App, st *p07State, anchor ui.Element, c Colors) {
	ui.Popover(anchor, st.resetOpen, func(panel ui.Element) {
		panel.Role(ui.RoleAlertDialog).Label("确认恢复默认配置")
		panel.Style(
			s.Width(268), s.Padding(14), s.Radius(10),
			s.Background(c.Elevated), s.Font(p07FontSans),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
			s.Gap(10),
		)
		ui.Text("重置 4 项角色配置？").Style(
			s.FontSize(kitFont(13)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(func() string {
			name := ""
			if idx := st.scope.Get(); idx >= 0 && idx < len(st.scopeNames) {
				name = st.scopeNames[idx]
			}
			return "仅影响当前「" + name + "」作用域。"
		}).Style(s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle))
		ui.Row().Style(s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() {
				st.resetOpen.Set(false)
			}).AutoFocus().Style(s.FontWeight(s.Regular))
			kitButton(false, kitBtnPrimary, "确认重置", func() {
				st.reset(a, st.scope.Peek())
				st.resetOpen.Set(false)
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 2})
}
