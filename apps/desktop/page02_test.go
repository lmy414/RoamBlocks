package main

// Tests for page 02 (#72): the 统筹 conversation of design/mio-ui v12, its
// diff and tool output, the composer dock with the archive undo toast, the
// 历史 panel (scope, query, paging, selection, routing, undo) and stopping
// the simulated generation through Demo's Running flag.

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func p02OpenTest(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	return p02OpenSize(t, 1440, 900)
}

func p02OpenSize(t *testing.T, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(p02Page)
	tt := ui.NewTesterWith(a.View, width, height, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 6, 0, 0, time.Local),
	})
	t.Cleanup(tt.Close)
	return a, tt
}

func p02Near(got, want float32) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d <= 1.5
}

func p02RowLabelAt(t *testing.T, d *Demo, index int) (HistoryEntry, string) {
	t.Helper()
	v := d.HistoryView()
	if index < 0 || index >= len(v.Items) {
		t.Fatalf("history index %d out of range (%d items)", index, len(v.Items))
	}
	e := v.Items[index]
	return e, p02HistoryRowLabel(e)
}

// TestP02InitialDesign checks the opening 1440×900 frame: the context strip,
// the seed diff and tool output, the composer dock, the undo toast and the
// history panel's first page with its active row and 42px pager.
func TestP02InitialDesign(t *testing.T) {
	a, tt := p02OpenTest(t)
	d := a.Demo()

	if got := a.Page(); got != 2 {
		t.Fatalf("page = %d, want 2", got)
	}
	sess := d.Session(SessionCoord)
	if sess == nil || !sess.Running {
		t.Fatalf("coord session must start Running: %+v", sess)
	}
	for _, want := range []string{
		"统筹", "RoamBlocks 工程 Bot", "执行中", "#12 侧栏重构",
		"search_files · border: 1px solid · 14 处", "0.2s",
		"edit_file · ui/tone/styles/surface.css", "+18", "-44",
		"node scripts/guard.mjs staged", "0.9s",
		"guard: staged clean (0 secrets, 0 oversized files)",
		"表面样式已收敛，正在等独立审查复核键盘焦点和窄屏折叠。",
		"已归档 3 条旧会话", "撤回",
		"Claude Opus 4", "高", "46%", "停止生成",
		"当前 Bot", "全部", "128 条", "1–25 / 128",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("initial frame missing %q; texts=%q", want, tt.Texts())
		}
	}
	for _, want := range []string{
		" .panel-card {", "-  background: #141417;", "-  border: 1px solid rgba(255,255,255,0.12);",
		"-  box-shadow: 0 4px 16px rgba(0,0,0,0.35);", "+  background: var(--bg-panel);",
		"+  border-bottom: 1px solid var(--line);", " }",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("diff line %q missing; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasExactText("已停止") || tt.HasExactText("发送") {
		t.Errorf("running page shows the stopped state: %q", tt.Texts())
	}
	if !tt.Focused("消息") {
		t.Error("the composer draft field is not focused")
	}
	if !tt.HasExactText("撤回") || !tt.Checked("当前 Bot") || tt.Checked("全部") {
		t.Errorf("scope controls wrong: checked 当前Bot=%v 全部=%v", tt.Checked("当前 Bot"), tt.Checked("全部"))
	}
	if !tt.Checked("第 1 页") || tt.Checked("第 2 页") {
		t.Errorf("pager current page wrong; texts=%q", tt.Texts())
	}
	_, firstLabel := p02RowLabelAt(t, d, 0)
	if !tt.Checked(firstLabel) {
		t.Errorf("first history row %q is not selected", firstLabel)
	}
	// The design's .hist-row: 12px padding + 13px/1.5 title + 4px gap +
	// 12px/1.5 desc + 1px rule = 66.5 high, under the 93px tools block at
	// y=152 (8 inset + 52 card header + 60).
	firstRow, ok := tt.Find(firstLabel)
	if !ok {
		t.Fatalf("first history row not found")
	}
	if !p02Near(firstRow.Y, 152) || !p02Near(firstRow.H, 66.5) {
		t.Errorf("first history row rect = %+v, want y 152 height 66.5", firstRow)
	}

	// The fixed 42px pager sits at the bottom of the right card (card bottom
	// at 900 − 8 inset = 892).
	pager, ok := tt.Find("会话历史分页")
	if !ok {
		t.Fatalf("pager not found; texts=%q", tt.Texts())
	}
	if !p02Near(pager.H, 42) || !p02Near(pager.Y+pager.H, 892) {
		t.Errorf("pager rect = %+v, want height 42 bottom 892", pager)
	}
	// The search field is the page's own, next to the segmented control.
	if _, ok := tt.Find("搜索会话"); !ok {
		t.Error("history search field not found")
	}
}

