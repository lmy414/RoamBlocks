package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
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

type searchTestTransport struct {
	mu          sync.Mutex
	calls       []string
	searchFn    func(projID string, p map[string]any) (any, error)
	searchFiles func(projID string, p map[string]any) (any, error)
	sessionList func(projID string, p map[string]any) (any, error)
	eventCh     chan json.RawMessage
}

func newSearchTestTransport() *searchTestTransport {
	return &searchTestTransport{
		eventCh: make(chan json.RawMessage, 16),
	}
}

func (f *searchTestTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *searchTestTransport) Call(_ context.Context, method, projID string, params any, _ string, out any) error {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	sFn := f.searchFn
	sfFn := f.searchFiles
	slFn := f.sessionList
	f.mu.Unlock()

	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

	encode := func(v any) error {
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
		return encode(map[string]any{"available": true, "reason": "", "workspace": true, "cursor": 1})
	case "session.list":
		if slFn != nil {
			res, err := slFn(projID, p)
			if err != nil {
				return err
			}
			return encode(res)
		}
		return encode(map[string]any{
			"items": []liveSession{
				{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			},
			"next": nil,
		})
	case "message.list":
		var items []liveMessage
		var next *int64
		if p["sessionId"] == "sess_1" {
			for i := 0; i < 25; i++ {
				items = append(items, liveMessage{ID: fmt.Sprintf("earlier_%d", i), ProjectID: strPtr("proj_1"),
					SessionID: "sess_1", Role: "owner", Text: fmt.Sprintf("前序消息 %02d", i), State: "completed", Revision: 1, CreatedAt: int64(i + 1)})
			}
			cursor := int64(25)
			next = &cursor
		}
		return encode(map[string]any{"items": items, "next": next})
	case "message.get":
		if projID != "proj_1" || p["id"] != "msg_1" || p["sessionId"] != "sess_1" {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到指定消息"}
		}
		return encode(liveMessage{ID: "msg_1", ProjectID: strPtr(projID), SessionID: "sess_1", Role: "owner",
			Text: "目标消息正文", State: "completed", Revision: 1, CreatedAt: 100})
	case "project.list":
		return encode(map[string]any{
			"items": []map[string]any{
				{"id": "proj_1", "name": "项目一", "botName": "Bot1", "state": "active", "permissions": []string{"workspace.files.read"}},
			},
			"next": nil,
		})
	case "project.get":
		return encode(map[string]any{
			"id": projID, "name": "项目一", "botName": "Bot1", "state": "active", "permissions": []string{"workspace.files.read"},
		})
	case "task.get":
		id, _ := p["id"].(string)
		if id == "" {
			id = "task_2"
		}
		return encode(map[string]any{
			"id": id, "projectId": "proj_1", "sessionId": "sess_2",
			"title": "目标任务二详情", "text": "任务详情正文", "criteria": "通过验收",
			"state": "running", "round": 1, "revision": 1, "createdAt": 100, "updatedAt": 100,
		})
	case "step.list", "delivery.list", "task.list":
		return encode(map[string]any{"items": []any{}, "next": nil})
	case "workspace.roots":
		return encode([]map[string]any{{"rootId": "root_1", "name": "主工作区"}})
	case "workspace.files.list":
		return encode([]map[string]any{{"name": "target.go", "kind": "file", "size": 128, "version": "v1"}})
	case "workspace.files.read":
		if projID != "proj_1" || p["rootId"] != "root_1" || p["path"] != "src/target.go" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "不是目标文件的授权根"}
		}
		return encode(map[string]any{"text": "package main\n// located target file\n", "version": "v1", "size": 36})
	case "draft.get":
		return encode(nil)
	case "search":
		if sFn != nil {
			res, err := sFn(projID, p)
			if err != nil {
				return err
			}
			return encode(res)
		}
		return encode(map[string]any{"items": []liveSearchHit{}, "next": nil})
	case "search.files":
		if sfFn != nil {
			res, err := sfFn(projID, p)
			if err != nil {
				return err
			}
			return encode(res)
		}
		return encode(map[string]any{"items": []liveFileHit{}, "truncated": false})
	default:
		return encode(map[string]any{})
	}
}

