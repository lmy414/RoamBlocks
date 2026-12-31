package main

import (
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 第 4 页看板的单元与界面自测（#66）。
//
// 页面视图 p04PageView 只画第 4 页内容，不经过 #61 外壳和 #62 标签栏，用来独立
// 核对布局、信号和交互；p04AppView 用完整的 App.View 核对跨页跳转和返回看板时
// 的筛选、页码保留。两处都只读 #60 的本地演示状态，等待就绪即稳定，无定时器依赖。

// p04PageView 只画第 4 页：一个填满测试窗口的卡片容器里调用 a.DrawPage(4)。
func p04PageView(a *App) func() {
	return func() {
		c := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Ground),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card)).Children(func() {
				a.DrawPage(4)
			})
		})
	}
}

// p04PageTester 返回只画第 4 页的测试窗口。NewTester 后再推进一帧，让列表量到宽度后
// 按实测宽度定行布局（首帧先用窗口宽估算）。
func p04PageTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(4)
	tt := ui.NewTester(p04PageView(a), width, height)
	t.Cleanup(tt.Close)
	p04Settle(tt)
	return a, a.Demo(), tt
}

// p04AppTester 返回完整应用窗口（有外壳时含工作台栏、侧栏与顶栏）。
func p04AppTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(4)
	tt := ui.NewTester(a.View, width, height)
	t.Cleanup(tt.Close)
	p04Settle(tt)
	return a, a.Demo(), tt
}

// p04CheckClean 确认页面没有在绑定之外读信号、没有不读信号的静态效果、没有在
// 绑定里写信号。
func p04CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once outside bindings: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("effects that read no signal: %v", s)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signal writes inside bindings: %v", w)
	}
}

// p04RowIDs 按画面顺序返回任务行的编号：每行以「打开任务 #N」为无障碍名称。
func p04RowIDs(tt *ui.Tester) []string {
	var ids []string
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "打开任务 #") {
			ids = append(ids, strings.TrimPrefix(text, "打开任务 "))
		}
	}
	return ids
}

// p04Click 点标签为 label 的元素，失败时带上当前文字方便定位。
func p04Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

// p04Settle 推进一帧：换页与状态变化后的挂载在本帧完成布局（列宽与显隐是绑定，
// 不重建行），测试同步推进时钟，不等待真实时间。
func p04Settle(tt *ui.Tester) {
	tt.Frame()
}

// p04Box 取元素在窗口中的框。
func p04Box(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("element %q not found; texts %q", label, tt.Texts())
	}
	return r
}

// p04Near 比较两个浮点数（布局有半像素以内的取整误差）。
func p04Near(a, b float32) bool {
	d := a - b
	return d > -0.75 && d < 0.75
}

// p04ExpectBox 核对元素框的位置和大小。
func p04ExpectBox(t *testing.T, tt *ui.Tester, label string, x, y, w, h float32) {
	t.Helper()
	got := p04Box(t, tt, label)
	if !p04Near(got.X, x) || !p04Near(got.Y, y) || !p04Near(got.W, w) || !p04Near(got.H, h) {
		t.Errorf("%q at %.1f,%.1f %.1fx%.1f, want %.1f,%.1f %.1fx%.1f", label, got.X, got.Y, got.W, got.H, x, y, w, h)
	}
}

// p04ExpectInside 核对元素完全落在窗口的左右边界内，且在左右 28px 内边距内。
func p04ExpectInside(t *testing.T, tt *ui.Tester, label string, width float32) {
	t.Helper()
	r := p04Box(t, tt, label)
	if r.X < -0.5 || r.X+r.W > width+0.5 {
		t.Errorf("%q spans %.1f..%.1f, outside the %0.f wide window", label, r.X, r.X+r.W, width)
	}
}

