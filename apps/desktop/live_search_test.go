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
	return json.RawMessage(`{"version":"v1","methods":{"message.list":{"params":{"properties":{"newest":{},"anchorId":{}}}}}}`), nil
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
		if p["anchorId"] == "msg_1" && p["sessionId"] == "sess_1" && p["newest"] == true && projID == "proj_1" {
			return encode(map[string]any{"items": []liveMessage{{ID: "msg_1", ProjectID: strPtr(projID), SessionID: "sess_1", Role: "owner",
				Text: "目标消息正文", State: "completed", Revision: 1, CreatedAt: 100}}, "next": nil})
		}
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
	case "project.list":
		return encode(map[string]any{
			"items": []map[string]any{
				{"id": "proj_1", "name": "项目一", "botName": "Bot1", "state": "active", "permissions": []string{"workspace.files.read"}},
			},
			"next": nil,
		})
	case "project.get":
		return encode(map[string]any{
			"id": projID, "name": "项目一", "botName": "Bot1", "state": "active", "permissions": []string{"workspace.files.read", "workspace.files.write"},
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
		return encode([]map[string]any{{"name": "target.go", "kind": "file", "size": 128, "version": strings.Repeat("a", 64)}})
	case "workspace.files.read":
		if projID != "proj_1" || p["rootId"] != "root_1" || p["path"] != "src/target.go" {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "不是目标文件的授权根"}
		}
		return encode(map[string]any{"text": "package main\n// located target file\n", "version": strings.Repeat("a", 64), "size": 36})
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

	subscriberCount := func() int {
		lc.mu.Lock()
		defer lc.mu.Unlock()
		return len(lc.subscribers)
	}
	baseline := subscriberCount()
	// 打开侧栏搜索入口 -> 原位打开实时命令面板，绝不显示 Demo 固定数据。
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click sidebar 搜索: %v", err)
	}
	tt.Frame()
	if !a.palette.Peek() {
		t.Fatal("expected palette to open in live mode")
	}
	texts := strings.Join(tt.Texts(), "\n")
	for _, forbidden := range []string{"侧栏与看板去杂乱", "v0.3.17 可用", "RoamBlocks 工程 Bot", "服务端会话"} {
		if strings.Contains(texts, forbidden) {
			t.Fatalf("live palette leaked demo string %q", forbidden)
		}
	}
	if !strings.Contains(texts, "Mio 主聊") || !strings.Contains(texts, "刷新工作台") {
		t.Fatalf("expected live quick entries in palette, got %q", texts)
	}

	// Esc 关闭后注销面板的事件订阅，只保留右栏自身的订阅，不泄漏订阅者。
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if a.palette.Peek() {
		t.Fatal("expected Esc to close live palette")
	}
	if n := subscriberCount(); n != baseline {
		t.Fatalf("search leaked subscriptions: before=%d, after=%d", baseline, n)
	}

	// 直接导航第 8 页也进入实时搜索页。
	a.GoTo(8)
	tt.Frame()
	if a.Page() != 8 {
		t.Fatalf("expected page 8, got %d", a.Page())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "工作台") {
		t.Fatalf("expected live page 8 content, got %q", tt.Texts())
	}
}

