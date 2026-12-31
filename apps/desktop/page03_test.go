package main

// #73 · 页面 03 的测试：注册、定稿文案、确认卡布局与批准/拒绝联动、与 #14 共享
// 待批状态、补充审查意见与输入器、390 窄窗可用、复制与重试。
//
// 全部通过 ui.NewTester 的真实离屏渲染与点击/输入完成：不打开窗口，不执行任何
// 真实命令、不热更新、不读写磁盘或网络；数据全部来自 a.Demo() 的本地模拟。

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p03TestPage 把第 3 页放在深色卡片里渲染（不带外壳、侧栏与顶栏），先切到第 3 页
// 让 #63 的输入器使用 review 会话。
func p03TestPage(a *App, width, height float32) *ui.Tester {
	a.GoTo(p03Page)
	return ui.NewTesterWith(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			p03Draw(a)
		})
	}, width, height, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
}

// p03WantText 检查渲染里出现全部定稿文案。
func p03WantText(t *testing.T, tr *ui.Tester, where string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !tr.HasText(want) {
			t.Errorf("%s: missing text %q", where, want)
		}
	}
}

// TestP03RegistersPageWithoutPanel 检查页面注册、标题，且没有右栏 panel。
func TestP03RegistersPageWithoutPanel(t *testing.T) {
	a := NewApp()
	if !a.isRegistered(p03Page) {
		t.Fatalf("page %d is not registered", p03Page)
	}
	if got, want := a.pageTitle(p03Page), "独立审查与热更新确认"; got != want {
		t.Errorf("page title = %q, want %q", got, want)
	}
	if _, ok := a.routes.panels[p03Page]; ok {
		t.Errorf("page %d must not register a panel", p03Page)
	}
	a.GoTo(p03Page)
	if got := a.Page(); got != p03Page {
		t.Errorf("GoTo(%d) landed on %d", p03Page, got)
	}
	if a.HasPanel() {
		t.Errorf("page %d reports a panel", p03Page)
	}
}

// TestP03MatchesDesignCopy 检查上下文条、工具行、工具结果、审查正文与确认卡的
// 全部定稿文案，以及输入器默认模型/档位/上下文值。
func TestP03MatchesDesignCopy(t *testing.T) {
	a := NewApp()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	p03WantText(t, tr, "page 03", []string{
		"独立审查",
		"RoamBlocks 工程 Bot",
		"#14 导航焦点与热更新",
		"19:31",
		"read_file · ui/tone/focus-ring.css",
		"28 行",
		"node scripts/guard.mjs all",
		"1.4s",
		"guard: all checks clean (0 secrets, 0 warnings, 14 files)",
		"键盘焦点与",
		"1440×900",
		"390×844",
		"这里只做本地模拟：批准后进入模拟执行，不执行真实命令，也不改动正式环境，只有模拟成功才更新版本与快照。",
		"热更新到正式环境",
		"待确认",
		"目标命令",
		"pi-roam --dir .local/pi-roam apply",
		"回退快照",
		"模拟成功后才更新到 v0.3.17 并保留 v0.3.16 可回退，失败保持 v0.3.16 不变",
		"影响范围",
		"当前工作台窗口 UI 插件，不重启会话进程",
		"本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境",
		"拒绝",
		"批准并热更新",
		"模型：GPT-5",
		"推理档位：高",
		"上下文用量 19%",
		"发送",
	})

	// 关键控件位置与尺寸：确认卡是 680 宽的正文列，按钮 28 高；输入器默认聚焦。
	well, ok := tr.Find("等待确认热更新")
	if !ok {
		t.Fatalf("no approval card region: %q", tr.Texts())
	}
	if !nearp03(well.W, 630) && !nearp03(well.W, 680) {
		// 682 宽正文列减去左右 26 内边距后的卡片宽；外层页面宽度由测试视口决定。
		if well.W < 500 || well.W > 700 {
			t.Errorf("approval card width = %v, want within the 680 chat column", well.W)
		}
	}
	approve, ok := tr.Find("批准并热更新")
	if !ok {
		t.Fatal("no approve button")
	}
	if !nearp03(approve.H, 28) {
		t.Errorf("approve button height = %v, want 28", approve.H)
	}
	reject, ok := tr.Find("拒绝")
	if !ok {
		t.Fatal("no reject button")
	}
	if !nearp03(reject.H, 28) {
		t.Errorf("reject button height = %v, want 28", reject.H)
	}
	if _, ok := tr.Find("消息"); !ok {
		t.Error("no composer field")
	} else if !tr.Focused("消息") {
		t.Error("the review composer field does not start focused")
	}
}

