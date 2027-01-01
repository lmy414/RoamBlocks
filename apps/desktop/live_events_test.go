package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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

type fakeEventsTransport struct {
	mu       sync.Mutex
	calls    []string
	projects []liveEventProject
	nodes    map[string][]liveWatchNode
	signals  map[string][]liveWatchSignal
	sources  map[string][]liveWatchSource
	delivs   map[string][]liveDeliveryRecord
	tasks    map[string][]liveEventTask
	nextID   int
}

func newFakeEventsTransport() *fakeEventsTransport {
	tid := "task-230"
	verdict := "pass"
	evid := "已通过独立审查与回归"
	head := "abc1234"
	srcID := "src-rec-1"
	return &fakeEventsTransport{
		projects: []liveEventProject{
			{
				ID:           "proj-auth",
				Revision:     1,
				Name:         "RoamBlocks 核心",
				BotName:      "Mio-Core",
				State:        "active",
				GrantVersion: 2,
				Permissions:  []string{"watch", "review", "deliver", "followup", "execute"},
				Release:      "manual",
				Loops: liveEventProjectLoops{
					Development: true,
					Collection:  true,
					Improvement: true,
				},
			},
			{
				ID:           "proj-readonly",
				Revision:     1,
				Name:         "只读归档项目",
				BotName:      "Mio-RO",
				State:        "paused",
				GrantVersion: 1,
				Permissions:  []string{},
				Release:      "manual",
			},
		},
		nodes: map[string][]liveWatchNode{
			"proj-auth": {
				{
					ID:        "node-1",
					ProjectID: "proj-auth",
					Revision:  1,
					Name:      "反馈入口",
					Channel:   "feedback",
					Enabled:   true,
					Action:    "review",
					Criteria:  "附复现步骤与截图",
					Reply:     true,
					Count:     2,
				},
			},
		},
		signals: map[string][]liveWatchSignal{
			"proj-auth": {
				{
					ID:        "sig-1",
					ProjectID: "proj-auth",
					Revision:  1,
					NodeID:    "node-1",
					Source:    "issue-230",
					Subject:   "sub-230",
					Kind:      "defect",
					Title:     "桌面端节点监听同步异常",
					Text:      "切换项目后未刷新监听列表",
					State:     "assigned",
					TaskID:    &tid,
					Related:   []string{"issue-230"},
					Criteria:  "附复现步骤与截图",
				},
			},
		},
		sources: map[string][]liveWatchSource{
			"proj-auth": {
				{
					ID:        srcID,
					ProjectID: "proj-auth",
					Revision:  1,
					NodeID:    "node-1",
					Source:    "issue-230",
					SignalID:  "sig-1",
					Channel:   "feedback",
					TaskID:    &tid,
					Followup:  "waiting",
				},
			},
		},
		delivs: map[string][]liveDeliveryRecord{
			"proj-auth": {
				{
					ID:           "del-1",
					ProjectID:    "proj-auth",
					Revision:     1,
					Mode:         "deliver",
					TaskID:       tid,
					Round:        1,
					Head:         &head,
					Proof:        "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
					GrantVersion: 2,
					State:        "pending",
				},
			},
		},
		tasks: map[string][]liveEventTask{
			"proj-auth": {
				{
					ID:       tid,
					Revision: 1,
					Title:    "接入节点监听与交付凭据",
					State:    "acceptance",
					Verdict:  &verdict,
					Evidence: &evid,
					Round:    1,
				},
			},
		},
	}
}

func (f *fakeEventsTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeEventsTransport) Events(ctx context.Context, _ int64, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeEventsTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeEventsTransport) Close() error { return nil }