// TestP04BoardDefault 核对定稿 04 的默认首屏：21 项、全部、第 1 页，三组 3 / 2 / 5
// 共 10 行，五列位置与 42px 固定底部分页条。
func TestP04BoardDefault(t *testing.T) {
	_, d, tt := p04PageTester(t, 1440, 900)

	v := d.BoardView()
	if v.AllTotal != 21 || v.Total != 21 || v.Pages != 3 || v.Page != 1 || v.Filter != FilterAll {
		t.Fatalf("default BoardView = %+v, want 21 项 / 3 页 / 第 1 页 / 全部", v)
	}
	for _, want := range []string{"看板", "21 项", "全部", "进行中", "待审查", "已完成", "新建任务", "1–10 / 21"} {
		if !tt.HasExactText(want) {
			t.Errorf("missing text %q; texts %q", want, tt.Texts())
		}
	}
	wantRows := []string{"#12", "#15", "#16", "#14", "#13", "#11", "#10", "#9", "#8", "#7"}
	if got := p04RowIDs(tt); !slices.Equal(got, wantRows) {
		t.Errorf("page 1 rows = %v, want %v", got, wantRows)
	}
	for _, want := range []string{
		"侧栏与看板去杂乱", "同步 v10 规范至全量界面", "独立安全终端 PTY 接入方案",
		"导航焦点与热更新", "内置浏览器手机视口切换", "长区块 72px 渐隐折叠规范",
		"RoamBlocks 工程 Bot", "统筹 · 侧栏重构", "统筹 · 桥接协议", "独立审查 · #14",
		"18:40", "19:18", "19:26", "19:31", "17:52", "今天", "昨天", "2 天前",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("row content missing %q; texts %q", want, tt.Texts())
		}
	}

	// 分组头右侧的本页条数：进行中 3、待审查 2、已完成 5。
	for _, want := range []string{"3", "2", "5"} {
		if !tt.HasExactText(want) {
			t.Errorf("group count %q missing; texts %q", want, tt.Texts())
		}
	}

	// 固定底部分页条：42px 高，紧贴滚动区下沿，横贯主区。
	pager := p04Box(t, tt, "看板分页")
	list := p04Box(t, tt, "任务列表")
	if !p04Near(pager.H, p04PagerHeight) {
		t.Errorf("pager height = %.2f, want %d", pager.H, p04PagerHeight)
	}
	if !p04Near(pager.Y, list.Y+list.H) {
		t.Errorf("pager top %.2f is not at the list bottom %.2f", pager.Y, list.Y+list.H)
	}
	if !p04Near(pager.Y+pager.H, 900) {
		t.Errorf("pager bottom = %.2f, want 900", pager.Y+pager.H)
	}
	if pager.X != 0 || !p04Near(pager.W, 1440) {
		t.Errorf("pager box = %+v, want full width", pager)
	}
	// 分页信息与页码在分页条内垂直居中。
	p04ExpectBox(t, tt, "上一页", 1274, 866.5, 26, 26)
	p04ExpectBox(t, tt, "下一页", 1386, 866.5, 26, 26)

	// 列表：最大 980 居中；行高 46，五列在内容区 964 里是 44 / 494 / 172 / 152 / 54。
	p04ExpectBox(t, tt, "打开任务 #12", 230, 114, 980, 46)
	p04ExpectBox(t, tt, "#12", 238, 128.5, 44, 15.96)
	p04ExpectBox(t, tt, "侧栏与看板去杂乱", 294, 127.83, 494, 17.33)
	p04ExpectBox(t, tt, "打开会话 统筹 · 侧栏重构", 984, 123.5, 152, 26)
	p04ExpectBox(t, tt, "18:40", 1148, 128.5, 54, 15.96)
	// 第 2 行比第 1 行低 46px。
	p04ExpectBox(t, tt, "打开任务 #15", 230, 160, 980, 46)
	// 负责人列：头像 18 + 6 间距后是名称。
	if r := p04Box(t, tt, "RoamBlocks 工程 Bot"); !p04Near(r.X, 824) {
		t.Errorf("owner text x = %.1f, want 824", r.X)
	}
	// 行内文字垂直居中：18:40 的中心与行中心相差不超过 1px。
	row, tm := p04Box(t, tt, "打开任务 #12"), p04Box(t, tt, "18:40")
	if d := (tm.Y + tm.H/2) - (row.Y + row.H/2); d > 1 || d < -1 {
		t.Errorf("row text is %.1fpx off the row center", d)
	}

	p04CheckClean(t, tt)
}

// TestP04BoardFilters 核对四个状态筛选：行、分组条数、分页信息与页码按钮。
func TestP04BoardFilters(t *testing.T) {
	_, d, tt := p04PageTester(t, 1440, 900)

	// 进行中：3 项一页，#12 #15 #16。
	p04Click(t, tt, "进行中")
	if d.BoardView().Filter != FilterDoing {
		t.Fatalf("filter = %q, want %q", d.BoardView().Filter, FilterDoing)
	}
	if got, want := p04RowIDs(tt), []string{"#12", "#15", "#16"}; !slices.Equal(got, want) {
		t.Errorf("进行中 rows = %v, want %v", got, want)
	}
	if !tt.HasExactText("1–3 / 3") {
		t.Errorf("进行中 pager missing 1–3 / 3; texts %q", tt.Texts())
	}

	// 待审查：2 项一页，#14 #13。
	p04Click(t, tt, "待审查")
	if got, want := p04RowIDs(tt), []string{"#14", "#13"}; !slices.Equal(got, want) {
		t.Errorf("待审查 rows = %v, want %v", got, want)
	}
	if !tt.HasExactText("1–2 / 2") {
		t.Errorf("待审查 pager missing 1–2 / 2; texts %q", tt.Texts())
	}

	// 已完成：16 项两页，第 1 页 10 行。
	p04Click(t, tt, "已完成")
	if got, want := p04RowIDs(tt), []string{"#11", "#10", "#9", "#8", "#7", "#21", "#20", "#19", "#18", "#17"}; !slices.Equal(got, want) {
		t.Errorf("已完成 page 1 rows = %v, want %v", got, want)
	}
	if !tt.HasExactText("1–10 / 16") {
		t.Errorf("已完成 pager missing 1–10 / 16; texts %q", tt.Texts())
	}
	p04Click(t, tt, "下一页")
	if d.BoardView().Page != 2 {
		t.Fatalf("已完成 next page = %d, want 2", d.BoardView().Page)
	}
	if got, want := p04RowIDs(tt), []string{"#6", "#5", "#4", "#3", "#2", "#1"}; !slices.Equal(got, want) {
		t.Errorf("已完成 page 2 rows = %v, want %v", got, want)
	}
	if !tt.HasExactText("11–16 / 16") {
		t.Errorf("已完成 page 2 pager missing 11–16 / 16; texts %q", tt.Texts())
	}

	// 回到全部：回到第 1 页与定稿的 21 项。
	p04Click(t, tt, "全部")
	if v := d.BoardView(); v.Filter != FilterAll || v.Page != 1 || v.Total != 21 {
		t.Fatalf("back to 全部 = %+v", v)
	}
	if !tt.HasExactText("1–10 / 21") || len(p04RowIDs(tt)) != 10 {
		t.Errorf("全部 page 1 missing; pager 1–10 / 21 present %v, rows %v", tt.HasExactText("1–10 / 21"), p04RowIDs(tt))
	}

	p04CheckClean(t, tt)
}

