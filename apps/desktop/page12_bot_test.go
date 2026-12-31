package main

// #133 · 新建项目 Bot、侧栏多 Bot 管理、同页动态会话切换、角色会话与恢复。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func botTT(t *testing.T, a *App, w, h int) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.View, float32(w), float32(h),
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 20, 0, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	return tt
}

func botProjectID(d *Demo, name string) string {
	for _, c := range d.AllProjectBots() {
		if c != nil && c.Name == name {
			return c.ID
		}
	}
	return ""
}

func botClickRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v %q; texts %q", role, name, tt.Texts())
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
}

func botHasRole(tt *ui.Tester, role ui.AccessRole, name string) bool {
	_, ok := tt.AccessByRole(role, name)
	return ok
}

func botSelectModel(t *testing.T, tt *ui.Tester, model, effortLabel string) {
	t.Helper()
	if err := tt.Click("默认模型"); err != nil {
		t.Fatalf("open model select: %v", err)
	}
	if err := tt.Click(model); err != nil {
		t.Fatalf("pick model %q: %v", model, err)
	}
	if err := tt.Click("默认推理档位"); err != nil {
		t.Fatalf("open effort select: %v", err)
	}
	if err := tt.Click(effortLabel); err != nil {
		t.Fatalf("pick effort %q: %v", effortLabel, err)
	}
}

