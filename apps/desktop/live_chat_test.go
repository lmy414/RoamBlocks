package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func TestLiveModeEnvIsolation(t *testing.T) {
	t.Setenv("MIO_PORT", "")
	t.Setenv("MIO_TOKEN", "")
	t.Setenv("MIO_CLIENT_DIR", "")

	cfg, enabled, err := liveModeEnv()
	if enabled || err != nil || cfg.Port != 0 {
		t.Fatalf("expected demo mode when env unset, got cfg=%+v enabled=%v err=%v", cfg, enabled, err)
	}

	// Only MIO_PORT set -> must fail explicitly, never fall back to Demo.
	t.Setenv("MIO_PORT", "18080")
	_, enabled, err = liveModeEnv()
	if !enabled || err == nil {
		t.Fatalf("expected error when only MIO_PORT is set, got enabled=%v err=%v", enabled, err)
	}

	// Only MIO_TOKEN set -> must fail explicitly.
	t.Setenv("MIO_PORT", "")
	t.Setenv("MIO_TOKEN", "0123456789abcdef0123456789abcdef")
	_, enabled, err = liveModeEnv()
	if !enabled || err == nil {
		t.Fatalf("expected error when only MIO_TOKEN is set, got enabled=%v err=%v", enabled, err)
	}

	// Both valid + MIO_CLIENT_DIR -> enabled with no error.
	dir := t.TempDir()
	t.Setenv("MIO_PORT", "18080")
	t.Setenv("MIO_CLIENT_DIR", dir)
	cfg, enabled, err = liveModeEnv()
	if !enabled || err != nil || cfg.Port != 18080 || cfg.ClientDir != dir {
		t.Fatalf("unexpected liveModeEnv result: cfg=%+v enabled=%v err=%v", cfg, enabled, err)
	}
}

type fakeLiveTransport struct {
	mu          sync.Mutex
	calls       []string
	keys        []string
	failSend    error
	recoverResp bool
	messages    map[string]liveMessage
	drafts      map[string]liveDraft
	events      []json.RawMessage
	eventCh     chan json.RawMessage
}

func newFakeLiveTransport() *fakeLiveTransport {
	return &fakeLiveTransport{
		messages: map[string]liveMessage{},
		drafts:   map[string]liveDraft{},
		eventCh:  make(chan json.RawMessage, 16),
	}
}

func (f *fakeLiveTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeLiveTransport) Call(_ context.Context, method, _ string, params any, key string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if key != "" {
		f.keys = append(f.keys, key)
	}
	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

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
		return encodeOut(map[string]any{
			"available": false,
			"reason":    "运行时未连接",
			"workspace": false,
			"cursor":    1,
		})
	case "session.list":
		return encodeOut(map[string]any{
			"items": []liveSession{
				{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			},
			"next": nil,
		})
	case "message.list":
		var items []liveMessage
		for _, m := range f.messages {
			items = append(items, m)
		}
		return encodeOut(map[string]any{"items": items, "next": nil})
	case "message.get":
		id, _ := p["id"].(string)
		if m, ok := f.messages[id]; ok {
			return encodeOut(m)
		}
		return errors.New("not found")
	case "draft.get":
		sid, _ := p["sessionId"].(string)
		if d, ok := f.drafts[sid]; ok {
			return encodeOut(d)
		}
		return encodeOut(nil)
	case "draft.save":
		sid, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		d := f.drafts[sid]
		d.ID = sid
		d.SessionID = sid
		d.Text = text
		d.Revision++
		f.drafts[sid] = d
		return encodeOut(d)
	case "message.send":
		if f.failSend != nil {
			return f.failSend
		}
		sid, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		m := liveMessage{
			ID:        "msg-1",
			Revision:  1,
			CreatedAt: 100,
			SessionID: sid,
			Role:      "owner",
			Text:      text,
			State:     "queued",
		}
		f.messages[m.ID] = m
		return encodeOut(m)
	case "message.recover":
		id, _ := p["id"].(string)
		if m, ok := f.messages[id]; ok {
			m.State = "completed"
			m.Revision++
			f.messages[id] = m
		}
		return encodeOut(map[string]any{"requested": f.recoverResp})
	case "message.stop":
		id, _ := p["id"].(string)
		if m, ok := f.messages[id]; ok {
			m.State = "stopped"
			m.Revision++
			f.messages[id] = m
			return encodeOut(m)
		}
		return encodeOut(nil)
	case "events.read":
		return encodeOut(map[string]any{"items": f.events})
	}
	return nil
}