func TestLiveSearchOpensRegisteredSettingsAndInboxLayers(t *testing.T) {
	a := NewApp()
	lc := attachLiveClient(a, newSearchTestTransport(), t.TempDir())
	tt := newLiveTester(a, lc, 1440, 900)
	defer func() { _ = lc.Close(); tt.Close() }()

	a.openPalette()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	titleText := strings.Join(tt.Texts(), "\n")
	for _, obsolete := range []string{"项目管理", "节点与监听", "服务端历史", "第 14 页", "RPC"} {
		if strings.Contains(titleText, obsolete) {
			t.Fatalf("空搜索仍显示旧文案 %q", obsolete)
		}
	}
	if liveSearchPageAvailable(a, 16) != tt.HasText("节点与渠道") {
		t.Fatal("节点与渠道的搜索入口与实时页面注册不一致")
	}
	for _, label := range []string{"Bot 与项目", "版本与更新", "外观与快捷键", "审批队列", "通知"} {
		if !tt.HasText(label) {
			t.Fatalf("缺少实际导航 %q", label)
		}
	}
	if err := tt.Click("版本与更新"); err != nil {
		t.Fatal(err)
	}
	if a.page.Peek() != p14Page || notificationCenterFor(a).IsOpen() {
		t.Fatal("版本与更新未打开独立的设置页面")
	}
	a.GoTo(1)
	a.openPalette()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("审批队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	inbox := liveInboxStateFor(a, lc)
	if a.page.Peek() != 1 || !notificationCenterFor(a).IsOpen() || !inbox.showApprovals.Peek() {
		t.Fatal("审批命令没有在原页打开审批队列")
	}
	notificationCenterFor(a).Close()
	a.openPalette()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	var notificationCommand liveSearchRow
	for _, row := range liveQuickRows(a, lc) {
		if row.key == "quick:notifications" {
			notificationCommand = row
		}
	}
	liveExecuteRow(a, lc, notificationCommand)
	tt.Frame()
	if a.page.Peek() != 1 || !notificationCenterFor(a).IsOpen() || inbox.showApprovals.Peek() {
		t.Fatal("通知命令错误打开审批或设置页面")
	}
	notificationCenterFor(a).Close()
	if !liveLocateHit(a, lc, liveSearchHit{Kind: "approval", ID: "approval-fixture", ProjectID: strPtr("project-fixture")}) ||
		!inbox.showApprovals.Peek() || inbox.focusApprovalID.Peek() != "approval-fixture" || a.page.Peek() != 1 {
		t.Fatal("审批命中未按编号打开已有浮层")
	}
	inbox.setNotifFilter("unread")
	inbox.setNotifScope(lc, "project")
	if !liveLocateHit(a, lc, liveSearchHit{Kind: "notification", ID: "notification-fixture"}) ||
		inbox.showApprovals.Peek() || !notificationCenterFor(a).IsOpen() || a.page.Peek() != 1 {
		t.Fatal("通知命中未切回通知浮层")
	}
	inbox.mu.Lock()
	unfiltered := inbox.notifScope == "" && inbox.notifFilter == "all"
	inbox.mu.Unlock()
	if !unfiltered {
		t.Fatal("全局通知命中仍受旧筛选限制")
	}

	notificationCenterFor(a).Close()
	if err := shortcutStoreFor(a).SetBinding(shortcutActionOpenPalette, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	if a.palette.Peek() {
		t.Fatal("修改绑定后旧 Ctrl+K 仍打开搜索")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !a.palette.Peek() || !tt.Focused(p08SearchLabel) {
		t.Fatal("自定义绑定没有打开并聚焦实时搜索")
	}
}

func TestLiveSearchRejectsOldProjectSelectionAndHidesInternalTitles(t *testing.T) {
	const internalID = "73716079-0e55-47e0-b6c4-3aa25bd9d179"
	if got := liveSearchSessionTitle(liveSession{ID: internalID, Title: internalID, Role: "planner"}); got != "未命名会话" {
		t.Fatalf("会话名称暴露内部编号：%q", got)
	}
	if got := liveSearchHitTitle(liveSearchHit{ID: internalID, Kind: "message"}); got != "无正文的消息" {
		t.Fatalf("无正文消息提示不正确：%q", got)
	}
	if got := liveSearchHitTitle(liveSearchHit{Kind: "model", Label: "planner"}); got != "项目统筹" {
		t.Fatalf("模型角色未使用产品文案：%q", got)
	}

	a := NewApp()
	lc := attachLiveClient(a, newSearchTestTransport(), t.TempDir())
	defer lc.Close()
	drain := setupLiveTestPost(lc)
	lc.OpenSession("project-a", "main-a")
	project := liveSearchProjectNow(lc)
	st := livePaletteStateFor(a)
	st.query.Set("命中")
	st.lastProjectID, st.lastProjectGen = project.id, project.gen
	st.hits = []liveSearchHit{
		{ID: internalID, Kind: "session", ProjectID: strPtr("project-b"), Label: internalID},
		{ID: "node-id", Kind: "node", Label: "未接入节点"},
	}
	st.files = []liveFileHit{{RootID: "root-a", Path: "命中.md"}}
	delete(a.routes.livePages, 16)
	rows, _, _, _, _ := liveBuildSearchRows(a, lc, st)
	if len(rows) != 2 || rows[0].label != "未命名会话" || !strings.Contains(rows[0].key, internalID) {
		t.Fatalf("不应显示占位页或 UUID 标题，也不能丢失内部 ID：%+v", rows)
	}
	a.palette.Set(true)
	lc.OpenSession("project-b", "main-b")
	liveExecuteRow(a, lc, rows[0])
	if !a.palette.Peek() || lc.SessionID() != "main-b" || st.notice.Peek() != "项目已切换，请重新选择。" {
		t.Fatal("切换项目后仍可用旧结果跳会话，或没有重新选择提示")
	}
	lc.OpenSession("project-a", "other-a")
	liveExecuteRow(a, lc, rows[1])
	if lc.ActivePanelTab() == PaneFiles || !a.palette.Peek() {
		t.Fatal("离开并返回原项目后仍可用旧文件结果打开文件")
	}
	drain()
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

	lc.Refresh()
	liveSearchWaitUntil(t, "chat contract loaded", func() bool { tt.Frame(); return lc.HasMethod("message.list") })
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
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "没有匹配的结果")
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
		loc := liveChatLocationFor(a).Peek()
		return ok && found && row.Y >= 52 && row.Y+row.H < composer.Y && loc.ID == "msg_1" && loc.Window != nil
	})
	if lc.SessionID() != "sess_1" || lc.ProjectID() != "proj_1" || a.Page() != 1 {
		t.Fatalf("expected session sess_1 on page 1, got proj=%q sess=%q page=%d", lc.ProjectID(), lc.SessionID(), a.Page())
	}

	liveSearchWaitUntil(t, "普通会话分页与锚点窗口独立", func() bool {
		tt.Frame()
		snap := lc.Snapshot()
		return snap.HasMoreMessages && len(snap.Messages) == 25 && snap.Messages[len(snap.Messages)-1].ID != "msg_1"
	})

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

	// Opening the same hit again must not discard an active edit candidate.
	files := liveFilesStateFor(a, lc)
	files.updateCandidateText("尚未保存的候选内容")
	tt.Frame()
	a.openPalette()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Type("target")
	liveSearchWaitUntil(t, "可再次点选文件", func() bool {
		tt.Frame()
		return st.itemEls["file:root_1:src/target.go"].Valid()
	})
	if err := tt.Click("src/target.go"); err != nil {
		t.Fatal(err)
	}
	if files.candidateText != "尚未保存的候选内容" || files.editText.Peek() != files.candidateText || !strings.Contains(files.statusMsg, "先保存或放弃") {
		t.Fatal("搜索跳转覆盖了文件编辑候选，或未说明阻止原因")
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

func startLiveSearchNode(t *testing.T) (liveTransport, func(string, string, any, any), string) {
	t.Helper()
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
	cfg := filepath.Join(t.TempDir(), "fixture.json")
	config, err := json.Marshal(map[string]any{"trustedRoots": []string{projRoot}, "workspace": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, config, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, "node", cliPath, dataDir, cfg)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start services/mio: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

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
		case "project.create", "session.topic", "project.update", "message.send", "task.assign":
			key = miosvc.NewKey()
		}
		if err := client.Call(ctx, method, project, params, key, out); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
	}
	return client, rpc, projRoot
}

func TestLiveSearchRealNodeIntegration(t *testing.T) {
	client, rpc, projRoot := startLiveSearchNode(t)
	var proj liveFileProject
	rpc("project.create", "", map[string]any{
		"name": "合成检索项目", "botName": "合成检索工程", "roots": []string{projRoot},
		"permissions": []string{"workspace.files.read", "execute"},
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
	const messageText = "合成检索目标消息"
	var message liveMessage
	rpc("message.send", proj.ID, map[string]any{"sessionId": mainID, "text": messageText}, &message)
	const taskTitle = "合成检索任务详情"
	var task liveTask
	rpc("task.assign", proj.ID, map[string]any{"title": taskTitle, "text": "核对搜索跳转", "criteria": "显示对应详情", "write": false, "originId": mainID}, &task)

	a := NewApp()
	lc := attachLiveClient(a, client, t.TempDir())
	tt := newLiveTester(a, lc, 1440, 900)
	defer func() { _ = lc.Close(); tt.Close() }()
	lc.OpenSession(proj.ID, mainID)
	lc.Refresh()
	st := liveHistoryStateFor(a)
	liveSearchWaitUntil(t, "当前项目历史不含私人专题", func() bool {
		tt.Frame()
		return len(st.sessions) > 0 && st.sessions[0].Role == "main" && st.sessScopeIdx == len(st.sessScopes)
	})
	if err := tt.Click(liveHistoryScopeAll); err != nil {
		t.Fatal(err)
	}
	liveSearchWaitUntil(t, "全部范围首批列出私人专题", func() bool {
		tt.Frame()
		return len(st.sessions) > 1 && st.sessions[1].Title == "合成检索私人专题" && st.sessScopeIdx == 1
	})
	if err := tt.Click("加载更多"); err != nil {
		t.Fatal(err)
	}
	liveSearchWaitUntil(t, "全部范围继续载入项目会话", func() bool {
		tt.Frame()
		return st.sessScopeIdx == 2 && len(st.sessions) > 2 && derefLiveStr(st.sessions[2].ProjectID) == proj.ID
	})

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
			st := livePaletteStateFor(a)
			for _, hit := range st.hits {
				if hit.Label == match && st.itemEls["hit:"+hit.Kind+":"+hit.ID].Valid() {
					return true
				}
			}
			return (st.searchErr == match || st.filesErr == match) && tt.HasText(match)
		})
	}
	typeQuery("私人专题", "合成检索私人专题")
	tt.KeyPress(0, ui.KeyEscape)
	typeQuery("目标消息", messageText)
	tt.KeyPress(0, ui.KeyEnter)
	liveSearchWaitUntil(t, "同一会话就地定位", func() bool {
		tt.Frame()
		loc := liveChatLocationFor(a).Peek()
		return loc.ID == message.ID && !loc.Loading && loc.Window == nil && lc.SessionID() == mainID
	})
	typeQuery("任务详情", taskTitle)
	palette := livePaletteStateFor(a)
	liveSearchWaitUntil(t, "任务命中行（而非同名执行会话）", func() bool {
		tt.Frame()
		return palette.itemEls["hit:task:"+task.ID].Valid() && !palette.loading && !palette.filesLoading
	})
	rows, _, _, _, _ := liveBuildSearchRows(a, lc, palette)
	for i, row := range rows {
		if row.key == "hit:task:"+task.ID {
			palette.sel.Set(0)
			for j := 0; j < i; j++ {
				tt.KeyPress(0, ui.KeyDown)
			}
			break
		}
	}
	tt.KeyPress(0, ui.KeyEnter)
	liveSearchWaitUntil(t, "真实服务任务详情", func() bool {
		tt.Frame()
		snap := liveTasksFor(a).Snapshot()
		return a.Page() == 11 && snap.ActiveTask != nil && snap.ActiveTask.ID == task.ID && tt.HasText(taskTitle)
	})
	a.GoTo(1)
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
	// 如果事件先到，旧行已消失。否则点击旧行必须重新核验。
	_ = tt.Click("README_SYNTH.md")
	liveSearchWaitUntil(t, "撤权后旧结果无法打开文件", func() bool {
		tt.Frame()
		return files.permLoaded && files.blocked == filesNoAccess && files.baseText == "" && files.selectedPath == ""
	})
	if a.palette.Peek() {
		tt.KeyPress(0, ui.KeyEscape)
	}
	typeQuery("README_SYNTH", "没有访问权限。")
	if tt.HasText("README_SYNTH.md") {
		t.Fatal("撤权后搜索仍显示文件结果")
	}
}

