package main

// 会话标签、独立草稿附属状态与本地工作台持久化（#139）。
//
// 一个 App 内只有一个 SessionWorkspace（a.Local("session.workspace.store")），首次
// 初始化时向 #130 的本地演示工作台存储注册一次 JSON 扩展（不在每次绘制时
// 注册）。它把会话标签与每个会话的附属状态关联到稳定 Session.ID：
//
//   - 标签：已打开标签顺序、最近关闭列表和当前活动标签；支持新建、切换、
//     关闭、恢复，关闭/切换不删除会话、消息、草稿或附属状态。
//   - 草稿：沿用 Demo 的 Session.Draft（随 Demo 导出字段持久化），按会话 ID
//     隔离，切换、改名、归档/恢复和重启都不清空、不串话。
//   - 附件、滚动和未读：本扩展的附属状态（只接受合成附件样例、有限非负滚动
//     偏移和非负未读计数），修改后立即 Touch() 通知 #130 合并落盘。
//   - 历史关联：原始 144 条历史通过 Demo.EnsureHistorySession 按原始条目 ID
//     建立独立会话；用户新建会话生成 hc-<sessionID> 历史条目；改名、归档、
//     恢复和删除围绕同一稳定会话 ID 更新历史与标签。
//
// 仅保存本地模拟值：附件只允许 composerSamples 中的合成文件，不保存真实
// 凭据、终端输入、文件内容或网络数据。NewApp/测试/-capture 初始化为内存
// 存储；普通启动由 #130 按 MIO_DEMO_PATH 或配置目录挂载独立文件。

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	sessionWorkspaceExtKey   = "sessionWorkspace"
	sessionWorkspaceLocalKey = "session.workspace.store"
	sessionWorkspaceVersion  = 1
)

// ChatAttachment 是一个本地模拟附件（只记账合成样例的名字与大小说明）。
type ChatAttachment struct {
	Name string `json:"name"`
	Meta string `json:"meta"`
}

// sessionChatMeta 是一个会话的非草稿附属状态。
type sessionChatMeta struct {
	Attachments []ChatAttachment `json:"attachments,omitempty"`
	Scroll      float64          `json:"scroll,omitempty"`
	Unread      int              `json:"unread,omitempty"`
}

type sessionWorkspaceSnapshot struct {
	Version int                         `json:"version"`
	Open    []string                    `json:"open"`
	Closed  []string                    `json:"closed,omitempty"`
	Active  string                      `json:"active,omitempty"`
	Meta    map[string]*sessionChatMeta `json:"meta,omitempty"`
}

// SessionWorkspace 是一个 App 的会话标签与聊天附属状态。
type SessionWorkspace struct {
	app *App
	rev *ui.Signal[uint64]

	open    []string
	closed  []string
	active  string
	meta    map[string]*sessionChatMeta
	scrolls map[string]*ui.ScrollState

	initializing bool
	loadErr      error
}

// ChatAttachmentByName 返回 composerSamples 里的合成附件；未知名称返回 false。
func ChatAttachmentByName(name string) (ChatAttachment, bool) {
	for _, sample := range composerSamples {
		if sample.Name == name {
			return ChatAttachment{Name: sample.Name, Meta: sample.Meta}, true
		}
	}
	return ChatAttachment{}, false
}

// composerAttachmentsFromWorkspace converts saved synthetic attachments for the
// shared composer; only the same local samples can exist in workspace state.
func composerAttachmentsFromWorkspace(atts []ChatAttachment) []composerAttachment {
	if len(atts) == 0 {
		return nil
	}
	out := make([]composerAttachment, 0, len(atts))
	for _, at := range atts {
		out = append(out, composerAttachment{Name: at.Name, Meta: at.Meta})
	}
	return out
}

func validChatAttachment(at ChatAttachment) bool {
	for _, sample := range composerSamples {
		if sample.Name == at.Name && sample.Meta == at.Meta {
			return true
		}
	}
	return false
}

func cloneSessionChatMeta(m *sessionChatMeta) *sessionChatMeta {
	if m == nil {
		return nil
	}
	c := &sessionChatMeta{Scroll: m.Scroll, Unread: m.Unread}
	if len(m.Attachments) > 0 {
		c.Attachments = append([]ChatAttachment(nil), m.Attachments...)
	}
	return c
}

func (m *sessionChatMeta) empty() bool {
	return m == nil || (len(m.Attachments) == 0 && m.Scroll == 0 && m.Unread == 0)
}

func sessionWorkspaceContains(list []string, id string) bool {
	for _, have := range list {
		if have == id {
			return true
		}
	}
	return false
}