func (f *searchTestTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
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

func (f *searchTestTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *searchTestTransport) Close() error { return nil }

func strPtr(s string) *string { return &s }

func liveSearchWaitUntil(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	dl := time.Now().Add(3 * time.Second)
	for time.Now().Before(dl) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func newLiveTester(a *App, lc *liveClient, w, h float32) *ui.Tester {
	return ui.NewTester(func() {
		if lc != nil {
			lc.SetPostMain(ui.Current().Post)
		}
		a.View()
	}, w, h)
}

func TestLiveSearchPaletteNoDemoDataAndEntries(t *testing.T) {
	a := NewApp()
	ft := newSearchTestTransport()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	tt := newLiveTester(a, lc, 1280, 800)
	defer func() {
		_ = lc.Close()
		tt.Close()
	}()

	// 打开侧栏搜索入口 -> 原位打开实时命令面板，绝不显示 Demo 固定数据。
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click sidebar 搜索: %v", err)
	}
	tt.Frame()
	if !a.palette.Peek() {
		t.Fatal("expected palette to open in live mode")
	}
	texts := strings.Join(tt.Texts(), "\n")
	for _, forbidden := range []string{"侧栏与看板去杂乱", "v0.3.17 可用", "RoamBlocks 工程 Bot"} {
		if strings.Contains(texts, forbidden) {
			t.Fatalf("live palette leaked demo string %q", forbidden)
		}
	}
	if !strings.Contains(texts, "Mio 主聊") || !strings.Contains(texts, "刷新服务状态与会话") {
		t.Fatalf("expected live quick entries in palette, got %q", texts)
	}

	// Esc 关闭后注销面板的事件订阅，只保留右栏自身的订阅，不泄漏订阅者。
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if a.palette.Peek() {
		t.Fatal("expected Esc to close live palette")
	}
	lc.mu.Lock()
	subCount := len(lc.subscribers)
	lc.mu.Unlock()
	if subCount != 1 {
		t.Fatalf("expected 1 subscriber (PaneHistory only) after palette closed, got %d", subCount)
	}

	// 直接导航第 8 页也进入实时搜索页。
	a.GoTo(8)
	tt.Frame()
	if a.Page() != 8 {
		t.Fatalf("expected page 8, got %d", a.Page())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "实时页面") {
		t.Fatalf("expected live page 8 content, got %q", tt.Texts())
	}
}

func TestLiveSearchPaginationEmptyAndLocate(t *testing.T) {
	a := NewApp()
	ft := newSearchTestTransport()
	ft.searchFn = func(_ string, p map[string]any) (any, error) {
		q, _ := p["query"].(string)
		if q == "none" {
			return map[string]any{"items": []liveSearchHit{}, "next": nil}, nil
		}
		if after, ok := p["after"].(float64); ok && after == 10 {
			return map[string]any{
				"items": []liveSearchHit{
					{Kind: "task", ID: "task_2", ProjectID: strPtr("proj_1"), SessionID: strPtr("sess_2"), Label: "目标任务二", Revision: 1},
				},
				"next": nil,
			}, nil
		}
		next := int64(10)
		return map[string]any{
			"items": []liveSearchHit{
				{Kind: "session", ID: "sess_1", ProjectID: strPtr("proj_1"), Label: "目标会话一", Revision: 1},
				{Kind: "message", ID: "msg_1", ProjectID: strPtr("proj_1"), SessionID: strPtr("sess_1"), Label: "目标消息一", Revision: 1},
			},
			"next": &next,
		}, nil
	}
	ft.searchFiles = func(projID string, p map[string]any) (any, error) {
		q, _ := p["query"].(string)
		if projID != "proj_1" || q == "none" {
			return map[string]any{"items": []liveFileHit{}, "truncated": false}, nil
		}
		return map[string]any{
			"items":     []liveFileHit{{RootID: "root_1", Path: "src/target.go", Size: 128}},
			"truncated": false,
		}, nil
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.OpenSession("proj_1", "main")

	tt := newLiveTester(a, lc, 1280, 800)
	defer func() {
		_ = lc.Close()
		tt.Close()
	}()

	a.openPalette()
	tt.Frame()

	// 1. 空结果
	if !tt.Focused(p08SearchLabel) {
		t.Fatalf("expected search input focused, got texts=%q", tt.Texts())
	}
	tt.Type("none")
	tt.Frame()
	liveSearchWaitUntil(t, fmt.Sprintf("empty result notice (q=%q texts=%v)", livePaletteStateFor(a).query.Peek(), tt.Texts()), func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "没有匹配的服务端结果")
	})

	// 2. 分页搜索 + 文件命中
	st := livePaletteStateFor(a)
	st.query.Set("target")
	liveRunSearch(lc, st, "target", "", 1, false)
	liveSearchWaitUntil(t, "page 1 results", func() bool {
		tt.Frame()
		txt := strings.Join(tt.Texts(), "\n")
		return strings.Contains(txt, "目标会话一") && strings.Contains(txt, "src/target.go") && strings.Contains(txt, "加载更多结果")
	})

	if err := tt.Click("加载更多结果"); err != nil {
		t.Fatalf("click 加载更多结果: %v", err)
	}
	liveSearchWaitUntil(t, "page 2 results", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "目标任务二")
	})

	// 3. 定位消息 -> 切换会话、高亮并滚动到目标消息
	if err := tt.Click("目标消息一"); err != nil {
		t.Fatalf("click 目标消息一: %v", err)
	}
	liveSearchWaitUntil(t, "located message highlighted and scrolled", func() bool {
		tt.Frame()
		row, ok := tt.Find("目标消息正文")
		composer, found := tt.Find("消息")
		return ok && found && row.Y >= 52 && row.Y+row.H < composer.Y && tt.HasText("已定位")
	})
	if lc.SessionID() != "sess_1" || lc.ProjectID() != "proj_1" || a.Page() != 1 {
		t.Fatalf("expected session sess_1 on page 1, got proj=%q sess=%q page=%d", lc.ProjectID(), lc.SessionID(), a.Page())
	}

	if !lc.Snapshot().HasMoreMessages {
		t.Fatal("定位不应消耗聊天的普通分页游标")
	}

	// 4. 定位文件 -> 切到 PaneFiles 并在授权根打开目标文件
	a.openPalette()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	st.query.Set("target")
	liveRunSearch(lc, st, "target", "", 1, false)
	liveSearchWaitUntil(t, "file hit visible", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "src/target.go")
	})
	if err := tt.Click("src/target.go"); err != nil {
		t.Fatalf("click src/target.go: %v", err)
	}
	tt.Frame()
	if lc.ActivePanelTab() != PaneFiles {
		t.Fatalf("expected active panel PaneFiles immediately after click, got %q (palette=%v)", lc.ActivePanelTab(), a.palette.Peek())
	}
	liveSearchWaitUntil(t, fmt.Sprintf("located file opened in authorized root (texts=%v)", tt.Texts()), func() bool {
		tt.Frame()
		txt := strings.Join(tt.Texts(), "\n")
		return strings.Contains(txt, "src/target.go") && (strings.Contains(txt, "located target file") || liveFilesStateFor(a, lc).baseText == "package main\n// located target file\n")
	})
	if lc.ActivePanelTab() != PaneFiles {
		t.Fatalf("expected active panel PaneFiles, got %q", lc.ActivePanelTab())
	}

	// 5. 定位任务 -> a.GoTo(11) 并打开对应任务详情
	a.openPalette()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	st.query.Set("target")
	liveRunSearch(lc, st, "target", "", 1, false)
	liveSearchWaitUntil(t, "load more for task", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "加载更多结果")
	})
	if err := tt.Click("加载更多结果"); err != nil {
		t.Fatal(err)
	}
	liveSearchWaitUntil(t, "task hit visible", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "目标任务二")
	})
	if err := tt.Click("目标任务二"); err != nil {
		t.Fatalf("click 目标任务二: %v", err)
	}
	liveSearchWaitUntil(t, "task detail loaded on page 11", func() bool {
		tt.Frame()
		active := liveTasksFor(a).Snapshot().ActiveTask
		return a.Page() == 11 && active != nil && active.ID == "task_2" && active.ProjectID == "proj_1" && tt.HasText("目标任务二详情")
	})
}

