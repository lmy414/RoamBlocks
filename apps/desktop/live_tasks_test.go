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

type fakeTaskTransport struct {
	mu       sync.Mutex
	calls    []string
	keys     []string
	failNext error
	projects []liveTaskProject
	tasks    map[string]liveTask
	steps    map[string][]liveTaskStep
	seq      int64
}

func newFakeTaskTransport() *fakeTaskTransport {
	return &fakeTaskTransport{
		projects: []liveTaskProject{
			{
				ID:           "proj-alpha",
				Revision:     1,
				Name:         "RoamBlocks 桌面端",
				BotName:      "Mio 工程 Bot",
				State:        "active",
				Permissions:  []string{"execute", "write", "review", "deliver"},
				Roots:        []string{"/workspace/app"},
				GrantVersion: 1,
				ReviewMode:   "manual",
				Release:      "manual",
				MaxReworks:   2,
			},
		},
		tasks: map[string]liveTask{},
		steps: map[string][]liveTaskStep{},
	}
}

func (f *fakeTaskTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeTaskTransport) Events(ctx context.Context, _ int64, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeTaskTransport) Stream(ctx context.Context, _, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeTaskTransport) Close() error { return nil }

func (f *fakeTaskTransport) Call(_ context.Context, method, projectID string, params any, key string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if key != "" {
		f.keys = append(f.keys, key)
	}
	if f.failNext != nil && strings.HasPrefix(method, "task.") && method != "task.board" && method != "task.get" && method != "task.steps" && method != "task.progress" {
		err := f.failNext
		f.failNext = nil
		return err
	}

	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

	encode := func(v any) error {
		if out == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		if rp, ok := out.(*json.RawMessage); ok {
			*rp = b
			return nil
		}
		return json.Unmarshal(b, out)
	}

	switch method {
	case "service.status":
		return encode(map[string]any{"available": true, "reason": "", "workspace": true, "cursor": f.seq})
	case "session.list":
		return encode(map[string]any{"items": []liveSession{{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1}}})
	case "message.list":
		return encode(map[string]any{"items": []liveMessage{}})
	case "draft.get":
		return encode(liveDraft{ID: "d1", SessionID: "main", Revision: 0, Text: "", Attachments: []string{}})
	case "events.read":
		return encode(map[string]any{"items": []any{}, "cursor": f.seq})
	case "project.list":
		return encode(map[string]any{"items": f.projects})
	case "task.board", "task.list":
		var items []liveTask
		for _, t := range f.tasks {
			items = append(items, t)
		}
		return encode(map[string]any{"items": items})
	case "task.get":
		id, _ := p["id"].(string)
		t, ok := f.tasks[id]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "task not found"}
		}
		return encode(t)
	case "task.steps":
		id, _ := p["id"].(string)
		return encode(map[string]any{"items": f.steps[id]})
	case "delivery.list":
		return encode(map[string]any{"items": []any{}})
	case "task.assign":
		if projectID == "" {
			return &miosvc.Error{Code: "INVALID_ARGUMENT", Message: "projectId required"}
		}
		title, _ := p["title"].(string)
		text, _ := p["text"].(string)
		criteria, _ := p["criteria"].(string)
		originID, _ := p["originId"].(string)
		write, _ := p["write"].(bool)
		t := liveTask{
			ID:           "task-1",
			ProjectID:    projectID,
			Revision:     1,
			CreatedAt:    1000,
			UpdatedAt:    1000,
			Title:        title,
			Text:         text,
			Criteria:     criteria,
			Write:        write,
			BotID:        "bot-1",
			SessionID:    "exec-sess-1",
			OriginID:     originID,
			Round:        1,
			State:        "queued",
			GrantVersion: 1,
		}
		f.tasks[t.ID] = t
		f.steps[t.ID] = []liveTaskStep{{
			ID: "step-1", ProjectID: projectID, TaskID: t.ID, SessionID: t.SessionID,
			Round: 1, State: "queued", Text: text, CreatedAt: 1000,
		}}
		return encode(t)
	case "task.pause":
		id, _ := p["id"].(string)
		t := f.tasks[id]
		if int64(p["revision"].(float64)) != t.Revision {
			return &miosvc.Error{Code: "CONFLICT", Message: "任务状态或版本不符"}
		}
		t.Revision++
		t.Paused = true
		if t.State == "running" || t.State == "reviewing" {
			t.State = "uncertain"
		}
		reason := "站长暂停"
		t.Reason = &reason
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: t.State, Text: "已暂停", CreatedAt: 2000,
		})
		return encode(t)
	case "task.resume":
		id, _ := p["id"].(string)
		t := f.tasks[id]
		t.Revision++
		t.Paused = false
		t.Reason = nil
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: t.State, Text: "站长恢复", CreatedAt: 3000,
		})
		return encode(t)
	case "task.review":
		id, _ := p["id"].(string)
		t := f.tasks[id]
		t.Revision++
		t.State = "reviewQueued"
		revSess := fmt.Sprintf("rev-sess-%d", t.Round)
		t.ReviewSessionID = &revSess
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: t.State, Text: "提交独立审查", CreatedAt: 4000,
		})
		return encode(t)
	case "task.rework":
		id, _ := p["id"].(string)
		reason, _ := p["text"].(string)
		t := f.tasks[id]
		t.Revision++
		t.Round++
		t.State = "queued"
		t.Review = &reason
		t.Verdict = nil
		t.ReviewSessionID = nil
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: "queued", Text: reason, CreatedAt: 5000,
		})
		return encode(t)
	case "task.accept":
		id, _ := p["id"].(string)
		ev, _ := p["evidence"].(string)
		t := f.tasks[id]
		t.Revision++
		t.State = "closed"
		t.Acceptance = &ev
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: "closed", Text: ev, CreatedAt: 6000,
		})
		return encode(t)
	case "task.reopen":
		id, _ := p["id"].(string)
		reason, _ := p["text"].(string)
		t := f.tasks[id]
		t.Revision++
		t.Round++
		t.State = "queued"
		t.Acceptance = nil
		t.Verdict = nil
		t.Review = &reason
		f.tasks[id] = t
		f.steps[id] = append(f.steps[id], liveTaskStep{
			ID: fmt.Sprintf("step-%d", len(f.steps[id])+1), ProjectID: t.ProjectID, TaskID: t.ID,
			SessionID: t.SessionID, Round: t.Round, State: "queued", Text: "重开：" + reason, CreatedAt: 7000,
		})
		return encode(t)
	}
	return nil
}

