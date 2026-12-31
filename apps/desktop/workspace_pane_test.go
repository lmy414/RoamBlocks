package main

// #127 · 独立右栏工作区的真实 NewApp 交互回归。
//
// 覆盖：
//   - 01 页在真实 NewApp 中点击五个工具：不切页面/会话/聊天/滚动/草稿，面板复用
//     01/02/05/09/10；
//   - 每个会话记住自己的工具与草稿，切换会话与侧栏/通用入口回切都能恢复；
//   - 01 模拟浏览器 → 全宽预览 → 截屏回传当前会话，切换会话后目标与草稿正确；
//   - 全宽与 390 窄窗：工具、Esc、面板标题、浏览器/终端互跳、工具浮层内切工具；
//   - Ctrl+K 与 Back 不重置当前会话工具；-page/startAt 与 Ctrl+K 页码保留样例；
//   - 面板标题（窄窗 sheet 对话框名、全宽预览/终端对话框名）与实时渲染截图。
// 全部使用本地模拟数据；不连接真实模型、终端、浏览器、文件或网络。

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func wpClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %q: %v; texts %q", name, err, tt.Texts())
	}
	tt.Frame()
}

func wpClickRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v %q; texts %q", role, name, tt.Texts())
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
}

func wpRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v %q; texts %q", role, name, tt.Texts())
	}
	return info
}

func wpHasRole(tt *ui.Tester, role ui.AccessRole, name string) bool {
	_, ok := tt.AccessByRole(role, name)
	return ok
}

func wpCheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("window runtime: signals read once outside bindings: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("window runtime: effects that read no signal: %v", st)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("window runtime: signal writes inside bindings: %v", ow)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("window runtime: stores written outside setters: %v", sw)
	}
}

func wpNear(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= 0.75
}

// wpToolCase is one right-pane tool and the visible marker of its reused panel.
type wpToolCase struct {
	title  string
	pane   string
	marker func(*ui.Tester) bool
}

func wpToolCases() []wpToolCase {
	return []wpToolCase{
		{"历史", PaneHistory, func(tt *ui.Tester) bool {
			return wpHasRole(tt, ui.RoleNavigation, "会话历史分页") && tt.HasText("1–25 / 128") && tt.HasText("128 条")
		}},
		{"浏览器", PaneBrowser, func(tt *ui.Tester) bool {
			return tt.HasText("Mio Preview") && tt.HasText("侧栏与分页检查") && tt.HasText("切至安全终端")
		}},
		{"终端", PaneTerminal, func(tt *ui.Tester) bool {
			_, out := tt.AccessNamed("安全终端输出")
			return out && wpHasRole(tt, ui.RoleButton, "新建终端") && tt.HasText("Memory: 186.4M") && tt.HasText("[sudo] password for owner: ••••••••")
		}},
		{"文件", PaneFiles, func(tt *ui.Tester) bool {
			return wpHasRole(tt, ui.RoleList, "工作区文件") && tt.HasText("ui/tone/sidebar.css") && tt.HasText("变更 3")
		}},
		{"看板", PaneBoard, func(tt *ui.Tester) bool {
			return wpHasRole(tt, ui.RoleButton, "返回看板") && tt.HasText("侧栏与看板去杂乱") && tt.HasText("#12")
		}},
	}
}

const wpMioSeed = "把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。"

