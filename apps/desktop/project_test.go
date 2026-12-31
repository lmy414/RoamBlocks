package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func p129CreateProject(t *testing.T, d *Demo, name, dir string, dirs ...string) *Contact {
	t.Helper()
	cfg := DefaultProjectConfig(name, dir)
	if len(dirs) > 0 {
		cfg.Dirs = dirs
	}
	c, err := d.CreateProject(cfg)
	if err != nil {
		t.Fatalf("CreateProject(%q): %v", name, err)
	}
	return c
}

func p129CreateSession(t *testing.T, d *Demo, projectID, role, title string) *Session {
	t.Helper()
	s, err := d.CreateSession(projectID, role, title)
	if err != nil {
		t.Fatalf("CreateSession(%s,%s): %v", projectID, role, err)
	}
	return s
}

func TestProjectModelInitialDefaults(t *testing.T) {
	d := newDemo()
	if len(d.Contacts) != 2 || len(d.Sessions) != 5 {
		t.Fatalf("初始状态必须保留 Mio 与 RoamBlocks 及原五个会话：contacts=%d sessions=%d", len(d.Contacts), len(d.Sessions))
	}
	if p := d.Contact(ContactMioID).Profile; p != nil {
		t.Fatalf("Mio 不应有项目资料：%+v", p)
	}
	profile := d.ProjectProfile(ContactBotID)
	if profile == nil {
		t.Fatal("RoamBlocks 缺少项目资料")
	}
	if profile.Dir != ProjectDefaultDir || len(profile.Dirs) != 1 || profile.Dirs[0] != ProjectDefaultDir {
		t.Fatalf("默认目录不符：Dir=%q Dirs=%v", profile.Dir, profile.Dirs)
	}
	if !profile.Worktree || profile.Permission != ProjectPermissionWrite || !profile.RequireReview {
		t.Fatalf("默认权限/工作树不符：%+v", profile)
	}
	if profile.DefaultModel != ProjectDefaultModel || profile.DefaultEffort != ProjectDefaultEffort {
		t.Fatalf("默认模型不符：%+v", profile)
	}
	if profile.ListenerPaused || profile.Archived {
		t.Fatalf("默认监听/归档状态不符：%+v", profile)
	}
	wantRoles := map[string]RoleConfig{
		RoleMain:     {Model: "Claude Sonnet 4", Effort: "medium"},
		RoleListener: {Model: "Claude Haiku 4", Effort: "off"},
		RolePlanner:  {Model: "Claude Opus 4", Effort: "high"},
		RoleReviewer: {Model: "GPT-5", Effort: "high"},
	}
	for role, want := range wantRoles {
		got, ok := d.ProjectRole(ContactBotID, role)
		if !ok || got != want {
			t.Fatalf("角色 %s = %+v ok=%v，want %+v", role, got, ok, want)
		}
	}
	if got, ok := d.ProjectRole(ContactBotID, RoleExecutor); !ok || got.Model != ProjectDefaultModel || got.Effort != ProjectDefaultEffort {
		t.Fatalf("执行角色默认 = %+v ok=%v", got, ok)
	}
	roleByID := map[string]string{
		SessionMioMain: RoleMain, SessionBotMain: RoleMain, SessionCoord: RolePlanner,
		SessionDev: RoleExecutor, SessionReview: RoleReviewer,
	}
	for id, want := range roleByID {
		if got := d.SessionRole(id); got != want {
			t.Fatalf("会话 %s 角色 = %q，want %q", id, got, want)
		}
		if d.SessionArchived(id) {
			t.Fatalf("初始会话 %s 不应已归档", id)
		}
	}
	if d.Session(SessionDev).ParentID != SessionCoord || d.Session(SessionReview).ParentID != SessionCoord {
		t.Fatalf("原开发/审查应挂在统筹下：dev=%q review=%q", d.Session(SessionDev).ParentID, d.Session(SessionReview).ParentID)
	}
	if d.NextProject != 1 || d.NextSession != 1 {
		t.Fatalf("初始编号游标 = %d/%d，want 1/1", d.NextProject, d.NextSession)
	}
	if len(d.ProjectBots()) != 1 || len(d.ArchivedProjectBots()) != 0 || len(d.AllProjectBots()) != 1 {
		t.Fatalf("项目 Bot 列表不符：active=%d archived=%d all=%d", len(d.ProjectBots()), len(d.ArchivedProjectBots()), len(d.AllProjectBots()))
	}
	if !d.ProjectListenerActive(ContactBotID) || !d.ProjectCanEditSource(ContactBotID) || d.ProjectArchived(ContactBotID) {
		t.Fatal("默认监听应启用、可改源码且未归档")
	}
	if len(d.VisibleSessions()) != 5 || len(d.Tabs()) != 5 || len(d.SubSessions(ContactBotID)) != 3 {
		t.Fatalf("一期场景被破坏：visible=%d tabs=%d subs=%d", len(d.VisibleSessions()), len(d.Tabs()), len(d.SubSessions(ContactBotID)))
	}
	if got := d.HistoryView().Total; got != 128 {
		t.Fatalf("初始历史总数 = %d，want 128", got)
	}
	roles := LongTermRoles()
	roles[0] = "modified"
	if LongTermRoles()[0] != RoleMain {
		t.Fatal("LongTermRoles 必须返回副本")
	}
	if got, err := NormalizeEffort("高"); err != nil || got != "high" {
		t.Fatalf("NormalizeEffort 高 = %q err=%v", got, err)
	}
	if EffortLabel("medium") != "中" || EffortLabel("高") != "高" {
		t.Fatalf("EffortLabel 标签不符：%q %q", EffortLabel("medium"), EffortLabel("高"))
	}
	if _, err := NormalizeEffort("weird"); err == nil {
		t.Fatal("无效推理档位应报错")
	}
}