// TestP02HistoryFiltersAndPagination drives the history panel: scope switch,
// query search, empty state, page buttons, ellipsis pager and arrows.
func TestP02HistoryFiltersAndPagination(t *testing.T) {
	a, tt := p02OpenTest(t)
	d := a.Demo()

	// Scope: 全部 has 128 bot + 16 Mio = 144 entries.
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.HistoryScope != HistoryScopeAll || d.HistoryView().Total != 144 {
		t.Fatalf("scope all: %q total=%d", d.HistoryScope, d.HistoryView().Total)
	}
	if !tt.Checked("全部") || tt.Checked("当前 Bot") {
		t.Error("scope segmented control did not follow 全部")
	}
	for _, want := range []string{"144 条", "1–25 / 144"} {
		if !tt.HasExactText(want) {
			t.Errorf("all scope missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("当前 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.HistoryScope != HistoryScopeCurrentBot || d.HistoryView().Total != 128 {
		t.Fatalf("scope current: %q total=%d", d.HistoryScope, d.HistoryView().Total)
	}
	if !tt.HasExactText("128 条") {
		t.Errorf("current scope missing 128 条: %q", tt.Texts())
	}

	// Search filters title/desc, resets to page 1 and updates the count.
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("侧栏")
	tt.Frame()
	if d.HistoryQuery != "侧栏" {
		t.Fatalf("query = %q, want 侧栏", d.HistoryQuery)
	}
	v := d.HistoryView()
	if v.Total == 0 || v.Total >= 128 || v.Page != 1 || len(v.Items) != v.Total {
		t.Fatalf("filtered view unexpected: %+v", v)
	}
	if !tt.HasExactText(fmt.Sprintf("%d 条", v.Total)) {
		t.Errorf("filtered count missing; texts=%q", tt.Texts())
	}
	if !tt.HasText(v.Items[0].Title) {
		t.Errorf("filtered first row %q not shown", v.Items[0].Title)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if d.HistoryQuery != "" || d.HistoryView().Total != 128 {
		t.Fatalf("clearing query failed: query=%q total=%d", d.HistoryQuery, d.HistoryView().Total)
	}

	// Empty result state.
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zzz")
	tt.Frame()
	if v := d.HistoryView(); v.Total != 0 || len(v.Items) != 0 {
		t.Fatalf("zzz matched %d entries", v.Total)
	}
	for _, want := range []string{"0 条", "0 / 0", "没有匹配的会话"} {
		if !tt.HasExactText(want) {
			t.Errorf("empty search missing %q; texts=%q", want, tt.Texts())
		}
	}
	for i := 0; i < 3; i++ {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Frame()
	if d.HistoryQuery != "" || d.HistoryView().Total != 128 {
		t.Fatalf("clearing zzz failed: query=%q", d.HistoryQuery)
	}

	// Pager: 128 entries / 25 per page = 6 pages, 1–25 / 128 on page 1.
	if err := tt.Click("第 2 页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v = d.HistoryView()
	if v.Page != 2 || v.From != 26 || v.To != 50 || v.Items[0].ID == "h-001" {
		t.Fatalf("page 2 view unexpected: %+v", v)
	}
	if !tt.HasExactText("26–50 / 128") || !tt.Checked("第 2 页") || tt.Checked("第 1 页") {
		t.Errorf("page 2 pager not updated: %q", tt.Texts())
	}
	if err := tt.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.HistoryPage != 3 || !tt.HasExactText("51–75 / 128") {
		t.Errorf("next page: page=%d texts=%q", d.HistoryPage, tt.Texts())
	}
	if err := tt.Click("上一页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.HistoryPage != 2 {
		t.Errorf("previous page: %d", d.HistoryPage)
	}
	if err := tt.Click("第 6 页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v = d.HistoryView()
	if v.Page != 6 || v.From != 126 || v.To != 128 || len(v.Items) != 3 {
		t.Fatalf("page 6 view unexpected: %+v", v)
	}
	if !tt.HasExactText("126–128 / 128") || !tt.Checked("第 6 页") {
		t.Errorf("page 6 pager wrong: %q", tt.Texts())
	}
	if err := tt.Click("第 1 页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.HistoryPage != 1 || !tt.HasExactText("1–25 / 128") {
		t.Errorf("back to page 1: page=%d texts=%q", d.HistoryPage, tt.Texts())
	}
}

// TestP02HistorySelectionRoutingAndUndo selects rows, routes linked entries
// with App.GoTo and undoes the archive toast through Demo.UndoArchive.
func TestP02HistorySelectionRoutingAndUndo(t *testing.T) {
	a, tt := p02OpenTest(t)
	d := a.Demo()

	// Every simulated history entry opens its own conversation: h-004 has no
	// preset session, so the shared workspace materializes one and routes to
	// the planner shell without remapping it to the fixed coord session.
	e4, label4 := p02RowLabelAt(t, d, 3)
	if e4.ID != "h-004" || e4.SessionID != "" {
		t.Fatalf("expected h-004 without session, got %+v", e4)
	}
	if err := tt.Click(label4); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	opened := d.Session(d.SessionID)
	if a.Page() != 2 || d.SessionID == SessionCoord || opened == nil || opened.Title != e4.Title {
		t.Fatalf("selecting h-004: page=%d session=%q opened=%+v", a.Page(), d.SessionID, opened)
	}
	if opened.ID == SessionMioMain || opened.ID == SessionBotMain || opened.ID == SessionCoord || opened.ID == SessionDev || opened.ID == SessionReview {
		t.Fatalf("h-004 was mapped to a fixed session %q", opened.ID)
	}
	if entry := d.historyEntryByID("h-004"); entry == nil || entry.SessionID != opened.ID {
		t.Fatalf("h-004 association not written back: %+v", entry)
	}
	if !tt.Checked(label4) {
		t.Error("h-004 row is not selected after click")
	}
	if !tt.HasText(opened.Title) {
		t.Errorf("opened h-004 conversation missing title %q: %q", opened.Title, tt.Texts())
	}

	// h-002 links the independent review session: it opens and routes to 03.
	e2, label2 := p02RowLabelAt(t, d, 1)
	if e2.ID != "h-002" || e2.SessionID != SessionReview {
		t.Fatalf("expected h-002 linking review, got %+v", e2)
	}
	if err := tt.Click(label2); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 3 || d.SessionID != SessionReview {
		t.Fatalf("h-002 click: page=%d session=%q, want 3/review", a.Page(), d.SessionID)
	}
	a.GoTo(2)
	tt.Frame()
	if a.Page() != 2 {
		t.Fatalf("GoTo(2) failed: %d", a.Page())
	}
	if !tt.Checked(label2) {
		t.Error("selection was not kept across returning to page 02")
	}

	// Undo toast: 3 archived entries, restored by 撤回.
	if !tt.HasExactText("已归档 3 条旧会话") {
		t.Fatalf("undo toast missing: %q", tt.Texts())
	}
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v := d.HistoryView()
	if v.Undo != nil || v.Total != 131 {
		t.Fatalf("after UndoArchive: undo=%+v total=%d", v.Undo, v.Total)
	}
	if tt.HasExactText("已归档 3 条旧会话") || tt.HasText("已归档") {
		t.Errorf("undo toast still shown: %q", tt.Texts())
	}
	for _, want := range []string{"131 条", "1–25 / 131"} {
		if !tt.HasExactText(want) {
			t.Errorf("after undo missing %q; texts=%q", want, tt.Texts())
		}
	}
	if d.UndoArchive() {
		t.Error("second UndoArchive should return false")
	}
}

// TestP02StopAndSend checks stopping the initial running state through
// Session.Running, the context strip following it, and sending a local turn
// through the shared composer before stopping the simulated reply.
func TestP02StopAndSend(t *testing.T) {
	a, tt := p02OpenTest(t)
	d := a.Demo()
	sess := d.Session(SessionCoord)
	if !sess.Running {
		t.Fatal("coord session should start Running")
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if sess.Running {
		t.Fatal("停止生成 did not clear Session.Running")
	}
	if !tt.HasExactText("已停止") || tt.HasExactText("执行中") {
		t.Errorf("context strip did not show 已停止: %q", tt.Texts())
	}
	if !tt.HasExactText("发送") || tt.HasExactText("停止生成") {
		t.Errorf("composer button did not become 发送: %q", tt.Texts())
	}

	// Send a local draft; the composer starts a simulated reply and the
	// context strip returns to 执行中.
	if !tt.Focused("消息") {
		if err := tt.Focus("消息"); err != nil {
			t.Fatal(err)
		}
	}
	tt.Type("补充一条统筹要求")
	if got := d.Draft(SessionCoord); got != "补充一条统筹要求" {
		t.Fatalf("draft = %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	seedCount := len(sess.Messages)
	if seedCount < 2 {
		t.Fatalf("messages after send = %d, want seed + user + mock", seedCount)
	}
	user, reply := sess.Messages[seedCount-2], sess.Messages[seedCount-1]
	if user.Origin != OriginUser || !user.FromUser {
		t.Errorf("user message unexpected: %+v", user)
	}
	if reply.Origin != OriginMock || !reply.Streaming || !sess.Running {
		t.Fatalf("mock reply unexpected: %+v running=%v", reply, sess.Running)
	}
	if !tt.HasText("补充一条统筹要求") || !tt.HasExactText("执行中") {
		t.Errorf("sent turn or running mark not shown: %q", tt.Texts())
	}

	// Let a couple of chunks stream, then stop: the text so far stays and
	// the stopped marker shows.
	tt.Advance(120 * time.Millisecond)
	part := composerMessageText(reply)
	if part == "" {
		t.Fatalf("mock reply has no streamed text after 120ms")
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if sess.Running || reply.Streaming || !reply.Stopped {
		t.Errorf("after stop: running=%v streaming=%v stopped=%v", sess.Running, reply.Streaming, reply.Stopped)
	}
	if got := composerMessageText(reply); got != part {
		t.Errorf("stop changed streamed text from %q to %q", part, got)
	}
	if !tt.HasExactText("已停止生成") || !tt.HasExactText("已停止") {
		t.Errorf("stopped state missing: %q", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	if got := composerMessageText(reply); got != part {
		t.Errorf("stale timer appended %q after stop", got)
	}
}

// TestP02PagerSlots checks the compact pager layout and info formatting.
func TestP02PagerSlots(t *testing.T) {
	format := func(slots []p02PagerSlot) string {
		out := ""
		for i, s := range slots {
			if i > 0 {
				out += " "
			}
			if s.ellipsis {
				out += "…"
			} else {
				out += fmt.Sprintf("%d", s.page)
			}
		}
		return out
	}
	cases := []struct {
		pages, current int
		want           string
	}{
		{1, 1, "1"},
		{4, 2, "1 2 3 4"},
		{5, 5, "1 2 3 4 5"},
		{6, 1, "1 2 3 4 5 … 6"},
		{6, 5, "1 2 3 4 5 … 6"},
		{6, 6, "1 … 2 3 4 5 6"},
		{10, 1, "1 2 3 4 5 … 10"},
		{10, 5, "1 … 4 5 6 … 10"},
		{10, 10, "1 … 6 7 8 9 10"},
	}
	for _, c := range cases {
		if got := format(p02PagerSlots(c.pages, c.current)); got != c.want {
			t.Errorf("slots(%d,%d) = %q, want %q", c.pages, c.current, got, c.want)
		}
	}
	if got := p02PagerInfo(HistoryView{}); got != "0 / 0" {
		t.Errorf("empty pager info = %q", got)
	}
	if got := p02PagerInfo(HistoryView{From: 1, To: 25, Total: 128}); got != "1–25 / 128" {
		t.Errorf("pager info = %q", got)
	}
}

// TestP02WideAndNarrowRender is a smoke check that page 02 renders through
// the shell at the 1024px folded layout and the narrow layout without errors.
func TestP02WideAndNarrowRender(t *testing.T) {
	for _, size := range []struct{ w, h float32 }{{1024, 768}, {600, 800}} {
		a := NewApp()
		a.startAt(p02Page)
		tt := ui.NewTesterWith(a.View, size.w, size.h, ui.TesterOptions{
			Now: time.Date(2026, 12, 31, 19, 6, 0, 0, time.Local),
		})
		if !tt.HasExactText("统筹") || !tt.HasText("RoamBlocks 工程 Bot") {
			t.Errorf("%v: page 02 content missing: %q", size, tt.Texts())
		}
		tt.Close()
	}
}

// p02Overlap checks that two boxes do not overlap horizontally.
func p02NoOverlap(a, b ui.Rect) bool {
	return a.X+a.W <= b.X+1.5
}

// p02InBounds checks that a box stays inside the window width.
func p02InBounds(r ui.Rect, width float32) bool {
	return r.X >= -1.5 && r.X+r.W <= width+1.5
}

// TestP02NarrowLayout guards the 390px layout: the tool row title yields to
// its fixed right-side meta, the tool block title yields to +18 / −44, and
// long diff lines wrap inside the card instead of being cut off.
func TestP02NarrowLayout(t *testing.T) {
	for _, width := range []float32{390, 320} {
		t.Run(fmt.Sprintf("width-%d", int(width)), func(t *testing.T) {
			_, tt := p02OpenSize(t, width, 844)
			// Tool row: the command ellipsizes before 0.2s; the duration
			// stays intact at the right edge of the row.
			toolTitle, ok := tt.Find("search_files · border: 1px solid · 14 处")
			if !ok {
				t.Fatalf("search_files row not found: %q", tt.Texts())
			}
			toolMeta, ok := tt.Find("0.2s")
			if !ok {
				t.Fatal("0.2s meta not found")
			}
			if !p02InBounds(toolTitle, width) || !p02InBounds(toolMeta, width) {
				t.Errorf("tool row out of bounds: title=%+v meta=%+v width=%v", toolTitle, toolMeta, width)
			}
			if !p02NoOverlap(toolTitle, toolMeta) {
				t.Errorf("search_files title %+v overlaps 0.2s %+v", toolTitle, toolMeta)
			}

			// Tool block head: edit_file title ellipsizes before +18 / −44.
			editTitle, ok := tt.Find("edit_file · ui/tone/styles/surface.css")
			if !ok {
				t.Fatal("edit_file title not found")
			}
			add, ok := tt.Find("+18")
			if !ok {
				t.Fatal("+18 not found")
			}
			del, ok := tt.Find("-44")
			if !ok {
				t.Fatal("-44 not found")
			}
			if !p02InBounds(editTitle, width) || !p02InBounds(del, width) {
				t.Errorf("tool block head out of bounds: title=%+v del=%+v width=%v", editTitle, del, width)
			}
			if !p02NoOverlap(editTitle, add) || !p02NoOverlap(add, del) {
				t.Errorf("tool block head overlaps: title=%+v add=%+v del=%+v", editTitle, add, del)
			}

			// Diff lines stay inside the window and wrap when narrow.
			for _, line := range []string{
				"-  border: 1px solid rgba(255,255,255,0.12);",
				"-  box-shadow: 0 4px 16px rgba(0,0,0,0.35);",
			} {
				r, ok := tt.Find(line)
				if !ok {
					t.Fatalf("diff line %q not found", line)
				}
				if !p02InBounds(r, width) {
					t.Errorf("diff line %q clipped at width %v: %+v", line, width, r)
				}
				if width <= 320 && r.H < 28 {
					t.Errorf("diff line %q did not wrap at 320: height %v", line, r.H)
				}
			}
			// Terminal output also wraps inside the card.
			out, ok := tt.Find("guard: staged clean (0 secrets, 0 oversized files)")
			if !ok {
				t.Fatalf("terminal output not found")
			}
			if !p02InBounds(out, width) {
				t.Errorf("terminal output clipped at width %v: %+v", width, out)
			}
			if !tt.HasExactText("撤回") {
				t.Errorf("undo toast missing at width %v", width)
			}
		})
	}
}
