package main

// 按项目隔离的浏览器、终端和文件现场（#141）。
//
// 每个项目 Bot（Contact.ID，例如 roamblocks、project-1）分别保留自己的：
//   - 浏览器地址历史、前进后退位置、刷新/截屏计数、视口和截屏目标会话；
//   - 终端标签列表与当前标签（不保存任何终端屏幕内容或用户键入的字符）；
//   - 文件面板范围、选中的文件、展开的完整文件与定位时加入的合成路径。
//
// 状态挂在 App.Local("projectTools.store")，首次初始化时通过 #130 的
// RegisterWorkspaceExtension 注册一次（Key "projectTools"），修改后
// WorkspaceStore().Touch() 合并落盘；安全重置会恢复所有项目的默认现场。
// 所有数据都是本地合成值，不连接真实浏览器、终端、文件或网络，不保存凭据、
// 密码或终端原始输入。
//
// 定位与回到原操作：聊天里的工具调用、任务关联文件和模拟执行产生的改动可以
// 通过 LocateChatFile/LocateChatCall/LocateTaskFile/LocateTaskChange 定位到
// 对应项目的文件与 Diff；OpenProjectFile 直接打开指定项目文件。定位前会记录
// 原页面、会话、任务和右栏工具，ReturnToOrigin 恢复原操作；两个项目的现场
// 各自独立，不互相覆盖或串内容。

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	projectToolsLocalKey  = "projectTools.store"
	projectToolsExtKey    = "projectTools"
	projectToolsVersion   = 1
	projectToolsOriginKey = "projectTools.origin"
)

// ProjectBrowserState 是一个项目浏览器现场的只读快照。
type ProjectBrowserState struct {
	Path             string
	RouteIndex       int
	History          []string
	Position         int
	CanBack          bool
	CanForward       bool
	Mobile           bool
	Viewport         string
	ScreenshotTarget string
	Reloads          int
	Shots            int
}

// ProjectTerminalTab 是一个合成终端标签的快照（只含元数据）。
type ProjectTerminalTab struct {
	ID     string
	Label  string
	HostID string
	User   string
	Path   string
	Active bool
}

// ProjectTerminalState 是一个项目终端现场的只读快照。
type ProjectTerminalState struct {
	Tabs   []ProjectTerminalTab
	Active int
}

// ProjectFilesState 是一个项目文件面板现场的只读快照。
type ProjectFilesState struct {
	Scope      int
	Selected   string
	Expanded   string
	Worktree   string
	ExtraPaths []string
}

// ProjectToolState 是一个项目的工具现场只读快照，供查询与测试使用。
type ProjectToolState struct {
	ProjectID string
	Browser   ProjectBrowserState
	Terminal  ProjectTerminalState
	Files     ProjectFilesState
}

// ProjectFileInfo 是定位/查询一个项目文件的结果。
type ProjectFileInfo struct {
	ProjectID string
	Path      string
	Found     bool
	Changed   bool
	Selected  bool
	Add       int
	Del       int
	DiffLines int
	Scope     int
}

// --- 持久化快照（只保存本地模拟值） ---

type p05BrowserSnapshot struct {
	Route      int    `json:"route"`
	Hist       []int  `json:"hist,omitempty"`
	Pos        int    `json:"pos"`
	Mobile     bool   `json:"mobile,omitempty"`
	Reloads    int    `json:"reloads,omitempty"`
	Shots      int    `json:"shots,omitempty"`
	ShotTarget string `json:"shotTarget,omitempty"`
}

type p09TerminalTabSnapshot struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	HostID string `json:"hostId,omitempty"`
	User   string `json:"user,omitempty"`
	Path   string `json:"path,omitempty"`
}

type p09TerminalSnapshot struct {
	Active int                      `json:"active"`
	Tabs   []p09TerminalTabSnapshot `json:"tabs"`
}

type p10FilesSnapshot struct {
	Scope      int      `json:"scope"`
	Selected   string   `json:"selected,omitempty"`
	Expanded   string   `json:"expanded,omitempty"`
	ExtraPaths []string `json:"extraPaths,omitempty"`
}

type projectToolSnapshot struct {
	Browser  *p05BrowserSnapshot  `json:"browser,omitempty"`
	Terminal *p09TerminalSnapshot `json:"terminal,omitempty"`
	Files    *p10FilesSnapshot    `json:"files,omitempty"`
}

type projectToolsSnapshot struct {
	Version  int                            `json:"version"`
	Projects map[string]projectToolSnapshot `json:"projects,omitempty"`
}

// projectToolState 是单个项目的三类现场；随首次访问或加载创建。
type projectToolState struct {
	projectID string
	browser   *p05State
	terminal  *p09State
	files     *p10State
}