func TestProjectCreateEditDirsAndListener(t *testing.T) {
	d := newDemo()
	cfg := DefaultProjectConfig("Docs Bot", "owner/mio-docs")
	cfg.Dirs = []string{"owner/mio-docs", "owner/shared/docs", "owner/MIO-DOCS"}
	contact, err := d.CreateProject(cfg)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if contact.ID != "project-1" || contact.Name != "Docs Bot" || contact.Kind != ContactKindBot || contact.Avatar != ProjectDefaultAvatar {
		t.Fatalf("新项目联系人不符：%+v", contact)
	}
	profile := contact.Profile
	if profile == nil {
		t.Fatal("新项目缺少 Profile")
	}
	if profile.Dir != "owner/mio-docs" || len(profile.Dirs) != 2 || profile.Dirs[0] != "owner/mio-docs" || profile.Dirs[1] != "owner/shared/docs" {
		t.Fatalf("目录列表未去重或主目录不符：Dir=%q Dirs=%v", profile.Dir, profile.Dirs)
	}
	if !profile.Worktree || profile.Permission != ProjectPermissionWrite || !profile.RequireReview {
		t.Fatalf("新项目默认权限不符：%+v", profile)
	}
	if d.NextProject != 2 || d.NextSession != 2 || d.Contacts[2] != contact {
		t.Fatalf("新项目游标/联系人异常：NextProject=%d NextSession=%d", d.NextProject, d.NextSession)
	}
	if len(d.ProjectBots()) != 2 || len(d.Contacts) != 3 {
		t.Fatalf("项目 Bot 计数异常：active=%d contacts=%d", len(d.ProjectBots()), len(d.Contacts))
	}
	main := d.PrimarySession(contact.ID)
	if main == nil || main.ID != "session-1" || main.Role != RoleMain || main.Kind != SessionKindBot || main.Title != "Docs Bot" {
		t.Fatalf("新项目主会话不符：%+v", main)
	}
	if main.Model != "Claude Sonnet 4" || main.Effort != "中" || main.Draft != "" {
		t.Fatalf("新项目主会话默认模型/草稿不符：%+v", main)
	}
	if len(d.VisibleSessions()) != 6 {
		t.Fatalf("可见会话 = %d，want 6", len(d.VisibleSessions()))
	}

	// 创建校验：重名目录（大小写忽略）、空名、空目录、非法权限/档位/角色都不创建。
	beforeContacts := len(d.Contacts)
	beforeProject := d.NextProject
	badConfigs := []ProjectConfig{
		func() ProjectConfig { c := DefaultProjectConfig("Other", "OWNER/MIO-DOCS"); return c }(),
		func() ProjectConfig { c := DefaultProjectConfig("Other", "owner/shared/docs"); return c }(),
		func() ProjectConfig { c := DefaultProjectConfig("", "owner/x"); return c }(),
		func() ProjectConfig { c := DefaultProjectConfig("Other", ""); c.Dirs = nil; return c }(),
		func() ProjectConfig { c := DefaultProjectConfig("Other", "owner/x"); c.Permission = "bogus"; return c }(),
		func() ProjectConfig {
			c := DefaultProjectConfig("Other", "owner/x")
			c.DefaultEffort = "bogus"
			return c
		}(),
		func() ProjectConfig {
			c := DefaultProjectConfig("Other", "owner/x")
			c.Roles = map[string]RoleConfig{RoleExecutor: {Model: "GPT-5", Effort: "high"}}
			return c
		}(),
		func() ProjectConfig {
			c := DefaultProjectConfig("Other", "owner/x")
			c.Dirs = []string{"owner/x", "owner/\nbad"}
			return c
		}(),
	}
	for i, c := range badConfigs {
		if _, err := d.CreateProject(c); err == nil {
			t.Fatalf("非法创建配置 #%d 应失败：%+v", i, c)
		}
	}
	if len(d.Contacts) != beforeContacts || d.NextProject != beforeProject {
		t.Fatalf("失败的创建修改了状态：contacts=%d NextProject=%d", len(d.Contacts), d.NextProject)
	}

	// 目录增删改、去重与跨项目冲突。
	dirs := d.ProjectDirs(contact.ID)
	dirs[0] = "tamper"
	if d.ProjectProfile(contact.ID).Dir != "owner/mio-docs" {
		t.Fatal("ProjectDirs 必须返回副本")
	}
	if err := d.AddProjectDir(contact.ID, "owner/docs-3"); err != nil {
		t.Fatalf("AddProjectDir: %v", err)
	}
	if err := d.AddProjectDir(contact.ID, "OWNER/DOCS-3"); err != nil {
		t.Fatalf("AddProjectDir 去重应幂等：%v", err)
	}
	if got := len(d.ProjectDirs(contact.ID)); got != 3 {
		t.Fatalf("目录数量 = %d，want 3", got)
	}
	if err := d.AddProjectDir(contact.ID, ProjectDefaultDir); err == nil {
		t.Fatal("跨项目重复目录应失败")
	}
	if err := d.AddProjectDir(contact.ID, "  "); err == nil {
		t.Fatal("空目录应失败")
	}
	if err := d.EditProjectDir(contact.ID, "owner/shared/docs", "owner/shared/docs-v2"); err != nil {
		t.Fatalf("EditProjectDir: %v", err)
	}
	if err := d.EditProjectDir(contact.ID, "owner/missing", "owner/x"); err == nil {
		t.Fatal("编辑不存在目录应失败")
	}
	if err := d.EditProjectDir(contact.ID, "owner/shared/docs-v2", "owner/docs-3"); err == nil {
		t.Fatal("编辑到同项目已有目录应失败")
	}
	if err := d.EditProjectDir(contact.ID, "owner/shared/docs-v2", ProjectDefaultDir); err == nil {
		t.Fatal("编辑到其他项目目录应失败")
	}
	if err := d.SetProjectDir(contact.ID, "owner/docs-new"); err != nil {
		t.Fatalf("SetProjectDir: %v", err)
	}
	if got := d.ProjectDirs(contact.ID); len(got) != 3 || got[0] != "owner/docs-new" || got[1] != "owner/shared/docs-v2" || got[2] != "owner/docs-3" {
		t.Fatalf("SetProjectDir 应保留其余目录：%v", got)
	}
	if err := d.SetProjectDirs(contact.ID, []string{"owner/a", "owner/A", "owner/b"}); err != nil {
		t.Fatalf("SetProjectDirs: %v", err)
	}
	if got := d.ProjectDirs(contact.ID); len(got) != 2 || got[0] != "owner/a" || got[1] != "owner/b" {
		t.Fatalf("SetProjectDirs 去重失败：%v", got)
	}
	if err := d.SetProjectDirs(contact.ID, []string{"  "}); err == nil {
		t.Fatal("空目录列表应失败")
	}
	if err := d.SetProjectDirs(contact.ID, []string{"owner/a", ProjectDefaultDir}); err == nil {
		t.Fatal("目录列表包含其他项目目录应失败")
	}
	if err := d.RemoveProjectDir(contact.ID, "owner/a"); err != nil {
		t.Fatalf("RemoveProjectDir 主目录: %v", err)
	}
	if p := d.ProjectProfile(contact.ID); p.Dir != "owner/b" || len(p.Dirs) != 1 || p.Dirs[0] != "owner/b" {
		t.Fatalf("移除主目录后应接替：Dir=%q Dirs=%v", p.Dir, p.Dirs)
	}
	if err := d.RemoveProjectDir(contact.ID, "owner/b"); err == nil {
		t.Fatal("至少保留一个目录")
	}
	if err := d.RemoveProjectDir(contact.ID, "owner/none"); err == nil {
		t.Fatal("移除不存在目录应失败")
	}
	if err := d.SetProjectDirs(contact.ID, []string{"owner/docs", "owner/extra"}); err != nil {
		t.Fatalf("SetProjectDirs final: %v", err)
	}
	if !d.ProjectHasDir(contact.ID, "OWNER/DOCS") || d.ProjectHasDir(contact.ID, "owner/none") {
		t.Fatal("ProjectHasDir 判断不符")
	}

	// 编辑名称、头像、权限与角色；稳定 ID 与会话不变，草稿保留。
	if main == nil {
		t.Fatal("missing main session")
	}
	if !d.SetDraft(main.ID, "主会话草稿") {
		t.Fatal("SetDraft failed")
	}
	if err := d.RenameProject(contact.ID, "  "); err == nil {
		t.Fatal("空名称应失败")
	}
	if err := d.RenameProject(contact.ID, "Docs Bot 2"); err != nil {
		t.Fatalf("RenameProject: %v", err)
	}
	if contact.ID != "project-1" || contact.Name != "Docs Bot 2" || d.Session(main.ID).Title != "Docs Bot 2" {
		t.Fatalf("改名结果不符：%+v title=%q", contact, d.Session(main.ID).Title)
	}
	if got := d.Draft(main.ID); got != "主会话草稿" {
		t.Fatalf("改名影响草稿：%q", got)
	}
	if err := d.SetProjectAvatar(contact.ID, " "); err == nil {
		t.Fatal("空头像应失败")
	}
	if err := d.SetProjectAvatar(contact.ID, "bot3"); err != nil || contact.Avatar != "bot3" {
		t.Fatalf("SetProjectAvatar err=%v avatar=%q", err, contact.Avatar)
	}
	if err := d.SetProjectWorktree(contact.ID, false); err != nil || profile.Worktree {
		t.Fatalf("SetProjectWorktree err=%v worktree=%v", err, profile.Worktree)
	}
	if err := d.SetProjectPermission(contact.ID, "bogus"); err == nil {
		t.Fatal("非法权限应失败")
	}
	if err := d.SetProjectPermission(contact.ID, "仅只读"); err != nil || d.ProjectCanEditSource(contact.ID) {
		t.Fatalf("只读权限设置失败：err=%v can=%v", err, d.ProjectCanEditSource(contact.ID))
	}
	if err := d.SetProjectPermission(contact.ID, ProjectPermissionWrite); err != nil || !d.ProjectCanEditSource(contact.ID) {
		t.Fatalf("写权限设置失败：err=%v", err)
	}
	if err := d.SetProjectRequireReview(contact.ID, false); err != nil || profile.RequireReview {
		t.Fatalf("SetProjectRequireReview err=%v value=%v", err, profile.RequireReview)
	}
	if err := d.SetProjectDefaultModel(contact.ID, " ", "high"); err == nil {
		t.Fatal("空模型应失败")
	}
	if err := d.SetProjectDefaultModel(contact.ID, "GPT-5", "weird"); err == nil {
		t.Fatal("非法档位应失败")
	}
	if err := d.SetProjectDefaultModel(contact.ID, "GPT-5", "xhigh"); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	if profile.DefaultModel != "GPT-5" || profile.DefaultEffort != "xhigh" {
		t.Fatalf("项目默认模型不符：%+v", profile)
	}
	if err := d.SetProjectRole(contact.ID, RoleListener, "Claude Haiku 4", "low"); err != nil {
		t.Fatalf("SetProjectRole: %v", err)
	}
	if err := d.SetProjectRole(contact.ID, RoleExecutor, "GPT-5", "high"); err == nil {
		t.Fatal("executor 不是长期角色配置项")
	}
	if err := d.SetProjectRole(contact.ID, RolePlanner, "", "high"); err == nil {
		t.Fatal("空模型应失败")
	}
	update := ProjectConfig{
		Name:          "Docs Bot 3",
		Avatar:        "eng",
		Dirs:          []string{"owner/updated", "owner/UPDATED"},
		Worktree:      true,
		Permission:    ProjectPermissionWrite,
		RequireReview: true,
		DefaultModel:  "Claude Sonnet 4",
		DefaultEffort: "max",
		Roles:         map[string]RoleConfig{RoleReviewer: {Model: "GPT-5", Effort: "medium"}},
	}
	if err := d.UpdateProject(contact.ID, update); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	if contact.Name != "Docs Bot 3" || contact.Avatar != "eng" || profile.Dir != "owner/updated" || len(profile.Dirs) != 1 {
		t.Fatalf("整体更新不符：%+v profile=%+v", contact, profile)
	}
	if !profile.Worktree || !profile.RequireReview || profile.DefaultModel != "Claude Sonnet 4" || profile.DefaultEffort != "max" {
		t.Fatalf("整体更新字段不符：%+v", profile)
	}
	if profile.Roles[RoleListener].Effort != "low" || profile.Roles[RoleReviewer].Effort != "medium" {
		t.Fatalf("角色合并不符：%+v", profile.Roles)
	}
	if got := d.Draft(main.ID); got != "主会话草稿" {
		t.Fatalf("编辑影响草稿：%q", got)
	}
	if err := d.UpdateProject(contact.ID, ProjectConfig{Name: "", Dir: "owner/x"}); err == nil {
		t.Fatal("整体更新缺名称应失败")
	}
	if err := d.UpdateProject(contact.ID, ProjectConfig{Name: "X", Dirs: nil, Dir: ""}); err == nil {
		t.Fatal("整体更新缺目录应失败")
	}
	if err := d.UpdateProject(contact.ID, ProjectConfig{Name: "X", Dir: ProjectDefaultDir}); err == nil {
		t.Fatal("整体更新目录冲突应失败")
	}
	if err := d.UpdateProject(ContactMioID, update); err == nil {
		t.Fatal("Mio 不可编辑为项目")
	}

	// 监听暂停与恢复。
	if err := d.PauseProjectListener(contact.ID); err != nil || !d.ProjectListenerPaused(contact.ID) || d.ProjectListenerActive(contact.ID) {
		t.Fatalf("暂停监听失败：err=%v paused=%v active=%v", err, d.ProjectListenerPaused(contact.ID), d.ProjectListenerActive(contact.ID))
	}
	if err := d.PauseProjectListener(contact.ID); err != nil {
		t.Fatal("重复暂停应幂等")
	}
	paused, err := d.ToggleProjectListener(contact.ID)
	if err != nil || paused || !d.ProjectListenerActive(contact.ID) {
		t.Fatalf("ToggleProjectListener = %v err=%v", paused, err)
	}
	paused, err = d.ToggleProjectListener(contact.ID)
	if err != nil || !paused || d.ProjectListenerActive(contact.ID) {
		t.Fatalf("ToggleProjectListener 2 = %v err=%v", paused, err)
	}
	if err := d.ResumeProjectListener(contact.ID); err != nil || !d.ProjectListenerActive(contact.ID) {
		t.Fatalf("ResumeProjectListener err=%v active=%v", err, d.ProjectListenerActive(contact.ID))
	}
	if err := d.PauseProjectListener(ContactMioID); err == nil {
		t.Fatal("Mio 不可暂停监听")
	}

	// 项目归档/恢复：隐藏会话、切换当前会话、保留草稿与监听开关；归档期间拒绝修改。
	if !d.OpenSession(main.ID) {
		t.Fatal("OpenSession main failed")
	}
	if d.SessionID != main.ID {
		t.Fatalf("当前会话 = %q，want %q", d.SessionID, main.ID)
	}
	if err := d.PauseProjectListener(contact.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.ArchiveProject(contact.ID); err != nil {
		t.Fatalf("ArchiveProject: %v", err)
	}
	if !d.ProjectArchived(contact.ID) || d.ProjectListenerActive(contact.ID) || !d.ProjectListenerPaused(contact.ID) {
		t.Fatal("归档后项目状态不符")
	}
	if d.SessionID == main.ID || d.ActiveSession() == nil {
		t.Fatalf("归档项目应让出当前会话：%q", d.SessionID)
	}
	if d.OpenSession(main.ID) || d.OpenContact(contact.ID) {
		t.Fatal("归档项目的会话不能打开")
	}
	if len(d.ProjectBots()) != 1 || len(d.ArchivedProjectBots()) != 1 {
		t.Fatalf("归档项目列表不符：active=%d archived=%d", len(d.ProjectBots()), len(d.ArchivedProjectBots()))
	}
	for _, s := range d.VisibleSessions() {
		if s.ContactID == contact.ID {
			t.Fatalf("归档项目会话仍可见：%s", s.ID)
		}
	}
	if d.Draft(main.ID) != "主会话草稿" {
		t.Fatal("归档项目丢失草稿")
	}
	if err := d.RenameProject(contact.ID, "x"); err == nil {
		t.Fatal("归档项目不可改名")
	}
	if err := d.UpdateProject(contact.ID, ProjectConfig{Name: "x", Dir: "owner/x"}); err == nil {
		t.Fatal("归档项目不可编辑")
	}
	if err := d.SetProjectListenerPaused(contact.ID, false); err == nil {
		t.Fatal("归档项目不可改监听")
	}
	if err := d.AddProjectDir(contact.ID, "owner/y"); err == nil {
		t.Fatal("归档项目不可改目录")
	}
	if _, err := d.CreateSession(contact.ID, RolePlanner, "x"); err == nil {
		t.Fatal("归档项目不可新建会话")
	}
	if err := d.ArchiveProject(contact.ID); err != nil {
		t.Fatalf("重复归档应幂等：%v", err)
	}
	if err := d.RestoreProject(contact.ID); err != nil {
		t.Fatalf("RestoreProject: %v", err)
	}
	if d.ProjectArchived(contact.ID) || !d.ProjectListenerPaused(contact.ID) {
		t.Fatal("恢复后归档/暂停状态不符")
	}
	if !d.OpenSession(main.ID) || d.SessionID != main.ID {
		t.Fatal("恢复后会话应可打开")
	}
	if d.Draft(main.ID) != "主会话草稿" {
		t.Fatal("恢复项目丢失草稿")
	}
	if err := d.RestoreProject(contact.ID); err != nil {
		t.Fatalf("重复恢复应幂等：%v", err)
	}
	if err := d.ResumeProjectListener(contact.ID); err != nil || !d.ProjectListenerActive(contact.ID) {
		t.Fatalf("恢复后恢复监听失败：%v", err)
	}
	if err := d.ArchiveProject(ContactMioID); err == nil {
		t.Fatal("Mio 不可归档")
	}
	if err := d.RestoreProject("missing"); err == nil {
		t.Fatal("未知项目恢复应失败")
	}
}

func TestProjectRolesAndSessions(t *testing.T) {
	d := newDemo()
	if err := d.SetProjectRole(ContactBotID, RoleListener, "Claude Haiku 4", "minimal"); err != nil {
		t.Fatalf("SetProjectRole: %v", err)
	}
	if cfg, _ := d.ProjectRole(ContactBotID, RoleListener); cfg.Effort != "minimal" {
		t.Fatalf("监听角色档位 = %+v", cfg)
	}
	if err := d.SetProjectDefaultModel(ContactBotID, "GPT-5", "max"); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	if exec, _ := d.ProjectRole(ContactBotID, RoleExecutor); exec.Model != "GPT-5" || exec.Effort != "max" {
		t.Fatalf("执行默认模型 = %+v", exec)
	}
	if planner, _ := d.ProjectRole(ContactBotID, RolePlanner); planner.Model != "Claude Opus 4" || planner.Effort != "high" {
		t.Fatalf("修改默认模型不应覆盖统筹角色：%+v", planner)
	}

	cfg := DefaultProjectConfig("Lab", "owner/lab")
	cfg.Roles = map[string]RoleConfig{
		RoleMain:     {Model: "Claude Sonnet 4", Effort: "low"},
		RoleListener: {Model: "Claude Haiku 4", Effort: "medium"},
		RoleReviewer: {Model: "GPT-5", Effort: "high"},
	}
	lab, err := d.CreateProject(cfg)
	if err != nil {
		t.Fatalf("CreateProject lab: %v", err)
	}
	labMain := d.PrimarySession(lab.ID)
	if labMain == nil || labMain.Model != "Claude Sonnet 4" || labMain.Effort != "低" {
		t.Fatalf("新项目主会话角色配置未生效：%+v", labMain)
	}

	// 四角色建会话：模型/档位/标签/种类。
	listener := p129CreateSession(t, d, lab.ID, RoleListener, "  ")
	if listener.Title != "项目监听" || listener.Kind != SessionKindListener || listener.Role != RoleListener || listener.RoleLabel != "项目监听" {
		t.Fatalf("监听会话不符：%+v", listener)
	}
	if listener.Model != "Claude Haiku 4" || listener.Effort != "中" {
		t.Fatalf("监听会话模型不符：%+v", listener)
	}
	if _, err := d.CreateSession(lab.ID, RoleListener, "第二监听"); err == nil {
		t.Fatal("同一项目只允许一个监听会话")
	}
	planner := p129CreateSession(t, d, lab.ID, RolePlanner, "")
	if planner.Title != "统筹" || planner.Kind != SessionKindCoord || planner.RoleLabel != "统筹" || planner.Model != "Claude Opus 4" || planner.Effort != "高" {
		t.Fatalf("统筹会话不符：%+v", planner)
	}
	reviewer, err := d.CreateSessionWith(SessionSpec{
		ProjectID: lab.ID, Role: RoleReviewer, Title: " 审查 A ", Model: "GPT-5", Effort: "xhigh",
		ParentID: planner.ID, TaskID: "12", TaskLink: "#12 示例",
	})
	if err != nil {
		t.Fatalf("CreateSessionWith reviewer: %v", err)
	}
	if reviewer.Title != "审查 A" || reviewer.Kind != SessionKindReview || reviewer.RoleLabel != "独立审查" {
		t.Fatalf("审查会话不符：%+v", reviewer)
	}
	if reviewer.Model != "GPT-5" || reviewer.Effort != "极高" || reviewer.ParentID != planner.ID || reviewer.TaskID != "#12" || reviewer.TaskLink != "#12 示例" {
		t.Fatalf("审查会话参数不符：%+v", reviewer)
	}
	execA := p129CreateSession(t, d, lab.ID, RoleExecutor, "执行 A")
	if execA.Title != "执行 A" || execA.Kind != SessionKindDev || execA.RoleLabel != "开发" {
		t.Fatalf("执行会话 A 不符：%+v", execA)
	}
	if execA.Model != "Claude Opus 4" || execA.Effort != "高" {
		t.Fatalf("执行会话默认模型应取项目默认：%+v", execA)
	}
	execB, err := d.CreateSessionWith(SessionSpec{ProjectID: lab.ID, Role: RoleExecutor, Title: "执行 B", Effort: "高"})
	if err != nil {
		t.Fatalf("CreateSessionWith executor: %v", err)
	}
	if execB.Effort != "高" || execB.Draft != "" || execA.ID == execB.ID {
		t.Fatalf("执行会话 B 不符：%+v", execB)
	}
	execC, err := d.CreateExecutionSession(lab.ID, "执行 C", planner.ID)
	if err != nil || execC.Role != RoleExecutor || execC.ParentID != planner.ID {
		t.Fatalf("CreateExecutionSession = %+v err=%v", execC, err)
	}
	if err := d.SetSessionModel(execA.ID, "GPT-5", "low"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}
	if execA.Model != "GPT-5" || execA.Effort != "低" {
		t.Fatalf("独立执行会话模型未更新：%+v", execA)
	}
	if execB.Model != execA.Model && execB.Model == "GPT-5" {
		t.Fatalf("修改执行会话 A 影响了 B：%+v", execB)
	}
	if execB.Model != "Claude Opus 4" || execB.Effort != "高" {
		t.Fatalf("修改执行会话 A 影响项目默认或其他会话：%+v", execB)
	}
	if p, _ := d.ProjectRole(lab.ID, RoleExecutor); p.Model != "Claude Opus 4" || p.Effort != "high" {
		t.Fatalf("项目默认执行模型被单会话修改污染：%+v", p)
	}
	if err := d.SetSessionModel(execA.ID, "", "high"); err == nil {
		t.Fatal("空模型应失败")
	}
	if err := d.SetSessionModel(execA.ID, "GPT-5", "nope"); err == nil {
		t.Fatal("非法档位应失败")
	}
	if err := d.SetSessionModel("missing", "GPT-5", "high"); err == nil {
		t.Fatal("未知会话应失败")
	}

	// 主会话唯一、非法角色/项目、父会话校验。
	if _, err := d.CreateSession(lab.ID, RoleMain, "再建主会话"); err == nil {
		t.Fatal("主会话应唯一")
	}
	if _, err := d.CreateSession(lab.ID, "bogus", "x"); err == nil {
		t.Fatal("非法角色应失败")
	}
	if _, err := d.CreateSession(ContactMioID, RolePlanner, "x"); err == nil {
		t.Fatal("Mio 不可新建项目会话")
	}
	if _, err := d.CreateSession("missing", RolePlanner, "x"); err == nil {
		t.Fatal("未知项目应失败")
	}
	if _, err := d.CreateSessionWith(SessionSpec{ProjectID: lab.ID, Role: RoleExecutor, ParentID: "missing"}); err == nil {
		t.Fatal("未知父会话应失败")
	}
	if _, err := d.CreateSessionWith(SessionSpec{ProjectID: lab.ID, Role: RoleExecutor, ParentID: SessionCoord}); err == nil {
		t.Fatal("跨项目父会话应失败")
	}
	archivedParent := p129CreateSession(t, d, lab.ID, RolePlanner, "将归档父")
	if err := d.ArchiveSession(archivedParent.ID); err != nil {
		t.Fatalf("ArchiveSession parent: %v", err)
	}
	if _, err := d.CreateSessionWith(SessionSpec{ProjectID: lab.ID, Role: RoleExecutor, ParentID: archivedParent.ID}); err == nil {
		t.Fatal("已归档父会话不能挂新会话")
	}
	if err := d.SetSessionModel(archivedParent.ID, "GPT-5", "high"); err == nil {
		t.Fatal("已归档会话不可改模型")
	}
	if err := d.SetProjectRole(lab.ID, RoleMain, "Claude Sonnet 4", "off"); err != nil {
		t.Fatalf("SetProjectRole main: %v", err)
	}
	// 未单独指定的会话继承项目角色配置，跟随变更；显式指定的会话保持不变。
	if d.Session(labMain.ID).Model != "Claude Sonnet 4" || d.Session(labMain.ID).Effort != "关闭" {
		t.Fatalf("继承项目角色的会话应跟随配置：%+v", d.Session(labMain.ID))
	}
	if d.Session(reviewer.ID).Model != "GPT-5" || d.Session(reviewer.ID).Effort != "极高" {
		t.Fatalf("显式指定会话不应被项目角色变更改写：%+v", d.Session(reviewer.ID))
	}
	if err := d.ArchiveProject(lab.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateSession(lab.ID, RolePlanner, "归档后"); err == nil {
		t.Fatal("归档项目不可新建会话")
	}
}

func TestSessionLifecycleDraftsAndHistory(t *testing.T) {
	d := newDemo()
	baseHistory := d.HistoryView().Total
	if baseHistory != 128 {
		t.Fatalf("基线历史 = %d，want 128", baseHistory)
	}
	a := p129CreateSession(t, d, ContactBotID, RolePlanner, "归档目标")
	b := p129CreateSession(t, d, ContactBotID, RoleExecutor, "另一个")
	if !d.SetDraft(a.ID, "draft A") || !d.SetDraft(b.ID, "draft B") {
		t.Fatal("设置草稿失败")
	}
	if d.Draft(a.ID) != "draft A" || d.Draft(b.ID) != "draft B" {
		t.Fatal("草稿未按会话隔离")
	}
	if !d.AppendMessage(a.ID, &Message{FromUser: true, Blocks: []Block{prose("保留消息")}}) {
		t.Fatal("追加消息失败")
	}
	if !d.AppendMessage(b.ID, &Message{FromUser: true, Blocks: []Block{prose("B 消息")}}) {
		t.Fatal("追加消息 B 失败")
	}

	if err := d.RenameSession(a.ID, "  "); err == nil {
		t.Fatal("空标题改名应失败")
	}
	if err := d.RenameSession("missing", "x"); err == nil {
		t.Fatal("未知会话改名应失败")
	}
	if err := d.RenameSession(a.ID, "  新统筹  "); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	if a.Title != "新统筹" || a.ID == "" || d.Draft(a.ID) != "draft A" || len(a.Messages) != 1 {
		t.Fatalf("改名影响会话标识/草稿/消息：%+v", a)
	}
	if !d.OpenSession(a.ID) {
		t.Fatal("OpenSession A failed")
	}
	if d.SessionID != a.ID {
		t.Fatal("A 未成为当前会话")
	}

	if err := d.ArchiveSession(a.ID); err != nil {
		t.Fatalf("ArchiveSession: %v", err)
	}
	if !d.SessionArchived(a.ID) || d.SessionArchived(b.ID) {
		t.Fatal("归档标记不符")
	}
	if d.SessionID == a.ID {
		t.Fatal("归档当前会话后未让出当前会话")
	}
	if d.ActiveSession() == nil || d.ActiveSession().ID != SessionBotMain {
		t.Fatalf("当前会话回退 = %+v，want bot-main", d.ActiveSession())
	}
	if d.OpenSession(a.ID) || d.OpenHistoryEntry(archivedHistoryID(a.ID)) {
		t.Fatal("归档会话不能通过 OpenSession/OpenHistoryEntry 打开")
	}
	if d.Draft(a.ID) != "draft A" || d.Draft(b.ID) != "draft B" {
		t.Fatal("归档影响草稿隔离")
	}
	if got := len(d.ActiveSessionsOfProject(ContactBotID)); got != 5 {
		t.Fatalf("归档后活跃会话数 = %d，want 5", got)
	}
	archivedList := d.ArchivedSessionsOfProject(ContactBotID)
	if len(archivedList) != 1 || archivedList[0].ID != a.ID {
		t.Fatalf("归档列表不符：%+v", archivedList)
	}
	for _, s := range d.VisibleSessions() {
		if s.ID == a.ID {
			t.Fatal("归档会话仍出现在 VisibleSessions")
		}
	}
	for _, s := range d.Tabs() {
		if s.ID == a.ID {
			t.Fatal("归档会话仍出现在 Tabs")
		}
	}
	for _, s := range d.SubSessions(ContactBotID) {
		if s.ID == a.ID {
			t.Fatal("归档会话仍出现在 SubSessions")
		}
	}
	if got := d.HistoryView().Total; got != baseHistory+1 {
		t.Fatalf("归档后历史总数 = %d，want %d", got, baseHistory+1)
	}
	entryID := archivedHistoryID(a.ID)
	if len(d.History) == 0 || d.History[0].ID != entryID || d.History[0].SessionID != a.ID || d.History[0].ContactID != ContactBotID {
		t.Fatalf("归档联动历史未置顶或关联不符：%+v", d.History[0])
	}
	if d.History[0].Title != "新统筹" || !strings.Contains(d.History[0].Desc, "已归档") || d.History[0].Time != "刚刚" {
		t.Fatalf("归档历史内容不符：%+v", d.History[0])
	}
	if view := d.HistoryViewForProject(ContactBotID); view.Total != baseHistory+1 || view.Items[0].ID != entryID {
		t.Fatalf("HistoryViewForProject 当前范围 = %d/%+v", view.Total, view.Items[0])
	}
	if err := d.ArchiveSession(a.ID); err != nil {
		t.Fatalf("重复归档应幂等：%v", err)
	}
	if d.HistoryView().Total != baseHistory+1 {
		t.Fatal("重复归档生成重复历史")
	}

	if err := d.RenameSession(a.ID, "归档后改名"); err != nil {
		t.Fatalf("归档后改名失败：%v", err)
	}
	if d.History[0].Title != "归档后改名" || d.Draft(a.ID) != "draft A" {
		t.Fatalf("归档后改名未联动历史或影响草稿：%+v", d.History[0])
	}
	if err := d.RestoreSession(a.ID); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	if d.SessionArchived(a.ID) || d.Draft(a.ID) != "draft A" {
		t.Fatal("恢复后归档/草稿状态不符")
	}
	if d.HistoryView().Total != baseHistory {
		t.Fatalf("恢复未撤回自动历史：%d", d.HistoryView().Total)
	}
	for _, e := range d.History {
		if e.ID == entryID {
			t.Fatal("恢复后仍残留自动历史条目")
		}
	}
	if !d.OpenSession(a.ID) {
		t.Fatal("恢复后会话应可打开")
	}
	if err := d.RestoreSession(a.ID); err != nil {
		t.Fatalf("重复恢复应幂等：%v", err)
	}

	if err := d.ArchiveSession(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteSession(a.ID); err != nil {
		t.Fatalf("删除已归档未关联会话：%v", err)
	}
	if d.Session(a.ID) != nil || d.Draft(a.ID) != "" {
		t.Fatal("删除会话未清理记录/草稿")
	}
	if d.HistoryView().Total != baseHistory {
		t.Fatalf("删除归档会话未清理自动历史：%d", d.HistoryView().Total)
	}
	if err := d.DeleteSession(b.ID); err != nil {
		t.Fatalf("删除会话 B：%v", err)
	}
	if d.Draft(b.ID) != "" || d.Session(b.ID) != nil {
		t.Fatal("删除 B 未清理")
	}

	// 父子会话引用保护。
	parent := p129CreateSession(t, d, ContactBotID, RolePlanner, "父")
	child, err := d.CreateSessionWith(SessionSpec{ProjectID: ContactBotID, Role: RoleExecutor, Title: "子", ParentID: parent.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteSession(parent.ID); err == nil {
		t.Fatal("有子会话的父会话不可删除")
	}
	if err := d.ArchiveSession(parent.ID); err == nil {
		t.Fatal("有子会话的父会话不可归档")
	}
	if d.Session(parent.ID) == nil || d.Session(parent.ID).Archived {
		t.Fatal("保护失败修改了父会话")
	}
	if err := d.DeleteSession(child.ID); err != nil {
		t.Fatalf("删除子会话：%v", err)
	}
	if err := d.DeleteSession(parent.ID); err != nil {
		t.Fatalf("子会话删除后父会话可删除：%v", err)
	}

	// 任务关联保护。
	linked, err := d.CreateSessionWith(SessionSpec{ProjectID: ContactBotID, Role: RoleExecutor, Title: "任务会话", TaskID: "#12"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteSession(linked.ID); err == nil {
		t.Fatal("关联任务的会话不可删除")
	}
	if err := d.ArchiveSession(linked.ID); err == nil {
		t.Fatal("关联任务的会话不可归档")
	}
	if d.Session(linked.ID) == nil || d.Session(linked.ID).Archived {
		t.Fatal("任务关联保护失败")
	}

	// 被消息跳转块引用的会话也受保护。
	target := p129CreateSession(t, d, ContactBotID, RoleReviewer, "被引用")
	referrer := p129CreateSession(t, d, ContactBotID, RolePlanner, "引用者")
	d.AppendMessage(referrer.ID, &Message{Blocks: []Block{{Kind: BlockCoord, TargetSessionID: target.ID}}})
	if err := d.DeleteSession(target.ID); err == nil {
		t.Fatal("被消息引用的会话不可删除")
	}
	if err := d.ArchiveSession(target.ID); err == nil {
		t.Fatal("被消息引用的会话不可归档")
	}

	// 一期固定会话与仍被原界面引用的会话不可归档/删除。
	d2 := newDemo()
	for _, id := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		if err := d2.DeleteSession(id); err == nil {
			t.Fatalf("固定会话 %s 不应可删除", id)
		}
		if err := d2.ArchiveSession(id); err == nil {
			t.Fatalf("固定会话 %s 不应可归档", id)
		}
		if d2.Session(id) == nil {
			t.Fatalf("固定会话 %s 被删除", id)
		}
		if !d2.OpenSession(id) {
			t.Fatalf("一期界面仍使用的会话 %s 无法打开", id)
		}
		if id != SessionMioMain && id != SessionBotMain {
			if sess := d2.Session(id); sess.Archived {
				t.Fatalf("固定会话 %s 被归档", id)
			}
		}
	}
	if len(d2.Tabs()) != 5 || len(d2.SubSessions(ContactBotID)) != 3 {
		t.Fatalf("一期固定场景被破坏：tabs=%d subs=%d", len(d2.Tabs()), len(d2.SubSessions(ContactBotID)))
	}
	if got := d2.HistoryView().Total; got != 128 {
		t.Fatalf("一期历史场景被破坏：%d", got)
	}
}

func TestProjectHistoryViewAndUndo(t *testing.T) {
	d := newDemo()
	contact := p129CreateProject(t, d, "History Bot", "owner/hist")
	s := p129CreateSession(t, d, contact.ID, RolePlanner, "归档历史")
	if err := d.ArchiveSession(s.ID); err != nil {
		t.Fatal(err)
	}
	if got := d.HistoryForProject(contact.ID); len(got) != 1 || got[0].SessionID != s.ID {
		t.Fatalf("HistoryForProject = %+v", got)
	}
	view := d.HistoryViewForProject(contact.ID)
	if view.Total != 1 || view.Items[0].SessionID != s.ID || view.Undo == nil || view.Undo.Count != 3 {
		t.Fatalf("HistoryViewForProject 当前范围 = %+v", view)
	}
	d.SetHistoryQuery("归档历史")
	if view = d.HistoryViewForProject(contact.ID); view.Total != 1 || view.Items[0].ID != archivedHistoryID(s.ID) {
		t.Fatalf("HistoryViewForProject 搜索 = %+v", view)
	}
	d.SetHistoryQuery("")
	d.SetHistoryScope(HistoryScopeAll)
	if view = d.HistoryViewForProject(contact.ID); view.Total != 145 {
		t.Fatalf("HistoryViewForProject 全部范围 = %d，want 145", view.Total)
	}
	if got := d.HistoryView().Total; got != 145 {
		t.Fatalf("原 HistoryView 全部范围 = %d，want 145（含新项目归档条目）", got)
	}
	// 原 HistoryView 在当前 Bot 口径仍保持一期的 128 条。
	d.SetHistoryScope(HistoryScopeCurrentBot)
	if got := d.HistoryView().Total; got != 128 {
		t.Fatalf("原 HistoryView 当前 Bot = %d，want 128", got)
	}
	if view = d.HistoryViewForProject(contact.ID); view.Total != 1 {
		t.Fatalf("HistoryViewForProject 当前范围恢复 = %d，want 1", view.Total)
	}
}

func TestDeleteCounterJSONRoundtripNoReuse(t *testing.T) {
	d := newDemo()
	contact := p129CreateProject(t, d, "Persist Bot", "owner/persist")
	if contact.ID != "project-1" || d.NextProject != 2 || d.NextSession != 2 {
		t.Fatalf("创建后游标不符：id=%s next=%d/%d", contact.ID, d.NextProject, d.NextSession)
	}
	s1 := p129CreateSession(t, d, contact.ID, RoleExecutor, "删除后不复用")
	if s1.ID != "session-2" || d.NextSession != 3 {
		t.Fatalf("首个执行会话编号 = %s next=%d", s1.ID, d.NextSession)
	}
	d.SetDraft(s1.ID, "将被删除的草稿")
	if err := d.ArchiveSession(s1.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteSession(s1.ID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	// 直接使用 #130 的 json.Marshal/Unmarshal 方式保存与恢复导出字段。
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("json.Marshal(demo): %v", err)
	}
	var restored Demo
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("json.Unmarshal(demo): %v", err)
	}
	if restored.NextProject != 2 || restored.NextSession != 3 {
		t.Fatalf("编号游标未随导出字段持久化：%d/%d", restored.NextProject, restored.NextSession)
	}
	restored.NormalizeProjectState()
	if restored.NextProject != 2 || restored.NextSession != 3 {
		t.Fatalf("归一化改坏游标：%d/%d", restored.NextProject, restored.NextSession)
	}
	s2 := p129CreateSession(t, &restored, contact.ID, RoleExecutor, "新执行")
	if s2.ID == s1.ID || s2.ID != "session-3" {
		t.Fatalf("删除后编号被复用或跳号：got=%s deleted=%s", s2.ID, s1.ID)
	}
	if s2.Draft != "" {
		t.Fatalf("新会话继承了已删除会话草稿：%q", s2.Draft)
	}
	nextProject := p129CreateProject(t, &restored, "Second Bot", "owner/second")
	if nextProject.ID == contact.ID || nextProject.ID != "project-2" {
		t.Fatalf("项目编号未保持单调：%s", nextProject.ID)
	}

	// 也验证直接反序列化回已有 Demo（保留未导出观察者字段）后游标不回退。
	live := newDemo()
	if err := json.Unmarshal(data, live); err != nil {
		t.Fatal(err)
	}
	if live.NextProject != 2 || live.NextSession != 3 {
		t.Fatalf("已有 Demo 反序列化游标 = %d/%d", live.NextProject, live.NextSession)
	}
	live.NormalizeProjectState()
	s3 := p129CreateSession(t, live, contact.ID, RoleExecutor, "继续")
	if s3.ID != "session-3" {
		t.Fatalf("已有 Demo 反序列化后编号 = %s，want session-3", s3.ID)
	}
}

func TestJSONRoundTripAndLegacyCompatibility(t *testing.T) {
	d := newDemo()
	cfg := DefaultProjectConfig("Round Trip", "owner/rt")
	cfg.Dirs = []string{"owner/rt", "owner/rt2"}
	cfg.Worktree = false
	cfg.Permission = ProjectPermissionReadOnly
	cfg.RequireReview = false
	cfg.DefaultModel = "GPT-5"
	cfg.DefaultEffort = "max"
	cfg.Roles = map[string]RoleConfig{RoleListener: {Model: "Claude Haiku 4", Effort: "minimal"}}
	project, err := d.CreateProject(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.PauseProjectListener(project.ID); err != nil {
		t.Fatal(err)
	}
	active := p129CreateSession(t, d, project.ID, RolePlanner, "保留草稿")
	d.SetDraft(active.ID, "草稿保持")
	archived := p129CreateSession(t, d, project.ID, RoleReviewer, "归档保留")
	d.SetDraft(archived.ID, "归档草稿")
	if err := d.ArchiveSession(archived.ID); err != nil {
		t.Fatal(err)
	}
	archProject := p129CreateProject(t, d, "Archived Bot", "owner/arch")
	archMain := d.PrimarySession(archProject.ID)
	d.SetDraft(archMain.ID, "归档项目草稿")
	if err := d.ArchiveProject(archProject.ID); err != nil {
		t.Fatal(err)
	}
	before := struct {
		nextProject, nextSession int
		historyLen               int
	}{d.NextProject, d.NextSession, len(d.History)}

	data, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var restored Demo
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	restored.NormalizeProjectState()
	got := restored.ProjectProfile(project.ID)
	if got == nil {
		t.Fatal("恢复后缺少项目资料")
	}
	if got.Dir != "owner/rt" || len(got.Dirs) != 2 || got.Dirs[1] != "owner/rt2" || got.Permission != ProjectPermissionReadOnly || got.Worktree || got.RequireReview {
		t.Fatalf("恢复后项目资料不符：%+v", got)
	}
	if got.DefaultModel != "GPT-5" || got.DefaultEffort != "max" || !got.ListenerPaused || got.Archived {
		t.Fatalf("恢复后项目默认/监听状态不符：%+v", got)
	}
	if got.Roles[RoleListener].Effort != "minimal" {
		t.Fatalf("恢复后角色配置不符：%+v", got.Roles)
	}
	if !restored.ProjectListenerPaused(project.ID) || restored.ProjectListenerActive(project.ID) {
		t.Fatal("恢复后监听暂停状态不符")
	}
	if !restored.ProjectArchived(archProject.ID) {
		t.Fatal("恢复后归档项目状态不符")
	}
	if restored.ProjectArchived(project.ID) {
		t.Fatal("活跃项目被误标归档")
	}
	if restored.Draft(active.ID) != "草稿保持" || restored.Draft(archived.ID) != "归档草稿" || restored.Draft(archMain.ID) != "归档项目草稿" {
		t.Fatal("恢复后草稿丢失或串扰")
	}
	if !restored.SessionArchived(archived.ID) || restored.SessionArchived(active.ID) {
		t.Fatal("恢复后会话归档状态不符")
	}
	if restored.Session(archived.ID).Role != RoleReviewer || restored.Session(archived.ID).ContactID != project.ID {
		t.Fatalf("恢复后会话身份不符：%+v", restored.Session(archived.ID))
	}
	if restored.OpenSession(archived.ID) || restored.OpenHistoryEntry(archivedHistoryID(archived.ID)) {
		t.Fatal("恢复后归档会话仍能被打开")
	}
	if restored.OpenSession(archMain.ID) {
		t.Fatal("恢复后归档项目会话仍能被打开")
	}
	if !restored.OpenSession(active.ID) {
		t.Fatal("恢复后活跃会话应可打开")
	}
	if restored.NextProject != before.nextProject || restored.NextSession != before.nextSession || len(restored.History) != before.historyLen {
		t.Fatalf("恢复后游标/历史不符：%d/%d len=%d want %d/%d/%d", restored.NextProject, restored.NextSession, len(restored.History), before.nextProject, before.nextSession, before.historyLen)
	}
	if len(restored.ArchivedProjectBots()) != 1 || len(restored.ProjectBots()) != 2 {
		t.Fatalf("恢复后项目列表不符：active=%d archived=%d", len(restored.ProjectBots()), len(restored.ArchivedProjectBots()))
	}

	// 旧版导出数据：缺少 Profile、角色、归档/父会话与编号游标时仍可归一化并保留五个会话。
	legacy := &Demo{
		Nav:          NavChat,
		SessionID:    SessionMioMain,
		BoardFilter:  FilterAll,
		BoardPage:    1,
		HistoryScope: HistoryScopeCurrentBot,
		HistoryPage:  1,
		Contacts: []*Contact{
			{ID: ContactMioID, Name: "Mio", Kind: ContactKindMio, Avatar: "mio"},
			{ID: ContactBotID, Name: "RoamBlocks 工程 Bot", Kind: ContactKindBot, Avatar: "eng"},
		},
		Sessions: []*Session{
			newMioMainSession(), newBotMainSession(), newCoordSession(), newDevSession(), newReviewSession(),
		},
		Tasks: newTasks(), Approvals: newApprovals(), Update: newUpdateState(), History: newHistory(),
	}
	legacy.Session(SessionCoord).Draft = "旧草稿"
	legacyData, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	var oldRestored Demo
	if err := json.Unmarshal(legacyData, &oldRestored); err != nil {
		t.Fatalf("旧数据反序列化：%v", err)
	}
	oldRestored.NormalizeProjectState()
	if len(oldRestored.Contacts) != 2 || len(oldRestored.VisibleSessions()) != 5 {
		t.Fatalf("旧数据恢复后联系人/会话数不符：%d/%d", len(oldRestored.Contacts), len(oldRestored.VisibleSessions()))
	}
	oldProfile := oldRestored.ProjectProfile(ContactBotID)
	if oldProfile == nil || oldProfile.Dir != ProjectDefaultDir || len(oldProfile.Dirs) != 1 || oldProfile.Dirs[0] != ProjectDefaultDir || len(oldProfile.Roles) != 4 {
		t.Fatalf("旧数据未补齐项目资料：%+v", oldProfile)
	}
	if !oldProfile.Worktree || oldProfile.Permission != ProjectPermissionWrite || !oldProfile.RequireReview {
		t.Fatalf("旧数据默认权限不符：%+v", oldProfile)
	}
	if oldRestored.Draft(SessionCoord) != "旧草稿" {
		t.Fatal("旧数据草稿丢失")
	}
	if oldRestored.SessionRole(SessionDev) != RoleExecutor || oldRestored.Session(SessionDev).ParentID != SessionCoord {
		t.Fatalf("旧数据会话角色/父会话未补齐：role=%q parent=%q", oldRestored.SessionRole(SessionDev), oldRestored.Session(SessionDev).ParentID)
	}
	if oldRestored.NextProject != 1 || oldRestored.NextSession != 1 {
		t.Fatalf("旧数据游标 = %d/%d", oldRestored.NextProject, oldRestored.NextSession)
	}
	newProject := p129CreateProject(t, &oldRestored, "After Legacy", "owner/legacy")
	if newProject.ID != "project-1" {
		t.Fatalf("旧数据后新项目编号 = %s", newProject.ID)
	}
	newSession := p129CreateSession(t, &oldRestored, newProject.ID, RoleExecutor, "旧数据后会话")
	if !strings.HasPrefix(newSession.ID, "session-") || newSession.ID == SessionMioMain {
		t.Fatalf("旧数据后新会话编号异常：%s", newSession.ID)
	}
	if oldRestored.Draft(SessionCoord) != "旧草稿" || len(oldRestored.HistoryView().Items) == 0 {
		t.Fatal("旧数据后续操作破坏原场景")
	}
}

func TestProjectModelArchiveVisibilityInExistingGetters(t *testing.T) {
	d := newDemo()
	// 一期默认行为不变。
	if len(d.Tabs()) != 5 || d.ActiveSession().ID != SessionMioMain {
		t.Fatal("一期默认可见性异常")
	}
	// 新项目归档后，其主会话从 Tabs/可见会话隐藏，恢复后回来。
	c := p129CreateProject(t, d, "隐藏 Bot", "owner/hidden")
	main := d.PrimarySession(c.ID)
	d.SetDraft(main.ID, "保留")
	if !d.OpenSession(main.ID) {
		t.Fatal("打开新项目主会话失败")
	}
	if err := d.ArchiveProject(c.ID); err != nil {
		t.Fatal(err)
	}
	if d.ActiveSession() == nil || d.ActiveSession().ContactID == c.ID {
		t.Fatalf("归档项目的当前会话未让出：%+v", d.ActiveSession())
	}
	for _, s := range d.Tabs() {
		if s.ContactID == c.ID {
			t.Fatal("归档项目会话仍出现在 Tabs")
		}
	}
	if d.OpenSession(main.ID) || d.OpenContact(c.ID) {
		t.Fatal("归档项目会话不可打开")
	}
	if d.Draft(main.ID) != "保留" {
		t.Fatal("归档项目草稿丢失")
	}
	if err := d.RestoreProject(c.ID); err != nil {
		t.Fatal(err)
	}
	if !d.OpenSession(main.ID) {
		t.Fatal("恢复项目后会话应可打开")
	}
}