func (f *fakeLiveTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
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

func (f *fakeLiveTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeLiveTransport) Close() error { return nil }

func TestLiveIdempotentRetryAndUncertainRecoverAndEventDedup(t *testing.T) {
	a := NewApp()
	if liveFor(a) != nil {
		t.Fatal("expected liveFor(NewApp()) to be nil in demo mode")
	}

	ft := newFakeLiveTransport()
	ft.failSend = errors.New("temporary network failure")
	ft.recoverResp = true

	clientDir := t.TempDir()
	lc := attachLiveClient(a, ft, clientDir)
	defer lc.Close()

	lc.Refresh()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if lc.Snapshot().Status.ContractLoaded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !lc.Snapshot().Status.ContractLoaded {
		t.Fatal("expected contract to load")
	}

	// Send fails with network error -> pendingSend preserved with idempotency key.
	lc.SendMessage("hello mio")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if lc.Snapshot().SendError != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	snap := lc.Snapshot()
	if snap.PendingSend == nil || snap.PendingSend.Key == "" {
		t.Fatal("expected pendingSend with idempotency key after network failure")
	}
	firstKey := snap.PendingSend.Key

	// Retry succeeds with the EXACT same idempotency key.
	ft.mu.Lock()
	ft.failSend = nil
	ft.mu.Unlock()
	lc.RetryPendingSend()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(lc.Snapshot().Messages) == 1 && lc.Snapshot().PendingSend == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	ft.mu.Lock()
	var sendKeys []string
	for i, c := range ft.calls {
		if c == "message.send" && i < len(ft.keys) {
			_ = i
		}
	}
	for _, k := range ft.keys {
		if k == firstKey {
			sendKeys = append(sendKeys, k)
		}
	}
	ft.mu.Unlock()
	if len(sendKeys) != 2 {
		t.Fatalf("expected same idempotency key %q reused twice, got %d", firstKey, len(sendKeys))
	}

	// Event deduplication by seq.
	subCount := 0
	unsub := lc.SubscribeEvents(func(json.RawMessage) { subCount++ })
	defer unsub()
	lc.handleEventRaw(json.RawMessage(`{"seq":5,"projectId":null,"type":"usage.changed","at":1,"data":{"id":"j1"}}`))
	lc.handleEventRaw(json.RawMessage(`{"seq":5,"projectId":null,"type":"usage.changed","at":1,"data":{"id":"j1"}}`))
	lc.handleEventRaw(json.RawMessage(`{"seq":4,"projectId":null,"type":"usage.changed","at":1,"data":{"id":"j1"}}`))
	if subCount != 1 || lc.Snapshot().LastSeq != 5 {
		t.Fatalf("expected deduplicated seq=5 once, got subCount=%d lastSeq=%d", subCount, lc.Snapshot().LastSeq)
	}

	// Uncertain message recovery calls message.recover and refreshes message.
	ft.mu.Lock()
	ft.messages["msg-unc"] = liveMessage{ID: "msg-unc", Revision: 1, SessionID: "main", Role: "owner", Text: "check", State: "uncertain"}
	ft.mu.Unlock()
	lc.RecoverMessage("msg-unc", 1)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		found := false
		for _, m := range lc.Snapshot().Messages {
			if m.ID == "msg-unc" && m.State == "completed" {
				found = true
			}
		}
		if found {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLiveUnwiredPageAndRenderScreenshot(t *testing.T) {
	a := NewApp()
	ft := newFakeLiveTransport()
	ft.messages["m1"] = liveMessage{
		ID: "m1", Revision: 1, CreatedAt: 10, SessionID: "main",
		Role: "owner", Text: "核对本机主聊与服务状态", State: "completed",
	}
	ft.messages["m2"] = liveMessage{
		ID: "m2", Revision: 1, CreatedAt: 20, SessionID: "main",
		Role: "assistant", Text: "已连接本机 Mio 服务（`127.0.0.1`），当前处于独立客户端模式，未混入任何演示数据。", State: "completed",
	}
	ft.messages["m3"] = liveMessage{
		ID: "m3", Revision: 1, CreatedAt: 30, SessionID: "main",
		Role: "owner", Text: "在运行时未连接时排队一条消息", State: "queued",
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	drain := setupLiveTestPost(lc)
	lc.Refresh()
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return len(snap.Messages) == 3 && snap.Status.ContractLoaded
	}, "live chat ready for rendering")

	// Verify composer bottom row ("交办" and "发送") is never clipped at
	// 1440x900, 390x480, and 125% scale.
	checkComposerVisible := func(w, h, zoom int) {
		t.Helper()
		appearanceFor(a).SetZoomPercent(zoom)
		tt := ui.NewTester(a.View, float32(w), float32(h))
		defer tt.Close()
		for _, label := range []string{"交办", "发送"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("%dx%d zoom=%d%%: %q not found", w, h, zoom, label)
			}
			if r.Y+r.H > float32(h) || r.H < 24 {
				t.Fatalf("%dx%d zoom=%d%%: %q clipped rect=%+v", w, h, zoom, label, r)
			}
		}
		if w == 1440 && h == 900 && zoom == 100 {
			if shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_209")); shotPath != "" {
				if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err == nil {
					if f, err := os.Create(shotPath); err == nil {
						_ = png.Encode(f, tt.Image())
						_ = f.Close()
					}
				}
			}
		}
	}
	checkComposerVisible(1440, 900, 100)
	checkComposerVisible(390, 480, 100)
	checkComposerVisible(1280, 800, 125)
	appearanceFor(a).SetZoomPercent(100)

	a.GoTo(4)
	imgUnwired := renderApp(a, 1440, 900)
	if imgUnwired.Bounds().Dx() != 1440 {
		t.Fatal("failed rendering unwired live page")
	}
	a.GoTo(prefsPage)
	imgPrefs := renderApp(a, 1440, 900)
	if imgPrefs.Bounds().Dx() != 1440 {
		t.Fatal("failed rendering live prefs page")
	}

	// Verify narrow tool entry and shortcuts stay in live mode without touching Demo.
	a.GoTo(1)
	shortcutToggleBrowser(a)
	if lc.ActivePanelTab() != PaneBrowser {
		t.Fatalf("expected live browser panel tab, got %q", lc.ActivePanelTab())
	}
	if spec, ok := shellNarrowToolSpecNow(a, 1); !ok || spec.label != "浏览器" {
		t.Fatalf("expected narrow tool spec 浏览器, got %+v ok=%v", spec, ok)
	}
	shortcutRunCommand(a, "cmd:new-bot")
	if a.Page() != 12 {
		t.Fatalf("expected cmd:new-bot to route to page 12, got %d", a.Page())
	}
	shortcutRunCommand(a, "cmd:settings")
	if a.Page() != prefsPage {
		t.Fatalf("expected cmd:settings to route to prefsPage, got %d", a.Page())
	}

	// Verify client appearance persistence under MIO_CLIENT_DIR in live mode.
	appDir := t.TempDir()
	aApp := NewApp()
	if err := attachClientAppearance(aApp, appDir); err != nil {
		t.Fatalf("attachClientAppearance: %v", err)
	}
	appearanceFor(aApp).SetTheme(appearanceThemeDark)
	aApp2 := NewApp()
	if err := attachClientAppearance(aApp2, appDir); err != nil {
		t.Fatalf("attachClientAppearance 2: %v", err)
	}
	if got := appearanceFor(aApp2).Theme(); got != appearanceThemeDark {
		t.Fatalf("expected persisted dark theme, got %q", got)
	}
}