func TestLiveSearchStaleResponseAndAuthChange(t *testing.T) {
	a := NewApp()
	ft := newSearchTestTransport()
	releaseOld := make(chan struct{})
	var authFail bool
	var mu sync.Mutex

	ft.searchFn = func(_ string, p map[string]any) (any, error) {
		mu.Lock()
		af := authFail
		mu.Unlock()
		if af {
			return nil, &miosvc.Error{Code: "UNAUTHENTICATED", Message: "令牌已失效"}
		}
		q, _ := p["query"].(string)
		if q == "old" {
			<-releaseOld
			return map[string]any{
				"items": []liveSearchHit{{Kind: "session", ID: "old_sess", Label: "过期会话结果", Revision: 1}},
				"next":  nil,
			}, nil
		}
		return map[string]any{
			"items": []liveSearchHit{{Kind: "session", ID: "new_sess", Label: "最新会话结果", Revision: 1}},
			"next":  nil,
		}, nil
	}
	ft.searchFiles = func(_ string, _ map[string]any) (any, error) {
		mu.Lock()
		af := authFail
		mu.Unlock()
		if af {
			return nil, &miosvc.Error{Code: "FORBIDDEN", Message: "无权读取项目文件"}
		}
		return map[string]any{
			"items":     []liveFileHit{{RootID: "r1", Path: "allowed.go", Size: 10}},
			"truncated": false,
		}, nil
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.SetPostMain(func(fn func()) { fn() })
	lc.OpenSession("proj_1", "main")

	st := livePaletteStateFor(a)
	st.query.Set("old")
	liveRunSearch(lc, st, "old", "", 1, false)
	st.query.Set("new")
	liveRunSearch(lc, st, "new", "", 1, false)

	liveSearchWaitUntil(t, "new hit applied", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.hits) == 1 && st.hits[0].Label == "最新会话结果"
	})

	// 放行过期响应，绝不可覆盖当前结果。
	close(releaseOld)
	time.Sleep(30 * time.Millisecond)
	st.mu.Lock()
	if len(st.hits) != 1 || st.hits[0].Label != "最新会话结果" {
		t.Fatalf("stale response overwrote latest hits: %+v", st.hits)
	}
	st.mu.Unlock()

	// 授权失效：立即清空过期结果并记录鉴权错误。
	mu.Lock()
	authFail = true
	mu.Unlock()
	liveRunSearch(lc, st, "new", "", 1, false)
	liveSearchWaitUntil(t, "auth failure clears stale hits", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.searchAuthErr && len(st.hits) == 0 && st.filesAuthErr && len(st.files) == 0
	})
}

