package main

// 统一的模型目录、供应商、角色默认值与选择继承（#132）。
//
// 本文件只做本地模拟数据：不连接真实供应商、模型接口、网络或文件系统。
// 配置保存在 Demo.ModelConfig 导出字段，供 #130 随 Demo 持久化；供应商记录只保留
// 是否已配置模拟凭据（KeySet），从不保存凭据内容。
//
// 选择优先级：会话单独指定 > 项目覆盖 > 全局默认。
// 恢复继承只清理对应作用域的覆盖；停用模型保留原选择并在界面明确提示。

import (
	"errors"
	"fmt"
	"strings"
)

const (
	ModelConfigVersion = 1

	ModelSourceGlobal  ModelSource = "global"
	ModelSourceProject ModelSource = "project"
	ModelSourceSession ModelSource = "session"
)

// ModelSource 说明当前生效配置来自哪一层。
type ModelSource string

// ModelProvider 是一条本地模拟的模型供应商。KeySet 只记录是否已配置模拟凭据，
// 不保存任何密钥或凭据原文。
type ModelProvider struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Models  string `json:"models"`
	Latency int    `json:"latency,omitempty"`
	Gateway bool   `json:"gateway,omitempty"`
	KeySet  bool   `json:"keySet,omitempty"`
}

// desc 返回供应商行的说明文字，以及是否使用等宽字体（本机网关）。
func (p ModelProvider) desc() (string, bool) {
	if p.Gateway {
		return p15EndpointLabel(p.URL) + " · 仅本机回环", true
	}
	models := strings.TrimSpace(p.Models)
	if models == "" {
		models = "自定义模型"
	}
	sep := " "
	if strings.HasSuffix(models, "）") || strings.HasSuffix(models, ")") {
		sep = ""
	}
	latency := p.Latency
	if latency <= 0 {
		latency = p15SimLatency(p.Name)
	}
	return "直连 · " + models + sep + "· 延迟 " + fmt.Sprint(latency) + "ms", false
}

// ProjectModelOverride 保存一个项目的模型覆盖。空字段表示继承上一层。
type ProjectModelOverride struct {
	DefaultModel  string                `json:"defaultModel,omitempty"`
	DefaultEffort string                `json:"defaultEffort,omitempty"`
	Roles         map[string]RoleConfig `json:"roles,omitempty"`
}

// SessionModelOverride 保存一个会话的单独模型指定。空字段表示继承项目或全局。
type SessionModelOverride struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// ModelConfig 是应用内唯一的本地模型配置，随 Demo 保存在内存中。
type ModelConfig struct {
	Version          int                             `json:"version"`
	Providers        []ModelProvider                 `json:"providers"`
	GlobalRoles      map[string]RoleConfig           `json:"globalRoles"`
	DefaultModel     string                          `json:"defaultModel"`
	DefaultEffort    string                          `json:"defaultEffort"`
	ProjectOverrides map[string]ProjectModelOverride `json:"projectOverrides,omitempty"`
	SessionOverrides map[string]SessionModelOverride `json:"sessionOverrides,omitempty"`
	DisabledModels   []string                        `json:"disabledModels,omitempty"`
	Downgrade        bool                            `json:"downgrade"`
	Remind80         bool                            `json:"remind80"`
	PauseOverspend   bool                            `json:"pauseOverspend"`
}

func newModelConfig() *ModelConfig {
	roles := make(map[string]RoleConfig, len(defaultRoles))
	for role, cfg := range defaultRoles {
		roles[role] = cfg
	}
	return &ModelConfig{
		Version:          ModelConfigVersion,
		Providers:        p15SeedProviders(),
		GlobalRoles:      roles,
		DefaultModel:     ProjectDefaultModel,
		DefaultEffort:    ProjectDefaultEffort,
		ProjectOverrides: map[string]ProjectModelOverride{},
		SessionOverrides: map[string]SessionModelOverride{},
		Downgrade:        true,
		Remind80:         true,
		PauseOverspend:   true,
	}
}

// NormalizeModelState 为默认数据补齐模型配置，或从旧 Demo（#129 及以前）迁移
// 供应商、全局默认、项目覆盖和会话指定。重复调用无副作用，不递增 Revision。
func (d *Demo) NormalizeModelState() {
	if d == nil {
		return
	}
	d.initProjectModel()
	if d.ModelConfig == nil {
		c := newModelConfig()
		d.ModelConfig = c
		d.migrateLegacyModelOverrides(c)
	} else {
		d.normalizeModelConfig(d.ModelConfig)
	}
	d.syncModelEffective()
	d.NormalizeUsageState()
}