func TestLiveSearchCapture231(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_231"))
	if outPath == "" {
		t.Skip("MIO_CAPTURE_231 not set")
	}

	client, rpc, _ := startLiveSearchNode(t)
	rpc("session.topic", "", map[string]any{"title": "每周整理"}, nil)
	rpc("session.topic", "", map[string]any{"title": "读书笔记"}, nil)
	var proj liveFileProject
	rpc("project.create", "", map[string]any{"name": "示例项目", "botName": "资料整理", "permissions": []string{}}, &proj)

	a := NewApp()
	lc := attachLiveClient(a, client, t.TempDir())
	tt := newLiveTester(a, lc, 1440, 900)
	defer func() { _ = lc.Close(); tt.Close() }()
	lc.Refresh()
	liveSearchWaitUntil(t, "等候合成会话和命令契约", func() bool {
		tt.Frame()
		snap := lc.Snapshot()
		return snap.Status.Connected && snap.Status.ContractLoaded && len(snap.Sessions) >= 3 && tt.HasText("资料整理")
	})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.Focused(p08SearchLabel) || livePaletteStateFor(a).query.Peek() != "" || !tt.HasText("审批队列") || !tt.HasText("版本与更新") || !tt.HasText("读书笔记") {
		t.Fatalf("空搜索未加载真实快捷入口或合成会话：%q", tt.Texts())
	}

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
