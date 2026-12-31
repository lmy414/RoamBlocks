package main

// #115 · 18 页同窗跨页回归。
//
// 用一个真实的 App（不替换页面路由表、不跳过缺失页）和一个 ui.NewTester，
// 走完整 18 页：Ctrl+K 输入页码或别名、Enter 打开，08 自身用一次查询打开后
// Esc 回到原页；途中核对草稿保留、IME 组合期间 Enter 不误送、审批与任务联动、
// 右栏悬浮遮罩和布局恢复，以及窄窗与 125%/150% 缩放下的逐页可达。
// 全部是本地演示状态和合成文案，不读写真实数据。

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	jnyPaletteSearch = "搜索会话、任务或命令"
	jnyPaletteDialog = "命令面板"
	jnyDraft         = "跨页回归草稿：核对后再发送"
)

// jnyPageCase is one page reached through the command palette. query is a page
// number or an alias that puts that page's own palette row first.
type jnyPageCase struct {
	page   int
	query  string
	marker string // page-own copy that must be on screen in every window mode
}

// jnyTour is the 18-page order of the main journey. Page 08 is deliberately
// opened by its own name from page 07 and closed with Esc, returning to 07.
var jnyTour = []jnyPageCase{
	{2, "会话历史", "表面样式已收敛"},
	{3, "独立审查", "键盘焦点与 1440×900 / 390×844 折叠复核已通过"},
	{4, "04", "状态筛选"},
	{5, "视口", "页面已打开在右侧「浏览器」"},
	{6, "cron", "每日构建与依赖检查"},
	{7, "角色", "作用域"},
	{8, "命令面板", jnyPaletteDialog},
	{9, "09", "帮我重启一下服务"},
	{10, "diff", "已在独立工作树 wt/sidebar-cleanup 完成清理"},
	{11, "11", "多轮执行与补证"},
	{12, "右键菜单", "保存配置"},
	{13, "13", "候选待确认"},
	{14, "版本更新", "v0.3.17 变更摘要"},
	{15, "15", "模型供应商与用量"},
	{16, "16", "服务器、节点与渠道"},
	{17, "空态", "本机桥接暂时离线"},
	{18, "18", "移动端 390px 响应式套页"},
	{1, "无框看板", "把侧栏和看板里的边框卡片清掉"},
}

