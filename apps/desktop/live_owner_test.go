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
	"sync/atomic"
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
	connErr := errors.New("dial tcp 127.0.0.1:49999: connectex: connection refused")
	rpc.contractErr = connErr
	rpc.statusErr = connErr

	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)
	lc.Refresh()

	// 点击工作台栏「站长」进入 19 页。
	if err := tt.Click("站长"); err != nil {
		t.Fatalf("click 站长: %v", err)
	}
	tt.Frame()
	if a.Page() != ownerPage {
		t.Fatalf("page = %d, want %d", a.Page(), ownerPage)
	}

	// 1. 未连接态：不可落入未接线警告或演示重置，且不泄露本机地址或凭据。
	ownerWaitFor(t, tt, "disconnected status", func() bool {
		return tt.HasText("重试连接") && tt.HasText("服务离线：保留本地草稿")
	})
	for _, forbidden := range []string{"尚未接入实时服务", "重置演示数据", "测试模型", "127.0.0.1", "49999", "不会丢失"} {
		if tt.HasText(forbidden) {
			t.Errorf("unexpected text %q in disconnected live owner page; texts=%q", forbidden, tt.Texts())
		}
	}
	for _, want := range []string{
		"站长", "未连接", "本机配置指引", "排队与重试说明",
		"模型设置", "用量与预算", "外观与快捷键", "回到当前会话",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in disconnected state; texts=%q", want, tt.Texts())
		}
	}
	guideJoined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Start-Mio.cmd", "Mio\\client", "Mio\\service-data", "MIO_CONFIG", "--config"} {
		if !strings.Contains(guideJoined, want) {
			t.Errorf("missing %q in config guidance; texts=%q", want, tt.Texts())
		}
	}

	// 2. 仅数据服务态（Connected=true, Available=false）。
	rpc.mu.Lock()
	rpc.contractErr = nil
	rpc.statusErr = nil
	rpc.available = false
	rpc.reason = "运行时未连接"
	rpc.workspace = false
	rpc.cursor = 7
	rpc.mu.Unlock()

	if err := tt.Click("重试连接"); err != nil {
		t.Fatalf("click 重试连接: %v", err)
	}
	ownerWaitFor(t, tt, "data-service-only state", func() bool {
		return tt.HasText("仅数据服务") && tt.HasText("仅数据服务就绪：消息由服务端接收排队")
	})
	for _, want := range []string{"已连接", "运行时未连接", "未启用", "等待运行时"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in data-service-only state; texts=%q", want, tt.Texts())
		}
	}

	// 3. 已连接但无可用模型态（Connected=true, Available=true, models=[]）。
	rpc.mu.Lock()
	rpc.available = true
	rpc.reason = ""
	rpc.workspace = true
	rpc.cursor = 10
	rpc.models = nil
	rpc.mu.Unlock()

	if err := tt.Click("刷新状态"); err != nil {
		t.Fatalf("click 刷新状态 (no models): %v", err)
	}
	ownerWaitFor(t, tt, "connected without models", func() bool {
		return tt.HasText("未配置模型") && tt.HasText("无可用模型：发送将被校验拒绝")
	})

	// 4. 已连接且有可用模型态（Connected=true, Available=true, Workspace=true, 有模型）。
	rpc.mu.Lock()
	rpc.cursor = 12
	rpc.models = []liveOwnerModelItem{
		{Provider: "anthropic", Model: "claude-sonnet-4", Thinking: []string{"low", "medium"}},
		{Provider: "openai", Model: "gpt-5", Thinking: []string{"medium"}},
	}
	rpc.mu.Unlock()

	if err := tt.Click("刷新状态"); err != nil {
		t.Fatalf("click 刷新状态: %v", err)
	}
	ownerWaitFor(t, tt, "connected state with models", func() bool {
		return tt.HasText("可用 2 个") && tt.HasText("已就绪")
	})
	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"anthropic/claude-sonnet-4", "openai/gpt-5", "已启用", "离线草稿、排队与模型校验说明"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in connected state; texts=%q", want, tt.Texts())
		}
	}
}

func TestLiveOwnerNavigationAndBackToSession(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available = true
	rpc.workspace = true

	a := NewApp()
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)
	lc.Refresh()
	ownerWaitFor(t, tt, "owner page ready", func() bool {
		return tt.HasText("模型设置") && tt.HasText("回到当前会话")
	})

	for _, tc := range []struct {
		btn  string
		want int
	}{
		{btn: "模型设置", want: 7},
		{btn: "用量与预算", want: 15},
		{btn: "外观与快捷键", want: prefsPage},
	} {
		ownerClickScrolled(t, tt, tc.btn, 1440, 900)
		if a.Page() != tc.want {
			t.Fatalf("after %s page = %d, want %d", tc.btn, a.Page(), tc.want)
		}
		a.GoTo(ownerPage)
		tt.Frame()
	}

	if err := tt.Click("回到当前会话"); err != nil {
		t.Fatalf("click 回到当前会话: %v", err)
	}
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("after 回到当前会话 page = %d, want 1", a.Page())
	}
}

func TestLiveOwnerNarrow390x480(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available = false
	rpc.reason = "运行时未连接"

	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 390, 480)
	lc.Refresh()
	a.GoTo(ownerPage)

	ownerWaitFor(t, tt, "narrow owner page", func() bool {
		return tt.HasText("仅数据服务") && tt.HasText("刷新状态") && tt.HasText("回到当前会话")
	})
	checkViewClean(t, tt)

	// 向下滚动确认本机配置指引与常用设置按钮均无溢出。
	for i := 0; i < 6; i++ {
		tt.Scroll(ui.Point{X: 195, Y: 280}, 0, 140)
		tt.Frame()
	}
	if !tt.HasText("本机配置指引") || !tt.HasText("模型设置") {
		t.Errorf("narrow scroll did not reveal config/nav sections; texts=%q", tt.Texts())
	}
	checkViewClean(t, tt)
}

func TestLiveOwnerUIThreadConsumptionAndCloseSafety(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available = true

	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	var mainThreadCalls atomic.Int32
	tt := ui.NewTester(func() {
		origPost := ui.Current().Post
		lc.SetPostMain(func(fn func()) {
			origPost(func() {
				mainThreadCalls.Add(1)
				fn()
			})
		})
		a.View()
	}, 1280, 800)
	t.Cleanup(func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	})

	a.GoTo(ownerPage)
	tt.Frame()
	st := liveOwnerStateFor(a, lc)
	st.refresh()

	ownerWaitFor(t, tt, "ui-thread dispatched refresh", func() bool {
		return mainThreadCalls.Load() >= 2 && tt.HasText("无可用模型：发送将被校验拒绝")
	})

	// 关闭后迟到回调不可 panic 或污染状态。
	_ = lc.Close()
	lc.SetPostMain(nil)
	st.fetchCatalog()
	tt.Frame()
}

func TestLiveOwnerRenderScreenshot(t *testing.T) {
	rpc := newFakeOwnerTransport()
	rpc.available = false
	rpc.reason = "未配置原生运行时（仅数据服务在线）"
	rpc.workspace = true

	a := NewApp()
	a.startAt(ownerPage)
	lc := attachLiveClient(a, rpc, t.TempDir())
	tt := liveOwnerTester(t, a, lc, 1440, 900)
	lc.Refresh()

	ownerWaitFor(t, tt, "screenshot owner page ready", func() bool {
		return tt.HasText("仅数据服务") && tt.HasText("本机配置指引")
	})
	checkViewClean(t, tt)

	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_241"))
	if outPath == "" {
		return
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("tt.Image() returned nil")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
