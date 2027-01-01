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
				Name:         "样本项目",
				BotName:      "Mio-Core",
				State:        "active",
				GrantVersion: 2,
				Permissions:  []string{"watch", "review", "deliver", "followup", "execute", "workspace.files.read"},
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
				Name:         "只读项目",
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
					ID:              "node-1",
					ProjectID:       "proj-auth",
					Revision:        1,
					Name:            "本机反馈",
					Channel:         "feedback",
					Enabled:         true,
					Action:          "collect",
					Criteria:        "附复现步骤与截图",
					LocalCollection: true,
					Count:           2,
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
		return encode(map[string]any{"items": f.nodes[projectID], "localCollectionAvailable": projectID == "proj-auth"})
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

func TestLiveEventsPageAndSettingsNavigation(t *testing.T) {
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

	openNodeSettings := func(tr *ui.Tester, app *App, narrow bool) {
		t.Helper()
		if narrow {
			navClick(t, tr, "打开导航菜单")
		}
		navAbsent(t, tr, "节点与监听", "节点与渠道")
		if narrow {
			navClick(t, tr, "关闭菜单")
		}
		navClick(t, tr, "设置")
		if narrow {
			navClick(t, tr, "打开导航菜单")
		}
		navClick(t, tr, "节点与渠道")
		if app.Page() != 16 {
			t.Fatalf("节点与渠道未进入第 16 页：%d", app.Page())
		}
	}
	openNodeSettings(tt, a, false)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drainPost()
		tt.Frame()
		_, hasNode := tt.Find("本机反馈")
		_, hasSig := tt.Find("桌面端节点监听同步异常")
		if hasNode && hasSig {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	drainPost()
	tt.Frame()

	if _, ok := tt.Find("本机反馈"); !ok {
		t.Fatal("expected live node 反馈入口 on page 16")
	}
	if _, ok := tt.Find("prod-srv"); ok {
		t.Fatal("demo data prod-srv leaked into live page 16")
	}
	if _, ok := tt.Find("owner/RoamBlocks"); ok {
		t.Fatal("demo data owner/RoamBlocks leaked into live page 16")
	}

	for _, text := range []string{
		"使用中 · 可配置本机收集 · 可核对交付 · 可核对回访",
		"本机反馈 · 1 条来源 · 接入节点监听与交付凭据", "缺陷", "交付核验",
	} {
		navRequire(t, tt, text)
	}
	assertNoKeys := func() {
		t.Helper()
		for _, text := range tt.Texts() {
			for _, forbidden := range []string{"proj-auth", "node-1", "task-230", "sig-1", "del-1", "issue-230",
				"workspace.files.read", "active", "授权版本", "defect", "node.list", "watch.sources", "delivery.verify"} {
				if strings.Contains(text, forbidden) {
					t.Errorf("界面暴露内部表示 %q：%q", forbidden, text)
				}
			}
		}
	}
	assertNoKeys()
	navClick(t, tt, "筛选事件 本机反馈")
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		drainPost()
		tt.Frame()
		if !liveEventsStateOf(a, lc).loading {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	navRequire(t, tt, "仅显示「本机反馈」的事件。")
	assertNoKeys()

	// Verify delivery.verify updates receipt in UI.
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 200)
	tt.Frame()
	navAbsent(t, tt, "0123456789ab…")
	navClick(t, tt, "凭据摘要")
	navRequire(t, tt, "0123456789ab…")
	navAbsent(t, tt, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	navClick(t, tt, "凭据摘要")
	if err := tt.Click("核对本机回执 · 接入节点监听与交付凭据"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drainPost()
		tt.Frame()
		if _, ok := tt.Find("已核实"); ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	drainPost()
	tt.Frame()
	if _, ok := tt.Find("已核实"); !ok {
		t.Fatal("expected verified delivery state after verify")
	}

	assertNoKeys()

	// Switch to unauthorized paused project and ensure ingest/create are blocked.
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, -200)
	tt.Frame()
	if err := tt.Click("只读项目"); err != nil {
		t.Fatalf("click 只读项目: %v", err)
	}
	drainPost()
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, "录入反馈")
	if !ok {
		t.Fatal("expected 录入反馈 button")
	}
	if !info.Disabled {
		t.Fatal("expected 录入反馈 to be disabled on unauthorized project")
	}

	navRequire(t, tt, "已暂停 · 仅查看记录")

	// Narrow viewport (390x480) renders cleanly without panic or missing title.
	aNarrow := NewApp()
	lcNarrow := attachLiveClient(aNarrow, tr, t.TempDir())
	defer lcNarrow.Close()
	lcNarrow.SetPostMain(func(fn func()) { postCh <- fn })
	ttNarrow := ui.NewTester(aNarrow.View, 390, 480)
	t.Cleanup(ttNarrow.Close)
	openNodeSettings(ttNarrow, aNarrow, true)
	drainPost()
	ttNarrow.Frame()
	if _, ok := ttNarrow.Find("节点监听、来源与交付核验"); !ok {
		t.Fatal("expected page 16 title in narrow viewport")
	}
}

func TestLiveEventsEmptyOpensBotAndProjectSettings(t *testing.T) {
	t.Cleanup(appearanceResetActive)
	tr := newFakeEventsTransport()
	tr.projects = nil
	a := NewApp()
	lc := attachLiveClient(a, tr, t.TempDir())
	defer lc.Close()
	posted := make(chan func(), 64)
	lc.SetPostMain(func(fn func()) { posted <- fn })
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	navClick(t, tt, "设置")
	navClick(t, tt, "节点与渠道")
	timeout := time.After(3 * time.Second)
	for liveEventsStateOf(a, lc).loading {
		select {
		case fn := <-posted:
			fn()
		case <-timeout:
			t.Fatal("等待项目空态超时")
		}
	}
	tt.Frame()
	navRequire(t, tt, "暂无项目")
	navAbsent(t, tt, "暂无服务端项目", "前往项目管理")
	navClick(t, tt, "前往 Bot 与项目")
	if a.Page() != 12 || !shellIsSettingsPage(a, a.Page()) {
		t.Fatalf("空态未进入 Bot 与项目设置：%d", a.Page())
	}
}

func TestLiveEventsErrorsDoNotExposeServiceDetails(t *testing.T) {
	err := &miosvc.Error{Code: "INVALID_ARGUMENT", Message: "watch.ingest params.nodeId 无效"}
	if got := liveEventsError(err); got != "提交内容不符合要求，请检查后重试。" {
		t.Fatal(got)
	}
}

func TestLiveEventsWithRealNodeService(t *testing.T) {
	const script = `
import { startConfigured } from "../../services/mio/configured.mjs";
const server = await startConfigured(process.argv[1], undefined, { desktopManaged: true });
console.log(server.port);
`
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

	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "--eval", script, "--", dataDir)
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
			if p, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil {
				portCh <- p
				return
			}
		}
	}()

	select {
	case port = <-portCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for isolated Mio port")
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
		"name": "测试项目230", "botName": "Bot230",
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

	tt := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(tt.Close)
	navClick(t, tt, "设置")
	navClick(t, tt, "节点与渠道")

	st := liveEventsStateOf(a, lc)
	waitCond := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			drainPost()
			tt.Frame()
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

	if !st.localAvailable || st.project().Loops != (liveEventProjectLoops{}) || st.hasPerm("watch") {
		t.Fatal("本机收集不应要求项目循环或 watch 权限")
	}
	navClick(t, tt, "添加节点")
	if info := p16Access(t, tt, ui.RoleSwitch, "启用监听"); info.Checked {
		t.Fatal("创建节点时必须默认关闭")
	}
	navAbsent(t, tt, "自动派发", "待审批派发", "允许回访授权")
	st.nodeDlgName.Set("合成反馈节点")
	st.nodeDlgCriteria.Set("附复现与回归验证")
	navClick(t, tt, "创建")
	waitCond("已创建停用节点", func() bool { return len(st.nodes) == 1 && !st.nodes[0].Enabled && !st.loading })
	if st.canRecordFeedback() {
		t.Fatal("节点停用时不得录入反馈")
	}
	navClick(t, tt, "启用 合成反馈节点")
	waitCond("节点已启用", func() bool { return len(st.nodes) == 1 && st.nodes[0].Enabled && !st.loading })
	navClick(t, tt, "录入反馈")
	st.ingestSource.Set("src-230")
	st.ingestSubject.Set("sub-230")
	st.ingestTitle.Set("合成缺陷：按钮对齐")
	st.ingestText.Set("125% 缩放下对不齐")
	navClick(t, tt, "提交")
	waitCond("服务已收集反馈", func() bool {
		return len(st.signals) == 1 && len(st.sources) == 1 && !st.loading
	})
	if signal := st.signals[0]; signal.State != "collected" || signal.TaskID != nil || signal.ApprovalID != nil || len(st.tasks) != 0 {
		t.Fatalf("本机收集不得派单或发起审批：%+v", signal)
	}
	navRequire(t, tt, "使用中 · 可配置本机收集")
	navRequire(t, tt, "合成反馈节点 · 1 条来源")
	for _, text := range tt.Texts() {
		for _, hidden := range []string{proj.ID, st.nodes[0].ID, st.signals[0].ID, "workspace.files.read", "defect", "src-230"} {
			if strings.Contains(text, hidden) {
				t.Fatalf("本机反馈展示了内部表示：%q", text)
			}
		}
	}

	if shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_230")); shotPath != "" {
		if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(shotPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}

	navClick(t, tt, "停用 合成反馈节点")
	waitCond("节点已停用", func() bool { return len(st.nodes) == 1 && !st.nodes[0].Enabled && !st.loading })
	if st.canRecordFeedback() || len(st.signals) != 1 {
		t.Fatal("停用后必须禁止录入并保留既有反馈")
	}
}