// sortOpen 让打开标签保持 Demo.Sessions 的稳定顺序；恢复或经侧栏重新打开
// 的标签回到原位置，关闭活动标签时相邻标签仍与设计顺序一致。
func (w *SessionWorkspace) sortOpen() {
	d := w.demo()
	if d == nil {
		return
	}
	order := make(map[string]int, len(d.Sessions))
	for i, sess := range d.Sessions {
		if sess != nil {
			order[sess.ID] = i
		}
	}
	sort.SliceStable(w.open, func(i, j int) bool {
		oi, oki := order[w.open[i]]
		oj, okj := order[w.open[j]]
		if oki && okj {
			return oi < oj
		}
		if oki != okj {
			return oki
		}
		return false
	})
}

func sessionWorkspaceRemove(list []string, id string) []string {
	out := make([]string, 0, len(list))
	for _, have := range list {
		if have != id {
			out = append(out, have)
		}
	}
	return out
}

// sessionWorkspaceFor 返回当前 App 的会话工作区；首次调用时初始化并注册一次
// 工作台扩展，不在绘制或查询时重复注册。
func sessionWorkspaceFor(a *App) *SessionWorkspace {
	if a == nil {
		return newSessionWorkspace(nil)
	}
	if w, ok := a.Local(sessionWorkspaceLocalKey, func() any {
		return newSessionWorkspace(a)
	}).(*SessionWorkspace); ok && w != nil {
		return w
	}
	return newSessionWorkspace(a)
}

func newSessionWorkspace(a *App) *SessionWorkspace {
	w := &SessionWorkspace{
		app:     a,
		rev:     ui.NewSignal(uint64(0)),
		meta:    map[string]*sessionChatMeta{},
		scrolls: map[string]*ui.ScrollState{},
	}
	w.initializing = true
	if a != nil {
		if d := a.Demo(); d != nil {
			w.open, w.active = defaultSessionWorkspaceState(d)
		} else {
			w.applyFixedDefaults()
		}
		err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: sessionWorkspaceExtKey,
			Save: func() (any, error) {
				return w.snapshot(), nil
			},
			Load: func(raw json.RawMessage) error {
				return w.restore(raw)
			},
			Reset: func() {
				w.resetDefaults()
			},
		})
		if err != nil {
			w.loadErr = err
		}
	} else {
		w.applyFixedDefaults()
	}
	w.initializing = false
	return w
}

// Version 是会话工作区状态的变更信号；界面绑定读取它即可跟随标签、未读、
// 附件和滚动状态变化重绘。
func (w *SessionWorkspace) Version() *ui.Signal[uint64] {
	if w == nil || w.rev == nil {
		return ui.NewSignal(uint64(0))
	}
	return w.rev
}

func (w *SessionWorkspace) touch() {
	if w == nil {
		return
	}
	if w.rev != nil && !w.initializing {
		w.rev.Set(w.rev.Peek() + 1)
	}
	if w.app != nil {
		_ = w.app.WorkspaceStore().Touch()
	}
}

func (w *SessionWorkspace) demo() *Demo {
	if w == nil || w.app == nil {
		return nil
	}
	return w.app.Demo()
}

func (w *SessionWorkspace) sessionExists(id string) *Session {
	d := w.demo()
	if d == nil || strings.TrimSpace(id) == "" {
		return nil
	}
	return d.Session(id)
}

func (w *SessionWorkspace) sessionVisible(id string) *Session {
	d := w.demo()
	s := w.sessionExists(id)
	if d == nil || s == nil || s.Archived || sessionProjectArchived(d, s) {
		return nil
	}
	return s
}

func defaultSessionWorkspaceState(d *Demo) ([]string, string) {
	if d == nil {
		return []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview}, SessionMioMain
	}
	open := make([]string, 0, len(d.Sessions))
	seen := map[string]bool{}
	for _, s := range d.Tabs() {
		if s == nil || s.ID == "" || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		open = append(open, s.ID)
	}
	if len(open) == 0 {
		return []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview}, SessionMioMain
	}
	active := d.SessionID
	if !sessionWorkspaceContains(open, active) {
		active = open[0]
	}
	return open, active
}

func (w *SessionWorkspace) applyFixedDefaults() {
	w.open = []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview}
	w.closed = nil
	w.active = SessionMioMain
	w.meta = map[string]*sessionChatMeta{}
}

func (w *SessionWorkspace) resetDefaults() {
	for _, st := range w.scrolls {
		if st != nil {
			st.ScrollTo(0, 0)
		}
	}
	w.scrolls = map[string]*ui.ScrollState{}
	w.applyFixedDefaults()
	if !w.initializing {
		w.touch()
	}
}