// nearp03 reports whether got is within half a pixel of want.
func nearp03(got, want float32) bool { return got > want-0.5 && got < want+0.5 }

// TestP03ApproveSyncsPendingListAndTask 检查批准：调用共享 d.ResolveApproval，
// 确认卡变为已批准、按钮收起、待批数量减一、任务 #14 时间线补一条站长事件。
func TestP03ApproveSyncsPendingListAndTask(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	if got := d.PendingApprovalCount(); got != 2 {
		t.Fatalf("initial pending approvals = %d, want 2", got)
	}
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("批准并热更新"); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	ap := d.Approval(p03ApprovalID)
	if ap == nil || ap.Status != ApprovalApproved {
		t.Fatalf("approval after approve: %+v", ap)
	}
	if got := d.PendingApprovalCount(); got != 1 {
		t.Errorf("pending approvals after approve = %d, want 1", got)
	}
	if tr.HasExactText("批准并热更新") || tr.HasExactText("拒绝") {
		t.Errorf("action buttons still shown after approval: %q", tr.Texts())
	}
	p03WantText(t, tr, "approved", []string{
		"已批准",
		"本地演示：未执行任何命令",
		"热更新到正式环境",
	})
	// 同一条记录被第 14 页待批队列引用：待批列表不再包含 hot-update-14。
	for _, p := range d.PendingApprovals() {
		if p.ID == p03ApprovalID {
			t.Errorf("hot-update-14 still pending: %+v", p)
		}
	}
	task := d.Task("#14")
	if task == nil {
		t.Fatal("task #14 missing")
	}
	if len(task.Timeline) == 0 || !strings.Contains(task.Timeline[len(task.Timeline)-1].Text, "批准 正式环境热更新") {
		t.Errorf("task #14 timeline not updated: %+v", task.Timeline)
	}
	// 重复处理返回 false，状态不变。
	if d.ResolveApproval(p03ApprovalID, false) {
		t.Error("resolving an already decided approval returned true")
	}
	if ap.Status != ApprovalApproved {
		t.Errorf("status changed by second resolve: %q", ap.Status)
	}
}

// TestP03RejectSyncsPendingListAndTask 检查拒绝：确认卡变为已拒绝，待批数量减一，
// 任务 #14 时间线记录拒绝。
func TestP03RejectSyncsPendingListAndTask(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("拒绝"); err != nil {
		t.Fatalf("click reject: %v", err)
	}
	ap := d.Approval(p03ApprovalID)
	if ap == nil || ap.Status != ApprovalRejected {
		t.Fatalf("approval after reject: %+v", ap)
	}
	if got := d.PendingApprovalCount(); got != 1 {
		t.Errorf("pending approvals after reject = %d, want 1", got)
	}
	if tr.HasExactText("批准并热更新") || tr.HasExactText("拒绝") {
		t.Errorf("action buttons still shown after rejection: %q", tr.Texts())
	}
	p03WantText(t, tr, "rejected", []string{"已拒绝", "本地演示：未执行任何命令"})
	task := d.Task("#14")
	if task == nil || len(task.Timeline) == 0 ||
		!strings.Contains(task.Timeline[len(task.Timeline)-1].Text, "拒绝 正式环境热更新") {
		t.Errorf("task #14 timeline not updated on reject: %+v", task)
	}
}

