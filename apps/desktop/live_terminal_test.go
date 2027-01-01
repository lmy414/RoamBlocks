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
	"math"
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

type fakeTerminalTransport struct {
	mu           sync.Mutex
	calls        []string
	keys         []string
	projects     []liveTermProject
	rootsByProj  map[string][]liveTermRoot
	terminals    map[string]*liveTermInfo
	inputs       []string
	opens        [][2]int
	resizes      [][2]int
	streamErr    error
	streamCh     chan json.RawMessage
	streamPosted chan struct{} // optional acknowledgement after onEvent returns
	eventCh      chan json.RawMessage
	revokeAfter  bool
}

func newFakeTerminalTransport() *fakeTerminalTransport {
	return &fakeTerminalTransport{
		projects: []liveTermProject{
			{
				ID:          "proj-a",
				Name:        "RoamBlocks",
				BotName:     "工程 Bot",
				State:       "active",
				Permissions: []string{"workspace.files.read", "workspace.terminal"},
			},
			{
				ID:          "proj-b",
				Name:        "只读项目",
				BotName:     "只读 Bot",
				State:       "active",
				Permissions: []string{"workspace.files.read"},
			},
		},
		rootsByProj: map[string][]liveTermRoot{
			"proj-a": {{RootID: "root-a", Name: "repo-a"}},
			"proj-b": {{RootID: "root-b", Name: "repo-b"}},
		},
		terminals: map[string]*liveTermInfo{},
		streamCh:  make(chan json.RawMessage, 32),
		eventCh:   make(chan json.RawMessage, 16),
	}
}

func (f *fakeTerminalTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeTerminalTransport) Call(_ context.Context, method, projectID string, params any, key string, out any) error {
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
		return encodeOut(map[string]any{"available": true, "reason": "ok", "workspace": true, "cursor": 1})
	case "session.list":
		return encodeOut(map[string]any{
			"items": []liveSession{{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1}},
			"next":  nil,
		})
	case "message.list":
		return encodeOut(map[string]any{"items": []liveMessage{}, "next": nil})
	case "draft.get":
		return encodeOut(liveDraft{ID: "d1", SessionID: "main", Revision: 0})
	case "project.list":
		return encodeOut(map[string]any{"items": f.projects, "next": nil})
	case "workspace.roots":
		if projectID == "" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		return encodeOut(f.rootsByProj[projectID])
	case "workspace.terminal.list":
		if f.revokeAfter || projectID == "proj-b" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		var list []liveTermInfo
		for _, t := range f.terminals {
			list = append(list, *t)
		}
		return encodeOut(list)
	case "workspace.terminal.open":
		if f.revokeAfter || projectID != "proj-a" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		cols := int(p["cols"].(float64))
		rows := int(p["rows"].(float64))
		rootID, _ := p["rootId"].(string)
		f.opens = append(f.opens, [2]int{cols, rows})
		info := &liveTermInfo{
			ID:     "term-1",
			RootID: rootID,
			Cols:   cols,
			Rows:   rows,
			Status: "running",
			Seq:    0,
		}
		f.terminals[info.ID] = info
		return encodeOut(info)
	case "workspace.terminal.input":
		if f.revokeAfter {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		id, _ := p["id"].(string)
		if _, ok := f.terminals[id]; !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "找不到指定资源"}
		}
		txt, _ := p["text"].(string)
		f.inputs = append(f.inputs, txt)
		return encodeOut(map[string]any{"ok": true})
	case "workspace.terminal.resize":
		id, _ := p["id"].(string)
		t, ok := f.terminals[id]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "找不到指定资源"}
		}
		cols := int(p["cols"].(float64))
		rows := int(p["rows"].(float64))
		t.Cols = cols
		t.Rows = rows
		f.resizes = append(f.resizes, [2]int{cols, rows})
		return encodeOut(t)
	case "workspace.terminal.stop":
		id, _ := p["id"].(string)
		delete(f.terminals, id)
		return encodeOut(map[string]any{"ok": true})
	default:
		return fmt.Errorf("unexpected method: %s", method)
	}
}

