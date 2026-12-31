package main

// #137 站长菜单、工作台偏好与演示重置回归。
// 全部走真实 App、真实外壳和原生控件点按，使用隔离临时文件，不读写用户数据。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ownerClickScrolled 滚动作业区直到 label 可点击，然后执行一次真实点按。
func ownerClickScrolled(t *testing.T, tt *ui.Tester, label string, width, height float32) {
	t.Helper()
	for i := 0; i < 60; i++ {
		tt.Frame()
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: width / 2, Y: height / 2}, 0, 180)
	}
	t.Fatalf("element %q never became clickable; texts %q", label, tt.Texts())
}

// ownerWorkspaceApp 创建带独立临时演示文件的 App，并把去抖时间拉长，
// 方便验证未落盘修改在重置时进入备份。
func ownerWorkspaceApp(t *testing.T, path string) (*App, *WorkspaceStore) {
	t.Helper()
	a := NewApp()
	ws := attachWorkspaceStore(a, path)
	if ws == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	ws.debounce = time.Hour
	return a, ws
}

func TestOwnerEntryAboutAndPrefs(t *testing.T) {
	a := NewApp()
	tt := testerFor(t, a, 1440, 900)

	if err := tt.Click("站长"); err != nil {
		t.Fatalf("click rail 站长: %v", err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page after 站长 = %d, want %d", a.Page(), ownerPage)
	}
	for _, want := range []string{
		"关于 Mio", "Mio 桌面端", "本地交互演示 · 第二阶段",
		"仅本地模拟数据", "工作台偏好", "打开工作台偏好",
		"本地演示存储", "重置演示数据", "仅内存（不写入文件）",
	} {
		if !tt.HasText(want) {
			t.Errorf("owner page missing %q; texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)

	if err := tt.Click("打开工作台偏好"); err != nil {
		t.Fatalf("click 打开工作台偏好: %v", err)
	}
	tt.Frame()
	if a.Page() != prefsPage {
		t.Fatalf("page after 打开工作台偏好 = %d, want %d", a.Page(), prefsPage)
	}
	for _, want := range []string{
		"工作台偏好", "外观", "快捷键", "演示数据",
		"当前主题", "01 浅色，02 至 18 深色",
		"折叠或展开侧栏", "Ctrl+\\", "命令面板", "Ctrl+K",
		"管理本地演示存储",
	} {
		if !tt.HasText(want) {
			t.Errorf("prefs page missing %q; texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)

	if err := tt.Click("管理本地演示存储"); err != nil {
		t.Fatalf("click 管理本地演示存储: %v", err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page after 管理本地演示存储 = %d, want %d", a.Page(), ownerPage)
	}
	if err := tt.Click("返回工作台"); err != nil {
		t.Fatalf("click 返回工作台: %v", err)
	}
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("page after 返回工作台 = %d, want 1", a.Page())
	}
}

func TestP20ReusableSettingsEntries(t *testing.T) {
	const key = "zz-test-prefs-section"
	workbenchPrefsMu.Lock()
	prev, had := workbenchPrefsSections[key]
	prevOrder := append([]string(nil), workbenchPrefsOrder...)
	workbenchPrefsMu.Unlock()
	t.Cleanup(func() {
		workbenchPrefsMu.Lock()
		defer workbenchPrefsMu.Unlock()
		if had {
			workbenchPrefsSections[key] = prev
			workbenchPrefsOrder = prevOrder
			return
		}
		delete(workbenchPrefsSections, key)
		for i, k := range workbenchPrefsOrder {
			if k == key {
				workbenchPrefsOrder = append(workbenchPrefsOrder[:i], workbenchPrefsOrder[i+1:]...)
				break
			}
		}
	})

	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: key, Title: "自定义设置",
		Draw: func(a *App, c Colors) {
			ui.Text("自定义设置入口已接入").Style(s.TextColor(c.Ink))
		},
	})
	expectPanic(t, "empty prefs key", func() {
		registerWorkbenchPrefsSection(workbenchPrefsSection{Key: "", Title: "x", Draw: func(*App, Colors) {}})
	})
	expectPanic(t, "nil prefs draw", func() {
		registerWorkbenchPrefsSection(workbenchPrefsSection{Key: "x", Title: "x", Draw: nil})
	})

	a := NewApp()
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1100, 900)
	tt.Frame()
	if !tt.HasText("自定义设置") || !tt.HasText("自定义设置入口已接入") {
		t.Fatalf("registered prefs section not shown; texts %q", tt.Texts())
	}
	if !tt.HasText("外观") || !tt.HasText("快捷键") {
		t.Errorf("default appearance and shortcuts entries missing; texts %q", tt.Texts())
	}
	// 同名 Key 替换正文并保持原位置，不再重复一个区块。
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: key, Title: "自定义设置",
		Draw: func(a *App, c Colors) {
			ui.Text("替换后的设置内容").Style(s.TextColor(c.Ink))
		},
	})
	adminBump(a)
	tt.Frame()
	if !tt.HasText("替换后的设置内容") || tt.HasText("自定义设置入口已接入") {
		t.Errorf("replacing section did not update content; texts %q", tt.Texts())
	}
	if got := countText(tt.Texts(), "自定义设置"); got != 1 {
		t.Errorf("section title count = %d, want 1", got)
	}
	checkViewClean(t, tt)
}

func TestP20DefaultsDoNotOverrideFormalSections(t *testing.T) {
	workbenchPrefsMu.Lock()
	prevAppearance, hadAppearance := workbenchPrefsSections["appearance"]
	prevShortcuts, hadShortcuts := workbenchPrefsSections["shortcuts"]
	prevOrder := append([]string(nil), workbenchPrefsOrder...)
	workbenchPrefsMu.Unlock()
	t.Cleanup(func() {
		workbenchPrefsMu.Lock()
		defer workbenchPrefsMu.Unlock()
		if hadAppearance {
			workbenchPrefsSections["appearance"] = prevAppearance
		} else {
			delete(workbenchPrefsSections, "appearance")
		}
		if hadShortcuts {
			workbenchPrefsSections["shortcuts"] = prevShortcuts
		} else {
			delete(workbenchPrefsSections, "shortcuts")
		}
		workbenchPrefsOrder = prevOrder
	})

	// 模拟 #145/#147 先于本页 init 注册正式区块，再执行本页默认注册，
	// 默认值不能覆盖正式实现。
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: "appearance", Title: "外观",
		Draw: func(a *App, c Colors) { ui.Text("正式外观实现").Style(s.TextColor(c.Ink)) },
	})
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: "shortcuts", Title: "快捷键",
		Draw: func(a *App, c Colors) { ui.Text("正式快捷键实现").Style(s.TextColor(c.Ink)) },
	})
	registerWorkbenchPrefsDefault(workbenchPrefsSection{
		Key: "appearance", Title: "外观", Draw: p20AppearanceDefaults,
	})
	registerWorkbenchPrefsDefault(workbenchPrefsSection{
		Key: "shortcuts", Title: "快捷键", Draw: p20ShortcutsDefaults,
	})

	a := NewApp()
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1100, 900)
	tt.Frame()
	if !tt.HasText("正式外观实现") || !tt.HasText("正式快捷键实现") {
		t.Fatalf("formal sections were overwritten by defaults; texts %q", tt.Texts())
	}
	if tt.HasText("01 浅色，02 至 18 深色") || tt.HasText("折叠或展开侧栏") {
		t.Errorf("default section content shown despite formal registration")
	}
	if got := countText(tt.Texts(), "外观"); got != 1 {
		t.Errorf("appearance title count = %d, want 1", got)
	}
}

