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

type fakeBrowserTransport struct {
	mu          sync.Mutex
	calls       []string
	inputs      []liveBrowserInputEvent
	tabs        map[string]liveBrowserTab
	order       []string
	nextID      int
	streamCalls atomic.Int32
	streamCh    chan json.RawMessage
	dropFirst   atomic.Bool
	busyFail    bool
	inFlight    atomic.Int32
	eventsCh    chan json.RawMessage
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
	case "workspace.browser.list":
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

	// Switch to authorized project and open a tab.
	lc.OpenSession("proj-1", "sess-1")
	st := liveBrowserStateFor(a)
	st.OpenTab(lc, "http://127.0.0.1:5173/dashboard", 1280, 720)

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
	tt.Key(0, ui.KeyEnter)

	waitUI(func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return len(ft.inputs) >= 4
	})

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
}

func findTestChromium() string {
	if p := strings.TrimSpace(os.Getenv("MIO_BROWSER")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		p := filepath.Join(cacheDir, "ms-playwright", "chromium_headless_shell-1255", "chrome-headless-shell-win64", "chrome-headless-shell.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func TestLiveBrowserWithRealNodeAndChromium(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("cli.mjs not found: %v", err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}
	browserExe := findTestChromium()
	if browserExe == "" {
		t.Skip("isolated headless Chromium executable not found")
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
	projectRoot := t.TempDir()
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

	// Step 1: Create project in dataDir to get its stable projectId.
	cfg1Path := filepath.Join(t.TempDir(), "mio.init.json")
	cfg1Bytes, _ := json.Marshal(map[string]any{
		"trustedRoots": []string{projectRoot},
	})
	if err := os.WriteFile(cfg1Path, cfg1Bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd1, port1 := startNode(cfg1Path)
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
		"roots":       []string{projectRoot},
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
		"workspace":    true,
		"trustedRoots": []string{projectRoot},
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

	// Send real click at (50, 30) on the 200x80 button.
	btns := 1
	st.enqueueInput(lc, liveBrowserInputEvent{
		Type:       "down",
		X:          50,
		Y:          30,
		Button:     "left",
		Buttons:    &btns,
		ClickCount: 1,
	})
	btns0 := 0
	st.enqueueInput(lc, liveBrowserInputEvent{
		Type:       "up",
		X:          50,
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
	waitFor("viewport resize 480x320", func() bool {
		w, h := st.viewportDims()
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