func (f *fakeTerminalTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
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

func (f *fakeTerminalTransport) Stream(ctx context.Context, method, _ string, _ any, onEvent func(json.RawMessage) error) error {
	if method != "workspace.terminal.output" {
		return errors.New("unexpected stream method")
	}
	f.mu.Lock()
	sErr := f.streamErr
	f.mu.Unlock()
	if sErr != nil {
		return sErr
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-f.streamCh:
			if err := onEvent(ev); err != nil {
				return err
			}
			if f.streamPosted != nil {
				select {
				case f.streamPosted <- struct{}{}:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
	}
}

func (f *fakeTerminalTransport) Close() error { return nil }

func waitTermCond(t *testing.T, timeout time.Duration, fn func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for: %s", msg)
}

func TestLiveTerminalOpenInputResizeGapExitAndStop(t *testing.T) {
	dir := t.TempDir()
	rpc := newFakeTerminalTransport()
	a := NewApp()
	lc := attachLiveClient(a, rpc, dir)
	defer lc.Close()

	st := liveTerminalStateFor(a, lc)
	defer st.Close()
	st.selectProject("proj-a")

	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.roots) == 1 && st.selectedRootID == "root-a"
	}, "roots loaded")

	st.openTerminal()
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.activeID == "term-1"
	}, "terminal opened")

	// Emit output, ANSI SGR, gap, and post-gap output.
	rpc.streamCh <- json.RawMessage(`{"type":"output","id":"term-1","seq":1,"data":"mio> \u001b[32mok\u001b[0m\r\n"}`)
	rpc.streamCh <- json.RawMessage(`{"type":"gap","id":"term-1","seq":5}`)
	rpc.streamCh <- json.RawMessage(`{"type":"output","id":"term-1","seq":6,"data":"after-gap\r\n"}`)

	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions["term-1"]
		return s != nil && s.lastSeq == 6 && s.hasGap && len(s.lines) >= 3
	}, "stream output + gap applied")

	st.sendInput("SECRET_INPUT_LINE\r")
	waitTermCond(t, 2*time.Second, func() bool {
		rpc.mu.Lock()
		defer rpc.mu.Unlock()
		return len(rpc.inputs) == 1 && rpc.inputs[0] == "SECRET_INPUT_LINE\r"
	}, "input sent")

	st.sendResize("proj-a", "term-1", 100, 30)
	waitTermCond(t, 2*time.Second, func() bool {
		rpc.mu.Lock()
		defer rpc.mu.Unlock()
		return len(rpc.resizes) == 1 && rpc.resizes[0] == [2]int{100, 30}
	}, "resize sent")

	// Emit exit event.
	rpc.streamCh <- json.RawMessage(`{"type":"exit","id":"term-1","seq":7,"code":0}`)
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions["term-1"]
		return s != nil && s.info.Status == "exited" && s.exitCode != nil && *s.exitCode == 0
	}, "exit handled")

	// Privacy check: terminal content never lands in chat messages, draft, or persisted live-state.json.
	snap := lc.Snapshot()
	if strings.Contains(snap.DraftText, "SECRET_INPUT_LINE") || len(snap.Messages) != 0 {
		t.Fatalf("terminal leaked into chat state: %+v", snap)
	}
	if rawState, err := os.ReadFile(filepath.Join(dir, liveStateFileName)); err == nil {
		if strings.Contains(string(rawState), "SECRET_INPUT_LINE") || strings.Contains(string(rawState), "after-gap") {
			t.Fatalf("terminal leaked into persisted state: %s", string(rawState))
		}
	}

	// Stop terminal cleans up local state.
	st.stopTerminal("term-1")
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.activeID == "" && len(st.sessions) == 0
	}, "terminal stopped")
}

func TestLiveTerminalProjectSwitchPermissionAndRevocation(t *testing.T) {
	dir := t.TempDir()
	rpc := newFakeTerminalTransport()
	a := NewApp()
	lc := attachLiveClient(a, rpc, dir)
	defer lc.Close()

	st := liveTerminalStateFor(a, lc)
	defer st.Close()

	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.projectsLoaded && len(st.projects) == 2
	}, "projects loaded")

	// Switch to proj-b (no workspace.terminal permission).
	st.selectProject("proj-b")
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		known, permitted, _ := st.projectPermittedLocked("proj-b")
		return known && !permitted && st.listErr != ""
	}, "proj-b forbidden")

	// Switch to proj-a, open terminal, then simulate stream disconnect & reconnect.
	st.selectProject("proj-a")
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedRootID == "root-a"
	}, "proj-a root ready")

	rpc.mu.Lock()
	rpc.streamErr = &miosvc.Error{Code: "UNAVAILABLE", Message: "临时断开"}
	rpc.mu.Unlock()

	st.openTerminal()
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions["term-1"]
		return s != nil && s.streamState == "revoked"
	}, "stream unavailable handled")

	// Simulate FORBIDDEN revocation on list refresh.
	rpc.mu.Lock()
	rpc.revokeAfter = true
	rpc.mu.Unlock()
	st.refreshTerminalList("proj-a")
	waitTermCond(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.revokedNotice != ""
	}, "revocation notice set")
}

