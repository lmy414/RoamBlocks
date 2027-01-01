package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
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

type fakeInboxTransport struct {
	mu            sync.Mutex
	calls         []string
	keys          []string
	release       *liveReleaseStatus
	releaseErr    error
	notifications []liveServiceNotification
	approvals     []liveServiceApproval
	nextRev       int64
	eventCh       chan json.RawMessage
}

func newFakeInboxTransport() *fakeInboxTransport {
	prev := "v0.9.0"
	next := "v1.1.0"
	return &fakeInboxTransport{
		release: &liveReleaseStatus{
			Current:  "v1.0.0",
			Previous: &prev,
			Next:     &next,
		},
		nextRev: 10,
		eventCh: make(chan json.RawMessage, 16),
	}
}

func (f *fakeInboxTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeInboxTransport) Call(_ context.Context, method, projectID string, params any, key string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if key != "" {
		f.keys = append(f.keys, key)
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
			*rp = json.RawMessage(b)
			return nil
		}
		return json.Unmarshal(b, out)
	}

	switch method {
	case "service.status":
		return encode(map[string]any{"available": true, "reason": "", "workspace": false, "cursor": 1})
	case "session.list":
		return encode(map[string]any{"items": []any{}, "next": nil})
	case "message.list":
		return encode(map[string]any{"items": []any{}, "next": nil})
	case "draft.get":
		return encode(nil)
	case "notification.inbox":
		unreadOnly, _ := p["unread"].(bool)
		var items []liveServiceNotification
		for _, n := range f.notifications {
			if unreadOnly && n.Read {
				continue
			}
			items = append(items, n)
		}
		return encode(map[string]any{"items": items, "next": nil})
	case "notification.list":
		unreadOnly, _ := p["unread"].(bool)
		var items []liveServiceNotification
		for _, n := range f.notifications {
			if unreadOnly && n.Read {
				continue
			}
			if projectID == "" && n.ProjectID == nil {
				items = append(items, n)
			} else if projectID != "" && n.ProjectID != nil && *n.ProjectID == projectID {
				items = append(items, n)
			}
		}
		return encode(map[string]any{"items": items, "next": nil})
	case "notification.read":
		id, _ := p["id"].(string)
		revF, _ := p["revision"].(float64)
		rev := int64(revF)
		for i := range f.notifications {
			if f.notifications[i].ID == id {
				if f.notifications[i].Revision != rev {
					return &miosvc.Error{Code: "CONFLICT", Message: "revision mismatch"}
				}
				f.notifications[i].Read = true
				f.notifications[i].Revision++
				return encode(f.notifications[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "notification not found"}
	case "approval.inbox":
		var items []liveServiceApproval
		for _, ap := range f.approvals {
			if ap.State == "pending" || ap.State == "deferred" || ap.State == "uncertain" {
				items = append(items, ap)
			}
		}
		return encode(map[string]any{"items": items, "next": nil})
	case "approval.list":
		var items []liveServiceApproval
		for _, ap := range f.approvals {
			if projectID == "" && ap.ProjectID == nil {
				items = append(items, ap)
			} else if projectID != "" && ap.ProjectID != nil && *ap.ProjectID == projectID {
				items = append(items, ap)
			}
		}
		return encode(map[string]any{"items": items, "next": nil})
	case "release.status":
		if f.releaseErr != nil {
			return f.releaseErr
		}
		return encode(f.release)
	case "release.request":
		if f.releaseErr != nil {
			return f.releaseErr
		}
		kind, _ := p["kind"].(string)
		target, _ := p["target"].(string)
		cur := f.release.Current
		title := "升级至 " + target
		if kind == "rollback" {
			title = "回退至 " + target
		}
		f.nextRev++
		ap := liveServiceApproval{
			ID:        fmt.Sprintf("ap-rel-%d", f.nextRev),
			Revision:  1,
			CreatedAt: 1735689600000,
			UpdatedAt: 1735689600000,
			Kind:      kind,
			Target:    target,
			Title:     title,
			State:     "pending",
			Original:  &cur,
		}
		f.approvals = append(f.approvals, ap)
		return encode(ap)
	case "approval.decide":
		id, _ := p["id"].(string)
		revF, _ := p["revision"].(float64)
		rev := int64(revF)
		decision, _ := p["decision"].(string)
		for i := range f.approvals {
			if f.approvals[i].ID == id {
				if f.approvals[i].Revision != rev {
					return &miosvc.Error{Code: "CONFLICT", Message: "revision mismatch"}
				}
				f.approvals[i].Revision++
				switch decision {
				case "approve":
					if f.approvals[i].Kind == "update" || f.approvals[i].Kind == "rollback" {
						f.approvals[i].State = "running"
					} else {
						f.approvals[i].State = "approved"
					}
				case "reject":
					f.approvals[i].State = "rejected"
				case "defer":
					f.approvals[i].State = "deferred"
				}
				return encode(f.approvals[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "approval not found"}
	case "release.reconcile":
		id, _ := p["id"].(string)
		revF, _ := p["revision"].(float64)
		rev := int64(revF)
		for i := range f.approvals {
			if f.approvals[i].ID == id {
				if f.approvals[i].Revision != rev || f.approvals[i].State != "uncertain" {
					return &miosvc.Error{Code: "CONFLICT", Message: "not uncertain"}
				}
				f.approvals[i].Revision++
				f.approvals[i].State = "approved"
				f.approvals[i].Reason = nil
				if f.release != nil {
					prev := f.release.Current
					f.release.Current = f.approvals[i].Target
					f.release.Previous = &prev
					f.release.Next = nil
				}
				return encode(f.approvals[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "approval not found"}
	default:
		return encode(map[string]any{})
	}
}

func (f *fakeInboxTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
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

func (f *fakeInboxTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeInboxTransport) Close() error { return nil }

func setupLiveInboxApp(t *testing.T, tr liveTransport, width, height float32) (*App, *liveClient, *ui.Tester) {
	t.Helper()
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	lc := attachLiveClient(a, tr, t.TempDir())
	t.Cleanup(func() { _ = lc.Close() })
	a.GoTo(p14Page)
	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, width, height)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { lc.SetPostMain(nil) })
	return a, lc, tt
}

func waitInboxUntil(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	dl := time.Now().Add(3 * time.Second)
	for time.Now().Before(dl) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%v", desc, tt.Texts())
}

func TestLiveInboxNoDemoFallbackOnServiceError(t *testing.T) {
	tr := newFakeInboxTransport()
	tr.releaseErr = &miosvc.Error{Code: "UNAVAILABLE", Message: "未配置版本适配器"}
	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)

	waitInboxUntil(t, tt, "release error displayed", func() bool {
		return tt.HasText("无法读取版本状态（UNAVAILABLE）")
	})

	// Must never show Demo versions or Demo approvals in Live mode.
	for _, forbidden := range []string{"v0.3.16", "v0.3.17", "hot-update-14", "dependency-xterm", "升级并热更新"} {
		if tt.HasText(forbidden) {
			t.Fatalf("demo text %q leaked into live mode page 14", forbidden)
		}
	}
}

func TestLiveInboxNotificationCenterAndLocate(t *testing.T) {
	tr := newFakeInboxTransport()
	proj := "proj-alpha"
	tr.notifications = []liveServiceNotification{
		{
			ID:        "n-ap-1",
			ProjectID: &proj,
			Revision:  1,
			CreatedAt: 1735689600000,
			UpdatedAt: 1735689600000,
			Kind:      "approval",
			Target:    "ap-task-1",
			Text:      "待审批：授权修复登录竞态",
			Read:      false,
		},
		{
			ID:        "n-task-1",
			ProjectID: &proj,
			Revision:  1,
			CreatedAt: 1735689500000,
			UpdatedAt: 1735689500000,
			Kind:      "task",
			Target:    "task-99",
			Text:      "任务等待验收：修复登录竞态",
			Read:      false,
		},
	}
	tr.approvals = []liveServiceApproval{
		{
			ID:           "ap-task-1",
			ProjectID:    &proj,
			Revision:     1,
			CreatedAt:    1735689600000,
			UpdatedAt:    1735689600000,
			Kind:         "task",
			Target:       "sig-1",
			Title:        "授权修复登录竞态",
			State:        "pending",
			GrantVersion: 2,
		},
	}

	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)
	a.GoTo(1)
	tt.Frame()

	waitInboxUntil(t, tt, "unread notification badge count 2", func() bool {
		return st.unreadCount() == 2
	})

	// Open notification center dialog via the header bell button.
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("click notification bell: %v", err)
	}
	tt.Frame()

	waitInboxUntil(t, tt, "service notifications rendered", func() bool {
		return tt.HasText("实时服务收件箱（notification.inbox）") &&
			tt.HasText("待审批：授权修复登录竞态")
	})

	// Mark single notification read.
	if err := tt.Click("标为已读：n-ap-1"); err != nil {
		t.Fatalf("click mark read: %v", err)
	}
	waitInboxUntil(t, tt, "n-ap-1 marked read", func() bool {
		return st.unreadCount() == 1 && tt.HasText("已读")
	})

	// Read notification remains queryable via the "已读" filter.
	if err := tt.Click("筛选通知：已读"); err != nil {
		t.Fatalf("click filter read: %v", err)
	}
	tt.Frame()
	if !tt.HasText("待审批：授权修复登录竞态") || tt.HasText("任务等待验收：修复登录竞态") {
		t.Fatalf("expected only read notification under 已读 filter; texts=%v", tt.Texts())
	}
	if err := tt.Click("筛选通知：全部"); err != nil {
		t.Fatalf("click filter all: %v", err)
	}
	tt.Frame()

	// Locate approval notification -> navigates to page 14 and focuses ap-task-1.
	if err := tt.Click("定位通知目标：n-ap-1"); err != nil {
		t.Fatalf("click locate n-ap-1: %v", err)
	}
	tt.Frame()
	if a.Page() != 14 {
		t.Fatalf("expected locate approval to go to page 14, got %d", a.Page())
	}
	if got := st.focusApprovalID.Peek(); got != "ap-task-1" {
		t.Fatalf("expected focusApprovalID=ap-task-1, got %q", got)
	}

	// Re-open and locate task notification -> navigates to page 11.
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("re-open notification center: %v", err)
	}
	tt.Frame()
	if err := tt.Click("定位通知目标：n-task-1"); err != nil {
		t.Fatalf("click locate n-task-1: %v", err)
	}
	tt.Frame()
	if a.Page() != 11 {
		t.Fatalf("expected locate task to go to page 11, got %d", a.Page())
	}
	// Verify project-scoped notification.list toggle when a project is active.
	lc.OpenSession("proj-alpha", "main")
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("open notification center for project scope: %v", err)
	}
	tt.Frame()
	if err := tt.Click("切换通知范围：当前项目"); err != nil {
		t.Fatalf("click switch to project scope: %v", err)
	}
	waitInboxUntil(t, tt, "project notification.list active", func() bool {
		return tt.HasText("当前项目通知（notification.list · proj-alpha）")
	})
	tr.mu.Lock()
	hasListCall := false
	for _, c := range tr.calls {
		if c == "notification.list" {
			hasListCall = true
			break
		}
	}
	tr.mu.Unlock()
	if !hasListCall {
		t.Fatal("expected notification.list RPC call when switching to project scope")
	}
	if err := tt.Click("关闭通知"); err != nil {
		t.Fatalf("close notification center: %v", err)
	}
	tt.Frame()
}

func TestLiveInboxReleaseRequestApproveReconcileAndReject(t *testing.T) {
	tr := newFakeInboxTransport()
	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	lc.Refresh()
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)

	waitInboxUntil(t, tt, "release status v1.0.0 -> v1.1.0 loaded", func() bool {
		return tt.HasText("可用更新 v1.1.0") && tt.HasText("发起升级请求")
	})

	// 1. Request update -> creates pending approval (request accepted, NOT effective).
	if err := tt.Click("发起升级请求"); err != nil {
		t.Fatalf("click request update: %v", err)
	}
	waitInboxUntil(t, tt, "pending approval created", func() bool {
		return tt.HasText("升级至 v1.1.0") && tt.HasText("待审批")
	})
	if tr.release.Current != "v1.0.0" {
		t.Fatalf("request alone must not change current version, got %s", tr.release.Current)
	}

	// 2. Approve -> transitions to running (accepted for execution, still NOT effective).
	tr.mu.Lock()
	apID := tr.approvals[0].ID
	tr.mu.Unlock()
	if err := tt.Click("批准 " + apID); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	waitInboxUntil(t, tt, "approval running state", func() bool {
		return tt.HasText("受理执行中")
	})
	if tr.release.Current != "v1.0.0" {
		t.Fatalf("running approval must not report current=v1.1.0 yet, got %s", tr.release.Current)
	}

	// 3. Simulate service marking approval uncertain -> UI shows 重新核实回执.
	tr.mu.Lock()
	reason := "等待版本回执核对"
	tr.approvals[0].State = "uncertain"
	tr.approvals[0].Revision++
	tr.approvals[0].Reason = &reason
	tr.mu.Unlock()
	tr.eventCh <- json.RawMessage(`{"seq":1,"projectId":null,"type":"approval.changed","at":1735689601000,"data":{"id":"` + apID + `"}}`)

	waitInboxUntil(t, tt, "uncertain state and reconcile button", func() bool {
		_, ok := tt.Find("重新核实回执 " + apID)
		return ok
	})

	// 4. Reconcile -> verifies receipt, transitions to approved & current=v1.1.0.
	if err := tt.Click("重新核实回执 " + apID); err != nil {
		t.Fatalf("click reconcile: %v", err)
	}
	waitInboxUntil(t, tt, "reconciled to v1.1.0", func() bool {
		return tt.HasText("已是最新 v1.1.0") && tt.HasText("已生效")
	})

	// 5. Rollback popover -> cancel does nothing, confirm creates rollback request, reject keeps v1.1.0.
	if err := tt.Click("回退到此版本 v1.0.0"); err != nil {
		t.Fatalf("click rollback trigger: %v", err)
	}
	tt.Frame()
	if !tt.HasText("发起回退到 v1.0.0 请求？") {
		t.Fatal("rollback confirmation popover did not open")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	tr.mu.Lock()
	countAfterCancel := len(tr.approvals)
	tr.mu.Unlock()
	if countAfterCancel != 1 {
		t.Fatalf("cancel must not submit rollback request, got %d approvals", countAfterCancel)
	}

	if err := tt.Click("回退到此版本 v1.0.0"); err != nil {
		t.Fatalf("click rollback trigger 2: %v", err)
	}
	tt.Frame()
	if err := tt.Click("确认发起回退 v1.0.0"); err != nil {
		t.Fatalf("click confirm rollback: %v", err)
	}
	waitInboxUntil(t, tt, "rollback approval created", func() bool {
		return tt.HasText("回退至 v1.0.0")
	})
	tr.mu.Lock()
	rbID := tr.approvals[1].ID
	tr.mu.Unlock()
	if err := tt.Click("拒绝 " + rbID); err != nil {
		t.Fatalf("click reject rollback: %v", err)
	}
	waitInboxUntil(t, tt, "rollback rejected", func() bool {
		return tt.HasText("已拒绝")
	})
	if tr.release.Current != "v1.1.0" {
		t.Fatalf("rejected rollback must keep v1.1.0, got %s", tr.release.Current)
	}
}

func TestLiveInboxNarrowLayout(t *testing.T) {
	tr := newFakeInboxTransport()
	tr.approvals = []liveServiceApproval{
		{
			ID:        "ap-narrow-1",
			Revision:  1,
			CreatedAt: 1735689600000,
			UpdatedAt: 1735689600000,
			Kind:      "task",
			Target:    "sig-n",
			Title:     "窄窗待批事项",
			State:     "pending",
		},
	}
	a, lc, tt := setupLiveInboxApp(t, tr, 390, 844)
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)

	waitInboxUntil(t, tt, "narrow approvals inline", func() bool {
		_, ok := tt.Find("批准 ap-narrow-1")
		return tt.HasText("窄窗待批事项") && ok
	})
}

func TestLiveInboxRealNodeService(t *testing.T) {
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}
	svcDir, err := filepath.Abs(filepath.Join("..", "..", "services", "mio"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(svcDir, "gateway.mjs")); err != nil {
		t.Skipf("services/mio not present: %v", err)
	}

	relDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()

	var tokBytes [32]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes[:])

	manifests := map[string]string{}
	for _, v := range []string{"v1", "v2"} {
		m := []byte(fmt.Sprintf(`{"version":%q}`, v))
		if err := os.WriteFile(filepath.Join(relDir, v+".manifest.json"), m, 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(m)
		manifests[v] = hex.EncodeToString(sum[:])
	}
	if err := os.WriteFile(filepath.Join(relDir, "state.json"), []byte(`{"current":"v1","previous":null,"next":"v2"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgBytes, _ := json.Marshal(map[string]any{
		"release": map[string]any{
			"directory": relDir,
			"manifests": manifests,
		},
	})
	cfgPath := filepath.Join(t.TempDir(), "mio-config.json")
	if err := os.WriteFile(cfgPath, cfgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(svcDir, "cli.mjs"), dataDir, cfgPath)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start node release service: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	portCh := make(chan int, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "Mio 127.0.0.1:") {
				if p, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Mio 127.0.0.1:"))); err == nil {
					portCh <- p
					return
				}
			}
		}
	}()

	var port int
	select {
	case port = <-portCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for real node release service")
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	a, lc, tt := setupLiveInboxApp(t, client, 1440, 900)
	lc.Refresh()

	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)

	waitInboxUntil(t, tt, "real service release.status v1 -> v2", func() bool {
		return tt.HasText("可用更新 v2") && tt.HasText("发起升级请求")
	})

	// Request update -> approval created + notification created.
	if err := tt.Click("发起升级请求"); err != nil {
		t.Fatalf("click request update: %v", err)
	}
	waitInboxUntil(t, tt, "real approval & notification created", func() bool {
		st.mu.Lock()
		ok := len(st.approvals) == 1 && st.approvals[0].State == "pending"
		st.mu.Unlock()
		return ok && st.unreadCount() >= 1
	})

	st.mu.Lock()
	apID := st.approvals[0].ID
	st.mu.Unlock()

	// Approve -> transitions to running then uncertain (because no receipt file exists yet).
	if err := tt.Click("批准 " + apID); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	waitInboxUntil(t, tt, "approval reaches uncertain awaiting receipt", func() bool {
		_, ok := tt.Find("重新核实回执 " + apID)
		return ok
	})

	// Simulate controlled updater writing state.json + signed receipt in temp relDir.
	if err := os.WriteFile(filepath.Join(relDir, "state.json"), []byte(`{"current":"v2","previous":"v1","next":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	recURL := "file:///" + filepath.ToSlash(filepath.Join(svcDir, "receipt.mjs"))
	recScript := fmt.Sprintf(`import { readFileSync } from "node:fs"; import { recordReceipt } from %q; const cfg = JSON.parse(readFileSync(%q, "utf8")).release; recordReceipt(cfg, %q, "success");`, recURL, cfgPath, apID)
	recCmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", recScript)
	if out, err := recCmd.CombinedOutput(); err != nil {
		t.Fatalf("recordReceipt failed: %v\n%s", err, string(out))
	}

	// Reconcile -> verifies receipt and updates UI to v2.
	if err := tt.Click("重新核实回执 " + apID); err != nil {
		t.Fatalf("click reconcile: %v", err)
	}
	waitInboxUntil(t, tt, "real service reconciled to v2", func() bool {
		return tt.HasText("已是最新 v2") && tt.HasText("已生效")
	})
}

func TestLiveInboxCapture(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_220"))
	if outPath == "" {
		t.Skip("MIO_CAPTURE_220 is not set")
	}

	tr := newFakeInboxTransport()
	prev := "0.3.18"
	next := "0.3.20"
	tr.release = &liveReleaseStatus{
		Current:  "0.3.19",
		Previous: &prev,
		Next:     &next,
	}
	reason := "已受理并写入交接请求，等待受控回执核对"
	orig := "0.3.19"
	proj := "roamblocks"
	tr.approvals = []liveServiceApproval{
		{
			ID:        "ap-rel-220",
			Revision:  2,
			CreatedAt: 1735689600000,
			UpdatedAt: 1735689660000,
			Kind:      "update",
			Target:    "0.3.20",
			Title:     "升级至 0.3.20",
			State:     "uncertain",
			Reason:    &reason,
			Original:  &orig,
		},
		{
			ID:           "ap-task-220",
			ProjectID:    &proj,
			Revision:     1,
			CreatedAt:    1735689540000,
			UpdatedAt:    1735689540000,
			Kind:         "task",
			Target:       "sig-220",
			Title:        "授权执行：补齐收件箱回执校验",
			State:        "pending",
			GrantVersion: 3,
		},
	}
	tr.notifications = []liveServiceNotification{
		{
			ID:        "n-220-1",
			Revision:  1,
			CreatedAt: 1735689660000,
			UpdatedAt: 1735689660000,
			Kind:      "approval",
			Target:    "ap-rel-220",
			Text:      "待核实版本回执：升级至 0.3.20",
			Read:      false,
		},
	}

	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)
	lc.Refresh()

	waitInboxUntil(t, tt, "capture view ready", func() bool {
		_, ok := tt.Find("重新核实回执 ap-rel-220")
		return tt.HasText("可用更新 0.3.20") && ok && tt.HasText("授权执行：补齐收件箱回执校验")
	})

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(outPath)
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
