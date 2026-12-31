package main

// 节点、监听与模拟事件服务（#142）。
//
// 本文件把第 16 页的终端主机、连接状态、渠道开关和监听事件收拢成一个本地
// 模拟服务：
//   - 新增、编辑模拟主机后，同步每个项目终端的标签页（只同步标签与主机名，
//     不改屏幕内容、不保存终端输入）；
//   - 主机的连接状态区分未连接、已连接与已断开，支持连接、断开与重试，全部
//     只改内存/本地演示数据，不建立真实 SSH、PTY 或网络连接；
//   - GitHub 与网站渠道开关决定模拟事件是否被接收，项目监听暂停时不派单，
//     同一事件键重放只去重不重复派单，已归档项目和只读项目不派单、不越权；
//   - 状态挂在 App.Local("nodes.store")，首次初始化时通过 #130 的
//     RegisterWorkspaceExtension 注册一次（Key "nodes"），变更后 Touch 合并
//     落盘。密钥、真实主机地址、密码、凭据与终端输入不在保存范围内。
//
// 全部数据都是本地合成的模拟值，不连接真实模型、终端、文件、后端或网络。

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	nodesLocalKey     = "nodes.store"
	nodesExtKey       = "nodes"
	nodesStateVersion = 1

	// NodeConnIdle/Connected/Disconnected 是模拟主机的连接状态。
	NodeConnIdle         = "idle"
	NodeConnConnected    = "connected"
	NodeConnDisconnected = "disconnected"

	// NodeEventGitHub / NodeEventSite 是模拟事件的两种来源渠道。
	NodeEventGitHub = "github"
	NodeEventSite   = "site"

	// 模拟事件的接收/派发结果（执行状态）。
	NodeEventDispatched  = "dispatched"
	NodeEventDeduped     = "deduped"
	NodeEventPaused      = "paused"
	NodeEventChannelOff  = "channel_off"
	NodeEventArchived    = "archived"
	NodeEventReadOnly    = "read_only"
	NodeEventMissing     = "missing"
	NodeEventUnavailable = "unavailable"
	NodeEventFailed      = "failed"

	nodesEventLogMax        = 12
	nodesEventVisibleMax    = 6
	nodesEventDispatchedMax = 512

	// nodesTerminalLabelMax 与 project_tools.go 的终端标签长度上限一致；
	// 主机名拼接 nodesTerminalSuffix（6 个字符）后不得超过该上限。
	nodesTerminalLabelMax = 80
	nodesTerminalSuffix   = " · zsh"
	nodesHostNameMax      = nodesTerminalLabelMax - 6
	nodesHostDescMax      = 200
	nodesCloudAddrMax     = 120
)

