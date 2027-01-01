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
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const releaseFixtureNotes = "修复窄窗滚动位置。\n保留已保存的对话草稿。"

type desktopReleaseFakeManager struct {
	desktopReleaseManager
	mu                                                          sync.Mutex
	release                                                     *desktopupdate.Release
	checkErr, prepareErr, requestErr                            error
	checkStarted, prepareStarted, requestStarted, confirmCalled chan struct{}
	checkGate, prepareGate, requestGate                         <-chan struct{}
	progress                                                    desktopupdate.Progress
	switched                                                    int
	rollback                                                    string
}

func (m *desktopReleaseFakeManager) Check(ctx context.Context) (*desktopupdate.Release, error) {
	if m.checkStarted != nil {
		m.checkStarted <- struct{}{}
	}
	if m.checkGate != nil {
		select {
		case <-m.checkGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return m.release, m.checkErr
}
func (m *desktopReleaseFakeManager) Prepare(ctx context.Context, _ *desktopupdate.Release) (*desktopupdate.Prepared, error) {
	if m.prepareStarted != nil {
		m.prepareStarted <- struct{}{}
	}
	if m.prepareGate != nil {
		select {
		case <-m.prepareGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if m.prepareErr != nil {
		return nil, m.prepareErr
	}
	return &desktopupdate.Prepared{}, nil
}
func (m *desktopReleaseFakeManager) Progress() desktopupdate.Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.progress
}
func (m *desktopReleaseFakeManager) RequestSwitch(ctx context.Context, p *desktopupdate.Prepared) error {
	if m.requestStarted != nil {
		m.requestStarted <- struct{}{}
	}
	if m.requestGate != nil {
		select {
		case <-m.requestGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if p == nil {
		return desktopupdate.ErrStale
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.requestErr == nil {
		m.switched++
	}
	return m.requestErr
}
func (m *desktopReleaseFakeManager) RequestRollback(_ context.Context, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.requestErr == nil {
		m.rollback = version
	}
	return m.requestErr
}
func (m *desktopReleaseFakeManager) ConfirmStart() error {
	m.confirmCalled <- struct{}{}
	return nil
}

// Synthetic service has an off-screen session and an independent project.
// Old history is paginated so a local-only or first-page-only check fails.
type desktopReleaseFakeRPC struct {
	*fakeProjectsTransport
	mu                                              sync.Mutex
	job, task                                       string
	terminal, browser, imminent, offline, badCursor bool
	messagePages                                    int
}

func newDesktopReleaseFakeRPC() *desktopReleaseFakeRPC {
	rpc := &desktopReleaseFakeRPC{fakeProjectsTransport: newFakeProjectsTransport()}
	rpc.projects = []liveProject{{ID: "observatory", BotName: "星图 Bot", State: "active", Permissions: []string{liveTermCap, "workspace.browser"}}}
	return rpc
}

func (r *desktopReleaseFakeRPC) Call(ctx context.Context, method, project string, params any, key string, out any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	respond := func(data string) error { return json.Unmarshal([]byte(data), out) }
	switch method {
	case "service.status":
		if r.offline {
			return errors.New("synthetic offline")
		}
		return respond(`{"available":false,"workspace":true,"cursor":1}`)
	case "task.board":
		if r.task != "" {
			return respond(`{"items":[{"state":"` + r.task + `"}],"next":null}`)
		}
		return respond(`{"items":[],"next":null}`)
	case "project.list":
		return respond(`{"items":[{"id":"observatory","botName":"星图 Bot","state":"active","permissions":["workspace.terminal","workspace.browser"]}],"next":null}`)
	case "session.list":
		if project == "observatory" {
			return respond(`{"items":[{"id":"other","role":"main"}],"next":null}`)
		}
		return respond(`{"items":[{"id":"main","role":"private"}],"next":null}`)
	case "message.list":
		if project != "observatory" {
			return respond(`{"items":[],"next":null}`)
		}
		r.messagePages++
		p, _ := params.(map[string]any)
		if r.badCursor {
			return respond(`{"items":[],"next":0}`)
		}
		if p["after"] == int64(0) {
			return respond(`{"items":[{"state":"completed"}],"next":2}`)
		}
		if r.job != "" {
			return respond(`{"items":[{"state":"` + r.job + `"}],"next":null}`)
		}
		return respond(`{"items":[],"next":null}`)
	case "workspace.terminal.list":
		if r.terminal {
			return respond(`[{"id":"shell","status":"running"}]`)
		}
		return respond(`[]`)
	case "workspace.browser.list":
		if r.browser {
			return respond(`[{"id":"tab"}]`)
		}
		return respond(`[]`)
	case "plan.list":
		if r.imminent {
			return respond(`{"items":[{"action":"agent","state":"active","nextAt":1}],"next":null}`)
		}
		return respond(`{"items":[],"next":null}`)
	default:
		return r.fakeProjectsTransport.Call(ctx, method, project, params, key, out)
	}
}

func releaseTestWindow(t *testing.T, width, height float32) (*App, *liveClient, *desktopReleaseState, *desktopReleaseFakeManager, *desktopReleaseFakeRPC, *ui.Tester, func(), *int) {
	t.Helper()
	rpc := newDesktopReleaseFakeRPC()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	drain := setupLiveTestPost(lc)
	closed := new(int)
	st := newDesktopReleaseState(a, lc.dispatchUI, func() { *closed++ })
	m := &desktopReleaseFakeManager{release: &desktopupdate.Release{Version: "1.1.0", Commit: strings.Repeat("b", 40), Notes: releaseFixtureNotes}, confirmCalled: make(chan struct{}, 2)}
	st.manager, st.ready, st.notice = m, true, ""
	st.status.Current = &desktopupdate.Release{Version: "1.0.0", Commit: strings.Repeat("a", 40)}
	lc.mu.Lock()
	lc.status = liveServiceStatus{Connected: true, ContractLoaded: true, Available: false}
	lc.contractMethods = map[string]bool{"service.status": true, "session.list": true, "message.list": true}
	lc.mu.Unlock()
	tr := ui.NewTester(a.View, width, height)
	t.Cleanup(func() { st.stop(); _ = lc.Close(); tr.Close() })
	return a, lc, st, m, rpc, tr, drain, closed
}

func releaseWait(t *testing.T, tr *ui.Tester, drain func(), cond func() bool) {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		drain()
		tr.Frame()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待更新状态，当前界面：%v", tr.Texts())
}

func releasePanelClick(t *testing.T, tr *ui.Tester, narrow bool) {
	t.Helper()
	if narrow {
		navClick(t, tr, "打开导航菜单")
	}
	navClick(t, tr, "版本更新")
	if !tr.HasText("当前版本 · 稳定通道") {
		t.Fatalf("更新小面板未打开: %v", tr.Texts())
	}
}

func TestDesktopReleaseRestartAfterWorkClears(t *testing.T) {
	_, lc, st, m, rpc, tr, drain, closed := releaseTestWindow(t, 1180, 760)
	releasePanelClick(t, tr, false)
	navClick(t, tr, "检查更新")
	releaseWait(t, tr, drain, func() bool { return st.latest != nil && tr.HasText("v1.1.0") })
	navClick(t, tr, "准备更新")
	releaseWait(t, tr, drain, func() bool { return st.prepared != nil })
	if m.switched != 0 || *closed != 0 {
		t.Fatal("准备阶段切换了版本")
	}

	lc.mu.Lock()
	lc.pendingDrafts["|other"] = "未保存的其他会话草稿"
	lc.mu.Unlock()
	confirm := func() {
		navClick(t, tr, "重启更新…")
		navClick(t, tr, "确认重启更新")
	}
	confirm()
	if !tr.HasText(releaseDraftBlock) || *closed != 0 {
		t.Fatal("未保护跨会话草稿")
	}
	lc.mu.Lock()
	delete(lc.pendingDrafts, "|other")
	lc.draftText = "已经保存的当前草稿"
	lc.mu.Unlock()

	rpc.mu.Lock()
	rpc.job = "running"
	rpc.mu.Unlock()
	confirm()
	releaseWait(t, tr, drain, func() bool { return strings.Contains(st.notice, "有对话正在处理") })
	if *closed != 0 || m.switched != 0 {
		t.Fatal("后台对话未结束时切换了版本")
	}

	rpc.mu.Lock()
	rpc.job = ""
	rpc.mu.Unlock()
	m.requestErr = desktopupdate.ErrSignature
	confirm()
	releaseWait(t, tr, drain, func() bool { return strings.Contains(st.notice, "未通过校验") })
	if *closed != 0 || m.switched != 0 {
		t.Fatal("校验失败时关闭了窗口")
	}

	m.requestErr = nil
	confirm()
	releaseWait(t, tr, drain, func() bool { return *closed == 1 })
	if m.switched != 1 || st.phase != releaseExiting || lc.Snapshot().DraftText != "已经保存的当前草稿" {
		t.Fatal("解除阻塞后未正常重启，或重启前清掉了已保存草稿")
	}
}

func TestDesktopReleaseCancelAndProgress(t *testing.T) {
	_, _, st, m, _, tr, drain, closed := releaseTestWindow(t, 390, 480)
	releasePanelClick(t, tr, true)
	navClick(t, tr, "检查更新")
	releaseWait(t, tr, drain, func() bool { return st.latest != nil })
	m.prepareStarted = make(chan struct{}, 2)
	m.prepareGate = make(chan struct{})
	m.progress = desktopupdate.Progress{Phase: "copy", Bytes: 64, Total: 128}
	navClick(t, tr, "准备更新")
	releaseWait(t, tr, drain, func() bool { return tr.HasText("正在复制更新包… 50%") })
	navClick(t, tr, "取消")
	releaseWait(t, tr, drain, func() bool { return tr.HasText("已取消，当前版本未更改。") })
	if st.prepared != nil || m.switched != 0 || *closed != 0 {
		t.Fatal("取消准备后有版本变动")
	}
	m.prepareGate = nil
	navClick(t, tr, "准备更新")
	releaseWait(t, tr, drain, func() bool { return st.prepared != nil })
	navClick(t, tr, "重启更新…")
	tr.Key(0, ui.KeyEscape)
	tr.Frame()
	if st.dialog.Peek() || m.switched != 0 || *closed != 0 {
		t.Fatal("Esc 后有版本变动")
	}

	m.requestStarted, m.requestGate = make(chan struct{}, 1), make(chan struct{})
	navClick(t, tr, "重启更新…")
	navClick(t, tr, "确认重启更新")
	releaseWait(t, tr, drain, func() bool { return len(m.requestStarted) == 1 })
	navClick(t, tr, "取消")
	releaseWait(t, tr, drain, func() bool { return tr.HasText("已取消，当前版本未更改。") })
	if m.switched != 0 || *closed != 0 {
		t.Fatal("已取消重启仍提交切换")
	}
}

func TestDesktopReleaseSafetyService(t *testing.T) {
	cases := []struct {
		name, want string
		configure  func(*desktopReleaseFakeRPC)
	}{
		{"idle with unavailable model", "", func(*desktopReleaseFakeRPC) {}},
		{"offline", releaseServiceUnknown, func(r *desktopReleaseFakeRPC) { r.offline = true }},
		{"cursor", releaseServiceUnknown, func(r *desktopReleaseFakeRPC) { r.badCursor = true }},
		{"review", "有任务正在执行", func(r *desktopReleaseFakeRPC) { r.task = "reviewing" }},
		{"imminent scheduled work", "有计划即将启动", func(r *desktopReleaseFakeRPC) { r.imminent = true }},
		{"terminal", "有终端尚未关闭", func(r *desktopReleaseFakeRPC) { r.terminal = true }},
		{"browser", "有工作现场浏览器尚未关闭", func(r *desktopReleaseFakeRPC) { r.browser = true }},
		{"queued message on second page", "有对话正在处理", func(r *desktopReleaseFakeRPC) { r.job = "queued" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rpc := newDesktopReleaseFakeRPC()
			tc.configure(rpc)
			got := desktopReleaseServiceBlock(t.Context(), rpc)
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if rpc.job != "" && rpc.messagePages != 2 {
				t.Fatal("漏查后续消息页")
			}
		})
	}
}

func TestDesktopReleaseConfirmRequiresWindowAndBusinessHandshake(t *testing.T) {
	_, lc, st, m, _, tr, drain, _ := releaseTestWindow(t, 960, 600)
	st.ready = false
	st.confirmStart(false, true)
	lc.mu.Lock()
	lc.status.Connected = false
	lc.mu.Unlock()
	st.confirmStart(true, lc.desktopReleaseHandshake())
	if st.confirming || len(m.confirmCalled) != 0 {
		t.Fatal("在窗口或业务握手就绪前写了回执")
	}
	lc.mu.Lock()
	lc.status.Connected = true
	lc.mu.Unlock()
	st.confirmStart(true, lc.desktopReleaseHandshake())
	st.confirmStart(true, lc.desktopReleaseHandshake())
	releaseWait(t, tr, drain, func() bool { return st.ready })
	if len(m.confirmCalled) != 1 {
		t.Fatal("模型暂不可用时业务握手未能完成一次回执")
	}
}

func TestDesktopReleasePageAndRollback(t *testing.T) {
	a, _, st, m, _, tr, drain, closed := releaseTestWindow(t, 1180, 760)
	appearanceFor(a).SetTheme(appearanceThemeDark)
	tr.Frame()
	st.status.Previous = &desktopupdate.Release{Version: "0.9.0", Commit: strings.Repeat("c", 40)}
	st.latest = m.release
	st.notice = "更新已准备好。"
	st.prepared = &desktopupdate.Prepared{}
	st.touch()
	releasePanelClick(t, tr, false)
	navClick(t, tr, "版本详情")
	if a.Page() != 14 || !tr.HasText("更新说明") || !tr.HasText("修复窄窗滚动位置。") || !tr.HasText("上一版本") {
		t.Fatalf("版本页没有读取同一状态: %v", tr.Texts())
	}
	if p := os.Getenv("MIO_RELEASE_TEST_SCREENSHOT"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal("无法创建截图", err)
		}
		err = png.Encode(f, tr.Image())
		_ = f.Close()
		if err != nil {
			t.Fatal("无法写入截图", err)
		}
	}
	navClick(t, tr, "回退到此版本")
	navClick(t, tr, "取消")
	if m.rollback != "" || *closed != 0 {
		t.Fatal("取消回退仍提交了请求")
	}
	navClick(t, tr, "回退到此版本")
	navClick(t, tr, "确认回退并重启")
	releaseWait(t, tr, drain, func() bool { return *closed == 1 })
	if m.rollback != "0.9.0" || m.switched != 0 {
		t.Fatal("未回退到经确认的版本")
	}
}

type testDesktopRestartGuard struct{ reason string }

func (g *testDesktopRestartGuard) desktopRestartBlock() string { return g.reason }

func TestDesktopReleaseEditorGuard(t *testing.T) {
	a, _, st, m, _, tr, drain, closed := releaseTestWindow(t, 1000, 700)
	const reason = "请先保存文件编辑。"
	g := &testDesktopRestartGuard{reason: reason}
	a.Local("test.editor", func() any { return g })
	st.latest, st.prepared = m.release, &desktopupdate.Prepared{}
	st.touch()
	releasePanelClick(t, tr, false)
	confirm := func() {
		navClick(t, tr, "重启更新…")
		navClick(t, tr, "确认重启更新")
	}
	confirm()
	if !tr.HasText(reason) || m.switched != 0 {
		t.Fatal("未使用模块自身的重启保护")
	}
	g.reason = ""
	confirm()
	releaseWait(t, tr, drain, func() bool { return *closed == 1 })
}

func TestDesktopReleaseWithLoopbackService(t *testing.T) {
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not available")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	token := hex.EncodeToString(key)
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "services", "mio", "cli.mjs"), t.TempDir())
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	ports := make(chan int, 1)
	go func() {
		defer close(ports)
		s := bufio.NewScanner(stdout)
		for s.Scan() {
			if p, ok := strings.CutPrefix(s.Text(), "Mio 127.0.0.1:"); ok {
				port, _ := strconv.Atoi(strings.TrimSpace(p))
				ports <- port
				return
			}
		}
	}()
	var port int
	select {
	case port = <-ports:
	case <-ctx.Done():
	}
	if port == 0 {
		t.Fatal("隔离服务未监听")
	}
	rpc, err := miosvc.New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer rpc.Close()
	if reason := desktopReleaseServiceBlock(ctx, rpc); reason != "" {
		t.Fatalf("空闲服务没有通过守卫：%s", reason)
	}
	var message liveMessage
	if err := rpc.Call(ctx, "message.send", "", map[string]any{"sessionId": "main", "text": "合成的排队消息"}, miosvc.NewKey(), &message); err != nil {
		t.Fatal(err)
	}
	if reason := desktopReleaseServiceBlock(ctx, rpc); !strings.Contains(reason, "有对话正在处理") {
		t.Fatalf("未拦截实际服务队列：%s", reason)
	}
	if err := rpc.Call(ctx, "message.stop", "", map[string]any{"sessionId": "main", "id": message.ID, "revision": message.Revision}, miosvc.NewKey(), nil); err != nil {
		t.Fatal(err)
	}
	if reason := desktopReleaseServiceBlock(ctx, rpc); reason != "" {
		t.Fatalf("停止后未解除重启限制：%s", reason)
	}
}

func TestDesktopReleasePlansAndBudgetGuard(t *testing.T) {
	a, lc, _, _, _, _, _, _ := releaseTestWindow(t, 960, 600)
	plans := &liveMemoryPlanStore{planModalOpen: ui.NewSignal(false), proposeOpen: ui.NewSignal(false)}
	model := &liveModelState{}
	a.locals[liveMemoryPlansLocalKey] = plans
	a.locals[liveModelLocalKey] = model
	plans.planModalOpen.Set(true)
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "计划编辑") {
		t.Fatalf("未保护计划草稿：%s", got)
	}
	plans.planModalOpen.Set(false)
	plans.memEditActive = true
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "记忆编辑") {
		t.Fatalf("未保护记忆草稿：%s", got)
	}
	plans.memEditActive = false
	model.budgetDirty = true
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "预算修改") {
		t.Fatalf("未保护预算草稿：%s", got)
	}
	model.budgetDirty = false
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("保存后仍禁止重启：%s", got)
	}
}
