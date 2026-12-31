package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func mcProviderList(t *testing.T, d *Demo) []ModelProvider {
	t.Helper()
	return d.ModelProviders()
}

func TestModelConfigCatalogAndProviderSync(t *testing.T) {
	d := newDemo()
	want := []string{"Claude Opus 4", "Claude Sonnet 4", "Claude Haiku 4", "GPT-5"}
	got := d.ModelCatalog()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("default catalog = %v, want %v", got, want)
	}
	for _, name := range want {
		if !d.ModelAvailable(name) {
			t.Errorf("default model %q should be available", name)
		}
	}

	// 新增模拟供应商后，模型目录与聊天输入器共用同一目录。
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地测试", URL: "http://127.0.0.1:9000/v1", Models: "Demo Model A / Demo Model B",
	}); err != nil {
		t.Fatalf("SaveModelProvider: %v", err)
	}
	cat := d.ModelCatalog()
	for _, want := range []string{"Demo Model A", "Demo Model B"} {
		found := false
		for _, name := range cat {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Errorf("catalog after add misses %q in %v", want, cat)
		}
	}

	// 修改已有供应商的模型说明后，目录同步新增模型。
	providers := d.ModelProviders()
	anthropic := providers[0]
	anthropic.Models = "Claude Opus 4 / Sonnet 4 / Haiku 4 / Claude Test 1"
	if err := d.SaveModelProvider(anthropic); err != nil {
		t.Fatalf("update provider: %v", err)
	}
	if !d.ModelAvailable("Claude Test 1") {
		t.Errorf("updated provider model missing from catalog: %v", d.ModelCatalog())
	}

	// 全局角色变更后，未覆盖的项目与会话跟随；不同角色独立。
	if err := d.SetGlobalRole(RoleMain, "Demo Model A", "high"); err != nil {
		t.Fatalf("SetGlobalRole: %v", err)
	}
	if cfg := d.GlobalRole(RoleMain); cfg.Model != "Demo Model A" || cfg.Effort != "high" {
		t.Errorf("global main = %+v", cfg)
	}
	if cfg, _ := d.ProjectRole(ContactBotID, RoleMain); cfg.Model != "Demo Model A" || cfg.Effort != "high" {
		t.Errorf("inherited project main = %+v", cfg)
	}
	if cfg, src := d.ResolveSessionModel(SessionBotMain); cfg.Model != "Demo Model A" || cfg.Effort != "high" || src != ModelSourceGlobal {
		t.Errorf("bot main resolve = %+v source %q", cfg, src)
	}
	if cfg, _ := d.ResolveSessionModel(SessionDev); cfg.Model != ProjectDefaultModel || cfg.Effort != ProjectDefaultEffort {
		t.Errorf("executor role should stay on default model: %+v", cfg)
	}

	// 修改供应商移除模型后，原选择保留但变为停用。
	if err := d.SetGlobalRole(RoleListener, "Demo Model B", "low"); err != nil {
		t.Fatal(err)
	}
	custom := providers[len(providers)-1]
	custom.Models = "Demo Model A"
	if err := d.SaveModelProvider(custom); err != nil {
		t.Fatalf("remove model: %v", err)
	}
	if d.ModelAvailable("Demo Model B") {
		t.Errorf("removed model should be unavailable: %v", d.ModelCatalog())
	}
	if cfg := d.GlobalRole(RoleListener); cfg.Model != "Demo Model B" {
		t.Errorf("disabled selection must not silently change: %+v", cfg)
	}
	if got := d.ModelDisabledReason("Demo Model B"); got == "" {
		t.Error("disabled model should have an explicit reason")
	}
	// 显式停用与恢复。
	if err := d.SetModelDisabled("GPT-5", true); err != nil {
		t.Fatal(err)
	}
	if d.ModelAvailable("GPT-5") {
		t.Error("explicitly disabled model should be unavailable")
	}
	for _, name := range d.EnabledModels() {
		if name == "GPT-5" {
			t.Error("EnabledModels should exclude disabled model")
		}
	}
	if err := d.SetModelDisabled("GPT-5", false); err != nil {
		t.Fatal(err)
	}
	if !d.ModelAvailable("GPT-5") {
		t.Error("re-enabled model should be available")
	}

	// 接入地址含凭据、查询参数或片段时在配置层也拒绝。
	bad := []ModelProvider{
		{Name: "bad1", URL: "https://" + "user" + ":" + "secret" + "@api.example.test/v1"},
		{Name: "bad2", URL: "https://api.example.test/v1?api_key=secret"},
		{Name: "bad3", URL: "https://api.example.test/v1#token"},
	}
	beforeCount := len(d.ModelProviders())
	for _, p := range bad {
		if err := d.SaveModelProvider(p); err == nil {
			t.Errorf("SaveModelProvider(%q) should be rejected", p.URL)
		}
	}
	if got := len(d.ModelProviders()); got != beforeCount {
		t.Errorf("rejected providers changed list: %d -> %d", beforeCount, got)
	}
}

