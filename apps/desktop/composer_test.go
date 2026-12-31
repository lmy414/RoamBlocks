package main

// Tests for the chat composer (#63): the per-page defaults and geometry,
// sending with the simulated streaming reply, stopping and sending again,
// the shared draft and messages of pages 05, 09 and 17, the model and
// reasoning effort menus, the local attachment samples and the input
// method's composition.

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// composerPlaceholder is the page's own placeholder, from the design.
func composerPlaceholder(page int) string {
	switch page {
	case 2:
		return "继续补充统筹要求…"
	case 3:
		return "补充审查意见…"
	case 17:
		return "离线草稿已本地保存，重连后可继续发送…"
	}
	return "发消息，@ 或 /"
}

// composerWantReply 返回当前场景下第 turn 条本地模拟回复正文。
func composerWantReply(a *App, sessionID, query string, turn int) string {
	return chatSceneReply(a.Demo(), sessionID, query, nil, turn)
}

// composerTestView builds the body the chat pages share: the main card,
// the scroll column with the page's local turns, and the composer dock.
func composerTestView(a *App, page int, placeholder string) func() {
	return func() {
		light := page == 1
		p := palette(light)
		ui.Current().SetTheme(kitTheme(light))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Ground), s.Padding(kitInsetGap),
		)).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Card), s.Radius(kitRadiusCard), s.Overflow(s.Clip),
			)).Children(func() {
				ui.Column().Style(s.Of(
					s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
					s.PaddingLeft(28), s.PaddingRight(28), s.PaddingTop(20), s.PaddingBottom(12),
				)).Children(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.AlignSelf(s.Center), s.Gap(18),
					)).Children(func() {
						chatTurns(a)
					})
				})
				composer(a, placeholder)
			})
		})
	}
}