// TestWorkspacePaneSwitchesToolsInPlace is the real NewApp regression: all
// five tools work on page 01 without changing page, active session, main
// chat, scroll position or draft, and reuse panel 01/02/05/09/10.
func TestWorkspacePaneSwitchesToolsInPlace(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)

	d := a.Demo()
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tt.Type("Mio 右栏独立草稿")
	if got := d.Draft(SessionMioMain); got != "Mio 右栏独立草稿" {
		t.Fatalf("draft = %q", got)
	}

	// Scroll the main conversation; the tool switch must not move it.
	tt.Scroll(ui.Point{X: 560, Y: 360}, 0, -260)
	tt.Frame()
	seedBefore, ok := tt.Find(wpMioSeed)
	if !ok {
		t.Fatalf("seed message %q missing before scroll check", wpMioSeed)
	}

	for _, tc := range wpToolCases() {
		tc := tc
		wpClickRole(t, tt, ui.RoleTab, tc.title)
		if got := a.Page(); got != 1 {
			t.Fatalf("tool %q changed page to %d", tc.title, got)
		}
		if got := d.SessionID; got != SessionMioMain {
			t.Errorf("tool %q changed session to %q", tc.title, got)
		}
		if sess := d.Session(SessionMioMain); sess == nil || sess.PaneTab != tc.pane {
			t.Errorf("tool %q pane = %+v, want %q", tc.title, sess, tc.pane)
		}
		if info := wpRole(t, tt, ui.RoleTab, tc.title); !info.Selected {
			t.Errorf("tool %q tab not selected", tc.title)
		}
		if bot := wpRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot"); bot.Selected {
			t.Errorf("tool %q changed the active session tab", tc.title)
		}
		if !tc.marker(tt) {
			t.Errorf("tool %q panel body did not reuse its own panel; texts %q", tc.title, tt.Texts())
		}
		if !tt.HasText(wpMioSeed) || !tt.HasText("Mio 右栏独立草稿") {
			t.Errorf("tool %q changed main chat or draft", tc.title)
		}
		if got := d.Draft(SessionMioMain); got != "Mio 右栏独立草稿" {
			t.Errorf("tool %q draft = %q", tc.title, got)
		}
		after, ok := tt.Find(wpMioSeed)
		if !ok || !wpNear(after.Y, seedBefore.Y) {
			t.Errorf("tool %q moved the chat scroll: before y=%.1f after=%+v ok=%v", tc.title, seedBefore.Y, after, ok)
		}
	}
}

