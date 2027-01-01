package main

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type fakeOwnerTransport struct {
	mu          sync.Mutex
	contractErr error
	statusErr   error
	catalogErr  error
	available   bool
	reason      string
	workspace   bool
	cursor      int64
	models      []liveOwnerModelItem
	calls       []string
	eventCh     chan json.RawMessage
}

func newFakeOwnerTransport() *fakeOwnerTransport {
	return &fakeOwnerTransport{
		cursor:  1,
		reason:  "运行时未连接",
		eventCh: make(chan json.RawMessage, 8),
	}
}

func (f *fakeOwnerTransport) Contract(context.Context) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.contractErr != nil {
		return nil, f.contractErr
	}
	return json.RawMessage(`{"version":1}`), nil
}

func (f *fakeOwnerTransport) Call(_ context.Context, method, _ string, _ any, _ string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)

	encodeOut := func(v any) error {
		if out == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		if rawPtr, ok := out.(*json.RawMessage); ok {
			*rawPtr = b
			return nil
		}
		return json.Unmarshal(b, out)
	}

	switch method {
	case "service.status":
		if f.statusErr != nil {
			return f.statusErr
		}
		return encodeOut(map[string]any{
			"available": f.available,
			"reason":    f.reason,
			"workspace": f.workspace,
			"cursor":    f.cursor,
		})
	case "model.catalog":
		if f.catalogErr != nil {
			return f.catalogErr
		}
		if !f.available {
			return errors.New("UNAVAILABLE: 运行时离线")
		}
		items := f.models
		if items == nil {
			items = []liveOwnerModelItem{}
		}
		return encodeOut(items)
	case "session.list":
		return encodeOut(map[string]any{
			"items": []liveSession{
				{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			},
			"next": nil,
		})
	case "message.list":
		return encodeOut(map[string]any{"items": []liveMessage{}, "next": nil})
	case "draft.get":
		return encodeOut(nil)
	case "events.read":
		return encodeOut(map[string]any{"items": []json.RawMessage{}, "cursor": f.cursor, "more": false})
	default:
		return encodeOut(map[string]any{})
	}
}

func (f *fakeOwnerTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-f.eventCh:
			if err := onEvent(ev); err != nil {
				return err
			}
		}
	}
}

func (f *fakeOwnerTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeOwnerTransport) Close() error {
	return nil
}

func liveOwnerTester(t *testing.T, a *App, lc *liveClient, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, width, height)
	t.Cleanup(func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	})
	return tt
}

func ownerWaitFor(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
}

func TestLiveOwnerStatesAndExplicitRefresh(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.statusErr = errors.New("synthetic dial tcp 127.0.0.1:49999: connection refused")
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)

	navClick(t, tt, "设置")
	navClick(t, tt, "服务器与登录")
	if a.Page() != ownerPage {
		t.Fatalf("page = %d, want %d", a.Page(), ownerPage)
	}
	ownerWaitFor(t, tt, "offline service", func() bool { return tt.HasText("未发出的消息留在草稿中。") })

	for _, scenario := range []struct {
		name, reason, message string
		available             bool
		models                []liveOwnerModelItem
		want                  []string
	}{
		{"Pi offline", "Pi 未连接", "Pi 未连接时，服务收到的消息会排队。", false, nil,
			[]string{"未连接", "未核对"}},
		{"Pi online without default", "Pi 无可用默认模型", "普通启动沿用 Pi 的模型。请先确认 Pi 中有可用模型。", false, nil,
			[]string{"已连接", "无可用默认模型"}},
		{"unknown status", "synthetic diagnostic 127.0.0.1:49999", "可重新连接，再核对 Pi 和模型状态。", false, nil,
			[]string{"暂不可用", "未核对"}},
		{"empty catalog", "", "请先确认 Pi 中有可用模型，再重新连接。", true, nil,
			[]string{"已连接", "无可用模型"}},
		{"ready", "", "fixture / local-model", true, []liveOwnerModelItem{{Provider: "fixture", Model: "local-model"}},
			[]string{"已连接", "可用 1 个"}},
		{"Pi disconnects again", "Pi 未连接", "Pi 未连接时，服务收到的消息会排队。", false, nil,
			[]string{"未连接", "未核对"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			rpc.mu.Lock()
			rpc.statusErr, rpc.reason, rpc.available, rpc.models = nil, scenario.reason, scenario.available, scenario.models
			rpc.workspace = scenario.available
			rpc.mu.Unlock()
			navClick(t, tt, "重新连接")
			ownerWaitFor(t, tt, scenario.name, func() bool { return tt.HasText(scenario.message) })
			for _, want := range scenario.want {
				if !tt.HasText(want) {
					t.Errorf("missing %q; texts=%q", want, tt.Texts())
				}
			}
			if !scenario.available && tt.HasText("fixture / local-model") {
				t.Fatal("stale model after disconnect")
			}
		})
	}
	for _, text := range []string{"模拟在线", "MIO_CONFIG", "--config", "WebView", "重置演示数据", "127.0.0.1", "49999", "不会丢失"} {
		if tt.HasText(text) {
			t.Errorf("unexpected text %q", text)
		}
	}
}

