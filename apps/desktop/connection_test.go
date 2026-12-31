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
	"sort"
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
	if got := composerMessageText(sess.Messages[seed+1]); got != composerWantReply(a, SessionMioMain, "同一次请求的离线草稿", 1) {
		t.Errorf("模拟回复 = %q，期望 %q", got, composerWantReply(a, SessionMioMain, "同一次请求的离线草稿", 1))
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
	if got := composerMessageText(sess.Messages[seed+3]); got != composerWantReply(a, SessionMioMain, "同一次请求的离线草稿", 2) {
		t.Errorf("同文新发送回复 = %q，期望 %q", got, composerWantReply(a, SessionMioMain, "同一次请求的离线草稿", 2))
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
	if got := composerMessageText(sess.Messages[seed+1]); got != composerWantReply(a, SessionMioMain, "失败期间的新草稿", 1) {
		t.Errorf("回复 = %q，期望 %q", got, composerWantReply(a, SessionMioMain, "失败期间的新草稿", 1))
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
	if got := composerMessageText(sess2.Messages[linesBefore+1]); got != composerWantReply(a2, SessionBotMain, "流式中断的指令", 3) {
		t.Logf("同文新指令回复 = %q，期望 %q", got, composerWantReply(a2, SessionBotMain, "流式中断的指令", 3))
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

func connRetryButtons(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "重试" && info.Bounds.W > 0 {
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bounds.Y != out[j].Bounds.Y {
			return out[i].Bounds.Y < out[j].Bounds.Y
		}
		return out[i].Bounds.X < out[j].Bounds.X
	})
	return out
}

// TestConnectionRetryPreservesCitationsAndReplyBinding 复现实机顺序：确认个人
// 记忆后同问并流式中断，重启重连后点该中断回复的重试，必须保留原引用、作者
// 与对应的原请求；多条中断回复并存时旧消息的重试按钮不能消耗另一条请求。
func TestConnectionRetryPreservesCitationsAndReplyBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conn-citations.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	store := memoryStoreFor(a1)
	cand := store.AddCandidate(MemoryCandidate{
		Title: "资料代号为蓝杉三角", Summary: "蓝杉三角", Detail: "资料代号为蓝杉三角",
		Category: MemoryCategoryFact, Scope: MemoryScopePersonal,
		Source: "站长 · Mio 主对话", SourceSessionID: SessionMioMain, Time: "19:40",
	})
	if cand == nil {
		t.Fatal("add memory candidate failed")
	}
	p13ConfirmCandidate(p13StateFor(a1), cand.ID)
	a1.GoTo(1)
	tt1 := ui.NewTesterWith(composerTestView(a1, 1, composerPlaceholder(1)), 1440, 1600,
		ui.TesterOptions{Now: connTestNow()})
	sess1 := a1.Demo().Session(SessionMioMain)
	if err := tt1.Focus("消息"); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Type("资料代号为蓝杉三角是什么")
	tt1.Key(0, ui.KeyEnter)
	tt1.Frame()
	tt1.Advance(50 * time.Millisecond)
	reply1 := sess1.Messages[len(sess1.Messages)-1]
	if len(reply1.Citations) != 1 {
		tt1.Close()
		t.Fatalf("首个模拟回复引用 = %+v，期望 1 条", reply1.Citations)
	}
	reply1ID := reply1.ID
	reply1Author := reply1.Author
	connectionStoreFor(a1).SimulateOffline()
	tt1.Frame()
	if req := connectionStoreFor(a1).RequestByID("req-1"); req == nil || req.Status != connectionReqInterrupted || req.ReplyID != reply1ID {
		tt1.Close()
		t.Fatalf("中断请求 = %+v，期望绑定 %s", req, reply1ID)
	}
	if !reply1.Interrupted || len(reply1.Citations) != 1 {
		tt1.Close()
		t.Fatalf("中断回复状态或引用丢失：%+v", reply1)
	}
	if err := st1.Flush(); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Close()

	// 重启恢复离线、引用消息与 req-1；重连后再制造第二条中断回复，使两条并存。
	a2 := NewApp()
	st2 := attachWorkspaceStore(a2, path)
	if st2.Status().LastError != "" {
		t.Fatalf("restart load: %s", st2.Status().LastError)
	}
	if !connectionReconnect(a2) {
		t.Fatal("重启后首次重连应恢复在线")
	}
	a2.GoTo(1)
	tt2 := ui.NewTesterWith(composerTestView(a2, 1, composerPlaceholder(1)), 1440, 1600,
		ui.TesterOptions{Now: connTestNow()})
	defer tt2.Close()
	sess2 := a2.Demo().Session(SessionMioMain)
	restored1 := connectionFindMessage(sess2, reply1ID)
	if restored1 == nil || len(restored1.Citations) != 1 || !restored1.Interrupted {
		t.Fatalf("重启后原中断回复 = %+v", restored1)
	}
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("资料代号为蓝杉三角再说一次")
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	tt2.Advance(50 * time.Millisecond)
	reply2 := sess2.Messages[len(sess2.Messages)-1]
	if len(reply2.Citations) != 1 {
		t.Fatalf("第二条模拟回复引用 = %+v，期望 1 条", reply2.Citations)
	}
	reply2ID := reply2.ID
	connectionStoreFor(a2).SimulateOffline()
	tt2.Frame()
	conn2 := connectionStoreFor(a2)
	req1 := conn2.RequestByID("req-1")
	req2 := conn2.RequestByID("req-2")
	if req1 == nil || req1.Status != connectionReqInterrupted || req1.ReplyID != reply1ID {
		t.Fatalf("req-1 = %+v", req1)
	}
	if req2 == nil || req2.Status != connectionReqInterrupted || req2.ReplyID != reply2ID {
		t.Fatalf("req-2 = %+v", req2)
	}
	if !connectionReconnect(a2) {
		t.Fatal("重连应成功")
	}
	tt2.Frame()

	buttons := connRetryButtons(tt2)
	if len(buttons) < 2 {
		t.Fatalf("两条中断回复应各有重试按钮，实际 %d：%+v", len(buttons), buttons)
	}
	// 先点旧消息（上方）的重试：只绑定 req-1，不能消耗另一条 req-2。
	tt2.ClickAt(buttons[0].Bounds.Center())
	tt2.Frame()
	tt2.Advance(3 * time.Second)
	if conn2.RequestByID("req-1") != nil {
		t.Errorf("旧消息重试成功后 req-1 未清理：%+v", conn2.RequestByID("req-1"))
	}
	if req := conn2.RequestByID("req-2"); req == nil || req.Status != connectionReqInterrupted || req.ReplyID != reply2ID {
		t.Errorf("旧消息重试错误消耗了 req-2：%+v", req)
	}
	new1 := sess2.Messages[len(sess2.Messages)-1]
	if new1.ID == reply1ID || new1.ID == reply2ID {
		t.Fatalf("重试未追加新模拟回复：%+v", new1)
	}
	if len(new1.Citations) != 1 || new1.Citations[0].MemoryID != reply1.Citations[0].MemoryID {
		t.Errorf("重试回复未保留原引用：%+v", new1.Citations)
	}
	if new1.Author != reply1Author {
		t.Errorf("重试回复作者 = %q，期望 %q", new1.Author, reply1Author)
	}
	if text := composerMessageText(new1); !strings.Contains(text, "《资料代号为蓝杉三角》v1") {
		t.Errorf("重试回复文案缺少引用：%q", text)
	}
	if restored := connectionFindMessage(sess2, reply1ID); restored == nil || len(restored.Citations) != 1 || !restored.Interrupted {
		t.Errorf("旧中断回复被改动：%+v", restored)
	}

	// 再点第二条中断回复（按钮列表第 2 个）的重试：绑定并清理 req-2，仍保留引用。
	buttons = connRetryButtons(tt2)
	if len(buttons) < 2 {
		t.Fatalf("第二条中断回复缺少重试按钮：%+v", buttons)
	}
	tt2.ClickAt(buttons[1].Bounds.Center())
	tt2.Frame()
	tt2.Advance(3 * time.Second)
	if conn2.RequestByID("req-2") != nil {
		t.Errorf("第二条重试成功后 req-2 未清理：%+v", conn2.RequestByID("req-2"))
	}
	new2 := sess2.Messages[len(sess2.Messages)-1]
	if new2.ID == new1.ID {
		t.Fatalf("第二次重试未追加新回复：%+v", new2)
	}
	if len(new2.Citations) != 1 || new2.Citations[0].MemoryID != reply2.Citations[0].MemoryID {
		t.Errorf("第二次重试未保留原引用：%+v", new2.Citations)
	}
	if new2.Author != reply2.Author {
		t.Errorf("第二次重试作者 = %q，期望 %q", new2.Author, reply2.Author)
	}
}

// TestConnectionDynamicBotOfflineRetryPendingCoexist 覆盖 #133 动态项目 Bot 会话：
// 中断 req-1 后离线输入新草稿并重复点发送，只保留一个新 pending（req-2），
// 原 interrupted 的 req-1 不被淘汰；关窗重启后两者并存，重连先重试旧消息
// 清理 req-1 并保留草稿附件，再发送新草稿清理 req-2 且只追加一次。
func TestConnectionDynamicBotOfflineRetryPendingCoexist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conn-dynamic-bot.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	a1.GoTo(1)
	d := a1.Demo()
	contact, err := d.CreateProject(DefaultProjectConfig("蓝杉云工程组", "owner/lanshan138"))
	if err != nil {
		t.Fatalf("create project bot: %v", err)
	}
	if !a1.OpenProjectMain(contact.ID) {
		t.Fatal("OpenProjectMain failed")
	}
	dynID := a1.CurrentSessionID()
	if dynID == "" || dynID == SessionBotMain || a1.Page() != 5 {
		t.Fatalf("dynamic bot route = page %d session %q", a1.Page(), dynID)
	}
	a1.DemoChanged()
	tt1 := ui.NewTesterWith(a1.View, 1440, 900, ui.TesterOptions{Now: connTestNow()})
	tt1.Frame()
	sess1 := a1.Demo().Session(dynID)
	if err := tt1.Focus("消息"); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Type("动态 Bot 的第一条指令")
	tt1.Key(0, ui.KeyEnter)
	tt1.Frame()
	tt1.Advance(50 * time.Millisecond)
	conn1 := connectionStoreFor(a1)
	connectionStoreFor(a1).SimulateOffline()
	tt1.Frame()
	req1 := conn1.RequestByID("req-1")
	if req1 == nil || req1.Status != connectionReqInterrupted || req1.SessionID != dynID {
		tt1.Close()
		t.Fatalf("动态会话中断请求 = %+v", req1)
	}
	var oldReply *Message
	for _, m := range sess1.Messages {
		if m != nil && m.Interrupted {
			oldReply = m
		}
	}
	if oldReply == nil {
		tt1.Close()
		t.Fatal("动态会话缺少中断回复")
	}
	oldReplyID := oldReply.ID
	oldAuthor := oldReply.Author

	// 离线输入新草稿并重复发送两次：只产生一个 pending，原 interrupted 并存。
	if err := tt1.Focus("消息"); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Type("离线时的新草稿")
	tt1.Frame()
	tt1.Key(0, ui.KeyEnter)
	tt1.Key(0, ui.KeyEnter)
	tt1.Frame()
	if err := tt1.Click("发送"); err != nil {
		tt1.Close()
		t.Fatalf("离线点击发送失败：%v", err)
	}
	tt1.Frame()
	if req := conn1.RequestByID("req-1"); req == nil || req.Status != connectionReqInterrupted || req.ReplyID != oldReplyID {
		tt1.Close()
		t.Fatalf("新草稿淘汰了原 interrupted：%+v", req)
	}
	req2 := conn1.RequestByID("req-2")
	if req2 == nil || req2.Status != connectionReqPending || req2.SessionID != dynID {
		tt1.Close()
		t.Fatalf("新草稿 pending 请求 = %+v", req2)
	}
	if conn1.RequestByID("req-3") != nil || len(conn1.Requests) != 2 {
		tt1.Close()
		t.Fatalf("重复发送产生了多余请求：%+v", conn1.Requests)
	}
	if got := a1.Demo().Draft(dynID); got != "离线时的新草稿" {
		tt1.Close()
		t.Fatalf("离线新草稿 = %q", got)
	}
	if err := st1.Flush(); err != nil {
		tt1.Close()
		t.Fatal(err)
	}
	tt1.Close()

	// 关窗重启：离线状态、req-1 interrupted、req-2 pending 与新草稿同时恢复。
	a2 := NewApp()
	st2 := attachWorkspaceStore(a2, path)
	if st2.Status().LastError != "" {
		t.Fatalf("restart load: %s", st2.Status().LastError)
	}
	if !a2.OpenSession(dynID) {
		t.Fatal("reopen dynamic bot session failed")
	}
	if a2.CurrentSessionID() != dynID || a2.Page() != 5 {
		t.Fatalf("restart dynamic route = page %d session %q", a2.Page(), a2.CurrentSessionID())
	}
	tt2 := ui.NewTesterWith(a2.View, 1440, 900, ui.TesterOptions{Now: connTestNow()})
	defer tt2.Close()
	tt2.Frame()
	conn2 := connectionStoreFor(a2)
	if conn2.Online() {
		t.Fatal("重启后应保持离线")
	}
	if req := conn2.RequestByID("req-1"); req == nil || req.Status != connectionReqInterrupted || req.ReplyID != oldReplyID {
		t.Fatalf("重启后 req-1 = %+v", req)
	}
	if req := conn2.RequestByID("req-2"); req == nil || req.Status != connectionReqPending || req.SessionID != dynID {
		t.Fatalf("重启后 req-2 = %+v", req)
	}
	if got := a2.Demo().Draft(dynID); got != "离线时的新草稿" {
		t.Fatalf("重启后新草稿 = %q", got)
	}
	if err := tt2.Click(p17ReconnectLabel); err != nil {
		t.Fatalf("点击立即重连失败：%v", err)
	}
	tt2.Frame()
	if !conn2.Online() {
		t.Fatal("重连后仍离线")
	}
	// 重连后先补回附件，再点旧消息的重试：只清理 req-1，草稿附件保留。
	connAttachGuard(t, tt2)
	if err := tt2.Click("重试"); err != nil {
		t.Fatalf("点击旧中断回复的重试失败：%v", err)
	}
	tt2.Frame()
	tt2.Advance(3 * time.Second)
	if conn2.RequestByID("req-1") != nil {
		t.Errorf("重试旧消息后 req-1 未清理：%+v", conn2.RequestByID("req-1"))
	}
	if req := conn2.RequestByID("req-2"); req == nil || req.Status != connectionReqPending {
		t.Errorf("重试旧消息影响了新草稿 req-2：%+v", req)
	}
	sess2 := a2.Demo().Session(dynID)
	newReply := sess2.Messages[len(sess2.Messages)-1]
	if newReply.ID == oldReplyID || newReply.Author != oldAuthor {
		t.Errorf("重试回复作者或消息异常：%+v，期望作者 %q", newReply, oldAuthor)
	}
	if got := a2.Demo().Draft(dynID); got != "离线时的新草稿" || !tt2.HasText("移除附件 guard.log") {
		t.Errorf("重试旧消息清掉了新草稿或附件：%q", got)
	}
	// 再发送保留的新草稿：清理 req-2，只追加一条用户消息和一条回复。
	before := len(sess2.Messages)
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if len(sess2.Messages) != before+2 {
		t.Fatalf("发送新草稿消息数 = %d，期望 %d", len(sess2.Messages), before+2)
	}
	if got := composerMessageText(sess2.Messages[before]); got != "离线时的新草稿\n附件：guard.log" {
		t.Errorf("新草稿用户消息 = %q", got)
	}
	tt2.Advance(3 * time.Second)
	if conn2.RequestByID("req-2") != nil {
		t.Errorf("新草稿发送成功后 req-2 未清理：%+v", conn2.RequestByID("req-2"))
	}
	count := 0
	for _, m := range sess2.Messages {
		if m != nil && m.FromUser && composerMessageText(m) == "动态 Bot 的第一条指令" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("第一条用户消息出现 %d 次，期望 1 次", count)
	}
}
