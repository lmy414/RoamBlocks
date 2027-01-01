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
	projects      []liveProject
	nextRev       int64
	eventCh       chan json.RawMessage
	listProjects  []string
	taskReads     []inboxTaskRead
	taskDenied    bool
	holdInbox     *inboxRPCHold
}

type inboxTaskRead struct{ projectID, taskID string }

type inboxRPCHold struct {
	started chan struct{}
	release chan struct{}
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

func (f *fakeInboxTransport) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	if method == "notification.inbox" {
		f.mu.Lock()
		hold := f.holdInbox
		f.holdInbox = nil
		f.mu.Unlock()
		if hold != nil {
			close(hold.started)
			select {
			case <-hold.release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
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
		f.listProjects = append(f.listProjects, projectID)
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
	case "task.get":
		id, _ := p["id"].(string)
		f.taskReads = append(f.taskReads, inboxTaskRead{projectID, id})
		if projectID != "proj-alpha" || id != "task-99" {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "没有该任务"}
		}
		if f.taskDenied {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "无权查看该任务"}
		}
		return encode(map[string]any{
			"id":            id,
			"projectId":     projectID,
			"revision":      1,
			"createdAt":     1735689500000,
			"updatedAt":     1735689500000,
			"title":         "修复登录竞态",
			"text":          "定位并修复登录竞态条件",
			"criteria":      "回归测试通过",
			"originId":      "main",
			"sessionId":     "exec-99",
			"state":         "reviewReady",
			"round":         1,
			"paused":        false,
			"write":         true,
			"reason":        nil,
			"source":        nil,
			"deliveryState": "none",
		})
	case "project.list":
		return encode(map[string]any{"items": f.projects, "next": nil})
	case "task.steps", "task.progress", "delivery.list":
		return encode(map[string]any{"items": []any{}, "next": nil})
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

type inboxTester struct {
	*ui.Tester
	posted <-chan struct{}
}

func setupLiveInboxApp(t *testing.T, tr liveTransport, width, height float32) (*App, *liveClient, *inboxTester) {
	return setupInboxAppWithReleasePage(t, tr, width, height, nil)
}

func setupInboxAppWithReleasePage(t *testing.T, tr liveTransport, width, height float32, draw func(*App)) (*App, *liveClient, *inboxTester) {
	t.Helper()
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	a.routes.desktopReleasePage = draw
	lc := attachLiveClient(a, tr, t.TempDir())
	a.GoTo(p14Page)
	posted := make(chan struct{}, 1)
	tt := ui.NewTester(func() {
		post := ui.Current().Post
		lc.SetPostMain(func(fn func()) {
			post(fn) // 后台只入队，由测试线程在 Frame 中消费。
			select {
			case posted <- struct{}{}:
			default:
			}
		})
		a.View()
	}, width, height)
	tt.SetReduceMotion(true)
	t.Cleanup(func() {
		_ = lc.Close() // 先取消网络，不把迟到回调切换为后台直接执行。
		tt.Close()
	})
	return a, lc, &inboxTester{tt, posted}
}

func waitInboxUntil(t *testing.T, tt *inboxTester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		tt.Frame()
		if cond() {
			return
		}
		select {
		case <-tt.posted:
		case <-deadline.C:
			t.Fatalf("timed out waiting for %s; texts=%v", desc, tt.Texts())
		}
	}
}

func inboxClick(t *testing.T, tt *inboxTester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v; texts=%v", label, err, tt.Texts())
	}
}

