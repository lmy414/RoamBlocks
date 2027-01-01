package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Use the real routing, preference files and MyGo input dispatch. Business
// calls use a synthetic in-process transport, not a running user service.
func newLivePrefsTestApp(t *testing.T, dir string, width, height float32) (*App, *ui.Tester, func()) {
	t.Helper()
	// Use the same launcher directory lookup as an ordinary Windows startup.
	t.Setenv("MIO_PORT", "1")
	t.Setenv("MIO_TOKEN", "test-"+string(bytes.Repeat([]byte{'x'}, 32)))
	t.Setenv("MIO_CLIENT_DIR", dir)
	t.Setenv("MIO_DESKTOP_PREFS", filepath.Join(dir, "desktop-prefs.json"))
	cfg, live, err := liveModeEnv()
	if err != nil || !live || cfg.ClientDir != dir {
		t.Fatalf("isolated live configuration: live=%v error=%v", live, err)
	}
	a := NewApp()
	if err := attachClientAppearance(a, cfg.ClientDir); err != nil {
		t.Fatal(err)
	}
	lc := attachLiveClient(a, newFakeProjectsTransport(), cfg.ClientDir)
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, width, height)
	closeApp := func() { _ = lc.Close(); tt.Close() }
	tt.Frame()
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		return liveProjectsStateOf(a, lc).isLoaded()
	}, "preferences fixture project catalog")
	tt.Frame()
	return a, tt, closeApp
}

func TestLivePreferencesNativeRecordDispatchAndRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, shortcutClientFile)
	demoPath := filepath.Join(dir, WorkspaceFileName)
	seed := []byte("演示存档隔离检查")
	if err := os.WriteFile(demoPath, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIO_DEMO_PATH", demoPath)

	a, tt, closeApp := newLivePrefsTestApp(t, dir, 1440, 900)
	defer func() { closeApp() }()
	navClick(t, tt, "设置")
	if a.Page() != prefsPage || !tt.HasText("快捷键") {
		t.Fatal("设置没有直接打开真实外观与快捷键")
	}
	navClick(t, tt, "外观与快捷键")
	for _, label := range []string{"演示数据", "当前主题", "外观与显示偏好设置。", "自定义"} {
		if tt.HasExactText(label) {
			t.Errorf("显示了额外内容 %q", label)
		}
	}
	prefsTestChoose(t, tt, "主题模式", "深色", 1440, 900)
	prefsTestChoose(t, tt, "字号", "大 · 112%", 1440, 900)
	prefsTestChoose(t, tt, "动效", "减弱动效", 1440, 900)
	prefsTestChoose(t, tt, "界面缩放", "110%", 1440, 900)

	navClick(t, tt, "进入设置 快捷键")
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if !tt.CapturingKeys() || !tt.HasExactText("与「新建项目 Bot」冲突") || a.Page() != prefsPage {
		t.Fatal("录制冲突未在原行拦截，或按键穿透设置")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("冲突不应写入文件: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.CapturingKeys() || !tt.Focused("进入设置 快捷键") || tt.HasExactText("与「新建项目 Bot」冲突") {
		t.Fatal("Esc 没有取消录制、清除提示并保留焦点")
	}
	navClick(t, tt, "进入设置 快捷键")
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	navClick(t, tt, "新建项目 Bot 快捷键")
	tt.Key(ui.Cmd, ui.KeyComma) // reuse the settings action's released default
	tt.Frame()
	navClick(t, tt, "切换内置浏览器 快捷键")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !tt.HasExactText("未绑定") {
		t.Fatal("清除快捷键后未显示未绑定")
	}

	assertDispatch := func(a *App, tt *ui.Tester) {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyN)
		tt.Frame()
		if a.Page() != 1 {
			t.Fatal("新建项目的旧绑定仍然触发")
		}
		tt.Key(0, ui.KeyF8)
		tt.Frame()
		if a.Page() != prefsPage || !tt.HasText("快捷键") {
			t.Fatal("自定义按键没有打开真实设置")
		}
		navClick(t, tt, "返回工作台")
		tt.Key(ui.Cmd, ui.KeyComma)
		tt.Frame()
		if a.Page() != 12 || !tt.HasExactText("项目名称") {
			t.Fatal("复用的按键没有打开真实项目创建表单")
		}
		navClick(t, tt, "返回工作台")
		if a.Page() != 1 || liveFor(a).SessionID() != liveDefaultSession {
			t.Fatal("返回时没有保留原会话")
		}
	}
	navClick(t, tt, "返回工作台")
	assertDispatch(a, tt)
	checkViewClean(t, tt)
	closeApp()
	closeApp = func() {}

	b, uu, closeRestart := newLivePrefsTestApp(t, dir, 1440, 900)
	defer closeRestart()
	if p := appearanceFor(b).Settings(); p.Theme != appearanceThemeDark || p.FontPercent != 112 || p.ZoomPercent != 110 || p.Motion != appearanceMotionReduced {
		t.Fatalf("外观偏好没有恢复: %+v", p)
	}
	if st := shortcutStoreFor(b); !st.Binding(shortcutActionToggleBrowser).IsZero() || len(st.ConflictNotes()) != 0 {
		t.Fatal("重启后取消绑定未恢复，或合法复用的按键被当成冲突")
	}
	assertDispatch(b, uu)
	uu.Key(0, ui.KeyF8)
	uu.Frame()
	ownerClickScrolled(t, uu, "恢复默认快捷键", 1440, 900)
	if shortcutStoreFor(b).HasCustom() || appearanceFor(b).FontPercent() != 112 {
		t.Fatal("恢复默认未重置快捷键，或误改了外观")
	}
	navClick(t, uu, "返回工作台")
	uu.Key(0, ui.KeyF8)
	uu.Frame()
	if b.Page() != 1 {
		t.Fatal("恢复默认后自定义按键仍生效")
	}
	uu.Key(ui.Cmd, ui.KeyComma)
	uu.Frame()
	if b.Page() != prefsPage {
		t.Fatal("恢复默认后 Ctrl+, 没有打开设置")
	}
	if st := newClientShortcutStore(dir); st.HasCustom() || st.loadErr != nil {
		t.Fatal("恢复默认未持久化")
	}
	if got, err := os.ReadFile(demoPath); err != nil || !bytes.Equal(got, seed) {
		t.Fatal("真实偏好写入了演示存档")
	}
	checkViewClean(t, uu)
}

