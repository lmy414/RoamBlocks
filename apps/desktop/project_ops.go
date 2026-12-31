package main

// 项目 Bot 的创建、编辑、监听暂停与归档恢复（#129）。
// 全部只改 Demo 内存状态，不接触文件系统、配置或真实模型。

import (
	"errors"
	"fmt"
	"strings"
)

func validateProjectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("Bot 名称不能为空")
	}
	return name, nil
}

func validateProjectDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("项目目录不能为空")
	}
	if strings.ContainsAny(dir, "\r\n\t\x00") {
		return "", errors.New("项目目录不能包含控制字符")
	}
	return dir, nil
}

func validateProjectModel(model string) (string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("模型不能为空")
	}
	return model, nil
}

func validateProjectAvatar(avatar string) (string, error) {
	avatar = strings.TrimSpace(avatar)
	if avatar == "" {
		return "", errors.New("头像不能为空")
	}
	return avatar, nil
}

// normalizeRoleOverrides 合并调用方给出的角色配置，缺省值沿用 defaults。
// 只接受四个长期角色，空模型/空档位沿用当前值。
func normalizeRoleOverrides(base map[string]RoleConfig, overrides map[string]RoleConfig) (map[string]RoleConfig, error) {
	out := make(map[string]RoleConfig, len(defaultRoles))
	for _, role := range longTermRoles {
		if cfg, ok := base[role]; ok {
			out[role] = cfg
		} else {
			out[role] = defaultRoles[role]
		}
	}
	for role, cfg := range overrides {
		if !IsLongTermRole(role) {
			return nil, fmt.Errorf("不支持的角色 %q（只支持四个长期角色）", role)
		}
		cur := out[role]
		model := strings.TrimSpace(cfg.Model)
		if model == "" {
			model = cur.Model
		}
		effort := cur.Effort
		if strings.TrimSpace(cfg.Effort) != "" {
			canonical, err := NormalizeEffort(cfg.Effort)
			if err != nil {
				return nil, fmt.Errorf("角色 %s：%w", role, err)
			}
			effort = canonical
		}
		out[role] = RoleConfig{Model: model, Effort: effort}
	}
	return out, nil
}

func projectProfileDirs(profile *ProjectProfile) []string {
	if profile == nil {
		return nil
	}
	if len(profile.Dirs) > 0 {
		return profile.Dirs
	}
	if strings.TrimSpace(profile.Dir) != "" {
		return []string{profile.Dir}
	}
	return nil
}

func (d *Demo) projectDirInUse(dir, exceptProjectID string) bool {
	clean := strings.TrimSpace(dir)
	for _, c := range d.Contacts {
		if c == nil || c.Kind != ContactKindBot || c.Profile == nil {
			continue
		}
		if c.ID == exceptProjectID {
			continue
		}
		for _, existing := range projectProfileDirs(c.Profile) {
			if strings.EqualFold(strings.TrimSpace(existing), clean) {
				return true
			}
		}
	}
	return false
}

// editableProject 取出未归档的项目 Bot 供编辑；Mio、未知或已归档返回错误。
func (d *Demo) editableProject(projectID string) (*Contact, *ProjectProfile, error) {
	d.initProjectModel()
	c := d.Contact(projectID)
	if c == nil {
		return nil, nil, errProjectNotFound
	}
	if c.Kind != ContactKindBot || c.Profile == nil {
		return nil, nil, errNotProjectBot
	}
	if c.Profile.Archived {
		return nil, nil, errProjectArchived
	}
	return c, c.Profile, nil
}

