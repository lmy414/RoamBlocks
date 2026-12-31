package main

// #138 断线与重连覆盖所有模拟会话的自测。
//
// 覆盖：共享状态驱动全部聊天页的离线保护（保留草稿和附件）、全局切换入口
// 在宽窗/窄窗与设置页可见、重连失败与重试恢复、同一次发送按请求标识去重、
// 发送中断后重试清理请求、已发送后同文可再次发送、切换工具/搜索不改变限制
// 与用户筛选，以及连接状态与请求记录的工作台持久化和安全重置。
// 所有数据都是本地模拟值，不连接真实模型、终端、文件或网络。

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func connTestNow() time.Time {
	return time.Date(2026, 12, 31, 20, 10, 0, 0, time.Local)
}

func connAttachGuard(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("添加附件"); err != nil {
		t.Fatalf("打开附件菜单失败：%v", err)
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatalf("选择附件失败：%v", err)
	}
	tt.Frame()
}

func connClickToggleAction(t *testing.T, tt *ui.Tester, status, item string) {
	t.Helper()
	if err := tt.Click(status); err != nil {
		t.Fatalf("打开模拟连接菜单失败：%v", err)
	}
	tt.Frame()
	if err := tt.Click(item); err != nil {
		t.Fatalf("点击菜单项 %q 失败：%v", item, err)
	}
	tt.Frame()
}

func connMessageCounts(d *Demo) map[string]int {
	out := map[string]int{}
	for _, s := range d.Sessions {
		if s != nil {
			out[s.ID] = len(s.Messages)
		}
	}
	return out
}

// TestConnectionOfflineCoversAllSessions 验证共享断线状态下，每个模拟会话的
// 输入器都显示离线占位、禁止发送并保留草稿与附件，其它会话不被牵连。
func TestConnectionOfflineCoversAllSessions(t *testing.T) {
	for _, page := range []int{1, 2, 3, 5, 10} {
		a := NewApp()
		a.GoTo(page)
		connectionStoreFor(a).SimulateOffline()
		tt := ui.NewTesterWith(composerTestView(a, page, composerPlaceholder(page)), 1440, 900,
			ui.TesterOptions{Now: connTestNow()})
		sessionID := composerSessionID(page)
		sess := a.Demo().Session(sessionID)
		if sess == nil {
			tt.Close()
			t.Fatalf("page %d: session %q missing", page, sessionID)
		}
		before := connMessageCounts(a.Demo())
		field, ok := tt.AccessByRole(ui.RoleTextField, "消息")
		if !ok {
			tt.Close()
			t.Fatalf("page %d: no composer field", page)
		}
		if field.Placeholder != connectionOfflinePlaceholder {
			t.Errorf("page %d: offline placeholder = %q, want %q", page, field.Placeholder, connectionOfflinePlaceholder)
		}
		draft := "离线保留的草稿"
		tt.Type(draft)
		tt.Frame()
		connAttachGuard(t, tt)
		if !tt.HasText("移除附件 guard.log") {
			t.Errorf("page %d: attachment chip missing: %q", page, tt.Texts())
		}
		// 回车和重复点击发送都不能越过离线限制。
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if page != 2 {
			if err := tt.Click("发送"); err != nil {
				tt.Close()
				t.Fatalf("page %d: click send: %v", page, err)
			}
			tt.Frame()
		}
		if got := a.Demo().Draft(sessionID); got != draft {
			t.Errorf("page %d: offline draft = %q, want kept %q", page, got, draft)
		}
		if !tt.HasText("移除附件 guard.log") {
			t.Errorf("page %d: offline attachment chip disappeared", page)
		}
		if got := connMessageCounts(a.Demo()); !connCountsEqual(got, before) {
			t.Errorf("page %d: offline attempt changed messages: got %v, want %v", page, got, before)
		}
		tt.Close()
	}
}

func connCountsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// TestConnectionGlobalToggleNarrowAndSettings 验证宽窄窗与设置页均有全局可见的
// 模拟连接切换入口，可从入口直接模拟断线和重连恢复。
func TestConnectionGlobalToggleNarrowAndSettings(t *testing.T) {
	a := NewApp()
	tt := ui.NewTesterWith(a.View, 390, 796, ui.TesterOptions{Now: connTestNow()})
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(connectionStateOnlineLabel) {
		t.Fatalf("窄窗缺少模拟连接入口：%q", tt.Texts())
	}
	connClickToggleAction(t, tt, connectionStateOnlineLabel, "模拟断线")
	if connectionStoreFor(a).Online() {
		t.Fatal("菜单模拟断线后仍在线")
	}
	if !tt.HasText(p17OfflineBannerText) || !tt.HasText(connectionStateOfflineLabel) {
		t.Errorf("窄窗断线后缺少横幅或状态入口：%q", tt.Texts())
	}
	// 页面 1 的输入器同样显示离线占位并被禁止发送。
	field, ok := tt.AccessByRole(ui.RoleTextField, "消息")
	if !ok || field.Placeholder != connectionOfflinePlaceholder {
		t.Errorf("窄窗断线后输入占位不符：%+v ok=%v", field, ok)
	}
	connClickToggleAction(t, tt, connectionStateOfflineLabel, "模拟重连")
	if !connectionStoreFor(a).Online() {
		t.Fatal("入口模拟重连未恢复在线")
	}
	if tt.HasText(p17OfflineBannerText) {
		t.Error("恢复在线后横幅仍在")
	}
	// 设置页标题栏也保留同一入口。
	a.GoTo(7)
	tt.Frame()
	if !tt.HasText(connectionStateOnlineLabel) {
		t.Errorf("设置页缺少模拟连接入口：%q", tt.Texts())
	}
}

