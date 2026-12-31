package main

// 第 12 页「Bot 设置」与「新建项目 Bot」。
//
// 定稿：design/mio-ui v12 的 12-Bot-Create-Edit.html 与 12.webp（1440×900，
// 深色）。新建与编辑分开：侧栏「新建项目 Bot」打开创建表单，右键某个项目
// Bot 的「Bot 设置」打开该 Bot 的编辑表单。页面只写本地演示模型（#129/#132）：
// 名称、头像、多个模拟目录、独立工作树、源码修改权限、PR 强制独立审查、
// 默认模型与推理、项目监听状态都保存在 Demo 的 Contact.Profile 与共享
// ModelConfig 上；不读写真实目录、配置、权限或模型接口。
//
// 保存新 Bot 后立即通过统一会话入口进入它的独立主聊；编辑保存后留在本页
// 并同步侧栏、抽屉、标签、输入器与历史。移除使用本地归档（Demo.ArchiveProject），
// 不删除 Bot、会话或模拟数据，可随时从空态或侧栏恢复行还原。

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(12, "Bot 右键菜单与设置 · 身份、目录与改码授权", p12Draw)
}

const (
	p12InnerWidth = 680

	p12DefaultDir    = "owner/RoamBlocks"
	p12DefaultModel  = "Claude Opus 4"
	p12DefaultEffort = "high"
	p12PermReadOnly  = 0
	p12PermWrite     = 1
)

// p12SampleDirs 是「选择目录」与「添加目录」弹层里的合成示例目录，不访问文件系统。
var p12SampleDirs = []string{
	"owner/RoamBlocks",
	"owner/RoamBlocks-web",
	"owner/mio-docs",
}

type p12Choice struct {
	Value string
	Label string
}

// p12ModelOptions 仅作为模型目录不可用时的兜底，正常读取 Demo.ModelConfig。
var p12ModelOptions = []p12Choice{
	{"Claude Opus 4", "Claude Opus 4"},
	{"Claude Sonnet 4", "Claude Sonnet 4"},
	{"Claude Haiku 4", "Claude Haiku 4"},
	{"GPT-5", "GPT-5"},
}

// p12EffortOptions 是 Pi 七档推理档位，值使用稳定键，界面显示中文标签。
var p12EffortOptions = []p12Choice{
	{"off", "关闭"},
	{"minimal", "极低"},
	{"low", "低"},
	{"medium", "中"},
	{"high", "高"},
	{"xhigh", "极高"},
	{"max", "最大"},
}

// p12Saved 是最近一次保存/加载的镜像，界面测试与旧字段兼容使用；真实来源
// 是 Demo.Contact.Profile 与 ModelConfig。
type p12Saved struct {
	dir      string
	worktree bool
	perm     int
	review   bool
	model    string
	effort   string
	paused   bool
}

type p12State struct {
	// 表单模式：creating=true 为新建，否则编辑 editingID。
	creating  *ui.Signal[bool]
	editingID *ui.Signal[string]

	avatar    *ui.Signal[string]
	name      *ui.Signal[string]
	dir       *ui.Signal[string]
	extraDirs *ui.Signal[[]string]
	worktree  *ui.Signal[bool]
	perm      *ui.Signal[int]
	review    *ui.Signal[bool]
	model     *ui.Signal[string]
	effort    *ui.Signal[string]
	listening *ui.Signal[bool]

	saved  p12Saved
	notice *ui.Signal[string]
	err    *ui.Signal[string]

	dirOpen    *ui.Signal[bool]
	addDirOpen *ui.Signal[bool]
	addDirText *ui.Signal[string]

	// 右键菜单状态（page12_menu.go）。
	menuOpen   *ui.Signal[bool]
	menuX      *ui.Signal[float32]
	menuY      *ui.Signal[float32]
	menuHi     *ui.Signal[int]
	menuBotID  *ui.Signal[string]
	menuPaused *ui.Signal[bool]

	// 「打开项目目录」的本地示例目录弹层（不读真实文件系统）。
	dirViewOpen *ui.Signal[bool]
	dirViewPath *ui.Signal[string]
}

type p12DraftValues struct {
	avatar    string
	name      string
	dir       string
	extraDirs []string
	worktree  bool
	perm      int
	review    bool
	model     string
	effort    string
	listening bool
	saved     p12Saved
}