// ProjectToolsStore 是本 App 各项目工具现场的聚合存储。
type ProjectToolsStore struct {
	app          *App
	version      *ui.Signal[uint64]
	projects     map[string]*projectToolState
	pending      map[string]projectToolSnapshot // 已加载但尚未访问的项目现场
	loadErr      error
	initializing bool
}

func projectToolsStoreFor(a *App) *ProjectToolsStore {
	if a == nil {
		return newProjectToolsStore(nil)
	}
	st, _ := a.Local(projectToolsLocalKey, func() any {
		return newProjectToolsStore(a)
	}).(*ProjectToolsStore)
	if st == nil {
		st = newProjectToolsStore(a)
	}
	return st
}

func newProjectToolsStore(a *App) *ProjectToolsStore {
	s := &ProjectToolsStore{
		app:      a,
		version:  ui.NewSignal(uint64(0)),
		projects: map[string]*projectToolState{},
		pending:  map[string]projectToolSnapshot{},
	}
	if a == nil {
		return s
	}
	s.initializing = true
	err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: projectToolsExtKey,
		Save: func() (any, error) {
			return s.snapshot(), nil
		},
		Load: func(raw json.RawMessage) error {
			return s.restore(raw)
		},
		Reset: func() {
			s.reset()
		},
	})
	s.initializing = false
	if err != nil {
		s.loadErr = err
	}
	return s
}

// Touch 通知工作台存储当前项目工具现场已修改（250ms 去抖落盘）。
func (s *ProjectToolsStore) Touch() error {
	if s == nil || s.app == nil {
		return nil
	}
	return s.app.WorkspaceStore().Touch()
}

func (s *ProjectToolsStore) bump() {
	if s.version != nil {
		s.version.Set(s.version.Peek() + 1)
	}
}

// project 返回某项目的现场，首次访问时应用加载到的快照并创建默认实现。
func (s *ProjectToolsStore) project(projectID string) *projectToolState {
	if projectID == "" {
		projectID = ContactBotID
	}
	if st := s.projects[projectID]; st != nil {
		return st
	}
	st := &projectToolState{projectID: projectID}
	s.projects[projectID] = st
	if snap, ok := s.pending[projectID]; ok {
		delete(s.pending, projectID)
		st.applySnapshot(s, snap)
	}
	return st
}

func (st *projectToolState) applySnapshot(s *ProjectToolsStore, snap projectToolSnapshot) {
	onChange := func() { _ = s.Touch() }
	app := s.app
	target := ""
	if app != nil {
		target = projectToolsDefaultSessionID(app.Demo(), st.projectID)
	}
	if snap.Browser != nil {
		st.browser = p05StateFromSnapshot(snap.Browser, target, onChange)
	} else if st.browser == nil {
		st.browser = newP05State(target, onChange)
	}
	if snap.Terminal != nil {
		st.terminal = newP09StateWith(snap.Terminal, onChange)
	} else if st.terminal == nil {
		st.terminal = newP09StateForProject(app, onChange)
	}
	if snap.Files != nil {
		defaultSel := ""
		if app != nil {
			defaultSel = p10DefaultSelectedFor(app, st.projectID)
		}
		st.files = p10StateFromSnapshot(snap.Files, defaultSel, onChange)
	} else if st.files == nil {
		st.files = s.newFilesState(st.projectID)
	}
}

func (s *ProjectToolsStore) newFilesState(projectID string) *p10State {
	onChange := func() { _ = s.Touch() }
	defaultSel := ""
	if s.app != nil {
		defaultSel = p10DefaultSelectedFor(s.app, projectID)
	}
	st := newP10State(defaultSel, onChange)
	if s.app != nil && projectID != "" && projectID != ContactBotID && len(p10ChangedFilesFor(s.app, projectID)) == 0 {
		st.scope.Set(1)
	}
	return st
}

func (s *ProjectToolsStore) browserFor(projectID string) *p05State {
	st := s.project(projectID)
	if st.browser == nil {
		target := ""
		if s.app != nil {
			target = projectToolsDefaultSessionID(s.app.Demo(), projectID)
		}
		st.browser = newP05State(target, func() { _ = s.Touch() })
	}
	return st.browser
}

func (s *ProjectToolsStore) terminalFor(projectID string) *p09State {
	st := s.project(projectID)
	if st.terminal == nil {
		st.terminal = newP09StateForProject(s.app, func() { _ = s.Touch() })
	}
	return st.terminal
}

