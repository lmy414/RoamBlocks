package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const liveProjectsLocalKey = "live.projects"

func init() {
	registerLivePage(12, liveProjectsPageDraw)
}

type liveProjectLoops struct {
	Development bool `json:"development"`
	Collection  bool `json:"collection"`
	Improvement bool `json:"improvement"`
}

type liveProject struct {
	ID           string           `json:"id"`
	Revision     int64            `json:"revision"`
	CreatedAt    int64            `json:"createdAt"`
	UpdatedAt    int64            `json:"updatedAt"`
	Name         string           `json:"name"`
	BotName      string           `json:"botName"`
	Description  string           `json:"description"`
	Avatar       string           `json:"avatar"`
	Loops        liveProjectLoops `json:"loops"`
	Permissions  []string         `json:"permissions"`
	Roots        []string         `json:"roots"`
	Release      string           `json:"release"`
	ReviewMode   string           `json:"reviewMode"`
	MaxReworks   int              `json:"maxReworks"`
	BotID        string           `json:"botId"`
	GrantVersion int64            `json:"grantVersion"`
	State        string           `json:"state"`
}

type liveProjectTemplate struct {
	Description string           `json:"description"`
	Avatar      string           `json:"avatar"`
	Loops       liveProjectLoops `json:"loops"`
	Permissions []string         `json:"permissions"`
	Roots       []string         `json:"roots"`
	Release     string           `json:"release"`
	ReviewMode  string           `json:"reviewMode"`
	MaxReworks  int              `json:"maxReworks"`
}

type liveCapabilitySpec struct {
	ID    string
	Label string
}

var liveProjectCapabilities = []liveCapabilitySpec{
	{ID: "execute", Label: "执行命令"},
	{ID: "write", Label: "修改代码"},
	{ID: "watch", Label: "项目监听"},
	{ID: "review", Label: "独立审查"},
	{ID: "deliver", Label: "交付验证"},
	{ID: "publish", Label: "发布操作"},
	{ID: "followup", Label: "回访追踪"},
	{ID: "workspace.files.read", Label: "读取文件"},
	{ID: "workspace.files.write", Label: "写入文件"},
	{ID: "workspace.terminal", Label: "安全终端"},
	{ID: "workspace.browser", Label: "受限浏览器"},
}

type liveProjectForm struct {
	Mode        string // "view", "create", "edit"
	EditingID   string
	Revision    int64
	Name        *ui.Signal[string]
	BotName     *ui.Signal[string]
	Description *ui.Signal[string]
	Avatar      *ui.Signal[string]
	Roots       []string
	NewRoot     *ui.Signal[string]
	LoopDev     *ui.Signal[bool]
	LoopCollect *ui.Signal[bool]
	LoopImprove *ui.Signal[bool]
	Permissions []string
	ReleaseIdx  *ui.Signal[int] // 0: manual, 1: reviewed
	ReviewIdx   *ui.Signal[int] // 0: manual, 1: automatic
	MaxReworks  *ui.Signal[int]
}

// liveProjectsState holds the per-App real-mode project & session hub state.
type liveProjectsState struct {
	app *App
	lc  *liveClient

	mu              sync.Mutex
	loaded          bool
	loading         bool
	submitting      bool
	topicSubmitting bool
	projects        []liveProject
	selectedProjID  string
	privateSessions []liveSession
	projectSessions map[string][]liveSession
	showArchived    bool
	showArchTopics  bool
	notice          string
	errMsg          string
	topicErr        string
	unsubEvents     func()

	rev           *ui.Signal[uint64]
	newTopicTitle *ui.Signal[string]
	renamingID    *ui.Signal[string]
	renameTitle   *ui.Signal[string]
	form          liveProjectForm
}

func liveProjectsStateOf(a *App, lc *liveClient) *liveProjectsState {
	if a == nil || lc == nil {
		return nil
	}
	st := a.Local(liveProjectsLocalKey, func() any {
		s := &liveProjectsState{
			app:             a,
			lc:              lc,
			projectSessions: map[string][]liveSession{},
			rev:             ui.NewSignal(uint64(0)),
			newTopicTitle:   ui.NewSignal(""),
			renamingID:      ui.NewSignal(""),
			renameTitle:     ui.NewSignal(""),
			form: liveProjectForm{
				Mode:        "view",
				Name:        ui.NewSignal(""),
				BotName:     ui.NewSignal(""),
				Description: ui.NewSignal(""),
				Avatar:      ui.NewSignal(p12AvatarEng),
				NewRoot:     ui.NewSignal(""),
				LoopDev:     ui.NewSignal(false),
				LoopCollect: ui.NewSignal(false),
				LoopImprove: ui.NewSignal(false),
				ReleaseIdx:  ui.NewSignal(0),
				ReviewIdx:   ui.NewSignal(0),
				MaxReworks:  ui.NewSignal(2),
			},
		}
		s.unsubEvents = lc.SubscribeEvents(s.onLiveEvent)
		return s
	}).(*liveProjectsState)
	if !st.isLoaded() && !st.isLoading() {
		st.refreshAll()
	}
	return st
}

func (st *liveProjectsState) dispose() {
	if st == nil {
		return
	}
	st.mu.Lock()
	unsub := st.unsubEvents
	st.unsubEvents = nil
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveProjectsState) bump() {
	if st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *liveProjectsState) watch() uint64 {
	if st == nil || st.rev == nil {
		return 0
	}
	return st.rev.Get()
}

