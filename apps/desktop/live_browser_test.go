package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func makeTestJPEGBase64(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	// Draw a crisp inner border & header bar so screenshot looks realistic.
	for x := 0; x < w; x++ {
		for y := 0; y < 36 && y < h; y++ {
			img.SetRGBA(x, y, color.RGBA{32, 34, 42, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

const browserConfirmationContract = `{"methods":{"project.pickRoot":{},"workspace.browser.open":{"params":{"properties":{"confirmOrigin":{"type":"boolean","enum":[true]}}}}}}`

type fakeBrowserTransport struct {
	mu                sync.Mutex
	calls             []string
	inputs            []liveBrowserInputEvent
	tabs              map[string]liveBrowserTab
	order             []string
	nextID            int
	streamCalls       atomic.Int32
	streamCh          chan json.RawMessage
	dropFirst         atomic.Bool
	busyFail          bool
	inFlight          atomic.Int32
	eventsCh          chan json.RawMessage
	requireOrigin     bool
	invalidDirectory  bool
	project           liveProject
	openConfirmations []bool
}

func newFakeBrowserTransport() *fakeBrowserTransport {
	return &fakeBrowserTransport{
		tabs:     map[string]liveBrowserTab{},
		streamCh: make(chan json.RawMessage, 32),
		eventsCh: make(chan json.RawMessage, 16),
	}
}

func (f *fakeBrowserTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeBrowserTransport) Call(_ context.Context, method, projectID string, params any, _ string, out any) error {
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

	if method == "workspace.browser.input" {
		if f.busyFail && f.inFlight.Add(1) > 1 {
			f.inFlight.Add(-1)
			return &miosvc.Error{Code: "CONFLICT", Message: "busy"}
		}
		if f.busyFail {
			time.Sleep(10 * time.Millisecond)
			f.inFlight.Add(-1)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)

	switch method {
	case "service.status":
		return encodeOut(map[string]any{
			"available": true,
			"workspace": true,
			"cursor":    1,
		})
	case "session.list":
		if projectID != "" && projectID == f.project.ID {
			return encodeOut(map[string]any{"items": []liveSession{
				{ID: "session", ProjectID: &projectID, Title: f.project.BotName, Role: "main", Revision: 1},
			}})
		}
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
	case "project.get":
		return encodeOut(f.project)
	case "project.list":
		items := []liveProject{}
		if f.project.ID != "" {
			items = append(items, f.project)
		}
		return encodeOut(map[string]any{"items": items})
	case "workspace.browser.list":
		if f.invalidDirectory {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "目录授权失效"}
		}
		if projectID == "" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "no project"}
		}
		list := make([]liveBrowserTab, 0, len(f.order))
		for _, id := range f.order {
			if tab, ok := f.tabs[id]; ok {
				list = append(list, tab)
			}
		}
		return encodeOut(list)
	case "workspace.browser.open":
		confirmed, _ := p["confirmOrigin"].(bool)
		f.openConfirmations = append(f.openConfirmations, confirmed)
		if f.invalidDirectory {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "目录授权失效"}
		}
		if f.requireOrigin && !confirmed {
			return &miosvc.Error{Code: "UNAVAILABLE", Message: "browser not available"}
		}
		f.nextID++
		id := fmt.Sprintf("tab-%d", f.nextID)
		u, _ := p["url"].(string)
		w := int(p["width"].(float64))
		h := int(p["height"].(float64))
		tab := liveBrowserTab{ID: id, URL: u, Width: w, Height: h, Seq: 1}
		f.tabs[id] = tab
		f.order = append(f.order, id)
		return encodeOut(tab)
	case "workspace.browser.navigate":
		id, _ := p["id"].(string)
		tab, ok := f.tabs[id]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
		}
		act, _ := p["action"].(string)
		if act == "goto" {
			tab.URL, _ = p["url"].(string)
		}
		tab.Seq++
		f.tabs[id] = tab
		return encodeOut(tab)
	case "workspace.browser.resize":
		id, _ := p["id"].(string)
		tab, ok := f.tabs[id]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
		}
		tab.Width = int(p["width"].(float64))
		tab.Height = int(p["height"].(float64))
		tab.Seq++
		f.tabs[id] = tab
		return encodeOut(tab)
	case "workspace.browser.close":
		id, _ := p["id"].(string)
		delete(f.tabs, id)
		return encodeOut(map[string]any{"ok": true})
	case "workspace.browser.input":
		id, _ := p["id"].(string)
		if _, ok := f.tabs[id]; !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
		}
		b, _ := json.Marshal(p["input"])
		var ev liveBrowserInputEvent
		_ = json.Unmarshal(b, &ev)
		f.inputs = append(f.inputs, ev)
		return encodeOut(map[string]any{"ok": true})
	}
	return encodeOut(map[string]any{})
}

