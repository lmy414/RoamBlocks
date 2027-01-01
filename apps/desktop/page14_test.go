package main

// #68 · 页面 14 的测试：注册、定稿文案、就地回退确认、升级与回退、审批联动、
// 已归档快照清单和就地展开详情。
//
// 全部通过 ui.NewTester 的真实渲染与点击完成：不打开窗口，不安装、回退或热更新
// 任何真实插件，不读写磁盘、GitHub 或网络；演示数据全部来自 a.Demo()。

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p14TestPage 像外壳（#61、#62）那样把页面 14 放在深色卡片里渲染，不带工作台栏、
// 侧栏和顶栏，只测本页主体。
func p14TestPage(a *App, width, height float32) *ui.Tester {
	return ui.NewTester(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card)).Children(func() {
			p14DrawPage(a)
		})
	}, width, height)
}

// p14TestPanel 渲染页面 14 注册的右栏。
func p14TestPanel(a *App, width, height float32) *ui.Tester {
	return ui.NewTester(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card)).Children(func() {
			p14DrawPanel(a)
		})
	}, width, height)
}

// p14SameRGB reports whether c paints want exactly, opaque.
func p14SameRGB(c interface{ RGBA() (r, g, b, a uint32) }, want s.Color) bool {
	r, g, b, a := c.RGBA()
	return uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(b>>8) == want.B && a == 0xffff
}

// p14WantText fails the test for every string the tester does not show.
func p14WantText(t *testing.T, tr *ui.Tester, where string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !tr.HasText(want) {
			t.Errorf("%s: missing text %q", where, want)
		}
	}
}

// TestP14RegistersPageAndPanel 检查页面与右栏都注册在路由表里，标题取自定稿页名。
func TestP14RegistersPageAndPanel(t *testing.T) {
	a := NewApp()
	if !a.isRegistered(p14Page) {
		t.Fatalf("page %d is not registered", p14Page)
	}
	if got, want := a.pageTitle(p14Page), "更新与审批队列"; got != want {
		t.Errorf("page title = %q, want %q", got, want)
	}
	if _, ok := a.routes.panels[p14Page]; !ok {
		t.Errorf("panel of page %d is not registered", p14Page)
	}
	a.GoTo(p14Page)
	if got := a.Page(); got != p14Page {
		t.Errorf("GoTo(%d) landed on %d", p14Page, got)
	}
}

// TestP14MainMatchesDesignCopy 检查主卡片显示定稿 14 的全部文案：版本标题、唯一
// 主操作、三条变更摘要和三个历史快照。
func TestP14MainMatchesDesignCopy(t *testing.T) {
	a := NewApp()
	tr := p14TestPage(a, 1200, 900)
	defer tr.Close()

	p14WantText(t, tr, "main", []string{
		"v0.3.17 可用",
		"当前运行 v0.3.16 · 仅站长点击后安装",
		"升级并热更新",
		"v0.3.17 变更摘要",
		"修复独立 PTY 终端在 1440px 下缩放折行问题",
		"#16",
		"右侧工作区新增项目文件与 Worktree Diff 视图",
		"#15",
		"会话历史底边固定 42px 分页条支持键盘导航",
		"#10",
		"已保留的历史快照",
		"v0.3.16",
		"当前运行",
		"今天 14:12 · 92 个已验证文件",
		"无需操作",
		"v0.3.15",
		"可回退",
		"昨天 21:05 · 上一稳定版快照",
		"回退到此版本",
		"v0.3.14",
		"3 天前 · 已归档快照",
		"查看清单",
	})
	for _, exact := range []string{"v0.3.17 可用", "升级并热更新", "无需操作", "回退到此版本", "查看清单"} {
		if !tr.HasExactText(exact) {
			t.Errorf("main: missing exact text %q", exact)
		}
	}
	if u := tr.Untracked(); len(u) != 0 {
		t.Errorf("main: untracked reads %v", u)
	}
	// 定稿只在人员操作后出现确认卡和清单，初始都应收起。
	for _, hidden := range []string{"回退到 v0.3.15？", "v0.3.14 快照清单"} {
		if tr.HasText(hidden) {
			t.Errorf("main: %q is open before any click", hidden)
		}
	}
	// 桌面宽度下待批事项只在右栏，主区不重复画。
	if tr.HasText("待批事项") || tr.HasText("项待定") {
		t.Error("main: approvals show in the desktop main card; they belong to the right pane")
	}
}

