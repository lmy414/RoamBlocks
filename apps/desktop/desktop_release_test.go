package main

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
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
	editStart, editRelease                          chan struct{}
	editResult                                      liveTask
	ingestStarted                                   chan map[string]any
	ingestRelease                                   chan struct{}
}

func newDesktopReleaseFakeRPC() *desktopReleaseFakeRPC {
	rpc := &desktopReleaseFakeRPC{fakeProjectsTransport: newFakeProjectsTransport()}
	rpc.projects = []liveProject{{ID: "observatory", BotName: "星图 Bot", State: "active", Permissions: []string{liveTermCap, "workspace.browser"}}}
	return rpc
}

func (r *desktopReleaseFakeRPC) Call(ctx context.Context, method, project string, params any, key string, out any) error {
	if method == "watch.ingest" && r.ingestStarted != nil {
		r.ingestStarted <- params.(map[string]any)
		select {
		case <-r.ingestRelease:
			return json.Unmarshal([]byte(`{"id":"feedback-saved"}`), out)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if method == "task.edit" && r.editStart != nil {
		close(r.editStart)
		select {
		case <-r.editRelease:
		case <-ctx.Done():
			return ctx.Err()
		}
		b, err := json.Marshal(r.editResult)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, out)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	respond := func(data string) error { return json.Unmarshal([]byte(data), out) }
	switch method {
	case "service.status":
		if r.offline {
			return errors.New("synthetic offline")
		}
		return respond(`{"available":false,"workspace":true,"cursor":1}`)
	case "node.list":
		return respond(`{"items":[{"id":"feedback-node","projectId":"observatory","name":"本机反馈","channel":"feedback","action":"collect","enabled":true,"localCollection":true}],"localCollectionAvailable":true}`)
	case "watch.list", "watch.sources", "delivery.list", "task.list":
		return respond(`{"items":[],"next":null}`)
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

func TestDesktopReleaseFilesGuard(t *testing.T) {
	a, lc, _, _, _, _, _, _ := releaseTestWindow(t, 960, 600)
	files := newLiveFilesState(lc)
	a.locals["live.files.state"] = files
	files.baseText = "原文"
	files.candidateText = files.baseText
	files.editText.Set("回调尚未同步的候选文本")
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "未保存的编辑") {
		t.Fatalf("未保护文件编辑：%s", got)
	}
	files.editText.Set(files.baseText)
	files.actionMode = "confirm-write"
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "文件操作尚未完成") {
		t.Fatalf("未保护文件确认：%s", got)
	}
	files.actionMode = ""
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("没有未保存编辑仍禁止重启：%s", got)
	}
}

func TestDesktopReleaseRestoreAfterRollback(t *testing.T) {
	a, _, st, m, _, tr, drain, closed := releaseTestWindow(t, 390, 480)
	st.status.Current.Version = "1.9.0"
	st.status.Previous = &desktopupdate.Release{Version: "1.10.0"}
	a.GoTo(14)
	tr.Frame()
	if tr.HasText("回退到此版本") || !tr.HasText("可恢复版本") {
		t.Fatal("未识别之前回退操作保留的较新版本")
	}
	navClick(t, tr, "恢复到此版本")
	navClick(t, tr, "确认恢复并重启")
	releaseWait(t, tr, drain, func() bool { return *closed == 1 })
	if m.rollback != "1.10.0" {
		t.Fatal("未请求恢复已确认的版本")
	}
}

func TestDesktopReleaseDraftNoteAfterSave(t *testing.T) {
	a, lc, _, _, _, _, _, _ := releaseTestWindow(t, 960, 600)
	_ = liveTasksFor(a)
	task := liveTask{ID: "task-edit", Round: 1, State: "acceptance"}
	note := liveTaskActionNoteSig(a, task)
	note.Set("上一段依据")
	op := livePendingTaskOp{noteKey: liveTaskActionNoteKey(task), noteValue: note.Peek()}
	note.Set("紧接着修改的依据")
	clearConfirmedTaskNote(a, op)
	if got := desktopReleaseLocalBlock(a, lc); !strings.Contains(got, "未提交的任务备注") {
		t.Fatalf("迟到的回执丢掉了新编辑：%s", got)
	}
	op.noteValue = note.Peek()
	clearConfirmedTaskNote(a, op)
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("已确认的备注仍阻止重启：%s", got)
	}
}