// openComposer mounts the test view on a fresh 1440×900 tester.
func openComposer(t *testing.T, a *App, page int) *ui.Tester {
	t.Helper()
	a.GoTo(page)
	tt := ui.NewTesterWith(composerTestView(a, page, composerPlaceholder(page)), 1440, 900,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	return tt
}

// near reports whether got is want within 0.75 DIP, the layout rounding.
func near(got, want float32) bool {
	return got > want-0.75 && got < want+0.75
}

// TestComposerPageDefaults checks each page's opening model, effort,
// usage and send or stop state, and the card's geometry: 680 wide at
// most, centered, 94 high and 16 above the bottom of the main card.
func TestComposerPageDefaults(t *testing.T) {
	cases := []struct {
		page   int
		model  string
		effort string
		usage  string
		action string
	}{
		{1, "Claude Sonnet 4", "高", "28%", "发送"},
		{2, "Claude Opus 4", "高", "46%", "停止生成"},
		{3, "GPT-5", "高", "19%", "发送"},
		{5, "Claude Sonnet 4", "中", "31%", "发送"},
		{9, "Claude Sonnet 4", "中", "33%", "发送"},
		{10, "Claude Opus 4", "高", "41%", "发送"},
		{17, "Claude Sonnet 4", "中", "34%", "发送"},
	}
	for _, c := range cases {
		a := NewApp()
		tt := openComposer(t, a, c.page)
		for _, want := range []string{
			"模型：" + c.model, "推理档位：" + c.effort, "上下文用量 " + c.usage, c.action, "添加附件",
		} {
			if !tt.HasExactText(want) {
				t.Errorf("page %d: missing %q in %q", c.page, want, tt.Texts())
			}
		}
		other := "停止生成"
		if c.action == "停止生成" {
			other = "发送"
		}
		if tt.HasExactText(other) {
			t.Errorf("page %d shows %q too: %q", c.page, other, tt.Texts())
		}
		// The 680-wide card centered in the 1424 main card: its input is
		// 654 wide at x=393, 24 high at y=795 (card top 782 + 1 + 12).
		field, ok := tt.Find("消息")
		if !ok {
			t.Fatalf("page %d: no input field", c.page)
		}
		if !near(field.X, 393) || !near(field.Y, 795) || !near(field.W, 654) || !near(field.H, 24) {
			t.Errorf("page %d: input at %+v, want x 393 y 795 w 654 h 24", c.page, field)
		}
		// The send or stop button is 28×28, 16 + 8 + 1 + 18 above the
		// bottom inset, 12 + 1 from the card's right edge.
		action, ok := tt.Find(c.action)
		if !ok {
			t.Fatalf("page %d: no %q button", c.page, c.action)
		}
		if !near(action.W, 28) || !near(action.H, 28) || !near(action.X, 1019) || !near(action.Y, 835) {
			t.Errorf("page %d: %q at %+v, want x 1019 y 835 w 28 h 28", c.page, c.action, action)
		}
		if !tt.Focused("消息") {
			t.Errorf("page %d: the draft field does not start focused", c.page)
		}
	}
}

// TestComposerSendStreamStop types a message, sends it with Enter, lets
// the simulated reply stream, stops it, and checks that the stopped reply
// keeps its text while the next send is not written by the old timer.
func TestComposerSendStreamStop(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 1)
	d := a.Demo()
	sess := d.Session(SessionMioMain)
	seed := len(sess.Messages)

	tt.Type("你好 Mio")
	if got := d.Draft(SessionMioMain); got != "你好 Mio" {
		t.Fatalf("draft after typing: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if got := d.Draft(SessionMioMain); got != "" {
		t.Errorf("draft after sending: %q", got)
	}
	if len(sess.Messages) != seed+2 {
		t.Fatalf("messages after sending: %d, want %d", len(sess.Messages), seed+2)
	}
	user, reply := sess.Messages[seed], sess.Messages[seed+1]
	if user.Origin != OriginUser || !user.FromUser || composerMessageText(user) != "你好 Mio" {
		t.Errorf("user message: %+v", user)
	}
	if reply.Origin != OriginMock || !reply.Streaming || !sess.Running {
		t.Errorf("reply after sending: %+v, running %v", reply, sess.Running)
	}
	if !tt.HasText("你好 Mio") {
		t.Error("the sent message is not shown by chatTurns")
	}
	if !tt.HasExactText("停止生成") || tt.HasExactText("发送") {
		t.Errorf("while streaming the button is not Stop: %q", tt.Texts())
	}
	if !tt.HasText("正在生成…") {
		t.Error("the empty streaming reply shows no placeholder")
	}

	tt.Advance(100 * time.Millisecond)
	part := composerMessageText(reply)
	if part == "" || len(part) >= len(composerWantReply(a, SessionMioMain, "你好 Mio", 1)) {
		t.Fatalf("after 100ms the reply is %q", part)
	}
	if !tt.HasText(part + " ▍") {
		t.Errorf("streaming text %q not shown with its caret: %q", part, tt.Texts())
	}

	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	if sess.Running || reply.Streaming || !reply.Stopped {
		t.Errorf("after stop: running %v, streaming %v, stopped %v", sess.Running, reply.Streaming, reply.Stopped)
	}
	stopped := composerMessageText(reply)
	if stopped != part {
		t.Errorf("stop changed the text from %q to %q", part, stopped)
	}
	if !tt.HasExactText("已停止生成") || !tt.HasExactText("发送") || tt.HasExactText("停止生成") {
		t.Errorf("after stop the UI shows %q", tt.Texts())
	}
	// Copy takes the stopped reply's text.
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != stopped {
		t.Errorf("clipboard %q, want %q", tt.Clipboard(), stopped)
	}
	// The old timer writes nothing more.
	tt.Advance(2 * time.Second)
	if got := composerMessageText(reply); got != stopped {
		t.Errorf("a stale chunk changed the stopped reply to %q", got)
	}

	// Sending right after stopping gets a fresh reply, untouched by the
	// old stream.
	tt.Type("再来一条")
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != seed+4 {
		t.Fatalf("messages after the second send: %d, want %d", len(sess.Messages), seed+4)
	}
	second := sess.Messages[seed+3]
	if second.Origin != OriginMock || !second.Streaming {
		t.Fatalf("second reply: %+v", second)
	}
	tt.Advance(3 * time.Second)
	if sess.Running || second.Streaming {
		t.Errorf("after streaming: running %v, streaming %v", sess.Running, second.Streaming)
	}
	if got := composerMessageText(second); got != composerWantReply(a, SessionMioMain, "再来一条", 2) {
		t.Errorf("second reply %q, want %q", got, composerWantReply(a, SessionMioMain, "再来一条", 2))
	}
	if got := composerMessageText(reply); got != stopped {
		t.Errorf("the stopped reply changed to %q", got)
	}
	if !tt.HasText("本地模拟回复（Mio）") || !tt.HasText("任务 #12") || !tt.HasText("复制") || !tt.HasText("重试") {
		t.Errorf("the finished reply shows no text or actions: %q", tt.Texts())
	}

	// Retry appends another simulated reply.
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * time.Second)
	if len(sess.Messages) != seed+5 {
		t.Errorf("messages after retry: %d, want %d", len(sess.Messages), seed+5)
	}
	if last := sess.Messages[seed+4]; last.Origin != OriginMock || last.Streaming || composerMessageText(last) != composerWantReply(a, SessionMioMain, "再来一条", 3) {
		t.Errorf("retry reply: %+v", last)
	}
}