func (f *fakeBrowserTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw := <-f.eventsCh:
			if err := onEvent(raw); err != nil {
				return err
			}
		}
	}
}

func (f *fakeBrowserTransport) Stream(ctx context.Context, method, _ string, _ any, onEvent func(json.RawMessage) error) error {
	if method != "workspace.browser.frames" {
		return errors.New("unexpected stream method")
	}
	callNum := f.streamCalls.Add(1)
	if callNum == 1 && f.dropFirst.Load() {
		return errors.New("simulated disconnect")
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw := <-f.streamCh:
			if err := onEvent(raw); err != nil {
				return err
			}
		}
	}
}

func (f *fakeBrowserTransport) Close() error { return nil }

func TestLiveBrowserCoordinateAndKeyMapping(t *testing.T) {
	// 400x400 box showing 1280x720 frame via Fit(Contain):
	// scale = 400/1280 = 0.3125, drawH = 225, offY = 87.5.
	if _, _, ok := liveBrowserMapPoint(200, 10, 400, 400, 1280, 720, false); ok {
		t.Fatal("expected point in letterbox margin to be ignored when clamp=false")
	}
	x, y, ok := liveBrowserMapPoint(200, 10, 400, 400, 1280, 720, true)
	if !ok || x != 640 || y != 0 {
		t.Fatalf("expected clamped top margin (640,0), got (%d,%d) ok=%v", x, y, ok)
	}
	x, y, ok = liveBrowserMapPoint(200, 200, 400, 400, 1280, 720, false)
	if !ok || x != 640 || y != 360 {
		t.Fatalf("expected center (640,360), got (%d,%d) ok=%v", x, y, ok)
	}
	x, y, ok = liveBrowserMapPoint(400, 312.5, 400, 400, 1280, 720, true)
	if !ok || x != 1279 || y != 719 {
		t.Fatalf("expected clamped bottom-right (1279,719), got (%d,%d) ok=%v", x, y, ok)
	}

	for _, box := range []struct{ w, h float32 }{{328, 620}, {720, 620}, {1200, 530}} {
		x, y, ok := liveBrowserMapPoint(box.w/2, box.h/2, box.w, box.h, 1280, 720, false)
		if !ok || x != 640 || y != 360 {
			t.Fatalf("viewport center for %+v maps to (%d,%d), ok=%v", box, x, y, ok)
		}
	}

	if mods := liveBrowserModifiers(ui.Alt | ui.Ctrl | ui.Super | ui.Shift); mods != 15 {
		t.Fatalf("expected modifiers=15, got %d", mods)
	}
	k, code, kc, txt, ok := liveBrowserKeyPayload(ui.KeyEvent{Key: ui.KeyEnter}, true)
	if !ok || k != "Enter" || code != "Enter" || kc != 13 || txt != "\r" {
		t.Fatalf("unexpected Enter payload: %q %q %d %q %v", k, code, kc, txt, ok)
	}
	k, code, kc, txt, ok = liveBrowserKeyPayload(ui.KeyEvent{Key: ui.KeyA}, true)
	if !ok || k != "a" || code != "KeyA" || kc != 65 || txt != "" {
		t.Fatalf("unexpected KeyA payload (TextClient handles text): %q %q %d %q %v", k, code, kc, txt, ok)
	}
}

