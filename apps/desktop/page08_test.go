package main

// #78 · 页面 08 的测试：注册、定稿简略背景与右栏、命令面板 9 条默认结果、
// 键盘选中/过滤/执行/取消、18 页页码与别名搜索、焦点恢复、更新提示
// 稍后/查看更新以及共享 Demo 联动。
//
// 全部通过 ui.NewTester 的真实离屏渲染与键盘/鼠标输入完成：不打开窗口、
// 不访问网络、不读写磁盘；数据全部来自 a.Demo() 的本地模拟状态。

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func p08NewTester(t *testing.T, a *App, w, h float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	return tt
}

// p08Open starts a fresh app directly on page 08 (no back history) and renders
// its real view at the 1440×900 design reference.
func p08Open(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(p08Page)
	tt := p08NewTester(t, a, 1440, 900)
	return a, tt
}

func p08Near(got, want float32) bool { return got > want-1.5 && got < want+1.5 }

// p08PaneOf returns the right-card tab recorded on a session.
func p08PaneOf(d *Demo, sessionID string) string {
	if d != nil {
		if sess := d.Session(sessionID); sess != nil {
			return sess.PaneTab
		}
	}
	return ""
}

func p08CheckClean(t *testing.T, tt *ui.Tester) {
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
}

// p08CustomApp builds an App snapshot with the shell and the given page/panel
// routes, for tests that need a specific backdrop page.
func p08CustomApp(t *testing.T, configure func(*routeTable)) *App {
	t.Helper()
	r := newRouteTable()
	r.shell = shellView
	configure(&r)
	return newApp(r)
}

// p08FindEntry returns the catalog entry with id.
func p08FindEntry(t *testing.T, entries []p08Entry, id string) p08Entry {
	t.Helper()
	for _, e := range entries {
		if e.id == id {
			return e
		}
	}
	t.Fatalf("catalog missing entry %q", id)
	return p08Entry{}
}

// TestP08RegistersPagePanelOverlay checks the registration contract of #78.
func TestP08RegistersPagePanelOverlay(t *testing.T) {
	a := NewApp()
	if !a.isRegistered(p08Page) {
		t.Fatalf("page %d is not registered", p08Page)
	}
	if got := a.pageTitle(p08Page); got != p08Title {
		t.Errorf("page title = %q, want %q", got, p08Title)
	}
	if _, ok := a.routes.panels[p08Page]; !ok {
		t.Errorf("page %d must register a right panel", p08Page)
	}
	if shellOverlayFor(p08Page) == nil {
		t.Errorf("page %d must register a full-window overlay", p08Page)
	}
	a.startAt(p08Page)
	if !a.HasPanel() {
		t.Errorf("page %d reports no panel", p08Page)
	}
	if got := a.View; got == nil {
		t.Fatal("nil view")
	}
}

// TestP08DesignBackdropAndPalette checks the 08 design: simplified dark
// conversation background (only two messages and the composer, no full 01
// extras), simplified right panel, 560-wide palette at top 112 with the nine
// default results, and the update toast.
func TestP08DesignBackdropAndPalette(t *testing.T) {
	_, tt := p08Open(t)

	// Simplified dark backdrop: two messages + composer only.
	if !tt.HasExactText(p08BackdropUser) {
		t.Errorf("missing user message of the simplified backdrop: %q", tt.Texts())
	}
	if !tt.HasExactText(p08BackdropBot) {
		t.Errorf("missing Mio reply of the simplified backdrop")
	}
	if !tt.HasExactText("19:04") {
		t.Error("missing Mio time 19:04")
	}
	for _, want := range []string{"模型：Claude Sonnet 4", "推理档位：高", "上下文用量 28%", "添加附件", "发送"} {
		if !tt.HasExactText(want) {
			t.Errorf("backdrop composer missing %q", want)
		}
	}
	for _, gone := range []string{"2 个运行中", "工作了 1 分 42 秒", "展开全部输出", "查看看板", "添加备注…", "返回看板"} {
		if tt.HasText(gone) {
			t.Errorf("page 08 must not copy full page 01: found %q", gone)
		}
	}

	// Simplified right panel: only #12 title and status row.
	if !tt.HasExactText("侧栏与看板去杂乱") {
		t.Errorf("right panel missing task title")
	}
	taskID, ok := tt.Find("#12")
	if !ok || taskID.X < 1000 {
		t.Errorf("right panel task id = %+v ok=%v, want in the right card", taskID, ok)
	}
	status, ok := tt.Find("18:40")
	if !ok || status.X < 1000 {
		t.Errorf("right panel time = %+v ok=%v, want in the right card", status, ok)
	}

	// Command palette geometry and the nine design results.
	pal, ok := tt.Find("命令面板")
	if !ok {
		t.Fatalf("command palette dialog missing")
	}
	if !p08Near(pal.X, 440) || !p08Near(pal.Y, 112) || !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("palette rect = %+v, want x=440 y=112 w=560 h=568", pal)
	}
	for _, want := range []string{
		"快速跳转", "Mio", "RoamBlocks 工程 Bot", "统筹 · 侧栏重构",
		"常用操作", "新建项目 Bot", "打开独立安全终端", "打开内置浏览器", "进入设置",
		"最近任务", "#12 侧栏与看板去杂乱", "#14 导航焦点与热更新",
		"常驻", "项目 Bot", "运行中", "Ctrl+N", "页面", "Ctrl+B", "Ctrl+,", "进行中", "待审查",
		p08FootHint, "9 项结果",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("palette missing design text %q", want)
		}
	}
	for _, want := range []string{"快速跳转", "Mio", "常用操作", "新建项目 Bot", "最近任务", "#14 导航焦点与热更新", "9 项结果"} {
		r, ok := tt.Find(want)
		if !ok {
			t.Fatalf("find %q failed", want)
		}
		if r.X < pal.X || r.X+r.W > pal.X+pal.W+1 || r.Y < pal.Y || r.Y+r.H > pal.Y+pal.H+1 {
			t.Errorf("%q rect %+v outside the 560×568 palette %+v", want, r, pal)
		}
	}
	if !tt.Focused(p08SearchLabel) {
		t.Error("the command search does not start focused")
	}
	if !tt.Checked("Mio") {
		t.Error("the first result Mio should start active")
	}

	// Update toast: v0.3.17 可用 · 修复终端缩放, 稍后 / 查看更新.
	for _, want := range []string{"v0.3.17 可用", " · 修复终端缩放", "稍后", "查看更新"} {
		if !tt.HasExactText(want) {
			t.Errorf("update toast missing %q", want)
		}
	}
	later, ok := tt.Find("稍后")
	if !ok {
		t.Fatal("missing 稍后 button")
	}
	view, ok := tt.Find("查看更新")
	if !ok {
		t.Fatal("missing 查看更新 button")
	}
	if !p08Near(later.H, 24) || !p08Near(view.H, 24) {
		t.Errorf("toast buttons height = %v/%v, want 24", later.H, view.H)
	}
	if !p08Near(later.Y, 846) || !p08Near(view.Y, 846) {
		t.Errorf("toast buttons y = %v/%v, want 846", later.Y, view.Y)
	}
	if !p08Near(view.X+view.W, 1407) {
		t.Errorf("toast right edge = %v, want 1407 (20 right inset + 12 padding + 1 border)", view.X+view.W)
	}
	if gap := view.X - (later.X + later.W); !p08Near(gap, 12) {
		t.Errorf("gap between toast buttons = %v, want 12", gap)
	}
	p08CheckClean(t, tt)
}