func p12DraftFrom(a *App, creating bool, editingID string) p12DraftValues {
	var d *Demo
	if a != nil {
		d = a.Demo()
	}
	if creating {
		avatar := ProjectDefaultAvatar
		model := p12DefaultModel
		effort := p12DefaultEffort
		if d != nil {
			if cfg := DefaultProjectConfig("", ""); cfg.Avatar != "" {
				avatar = cfg.Avatar
			}
			global := d.GlobalDefaultModel()
			if global.Model != "" {
				model = global.Model
			}
			if global.Effort != "" {
				effort = global.Effort
			}
		}
		saved := p12Saved{
			dir:      "",
			worktree: true,
			perm:     p12PermWrite,
			review:   true,
			model:    model,
			effort:   effort,
		}
		return p12DraftValues{
			avatar:    p12NormalizeAvatar(avatar),
			name:      "",
			dir:       "",
			extraDirs: nil,
			worktree:  true,
			perm:      p12PermWrite,
			review:    true,
			model:     model,
			effort:    effort,
			listening: true,
			saved:     saved,
		}
	}
	if editingID == "" {
		editingID = ContactBotID
	}
	name := "RoamBlocks 工程 Bot"
	avatar := p12AvatarEng
	profile := (*ProjectProfile)(nil)
	var dirs []string
	if d != nil {
		if c := d.Contact(editingID); c != nil {
			if c.Name != "" {
				name = c.Name
			}
			if c.Avatar != "" {
				avatar = c.Avatar
			}
		}
		profile = d.ProjectProfile(editingID)
		dirs = d.ProjectDirs(editingID)
	}
	dir := p12DefaultDir
	if len(dirs) > 0 {
		dir = dirs[0]
	}
	var extras []string
	if len(dirs) > 1 {
		extras = append(extras, dirs[1:]...)
	}
	worktree := true
	perm := p12PermWrite
	review := true
	model := p12DefaultModel
	effort := p12DefaultEffort
	paused := false
	if profile != nil {
		worktree = profile.Worktree
		perm = p12PermFromProfile(profile.Permission)
		review = profile.RequireReview
		if profile.DefaultModel != "" {
			model = profile.DefaultModel
		}
		if profile.DefaultEffort != "" {
			effort = profile.DefaultEffort
		}
		paused = profile.ListenerPaused
	} else if d != nil {
		if g := d.GlobalDefaultModel(); g.Model != "" {
			model = g.Model
			if g.Effort != "" {
				effort = g.Effort
			}
		}
	}
	saved := p12Saved{dir: dir, worktree: worktree, perm: perm, review: review, model: model, effort: effort, paused: paused}
	return p12DraftValues{
		avatar:    p12NormalizeAvatar(avatar),
		name:      name,
		dir:       dir,
		extraDirs: extras,
		worktree:  worktree,
		perm:      perm,
		review:    review,
		model:     model,
		effort:    effort,
		listening: !paused,
		saved:     saved,
	}
}

func newP12State(a *App) *p12State {
	v := p12DraftFrom(a, false, ContactBotID)
	st := &p12State{
		creating:    ui.NewSignal(false),
		editingID:   ui.NewSignal(ContactBotID),
		avatar:      ui.NewSignal(v.avatar),
		name:        ui.NewSignal(v.name),
		dir:         ui.NewSignal(v.dir),
		extraDirs:   ui.NewSignalFunc[[]string](v.extraDirs, slices.Equal[[]string]),
		worktree:    ui.NewSignal(v.worktree),
		perm:        ui.NewSignal(v.perm),
		review:      ui.NewSignal(v.review),
		model:       ui.NewSignal(v.model),
		effort:      ui.NewSignal(v.effort),
		listening:   ui.NewSignal(v.listening),
		saved:       v.saved,
		notice:      ui.NewSignal(""),
		err:         ui.NewSignal(""),
		dirOpen:     ui.NewSignal(false),
		addDirOpen:  ui.NewSignal(false),
		addDirText:  ui.NewSignal(""),
		menuOpen:    ui.NewSignal(false),
		menuX:       ui.NewSignal(float32(p12MenuLeft)),
		menuY:       ui.NewSignal(float32(p12MenuTop)),
		menuHi:      ui.NewSignal(0),
		menuBotID:   ui.NewSignal(ContactBotID),
		menuPaused:  ui.NewSignal(false),
		dirViewOpen: ui.NewSignal(false),
		dirViewPath: ui.NewSignal(p12DefaultDir),
	}
	return st
}

func p12StateOf(a *App) *p12State {
	if st, ok := a.Local("page12", func() any { return newP12State(a) }).(*p12State); ok && st != nil {
		return st
	}
	return newP12State(a)
}

// p12EditingIDNow returns the Bot shown/edited by page 12 without subscribing.
func p12EditingIDNow(a *App) string {
	if a == nil || a.Demo() == nil {
		return ContactBotID
	}
	if st, ok := a.locals["page12"].(*p12State); ok && st != nil {
		if st.creating != nil && st.creating.Peek() {
			return ""
		}
		if id := st.editingID.Peek(); id != "" {
			return id
		}
	}
	return ContactBotID
}

func p12PermFromProfile(permission string) int {
	if permission == ProjectPermissionReadOnly {
		return p12PermReadOnly
	}
	return p12PermWrite
}

func p12PermissionString(perm int) string {
	if perm == p12PermReadOnly {
		return ProjectPermissionReadOnly
	}
	return ProjectPermissionWrite
}

// p12LoadDraft fills the form signals from the shared Demo model or from the
// #129/#132 defaults for a new Bot. preserveNotice keeps a save/restore note.
func p12LoadDraft(a *App, st *p12State, preserveNotice bool) {
	notice := ""
	errMsg := ""
	if preserveNotice {
		notice = st.notice.Peek()
		errMsg = st.err.Peek()
	}
	if st.creating.Peek() {
		st.editingID.Set("")
	} else if st.editingID.Peek() == "" {
		st.editingID.Set(ContactBotID)
	}
	id := ContactBotID
	if !st.creating.Peek() {
		id = st.editingID.Peek()
	}
	v := p12DraftFrom(a, st.creating.Peek(), id)
	st.avatar.Set(v.avatar)
	st.name.Set(v.name)
	st.dir.Set(v.dir)
	st.extraDirs.Set(v.extraDirs)
	st.worktree.Set(v.worktree)
	st.perm.Set(v.perm)
	st.review.Set(v.review)
	st.model.Set(v.model)
	st.effort.Set(v.effort)
	st.listening.Set(v.listening)
	st.saved = v.saved
	st.notice.Set(notice)
	st.err.Set(errMsg)
	st.dirOpen.Set(false)
	st.addDirOpen.Set(false)
	st.addDirText.Set("")
}

