package main

// #141 · 按项目隔离浏览器、终端和文件现场，以及从聊天调用/任务/模拟变更
// 定位到对应文件或 Diff。测试只使用合成项目、合成路径和本地演示状态。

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

func p141CreateProject(t *testing.T, d *Demo, name, dir string) (*Contact, *Session) {
	t.Helper()
	c, err := d.CreateProject(DefaultProjectConfig(name, dir))
	if err != nil {
		t.Fatalf("CreateProject(%q): %v", name, err)
	}
	sess := d.PrimarySession(c.ID)
	if sess == nil {
		t.Fatalf("project %q has no primary session", c.ID)
	}
	return c, sess
}

func p141OpenProject(t *testing.T, a *App, sessionID string) {
	t.Helper()
	if !a.OpenSession(sessionID) {
		t.Fatalf("OpenSession(%q) failed", sessionID)
	}
}

func TestProjectToolsIsolationAcrossProjects(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	pA, sA := p141CreateProject(t, d, "项目 A", "owner/Project-A")
	pB, sB := p141CreateProject(t, d, "项目 B", "owner/Project-B")
	if pA.ID != "project-1" || pB.ID != "project-2" {
		t.Fatalf("project ids = %q / %q", pA.ID, pB.ID)
	}

	// --- 项目 A ---
	p141OpenProject(t, a, sA.ID)
	stA := p05StateFor(a)
	if !stA.navigate(1) || !stA.navigate(2) {
		t.Fatal("project A browser navigation failed")
	}
	stA.setMobile(true)
	p05Screenshot(a, stA)
	qA, ok := a.QueryProjectTools(pA.ID)
	if !ok {
		t.Fatal("QueryProjectTools(project A) failed")
	}
	if qA.Browser.RouteIndex != 2 || qA.Browser.Path != p05Routes[2].Path ||
		!qA.Browser.Mobile || qA.Browser.Viewport != "390×844" || qA.Browser.Shots != 1 ||
		qA.Browser.ScreenshotTarget != sA.ID {
		t.Fatalf("project A browser state = %+v", qA.Browser)
	}
	if len(qA.Browser.History) != 3 || qA.Browser.Position != 2 {
		t.Fatalf("project A browser history = %+v pos=%d", qA.Browser.History, qA.Browser.Position)
	}
	p09NewTerminal(p09StateOf(a))
	if got := len(p09StateOf(a).terms); got != 2 {
		t.Fatalf("project A terminal tabs = %d, want 2", got)
	}
	p10SelectFile(p10StateFor(a), "project/project-1/src/main.go")

	// --- 项目 B：默认现场不受 A 影响 ---
	if !a.SwitchProjectTools(pB.ID) {
		t.Fatal("SwitchProjectTools(project B) failed")
	}
	if d.SessionID != sB.ID {
		t.Fatalf("active session after switch = %q, want %q", d.SessionID, sB.ID)
	}
	qB0, ok := a.QueryProjectTools(pB.ID)
	if !ok {
		t.Fatal("QueryProjectTools(project B) failed")
	}
	if qB0.Browser.RouteIndex != 0 || qB0.Browser.Path != p05Routes[0].Path ||
		qB0.Browser.Mobile || len(qB0.Browser.History) != 1 || qB0.Browser.Shots != 0 {
		t.Fatalf("project B inherited project A browser: %+v", qB0.Browser)
	}
	if len(qB0.Terminal.Tabs) != 1 || qB0.Terminal.Tabs[0].Label != "prod-srv · zsh" {
		t.Fatalf("project B inherited project A terminal tabs: %+v", qB0.Terminal)
	}
	if qB0.Files.Scope != 1 {
		t.Fatalf("new project without changes should open 全部文件 scope, got %d", qB0.Files.Scope)
	}
	for _, path := range p10AllFilesFor(a, pB.ID) {
		if path.Path == "ui/tone/sidebar.css" || path.Path == p10DefaultFile {
			t.Errorf("project B files leaked default project path %q", path.Path)
		}
	}
	if got := p10ChangedFilesFor(a, pB.ID); len(got) != 0 {
		t.Errorf("project B changed files = %+v, want empty", got)
	}
	stB := p10StateFor(a)
	p10SelectFile(stB, "project/project-2/docs/notes.md")
	if !stB.setScope(0) {
		t.Fatal("project B scope toggle failed")
	}
	// 浏览器 B 留在默认地址，只切视口；截屏目标必须是自己项目的会话。
	stB05 := p05StateFor(a)
	stB05.setMobile(false)
	p05Screenshot(a, stB05)
	qB, _ := a.QueryProjectTools(pB.ID)
	if qB.Browser.Mobile || qB.Browser.ScreenshotTarget != sB.ID || qB.Browser.Shots != 1 {
		t.Fatalf("project B browser after screenshot = %+v", qB.Browser)
	}
	if gotA, gotB := len(d.Session(sA.ID).Messages), len(d.Session(sB.ID).Messages); gotA != 2 || gotB != 2 {
		t.Fatalf("screenshot messages leaked across projects: A=%d B=%d", gotA, gotB)
	}
	if len(qB.Terminal.Tabs) != 1 {
		t.Fatalf("project B terminal tabs = %d, want 1", len(qB.Terminal.Tabs))
	}

	// --- 切回 A：现场完整保留，B 改动没有覆盖 A ---
	if !a.SwitchProjectTools(pA.ID) {
		t.Fatal("SwitchProjectTools(project A) failed")
	}
	qA2, _ := a.QueryProjectTools(pA.ID)
	if qA2.Browser.RouteIndex != 2 || !qA2.Browser.Mobile || qA2.Browser.Shots != 1 ||
		qA2.Browser.ScreenshotTarget != sA.ID || len(qA2.Browser.History) != 3 {
		t.Fatalf("project A browser lost after switch: %+v", qA2.Browser)
	}
	if len(qA2.Terminal.Tabs) != 2 || qA2.Terminal.Active != 1 {
		t.Fatalf("project A terminal lost after switch: %+v", qA2.Terminal)
	}
	if qA2.Files.Selected != "project/project-1/src/main.go" {
		t.Fatalf("project A selected file = %q", qA2.Files.Selected)
	}
	if got := p10StateFor(a).selectedPath(); got != qA2.Files.Selected {
		t.Fatalf("p10StateFor(A) selected = %q", got)
	}
	// 截屏只进入各自项目会话：A 的会话只有 2 条，B 的会话各自 2 条。
	if gotA := len(d.Session(sA.ID).Messages); gotA < 2 {
		t.Errorf("project A screenshot messages = %d", gotA)
	}
	if len(d.Session(sB.ID).Messages) < 2 {
		t.Errorf("project B missing own screenshot messages")
	}
	for _, m := range d.Session(sB.ID).Messages {
		if strings.Contains(p05MessageText(m), "local") {
			t.Fatalf("unexpected synthetic text in project B message: %q", p05MessageText(m))
		}
	}
	// 项目 B 的选中仍保留自己的文件。
	if qB2, _ := a.QueryProjectTools(pB.ID); qB2.Files.Selected != "project/project-2/docs/notes.md" {
		t.Errorf("project B selected after switching = %q", qB2.Files.Selected)
	}
}

