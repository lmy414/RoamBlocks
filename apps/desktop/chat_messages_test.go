package main

// #144 共享消息内容渲染与消息操作的自测。

import (
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func chatTestMessagesView(a *App, page int, light bool, msgs []*Message) func() {
	return func() {
		p := palette(light)
		ui.Current().SetTheme(kitTheme(light))
		conv := composerConvFor(a, page)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card), s.Padding(20, 28), s.Gap(12),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14))).Children(func() {
					for _, m := range msgs {
						chatMessageItem(a, conv, light, m, false)
					}
				})
			})
			composer(a, "发消息，@ 或 /")
		})
	}
}

func openChatMessages(t *testing.T, a *App, page int, light bool, msgs []*Message) *ui.Tester {
	t.Helper()
	a.GoTo(page)
	tt := ui.NewTesterWith(chatTestMessagesView(a, page, light, msgs), 1440, 900,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	return tt
}

func chatTestNarrowView(a *App, light bool, msgs []*Message, focusedID string) func() {
	return func() {
		p := palette(light)
		ui.Current().SetTheme(kitTheme(light))
		conv := composerConvFor(a, 1)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card), s.Padding(12), s.Gap(12),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(12))).Children(func() {
				for _, m := range msgs {
					chatMessageItem(a, conv, light, m, m.ID == focusedID)
				}
			})
			composer(a, "发消息，@ 或 /")
		})
	}
}

func chatCountExactText(tt *ui.Tester, want string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == want {
			n++
		}
	}
	return n
}

// chatClickLastAction 点击指定名称的最后一个按钮，用于多条消息都有「复制」时
// 定位到最新的回复操作，Tester 剪贴板为内存实现，不接触真实系统剪贴板。
func chatClickLastAction(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var last ui.AccessInfo
	found := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == label {
			last = info
			found = true
		}
	}
	if !found || last.Bounds.W <= 0 || last.Bounds.H <= 0 {
		t.Fatalf("找不到可点击的 %q 按钮：%q", label, tt.Texts())
	}
	tt.ClickAt(last.Bounds.Center())
}