func (d *Demo) ensureModelConfig() *ModelConfig {
	if d.ModelConfig == nil {
		d.NormalizeModelState()
	}
	return d.ModelConfig
}

func (d *Demo) normalizeModelConfig(c *ModelConfig) {
	if c == nil {
		return
	}
	legacy := c.Version == 0
	if c.Version < ModelConfigVersion {
		c.Version = ModelConfigVersion
	}
	if c.Providers == nil {
		c.Providers = p15SeedProviders()
	}
	if c.GlobalRoles == nil {
		c.GlobalRoles = map[string]RoleConfig{}
	}
	for role, def := range defaultRoles {
		cfg, ok := c.GlobalRoles[role]
		if !ok || strings.TrimSpace(cfg.Model) == "" {
			cfg.Model = def.Model
		} else {
			cfg.Model = strings.TrimSpace(cfg.Model)
		}
		if canonical, err := NormalizeEffort(cfg.Effort); err == nil && strings.TrimSpace(cfg.Effort) != "" {
			cfg.Effort = canonical
		} else {
			cfg.Effort = def.Effort
		}
		c.GlobalRoles[role] = cfg
	}
	if strings.TrimSpace(c.DefaultModel) == "" {
		c.DefaultModel = ProjectDefaultModel
	} else {
		c.DefaultModel = strings.TrimSpace(c.DefaultModel)
	}
	if canonical, err := NormalizeEffort(c.DefaultEffort); err == nil && strings.TrimSpace(c.DefaultEffort) != "" {
		c.DefaultEffort = canonical
	} else {
		c.DefaultEffort = ProjectDefaultEffort
	}
	if c.ProjectOverrides == nil {
		c.ProjectOverrides = map[string]ProjectModelOverride{}
	}
	for pid, ov := range c.ProjectOverrides {
		ov.DefaultModel = strings.TrimSpace(ov.DefaultModel)
		if strings.TrimSpace(ov.DefaultEffort) != "" {
			if canonical, err := NormalizeEffort(ov.DefaultEffort); err == nil {
				ov.DefaultEffort = canonical
			} else {
				ov.DefaultEffort = ""
			}
		} else {
			ov.DefaultEffort = ""
		}
		if len(ov.Roles) > 0 {
			roles := map[string]RoleConfig{}
			for role, cfg := range ov.Roles {
				if !IsLongTermRole(role) {
					continue
				}
				cfg.Model = strings.TrimSpace(cfg.Model)
				if canonical, err := NormalizeEffort(cfg.Effort); err == nil && strings.TrimSpace(cfg.Effort) != "" {
					cfg.Effort = canonical
				} else {
					cfg.Effort = ""
				}
				if cfg.Model != "" || cfg.Effort != "" {
					roles[role] = cfg
				}
			}
			ov.Roles = roles
		} else {
			ov.Roles = nil
		}
		if ov.DefaultModel == "" && ov.DefaultEffort == "" && len(ov.Roles) == 0 {
			delete(c.ProjectOverrides, pid)
		} else {
			c.ProjectOverrides[pid] = ov
		}
	}
	if c.SessionOverrides == nil {
		c.SessionOverrides = map[string]SessionModelOverride{}
	}
	for sid, ov := range c.SessionOverrides {
		ov.Model = strings.TrimSpace(ov.Model)
		if strings.TrimSpace(ov.Effort) != "" {
			if canonical, err := NormalizeEffort(ov.Effort); err == nil {
				ov.Effort = canonical
			} else {
				ov.Effort = ""
			}
		} else {
			ov.Effort = ""
		}
		if ov.Model == "" && ov.Effort == "" {
			delete(c.SessionOverrides, sid)
		} else {
			c.SessionOverrides[sid] = ov
		}
	}
	seen := map[string]bool{}
	disabled := make([]string, 0, len(c.DisabledModels))
	for _, name := range c.DisabledModels {
		name = strings.TrimSpace(name)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		disabled = append(disabled, name)
	}
	c.DisabledModels = disabled
	if legacy {
		c.Downgrade = true
		c.Remind80 = true
		c.PauseOverspend = true
	}
}