func (st *liveProjectsState) isLoaded() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.loaded
}

func (st *liveProjectsState) isLoading() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.loading
}

func (st *liveProjectsState) onLiveEvent(raw json.RawMessage) {
	var ev liveEventEnvelope
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	switch ev.Type {
	case "project.created", "project.changed":
		st.refreshProjects()
		if ev.ProjectID != nil && *ev.ProjectID != "" {
			st.loadProjectSessions(*ev.ProjectID)
		}
	case "session.created", "session.changed":
		if ev.ProjectID != nil && *ev.ProjectID != "" {
			st.loadProjectSessions(*ev.ProjectID)
		} else {
			st.loadPrivateSessions()
		}
	}
}

func (st *liveProjectsState) refreshAll() {
	st.refreshProjects()
	st.loadPrivateSessions()
}

func (st *liveProjectsState) refreshProjects() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	st.loading = true
	st.mu.Unlock()
	st.bump()

	st.lc.Call("project.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.loading = false
		st.loaded = true
		if err != nil {
			st.errMsg = formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var res struct {
			Items []liveProject `json:"items"`
		}
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			st.errMsg = "解析项目列表失败：" + uErr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.projects = res.Items
		if st.selectedProjID == "" || st.findProjectLocked(st.selectedProjID) == nil {
			if active := st.lc.ProjectID(); active != "" && st.findProjectLocked(active) != nil {
				st.selectedProjID = active
			} else if len(res.Items) > 0 {
				st.selectedProjID = res.Items[0].ID
			} else {
				st.selectedProjID = ""
			}
		}
		selID := st.selectedProjID
		st.mu.Unlock()
		st.bump()
		if selID != "" {
			st.loadProjectSessions(selID)
		}
	})
}

func (st *liveProjectsState) loadPrivateSessions() {
	if st == nil || st.lc == nil {
		return
	}
	st.lc.Call("session.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError(formatLiveError(err))
			return
		}
		var res struct {
			Items []liveSession `json:"items"`
		}
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			st.setError("解析私人会话失败：" + uErr.Error())
			return
		}
		st.mu.Lock()
		st.privateSessions = res.Items
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveProjectsState) loadProjectSessions(projectID string) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.lc.Call("session.list", projectID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError(formatLiveError(err))
			return
		}
		var res struct {
			Items []liveSession `json:"items"`
		}
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			st.setError("解析项目会话失败：" + uErr.Error())
			return
		}
		st.mu.Lock()
		st.projectSessions[projectID] = res.Items
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveProjectsState) findProjectLocked(id string) *liveProject {
	for i := range st.projects {
		if st.projects[i].ID == id {
			p := st.projects[i]
			return &p
		}
	}
	return nil
}

func (st *liveProjectsState) setError(msg string) {
	st.mu.Lock()
	st.errMsg = msg
	if msg != "" {
		st.notice = ""
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) setNotice(msg string) {
	st.mu.Lock()
	st.notice = msg
	if msg != "" {
		st.errMsg = ""
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) selectProject(projectID string) {
	st.mu.Lock()
	st.selectedProjID = projectID
	st.form.Mode = "view"
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()
	st.bump()
	if projectID != "" {
		st.refreshProjectDetail(projectID)
		st.loadProjectSessions(projectID)
	}
}

func (st *liveProjectsState) refreshProjectDetail(projectID string) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.lc.Call("project.get", projectID, struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError(formatLiveError(err))
			return
		}
		var proj liveProject
		if uErr := json.Unmarshal(raw, &proj); uErr != nil {
			st.setError("解析项目详情失败：" + uErr.Error())
			return
		}
		st.upsertProject(proj)
	})
}

func (st *liveProjectsState) upsertProject(proj liveProject) {
	st.mu.Lock()
	replaced := false
	for i := range st.projects {
		if st.projects[i].ID == proj.ID {
			st.projects[i] = proj
			replaced = true
			break
		}
	}
	if !replaced {
		st.projects = append([]liveProject{proj}, st.projects...)
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) applyTemplateToForm(t liveProjectTemplate) {
	f := &st.form
	f.Description.Set(t.Description)
	f.Avatar.Set(p12NormalizeAvatar(t.Avatar))
	st.mu.Lock()
	f.Roots = slices.Clone(t.Roots)
	f.Permissions = slices.Clone(t.Permissions)
	st.mu.Unlock()
	f.NewRoot.Set("")
	f.LoopDev.Set(t.Loops.Development)
	f.LoopCollect.Set(t.Loops.Collection)
	f.LoopImprove.Set(t.Loops.Improvement)
	if t.Release == "reviewed" {
		f.ReleaseIdx.Set(1)
	} else {
		f.ReleaseIdx.Set(0)
	}
	if t.ReviewMode == "automatic" {
		f.ReviewIdx.Set(1)
	} else {
		f.ReviewIdx.Set(0)
	}
	f.MaxReworks.Set(clampReworks(t.MaxReworks))
}

func (st *liveProjectsState) startCreateProject() {
	st.mu.Lock()
	st.form.Mode = "create"
	st.form.EditingID = ""
	st.form.Revision = 0
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()

	st.form.Name.Set("")
	st.form.BotName.Set("")
	st.applyTemplateToForm(liveProjectTemplate{
		Avatar:     p12AvatarEng,
		Release:    "manual",
		ReviewMode: "manual",
		MaxReworks: 2,
	})
	st.bump()

	st.lc.Call("project.template", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError("读取默认项目模板失败：" + formatLiveError(err))
			return
		}
		var tmpl liveProjectTemplate
		if uErr := json.Unmarshal(raw, &tmpl); uErr != nil {
			st.setError("解析项目模板失败：" + uErr.Error())
			return
		}
		st.mu.Lock()
		stillCreating := st.form.Mode == "create" && st.form.Name.Peek() == "" && st.form.BotName.Peek() == ""
		st.mu.Unlock()
		if stillCreating {
			st.applyTemplateToForm(tmpl)
			st.bump()
		}
	})
}