func TestLiveInboxRegisteredDesktopReleaseOwnsSettingsBody(t *testing.T) {
	desktopRegistryMu.Lock()
	previous := desktopRegistry.desktopReleasePage
	desktopRegistry.desktopReleasePage = nil
	desktopRegistryMu.Unlock()
	t.Cleanup(func() {
		desktopRegistryMu.Lock()
		desktopRegistry.desktopReleasePage = previous
		desktopRegistryMu.Unlock()
	})
	registerDesktopReleasePage(func(*App) { ui.Text("桌面安装更新测试页") })
	tr := newFakeInboxTransport()
	draw := NewApp().routes.desktopReleasePage
	a, lc, tt := setupInboxAppWithReleasePage(t, tr, 1440, 900, draw)
	t.Cleanup(liveInboxStateFor(a, lc).Close)
	a.GoTo(prefsPage)
	tt.Frame()
	if _, ok := tt.Find("版本更新"); ok {
		t.Fatal("live rail duplicates the settings entry for desktop updates")
	}
	inboxClick(t, tt, "版本与更新")
	if a.Page() != p14Page {
		t.Fatalf("settings update entry opened page %d, want 14", a.Page())
	}
	if a.HasPanel() || !shellIsSettingsPage(a, p14Page) || !tt.HasText("桌面安装更新测试页") || tt.HasText("受控版本与回执状态") {
		t.Fatalf("installation updater must own page 14 without approvals; texts=%v", tt.Texts())
	}
	inboxClick(t, tt, "通知")
	inboxClick(t, tt, "审批队列")
	waitInboxUntil(t, tt, "standalone approvals still available", func() bool { return tt.HasText("暂无待批事项") })
	inboxClick(t, tt, "关闭审批")
	if !tt.HasText("桌面安装更新测试页") || tt.HasText("待批事项") {
		t.Fatalf("closing approvals must return to the unchanged page; texts=%v", tt.Texts())
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for _, call := range tr.calls {
		if strings.HasPrefix(call, "release.") {
			t.Fatalf("desktop update hook requested a service release method: %v", tr.calls)
		}
	}
}

func TestLiveInboxNoDemoFallbackOnServiceError(t *testing.T) {
	tr := newFakeInboxTransport()
	tr.releaseErr = &miosvc.Error{Code: "UNAVAILABLE", Message: "未配置版本适配器"}
	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	st := liveInboxStateFor(a, lc)
	t.Cleanup(st.Close)

	waitInboxUntil(t, tt, "unconfigured adapter does not show a service release entry", func() bool {
		return tt.HasText("此版本尚未接入桌面安装更新。")
	})

	// Must never show Demo versions or Demo approvals in Live mode.
	for _, forbidden := range []string{"v0.3.16", "v0.3.17", "hot-update-14", "dependency-xterm", "升级并热更新", "发起升级请求", "重新读取版本状态", "待批事项"} {
		if tt.HasText(forbidden) {
			t.Fatalf("demo text %q leaked into live mode page 14", forbidden)
		}
	}
}

func TestLiveInboxServiceErrorUsesReadableCopy(t *testing.T) {
	tr := newFakeInboxTransport()
	id := "29df8ab4-76a6-4693-b2c1-4d662c87e815"
	tr.releaseErr = &miosvc.Error{Code: "FORBIDDEN", Message: "release.status " + id}
	a, lc, tt := setupLiveInboxApp(t, tr, 1440, 900)
	t.Cleanup(liveInboxStateFor(a, lc).Close)
	waitInboxUntil(t, tt, "version page renders readable permission error", func() bool {
		return tt.HasText("无法读取版本状态") && tt.HasText("你没有权限执行此操作。")
	})
	assertInboxDisplay(t, tt, "FORBIDDEN", "release.status", id)
}

func TestLiveInboxNotificationCenterAndLocate(t *testing.T) {
	tr := newFakeInboxTransport()
	proj := "proj-alpha"
	unnamed := "241f3808-35ac-4877-b75d-d3be2cd20ec2"
	tr.projects = []liveProject{
		{ID: proj, Name: "登录维护", BotName: "开发助手", State: "active"},
		{ID: "proj-other", BotName: "文档助手", State: "active"},
	}
	tr.notifications = []liveServiceNotification{
		{
			ID:       "n-global",
			Revision: 1,
			Kind:     "notice",
			Target:   "global-notice",
			Text:     "全局通知样例",
			Read:     true,
		},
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
		{
			ID: "n-unknown", ProjectID: &unnamed, Revision: 1, Kind: "task", Target: "c86fcb35-0d18-43a6-8790-47d1d71afdc3",
			Text: "整理记录 c86fcb35-0d18-43a6-8790-47d1d71afdc3 · reviewReady", Read: true,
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
		return tt.HasText("全部通知") && tt.HasText("登录维护") && tt.HasExactText("项目") &&
			tt.HasText("已回报，待审查") && tt.HasText("待审批：授权修复登录竞态")
	})

	assertInboxDisplay(t, tt, "notification.inbox", "notification.list", "proj-alpha", "n-ap-1", "ap-task-1", "task-99", unnamed, "c86fcb35-0d18-43a6-8790-47d1d71afdc3")

	// Mark single notification read.
	if err := tt.Click("标为已读：待审批：授权修复登录竞态"); err != nil {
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

	// Locate the original approval without navigating away from chat.
	inboxClick(t, tt, "定位来源：待审批：授权修复登录竞态")
	waitInboxUntil(t, tt, "focused task approval in the standalone queue", func() bool {
		return a.Page() == 1 && st.focusApprovalID.Peek() == "ap-task-1" && tt.HasText("审批队列") && tt.HasText("授权修复登录竞态")
	})
	assertInboxDisplay(t, tt, "proj-alpha", "ap-task-1", "sig-1", "授权版本")

	inboxClick(t, tt, "批准 授权修复登录竞态")
	waitInboxUntil(t, tt, "decision accepted", func() bool { return tt.HasText("已批准：授权修复登录竞态") })
	inboxClick(t, tt, "关闭审批")

	// Deliberately browse another project: task.get must use the notification's project.
	lc.OpenSession("proj-other", "main")
	navigateTask := func() {
		t.Helper()
		tt.Frame()
		if err := tt.Click("通知"); err != nil {
			t.Fatalf("re-open notification center: %v", err)
		}
		if err := tt.Click("定位来源：任务等待验收：修复登录竞态"); err != nil {
			t.Fatalf("click locate n-task-1: %v", err)
		}
	}
	assertTaskRead := func(count int) {
		t.Helper()
		tr.mu.Lock()
		defer tr.mu.Unlock()
		if len(tr.taskReads) != count || tr.taskReads[count-1] != (inboxTaskRead{"proj-alpha", "task-99"}) {
			t.Fatalf("want %d reads of proj-alpha/task-99, got %+v", count, tr.taskReads)
		}
	}
	waitTaskDetail := func() {
		t.Helper()
		waitInboxUntil(t, tt, "page 11 opened proj-alpha/task-99", func() bool {
			snap := liveTasksFor(a).Snapshot()
			return a.Page() == 11 && !snap.LoadingDetail && snap.Error == "" &&
				snap.ActiveTask != nil && snap.ActiveTask.ID == "task-99" && snap.ActiveTask.ProjectID == "proj-alpha" &&
				tt.HasText("修复登录竞态") && !tt.HasText("无权查看该任务")
		})
	}
	navigateTask()
	waitTaskDetail()
	assertTaskRead(1)

	// Reopening the same notification after revocation must not show the old detail or assignment form.
	tr.mu.Lock()
	tr.taskDenied = true
	tr.mu.Unlock()
	navigateTask()
	waitInboxUntil(t, tt, "page 11 shows the forbidden error", func() bool {
		return a.Page() == 11 && tt.HasText("FORBIDDEN") && tt.HasText("无权查看该任务")
	})
	assertTaskRead(2)
	if snap := liveTasksFor(a).Snapshot(); snap.ActiveTask != nil ||
		tt.HasText("修复登录竞态") || tt.HasText("明确交办到项目") {
		t.Fatalf("denied read must not keep task details or fall back to assignment; texts=%v", tt.Texts())
	}
	tr.mu.Lock()
	tr.taskDenied = false
	tr.mu.Unlock()
	navigateTask()
	waitTaskDetail()
	assertTaskRead(3)
	inboxClick(t, tt, "审批队列")
	waitInboxUntil(t, tt, "project approvals open from task detail", func() bool {
		return a.Page() == 11 && tt.HasText("授权修复登录竞态") && tt.HasText("关闭审批")
	})
	inboxClick(t, tt, "关闭审批")

	// Hold a global refresh in flight. The project read must finish before it is released.
	waitInboxUntil(t, tt, "previous global inbox refresh complete", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.notifLoaded && !st.notifLoading
	})
	hold := &inboxRPCHold{started: make(chan struct{}), release: make(chan struct{})}
	defer close(hold.release)
	tr.mu.Lock()
	tr.holdInbox = hold
	tr.mu.Unlock()
	st.refreshNotifications(lc)
	select {
	case <-hold.started:
	case <-time.After(3 * time.Second):
		t.Fatal("global inbox refresh did not reach transport")
	}
	lc.OpenSession("proj-alpha", "main")
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("open notification center for project scope: %v", err)
	}
	if err := tt.Click("切换通知范围：当前项目"); err != nil {
		t.Fatalf("click switch to project scope: %v", err)
	}
	waitInboxUntil(t, tt, "project notification.list call and rendered proj-alpha records", func() bool {
		tr.mu.Lock()
		listed := len(tr.listProjects) == 1 && tr.listProjects[0] == "proj-alpha"
		tr.mu.Unlock()
		return listed && tt.HasText("当前项目 · 登录维护") &&
			tt.HasText("待审批：授权修复登录竞态") && !tt.HasText("全局通知样例")
	})

	lc.OpenSession("proj-other", "main")
	waitInboxUntil(t, tt, "project notification.list reloaded for proj-other", func() bool {
		tr.mu.Lock()
		listed := len(tr.listProjects) == 2 && tr.listProjects[1] == "proj-other"
		tr.mu.Unlock()
		return listed && tt.HasText("当前项目 · 文档助手") &&
			tt.HasText(notificationEmptyTitle) && !tt.HasText("待审批：授权修复登录竞态")
	})
	if err := tt.Click("关闭通知"); err != nil {
		t.Fatalf("close notification center: %v", err)
	}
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
		_, ok := tt.Find("查看此审批")
		return ok && tt.HasText("待审批")
	})
	if tr.release.Current != "v1.0.0" {
		t.Fatalf("request alone must not change current version, got %s", tr.release.Current)
	}

	// 2. Approve -> transitions to running (accepted for execution, still NOT effective).
	tr.mu.Lock()
	apID := tr.approvals[0].ID
	tr.mu.Unlock()
	inboxClick(t, tt, "查看此审批")
	if err := tt.Click("批准 升级至 v1.1.0"); err != nil {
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
		_, ok := tt.Find("重新核实回执 升级至 v1.1.0")
		return ok
	})

	// 4. Reconcile and close the standalone queue to check the version page.
	if err := tt.Click("重新核实回执 升级至 v1.1.0"); err != nil {
		t.Fatalf("click reconcile: %v", err)
	}
	waitInboxUntil(t, tt, "reconciled to v1.1.0", func() bool {
		return tt.HasText("回执核实生效：当前版本已切换至 v1.1.0")
	})

	inboxClick(t, tt, "关闭审批")
	waitInboxUntil(t, tt, "verified version appears after release.status refresh", func() bool {
		return tt.HasText("已是最新 v1.1.0")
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
		_, ok := tt.Find("查看此审批")
		return ok && tt.HasText("回退至 v1.0.0 · 待审批")
	})
	inboxClick(t, tt, "查看此审批")
	if err := tt.Click("拒绝 回退至 v1.0.0"); err != nil {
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

	inboxClick(t, tt, "通知")
	inboxClick(t, tt, "审批队列")
	waitInboxUntil(t, tt, "narrow approvals dialog", func() bool {
		_, ok := tt.Find("批准 窄窗待批事项")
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
	inboxClick(t, tt, "查看此审批")
	if err := tt.Click("批准 升级至 v2"); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	waitInboxUntil(t, tt, "approval reaches uncertain awaiting receipt", func() bool {
		_, ok := tt.Find("重新核实回执 升级至 v2")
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
	if err := tt.Click("重新核实回执 升级至 v2"); err != nil {
		t.Fatalf("click reconcile: %v", err)
	}
	waitInboxUntil(t, tt, "real service reconciled to v2", func() bool {
		return tt.HasText("回执核实生效：当前版本已切换至 v2")
	})
}

func assertInboxDisplay(t *testing.T, tt *inboxTester, forbidden ...string) {
	t.Helper()
	for _, text := range forbidden {
		if tt.HasText(text) {
			t.Fatalf("technical text %q visible in %v", text, tt.Texts())
		}
		for _, node := range tt.AccessAll() {
			if strings.Contains(node.Name, text) {
				t.Fatalf("technical text %q exposed in accessible name %q", text, node.Name)
			}
		}
	}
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
	proj := "8b70d721-01ea-4f4b-be6e-d762dd3e8759"
	tr.projects = []liveProject{{ID: proj, Name: "示例项目", BotName: "维护助手", State: "active"}}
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
			Title:        "授权执行：整理归档说明",
			State:        "pending",
			GrantVersion: 3,
		},
	}
	tr.notifications = []liveServiceNotification{
		{
			ID: "n-task-capture", ProjectID: &proj, Revision: 1, CreatedAt: 1735689540000,
			Kind: "approval", Target: "ap-task-220", Text: "待审批：整理归档说明",
		},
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
		return tt.HasText("可用更新 0.3.20") && tt.HasText("重新核实回执")
	})

	save := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(f, tt.Image())
		if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
			t.Fatalf("write capture: encode=%v close=%v", encodeErr, closeErr)
		}
	}
	assertInboxDisplay(t, tt, "release.status", "ap-rel-220")
	save(outPath)
	a.GoTo(1)
	tt.Frame()
	inboxClick(t, tt, "通知")
	waitInboxUntil(t, tt, "actual notification dialog with project name", func() bool {
		return tt.HasText("全部通知") && tt.HasText("示例项目") && tt.HasText("待审批：整理归档说明")
	})
	assertInboxDisplay(t, tt, proj, "notification.inbox", "n-task-capture", "ap-task-220")
	base := strings.TrimSuffix(outPath, filepath.Ext(outPath))
	save(base + "-notifications.png")
	inboxClick(t, tt, "定位来源：待审批：整理归档说明")
	waitInboxUntil(t, tt, "actual standalone approval queue", func() bool {
		return tt.HasText("关闭审批") && tt.HasText("授权执行：整理归档说明") && tt.HasText("示例项目")
	})
	assertInboxDisplay(t, tt, proj, "ap-task-220", "sig-220", "授权版本")
	save(base + "-approvals.png")
}
