package main

// #147 Windows 快捷键配置、冲突提示、设置区块与持久化回归。
// 全部使用本地模拟状态和隔离临时演示文件，不读写用户目录或真实会话。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func shortcutDefaultFold() ui.KeyShortcut {
	return ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}
}

func shortcutDefaultPalette() ui.KeyShortcut {
	return ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyK}
}

func shortcutDefaultBrowser() ui.KeyShortcut {
	return ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyB}
}

func TestShortcutRegistryConflictAndReset(t *testing.T) {
	a := NewApp()
	st := shortcutStoreFor(a)
	if st.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() {
		t.Fatalf("fold default = %v, want %v", st.bindingNow(shortcutActionFoldSidebar), shortcutDefaultFold())
	}
	if st.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() {
		t.Fatalf("palette default = %v, want %v", st.bindingNow(shortcutActionOpenPalette), shortcutDefaultPalette())
	}
	if st.bindingNow(shortcutActionToggleBrowser) != shortcutDefaultBrowser() {
		t.Fatalf("browser default = %v, want %v", st.bindingNow(shortcutActionToggleBrowser), shortcutDefaultBrowser())
	}
	if got := st.BindingTextNow(shortcutActionFoldSidebar); got != "Ctrl+\\" {
		t.Errorf("fold label = %q, want Ctrl+\\", got)
	}
	if got := st.BindingTextNow(shortcutActionCloseOverlay); got != "Esc" {
		t.Errorf("close label = %q, want Esc", got)
	}
	if st.bindingNow(shortcutActionNewBot) != (ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyN}) {
		t.Errorf("new-bot default = %v", st.bindingNow(shortcutActionNewBot))
	}
	if st.bindingNow(shortcutActionOpenSettings) != (ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyComma}) {
		t.Errorf("settings default = %v", st.bindingNow(shortcutActionOpenSettings))
	}

	// 修改为冲突绑定被拒绝并指出占用动作，现有绑定保持。
	err := st.SetBinding(shortcutActionOpenPalette, shortcutDefaultFold())
	if err == nil || !strings.Contains(err.Error(), "折叠或展开侧栏") {
		t.Fatalf("conflict error = %v, want 折叠或展开侧栏", err)
	}
	if st.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() || st.IsCustom(shortcutActionOpenPalette) {
		t.Fatal("conflicting binding changed state")
	}

	custom := ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}
	if err := st.SetBinding(shortcutActionOpenPalette, custom); err != nil {
		t.Fatalf("set custom palette: %v", err)
	}
	if st.bindingNow(shortcutActionOpenPalette) != custom || !st.IsCustom(shortcutActionOpenPalette) || !st.HasCustom() {
		t.Fatalf("custom palette not applied: %v custom=%v", st.bindingNow(shortcutActionOpenPalette), st.IsCustom(shortcutActionOpenPalette))
	}
	if err := st.SetBinding(shortcutActionFoldSidebar, custom); err == nil || !strings.Contains(err.Error(), "命令面板") {
		t.Fatalf("changed binding conflict = %v, want 命令面板", err)
	}

	// 取消绑定后其他动作可以使用原键；零值显示为未绑定。
	if err := st.SetBinding(shortcutActionToggleBrowser, ui.KeyShortcut{}); err != nil {
		t.Fatalf("unbind browser: %v", err)
	}
	if !st.bindingNow(shortcutActionToggleBrowser).IsZero() || st.BindingTextNow(shortcutActionToggleBrowser) != "未绑定" {
		t.Fatalf("browser unbound state = %v / %q", st.bindingNow(shortcutActionToggleBrowser), st.BindingTextNow(shortcutActionToggleBrowser))
	}
	if err := st.SetBinding(shortcutActionFoldSidebar, shortcutDefaultBrowser()); err != nil {
		t.Fatalf("reuse freed browser key: %v", err)
	}

	// 不可录制组合、固定动作和未知动作被拒绝。
	for name, tc := range map[string]struct {
		id string
		k  ui.KeyShortcut
	}{
		"plain letter": {shortcutActionFoldSidebar, ui.KeyShortcut{Key: ui.KeyK}},
		"shift only":   {shortcutActionFoldSidebar, ui.KeyShortcut{Mods: ui.Shift, Key: ui.KeyK}},
		"fixed close":  {shortcutActionCloseOverlay, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyEscape}},
		"unknown":      {"missing-action", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyL}},
	} {
		if err := st.SetBinding(tc.id, tc.k); err == nil {
			t.Errorf("%s: SetBinding succeeded, want error", name)
		}
	}

	// 恢复默认同时恢复全部动作并清除自定义状态。
	if !st.ResetDefaults() {
		t.Fatal("ResetDefaults reported no change")
	}
	if st.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() ||
		st.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() ||
		st.bindingNow(shortcutActionToggleBrowser) != shortcutDefaultBrowser() ||
		st.HasCustom() {
		t.Fatal("ResetDefaults did not restore defaults")
	}
	if st.ResetDefaults() {
		t.Error("ResetDefaults reported a change with defaults in place")
	}
}