// TestComposerSharedDraft checks that pages 05, 09 and 17 show the same
// bot-main draft, messages, model and effort.
func TestComposerSharedDraft(t *testing.T) {
	a := NewApp()
	a.GoTo(5)
	tt5 := ui.NewTesterWith(composerTestView(a, 5, composerPlaceholder(5)), 1440, 900,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	tt5.Type("草稿先写着")
	if got := a.Demo().Draft(SessionBotMain); got != "草稿先写着" {
		t.Fatalf("bot-main draft: %q", got)
	}
	// Change the model on page 05.
	if err := tt5.Click("Claude Sonnet 4"); err != nil {
		t.Fatal(err)
	}
	if err := tt5.Click("Claude Opus 4"); err != nil {
		t.Fatal(err)
	}
	tt5.Close()

	// Page 09 shows the same draft and model, and sends it.
	a.GoTo(9)
	tt9 := ui.NewTesterWith(composerTestView(a, 9, composerPlaceholder(9)), 1440, 900,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	if !tt9.HasText("草稿先写着") {
		t.Errorf("page 09 draft: %q", tt9.Texts())
	}
	if !tt9.HasText("模型：Claude Opus 4") {
		t.Errorf("page 09 model: %q", tt9.Texts())
	}
	tt9.Key(0, ui.KeyEnter)
	tt9.Advance(3 * time.Second)
	sess := a.Demo().Session(SessionBotMain)
	if len(sess.Messages) == 0 || sess.Messages[len(sess.Messages)-2].Origin != OriginUser {
		t.Fatalf("bot-main messages after sending on 09: %d", len(sess.Messages))
	}
	tt9.Close()

	// Page 17 shows the same turn and keeps its own placeholder.
	a.GoTo(17)
	tt17 := ui.NewTesterWith(composerTestView(a, 17, composerPlaceholder(17)), 1440, 900,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 4, 0, 0, time.Local)})
	t.Cleanup(tt17.Close)
	if !tt17.HasText("草稿先写着") || !tt17.HasText("本地模拟回复（RoamBlocks 工程 Bot）") {
		t.Errorf("page 17 does not show the shared turn: %q", tt17.Texts())
	}
	if !tt17.HasText("上下文用量 34%") {
		t.Errorf("page 17 usage: %q", tt17.Texts())
	}
}