// p12ResetDraft 把草稿还原成最近一次保存的值，并清掉提示。
func p12ResetDraft(a *App, st *p12State) {
	p12LoadDraft(a, st, false)
}

func p12CollectDirs(st *p12State) []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(raw string) {
		dir := strings.TrimSpace(raw)
		if dir == "" {
			return
		}
		key := strings.ToLower(dir)
		if seen[key] {
			return
		}
		seen[key] = true
		dirs = append(dirs, dir)
	}
	add(st.dir.Peek())
	for _, extra := range st.extraDirs.Peek() {
		add(extra)
	}
	return dirs
}

// p12Save writes the draft into the shared Demo project model and model
// config. New Bots open their independent main chat immediately; editing
// stays on page 12 and syncs sidebar, tabs and history.
func p12Save(a *App, st *p12State) {
	d := a.Demo()
	if d == nil {
		return
	}
	name := strings.TrimSpace(st.name.Peek())
	if name == "" {
		st.err.Set("Bot 名称不能为空，未保存。")
		st.notice.Set("")
		return
	}
	dirs := p12CollectDirs(st)
	if len(dirs) == 0 {
		st.err.Set("至少需要填写一个获准项目目录，未保存。")
		st.notice.Set("")
		return
	}
	creating := st.creating.Peek()
	model := strings.TrimSpace(st.model.Peek())
	if model == "" {
		model = p12DefaultModel
	}
	effort := strings.TrimSpace(st.effort.Peek())
	if effort == "" {
		effort = p12DefaultEffort
	}
	cfg := ProjectConfig{
		Name:          name,
		Avatar:        p12NormalizeAvatar(st.avatar.Peek()),
		Dir:           dirs[0],
		Dirs:          dirs,
		Worktree:      st.worktree.Peek(),
		Permission:    p12PermissionString(st.perm.Peek()),
		RequireReview: st.review.Peek(),
	}
	if creating {
		global := d.GlobalDefaultModel()
		if model != global.Model {
			cfg.DefaultModel = model
		}
		if effort != global.Effort {
			cfg.DefaultEffort = effort
		}
		modelChanged := model != st.saved.model || effort != st.saved.effort
		contact, err := d.CreateProject(cfg)
		if err != nil {
			st.err.Set("创建失败：" + err.Error())
			st.notice.Set("")
			return
		}
		if modelChanged {
			// The form's "默认模型与推理" also covers the new Bot's direct
			// chat and coordinator roles; only pin them when the owner
			// explicitly picked a different model or effort (#133).
			_ = d.SetProjectRole(contact.ID, RoleMain, model, effort)
			_ = d.SetProjectRole(contact.ID, RolePlanner, model, effort)
		}
		if !st.listening.Peek() {
			_ = d.SetProjectListenerPaused(contact.ID, true)
		}
		st.creating.Set(false)
		st.editingID.Set(contact.ID)
		p12LoadDraft(a, st, false)
		st.notice.Set("已创建 " + contact.Name + "（仅本地示例）。")
		if main := d.PrimarySession(contact.ID); main != nil {
			workspaceOpenSession(a, main.ID)
		} else {
			a.DemoChanged()
		}
		return
	}
	id := st.editingID.Peek()
	if id == "" {
		id = ContactBotID
	}
	modelChanged := model != st.saved.model || effort != st.saved.effort
	if modelChanged {
		cfg.DefaultModel = model
		cfg.DefaultEffort = effort
	}
	if err := d.UpdateProject(id, cfg); err != nil {
		st.err.Set("保存失败：" + err.Error())
		st.notice.Set("")
		return
	}
	if modelChanged {
		// Keep editing consistent with creation: an explicit default model
		// choice also updates this project's direct chat and coordinator
		// roles; session-level explicit overrides stay untouched (#132/#133).
		_ = d.SetProjectRole(id, RoleMain, model, effort)
		_ = d.SetProjectRole(id, RolePlanner, model, effort)
	}
	if err := d.SetProjectListenerPaused(id, !st.listening.Peek()); err != nil {
		st.err.Set("保存监听状态失败：" + err.Error())
		st.notice.Set("")
		return
	}
	st.name.Set(name)
	st.dir.Set(dirs[0])
	p12LoadDraft(a, st, false)
	st.err.Set("")
	st.notice.Set("已保存到本地示例：侧栏与标签已同步。")
	a.DemoChanged()
}

func p12Cancel(a *App, st *p12State) {
	if st.creating.Peek() {
		st.creating.Set(false)
		st.editingID.Set(ContactBotID)
		p12LoadDraft(a, st, false)
		if a.canBack.Peek() {
			a.Back()
		} else {
			a.GoTo(1)
		}
		return
	}
	p12ResetDraft(a, st)
}

// p12OpenCreate switches page 12 into the separate new-Bot form.
func p12OpenCreate(a *App) {
	st := p12StateOf(a)
	st.creating.Set(true)
	st.editingID.Set("")
	p12LoadDraft(a, st, false)
	st.menuOpen.Set(false)
	if a.Page() != 12 {
		a.GoTo(12)
	}
}

