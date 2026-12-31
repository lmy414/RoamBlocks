package main

// 第 12 页「Bot 右键菜单与设置」：RoamBlocks 工程 Bot 的本地配置页。
//
// 定稿：design/mio-ui v12 的 12-Bot-Create-Edit.html 与 12.webp（1440×900，
// 深色）。页面入口是左侧栏项目 Bots 右键「RoamBlocks 工程 Bot」→ Bot 设置，
// 也可以从设置侧栏「Bot 与权限」进入。主卡片顶栏 52px 由 #62 绘制（#61 在
// 没有 #62 时画回退顶栏），本页只画主体，不注册右栏。
//
// 页面只编辑现有演示 Bot（Demo.Contact("roamblocks")）：头像、名称、示例
// 项目目录、独立 Git 工作树、源码修改权限、PR 强制独立审查、默认模型与推理
// 档位。全部是本地内存状态：不读写真实目录、配置、权限或模型接口；取消只
// 丢弃草稿，保存只更新演示联系人和本页本地字段。头像与名称保存后通过
// DemoVersion 同步到侧栏和会话标签（见 shell_sidebar.go、tabs.go）。

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(12, "Bot 右键菜单与设置 · 身份、目录与改码授权", p12Draw)
}

const (
	// p12InnerWidth 是定稿 .settings-inner 的内联 max-width:680px。
	p12InnerWidth = 680

	p12DefaultDir    = "owner/RoamBlocks"
	p12DefaultModel  = "Claude Opus 4"
	p12DefaultEffort = "high"
	p12PermReadOnly  = 0
	p12PermWrite     = 1
)

// p12SampleDirs 是「选择目录」弹层里的合成示例目录，不访问文件系统。
var p12SampleDirs = []string{
	"owner/RoamBlocks",
	"owner/RoamBlocks-web",
	"owner/mio-docs",
}

// p12Choice 是模型或推理档位的一个选项。
type p12Choice struct {
	Value string
	Label string
}

// p12ModelOptions 与 07 页模型候选一致，全部为演示数据。
var p12ModelOptions = []p12Choice{
	{"Claude Opus 4", "Claude Opus 4"},
	{"Claude Sonnet 4", "Claude Sonnet 4"},
	{"Claude Haiku 4", "Claude Haiku 4"},
	{"GPT-5", "GPT-5"},
}

// p12EffortOptions 是推理档位，默认「高」。
var p12EffortOptions = []p12Choice{
	{"off", "关闭"},
	{"minimal", "极低"},
	{"low", "低"},
	{"medium", "中"},
	{"high", "高"},
	{"xhigh", "极高"},
	{"max", "最大"},
}

// p12Saved 是联系人结构之外的本地保存值；名称与头像存在 Demo.Contact 上。
type p12Saved struct {
	dir      string
	worktree bool
	perm     int
	review   bool
	model    string
	effort   string
}

// p12State 是本页的本地状态，保存在 App.Local("page12") 里，切页后保留。
// 带信号的字段是正在编辑的草稿；saved 是最近一次保存的值；菜单字段由
// page12_menu.go 的整窗浮层使用。
type p12State struct {
	avatar   *ui.Signal[string]
	name     *ui.Signal[string]
	dir      *ui.Signal[string]
	worktree *ui.Signal[bool]
	perm     *ui.Signal[int]
	review   *ui.Signal[bool]
	model    *ui.Signal[string]
	effort   *ui.Signal[string]

	saved  p12Saved
	notice *ui.Signal[string]
	err    *ui.Signal[string]

	dirOpen *ui.Signal[bool]

	// 右键菜单状态（page12_menu.go）与本地「移除 / 恢复」开关。
	menuOpen *ui.Signal[bool]
	menuX    *ui.Signal[float32]
	menuY    *ui.Signal[float32]
	menuHi   *ui.Signal[int]
	paused   *ui.Signal[bool]
	removed  *ui.Signal[bool]

	// 「打开项目目录」的本地示例目录弹层（不读真实文件系统）。
	dirViewOpen *ui.Signal[bool]
	dirViewPath *ui.Signal[string]
}