// TestComposerMenus checks the model and effort dropdowns write Demo's
// session fields and update the pills.
func TestComposerMenus(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 5)
	if err := tt.Click("模型：Claude Sonnet 4"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Claude Opus 4", "Claude Haiku 4", "GPT-5"} {
		if !tt.HasExactText(want) {
			t.Errorf("model menu misses %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}
	if got := a.Demo().Session(SessionBotMain).Model; got != "Claude Haiku 4" {
		t.Errorf("model after choosing: %q", got)
	}
	if !tt.HasText("模型：Claude Haiku 4") {
		t.Errorf("model pill not updated: %q", tt.Texts())
	}
	if err := tt.Click("模型：Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}
	// The checked item shows its mark; Escape or choosing closes it.
	if err := tt.Click("Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("推理档位：中"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"低", "中", "高"} {
		if !tt.HasExactText(want) {
			t.Errorf("effort menu misses %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("高"); err != nil {
		t.Fatal(err)
	}
	if got := a.Demo().Session(SessionBotMain).Effort; got != "高" {
		t.Errorf("effort after choosing: %q", got)
	}
	if !tt.HasText("推理档位：高") {
		t.Errorf("effort pill not updated: %q", tt.Texts())
	}
}

// TestComposerAttachments checks the paperclip menu's synthetic local
// attachments: attach, remove, and writing them into the sent message.
func TestComposerAttachments(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 5)
	if err := tt.Click("添加附件"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"截图 · 1440×900.png", "guard.log", "sidebar.diff"} {
		if !tt.HasExactText(want) {
			t.Errorf("attachment menu misses %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("移除附件 guard.log") {
		t.Errorf("guard.log not attached: %q", tt.Texts())
	}
	if err := tt.Click("添加附件"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("sidebar.diff"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("移除附件 sidebar.diff") {
		t.Errorf("sidebar.diff not attached: %q", tt.Texts())
	}
	// The chip's × takes one off again.
	if err := tt.Click("移除附件 guard.log"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("移除附件 guard.log") {
		t.Error("guard.log still attached after removing it")
	}
	// Attach it again and send: the message carries the attachment names.
	if err := tt.Click("添加附件"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatal(err)
	}
	tt.Type("看下这两份文件")
	tt.Key(0, ui.KeyEnter)
	sess := a.Demo().Session(SessionBotMain)
	user := sess.Messages[len(sess.Messages)-2]
	if user.Origin != OriginUser {
		t.Fatalf("no user message: %+v", user)
	}
	want := "看下这两份文件\n附件：sidebar.diff、guard.log"
	if got := composerMessageText(user); got != want {
		t.Errorf("user message %q, want %q", got, want)
	}
	if tt.HasText("移除附件 sidebar.diff") || tt.HasText("移除附件 guard.log") {
		t.Error("attachments are still pending after sending")
	}
	if !tt.HasText("看下这两份文件") || !tt.HasExactText("合成附件：sidebar.diff") || !tt.HasExactText("合成附件：guard.log") {
		t.Errorf("the sent message with attachments is not shown: %q", tt.Texts())
	}
}

// TestComposerPage02Stop checks page 02's opening stop state: Stop turns
// it into the send state, and sending then works.
func TestComposerPage02Stop(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 2)
	sess := a.Demo().Session(SessionCoord)
	seed := len(sess.Messages)
	if !tt.HasExactText("停止生成") {
		t.Fatalf("page 02 does not open on the stop button: %q", tt.Texts())
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatal(err)
	}
	if sess.Running {
		t.Error("Stop left the session running")
	}
	if !tt.HasExactText("发送") || tt.HasExactText("停止生成") {
		t.Errorf("after stop the button is not Send: %q", tt.Texts())
	}
	tt.Type("补充一句")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	if len(sess.Messages) != seed+2 {
		t.Fatalf("messages after sending: %d, want %d", len(sess.Messages), seed+2)
	}
	if got := composerMessageText(sess.Messages[seed+1]); got != composerWantReply(a, SessionCoord, "补充一句", 1) {
		t.Errorf("page 02 reply %q, want %q", got, composerWantReply(a, SessionCoord, "补充一句", 1))
	}
	if sess.Running {
		t.Error("page 02 still running after the reply finished")
	}
}

// TestComposerOffline17 checks page 17's offline state: sending keeps the
// draft and appends nothing until the page reconnects through
// composerSetOffline, and the kept draft is sent afterwards.
func TestComposerOffline17(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 17)
	// 共享断线状态覆盖所有聊天页：页面 17 的离线示例由页面首次绘制时
	// 的共享状态种子驱动，这里直接模拟全局断线核对输入器保护。
	connectionStoreFor(a).SimulateOffline()
	tt.Frame()
	sess := a.Demo().Session(SessionBotMain)
	seed := len(sess.Messages)
	if !composerOffline(a) {
		t.Fatal("shared connection does not report offline")
	}
	if !composerOfflinePage(a, 5) {
		t.Error("shared offline state should cover page 05 too")
	}
	tt.Type("离线时写的草稿")
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != seed {
		t.Fatalf("Enter while offline sent a message: %d, want %d", len(sess.Messages), seed)
	}
	if got := a.Demo().Draft(SessionBotMain); got != "离线时写的草稿" {
		t.Errorf("offline draft %q, want kept", got)
	}
	if !tt.HasText("离线时写的草稿") {
		t.Errorf("the offline draft is not shown: %q", tt.Texts())
	}
	// The send button keeps the draft too.
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if len(sess.Messages) != seed || a.Demo().Draft(SessionBotMain) != "离线时写的草稿" {
		t.Errorf("Send while offline changed the state: %d messages, draft %q",
			len(sess.Messages), a.Demo().Draft(SessionBotMain))
	}

	// Page 17's reconnect action marks the composer online again.
	composerSetOffline(a, false)
	tt.Frame()
	if composerOffline(a) {
		t.Fatal("composerSetOffline(false) left the composer offline")
	}
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != seed+2 {
		t.Fatalf("messages after reconnecting and sending: %d, want %d", len(sess.Messages), seed+2)
	}
	if got := composerMessageText(sess.Messages[seed]); got != "离线时写的草稿" {
		t.Errorf("sent draft %q", got)
	}
	if got := a.Demo().Draft(SessionBotMain); got != "" {
		t.Errorf("draft after sending online: %q", got)
	}
	tt.Advance(3 * time.Second)
	if got := composerMessageText(sess.Messages[seed+1]); got != composerWantReply(a, SessionBotMain, "离线时写的草稿", 1) {
		t.Errorf("reply after reconnecting %q, want %q", got, composerWantReply(a, SessionBotMain, "离线时写的草稿", 1))
	}
}

// composerOfflinePage reports whether page's composer is offline without
// changing the current page.
func composerOfflinePage(a *App, page int) bool {
	return composerOfflineFor(a, page).Peek()
}

// TestComposerInputMethod checks that composing with an input method
// keeps Enter for the input method, that a committed draft can hold a
// newline (Shift+Enter) and survives a resize, and that an empty Enter
// sends nothing.
func TestComposerInputMethod(t *testing.T) {
	a := NewApp()
	tt := openComposer(t, a, 1)
	d := a.Demo()
	sess := d.Session(SessionMioMain)
	seed := len(sess.Messages)

	tt.Type("草稿")
	tt.Compose("ni", 2)
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != seed {
		t.Fatalf("Enter during composition sent the draft: %d messages", len(sess.Messages))
	}
	if got := d.Draft(SessionMioMain); got != "草稿" {
		t.Fatalf("draft during composition: %q", got)
	}
	tt.Type("你好")
	if got := d.Draft(SessionMioMain); got != "草稿你好" {
		t.Fatalf("draft after committing composition: %q", got)
	}
	tt.Resize(1100, 800)
	tt.Frame()
	if got := d.Draft(SessionMioMain); got != "草稿你好" {
		t.Fatalf("draft after resize: %q", got)
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	if got := d.Draft(SessionMioMain); got != "草稿你好\n第二行" {
		t.Fatalf("draft after Shift+Enter: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != seed+2 {
		t.Fatalf("messages after sending: %d, want %d", len(sess.Messages), seed+2)
	}
	if got := composerMessageText(sess.Messages[seed]); got != "草稿你好\n第二行" {
		t.Errorf("sent message %q", got)
	}
	tt.Advance(3 * time.Second)

	// Enter on an empty draft sends nothing.
	before := len(sess.Messages)
	tt.Key(0, ui.KeyEnter)
	if len(sess.Messages) != before {
		t.Errorf("Enter on an empty draft sent a message: %d, want %d", len(sess.Messages), before)
	}
}
