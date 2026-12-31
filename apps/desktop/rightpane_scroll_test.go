package main

// #199 · 右栏工具与整窗浮层命中区域回归。
//
// 复现：1440×900 主聊长对话里，右栏切到浏览器或终端后，外壳为当前工具挂载
// 05/09 的整窗浮层注册项；浮层未展开时外壳仍画一个铺满窗口的透明容器，它参与
// MyGo 的 deepHit（滚轮命中），吞掉聊天正文上的滚轮。切回看板/历史/文件恢复。
//
// 覆盖：
//   - 默认启动（NewApp）与 01 页五个右栏工具：鼠标在聊天正文可滚动、在工具内
//     不误滚聊天；
//   - 05/09 样例页未展开全宽预览/终端、12 页右键菜单未打开时，滚轮可滚内容；
//   - 浏览器全宽预览、终端全屏展开时挡住聊天滚轮，关闭后恢复；
//   - 跨会话切换保留各自工具、草稿和滚动位置，切回后滚轮继续可用；
//   - 390×796 窄窗抽屉与工具浮层：浮层内不滚聊天，关闭后恢复；
//   - MIO_CAPTURE_199 渲染原生脱敏截图。
// 全部使用本地模拟数据，不连接真实模型、终端、浏览器、文件、网络或后端。

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func rpsFindY(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	info, ok := tt.Find(text)
	if !ok {
		t.Fatalf("text %q missing; texts %q", text, tt.Texts())
	}
	return info.Y
}

func rpsLongChat(d *Demo, sessionID string) {
	for i := 0; i < 10; i++ {
		if !d.AppendMessage(sessionID, &Message{
			FromUser: true,
			Blocks:   []Block{{Kind: BlockProse, Text: "长对话本地模拟提问，用来验证右栏工具下的聊天滚轮。"}},
		}) {
			return
		}
		d.AppendMockReply(sessionID, "长对话本地模拟回复，内容只存在本机内存中，不连接真实模型或服务。")
	}
}

// rpsWheelScrolls reports whether one wheel step at p moves the anchor, then
// scrolls back to the starting position for the next case.
func rpsWheelScrolls(t *testing.T, tt *ui.Tester, p ui.Point, dy float32, anchor string) bool {
	t.Helper()
	before := rpsFindY(t, tt, anchor)
	tt.Scroll(p, 0, dy)
	tt.Frame()
	after := rpsFindY(t, tt, anchor)
	moved := !wpNear(before, after)
	if moved {
		tt.Scroll(p, 0, -dy)
		tt.Frame()
		if back := rpsFindY(t, tt, anchor); !wpNear(before, back) {
			t.Fatalf("anchor %q did not return after scrolling back: before %.1f back %.1f", anchor, before, back)
		}
	}
	return moved
}

// rpsWheelBlocked reports whether a wheel step at p leaves the anchor still.
func rpsWheelBlocked(t *testing.T, tt *ui.Tester, p ui.Point, dy float32, anchor string) bool {
	t.Helper()
	before := rpsFindY(t, tt, anchor)
	tt.Scroll(p, 0, dy)
	tt.Frame()
	after := rpsFindY(t, tt, anchor)
	return wpNear(before, after)
}

// TestRightPaneWheelScrollsChatWithEveryTool is the #199 regression on the
// default NewApp start: all five right-pane tools scroll the long chat when
// the pointer is over the chat body, and a wheel over the tool never scrolls
// the chat behind it.
func TestRightPaneWheelScrollsChatWithEveryTool(t *testing.T) {
	a := NewApp()
	rpsLongChat(a.Demo(), SessionMioMain)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)

	if a.Page() != 1 || !wpRole(t, tt, ui.RoleTab, "看板").Selected {
		t.Fatalf("default start: page=%d", a.Page())
	}
	chat := ui.Point{X: 560, Y: 380}
	toolPoint := ui.Point{X: 1280, Y: 420}
	for _, tc := range wpToolCases() {
		tc := tc
		wpClickRole(t, tt, ui.RoleTab, tc.title)
		if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
			t.Errorf("tool %q: wheel over chat body did not scroll the conversation", tc.title)
		}
		if !rpsWheelBlocked(t, tt, toolPoint, 300, wpMioSeed) {
			t.Errorf("tool %q: wheel over the right pane scrolled the chat", tc.title)
		}
	}
}