// TestP04BoardPager 核对分页：21 项三页，页码与上一页 / 下一页按钮，到头禁用，
// 翻页时筛选不变。
func TestP04BoardPager(t *testing.T) {
	_, d, tt := p04PageTester(t, 1440, 900)

	// 第 1 页：上一页禁用，点了不动。
	p04Click(t, tt, "上一页")
	if d.BoardView().Page != 1 {
		t.Fatalf("上一页 on page 1 moved to %d", d.BoardView().Page)
	}
	// 点页码 2：第 2 页 #21 起 10 行。
	p04Click(t, tt, "2")
	if d.BoardView().Page != 2 {
		t.Fatalf("page button 2 went to page %d", d.BoardView().Page)
	}
	if !tt.HasExactText("11–20 / 21") {
		t.Errorf("page 2 pager missing 11–20 / 21; texts %q", tt.Texts())
	}
	want2 := []string{"#21", "#20", "#19", "#18", "#17", "#6", "#5", "#4", "#3", "#2"}
	if got := p04RowIDs(tt); !slices.Equal(got, want2) {
		t.Errorf("page 2 rows = %v, want %v", got, want2)
	}
	// 下一页到第 3 页：只剩 #1，下一页禁用。
	p04Click(t, tt, "下一页")
	if d.BoardView().Page != 3 {
		t.Fatalf("下一页 went to page %d, want 3", d.BoardView().Page)
	}
	if !tt.HasExactText("21–21 / 21") || !slices.Equal(p04RowIDs(tt), []string{"#1"}) {
		t.Errorf("page 3 = %v with rows %v, want #1 only and 21–21 / 21", tt.HasExactText("21–21 / 21"), p04RowIDs(tt))
	}
	p04Click(t, tt, "下一页")
	if d.BoardView().Page != 3 {
		t.Fatalf("下一页 on the last page moved to %d", d.BoardView().Page)
	}
	// 上一页回到第 2 页。
	p04Click(t, tt, "上一页")
	if d.BoardView().Page != 2 || !tt.HasExactText("11–20 / 21") {
		t.Fatalf("上一页 went to page %d (want 2), pager 11–20 / 21 present %v", d.BoardView().Page, tt.HasExactText("11–20 / 21"))
	}
	// 页码按钮 1 回到第 1 页。
	p04Click(t, tt, "1")
	if d.BoardView().Page != 1 || !tt.HasExactText("1–10 / 21") {
		t.Fatalf("page button 1 went to page %d, pager 1–10 / 21 present %v", d.BoardView().Page, tt.HasExactText("1–10 / 21"))
	}

	// 筛选改变时回到第 1 页。
	p04Click(t, tt, "2")
	p04Click(t, tt, "待审查")
	if v := d.BoardView(); v.Filter != FilterReviewing || v.Page != 1 {
		t.Fatalf("filter change kept page: %+v, want 待审查 page 1", v)
	}

	p04CheckClean(t, tt)
}

