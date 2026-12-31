package main

// #77 · 第 17 页「边界与异常恢复」的自测。
//
// 覆盖：
//   - 页面、右栏注册与定稿标题；
//   - 1440×900 主区的离线横幅、中断工具块、错误页脚、重试按钮与输入器；
//   - 右栏 deploy-prod 无匹配空态、清空筛选后的真实合成列表、搜索与清空、
//     新建项目 Bot 本地说明弹层；
//   - 离线时发送/重试不追加消息并保留草稿和附件，重连后单步重试与发送恢复；
//   - 跨页回归：在 05 产生可重试回复并带草稿和附件，17 离线点击重试不追加
//     消息，重连后重试恢复；
//   - 关键几何与绑定外的信号读取检查。
//
// 全部使用本机模拟数据与离屏 ui.Tester；不连接桥接、模型、文件或网络。

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func p17TestNow() time.Time {
	return time.Date(2026, 12, 31, 19, 38, 0, 0, time.Local)
}

// p17OpenWindow 打开完整的 App.View（外壳 + 主卡片 + 右栏 + 页 17）。
func p17OpenWindow(t *testing.T, a *App) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: p17TestNow()})
	t.Cleanup(tt.Close)
	return tt
}

// p17ChatPageView 只画 05/09/17 共享的会话区与 #63 输入器，用于在 05 上
// 产生可重试的模拟回复、草稿和附件，再切到 17 核对跨页离线行为。
func p17ChatPageView(a *App, page int) func() {
	return func() {
		p := palette(false)
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(p.Card),
		)).Children(func() {
			ui.ScrollView().Style(s.Of(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				s.PaddingTop(p17ChatPadTop), s.PaddingLeft(p17ChatPadH),
				s.PaddingRight(p17ChatPadH), s.PaddingBottom(p17ChatPadBot),
			)).Children(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.MaxWidth(p17ChatMaxWidth), s.AlignSelf(s.Center),
					s.Direction(s.Vertical), s.Gap(p17ChatGap),
				)).Children(func() {
					chatTurns(a)
				})
			})
			placeholder := p17OnlinePlaceholder
			if page == p17Page {
				placeholder = p17OfflinePlaceholder
			}
			composer(a, placeholder)
		})
	}
}

func p17Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if got < want-0.75 || got > want+0.75 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

// p17ClickPanelButton 在右栏区域点一个按钮，避免与外壳侧栏同名按钮混淆。
func p17ClickPanelButton(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == name && info.Bounds.X > 900 && info.Bounds.W > 0 {
			tt.ClickAt(info.Bounds.Center())
			tt.Frame()
			return
		}
	}
	t.Fatalf("右栏找不到按钮 %q；当前文字 %q", name, tt.Texts())
}

func TestP17RegistersPageAndPanel(t *testing.T) {
	a := NewApp()
	if !a.isRegistered(p17Page) {
		t.Fatalf("page %d 未注册", p17Page)
	}
	if got := a.pageTitle(p17Page); got != p17Title {
		t.Errorf("页面标题 = %q，期望 %q", got, p17Title)
	}
	if _, ok := a.routes.panels[p17Page]; !ok {
		t.Errorf("page %d 未注册右栏", p17Page)
	}
	a.GoTo(p17Page)
	if a.Page() != p17Page {
		t.Fatalf("GoTo(%d) 落到 %d", p17Page, a.Page())
	}
	if !a.HasPanel() {
		t.Error("page 17 应报告有右栏")
	}
	// 首次进入 17 时由共享状态播一次离线示例，所有聊天页共享同一状态。
	tt := p17OpenWindow(t, a)
	tt.Frame()
	if !composerOffline(a) {
		t.Error("page 17 应默认离线")
	}
	if !composerOfflineFor(a, 5).Peek() || !composerOfflineFor(a, 9).Peek() {
		t.Error("05/09 应跟随共享离线状态")
	}
}