// TestWorkspacePaneSessionRestoreAndRealEntries checks per-session tool and
// draft restoration through session tabs, sidebar rows and the general
// App.OpenSession/OpenSessionAt entry, plus single-page sample defaults.
func TestWorkspacePaneSessionRestoreAndRealEntries(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)
	d := a.Demo()

	// Mio -> 终端, Bot -> 文件, Coord -> 终端, Dev -> 浏览器.
	wpClickRole(t, tt, ui.RoleTab, "终端")
	if got := d.Session(SessionMioMain).PaneTab; got != PaneTerminal {
		t.Fatalf("Mio pane = %q, want terminal", got)
	}
	if !d.SetDraft(SessionMioMain, "Mio 草稿") {
		t.Fatal("set Mio draft failed")
	}
	tt.Frame()

	wpClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("Bot tab landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if info := wpRole(t, tt, ui.RoleTab, "浏览器"); !info.Selected {
		t.Error("Bot should start with its default browser tool")
	}
	if !d.SetDraft(SessionBotMain, "Bot 草稿") {
		t.Fatal("set Bot draft failed")
	}
	wpClickRole(t, tt, ui.RoleTab, "文件")
	if a.Page() != 5 || d.SessionID != SessionBotMain || d.Session(SessionBotMain).PaneTab != PaneFiles {
		t.Fatalf("Bot 文件 switch: page=%d pane=%q", a.Page(), d.Session(SessionBotMain).PaneTab)
	}

	wpClickRole(t, tt, ui.RoleTab, "统筹")
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Fatalf("Coord tab landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if !d.SetDraft(SessionCoord, "Coord 草稿") {
		t.Fatal("set Coord draft failed")
	}
	wpClickRole(t, tt, ui.RoleTab, "终端")

	wpClickRole(t, tt, ui.RoleTab, "开发 · 侧栏重构")
	if a.Page() != 10 || d.SessionID != SessionDev {
		t.Fatalf("Dev tab landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if !d.SetDraft(SessionDev, "Dev 草稿") {
		t.Fatal("set Dev draft failed")
	}
	wpClickRole(t, tt, ui.RoleTab, "浏览器")

	// Review has no right pane and no tool tabs.
	wpClickRole(t, tt, ui.RoleTab, "独立审查 · #14")
	if a.Page() != 3 || d.SessionID != SessionReview {
		t.Fatalf("Review tab landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if wpHasRole(tt, ui.RoleTabList, "Bot 面板") || wpHasRole(tt, ui.RoleButton, "切换右侧面板") {
		t.Error("Review session should have no right pane or tools")
	}

	// Returning via tabs restores each session's own tool and draft.
	wpClickRole(t, tt, ui.RoleButton, "Mio")
	tt.ClickAt(testTabsHomeTab(t, tt).Bounds.Center())
	tt.Frame()
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("home landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText(wpMioSeed) || !tt.HasText("Memory: 186.4M") || !tt.HasText("Mio 草稿") {
		t.Errorf("Mio tool/draft not restored: %q", tt.Texts())
	}

	// Sidebar Bot row is a real user entry and must also keep Bot's 文件 tool.
	wpClickRole(t, tt, ui.RoleButton, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("sidebar Bot row landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if !wpRole(t, tt, ui.RoleTab, "文件").Selected || !tt.HasText("ui/tone/sidebar.css") || !tt.HasText("Bot 草稿") {
		t.Errorf("Bot tool/draft not restored via sidebar: %q", tt.Texts())
	}

	// Sidebar 统筹 row keeps Coord's 终端 tool.
	wpClickRole(t, tt, ui.RoleButton, "统筹")
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Fatalf("sidebar 统筹 row landed page=%d session=%q", a.Page(), d.SessionID)
	}
	if !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("prod-srv · zsh") || !tt.HasText("Coord 草稿") {
		t.Errorf("Coord tool/draft not restored via sidebar: %q", tt.Texts())
	}

	// General App.OpenSession/OpenSessionAt entries preserve the remembered
	// tool without sample defaults and reject unknown sessions.
	if !a.OpenSession(SessionCoord) {
		t.Fatal("OpenSession(coord) failed")
	}
	tt.Frame()
	if a.Page() != 2 || d.SessionID != SessionCoord || !wpRole(t, tt, ui.RoleTab, "终端").Selected {
		t.Errorf("OpenSession(coord) reset tool/page: page=%d session=%q", a.Page(), d.SessionID)
	}
	if !a.OpenSessionAt(SessionDev, 10) {
		t.Fatal("OpenSessionAt(dev,10) failed")
	}
	tt.Frame()
	if a.Page() != 10 || d.SessionID != SessionDev || !wpRole(t, tt, ui.RoleTab, "浏览器").Selected || !tt.HasText("Dev 草稿") {
		t.Errorf("OpenSessionAt(dev) reset tool/draft: page=%d session=%q", a.Page(), d.SessionID)
	}
	if a.OpenSession("missing") || a.OpenSessionAt(SessionDev, 9999) {
		t.Error("invalid session/page entry should fail")
	}

	// Single-page samples (-page via startAt, Ctrl+K/direct GoTo) restore the
	// design default tool while preserving drafts.
	a2 := NewApp()
	a2.startAt(9)
	tt2 := ui.NewTester(a2.View, 1440, 900)
	defer tt2.Close()
	d2 := a2.Demo()
	if a2.Page() != 9 || d2.SessionID != SessionBotMain {
		t.Fatalf("startAt(9): page=%d session=%q", a2.Page(), d2.SessionID)
	}
	if !wpRole(t, tt2, ui.RoleTab, "终端").Selected || !tt2.HasText("帮我重启一下服务，应该要输 sudo 密码。") {
		t.Errorf("startAt(9) sample not terminal page: %q", tt2.Texts())
	}
	// Switching away and back to Bot keeps the sample terminal tool.
	wpClickRole(t, tt2, ui.RoleButton, "Mio")
	tt2.ClickAt(testTabsHomeTab(t, tt2).Bounds.Center())
	tt2.Frame()
	wpClickRole(t, tt2, ui.RoleTab, "RoamBlocks 工程 Bot")
	if a2.Page() != 5 || !wpRole(t, tt2, ui.RoleTab, "终端").Selected || !tt2.HasText("prod-srv · zsh") {
		t.Errorf("Bot sample terminal tool not restored after session switch: page=%d", a2.Page())
	}
	// Page 17 sample chooses 历史 and its own empty-state panel.
	a2.GoTo(17)
	tt2.Frame()
	if !wpRole(t, tt2, ui.RoleTab, "历史").Selected || !tt2.HasText(p17EmptyTitle) {
		t.Errorf("GoTo(17) sample not history empty state: %q", tt2.Texts())
	}
}

// TestWorkspacePaneCtrlKBackAndBrowserOverlayFlow covers the 01 browser full
// preview, screenshot to the current session, session switching, browser/
// terminal cross-jumps, Esc, and Ctrl+K/Back preserving the remembered tool.
func TestWorkspacePaneCtrlKBackAndBrowserOverlayFlow(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)
	d := a.Demo()
	if !d.SetDraft(SessionMioMain, "Mio 浏览器草稿") || !d.SetDraft(SessionBotMain, "Bot 原草稿") {
		t.Fatal("set drafts failed")
	}
	tt.Frame()

	// Page 01 -> 浏览器 tool; main conversation stays on 01.
	wpClickRole(t, tt, ui.RoleTab, "浏览器")
	if a.Page() != 1 || d.SessionID != SessionMioMain || !tt.HasText(wpMioSeed) || !tt.HasText("Mio 浏览器草稿") {
		t.Fatalf("browser tool changed main chat: page=%d session=%q", a.Page(), d.SessionID)
	}
	if !tt.HasText("Mio Preview") || !wpRole(t, tt, ui.RoleTab, "浏览器").Selected {
		t.Errorf("browser panel not shown on page 01")
	}

	// Full-width preview dialog title, screenshot to the current (Mio) session.
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Fatalf("full preview dialog title missing; texts %q", tt.Texts())
	}
	mioBefore := len(d.Session(SessionMioMain).Messages)
	botBefore := len(d.Session(SessionBotMain).Messages)
	wpClick(t, tt, "截屏发给对话")
	if got := len(d.Session(SessionMioMain).Messages); got != mioBefore+2 {
		t.Errorf("screenshot messages on current session = %d, want %d", got, mioBefore+2)
	}
	if got := len(d.Session(SessionBotMain).Messages); got != botBefore {
		t.Errorf("screenshot leaked to bot session: %d -> %d", botBefore, got)
	}
	if got := d.Draft(SessionMioMain); got != "Mio 浏览器草稿" {
		t.Errorf("screenshot changed Mio draft: %q", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Mio Preview · 全宽预览") {
		t.Error("Esc did not close the full preview")
	}
	if a.Page() != 1 || d.SessionID != SessionMioMain || !tt.HasText("Mio 浏览器草稿") || !tt.HasText("本地模拟截屏") {
		t.Errorf("after full preview close: page=%d session=%q texts=%q", a.Page(), d.SessionID, tt.Texts())
	}

	// Switch to Bot and back: Bot gets its own target/draft, Mio keeps the
	// browser tool, draft and screenshot messages.
	wpClickRole(t, tt, ui.RoleTab, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || d.SessionID != SessionBotMain || !tt.HasText("Bot 原草稿") || tt.HasText("本地模拟截屏") {
		t.Errorf("Bot session inherited Mio screenshot/draft: page=%d texts=%q", a.Page(), tt.Texts())
	}
	if !wpRole(t, tt, ui.RoleTab, "浏览器").Selected {
		t.Error("Bot lost its own browser tool")
	}
	mioAfter := len(d.Session(SessionMioMain).Messages)
	if !d.SetDraft(SessionBotMain, "Bot 切工具后草稿") {
		t.Fatal("set Bot draft failed")
	}
	wpClickRole(t, tt, ui.RoleTab, "终端")
	if a.Page() != 5 || !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") {
		t.Errorf("Bot terminal tool switch failed: page=%d", a.Page())
	}
	if got := d.Draft(SessionBotMain); got != "Bot 切工具后草稿" {
		t.Errorf("Bot draft lost on tool switch: %q", got)
	}
	wpClickRole(t, tt, ui.RoleButton, "Mio")
	tt.ClickAt(testTabsHomeTab(t, tt).Bounds.Center())
	tt.Frame()
	if a.Page() != 1 || !wpRole(t, tt, ui.RoleTab, "浏览器").Selected || !tt.HasText("Mio 浏览器草稿") {
		t.Errorf("Mio browser tool/draft not restored: %q", tt.Texts())
	}
	if got := len(d.Session(SessionMioMain).Messages); got != mioAfter {
		t.Errorf("switching sessions changed Mio messages: %d -> %d", mioAfter, got)
	}

	// Full preview cross-jump browser -> terminal, overlay title, Esc.
	wpClick(t, tt, "全宽打开")
	wpClick(t, tt, "切至安全终端")
	if a.Page() != 1 || d.SessionID != SessionMioMain || tt.HasText("Mio Preview · 全宽预览") {
		t.Errorf("browser->terminal cross-jump changed main context: page=%d session=%q", a.Page(), d.SessionID)
	}
	if !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") || !tt.HasText(wpMioSeed) || !tt.HasText("Mio 浏览器草稿") {
		t.Errorf("browser->terminal did not switch pane in place: %q", tt.Texts())
	}
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "独立安全终端 · 本地演示"); !ok {
		t.Fatalf("terminal full dialog title missing; texts %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if tt.HasText("独立安全终端 · 本地演示") || a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Errorf("terminal full Ctrl+B left wrong state: page=%d texts=%q", a.Page(), tt.Texts())
	}
	if !wpRole(t, tt, ui.RoleTab, "浏览器").Selected || !tt.HasText("Mio Preview") {
		t.Errorf("terminal->browser Ctrl+B did not switch tool in place: %q", tt.Texts())
	}
	// Esc closes the terminal full overlay without switching tool/page.
	wpClickRole(t, tt, ui.RoleTab, "终端")
	wpClick(t, tt, "全宽打开")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("独立安全终端 · 本地演示") || !wpRole(t, tt, ui.RoleTab, "终端").Selected {
		t.Errorf("Esc did not close overlay only: %q", tt.Texts())
	}
	if a.Page() != 1 || !tt.HasText("Mio 浏览器草稿") {
		t.Errorf("Esc changed main page/draft: page=%d", a.Page())
	}

	// Ctrl+K opens in place over 01; Esc keeps the terminal tool and draft.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != 1 || !tt.Focused(p08SearchLabel) {
		t.Fatalf("Ctrl+K changed context: page=%d focused=%v", a.Page(), tt.Focused(p08SearchLabel))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.Page() != 1 || d.SessionID != SessionMioMain || !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Mio 浏览器草稿") {
		t.Errorf("leaving Ctrl+K reset tool/session/draft: page=%d session=%q texts=%q", a.Page(), d.SessionID, tt.Texts())
	}
	if !tt.HasText("Memory: 186.4M") {
		t.Errorf("terminal panel not restored after Ctrl+K: %q", tt.Texts())
	}

	// Ctrl+K page 05 is a explicit sample entry: page 5 Bot browser. Back
	// restores page 01 session Mio with its remembered terminal tool/draft.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("05")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.Page() != 5 || d.SessionID != SessionBotMain || !wpRole(t, tt, ui.RoleTab, "浏览器").Selected {
		t.Fatalf("Ctrl+K 05 sample: page=%d session=%q", a.Page(), d.SessionID)
	}
	if !tt.HasText("在右侧内置浏览器打开本地预览，顺便看看服务状态需不需要输密码。") {
		t.Errorf("page 05 sample marker missing: %q", tt.Texts())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("Back from 05: page=%d session=%q, want 1/mio", a.Page(), d.SessionID)
	}
	if !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") || !tt.HasText("Mio 浏览器草稿") {
		t.Errorf("Back reset page 01 remembered tool/draft: %q", tt.Texts())
	}
}

