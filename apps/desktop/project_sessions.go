package main

// 会话的新建、改名、归档、恢复、删除及历史联动（#129）。
// 草稿仍保存在 Session.Draft 上，按稳定会话编号隔离；归档与恢复不改草稿。

import (
	"errors"
	"fmt"
	"strings"
)

func defaultTitleForRole(role, projectName string) string {
	if role == RoleMain && strings.TrimSpace(projectName) != "" {
		return strings.TrimSpace(projectName)
	}
	if title, ok := roleDefaultTitles[role]; ok {
		return title
	}
	return "会话"
}

func isKnownSessionRole(role string) bool {
	switch role {
	case RoleMain, RoleListener, RolePlanner, RoleReviewer, RoleExecutor:
		return true
	}
	return false
}

func sessionProjectArchived(d *Demo, s *Session) bool {
	if d == nil || s == nil {
		return false
	}
	c := d.Contact(s.ContactID)
	return c != nil && c.Kind == ContactKindBot && c.Profile != nil && c.Profile.Archived
}

func isPrimarySession(s *Session) bool {
	if s == nil {
		return false
	}
	if s.ID == SessionMioMain || s.ID == SessionBotMain {
		return true
	}
	if s.Role == RoleMain {
		return true
	}
	return s.Kind == SessionKindMio || s.Kind == SessionKindBot
}

func isBuiltInSessionID(id string) bool {
	switch id {
	case SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview:
		return true
	}
	return false
}

// sessionLinkBlocker 阻止归档/删除被任务、子会话或跳转块引用的会话，避免引用悬空。
// 一期固定界面仍使用 SessionCoord/Dev/Review，单独保护。
func sessionLinkBlocker(d *Demo, s *Session, action string) error {
	if s == nil {
		return errors.New("会话不存在")
	}
	if !isPrimarySession(s) && isBuiltInSessionID(s.ID) {
		return fmt.Errorf("一期固定会话不能%s", action)
	}
	if strings.TrimSpace(s.TaskID) != "" {
		return fmt.Errorf("会话已关联任务，不能%s", action)
	}
	for _, task := range d.Tasks {
		if task != nil && task.SessionID == s.ID {
			return fmt.Errorf("会话被任务 %s 引用，不能%s", task.ID, action)
		}
	}
	for _, other := range d.Sessions {
		if other == nil || other.ID == s.ID {
			continue
		}
		if other.ParentID == s.ID {
			return fmt.Errorf("会话仍有子会话 %s，不能%s", other.ID, action)
		}
		for _, msg := range other.Messages {
			if msg == nil {
				continue
			}
			for _, block := range msg.Blocks {
				if block.TargetSessionID == s.ID {
					return fmt.Errorf("会话被其他消息引用，不能%s", action)
				}
			}
		}
	}
	return nil
}

// appendProjectSession 校验并追加一条会话；notify 为 false 由调用方统一通知。
func (d *Demo) appendProjectSession(spec SessionSpec, notify bool) (*Session, error) {
	projectID := strings.TrimSpace(spec.ProjectID)
	contact := d.Contact(projectID)
	if contact == nil {
		return nil, errProjectNotFound
	}
	if contact.Kind != ContactKindBot || contact.Profile == nil {
		return nil, errors.New("只能为项目 Bot 新建会话")
	}
	if contact.Profile.Archived {
		return nil, errProjectArchived
	}
	role := strings.TrimSpace(spec.Role)
	if !isKnownSessionRole(role) {
		return nil, fmt.Errorf("不支持的会话角色 %q", spec.Role)
	}
	for _, existing := range d.Sessions {
		if existing == nil || existing.ContactID != projectID {
			continue
		}
		existingRole := existing.Role
		if existingRole == "" {
			existingRole = defaultRoleForKind(existing.Kind)
		}
		if role == RoleMain && existingRole == RoleMain {
			return nil, errors.New("主会话已存在")
		}
		if role == RoleListener && existingRole == RoleListener {
			return nil, errors.New("监听会话已存在")
		}
	}
	parentID := strings.TrimSpace(spec.ParentID)
	if parentID != "" {
		parent := d.Session(parentID)
		if parent == nil {
			return nil, errors.New("父会话不存在")
		}
		if parent.ContactID != projectID {
			return nil, errors.New("父会话不属于同一项目")
		}
		if parent.Archived {
			return nil, errors.New("父会话已归档")
		}
	}
	cc := d.ensureModelConfig()
	roleCfg, ok := d.ProjectRole(projectID, role)
	if !ok {
		return nil, errors.New("项目角色配置不存在")
	}
	model := strings.TrimSpace(spec.Model)
	modelExplicit := model != ""
	if model == "" {
		model = strings.TrimSpace(roleCfg.Model)
	}
	model, err := validateProjectModel(model)
	if err != nil {
		return nil, err
	}
	rawEffort := strings.TrimSpace(spec.Effort)
	effortExplicit := rawEffort != ""
	if rawEffort == "" {
		rawEffort = roleCfg.Effort
	}
	effort, err := NormalizeEffort(rawEffort)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(spec.Title)
	if title == "" {
		title = defaultTitleForRole(role, contact.Name)
	}
	session := &Session{
		ID:          d.nextSessionID(),
		ContactID:   projectID,
		Kind:        kindForRole(role),
		Role:        role,
		Title:       title,
		RoleLabel:   roleSessionLabels[role],
		Model:       model,
		Effort:      EffortLabel(effort),
		Placeholder: "发消息，@ 或 /",
		ParentID:    parentID,
	}
	if modelExplicit || effortExplicit {
		ov := cc.SessionOverrides[session.ID]
		if modelExplicit {
			ov.Model = model
		}
		if effortExplicit {
			ov.Effort = effort
		}
		cc.SessionOverrides[session.ID] = ov
	}
	if strings.TrimSpace(spec.TaskID) != "" {
		session.TaskID = normalizeTaskID(spec.TaskID)
	}
	session.TaskLink = strings.TrimSpace(spec.TaskLink)
	d.Sessions = append(d.Sessions, session)
	if notify {
		d.bump()
	}
	return session, nil
}