// TestRightPaneHiddenOverlayContainersDoNotSwallowWheel checks the other
// registered overlays (05/09 sample pages without full preview, 12 without an
// open Bot menu) let the wheel through, while an open menu keeps isolation.
func TestRightPaneHiddenOverlayContainersDoNotSwallowWheel(t *testing.T) {
	t.Run("page05 sample", func(t *testing.T) {
		a := NewApp()
		rpsLongChat(a.Demo(), SessionBotMain)
		a.startAt(5)
		tt := ui.NewTester(a.View, 1440, 900)
		defer tt.Close()
		defer wpCheckClean(t, tt)
		w := sessionWorkspaceFor(a)
		tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 300)
		tt.Frame()
		if w.ScrollOffset(SessionBotMain) <= 0 {
			t.Fatalf("page 05 browser sample: wheel over chat did not scroll (offset %v)", w.ScrollOffset(SessionBotMain))
		}
	})
	t.Run("page09 sample", func(t *testing.T) {
		a := NewApp()
		rpsLongChat(a.Demo(), SessionBotMain)
		a.startAt(9)
		tt := ui.NewTester(a.View, 1440, 900)
		defer tt.Close()
		defer wpCheckClean(t, tt)
		anchor := "帮我重启一下服务，应该要输 sudo 密码。"
		if !rpsWheelScrolls(t, tt, ui.Point{X: 560, Y: 380}, 300, anchor) {
			t.Fatalf("page 09 terminal sample: wheel over chat did not scroll")
		}
	})
	t.Run("page12 bot settings and menu", func(t *testing.T) {
		a := NewApp()
		a.startAt(12)
		tt := ui.NewTester(a.View, 1440, 900)
		defer tt.Close()
		defer wpCheckClean(t, tt)
		anchor := "头像"
		point := ui.Point{X: 600, Y: 500}
		if !rpsWheelScrolls(t, tt, point, 300, anchor) {
			t.Fatalf("page 12: wheel over Bot settings did not scroll while menu closed")
		}
		if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
			t.Fatalf("open Bot menu: %v", err)
		}
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); !ok {
			t.Fatalf("Bot menu missing; texts %q", tt.Texts())
		}
		if !rpsWheelBlocked(t, tt, point, 300, anchor) {
			t.Errorf("page 12: wheel behind an open Bot menu scrolled the settings")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
			t.Fatal("Esc did not close the Bot menu")
		}
		if !rpsWheelScrolls(t, tt, point, 300, anchor) {
			t.Errorf("page 12: wheel did not resume after closing the Bot menu")
		}
	})
}

// TestRightPaneFullOverlayBlocksAndRestoresChatWheel checks the full-width
// browser preview and terminal modal isolate the chat wheel while open, and
// closing them returns scrolling, tool, draft and page to the user.
func TestRightPaneFullOverlayBlocksAndRestoresChatWheel(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	rpsLongChat(d, SessionMioMain)
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)
	if !d.SetDraft(SessionMioMain, "全宽浮层草稿保留") {
		t.Fatal("set draft failed")
	}
	tt.Frame()
	chat := ui.Point{X: 560, Y: 380}

	// Browser full preview modal.
	wpClickRole(t, tt, ui.RoleTab, "浏览器")
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Fatalf("browser full preview dialog missing; texts %q", tt.Texts())
	}
	if !rpsWheelBlocked(t, tt, chat, 300, wpMioSeed) {
		t.Errorf("browser full preview: wheel over chat behind the modal scrolled it")
	}
	wpClick(t, tt, "退出全宽")
	if tt.HasText("Mio Preview · 全宽预览") {
		t.Fatal("退出全宽 did not close the browser preview")
	}
	if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
		t.Errorf("browser full preview: wheel did not resume after closing")
	}

	// Terminal full-screen modal.
	wpClickRole(t, tt, ui.RoleTab, "终端")
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "独立安全终端 · 本地演示"); !ok {
		t.Fatalf("terminal full dialog missing; texts %q", tt.Texts())
	}
	if !rpsWheelBlocked(t, tt, chat, 300, wpMioSeed) {
		t.Errorf("terminal full overlay: wheel over chat behind the modal scrolled it")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("独立安全终端 · 本地演示") {
		t.Fatal("Esc did not close the terminal overlay")
	}
	if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
		t.Errorf("terminal full overlay: wheel did not resume after Esc")
	}
	if a.Page() != 1 || d.SessionID != SessionMioMain || d.Session(SessionMioMain).PaneTab != PaneTerminal {
		t.Errorf("overlay close changed context: page=%d session=%q pane=%q", a.Page(), d.SessionID, d.Session(SessionMioMain).PaneTab)
	}
	if got := d.Draft(SessionMioMain); got != "全宽浮层草稿保留" {
		t.Errorf("overlay close changed draft: %q", got)
	}
}

