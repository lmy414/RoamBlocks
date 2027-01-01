package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type fakeProjectsTransport struct {
	mu                  sync.Mutex
	calls               []string
	keys                []string
	projects            []liveProject
	privateSessions     []liveSession
	projectSessions     map[string][]liveSession
	messages            map[string][]liveMessage
	drafts              map[string]liveDraft
	failCreateErr       error
	failUpdateErr       error
	failStateErr        error
	failTopicErr        error
	pickPath            *string
	pickErr             error
	failModelErr        error
	modelOptions        []liveProjectModelOffer
	model               *liveProjectModel
	modelRevision       int64
	writes              []map[string]any
	holdSessions        <-chan struct{}
	sessionEntered      chan struct{}
	projectSessionCalls int
	eventCh             chan json.RawMessage
	nextSeq             int64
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

func (f *fakeProjectsTransport) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if key != "" {
		f.keys = append(f.keys, key)
	}
	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)
	if key != "" {
		f.writes = append(f.writes, p)
	}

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
	case "project.pickRoot":
		if len(p) != 0 || projectID != "" {
			return errors.New("invalid picker arguments")
		}
		if f.pickErr != nil {
			return f.pickErr
		}
		return encodeOut(map[string]any{"path": f.pickPath})
	case "model.catalog":
		return encodeOut(f.modelOptions)
	case "model.list":
		return encodeOut(map[string]any{"items": []any{
			map[string]any{"role": "listener", "revision": 3, "sessionId": nil},
			map[string]any{"role": "main", "revision": f.modelRevision, "sessionId": nil, "model": f.model},
		}, "next": nil})
	case "model.set":
		if f.failModelErr != nil {
			return f.failModelErr
		}
		if p["role"] != "main" || p["sessionId"] != nil || p["revision"] != float64(f.modelRevision) || projectID == "" || key == "" {
			return errors.New("invalid model mutation")
		}
		buf, _ := json.Marshal(p["model"])
		_ = json.Unmarshal(buf, &f.model)
		f.modelRevision++
		return encodeOut(f.model)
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
				// Like the service, updates merge only the keys in changes.
				_ = json.Unmarshal(changesRaw, &f.projects[i])
				f.projects[i].Revision++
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
		f.projectSessionCalls++
		result := encodeOut(map[string]any{"items": f.projectSessions[projectID]})
		if hold := f.holdSessions; hold != nil {
			f.mu.Unlock()
			select {
			case f.sessionEntered <- struct{}{}:
			case <-ctx.Done():
			}
			select {
			case <-hold:
			case <-ctx.Done():
			}
			f.mu.Lock()
		}
		return result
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
		return fmt.Errorf("unexpected method: %s", method)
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

const liveProjectsWait = 3 * time.Second

func liveProjectsClick(t *testing.T, tr *ui.Tester, label string) {
	t.Helper()
	waitUntilText(t, tr, label, liveProjectsWait)
	if err := tr.Click(label); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
}

func liveProjectsType(t *testing.T, tr *ui.Tester, label, text string) {
	t.Helper()
	liveProjectsClick(t, tr, label)
	tr.Key(ui.Cmd, ui.KeyA)
	tr.Type(text)
	tr.Frame()
}

func newLiveProjectsScenario(t *testing.T, rpc *fakeProjectsTransport, w, h float32) (*App, *liveClient, *ui.Tester) {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	a.GoTo(12)
	tr, cleanup := newLiveProjectsTester(a, lc, w, h)
	t.Cleanup(func() {
		liveProjectsStateOf(a, lc).dispose()
		cleanup()
	})
	lc.Refresh()
	return a, lc, tr
}

func TestLiveProjectsCreateWithoutDirectoryOpensMainChat(t *testing.T) {
	rpc := newFakeProjectsTransport()
	a, lc, tr := newLiveProjectsScenario(t, rpc, 1200, 820)
	liveProjectsClick(t, tr, "新建 Bot")
	liveProjectsType(t, tr, "Bot 名称", "样例聊天 Bot")
	liveProjectsType(t, tr, "项目名称", "样例聊天项目")
	liveProjectsClick(t, tr, "创建 Bot")
	liveProjectsClick(t, tr, "项目主聊")
	waitCond(t, tr, liveProjectsWait, func() bool {
		return a.Page() == 1 && lc.ProjectID() == "proj-1" && lc.SessionID() == "sess-proj-1-main"
	}, "open the main chat of the project created without a directory")

	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	if len(rpc.projects) != 1 || len(rpc.projects[0].Roots) != 0 || len(rpc.writes) != 1 {
		t.Fatal("expected exactly one project created without roots")
	}
	if _, sent := rpc.writes[0]["roots"]; sent {
		t.Fatal("create without directory should leave roots to the service default")
	}
	for _, call := range rpc.calls {
		if call == "project.pickRoot" {
			t.Fatal("creating without directory should not open the picker")
		}
	}
}