func TestProjectToolsPersistIsolationAndNoTerminalInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project-tools.json")
	a, ws := wsTestAttach(t, path)
	d := a.Demo()
	pA, sA := p141CreateProject(t, d, "项目 A", "owner/Project-A")

	// 项目 A：浏览器历史、视口、截屏目标、终端标签和文件选择。
	p141OpenProject(t, a, sA.ID)
	stA := p05StateFor(a)
	if !stA.navigate(1) || !stA.back() || !stA.navigate(2) {
		t.Fatal("project A browser navigation failed")
	}
	stA.setMobile(true)
	p05Screenshot(a, stA)
	stTermA := p09StateOf(a)
	p09NewTerminal(stTermA)
	term := stTermA.activeTerm()
	p09InsertText(stTermA, "typed-secret-command")
	stTermA.activeTerm().input = "typed-secret-command"
	term.preedit = "secret-preedit"
	p09Enter(stTermA)
	p10StateFor(a)
	p10SelectFile(p10StateFor(a), "project/project-1/docs/notes.md")
	p10ToggleFold(p10StateFor(a), "project/project-1/docs/notes.md")
	// 项目 B 用另一套现场，验证恢复后不串。
	pB, sB := p141CreateProject(t, d, "项目 B", "owner/Project-B")
	p141OpenProject(t, a, sB.ID)
	stB05 := p05StateFor(a)
	if !stB05.navigate(1) {
		t.Fatal("project B browser navigation failed")
	}
	p10SelectFile(p10StateFor(a), "project/project-2/src/main.go")

	// 默认项目也保存自己的现场。
	if !a.SwitchProjectTools(ContactBotID) {
		t.Fatal("switch to default project failed")
	}
	if !p05StateFor(a).navigate(1) {
		t.Fatal("default project browser navigation failed")
	}
	p09NewTerminal(p09StateOf(a))
	p10SelectFile(p10StateFor(a), "ui/tone/pager.tsx")

	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	raw := string(wsTestReadBytes(t, path))
	for _, secret := range []string{"typed-secret-command", "secret-preedit", "systemctl"} {
		if strings.Contains(raw, secret) {
			t.Errorf("workspace file leaked terminal content %q", secret)
		}
	}
	if !strings.Contains(raw, "projectTools") {
		t.Errorf("workspace file missing projectTools extension")
	}

	// --- 重启恢复 ---
	a2, ws2 := wsTestAttach(t, path)
	if st := ws2.Status(); st.LastError != "" || st.ReadOnly {
		t.Fatalf("restart workspace status = %+v", st)
	}
	qA, ok := a2.QueryProjectTools(pA.ID)
	if !ok {
		t.Fatal("restart lost project A")
	}
	if qA.Browser.RouteIndex != 2 || !qA.Browser.Mobile || qA.Browser.Shots != 1 ||
		qA.Browser.ScreenshotTarget != sA.ID || len(qA.Browser.History) != 2 {
		t.Fatalf("restart project A browser = %+v", qA.Browser)
	}
	if len(qA.Terminal.Tabs) != 2 || qA.Terminal.Active != 1 ||
		qA.Terminal.Tabs[1].Label != "local · zsh" {
		t.Fatalf("restart project A terminal tabs = %+v", qA.Terminal)
	}
	if qA.Files.Selected != "project/project-1/docs/notes.md" ||
		qA.Files.Expanded != "project/project-1/docs/notes.md" {
		t.Fatalf("restart project A files = %+v", qA.Files)
	}
	// 恢复后的终端标签不含任何输入或屏幕内容。
	p141OpenProject(t, a2, sA.ID)
	termA := p09StateOf(a2).activeTerm()
	if termA == nil || termA.input != "" || termA.preedit != "" || len(termA.lines) != 0 {
		t.Fatalf("restored terminal kept input or lines: %+v", termA)
	}
	// 项目 B 的现场独立恢复。
	qB, ok := a2.QueryProjectTools(pB.ID)
	if !ok || qB.Browser.RouteIndex != 1 || qB.Browser.Mobile ||
		qB.Files.Selected != "project/project-2/src/main.go" || len(qB.Terminal.Tabs) != 1 {
		t.Fatalf("restart project B state = %+v ok=%v", qB, ok)
	}
	// 默认项目现场也独立。
	qD, _ := a2.QueryProjectTools(ContactBotID)
	if qD.Browser.RouteIndex != 1 || len(qD.Terminal.Tabs) != 2 ||
		qD.Files.Selected != "ui/tone/pager.tsx" {
		t.Fatalf("restart default project state = %+v", qD)
	}
	// 重启后截屏仍发回项目 A 自己的当前会话。
	qAS, _ := a2.QueryProjectTools(pA.ID)
	if qAS.Browser.ScreenshotTarget != sA.ID {
		t.Errorf("restart screenshot target = %q, want %q", qAS.Browser.ScreenshotTarget, sA.ID)
	}

	// --- 安全重置：恢复默认现场，旧项目不残留，注册不重复 ---
	if err := a2.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if _, ok := a2.QueryProjectTools(pA.ID); ok {
		t.Error("reset kept removed project A tool state")
	}
	qReset, ok := a2.QueryProjectTools(ContactBotID)
	if !ok {
		t.Fatal("reset lost default project")
	}
	if qReset.Browser.RouteIndex != 0 || qReset.Browser.Mobile || len(qReset.Browser.History) != 1 ||
		len(qReset.Terminal.Tabs) != 1 || qReset.Files.Selected != p10DefaultFile || qReset.Files.Scope != 0 {
		t.Fatalf("reset default project state = %+v", qReset)
	}
	if err := a2.WorkspaceStore().Flush(); err != nil {
		t.Fatalf("flush after reset: %v", err)
	}
	a3, ws3 := wsTestAttach(t, path)
	if st := ws3.Status(); st.LastError != "" || st.ReadOnly {
		t.Fatalf("workspace after reset flush is not clean: %+v", st)
	}
	q3, ok := a3.QueryProjectTools(ContactBotID)
	if !ok || q3.Browser.RouteIndex != 0 || len(q3.Terminal.Tabs) != 1 {
		t.Fatalf("reload after reset = %+v ok=%v", q3, ok)
	}
}