func (w *SessionWorkspace) snapshot() sessionWorkspaceSnapshot {
	out := sessionWorkspaceSnapshot{
		Version: sessionWorkspaceVersion,
		Open:    append([]string(nil), w.open...),
		Active:  w.active,
	}
	if len(w.closed) > 0 {
		out.Closed = append([]string(nil), w.closed...)
	}
	if len(w.meta) > 0 {
		meta := make(map[string]*sessionChatMeta, len(w.meta))
		for id, m := range w.meta {
			if m == nil || m.empty() {
				continue
			}
			meta[id] = cloneSessionChatMeta(m)
		}
		if len(meta) > 0 {
			out.Meta = meta
		}
	}
	return out
}

func (w *SessionWorkspace) restore(raw json.RawMessage) error {
	var doc sessionWorkspaceSnapshot
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("session workspace: invalid JSON: %w", err)
	}
	if doc.Version != sessionWorkspaceVersion {
		return fmt.Errorf("session workspace: unsupported version %d", doc.Version)
	}
	seen := map[string]bool{}
	open := make([]string, 0, len(doc.Open))
	for _, id := range doc.Open {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("session workspace: empty open session id")
		}
		if seen[id] {
			return fmt.Errorf("session workspace: duplicate session %q", id)
		}
		seen[id] = true
		if w.sessionVisible(id) != nil {
			open = append(open, id)
		}
	}
	closed := make([]string, 0, len(doc.Closed))
	for _, id := range doc.Closed {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("session workspace: empty closed session id")
		}
		if seen[id] {
			return fmt.Errorf("session workspace: duplicate session %q", id)
		}
		seen[id] = true
		if w.sessionExists(id) != nil {
			closed = append(closed, id)
		}
	}
	meta := map[string]*sessionChatMeta{}
	for id, m := range doc.Meta {
		id = strings.TrimSpace(id)
		if id == "" || m == nil {
			continue
		}
		if math.IsNaN(m.Scroll) || math.IsInf(m.Scroll, 0) || m.Scroll < 0 {
			return fmt.Errorf("session workspace: invalid scroll offset for %q", id)
		}
		if m.Unread < 0 {
			return fmt.Errorf("session workspace: invalid unread count for %q", id)
		}
		cp := &sessionChatMeta{Scroll: m.Scroll, Unread: m.Unread}
		attSeen := map[string]bool{}
		for _, at := range m.Attachments {
			if !validChatAttachment(at) {
				return fmt.Errorf("session workspace: unsupported attachment %q", at.Name)
			}
			if attSeen[at.Name] {
				continue
			}
			attSeen[at.Name] = true
			cp.Attachments = append(cp.Attachments, at)
		}
		if w.sessionExists(id) != nil && !cp.empty() {
			meta[id] = cp
		}
	}
	active := strings.TrimSpace(doc.Active)
	if len(open) == 0 {
		open, active = defaultSessionWorkspaceState(w.demo())
	} else if !sessionWorkspaceContains(open, active) {
		active = ""
		if d := w.demo(); d != nil && sessionWorkspaceContains(open, d.SessionID) {
			active = d.SessionID
		}
		if active == "" {
			active = open[0]
		}
	}
	w.open = open
	w.closed = closed
	w.active = active
	w.meta = meta
	if !w.initializing {
		w.touch()
	}
	return nil
}

// ---------------------------------------------------------------------------
// 标签查询

// OpenSessionIDs 返回当前可见的已打开标签会话 ID（按打开顺序）。
func (w *SessionWorkspace) OpenSessionIDs() []string {
	if w == nil {
		return nil
	}
	out := make([]string, 0, len(w.open))
	for _, id := range w.open {
		if w.sessionVisible(id) != nil {
			out = append(out, id)
		}
	}
	return out
}

// OpenTabs 返回当前可见的已打开标签会话。
func (w *SessionWorkspace) OpenTabs() []*Session {
	if w == nil {
		return nil
	}
	out := make([]*Session, 0, len(w.open))
	for _, id := range w.open {
		if s := w.sessionVisible(id); s != nil {
			out = append(out, s)
		}
	}
	return out
}

// ClosedSessionIDs 返回最近关闭列表（旧→新）。
func (w *SessionWorkspace) ClosedSessionIDs() []string {
	if w == nil {
		return nil
	}
	out := make([]string, 0, len(w.closed))
	for _, id := range w.closed {
		if w.sessionVisible(id) != nil {
			out = append(out, id)
		}
	}
	return out
}

// ClosedTabs 返回最近关闭列表里仍可见的会话（旧→新）。
func (w *SessionWorkspace) ClosedTabs() []*Session {
	if w == nil {
		return nil
	}
	out := make([]*Session, 0, len(w.closed))
	for _, id := range w.closed {
		if s := w.sessionVisible(id); s != nil {
			out = append(out, s)
		}
	}
	return out
}

// HasOpenTab 报告会话当前是否有打开的标签。
func (w *SessionWorkspace) HasOpenTab(sessionID string) bool {
	if w == nil {
		return false
	}
	return sessionWorkspaceContains(w.open, sessionID) && w.sessionVisible(sessionID) != nil
}