func TestLiveProjectsCreateUsesPickerAndServerDefaults(t *testing.T) {
	rpc := newFakeProjectsTransport()
	_, _, tr := newLiveProjectsScenario(t, rpc, 1200, 820)
	waitUntilText(t, tr, "还没有项目 Bot", liveProjectsWait)
	liveProjectsClick(t, tr, "新建 Bot")
	liveProjectsType(t, tr, "Bot 名称", "样例工程 Bot")
	liveProjectsType(t, tr, "项目名称", "样例工程")

	root := filepath.Join(t.TempDir(), "sample")
	rpc.mu.Lock()
	rpc.pickPath = &root
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "选择目录")
	waitUntilText(t, tr, filepath.Base(root), liveProjectsWait)
	rpc.mu.Lock()
	rpc.pickPath = nil
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "更换目录")
	waitUntilText(t, tr, "更换目录", liveProjectsWait)
	waitUntilText(t, tr, filepath.Base(root), liveProjectsWait)

	rpc.mu.Lock()
	rpc.failCreateErr = errors.New("目录暂不可用")
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "创建 Bot")
	waitUntilText(t, tr, "创建项目失败：目录暂不可用", liveProjectsWait)
	waitUntilText(t, tr, filepath.Base(root), liveProjectsWait)
	rpc.mu.Lock()
	rpc.failCreateErr = nil
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "创建 Bot")
	for _, role := range []string{"项目主聊", "项目监听", "项目统筹", "独立审查"} {
		waitUntilText(t, tr, role, liveProjectsWait)
	}
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	if len(rpc.projects) != 1 || rpc.projects[0].Name != "样例工程" || rpc.projects[0].BotName != "样例工程 Bot" {
		t.Fatalf("wrong created project: %+v", rpc.projects)
	}
	if roots := rpc.projects[0].Roots; len(roots) != 1 || roots[0] != root {
		t.Fatal("the picker receipt was not retained after cancellation and retry")
	}
	if len(rpc.writes) != 2 || rpc.keys[0] != rpc.keys[1] {
		t.Fatalf("unchanged retry did not reuse the write key: %d writes", len(rpc.writes))
	}
	for _, payload := range rpc.writes {
		for _, key := range []string{"permissions", "loops", "release", "reviewMode", "maxReworks"} {
			if _, present := payload[key]; present {
				t.Fatalf("request contained policy field %q", key)
			}
		}
	}
}

func seedLiveProjects(rpc *fakeProjectsTransport) string {
	pid := "proj-1"
	rpc.projects = []liveProject{{
		ID: pid, Revision: 1, Name: "示例项目", BotName: "示例工程 Bot", Avatar: p12AvatarEng,
		State: "active", Permissions: []string{"execute", "write"}, Loops: liveProjectLoops{Collection: true},
		Release: "reviewed", ReviewMode: "automatic", MaxReworks: 1, GrantVersion: 4,
	}}
	rpc.projectSessions[pid] = []liveSession{
		{ID: "proj-main", ProjectID: &pid, Title: "示例工程 Bot", Role: "main", Revision: 1},
		{ID: "proj-listen", ProjectID: &pid, Title: "项目监听", Role: "listener", Revision: 1},
	}
	return pid
}