type liveTerminalRenderFixture struct {
	app   *App
	lc    *liveClient
	st    *liveTerminalState
	drain func()
	tt    *ui.Tester
}

func newLiveTerminalRenderFixture(t *testing.T, rpc *fakeTerminalTransport) *liveTerminalRenderFixture {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	// As in #240, producers enqueue and only the test goroutine applies
	// replies. Keep the same queue before, during and after Tester mounting.
	drain := setupLiveTestPost(lc)
	lc.SetActivePanelTab(PaneTerminal)
	st := liveTerminalStateFor(a, lc)
	st.selectProject("proj-a")
	f := &liveTerminalRenderFixture{app: a, lc: lc, st: st, drain: drain}
	t.Cleanup(func() {
		_ = lc.Close()
		st.Close()
		if f.tt != nil {
			f.tt.Close()
		}
		drain() // the closed client discards callbacks that were already queued
	})
	return f
}

func (f *liveTerminalRenderFixture) mount() *ui.Tester {
	f.tt = ui.NewTester(f.app.View, 1440, 900)
	return f.tt
}

func (f *liveTerminalRenderFixture) wait(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	switchWaitCondDrain(t, 2*time.Second, f.drain, cond, msg)
}

func TestLiveTerminalViewportFollowsPaneDrag(t *testing.T) {
	rpc := newFakeTerminalTransport()
	f := newLiveTerminalRenderFixture(t, rpc)
	a, lc, st := f.app, f.lc, f.st
	lc.Refresh()
	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedRootID == "root-a" && st.projectsLoaded && !st.listLoading && lc.Snapshot().Status.Connected
	}, "terminal root ready and test service connected")

	tt := f.mount()
	shellAdvance(t, tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		shellAdvance(t, tt)
	}
	viewport := func() (ui.Rect, [2]int) {
		r := shellMustFind(t, tt, "受限终端输出")
		return r, [2]int{
			int(math.Floor(float64((r.W - 28) / 7.2))),
			int(math.Floor(float64(r.H-32) / p09LineHeight)),
		}
	}
	paneResizeDrag(t, tt, -510)
	r, wantOpen := viewport()
	if !paneResizeNear(r.W, 838) || wantOpen[0] <= 80 {
		t.Fatalf("expected expanded viewport before opening: rect=%+v cells=%v", r, wantOpen)
	}
	click("打开终端")
	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.activeID == "term-1"
	}, "terminal opened")
	rpc.mu.Lock()
	gotOpen := append([][2]int(nil), rpc.opens...)
	rpc.mu.Unlock()
	if len(gotOpen) != 1 || gotOpen[0] != wantOpen {
		t.Fatalf("open sizes = %v, want [%v]", gotOpen, wantOpen)
	}

	assertResize := func(want [2]int) {
		t.Helper()
		f.wait(t, func() bool {
			st.mu.Lock()
			defer st.mu.Unlock()
			sess := st.activeSessionLocked()
			return sess != nil && [2]int{sess.info.Cols, sess.info.Rows} == want
		}, fmt.Sprintf("resize to %v", want))
	}
	paneResizeDrag(t, tt, -540)
	r, wantDrag := viewport()
	if !paneResizeNear(r.W, (1440-52-16)*0.8) || wantDrag[0] <= wantOpen[0] {
		t.Fatalf("expected viewport at 80%%: rect=%+v cells=%v", r, wantDrag)
	}
	assertResize(wantDrag)
	rpc.mu.Lock()
	gotResize := append([][2]int(nil), rpc.resizes...)
	rpc.mu.Unlock()
	if len(gotResize) != 1 || gotResize[0] != wantDrag {
		t.Fatalf("drag sizes = %v, want [%v]", gotResize, wantDrag)
	}

	// Width changes in both directions. Going back to the already applied
	// width before the debounce ends must not send the transient size.
	paneResizeDrag(t, tt, 60)
	paneResizeDrag(t, tt, -60)
	time.Sleep(liveTermResizeDelay + 25*time.Millisecond)
	f.drain()
	rpc.mu.Lock()
	countResize := len(rpc.resizes)
	rpc.mu.Unlock()
	if countResize != 1 {
		t.Fatalf("return drag sent a stale intermediate size: %d resize calls", countResize)
	}

	click("全宽打开")
	full, wantFull := viewport()
	if full.W <= r.W {
		t.Fatalf("full terminal width %.1f <= docked width %.1f", full.W, r.W)
	}
	assertResize(wantFull)
	tt.Key(0, ui.KeyEscape)
	shellAdvance(t, tt)
	assertResize(wantDrag)

	f.drain()
	rpc.streamCh <- json.RawMessage(`{"type":"output","id":"term-1","seq":1,"data":"mio> preview\r\nTerminal resize preview\r\n"}`)
	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.activeSessionLocked().lastSeq == 1
	}, "synthetic terminal output")
	if out := os.Getenv("MIO_CAPTURE_252"); out != "" {
		shellAdvance(t, tt)
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	tt.Resize(390, 796)
	shellAdvance(t, tt)
	click("打开导航菜单")
	click("本页工具 · 终端")
	narrow, wantNarrow := viewport()
	if !paneResizeNear(narrow.W, 390*0.84) || !paneResizeNear(a.EffectivePaneWidth(390), narrow.W) {
		t.Fatalf("narrow terminal viewport = %+v", narrow)
	}
	assertResize(wantNarrow)
}

