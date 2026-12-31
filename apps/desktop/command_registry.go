package main

// 全局命令注册（#146）。
//
// 命令面板中的静态命令（新建、工具、模型、主题等）在这里按稳定 ID 注册，
// 页面 08 只负责搜索、选中与执行，不在绘制里硬编码命令分支。其他模块可在
// 自己的 init 里用 registerCommand 注册或替换同名命令，不需要改 page08.go。
// 命令只操作本地模拟状态，不连接真实模型、终端、文件、后端或会话。

import (
	"strings"
	"sync"
)

// paletteCommand is one static command available to the global command
// palette. ID is the stable identifier used for execution and override;
// Run re-reads the current state from App at execution time.
type paletteCommand struct {
	ID       string
	Group    string
	Label    string
	Meta     string
	Icon     string
	Keywords []string
	Run      func(*App)
}

var (
	paletteCommandMu    sync.RWMutex
	paletteCommandOrder []string
	paletteCommands     = map[string]paletteCommand{}
)

func normalizePaletteCommand(cmd paletteCommand) paletteCommand {
	cmd.ID = strings.TrimSpace(cmd.ID)
	cmd.Group = strings.TrimSpace(cmd.Group)
	cmd.Label = strings.TrimSpace(cmd.Label)
	cmd.Meta = strings.TrimSpace(cmd.Meta)
	cmd.Icon = strings.TrimSpace(cmd.Icon)
	if cmd.ID == "" {
		panic("command: id is empty")
	}
	if cmd.Label == "" {
		panic("command: label is empty")
	}
	if cmd.Run == nil {
		panic("command: Run is nil")
	}
	if cmd.Group == "" {
		cmd.Group = "命令"
	}
	if len(cmd.Keywords) > 0 {
		seen := make(map[string]bool, len(cmd.Keywords))
		out := make([]string, 0, len(cmd.Keywords))
		for _, kw := range cmd.Keywords {
			kw = strings.TrimSpace(kw)
			if kw == "" || seen[kw] {
				continue
			}
			seen[kw] = true
			out = append(out, kw)
		}
		cmd.Keywords = out
	}
	return cmd
}

// registerCommand registers cmd or replaces the command with the same ID,
// keeping its position in the registry order.
func registerCommand(cmd paletteCommand) {
	cmd = normalizePaletteCommand(cmd)
	paletteCommandMu.Lock()
	defer paletteCommandMu.Unlock()
	if _, exists := paletteCommands[cmd.ID]; !exists {
		paletteCommandOrder = append(paletteCommandOrder, cmd.ID)
	}
	paletteCommands[cmd.ID] = cmd
}

// registerCommandDefault registers cmd only if no command with its ID exists,
// so a module that registered the ID earlier is not overwritten by a default.
func registerCommandDefault(cmd paletteCommand) {
	cmd = normalizePaletteCommand(cmd)
	paletteCommandMu.Lock()
	defer paletteCommandMu.Unlock()
	if _, exists := paletteCommands[cmd.ID]; exists {
		return
	}
	paletteCommandOrder = append(paletteCommandOrder, cmd.ID)
	paletteCommands[cmd.ID] = cmd
}

// unregisterCommand removes a command by ID and reports whether it existed.
// Built-in defaults are not removed here; tests use it to clean up their own
// registrations.
func unregisterCommand(id string) bool {
	id = strings.TrimSpace(id)
	paletteCommandMu.Lock()
	defer paletteCommandMu.Unlock()
	if _, exists := paletteCommands[id]; !exists {
		return false
	}
	delete(paletteCommands, id)
	for i, key := range paletteCommandOrder {
		if key == id {
			paletteCommandOrder = append(paletteCommandOrder[:i], paletteCommandOrder[i+1:]...)
			break
		}
	}
	return true
}

// commandSnapshot returns registered commands in registration order.
func commandSnapshot() []paletteCommand {
	paletteCommandMu.RLock()
	defer paletteCommandMu.RUnlock()
	out := make([]paletteCommand, 0, len(paletteCommandOrder))
	for _, id := range paletteCommandOrder {
		if cmd, ok := paletteCommands[id]; ok {
			out = append(out, cmd)
		}
	}
	return out
}

// commandByID returns the registered command with id.
func commandByID(id string) (paletteCommand, bool) {
	paletteCommandMu.RLock()
	defer paletteCommandMu.RUnlock()
	cmd, ok := paletteCommands[strings.TrimSpace(id)]
	return cmd, ok
}