// migrateLegacyModelOverrides 从 #129 及以前的资料里识别显式项目和会话指定。
// 与默认值相同的字段保持继承，避免后续全局改动被旧快照无谓钉死。
func (d *Demo) migrateLegacyModelOverrides(c *ModelConfig) {
	if d == nil || c == nil {
		return
	}
	for _, contact := range d.Contacts {
		if contact == nil || contact.Kind != ContactKindBot || contact.Profile == nil {
			continue
		}
		profile := contact.Profile
		defModel, defEffort := dedupDefaultModelAndEffort(c)
		var ov ProjectModelOverride
		model := strings.TrimSpace(profile.DefaultModel)
		effort, _ := NormalizeEffort(profile.DefaultEffort)
		if model != "" && (model != defModel || attemptEffort(profile.DefaultEffort) != defEffort) {
			ov.DefaultModel = model
			ov.DefaultEffort = effort
		}
		for _, role := range longTermRoles {
			cfg, ok := profile.Roles[role]
			if !ok {
				continue
			}
			base := c.GlobalRoles[role]
			if base.Model == "" {
				base = defaultRoles[role]
			}
			cfgModel := strings.TrimSpace(cfg.Model)
			cfgEffort, err := NormalizeEffort(cfg.Effort)
			if err != nil {
				cfgEffort = base.Effort
			}
			if cfgModel != "" && (cfgModel != base.Model || cfgEffort != base.Effort) {
				if ov.Roles == nil {
					ov.Roles = map[string]RoleConfig{}
				}
				ov.Roles[role] = RoleConfig{Model: cfgModel, Effort: cfgEffort}
			}
		}
		if ov.DefaultModel != "" || ov.DefaultEffort != "" || len(ov.Roles) > 0 {
			c.ProjectOverrides[contact.ID] = ov
		}
	}
	// 先用项目覆盖和全局默认求继承值，再把与会话旧值不同的字段记为显式指定。
	for _, s := range d.Sessions {
		if s == nil {
			continue
		}
		base := resolveSessionBase(c, d, s)
		ov := c.SessionOverrides[s.ID]
		model := strings.TrimSpace(s.Model)
		if model != "" && model != base.Model {
			ov.Model = model
		}
		effortKey, err := NormalizeEffort(s.Effort)
		if err == nil && effortKey != base.Effort {
			ov.Effort = effortKey
		}
		if ov.Model != "" || ov.Effort != "" {
			c.SessionOverrides[s.ID] = ov
		}
	}
}

func dedupDefaultModelAndEffort(c *ModelConfig) (string, string) {
	model, effort := ProjectDefaultModel, ProjectDefaultEffort
	if c != nil {
		if strings.TrimSpace(c.DefaultModel) != "" {
			model = strings.TrimSpace(c.DefaultModel)
		}
		if canonical, err := NormalizeEffort(c.DefaultEffort); err == nil {
			effort = canonical
		}
	}
	return model, effort
}

func attemptEffort(value string) string {
	if canonical, err := NormalizeEffort(value); err == nil {
		return canonical
	}
	return ""
}

func (d *Demo) syncModelEffective() {
	c := d.ModelConfig
	if d == nil || c == nil {
		return
	}
	for _, contact := range d.Contacts {
		if contact == nil || contact.Kind != ContactKindBot || contact.Profile == nil {
			continue
		}
		profile := contact.Profile
		defCfg := resolveProjectDefault(c, contact.ID)
		profile.DefaultModel = defCfg.Model
		profile.DefaultEffort = defCfg.Effort
		roles := make(map[string]RoleConfig, len(longTermRoles))
		for _, role := range longTermRoles {
			roles[role] = resolveProjectRole(c, d, contact.ID, role)
		}
		profile.Roles = roles
	}
	for _, s := range d.Sessions {
		if s == nil {
			continue
		}
		_, overridden := c.SessionOverrides[s.ID]
		// 稀疏导入记录保留空字段；只有实际存在指定或旧数据已有值时才回写生效值。
		if strings.TrimSpace(s.Model) == "" && strings.TrimSpace(s.Effort) == "" && !overridden {
			continue
		}
		cfg, _ := resolveSessionConfig(c, d, s)
		s.Model = cfg.Model
		s.Effort = EffortLabel(cfg.Effort)
	}
}