func newP12State(a *App) *p12State {
	name := "RoamBlocks 工程 Bot"
	avatarID := p12AvatarEng
	if a != nil {
		if d := a.Demo(); d != nil {
			if c := d.Contact(ContactBotID); c != nil {
				if c.Name != "" {
					name = c.Name
				}
				if c.Avatar != "" {
					avatarID = p12NormalizeAvatar(c.Avatar)
				}
			}
		}
	}
	saved := p12Saved{
		dir:      p12DefaultDir,
		worktree: true,
		perm:     p12PermWrite,
		review:   true,
		model:    p12DefaultModel,
		effort:   p12DefaultEffort,
	}
	return &p12State{
		avatar:      ui.NewSignal(avatarID),
		name:        ui.NewSignal(name),
		dir:         ui.NewSignal(saved.dir),
		worktree:    ui.NewSignal(saved.worktree),
		perm:        ui.NewSignal(saved.perm),
		review:      ui.NewSignal(saved.review),
		model:       ui.NewSignal(saved.model),
		effort:      ui.NewSignal(saved.effort),
		saved:       saved,
		notice:      ui.NewSignal(""),
		err:         ui.NewSignal(""),
		dirOpen:     ui.NewSignal(false),
		menuOpen:    ui.NewSignal(false),
		menuX:       ui.NewSignal(float32(p12MenuLeft)),
		menuY:       ui.NewSignal(float32(p12MenuTop)),
		menuHi:      ui.NewSignal(0),
		paused:      ui.NewSignal(false),
		removed:     ui.NewSignal(false),
		dirViewOpen: ui.NewSignal(false),
		dirViewPath: ui.NewSignal(p12DefaultDir),
	}
}

func p12StateOf(a *App) *p12State {
	if st, ok := a.Local("page12", func() any { return newP12State(a) }).(*p12State); ok && st != nil {
		return st
	}
	return newP12State(a)
}

// p12ResetDraft 把草稿还原成最近一次保存的值（联系人名称/头像取当前演示
// 状态），并清掉提示。取消与重新从右键进入设置都走这里，不写任何状态。
func p12ResetDraft(a *App, st *p12State) {
	name := "RoamBlocks 工程 Bot"
	avatarID := p12AvatarEng
	if d := a.Demo(); d != nil {
		if c := d.Contact(ContactBotID); c != nil {
			if c.Name != "" {
				name = c.Name
			}
			if c.Avatar != "" {
				avatarID = p12NormalizeAvatar(c.Avatar)
			}
		}
	}
	st.name.Set(name)
	st.avatar.Set(avatarID)
	st.dir.Set(st.saved.dir)
	st.worktree.Set(st.saved.worktree)
	st.perm.Set(st.saved.perm)
	st.review.Set(st.saved.review)
	st.model.Set(st.saved.model)
	st.effort.Set(st.saved.effort)
	st.notice.Set("")
	st.err.Set("")
	st.dirOpen.Set(false)
}

// p12Save 把草稿写入本地演示状态。名称为空时拒绝保存；名称为首尾空白时
// 去掉空白。保存只改 Demo.Contact("roamblocks") 与本页 saved，不落盘。
func p12Save(a *App, st *p12State) {
	name := strings.TrimSpace(st.name.Peek())
	if name == "" {
		st.err.Set("Bot 名称不能为空，未保存。")
		st.notice.Set("")
		return
	}
	dir := strings.TrimSpace(st.dir.Peek())
	if dir == "" {
		dir = p12DefaultDir
	}
	avatarID := p12NormalizeAvatar(st.avatar.Peek())
	st.name.Set(name)
	st.dir.Set(dir)

	st.saved = p12Saved{
		dir:      dir,
		worktree: st.worktree.Peek(),
		perm:     st.perm.Peek(),
		review:   st.review.Peek(),
		model:    st.model.Peek(),
		effort:   st.effort.Peek(),
	}
	if d := a.Demo(); d != nil {
		if c := d.Contact(ContactBotID); c != nil {
			c.Name = name
			c.Avatar = avatarID
		}
		a.DemoChanged()
	}
	st.err.Set("")
	st.notice.Set("已保存到本地示例：侧栏与标签已同步。")
}

func p12Cancel(a *App, st *p12State) {
	p12ResetDraft(a, st)
}

// p12BotRemoved 报告本地示例是否已「移除」项目 Bot。只能在读取信号的
// 绑定里调用（侧栏 Show、标签 Dynamic 等）；事件处理用 p12BotRemovedNow。
func p12BotRemoved(a *App) bool {
	return p12StateOf(a).removed.Get()
}

// p12BotRemovedNow 是事件处理里读取移除状态的无订阅版本。
func p12BotRemovedNow(a *App) bool {
	return p12StateOf(a).removed.Peek()
}