func TestLiveTaskUncertainVsRetryAndLifecycle(t *testing.T) {
	if got := liveTaskStateLabel("uncertain", false); got != "待核实" {
		t.Fatalf("expected uncertain -> 待核实, got %q", got)
	}
	if got := liveTaskStateLabel("uncertain", true); got != "待核实" {
		t.Fatalf("expected uncertain+paused -> 待核实, got %q", got)
	}

	a := NewApp()
	ft := newFakeTaskTransport()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.Refresh()

	st := liveTasksFor(a)
	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s; snap=%+v", desc, st.Snapshot())
	}

	waitUntil("projects loaded", func() bool {
		return len(st.Snapshot().Projects) == 1
	})

	// 1. Explicit project required: empty projectID must fail locally without RPC.
	st.AssignTask("", "标题", "内容", "验收", false)
	if st.Snapshot().Error == "" {
		t.Fatal("expected error when projectID is empty")
	}

	// 2. Network error on task.assign retains exact Idempotency-Key for retry.
	ft.mu.Lock()
	ft.failNext = errors.New("dial tcp 127.0.0.1: connection refused")
	ft.mu.Unlock()
	st.AssignTask("proj-alpha", "修复看板筛选", "接入 task.board 与状态筛选", "单测与截图通过", false)
	waitUntil("pending retry retained", func() bool {
		return st.Snapshot().PendingOp != nil && !st.Snapshot().OpInFlight
	})
	firstKey := st.Snapshot().PendingOp.Key
	if firstKey == "" {
		t.Fatal("expected non-empty idempotency key")
	}
	st.RetryPendingOp()
	waitUntil("task assigned after retry", func() bool {
		return st.Snapshot().ActiveTask != nil && st.Snapshot().PendingOp == nil
	})
	ft.mu.Lock()
	reused := 0
	for _, k := range ft.keys {
		if k == firstKey {
			reused++
		}
	}
	ft.mu.Unlock()
	if reused != 2 {
		t.Fatalf("expected idempotency key %q reused twice, got %d", firstKey, reused)
	}

	// 3. Explicit server CONFLICT clears pendingOp (never blind retry) and refreshes.
	ft.mu.Lock()
	ft.failNext = &miosvc.Error{Code: "CONFLICT", Message: "任务状态或版本不符"}
	ft.mu.Unlock()
	st.PauseTask(*st.Snapshot().ActiveTask)
	waitUntil("conflict clears pendingOp", func() bool {
		return !st.Snapshot().OpInFlight && st.Snapshot().Error != ""
	})
	if st.Snapshot().PendingOp != nil {
		t.Fatalf("expected explicit CONFLICT to clear PendingOp, got %+v", st.Snapshot().PendingOp)
	}

	// 4. Running task paused -> state becomes "uncertain" (待核实), not retry.
	ft.mu.Lock()
	task := ft.tasks["task-1"]
	task.State = "running"
	ft.tasks["task-1"] = task
	ft.mu.Unlock()
	st.OpenTask("proj-alpha", "task-1")
	waitUntil("running task loaded", func() bool {
		return st.Snapshot().ActiveTask != nil && st.Snapshot().ActiveTask.State == "running"
	})
	st.PauseTask(*st.Snapshot().ActiveTask)
	waitUntil("paused running -> uncertain", func() bool {
		at := st.Snapshot().ActiveTask
		return at != nil && at.State == "uncertain" && at.Paused
	})

	// 5. Resume uncertain -> reviewReady -> submit review -> rework (same sessionId, round 2) -> accept -> reopen (same sessionId, round 3).
	st.ResumeTask(*st.Snapshot().ActiveTask)
	waitUntil("resumed", func() bool {
		return st.Snapshot().ActiveTask != nil && !st.Snapshot().ActiveTask.Paused
	})

	ft.mu.Lock()
	task = ft.tasks["task-1"]
	task.State = "reviewReady"
	rep := "已完成看板筛选"
	ev := "go test -count=1 ./..."
	task.Report = &rep
	task.Evidence = &ev
	ft.tasks["task-1"] = task
	ft.mu.Unlock()
	st.OpenTask("proj-alpha", "task-1")
	waitUntil("reviewReady loaded", func() bool {
		return st.Snapshot().ActiveTask.State == "reviewReady"
	})
	st.SubmitReview(*st.Snapshot().ActiveTask)
	waitUntil("reviewQueued", func() bool {
		return st.Snapshot().ActiveTask.State == "reviewQueued" && st.Snapshot().ActiveTask.ReviewSessionID != nil
	})

	ft.mu.Lock()
	task = ft.tasks["task-1"]
	task.State = "rework"
	ver := "revise"
	task.Verdict = &ver
	ft.tasks["task-1"] = task
	ft.mu.Unlock()
	st.OpenTask("proj-alpha", "task-1")
	waitUntil("rework loaded", func() bool {
		return st.Snapshot().ActiveTask.State == "rework"
	})
	origSession := st.Snapshot().ActiveTask.SessionID
	st.ReworkTask(*st.Snapshot().ActiveTask, "补充窄窗回归测试")
	waitUntil("rework queued round 2", func() bool {
		at := st.Snapshot().ActiveTask
		return at != nil && at.Round == 2 && at.State == "queued" && at.SessionID == origSession
	})

	ft.mu.Lock()
	task = ft.tasks["task-1"]
	task.State = "acceptance"
	pass := "pass"
	task.Verdict = &pass
	task.Evidence = &ev
	ft.tasks["task-1"] = task
	ft.mu.Unlock()
	st.OpenTask("proj-alpha", "task-1")
	waitUntil("acceptance loaded", func() bool {
		return st.Snapshot().ActiveTask.State == "acceptance"
	})
	st.AcceptTask(*st.Snapshot().ActiveTask, "核对测试与实图通过")
	waitUntil("closed", func() bool {
		return st.Snapshot().ActiveTask.State == "closed"
	})
	st.ReopenTask(*st.Snapshot().ActiveTask, "补充后续边界")
	waitUntil("reopened round 3 in same session", func() bool {
		at := st.Snapshot().ActiveTask
		return at != nil && at.Round == 3 && at.State == "queued" && at.SessionID == origSession
	})
}

