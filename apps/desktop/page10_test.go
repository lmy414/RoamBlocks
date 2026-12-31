package main

// 第 10 页（#76）的单元与界面自测。
//
// p10PageView 只画第 10 页主区（804×832），p10PanelView 只画右栏（328×832），
// 完整 App.View 另外核对与外壳、#62 顶栏/工具标签和 #63 输入器的 1440×900 集成。

import (
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func p10PageView(a *App) func() {
	return func() {
		c := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
		).Children(func() {
			ui.Dynamic(func() { a.DrawPage(p10Page) })
		})
	}
}

func p10PanelView(a *App) func() {
	return func() {
		c := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card),
		).Children(func() {
			a.DrawPanel()
		})
	}
}

func p10NewPageTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(p10Page)
	tt := ui.NewTesterWith(p10PageView(a), width, height, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 14, 0, 0, time.Local),
	})
	t.Cleanup(tt.Close)
	return a, a.Demo(), tt
}

func p10NewPanelTester(t *testing.T, width, height float32) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(p10Page)
	tt := ui.NewTester(p10PanelView(a), width, height)
	t.Cleanup(tt.Close)
	return a, a.Demo(), tt
}

func p10NewFullTester(t *testing.T) (*App, *Demo, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(p10Page)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 14, 0, 0, time.Local),
	})
	t.Cleanup(tt.Close)
	return a, a.Demo(), tt
}

func p10Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q：%v；当前文字 %q", label, err, tt.Texts())
	}
	tt.Frame()
}

func p10Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树找不到角色 %v 名称 %q；当前文字 %q", role, name, tt.Texts())
	}
	return info
}

func p10Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if got < want-1.5 || got > want+1.5 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p10CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("绑定之外读取了信号：%v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("有不读取信号的静态效果：%v", se)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("在绑定里写了信号：%v", w)
	}
}