func TestLiveBrowserLatestFrameAndReconnect(t *testing.T) {
	ft := newFakeBrowserTransport()
	ft.dropFirst.Store(true)

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	// Switch to authorized project.
	lc.OpenSession("proj-1", "sess-1")
	st := liveBrowserStateFor(a)
	st.ensureMounted(lc)
	defer st.unmount()
	waitBrowserList(t, st)

	// Open a tab.
	st.OpenTab(lc, "http://127.0.0.1:5173/", 800, 600)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ft.streamCalls.Load() >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if ft.streamCalls.Load() < 2 {
		t.Fatalf("expected stream to reconnect after initial drop, calls=%d", ft.streamCalls.Load())
	}

	// Send 3 frames rapidly; verify latest frame wins and seq is monotonic.
	jpeg1 := makeTestJPEGBase64(t, 320, 200, color.RGBA{200, 40, 40, 255})
	jpeg2 := makeTestJPEGBase64(t, 320, 200, color.RGBA{40, 200, 40, 255})
	jpeg3 := makeTestJPEGBase64(t, 320, 200, color.RGBA{40, 80, 220, 255})

	tab, _ := st.activeTab()
	for idx, data := range []string{jpeg1, jpeg2, jpeg3} {
		b, _ := json.Marshal(liveBrowserFrameEvent{
			Type:   "frame",
			ID:     tab.ID,
			Seq:    int64(idx + 2),
			URL:    "http://127.0.0.1:5173/live",
			Width:  320,
			Height: 200,
			Format: "jpeg",
			Data:   data,
		})
		ft.streamCh <- b
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, ok := st.activeTab()
		if ok && cur.Seq == 4 && st.frameSig.Peek() != nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cur, ok := st.activeTab()
	if !ok || cur.Seq != 4 || cur.URL != "http://127.0.0.1:5173/live" {
		t.Fatalf("expected latest frame seq=4, got %+v ok=%v", cur, ok)
	}

	// Closed event removes the tab.
	closedBytes, _ := json.Marshal(liveBrowserFrameEvent{Type: "closed", ID: tab.ID, Seq: 5})
	ft.streamCh <- closedBytes
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := st.activeTab(); !ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, ok := st.activeTab(); ok {
		t.Fatal("expected tab to be removed after closed frame event")
	}
}

func TestLiveBrowserPanelUIAndCapture(t *testing.T) {
	ft := newFakeBrowserTransport()
	ft.busyFail = true

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	lc.SetActivePanelTab(PaneBrowser)

	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, 1440, 900)
	defer tt.Close()

	// Private session (no project) -> browser disabled.
	if !tt.HasText("浏览器仅在授权项目下可用") {
		t.Fatal("expected disabled browser notice in private session")
	}

	// #243 resets the tool to history when the project changes.
	lc.OpenSession("proj-1", "sess-1")
	tt.Frame()
	if lc.ActivePanelTab() != PaneHistory {
		t.Fatal("project switch did not reset right pane to history")
	}
	if err := tt.Click("浏览器"); err != nil {
		t.Fatalf("click browser tool tab: %v", err)
	}
	st := liveBrowserStateFor(a)

	waitUI := func(cond func() bool) {
		t.Helper()
		dl := time.Now().Add(3 * time.Second)
		for time.Now().Before(dl) {
			tt.Frame()
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatal("timed out waiting for UI condition")
	}

	waitUI(func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.mounted && !st.loading
	})
	if err := tt.Focus("浏览器地址栏"); err != nil {
		t.Fatal(err)
	}
	tt.Type("127.0.0.1:5173/dashboard")
	tt.Key(0, ui.KeyEnter)
	waitUI(func() bool {
		_, ok := st.activeTab()
		_, hasView := tt.AccessNamed("实时浏览器画面")
		return ok && hasView
	})

	// Push a realistic JPEG frame for rendering and optional capture.
	tab, _ := st.activeTab()
	frameB64 := makeTestJPEGBase64(t, 640, 360, color.RGBA{26, 28, 36, 255})
	b, _ := json.Marshal(liveBrowserFrameEvent{
		Type:   "frame",
		ID:     tab.ID,
		Seq:    2,
		URL:    "http://127.0.0.1:5173/dashboard",
		Width:  640,
		Height: 360,
		Format: "jpeg",
		Data:   frameB64,
	})
	ft.streamCh <- b
	waitUI(func() bool { return st.frameSig.Peek() != nil && tt.HasText("已连接") })

	// Click & type & IME compose on the viewport; verify serialized input without CONFLICT.
	if err := tt.Click("实时浏览器画面"); err != nil {
		t.Fatalf("click viewport: %v", err)
	}
	tt.Type("hi")
	tt.Compose("中𠮷", 2)
	tt.Type("中文")
	tt.Key(0, ui.KeyEnter)

	waitUI(func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return len(ft.inputs) >= 7
	})
	ft.mu.Lock()
	sawCompose, sawCommit := false, false
	for _, ev := range ft.inputs {
		sawCompose = sawCompose || ev.Type == "composition" && ev.Text == "中𠮷" && ev.Start == 3 && ev.End == 3
		sawCommit = sawCommit || ev.Type == "commit" && ev.Text == "中文"
	}
	ft.mu.Unlock()
	if !sawCompose || !sawCommit {
		t.Fatalf("composition/commit missing: %v/%v", sawCompose, sawCommit)
	}

	// Optional native screenshot capture for PR documentation.
	if outPath := os.Getenv("MIO_CAPTURE_225"); outPath != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("mkdir capture dir: %v", err)
		}
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create capture file: %v", err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatalf("encode png: %v", err)
		}
		_ = f.Close()
	}

	// Switch to mobile viewport and full-screen overlay, then close with Esc.
	if err := tt.Click("手机视口"); err != nil {
		t.Fatalf("click mobile viewport: %v", err)
	}
	waitUI(func() bool {
		w, h := st.viewportDims()
		return w == liveBrowserMobileWidth && h == liveBrowserMobileHeight
	})
	if err := tt.Click("全宽打开"); err != nil {
		t.Fatalf("click full open: %v", err)
	}
	waitUI(func() bool { return tt.HasText("实时浏览器 · 全宽视图") })
	tt.Key(0, ui.KeyEscape)
	waitUI(func() bool { return !tt.HasText("实时浏览器 · 全宽视图") })

	// Check out-of-scope state disappears and the next project starts with a clean address field.
	lc.OpenSession("proj-2", "sess-2")
	tt.Frame()
	if lc.ActivePanelTab() != PaneHistory || st.frameSig.Peek() != nil {
		t.Fatal("project switch left a previous-project browser frame or tool selected")
	}
	// This test transport has a flat tab store. Empty it to model the new scope's
	// empty server-side workspace; project authorization is covered by the real API.
	ft.mu.Lock()
	clear(ft.tabs)
	ft.mu.Unlock()
	if err := tt.Click("浏览器"); err != nil {
		t.Fatal(err)
	}
	waitUI(func() bool { return tt.HasText("暂无浏览器标签") })
	if st.urlInput.Peek() != "" {
		t.Fatal("previous-project URL leaked into the next project")
	}
}