// TestRightPaneCrossSessionScrollDraftAndNarrowDrawer covers per-session
// scroll/draft with browser and terminal tools and the 390×796 narrow drawer
// tools sheet: wheel works after closing the sheet, never behind it.
func TestRightPaneCrossSessionScrollDraftAndNarrowDrawer(t *testing.T) {
	t.Run("cross session", func(t *testing.T) {
		a := NewApp()
		d := a.Demo()
		rpsLongChat(d, SessionMioMain)
		rpsLongChat(d, SessionBotMain)
		a.startAt(1)
		tt := ui.NewTester(a.View, 1440, 900)
		defer tt.Close()
		defer wpCheckClean(t, tt)
		w := sessionWorkspaceFor(a)
		chat := ui.Point{X: 560, Y: 380}

		wpClickRole(t, tt, ui.RoleTab, "浏览器")
		if !d.SetDraft(SessionMioMain, "Mio 跨会话草稿") || !d.SetDraft(SessionBotMain, "Bot 跨会话草稿") {
			t.Fatal("set drafts failed")
		}
		tt.Frame()
		if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
			t.Fatalf("Mio browser tool: chat did not scroll")
		}
		// Leave Mio scrolled down by one wheel step.
		tt.Scroll(chat, 0, 300)
		tt.Frame()
		mioScroll := w.ScrollOffset(SessionMioMain)
		if mioScroll <= 0 {
			t.Fatalf("Mio scroll offset not recorded: %v", mioScroll)
		}

		// Bot page 05: terminal tool, scroll it down too.
		wpClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
		if a.Page() != 5 || d.SessionID != SessionBotMain {
			t.Fatalf("Bot tab landed page=%d session=%q", a.Page(), d.SessionID)
		}
		wpClickRole(t, tt, ui.RoleTab, "终端")
		tt.Scroll(chat, 0, 300)
		tt.Frame()
		botScroll := w.ScrollOffset(SessionBotMain)
		if botScroll <= 0 {
			t.Fatalf("Bot scroll offset not recorded: %v", botScroll)
		}

		// Back to Mio: tool, scroll offset and draft restored, wheel still works.
		wpClickRole(t, tt, ui.RoleButton, "Mio")
		tt.ClickAt(testTabsHomeTab(t, tt).Bounds.Center())
		tt.Frame()
		if a.Page() != 1 || d.SessionID != SessionMioMain || !wpRole(t, tt, ui.RoleTab, "浏览器").Selected {
			t.Fatalf("Mio restore wrong: page=%d session=%q", a.Page(), d.SessionID)
		}
		if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
			t.Errorf("Mio scroll offset = %v, want %v", got, mioScroll)
		}
		if got := d.Draft(SessionMioMain); got != "Mio 跨会话草稿" {
			t.Errorf("Mio draft = %q", got)
		}
		if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
			t.Errorf("Mio browser tool after session switch: wheel did not scroll chat")
		}

		// Back to Bot: terminal scroll offset and draft restored, wheel works.
		wpClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
		if a.Page() != 5 || d.SessionID != SessionBotMain || !wpRole(t, tt, ui.RoleTab, "终端").Selected {
			t.Fatalf("Bot restore wrong: page=%d session=%q", a.Page(), d.SessionID)
		}
		if got := w.ScrollOffset(SessionBotMain); got != botScroll {
			t.Errorf("Bot scroll offset = %v, want %v", got, botScroll)
		}
		if got := d.Draft(SessionBotMain); got != "Bot 跨会话草稿" {
			t.Errorf("Bot draft = %q", got)
		}
		// On page 05 the main conversation sits left; the terminal panel is right.
		chatBot := "在右侧内置浏览器打开本地预览，顺便看看服务状态需不需要输密码。"
		if !rpsWheelScrolls(t, tt, chat, 300, chatBot) {
			t.Errorf("Bot terminal tool after session switch: wheel did not scroll chat")
		}
	})

	t.Run("narrow drawer", func(t *testing.T) {
		a := NewApp()
		rpsLongChat(a.Demo(), SessionMioMain)
		a.startAt(1)
		tt := ui.NewTester(a.View, 390, 796)
		defer tt.Close()
		defer wpCheckClean(t, tt)
		chat := ui.Point{X: 195, Y: 340}

		// Open drawer and the tools sheet; wheel over the sheet never scrolls chat.
		wpClick(t, tt, "打开导航菜单")
		if !tt.HasText("本页工具 · 看板") {
			t.Fatalf("drawer tool entry missing: %q", tt.Texts())
		}
		wpClick(t, tt, "本页工具 · 看板")
		if !shellStateFor(a).toolViewOpen.Peek() {
			t.Fatal("tools sheet did not open")
		}
		sheetPoint := ui.Point{X: 200, Y: 420}
		if !rpsWheelBlocked(t, tt, sheetPoint, 300, wpMioSeed) {
			t.Errorf("narrow tools sheet: wheel behind the sheet scrolled chat")
		}
		wpClick(t, tt, "终端")
		if !shellStateFor(a).toolViewOpen.Peek() || a.Demo().Session(SessionMioMain).PaneTab != PaneTerminal {
			t.Fatal("switching tool inside the sheet failed")
		}
		if !rpsWheelBlocked(t, tt, sheetPoint, 300, wpMioSeed) {
			t.Errorf("narrow terminal sheet: wheel behind the sheet scrolled chat")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Fatal("Esc did not close the tools sheet")
		}
		if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
			t.Errorf("narrow window with terminal tool: wheel did not scroll chat after closing sheet")
		}

		// Same for browser tool chosen from the sheet.
		wpClick(t, tt, "打开导航菜单")
		if !tt.HasText("本页工具 · 终端") {
			t.Fatalf("drawer entry did not follow terminal: %q", tt.Texts())
		}
		wpClick(t, tt, "本页工具 · 终端")
		wpClick(t, tt, "浏览器")
		if a.Demo().Session(SessionMioMain).PaneTab != PaneBrowser || !shellStateFor(a).toolViewOpen.Peek() {
			t.Fatal("sheet browser switch failed")
		}
		if !rpsWheelBlocked(t, tt, sheetPoint, 300, wpMioSeed) {
			t.Errorf("narrow browser sheet: wheel behind the sheet scrolled chat")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if shellStateFor(a).toolViewOpen.Peek() {
			t.Fatal("Esc did not close the browser sheet")
		}
		if !rpsWheelScrolls(t, tt, chat, 300, wpMioSeed) {
			t.Errorf("narrow window with browser tool: wheel did not scroll chat after closing sheet")
		}
	})
}

// TestRightPaneScrollCapture199 writes the PR screenshot when MIO_CAPTURE_199
// names the output path. It renders the real 1440×900 shell with a long
// synthetic conversation scrolled down, the right pane on 终端, and a locally
// typed draft preserved; only local demo data is drawn.
func TestRightPaneScrollCapture199(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_199")
	if out == "" {
		t.Skip("set MIO_CAPTURE_199=<path.png> to write the issue #199 screenshot")
	}
	a := NewApp()
	d := a.Demo()
	rpsLongChat(d, SessionMioMain)
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if !d.SetDraft(SessionMioMain, "右栏切到终端后，主聊仍可用滚轮浏览，草稿保留。") {
		t.Fatal("set draft failed")
	}
	tt.Frame()
	wpClickRole(t, tt, ui.RoleTab, "终端")
	before := rpsFindY(t, tt, wpMioSeed)
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 300)
	tt.Frame()
	if wpNear(before, rpsFindY(t, tt, wpMioSeed)) {
		t.Fatalf("capture scenario did not scroll the chat with the terminal tool")
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture dir: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
}