// TestP08KeyboardSelection checks Up/Down wrap, Enter executing the selected
// row and the clean return history.
func TestP08KeyboardSelection(t *testing.T) {
	a, tt := p08Open(t)
	if !tt.Checked("Mio") {
		t.Fatal("Mio should start active")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Checked("RoamBlocks 工程 Bot") || tt.Checked("Mio") {
		t.Errorf("Down did not move the active row: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if !tt.Checked("Mio") {
		t.Error("Up did not return to Mio")
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if !tt.Checked("#14 导航焦点与热更新") {
		t.Error("Up from the first row did not wrap to the last")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Checked("Mio") {
		t.Error("Down from the last row did not wrap to the first")
	}
	if !tt.Focused(p08SearchLabel) {
		t.Error("keyboard selection moved focus out of the search field")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("Enter on Mio went to page %d, want 1", a.Page())
	}
	if d := a.Demo(); d.SessionID != SessionMioMain || d.Nav != NavChat {
		t.Errorf("Mio action demo state: session=%q nav=%q", d.SessionID, d.Nav)
	}
	if len(a.history) != 0 {
		t.Errorf("history after Mio = %v, want empty (started on 08)", a.history)
	}
	if _, ok := tt.Find(p08SearchLabel); ok {
		t.Error("palette stayed open after executing Mio")
	}
}

// TestP08FilterPagesKeyboard checks filtering with a page number, Down to the
// matching task, and Enter opening that task, plus opening page 14 directly.
func TestP08FilterPagesKeyboard(t *testing.T) {
	a, tt := p08Open(t)
	tt.Type("14")
	tt.Frame()
	res := p08Results(a, "14")
	if len(res) < 2 || res[0].id != "page:14" || res[1].id != "task:#14" {
		t.Fatalf("results for 14 = %+v, want page:14 then task:#14", res)
	}
	if !tt.HasText(fmt.Sprintf("%d 项结果", len(res))) {
		t.Errorf("footer missing %d 项结果: %q", len(res), tt.Texts())
	}
	if !tt.HasExactText("搜索结果") || !tt.HasExactText(res[0].label) || !tt.HasExactText(res[1].label) {
		t.Errorf("filtered rows missing: %q", tt.Texts())
	}
	if _, ok := tt.Find("打开独立安全终端"); ok {
		t.Error("unrelated command stayed visible after filtering")
	}
	if _, ok := tt.Find("快速跳转"); ok {
		t.Error("design group label stayed visible after filtering")
	}
	if !tt.Checked(res[0].label) {
		t.Errorf("first filtered row %q is not active", res[0].label)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Checked(res[1].label) {
		t.Errorf("Down did not select %q", res[1].label)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.Page() != 11 {
		t.Errorf("Enter on task #14 went to page %d, want 11", a.Page())
	}
	if d := a.Demo(); d.TaskID != "#14" || d.Nav != NavBoard {
		t.Errorf("task action demo state: task=%q nav=%q", d.TaskID, d.Nav)
	}
	if len(a.history) != 1 || a.history[0] != 1 {
		t.Errorf("history after executing from 08 = %v, want [1]", a.history)
	}
	a.Back()
	if a.Page() != 1 {
		t.Errorf("Back after executing went to %d, want 1", a.Page())
	}

	// Selecting the page row itself opens page 14 and syncs the update nav.
	b, tb := p08Open(t)
	tb.Type("14")
	tb.Frame()
	tb.Key(0, ui.KeyEnter)
	tb.Frame()
	if b.Page() != 14 {
		t.Errorf("Enter on page 14 went to %d, want 14", b.Page())
	}
	if b.Demo().Nav != NavUpdate {
		t.Errorf("page 14 demo nav = %q, want update", b.Demo().Nav)
	}
	if len(b.history) != 1 || b.history[0] != 1 {
		t.Errorf("history after page 14 = %v, want [1]", b.history)
	}
	if _, ok := tb.Find(p08SearchLabel); ok {
		t.Error("palette stayed open after opening page 14")
	}

	// Typing an alias narrows to the page entry; Enter opens it.
	c, tc := p08Open(t)
	tc.Type("pty")
	tc.Frame()
	pres := p08Results(c, "pty")
	hasPage9 := false
	for _, e := range pres {
		if e.id == "page:09" {
			hasPage9 = true
		}
	}
	if !hasPage9 {
		t.Fatalf("results for pty = %+v, want page:09 included", pres)
	}
	if !tc.Checked(pres[0].label) {
		t.Errorf("alias result %q is not active", pres[0].label)
	}
	tc.Key(0, ui.KeyEnter)
	tc.Frame()
	if c.Page() != 9 {
		t.Errorf("Enter on page 09 went to %d, want 9", c.Page())
	}
	if d := c.Demo(); d.SessionID != SessionBotMain || p08PaneOf(d, SessionBotMain) != PaneTerminal {
		t.Errorf("page 09 demo state: session=%q pane=%q", d.SessionID, p08PaneOf(d, SessionBotMain))
	}
}

// TestP08MouseClickAndPageSearch checks clicking default rows and a searched
// page row with the pointer.
func TestP08MouseClickAndPageSearch(t *testing.T) {
	a, tt := p08Open(t)
	if err := tt.Click("打开内置浏览器"); err != nil {
		t.Fatalf("click 打开内置浏览器: %v", err)
	}
	tt.Frame()
	if a.Page() != 5 {
		t.Errorf("browser click went to page %d, want 5", a.Page())
	}
	if d := a.Demo(); d.SessionID != SessionBotMain || p08PaneOf(d, SessionBotMain) != PaneBrowser {
		t.Errorf("browser click demo state: session=%q pane=%q", d.SessionID, p08PaneOf(d, SessionBotMain))
	}

	b, tb := p08Open(t)
	tb.Type("18")
	tb.Frame()
	want := p08Results(b, "18")[0].label
	if err := tb.Click(want); err != nil {
		t.Fatalf("click %q: %v", want, err)
	}
	tb.Frame()
	if b.Page() != 18 {
		t.Errorf("click page 18 row went to %d, want 18", b.Page())
	}

	// Hovering a row selects it, so Enter continues from the pointer.
	c, tc := p08Open(t)
	if err := tc.Hover("进入设置"); err != nil {
		t.Fatalf("hover 进入设置: %v", err)
	}
	tc.Frame()
	if !tc.Checked("进入设置") {
		t.Error("hover did not select 进入设置")
	}
	tc.Key(0, ui.KeyEnter)
	tc.Frame()
	if c.Page() != 7 || c.Demo().Nav != NavSettings {
		t.Errorf("after hover+Enter: page=%d nav=%q, want 7/settings", c.Page(), c.Demo().Nav)
	}
}

// TestP08EmptyQueryAndNoMatches checks the empty state and that keys are safe
// with no results.
func TestP08EmptyQueryAndNoMatches(t *testing.T) {
	a, tt := p08Open(t)
	tt.Type("zzzz-no-such")
	tt.Frame()
	for _, want := range []string{p08EmptyTitle, p08EmptyHint, "0 项结果"} {
		if !tt.HasExactText(want) {
			t.Errorf("empty state missing %q", want)
		}
	}
	if !tt.Focused(p08SearchLabel) {
		t.Error("search lost focus after typing")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.Page() != 8 {
		t.Errorf("Enter with no results changed page to %d", a.Page())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("Esc with no results went to page %d, want 1", a.Page())
	}
}

// TestP08AllPagesAndLongListScroll checks that "p" lists all 18 pages, the
// wrapped selection scrolls into view and the footer count follows the query.
func TestP08AllPagesAndLongListScroll(t *testing.T) {
	a, tt := p08Open(t)
	tt.Type("p")
	tt.Frame()
	res := p08Results(a, "p")
	seen := map[int]bool{}
	for _, e := range res {
		if e.page > 0 {
			seen[e.page] = true
		}
	}
	for p := 1; p <= 18; p++ {
		if !seen[p] {
			t.Errorf("query p did not list page %d", p)
		}
	}
	if !tt.HasExactText(fmt.Sprintf("%d 项结果", len(res))) {
		t.Errorf("footer count does not follow query p: want %d", len(res))
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	last := res[len(res)-1]
	if !tt.Checked(last.label) {
		t.Errorf("Up from the first row did not select the last result %q", last.label)
	}
	r, ok := tt.Find(last.label)
	if !ok {
		t.Fatalf("last result %q missing", last.label)
	}
	pal, _ := tt.Find("命令面板")
	if r.Y < pal.Y || r.Y+r.H > pal.Y+pal.H {
		t.Errorf("scrolled last result %q rect %+v outside palette %+v", last.label, r, pal)
	}
	if r.Y+r.H > 900 {
		t.Errorf("last result off window: %+v", r)
	}
	if !tt.Focused(p08SearchLabel) {
		t.Error("search lost focus after scrolling results")
	}
	if pal.Y+pal.H > 900-20+1 {
		t.Errorf("palette bottom %v exceeds the window bottom inset: %+v", pal.Y+pal.H, pal)
	}
}

// TestP08FilterPure checks the catalog and search rules without a window:
// empty query keeps the nine design rows, page numbers and aliases reach all
// 18 pages, and demo changes update default row labels.
func TestP08FilterPure(t *testing.T) {
	a := NewApp()
	a.startAt(p08Page)
	defaults := p08Results(a, "")
	labels := []string{
		"Mio", "RoamBlocks 工程 Bot", "统筹 · 侧栏重构",
		"新建项目 Bot", "打开独立安全终端", "打开内置浏览器", "进入设置",
		"#12 侧栏与看板去杂乱", "#14 导航焦点与热更新",
	}
	groups := []string{
		"快速跳转", "快速跳转", "快速跳转",
		"常用操作", "常用操作", "常用操作", "常用操作",
		"最近任务", "最近任务",
	}
	metas := []string{"常驻", "项目 Bot", "运行中", "Ctrl+N", "页面", "Ctrl+B", "Ctrl+,", "进行中", "待审查"}
	if len(defaults) != 9 {
		t.Fatalf("empty query returned %d rows, want 9", len(defaults))
	}
	for i, e := range defaults {
		if e.label != labels[i] || e.group != groups[i] || e.meta != metas[i] {
			t.Errorf("default row %d = %q/%q/%q, want %q/%q/%q", i, e.label, e.group, e.meta, labels[i], groups[i], metas[i])
		}
	}
	if len(p08Results(a, "   ")) != 9 {
		t.Error("whitespace query should keep the nine design rows")
	}

	if n, ok := p08ParsePageNumber("14"); !ok || n != 14 {
		t.Errorf("parse 14 = %d,%v want 14", n, ok)
	}
	for q, want := range map[string]int{
		"08": 8, "p8": 8, "P08": 8, "page 8": 8, "page8": 8, "第8页": 8, "第 8 页": 8, " 12 ": 12,
	} {
		n, ok := p08ParsePageNumber(q)
		if !ok || n != want {
			t.Errorf("parse %q = %d,%v want %d", q, n, ok, want)
		}
	}
	for _, q := range []string{"0", "19", "#12", "p", "abc", ""} {
		if _, ok := p08ParsePageNumber(q); ok {
			t.Errorf("parse %q should fail", q)
		}
	}
	if p08ClampSel(0, 0) != -1 || p08ClampSel(-1, 3) != 0 || p08ClampSel(9, 3) != 0 || p08ClampSel(1, 3) != 1 {
		t.Error("p08ClampSel edge cases failed")
	}

	for p := 1; p <= 18; p++ {
		res := p08Results(a, strconv.Itoa(p))
		wantID := fmt.Sprintf("page:%02d", p)
		if len(res) == 0 || res[0].id != wantID {
			t.Errorf("query %d first result = %+v, want %s", p, res, wantID)
		}
		if got := p08Results(a, fmt.Sprintf("p%02d", p)); len(got) == 0 || got[0].id != wantID {
			t.Errorf("query p%02d first result = %+v, want %s", p, got, wantID)
		}
	}
	for _, spec := range p08PageSpecs {
		id := fmt.Sprintf("page:%02d", spec.page)
		for _, alias := range spec.aliases {
			found := false
			for _, e := range p08Results(a, alias) {
				if e.id == id {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("alias %q did not reach %s", alias, id)
			}
		}
	}

	res14 := p08Results(a, "14")
	if len(res14) < 2 || res14[0].id != "page:14" || res14[1].id != "task:#14" {
		t.Errorf("results 14 = %+v, want page:14 then task:#14", res14)
	}
	if res := p08Results(a, "#12"); len(res) == 0 || res[0].id != "task:#12" {
		t.Errorf("results #12 = %+v, want task:#12 first", res)
	}
	for _, e := range p08Results(a, "#12") {
		if e.id == "page:12" {
			t.Error("#12 should mean task #12, not page 12")
		}
	}
	res1 := p08Results(a, "1")
	if len(res1) == 0 || res1[0].id != "page:01" {
		t.Errorf("results 1 first = %+v, want page:01", res1)
	}
	res1IDs := map[string]bool{}
	for _, e := range res1 {
		res1IDs[e.id] = true
	}
	for p := 10; p <= 18; p++ {
		if !res1IDs[fmt.Sprintf("page:%02d", p)] {
			t.Errorf("query 1 should also list page %02d", p)
		}
	}
	if res := p08Results(a, "MIO "); len(res) == 0 || res[0].id != "bot:mio" {
		t.Errorf("case/space query MIO = %+v, want bot:mio first", res)
	}
	resBoard := map[string]bool{}
	for _, e := range p08Results(a, "看板") {
		resBoard[e.id] = true
	}
	if !resBoard["page:04"] || !resBoard["task:#12"] {
		t.Errorf("query 看板 missing page:04 or task:#12: %v", resBoard)
	}
	resSet := map[string]bool{}
	for _, e := range p08Results(a, "设置") {
		resSet[e.id] = true
	}
	for _, id := range []string{"cmd:settings", "page:07", "page:15", "page:16"} {
		if !resSet[id] {
			t.Errorf("query 设置 missing %s", id)
		}
	}
	if res := p08Results(a, "diff"); len(res) == 0 || res[0].id != "page:10" {
		t.Errorf("query diff = %+v, want page:10 first", res)
	}
	if res := p08Results(a, "zzzz-no-such"); len(res) != 0 {
		t.Errorf("unknown query returned %+v", res)
	}

	// Live labels follow the shared demo without changing the nine rows.
	d := a.Demo()
	d.Task("#14").Status = TaskDone
	d.Session(SessionCoord).Running = false
	a.DemoChanged()
	live := p08Results(a, "")
	if len(live) != 9 {
		t.Fatalf("default rows after demo change = %d, want 9", len(live))
	}
	if live[2].meta != "已停止" {
		t.Errorf("coord meta = %q, want 已停止", live[2].meta)
	}
	if live[8].meta != TaskDone {
		t.Errorf("task #14 meta = %q, want %q", live[8].meta, TaskDone)
	}
}

// TestP08ExecuteDefaultActions checks every default command against the shared
// demo state and page route.
func TestP08ExecuteDefaultActions(t *testing.T) {
	cases := []struct {
		id      string
		page    int
		session string
		pane    string
		nav     string
		task    string
	}{
		{id: "bot:mio", page: 1, session: SessionMioMain, pane: PaneBoard, nav: NavChat},
		{id: "bot:roamblocks", page: 5, session: SessionBotMain, pane: PaneBrowser, nav: NavChat},
		{id: "session:coord", page: 2, session: SessionCoord, pane: PaneHistory, nav: NavChat},
		{id: "cmd:new-bot", page: 12},
		{id: "cmd:terminal", page: 9, session: SessionBotMain, pane: PaneTerminal, nav: NavChat},
		{id: "cmd:browser", page: 5, session: SessionBotMain, pane: PaneBrowser, nav: NavChat},
		{id: "cmd:settings", page: 7, nav: NavSettings},
		{id: "task:#12", page: 11, nav: NavBoard, task: "#12"},
		{id: "task:#14", page: 11, nav: NavBoard, task: "#14"},
	}
	for _, c := range cases {
		a := NewApp()
		a.startAt(p08Page)
		entries := p08Results(a, "")
		e := p08FindEntry(t, entries, c.id)
		p08Execute(a, e)
		if a.Page() != c.page {
			t.Errorf("%s: page = %d, want %d", c.id, a.Page(), c.page)
		}
		d := a.Demo()
		if c.session != "" && d.SessionID != c.session {
			t.Errorf("%s: session = %q, want %q", c.id, d.SessionID, c.session)
		}
		if c.session != "" && c.pane != "" {
			if sess := d.Session(c.session); sess == nil || sess.PaneTab != c.pane {
				t.Errorf("%s: pane = %q, want %q", c.id, sess.PaneTab, c.pane)
			}
		}
		if c.nav != "" && d.Nav != c.nav {
			t.Errorf("%s: nav = %q, want %q", c.id, d.Nav, c.nav)
		}
		if c.task != "" && d.TaskID != c.task {
			t.Errorf("%s: task = %q, want %q", c.id, d.TaskID, c.task)
		}
		if c.page == 1 {
			if len(a.history) != 0 {
				t.Errorf("%s: history = %v, want empty", c.id, a.history)
			}
		} else if len(a.history) != 1 || a.history[0] != 1 {
			t.Errorf("%s: history = %v, want [1]", c.id, a.history)
		}
	}
}

// TestP08ExecuteAllPages checks that every one of the 18 pages can be opened
// from the palette while the demo session/pane/nav stays in step.
func TestP08ExecuteAllPages(t *testing.T) {
	for page := 1; page <= 18; page++ {
		a := NewApp()
		a.startAt(p08Page)
		entries := p08Entries(a)
		e := p08FindEntry(t, entries, fmt.Sprintf("page:%02d", page))
		p08Execute(a, e)
		if a.Page() != page {
			t.Errorf("page entry %d opened page %d", page, a.Page())
			continue
		}
		d := a.Demo()
		switch page {
		case 1:
			if d.SessionID != SessionMioMain || p08PaneOf(d, SessionMioMain) != PaneBoard || d.Nav != NavChat {
				t.Errorf("page 1 demo state: %q/%q/%q", d.SessionID, p08PaneOf(d, SessionMioMain), d.Nav)
			}
		case 2:
			if d.SessionID != SessionCoord || p08PaneOf(d, SessionCoord) != PaneHistory {
				t.Errorf("page 2 demo state: %q/%q", d.SessionID, p08PaneOf(d, SessionCoord))
			}
		case 3:
			if d.SessionID != SessionReview {
				t.Errorf("page 3 session = %q, want review", d.SessionID)
			}
		case 4:
			if d.Nav != NavBoard || d.TaskID != "" {
				t.Errorf("page 4 demo state: nav=%q task=%q", d.Nav, d.TaskID)
			}
		case 5:
			if d.SessionID != SessionBotMain || p08PaneOf(d, SessionBotMain) != PaneBrowser {
				t.Errorf("page 5 demo state: %q/%q", d.SessionID, p08PaneOf(d, SessionBotMain))
			}
		case 6:
			if d.Nav != NavSchedule {
				t.Errorf("page 6 nav = %q", d.Nav)
			}
		case 7, 15, 16:
			if d.Nav != NavSettings {
				t.Errorf("page %d nav = %q, want settings", page, d.Nav)
			}
		case 9:
			if d.SessionID != SessionBotMain || p08PaneOf(d, SessionBotMain) != PaneTerminal {
				t.Errorf("page 9 demo state: %q/%q", d.SessionID, p08PaneOf(d, SessionBotMain))
			}
		case 10:
			if d.SessionID != SessionDev || p08PaneOf(d, SessionDev) != PaneFiles {
				t.Errorf("page 10 demo state: %q/%q", d.SessionID, p08PaneOf(d, SessionDev))
			}
		case 11:
			if d.TaskID != "#12" {
				t.Errorf("page 11 task = %q, want #12", d.TaskID)
			}
		case 13:
			if d.Nav != NavMemory {
				t.Errorf("page 13 nav = %q", d.Nav)
			}
		case 14:
			if d.Nav != NavUpdate {
				t.Errorf("page 14 nav = %q", d.Nav)
			}
		case 17:
			if d.SessionID != SessionBotMain || p08PaneOf(d, SessionBotMain) != PaneHistory {
				t.Errorf("page 17 demo state: %q/%q", d.SessionID, p08PaneOf(d, SessionBotMain))
			}
		}
	}
}

// TestP08HistoryAndEscReturn checks Escape returns to the previous page without
// leaving 08 in history, and executing a page also returns cleanly.
func TestP08HistoryAndEscReturn(t *testing.T) {
	a := NewApp()
	a.startAt(4)
	a.GoTo(p08Page)
	if len(a.history) != 1 || a.history[0] != 4 {
		t.Fatalf("history before close = %v, want [4]", a.history)
	}
	p08Close(a)
	if a.Page() != 4 || len(a.history) != 0 {
		t.Errorf("close from 4: page=%d history=%v, want 4/[]", a.Page(), a.history)
	}

	b := NewApp()
	b.startAt(p08Page)
	p08Close(b)
	if b.Page() != 1 || len(b.history) != 0 {
		t.Errorf("close started on 08: page=%d history=%v, want 1/[]", b.Page(), b.history)
	}

	c := NewApp()
	c.startAt(4)
	c.GoTo(p08Page)
	entries := p08Entries(c)
	p08Execute(c, p08FindEntry(t, entries, "page:02"))
	if c.Page() != 2 || len(c.history) != 1 || c.history[0] != 4 {
		t.Errorf("execute page 02 from 4 via 08: page=%d history=%v, want 2/[4]", c.Page(), c.history)
	}
	c.Back()
	if c.Page() != 4 {
		t.Errorf("Back after page 02 = %d, want 4", c.Page())
	}

	// Selecting page 08 itself clears the query and stays on the overlay.
	d := NewApp()
	d.startAt(p08Page)
	st := p08StateFor(d)
	st.query.Set("14")
	st.sel.Set(1)
	p08Execute(d, p08FindEntry(t, p08Entries(d), "page:08"))
	if d.Page() != p08Page || st.query.Peek() != "" || st.sel.Peek() != 0 {
		t.Errorf("page:08 entry: page=%d query=%q sel=%d", d.Page(), st.query.Peek(), st.sel.Peek())
	}
}

// TestP08UpdateToastActions checks 稍后 hides the toast for this App and
// restores focus to the search, 查看更新 opens page 14, and upgrading in the
// demo removes the reminder.
func TestP08UpdateToastActions(t *testing.T) {
	a, tt := p08Open(t)
	for _, want := range []string{"v0.3.17 可用", " · 修复终端缩放", "稍后", "查看更新"} {
		if !tt.HasExactText(want) {
			t.Errorf("toast missing %q", want)
		}
	}
	// Clicking the toast body keeps the palette open (the toast absorbs the press).
	r, ok := tt.Find("v0.3.17 可用")
	if !ok {
		t.Fatal("no toast title")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.Page() != p08Page || !tt.HasExactText("稍后") {
		t.Errorf("press on toast body closed the palette: page=%d", a.Page())
	}

	// 稍后 hides the toast and returns focus to the command search.
	if err := tt.Click("稍后"); err != nil {
		t.Fatalf("click 稍后: %v", err)
	}
	tt.Frame()
	if a.Page() != p08Page {
		t.Errorf("稍后 changed page to %d", a.Page())
	}
	for _, gone := range []string{"v0.3.17 可用", "稍后", "查看更新"} {
		if tt.HasExactText(gone) {
			t.Errorf("after 稍后 toast text %q still shows", gone)
		}
	}
	if !tt.Focused(p08SearchLabel) {
		t.Error("稍后 did not restore focus to the command search")
	}
	// The dismissal is kept when reopening the palette in the same App.
	a.GoTo(1)
	tt.Frame()
	a.GoTo(p08Page)
	tt.Frame()
	if tt.HasExactText("v0.3.17 可用") || tt.HasExactText("稍后") {
		t.Error("稍后 was not remembered when reopening the palette")
	}

	// 查看更新 opens page 14 and syncs the demo navigation.
	b, tb := p08Open(t)
	if err := tb.Click("查看更新"); err != nil {
		t.Fatalf("click 查看更新: %v", err)
	}
	tb.Frame()
	if b.Page() != 14 {
		t.Errorf("查看更新 went to page %d, want 14", b.Page())
	}
	if b.Demo().Nav != NavUpdate {
		t.Errorf("查看更新 demo nav = %q, want update", b.Demo().Nav)
	}
	if len(b.history) != 1 || b.history[0] != 1 {
		t.Errorf("查看更新 history = %v, want [1]", b.history)
	}
	if _, ok := tb.Find(p08SearchLabel); ok {
		t.Error("palette stayed open after 查看更新")
	}

	// After the demo upgrade (available version empty) the reminder is gone.
	c, tc := p08Open(t)
	c.Demo().Upgrade()
	c.DemoChanged()
	tc.Frame()
	if tc.HasText("v0.3.17 可用") || tc.HasExactText("稍后") || tc.HasExactText("查看更新") {
		t.Errorf("toast still shows after upgrade: %q", tc.Texts())
	}
	if _, ok := tc.Find(p08SearchLabel); !ok {
		t.Error("palette disappeared after upgrade")
	}
	if !tc.Focused(p08SearchLabel) {
		t.Error("search lost focus after upgrade")
	}
	p08CheckClean(t, tc)
}

// TestP08CancelBackdropAndModal checks clicking the scrim and palette padding,
// Esc/Ctrl+K closing, modal focus confinement and focus restoration back to
// the previous page.
func TestP08CancelBackdropAndModal(t *testing.T) {
	// A click on the palette padding stays inside; a click on the scrim closes.
	a, tt := p08Open(t)
	tt.ClickAt(ui.Point{X: 700, Y: 665})
	tt.Frame()
	if a.Page() != p08Page {
		t.Fatalf("click inside the palette padding closed the palette: page=%d", a.Page())
	}
	tt.ClickAt(ui.Point{X: 20, Y: 300})
	tt.Frame()
	if a.Page() != 1 || len(a.history) != 0 {
		t.Errorf("backdrop click: page=%d history=%v, want 1/[]", a.Page(), a.history)
	}
	if _, ok := tt.Find(p08SearchLabel); ok {
		t.Error("palette stayed open after backdrop click")
	}

	// Ctrl+K opens in place above the current page and Esc closes it while
	// restoring the previous page focus.
	r := newRouteTable()
	r.shell = shellView
	r.pages[1] = pageDef{id: 1, title: "主聊天", draw: func(a *App) {
		ui.Dynamic(func() {
			field := ui.TextInput(ui.NewSignal(""))
			field.Label("页面一输入")
			field.Focus()
		})
	}}
	r.pages[p08Page] = pageDef{id: p08Page, title: p08Title, draw: p08Draw}
	r.panels[p08Page] = p08DrawPanel
	b := newApp(r)
	tb := p08NewTester(t, b, 1440, 900)
	if !tb.Focused("页面一输入") {
		t.Fatal("fake page 1 input should start focused")
	}
	tb.Key(ui.Cmd, ui.KeyK)
	tb.Frame()
	if b.Page() != 1 {
		t.Fatalf("Ctrl+K changed page to %d, want 1", b.Page())
	}
	if !tb.Focused(p08SearchLabel) {
		t.Error("Ctrl+K did not move focus into the command search")
	}
	tb.Key(0, ui.KeyEscape)
	tb.Frame()
	if b.Page() != 1 {
		t.Errorf("Esc changed page to %d, want 1", b.Page())
	}
	if len(b.history) != 0 {
		t.Errorf("Esc left history %v, want empty", b.history)
	}
	if !tb.Focused("页面一输入") {
		t.Error("Esc did not restore focus to the previous page control")
	}
	if _, ok := tb.Find(p08SearchLabel); ok {
		t.Error("palette stayed open after Esc")
	}

	// Ctrl+K toggles the in-place palette closed while staying on the page.
	c := NewApp()
	c.startAt(4)
	tc := p08NewTester(t, c, 1440, 900)
	tc.Key(ui.Cmd, ui.KeyK)
	tc.Frame()
	if c.Page() != 4 {
		t.Fatalf("Ctrl+K from 4 went to %d, want 4", c.Page())
	}
	if _, ok := tc.Find(p08SearchLabel); !ok {
		t.Fatal("Ctrl+K did not open the in-place palette")
	}
	tc.Key(ui.Cmd, ui.KeyK)
	tc.Frame()
	if c.Page() != 4 || len(c.history) != 0 {
		t.Errorf("Ctrl+K close: page=%d history=%v, want 4/[]", c.Page(), c.history)
	}
	if _, ok := tc.Find(p08SearchLabel); ok {
		t.Error("Ctrl+K did not close the in-place palette")
	}

	// Esc closes while focus is on the toast button (overlay shortcut).
	d, td := p08Open(t)
	if err := td.Focus("查看更新"); err != nil {
		t.Fatalf("focus 查看更新: %v", err)
	}
	td.Frame()
	if !td.Focused("查看更新") {
		t.Fatal("查看更新 did not take focus")
	}
	td.Key(0, ui.KeyEscape)
	td.Frame()
	if d.Page() != 1 {
		t.Errorf("Esc on toast button went to page %d, want 1", d.Page())
	}

	// Tab stays inside the modal palette/toast, and arrows from a focused row
	// move the selection and bring focus back to the search field.
	e, te := p08Open(t)
	te.Key(0, ui.KeyTab)
	te.Frame()
	if !te.Focused("Mio") {
		t.Errorf("Tab from search should focus the first row Mio; focused search=%v", te.Focused(p08SearchLabel))
	}
	if te.Focused("搜索") {
		t.Error("Tab escaped the modal to the sidebar search")
	}
	te.Key(ui.Shift, ui.KeyTab)
	te.Frame()
	if !te.Focused(p08SearchLabel) {
		t.Error("Shift+Tab from the first row did not return to the search")
	}
	te.Key(ui.Shift, ui.KeyTab)
	te.Frame()
	if !te.Focused("查看更新") {
		t.Error("Shift+Tab from the search should wrap to the last modal control 查看更新")
	}
	te.Key(0, ui.KeyTab)
	te.Frame()
	if !te.Focused(p08SearchLabel) {
		t.Error("Tab from the last modal control did not wrap back to the search")
	}
	te.Key(0, ui.KeyTab)
	te.Frame()
	te.Key(0, ui.KeyDown)
	te.Frame()
	if !te.Focused(p08SearchLabel) || !te.Checked("RoamBlocks 工程 Bot") {
		t.Errorf("Down from a focused row: focus search=%v checked bot=%v",
			te.Focused(p08SearchLabel), te.Checked("RoamBlocks 工程 Bot"))
	}
	te.Key(0, ui.KeyEnter)
	te.Frame()
	if e.Page() != 5 {
		t.Errorf("Enter after row Down went to page %d, want 5", e.Page())
	}
}

// TestP08EntranceMotion checks the design's entrance animations: .cmd-palette
// uses mio-pop-in (160ms, cubic-bezier(0.16,1,0.3,1), from opacity 0,
// translateY(-4px) scale(0.98)) and .update-toast uses mio-toast-in (200ms,
// same curve, from opacity 0, translateY(8px)). Reduced motion drops the
// animation, the first frame of a direct page-8 capture shows the final
// state (no blank screenshot), and keyboard input works during the motion.
func TestP08EntranceMotion(t *testing.T) {
	if p08PopDur != 160*time.Millisecond || p08ToastDur != 200*time.Millisecond {
		t.Fatalf("entrance durations = %v/%v, want 160ms/200ms", p08PopDur, p08ToastDur)
	}
	newPrev := func(reduce bool) (*App, *ui.Tester) {
		r := newRouteTable()
		r.shell = shellView
		r.pages[1] = pageDef{id: 1, title: "主聊天", draw: func(a *App) {
			ui.Dynamic(func() {
				field := ui.TextInput(ui.NewSignal(""))
				field.Label("页面一输入")
				field.Focus()
			})
		}}
		r.pages[p08Page] = pageDef{id: p08Page, title: p08Title, draw: p08Draw}
		r.panels[p08Page] = p08DrawPanel
		a := newApp(r)
		tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
			ReduceMotion: reduce,
			Now:          time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local),
		})
		t.Cleanup(tt.Close)
		return a, tt
	}

	// Normal motion: opening over an existing frame animates in.
	a, tt := newPrev(false)
	tt.Key(ui.Cmd, ui.KeyK) // the Key step ends with the first frame (+16ms)
	if a.Page() != 1 {
		t.Fatalf("Ctrl+K changed page to %d, want 1", a.Page())
	}
	pal, ok := tt.Find("命令面板")
	if !ok {
		t.Fatal("palette missing")
	}
	if !(pal.W < 559.5 && pal.H < 567.5) || pal.W < 550 {
		t.Errorf("palette should start scaled in (0.98): %+v", pal)
	}
	laterEarly, ok := tt.Find("稍后")
	if !ok {
		t.Fatal("稍后 missing")
	}
	if laterEarly.Y <= 846.5 {
		t.Errorf("toast should start translated down 8px: 稍后 y=%v", laterEarly.Y)
	}
	tt.Advance(16 * time.Millisecond)
	pal, _ = tt.Find("命令面板")
	if !(pal.W > 554 && pal.W < 560) {
		t.Errorf("midway through pop-in palette width = %v, want between 554 and 560", pal.W)
	}
	tt.Advance(240 * time.Millisecond)
	pal, ok = tt.Find("命令面板")
	if !ok || !p08Near(pal.X, 440) || !p08Near(pal.Y, 112) || !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("settled palette = %+v ok=%v, want 440,112 560x568", pal, ok)
	}
	later, _ := tt.Find("稍后")
	if !p08Near(later.Y, 846) {
		t.Errorf("settled toast 稍后 y = %v, want 846", later.Y)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("Esc after motion changed page to %d, want 1", a.Page())
	}

	// Reduced motion: appears at its final state at once.
	_, tb := newPrev(true)
	tb.Key(ui.Cmd, ui.KeyK)
	pal, ok = tb.Find("命令面板")
	if !ok || !p08Near(pal.X, 440) || !p08Near(pal.Y, 112) || !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("reduced motion palette = %+v ok=%v, want final rect at once", pal, ok)
	}
	later, ok = tb.Find("稍后")
	if !ok || !p08Near(later.Y, 846) {
		t.Errorf("reduced motion toast 稍后 = %+v ok=%v, want final y=846 at once", later, ok)
	}
	tb.Advance(240 * time.Millisecond)
	if pal, _ := tb.Find("命令面板"); !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("reduced motion palette drifted: %+v", pal)
	}

	// A system preference change to ReduceMotion (SetPreferences) also skips
	// the entrance motion.
	_, tc := newPrev(false)
	tc.SetPreferences(ui.Preferences{ReduceMotion: true})
	tc.Frame()
	tc.Key(ui.Cmd, ui.KeyK)
	if pal, ok := tc.Find("命令面板"); !ok || !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("SetPreferences ReduceMotion palette = %+v ok=%v, want final at once", pal, ok)
	}
	if later, ok := tc.Find("稍后"); !ok || !p08Near(later.Y, 846) {
		t.Errorf("SetPreferences ReduceMotion toast = %+v ok=%v, want final at once", later, ok)
	}

	// Keyboard works while the palette is still animating in.
	d, td := newPrev(false)
	td.Key(ui.Cmd, ui.KeyK)
	if pal, _ := td.Find("命令面板"); pal.W >= 560 {
		t.Fatalf("expected the palette to be animating when keys arrive: %+v", pal)
	}
	td.Key(0, ui.KeyDown)
	td.Key(0, ui.KeyEnter)
	td.Frame()
	if d.Page() != 5 {
		t.Errorf("Down+Enter during pop-in went to page %d, want 5", d.Page())
	}
	if demo := d.Demo(); demo.SessionID != SessionBotMain || p08PaneOf(demo, SessionBotMain) != PaneBrowser {
		t.Errorf("Down+Enter during pop-in demo state: %q/%q", demo.SessionID, p08PaneOf(demo, SessionBotMain))
	}

	// Typing and Esc also work while animating; Esc restores prior focus.
	e, te := newPrev(false)
	te.Key(ui.Cmd, ui.KeyK)
	te.Type("14")
	te.Frame()
	if !te.HasText(fmt.Sprintf("%d 项结果", len(p08Results(e, "14")))) {
		t.Errorf("typing during animation did not filter: %q", te.Texts())
	}
	te.Key(0, ui.KeyEscape)
	te.Frame()
	if e.Page() != 1 || !te.Focused("页面一输入") {
		t.Errorf("Esc during animation: page=%d focused=%v", e.Page(), te.Focused("页面一输入"))
	}

	// First frame of a direct page-8 capture (the -capture CLI starts on 08)
	// shows the final palette and toast, so the screenshot is never blank.
	direct := NewApp()
	direct.startAt(p08Page)
	tdr := p08NewTester(t, direct, 1440, 900)
	pal, ok = tdr.Find("命令面板")
	if !ok || !p08Near(pal.X, 440) || !p08Near(pal.Y, 112) || !p08Near(pal.W, 560) || !p08Near(pal.H, 568) {
		t.Errorf("first-frame direct palette = %+v ok=%v, want final rect", pal, ok)
	}
	if later, ok := tdr.Find("稍后"); !ok || !p08Near(later.Y, 846) {
		t.Errorf("first-frame direct toast = %+v ok=%v, want final y=846", later, ok)
	}
	p08CheckClean(t, tdr)
}

// p08TestSizes are the four window sizes #122 checks: the short narrow
// window from the review capture, the regular narrow window, a short desktop
// window and the 1440×900 design reference.
var p08TestSizes = []struct {
	w, h float32
}{{390, 480}, {390, 796}, {960, 600}, {1440, 900}}

// p08TestWindowName formats a window size for subtest names.
func p08TestWindowName(w, h float32) string {
	return fmt.Sprintf("%dx%d", int(w), int(h))
}

// TestP08ToastClearanceAcrossSizes checks #122: the command results max-height
// leaves the update toast visible at all four sizes, 稍后 releases the reserved
// space, and the regular narrow and 1440×900 design layouts keep their palette.
func TestP08ToastClearanceAcrossSizes(t *testing.T) {
	// Natural height of the default nine-row result list (palette 568 =
	// 48 search + 484 results + 34 footer + 2 borders).
	const naturalBodyH float32 = 484
	for _, sz := range p08TestSizes {
		t.Run(p08TestWindowName(sz.w, sz.h), func(t *testing.T) {
			a := NewApp()
			a.startAt(p08Page)
			tt := p08NewTester(t, a, sz.w, sz.h)

			pal, ok := tt.Find("命令面板")
			if !ok {
				t.Fatal("命令面板 missing")
			}
			body, ok := tt.Find("命令结果")
			if !ok {
				t.Fatal("命令结果 missing")
			}
			if !p08Near(pal.Y, p08PaletteTop) || !p08Near(pal.W, p08PaletteWidth(sz.w)) {
				t.Errorf("palette rect = %+v, want top %v width %v", pal, p08PaletteTop, p08PaletteWidth(sz.w))
			}
			toastTop := sz.h - p08ToastInset - p08ToastH
			if pal.Y+pal.H > toastTop-8 {
				t.Errorf("palette %+v overlaps toast top %v at %v", pal, toastTop, p08TestWindowName(sz.w, sz.h))
			}
			wantBody := p08ResultsMaxHeight(sz.h, true)
			if wantBody > naturalBodyH {
				wantBody = naturalBodyH
			}
			if !p08Near(body.H, wantBody) {
				t.Errorf("body height = %v, want %v (toast max %v)", body.H, wantBody, p08ResultsMaxHeight(sz.h, true))
			}
			if wantPalH := p08SearchH + body.H + p08FootH + 2; !p08Near(pal.H, wantPalH) {
				t.Errorf("palette height = %v, want search+body+footer+border %v", pal.H, wantPalH)
			}
			// The two design sizes keep the exact reference palette height.
			if (sz.w == 390 && sz.h == 796) || (sz.w == 1440 && sz.h == 900) {
				if !p08Near(pal.H, 568) {
					t.Errorf("design palette at %v = %+v, want height 568", p08TestWindowName(sz.w, sz.h), pal)
				}
			}
			for _, want := range []string{"v0.3.17 可用", "稍后", "查看更新"} {
				if !tt.HasExactText(want) {
					t.Errorf("toast missing %q", want)
				}
			}

			// 稍后 hides the toast, keeps the palette open and expands the
			// result list where the toast used to constrain it.
			if err := tt.Click("稍后"); err != nil {
				t.Fatalf("click 稍后: %v", err)
			}
			tt.Frame()
			if a.Page() != p08Page {
				t.Errorf("稍后 changed page to %d", a.Page())
			}
			if tt.HasExactText("稍后") || tt.HasExactText("查看更新") || tt.HasExactText("v0.3.17 可用") {
				t.Error("toast still shows after 稍后")
			}
			if !tt.Focused(p08SearchLabel) {
				t.Error("稍后 did not restore focus to the command search")
			}
			body2, ok := tt.Find("命令结果")
			if !ok {
				t.Fatal("命令结果 missing after 稍后")
			}
			pal2, _ := tt.Find("命令面板")
			wantAfter := p08ResultsMaxHeight(sz.h, false)
			if wantAfter > naturalBodyH {
				wantAfter = naturalBodyH
			}
			if !p08Near(body2.H, wantAfter) {
				t.Errorf("body height after 稍后 = %v, want %v", body2.H, wantAfter)
			}
			if wantBody < naturalBodyH && !(body2.H > body.H) {
				t.Errorf("body did not expand after 稍后: %v -> %v", body.H, body2.H)
			}
			if wantBody == naturalBodyH && !p08Near(body2.H, body.H) {
				t.Errorf("unconstrained body changed after 稍后: %v -> %v", body.H, body2.H)
			}
			if pal2.Y+pal2.H > sz.h-20+1 {
				t.Errorf("palette after 稍后 exceeds the window bottom inset: %+v", pal2)
			}

			// 查看更新 remains clickable next to the constrained palette and
			// opens page 14 with the update nav selected.
			b := NewApp()
			b.startAt(p08Page)
			tb := p08NewTester(t, b, sz.w, sz.h)
			if err := tb.Click("查看更新"); err != nil {
				t.Fatalf("click 查看更新: %v", err)
			}
			tb.Frame()
			if b.Page() != 14 || b.Demo().Nav != NavUpdate {
				t.Errorf("查看更新: page=%d nav=%q, want 14/update", b.Page(), b.Demo().Nav)
			}
			if _, ok := tb.Find(p08SearchLabel); ok {
				t.Error("palette stayed open after 查看更新")
			}
			p08CheckClean(t, tt)
			p08CheckClean(t, tb)
		})
	}
}

// TestP08ShortWindowKeyboardClick checks #122 interactions at each size:
// Ctrl+K/Esc, keyboard selection and scrolling to the last default row,
// clicking the scrolled row, and filtering with Enter while the toast shows.
func TestP08ShortWindowKeyboardClick(t *testing.T) {
	for _, sz := range p08TestSizes {
		t.Run(p08TestWindowName(sz.w, sz.h), func(t *testing.T) {
			// Ctrl+K opens from page 1, Esc returns, Ctrl+K toggles closed.
			b := NewApp()
			tb := p08NewTester(t, b, sz.w, sz.h)
			tb.Key(ui.Cmd, ui.KeyK)
			tb.Frame()
			tb.Advance(240 * time.Millisecond)
			tb.Frame()
			if b.Page() != 1 || !tb.Focused(p08SearchLabel) {
				t.Fatalf("Ctrl+K: page=%d searchFocused=%v, want 1/true", b.Page(), tb.Focused(p08SearchLabel))
			}
			if pal, ok := tb.Find("命令面板"); !ok || pal.Y+pal.H > sz.h-p08ToastInset-p08ToastH-8 {
				t.Errorf("palette opened via Ctrl+K overlaps toast: %+v ok=%v", pal, ok)
			}
			tb.Key(0, ui.KeyEscape)
			tb.Frame()
			if b.Page() != 1 || len(b.history) != 0 {
				t.Errorf("Esc from 08: page=%d history=%v, want 1/[]", b.Page(), b.history)
			}
			if _, ok := tb.Find(p08SearchLabel); ok {
				t.Error("palette stayed open after Esc")
			}
			tb.Key(ui.Cmd, ui.KeyK)
			tb.Frame()
			tb.Advance(240 * time.Millisecond)
			tb.Frame()
			if b.Page() != 1 || !tb.Focused(p08SearchLabel) {
				t.Fatalf("second Ctrl+K: page=%d focused=%v, want 1/true", b.Page(), tb.Focused(p08SearchLabel))
			}
			tb.Key(ui.Cmd, ui.KeyK)
			tb.Frame()
			if b.Page() != 1 || len(b.history) != 0 {
				t.Errorf("Ctrl+K close: page=%d history=%v, want 1/[]", b.Page(), b.history)
			}
			p08CheckClean(t, tb)

			// Keyboard moves the selection, wraps Up to the last default row
			// and scrolls it into the shortened result viewport; clicking that
			// row executes it above the toast.
			c := NewApp()
			c.startAt(p08Page)
			tc := p08NewTester(t, c, sz.w, sz.h)
			tc.Key(0, ui.KeyDown)
			tc.Frame()
			if !tc.Checked("RoamBlocks 工程 Bot") || tc.Checked("Mio") {
				t.Errorf("Down did not select the second row: %q", tc.Texts())
			}
			tc.Key(0, ui.KeyUp)
			tc.Frame()
			if !tc.Checked("Mio") {
				t.Error("Up did not return to the first row")
			}
			tc.Key(0, ui.KeyUp)
			tc.Frame()
			const lastLabel = "#14 导航焦点与热更新"
			if !tc.Checked(lastLabel) {
				t.Errorf("Up from the first row did not wrap to %q", lastLabel)
			}
			last, ok := tc.Find(lastLabel)
			if !ok {
				t.Fatalf("last row %q missing", lastLabel)
			}
			body, ok := tc.Find("命令结果")
			if !ok {
				t.Fatal("命令结果 missing")
			}
			if last.Y < body.Y || last.Y+last.H > body.Y+body.H+1 {
				t.Errorf("last row %+v is not inside the scrolled result viewport %+v", last, body)
			}
			pal, _ := tc.Find("命令面板")
			if pal.Y+pal.H > sz.h-p08ToastInset-p08ToastH-8 {
				t.Errorf("palette %+v overlaps toast at %v", pal, p08TestWindowName(sz.w, sz.h))
			}
			if last.Y+last.H > pal.Y+pal.H {
				t.Errorf("last row %+v extends below palette %+v", last, pal)
			}
			if !tc.Focused(p08SearchLabel) {
				t.Error("search lost focus after scrolling to the last row")
			}
			if err := tc.Click(lastLabel); err != nil {
				t.Fatalf("click scrolled last row: %v", err)
			}
			tc.Frame()
			if c.Page() != 11 || c.Demo().TaskID != "#14" || c.Demo().Nav != NavBoard {
				t.Errorf("click last row: page=%d task=%q nav=%q, want 11/#14/board",
					c.Page(), c.Demo().TaskID, c.Demo().Nav)
			}
			p08CheckClean(t, tc)

			// Filtering by keyboard, moving down and Enter keeps working while
			// the toast is shown and the palette is constrained.
			d := NewApp()
			d.startAt(p08Page)
			td := p08NewTester(t, d, sz.w, sz.h)
			td.Type("14")
			td.Frame()
			res := p08Results(d, "14")
			if len(res) < 2 || res[0].id != "page:14" || res[1].id != "task:#14" {
				t.Fatalf("results for 14 = %+v, want page:14 then task:#14", res)
			}
			td.Key(0, ui.KeyDown)
			td.Frame()
			if !td.Checked(res[1].label) {
				t.Errorf("Down did not select %q", res[1].label)
			}
			td.Key(0, ui.KeyEnter)
			td.Frame()
			if d.Page() != 11 || d.Demo().TaskID != "#14" {
				t.Errorf("Enter on task #14: page=%d task=%q, want 11/#14", d.Page(), d.Demo().TaskID)
			}
			if _, ok := td.Find(p08SearchLabel); ok {
				t.Error("palette stayed open after Enter")
			}
			p08CheckClean(t, td)
		})
	}
}