func (f *fakeEventsTransport) Call(_ context.Context, method, projectID string, params any, _ string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method+":"+projectID)

	encode := func(v any) error {
		if out == nil {
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, out)
	}

	rawParams, _ := json.Marshal(params)
	var pm map[string]any
	_ = json.Unmarshal(rawParams, &pm)

	switch method {
	case "service.status":
		return encode(map[string]any{"available": true, "reason": "", "workspace": false, "cursor": 1})
	case "session.list":
		return encode(map[string]any{"items": []any{}})
	case "message.list":
		return encode(map[string]any{"items": []any{}, "next": nil})
	case "draft.get":
		return encode(nil)
	case "project.list":
		return encode(map[string]any{"items": f.projects})
	case "node.list":
		return encode(map[string]any{"items": f.nodes[projectID]})
	case "watch.list":
		return encode(map[string]any{"items": f.signals[projectID]})
	case "watch.sources":
		return encode(map[string]any{"items": f.sources[projectID]})
	case "delivery.list":
		return encode(map[string]any{"items": f.delivs[projectID]})
	case "task.list":
		return encode(map[string]any{"items": f.tasks[projectID]})
	case "node.create":
		if projectID != "proj-auth" {
			return errors.New("FORBIDDEN: 项目监听未启用")
		}
		f.nextID++
		n := liveWatchNode{
			ID:        "node-new",
			ProjectID: projectID,
			Revision:  1,
			Name:      pm["name"].(string),
			Channel:   pm["channel"].(string),
			Enabled:   pm["enabled"].(bool),
			Action:    pm["action"].(string),
			Criteria:  pm["criteria"].(string),
			Reply:     pm["reply"].(bool),
		}
		f.nodes[projectID] = append(f.nodes[projectID], n)
		return encode(n)
	case "node.update":
		id := pm["id"].(string)
		for i := range f.nodes[projectID] {
			if f.nodes[projectID][i].ID == id {
				f.nodes[projectID][i].Revision++
				f.nodes[projectID][i].Enabled = pm["enabled"].(bool)
				f.nodes[projectID][i].Name = pm["name"].(string)
				return encode(f.nodes[projectID][i])
			}
		}
		return errors.New("NOT_FOUND")
	case "watch.ingest":
		sig := liveWatchSignal{
			ID:        "sig-new",
			ProjectID: projectID,
			Revision:  1,
			NodeID:    pm["nodeId"].(string),
			Source:    pm["source"].(string),
			Subject:   pm["subject"].(string),
			Kind:      pm["kind"].(string),
			Title:     pm["title"].(string),
			Text:      pm["text"].(string),
			State:     "pending",
			Related:   []string{pm["source"].(string)},
		}
		f.signals[projectID] = append(f.signals[projectID], sig)
		return encode(sig)
	case "delivery.request":
		d := liveDeliveryRecord{
			ID:           "del-req-1",
			ProjectID:    projectID,
			Revision:     1,
			Mode:         pm["mode"].(string),
			TaskID:       pm["id"].(string),
			Round:        1,
			Proof:        "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
			GrantVersion: 2,
			State:        "pending",
		}
		f.delivs[projectID] = append(f.delivs[projectID], d)
		return encode(d)
	case "delivery.followup":
		d := liveDeliveryRecord{
			ID:           "del-fu-1",
			ProjectID:    projectID,
			Revision:     1,
			Mode:         "followup",
			TaskID:       "task-230",
			Round:        1,
			Proof:        "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
			GrantVersion: 2,
			State:        "pending",
		}
		f.delivs[projectID] = append(f.delivs[projectID], d)
		return encode(d)
	case "delivery.verify":
		id := pm["id"].(string)
		for i := range f.delivs[projectID] {
			if f.delivs[projectID][i].ID == id {
				f.delivs[projectID][i].Revision++
				f.delivs[projectID][i].State = "verified"
				f.delivs[projectID][i].Receipt = &liveDeliveryReceipt{
					ID:         id,
					ProjectID:  projectID,
					TaskID:     f.delivs[projectID][i].TaskID,
					Round:      f.delivs[projectID][i].Round,
					Proof:      f.delivs[projectID][i].Proof,
					Mode:       f.delivs[projectID][i].Mode,
					Outcome:    "verified",
					Evidence:   "本机回执校验通过",
					VerifiedBy: "listener",
					Version:    "v0.4.0",
				}
				return encode(f.delivs[projectID][i])
			}
		}
		return errors.New("NOT_FOUND")
	}
	return nil
}