func TestLiveTasksRenderAndCapture(t *testing.T) {
	a := NewApp()
	ft := newFakeTaskTransport()
	rep := "看板会保留上次选择的筛选项，返回时无需重新选择。"
	ev := "原生请求 00000000-0000-4000-8000-000000000001，助手条目 12、16，提交 " + strings.Repeat("a", 40)
	rev := "第 2 轮通过，补齐了窄窗返回看板的检查。\n关闭详情后，待验收筛选仍保持选中。"
	ver := "pass"
	branch := "mio/issue-216-s3tasks"
	head := "0123456789abcdef0123456789abcdef01234567"
	revSess := "rev-sess-2"
	ft.tasks["task-1"] = liveTask{
		ID:              "task-1",
		ProjectID:       "proj-alpha",
		Revision:        4,
		CreatedAt:       1000,
		UpdatedAt:       4000,
		Title:           "保留看板筛选",
		Text:            "查看任务详情后返回看板，保留离开前选中的筛选项。",
		Criteria:        "在宽窗和窄窗分别筛选待验收任务，从详情返回后列表不变。",
		Write:           true,
		Paths:           []string{"desktop/board.go", "desktop/board_test.go"},
		SessionID:       "exec-sess-1",
		OriginID:        "main",
		Round:           2,
		State:           "acceptance",
		Branch:          &branch,
		Head:            &head,
		ReviewSessionID: &revSess,
		Report:          &rep,
		Evidence:        &ev,
		Review:          &rev,
		Verdict:         &ver,
	}
	ft.tasks["task-2"] = liveTask{
		ID:        "task-2",
		ProjectID: "proj-alpha",
		Revision:  2,
		CreatedAt: 1500,
		UpdatedAt: 2500,
		Title:     "核实运行时中断状态",
		Text:      "暂停运行中任务后等待服务端核实",
		Criteria:  "界面显示待核实而非重试",
		SessionID: "exec-sess-2",
		OriginID:  "main",
		Round:     1,
		State:     "uncertain",
		Paused:    true,
	}
	ft.steps["task-1"] = []liveTaskStep{
		{ID: "s1", ProjectID: "proj-alpha", TaskID: "task-1", SessionID: "exec-sess-1", Round: 1, State: "queued", Text: "明确交办到 RoamBlocks 桌面端", CreatedAt: 1767225600000},
		{ID: "s2", ProjectID: "proj-alpha", TaskID: "task-1", SessionID: "exec-sess-1", Round: 1, State: "rework", Text: "审查退回：补充窄窗回归", CreatedAt: 1767226800000},
		{ID: "s3", ProjectID: "proj-alpha", TaskID: "task-1", SessionID: "exec-sess-1", Round: 2, State: "acceptance", Text: rep, Evidence: &ev, Verdict: &ver, CreatedAt: 1767228000000},
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	// Keep one queue across all mounts. RPC goroutines post work, and only
	// this test goroutine drains the queue, renders, and closes the windows.
	drain := setupLiveTestPost(lc)
	var tt *ui.Tester
	closeUI := func() {
		_ = lc.Close()
		if tt != nil {
			tt.Close()
			tt = nil
		}
		drain()
	}
	defer closeUI()
	show := func(page int, w, h float32) *ui.Tester {
		if tt != nil {
			tt.Close()
			tt = nil
		}
		a.GoTo(page)
		tt = ui.NewTester(a.View, w, h)
		return tt
	}

	lc.Refresh()
	st := liveTasksFor(a)
	st.OpenTask("proj-alpha", "task-1")

	// Render Page 01 with PaneBoard open before applying the board and detail replies.
	lc.SetActivePanelTab(PaneBoard)
	ttBoard := show(1, 1440, 900)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		snap := st.Snapshot()
		return len(snap.Tasks) == 2 && snap.ActiveTask != nil && snap.ActiveTask.ID == "task-1" && len(snap.ActiveSteps) == 3
	}, "task board, detail and steps loaded")
	ttBoard.Frame()
	if _, ok := ttBoard.Find("任务看板"); !ok {
		t.Fatal("expected 任务看板 in right panel on page 1")
	}
	if _, ok := ttBoard.Find("核实运行时中断状态"); !ok {
		t.Fatal("expected refreshed task in right panel on page 1")
	}

	// Render Page 04 (Global Board).
	tt04 := show(4, 1440, 900)
	if _, ok := tt04.Find("全局看板"); !ok {
		t.Fatal("expected 全局看板 on page 4")
	}
	if _, ok := tt04.Find("待核实"); !ok {
		t.Fatal("expected 待核实 badge on page 4 for uncertain task")
	}

	// Render Page 11 (Task Detail) with the task and steps ready.
	tt11 := show(11, 1440, 900)
	for _, want := range []string{"返回看板", "打开执行会话", "验收结案", "退回原会话返工"} {
		if _, ok := tt11.Find(want); !ok {
			t.Fatalf("expected %q on page 11", want)
		}
	}
	if tt11.HasExactText(ev) || !tt11.HasText(rev) {
		t.Fatal("详情默认隐藏证据，保留完整审查正文")
	}
	capture := func(env string, tt *ui.Tester) {
		t.Helper()
		if capPath := strings.TrimSpace(os.Getenv(env)); capPath != "" {
			if err := os.MkdirAll(filepath.Dir(capPath), 0o755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(capPath)
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("capture: %v / %v", err, closeErr)
			}
		}
	}
	capture("MIO_CAPTURE_216", tt11)
	capture("MIO_CAPTURE_255", tt11)

	// Scroll the same detail on a short narrow window to reach the disclosure.
	ttNarrow := show(11, 390, 480)
	if _, ok := ttNarrow.Find("返回看板"); !ok {
		t.Fatal("expected 返回看板 on narrow page 11")
	}
	name := "证据：第 2 轮 · 步骤 3"
	for i := 0; i < 10; i++ {
		if node, ok := ttNarrow.AccessNamed(name); ok && node.Bounds.H >= 30 {
			break
		}
		ttNarrow.Scroll(ui.Point{X: 200, Y: 320}, 0, 130)
		ttNarrow.Frame()
	}
	if err := ttNarrow.Click(name); err != nil {
		t.Fatal(err)
	}
	if !ttNarrow.HasExactText(ev) {
		t.Fatal("窄窗应能展开查看原始证据")
	}
	capture("MIO_CAPTURE_255_NARROW", ttNarrow)
	if err := ttNarrow.Click(name); err != nil {
		t.Fatal(err)
	}
	if ttNarrow.HasExactText(ev) {
		t.Fatal("窄窗应能重新收起证据")
	}

	// A queued UI update must neither run early nor survive window teardown.
	lc.dispatchUI(func() { st.SetDetailMode("assign") })
	if got := st.Snapshot().DetailMode; got != "detail" {
		t.Fatalf("queued update applied before drain: mode %q", got)
	}
	closeUI()
	if got := st.Snapshot().DetailMode; got != "detail" {
		t.Fatalf("queued update applied after detail window close: mode %q", got)
	}
}