func (st *liveProjectsState) startEditProject(proj liveProject) {
	st.mu.Lock()
	st.form.Mode = "edit"
	st.form.EditingID = proj.ID
	st.form.Revision = proj.Revision
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()

	st.populateFormFromProject(proj)
	st.bump()

	st.lc.Call("project.get", proj.ID, struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError(formatLiveError(err))
			return
		}
		var latest liveProject
		if uErr := json.Unmarshal(raw, &latest); uErr != nil {
			return
		}
		st.upsertProject(latest)
		st.mu.Lock()
		stillSame := st.form.Mode == "edit" && st.form.EditingID == latest.ID
		if stillSame {
			st.form.Revision = latest.Revision
		}
		st.mu.Unlock()
	})
}

func (st *liveProjectsState) populateFormFromProject(proj liveProject) {
	f := &st.form
	f.Name.Set(proj.Name)
	f.BotName.Set(proj.BotName)
	f.Description.Set(proj.Description)
	f.Avatar.Set(p12NormalizeAvatar(proj.Avatar))
	st.mu.Lock()
	f.Roots = slices.Clone(proj.Roots)
	f.Permissions = slices.Clone(proj.Permissions)
	st.mu.Unlock()
	f.NewRoot.Set("")
	f.LoopDev.Set(proj.Loops.Development)
	f.LoopCollect.Set(proj.Loops.Collection)
	f.LoopImprove.Set(proj.Loops.Improvement)
	if proj.Release == "reviewed" {
		f.ReleaseIdx.Set(1)
	} else {
		f.ReleaseIdx.Set(0)
	}
	if proj.ReviewMode == "automatic" {
		f.ReviewIdx.Set(1)
	} else {
		f.ReviewIdx.Set(0)
	}
	f.MaxReworks.Set(clampReworks(proj.MaxReworks))
}

func (st *liveProjectsState) cancelForm() {
	st.mu.Lock()
	st.form.Mode = "view"
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) addRootToForm() {
	root := strings.TrimSpace(st.form.NewRoot.Peek())
	if root == "" {
		return
	}
	st.mu.Lock()
	if !slices.Contains(st.form.Roots, root) {
		st.form.Roots = append(st.form.Roots, root)
	}
	st.mu.Unlock()
	st.form.NewRoot.Set("")
	st.bump()
}

func (st *liveProjectsState) removeRootFromForm(idx int) {
	st.mu.Lock()
	if idx >= 0 && idx < len(st.form.Roots) {
		st.form.Roots = append(st.form.Roots[:idx], st.form.Roots[idx+1:]...)
	}
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) togglePermission(capID string) {
	st.mu.Lock()
	cur := slices.Clone(st.form.Permissions)
	if idx := slices.Index(cur, capID); idx >= 0 {
		cur = append(cur[:idx], cur[idx+1:]...)
		// Enforce server dependency: removing execute removes write; removing files.read removes files.write.
		if capID == "execute" {
			cur = removeString(cur, "write")
		} else if capID == "workspace.files.read" {
			cur = removeString(cur, "workspace.files.write")
		}
	} else {
		cur = append(cur, capID)
		// Auto-include required base permission per server validation.
		if capID == "write" && !slices.Contains(cur, "execute") {
			cur = append(cur, "execute")
		} else if capID == "workspace.files.write" && !slices.Contains(cur, "workspace.files.read") {
			cur = append(cur, "workspace.files.read")
		}
	}
	st.form.Permissions = cur
	st.mu.Unlock()
	st.bump()
}

func removeString(list []string, target string) []string {
	if idx := slices.Index(list, target); idx >= 0 {
		return append(list[:idx], list[idx+1:]...)
	}
	return list
}

func clampReworks(n int) int {
	if n < 0 {
		return 0
	}
	if n > 3 {
		return 3
	}
	return n
}