func TestP17MatchesDesign(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)

	for _, want := range []string{
		p17OfflineBannerText, p17ReconnectLabel,
		"跑一遍 Mio 单元测试并把结果汇总给我。",
		"RoamBlocks 工程 Bot", "19:38",
		"read_file · scripts/check-bunny.mjs", "已保留",
		"node scripts/check-bunny.mjs --plugin-check", "已中断",
		"PASS  unit-tests (73/73)", "PASS  page-tests (19/19)",
		"WAIT  integration-tests (11/19)...",
		p17ErrorHint, p17RetryStepLabel,
		p17EmptyTitle, "当前筛选「deploy-prod」下无结果，原有历史会话未受影响。",
		"清空筛选", p17OnboardText,
	} {
		if !tt.HasText(want) {
			t.Errorf("缺少定稿文字 %q", want)
		}
	}
	// 定稿里的同文断线提示只出现一次（工具块页脚），不因种子正文重复。
	if got := p17CountText(tt, p17ErrorHint); got != 1 {
		t.Errorf("断线提示文本出现 %d 次，期望 1 次", got)
	}
	// 默认无历史匹配，右栏展示空态而非列表。
	if tt.HasText("统筹 · 侧栏重构") {
		t.Error("deploy-prod 筛选下不应显示历史列表条目")
	}
	if got := a.Demo().HistoryQuery; got != p17DefaultQuery {
		t.Errorf("默认历史查询 = %q，期望 %q", got, p17DefaultQuery)
	}
	if v := a.Demo().HistoryView(); v.Total != 0 {
		t.Errorf("deploy-prod 命中 %d 条，期望 0", v.Total)
	}
	// 输入器：离线占位、模型/档位/上下文与发送按钮。
	field, ok := tt.AccessByRole(ui.RoleTextField, "消息")
	if !ok {
		t.Fatalf("找不到消息输入框；当前文字 %q", tt.Texts())
	}
	if field.Placeholder != p17OfflinePlaceholder {
		t.Errorf("离线输入占位 = %q，期望 %q", field.Placeholder, p17OfflinePlaceholder)
	}
	for _, want := range []string{"Claude Sonnet 4", "中", "上下文用量 34%"} {
		if !tt.HasExactText(want) {
			t.Errorf("输入器缺少 %q", want)
		}
	}
	// 关键几何：离线条内按钮 26 高，重试步骤按钮 24 高，清空筛选 28 高。
	for label, h := range map[string]float32{
		p17ReconnectLabel: 26,
		p17RetryStepLabel: 24,
		"清空筛选":            28,
	} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到 %q", label)
		}
		p17Near(t, label+" 高度", r.H, h)
	}
	// 用户气泡不超过 680 列的 78%。
	bubble, ok := tt.Find("跑一遍 Mio 单元测试并把结果汇总给我。")
	if !ok {
		t.Fatal("找不到站长气泡")
	}
	if bubble.W > p17UserBubbleMax+0.75 {
		t.Errorf("站长气泡宽 %g，期望 <= %d", bubble.W, p17UserBubbleMax)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外读取：%v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("在绑定里写了信号：%v", w)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("有 Watch/Effect 未读取信号：%v", s)
	}
}

func p17CountText(tt *ui.Tester, want string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == want {
			n++
		}
	}
	return n
}

