package main

// #144 页面级集成回归：共享输入器、共享消息列表、工作台会话附件、回到最新与
// 长会话用量压缩提示。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func chatIntegrationNow() time.Time {
	return time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)
}

// TestChatOperationsOnPage 走 01 页用户路径：添加合成附件并发送，回复为场景化
// Markdown，编辑重发改写消息并保留附件，重新生成可中途停止且不追加。
func TestChatOperationsOnPage(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tt.Close()
	tt.Frame()
	d := a.Demo()
	sess := d.Session(SessionMioMain)
	seed := len(sess.Messages)

	// 通过输入器添加合成附件并发送。
	if err := tt.Click("添加附件"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第一版本地问题")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if len(sess.Messages) != seed+2 {
		t.Fatalf("发送后消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	user, reply := sess.Messages[seed], sess.Messages[seed+1]
	if len(user.Attachments) != 1 || user.Attachments[0].Name != "guard.log" {
		t.Fatalf("消息附件 = %+v", user.Attachments)
	}
	if len(workspaceAttachmentsForTest(a, SessionMioMain)) != 0 {
		t.Error("发送后待发附件未清空")
	}
	if !tt.HasExactText("合成附件：guard.log") || !tt.HasText("本地模拟回复（Mio）") || !tt.HasText("任务 #12") {
		t.Errorf("发送后的消息渲染不完整：%q", tt.Texts())
	}

	// 编辑重发：改写站长消息并追加新的场景回复，保留后续旧回复。
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tt.Frame()
	tt.Frame()
	usageBeforeEdit := len(d.UsageRecordsForSession(SessionMioMain))
	if err := tt.Click("编辑重发"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("编辑消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" 修改")
	if err := tt.Click("保存并重发"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(sess.Messages) != seed+3 {
		t.Fatalf("编辑重发后消息数 = %d，期望 %d", len(sess.Messages), seed+3)
	}
	edited, kept, renewed := sess.Messages[seed], sess.Messages[seed+1], sess.Messages[seed+2]
	if got := chatMessageDisplayMarkdown(edited); got != "第一版本地问题 修改" {
		t.Errorf("编辑后的消息 = %q", got)
	}
	if len(edited.Attachments) != 1 || edited.Attachments[0].Name != "guard.log" {
		t.Errorf("编辑重发丢失附件：%+v", edited.Attachments)
	}
	if kept.ID != reply.ID || composerMessageText(kept) != composerMessageText(reply) {
		t.Errorf("编辑重发改动了旧回复：%+v", kept)
	}
	if renewed.ID == reply.ID || !renewed.Streaming {
		t.Fatalf("编辑重发未新建回复：%+v", renewed)
	}
	usageEdit := d.UsageRecordsForSession(SessionMioMain)
	if len(usageEdit) != usageBeforeEdit+1 || !strings.HasPrefix(usageEdit[len(usageEdit)-1].RequestID, "edit:") {
		t.Errorf("编辑重发用量记录 = %+v，期望新增一笔 edit:", usageEdit)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if renewed.Streaming || sess.Running {
		t.Errorf("编辑后的回复未完成：streaming=%v running=%v", renewed.Streaming, sess.Running)
	}
	if got := composerMessageText(renewed); !strings.Contains(got, "本地模拟回复") {
		t.Errorf("编辑后的回复正文 = %q", got)
	}

	// 重新生成：原位置流式输出，可以停止，停止后不再追加；每次主动重新生成计一笔用量。
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tt.Frame()
	tt.Frame()
	usageBeforeRegen := len(d.UsageRecordsForSession(SessionMioMain))
	conv := composerConvFor(a, 1)
	if !composerRegenerateMessage(a, conv, renewed) {
		t.Fatal("重新生成失败")
	}
	tt.Frame()
	if !renewed.Streaming || !sess.Running || len(sess.Messages) != seed+3 {
		t.Fatalf("重新生成状态异常：%+v running=%v", renewed, sess.Running)
	}
	if composerRegenerateMessage(a, conv, renewed) {
		t.Fatal("生成中不应再次启动重新生成")
	}
	usageRegen := d.UsageRecordsForSession(SessionMioMain)
	if len(usageRegen) != usageBeforeRegen+1 || !strings.HasPrefix(usageRegen[len(usageRegen)-1].RequestID, "regen:") {
		t.Errorf("重新生成用量记录 = %+v，期望新增一笔 regen:", usageRegen)
	}
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if renewed.Streaming || !renewed.Stopped || sess.Running {
		t.Errorf("停止后状态异常：%+v running=%v", renewed, sess.Running)
	}
	stopped := composerMessageText(renewed)
	tt.Advance(2 * time.Second)
	if got := composerMessageText(renewed); got != stopped {
		t.Errorf("停止后旧计时器追加：%q", got)
	}
	if !tt.HasText("已停止生成") || !tt.HasText("复制") || !tt.HasText("重试") || !tt.HasText("重新生成") {
		t.Errorf("停止后的操作区不完整：%q", tt.Texts())
	}
}

func workspaceAttachmentsForTest(a *App, sessionID string) []ChatAttachment {
	return sessionWorkspaceFor(a).Attachments(sessionID)
}

func chatBringIntoView(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	chat, ok := tt.AccessNamed("对话消息")
	if !ok {
		t.Fatalf("找不到对话消息滚动区：%q", tt.Texts())
	}
	center := ui.Point{X: chat.Bounds.X + chat.Bounds.W/2, Y: chat.Bounds.Y + chat.Bounds.H/2}
	var lastErr error
	for i := 0; i < 24; i++ {
		if err := tt.Click(label); err == nil {
			return
		} else {
			lastErr = err
		}
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("找不到 %q：%q", label, tt.Texts())
		}
		top := chat.Bounds.Y + 8
		dy := info.Bounds.Y - (chat.Bounds.Y + 80)
		if info.Bounds.Y >= top {
			dy = info.Bounds.Y - (chat.Bounds.Y + chat.Bounds.H - 100)
		}
		if dy > -8 && dy < 8 {
			dy = 60
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
		tt.Frame()
	}
	t.Fatalf("滚动后仍不可点击 %q：%v", label, lastErr)
}

// TestChatDelegateReportsSurviveEditAndRegenerateRestart 复现验收退回场景：
// 普通聊天→交办→两轮执行→8 条回报，尝试重新生成最后一条结案回报与编辑
// 最早的普通站长消息，再重启，核对 8 条回报的文本与消息编号全部保留。
func TestChatDelegateReportsSurviveEditAndRegenerateRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issue144-reports.json")
	a, st := wsTestAttach(t, path)
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	d := a.Demo()
	sess := d.Session(SessionMioMain)
	seed := len(sess.Messages)
	tt.Frame()

	// 1. 普通聊天问答。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("先聊一句普通问题")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if len(sess.Messages) != seed+2 {
		t.Fatalf("普通聊天后消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	ordinaryUser, ordinaryReply := sess.Messages[seed], sess.Messages[seed+1]
	ordinaryReplyText := composerMessageText(ordinaryReply)

	// 2. 交办并推进两轮，产生 8 条回报（派单、开始、提交、退回、开始、提交、待验收、结案）。
	s := delegateSceneFor(a)
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Text: "交办：本地模拟两轮回报保护", RequestKey: "issue144-eight-reports",
	})
	if err != nil || res.Task == nil || res.Binding == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("第 1 轮推进失败")
	}
	if !s.ReviewDelegatedTaskRound(taskID, 1, false, "补充第 1 轮证据") {
		t.Fatal("第 1 轮审查退回失败")
	}
	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("第 2 轮推进失败")
	}
	if !s.ReviewDelegatedTaskRound(taskID, 2, true, "第 2 轮复核通过") {
		t.Fatal("第 2 轮审查通过失败")
	}
	task := d.Task(taskID)
	if task == nil || task.Status != TaskAwaitingAcceptance {
		t.Fatalf("待验收状态 = %+v", task)
	}
	for i := range task.Criteria {
		if !d.SetCriterion(taskID, i, true) {
			t.Fatalf("勾选验收标准 %d 失败", i)
		}
	}
	if !s.AcceptDelegatedTask(taskID, "验收通过") {
		t.Fatal("验收结案失败")
	}
	reports := s.ReportsForTask(taskID)
	if len(reports) != 8 {
		kinds := make([]string, 0, len(reports))
		for _, r := range reports {
			kinds = append(kinds, r.Kind)
		}
		t.Fatalf("回报数 = %d，期望 8：%v", len(reports), kinds)
	}
	if len(sess.Messages) != 13 {
		t.Fatalf("两轮回报后 Mio 消息数 = %d，期望 13（2 条示例 + 2 条普通聊天 + 1 条交办来源 + 8 条回报）", len(sess.Messages))
	}
	type reportSnap struct {
		id, kind, text string
		messageIDs     map[string]string
	}
	snaps := make([]reportSnap, 0, len(reports))
	for _, r := range reports {
		mids := map[string]string{}
		for sid, mid := range r.MessageIDs {
			mids[sid] = mid
			msg, _ := chatFindMessage(d.Session(sid), mid)
			if msg == nil || composerMessageText(msg) != r.Text {
				t.Fatalf("回报 %s 在会话 %s 的消息 %s 文本不符", r.ID, sid, mid)
			}
			if !chatMessageProtected(a, sid, msg) {
				t.Fatalf("回报 %s 在会话 %s 的消息 %s 未受保护", r.ID, sid, mid)
			}
		}
		snaps = append(snaps, reportSnap{id: r.ID, kind: r.Kind, text: r.Text, messageIDs: mids})
	}

	assertReportsIntact := func(label string, app *App, demo *Demo, scene *DelegateScene) {
		t.Helper()
		got := scene.ReportsForTask(taskID)
		if len(got) != len(snaps) {
			t.Fatalf("%s：回报数 = %d，期望 %d", label, len(got), len(snaps))
		}
		for i, want := range snaps {
			r := got[i]
			if r.ID != want.id || r.Kind != want.kind || r.Text != want.text {
				t.Fatalf("%s：第 %d 条回报被改动：%+v", label, i, r)
			}
			for sid, mid := range want.messageIDs {
				if r.MessageIDs[sid] != mid {
					t.Fatalf("%s：回报 %s 在会话 %s 的消息编号 = %q，期望 %q", label, r.ID, sid, r.MessageIDs[sid], mid)
				}
				msg, _ := chatFindMessage(demo.Session(sid), mid)
				if msg == nil || composerMessageText(msg) != want.text {
					t.Fatalf("%s：回报 %s 在会话 %s 的消息 %s 文本丢失或被覆盖", label, r.ID, sid, mid)
				}
				if !chatMessageProtected(app, sid, msg) {
					t.Fatalf("%s：回报 %s 的消息 %s 失去保护", label, r.ID, mid)
				}
			}
		}
	}
	assertReportsIntact("操作前", a, d, s)

	// 3. 尝试重新生成最后一条结案回报：应被拒绝，消息与回报均不变。
	lastReport := reports[len(reports)-1]
	lastMsgID := lastReport.MessageIDs[SessionMioMain]
	lastMsg, _ := chatFindMessage(sess, lastMsgID)
	if lastMsg == nil {
		t.Fatalf("找不到结案回报消息 %s", lastMsgID)
	}
	conv := composerConvFor(a, 1)
	if composerRegenerateMessage(a, conv, lastMsg) {
		t.Fatal("不应允许重新生成结案回报")
	}
	if lastMsg.Streaming || composerMessageText(lastMsg) != lastReport.Text || lastMsg.ID != lastMsgID {
		t.Errorf("结案回报被重新生成覆盖：%+v", lastMsg)
	}
	if lastMsg.Kind == "" && !chatMessageProtected(a, SessionMioMain, lastMsg) {
		t.Error("结案回报失去保护标记")
	}

	// 4. 编辑最早的普通站长消息并保存：保留后续全部轮次与 8 条回报，
	//    只改写原消息并追加一条新回复，同时记一笔编辑重发用量。
	usageBeforeEdit := len(d.UsageRecordsForSession(SessionMioMain))
	chatBringIntoView(t, tt, "编辑重发")
	tt.Frame()
	if err := tt.Focus("编辑消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" 已补充")
	chatBringIntoView(t, tt, "保存并重发")
	tt.Frame()
	if len(sess.Messages) != 14 {
		t.Fatalf("编辑后消息数 = %d，期望 14（原有 13 条 + 新回复）", len(sess.Messages))
	}
	if got := chatMessageDisplayMarkdown(ordinaryUser); !strings.Contains(got, "已补充") {
		t.Errorf("最早普通消息未改写：%q", got)
	}
	if ordinaryReply.ID == "" || composerMessageText(ordinaryReply) != ordinaryReplyText {
		t.Errorf("旧普通回复被编辑重发改动：%+v", ordinaryReply)
	}
	assertReportsIntact("编辑重发后", a, d, s)
	usageEdit := d.UsageRecordsForSession(SessionMioMain)
	if len(usageEdit) != usageBeforeEdit+1 || !strings.HasPrefix(usageEdit[len(usageEdit)-1].RequestID, "edit:") {
		t.Errorf("编辑重发用量 = %+v，期望新增一笔 edit:", usageEdit)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()

	// 5. 对非末条普通回复重新生成：写入目标普通回复，不波及其他轮次与回报；
	//    每次主动重新生成记一笔用量，重复触发不重复计费。
	usageBeforeRegen := len(d.UsageRecordsForSession(SessionMioMain))
	if !composerRegenerateMessage(a, conv, ordinaryReply) {
		t.Fatal("非末条普通回复重新生成失败")
	}
	if !ordinaryReply.Streaming || !sess.Running {
		t.Fatalf("重新生成状态异常：%+v running=%v", ordinaryReply, sess.Running)
	}
	if composerRegenerateMessage(a, conv, ordinaryReply) {
		t.Fatal("生成中不应重复启动重新生成")
	}
	if lastMsg.Streaming {
		t.Fatal("非末条重新生成不应写到最后一条回报")
	}
	tt.Advance(100 * time.Millisecond)
	assertReportsIntact("非末条重新生成中途", a, d, s)
	usageRegen := d.UsageRecordsForSession(SessionMioMain)
	if len(usageRegen) != usageBeforeRegen+1 || !strings.HasPrefix(usageRegen[len(usageRegen)-1].RequestID, "regen:") {
		t.Errorf("重新生成用量 = %+v，期望新增一笔 regen:", usageRegen)
	}
	composerStop(a, conv)
	tt.Frame()
	if !ordinaryReply.Stopped || ordinaryReply.Streaming || lastMsg.Stopped || lastMsg.Streaming {
		t.Errorf("停止生成目标异常：ordinary=%+v last=%+v", ordinaryReply, lastMsg)
	}
	tt.Advance(2 * time.Second)
	assertReportsIntact("停止生成后", a, d, s)

	// 6. 保存并重启：8 条回报的消息编号与文本仍全部正确。
	if err := st.Flush(); err != nil {
		t.Fatalf("保存失败：%v", err)
	}
	tt.Close()
	a2, st2 := wsTestAttach(t, path)
	if !st2.Status().Loaded {
		t.Fatalf("重启未加载存档：%+v", st2.Status())
	}
	d2 := a2.Demo()
	s2 := delegateSceneFor(a2)
	assertReportsIntact("重启后", a2, d2, s2)
	if task2 := d2.Task(taskID); task2 == nil || task2.Status != TaskDone {
		t.Fatalf("重启后任务状态 = %+v，期望已完成", task2)
	}
	if src, _ := chatFindMessage(d2.Session(SessionMioMain), res.Binding.SourceMessageID); src == nil || !chatMessageProtected(a2, SessionMioMain, src) {
		t.Fatalf("重启后交办来源未保留保护：%+v", src)
	}
	conv2 := composerConvFor(a2, 1)
	lastMsg2, _ := chatFindMessage(d2.Session(SessionMioMain), lastMsgID)
	if lastMsg2 == nil || composerRegenerateMessage(a2, conv2, lastMsg2) {
		t.Fatal("重启后仍不应允许重新生成结案回报")
	}
	if composerEditAndResend(a2, conv2, res.Binding.SourceMessageID, "改写来源") {
		t.Fatal("重启后仍不应允许编辑交办来源")
	}
	assertReportsIntact("重启后再次尝试操作", a2, d2, s2)

	// 7. 两次重启分别对同一非末条普通回复主动重新生成：每次各计一笔用量，
	//    请求编号跨重启稳定递增且不重复，不重复去重为同一笔。
	ordinaryReplyID := ordinaryReply.ID
	reply2, idx2 := chatFindMessage(d2.Session(SessionMioMain), ordinaryReplyID)
	if reply2 == nil || idx2 < 0 || idx2 >= len(d2.Session(SessionMioMain).Messages)-1 {
		t.Fatalf("重启后找不到非末条普通回复 %s：%+v", ordinaryReplyID, reply2)
	}
	beforeFirst := len(d2.UsageRecordsForSession(SessionMioMain))
	if !composerRegenerateMessage(a2, conv2, reply2) {
		t.Fatal("重启后第一次主动重新生成失败")
	}
	firstRecs := d2.UsageRecordsForSession(SessionMioMain)
	if len(firstRecs) != beforeFirst+1 {
		t.Fatalf("重启后第一次重新生成用量数 = %d，期望 %d", len(firstRecs), beforeFirst+1)
	}
	firstID := firstRecs[len(firstRecs)-1].RequestID
	if !strings.HasPrefix(firstID, "regen:") {
		t.Errorf("第一次重新生成请求编号 = %q", firstID)
	}
	assertReportsIntact("重启后第一次重新生成", a2, d2, s2)
	if err := st2.Flush(); err != nil {
		t.Fatalf("第二次保存失败：%v", err)
	}

	a3, st3 := wsTestAttach(t, path)
	if !st3.Status().Loaded {
		t.Fatalf("第二次重启未加载存档：%+v", st3.Status())
	}
	d3 := a3.Demo()
	s3 := delegateSceneFor(a3)
	assertReportsIntact("第二次重启后", a3, d3, s3)
	reply3, idx3 := chatFindMessage(d3.Session(SessionMioMain), ordinaryReplyID)
	if reply3 == nil || idx3 < 0 || idx3 >= len(d3.Session(SessionMioMain).Messages)-1 {
		t.Fatalf("第二次重启后找不到非末条普通回复 %s：%+v", ordinaryReplyID, reply3)
	}
	beforeSecond := len(d3.UsageRecordsForSession(SessionMioMain))
	conv3 := composerConvFor(a3, 1)
	if !composerRegenerateMessage(a3, conv3, reply3) {
		t.Fatal("第二次重启后再次主动重新生成失败")
	}
	secondRecs := d3.UsageRecordsForSession(SessionMioMain)
	if len(secondRecs) != beforeSecond+1 {
		t.Fatalf("第二次重启重新生成用量数 = %d，期望 %d", len(secondRecs), beforeSecond+1)
	}
	secondID := secondRecs[len(secondRecs)-1].RequestID
	if !strings.HasPrefix(secondID, "regen:") || secondID == firstID {
		t.Errorf("跨重启重新生成请求编号应不同：第一次 %q，第二次 %q", firstID, secondID)
	}
	if len(secondRecs) != beforeFirst+2 {
		t.Errorf("两次主动重新生成总用量 = %d，期望 %d", len(secondRecs), beforeFirst+2)
	}
	assertReportsIntact("第二次重启重新生成后", a3, d3, s3)
}

// TestChatEditRegenerateInterruptStopPreserveBusiness 核对重新生成与编辑重发
// 在 #138 断线中断与主动停止时只修改自己的目标消息，不波及业务回报，重试
// 仍使用原站长消息上下文并保留保护记录。
func TestChatEditRegenerateInterruptStopPreserveBusiness(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tt.Close()
	tt.Frame()
	d := a.Demo()
	sess := d.Session(SessionMioMain)
	seed := len(sess.Messages)
	user := chatAppendUser(d, SessionMioMain, "普通问题用于中断")
	reply := d.AppendMockReply(SessionMioMain, "普通回复初始")
	reply.ReplyTo = user.ID
	reportText := "本地模拟交办回报：任务 #22 第 2 轮结案，业务记录受保护。"
	report := &Message{
		ID: "biz-report-1", Origin: OriginMock, Author: "Mio", Time: "刚刚",
		Blocks: []Block{prose(reportText)}, Kind: MessageKindDelegateReport,
	}
	if !d.AppendMessage(SessionMioMain, report) {
		t.Fatal("追加业务回报失败")
	}
	d.Touch()
	tt.Frame()

	assertReport := func(label string) {
		t.Helper()
		if report.Streaming || report.Stopped || report.Interrupted || composerMessageText(report) != reportText || report.Kind != MessageKindDelegateReport {
			t.Fatalf("%s：业务回报被改动：%+v", label, report)
		}
	}
	conv := composerConvFor(a, 1)

	// 1. 重新生成中途断线：目标被中断并保留已输出内容，业务回报不受影响。
	if !composerRegenerateMessage(a, conv, reply) {
		t.Fatal("启动重新生成失败")
	}
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	connectionStoreFor(a).SimulateOffline()
	tt.Frame()
	if reply.Streaming || !reply.Interrupted || !reply.Stopped || sess.Running {
		t.Fatalf("重新生成断线状态异常：reply=%+v running=%v", reply, sess.Running)
	}
	assertReport("重新生成中途断线")
	partial := composerMessageText(reply)
	tt.Advance(2 * time.Second)
	if composerMessageText(reply) != partial {
		t.Errorf("重新生成断线后旧计时器仍追加：%q", composerMessageText(reply))
	}
	// 重连后重试中断的普通回复：新回复沿用原站长消息上下文，业务回报保留。
	connectionStoreFor(a).ForceOnline()
	tt.Frame()
	composerRetryMessage(a, conv, reply)
	if len(sess.Messages) != seed+4 {
		t.Fatalf("重试后消息数 = %d，期望 %d", len(sess.Messages), seed+4)
	}
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	retried := sess.Messages[len(sess.Messages)-1]
	if retried.ID == reply.ID || retried.ReplyTo != user.ID {
		t.Errorf("重试回复上下文 = %+v，期望 ReplyTo %q", retried, user.ID)
	}
	assertReport("重新生成中断重试后")

	// 2. 编辑重发中途主动停止：只停止新回复，旧轮次与业务回报保留。
	beforeEdit := len(sess.Messages)
	if !composerEditAndResend(a, conv, user.ID, "普通问题编辑后停止") {
		t.Fatal("编辑重发启动失败")
	}
	tt.Frame()
	if len(sess.Messages) != beforeEdit+1 {
		t.Fatalf("编辑重发追加消息数 = %d，期望 %d", len(sess.Messages), beforeEdit+1)
	}
	editReply := sess.Messages[len(sess.Messages)-1]
	if editReply.ReplyTo != user.ID {
		t.Errorf("编辑重发回复上下文 = %+v", editReply.ReplyTo)
	}
	tt.Advance(80 * time.Millisecond)
	composerStop(a, conv)
	tt.Frame()
	if editReply.Streaming || !editReply.Stopped || editReply.Interrupted || sess.Running {
		t.Fatalf("编辑重发停止状态异常：editReply=%+v running=%v", editReply, sess.Running)
	}
	stopped := composerMessageText(editReply)
	tt.Advance(2 * time.Second)
	if composerMessageText(editReply) != stopped {
		t.Errorf("编辑重发停止后仍追加：%q", composerMessageText(editReply))
	}
	assertReport("编辑重发主动停止后")

	// 3. 编辑重发中途断线：标记中断而不追加，重连重试保留原消息上下文。
	beforeInterrupt := len(sess.Messages)
	if !composerEditAndResend(a, conv, user.ID, "普通问题编辑后中断") {
		t.Fatal("再次编辑重发启动失败")
	}
	tt.Frame()
	editInterrupted := sess.Messages[len(sess.Messages)-1]
	tt.Advance(80 * time.Millisecond)
	connectionStoreFor(a).SimulateOffline()
	tt.Frame()
	if editInterrupted.Streaming || !editInterrupted.Stopped || !editInterrupted.Interrupted || sess.Running {
		t.Fatalf("编辑重发断线状态异常：%+v running=%v", editInterrupted, sess.Running)
	}
	if len(sess.Messages) != beforeInterrupt+1 {
		t.Errorf("编辑重发断线追加消息：%d，期望 %d", len(sess.Messages), beforeInterrupt+1)
	}
	interruptedText := composerMessageText(editInterrupted)
	tt.Advance(2 * time.Second)
	if composerMessageText(editInterrupted) != interruptedText {
		t.Errorf("编辑重发断线后旧计时器仍追加：%q", composerMessageText(editInterrupted))
	}
	assertReport("编辑重发中途断线")
	connectionStoreFor(a).ForceOnline()
	tt.Frame()
	composerRetryMessage(a, conv, editInterrupted)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	retriedEdit := sess.Messages[len(sess.Messages)-1]
	if retriedEdit.ID == editInterrupted.ID || retriedEdit.ReplyTo != user.ID {
		t.Errorf("编辑重发中断重试上下文 = %+v，期望 ReplyTo %q", retriedEdit, user.ID)
	}
	assertReport("编辑重发中断重试后")
	if got := chatMessageDisplayMarkdown(user); !strings.Contains(got, "编辑后中断") {
		t.Errorf("站长消息 = %q", got)
	}
}

// TestChatUsageCompactionOnPage 在 05 页长会话中验证用量环更新与压缩提示显示。
func TestChatUsageCompactionOnPage(t *testing.T) {
	a := NewApp()
	a.startAt(5)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("上下文用量 31%") {
		t.Fatalf("初始用量环缺失：%q", tt.Texts())
	}
	// 页 05 基线 31% = 62k，加 12200 行、每行 10 个非空字符到 184k 阈值。
	line := "一二三四五六七八九十"
	long := strings.Repeat(line+"\n", 12200)
	d := a.Demo()
	d.AppendMessage(SessionBotMain, &Message{
		ID: "long-chat-1", Origin: OriginMock, Author: "RoamBlocks 工程 Bot", Time: "刚刚",
		Blocks: []Block{prose(long)},
	})
	tt.Frame()
	tt.Frame()
	if !tt.HasText("上下文用量 24%") {
		t.Errorf("长会话用量环未更新：%q", tt.Texts())
	}
	if !tt.HasExactText("上下文已压缩 · 184k → 48k") {
		t.Errorf("长会话缺少压缩提示：%q", tt.Texts())
	}
	if !tt.HasText("展开全部输出（剩余") {
		t.Errorf("长会话消息缺少长输出折叠：%q", tt.Texts())
	}
}

// TestChatBackToLatestOnPage 在 01 页长对话里验证滚动后出现「回到最新」，点击后
// 回到底部并隐藏。
func TestChatBackToLatestOnPage(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tt.Close()
	d := a.Demo()
	for i := 0; i < 16; i++ {
		d.AppendMockReply(SessionMioMain, "本地模拟短回复行")
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("回到最新") {
		t.Fatalf("长对话顶部未出现回到最新：%q", tt.Texts())
	}
	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("回到最新") {
		t.Errorf("回到底部后按钮仍显示：%q", tt.Texts())
	}
	st := sessionWorkspaceFor(a).chatScrollState(SessionMioMain)
	if st.MaxY() > 0 && st.Y() < st.MaxY()-chatLatestThreshold {
		t.Errorf("未滚动到底部：y=%.1f max=%.1f", st.Y(), st.MaxY())
	}
	// 会话二（bot-main）滚动状态不受影响。
	other := sessionWorkspaceFor(a).chatScrollState(SessionBotMain)
	if other == st {
		t.Fatal("不同会话不应共用滚动状态")
	}
	if other.Y() != 0 {
		t.Errorf("其他会话滚动被带动：%.1f", other.Y())
	}
}

// TestChatCapture144 只在设置 MIO_CAPTURE_144 时运行：整窗渲染 01 页的普通
// 聊天消息操作、Markdown/代码/表格/引用、合成附件与受保护的交办回报。
func TestChatCapture144(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_144")
	if out == "" {
		t.Skip("set MIO_CAPTURE_144=<path.png> to write the issue 144 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	d.AppendMessage(SessionMioMain, &Message{
		ID: "cap-user", Origin: OriginUser, FromUser: true, Author: "站长", Time: "19:04",
		Blocks:      []Block{prose("请用表格汇总当前状态，并给出本地代码示例")},
		Attachments: []MessageAttachment{{Name: "guard.log", Meta: "18 KB"}},
	})
	query := "请用表格汇总当前状态，并给出本地代码示例"
	replyText := chatSceneReply(d, SessionMioMain, query, []string{"guard.log"}, 1)
	d.AppendMessage(SessionMioMain, &Message{
		ID: "cap-reply", Origin: OriginMock, Author: "Mio", Time: "19:04",
		Blocks: []Block{prose(replyText)},
	})
	d.AppendMessage(SessionMioMain, &Message{
		ID: "cap-report", Origin: OriginMock, Author: "Mio", Time: "19:05",
		Blocks: []Block{prose("本地模拟交办回报：任务 #22 第 2 轮已验收结案，8 条进度回报保留在原会话与项目 Bot，不连接真实模型。")},
		Kind:   MessageKindDelegateReport,
	})
	d.Touch()
	tr := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tr.Close()
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tr.Frame()
	tr.Frame()
	for _, want := range []string{"编辑重发", "复制", "重试", "重新生成", "合成附件：guard.log", "本地模拟值", "复制代码", "交办回报"} {
		if !tr.HasText(want) && !tr.HasExactText(want) {
			t.Fatalf("截图缺少 %q：%q", want, tr.Texts())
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