func p141RenderP10Panel(a *App) *ui.Tester {
	return ui.NewTester(func() {
		c := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
		).Children(func() {
			ui.Dynamic(func() { p10PanelDraw(a) })
		})
	}, kitPaneWidth, 832)
}

func TestProjectToolsLocateTaskChangeChatAndReturn(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	a.startAt(1) // 原操作：01 Mio 会话 + 看板右栏
	pC, sC := p141CreateProject(t, d, "项目 C", "owner/Project-C")

	// 1) 任务 + 模拟执行变更定位到对应项目文件/Diff。
	task := d.CreateTaskFlow("整理项目 C 的工具现场", pC.ID, sC.ID)
	if task == nil || !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatalf("create/simulate task failed: %+v", task)
	}
	rec := d.CurrentExecution(task.ID)
	if rec == nil || len(rec.Files) == 0 {
		t.Fatalf("simulated execution has no files: %+v", rec)
	}
	simPath := rec.Files[0].Path
	if !a.LocateTaskChange(task.ID, rec.Round, simPath) {
		t.Fatal("LocateTaskChange failed")
	}
	if route, ok := a.SessionRoute(sC.ID); !ok || a.Page() != route {
		t.Fatalf("locate task change page=%d, want session route %d", a.Page(), route)
	}
	if d.SessionID != sC.ID || a.ProjectToolsProjectID() != pC.ID || a.CurrentSessionID() != sC.ID {
		t.Fatalf("locate task change: page=%d session=%q current=%q project=%q",
			a.Page(), d.SessionID, a.CurrentSessionID(), a.ProjectToolsProjectID())
	}
	info, ok := a.QueryProjectFile(pC.ID, simPath)
	if !ok || !info.Found || !info.Changed || !info.Selected || info.DiffLines == 0 {
		t.Fatalf("located task change file info = %+v ok=%v", info, ok)
	}
	tt := p141RenderP10Panel(a)
	if !tt.HasText(simPath) {
		t.Errorf("project C panel missing simulated file %q: %q", simPath, tt.Texts())
	}
	if tt.HasText("ui/tone/sidebar.css") || tt.HasText("变更 3") {
		t.Errorf("project C panel leaked default project files: %q", tt.Texts())
	}
	tt.Close()

	// 回到原操作：页面、会话、导航和右栏工具恢复，项目 C 现场保留。
	if !a.HasProjectToolOrigin() || !a.ReturnToOrigin() {
		t.Fatal("ReturnToOrigin failed")
	}
	if a.Page() != 1 || d.SessionID != SessionMioMain || d.Nav != NavChat ||
		d.Session(SessionMioMain).PaneTab != PaneBoard {
		t.Fatalf("origin not restored: page=%d session=%q nav=%q pane=%q",
			a.Page(), d.SessionID, d.Nav, d.Session(SessionMioMain).PaneTab)
	}
	if a.HasProjectToolOrigin() {
		t.Error("origin should be cleared after return")
	}
	if q, _ := a.QueryProjectTools(pC.ID); q.Files.Selected != simPath {
		t.Errorf("project C file state lost after return: %+v", q.Files)
	}

	// 任务文件定位（同一路径）与不存在的文件拒绝。
	if !a.LocateTaskFile(task.ID, simPath) {
		t.Fatal("LocateTaskFile failed")
	}
	if got := a.ProjectToolsProjectID(); got != pC.ID {
		t.Errorf("LocateTaskFile project = %q", got)
	}
	if a.LocateTaskFile(task.ID, "not/in/task.go") {
		t.Error("LocateTaskFile accepted a file the task never changed")
	}
	if !a.ReturnToOrigin() {
		t.Fatal("return after task file failed")
	}

	// 2) 聊天调用定位：默认项目统筹消息里的合成 edit_file 路径。
	if !a.LocateChatCall(SessionCoord, "m02-1", -1) {
		t.Fatal("LocateChatCall(m02-1) failed")
	}
	const chatPath = "ui/tone/styles/surface.css"
	qD, _ := a.QueryProjectTools(ContactBotID)
	if qD.Files.Selected != chatPath || qD.Files.Scope != 1 {
		t.Fatalf("chat locate project state = %+v", qD.Files)
	}
	info, ok = a.QueryProjectFile(ContactBotID, chatPath)
	if !ok || !info.Found || info.Changed || !info.Selected {
		t.Fatalf("chat located file info = %+v ok=%v", info, ok)
	}
	tt2 := p141RenderP10Panel(a)
	if !tt2.HasText(chatPath) {
		t.Errorf("chat located panel missing %q: %q", chatPath, tt2.Texts())
	}
	tt2.Close()
	// 路径没有出现在会话里时拒绝定位。
	if a.LocateChatFile(SessionBotMain, "ui/tone/not-mentioned.css") {
		t.Error("LocateChatFile accepted an unreferenced path")
	}
	if !a.ReturnToOrigin() {
		t.Fatal("return after chat locate failed")
	}

	// 3) 默认项目任务 #12 定位到已有 Diff 文件。
	if !a.LocateTaskFile("#12", "ui/tone/pager.tsx") {
		t.Fatal("LocateTaskFile(#12, pager) failed")
	}
	if info, ok := a.QueryProjectFile(ContactBotID, "ui/tone/pager.tsx"); !ok || !info.Selected || !info.Changed {
		t.Fatalf("#12 pager info = %+v ok=%v", info, ok)
	}
	if !a.ReturnToOrigin() {
		t.Fatal("return after #12 locate failed")
	}

	// 4) 直接打开项目文件：任意合成路径加入该项目自己的全部文件列表。
	const customPath = "project/project-1/custom/notes.go"
	if !a.OpenProjectFile(pC.ID, customPath) {
		t.Fatal("OpenProjectFile(project C custom path) failed")
	}
	qC, _ := a.QueryProjectTools(pC.ID)
	if qC.Files.Selected != customPath || qC.Files.Scope != 1 {
		t.Fatalf("open custom project file = %+v", qC.Files)
	}
	foundExtra := false
	for _, p := range qC.Files.ExtraPaths {
		if p == customPath {
			foundExtra = true
		}
	}
	if !foundExtra {
		t.Errorf("custom path not added to project C extras: %+v", qC.Files.ExtraPaths)
	}
	qD2, _ := a.QueryProjectTools(ContactBotID)
	for _, p := range qD2.Files.ExtraPaths {
		if p == customPath {
			t.Error("custom path leaked into default project")
		}
	}
	if !a.ReturnToOrigin() {
		t.Fatal("return after open project file failed")
	}

	// 5) 切换项目工具现场保留各自状态。
	if !a.SwitchProjectTools(pC.ID) {
		t.Fatal("SwitchProjectTools(project C) failed")
	}
	if a.ProjectToolsProjectID() != pC.ID || qD2.Files.Selected == customPath {
		t.Fatalf("switch project tools failed: project=%q", a.ProjectToolsProjectID())
	}
}