func (st *liveProjectsState) buildFormPayload() (map[string]any, string) {
	f := &st.form
	name := strings.TrimSpace(f.Name.Peek())
	botName := strings.TrimSpace(f.BotName.Peek())
	if name == "" || botName == "" {
		return nil, "项目名称与 Bot 名称不能为空"
	}
	st.mu.Lock()
	roots := slices.Clone(f.Roots)
	perms := slices.Clone(f.Permissions)
	st.mu.Unlock()
	if pending := strings.TrimSpace(f.NewRoot.Peek()); pending != "" && !slices.Contains(roots, pending) {
		roots = append(roots, pending)
	}
	if roots == nil {
		roots = []string{}
	}
	if perms == nil {
		perms = []string{}
	}
	release := "manual"
	if f.ReleaseIdx.Peek() == 1 {
		release = "reviewed"
	}
	reviewMode := "manual"
	if f.ReviewIdx.Peek() == 1 {
		reviewMode = "automatic"
	}
	return map[string]any{
		"name":        name,
		"botName":     botName,
		"description": strings.TrimSpace(f.Description.Peek()),
		"avatar":      p12NormalizeAvatar(f.Avatar.Peek()),
		"loops": liveProjectLoops{
			Development: f.LoopDev.Peek(),
			Collection:  f.LoopCollect.Peek(),
			Improvement: f.LoopImprove.Peek(),
		},
		"permissions": perms,
		"roots":       roots,
		"release":     release,
		"reviewMode":  reviewMode,
		"maxReworks":  clampReworks(f.MaxReworks.Peek()),
	}, ""
}

func (st *liveProjectsState) submitForm() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	if st.submitting {
		st.mu.Unlock()
		return
	}
	mode := st.form.Mode
	editID := st.form.EditingID
	rev := st.form.Revision
	st.mu.Unlock()

	payload, valErr := st.buildFormPayload()
	if valErr != "" {
		st.setError(valErr)
		return
	}

	st.mu.Lock()
	st.submitting = true
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()
	st.bump()

	if mode == "create" {
		st.lc.Call("project.create", "", payload, st.lc.NewKey(), func(raw json.RawMessage, err error) {
			st.mu.Lock()
			st.submitting = false
			if err != nil {
				st.errMsg = "创建项目失败：" + formatLiveError(err)
				st.mu.Unlock()
				st.bump()
				return
			}
			st.mu.Unlock()
			var created liveProject
			if uErr := json.Unmarshal(raw, &created); uErr != nil {
				st.setError("解析新建项目响应失败：" + uErr.Error())
				return
			}
			st.upsertProject(created)
			st.mu.Lock()
			st.selectedProjID = created.ID
			st.form.Mode = "view"
			st.notice = "已创建项目「" + created.Name + "」并初始化长期会话"
			st.errMsg = ""
			st.mu.Unlock()
			st.bump()
			st.loadProjectSessions(created.ID)
		})
		return
	}

	st.lc.Call("project.update", editID, map[string]any{
		"revision": rev,
		"changes":  payload,
	}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.submitting = false
		if err != nil {
			st.errMsg = "保存项目配置失败：" + formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Unlock()
		var updated liveProject
		if uErr := json.Unmarshal(raw, &updated); uErr != nil {
			st.setError("解析更新响应失败：" + uErr.Error())
			return
		}
		st.upsertProject(updated)
		st.mu.Lock()
		st.selectedProjID = updated.ID
		st.form.Mode = "view"
		st.notice = fmt.Sprintf("已保存「%s」（授权版本 v%d）", updated.Name, updated.GrantVersion)
		st.errMsg = ""
		st.mu.Unlock()
		st.bump()
		st.loadProjectSessions(updated.ID)
	})
}

func (st *liveProjectsState) changeProjectState(proj liveProject, targetState string) {
	if st == nil || st.lc == nil || proj.ID == "" {
		return
	}
	st.mu.Lock()
	if st.submitting {
		st.mu.Unlock()
		return
	}
	st.submitting = true
	st.errMsg = ""
	st.notice = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("project.state", proj.ID, map[string]any{
		"revision": proj.Revision,
		"state":    targetState,
	}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.submitting = false
		if err != nil {
			st.errMsg = "切换项目状态失败：" + formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Unlock()
		var updated liveProject
		if uErr := json.Unmarshal(raw, &updated); uErr != nil {
			st.setError("解析项目状态失败：" + uErr.Error())
			return
		}
		st.upsertProject(updated)
		st.setNotice(fmt.Sprintf("项目「%s」状态已更新为 %s", updated.Name, liveProjectStateLabel(updated.State)))
	})
}