// TestP03ApprovalAccessibilitySync 检查确认卡的辅助树区域名称与状态文字随批准/
// 拒绝同步：待确认时是「等待确认热更新」，决定后不再残留旧名称，改为
// 「热更新到正式环境 · 已批准/已拒绝」并带 RoleStatus 状态文字。
func TestP03ApprovalAccessibilitySync(t *testing.T) {
	for _, tc := range []struct {
		name   string
		button string
		status string
	}{
		{"approve", "批准并热更新", ApprovalApproved},
		{"reject", "拒绝", ApprovalRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp()
			tr := p03TestPage(a, 1200, 900)
			defer tr.Close()

			if _, ok := tr.AccessByRole(ui.RoleRegion, "等待确认热更新"); !ok {
				t.Fatalf("pending region name missing: %+v", tr.AccessAll())
			}
			if _, ok := tr.AccessByRole(ui.RoleStatus, ApprovalPending); !ok {
				t.Errorf("pending status role missing: %+v", tr.AccessAll())
			}
			if err := tr.Click(tc.button); err != nil {
				t.Fatalf("click %q: %v", tc.button, err)
			}
			if _, ok := tr.AccessByRole(ui.RoleRegion, "等待确认热更新"); ok {
				t.Errorf("stale pending region name remains after %s: %+v", tc.name, tr.AccessAll())
			}
			wantRegion := "热更新到正式环境 · " + tc.status
			if _, ok := tr.AccessByRole(ui.RoleRegion, wantRegion); !ok {
				t.Errorf("resolved region %q missing after %s: %+v", wantRegion, tc.name, tr.AccessAll())
			}
			if _, ok := tr.AccessByRole(ui.RoleStatus, tc.status); !ok {
				t.Errorf("status role %q missing after %s: %+v", tc.status, tc.name, tr.AccessAll())
			}
		})
	}
}

// TestP03ShowsResolvedStateOnOpen 检查已决定的确认卡重新打开时直接显示结果与
// 提示，不再显示批准/拒绝按钮。
func TestP03ShowsResolvedStateOnOpen(t *testing.T) {
	a := NewApp()
	if !a.Demo().ResolveApproval(p03ApprovalID, true) {
		t.Fatal("could not decide approval in setup")
	}
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()
	p03WantText(t, tr, "resolved", []string{"热更新到正式环境", "已批准", "本地演示：未执行任何命令"})
	if tr.HasExactText("批准并热更新") || tr.HasExactText("拒绝") {
		t.Errorf("resolved card shows actions: %q", tr.Texts())
	}
}

// TestP03ReviewCommentThroughComposer 检查「补充审查意见」：输入器绑定 review
// 会话草稿，回车发送追加站长消息、清空草稿，chatTurns 显示新消息且不触发真实回复。
func TestP03ReviewCommentThroughComposer(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	sess := d.Session(SessionReview)
	if sess == nil {
		t.Fatal("review session missing")
	}
	seedCount := len(sess.Messages)
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	const comment = "请补充键盘焦点边界用例"
	tr.Type(comment)
	if got := d.Draft(SessionReview); got != comment {
		t.Fatalf("draft after typing = %q, want %q", got, comment)
	}
	tr.Key(0, ui.KeyEnter)
	if got := d.Draft(SessionReview); got != "" {
		t.Errorf("draft after sending = %q, want empty", got)
	}
	if len(sess.Messages) < seedCount+1 {
		t.Fatalf("messages after sending = %d, want at least %d", len(sess.Messages), seedCount+1)
	}
	user := sess.Messages[seedCount]
	if user.Origin != OriginUser || !user.FromUser {
		t.Errorf("sent message = %+v, want user message", user)
	}
	if got := p03MessageText(user); got != comment {
		t.Errorf("sent message text = %q, want %q", got, comment)
	}
	if !tr.HasText(comment) {
		t.Errorf("chatTurns did not show the sent comment: %q", tr.Texts())
	}
	// 发送后输入器进入本地模拟生成态（停止生成按钮，28×28）。
	action, ok := tr.Find("停止生成")
	if !ok {
		t.Fatalf("send did not enter local mock streaming state: %q", tr.Texts())
	}
	if !nearp03(action.W, 28) || !nearp03(action.H, 28) {
		t.Errorf("stop button = %vx%v, want 28x28", action.W, action.H)
	}
	// 推进足够时间后本地模拟回复结束并显示在会话末尾。
	tr.Advance(3 * time.Second)
	if tr.HasExactText("停止生成") || !tr.HasExactText("发送") {
		t.Errorf("after mock reply finished the button is not Send: %q", tr.Texts())
	}
	if !tr.HasText("本地模拟") {
		t.Errorf("mock reply text missing: %q", tr.Texts())
	}
}