func resolveGlobalRole(c *ModelConfig, role string) RoleConfig {
	if role == RoleExecutor {
		if c != nil {
			return RoleConfig{Model: c.DefaultModel, Effort: c.DefaultEffort}
		}
		return RoleConfig{Model: ProjectDefaultModel, Effort: ProjectDefaultEffort}
	}
	if c != nil {
		if cfg, ok := c.GlobalRoles[role]; ok && strings.TrimSpace(cfg.Model) != "" {
			if canonical, err := NormalizeEffort(cfg.Effort); err == nil {
				cfg.Effort = canonical
			}
			return cfg
		}
	}
	if def, ok := defaultRoles[role]; ok {
		return def
	}
	return defaultRoles[RoleMain]
}

func resolveProjectDefault(c *ModelConfig, projectID string) RoleConfig {
	cfg := RoleConfig{Model: ProjectDefaultModel, Effort: ProjectDefaultEffort}
	if c != nil {
		cfg.Model = c.DefaultModel
		cfg.Effort = c.DefaultEffort
	}
	if c != nil {
		if ov, ok := c.ProjectOverrides[projectID]; ok {
			if strings.TrimSpace(ov.DefaultModel) != "" {
				cfg.Model = strings.TrimSpace(ov.DefaultModel)
			}
			if canonical, err := NormalizeEffort(ov.DefaultEffort); err == nil && strings.TrimSpace(ov.DefaultEffort) != "" {
				cfg.Effort = canonical
			}
		}
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = ProjectDefaultModel
	}
	if cfg.Effort == "" {
		cfg.Effort = ProjectDefaultEffort
	}
	return cfg
}

func resolveProjectRole(c *ModelConfig, d *Demo, projectID, role string) RoleConfig {
	if role == RoleExecutor {
		return resolveProjectDefault(c, projectID)
	}
	cfg := resolveGlobalRole(c, role)
	if c == nil {
		return cfg
	}
	ov, ok := c.ProjectOverrides[projectID]
	if !ok {
		return cfg
	}
	rc, ok := ov.Roles[role]
	if !ok {
		return cfg
	}
	if strings.TrimSpace(rc.Model) != "" {
		cfg.Model = strings.TrimSpace(rc.Model)
	}
	if canonical, err := NormalizeEffort(rc.Effort); err == nil && strings.TrimSpace(rc.Effort) != "" {
		cfg.Effort = canonical
	}
	return cfg
}

func projectRoleOverridden(c *ModelConfig, projectID, role string) bool {
	if c == nil {
		return false
	}
	ov, ok := c.ProjectOverrides[projectID]
	if !ok {
		return false
	}
	if role == RoleExecutor {
		return strings.TrimSpace(ov.DefaultModel) != "" || strings.TrimSpace(ov.DefaultEffort) != ""
	}
	rc, ok := ov.Roles[role]
	return ok && (strings.TrimSpace(rc.Model) != "" || strings.TrimSpace(rc.Effort) != "")
}

func resolveSessionBase(c *ModelConfig, d *Demo, s *Session) RoleConfig {
	if s == nil {
		return resolveGlobalRole(c, RoleMain)
	}
	role := s.Role
	if role == "" {
		role = defaultRoleForKind(s.Kind)
	}
	if role == "" {
		role = RoleMain
	}
	if contact := d.Contact(s.ContactID); contact != nil && contact.Kind == ContactKindBot && contact.Profile != nil {
		return resolveProjectRole(c, d, s.ContactID, role)
	}
	return resolveGlobalRole(c, role)
}

func resolveSessionConfig(c *ModelConfig, d *Demo, s *Session) (RoleConfig, ModelSource) {
	cfg := resolveSessionBase(c, d, s)
	source := ModelSourceGlobal
	if s == nil {
		return cfg, source
	}
	if c != nil {
		if contact := d.Contact(s.ContactID); contact != nil && contact.Kind == ContactKindBot && contact.Profile != nil {
			role := s.Role
			if role == "" {
				role = defaultRoleForKind(s.Kind)
			}
			if role == "" {
				role = RoleMain
			}
			if projectRoleOverridden(c, s.ContactID, role) {
				source = ModelSourceProject
			}
		}
		if ov, ok := c.SessionOverrides[s.ID]; ok {
			changed := false
			if strings.TrimSpace(ov.Model) != "" {
				cfg.Model = strings.TrimSpace(ov.Model)
				changed = true
			}
			if canonical, err := NormalizeEffort(ov.Effort); err == nil && strings.TrimSpace(ov.Effort) != "" {
				cfg.Effort = canonical
				changed = true
			}
			if changed {
				source = ModelSourceSession
			}
		}
	}
	return cfg, source
}