func TestProjectToolsRealTaskDetailEntryOpensDiffAndReturns(t *testing.T) {
	a := NewApp()
	a.startAt(11)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 14, 0, 0, time.Local),
	})
	defer tt.Close()
	if !tt.HasText("改动文件（3）") {
		t.Fatalf("task detail panel missing files: %q", tt.Texts())
	}
	if err := tt.Click("ui/tone/pager.tsx"); err != nil {
		t.Fatalf("click task detail file row: %v", err)
	}
	tt.Frame()
	if info, ok := a.QueryProjectFile(ContactBotID, "ui/tone/pager.tsx"); !ok || !info.Selected || !info.Changed {
		t.Fatalf("task detail file click did not locate Diff: %+v ok=%v", info, ok)
	}
	if !tt.HasText("ui/tone/pager.tsx") || !tt.HasText("返回原操作") {
		t.Fatalf("files panel after task detail click: %q", tt.Texts())
	}
	if err := tt.Click("返回原操作"); err != nil {
		t.Fatalf("click 返回原操作: %v", err)
	}
	tt.Frame()
	if a.Page() != 11 || a.Demo().ActiveTask() == nil || a.Demo().ActiveTask().ID != "#12" {
		t.Fatalf("return from task detail file: page=%d task=%+v", a.Page(), a.Demo().ActiveTask())
	}

	// 项目 C 的模拟执行改动也能从任务详情改动文件列表点开并在返回后保留任务。
	d := a.Demo()
	pC, sC := p141CreateProject(t, d, "项目 C", "owner/Project-C")
	task := d.CreateTaskFlow("整理项目 C 的工具现场", pC.ID, sC.ID)
	if task == nil || !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatalf("create/simulate task failed")
	}
	rec := d.CurrentExecution(task.ID)
	simPath := rec.Files[0].Path
	if !d.OpenTask(task.ID) {
		t.Fatal("OpenTask failed")
	}
	tt.Frame()
	if !tt.HasText(simPath) {
		t.Fatalf("project C task detail missing simulated file %q: %q", simPath, tt.Texts())
	}
	if err := tt.Click(simPath); err != nil {
		t.Fatalf("click project C task file: %v", err)
	}
	tt.Frame()
	if a.ProjectToolsProjectID() != pC.ID || a.CurrentSessionID() != sC.ID {
		t.Fatalf("project C task file click: page=%d current=%q project=%q",
			a.Page(), a.CurrentSessionID(), a.ProjectToolsProjectID())
	}
	if info, ok := a.QueryProjectFile(pC.ID, simPath); !ok || !info.Selected || !info.Changed {
		t.Fatalf("project C task file not located: %+v ok=%v", info, ok)
	}
	if err := tt.Click("返回原操作"); err != nil {
		t.Fatalf("click return from project C file: %v", err)
	}
	tt.Frame()
	if a.Page() != 11 || d.ActiveTask() == nil || d.ActiveTask().ID != task.ID {
		t.Fatalf("return to project C task failed: page=%d task=%+v", a.Page(), d.ActiveTask())
	}
}

