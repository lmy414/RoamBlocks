package main

// #146 · 全局命令面板：原位打开、全对象搜索、稳定 ID 定位、快捷命令、
// 全局命令注册表、取消保留焦点与窄窗抽屉。
// 全部使用 NewApp 的本地模拟状态和 ui.NewTester 离屏渲染，不读写用户文件。

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func cpCheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once outside bindings: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("effects that read no signal: %v", st)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signal writes inside bindings: %v", w)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("stores written outside setters: %v", sw)
	}
}

func cpHasEntry(entries []p08Entry, id string) bool {
	for _, e := range entries {
		if e.id == id {
			return true
		}
	}
	return false
}

func cpOpenInPlace(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	before := a.Page()
	histBefore := len(a.history)
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != before {
		t.Fatalf("Ctrl+K changed page %d -> %d", before, a.Page())
	}
	if len(a.history) != histBefore {
		t.Fatalf("Ctrl+K changed back history %v -> %v", histBefore, a.history)
	}
	if !tt.Focused(p08SearchLabel) {
		t.Fatal("Ctrl+K did not focus the in-place command search")
	}
	if _, ok := tt.Find("命令面板"); !ok {
		t.Fatal("Ctrl+K did not open the command palette")
	}
}

func cpTypeEnter(tt *ui.Tester, query string) {
	tt.Type(query)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

// TestCommandPaletteInPlaceFocusAndDrawer checks Ctrl+K opens above the current
// view without changing page/history, and Esc, scrim click or Ctrl+K restores
// the previous focus and keeps the narrow drawer open.
func TestCommandPaletteInPlaceFocusAndDrawer(t *testing.T) {
	a := NewApp()
	tt := p08NewTester(t, a, 1440, 900)
	defer tt.Close()
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tt.Type("原位草稿")
	tt.Frame()
	cpOpenInPlace(t, a, tt)
	if !tt.HasText("原位草稿") {
		t.Error("composer draft disappeared while palette was open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("命令面板"); ok {
		t.Error("Esc did not close the in-place palette")
	}
	if a.Page() != 1 || len(a.history) != 0 {
		t.Errorf("Esc changed page/history: page=%d history=%v", a.Page(), a.history)
	}
	if !tt.Focused("消息") {
		t.Error("Esc did not restore composer focus")
	}
	if !tt.HasText("原位草稿") {
		t.Error("composer draft changed after cancel")
	}

	// Scrim click also closes in place and restores the same focus.
	cpOpenInPlace(t, a, tt)
	tt.ClickAt(ui.Point{X: 20, Y: 300})
	tt.Frame()
	if a.Page() != 1 || !tt.Focused("消息") {
		t.Errorf("scrim cancel: page=%d focused=%v", a.Page(), tt.Focused("消息"))
	}
	if _, ok := tt.Find("命令面板"); ok {
		t.Error("scrim click did not close the palette")
	}

	// Ctrl+K toggles the palette closed and restores focus.
	cpOpenInPlace(t, a, tt)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != 1 || !tt.Focused("消息") {
		t.Errorf("Ctrl+K toggle: page=%d focused=%v", a.Page(), tt.Focused("消息"))
	}
	if _, ok := tt.Find("命令面板"); ok {
		t.Error("second Ctrl+K did not close the palette")
	}

	// Narrow window: open the drawer, focus a drawer control, then Ctrl+K
	// opens above it; Esc closes the palette and the drawer stays open with
	// the previous focus restored.
	narrow := NewApp()
	tn := p08NewTester(t, narrow, 390, 844)
	defer tn.Close()
	tn.Frame()
	if err := tn.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	tn.Frame()
	if !narrow.DrawerOpen() {
		t.Fatal("narrow drawer did not open")
	}
	if err := tn.Focus("关闭菜单"); err != nil {
		t.Fatalf("focus drawer control: %v", err)
	}
	tn.Frame()
	cpOpenInPlace(t, narrow, tn)
	if !narrow.DrawerOpen() {
		t.Error("opening the palette closed the narrow drawer")
	}
	tn.Key(0, ui.KeyEscape)
	tn.Frame()
	if !narrow.DrawerOpen() {
		t.Error("cancelling the palette closed the narrow drawer")
	}
	if _, ok := tn.Find("命令面板"); ok {
		t.Error("palette stayed open after Esc over drawer")
	}
	if !tn.Focused("关闭菜单") {
		t.Error("Esc over drawer did not restore the drawer control focus")
	}
	// Ctrl+K also works on page 18, which draws its own window without the shell,
	// and Esc returns to page 18 without changing its state.
	p18 := NewApp()
	p18.startAt(18)
	t18 := p08NewTester(t, p18, 1440, 900)
	defer t18.Close()
	cpOpenInPlace(t, p18, t18)
	t18.Key(0, ui.KeyEscape)
	t18.Frame()
	if p18.Page() != 18 || len(p18.history) != 0 {
		t.Errorf("page 18 cancel: page=%d history=%v", p18.Page(), p18.history)
	}
	cpCheckClean(t, tt)
	cpCheckClean(t, tn)
	cpCheckClean(t, t18)
}

// TestCommandPaletteCatalogCoversAllObjectKinds checks every required object
// kind is searchable with a stable ID, both in the current project and for a
// newly created project Bot.
func TestCommandPaletteCatalogCoversAllObjectKinds(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	contact, err := d.CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan"))
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	pid := contact.ID
	main := d.PrimarySession(pid)
	if main == nil {
		t.Fatal("new project main session missing")
	}
	if task := d.CreateTaskFlow("云杉验收任务", pid, main.ID); task == nil {
		t.Fatal("CreateTaskFlow failed")
	}
	entries := p08Entries(a)
	for _, want := range []string{
		"bot:mio", "bot:" + ContactBotID, "bot:" + pid,
		"session:" + SessionMioMain, "session:" + SessionCoord, "session:" + main.ID,
		"task:#12", "task:#14",
		"file:" + ContactBotID + ":ui/tone/sidebar.css",
		"file:" + pid + ":project/" + pid + "/src/main.go",
		"memory:mem-01", "memory:mem-14",
		"plan:plan-build", "plan:plan-weekly",
		"setting:roles", "setting:providers", "setting:nodes", "setting:prefs", "setting:owner",
		"cmd:new-bot", "cmd:new-task", "cmd:new-plan", "cmd:new-memory",
		"cmd:tool-board", "cmd:tool-history", "cmd:tool-browser", "cmd:tool-terminal", "cmd:tool-files",
		"cmd:theme", "page:01", "page:18",
	} {
		if !cpHasEntry(entries, want) {
			t.Errorf("catalog missing %q", want)
		}
	}
	cases := []struct {
		query string
		want  string
	}{
		{"云杉工程组", "bot:" + pid},
		{"独立审查 · #14", "session:" + SessionReview},
		{"#14", "task:#14"},
		{"ui/tone/sidebar.css", "file:" + ContactBotID + ":ui/tone/sidebar.css"},
		{"src/main.go", "file:" + pid + ":project/" + pid + "/src/main.go"},
		{"默认深色无框极简风格", "memory:mem-01"},
		{"每日构建与依赖检查", "plan:plan-build"},
		{"主题", "setting:prefs"},
		{"节点", "setting:nodes"},
		{"模型：Claude Opus 4", "model:Claude Opus 4"},
		{"主题与外观设置", "cmd:theme"},
	}
	for _, c := range cases {
		res := p08Results(a, c.query)
		found := false
		for _, e := range res {
			if e.id == c.want {
				found = true
				break
			}
		}
		if !found {
			var ids []string
			for i, e := range res {
				if i < 8 {
					ids = append(ids, e.id)
				}
			}
			t.Errorf("query %q did not reach %s; first results %v", c.query, c.want, ids)
		}
	}
}

// TestCommandPaletteResultsUpdateLive checks results follow Demo changes while
// the palette stays open.
func TestCommandPaletteResultsUpdateLive(t *testing.T) {
	a := NewApp()
	tt := p08NewTester(t, a, 1440, 900)
	defer tt.Close()
	cpOpenInPlace(t, a, tt)

	// New project Bot appears and follows rename.
	tt.Type("云杉")
	tt.Frame()
	if tt.HasText("云杉工程组") {
		t.Fatal("unexpected project before creation")
	}
	d := a.Demo()
	contact, err := d.CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan"))
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	tt.Frame()
	if !tt.HasText("云杉工程组") {
		t.Errorf("new Bot did not appear in open palette: %q", tt.Texts())
	}
	if err := d.RenameProject(contact.ID, "云杉二组"); err != nil {
		t.Fatalf("RenameProject: %v", err)
	}
	tt.Frame()
	if !tt.HasText("云杉二组") || tt.HasText("云杉工程组") {
		t.Errorf("renamed Bot did not update in open palette: %q", tt.Texts())
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteMemoryAndPlanLiveUpdates checks updates from the memory and
// schedule stores refresh the palette results without reopening it.
func TestCommandPaletteMemoryAndPlanLiveUpdates(t *testing.T) {
	a := NewApp()
	tt := p08NewTester(t, a, 1440, 900)
	defer tt.Close()
	cpOpenInPlace(t, a, tt)
	tt.Type("动态记忆")
	tt.Frame()
	store := memoryStoreFor(a)
	m := store.Get("mem-01")
	if m == nil {
		t.Fatal("mem-01 missing")
	}
	oldTitle := m.Title
	m.Title = "动态记忆标题"
	store.Touch()
	tt.Frame()
	if !tt.HasText("动态记忆标题") {
		t.Errorf("renamed memory did not appear live: %q", tt.Texts())
	}
	m.Title = oldTitle
	store.Touch()
	tt.Frame()
	if tt.HasText("动态记忆标题") {
		t.Errorf("old memory title still shows after rename back: %q", tt.Texts())
	}

	// Schedule create while palette is open.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	cpOpenInPlace(t, a, tt)
	tt.Type("动态计划")
	tt.Frame()
	if len(p08Results(a, "动态计划")) != 0 {
		t.Fatalf("unexpected plan before creation: %+v", p08Results(a, "动态计划"))
	}
	sched := scheduleStoreFor(a)
	_, err := sched.CreatePlan("动态计划", scheduleKindRepeat, "0 8 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}
	tt.Frame()
	if len(p08Results(a, "动态计划")) == 0 || !tt.HasText("1 项结果") {
		t.Errorf("new plan did not appear live: results=%+v texts=%q", p08Results(a, "动态计划"), tt.Texts())
	}
}

// TestCommandPaletteLocatesStableObjects checks object actions open and select
// the matched object by stable ID: task, memory, plan (duplicate titles), file
// via #141 ProjectTools and settings pages.
func TestCommandPaletteLocatesStableObjects(t *testing.T) {
	// Task opens its detail page by ID even if its label changed.
	a := NewApp()
	tt := p08NewTester(t, a, 1440, 900)
	defer tt.Close()
	d := a.Demo()
	entry := p08FindEntry(t, p08Entries(a), "task:#14")
	if tk := d.Task("#14"); tk != nil {
		tk.Title = "标签改写后的任务"
		a.DemoChanged()
	}
	p08Execute(a, entry)
	tt.Frame()
	if a.Page() != 11 || d.TaskID != "#14" {
		t.Errorf("task locate: page=%d task=%q, want 11/#14", a.Page(), d.TaskID)
	}

	// Memory opens page 13 and selects the confirmed memory by ID.
	b := NewApp()
	tb := p08NewTester(t, b, 1440, 900)
	defer tb.Close()
	cpOpenInPlace(t, b, tb)
	cpTypeEnter(tb, "默认深色无框极简风格")
	if b.Page() != 13 || p13StateFor(b).selected.Peek() != "mem-01" {
		t.Errorf("memory locate: page=%d selected=%q, want 13/mem-01", b.Page(), p13StateFor(b).selected.Peek())
	}

	// Settings and theme commands open their target pages.
	c := NewApp()
	tc := p08NewTester(t, c, 1440, 900)
	defer tc.Close()
	cpOpenInPlace(t, c, tc)
	cpTypeEnter(tc, "主题与外观设置")
	if c.Page() != prefsPage {
		t.Errorf("theme command opened page %d, want %d", c.Page(), prefsPage)
	}
	cpOpenInPlace(t, c, tc)
	cpTypeEnter(tc, "服务器、节点与渠道")
	if c.Page() != 16 {
		t.Errorf("settings locate opened page %d, want 16", c.Page())
	}

	// File opens the project's Files tool with the selected file via the formal
	// #141 interface, and ReturnToOrigin restores the previous tool.
	f := NewApp()
	tf := p08NewTester(t, f, 1440, 900)
	defer tf.Close()
	if err := tf.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	cpOpenInPlace(t, f, tf)
	cpTypeEnter(tf, "ui/tone/pager.tsx")
	if f.Page() != 1 {
		t.Errorf("file locate changed main page to %d, want 1", f.Page())
	}
	info, ok := f.QueryProjectFile(ContactBotID, "ui/tone/pager.tsx")
	if !ok || !info.Selected {
		t.Errorf("file locate did not select pager.tsx: ok=%v info=%+v", ok, info)
	}
	if sess := f.Demo().Session(SessionMioMain); sess == nil || sess.PaneTab != PaneFiles {
		t.Errorf("file locate did not switch current session tool to files: %+v", sess)
	}
	if !f.HasProjectToolOrigin() {
		t.Error("file locate did not record origin")
	}
	if !f.ReturnToOrigin() {
		t.Fatal("ReturnToOrigin failed")
	}
	tf.Frame()
	if sess := f.Demo().Session(SessionMioMain); sess == nil || sess.PaneTab != PaneBoard {
		t.Errorf("ReturnToOrigin did not restore remembered tool: %+v", sess)
	}

	// A newly created project's file is found under its own stable project ID
	// and is not visible under the default project.
	g := NewApp()
	tg := p08NewTester(t, g, 1440, 900)
	defer tg.Close()
	contact, err := g.Demo().CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan"))
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if !g.OpenProjectMain(contact.ID) {
		t.Fatal("OpenProjectMain failed")
	}
	tg.Frame()
	path := "project/" + contact.ID + "/src/main.go"
	cpOpenInPlace(t, g, tg)
	cpTypeEnter(tg, path)
	if g.Page() != 5 {
		t.Errorf("project file locate changed page to %d, want 5", g.Page())
	}
	if info, ok := g.QueryProjectFile(contact.ID, path); !ok || !info.Selected {
		t.Errorf("project file not selected: ok=%v info=%+v", ok, info)
	}
	if _, ok := g.QueryProjectFile(ContactBotID, path); ok {
		t.Errorf("new project file leaked into default project")
	}
}

// TestCommandPalettePlanLocateByID creates two same-title plans and many rows
// above them, then chooses the lower result in the palette and checks page 06
// highlights and scrolls the exact plan ID into view.
func TestCommandPalettePlanLocateByID(t *testing.T) {
	a := NewApp()
	tt := p08NewTester(t, a, 1440, 900)
	defer tt.Close()
	sched := scheduleStoreFor(a)
	for i := 0; i < 10; i++ {
		title := fmt.Sprintf("填充计划 %02d", i+1)
		if _, err := sched.CreatePlan(title, scheduleKindRepeat, "0 7 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK); err != nil {
			t.Fatalf("filler plan %d: %v", i, err)
		}
	}
	first, err := sched.CreatePlan("同名巡检", scheduleKindRepeat, "10 9 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatalf("first duplicate plan: %v", err)
	}
	second, err := sched.CreatePlan("同名巡检", scheduleKindRepeat, "45 11 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatalf("second duplicate plan: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("duplicate plan IDs")
	}
	res := p08Results(a, "同名巡检")
	var ids []string
	for _, e := range res {
		if strings.HasPrefix(e.id, "plan:") {
			ids = append(ids, e.id)
		}
	}
	if len(ids) < 2 || ids[0] != "plan:"+first.ID || ids[1] != "plan:"+second.ID {
		t.Fatalf("duplicate plan results = %v, want %s then %s", ids, first.ID, second.ID)
	}
	cpOpenInPlace(t, a, tt)
	tt.Type("同名巡检")
	tt.Frame()
	if !tt.Checked("同名巡检") {
		t.Fatalf("first duplicate plan not selected initially: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 6 {
		t.Fatalf("plan command page = %d, want 6", a.Page())
	}
	st := p06StateOf(a)
	if got := st.focusPlanID.Peek(); got != second.ID {
		t.Fatalf("plan focus ID = %q, want %q (first=%q)", got, second.ID, first.ID)
	}
	// The selected plan's unique cron row must be scrolled inside the visible
	// plan list, not left below the fold.
	scroll, ok := tt.Find("计划与执行记录")
	if !ok {
		t.Fatal("plan scroll area missing")
	}
	rowText, ok := tt.Find("45 11 * * *")
	if !ok {
		t.Fatalf("selected plan row not rendered; texts %q", tt.Texts())
	}
	if rowText.Y < scroll.Y || rowText.Y+rowText.H > scroll.Y+scroll.H+1 {
		t.Errorf("selected plan row %+v outside visible scroll area %+v", rowText, scroll)
	}
	if _, ok := tt.Find("10 9 * * *"); !ok {
		t.Log("first duplicate row no longer rendered after scrolling away")
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteCommands checks the new, tool, model and theme commands and
// the global registry without changing unrelated sessions or drafts.
func TestCommandPaletteCommands(t *testing.T) {
	// 新建项目 Bot
	a := NewApp()
	ta := p08NewTester(t, a, 1440, 900)
	defer ta.Close()
	cpOpenInPlace(t, a, ta)
	cpTypeEnter(ta, "新建项目 Bot")
	if a.Page() != 12 || !p12StateOf(a).creating.Peek() {
		t.Errorf("new-bot command: page=%d creating=%v", a.Page(), p12StateOf(a).creating.Peek())
	}

	// 新建任务
	b := NewApp()
	tb := p08NewTester(t, b, 1440, 900)
	defer tb.Close()
	cpOpenInPlace(t, b, tb)
	cpTypeEnter(tb, "新建任务")
	if b.Page() != 4 || !p04StateOf(b).createOpen.Peek() {
		t.Errorf("new-task command: page=%d open=%v", b.Page(), p04StateOf(b).createOpen.Peek())
	}

	// 新建计划
	c := NewApp()
	tc := p08NewTester(t, c, 1440, 900)
	defer tc.Close()
	cpOpenInPlace(t, c, tc)
	cpTypeEnter(tc, "新建计划")
	if c.Page() != 6 || !p06StateOf(c).newOpen.Peek() {
		t.Errorf("new-plan command: page=%d open=%v", c.Page(), p06StateOf(c).newOpen.Peek())
	}

	// 新建记忆
	e := NewApp()
	te := p08NewTester(t, e, 1440, 900)
	defer te.Close()
	cpOpenInPlace(t, e, te)
	cpTypeEnter(te, "新建记忆")
	if e.Page() != 13 || !p13StateFor(e).addOpen.Peek() {
		t.Errorf("new-memory command: page=%d open=%v", e.Page(), p13StateFor(e).addOpen.Peek())
	}

	// Tool command switches current session tool in place and keeps draft/focus.
	f := NewApp()
	tf := p08NewTester(t, f, 1440, 900)
	defer tf.Close()
	if err := tf.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tf.Type("工具切换草稿")
	tf.Frame()
	cpOpenInPlace(t, f, tf)
	cpTypeEnter(tf, "工具：终端")
	if f.Page() != 1 {
		t.Errorf("tool command changed page to %d, want 1", f.Page())
	}
	if sess := f.Demo().Session(SessionMioMain); sess == nil || sess.PaneTab != PaneTerminal {
		t.Errorf("tool command did not switch current session terminal: %+v", sess)
	}
	if !tf.HasText("工具切换草稿") {
		t.Error("tool command lost composer draft")
	}

	// Model command sets only the current session's model; inherit restores it.
	g := NewApp()
	tg := p08NewTester(t, g, 1440, 900)
	defer tg.Close()
	cpOpenInPlace(t, g, tg)
	cpTypeEnter(tg, "模型：Claude Opus 4")
	got, _ := g.Demo().ResolveSessionModel(SessionMioMain)
	if got.Model != "Claude Opus 4" {
		t.Errorf("model command result = %q, want Claude Opus 4", got.Model)
	}
	if bot, _ := g.Demo().ResolveSessionModel(SessionBotMain); bot.Model == "Claude Opus 4" {
		t.Errorf("model command leaked to bot-main: %+v", bot)
	}
	if !g.Demo().SessionModelOverridden(SessionMioMain) {
		t.Error("model command did not set session override")
	}
	cpOpenInPlace(t, g, tg)
	cpTypeEnter(tg, "模型：恢复继承默认")
	if g.Demo().SessionModelOverridden(SessionMioMain) {
		t.Error("inherit command did not clear session override")
	}

	// Registered command appears, executes, and can be replaced in place.
	orderBefore := commandSnapshot()
	var hit int
	id := "cmd:test-146"
	unregisterCommand(id)
	defer unregisterCommand(id)
	registerCommand(paletteCommand{
		ID: id, Group: "命令 · 测试", Label: "测试全局命令", Meta: "临时", Icon: "check",
		Keywords: []string{"测试", "全局", "registry"},
		Run:      func(*App) { hit++ },
	})
	registerCommand(paletteCommand{
		ID: id, Label: "测试全局命令二", Keywords: []string{"替换"},
		Run: func(*App) { hit += 10 },
	})
	reg, ok := commandByID(id)
	if !ok || reg.Label != "测试全局命令二" || reg.Group != "命令" {
		t.Fatalf("replaced command = %+v ok=%v", reg, ok)
	}
	orderAfter := commandSnapshot()
	if len(orderAfter) != len(orderBefore)+1 {
		t.Errorf("registry order length = %d, want %d", len(orderAfter), len(orderBefore)+1)
	}
	h := NewApp()
	cp := p08Results(h, "测试全局命令二")
	if len(cp) == 0 || cp[0].id != id {
		t.Fatalf("registered command not searchable first: %+v", cp)
	}
	p08Execute(h, p08FindEntry(t, p08Entries(h), id))
	if hit != 10 {
		t.Errorf("registered command hit = %d, want 10", hit)
	}
	if unregisterCommand(id) != true {
		t.Error("unregisterCommand returned false for registered command")
	}
	if _, ok := commandByID(id); ok {
		t.Error("command still registered after unregister")
	}
}

// TestCommandPaletteCapture146 writes the native issue-146 screenshot when
// MIO_CAPTURE_146 is set: in-place palette over the board page with a live
// multi-kind search result, synthetic data only.
func TestCommandPaletteCapture146(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_146"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_146=<path.png> to write the issue 146 screenshot")
	}
	a := NewApp()
	a.startAt(4)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	defer tt.Close()
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("侧栏")
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if a.Page() != 4 || !tt.Focused(p08SearchLabel) {
		t.Fatalf("capture state: page=%d focused=%v", a.Page(), tt.Focused(p08SearchLabel))
	}
	img := tt.Image()
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatalf("create capture dir: %v", err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
	cpCheckClean(t, tt)
}