// TestP14PanelMatchesDesignCopy 检查右栏标题、待定数量与两条待批事项。
func TestP14PanelMatchesDesignCopy(t *testing.T) {
	a := NewApp()
	tr := p14TestPanel(a, 328, 900)
	defer tr.Close()

	p14WantText(t, tr, "panel", []string{
		"待批事项",
		"2 项待定",
		"#14 正式环境热更新",
		"19:31",
		"RoamBlocks 工程 Bot 请求应用当前窗口 UI 插件，自动保留 v0.3.16 快照。",
		"独立审查已通过",
		"拒绝",
		"批准",
		"新增独立终端依赖包",
		"18:45",
		"开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。",
		"查看详情",
	})
	if u := tr.Untracked(); len(u) != 0 {
		t.Errorf("panel: untracked reads %v", u)
	}
}

// TestP14RollbackConfirmInPlace 核对可就地确认回退：点按后出现定稿确认卡，
// 取消不改状态；确认后只改本地演示状态，标题、快照与页面随之更新。
func TestP14RollbackConfirmInPlace(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	d := a.Demo()
	tr := p14TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("回退到此版本 v0.3.15"); err != nil {
		t.Fatalf("click rollback: %v", err)
	}
	p14WantText(t, tr, "confirm", []string{
		"回退到 v0.3.15？",
		"将替换当前工作台 UI 插件，保留所有会话记录与草稿。",
		"取消",
		"确认回退",
	})
	// 确认卡用定稿的 #1C1C20 卡片底色盖在快照列表上。
	if r, ok := tr.Find("回退到 v0.3.15？"); !ok {
		t.Error("confirm title not found")
	} else if got := tr.Image().RGBAAt(int(r.X-8), int(r.Y+r.H/2)); !p14SameRGB(got, s.Hex("#1C1C20")) {
		t.Errorf("confirm panel pixel = %v, want #1C1C20", got)
	}

	// 取消：卡片收起，演示状态不变。
	if err := tr.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if tr.HasText("回退到 v0.3.15？") {
		t.Error("confirm stayed open after 取消")
	}
	if d.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("cancel changed the demo version to %q", d.Update.CurrentVersion)
	}

	// 再打开并确认：只回退演示状态，会话与草稿不受影响。
	tr.Click("回退到此版本 v0.3.15")
	if err := tr.Click("确认回退 v0.3.15"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.15" {
		t.Errorf("CurrentVersion = %q, want v0.3.15", d.Update.CurrentVersion)
	}
	if snap := d.Snapshot("v0.3.16"); snap == nil || snap.State != SnapshotRollback {
		t.Errorf("v0.3.16 snapshot = %+v, want 可回退", snap)
	}
	if snap := d.Snapshot("v0.3.15"); snap == nil || snap.State != SnapshotCurrent {
		t.Errorf("v0.3.15 snapshot = %+v, want 当前运行", snap)
	}
	if tr.HasText("回退到 v0.3.15？") {
		t.Error("confirm stayed open after 确认回退")
	}
	p14WantText(t, tr, "after rollback", []string{
		"v0.3.17 可用",
		"当前运行 v0.3.15 · 仅站长点击后安装",
		"回退到此版本 v0.3.16",
	})
	// 回退后会话草稿与待批队列原样保留（审批不随回退变化）。
	if got := d.PendingApprovalCount(); got != 2 {
		t.Errorf("pending approvals after rollback = %d, want 2", got)
	}
	if got := d.Draft(SessionMioMain); got != "" {
		t.Errorf("rollback touched the draft: %q", got)
	}
}