func chatAppendUser(d *Demo, sessionID, text string) *Message {
	msg := &Message{Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚", Blocks: []Block{prose(text)}}
	d.AppendMessage(sessionID, msg)
	s := d.Session(sessionID)
	return s.Messages[len(s.Messages)-1]
}

// TestChatMessageRichContentRendering 核对共享消息列表能显示 Markdown、
// 代码（可复制）、表格、引用与合成附件，文本保持可选并可读取。
func TestChatMessageRichContentRendering(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	md := "# 本地标题\n\n" +
		"段落含 **加粗** 与 `inline`。\n\n" +
		"> 这是一条引用说明。\n\n" +
		"| 列名 | 值 |\n| --- | --- |\n| 甲 | 42 |\n\n" +
		"```go\nfunc localDemo() string {\n\treturn \"仅本机演示\"\n}\n```\n"
	msg := &Message{
		ID:          "rich-1",
		Origin:      OriginMock,
		Author:      "Mio",
		Time:        "刚刚",
		Blocks:      []Block{prose(md)},
		Attachments: []MessageAttachment{{Name: "guard.log", Meta: "18 KB"}},
	}
	d.AppendMessage(SessionMioMain, msg)
	tt := openChatMessages(t, a, 1, true, []*Message{msg})

	for _, want := range []string{"本地标题", "加粗", "引用说明", "列名", "42", "仅本机演示", "guard.log", "18 KB", "复制代码", "复制", "重新生成", "重试"} {
		if !tt.HasText(want) {
			t.Errorf("共享消息渲染缺少 %q；当前文字：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("复制代码"); err != nil {
		t.Fatalf("点击复制代码失败：%v", err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "func localDemo() string") || !strings.Contains(got, "仅本机演示") {
		t.Errorf("代码复制内容 = %q", got)
	}
	// 文本可选择：正文节点由 markdown 视图绘制，可直接选中。
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("点击消息复制失败：%v", err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "本地标题") || !strings.Contains(got, "guard.log") {
		t.Errorf("消息复制内容 = %q", got)
	}
}

// TestChatMessageAttachmentsLegacyAndStructured 核对旧正文附件行与结构化
// 附件都能解析，正文不重复显示附件行。
func TestChatMessageAttachmentsLegacyAndStructured(t *testing.T) {
	m := &Message{Blocks: []Block{prose("看下这两份文件\n附件：sidebar.diff、guard.log")}}
	atts := chatMessageAttachments(m)
	if len(atts) != 2 || atts[0].Name != "sidebar.diff" || atts[1].Name != "guard.log" {
		t.Fatalf("附件解析 = %+v", atts)
	}
	if atts[1].Meta != "18 KB" || atts[0].Meta != "6 KB" {
		t.Errorf("附件大小说明 = %+v", atts)
	}
	text := chatMessageDisplayMarkdown(m)
	if text != "看下这两份文件" {
		t.Errorf("去掉附件行后的正文 = %q", text)
	}
	if got := chatMessageCopyText(m); !strings.Contains(got, "附件：sidebar.diff、guard.log") {
		t.Errorf("复制文本 = %q", got)
	}
	m2 := &Message{
		Blocks:      []Block{prose("结构化附件"), {Kind: BlockAttachment, Text: "截图 · 1440×900.png", Meta: "412 KB"}},
		Attachments: []MessageAttachment{{Name: "guard.log", Meta: "18 KB"}},
	}
	atts2 := chatMessageAttachments(m2)
	if len(atts2) != 2 || atts2[0].Name != "guard.log" || atts2[1].Name != "截图 · 1440×900.png" {
		t.Errorf("结构化附件 = %+v", atts2)
	}
}

// TestChatMessageLongOutputExpandAndCollapse 核对长输出折叠、剩余行数文案、
// 展开与再次收起。
func TestChatMessageLongOutputExpandAndCollapse(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	var sb strings.Builder
	sb.WriteString("本地模拟长输出：\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&sb, "第 %02d 行内容\n", i)
	}
	msg := &Message{ID: "long-1", Origin: OriginMock, Author: "Mio", Time: "刚刚", Blocks: []Block{prose(sb.String())}}
	d.AppendMessage(SessionMioMain, msg)
	tt := openChatMessages(t, a, 1, false, []*Message{msg})
	if tt.HasText("第 30 行内容") {
		t.Fatalf("折叠前不应显示超长内容：%q", tt.Texts())
	}
	if !tt.HasText("展开全部输出（剩余 7 行）") {
		t.Fatalf("缺少长输出展开按钮：%q", tt.Texts())
	}
	if err := tt.Click("展开全部输出（剩余 7 行）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("收起输出") {
		t.Errorf("展开后缺少收起按钮：%q", tt.Texts())
	}
	if !tt.HasText("第 30 行内容") {
		t.Errorf("展开后未显示完整内容：%q", tt.Texts())
	}
	if err := tt.Click("收起输出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("展开全部输出（剩余 7 行）") {
		t.Errorf("再次收起后按钮未恢复：%q", tt.Texts())
	}
}

// TestChatMessageEditAndResend 走用户路径：点击编辑重发、在行内输入
// （含中文组词）、保存并重发，改写站长消息并追加新场景回复，保留后续轮次；
// 离线拒绝并保留原文，恢复后可再次重发。
func TestChatMessageEditAndResend(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	seed := len(d.Session(SessionMioMain).Messages)
	user := chatAppendUser(d, SessionMioMain, "第一版问题")
	oldReply := d.AppendMockReply(SessionMioMain, "旧模拟回复")
	tt := openChatMessages(t, a, 1, true, []*Message{user, oldReply})

	if err := tt.Click("编辑重发"); err != nil {
		t.Fatalf("点击编辑重发失败：%v", err)
	}
	if info, ok := tt.AccessByRole(ui.RoleTextField, "编辑消息"); !ok || info.Value != "第一版问题" {
		t.Fatalf("编辑框 = %+v %v", info, ok)
	}
	// 中文组词期间不会误触发重发。
	tt.Focus("编辑消息")
	tt.Compose("ni", 2)
	tt.Frame()
	if sess := d.Session(SessionMioMain); len(sess.Messages) != seed+2 || sess.Messages[seed+1].ID != oldReply.ID {
		t.Fatalf("组词期间不应改动消息：%+v", sess.Messages)
	}
	tt.Type(" 修改版")
	// 离线时拒绝重发并保留编辑框内容。
	composerSetOffline(a, true)
	tt.Frame()
	if err := tt.Click("保存并重发"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := composerMessageText(d.Session(SessionMioMain).Messages[seed]); got != "第一版问题" {
		t.Errorf("离线时消息被改写：%q", got)
	}
	if !tt.HasText("当前离线、正在生成或模型已停用，暂时无法重发") {
		t.Errorf("离线提示未显示：%q", tt.Texts())
	}
	composerSetOffline(a, false)
	tt.Frame()
	if err := tt.Click("保存并重发"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) != seed+3 {
		t.Fatalf("保存并重发后消息数 = %d，期望 %d（改写消息 + 保留旧回复 + 新回复）", len(sess.Messages), seed+3)
	}
	if got := chatMessageDisplayMarkdown(sess.Messages[seed]); !strings.Contains(got, "修改版") {
		t.Errorf("改写后的消息 = %q", got)
	}
	if sess.Messages[seed+1].ID != oldReply.ID || composerMessageText(sess.Messages[seed+1]) != "旧模拟回复" {
		t.Errorf("后续旧回复被改动：%+v", sess.Messages[seed+1])
	}
	newReply := sess.Messages[seed+2]
	if newReply.ID == oldReply.ID || !newReply.Streaming {
		t.Fatalf("新回复 = %+v", newReply)
	}
	tt.Advance(4 * time.Second)
	if newReply.Streaming || sess.Running {
		t.Errorf("新回复未完成：streaming=%v running=%v", newReply.Streaming, sess.Running)
	}
	if got := composerMessageText(newReply); !strings.Contains(got, "本地模拟回复") || !strings.Contains(got, "任务 #12") {
		t.Errorf("新回复正文 = %q", got)
	}
}

// TestChatMessageRegenerateStop 核对重新生成在保留位置重新流式输出，停止后
// 不再追加旧文本；同时核对断线时保留原回复。
func TestChatMessageRegenerateStop(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	seed := len(d.Session(SessionMioMain).Messages)
	user := chatAppendUser(d, SessionMioMain, "请给出本地示例")
	reply := d.AppendMockReply(SessionMioMain, "旧回复内容")
	tt := openChatMessages(t, a, 1, true, []*Message{user, reply})

	// 断线时重新生成被拒绝且原文不变。
	composerSetOffline(a, true)
	tt.Frame()
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if composerMessageText(reply) != "旧回复内容" || reply.Streaming {
		t.Errorf("离线重新生成改变了回复：%+v", reply)
	}
	composerSetOffline(a, false)
	tt.Frame()
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sess := d.Session(SessionMioMain)
	if !reply.Streaming || !sess.Running || len(sess.Messages) != seed+2 {
		t.Fatalf("重新生成状态 = %+v running=%v", reply, sess.Running)
	}
	tt.Advance(80 * time.Millisecond)
	part := composerMessageText(reply)
	if part == "" || part == "旧回复内容" {
		t.Fatalf("重新生成未流式输出新内容：%q", part)
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !reply.Stopped || reply.Streaming || sess.Running {
		t.Errorf("停止后状态 = %+v running=%v", reply, sess.Running)
	}
	stopped := composerMessageText(reply)
	if stopped != part {
		t.Errorf("停止改变了已输出内容：%q → %q", part, stopped)
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(reply); got != stopped {
		t.Errorf("停止后旧计时器仍追加：%q", got)
	}
	if !tt.HasText("已停止生成") {
		t.Errorf("缺少已停止生成状态：%q", tt.Texts())
	}
}

// TestChatRewriteUserMessageKeepsAttachmentsAndLaterTurns 核对编辑重发改写
// 站长消息时保留合成附件、保留后续全部轮次与来源记录，正在生成时拒绝改写。
func TestChatRewriteUserMessageKeepsAttachmentsAndLaterTurns(t *testing.T) {
	d := newDemo()
	seed := len(d.Session(SessionMioMain).Messages)
	user := chatAppendUser(d, SessionMioMain, "看下附件\n附件：guard.log")
	tail1 := d.AppendMockReply(SessionMioMain, "回复一")
	tail2 := chatAppendUser(d, SessionMioMain, "继续问")
	tail3 := d.AppendMockReply(SessionMioMain, "回复二")
	userID := user.ID
	if !d.RewriteUserMessage(SessionMioMain, userID, "改写后的问题") {
		t.Fatal("RewriteUserMessage 应成功")
	}
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) != seed+4 {
		t.Fatalf("编辑后消息数 = %d，期望保留全部 %d 条", len(sess.Messages), seed+4)
	}
	if sess.Messages[seed].ID != userID {
		t.Fatalf("消息顺序被改变：%+v", sess.Messages[seed])
	}
	for i, want := range []struct {
		id, text string
	}{{tail1.ID, "回复一"}, {tail2.ID, "继续问"}, {tail3.ID, "回复二"}} {
		m := sess.Messages[seed+1+i]
		if m.ID != want.id || composerMessageText(m) != want.text {
			t.Errorf("后续第 %d 条被改动：%+v", i+1, m)
		}
	}
	m := sess.Messages[seed]
	if got := composerMessageText(m); got != "改写后的问题" {
		t.Errorf("改写后的正文 = %q", got)
	}
	if atts := chatMessageAttachments(m); len(atts) != 1 || atts[0].Name != "guard.log" {
		t.Errorf("编辑后附件未保留：%+v", atts)
	}
	// 正在生成时拒绝改写。
	sess.Running = true
	if d.RewriteUserMessage(SessionMioMain, userID, "再次改写") {
		t.Error("正在生成的会话不应允许改写消息")
	}
	if got := composerMessageText(m); got != "改写后的问题" {
		t.Errorf("被拒绝后正文被改变：%q", got)
	}
	sess.Running = false
	// 业务消息拒绝改写。
	user.Kind = MessageKindDelegateSource
	if d.RewriteUserMessage(SessionMioMain, userID, "再改写") {
		t.Error("业务来源消息不应允许改写")
	}
}

// TestChatMessageOperationsProtectBusinessMessages 核对交办来源与回报、计划
// 结果、通知和记忆来源消息受到保护，既不渲染也不能编辑、重新生成或重试覆盖，
// 旧存档没有 Kind 时仍能按来源记录识别。
func TestChatMessageOperationsProtectBusinessMessages(t *testing.T) {
	a := NewApp()
	a.GoTo(1)
	d := a.Demo()
	ordinary := chatAppendUser(d, SessionMioMain, "普通问题")
	d.AppendMockReply(SessionMioMain, "普通回复")

	s := delegateSceneFor(a)
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Text: "交办：保护业务记录", RequestKey: "protect-1",
	})
	if err != nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	sess := d.Session(SessionMioMain)
	source, _ := chatFindMessage(sess, res.Binding.SourceMessageID)
	if source == nil || source.Kind != MessageKindDelegateSource || !chatMessageProtected(a, SessionMioMain, source) {
		t.Fatalf("交办来源未标记保护：%+v", source)
	}
	reports := s.ReportsForTask(res.Task.ID)
	if len(reports) == 0 {
		t.Fatal("交办未产生回报")
	}
	reportMsgID := reports[0].MessageIDs[SessionMioMain]
	reportMsg, _ := chatFindMessage(sess, reportMsgID)
	if reportMsg == nil || reportMsg.Kind != MessageKindDelegateReport || !chatMessageProtected(a, SessionMioMain, reportMsg) {
		t.Fatalf("交办回报未标记保护：%+v", reportMsg)
	}

	// 旧存档没有 Kind 时，仍按绑定与回报里的消息编号保护。
	source.Kind = ""
	reportMsg.Kind = ""
	if !chatMessageProtected(a, SessionMioMain, source) || !chatMessageProtected(a, SessionMioMain, reportMsg) {
		t.Fatal("旧来源记录未按绑定与回报消息编号保护")
	}
	source.Kind = MessageKindDelegateSource
	reportMsg.Kind = MessageKindDelegateReport

	conv := composerConvFor(a, 1)
	countBefore := len(sess.Messages)
	reportText := composerMessageText(reportMsg)
	if composerEditAndResend(a, conv, source.ID, "改写交办来源") {
		t.Error("不应允许编辑交办来源")
	}
	if composerEditAndResend(a, conv, reportMsg.ID, "改写交办回报") {
		t.Error("不应允许编辑交办回报")
	}
	if composerRegenerateMessage(a, conv, reportMsg) {
		t.Error("不应允许重新生成交办回报")
	}
	composerRetryMessage(a, conv, reportMsg)
	if len(sess.Messages) != countBefore || composerMessageText(reportMsg) != reportText || reportMsg.Streaming {
		t.Errorf("业务回报被操作改动：count %d → %d，text %q", countBefore, len(sess.Messages), composerMessageText(reportMsg))
	}

	// 计划结果与通知消息。
	scheduleMsg := &Message{ID: "sched-msg-1", Origin: OriginMock, Author: "Mio", Time: "刚刚", Blocks: []Block{prose("定时计划模拟执行成功")}, Kind: MessageKindScheduleResult}
	if !d.AppendMessage(SessionMioMain, scheduleMsg) {
		t.Fatal("追加计划结果失败")
	}
	noticeMsg := &Message{ID: "notice-msg-1", Origin: OriginMock, Author: "Mio", Time: "刚刚", Blocks: []Block{prose("任务结果通知")}, Kind: MessageKindNotice}
	if !d.AppendMessage(SessionMioMain, noticeMsg) {
		t.Fatal("追加通知失败")
	}
	if kind, _ := chatMessageProtection(a, SessionMioMain, scheduleMsg); kind != MessageKindScheduleResult {
		t.Errorf("计划结果保护类型 = %q", kind)
	}
	if kind, _ := chatMessageProtection(a, SessionMioMain, noticeMsg); kind != MessageKindNotice {
		t.Errorf("通知保护类型 = %q", kind)
	}
	if composerRegenerateMessage(a, conv, scheduleMsg) || composerRegenerateMessage(a, conv, noticeMsg) {
		t.Error("计划结果和通知不应允许重新生成")
	}
	composerRetryMessage(a, conv, scheduleMsg)
	if scheduleMsg.Streaming || composerMessageText(scheduleMsg) != "定时计划模拟执行成功" {
		t.Error("计划结果被重试改动")
	}

	// 记忆来源即使没有 Kind，也按来源记录保护。
	store := memoryStoreFor(a)
	cand := store.AddCandidate(MemoryCandidate{
		Title: "普通问题来源", Detail: "来自普通问题", Scope: MemoryScopePersonal,
		Source: "站长 · Mio 主对话", SourceSessionID: SessionMioMain, SourceMessageID: ordinary.ID,
	})
	if !chatMessageProtected(a, SessionMioMain, ordinary) {
		t.Errorf("记忆候选来源未受保护：%+v", cand)
	}
	if composerEditAndResend(a, conv, ordinary.ID, "改写记忆来源") {
		t.Error("不应允许编辑记忆来源消息")
	}

	// 界面只保留复制，不显示编辑重发、重试或重新生成。
	reportMsg.Kind = "" // 使用来源记录识别也能保护
	tt := openChatMessages(t, a, 1, true, []*Message{reportMsg})
	if !tt.HasExactText("交办回报") || !tt.HasText("复制") {
		t.Errorf("业务回报缺少保护标识或复制：%q", tt.Texts())
	}
	for _, forbidden := range []string{"重新生成", "重试", "编辑重发"} {
		if tt.HasText(forbidden) {
			t.Errorf("业务回报不应显示 %q：%q", forbidden, tt.Texts())
		}
	}
}

// TestChatStreamWritesExplicitNonLastTarget 核对流式追加、结束与停止按明确的
// 目标消息编号执行，非末条消息不会误写到最后一条或连带停止其他消息。
func TestChatStreamWritesExplicitNonLastTarget(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	chatAppendUser(d, SessionMioMain, "非末条目标")
	first := d.AppendMockReply(SessionMioMain, "第一条")
	later := d.AppendMockReply(SessionMioMain, "第二条")
	first.Streaming = true
	later.Streaming = true
	d.Session(SessionMioMain).Running = true

	if !d.AppendMockReplyChunkFor(SessionMioMain, first.ID, "追加到第一条") {
		t.Fatal("向指定非末条写入失败")
	}
	if got := composerMessageText(first); got != "第一条追加到第一条" {
		t.Errorf("目标消息 = %q", got)
	}
	if got := composerMessageText(later); got != "第二条" {
		t.Errorf("后续消息被误写：%q", got)
	}
	if !d.FinishMockReplyFor(SessionMioMain, first.ID) {
		t.Fatal("结束指定消息失败")
	}
	if first.Streaming || !later.Streaming {
		t.Errorf("结束状态异常：first=%v later=%v", first.Streaming, later.Streaming)
	}

	// 非末条重新流式写入只覆盖目标主体，即使后面的消息仍在流式也不受影响。
	conv := composerConvFor(a, 1)
	conv.ctx = nil
	first.Blocks = []Block{prose("")}
	first.Streaming = true
	first.Stopped = false
	later.Streaming = true
	d.Session(SessionMioMain).Running = true
	conv.startStreamFor(a, "目标重新输出", "", first.ID)
	if got := composerMessageText(first); got != "目标重新输出" {
		t.Errorf("明确目标的流式结果 = %q", got)
	}
	if got := composerMessageText(later); got != "第二条" {
		t.Errorf("后续消息被流式误写：%q", got)
	}
	if first.Streaming || !later.Streaming {
		t.Errorf("结束后流式状态异常：first=%v later=%v", first.Streaming, later.Streaming)
	}

	// 停止指定非末条消息不影响其他流式消息。
	first.Streaming = true
	later.Streaming = true
	d.Session(SessionMioMain).Running = true
	if !d.StopGenerationFor(SessionMioMain, first.ID) {
		t.Fatal("停止指定消息失败")
	}
	if !first.Stopped || first.Streaming || !later.Streaming || later.Stopped {
		t.Errorf("停止目标不精确：first=%+v later=%+v", first, later)
	}
}

// TestChatRegenerateKeepsConfirmedMemoryCitation 核对重新生成沿用已确认记忆
// 引用，未确认候选不参与引用。
func TestChatRegenerateKeepsConfirmedMemoryCitation(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	store := memoryStoreFor(a)
	cand := store.AddCandidate(MemoryCandidate{
		Title: "资料代号为蓝杉三角", Detail: "资料代号为蓝杉三角仅用于本地演示",
		Scope: MemoryScopePersonal, Source: "站长 · Mio 主对话",
		SourceSessionID: SessionMioMain, SourceMessageID: "msg-src-1",
	})
	p13ConfirmCandidate(p13StateFor(a), cand.ID)
	user := chatAppendUser(d, SessionMioMain, "资料代号为蓝杉三角是什么")
	reply := d.AppendMockReply(SessionMioMain, "旧回复")
	tt := openChatMessages(t, a, 1, true, []*Message{user, reply})
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(4 * time.Second)
	if reply.Streaming || d.Session(SessionMioMain).Running {
		t.Fatalf("重新生成未完成：%+v", reply)
	}
	if len(reply.Citations) != 1 || reply.Citations[0].MemoryID != cand.MemoryID {
		t.Fatalf("重新生成引用 = %+v", reply.Citations)
	}
	if text := composerMessageText(reply); !strings.Contains(text, "《资料代号为蓝杉三角》v1") || !strings.Contains(text, "未确认的候选记忆不参与引用") {
		t.Errorf("重新生成回复文案 = %q", text)
	}
}

// TestChatBackToLatestPerSession 核对长列表滚动离开底部时出现「回到最新」，
// 点击后回到底部并隐藏，且不同会话滚动状态互相独立。
func TestChatBackToLatestPerSession(t *testing.T) {
	a := NewApp()
	a.GoTo(1)
	view := func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical))).Children(func() {
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(240), s.NoShrink(true))).
				TrackScroll(chatScrollStateFor(a, SessionMioMain)).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8))).Children(func() {
					for i := 0; i < 40; i++ {
						ui.Text("会话一消息行").Style(s.Of(s.Height(28), s.NoShrink(true)))
					}
				})
			})
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(120), s.NoShrink(true))).
				TrackScroll(chatScrollStateFor(a, SessionBotMain)).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8))).Children(func() {
					for i := 0; i < 10; i++ {
						ui.Text("会话二消息行").Style(s.Of(s.Height(28), s.NoShrink(true)))
					}
				})
			})
			chatBackToLatestButton(a, false, SessionMioMain)
		})
	}
	tt := ui.NewTesterWith(view, 900, 600, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	defer tt.Close()
	tt.Frame()
	st1 := chatScrollStateFor(a, SessionMioMain)
	st2 := chatScrollStateFor(a, SessionBotMain)
	if st1 == st2 {
		t.Fatal("不同会话不应共享滚动状态")
	}
	// 初始在顶部且内容超出，按钮应显示。
	if !tt.HasText("回到最新") {
		t.Fatalf("顶部时缺少回到最新按钮：%q", tt.Texts())
	}
	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := st1.Y(); got < st1.MaxY()-chatLatestThreshold {
		t.Errorf("点击回到最新后滚动位置 %.1f 未到底部 %.1f", got, st1.MaxY())
	}
	if tt.HasText("回到最新") {
		t.Errorf("到底部后按钮仍显示：%q", tt.Texts())
	}
	if st2.Y() != 0 {
		t.Errorf("会话二滚动被会话一带动：%.1f", st2.Y())
	}
	// 向上滚动会话一，按钮重新出现。
	tt.Scroll(ui.Point{X: 450, Y: 100}, 0, -400)
	tt.Frame()
	if st1.Y() >= st1.MaxY()-chatLatestThreshold {
		t.Fatalf("向上滚动未生效：y=%.1f max=%.1f", st1.Y(), st1.MaxY())
	}
	if !tt.HasText("回到最新") {
		t.Errorf("滚动离开底部后按钮未出现：%q", tt.Texts())
	}
}