func (s *ProjectToolsStore) filesFor(projectID string) *p10State {
	st := s.project(projectID)
	if st.files == nil {
		st.files = s.newFilesState(projectID)
	}
	return st.files
}

// snapshot 生成可持久化的 JSON 结构：未访问的已加载项目原样保留，已访问项目
// 从当前现场导出；终端的屏幕内容、输入和密码态不在快照里。
func (s *ProjectToolsStore) snapshot() projectToolsSnapshot {
	out := projectToolsSnapshot{
		Version:  projectToolsVersion,
		Projects: make(map[string]projectToolSnapshot, len(s.pending)+len(s.projects)),
	}
	var d *Demo
	if s.app != nil {
		d = s.app.Demo()
	}
	for id, snap := range s.pending {
		if d != nil && !projectToolsValidProject(d, id) {
			continue
		}
		out.Projects[id] = snap
	}
	for id, st := range s.projects {
		if st == nil {
			continue
		}
		if d != nil && !projectToolsValidProject(d, id) {
			continue
		}
		snap := projectToolSnapshot{}
		if st.browser != nil {
			snap.Browser = st.browser.snapshot()
		}
		if st.terminal != nil {
			snap.Terminal = st.terminal.snapshot()
		}
		if st.files != nil {
			snap.Files = st.files.snapshot()
		}
		out.Projects[id] = snap
	}
	if len(out.Projects) == 0 {
		out.Projects = nil
	}
	return out
}

// restore 校验并加载项目工具现场。结构或项目归属不合法时返回错误，由 #130
// 工作台存储进入只读诊断，不覆盖原文件。
func (s *ProjectToolsStore) restore(raw json.RawMessage) error {
	var doc projectToolsSnapshot
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("projectTools: decode: %w", err)
	}
	if doc.Version != projectToolsVersion {
		return fmt.Errorf("projectTools: unsupported version %d", doc.Version)
	}
	var d *Demo
	if s.app != nil {
		d = s.app.Demo()
	}
	for id, snap := range doc.Projects {
		if err := validateProjectToolSnapshot(d, id, snap); err != nil {
			return err
		}
	}
	// 先在临时 map 中校验副本，随后一次性应用，避免半截载入。
	pending := make(map[string]projectToolSnapshot, len(doc.Projects))
	for id, snap := range doc.Projects {
		pending[id] = cloneProjectToolSnapshot(snap)
	}
	s.pending = pending
	for id, st := range s.projects {
		if snap, ok := pending[id]; ok {
			delete(s.pending, id)
			st.applySnapshot(s, snap)
		} else {
			st.resetDefaults(s.app)
		}
	}
	s.bump()
	return nil
}

func cloneProjectToolSnapshot(snap projectToolSnapshot) projectToolSnapshot {
	out := projectToolSnapshot{}
	if snap.Browser != nil {
		b := *snap.Browser
		b.Hist = append([]int(nil), snap.Browser.Hist...)
		out.Browser = &b
	}
	if snap.Terminal != nil {
		t := p09TerminalSnapshot{Active: snap.Terminal.Active}
		t.Tabs = append([]p09TerminalTabSnapshot(nil), snap.Terminal.Tabs...)
		out.Terminal = &t
	}
	if snap.Files != nil {
		f := *snap.Files
		f.ExtraPaths = append([]string(nil), snap.Files.ExtraPaths...)
		out.Files = &f
	}
	return out
}