// GlobalRole 返回全局默认下某长期角色的模型与推理档位。
func (d *Demo) GlobalRole(role string) RoleConfig {
	c := d.ensureModelConfig()
	if role == RoleExecutor {
		return RoleConfig{Model: c.DefaultModel, Effort: c.DefaultEffort}
	}
	if !IsLongTermRole(role) {
		return RoleConfig{}
	}
	return resolveGlobalRole(c, role)
}

// SetGlobalRole 修改全局默认的角色配置；未覆盖的项目与会话会跟随。
func (d *Demo) SetGlobalRole(role, model, effort string) error {
	if !IsLongTermRole(role) {
		return fmt.Errorf("不支持的角色 %q", role)
	}
	cleanModel, err := validateProjectModel(model)
	if err != nil {
		return err
	}
	canonical, err := NormalizeEffort(effort)
	if err != nil {
		return err
	}
	c := d.ensureModelConfig()
	cur := c.GlobalRoles[role]
	if cur.Model == cleanModel && cur.Effort == canonical {
		return nil
	}
	c.GlobalRoles[role] = RoleConfig{Model: cleanModel, Effort: canonical}
	d.syncModelEffective()
	d.bump()
	return nil
}

// ResetGlobalRoles 恢复内置全局角色默认值；项目与会话的显式指定不受影响。
func (d *Demo) ResetGlobalRoles() error {
	c := d.ensureModelConfig()
	changed := false
	for role, def := range defaultRoles {
		if c.GlobalRoles[role] != def {
			c.GlobalRoles[role] = def
			changed = true
		}
	}
	if changed {
		d.syncModelEffective()
		d.bump()
	}
	return nil
}

// GlobalDefaultModel 返回 Bot 默认模型与推理档位的全局值。
func (d *Demo) GlobalDefaultModel() RoleConfig {
	c := d.ensureModelConfig()
	return RoleConfig{Model: c.DefaultModel, Effort: c.DefaultEffort}
}

// SetGlobalDefaultModel 设置 Bot/独立执行会话的全局默认模型与档位。
func (d *Demo) SetGlobalDefaultModel(model, effort string) error {
	cleanModel, err := validateProjectModel(model)
	if err != nil {
		return err
	}
	canonical, err := NormalizeEffort(effort)
	if err != nil {
		return err
	}
	c := d.ensureModelConfig()
	if c.DefaultModel == cleanModel && c.DefaultEffort == canonical {
		return nil
	}
	c.DefaultModel = cleanModel
	c.DefaultEffort = canonical
	d.syncModelEffective()
	d.bump()
	return nil
}

// InheritProjectRole 清除项目对某长期角色的覆盖，仅影响该项目这一角色。
func (d *Demo) InheritProjectRole(projectID, role string) error {
	if !IsLongTermRole(role) {
		return fmt.Errorf("不支持的角色 %q", role)
	}
	if _, _, err := d.editableProject(projectID); err != nil {
		return err
	}
	c := d.ensureModelConfig()
	ov, ok := c.ProjectOverrides[projectID]
	if !ok || ov.Roles == nil {
		return nil
	}
	if _, ok := ov.Roles[role]; !ok {
		return nil
	}
	delete(ov.Roles, role)
	if len(ov.Roles) == 0 {
		ov.Roles = nil
	}
	if ov.DefaultModel == "" && ov.DefaultEffort == "" && len(ov.Roles) == 0 {
		delete(c.ProjectOverrides, projectID)
	} else {
		c.ProjectOverrides[projectID] = ov
	}
	d.syncModelEffective()
	d.bump()
	return nil
}

// ResetProjectRoleOverrides 清除项目的四个长期角色覆盖，恢复继承全局默认。
func (d *Demo) ResetProjectRoleOverrides(projectID string) error {
	if _, _, err := d.editableProject(projectID); err != nil {
		return err
	}
	c := d.ensureModelConfig()
	ov, ok := c.ProjectOverrides[projectID]
	if !ok || len(ov.Roles) == 0 {
		return nil
	}
	ov.Roles = nil
	if ov.DefaultModel == "" && ov.DefaultEffort == "" {
		delete(c.ProjectOverrides, projectID)
	} else {
		c.ProjectOverrides[projectID] = ov
	}
	d.syncModelEffective()
	d.bump()
	return nil
}