// TestChatMemorySourceJumpSingleBadge 核对站长消息与回复消息两类来源定位在
// 高亮时各行只有一枚同名「记忆来源」徽标。
func TestChatMemorySourceJumpSingleBadge(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pick   func(user, reply *Message) *Message
		source string
	}{
		{"user", func(user, reply *Message) *Message { return user }, "站长 · Mio 主对话"},
		{"reply", func(user, reply *Message) *Message { return reply }, "Mio 主对话"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp()
			a.startAt(1)
			tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
			defer tt.Close()
			tt.Frame()
			d := a.Demo()
			user := chatAppendUser(d, SessionMioMain, "本地站长原句来源定位")
			reply := d.AppendMockReply(SessionMioMain, "本地回复来源定位内容")
			d.Touch()
			tt.Frame()
			source := tc.pick(user, reply)
			store := memoryStoreFor(a)
			cand := store.AddCandidate(MemoryCandidate{
				Title: "来源定位", Detail: "来源定位", Scope: MemoryScopePersonal,
				Source: tc.source, SourceSessionID: SessionMioMain, SourceMessageID: source.ID,
			})
			p13ConfirmCandidate(p13StateFor(a), cand.ID)
			ref, ok := store.Cite(cand.MemoryID, 0)
			if !ok {
				t.Fatal("来源引用生成失败")
			}
			if !OpenMemoryCitationSource(a, ref) {
				t.Fatal("来源跳转失败")
			}
			tt.Frame()
			tt.Frame()
			if got := memoryFocusSignal(a).Peek(); got != source.ID {
				t.Fatalf("来源高亮 = %q，期望 %q", got, source.ID)
			}
			if got := chatCountExactText(tt, "记忆来源"); got != 1 {
				t.Errorf("来源定位应只有 1 枚「记忆来源」徽标，实际 %d：%q", got, tt.Texts())
			}
		})
	}
}