func TestP17HistoryEmptyAndClear(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)

	// 搜索框显示 deploy-prod。
	search, ok := tt.AccessByRole(ui.RoleTextField, "搜索会话")
	if !ok {
		t.Fatalf("找不到历史搜索框；当前文字 %q", tt.Texts())
	}
	if search.Value != p17DefaultQuery {
		t.Errorf("历史搜索值 = %q，期望 %q", search.Value, p17DefaultQuery)
	}
	if search.Placeholder != "搜索会话…" {
		t.Errorf("历史搜索占位 = %q", search.Placeholder)
	}

	// 清空筛选：空态消失，显示 #60 的真实合成列表（当前 Bot 128 条，首页 25 行）。
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatalf("点击清空筛选失败：%v", err)
	}
	tt.Frame()
	if tt.HasText(p17EmptyTitle) {
		t.Error("清空筛选后仍显示空态")
	}
	for _, want := range []string{
		"统筹 · 侧栏重构", "去除嵌套边框，接入分页历史条", "刚刚",
		"独立审查 · #14 导航焦点", "键盘可达性与对比度复核", "8m",
		"日常协作", "确认内置浏览器与终端位置", "18:40",
	} {
		if !tt.HasText(want) {
			t.Errorf("清空筛选后的列表缺少 %q", want)
		}
	}
	if got := a.Demo().HistoryQuery; got != "" {
		t.Errorf("清空后 Demo.HistoryQuery = %q，期望空", got)
	}
	v := a.Demo().HistoryView()
	if v.Total != 128 || len(v.Items) != 25 {
		t.Errorf("清空后历史 = total %d, items %d，期望 128 / 25", v.Total, len(v.Items))
	}
	search, _ = tt.AccessByRole(ui.RoleTextField, "搜索会话")
	if search.Value != "" {
		t.Errorf("清空后搜索值 = %q，期望空", search.Value)
	}

	// 输入关键字过滤：保留真实匹配项；清空搜索恢复列表。
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatalf("聚焦历史搜索失败：%v", err)
	}
	tt.Type("侧栏")
	tt.Frame()
	if got := a.Demo().HistoryQuery; got != "侧栏" {
		t.Errorf("搜索词 = %q，期望 侧栏", got)
	}
	if !tt.HasText("统筹 · 侧栏重构") {
		t.Errorf("搜索 侧栏 后缺少匹配项：%q", tt.Texts())
	}
	if tt.HasText(p17EmptyTitle) {
		t.Error("搜索 侧栏 不应显示空态")
	}
	if err := tt.Click("清空搜索"); err != nil {
		t.Fatalf("点击清空搜索失败：%v", err)
	}
	tt.Frame()
	if got := a.Demo().HistoryQuery; got != "" {
		t.Errorf("清空搜索后查询 = %q，期望空", got)
	}
	if !tt.HasText("统筹 · 侧栏重构") {
		t.Error("清空搜索后未恢复完整列表")
	}

	// 搜索不存在词：显示带当前词的空态，并可用空态按钮清空。
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("no-such-session")
	tt.Frame()
	if !tt.HasText(p17EmptyTitle) ||
		!tt.HasText("当前筛选「no-such-session」下无结果，原有历史会话未受影响。") {
		t.Errorf("不存在词的空态不完整：%q", tt.Texts())
	}
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(p17EmptyTitle) || !tt.HasText("统筹 · 侧栏重构") {
		t.Error("再次清空筛选后应恢复列表")
	}

	// 新建项目 Bot 只打开本地说明弹层，不新增联系人。
	p17ClickPanelButton(t, tt, p17NewBotLabel)
	if !tt.HasText("本期只演示原生界面：不会创建真实项目 Bot、目录或权限，也不连接本机桥接。") {
		t.Errorf("未看到新建项目 Bot 的本地说明：%q", tt.Texts())
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatalf("关闭新建说明弹层失败：%v", err)
	}
	tt.Frame()
	if len(a.Demo().Contacts) != 2 {
		t.Errorf("联系人数量 = %d，期望仍为 2", len(a.Demo().Contacts))
	}
}

