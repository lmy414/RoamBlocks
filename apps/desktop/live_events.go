package main

// 第 16 页实时模式：接入节点监听（node.*）、任务来源（watch.*）与交付凭据（delivery.*）。
//
// 沿用第 16 页 v12 深色设置卡片风格与公共控件，所有业务数据以本机 services/mio
// 服务为准，不混入任何演示数据；仅对获授权项目与事项发起请求，不真实外发
// 消息或执行发布操作。

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerLivePage(16, liveEventsDraw)
}

type liveEventProjectLoops struct {
	Development bool `json:"development"`
	Collection  bool `json:"collection"`
	Improvement bool `json:"improvement"`
}

type liveEventProject struct {
	ID           string                `json:"id"`
	Revision     int64                 `json:"revision"`
	Name         string                `json:"name"`
	BotName      string                `json:"botName"`
	State        string                `json:"state"`
	GrantVersion int64                 `json:"grantVersion"`
	Permissions  []string              `json:"permissions"`
	Roots        []string              `json:"roots"`
	Release      string                `json:"release"`
	Loops        liveEventProjectLoops `json:"loops"`
}

type liveWatchNode struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Revision  int64  `json:"revision"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Name      string `json:"name"`
	Channel   string `json:"channel"`
	Enabled   bool   `json:"enabled"`
	Action    string `json:"action"`
	Criteria  string `json:"criteria"`
	Reply     bool   `json:"reply"`
	LastAt    *int64 `json:"lastAt"`
	Count     int64  `json:"count"`
}

type liveWatchSignal struct {
	ID         string   `json:"id"`
	ProjectID  string   `json:"projectId"`
	Revision   int64    `json:"revision"`
	CreatedAt  int64    `json:"createdAt"`
	UpdatedAt  int64    `json:"updatedAt"`
	NodeID     string   `json:"nodeId"`
	Source     string   `json:"source"`
	Subject    string   `json:"subject"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Text       string   `json:"text"`
	State      string   `json:"state"`
	TaskID     *string  `json:"taskId"`
	ApprovalID *string  `json:"approvalId"`
	Related    []string `json:"related"`
	Criteria   string   `json:"criteria"`
}

type liveWatchSource struct {
	ID         string  `json:"id"`
	ProjectID  string  `json:"projectId"`
	Revision   int64   `json:"revision"`
	CreatedAt  int64   `json:"createdAt"`
	UpdatedAt  int64   `json:"updatedAt"`
	NodeID     string  `json:"nodeId"`
	Source     string  `json:"source"`
	SignalID   string  `json:"signalId"`
	Channel    string  `json:"channel"`
	TaskID     *string `json:"taskId"`
	Followup   string  `json:"followup"`
	DeliveryID *string `json:"deliveryId"`
}

type liveDeliveryReceipt struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	TaskID     string `json:"taskId"`
	Round      int64  `json:"round"`
	Proof      string `json:"proof"`
	Mode       string `json:"mode"`
	Outcome    string `json:"outcome"`
	Evidence   string `json:"evidence"`
	VerifiedBy string `json:"verifiedBy"`
	Version    string `json:"version"`
	Before     string `json:"before"`
	After      string `json:"after"`
	Regression string `json:"regression"`
}

type liveDeliveryRecord struct {
	ID           string               `json:"id"`
	ProjectID    string               `json:"projectId"`
	Revision     int64                `json:"revision"`
	CreatedAt    int64                `json:"createdAt"`
	UpdatedAt    int64                `json:"updatedAt"`
	Mode         string               `json:"mode"`
	TaskID       string               `json:"taskId"`
	Round        int64                `json:"round"`
	Head         *string              `json:"head"`
	Proof        string               `json:"proof"`
	GrantVersion int64                `json:"grantVersion"`
	SourceID     *string              `json:"sourceId"`
	State        string               `json:"state"`
	Receipt      *liveDeliveryReceipt `json:"receipt"`
}