// TestBotCreateChatSwitchAndEdit plays the real new-Bot path at 1440×900:
// create form -> multi directories/avatar/permission/listening/model ->
// immediate independent main chat -> send and type drafts -> switch back to
// the old Bot without mixing -> edit through right-click settings.
func TestBotCreateChatSwitchAndEdit(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := botTT(t, a, 1440, 900)
	d := a.Demo()

	// Old Bot: set a draft and remember a right-pane tool before creating.
	if err := tt.Click("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("old bot main: page=%d session=%q", a.Page(), d.SessionID)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("旧 Bot 草稿")
	if err := tt.Click("终端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	oldMsgsBefore := len(d.Session(SessionBotMain).Messages)
	oldContact := d.Contact(ContactBotID)
	oldName, oldAvatar := oldContact.Name, oldContact.Avatar
	oldProfile := *d.ProjectProfile(ContactBotID)

	// Sidebar entry opens the separate create form.
	if err := tt.Click("新建项目 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 12 {
		t.Fatalf("new bot should open page 12, got %d", a.Page())
	}
	if !tt.HasExactText("新建项目 Bot · Bot 设置") {
		t.Errorf("create form title missing: %q", tt.Texts())
	}
	if tt.HasExactText("保存配置") {
		t.Error("create form should not show the edit save label")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "新建统筹会话"); ok {
		t.Error("create form should not show session role actions")
	}

	if err := tt.Click("米色 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("青杉工程组")
	if err := tt.Click("选择目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("owner/mio-docs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("添加目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("owner/RoamBlocks-web"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("仅只读"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("独立 Git 工作树"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("项目监听"); err != nil {
		t.Fatal(err)
	}
	botSelectModel(t, tt, "GPT-5", "低")

	// Tester.Click finds the first matching label; use the header 创建 Bot.
	if err := tt.Click("创建 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	newID := botProjectID(d, "青杉工程组")
	if newID == "" {
		t.Fatalf("new project missing: contacts %+v", d.Contacts)
	}
	newContact := d.Contact(newID)
	profile := d.ProjectProfile(newID)
	if profile == nil {
		t.Fatalf("new project profile missing")
	}
	if newContact.Avatar != p12AvatarBot3 {
		t.Errorf("avatar = %q, want %q", newContact.Avatar, p12AvatarBot3)
	}
	wantDirs := []string{"owner/mio-docs", "owner/RoamBlocks-web"}
	if !dirListEqual(profile.Dirs, wantDirs) {
		t.Errorf("dirs = %v, want %v", profile.Dirs, wantDirs)
	}
	if profile.Dir != wantDirs[0] {
		t.Errorf("primary dir = %q", profile.Dir)
	}
	if profile.Permission != ProjectPermissionReadOnly || profile.Worktree || !profile.RequireReview {
		t.Errorf("profile flags = %+v", profile)
	}
	if !profile.ListenerPaused {
		t.Error("listener should start paused")
	}
	if profile.DefaultModel != "GPT-5" || profile.DefaultEffort != "low" {
		t.Errorf("default model/effort = %q/%q", profile.DefaultModel, profile.DefaultEffort)
	}
	main := d.PrimarySession(newID)
	if main == nil || main.Role != RoleMain {
		t.Fatalf("new main session missing: %+v", main)
	}
	if main.Model != "GPT-5" || main.Effort != "低" {
		t.Errorf("new main session model/effort = %q/%q", main.Model, main.Effort)
	}
	if cfg, _ := d.ResolveSessionModel(main.ID); cfg.Model != "GPT-5" || cfg.Effort != "low" {
		t.Errorf("resolved session model = %+v", cfg)
	}
	if plannerCfg, _ := d.ProjectRole(newID, RolePlanner); plannerCfg.Model != "GPT-5" || plannerCfg.Effort != "low" {
		t.Errorf("planner role = %+v, want explicit chosen model", plannerCfg)
	}

	// Save opens the independent main chat immediately.
	if a.Page() != 5 {
		t.Fatalf("after create page = %d, want 5", a.Page())
	}
	if d.SessionID != main.ID || a.CurrentSessionID() != main.ID {
		t.Errorf("active session = %q / %q, want %q", d.SessionID, a.CurrentSessionID(), main.ID)
	}
	if !tt.HasText("青杉工程组") || !tt.HasText("日常主聊") || !tt.HasText("仅本地模拟") {
		t.Errorf("dynamic chat identity missing: %q", tt.Texts())
	}
	if !tt.HasText("模型：GPT-5") || !tt.HasText("推理档位：低") {
		t.Errorf("composer should follow new Bot model: %q", tt.Texts())
	}
	if got := p12CountText(tt, "青杉工程组"); got == 0 {
		t.Error("new Bot not visible after creation")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("old Bot row disappeared after creation")
	}

	// Send a message: the streaming reply must carry the new Bot's name and
	// stay inside its own session.
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("青杉第一条消息")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(main.Messages) != 2 {
		t.Fatalf("new session messages = %d, want 2", len(main.Messages))
	}
	if main.Messages[0].Origin != OriginUser || composerMessageText(main.Messages[0]) != "青杉第一条消息" {
		t.Errorf("new user message = %+v", main.Messages[0])
	}
	reply := main.Messages[1]
	if reply.Origin != OriginMock || reply.Author != "青杉工程组" {
		t.Errorf("streaming reply author = %q origin=%q", reply.Author, reply.Origin)
	}
	if !tt.HasText("青杉第一条消息") {
		t.Errorf("sent message missing: %q", tt.Texts())
	}
	if len(d.Session(SessionBotMain).Messages) != oldMsgsBefore {
		t.Error("new Bot message leaked into the old Bot session")
	}
	// Draft isolation: leave a draft in the new Bot chat.
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("青杉草稿")
	if d.Draft(main.ID) != "青杉草稿" {
		t.Errorf("new draft = %q", d.Draft(main.ID))
	}
	if d.Draft(SessionBotMain) != "旧 Bot 草稿" {
		t.Errorf("old draft changed = %q", d.Draft(SessionBotMain))
	}

	// Switch back to the old Bot in the same page 5 shell: its draft, tool and
	// messages are intact and the new Bot's turn is not shown.
	if err := tt.Click("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 5 || d.SessionID != SessionBotMain {
		t.Fatalf("switch back: page=%d session=%q", a.Page(), d.SessionID)
	}
	if !tt.HasText("旧 Bot 草稿") || tt.HasText("青杉第一条消息") {
		t.Errorf("old chat after switch: %q", tt.Texts())
	}
	if got := d.Session(SessionBotMain).PaneTab; got != PaneTerminal {
		t.Errorf("old Bot tool = %q, want terminal", got)
	}
	if info, ok := tt.AccessByRole(ui.RoleTab, "RoamBlocks 工程 Bot"); !ok || !info.Selected {
		t.Errorf("old Bot tab not selected: %+v ok=%v", info, ok)
	}
	// History follows the active identity.
	if got := d.HistoryView().Total; got != 128 {
		t.Errorf("old Bot history total = %d, want 128", got)
	}

	// Switch to the new Bot: draft, message and model are still its own.
	if err := tt.Click("青杉工程组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.SessionID != main.ID || !tt.HasText("青杉草稿") || !tt.HasText("青杉第一条消息") {
		t.Errorf("new chat after back: session=%q texts=%q", d.SessionID, tt.Texts())
	}
	// #139: the new Bot main conversation is a user-created session, so it is
	// searchable in its own project's history (and never mixed into old Bot).
	if hv := d.HistoryView(); hv.Total != 1 || len(hv.Items) != 1 || hv.Items[0].SessionID != main.ID {
		t.Errorf("new Bot history = %+v, want its main session entry", hv)
	}
	if info, ok := tt.AccessByRole(ui.RoleTab, "青杉工程组"); !ok || !info.Selected {
		t.Errorf("new Bot tab not selected: %+v ok=%v", info, ok)
	}

	// Right-click the new Bot -> Bot 设置 edits it separately.
	if err := tt.RightClick("青杉工程组"); err != nil {
		t.Fatal(err)
	}
	p12Access(t, tt, ui.RoleMenu, "Bot 右键菜单")
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 12 {
		t.Fatalf("Bot 设置 page = %d", a.Page())
	}
	if !tt.HasExactText("青杉工程组 · Bot 设置") {
		t.Errorf("edit title missing: %q", tt.Texts())
	}
	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称").Value; got != "青杉工程组" {
		t.Errorf("edit name = %q", got)
	}
	if got := p12Access(t, tt, ui.RoleTextField, "示例项目目录").Value; got != "owner/mio-docs" {
		t.Errorf("edit primary dir = %q", got)
	}
	if !tt.HasExactText("owner/RoamBlocks-web") {
		t.Errorf("extra dir missing in edit: %q", tt.Texts())
	}
	if !p12Access(t, tt, ui.RoleButton, "仅只读").Checked {
		t.Error("edit permission not loaded")
	}
	if p12Access(t, tt, ui.RoleSwitch, "项目监听").Checked {
		t.Error("edit listener switch should be off (paused)")
	}
	// Editing the default model updates this project's direct chat too while
	// the session-level explicit override stays untouched.
	if err := tt.Click("仅只读"); err != nil { // back to write so we can also verify
		t.Fatal(err)
	}
	botSelectModel(t, tt, "Claude Sonnet 4", "中")
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 12 {
		t.Fatalf("edit save should stay on page 12, got %d", a.Page())
	}
	if !tt.HasExactText("已保存到本地示例：侧栏与标签已同步。") {
		t.Errorf("save notice missing: %q", tt.Texts())
	}
	profile = d.ProjectProfile(newID)
	if profile.DefaultModel != "Claude Sonnet 4" || profile.DefaultEffort != "medium" {
		t.Errorf("edited default = %q/%q", profile.DefaultModel, profile.DefaultEffort)
	}
	if cfg, _ := d.ResolveSessionModel(main.ID); cfg.Model != "Claude Sonnet 4" || cfg.Effort != "medium" {
		t.Errorf("edited main session resolution = %+v, want Sonnet/medium", cfg)
	}
	// Explicit session override survives project role changes.
	if err := d.SetSessionModelField(main.ID, true, "GPT-5"); err != nil {
		t.Fatal(err)
	}
	botSelectModel(t, tt, "Claude Haiku 4", "高")
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cfg, src := d.ResolveSessionModel(main.ID); cfg.Model != "GPT-5" || src != ModelSourceSession {
		t.Errorf("session override lost: %+v source=%q", cfg, src)
	}
	// Old Bot profile and sessions were not touched by editing the new Bot.
	if got := d.Contact(ContactBotID).Name; got != oldName {
		t.Errorf("old name changed: %q", got)
	}
	if got := d.Contact(ContactBotID).Avatar; got != oldAvatar {
		t.Errorf("old avatar changed: %q", got)
	}
	if oldProfile.DefaultModel != d.ProjectProfile(ContactBotID).DefaultModel {
		t.Errorf("old project default changed: %q -> %q", oldProfile.DefaultModel, d.ProjectProfile(ContactBotID).DefaultModel)
	}
	if len(d.Session(SessionBotMain).Messages) != oldMsgsBefore || d.Draft(SessionBotMain) != "旧 Bot 草稿" {
		t.Error("old Bot session/pane/draft changed by new Bot edit")
	}
	// Back to new main chat shows the now-effective model (unless overridden
	// above): the override we set is explicit GPT-5, so composer shows GPT-5.
	if err := tt.Click("青杉工程组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("模型：GPT-5") {
		t.Errorf("new chat should keep explicit session override GPT-5: %q", tt.Texts())
	}
}

// TestBotRolesManagementExpandRemoveRestore covers multi-Bot expand/collapse,
// creating coordinator/executor/reviewer sessions for a new Bot, per-session
// drafts and pages, pause/resume and local remove/restore.
func TestBotRolesManagementExpandRemoveRestore(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := botTT(t, a, 1440, 900)
	d := a.Demo()

	// Create a second Bot through the shared Demo API (the UI path is covered
	// above) so this test focuses on management and role reachability.
	cfg := DefaultProjectConfig("松风工程组", "owner/songfeng")
	if _, err := d.CreateProject(cfg); err != nil {
		t.Fatal(err)
	}
	a.DemoChanged()
	tt.Frame()
	newID := botProjectID(d, "松风工程组")
	if newID == "" {
		t.Fatal("new Bot missing")
	}
	if err := tt.Click("松风工程组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 5 || a.CurrentSessionID() == "" || d.SessionID == SessionBotMain {
		t.Fatalf("new Bot main not active: page=%d session=%q", a.Page(), d.SessionID)
	}
	// Expand/collapse via the real chevron control.
	if err := tt.Focus("收起 松风工程组"); err != nil {
		t.Fatalf("expand toggle should be keyboard reachable: %v; texts %q", err, tt.Texts())
	}
	if err := tt.Click("收起 松风工程组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("展开 松风工程组"); err != nil {
		t.Fatalf("expand toggle: %v", err)
	}
	tt.Frame()
	a.GoTo(12)
	tt.Frame()
	p12OpenEdit(a, newID)
	tt.Frame()
	if !tt.HasExactText("松风工程组 · Bot 设置") {
		t.Fatalf("edit form did not switch to 松风工程组: %q", tt.Texts())
	}
	if err := tt.Click("新建统筹会话"); err != nil {
		t.Fatalf("create planner: %v", err)
	}
	tt.Frame()
	if a.Page() != 2 {
		t.Fatalf("planner should open page 2, got %d", a.Page())
	}
	plannerID := a.CurrentSessionID()
	if plannerID == "" || plannerID == SessionCoord {
		t.Fatalf("planner session = %q", plannerID)
	}
	if !tt.HasText("松风工程组") || !tt.HasText("统筹") || !tt.HasText("仅本地模拟") {
		t.Errorf("dynamic planner view missing identity: %q", tt.Texts())
	}
	if hv := d.HistoryView(); hv.Total != 2 {
		t.Errorf("new Bot history should hold its own 2 sessions: %+v texts=%q", hv, tt.Texts())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("统筹草稿")
	if d.Draft(plannerID) != "统筹草稿" {
		t.Errorf("planner draft = %q", d.Draft(plannerID))
	}

	// Back to settings for this Bot via right-click -> Bot 设置.
	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建执行会话"); err != nil {
		t.Fatalf("create executor: %v", err)
	}
	tt.Frame()
	if a.Page() != 10 {
		t.Fatalf("executor should open page 10, got %d", a.Page())
	}
	execID := a.CurrentSessionID()
	if execID == "" || execID == SessionDev {
		t.Fatalf("executor session = %q", execID)
	}
	if !tt.HasText("松风工程组") || !tt.HasText("开发") || !tt.HasText("仅本地模拟") {
		t.Errorf("dynamic executor view missing identity: %q", tt.Texts())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("执行草稿")
	if d.Draft(execID) != "执行草稿" {
		t.Errorf("executor draft = %q", d.Draft(execID))
	}

	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建独立审查"); err != nil {
		t.Fatalf("create reviewer: %v", err)
	}
	tt.Frame()
	if a.Page() != 3 {
		t.Fatalf("reviewer should open page 3, got %d", a.Page())
	}
	reviewID := a.CurrentSessionID()
	if reviewID == "" || reviewID == SessionReview {
		t.Fatalf("reviewer session = %q", reviewID)
	}
	if !tt.HasText("松风工程组") || !tt.HasText("独立审查") || !tt.HasText("仅本地模拟") {
		t.Errorf("dynamic reviewer view missing identity: %q", tt.Texts())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("审查草稿")
	if d.Draft(reviewID) != "审查草稿" {
		t.Errorf("reviewer draft = %q", d.Draft(reviewID))
	}

	// Each role has its own tab and sidebar tree row; switching restores the
	// draft without crossing into other sessions or the built-in Bot.
	plannerTitle := d.Session(plannerID).Title
	execTitle := d.Session(execID).Title
	reviewTitle := d.Session(reviewID).Title
	for _, title := range []string{plannerTitle, execTitle, reviewTitle} {
		if _, ok := tt.AccessByRole(ui.RoleTab, title); !ok {
			t.Errorf("missing role tab %q: %q", title, tt.Texts())
		}
	}
	botClickRole(t, tt, ui.RoleButton, execTitle)
	if a.CurrentSessionID() != execID || !tt.HasText("执行草稿") || tt.HasText("审查草稿") {
		t.Errorf("executor switch drafts: session=%q texts=%q", a.CurrentSessionID(), tt.Texts())
	}
	botClickRole(t, tt, ui.RoleButton, reviewTitle)
	if a.CurrentSessionID() != reviewID || !tt.HasText("审查草稿") {
		t.Errorf("reviewer switch drafts: session=%q", a.CurrentSessionID())
	}
	if d.Draft(SessionCoord) != "" || d.Draft(SessionDev) != "" || d.Draft(SessionReview) != "" {
		t.Error("new Bot drafts leaked into built-in sessions")
	}

	// Expand/collapse hides and restores the tree rows.
	if !botHasRole(tt, ui.RoleButton, execTitle) {
		t.Error("expanded tree missing executor row")
	}
	if err := tt.Click("收起 松风工程组"); err != nil {
		t.Fatalf("collapse: %v", err)
	}
	tt.Frame()
	if botHasRole(tt, ui.RoleButton, execTitle) {
		t.Error("collapsed tree still shows executor row")
	}
	if err := tt.Click("展开 松风工程组"); err != nil {
		t.Fatalf("expand: %v", err)
	}
	tt.Frame()
	if !botHasRole(tt, ui.RoleButton, execTitle) {
		t.Error("expanded tree missing executor row after expand")
	}

	// Right-click menu: pause and resume the listener for the new Bot only.
	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("暂停监听"); err != nil {
		t.Fatal(err)
	}
	if !d.ProjectListenerPaused(newID) || d.ProjectListenerPaused(ContactBotID) {
		t.Errorf("pause state new=%v old=%v", d.ProjectListenerPaused(newID), d.ProjectListenerPaused(ContactBotID))
	}
	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "恢复监听"); !ok {
		t.Error("paused Bot menu should offer 恢复监听")
	}
	if err := tt.Click("恢复监听"); err != nil {
		t.Fatal(err)
	}
	if d.ProjectListenerPaused(newID) {
		t.Error("resume did not clear pause")
	}

	// Menu "新建统筹会话" for the new Bot opens its existing planner.
	tt.ClickAt(ui.Point{X: 700, Y: 300})
	tt.Frame()
	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("新建统筹会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Page() != 2 || a.CurrentSessionID() != plannerID {
		t.Errorf("menu planner open: page=%d session=%q want %q", a.Page(), a.CurrentSessionID(), plannerID)
	}
	if !tt.HasText("统筹草稿") {
		t.Errorf("planner draft not restored: %q", tt.Texts())
	}

	// Remove the new Bot: hidden from sidebar/tabs, archived data kept; old
	// Bot unaffected; restore from the sidebar row brings everything back.
	if err := tt.RightClick("松风工程组"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("移除此 Bot"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.ProjectArchived(newID) {
		t.Fatal("new Bot should be archived locally")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "松风工程组"); ok {
		t.Error("archived Bot row still visible")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "松风工程组"); ok {
		t.Error("archived Bot tab still visible")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, plannerTitle); ok {
		t.Error("archived Bot role tab still visible")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("old Bot should remain visible after removing new Bot")
	}
	if err := tt.Click("恢复 松风工程组"); err != nil {
		t.Fatalf("restore row: %v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if d.ProjectArchived(newID) {
		t.Error("restore did not clear archive")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "松风工程组"); !ok {
		t.Error("restored Bot row missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复 松风工程组"); ok {
		t.Error("restore row should disappear after restore")
	}
	if got := d.Draft(plannerID); got != "统筹草稿" {
		t.Errorf("planner draft lost after restore: %q", got)
	}
	if got := d.Draft(execID); got != "执行草稿" {
		t.Errorf("executor draft lost after restore: %q", got)
	}
	if got := d.Draft(reviewID); got != "审查草稿" {
		t.Errorf("reviewer draft lost after restore: %q", got)
	}
}

// TestBotDynamicBackScreenshotAndPersistence covers Back/Ctrl+K with a dynamic
// session, browser screenshot routing, and MIO_DEMO_PATH-style store restore.
func TestBotDynamicBackScreenshotAndPersistence(t *testing.T) {
	path := t.TempDir() + "/bot-dynamic.json"
	a, st := wsTestAttach(t, path)
	a.startAt(1)
	tt := botTT(t, a, 1440, 900)
	d := a.Demo()

	if _, err := d.CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan")); err != nil {
		t.Fatal(err)
	}
	newID := botProjectID(d, "云杉工程组")
	if !a.OpenProjectMain(newID) {
		t.Fatal("OpenProjectMain failed")
	}
	tt.Frame()
	main := d.PrimarySession(newID)
	if main == nil || a.Page() != 5 || a.CurrentSessionID() != main.ID {
		t.Fatalf("dynamic main route: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("云杉草稿")
	if err := tt.Click("浏览器"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("截屏发给对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	oldBotMsgs := len(d.Session(SessionBotMain).Messages)
	if len(main.Messages) < 2 || !strings.Contains(p05MessageText(main.Messages[0]), "[本地模拟截屏]") {
		t.Errorf("screenshot target = %+v", main.Messages)
	}
	if got := main.Messages[1].Author; got != "云杉工程组" {
		t.Errorf("screenshot mock author = %q", got)
	}
	if len(d.Session(SessionBotMain).Messages) != oldBotMsgs {
		t.Errorf("old bot-main messages changed: %d -> %d", oldBotMsgs, len(d.Session(SessionBotMain).Messages))
	}
	if got := d.Draft(main.ID); got != "云杉草稿" {
		t.Errorf("screenshot changed draft: %q", got)
	}

	// Ctrl+K opens in place over the same dynamic session; Esc preserves the
	// page, session, tab, tool and draft.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != 5 || a.CurrentSessionID() != main.ID {
		t.Fatalf("Ctrl+K changed context: page=%d active=%q", a.Page(), a.CurrentSessionID())
	}
	if !tt.Focused(jnyPaletteSearch) {
		t.Error("Ctrl+K did not focus the in-place command search")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.Page() != 5 || d.SessionID != main.ID || a.CurrentSessionID() != main.ID {
		t.Errorf("after Ctrl+K/Esc: page=%d session=%q active=%q", a.Page(), d.SessionID, a.CurrentSessionID())
	}
	if got := d.Draft(main.ID); got != "云杉草稿" {
		t.Errorf("after Back draft = %q", got)
	}
	if info, ok := tt.AccessByRole(ui.RoleTab, "云杉工程组"); !ok || !info.Selected {
		t.Errorf("dynamic tab not restored/selected: %+v ok=%v", info, ok)
	}
	if got := d.Session(main.ID).PaneTab; got != PaneBrowser {
		t.Errorf("remembered tool = %q, want browser", got)
	}

	// Send the existing local draft as a full turn, then leave a fresh draft
	// and flush the store for restore in a fresh App.
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	tt.Frame()
	if main.Messages[len(main.Messages)-1].Author != "云杉工程组" {
		t.Errorf("reply author = %q", main.Messages[len(main.Messages)-1].Author)
	}
	if got := d.Draft(main.ID); got != "" {
		t.Errorf("draft after send = %q", got)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("云杉恢复草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}

	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" {
		t.Fatalf("restore error: %s", st2.Status().LastError)
	}
	openRestoredWorkspacePage(a2)
	d2 := a2.Demo()
	if a2.Page() != 5 {
		t.Fatalf("restored page = %d, want 5", a2.Page())
	}
	if d2.SessionID != main.ID || a2.CurrentSessionID() != main.ID {
		t.Errorf("restored session = %q / %q, want %q", d2.SessionID, a2.CurrentSessionID(), main.ID)
	}
	if got := d2.Draft(main.ID); got != "云杉恢复草稿" {
		t.Errorf("restored draft = %q", got)
	}
	tt2 := botTT(t, a2, 1440, 900)
	if !tt2.HasText("云杉工程组") || !tt2.HasText("云杉恢复草稿") || !tt2.HasText("云杉草稿") {
		t.Errorf("restored dynamic view missing data: %q", tt2.Texts())
	}
	if _, ok := tt2.AccessByRole(ui.RoleButton, "云杉工程组"); !ok {
		t.Error("restored sidebar missing new Bot")
	}
	if _, ok := tt2.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("restored sidebar missing old Bot")
	}
	if got := d2.ProjectDirs(newID); !dirListEqual(got, []string{"owner/yunshan"}) {
		t.Errorf("restored dirs = %v", got)
	}
}

// TestBotCreateValidationNarrow checks the 390×480 narrow layout: an empty
// name error and the edit success notice appear inside the visible header
// instead of below the scroll fold.
func TestBotCreateValidationNarrow(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := botTT(t, a, 390, 480)

	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建项目 Bot"); err != nil {
		t.Fatalf("drawer new Bot: %v", err)
	}
	tt.Frame()
	if a.Page() != 12 {
		t.Fatalf("page = %d", a.Page())
	}
	if err := tt.Click("创建 Bot"); err != nil {
		t.Fatalf("top create button: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("Bot 名称不能为空，未保存。") {
		t.Errorf("empty name error missing: %q", tt.Texts())
	}
	r, ok := tt.Find("Bot 名称不能为空，未保存。")
	if !ok {
		t.Fatal("error text not found")
	}
	if r.Y < 0 || r.Y+r.H > 480 {
		t.Errorf("error text outside 390×480 viewport: %+v", r)
	}
	if a.Page() != 12 {
		t.Errorf("failed create left page 12: %d", a.Page())
	}

	// Edit save success on the narrow layout must also be visible in the
	// header. Open the Bot context menu from the drawer.
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("narrow top save: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("已保存到本地示例：侧栏与标签已同步。") {
		t.Errorf("save notice missing: %q", tt.Texts())
	}
	r, ok = tt.Find("已保存到本地示例：侧栏与标签已同步。")
	if !ok {
		t.Fatal("save notice not found")
	}
	if r.Y < 0 || r.Y+r.H > 480 {
		t.Errorf("save notice outside 390×480 viewport: %+v", r)
	}
}

// TestP133Showcase renders a native 1440×900 frame of the new Bot main chat
// with multiple Bots in the sidebar (synthetic demo data only). Setting
// MIO_CAPTURE_133 writes docs/images/desktop/issue-133.png.
func TestP133Showcase(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := botTT(t, a, 1440, 900)
	d := a.Demo()
	cfg := DefaultProjectConfig("青杉工程组", "owner/mio-docs")
	cfg.Avatar = p12AvatarBot3
	cfg.Dirs = []string{"owner/mio-docs", "owner/RoamBlocks-web"}
	cfg.Permission = ProjectPermissionReadOnly
	cfg.Worktree = false
	cfg.DefaultModel = "GPT-5"
	cfg.DefaultEffort = "low"
	contact, err := d.CreateProject(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = d.SetProjectRole(contact.ID, RoleMain, "GPT-5", "low")
	_ = d.SetProjectRole(contact.ID, RolePlanner, "GPT-5", "low")
	planner, err := createProjectRoleSession(a, contact.ID, RolePlanner)
	if err != nil {
		t.Fatal(err)
	}
	if planner == nil {
		t.Fatal("missing planner session")
	}
	if _, err := createProjectRoleSession(a, contact.ID, RoleExecutor); err != nil {
		t.Fatal(err)
	}
	if _, err := createProjectRoleSession(a, contact.ID, RoleReviewer); err != nil {
		t.Fatal(err)
	}
	if !a.OpenProjectMain(contact.ID) {
		t.Fatal("OpenProjectMain failed")
	}
	a.DemoChanged()
	tt.Frame()
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("核对本项目的模拟目录与角色配置")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	tt.Frame()
	if !tt.HasText("青杉工程组") || !tt.HasText("日常主聊") || !tt.HasText("模型：GPT-5") {
		t.Fatalf("showcase frame missing dynamic identity: %q", tt.Texts())
	}
	// Leave a local draft in the new Bot composer for the screenshot.
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("继续整理本地模拟草稿")
	tt.Frame()
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("image size = %v", img.Rect)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside bindings: %v", u)
	}
	out := os.Getenv("MIO_CAPTURE_133")
	if out == "" {
		return
	}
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

// TestBotHeaderFeedbackLargeWindow checks 1440×820: clicking either header
// primary button (成功保存或空名失败) shows feedback in place of the subtitle
// near the top, well inside the visible client area, without pushing the
// footer buttons away.
func TestBotHeaderFeedbackLargeWindow(t *testing.T) {
	a := NewApp()
	a.startAt(12)
	tt := botTT(t, a, 1440, 820)
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("header save: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("已保存到本地示例：侧栏与标签已同步。") {
		t.Fatalf("header save feedback missing: %q", tt.Texts())
	}
	r, ok := tt.Find("已保存到本地示例：侧栏与标签已同步。")
	if !ok {
		t.Fatal("save feedback not found")
	}
	if r.Y < 0 || r.Y+r.H > 820 || r.Y > 200 {
		t.Errorf("1440×820 save feedback not visible near header: %+v", r)
	}
	// An empty name from the same header button shows the error in place.
	p12ClearInput(t, tt, "Bot 名称")
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("header save empty name: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("Bot 名称不能为空，未保存。") {
		t.Fatalf("empty name feedback missing: %q", tt.Texts())
	}
	r, ok = tt.Find("Bot 名称不能为空，未保存。")
	if !ok {
		t.Fatal("error feedback not found")
	}
	if r.Y < 0 || r.Y+r.H > 820 || r.Y > 200 {
		t.Errorf("1440×820 error feedback not visible near header: %+v", r)
	}
}

// TestBotSidebarRowRectangles guards the sidebar Bot row at 1440×900 and the
// 390×844 drawer: the built-in Bot keeps its full name, running count and
// expand chevron without overlap; a long name is clipped by layout without
// pushing the count or chevron out of the row.
func TestBotSidebarRowRectangles(t *testing.T) {
	// Measure the built-in name's intrinsic text width with the same style.
	probe := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			ui.Text("RoamBlocks 工程 Bot").Style(
				s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.NoWrap(true), s.MaxLines(1),
			)
		})
	}, 400, 60)
	nameRect, ok := probe.Find("RoamBlocks 工程 Bot")
	probe.Close()
	if !ok {
		t.Fatal("probe text not found")
	}
	nameW := nameRect.W

	checkRow := func(t *testing.T, tt *ui.Tester, name, count string, wantFullName bool) {
		t.Helper()
		row, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("row %q missing: %q", name, tt.Texts())
		}
		toggle, ok := tt.AccessByRole(ui.RoleButton, "收起 "+name)
		if !ok {
			t.Fatalf("toggle for %q missing: %q", name, tt.Texts())
		}
		if toggle.Bounds.X < row.Bounds.X || toggle.Bounds.X+toggle.Bounds.W > row.Bounds.X+row.Bounds.W+0.6 {
			t.Errorf("toggle %+v outside row %+v", toggle.Bounds, row.Bounds)
		}
		countRect, ok := tt.Find(count)
		if !ok {
			t.Fatalf("count %q missing", count)
		}
		if countRect.X < row.Bounds.X || countRect.X+countRect.W > row.Bounds.X+row.Bounds.W {
			t.Errorf("count %+v outside row %+v", countRect, row.Bounds)
		}
		// The count pill has 6px horizontal padding; keep a clear gap to the
		// chevron button so neither overlaps.
		pillRight := countRect.X + countRect.W + 6
		if pillRight > toggle.Bounds.X-1 {
			t.Errorf("count pill right %.1f overlaps toggle %.1f (row %+v)", pillRight, toggle.Bounds.X, row.Bounds)
		}
		if wantFullName {
			// Text starts after row padding(10) + icon(18) + label margin(10)
			// and the 4px label gap before the trailing count group.
			textStart := row.Bounds.X + 10 + 18 + 10
			avail := (countRect.X - 6) - 4 - textStart
			if avail < nameW {
				t.Errorf("built-in name shortened: available %.1f < intrinsic %.1f (row %+v count %+v)",
					avail, nameW, row.Bounds, countRect)
			}
		}
	}

	t.Run("desktop 1440x900", func(t *testing.T) {
		a := NewApp()
		a.startAt(1)
		tt := botTT(t, a, 1440, 900)
		checkRow(t, tt, "RoamBlocks 工程 Bot", "2", true)
	})

	t.Run("drawer 390x844", func(t *testing.T) {
		a := NewApp()
		a.startAt(1)
		tt := botTT(t, a, 390, 844)
		if err := tt.Click("打开导航菜单"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		checkRow(t, tt, "RoamBlocks 工程 Bot", "2", true)
	})
}
