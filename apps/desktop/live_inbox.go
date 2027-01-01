package main

// #220 · 实时通知、审批队列和服务版本回执。
//
// 连接本机 services/mio 的 notification.*、approval.* 与 release.* 接口，
// 审批由通知右侧浮层承载，版本与更新保留在设置中。
// 区分请求受理（pending/running）与实际生效（approved/failed/uncertain），
// 绝不混入演示数据或触碰正式安装。

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func init() {
	registerLivePage(p14Page, liveInboxDraw)
}

type liveServiceNotification struct {
	ID        string  `json:"id"`
	ProjectID *string `json:"projectId"`
	Revision  int64   `json:"revision"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
	Kind      string  `json:"kind"`
	Target    string  `json:"target"`
	Text      string  `json:"text"`
	Read      bool    `json:"read"`
}

type liveServiceApproval struct {
	ID           string  `json:"id"`
	ProjectID    *string `json:"projectId"`
	Revision     int64   `json:"revision"`
	CreatedAt    int64   `json:"createdAt"`
	UpdatedAt    int64   `json:"updatedAt"`
	Kind         string  `json:"kind"`
	Target       string  `json:"target"`
	Title        string  `json:"title"`
	State        string  `json:"state"`
	Reason       *string `json:"reason"`
	ExpiresAt    int64   `json:"expiresAt"`
	Original     *string `json:"original"`
	GrantVersion int64   `json:"grantVersion"`
}

type liveReleaseStatus struct {
	Current  string  `json:"current"`
	Previous *string `json:"previous"`
	Next     *string `json:"next"`
}

type liveInboxState struct {
	mu    sync.Mutex
	app   *App
	lc    *liveClient
	unsub func()

	rev               *ui.Signal[uint64]
	confirm           map[string]*ui.Signal[bool]
	showApprovals     *ui.Signal[bool]
	focusApprovalID   *ui.Signal[string]
	revealApprovalSeq *ui.Signal[uint64]
	revealApprovalID  string
	revealedApproval  uint64

	notifications   []liveServiceNotification
	notifLoading    bool
	notifLoaded     bool
	notifGen        uint64
	notifProjectID  string // 空表示全局收件箱，否则是当前结果或在途请求所属项目
	notifError      string
	notifFilter     string // "", "unread", "read"
	notifScope      string // "", "project"
	readAllInFlight bool

	approvals       []liveServiceApproval
	approvalProject string
	approvalAgain   bool
	approvalLoading bool
	approvalLoaded  bool
	approvalError   string

	release             *liveReleaseStatus
	releaseLoading      bool
	releaseLoaded       bool
	releaseError        string
	releaseUnconfigured bool

	actionInFlight   bool
	actionForVersion bool
	actionError      string
	actionNotice     string

	lastLocatedKind    string
	lastLocatedTarget  string
	lastLocatedProject string
}

func liveInboxStateFor(a *App, lc *liveClient) *liveInboxState {
	if a == nil {
		return nil
	}
	st := a.Local("live.inbox", func() any {
		return &liveInboxState{
			app:               a,
			rev:               ui.NewSignal(uint64(0)),
			confirm:           map[string]*ui.Signal[bool]{},
			showApprovals:     ui.NewSignal(false),
			focusApprovalID:   ui.NewSignal(""),
			revealApprovalSeq: ui.NewSignal(uint64(0)),
		}
	}).(*liveInboxState)
	st.bindClient(lc)
	return st
}

func (st *liveInboxState) bindClient(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.lc == lc && st.unsub != nil {
		st.mu.Unlock()
		return
	}
	oldUnsub := st.unsub
	st.lc = lc
	st.unsub = nil
	st.mu.Unlock()

	if oldUnsub != nil {
		oldUnsub()
	}
	unsub := lc.SubscribeEvents(func(raw json.RawMessage) {
		st.handleEvent(lc, raw)
	})
	st.mu.Lock()
	if st.lc == lc {
		st.unsub = unsub
		unsub = nil
	}
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveInboxState) Close() {
	if st == nil {
		return
	}
	st.mu.Lock()
	unsub := st.unsub
	st.unsub = nil
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveInboxState) bump() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveInboxState) Watch() uint64 {
	if st == nil {
		return 0
	}
	if st.rev != nil {
		_ = st.rev.Get()
	}
	if st.focusApprovalID != nil {
		_ = st.focusApprovalID.Get()
	}
	if st.revealApprovalSeq != nil {
		_ = st.revealApprovalSeq.Get()
	}
	return 0
}

func (st *liveInboxState) confirmFor(version string) *ui.Signal[bool] {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.confirm == nil {
		st.confirm = map[string]*ui.Signal[bool]{}
	}
	sig, ok := st.confirm[version]
	if !ok {
		sig = ui.NewSignal(false)
		st.confirm[version] = sig
	}
	return sig
}

func (st *liveInboxState) focusApproval(approvalID string) {
	if st == nil {
		return
	}
	st.focusApprovalID.Set(approvalID)
	st.revealApprovalID = approvalID
	st.revealApprovalSeq.Set(st.revealApprovalSeq.Peek() + 1)
}

func (st *liveInboxState) revealPending(approvalID string) bool {
	if st == nil || st.revealApprovalSeq == nil || st.revealApprovalID == "" || st.revealApprovalID != approvalID {
		return false
	}
	seq := st.revealApprovalSeq.Peek()
	if seq == 0 || seq == st.revealedApproval {
		return false
	}
	st.revealedApproval = seq
	return true
}

func (st *liveInboxState) handleEvent(lc *liveClient, raw json.RawMessage) {
	var ev liveEventEnvelope
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	switch ev.Type {
	case "notification.created", "notification.changed":
		st.refreshNotifications(lc)
	case "approval.created", "approval.changed":
		st.refreshApprovals(lc)
		st.refreshRelease(lc)
	case "task.created", "task.changed", "project.changed":
		st.refreshNotifications(lc)
		st.refreshApprovals(lc)
	}
}

func (st *liveInboxState) ensureNotificationsLoaded(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	projectID := lc.ProjectID()
	st.mu.Lock()
	if st.notifScope != "project" {
		projectID = ""
	}
	need := st.notifProjectID != projectID || (!st.notifLoaded && !st.notifLoading)
	st.mu.Unlock()
	if need {
		st.refreshNotifications(lc)
	}
}

func (st *liveInboxState) ensureApprovalsLoaded(lc *liveClient) {
	st.mu.Lock()
	need := !st.approvalLoaded && !st.approvalLoading
	st.mu.Unlock()
	if need {
		st.refreshApprovals(lc)
	}
}

func openLiveApprovalQueue(a *App, projectID, approvalID string) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveInboxStateFor(a, lc)
	st.mu.Lock()
	st.approvalProject = projectID
	st.mu.Unlock()
	st.focusApproval(approvalID)
	st.showApprovals.Set(true)
	st.refreshApprovals(lc)
	notificationCenterFor(a).Open()
}

func (st *liveInboxState) refreshAll(lc *liveClient) {
	st.refreshNotifications(lc)
	st.refreshApprovals(lc)
	st.refreshRelease(lc)
}

func (st *liveInboxState) unreadCount() int {
	if st == nil {
		return 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for _, item := range st.notifications {
		if !item.Read {
			n++
		}
	}
	return n
}

func (st *liveInboxState) setNotifFilter(filter string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	st.notifFilter = filter
	st.mu.Unlock()
	st.bump()
}

func (st *liveInboxState) setNotifScope(lc *liveClient, scope string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.notifScope == scope {
		st.mu.Unlock()
		return
	}
	st.notifScope = scope
	st.mu.Unlock()
	st.refreshNotifications(lc)
	st.bump()
}

func (st *liveInboxState) refreshNotifications(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	callProj := lc.ProjectID()
	st.mu.Lock()
	if st.notifScope != "project" {
		callProj = ""
	}
	if st.notifProjectID != callProj {
		// 切换范围不等待旧请求，也不在新范围下展示旧记录。
		st.notifProjectID = callProj
		st.notifLoaded = false
		st.notifLoading = false
		st.notifications = nil
		st.notifError = ""
	}
	if st.notifLoading {
		st.mu.Unlock()
		return
	}
	st.notifGen++
	gen := st.notifGen
	st.notifLoading = true
	st.mu.Unlock()

	method := "notification.inbox"
	if callProj != "" {
		method = "notification.list"
	}

	var all []liveServiceNotification
	finish := func(err error) {
		st.mu.Lock()
		if st.notifGen != gen {
			st.mu.Unlock()
			return
		}
		st.notifLoading = false
		st.notifLoaded = true
		st.notifError = liveErrorText(err)
		if err == nil {
			st.notifications = all
		} else if code := miosvc.Code(err); code == "FORBIDDEN" || code == "UNAUTHENTICATED" || code == "NOT_FOUND" {
			st.notifications = nil
		}
		st.mu.Unlock()
		st.bump()
	}
	var fetchPage func(after *int64)
	fetchPage = func(after *int64) {
		params := map[string]any{"limit": 100}
		if after != nil {
			params["after"] = *after
		}
		lc.Call(method, callProj, params, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			if st.notifGen != gen {
				st.mu.Unlock()
				return
			}
			st.mu.Unlock()
			if err != nil {
				finish(err)
				return
			}
			var res struct {
				Items []liveServiceNotification `json:"items"`
				Next  *int64                    `json:"next"`
			}
			if err := json.Unmarshal(raw, &res); err != nil {
				finish(err)
				return
			}
			all = append(all, res.Items...)
			if res.Next != nil && len(res.Items) > 0 && len(all) < 500 {
				fetchPage(res.Next)
				return
			}
			sort.SliceStable(all, func(i, j int) bool {
				if all[i].Read != all[j].Read {
					return !all[i].Read
				}
				if all[i].UpdatedAt != all[j].UpdatedAt {
					return all[i].UpdatedAt > all[j].UpdatedAt
				}
				if all[i].CreatedAt != all[j].CreatedAt {
					return all[i].CreatedAt > all[j].CreatedAt
				}
				return all[i].ID < all[j].ID
			})
			finish(nil)
		})
	}
	fetchPage(nil)
}

func (st *liveInboxState) refreshApprovals(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.approvalLoading {
		st.approvalAgain = true
		st.mu.Unlock()
		return
	}
	st.approvalLoading = true
	projID := st.approvalProject
	st.mu.Unlock()

	var inboxItems []liveServiceApproval
	var globalItems []liveServiceApproval
	var projItems []liveServiceApproval
	var firstErr error
	pendingCalls := 2
	if projID != "" {
		pendingCalls = 3
	}

	finish := func() {
		pendingCalls--
		if pendingCalls > 0 {
			return
		}
		merged := map[string]liveServiceApproval{}
		addAll := func(items []liveServiceApproval) {
			for _, item := range items {
				if prev, ok := merged[item.ID]; !ok || item.Revision >= prev.Revision {
					merged[item.ID] = item
				}
			}
		}
		addAll(globalItems)
		addAll(projItems)
		addAll(inboxItems)

		list := make([]liveServiceApproval, 0, len(merged))
		for _, item := range merged {
			list = append(list, item)
		}
		sort.SliceStable(list, func(i, j int) bool {
			ai := liveApprovalPriority(list[i].State)
			aj := liveApprovalPriority(list[j].State)
			if ai != aj {
				return ai < aj
			}
			if list[i].UpdatedAt != list[j].UpdatedAt {
				return list[i].UpdatedAt > list[j].UpdatedAt
			}
			if list[i].CreatedAt != list[j].CreatedAt {
				return list[i].CreatedAt > list[j].CreatedAt
			}
			return list[i].ID < list[j].ID
		})

		st.mu.Lock()
		st.approvalLoading = false
		st.approvalLoaded = true
		again := st.approvalAgain
		st.approvalAgain = false
		if firstErr != nil && len(list) == 0 {
			st.approvalError = liveErrorText(firstErr)
		} else {
			st.approvals = list
			if firstErr != nil {
				st.approvalError = liveErrorText(firstErr)
			} else {
				st.approvalError = ""
			}
		}
		st.mu.Unlock()
		if again {
			st.refreshApprovals(lc)
		}
		st.bump()
	}

	lc.Call("approval.inbox", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			var res struct {
				Items []liveServiceApproval `json:"items"`
			}
			if uerr := json.Unmarshal(raw, &res); uerr == nil {
				inboxItems = res.Items
			} else if firstErr == nil {
				firstErr = uerr
			}
		}
		finish()
	})

	lc.Call("approval.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			var res struct {
				Items []liveServiceApproval `json:"items"`
			}
			if uerr := json.Unmarshal(raw, &res); uerr == nil {
				globalItems = res.Items
			} else if firstErr == nil {
				firstErr = uerr
			}
		}
		finish()
	})

	if projID != "" {
		lc.Call("approval.list", projID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
			var res struct {
				Items []liveServiceApproval `json:"items"`
			}
			if err == nil {
				err = json.Unmarshal(raw, &res)
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
			projItems = res.Items
			finish()
		})
	}
}

func (st *liveInboxState) refreshRelease(lc *liveClient) {
	if st == nil || lc == nil || st.app.routes.desktopReleasePage != nil {
		return
	}
	st.mu.Lock()
	if st.releaseLoading {
		st.mu.Unlock()
		return
	}
	st.releaseLoading = true
	st.mu.Unlock()

	lc.Call("release.status", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.releaseLoading = false
		st.releaseLoaded = true
		var fault *miosvc.Error
		// v1 has no release capability flag. The service uses this specific
		// response when there is no configured adapter (operations.mjs).
		st.releaseUnconfigured = errors.As(err, &fault) && fault.Code == "UNAVAILABLE" && fault.Message == "未配置版本适配器"
		if err != nil {
			st.release = nil
			st.releaseError = liveErrorText(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res liveReleaseStatus
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			st.release = nil
			st.releaseError = liveErrorText(uerr)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.release = &res
		st.releaseError = ""
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveInboxState) markNotificationRead(lc *liveClient, n liveServiceNotification) {
	if st == nil || lc == nil || n.Read {
		return
	}
	projID := liveDeref(n.ProjectID)
	params := map[string]any{"id": n.ID, "revision": n.Revision}
	lc.Call("notification.read", projID, params, lc.NewKey(), func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.notifError = liveErrorText(err)
			st.mu.Unlock()
			st.bump()
			if miosvc.Code(err) == "CONFLICT" {
				st.refreshNotifications(lc)
			}
			return
		}
		var updated liveServiceNotification
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			st.mu.Lock()
			for i := range st.notifications {
				if st.notifications[i].ID == updated.ID {
					st.notifications[i] = updated
					break
				}
			}
			st.notifError = ""
			st.mu.Unlock()
			st.bump()
		}
		st.refreshNotifications(lc)
	})
}

func (st *liveInboxState) markAllNotificationsRead(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.readAllInFlight {
		st.mu.Unlock()
		return
	}
	var unread []liveServiceNotification
	for _, n := range st.notifications {
		if !n.Read {
			unread = append(unread, n)
		}
	}
	if len(unread) == 0 {
		st.mu.Unlock()
		return
	}
	st.readAllInFlight = true
	st.mu.Unlock()
	st.bump()

	remaining := len(unread)
	for _, n := range unread {
		projID := liveDeref(n.ProjectID)
		params := map[string]any{"id": n.ID, "revision": n.Revision}
		lc.Call("notification.read", projID, params, lc.NewKey(), func(_ json.RawMessage, err error) {
			if err != nil {
				st.mu.Lock()
				st.notifError = liveErrorText(err)
				st.mu.Unlock()
			}
			remaining--
			if remaining <= 0 {
				st.mu.Lock()
				st.readAllInFlight = false
				st.mu.Unlock()
				st.refreshNotifications(lc)
			}
		})
	}
}

func (st *liveInboxState) locateNotification(a *App, lc *liveClient, c *NotificationCenter, n liveServiceNotification) {
	if st == nil || a == nil {
		return
	}
	projID := liveDeref(n.ProjectID)
	if n.Kind == "task" && (projID == "" || n.Target == "") {
		st.mu.Lock()
		st.notifError = "通知缺少项目或任务编号，无法定位任务"
		st.mu.Unlock()
		st.bump()
		return
	}
	if n.Kind == "approval" {
		openLiveApprovalQueue(a, projID, n.Target)
		return
	}
	if c != nil {
		c.Close()
	}
	st.mu.Lock()
	st.lastLocatedKind = n.Kind
	st.lastLocatedTarget = n.Target
	st.lastLocatedProject = projID
	st.mu.Unlock()

	switch n.Kind {
	case "task":
		if ts := liveTasksFor(a); ts != nil {
			ts.OpenTask(projID, n.Target)
			a.GoTo(11)
		}
	case "watch", "signal", "node":
		a.GoTo(16)
	case "budget":
		a.GoTo(15)
	case "plan", "planRun":
		a.GoTo(6)
	case "message", "session":
		if lc != nil && n.Target != "" {
			lc.OpenSession(projID, n.Target)
		}
		a.GoTo(1)
	default:
		if projID != "" {
			a.GoTo(12)
		} else {
			a.GoTo(1)
		}
	}
}

func (st *liveInboxState) mergeApprovals(items []liveServiceApproval) {
	if len(items) == 0 {
		return
	}
	st.mu.Lock()
	merged := map[string]liveServiceApproval{}
	for _, item := range st.approvals {
		merged[item.ID] = item
	}
	for _, item := range items {
		if prev, ok := merged[item.ID]; !ok || item.Revision >= prev.Revision {
			merged[item.ID] = item
		}
	}
	list := make([]liveServiceApproval, 0, len(merged))
	for _, item := range merged {
		list = append(list, item)
	}
	sort.SliceStable(list, func(i, j int) bool {
		ai := liveApprovalPriority(list[i].State)
		aj := liveApprovalPriority(list[j].State)
		if ai != aj {
			return ai < aj
		}
		if list[i].UpdatedAt != list[j].UpdatedAt {
			return list[i].UpdatedAt > list[j].UpdatedAt
		}
		return list[i].ID < list[j].ID
	})
	st.approvals = list
	st.mu.Unlock()
	st.bump()
}

func (st *liveInboxState) requestRelease(lc *liveClient, kind, target string) {
	if st == nil || lc == nil || target == "" {
		return
	}
	st.mu.Lock()
	if st.actionInFlight {
		st.mu.Unlock()
		return
	}
	st.actionInFlight = true
	st.actionForVersion = true
	st.actionError = ""
	st.actionNotice = ""
	st.mu.Unlock()
	st.bump()

	params := map[string]any{"kind": kind, "target": target}
	lc.Call("release.request", "", params, lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.actionInFlight = false
		if err != nil {
			st.actionError = liveErrorText(err)
			st.mu.Unlock()
			st.bump()
			if miosvc.Code(err) == "CONFLICT" {
				st.refreshAll(lc)
			}
			return
		}
		var created liveServiceApproval
		if json.Unmarshal(raw, &created) == nil && created.ID != "" {
			st.actionNotice = fmt.Sprintf("已发起%s请求（%s），请审批批准或拒绝（请求受理不等于实际生效）", liveReleaseKindLabel(kind), liveInboxVersion(target))
			st.mu.Unlock()
			st.mergeApprovals([]liveServiceApproval{created})
			st.focusApproval(created.ID)
		} else {
			st.actionNotice = "已发起版本请求，请查看待批事项"
			st.mu.Unlock()
		}
		st.refreshAll(lc)
	})
}

func (st *liveInboxState) decideApproval(lc *liveClient, ap liveServiceApproval, decision string) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.actionInFlight {
		st.mu.Unlock()
		return
	}
	st.actionInFlight = true
	st.actionForVersion = ap.Kind == "update" || ap.Kind == "rollback"
	st.actionError = ""
	st.actionNotice = ""
	st.mu.Unlock()
	st.bump()

	projID := liveDeref(ap.ProjectID)
	params := map[string]any{
		"id":       ap.ID,
		"revision": ap.Revision,
		"decision": decision,
	}
	lc.Call("approval.decide", projID, params, lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.actionInFlight = false
		if err != nil {
			st.actionError = liveErrorText(err)
			st.mu.Unlock()
			st.bump()
			if miosvc.Code(err) == "CONFLICT" {
				st.refreshAll(lc)
			}
			return
		}
		var updated liveServiceApproval
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			switch decision {
			case "approve":
				if updated.Kind == "update" || updated.Kind == "rollback" {
					switch updated.State {
					case "running":
						st.actionNotice = "审批已受理，等待受控版本回执核对（尚未确认生效）"
					case "approved":
						st.actionNotice = "版本回执已核实生效：" + liveInboxVersion(updated.Target)
					case "uncertain":
						st.actionNotice = "回执状态不确定，请重新核实回执"
					case "failed":
						st.actionNotice = "版本切换未生效，保留原版本"
					}
				} else {
					st.actionNotice = "已批准：" + liveInboxApprovalTitle(updated)
				}
			case "reject":
				st.actionNotice = "已拒绝：" + liveInboxApprovalTitle(updated)
			case "defer":
				st.actionNotice = "已延后处理：" + liveInboxApprovalTitle(updated)
			}
			st.mu.Unlock()
			st.mergeApprovals([]liveServiceApproval{updated})
		} else {
			st.mu.Unlock()
		}
		st.refreshAll(lc)
	})
}

func (st *liveInboxState) reconcileRelease(lc *liveClient, ap liveServiceApproval) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.actionInFlight {
		st.mu.Unlock()
		return
	}
	st.actionInFlight = true
	st.actionForVersion = true
	st.actionError = ""
	st.actionNotice = ""
	st.mu.Unlock()
	st.bump()

	params := map[string]any{"id": ap.ID, "revision": ap.Revision}
	lc.Call("release.reconcile", "", params, lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.actionInFlight = false
		if err != nil {
			st.actionError = liveErrorText(err)
			st.mu.Unlock()
			st.bump()
			if miosvc.Code(err) == "CONFLICT" {
				st.refreshAll(lc)
			}
			return
		}
		var updated liveServiceApproval
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			if updated.State == "approved" {
				st.actionNotice = "回执核实生效：当前版本已切换至 " + liveInboxVersion(updated.Target)
			} else if updated.State == "failed" {
				st.actionNotice = "回执核实完成：操作未生效，已保留原版本"
			}
			st.mu.Unlock()
			st.mergeApprovals([]liveServiceApproval{updated})
		} else {
			st.mu.Unlock()
		}
		st.refreshAll(lc)
	})
}

// ---------------------------------------------------------------------------
// Notification Center (Live Mode)

func liveNotificationUnreadCount(a *App, lc *liveClient) int {
	st := liveInboxStateFor(a, lc)
	if st == nil {
		return 0
	}
	st.Watch()
	st.ensureNotificationsLoaded(lc)

	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for _, item := range st.notifications {
		if !item.Read {
			n++
		}
	}
	return n
}

func liveNotificationDialogContent(a *App, lc *liveClient, c *NotificationCenter, light bool, p Colors) {
	st := liveInboxStateFor(a, lc)
	if st == nil {
		return
	}
	st.Watch()
	_ = lc.Watch() // 当前项目切换时核对列表的作用域。
	st.ensureNotificationsLoaded(lc)
	st.ensureApprovalsLoaded(lc)

	st.mu.Lock()
	notifs := append([]liveServiceNotification(nil), st.notifications...)
	approvals := append([]liveServiceApproval(nil), st.approvals...)
	notifErr := st.notifError
	notifFilter := st.notifFilter
	notifScope := st.notifScope
	loading := st.notifLoading && !st.notifLoaded
	readAllBusy := st.readAllInFlight
	st.mu.Unlock()

	unreadCount := 0
	readCount := 0
	for _, n := range notifs {
		if n.Read {
			readCount++
		} else {
			unreadCount++
		}
	}
	var visibleNotifs []liveServiceNotification
	for _, n := range notifs {
		switch notifFilter {
		case "unread":
			if !n.Read {
				visibleNotifs = append(visibleNotifs, n)
			}
		case "read":
			if n.Read {
				visibleNotifs = append(visibleNotifs, n)
			}
		default:
			visibleNotifs = append(visibleNotifs, n)
		}
	}
	pendingApprovals := 0
	for _, ap := range approvals {
		if liveApprovalIsPending(ap.State) {
			pendingApprovals++
		}
	}
	projID := lc.ProjectID()
	projectNames := liveInboxProjectNames(a, lc)

	// Header
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 12, 16), s.Gap(8),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			icon("activity", 16, p.Muted)
			ui.Text(notificationTitle).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold),
				s.TextColor(p.Ink), s.NoWrap(true),
			))
			ui.Spacer()
			kitButton(light, kitBtnGhost, "审批队列", func() { openLiveApprovalQueue(a, "", "") })
			readAll := kitButtonWith(light, kitBtnGhost, notificationReadAllLabel, func() {
				st.markAllNotificationsRead(lc)
			}, func() {
				ui.Text(notificationReadAllLabel)
			})
			readAll.Disabled(unreadCount == 0 || readAllBusy)
			closeBtn := ui.Button("").Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(kitRadiusSmall), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(p.Hover())),
			)).Label(notificationCloseLabel).Focusable().OnClick(func() {
				if c != nil {
					c.Close()
				}
			})
			closeBtn.Children(func() { icon("x", 14, p.Muted) })
		})
		ui.Text(fmt.Sprintf("未读 %d · 已读 %d · 待批 %d · 共 %d 条", unreadCount, readCount, pendingApprovals, len(notifs))).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.FontWeight(s.Medium), s.TextColor(p.Muted), s.FontFeatures("tnum"),
		))
		scopeLabel := "全部通知"
		if notifScope == "project" && projID != "" {
			scopeLabel = "当前项目"
			if name := projectNames[projID]; name != "" {
				scopeLabel += " · " + name
			}
		}
		ui.Text(scopeLabel).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		))
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Wrap(true),
		)).Children(func() {
			filterBtn := func(key, text string) {
				kind := kitBtnGhost
				if notifFilter == key {
					kind = kitBtnSecondary
				}
				kitButtonWith(light, kind, "筛选通知："+text, func() {
					st.setNotifFilter(key)
				}, func() { ui.Text(text) }).Style(s.Height(24), s.Padding(0, 8), s.FontSize(kitFont(kitSizeCaption)))
			}
			filterBtn("", "全部")
			filterBtn("unread", "未读")
			filterBtn("read", "已读")
			if projID != "" {
				ui.Spacer()
				scopeText := "当前项目"
				nextScope := "project"
				kind := kitBtnGhost
				if notifScope == "project" {
					scopeText = "全部通知"
					nextScope = ""
					kind = kitBtnSecondary
				}
				kitButtonWith(light, kind, "切换通知范围："+scopeText, func() {
					st.setNotifScope(lc, nextScope)
				}, func() { ui.Text(scopeText) }).Style(s.Height(24), s.Padding(0, 8), s.FontSize(kitFont(kitSizeCaption)))
			}
		})
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.Line))

	body := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("通知列表")
	body.Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(4, 14, 14, 14), s.Direction(s.Vertical), s.Gap(2),
		)).Children(func() {
			if notifErr != "" {
				ui.Column().Style(kitWellStyle(light), s.Width(s.Fill), s.Padding(8, 10), s.MarginTop(6), s.Gap(4)).Children(func() {
					ui.Text("通知读取失败：" + notifErr).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.TextColor(kitToneText(light, kitToneErr)), s.LineHeight(1.45),
					))
					kitButtonWith(light, kitBtnGhost, "重新读取通知", func() {
						st.refreshNotifications(lc)
					}, func() { ui.Text("重试") }).Style(s.Height(24), s.Padding(0, 8))
				})
				if len(notifs) == 0 {
					return
				}
			}
			if loading && len(notifs) == 0 {
				ui.Text("正在从服务加载通知…").Style(s.Of(
					s.Width(s.Fill), s.Padding(24, 12), s.Font(kitFontSans),
					s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				))
				return
			}
			if len(visibleNotifs) == 0 {
				empty := notificationEmptyTitle
				switch notifFilter {
				case "unread":
					empty = "暂无未读通知"
				case "read":
					empty = "暂无已读通知"
				}
				ui.Text(empty).Style(p14Type(kitSizeBody, s.Medium, p.Muted), s.Padding(16, 8))
				return
			}
			for _, n := range visibleNotifs {
				liveNotificationRow(a, lc, st, c, light, p, n, liveInboxProjectLabel(projectNames, n.ProjectID))
			}
		})
	})
}

func liveNotificationRow(a *App, lc *liveClient, st *liveInboxState, c *NotificationCenter, light bool, p Colors, n liveServiceNotification, scopeLabel string) {
	tone := liveNotificationTone(n.Kind)
	title := liveInboxNotificationTitle(n)
	timeStr := liveFormatTime(n.CreatedAt)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(10, 8), s.Direction(s.Vertical), s.Gap(5),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			if !n.Read {
				kitDot(light, tone)
			}
			kitTag(light, liveNotificationKindLabel(n.Kind))
			kitTag(light, scopeLabel)
			ui.Spacer()
			if timeStr != "" {
				ui.Text(timeStr).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true),
				))
			}
			if n.Read {
				ui.Text("已读").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.NoWrap(true),
				))
			}
		})
		titleColor := p.Ink
		if n.Read {
			titleColor = p.Muted
		}
		ui.Text(title).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(titleColor),
		))
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(4), s.Wrap(true),
		)).Children(func() {
			notificationAction(light, "定位", "定位来源："+title, func() {
				st.locateNotification(a, lc, c, n)
			})
			if !n.Read {
				notificationAction(light, "标为已读", "标为已读："+title, func() {
					st.markNotificationRead(lc, n)
				})
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Page 14 (Live Mode): Desktop Updates or Legacy Service Receipts

func liveInboxDraw(a *App) {
	if draw := a.routes.desktopReleasePage; draw != nil {
		draw(a)
		return
	}
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveInboxStateFor(a, lc)
	ui.Dynamic(func() {
		_ = lc.Watch()
		st.Watch()
		st.mu.Lock()
		needRelease := !st.releaseLoaded && !st.releaseLoading
		configured := st.release != nil
		st.mu.Unlock()
		if needRelease {
			st.refreshRelease(lc)
		}
		if configured {
			st.ensureApprovalsLoaded(lc)
		}
		liveInboxMain(a, lc, st)
	})
}

func liveInboxMain(a *App, lc *liveClient, st *liveInboxState) {
	const light = false
	p := palette(light)
	narrow := ui.Current().Size().Get().Width <= p14NarrowMax

	st.mu.Lock()
	rel := st.release
	relErr := st.releaseError
	relLoading := !st.releaseLoaded
	relUnconfigured := st.releaseUnconfigured
	approvals := append([]liveServiceApproval(nil), st.approvals...)
	actionBusy := st.actionInFlight
	actionErr, actionNotice := "", ""
	if st.actionForVersion {
		actionErr, actionNotice = st.actionError, st.actionNotice
	}
	st.mu.Unlock()

	if rel == nil && (relLoading || relUnconfigured) {
		ui.Column().Style(s.Width(s.Fill), s.Padding(p14HeadPadV, p14HeadPadH), s.Gap(8)).Children(func() {
			p14HeadTitle(light, p, "版本与更新")
			msg := "此版本尚未接入桌面安装更新。"
			if relLoading {
				msg = "正在检查本机服务是否提供版本回执…"
			}
			ui.Text(msg).Style(p14Type(kitSizeCaption, s.Regular, p.Muted))
		})
		return
	}

	activeRel := liveActiveReleaseApproval(approvals)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(p.Card),
	)).Children(func() {
		liveInboxPageHead(lc, st, light, p, rel, activeRel, actionBusy, narrow)
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(p14ScrollPadTop, p14HeadPadH, p14ScrollPadBot, p14HeadPadH),
				s.Direction(s.Vertical), s.Align(s.Center), s.Gap(p14DocGap),
			).Children(func() {
				if actionErr != "" {
					liveInboxBanner(light, p, kitToneErr, "操作未完成："+actionErr, func() {
						st.refreshAll(lc)
					})
				} else if actionNotice != "" {
					liveInboxBanner(light, p, kitToneLive, actionNotice, nil)
				}

				if relErr != "" {
					liveInboxReleaseError(lc, st, light, p, relErr)
				} else if rel != nil {
					liveInboxReleaseStatusSection(lc, st, light, p, rel, activeRel, actionBusy)
					if latestRel := liveLatestReleaseApproval(approvals); latestRel != nil {
						liveInboxReleaseApprovalWell(a, lc, st, light, p, rel, *latestRel, actionBusy)
					}
				}
			})
		})
	})
}

func liveInboxPageHead(lc *liveClient, st *liveInboxState, light bool, p Colors, rel *liveReleaseStatus, activeRel *liveServiceApproval, actionBusy, narrow bool) {
	title, sub := liveInboxHeadline(rel, st.releaseError)
	action := func() {
		if rel == nil || rel.Next == nil || *rel.Next == "" {
			kitButtonWith(light, kitBtnSecondary, "刷新状态", func() {
				st.refreshAll(lc)
			}, func() {
				icon("rotate-ccw", 12, p.Muted)
				ui.Text("刷新状态")
			}).Style(s.Height(30), s.Padding(0, 12))
			return
		}
		target := *rel.Next
		if activeRel != nil {
			label := liveApprovalStateLabel(activeRel.State)
			btn := kitButtonWith(light, kitBtnSecondary, label, nil, func() {
				ui.Text(label)
			}).Style(s.Height(32), s.Padding(0, 14))
			btn.Disabled(true)
			return
		}
		btn := kitButtonWith(light, kitBtnPrimary, "发起升级请求", func() {
			st.requestRelease(lc, "update", target)
		}, func() {
			icon("download", 13, p.OnAccent())
			ui.Text("发起升级请求")
		}).Style(s.Height(32), s.Padding(0, 14))
		if actionBusy {
			btn.Disabled(true)
		}
	}

	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true),
			s.Padding(p14HeadPadV, p14HeadPadH, p14HeadPadBottom, p14HeadPadH),
			s.Direction(s.Vertical), s.Gap(4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Gap(12), s.Wrap(true),
			).Children(func() {
				p14HeadTitle(light, p, title)
				action()
			})
			ui.Text(sub).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		})
		return
	}

	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Padding(p14HeadPadV, p14HeadPadH, p14HeadPadBottom, p14HeadPadH),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			p14HeadTitle(light, p, title)
			ui.Text(sub).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		})
		action()
	})
}

func liveInboxHeadline(rel *liveReleaseStatus, relErr string) (string, string) {
	if rel != nil {
		if rel.Next != nil && *rel.Next != "" {
			return "可用更新 " + liveInboxVersion(*rel.Next), "当前运行 " + liveInboxVersion(rel.Current) + " · 受控版本状态来自本机服务"
		}
		return "已是最新 " + liveInboxVersion(rel.Current), "当前运行 " + liveInboxVersion(rel.Current) + " · 无待升级版本"
	}
	if relErr != "" {
		return "版本与更新", "服务版本状态暂不可用"
	}
	return "版本与更新", "正在核对本机服务版本状态"
}

func liveInboxBanner(light bool, p Colors, tone kitTone, msg string, onRefresh func()) {
	ui.Row().Style(
		kitWellStyle(light), s.Width(s.Fill), s.MaxWidth(p14DocWidth),
		s.Padding(p14WellPadV, p14WellPadH), s.Direction(s.Horizontal),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
	).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Grow(1), s.MinWidth(0)).Children(func() {
			kitDot(light, tone)
			ui.Text(msg).Style(p14Type(kitSizeCaption, s.Medium, kitToneText(light, tone)), s.Grow(1), s.MinWidth(0))
		})
		if onRefresh != nil {
			kitButtonWith(light, kitBtnGhost, "刷新状态", onRefresh, func() {
				ui.Text("刷新")
			}).Style(s.Height(24), s.Padding(0, 8))
		}
	})
}

func liveInboxReleaseError(lc *liveClient, st *liveInboxState, light bool, p Colors, errText string) {
	ui.Column().Style(
		kitWellStyle(light), s.Width(s.Fill), s.MaxWidth(p14DocWidth),
		s.Padding(p14WellPadV, p14WellPadH), s.Direction(s.Vertical), s.Gap(p14WellGap),
	).Children(func() {
		ui.Text("无法读取版本状态").Style(p14Type(kitSizeBody, s.Medium, kitToneText(light, kitToneWarn)))
		ui.Text(errText).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.MarginTop(2)).Children(func() {
			kitButtonWith(light, kitBtnSecondary, "重新读取版本状态", func() {
				st.refreshRelease(lc)
			}, func() {
				icon("rotate-ccw", 12, p.Muted)
				ui.Text("重新读取")
			}).Style(s.Height(26), s.Padding(0, 10))
		})
	})
}

func liveInboxReleaseStatusSection(lc *liveClient, st *liveInboxState, light bool, p Colors, rel *liveReleaseStatus, activeRel *liveServiceApproval, actionBusy bool) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p14DocWidth)).Children(func() {
		p14SectionTitle(light, "受控版本与回执状态")

		// Current version row
		liveInboxVersionRow(light, p, rel.Current, "当前运行", kitToneText(light, kitToneOK), "已核对本机服务版本", func() {
			ui.Text("无需操作").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.NoShrink(true))
		})

		// Next available version row
		if rel.Next != nil && *rel.Next != "" {
			nextVer := *rel.Next
			liveInboxVersionRow(light, p, nextVer, "可升级", kitToneText(light, kitToneLive), "发起请求后需经批准并核实受控回执才会生效", nil)
		}

		// Previous rollback version row
		if rel.Previous != nil && *rel.Previous != "" {
			prevVer := *rel.Previous
			liveInboxVersionRow(light, p, prevVer, "可回退", p.Muted, "回退需先发起请求并由站长批准后核实回执", func() {
				if activeRel != nil {
					ui.Text(liveApprovalStateLabel(activeRel.State)).Style(p14Type(kitSizeCaption, s.Regular, p.Muted), s.NoShrink(true))
					return
				}
				open := st.confirmFor(prevVer)
				trigger := kitButtonWith(light, kitBtnSecondary, "回退到此版本 "+liveInboxVersion(prevVer), func() {
					open.Set(!open.Peek())
				}, func() {
					icon("rotate-ccw", 12, p.Muted)
					ui.Text("回退到此版本")
				}).Expanded(open)
				if actionBusy {
					trigger.Disabled(true)
				}
				ui.PopoverBase(trigger, open, func(panel ui.Element) {
					panel.Style(
						s.Width(p14PopWidth), s.Padding(p14PopPad), s.Direction(s.Vertical), s.Gap(8),
						s.Radius(p14PopRadius), s.Background(s.Hex(p14PopBackground)),
						s.BorderWidth(1), s.BorderColor(p.Strong),
						s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.52)}),
					)
					ui.Text("发起回退到 " + prevVer + " 请求？").Style(p14Type(kitSizeBody, s.Medium, p.Ink))
					ui.Text("仅向本机服务提交受控回退审批请求，批准并核实回执后才会生效。").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
					ui.Row().Style(
						s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(6), s.MarginTop(4),
					).Children(func() {
						kitButton(light, kitBtnSecondary, "取消", func() { open.Set(false) })
						kitButtonWith(light, kitBtnPrimary, "确认发起回退 "+liveInboxVersion(prevVer), func() {
							open.Set(false)
							st.requestRelease(lc, "rollback", prevVer)
						}, func() { ui.Text("确认发起请求") })
					})
				}, p14PopPlacement())
			})
		}
	})
}

func liveInboxVersionRow(light bool, p Colors, version, tag string, tagColor s.Color, meta string, action func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(p14SnapGap), s.Padding(p14ListPadV, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(liveInboxVersion(version)).Style(p14Type(kitSizeBody, s.Medium, p.Ink), s.NoWrap(true))
				p14Tag(light, p, tag, tagColor)
			})
			if meta != "" {
				ui.Text(meta).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.MarginTop(3))
			}
		})
		if action != nil {
			action()
		}
	})
}

func liveInboxReleaseApprovalWell(a *App, lc *liveClient, st *liveInboxState, light bool, p Colors, rel *liveReleaseStatus, ap liveServiceApproval, actionBusy bool) {
	tone := liveApprovalStateTone(ap.State)
	statusText := liveReleasePhaseDetail(rel, ap)

	ui.Column().Style(
		kitWellStyle(light), s.Width(s.Fill), s.MaxWidth(p14DocWidth),
		s.Padding(p14WellPadV, p14WellPadH), s.Direction(s.Vertical), s.Gap(p14WellGap),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
		).Children(func() {
			if ap.State == "running" {
				kitSpinRing()
			} else {
				kitDot(light, tone)
			}
			ui.Text(liveInboxApprovalTitle(ap)+" · "+liveApprovalStateLabel(ap.State)).Style(
				p14Type(kitSizeCaption, s.Medium, kitToneText(light, tone)), s.Grow(1), s.MinWidth(0),
			)
		})
		ui.Text(statusText).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		if reason := liveInboxApprovalReason(ap); reason != "" {
			ui.Text(reason).Style(p14Type(kitSizeCaption, s.Regular, p.Muted))
		}
		if ap.State == "pending" || ap.State == "deferred" {
			kitButton(light, kitBtnSecondary, "查看此审批", func() { openLiveApprovalQueue(a, "", ap.ID) })
		} else if ap.State == "uncertain" {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.MarginTop(2)).Children(func() {
				btn := kitButtonWith(light, kitBtnPrimary, "重新核实回执", func() {
					st.reconcileRelease(lc, ap)
				}, func() {
					icon("rotate-ccw", 12, p.OnAccent())
					ui.Text("重新核实回执")
				}).Style(s.Height(28), s.Padding(0, 12))
				if actionBusy {
					btn.Disabled(true)
				}
			})
		} else if ap.State == "running" {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.MarginTop(2)).Children(func() {
				kitButtonWith(light, kitBtnSecondary, "刷新回执", func() {
					st.refreshAll(lc)
				}, func() {
					icon("rotate-ccw", 12, p.Muted)
					ui.Text("刷新回执")
				}).Style(s.Height(26), s.Padding(0, 10))
			})
		}
	})
}

func liveApprovalDialogContent(lc *liveClient, st *liveInboxState, c *NotificationCenter, light bool, p Colors) {
	st.Watch()
	st.ensureApprovalsLoaded(lc)
	projectNames := liveInboxProjectNames(st.app, lc)
	st.mu.Lock()
	needVersion := !st.releaseLoaded && !st.releaseLoading
	var approvals []liveServiceApproval
	for _, ap := range st.approvals {
		if st.approvalProject != "" && liveDeref(ap.ProjectID) != st.approvalProject {
			continue
		}
		if ap.Kind != "task" && (st.app.routes.desktopReleasePage != nil || st.release == nil) {
			continue
		}
		approvals = append(approvals, ap)
	}
	approvalErr := st.approvalError
	loading := st.approvalLoading
	actionBusy := st.actionInFlight
	actionErr, actionNotice := st.actionError, st.actionNotice
	st.mu.Unlock()
	if needVersion {
		st.refreshRelease(lc)
	}

	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.NoShrink(true), s.Wrap(true), s.Align(s.Center), s.Gap(6),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line)).Children(func() {
		icon("shield", 14, p.Ink)
		p14HeadTitle(light, p, "审批队列")
		ui.Spacer()
		kitButton(light, kitBtnGhost, "返回通知", func() { st.showApprovals.Set(false) })
		kitButton(light, kitBtnGhost, "关闭审批", c.Close)
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, p14PaneBodyPadH), s.Gap(p14PaneGap)).Children(func() {
			if actionErr != "" {
				liveInboxBanner(light, p, kitToneErr, "操作未完成："+actionErr, func() { st.refreshApprovals(lc) })
			} else if actionNotice != "" {
				liveInboxBanner(light, p, kitToneLive, actionNotice, nil)
			}
			if approvalErr != "" {
				liveInboxBanner(light, p, kitToneErr, "审批读取失败："+approvalErr, func() { st.refreshApprovals(lc) })
			}
			if loading && len(approvals) == 0 {
				ui.Text("正在加载待批事项…").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
				return
			}
			empty := "暂无待批事项"
			if id := st.focusApprovalID.Peek(); id != "" && !loading && approvalErr == "" {
				found := false
				for _, ap := range approvals {
					if ap.ID == id {
						found = true
						break
					}
				}
				if !found {
					empty = "未找到该审批，或已无权读取。"
					if len(approvals) > 0 {
						ui.Text(empty).Style(p14Type(kitSizeCaption, s.Regular, p.Muted))
					}
				}
			}
			for _, ap := range approvals {
				liveInboxApprovalItem(lc, st, light, p, ap, liveInboxProjectLabel(projectNames, ap.ProjectID), actionBusy)
			}
			if len(approvals) == 0 && approvalErr == "" {
				ui.Text(empty).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
			}
		})
	})
}

func liveInboxApprovalItem(lc *liveClient, st *liveInboxState, light bool, p Colors, ap liveServiceApproval, scopeLabel string, actionBusy bool) ui.Element {
	focused := st != nil && st.focusApprovalID != nil && st.focusApprovalID.Peek() == ap.ID
	rowStyle := []s.Attr{
		s.Width(s.Fill), s.Padding(p14ListPadV, 0), s.Direction(s.Vertical), s.Gap(p14SnapItemGap),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	}
	if focused {
		rowStyle = append(rowStyle, s.Background(p.Active()))
	}
	title := liveInboxApprovalTitle(ap)
	tone := liveApprovalStateTone(ap.State)

	row := ui.Column().Style(rowStyle...).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		).Children(func() {
			ui.Text(title).Style(p14Type(kitSizeBody, s.Medium, p.Ink), s.Grow(1), s.MinWidth(0))
			ui.Text(liveFormatTime(ap.UpdatedAt)).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.NoShrink(true))
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			kitTag(light, liveApprovalKindLabel(ap.Kind))
			kitTag(light, scopeLabel)
			if ap.Kind == "task" && ap.State == "approved" {
				p14Tag(light, p, "已批准", kitToneText(light, tone))
			} else {
				p14Tag(light, p, liveApprovalStateLabel(ap.State), kitToneText(light, tone))
			}
		})
		if ap.Kind == "update" || ap.Kind == "rollback" {
			if original := liveInboxVersion(liveDeref(ap.Original)); ap.Original != nil {
				ui.Text("从 " + original + " 切换至 " + liveInboxVersion(ap.Target)).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
			}
		}
		if reason := liveInboxApprovalReason(ap); reason != "" {
			ui.Text(reason).Style(p14Type(kitSizeCaption, s.Regular, p.Muted))
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End),
			s.Gap(6), s.MarginTop(2), s.Wrap(true),
		).Children(func() {
			switch ap.State {
			case "pending", "deferred":
				if ap.State == "pending" {
					deferBtn := kitButtonWith(light, kitBtnGhost, "稍后 "+title, func() {
						st.decideApproval(lc, ap, "defer")
					}, func() { ui.Text("稍后") }).Style(s.Height(28), s.Padding(0, 8))
					if actionBusy {
						deferBtn.Disabled(true)
					}
				}
				rejectBtn := kitButtonWith(light, kitBtnSecondary, "拒绝 "+title, func() {
					st.decideApproval(lc, ap, "reject")
				}, func() { ui.Text("拒绝") })
				approveBtn := kitButtonWith(light, kitBtnPrimary, "批准 "+title, func() {
					st.decideApproval(lc, ap, "approve")
				}, func() { ui.Text("批准") })
				if actionBusy {
					rejectBtn.Disabled(true)
					approveBtn.Disabled(true)
				}
			case "uncertain":
				if ap.Kind == "update" || ap.Kind == "rollback" {
					btn := kitButtonWith(light, kitBtnPrimary, "重新核实回执 "+title, func() {
						st.reconcileRelease(lc, ap)
					}, func() {
						icon("rotate-ccw", 12, p.OnAccent())
						ui.Text("重新核实回执")
					})
					if actionBusy {
						btn.Disabled(true)
					}
				} else {
					ui.Text("状态待核实").Style(p14Type(kitSizeCaption, s.Regular, kitToneText(light, kitToneWarn)))
				}
			case "running":
				btn := kitButtonWith(light, kitBtnSecondary, "刷新回执 "+title, func() {
					st.refreshAll(lc)
				}, func() { ui.Text("刷新回执") })
				if actionBusy {
					btn.Disabled(true)
				}
			}
		})
	})
	if st != nil && st.revealPending(ap.ID) {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
	return row
}

// ---------------------------------------------------------------------------
// Helpers

func liveDeref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Rendering reads the same project catalog as the sidebar, keyed by each
// record's project. Never use the active project's name for another scope.
func liveInboxProjectNames(a *App, lc *liveClient) map[string]string {
	st := liveProjectsStateOf(a, lc)
	_ = st.watch()
	st.mu.Lock()
	defer st.mu.Unlock()
	names := make(map[string]string, len(st.projects))
	for _, project := range st.projects {
		for _, candidate := range []string{project.Name, project.BotName} {
			if name := strings.TrimSpace(candidate); name != "" && name != project.ID && name != project.BotID &&
				!liveInboxUUID.MatchString(name) {
				names[project.ID] = name
				break
			}
		}
	}
	return names
}

func liveInboxProjectLabel(names map[string]string, projectID *string) string {
	id := liveDeref(projectID)
	if id == "" {
		return "全局"
	}
	if name := names[id]; name != "" {
		return name
	}
	return "项目"
}

var liveInboxUUID = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b`)