type liveEventTask struct {
	ID       string  `json:"id"`
	Revision int64   `json:"revision"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Verdict  *string `json:"verdict"`
	Paused   bool    `json:"paused"`
	Evidence *string `json:"evidence"`
	Round    int64   `json:"round"`
}

type liveEventsState struct {
	app *App
	lc  *liveClient

	rev *ui.Signal[uint64]

	loading      bool
	busy         bool
	errMsg       string
	noticeMsg    string
	loadedOnce   bool
	loadSeq      uint64
	selectedProj string
	filterNodeID string
	filterTaskID string

	projects   []liveEventProject
	nodes      []liveWatchNode
	signals    []liveWatchSignal
	sources    []liveWatchSource
	deliveries []liveDeliveryRecord
	tasks      []liveEventTask

	// 新建/编辑节点弹层
	nodeDlgOpen     *ui.Signal[bool]
	nodeDlgTried    *ui.Signal[bool]
	nodeDlgEditID   string
	nodeDlgEditRev  int64
	nodeDlgName     *ui.Signal[string]
	nodeDlgChannel  *ui.Signal[string]
	nodeDlgAction   *ui.Signal[string]
	nodeDlgCriteria *ui.Signal[string]
	nodeDlgEnabled  *ui.Signal[bool]
	nodeDlgReply    *ui.Signal[bool]

	// 录入测试反馈事件弹层
	ingestOpen    *ui.Signal[bool]
	ingestTried   *ui.Signal[bool]
	ingestNodeID  *ui.Signal[string]
	ingestSource  *ui.Signal[string]
	ingestSubject *ui.Signal[string]
	ingestKind    *ui.Signal[string]
	ingestTitle   *ui.Signal[string]
	ingestText    *ui.Signal[string]
}

func liveEventsStateOf(a *App, lc *liveClient) *liveEventsState {
	st := a.Local("live.events.state", func() any {
		return &liveEventsState{
			app:             a,
			lc:              lc,
			rev:             ui.NewSignal(uint64(0)),
			nodeDlgOpen:     ui.NewSignal(false),
			nodeDlgTried:    ui.NewSignal(false),
			nodeDlgName:     ui.NewSignal(""),
			nodeDlgChannel:  ui.NewSignal("feedback"),
			nodeDlgAction:   ui.NewSignal("collect"),
			nodeDlgCriteria: ui.NewSignal(""),
			nodeDlgEnabled:  ui.NewSignal(true),
			nodeDlgReply:    ui.NewSignal(false),
			ingestOpen:      ui.NewSignal(false),
			ingestTried:     ui.NewSignal(false),
			ingestNodeID:    ui.NewSignal(""),
			ingestSource:    ui.NewSignal(""),
			ingestSubject:   ui.NewSignal(""),
			ingestKind:      ui.NewSignal("defect"),
			ingestTitle:     ui.NewSignal(""),
			ingestText:      ui.NewSignal(""),
		}
	}).(*liveEventsState)
	st.app = a
	st.lc = lc
	return st
}

func (st *liveEventsState) bump() {
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveEventsState) project() *liveEventProject {
	for i := range st.projects {
		if st.projects[i].ID == st.selectedProj {
			return &st.projects[i]
		}
	}
	return nil
}

func (st *liveEventsState) hasPerm(perm string) bool {
	p := st.project()
	if p == nil {
		return false
	}
	for _, item := range p.Permissions {
		if item == perm {
			return true
		}
	}
	return false
}

func (st *liveEventsState) watchAuthorized() bool {
	p := st.project()
	return p != nil && p.State == "active" && p.Loops.Collection && st.hasPerm("watch")
}

func (st *liveEventsState) deliverAuthorized() bool {
	p := st.project()
	return p != nil && p.State == "active" &&
		p.Loops.Development && p.Loops.Improvement && p.Loops.Collection &&
		st.hasPerm("watch") && st.hasPerm("review") && st.hasPerm("deliver")
}

func (st *liveEventsState) followupAuthorized() bool {
	return st.deliverAuthorized() && st.hasPerm("followup")
}

func (st *liveEventsState) findNode(id string) *liveWatchNode {
	for i := range st.nodes {
		if st.nodes[i].ID == id {
			return &st.nodes[i]
		}
	}
	return nil
}

func (st *liveEventsState) findTask(id string) *liveEventTask {
	for i := range st.tasks {
		if st.tasks[i].ID == id {
			return &st.tasks[i]
		}
	}
	return nil
}

func (st *liveEventsState) loadProjects(preserveProject bool) {
	if st.lc == nil {
		return
	}
	st.loadedOnce = true
	st.loading = true
	st.errMsg = ""
	st.bump()

	st.lc.Call("project.list", "", map[string]any{"limit": 50}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.loading = false
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		var res struct {
			Items []liveEventProject `json:"items"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			st.loading = false
			st.errMsg = "解析项目列表失败：" + err.Error()
			st.bump()
			return
		}
		st.projects = res.Items
		if len(st.projects) == 0 {
			st.selectedProj = ""
			st.nodes = nil
			st.signals = nil
			st.sources = nil
			st.deliveries = nil
			st.tasks = nil
			st.loading = false
			st.bump()
			return
		}
		found := false
		if preserveProject && st.selectedProj != "" {
			for _, p := range st.projects {
				if p.ID == st.selectedProj {
					found = true
					break
				}
			}
		}
		if !found {
			if cur := st.lc.ProjectID(); cur != "" {
				for _, p := range st.projects {
					if p.ID == cur {
						st.selectedProj = cur
						found = true
						break
					}
				}
			}
		}
		if !found {
			st.selectedProj = st.projects[0].ID
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) selectProject(projectID string) {
	if projectID == "" || projectID == st.selectedProj {
		return
	}
	st.selectedProj = projectID
	st.filterNodeID = ""
	st.filterTaskID = ""
	st.noticeMsg = ""
	st.errMsg = ""
	st.loadProjectData(projectID)
}

