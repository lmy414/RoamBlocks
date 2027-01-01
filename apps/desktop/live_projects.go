package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

const liveProjectsLocalKey = "live.projects"

func init() {
	registerLivePage(12, liveProjectsPageDraw)
	registerLiveProjectEntry(openLiveProjectEditor)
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

// liveProjectsState holds the per-App real-mode project & session hub state.
type liveProjectsState struct {
	app *App
	lc  *liveClient

	mu              sync.Mutex
	loaded          bool
	loading         bool
	submitting      bool
	pickingRoot     bool
	topicSubmitting bool
	projects        []liveProject
	selectedProjID  string
	privateSessions []liveSession
	projectSessions map[string][]liveSession
	errMsg          string
	topicErr        string
	unsubEvents     func()
	openGen         uint64
	projectsGen     uint64
	privateGen      uint64
	sessionLoads    map[string]bool
	sessionDirty    map[string]bool
	showTopics      *ui.Signal[bool]
	showArchTopics  *ui.Signal[bool]

	rev           *ui.Signal[uint64]
	newTopicTitle *ui.Signal[string]
	renamingID    *ui.Signal[string]
	renameTitle   *ui.Signal[string]
	form          *liveProjectForm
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
			sessionLoads:    map[string]bool{},
			sessionDirty:    map[string]bool{},
			showTopics:      ui.NewSignal(false),
			showArchTopics:  ui.NewSignal(false),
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
			st.refreshProjectSessions(*ev.ProjectID)
		}
	case "session.created", "session.changed":
		if ev.ProjectID != nil && *ev.ProjectID != "" {
			st.refreshProjectSessions(*ev.ProjectID)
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
	st.projectsGen++
	gen := st.projectsGen
	st.mu.Unlock()

	st.lc.Call("project.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if gen != st.projectsGen {
			st.mu.Unlock()
			return
		}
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
		// A write receipt may have arrived since this list request started.
		for i, row := range res.Items {
			if current := st.findProjectLocked(row.ID); current != nil && current.Revision > row.Revision {
				res.Items[i] = *current
			}
		}
		st.projects = res.Items
		if st.findProjectLocked(st.selectedProjID) == nil {
			st.selectedProjID = ""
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
	st.mu.Lock()
	st.privateGen++
	gen := st.privateGen
	st.mu.Unlock()
	st.lc.Call("session.list", "", map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		latest := gen == st.privateGen
		st.mu.Unlock()
		if !latest {
			return
		}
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
	st.readProjectSessions(projectID, false)
}

func (st *liveProjectsState) refreshProjectSessions(projectID string) {
	st.readProjectSessions(projectID, true)
}

func (st *liveProjectsState) readProjectSessions(projectID string, changed bool) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.mu.Lock()
	if st.sessionLoads[projectID] {
		if changed {
			st.sessionDirty[projectID] = true
		}
		st.mu.Unlock()
		return
	}
	st.sessionLoads[projectID] = true
	st.mu.Unlock()
	st.lc.Call("session.list", projectID, map[string]any{"limit": 100}, "", func(raw json.RawMessage, err error) {
		var res struct {
			Items []liveSession `json:"items"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		st.mu.Lock()
		delete(st.sessionLoads, projectID)
		dirty := st.sessionDirty[projectID]
		delete(st.sessionDirty, projectID)
		if err == nil {
			st.projectSessions[projectID] = res.Items
		}
		st.mu.Unlock()
		if err != nil {
			st.setError("无法读取项目会话：" + formatLiveError(err))
		} else {
			st.bump()
		}
		if dirty {
			st.loadProjectSessions(projectID)
		}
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
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) selectProject(projectID string) {
	st.mu.Lock()
	if st.submitting || st.form != nil {
		st.mu.Unlock()
		return
	}
	st.selectedProjID = projectID
	st.errMsg = ""
	st.mu.Unlock()
	if projectID != "" {
		st.loadProjectSessions(projectID)
	}
	st.bump()
}

func (st *liveProjectsState) upsertProject(proj liveProject) {
	st.mu.Lock()
	replaced := false
	for i := range st.projects {
		if st.projects[i].ID == proj.ID {
			if st.projects[i].Revision <= proj.Revision {
				st.projects[i] = proj
			}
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
		st.bump()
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
		st.upsertPrivateSessionLocked(sess)
		st.privateGen++
		st.topicErr = ""
		st.mu.Unlock()
		st.bump()
		st.loadPrivateSessions()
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
		st.upsertPrivateSessionLocked(updated)
		st.privateGen++
		st.topicErr = ""
		st.mu.Unlock()
		if onOK != nil {
			onOK()
		}
		st.bump()
		st.loadPrivateSessions()
	})
}

func (st *liveProjectsState) upsertPrivateSessionLocked(sess liveSession) {
	for i, item := range st.privateSessions {
		if item.ID == sess.ID {
			if item.Revision <= sess.Revision {
				st.privateSessions[i] = sess
			}
			return
		}
	}
	st.privateSessions = append(st.privateSessions, sess)
}

func (st *liveProjectsState) openVerifiedSession(projectID, sessionID string) {
	if st == nil || st.lc == nil || st.app == nil || sessionID == "" {
		return
	}
	st.mu.Lock()
	st.openGen++
	gen := st.openGen
	st.mu.Unlock()
	page, fromProject, fromSession := st.app.Page(), st.lc.ProjectID(), st.lc.SessionID()
	st.lc.Call("session.get", projectID, map[string]any{"sessionId": sessionID}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		latest := gen == st.openGen
		st.mu.Unlock()
		if !latest || st.app.Page() != page || st.lc.ProjectID() != fromProject || st.lc.SessionID() != fromSession {
			return
		}
		var verified liveSession
		if err == nil && (json.Unmarshal(raw, &verified) != nil || verified.ID != sessionID ||
			(projectID == "" && verified.ProjectID != nil) ||
			(projectID != "" && (verified.ProjectID == nil || *verified.ProjectID != projectID))) {
			err = fmt.Errorf("会话归属不符")
		}
		if err != nil {
			st.setError("打开会话失败：" + formatLiveError(err))
			return
		}
		st.lc.OpenSession(projectID, verified.ID)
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