// TestWorkspacePaneNarrowSheetToolsOverlayAndScreenshot covers the 390×796
// shell: drawer entry follows the active tool, tool switching and browser /
// terminal cross-jumps happen inside the open sheet while keeping page,
// session, chat and draft, dialog title follows the tool, full overlays stack
// and Esc closes one layer at a time, and a screenshot goes to the current
// session.
func TestWorkspacePaneNarrowSheetToolsOverlayAndScreenshot(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 390, 796)
	defer tt.Close()
	defer wpCheckClean(t, tt)
	d := a.Demo()
	if !d.SetDraft(SessionMioMain, "窄窗独立草稿") || !d.SetDraft(SessionBotMain, "Bot 窄窗草稿") {
		t.Fatal("set drafts failed")
	}
	botBefore := len(d.Session(SessionBotMain).Messages)
	tt.Frame()

	// Drawer entry is 看板 initially; open the sheet.
	wpClick(t, tt, "打开导航菜单")
	if !tt.HasText("本页工具 · 看板") {
		t.Fatalf("drawer entry missing default board: %q", tt.Texts())
	}
	wpClick(t, tt, "本页工具 · 看板")
	if !shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("tools sheet state wrong: sheet=%v drawer=%v", shellStateFor(a).toolViewOpen.Peek(), a.DrawerOpen())
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 看板"); !ok {
		t.Errorf("sheet dialog title missing 看板: %q", tt.Texts())
	}
	if !tt.HasText("侧栏与看板去杂乱") {
		t.Errorf("board panel body missing: %q", tt.Texts())
	}

	// Switch to 终端 inside the sheet: no page/session change, sheet stays,
	// dialog title and body follow the tool.
	wpClick(t, tt, "终端")
	if a.Page() != 1 || d.SessionID != SessionMioMain || d.Session(SessionMioMain).PaneTab != PaneTerminal {
		t.Errorf("narrow tool switch changed context: page=%d session=%q pane=%q", a.Page(), d.SessionID, d.Session(SessionMioMain).PaneTab)
	}
	if !shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Errorf("narrow tool switch closed the sheet")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 终端"); !ok {
		t.Errorf("sheet dialog title did not follow 终端: %q", tt.Texts())
	}
	if !tt.HasText("Memory: 186.4M") || tt.HasText("侧栏与看板去杂乱") {
		t.Errorf("terminal panel did not replace board: %q", tt.Texts())
	}

	// Terminal full overlay stacks over the sheet; Esc closes overlay first,
	// then the sheet; draft and page stay.
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "独立安全终端 · 本地演示"); !ok {
		t.Fatalf("terminal full overlay title missing: %q", tt.Texts())
	}
	if !shellStateFor(a).toolViewOpen.Peek() || !p09StateOf(a).expanded.Peek() {
		t.Fatalf("overlay/sheet state wrong: overlay=%v sheet=%v", p09StateOf(a).expanded.Peek(), shellStateFor(a).toolViewOpen.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if p09StateOf(a).expanded.Peek() || !shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("first Esc should close only the overlay: overlay=%v sheet=%v", p09StateOf(a).expanded.Peek(), shellStateFor(a).toolViewOpen.Peek())
	}
	if !tt.Focused("全宽打开") {
		t.Errorf("focus did not return to 全宽打开 in sheet; focused=%q", wpFocusedName(tt))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Errorf("second Esc did not close the tools sheet")
	}
	if !tt.HasText("窄窗独立草稿") || !tt.HasText(wpMioSeed) || a.Page() != 1 {
		t.Errorf("main chat/draft not restored after closing sheet: page=%d texts=%q", a.Page(), tt.Texts())
	}

	// Reopened drawer entry follows the active terminal tool.
	wpClick(t, tt, "打开导航菜单")
	if !tt.HasText("本页工具 · 终端") {
		t.Errorf("drawer entry did not follow terminal: %q", tt.Texts())
	}
	wpClick(t, tt, "本页工具 · 终端")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 终端"); !ok {
		t.Errorf("reopened sheet dialog title missing 终端: %q", tt.Texts())
	}

	// Browser -> terminal cross-jump inside the sheet stays in the sheet.
	wpClick(t, tt, "浏览器")
	if !shellStateFor(a).toolViewOpen.Peek() || a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Errorf("sheet browser switch changed context")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 浏览器"); !ok {
		t.Errorf("sheet dialog title did not follow 浏览器: %q", tt.Texts())
	}
	if !tt.HasText("Mio Preview") {
		t.Errorf("browser panel not shown in sheet: %q", tt.Texts())
	}
	wpClick(t, tt, "切至安全终端")
	if a.Page() != 1 || d.SessionID != SessionMioMain || !shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("narrow browser->terminal left context: page=%d sheet=%v", a.Page(), shellStateFor(a).toolViewOpen.Peek())
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 终端"); !ok || !tt.HasText("Memory: 186.4M") {
		t.Errorf("narrow browser->terminal did not switch sheet body/title: %q", tt.Texts())
	}
	wpClick(t, tt, "切至内置浏览器 Ctrl+B")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 浏览器"); !ok || !tt.HasText("Mio Preview") {
		t.Errorf("narrow terminal->browser did not switch sheet body/title: %q", tt.Texts())
	}
	if d.Session(SessionMioMain).PaneTab != PaneBrowser {
		t.Errorf("narrow cross-jumps ended on wrong pane")
	}

	// Screenshot from the narrow sheet's browser full overlay targets Mio.
	wpClick(t, tt, "全宽打开")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Mio Preview · 全宽预览"); !ok {
		t.Fatalf("narrow browser full overlay title missing: %q", tt.Texts())
	}
	mioBefore := len(d.Session(SessionMioMain).Messages)
	wpClick(t, tt, "截屏发给对话")
	if got := len(d.Session(SessionMioMain).Messages); got != mioBefore+2 {
		t.Errorf("narrow screenshot messages = %d, want %d", got, mioBefore+2)
	}
	if got := len(d.Session(SessionBotMain).Messages); got != botBefore {
		t.Errorf("narrow screenshot leaked to Bot: %d -> %d", botBefore, got)
	}
	if got := d.Draft(SessionMioMain); got != "窄窗独立草稿" {
		t.Errorf("narrow screenshot changed draft: %q", got)
	}
	if got := d.Draft(SessionBotMain); got != "Bot 窄窗草稿" {
		t.Errorf("narrow screenshot changed Bot draft: %q", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Mio Preview · 全宽预览") || !shellStateFor(a).toolViewOpen.Peek() {
		t.Errorf("Esc should close overlay and keep sheet: overlay=%v sheet=%v", tt.HasText("Mio Preview · 全宽预览"), shellStateFor(a).toolViewOpen.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() {
		t.Error("Esc did not close the sheet after overlay")
	}
	if a.Page() != 1 || d.SessionID != SessionMioMain || !tt.HasText("本地模拟截屏") || !tt.HasText("窄窗独立草稿") {
		t.Errorf("narrow flow lost main page/draft/screenshot: %q", tt.Texts())
	}
}

func wpFocusedName(tt *ui.Tester) string {
	for _, n := range tt.AccessAll() {
		if n.Focused {
			return n.Name
		}
	}
	return ""
}

// TestWorkspacePaneFloatingPaneEsc keeps the remembered tool when Esc closes
// the floating right card at a mid-desktop width, and does not touch page 01.
func TestWorkspacePaneFloatingPaneEsc(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 900, 900)
	defer tt.Close()
	defer wpCheckClean(t, tt)
	d := a.Demo()
	if !d.SetDraft(SessionMioMain, "浮动右栏草稿") {
		t.Fatal("set draft failed")
	}
	tt.Frame()
	wpClickRole(t, tt, ui.RoleTab, "终端")
	if a.Page() != 1 || !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") {
		t.Fatalf("floating width tool switch failed: page=%d", a.Page())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(750 * time.Millisecond)
	if a.PanelOpen() {
		t.Fatal("Esc did not close the floating right card")
	}
	if a.Page() != 1 || !tt.HasText("浮动右栏草稿") || !tt.HasText(wpMioSeed) {
		t.Errorf("closing floating pane changed main page/draft: %q", tt.Texts())
	}
	wpClick(t, tt, "切换右侧面板")
	tt.Advance(750 * time.Millisecond)
	if !a.PanelOpen() || !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") {
		t.Errorf("reopened floating pane lost remembered tool: %q", tt.Texts())
	}
}