func TestLiveTerminalUIRenderAndCapture224(t *testing.T) {
	rpc := newFakeTerminalTransport()
	rpc.streamPosted = make(chan struct{}, 1)
	f := newLiveTerminalRenderFixture(t, rpc)
	st := f.st
	queueStreamEvent := func(raw string) {
		t.Helper()
		rpc.streamCh <- json.RawMessage(raw)
		select {
		case <-rpc.streamPosted:
		case <-time.After(2 * time.Second):
			t.Fatal("terminal stream did not dispatch event")
		}
	}

	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedRootID == "root-a" && st.projectsLoaded && !st.listLoading
	}, "roots ready")

	st.openTerminal()
	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.activeID == "term-1"
	}, "term opened")

	queueStreamEvent(`{"type":"output","id":"term-1","seq":1,"data":"mio> pwd\r\n/workspace/repo-a\r\nmio> \u001b[32msize\u001b[0m\r\n80x24\r\n"}`)
	queueStreamEvent(`{"type":"gap","id":"term-1","seq":4}`)
	queueStreamEvent(`{"type":"output","id":"term-1","seq":5,"data":"mio> "}`)
	st.mu.Lock()
	sess := st.sessions["term-1"]
	beforeMount := sess.lastSeq
	st.mu.Unlock()
	if beforeMount != 0 {
		t.Fatalf("stream applied before test drained the queue: seq %d", beforeMount)
	}
	f.wait(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions["term-1"]
		return s != nil && s.lastSeq == 5 && s.hasGap
	}, "sample output ready")

	tt := f.mount()

	if _, ok := tt.Find("受限终端输出"); !ok {
		t.Fatalf("expected restricted terminal screen in rendered UI")
	}
	if _, ok := tt.Find("回放中断：部分输出已丢弃（跳至 seq 4）"); !ok {
		t.Fatalf("expected gap notice in rendered UI")
	}
	if _, ok := tt.Find("ConPTY · 运行中 · 24×80 · seq 5"); !ok {
		t.Fatalf("expected ConPTY status bar in rendered UI")
	}

	if out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_224")); out != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	queueStreamEvent(`{"type":"output","id":"term-1","seq":6,"data":"\r\nafter mount\r\n"}`)
	st.mu.Lock()
	beforeDrain := sess.lastSeq
	st.mu.Unlock()
	if beforeDrain != 5 {
		t.Fatalf("mounted stream applied before test drained the queue: seq %d", beforeDrain)
	}
	f.drain()
	tt.Frame()
	st.mu.Lock()
	status := fmt.Sprintf("ConPTY · 运行中 · %d×%d · seq 6", sess.info.Rows, sess.info.Cols)
	st.mu.Unlock()
	if !tt.HasExactText(status) || !tt.HasExactText("after mount") {
		t.Fatal("mounted terminal did not render the queued output and status update")
	}

	// Close the client with a stream event queued, before disposing the view.
	queueStreamEvent(`{"type":"exit","id":"term-1","seq":7,"code":0}`)
	if err := f.lc.Close(); err != nil {
		t.Fatal(err)
	}
	f.drain()
	st.mu.Lock()
	seq, exited := sess.lastSeq, sess.exitCode != nil
	st.mu.Unlock()
	if seq != 6 || exited {
		t.Fatalf("queued stream event was applied after client close: seq %d, exited %v", seq, exited)
	}
}