func TestLivePreferencesReturnSyncsDraftWithoutRemountWrites(t *testing.T) {
	a, tt, closeApp := newLivePrefsTestApp(t, t.TempDir(), 1440, 900)
	defer closeApp()
	lc := liveFor(a)
	assertDraft := func(text string) {
		t.Helper()
		field, ok := tt.AccessByRole(ui.RoleTextField, "消息")
		if !ok || field.Value != text || lc.Snapshot().DraftText != text || lc.SessionID() != liveDefaultSession {
			t.Fatalf("原会话编辑框和草稿未同步：编辑框 %q，草稿 %q", field.Value, lc.Snapshot().DraftText)
		}
	}
	navClick(t, tt, "消息")
	tt.Type("未发送的")
	tt.Type("草稿")
	assertDraft("未发送的草稿")
	navClick(t, tt, "设置")
	prefsTestChoose(t, tt, "主题模式", "深色", 1440, 900)
	navClick(t, tt, "返回工作台")
	assertDraft("未发送的草稿")

	// The chat watcher no longer exists while settings is open. When it
	// mounts again, it must apply the latest client snapshot on its first run.
	navClick(t, tt, "设置")
	lc.UpdateDraftText("回到会话时的草稿")
	navClick(t, tt, "返回工作台")
	assertDraft("回到会话时的草稿")
	navClick(t, tt, "消息")
	tt.Key(0, ui.KeyEnd)
	tt.Type("。")
	assertDraft("回到会话时的草稿。")
	checkViewClean(t, tt)
}

func TestLivePreferencesNativeNarrow(t *testing.T) {
	a, tt, closeApp := newLivePrefsTestApp(t, t.TempDir(), 390, 480)
	defer closeApp()
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("窄窗折叠快捷键没有打开会话抽屉")
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatal("窄窗折叠快捷键没有收起会话抽屉")
	}
	navClick(t, tt, "设置")
	prefsTestChoose(t, tt, "字号", "特大 · 125%", 390, 480)
	prefsTestChoose(t, tt, "界面缩放", "125%", 390, 480)
	ownerClickScrolled(t, tt, "折叠或展开侧栏 快捷键", 390, 480)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	r, ok := tt.Find("与「新建项目 Bot」冲突")
	if !ok || r.X < 0 || r.X+r.W > 390 || !tt.CapturingKeys() || a.Page() != prefsPage {
		t.Fatalf("窄窗放大后冲突提示不可用: %+v", r)
	}
	tt.Key(0, ui.KeyF9)
	tt.Frame()
	navClick(t, tt, "返回工作台")
	tt.Key(0, ui.KeyF9)
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("窄窗自定义快捷键没有打开抽屉")
	}
	checkViewClean(t, tt)
}

func TestLivePreferencesNativeWriteFailure(t *testing.T) {
	dir := t.TempDir()
	a, tt, closeApp := newLivePrefsTestApp(t, dir, 1440, 900)
	defer closeApp()
	navClick(t, tt, "设置")
	path := filepath.Join(dir, shortcutClientFile)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	navClick(t, tt, "进入设置 快捷键")
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	if !tt.HasText("无法保存快捷键设置") || shortcutStoreFor(a).HasCustom() {
		t.Fatal("保存失败没有回退到原绑定")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	navClick(t, tt, "进入设置 快捷键")
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	if tt.HasText("无法保存快捷键设置") || !shortcutStoreFor(a).HasCustom() {
		t.Fatal("文件恢复可写后没有成功保存")
	}
	checkViewClean(t, tt)
}

func TestLivePreferencesPreserveUnreadableShortcuts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, shortcutClientFile)
	seed := []byte(`{"version":99}`)
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	st := newClientShortcutStore(dir)
	if st.loadErr == nil || st.HasCustom() {
		t.Fatal("应保留新版本配置文件并使用默认绑定")
	}
	if err := st.SetBinding(shortcutActionOpenSettings, ui.KeyShortcut{Key: ui.KeyF8}); err == nil {
		t.Fatal("未知版本的配置不应被改键覆盖")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, seed) {
		t.Fatal("原配置文件没有保留")
	}
}

func TestLivePreferencesCapture253(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_253")
	if out == "" {
		t.Skip("set MIO_CAPTURE_253 to write the issue 253 screenshot")
	}
	_, tt, closeApp := newLivePrefsTestApp(t, t.TempDir(), 1440, 900)
	defer closeApp()
	tt.SetDark(true)
	tt.Frame()
	navClick(t, tt, "设置")
	if !tt.HasText("恢复默认快捷键") || tt.HasText("演示数据") {
		t.Fatal("capture should show real preferences only")
	}
	file, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(file, tt.Image())
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	checkViewClean(t, tt)
}