// CreateProject 新建一个项目 Bot 并自动创建它的主会话。
// cfg.Name 与 cfg.Dir 必填，目录不能与其他项目重复；其余字段留空时取默认值。
func (d *Demo) CreateProject(cfg ProjectConfig) (*Contact, error) {
	d.initProjectModel()
	name, err := validateProjectName(cfg.Name)
	if err != nil {
		return nil, err
	}
	rawDirs := cfg.Dirs
	if len(rawDirs) == 0 {
		rawDirs = []string{cfg.Dir}
	}
	dirs, err := cleanProjectDirs(rawDirs, true)
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, errors.New("至少需要填写一个获准项目目录")
	}
	for _, dir := range dirs {
		if d.projectDirInUse(dir, "") {
			return nil, fmt.Errorf("项目目录 %q 已被其他项目使用", dir)
		}
	}
	avatar := strings.TrimSpace(cfg.Avatar)
	if avatar == "" {
		avatar = ProjectDefaultAvatar
	}
	permission := ProjectPermissionWrite
	if strings.TrimSpace(cfg.Permission) != "" {
		parsed, ok := normalizeProjectPermission(cfg.Permission)
		if !ok {
			return nil, fmt.Errorf("不支持的源码修改权限 %q", cfg.Permission)
		}
		permission = parsed
	}
	c := d.ensureModelConfig()
	globalDefault := resolveProjectDefault(c, "")
	model := globalDefault.Model
	effort := globalDefault.Effort
	modelExplicit := strings.TrimSpace(cfg.DefaultModel) != ""
	if modelExplicit {
		clean, err := validateProjectModel(cfg.DefaultModel)
		if err != nil {
			return nil, err
		}
		model = clean
	}
	effortExplicit := strings.TrimSpace(cfg.DefaultEffort) != ""
	if effortExplicit {
		parsed, err := NormalizeEffort(cfg.DefaultEffort)
		if err != nil {
			return nil, err
		}
		effort = parsed
	}
	roles := make(map[string]RoleConfig, len(longTermRoles))
	for _, role := range longTermRoles {
		roles[role] = resolveGlobalRole(c, role)
	}
	roleOverrides := map[string]RoleConfig{}
	for role, rc := range cfg.Roles {
		if !IsLongTermRole(role) {
			return nil, fmt.Errorf("不支持的角色 %q（只支持四个长期角色）", role)
		}
		cur := roles[role]
		modelPart := strings.TrimSpace(rc.Model)
		if modelPart == "" {
			modelPart = cur.Model
		} else if _, err := validateProjectModel(modelPart); err != nil {
			return nil, fmt.Errorf("角色 %s：%w", role, err)
		}
		effortPart := cur.Effort
		if strings.TrimSpace(rc.Effort) != "" {
			parsed, err := NormalizeEffort(rc.Effort)
			if err != nil {
				return nil, fmt.Errorf("角色 %s：%w", role, err)
			}
			effortPart = parsed
		}
		roles[role] = RoleConfig{Model: modelPart, Effort: effortPart}
		roleOverrides[role] = roles[role]
	}
	id := d.nextProjectID()
	profile := &ProjectProfile{
		Dir:           dirs[0],
		Dirs:          dirs,
		Worktree:      cfg.Worktree,
		Permission:    permission,
		RequireReview: cfg.RequireReview,
		DefaultModel:  model,
		DefaultEffort: effort,
		Roles:         roles,
	}
	contact := &Contact{
		ID:      id,
		Name:    name,
		Kind:    ContactKindBot,
		Avatar:  avatar,
		Profile: profile,
	}
	if modelExplicit || effortExplicit || len(roleOverrides) > 0 {
		ov := ProjectModelOverride{Roles: roleOverrides}
		if modelExplicit {
			ov.DefaultModel = model
		}
		if effortExplicit {
			ov.DefaultEffort = effort
		}
		c.ProjectOverrides[id] = ov
	}
	d.Contacts = append(d.Contacts, contact)
	session, err := d.appendProjectSession(SessionSpec{
		ProjectID: id,
		Role:      RoleMain,
		Title:     name,
	}, false)
	if err != nil {
		d.Contacts = d.Contacts[:len(d.Contacts)-1]
		delete(c.ProjectOverrides, id)
		return nil, err
	}
	_ = session
	d.syncModelEffective()
	d.bump()
	return contact, nil
}

