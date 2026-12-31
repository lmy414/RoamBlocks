package main

// #146 复核：窄窗抽屉与命令面板的取消/成功语义。
// 取消（Esc 或再次 Ctrl+K）保留抽屉和焦点；成功执行对象或命令后收起遮挡的
// 抽屉，让任务详情、计划、会话和文件工具浮层实际可见；抽屉提供可点击的「搜索」。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func cpNarrowApp(t *testing.T, page int) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(page)
	tt := ui.NewTesterWith(a.View, 390, 480, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

func cpOpenNarrowDrawer(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("narrow drawer did not open")
	}
}

func cpCheckDrawerGone(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	if a.DrawerOpen() {
		t.Error("drawer stayed open after successful navigation")
	}
	if _, ok := tt.AccessNamed("关闭菜单"); ok {
		t.Error("drawer close button remains accessible after navigation")
	}
	if _, ok := tt.AccessNamed("本页详情 · 交付与检查"); ok {
		t.Error("drawer tool entry remains accessible after navigation")
	}
	if _, ok := tt.Find("命令面板"); ok {
		t.Error("command palette stayed open after successful activation")
	}
}

// TestCommandPaletteNarrowDrawerSearchEntry checks the drawer's clickable
// search row opens the palette above the drawer, cancel restores focus to it
// with the drawer still open, and closing the drawer returns to the page.
func TestCommandPaletteNarrowDrawerSearchEntry(t *testing.T) {
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	row, ok := tt.AccessByRole(ui.RoleButton, "搜索")
	if !ok {
		t.Fatalf("narrow drawer missing clickable 搜索 entry: %q", tt.Texts())
	}
	if row.Bounds.H < kitTouchHeight-0.5 {
		t.Errorf("drawer 搜索 entry height = %g, want >= %d", row.Bounds.H, kitTouchHeight)
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tt.Frame()
	if !tt.Focused(p08SearchLabel) {
		t.Fatalf("clicking drawer 搜索 did not focus the command search")
	}
	if _, ok := tt.Find("命令面板"); !ok {
		t.Fatal("clicking drawer 搜索 did not open the command palette")
	}
	if !a.DrawerOpen() {
		t.Error("opening the palette from drawer 搜索 closed the drawer")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("命令面板"); ok {
		t.Error("Esc did not close the palette")
	}
	if !a.DrawerOpen() {
		t.Error("cancelling the palette closed the narrow drawer")
	}
	if !tt.Focused("搜索") {
		t.Error("Esc did not restore focus to the drawer 搜索 entry")
	}
	// Closing the drawer after cancel returns to the visible page.
	if err := tt.Click("关闭菜单"); err != nil {
		t.Fatalf("close drawer: %v", err)
	}
	tt.Frame()
	if a.DrawerOpen() {
		t.Error("drawer did not close from 关闭菜单")
	}
	if _, ok := tt.AccessNamed("关闭菜单"); ok {
		t.Error("关闭菜单 stayed accessible after closing the drawer")
	}
	if _, ok := tt.AccessNamed("消息"); !ok {
		t.Error("page content is not accessible after closing the drawer")
	}

	// Settings pages also offer the drawer search entry.
	s, ts := cpNarrowApp(t, 7)
	cpOpenNarrowDrawer(t, s, ts)
	if _, ok := ts.AccessByRole(ui.RoleButton, "搜索"); !ok {
		t.Fatalf("settings drawer missing 搜索 entry: %q", ts.Texts())
	}
	if err := ts.Click("搜索"); err != nil {
		t.Fatalf("settings drawer 搜索: %v", err)
	}
	ts.Frame()
	if !ts.Focused(p08SearchLabel) {
		t.Error("settings drawer 搜索 did not focus the palette search")
	}
	ts.Key(0, ui.KeyEscape)
	ts.Frame()
	if !s.DrawerOpen() || !ts.Focused("搜索") {
		t.Error("cancel from settings drawer palette did not restore drawer search focus")
	}
	cpCheckClean(t, tt)
	cpCheckClean(t, ts)
}

// TestCommandPaletteNarrowTaskCrossPage shows the reported 390x480 flow:
// dialogue page drawer open, Ctrl+K search task 14, Down, Enter; the drawer
// closes and the task detail is actually visible.
func TestCommandPaletteNarrowTaskCrossPage(t *testing.T) {
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	if err := tt.Focus("关闭菜单"); err != nil {
		t.Fatalf("focus drawer control: %v", err)
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !tt.Focused(p08SearchLabel) {
		t.Fatal("Ctrl+K did not open the palette over the drawer")
	}
	tt.Type("14")
	tt.Frame()
	res := p08Results(a, "14")
	if len(res) < 2 || res[0].id != "page:14" || res[1].id != "task:#14" {
		t.Fatalf("query 14 results = %+v, want page:14 then task:#14", res)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 11 || a.Demo().TaskID != "#14" {
		t.Fatalf("task navigation state = page %d task %q, want 11/#14", a.Page(), a.Demo().TaskID)
	}
	cpCheckDrawerGone(t, a, tt)
	if _, ok := tt.AccessNamed("#14 导航焦点与热更新"); !ok {
		t.Errorf("task detail is not visible after activation: %q", tt.Texts())
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteNarrowTaskSamePage switches tasks on page 11 through the
// drawer's 搜索 entry and confirms the drawer closes without changing page.
func TestCommandPaletteNarrowTaskSamePage(t *testing.T) {
	a, tt := cpNarrowApp(t, 11)
	if a.Demo().TaskID != "#12" {
		t.Fatalf("page 11 initial task = %q, want #12", a.Demo().TaskID)
	}
	cpOpenNarrowDrawer(t, a, tt)
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tt.Frame()
	tt.Type("导航焦点与热更新")
	tt.Frame()
	res := p08Results(a, "导航焦点与热更新")
	if len(res) == 0 || res[0].id != "task:#14" {
		t.Fatalf("task search first result = %+v, want task:#14", res)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 11 || a.Demo().TaskID != "#14" {
		t.Fatalf("same-page task state = page %d task %q, want 11/#14", a.Page(), a.Demo().TaskID)
	}
	cpCheckDrawerGone(t, a, tt)
	if _, ok := tt.AccessNamed("#14 导航焦点与热更新"); !ok {
		t.Errorf("selected task detail is not visible: %q", tt.Texts())
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteNarrowFileKeepsToolSheet locates a file from the narrow
// drawer palette on the same page: the drawer closes, the tool sheet opens and
// the selected diff remains visible.
func TestCommandPaletteNarrowFileKeepsToolSheet(t *testing.T) {
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("ui/tone/pager.tsx")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("same-page file locate changed page to %d", a.Page())
	}
	if a.DrawerOpen() {
		t.Error("drawer stayed open over the located file")
	}
	if _, ok := tt.AccessNamed("关闭菜单"); ok {
		t.Error("drawer close button remains accessible over tool sheet")
	}
	if !shellStateFor(a).toolViewOpen.Peek() {
		t.Error("file locate did not open the narrow tool sheet")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "本页工具 · 文件"); !ok {
		t.Errorf("file tool sheet not accessible: %q", tt.Texts())
	}
	info, ok := a.QueryProjectFile(ContactBotID, "ui/tone/pager.tsx")
	if !ok || !info.Selected {
		t.Errorf("selected file = %+v ok=%v, want selected pager.tsx", info, ok)
	}
	if !tt.HasText("ui/tone/pager.tsx") {
		t.Errorf("selected file path not visible in tool sheet: %q", tt.Texts())
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteNarrowPlanAndSelfRegression covers a cross-page plan
// locate from the drawer and keeps the palette-opening-itself regression on
// page 08.
func TestCommandPaletteNarrowPlanAndSelfRegression(t *testing.T) {
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tt.Frame()
	tt.Type("每日构建与依赖检查")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 6 {
		t.Fatalf("plan locate page = %d, want 6", a.Page())
	}
	if a.DrawerOpen() {
		t.Error("drawer stayed open over the located plan")
	}
	if got := p06StateOf(a).focusPlanID.Peek(); got != "plan-build" {
		t.Errorf("located plan ID = %q, want plan-build", got)
	}
	if _, ok := tt.AccessNamed("每日构建与依赖检查"); !ok {
		t.Errorf("located plan title not visible: %q", tt.Texts())
	}

	// Choosing 08 from the palette closes the drawer and lands on the page-08
	// sample overlay; Esc returns to the previous page without the drawer.
	b, tb := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, b, tb)
	if err := tb.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tb.Frame()
	tb.Type("命令面板")
	tb.Frame()
	tb.Key(0, ui.KeyEnter)
	tb.Frame()
	tb.Frame()
	if b.Page() != p08Page {
		t.Fatalf("page 08 entry landed on %d, want 8", b.Page())
	}
	if b.DrawerOpen() {
		t.Error("drawer stayed open when opening page 08")
	}
	if _, ok := tb.Find("命令面板"); !ok {
		t.Error("page 08 sample did not show its command palette")
	}
	if !tb.HasExactText("9 项结果") {
		t.Errorf("page 08 sample palette is not the 9 default rows: %q", tb.Texts())
	}
	tb.Key(0, ui.KeyEscape)
	tb.Frame()
	if b.Page() != 1 {
		t.Errorf("Esc from page 08 sample returned to %d, want 1", b.Page())
	}
	if _, ok := tb.AccessNamed("消息"); !ok {
		t.Error("page 01 not visible after returning from page 08 sample")
	}
	cpCheckClean(t, tt)
	cpCheckClean(t, tb)
}

// TestCommandPaletteNarrowSessionSameAndCrossPage checks session entries close
// the obstructing drawer when staying on the same page or moving to another.
func TestCommandPaletteNarrowSessionSameAndCrossPage(t *testing.T) {
	a := NewApp()
	if _, err := a.Demo().CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan")); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	a.startAt(5)
	var main *Session
	for _, c := range a.Demo().AllProjectBots() {
		if c != nil && c.Name == "云杉工程组" {
			main = a.Demo().PrimarySession(c.ID)
			break
		}
	}
	if main == nil {
		t.Fatal("new project main session missing")
	}
	tt := ui.NewTesterWith(a.View, 390, 480, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	defer tt.Close()
	cpOpenNarrowDrawer(t, a, tt)
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tt.Frame()
	tt.Type("云杉工程组 · 主聊")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 5 || a.CurrentSessionID() != main.ID {
		t.Fatalf("same-page session locate = page %d session %q, want 5/%q", a.Page(), a.CurrentSessionID(), main.ID)
	}
	cpCheckDrawerGone(t, a, tt)
	if !tt.HasText("云杉工程组") {
		t.Errorf("dynamic project session not visible: %q", tt.Texts())
	}
	cpCheckClean(t, tt)

	b, tb := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, b, tb)
	if err := tb.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tb.Frame()
	tb.Type("独立审查 · #14")
	tb.Frame()
	tb.Key(0, ui.KeyEnter)
	tb.Frame()
	tb.Frame()
	if b.Page() != 3 || b.CurrentSessionID() != SessionReview {
		t.Fatalf("cross-page session locate = page %d session %q, want 3/%q", b.Page(), b.CurrentSessionID(), SessionReview)
	}
	cpCheckDrawerGone(t, b, tb)
	if !tb.HasText("独立审查") {
		t.Errorf("review session page not visible: %q", tb.Texts())
	}
	cpCheckClean(t, tb)
}

// TestCommandPaletteNarrowNewTaskClosesDrawer checks a successful command entry
// (not just an object jump) also closes the obstructing drawer and shows its form.
func TestCommandPaletteNarrowNewTaskClosesDrawer(t *testing.T) {
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click drawer 搜索: %v", err)
	}
	tt.Frame()
	tt.Type("新建任务")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 4 || !p04StateOf(a).createOpen.Peek() {
		t.Fatalf("new-task command = page %d open=%v, want 4/true", a.Page(), p04StateOf(a).createOpen.Peek())
	}
	if a.DrawerOpen() {
		t.Error("drawer stayed open over the new-task form")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建任务"); !ok {
		t.Errorf("new-task form not accessible after command: %q", tt.Texts())
	}
	cpCheckClean(t, tt)
}

// TestCommandPaletteNarrowCapture146 writes the narrow drawer screenshot when
// MIO_CAPTURE_146_NARROW is set: 390x480 dialogue page with the drawer open,
// showing the clickable 搜索 entry, synthetic data only.
func TestCommandPaletteNarrowCapture146(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_146_NARROW"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_146_NARROW=<path.png> to write the narrow issue 146 screenshot")
	}
	a, tt := cpNarrowApp(t, 1)
	cpOpenNarrowDrawer(t, a, tt)
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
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
	cpCheckClean(t, tt)
}