// TestP03CopyAndRetry 检查消息底部的复制与重试：复制把审查文字写入剪贴板；
// 重试追加一条本地模拟回复并显示出来。
func TestP03CopyAndRetry(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("复制"); err != nil {
		t.Fatalf("click copy: %v", err)
	}
	clip := tr.Clipboard()
	for _, want := range []string{
		"read_file · ui/tone/focus-ring.css",
		"node scripts/guard.mjs all",
		"guard: all checks clean",
		"键盘焦点与",
	} {
		if !strings.Contains(clip, want) {
			t.Errorf("clipboard %q missing %q", clip, want)
		}
	}

	before := len(d.Session(SessionReview).Messages)
	if err := tr.Click("重试"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	sess := d.Session(SessionReview)
	if len(sess.Messages) != before+1 {
		t.Fatalf("messages after retry = %d, want %d", len(sess.Messages), before+1)
	}
	last := sess.Messages[len(sess.Messages)-1]
	if last.Origin != OriginMock || !strings.Contains(p03MessageText(last), "本地模拟") {
		t.Errorf("retry message = %+v", last)
	}
	if !tr.HasText("已重新核对独立审查结论") {
		t.Errorf("retry mock reply not shown: %q", tr.Texts())
	}
}

// TestP03ContextLinkOpensTask 检查上下文条的 #14 任务链接：打开任务详情第 11 页
// 并把演示选中任务设为 #14。
func TestP03ContextLinkOpensTask(t *testing.T) {
	a := NewApp()
	tr := p03TestPage(a, 1200, 900)
	defer tr.Close()

	if err := tr.Click("#14 导航焦点与热更新"); err != nil {
		t.Fatalf("click task link: %v", err)
	}
	if got := a.Page(); got != 11 {
		t.Errorf("page after task link = %d, want 11", got)
	}
	if got := a.Demo().TaskID; got != "#14" {
		t.Errorf("task selected after link = %q, want #14", got)
	}
}

// TestP03NarrowWidthKeepsApprovalUsable 检查 390×844 窄窗下确认卡、工具结果、
// 输入器仍在，且批准按钮可点并按共享状态更新。
func TestP03NarrowWidthKeepsApprovalUsable(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	tr := p03TestPage(a, 390, 844)
	defer tr.Close()

	p03WantText(t, tr, "narrow", []string{
		"node scripts/guard.mjs all",
		"热更新到正式环境",
		"批准并热更新",
		"拒绝",
	})
	if err := tr.Click("批准并热更新"); err != nil {
		t.Fatalf("click approve on narrow width: %v", err)
	}
	if ap := d.Approval(p03ApprovalID); ap == nil || ap.Status != ApprovalApproved {
		t.Errorf("approval after narrow approve: %+v", ap)
	}
	if !tr.HasText("已批准") {
		t.Errorf("narrow resolved card missing status: %q", tr.Texts())
	}
}

// TestP03MessageTextJoinsBlocks 检查复制文字拼接：正文、工具行、工具命令和输出
// 依次成行，空消息返回空串。
func TestP03MessageTextJoinsBlocks(t *testing.T) {
	m := &Message{Blocks: []Block{
		{Kind: BlockToolRow, Text: "row"},
		{Kind: BlockToolBlock, Text: "cmd", Output: []string{"out1", "out2"}},
		{Kind: BlockProse, Text: "prose"},
	}}
	want := "row\ncmd\nout1\nout2\nprose"
	if got := p03MessageText(m); got != want {
		t.Errorf("p03MessageText = %q, want %q", got, want)
	}
	if got := p03MessageText(nil); got != "" {
		t.Errorf("p03MessageText(nil) = %q, want empty", got)
	}
}

// TestP03NextInlineCode 检查行内代码切分：取最先出现的片段，未命中返回 -1。
func TestP03NextInlineCode(t *testing.T) {
	tokens := []string{"1440×900", "390×844"}
	idx, tok := p03NextInlineCode("a 390×844 b 1440×900", tokens)
	if idx != 2 || tok != "390×844" {
		t.Errorf("first inline code = (%d, %q), want (2, 390×844)", idx, tok)
	}
	idx, tok = p03NextInlineCode("plain", tokens)
	if idx != -1 || tok != "" {
		t.Errorf("no inline code = (%d, %q), want (-1, empty)", idx, tok)
	}
}