// UpdateProject 整体更新项目 Bot 的可编辑配置；监听暂停与归档状态不受影响。
// Name、Dir 必填；Avatar/DefaultModel/DefaultEffort 留空沿用当前值；
// Permission 留空沿用当前值；Roles 只覆盖给出的角色项，未给出的角色保持不变。
func (d *Demo) UpdateProject(projectID string, cfg ProjectConfig) error {
	c, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	name, err := validateProjectName(cfg.Name)
	if err != nil {
		return err
	}
	rawDirs := cfg.Dirs
	if len(rawDirs) == 0 {
		if strings.TrimSpace(cfg.Dir) == "" {
			return errors.New("至少需要保留一个获准项目目录")
		}
		rawDirs = []string{cfg.Dir}
	}
	dirs, err := cleanProjectDirs(rawDirs, true)
	if err != nil {
		return err
	}
	if len(dirs) == 0 {
		return errors.New("至少需要保留一个获准项目目录")
	}
	for _, dir := range dirs {
		if d.projectDirInUse(dir, projectID) {
			return fmt.Errorf("项目目录 %q 已被其他项目使用", dir)
		}
	}
	avatar := strings.TrimSpace(cfg.Avatar)
	if avatar == "" {
		avatar = c.Avatar
	}
	permission := profile.Permission
	if strings.TrimSpace(cfg.Permission) != "" {
		parsed, ok := normalizeProjectPermission(cfg.Permission)
		if !ok {
			return fmt.Errorf("不支持的源码修改权限 %q", cfg.Permission)
		}
		permission = parsed
	}
	cc := d.ensureModelConfig()
	ov := cc.ProjectOverrides[projectID]
	model := resolveProjectDefault(cc, projectID).Model
	effort := resolveProjectDefault(cc, projectID).Effort
	if strings.TrimSpace(cfg.DefaultModel) != "" {
		clean, err := validateProjectModel(cfg.DefaultModel)
		if err != nil {
			return err
		}
		model = clean
		ov.DefaultModel = clean
	}
	if strings.TrimSpace(cfg.DefaultEffort) != "" {
		parsed, err := NormalizeEffort(cfg.DefaultEffort)
		if err != nil {
			return err
		}
		effort = parsed
		ov.DefaultEffort = parsed
	}
	roles := make(map[string]RoleConfig, len(longTermRoles))
	for _, role := range longTermRoles {
		roles[role] = resolveProjectRole(cc, d, projectID, role)
	}
	for role, rc := range cfg.Roles {
		if !IsLongTermRole(role) {
			return fmt.Errorf("不支持的角色 %q（只支持四个长期角色）", role)
		}
		cur := roles[role]
		modelPart := strings.TrimSpace(rc.Model)
		if modelPart == "" {
			modelPart = cur.Model
		} else if _, err := validateProjectModel(modelPart); err != nil {
			return fmt.Errorf("角色 %s：%w", role, err)
		}
		effortPart := cur.Effort
		if strings.TrimSpace(rc.Effort) != "" {
			parsed, err := NormalizeEffort(rc.Effort)
			if err != nil {
				return fmt.Errorf("角色 %s：%w", role, err)
			}
			effortPart = parsed
		}
		roles[role] = RoleConfig{Model: modelPart, Effort: effortPart}
		if ov.Roles == nil {
			ov.Roles = map[string]RoleConfig{}
		}
		ov.Roles[role] = roles[role]
	}
	c.Name = name
	c.Avatar = avatar
	profile.Dir = dirs[0]
	profile.Dirs = dirs
	profile.Worktree = cfg.Worktree
	profile.Permission = permission
	profile.RequireReview = cfg.RequireReview
	profile.DefaultModel = model
	profile.DefaultEffort = effort
	profile.Roles = roles
	if ov.DefaultModel != "" || ov.DefaultEffort != "" || len(ov.Roles) > 0 {
		cc.ProjectOverrides[projectID] = ov
	}
	d.syncModelEffective()
	d.syncMainSessionTitle(projectID, name)
	d.bump()
	return nil
}

// syncMainSessionTitle 让项目主会话标题跟随 Bot 名称；不修改其他会话标题。
func (d *Demo) syncMainSessionTitle(projectID, name string) {
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != projectID {
			continue
		}
		if s.Role == RoleMain || s.Kind == SessionKindBot {
			s.Title = name
		}
	}
}

// RenameProject 修改 Bot 名称，稳定 ID、目录与会话保持不变。
func (d *Demo) RenameProject(projectID, name string) error {
	c, _, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	clean, err := validateProjectName(name)
	if err != nil {
		return err
	}
	if c.Name == clean {
		return nil
	}
	c.Name = clean
	d.syncMainSessionTitle(projectID, clean)
	d.bump()
	return nil
}

// SetProjectAvatar 修改项目 Bot 头像标识。
func (d *Demo) SetProjectAvatar(projectID, avatar string) error {
	c, _, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	clean, err := validateProjectAvatar(avatar)
	if err != nil {
		return err
	}
	if c.Avatar == clean {
		return nil
	}
	c.Avatar = clean
	d.bump()
	return nil
}

// SetProjectDir 修改主目录（Dirs[0]），保留其余已授权目录；不能与其他项目重复。
func (d *Demo) SetProjectDir(projectID, dir string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	clean, err := validateProjectDir(dir)
	if err != nil {
		return err
	}
	if d.projectDirInUse(clean, projectID) {
		return fmt.Errorf("项目目录 %q 已被其他项目使用", clean)
	}
	existing := projectProfileDirs(profile)
	candidates := []string{clean}
	if len(existing) > 1 {
		candidates = append(candidates, existing[1:]...)
	}
	dirs, err := cleanProjectDirs(candidates, true)
	if err != nil {
		return err
	}
	if dirListEqual(profile.Dirs, dirs) && profile.Dir == dirs[0] {
		return nil
	}
	profile.Dirs = dirs
	profile.Dir = dirs[0]
	d.bump()
	return nil
}

func dirListEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ProjectDirs 返回项目 Bot 全部获准目录的副本；未知或 Mio 返回 nil。
func (d *Demo) ProjectDirs(projectID string) []string {
	profile := d.ProjectProfile(projectID)
	if profile == nil {
		return nil
	}
	dirs := projectProfileDirs(profile)
	out := make([]string, len(dirs))
	copy(out, dirs)
	return out
}

// ProjectHasDir 报告项目 Bot 是否获准访问该目录（忽略大小写）。
func (d *Demo) ProjectHasDir(projectID, dir string) bool {
	return dirListHas(d.ProjectDirs(projectID), dir)
}

// SetProjectDirs 整体替换项目获准目录列表：去重、保留首次顺序，至少保留一个目录。
func (d *Demo) SetProjectDirs(projectID string, dirs []string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	cleaned, err := cleanProjectDirs(dirs, true)
	if err != nil {
		return err
	}
	if len(cleaned) == 0 {
		return errors.New("至少需要保留一个获准项目目录")
	}
	for _, dir := range cleaned {
		if d.projectDirInUse(dir, projectID) {
			return fmt.Errorf("项目目录 %q 已被其他项目使用", dir)
		}
	}
	if dirListEqual(profile.Dirs, cleaned) && profile.Dir == cleaned[0] {
		return nil
	}
	profile.Dirs = cleaned
	profile.Dir = cleaned[0]
	d.bump()
	return nil
}

// AddProjectDir 增加一个获准目录；已存在的同一目录按去重保持原状（返回 nil）。
func (d *Demo) AddProjectDir(projectID, dir string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	clean, err := validateProjectDir(dir)
	if err != nil {
		return err
	}
	dirs := projectProfileDirs(profile)
	if dirListHas(dirs, clean) {
		return nil
	}
	if d.projectDirInUse(clean, projectID) {
		return fmt.Errorf("项目目录 %q 已被其他项目使用", clean)
	}
	profile.Dirs = append(append([]string(nil), dirs...), clean)
	profile.Dir = profile.Dirs[0]
	d.bump()
	return nil
}

// RemoveProjectDir 移除一个获准目录；至少保留一个目录，主目录移除后由下一个目录接替。
func (d *Demo) RemoveProjectDir(projectID, dir string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	clean, err := validateProjectDir(dir)
	if err != nil {
		return err
	}
	dirs := projectProfileDirs(profile)
	idx := -1
	for i, existing := range dirs {
		if strings.EqualFold(strings.TrimSpace(existing), clean) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("项目目录 %q 不存在", clean)
	}
	if len(dirs) <= 1 {
		return errors.New("至少需要保留一个获准项目目录")
	}
	out := make([]string, 0, len(dirs)-1)
	out = append(out, dirs[:idx]...)
	out = append(out, dirs[idx+1:]...)
	profile.Dirs = out
	profile.Dir = out[0]
	d.bump()
	return nil
}

// EditProjectDir 把目录列表中的一个目录改为新目录；新目录不能与本项目其他目录或其他项目冲突。
func (d *Demo) EditProjectDir(projectID, oldDir, newDir string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	oldClean, err := validateProjectDir(oldDir)
	if err != nil {
		return err
	}
	newClean, err := validateProjectDir(newDir)
	if err != nil {
		return err
	}
	dirs := projectProfileDirs(profile)
	idx := -1
	for i, existing := range dirs {
		if strings.EqualFold(strings.TrimSpace(existing), oldClean) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("项目目录 %q 不存在", oldClean)
	}
	if dirs[idx] == newClean {
		return nil
	}
	for i, existing := range dirs {
		if i != idx && strings.EqualFold(strings.TrimSpace(existing), newClean) {
			return fmt.Errorf("项目目录 %q 已存在", newClean)
		}
	}
	if d.projectDirInUse(newClean, projectID) {
		return fmt.Errorf("项目目录 %q 已被其他项目使用", newClean)
	}
	out := append([]string(nil), dirs...)
	out[idx] = newClean
	profile.Dirs = out
	profile.Dir = out[0]
	d.bump()
	return nil
}

// SetProjectWorktree 开关独立 Git 工作树设置。
func (d *Demo) SetProjectWorktree(projectID string, enabled bool) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	if profile.Worktree == enabled {
		return nil
	}
	profile.Worktree = enabled
	d.bump()
	return nil
}