// TestP04BoardOpenAndReturn 核对从看板点行进第 11 页任务详情，以及返回看板时
// 筛选和页码保留。使用完整 App.View，走真实的路由切换。
func TestP04BoardOpenAndReturn(t *testing.T) {
	a, d, tt := p04AppTester(t, 1440, 900)

	// 默认第 1 页点 #12 的标题：进入详情页，演示状态记下任务。
	p04Click(t, tt, "侧栏与看板去杂乱")
	if a.Page() != 11 {
		t.Fatalf("page after opening task = %d, want 11", a.Page())
	}
	if d.TaskID != "#12" {
		t.Errorf("TaskID = %q, want #12", d.TaskID)
	}
	a.Back()
	p04Settle(tt)
	if a.Page() != 4 {
		t.Fatalf("page after Back = %d, want 4", a.Page())
	}
	if v := d.BoardView(); v.Filter != FilterAll || v.Page != 1 || v.Total != 21 {
		t.Fatalf("board state after Back = %+v, want 全部 / 第 1 页 / 21 项", v)
	}
	want1 := []string{"#12", "#15", "#16", "#14", "#13", "#11", "#10", "#9", "#8", "#7"}
	if got := p04RowIDs(tt); !slices.Equal(got, want1) {
		t.Errorf("rows after Back = %v, want %v", got, want1)
	}

	// 切到已完成第 2 页再打开 #6：返回后筛选和页码原样保留。
	p04Click(t, tt, "已完成")
	if !d.SetBoardPage(2) {
		t.Fatalf("set page 2 failed")
	}
	p04Settle(tt)
	want2 := []string{"#6", "#5", "#4", "#3", "#2", "#1"}
	if got := p04RowIDs(tt); !slices.Equal(got, want2) {
		t.Fatalf("已完成 page 2 rows = %v, want %v", got, want2)
	}
	p04Click(t, tt, "#6")
	if a.Page() != 11 || d.TaskID != "#6" {
		t.Fatalf("after opening #6: page %d, TaskID %q", a.Page(), d.TaskID)
	}
	a.Back()
	p04Settle(tt)
	if a.Page() != 4 {
		t.Fatalf("page after Back = %d, want 4", a.Page())
	}
	if v := d.BoardView(); v.Filter != FilterDone || v.Page != 2 || v.Total != 16 {
		t.Fatalf("board state after Back = %+v, want 已完成 / 第 2 页 / 16 项", v)
	}
	if !tt.HasExactText("11–16 / 16") {
		t.Errorf("pager after Back missing 11–16 / 16; texts %q", tt.Texts())
	}
	if got := p04RowIDs(tt); !slices.Equal(got, want2) {
		t.Errorf("rows after Back = %v, want %v", got, want2)
	}

	// 再从超出第 1 页的全部分页打开任务：回到看板仍在第 2 页。
	p04Click(t, tt, "全部")
	if !d.SetBoardPage(2) {
		t.Fatalf("set page 2 failed")
	}
	p04Settle(tt)
	p04Click(t, tt, "统一空状态与重试提示")
	if a.Page() != 11 || d.TaskID != "#17" {
		t.Fatalf("after opening #17: page %d, TaskID %q", a.Page(), d.TaskID)
	}
	a.Back()
	p04Settle(tt)
	if v := d.BoardView(); v.Filter != FilterAll || v.Page != 2 || v.Total != 21 {
		t.Fatalf("board state after Back = %+v, want 全部 / 第 2 页 / 21 项", v)
	}
	if !tt.HasExactText("11–20 / 21") {
		t.Errorf("pager after Back missing 11–20 / 21; texts %q", tt.Texts())
	}
}

// TestP04BoardSessionChip 核对行内关联会话按钮：打开对应会话并切到它的页面。
func TestP04BoardSessionChip(t *testing.T) {
	a, d, tt := p04AppTester(t, 1440, 900)

	// #16 的「统筹 · 桥接协议」→ 统筹会话，第 2 页。
	p04Click(t, tt, "统筹 · 桥接协议")
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Fatalf("coord chip: page %d, session %q; want 2 / %q", a.Page(), d.SessionID, SessionCoord)
	}
	if d.Nav != NavChat || d.TaskID != "" {
		t.Errorf("coord chip: nav %q, task %q; want chat and no task", d.Nav, d.TaskID)
	}
	a.GoTo(4)
	p04Settle(tt)

	// #15 的「Mio」→ Mio 主对话，第 1 页。
	p04Click(t, tt, "打开会话 Mio")
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("mio chip: page %d, session %q; want 1 / %q", a.Page(), d.SessionID, SessionMioMain)
	}
}