// 以下正则只匹配明显凭据，配合普通说明放行（例如「密码仅输入 PTY，不落盘」）。
var (
	nodesURLUserInfoRe    = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://([^/\s?#@]*)@`)
	nodesSensitiveParamRe = regexp.MustCompile(`(?i)[?&#](?:access_?token|refresh_?token|auth_?token|id_?token|token|password|passwd|pwd|pass|secret|client_?secret|api_?key|apikey|access_?key|secret_?key|signature|sig|credential|credentials|authorization|session_?id|key)=[^&#\s]+`)
	nodesCredAssignRe     = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_])(?:access_?token|refresh_?token|auth_?token|id_?token|password|passwd|pwd|secret|client_?secret|api_?key|apikey|access_?key|secret_?key|authorization|passphrase|token)\s*[:=]\s*["']?[^\s,;"'<>]+`)
	nodesBearerRe         = regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[a-z0-9._~+/=-]{8,}`)
	nodesTokenShapeRe     = regexp.MustCompile(`(?i)(?:\bgh[pousr]_[a-z0-9]{20,}|\bgithub_pat_[a-z0-9_]{20,}|\bnpm_[a-z0-9]{30,}|\bAKIA[0-9A-Z]{16}|\bsk-[a-z0-9_-]{16,}|\bxox[baprs]-[a-z0-9-]{10,}|\beyJ[a-z0-9_-]{10,}\.eyJ[a-z0-9_-]{10,}\.[a-z0-9_-]{10,})`)
	nodesPrivateKeyRe     = regexp.MustCompile(`(?i)-----begin(?: [a-z0-9]+)? private key-----|private key-----|putty-user-key-file-|openssh-key-v1`)
)

// nodesContainsCredential 检测连接说明或示例地址中的明确凭据：带密码/令牌的
// URL 用户信息、敏感查询参数或片段、私钥块、Bearer/Basic 头和明显令牌形状。
// 普通说明文字（哪怕提到「密码」但不带值或凭据）保持放行。
func nodesContainsCredential(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if nodesPrivateKeyRe.MatchString(t) || nodesBearerRe.MatchString(t) || nodesTokenShapeRe.MatchString(t) ||
		nodesSensitiveParamRe.MatchString(t) || nodesCredAssignRe.MatchString(t) {
		return true
	}
	for _, m := range nodesURLUserInfoRe.FindAllStringSubmatch(t, -1) {
		if len(m) < 2 {
			continue
		}
		info := strings.ToLower(m[1])
		if strings.Contains(info, ":") || strings.Contains(info, "%3a") {
			return true
		}
		for _, key := range []string{"password", "passwd", "token", "secret", "apikey", "api_key", "credential", "passphrase"} {
			if strings.Contains(info, key) {
				return true
			}
		}
	}
	return false
}

// nodesEffectiveHostDesc 返回连接说明的规范值；留空时使用默认示例说明。
func nodesEffectiveHostDesc(raw string) string {
	desc := strings.TrimSpace(raw)
	if desc == "" {
		return "SSH 直连 · 本地示例节点"
	}
	return desc
}

// nodesHostNameProblem 是新增、编辑和加载前共用的节点名称校验；返回空串表示
// 通过。名称上限为 74 个字符，拼接「 · zsh」后不超过终端标签上限 80。
func nodesHostNameProblem(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "请输入节点名称"
	}
	if len([]rune(name)) > nodesHostNameMax {
		return fmt.Sprintf("节点名称不能超过 %d 个字符", nodesHostNameMax)
	}
	if nodesContainsCredential(name) {
		return "节点名称不能包含密码、令牌、私钥或带凭据的链接"
	}
	return ""
}

// nodesHostDescProblem 是连接说明的新增、编辑和加载前校验。
func nodesHostDescProblem(raw string) string {
	desc := nodesEffectiveHostDesc(raw)
	if len([]rune(desc)) > nodesHostDescMax {
		return fmt.Sprintf("连接说明不能超过 %d 个字符", nodesHostDescMax)
	}
	if nodesContainsCredential(desc) {
		return "连接说明不能包含密码、令牌、私钥或带凭据的链接"
	}
	return ""
}

// nodesCloudAddrProblem 是云端示例地址的新增、编辑和加载前校验。
func nodesCloudAddrProblem(raw string) string {
	addr := strings.TrimSpace(raw)
	if addr == "" {
		return "请输入示例节点地址"
	}
	if len([]rune(addr)) > nodesCloudAddrMax {
		return fmt.Sprintf("示例节点地址不能超过 %d 个字符", nodesCloudAddrMax)
	}
	if nodesContainsCredential(addr) {
		return "示例节点地址不能包含密码、令牌、私钥或带凭据的链接"
	}
	return ""
}

// p16Host 是一条本地模拟的独立终端主机（PTY）。字段只保存合成配置与模拟
// 状态，没有任何密码、私钥或真实地址字段。
type p16Host struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Desc       string `json:"desc"`
	CanTest    bool   `json:"canTest,omitempty"`
	Terminal   bool   `json:"terminal,omitempty"` // 是否在终端列表里对应一个独立终端标签
	TestResult string `json:"testResult,omitempty"`
	ConnState  string `json:"connState,omitempty"` // NodeConnIdle | NodeConnConnected | NodeConnDisconnected
}

// p16Event 是一次本地模拟的渠道事件及其派发结果。
type p16Event struct {
	Key       string `json:"key"`
	Source    string `json:"source"`
	Title     string `json:"title"`
	ProjectID string `json:"projectId,omitempty"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	Time      string `json:"time,omitempty"`
	Replay    bool   `json:"replay,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
}

// p16SeedHosts 是定稿 16 页的两条终端主机，文案与顺序保持一致。
func p16SeedHosts() []p16Host {
	return []p16Host{
		{
			ID:        "prod-srv",
			Name:      "prod-srv",
			Desc:      "SSH 直连 · 密码仅输入 PTY，不落盘、不进模型上下文",
			CanTest:   true,
			Terminal:  true,
			ConnState: NodeConnConnected,
		},
		{
			ID:        "local-pwsh",
			Name:      "local-pwsh",
			Desc:      "本机默认工作目录",
			ConnState: NodeConnIdle,
		},
	}
}

// p16State 是本页与节点/监听服务的本地模拟状态，切页与重启后保留。
type p16State struct {
	app          *App
	initializing bool
	loadErr      error

	hosts    []p16Host
	nextHost int
	version  *ui.Signal[int] // 主机列表、连接状态、诊断、事件与云端配置的刷新版本

	// 本机运行节点的诊断结论（空串表示还没点过「诊断」）。
	diag *ui.Signal[string]

	// 云端常驻节点的本地示例配置。
	cloudOpen  *ui.Signal[bool]
	cloudDraft *ui.Signal[string]
	cloudTried *ui.Signal[bool]
	cloudAddr  string
	cloudSaved bool

	// 外部渠道与事件监听开关。
	githubOn *ui.Signal[bool]
	siteOn   *ui.Signal[bool]
	notifyOn *ui.Signal[bool]

	// 监听事件模拟：目标项目、最近生成的事件、派发记录与去重集合。
	eventProject     string
	lastEventKey     string
	lastEventSource  string
	lastEventTitle   string
	lastEventProject string
	nextEvent        int
	events           []p16Event
	dispatched       map[string]bool

	// 终端主机添加 / 编辑弹层。
	edOpen  *ui.Signal[bool]
	edIndex int // -1 表示添加，否则是 hosts 的下标
	edName  *ui.Signal[string]
	edDesc  *ui.Signal[string]
	edTried *ui.Signal[bool]
}

// nodesSnapshot 是工作台存储里的节点/监听扩展结构。只包含本地模拟配置与
// 模拟事件记录，不含任何凭据、真实连接信息或终端输入。
type nodesSnapshot struct {
	Version          int        `json:"version"`
	Hosts            []p16Host  `json:"hosts"`
	NextHost         int        `json:"nextHost,omitempty"`
	Diag             string     `json:"diag,omitempty"`
	CloudAddr        string     `json:"cloudAddr,omitempty"`
	CloudSaved       bool       `json:"cloudSaved,omitempty"`
	GithubOn         bool       `json:"githubOn"`
	SiteOn           bool       `json:"siteOn"`
	NotifyOn         bool       `json:"notifyOn"`
	EventProject     string     `json:"eventProject,omitempty"`
	LastEventKey     string     `json:"lastEventKey,omitempty"`
	LastEventSource  string     `json:"lastEventSource,omitempty"`
	LastEventTitle   string     `json:"lastEventTitle,omitempty"`
	LastEventProject string     `json:"lastEventProject,omitempty"`
	NextEvent        int        `json:"nextEvent,omitempty"`
	Events           []p16Event `json:"events,omitempty"`
	Dispatched       []string   `json:"dispatched,omitempty"`
}

func newP16State(a *App) *p16State {
	st := &p16State{
		app:          a,
		hosts:        p16SeedHosts(),
		version:      ui.NewSignal(0),
		diag:         ui.NewSignal(""),
		cloudOpen:    ui.NewSignal(false),
		cloudDraft:   ui.NewSignal("cloud-node.demo.invalid"),
		cloudTried:   ui.NewSignal(false),
		cloudAddr:    "cloud-node.demo.invalid",
		githubOn:     ui.NewSignal(true),
		siteOn:       ui.NewSignal(false),
		notifyOn:     ui.NewSignal(true),
		eventProject: ContactBotID,
		dispatched:   map[string]bool{},
		edOpen:       ui.NewSignal(false),
		edIndex:      -1,
		edName:       ui.NewSignal(""),
		edDesc:       ui.NewSignal(""),
		edTried:      ui.NewSignal(false),
	}
	if a != nil {
		st.initializing = true
		err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: nodesExtKey,
			Save: func() (any, error) {
				return st.snapshot(), nil
			},
			Load: func(raw json.RawMessage) error {
				return st.restore(raw)
			},
			Reset: func() {
				st.resetDefaults()
			},
		})
		st.initializing = false
		if err != nil {
			st.loadErr = err
		}
	}
	return st
}

func p16StateOf(a *App) *p16State {
	if a == nil {
		return newP16State(nil)
	}
	if st, ok := a.Local(nodesLocalKey, func() any { return newP16State(a) }).(*p16State); ok && st != nil {
		return st
	}
	return newP16State(nil)
}

// nodesStoreIfPresent 只读取已初始化的节点服务，不触发首次创建。
func nodesStoreIfPresent(a *App) *p16State {
	if a == nil || a.locals == nil {
		return nil
	}
	if st, ok := a.locals[nodesLocalKey].(*p16State); ok && st != nil {
		return st
	}
	return nil
}

// snapshot 生成要落盘的本地模拟值；只取显式字段，不含弹层草稿或输入。
func (st *p16State) snapshot() nodesSnapshot {
	out := nodesSnapshot{
		Version:          nodesStateVersion,
		Hosts:            append([]p16Host(nil), st.hosts...),
		NextHost:         st.nextHost,
		Diag:             st.diag.Peek(),
		CloudAddr:        st.cloudAddr,
		CloudSaved:       st.cloudSaved,
		GithubOn:         st.githubOn.Peek(),
		SiteOn:           st.siteOn.Peek(),
		NotifyOn:         st.notifyOn.Peek(),
		EventProject:     st.eventProject,
		LastEventKey:     st.lastEventKey,
		LastEventSource:  st.lastEventSource,
		LastEventTitle:   st.lastEventTitle,
		LastEventProject: st.lastEventProject,
		NextEvent:        st.nextEvent,
		Events:           append([]p16Event(nil), st.events...),
	}
	if len(st.dispatched) > 0 {
		keys := make([]string, 0, len(st.dispatched))
		for k := range st.dispatched {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out.Dispatched = keys
	}
	return out
}

// validateNodesHost 规范化并校验一条模拟主机配置；与新增、编辑弹层使用同一
// 组长度与凭据规则，避免保存出加载时被拒绝的记录。
func validateNodesHost(h *p16Host, index int, seen map[string]bool) error {
	if h == nil {
		return fmt.Errorf("nodes: host %d invalid", index)
	}
	h.ID = strings.TrimSpace(h.ID)
	h.Name = strings.TrimSpace(h.Name)
	h.Desc = strings.TrimSpace(h.Desc)
	h.TestResult = strings.TrimSpace(h.TestResult)
	if h.ID == "" || len([]rune(h.ID)) > 80 || len([]rune(h.TestResult)) > 160 {
		return fmt.Errorf("nodes: host %d invalid", index)
	}
	if nodesHostNameProblem(h.Name) != "" {
		return fmt.Errorf("nodes: host %d name invalid", index)
	}
	if nodesHostDescProblem(h.Desc) != "" {
		return fmt.Errorf("nodes: host %d description invalid", index)
	}
	if h.Terminal && len([]rune(nodesTerminalLabel(*h))) > nodesTerminalLabelMax {
		return fmt.Errorf("nodes: host %d terminal label too long", index)
	}
	if seen[h.ID] {
		return fmt.Errorf("nodes: duplicate host %q", h.ID)
	}
	seen[h.ID] = true
	switch h.ConnState {
	case "":
		h.ConnState = NodeConnIdle
	case NodeConnIdle, NodeConnConnected, NodeConnDisconnected:
	default:
		return fmt.Errorf("nodes: host %q connection state %q invalid", h.ID, h.ConnState)
	}
	return nil
}

// restore 校验并恢复本地演示的节点/监听配置。格式不合法时返回错误，由 #130
// 工作台存储进入只读诊断，不覆盖原文件。
func (st *p16State) restore(raw json.RawMessage) error {
	var doc nodesSnapshot
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("nodes: decode: %w", err)
	}
	if doc.Version != nodesStateVersion {
		return fmt.Errorf("nodes: unsupported version %d", doc.Version)
	}
	if len(doc.Hosts) == 0 {
		return errors.New("nodes: hosts empty")
	}
	hosts := append([]p16Host(nil), doc.Hosts...)
	seen := map[string]bool{}
	for i := range hosts {
		if err := validateNodesHost(&hosts[i], i, seen); err != nil {
			return err
		}
	}
	if doc.NextHost < 0 || doc.NextEvent < 0 {
		return errors.New("nodes: negative counter")
	}
	if len(doc.Events) > nodesEventLogMax {
		return fmt.Errorf("nodes: too many events %d", len(doc.Events))
	}
	for i := range doc.Events {
		ev := &doc.Events[i]
		if strings.TrimSpace(ev.Key) == "" || len([]rune(ev.Key)) > 120 || len([]rune(ev.Title)) > 160 {
			return fmt.Errorf("nodes: event %d invalid", i)
		}
		switch ev.Source {
		case NodeEventGitHub, NodeEventSite:
		default:
			return fmt.Errorf("nodes: event %d source %q invalid", i, ev.Source)
		}
		switch ev.Status {
		case NodeEventDispatched, NodeEventDeduped, NodeEventPaused, NodeEventChannelOff, NodeEventArchived, NodeEventReadOnly, NodeEventMissing, NodeEventUnavailable, NodeEventFailed:
		default:
			return fmt.Errorf("nodes: event %d status %q invalid", i, ev.Status)
		}
		if err := validateNodesHostRef(ev); err != nil {
			return err
		}
	}
	if len(doc.Dispatched) > nodesEventDispatchedMax {
		return fmt.Errorf("nodes: too many dispatched keys %d", len(doc.Dispatched))
	}
	dispatched := map[string]bool{}
	for _, key := range doc.Dispatched {
		key = strings.TrimSpace(key)
		if key == "" || len([]rune(key)) > 120 {
			return errors.New("nodes: dispatched key invalid")
		}
		dispatched[key] = true
	}
	if doc.LastEventKey != "" {
		if strings.TrimSpace(doc.LastEventKey) == "" || len([]rune(doc.LastEventKey)) > 120 {
			return errors.New("nodes: last event key invalid")
		}
		if doc.LastEventSource != NodeEventGitHub && doc.LastEventSource != NodeEventSite {
			return fmt.Errorf("nodes: last event source %q invalid", doc.LastEventSource)
		}
		if len([]rune(doc.LastEventTitle)) > 160 {
			return errors.New("nodes: last event title too long")
		}
		if len([]rune(doc.LastEventProject)) > 80 {
			return errors.New("nodes: last event project too long")
		}
	}
	cloudAddr := strings.TrimSpace(doc.CloudAddr)
	if cloudAddr == "" {
		cloudAddr = "cloud-node.demo.invalid"
	}
	if nodesCloudAddrProblem(cloudAddr) != "" {
		return errors.New("nodes: cloud address invalid")
	}
	if len([]rune(doc.Diag)) > 200 {
		return errors.New("nodes: diagnose text too long")
	}

	// 校验全部通过后一次性应用，避免半截载入。
	st.hosts = hosts
	st.nextHost = doc.NextHost
	st.diag.Set(doc.Diag)
	st.cloudAddr = cloudAddr
	st.cloudSaved = doc.CloudSaved
	st.cloudDraft.Set(cloudAddr)
	st.cloudTried.Set(false)
	st.cloudOpen.Set(false)
	st.githubOn.Set(doc.GithubOn)
	st.siteOn.Set(doc.SiteOn)
	st.notifyOn.Set(doc.NotifyOn)
	st.eventProject = strings.TrimSpace(doc.EventProject)
	if st.eventProject == "" {
		st.eventProject = ContactBotID
	}
	st.lastEventKey = doc.LastEventKey
	st.lastEventSource = doc.LastEventSource
	st.lastEventTitle = doc.LastEventTitle
	st.lastEventProject = strings.TrimSpace(doc.LastEventProject)
	st.nextEvent = doc.NextEvent
	st.events = append([]p16Event(nil), doc.Events...)
	st.dispatched = dispatched
	if !st.initializing {
		st.version.Set(st.version.Peek() + 1)
	}
	return nil
}

func validateNodesHostRef(ev *p16Event) error {
	if len([]rune(ev.ProjectID)) > 80 || len([]rune(ev.Reason)) > 200 || len([]rune(ev.TaskID)) > 40 || len([]rune(ev.Time)) > 40 {
		return errors.New("nodes: event field too long")
	}
	return nil
}

// resetDefaults 恢复第 16 页和节点/监听服务的初始本地状态（工作台重置）。
func (st *p16State) resetDefaults() {
	st.hosts = p16SeedHosts()
	st.nextHost = 0
	st.diag.Set("")
	st.cloudAddr = "cloud-node.demo.invalid"
	st.cloudSaved = false
	st.cloudDraft.Set(st.cloudAddr)
	st.cloudTried.Set(false)
	st.cloudOpen.Set(false)
	st.githubOn.Set(true)
	st.siteOn.Set(false)
	st.notifyOn.Set(true)
	st.eventProject = ContactBotID
	st.lastEventKey = ""
	st.lastEventSource = ""
	st.lastEventTitle = ""
	st.lastEventProject = ""
	st.nextEvent = 0
	st.events = nil
	st.dispatched = map[string]bool{}
	st.edOpen.Set(false)
	st.edIndex = -1
	st.edName.Set("")
	st.edDesc.Set("")
	st.edTried.Set(false)
	if !st.initializing && st.version != nil {
		st.version.Set(st.version.Peek() + 1)
	}
}

// bump 递增版本，让主机列表、连接状态、诊断与事件在界面里刷新。
func (st *p16State) bump() {
	if st != nil && st.version != nil {
		st.version.Set(st.version.Peek() + 1)
	}
}

// changed 在修改本地状态后刷新界面并通知工作台存储合并落盘。
func (st *p16State) changed() {
	if st == nil {
		return
	}
	st.bump()
	if st.app != nil {
		_ = st.app.WorkspaceStore().Touch()
	}
}

// nodeConnLabel 返回连接状态的中文显示文字。
func nodeConnLabel(state string) string {
	switch state {
	case NodeConnConnected:
		return "已连接"
	case NodeConnDisconnected:
		return "已断开"
	default:
		return "未连接"
	}
}

// diagnose 只写本地示例诊断结果，不做任何真实探活。
func (st *p16State) diagnose() {
	st.diag.Set("诊断通过 · 本地回环 127.0.0.1:4173 响应正常，桥接插件 v1 可用（本地模拟）")
	st.changed()
}

// testHost 只更新该主机的本地示例测试结论，不建立真实连接。
func (st *p16State) testHost(i int) {
	if i < 0 || i >= len(st.hosts) {
		return
	}
	st.hosts[i].TestResult = "连接测试通过 · 本地模拟，未建立真实连接"
	st.changed()
}

func (st *p16State) setHostConn(i int, state string) bool {
	if i < 0 || i >= len(st.hosts) {
		return false
	}
	if st.hosts[i].ConnState == state {
		return false
	}
	st.hosts[i].ConnState = state
	st.changed()
	return true
}

// connectHost 模拟连接主机：只改连接状态，不建立真实 SSH 或 PTY。
func (st *p16State) connectHost(i int) bool { return st.setHostConn(i, NodeConnConnected) }

// disconnectHost 模拟断开主机：只改连接状态，不影响终端里的本地演示输出。
func (st *p16State) disconnectHost(i int) bool { return st.setHostConn(i, NodeConnDisconnected) }

// retryHost 模拟重试连接：从已断开状态重新连接到本地演示主机。
func (st *p16State) retryHost(i int) bool { return st.setHostConn(i, NodeConnConnected) }

// hostByID 返回主机的值副本与下标。
func (st *p16State) hostByID(id string) (p16Host, int) {
	for i := range st.hosts {
		if st.hosts[i].ID == id {
			return st.hosts[i], i
		}
	}
	return p16Host{}, -1
}

// p16OpenAdd 打开添加节点的空弹层。
func (st *p16State) openAdd() {
	st.edIndex = -1
	st.edName.Set("")
	st.edDesc.Set("")
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

// p16OpenEdit 打开终端主机编辑弹层，预填该主机当前的名称与说明。
func (st *p16State) openEdit(i int) {
	if i < 0 || i >= len(st.hosts) {
		return
	}
	h := st.hosts[i]
	st.edIndex = i
	st.edName.Set(h.Name)
	st.edDesc.Set(h.Desc)
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

// submitHost 校验并保存终端主机，随后同步各项目的模拟终端列表；校验失败时
// 保留弹层且不改动已有记录。
func (st *p16State) submitHost() {
	st.edTried.Set(true)
	name := strings.TrimSpace(st.edName.Peek())
	if nodesHostNameProblem(name) != "" {
		return
	}
	desc := nodesEffectiveHostDesc(st.edDesc.Peek())
	if nodesHostDescProblem(desc) != "" {
		return
	}
	if st.edIndex >= 0 && st.edIndex < len(st.hosts) {
		h := &st.hosts[st.edIndex]
		h.Name = name
		h.Desc = desc
		h.TestResult = ""
		h.ConnState = NodeConnIdle
	} else {
		st.nextHost++
		st.hosts = append(st.hosts, p16Host{
			ID:        fmt.Sprintf("host-%d", st.nextHost),
			Name:      name,
			Desc:      desc,
			CanTest:   true,
			Terminal:  true,
			ConnState: NodeConnIdle,
		})
	}
	st.edOpen.Set(false)
	st.changed()
	st.syncTerminals()
}

// openCloud 打开云端常驻节点的本地示例配置弹层。
func (st *p16State) openCloud() {
	st.cloudDraft.Set(st.cloudAddr)
	st.cloudTried.Set(false)
	st.cloudOpen.Set(true)
}

// submitCloud 保存云端节点的示例地址；校验失败时保留弹层且不改地址，只改
// 本地状态，不连接云端。
func (st *p16State) submitCloud() {
	st.cloudTried.Set(true)
	addr := strings.TrimSpace(st.cloudDraft.Peek())
	if nodesCloudAddrProblem(addr) != "" {
		return
	}
	st.cloudAddr = addr
	st.cloudSaved = true
	st.cloudOpen.Set(false)
	st.changed()
}

// syncTerminals 把当前模拟主机列表同步到各项目的终端列表。
func (st *p16State) syncTerminals() {
	if st == nil || st.app == nil {
		return
	}
	nodesSyncAllTerminals(st.app)
}

// ---------------------------------------------------------------------------
// 模拟事件监听与派发

// eventChannelOn 报告来源渠道当前是否开启。
func (st *p16State) eventChannelOn(source string) bool {
	switch source {
	case NodeEventGitHub:
		return st.githubOn.Peek()
	case NodeEventSite:
		return st.siteOn.Peek()
	default:
		return false
	}
}

// eventProjects 返回可供模拟派发的项目 Bot（包含已归档，方便演示不派单）。
func (st *p16State) eventProjects() []*Contact {
	if st == nil || st.app == nil {
		return nil
	}
	d := st.app.Demo()
	if d == nil {
		return nil
	}
	return d.AllProjectBots()
}

// selectedEventProject 返回当前选中的模拟派发目标项目。
func (st *p16State) selectedEventProject() *Contact {
	if st == nil || st.app == nil {
		return nil
	}
	d := st.app.Demo()
	if d == nil {
		return nil
	}
	if c := d.Contact(st.eventProject); c != nil && c.Kind == ContactKindBot && c.Profile != nil {
		return c
	}
	if bots := d.AllProjectBots(); len(bots) > 0 {
		return bots[0]
	}
	return nil
}

// cycleEventProject 在项目 Bot 之间切换模拟派发目标。
func (st *p16State) cycleEventProject() bool {
	bots := st.eventProjects()
	if len(bots) <= 1 {
		return false
	}
	cur := st.selectedEventProject()
	idx := 0
	for i, c := range bots {
		if cur != nil && c != nil && c.ID == cur.ID {
			idx = i
			break
		}
	}
	next := bots[(idx+1)%len(bots)]
	if next == nil {
		return false
	}
	st.eventProject = next.ID
	st.changed()
	return true
}

// toggleEventListenerPause 暂停或恢复目标项目的监听。
func (st *p16State) toggleEventListenerPause() bool {
	if st == nil || st.app == nil {
		return false
	}
	c := st.selectedEventProject()
	if c == nil || c.Profile == nil || c.Profile.Archived {
		return false
	}
	if _, err := st.app.Demo().ToggleProjectListener(c.ID); err != nil {
		return false
	}
	st.changed()
	return true
}

// nodesEventDispatchKey 是去重集合里带稳定项目与事件标识的键。
func nodesEventDispatchKey(projectID, eventKey string) string {
	return strings.TrimSpace(projectID) + "|" + strings.TrimSpace(eventKey)
}

// nodesEventRequestKey 是用 #140 交办入口建单时提交给 RequestKey 的稳定标识；
// DelegateChat 会再加上来源监听会话与项目前缀，确保跨项目和跨重启一致。
func nodesEventRequestKey(projectID, eventKey string) string {
	return "node-event:" + strings.TrimSpace(projectID) + ":" + strings.TrimSpace(eventKey)
}

// simulateEvent 生成一条新的本地合成事件并走接收/派发判定。生成时就固定目标
// 项目和事件键，重放沿用同一组稳定标识。
func (st *p16State) simulateEvent(source string) bool {
	if source != NodeEventGitHub && source != NodeEventSite {
		return false
	}
	st.nextEvent++
	var key, title string
	if source == NodeEventGitHub {
		key = fmt.Sprintf("github:evt-%d", st.nextEvent)
		title = fmt.Sprintf("GitHub 模拟事件 · Issue #%d 新反馈", st.nextEvent)
	} else {
		key = fmt.Sprintf("site:evt-%d", st.nextEvent)
		title = fmt.Sprintf("网站模拟反馈 · 工单 %d", st.nextEvent)
	}
	projectID := ""
	if c := st.selectedEventProject(); c != nil {
		projectID = c.ID
	}
	st.lastEventKey = key
	st.lastEventSource = source
	st.lastEventTitle = title
	st.lastEventProject = projectID
	ev := p16Event{Key: key, Source: source, Title: title, ProjectID: projectID, Time: "刚刚"}
	st.handleEvent(ev)
	return true
}

// replayLastEvent 用同一事件键和目标项目重放最近生成的事件，用来验证去重与暂停恢复。
func (st *p16State) replayLastEvent() bool {
	if st.lastEventKey == "" || st.lastEventSource == "" {
		return false
	}
	ev := p16Event{
		Key:       st.lastEventKey,
		Source:    st.lastEventSource,
		Title:     st.lastEventTitle,
		ProjectID: st.lastEventProject,
		Time:      "刚刚",
		Replay:    true,
	}
	st.handleEvent(ev)
	return true
}

// nodesDispatchOutcome 是向 #140 交办入口派发一次模拟事件的结果；只有真实
// 返回任务编号才视为成功。
type nodesDispatchOutcome struct {
	created bool
	deduped bool
	taskID  string
	err     error
}

// nodesEventTaskID 按稳定项目和事件请求键在读模型中查找已建任务编号。
func nodesEventTaskID(a *App, projectID, eventKey string) string {
	if a == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(eventKey) == "" {
		return ""
	}
	suffix := "|" + nodesEventRequestKey(projectID, eventKey)
	for _, b := range a.ProjectTaskBindings(projectID) {
		if b != nil && strings.HasSuffix(b.RequestKey, suffix) {
			return b.TaskID
		}
	}
	return ""
}

// handleEvent 按渠道开关、项目归档/暂停/只读和去重集合判定模拟事件结果。
// 只有 #140 交办入口真实创建或确认同键任务时才记录为已派发，失败不误报。
func (st *p16State) handleEvent(ev p16Event) p16Event {
	if st.dispatched == nil {
		st.dispatched = map[string]bool{}
	}
	if ev.ProjectID == "" {
		if c := st.selectedEventProject(); c != nil {
			ev.ProjectID = c.ID
		}
	}
	var project *Contact
	var d *Demo
	if st.app != nil && st.app.Demo() != nil {
		d = st.app.Demo()
		if c := d.Contact(ev.ProjectID); c != nil {
			project = c
		}
	}
	dispatchKey := nodesEventDispatchKey(ev.ProjectID, ev.Key)
	set := func(status, reason string) {
		ev.Status = status
		ev.Reason = reason
	}
	switch {
	case !st.eventChannelOn(ev.Source):
		set(NodeEventChannelOff, "渠道已关闭，未接收该事件（本地模拟）")
	case project == nil || project.Kind != ContactKindBot || project.Profile == nil:
		set(NodeEventMissing, "目标项目不存在，未派单")
	case st.dispatched[dispatchKey] || st.dispatched[ev.Key]:
		ev.TaskID = nodesEventTaskID(st.app, ev.ProjectID, ev.Key)
		set(NodeEventDeduped, "同一项目与事件键已派单过，去重不重复建单")
	case project.Profile.Archived:
		set(NodeEventArchived, "项目已归档，不派单")
	case project.Profile.ListenerPaused:
		set(NodeEventPaused, "项目监听已暂停，不派单；恢复后可重放同一事件")
	case d == nil || !d.ProjectCanEditSource(project.ID):
		set(NodeEventReadOnly, "项目仅允许只读，不派单，避免越权改动源码")
	default:
		out := st.dispatchEvent(project, &ev)
		switch {
		case out.created:
			ev.TaskID = out.taskID
			st.dispatched[dispatchKey] = true
			set(NodeEventDispatched, "已按事件键创建模拟任务并回报到项目监听会话（本地模拟）")
		case out.deduped:
			ev.TaskID = out.taskID
			st.dispatched[dispatchKey] = true
			set(NodeEventDeduped, "同一项目与事件键已建单，去重不重复建单")
		default:
			reason := "派单失败，未创建任务"
			if out.err != nil && strings.TrimSpace(out.err.Error()) != "" {
				reason += "：" + out.err.Error()
			}
			if len([]rune(reason)) > 200 {
				reason = string([]rune(reason)[:199]) + "…"
			}
			set(NodeEventFailed, reason)
		}
	}
	st.events = append([]p16Event{ev}, st.events...)
	if len(st.events) > nodesEventLogMax {
		st.events = st.events[:nodesEventLogMax]
	}
	if len(st.dispatched) > nodesEventDispatchedMax {
		// 去重集合有界：超过上限时删去最早键，避免本地文件无限增长。
		keys := make([]string, 0, len(st.dispatched))
		for k := range st.dispatched {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for len(keys) > nodesEventDispatchedMax {
			delete(st.dispatched, keys[0])
			keys = keys[1:]
		}
	}
	st.changed()
	return ev
}

// dispatchEvent 通过 #140 的 DelegateChat 入口按稳定项目和事件键建单。
// 只写本地模拟状态：不创建真实任务、不连接真实渠道、不改源码；返回失败时
// 调用方不能记为已派发。
func (st *p16State) dispatchEvent(project *Contact, ev *p16Event) nodesDispatchOutcome {
	if st == nil || st.app == nil || project == nil || ev == nil || ev.Key == "" {
		return nodesDispatchOutcome{err: errors.New("本地演示状态不可用")}
	}
	d := st.app.Demo()
	if d == nil || project.Profile == nil || project.Kind != ContactKindBot {
		return nodesDispatchOutcome{err: errors.New("目标项目不存在")}
	}
	if d.ProjectArchived(project.ID) {
		return nodesDispatchOutcome{err: errors.New("项目已归档")}
	}
	if !d.ProjectCanEditSource(project.ID) {
		return nodesDispatchOutcome{err: errors.New("项目仅允许只读")}
	}
	listener, err := nodesEnsureListenerSession(st.app, project.ID)
	if err != nil || listener == nil {
		if err == nil {
			err = errors.New("无法准备项目监听会话")
		}
		return nodesDispatchOutcome{err: err}
	}
	scene := delegateSceneFor(st.app)
	if scene == nil {
		return nodesDispatchOutcome{err: errors.New("交办场景不可用")}
	}
	text := "本地模拟监听事件：" + ev.Title + "（事件键 " + ev.Key + "，未连接真实渠道）"
	res, err := scene.DelegateChat(DelegateChatRequest{
		SessionID:  listener.ID,
		ProjectID:  project.ID,
		RequestKey: nodesEventRequestKey(project.ID, ev.Key),
		Title:      ev.Title,
		Text:       text,
		Criteria: []string{
			"核对本地模拟事件 " + ev.Key + " 并保持项目隔离",
			"派发与回报可追溯且不连接真实渠道",
		},
	})
	if err != nil {
		return nodesDispatchOutcome{err: err}
	}
	if res == nil {
		return nodesDispatchOutcome{err: errors.New("交办入口未返回结果")}
	}
	taskID := ""
	if res.Task != nil {
		taskID = res.Task.ID
	} else if res.Binding != nil {
		taskID = res.Binding.TaskID
	}
	if strings.TrimSpace(taskID) == "" {
		return nodesDispatchOutcome{err: errors.New("交办入口未创建任务")}
	}
	if b, ok := st.app.TaskBinding(taskID); !ok || b == nil {
		return nodesDispatchOutcome{err: errors.New("交办入口缺少任务绑定")}
	} else if b.ProjectID != project.ID {
		return nodesDispatchOutcome{err: errors.New("任务绑定项目不一致")}
	}
	if projID := d.TaskProjectID(taskID); projID != project.ID {
		if projID == "" {
			return nodesDispatchOutcome{err: errors.New("任务归属项目缺失")}
		}
		return nodesDispatchOutcome{err: errors.New("任务归属项目不一致")}
	}
	if res.Created {
		return nodesDispatchOutcome{created: true, taskID: taskID}
	}
	if res.Deduped {
		return nodesDispatchOutcome{deduped: true, taskID: taskID}
	}
	return nodesDispatchOutcome{err: errors.New("交办入口未返回新建或去重结果")}
}

func nodesEnsureListenerSession(a *App, projectID string) (*Session, error) {
	if a == nil || a.Demo() == nil {
		return nil, errors.New("演示状态不可用")
	}
	d := a.Demo()
	for _, sess := range d.ActiveSessionsByRole(projectID, RoleListener) {
		if sess != nil && !sess.Archived && !sessionProjectArchived(d, sess) {
			return sess, nil
		}
	}
	return createProjectRoleSession(a, projectID, RoleListener)
}

// nodeEventSourceIcon 返回事件来源的图标名。
func nodeEventSourceIcon(source string) string {
	if source == NodeEventSite {
		return "globe"
	}
	return "git-branch"
}

// nodeEventStatusLabel 返回模拟事件执行状态的中文标签。
func nodeEventStatusLabel(status string) string {
	switch status {
	case NodeEventDispatched:
		return "已派发"
	case NodeEventDeduped:
		return "已去重"
	case NodeEventPaused:
		return "监听暂停 · 未派单"
	case NodeEventChannelOff:
		return "渠道关闭 · 未接收"
	case NodeEventArchived:
		return "项目已归档 · 未派单"
	case NodeEventReadOnly:
		return "只读项目 · 拒绝派单"
	case NodeEventMissing:
		return "项目不存在 · 未派单"
	case NodeEventUnavailable:
		return "演示状态不可用 · 未派单"
	case NodeEventFailed:
		return "派单失败 · 未派发"
	default:
		return "未派单"
	}
}

// nodeEventStatusTone 返回事件状态对应的语义色。
func nodeEventStatusTone(status string) kitTone {
	switch status {
	case NodeEventDispatched:
		return kitToneOK
	case NodeEventPaused, NodeEventChannelOff:
		return kitToneWarn
	case NodeEventArchived, NodeEventReadOnly, NodeEventMissing, NodeEventUnavailable, NodeEventFailed:
		return kitToneErr
	default:
		return kitToneNeutral
	}
}

// ---------------------------------------------------------------------------
// 终端列表同步（page 16 主机配置 ↔ page 09 各项目终端标签）

func nodesTerminalLabel(host p16Host) string {
	name := strings.TrimSpace(host.Name)
	if name == "" {
		name = host.ID
	}
	label := name + nodesTerminalSuffix
	if len([]rune(label)) > nodesTerminalLabelMax {
		label = string([]rune(label)[:nodesTerminalLabelMax])
	}
	return label
}

func nodesSyncTerminalState(ns *p16State, st *p09State, bump bool) bool {
	if ns == nil || st == nil {
		return false
	}
	changed := false
	for _, h := range ns.hosts {
		if !h.Terminal {
			continue
		}
		label := nodesTerminalLabel(h)
		found := false
		for _, t := range st.terms {
			if t == nil {
				continue
			}
			if t.hostID == h.ID || (t.hostID == "" && h.ID == "prod-srv" && t.id == "term-prod") {
				t.hostID = h.ID
				if t.label != label {
					t.label = label
					changed = true
				}
				found = true
			}
		}
		if !found && len(st.terms) < p09MaxTerms {
			st.terms = append(st.terms, &p09Term{
				id:     "term-host-" + h.ID,
				label:  label,
				hostID: h.ID,
				user:   "demo@local",
				path:   "~/app",
				mode:   p09ModePrompt,
			})
			changed = true
		}
	}
	if changed && bump && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
	return changed
}

func nodesSyncToolSnapshot(ns *p16State, snap *projectToolSnapshot) bool {
	if ns == nil || snap == nil || snap.Terminal == nil {
		return false
	}
	t := snap.Terminal
	changed := false
	for _, h := range ns.hosts {
		if !h.Terminal {
			continue
		}
		label := nodesTerminalLabel(h)
		found := false
		for i := range t.Tabs {
			tab := &t.Tabs[i]
			if tab.HostID == h.ID || (tab.HostID == "" && tab.ID == "term-prod" && h.ID == "prod-srv") {
				tab.HostID = h.ID
				if tab.Label != label {
					tab.Label = label
					changed = true
				}
				found = true
			}
		}
		if !found && len(t.Tabs) < p09MaxTerms {
			t.Tabs = append(t.Tabs, p09TerminalTabSnapshot{
				ID:     "term-host-" + h.ID,
				Label:  label,
				User:   "demo@local",
				Path:   "~/app",
				HostID: h.ID,
			})
			changed = true
		}
	}
	return changed
}

// nodesSyncAllTerminals 把模拟主机列表同步到各项目已创建或待恢复的终端列表。
func nodesSyncAllTerminals(a *App) {
	if a == nil || a.locals == nil {
		return
	}
	ns := nodesStoreIfPresent(a)
	if ns == nil {
		return
	}
	pts, _ := a.locals[projectToolsLocalKey].(*ProjectToolsStore)
	if pts == nil {
		return
	}
	changed := false
	for id, snap := range pts.pending {
		if nodesSyncToolSnapshot(ns, &snap) {
			pts.pending[id] = snap
			changed = true
		}
	}
	for _, pst := range pts.projects {
		if pst == nil || pst.terminal == nil {
			continue
		}
		if nodesSyncTerminalState(ns, pst.terminal, true) {
			changed = true
		}
	}
	if changed {
		pts.bump()
		_ = pts.Touch()
	}
}

// newP09StateForProject 创建一个项目的初始终端现场，并带上当前模拟主机标签。
func newP09StateForProject(a *App, onChange func()) *p09State {
	st := newP09StateWith(nil, onChange)
	if ns := nodesStoreIfPresent(a); ns != nil {
		nodesSyncTerminalState(ns, st, false)
	}
	return st
}

// p09TermHost 返回终端标签当前绑定的模拟主机；本地新建终端没有主机。
func p09TermHost(a *App, term *p09Term) (p16Host, bool) {
	if a == nil || term == nil {
		return p16Host{}, false
	}
	ns := nodesStoreIfPresent(a)
	if ns == nil {
		return p16Host{}, false
	}
	hostID := term.hostID
	if hostID == "" && term.id == "term-prod" {
		hostID = "prod-srv"
	}
	if hostID == "" {
		return p16Host{}, false
	}
	h, idx := ns.hostByID(hostID)
	if idx < 0 {
		return p16Host{}, false
	}
	return h, true
}

// p09NodeVersion 返回节点服务的版本信号，供第 9 页订阅连接状态变化。
func p09NodeVersion(a *App) *ui.Signal[int] {
	if ns := nodesStoreIfPresent(a); ns != nil && ns.version != nil {
		return ns.version
	}
	return nil
}
