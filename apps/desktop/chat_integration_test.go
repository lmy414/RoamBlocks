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

	// 编辑重发：改写站长消息并生成新的场景回复。
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tt.Frame()
	tt.Frame()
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
	if len(sess.Messages) != seed+2 {
		t.Fatalf("编辑重发后消息数 = %d，期望 %d", len(sess.Messages), seed+2)
	}
	edited, renewed := sess.Messages[seed], sess.Messages[seed+1]
	if got := chatMessageDisplayMarkdown(edited); got != "第一版本地问题 修改" {
		t.Errorf("编辑后的消息 = %q", got)
	}
	if len(edited.Attachments) != 1 || edited.Attachments[0].Name != "guard.log" {
		t.Errorf("编辑重发丢失附件：%+v", edited.Attachments)
	}
	if renewed.ID == reply.ID || !renewed.Streaming {
		t.Fatalf("编辑重发未新建回复：%+v", renewed)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if renewed.Streaming || sess.Running {
		t.Errorf("编辑后的回复未完成：streaming=%v running=%v", renewed.Streaming, sess.Running)
	}
	if got := composerMessageText(renewed); !strings.Contains(got, "本地模拟回复") {
		t.Errorf("编辑后的回复正文 = %q", got)
	}

	// 重新生成：原位置流式输出，可以停止，停止后不再追加。
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tt.Frame()
	tt.Frame()
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !renewed.Streaming || !sess.Running || len(sess.Messages) != seed+2 {
		t.Fatalf("重新生成状态异常：%+v running=%v", renewed, sess.Running)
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

// TestChatCapture144 只在设置 MIO_CAPTURE_144 时运行：整窗渲染 01 页的本地
// 消息操作、Markdown/代码/表格/引用、合成附件、长输出折叠与压缩提示。
func TestChatCapture144(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_144")
	if out == "" {
		t.Skip("set MIO_CAPTURE_144=<path.png> to write the issue 144 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	long := "本地模拟长输出：\n\n"
	var lines strings.Builder
	lines.WriteString(long)
	for i := 1; i <= 30; i++ {
		lines.WriteString("第 ")
		lines.WriteString(strings.Repeat("0", 2-len(intString(i))))
		lines.WriteString(intString(i))
		lines.WriteString(" 行：本地模拟检查记录\n")
	}
	d.AppendMessage(SessionMioMain, &Message{
		ID: "cap-long", Origin: OriginMock, Author: "Mio", Time: "19:03",
		Blocks: []Block{prose(lines.String())},
	})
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
	d.Touch()
	tr := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: chatIntegrationNow()})
	defer tr.Close()
	chatScrollToLatest(sessionWorkspaceFor(a).chatScrollState(SessionMioMain))
	tr.Frame()
	tr.Frame()
	for _, want := range []string{"编辑重发", "复制", "重试", "重新生成", "合成附件：guard.log", "本地模拟值", "复制代码", "展开全部输出（剩余 7 行）"} {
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

func intString(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