// SetProjectPermission 设置源码修改权限（ProjectPermissionReadOnly 或 ProjectPermissionWrite）。
func (d *Demo) SetProjectPermission(projectID, permission string) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	parsed, ok := normalizeProjectPermission(permission)
	if !ok || strings.TrimSpace(permission) == "" {
		return fmt.Errorf("不支持的源码修改权限 %q", permission)
	}
	if profile.Permission == parsed {
		return nil
	}
	profile.Permission = parsed
	d.bump()
	return nil
}

// SetProjectRequireReview 设置 PR 是否强制独立审查。
func (d *Demo) SetProjectRequireReview(projectID string, enabled bool) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	if profile.RequireReview == enabled {
		return nil
	}
	profile.RequireReview = enabled
	d.bump()
	return nil
}

// SetProjectDefaultModel 设置项目默认模型与推理档位（供独立执行会话与兜底使用）。
func (d *Demo) SetProjectDefaultModel(projectID, model, effort string) error {
	_, _, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	cleanModel, err := validateProjectModel(model)
	if err != nil {
		return err
	}
	canonical, err := NormalizeEffort(effort)
	if err != nil {
		return err
	}
	cc := d.ensureModelConfig()
	ov := cc.ProjectOverrides[projectID]
	if ov.DefaultModel == cleanModel && ov.DefaultEffort == canonical {
		return nil
	}
	ov.DefaultModel = cleanModel
	ov.DefaultEffort = canonical
	cc.ProjectOverrides[projectID] = ov
	d.syncModelEffective()
	d.bump()
	return nil
}

// SetProjectRole 设置四个长期角色之一的模型与推理档位。
func (d *Demo) SetProjectRole(projectID, role, model, effort string) error {
	_, _, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	if !IsLongTermRole(role) {
		return fmt.Errorf("不支持的角色 %q（只支持四个长期角色）", role)
	}
	cleanModel, err := validateProjectModel(model)
	if err != nil {
		return err
	}
	canonical, err := NormalizeEffort(effort)
	if err != nil {
		return err
	}
	cc := d.ensureModelConfig()
	ov := cc.ProjectOverrides[projectID]
	if ov.Roles != nil {
		if cur, ok := ov.Roles[role]; ok && cur.Model == cleanModel && cur.Effort == canonical {
			return nil
		}
	}
	if ov.Roles == nil {
		ov.Roles = map[string]RoleConfig{}
	}
	ov.Roles[role] = RoleConfig{Model: cleanModel, Effort: canonical}
	cc.ProjectOverrides[projectID] = ov
	d.syncModelEffective()
	d.bump()
	return nil
}

// SetProjectListenerPaused 暂停或恢复项目监听；归档状态不受影响。
func (d *Demo) SetProjectListenerPaused(projectID string, paused bool) error {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return err
	}
	if profile.ListenerPaused == paused {
		return nil
	}
	profile.ListenerPaused = paused
	d.bump()
	return nil
}

// PauseProjectListener 暂停项目监听。
func (d *Demo) PauseProjectListener(projectID string) error {
	return d.SetProjectListenerPaused(projectID, true)
}

// ResumeProjectListener 恢复项目监听。
func (d *Demo) ResumeProjectListener(projectID string) error {
	return d.SetProjectListenerPaused(projectID, false)
}

// ToggleProjectListener 翻转监听暂停开关并返回最新状态。
func (d *Demo) ToggleProjectListener(projectID string) (bool, error) {
	_, profile, err := d.editableProject(projectID)
	if err != nil {
		return false, err
	}
	profile.ListenerPaused = !profile.ListenerPaused
	d.bump()
	return profile.ListenerPaused, nil
}

// ArchiveProject 归档项目 Bot：从活跃项目列表隐藏并让出不属于它的当前会话；
// 会话、草稿、历史和监听暂停开关全部保留，可随时恢复。
func (d *Demo) ArchiveProject(projectID string) error {
	c := d.Contact(projectID)
	if c == nil {
		return errProjectNotFound
	}
	if c.Kind != ContactKindBot || c.Profile == nil {
		return errNotProjectBot
	}
	if c.Profile.Archived {
		return nil
	}
	c.Profile.Archived = true
	d.leaveProjectIfActive(projectID)
	d.bump()
	return nil
}

// RestoreProject 恢复已归档的项目 Bot；不自动切换当前会话，原有状态保持不变。
func (d *Demo) RestoreProject(projectID string) error {
	c := d.Contact(projectID)
	if c == nil {
		return errProjectNotFound
	}
	if c.Kind != ContactKindBot || c.Profile == nil {
		return errNotProjectBot
	}
	if !c.Profile.Archived {
		return nil
	}
	c.Profile.Archived = false
	d.bump()
	return nil
}