func TestDesktopReleaseUsesTaskEditGuard(t *testing.T) {
	for _, changeAgain := range []bool{false, true} {
		name := "acknowledged edit allows restart"
		if changeAgain {
			name = "later draft survives acknowledgement"
		}
		t.Run(name, func(t *testing.T) {
			a, lc, st, m, rpc, tr, drain, closed := releaseTestWindow(t, 1000, 700)
			tasks := liveTasksFor(a)
			task := liveTask{ID: "task-edit", ProjectID: "observatory", State: "queued", Revision: 1, Round: 1,
				Title: "初稿", Text: "正文", Criteria: "条件"}
			f := liveTaskEditFormFor(a, task)
			f.open.Set(true)
			f.title.Set("已改标题")
			st.latest, st.prepared = m.release, &desktopupdate.Prepared{}
			st.touch()
			releasePanelClick(t, tr, false)
			confirm := func() {
				navClick(t, tr, "重启更新…")
				navClick(t, tr, "确认重启更新")
			}
			confirm()
			if !strings.Contains(st.notice, "未保存的任务表单") || *closed != 0 {
				t.Fatal("未调用任务模块自身的重启门禁")
			}

			rpc.editStart, rpc.editRelease = make(chan struct{}), make(chan struct{})
			rpc.editResult = task
			rpc.editResult.Revision++
			rpc.editResult.Title = f.title.Peek()
			input := f.input()
			tasks.EditTask(task, input[0], input[1], input[2])
			select {
			case <-rpc.editStart:
			case <-time.After(2 * time.Second):
				t.Fatal("没有发送任务编辑")
			}
			if desktopReleaseLocalBlock(a, lc) == "" {
				t.Fatal("未保护在途任务编辑")
			}
			if changeAgain {
				f.title.Set("另一份未保存的编辑")
			}
			close(rpc.editRelease)
			releaseWait(t, tr, drain, func() bool { return !tasks.Snapshot().OpInFlight && tasks.Snapshot().PendingOp == nil })
			if changeAgain {
				if f.title.Peek() != "另一份未保存的编辑" || !strings.Contains(desktopReleaseLocalBlock(a, lc), "未保存的任务表单") {
					t.Fatal("保存回执不应清掉较新的编辑")
				}
				f.reset()
			}
			if got := desktopReleaseLocalBlock(a, lc); got != "" {
				t.Fatalf("已清理的任务编辑仍阻止重启：%s", got)
			}
			// Only the independent service ledger can now block or allow restart.
			rpc.mu.Lock()
			rpc.task = "queued"
			rpc.mu.Unlock()
			confirm()
			releaseWait(t, tr, drain, func() bool { return strings.Contains(st.notice, "有任务正在排队") })
			rpc.mu.Lock()
			rpc.task = "reviewReady"
			rpc.mu.Unlock()
			confirm()
			releaseWait(t, tr, drain, func() bool { return *closed == 1 })
			if m.switched != 1 {
				t.Fatal("任务就绪后未提交重启更新")
			}
		})
	}
}