// TestWorkspacePaneStartAtOneExplicitSample checks that explicit -page 1 via
// startAt restores page 01's design sample (Mio + 看板) even when Demo was
// left on another session/tool (for example after a restored bot-main state).
// Ordinary persisted-workspace restore bypasses startAt and sets the page
// directly (#130).
func TestWorkspacePaneStartAtOneExplicitSample(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	if !d.OpenSession(SessionBotMain) || !d.SelectPane(PaneTerminal) {
		t.Fatal("simulate prior bot-main terminal state failed")
	}
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if a.Page() != 1 || d.SessionID != SessionMioMain || d.Session(SessionMioMain).PaneTab != PaneBoard {
		t.Fatalf("startAt(1) did not restore page 01 sample: page=%d session=%q pane=%q", a.Page(), d.SessionID, d.Session(SessionMioMain).PaneTab)
	}
	if !wpRole(t, tt, ui.RoleTab, "看板").Selected || !tt.HasText("侧栏与看板去杂乱") || !tt.HasText(wpMioSeed) {
		t.Errorf("startAt(1) sample not on Mio board: %q", tt.Texts())
	}
	wpCheckClean(t, tt)
}

// TestWorkspacePaneCapture127 writes the PR screenshot when MIO_CAPTURE_127
// names the output path. It renders the real 1440×900 shell after switching
// page 01's right pane to 终端; only synthetic demo data is drawn.
func TestWorkspacePaneCapture127(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_127")
	if out == "" {
		t.Skip("set MIO_CAPTURE_127=<path.png> to write the issue #127 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	d := a.Demo()
	if !d.SetDraft(SessionMioMain, "右栏切到终端，对话与草稿保留。") {
		t.Fatal("set draft failed")
	}
	tt.Frame()
	wpClickRole(t, tt, ui.RoleTab, "终端")
	if a.Page() != 1 || !wpRole(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") {
		t.Fatalf("capture scenario not on page 01 terminal: %q", tt.Texts())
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
