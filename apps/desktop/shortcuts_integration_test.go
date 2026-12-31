package main

// #147 与 #146 全局命令面板、外壳宽窄搜索入口、工具提示、全宽浮层和
// 本地演示存储的集成回归。全部使用隔离临时文件和合成数据。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutIntegrationSidebarSearchPaletteAndRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")

	a := NewApp()
	ws := attachWorkspaceStore(a, path)
	if ws == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	a.startAt(1)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	st := shortcutStoreFor(a)

	// 宽侧栏搜索提示读取实际 Windows 绑定，不再显示定稿里的 ⌘K。
	if !tt.HasText("Ctrl+K") || tt.HasText("⌘K") {
		t.Fatalf("wide sidebar palette hint not actual binding; texts %q", tt.Texts())
	}
	search, ok := tt.AccessByRole(ui.RoleButton, "搜索")
	if !ok || !strings.Contains(search.Description, "Ctrl+K") {
		t.Fatalf("wide search tooltip = %+v ok=%v, want Ctrl+K", search, ok)
	}
	foldTip, ok := tt.AccessByRole(ui.RoleButton, "收起侧栏")
	if !ok || !strings.Contains(foldTip.Description, "Ctrl+\\") {
		t.Fatalf("fold tooltip = %+v ok=%v, want Ctrl+\\\\", foldTip, ok)
	}

	// 命令面板空查询的常用操作显示实际绑定；没有绑定动作的终端命令不再显示假 ⌘\\。
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tt.Type("保留草稿")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	for _, want := range []string{"Ctrl+N", "页面", "Ctrl+B", "Ctrl+,"} {
		if !tt.HasExactText(want) {
			t.Errorf("palette missing actual binding %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("⌘N") || tt.HasExactText("⌘\\") || tt.HasExactText("⌘B") || tt.HasExactText("⌘,") {
		t.Errorf("palette still shows design ⌘ placeholders: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.Focused("消息") || !tt.HasText("保留草稿") {
		t.Fatalf("Esc cancel lost focus/draft: focused=%v texts=%q", tt.Focused("消息"), tt.Texts())
	}

	// 改绑命令面板后侧栏提示立即更新，旧键失效，新键打开并保留焦点草稿。
	customPalette := ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}
	if err := st.SetBinding(shortcutActionOpenPalette, customPalette); err != nil {
		t.Fatalf("rebind palette: %v", err)
	}
	tt.Frame()
	if tt.HasExactText("Ctrl+K") || !tt.HasText("Ctrl+Shift+K") {
		t.Fatalf("sidebar hint did not follow custom binding; texts %q", tt.Texts())
	}
	search, _ = tt.AccessByRole(ui.RoleButton, "搜索")
	if !strings.Contains(search.Description, "Ctrl+Shift+K") {
		t.Errorf("search tooltip after rebind = %+v, want Ctrl+Shift+K", search)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if tt.HasText("搜索会话、任务或命令") || !tt.Focused("消息") || !tt.HasText("保留草稿") {
		t.Fatalf("old Ctrl+K still opened palette or lost draft/focus: %q", tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if !tt.Focused(p08SearchLabel) {
		t.Fatalf("custom palette key did not focus command search; texts %q", tt.Texts())
	}
	// 面板打开时继续改绑常用命令和工具，结果行实时显示实际绑定。
	if err := st.SetBinding(shortcutActionNewBot, ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyN}); err != nil {
		t.Fatalf("rebind new-bot: %v", err)
	}
	if err := st.SetBinding(shortcutActionToggleBrowser, ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyB}); err != nil {
		t.Fatalf("rebind browser: %v", err)
	}
	if err := st.SetBinding(shortcutActionOpenSettings, ui.KeyShortcut{}); err != nil {
		t.Fatalf("unbind settings: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"Ctrl+Alt+N", "Ctrl+Alt+B", "未绑定"} {
		if !tt.HasExactText(want) {
			t.Errorf("palette did not update live to %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasExactText("Ctrl+N") || tt.HasExactText("Ctrl+B") || tt.HasExactText("Ctrl+,") {
		t.Errorf("palette kept stale bindings: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.Focused("消息") || !tt.HasText("保留草稿") {
		t.Fatal("cancelled custom palette lost focus or draft")
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush workspace: %v", err)
	}

	// 重启恢复后，提示、面板显示和行为都使用保存的绑定。
	a2 := NewApp()
	ws2 := attachWorkspaceStore(a2, path)
	if ws2 == nil {
		t.Fatal("attach reload returned nil")
	}
	a2.startAt(1)
	tt2 := testerFor(t, a2, 1440, 900)
	tt2.Frame()
	if !tt2.HasText("Ctrl+Shift+K") || tt2.HasText("⌘K") {
		t.Fatalf("restored sidebar hint not custom binding; texts %q", tt2.Texts())
	}
	tt2.Key(ui.Cmd, ui.KeyK)
	tt2.Frame()
	if tt2.HasText("搜索会话、任务或命令") {
		t.Error("restored app still opened palette with old Ctrl+K")
	}
	tt2.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt2.Frame()
	if !tt2.Focused(p08SearchLabel) {
		t.Fatalf("restored custom palette key did not open; texts %q", tt2.Texts())
	}
	for _, want := range []string{"Ctrl+Alt+N", "Ctrl+Alt+B", "未绑定"} {
		if !tt2.HasExactText(want) {
			t.Errorf("restored palette missing %q; texts %q", want, tt2.Texts())
		}
	}
	tt2.Key(0, ui.KeyEscape)
	tt2.Frame()

	// 窄窗抽屉的搜索入口显示并执行同一实际绑定。
	a3 := NewApp()
	ws3 := attachWorkspaceStore(a3, path)
	if ws3 == nil {
		t.Fatal("attach narrow reload returned nil")
	}
	a3.startAt(1)
	tt3 := testerFor(t, a3, 390, 480)
	tt3.Frame()
	if err := tt3.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	tt3.Frame()
	if !tt3.HasText("Ctrl+Shift+K") || tt3.HasText("⌘K") {
		t.Fatalf("narrow drawer search hint not actual binding; texts %q", tt3.Texts())
	}
	if err := tt3.Focus("搜索"); err != nil {
		t.Fatalf("focus narrow search row: %v", err)
	}
	tt3.Frame()
	drawerSearch, ok := tt3.AccessByRole(ui.RoleButton, "搜索")
	if !ok || !strings.Contains(drawerSearch.Description, "Ctrl+Shift+K") {
		t.Fatalf("narrow search tooltip = %+v ok=%v", drawerSearch, ok)
	}
	tt3.Key(ui.Cmd, ui.KeyK)
	tt3.Frame()
	if tt3.HasText("搜索会话、任务或命令") {
		t.Error("narrow drawer old Ctrl+K opened palette")
	}
	tt3.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt3.Frame()
	if !tt3.Focused(p08SearchLabel) || !a3.DrawerOpen() {
		t.Fatalf("narrow custom key did not open palette over drawer: focused=%v drawer=%v", tt3.Focused(p08SearchLabel), a3.DrawerOpen())
	}
	// 再次按当前绑定关闭面板并保留抽屉和焦点。
	tt3.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt3.Frame()
	if tt3.HasText("搜索会话、任务或命令") || !a3.DrawerOpen() {
		t.Fatalf("narrow custom toggle did not close palette only: drawer=%v texts=%q", a3.DrawerOpen(), tt3.Texts())
	}
	if !tt3.Focused("搜索") {
		t.Errorf("narrow palette cancel did not restore drawer search focus")
	}

	// 重置工作台恢复默认：提示和行为都回到 Ctrl+K。
	if err := a3.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	tt3.Frame()
	if !tt3.HasText("Ctrl+K") || tt3.HasText("Ctrl+Shift+K") {
		t.Fatalf("reset did not restore sidebar hint; texts %q", tt3.Texts())
	}
	drawerSearch, _ = tt3.AccessByRole(ui.RoleButton, "搜索")
	if !strings.Contains(drawerSearch.Description, "Ctrl+K") {
		t.Errorf("reset drawer tooltip = %+v, want Ctrl+K", drawerSearch)
	}
	tt3.Key(ui.Cmd, ui.KeyK)
	tt3.Frame()
	if !tt3.Focused(p08SearchLabel) {
		t.Fatal("Ctrl+K did not work after reset")
	}
	tt3.Key(0, ui.KeyEscape)
	tt3.Frame()
	checkViewClean(t, tt)
	checkViewClean(t, tt2)
	checkViewClean(t, tt3)
}

func TestShortcutIntegrationOverlaysFocusAndTooltips(t *testing.T) {
	// 第 09 页状态条与工具提示显示实际浏览器快捷键，改绑后行为和提示同步。
	a := NewApp()
	a.startAt(9)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	st := shortcutStoreFor(a)
	if !tt.HasText("切至内置浏览器 Ctrl+B") {
		t.Fatalf("page09 browser chip missing actual binding; texts %q", tt.Texts())
	}
	chip, ok := tt.AccessByRole(ui.RoleButton, "切至内置浏览器 Ctrl+B")
	if !ok || !strings.Contains(chip.Description, "Ctrl+B") {
		t.Fatalf("page09 browser tooltip = %+v ok=%v", chip, ok)
	}
	customBrowser := ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyB}
	if err := st.SetBinding(shortcutActionToggleBrowser, customBrowser); err != nil {
		t.Fatalf("rebind browser: %v", err)
	}
	tt.Frame()
	if tt.HasText("切至内置浏览器 Ctrl+B") || !tt.HasText("切至内置浏览器 Ctrl+Alt+B") {
		t.Fatalf("page09 chip did not update live; texts %q", tt.Texts())
	}
	chip, ok = tt.AccessByRole(ui.RoleButton, "切至内置浏览器 Ctrl+Alt+B")
	if !ok || !strings.Contains(chip.Description, "Ctrl+Alt+B") {
		t.Fatalf("page09 updated tooltip = %+v ok=%v", chip, ok)
	}
	if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneTerminal {
		t.Fatalf("page09 sample pane = %+v, want terminal", sess)
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneTerminal {
		t.Fatalf("old Ctrl+B still switched pane: %+v", sess)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyB)
	tt.Frame()
	if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneBrowser {
		t.Fatalf("custom browser shortcut did not switch pane: %+v", sess)
	}
	if a.Page() != 9 {
		t.Errorf("browser shortcut changed page to %d, want 9", a.Page())
	}

	// 全宽安全终端：浮层内按当前绑定先收起浮层、打开命令面板；改绑后旧键失效。
	b := NewApp()
	b.startAt(9)
	tb := testerFor(t, b, 1440, 900)
	tb.Frame()
	bs := shortcutStoreFor(b)
	if err := tb.Click("全宽打开"); err != nil {
		t.Fatalf("open terminal overlay: %v", err)
	}
	tb.Frame()
	if !p09StateOf(b).expanded.Peek() || !tb.Focused("安全终端输出") {
		t.Fatalf("terminal overlay not focused: expanded=%v focus=%q", p09StateOf(b).expanded.Peek(), p09FocusedAccessName(tb))
	}
	if err := bs.SetBinding(shortcutActionOpenPalette, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}); err != nil {
		t.Fatalf("rebind palette: %v", err)
	}
	tb.Frame()
	tb.Key(ui.Cmd, ui.KeyK)
	tb.Frame()
	if !p09StateOf(b).expanded.Peek() || tb.HasText("搜索会话、任务或命令") {
		t.Fatalf("old Ctrl+K leaked in terminal overlay: expanded=%v texts=%q", p09StateOf(b).expanded.Peek(), tb.Texts())
	}
	tb.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tb.Frame()
	if p09StateOf(b).expanded.Peek() || !tb.Focused(p08SearchLabel) {
		t.Fatalf("custom key did not close terminal overlay and open palette: expanded=%v focus=%q", p09StateOf(b).expanded.Peek(), p09FocusedAccessName(tb))
	}
	tb.Key(0, ui.KeyEscape)
	tb.Frame()
	if b.Page() != 9 || p09StateOf(b).expanded.Peek() || tb.HasText("搜索会话、任务或命令") {
		t.Fatalf("palette Esc state wrong: page=%d expanded=%v texts=%q", b.Page(), p09StateOf(b).expanded.Peek(), tb.Texts())
	}

	// 全宽浏览器预览同理：模态层按当前绑定收起并打开命令面板。
	c := NewApp()
	c.startAt(5)
	tc := testerFor(t, c, 1440, 900)
	tc.Frame()
	cs := shortcutStoreFor(c)
	if err := tc.Click("全宽打开"); err != nil {
		t.Fatalf("open browser overlay: %v", err)
	}
	tc.Frame()
	if !p05StateFor(c).full {
		t.Fatal("browser full preview did not open")
	}
	if err := cs.SetBinding(shortcutActionOpenPalette, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}); err != nil {
		t.Fatalf("rebind palette for preview: %v", err)
	}
	tc.Frame()
	tc.Key(ui.Cmd, ui.KeyK)
	tc.Frame()
	if !p05StateFor(c).full || tc.HasText("搜索会话、任务或命令") {
		t.Fatalf("old Ctrl+K leaked in browser overlay: full=%v texts=%q", p05StateFor(c).full, tc.Texts())
	}
	tc.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tc.Frame()
	if p05StateFor(c).full || !tc.Focused(p08SearchLabel) {
		t.Fatalf("custom key did not close browser overlay and open palette: full=%v focus=%q", p05StateFor(c).full, p09FocusedAccessName(tc))
	}
	tc.Key(0, ui.KeyEscape)
	tc.Frame()
	if c.Page() != 5 || p05StateFor(c).full || tc.HasText("搜索会话、任务或命令") {
		t.Fatalf("palette cancel over browser overlay wrong: page=%d full=%v", c.Page(), p05StateFor(c).full)
	}

	// 折叠工具提示显示实际绑定；文本输入和中文组词期间不误触。
	d := NewApp()
	d.startAt(1)
	td := testerFor(t, d, 1440, 900)
	td.Frame()
	ds := shortcutStoreFor(d)
	fold, ok := td.AccessByRole(ui.RoleButton, "收起侧栏")
	if !ok || !strings.Contains(fold.Description, "Ctrl+\\") {
		t.Fatalf("fold tooltip default = %+v ok=%v", fold, ok)
	}
	if err := ds.SetBinding(shortcutActionFoldSidebar, ui.KeyShortcut{Key: ui.KeyF9}); err != nil {
		t.Fatalf("rebind fold F9: %v", err)
	}
	td.Frame()
	fold, ok = td.AccessByRole(ui.RoleButton, "收起侧栏")
	if !ok || !strings.Contains(fold.Description, "F9") {
		t.Fatalf("fold tooltip after rebind = %+v ok=%v", fold, ok)
	}
	if err := td.Focus("消息"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	td.Compose("ni", 2)
	td.Key(0, ui.KeyF9)
	if d.SidebarFolded() {
		t.Error("fold shortcut fired during Chinese composition")
	}
	// 取消绑定后工具提示不再显示旧按键。
	if err := ds.SetBinding(shortcutActionFoldSidebar, ui.KeyShortcut{}); err != nil {
		t.Fatalf("unbind fold: %v", err)
	}
	td.Frame()
	fold, ok = td.AccessByRole(ui.RoleButton, "收起侧栏")
	if !ok || strings.Contains(fold.Description, "F9") || strings.Contains(fold.Description, "Ctrl+\\") {
		t.Fatalf("unbound fold tooltip still shows key: %+v ok=%v", fold, ok)
	}
	checkViewClean(t, tt)
	checkViewClean(t, tb)
	checkViewClean(t, tc)
	checkViewClean(t, td)
}

func TestShortcutIntegrationNewBotAndSettingsActions(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	st := shortcutStoreFor(a)

	// 新建项目 Bot 与进入设置的全局快捷键执行 #146 注册的命令，面板后缀同步。
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if a.Page() != 12 || !p12StateOf(a).creating.Peek() {
		t.Fatalf("Ctrl+N did not open new bot form: page=%d creating=%v", a.Page(), p12StateOf(a).creating.Peek())
	}
	b := NewApp()
	b.startAt(1)
	tb := testerFor(t, b, 1440, 900)
	tb.Frame()
	tb.Key(ui.Cmd, ui.KeyComma)
	tb.Frame()
	if b.Page() != 7 {
		t.Fatalf("Ctrl+, did not open settings page: page=%d", b.Page())
	}

	// 取消绑定后旧键失效，面板显示未绑定。
	if err := st.SetBinding(shortcutActionNewBot, ui.KeyShortcut{}); err != nil {
		t.Fatalf("unbind new-bot: %v", err)
	}
	a.startAt(1)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("unbound Ctrl+N still opened page %d", a.Page())
	}
	checkViewClean(t, tt)
	checkViewClean(t, tb)
}

// TestShortcutCapture147 writes the native issue-147 screenshot when
// MIO_CAPTURE_147 is set: 1440x900 workbench preferences page with the real
// shortcuts section text (no custom or synthetic private data).
func TestShortcutCapture147(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_147"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_147=<path.png> to write the issue 147 screenshot")
	}
	a := NewApp()
	a.startAt(prefsPage)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{
		"工作台偏好", "快捷键", "折叠或展开侧栏", "Ctrl+\\", "命令面板", "Ctrl+K",
		"切换内置浏览器", "Ctrl+B", "新建项目 Bot", "Ctrl+N", "进入设置", "Ctrl+,",
		"关闭浮层", "Esc", "恢复默认快捷键",
	} {
		if !tt.HasText(want) {
			t.Fatalf("capture state missing %q; texts %q", want, tt.Texts())
		}
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatalf("create capture dir: %v", err)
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
	checkViewClean(t, tt)
}
