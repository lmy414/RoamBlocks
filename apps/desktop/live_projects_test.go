package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type fakeProjectsTransport struct {
	mu              sync.Mutex
	calls           []string
	keys            []string
	projects        []liveProject
	privateSessions []liveSession
	projectSessions map[string][]liveSession
	messages        map[string][]liveMessage
	drafts          map[string]liveDraft
	failCreateErr   error
	failUpdateErr   error
	failStateErr    error
	failTopicErr    error
	eventCh         chan json.RawMessage
	nextSeq         int64
}

func newFakeProjectsTransport() *fakeProjectsTransport {
	return &fakeProjectsTransport{
		privateSessions: []liveSession{
			{ID: "main", Title: "Mio", Role: "private", Revision: 1},
		},
		projectSessions: map[string][]liveSession{},
		messages:        map[string][]liveMessage{},
		drafts:          map[string]liveDraft{},
		eventCh:         make(chan json.RawMessage, 16),
	}
}

func (f *fakeProjectsTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeProjectsTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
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

func (f *fakeProjectsTransport) Stream(context.Context, string, string, any, func(json.RawMessage) error) error {
	return nil
}

func (f *fakeProjectsTransport) Close() error { return nil }

func (f *fakeProjectsTransport) pushEvent(evType string, projectID *string, data any) {
	f.mu.Lock()
	f.nextSeq++
	seq := f.nextSeq
	f.mu.Unlock()
	rawData, _ := json.Marshal(data)
	rawEv, _ := json.Marshal(liveEventEnvelope{
		Seq:       seq,
		ProjectID: projectID,
		Type:      evType,
		At:        time.Now().UnixMilli(),
		Data:      rawData,
	})
	select {
	case f.eventCh <- rawEv:
	default:
	}
}

func (f *fakeProjectsTransport) Call(_ context.Context, method, projectID string, params any, key string, out any) error {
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
			"available": true,
			"reason":    "",
			"workspace": true,
			"cursor":    1,
		})
	case "events.read":
		return encodeOut(map[string]any{"items": []any{}})
	case "project.template":
		return encodeOut(liveProjectTemplate{
			Avatar:     p12AvatarEng,
			Release:    "manual",
			ReviewMode: "manual",
			MaxReworks: 2,
		})
	case "project.list":
		return encodeOut(map[string]any{"items": f.projects})
	case "project.get":
		for _, pr := range f.projects {
			if pr.ID == projectID {
				return encodeOut(pr)
			}
		}
		return errors.New("NOT_FOUND: project not found")
	case "project.create":
		if f.failCreateErr != nil {
			return f.failCreateErr
		}
		var req liveProject
		_ = json.Unmarshal(rawParams, &req)
		id := fmt.Sprintf("proj-%d", len(f.projects)+1)
		req.ID = id
		req.Revision = 1
		req.GrantVersion = 1
		req.State = "active"
		req.BotID = "bot-" + id
		f.projects = append(f.projects, req)
		pid := id
		f.projectSessions[id] = []liveSession{
			{ID: "sess-" + id + "-main", ProjectID: &pid, Revision: 1, Title: req.BotName, Role: "main"},
			{ID: "sess-" + id + "-listener", ProjectID: &pid, Revision: 1, Title: "项目监听", Role: "listener"},
			{ID: "sess-" + id + "-planner", ProjectID: &pid, Revision: 1, Title: "项目统筹", Role: "planner"},
			{ID: "sess-" + id + "-reviewer", ProjectID: &pid, Revision: 1, Title: "独立审查", Role: "reviewer"},
		}
		return encodeOut(req)
	case "project.update":
		if f.failUpdateErr != nil {
			return f.failUpdateErr
		}
		rev, _ := p["revision"].(float64)
		changesRaw, _ := json.Marshal(p["changes"])
		for i := range f.projects {
			if f.projects[i].ID == projectID {
				if int64(rev) != f.projects[i].Revision {
					return errors.New("CONFLICT: revision mismatch")
				}
				var ch liveProject
				_ = json.Unmarshal(changesRaw, &ch)
				f.projects[i].Name = ch.Name
				f.projects[i].BotName = ch.BotName
				f.projects[i].Description = ch.Description
				f.projects[i].Avatar = ch.Avatar
				f.projects[i].Roots = ch.Roots
				f.projects[i].Permissions = ch.Permissions
				f.projects[i].Loops = ch.Loops
				f.projects[i].Release = ch.Release
				f.projects[i].ReviewMode = ch.ReviewMode
				f.projects[i].MaxReworks = ch.MaxReworks
				f.projects[i].Revision++
				f.projects[i].GrantVersion++
				return encodeOut(f.projects[i])
			}
		}
		return errors.New("NOT_FOUND")
	case "project.state":
		if f.failStateErr != nil {
			return f.failStateErr
		}
		state, _ := p["state"].(string)
		for i := range f.projects {
			if f.projects[i].ID == projectID {
				f.projects[i].State = state
				f.projects[i].Revision++
				f.projects[i].GrantVersion++
				return encodeOut(f.projects[i])
			}
		}
		return errors.New("NOT_FOUND")
	case "session.list":
		if projectID == "" {
			return encodeOut(map[string]any{"items": f.privateSessions})
		}
		return encodeOut(map[string]any{"items": f.projectSessions[projectID]})
	case "session.get":
		sid, _ := p["sessionId"].(string)
		list := f.privateSessions
		if projectID != "" {
			list = f.projectSessions[projectID]
		}
		for _, s := range list {
			if s.ID == sid {
				return encodeOut(s)
			}
		}
		return errors.New("NOT_FOUND")
	case "session.topic":
		if f.failTopicErr != nil {
			return f.failTopicErr
		}
		title, _ := p["title"].(string)
		s := liveSession{
			ID:       fmt.Sprintf("topic-%d", len(f.privateSessions)+1),
			Revision: 1,
			Title:    title,
			Role:     "topic",
		}
		f.privateSessions = append(f.privateSessions, s)
		return encodeOut(s)
	case "session.edit":
		id, _ := p["id"].(string)
		for i := range f.privateSessions {
			if f.privateSessions[i].ID == id {
				if title, ok := p["title"].(string); ok {
					f.privateSessions[i].Title = title
				}
				if arch, ok := p["archived"].(bool); ok {
					f.privateSessions[i].Archived = arch
				}
				f.privateSessions[i].Revision++
				return encodeOut(f.privateSessions[i])
			}
		}
		return errors.New("NOT_FOUND")
	case "message.list":
		sid, _ := p["sessionId"].(string)
		items := f.messages[liveScopeKey(projectID, sid)]
		return encodeOut(map[string]any{"items": items, "next": nil})
	case "draft.get":
		sid, _ := p["sessionId"].(string)
		if d, ok := f.drafts[liveScopeKey(projectID, sid)]; ok {
			return encodeOut(d)
		}
		return encodeOut(nil)
	case "draft.save":
		sid, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		keyScope := liveScopeKey(projectID, sid)
		d := f.drafts[keyScope]
		d.ID = "draft-" + sid
		d.SessionID = sid
		d.Text = text
		d.Revision++
		f.drafts[keyScope] = d
		return encodeOut(d)
	default:
		return nil
	}
}