// p12RestoreBot 撤销本地「移除此 Bot」：只清本页 removed 标记，不重建或
// 修改 Demo 联系人/会话，默认模拟集始终留在 Demo 中。
func p12RestoreBot(a *App) {
	st := p12StateOf(a)
	st.removed.Set(false)
	st.err.Set("")
	st.notice.Set("已恢复 RoamBlocks 工程 Bot（仅本地示例）。")
}

// p12Draw 画主卡片里第 12 页的主体（顶栏 52px 由外壳/顶栏绘制）。
func p12Draw(a *App) {
	st := p12StateOf(a)
	c := palette(false)
	ui.Show(func() bool { return !st.removed.Get() }, func() {
		p12SettingsView(a, st, c)
	})
	ui.Show(func() bool { return st.removed.Get() }, func() {
		p12RemovedView(a, st, c)
	})
	p12DirViewDialog(a, st, c)
}

// p12SettingsView 是 Bot 设置表单主体。
func p12SettingsView(a *App, st *p12State, c Colors) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(32, 40, 48),
		s.Background(c.Card), s.Font(kitFontSans),
	).Label("Bot 设置").Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p12InnerWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(24),
		).Children(func() {
			p12Head(a, st, c)
			p12Rows(st, c)
			p12Foot(a, st, c)
		})
	})
}

// p12RemovedView 是本地模拟移除后的空态：说明未删真实数据，并提供恢复
// 示例 Bot 的入口（侧栏同时显示恢复行，标签暂时隐藏 Bot 标签）。
func p12RemovedView(a *App, st *p12State, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(32), s.Gap(12), s.Font(kitFontSans),
	).Children(func() {
		ui.Box().Style(
			s.Width(48), s.Height(48), s.Radius(kitRadiusPill), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(c.Elevated),
		).Children(func() {
			icon("x", 22, c.Subtle)
		})
		ui.Text("已移除 RoamBlocks 工程 Bot").Style(kitTitleStyle(false), s.LineHeight(1.5))
		ui.Text("仅本地模拟移除，未删除真实 Bot、会话或配置。默认示例数据仍保留，可随时恢复。").Style(
			kitSubStyle(false), s.MaxWidth(440), s.TextAlign(s.Center),
		)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(4)).Children(func() {
			kitButton(false, kitBtnPrimary, "恢复示例 Bot", func() { p12RestoreBot(a) })
		})
	})
}

// p12DirEntries 是「项目目录」示例弹层里展示的合成条目，不来自真实文件系统。
var p12DirEntries = []struct {
	Icon string
	Name string
	Meta string
}{
	{"folder", "apps/desktop/", "示例目录"},
	{"folder", "docs/", "示例目录"},
	{"folder", "scripts/", "示例目录"},
	{"file-code", "AGENTS.md", "示例文件"},
	{"file-code", "TASKS.md", "示例文件"},
}

// p12DirViewDialog 是菜单「打开项目目录」的本地示例目录弹层：展示当前配置
// 目录与合成条目，并可直接定位到 10 页（工作区文件与 Diff，示例）；不调用
// 文件系统、不打开系统文件管理器。
func p12DirViewDialog(a *App, st *p12State, c Colors) {
	ui.Dialog(st.dirViewOpen, func(panel ui.Element) {
		panel.Label("示例项目目录").Style(
			s.Width(440), s.Direction(s.Vertical), s.Padding(18), s.Gap(12),
			s.Radius(16), s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
				icon("folder", 16, c.Ink)
				ui.Text("项目目录（本地示例）").Style(
					s.Font(kitFontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				)
			})
			closeBtn := kitIconButton(false, false, "关闭目录弹层", func() { st.dirViewOpen.Set(false) }, func() {
				icon("x", 16, c.Muted)
			})
			closeBtn.Style(s.Width(28), s.Height(28), s.Radius(kitRadiusSmall))
		})
		ui.Text(func() string { return "示例路径：" + st.dirViewPath.Get() }).Style(
			s.Font(kitFontMono), s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Muted),
		)
		ui.Text("仅展示合成的示例目录内容，不读取真实文件系统，也不会打开系统文件管理器。").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Padding(4), s.Gap(1),
			s.Radius(10), s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
		).Children(func() {
			for _, entry := range p12DirEntries {
				e := entry
				ui.Row().Style(
					s.Width(s.Fill), s.Height(28), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Gap(8), s.Padding(0, 8), s.Radius(6),
				).Children(func() {
					icon(e.Icon, 14, c.Muted)
					ui.Text(e.Name).Style(
						s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
						s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.TextColor(c.Ink),
					)
					ui.Text(e.Meta).Style(
						s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
						s.TextColor(c.Subtle), s.NoWrap(true),
					)
				})
			}
		})
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.MarginTop(2),
		).Children(func() {
			files := kitButtonWith(false, kitBtnSecondary, "在文件页查看（示例）", func() {
				st.dirViewOpen.Set(false)
				a.GoTo(10)
			}, func() {
				icon("folder", 13, c.Muted)
				ui.Text("在文件页查看（示例）")
			})
			_ = files
			kitButton(false, kitBtnPrimary, "关闭", func() { st.dirViewOpen.Set(false) })
		})
	})
}