// TestP10InitialDesign checks the opening 1440×900 frame: the context strip,
// the dev conversation seed, the composer and the 文件 panel with its default
// changed file and diff.
func TestP10InitialDesign(t *testing.T) {
	a, d, tt := p10NewFullTester(t)

	if got := a.Page(); got != p10Page {
		t.Fatalf("page = %d, want %d", got, p10Page)
	}
	sess := d.Session(SessionDev)
	if sess == nil {
		t.Fatal("Demo 缺少开发会话 dev")
	}
	if sess.TaskID != "#12" || sess.TaskLink != "#12 侧栏与看板去杂乱" {
		t.Fatalf("开发会话关联任务 = %q / %q", sess.TaskID, sess.TaskLink)
	}
	for _, want := range []string{
		"wt/sidebar-cleanup", "3 个文件已修改", "开发中", "#12 侧栏与看板去杂乱",
		"改完后把侧栏和分页条的 Diff 列在右侧，我核对完就交给独立审查。",
		"RoamBlocks 工程 Bot", "19:14",
		"git diff --stat wt/sidebar-cleanup", "+34 -18",
		"已在独立工作树", "完成清理：去掉侧栏嵌套边框，固定历史底部分页条高度为", "并保留原仓库主分支未改动。",
		"右侧「文件」面板已定位到", "可直接核对 3 处改动。",
		"Claude Opus 4", "高", "41%",
		"变更 3", "全部文件",
		"ui/tone/sidebar.css", "ui/tone/pager.tsx", "plugins/bridge/client.ts",
		"+18", "-9", "+12", "-4", "+4", "-5",
		"UTF-8",
		"@@ -18,14 +18,13 @@ .mio-zone {",
		"- border: 1px solid var(--line-strong);",
		"- border-radius: 10px;",
		"+ border-bottom: 1px solid var(--line);",
		"+ margin-bottom: 4px;",
		" }",
		"@@ -44,10 +43,12 @@ .bot-row {",
		"  display: flex;",
		"- background: var(--bg-elevated);",
		"+ background: transparent;",
		"+ transition: background-color 140ms ease;",
		".bot-row:hover { background: var(--bg-hover); }",
		"展开完整文件（剩余 48 行）",
		"owner/RoamBlocks · 独立工作树", "切至内置浏览器 Ctrl+B",
	} {
		if !tt.HasText(want) {
			t.Errorf("首屏缺少文字 %q；texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("ui/tone/board.css") {
		t.Error("默认变更范围不应列出未修改文件")
	}
	if tt.HasText(".sb-scroll { padding: 0 10px 12px; }") {
		t.Error("默认折叠时不应显示完整文件续行")
	}
	if !tt.Checked("变更 3") || tt.Checked("全部文件") {
		t.Errorf("范围选中错误：变更 3=%v 全部文件=%v", tt.Checked("变更 3"), tt.Checked("全部文件"))
	}
	row := p10Access(t, tt, ui.RoleButton, "ui/tone/sidebar.css")
	if !row.Checked {
		t.Error("默认应选中 ui/tone/sidebar.css")
	}
	if pager := p10Access(t, tt, ui.RoleButton, "ui/tone/pager.tsx"); pager.Checked {
		t.Error("ui/tone/pager.tsx 默认不应选中")
	}

	// 主区几何：上下文条位于 52px 顶栏下方，链接右对齐；输入器沿用 #63 布局。
	link := p10Access(t, tt, ui.RoleButton, "#12 侧栏与看板去杂乱")
	p10Near(t, "上下文条任务链接 y", link.Bounds.Y, 70)
	p10Near(t, "上下文条任务链接高", link.Bounds.H, 16)
	p10Near(t, "上下文条任务链接右边缘", link.Bounds.X+link.Bounds.W, 1072)
	field := p10Access(t, tt, ui.RoleTextField, "消息")
	if field.Placeholder != "发消息，@ 或 /" {
		t.Errorf("输入器占位 = %q", field.Placeholder)
	}
	if !tt.Focused("消息") {
		t.Error("输入器未默认聚焦")
	}
	p10Near(t, "输入框 x", field.Bounds.X, 367)
	p10Near(t, "输入框 y", field.Bounds.Y, 795)
	p10Near(t, "输入框宽", field.Bounds.W, 654)
	p10Near(t, "输入框高", field.Bounds.H, 24)

	// 右栏几何：工具标签 52px 下方是 40px 工作树条、3 个 34px 文件行，底部
	// 固定 34px 折叠条与 32px 状态条。
	p10Near(t, "文件行 x", row.Bounds.X, 1104)
	p10Near(t, "文件行 y", row.Bounds.Y, 100)
	p10Near(t, "文件行宽", row.Bounds.W, 328)
	p10Near(t, "文件行高", row.Bounds.H, 34)
	row2 := p10Access(t, tt, ui.RoleButton, "ui/tone/pager.tsx")
	p10Near(t, "第二行 y", row2.Bounds.Y, 134)
	row3 := p10Access(t, tt, ui.RoleButton, "plugins/bridge/client.ts")
	p10Near(t, "第三行 y", row3.Bounds.Y, 168)
	fold := p10Access(t, tt, ui.RoleButton, "展开完整文件（剩余 48 行）")
	p10Near(t, "折叠条 x", fold.Bounds.X, 1104)
	p10Near(t, "折叠条 y", fold.Bounds.Y, 826)
	p10Near(t, "折叠条宽", fold.Bounds.W, 328)
	p10Near(t, "折叠条高", fold.Bounds.H, 34)
	chip := p10Access(t, tt, ui.RoleButton, "切至内置浏览器 Ctrl+B")
	p10Near(t, "浏览器入口 y", chip.Bounds.Y, 860)
	p10Near(t, "浏览器入口高", chip.Bounds.H, 32)
	p10Near(t, "浏览器入口右边缘", chip.Bounds.X+chip.Bounds.W, 1420)
	body, ok := tt.AccessNamed("代码差异")
	if !ok {
		t.Fatalf("找不到代码差异滚动区；texts=%q", tt.Texts())
	}
	p10Near(t, "代码差异 x", body.Bounds.X, 1104)
	p10Near(t, "代码差异 y", body.Bounds.Y, 236)
	p10Near(t, "代码差异宽", body.Bounds.W, 328)
	p10Near(t, "代码差异高", body.Bounds.H, 590)

	p10CheckClean(t, tt)
}

// TestP10PanelGeometryAndSegments checks the standalone panel geometry and the
// segmented scope control.
func TestP10PanelGeometryAndSegments(t *testing.T) {
	_, _, tt := p10NewPanelTester(t, 328, 832)

	row := p10Access(t, tt, ui.RoleButton, "ui/tone/sidebar.css")
	p10Near(t, "文件行 x", row.Bounds.X, 0)
	p10Near(t, "文件行 y", row.Bounds.Y, 40)
	p10Near(t, "文件行宽", row.Bounds.W, 328)
	p10Near(t, "文件行高", row.Bounds.H, 34)
	row2 := p10Access(t, tt, ui.RoleButton, "ui/tone/pager.tsx")
	p10Near(t, "第二行 y", row2.Bounds.Y, 74)
	row3 := p10Access(t, tt, ui.RoleButton, "plugins/bridge/client.ts")
	p10Near(t, "第三行 y", row3.Bounds.Y, 108)

	seg := p10Access(t, tt, ui.RoleButton, "变更 3")
	if !seg.Checked {
		t.Error("变更 3 应被选中")
	}
	if all := p10Access(t, tt, ui.RoleButton, "全部文件"); all.Checked {
		t.Error("全部文件默认不应选中")
	}
	fold := p10Access(t, tt, ui.RoleButton, "展开完整文件（剩余 48 行）")
	p10Near(t, "折叠条 y", fold.Bounds.Y, 766)
	p10Near(t, "折叠条宽", fold.Bounds.W, 328)
	p10Near(t, "折叠条高", fold.Bounds.H, 34)
	chip := p10Access(t, tt, ui.RoleButton, "切至内置浏览器 Ctrl+B")
	p10Near(t, "浏览器入口 y", chip.Bounds.Y, 800)
	p10Near(t, "浏览器入口高", chip.Bounds.H, 32)
	body, ok := tt.AccessNamed("代码差异")
	if !ok {
		t.Fatal("找不到代码差异滚动区")
	}
	p10Near(t, "代码差异 y", body.Bounds.Y, 176)
	p10Near(t, "代码差异高", body.Bounds.H, 590)
	p10CheckClean(t, tt)
}

// TestP10FileScopeAndSelection checks switching between 变更/全部文件, selecting
// files and the diff pane following the effective selection.
func TestP10FileScopeAndSelection(t *testing.T) {
	a, _, tt := p10NewPanelTester(t, 328, 832)
	st := p10StateFor(a)

	// 切到全部文件：出现静态文件，变更文件仍带统计，默认选中保持 sidebar.css。
	p10Click(t, tt, "全部文件")
	if st.scope.Peek() != 1 {
		t.Fatalf("scope = %d, want 1", st.scope.Peek())
	}
	for _, want := range []string{
		"ui/tone/board.css", "ui/tone/tokens.css",
		"plugins/bridge/protocol.ts", "plugins/bridge/README.md",
	} {
		if !tt.HasText(want) {
			t.Errorf("全部文件缺少 %q", want)
		}
	}
	if !tt.Checked("全部文件") || tt.Checked("变更 3") {
		t.Error("全部文件应被选中")
	}
	if !p10Access(t, tt, ui.RoleButton, "ui/tone/sidebar.css").Checked {
		t.Error("切换范围后应保持选中的变更文件 ui/tone/sidebar.css")
	}
	if !tt.HasText("@@ -18,14 +18,13 @@ .mio-zone {") {
		t.Error("切换范围后 Diff 仍应显示 sidebar.css")
	}
	// 未修改文件仍保留在列表的统计：三个变更文件的 +N -M 都在。
	for _, want := range []string{"+18", "-9", "+12", "-4", "+4", "-5"} {
		if !tt.HasExactText(want) {
			t.Errorf("全部文件缺少统计 %q", want)
		}
	}

	// 选择 pager.tsx：Diff 切换，选中态切换。
	p10Click(t, tt, "ui/tone/pager.tsx")
	if got := st.selected.Peek(); got != "ui/tone/pager.tsx" {
		t.Errorf("selected = %q", got)
	}
	if !p10Access(t, tt, ui.RoleButton, "ui/tone/pager.tsx").Checked ||
		p10Access(t, tt, ui.RoleButton, "ui/tone/sidebar.css").Checked {
		t.Error("选中态未切换")
	}
	if !tt.HasText("@@ -1,11 +1,15 @@ export function Pager(props: PagerProps) {") {
		t.Error("Diff 未切到 pager.tsx")
	}
	if tt.HasText("@@ -18,14 +18,13 @@ .mio-zone {") {
		t.Error("切到 pager.tsx 后仍显示 sidebar.css 差异")
	}

	// 选择未修改的 tokens.css：显示合成预览与对应剩余行数。
	p10Click(t, tt, "ui/tone/tokens.css")
	if !tt.HasText("  --bg-card: #141416;") {
		t.Errorf("tokens.css 预览缺失：%q", tt.Texts())
	}
	tokensLeft := len(p10Samples["ui/tone/tokens.css"].More)
	if !tt.HasExactText(fmt.Sprintf("展开完整文件（剩余 %d 行）", tokensLeft)) {
		t.Errorf("tokens.css 折叠条文字错误：%q", tt.Texts())
	}

	// 切回变更范围：tokens.css 不在其中，回退到第一个变更文件 sidebar.css。
	p10Click(t, tt, "变更 3")
	if st.scope.Peek() != 0 {
		t.Errorf("scope = %d, want 0", st.scope.Peek())
	}
	if tt.HasText("ui/tone/tokens.css") {
		t.Error("变更范围不应出现 tokens.css")
	}
	if !p10Access(t, tt, ui.RoleButton, "ui/tone/sidebar.css").Checked {
		t.Error("回退选中应为 sidebar.css")
	}
	if !tt.HasText("@@ -18,14 +18,13 @@ .mio-zone {") {
		t.Error("回退后 Diff 未显示 sidebar.css")
	}

	// 点击当前文件不改变任何状态。
	p10Click(t, tt, "ui/tone/sidebar.css")
	if st.selected.Peek() != "ui/tone/sidebar.css" || st.expanded.Peek() != "" {
		t.Errorf("点击当前文件后 selected=%q expanded=%q", st.selected.Peek(), st.expanded.Peek())
	}
	p10CheckClean(t, tt)
}

// TestP10ExpandFold checks 展开完整文件/收起完整文件, the 48-line sample and
// that switching files collapses the previous expansion.
func TestP10ExpandFold(t *testing.T) {
	a, _, tt := p10NewPanelTester(t, 328, 832)
	st := p10StateFor(a)

	if !tt.HasExactText("展开完整文件（剩余 48 行）") || tt.HasText("收起完整文件") {
		t.Errorf("初始折叠条错误：%q", tt.Texts())
	}
	if tt.HasText(".sb-scroll { padding: 0 10px 12px; }") {
		t.Error("折叠时不应出现续行")
	}
	bodyBefore, _ := tt.AccessNamed("代码差异")

	p10Click(t, tt, "展开完整文件（剩余 48 行）")
	if got := st.expanded.Peek(); got != "ui/tone/sidebar.css" {
		t.Errorf("expanded = %q", got)
	}
	if !tt.HasExactText("收起完整文件") || tt.HasText("展开完整文件（剩余 48 行）") {
		t.Errorf("展开后折叠条文字错误：%q", tt.Texts())
	}
	if !tt.HasText(".sb-scroll { padding: 0 10px 12px; }") {
		t.Errorf("展开后缺少续行：%q", tt.Texts())
	}
	if !tt.HasText(".pg-ellipsis { color: var(--ink-3); }") {
		t.Errorf("展开后缺少最后一行：%q", tt.Texts())
	}
	bodyAfter, _ := tt.AccessNamed("代码差异")
	p10Near(t, "展开后差异区高不变", bodyAfter.Bounds.H, bodyBefore.Bounds.H)

	p10Click(t, tt, "收起完整文件")
	if st.expanded.Peek() != "" {
		t.Errorf("收起后 expanded = %q", st.expanded.Peek())
	}
	if tt.HasText(".sb-scroll { padding: 0 10px 12px; }") {
		t.Error("收起后不应再有续行")
	}

	// 展开后再选另一个文件：展开态清空，折叠条显示新文件的剩余行数。
	p10Click(t, tt, "展开完整文件（剩余 48 行）")
	p10Click(t, tt, "ui/tone/pager.tsx")
	if st.expanded.Peek() != "" {
		t.Errorf("换文件后 expanded = %q，期望清空", st.expanded.Peek())
	}
	if tt.HasText(".sb-scroll { padding: 0 10px 12px; }") {
		t.Error("换文件后不应保留上一个文件的续行")
	}
	pagerLeft := len(p10Samples["ui/tone/pager.tsx"].More)
	if !tt.HasExactText(fmt.Sprintf("展开完整文件（剩余 %d 行）", pagerLeft)) {
		t.Errorf("pager.tsx 折叠条文字错误：%q", tt.Texts())
	}
	p10Click(t, tt, fmt.Sprintf("展开完整文件（剩余 %d 行）", pagerLeft))
	if !tt.HasText("function pageSlots(page: number, pages: number)") {
		t.Errorf("pager.tsx 展开缺少续行：%q", tt.Texts())
	}
	p10CheckClean(t, tt)
}

// TestP10AllFilesRender renders every sample in 全部文件 and checks its diff
// preview, fold count and expanded content.
func TestP10AllFilesRender(t *testing.T) {
	a, _, tt := p10NewPanelTester(t, 328, 832)
	st := p10StateFor(a)
	st.scope.Set(1)
	tt.Frame()

	all := p10AllFiles(a)
	if len(all) != len(p10WorkspaceOrder) {
		t.Fatalf("全部文件数 = %d，期望 %d", len(all), len(p10WorkspaceOrder))
	}
	for _, f := range all {
		st.selected.Set(f.Path)
		st.expanded.Set("")
		tt.Frame()
		if !p10Access(t, tt, ui.RoleButton, f.Path).Checked {
			t.Errorf("%s 未显示为选中", f.Path)
		}
		label := fmt.Sprintf("展开完整文件（剩余 %d 行）", len(f.More))
		if !tt.HasExactText(label) {
			t.Errorf("%s 折叠条不是 %q；texts=%q", f.Path, label, tt.Texts())
		}
		if len(f.Diff) > 0 {
			if !tt.HasText(f.Diff[0].Text) {
				t.Errorf("%s 缺少首行差异 %q", f.Path, f.Diff[0].Text)
			}
		}
		if len(f.More) > 0 {
			p10Click(t, tt, label)
			if !tt.HasText(strings.TrimSpace(f.More[0])) {
				t.Errorf("%s 展开后缺少续行 %q", f.Path, f.More[0])
			}
			p10Click(t, tt, "收起完整文件")
		}
	}
	p10CheckClean(t, tt)
}

func TestP10SamplesAndDemoData(t *testing.T) {
	if got := len(p10SidebarMore); got != 48 {
		t.Fatalf("sidebar.css 续行数 = %d，期望 48（定稿剩余 48 行）", got)
	}
	wantDiff := []p10DiffLine{
		p10Hunk("@@ -18,14 +18,13 @@ .mio-zone {"),
		p10Ctx("  padding: 2px 6px 10px;"),
		p10Del("- border: 1px solid var(--line-strong);"),
		p10Del("- border-radius: 10px;"),
		p10Add("+ border-bottom: 1px solid var(--line);"),
		p10Add("+ margin-bottom: 4px;"),
		p10Ctx(" }"),
		p10Hunk("@@ -44,10 +43,12 @@ .bot-row {"),
		p10Ctx("  display: flex;"),
		p10Del("- background: var(--bg-elevated);"),
		p10Add("+ background: transparent;"),
		p10Add("+ transition: background-color 140ms ease;"),
		p10Ctx(" }"),
		p10Add(".bot-row:hover { background: var(--bg-hover); }"),
	}
	gotDiff := p10Samples["ui/tone/sidebar.css"].Diff
	if len(gotDiff) != len(wantDiff) {
		t.Fatalf("sidebar Diff 行数 = %d，期望 %d", len(gotDiff), len(wantDiff))
	}
	for i := range wantDiff {
		if gotDiff[i] != wantDiff[i] {
			t.Errorf("sidebar Diff[%d] = %+v，期望 %+v", i, gotDiff[i], wantDiff[i])
		}
	}

	fallback := p10SampleFor("unknown/new.go")
	if len(fallback.Diff) == 0 || len(fallback.More) == 0 {
		t.Fatalf("未知路径缺少合成回退样本：%+v", fallback)
	}

	a := NewApp()
	a.startAt(p10Page)
	d := a.Demo()
	changed := p10ChangedFiles(a)
	task := d.Task("#12")
	if task == nil || len(changed) != len(task.Files) {
		t.Fatalf("变更文件数 = %d，Demo Files = %+v", len(changed), task)
	}
	for i, cf := range task.Files {
		f := changed[i]
		if f.Path != cf.Path || f.Add != cf.Add || f.Del != cf.Del || !f.Changed {
			t.Errorf("changed[%d] = %+v，期望来自 Demo 的 %+v", i, f, cf)
		}
		if len(f.Diff) == 0 || len(f.More) == 0 {
			t.Errorf("%s 缺少合成差异或续行", f.Path)
		}
	}
	all := p10AllFiles(a)
	seen := map[string]p10File{}
	for _, f := range all {
		seen[f.Path] = f
	}
	for _, cf := range task.Files {
		f, ok := seen[cf.Path]
		if !ok || !f.Changed || f.Add != cf.Add || f.Del != cf.Del {
			t.Errorf("全部文件缺少变更文件 %s：%+v", cf.Path, f)
		}
	}
	for _, path := range p10WorkspaceOrder {
		f, ok := seen[path]
		if !ok {
			t.Errorf("全部文件缺少 %s", path)
			continue
		}
		if !f.Changed && (f.Add != 0 || f.Del != 0) {
			t.Errorf("静态文件 %s 不应有增删数：+%d -%d", path, f.Add, f.Del)
		}
	}
	if _, f, ok := p10EffectiveFile(changed, "not/in/scope.css"); !ok || f.Path != "ui/tone/sidebar.css" {
		t.Errorf("超出范围的回退 = %+v, ok=%v", f, ok)
	}

	// 演示模型新增文件后：变更列表与全部文件都跟随，未知路径用合成回退。
	task.Files = append(task.Files, ChangedFile{Path: "ui/tone/extra.css", Add: 2, Del: 1})
	if got := len(p10ChangedFiles(a)); got != 4 {
		t.Errorf("追加后变更文件数 = %d，期望 4", got)
	}
	if f, ok := seenExtra(p10AllFiles(a)); !ok || f.Add != 2 || f.Del != 1 || !f.Changed {
		t.Errorf("追加的变更文件未进入全部文件：%+v", f)
	}
}

func seenExtra(files []p10File) (p10File, bool) {
	for _, f := range files {
		if f.Path == "ui/tone/extra.css" {
			return f, true
		}
	}
	return p10File{}, false
}

// TestP10OpenLinkedTaskAndBrowser checks the context-strip task link, the
// status-bar browser chip and the Ctrl/⌘+B shortcut.
func TestP10OpenLinkedTaskAndBrowser(t *testing.T) {
	t.Run("关联任务打开 #12 详情 11", func(t *testing.T) {
		a, d, tt := p10NewFullTester(t)
		p10Click(t, tt, "#12 侧栏与看板去杂乱")
		if a.Page() != 11 {
			t.Errorf("page = %d，期望 11", a.Page())
		}
		if task := d.ActiveTask(); task == nil || task.ID != "#12" {
			t.Errorf("ActiveTask = %+v，期望 #12", task)
		}
		if d.TaskID != "#12" || d.Nav != NavBoard {
			t.Errorf("TaskID=%q Nav=%q", d.TaskID, d.Nav)
		}
	})
	t.Run("状态条切至内置浏览器只换当前会话右栏工具", func(t *testing.T) {
		a, d, tt := p10NewPanelTester(t, 328, 832)
		p10Click(t, tt, "切至内置浏览器 Ctrl+B")
		if a.Page() != 10 {
			t.Errorf("page = %d，期望 10", a.Page())
		}
		if d.SessionID != SessionDev || d.Nav != NavChat || d.TaskID != "" {
			t.Errorf("SessionID=%q Nav=%q TaskID=%q", d.SessionID, d.Nav, d.TaskID)
		}
		if sess := d.Session(SessionDev); sess == nil || sess.PaneTab != PaneBrowser {
			t.Errorf("dev PaneTab = %+v，期望 %s", sess, PaneBrowser)
		}
		if sess := d.Session(SessionBotMain); sess == nil || sess.PaneTab != PaneBrowser {
			t.Errorf("bot-main PaneTab should stay %s: %+v", PaneBrowser, sess)
		}
	})
	t.Run("Ctrl+B 快捷键只换当前会话右栏工具", func(t *testing.T) {
		a, d, tt := p10NewFullTester(t)
		tt.Key(ui.Cmd, ui.KeyB)
		tt.Frame()
		if a.Page() != 10 {
			t.Fatalf("page = %d，期望 10", a.Page())
		}
		if d.SessionID != SessionDev {
			t.Errorf("SessionID = %q，期望 %s", d.SessionID, SessionDev)
		}
		if sess := d.Session(SessionDev); sess == nil || sess.PaneTab != PaneBrowser {
			t.Errorf("dev PaneTab = %+v，期望 %s", sess, PaneBrowser)
		}
		if !tt.HasText("Mio Preview") || !tt.HasText("已在独立工作树 wt/sidebar-cleanup 完成清理") {
			t.Errorf("Ctrl+B changed the page 10 conversation or panel: %q", tt.Texts())
		}
	})
}

// TestP10CopyRetrySend checks the seed message actions and the shared
// composer's local send and simulated streaming reply on the dev session.
func TestP10CopyRetrySend(t *testing.T) {
	_, d, tt := p10NewPageTester(t, 804, 832)
	sess := d.Session(SessionDev)
	if len(sess.Messages) != 2 {
		t.Fatalf("初始消息数 = %d，期望 2", len(sess.Messages))
	}
	if !tt.Focused("消息") {
		t.Fatal("输入器未默认聚焦")
	}

	// 复制写入系统剪贴板：两段正文用空行连接。
	p10Click(t, tt, "复制")
	wantCopy := "已在独立工作树 wt/sidebar-cleanup 完成清理：去掉侧栏嵌套边框，固定历史底部分页条高度为 42px，并保留原仓库主分支未改动。\n\n" +
		"右侧「文件」面板已定位到 ui/tone/sidebar.css，可直接核对 3 处改动。"
	if got := tt.Clipboard(); got != wantCopy {
		t.Errorf("剪贴板 = %q，期望 %q", got, wantCopy)
	}

	// 重试追加一条本地模拟回复。
	p10Click(t, tt, "重试")
	if len(sess.Messages) != 3 {
		t.Fatalf("重试后消息数 = %d，期望 3", len(sess.Messages))
	}
	reply := sess.Messages[2]
	if reply.Origin != OriginMock || reply.FromUser || reply.Author != "RoamBlocks 工程 Bot" ||
		len(reply.Blocks) != 1 || reply.Blocks[0].Text != p10RetryReply {
		t.Errorf("重试追加的消息 = %+v", reply)
	}
	if !tt.HasText("本地模拟重试") {
		t.Errorf("界面未显示模拟重试回复：%q", tt.Texts())
	}

	// 输入并发送：写入 Demo 草稿，回车发送后追加站长消息与流式模拟回复。
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("聚焦输入器：%v", err)
	}
	tt.Type("请把分页条也展开核对")
	if got := d.Draft(SessionDev); got != "请把分页条也展开核对" {
		t.Fatalf("草稿 = %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := d.Draft(SessionDev); got != "" {
		t.Errorf("发送后草稿 = %q，期望清空", got)
	}
	if len(sess.Messages) != 5 {
		t.Fatalf("发送后消息数 = %d，期望 5", len(sess.Messages))
	}
	user, mock := sess.Messages[3], sess.Messages[4]
	if user.Origin != OriginUser || !user.FromUser || user.Author != "站长" {
		t.Errorf("站长消息 = %+v", user)
	}
	if mock.Origin != OriginMock || !mock.Streaming || !sess.Running {
		t.Errorf("模拟回复 = %+v, running=%v", mock, sess.Running)
	}
	if !tt.HasText("请把分页条也展开核对") {
		t.Errorf("界面未显示刚发送的消息：%q", tt.Texts())
	}
	if !tt.HasExactText("停止生成") || tt.HasExactText("发送") {
		t.Errorf("生成中按钮应为停止生成：%q", tt.Texts())
	}
	tt.Advance(3 * time.Second)
	if sess.Running || mock.Streaming {
		t.Errorf("流式结束后 running=%v streaming=%v", sess.Running, mock.Streaming)
	}
	if !tt.HasText("本地模拟回复（开发 · RoamBlocks 工程 Bot）") || !tt.HasText("任务 #12") {
		t.Errorf("界面未显示模拟回复：%q", tt.Texts())
	}
	if !tt.HasExactText("发送") || tt.HasExactText("停止生成") {
		t.Errorf("回复结束后应回到发送按钮：%q", tt.Texts())
	}
	p10CheckClean(t, tt)
}

// TestP10ContextStripFollowsDemo checks that the context strip follows changes
// to the shared demo task and session.
func TestP10ContextStripFollowsDemo(t *testing.T) {
	a, d, tt := p10NewPageTester(t, 804, 832)
	task := d.Task("#12")
	if task == nil {
		t.Fatal("Demo 缺少 #12")
	}
	oldWorktree := task.Worktree
	task.Worktree = "wt/sidebar-cleanup-2"
	task.Files = append(task.Files, ChangedFile{Path: "ui/tone/extra.css", Add: 2, Del: 1})
	a.DemoChanged()
	tt.Frame()
	if !tt.HasText("wt/sidebar-cleanup-2") || !tt.HasText("4 个文件已修改") {
		t.Errorf("上下文条未跟随 Demo 变化：%q", tt.Texts())
	}
	task.Worktree = oldWorktree
	task.Files = task.Files[:len(task.Files)-1]
	a.DemoChanged()
	tt.Frame()
	if !tt.HasText("3 个文件已修改") {
		t.Errorf("上下文条未恢复：%q", tt.Texts())
	}
	// 会话任务链接为空时回落到任务标题。
	sess := d.Session(SessionDev)
	oldLink := sess.TaskLink
	sess.TaskLink = ""
	a.DemoChanged()
	tt.Frame()
	if !tt.HasText("#12 侧栏与看板去杂乱") {
		t.Errorf("任务链接回落缺失：%q", tt.Texts())
	}
	sess.TaskLink = oldLink
	a.DemoChanged()
	tt.Frame()
}

// TestP10WideAndNarrowRender is a smoke test of the full app at other sizes.
func TestP10WideAndNarrowRender(t *testing.T) {
	for _, size := range [][2]int{{1024, 768}, {600, 900}, {390, 844}} {
		w, h := size[0], size[1]
		a := NewApp()
		a.startAt(p10Page)
		tt := ui.NewTester(a.View, float32(w), float32(h))
		if !tt.HasText("改完后把侧栏和分页条") {
			t.Errorf("%dx%d 缺少种子消息：%q", w, h, tt.Texts())
		}
		if !tt.HasText("开发中") || !tt.HasText("#12 侧栏与看板去杂乱") {
			t.Errorf("%dx%d 缺少上下文条：%q", w, h, tt.Texts())
		}
		if w >= 1024 && !tt.HasText("展开完整文件（剩余 48 行）") {
			t.Errorf("%dx%d 缺少文件面板：%q", w, h, tt.Texts())
		}
		if w == 390 {
			// 窄窗：上下文条折行，任务链接不与左侧统计重叠；工具行命令截断，
			// 不压住右侧 +34 -18 统计；复制/重试按钮仍可操作。
			count, okCount := tt.Find("3 个文件已修改")
			link, okLink := tt.Find("#12 侧栏与看板去杂乱")
			if !okCount || !okLink {
				t.Fatalf("窄窗找不到上下文条文字：count=%v link=%v texts=%q", okCount, okLink, tt.Texts())
			}
			if count.Y+count.H > link.Y+0.5 {
				t.Errorf("窄窗上下文条重叠：文件数=%+v 任务链接=%+v", count, link)
			}
			if link.X+link.W > float32(w)+0.5 || link.X < 0 {
				t.Errorf("窄窗任务链接超出窗口：%+v", link)
			}
			cmd, okCmd := tt.Find("git diff --stat wt/sidebar-cleanup")
			meta, okMeta := tt.Find("+34 -18")
			if !okCmd || !okMeta {
				t.Fatalf("窄窗找不到工具行：cmd=%v meta=%v", okCmd, okMeta)
			}
			if cmd.X+cmd.W > meta.X+0.5 {
				t.Errorf("窄窗工具行命令与统计重叠：cmd=%+v meta=%+v", cmd, meta)
			}
			for _, label := range []string{"复制", "重试"} {
				btn := p10Access(t, tt, ui.RoleButton, label)
				if btn.Bounds.W < 20 || btn.Bounds.H < 20 {
					t.Errorf("窄窗 %s 按钮不可见：%+v", label, btn.Bounds)
				}
			}
		}
		tt.Close()
	}
}