// ActiveSessionID 返回当前活动标签；失效时回退到第一个可见标签或 Demo 当前会话。
func (w *SessionWorkspace) ActiveSessionID() string {
	if w == nil {
		return ""
	}
	if sessionWorkspaceContains(w.open, w.active) && w.sessionVisible(w.active) != nil {
		return w.active
	}
	for _, id := range w.open {
		if w.sessionVisible(id) != nil {
			return id
		}
	}
	if d := w.demo(); d != nil {
		if w.sessionVisible(d.SessionID) != nil {
			return d.SessionID
		}
		if s := d.ActiveSession(); s != nil && w.sessionVisible(s.ID) != nil {
			return s.ID
		}
	}
	return ""
}

func (w *SessionWorkspace) neighborAfterRemoval(idx int) string {
	if idx < 0 {
		idx = 0
	}
	for i := idx; i < len(w.open); i++ {
		if w.sessionVisible(w.open[i]) != nil {
			return w.open[i]
		}
	}
	for i := idx - 1; i >= 0; i-- {
		if w.sessionVisible(w.open[i]) != nil {
			return w.open[i]
		}
	}
	if d := w.demo(); d != nil {
		if w.sessionVisible(d.SessionID) != nil {
			return d.SessionID
		}
		if w.sessionVisible(SessionMioMain) != nil {
			return SessionMioMain
		}
		if s := d.ActiveSession(); s != nil && w.sessionVisible(s.ID) != nil {
			return s.ID
		}
	}
	return ""
}

func (w *SessionWorkspace) syncDemoActive() {
	d := w.demo()
	if d == nil {
		return
	}
	active := w.ActiveSessionID()
	if active == "" {
		return
	}
	w.active = active
	if w.sessionVisible(active) != nil && (d.SessionID != active || d.Nav != NavChat || d.TaskID != "") {
		_ = d.OpenSession(active)
	}
}

// NoteActiveSession 同步由路由或侧栏打开的活动会话：把该会话放进打开标签、
// 移出最近关闭并清除未读。它不重复调用 Demo.OpenSession，供统一会话入口与
// 页面样例路由在 Demo 已切换后调用。
func (w *SessionWorkspace) NoteActiveSession(sessionID string) {
	if w == nil || w.sessionVisible(sessionID) == nil {
		return
	}
	changed := false
	if sessionWorkspaceContains(w.closed, sessionID) {
		w.closed = sessionWorkspaceRemove(w.closed, sessionID)
		changed = true
	}
	if !sessionWorkspaceContains(w.open, sessionID) {
		w.open = append(w.open, sessionID)
		w.sortOpen()
		changed = true
	}
	if w.active != sessionID {
		w.active = sessionID
		changed = true
	}
	if m := w.meta[sessionID]; m != nil && m.Unread > 0 {
		m.Unread = 0
		changed = true
	}
	if changed {
		w.touch()
	}
}

func workspaceNoteActiveSession(a *App, sessionID string) {
	if a == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	sessionWorkspaceFor(a).NoteActiveSession(sessionID)
}

// ---------------------------------------------------------------------------
// 标签新建、切换、关闭、恢复

// sessionTabClosable 保留一期 Mio/Bot 主标签常驻的语义；其余角色会话标签可关闭。
func sessionTabClosable(s *Session) bool {
	if s == nil {
		return false
	}
	if s.ID == SessionMioMain || s.ID == SessionBotMain {
		return false
	}
	return s.Kind != SessionKindMio && s.Kind != SessionKindBot
}

// NewSession 为项目 Bot 新建一个本地会话并打开独立标签，同时生成可检索的
// hc-<sessionID> 历史条目。默认项目为 RoamBlocks 工程 Bot，默认角色为独立执行会话。
func (w *SessionWorkspace) NewSession(projectID, role, title string) (*Session, error) {
	d := w.demo()
	if d == nil {
		return nil, errors.New("演示状态不可用")
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		projectID = ContactBotID
	}
	role = strings.TrimSpace(role)
	if role == "" {
		role = RoleExecutor
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "新会话"
	}
	sess, err := d.CreateSessionWith(SessionSpec{ProjectID: projectID, Role: role, Title: title})
	if err != nil {
		return nil, err
	}
	desc := "新建会话"
	if label, ok := roleDisplayNames[role]; ok && label != "" {
		desc = "新建会话 · " + label
	}
	entry := HistoryEntry{
		ID:        SessionHistoryEntryID(sess.ID),
		SessionID: sess.ID,
		ContactID: sess.ContactID,
		Title:     sess.Title,
		Desc:      desc,
		Time:      "刚刚",
	}
	d.History = append([]HistoryEntry{entry}, d.History...)
	delete(w.meta, sess.ID)
	w.closed = sessionWorkspaceRemove(w.closed, sess.ID)
	if !sessionWorkspaceContains(w.open, sess.ID) {
		w.open = append(w.open, sess.ID)
		w.sortOpen()
	}
	w.active = sess.ID
	d.Touch()
	if !d.OpenSession(sess.ID) {
		return nil, errors.New("无法打开新建会话")
	}
	w.touch()
	return sess, nil
}