func TestLiveHistoryPanelPaginationAndSearch(t *testing.T) {
	a := NewApp()
	ft := newSearchTestTransport()
	ft.sessionList = func(_ string, p map[string]any) (any, error) {
		if after, ok := p["after"].(float64); ok && after == 20 {
			return map[string]any{
				"items": []liveSession{{ID: "s_p2", ProjectID: strPtr("proj_1"), Title: "第二页历史会话", Role: "executor", Revision: 1}},
				"next":  nil,
			}, nil
		}
		next := int64(20)
		return map[string]any{
			"items": []liveSession{{ID: "s_p1", ProjectID: strPtr("proj_1"), Title: "第一页历史会话", Role: "planner", Revision: 1}},
			"next":  &next,
		}, nil
	}
	ft.searchFn = func(_ string, p map[string]any) (any, error) {
		return map[string]any{
			"items": []liveSearchHit{{Kind: "session", ID: "s_hit", ProjectID: strPtr("proj_1"), Label: "命中历史会话", Revision: 1}},
			"next":  nil,
		}, nil
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.OpenSession("proj_1", "main")
	lc.SetActivePanelTab(PaneHistory)

	tt := newLiveTester(a, lc, 1280, 800)
	defer func() {
		_ = lc.Close()
		tt.Close()
	}()

	liveSearchWaitUntil(t, "history page 1 loaded", func() bool {
		tt.Frame()
		txt := strings.Join(tt.Texts(), "\n")
		return strings.Contains(txt, "第一页历史会话") && strings.Contains(txt, "加载更多")
	})

	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("click history 加载更多: %v", err)
	}
	liveSearchWaitUntil(t, "history page 2 loaded", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "第二页历史会话")
	})

	if err := tt.Click("搜索历史"); err != nil {
		t.Fatalf("focus 搜索历史: %v", err)
	}
	tt.Type("命中")
	tt.Frame()
	liveSearchWaitUntil(t, "history search hit", func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "命中历史会话")
	})
	if err := tt.Click("命中历史会话"); err != nil {
		t.Fatalf("click 命中历史会话: %v", err)
	}
	tt.Frame()
	if lc.SessionID() != "s_hit" {
		t.Fatalf("expected session s_hit after clicking history hit, got %q", lc.SessionID())
	}
}