func TestShortcutPersistenceReloadAndWorkspaceReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")

	a := NewApp()
	ws := attachWorkspaceStore(a, path)
	if ws == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	st := shortcutStoreFor(a)
	customFold := ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyF}
	customPalette := ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyP}
	if err := st.SetBinding(shortcutActionFoldSidebar, customFold); err != nil {
		t.Fatalf("set fold: %v", err)
	}
	if err := st.SetBinding(shortcutActionOpenPalette, customPalette); err != nil {
		t.Fatalf("set palette: %v", err)
	}
	if err := st.SetBinding(shortcutActionToggleBrowser, ui.KeyShortcut{}); err != nil {
		t.Fatalf("unbind browser: %v", err)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush workspace: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace: %v", err)
	}
	var doc workspaceDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("workspace not valid JSON: %v", err)
	}
	rawExt, ok := doc.Extensions["shortcuts"]
	if !ok || len(rawExt) == 0 {
		t.Fatalf("workspace missing shortcuts extension: %v", doc.Extensions)
	}
	var savedSnap shortcutSnapshot
	if err := json.Unmarshal(rawExt, &savedSnap); err != nil {
		t.Fatalf("shortcuts extension invalid: %v (%s)", err, rawExt)
	}
	if savedSnap.Version != shortcutSchemaVersion ||
		savedSnap.Bindings[shortcutActionFoldSidebar] != customFold.Accelerator() ||
		savedSnap.Bindings[shortcutActionOpenPalette] != customPalette.Accelerator() {
		t.Errorf("shortcuts extension unexpected: %+v", savedSnap)
	}
	if v, ok := savedSnap.Bindings[shortcutActionToggleBrowser]; !ok || v != "" {
		t.Errorf("unbound browser binding not persisted as empty: %v ok=%v", v, ok)
	}
	if strings.Contains(strings.ToLower(string(rawExt)), "password") || strings.Contains(string(rawExt), "终端输入") {
		t.Errorf("shortcuts extension should hold only local bindings: %s", rawExt)
	}

	// 重启：同路径新 App 恢复用户修改与取消绑定。
	a2 := NewApp()
	ws2 := attachWorkspaceStore(a2, path)
	if ws2 == nil {
		t.Fatal("attachWorkspaceStore reload returned nil")
	}
	st2 := shortcutStoreFor(a2)
	if got := st2.bindingNow(shortcutActionFoldSidebar); got != customFold {
		t.Errorf("restored fold = %v, want %v", got, customFold)
	}
	if got := st2.bindingNow(shortcutActionOpenPalette); got != customPalette {
		t.Errorf("restored palette = %v, want %v", got, customPalette)
	}
	if got := st2.bindingNow(shortcutActionToggleBrowser); !got.IsZero() {
		t.Errorf("restored browser = %v, want unbound", got)
	}
	if !st2.IsCustom(shortcutActionFoldSidebar) || !st2.HasCustom() {
		t.Error("restored overrides not marked custom")
	}

	// 工作台安全重置调用扩展 Reset 回到默认，存储对象保留可继续修改。
	if err := a2.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if st2.HasCustom() || st2.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() ||
		st2.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() ||
		st2.bindingNow(shortcutActionToggleBrowser) != shortcutDefaultBrowser() {
		t.Fatalf("workspace reset did not restore shortcut defaults")
	}
	if got := a2.locals[shortcutLocalKey]; got != st2 {
		t.Fatal("shortcuts.store was not preserved across workspace reset")
	}
	if err := st2.SetBinding(shortcutActionOpenPalette, customPalette); err != nil {
		t.Fatalf("set after reset: %v", err)
	}
	if err := ws2.Flush(); err != nil {
		t.Fatalf("flush after reset: %v", err)
	}
	status := ws2.Status()
	if status.ReadOnly || strings.TrimSpace(status.LastError) != "" {
		t.Fatalf("store unhealthy after reset: %+v", status)
	}
}