// TestChatSharedUserMessageCopyAndBusinessProtection 核对共享站长消息保留复制，
// 普通站长消息的复制包含正文与合成附件，业务来源站长消息可复制但不可编辑。
func TestChatSharedUserMessageCopyAndBusinessProtection(t *testing.T) {
	a := NewApp()

	ordinary := &Message{
		ID: "u-copy-ordinary", Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚",
		Blocks:      []Block{prose("共享站长正文\n第二行")},
		Attachments: []MessageAttachment{{Name: "guard.log", Meta: "18 KB"}},
	}
	t.Run("ordinary", func(t *testing.T) {
		tt := openChatMessages(t, a, 1, true, []*Message{ordinary})
		if !tt.HasText("编辑重发") {
			t.Fatalf("普通站长消息应保留编辑重发：%q", tt.Texts())
		}
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("点击站长消息复制失败：%v", err)
		}
		want := "共享站长正文\n第二行\n附件：guard.log"
		if got := tt.Clipboard(); got != want {
			t.Errorf("普通站长消息复制 = %q，期望 %q", got, want)
		}
	})

	for _, tc := range []struct {
		name  string
		kind  string
		text  string
		label string
	}{
		{"delegate-source", MessageKindDelegateSource, "交办：核对本地复制内容", "交办来源"},
		{"memory-source", MessageKindMemorySource, "记忆来源原句复制", "记忆来源"},
		{"schedule-source", MessageKindScheduleResult, "计划来源复制", "计划结果"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := &Message{
				ID: "u-copy-" + tc.name, Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚",
				Blocks: []Block{prose(tc.text)}, Kind: tc.kind,
			}
			tt := openChatMessages(t, a, 1, true, []*Message{msg})
			if !tt.HasText("复制") || !tt.HasText(tc.label) {
				t.Fatalf("业务来源站长消息缺少复制或来源标签：%q", tt.Texts())
			}
			if tt.HasText("编辑重发") || tt.HasText("重试") || tt.HasText("重新生成") {
				t.Errorf("业务来源站长消息不应出现编辑重试重新生成：%q", tt.Texts())
			}
			if err := tt.Click("复制"); err != nil {
				t.Fatalf("点击业务来源站长消息复制失败：%v", err)
			}
			if got := tt.Clipboard(); got != tc.text {
				t.Errorf("业务来源站长消息复制 = %q，期望 %q", got, tc.text)
			}
			if msg.Kind != tc.kind || composerMessageText(msg) != tc.text {
				t.Errorf("复制改动了业务来源消息：%+v", msg)
			}
			if composerEditAndResend(a, composerConvFor(a, 1), msg.ID, "不应改写") {
				t.Error("业务来源站长消息仍应禁止编辑重发")
			}
			if composerRegenerateMessage(a, composerConvFor(a, 1), msg) {
				t.Error("业务来源站长消息仍应禁止重新生成")
			}
		})
	}
}