// TestP14UpgradeOnlyChangesDemoState 核对「升级并热更新」统一进入模拟执行：
// 点击后先显示执行中且版本未变，跨过模拟时长成功后才切换版本并生成快照。
func TestP14UpgradeOnlyChangesDemoState(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p14TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("升级并热更新"); err != nil {
		t.Fatalf("click upgrade: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("running update changed version early: %+v", d.Update)
	}
	p14WantText(t, tr, "running", []string{"模拟执行中…", "模拟执行中 · 正在模拟应用 v0.3.17"})
	if tr.HasExactText("升级并热更新") {
		t.Error("upgrade button still clickable while running")
	}
	tr.Advance(700 * time.Millisecond)
	if d.Update.CurrentVersion != "v0.3.17" || d.Update.AvailableVersion != "" {
		t.Fatalf("update state = %+v, want current v0.3.17 with nothing available", d.Update)
	}
	p14WantText(t, tr, "after upgrade", []string{
		"v0.3.17 已是最新",
		"当前运行 v0.3.17 · 已在本机演示生效",
		"刚刚 · 仅本机演示安装",
		"回退到此版本 v0.3.16",
		"回退到此版本 v0.3.15",
		"模拟执行成功 · 当前运行 v0.3.17，v0.3.16 可回退",
	})
	if tr.HasText("升级并热更新") {
		t.Error("upgrade button still shows after installing")
	}
	if tr.HasText("v0.3.17 可用") {
		t.Error("headline still offers v0.3.17 after installing")
	}
	if d.Upgrade() {
		t.Error("Upgrade returned true with nothing available")
	}
}

// TestP14ApprovalsShareRecordsWithOtherPages 核对待批队列处理的是与 03、18 共用的
// 同一条 Approval：批准热更新会写回任务时间线，数量与标签随之更新，已决定的事项
// 不能再改。
func TestP14ApprovalsShareRecordsWithOtherPages(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p14TestPanel(a, 328, 900)
	defer tr.Close()

	if got := d.PendingApprovalCount(); got != 2 {
		t.Fatalf("initial pending = %d, want 2", got)
	}
	if err := tr.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	if ap := d.Approval("hot-update-14"); ap == nil || ap.Status != ApprovalApproved {
		t.Fatalf("hot-update-14 = %+v, want 已批准", ap)
	}
	p14WantText(t, tr, "after approving hot update", []string{"1 项待定", "已批准"})
	if tr.HasText("批准 #14 正式环境热更新") {
		t.Error("decided approval still offers 批准")
	}
	// 任务 #14 的时间线追加了站长的决定（03 页也会读到同一条）。
	task := d.Task("#14")
	if task == nil || len(task.Timeline) == 0 {
		t.Fatalf("task #14 timeline is empty: %+v", task)
	}
	if got := task.Timeline[len(task.Timeline)-1].Text; got != "批准 正式环境热更新" {
		t.Errorf("task #14 last event = %q, want 批准 正式环境热更新", got)
	}

	// 另一条在别页被拒绝时，这里按同一记录显示。
	if !d.ResolveApproval("dependency-xterm", false) {
		t.Fatal("ResolveApproval(dependency-xterm, false) returned false")
	}
	p14WantText(t, tr, "after rejecting dependency", []string{"0 项待定", "已拒绝"})
	if tr.HasText("批准 新增独立终端依赖包") || tr.HasText("拒绝 新增独立终端依赖包") {
		t.Error("rejected approval still offers decisions")
	}
	if tr.HasText("2 项待定") || tr.HasText("1 项待定") {
		t.Error("pending count did not drop to 0")
	}
	if d.ResolveApproval("dependency-xterm", true) {
		t.Error("ResolveApproval changed an already decided approval")
	}

	// 从队列里点「拒绝」也走同一条记录（用全新 App 验证拒绝路径）。
	b := NewApp()
	btr := p14TestPanel(b, 328, 900)
	defer btr.Close()
	if err := btr.Click("拒绝 #14 正式环境热更新"); err != nil {
		t.Fatalf("click reject: %v", err)
	}
	if ap := b.Demo().Approval("hot-update-14"); ap == nil || ap.Status != ApprovalRejected {
		t.Fatalf("hot-update-14 = %+v, want 已拒绝", ap)
	}
	p14WantText(t, btr, "rejected hot update", []string{"1 项待定", "已拒绝"})
}

// TestP14ApprovalDetailExpandsInPlace 核对「查看详情」就地展开与收起，且只有
// 需要看详情的事项才有这个入口。
func TestP14ApprovalDetailExpandsInPlace(t *testing.T) {
	a := NewApp()
	tr := p14TestPanel(a, 328, 900)
	defer tr.Close()

	if tr.HasText("请求方：开发") {
		t.Fatal("approval detail shows before opening")
	}
	if _, ok := tr.Find("查看详情 hot-update-14"); ok {
		t.Error("hot update approval offers 查看详情; 03 owns its full confirm card")
	}
	if err := tr.Click("查看详情 dependency-xterm"); err != nil {
		t.Fatalf("click detail: %v", err)
	}
	p14WantText(t, tr, "detail", []string{
		"开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。",
		"请求方：开发 · 请求时间：18:45",
		"收起详情",
	})
	if err := tr.Click("收起详情 dependency-xterm"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	if tr.HasText("请求方：开发") {
		t.Error("approval detail stayed open after 收起详情")
	}
}

// TestP14ArchivedManifestExpandsInPlace 核对已归档快照「查看清单」就地展开与收起，
// 并说明归档快照只读。页面自己的展开状态在重挂后保留（a.Local）。
func TestP14ArchivedManifestExpandsInPlace(t *testing.T) {
	a := NewApp()
	tr := p14TestPage(a, 1200, 900)

	if tr.HasText("v0.3.14 快照清单") {
		t.Fatal("manifest shows before opening")
	}
	if err := tr.Click("查看清单 v0.3.14"); err != nil {
		t.Fatalf("click manifest: %v", err)
	}
	p14WantText(t, tr, "manifest", []string{
		"v0.3.14 快照清单",
		"3 天前 · 已归档快照",
		"已归档快照只读：不提供回退入口，也不改动当前运行版本、会话记录与草稿。",
	})
	tr.Close()

	// 重新挂载（相当于切走再切回来）：页面自己的信号留在 a.Local 里。
	again := p14TestPage(a, 1200, 900)
	defer again.Close()
	if !again.HasText("v0.3.14 快照清单") {
		t.Error("manifest did not survive a remount")
	}
	if err := again.Click("查看清单 v0.3.14"); err != nil {
		t.Fatalf("click manifest again: %v", err)
	}
	if again.HasText("v0.3.14 快照清单") {
		t.Error("manifest stayed open after the second click")
	}
}

// TestP14NarrowHeadAndApprovals 核对 390 宽窄窗（外壳隐藏右栏）：顶栏副标题单独
// 占一行、不被升级按钮遮住；「待批事项」放在版本列表后且能直接审批；就地确认卡
// 不出窗。桌面布局不变（见 TestP14MainMatchesDesignCopy）。
func TestP14NarrowHeadAndApprovals(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p14TestPage(a, 390, 844)
	defer tr.Close()

	p14WantText(t, tr, "narrow", []string{
		"v0.3.17 可用",
		"当前运行 v0.3.16 · 仅站长点击后安装",
		"升级并热更新",
		"待批事项",
		"2 项待定",
		"#14 正式环境热更新",
		"独立审查已通过",
		"批准 #14 正式环境热更新",
		"新增独立终端依赖包",
		"查看详情 dependency-xterm",
	})
	button, ok := tr.Find("升级并热更新")
	if !ok {
		t.Fatal("upgrade button not found")
	}
	sub, ok := tr.Find("当前运行 v0.3.16 · 仅站长点击后安装")
	if !ok {
		t.Fatal("subtitle not found")
	}
	// 副标题在标题与按钮那一行下面，不再被按钮盖住。
	if sub.Y < button.Y+button.H {
		t.Errorf("subtitle y=%.1f overlaps the upgrade button (y=%.1f..%.1f)", sub.Y, button.Y, button.Y+button.H)
	}
	if button.X < 0 || button.X+button.W > 390 {
		t.Errorf("upgrade button x=%.1f..%.1f is outside the 390 window", button.X, button.X+button.W)
	}
	// 待批事项在版本列表之后。
	last, ok := tr.Find("v0.3.14")
	if !ok {
		t.Fatal("v0.3.14 row not found")
	}
	pending, ok := tr.Find("待批事项")
	if !ok {
		t.Fatal("待批事项 not found in the narrow main card")
	}
	if pending.Y < last.Y {
		t.Errorf("待批事项 y=%.1f is above the snapshot list (v0.3.14 at y=%.1f)", pending.Y, last.Y)
	}
	// 窄窗也能就地确认回退，且确认卡在窗内。
	if err := tr.Click("回退到此版本 v0.3.15"); err != nil {
		t.Fatalf("click rollback: %v", err)
	}
	card, ok := tr.Find("回退到 v0.3.15？")
	if !ok {
		t.Fatal("confirm title not found in the narrow layout")
	}
	if card.X < 0 || card.X+card.W > 390 {
		t.Errorf("confirm card x=%.1f..%.1f is outside the 390 window", card.X, card.X+card.W)
	}
	if err := tr.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if d.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("cancel changed the demo version to %q", d.Update.CurrentVersion)
	}
	// 窄窗主区的待批事项处理的是同一份 Demo 记录。
	if err := tr.Click("批准 #14 正式环境热更新"); err != nil {
		t.Fatalf("approve in narrow: %v", err)
	}
	if ap := d.Approval("hot-update-14"); ap == nil || ap.Status != ApprovalApproved {
		t.Fatalf("hot-update-14 = %+v, want 已批准", ap)
	}
	p14WantText(t, tr, "narrow after approve", []string{"1 项待定", "已批准"})
}

// TestP14CaptureConfirmState 只在设置 MIO_CAPTURE_P14 时运行：用整窗 1440×900
// 渲染第 14 页，实际点击「回退到此版本」打开就地确认态，再把这一帧写成 PNG
// （交付截图 docs/images/desktop/issue-68.png）。普通 go test 跳过。
func TestP14CaptureConfirmState(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_P14")
	if out == "" {
		t.Skip("set MIO_CAPTURE_P14=<path.png> to write the page 14 screenshot")
	}
	a := NewApp()
	a.startAt(p14Page)
	tr := ui.NewTester(a.View, 1440, 900)
	defer tr.Close()
	if err := tr.Click("回退到此版本 v0.3.15"); err != nil {
		t.Fatalf("open the rollback confirm: %v", err)
	}
	for _, want := range []string{
		"回退到 v0.3.15？",
		"将替换当前工作台 UI 插件，保留所有会话记录与草稿。",
		"取消",
		"确认回退",
	} {
		if !tr.HasText(want) {
			t.Fatalf("confirm state is missing %q", want)
		}
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture directory: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture file: %v", err)
	}
	if err := png.Encode(f, tr.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture file: %v", err)
	}
}

// TestP14PaintsDesignPalette 核对主操作与版本标题用深色定稿的墨色；页面是 02–18
// 的深色主题，不能落到浅色主题的默认文字色。
func TestP14PaintsDesignPalette(t *testing.T) {
	a := NewApp()
	tr := p14TestPage(a, 1200, 900)
	defer tr.Close()

	p := palette(false)
	button, ok := tr.Find("升级并热更新")
	if !ok {
		t.Fatal("upgrade button not found")
	}
	img := tr.Image()
	if got := img.RGBAAt(int(button.X+button.W-4), int(button.Y+button.H/2)); !p14SameRGB(got, p.Ink) {
		t.Errorf("upgrade button fill = %v, want ink %v", got, p.Ink)
	}
	title, ok := tr.Find("v0.3.17 可用")
	if !ok {
		t.Fatal("headline not found")
	}
	// 标题文字是墨色，卡片底是 #141416：标题盒里要有墨色像素。
	found := false
	for y := int(title.Y); y < int(title.Y+title.H) && !found; y++ {
		for x := int(title.X); x < int(title.X+title.W); x++ {
			if p14SameRGB(img.RGBAAt(x, y), p.Ink) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Errorf("headline over %v shows no ink %v pixel", p.Card, p.Ink)
	}
}