func TestLiveTasksWithRealNodeService(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("services/mio/cli.mjs not found at %s: %v", cliPath, err)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "services", "mio", "node_modules", "ws")); err != nil {
		if err := exec.Command("node", "-e", "require.resolve('ws')").Run(); err != nil {
			t.Skipf("ws module not found locally or via NODE_PATH: %v", err)
		}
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
	stderr, err := cmd.StderrPipe()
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

	var errBuf strings.Builder
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			errBuf.WriteString(sc.Text())
			errBuf.WriteByte('\n')
		}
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
		t.Fatalf("timed out waiting for cli.mjs port; stderr=%s", errBuf.String())
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	var proj struct {
		ID string `json:"id"`
	}
	if err := client.Call(ctx, "project.create", "", map[string]any{
		"name":        "测试项目",
		"botName":     "测试 Bot",
		"description": "task.* 联测",
		"loops":       map[string]any{"development": true, "collection": true, "improvement": true},
		"permissions": []string{"execute", "review", "deliver"},
		"roots":       []string{},
	}, miosvc.NewKey(), &proj); err != nil {
		t.Fatalf("project.create: %v", err)
	}

	a := NewApp()
	lc := attachLiveClient(a, client, clientDir)
	defer lc.Close()
	lc.Refresh()
	st := liveTasksFor(a)

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; snap=%+v", desc, st.Snapshot())
	}

	waitFor("project list loaded", func() bool {
		return len(st.Snapshot().Projects) == 1
	})

	st.AssignTask(proj.ID, "真实服务交办", "验证 task.assign / task.board / task.steps / task.pause / task.resume", "步骤与进度一致", false)
	waitFor("task assigned and board updated", func() bool {
		s := st.Snapshot()
		return s.ActiveTask != nil && len(s.Tasks) == 1 && len(s.ActiveSteps) >= 1
	})

	st.PauseTask(*st.Snapshot().ActiveTask)
	waitFor("task paused", func() bool {
		s := st.Snapshot()
		return s.ActiveTask != nil && s.ActiveTask.Paused
	})

	st.ResumeTask(*st.Snapshot().ActiveTask)
	waitFor("task resumed", func() bool {
		s := st.Snapshot()
		return s.ActiveTask != nil && !s.ActiveTask.Paused
	})
}