// commandOpenTool opens one of the five right-pane tools for the current
// session through the shared #127/#141 entries, keeping the page and draft
// when the current page can show tools.
func commandOpenTool(a *App, pane string) {
	if a == nil || !workspaceValidTool(pane) {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	sessionID := a.CurrentSessionID()
	if sessionID == "" {
		sessionID = d.SessionID
	}
	if sessionID == "" || d.Session(sessionID) == nil {
		sessionID = SessionMioMain
	}
	if d.Session(sessionID) == nil {
		return
	}
	if !shellPageHasTools(a.Page()) || workspaceActiveSessionID(a) != sessionID {
		if !a.OpenSession(sessionID) {
			return
		}
	}
	if !projectToolsSelectTool(a, pane) && !workspaceSelectTool(a, pane) {
		return
	}
	if a.HasPanel() && !a.PanelOpen() {
		a.TogglePanel()
	}
	shell := shellStateFor(a)
	if shell.lastWidth > 0 && shell.lastWidth <= shellNarrowMax {
		shell.pendingTool = 0
		shell.drawerOpen.Set(false)
		shell.keepToolPage = a.Page()
		shell.toolViewOpen.Set(true)
	}
}

// commandOpenPage navigates from a palette command without leaving page 08 in
// the back history (same rule as the palette's own entries).
func commandOpenPage(a *App, page int) {
	if a == nil {
		return
	}
	p08Navigate(a, page)
}

func init() {
	registerCommandDefault(paletteCommand{
		ID: "cmd:new-bot", Group: "常用操作", Label: "新建项目 Bot", Meta: "Ctrl+N",
		Icon:     "plus",
		Keywords: []string{"新建", "创建", "项目 bot", "bot", "new", "new-bot"},
		Run: func(a *App) {
			commandOpenPage(a, 12)
			p12OpenCreate(a)
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:terminal", Group: "常用操作", Label: "打开独立安全终端", Meta: "页面",
		Icon:     "terminal",
		Keywords: []string{"安全终端", "终端", "pty", "terminal"},
		Run: func(a *App) {
			p08GoPage(a, 9)
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:browser", Group: "常用操作", Label: "打开内置浏览器", Meta: "Ctrl+B",
		Icon:     "globe",
		Keywords: []string{"浏览器", "内置浏览器", "browser", "预览"},
		Run: func(a *App) {
			p08GoPage(a, 5)
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:settings", Group: "常用操作", Label: "进入设置", Meta: "Ctrl+,",
		Icon:     "settings",
		Keywords: []string{"设置", "settings", "偏好", "模型"},
		Run: func(a *App) {
			p08GoPage(a, 7)
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:new-task", Group: "命令 · 新建", Label: "新建任务", Meta: "看板",
		Icon:     "plus",
		Keywords: []string{"新建", "创建", "任务", "看板", "new", "task"},
		Run: func(a *App) {
			commandOpenPage(a, 4)
			p04CreateOpen(a, p04StateOf(a))
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:new-plan", Group: "命令 · 新建", Label: "新建计划", Meta: "定时",
		Icon:     "plus",
		Keywords: []string{"新建", "创建", "计划", "定时", "日程", "new", "schedule", "plan"},
		Run: func(a *App) {
			commandOpenPage(a, 6)
			p06OpenNew(p06StateOf(a), scheduleStoreFor(a))
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:new-memory", Group: "命令 · 新建", Label: "新建记忆", Meta: "记忆中心",
		Icon:     "plus",
		Keywords: []string{"新建", "创建", "记忆", "memory", "new"},
		Run: func(a *App) {
			commandOpenPage(a, 13)
			p13OpenAdd(p13StateFor(a))
		},
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:tool-board", Group: "命令 · 工具", Label: "工具：看板", Meta: "当前会话",
		Icon:     "kanban",
		Keywords: []string{"工具", "看板", "任务", "tool", "board"},
		Run:      func(a *App) { commandOpenTool(a, PaneBoard) },
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:tool-history", Group: "命令 · 工具", Label: "工具：历史", Meta: "当前会话",
		Icon:     "history",
		Keywords: []string{"工具", "历史", "会话历史", "tool", "history"},
		Run:      func(a *App) { commandOpenTool(a, PaneHistory) },
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:tool-browser", Group: "命令 · 工具", Label: "工具：浏览器", Meta: "当前会话",
		Icon:     "globe",
		Keywords: []string{"工具", "浏览器", "预览", "tool", "browser"},
		Run:      func(a *App) { commandOpenTool(a, PaneBrowser) },
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:tool-terminal", Group: "命令 · 工具", Label: "工具：终端", Meta: "当前会话",
		Icon:     "terminal",
		Keywords: []string{"工具", "终端", "命令行", "tool", "terminal"},
		Run:      func(a *App) { commandOpenTool(a, PaneTerminal) },
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:tool-files", Group: "命令 · 工具", Label: "工具：文件", Meta: "当前会话",
		Icon:     "folder",
		Keywords: []string{"工具", "文件", "diff", "工作区", "tool", "files"},
		Run:      func(a *App) { commandOpenTool(a, PaneFiles) },
	})
	registerCommandDefault(paletteCommand{
		ID: "cmd:theme", Group: "命令 · 主题", Label: "主题与外观设置", Meta: "工作台偏好",
		Icon:     "sliders",
		Keywords: []string{"主题", "外观", "浅色", "深色", "系统", "缩放", "字号", "减弱动效", "theme", "appearance"},
		Run: func(a *App) {
			commandOpenPage(a, prefsPage)
		},
	})
}
