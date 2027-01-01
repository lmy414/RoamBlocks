package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

type liveChat254Transport struct {
	*fakeLive226Transport
	anchorStarted chan struct{}
	anchorRelease chan struct{}
}

func liveChat254Fixture() *liveChat254Transport {
	f := newFakeLive226Transport()
	var doc struct{ Methods map[string]json.RawMessage }
	_ = json.Unmarshal(f.contractJSON, &doc)
	doc.Methods["message.list"] = json.RawMessage(`{"params":{"properties":{"newest":{},"anchorId":{}}}}`)
	doc.Methods["model.effective"] = json.RawMessage(`{}`)
	doc.Methods["job.progress"] = json.RawMessage(`{}`)
	f.contractJSON, _ = json.Marshal(doc)
	return &liveChat254Transport{fakeLive226Transport: f}
}

func (f *liveChat254Transport) Call(ctx context.Context, method, project string, params any, key string, out any) error {
	switch method {
	case "model.effective":
		return encodeOut(out, map[string]any{"model": nil, "source": nil})
	case "job.progress":
		return encodeOut(out, map[string]any{"text": "**已核对**\n\n```go\nvalue := 1\n```"})
	case "message.list":
		if p, ok := params.(map[string]any); ok && p["anchorId"] != nil && f.anchorStarted != nil {
			close(f.anchorStarted)
			select {
			case <-f.anchorRelease:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return f.fakeLive226Transport.Call(ctx, method, project, params, key, out)
}

func liveChat254Tester(t *testing.T, f *liveChat254Transport, width, height float32) (*App, *liveClient, *ui.Tester, func(string, func() bool)) {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, f, t.TempDir())
	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, width, height)
	t.Cleanup(func() { _ = lc.Close(); tt.Close() })
	waitUI := func(desc string, cond func() bool) {
		t.Helper()
		waitUntil226(t, desc, func() bool { tt.Frame(); return cond() })
	}
	lc.Refresh()
	waitUI("chat loaded", func() bool { return lc.Snapshot().MessagesLoaded && lc.Snapshot().Status.ContractLoaded })
	return a, lc, tt, waitUI
}

func TestLive254StreamRendersSeparateReplyAndCopiesCode(t *testing.T) {
	f := liveChat254Fixture()
	f.runtimeCaps = &liveAttachmentRuntimeLimits{}
	job := "sample-job"
	f.messages = []liveMessage{{ID: "question", JobID: &job, SessionID: "main", Role: "owner", Text: "请保留我发送的原文", State: "running", Revision: 1}}
	a, lc, tt, waitUI := liveChat254Tester(t, f, 390, 796)
	waitUI("Markdown block from job.progress", func() bool { _, ok := tt.Find("复制代码"); return ok })
	for _, label := range []string{"请保留我发送的原文", "已核对", "正在回复…", "交办", "跟随 Pi", "停止生成"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing %s", label)
		}
	}
	if err := tt.Click("复制代码"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(tt.Clipboard()); got != "value := 1" {
		t.Fatalf("copy streaming code: %q", got)
	}
	lc.mu.Lock()
	lc.progressByJob[job] = "**已核对**\n\n```go\nvalue := 2\n```"
	lc.mu.Unlock()
	lc.bumpUI()
	tt.Frame()
	if err := tt.Click("复制代码"); err != nil {
		// The label changes briefly after the first successful copy.
		r, ok := tt.AccessByRole(ui.RoleButton, "复制代码")
		if !ok {
			t.Fatal(err)
		}
		tt.ClickAt(r.Bounds.Center())
	}
	if got := strings.TrimSpace(tt.Clipboard()); got != "value := 2" {
		t.Fatalf("same-length stream update did not reach code copy: %q", got)
	}
	lc.mu.Lock()
	lc.status.Connected = false
	lc.mu.Unlock()
	lc.bumpUI()
	tt.Frame()
	if _, ok := tt.Find("正在回复…"); ok {
		t.Fatal("disconnected chat claims it is receiving a reply")
	}
	if _, ok := tt.Find("Mio 已离线"); !ok {
		t.Fatal("missing disconnect state")
	}
	if _, ok := tt.Find("复制代码"); !ok {
		// The accessibility label remains unchanged while the icon confirms copy.
		if _, ok := tt.AccessByRole(ui.RoleButton, "复制代码"); !ok {
			t.Fatal("disconnection lost the partial reply")
		}
	}
	if err := tt.Click("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("下一条草稿")
	tt.Key(0, ui.KeyEnter)
	if got := lc.Snapshot(); got.SendInFlight || got.DraftText != "下一条草稿" || len(got.Messages) != 1 {
		t.Fatal("offline Enter consumed the draft or appended a message")
	}
	if a.Demo().Session(SessionMioMain).Draft != "" {
		t.Fatal("real mode wrote into Demo")
	}
	lc.mu.Lock()
	lc.status.Connected = true
	m := lc.messages[0]
	m.State, m.Revision = "completed", 2
	lc.upsertMessageLocked(m)
	lc.upsertMessageLocked(liveMessage{ID: "answer", JobID: &job, SessionID: "main", Role: "assistant", Text: "**最终回复**", State: "completed", Revision: 1})
	lc.mu.Unlock()
	lc.bumpUI()
	tt.Frame()
	if _, ok := tt.Find("最终回复"); !ok {
		t.Fatal("final Markdown not drawn")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "复制代码"); ok {
		t.Fatal("partial reply remained alongside persisted final reply")
	}
}

func TestLive254LatestPagingScrollAndLocate(t *testing.T) {
	f := liveChat254Fixture()
	f.msgPageSize = 5
	f.nextMsgSeq = 19
	for i := 1; i <= 19; i++ {
		f.messages = append(f.messages, liveMessage{ID: fmt.Sprintf("m%02d", i), CreatedAt: int64(i), SessionID: "main", Role: "assistant", Text: fmt.Sprintf("消息 %02d\n\n%s", i, strings.Repeat("用于滚动定位的内容\n", 6)), State: "completed", Revision: 1})
	}
	f.sessions = append(f.sessions, liveSession{ID: "other", Title: "其他专题", Role: "topic", Revision: 1})
	f.drafts["main"] = liveDraft{ID: "main", SessionID: "main", Revision: 2, Text: "尚未发出的内容"}
	a, lc, tt, waitUI := liveChat254Tester(t, f, 390, 480)
	ids := func() []string {
		var out []string
		for _, m := range lc.Snapshot().Messages {
			out = append(out, m.ID)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []string{"m15", "m16", "m17", "m18", "m19"}) {
		t.Fatalf("initial page: %v", got)
	}
	st := a.locals["live.chat.scroll/|main"].(*ui.ScrollState)
	if !chatScrollAtLatest(st) || st.MaxY() == 0 {
		t.Fatalf("latest not visible initially: %v/%v", st.Y(), st.MaxY())
	}
	st.ScrollTo(0, 0)
	tt.Frame()
	if err := tt.Click("加载更早消息"); err != nil {
		t.Fatal(err)
	}
	waitUI("first older page", func() bool { return len(ids()) == 10 })
	if got := ids(); got[0] != "m10" || got[9] != "m19" || chatScrollAtLatest(st) || st.Y() <= 0 {
		t.Fatalf("older messages did not prepend and preserve place: %v, %v/%v", got, st.Y(), st.MaxY())
	}
	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !chatScrollAtLatest(st) {
		t.Fatal("Back to latest did not scroll to the bottom")
	}

	a.LocateLiveChatMessage("", "main", "m06")
	loc := liveChatLocationFor(a)
	waitUI("isolated anchor window", func() bool { return loc.Peek().Window != nil })
	if w := loc.Peek().Window.Items; len(w) != 5 || w[0].ID != "m02" || w[4].ID != "m06" || len(ids()) != 10 {
		t.Fatal("anchor window mixed with the newest window")
	}
	locSt := a.locals["live.chat.scroll/|main/m06"].(*ui.ScrollState)
	if locSt.Y() <= 0 {
		t.Fatal("anchor was not brought into view")
	}
	if lc.Snapshot().DraftText != "尚未发出的内容" {
		t.Fatal("location changed the draft")
	}
	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if loc.Peek().Window != nil || !chatScrollAtLatest(st) || len(ids()) != 10 {
		t.Fatal("leaving anchor did not restore the latest window")
	}

	f.anchorStarted, f.anchorRelease = make(chan struct{}), make(chan struct{})
	a.LocateLiveChatMessage("", "main", "m03")
	waitUI("anchor request started", func() bool {
		select {
		case <-f.anchorStarted:
			return true
		default:
			return false
		}
	})
	lc.OpenSession("", "other")
	waitUI("other topic loaded", func() bool { s := lc.Snapshot(); return s.SessionID == "other" && s.MessagesLoaded })
	close(f.anchorRelease)
	lc.OpenSession("", "main")
	waitUI("main reopened", func() bool { s := lc.Snapshot(); return s.SessionID == "main" && s.MessagesLoaded })
	if loc.Peek().Window != nil || len(ids()) != 5 || lc.Snapshot().DraftText != "尚未发出的内容" {
		t.Fatal("late location contaminated reopened main chat")
	}
	if err := tt.Click("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	waitUI("rapid send on reopened main persisted", func() bool { s := lc.Snapshot(); return s.DraftText == "" && len(s.Messages) == 6 })
	msgs := lc.Snapshot().Messages
	if msgs[len(msgs)-1].State != "queued" {
		t.Fatal("no-runtime send did not show the authoritative queued state")
	}
}

func TestLive254Capture(t *testing.T) {
	f := liveChat254Fixture()
	f.runtimeCaps = &liveAttachmentRuntimeLimits{}
	f.messages = []liveMessage{
		{ID: "question", SessionID: "main", Role: "owner", Text: "请整理一下散步计划，再给我一个简单的示例。", State: "completed", Revision: 1},
		{ID: "answer", SessionID: "main", Role: "assistant", Text: "**周末散步**\n\n- 出门前看天气。\n- 从附近公园出发，走一圈再返回。\n\n把备忘写成两行：\n\n```text\n集合：上午十点\n路线：公园环线\n```", State: "completed", Revision: 1},
	}
	f.drafts["main"] = liveDraft{ID: "main", SessionID: "main", Revision: 1, Text: "再帮我准备一条下雨时的路线。"}
	_, _, tt, waitUI := liveChat254Tester(t, f, 1440, 900)
	waitUI("final reply, draft and model appear", func() bool {
		_, model := tt.Find("跟随 Pi")
		_, block := tt.Find("复制代码")
		return model && block
	})
	if path := os.Getenv("MIO_CAPTURE_254"); path != "" {
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, tt.Image()); err != nil {
			_ = out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