func TestLiveProjectsEditPauseResumeAndSessionIsolation(t *testing.T) {
	rpc := newFakeProjectsTransport()
	pid := seedLiveProjects(rpc)
	rootA := filepath.Join(t.TempDir(), "sample-a")
	rootB := filepath.Join(t.TempDir(), "sample-b")
	rpc.projects[0].Roots = []string{rootA, rootB}
	rpc.messages[liveScopeKey(pid, "proj-listen")] = []liveMessage{{ID: "m1", ProjectID: &pid, SessionID: "proj-listen", Text: "项目记录", Role: "assistant", State: "completed"}}
	a, lc, tr := newLiveProjectsScenario(t, rpc, 1200, 820)
	liveProjectsClick(t, tr, "示例工程 Bot")
	waitUntilText(t, tr, "项目监听", liveProjectsWait)
	if lc.SessionID() != "main" || lc.ProjectID() != "" {
		t.Fatal("expanding a project changed the active session")
	}
	liveProjectsClick(t, tr, "暂停项目")
	liveProjectsClick(t, tr, "恢复项目")
	waitUntilText(t, tr, "暂停项目", liveProjectsWait)

	if err := tr.RightClick("示例工程 Bot"); err != nil {
		t.Fatal(err)
	}
	liveProjectsClick(t, tr, "编辑 Bot")
	waitUntilText(t, tr, filepath.Base(rootA), liveProjectsWait)
	liveProjectsType(t, tr, "Bot 名称", "新 Bot 名称")
	rpc.mu.Lock()
	rpc.failUpdateErr = errors.New("CONFLICT: revision mismatch")
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "保存项目失败：CONFLICT: revision mismatch", liveProjectsWait)
	rpc.mu.Lock()
	rpc.failUpdateErr = nil
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "新 Bot 名称", liveProjectsWait)
	rpc.mu.Lock()
	p := rpc.projects[0]
	last := rpc.writes[len(rpc.writes)-1]["changes"].(map[string]any)
	rpc.mu.Unlock()
	if len(last) != 1 || last["botName"] != "新 Bot 名称" || len(p.Permissions) != 2 || !p.Loops.Collection || p.Release != "reviewed" || p.ReviewMode != "automatic" || p.MaxReworks != 1 || len(p.Roots) != 2 {
		t.Fatalf("profile update did not preserve existing policy: %+v / %+v", last, p)
	}
	liveProjectsClick(t, tr, "项目监听")
	waitCond(t, tr, liveProjectsWait, func() bool { return a.Page() == 1 && lc.ProjectID() == pid && lc.SessionID() == "proj-listen" }, "verified role session")
	waitUntilText(t, tr, "项目记录", liveProjectsWait)

	a.GoTo(12)
	rpc.mu.Lock()
	rpc.projects[0].BotName = "外部更新名称"
	rpc.projects[0].Revision++
	rpc.mu.Unlock()
	rpc.pushEvent("project.changed", &pid, map[string]any{"id": pid})
	waitUntilText(t, tr, "外部更新名称", liveProjectsWait)
}

func TestLiveProjectsTopicsInNarrowSettings(t *testing.T) {
	rpc := newFakeProjectsTransport()
	a, lc, tr := newLiveProjectsScenario(t, rpc, 390, 796)
	liveProjectsClick(t, tr, "私人专题")
	liveProjectsType(t, tr, "新专题标题", "本地专题")
	liveProjectsClick(t, tr, "新建专题")
	waitUntilText(t, tr, "本地专题", liveProjectsWait)
	liveProjectsClick(t, tr, "专题操作")
	liveProjectsClick(t, tr, "改名")
	liveProjectsType(t, tr, "专题标题", "新专题名")
	liveProjectsClick(t, tr, "保存标题")
	waitUntilText(t, tr, "新专题名", liveProjectsWait)
	liveProjectsClick(t, tr, "专题操作")
	liveProjectsClick(t, tr, "归档专题")
	liveProjectsClick(t, tr, "显示已归档")
	liveProjectsClick(t, tr, "专题操作")
	liveProjectsClick(t, tr, "恢复专题")
	waitCond(t, tr, liveProjectsWait, func() bool {
		rpc.mu.Lock()
		defer rpc.mu.Unlock()
		return len(rpc.privateSessions) == 2 && !rpc.privateSessions[1].Archived
	}, "restore topic")
	liveProjectsClick(t, tr, "新专题名")
	waitCond(t, tr, liveProjectsWait, func() bool { return a.Page() == 1 && lc.ProjectID() == "" && lc.SessionID() == "topic-2" }, "verified private topic")
}