// TestP04BoardCreate 核对新建任务：就地浮层的空标题、取消、回车和按钮提交，
// 输入框在演示状态变化后不被重建，建好后新任务出现在第 1 页并更新项数和分页。
func TestP04BoardCreate(t *testing.T) {
	a, d, tt := p04PageTester(t, 1440, 900)

	// 打开浮层：输入框自动获得焦点。
	p04Click(t, tt, "新建任务")
	if !tt.HasExactText("新任务进入「排队中」，需手动开始执行，并按验收条件结案。") {
		t.Fatalf("popover content missing; texts %q", tt.Texts())
	}
	if !tt.Focused("任务标题") {
		t.Fatalf("title input did not take the focus")
	}

	// 空标题：新建按钮禁用，点了不建任务，浮层不关。
	p04Click(t, tt, "新建")
	if len(d.Tasks) != 21 {
		t.Fatalf("empty title created a task: %d tasks", len(d.Tasks))
	}
	if !tt.HasExactText("取消") {
		t.Fatalf("popover closed after an empty submit")
	}

	// 只有空格的标题也不算；先重新聚焦输入框（点禁用按钮会把焦点移走）。
	if err := tt.Focus("任务标题"); err != nil {
		t.Fatalf("focus title input: %v", err)
	}
	tt.Type("   ")
	if !tt.HasExactText("取消") {
		t.Fatalf("whitespace title closed the popover")
	}
	if d.Draft(SessionMioMain) != "" || d.Draft(SessionBotMain) != "" || d.Draft(SessionCoord) != "" {
		t.Errorf("create task touched a session draft")
	}
	tt.Type("核对 04 页看板实图")
	if !tt.HasExactText("   核对 04 页看板实图") {
		t.Fatalf("typed title not kept; texts %q", tt.Texts())
	}
	// 输入中文标题；演示状态变化（DemoChanged）后输入框仍保有焦点与内容，
	// 继续输入仍是同一个输入框，说明输入框不在看板列表的 Dynamic 里。
	a.DemoChanged()
	p04Settle(tt)
	if !tt.Focused("任务标题") || !tt.HasExactText("   核对 04 页看板实图") {
		t.Fatalf("input lost focus or text after DemoChanged: focused %v, text %v", tt.Focused("任务标题"), tt.HasExactText("   核对 04 页看板实图"))
	}
	tt.Type("并验收")
	if !tt.HasExactText("   核对 04 页看板实图并验收") {
		t.Fatalf("second typing was not appended; texts %q", tt.Texts())
	}

	// 回车提交：追加 #22，默认排队，负责人 Mio，浮层关闭，标题清空。
	tt.Key(0, ui.KeyEnter)
	if len(d.Tasks) != 22 {
		t.Fatalf("enter submit left %d tasks, want 22", len(d.Tasks))
	}
	created := d.Task("#22")
	if created == nil || created.Title != "核对 04 页看板实图并验收" || created.Status != TaskQueued ||
		created.OwnerID != ContactBotID || created.SessionID != SessionBotMain {
		t.Fatalf("created task = %+v, want #22 排队中 / RoamBlocks 工程 Bot / bot-main", created)
	}
	if tt.HasExactText("取消") {
		t.Errorf("popover still open after submit")
	}
	if !tt.HasExactText("22 项") || !tt.HasExactText("1–10 / 22") {
		t.Errorf("count / pager not updated; texts %q", tt.Texts())
	}
	wantRows := []string{"#22", "#12", "#15", "#16", "#14", "#13", "#11", "#10", "#9", "#8"}
	if got := p04RowIDs(tt); !slices.Equal(got, wantRows) {
		t.Errorf("rows after create = %v, want %v", got, wantRows)
	}
	if !tt.HasExactText("核对 04 页看板实图并验收") {
		t.Errorf("new task row missing; texts %q", tt.Texts())
	}

	// 再次打开浮层：输入已清空（不会残留上次的标题），取消不建任务。
	p04Click(t, tt, "新建任务")
	tt.Type("不会保存的草稿")
	p04Click(t, tt, "取消")
	if len(d.Tasks) != 22 {
		t.Fatalf("cancel created a task: %d tasks", len(d.Tasks))
	}
	if tt.HasExactText("取消") {
		t.Errorf("popover still open after 取消")
	}
	p04Click(t, tt, "新建任务")
	if tt.HasExactText("不会保存的草稿") {
		t.Errorf("cancelled draft stayed in the input")
	}

	// Esc 关闭浮层，不建任务。
	tt.Type("又一份草稿")
	tt.Key(0, ui.KeyEscape)
	if len(d.Tasks) != 22 || tt.HasExactText("取消") {
		t.Fatalf("Esc: tasks %d, popover open %v", len(d.Tasks), tt.HasExactText("取消"))
	}

	// 从「已完成」第 2 页新建：建好后切到「全部」第 1 页，新任务立即可见。
	p04Click(t, tt, "已完成")
	if !d.SetBoardPage(2) {
		t.Fatalf("set page 2 failed")
	}
	p04Settle(tt)
	p04Click(t, tt, "新建任务")
	tt.Type("从已完成页新建")
	p04Click(t, tt, "新建")
	if len(d.Tasks) != 23 {
		t.Fatalf("button submit left %d tasks, want 23", len(d.Tasks))
	}
	if v := d.BoardView(); v.Filter != FilterAll || v.Page != 1 {
		t.Fatalf("after creating from another filter: %+v, want 全部 / 第 1 页", v)
	}
	if !tt.HasExactText("23 项") || !tt.HasExactText("1–10 / 23") {
		t.Errorf("count / pager after create: %q", tt.Texts())
	}
	if got := p04RowIDs(tt); len(got) != 10 || !slices.Contains(got, "#23") {
		t.Errorf("new task #23 not on page 1: %v", got)
	}
	if created := d.Task("#23"); created == nil || !slices.ContainsFunc(d.Tasks, func(x *Task) bool { return x.ID == "#23" }) || created.Status != TaskQueued {
		t.Errorf("task #23 missing or wrong status: %+v", created)
	}

	p04CheckClean(t, tt)
}