func TestLiveEventsPageAndSidebarEntryAndCapture(t *testing.T) {
	t.Cleanup(appearanceResetActive)
	tr := newFakeEventsTransport()
	a := NewApp()
	lc := attachLiveClient(a, tr, t.TempDir())
	defer lc.Close()
	postCh := make(chan func(), 64)
	lc.SetPostMain(func(fn func()) { postCh <- fn })
	drainPost := func() {
		for {
			select {
			case fn := <-postCh:
				fn()
			default:
				return
			}
		}
	}

	// Demo mode remains unaffected.
	demo := NewApp()
	if liveFor(demo) != nil {
		t.Fatal("expected demo app to have nil liveFor")
	}

	tt := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(tt.Close)

	// Verify sidebar entry "节点与监听" routes to page 16.
	if err := tt.Click("节点与监听"); err != nil {
		t.Fatalf("click 节点与监听: %v", err)
	}
	if a.Page() != 16 {
		t.Fatalf("expected page 16 after clicking 节点与监听, got %d", a.Page())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drainPost()
		_ = tt.Image()
		_, hasNode := tt.Find("反馈入口")
		_, hasSig := tt.Find("桌面端节点监听同步异常")
		if hasNode && hasSig {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	drainPost()
	_ = tt.Image()

	if _, ok := tt.Find("反馈入口"); !ok {
		t.Fatal("expected live node 反馈入口 on page 16")
	}
	if _, ok := tt.Find("prod-srv"); ok {
		t.Fatal("demo data prod-srv leaked into live page 16")
	}
	if _, ok := tt.Find("owner/RoamBlocks"); ok {
		t.Fatal("demo data owner/RoamBlocks leaked into live page 16")
	}

	// Verify delivery.verify updates receipt in UI.
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 200)
	_ = tt.Image()
	if err := tt.Click("核对回执 del-1"); err != nil {
		t.Fatalf("click 核对回执 del-1: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drainPost()
		_ = tt.Image()
		if _, ok := tt.Find("已核实"); ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	drainPost()
	img := tt.Image()
	if _, ok := tt.Find("已核实"); !ok {
		t.Fatal("expected verified delivery state after verify")
	}

	if shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_230")); shotPath != "" {
		if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(shotPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}

	// Switch to unauthorized paused project and ensure ingest/create are blocked.
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, -200)
	_ = tt.Image()
	if err := tt.Click("只读归档项目"); err != nil {
		t.Fatalf("click 只读归档项目: %v", err)
	}
	drainPost()
	_ = tt.Image()
	info, ok := tt.AccessByRole(ui.RoleButton, "录入测试反馈")
	if !ok {
		t.Fatal("expected 录入测试反馈 button")
	}
	if !info.Disabled {
		t.Fatal("expected 录入测试反馈 to be disabled on unauthorized project")
	}

	// Narrow viewport (390x480) renders cleanly without panic or missing title.
	aNarrow := NewApp()
	lcNarrow := attachLiveClient(aNarrow, tr, t.TempDir())
	defer lcNarrow.Close()
	lcNarrow.SetPostMain(func(fn func()) { postCh <- fn })
	aNarrow.GoTo(16)
	ttNarrow := ui.NewTester(aNarrow.View, 390, 480)
	t.Cleanup(ttNarrow.Close)
	drainPost()
	_ = ttNarrow.Image()
	if _, ok := ttNarrow.Find("节点监听、来源与交付核验"); !ok {
		t.Fatal("expected page 16 title in narrow viewport")
	}
}

func TestLiveEventsWithRealNodeService(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("real node service cli.mjs not present: %v", err)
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

	// Create an authorized project in real Node service.
	var proj struct {
		ID string `json:"id"`
	}
	if err := client.Call(ctx, "project.create", "", map[string]any{
		"name":        "测试项目230",
		"botName":     "Bot230",
		"loops":       map[string]any{"development": true, "collection": true, "improvement": true},
		"permissions": []string{"watch", "review", "deliver", "followup", "execute"},
	}, miosvc.NewKey(), &proj); err != nil {
		t.Fatalf("project.create: %v", err)
	}

	a := NewApp()
	lc := attachLiveClient(a, client, clientDir)
	defer lc.Close()
	postCh := make(chan func(), 64)
	lc.SetPostMain(func(fn func()) { postCh <- fn })
	drainPost := func() {
		for {
			select {
			case fn := <-postCh:
				fn()
			default:
				return
			}
		}
	}
	lc.Refresh()

	tt := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(tt.Close)
	a.GoTo(16)

	st := liveEventsStateOf(a, lc)
	waitCond := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			drainPost()
			_ = tt.Image()
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; err=%q", desc, st.errMsg)
	}

	waitCond("project loaded", func() bool {
		return st.selectedProj == proj.ID && !st.loading
	})

	// Create a watch node via UI state -> real RPC node.create.
	st.openCreateNode()
	st.nodeDlgName.Set("合成反馈节点")
	st.nodeDlgChannel.Set("feedback")
	st.nodeDlgAction.Set("dispatch")
	st.nodeDlgCriteria.Set("附复现与回归验证")
	st.nodeDlgEnabled.Set(true)
	st.nodeDlgReply.Set(true)
	st.submitNode()

	waitCond("created node listed", func() bool {
		return len(st.nodes) == 1 && st.nodes[0].Name == "合成反馈节点"
	})

	// Ingest a synthetic defect via real RPC watch.ingest -> auto-dispatched task + source.
	st.openIngest()
	st.ingestNodeID.Set(st.nodes[0].ID)
	st.ingestSource.Set("gh-230")
	st.ingestSubject.Set("sub-230")
	st.ingestKind.Set("defect")
	st.ingestTitle.Set("合成缺陷：按钮对齐")
	st.ingestText.Set("125% 缩放下对不齐")
	st.submitIngest()

	waitCond("signal & source & task listed", func() bool {
		return len(st.signals) == 1 && len(st.sources) == 1 && st.signals[0].TaskID != nil
	})
}