// SwitchTab 切换到已有会话的标签；会把已关闭的同 ID 标签重新打开，并清除
// 该会话的未读计数。会话不存在、已归档或项目已归档时返回错误且不改状态。
func (w *SessionWorkspace) SwitchTab(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if w.sessionVisible(sessionID) == nil {
		return errors.New("会话不存在或不可打开")
	}
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	w.closed = sessionWorkspaceRemove(w.closed, sessionID)
	if !sessionWorkspaceContains(w.open, sessionID) {
		w.open = append(w.open, sessionID)
		w.sortOpen()
	}
	w.active = sessionID
	if m := w.meta[sessionID]; m != nil {
		m.Unread = 0
	}
	if !d.OpenSession(sessionID) {
		return errors.New("无法打开会话")
	}
	w.touch()
	return nil
}

// CloseTab 关闭一个可关闭标签，保留会话、消息、草稿和附属状态；关闭活动
// 标签时切换到相邻可见标签。
func (w *SessionWorkspace) CloseTab(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if !sessionWorkspaceContains(w.open, sessionID) || w.sessionVisible(sessionID) == nil {
		return errors.New("标签未打开")
	}
	s := w.sessionVisible(sessionID)
	if !sessionTabClosable(s) {
		return errors.New("该会话标签不可关闭")
	}
	idx := -1
	for i, id := range w.open {
		if id == sessionID {
			idx = i
			break
		}
	}
	w.open = append(w.open[:idx], w.open[idx+1:]...)
	w.closed = sessionWorkspaceRemove(w.closed, sessionID)
	w.closed = append(w.closed, sessionID)
	if w.active == sessionID {
		next := w.neighborAfterRemoval(idx)
		w.active = next
		if next != "" {
			if d := w.demo(); d != nil {
				_ = d.OpenSession(next)
			}
		}
	}
	w.touch()
	return nil
}

// RestoreTab 从最近关闭列表恢复一个标签并切换过去；归档会话需先恢复会话。
func (w *SessionWorkspace) RestoreTab(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if !sessionWorkspaceContains(w.closed, sessionID) {
		return errors.New("标签不在最近关闭列表")
	}
	if w.sessionVisible(sessionID) == nil {
		return errors.New("会话不存在或不可打开")
	}
	return w.SwitchTab(sessionID)
}

// ---------------------------------------------------------------------------
// 历史打开与生命期操作

// AdoptSession 把已存在但尚无历史条目的可见会话（例如其他模块新建的项目
// 主会话）登记为可检索的历史条目并加入打开标签列表；不改变当前活动标签。
// 已有任一关联历史条目时只返回该条目，不重复生成。
func (w *SessionWorkspace) AdoptSession(sessionID string) (*HistoryEntry, error) {
	d := w.demo()
	if d == nil {
		return nil, errors.New("演示状态不可用")
	}
	sess := w.sessionVisible(sessionID)
	if sess == nil {
		return nil, errors.New("会话不存在或不可用")
	}
	for i := range d.History {
		if d.History[i].SessionID == sessionID {
			w.removeClosedTab(sessionID)
			w.ensureOpenTab(sessionID)
			w.touch()
			return &d.History[i], nil
		}
	}
	autoID := SessionHistoryEntryID(sessionID)
	for i := range d.History {
		if d.History[i].ID == autoID {
			d.History[i].SessionID = sessionID
			d.History[i].ContactID = sess.ContactID
			d.History[i].Title = sess.Title
			w.removeClosedTab(sessionID)
			w.ensureOpenTab(sessionID)
			d.Touch()
			w.touch()
			return &d.History[i], nil
		}
	}
	desc := "本地会话"
	if role := d.SessionRole(sessionID); role != "" {
		if label, ok := roleDisplayNames[role]; ok && label != "" {
			desc = "本地会话 · " + label
		}
	}
	entry := HistoryEntry{
		ID:        autoID,
		SessionID: sessionID,
		ContactID: sess.ContactID,
		Title:     sess.Title,
		Desc:      desc,
		Time:      "刚刚",
	}
	d.History = append([]HistoryEntry{entry}, d.History...)
	w.removeClosedTab(sessionID)
	w.ensureOpenTab(sessionID)
	d.Touch()
	w.touch()
	return &d.History[0], nil
}