func TestLiveTaskInputIsolationAndPreservation(t *testing.T) {
	a := NewApp()
	ft := newFakeTaskTransport()
	ft.projects[0].Permissions = append(ft.projects[0].Permissions, "workspace.files.read")
	ev := "go test -count=1 ./..."
	pass := "pass"
	ft.tasks["task-acc"] = liveTask{
		ID:        "task-acc",
		ProjectID: "proj-alpha",
		Revision:  1,
		Title:     "验收任务",
		Text:      "内容",
		Criteria:  "条件",
		SessionID: "exec-1",
		Round:     1,
		State:     "acceptance",
		Verdict:   &pass,
		Evidence:  &ev,
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	drain := setupLiveTestPost(lc)
	var tt *ui.Tester
	closeUI := func() {
		_ = lc.Close()
		if tt != nil {
			tt.Close()
			tt = nil
		}
		drain()
	}
	defer closeUI()
	lc.Refresh()
	st := liveTasksFor(a)
	st.OpenTask("proj-alpha", "task-acc")

	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			drain()
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s; snap=%+v", desc, st.Snapshot())
	}

	waitUntil("task-acc loaded", func() bool {
		return st.Snapshot().ActiveTask != nil && st.Snapshot().ActiveTask.ID == "task-acc"
	})

	// 1. Acceptance note must NOT leak into Reopen note after state becomes closed,
	//    while failure preserves the typed acceptance note.
	accTask := *st.Snapshot().ActiveTask
	accSig := liveTaskActionNoteSig(a, accTask)
	accSig.Set("已核对隔离样例和第二次独立审查记录")

	ft.mu.Lock()
	ft.failNext = errors.New("network timeout")
	ft.mu.Unlock()
	st.AcceptTask(accTask, accSig.Peek())
	waitUntil("accept failed", func() bool {
		return !st.Snapshot().OpInFlight && st.Snapshot().Error != ""
	})
	if got := liveTaskActionNoteSig(a, *st.Snapshot().ActiveTask).Peek(); got != "已核对隔离样例和第二次独立审查记录" {
		t.Fatalf("expected acceptance note preserved on failure, got %q", got)
	}

	st.RetryPendingOp()
	waitUntil("task closed", func() bool {
		return st.Snapshot().ActiveTask != nil && st.Snapshot().ActiveTask.State == "closed"
	})
	closedTask := *st.Snapshot().ActiveTask
	if got := liveTaskActionNoteSig(a, closedTask).Peek(); got != "" {
		t.Fatalf("expected empty reopen note after acceptance->closed, got %q", got)
	}

	// 2. Edit form signals are isolated from New Assign form signals.
	queuedTask := liveTask{
		ID: "task-q", ProjectID: "proj-alpha", Revision: 1,
		Title: "原委托标题", Text: "原内容", Criteria: "原条件", State: "queued", Round: 1,
	}
	editForm := liveTaskEditFormFor(a, queuedTask)
	editForm.title.Set("修改后编辑标题")

	// 3. Private main chat must NOT auto-select first active project.
	if got := st.Snapshot().AssignProjectID; got != "" {
		t.Fatalf("expected empty AssignProjectID in private main chat, got %q", got)
	}

	// Refresh the mounted board before opening the assign view in private main chat.
	a.GoTo(4)
	tt = ui.NewTester(a.View, 1440, 900)
	const refreshedTitle = "已刷新验收任务"
	ft.mu.Lock()
	refreshed := ft.tasks["task-acc"]
	refreshed.Title = refreshedTitle
	ft.tasks["task-acc"] = refreshed
	ft.mu.Unlock()
	if err := tt.Click("刷新"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(refreshedTitle) {
		t.Fatal("board refresh rendered before draining UI callbacks")
	}
	waitUntil("refreshed board rendered", func() bool {
		tt.Frame()
		return tt.HasText(refreshedTitle)
	})
	if err := tt.Click("新建交办"); err != nil {
		t.Fatal(err)
	}
	if got := a.page.Peek(); got != 11 {
		t.Fatalf("new assignment did not open page 11: got page %d", got)
	}
	if _, ok := tt.Find("请选择项目。"); !ok {
		t.Fatal("expected explicit project selection prompt in private main chat")
	}

	if tt.HasExactText("选择写入文件") {
		t.Fatal("未选项目时不应显示写入文件入口")
	}

	// Typing before selecting a project must NOT be lost when selecting proj-alpha.
	formUnselected := liveTaskAssignFormFor(a, "")
	formUnselected.title.Set("先写委托再选项目")
	formUnselected.text.Set("委托内容")
	formUnselected.criteria.Set("验收条件")
	if err := tt.Click("RoamBlocks 桌面端"); err != nil {
		t.Fatal(err)
	}
	drain() // SetAssignProjectID posts the migration of the unassigned draft.
	tt.Frame()
	if !tt.HasExactText("只读") || !tt.HasExactText("选择写入文件") {
		t.Fatal("有授权目录的项目仍应默认只读，只提供可选的写入入口")
	}

	formAlpha := liveTaskAssignFormFor(a, "proj-alpha")
	if formAlpha.input() != [3]string{"先写委托再选项目", "委托内容", "验收条件"} ||
		formAlpha.write.Peek() || len(formAlpha.files.Peek().selected) != 0 {
		t.Fatalf("expected draft preserved after selecting proj-alpha, got title=%q write=%v",
			formAlpha.title.Peek(), formAlpha.write.Peek())
	}

	// Switching to proj-beta must NOT inherit proj-alpha's draft or file list.
	st.SetAssignProjectID("proj-beta")
	formBeta := liveTaskAssignFormFor(a, "proj-beta")
	if formBeta.write.Peek() || formBeta.title.Peek() != "" || len(formBeta.files.Peek().selected) != 0 {
		t.Fatalf("expected fresh assign form for proj-beta, got write=%v title=%q", formBeta.write.Peek(), formBeta.title.Peek())
	}
	st.SetAssignProjectID("proj-alpha")

	// Fail assign -> the read-only draft remains intact.
	ft.mu.Lock()
	ft.failNext = &miosvc.Error{Code: "FORBIDDEN", Message: "缺少授权"}
	ft.mu.Unlock()
	st.AssignTask("proj-alpha", formAlpha.title.Peek(), formAlpha.text.Peek(), formAlpha.criteria.Peek(), formAlpha.write.Peek())
	waitUntil("assign failed", func() bool {
		return !st.Snapshot().OpInFlight && st.Snapshot().Error != ""
	})
	if formAlpha.write.Peek() || formAlpha.title.Peek() != "先写委托再选项目" || st.Snapshot().AssignProjectID != "proj-alpha" {
		t.Fatalf("expected assign inputs preserved on failure, got write=%v title=%q proj=%q",
			formAlpha.write.Peek(), formAlpha.title.Peek(), st.Snapshot().AssignProjectID)
	}

	// Succeed assign -> form resets (write=false, title="") and AssignProjectID resets to "".
	st.AssignTask("proj-alpha", formAlpha.title.Peek(), formAlpha.text.Peek(), formAlpha.criteria.Peek(), formAlpha.write.Peek())
	waitUntil("assign succeeded", func() bool {
		return !st.Snapshot().OpInFlight && st.Snapshot().ActiveTask != nil && st.Snapshot().ActiveTask.ID == "task-1"
	})
	snapAfter := st.Snapshot()
	formAlphaAfter := liveTaskAssignFormFor(a, "proj-alpha")
	if formAlphaAfter.write.Peek() || formAlphaAfter.title.Peek() != "" {
		t.Fatalf("expected assign form reset after success, got write=%v title=%q", formAlphaAfter.write.Peek(), formAlphaAfter.title.Peek())
	}
	if snapAfter.AssignProjectID != "" {
		t.Fatalf("expected AssignProjectID reset to empty in private chat, got %q", snapAfter.AssignProjectID)
	}

	// 4. Repeated new assign flow.
	st.SetDetailMode("assign")
	st.SetAssignProjectID("proj-alpha")
	formSecond := liveTaskAssignFormFor(a, "proj-alpha")
	formSecond.title.Set("第二次新建交办")
	formSecond.text.Set("第二次委托内容")
	formSecond.criteria.Set("第二次验收条件")
	st.AssignTask("proj-alpha", formSecond.title.Peek(), formSecond.text.Peek(), formSecond.criteria.Peek(), formSecond.write.Peek())
	waitUntil("second assign succeeded", func() bool {
		return !st.Snapshot().OpInFlight && formSecond.title.Peek() == "" && st.Snapshot().AssignProjectID == ""
	})

	// 5. Switching from project session to private session must NOT carry over project.
	lc.OpenSession("proj-alpha", "exec-1")
	st.SetDetailMode("assign")
	if got := st.Snapshot().AssignProjectID; got != "proj-alpha" {
		t.Fatalf("expected project session to default AssignProjectID to proj-alpha, got %q", got)
	}
	lc.OpenSession("", "main")
	st.SetDetailMode("assign")
	if got := st.Snapshot().AssignProjectID; got != "" {
		t.Fatalf("expected switching to private session to clear AssignProjectID, got %q", got)
	}

	// Leave a selection callback queued at teardown and check it is discarded.
	lc.dispatchUI(func() { st.SetAssignProjectID("proj-alpha") })
	closeUI()
	if got := st.Snapshot().AssignProjectID; got != "" {
		t.Fatalf("queued project selection applied at window teardown: %q", got)
	}
}

type pagedBoardTransport struct {
	*fakeTaskTransport
	mu         sync.Mutex
	boardCalls []map[string]any
}

func (p *pagedBoardTransport) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	if method == "task.board" {
		raw, _ := json.Marshal(params)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		p.mu.Lock()
		p.boardCalls = append(p.boardCalls, m)
		p.mu.Unlock()

		var resp map[string]any
		if _, hasAfter := m["after"]; !hasAfter {
			next := int64(2)
			resp = map[string]any{
				"items": []liveTask{
					{ID: "t1", ProjectID: "proj-alpha", Title: "任务1", State: "queued", Round: 1},
					{ID: "t2", ProjectID: "proj-alpha", Title: "任务2-旧", State: "running", Round: 1},
				},
				"next": next,
			}
		} else {
			resp = map[string]any{
				"items": []liveTask{
					{ID: "t2", ProjectID: "proj-alpha", Title: "任务2-更新", State: "reviewReady", Round: 1},
					{ID: "t3", ProjectID: "proj-alpha", Title: "任务3", State: "closed", Round: 1},
				},
				"next": nil,
			}
		}
		b, _ := json.Marshal(resp)
		return json.Unmarshal(b, out)
	}
	return p.fakeTaskTransport.Call(ctx, method, projectID, params, key, out)
}

