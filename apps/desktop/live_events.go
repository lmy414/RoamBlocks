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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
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
	LocalCollection bool   `json:"localCollection"`
	ID              string `json:"id"`
	ProjectID       string `json:"projectId"`
	Revision        int64  `json:"revision"`
	CreatedAt       int64  `json:"createdAt"`
	UpdatedAt       int64  `json:"updatedAt"`
	Name            string `json:"name"`
	Channel         string `json:"channel"`
	Enabled         bool   `json:"enabled"`
	Action          string `json:"action"`
	Criteria        string `json:"criteria"`
	Reply           bool   `json:"reply"`
	LastAt          *int64 `json:"lastAt"`
	Count           int64  `json:"count"`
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

	localAvailable bool
	loading        bool
	busy           bool
	errMsg         string
	noticeMsg      string
	loadedOnce     bool
	loadSeq        uint64
	selectedProj   string
	filterNodeID   string
	filterTaskID   string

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
	nodeDlgCriteria *ui.Signal[string]
	nodeDlgEnabled  *ui.Signal[bool]

	// 录入反馈事件弹层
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
			nodeDlgCriteria: ui.NewSignal(""),
			nodeDlgEnabled:  ui.NewSignal(false),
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

func (st *liveEventsState) canManageNodes() bool {
	p := st.project()
	return !st.loading && !st.busy && p != nil && p.State == "active" && st.localAvailable
}

func (st *liveEventsState) canIngest(n liveWatchNode) bool {
	p := st.project()
	return p != nil && p.State == "active" && n.ProjectID == p.ID && n.Enabled &&
		(n.Channel == "feedback" || n.Channel == "manual") && n.Action == "collect" && !n.Reply &&
		n.LocalCollection && st.localAvailable
}

func (st *liveEventsState) canRecordFeedback() bool {
	if st.loading || st.busy {
		return false
	}
	for _, n := range st.nodes {
		if st.canIngest(n) {
			return true
		}
	}
	return false
}