func TestLiveProjectsModelFailureRetriesWithoutCreatingAgain(t *testing.T) {
	rpc := newFakeProjectsTransport()
	root := filepath.Join(t.TempDir(), "sample")
	rpc.pickPath = &root
	rpc.modelOptions = []liveProjectModelOffer{{Provider: "local", Model: "Sample", Thinking: []string{"low", "high"}}}
	rpc.failModelErr = errors.New("模型暂不可用")
	a, _, tr := newLiveProjectsScenario(t, rpc, 1200, 820)
	openLiveProjectEditor(a, "")
	liveProjectsType(t, tr, "Bot 名称", "工程 Bot")
	liveProjectsType(t, tr, "项目名称", "项目示例")
	liveProjectsClick(t, tr, "选择目录")
	waitUntilText(t, tr, filepath.Base(root), liveProjectsWait)
	liveProjectsClick(t, tr, "默认模型（主聊）")
	liveProjectsClick(t, tr, "local / Sample")
	liveProjectsClick(t, tr, "推理强度")
	liveProjectsClick(t, tr, "高")
	liveProjectsClick(t, tr, "创建 Bot")
	waitUntilText(t, tr, "项目资料已保存。默认模型未保存：模型暂不可用", liveProjectsWait)
	rpc.mu.Lock()
	rpc.failModelErr = nil
	rpc.mu.Unlock()
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "项目 Bots", liveProjectsWait)
	rpc.mu.Lock()
	if len(rpc.projects) != 1 || len(rpc.writes) != 3 || rpc.keys[1] != rpc.keys[2] || rpc.model == nil || rpc.model.Thinking != "high" {
		rpc.mu.Unlock()
		t.Fatal("partial model failure recreated the project, changed retry key, or lost model selection")
	}
	id := rpc.projects[0].ID
	rpc.mu.Unlock()
	openLiveProjectEditor(a, id)
	waitUntilText(t, tr, "高", liveProjectsWait)
	liveProjectsClick(t, tr, "默认模型（主聊）")
	liveProjectsClick(t, tr, "继承默认")
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "项目 Bots", liveProjectsWait)
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	if rpc.model != nil || len(rpc.writes) != 4 {
		t.Fatal("inheritance must clear only the project main role override")
	}
}

func TestLiveProjectsSessionReadsCoalesceAndRefreshAfterEvent(t *testing.T) {
	rpc := newFakeProjectsTransport()
	pid := seedLiveProjects(rpc)
	gate := make(chan struct{})
	rpc.holdSessions, rpc.sessionEntered = gate, make(chan struct{}, 10)
	a, lc, tr := newLiveProjectsScenario(t, rpc, 1200, 820)
	waitUntilText(t, tr, "示例工程 Bot", liveProjectsWait)
	st := liveProjectsStateOf(a, lc)
	st.loadProjectSessions(pid)
	select {
	case <-rpc.sessionEntered:
	case <-time.After(liveProjectsWait):
		t.Fatal("session request never arrived")
	}
	st.selectProject(pid)
	st.loadProjectSessions(pid)
	st.refreshProjectSessions(pid)
	rpc.mu.Lock()
	rpc.projectSessions[pid] = append(rpc.projectSessions[pid], liveSession{ID: "proj-plan", ProjectID: &pid, Title: "项目统筹", Role: "planner", Revision: 1})
	rpc.holdSessions = nil
	rpc.mu.Unlock()
	close(gate)
	waitUntilText(t, tr, "项目统筹", liveProjectsWait)
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	if rpc.projectSessionCalls != 2 { // One request in flight, then one to cover the event.
		t.Fatalf("project session.list called %d times", rpc.projectSessionCalls)
	}
	if lc.ProjectID() != "" || lc.SessionID() != "main" {
		t.Fatal("coalesced reads changed active scope")
	}
}

func TestLiveProjectsDemoModeRemainsIsolated(t *testing.T) {
	a := NewApp()
	a.GoTo(12)
	openLiveProjectEditor(a, "")
	tr, cleanup := newLiveProjectsTester(a, nil, 1200, 820)
	defer cleanup()
	tr.Frame()
	if _, ok := tr.Find("新建 Bot"); ok || liveFor(a) != nil {
		t.Fatal("live projects UI leaked into Demo mode")
	}
}