func TestProjectToolsRealChatEntryOpensDiffAndReturns(t *testing.T) {
	// 02 页统筹聊天的 edit_file 调用块。
	a := NewApp()
	a.startAt(2)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local),
	})
	defer tt.Close()
	if !tt.HasText("edit_file · ui/tone/styles/surface.css") {
		t.Fatalf("coord chat tool block missing: %q", tt.Texts())
	}
	if err := tt.Click("查看 Diff"); err != nil {
		t.Fatalf("click chat 查看 Diff: %v", err)
	}
	tt.Frame()
	if a.Page() != 2 || a.CurrentSessionID() != SessionCoord || a.ProjectToolsProjectID() != ContactBotID {
		t.Fatalf("chat call locate page=%d current=%q project=%q",
			a.Page(), a.CurrentSessionID(), a.ProjectToolsProjectID())
	}
	if info, ok := a.QueryProjectFile(ContactBotID, "ui/tone/styles/surface.css"); !ok || !info.Selected {
		t.Fatalf("chat call file not located: %+v ok=%v", info, ok)
	}
	if !tt.HasText("ui/tone/styles/surface.css") || !tt.HasText("返回原操作") {
		t.Errorf("located Diff panel missing path/return: %q", tt.Texts())
	}
	if err := tt.Click("返回原操作"); err != nil {
		t.Fatalf("click 返回原操作 after chat call: %v", err)
	}
	tt.Frame()
	if a.Page() != 2 || a.Demo().SessionID != SessionCoord ||
		!tt.HasText("edit_file · ui/tone/styles/surface.css") {
		t.Fatalf("return to coord chat failed: page=%d session=%q", a.Page(), a.Demo().SessionID)
	}

	// 01 页 Mio 聊天的 read_file 调用弹层。
	b := NewApp()
	b.startAt(1)
	tt2 := ui.NewTesterWith(b.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local),
	})
	defer tt2.Close()
	if err := tt2.Click("read_file · ui/tone/sidebar.css"); err != nil {
		t.Fatalf("open Mio tool call popover: %v", err)
	}
	if err := tt2.Click("查看 Diff"); err != nil {
		t.Fatalf("click Mio 查看 Diff: %v", err)
	}
	tt2.Frame()
	if b.Page() != 1 || b.CurrentSessionID() != SessionMioMain || b.ProjectToolsProjectID() != ContactBotID {
		t.Fatalf("Mio chat locate page=%d current=%q project=%q", b.Page(), b.CurrentSessionID(), b.ProjectToolsProjectID())
	}
	if info, ok := b.QueryProjectFile(ContactBotID, "ui/tone/sidebar.css"); !ok || !info.Selected || !info.Changed {
		t.Fatalf("Mio chat file not located: %+v ok=%v", info, ok)
	}
	if !tt2.HasText("ui/tone/sidebar.css") || !tt2.HasText("返回原操作") {
		t.Errorf("Mio located Diff panel missing path/return: %q", tt2.Texts())
	}
	if err := tt2.Click("返回原操作"); err != nil {
		t.Fatalf("click 返回原操作 after Mio chat call: %v", err)
	}
	tt2.Frame()
	if b.Page() != 1 || b.Demo().SessionID != SessionMioMain {
		t.Fatalf("return to Mio chat failed: page=%d session=%q", b.Page(), b.Demo().SessionID)
	}
}