// TestChatSharedMessageNarrowBadgeAndCopy 在 390×796 窄窗下分别渲染两类来源
// 消息：同名徽标仅一枚，复制按钮可见可点，业务来源站长消息不出现编辑。
func TestChatSharedMessageNarrowBadgeAndCopy(t *testing.T) {
	cases := []struct {
		name    string
		msg     *Message
		focused bool
		label   string
		copy    string
	}{
		{
			name: "user-source",
			msg: &Message{
				ID: "narrow-user", Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚",
				Blocks: []Block{prose("窄窗站长来源原句")}, Kind: MessageKindMemorySource,
			},
			focused: true, label: "记忆来源", copy: "窄窗站长来源原句",
		},
		{
			name: "reply-source",
			msg: &Message{
				ID: "narrow-reply", Origin: OriginMock, Author: "Mio", Time: "刚刚",
				Blocks: []Block{prose("窄窗回复来源内容")}, Kind: MessageKindMemorySource,
			},
			focused: true, label: "记忆来源", copy: "窄窗回复来源内容",
		},
		{
			name: "delegate-user",
			msg: &Message{
				ID: "narrow-delegate", Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚",
				Blocks: []Block{prose("窄窗交办来源内容")}, Kind: MessageKindDelegateSource,
			},
			focused: false, label: "交办来源", copy: "窄窗交办来源内容",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp()
			a.GoTo(1)
			tt := ui.NewTesterWith(chatTestNarrowView(a, true, []*Message{tc.msg}, tc.msg.ID), 390, 796,
				ui.TesterOptions{Now: chatIntegrationNow()})
			defer tt.Close()
			tt.Frame()
			if got := chatCountExactText(tt, tc.label); got != 1 {
				t.Errorf("窄窗 %s 徽标 %q 数量 = %d，期望 1：%q", tc.name, tc.label, got, tt.Texts())
			}
			if tc.focused && tc.label == "记忆来源" {
				// 焦点高亮与业务标签同名时仍只算一枚。
				if got := chatCountExactText(tt, "记忆来源"); got != 1 {
					t.Errorf("窄窗焦点来源徽标 = %d，期望 1：%q", got, tt.Texts())
				}
			}
			if tc.msg.FromUser && tc.msg.Kind != "" && tt.HasText("编辑重发") {
				t.Errorf("窄窗业务来源站长消息不应显示编辑重发：%q", tt.Texts())
			}
			if tt.HasText("重试") || tt.HasText("重新生成") {
				t.Errorf("窄窗业务来源消息不应显示重试或重新生成：%q", tt.Texts())
			}
			copyRect, ok := tt.Find("复制")
			if !ok {
				t.Fatalf("窄窗 %s 缺少复制按钮：%q", tc.name, tt.Texts())
			}
			if copyRect.X < 0 || copyRect.X+copyRect.W > 390.5 || copyRect.Y < 0 || copyRect.Y+copyRect.H > 796.5 || copyRect.W <= 0 || copyRect.H <= 0 {
				t.Errorf("窄窗复制按钮超出可见区域：%+v", copyRect)
			}
			if err := tt.Click("复制"); err != nil {
				t.Fatalf("窄窗 %s 点击复制失败：%v", tc.name, err)
			}
			if got := tt.Clipboard(); got != tc.copy {
				t.Errorf("窄窗 %s 复制内容 = %q，期望 %q", tc.name, got, tc.copy)
			}
		})
	}
}