func TestLiveProjectsShowcase(t *testing.T) {
	outPath := os.Getenv("MIO_CAPTURE_251")
	if outPath == "" {
		return
	}
	rpc := newFakeProjectsTransport()
	seedLiveProjects(rpc)
	rpc.projects[0].Description = "维护示例项目的文档与测试"
	rpc.projects[0].Roots = []string{filepath.Join(t.TempDir(), "示例工程目录")}
	rpc.modelOptions = []liveProjectModelOffer{{Provider: "local", Model: "Sample", Thinking: []string{"low", "high"}}}
	_, _, tr, drain := openNavFixture(t, rpc, 1440, 900)
	liveProjectsClick(t, tr, "设置")
	liveProjectsClick(t, tr, "Bot 与项目")
	liveProjectsClick(t, tr, "编辑")
	switchWaitCondDrain(t, liveProjectsWait, drain, func() bool {
		tr.Frame()
		return tr.HasText("更换目录") && tr.HasText("继承默认")
	}, "project editor and model in settings shell")
	navRequire(t, tr, "返回工作台")
	navRequire(t, tr, "Bot 与项目")
	waitUntilText(t, tr, "默认模型（主聊）", liveProjectsWait)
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

func TestLiveProjectsNarrowEditorReselectsPrimaryWithoutDroppingOtherRoots(t *testing.T) {
	rpc := newFakeProjectsTransport()
	pid := seedLiveProjects(rpc)
	dir := t.TempDir()
	primary := filepath.Join(dir, "sample-primary")
	secondary := filepath.Join(dir, "sample-secondary")
	rpc.projects[0].Roots = []string{primary, secondary}
	rpc.pickPath = &primary
	a, _, tr := newLiveProjectsScenario(t, rpc, 390, 480)
	openLiveProjectEditor(a, pid)
	liveProjectsClick(t, tr, "更换目录")
	waitUntilText(t, tr, "更换目录", liveProjectsWait)
	tr.Scroll(ui.Point{X: 195, Y: 285}, 0, 1100)
	tr.Frame()
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "项目 Bots", liveProjectsWait)
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	if len(rpc.writes) != 1 {
		t.Fatalf("reselecting the current root should send one update, got %d", len(rpc.writes))
	}
	patch := rpc.writes[0]["changes"].(map[string]any)
	roots, _ := patch["roots"].([]any)
	if len(patch) != 1 || len(roots) != 2 || roots[0] != primary || roots[1] != secondary {
		t.Fatal("directory reauthorization changed existing additional roots or policy")
	}
}

func TestLiveProjectsSidebarEntryKeepsSelectedTopicAndDraft(t *testing.T) {
	rpc := liveNavFixture()
	rpc.projects[0].Revision = 1
	rpc.projects[0].Name = "星图工程"
	a, lc, tr, drain := openNavFixture(t, rpc, 1440, 900)
	navWaitCatalog(t, a, lc, tr, drain)
	liveProjectsClick(t, tr, "读书笔记")
	switchWaitCondDrain(t, liveProjectsWait, drain, func() bool {
		snap := lc.Snapshot()
		return snap.ProjectID == "" && snap.SessionID == "topic" && a.Page() == 1
	}, "private topic selected from workbench")
	lc.UpdateDraftText("留在专题内的草稿")
	tr.Frame()

	liveProjectsClick(t, tr, "新建项目 Bot")
	if a.Page() != 12 || lc.SessionID() != "topic" {
		t.Fatal("new Bot did not enter settings or switched the active topic")
	}
	navRequire(t, tr, "创建 Bot")
	navRequire(t, tr, "选择目录")
	navRequire(t, tr, "Bot 与项目")
	liveProjectsClick(t, tr, "取消")
	liveProjectsClick(t, tr, "返回工作台")

	bot := navRequire(t, tr, "星图 Bot")
	tr.RightClickAt(bot.Center())
	tr.Frame()
	liveProjectsClick(t, tr, "编辑项目 Bot")
	switchWaitCondDrain(t, liveProjectsWait, drain, func() bool {
		tr.Frame()
		st := liveProjectsStateOf(a, lc)
		st.mu.Lock()
		defer st.mu.Unlock()
		return a.Page() == 12 && st.form != nil && st.form.project.ID == "atlas" && st.form.name.Peek() == "星图工程"
	}, "project defaults loaded for sidebar right-click edit")
	navRequire(t, tr, "保存")
	liveProjectsClick(t, tr, "取消")
	liveProjectsClick(t, tr, "返回工作台")
	if a.Page() != 1 || lc.ProjectID() != "" || lc.SessionID() != "topic" || lc.Snapshot().DraftText != "留在专题内的草稿" {
		t.Fatal("returning from project settings did not preserve the topic and draft")
	}
	navRequire(t, tr, "读书笔记")
}