func p12Head(a *App, st *p12State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
			ui.Text(func() string {
				return st.name.Get() + " · Bot 设置"
			}).Style(kitTitleStyle(false), s.LineHeight(1.5))
			ui.Text("右键任意项目 Bot 可直接打开此配置页。").Style(kitSubStyle(false), s.MarginTop(4))
		})
		kitButton(false, kitBtnPrimary, "保存配置", func() { p12Save(a, st) }).
			Style(s.Height(30), s.Padding(0, 14))
	})
}

// p12Row 是定稿 .st-row：左侧标题与说明，右侧控件，上下 15、底部分隔线。
func p12Row(c Colors, title, desc string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(13), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(desc).Style(
				s.Font(kitFontSans), s.FontSize(12), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(3),
			)
		})
		control()
	})
}

func p12Rows(st *p12State, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		p12Row(c, "头像", "在侧栏与会话顶栏保持一致", func() {
			p12AvatarPicker(st, c)
		})
		p12Row(c, "Bot 名称", "用于直聊与任务归属标识", func() {
			in := kitInput(false, st.name, "")
			in.Label("Bot 名称")
			in.Style(s.Width(220))
			in.OnChange(func() { st.err.Set("") })
		})
		p12Row(c, "获准项目目录", "仅可见并操作所选仓库目录", func() {
			p12DirControls(st, c)
		})
		p12Row(c, "独立 Git 工作树", "同一任务续派沿用原目录，不污染主分支", func() {
			sw := kitSwitch(false, st.worktree)
			sw.Label("独立 Git 工作树")
			sw.OnChange(func() { st.err.Set("") })
		})
		p12Row(c, "源码修改权限", "改码需经站长明确交办，不自动合并发布", func() {
			kitSegmented(false, []string{"仅只读", "允许改源码"}, st.perm)
		})
		p12Row(c, "PR 强制独立审查", "未通过时自动退回原开发线程补证", func() {
			sw := kitSwitch(false, st.review)
			sw.Label("PR 强制独立审查")
			sw.OnChange(func() { st.err.Set("") })
		})
		p12Row(c, "默认模型与推理", "直聊与统筹会话的初始档位", func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				p12Select(st.model, "默认模型", p12ModelOptions, 136, c)
				p12Select(st.effort, "默认推理档位", p12EffortOptions, 78, c)
			})
		})
	})
}

// p12AvatarPicker 是 .av-picker：四个 40×40 圆形选项，选中项有 1.5px 墨色描边。
func p12AvatarPicker(st *p12State, c Colors) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.NoShrink(true),
	).Role(ui.RoleRadioGroup).Label("选择 Bot 头像").Children(func() {
		for _, opt := range p12AvatarChoices {
			opt := opt
			el := ui.Button("").Style(
				s.Width(40), s.Height(40), s.Radius(kitRadiusPill), s.Padding(2), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.BorderWidth(1.5),
				s.BorderColor(func() s.Color {
					if st.avatar.Get() == opt.ID {
						return c.Ink
					}
					return s.Transparent
				}),
				s.Cursor(s.CursorPointer), kitButtonMotion,
			).Role(ui.RoleRadio).Label(opt.Label).
				Checked(func() bool { return st.avatar.Get() == opt.ID }).
				OnClick(func() {
					st.avatar.Set(opt.ID)
					st.err.Set("")
				})
			el.Children(func() { p12Avatar(opt.ID, 32) })
		}
	})
}

// p12DirControls 是「获准项目目录」右侧：可本地编辑的示例路径 +
// 「选择目录」按钮与合成路径弹层。不打开系统目录选择器，不访问真实目录。
func p12DirControls(st *p12State, c Colors) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		path := ui.TextInput(st.dir).Placeholder("owner/RoamBlocks")
		path.Label("示例项目目录")
		path.Style(
			s.Width(124), s.Height(28), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0),
			s.Font(kitFontMono), s.FontSize(12), s.TextColor(c.Muted),
			s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
			s.SelectionColor(c.Ink.Alpha(0.2)),
		)
		path.OnChange(func() {
			st.err.Set("")
			st.dirOpen.Set(false)
		})
		pick := kitButtonWith(false, kitBtnSecondary, "选择目录", func() {
			st.dirOpen.Set(!st.dirOpen.Peek())
		}, func() {
			icon("folder", 13, c.Muted)
			ui.Text("选择目录")
		})
		p12DirPopover(st, pick, c)
	})
}