func validateProjectToolSnapshot(d *Demo, projectID string, snap projectToolSnapshot) error {
	if strings.TrimSpace(projectID) == "" {
		return errors.New("projectTools: empty project id")
	}
	if d != nil {
		c := d.Contact(projectID)
		if c == nil || c.Kind != ContactKindBot {
			return fmt.Errorf("projectTools: unknown project %q", projectID)
		}
	}
	if b := snap.Browser; b != nil {
		if b.Route < 0 || b.Route >= len(p05Routes) {
			return fmt.Errorf("projectTools: project %q browser route %d invalid", projectID, b.Route)
		}
		if len(b.Hist) == 0 {
			return fmt.Errorf("projectTools: project %q browser history empty", projectID)
		}
		for i, r := range b.Hist {
			if r < 0 || r >= len(p05Routes) {
				return fmt.Errorf("projectTools: project %q browser history[%d] invalid", projectID, i)
			}
		}
		if b.Pos < 0 || b.Pos >= len(b.Hist) {
			return fmt.Errorf("projectTools: project %q browser position invalid", projectID)
		}
		if b.Reloads < 0 || b.Shots < 0 {
			return fmt.Errorf("projectTools: project %q browser counters negative", projectID)
		}
		if target := strings.TrimSpace(b.ShotTarget); target != "" && d != nil {
			sess := d.Session(target)
			if sess == nil {
				return fmt.Errorf("projectTools: project %q screenshot target %q missing", projectID, target)
			}
			if projectToolsKeyForSession(d, target) != projectID {
				return fmt.Errorf("projectTools: project %q screenshot target %q belongs to another project", projectID, target)
			}
		}
	}
	if t := snap.Terminal; t != nil {
		if len(t.Tabs) == 0 || len(t.Tabs) > p09MaxTerms {
			return fmt.Errorf("projectTools: project %q terminal tab count %d invalid", projectID, len(t.Tabs))
		}
		if t.Active < 0 || t.Active >= len(t.Tabs) {
			return fmt.Errorf("projectTools: project %q terminal active index invalid", projectID)
		}
		seen := map[string]bool{}
		for i, tab := range t.Tabs {
			if strings.TrimSpace(tab.ID) == "" || strings.TrimSpace(tab.Label) == "" {
				return fmt.Errorf("projectTools: project %q terminal tab %d invalid", projectID, i)
			}
			if seen[tab.ID] {
				return fmt.Errorf("projectTools: project %q duplicate terminal tab %q", projectID, tab.ID)
			}
			seen[tab.ID] = true
			if len([]rune(tab.Label)) > 80 || len([]rune(tab.User)) > 80 || len([]rune(tab.Path)) > 200 {
				return fmt.Errorf("projectTools: project %q terminal tab %d too long", projectID, i)
			}
		}
	}
	if f := snap.Files; f != nil {
		if f.Scope != 0 && f.Scope != 1 {
			return fmt.Errorf("projectTools: project %q files scope %d invalid", projectID, f.Scope)
		}
		if len([]rune(f.Selected)) > 260 || len([]rune(f.Expanded)) > 260 {
			return fmt.Errorf("projectTools: project %q files selection too long", projectID)
		}
		if len(f.ExtraPaths) > 64 {
			return fmt.Errorf("projectTools: project %q too many located paths", projectID)
		}
		for i, p := range f.ExtraPaths {
			if strings.TrimSpace(p) == "" || len([]rune(p)) > 260 {
				return fmt.Errorf("projectTools: project %q extra path %d invalid", projectID, i)
			}
		}
	}
	return nil
}

func (st *projectToolState) resetDefaults(a *App) {
	target := ""
	defaultSel := ""
	if a != nil {
		target = projectToolsDefaultSessionID(a.Demo(), st.projectID)
		defaultSel = p10DefaultSelectedFor(a, st.projectID)
	}
	if st.browser != nil {
		st.browser.resetTo(target)
	}
	if st.terminal != nil {
		st.terminal.resetTo(nil)
	}
	if st.files != nil {
		st.files.resetTo(defaultSel)
		if a != nil && st.projectID != "" && st.projectID != ContactBotID &&
			len(p10ChangedFilesFor(a, st.projectID)) == 0 {
			st.files.scope.Set(1)
		}
	}
}

// reset 恢复所有项目的默认现场。已创建的页面状态指针原地复位并唤醒界面，
// 避免重置后仍读到旧引用；尚未访问的加载快照被丢弃。
func (s *ProjectToolsStore) reset() {
	s.pending = map[string]projectToolSnapshot{}
	for id, st := range s.projects {
		if id != ContactBotID {
			// 演示重置会把 Demo 恢复到初始项目，旧项目的工具现场不能再保留，
			// 否则重置后新建的同编号项目会继承旧现场或被存档拒绝。
			delete(s.projects, id)
			continue
		}
		if st == nil {
			continue
		}
		st.resetDefaults(s.app)
	}
	if !s.initializing {
		s.bump()
	}
}

// --- 当前项目与默认会话 ---

// projectToolsKeyForSession 把会话映射到所属项目 Bot 的 Contact.ID；Mio 会话
// 或未知联系人回落到默认项目，保持 01 页独立工具的既有呈现。
func projectToolsKeyForSession(d *Demo, sessionID string) string {
	if d != nil && sessionID != "" {
		if s := d.Session(sessionID); s != nil {
			if c := d.Contact(s.ContactID); c != nil && c.Kind == ContactKindBot {
				return c.ID
			}
		}
	}
	return ContactBotID
}

// projectToolsActiveSessionID 返回当前操作会话。#133 的统一动态身份入口合入
// 前，先信任 Demo.SessionID（OpenSession/OpenSessionAt 会同步），再回落到
// #127 的页面会话解析；接入 #133 后改为调用 a.CurrentSessionID()。
func projectToolsActiveSessionID(a *App) string {
	if a == nil {
		return ""
	}
	// #133 的统一动态会话身份入口（同壳不同会话不再按页码推断身份）。
	return a.CurrentSessionID()
}