func TestProjectToolsNewAndOriginalProjectSwitchAndReturn(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	a.startAt(1)
	pC, sC := p141CreateProject(t, d, "项目 C", "owner/Project-C")
	if !a.OpenProjectMain(pC.ID) {
		t.Fatal("OpenProjectMain(project C) failed")
	}
	if a.CurrentSessionID() != sC.ID {
		t.Fatalf("current session = %q, want %q", a.CurrentSessionID(), sC.ID)
	}
	stC := p05StateFor(a)
	if !stC.navigate(2) {
		t.Fatal("setup project C browser failed")
	}
	stC.setMobile(true)
	p05Screenshot(a, stC)
	p10SelectFile(p10StateFor(a), "project/project-1/src/main.go")

	// 切回原工程：默认项目现场不受新建项目影响。
	if !a.OpenProjectMain(ContactBotID) {
		t.Fatal("OpenProjectMain(roamblocks) failed")
	}
	if a.ProjectToolsProjectID() != ContactBotID || a.CurrentSessionID() != SessionBotMain {
		t.Fatalf("back to original project: current=%q project=%q", a.CurrentSessionID(), a.ProjectToolsProjectID())
	}
	qD, _ := a.QueryProjectTools(ContactBotID)
	if qD.Browser.RouteIndex != 0 || qD.Browser.Mobile || qD.Browser.Shots != 0 {
		t.Fatalf("original project browser polluted by new project: %+v", qD.Browser)
	}
	if !p05StateFor(a).navigate(1) {
		t.Fatal("original project browser navigation failed")
	}
	p09NewTerminal(p09StateOf(a))
	p10SelectFile(p10StateFor(a), "ui/tone/pager.tsx")
	if !a.LocateTaskFile("#12", "ui/tone/pager.tsx") {
		t.Fatal("original project task locate failed")
	}
	if a.ProjectToolsProjectID() != ContactBotID {
		t.Fatalf("original project task locate project=%q", a.ProjectToolsProjectID())
	}
	originPage := a.Page()
	originSession := a.CurrentSessionID()
	if !a.ReturnToOrigin() {
		t.Fatal("original project return failed")
	}
	if a.Page() != originPage || a.CurrentSessionID() != originSession {
		t.Fatalf("original project return: page=%d current=%q, want %d/%q",
			a.Page(), a.CurrentSessionID(), originPage, originSession)
	}
	// 再从原工程切回新项目：新项目现场独立保留，并可从其模拟改动返回。
	if !a.SwitchProjectTools(pC.ID) {
		t.Fatal("switch back to project C failed")
	}
	qC, _ := a.QueryProjectTools(pC.ID)
	if qC.Browser.RouteIndex != 2 || !qC.Browser.Mobile || qC.Browser.Shots != 1 ||
		qC.Files.Selected != "project/project-1/src/main.go" {
		t.Fatalf("project C state after round trip = %+v", qC)
	}
	qD2, _ := a.QueryProjectTools(ContactBotID)
	if len(qD2.Terminal.Tabs) != 2 || qD2.Files.Selected != "ui/tone/pager.tsx" ||
		qD2.Browser.RouteIndex != 1 || qD2.Browser.Mobile {
		t.Fatalf("original project state after round trip = %+v", qD2)
	}
	// 新建项目内的任务变更定位后在文件面板点「返回原操作」回到原会话。
	task := d.CreateTaskFlow("项目 C 双向切换", pC.ID, sC.ID)
	if task == nil || !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatal("create/simulate project C task failed")
	}
	rec := d.CurrentExecution(task.ID)
	if rec == nil || len(rec.Files) == 0 {
		t.Fatal("project C execution has no files")
	}
	if !a.OpenProjectMain(pC.ID) {
		t.Fatal("reopen project C main failed")
	}
	if !a.LocateTaskChange(task.ID, rec.Round, rec.Files[0].Path) {
		t.Fatal("project C task change locate failed")
	}
	if info, ok := a.QueryProjectFile(pC.ID, rec.Files[0].Path); !ok || !info.Selected || !info.Changed {
		t.Fatalf("project C located change = %+v ok=%v", info, ok)
	}
	tt := p141RenderP10Panel(a)
	if !tt.HasText(rec.Files[0].Path) || tt.HasText("ui/tone/sidebar.css") {
		t.Errorf("project C diff panel content wrong: %q", tt.Texts())
	}
	tt.Close()
	if !a.ReturnToOrigin() {
		t.Fatal("return from project C locate failed")
	}
	if a.CurrentSessionID() != sC.ID || a.ProjectToolsProjectID() != pC.ID {
		t.Fatalf("return from project C locate session=%q project=%q", a.CurrentSessionID(), a.ProjectToolsProjectID())
	}
	if qD3, _ := a.QueryProjectTools(ContactBotID); qD3.Files.Selected != "ui/tone/pager.tsx" ||
		len(qD3.Terminal.Tabs) != 2 {
		t.Fatalf("original project state changed by project C locate: %+v", qD3)
	}
}