func TestModelConfigInheritanceTwoProjectsAndSessions(t *testing.T) {
	d := newDemo()
	p2, err := d.CreateProject(DefaultProjectConfig("Docs Bot", "owner/docs"))
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	p2Main := d.PrimarySession(p2.ID)
	if p2Main == nil {
		t.Fatal("new project missing main session")
	}
	if p2Main.Model != "Claude Sonnet 4" || p2Main.Effort != "中" {
		t.Fatalf("new project main defaults = %+v", p2Main)
	}

	// 全局主聊调整只影响继承该角色的会话；统筹与审查角色独立。
	if err := d.SetGlobalRole(RoleMain, "Claude Haiku 4", "low"); err != nil {
		t.Fatal(err)
	}
	if got := d.Session(SessionBotMain); got.Model != "Claude Haiku 4" || got.Effort != "低" {
		t.Errorf("bot main inherited global = %+v", got)
	}
	if got := d.Session(p2Main.ID); got.Model != "Claude Haiku 4" || got.Effort != "低" {
		t.Errorf("p2 main inherited global = %+v", got)
	}
	if got := d.Session(SessionMioMain); got.Model != "Claude Haiku 4" || got.Effort != "高" {
		t.Errorf("mio main model inherits while explicit effort stays: %+v", got)
	}
	if got, _ := d.ProjectRole(ContactBotID, RolePlanner); got.Model != "Claude Opus 4" {
		t.Errorf("planner role changed with main: %+v", got)
	}
	if got, _ := d.ProjectRole(ContactBotID, RoleReviewer); got.Model != "GPT-5" {
		t.Errorf("reviewer role changed with main: %+v", got)
	}

	// 项目覆盖：只作用于该项目，其他项目继续继承全局。
	if err := d.SetProjectRole(p2.ID, RoleMain, "GPT-5", "max"); err != nil {
		t.Fatalf("SetProjectRole p2: %v", err)
	}
	if got := d.Session(p2Main.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("p2 main project override = %+v", got)
	}
	if got := d.Session(SessionBotMain); got.Model != "Claude Haiku 4" || got.Effort != "低" {
		t.Errorf("p1 affected by p2 override = %+v", got)
	}
	if cfg, src := d.ResolveSessionModel(p2Main.ID); cfg.Model != "GPT-5" || src != ModelSourceProject {
		t.Errorf("p2 main resolve = %+v source %q", cfg, src)
	}

	// 同一项目多会话：项目默认模型调整影响继承会话，不影响显式指定会话或别的项目。
	if err := d.SetProjectDefaultModel(p2.ID, "Claude Sonnet 4", "low"); err != nil {
		t.Fatal(err)
	}
	execA, err := d.CreateExecutionSession(p2.ID, "执行 A", "")
	if err != nil {
		t.Fatal(err)
	}
	execB, err := d.CreateExecutionSession(p2.ID, "执行 B", "")
	if err != nil {
		t.Fatal(err)
	}
	if execA.Model != "Claude Sonnet 4" || execA.Effort != "低" {
		t.Fatalf("executor inherits project default: %+v", execA)
	}
	if err := d.SetSessionModel(execA.ID, "GPT-5", "max"); err != nil {
		t.Fatalf("SetSessionModel execA: %v", err)
	}
	if got, src := d.ResolveSessionModel(execA.ID); got.Model != "GPT-5" || src != ModelSourceSession {
		t.Errorf("execA resolve = %+v source %q", got, src)
	}
	if err := d.SetProjectDefaultModel(p2.ID, "Claude Haiku 4", "high"); err != nil {
		t.Fatal(err)
	}
	if got := d.Session(execA.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("explicit execA overwritten by project default: %+v", got)
	}
	if got := d.Session(execB.ID); got.Model != "Claude Haiku 4" || got.Effort != "高" {
		t.Errorf("inherited execB did not follow project default: %+v", got)
	}
	if got := d.Session(SessionDev); got.Model != ProjectDefaultModel || got.Effort != EffortLabel(ProjectDefaultEffort) {
		t.Errorf("p1 executor affected by p2 default: %+v", got)
	}

	// 恢复继承只影响对应作用域。
	if err := d.SetSessionModel(SessionBotMain, "Claude Opus 4", "minimal"); err != nil {
		t.Fatal(err)
	}
	if err := d.InheritSessionModel(SessionBotMain); err != nil {
		t.Fatalf("InheritSessionModel: %v", err)
	}
	if got := d.Session(SessionBotMain); got.Model != "Claude Haiku 4" || got.Effort != "低" {
		t.Errorf("bot main after inherit = %+v", got)
	}
	if got := d.Session(p2Main.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("p2 override changed by session inherit: %+v", got)
	}
	if err := d.InheritProjectRole(p2.ID, RoleMain); err != nil {
		t.Fatal(err)
	}
	if got := d.Session(p2Main.ID); got.Model != "Claude Haiku 4" || got.Effort != "低" {
		t.Errorf("p2 main after role inherit = %+v", got)
	}
	if got := d.Session(execA.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("explicit execA changed by project role inherit: %+v", got)
	}
	if err := d.ResetProjectRoleOverrides(p2.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.InheritProjectDefaultModel(p2.ID); err != nil {
		t.Fatal(err)
	}
	if got := d.Session(execB.ID); got.Model != ProjectDefaultModel || got.Effort != EffortLabel(ProjectDefaultEffort) {
		t.Errorf("execB after project inherit = %+v", got)
	}
	if got := d.Session(execA.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("execA explicit changed by project default inherit: %+v", got)
	}

	// 全局恢复默认只影响全局，不清项目或会话覆盖。
	if err := d.SetProjectRole(ContactBotID, RoleReviewer, "Claude Haiku 4", "medium"); err != nil {
		t.Fatal(err)
	}
	if err := d.ResetGlobalRoles(); err != nil {
		t.Fatal(err)
	}
	if got := d.GlobalRole(RoleMain); got.Model != "Claude Sonnet 4" || got.Effort != "medium" {
		t.Errorf("global main after reset = %+v", got)
	}
	if got, _ := d.ProjectRole(ContactBotID, RoleReviewer); got.Model != "Claude Haiku 4" || got.Effort != "medium" {
		t.Errorf("project override lost on global reset: %+v", got)
	}
	if got := d.Session(execA.ID); got.Model != "GPT-5" || got.Effort != "最大" {
		t.Errorf("session override lost on global reset: %+v", got)
	}
	if got := d.Session(p2Main.ID); got.Model != "Claude Sonnet 4" || got.Effort != "中" {
		t.Errorf("inherited p2 main after global reset = %+v", got)
	}
}

func TestP07SharedCatalogScopesAndDisabledPrompt(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地测试", URL: "http://127.0.0.1:9000/v1", Models: "Demo Model A / Demo Model B",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateProject(DefaultProjectConfig("Docs Bot", "owner/docs")); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()
	tt.Frame()
	for _, name := range []string{"全局默认", "RoamBlocks", "Docs Bot"} {
		if !tt.HasExactText(name) {
			t.Errorf("scope tab %q missing: %q", name, tt.Texts())
		}
	}
	// 自定义模型出现在角色模型下拉里。
	if err := tt.Click("日常主聊模型"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Demo Model A", "Demo Model B"} {
		if !tt.HasExactText(want) {
			t.Errorf("page07 model dropdown misses %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Demo Model A"); err != nil {
		t.Fatal(err)
	}
	if got := d.GlobalRole(RoleMain); got.Model != "Demo Model A" {
		t.Errorf("global main after UI select = %+v", got)
	}
	// 全局改动传导到未覆盖项目作用域；编辑 Docs Bot 只覆盖它自己。
	if err := tt.Click("Docs Bot"); err != nil {
		t.Fatal(err)
	}
	st := p07StateOf(a)
	if got := st.values[2][0].model.Get(); got != "Demo Model A" {
		t.Errorf("inherited Docs Bot main display = %q", got)
	}
	if err := tt.Click("独立审查模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}
	projects := d.ProjectBots()
	var docsID string
	for _, p := range projects {
		if p.Name == "Docs Bot" {
			docsID = p.ID
		}
	}
	if docsID == "" {
		t.Fatal("Docs Bot missing")
	}
	if !d.ProjectRoleOverridden(docsID, RoleReviewer) {
		t.Error("Docs Bot reviewer override not recorded")
	}
	if d.ProjectRoleOverridden(ContactBotID, RoleReviewer) {
		t.Error("RoamBlocks should not be overridden")
	}
	if got, _ := d.ProjectRole(ContactBotID, RoleReviewer); got.Model != "GPT-5" {
		t.Errorf("RoamBlocks reviewer changed: %+v", got)
	}
	if err := tt.Click("恢复默认配置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认重置"); err != nil {
		t.Fatal(err)
	}
	if d.ProjectRoleOverridden(docsID, RoleReviewer) {
		t.Error("project reset should clear only the project scope override")
	}
	if got, _ := d.ProjectRole(docsID, RoleReviewer); got.Model != "GPT-5" {
		t.Errorf("Docs Bot reviewer after reset = %+v", got)
	}

	// 停用模型保留选择并显示明确提示。
	if err := d.SetModelDisabled("GPT-5", true); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("全局默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("模型已停用，请重新选择") {
		t.Errorf("page07 missing disabled model warning: %q", tt.Texts())
	}
	if got := d.GlobalRole(RoleReviewer); got.Model != "GPT-5" {
		t.Errorf("disabled model selection changed silently: %+v", got)
	}
}

func TestComposerModelCatalogInheritanceDisabledAndSendBlocked(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地测试", URL: "http://127.0.0.1:9000/v1", Models: "Demo Model A / Demo Model B",
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetGlobalRole(RoleMain, "Demo Model A", "high"); err != nil {
		t.Fatal(err)
	}
	tt := openComposer(t, a, 5)
	defer tt.Close()
	if !tt.HasExactText("模型：Demo Model A") {
		t.Errorf("composer should follow global catalog: %q", tt.Texts())
	}
	if err := tt.Click("模型：Demo Model A"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Demo Model B") || !tt.HasExactText("恢复继承") {
		t.Errorf("model menu misses shared options or inherit action: %q", tt.Texts())
	}
	if err := tt.Click("Demo Model B"); err != nil {
		t.Fatal(err)
	}
	if got, src := d.ResolveSessionModel(SessionBotMain); got.Model != "Demo Model B" || src != ModelSourceSession {
		t.Errorf("composer choose = %+v source %q", got, src)
	}
	// 恢复继承回到全局默认。
	if err := tt.Click("模型：Demo Model B"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("恢复继承"); err != nil {
		t.Fatal(err)
	}
	if d.SessionModelOverridden(SessionBotMain) {
		t.Error("restore inheritance should clear session override")
	}
	if got, src := d.ResolveSessionModel(SessionBotMain); got.Model != "Demo Model A" || src != ModelSourceGlobal {
		t.Errorf("after inherit = %+v source %q", got, src)
	}

	// 停用当前模型：保留指定、显示提示，Enter 与按钮都不发送且保留草稿与附件。
	if err := d.SetModelDisabled("Demo Model A", true); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("模型已停用") {
		t.Errorf("composer missing disabled warning: %q", tt.Texts())
	}
	if err := tt.Click("添加附件"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("guard.log"); err != nil {
		t.Fatal(err)
	}
	tt.Type("模型停用期间尝试发送")
	before := len(d.Session(SessionBotMain).Messages)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := d.Draft(SessionBotMain); got != "模型停用期间尝试发送" {
		t.Errorf("enter cleared draft while model disabled: %q", got)
	}
	if len(d.Session(SessionBotMain).Messages) != before || d.Session(SessionBotMain).Running {
		t.Error("enter sent message while model disabled")
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := d.Draft(SessionBotMain); got != "模型停用期间尝试发送" {
		t.Errorf("send button cleared draft while model disabled: %q", got)
	}
	if len(d.Session(SessionBotMain).Messages) != before || d.Session(SessionBotMain).Running {
		t.Error("send button sent message while model disabled")
	}
	if !tt.HasText("移除附件 guard.log") {
		t.Errorf("attachment lost while send blocked: %q", tt.Texts())
	}

	// 切换有效模型后恢复发送。
	if err := tt.Click("模型：Demo Model A"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Demo Model B"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasExactText("模型已停用") {
		t.Error("warning remained after choosing an enabled model")
	}
	tt.Key(0, ui.KeyEnter)
	if got := d.Draft(SessionBotMain); got != "" {
		t.Errorf("valid model send kept draft: %q", got)
	}
	if len(d.Session(SessionBotMain).Messages) != before+2 || !d.Session(SessionBotMain).Running {
		t.Errorf("valid model did not send: messages=%d running=%v", len(d.Session(SessionBotMain).Messages), d.Session(SessionBotMain).Running)
	}
}

func TestP15CredentialsURLAndProviderSync(t *testing.T) {
	a, st, tt := p15Tester(t, 1140, 832)
	d := a.Demo()

	// 表单离线校验拒绝查询参数、片段与账号密码地址。
	for _, raw := range []string{
		"https://api.example.test/v1?api_key=secret",
		"https://api.example.test/v1#token",
		"https://" + "demo" + ":" + "secret" + "@api.example.test/v1",
	} {
		if _, _, msg := p15ValidateURL(raw); msg == "" {
			t.Errorf("p15ValidateURL(%q) should reject credentials", raw)
		}
	}
	p15Click(t, tt, "添加供应商")
	p15Type(t, tt, "供应商名称", "本地模型")
	p15Type(t, tt, "接入地址", "http://127.0.0.1:9000/v1")
	p15Type(t, tt, "默认模型", "本地模型 A / 本地模型 B")
	p15Type(t, tt, "API Key", "submit-secret-123")
	p15Click(t, tt, "添加")
	if len(st.providers) != 4 {
		t.Fatalf("provider add failed: %d", len(st.providers))
	}
	if st.edKey.Get() != "" {
		t.Errorf("submit kept key input: %q", st.edKey.Get())
	}
	added := st.providers[3]
	if added.ID != "custom-1" || !added.KeySet || !added.Gateway {
		t.Errorf("added provider = %+v", added)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "submit-secret-123") {
		t.Errorf("Demo JSON persisted simulated credential: %s", raw)
	}
	if !strings.Contains(string(raw), "本地模型 A") {
		t.Errorf("Demo JSON missing provider models")
	}

	// 目录同步：page07 与 composer 都能看到新增模型。
	if !d.ModelAvailable("本地模型 A") || !d.ModelAvailable("本地模型 B") {
		t.Fatalf("catalog missing new provider models: %v", d.ModelCatalog())
	}
	if choices := p07ModelChoices(d, "本地模型 A"); len(choices) < 6 {
		t.Errorf("page07 choices did not include provider models: %+v", choices)
	}

	// 编辑时输入新密钥然后取消，输入立即清空且不落任何状态。
	p15Click(t, tt, "配置 本地模型")
	p15Replace(t, tt, "默认模型", "本地模型 B")
	p15Type(t, tt, "API Key", "cancel-secret-456")
	p15Click(t, tt, "取消")
	if st.edKey.Get() != "" {
		t.Errorf("cancel kept key input: %q", st.edKey.Get())
	}
	raw, _ = json.Marshal(d)
	if strings.Contains(string(raw), "cancel-secret-456") || strings.Contains(string(raw), "submit-secret-123") {
		t.Errorf("credential leaked after cancel: %s", raw)
	}

	// 编辑输入密钥后 Esc，同样丢弃。
	p15Click(t, tt, "配置 本地模型")
	p15Type(t, tt, "API Key", "esc-secret-789")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.edKey.Get() != "" {
		t.Errorf("esc kept key input: %q", st.edKey.Get())
	}
	for _, p := range d.ModelProviders() {
		if p15ProviderContains(p, "cancel-secret-456") || p15ProviderContains(p, "esc-secret-789") || p15ProviderContains(p, "submit-secret-123") {
			t.Errorf("provider record contains credential: %+v", p)
		}
	}
	if got := d.ProvidersNamesForTest(); got == "" {
		t.Fatal("providers unexpectedly empty")
	}

	// 修改供应商模型说明后旧模型停用，聊天输入器给出提示并保留指定。
	if err := d.SetSessionModel(SessionBotMain, "本地模型 A", "high"); err != nil {
		t.Fatal(err)
	}
	p15Click(t, tt, "配置 本地模型")
	p15Replace(t, tt, "默认模型", "本地模型 B")
	p15Click(t, tt, "保存")
	if d.ModelAvailable("本地模型 A") {
		t.Errorf("old model should be disabled after provider edit: %v", d.ModelCatalog())
	}
	if cfg, _ := d.ResolveSessionModel(SessionBotMain); cfg.Model != "本地模型 A" {
		t.Errorf("disabled selected model changed silently: %+v", cfg)
	}
	tt2 := openComposer(t, a, 5)
	defer tt2.Close()
	if !tt2.HasExactText("模型已停用") {
		t.Errorf("composer missing disabled prompt after provider edit: %q", tt2.Texts())
	}
	if _, err := d.CreateProject(DefaultProjectConfig("Docs Bot", "owner/docs")); err != nil {
		t.Fatal(err)
	}
	if roots := mcProviderList(t, d); len(roots) != 4 {
		t.Errorf("provider list changed unexpectedly: %d", len(roots))
	}
}

// ProvidersNamesForTest is a small helper to assert provider state stays readable.
func (d *Demo) ProvidersNamesForTest() string {
	var b strings.Builder
	for _, p := range d.ModelProviders() {
		b.WriteString(p.Name)
		b.WriteString(";")
	}
	return b.String()
}

func TestP15NarrowDialogButtonsReachable(t *testing.T) {
	_, _, tt := p15Tester(t, 390, 480)
	p15Click(t, tt, "添加供应商")
	p15Click(t, tt, "校验")
	tt.Frame()
	dlg := p15Access(t, tt, ui.RoleDialog, "添加供应商")
	b := dlg.Bounds
	if b.X < -0.5 || b.X+b.W > 390.5 || b.Y < -0.5 || b.Y+b.H > 480.5 {
		t.Fatalf("dialog outside narrow window: %+v", b)
	}
	for _, label := range []string{"取消", "校验", "添加"} {
		btn := p15Access(t, tt, ui.RoleButton, label)
		bb := btn.Bounds
		if bb.W <= 0 || bb.H <= 0 {
			t.Errorf("%s button has no size: %+v", label, bb)
		}
		if bb.X < b.X-0.5 || bb.X+bb.W > b.X+b.W+0.5 || bb.Y < b.Y-0.5 || bb.Y+bb.H > b.Y+b.H+0.5 {
			t.Errorf("%s button outside dialog: button=%+v dialog=%+v", label, bb, b)
		}
	}
	p15Click(t, tt, "取消")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); ok {
		t.Error("cancel button in narrow dialog did not close")
	}
}

func TestModelConfigWorkspacePersistenceAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model-config.json")
	a1, st1 := wsTestAttach(t, path)
	d := a1.Demo()
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地持久化", URL: "http://127.0.0.1:9100/v1", Models: "本地模型 A / 本地模型 B", KeySet: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地免密钥", URL: "http://127.0.0.1:9200/v1", Models: "本地模型 C",
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetGlobalRole(RoleMain, "本地模型 A", "high"); err != nil {
		t.Fatal(err)
	}
	p2, err := d.CreateProject(DefaultProjectConfig("Docs Bot", "owner/docs"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectRole(p2.ID, RoleReviewer, "GPT-5", "max"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectDefaultModel(p2.ID, "本地模型 B", "low"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSessionModel(SessionBotMain, "本地模型 B", "minimal"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetModelDisabled("GPT-5", true); err != nil {
		t.Fatal(err)
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	fileBytes := wsTestReadBytes(t, path)
	for _, sentinel := range []string{"submit-secret-123", "cancel-secret-456", "esc-secret-789", "mio-demo-secret-sentinel-132"} {
		if strings.Contains(string(fileBytes), sentinel) {
			t.Errorf("workspace file contains credential sentinel %q", sentinel)
		}
	}

	// 重启恢复模型目录、供应商（只有 KeySet）、全局/项目/会话覆盖与停用状态。
	a2, st2 := wsTestAttach(t, path)
	if status := st2.Status(); status.LastError != "" || status.ReadOnly || !status.Loaded {
		t.Fatalf("restart status = %+v", status)
	}
	d2 := a2.Demo()
	if !d2.ModelAvailable("本地模型 A") || !d2.ModelAvailable("本地模型 B") {
		t.Errorf("restart lost provider catalog: %v", d2.ModelCatalog())
	}
	keySetTrue, keySetFalse := false, false
	for _, p := range d2.ModelProviders() {
		switch p.Name {
		case "本地持久化":
			keySetTrue = p.KeySet
		case "本地免密钥":
			keySetFalse = !p.KeySet
		}
	}
	if !keySetTrue {
		t.Errorf("restart lost KeySet=true flag: %+v", d2.ModelProviders())
	}
	if !keySetFalse {
		t.Errorf("restart lost KeySet=false flag: %+v", d2.ModelProviders())
	}
	if got := d2.GlobalRole(RoleMain); got.Model != "本地模型 A" || got.Effort != "high" {
		t.Errorf("restart global role = %+v", got)
	}
	if got, src := d2.ResolveSessionModel(SessionBotMain); got.Model != "本地模型 B" || got.Effort != "minimal" || src != ModelSourceSession {
		t.Errorf("restart session override = %+v source %q", got, src)
	}
	if got := d2.Session(SessionBotMain); got.Model != "本地模型 B" || got.Effort != "极低" {
		t.Errorf("restart session fields = %+v", got)
	}
	if got, _ := d2.ProjectRole(p2.ID, RoleReviewer); got.Model != "GPT-5" || got.Effort != "max" {
		t.Errorf("restart project role override = %+v", got)
	}
	if got := d2.ProjectProfile(p2.ID).DefaultModel; got != "本地模型 B" {
		t.Errorf("restart project default model = %q", got)
	}
	if d2.ModelAvailable("GPT-5") {
		t.Error("restart lost disabled model flag")
	}
	if got := d2.GlobalRole(RolePlanner); got.Model != "Claude Opus 4" {
		t.Errorf("restart unrelated role changed: %+v", got)
	}
}

// TestP132Showcase 渲染 1440×900 的第 07 页，展示第二个项目作用域、
// 新增模拟供应商模型与停用模型提示。设置 MIO_P132_SCREENSHOT 时写出
// PR 使用的原生截图 docs/images/desktop/issue-132.png。
func TestP132Showcase(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	if err := d.SaveModelProvider(ModelProvider{
		Name: "本地测试", URL: "http://127.0.0.1:9000/v1", Models: "本地模型 A / 本地模型 B",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateProject(DefaultProjectConfig("Docs Bot", "owner/docs")); err != nil {
		t.Fatal(err)
	}
	if err := d.SetGlobalRole(RoleMain, "本地模型 A", "high"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetModelDisabled("GPT-5", true); err != nil {
		t.Fatal(err)
	}
	a.startAt(7)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("image size = %v", img.Rect)
	}
	if out := os.Getenv("MIO_P132_SCREENSHOT"); out != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%dx%d)", out, img.Rect.Dx(), img.Rect.Dy())
	}
}
