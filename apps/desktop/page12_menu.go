package main

// 第 12 页的项目 Bot 右键菜单，作为整窗浮层由外壳的 registerOverlay(12)
// 绘制在卡片之上（design/mio-ui v12 的 .ctx-menu，1440×900 定稿位置
// inset-inline-start:224px; top:268px，宽 196px）。
//
// 菜单入口是左侧栏（及窄窗抽屉）的项目 Bot 行右键：右键时切到 12 页并在
// 定稿位置打开菜单。菜单只操作本地演示状态：Bot 设置打开本页，独立安全终端
// 跳到 09 页，新建统筹会话跳到 02 页，打开项目目录 / 暂停监听 / 移除此 Bot
// 只写本页本地提示，不访问真实目录、不启动或暂停真实监听、不移除任何真实
// Bot 或配置。点击菜单外、Esc 或再次右键会关闭菜单。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// 定稿 .ctx-menu 的位置、宽度与高度（6 项 + 分隔线 + 内边距）。
	p12MenuLeft   = 224
	p12MenuTop    = 268
	p12MenuWidth  = 196
	p12MenuHeight = 219
	p12MenuItemH  = 32

	// 菜单项下标，顺序同定稿：Bot 设置、新建统筹会话、打开项目目录、
	// 独立安全终端、分隔线、暂停监听、移除此 Bot。
	p12MenuCount   = 6
	p12MenuSet     = 0
	p12MenuCoord   = 1
	p12MenuOpenDir = 2
	p12MenuTerm    = 3
	p12MenuPause   = 4
	p12MenuRemove  = 5
)

// p12DangerColor 是定稿 .ctx-item.danger 的浅红色。
var p12DangerColor = s.Hex("#E5A0A0")

// p12MenuBackground 是定稿 .ctx-menu 的 #18181B 面板底色。
var p12MenuBackground = s.Hex("#18181B")

func init() {
	registerOverlay(12, p12MenuOverlay)
}

// p12MenuOverlay 是整窗浮层：菜单状态打开时画透明遮罩和菜单。
func p12MenuOverlay(a *App) {
	st := p12StateOf(a)
	ui.Show(func() bool { return st.menuOpen.Get() }, func() {
		p12DrawMenu(a, st)
	})
}

// p12OpenBotMenu 由桌面侧栏 Bot 行右键调用：切到 12 页并在定稿位置打开
// 菜单；已在 12 页时保留当前草稿。不读写真实数据。
func p12OpenBotMenu(a *App) {
	p12OpenBotMenuAt(a, p12MenuLeft, p12MenuTop)
}

// p12OpenBotMenuAt 在指定的窗口坐标打开菜单（窄窗抽屉按指针位置）。
func p12OpenBotMenuAt(a *App, x, y float32) {
	st := p12StateOf(a)
	if a.Page() != 12 {
		p12ResetDraft(a, st)
		a.GoTo(12)
	}
	st.menuX.Set(x)
	st.menuY.Set(y)
	st.menuHi.Set(0)
	st.menuOpen.Set(true)
}

func p12CloseMenu(st *p12State) {
	st.menuOpen.Set(false)
}

// p12ClampAxis 把菜单的起点限制在窗口内，留 margin 边距。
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
			s.Background(p12MenuBackground),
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

// p12MenuLabels 是菜单项的图标、文案固定部分与危险样式；暂停监听一项的
// 文案由 p12MenuLabel 根据本地状态返回。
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
		if st.paused.Get() {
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
					return p12DangerColor
				}
				if st.menuHi.Get() == idx {
					return c.Ink
				}
				return c.Muted
			}),
			s.Font(kitFontSans), s.FontSize(kitSizeCaption),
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
					col = p12DangerColor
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

// p12MenuKey 处理菜单面板的键盘：上下选择、Enter/Space 执行、Esc 关闭。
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

// p12MenuAction 执行菜单项。所有动作只改本地示例状态或页面路由。
func p12MenuAction(a *App, st *p12State, idx int) {
	switch idx {
	case p12MenuSet:
		st.err.Set("")
		if a.Page() != 12 {
			p12ResetDraft(a, st)
			a.GoTo(12)
		}
	case p12MenuCoord:
		if d := a.Demo(); d != nil {
			if d.Session(SessionCoord) != nil {
				d.OpenSession(SessionCoord)
			}
		}
		a.GoTo(2)
	case p12MenuOpenDir:
		// 展示合成的示例目录内容（不读真实文件系统），并可跳到示例文件页。
		path := st.saved.dir
		if path == "" {
			path = p12DefaultDir
		}
		st.dirViewPath.Set(path)
		st.dirViewOpen.Set(true)
		st.err.Set("")
		st.notice.Set("")
	case p12MenuTerm:
		if d := a.Demo(); d != nil {
			if sess := d.Session(SessionBotMain); sess != nil {
				d.OpenSession(SessionBotMain)
				if sess.PaneTab != PaneTerminal {
					d.SelectPane(PaneTerminal)
				}
			}
		}
		a.GoTo(9)
	case p12MenuPause:
		st.err.Set("")
		now := !st.paused.Peek()
		st.paused.Set(now)
		if now {
			st.notice.Set("已暂停监听（仅本地示例，不影响真实监听）。")
		} else {
			st.notice.Set("已恢复监听（仅本地示例）。")
		}
	case p12MenuRemove:
		// 可撤销的本地移除：只翻转本页 removed 标记，Demo 联系人和会话不动，
		// 侧栏/标签暂时隐藏该 Bot，随时可从空态或侧栏恢复行还原。
		st.removed.Set(true)
		st.dirViewOpen.Set(false)
		st.err.Set("")
		st.notice.Set("")
	}
}