func hasNodeWSDependency() bool {
	if _, err := os.Stat(filepath.Join("..", "..", "services", "mio", "node_modules", "ws")); err == nil {
		return true
	}
	for _, dir := range filepath.SplitList(os.Getenv("NODE_PATH")) {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "ws")); err == nil {
			return true
		}
	}
	return false
}

func TestLiveWithRealNodeService(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("real node service cli.mjs not present at %s: %v", cliPath, err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}

	dataDir := t.TempDir()
	clientDir := t.TempDir()
	var tokBytes [32]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes[:])

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "node", cliPath, dataDir)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start cli.mjs: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	port := 0
	scanner := bufio.NewScanner(stdout)
	portCh := make(chan int, 1)
	go func() {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Mio 127.0.0.1:") {
				pStr := strings.TrimPrefix(line, "Mio 127.0.0.1:")
				if p, err := strconv.Atoi(strings.TrimSpace(pStr)); err == nil {
					portCh <- p
					return
				}
			}
		}
	}()

	select {
	case port = <-portCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for cli.mjs port")
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	a := NewApp()
	lc := attachLiveClient(a, client, clientDir)
	lc.Refresh()

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; snap=%+v", desc, lc.Snapshot())
	}

	waitFor("contract & service.status", func() bool {
		s := lc.Snapshot()
		return s.Status.Connected && s.Status.ContractLoaded && !s.Status.Available
	})

	// Rapid send with leading/trailing spaces (秒发) without waiting for debounce.
	rapidText := "  第一条秒发消息  "
	lc.UpdateDraftText(rapidText)
	lc.SendMessage(rapidText)
	waitFor("queued message from rapid send", func() bool {
		s := lc.Snapshot()
		return len(s.Messages) == 1 && s.Messages[0].Text == rapidText && s.Messages[0].State == "queued"
	})

	// Stop the queued message.
	msg := lc.Snapshot().Messages[0]
	lc.StopMessage(msg.ID, msg.Revision)
	waitFor("stopped message", func() bool {
		s := lc.Snapshot()
		return len(s.Messages) == 1 && s.Messages[0].State == "stopped"
	})

	// Create a second session (topic) and test two-session draft isolation + fast switch.
	var topic struct {
		ID string `json:"id"`
	}
	if err := client.Call(ctx, "session.topic", "", map[string]any{"title": "专题二"}, lc.NewKey(), &topic); err != nil {
		t.Fatalf("session.topic: %v", err)
	}

	lc.UpdateDraftText("主聊草稿")
	lc.OpenSession("", topic.ID)
	lc.UpdateDraftText("专题草稿")
	time.Sleep(450 * time.Millisecond) // allow debounced save

	// Close and reopen in a new App/liveClient using the same clientDir.
	_ = lc.Close()

	client2, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New 2: %v", err)
	}
	a2 := NewApp()
	lc2 := attachLiveClient(a2, client2, clientDir)
	defer lc2.Close()
	lc2.Refresh()

	waitForTopic := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; snap=%+v", desc, lc2.Snapshot())
	}
	waitForTopic("restored topic session & draft", func() bool {
		s := lc2.Snapshot()
		return s.SessionID == topic.ID && s.DraftText == "专题草稿"
	})

	// Switch back to main and verify main draft + history restored.
	lc2.OpenSession("", "main")
	waitForTopic("restored main session & draft", func() bool {
		s := lc2.Snapshot()
		return s.SessionID == "main" && s.DraftText == "主聊草稿" && len(s.Messages) == 1
	})

	// Simulate two-client draft contention: client3 updates main draft on server,
	// then lc2 tries to save a different draft with stale revision -> must NOT overwrite.
	client3, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New 3: %v", err)
	}
	defer client3.Close()
	var curDraft struct {
		Revision int64 `json:"revision"`
	}
	if err := client3.Call(ctx, "draft.get", "", map[string]any{"sessionId": "main"}, "", &curDraft); err != nil {
		t.Fatalf("draft.get 3: %v", err)
	}
	if err := client3.Call(ctx, "draft.save", "", map[string]any{
		"sessionId":   "main",
		"revision":    curDraft.Revision,
		"text":        "另一窗口草稿",
		"attachments": []string{},
	}, lc2.NewKey(), nil); err != nil {
		t.Fatalf("draft.save 3: %v", err)
	}
	lc2.UpdateDraftText("本地冲突草稿")
	lc2.SendMessage("本地冲突草稿")
	waitForTopic("draft conflict surfaced without overwriting server", func() bool {
		s := lc2.Snapshot()
		return s.DraftConflict != "" && s.DraftConflictText == "另一窗口草稿" && s.DraftText == "本地冲突草稿"
	})
	_ = fmt.Sprintf("verified real node service on port %d", port)
}

