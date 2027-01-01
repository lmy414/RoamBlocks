package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func registerTestSentinelPanels(a *App) {
	a.routes.livePanels[PaneHistory] = func(app *App) {
		lc := liveFor(app)
		ui.Text("SENTINEL_HISTORY_"+lc.ProjectID()+"_"+lc.SessionID()).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		)
	}
	a.routes.livePanels[PaneFiles] = func(app *App) {
		lc := liveFor(app)
		ui.Text("SENTINEL_FILES_"+lc.ProjectID()+"_"+lc.SessionID()).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		)
	}
	a.routes.livePanels[PaneTerminal] = func(app *App) {
		lc := liveFor(app)
		ui.Text("SENTINEL_TERM_"+lc.ProjectID()+"_"+lc.SessionID()).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		)
	}
	a.routes.livePanels[PaneBoard] = func(app *App) {
		lc := liveFor(app)
		ui.Text("SENTINEL_BOARD_"+lc.ProjectID()+"_"+lc.SessionID()).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		)
	}
	// Delete PaneBrowser from this test App's independent routes copy so the
	// unwired-panel assertion stays self-contained even when #225 is wired.
	delete(a.routes.livePanels, PaneBrowser)
}

func assertTabChecked(t *testing.T, tt *ui.Tester, label string, want bool) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTab, label)
	if !ok {
		t.Fatalf("tab %q not found", label)
	}
	got := info.Selected || info.Checked
	if got != want {
		t.Fatalf("tab %q Selected/Checked=%v, want %v", label, got, want)
	}
}

func clickToolTab(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTab, label)
	if !ok {
		t.Fatalf("tab %q not found", label)
	}
	tt.ClickAt(info.Bounds.Center())
}