func TestLiveTerminalWithRealNodeAndConPTY(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}
	termExe := strings.TrimSpace(os.Getenv("MIO_TERMINAL"))
	if termExe == "" {
		t.Skip("MIO_TERMINAL is not set")
	}
	if _, err := os.Stat(termExe); err != nil {
		t.Skipf("MIO_TERMINAL executable unavailable: %v", err)
	}
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cliPath := filepath.Join(repoRoot, "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("cli.mjs not found: %v", err)
	}

	dataDir := t.TempDir()
	projRoot := filepath.Join(t.TempDir(), "sandbox-repo")
	if err := os.MkdirAll(projRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projRoot, "hello.txt"), []byte("hello-mio-conpty"), 0o644); err != nil {
		t.Fatal(err)
	}

	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes)

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	startNode := func(cfgObj map[string]any) (int, *exec.Cmd) {
		cfgPath := filepath.Join(dataDir, "config.json")
		raw, _ := json.Marshal(cfgObj)
		if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, nodeBin, cliPath, dataDir, cfgPath)
		cmd.Env = append(os.Environ(),
			"MIO_TOKEN="+token,
		)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(stdout)
		if !sc.Scan() {
			_ = cmd.Process.Kill()
			t.Fatalf("cli.mjs failed to print port: %v", sc.Err())
		}
		line := strings.TrimSpace(sc.Text())
		const prefix = "Mio 127.0.0.1:"
		if !strings.HasPrefix(line, prefix) {
			_ = cmd.Process.Kill()
			t.Fatalf("unexpected cli.mjs output: %q", line)
		}
		port, err := strconv.Atoi(strings.TrimPrefix(line, prefix))
		if err != nil {
			_ = cmd.Process.Kill()
			t.Fatal(err)
		}
		return port, cmd
	}

	// Step 1: start node to create synthetic project and obtain its generated ID.
	port1, cmd1 := startNode(map[string]any{
		"workspace":    true,
		"trustedRoots": []string{projRoot},
	})
	c1, err := miosvc.New(port1, token)
	if err != nil {
		_ = cmd1.Process.Kill()
		t.Fatal(err)
	}
	var proj struct {
		ID string `json:"id"`
	}
	if err := c1.Call(context.Background(), "project.create", "", map[string]any{
		"name":        "SandboxTerm",
		"botName":     "TermBot",
		"roots":       []string{projRoot},
		"permissions": []string{"workspace.files.read", "workspace.terminal"},
	}, miosvc.NewKey(), &proj); err != nil {
		_ = c1.Close()
		_ = cmd1.Process.Kill()
		t.Fatal(err)
	}
	_ = c1.Close()
	_ = cmd1.Process.Kill()
	_ = cmd1.Wait()

	// Step 2: restart node with terminal executable & project ID enabled.
	port2, cmd2 := startNode(map[string]any{
		"workspace":    true,
		"trustedRoots": []string{projRoot},
		"terminal": map[string]any{
			"executable": termExe,
			"projects":   []string{proj.ID},
		},
	})
	defer func() {
		_ = cmd2.Process.Kill()
		_ = cmd2.Wait()
	}()

	client, err := miosvc.New(port2, token)
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	clientDir := t.TempDir()
	lc := attachLiveClient(a, client, clientDir)
	defer lc.Close()
	lc.Refresh()

	st := liveTerminalStateFor(a, lc)
	defer st.Close()
	st.selectProject(proj.ID)

	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedRootID != ""
	}, "real node roots loaded")

	st.openTerminal()
	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.activeSessionLocked()
		if s == nil {
			return false
		}
		for _, ln := range s.lines {
			for _, sp := range ln {
				if strings.Contains(sp.Text, "mio>") {
					return true
				}
			}
		}
		for _, sp := range s.curLine {
			if strings.Contains(sp.Text, "mio>") {
				return true
			}
		}
		return false
	}, "ConPTY mio> prompt received")

	st.sendInput("size\r")
	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.activeSessionLocked()
		if s == nil {
			return false
		}
		for _, ln := range s.lines {
			for _, sp := range ln {
				if strings.Contains(sp.Text, "80x24") {
					return true
				}
			}
		}
		return false
	}, "ConPTY 80x24 size output")

	st.mu.Lock()
	termID := st.activeID
	st.mu.Unlock()
	st.sendResize(proj.ID, termID, 65, 33)
	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions[termID]
		return s != nil && s.info.Cols == 65 && s.info.Rows == 33
	}, "ConPTY resize ack")

	st.sendInput("size\r")
	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.activeSessionLocked()
		if s == nil {
			return false
		}
		for _, ln := range s.lines {
			for _, sp := range ln {
				if strings.Contains(sp.Text, "65x33") {
					return true
				}
			}
		}
		return false
	}, "ConPTY 65x33 resized output")

	st.sendInput("exit\r")
	waitTermCond(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		s := st.sessions[termID]
		return s != nil && s.info.Status == "exited" && s.exitCode != nil && *s.exitCode == 0
	}, "ConPTY exit 0")
}