// projectToolsProjectID 返回当前会话所属项目的稳定编号。
func projectToolsProjectID(a *App) string {
	if a == nil {
		return ContactBotID
	}
	return projectToolsKeyForSession(a.Demo(), projectToolsActiveSessionID(a))
}

// projectToolsPageSession 返回当前会话，找不到时回落到页面的设计会话。
func projectToolsPageSession(a *App, fallback string) *Session {
	if a == nil {
		return nil
	}
	if s := a.CurrentSession(); s != nil {
		return s
	}
	if d := a.Demo(); d != nil {
		return d.Session(fallback)
	}
	return nil
}

func projectToolsDefaultSessionID(d *Demo, projectID string) string {
	if d == nil {
		return ""
	}
	if s := d.PrimarySession(projectID); s != nil && !s.Archived && !sessionProjectArchived(d, s) {
		return s.ID
	}
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != projectID || s.Archived || sessionProjectArchived(d, s) {
			continue
		}
		return s.ID
	}
	return ""
}

func projectToolsProjectSession(d *Demo, projectID string) string {
	if d == nil {
		return ""
	}
	if s := d.PrimarySession(projectID); s != nil && !s.Archived && !sessionProjectArchived(d, s) {
		return s.ID
	}
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != projectID || s.Archived || sessionProjectArchived(d, s) {
			continue
		}
		return s.ID
	}
	return ""
}