func TestP17OfflineDraftReconnectAndStepRetry(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)
	sess := a.Demo().Session(SessionBotMain)
	seed := len(sess.Messages)

	// 离线时输入草稿并回车：不发送，草稿保留。
	tt.Type("离线时写的草稿")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed {
		t.Fatalf("离线回车发送了消息：%d，期望 %d", len(sess.Messages), seed)
	}
	if got := a.Demo().Draft(SessionBotMain); got != "离线时写的草稿" {
		t.Errorf("离线草稿 = %q，期望保留", got)
	}
	if !tt.HasText("离线时写的草稿") {
		t.Errorf("离线草稿未显示：%q", tt.Texts())
	}

	// 附件：离线也能添加，发送时保留。
	if err := tt.Click("添加附件"); err != nil {
		t.Fatalf("打开附件菜单失败：%v", err)
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatalf("选择附件失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("移除附件 guard.log") {
		t.Errorf("附件未挂上：%q", tt.Texts())
	}

	// 离线点发送、点重试此步骤都不改变消息、草稿和附件。
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(sess.Messages) != seed || a.Demo().Draft(SessionBotMain) != "离线时写的草稿" ||
		!tt.HasText("移除附件 guard.log") {
		t.Errorf("离线发送改变了状态：消息 %d，草稿 %q", len(sess.Messages), a.Demo().Draft(SessionBotMain))
	}
	if err := tt.Click(p17RetryStepLabel); err != nil {
		t.Fatalf("离线点击重试此步骤失败：%v", err)
	}
	tt.Frame()
	if len(sess.Messages) != seed {
		t.Errorf("离线单步重试追加了消息：%d", len(sess.Messages))
	}
	if tt.HasText("已恢复") || tt.HasText(p17RecoveredLine) {
		t.Errorf("离线单步重试不应改变工具块：%q", tt.Texts())
	}
	if !tt.HasText("已中断") || a.Demo().Draft(SessionBotMain) != "离线时写的草稿" ||
		!tt.HasText("移除附件 guard.log") {
		t.Error("离线单步重试改动了草稿、附件或错误状态")
	}

	// 模拟重连：横幅消失，占位恢复，草稿和附件仍在。
	if err := tt.Click(p17ReconnectLabel); err != nil {
		t.Fatalf("点击立即重连失败：%v", err)
	}
	tt.Frame()
	if composerOffline(a) {
		t.Error("重连后 composerOffline 仍为 true")
	}
	if tt.HasText(p17OfflineBannerText) {
		t.Errorf("重连后离线横幅仍在：%q", tt.Texts())
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "消息")
	if !ok {
		t.Fatal("重连后找不到消息输入框")
	}
	if field.Placeholder != p17OnlinePlaceholder {
		t.Errorf("重连后占位 = %q，期望 %q", field.Placeholder, p17OnlinePlaceholder)
	}
	if got := a.Demo().Draft(SessionBotMain); got != "离线时写的草稿" || !tt.HasText("移除附件 guard.log") {
		t.Errorf("重连清掉了草稿或附件：%q", got)
	}

	// 重连后单步重试：只标记本步骤恢复、补最后一行输出，不追加消息、不动草稿与附件。
	if err := tt.Click(p17RetryStepLabel); err != nil {
		t.Fatalf("重连后点击重试此步骤失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("已恢复") || !tt.HasText(p17RecoveredLine) || !tt.HasText("本步骤已重试") {
		t.Errorf("单步重试后工具块未恢复：%q", tt.Texts())
	}
	if tt.HasText("已中断") {
		t.Error("单步重试后仍显示已中断")
	}
	if len(sess.Messages) != seed {
		t.Errorf("单步重试追加了消息：%d，期望 %d", len(sess.Messages), seed)
	}
	if a.Demo().Draft(SessionBotMain) != "离线时写的草稿" || !tt.HasText("移除附件 guard.log") {
		t.Error("单步重试改动了草稿或附件")
	}

	// 重连后发送保留的草稿与附件：追加一条用户消息并开始模拟回复。
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("聚焦消息输入框失败：%v", err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed+2 {
		t.Fatalf("重连发送后消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	want := "离线时写的草稿\n附件：guard.log"
	if got := composerMessageText(sess.Messages[seed]); got != want {
		t.Errorf("发送的消息 = %q，期望 %q", got, want)
	}
	if got := a.Demo().Draft(SessionBotMain); got != "" {
		t.Errorf("发送后草稿 = %q，期望空", got)
	}
	if tt.HasText("移除附件 guard.log") {
		t.Error("发送后附件仍在输入区")
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[seed+1]); got != composerWantReply(a, SessionBotMain, "离线时写的草稿", 1) {
		t.Errorf("重连后的模拟回复 = %q，期望 %q", got, composerWantReply(a, SessionBotMain, "离线时写的草稿", 1))
	}
}

// TestP17CrossPageOfflineRetry 复现在 05 产生可重试回复、保留草稿和附件，
// 17 离线点击重试不追加消息，重连后重试恢复的跨页回归。
func TestP17CrossPageOfflineRetry(t *testing.T) {
	a := NewApp()
	a.startAt(5)
	tt5 := ui.NewTesterWith(p17ChatPageView(a, 5), 1440, 900, ui.TesterOptions{Now: p17TestNow()})

	// 在 05 发送一条消息并等模拟回复完成，产生可重试回复。
	sess := a.Demo().Session(SessionBotMain)
	seed := len(sess.Messages)
	tt5.Type("在 05 先执行一次检查")
	tt5.Key(0, ui.KeyEnter)
	tt5.Frame()
	tt5.Advance(3 * time.Second)
	before := len(sess.Messages)
	if before != seed+2 {
		t.Fatalf("05 发送后消息数 = %d，期望 %d（用户 + 模拟回复）", before, seed+2)
	}
	if a.Demo().Draft(SessionBotMain) != "" {
		t.Fatalf("05 发送后草稿应为空：%q", a.Demo().Draft(SessionBotMain))
	}
	// 在 05 留下草稿与附件，切到 17 后应共享保留。
	tt5.Type("跨页保留的草稿")
	if err := tt5.Click("添加附件"); err != nil {
		tt5.Close()
		t.Fatalf("05 打开附件菜单失败：%v", err)
	}
	if err := tt5.Click("sidebar.diff"); err != nil {
		tt5.Close()
		t.Fatalf("05 选择附件失败：%v", err)
	}
	tt5.Frame()
	if got := a.Demo().Draft(SessionBotMain); got != "跨页保留的草稿" {
		tt5.Close()
		t.Fatalf("05 草稿 = %q", got)
	}
	tt5.Close()

	// 切到 17（默认离线），共享草稿、附件和 05 的可重试回复都还在。
	a.GoTo(p17Page)
	tt := p17OpenWindow(t, a)
	if !composerOffline(a) {
		t.Fatal("page 17 未默认离线")
	}
	if !tt.HasText(p17OfflineBannerText) {
		t.Errorf("17 缺少离线横幅：%q", tt.Texts())
	}
	if !tt.HasText("跨页保留的草稿") || !tt.HasText("移除附件 sidebar.diff") {
		t.Errorf("17 未保留 05 的草稿或附件：%q", tt.Texts())
	}
	if !tt.HasText("在 05 先执行一次检查") || !tt.HasText("本地模拟回复（RoamBlocks 工程 Bot）") {
		t.Errorf("17 未显示 05 的用户消息与可重试回复：%q", tt.Texts())
	}

	// 17 离线时连点两次「重试」：不追加消息、不启动回复、草稿与附件不变。
	for i := 0; i < 2; i++ {
		if err := tt.Click("重试"); err != nil {
			t.Fatalf("离线点击重试失败：%v", err)
		}
		tt.Frame()
		if len(sess.Messages) != before {
			t.Fatalf("离线重试第 %d 次追加了消息：%d，期望 %d", i+1, len(sess.Messages), before)
		}
		if sess.Running {
			t.Fatal("离线重试不应启动生成")
		}
	}
	if got := a.Demo().Draft(SessionBotMain); got != "跨页保留的草稿" {
		t.Errorf("离线重试改动了草稿：%q", got)
	}
	if !tt.HasText("移除附件 sidebar.diff") {
		t.Error("离线重试清掉了附件")
	}

	// 模拟重连后点重试：恢复模拟回复，消息 +1，草稿与附件仍保留。
	if err := tt.Click(p17ReconnectLabel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if composerOffline(a) {
		t.Fatal("重连后仍离线")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("重连后点击重试失败：%v", err)
	}
	tt.Frame()
	if len(sess.Messages) != before+1 {
		t.Fatalf("重连重试后消息数 = %d，期望 %d", len(sess.Messages), before+1)
	}
	if !sess.Running {
		t.Error("重连重试应启动流式模拟回复")
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[before]); got != composerWantReply(a, SessionBotMain, "在 05 先执行一次检查", 2) {
		t.Errorf("重连重试回复 = %q，期望 %q", got, composerWantReply(a, SessionBotMain, "在 05 先执行一次检查", 2))
	}
	if sess.Running {
		t.Error("模拟回复结束后仍在生成")
	}
	if got := a.Demo().Draft(SessionBotMain); got != "跨页保留的草稿" || !tt.HasText("移除附件 sidebar.diff") {
		t.Errorf("重连重试清掉了草稿或附件：草稿 %q", got)
	}
	if strings.TrimSpace(composerMessageText(sess.Messages[seed])) != "在 05 先执行一次检查" {
		t.Errorf("05 的消息被改动：%q", composerMessageText(sess.Messages[seed]))
	}
}

func p17SearchField(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	in, ok := tt.AccessByRole(ui.RoleTextField, "搜索会话")
	if !ok {
		t.Fatalf("找不到历史搜索框；当前文字 %q", tt.Texts())
	}
	return in
}

func p17PanelButtonExists(tt *ui.Tester, name string) bool {
	for _, info := range tt.AccessAll() {
		if info.Name == name && info.Bounds.X > 900 && info.Bounds.W > 0 {
			return true
		}
	}
	return false
}

// TestP17SearchFirstEntry 用 ui.NewTester(a.View,1440,900) 从默认第 1 页进入 17，
// 覆盖 #116：首次进入保留离线示例与 deploy-prod 空态，且视图不留下未读取
// 信号的 Watch/Effect。
func TestP17SearchFirstEntry(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	a.GoTo(p17Page)
	tt.Frame()

	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("首次进入 17 有 Watch/Effect 未读取信号：%v", s)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("首次进入 17 有信号在绑定之外读取：%v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("首次进入 17 在绑定里写了信号：%v", w)
	}
	if !composerOffline(a) || !tt.HasText(p17OfflineBannerText) {
		t.Error("首次进入 17 应保留默认离线示例")
	}
	if got := a.Demo().HistoryQuery; got != p17DefaultQuery {
		t.Errorf("首次进入 17 历史查询 = %q，期望 %q", got, p17DefaultQuery)
	}
	if in := p17SearchField(t, tt); in.Value != p17DefaultQuery || in.Placeholder != "搜索会话…" {
		t.Errorf("首次进入 17 搜索框 = %q / 占位 %q", in.Value, in.Placeholder)
	}
	if !tt.HasText(p17EmptyTitle) ||
		!tt.HasText("当前筛选「deploy-prod」下无结果，原有历史会话未受影响。") {
		t.Errorf("首次进入 17 缺少 deploy-prod 空态：%q", tt.Texts())
	}
	if !p17PanelButtonExists(tt, "清空搜索") || !p17PanelButtonExists(tt, "清空筛选") {
		t.Error("首次进入 17 缺少清空搜索或清空筛选按钮")
	}
	if tt.HasText("统筹 · 侧栏重构") {
		t.Error("首次进入 17 不应显示历史列表条目")
	}
}

// TestP17SearchFollowsSharedQuery 覆盖已挂载状态下共享 HistoryQuery 被其它页或
// 测试改写时，搜索框、列表、空态和清空按钮一起同步；本地编辑保持焦点。
func TestP17SearchFollowsSharedQuery(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)

	a.Demo().SetHistoryQuery("侧栏")
	tt.Frame()
	if in := p17SearchField(t, tt); in.Value != "侧栏" {
		t.Errorf("共享查询改为 侧栏 后搜索框 = %q", in.Value)
	}
	if !tt.HasText("统筹 · 侧栏重构") || tt.HasText(p17EmptyTitle) {
		t.Errorf("共享查询改为 侧栏 后列表未同步：%q", tt.Texts())
	}
	if !p17PanelButtonExists(tt, "清空搜索") || p17PanelButtonExists(tt, "清空筛选") {
		t.Error("共享查询改为 侧栏 后清空按钮状态不符")
	}

	a.Demo().SetHistoryQuery("")
	tt.Frame()
	if in := p17SearchField(t, tt); in.Value != "" {
		t.Errorf("共享查询清空后搜索框 = %q，期望空", in.Value)
	}
	if !tt.HasText("统筹 · 侧栏重构") || tt.HasText(p17EmptyTitle) {
		t.Errorf("共享查询清空后列表未同步：%q", tt.Texts())
	}
	if p17PanelButtonExists(tt, "清空搜索") || p17PanelButtonExists(tt, "清空筛选") {
		t.Error("共享查询清空后不应显示清空按钮")
	}
	if got := a.Demo().HistoryView(); got.Total != 128 || len(got.Items) != 25 {
		t.Errorf("共享查询清空后历史 = total %d, items %d，期望 128 / 25", got.Total, len(got.Items))
	}

	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatalf("聚焦历史搜索失败：%v", err)
	}
	tt.Type("侧栏")
	tt.Frame()
	in := p17SearchField(t, tt)
	if in.Value != "侧栏" || !in.Focused || !tt.Focused("搜索会话") {
		t.Errorf("编辑搜索后值 = %q，Focused=%v/%v，期望 侧栏并保持焦点",
			in.Value, in.Focused, tt.Focused("搜索会话"))
	}
	if got := a.Demo().HistoryQuery; got != "侧栏" {
		t.Errorf("编辑搜索后 Demo.HistoryQuery = %q，期望 侧栏", got)
	}

	a.Demo().SetHistoryQuery("no-such-session")
	tt.Frame()
	in = p17SearchField(t, tt)
	if in.Value != "no-such-session" || !tt.Focused("搜索会话") {
		t.Errorf("共享查询改为不存在词后搜索框 = %q，Focused=%v", in.Value, tt.Focused("搜索会话"))
	}
	if !tt.HasText(p17EmptyTitle) ||
		!tt.HasText("当前筛选「no-such-session」下无结果，原有历史会话未受影响。") {
		t.Errorf("共享查询改为不存在词后空态未同步：%q", tt.Texts())
	}
	if !p17PanelButtonExists(tt, "清空搜索") || !p17PanelButtonExists(tt, "清空筛选") {
		t.Error("不存在词空态应同时显示清空搜索与清空筛选")
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("同步共享查询在绑定里写了信号：%v", w)
	}
}

// TestP17HistoryQueryCrossPages 覆盖离开 17 到 02 修改共享历史筛选再返回、
// 以及在其它页改写/清空共享查询后重挂 17：输入框、列表与清空按钮都与
// Demo.HistoryQuery 一致，且首次 deploy-prod 示例不会在重挂时再次覆盖用户状态。
func TestP17HistoryQueryCrossPages(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)

	if err := tt.Click("清空筛选"); err != nil {
		t.Fatalf("清空筛选失败：%v", err)
	}
	tt.Frame()
	if got := a.Demo().HistoryQuery; got != "" {
		t.Fatalf("清空筛选后查询 = %q，期望空", got)
	}

	a.GoTo(2)
	tt.Frame()
	in2 := p17SearchField(t, tt)
	if in2.Value != "" {
		t.Errorf("切到 02 后搜索框 = %q，期望空（跟随共享筛选）", in2.Value)
	}
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatalf("聚焦 02 搜索失败：%v", err)
	}
	tt.Type("侧栏")
	tt.Frame()
	if got := a.Demo().HistoryQuery; got != "侧栏" {
		t.Fatalf("02 输入后共享查询 = %q，期望 侧栏", got)
	}

	a.GoTo(p17Page)
	tt.Frame()
	in17 := p17SearchField(t, tt)
	if in17.Value != "侧栏" {
		t.Errorf("从 02 返回 17 搜索框 = %q，期望 侧栏", in17.Value)
	}
	if !tt.HasText("统筹 · 侧栏重构") || tt.HasText(p17EmptyTitle) {
		t.Errorf("从 02 返回 17 列表未跟随共享筛选：%q", tt.Texts())
	}
	if !p17PanelButtonExists(tt, "清空搜索") || p17PanelButtonExists(tt, "清空筛选") {
		t.Error("从 02 返回 17 清空按钮状态不符")
	}

	a.GoTo(5)
	tt.Frame()
	a.Demo().SetHistoryQuery("")
	a.GoTo(p17Page)
	tt.Frame()
	in17 = p17SearchField(t, tt)
	if in17.Value != "" {
		t.Errorf("其它页清空后重挂 17 搜索框 = %q，期望空", in17.Value)
	}
	if got := a.Demo().HistoryQuery; got != "" {
		t.Errorf("重挂 17 后共享查询 = %q，期望保持空而不重置为 deploy-prod", got)
	}
	if !tt.HasText("统筹 · 侧栏重构") || tt.HasText(p17EmptyTitle) {
		t.Errorf("其它页清空后重挂 17 列表未同步：%q", tt.Texts())
	}
	if p17PanelButtonExists(tt, "清空搜索") || p17PanelButtonExists(tt, "清空筛选") {
		t.Error("其它页清空后重挂 17 不应显示清空按钮")
	}

	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("跨页切回 17 有 Watch/Effect 未读取信号：%v", s)
	}
}

