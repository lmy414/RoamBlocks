package main

// 第 12 页的项目 Bot 右键菜单，作为整窗浮层由外壳的 registerOverlay(12)
// 绘制在卡片之上（design/mio-ui v12 的 .ctx-menu，1440×900 定稿位置
// inset-inline-start:224px; top:268px，宽 196px）。
//
// 菜单入口是左侧栏（及窄窗抽屉）的任意项目 Bot 行右键：右键时切到 12 页
// 并编辑该 Bot、在定稿位置打开菜单。菜单只操作本地演示状态与路由：Bot 设置
// 打开该 Bot 的独立编辑表单，新建统筹会话为当前 Bot 创建/打开统筹会话，
// 打开项目目录展示该 Bot 的合成目录，独立安全终端跳到它主会话的终端工具，
// 暂停/恢复监听写共享项目资料的监听状态，移除此 Bot 使用本地归档，可随时
// 从空态或侧栏恢复行还原。不访问真实目录、不启动监听、不删除真实 Bot。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p12MenuLeft   = 224
	p12MenuTop    = 268
	p12MenuWidth  = 196
	p12MenuHeight = 219
	p12MenuItemH  = 32

	p12MenuCount   = 6
	p12MenuSet     = 0
	p12MenuCoord   = 1
	p12MenuOpenDir = 2
	p12MenuTerm    = 3
	p12MenuPause   = 4
	p12MenuRemove  = 5
)

var p12DangerColor = s.Hex("#E5A0A0")

var p12MenuBackground = s.Hex("#18181B")

func init() {
	registerOverlay(12, p12MenuOverlay)
}

func p12MenuOverlay(a *App) {
	st := p12StateOf(a)
	ui.Show(func() bool { return st.menuOpen.Get() }, func() {
		p12DrawMenu(a, st)
	})
}

// p12OpenBotMenu opens the menu for the default demo Bot at the design
// position (kept for compatibility).
func p12OpenBotMenu(a *App) {
	p12OpenBotMenuAt(a, ContactBotID, p12MenuLeft, p12MenuTop)
}

// p12OpenBotMenuFor opens the menu for botID at the design position.
func p12OpenBotMenuFor(a *App, botID string) {
	p12OpenBotMenuAt(a, botID, p12MenuLeft, p12MenuTop)
}

// p12OpenBotMenuAt opens the menu for botID at the given window coordinates
// (the narrow drawer uses the pointer position).
func p12OpenBotMenuAt(a *App, botID string, x, y float32) {
	if botID == "" {
		botID = ContactBotID
	}
	st := p12StateOf(a)
	same := a.Page() == 12 && !st.creating.Peek() && st.editingID.Peek() == botID
	if !same {
		st.creating.Set(false)
		st.editingID.Set(botID)
		p12LoadDraft(a, st, false)
	}
	if a.Page() != 12 {
		a.GoTo(12)
	}
	paused := false
	if d := a.Demo(); d != nil {
		paused = d.ProjectListenerPaused(botID)
	}
	st.menuBotID.Set(botID)
	st.menuPaused.Set(paused)
	st.menuX.Set(x)
	st.menuY.Set(y)
	st.menuHi.Set(0)
	st.menuOpen.Set(true)
}

func p12CloseMenu(st *p12State) {
	st.menuOpen.Set(false)
}

func p12ClampAxis(start, win, size, margin float32) float32 {
	max := win - size - margin
	if max < margin {
		max = margin
	}
	if start > max {
		start = max
	}
	if start < margin {
		start = margin
	}
	return start
}

func p12DrawMenu(a *App, st *p12State) {
	c := palette(false)
	size := ui.Current().Size()
	ui.Shortcut(0, ui.KeyEscape, func() { p12CloseMenu(st) })

	ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		scrim := ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
		)
		scrim.OnClick(func() { p12CloseMenu(st) })

		panel := ui.Column().Style(
			s.Position(s.Absolute),
			s.Left(func() float32 {
				return p12ClampAxis(st.menuX.Get(), size.Get().Width, p12MenuWidth, 8)
			}),
			s.Top(func() float32 {
				return p12ClampAxis(st.menuY.Get(), size.Get().Height, p12MenuHeight, 8)
			}),
			s.Width(p12MenuWidth), s.Direction(s.Vertical), s.Gap(1),
			s.Padding(5), s.Radius(10),
			s.Background(func() s.Color {
				if c.IsLight() {
					return c.Card
				}
				return p12MenuBackground
			}()),
			s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Color: s.RGBA(0, 0, 0, 0.56)}),
			s.Font(kitFontSans), s.Overflow(s.Clip),
		).Role(ui.RoleMenu).Label("Bot 右键菜单").Focusable().AutoFocus().
			OnKey(func(k ui.KeyEvent) bool { return p12MenuKey(a, st, k) })

		panel.Children(func() {
			p12MenuItems(a, st, c)
		})
	})
}

var p12MenuMeta = []struct {
	icon   string
	label  string
	danger bool
}{
	{"settings", "Bot 设置", false},
	{"git-branch", "新建统筹会话", false},
	{"folder", "打开项目目录", false},
	{"terminal", "独立安全终端", false},
	{"clock", "暂停监听", false},
	{"x", "移除此 Bot", true},
}