// CreateSession 按角色新建会话；title 为空时取角色的默认标题。
func (d *Demo) CreateSession(projectID, role, title string) (*Session, error) {
	return d.CreateSessionWith(SessionSpec{ProjectID: projectID, Role: role, Title: title})
}

// CreateSessionWith 按完整参数新建会话，可指定模型、父会话和任务链接。
func (d *Demo) CreateSessionWith(spec SessionSpec) (*Session, error) {
	return d.appendProjectSession(spec, true)
}

// CreateExecutionSession 新建一个独立执行会话，可挂在指定统筹会话下；模型取项目默认。
func (d *Demo) CreateExecutionSession(projectID, title, parentID string) (*Session, error) {
	return d.CreateSessionWith(SessionSpec{
		ProjectID: projectID,
		Role:      RoleExecutor,
		Title:     title,
		ParentID:  parentID,
	})
}

// SetSessionModel 单独调整一个会话的模型与推理档位，不影响项目配置或其他会话。
func (d *Demo) SetSessionModel(sessionID, model, effort string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	if sessionProjectArchived(d, s) {
		return errProjectArchived
	}
	if s.Archived {
		return errors.New("会话已归档")
	}
	cleanModel, err := validateProjectModel(model)
	if err != nil {
		return err
	}
	canonical, err := NormalizeEffort(effort)
	if err != nil {
		return err
	}
	if cur, _ := d.ResolveSessionModel(sessionID); cur.Model == cleanModel && cur.Effort == canonical {
		return nil
	}
	cc := d.ensureModelConfig()
	cc.SessionOverrides[sessionID] = SessionModelOverride{Model: cleanModel, Effort: canonical}
	d.syncModelEffective()
	d.bump()
	return nil
}

func archivedHistoryID(sessionID string) string {
	return "hs-" + sessionID
}

// RenameSession 修改会话标题；稳定 ID、消息与草稿不变，归档生成的联动历史同步改名。
func (d *Demo) RenameSession(sessionID, title string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	if sessionProjectArchived(d, s) {
		return errProjectArchived
	}
	clean := strings.TrimSpace(title)
	if clean == "" {
		return errors.New("会话标题不能为空")
	}
	if s.Title == clean {
		return nil
	}
	s.Title = clean
	historyID := archivedHistoryID(sessionID)
	for i := range d.History {
		if d.History[i].ID == historyID {
			d.History[i].Title = clean
		}
	}
	d.bump()
	return nil
}