func TestLiveSearchRealNodeIntegration(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("real node service cli.mjs not present at %s: %v", cliPath, err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}

	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	token := hex.EncodeToString(tokBytes)

	dataDir := t.TempDir()
	projRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(projRoot, "README_SYNTH.md"), []byte("synthetic readme"), 0o644); err != nil {
		t.Fatalf("write synth file: %v", err)
	}
	clientDir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "fixture.json")
	config, err := json.Marshal(map[string]any{"trustedRoots": []string{projRoot}, "workspace": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, config, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "node", cliPath, dataDir, cfg)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start services/mio: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	port := 0
	scanner := bufio.NewScanner(stdout)
	readyCh := make(chan int, 1)
	go func() {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Mio 127.0.0.1:") {
				pStr := strings.TrimPrefix(line, "Mio 127.0.0.1:")
				if p, err := strconv.Atoi(strings.TrimSpace(pStr)); err == nil {
					readyCh <- p
					return
				}
			}
		}
	}()
	select {
	case port = <-readyCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for services/mio startup")
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	rpc := func(method, project string, params any, out any) {
		t.Helper()
		key := ""
		switch method {
		case "project.create", "session.topic", "project.update":
			key = miosvc.NewKey()
		}
		if err := client.Call(ctx, method, project, params, key, out); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
	}
	var proj liveFileProject
	rpc("project.create", "", map[string]any{
		"name": "合成检索项目", "botName": "合成检索工程", "roots": []string{projRoot},
		"permissions": []string{"workspace.files.read"},
	}, &proj)
	var sessions liveSessionListResp
	rpc("session.list", proj.ID, nil, &sessions)
	var mainID string
	for _, item := range sessions.Items {
		if item.Role == "main" {
			mainID = item.ID
		}
	}
	if mainID == "" {
		t.Fatal("合成项目缺少主聊")
	}
	rpc("session.topic", "", map[string]any{"title": "合成检索私人专题"}, nil)

	a := NewApp()
	lc := attachLiveClient(a, client, clientDir)
	tt := newLiveTester(a, lc, 1440, 900)
	defer func() { _ = lc.Close(); tt.Close() }()
	lc.OpenSession(proj.ID, mainID)

	typeQuery := func(query, match string) {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		if !tt.Focused(p08SearchLabel) {
			t.Fatal("Ctrl+K 未聚焦搜索框")
		}
		tt.Type(query)
		liveSearchWaitUntil(t, match, func() bool {
			tt.Frame()
			if match == "README_SYNTH.md" {
				st := livePaletteStateFor(a)
				return len(st.files) == 1 && st.itemEls["file:"+st.files[0].RootID+":"+match].Valid()
			}
			return tt.HasText(match)
		})
	}
	typeQuery("合成检索", "合成检索私人专题")
	tt.KeyPress(0, ui.KeyEscape)
	typeQuery("README_SYNTH", "README_SYNTH.md")
	if err := tt.Click("README_SYNTH.md"); err != nil {
		t.Fatal(err)
	}
	files := liveFilesStateFor(a, lc)
	liveSearchWaitUntil(t, "授权文件读入预览", func() bool {
		tt.Frame()
		return files.baseText == "synthetic readme" && lc.ActivePanelTab() == PaneFiles
	})

	// Revoke after a result is visible, before opening it again. The service
	// must refuse even when the event stream hasn't delivered the change yet.
	typeQuery("README_SYNTH", "README_SYNTH.md")
	rpc("project.update", proj.ID, map[string]any{
		"revision": proj.Revision, "changes": map[string]any{"permissions": []string{}},
	}, nil)
	if err := tt.Click("README_SYNTH.md"); err != nil {
		t.Fatal(err)
	}
	liveSearchWaitUntil(t, "撤权后旧结果无法打开文件", func() bool {
		tt.Frame()
		return files.permLoaded && files.permError != "" && files.baseText == "" && files.selectedPath == ""
	})
	typeQuery("README_SYNTH", "[FORBIDDEN] FORBIDDEN: 缺少项目授权")
	if tt.HasText("README_SYNTH.md") {
		t.Fatal("撤权后搜索仍显示文件结果")
	}
}