func p12MenuLabel(idx int, st *p12State) string {
	if idx == p12MenuPause {
		if st.menuPaused.Get() {
			return "恢复监听"
		}
		return "暂停监听"
	}
	if idx < 0 || idx >= len(p12MenuMeta) {
		return ""
	}
	return p12MenuMeta[idx].label
}

func p12MenuItems(a *App, st *p12State, c Colors) {
	for i, meta := range p12MenuMeta {
		idx := i
		if idx == p12MenuPause {
			ui.Box().Style(
				s.Width(s.Fill), s.Height(1), s.NoShrink(true),
				s.Margin(4, 6), s.Background(c.Line),
			)
		}
		item := ui.Row().Style(
			s.Width(s.Fill), s.Height(p12MenuItemH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(9),
			s.Padding(0, 10), s.Radius(6),
			s.Background(func() s.Color {
				if st.menuHi.Get() == idx {
					return c.Active()
				}
				return s.Transparent
			}),
			s.TextColor(func() s.Color {
				if meta.danger {
					return kitToneText(c.IsLight(), kitToneErr)
				}
				if st.menuHi.Get() == idx {
					return c.Ink
				}
				return c.Muted
			}),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.FontWeight(func() s.Weight {
				if st.menuHi.Get() == idx {
					return s.Medium
				}
				return s.Regular
			}),
			s.Cursor(s.CursorPointer), kitButtonMotion,
		).Role(ui.RoleMenuItem).Label(func() string { return p12MenuLabel(idx, st) }).
			OnHover(func(in bool) {
				if in {
					st.menuHi.Set(idx)
				}
			}).
			OnClick(func() { p12MenuPick(a, st, idx) })
		item.Children(func() {
			ui.Dynamic(func() {
				col := c.Muted
				if meta.danger {
					col = kitToneText(c.IsLight(), kitToneErr)
				} else if st.menuHi.Get() == idx {
					col = c.Ink
				}
				icon(meta.icon, 14, col)
			})
			ui.Text(func() string { return p12MenuLabel(idx, st) }).Style(
				s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1),
			)
		})
	}
}

func p12MenuKey(a *App, st *p12State, k ui.KeyEvent) bool {
	switch k.Key {
	case ui.KeyEscape:
		p12CloseMenu(st)
		return true
	case ui.KeyDown:
		st.menuHi.Set((st.menuHi.Peek() + 1) % p12MenuCount)
		return true
	case ui.KeyUp:
		st.menuHi.Set((st.menuHi.Peek() + p12MenuCount - 1) % p12MenuCount)
		return true
	case ui.KeyEnter, ui.KeySpace:
		p12MenuPick(a, st, st.menuHi.Peek())
		return true
	}
	return false
}

func p12MenuPick(a *App, st *p12State, idx int) {
	p12CloseMenu(st)
	p12MenuAction(a, st, idx)
}

func p12MenuAction(a *App, st *p12State, idx int) {
	target := st.menuBotID.Peek()
	if target == "" {
		target = ContactBotID
	}
	d := a.Demo()
	switch idx {
	case p12MenuSet:
		st.err.Set("")
		if a.Page() != 12 {
			p12OpenEdit(a, target)
		}
	case p12MenuCoord:
		if target == ContactBotID {
			workspaceOpenSession(a, SessionCoord)
			return
		}
		sess, err := ensureProjectRoleSession(a, target, RolePlanner)
		if err != nil {
			st.err.Set("新建统筹会话失败：" + err.Error())
			return
		}
		st.err.Set("")
		workspaceOpenSession(a, sess.ID)
	case p12MenuOpenDir:
		path := p12DefaultDir
		if d != nil {
			if dirs := d.ProjectDirs(target); len(dirs) > 0 && dirs[0] != "" {
				path = dirs[0]
			}
		}
		st.dirViewPath.Set(path)
		st.dirViewOpen.Set(true)
		st.err.Set("")
		st.notice.Set("")
	case p12MenuTerm:
		if target == ContactBotID {
			workspaceSelectTool(a, PaneTerminal)
			a.OpenSessionAt(SessionBotMain, 9)
			return
		}
		if d == nil {
			return
		}
		main := d.PrimarySession(target)
		if main == nil {
			return
		}
		a.OpenSession(main.ID)
		workspaceSelectTool(a, PaneTerminal)
	case p12MenuPause:
		st.err.Set("")
		current := false
		if d != nil {
			current = d.ProjectListenerPaused(target)
			_ = d.SetProjectListenerPaused(target, !current)
		}
		now := !current
		st.menuPaused.Set(now)
		if now {
			st.notice.Set("已暂停监听（仅本地示例，不影响真实监听）。")
		} else {
			st.notice.Set("已恢复监听（仅本地示例）。")
		}
	case p12MenuRemove:
		if d != nil {
			_ = d.ArchiveProject(target)
		}
		st.dirViewOpen.Set(false)
		st.err.Set("")
		st.notice.Set("")
		a.DemoChanged()
	}
}