// ArchiveSession 归档一个非主会话，并在历史面板生成或复用联动记录。
func (d *Demo) ArchiveSession(sessionID string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	if isPrimarySession(s) {
		return errors.New("主会话不可归档")
	}
	if sessionProjectArchived(d, s) {
		return errProjectArchived
	}
	if err := sessionLinkBlocker(d, s, "归档"); err != nil {
		return err
	}
	if s.Archived {
		return nil
	}
	s.Archived = true
	linked := false
	for _, e := range d.History {
		if e.SessionID == sessionID {
			linked = true
			break
		}
	}
	if !linked {
		entry := HistoryEntry{
			ID:        archivedHistoryID(sessionID),
			SessionID: sessionID,
			ContactID: s.ContactID,
			Title:     s.Title,
			Desc:      "已归档 · " + SessionRoleDisplay(s.Role),
			Time:      "刚刚",
		}
		d.History = append([]HistoryEntry{entry}, d.History...)
	}
	if d.SessionID == sessionID {
		d.SessionID = d.fallbackActiveSessionID(s.ContactID)
	}
	d.bump()
	return nil
}

// RestoreSession 恢复已归档会话并撤回自动生成的历史条目；草稿保持不变。
func (d *Demo) RestoreSession(sessionID string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	if sessionProjectArchived(d, s) {
		return errProjectArchived
	}
	if !s.Archived {
		return nil
	}
	s.Archived = false
	historyID := archivedHistoryID(sessionID)
	out := d.History[:0]
	for _, e := range d.History {
		if e.ID == historyID {
			continue
		}
		out = append(out, e)
	}
	d.History = out
	d.bump()
	return nil
}

// DeleteSession 永久移除一个非主会话；关联历史中的自动条目一并移除，
// 一期固定历史条目保留但清空会话关联，其他会话与草稿不受影响。
func (d *Demo) DeleteSession(sessionID string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	if isPrimarySession(s) {
		return errors.New("主会话不可删除")
	}
	if sessionProjectArchived(d, s) {
		return errProjectArchived
	}
	if err := sessionLinkBlocker(d, s, "删除"); err != nil {
		return err
	}
	projectID := s.ContactID
	remaining := make([]*Session, 0, len(d.Sessions)-1)
	for _, existing := range d.Sessions {
		if existing == nil || existing.ID == sessionID {
			continue
		}
		remaining = append(remaining, existing)
	}
	d.Sessions = remaining
	delete(d.ensureModelConfig().SessionOverrides, sessionID)
	historyID := archivedHistoryID(sessionID)
	prune := func(entries []HistoryEntry) []HistoryEntry {
		out := entries[:0]
		for _, e := range entries {
			if e.ID == historyID {
				continue
			}
			if e.SessionID == sessionID {
				e.SessionID = ""
			}
			out = append(out, e)
		}
		return out
	}
	d.History = prune(d.History)
	d.archived = prune(d.archived)
	if d.SessionID == sessionID {
		d.SessionID = d.fallbackActiveSessionID(projectID)
	}
	d.bump()
	return nil
}

// fallbackActiveSessionID 在归档或删除当前会话/项目后选一个可见会话。
func (d *Demo) fallbackActiveSessionID(projectID string) string {
	if c := d.Contact(projectID); c != nil && c.Kind == ContactKindBot && c.Profile != nil && !c.Profile.Archived {
		for _, s := range d.Sessions {
			if s != nil && s.ContactID == projectID && !s.Archived && (s.Role == RoleMain || s.Kind == SessionKindBot) {
				return s.ID
			}
		}
		for _, s := range d.Sessions {
			if s != nil && s.ContactID == projectID && !s.Archived {
				return s.ID
			}
		}
	}
	for _, s := range d.Sessions {
		if s != nil && s.ID == SessionMioMain && !s.Archived {
			return s.ID
		}
	}
	for _, s := range d.Sessions {
		if s == nil || s.Archived {
			continue
		}
		c := d.Contact(s.ContactID)
		if c != nil && c.Kind == ContactKindBot && c.Profile != nil && c.Profile.Archived {
			continue
		}
		return s.ID
	}
	return ""
}

// leaveProjectIfActive 在项目归档后把当前会话让给仍可见的会话。
func (d *Demo) leaveProjectIfActive(projectID string) {
	if s := d.Session(d.SessionID); s != nil && s.ContactID == projectID {
		d.SessionID = d.fallbackActiveSessionID(projectID)
	}
}

// SessionArchived 报告会话是否已归档；不存在返回 false。
func (d *Demo) SessionArchived(sessionID string) bool {
	s := d.Session(sessionID)
	return s != nil && s.Archived
}

// SessionsOfProject 返回项目 Bot 的全部会话（含已归档），保持原顺序。
func (d *Demo) SessionsOfProject(projectID string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s != nil && s.ContactID == projectID {
			out = append(out, s)
		}
	}
	return out
}

// ActiveSessionsOfProject 返回项目 Bot 未归档的会话。
func (d *Demo) ActiveSessionsOfProject(projectID string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s != nil && s.ContactID == projectID && !s.Archived {
			out = append(out, s)
		}
	}
	return out
}