// p12DirPopover 是「选择目录」的本地示例路径列表。
func p12DirPopover(st *p12State, anchor ui.Element, c Colors) {
	ui.Popover(anchor, st.dirOpen, func(panel ui.Element) {
		panel.Label("选择示例项目目录").Style(
			s.Width(220), s.Padding(4), s.Direction(s.Vertical), s.Gap(1), s.Radius(10),
			s.Background(c.Elevated), s.Font(kitFontSans),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, dir := range p12SampleDirs {
			dir := dir
			item := ui.Button("").Label(dir).Style(
				s.Width(s.Fill), s.Height(28), s.Direction(s.Horizontal),
				s.Align(s.Center), s.Gap(6), s.Padding(0, 8), s.Radius(6),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent),
				s.TextColor(c.Ink), s.Font(kitFontSans), s.FontSize(12), s.LineHeight(1.5),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.08))),
				s.Focused(s.Background(c.Veil(0.08))),
			).OnClick(func() {
				st.dir.Set(dir)
				st.dirOpen.Set(false)
				st.err.Set("")
			})
			item.Children(func() {
				ui.Box().Style(
					s.Width(12), s.Height(12), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Opacity(func() float64 {
						if st.dir.Get() == dir {
							return 1
						}
						return 0
					}),
				).Children(func() { icon("check", 12, c.Ink) })
				ui.Text(dir).Style(s.SingleLine(true))
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

// p12OptionLabel 返回选项显示文字，找不到时原样返回。
func p12OptionLabel(options []p12Choice, value string) string {
	for _, o := range options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// p12Select 画一个 .st-select 下拉；方向键、Esc 与首字母由 SelectBase 处理。
func p12Select(sig *ui.Signal[string], label string, options []p12Choice, width float32, c Colors) {
	sel := ui.SelectBase(sig)
	sel.Trigger.Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Height(32), s.MinWidth(width), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(kitRadiusField), s.Background(c.Elevated),
		s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(12), s.TextColor(c.Ink),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
	).Children(func() {
		ui.Text(func() string { return p12OptionLabel(options, sig.Get()) }).
			Style(s.Grow(1), s.NoWrap(true), s.MaxLines(1))
		icon("chevron-down", 13, c.Ink)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(4), s.Radius(10), s.Background(c.Elevated),
			s.Font(kitFontSans), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, opt := range options {
			opt := opt
			sel.Item(opt.Value).Label(opt.Label).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(0, 8), s.MinHeight(28), s.Radius(6),
				s.Cursor(s.CursorPointer), s.FontSize(12), s.LineHeight(1.5),
				s.TextColor(c.Ink), kitButtonMotion,
				s.Focused(s.Background(c.Veil(0.08))),
			).Children(func() {
				ui.Box().Style(
					s.Width(12), s.Height(12), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Opacity(func() float64 {
						if sig.Get() == opt.Value {
							return 1
						}
						return 0
					}),
				).Children(func() { icon("check", 12, c.Ink) })
				ui.Text(opt.Label).Style(s.SingleLine(true))
			})
		}
	})
}

// p12Foot 是底部说明、取消与保存按钮组，以及最近一次操作提示。
func p12Foot(a *App, st *p12State, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(16), s.PaddingTop(6),
		).Children(func() {
			ui.Text("仅监听 127.0.0.1，不自动开启外部渠道").Style(
				s.Font(kitFontSans), s.FontSize(12), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				kitButton(false, kitBtnSecondary, "取消", func() { p12Cancel(a, st) }).
					Style(s.Height(32), s.Padding(0, 14))
				kitButton(false, kitBtnPrimary, "保存配置", func() { p12Save(a, st) }).
					Style(s.Height(32), s.Padding(0, 14))
			})
		})
		ui.Dynamic(func() {
			if msg := st.err.Get(); msg != "" {
				ui.Text(msg).Style(
					s.Font(kitFontSans), s.FontSize(12), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneErr)),
				)
				return
			}
			if msg := st.notice.Get(); msg != "" {
				ui.Text(msg).Style(
					s.Font(kitFontSans), s.FontSize(12), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			}
		})
	})
}
