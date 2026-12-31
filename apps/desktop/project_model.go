package main

// 本文件是第二阶段身份与会话模型的公共类型和默认值（#129）。
//
// 只做本地模拟：不连接真实模型、终端、文件、会话、后端或网络，也不落盘。
// 原有五个会话与 Contact/Session/Demo 的既有字段保持不变；新字段追加在结构末尾。
// 项目 Bot 以 Contact（Kind=bot）为长期身份，Contact.ID 就是稳定项目编号；
// ProjectProfile 保存目录、权限、四角色、默认模型、监听与归档状态。
// 会话用 Session.Role / Archived / ParentID 记录角色、归档与所属统筹。

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// RoleMain、RoleListener、RolePlanner、RoleReviewer 是四个长期角色；
	// RoleExecutor 是独立执行会话的角色，按会话单独覆盖模型。
	RoleMain     = "main"
	RoleListener = "listener"
	RolePlanner  = "planner"
	RoleReviewer = "reviewer"
	RoleExecutor = "executor"

	// SessionKindListener 是监听角色的会话种类；其余角色沿用一期 Kind。
	SessionKindListener = "listener"

	// 项目源码修改权限。对外统一使用这两个稳定值。
	ProjectPermissionReadOnly = "read-only"
	ProjectPermissionWrite    = "write"

	// 项目配置的本地默认值，与一版演示页一致。
	ProjectDefaultDir    = "owner/RoamBlocks"
	ProjectDefaultAvatar = "bot2"
	ProjectDefaultModel  = "Claude Opus 4"
	ProjectDefaultEffort = "high"

	// ProjectStateVersion 是序列化状态格式版本；导入时兼容缺版本字段的旧数据。
	ProjectStateVersion = 1
)

// RoleConfig 是一个角色的默认模型与 Pi 推理档位（off/minimal/low/medium/high/xhigh/max）。
type RoleConfig struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// ProjectProfile 是一个项目 Bot 的独立配置。Mio 联系人没有该结构。
type ProjectProfile struct {
	Dir            string                `json:"dir"`
	Worktree       bool                  `json:"worktree"`
	Permission     string                `json:"permission"`
	RequireReview  bool                  `json:"requireReview"`
	DefaultModel   string                `json:"defaultModel"`
	DefaultEffort  string                `json:"defaultEffort"`
	Roles          map[string]RoleConfig `json:"roles"`
	ListenerPaused bool                  `json:"listenerPaused"`
	Archived       bool                  `json:"archived"`
	// Dirs 是该项目的全部获准目录，非空且去重；Dir 始终等于 Dirs[0]，兼容单目录界面。
	Dirs []string `json:"dirs,omitempty"`
}

// ProjectConfig 是创建或整体编辑项目 Bot 时提交的本地配置。
// Name、Dir 必填；空字符串的 Avatar/DefaultModel 使用默认值，空权限使用 write。
// Worktree、RequireReview 为明确布尔值；需要默认值请用 DefaultProjectConfig。
type ProjectConfig struct {
	Name          string
	Avatar        string
	Dir           string
	Worktree      bool
	Permission    string
	RequireReview bool
	DefaultModel  string
	DefaultEffort string
	Roles         map[string]RoleConfig
	// Dirs 可选的多目录列表；非空时优先于 Dir，Dir 会同步为 Dirs[0]。
	Dirs []string
}

// SessionSpec 是新建会话的参数；Model/Effort 留空时取项目对应角色配置。
type SessionSpec struct {
	ProjectID string
	Role      string
	Title     string
	Model     string
	Effort    string
	ParentID  string
	TaskID    string
	TaskLink  string
}

var longTermRoles = []string{RoleMain, RoleListener, RolePlanner, RoleReviewer}

// LongTermRoles 返回四个长期角色的固定顺序副本：日常主聊、项目监听、项目统筹、独立审查。
func LongTermRoles() []string {
	out := make([]string, len(longTermRoles))
	copy(out, longTermRoles)
	return out
}

var defaultRoles = map[string]RoleConfig{
	RoleMain:     {Model: "Claude Sonnet 4", Effort: "medium"},
	RoleListener: {Model: "Claude Haiku 4", Effort: "off"},
	RolePlanner:  {Model: "Claude Opus 4", Effort: "high"},
	RoleReviewer: {Model: "GPT-5", Effort: "high"},
}

var effortLabels = map[string]string{
	"off":     "关闭",
	"minimal": "极低",
	"low":     "低",
	"medium":  "中",
	"high":    "高",
	"xhigh":   "极高",
	"max":     "最大",
}

