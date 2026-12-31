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
// （含中文组词）、保存并重发，旧后续回复被替换为新场景回复；离线拒绝并
// 保留原文，恢复后可再次重发。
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
	if len(sess.Messages) != seed+2 {
		t.Fatalf("保存并重发后消息数 = %d，期望 %d（改写消息 + 新回复）", len(sess.Messages), seed+2)
	}
	if got := chatMessageDisplayMarkdown(sess.Messages[seed]); !strings.Contains(got, "修改版") {
		t.Errorf("改写后的消息 = %q", got)
	}
	if sess.Messages[seed+1].ID == oldReply.ID || !sess.Messages[seed+1].Streaming {
		t.Fatalf("新回复 = %+v", sess.Messages[seed+1])
	}
	tt.Advance(4 * time.Second)
	if sess.Messages[seed+1].Streaming || sess.Running {
		t.Errorf("新回复未完成：streaming=%v running=%v", sess.Messages[seed+1].Streaming, sess.Running)
	}
	if got := composerMessageText(sess.Messages[seed+1]); !strings.Contains(got, "本地模拟回复") || !strings.Contains(got, "任务 #12") {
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

// TestChatRewriteUserMessageKeepsAttachmentsAndTruncatesTail 核对编辑重发改写
// 站长消息时保留合成附件并截断后续所有消息，正在生成时拒绝改写。
func TestChatRewriteUserMessageKeepsAttachmentsAndTruncatesTail(t *testing.T) {
	d := newDemo()
	seed := len(d.Session(SessionMioMain).Messages)
	user := chatAppendUser(d, SessionMioMain, "看下附件\n附件：guard.log")
	tail1 := d.AppendMockReply(SessionMioMain, "回复一")
	tail2 := chatAppendUser(d, SessionMioMain, "继续问")
	tail3 := d.AppendMockReply(SessionMioMain, "回复二")
	userID := user.ID
	removed, ok := d.RewriteUserMessage(SessionMioMain, userID, "改写后的问题")
	if !ok {
		t.Fatal("RewriteUserMessage 应成功")
	}
	if len(removed) != 3 {
		t.Fatalf("应截断后续 3 条消息，实际 %d：%v", len(removed), removed)
	}
	for _, id := range []string{tail1.ID, tail2.ID, tail3.ID} {
		found := false
		for _, r := range removed {
			if r == id {
				found = true
			}
		}
		if !found {
			t.Errorf("被截断消息 %s 未返回", id)
		}
	}
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) != seed+1 || sess.Messages[seed].ID != userID {
		t.Fatalf("截断后会话消息 = %d", len(sess.Messages))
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
	if _, ok := d.RewriteUserMessage(SessionMioMain, userID, "再次改写"); ok {
		t.Error("正在生成的会话不应允许改写消息")
	}
	if got := composerMessageText(m); got != "改写后的问题" {
		t.Errorf("被拒绝后正文被改变：%q", got)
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