func (st *liveEventsState) clearProjectData() {
	st.localAvailable = false
	st.filterNodeID, st.filterTaskID = "", ""
	st.nodes, st.signals, st.sources, st.deliveries, st.tasks = nil, nil, nil, nil, nil
	st.nodeDlgOpen.Set(false)
	st.ingestOpen.Set(false)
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
	st.loadSeq++
	seq := st.loadSeq
	st.loading = true
	st.errMsg = ""
	st.bump()

	st.lc.Call("project.list", "", map[string]any{"limit": 50}, "", func(raw json.RawMessage, err error) {
		if seq != st.loadSeq {
			return
		}
		if err != nil {
			st.loading = false
			st.localAvailable = false
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		var res struct {
			Items []liveEventProject `json:"items"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			st.loading = false
			st.localAvailable = false
			st.errMsg = "无法读取项目列表，请刷新重试。"
			st.bump()
			return
		}
		oldProject := st.selectedProj
		st.projects = res.Items
		if len(st.projects) == 0 {
			st.selectedProj = ""
			st.clearProjectData()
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
		if oldProject != st.selectedProj {
			st.clearProjectData()
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) selectProject(projectID string) {
	if st.busy || projectID == "" || projectID == st.selectedProj {
		return
	}
	st.selectedProj = projectID
	st.clearProjectData()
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
	var localAvailable bool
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
			st.localAvailable = false
			st.errMsg = firstErr
		} else {
			st.localAvailable = localAvailable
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
				firstErr = liveEventsError(err)
			}
		} else {
			var res struct {
				Items          []liveWatchNode `json:"items"`
				LocalAvailable bool            `json:"localCollectionAvailable"`
			}
			if uErr := json.Unmarshal(raw, &res); uErr == nil {
				nodes = res.Items
				localAvailable = res.LocalAvailable
			} else if firstErr == "" {
				firstErr = "无法读取监听节点"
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
				firstErr = liveEventsError(err)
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
				firstErr = liveEventsError(err)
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
				firstErr = liveEventsError(err)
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
	if !st.canManageNodes() {
		return
	}
	st.nodeDlgEditID = ""
	st.nodeDlgEditRev = 0
	st.nodeDlgName.Set("")
	st.nodeDlgChannel.Set("feedback")
	st.nodeDlgCriteria.Set("")
	st.nodeDlgEnabled.Set(false)
	st.nodeDlgTried.Set(false)
	st.nodeDlgOpen.Set(true)
}

func (st *liveEventsState) openEditNode(n liveWatchNode) {
	if !st.canManageNodes() || n.ProjectID != st.selectedProj || !n.LocalCollection {
		return
	}
	st.nodeDlgEditID = n.ID
	st.nodeDlgEditRev = n.Revision
	st.nodeDlgName.Set(n.Name)
	st.nodeDlgChannel.Set(n.Channel)
	st.nodeDlgCriteria.Set(n.Criteria)
	st.nodeDlgEnabled.Set(n.Enabled)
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
	channel := st.nodeDlgChannel.Get()
	if channel != "feedback" && channel != "manual" && channel != "directory" {
		return "请选择本机收集渠道"
	}
	if channel == "directory" && (st.project() == nil || len(st.project().Roots) == 0) {
		return "请先通过项目设置授权本机目录"
	}
	return ""
}

func (st *liveEventsState) submitNode() {
	st.nodeDlgTried.Set(true)
	if st.nodeFormProblem() != "" || !st.canManageNodes() {
		return
	}
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()

	name := strings.TrimSpace(st.nodeDlgName.Get())
	criteria := strings.TrimSpace(st.nodeDlgCriteria.Get())
	channel := st.nodeDlgChannel.Get()
	enabled := st.nodeDlgEnabled.Get()

	params := map[string]any{
		"name": name, "channel": channel, "enabled": enabled,
		"action": "collect", "criteria": criteria, "localCollection": true,
	}
	method, notice := "node.create", "已创建监听节点"
	if st.nodeDlgEditID != "" {
		method, notice = "node.update", "已更新监听节点"
		params["id"], params["revision"] = st.nodeDlgEditID, st.nodeDlgEditRev
	}
	st.lc.Call(method, st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		st.nodeDlgOpen.Set(false)
		st.noticeMsg = notice + "「" + name + "」"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) toggleNodeEnabled(n liveWatchNode) {
	if !st.canManageNodes() || n.ProjectID != st.selectedProj || !n.LocalCollection {
		return
	}
	nextEnabled := !n.Enabled
	st.busy = true
	st.errMsg = ""
	st.noticeMsg = ""
	st.bump()
	params := map[string]any{
		"id":              n.ID,
		"revision":        n.Revision,
		"name":            n.Name,
		"channel":         n.Channel,
		"enabled":         nextEnabled,
		"action":          "collect",
		"criteria":        n.Criteria,
		"localCollection": true,
	}
	st.lc.Call("node.update", st.selectedProj, params, st.lc.NewKey(), func(_ json.RawMessage, err error) {
		st.busy = false
		if err != nil {
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		if nextEnabled {
			st.noticeMsg = "已启用节点「" + n.Name + "」"
		} else {
			st.noticeMsg = "已停用节点「" + n.Name + "」"
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) openIngest() {
	if !st.canRecordFeedback() {
		return
	}
	defaultNode := ""
	for _, n := range st.nodes {
		if st.canIngest(n) {
			defaultNode = n.ID
			break
		}
	}
	st.ingestNodeID.Set(defaultNode)
	st.ingestSource.Set("")
	st.ingestSubject.Set("")
	st.ingestKind.Set("defect")
	st.ingestTitle.Set("")
	st.ingestText.Set("")
	st.ingestTried.Set(false)
	st.ingestOpen.Set(true)
}

func (st *liveEventsState) ingestFormProblem() string {
	nid := strings.TrimSpace(st.ingestNodeID.Get())
	if nid == "" {
		return "请选择已启用的非目录监听节点"
	}
	n := st.findNode(nid)
	if n == nil || !st.canIngest(*n) {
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
	if st.ingestFormProblem() != "" || !st.canRecordFeedback() {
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
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		st.ingestOpen.Set(false)
		st.noticeMsg = "已向本机服务录入监听反馈（未外发消息）"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) requestTaskDelivery(t liveEventTask) {
	if st.busy || st.loading || st.selectedProj == "" || !st.deliverAuthorized() {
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
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		st.noticeMsg = "已为「" + st.taskTitle(t.ID) + "」准备交付核验。"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) requestFollowup(src liveWatchSource) {
	if st.busy || st.loading || !st.canPrepareFollowup(src) {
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
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		st.noticeMsg = "已为「" + st.signalTitle(src.SignalID) + "」的来源准备回访核验。"
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) canPrepareFollowup(src liveWatchSource) bool {
	if src.ProjectID != st.selectedProj || src.TaskID == nil || !st.followupAuthorized() ||
		(src.Followup != "waiting" && src.Followup != "failed") {
		return false
	}
	node := st.findNode(src.NodeID)
	task := st.findTask(*src.TaskID)
	if node == nil || node.LocalCollection || !node.Enabled || !node.Reply || node.Channel != src.Channel || task == nil || task.State != "closed" {
		return false
	}
	for _, d := range st.deliveries {
		if d.TaskID == task.ID && d.Round == task.Round && d.SourceID == nil && d.State == "verified" &&
			d.GrantVersion == st.project().GrantVersion {
			return true
		}
	}
	return false
}

func (st *liveEventsState) canVerifyDelivery(d liveDeliveryRecord) bool {
	return st.deliverAuthorized() && d.ProjectID == st.selectedProj && d.State == "pending" &&
		d.GrantVersion == st.project().GrantVersion &&
		((d.Mode == "deliver" && d.SourceID == nil) || (d.Mode == "followup" && d.SourceID != nil && st.followupAuthorized()))
}

func (st *liveEventsState) verifyDelivery(d liveDeliveryRecord) {
	if st.busy || st.loading || !st.canVerifyDelivery(d) {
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
			st.errMsg = liveEventsError(err)
			st.bump()
			return
		}
		var updated liveDeliveryRecord
		if uErr := json.Unmarshal(raw, &updated); uErr == nil {
			st.noticeMsg = fmt.Sprintf("「%s」的回执：%s", st.taskTitle(d.TaskID), liveDeliveryStateLabel(updated.State))
		} else {
			st.noticeMsg = "已完成本机交付回执核对"
		}
		st.loadProjectData(st.selectedProj)
	})
}

func (st *liveEventsState) locateTask(taskID string) {
	if taskID == "" || st.selectedProj == "" {
		return
	}
	st.app.GoTo(11)
	liveTasksFor(st.app).OpenTask(st.selectedProj, taskID)
}

// Display names never fall back to internal keys. References may point outside
// the loaded list (for example when the original event belongs to another node).
func (st *liveEventsState) nodeName(id string) string {
	if n := st.findNode(id); n != nil && n.Name != "" {
		return n.Name
	}
	return "监听节点"
}

func (st *liveEventsState) taskTitle(id string) string {
	if t := st.findTask(id); t != nil && t.Title != "" {
		return t.Title
	}
	return "关联任务"
}

func (st *liveEventsState) signalTitle(id string) string {
	for _, sig := range st.signals {
		if sig.ID == id && sig.Title != "" {
			return sig.Title
		}
	}
	return "反馈来源"
}

func (st *liveEventsState) projectSummary(p *liveEventProject) string {
	switch p.State {
	case "paused":
		return "已暂停 · 仅查看记录"
	case "archived":
		return "已归档 · 仅查看记录"
	case "active":
		if st.loading {
			return "使用中 · 正在读取能力"
		}
		capabilities := []string{"使用中"}
		if st.localAvailable {
			capabilities = append(capabilities, "可配置本机收集")
		}
		if st.deliverAuthorized() {
			capabilities = append(capabilities, "可核对交付")
		}
		if st.followupAuthorized() {
			capabilities = append(capabilities, "可核对回访")
		}
		if len(capabilities) == 1 {
			capabilities = append(capabilities, "仅查看记录")
		}
		return strings.Join(capabilities, " · ")
	default:
		return "状态未知 · 仅查看记录"
	}
}

func liveEventsError(err error) string {
	// Transport and validation errors can contain IDs, URLs and field names.
	switch miosvc.Code(err) {
	case "INVALID_ARGUMENT":
		return "提交内容不符合要求，请检查后重试。"
	case "FORBIDDEN", "UNAUTHENTICATED":
		return "当前操作未获授权，请核对项目状态与服务连接。"
	case "CONFLICT", "NOT_FOUND":
		return "记录已变更或不存在，请刷新后重试。"
	case "LIMIT":
		return "记录超出处理上限，请缩小范围后重试。"
	case "UNAVAILABLE":
		return "所需服务或资料暂不可用。核对回执时，请确认本机回执已就绪。"
	default:
		return "操作未完成，请检查本机服务并刷新。"
	}
}

func liveFeedbackKindLabel(kind string) string {
	switch kind {
	case "defect":
		return "缺陷"
	case "feature":
		return "功能建议"
	case "question":
		return "问题"
	default:
		return "其他反馈"
	}
}

func liveDeliveryModeLabel(mode string) string {
	switch mode {
	case "deliver":
		return "交付核验"
	case "followup":
		return "回访核验"
	case "publish":
		return "发布记录"
	default:
		return "核验记录"
	}
}

func liveReceiptRoleLabel(role string) string {
	switch role {
	case "listener":
		return "项目监听"
	case "planner":
		return "项目统筹"
	default:
		return "未注明"
	}
}

func liveEventsSummary(c Colors, label, value string) {
	if value == "" || nodesContainsCredential(value) {
		return
	}
	short := []rune(value)
	if len(short) > 12 {
		value = string(short[:12]) + "…"
	}
	open := ui.NewSignal(false)
	kitButton(false, kitBtnGhost, label, func() { open.Set(!open.Peek()) }).Style(s.AlignSelf(s.Start))
	ui.Show(open.Get, func() { ui.Text(value).Style(p16DescStyle(c), s.FontFeatures("tnum")) })
}

func liveChannelLabel(ch string) string {
	switch ch {
	case "feedback":
		return "反馈入口"
	case "inspection":
		return "巡检"
	case "issue":
		return "问题跟踪"
	case "manual":
		return "手动"
	case "directory":
		return "授权目录"
	default:
		return "其他渠道"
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
		return "其他规则"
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
		return "状态未知"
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
		return "状态未知"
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
		return "状态未知"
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

	st.loadProjects(st.loadedOnce)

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
			ui.Text("配置本机收集节点，查看监听事件、任务来源和交付回执。不外发消息，不执行发布。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
	}
	actions := func() {
		refreshBtn := kitButton(false, kitBtnSecondary, "刷新", func() { st.loadProjects(true) })
		refreshBtn.Disabled(func() bool { return st.busy })
		p16ActionStyle(refreshBtn, narrow)
		if st.canManageNodes() {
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
			if st.loading || st.errMsg != "" {
				return
			}
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					p16Title("暂无项目", c)
					ui.Text("在「Bot 与项目」创建项目后，即可配置本机收集节点。").Style(p16DescStyle(c))
				})
				p16ActionStyle(kitButton(false, kitBtnSecondary, "前往 Bot 与项目", func() {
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
					ui.Text(st.projectSummary(p)).Style(p16DescStyle(c))
				}
			})
		})
	})
}

func liveEventsNodesSection(st *liveEventsState, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "监听节点")
		if !st.loading && !st.localAvailable {
			ui.Text("当前项目不支持本机收集配置。已有节点仅供查看。").Style(p16DescStyle(c))
		}
		if len(st.nodes) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("当前项目暂无监听节点").Style(p16DescStyle(c))
				})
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
						if n.LocalCollection {
							kitTag(false, "仅本机")
						}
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
					if !st.canManageNodes() || !n.LocalCollection {
						return
					}
					toggleLabel := "启用"
					if n.Enabled {
						toggleLabel = "停用"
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
		kitSectionTitle(false, "监听事件")
		ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				desc := "查看已收集的事件及关联任务。"
				if st.filterNodeID != "" {
					desc = "仅显示「" + st.nodeName(st.filterNodeID) + "」的事件。"
				}
				if !st.canRecordFeedback() {
					desc += " 启用获授权的反馈节点后可录入。"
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
				btn := kitButton(false, kitBtnSecondary, "录入反馈", func() { st.openIngest() })
				btn.Disabled(func() bool { return !st.canRecordFeedback() })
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
						kitTag(false, liveFeedbackKindLabel(sig.Kind))
					})
					meta := fmt.Sprintf("%s · %d 条来源", st.nodeName(sig.NodeID), len(sig.Related))
					if sig.TaskID != nil && *sig.TaskID != "" {
						meta += " · " + st.taskTitle(*sig.TaskID)
					}
					ui.Text(meta).Style(p16DescStyle(c))
				})
				if sig.TaskID != nil && *sig.TaskID != "" {
					tid := *sig.TaskID
					actions := func() {
						p16ActionStyle(kitButtonWith(false, kitBtnGhost, "定位来源与交付 · "+sig.Title, func() {
							st.filterTaskID = tid
							st.loadProjectData(st.selectedProj)
						}, func() {
							ui.Text("定位来源与交付")
						}), narrow)
						p16ActionStyle(kitButtonWith(false, kitBtnSecondary, "任务详情 · "+st.taskTitle(tid), func() {
							st.locateTask(tid)
						}, func() {
							ui.Text("任务详情")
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
		kitSectionTitle(false, "任务来源与回访")
		if st.filterTaskID != "" {
			ui.Text("仅显示「" + st.taskTitle(st.filterTaskID) + "」的来源与回执。").Style(p16DescStyle(c))
		}
		if len(st.sources) == 0 {
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Text("暂无任务来源记录").Style(p16DescStyle(c))
			})
			return
		}
		for _, src := range st.sources {
			src := src

			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, liveFollowupTone(src.Followup))
						p16Title(st.signalTitle(src.SignalID), c)
						kitTag(false, liveFollowupLabel(src.Followup))
						kitTag(false, liveChannelLabel(src.Channel))
					})
					meta := st.nodeName(src.NodeID)
					if src.TaskID != nil && *src.TaskID != "" {
						meta += " · " + st.taskTitle(*src.TaskID)
					}
					ui.Text(meta).Style(p16DescStyle(c))
					liveEventsSummary(c, "来源摘要", src.Source)
				})
				actions := func() {
					if src.TaskID != nil && *src.TaskID != "" {
						tid := *src.TaskID
						p16ActionStyle(kitButtonWith(false, kitBtnGhost, "来源任务详情 · "+st.taskTitle(tid), func() {
							st.locateTask(tid)
						}, func() {
							ui.Text("任务详情")
						}), narrow)
					}
					btn := kitButtonWith(false, kitBtnSecondary, "准备回访核验 · "+st.signalTitle(src.SignalID), func() {
						st.requestFollowup(src)
					}, func() {
						ui.Text("准备回访核验")
					})
					btn.Disabled(func() bool { return st.loading || st.busy || !st.canPrepareFollowup(src) })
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
		kitSectionTitle(false, "交付与回执")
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
					ui.Text("已具备审查证据，可准备本机交付核验。").Style(p16DescStyle(c))
				})
				btn := kitButtonWith(false, kitBtnSecondary, "准备交付核验 · "+st.taskTitle(t.ID), func() {
					st.requestTaskDelivery(t)
				}, func() {
					ui.Text("准备交付核验")
				})
				btn.Disabled(func() bool { return st.loading || st.busy || !st.deliverAuthorized() })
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

			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, liveDeliveryStateTone(d.State))
						p16Title(st.taskTitle(d.TaskID), c)
						kitTag(false, liveDeliveryStateLabel(d.State))
						kitTag(false, liveDeliveryModeLabel(d.Mode))
					})
					ui.Text(fmt.Sprintf("第 %d 轮", d.Round)).Style(p16DescStyle(c))
					if d.Receipt != nil {
						ui.Text(fmt.Sprintf("%s核验 · 版本 %s · 依据：%s",
							liveReceiptRoleLabel(d.Receipt.VerifiedBy), d.Receipt.Version, d.Receipt.Evidence)).Style(p16DescStyle(c))
					}
					liveEventsSummary(c, "凭据摘要", d.Proof)
				})
				if d.State == "pending" {
					btn := kitButtonWith(false, kitBtnPrimary, "核对本机回执 · "+st.taskTitle(d.TaskID), func() {
						st.verifyDelivery(d)
					}, func() {
						ui.Text("核对本机回执")
					})
					btn.Disabled(func() bool { return st.loading || st.busy || !st.canVerifyDelivery(d) })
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
					for _, ch := range []string{"feedback", "manual", "directory"} {
						ch := ch
						kind := kitBtnGhost
						if st.nodeDlgChannel.Get() == ch {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, liveChannelLabel(ch), func() {
							if st.nodeDlgChannel.Peek() != ch {
								st.nodeDlgEnabled.Set(false)
							}
							st.nodeDlgChannel.Set(ch)
						})
					}
				})
			})
			ui.Text("仅在本机收集，不开启项目循环，不派单、不回访。").Style(p16DescStyle(c))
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
		panel.Label("录入反馈").Style(
			s.Width(s.Fill), s.MaxWidth(460), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
			ui.Text("录入本机反馈").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("反馈仅提交给本机 Mio 服务。本机收集节点不会自动派单或发送回复。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("目标节点", c)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true)).Children(func() {
					for _, n := range st.nodes {
						n := n
						if !st.canIngest(n) {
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
						kitButton(false, kind, liveFeedbackKindLabel(k), func() { st.ingestKind.Set(k) })
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("来源编号", c)
				in := kitInput(false, st.ingestSource, "例如：feedback-101")
				in.Label("来源编号")
				in.Style(s.Width(s.Fill))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("主题编号", c)
				in := kitInput(false, st.ingestSubject, "例如：layout")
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