var effortAliases = map[string]string{
	"off":     "off",
	"关闭":      "off",
	"minimal": "minimal",
	"极低":      "minimal",
	"low":     "low",
	"低":       "low",
	"medium":  "medium",
	"中":       "medium",
	"high":    "high",
	"高":       "high",
	"xhigh":   "xhigh",
	"极高":      "xhigh",
	"max":     "max",
	"最大":      "max",
}

var roleDisplayNames = map[string]string{
	RoleMain:     "日常主聊",
	RoleListener: "项目监听",
	RolePlanner:  "统筹",
	RoleReviewer: "独立审查",
	RoleExecutor: "开发",
}

var roleSessionLabels = map[string]string{
	RoleMain:     "",
	RoleListener: "项目监听",
	RolePlanner:  "统筹",
	RoleReviewer: "独立审查",
	RoleExecutor: "开发",
}

var roleDefaultTitles = map[string]string{
	RoleMain:     "日常主聊",
	RoleListener: "项目监听",
	RolePlanner:  "统筹",
	RoleReviewer: "独立审查",
	RoleExecutor: "开发",
}

// NormalizeEffort 把 Pi 档位键或演示页中文标签归一为 Pi 档位键。
func NormalizeEffort(value string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(value))
	if canonical, ok := effortAliases[key]; ok {
		return canonical, nil
	}
	if canonical, ok := effortAliases[strings.TrimSpace(value)]; ok {
		return canonical, nil
	}
	return "", fmt.Errorf("不支持的推理档位 %q", value)
}

// EffortLabel 返回档位对应的会话显示标签；未知值原样返回，避免吞掉演示文本。
func EffortLabel(value string) string {
	if canonical, ok := effortAliases[strings.ToLower(strings.TrimSpace(value))]; ok {
		return effortLabels[canonical]
	}
	if canonical, ok := effortAliases[strings.TrimSpace(value)]; ok {
		return effortLabels[canonical]
	}
	return strings.TrimSpace(value)
}

// IsLongTermRole 报告角色是否为四个长期角色之一。
func IsLongTermRole(role string) bool {
	_, ok := defaultRoles[role]
	return ok
}

// SessionRoleDisplay 返回角色在上下文条或历史摘要中的中文名称。
func SessionRoleDisplay(role string) string {
	if name, ok := roleDisplayNames[role]; ok {
		return name
	}
	return "会话"
}

func cloneRoleConfigs(src map[string]RoleConfig) map[string]RoleConfig {
	out := make(map[string]RoleConfig, len(defaultRoles))
	for role, cfg := range defaultRoles {
		out[role] = cfg
	}
	for role, cfg := range src {
		if !IsLongTermRole(role) {
			continue
		}
		if strings.TrimSpace(cfg.Model) != "" {
			cfg.Model = strings.TrimSpace(cfg.Model)
		}
		if canonical, err := NormalizeEffort(cfg.Effort); err == nil {
			cfg.Effort = canonical
		}
		out[role] = cfg
	}
	return out
}

// DefaultProjectConfig 返回新建项目 Bot 的默认表单值，调用方可按需覆盖。
func DefaultProjectConfig(name, dir string) ProjectConfig {
	return ProjectConfig{
		Name:          name,
		Avatar:        ProjectDefaultAvatar,
		Dir:           dir,
		Worktree:      true,
		Permission:    ProjectPermissionWrite,
		RequireReview: true,
		DefaultModel:  ProjectDefaultModel,
		DefaultEffort: ProjectDefaultEffort,
		Roles:         cloneRoleConfigs(nil),
		Dirs:          []string{dir},
	}
}

func defaultProjectProfile(dir string) *ProjectProfile {
	if strings.TrimSpace(dir) == "" {
		dir = ProjectDefaultDir
	}
	return &ProjectProfile{
		Dir:           dir,
		Worktree:      true,
		Permission:    ProjectPermissionWrite,
		RequireReview: true,
		DefaultModel:  ProjectDefaultModel,
		DefaultEffort: ProjectDefaultEffort,
		Roles:         cloneRoleConfigs(nil),
		Dirs:          []string{dir},
	}
}