// p12OpenEdit switches page 12 into editing botID. When already editing the
// same Bot on page 12, the current draft is preserved.
func p12OpenEdit(a *App, botID string) {
	if botID == "" {
		return
	}
	st := p12StateOf(a)
	same := a.Page() == 12 && !st.creating.Peek() && st.editingID.Peek() == botID
	if !same {
		st.creating.Set(false)
		st.editingID.Set(botID)
		p12LoadDraft(a, st, false)
	}
	st.menuOpen.Set(false)
	if a.Page() != 12 {
		a.GoTo(12)
	}
}

// p12BotRemoved reports whether the currently edited Bot is archived (kept
// for older callers; sidebar and tabs use Demo.ProjectArchived directly).
func p12BotRemoved(a *App) bool {
	id := p12EditingIDNow(a)
	if id == "" || a == nil || a.Demo() == nil {
		return false
	}
	return a.Demo().ProjectArchived(id)
}

func p12BotRemovedNow(a *App) bool { return p12BotRemoved(a) }

// p12RestoreProject restores a locally removed (archived) Bot without
// deleting or rebuilding its sessions, drafts or profile.
func p12RestoreProject(a *App, botID string) {
	if a == nil || a.Demo() == nil || botID == "" {
		return
	}
	d := a.Demo()
	c := d.Contact(botID)
	if c == nil {
		return
	}
	if err := d.RestoreProject(botID); err != nil {
		st := p12StateOf(a)
		st.err.Set("恢复失败：" + err.Error())
		return
	}
	st := p12StateOf(a)
	st.creating.Set(false)
	st.editingID.Set(botID)
	p12LoadDraft(a, st, false)
	st.notice.Set(fmt.Sprintf("已恢复 %s（仅本地示例）。", c.Name))
	a.DemoChanged()
}

// p12RestoreBot restores the default demo Bot (legacy helper).
func p12RestoreBot(a *App) {
	p12RestoreProject(a, ContactBotID)
}

// p12Draw draws the main card body under the shell's 52px header.
func p12Draw(a *App) {
	st := p12StateOf(a)
	ui.DynamicOn(func() string {
		_ = a.DemoVersion().Get()
		id := st.editingID.Peek()
		archived := false
		if id != "" && a.Demo() != nil {
			archived = a.Demo().ProjectArchived(id)
		}
		return fmt.Sprintf("%t|%s|%t", st.creating.Get(), st.editingID.Get(), archived)
	}, func(string) {
		c := palette(false)
		creating := st.creating.Peek()
		id := st.editingID.Peek()
		archived := !creating && id != "" && a.Demo() != nil && a.Demo().ProjectArchived(id)
		st.dirViewOpen.Peek()
		ui.Show(func() bool { return !archived }, func() {
			ui.Dynamic(func() {
				narrow := ui.Current().Size().Get().Width <= shellNarrowMax
				p12SettingsView(a, st, c, narrow)
			})
		})
		ui.Show(func() bool { return archived }, func() {
			p12RemovedView(a, st, c)
		})
		p12DirViewDialog(a, st, c)
	})
}

func p12SettingsView(a *App, st *p12State, c Colors, narrow bool) {
	pad := s.Padding(32, 40, 48)
	if narrow {
		pad = s.Padding(24, 16, 48)
	}
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		pad,
		s.Background(c.Card), s.Font(kitFontSans),
	).Label("Bot 设置").Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p12InnerWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(24),
		).Children(func() {
			p12Head(a, st, c, narrow)
			p12Rows(a, st, c, narrow)
			p12Foot(a, st, c, narrow)
		})
	})
}

func p12RemovedView(a *App, st *p12State, c Colors) {
	name := "RoamBlocks 工程 Bot"
	id := st.editingID.Peek()
	if a.Demo() != nil {
		if ct := a.Demo().Contact(id); ct != nil && ct.Name != "" {
			name = ct.Name
		}
	}
	restoreLabel := "恢复此 Bot"
	if id == ContactBotID {
		restoreLabel = "恢复示例 Bot"
	}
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
		removedTitle := "已移除 " + name
		if id == ContactBotID {
			removedTitle = "已移除 RoamBlocks 工程 Bot"
		}
		ui.Text(removedTitle).Style(kitTitleStyle(false), s.LineHeight(1.5))
		ui.Text("仅本地模拟移除，未删除真实 Bot、会话或配置。默认示例数据仍保留，可随时恢复。").Style(
			kitSubStyle(false), s.MaxWidth(440), s.TextAlign(s.Center),
		)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(4)).Children(func() {
			botID := id
			kitButton(false, kitBtnPrimary, restoreLabel, func() { p12RestoreProject(a, botID) })
		})
	})
}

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