func liveInboxText(text, fallback string, ids ...string) string {
	text = strings.TrimSpace(text)
	for _, id := range ids {
		if id != "" && text == id {
			return fallback
		}
	}
	if text == "" || liveInboxUUID.FindString(text) == text {
		return fallback
	}
	return liveInboxUUID.ReplaceAllString(text, "（编号已隐藏）")
}

func liveInboxNotificationTitle(n liveServiceNotification) string {
	text := n.Text
	if n.Kind == "task" {
		// tasks.mjs appends the task state to completion notifications.
		if i := strings.LastIndex(text, " · "); i >= 0 {
			state := text[i+len(" · "):]
			text = text[:i] + " · " + liveTaskStateLabel(state, false)
		}
	}
	return liveInboxText(text, liveNotificationKindLabel(n.Kind), n.ID, n.Target, liveDeref(n.ProjectID))
}

func liveInboxApprovalTitle(ap liveServiceApproval) string {
	if ap.Kind == "update" || ap.Kind == "rollback" {
		return liveReleaseKindLabel(ap.Kind) + "至 " + liveInboxVersion(ap.Target)
	}
	return liveInboxText(ap.Title, "任务授权", ap.ID, ap.Target, liveDeref(ap.ProjectID))
}

func liveInboxApprovalReason(ap liveServiceApproval) string {
	return liveInboxText(liveDeref(ap.Reason), "", ap.ID, ap.Target, liveDeref(ap.ProjectID))
}