func (st *liveProjectsState) createTopic() {
	if st == nil || st.lc == nil {
		return
	}
	title := strings.TrimSpace(st.newTopicTitle.Peek())
	if title == "" {
		st.mu.Lock()
		st.topicErr = "请填写专题标题"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.mu.Lock()
	if st.topicSubmitting {
		st.mu.Unlock()
		return
	}
	st.topicSubmitting = true
	st.topicErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("session.topic", "", map[string]any{"title": title}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.topicSubmitting = false
		if err != nil {
			st.topicErr = "新建专题失败：" + formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Unlock()
		var sess liveSession
		if uErr := json.Unmarshal(raw, &sess); uErr != nil {
			st.mu.Lock()
			st.topicErr = "解析专题响应失败：" + uErr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.newTopicTitle.Set("")
		st.mu.Lock()
		st.privateSessions = append(st.privateSessions, sess)
		st.notice = "已新建专题「" + sess.Title + "」"
		st.topicErr = ""
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveProjectsState) startRenameTopic(sess liveSession) {
	st.renamingID.Set(sess.ID)
	st.renameTitle.Set(sess.Title)
	st.mu.Lock()
	st.topicErr = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) commitRenameTopic(sess liveSession) {
	title := strings.TrimSpace(st.renameTitle.Peek())
	if title == "" {
		st.mu.Lock()
		st.topicErr = "请填写专题标题"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.editTopic(sess, &title, nil, func() {
		st.renamingID.Set("")
		st.renameTitle.Set("")
	})
}

func (st *liveProjectsState) toggleArchiveTopic(sess liveSession) {
	next := !sess.Archived
	st.editTopic(sess, nil, &next, nil)
}

func (st *liveProjectsState) editTopic(sess liveSession, title *string, archived *bool, onOK func()) {
	if st == nil || st.lc == nil {
		return
	}
	params := map[string]any{
		"id":       sess.ID,
		"revision": sess.Revision,
	}
	if title != nil {
		params["title"] = *title
	}
	if archived != nil {
		params["archived"] = *archived
	}
	st.lc.Call("session.edit", "", params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.topicErr = "更新专题失败：" + formatLiveError(err)
			st.mu.Unlock()
			st.bump()
			return
		}
		var updated liveSession
		if uErr := json.Unmarshal(raw, &updated); uErr != nil {
			st.mu.Lock()
			st.topicErr = "解析专题响应失败：" + uErr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Lock()
		for i := range st.privateSessions {
			if st.privateSessions[i].ID == updated.ID {
				st.privateSessions[i] = updated
				break
			}
		}
		st.topicErr = ""
		st.mu.Unlock()
		if onOK != nil {
			onOK()
		}
		st.bump()
	})
}

func (st *liveProjectsState) openVerifiedSession(projectID, sessionID string) {
	if st == nil || st.lc == nil || st.app == nil {
		return
	}
	st.lc.Call("session.get", projectID, map[string]any{"sessionId": sessionID}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.setError("打开会话失败：" + formatLiveError(err))
			return
		}
		var verified liveSession
		if uErr := json.Unmarshal(raw, &verified); uErr != nil {
			st.setError("解析会话信息失败：" + uErr.Error())
			return
		}
		targetProj := ""
		if verified.ProjectID != nil {
			targetProj = *verified.ProjectID
		}
		st.lc.OpenSession(targetProj, verified.ID)
		st.app.GoTo(1)
	})
}

func liveProjectStateLabel(state string) string {
	switch state {
	case "active":
		return "运行中"
	case "paused":
		return "已暂停"
	case "archived":
		return "已归档"
	default:
		return state
	}
}

func liveSessionRoleLabel(role string) string {
	switch role {
	case "private":
		return "私人主聊"
	case "topic":
		return "私人专题"
	case "main":
		return "项目主聊"
	case "listener":
		return "项目监听"
	case "planner":
		return "项目统筹"
	case "reviewer":
		return "独立审查"
	case "executor":
		return "执行会话"
	default:
		return role
	}
}

func liveSessionWritable(proj *liveProject, sess liveSession) bool {
	if sess.Archived {
		return false
	}
	if proj != nil && proj.State != "active" {
		return false
	}
	return sess.Role == "private" || sess.Role == "topic" || sess.Role == "main"
}

func liveProjectsPageDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveProjectsStateOf(a, lc)
	p := palette(false)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= 820 }

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical), s.Background(p.Card), s.Font(kitFontSans), s.MinHeight(0),
	)).Children(func() {
		liveProjectsHeader(st, p)
		ui.Dynamic(func() {
			_ = st.watch()
			isNarrow := narrow()
			if isNarrow {
				ui.ScrollView().Style(s.Of(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16),
				)).Children(func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
						liveProjectsLeftColumn(st, p, true)
						liveProjectsRightColumn(st, p)
					})
				})
				return
			}
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal),
			)).Children(func() {
				ui.ScrollView().Style(s.Of(
					s.Width(296), s.Height(s.Fill), s.NoShrink(true),
					s.Padding(16, 14, 24, 16),
					s.BorderWidth(0, 1, 0, 0), s.BorderColor(p.Line),
				)).Children(func() {
					liveProjectsLeftColumn(st, p, false)
				})
				ui.ScrollView().Style(s.Of(
					s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
					s.Padding(20, 28, 36, 28),
				)).Children(func() {
					liveProjectsRightColumn(st, p)
				})
			})
		})
	})
}

func liveProjectsHeader(st *liveProjectsState, p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 24), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2), s.MinWidth(0))).Children(func() {
			kitHeading(false, "项目与会话工作台")
			kitSub(false, "连接本机服务 · 管理项目 Bot、目录权限与长期角色会话")
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true))).Children(func() {
			kitButton(false, kitBtnSecondary, "刷新", func() {
				st.refreshAll()
			})
			kitButton(false, kitBtnPrimary, "新建项目 Bot", func() {
				st.startCreateProject()
			})
		})
	})
}