func p12DirViewDialog(a *App, st *p12State, c Colors) {
	ui.Dialog(st.dirViewOpen, func(panel ui.Element) {
		panel.Label("示例项目目录").Style(
			s.Width(s.Fill), s.MaxWidth(440), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
		)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(8), s.Padding(18, 18, 12, 18),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
				icon("folder", 16, c.Ink)
				ui.Text("项目目录（本地示例）").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				)
			})
			closeBtn := kitIconButton(false, false, "关闭目录弹层", func() { st.dirViewOpen.Set(false) }, func() {
				icon("x", 16, c.Muted)
			})
			closeBtn.Style(s.Width(28), s.Height(28), s.Radius(kitRadiusSmall))
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(0, 18, 8, 18), s.Gap(12),
		).Children(func() {
			ui.Text(func() string { return "示例路径：" + st.dirViewPath.Get() }).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
			)
			ui.Text("仅展示合成的示例目录内容，不读取真实文件系统，也不会打开系统文件管理器。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Padding(4), s.Gap(1),
				s.Radius(10), s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
			).Children(func() {
				for _, entry := range p12DirEntries {
					e := entry
					ui.Row().Style(
						s.Width(s.Fill), s.MinHeight(28), s.Direction(s.Horizontal), s.Align(s.Center),
						s.Gap(8), s.Padding(0, 8), s.Radius(6),
					).Children(func() {
						icon(e.Icon, 14, c.Muted)
						ui.Text(e.Name).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.TextColor(c.Ink),
						)
						ui.Text(e.Meta).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(c.Subtle), s.NoWrap(true),
						)
					})
				}
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End),
			s.Gap(8), s.Wrap(true), s.Padding(0, 18, 18, 18),
		).Children(func() {
			kitButtonWith(false, kitBtnSecondary, "在文件页查看（示例）", func() {
				st.dirViewOpen.Set(false)
				a.GoTo(10)
			}, func() {
				icon("folder", 13, c.Muted)
				ui.Text("在文件页查看（示例）")
			})
			kitButton(false, kitBtnPrimary, "关闭", func() { st.dirViewOpen.Set(false) })
		})
	})
}

func p12PrimaryLabel(st *p12State) string {
	if st.creating.Peek() {
		return "创建 Bot"
	}
	return "保存配置"
}

func p12Head(a *App, st *p12State, c Colors, narrow bool) {
	title := func() {
		col := ui.Column().Style(s.MinWidth(0), s.Direction(s.Vertical))
		if narrow {
			col.Style(s.Width(s.Fill))
		}
		col.Children(func() {
			ui.Text(func() string {
				if st.creating.Get() {
					return "新建项目 Bot · Bot 设置"
				}
				name := strings.TrimSpace(st.name.Get())
				if name == "" {
					name = "Bot"
				}
				return name + " · Bot 设置"
			}).Style(kitTitleStyle(false), s.LineHeight(1.5))
			ui.Dynamic(func() {
				if msg := st.err.Get(); msg != "" {
					ui.Text(msg).Style(
						kitSubStyle(false), s.MarginTop(4),
						s.TextColor(kitToneText(false, kitToneErr)),
					)
					return
				}
				if msg := st.notice.Get(); msg != "" {
					ui.Text(msg).Style(kitSubStyle(false), s.MarginTop(4), s.TextColor(c.Subtle))
					return
				}
				if st.creating.Get() {
					ui.Text("填写名称与授权目录，创建后立即进入独立主聊。").Style(kitSubStyle(false), s.MarginTop(4))
					return
				}
				ui.Text("右键任意项目 Bot 可直接打开此配置页。").Style(kitSubStyle(false), s.MarginTop(4))
			})
		})
	}
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(12), s.PaddingBottom(16),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			title()
			kitButton(false, kitBtnPrimary, p12PrimaryLabel(st), func() { p12Save(a, st) }).
				Style(s.Width(s.Fill), s.Height(kitTouchHeight), s.Padding(0, 14))
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		title()
		kitButton(false, kitBtnPrimary, p12PrimaryLabel(st), func() { p12Save(a, st) }).
			Style(s.Height(30), s.Padding(0, 14))
	})
}

func p12Row(c Colors, title, desc string, control func(), narrow bool) {
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(10),
			s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
				ui.Text(title).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(13)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				)
				ui.Text(desc).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5),
					s.TextColor(c.Subtle), s.MarginTop(3),
				)
			})
			control()
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(desc).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(3),
			)
		})
		control()
	})
}