// normalizeProjectProfile 补齐旧数据缺失的字段和目录列表，不覆盖已有合法值。
func normalizeProjectProfile(profile *ProjectProfile, fallbackDir string) *ProjectProfile {
	if profile == nil {
		return defaultProjectProfile(fallbackDir)
	}
	if strings.TrimSpace(fallbackDir) == "" {
		fallbackDir = ProjectDefaultDir
	}
	primary := strings.TrimSpace(profile.Dir)
	if primary == "" && len(profile.Dirs) > 0 {
		primary = strings.TrimSpace(profile.Dirs[0])
	}
	if primary == "" {
		primary = strings.TrimSpace(fallbackDir)
	}
	dirs := []string{primary}
	for _, d := range profile.Dirs {
		d = strings.TrimSpace(d)
		if d == "" || dirListHas(dirs, d) {
			continue
		}
		dirs = append(dirs, d)
	}
	profile.Dirs = dirs
	profile.Dir = dirs[0]
	if p, ok := normalizeProjectPermission(profile.Permission); ok {
		profile.Permission = p
	} else {
		profile.Permission = ProjectPermissionWrite
	}
	if strings.TrimSpace(profile.DefaultModel) == "" {
		profile.DefaultModel = ProjectDefaultModel
	} else {
		profile.DefaultModel = strings.TrimSpace(profile.DefaultModel)
	}
	if canonical, err := NormalizeEffort(profile.DefaultEffort); err == nil {
		profile.DefaultEffort = canonical
	} else {
		profile.DefaultEffort = ProjectDefaultEffort
	}
	roles := make(map[string]RoleConfig, len(defaultRoles))
	for role, def := range defaultRoles {
		cfg, ok := profile.Roles[role]
		if !ok {
			roles[role] = def
			continue
		}
		if strings.TrimSpace(cfg.Model) == "" {
			cfg.Model = def.Model
		} else {
			cfg.Model = strings.TrimSpace(cfg.Model)
		}
		if canonical, err := NormalizeEffort(cfg.Effort); err == nil {
			cfg.Effort = canonical
		} else {
			cfg.Effort = def.Effort
		}
		roles[role] = cfg
	}
	profile.Roles = roles
	return profile
}

// dirListHas 判断目录列表是否已包含该目录（忽略大小写与首尾空白）。
func dirListHas(dirs []string, dir string) bool {
	clean := strings.TrimSpace(dir)
	for _, d := range dirs {
		if strings.EqualFold(strings.TrimSpace(d), clean) {
			return true
		}
	}
	return false
}