func liveInboxVersion(version string) string {
	return liveInboxText(version, "版本未知")
}

// Keep error details in the transport, not in the notification or receipt UI.
func liveErrorText(err error) string {
	if err == nil {
		return ""
	}
	switch miosvc.Code(err) {
	case "UNAUTHENTICATED":
		return "请重新连接并验证身份。"
	case "FORBIDDEN":
		return "你没有权限执行此操作。"
	case "NOT_FOUND":
		return "此记录已不存在或不可访问。"
	case "CONFLICT":
		return "资料已变更，请刷新后重试。"
	case "UNAVAILABLE":
		return "服务暂不可用，请稍后重试。"
	default:
		return "请检查服务连接后重试。"
	}
}

func liveFormatTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Local().Format("15:04")
}

func liveNotificationKindLabel(kind string) string {
	switch kind {
	case "approval":
		return "审批"
	case "task":
		return "任务"
	case "watch", "signal", "node":
		return "监听"
	case "budget":
		return "预算"
	case "plan", "planRun":
		return "计划"
	case "message", "session":
		return "会话"
	default:
		return "通知"
	}
}

func liveNotificationTone(kind string) kitTone {
	switch kind {
	case "approval":
		return kitToneWarn
	case "budget":
		return kitToneErr
	case "task":
		return kitToneLive
	default:
		return kitToneNeutral
	}
}