func TestLiveRightPanelSyncWideWindowAndProjectSwitch(t *testing.T) {
	ft := newSwitchFakeTransport()
	projA := "proj-alpha"
	projB := "proj-beta"
	sessA1 := "sess-a1"
	sessA2 := "sess-a2"
	sessB1 := "sess-b1"
	ft.sessions[projA] = []liveSession{
		{ID: sessA1, ProjectID: &projA, Title: "Alpha 主聊", Role: "main", Revision: 1},
		{ID: sessA2, ProjectID: &projA, Title: "Alpha 任务", Role: "topic", Revision: 1},
	}
	ft.sessions[projB] = []liveSession{
		{ID: sessB1, ProjectID: &projB, Title: "Beta 主聊", Role: "main", Revision: 1},
	}
	ft.messages[liveScopeKey(projA, sessA1)] = []liveMessage{
		{ID: "m-a1", Revision: 1, CreatedAt: 10, SessionID: sessA1, Role: "assistant", Text: "Alpha A1 消息", State: "completed"},
	}
	ft.messages[liveScopeKey(projA, sessA2)] = []liveMessage{
		{ID: "m-a2", Revision: 1, CreatedAt: 20, SessionID: sessA2, Role: "assistant", Text: "Alpha A2 消息", State: "completed"},
	}
	ft.messages[liveScopeKey(projB, sessB1)] = []liveMessage{
		{ID: "m-b1", Revision: 1, CreatedAt: 30, SessionID: sessB1, Role: "assistant", Text: "Beta B1 消息", State: "completed"},
	}

	a := NewApp()
	registerTestSentinelPanels(a)
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, 1440, 900)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()

	lc.OpenSession(projA, sessA1)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projA && snap.SessionID == sessA1 && len(snap.Sessions) == 2
	}, "open projA sessA1")
	tt.Frame()

	assertTabChecked(t, tt, "历史", true)
	if _, ok := tt.Find("SENTINEL_HISTORY_proj-alpha_sess-a1"); !ok {
		t.Fatalf("expected initial live history sentinel panel body")
	}

	// Click 文件 tab via a.View() and assert both tab Checked and panel body update.
	clickToolTab(t, tt, "文件")
	tt.Frame()
	assertTabChecked(t, tt, "文件", true)
	assertTabChecked(t, tt, "历史", false)
	if _, ok := tt.Find("SENTINEL_FILES_proj-alpha_sess-a1"); !ok {
		t.Fatalf("expected files panel body for projA sessA1")
	}
	if _, ok := tt.Find("SENTINEL_HISTORY_proj-alpha_sess-a1"); ok {
		t.Fatalf("stale history panel body still rendered after switching to 文件")
	}

	// Click 终端 tab and assert body updates.
	clickToolTab(t, tt, "终端")
	tt.Frame()
	assertTabChecked(t, tt, "终端", true)
	assertTabChecked(t, tt, "文件", false)
	if _, ok := tt.Find("SENTINEL_TERM_proj-alpha_sess-a1"); !ok {
		t.Fatalf("expected terminal panel body for projA sessA1")
	}

	// Click 浏览器 (unwired) and assert placeholder updates.
	clickToolTab(t, tt, "浏览器")
	tt.Frame()
	assertTabChecked(t, tt, "浏览器", true)
	if _, ok := tt.Find("该工具面板尚未接入实时服务。"); !ok {
		t.Fatalf("expected unwired placeholder for 浏览器")
	}

	// Click 看板 tab and assert body updates.
	clickToolTab(t, tt, "看板")
	tt.Frame()
	assertTabChecked(t, tt, "看板", true)
	if _, ok := tt.Find("SENTINEL_BOARD_proj-alpha_sess-a1"); !ok {
		t.Fatalf("expected board panel body for projA sessA1")
	}

	// Switch session within same project -> panel body must reflect new session (no stale sessA1).
	lc.OpenSession(projA, sessA2)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projA && snap.SessionID == sessA2 && len(snap.Messages) == 1
	}, "switch to projA sessA2")
	tt.Frame()
	if _, ok := tt.Find("SENTINEL_BOARD_proj-alpha_sess-a2"); !ok {
		t.Fatalf("expected board panel body to update to sessA2")
	}
	if _, ok := tt.Find("SENTINEL_BOARD_proj-alpha_sess-a1"); ok {
		t.Fatalf("stale sessA1 panel body remained after session switch")
	}

	// Switch to projB -> must NOT retain projA's tool workspace; resets to PaneHistory.
	lc.OpenSession(projB, sessB1)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projB && snap.SessionID == sessB1 && len(snap.Sessions) == 1
	}, "switch to projB sessB1")
	tt.Frame()
	if lc.ActivePanelTab() != PaneHistory {
		t.Fatalf("expected activePanelTab reset to PaneHistory on project switch, got %q", lc.ActivePanelTab())
	}
	assertTabChecked(t, tt, "历史", true)
	assertTabChecked(t, tt, "看板", false)
	if _, ok := tt.Find("SENTINEL_HISTORY_proj-beta_sess-b1"); !ok {
		t.Fatalf("expected history sentinel panel body after project switch")
	}
	if _, ok := tt.Find("SENTINEL_BOARD_proj-alpha_sess-a2"); ok {
		t.Fatalf("previous project tool body remained after project switch")
	}
}

func TestLiveRightPanelSyncNarrowWindow(t *testing.T) {
	ft := newSwitchFakeTransport()
	projA := "proj-narrow-a"
	projB := "proj-narrow-b"
	sessA := "sess-na"
	sessB := "sess-nb"
	ft.sessions[projA] = []liveSession{
		{ID: sessA, ProjectID: &projA, Title: "窄窗项目 A", Role: "main", Revision: 1},
	}
	ft.sessions[projB] = []liveSession{
		{ID: sessB, ProjectID: &projB, Title: "窄窗项目 B", Role: "main", Revision: 1},
	}

	a := NewApp()
	registerTestSentinelPanels(a)
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, 390, 796)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()

	lc.OpenSession(projA, sessA)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projA && snap.SessionID == sessA
	}, "narrow open projA")
	tt.Frame()

	// Open narrow drawer -> click 本页工具 · 历史 -> opens narrow tool sheet.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("click narrow menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("本页工具 · 历史"); err != nil {
		t.Fatalf("click drawer tool entry: %v", err)
	}
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find("SENTINEL_HISTORY_proj-narrow-a_sess-na"); !ok {
		t.Fatalf("expected narrow tool sheet history sentinel body")
	}

	// Click 文件 inside narrow tool sheet -> both tab and body must update.
	clickToolTab(t, tt, "文件")
	tt.Frame()
	assertTabChecked(t, tt, "文件", true)
	if _, ok := tt.Find("SENTINEL_FILES_proj-narrow-a_sess-na"); !ok {
		t.Fatalf("expected narrow sheet files body")
	}
	if _, ok := tt.Find("SENTINEL_HISTORY_proj-narrow-a_sess-na"); ok {
		t.Fatalf("stale history body remained in narrow tool sheet")
	}

	// Close narrow sheet, reopen drawer -> entry label must reflect 文件.
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatalf("close narrow tool sheet: %v", err)
	}
	tt.Frame()
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("reopen narrow menu: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("本页工具 · 文件"); !ok {
		t.Fatalf("expected drawer tool entry updated to 本页工具 · 文件")
	}

	// Switch project -> active tool and drawer entry reset to 历史.
	lc.OpenSession(projB, sessB)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projB && snap.SessionID == sessB
	}, "narrow switch projB")
	tt.Frame()
	if _, ok := tt.Find("本页工具 · 历史"); !ok {
		t.Fatalf("expected drawer tool entry reset to 本页工具 · 历史 on project switch")
	}
}