func TestLiveTaskBoardPaginationAndDedup(t *testing.T) {
	a := NewApp()
	pt := &pagedBoardTransport{fakeTaskTransport: newFakeTaskTransport()}
	lc := attachLiveClient(a, pt, t.TempDir())
	defer lc.Close()
	lc.Refresh()
	st := liveTasksFor(a)

	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s; snap=%+v", desc, st.Snapshot())
	}

	waitUntil("first page loaded", func() bool {
		s := st.Snapshot()
		return len(s.Tasks) == 2 && s.BoardHasMore
	})

	st.LoadMoreBoard()
	waitUntil("second page loaded", func() bool {
		s := st.Snapshot()
		return !s.LoadingMore && !s.BoardHasMore && len(s.Tasks) == 3
	})

	s := st.Snapshot()
	if s.Tasks[1].Title != "任务2-更新" || s.Tasks[1].State != "reviewReady" {
		t.Fatalf("expected deduplicated t2 updated in place, got %+v", s.Tasks[1])
	}
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if len(pt.boardCalls) < 2 || pt.boardCalls[1]["after"] != float64(2) {
		t.Fatalf("expected second task.board call with after=2, got %+v", pt.boardCalls)
	}
}

func TestLiveTaskNoCrossThreadUIUpdate(t *testing.T) {
	a := NewApp()
	ft := newFakeTaskTransport()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	uiCh := make(chan func(), 64)
	doneCh := make(chan struct{})
	defer close(doneCh)
	var postCount sync.Mutex
	posted := 0
	go func() {
		for {
			select {
			case fn := <-uiCh:
				fn()
			case <-doneCh:
				return
			}
		}
	}()
	lc.SetPostMain(func(fn func()) {
		postCount.Lock()
		posted++
		postCount.Unlock()
		select {
		case uiCh <- fn:
		case <-doneCh:
		}
	})

	st := liveTasksFor(a)
	lc.Refresh()
	st.RefreshBoard()

	dl := time.Now().Add(2 * time.Second)
	for time.Now().Before(dl) {
		if len(st.Snapshot().Projects) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	postCount.Lock()
	n := posted
	postCount.Unlock()
	if n == 0 {
		t.Fatal("expected UI updates to route through SetPostMain dispatcher")
	}
}