func TestShortcutRestoreIgnoresConflictingBindings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")
	a := NewApp()
	ws := attachWorkspaceStore(a, path)
	if ws == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	_ = shortcutStoreFor(a)
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc workspaceDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	bad, err := json.Marshal(shortcutSnapshot{
		Version: shortcutSchemaVersion,
		Bindings: map[string]string{
			shortcutActionFoldSidebar:  "Ctrl+K", // 与命令面板默认绑定冲突
			shortcutActionOpenPalette:  "Ctrl+J",
			shortcutActionCloseOverlay: "Ctrl+Escape",
			"unknown":                  "Ctrl+U",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Extensions == nil {
		doc.Extensions = map[string]json.RawMessage{}
	}
	doc.Extensions["shortcuts"] = bad
	updated, err := json.Marshal(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, updated, 0o600); err != nil {
		t.Fatal(err)
	}

	a2 := NewApp()
	ws2 := attachWorkspaceStore(a2, path)
	if ws2 == nil {
		t.Fatal("attach reload returned nil")
	}
	st := shortcutStoreFor(a2)
	if ws2.Status().ReadOnly {
		t.Fatalf("conflicting overrides turned workspace read-only: %+v", ws2.Status())
	}
	if st.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() {
		t.Errorf("conflicting fold override was applied: %v", st.bindingNow(shortcutActionFoldSidebar))
	}
	if want := (ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyJ}); st.bindingNow(shortcutActionOpenPalette) != want {
		t.Errorf("valid palette override = %v, want %v", st.bindingNow(shortcutActionOpenPalette), want)
	}
	if st.bindingNow(shortcutActionCloseOverlay) != (ui.KeyShortcut{Key: ui.KeyEscape}) {
		t.Errorf("fixed close override changed: %v", st.bindingNow(shortcutActionCloseOverlay))
	}
	notes := strings.Join(st.ConflictNotes(), "\n")
	if !strings.Contains(notes, "命令面板") || !strings.Contains(notes, "关闭浮层") {
		t.Errorf("conflict notes missing: %q", notes)
	}

	// 坏版本或不可解析绑定返回错误，由 #130 转入只读诊断而不是悄悄覆盖。
	badStore := newShortcutStore(nil)
	if err := badStore.restore(json.RawMessage(`{"version":9}`)); err == nil {
		t.Error("future shortcut version accepted")
	}
	if err := badStore.restore(json.RawMessage(`{"version":1,"bindings":{"open-palette":"NotAKey"}}`)); err == nil {
		t.Error("invalid shortcut binding accepted")
	}
	if err := badStore.restore(json.RawMessage(`{"version":1,"bindings":{"open-palette":"K"}}`)); err == nil {
		t.Error("plain typing key accepted from saved settings")
	}
}

func TestShortcutSettingsUIDefaultsEditConflictCancelAndReset(t *testing.T) {
	a := NewApp()
	st := shortcutStoreFor(a)
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1100, 900)
	tt.Frame()

	for _, want := range []string{
		"快捷键", "折叠或展开侧栏", "Ctrl+\\", "命令面板", "Ctrl+K",
		"切换内置浏览器", "Ctrl+B", "新建项目 Bot", "Ctrl+N", "进入设置", "Ctrl+,",
		"关闭浮层", "Esc", "固定", "恢复默认快捷键",
	} {
		if !tt.HasText(want) {
			t.Errorf("shortcuts section missing %q; texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)

	// 录制新快捷键前先验证冲突提示：折叠侧栏试图使用命令面板的 Ctrl+K。
	if err := tt.Click("折叠或展开侧栏 快捷键"); err != nil {
		t.Fatalf("click fold recorder: %v", err)
	}
	tt.Frame()
	if !tt.CapturingKeys() {
		t.Fatal("clicking recorder did not start capturing keys")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !tt.HasText("与「命令面板」冲突") {
		t.Fatalf("conflict message missing; texts %q", tt.Texts())
	}
	if tt.HasText("搜索会话、任务或命令") || a.Page() != prefsPage {
		t.Fatalf("recorder leaked Ctrl+K to the command palette: page=%d texts=%q", a.Page(), tt.Texts())
	}
	if !tt.CapturingKeys() || st.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() {
		t.Fatalf("conflicting recording changed state: capturing=%v binding=%v", tt.CapturingKeys(), st.bindingNow(shortcutActionFoldSidebar))
	}
	// Esc 取消录制，焦点和原绑定保留。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.CapturingKeys() || !tt.Focused("折叠或展开侧栏 快捷键") || st.bindingNow(shortcutActionFoldSidebar) != shortcutDefaultFold() {
		t.Fatalf("Esc cancel: capturing=%v focused=%v binding=%v", tt.CapturingKeys(), tt.Focused("折叠或展开侧栏 快捷键"), st.bindingNow(shortcutActionFoldSidebar))
	}

	// 修改命令面板为 Ctrl+Shift+K，界面显示新绑定和结果提示。
	if err := tt.Click("命令面板 快捷键"); err != nil {
		t.Fatalf("click palette recorder: %v", err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	wantPalette := ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}
	if st.bindingNow(shortcutActionOpenPalette) != wantPalette {
		t.Fatalf("palette after record = %v, want %v", st.bindingNow(shortcutActionOpenPalette), wantPalette)
	}
	for _, want := range []string{"Ctrl+Shift+K", "已更新「命令面板」为 Ctrl+Shift+K。", "自定义"} {
		if !tt.HasText(want) {
			t.Errorf("after palette edit missing %q; texts %q", want, tt.Texts())
		}
	}

	// 再用折叠侧栏录制刚被占用的 Ctrl+Shift+K 仍提示冲突。
	if err := tt.Click("折叠或展开侧栏 快捷键"); err != nil {
		t.Fatalf("click fold recorder again: %v", err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if !tt.HasText("与「命令面板」冲突") {
		t.Errorf("changed-binding conflict missing; texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)

	// Backspace 清除绑定显示未绑定。
	if err := tt.Click("切换内置浏览器 快捷键"); err != nil {
		t.Fatalf("click browser recorder: %v", err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !st.bindingNow(shortcutActionToggleBrowser).IsZero() || !tt.HasText("未绑定") {
		t.Fatalf("browser clear failed: binding=%v texts=%q", st.bindingNow(shortcutActionToggleBrowser), tt.Texts())
	}
	if !tt.HasText("已清除「切换内置浏览器」的绑定。") {
		t.Errorf("clear notice missing; texts %q", tt.Texts())
	}

	// 恢复默认按钮一次还原所有修改。
	if err := tt.Click("恢复默认快捷键"); err != nil {
		t.Fatalf("click reset defaults: %v", err)
	}
	tt.Frame()
	if st.HasCustom() ||
		st.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() ||
		st.bindingNow(shortcutActionToggleBrowser) != shortcutDefaultBrowser() {
		t.Fatalf("reset button did not restore defaults")
	}
	if !tt.HasText("已恢复默认快捷键。") || !tt.HasText("Ctrl+\\") || !tt.HasText("Ctrl+K") || !tt.HasText("Ctrl+B") {
		t.Errorf("reset defaults UI missing; texts %q", tt.Texts())
	}
	if countText(tt.Texts(), "自定义") != 0 {
		t.Errorf("custom tags remain after reset: %q", tt.Texts())
	}
	checkViewClean(t, tt)
}

func TestShortcutDispatchTextIMEAndModal(t *testing.T) {
	a := NewApp()
	st := shortcutStoreFor(a)
	var foldFired, paletteFired int
	draft := ui.NewSignal("")
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Gap(8), s.Padding(12),
		)).Children(func() {
			ui.TextInput(draft).Label("草稿")
			ui.Button("其他位置")
			ui.Button("打开弹层")
		})
		shortcutBind(a, shortcutActionFoldSidebar, func() { foldFired++ })
		shortcutBind(a, shortcutActionOpenPalette, func() { paletteFired++ })
	}, 400, 300)
	defer tt.Close()

	if err := tt.Focus("草稿"); err != nil {
		t.Fatal(err)
	}
	// 文本输入聚焦时折叠快捷键不触发（输入与中文组词优先），命令面板仍可用。
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if foldFired != 0 {
		t.Fatalf("fold fired while typing: %d", foldFired)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if paletteFired != 1 {
		t.Fatalf("palette shortcut in input = %d, want 1", paletteFired)
	}
	if err := tt.Focus("其他位置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if foldFired != 1 {
		t.Fatalf("fold shortcut outside text = %d, want 1", foldFired)
	}

	// 改绑 F9 后旧绑定失效，新绑定生效；文本输入与组词期间即使 F9 也不误触。
	if err := st.SetBinding(shortcutActionFoldSidebar, ui.KeyShortcut{Key: ui.KeyF9}); err != nil {
		t.Fatalf("set F9: %v", err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if foldFired != 1 {
		t.Fatalf("old binding still fired after rebind: %d", foldFired)
	}
	if err := tt.Focus("草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF9)
	if foldFired != 1 {
		t.Fatalf("F9 fired while text focused: %d", foldFired)
	}
	// 中文组词（有 marked text）期间无修饰键被输入法截获，不触发快捷键。
	tt.Compose("ni", 2)
	tt.Key(0, ui.KeyF9)
	if foldFired != 1 {
		t.Fatalf("F9 fired while composing Chinese: %d", foldFired)
	}

	// 取消绑定后快捷键不再触发，恢复默认后重新生效。
	if err := st.SetBinding(shortcutActionOpenPalette, ui.KeyShortcut{}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("其他位置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if paletteFired != 1 {
		t.Fatalf("unbound palette still fired: %d", paletteFired)
	}
	if err := st.SetBinding(shortcutActionOpenPalette, shortcutDefaultPalette()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	if paletteFired != 2 {
		t.Fatalf("restored palette = %d, want 2", paletteFired)
	}
}

func TestShortcutModalFocusDoesNotLeakToWindowShortcut(t *testing.T) {
	a := NewApp()
	st := shortcutStoreFor(a)
	var paletteFired, foldFired int
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Gap(8), s.Padding(12),
		)).Children(func() {
			ui.Button("打开弹层").OnClick(func() { open.Set(true) })
			ui.Button("其他位置")
		})
		shortcutBind(a, shortcutActionOpenPalette, func() { paletteFired++ })
		shortcutBind(a, shortcutActionFoldSidebar, func() { foldFired++ })
		ui.Show(open.Get, func() {
			ui.Overlay(func() {
				ui.Column().Style(s.Of(
					s.Position(s.Absolute), s.Left(40), s.Top(40),
					s.Background(s.Palette.Surface), s.Padding(12),
				)).Modal().OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).Children(func() {
					ui.Text("弹层内容")
					ui.Button("确认").OnClick(func() { open.Set(false) })
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("打开弹层"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("弹层内容") {
		t.Fatal("modal did not open")
	}
	// 弹窗打开时窗口快捷键让位于弹层，不穿透触发。
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if paletteFired != 0 || foldFired != 0 {
		t.Fatalf("modal leaked to window shortcuts: palette=%d fold=%d", paletteFired, foldFired)
	}
	// Esc 由弹层优先处理并关闭，焦点回到打开前按钮。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open.Peek() || tt.HasText("弹层内容") {
		t.Fatal("Escape did not close modal")
	}
	if paletteFired != 0 || foldFired != 0 {
		t.Fatalf("Escape leaked to window shortcuts: palette=%d fold=%d", paletteFired, foldFired)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if paletteFired != 1 {
		t.Fatalf("palette after modal closed = %d, want 1", paletteFired)
	}
	// 固定 Esc 不参与可录制修改。
	if err := st.SetBinding(shortcutActionCloseOverlay, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyEscape}); err == nil {
		t.Error("fixed close shortcut accepted a custom binding")
	}
}

func TestShortcutResetWithOwnerMenuKeepsStoreRegistration(t *testing.T) {
	dir := t.TempDir()
	a, ws := ownerWorkspaceApp(t, filepath.Join(dir, "desktop-demo.json"))
	st := shortcutStoreFor(a)
	custom := ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}
	if err := st.SetBinding(shortcutActionOpenPalette, custom); err != nil {
		t.Fatalf("set palette: %v", err)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush before reset: %v", err)
	}

	a.startAt(ownerPage)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	ownerClickScrolled(t, tt, "重置演示数据", 1440, 900)
	if err := tt.Click("确认重置"); err != nil {
		t.Fatalf("confirm reset: %v", err)
	}
	tt.Frame()
	if st.HasCustom() || st.bindingNow(shortcutActionOpenPalette) != shortcutDefaultPalette() {
		t.Fatalf("owner reset did not reset shortcuts: custom=%v binding=%v", st.HasCustom(), st.bindingNow(shortcutActionOpenPalette))
	}
	if got := a.locals[shortcutLocalKey]; got != st {
		t.Fatal("shortcuts.store removed by #137 reset cleanup; duplicate registration risk")
	}
	if ws.Status().ReadOnly || strings.TrimSpace(ws.Status().LastError) != "" {
		t.Fatalf("workspace unhealthy after owner reset: %+v", ws.Status())
	}

	// 重置后再次从设置页修改不触发重复扩展注册 panic，并能重新保存。
	if err := tt.Click("打开工作台偏好"); err != nil {
		// 重置提示固定在顶部，必要时滚动到偏好入口。
		ownerClickScrolled(t, tt, "打开工作台偏好", 1440, 900)
	}
	tt.Frame()
	if a.Page() != prefsPage {
		t.Fatalf("page after 打开工作台偏好 = %d, want %d", a.Page(), prefsPage)
	}
	if err := tt.Click("命令面板 快捷键"); err != nil {
		t.Fatalf("click palette recorder after reset: %v", err)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyK)
	tt.Frame()
	want := ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyK}
	if st.bindingNow(shortcutActionOpenPalette) != want {
		t.Fatalf("binding after post-reset edit = %v, want %v", st.bindingNow(shortcutActionOpenPalette), want)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush after post-reset edit: %v", err)
	}
	checkViewClean(t, tt)
}