func TestLiveBrowserWithRealNodeAndChromium(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("cli.mjs not found: %v", err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}
	browserExe := strings.TrimSpace(os.Getenv("MIO_BROWSER"))
	if browserExe == "" {
		t.Skip("set MIO_BROWSER to an isolated headless Chromium executable")
	}
	if _, err := os.Stat(browserExe); err != nil {
		t.Fatal("configured isolated Chromium executable unavailable")
	}

	// Local synthetic loopback HTTP server.
	var clickCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/clicked" {
			clickCount.Add(1)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body style="margin:0;background:#1e293b;color:#fff">`+
			`<button id="btn" style="width:200px;height:80px" onclick="fetch('/clicked')">Click</button>`+
			`</body></html>`)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	clientDir := t.TempDir()
	var tokBytes [32]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes[:])

	startNode := func(configPath string) (*exec.Cmd, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		t.Cleanup(cancel)
		args := []string{cliPath, dataDir}
		if configPath != "" {
			args = append(args, configPath)
		}
		cmd := exec.CommandContext(ctx, "node", args...)
		cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("start cli.mjs: %v", err)
		}
		portCh := make(chan int, 1)
		go func() {
			sc := bufio.NewScanner(stdout)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "Mio 127.0.0.1:") {
					p, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Mio 127.0.0.1:")))
					if p > 0 {
						portCh <- p
						return
					}
				}
			}
		}()
		select {
		case p := <-portCh:
			return cmd, p
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			t.Fatal("timed out waiting for cli.mjs port")
			return nil, 0
		}
	}

	// A legacy project with a fixed origin does not require a directory.
	cmd1, port1 := startNode("")
	c1, err := miosvc.New(port1, token)
	if err != nil {
		t.Fatal(err)
	}
	var proj struct {
		ID string `json:"id"`
	}
	if err := c1.Call(context.Background(), "project.create", "", map[string]any{
		"name":        "BrowserTest",
		"botName":     "Bot",
		"permissions": []string{"workspace.browser"},
		"loops":       map[string]bool{"development": true, "collection": false, "improvement": true},
		"reviewMode":  "automatic",
		"maxReworks":  1,
	}, miosvc.NewKey(), &proj); err != nil {
		_ = cmd1.Process.Kill()
		t.Fatalf("project.create: %v", err)
	}
	_ = c1.Close()
	_ = cmd1.Process.Kill()
	_ = cmd1.Wait()

	// Step 2: Start cli.mjs with workspace + isolated Chromium config.
	cfgPath := filepath.Join(t.TempDir(), "mio.config.json")
	cfgBytes, _ := json.Marshal(map[string]any{
		"workspace": true,
		"browser": map[string]any{
			"executable": browserExe,
			"origins": map[string][]string{
				proj.ID: {srv.URL},
			},
		},
	})
	if err := os.WriteFile(cfgPath, cfgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd2, port2 := startNode(cfgPath)
	defer func() {
		_ = cmd2.Process.Kill()
		_ = cmd2.Wait()
	}()
	c2, err := miosvc.New(port2, token)
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	lc := attachLiveClient(a, c2, clientDir)
	defer lc.Close()
	lc.OpenSession(proj.ID, "main")

	st := liveBrowserStateFor(a)
	st.ensureMounted(lc)
	defer st.unmount()
	waitBrowserList(t, st)

	st.OpenTab(lc, srv.URL+"/", 640, 400)

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(15 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	waitFor("first live JPEG frame from Chromium", func() bool {
		return st.frameSig.Peek() != nil
	})

	// Send real click on the left edge of the 200x80 button.
	btns := 1
	st.enqueueInput(lc, liveBrowserInputEvent{
		Type:       "down",
		X:          0,
		Y:          30,
		Button:     "left",
		Buttons:    &btns,
		ClickCount: 1,
	})
	btns0 := 0
	st.enqueueInput(lc, liveBrowserInputEvent{
		Type:       "up",
		X:          0,
		Y:          30,
		Button:     "left",
		Buttons:    &btns0,
		ClickCount: 1,
	})
	waitFor("synthetic server /clicked", func() bool {
		return clickCount.Load() >= 1
	})

	// Resize viewport and close tab.
	st.Resize(lc, 480, 320)
	waitFor("resized Chromium JPEG 480x320", func() bool {
		bmp, ok := st.frameSig.Peek().(*ui.Bitmap)
		if !ok {
			return false
		}
		w, h := bmp.Size()
		return w == 480 && h == 320
	})
	tab, ok := st.activeTab()
	if !ok {
		t.Fatal("expected active tab before close")
	}
	st.CloseTab(lc, tab.ID)
	waitFor("tab closed", func() bool {
		_, ok := st.activeTab()
		return !ok
	})
}

func waitBrowserList(t *testing.T, st *liveBrowserState) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st.mu.Lock()
		loading, msg := st.loading, st.errText
		st.mu.Unlock()
		if !loading {
			if msg != "" {
				t.Fatal(msg)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("browser list timed out")
}

func TestLiveBrowserInputRequiredFields(t *testing.T) {
	for _, tc := range []struct {
		ev   liveBrowserInputEvent
		want string
	}{
		{liveBrowserInputEvent{Type: "move"}, `{"type":"move","x":0,"y":0}`},
		{liveBrowserInputEvent{Type: "wheel", DeltaY: 180}, `{"type":"wheel","x":0,"y":0,"deltaX":0,"deltaY":180}`},
		{liveBrowserInputEvent{Type: "composition"}, `{"type":"composition","text":"","start":0,"end":0}`},
	} {
		data, err := json.Marshal(tc.ev)
		if err != nil || string(data) != tc.want {
			t.Errorf("%s: %s (%v), want %s", tc.ev.Type, data, err, tc.want)
		}
	}
}

func TestLiveBrowserOriginConfirmation(t *testing.T) {
	for _, tc := range []struct{ name, contract string }{
		{"legacy", `{"methods":{}}`},
		{"contradictory", strings.Replace(browserConfirmationContract, `"type":"boolean"`, `"type":"string"`, 1)},
		{"unmanaged", strings.Replace(browserConfirmationContract, `"project.pickRoot":{},`, "", 1)},
		{"boolean", browserConfirmationContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ft := newFakeBrowserTransport()
			ft.requireOrigin = true
			ft.project = liveProject{ID: "project", State: "active", Roots: []string{t.TempDir()}, Permissions: []string{"workspace.browser"}}
			a := NewApp()
			lc := attachLiveClient(a, ft, t.TempDir())
			defer lc.Close()
			lc.contract = json.RawMessage(tc.contract)
			lc.OpenSession("project", "session")
			lc.SetActivePanelTab(PaneBrowser)
			drain := setupLiveTestPost(lc)
			tt := ui.NewTester(a.View, 1440, 900)
			defer tt.Close()
			st := liveBrowserStateFor(a)
			wait := func(done func() bool) {
				t.Helper()
				deadline := time.Now().Add(4 * time.Second)
				for time.Now().Before(deadline) {
					drain()
					tt.Frame()
					if done() {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("browser state timeout")
			}
			submit := func(address string) {
				t.Helper()
				if err := tt.Focus("浏览器地址栏"); err != nil {
					t.Fatal(err)
				}
				tt.Key(ui.Ctrl, ui.KeyA)
				tt.Type(address)
				tt.Key(0, ui.KeyEnter)
			}
			checkCalls := func(want ...bool) {
				t.Helper()
				ft.mu.Lock()
				defer ft.mu.Unlock()
				if fmt.Sprint(ft.openConfirmations) != fmt.Sprint(want) {
					t.Fatalf("confirmOrigin flags %v, want %v", ft.openConfirmations, want)
				}
			}
			wait(func() bool { return !st.loading })
			for _, rejected := range []string{"http://192.0.2.1:5173/local", "http://user@127.0.0.1:5173/local"} {
				submit(rejected)
				checkCalls()
				if _, ok := tt.AccessNamed("授权并打开"); ok {
					t.Fatal("invalid loopback address offered for confirmation")
				}
			}
			submit("http://127.0.0.1:5173/local")
			wait(func() bool { return !st.loading && (st.errText != "" || st.originRequest.Peek() != nil) })
			checkCalls(false)
			if tc.name != "boolean" {
				if _, ok := tt.AccessNamed("授权并打开"); ok {
					t.Fatal("old service shouldn't show confirmation")
				}
				return
			}
			if err := tt.Click("取消"); err != nil {
				t.Fatal(err)
			}
			wait(func() bool { _, ok := tt.AccessNamed("授权并打开"); return !ok })
			checkCalls(false)
			if _, ok := st.activeTab(); ok {
				t.Fatal("cancelling created a tab")
			}
			submit("http://127.0.0.1:5173/local")
			wait(func() bool { _, ok := tt.AccessNamed("授权并打开"); return ok })
			checkCalls(false, false)
			if err := tt.Click("授权并打开"); err != nil {
				t.Fatal(err)
			}
			wait(func() bool { tab, ok := st.activeTab(); return ok && tab.URL == "http://127.0.0.1:5173/local" })
			checkCalls(false, false, true)
			// Clicking new tab with the address copied from the selected tab must
			// fail normally, without offering to broaden that tab's origin access.
			if err := tt.Click("新建标签"); err != nil {
				t.Fatal(err)
			}
			wait(func() bool { return !st.loading && st.errText != "" })
			checkCalls(false, false, true, false)
			if _, ok := tt.AccessNamed("授权并打开"); ok {
				t.Fatal("existing address must not be offered for implicit authorization")
			}
		})
	}
}

func TestLiveBrowserDirectoryGuidanceAndCapture(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height float32
		invalid       bool
	}{
		{"no-directory", 1440, 900, false},
		{"unavailable-directory-narrow", 390, 796, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ft := newFakeBrowserTransport()
			ft.requireOrigin = true
			ft.invalidDirectory = tc.invalid
			ft.project = liveProject{ID: "project", Revision: 1, Name: "本机示例项目", BotName: "示例 Bot", State: "active", Permissions: []string{"workspace.browser"}}
			wantAction := "选择目录"
			if tc.invalid {
				ft.project.Roots = []string{filepath.Join(t.TempDir(), "示例目录")}
				wantAction = "更换目录"
			}
			a := NewApp()
			lc := attachLiveClient(a, ft, t.TempDir())
			defer lc.Close()
			lc.contract = json.RawMessage(browserConfirmationContract)
			lc.contractHasMap, lc.contractMethods = parseContractMethods(lc.contract)
			lc.status = liveServiceStatus{Connected: true, ContractLoaded: true, Workspace: true, Available: true}
			drain := setupLiveTestPost(lc)
			lc.OpenSession("project", "session")
			lc.SetActivePanelTab(PaneBrowser)
			tt := ui.NewTester(a.View, tc.width, tc.height)
			defer tt.Close()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				shellAdvance(t, tt)
			}
			if tc.width == 390 {
				click("打开导航菜单")
				click("本页工具 · 浏览器")
			}
			st := liveBrowserStateFor(a)
			wait := func(desc string, done func() bool) {
				t.Helper()
				switchWaitCondDrain(t, 4*time.Second, drain, func() bool {
					tt.Frame()
					return done()
				}, desc)
			}
			wait("browser mounted", func() bool { return st.mounted && !st.loading && tt.HasText("示例 Bot") })
			if tc.invalid && !tt.HasText(liveBrowserDirectoryHint) {
				t.Fatal("invalid directory should be reported by list")
			}
			if err := tt.Focus("浏览器地址栏"); err != nil {
				t.Fatal(err)
			}
			tt.Type("127.0.0.1:5173")
			tt.Key(0, ui.KeyEnter)
			wait("directory guidance", func() bool { return !st.loading && tt.HasText(liveBrowserDirectoryHint) })
			if _, ok := tt.AccessNamed("授权并打开"); ok || tt.HasText("FORBIDDEN") || tt.HasText("UNAVAILABLE") {
				t.Fatal("directory problem offered a grant or exposed an RPC error")
			}
			ft.mu.Lock()
			calls := append([]bool(nil), ft.openConfirmations...)
			ft.mu.Unlock()
			if len(calls) != 1 || calls[0] {
				t.Fatalf("expected exactly one ordinary open, got %v", calls)
			}
			if out := os.Getenv("MIO_CAPTURE_269"); out != "" && !tc.invalid {
				shellAdvance(t, tt)
				var buf bytes.Buffer
				if err := png.Encode(&buf, tt.Image()); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			click("编辑项目")
			wait("current project directory settings", func() bool {
				return a.Page() == 12 && tt.HasText(wantAction)
			})
		})
	}
}