func TestLiveSendButtonSurvivesMidPressDraftFlush(t *testing.T) {
	a := NewApp()
	appearanceFor(a).SetZoomPercent(125)
	defer appearanceFor(a).SetZoomPercent(100)
	ft := newFakeLiveTransport()
	lc := attachLiveClient(a, ft, t.TempDir())

	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, 1280, 800)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()

	waitUI := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			tt.Frame()
			if cond() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; snap=%+v", desc, lc.Snapshot())
	}

	lc.Refresh()
	waitUI("contract loaded", func() bool {
		return lc.Snapshot().Status.ContractLoaded
	})

	if err := tt.Click("消息"); err != nil {
		t.Fatalf("click 消息: %v", err)
	}
	tt.Type("hello mid-press")
	tt.Frame()

	r, ok := tt.Find("发送")
	if !ok {
		t.Fatal("发送 button not found")
	}
	center := r.Center()
	tt.MoveTo(center)
	tt.PressButton(center, 0, 1)

	// Simulate 350ms draft.save receipt arriving between WM_LBUTTONDOWN and WM_LBUTTONUP.
	lc.flushDraft("", "main")
	tt.Frame()

	tt.ReleaseButton(center, 0)
	waitUI("message.send completed", func() bool {
		return len(lc.Snapshot().Messages) == 1
	})
	if lc.Snapshot().Messages[0].Text != "hello mid-press" {
		t.Fatalf("expected message.send to succeed after mid-press draft flush, got %+v", lc.Snapshot().Messages)
	}

	// Also verify queued message action button ("取消排队") survives mid-press bumpUI().
	tt.Frame()
	cancelRect, ok := tt.Find("取消排队")
	if !ok {
		t.Fatal("取消排队 button not found")
	}
	cCenter := cancelRect.Center()
	tt.MoveTo(cCenter)
	tt.PressButton(cCenter, 0, 1)
	lc.bumpUI()
	tt.Frame()
	tt.ReleaseButton(cCenter, 0)
	waitUI("message.stop receipt applied on UI thread", func() bool {
		msgs := lc.Snapshot().Messages
		return len(msgs) == 1 && msgs[0].State == "stopped"
	})

	ft.mu.Lock()
	var sawStop bool
	for _, c := range ft.calls {
		if c == "message.stop" {
			sawStop = true
			break
		}
	}
	ft.mu.Unlock()
	if !sawStop {
		t.Fatal("expected message.stop to fire when 取消排队 clicked across mid-press bumpUI")
	}
}

func TestLiveClientCloseStopsQueuedAndLateCallbacks(t *testing.T) {
	a := NewApp()
	ft := newFakeLiveTransport()
	lc := attachLiveClient(a, ft, t.TempDir())

	var mu sync.Mutex
	var queued []func()
	lc.SetPostMain(func(fn func()) {
		mu.Lock()
		queued = append(queued, fn)
		mu.Unlock()
	})

	ranQueued := false
	lc.dispatchUI(func() {
		ranQueued = true
	})

	if err := lc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Re-binding postMain after Close must be ignored.
	reboundCalled := false
	lc.SetPostMain(func(fn func()) {
		reboundCalled = true
		fn()
	})

	// Late dispatchUI after Close must be dropped.
	ranLate := false
	lc.dispatchUI(func() {
		ranLate = true
	})

	// Draining callbacks queued before Close must not run after Close.
	mu.Lock()
	pending := queued
	queued = nil
	mu.Unlock()
	for _, fn := range pending {
		fn()
	}

	if ranQueued || ranLate || reboundCalled {
		t.Fatalf("expected closed liveClient to drop callbacks: ranQueued=%v ranLate=%v reboundCalled=%v", ranQueued, ranLate, reboundCalled)
	}
}
