package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type switchFakeTransport struct {
	mu           sync.Mutex
	sessions     map[string][]liveSession
	messages     map[string][]liveMessage
	drafts       map[string]liveDraft
	sentCalls    []string
	blockProj    string
	blockCh      chan struct{}
	eventCh      chan json.RawMessage
	onSessionGet func(projID string)
}

func newSwitchFakeTransport() *switchFakeTransport {
	return &switchFakeTransport{
		sessions: map[string][]liveSession{},
		messages: map[string][]liveMessage{},
		drafts:   map[string]liveDraft{},
		eventCh:  make(chan json.RawMessage, 16),
	}
}

func (f *switchFakeTransport) Contract(ctx context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"1","methods":["service.status","session.list","message.list","message.send","draft.get","draft.save","events.read"]}`), nil
}

func (f *switchFakeTransport) Events(ctx context.Context, after int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw := <-f.eventCh:
			if err := onEvent(raw); err != nil {
				return err
			}
		}
	}
}

func (f *switchFakeTransport) Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *switchFakeTransport) Close() error { return nil }

func (f *switchFakeTransport) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

	if method == "session.list" {
		f.mu.Lock()
		block := f.blockProj != "" && projectID == f.blockProj && f.blockCh != nil
		ch := f.blockCh
		cb := f.onSessionGet
		f.mu.Unlock()
		if cb != nil {
			cb(projectID)
		}
		if block {
			select {
			case <-ch:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	switch method {
	case "service.status":
		return encodeOut(out, map[string]any{
			"available": true,
			"workspace": true,
			"cursor":    1,
		})
	case "session.list":
		items := append([]liveSession(nil), f.sessions[projectID]...)
		return encodeOut(out, map[string]any{"items": items})
	case "message.list":
		sessID, _ := p["sessionId"].(string)
		items := append([]liveMessage(nil), f.messages[liveScopeKey(projectID, sessID)]...)
		return encodeOut(out, map[string]any{"items": items, "next": nil})
	case "draft.get":
		sessID, _ := p["sessionId"].(string)
		d, ok := f.drafts[liveScopeKey(projectID, sessID)]
		if !ok {
			return encodeOut(out, nil)
		}
		return encodeOut(out, d)
	case "draft.save":
		sessID, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		scope := liveScopeKey(projectID, sessID)
		cur := f.drafts[scope]
		cur.ID = "draft-" + sessID
		cur.SessionID = sessID
		cur.Text = text
		cur.Revision++
		if projectID != "" {
			pid := projectID
			cur.ProjectID = &pid
		}
		f.drafts[scope] = cur
		return encodeOut(out, cur)
	case "message.send":
		sessID, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		scope := liveScopeKey(projectID, sessID)
		f.sentCalls = append(f.sentCalls, scope+":"+text)
		msg := liveMessage{
			ID:        "msg-" + sessID + "-" + string(rune('a'+len(f.messages[scope]))),
			Revision:  1,
			CreatedAt: int64(len(f.messages[scope])+1) * 10,
			SessionID: sessID,
			Role:      "owner",
			Text:      text,
			State:     "completed",
		}
		f.messages[scope] = append(f.messages[scope], msg)
		delete(f.drafts, scope)
		return encodeOut(out, map[string]any{"message": msg})
	case "events.read":
		return encodeOut(out, map[string]any{"items": []any{}, "next": nil})
	}
	return nil
}

func encodeOut(out any, v any) error {
	if out == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func setupLiveTestPost(lc *liveClient) func() {
	var mu sync.Mutex
	var q []func()
	lc.SetPostMain(func(fn func()) {
		mu.Lock()
		q = append(q, fn)
		mu.Unlock()
	})
	return func() {
		for {
			mu.Lock()
			todo := q
			q = nil
			mu.Unlock()
			if len(todo) == 0 {
				return
			}
			for _, fn := range todo {
				fn()
			}
		}
	}
}

func switchWaitCond(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	switchWaitCondDrain(t, timeout, nil, cond, msg)
}

func switchWaitCondDrain(t *testing.T, timeout time.Duration, drain func(), cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if drain != nil {
			drain()
		}
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for: %s", msg)
}

func clickTopMioButton(t *testing.T, tt *ui.Tester, projectTabLabel string) {
	t.Helper()
	// In 1440x900 wide layout: rail (52) + sidebar (240) + stage/header padding (~20) = ~312.
	// The top Mio home tab sits at X ~312..380, Y ~16..52.
	pt := ui.Point{X: 345, Y: 34}
	tt.MoveTo(pt)
	tt.PressButton(pt, 0, 1)
	tt.Frame()
	tt.ReleaseButton(pt, 0)
	tt.Frame()
}

func TestLiveSwitchTopMioAfterRestartAndDraftIsolation(t *testing.T) {
	clientDir := t.TempDir()
	ft := newSwitchFakeTransport()
	projID := "proj-roamblocks"
	projMainID := "sess-uuid-proj-main-9f8e7d"
	projCoordID := "sess-uuid-proj-coord-1a2b3c"
	topicID := "topic-uuid-private-7788"

	ft.sessions[""] = []liveSession{
		{ID: "main", Title: "Mio", Role: "private", Revision: 1},
		{ID: topicID, Title: "私人专题", Role: "topic", Revision: 1},
	}
	ft.sessions[projID] = []liveSession{
		{ID: projMainID, ProjectID: &projID, Title: "RoamBlocks 工程 Bot", Role: "main", Revision: 1},
		{ID: projCoordID, ProjectID: &projID, Title: "项目统筹", Role: "planner", Revision: 1},
	}
	ft.messages[liveScopeKey("", "main")] = []liveMessage{
		{ID: "m-priv-1", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "assistant", Text: "私人主聊欢迎消息", State: "completed"},
	}
	ft.messages[liveScopeKey(projID, projMainID)] = []liveMessage{
		{ID: "m-proj-1", ProjectID: &projID, Revision: 1, CreatedAt: 10, SessionID: projMainID, Role: "owner", Text: "项目主聊历史消息", State: "completed"},
	}
	ft.drafts[liveScopeKey("", "main")] = liveDraft{ID: "d-main", SessionID: "main", Revision: 1, Text: "私人主聊服务端草稿"}

	// Phase 1: enter project main chat, send a message, leave a draft, then close.
	a1 := NewApp()
	lc1 := attachLiveClient(a1, ft, clientDir)
	lc1.Refresh()
	switchWaitCond(t, 2*time.Second, func() bool { return lc1.Snapshot().Status.ContractLoaded }, "app1 contract")

	lc1.OpenSession(projID, projMainID)
	switchWaitCond(t, 2*time.Second, func() bool { return len(lc1.Snapshot().Messages) == 1 }, "project messages loaded")
	lc1.UpdateDraftText("项目未发送草稿")
	if err := lc1.Close(); err != nil {
		t.Fatalf("close lc1: %v", err)
	}

	// Phase 2: restart on the same clientDir; should restore project session without raw UUID.
	a2 := NewApp()
	lc2 := attachLiveClient(a2, ft, clientDir)
	drain2 := setupLiveTestPost(lc2)
	tt := ui.NewTester(a2.View, 1440, 900)
	defer func() {
		_ = lc2.Close()
		lc2.SetPostMain(nil)
		tt.Close()
	}()
	tt.Frame()

	lc2.Refresh()
	switchWaitCondDrain(t, 2*time.Second, drain2, func() bool {
		snap := lc2.Snapshot()
		return snap.Status.ContractLoaded && len(snap.Sessions) == 2 && len(snap.Messages) == 1
	}, "app2 restored project session")
	tt.Frame()

	if tt.HasText(projMainID) {
		t.Fatalf("top bar/ui leaked raw UUID %q", projMainID)
	}
	if !tt.HasText("RoamBlocks 工程 Bot") {
		t.Fatalf("expected project session title in top bar, texts=%v", tt.Texts())
	}
	if !tt.HasText("项目主聊历史消息") {
		t.Fatalf("expected project message before switching")
	}

	// Click the top Mio home button (not sidebar).
	clickTopMioButton(t, tt, "RoamBlocks 工程 Bot")

	switchWaitCondDrain(t, 2*time.Second, drain2, func() bool {
		snap := lc2.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 1 && len(snap.Sessions) == 2 && snap.Sessions[0].ID == "main"
	}, "switched to main and refreshed private sessions")
	tt.Frame()

	if lc2.ProjectID() != "" || lc2.SessionID() != "main" {
		t.Fatalf("expected private main, got proj=%q sess=%q", lc2.ProjectID(), lc2.SessionID())
	}
	if !tt.HasText("私人主聊欢迎消息") {
		t.Fatalf("expected private main message after clicking top Mio")
	}
	if tt.HasText("项目主聊历史消息") {
		t.Fatalf("project message still visible after clicking top Mio")
	}
	if !tt.HasText("私人专题") {
		t.Fatalf("expected private sessions list refreshed")
	}
	if tt.HasText("项目统筹") {
		t.Fatalf("stale project session still shown in sessions list")
	}

	draftSig := a2.Local("live.draft.sig", nil).(*ui.Signal[string])
	if got := draftSig.Peek(); got != "私人主聊服务端草稿" {
		t.Fatalf("draftSig after switching to main = %q, want 私人主聊服务端草稿", got)
	}

	// Now create a pendingDraft in main and switch back to project (which also has pendingDraft),
	// verifying draftSig does NOT keep the old session's draft when pendingDraft is dirty.
	draftSig.Set("私人待发新草稿")
	lc2.UpdateDraftText("私人待发新草稿")
	tt.Frame()
	if got := draftSig.Peek(); got != "私人待发新草稿" {
		t.Fatalf("draftSig in main = %q", got)
	}

	lc2.OpenSession(projID, projMainID)
	switchWaitCondDrain(t, 2*time.Second, drain2, func() bool {
		snap := lc2.Snapshot()
		return snap.ProjectID == projID && snap.SessionID == projMainID && len(snap.Messages) == 1
	}, "re-entered project")
	tt.Frame()
	if got := draftSig.Peek(); got != "项目未发送草稿" {
		t.Fatalf("draftSig after re-entering project with pendingDraft = %q, want 项目未发送草稿", got)
	}

	// Switch back to main via top Mio again; main has pendingDraft "私人待发新草稿".
	clickTopMioButton(t, tt, "RoamBlocks 工程 Bot")
	switchWaitCondDrain(t, 2*time.Second, drain2, func() bool {
		snap := lc2.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 1
	}, "returned to main second time")
	tt.Frame()
	if got := draftSig.Peek(); got != "私人待发新草稿" {
		t.Fatalf("draftSig after returning to main with pendingDraft = %q, want 私人待发新草稿", got)
	}

	// Send from main and verify it goes to ("", "main"), not project.
	lc2.SendMessage(draftSig.Peek())
	switchWaitCondDrain(t, 2*time.Second, drain2, func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return len(ft.sentCalls) == 1
	}, "send from main")
	ft.mu.Lock()
	sent := ft.sentCalls[0]
	ft.mu.Unlock()
	if sent != "|main:私人待发新草稿" {
		t.Fatalf("sent to wrong scope/text: %q", sent)
	}
}

func TestLiveSwitchLateResponseAndEventGuard(t *testing.T) {
	ft := newSwitchFakeTransport()
	projID := "proj-slow"
	projSess := "sess-slow-uuid"
	ft.sessions[""] = []liveSession{{ID: "main", Title: "Mio", Role: "private"}}
	ft.sessions[projID] = []liveSession{{ID: projSess, ProjectID: &projID, Title: "慢项目", Role: "main"}}
	ft.messages[liveScopeKey("", "main")] = []liveMessage{
		{ID: "m-main", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "assistant", Text: "主聊消息", State: "completed"},
	}
	ft.messages[liveScopeKey(projID, projSess)] = []liveMessage{
		{ID: "m-slow", ProjectID: &projID, Revision: 1, CreatedAt: 10, SessionID: projSess, Role: "assistant", Text: "慢项目消息", State: "completed"},
	}

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	// Block project session.list while switching to project, then switch back to main.
	ft.mu.Lock()
	ft.blockProj = projID
	ft.blockCh = make(chan struct{})
	inProjCall := make(chan struct{})
	ft.onSessionGet = func(pid string) {
		if pid == projID {
			select {
			case <-inProjCall:
			default:
				close(inProjCall)
			}
		}
	}
	ft.mu.Unlock()

	lc.OpenSession(projID, projSess)
	<-inProjCall
	lc.OpenSession("", "main")
	switchWaitCond(t, 2*time.Second, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 1
	}, "main loaded")

	// Unblock late project response and emit a late project event.
	ft.mu.Lock()
	close(ft.blockCh)
	ft.blockProj = ""
	ft.mu.Unlock()
	ft.eventCh <- json.RawMessage(`{"seq":10,"projectId":"proj-slow","type":"session.changed","at":100,"data":{}}`)
	time.Sleep(80 * time.Millisecond)

	snap := lc.Snapshot()
	if snap.ProjectID != "" || snap.SessionID != "main" {
		t.Fatalf("late response changed active scope: proj=%q sess=%q", snap.ProjectID, snap.SessionID)
	}
	if len(snap.Messages) != 1 || snap.Messages[0].ID != "m-main" {
		t.Fatalf("late response overwrote main messages: %+v", snap.Messages)
	}
	if len(snap.Sessions) != 1 || snap.Sessions[0].ID != "main" {
		t.Fatalf("late response overwrote main sessions: %+v", snap.Sessions)
	}
}

func TestLiveSwitchNarrowAndShortcutsAndHistoryEntry(t *testing.T) {
	ft := newSwitchFakeTransport()
	projID := "proj-narrow"
	projSess := "sess-narrow-uuid"
	ft.sessions[""] = []liveSession{{ID: "main", Title: "Mio", Role: "private"}}
	ft.sessions[projID] = []liveSession{{ID: projSess, ProjectID: &projID, Title: "窄窗工程 Bot", Role: "main"}}
	ft.messages[liveScopeKey("", "main")] = []liveMessage{
		{ID: "m-main", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "assistant", Text: "窄窗主聊内容", State: "completed"},
	}

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)

	tt := ui.NewTester(a.View, 390, 796)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()
	tt.Frame()

	// Test narrow bottom bar "对话" returns to main from project.
	lc.OpenSession(projID, projSess)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projID && len(snap.Sessions) == 1
	}, "in project")
	tt.Frame()

	if err := tt.Click("对话"); err != nil {
		t.Fatalf("narrow bottom bar 对话 click: %v", err)
	}
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 1
	}, "narrow bottom bar returned to main")
	tt.Frame()

	// Test narrow drawer "Mio" returns to main from project.
	lc.OpenSession(projID, projSess)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projID && len(snap.Sessions) == 1
	}, "re-entered project")
	tt.Frame()

	if _, ok := tt.Find("打开导航菜单"); !ok {
		t.Fatalf("narrow menu button not found")
	}
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatalf("narrow menu button click: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Mio"); err != nil {
		t.Fatalf("narrow drawer Mio click: %v", err)
	}
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 1
	}, "narrow drawer Mio returned to main")

	// Verify browser shortcut & history panel remain wired.
	shortcutToggleBrowser(a)
	if lc.ActivePanelTab() != PaneBrowser {
		t.Fatalf("expected PaneBrowser, got %q", lc.ActivePanelTab())
	}
	if spec, ok := shellNarrowToolSpecNow(a, 1); !ok || spec.label != "浏览器" {
		t.Fatalf("expected narrow tool spec 浏览器, got %+v ok=%v", spec, ok)
	}
	lc.SetActivePanelTab(PaneHistory)
	if lc.ActivePanelTab() != PaneHistory {
		t.Fatalf("expected PaneHistory, got %q", lc.ActivePanelTab())
	}
}

func TestLiveSwitchShowcase(t *testing.T) {
	shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_233"))
	if shotPath == "" {
		return
	}

	ft := newSwitchFakeTransport()
	projID := "proj-roamblocks"
	projSess := "sess-uuid-proj-main-showcase"
	ft.sessions[""] = []liveSession{
		{ID: "main", Title: "Mio", Role: "private", Revision: 1},
		{ID: "topic-1", Title: "桌面第三期接线", Role: "topic", Revision: 1},
	}
	ft.sessions[projID] = []liveSession{
		{ID: projSess, ProjectID: &projID, Title: "RoamBlocks 工程 Bot", Role: "main", Revision: 1},
	}
	ft.messages[liveScopeKey("", "main")] = []liveMessage{
		{ID: "m1", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "owner", Text: "从项目会话点击顶部 Mio 切回私人主聊", State: "completed"},
		{ID: "m2", Revision: 1, CreatedAt: 20, SessionID: "main", Role: "assistant", Text: "已切回私人主聊，会话列表与草稿作用域已隔离。", State: "completed"},
	}

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	tt := ui.NewTester(a.View, 1440, 900)
	defer func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tt.Close()
	}()
	tt.Frame()

	lc.OpenSession(projID, projSess)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == projID && len(snap.Sessions) == 1
	}, "project open")
	tt.Frame()

	clickTopMioButton(t, tt, "RoamBlocks 工程 Bot")
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "main" && len(snap.Messages) == 2
	}, "switched to main")
	tt.Frame()

	if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(shotPath)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}