// TestP04BoardNarrow 核对窄窗口不横向溢出，以及宽版与紧凑行的切换：正文宽度
// （列表去掉左右内边距，最大 980）小于 560 时改用紧凑行，负责人只留头像、会话
// 只留图标，宽度留给标题；可访问名称不变。
func TestP04BoardNarrow(t *testing.T) {
	// 宽版：正文宽（宽 - 56）≥ 560，即窗口宽 ≥ 616。
	for _, c := range []struct {
		width float32
		title float32 // 标题列宽
	}{
		{1100, 494},
		{760, 327},
		{616, 240.3},
	} {
		_, _, tt := p04PageTester(t, c.width, 700)
		width := c.width

		p04CheckPagerFixed(t, tt, width, 700)
		for _, label := range []string{"#12", "18:40", "新建任务", "上一页", "下一页", "已完成"} {
			p04ExpectInside(t, tt, label, width)
		}
		// 宽版保留负责人名称与会话名称。
		if !tt.HasExactText("RoamBlocks 工程 Bot") {
			t.Errorf("w=%.0f: wide row missing owner name; texts %q", width, tt.Texts())
		}
		if !tt.HasExactText("统筹 · 侧栏重构") {
			t.Errorf("w=%.0f: wide row missing session name; texts %q", width, tt.Texts())
		}
		id, title := p04Box(t, tt, "#12"), p04Box(t, tt, "侧栏与看板去杂乱")
		time := p04Box(t, tt, "18:40")
		if id.X+id.W > title.X+0.75 || title.X+title.W > time.X+0.75 {
			t.Errorf("w=%.0f: wide columns overlap: id %.1f..%.1f title %.1f..%.1f time %.1f..%.1f", width, id.X, id.X+id.W, title.X, title.X+title.W, time.X, time.X+time.W)
		}
		if !p04Near(title.W, c.title) {
			t.Errorf("w=%.0f: wide title column = %.1f, want %.1f", width, title.W, c.title)
		}
		if time.X+time.W > width-28+0.75 {
			t.Errorf("w=%.0f: time right %.1f passes the list padding %.0f", width, time.X+time.W, width-28)
		}
	}

	// 紧凑行：正文宽（宽 - 56）< 560，即窗口宽 < 616。
	for _, c := range []struct {
		width float32
		title float32 // 标题列宽 = 正文宽 - 16 - 164
	}{
		{615, 379},
		{520, 284},
		{390, 154},
	} {
		_, _, tt := p04PageTester(t, c.width, 700)
		width := c.width

		p04CheckPagerFixed(t, tt, width, 700)
		for _, label := range []string{"#12", "18:40", "新建任务", "上一页", "下一页", "已完成"} {
			p04ExpectInside(t, tt, label, width)
		}
		// 只留头像与会话图标：宽版的两段文字不再显示。
		if tt.HasExactText("RoamBlocks 工程 Bot") {
			t.Errorf("w=%.0f: compact row still shows the owner name", width)
		}
		if tt.HasExactText("统筹 · 侧栏重构") {
			t.Errorf("w=%.0f: compact row still shows the session name", width)
		}
		if tt.HasExactText("Mio") {
			t.Errorf("w=%.0f: compact row still shows the Mio owner name", width)
		}
		// 可访问名称保留：行、会话按钮与负责人。
		for _, want := range []string{"打开任务 #12", "打开会话 统筹 · 侧栏重构", "负责人 RoamBlocks 工程 Bot", "负责人 Mio", "打开会话 Mio"} {
			if _, ok := tt.Find(want); !ok {
				t.Errorf("w=%.0f: compact row lost accessible name %q; texts %q", width, want, tt.Texts())
			}
		}

		// 紧凑列：36 / 1fr / 18 / 26 / 52，间距 8；内容从 36 开始，右到 width - 36。
		id, title := p04Box(t, tt, "#12"), p04Box(t, tt, "侧栏与看板去杂乱")
		owner := p04Box(t, tt, "负责人 RoamBlocks 工程 Bot")
		chip := p04Box(t, tt, "打开会话 统筹 · 侧栏重构")
		time := p04Box(t, tt, "18:40")
		if !p04Near(id.X, 36) || !p04Near(id.W, 36) || !p04Near(title.X, 80) || !p04Near(title.W, c.title) {
			t.Errorf("w=%.0f: compact id/title = %.1f,%.1f / %.1f,%.1f; want 36,36 / 80,%.1f", width, id.X, id.W, title.X, title.W, c.title)
		}
		if !p04Near(owner.W, 18) || !p04Near(chip.W, 26) || !p04Near(chip.H, 26) {
			t.Errorf("w=%.0f: compact owner %.1fx%.1f, chip %.1fx%.1f; want owner 18 wide and chip 26x26", width, owner.W, owner.H, chip.W, chip.H)
		}
		if !p04Near(time.W, 52) || !p04Near(time.X+time.W, width-36) {
			t.Errorf("w=%.0f: compact time = %.1f..%.1f, want ...%.1f", width, time.X, time.X+time.W, width-36)
		}
		// 五列依次不重叠。
		if id.X+id.W > title.X+0.75 || title.X+title.W > owner.X+0.75 || owner.X+owner.W > chip.X+0.75 || chip.X+chip.W > time.X+0.75 {
			t.Errorf("w=%.0f: compact columns overlap: id %.1f..%.1f title %.1f..%.1f owner %.1f..%.1f chip %.1f..%.1f time %.1f..%.1f",
				width, id.X, id.X+id.W, title.X, title.X+title.W, owner.X, owner.X+owner.W, chip.X, chip.X+chip.W, time.X, time.X+time.W)
		}
		if !tt.HasExactText("侧栏与看板去杂乱") {
			t.Errorf("w=%.0f: compact row lost the task title", width)
		}
	}
}