func (w *SessionWorkspace) ensureOpenTab(sessionID string) {
	if !sessionWorkspaceContains(w.open, sessionID) {
		w.open = append(w.open, sessionID)
		w.sortOpen()
	}
}

func (w *SessionWorkspace) removeClosedTab(sessionID string) {
	w.closed = sessionWorkspaceRemove(w.closed, sessionID)
}

// OpenHistory 打开历史条目对应的会话（按原始条目 ID 懒建立独立会话），
// 并切换到该会话标签。
func (w *SessionWorkspace) OpenHistory(entryID string) (*Session, error) {
	d := w.demo()
	if d == nil {
		return nil, errors.New("演示状态不可用")
	}
	sess, _, err := d.EnsureHistorySession(entryID)
	if err != nil {
		return nil, err
	}
	if err := w.SwitchTab(sess.ID); err != nil {
		return nil, err
	}
	return sess, nil
}

// RenameSession 修改会话标题，同时更新关联到该会话的历史条目标题；稳定
// 会话 ID、草稿、消息、附件、滚动和未读状态保持不变。
func (w *SessionWorkspace) RenameSession(sessionID, title string) error {
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	if err := d.RenameSession(sessionID, title); err != nil {
		return err
	}
	clean := strings.TrimSpace(title)
	for i := range d.History {
		if d.History[i].SessionID == sessionID && d.History[i].Title != clean {
			d.History[i].Title = clean
		}
	}
	d.Touch()
	w.touch()
	return nil
}

// ArchiveSession 归档非主会话（沿用 #129 的保护规则），从打开/最近关闭标签
// 移除但保留草稿、附件、滚动和未读状态；历史条目继续可检索，归档期间不可打开。
func (w *SessionWorkspace) ArchiveSession(sessionID string) error {
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	if err := d.ArchiveSession(sessionID); err != nil {
		return err
	}
	idx := -1
	for i, id := range w.open {
		if id == sessionID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		w.open = append(w.open[:idx], w.open[idx+1:]...)
	}
	w.closed = sessionWorkspaceRemove(w.closed, sessionID)
	if w.active == sessionID {
		next := ""
		if idx >= 0 {
			next = w.neighborAfterRemoval(idx)
		} else if ids := w.OpenSessionIDs(); len(ids) > 0 {
			next = ids[0]
		}
		w.active = next
	}
	w.syncDemoActive()
	w.touch()
	return nil
}

// RestoreSession 恢复已归档会话并把标签放回打开列表（不抢当前活动标签），
// 草稿、附件、滚动和未读状态保持原样。
func (w *SessionWorkspace) RestoreSession(sessionID string) error {
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	if err := d.RestoreSession(sessionID); err != nil {
		return err
	}
	if w.sessionVisible(sessionID) != nil {
		w.closed = sessionWorkspaceRemove(w.closed, sessionID)
		if !sessionWorkspaceContains(w.open, sessionID) {
			w.open = append(w.open, sessionID)
			w.sortOpen()
		}
	}
	if w.active == "" || w.sessionVisible(w.active) == nil {
		w.active = sessionID
	}
	w.syncDemoActive()
	w.touch()
	return nil
}

// DeleteSession 永久删除非主会话（沿用 #129 的引用保护），同时清理它的标签、
// 附属状态与自动历史条目 hc-<sessionID>；原始历史条目保留并按原 ID 可重新打开。
func (w *SessionWorkspace) DeleteSession(sessionID string) error {
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	if err := d.DeleteSession(sessionID); err != nil {
		return err
	}
	autoID := SessionHistoryEntryID(sessionID)
	prune := func(entries []HistoryEntry) []HistoryEntry {
		out := entries[:0]
		for _, e := range entries {
			if e.ID == autoID {
				continue
			}
			out = append(out, e)
		}
		return out
	}
	d.History = prune(d.History)
	d.archived = prune(d.archived)
	idx := -1
	for i, id := range w.open {
		if id == sessionID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		w.open = append(w.open[:idx], w.open[idx+1:]...)
	}
	w.closed = sessionWorkspaceRemove(w.closed, sessionID)
	delete(w.meta, sessionID)
	delete(w.scrolls, sessionID)
	if w.active == sessionID {
		next := ""
		if idx >= 0 {
			next = w.neighborAfterRemoval(idx)
		}
		w.active = next
	}
	w.syncDemoActive()
	d.Touch()
	w.touch()
	return nil
}

// ---------------------------------------------------------------------------
// 草稿、附件、滚动与未读状态

// Draft 返回会话草稿（存在 Demo.Session.Draft）。
func (w *SessionWorkspace) Draft(sessionID string) string {
	d := w.demo()
	if d == nil {
		return ""
	}
	return d.Draft(sessionID)
}