func TestProjectToolsNarrowChatLocateOpensSheetAndReturnCloses(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 390, 480)
	defer tt.Close()
	d := a.Demo()
	if !d.SetDraft(SessionCoord, "统筹窄窗草稿") {
		t.Fatal("set coord draft failed")
	}
	tt.Frame()

	// 真实窄窗路径：抽屉 → 统筹会话。
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	tt.Frame()
	if err := tt.Click("统筹"); err != nil {
		t.Fatalf("open coord session from drawer: %v", err)
	}
	tt.Frame()
	if a.Page() != 2 || a.CurrentSessionID() != SessionCoord {
		t.Fatalf("coord session not open: page=%d current=%q", a.Page(), a.CurrentSessionID())
	}
	// 滚动会话找到 edit_file 的「查看 Diff」入口并实际点击。
	tt.Scroll(ui.Point{X: 195, Y: 220}, 0, -360)
	tt.Frame()
	if err := tt.Click("查看 Diff"); err != nil {
		t.Fatalf("click narrow chat 查看 Diff: %v (texts %q)", err, tt.Texts())
	}
	tt.Frame()
	if !shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("narrow locate did not open tool sheet: sheet=%v drawer=%v",
			shellStateFor(a).toolViewOpen.Peek(), a.DrawerOpen())
	}
	if a.Page() != 2 || a.CurrentSessionID() != SessionCoord || d.Session(SessionCoord).PaneTab != PaneFiles {
		t.Fatalf("narrow locate context wrong: page=%d current=%q pane=%q",
			a.Page(), a.CurrentSessionID(), d.Session(SessionCoord).PaneTab)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 文件"); !ok {
		t.Fatalf("narrow tool sheet dialog title missing 文件: %q", tt.Texts())
	}
	for _, want := range []string{"ui/tone/styles/surface.css", "返回原操作"} {
		if !tt.HasText(want) {
			t.Errorf("narrow file sheet missing %q: %q", want, tt.Texts())
		}
	}
	if info, ok := a.QueryProjectFile(ContactBotID, "ui/tone/styles/surface.css"); !ok || !info.Selected {
		t.Fatalf("narrow locate file not selected: %+v ok=%v", info, ok)
	}
	// 点击文件面板里的「返回原操作」：关闭浮层并恢复原会话、右栏工具和草稿。
	if err := tt.Click("返回原操作"); err != nil {
		t.Fatalf("click 返回原操作 in narrow sheet: %v", err)
	}
	tt.Frame()
	if shellStateFor(a).toolViewOpen.Peek() || a.DrawerOpen() {
		t.Fatalf("return should close narrow sheet/drawer: sheet=%v drawer=%v",
			shellStateFor(a).toolViewOpen.Peek(), a.DrawerOpen())
	}
	if a.Page() != 2 || a.CurrentSessionID() != SessionCoord ||
		d.Session(SessionCoord).PaneTab != PaneHistory {
		t.Fatalf("return did not restore narrow context: page=%d current=%q pane=%q",
			a.Page(), a.CurrentSessionID(), d.Session(SessionCoord).PaneTab)
	}
	if got := d.Draft(SessionCoord); got != "统筹窄窗草稿" {
		t.Errorf("narrow return lost draft: %q", got)
	}
	if !tt.HasText("edit_file · ui/tone/styles/surface.css") {
		t.Errorf("coord chat not restored after narrow return: %q", tt.Texts())
	}
	// 返回后仍可再次打开窄窗工具浮层看到定位保留在现场的文件。
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 文件"); ok {
		t.Error("narrow sheet stayed mounted after return")
	}
}