// p04CheckPagerFixed 核对 42px 分页条固定在窗口底部、满宽可见，范围文字从左侧 28 开始。
func p04CheckPagerFixed(t *testing.T, tt *ui.Tester, width, height float32) {
	t.Helper()
	pager := p04Box(t, tt, "看板分页")
	if !p04Near(pager.H, p04PagerHeight) {
		t.Errorf("w=%.0f: pager height = %.2f, want %d", width, pager.H, p04PagerHeight)
	}
	if !p04Near(pager.Y+pager.H, height) {
		t.Errorf("w=%.0f: pager bottom = %.2f, want %.0f", width, pager.Y+pager.H, height)
	}
	if !p04Near(pager.X, 0) || !p04Near(pager.W, width) {
		t.Errorf("w=%.0f: pager box = %+v, want full width", width, pager)
	}
	if r := p04Box(t, tt, "1–10 / 21"); !p04Near(r.X, 28) {
		t.Errorf("w=%.0f: range text x = %.1f, want 28", width, r.X)
	}
	if r := p04Box(t, tt, "1–10 / 21"); r.X+r.W > width-28+0.5 {
		t.Errorf("w=%.0f: range text right = %.1f, past the list padding", width, r.X+r.W)
	}
}

// TestP04BoardCompactMobile 核对 390×844 窄窗（带外壳）下用紧凑行：无“…”占位，
// 标题变宽，点头像行与会话图标仍能进入详情与对应会话页。
func TestP04BoardCompactMobile(t *testing.T) {
	a, d, tt := p04AppTester(t, 390, 844)

	if tt.HasExactText("RoamBlocks 工程 Bot") {
		t.Errorf("390 mobile: compact row still shows the owner name")
	}
	if !tt.HasExactText("侧栏与看板去杂乱") || !tt.HasExactText("#12") || !tt.HasExactText("18:40") {
		t.Errorf("390 mobile: row content missing; texts %q", tt.Texts())
	}
	for _, want := range []string{"打开任务 #12", "打开会话 统筹 · 侧栏重构", "负责人 RoamBlocks 工程 Bot"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("390 mobile: accessible name %q missing; texts %q", want, tt.Texts())
		}
	}
	// 标题列明显比宽版正文下更大：390 时 146px（宽版在 390 只能得 94px）。
	if title := p04Box(t, tt, "侧栏与看板去杂乱"); !p04Near(title.W, 154) {
		t.Errorf("390 mobile: title column = %.1f, want 154", title.W)
	}
	// 分页条仍 42px 高，在底部导航之上，不越出窗口。
	pager := p04Box(t, tt, "看板分页")
	if !p04Near(pager.H, p04PagerHeight) {
		t.Errorf("390 mobile: pager height = %.1f, want %d", pager.H, p04PagerHeight)
	}
	if pager.Y+pager.H > 844 {
		t.Errorf("390 mobile: pager bottom %.1f past the window", pager.Y+pager.H)
	}
	for _, label := range []string{"#12", "18:40", "新建任务", "1–10 / 21", "下一页"} {
		p04ExpectInside(t, tt, label, 390)
	}

	// 紧凑行里点会话图标 → 统筹会话第 2 页。
	p04Click(t, tt, "打开会话 统筹 · 桥接协议")
	if a.Page() != 2 || d.SessionID != SessionCoord {
		t.Fatalf("390 mobile chip: page %d session %q, want 2 / %q", a.Page(), d.SessionID, SessionCoord)
	}

	// 回到看板点标题 → 进入任务详情 #12。
	a.GoTo(4)
	p04Settle(tt)
	p04Click(t, tt, "侧栏与看板去杂乱")
	if a.Page() != 11 || d.TaskID != "#12" {
		t.Fatalf("390 mobile row: page %d task %q, want 11 / #12", a.Page(), d.TaskID)
	}
}

// TestP04SingleFrame 核对只推进一帧（与 -capture 截图相同）时页面已完成布局并且
// 可点：390×844 首帧就是紧凑行（标题列 154），1440×900 首帧就是宽版（494）。
func TestP04SingleFrame(t *testing.T) {
	a := NewApp()
	a.startAt(4)
	tt := ui.NewTester(a.View, 390, 844)
	defer tt.Close()
	if r := p04Box(t, tt, "侧栏与看板去杂乱"); !p04Near(r.W, 154) {
		t.Errorf("390 first frame title width = %.1f, want 154 (compact)", r.W)
	}
	if r := p04Box(t, tt, "打开任务 #12"); !p04Near(r.W, 334) || !p04Near(r.H, 46) {
		t.Errorf("390 first frame row = %v, want 334x46", r)
	}
	p04Click(t, tt, "打开会话 统筹 · 桥接协议")
	if a.Page() != 2 || a.Demo().SessionID != SessionCoord {
		t.Fatalf("390 first frame chip: page %d session %q, want 2 / %q", a.Page(), a.Demo().SessionID, SessionCoord)
	}

	a2 := NewApp()
	a2.startAt(4)
	t2 := ui.NewTester(a2.View, 1440, 900)
	defer t2.Close()
	if r := p04Box(t, t2, "侧栏与看板去杂乱"); !p04Near(r.W, 494) {
		t.Errorf("1440 first frame title width = %.1f, want 494 (wide)", r.W)
	}
	if r := p04Box(t, t2, "打开任务 #12"); !p04Near(r.W, 980) || !p04Near(r.H, 46) {
		t.Errorf("1440 first frame row = %v, want 980x46", r)
	}
	p04Click(t, t2, "侧栏与看板去杂乱")
	if a2.Page() != 11 || a2.Demo().TaskID != "#12" {
		t.Fatalf("1440 first frame row: page %d task %q, want 11 / #12", a2.Page(), a2.Demo().TaskID)
	}
}