func TestP17NarrowSmoke(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: p17TestNow()})
	defer tt.Close()
	if !tt.HasText(p17OfflineBannerText) {
		t.Errorf("窄窗缺少离线横幅：%q", tt.Texts())
	}
	if !tt.HasText("跑一遍 Mio 单元测试并把结果汇总给我。") {
		t.Error("窄窗缺少站长消息")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外读取：%v", u)
	}
}

// TestP17NarrowNoOverlap 是 390px 窄窗的回归：离线条的提示文字、工具步骤行
// 的命令与右侧状态都必须在自己的框内省略，不得互相遮挡。
func TestP17NarrowNoOverlap(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: p17TestNow()})
	defer tt.Close()

	for _, tc := range []struct {
		name        string
		left, right string
	}{
		{"离线条", p17OfflineBannerText, p17ReconnectLabel},
		{"工具步骤行", "read_file · scripts/check-bunny.mjs", "已保留"},
		{"中断工具块头", "node scripts/check-bunny.mjs --plugin-check", "已中断"},
	} {
		l, ok := tt.Find(tc.left)
		if !ok {
			t.Fatalf("%s：找不到左侧文字 %q", tc.name, tc.left)
		}
		r, ok := tt.Find(tc.right)
		if !ok {
			t.Fatalf("%s：找不到右侧控件 %q", tc.name, tc.right)
		}
		if l.X+l.W > r.X+0.75 {
			t.Errorf("%s：%q 右边界 %g 越过 %q 左边界 %g（左 %+v 右 %+v）",
				tc.name, tc.left, l.X+l.W, tc.right, r.X, l, r)
		}
		if r.X+r.W > 390 {
			t.Errorf("%s：%q 超出 390 窗口：%+v", tc.name, tc.right, r)
		}
	}
}