func TestProjectToolsWideCollapsedPaneReopensAndReturnRestores(t *testing.T) {
	a := NewApp()
	a.startAt(2)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local),
	})
	defer tt.Close()
	d := a.Demo()
	if d.Session(SessionCoord).PaneTab != PaneHistory {
		t.Fatalf("coord initial pane = %q", d.Session(SessionCoord).PaneTab)
	}
	if err := tt.Click("收起右栏"); err == nil {
		// Some layouts name the close control differently; fall back to the
		// public shell toggle the button calls.
	} else {
		a.TogglePanel()
	}
	tt.Frame()
	if a.PanelOpen() {
		a.TogglePanel()
		tt.Frame()
	}
	if a.PanelOpen() {
		t.Fatal("right pane did not collapse before locate")
	}
	if err := tt.Click("查看 Diff"); err != nil {
		t.Fatalf("click 查看 Diff with collapsed pane: %v", err)
	}
	tt.Frame()
	if !a.PanelOpen() {
		t.Fatal("locate should reopen the wide right pane")
	}
	if !tt.HasText("ui/tone/styles/surface.css") || !tt.HasText("返回原操作") {
		t.Fatalf("wide file panel missing after locate with collapsed pane: %q", tt.Texts())
	}
	if err := tt.Click("返回原操作"); err != nil {
		t.Fatalf("click return after wide collapsed pane locate: %v", err)
	}
	tt.Frame()
	if a.PanelOpen() {
		t.Error("return should restore the collapsed right pane state")
	}
	if a.Page() != 2 || a.CurrentSessionID() != SessionCoord ||
		d.Session(SessionCoord).PaneTab != PaneHistory {
		t.Fatalf("return did not restore wide context: page=%d current=%q pane=%q",
			a.Page(), a.CurrentSessionID(), d.Session(SessionCoord).PaneTab)
	}
}

// TestProjectToolsCapture141 writes the issue #141 screenshot when
// MIO_CAPTURE_141 names the output path. It renders a real 1440×900 shell with
// synthetic project C and its simulated change located in the file panel.
func TestProjectToolsCapture141(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_141")
	if out == "" {
		t.Skip("set MIO_CAPTURE_141=<path.png> to write the issue #141 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 14, 0, 0, time.Local),
	})
	defer tt.Close()
	d := a.Demo()
	pC, sC := p141CreateProject(t, d, "项目 C", "owner/Project-C")
	task := d.CreateTaskFlow("整理项目 C 的工具现场", pC.ID, sC.ID)
	if task == nil || !d.StartTask(task.ID) || !d.SimulateTaskExecution(task.ID) {
		t.Fatalf("create/simulate task failed")
	}
	rec := d.CurrentExecution(task.ID)
	if rec == nil || len(rec.Files) == 0 {
		t.Fatalf("simulated execution has no files")
	}
	if !a.LocateTaskChange(task.ID, rec.Round, rec.Files[0].Path) {
		t.Fatal("LocateTaskChange failed")
	}
	tt.Frame()
	if !tt.HasText(rec.Files[0].Path) || tt.HasText("ui/tone/sidebar.css") {
		t.Fatalf("capture not showing project C simulated file: %q", tt.Texts())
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