func liveReleaseKindLabel(kind string) string {
	if kind == "rollback" {
		return "回退"
	}
	return "升级"
}

func liveApprovalKindLabel(kind string) string {
	switch kind {
	case "update":
		return "版本升级"
	case "rollback":
		return "版本回退"
	case "task":
		return "任务授权"
	default:
		return "审批"
	}
}

func liveApprovalStateLabel(state string) string {
	switch state {
	case "pending":
		return "待审批"
	case "deferred":
		return "已延后"
	case "running":
		return "受理执行中"
	case "uncertain":
		return "待核实回执"
	case "approved":
		return "已生效"
	case "rejected":
		return "已拒绝"
	case "failed":
		return "切换失败"
	case "expired":
		return "已过期"
	default:
		return "状态待确认"
	}
}

func liveApprovalStateTone(state string) kitTone {
	switch state {
	case "pending", "uncertain":
		return kitToneWarn
	case "running":
		return kitToneLive
	case "approved":
		return kitToneOK
	case "rejected", "failed", "expired":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveApprovalIsPending(state string) bool {
	switch state {
	case "pending", "deferred", "running", "uncertain":
		return true
	}
	return false
}

func liveApprovalPriority(state string) int {
	switch state {
	case "uncertain":
		return 0
	case "pending":
		return 1
	case "running":
		return 2
	case "deferred":
		return 3
	default:
		return 4
	}
}

func livePendingApprovalCount(approvals []liveServiceApproval) int {
	n := 0
	for _, ap := range approvals {
		if liveApprovalIsPending(ap.State) {
			n++
		}
	}
	return n
}

func liveActiveReleaseApproval(approvals []liveServiceApproval) *liveServiceApproval {
	for i := range approvals {
		ap := approvals[i]
		if (ap.Kind == "update" || ap.Kind == "rollback") && liveApprovalIsPending(ap.State) {
			return &ap
		}
	}
	return nil
}

func liveLatestReleaseApproval(approvals []liveServiceApproval) *liveServiceApproval {
	for i := range approvals {
		ap := approvals[i]
		if ap.Kind == "update" || ap.Kind == "rollback" {
			return &ap
		}
	}
	return nil
}

func liveReleasePhaseDetail(rel *liveReleaseStatus, ap liveServiceApproval) string {
	cur := ""
	if rel != nil {
		cur = liveInboxVersion(rel.Current)
	}
	switch ap.State {
	case "pending":
		return "请求已受理，尚未批准；批准前不会改动版本（当前保持 " + cur + "）。"
	case "deferred":
		return "审批已延后，尚未执行版本切换（当前保持 " + cur + "）。"
	case "rejected":
		return "已拒绝该请求，未执行版本切换（当前保持 " + cur + "）。"
	case "running":
		return "审批已受理，正在等待受控版本回执；回执确认前不视为已生效。"
	case "uncertain":
		return "回执尚未核实（可能因服务重启或交接中断），请点击「重新核实回执」核对当前版本与原回执。"
	case "approved":
		return "已核实受控回执，版本切换实际生效（目标 " + liveInboxVersion(ap.Target) + "）。"
	case "failed":
		return "受控回执报告切换未生效，当前版本保持 " + cur + "。"
	case "expired":
		return "审批请求已过期，未执行版本切换。"
	default:
		return ""
	}
}