func p12Rows(a *App, st *p12State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		p12Row(c, "头像", "在侧栏与会话顶栏保持一致", func() {
			p12AvatarPicker(st, c)
		}, narrow)
		p12Row(c, "Bot 名称", "用于直聊与任务归属标识", func() {
			in := kitInput(false, st.name, "")
			in.Label("Bot 名称")
			if narrow {
				in.Style(s.Width(s.Fill))
			} else {
				in.Style(s.Width(220))
			}
			in.OnChange(func() { st.err.Set("") })
		}, narrow)
		p12Row(c, "获准项目目录", "仅可见并操作所选仓库目录", func() {
			p12DirControls(st, c, narrow)
		}, narrow)
		ui.Show(func() bool { return len(st.extraDirs.Get()) > 0 }, func() {
			p12Row(c, "已添加的目录", "同一 Bot 可管理多个本地模拟目录", func() {
				p12ExtraDirsControl(st, c, narrow)
			}, narrow)
		})
		p12Row(c, "独立 Git 工作树", "同一任务续派沿用原目录，不污染主分支", func() {
			sw := kitSwitch(false, st.worktree)
			sw.Label("独立 Git 工作树")
			sw.OnChange(func() { st.err.Set("") })
		}, narrow)
		p12Row(c, "源码修改权限", "改码需经站长明确交办，不自动合并发布", func() {
			kitSegmented(false, []string{"仅只读", "允许改源码"}, st.perm)
		}, narrow)
		p12Row(c, "PR 强制独立审查", "未通过时自动退回原开发线程补证", func() {
			sw := kitSwitch(false, st.review)
			sw.Label("PR 强制独立审查")
			sw.OnChange(func() { st.err.Set("") })
		}, narrow)
		p12Row(c, "项目监听", "仅本地模拟开关，不连接真实渠道或网络", func() {
			sw := kitSwitch(false, st.listening)
			sw.Label("项目监听")
			sw.OnChange(func() { st.err.Set("") })
		}, narrow)
		p12Row(c, "默认模型与推理", "直聊与统筹会话的初始档位", func() {
			if narrow {
				ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
					p12Select(st.model, "默认模型", p12ModelChoices(a, st.model.Peek()), 136, c, true)
					p12Select(st.effort, "默认推理档位", p12EffortOptions, 78, c, true)
					p12ModelWarning(a, st, c)
				})
				return
			}
			ui.Column().Style(s.Align(s.End), s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					modelValue := st.model.Peek()
					p12Select(st.model, "默认模型", p12ModelChoices(a, modelValue), 136, c, false)
					p12Select(st.effort, "默认推理档位", p12EffortOptions, 78, c, false)
				})
				p12ModelWarning(a, st, c)
			})
		}, narrow)
		ui.Show(func() bool { return !st.creating.Get() }, func() {
			p12Row(c, "会话与角色", "新建统筹、执行或独立审查会话并立即进入", func() {
				botID := st.editingID.Peek()
				if narrow {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
						p12SessionButton(a, "新建统筹会话", botID, RolePlanner, true)
						p12SessionButton(a, "新建执行会话", botID, RoleExecutor, true)
						p12SessionButton(a, "新建独立审查", botID, RoleReviewer, true)
					})
					return
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					p12SessionButton(a, "新建统筹会话", botID, RolePlanner, false)
					p12SessionButton(a, "新建执行会话", botID, RoleExecutor, false)
					p12SessionButton(a, "新建独立审查", botID, RoleReviewer, false)
				})
			}, narrow)
		})
	})
}

func p12ModelWarning(a *App, st *p12State, c Colors) {
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		if d == nil {
			return
		}
		cur := st.model.Get()
		if cur != "" && !d.ModelAvailable(cur) {
			ui.Text("当前模型已停用；保存时会明确保留该选择，不会静默切换。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneWarn)),
			)
		}
	})
}

func p12SessionButton(a *App, label, botID, role string, narrow bool) {
	btn := kitButton(false, kitBtnSecondary, label, func() {
		if a == nil || a.Demo() == nil || botID == "" {
			return
		}
		if a.Demo().ProjectArchived(botID) {
			return
		}
		sess, err := createProjectRoleSession(a, botID, role)
		if err != nil {
			p12StateOf(a).err.Set("新建会话失败：" + err.Error())
			return
		}
		st := p12StateOf(a)
		st.err.Set("")
		st.notice.Set("已新建会话：" + sess.Title)
		workspaceOpenSession(a, sess.ID)
	})
	if narrow {
		btn.Style(s.Width(s.Fill), s.Height(kitTouchHeight), s.Padding(0, 12))
	} else {
		btn.Style(s.Height(28), s.Padding(0, 10))
	}
}

func p12ModelChoices(a *App, current string) []p12Choice {
	options := []p12Choice{}
	seen := map[string]bool{}
	if a != nil && a.Demo() != nil {
		d := a.Demo()
		names := d.ModelCatalog()
		for _, name := range names {
			if name == "" || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			label := name
			if !d.ModelAvailable(name) {
				label = name + "（已停用）"
			}
			options = append(options, p12Choice{Value: name, Label: label})
		}
		if len(options) == 0 {
			options = append(options, p12ModelOptions...)
			for _, o := range options {
				seen[strings.ToLower(o.Value)] = true
			}
		}
	} else {
		options = append(options, p12ModelOptions...)
		for _, o := range options {
			seen[strings.ToLower(o.Value)] = true
		}
	}
	cur := strings.TrimSpace(current)
	if cur != "" && !seen[strings.ToLower(cur)] {
		label := cur
		if a != nil && a.Demo() != nil && !a.Demo().ModelAvailable(cur) {
			label = cur + "（已停用）"
		}
		options = append(options, p12Choice{Value: cur, Label: label})
	}
	return options
}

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