// ArchivedSessionsOfProject 返回项目 Bot 已归档的会话。
func (d *Demo) ArchivedSessionsOfProject(projectID string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s != nil && s.ContactID == projectID && s.Archived {
			out = append(out, s)
		}
	}
	return out
}

// SessionsByRole 返回项目某角色的全部会话（含已归档）。
func (d *Demo) SessionsByRole(projectID, role string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != projectID {
			continue
		}
		effective := s.Role
		if effective == "" {
			effective = defaultRoleForKind(s.Kind)
		}
		if effective == role {
			out = append(out, s)
		}
	}
	return out
}

// ActiveSessionsByRole 返回项目某角色未归档的会话。
func (d *Demo) ActiveSessionsByRole(projectID, role string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != projectID || s.Archived {
			continue
		}
		effective := s.Role
		if effective == "" {
			effective = defaultRoleForKind(s.Kind)
		}
		if effective == role {
			out = append(out, s)
		}
	}
	return out
}

// VisibleSessions 返回界面应显示的会话：未归档且所属项目未归档，初始仍为原五个会话。
func (d *Demo) VisibleSessions() []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s == nil || s.Archived {
			continue
		}
		c := d.Contact(s.ContactID)
		if c == nil {
			continue
		}
		if c.Kind == ContactKindBot && c.Profile != nil && c.Profile.Archived {
			continue
		}
		out = append(out, s)
	}
	return out
}

// VisibleSessionsForContact 返回联系人的可见会话；项目归档后返回空。
func (d *Demo) VisibleSessionsForContact(contactID string) []*Session {
	c := d.Contact(contactID)
	if c == nil {
		return nil
	}
	if c.Kind == ContactKindBot && c.Profile != nil && c.Profile.Archived {
		return nil
	}
	var out []*Session
	for _, s := range d.Sessions {
		if s != nil && s.ContactID == contactID && !s.Archived {
			out = append(out, s)
		}
	}
	return out
}

// HistoryForProject 返回某联系人/项目关联的历史条目副本，保持当前顺序。
func (d *Demo) HistoryForProject(projectID string) []HistoryEntry {
	out := make([]HistoryEntry, 0)
	for _, e := range d.History {
		if e.ContactID == projectID {
			out = append(out, e)
		}
	}
	return out
}

// HistoryViewForProject 按当前范围、搜索词和页码返回指定项目的历史视图。
// 范围「全部」时不按项目过滤；「当前 Bot」过滤 projectID。原有 HistoryView 保持一期行为。
func (d *Demo) HistoryViewForProject(projectID string) HistoryView {
	scope := d.HistoryScope
	if scope != HistoryScopeCurrentBot && scope != HistoryScopeAll {
		scope = HistoryScopeCurrentBot
	}
	if strings.TrimSpace(projectID) == "" {
		projectID = ContactBotID
	}
	query := strings.TrimSpace(d.HistoryQuery)
	lowerQuery := strings.ToLower(query)
	matches := make([]HistoryEntry, 0, len(d.History))
	for _, e := range d.History {
		if scope == HistoryScopeCurrentBot && e.ContactID != projectID {
			continue
		}
		if lowerQuery != "" &&
			!strings.Contains(strings.ToLower(e.Title), lowerQuery) &&
			!strings.Contains(strings.ToLower(e.Desc), lowerQuery) {
			continue
		}
		matches = append(matches, e)
	}
	total := len(matches)
	pages := (total + HistoryPageSize - 1) / HistoryPageSize
	if pages < 1 {
		pages = 1
	}
	page := d.HistoryPage
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	from, to := 0, 0
	var items []HistoryEntry
	if total > 0 {
		start := (page - 1) * HistoryPageSize
		end := start + HistoryPageSize
		if end > total {
			end = total
		}
		items = make([]HistoryEntry, 0, end-start)
		items = append(items, matches[start:end]...)
		from, to = start+1, end
	}
	view := HistoryView{
		Scope:    scope,
		Query:    d.HistoryQuery,
		Page:     page,
		PageSize: HistoryPageSize,
		Pages:    pages,
		Total:    total,
		From:     from,
		To:       to,
		Items:    items,
	}
	if len(d.archived) > 0 {
		view.Undo = &UndoToast{
			Text:      fmt.Sprintf("已归档 %d 条旧会话", len(d.archived)),
			UndoLabel: "撤回",
			Count:     len(d.archived),
		}
	}
	return view
}