// cleanProjectDirs 清理并去重目录列表，保留首次出现顺序；空目录与重复项会被拒绝或去掉。
func cleanProjectDirs(dirs []string, rejectEmpty bool) ([]string, error) {
	out := make([]string, 0, len(dirs))
	for _, raw := range dirs {
		d := strings.TrimSpace(raw)
		if d == "" {
			if rejectEmpty {
				return nil, errors.New("项目目录不能为空")
			}
			continue
		}
		if strings.ContainsAny(d, "\r\n\t\x00") {
			return nil, errors.New("项目目录不能包含控制字符")
		}
		if dirListHas(out, d) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func normalizeProjectPermission(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "write", "allow", "source", "允许改源码":
		return ProjectPermissionWrite, true
	case "read-only", "readonly", "read", "仅只读":
		return ProjectPermissionReadOnly, true
	}
	return "", false
}

func defaultRoleForKind(kind string) string {
	switch kind {
	case SessionKindMio, SessionKindBot:
		return RoleMain
	case SessionKindListener:
		return RoleListener
	case SessionKindCoord:
		return RolePlanner
	case SessionKindDev:
		return RoleExecutor
	case SessionKindReview:
		return RoleReviewer
	}
	return ""
}

func kindForRole(role string) string {
	switch role {
	case RoleMain:
		return SessionKindBot
	case RoleListener:
		return SessionKindListener
	case RolePlanner:
		return SessionKindCoord
	case RoleReviewer:
		return SessionKindReview
	case RoleExecutor:
		return SessionKindDev
	}
	return ""
}

// initProjectModel 为默认状态补齐项目资料和原五个会话的角色，不新增联系人/会话。
func (d *Demo) initProjectModel() {
	if d == nil {
		return
	}
	for _, c := range d.Contacts {
		if c == nil {
			continue
		}
		switch c.Kind {
		case ContactKindBot:
			fallback := "owner/" + strings.TrimSpace(c.ID)
			if c.ID == ContactBotID {
				fallback = ProjectDefaultDir
			}
			if c.Profile == nil {
				c.Profile = defaultProjectProfile(fallback)
			} else {
				c.Profile = normalizeProjectProfile(c.Profile, fallback)
			}
		case ContactKindMio:
			c.Profile = nil
		}
	}
	for _, s := range d.Sessions {
		if s == nil {
			continue
		}
		if s.Role == "" {
			s.Role = defaultRoleForKind(s.Kind)
		}
		if s.ParentID == "" && (s.ID == SessionDev || s.ID == SessionReview) && s.ContactID == ContactBotID {
			s.ParentID = SessionCoord
		}
	}
	if d.NextProject < 1 {
		d.NextProject = 1
	}
	if d.NextSession < 1 {
		d.NextSession = 1
	}
}

// ProjectProfile 返回项目 Bot 的配置；Mio、未知联系人返回 nil。
func (d *Demo) ProjectProfile(projectID string) *ProjectProfile {
	d.initProjectModel()
	c := d.Contact(projectID)
	if c == nil || c.Kind != ContactKindBot || c.Profile == nil {
		return nil
	}
	return c.Profile
}

// ProjectRole 返回项目某角色的模型配置。executor 使用项目默认模型与推理档位。
func (d *Demo) ProjectRole(projectID, role string) (RoleConfig, bool) {
	profile := d.ProjectProfile(projectID)
	if profile == nil {
		return RoleConfig{}, false
	}
	if role == RoleExecutor {
		return RoleConfig{Model: profile.DefaultModel, Effort: profile.DefaultEffort}, true
	}
	if !IsLongTermRole(role) {
		return RoleConfig{}, false
	}
	cfg, ok := profile.Roles[role]
	if !ok || strings.TrimSpace(cfg.Model) == "" {
		cfg = defaultRoles[role]
	}
	return cfg, true
}

// SessionRole 返回会话角色；优先显式 Role，旧数据按 Kind 推断，找不到返回空串。
func (d *Demo) SessionRole(sessionID string) string {
	s := d.Session(sessionID)
	if s == nil {
		return ""
	}
	if s.Role != "" {
		return s.Role
	}
	return defaultRoleForKind(s.Kind)
}

// ProjectBots 返回未归档的项目 Bot（不含 Mio），保持 Contacts 顺序。
func (d *Demo) ProjectBots() []*Contact {
	var out []*Contact
	for _, c := range d.Contacts {
		if c == nil || c.Kind != ContactKindBot {
			continue
		}
		if c.Profile != nil && c.Profile.Archived {
			continue
		}
		out = append(out, c)
	}
	return out
}

// ArchivedProjectBots 返回已归档的项目 Bot。
func (d *Demo) ArchivedProjectBots() []*Contact {
	var out []*Contact
	for _, c := range d.Contacts {
		if c == nil || c.Kind != ContactKindBot {
			continue
		}
		if c.Profile != nil && c.Profile.Archived {
			out = append(out, c)
		}
	}
	return out
}

// AllProjectBots 返回全部项目 Bot，包含已归档。
func (d *Demo) AllProjectBots() []*Contact {
	var out []*Contact
	for _, c := range d.Contacts {
		if c != nil && c.Kind == ContactKindBot {
			out = append(out, c)
		}
	}
	return out
}

// ProjectArchived 报告项目 Bot 是否已归档；Mio 或未知返回 false。
func (d *Demo) ProjectArchived(projectID string) bool {
	profile := d.ProjectProfile(projectID)
	return profile != nil && profile.Archived
}

// ProjectListenerPaused 报告项目监听的暂停开关；未知/Mio 返回 false。
func (d *Demo) ProjectListenerPaused(projectID string) bool {
	profile := d.ProjectProfile(projectID)
	return profile != nil && profile.ListenerPaused
}

// ProjectListenerActive 报告项目监听当前是否处于启用监听状态：未归档且未暂停。
func (d *Demo) ProjectListenerActive(projectID string) bool {
	profile := d.ProjectProfile(projectID)
	return profile != nil && !profile.Archived && !profile.ListenerPaused
}

// ProjectCanEditSource 报告项目当前是否允许修改源码：允许改源码且未归档。
func (d *Demo) ProjectCanEditSource(projectID string) bool {
	profile := d.ProjectProfile(projectID)
	return profile != nil && !profile.Archived && profile.Permission == ProjectPermissionWrite
}

// nextProjectID 生成不与现有联系人冲突的稳定项目编号。
func (d *Demo) nextProjectID() string {
	if d.NextProject < 1 {
		d.NextProject = 1
	}
	for {
		id := fmt.Sprintf("project-%d", d.NextProject)
		d.NextProject++
		if d.Contact(id) == nil {
			return id
		}
	}
}

// nextSessionID 生成不与现有会话冲突的稳定会话编号。
func (d *Demo) nextSessionID() string {
	if d.NextSession < 1 {
		d.NextSession = 1
	}
	for {
		id := fmt.Sprintf("session-%d", d.NextSession)
		d.NextSession++
		if d.Session(id) == nil {
			return id
		}
	}
}

var errProjectNotFound = errors.New("项目 Bot 不存在")
var errNotProjectBot = errors.New("该联系人不是项目 Bot")
var errProjectArchived = errors.New("项目已归档")