func TestDesktopReleaseGuardsEventDraftsAcrossNavigation(t *testing.T) {
	a, lc, release, m, rpc, tr, drain, closed := releaseTestWindow(t, 1180, 760)
	release.latest, release.prepared = m.release, &desktopupdate.Prepared{}
	release.touch()
	goEvents := func() *liveEventsState {
		a.GoTo(16)
		tr.Frame()
		st := liveEventsStateOf(a, lc)
		releaseWait(t, tr, drain, func() bool { return !st.loading && st.localAvailable })
		return st
	}
	goUpdate := func() { a.GoTo(14); tr.Frame() }
	confirm := func() {
		navClick(t, tr, "重启更新…")
		navClick(t, tr, "确认重启更新")
	}
	st := goEvents()
	navClick(t, tr, "添加节点")
	st.nodeDlgName.Set("旧节点草稿")
	st.nodeDlgCriteria.Set("旧节点条件")
	goUpdate()
	confirm()
	if !strings.Contains(release.notice, "监听节点尚未保存") || *closed != 0 || !st.nodeDlgOpen.Peek() {
		t.Fatal("切页后更新未保护节点表单")
	}
	goEvents()
	if st.nodeDlgName.Peek() != "旧节点草稿" {
		t.Fatal("尝试更新改动了旧草稿")
	}
	navClick(t, tr, "取消")
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("取消节点编辑后仍阻止重启：%s", got)
	}
	navClick(t, tr, "添加节点")
	if st.nodeDlgName.Peek() != "" || st.nodeDlgCriteria.Peek() != "" {
		t.Fatal("新节点表单复用了取消的输入")
	}
	navClick(t, tr, "取消")

	st.openIngest()
	tr.Frame()
	st.ingestTitle.Set("旧反馈草稿")
	goUpdate()
	confirm()
	if !strings.Contains(release.notice, "反馈尚未提交") || *closed != 0 || st.ingestTitle.Peek() != "旧反馈草稿" {
		t.Fatal("切页后更新未保护反馈表单")
	}
	goEvents()
	navClick(t, tr, "取消")
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("取消录入后仍阻止重启：%s", got)
	}
	st.openIngest()
	tr.Frame()
	if st.ingestTitle.Peek() != "" || st.ingestText.Peek() != "" {
		t.Fatal("新反馈表单复用了旧输入")
	}
	st.ingestSource.Set("feedback-sample")
	st.ingestSubject.Set("subject-sample")
	st.ingestTitle.Set("新反馈标题")
	st.ingestText.Set("新反馈详情")
	rpc.ingestStarted, rpc.ingestRelease = make(chan map[string]any, 1), make(chan struct{})
	navClick(t, tr, "提交")
	select {
	case params := <-rpc.ingestStarted:
		if params["title"] != "新反馈标题" || params["text"] != "新反馈详情" {
			t.Fatal("提交混入了旧输入")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("反馈未发送到合成服务")
	}
	navClick(t, tr, "取消")
	goUpdate()
	confirm()
	if !st.busy || st.ingestOpen.Peek() || st.desktopRestartBlock() == "" || *closed != 0 {
		t.Fatal("关闭表单后，尚未完成的提交仍应阻止重启")
	}
	close(rpc.ingestRelease)
	releaseWait(t, tr, drain, func() bool { return !st.busy })
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("反馈完成后仍阻止重启：%s", got)
	}
	confirm()
	releaseWait(t, tr, drain, func() bool { return *closed == 1 })
	if m.switched != 1 {
		t.Fatal("反馈完成后无法更新")
	}
}

func TestDesktopReleaseGuardsRetainedHistoryTopicTitle(t *testing.T) {
	a, lc, _, _, _, tr, _, _ := releaseTestWindow(t, 1280, 800)
	lc.SetActivePanelTab(PaneHistory)
	if !a.PanelOpen() {
		a.TogglePanel()
	}
	tr.Frame()
	navClick(t, tr, "新建专题")
	navClick(t, tr, "专题标题")
	tr.Type("还没创建的专题")
	title := a.locals["live.history.newtopic.title"].(*ui.Signal[string])
	if title.Peek() == "" {
		t.Fatal("专题标题未输入")
	}
	navClick(t, tr, "新建专题") // Hide the field without discarding its contents.
	a.GoTo(14)
	tr.Frame()
	if got := desktopReleaseLocalBlock(a, lc); got != releaseDraftBlock {
		t.Fatalf("隐藏标题后未拦截重启：%s", got)
	}
	title.Set("")
	if got := desktopReleaseLocalBlock(a, lc); got != "" {
		t.Fatalf("清空标题后仍拦截重启：%s", got)
	}
}