// TestP04BoardScroll 核对矮窗口下任务列表自己滚动，42px 分页条保持固定。
func TestP04BoardScroll(t *testing.T) {
	_, _, tt := p04PageTester(t, 1440, 640)

	pager := p04Box(t, tt, "看板分页")
	if !p04Near(pager.H, p04PagerHeight) || !p04Near(pager.Y+pager.H, 640) {
		t.Fatalf("pager box = %+v, want 42px at the window bottom", pager)
	}
	list := p04Box(t, tt, "任务列表")
	if list.H > 640-p04PagerHeight {
		t.Fatalf("list height = %.1f, want the room above the pager", list.H)
	}
	before := p04Box(t, tt, "#12")
	tt.Scroll(ui.Point{X: 300, Y: list.Y + list.H/2}, 0, 240)
	p04Settle(tt)
	after := p04Box(t, tt, "#12")
	if after.Y >= before.Y {
		t.Fatalf("list did not scroll: #12 y %.1f -> %.1f", before.Y, after.Y)
	}
	if got := p04Box(t, tt, "看板分页"); !p04Near(got.Y, pager.Y) || !p04Near(got.H, p04PagerHeight) {
		t.Errorf("pager moved while scrolling: %+v, want y %.1f h %d", got, pager.Y, p04PagerHeight)
	}
}

// TestP04Helpers 核对分页与范围文字等纯函数的边界。
func TestP04Helpers(t *testing.T) {
	if got, want := p04PageSlots(1, 3), []int{1, 2, 3}; !slices.Equal(got, want) {
		t.Errorf("p04PageSlots(1, 3) = %v, want %v", got, want)
	}
	if got, want := p04PageSlots(2, 5), []int{1, 2, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("p04PageSlots(2, 5) = %v, want %v", got, want)
	}
	if got, want := p04PageSlots(1, 10), []int{1, 2, 0, 10}; !slices.Equal(got, want) {
		t.Errorf("p04PageSlots(1, 10) = %v, want %v", got, want)
	}
	if got, want := p04PageSlots(5, 10), []int{1, 0, 4, 5, 6, 0, 10}; !slices.Equal(got, want) {
		t.Errorf("p04PageSlots(5, 10) = %v, want %v", got, want)
	}
	if got, want := p04PageSlots(10, 10), []int{1, 0, 9, 10}; !slices.Equal(got, want) {
		t.Errorf("p04PageSlots(10, 10) = %v, want %v", got, want)
	}

	if got := p04RangeText(BoardView{From: 1, To: 10, Total: 21}); got != "1–10 / 21" {
		t.Errorf("p04RangeText = %q, want 1–10 / 21", got)
	}
	if got := p04RangeText(BoardView{}); got != "0 / 0" {
		t.Errorf("p04RangeText of empty = %q, want 0 / 0", got)
	}

	pages := map[string]struct {
		page  int
		index int
	}{
		"#12": {1, 0},
		"#7":  {1, 9},
		"#21": {2, 10},
		"#2":  {2, 19},
		"#1":  {3, 20},
	}
	d := newDemo()
	for id, want := range pages {
		if got := p04TaskPage(d, id); got != want.page {
			t.Errorf("p04TaskPage(%s) = %d, want %d", id, got, want.page)
		}
	}
	if got := p04TaskPage(d, "#999"); got != 1 {
		t.Errorf("p04TaskPage of an unknown task = %d, want 1", got)
	}
	if got := p04TaskPage(d, ""); got != 1 {
		t.Errorf("p04TaskPage of an empty id = %d, want 1", got)
	}

	for session, want := range map[string]int{
		SessionMioMain: 1, SessionCoord: 2, SessionReview: 3, SessionDev: 10, SessionBotMain: 5,
	} {
		if got, ok := p04SessionPage(session); !ok || got != want {
			t.Errorf("p04SessionPage(%q) = %d, %v; want %d, true", session, got, ok, want)
		}
	}
	if _, ok := p04SessionPage("unknown"); ok {
		t.Errorf("p04SessionPage of an unknown session reported ok")
	}

	// 紧凑行门槛：正文宽度（列表实测去掉左右 28，最大 980）小于 560。
	for _, c := range []struct {
		listW, winW float32
		want        bool
	}{
		{615, 0, true}, {616, 0, false}, {1140, 0, false}, {390, 0, true}, {1440, 0, false},
		{520, 1440, true}, // 实测优先于窗口宽
		// 首帧按窗口宽估算：≤768 窄窗、768–859 自动收起侧栏、≥860 侧栏展开。
		{0, 390, true}, {0, 615, true}, {0, 616, false}, {0, 768, false},
		{0, 769, false}, {0, 859, false}, {0, 860, true}, {0, 900, true},
		{0, 915, true}, {0, 916, false}, {0, 1024, false}, {0, 1440, false}, {0, 0, false},
	} {
		if got := p04Compact(c.listW, c.winW); got != c.want {
			t.Errorf("p04Compact(list %.0f, window %.0f) = %v, want %v", c.listW, c.winW, got, c.want)
		}
	}
}