func newLiveProjectsTester(a *App, lc *liveClient, w, h float32) (*ui.Tester, func()) {
	tr := ui.NewTester(func() {
		if lc != nil {
			lc.SetPostMain(ui.Current().Post)
		} else if st := workspaceStoreIfPresent(a); st != nil {
			st.setMainPost(ui.Current().Post)
		}
		a.View()
	}, w, h)
	cleanup := func() {
		if lc != nil {
			_ = lc.Close()
			lc.SetPostMain(nil)
		} else if st := workspaceStoreIfPresent(a); st != nil {
			st.setMainPost(nil)
		}
		tr.Close()
	}
	return tr, cleanup
}

func waitUntilText(t *testing.T, tr *ui.Tester, text string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tr.Frame()
		if _, ok := tr.Find(text); ok {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for UI text %q", text)
}

func waitCond(t *testing.T, tr *ui.Tester, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tr.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestLiveProjectsEmptyGuideAndCreateFailurePreservesInput(t *testing.T) {
	a := NewApp()
	rpc := newFakeProjectsTransport()
	lc := attachLiveClient(a, rpc, t.TempDir())

	a.GoTo(12)
	tr, cleanup := newLiveProjectsTester(a, lc, 1200, 820)
	defer cleanup()
	lc.Refresh()

	// Empty service shows creation guide.
	waitUntilText(t, tr, "服务中暂无项目 Bot", 2*time.Second)

	st := liveProjectsStateOf(a, lc)
	defer st.dispose()
	st.startCreateProject()

	// Fill form and simulate server failure -> input must be preserved and error shown.
	st.form.Name.Set("AlphaApp")
	st.form.BotName.Set("Alpha Bot")
	st.form.NewRoot.Set("E:/Work/AlphaApp")
	st.addRootToForm()
	st.togglePermission("write") // Must auto-include "execute".
	st.mu.Lock()
	hasExec := slices.Contains(st.form.Permissions, "execute")
	hasWrite := slices.Contains(st.form.Permissions, "write")
	st.mu.Unlock()
	if !hasExec || !hasWrite {
		t.Fatalf("expected toggling write to include execute, got perms=%v", st.form.Permissions)
	}

	rpc.mu.Lock()
	rpc.failCreateErr = errors.New("FORBIDDEN: 目录未获本机授权")
	rpc.mu.Unlock()

	st.submitForm()
	waitUntilText(t, tr, "创建项目失败：FORBIDDEN: 目录未获本机授权", 2*time.Second)

	// Verify inputs were preserved.
	st.mu.Lock()
	rootsLen := len(st.form.Roots)
	st.mu.Unlock()
	if st.form.Name.Peek() != "AlphaApp" || st.form.BotName.Peek() != "Alpha Bot" || rootsLen != 1 {
		t.Fatalf("form inputs lost after failure: name=%q bot=%q roots=%d", st.form.Name.Peek(), st.form.BotName.Peek(), rootsLen)
	}

	// Retry succeeds and initializes 4 role sessions.
	rpc.mu.Lock()
	rpc.failCreateErr = nil
	rpc.mu.Unlock()
	st.submitForm()

	waitUntilText(t, tr, "进入项目主聊", 2*time.Second)
	waitUntilText(t, tr, "项目监听", 2*time.Second)
}

func TestLiveProjectsEditPauseResumeAndSessionIsolation(t *testing.T) {
	a := NewApp()
	rpc := newFakeProjectsTransport()
	pid := "proj-1"
	rpc.projects = []liveProject{
		{
			ID:           pid,
			Revision:     1,
			Name:         "RoamBlocks",
			BotName:      "RoamBlocks 工程 Bot",
			Avatar:       p12AvatarEng,
			Roots:        []string{"E:/Work/RoamBlocks"},
			Permissions:  []string{"execute", "write", "workspace.files.read"},
			Release:      "manual",
			ReviewMode:   "manual",
			MaxReworks:   2,
			GrantVersion: 1,
			State:        "active",
		},
	}
	rpc.projectSessions[pid] = []liveSession{
		{ID: "sess-1-main", ProjectID: &pid, Revision: 1, Title: "RoamBlocks 工程 Bot", Role: "main"},
		{ID: "sess-1-listener", ProjectID: &pid, Revision: 1, Title: "项目监听", Role: "listener"},
		{ID: "sess-1-planner", ProjectID: &pid, Revision: 1, Title: "项目统筹", Role: "planner"},
	}
	rpc.messages[liveScopeKey("", "main")] = []liveMessage{
		{ID: "m-priv", SessionID: "main", Role: "assistant", Text: "私人主聊历史消息", State: "completed"},
	}
	rpc.messages[liveScopeKey(pid, "sess-1-main")] = []liveMessage{
		{ID: "m-proj", ProjectID: &pid, SessionID: "sess-1-main", Role: "assistant", Text: "项目主聊历史消息", State: "completed"},
	}

	lc := attachLiveClient(a, rpc, t.TempDir())

	a.GoTo(12)
	tr, cleanup := newLiveProjectsTester(a, lc, 1200, 820)
	defer cleanup()
	lc.Refresh()

	waitUntilText(t, tr, "RoamBlocks 工程 Bot", 2*time.Second)
	waitUntilText(t, tr, "项目统筹", 2*time.Second)

	st := liveProjectsStateOf(a, lc)
	defer st.dispose()

	// Create, rename, and archive a private topic.
	st.newTopicTitle.Set("发布复盘专题")
	st.createTopic()
	waitUntilText(t, tr, "发布复盘专题", 2*time.Second)

	st.mu.Lock()
	var topicSess liveSession
	for _, s := range st.privateSessions {
		if s.Role == "topic" {
			topicSess = s
			break
		}
	}
	st.mu.Unlock()
	if topicSess.ID == "" {
		t.Fatal("expected created topic in privateSessions")
	}

	st.startRenameTopic(topicSess)
	st.renameTitle.Set("发布复盘专题 v2")
	st.commitRenameTopic(topicSess)
	waitUntilText(t, tr, "发布复盘专题 v2", 2*time.Second)

	// Edit project with CONFLICT failure -> preserves input and shows error.
	st.mu.Lock()
	proj := st.projects[0]
	st.mu.Unlock()
	st.startEditProject(proj)
	st.form.Name.Set("RoamBlocks-Edited")
	rpc.mu.Lock()
	rpc.failUpdateErr = errors.New("CONFLICT: revision mismatch")
	rpc.mu.Unlock()
	st.submitForm()
	waitUntilText(t, tr, "保存项目配置失败：CONFLICT: revision mismatch", 2*time.Second)
	if st.form.Name.Peek() != "RoamBlocks-Edited" {
		t.Fatalf("expected edited name preserved on conflict, got %q", st.form.Name.Peek())
	}
	st.cancelForm()

	// Pause and resume project.
	st.mu.Lock()
	proj = st.projects[0]
	st.mu.Unlock()
	st.changeProjectState(proj, "paused")
	waitUntilText(t, tr, "恢复项目", 2*time.Second)

	st.mu.Lock()
	proj = st.projects[0]
	st.mu.Unlock()
	st.changeProjectState(proj, "active")
	waitUntilText(t, tr, "暂停项目", 2*time.Second)

	// Enter project main chat via session.get + OpenSession -> page 1 shows isolated project history.
	st.openVerifiedSession(pid, "sess-1-main")
	waitCond(t, tr, 2*time.Second, func() bool {
		return a.Page() == 1 && lc.ProjectID() == pid && lc.SessionID() == "sess-1-main"
	}, "open project main session")
	waitUntilText(t, tr, "项目主聊历史消息", 2*time.Second)
	if _, ok := tr.Find("私人主聊历史消息"); ok {
		t.Fatal("private history leaked into project main chat")
	}

	// Switch back to private main chat -> isolated private history.
	lc.OpenSession("", "main")
	waitCond(t, tr, 2*time.Second, func() bool {
		return lc.ProjectID() == "" && lc.SessionID() == "main"
	}, "switch back to private main session")
	waitUntilText(t, tr, "私人主聊历史消息", 2*time.Second)
	if _, ok := tr.Find("项目主聊历史消息"); ok {
		t.Fatal("project history leaked into private main chat")
	}

	// Event subscription refreshes on project.changed and dispose unsubscribes.
	a.GoTo(12)
	rpc.mu.Lock()
	rpc.projects[0].Name = "RoamBlocks-Updated"
	rpc.mu.Unlock()
	rpc.pushEvent("project.changed", &pid, map[string]any{"id": pid, "revision": 4})
	waitUntilText(t, tr, "RoamBlocks-Updated", 2*time.Second)

	st.dispose()
}

func TestLiveProjectsDemoModeRemainsIsolated(t *testing.T) {
	a := NewApp()
	if liveFor(a) != nil {
		t.Fatal("expected nil liveClient in demo mode")
	}
	a.GoTo(12)
	tr, cleanup := newLiveProjectsTester(a, nil, 1200, 820)
	defer cleanup()
	tr.Frame()

	// Demo page 12 must still render its demo content, not liveProjectsPageDraw.
	if _, ok := tr.Find("项目与会话工作台"); ok {
		t.Fatal("live projects UI leaked into Demo mode")
	}
}

func TestLiveProjectsShowcase(t *testing.T) {
	outPath := os.Getenv("MIO_CAPTURE_213")
	if outPath == "" {
		return
	}

	a := NewApp()
	rpc := newFakeProjectsTransport()
	pid1 := "proj-roamblocks"
	pid2 := "proj-docs"
	rpc.projects = []liveProject{
		{
			ID:           pid1,
			Revision:     3,
			Name:         "RoamBlocks",
			BotName:      "RoamBlocks 工程 Bot",
			Description:  "Mio 原生桌面与协调服务主仓，受限目录与独立审查已启用。",
			Avatar:       p12AvatarEng,
			Roots:        []string{"D:/Workspace/RoamBlocks"},
			Permissions:  []string{"execute", "write", "watch", "review", "workspace.files.read", "workspace.files.write", "workspace.terminal"},
			Loops:        liveProjectLoops{Development: true, Collection: true, Improvement: false},
			Release:      "reviewed",
			ReviewMode:   "automatic",
			MaxReworks:   2,
			GrantVersion: 4,
			State:        "active",
		},
		{
			ID:           pid2,
			Revision:     1,
			Name:         "Mio-Docs",
			BotName:      "文档维护 Bot",
			Avatar:       p12AvatarBot2,
			Roots:        []string{"D:/Workspace/Mio-Docs"},
			Permissions:  []string{"watch", "workspace.files.read"},
			Release:      "manual",
			ReviewMode:   "manual",
			MaxReworks:   1,
			GrantVersion: 1,
			State:        "paused",
		},
	}
	rpc.privateSessions = []liveSession{
		{ID: "main", Title: "Mio", Role: "private", Revision: 1},
		{ID: "topic-1", Title: "第三期桌面接线专题", Role: "topic", Revision: 2},
		{ID: "topic-2", Title: "API 契约核对", Role: "topic", Revision: 1},
	}
	rpc.projectSessions[pid1] = []liveSession{
		{ID: "sess-rb-main", ProjectID: &pid1, Revision: 1, Title: "RoamBlocks 工程 Bot", Role: "main"},
		{ID: "sess-rb-listener", ProjectID: &pid1, Revision: 1, Title: "项目监听", Role: "listener"},
		{ID: "sess-rb-planner", ProjectID: &pid1, Revision: 1, Title: "项目统筹", Role: "planner"},
		{ID: "sess-rb-reviewer", ProjectID: &pid1, Revision: 1, Title: "独立审查", Role: "reviewer"},
	}

	lc := attachLiveClient(a, rpc, t.TempDir())

	a.GoTo(12)
	tr, cleanup := newLiveProjectsTester(a, lc, 1440, 900)
	defer cleanup()
	lc.Refresh()

	waitUntilText(t, tr, "第三期桌面接线专题", 2*time.Second)
	waitUntilText(t, tr, "进入项目主聊", 2*time.Second)

	img := tr.Image()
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