// SetDraft 更新会话草稿；只写目标会话，切换或停止其他会话不会清空它。
func (w *SessionWorkspace) SetDraft(sessionID, text string) bool {
	d := w.demo()
	if d == nil || w.sessionVisible(sessionID) == nil {
		return false
	}
	return d.SetDraft(sessionID, text)
}

func (w *SessionWorkspace) ensureMeta(sessionID string) *sessionChatMeta {
	if w.meta == nil {
		w.meta = map[string]*sessionChatMeta{}
	}
	if m := w.meta[sessionID]; m != nil {
		return m
	}
	m := &sessionChatMeta{}
	w.meta[sessionID] = m
	return m
}

// SessionMeta 返回会话附属状态副本。
func (w *SessionWorkspace) SessionMeta(sessionID string) sessionChatMeta {
	if w == nil {
		return sessionChatMeta{}
	}
	m := cloneSessionChatMeta(w.meta[sessionID])
	if m == nil {
		return sessionChatMeta{}
	}
	return *m
}

// Attachments 返回会话尚未发送的合成附件副本。
func (w *SessionWorkspace) Attachments(sessionID string) []ChatAttachment {
	if w == nil {
		return nil
	}
	m := w.meta[sessionID]
	if m == nil || len(m.Attachments) == 0 {
		return nil
	}
	return append([]ChatAttachment(nil), m.Attachments...)
}

// ToggleAttachment 添加或移除一个合成附件；只接受 composerSamples 中的样例。
func (w *SessionWorkspace) ToggleAttachment(sessionID string, at ChatAttachment) error {
	if w.sessionVisible(sessionID) == nil {
		return errors.New("会话不存在或不可用")
	}
	if !validChatAttachment(at) {
		return errors.New("不支持的附件")
	}
	m := w.ensureMeta(sessionID)
	removed := false
	out := make([]ChatAttachment, 0, len(m.Attachments)+1)
	for _, have := range m.Attachments {
		if have.Name == at.Name {
			removed = true
			continue
		}
		out = append(out, have)
	}
	if !removed {
		out = append(out, at)
	}
	m.Attachments = out
	w.touch()
	return nil
}

// RemoveAttachment 移除指定合成附件；不存在时幂等。
func (w *SessionWorkspace) RemoveAttachment(sessionID, name string) error {
	if w.sessionVisible(sessionID) == nil {
		return errors.New("会话不存在或不可用")
	}
	m := w.meta[sessionID]
	if m == nil || len(m.Attachments) == 0 {
		return nil
	}
	out := make([]ChatAttachment, 0, len(m.Attachments))
	changed := false
	for _, have := range m.Attachments {
		if have.Name == name {
			changed = true
			continue
		}
		out = append(out, have)
	}
	if !changed {
		return nil
	}
	m.Attachments = out
	w.touch()
	return nil
}

// ClearAttachments 清空一个会话的待发送附件，不影响其他会话。
func (w *SessionWorkspace) ClearAttachments(sessionID string) error {
	m := w.meta[sessionID]
	if m == nil || len(m.Attachments) == 0 {
		return nil
	}
	m.Attachments = nil
	w.touch()
	return nil
}

// ScrollOffset 返回会话保存的滚动位置。
func (w *SessionWorkspace) ScrollOffset(sessionID string) float64 {
	if w == nil {
		return 0
	}
	if m := w.meta[sessionID]; m != nil {
		return m.Scroll
	}
	return 0
}

// SetScrollOffset 保存会话滚动位置；必须是非负有限数，切换/关闭/恢复不清空。
func (w *SessionWorkspace) SetScrollOffset(sessionID string, offset float64) error {
	if w.sessionVisible(sessionID) == nil {
		return errors.New("会话不存在或不可用")
	}
	if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 {
		return errors.New("滚动位置无效")
	}
	m := w.ensureMeta(sessionID)
	if m.Scroll == offset {
		return nil
	}
	m.Scroll = offset
	w.touch()
	return nil
}

// chatScrollState 返回会话的持久化滚动状态：首次绑定前先按已保存的偏移
// ScrollTo，切换或重新进入同一会话时容器回到原位置。
func (w *SessionWorkspace) chatScrollState(sessionID string) *ui.ScrollState {
	if w == nil {
		return ui.NewScrollState()
	}
	if w.scrolls == nil {
		w.scrolls = map[string]*ui.ScrollState{}
	}
	if st := w.scrolls[sessionID]; st != nil {
		return st
	}
	st := ui.NewScrollState()
	if off := w.ScrollOffset(sessionID); off > 0 {
		st.ScrollTo(0, float32(off))
	}
	w.scrolls[sessionID] = st
	return st
}