func jnyCheckPagesRegistered(t *testing.T, a *App) {
	t.Helper()
	var missing []int
	for p := 1; p <= PageCount; p++ {
		if !a.isRegistered(p) {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("page registry incomplete: missing %v (want all %d pages)", missing, PageCount)
	}
	if got := a.registeredCount(); got != PageCount {
		t.Fatalf("registered pages = %d, want %d", got, PageCount)
	}
}

// jnyOpenPalette opens the real command palette with Ctrl+K and checks it
// took the focus, without replacing any route or page.
func jnyOpenPalette(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	if a.Page() == 8 {
		t.Fatalf("jnyOpenPalette called while already on page 08")
	}
	// Park the pointer away from the palette rows so the keyboard tour is not
	// affected by a leftover click position hovering a result at another zoom.
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	before := a.Page()
	tt.Key(ui.Cmd, ui.KeyK)
	if a.Page() != before {
		t.Fatalf("Ctrl+K from page %d changed page to %d, want in-place palette", before, a.Page())
	}
	if !tt.Focused(jnyPaletteSearch) {
		t.Fatalf("Ctrl+K did not focus the command search")
	}
	if _, ok := tt.Find(jnyPaletteDialog); !ok {
		t.Fatalf("Ctrl+K did not show the command palette")
	}
}

// jnySearchAndEnter types query into the focused search and presses Enter.
func jnySearchAndEnter(tt *ui.Tester, query string) {
	tt.Type(query)
	tt.Key(0, ui.KeyEnter)
}

// jnyOpenViaPalette opens page via Ctrl+K, a page number or alias, and Enter,
// then checks the page is the real registered page with its own content.
func jnyOpenViaPalette(t *testing.T, a *App, tt *ui.Tester, page int, query string, marker string) {
	t.Helper()
	if page == 8 {
		t.Fatalf("page 08 is exercised by its own special step")
	}
	jnyOpenPalette(t, a, tt)
	jnySearchAndEnter(tt, query)
	if a.Page() != page {
		t.Fatalf("palette query %q opened page %d, want %02d", query, a.Page(), page)
	}
	if tt.HasText("本页尚未接入。") || (tt.HasText("全部页面") && tt.HasText("打开页面选择")) {
		t.Errorf("page %02d rendered the placeholder instead of real page content", page)
	}
	if !tt.HasText(marker) {
		t.Errorf("page %02d missing marker %q; texts %q", page, marker, tt.Texts())
	}
	if _, ok := tt.Find(jnyPaletteSearch); ok {
		t.Errorf("page %02d: palette stayed open after Enter", page)
	}
}

// jnyAccessible reports whether name is in the accessibility tree, which
// excludes elements hidden by Invisible or AccessHidden (unlike Find/Texts,
// which still see a closed panel's zero-size content in the tree).
func jnyAccessible(tt *ui.Tester, name string) bool {
	_, ok := tt.AccessNamed(name)
	return ok
}

// jnyCheckRuntime fails on MyGo's window diagnostics: untracked signal reads,
// static effects, writes inside owned scopes and stores written outside setters.
func jnyCheckRuntime(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("window runtime: signals read once outside bindings: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("window runtime: effects that read no signal: %v", st)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("window runtime: signal writes inside bindings: %v", ow)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("window runtime: stores written outside setters: %v", sw)
	}
}

// jnySweepAllPages walks all 18 pages through the real palette in order
// 2..18 then 1, handling page 08 with its own open-then-Esc step. It requires
// every page registered and every marker shown.
func jnySweepAllPages(t *testing.T, a *App, tt *ui.Tester, mode string) {
	t.Helper()
	if a.Page() != 1 {
		jnyOpenViaPalette(t, a, tt, 1, "01", "把侧栏和看板里的边框卡片清掉")
	}
	prev, prevMarker := 1, jnyTour[len(jnyTour)-1].marker
	for _, c := range jnyTour {
		if c.page == 8 {
			jnyOpenPalette(t, a, tt)
			jnySearchAndEnter(tt, c.query)
			if a.Page() != 8 {
				t.Fatalf("%s: query %q left page %d, want 08 (overlay stays open)", mode, c.query, a.Page())
			}
			if _, ok := tt.Find(jnyPaletteDialog); !ok {
				t.Fatalf("%s: palette closed when choosing page 08 itself", mode)
			}
			if !tt.HasExactText("9 项结果") {
				t.Errorf("%s: page 08 query was not cleared; want 9 default results, texts %q", mode, tt.Texts())
			}
			tt.Key(0, ui.KeyEscape)
			if a.Page() != prev {
				t.Fatalf("%s: Esc on page 08 returned to %d, want original page %02d", mode, a.Page(), prev)
			}
			if !tt.HasText(prevMarker) {
				t.Errorf("%s: original page %02d content not restored after Esc", mode, prev)
			}
			if _, ok := tt.Find(jnyPaletteDialog); ok {
				t.Errorf("%s: palette stayed open after Esc", mode)
			}
			continue
		}
		jnyOpenViaPalette(t, a, tt, c.page, c.query, c.marker)
		prev, prevMarker = c.page, c.marker
	}
	if a.Page() != 1 {
		t.Fatalf("%s: after sweep page = %d, want 1", mode, a.Page())
	}
}

// TestJourney18PagesSameWindow is the #115 cross-page regression: one real App
// and one ui.NewTester from the 1440x900 design window through the whole
// 18-page palette tour, draft/IME/approval/overlay/narrow/zoom checks.
func TestJourney18PagesSameWindow(t *testing.T) {
	// Test binaries must never resolve a real user preference file.
	if got := shellPrefsPath(); got != "" {
		t.Fatalf("test binary would touch preference file %q", got)
	}
	a := NewApp()
	jnyCheckPagesRegistered(t, a)
	tt := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(tt.Close)
	defer jnyCheckRuntime(t, tt)

	d := a.Demo()
	if d == nil {
		t.Fatal("App.Demo() is nil")
	}
	// Seed a draft on page 01 before the tour. It must survive every page
	// switch, the palette, narrow windows and zoom changes below.
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus page 01 composer: %v", err)
	}
	tt.Type(jnyDraft)
	if got := d.Draft(SessionMioMain); got != jnyDraft {
		t.Fatalf("page 01 draft = %q, want %q", got, jnyDraft)
	}
	if !tt.HasText(jnyDraft) {
		t.Errorf("page 01 composer does not show the draft %q", jnyDraft)
	}

	// Full 18-page keyboard tour from page 01: 17 pages via query+Enter and
	// page 08 via its own query staying open, then Esc back to page 07.
	jnySweepAllPages(t, a, tt, "1440x900 tour")
	if got := d.Draft(SessionMioMain); got != jnyDraft {
		t.Errorf("draft after 18-page tour = %q, want %q", got, jnyDraft)
	}
	if !tt.HasText(jnyDraft) || !tt.Focused("消息") {
		t.Errorf("returning to page 01 did not restore the composer draft/focus (text=%v focus=%v)",
			tt.HasText(jnyDraft), tt.Focused("消息"))
	}

	// IME composition in the composer: Enter belongs to the input method and
	// must not send the draft or clear it.
	sess := d.Session(SessionMioMain)
	if sess == nil {
		t.Fatal("session mio-main missing")
	}
	seedMessages := len(sess.Messages)
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer for IME: %v", err)
	}
	tt.Compose("ni", 2)
	tt.Key(0, ui.KeyEnter)
	if got := len(sess.Messages); got != seedMessages {
		t.Errorf("Enter during IME composition sent a message: %d -> %d", seedMessages, got)
	}
	if got := d.Draft(SessionMioMain); got != jnyDraft {
		t.Errorf("draft changed by Enter during composition: %q, want %q", got, jnyDraft)
	}
	tt.Compose("", 0)
	if got := d.Draft(SessionMioMain); got != jnyDraft {
		t.Errorf("cancelling composition changed draft: %q, want %q", got, jnyDraft)
	}

	// IME composition in the palette search: Enter must not execute the
	// selected default row (Mio -> page 01); cancelling and clicking the scrim
	// returns to the original page 01 with its draft and focus intact.
	jnyOpenPalette(t, a, tt)
	tt.Compose("ban", 3)
	tt.Key(0, ui.KeyEnter)
	if a.Page() != 1 {
		t.Fatalf("Enter during palette IME composition navigated to page %d, want 01", a.Page())
	}
	if _, ok := tt.Find(jnyPaletteDialog); !ok {
		t.Fatalf("palette closed by Enter during IME composition")
	}
	tt.Compose("", 0)
	tt.ClickAt(ui.Point{X: 20, Y: 300})
	if a.Page() != 1 {
		t.Fatalf("clicking the palette scrim returned to page %d, want 1", a.Page())
	}
	if _, ok := tt.Find(jnyPaletteDialog); ok {
		t.Errorf("palette stayed open after scrim click")
	}
	if got := d.Draft(SessionMioMain); got != jnyDraft {
		t.Errorf("draft after palette scrim = %q, want %q", got, jnyDraft)
	}
	if !tt.HasText(jnyDraft) {
		t.Errorf("original page 01 content/draft not restored after palette scrim")
	}
	if !tt.Focused("消息") {
		t.Errorf("original page 01 composer focus not restored after palette scrim")
	}

	// Approval linkage across pages: approve in page 14's pending queue, then
	// read the same record on page 03 and the task #14 timeline on page 11.
	jnyOpenViaPalette(t, a, tt, 14, "版本更新", "v0.3.17 变更摘要")
	if err := tt.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("click approve on page 14: %v", err)
	}
	ap := d.Approval("hot-update-14")
	if ap == nil || ap.Status != ApprovalApproved {
		t.Fatalf("hot-update-14 after approval = %+v, want 已批准", ap)
	}
	if got := d.PendingApprovalCount(); got != 1 {
		t.Errorf("pending approvals after page 14 approval = %d, want 1", got)
	}
	if !tt.HasExactText("1 项待定") || !tt.HasExactText("已批准") {
		t.Errorf("page 14 did not show the decided approval: %q", tt.Texts())
	}
	if tt.HasText("批准 #14 正式环境热更新") {
		t.Errorf("page 14 still offers the approved item")
	}

	jnyOpenViaPalette(t, a, tt, 3, "独立审查", "键盘焦点与 1440×900 / 390×844 折叠复核已通过")
	if !tt.HasExactText("已批准") || !tt.HasText("本地演示：未执行任何命令") {
		t.Errorf("page 03 does not reflect the approval decided on page 14: %q", tt.Texts())
	}
	if tt.HasText("批准并热更新") || tt.HasText("拒绝") {
		t.Errorf("page 03 still offers decision buttons after approval")
	}

	jnyOpenPalette(t, a, tt)
	tt.Type("14")
	if !tt.HasText("任务") && !tt.HasText("#14") {
		t.Errorf("palette query 14 missing task #14 row: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.Page() != 11 {
		t.Fatalf("Down+Enter on query 14 opened page %d, want task detail page 11", a.Page())
	}
	if d.TaskID != "#14" {
		t.Errorf("palette task row opened task %q, want #14", d.TaskID)
	}
	if !tt.HasText("#14 导航焦点与热更新") || !tt.HasText("批准 正式环境热更新") {
		t.Errorf("page 11 task #14 timeline missing the approval event: %q", tt.Texts())
	}
	if tt.HasText("还没有执行记录。") {
		t.Errorf("page 11 still shows the empty timeline for task #14")
	}

	// Floating right card at a mid-desktop width: page 14's pane floats over
	// the stage; clicking the scrim closes it and restores the sidebar and
	// original layout; reopening and Esc closes it again; widening restores
	// the normal side-by-side layout and keeps the demo approval state.
	jnyOpenViaPalette(t, a, tt, 14, "版本更新", "v0.3.17 变更摘要")
	tt.Resize(900, 900)
	tt.Advance(750 * time.Millisecond)
	if !a.PanelOpen() {
		t.Fatalf("page 14 panel should start open at 900x900")
	}
	if !a.SidebarFolded() {
		t.Errorf("page 14 at 900x900 with floating pane should auto-fold the sidebar")
	}
	if !jnyAccessible(tt, "收起右侧面板") {
		t.Errorf("floating right pane close control missing at 900x900")
	}
	if !jnyAccessible(tt, "展开侧栏") {
		t.Errorf("folded sidebar control missing at 900x900")
	}
	paneTitle, ok := tt.Find("待批事项")
	if !jnyAccessible(tt, "待批事项") || !ok || paneTitle.X < 500 {
		t.Errorf("floating right pane content not on the right at 900x900: %+v ok=%v accessible=%v", paneTitle, ok, jnyAccessible(tt, "待批事项"))
	}
	before, ok := tt.Find("v0.3.17 变更摘要")
	if !ok {
		t.Fatalf("page 14 content missing before closing the floating pane")
	}
	tt.ClickAt(ui.Point{X: 200, Y: 300})
	tt.Advance(750 * time.Millisecond)
	if a.PanelOpen() {
		t.Errorf("clicking the scrim did not close the floating right pane")
	}
	if a.SidebarFolded() {
		t.Errorf("sidebar did not restore after closing the floating pane")
	}
	if jnyAccessible(tt, "收起右侧面板") {
		t.Errorf("floating right pane close control still accessible after scrim close")
	}
	if jnyAccessible(tt, "待批事项") {
		t.Errorf("floating right pane still accessible after scrim close")
	}
	if !tt.HasText("v0.3.17 变更摘要") {
		t.Errorf("page 14 content disappeared after closing the floating pane")
	}
	if !jnyAccessible(tt, "收起侧栏") {
		t.Errorf("sidebar restore control missing after closing the floating pane")
	}
	after, ok := tt.Find("v0.3.17 变更摘要")
	if !ok || after.X <= before.X+150 || after.W >= before.W-100 {
		t.Errorf("main card did not recover the original sidebar layout: before=%+v after=%+v", before, after)
	}
	if ap := d.Approval("hot-update-14"); ap == nil || ap.Status != ApprovalApproved {
		t.Errorf("approval state lost while closing the floating pane: %+v", ap)
	}

	if err := tt.Click("切换右侧面板"); err != nil {
		t.Fatalf("reopen floating pane: %v", err)
	}
	tt.Advance(750 * time.Millisecond)
	if !a.PanelOpen() {
		t.Fatalf("header toggle did not reopen the floating right pane")
	}
	if !jnyAccessible(tt, "收起右侧面板") {
		t.Errorf("floating right pane close control missing after reopen")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(750 * time.Millisecond)
	if a.PanelOpen() {
		t.Errorf("Escape did not close the floating right pane")
	}
	if a.SidebarFolded() {
		t.Errorf("sidebar did not restore after Escape closed the floating pane")
	}

	tt.Resize(1440, 900)
	tt.Advance(750 * time.Millisecond)
	if err := tt.Click("切换右侧面板"); err != nil {
		t.Fatalf("reopen side-by-side pane at 1440: %v", err)
	}
	tt.Advance(750 * time.Millisecond)
	if !a.PanelOpen() {
		t.Errorf("panel should reopen side by side at 1440x900")
	}
	if !jnyAccessible(tt, "待批事项") || !jnyAccessible(tt, "已批准") {
		t.Errorf("approval state missing from the reopened page 14 pane")
	}
	if jnyAccessible(tt, "收起右侧面板") {
		t.Errorf("side-by-side layout at 1440 must not show the floating close control")
	}

	// Narrow window (390x844): page 14 inlines 待批事项; open/close the drawer
	// over its scrim; then every one of the 18 pages is still reachable via
	// Ctrl+K with no placeholder and its own content, with the draft intact.
	tt.Resize(390, 844)
	tt.Advance(750 * time.Millisecond)
	if !jnyAccessible(tt, "打开导航菜单") {
		t.Errorf("narrow 390x844 header missing the drawer button")
	}
	if !jnyAccessible(tt, "待批事项") || !jnyAccessible(tt, "已批准") || !jnyAccessible(tt, "1 项待定") {
		t.Errorf("page 14 at 390x844 did not inline the approval state: %q", tt.Texts())
	}
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("open narrow drawer: %v", err)
	}
	if !a.DrawerOpen() {
		t.Fatalf("narrow drawer did not open")
	}
	tt.ClickAt(ui.Point{X: 385, Y: 400})
	if a.DrawerOpen() {
		t.Errorf("clicking the drawer scrim did not close the narrow drawer")
	}
	jnySweepAllPages(t, a, tt, "narrow 390x844")
	if got := d.Draft(SessionMioMain); got != jnyDraft || !tt.HasText(jnyDraft) {
		t.Errorf("draft lost in narrow sweep: %q", got)
	}
	// Narrow current-page tools sheet: open page 01's panel from the drawer,
	// verify the real panel content, press its scrim to close it, and check
	// the original page and its draft come back.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("narrow drawer for tools sheet: %v", err)
	}
	if err := tt.Click("本页工具 · 看板"); err != nil {
		t.Fatalf("open narrow page 01 tools sheet: %v", err)
	}
	tt.Frame()
	if !jnyAccessible(tt, "本页工具 · 看板") || !jnyAccessible(tt, "任务看板") {
		t.Errorf("narrow tools sheet did not show the real page 01 panel: %q", tt.Texts())
	}
	if a.DrawerOpen() {
		t.Errorf("narrow drawer stayed open behind the tools sheet")
	}
	tt.ClickAt(ui.Point{X: 385, Y: 400})
	tt.Frame()
	if jnyAccessible(tt, "本页工具 · 看板") || a.DrawerOpen() {
		t.Errorf("clicking the narrow tools sheet scrim did not close it")
	}
	if a.Page() != 1 || !tt.HasText(jnyDraft) || !tt.HasText("把侧栏和看板里的边框卡片清掉") {
		t.Errorf("original page 01 not restored after closing the narrow tools sheet")
	}

	// 125% and 150% window zoom: content lays out at 1152x720 and 960x600;
	// every page must remain reachable through the real palette with its own
	// content, and the draft must survive.
	tt.Resize(1440, 900)
	tt.Advance(750 * time.Millisecond)
	for _, zoom := range []float32{1.25, 1.5} {
		tt.SetZoom(zoom)
		tt.Frame()
		if a.Page() != 1 {
			jnyOpenViaPalette(t, a, tt, 1, "01", "把侧栏和看板里的边框卡片清掉")
		}
		jnySweepAllPages(t, a, tt, fmt.Sprintf("zoom %.2fx", zoom))
		if got := d.Draft(SessionMioMain); got != jnyDraft || !tt.HasText(jnyDraft) {
			t.Errorf("zoom %.2fx lost the draft: %q", zoom, got)
		}
	}

	// 125%/150% Windows display scale: device pixels per DIP change while
	// layout DIPs stay; the frame renders at the scaled pixel size and the
	// palette still navigates.
	tt.SetZoom(1)
	tt.Frame()
	for _, scale := range []float32{1.25, 1.5} {
		tt.SetScale(scale)
		tt.Frame()
		img := tt.Image()
		wantW, wantH := int(1440*scale), int(900*scale)
		if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
			t.Errorf("scale %.2f frame = %dx%d, want %dx%d", scale, img.Bounds().Dx(), img.Bounds().Dy(), wantW, wantH)
		}
		jnyOpenViaPalette(t, a, tt, 14, "版本更新", "v0.3.17 变更摘要")
		if !jnyAccessible(tt, "已批准") || !jnyAccessible(tt, "待批事项") {
			t.Errorf("scale %.2f: page 14 approval content missing", scale)
		}
		jnyOpenViaPalette(t, a, tt, 1, "01", "把侧栏和看板里的边框卡片清掉")
		if got := d.Draft(SessionMioMain); got != jnyDraft || !tt.HasText(jnyDraft) {
			t.Errorf("scale %.2f lost the draft: %q", scale, got)
		}
	}

	// Final sanity: still the same App/window, all pages registered, clean
	// runtime diagnostics checked by the deferred jnyCheckRuntime.
	if a.Page() != 1 || strings.TrimSpace(d.Draft(SessionMioMain)) != jnyDraft {
		t.Errorf("end state page=%d draft=%q", a.Page(), d.Draft(SessionMioMain))
	}
}