func TestLiveRightPanelTabPressSurvivesDraftFlush(t *testing.T) {
	ft := newSwitchFakeTransport()
	projID := "proj-press"
	sessID := "sess-press"
	ft.sessions[projID] = []liveSession{
		{ID: sessID, ProjectID: &projID, Title: "按压测试项目", Role: "main", Revision: 1},
	}

	a := NewApp()
	registerTestSentinelPanels(a)
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, 1440, 900)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()

	lc.OpenSession(projID, sessID)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projID && snap.SessionID == sessID
	}, "open press session")
	tt.Frame()

	tabRect, ok := tt.Find("文件")
	if !ok {
		t.Fatalf("文件 tab not found")
	}
	center := tabRect.Center()
	tt.MoveTo(center)
	tt.PressButton(center, 0, 1)
	tt.Frame()

	// Trigger draft flush + lc.bumpUI while the mouse button is held down.
	lc.UpdateDraftText("按下期间的草稿内容")
	lc.bumpUI()
	drain()
	tt.Frame()

	tt.ReleaseButton(center, 0)
	tt.Frame()

	if lc.ActivePanelTab() != PaneFiles {
		t.Fatalf("expected 文件 tab click to succeed across draft/bumpUI flush, got %q", lc.ActivePanelTab())
	}
	assertTabChecked(t, tt, "文件", true)
	if _, ok := tt.Find("SENTINEL_FILES_proj-press_sess-press"); !ok {
		t.Fatalf("expected files panel body after mid-press release")
	}
}

func TestLiveRightPanelSyncShowcase(t *testing.T) {
	shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_243"))
	if shotPath == "" {
		return
	}

	ft := newSwitchFakeTransport()
	projID := "proj-roamblocks"
	projSess := "sess-proj-main"
	topicSess := "sess-proj-topic"
	ft.sessions[projID] = []liveSession{
		{ID: projSess, ProjectID: &projID, Title: "RoamBlocks 工程 Bot", Role: "main", Revision: 1},
		{ID: topicSess, ProjectID: &projID, Title: "右栏工具同步验证", Role: "topic", Revision: 1},
	}
	ft.messages[liveScopeKey(projID, projSess)] = []liveMessage{
		{ID: "m1", Revision: 1, CreatedAt: 10, SessionID: projSess, Role: "owner", Text: "查看项目实时会话历史并核对右栏工具标签同步", State: "completed"},
		{ID: "m2", Revision: 1, CreatedAt: 20, SessionID: projSess, Role: "assistant", Text: "已连接本机 Mio 服务，右栏展示当前项目真实会话列表与工具标签。", State: "completed"},
	}

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, 1440, 900)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()

	lc.OpenSession(projID, projSess)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projID && len(snap.Sessions) == 2 && len(snap.Messages) == 2
	}, "showcase open")
	tt.Frame()

	// Exercise clicking 浏览器 (real unwired state) then returning to 历史 (real history)
	// via a.View() before capturing the real history + tabs state.
	if err := tt.Click("浏览器"); err != nil {
		t.Fatalf("showcase click 浏览器: %v", err)
	}
	tt.Frame()
	if err := tt.Click("历史"); err != nil {
		t.Fatalf("showcase click 历史: %v", err)
	}
	tt.Frame()

	if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(shotPath)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}