func TestLiveSearchCapture231(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_231"))
	if outPath == "" {
		t.Skip("MIO_CAPTURE_231 not set")
	}

	a := NewApp()
	ft := newSearchTestTransport()
	ft.sessionList = func(_ string, _ map[string]any) (any, error) {
		return map[string]any{
			"items": []liveSession{
				{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
				{ID: "sess_s3", ProjectID: strPtr("proj_demo"), Title: "服务端检索与定位", Role: "planner", Revision: 2},
			},
			"next": nil,
		}, nil
	}
	ft.searchFn = func(_ string, _ map[string]any) (any, error) {
		return map[string]any{
			"items": []liveSearchHit{
				{Kind: "session", ID: "sess_s3", ProjectID: strPtr("proj_demo"), Label: "服务端检索与定位会话", Revision: 2},
				{Kind: "message", ID: "msg_s3", ProjectID: strPtr("proj_demo"), SessionID: strPtr("sess_s3"), Label: "已接入 services/mio search 与分页游标", Revision: 1},
				{Kind: "task", ID: "task_231", ProjectID: strPtr("proj_demo"), SessionID: strPtr("sess_s3"), Label: "#231 全局搜索与历史定位", Revision: 1},
			},
			"next": nil,
		}, nil
	}
	ft.searchFiles = func(_ string, _ map[string]any) (any, error) {
		return map[string]any{
			"items": []liveFileHit{
				{RootID: "root_1", Path: "apps/desktop/live_search.go", Size: 14200},
			},
			"truncated": false,
		}, nil
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.OpenSession("proj_demo", "sess_s3")
	lc.SetActivePanelTab(PaneHistory)

	tt := newLiveTester(a, lc, 1440, 900)
	defer func() {
		_ = lc.Close()
		tt.Close()
	}()

	a.openPalette()
	tt.Frame()
	st := livePaletteStateFor(a)
	st.query.Set("231")
	liveRunSearch(lc, st, "231", "", 1, false)
	liveSearchWaitUntil(t, "capture results ready", func() bool {
		tt.Frame()
		txt := strings.Join(tt.Texts(), "\n")
		return strings.Contains(txt, "服务端检索与定位会话") && strings.Contains(txt, "live_search.go")
	})
	tt.Frame()

	img := tt.Image()
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
}