func liveProjectsLeftColumn(st *liveProjectsState, p Colors, narrow bool) {
	st.mu.Lock()
	projects := slices.Clone(st.projects)
	selectedID := st.selectedProjID
	priv := slices.Clone(st.privateSessions)
	showArchProj := st.showArchived
	showArchTopics := st.showArchTopics
	topicErr := st.topicErr
	submittingTopic := st.topicSubmitting
	st.mu.Unlock()

	renaming := st.renamingID.Get()

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
		// Section 1: Private sessions & topics
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			)).Children(func() {
				kitGroupTitle(false, "站长私人会话与专题")
				kitButton(false, kitBtnGhost, func() string {
					if showArchTopics {
						return "隐藏已归档"
					}
					return "显示已归档"
				}(), func() {
					st.mu.Lock()
					st.showArchTopics = !st.showArchTopics
					st.mu.Unlock()
					st.bump()
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Direction(s.Horizontal), s.Align(s.Center))).Children(func() {
				in := kitInput(false, st.newTopicTitle, "新专题标题…")
				in.Style(s.Grow(1), s.MinWidth(0))
				btnLabel := "新建"
				if submittingTopic {
					btnLabel = "创建中…"
				}
				kitButton(false, kitBtnSecondary, btnLabel, func() {
					st.createTopic()
				}).Disabled(submittingTopic)
			})
			if topicErr != "" {
				ui.Text(topicErr).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.TextColor(kitToneText(false, kitToneErr)),
				)
			}
			for _, sess := range priv {
				if sess.Archived && !showArchTopics {
					continue
				}
				sess := sess
				active := st.lc.ProjectID() == "" && st.lc.SessionID() == sess.ID
				bg := s.Transparent
				if active {
					bg = p.Active()
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(6, 8), s.Radius(kitRadiusSmall),
					s.Background(bg), s.Gap(4),
				)).Children(func() {
					if renaming == sess.ID {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Direction(s.Horizontal), s.Align(s.Center))).Children(func() {
							in := kitInput(false, st.renameTitle, "专题标题")
							in.Style(s.Grow(1), s.MinWidth(0))
							kitButton(false, kitBtnPrimary, "保存", func() { st.commitRenameTopic(sess) })
							kitButton(false, kitBtnGhost, "取消", func() { st.renamingID.Set("") })
						})
					} else {
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
						)).Children(func() {
							rowBtn := ui.Row().Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
								s.Cursor(s.CursorPointer),
							)).Children(func() {
								if sess.Role == "private" {
									avatar(true, 16)
								} else {
									icon("message-square", 14, p.Muted)
								}
								title := sess.Title
								if title == "" {
									title = sess.ID
								}
								ui.Text(title).Style(
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
									s.TextColor(p.Ink), s.MaxLines(1), s.Grow(1), s.MinWidth(0),
								)
								if sess.Archived {
									kitTag(false, "已归档")
								}
							})
							rowBtn.OnClick(func() {
								st.openVerifiedSession("", sess.ID)
							})
							if sess.Role == "topic" {
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(2), s.NoShrink(true))).Children(func() {
									kitButton(false, kitBtnGhost, "命名", func() { st.startRenameTopic(sess) })
									archLabel := "归档"
									if sess.Archived {
										archLabel = "恢复"
									}
									kitButton(false, kitBtnGhost, archLabel, func() { st.toggleArchiveTopic(sess) })
								})
							}
						})
					}
				})
			}
		})

		kitDivider(false)

		// Section 2: Project Bots list
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			)).Children(func() {
				kitGroupTitle(false, "项目 Bots")
				kitButton(false, kitBtnGhost, func() string {
					if showArchProj {
						return "隐藏已归档"
					}
					return "显示已归档"
				}(), func() {
					st.mu.Lock()
					st.showArchived = !st.showArchived
					st.mu.Unlock()
					st.bump()
				})
			})
			visibleCount := 0
			for _, proj := range projects {
				if proj.State == "archived" && !showArchProj {
					continue
				}
				visibleCount++
				proj := proj
				active := proj.ID == selectedID
				bg := s.Transparent
				if active {
					bg = p.Active()
				}
				row := ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Padding(8, 10), s.Radius(kitRadiusSmall),
					s.Background(bg), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
				)).Children(func() {
					p12Avatar(proj.Avatar, 20)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(proj.Name).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.FontWeight(s.Medium), s.TextColor(p.Ink), s.MaxLines(1),
						)
						ui.Text(proj.BotName).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(11)),
							s.TextColor(p.Muted), s.MaxLines(1),
						)
					})
					if proj.State != "active" {
						kitTag(false, liveProjectStateLabel(proj.State))
					}
				})
				row.OnClick(func() {
					st.selectProject(proj.ID)
				})
			}
			if visibleCount == 0 {
				ui.Text("暂无可用项目").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
				)
			}
			_ = narrow
		})
	})
}

func liveProjectsRightColumn(st *liveProjectsState, p Colors) {
	st.mu.Lock()
	loading := st.loading
	loaded := st.loaded
	mode := st.form.Mode
	errMsg := st.errMsg
	notice := st.notice
	selProj := st.findProjectLocked(st.selectedProjID)
	var sessions []liveSession
	if selProj != nil {
		sessions = slices.Clone(st.projectSessions[selProj.ID])
	}
	projectsCount := len(st.projects)
	st.mu.Unlock()

	ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(720), s.Gap(16))).Children(func() {
		if errMsg != "" {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
				s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(kitToneText(false, kitToneErr)),
			)).Children(func() {
				ui.Text(errMsg).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.TextColor(kitToneText(false, kitToneErr)),
				)
			})
		}
		if notice != "" {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusInner),
				s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(kitToneText(false, kitToneLive)),
			)).Children(func() {
				ui.Text(notice).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.TextColor(kitToneText(false, kitToneLive)),
				)
			})
		}

		if mode == "create" || mode == "edit" {
			liveProjectFormDraw(st, p, mode == "create")
			return
		}

		if !loaded && loading {
			kitMuted(false, "正在从本机服务加载项目与会话…")
			return
		}

		if projectsCount == 0 || selProj == nil {
			liveProjectsEmptyGuide(st, p)
			return
		}

		liveProjectDetailDraw(st, p, *selProj, sessions)
	})
}