func TestLiveOwnerNavigationAndBackToSession(t *testing.T) {
	rpc := newFakeOwnerTransport()
	a := NewApp()
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)
	for _, target := range []struct {
		label string
		page  int
		body  string
	}{
		{"模型设置", 7, "从 Pi 选择模型，查看会话继承来源。"},
		{"用量与预算", 15, "查看 Pi 模型、项目用量与预算。"},
		{"外观与快捷键", prefsPage, ""},
	} {
		navClick(t, tt, target.label)
		if a.Page() != target.page {
			t.Fatalf("after %s page = %d, want %d", target.label, a.Page(), target.page)
		}
		if target.body != "" && !tt.HasText(target.body) {
			t.Fatalf("%s 未打开实时设置正文", target.label)
		}
		if target.page == 15 && !shellStateFor(a).liveBudgetSelected.Peek() {
			t.Fatal("预算入口未选中预算设置")
		}
		a.GoTo(ownerPage)
		tt.Frame()
	}
	lc.OpenSession("fixture", "test-topic")
	lc.UpdateDraftText("合成草稿")
	navClick(t, tt, "回到当前会话")
	if a.Page() != 1 || lc.ProjectID() != "fixture" || lc.SessionID() != "test-topic" || lc.Snapshot().DraftText != "合成草稿" {
		t.Fatal("返回工作台改变了会话或草稿")
	}
}

func TestLiveOwnerNarrow390x480(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.reason = "Pi 无可用默认模型"
	a := NewApp()
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 390, 480)
	ownerWaitFor(t, tt, "narrow owner page", func() bool { return tt.HasText("无可用默认模型") })
	r := navRequire(t, tt, "重新连接")
	if r.X < 0 || r.Y < 0 || r.X+r.W > 390 || r.Y+r.H > 480 {
		t.Fatalf("reconnect button outside narrow viewport: %+v", r)
	}
	navClick(t, tt, "重新连接")
	ownerWaitFor(t, tt, "narrow reconnect", func() bool { return tt.HasText("无可用默认模型") })
	checkViewClean(t, tt)
}

func TestLiveOwnerUIThreadConsumptionAndCloseSafety(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available = true
	a := NewApp()
	a.routes.shell = nil // Isolate just the page's two callbacks.
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	queued := make(chan func(), 16)
	lc.SetPostMain(func(fn func()) { queued <- fn })
	base := ui.NewTester(a.View, 1280, 800)
	t.Cleanup(func() {
		_ = lc.Close()
		base.Close()
	})

	waitCallback := func() func() {
		t.Helper()
		select {
		case fn := <-queued:
			return fn
		case <-time.After(2 * time.Second):
			t.Fatal("missing status callback")
			return nil
		}
	}
	base.Frame()
	status := waitCallback()
	if !base.HasText("正在连接") || base.HasText("无可用模型") {
		t.Fatal("RPC updated the page before the UI dispatched its response")
	}
	status()
	catalog := waitCallback()
	catalog()
	base.Frame()
	if !base.HasText("无可用模型") {
		t.Fatal("UI did not consume the empty catalog")
	}

	// Leaving the route invalidates any outstanding result.
	rpc.mu.Lock()
	rpc.catalogErr = errors.New("synthetic private diagnostic")
	rpc.mu.Unlock()
	a.GoTo(prefsPage)
	base.Frame()
	a.GoTo(ownerPage)
	base.Frame()
	waitCallback()()
	late := waitCallback()
	a.GoTo(prefsPage)
	base.Frame()
	late()
	base.Frame()
	if base.HasText("synthetic private diagnostic") || base.HasText("暂未读到") {
		t.Fatal("late response changed another page")
	}

	a.GoTo(ownerPage)
	base.Frame()
	closed := waitCallback()
	_ = lc.Close()
	closed()
	base.Frame()
	select {
	case <-queued:
		t.Fatal("post-close status started a catalog request")
	default:
	}
}

func TestLiveOwnerRenderScreenshot(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available, rpc.workspace = true, true
	rpc.models = []liveOwnerModelItem{{Provider: "fixture", Model: "local-model"}}
	a := NewApp()
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)
	ownerWaitFor(t, tt, "owner screenshot", func() bool { return tt.HasText("fixture / local-model") })
	checkViewClean(t, tt)

	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_241"))
	if outPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