func p12DirControls(st *p12State, c Colors, narrow bool) {
	if narrow {
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
			path := ui.TextInput(st.dir).Placeholder("owner/RoamBlocks")
			path.Label("示例项目目录")
			path.Style(
				s.Width(s.Fill), s.Height(kitInputHeight), s.Padding(0, 10),
				s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
				s.Radius(kitRadiusField),
				s.Font(kitFontMono), s.FontSize(kitFont(12)), s.TextColor(c.Ink),
				s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
				s.SelectionColor(c.Ink.Alpha(0.2)),
			)
			path.OnChange(func() {
				st.err.Set("")
				st.dirOpen.Set(false)
			})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				pick := kitButtonWith(false, kitBtnSecondary, "选择目录", func() {
					st.addDirOpen.Set(false)
					st.dirOpen.Set(!st.dirOpen.Peek())
				}, func() {
					icon("folder", 13, c.Muted)
					ui.Text("选择目录")
				})
				pick.Style(s.Height(kitTouchHeight), s.Padding(0, 10))
				p12DirPopover(st, pick, c, narrow)
				add := kitButtonWith(false, kitBtnSecondary, "添加目录", func() {
					st.dirOpen.Set(false)
					st.addDirOpen.Set(!st.addDirOpen.Peek())
				}, func() {
					icon("plus", 13, c.Muted)
					ui.Text("添加目录")
				})
				add.Style(s.Height(kitTouchHeight), s.Padding(0, 10))
				p12AddDirPopover(st, add, c, narrow)
			})
		})
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		path := ui.TextInput(st.dir).Placeholder("owner/RoamBlocks")
		path.Label("示例项目目录")
		path.Style(
			s.Width(108), s.Height(28), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0),
			s.Font(kitFontMono), s.FontSize(kitFont(12)), s.TextColor(c.Muted),
			s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
			s.SelectionColor(c.Ink.Alpha(0.2)),
		)
		path.OnChange(func() {
			st.err.Set("")
			st.dirOpen.Set(false)
		})
		pick := kitButtonWith(false, kitBtnSecondary, "选择目录", func() {
			st.addDirOpen.Set(false)
			st.dirOpen.Set(!st.dirOpen.Peek())
		}, func() {
			icon("folder", 13, c.Muted)
			ui.Text("选择目录")
		})
		p12DirPopover(st, pick, c, narrow)
		add := kitButtonWith(false, kitBtnSecondary, "添加目录", func() {
			st.dirOpen.Set(false)
			st.addDirOpen.Set(!st.addDirOpen.Peek())
		}, func() {
			icon("plus", 13, c.Muted)
			ui.Text("添加目录")
		})
		p12AddDirPopover(st, add, c, narrow)
	})
}