// projectToolsSelectTool 在当前会话切换右栏工具，不切换主页面、会话、草稿或
// 消息。与 #127 的 workspaceSelectTool 一致，但使用本模块的会话解析，便于
// 动态项目会话在页面样例映射之外仍然落到正确身份。
func projectToolsSelectTool(a *App, pane string) bool {
	if a == nil || !workspaceValidTool(pane) {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	sessionID := projectToolsActiveSessionID(a)
	sess := d.Session(sessionID)
	if sess == nil {
		return false
	}
	if sess.PaneTab == pane {
		return true
	}
	if d.SessionID != sessionID || d.Nav != NavChat || d.TaskID != "" {
		if !d.OpenSession(sessionID) {
			return false
		}
	}
	if !d.SelectPane(pane) {
		return false
	}
	workspaceBump(a)
	return true
}

// --- 查询接口 ---

// ProjectToolsProjectID 返回当前会话对应的工具项目编号。
func (a *App) ProjectToolsProjectID() string {
	return projectToolsProjectID(a)
}

// QueryProjectTools 返回指定项目（空表示当前项目）的工具现场只读快照。
func (a *App) QueryProjectTools(projectID string) (ProjectToolState, bool) {
	if a == nil {
		return ProjectToolState{}, false
	}
	d := a.Demo()
	if d == nil {
		return ProjectToolState{}, false
	}
	if strings.TrimSpace(projectID) == "" {
		projectID = projectToolsProjectID(a)
	}
	if !projectToolsValidProject(d, projectID) {
		return ProjectToolState{}, false
	}
	store := projectToolsStoreFor(a)
	filesState := store.filesFor(projectID)
	out := ProjectToolState{
		ProjectID: projectID,
		Browser:   store.browserFor(projectID).queryState(),
		Terminal:  store.terminalFor(projectID).queryState(),
		Files:     filesState.queryState(),
	}
	task := p10TaskForProject(a, projectID, filesState.selectedPath())
	out.Files.Worktree = p10WorktreeForProject(a, projectID, task)
	return out, true
}

func projectToolsValidProject(d *Demo, projectID string) bool {
	if d == nil || strings.TrimSpace(projectID) == "" {
		return false
	}
	c := d.Contact(projectID)
	return c != nil && c.Kind == ContactKindBot
}

// QueryProjectFile 查询一个合成文件是否在项目文件列表里，以及它的 Diff 统计。
func (a *App) QueryProjectFile(projectID, path string) (ProjectFileInfo, bool) {
	if a == nil {
		return ProjectFileInfo{}, false
	}
	d := a.Demo()
	if d == nil {
		return ProjectFileInfo{}, false
	}
	if strings.TrimSpace(projectID) == "" {
		projectID = projectToolsProjectID(a)
	}
	if !projectToolsValidProject(d, projectID) {
		return ProjectFileInfo{}, false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return ProjectFileInfo{}, false
	}
	info := ProjectFileInfo{ProjectID: projectID, Path: path}
	files := p10AllFilesFor(a, projectID)
	scope := 0
	for _, f := range p10ChangedFilesFor(a, projectID) {
		if f.Path == path {
			info.Found = true
			info.Changed = true
			info.Add = f.Add
			info.Del = f.Del
			info.DiffLines = len(f.Diff)
			scope = 0
			break
		}
	}
	if !info.Found {
		scope = 1
		for _, f := range files {
			if f.Path == path {
				info.Found = true
				info.Add = f.Add
				info.Del = f.Del
				info.DiffLines = len(f.Diff)
				break
			}
		}
	}
	st := projectToolsStoreFor(a).filesFor(projectID)
	info.Scope = scope
	if info.Found && p10StateEffectivePath(a, projectID, st) == path {
		info.Selected = true
	}
	return info, info.Found
}

// --- 定位、打开、切换与回到原操作 ---

type projectToolOrigin struct {
	Active       bool
	Page         int
	SessionID    string
	SessionPane  string
	Nav          string
	TaskID       string
	ClosedPage   int
	ToolViewOpen bool
}

func projectToolsOriginState(a *App) *projectToolOrigin {
	if a == nil {
		return &projectToolOrigin{}
	}
	st, _ := a.Local(projectToolsOriginKey, func() any {
		return &projectToolOrigin{}
	}).(*projectToolOrigin)
	if st == nil {
		return &projectToolOrigin{}
	}
	return st
}

func projectToolsSaveOrigin(a *App) {
	if a == nil {
		return
	}
	og := projectToolsOriginState(a)
	if og.Active {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	*og = projectToolOrigin{
		Active:    true,
		Page:      a.Page(),
		SessionID: d.SessionID,
		Nav:       d.Nav,
		TaskID:    d.TaskID,
	}
	shell := shellStateFor(a)
	og.ClosedPage = shell.closedPage.Peek()
	og.ToolViewOpen = shell.toolViewOpen.Peek()
	if s := d.Session(d.SessionID); s != nil {
		og.SessionPane = s.PaneTab
	}
}

// HasProjectToolOrigin 报告当前是否保存着可返回的原操作现场。
func (a *App) HasProjectToolOrigin() bool {
	if a == nil {
		return false
	}
	return projectToolsOriginState(a).Active
}

// ReturnToOrigin 从文件/Diff 定位回到定位前的页面、会话、任务和右栏工具。
// 不撤销定位时对目标项目文件选择做出的修改。
func (a *App) ReturnToOrigin() bool {
	if a == nil {
		return false
	}
	og := projectToolsOriginState(a)
	if !og.Active {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	if d.Session(og.SessionID) == nil {
		*og = projectToolOrigin{}
		return false
	}
	if og.SessionID != "" {
		d.SessionID = og.SessionID
	}
	if og.Nav != "" {
		d.Nav = og.Nav
	}
	d.TaskID = og.TaskID
	if s := d.Session(og.SessionID); s != nil {
		s.PaneTab = og.SessionPane
	}
	d.bump()
	if og.Page > 0 && a.validTarget(og.Page) {
		a.palette.Set(false)
		a.page.Set(og.Page)
	}
	shell := shellStateFor(a)
	shell.keepToolPage = 0
	shell.pendingTool = 0
	shell.drawerOpen.Set(false)
	shell.toolViewOpen.Set(false)
	if og.Page > 0 && a.validTarget(og.Page) {
		shell.closedPage.Set(og.ClosedPage)
	}
	workspaceBump(a)
	*og = projectToolOrigin{}
	return true
}

// OpenProjectFile 打开指定项目的文件并显示其 Diff（svg 合成预览），必要时
// 切换到该项目会话的「文件」工具；定位前记录原操作以便 ReturnToOrigin。
func (a *App) OpenProjectFile(projectID, path string) bool {
	return a.locateProjectFile(projectID, path, projectToolsActiveSessionID(a))
}

// OpenProjectDiff 与 OpenProjectFile 相同，语义上强调打开 Diff 视图。
func (a *App) OpenProjectDiff(projectID, path string) bool {
	return a.locateProjectFile(projectID, path, projectToolsActiveSessionID(a))
}

func (a *App) locateProjectFile(projectID, path string, candidates ...string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	if strings.TrimSpace(projectID) == "" {
		projectID = projectToolsProjectID(a)
	}
	if !projectToolsValidProject(d, projectID) {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	target, destPage := a.projectToolsPickTargetSession(projectID, candidates)
	if target == "" || destPage <= 0 {
		return false
	}
	projectToolsSaveOrigin(a)
	// 定位本身会切换页面/会话/工具，先把目标会话的文件选择写入项目现场。
	store := projectToolsStoreFor(a)
	filesState := store.filesFor(projectID)
	changed := p10ChangedFilesFor(a, projectID)
	isChanged := false
	for _, f := range changed {
		if f.Path == path {
			isChanged = true
			break
		}
	}
	if !isChanged {
		all := p10AllFilesFor(a, projectID)
		found := false
		for _, f := range all {
			if f.Path == path {
				found = true
				break
			}
		}
		if !found {
			filesState.addExtraPath(path)
		}
	}
	if isChanged {
		filesState.setScope(0)
	} else {
		filesState.setScope(1)
	}
	filesState.selectAndCollapse(path)
	// 当前页面已经能显示同一动态会话和右栏工具时原地切到文件工具，不切主页面；
	// 否则打开该会话的路由页（如动态主聊 05、统筹 02、执行 10）。
	if projectToolsActiveSessionID(a) == target && shellPageHasTools(a.Page()) {
		if sess := d.Session(target); sess != nil && sess.PaneTab != PaneFiles {
			if !d.SelectPane(PaneFiles) {
				return false
			}
		}
		a.projectToolsShowLocatedFile()
		workspaceBump(a)
		return true
	}
	if !a.openSessionAt(target, destPage) {
		return false
	}
	if sess := d.Session(target); sess != nil && sess.PaneTab != PaneFiles {
		if !d.SelectPane(PaneFiles) {
			return false
		}
	}
	a.projectToolsShowLocatedFile()
	workspaceBump(a)
	return true
}

// projectToolsPickTargetSession 选择能显示右栏工具页的项目会话，按候选顺序
// 优先当前/调用来源/执行会话，再回落项目自己的会话；不再硬编码 dev 或
// roamblocks，也不把动态会话硬塞进不匹配的页面。
func (a *App) projectToolsPickTargetSession(projectID string, first []string) (string, int) {
	if a == nil || a.Demo() == nil {
		return "", 0
	}
	d := a.Demo()
	candidates := make([]string, 0, len(first)+len(d.Sessions))
	candidates = append(candidates, first...)
	if main := d.PrimarySession(projectID); main != nil {
		candidates = append(candidates, main.ID)
	}
	for _, sess := range d.Sessions {
		if sess == nil || sess.ContactID != projectID {
			continue
		}
		candidates = append(candidates, sess.ID)
	}
	seen := map[string]bool{}
	for _, sid := range candidates {
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		sess := d.Session(sid)
		if sess == nil || sess.Archived || sessionProjectArchived(d, sess) {
			continue
		}
		if projectToolsKeyForSession(d, sid) != projectID {
			continue
		}
		page, ok := a.SessionRoute(sid)
		if !ok || !shellPageHasTools(page) {
			continue
		}
		return sid, page
	}
	return "", 0
}

// projectToolsShowLocatedFile makes the located Files panel actually visible:
// narrow windows open the real narrow tool sheet (closing the drawer), wide
// windows ensure the right card is not left collapsed. ReturnToOrigin closes
// the sheet and restores the previous panel state.
func (a *App) projectToolsShowLocatedFile() {
	if a == nil {
		return
	}
	shell := shellStateFor(a)
	narrow := shell.lastWidth > 0 && shell.lastWidth <= shellNarrowMax
	if narrow {
		shell.pendingTool = 0
		shell.drawerOpen.Set(false)
		shell.keepToolPage = a.Page()
		shell.toolViewOpen.Set(true)
		return
	}
	shell.keepToolPage = 0
	shell.closedPage.Set(0)
	shell.toolViewOpen.Set(false)
}

// LocateTaskFile 从任务（含其当前执行记录）定位到指定项目的文件与 Diff。
// 文件必须出现在任务的改动列表或任意轮次执行记录中。
func (a *App) LocateTaskFile(taskID, path string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	projectID := d.taskProjectID(t)
	if projectID == "" {
		projectID = projectToolsKeyForSession(d, t.SessionID)
	}
	if !projectToolsValidProject(d, projectID) {
		return false
	}
	if !taskHasFile(d, t, path) {
		return false
	}
	candidates := []string{projectToolsActiveSessionID(a)}
	if rec := d.CurrentExecution(t.ID); rec != nil {
		candidates = append(candidates, rec.SessionID)
	}
	candidates = append(candidates, t.SessionID)
	return a.locateProjectFile(projectID, path, candidates...)
}

func taskHasFile(d *Demo, t *Task, path string) bool {
	if d == nil || t == nil {
		return false
	}
	for _, f := range t.Files {
		if f.Path == path {
			return true
		}
	}
	if t.Flow != nil {
		for _, rec := range t.Flow.Executions {
			if rec == nil {
				continue
			}
			for _, f := range rec.Files {
				if f != nil && f.Path == path {
					return true
				}
			}
		}
	}
	return false
}

// LocateTaskChange 从某轮模拟变更记录定位到对应文件与 Diff。round <= 0 时取
// 当前执行轮次；必须由任务的模拟执行结果（FindTaskFile）确认存在。
func (a *App) LocateTaskChange(taskID string, round int, path string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	if round <= 0 {
		round = roundAtLeastOne(t.Round)
	}
	if d.FindTaskFile(t.ID, round, path) == nil {
		return false
	}
	projectID := d.taskProjectID(t)
	if projectID == "" {
		projectID = projectToolsKeyForSession(d, t.SessionID)
	}
	if !projectToolsValidProject(d, projectID) {
		return false
	}
	// 若最新一轮已把该路径移到/留在当前文件表里，继续沿用任务汇集的列表。
	candidates := []string{projectToolsActiveSessionID(a)}
	if rec := d.ExecutionRecord(t.ID, round); rec != nil {
		candidates = append(candidates, rec.SessionID)
	}
	candidates = append(candidates, t.SessionID)
	return a.locateProjectFile(projectID, path, candidates...)
}

// LocateChatFile 从聊天中引用的合成文件路径定位到会话所属项目的文件与 Diff。
// 路径必须出现在该会话的某条消息块或正文里，避免定位任意伪造路径。
func (a *App) LocateChatFile(sessionID, path string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	sess := d.Session(sessionID)
	if sess == nil {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	if !sessionReferencesPath(sess, path) {
		return false
	}
	projectID := projectToolsKeyForSession(d, sessionID)
	if !projectToolsValidProject(d, projectID) {
		return false
	}
	return a.locateProjectFile(projectID, path, sessionID, projectToolsActiveSessionID(a))
}

// LocateChatCall 从指定消息的工具调用块提取文件路径并定位；blockIndex < 0 时
// 在该消息内查找第一个能解析出路径的工具块。
func (a *App) LocateChatCall(sessionID, messageID string, blockIndex int) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	sess := d.Session(sessionID)
	if sess == nil {
		return false
	}
	var msg *Message
	for _, m := range sess.Messages {
		if m != nil && m.ID == messageID {
			msg = m
			break
		}
	}
	if msg == nil {
		return false
	}
	try := func(i int) (string, bool) {
		if i < 0 || i >= len(msg.Blocks) {
			return "", false
		}
		b := msg.Blocks[i]
		if b.Kind != BlockToolRow && b.Kind != BlockToolBlock && b.Kind != BlockProse {
			return "", false
		}
		p := projectToolsPathFromText(b.Text)
		return p, p != ""
	}
	if blockIndex >= 0 {
		p, ok := try(blockIndex)
		if !ok {
			return false
		}
		return a.LocateChatFile(sessionID, p)
	}
	for i := range msg.Blocks {
		if p, ok := try(i); ok {
			if a.LocateChatFile(sessionID, p) {
				return true
			}
		}
	}
	return false
}

// SwitchProjectTools 切换到指定项目的会话，保留各项目各自的工具现场。
func (a *App) SwitchProjectTools(projectID string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil || !projectToolsValidProject(d, projectID) {
		return false
	}
	if projectToolsProjectID(a) == projectID {
		return true
	}
	if a.OpenProjectMain(projectID) {
		return true
	}
	sessionID := projectToolsProjectSession(d, projectID)
	if sessionID == "" {
		return false
	}
	page, ok := a.SessionRoute(sessionID)
	if !ok {
		page = 10
	}
	return a.openSessionAt(sessionID, page)
}

func sessionReferencesPath(sess *Session, path string) bool {
	if sess == nil || path == "" {
		return false
	}
	for _, m := range sess.Messages {
		if m == nil {
			continue
		}
		for _, b := range m.Blocks {
			if strings.Contains(b.Text, path) {
				return true
			}
		}
	}
	return false
}

var projectToolPathRe = regexp.MustCompile(`[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+\.[A-Za-z0-9]{1,8}`)

// projectToolsPathFromText 从工具调用文字（如「edit_file · ui/tone/a.css」）
// 提取第一个带路径分隔符的合成文件路径。
func projectToolsPathFromText(text string) string {
	for _, m := range projectToolPathRe.FindAllString(text, -1) {
		p := strings.Trim(m, ".,;:()[]{}`'\"")
		if p == "" {
			continue
		}
		if strings.Contains(p, "://") || strings.HasPrefix(p, "127.0.0.1") {
			continue
		}
		if strings.HasPrefix(p, "127.0.0.1:") || strings.Contains(p, " ") {
			continue
		}
		return p
	}
	return ""
}