// sessionChatScroll binds a chat ScrollView to the session's persistent scroll
// state and saves its offset as the user scrolls. Each session keeps its own
// position across session switches, tools, archive/restore and restart.
func sessionChatScroll(a *App, sessionID string, el ui.Element) ui.Element {
	if a == nil || strings.TrimSpace(sessionID) == "" {
		return el
	}
	w := sessionWorkspaceFor(a)
	st := w.chatScrollState(sessionID)
	el = el.TrackScroll(st)
	ui.Watch(st.Y, func(y, _ float32) {
		if y < 0 {
			y = 0
		}
		if math.Abs(float64(y)-w.ScrollOffset(sessionID)) >= 0.5 {
			_ = w.SetScrollOffset(sessionID, float64(y))
		}
	})
	return el
}

// Unread 返回会话未读计数。
func (w *SessionWorkspace) Unread(sessionID string) int {
	if w == nil {
		return 0
	}
	if m := w.meta[sessionID]; m != nil && m.Unread > 0 {
		return m.Unread
	}
	return 0
}

// MarkUnread 为会话增加一条未读计数（后台模拟回复到达时使用）。
func (w *SessionWorkspace) MarkUnread(sessionID string) error {
	if w.sessionExists(sessionID) == nil {
		return errors.New("会话不存在")
	}
	m := w.ensureMeta(sessionID)
	m.Unread++
	w.touch()
	return nil
}

// SetUnread 直接设置会话未读计数；负数无效。
func (w *SessionWorkspace) SetUnread(sessionID string, count int) error {
	if w.sessionExists(sessionID) == nil {
		return errors.New("会话不存在")
	}
	if count < 0 {
		return errors.New("未读计数无效")
	}
	m := w.ensureMeta(sessionID)
	if m.Unread == count {
		return nil
	}
	m.Unread = count
	w.touch()
	return nil
}

// ClearUnread 清除会话未读计数，不影响其他会话。
func (w *SessionWorkspace) ClearUnread(sessionID string) error {
	if m := w.meta[sessionID]; m != nil && m.Unread > 0 {
		m.Unread = 0
		w.touch()
	}
	return nil
}

// StopGeneration 停止指定会话的模拟生成，保留已输出内容；其他会话和草稿不受影响。
func (w *SessionWorkspace) StopGeneration(sessionID string) bool {
	d := w.demo()
	if d == nil {
		return false
	}
	return d.StopGeneration(sessionID)
}

// AppendIncomingReply 模拟后台到达的回复：只追加一条本地模拟回复，并在目标
// 会话不是当前活动标签时增加未读计数；绝不消费或改写目标会话未发送的草稿、
// 附件、滚动位置或其他会话状态。
func (w *SessionWorkspace) AppendIncomingReply(sessionID, text string) (*Message, error) {
	d := w.demo()
	if d == nil {
		return nil, errors.New("演示状态不可用")
	}
	sess := w.sessionVisible(sessionID)
	if sess == nil {
		return nil, errors.New("会话不存在或不可用")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("回复不能为空")
	}
	msg := &Message{
		Origin: OriginMock,
		Author: chatAuthorName(d, sess),
		Time:   "刚刚",
		Blocks: []Block{prose(text)},
	}
	if !d.AppendMessage(sessionID, msg) {
		return nil, errors.New("追加模拟回复失败")
	}
	if w.ActiveSessionID() != sessionID {
		_ = w.MarkUnread(sessionID)
	}
	w.touch()
	return msg, nil
}

// SendMessage 向指定会话发送一条本地模拟消息，按需附带合成附件名并在发送后
// 只清空该会话的附件；reply 非空时追加本地模拟回复。若目标会话不是当前活动
// 标签，未读计数加一；其他会话的草稿、附件、滚动、未读和消息不变。
func (w *SessionWorkspace) SendMessage(sessionID, text, reply string) error {
	d := w.demo()
	if d == nil {
		return errors.New("演示状态不可用")
	}
	sess := w.sessionVisible(sessionID)
	if sess == nil {
		return errors.New("会话不存在或不可用")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("消息不能为空")
	}
	atts := w.Attachments(sessionID)
	if len(atts) > 0 {
		names := make([]string, len(atts))
		for i, at := range atts {
			names[i] = at.Name
		}
		text += "\n附件：" + strings.Join(names, "、")
	}
	if !d.SetDraft(sessionID, text) || !d.SendDraft(sessionID) {
		return errors.New("发送失败")
	}
	if len(atts) > 0 {
		_ = w.ClearAttachments(sessionID)
	}
	if reply != "" {
		msg := &Message{
			Origin: OriginMock,
			Author: chatAuthorName(d, sess),
			Time:   "刚刚",
			Blocks: []Block{prose(reply)},
		}
		if !d.AppendMessage(sessionID, msg) {
			return errors.New("追加模拟回复失败")
		}
		if w.ActiveSessionID() != sessionID {
			_ = w.MarkUnread(sessionID)
		}
	}
	w.touch()
	return nil
}