func p12DirPopover(st *p12State, anchor ui.Element, c Colors, narrow bool) {
	ui.Popover(anchor, st.dirOpen, func(panel ui.Element) {
		width := float32(220)
		if narrow {
			width = 264
		}
		panel.Label("选择示例项目目录").Style(
			s.Width(width), s.Padding(4), s.Direction(s.Vertical), s.Gap(1), s.Radius(10),
			s.Background(c.Elevated), s.Font(kitFontSans),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, dir := range p12SampleDirs {
			dir := dir
			itemStyle := s.Of(
				s.Width(s.Fill), s.Height(28), s.Direction(s.Horizontal),
				s.Align(s.Center), s.Gap(6), s.Padding(0, 8), s.Radius(6),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent),
				s.TextColor(c.Ink), s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.08))),
				s.Focused(s.Background(c.Veil(0.08))),
			)
			if narrow {
				itemStyle = s.Of(itemStyle, s.Height(kitTouchHeight))
			}
			item := ui.Button("").Label(dir).Style(itemStyle).OnClick(func() {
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
				ui.Text(dir).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

func p12AddExtraDir(st *p12State, dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	primary := strings.TrimSpace(st.dir.Peek())
	if strings.EqualFold(primary, dir) || dirListHas(st.extraDirs.Peek(), dir) {
		st.err.Set("目录已在获准列表中：" + dir)
		return
	}
	next := append(append([]string(nil), st.extraDirs.Peek()...), dir)
	st.extraDirs.Set(next)
	st.err.Set("")
}

func p12RemoveExtraDir(st *p12State, dir string) {
	cur := st.extraDirs.Peek()
	out := make([]string, 0, len(cur))
	for _, d := range cur {
		if strings.EqualFold(strings.TrimSpace(d), strings.TrimSpace(dir)) {
			continue
		}
		out = append(out, d)
	}
	st.extraDirs.Set(out)
	st.err.Set("")
}

func p12AddDirPopover(st *p12State, anchor ui.Element, c Colors, narrow bool) {
	ui.Popover(anchor, st.addDirOpen, func(panel ui.Element) {
		width := float32(236)
		if narrow {
			width = 264
		}
		panel.Label("添加获准目录").Style(
			s.Width(width), s.Padding(6), s.Direction(s.Vertical), s.Gap(2), s.Radius(10),
			s.Background(c.Elevated), s.Font(kitFontSans),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, dir := range p12SampleDirs {
			dir := dir
			itemStyle := s.Of(
				s.Width(s.Fill), s.Height(28), s.Direction(s.Horizontal),
				s.Align(s.Center), s.Gap(6), s.Padding(0, 8), s.Radius(6),
				s.BorderWidth(0), s.Background(s.Transparent),
				s.TextColor(c.Ink), s.Font(kitFontMono), s.FontSize(kitFont(12)), s.LineHeight(1.5),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.08))),
				s.Focused(s.Background(c.Veil(0.08))),
			)
			if narrow {
				itemStyle = s.Of(itemStyle, s.Height(40))
			}
			item := ui.Button("").Label(dir).Style(itemStyle).OnClick(func() {
				p12AddExtraDir(st, dir)
				if st.err.Peek() == "" {
					st.addDirOpen.Set(false)
				}
			})
			item.Children(func() {
				icon("folder", 12, c.Muted)
				ui.Text(dir).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			})
		}
		if narrow {
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6), s.Padding(0, 4), s.MarginTop(4),
			).Children(func() {
				in := kitInput(false, st.addDirText, "自定义目录")
				in.Label("自定义目录")
				in.Style(s.Width(s.Fill), s.Height(36))
				btn := kitButton(false, kitBtnSecondary, "添加到列表", func() {
					p12AddExtraDir(st, st.addDirText.Peek())
					if st.err.Peek() == "" {
						st.addDirText.Set("")
						st.addDirOpen.Set(false)
					}
				})
				btn.Style(s.Width(s.Fill), s.Height(kitTouchHeight), s.Padding(0, 8))
			})
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Padding(0, 4), s.MarginTop(4)).Children(func() {
			in := kitInput(false, st.addDirText, "自定义目录")
			in.Label("自定义目录")
			in.Style(s.Grow(1), s.Height(28))
			btn := kitButton(false, kitBtnSecondary, "添加到列表", func() {
				p12AddExtraDir(st, st.addDirText.Peek())
				if st.err.Peek() == "" {
					st.addDirText.Set("")
					st.addDirOpen.Set(false)
				}
			})
			btn.Style(s.Height(28), s.Padding(0, 8))
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

func p12ExtraDirsControl(st *p12State, c Colors, narrow bool) {
	colStyle := s.Of(s.Align(s.End), s.Gap(4), s.MaxWidth(260))
	if narrow {
		colStyle = s.Of(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(6))
	}
	ui.Column().Style(colStyle).Children(func() {
		ui.For(func() []string { return st.extraDirs.Get() },
			func(dir string) string { return dir },
			func(dir string) {
				d := dir
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					textStyle := s.Of(
						s.Font(kitFontMono), s.FontSize(kitFont(12)), s.TextColor(c.Muted), s.NoWrap(true), s.MaxLines(1),
					)
					if narrow {
						textStyle = s.Of(textStyle, s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					}
					ui.Text(d).Style(textStyle)
					remove := kitIconButton(false, false, "移除目录 "+d, func() { p12RemoveExtraDir(st, d) }, func() {
						icon("x", 12, c.Muted)
					})
					if narrow {
						remove.Style(s.Width(36), s.Height(36), s.Radius(kitRadiusSmall))
					} else {
						remove.Style(s.Width(24), s.Height(24), s.Radius(kitRadiusSmall))
					}
				})
			})
	})
}

func p12OptionLabel(options []p12Choice, value string) string {
	for _, o := range options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

func p12Select(sig *ui.Signal[string], label string, options []p12Choice, width float32, c Colors, narrow bool) {
	sel := ui.SelectBase(sig)
	triggerStyle := s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Height(32), s.MinWidth(width), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(kitRadiusField), s.Background(c.Elevated),
		s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(c.Ink),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
	)
	if narrow {
		triggerStyle = s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
			s.Width(s.Fill), s.Height(kitInputHeight), s.Padding(0, 10),
			s.Radius(kitRadiusField), s.Background(c.Elevated),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(c.Ink),
			s.Cursor(s.CursorPointer), kitButtonMotion,
			s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
			s.Pressed(s.Scale(0.99)),
		)
	}
	sel.Trigger.Label(label).Style(triggerStyle).Children(func() {
		ui.Text(func() string { return p12OptionLabel(options, sig.Get()) }).
			Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1))
		icon("chevron-down", 13, c.Ink)
	})
	sel.Popup(func(panel ui.Element) {
		popupStyle := s.Of(
			s.Padding(4), s.Radius(10), s.Background(c.Elevated),
			s.Font(kitFontSans), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		if narrow {
			popupStyle = s.Of(popupStyle, s.MaxWidth(280))
		}
		panel.Style(popupStyle)
		for _, opt := range options {
			opt := opt
			itemStyle := s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(0, 8), s.MinHeight(28), s.Radius(6),
				s.Cursor(s.CursorPointer), s.FontSize(kitFont(12)), s.LineHeight(1.5),
				s.TextColor(c.Ink), kitButtonMotion,
				s.Focused(s.Background(c.Veil(0.08))),
			)
			if narrow {
				itemStyle = s.Of(itemStyle, s.Width(s.Fill), s.MinHeight(36))
			}
			sel.Item(opt.Value).Label(opt.Label).Style(itemStyle).Children(func() {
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
				ui.Text(opt.Label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			})
		}
	})
}

func p12Foot(a *App, st *p12State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		if narrow {
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10), s.PaddingTop(6),
			).Children(func() {
				ui.Text("仅监听 127.0.0.1，不自动开启外部渠道").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					kitButton(false, kitBtnSecondary, "取消", func() { p12Cancel(a, st) }).
						Style(s.Grow(1), s.Height(kitTouchHeight), s.Padding(0, 14))
					kitButton(false, kitBtnPrimary, p12PrimaryLabel(st), func() { p12Save(a, st) }).
						Style(s.Grow(1), s.Height(kitTouchHeight), s.Padding(0, 14))
				})
			})
		} else {
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Gap(16), s.PaddingTop(6),
			).Children(func() {
				ui.Text("仅监听 127.0.0.1，不自动开启外部渠道").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					kitButton(false, kitBtnSecondary, "取消", func() { p12Cancel(a, st) }).
						Style(s.Height(32), s.Padding(0, 14))
					kitButton(false, kitBtnPrimary, p12PrimaryLabel(st), func() { p12Save(a, st) }).
						Style(s.Height(32), s.Padding(0, 14))
				})
			})
		}
		ui.Dynamic(func() {
			if msg := st.err.Get(); msg != "" {
				ui.Text(msg).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneErr)),
				)
				return
			}
			if msg := st.notice.Get(); msg != "" {
				ui.Text(msg).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			}
		})
	})
}