func liveProjectsEmptyGuide(st *liveProjectsState, p Colors) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(28), s.Radius(kitRadiusCard),
		kitCardStyle(false), s.Gap(12), s.Align(s.Start),
	)).Children(func() {
		p12Avatar(p12AvatarEng, 36)
		kitHeading(false, "服务中暂无项目 Bot")
		kitSub(false, "创建第一个项目 Bot 后，服务将自动初始化日常主聊、项目监听、项目统筹与独立审查四个长期会话。")
		kitButton(false, kitBtnPrimary, "创建第一个项目 Bot", func() {
			st.startCreateProject()
		})
	})
}

func liveProjectDetailDraw(st *liveProjectsState, p Colors, proj liveProject, sessions []liveSession) {
	st.mu.Lock()
	submitting := st.submitting
	st.mu.Unlock()

	var mainSess *liveSession
	for i := range sessions {
		if sessions[i].Role == "main" {
			mainSess = &sessions[i]
			break
		}
	}

	// Project header card
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Radius(kitRadiusCard), kitCardStyle(false), s.Gap(14),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.MinWidth(0))).Children(func() {
				p12Avatar(proj.Avatar, 36)
				ui.Column().Style(s.Of(s.Gap(2), s.MinWidth(0))).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
						kitHeading(false, proj.Name)
						kitTag(false, liveProjectStateLabel(proj.State))
					})
					kitSub(false, fmt.Sprintf("Bot：%s · 授权版本 v%d · 修订 r%d", proj.BotName, proj.GrantVersion, proj.Revision))
				})
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.NoShrink(true))).Children(func() {
				if mainSess != nil {
					ms := *mainSess
					kitButton(false, kitBtnPrimary, "进入项目主聊", func() {
						st.openVerifiedSession(proj.ID, ms.ID)
					})
				}
				kitButton(false, kitBtnSecondary, "编辑配置", func() {
					st.startEditProject(proj)
				})
			})
		})

		if strings.TrimSpace(proj.Description) != "" {
			kitBody(false, proj.Description)
		}

		// State controls
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			if proj.State == "active" {
				kitButton(false, kitBtnSecondary, "暂停项目", func() {
					st.changeProjectState(proj, "paused")
				}).Disabled(submitting)
			} else {
				kitButton(false, kitBtnSecondary, "恢复项目", func() {
					st.changeProjectState(proj, "active")
				}).Disabled(submitting)
			}
			if proj.State != "archived" {
				kitButton(false, kitBtnDanger, "归档项目", func() {
					st.changeProjectState(proj, "archived")
				}).Disabled(submitting)
			}
		})

		kitDivider(false)

		// Authorized roots & capabilities
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			kitLabel(false, "已授权目录")
			if len(proj.Roots) == 0 {
				kitMuted(false, "未配置授权目录（只读问答模式）")
			} else {
				for _, root := range proj.Roots {
					kitMono(false, root)
				}
			}
		})

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			kitLabel(false, "服务端能力授权")
			if len(proj.Permissions) == 0 {
				kitMuted(false, "暂无附加能力授权")
			} else {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, perm := range proj.Permissions {
						kitPill(false, liveCapabilityLabel(perm))
					}
				})
			}
			kitMuted(false, fmt.Sprintf(
				"循环：开发=%s · 收集=%s · 改进=%s · 交付=%s · 审查=%s · 最多返工=%d",
				liveBoolLabel(proj.Loops.Development),
				liveBoolLabel(proj.Loops.Collection),
				liveBoolLabel(proj.Loops.Improvement),
				proj.Release,
				proj.ReviewMode,
				proj.MaxReworks,
			))
		})
	})

	// Project sessions list
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Radius(kitRadiusCard), kitCardStyle(false), s.Gap(10),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		)).Children(func() {
			kitHeading(false, "项目会话")
			kitSub(false, "点击进入聊天视图；后台角色会话按服务端规则只读")
		})
		if len(sessions) == 0 {
			kitMuted(false, "暂无会话记录")
		} else {
			for _, sess := range sessions {
				sess := sess
				writable := liveSessionWritable(&proj, sess)
				row := ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Padding(10, 12), s.Radius(kitRadiusSmall),
					s.Background(p.Elevated), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(8), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(p.Hover())),
				)).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0))).Children(func() {
						icon("message-square", 15, p.Muted)
						ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
							ui.Text(sess.Title).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
								s.FontWeight(s.Medium), s.TextColor(p.Ink), s.MaxLines(1),
							)
							kitMuted(false, liveSessionRoleLabel(sess.Role)+" · "+sess.ID)
						})
					})
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
						if !writable {
							kitTag(false, "只读")
						}
						if sess.Archived {
							kitTag(false, "已归档")
						}
						kitButton(false, kitBtnSecondary, "打开", func() {
							st.openVerifiedSession(proj.ID, sess.ID)
						})
					})
				})
				row.OnClick(func() {
					st.openVerifiedSession(proj.ID, sess.ID)
				})
			}
		}
	})
}