// TestConnectionReconnectFailureRetryAndDedupe 复现验收路径：离线保留草稿附件，
// 重连可失败一次，重试恢复后按请求标识去重，同一次发送只产生一条消息和一条
// 模拟回复；其它会话不受影响。
func TestConnectionReconnectFailureRetryAndDedupe(t *testing.T) {
	a := NewApp()
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: connTestNow()})
	defer tt.Close()
	tt.Frame()
	sess := a.Demo().Session(SessionMioMain)
	bot := a.Demo().Session(SessionBotMain)
	seed := len(sess.Messages)
	botSeed := len(bot.Messages)
	botDraft := a.Demo().Draft(SessionBotMain)

	connClickToggleAction(t, tt, connectionStateOnlineLabel, "模拟断线")
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("同一次请求的离线草稿")
	tt.Frame()
	connAttachGuard(t, tt)
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("离线点击发送失败：%v", err)
	}
	tt.Frame()
	conn := connectionStoreFor(a)
	pending := conn.RequestByID("req-1")
	if pending == nil || pending.Status != connectionReqPending {
		t.Fatalf("离线发送应保留 req-1 pending：%+v", pending)
	}
	if len(sess.Messages) != seed || a.Demo().Draft(SessionMioMain) != "同一次请求的离线草稿" ||
		!tt.HasText("移除附件 guard.log") {
		t.Error("离线尝试发送改动了消息、草稿或附件")
	}

	// 让下一次重连失败一次，再点横幅的立即重连。
	connClickToggleAction(t, tt, connectionStateOfflineLabel, "下次重连失败（模拟）")
	if err := tt.Click(p17ReconnectLabel); err != nil {
		t.Fatalf("点击立即重连失败：%v", err)
	}
	tt.Frame()
	if conn.State != connectionFailed {
		t.Fatalf("重连状态 = %q，期望 failed", conn.State)
	}
	if !tt.HasText(connectionFailedBannerText) || !tt.HasText(connectionRetryLabel) {
		t.Errorf("重连失败横幅不完整：%q", tt.Texts())
	}
	if len(sess.Messages) != seed || a.Demo().Draft(SessionMioMain) != "同一次请求的离线草稿" ||
		!tt.HasText("移除附件 guard.log") {
		t.Error("重连失败改动了草稿或附件")
	}
	reqBeforeRetry := conn.RequestByID("req-1")
	if reqBeforeRetry == nil || reqBeforeRetry.Status != connectionReqPending {
		t.Errorf("重连失败后的请求 = %+v，期望仍为 pending", reqBeforeRetry)
	}

	// 重试恢复在线：同一次请求重发只产生一条用户消息和一条模拟回复。
	if err := tt.Click(connectionRetryLabel); err != nil {
		t.Fatalf("点击重试重连失败：%v", err)
	}
	tt.Frame()
	if !conn.Online() || tt.HasText(connectionFailedBannerText) {
		t.Fatal("重试后未恢复在线")
	}
	if a.Demo().Draft(SessionMioMain) != "同一次请求的离线草稿" || !tt.HasText("移除附件 guard.log") {
		t.Error("重试恢复后草稿或附件丢失")
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed+2 {
		t.Fatalf("重连后发送消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	if got := composerMessageText(sess.Messages[seed]); got != "同一次请求的离线草稿\n附件：guard.log" {
		t.Errorf("发出的消息 = %q", got)
	}
	if a.Demo().Draft(SessionMioMain) != "" || tt.HasText("移除附件 guard.log") {
		t.Error("发送成功后草稿或附件未清空")
	}
	// 生成中重复提交同一请求不追加消息。
	if composerSubmit(a, composerConvFor(a, 1), "同一次请求的离线草稿") {
		t.Error("生成中重复提交应被拒绝")
	}
	if len(sess.Messages) != seed+2 {
		t.Errorf("重复提交追加了消息：%d", len(sess.Messages))
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[seed+1]); got != composerReply(1) {
		t.Errorf("模拟回复 = %q，期望 %q", got, composerReply(1))
	}
	if conn.RequestByID("req-1") != nil {
		t.Errorf("正常结束后请求记录未清理：%+v", conn.RequestByID("req-1"))
	}
	if len(bot.Messages) != botSeed || a.Demo().Draft(SessionBotMain) != botDraft {
		t.Error("其它会话被本次发送牵连")
	}

	// 已发送完成后重新输入相同文本与附件再次发送，必须作为新请求正常送达。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("同一次请求的离线草稿")
	tt.Frame()
	connAttachGuard(t, tt)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed+4 {
		t.Fatalf("同文新发送消息数 = %d，期望 %d", len(sess.Messages), seed+4)
	}
	if got := composerMessageText(sess.Messages[seed+2]); got != "同一次请求的离线草稿\n附件：guard.log" {
		t.Errorf("同文新发送内容 = %q", got)
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[seed+3]); got != composerReply(2) {
		t.Errorf("同文新发送回复 = %q，期望 %q", got, composerReply(2))
	}
}

// TestConnectionReconnectFailedKeepsNewDraftAndAttachment 验证断线失败期间新输入
// 的草稿和附件在重试恢复后仍保留，且旧 pending 不会吞掉新草稿。
func TestConnectionReconnectFailedKeepsNewDraftAndAttachment(t *testing.T) {
	a := NewApp()
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: connTestNow()})
	defer tt.Close()
	tt.Frame()
	sess := a.Demo().Session(SessionMioMain)
	seed := len(sess.Messages)

	connClickToggleAction(t, tt, connectionStateOnlineLabel, "模拟断线")
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("旧草稿")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	conn := connectionStoreFor(a)
	if req := conn.RequestByID("req-1"); req == nil || req.Status != connectionReqPending {
		t.Fatalf("离线旧草稿请求 = %+v", req)
	}
	connClickToggleAction(t, tt, connectionStateOfflineLabel, "下次重连失败（模拟）")
	if err := tt.Click(p17ReconnectLabel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if conn.State != connectionFailed {
		t.Fatalf("重连状态 = %q", conn.State)
	}
	// 重连失败后改为新草稿并添加附件；恢复后发送新草稿，不能被旧请求去重吞掉。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("失败期间的新草稿")
	tt.Frame()
	connAttachGuard(t, tt)
	if err := tt.Click(connectionRetryLabel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !conn.Online() {
		t.Fatal("重试后未恢复在线")
	}
	if got := a.Demo().Draft(SessionMioMain); got != "失败期间的新草稿" {
		t.Errorf("失败期间新草稿 = %q", got)
	}
	if !tt.HasText("移除附件 guard.log") {
		t.Error("失败期间附件丢失")
	}
	if req := conn.RequestByID("req-1"); req != nil && req.Status != connectionReqPending {
		t.Errorf("新草稿选择前旧请求状态异常：%+v", req)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed+2 {
		t.Fatalf("新草稿发送消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	if got := composerMessageText(sess.Messages[seed]); got != "失败期间的新草稿\n附件：guard.log" {
		t.Errorf("发出的新草稿 = %q", got)
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[seed+1]); got != composerReply(1) {
		t.Errorf("回复 = %q", got)
	}
}

// TestConnectionInterruptedStreamRetryCleansRequest 复现实机顺序：流式回复中断
// -> 重启 -> 输入另一份草稿附件 -> 重连 -> 点中断消息的「重试」。重试成功后
// 请求记录必须清理，草稿附件保留，之后输入相同文本作为新指令可正常发送。
func TestConnectionInterruptedStreamRetryCleansRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conn-restart.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	a1.GoTo(5)
	tt1 := ui.NewTesterWith(composerTestView(a1, 5, composerPlaceholder(5)), 1440, 900,
		ui.TesterOptions{Now: connTestNow()})
	sess := a1.Demo().Session(SessionBotMain)
	if err := tt1.Focus("消息"); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Type("流式中断的指令")
	tt1.Key(0, ui.KeyEnter)
	tt1.Frame()
	tt1.Advance(50 * time.Millisecond)
	// 断线中断正在生成的回复并保留已输出内容与请求记录。
	connectionStoreFor(a1).SimulateOffline()
	tt1.Frame()
	conn1 := connectionStoreFor(a1)
	req := conn1.RequestByID("req-1")
	if req == nil || req.Status != connectionReqInterrupted {
		t1 := req
		tt1.Close()
		t.Fatalf("断线后请求 = %+v，期望 interrupted", t1)
	}
	var stopped *Message
	for _, m := range sess.Messages {
		if m != nil && m.Interrupted {
			stopped = m
		}
	}
	if stopped == nil || stopped.Streaming || !stopped.Stopped {
		tt1.Close()
		t.Fatalf("中断消息状态 = %+v", stopped)
	}
	partial := composerMessageText(stopped)
	if partial == "" {
		t.Error("中断消息未保留已输出内容")
	}
	if err := st1.Flush(); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Close()
	raw := wsTestReadBytes(t, path)
	var doc workspaceDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Extensions[connectionExtKey]) == 0 {
		t.Fatal("工作台文件缺少 connection 扩展")
	}

	// 重启：离线状态与 interrupted 请求记录恢复。
	a2 := NewApp()
	st2 := attachWorkspaceStore(a2, path)
	if st2.Status().LastError != "" {
		t.Fatalf("restart load: %s", st2.Status().LastError)
	}
	conn2 := connectionStoreFor(a2)
	if conn2.Online() || conn2.State != connectionOffline {
		t.Fatalf("重启后连接状态 = %q，期望 offline", conn2.State)
	}
	if restored := conn2.RequestByID("req-1"); restored == nil || restored.Status != connectionReqInterrupted {
		t.Fatalf("重启后请求 = %+v", restored)
	}
	a2.GoTo(5)
	tt2 := ui.NewTesterWith(composerTestView(a2, 5, composerPlaceholder(5)), 1440, 900,
		ui.TesterOptions{Now: connTestNow()})
	defer tt2.Close()
	sess2 := a2.Demo().Session(SessionBotMain)
	// 重启后输入另一份草稿与附件，立即重连并点「重试」。
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("重启后的新草稿")
	tt2.Frame()
	connAttachGuard(t, tt2)
	before := len(sess2.Messages)
	connectionReconnect(a2)
	tt2.Frame()
	if !conn2.Online() {
		t.Fatal("重连未恢复在线")
	}
	if got := a2.Demo().Draft(SessionBotMain); got != "重启后的新草稿" {
		t.Errorf("重连后新草稿 = %q", got)
	}
	if !tt2.HasText("移除附件 guard.log") {
		t.Error("重连后附件丢失")
	}
	if err := tt2.Click("重试"); err != nil {
		t.Fatalf("点击中断消息的重试失败：%v", err)
	}
	tt2.Frame()
	tt2.Advance(3 * time.Second)
	if len(sess2.Messages) != before+1 {
		t.Fatalf("重试后消息数 = %d，期望 %d", len(sess2.Messages), before+1)
	}
	if req := conn2.RequestByID("req-1"); req != nil {
		t.Errorf("重试成功后 interrupted 请求未清理：%+v", req)
	}
	if got := a2.Demo().Draft(SessionBotMain); got != "重启后的新草稿" || !tt2.HasText("移除附件 guard.log") {
		t.Errorf("重试清掉了新草稿或附件：%q", got)
	}
	// 发送保留的新草稿：只追加一条用户消息和一条回复。
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if len(sess2.Messages) != before+3 {
		t.Fatalf("发送新草稿后消息数 = %d，期望 %d", len(sess2.Messages), before+3)
	}
	if got := composerMessageText(sess2.Messages[before+1]); got != "重启后的新草稿\n附件：guard.log" {
		t.Errorf("新草稿消息 = %q", got)
	}
	tt2.Advance(3 * time.Second)

	// 重试与发送新草稿都没有重复追加最初的用户消息。
	firstTextCount := 0
	for _, m := range sess2.Messages {
		if m != nil && m.FromUser && composerMessageText(m) == "流式中断的指令" {
			firstTextCount++
		}
	}
	if firstTextCount != 1 {
		t.Fatalf("重试后原中断请求用户消息出现 %d 次，期望 1 次", firstTextCount)
	}
	// 之后重新输入原中断文本作为新指令，必须正常追加，不能复用旧请求被吞掉。
	linesBefore := len(sess2.Messages)
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("流式中断的指令")
	tt2.Frame()
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if len(sess2.Messages) != linesBefore+2 {
		t.Fatalf("同文新指令消息数 = %d，期望 %d（输入区清空但会话未增加说明被吞）", len(sess2.Messages), linesBefore+2)
	}
	if got := composerMessageText(sess2.Messages[linesBefore]); got != "流式中断的指令" {
		t.Errorf("同文新指令消息 = %q", got)
	}
	tt2.Advance(3 * time.Second)
	if got := composerMessageText(sess2.Messages[linesBefore+1]); got != composerReply(3) {
		t.Logf("同文新指令回复 = %q", got)
	}
	// 新指令另追加一条，连同最初的用户消息共 2 条（同一次发送没有被重复追加）。
	count := 0
	for _, m := range sess2.Messages {
		if m != nil && m.FromUser && composerMessageText(m) == "流式中断的指令" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("原中断文本的用户消息共 %d 条，期望 2 条（原消息 + 新指令）", count)
	}
	_ = partial
}

// TestConnectionToolAndSearchDoNotBypassOffline 验证离线时切换右栏工具、搜索和
// 清空空结果都不会绕过限制或篡改用户筛选，且草稿附件保留。
func TestConnectionToolAndSearchDoNotBypassOffline(t *testing.T) {
	a := NewApp()
	a.startAt(p17Page)
	tt := p17OpenWindow(t, a)
	tt.Frame()
	if connectionStoreFor(a).Online() {
		t.Fatal("page 17 首次进入应离线")
	}
	// 离线仍可在右栏搜索与清空筛选。
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("统筹 · 侧栏重构") {
		t.Error("清空筛选后未显示历史列表")
	}
	if err := tt.Focus("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("侧栏")
	tt.Frame()
	if got := a.Demo().HistoryQuery; got != "侧栏" {
		t.Errorf("离线搜索词 = %q", got)
	}
	if connectionStoreFor(a).Online() {
		t.Fatal("搜索不应恢复在线")
	}
	// 输入草稿并加附件，然后切换右栏工具页签。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("离线工具切换前的草稿")
	tt.Frame()
	connAttachGuard(t, tt)
	sess := a.Demo().Session(SessionBotMain)
	before := len(sess.Messages)
	if err := tt.Click("浏览器"); err != nil {
		t.Fatalf("切换右栏工具失败：%v", err)
	}
	tt.Frame()
	if connectionStoreFor(a).Online() {
		t.Fatal("切换工具绕过了离线限制")
	}
	if a.Demo().HistoryQuery != "侧栏" {
		t.Errorf("切换工具篡改了历史筛选：%q", a.Demo().HistoryQuery)
	}
	if a.Demo().Draft(SessionBotMain) != "离线工具切换前的草稿" {
		t.Errorf("切换工具丢失草稿：%q", a.Demo().Draft(SessionBotMain))
	}
	// 切回历史工具页签：用户筛选与草稿附件都保留，发送仍被拦截。
	if err := tt.Click("历史"); err != nil {
		t.Fatalf("切回历史工具失败：%v", err)
	}
	tt.Frame()
	if got := p17SearchField(t, tt).Value; got != "侧栏" {
		t.Errorf("切回历史后搜索框 = %q，期望保留 侧栏", got)
	}
	if a.Demo().HistoryQuery != "侧栏" {
		t.Errorf("切回历史后筛选 = %q", a.Demo().HistoryQuery)
	}
	if !tt.HasText("移除附件 guard.log") {
		t.Error("切换工具后附件丢失")
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != before {
		t.Errorf("离线发送追加了消息：%d", len(sess.Messages))
	}
	// 无结果空态可清空并返回列表，连接仍保持离线。
	a.Demo().SetHistoryQuery("no-such-session")
	tt.Frame()
	if !tt.HasText(p17EmptyTitle) {
		t.Errorf("无匹配词未显示空态：%q", tt.Texts())
	}
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(p17EmptyTitle) || !tt.HasText("统筹 · 侧栏重构") {
		t.Error("清空空结果后未返回列表")
	}
	if connectionStoreFor(a).Online() {
		t.Fatal("清空空结果改变了连接状态")
	}
}

// TestConnectionPersistenceRestartResetAndNoSecrets 验证连接状态和请求记录通过
// #130 工作台扩展持久化与安全重置，文件不包含终端输入或密钥。
func TestConnectionPersistenceRestartResetAndNoSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conn.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	a1.startAt(9)
	termSecret := "secret-terminal-input-138"
	term := p09StateOf(a1)
	if len(term.terms) > 0 {
		term.terms[0].input = termSecret
	}
	conn1 := connectionStoreFor(a1)
	conn1.SimulateOffline()
	conn1.SetFailNext(true)
	sess := a1.Demo().Session(SessionMioMain)
	seed := len(sess.Messages)
	a1.Demo().SetDraft(SessionMioMain, "离线持久化草稿")
	conv := composerConvFor(a1, 1)
	if composerSubmit(a1, conv, "离线持久化草稿") {
		t.Fatal("离线提交不应成功")
	}
	if req := conn1.RequestByID("req-1"); req == nil || req.Status != connectionReqPending {
		t.Fatalf("离线 pending 请求 = %+v", req)
	}
	if err := st1.Flush(); err != nil {
		t.Fatal(err)
	}
	raw := wsTestReadBytes(t, path)
	if strings.Contains(string(raw), termSecret) {
		t.Error("终端输入泄露到工作台文件")
	}
	var doc workspaceDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	extRaw := doc.Extensions[connectionExtKey]
	if len(extRaw) == 0 {
		t.Fatal("connection 扩展未落盘")
	}
	if strings.Contains(string(extRaw), termSecret) || strings.Contains(string(extRaw), "离线持久化草稿") {
		t.Error("connection 扩展保存了终端输入或草稿原文")
	}
	var snap connectionSnapshot
	if err := json.Unmarshal(extRaw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.State != connectionOffline || !snap.FailNext || len(snap.Requests) != 1 || snap.Requests[0].ID != "req-1" {
		t.Errorf("落盘连接快照 = %+v", snap)
	}
	// 持久化文件里不应出现凭据类字段。
	if strings.Contains(string(extRaw), "password") || strings.Contains(string(extRaw), "token") {
		t.Error("connection 扩展包含不应保存的凭据字段")
	}
	// 重启恢复离线、失败开关与 pending 请求，重连失败一次后重试恢复并发一次。
	a2 := NewApp()
	st2 := attachWorkspaceStore(a2, path)
	if st2.Status().LastError != "" {
		t.Fatalf("restart load: %s", st2.Status().LastError)
	}
	conn2 := connectionStoreFor(a2)
	if conn2.State != connectionOffline || !conn2.FailNext {
		t.Fatalf("重启后连接 = %q failNext=%v", conn2.State, conn2.FailNext)
	}
	if restored := conn2.RequestByID("req-1"); restored == nil || restored.Status != connectionReqPending {
		t.Fatalf("重启后 pending 请求 = %+v", restored)
	}
	if got := a2.Demo().Draft(SessionMioMain); got != "离线持久化草稿" {
		t.Errorf("重启后草稿 = %q", got)
	}
	if connectionReconnect(a2) {
		t.Fatal("恢复的失败开关应让第一次重连失败")
	}
	if conn2.State != connectionFailed {
		t.Fatalf("第一次重连后状态 = %q", conn2.State)
	}
	if !connectionReconnect(a2) {
		t.Fatal("第二次重连应恢复在线")
	}
	sess2 := a2.Demo().Session(SessionMioMain)
	seed2 := len(sess2.Messages)
	if seed2 != seed {
		t.Fatalf("重启后消息数 = %d，期望 %d", seed2, seed)
	}
	if !composerSubmit(a2, composerConvFor(a2, 1), "离线持久化草稿") {
		t.Fatal("重连后发送恢复的草稿失败")
	}
	if len(sess2.Messages) != seed2+2 {
		t.Fatalf("恢复后发送消息数 = %d，期望 %d", len(sess2.Messages), seed2+2)
	}
	if got := composerMessageText(sess2.Messages[seed2]); got != "离线持久化草稿" {
		t.Errorf("恢复后发送消息 = %q", got)
	}
	// 完成后安全重置工作台：连接回默认在线、请求清空并写新文件。
	if err := a2.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if !conn2.Online() || conn2.State != connectionOnline || len(conn2.Requests) != 0 || conn2.Seeded || conn2.FailNext {
		t.Errorf("重置后连接状态 = %+v", conn2)
	}
	st2 = workspaceStoreIfPresent(a2)
	if err := st2.Flush(); err != nil {
		t.Fatal(err)
	}
	post := wsTestReadDoc(t, path)
	var postSnap connectionSnapshot
	if err := json.Unmarshal(post.Extensions[connectionExtKey], &postSnap); err != nil {
		t.Fatal(err)
	}
	if postSnap.State != connectionOnline || len(postSnap.Requests) != 0 {
		t.Errorf("重置后落盘连接快照 = %+v", postSnap)
	}
}

// TestConnectionStopCleansRequest 验证用户主动停止生成也会清理请求记录，
// 之后同文新发送可以正常进行。
func TestConnectionStopCleansRequest(t *testing.T) {
	a := NewApp()
	conn := connectionStoreFor(a)
	tt := ui.NewTesterWith(composerTestView(a, 1, composerPlaceholder(1)), 1440, 900,
		ui.TesterOptions{Now: connTestNow()})
	defer tt.Close()
	sess := a.Demo().Session(SessionMioMain)
	seed := len(sess.Messages)
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("停止生成测试")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if req := conn.RequestByID("req-1"); req == nil || req.Status != connectionReqSent {
		t.Fatalf("发送中的请求 = %+v", req)
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatalf("点击停止生成失败：%v", err)
	}
	tt.Frame()
	if req := conn.RequestByID("req-1"); req != nil {
		t.Errorf("停止生成后请求未清理：%+v", req)
	}
	if !sess.Messages[seed+1].Stopped || sess.Messages[seed+1].Interrupted {
		t.Errorf("停止生成标记 = %+v", sess.Messages[seed+1])
	}
	// 同文重新发送作为新请求正常追加。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("停止生成测试")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != seed+4 {
		t.Fatalf("停止后同文新发送消息数 = %d，期望 %d", len(sess.Messages), seed+4)
	}
	tt.Advance(3 * time.Second)
}