func TestOwnerNarrowNavigationAndConfirmLayout(t *testing.T) {
	a := NewApp()
	tt := testerFor(t, a, 390, 480)

	// 窄窗从底部设置进入，打开抽屉设置分组，再进入站长菜单。
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click bottom 设置: %v", err)
	}
	tt.Frame()
	if a.Page() != 7 {
		t.Fatalf("page after bottom 设置 = %d, want 7", a.Page())
	}
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("narrow drawer did not open")
	}
	if err := tt.Click("站长菜单"); err != nil {
		t.Fatalf("click 站长菜单 in drawer: %v", err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page after 站长菜单 = %d, want %d", a.Page(), ownerPage)
	}

	ownerClickScrolled(t, tt, "重置演示数据", 390, 480)
	if _, ok := tt.Find("确认重置演示数据"); !ok {
		t.Fatal("confirm dialog did not open")
	}
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "确认重置演示数据"); !ok {
		t.Errorf("confirm dialog should be an alert dialog; access %+v", tt.AccessAll())
	}
	if _, ok := tt.Find("重置确认说明"); !ok {
		t.Errorf("confirm dialog body scroll area missing")
	}
	confirm, ok := tt.Find("确认重置")
	if !ok {
		t.Fatalf("confirm button missing; texts %q", tt.Texts())
	}
	if confirm.X < 0 || confirm.Y < 0 || confirm.X+confirm.W > 390 || confirm.Y+confirm.H > 480 {
		t.Errorf("390x480 confirm button outside window: %+v", confirm)
	}
	cancel, ok := tt.Find("取消")
	if !ok {
		t.Fatal("cancel button missing")
	}
	if cancel.X < 0 || cancel.Y < 0 || cancel.X+cancel.W > 390 || cancel.Y+cancel.H > 480 {
		t.Errorf("390x480 cancel button outside window: %+v", cancel)
	}
	// 弹层内容区可以滚动，滚动后确认按钮仍在窗口内。
	tt.Scroll(ui.Point{X: 195, Y: 240}, 0, 400)
	tt.Frame()
	if r, ok := tt.Find("确认重置"); !ok || r.Y+r.H > 480 || r.Y < 0 {
		t.Errorf("confirm button after scroll = %+v ok=%v", r, ok)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel reset: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("确认重置演示数据"); ok {
		t.Error("confirm dialog should close after 取消")
	}

	// Esc 关闭确认框且不重置数据。
	if err := tt.Click("重置演示数据"); err != nil {
		// 已滚动到重置区，必要时重新滚到可点击位置。
		ownerClickScrolled(t, tt, "重置演示数据", 390, 480)
	}
	tt.Frame()
	if _, ok := tt.Find("确认重置演示数据"); !ok {
		ownerClickScrolled(t, tt, "重置演示数据", 390, 480)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("确认重置演示数据"); ok {
		t.Error("Escape should close the reset confirm dialog")
	}

	// 键盘聚焦后 Enter 也能确认重置；结果提示固定在页面顶部可见。
	ownerClickScrolled(t, tt, "重置演示数据", 390, 480)
	if err := tt.Focus("确认重置"); err != nil {
		t.Fatalf("focus 确认重置: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, ok := tt.Find("确认重置演示数据"); ok {
		t.Error("confirm dialog should close after keyboard confirm")
	}
	if !tt.HasText("已重置本地演示数据，初始数据已恢复（内存模式无文件备份）。") {
		t.Errorf("reset success notice missing; texts %q", tt.Texts())
	}
	notice, ok := tt.Find("已重置本地演示数据，初始数据已恢复（内存模式无文件备份）。")
	if !ok || notice.Y < 0 || notice.Y+notice.H > 480 {
		t.Errorf("reset notice should stay visible in 390x480 window: %+v ok=%v", notice, ok)
	}
	checkViewClean(t, tt)
}

func TestOwnerResetPendingBackupAndCacheCleanup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")
	otherPath := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(otherPath, []byte("other path stays"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, ws := ownerWorkspaceApp(t, path)

	// 先写一份磁盘旧档，再产生未去抖落盘的新修改。
	a.Demo().SetDraft(SessionMioMain, "磁盘旧草稿")
	if err := ws.Flush(); err != nil {
		t.Fatalf("initial flush: %v", err)
	}
	ws.debounce = time.Hour

	// 真实页面输入并发送一条消息，启动模拟回复定时器。
	a.startAt(1)
	tt := testerFor(t, a, 1440, 900)
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tt.Type("旧消息，稍后回复")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.Demo().Session(SessionMioMain).Messages) == 0 {
		t.Fatal("sending message did not append to session")
	}
	// 另外的未落盘修改、扩展修改、关闭标签和页面缓存。
	if !a.Demo().SetDraft(SessionCoord, "重置前未落盘草稿") {
		t.Fatal("set coord draft failed")
	}
	ms := memoryStoreFor(a)
	ms.items[0].Title = "旧窗口改过的记忆"
	ms.Touch()
	ss := scheduleStoreFor(a)
	ss.Plans[0].Title = "旧窗口改过的计划"
	ss.touch()
	tabsClose(a, tabsStateFor(a), SessionDev)
	if !tabsClosed(a, SessionDev) {
		t.Fatal("expected dev tab closed before reset")
	}
	// 审批模拟执行定时器。
	if !updateFlowApprove(a, UpdateApprovalID) {
		t.Fatal("approve update for simulated execution failed")
	}
	if ws.Status().Writes != 1 {
		t.Fatalf("debounced writes before reset = %d, want 1 (pending must stay unwritten)", ws.Status().Writes)
	}

	tt.Click("站长")
	tt.Frame()
	ownerClickScrolled(t, tt, "重置演示数据", 1440, 900)
	if err := tt.Click("确认重置"); err != nil {
		t.Fatalf("confirm reset: %v", err)
	}
	tt.Frame()

	status := ws.Status()
	if status.ReadOnly {
		t.Fatalf("reset left store read-only: %+v", status)
	}
	if status.BackupPath == "" {
		t.Fatal("reset did not keep a backup")
	}
	if !strings.HasSuffix(status.BackupPath, ".bak") {
		t.Errorf("backup path = %q, want .bak", status.BackupPath)
	}
	backupData, err := os.ReadFile(status.BackupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if !strings.Contains(string(backupData), "重置前未落盘草稿") {
		t.Errorf("backup misses the pending latest draft; backup %s", backupData)
	}
	if !strings.Contains(string(backupData), "旧窗口改过的记忆") || !strings.Contains(string(backupData), "旧窗口改过的计划") {
		t.Errorf("backup misses latest extension state")
	}
	newData, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read reset workspace: %v", err)
	}
	if strings.Contains(string(newData), "重置前未落盘草稿") || strings.Contains(string(newData), "旧窗口改过的记忆") {
		t.Errorf("fresh workspace still contains old data")
	}
	var doc workspaceDocument
	if err := json.Unmarshal(newData, &doc); err != nil {
		t.Fatalf("fresh workspace invalid JSON: %v", err)
	}
	if doc.Version != WorkspaceVersion {
		t.Errorf("fresh workspace version = %d, want %d", doc.Version, WorkspaceVersion)
	}

	// 扩展重置回默认值，页面缓存在下次进入时恢复默认。
	if ms.items[0].Title != "默认深色无框极简风格" {
		t.Errorf("memory store not reset: %q", ms.items[0].Title)
	}
	if ss.Plans[0].Title != "每日构建与依赖检查" {
		t.Errorf("schedule store not reset: %q", ss.Plans[0].Title)
	}
	if tabsClosed(a, SessionDev) {
		t.Errorf("closed tab cache should be cleared after reset")
	}
	if _, ok := a.locals["page01"]; ok {
		t.Errorf("page01 local cache should be cleared")
	}
	if otherData, err := os.ReadFile(otherPath); err != nil || string(otherData) != "other path stays" {
		t.Errorf("unrelated file changed: %q err=%v", otherData, err)
	}

	// 新数据与初始 Demo 一致；旧定时回调推进后不会把旧回复或审批执行写回。
	resetJSON, _ := json.Marshal(a.Demo())
	freshJSON, _ := json.Marshal(newDemo())
	if string(resetJSON) != string(freshJSON) {
		t.Errorf("reset Demo differs from initial demo state")
	}
	writesAfterReset := ws.Status().Writes
	tt.Advance(5 * time.Second)
	tt.Frame()
	afterJSON, _ := json.Marshal(a.Demo())
	if string(afterJSON) != string(freshJSON) {
		t.Errorf("old timers polluted reset state; got %s", afterJSON)
	}
	if ws.Status().Writes != writesAfterReset {
		t.Errorf("old debounced writes happened after reset: %d -> %d", writesAfterReset, ws.Status().Writes)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(newData) {
		t.Errorf("workspace file changed after advancing old timers")
	}
}

func tabsClosed(a *App, sessionID string) bool {
	for _, id := range sessionWorkspaceFor(a).ClosedSessionIDs() {
		if id == sessionID {
			return true
		}
	}
	return false
}

func TestOwnerBackupFailureKeepsStateAndShowsVisibleFriendlyError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")
	a, ws := ownerWorkspaceApp(t, path)

	// 先落一份有效旧档，再产生未落盘修改和真实扩展修改。
	a.Demo().SetDraft(SessionMioMain, "旧档草稿")
	if err := ws.Flush(); err != nil {
		t.Fatalf("initial flush: %v", err)
	}
	ws.debounce = time.Hour
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Demo().SetDraft(SessionCoord, "失败时也要保留的未落盘草稿") {
		t.Fatal("set coord draft failed")
	}
	ms := memoryStoreFor(a)
	ms.items[0].Title = "失败时保留的记忆"
	ms.Touch()
	ss := scheduleStoreFor(a)
	ss.Plans[0].Title = "失败时保留的计划"
	ss.touch()

	// 启动真实模拟回复定时器，验证备份失败时不取消旧回调。
	a.startAt(1)
	tt := testerFor(t, a, 1440, 900)
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("旧消息继续生成")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	conv := composerConvFor(a, 1)
	if conv.stream == nil {
		t.Fatal("expected a pending simulated reply stream")
	}
	secretPath := filepath.Join(dir, "desktop-demo.json.123.tmp")
	prevRename := renameWorkspaceFile
	renameWorkspaceFile = func(oldPath, newPath string) error {
		return errors.New("rename " + secretPath + " " + newPath + ": access denied")
	}
	t.Cleanup(func() { renameWorkspaceFile = prevRename })

	tt.Click("站长")
	tt.Frame()
	ownerClickScrolled(t, tt, "重置演示数据", 1440, 900)
	if err := tt.Click("确认重置"); err != nil {
		t.Fatalf("confirm failing reset: %v", err)
	}
	tt.Frame()

	// 失败反馈固定在客户区顶部可见，普通中文，不泄露路径。
	if tt.HasText(secretPath) {
		t.Errorf("UI exposed temporary path: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, dir) || strings.Contains(text, filepath.Base(secretPath)) {
			t.Errorf("UI text leaked local path: %q", text)
		}
	}
	if !tt.HasText("存储异常") {
		t.Errorf("storage anomaly banner missing; texts %q", tt.Texts())
	}
	var notice string
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "重置失败：") {
			notice = text
			break
		}
	}
	if notice == "" {
		t.Fatalf("reset failure notice missing; texts %q", tt.Texts())
	}
	if strings.Contains(notice, "原文件未被覆盖") {
		t.Errorf("failure notice repeats the original-file protection sentence: %q", notice)
	}
	if !strings.Contains(notice, "原文件保持不变") {
		t.Errorf("failure notice should explain original file is kept: %q", notice)
	}
	if r, ok := tt.Find(notice); !ok || r.Y < 0 || r.Y+r.H > 900 {
		t.Errorf("failure notice should be visible at top of client: %+v ok=%v", r, ok)
	}

	// 原档逐字节保留，关窗 Flush 不能覆盖；扩展与 Demo、回调都保留。
	if data, err := os.ReadFile(path); err != nil || string(data) != string(original) {
		t.Errorf("original workspace file changed after failed reset")
	}
	if status := ws.Status(); !status.ReadOnly {
		t.Errorf("failed reset should leave store read-only: %+v", status)
	}
	if err := ws.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("Flush after failed reset = %v, want ErrWorkspaceReadOnly", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(original) {
		t.Errorf("window close flush overwrote original file after failed reset")
	}
	if ms.items[0].Title != "失败时保留的记忆" {
		t.Errorf("memory extension state lost after backup failure: %q", ms.items[0].Title)
	}
	if ss.Plans[0].Title != "失败时保留的计划" {
		t.Errorf("schedule extension state lost after backup failure: %q", ss.Plans[0].Title)
	}
	if a.Demo().Draft(SessionCoord) != "失败时也要保留的未落盘草稿" {
		t.Errorf("pending draft lost after backup failure: %q", a.Demo().Draft(SessionCoord))
	}
	if conv.stream == nil {
		t.Errorf("old simulated reply timer was canceled on failed reset")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if got := a.Demo().Draft(SessionCoord); got != "失败时也要保留的未落盘草稿" {
		t.Errorf("pending draft changed while old callbacks continued: %q", got)
	}

	// 解除占用后可从异常提示区直接重试，备份包含最新未落盘修改与扩展状态。
	renameWorkspaceFile = prevRename
	ownerClickScrolled(t, tt, "备份并重置", 1440, 900)
	if err := tt.Click("确认重置"); err != nil {
		t.Fatalf("confirm retry reset: %v", err)
	}
	tt.Frame()
	status := ws.Status()
	if status.ReadOnly || status.BackupPath == "" {
		t.Fatalf("retry reset did not succeed: %+v", status)
	}
	backup, err := os.ReadFile(status.BackupPath)
	if err != nil {
		t.Fatalf("read retry backup: %v", err)
	}
	if !strings.Contains(string(backup), "失败时也要保留的未落盘草稿") ||
		!strings.Contains(string(backup), "失败时保留的记忆") ||
		!strings.Contains(string(backup), "失败时保留的计划") {
		t.Errorf("retry backup missing latest pre-reset state")
	}
	if !tt.HasText("已重置本地演示数据，初始数据已恢复，已保留可恢复备份：desktop-demo.json.bak") {
		t.Errorf("success notice missing; texts %q", tt.Texts())
	}
	if ms.items[0].Title != "默认深色无框极简风格" || ss.Plans[0].Title != "每日构建与依赖检查" {
		t.Errorf("extensions not reset after retry")
	}
}

func TestOwnerCorruptWorkspaceShowsFriendlyReasonAndRecovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")
	corrupt := []byte("{not valid json")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	ws := attachWorkspaceStore(a, path)
	if ws == nil || !ws.Status().ReadOnly {
		t.Fatalf("corrupt workspace should start read-only: %+v", ws.Status())
	}
	a.startAt(ownerPage)
	tt := testerFor(t, a, 1200, 900)
	tt.Frame()
	if !tt.HasText("存储异常") {
		t.Errorf("corrupt storage banner missing; texts %q", tt.Texts())
	}
	if !tt.HasText("原因：本地演示文件已损坏或格式不完整，无法读取。") {
		t.Errorf("friendly corrupt reason missing; texts %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, dir) {
			t.Errorf("UI exposed local directory path: %q", text)
		}
	}

	ownerClickScrolled(t, tt, "备份并重置", 1200, 900)
	if err := tt.Click("确认重置"); err != nil {
		t.Fatalf("confirm recovery reset: %v", err)
	}
	tt.Frame()
	status := ws.Status()
	if status.ReadOnly || status.BackupPath == "" {
		t.Fatalf("recovery reset failed: %+v", status)
	}
	if data, err := os.ReadFile(status.BackupPath); err != nil || string(data) != string(corrupt) {
		t.Errorf("corrupt backup bytes changed: %q err=%v", data, err)
	}
	fresh, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc workspaceDocument
	if err := json.Unmarshal(fresh, &doc); err != nil || doc.Version != WorkspaceVersion {
		t.Errorf("fresh workspace invalid: %v", err)
	}
	tt.Frame()
	if tt.HasText("存储异常") {
		t.Errorf("storage anomaly banner should clear after recovery; texts %q", tt.Texts())
	}
}