// InheritProjectDefaultModel 清除项目对 Bot 默认模型的覆盖，恢复继承全局默认。
func (d *Demo) InheritProjectDefaultModel(projectID string) error {
	if _, _, err := d.editableProject(projectID); err != nil {
		return err
	}
	c := d.ensureModelConfig()
	ov, ok := c.ProjectOverrides[projectID]
	if !ok || (ov.DefaultModel == "" && ov.DefaultEffort == "") {
		return nil
	}
	ov.DefaultModel = ""
	ov.DefaultEffort = ""
	if len(ov.Roles) == 0 {
		delete(c.ProjectOverrides, projectID)
	} else {
		c.ProjectOverrides[projectID] = ov
	}
	d.syncModelEffective()
	d.bump()
	return nil
}

// ProjectRoleOverridden 报告项目是否对某角色设置了显式覆盖。
func (d *Demo) ProjectRoleOverridden(projectID, role string) bool {
	return projectRoleOverridden(d.ensureModelConfig(), projectID, role)
}

// ProjectDefaultModelOverridden 报告项目是否覆盖了 Bot 默认模型。
func (d *Demo) ProjectDefaultModelOverridden(projectID string) bool {
	c := d.ensureModelConfig()
	ov, ok := c.ProjectOverrides[projectID]
	return ok && (strings.TrimSpace(ov.DefaultModel) != "" || strings.TrimSpace(ov.DefaultEffort) != "")
}

// ResolveSessionModel 返回会话当前生效的模型、推理档位与来源层。
func (d *Demo) ResolveSessionModel(sessionID string) (RoleConfig, ModelSource) {
	s := d.Session(sessionID)
	if s == nil {
		return RoleConfig{}, ModelSourceGlobal
	}
	return resolveSessionConfig(d.ensureModelConfig(), d, s)
}

// SessionModelOverridden 报告会话是否有单独指定。
func (d *Demo) SessionModelOverridden(sessionID string) bool {
	c := d.ensureModelConfig()
	ov, ok := c.SessionOverrides[sessionID]
	return ok && (strings.TrimSpace(ov.Model) != "" || strings.TrimSpace(ov.Effort) != "")
}

// SetSessionModelField 只修改会话单独指定的模型或推理档位。
func (d *Demo) SetSessionModelField(sessionID string, isModel bool, value string) error {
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
	c := d.ensureModelConfig()
	ov := c.SessionOverrides[sessionID]
	if isModel {
		clean, err := validateProjectModel(value)
		if err != nil {
			return err
		}
		ov.Model = clean
	} else {
		canonical, err := NormalizeEffort(value)
		if err != nil {
			return err
		}
		ov.Effort = canonical
	}
	c.SessionOverrides[sessionID] = ov
	d.syncModelEffective()
	d.bump()
	return nil
}

// InheritSessionModel 清除会话单独指定，恢复继承项目或全局默认。
func (d *Demo) InheritSessionModel(sessionID string) error {
	s := d.Session(sessionID)
	if s == nil {
		return errors.New("会话不存在")
	}
	c := d.ensureModelConfig()
	if _, ok := c.SessionOverrides[sessionID]; !ok {
		return nil
	}
	delete(c.SessionOverrides, sessionID)
	d.syncModelEffective()
	d.bump()
	return nil
}

// ModelProviders 返回供应商列表副本。
func (d *Demo) ModelProviders() []ModelProvider {
	c := d.ensureModelConfig()
	out := make([]ModelProvider, len(c.Providers))
	copy(out, c.Providers)
	return out
}

func nextProviderID(c *ModelConfig) string {
	for n := 1; ; n++ {
		id := "custom-" + fmt.Sprint(n)
		used := false
		for _, p := range c.Providers {
			if p.ID == id {
				used = true
				break
			}
		}
		if !used {
			return id
		}
	}
}