func (st *liveEventsState) loadProjectData(projectID string) {
	if st.lc == nil || projectID == "" {
		st.loading = false
		st.bump()
		return
	}
	st.loadSeq++
	seq := st.loadSeq
	st.loading = true
	st.errMsg = ""
	st.bump()

	pending := 5
	var firstErr string
	var nodes []liveWatchNode
	var signals []liveWatchSignal
	var sources []liveWatchSource
	var deliveries []liveDeliveryRecord
	var tasks []liveEventTask

	finish := func() {
		pending--
		if pending > 0 {
			return
		}
		if st.loadSeq != seq || st.selectedProj != projectID {
			return
		}
		st.loading = false
		if firstErr != "" {
			st.errMsg = firstErr
		} else {
			st.nodes = nodes
			st.signals = signals
			st.sources = sources
			st.deliveries = deliveries
			st.tasks = tasks
		}
		st.bump()
	}

	st.lc.Call("node.list", projectID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == "" {
				firstErr = formatLiveError(err)
			}
		} else {
			var res struct {
				Items []liveWatchNode `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				nodes = res.Items
			}
		}
		finish()
	})

	watchParams := map[string]any{"limit": 100}
	if st.filterNodeID != "" {
		watchParams["nodeId"] = st.filterNodeID
	}
	st.lc.Call("watch.list", projectID, watchParams, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == "" {
				firstErr = formatLiveError(err)
			}
		} else {
			var res struct {
				Items []liveWatchSignal `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				signals = res.Items
			}
		}
		finish()
	})

	srcParams := map[string]any{"limit": 100}
	if st.filterNodeID != "" {
		srcParams["nodeId"] = st.filterNodeID
	}
	if st.filterTaskID != "" {
		srcParams["taskId"] = st.filterTaskID
	}
	st.lc.Call("watch.sources", projectID, srcParams, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == "" {
				firstErr = formatLiveError(err)
			}
		} else {
			var res struct {
				Items []liveWatchSource `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				sources = res.Items
			}
		}
		finish()
	})

	delParams := map[string]any{"limit": 100}
	if st.filterTaskID != "" {
		delParams["taskId"] = st.filterTaskID
	}
	st.lc.Call("delivery.list", projectID, delParams, "", func(raw json.RawMessage, err error) {
		if err != nil {
			if firstErr == "" {
				firstErr = formatLiveError(err)
			}
		} else {
			var res struct {
				Items []liveDeliveryRecord `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				deliveries = res.Items
			}
		}
		finish()
	})

	st.lc.Call("task.list", projectID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err == nil {
			var res struct {
				Items []liveEventTask `json:"items"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				tasks = res.Items
			}
		}
		finish()
	})
}

func (st *liveEventsState) handleEvent(raw json.RawMessage) {
	var env liveEventEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	switch {
	case env.Type == "project.created" || env.Type == "project.changed":
		st.loadProjects(true)
	case strings.HasPrefix(env.Type, "node.") ||
		strings.HasPrefix(env.Type, "signal.") ||
		strings.HasPrefix(env.Type, "source.") ||
		strings.HasPrefix(env.Type, "delivery.") ||
		strings.HasPrefix(env.Type, "task."):
		if env.ProjectID != nil && *env.ProjectID == st.selectedProj {
			st.loadProjectData(st.selectedProj)
		}
	}
}

func (st *liveEventsState) openCreateNode() {
	st.nodeDlgEditID = ""
	st.nodeDlgEditRev = 0
	st.nodeDlgName.Set("")
	st.nodeDlgChannel.Set("feedback")
	st.nodeDlgAction.Set("collect")
	st.nodeDlgCriteria.Set("")
	st.nodeDlgEnabled.Set(st.watchAuthorized())
	st.nodeDlgReply.Set(false)
	st.nodeDlgTried.Set(false)
	st.nodeDlgOpen.Set(true)
}

func (st *liveEventsState) openEditNode(n liveWatchNode) {
	st.nodeDlgEditID = n.ID
	st.nodeDlgEditRev = n.Revision
	st.nodeDlgName.Set(n.Name)
	st.nodeDlgChannel.Set(n.Channel)
	st.nodeDlgAction.Set(n.Action)
	st.nodeDlgCriteria.Set(n.Criteria)
	st.nodeDlgEnabled.Set(n.Enabled)
	st.nodeDlgReply.Set(n.Reply)
	st.nodeDlgTried.Set(false)
	st.nodeDlgOpen.Set(true)
}

func (st *liveEventsState) nodeFormProblem() string {
	name := strings.TrimSpace(st.nodeDlgName.Get())
	criteria := strings.TrimSpace(st.nodeDlgCriteria.Get())
	if name == "" {
		return "请填写节点名称"
	}
	if len([]rune(name)) > 120 {
		return "节点名称不能超过 120 个字符"
	}
	if nodesContainsCredential(name) {
		return "节点名称不得包含密码、令牌或私钥"
	}
	if criteria == "" {
		return "请填写验收条件"
	}
	if len([]rune(criteria)) > 2000 {
		return "验收条件不能超过 2000 个字符"
	}
	if nodesContainsCredential(criteria) {
		return "验收条件不得包含密码、令牌或私钥"
	}
	enabled := st.nodeDlgEnabled.Get()
	channel := st.nodeDlgChannel.Get()
	action := st.nodeDlgAction.Get()
	if enabled && !st.watchAuthorized() {
		return "当前项目未启用监听授权（需 active + collection + watch），请先停用或调整项目授权"
	}
	if channel == "directory" {
		p := st.project()
		if action != "collect" || p == nil || len(p.Roots) == 0 {
			return "目录节点仅支持 collect 动作且项目需配置授权根目录"
		}
	}
	if action == "dispatch" {
		p := st.project()
		if p == nil || !p.Loops.Development || !st.hasPerm("execute") {
			return "自动派发动作需要项目启用 development 循环与 execute 权限"
		}
	}
	return ""
}

func (st *liveEventsState) submitNode() {
	st.nodeDlgTried.Set(true)
	if st.nodeFormProblem() != "" || st.busy || st.selectedProj == "" {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()

	name := strings.TrimSpace(st.nodeDlgName.Get())
	criteria := strings.TrimSpace(st.nodeDlgCriteria.Get())
	channel := st.nodeDlgChannel.Get()
	action := st.nodeDlgAction.Get()
	enabled := st.nodeDlgEnabled.Get()
	reply := st.nodeDlgReply.Get()

	if st.nodeDlgEditID == "" {
		params := map[string]any{
			"name":     name,
			"channel":  channel,
			"enabled":  enabled,
			"action":   action,
			"criteria": criteria,
			"reply":    reply,
		}
		st.lc.Call("node.create", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
			st.busy = false
			if err != nil {
				st.errMsg = formatLiveError(err)
				st.bump()
				return
			}
			st.nodeDlgOpen.Set(false)
			st.noticeMsg = "已创建监听节点「" + name + "」"
			st.loadProjectData(st.selectedProj)
		})
		return
	}

	params := map[string]any{
		"id":       st.nodeDlgEditID,
		"revision": st.nodeDlgEditRev,
		"name":     name,
		"channel":  channel,
		"enabled":  enabled,
		"action":   action,
		"criteria": criteria,
		"reply":    reply,
	}
	st.lc.Call("node.update", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		st.nodeDlgOpen.Set(false)
		st.noticeMsg = "已更新监听节点「" + name + "」"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) toggleNodeEnabled(n liveWatchNode) {
	if st.busy || st.selectedProj == "" {
		return
	}
	nextEnabled := !n.Enabled
	if nextEnabled && !st.watchAuthorized() {
		st.errMsg = "当前项目未启用监听授权，无法开启节点"
		st.bump()
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()
	params := map[string]any{
		"id":       n.ID,
		"revision": n.Revision,
		"name":     n.Name,
		"channel":  n.Channel,
		"enabled":  nextEnabled,
		"action":   n.Action,
		"criteria": n.Criteria,
		"reply":    n.Reply,
	}
	st.lc.Call("node.update", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		if nextEnabled {
			st.noticeMsg = "已恢复节点「" + n.Name + "」"
		} else {
			st.noticeMsg = "已暂停节点「" + n.Name + "」"
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) openIngest() {
	defaultNode := ""
	for _, n := range st.nodes {
		if n.Enabled && n.Channel != "directory" {
			defaultNode = n.ID
			break
		}
	}
	if defaultNode == "" && len(st.nodes) > 0 {
		defaultNode = st.nodes[0].ID
	}
	st.ingestNodeID.Set(defaultNode)
	st.ingestSource.Set("src-" + fmt.Sprintf("%d", time.Now().Unix()%100000))
	st.ingestSubject.Set("sub-" + fmt.Sprintf("%d", time.Now().Unix()%100000))
	st.ingestKind.Set("defect")
	st.ingestTitle.Set("")
	st.ingestText.Set("")
	st.ingestTried.Set(false)
	st.ingestOpen.Set(true)
}

func (st *liveEventsState) ingestFormProblem() string {
	if !st.watchAuthorized() {
		return "当前项目未启用监听授权"
	}
	nid := strings.TrimSpace(st.ingestNodeID.Get())
	if nid == "" {
		return "请选择已启用的非目录监听节点"
	}
	n := st.findNode(nid)
	if n == nil || !n.Enabled || n.Channel == "directory" {
		return "所选节点已暂停或为目录节点（仅接受本机目录事件）"
	}
	if strings.TrimSpace(st.ingestSource.Get()) == "" {
		return "请填写来源编号"
	}
	if strings.TrimSpace(st.ingestSubject.Get()) == "" {
		return "请填写问题主题编号"
	}
	title := strings.TrimSpace(st.ingestTitle.Get())
	text := strings.TrimSpace(st.ingestText.Get())
	if title == "" || text == "" {
		return "请填写事件标题与说明内容"
	}
	if nodesContainsCredential(title) || nodesContainsCredential(text) {
		return "反馈内容不得包含密码、令牌或私钥"
	}
	return ""
}

func (st *liveEventsState) submitIngest() {
	st.ingestTried.Set(true)
	if st.ingestFormProblem() != "" || st.busy || st.selectedProj == "" {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()

	params := map[string]any{
		"nodeId":  strings.TrimSpace(st.ingestNodeID.Get()),
		"source":  strings.TrimSpace(st.ingestSource.Get()),
		"subject": strings.TrimSpace(st.ingestSubject.Get()),
		"kind":    st.ingestKind.Get(),
		"title":   strings.TrimSpace(st.ingestTitle.Get()),
		"text":    strings.TrimSpace(st.ingestText.Get()),
	}
	st.lc.Call("watch.ingest", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		st.ingestOpen.Set(false)
		st.noticeMsg = "已向本机服务录入监听反馈（未外发消息）"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) requestTaskDelivery(t liveEventTask) {
	if st.busy || st.selectedProj == "" || !st.deliverAuthorized() {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()
	params := map[string]any{
		"id":       t.ID,
		"revision": t.Revision,
		"mode":     "deliver",
	}
	st.lc.Call("delivery.request", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		st.noticeMsg = "已为任务 " + t.ID + " 准备本机交付核验请求（不执行发布）"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) requestFollowup(src liveWatchSource) {
	if st.busy || st.selectedProj == "" || !st.followupAuthorized() {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()
	params := map[string]any{
		"id":       src.ID,
		"revision": src.Revision,
	}
	st.lc.Call("delivery.followup", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		st.noticeMsg = "已为来源 " + src.Source + " 准备本机回访核验请求（不外发消息）"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) verifyDelivery(d liveDeliveryRecord) {
	if st.busy || st.selectedProj == "" || !st.deliverAuthorized() {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()
	params := map[string]any{
		"id":       d.ID,
		"revision": d.Revision,
	}
	st.lc.Call("delivery.verify", st.selectedProj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.bump()
			return
		}
		var updated liveDeliveryRecord
		if uErr := json.Unmarshal(raw, &updated); uErr == nil {
			st.noticeMsg = fmt.Sprintf("交付 %s 核对结果：%s", updated.ID, liveDeliveryStateLabel(updated.State))
		} else {
			st.noticeMsg = "已完成本机交付回执核对"
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) locateTask(taskID string, page int) {
	if st.app == nil {
		return
	}
	if st.lc != nil && st.selectedProj != "" {
		st.lc.OpenSession(st.selectedProj, liveDefaultSession)
	}
	st.app.GoTo(page)
}

func liveChannelLabel(ch string) string {
	switch ch {
	case "feedback":
		return "反馈入口"
	case "inspection":
		return "巡检"
	case "issue":
		return "Issue"
	case "manual":
		return "手动"
	case "directory":
		return "授权目录"
	default:
		return ch
	}
}

func liveActionLabel(act string) string {
	switch act {
	case "collect":
		return "仅收集"
	case "review":
		return "待审批派发"
	case "dispatch":
		return "自动派发"
	default:
		return act
	}
}

func liveSignalStateLabel(state string) string {
	switch state {
	case "collected":
		return "已收集"
	case "pending":
		return "待审批"
	case "assigned":
		return "已派发"
	case "rejected":
		return "已拒绝"
	default:
		return state
	}
}

func liveSignalStateTone(state string) kitTone {
	switch state {
	case "assigned":
		return kitToneOK
	case "pending":
		return kitToneWarn
	case "rejected":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveFollowupLabel(state string) string {
	switch state {
	case "waiting":
		return "待回访"
	case "unauthorized":
		return "未授权回访"
	case "pending":
		return "核验待处理"
	case "failed":
		return "回访核验失败"
	case "verified":
		return "回访已核实"
	default:
		return state
	}
}

func liveFollowupTone(state string) kitTone {
	switch state {
	case "verified":
		return kitToneOK
	case "pending", "waiting":
		return kitToneWarn
	case "failed", "unauthorized":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveDeliveryStateLabel(state string) string {
	switch state {
	case "pending":
		return "待核对回执"
	case "verified":
		return "已核实"
	case "failed":
		return "核验失败"
	case "revoked":
		return "授权变更已撤销"
	default:
		return state
	}
}

func liveDeliveryStateTone(state string) kitTone {
	switch state {
	case "verified":
		return kitToneOK
	case "pending":
		return kitToneWarn
	case "failed", "revoked":
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

func liveEventsDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveEventsStateOf(a, lc)
	unsub := lc.SubscribeEvents(func(raw json.RawMessage) {
		st.handleEvent(raw)
	})
	ui.OnCleanup(unsub)

	if !st.loadedOnce {
		st.loadProjects(false)
	}

	c := palette(false)
	ui.Dynamic(func() {
		_ = st.rev.Get()
		_ = lc.Watch()
		narrow := ui.Current().Size().Get().Width <= shellNarrowMax

		ui.ScrollView().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Padding(36, 40, 160),
			s.Background(c.Card), s.Font(kitFontSans),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
			).Children(func() {
				liveEventsHead(st, c, narrow)
				liveEventsBanners(st, c)
				liveEventsProjectsSection(st, c, narrow)
				if st.project() != nil {
					liveEventsNodesSection(st, c, narrow)
					liveEventsSignalsSection(st, c, narrow)
					liveEventsSourcesSection(st, c, narrow)
					liveEventsDeliveriesSection(st, c, narrow)
				}
			})
		})
		liveEventsNodeDialog(st, c, narrow)
		liveEventsIngestDialog(st, c, narrow)
	})
}

func liveEventsHead(st *liveEventsState, c Colors, narrow bool) {
	title := func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("节点监听、来源与交付核验").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(20)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.4), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("按项目读取和调整监听节点，定位事件与任务来源，在授权范围核对本机交付与回访凭据（不外发消息、不执行发布）。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
	}
	actions := func() {
		refreshBtn := kitButton(false, kitBtnSecondary, "刷新", func() { st.loadProjects(true) })
		p16ActionStyle(refreshBtn, narrow)
		if st.project() != nil {
			addBtn := kitButtonWith(false, kitBtnPrimary, "添加节点", func() { st.openCreateNode() }, func() {
				icon("plus", 13, c.OnAccent())
				ui.Text("添加节点")
			})
			if narrow {
				addBtn.Style(s.Width(s.Fill), s.Height(kitTouchHeight))
			} else {
				addBtn.Style(s.Height(30), s.Padding(0, 12))
			}
		}
	}
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12),
			s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			title()
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		title()
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		).Children(actions)
	})
}

func liveEventsBanners(st *liveEventsState, c Colors) {
	if st.loading {
		ui.Text("正在从本机 Mio 服务同步节点、来源与交付记录…").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
		)
	}
	if st.errMsg != "" {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
			s.BorderWidth(1), s.BorderColor(kitToneText(false, kitToneErr)),
			s.Background(c.Elevated),
		).Children(func() {
			ui.Text(st.errMsg).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneErr)),
			)
		})
	}
	if st.noticeMsg != "" {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
			s.BorderWidth(1), s.BorderColor(c.Line),
			s.Background(c.Elevated),
		).Children(func() {
			ui.Text(st.noticeMsg).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneOK)),
			)
		})
	}
}

func liveEventsProjectsSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "项目与授权范围")
		if len(st.projects) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					p16Title("暂无服务端项目", c)
					ui.Text("请先在「项目管理」中创建项目，再按项目配置监听节点与核验交付。").Style(p16DescStyle(c))
				})
				p16ActionStyle(kitButton(false, kitBtnSecondary, "前往项目管理", func() {
					if st.app != nil {
						st.app.GoTo(12)
					}
				}), narrow)
			})
			return
		}
		ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true),
				).Children(func() {
					for _, proj := range st.projects {
						proj := proj
						kind := kitBtnGhost
						if proj.ID == st.selectedProj {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, proj.Name, func() { st.selectProject(proj.ID) })
					}
				})
				if p := st.project(); p != nil {
					perms := "无"
					if len(p.Permissions) > 0 {
						perms = strings.Join(p.Permissions, " · ")
					}
					ui.Text(fmt.Sprintf("状态：%s · 授权版本 v%d · 权限：%s", p.State, p.GrantVersion, perms)).Style(p16DescStyle(c))
				}
			})
		})
	})
}

func liveEventsNodesSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "监听节点（node.*）")
		if len(st.nodes) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("当前项目暂无监听节点").Style(p16DescStyle(c))
				})
				p16ActionStyle(kitButton(false, kitBtnSecondary, "添加节点", func() { st.openCreateNode() }), narrow)
			})
			return
		}
		for _, n := range st.nodes {
			n := n
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						if n.Enabled {
							kitBeacon(false, kitToneOK)
						} else {
							kitDot(false, kitToneWarn)
						}
						p16Title(n.Name, c)
						kitTag(false, liveChannelLabel(n.Channel))
						kitTag(false, liveActionLabel(n.Action))
						if n.Reply {
							kitTag(false, "允许回访")
						}
					})
					status := "已暂停"
					if n.Enabled {
						status = "监听中"
					}
					ui.Text(fmt.Sprintf("%s · 累计事件 %d · 验收条件：%s", status, n.Count, n.Criteria)).Style(p16DescStyle(c))
				})
				actions := func() {
					p16ActionStyle(kitButtonWith(false, kitBtnGhost, "筛选事件 "+n.Name, func() {
						if st.filterNodeID == n.ID {
							st.filterNodeID = ""
						} else {
							st.filterNodeID = n.ID
						}
						st.loadProjectData(st.selectedProj)
					}, func() {
						if st.filterNodeID == n.ID {
							ui.Text("取消筛选")
						} else {
							ui.Text("定位事件")
						}
					}), narrow)
					toggleLabel := "启用"
					if n.Enabled {
						toggleLabel = "暂停"
					}
					p16ActionStyle(kitButtonWith(false, kitBtnGhost, toggleLabel+" "+n.Name, func() {
						st.toggleNodeEnabled(n)
					}, func() {
						ui.Text(toggleLabel)
					}), narrow)
					p16ActionStyle(kitButtonWith(false, kitBtnSecondary, "编辑 "+n.Name, func() {
						st.openEditNode(n)
					}, func() {
						ui.Text("编辑")
					}), narrow)
				}
				if narrow {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
				} else {
					ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(actions)
				}
			})
		}
	})
}

func liveEventsSignalsSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "监听事件与信号（watch.list / watch.ingest）")
		ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				desc := "显示服务端记录的监听信号与关联任务。"
				if st.filterNodeID != "" {
					desc = "当前仅显示节点 " + st.filterNodeID + " 的事件。"
				}
				if !st.watchAuthorized() {
					desc += " 当前项目未开启 watch 授权，禁止录入事件。"
				}
				ui.Text(desc).Style(p16DescStyle(c))
			})
			actions := func() {
				if st.filterNodeID != "" || st.filterTaskID != "" {
					p16ActionStyle(kitButton(false, kitBtnGhost, "清除筛选", func() {
						st.filterNodeID = ""
						st.filterTaskID = ""
						st.loadProjectData(st.selectedProj)
					}), narrow)
				}
				btn := kitButton(false, kitBtnSecondary, "录入测试反馈", func() { st.openIngest() })
				btn.Disabled(func() bool { return !st.watchAuthorized() })
				p16ActionStyle(btn, narrow)
			}
			if narrow {
				ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
			} else {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(actions)
			}
		})
		if len(st.signals) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Text("暂无监听事件记录").Style(p16DescStyle(c))
			})
			return
		}
		for _, sig := range st.signals {
			sig := sig
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, liveSignalStateTone(sig.State))
						p16Title(sig.Title, c)
						kitTag(false, liveSignalStateLabel(sig.State))
						kitTag(false, sig.Kind)
					})
					meta := fmt.Sprintf("信号 %s · 来源 %s · 合并数 %d", sig.ID, sig.Source, len(sig.Related))
					if sig.TaskID != nil && *sig.TaskID != "" {
						meta += " · 关联任务 " + *sig.TaskID
					}
					ui.Text(meta).Style(p16DescStyle(c))
				})
				if sig.TaskID != nil && *sig.TaskID != "" {
					tid := *sig.TaskID
					actions := func() {
						p16ActionStyle(kitButtonWith(false, kitBtnGhost, "筛选任务来源 "+tid, func() {
							st.filterTaskID = tid
							st.loadProjectData(st.selectedProj)
						}, func() {
							ui.Text("定位来源与交付")
						}), narrow)
						p16ActionStyle(kitButtonWith(false, kitBtnSecondary, "查看看板 "+tid, func() {
							st.locateTask(tid, 4)
						}, func() {
							ui.Text("打开看板")
						}), narrow)
					}
					if narrow {
						ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
					} else {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(actions)
					}
				}
			})
		}
	})
}

func liveEventsSourcesSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "任务来源与回访授权（watch.sources / delivery.followup）")
		if len(st.sources) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Text("暂无任务来源记录").Style(p16DescStyle(c))
			})
			return
		}
		for _, src := range st.sources {
			src := src
			node := st.findNode(src.NodeID)
			var task *liveEventTask
			if src.TaskID != nil && *src.TaskID != "" {
				task = st.findTask(*src.TaskID)
			}
			canFollowup := st.followupAuthorized() &&
				node != nil && node.Enabled && node.Reply && node.Channel == src.Channel &&
				src.Followup != "verified" && src.Followup != "pending" &&
				task != nil && task.State == "closed"
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, liveFollowupTone(src.Followup))
						p16Title("来源 "+src.Source, c)
						kitTag(false, liveFollowupLabel(src.Followup))
						kitTag(false, liveChannelLabel(src.Channel))
					})
					meta := fmt.Sprintf("信号 %s · 节点 %s", src.SignalID, src.NodeID)
					if src.TaskID != nil && *src.TaskID != "" {
						meta += " · 任务 " + *src.TaskID
					}
					if src.DeliveryID != nil && *src.DeliveryID != "" {
						meta += " · 交付 " + *src.DeliveryID
					}
					ui.Text(meta).Style(p16DescStyle(c))
				})
				actions := func() {
					if src.TaskID != nil && *src.TaskID != "" {
						tid := *src.TaskID
						p16ActionStyle(kitButtonWith(false, kitBtnGhost, "定位来源任务 "+tid, func() {
							st.locateTask(tid, 11)
						}, func() {
							ui.Text("任务详情")
						}), narrow)
					}
					btn := kitButtonWith(false, kitBtnSecondary, "准备回访 "+src.Source, func() {
						st.requestFollowup(src)
					}, func() {
						ui.Text("准备回访核验")
					})
					btn.Disabled(func() bool { return !canFollowup })
					p16ActionStyle(btn, narrow)
				}
				if narrow {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
				} else {
					ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(actions)
				}
			})
		}
	})
}

func liveEventsDeliveriesSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "交付与回执凭据（delivery.*）")
		// 列出待核验的已审查通过任务，仅开放本机 deliver 核验请求，不执行真实发布。
		for _, t := range st.tasks {
			t := t
			if t.State != "acceptance" || t.Verdict == nil || *t.Verdict != "pass" || t.Paused || t.Evidence == nil || *t.Evidence == "" {
				continue
			}
			hasActive := false
			for _, d := range st.deliveries {
				if d.TaskID == t.ID && d.Round == t.Round && d.SourceID == nil &&
					(d.State == "pending" || (d.State == "verified" && st.project() != nil && d.GrantVersion == st.project().GrantVersion)) {
					hasActive = true
					break
				}
			}
			if hasActive {
				continue
			}
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, kitToneWarn)
						p16Title("待准备交付 · "+t.Title, c)
						kitTag(false, fmt.Sprintf("第 %d 轮已通过审查", t.Round))
					})
					ui.Text("任务 " + t.ID + " 已具备审查证据，可准备本机交付核验请求（不真实发布）。").Style(p16DescStyle(c))
				})
				btn := kitButtonWith(false, kitBtnSecondary, "准备交付 "+t.ID, func() {
					st.requestTaskDelivery(t)
				}, func() {
					ui.Text("准备交付核验")
				})
				btn.Disabled(func() bool { return !st.deliverAuthorized() })
				p16ActionStyle(btn, narrow)
			})
		}

		if len(st.deliveries) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Text("暂无交付或回访核验记录").Style(p16DescStyle(c))
			})
			return
		}
		for _, d := range st.deliveries {
			d := d
			p := st.project()
			canVerify := st.deliverAuthorized() &&
				d.State == "pending" &&
				p != nil && d.GrantVersion == p.GrantVersion &&
				(d.SourceID == nil || st.hasPerm("followup"))
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, liveDeliveryStateTone(d.State))
						p16Title("交付 "+d.ID, c)
						kitTag(false, liveDeliveryStateLabel(d.State))
						kitTag(false, d.Mode)
					})
					proofShort := d.Proof
					if len(proofShort) > 12 {
						proofShort = proofShort[:12]
					}
					meta := fmt.Sprintf("任务 %s · 第 %d 轮 · 授权 v%d · 凭据摘要 %s", d.TaskID, d.Round, d.GrantVersion, proofShort)
					if d.SourceID != nil && *d.SourceID != "" {
						meta += " · 来源 " + *d.SourceID
					}
					ui.Text(meta).Style(p16DescStyle(c))
					if d.Receipt != nil {
						ui.Text(fmt.Sprintf("回执：%s · 核验角色 %s · 版本 %s · 依据：%s",
							d.Receipt.Outcome, d.Receipt.VerifiedBy, d.Receipt.Version, d.Receipt.Evidence)).Style(p16DescStyle(c))
					}
				})
				if d.State == "pending" {
					btn := kitButtonWith(false, kitBtnPrimary, "核对回执 "+d.ID, func() {
						st.verifyDelivery(d)
					}, func() {
						ui.Text("核对本机回执")
					})
					btn.Disabled(func() bool { return !canVerify })
					p16ActionStyle(btn, narrow)
				}
			})
		}
	})
}

func liveEventsNodeDialog(st *liveEventsState, c Colors, narrow bool) {
	ui.Dialog(st.nodeDlgOpen, func(panel ui.Element) {
		editing := st.nodeDlgEditID != ""
		title := "添加监听节点"
		primary := "创建"
		if editing {
			title = "编辑监听节点"
			primary = "保存"
		}
		panel.Label(title).Style(
			s.Width(s.Fill), s.MaxWidth(460), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("节点名称", c)
				in := kitInput(false, st.nodeDlgName, "例如：反馈入口")
				in.Label("节点名称")
				in.Style(s.Width(s.Fill))
				in.AutoFocus()
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("渠道类型", c)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true)).Children(func() {
					for _, ch := range []string{"feedback", "inspection", "issue", "manual", "directory"} {
						ch := ch
						kind := kitBtnGhost
						if st.nodeDlgChannel.Get() == ch {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, liveChannelLabel(ch), func() { st.nodeDlgChannel.Set(ch) })
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("触发动作", c)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true)).Children(func() {
					for _, act := range []string{"collect", "review", "dispatch"} {
						act := act
						kind := kitBtnGhost
						if st.nodeDlgAction.Get() == act {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, liveActionLabel(act), func() { st.nodeDlgAction.Set(act) })
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("验收条件", c)
				in := kitInput(false, st.nodeDlgCriteria, "例如：补充复现步骤与回归验证")
				in.Label("验收条件")
				in.Style(s.Width(s.Fill))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				p16FieldLabel("启用监听", c)
				kitSwitch(false, st.nodeDlgEnabled).Label("启用监听")
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				p16FieldLabel("允许回访授权", c)
				kitSwitch(false, st.nodeDlgReply).Label("允许回访授权")
			})
			ui.Dynamic(func() {
				if !st.nodeDlgTried.Get() {
					return
				}
				if msg := st.nodeFormProblem(); msg != "" {
					p16ErrorLine(msg, c)
				}
			})
		})
		p16DialogFooter(narrow, func() {
			cancel := kitButton(false, kitBtnSecondary, "取消", func() { st.nodeDlgOpen.Set(false) })
			submit := kitButton(false, kitBtnPrimary, primary, func() { st.submitNode() })
			p16DialogButtons(narrow, cancel, submit)
		})
	})
}

func liveEventsIngestDialog(st *liveEventsState, c Colors, narrow bool) {
	ui.Dialog(st.ingestOpen, func(panel ui.Element) {
		panel.Label("录入测试反馈").Style(
			s.Width(s.Fill), s.MaxWidth(460), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
			ui.Text("录入本机测试反馈事件").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("仅向本机 services/mio 录入合成反馈，不连接外部网络或外发消息。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("目标节点", c)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true)).Children(func() {
					for _, n := range st.nodes {
						n := n
						if !n.Enabled || n.Channel == "directory" {
							continue
						}
						kind := kitBtnGhost
						if st.ingestNodeID.Get() == n.ID {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, n.Name, func() { st.ingestNodeID.Set(n.ID) })
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("反馈类型", c)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					for _, k := range []string{"defect", "feature", "question"} {
						k := k
						kind := kitBtnGhost
						if st.ingestKind.Get() == k {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, k, func() { st.ingestKind.Set(k) })
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("来源编号", c)
				in := kitInput(false, st.ingestSource, "例如：issue-101")
				in.Label("来源编号")
				in.Style(s.Width(s.Fill))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("主题编号", c)
				in := kitInput(false, st.ingestSubject, "例如：sub-101")
				in.Label("主题编号")
				in.Style(s.Width(s.Fill))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("事件标题", c)
				in := kitInput(false, st.ingestTitle, "例如：登录页按钮对齐异常")
				in.Label("事件标题")
				in.Style(s.Width(s.Fill))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("事件详情", c)
				in := kitInput(false, st.ingestText, "例如：125% 缩放下按钮折行")
				in.Label("事件详情")
				in.Style(s.Width(s.Fill))
			})
			ui.Dynamic(func() {
				if !st.ingestTried.Get() {
					return
				}
				if msg := st.ingestFormProblem(); msg != "" {
					p16ErrorLine(msg, c)
				}
			})
		})
		p16DialogFooter(narrow, func() {
			cancel := kitButton(false, kitBtnSecondary, "取消", func() { st.ingestOpen.Set(false) })
			submit := kitButton(false, kitBtnPrimary, "提交", func() { st.submitIngest() })
			p16DialogButtons(narrow, cancel, submit)
		})
	})
}