func liveProjectFormDraw(st *liveProjectsState, p Colors, creating bool) {
	st.mu.Lock()
	submitting := st.submitting
	st.mu.Unlock()

	f := &st.form
	title := "编辑项目 Bot"
	submitLabel := "保存配置"
	if creating {
		title = "新建项目 Bot"
		submitLabel = "创建项目 Bot"
	}
	if submitting {
		submitLabel = "提交中…"
	}

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Radius(kitRadiusCard), kitCardStyle(false), s.Gap(14),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		)).Children(func() {
			kitHeading(false, title)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
				kitButton(false, kitBtnSecondary, "取消", func() {
					st.cancelForm()
				})
				kitButton(false, kitBtnPrimary, submitLabel, func() {
					st.submitForm()
				}).Disabled(submitting)
			})
		})

		// Avatar picker
		ui.Column().Style(s.Of(s.Gap(6))).Children(func() {
			kitLabel(false, "Bot 头像")
			curAvatar := f.Avatar.Get()
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
				for _, ch := range p12AvatarChoices {
					ch := ch
					borderCol := p.Line
					if curAvatar == ch.ID {
						borderCol = p.Ink
					}
					btn := ui.Box().Style(s.Of(
						s.Padding(6), s.Radius(kitRadiusSmall),
						s.BorderWidth(1.5), s.BorderColor(borderCol),
						s.Cursor(s.CursorPointer),
					)).Children(func() {
						p12Avatar(ch.ID, 28)
					})
					btn.OnClick(func() {
						f.Avatar.Set(ch.ID)
					})
				}
			})
		})

		// Name & BotName
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				kitLabel(false, "项目名称")
				in := kitInput(false, f.Name, "例如：RoamBlocks")
				in.Style(s.Width(s.Fill))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				kitLabel(false, "Bot 名称")
				in := kitInput(false, f.BotName, "例如：RoamBlocks 工程 Bot")
				in.Style(s.Width(s.Fill))
			})
		})

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			kitLabel(false, "项目简介")
			in := kitInput(false, f.Description, "可选，描述项目职责与边界")
			in.Style(s.Width(s.Fill))
		})

		// Roots
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			kitLabel(false, "授权项目目录（须为服务端 trustedRoots 内的绝对路径）")
			st.mu.Lock()
			roots := slices.Clone(f.Roots)
			st.mu.Unlock()
			for i, root := range roots {
				idx := i
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Padding(6, 10), s.Radius(kitRadiusSmall),
					s.Background(p.Elevated), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				)).Children(func() {
					kitMono(false, root)
					kitButton(false, kitBtnGhost, "移除", func() {
						st.removeRootFromForm(idx)
					})
				})
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
				in := kitInput(false, f.NewRoot, "输入本机绝对目录路径…")
				in.Style(s.Grow(1), s.MinWidth(0))
				kitButton(false, kitBtnSecondary, "添加目录", func() {
					st.addRootToForm()
				})
			})
		})

		// Permissions
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			kitLabel(false, "服务端权限授权")
			st.mu.Lock()
			perms := slices.Clone(f.Permissions)
			st.mu.Unlock()
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
				for _, spec := range liveProjectCapabilities {
					spec := spec
					selected := slices.Contains(perms, spec.ID)
					kind := kitBtnSecondary
					if selected {
						kind = kitBtnPrimary
					}
					kitButton(false, kind, spec.Label, func() {
						st.togglePermission(spec.ID)
					})
				}
			})
		})

		// Loops
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			kitLabel(false, "自主循环")
			liveSwitchRow("开发循环 (development)", f.LoopDev)
			liveSwitchRow("收集循环 (collection)", f.LoopCollect)
			liveSwitchRow("改进循环 (improvement)", f.LoopImprove)
		})

		// Release, ReviewMode, MaxReworks
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(16))).Children(func() {
			ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
				kitLabel(false, "交付发布方式")
				kitSegmented(false, []string{"手动 (manual)", "经审查 (reviewed)"}, f.ReleaseIdx)
			})
			ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
				kitLabel(false, "独立审查模式")
				kitSegmented(false, []string{"手动 (manual)", "自动 (automatic)"}, f.ReviewIdx)
			})
			ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
				kitLabel(false, "最大返工次数："+strconv.Itoa(clampReworks(f.MaxReworks.Get())))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
					for n := 0; n <= 3; n++ {
						n := n
						kind := kitBtnSecondary
						if f.MaxReworks.Get() == n {
							kind = kitBtnPrimary
						}
						kitButton(false, kind, strconv.Itoa(n), func() {
							f.MaxReworks.Set(n)
						})
					}
				})
			})
		})
	})
}

func liveSwitchRow(label string, on *ui.Signal[bool]) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
	)).Children(func() {
		kitBody(false, label)
		kitSwitch(false, on)
	})
}

func liveCapabilityLabel(id string) string {
	for _, c := range liveProjectCapabilities {
		if c.ID == id {
			return c.Label
		}
	}
	return id
}

func liveBoolLabel(v bool) string {
	if v {
		return "开"
	}
	return "关"
}