// SaveModelProvider 新增或更新一条模拟供应商；只保存 KeySet，不接收或保存凭据。
func (d *Demo) SaveModelProvider(p ModelProvider) error {
	p.ID = strings.TrimSpace(p.ID)
	p.Name = strings.TrimSpace(p.Name)
	p.URL = strings.TrimSpace(p.URL)
	p.Models = strings.TrimSpace(p.Models)
	if p.Name == "" {
		return errors.New("名称不能为空")
	}
	if p.URL == "" {
		return errors.New("接入地址不能为空")
	}
	normURL, loopback, msg := p15ValidateURL(p.URL)
	if msg != "" {
		return errors.New(msg)
	}
	p.URL = normURL
	p.Gateway = loopback
	if loopback {
		p.Latency = 0
	}
	c := d.ensureModelConfig()
	if p.ID == "" {
		p.ID = nextProviderID(c)
	}
	changed := false
	found := false
	for i := range c.Providers {
		if c.Providers[i].ID == p.ID {
			if c.Providers[i] != p {
				c.Providers[i] = p
				changed = true
			}
			found = true
			break
		}
	}
	if !found {
		c.Providers = append(c.Providers, p)
		changed = true
	}
	if changed {
		d.syncModelEffective()
		d.bump()
	}
	return nil
}

// SetModelDisabled 显式停用或恢复一个模型；停用后保留选择并在界面提示。
func (d *Demo) SetModelDisabled(model string, disabled bool) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return errors.New("模型不能为空")
	}
	c := d.ensureModelConfig()
	changed := false
	out := make([]string, 0, len(c.DisabledModels))
	found := false
	for _, name := range c.DisabledModels {
		if strings.EqualFold(strings.TrimSpace(name), model) {
			found = true
			if disabled {
				out = append(out, name)
			}
			continue
		}
		out = append(out, name)
	}
	if disabled && !found {
		out = append(out, model)
		changed = true
	} else if !disabled && found {
		changed = true
	}
	if changed {
		c.DisabledModels = out
		d.bump()
	}
	return nil
}

// parseProviderModels 从供应商的默认模型说明中解析模型目录，兼容
// 「Claude Opus 4 / Sonnet 4 / Haiku 4」的简称与「GPT-5（说明）」的备注。
func parseProviderModels(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case '/', '／', ',', '，', '、', ';', '；', '\n':
			return true
		}
		return false
	})
	out := make([]string, 0, len(parts))
	prefix := ""
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if idx := strings.IndexAny(token, "(（"); idx >= 0 {
			token = strings.TrimSpace(token[:idx])
		}
		if token == "" {
			continue
		}
		words := strings.Fields(token)
		if len(words) > 0 && prefix == "" {
			prefix = words[0]
		}
		if strings.EqualFold(prefix, "Claude") && len(words) >= 2 &&
			!strings.HasPrefix(strings.ToLower(token), "claude ") {
			first := strings.ToLower(words[0])
			if first == "opus" || first == "sonnet" || first == "haiku" {
				token = "Claude " + token
			}
		}
		dup := false
		for _, have := range out {
			if strings.EqualFold(have, token) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, token)
		}
	}
	return out
}

// ModelCatalog 返回供应商声明的全部模型，保持供应商与声明顺序。
func (d *Demo) ModelCatalog() []string {
	c := d.ensureModelConfig()
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, p := range c.Providers {
		for _, name := range parseProviderModels(p.Models) {
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, name)
		}
	}
	return out
}

func modelExplicitlyDisabled(c *ModelConfig, model string) bool {
	if c == nil {
		return false
	}
	for _, name := range c.DisabledModels {
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(model)) {
			return true
		}
	}
	return false
}

// ModelAvailable 报告模型是否在目录中且未停用。
func (d *Demo) ModelAvailable(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	c := d.ensureModelConfig()
	if modelExplicitlyDisabled(c, model) {
		return false
	}
	for _, name := range d.ModelCatalog() {
		if strings.EqualFold(name, model) {
			return true
		}
	}
	return false
}

// EnabledModels 返回目录中当前可用的模型。
func (d *Demo) EnabledModels() []string {
	out := make([]string, 0)
	for _, name := range d.ModelCatalog() {
		if d.ModelAvailable(name) {
			out = append(out, name)
		}
	}
	return out
}

// ModelDisabledReason 返回停用说明，空串表示可用。
func (d *Demo) ModelDisabledReason(model string) string {
	if strings.TrimSpace(model) == "" {
		return ""
	}
	if d.ModelAvailable(model) {
		return ""
	}
	return "模型已停用"
}
