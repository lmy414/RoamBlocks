package main

// #150 · 第二阶段八条完整验收路径的独立端到端回归。
//
// 每条路径都从普通启动等价入口开始（NewApp + 挂载隔离工作台文件 + 恢复路由，
// 见 main.go 的 run），用真实外壳、页码入口、按钮、输入器与弹层完成操作，
// 不调用页码快捷跳转、不复用固定样例状态。需要重启时关闭前一实例、Flush 同一
// 工作台文件，再于同一测试进程内重建 App 挂载同一文件并恢复路由，核对重启
// 恢复、失败、去重、证据与跨会话隔离。全部只使用本地模拟数据与合成文案，不
// 连接真实模型、终端、文件、后端、网络或会话，也不读写用户目录。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func s2j150Now() time.Time {
	return time.Date(2026, 12, 31, 19, 0, 0, 0, time.Local)
}

type s2j150App struct {
	a      *App
	st     *WorkspaceStore
	tt     *ui.Tester
	closed bool
}

// s2j150Launch mirrors the ordinary window launch path in main.go: attach the
// isolated workspace file, restore the saved route when a file was loaded, and
// otherwise apply the default page-1 sample. It never uses -page.
func s2j150Launch(t *testing.T, path string, w, h float32) *s2j150App {
	t.Helper()
	a := NewApp()
	st := attachWorkspaceStore(a, path)
	if st == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	if st.Status().Loaded {
		openRestoredWorkspacePage(a)
	} else {
		a.startAt(defaultPage)
	}
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: s2j150Now()})
	tt.Frame()
	r := &s2j150App{a: a, st: st, tt: tt}
	t.Cleanup(func() {
		if !r.closed {
			r.tt.Close()
			_ = r.st.Flush()
			r.closed = true
		}
		r.st.stopTimer()
	})
	return r
}

// restart closes the current window, flushes the same workspace file and
// launches a fresh App on the same path, like closing and reopening the app.
func (r *s2j150App) restart(t *testing.T, path string, w, h float32) *s2j150App {
	t.Helper()
	if !r.closed {
		r.tt.Close()
		r.closed = true
	}
	if err := r.st.Flush(); err != nil {
		t.Fatalf("flush workspace before restart: %v", err)
	}
	return s2j150Launch(t, path, w, h)
}

func s2j150Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v; texts %q", label, err, tt.Texts())
	}
	tt.Frame()
}

func s2j150Focus(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v; texts %q", label, err, tt.Texts())
	}
	tt.Frame()
}

func s2j150Replace(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click field %q: %v; texts %q", label, err, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if value != "" {
		tt.Type(value)
	}
	tt.Frame()
}

func s2j150Role(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %v %q; texts %q", role, name, tt.Texts())
	}
	return info
}

func s2j150ProjectID(d *Demo, name string) string {
	for _, c := range d.AllProjectBots() {
		if c != nil && c.Name == name {
			return c.ID
		}
	}
	return ""
}

func s2j150ButtonCount(tt *ui.Tester, name string) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name {
			n++
		}
	}
	return n
}

// Flow 1 · 新建项目进入对话：新建项目 Bot，填写名称和授权目录，通过控件选择
// 实际权限与模型档位，保存后从侧栏进入。新项目只出现一次，默认进入该项目对话
// 与可用输入区并发送核对。原项目、会话和草稿不受影响，测试内重启后保留。
func testS2J150Flow1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow1-new-project.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt

	// Old project: leave a draft and remember a tool.
	s2j150Click(t, tt, "RoamBlocks 工程 Bot")
	if a.Page() != 5 || a.CurrentSessionID() != SessionBotMain {
		t.Fatalf("old bot chat: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	s2j150Focus(t, tt, "消息")
	tt.Type("旧项目保持草稿")
	s2j150Click(t, tt, "终端")
	oldMsgs := len(d.Session(SessionBotMain).Messages)

	// Create the new project through the sidebar entry and the real form.
	s2j150Click(t, tt, "新建项目 Bot")
	if a.Page() != 12 {
		t.Fatalf("new bot form page=%d, want 12", a.Page())
	}
	s2j150Replace(t, tt, "Bot 名称", "松风工程组")
	s2j150Click(t, tt, "选择目录")
	s2j150Click(t, tt, "owner/mio-docs")
	s2j150Click(t, tt, "添加目录")
	s2j150Click(t, tt, "owner/RoamBlocks-web")
	// Choose the actual permission and model through the form controls.
	s2j150Click(t, tt, "仅只读")
	s2j150Click(t, tt, "默认模型")
	s2j150Click(t, tt, "GPT-5")
	s2j150Click(t, tt, "默认推理档位")
	s2j150Click(t, tt, "低")
	if btn, ok := tt.AccessByRole(ui.RoleButton, "仅只读"); !ok || !btn.Checked {
		t.Fatalf("permission choice not checked before create: %+v ok=%v", btn, ok)
	}
	s2j150Click(t, tt, "创建 Bot")

	newID := s2j150ProjectID(d, "松风工程组")
	if newID == "" {
		t.Fatalf("new project missing: %+v", d.Contacts)
	}
	main := d.PrimarySession(newID)
	if main == nil {
		t.Fatal("new project main session missing")
	}
	if a.Page() != 5 || a.CurrentSessionID() != main.ID {
		t.Fatalf("after create: page=%d session=%q, want page 5 %q", a.Page(), a.CurrentSessionID(), main.ID)
	}
	if got := s2j150ButtonCount(tt, "松风工程组"); got != 1 {
		t.Errorf("sidebar new project button count=%d, want 1; texts %q", got, tt.Texts())
	}
	if got := len(d.ProjectBots()); got != 2 {
		t.Errorf("project bots=%d, want 2", got)
	}
	prof := d.ProjectProfile(newID)
	if prof == nil || !dirListEqual(prof.Dirs, []string{"owner/mio-docs", "owner/RoamBlocks-web"}) {
		t.Errorf("new project dirs=%+v", prof)
	}
	if prof != nil && (prof.Permission != ProjectPermissionReadOnly || prof.DefaultModel != "GPT-5" || prof.DefaultEffort != "low") {
		t.Errorf("new project permission/model=%+v", prof)
	}
	if main.Model != "GPT-5" || main.Effort != "低" {
		t.Errorf("new main session model/effort=%q/%q, want GPT-5/低", main.Model, main.Effort)
	}
	if !tt.HasText("日常主聊") || !tt.HasText("仅本地模拟") {
		t.Errorf("dynamic main chat identity missing: %q", tt.Texts())
	}
	if !tt.HasText("模型：GPT-5") || !tt.HasText("推理档位：低") {
		t.Errorf("composer missing chosen model/effort: %q", tt.Texts())
	}

	// Usable composer: send one message, get the project Bot's local reply.
	s2j150Focus(t, tt, "消息")
	tt.Type("新项目第一条消息")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if len(main.Messages) != 2 {
		t.Fatalf("new main messages=%d, want 2: %+v", len(main.Messages), main.Messages)
	}
	if main.Messages[0].Origin != OriginUser || composerMessageText(main.Messages[0]) != "新项目第一条消息" {
		t.Errorf("sent user message=%+v", main.Messages[0])
	}
	if main.Messages[1].Origin != OriginMock || main.Messages[1].Author != "松风工程组" {
		t.Errorf("reply=%+v", main.Messages[1])
	}
	// Leave a draft in the new chat.
	s2j150Focus(t, tt, "消息")
	tt.Type("新项目草稿")
	if d.Draft(main.ID) != "新项目草稿" {
		t.Errorf("new draft=%q", d.Draft(main.ID))
	}

	// Old project, session, draft and tool stay unaffected.
	s2j150Click(t, tt, "RoamBlocks 工程 Bot")
	if a.CurrentSessionID() != SessionBotMain || a.Page() != 5 {
		t.Fatalf("switch old bot: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if len(d.Session(SessionBotMain).Messages) != oldMsgs {
		t.Errorf("old session messages changed: %d -> %d", oldMsgs, len(d.Session(SessionBotMain).Messages))
	}
	if d.Draft(SessionBotMain) != "旧项目保持草稿" || !tt.HasText("旧项目保持草稿") {
		t.Errorf("old draft lost: %q texts=%q", d.Draft(SessionBotMain), tt.Texts())
	}
	if d.Session(SessionBotMain).PaneTab != PaneTerminal {
		t.Errorf("old tool=%q, want terminal", d.Session(SessionBotMain).PaneTab)
	}
	if tt.HasText("新项目第一条消息") || tt.HasText("新项目草稿") {
		t.Errorf("new project content leaked into old chat: %q", tt.Texts())
	}

	// Switch back to the new project: its message and draft remain its own.
	s2j150Click(t, tt, "松风工程组")
	if a.CurrentSessionID() != main.ID {
		t.Fatalf("switch new bot: session=%q", a.CurrentSessionID())
	}
	if !tt.HasText("新项目第一条消息") || !tt.HasText("新项目草稿") {
		t.Errorf("new chat lost message/draft: %q", tt.Texts())
	}

	// Restart on the same workspace: project, session, message, draft and old
	// project isolation all return directly to the restored project chat.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	if a2.Page() != 5 || a2.CurrentSessionID() != main.ID {
		t.Fatalf("restored route: page=%d session=%q, want 5/%q", a2.Page(), a2.CurrentSessionID(), main.ID)
	}
	if got := s2j150ProjectID(d2, "松风工程组"); got != newID {
		t.Fatalf("restored project id=%q, want %q", got, newID)
	}
	if got := s2j150ButtonCount(tt2, "松风工程组"); got != 1 {
		t.Errorf("restored sidebar new project count=%d, want 1", got)
	}
	prof = d2.ProjectProfile(newID)
	if prof == nil || !dirListEqual(prof.Dirs, []string{"owner/mio-docs", "owner/RoamBlocks-web"}) {
		t.Errorf("restored project dirs=%+v", prof)
	}
	if prof != nil && (prof.Permission != ProjectPermissionReadOnly || prof.DefaultModel != "GPT-5" || prof.DefaultEffort != "low") {
		t.Errorf("restored project permission/model=%+v", prof)
	}
	if !tt2.HasText("新项目第一条消息") || !tt2.HasText("新项目草稿") {
		t.Errorf("restored chat missing message/draft: %q", tt2.Texts())
	}
	if !tt2.HasText("模型：GPT-5") || !tt2.HasText("推理档位：低") {
		t.Errorf("restored composer missing model/effort: %q", tt2.Texts())
	}
	if d2.Draft(SessionBotMain) != "旧项目保持草稿" || d2.Session(SessionBotMain).PaneTab != PaneTerminal {
		t.Errorf("restored old bot isolated state: draft=%q tool=%q", d2.Draft(SessionBotMain), d2.Session(SessionBotMain).PaneTab)
	}
	if len(d2.Session(main.ID).Messages) != 2 || len(d2.Session(SessionBotMain).Messages) != oldMsgs {
		t.Errorf("restored message counts: new=%d old=%d", len(d2.Session(main.ID).Messages), len(d2.Session(SessionBotMain).Messages))
	}
	// Continue chatting after restart with the preserved draft.
	s2j150Focus(t, tt2, "消息")
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	tt2.Advance(3 * time.Second)
	tt2.Frame()
	got := d2.Session(main.ID)
	if len(got.Messages) != 4 {
		t.Fatalf("continue after restart messages=%d, want 4", len(got.Messages))
	}
	if composerMessageText(got.Messages[2]) != "新项目草稿" || got.Messages[3].Origin != OriginMock {
		t.Errorf("continue after restart messages=%+v", got.Messages)
	}
	if strings.TrimSpace(d2.Draft(main.ID)) != "" {
		t.Errorf("draft not cleared after send: %q", d2.Draft(main.ID))
	}
}

func TestSecondStageJourney150(t *testing.T) {
	t.Run("Flow1NewProject", testS2J150Flow1)
	t.Run("Flow2Delegate", testS2J150Flow2)
	t.Run("Flow3DiffRework", testS2J150Flow3)
	t.Run("Flow4DraftsTools", testS2J150Flow4)
	t.Run("Flow5MemorySchedule", testS2J150Flow5)
	t.Run("Flow6ModelsBudget", testS2J150Flow6)
	t.Run("Flow7OfflineDedupe", testS2J150Flow7)
	t.Run("Flow8UpdateRollback", testS2J150Flow8)
}

func s2j150HasTextContaining(tt *ui.Tester, sub string) bool {
	for _, text := range tt.Texts() {
		if strings.Contains(text, sub) {
			return true
		}
	}
	return false
}

// Flow 2 · 聊天交办后台执行：先与 Mio 日常聊天，再明确交办给工程 Bot；切到
// 其他会话或页面后再回到原会话。日常聊天不建单；交办生成任务和独立执行会话，
// 主聊可继续使用，后台推进到待审查不自动结案，进度可从 Mio 与工程 Bot 追溯，
// 原会话看到相同进度与依据。交办来源与回报受业务保护，普通消息编辑重发与
// 重新生成保留全部后续轮次和业务记录，测试内重启不重放或重复回报。
func testS2J150Flow2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow2-delegate.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	scene := delegateSceneFor(a)

	// Ordinary chat stays ordinary: no task and no delegate binding.
	tasksBefore := len(d.Tasks)
	s2j150Focus(t, tt, "消息")
	tt.Type("今天先聊界面动效")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if len(d.Tasks) != tasksBefore {
		t.Fatalf("ordinary chat created task: %d -> %d", tasksBefore, len(d.Tasks))
	}
	if len(scene.Bindings) != 0 {
		t.Fatalf("ordinary chat created delegate binding: %+v", scene.Bindings)
	}
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) < 2 {
		t.Fatalf("ordinary chat messages missing: %d", len(sess.Messages))
	}
	ordinaryUser := sess.Messages[len(sess.Messages)-2]
	ordinaryReply := sess.Messages[len(sess.Messages)-1]
	ordinaryReplyText := composerMessageText(ordinaryReply)

	// Explicit delegate from the Mio conversation.
	s2j150Focus(t, tt, "消息")
	tt.Type("核对导航快捷键")
	s2j150Click(t, tt, "交办任务")
	if !tt.HasText("请明确选择目标项目，不会自动选首个项目。") {
		t.Fatalf("project selection prompt missing: %q", tt.Texts())
	}
	if confirm, ok := tt.AccessByRole(ui.RoleButton, "确认交办"); !ok || !confirm.Disabled {
		t.Fatalf("confirm should be disabled before project selection: %+v ok=%v", confirm, ok)
	}
	s2j150Click(t, tt, "选择项目 RoamBlocks 工程 Bot")
	s2j150Click(t, tt, "确认交办")
	if len(d.Tasks) != tasksBefore+1 {
		t.Fatalf("delegate task count=%d, want %d", len(d.Tasks), tasksBefore+1)
	}
	task := d.Task("#22")
	if task == nil || task.Title != "核对导航快捷键" || task.Status != TaskQueued || task.OwnerID != ContactBotID {
		t.Fatalf("delegated task=%+v", task)
	}
	if len(task.Criteria) < 2 {
		t.Fatalf("delegated task criteria=%+v", task.Criteria)
	}
	binding, ok := scene.BindingForTask("#22")
	if !ok || binding.SourceSessionID != SessionMioMain || binding.ProjectID != ContactBotID || binding.ExecSessionID == "" || binding.SourceMessageID == "" {
		t.Fatalf("delegate binding=%+v ok=%v", binding, ok)
	}
	if binding.ExecSessionID == SessionMioMain || binding.ExecSessionID == SessionBotMain {
		t.Fatalf("exec session reused a chat session: %q", binding.ExecSessionID)
	}
	if !tt.HasText("已交办任务 #22") || !tt.HasText("排队中 · 第 1 轮") || !tt.HasText("后台推进一轮") {
		t.Fatalf("confirm view missing content: %q", tt.Texts())
	}

	// Background advance to reviewing (never auto-accept) with deduplicated reports.
	s2j150Click(t, tt, "后台推进一轮")
	if d.Task("#22").Status != TaskReviewing {
		t.Fatalf("after background advance status=%s, want reviewing", d.Task("#22").Status)
	}
	if d.Task("#22").Status == TaskDone {
		t.Fatal("background advance auto accepted task")
	}
	if !tt.HasText("待审查 · 第 1 轮") || tt.HasText("已完成 · 第 1 轮") {
		t.Fatalf("confirm view progress wrong: %q", tt.Texts())
	}
	reports := scene.ReportsForTask("#22")
	if len(reports) != 3 {
		t.Fatalf("reports=%d, want dispatched/started/submitted 3", len(reports))
	}
	seenKeys := map[string]bool{}
	for _, rep := range reports {
		if rep == nil || rep.Text == "" || rep.DedupeKey == "" || seenKeys[rep.DedupeKey] {
			t.Fatalf("report missing or duplicate key: %+v", rep)
		}
		seenKeys[rep.DedupeKey] = true
		if rep.Kind == DelegateReportAccepted {
			t.Fatalf("accepted report appeared before acceptance: %+v", rep)
		}
		botMainID := d.PrimarySession(ContactBotID).ID
		for _, sid := range []string{SessionMioMain, botMainID, binding.ExecSessionID} {
			text, ok := delegateMessageTextByID(d, sid, rep.MessageIDs[sid])
			if !ok || text != rep.Text {
				t.Fatalf("report %s not delivered equally to %s: ok=%v text=%q want %q", rep.ID, sid, ok, text, rep.Text)
			}
			msg, _ := chatFindMessage(d.Session(sid), rep.MessageIDs[sid])
			if msg == nil || !chatMessageProtected(a, sid, msg) || chatMessageCanEdit(a, sid, msg) || chatMessageCanRegenerate(a, sid, msg) || chatMessageCanRetry(a, sid, msg) {
				t.Fatalf("report %s message in %s not protected: %+v", rep.ID, sid, msg)
			}
		}
	}

	// Close the dialog and keep talking in the main chat; task stays reviewing.
	s2j150Click(t, tt, "关闭")
	// #144 business protection: delegate source and reports only allow copy, and
	// ordinary message operations preserve all business records.
	srcMsg, _ := chatFindMessage(sess, binding.SourceMessageID)
	if srcMsg == nil || srcMsg.Kind != MessageKindDelegateSource || !chatMessageProtected(a, SessionMioMain, srcMsg) ||
		chatMessageCanEdit(a, SessionMioMain, srcMsg) || chatMessageCanRegenerate(a, SessionMioMain, srcMsg) || chatMessageCanRetry(a, SessionMioMain, srcMsg) {
		t.Fatalf("delegate source message not protected: %+v", srcMsg)
	}
	srcBefore := composerMessageText(srcMsg)
	conv := composerConvFor(a, 1)
	if composerEditAndResend(a, conv, srcMsg.ID, "试图改写交办来源") {
		t.Fatal("delegate source message allowed edit/resend")
	}
	lastReport := reports[len(reports)-1]
	lastReportMsg, _ := chatFindMessage(sess, lastReport.MessageIDs[SessionMioMain])
	lastReportText := composerMessageText(lastReportMsg)
	if composerRegenerateMessage(a, conv, lastReportMsg) {
		t.Fatal("delegate report allowed regenerate")
	}
	if composerMessageText(srcMsg) != srcBefore || composerMessageText(lastReportMsg) != lastReportText {
		t.Fatal("business message changed while protected")
	}
	chatScrollToBottom(tt)
	if !tt.HasText("交办来源") || !tt.HasText("交办回报") {
		t.Fatalf("business source/report labels missing: %q", tt.Texts())
	}
	// Edit the earliest ordinary station message through the real inline editor:
	// later turns and all business reports stay intact, a new reply and usage record appear.
	usageBeforeEdit := len(d.UsageRecordsForSession(SessionMioMain))
	beforeEditCount := len(sess.Messages)
	s2j150BringIntoView(t, tt, "编辑重发")
	tt.Frame()
	s2j150Focus(t, tt, "编辑消息")
	tt.Type("（已修订）")
	s2j150BringIntoView(t, tt, "保存并重发")
	tt.Frame()
	if len(sess.Messages) != beforeEditCount+1 {
		t.Fatalf("edit/resend messages=%d, want %d", len(sess.Messages), beforeEditCount+1)
	}
	if got := chatMessageDisplayMarkdown(ordinaryUser); !strings.Contains(got, "今天先聊界面动效") || !strings.Contains(got, "已修订") {
		t.Fatalf("edited ordinary message=%q", got)
	}
	if ordinaryReply.ID == "" || composerMessageText(ordinaryReply) != ordinaryReplyText {
		t.Fatalf("old ordinary reply changed by edit: %+v", ordinaryReply)
	}
	if len(scene.ReportsForTask("#22")) != 3 {
		t.Fatalf("reports changed after edit: %d", len(scene.ReportsForTask("#22")))
	}
	s2j150CheckDelegateReports(t, a, d, scene, "#22", 3)
	usageAfterEdit := d.UsageRecordsForSession(SessionMioMain)
	if len(usageAfterEdit) != usageBeforeEdit+1 || !strings.HasPrefix(usageAfterEdit[len(usageAfterEdit)-1].RequestID, "edit:") {
		t.Fatalf("edit usage records=%+v, want one new edit:", usageAfterEdit)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if sess.Running {
		t.Fatal("edited reply still generating after advance")
	}
	// Regenerate a non-last ordinary reply by targeting it: business reports and
	// later turns are preserved and each active regenerate records one usage row.
	usageBeforeRegen := len(d.UsageRecordsForSession(SessionMioMain))
	if !composerRegenerateMessage(a, conv, ordinaryReply) {
		t.Fatal("regenerate ordinary reply failed")
	}
	tt.Frame()
	if !ordinaryReply.Streaming || !sess.Running {
		t.Fatalf("regenerate state streaming=%v running=%v", ordinaryReply.Streaming, sess.Running)
	}
	if composerRegenerateMessage(a, conv, ordinaryReply) {
		t.Fatal("regenerate accepted while already generating")
	}
	s2j150CheckDelegateReports(t, a, d, scene, "#22", 3)
	tt.Advance(3 * time.Second)
	tt.Frame()
	if ordinaryReply.Streaming || sess.Running {
		t.Fatalf("regenerated reply still streaming=%v running=%v", ordinaryReply.Streaming, sess.Running)
	}
	usageAfterRegen := d.UsageRecordsForSession(SessionMioMain)
	if len(usageAfterRegen) != usageBeforeRegen+1 || !strings.HasPrefix(usageAfterRegen[len(usageAfterRegen)-1].RequestID, "regen:") {
		t.Fatalf("regenerate usage records=%+v, want one new regen:", usageAfterRegen)
	}
	s2j150CheckDelegateReports(t, a, d, scene, "#22", 3)
	s2j150Focus(t, tt, "消息")
	tt.Type("后台推进时继续聊")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !d.Session(SessionMioMain).Running {
		t.Fatal("main chat should be generating after background advance")
	}
	if d.Task("#22").Status != TaskReviewing {
		t.Fatalf("main chat send changed task status=%s", d.Task("#22").Status)
	}
	s2j150Click(t, tt, "停止生成")
	if !tt.HasText("最近交办") || !tt.HasText("打开交办任务 #22") || !tt.HasText("待审查 · 第 1 轮 · 验收 0/2 · 检查 3/3") {
		t.Fatalf("recent delegate panel missing progress: %q", tt.Texts())
	}

	// Snapshot counts, flush, and restart on the same workspace.
	mainBefore := len(d.Session(SessionMioMain).Messages)
	botBefore := len(d.Session(SessionBotMain).Messages)
	execBefore := len(d.Session(binding.ExecSessionID).Messages)
	reportCountBefore := len(reports)
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	scene2 := delegateSceneFor(a2)
	if a2.Page() != 1 || a2.CurrentSessionID() != SessionMioMain {
		t.Fatalf("restored route page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	if len(d2.Session(SessionMioMain).Messages) != mainBefore ||
		len(d2.Session(SessionBotMain).Messages) != botBefore ||
		len(d2.Session(binding.ExecSessionID).Messages) != execBefore {
		t.Fatal("restart replayed delegate messages")
	}
	if len(scene2.ReportsForTask("#22")) != reportCountBefore {
		t.Fatalf("restart changed report count: %d -> %d", reportCountBefore, len(scene2.ReportsForTask("#22")))
	}
	s2j150CheckDelegateReports(t, a2, d2, scene2, "#22", reportCountBefore)
	if got := chatMessageDisplayMarkdown(ordinaryUserAfterRestart(d2)); !strings.Contains(got, "已修订") {
		t.Fatalf("restart lost edited ordinary message: %q", got)
	}
	if d2.Task("#22") == nil || d2.Task("#22").Status != TaskReviewing {
		t.Fatalf("restart lost task state: %+v", d2.Task("#22"))
	}
	if !tt2.HasText("最近交办") || !tt2.HasText("打开交办任务 #22") {
		t.Fatalf("restored recent delegate panel missing: %q", tt2.Texts())
	}

	// Trace the same progress from the project Bot conversation and its execution session.
	s2j150Click(t, tt2, "RoamBlocks 工程 Bot")
	if a2.Page() != 5 || a2.CurrentSessionID() != SessionBotMain {
		t.Fatalf("project bot route page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	chatScrollToBottom(tt2)
	if !s2j150HasTextContaining(tt2, "任务 #22") || !s2j150HasTextContaining(tt2, "本地模拟") {
		t.Fatalf("project bot chat missing delegate progress: %q", tt2.Texts())
	}
	execTitle := d2.Session(binding.ExecSessionID).Title
	if execTitle == "" {
		t.Fatal("exec session title missing")
	}
	info := s2j150Role(t, tt2, ui.RoleButton, execTitle)
	tt2.ClickAt(info.Bounds.Center())
	tt2.Frame()
	if a2.Page() != 10 || a2.CurrentSessionID() != binding.ExecSessionID {
		t.Fatalf("exec session route page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	if !tt2.HasText("任务 #22 · 核对导航快捷键") || !tt2.HasText("待审查 · 第 1 轮") || !tt2.HasText("打开任务 #22") {
		t.Fatalf("exec session progress bar missing: %q", tt2.Texts())
	}
	s2j150Click(t, tt2, "打开任务 #22")
	if a2.Page() != 11 || d2.ActiveTask() == nil || d2.ActiveTask().ID != "#22" {
		t.Fatalf("open task from exec session: page=%d active=%+v", a2.Page(), d2.ActiveTask())
	}
	for _, want := range []string{"核对导航快捷键", "待审查 · 第 1 轮", "sim-22-r1-1"} {
		if !s2j150HasTextContaining(tt2, want) {
			t.Errorf("task detail missing evidence %q: %q", want, tt2.Texts())
		}
	}
	if d2.Task("#22").Status == TaskDone {
		t.Fatal("task detail showed auto acceptance")
	}
}

func chatScrollToBottom(tt *ui.Tester) {
	for i := 0; i < 12; i++ {
		tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 900)
		tt.Frame()
	}
}

// Flow 3 · 开发查看 Diff、审查退回原线程返工验收：开发执行会话在右侧文件工具
// 查看模拟改动 Diff；独立审查退回到第 2 轮并沿用原执行会话、工作树和分支，
// 旧轮证据保留；复审通过后按验收条件结案，重启后全过程与证据仍可回溯。
func testS2J150Flow3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow3-diff-rework.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	scene := delegateSceneFor(a)

	// Create the work through the explicit delegate entry on the normal launch.
	s2j150Focus(t, tt, "消息")
	tt.Type("整理工作区 Diff 与审查返工")
	s2j150Click(t, tt, "交办任务")
	s2j150Click(t, tt, "选择项目 RoamBlocks 工程 Bot")
	s2j150Click(t, tt, "确认交办")
	task := d.Task("#22")
	if task == nil {
		t.Fatalf("delegated task missing: %+v", d.Tasks)
	}
	binding, ok := scene.BindingForTask("#22")
	if !ok {
		t.Fatal("delegate binding missing")
	}
	execID := binding.ExecSessionID

	// Open task detail from the confirmation view, start, and submit for review.
	s2j150Click(t, tt, "打开交办任务 #22")
	if a.Page() != 11 || d.ActiveTask() == nil || d.ActiveTask().ID != "#22" {
		t.Fatalf("open task detail: page=%d active=%+v", a.Page(), d.ActiveTask())
	}
	s2j150Click(t, tt, "开始执行")
	if d.Task("#22").Status != TaskDoing {
		t.Fatalf("start task status=%s", d.Task("#22").Status)
	}
	s2j150Click(t, tt, "模拟提交")
	if d.Task("#22").Status != TaskReviewing || d.Task("#22").Round != 1 {
		t.Fatalf("submit for review: status=%s round=%d", d.Task("#22").Status, d.Task("#22").Round)
	}
	rec1 := d.ExecutionRecord("#22", 1)
	if rec1 == nil || len(rec1.Files) != 2 || len(rec1.Commits) != 1 {
		t.Fatalf("round 1 evidence incomplete: %+v", rec1)
	}
	simPath := rec1.Files[0].Path
	worktree, branch := rec1.Worktree, rec1.Branch

	// Open the linked development/execution conversation and inspect the Diff
	// through the real right-side file tool.
	related := "打开关联会话 " + d.Task("#22").RelatedLabel
	info := s2j150Role(t, tt, ui.RoleButton, related)
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	if a.Page() != 10 || a.CurrentSessionID() != execID {
		t.Fatalf("linked exec session route: page=%d session=%q want 10/%q", a.Page(), a.CurrentSessionID(), execID)
	}
	if !tt.HasText("任务 #22 · 整理工作区 Diff 与审查返工") || !tt.HasText("待审查 · 第 1 轮") {
		t.Fatalf("exec session progress bar missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleList, "工作区文件"); !ok {
		t.Fatalf("file tool panel missing: %q", tt.Texts())
	}
	if !tt.HasText("变更") || !s2j150HasTextContaining(tt, simPath) {
		t.Fatalf("file tool missing simulated change %q: %q", simPath, tt.Texts())
	}
	fileRow := s2j150Role(t, tt, ui.RoleButton, simPath)
	tt.ClickAt(fileRow.Bounds.Center())
	tt.Frame()
	if fi, ok := a.QueryProjectFile(ContactBotID, simPath); !ok || !fi.Selected || !fi.Changed {
		t.Fatalf("diff file not located: %+v ok=%v", fi, ok)
	}
	if !tt.HasText(simPath) {
		t.Fatalf("diff pane missing file path: %q", tt.Texts())
	}
	// The diff pane renders the changed lines of the simulated file.
	if _, ok := tt.AccessByRole(ui.RoleList, "工作区文件"); !ok {
		t.Fatalf("file list disappeared after selecting diff: %q", tt.Texts())
	}

	// Back to the task detail from the execution session bar; return for rework.
	s2j150Click(t, tt, "打开任务 #22")
	if a.Page() != 11 || d.ActiveTask() == nil || d.ActiveTask().ID != "#22" {
		t.Fatalf("back to task detail: page=%d", a.Page())
	}
	s2j150Click(t, tt, "审查退回")
	if !tt.HasExactText("审查退回？") {
		t.Fatalf("review return dialog missing: %q", tt.Texts())
	}
	s2j150Replace(t, tt, "审查意见", "请补充窄窗 Diff 证据")
	s2j150Click(t, tt, "确认审查退回")
	task = d.Task("#22")
	if task.Status != TaskDoing || task.Round != 2 {
		t.Fatalf("after return: status=%s round=%d, want doing round 2", task.Status, task.Round)
	}
	if task.SessionID != execID {
		t.Fatalf("return changed task session: %q want %q", task.SessionID, execID)
	}
	if b2, ok := scene.BindingForTask("#22"); !ok || b2.ExecSessionID != execID || b2.CoordinatorSessionID != binding.CoordinatorSessionID {
		t.Fatalf("return changed delegate binding: %+v ok=%v", b2, ok)
	}
	rec2 := d.CurrentExecution("#22")
	if rec2 == nil || rec2.SessionID != execID || rec2.Worktree != worktree || rec2.Branch != branch {
		t.Fatalf("round 2 execution did not reuse session/worktree/branch: %+v", rec2)
	}
	if len(d.ExecutionRecords("#22")) != 2 {
		t.Fatalf("execution records after return=%d, want 2", len(d.ExecutionRecords("#22")))
	}
	if rec1.Review == nil || rec1.Review.Passed || rec1.ReturnReason != "请补充窄窗 Diff 证据" {
		t.Fatalf("round 1 review evidence lost: %+v", rec1)
	}
	for _, cr := range task.Criteria {
		if cr.Done {
			t.Fatalf("criteria not reset after return: %+v", task.Criteria)
		}
	}
	if !tt.HasExactText("进行中 · 第 2 轮") || !s2j150HasTextContaining(tt, "请补充窄窗 Diff 证据") {
		t.Fatalf("round 2 detail missing reason: %q", tt.Texts())
	}

	// The execution session shows the same round 2 rework progress.
	s2j150Click(t, tt, "打开关联会话 "+task.RelatedLabel)
	if a.Page() != 10 || a.CurrentSessionID() != execID || !tt.HasText("进行中 · 第 2 轮") {
		t.Fatalf("exec session round 2 summary: page=%d session=%q texts=%q", a.Page(), a.CurrentSessionID(), tt.Texts())
	}
	s2j150Click(t, tt, "打开任务 #22")

	// Second submit, re-review pass, criteria and acceptance; never auto accepted.
	beforeReports := len(scene.ReportsForTask("#22"))
	for _, r := range scene.ReportsForTask("#22") {
		if r.Kind == DelegateReportAccepted {
			t.Fatal("accepted report appeared before acceptance")
		}
	}
	s2j150Click(t, tt, "模拟提交")
	if d.Task("#22").Status != TaskReviewing || d.Task("#22").Round != 2 {
		t.Fatalf("round 2 submit: status=%s round=%d", d.Task("#22").Status, d.Task("#22").Round)
	}
	if len(scene.ReportsForTask("#22")) <= beforeReports {
		t.Fatal("round 2 submit did not report progress")
	}
	s2j150Click(t, tt, "复审通过")
	if d.Task("#22").Status != TaskAwaitingAcceptance {
		t.Fatalf("re-review pass status=%s, want awaiting acceptance", d.Task("#22").Status)
	}
	if d.Task("#22").Status == TaskDone {
		t.Fatal("re-review pass auto accepted")
	}
	for _, r := range scene.ReportsForTask("#22") {
		if r.Kind == DelegateReportAccepted {
			t.Fatal("accepted report appeared before station acceptance")
		}
	}
	for _, cr := range d.Task("#22").Criteria {
		s2j150Click(t, tt, cr.Text)
	}
	beforeReports = len(scene.ReportsForTask("#22"))
	s2j150Click(t, tt, "验收结案")
	if !tt.HasExactText("验收结案？") {
		t.Fatalf("accept dialog missing: %q", tt.Texts())
	}
	s2j150Replace(t, tt, "验收意见", "复审通过，准予结案")
	s2j150Click(t, tt, "确认结案")
	if d.Task("#22").Status != TaskDone || d.Task("#22").Round != 2 {
		t.Fatalf("after accept: status=%s round=%d", d.Task("#22").Status, d.Task("#22").Round)
	}
	if len(scene.ReportsForTask("#22")) != beforeReports+1 {
		t.Fatalf("accept report count=%d, want %d", len(scene.ReportsForTask("#22")), beforeReports+1)
	}
	// Report dedupe keys are unique and all deliveries carry identical text.
	seen := map[string]bool{}
	accepted := false
	for _, rep := range scene.ReportsForTask("#22") {
		if seen[rep.DedupeKey] {
			t.Fatalf("duplicate report key %q", rep.DedupeKey)
		}
		seen[rep.DedupeKey] = true
		if rep.Kind == DelegateReportAccepted {
			accepted = true
		}
		mioText, ok := delegateMessageTextByID(d, SessionMioMain, rep.MessageIDs[SessionMioMain])
		if !ok || mioText != rep.Text {
			t.Fatalf("report %s not in Mio main consistently", rep.ID)
		}
		execText, ok := delegateMessageTextByID(d, execID, rep.MessageIDs[execID])
		if !ok || execText != rep.Text {
			t.Fatalf("report %s not in exec session consistently", rep.ID)
		}
	}
	if !accepted {
		t.Fatal("acceptance report missing")
	}
	if rec2 = d.ExecutionRecord("#22", 2); rec2 == nil || rec2.SessionID != execID || rec2.Worktree != worktree || rec2.Branch != branch || len(rec2.Commits) != 1 {
		t.Fatalf("round 2 final evidence: %+v", rec2)
	}
	if len(d.ExecutionRecords("#22")) != 2 {
		t.Fatalf("final execution records=%d, want 2", len(d.ExecutionRecords("#22")))
	}
	if !tt.HasExactText("已完成 · 第 2 轮") {
		t.Fatalf("final detail missing done state: %q", tt.Texts())
	}

	// Restart on the same workspace: done state, both rounds and evidence return.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	if a2.Page() != 11 || d2.ActiveTask() == nil || d2.ActiveTask().ID != "#22" {
		t.Fatalf("restored route page=%d active=%+v", a2.Page(), d2.ActiveTask())
	}
	got := d2.Task("#22")
	if got == nil || got.Status != TaskDone || got.Round != 2 || got.SessionID != execID {
		t.Fatalf("restored task=%+v", got)
	}
	if len(d2.ExecutionRecords("#22")) != 2 {
		t.Fatalf("restored records=%d, want 2", len(d2.ExecutionRecords("#22")))
	}
	old := d2.ExecutionRecord("#22", 1)
	if old == nil || old.SessionID != execID || old.Review == nil || old.Review.Passed || old.ReturnReason != "请补充窄窗 Diff 证据" {
		t.Fatalf("restored round 1 evidence=%+v", old)
	}
	fin := d2.ExecutionRecord("#22", 2)
	if fin == nil || fin.SessionID != execID || fin.Worktree != worktree || fin.Branch != branch || len(fin.Commits) != 1 {
		t.Fatalf("restored round 2 evidence=%+v", fin)
	}
	if !tt2.HasExactText("已完成 · 第 2 轮") || !tt2.HasText("整理工作区 Diff 与审查返工") {
		t.Fatalf("restored detail UI missing done task: %q", tt2.Texts())
	}
	if got := len(delegateSceneFor(a2).ReportsForTask("#22")); got != len(seen) {
		t.Fatalf("restored reports=%d, want %d", got, len(seen))
	}
}

// Flow 4 · 多会话并行保留草稿和工具：两个会话各自输入未发送草稿、切换右栏工具
// 并滚动现场，覆盖文件、历史、浏览器与终端工具下的滚轮滚动，以及 390x796 与
// 桌面宽度缩放保持同一状态，来回切换会话与测试内重启后各自保留草稿、消息滚动、
// 已选工具和面板状态，不把草稿或消息串到另一会话。
func testS2J150Flow4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow4-parallel-drafts.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	w := sessionWorkspaceFor(a)

	// Mio main: make the conversation scrollable with one long local turn,
	// leave a draft, scroll the chat, then switch the right-side tool.
	s2j150Focus(t, tt, "消息")
	tt.Type(strings.Repeat("Mio 长对话现场。", 40))
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	s2j150Focus(t, tt, "消息")
	tt.Type("Mio 独立草稿甲")
	if d.Draft(SessionMioMain) != "Mio 独立草稿甲" {
		t.Fatalf("Mio draft=%q", d.Draft(SessionMioMain))
	}
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 600)
	tt.Frame()
	mioScroll := w.ScrollOffset(SessionMioMain)
	if mioScroll <= 0 {
		t.Fatalf("Mio scroll offset not recorded: %v", mioScroll)
	}
	mioMsgs := len(d.Session(SessionMioMain).Messages)
	// Switch right-side tool to files: scroll, draft and session stay put.
	tab := s2j150Role(t, tt, ui.RoleTab, "文件")
	tt.ClickAt(tab.Bounds.Center())
	tt.Frame()
	if d.Session(SessionMioMain).PaneTab != PaneFiles {
		t.Fatalf("Mio tool=%q, want files", d.Session(SessionMioMain).PaneTab)
	}
	if !s2j150Role(t, tt, ui.RoleTab, "文件").Selected {
		t.Fatal("Mio files tab not selected")
	}
	if !tt.HasText("ui/tone/sidebar.css") || !tt.HasText("变更 3") {
		t.Fatalf("Mio files panel body missing: %q", tt.Texts())
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("Mio tool switch changed scroll: %v -> %v", mioScroll, got)
	}
	if d.Draft(SessionMioMain) != "Mio 独立草稿甲" || a.CurrentSessionID() != SessionMioMain || a.Page() != 1 {
		t.Fatalf("Mio tool switch changed session/draft: page=%d session=%q draft=%q", a.Page(), a.CurrentSessionID(), d.Draft(SessionMioMain))
	}

	// Issue #199: browser and terminal tools no longer block main-chat wheel
	// scrolling, and switching tools still preserves draft, scroll and session.
	s2j150ClickRole(t, tt, ui.RoleTab, "浏览器")
	if d.Session(SessionMioMain).PaneTab != PaneBrowser || !s2j150Role(t, tt, ui.RoleTab, "浏览器").Selected {
		t.Fatalf("Mio browser tool=%q", d.Session(SessionMioMain).PaneTab)
	}
	if !tt.HasText("Mio Preview") {
		t.Fatalf("Mio browser panel body missing: %q", tt.Texts())
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("Mio browser switch changed scroll: %v -> %v", mioScroll, got)
	}
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, -120)
	tt.Frame()
	mioBrowserScroll := w.ScrollOffset(SessionMioMain)
	if mioBrowserScroll == mioScroll || mioBrowserScroll < 0 {
		t.Fatalf("Mio chat did not scroll under browser tool: %v -> %v", mioScroll, mioBrowserScroll)
	}
	mioScroll = mioBrowserScroll
	s2j150ClickRole(t, tt, ui.RoleTab, "终端")
	if d.Session(SessionMioMain).PaneTab != PaneTerminal || !s2j150Role(t, tt, ui.RoleTab, "终端").Selected {
		t.Fatalf("Mio terminal tool=%q", d.Session(SessionMioMain).PaneTab)
	}
	if !tt.HasText("Memory: 186.4M") {
		t.Fatalf("Mio terminal panel body missing: %q", tt.Texts())
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("Mio terminal switch changed scroll: %v -> %v", mioScroll, got)
	}
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 60)
	tt.Frame()
	mioTerminalScroll := w.ScrollOffset(SessionMioMain)
	if mioTerminalScroll == mioScroll || mioTerminalScroll < 0 {
		t.Fatalf("Mio chat did not scroll under terminal tool: %v -> %v", mioScroll, mioTerminalScroll)
	}
	mioScroll = mioTerminalScroll
	if d.Draft(SessionMioMain) != "Mio 独立草稿甲" || a.CurrentSessionID() != SessionMioMain || w.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("Mio browser/terminal switch lost draft/session/scroll: draft=%q scroll=%v", d.Draft(SessionMioMain), w.ScrollOffset(SessionMioMain))
	}
	// #149 narrow width uses the same workspace state: resizing to 390x796 and
	// back keeps the session, draft, remembered tool, scroll and panel.
	tt.Resize(390, 796)
	tt.Frame()
	tt.Frame()
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain || d.Session(SessionMioMain).PaneTab != PaneTerminal || d.Draft(SessionMioMain) != "Mio 独立草稿甲" {
		t.Fatalf("narrow resize lost Mio state: page=%d session=%q tool=%q draft=%q", a.Page(), a.CurrentSessionID(), d.Session(SessionMioMain).PaneTab, d.Draft(SessionMioMain))
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("narrow resize changed Mio scroll: %v -> %v", mioScroll, got)
	}
	if field, ok := tt.AccessByRole(ui.RoleTextField, "消息"); !ok || field.Value != "Mio 独立草稿甲" {
		t.Fatalf("narrow composer missing draft: %+v ok=%v", field, ok)
	}
	tt.Resize(1440, 900)
	tt.Frame()
	tt.Frame()
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain || d.Session(SessionMioMain).PaneTab != PaneTerminal || !s2j150Role(t, tt, ui.RoleTab, "终端").Selected || !tt.HasText("Memory: 186.4M") {
		t.Fatalf("wide restore lost Mio tool/panel: page=%d session=%q tool=%q", a.Page(), a.CurrentSessionID(), d.Session(SessionMioMain).PaneTab)
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("wide restore changed Mio scroll: %v -> %v", mioScroll, got)
	}

	// Switch to the development execution conversation through the sidebar.
	devRow := s2j150Role(t, tt, ui.RoleButton, "开发 · 侧栏重构")
	tt.ClickAt(devRow.Bounds.Center())
	tt.Frame()
	if a.Page() != 10 || a.CurrentSessionID() != SessionDev {
		t.Fatalf("dev session route: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if d.Draft(SessionDev) != "" || tt.HasText("Mio 独立草稿甲") {
		t.Fatalf("Mio draft leaked into dev session: %q texts=%q", d.Draft(SessionDev), tt.Texts())
	}
	if !s2j150Role(t, tt, ui.RoleTab, "文件").Selected {
		t.Fatal("dev should start with its own files tool")
	}
	// Make this conversation tall enough to scroll, leave its own draft, then
	// switch its right-side tool to history.
	for i := 0; i < 2; i++ {
		s2j150Focus(t, tt, "消息")
		tt.Type(strings.Repeat("开发长对话现场。", 40))
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Advance(3 * time.Second)
		tt.Frame()
	}
	devMsgs := len(d.Session(SessionDev).Messages)
	if devMsgs <= 2 {
		t.Fatalf("dev long turns missing: messages=%d", devMsgs)
	}
	s2j150Focus(t, tt, "消息")
	tt.Type("开发独立草稿乙")
	if d.Draft(SessionDev) != "开发独立草稿乙" {
		t.Fatalf("dev draft=%q", d.Draft(SessionDev))
	}
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 600)
	tt.Frame()
	devScroll := w.ScrollOffset(SessionDev)
	if devScroll <= 0 {
		t.Fatalf("dev scroll offset not recorded: %v", devScroll)
	}
	histTab := s2j150Role(t, tt, ui.RoleTab, "历史")
	tt.ClickAt(histTab.Bounds.Center())
	tt.Frame()
	if d.Session(SessionDev).PaneTab != PaneHistory || !s2j150Role(t, tt, ui.RoleTab, "历史").Selected {
		t.Fatalf("dev tool=%q, want history", d.Session(SessionDev).PaneTab)
	}
	if !tt.HasText("128 条") || !tt.HasText("1–25 / 128") {
		t.Fatalf("dev history panel body missing: %q", tt.Texts())
	}
	if got := w.ScrollOffset(SessionDev); got != devScroll {
		t.Fatalf("dev tool switch changed scroll: %v -> %v", devScroll, got)
	}
	// The dev tool/draft/scroll changes never touch the Mio session.
	if d.Draft(SessionMioMain) != "Mio 独立草稿甲" || d.Session(SessionMioMain).PaneTab != PaneTerminal || w.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("dev changes touched Mio: draft=%q tool=%q scroll=%v", d.Draft(SessionMioMain), d.Session(SessionMioMain).PaneTab, w.ScrollOffset(SessionMioMain))
	}

	// Back to Mio: own draft, files tool and scroll return, with no dev draft
	// or message mixed in.
	mioRow := s2j150Role(t, tt, ui.RoleButton, "Mio")
	tt.ClickAt(mioRow.Bounds.Center())
	tt.Frame()
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain {
		t.Fatalf("back to Mio: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if d.Draft(SessionMioMain) != "Mio 独立草稿甲" || !tt.HasText("Mio 独立草稿甲") {
		t.Fatalf("Mio draft lost after switch: %q texts=%q", d.Draft(SessionMioMain), tt.Texts())
	}
	if tt.HasText("开发独立草稿乙") {
		t.Fatalf("dev draft leaked into Mio: %q", tt.Texts())
	}
	if !s2j150Role(t, tt, ui.RoleTab, "终端").Selected || d.Session(SessionMioMain).PaneTab != PaneTerminal {
		t.Fatalf("Mio tool not restored: %q", d.Session(SessionMioMain).PaneTab)
	}
	if !tt.HasText("Memory: 186.4M") {
		t.Fatalf("Mio terminal panel body missing: %q", tt.Texts())
	}
	if len(d.Session(SessionMioMain).Messages) != mioMsgs {
		t.Fatalf("Mio messages changed: %d -> %d", mioMsgs, len(d.Session(SessionMioMain).Messages))
	}
	if got := w.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Errorf("Mio scroll offset=%v, want %v", got, mioScroll)
	}

	// Back to the dev conversation: its draft, history tool and scroll stay intact.
	devRow = s2j150Role(t, tt, ui.RoleButton, "开发 · 侧栏重构")
	tt.ClickAt(devRow.Bounds.Center())
	tt.Frame()
	if a.Page() != 10 || a.CurrentSessionID() != SessionDev {
		t.Fatalf("back to dev: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if d.Draft(SessionDev) != "开发独立草稿乙" || !tt.HasText("开发独立草稿乙") {
		t.Fatalf("dev draft lost: %q", d.Draft(SessionDev))
	}
	if !s2j150Role(t, tt, ui.RoleTab, "历史").Selected || d.Session(SessionDev).PaneTab != PaneHistory {
		t.Fatalf("dev history tool not restored: %q", d.Session(SessionDev).PaneTab)
	}
	if !tt.HasText("128 条") {
		t.Fatalf("dev history panel body missing after switch back: %q", tt.Texts())
	}
	if got := w.ScrollOffset(SessionDev); got != devScroll {
		t.Errorf("dev scroll offset=%v, want %v", got, devScroll)
	}
	if len(d.Session(SessionDev).Messages) != devMsgs {
		t.Fatalf("dev messages changed: %d -> %d", devMsgs, len(d.Session(SessionDev).Messages))
	}
	if tt.HasText("Mio 独立草稿甲") {
		t.Fatalf("Mio draft leaked into dev after switch back: %q", tt.Texts())
	}

	// Restart on the same workspace with the dev session active: both sessions
	// keep their own draft, tool and scroll after the cross-process restore.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	w2 := sessionWorkspaceFor(a2)
	if a2.Page() != 10 || a2.CurrentSessionID() != SessionDev {
		t.Fatalf("restored route page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	if d2.Draft(SessionDev) != "开发独立草稿乙" || !tt2.HasText("开发独立草稿乙") {
		t.Fatalf("restored dev draft=%q texts=%q", d2.Draft(SessionDev), tt2.Texts())
	}
	if d2.Session(SessionDev).PaneTab != PaneHistory || !s2j150Role(t, tt2, ui.RoleTab, "历史").Selected {
		t.Fatalf("restored dev tool=%q", d2.Session(SessionDev).PaneTab)
	}
	if got := w2.ScrollOffset(SessionDev); got != devScroll {
		t.Errorf("restored dev scroll offset=%v, want %v", got, devScroll)
	}
	if len(d2.Session(SessionDev).Messages) != devMsgs {
		t.Errorf("restored dev messages=%d, want %d", len(d2.Session(SessionDev).Messages), devMsgs)
	}
	// Switch to Mio after restart: its own draft, files tool and scroll return.
	mioRow2 := s2j150Role(t, tt2, ui.RoleButton, "Mio")
	tt2.ClickAt(mioRow2.Bounds.Center())
	tt2.Frame()
	if a2.Page() != 1 || a2.CurrentSessionID() != SessionMioMain {
		t.Fatalf("restored switch Mio: page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	if d2.Draft(SessionMioMain) != "Mio 独立草稿甲" || !tt2.HasText("Mio 独立草稿甲") {
		t.Fatalf("restored Mio draft=%q", d2.Draft(SessionMioMain))
	}
	if d2.Session(SessionMioMain).PaneTab != PaneTerminal || !s2j150Role(t, tt2, ui.RoleTab, "终端").Selected {
		t.Fatalf("restored Mio tool=%q", d2.Session(SessionMioMain).PaneTab)
	}
	if got := w2.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Errorf("restored Mio scroll=%v, want %v", got, mioScroll)
	}
	if len(d2.Session(SessionMioMain).Messages) != mioMsgs || len(d2.Session(SessionDev).Messages) != devMsgs {
		t.Errorf("restored message counts changed: mio=%d dev=%d", len(d2.Session(SessionMioMain).Messages), len(d2.Session(SessionDev).Messages))
	}
	if tt2.HasText("开发独立草稿乙") {
		t.Fatalf("dev draft leaked into restored Mio: %q", tt2.Texts())
	}
}

// Flow 5 · 确认记忆、创建计划、执行回传：从聊天生成候选记忆，确认前不参与
// 引用，到记忆中心确认后再次提问只引用已确认记忆并保留来源与版本。记忆来源与
// 计划结果消息受业务保护。到定时页新建一次性计划并指定回传会话，推进模拟时钟
// 到点执行；结果只回传对应会话，测试内重启后记忆、候选来源、计划和执行结果
// 保留且不重复执行。
func testS2J150Flow5(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow5-memory-schedule.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	store := memoryStoreFor(a)
	sched := scheduleStoreFor(a)

	// Create a pending candidate from the station owner's chat message.
	s2j150Focus(t, tt, "消息")
	tt.Type("资料代号为蓝杉三角")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) < 4 {
		t.Fatalf("chat message/reply missing: %d", len(sess.Messages))
	}
	userMsg := sess.Messages[len(sess.Messages)-2]
	if userMsg.Origin != OriginUser || composerMessageText(userMsg) != "资料代号为蓝杉三角" {
		t.Fatalf("source chat message=%+v", userMsg)
	}
	s2j150Click(t, tt, "记入记忆："+userMsg.ID)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "生成记忆候选"); !ok {
		t.Fatalf("memory candidate dialog missing: %q", tt.Texts())
	}
	s2j150Click(t, tt, "所属项目：未指定项目")
	s2j150Click(t, tt, "RoamBlocks 工程 Bot")
	s2j150Click(t, tt, "个人")
	s2j150Click(t, tt, "生成候选")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "生成记忆候选"); ok {
		t.Fatal("memory candidate dialog remained open after save")
	}
	store = memoryStoreFor(a)
	beforeCount := store.Count()
	var cand *MemoryCandidate
	for _, c := range store.Candidates() {
		if c != nil && c.SourceMessageID == userMsg.ID {
			cand = c
		}
	}
	if cand == nil || cand.Status != p13CandPending || cand.Scope != MemoryScopePersonal || cand.ProjectID != "" {
		t.Fatalf("new chat candidate=%+v", cand)
	}
	if cand.Detail != "资料代号为蓝杉三角" || cand.SourceSessionID != SessionMioMain {
		t.Fatalf("candidate source linkage=%+v", cand)
	}
	if !tt.HasText("已生成记忆候选：资料代号为蓝杉三角") {
		t.Fatalf("candidate chat toast missing: %q", tt.Texts())
	}
	// #144 business protection: the memory source message only allows copy.
	if !chatMessageProtected(a, SessionMioMain, userMsg) || chatMessageCanEdit(a, SessionMioMain, userMsg) || chatMessageCanRegenerate(a, SessionMioMain, userMsg) || chatMessageCanRetry(a, SessionMioMain, userMsg) {
		t.Fatalf("memory source message not protected: %+v", userMsg)
	}
	sourceTextBefore := composerMessageText(userMsg)
	convMio := composerConvFor(a, 1)
	if composerEditAndResend(a, convMio, userMsg.ID, "改写记忆来源") {
		t.Fatal("memory source message allowed edit/resend")
	}
	if composerMessageText(userMsg) != sourceTextBefore {
		t.Fatal("memory source message text changed")
	}

	// Before station confirmation the pending candidate is not cited or echoed.
	s2j150Focus(t, tt, "消息")
	tt.Type("资料代号为蓝杉三角是什么")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	replyBefore := sess.Messages[len(sess.Messages)-1]
	if len(replyBefore.Citations) != 0 || strings.Contains(composerMessageText(replyBefore), "蓝杉三角") {
		t.Fatalf("unconfirmed candidate was cited: %+v text=%q", replyBefore.Citations, composerMessageText(replyBefore))
	}

	// Confirm the candidate in the memory center.
	s2j150Click(t, tt, "记忆")
	if a.Page() != 13 {
		t.Fatalf("memory center page=%d, want 13", a.Page())
	}
	if !tt.HasText("资料代号为蓝杉三角") {
		t.Fatalf("pending candidate missing in memory center: %q", tt.Texts())
	}
	s2j150Click(t, tt, "纳入记忆：资料代号为蓝杉三角")
	if cand.Status != p13CandConfirmed || cand.MemoryID == "" {
		t.Fatalf("candidate after confirm=%+v", cand)
	}
	if store.Count() != beforeCount+1 {
		t.Fatalf("memory count after confirm=%d, want %d", store.Count(), beforeCount+1)
	}
	if !tt.HasExactText("已生效记忆（19）") || !tt.HasExactText("已纳入 1 条候选记忆") {
		t.Fatalf("memory center after confirm missing count/toast: %q", tt.Texts())
	}
	confirmedID := cand.MemoryID
	confirmedMem := store.Get(confirmedID)
	if confirmedMem == nil || confirmedMem.Title != "资料代号为蓝杉三角" || confirmedMem.CurrentVersion() != 1 {
		t.Fatalf("confirmed memory=%+v", confirmedMem)
	}
	if confirmedMem.SourceMessageID != userMsg.ID || confirmedMem.SourceSessionID != SessionMioMain {
		t.Fatalf("confirmed memory source linkage=%+v", confirmedMem)
	}
	if !tt.HasText("版本 v1") {
		t.Fatalf("memory detail missing v1: %q", tt.Texts())
	}

	// Back to chat: the same question now cites the confirmed memory with source.
	s2j150ClickRole(t, tt, ui.RoleButton, "对话")
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain {
		t.Fatalf("back to Mio: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	s2j150Focus(t, tt, "消息")
	tt.Type("资料代号为蓝杉三角是什么")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	replyAfter := sess.Messages[len(sess.Messages)-1]
	if len(replyAfter.Citations) != 1 || replyAfter.Citations[0].MemoryID != confirmedID {
		t.Fatalf("confirmed memory citation=%+v, want only %q", replyAfter.Citations, confirmedID)
	}
	textAfter := composerMessageText(replyAfter)
	if !strings.Contains(textAfter, "《资料代号为蓝杉三角》v1") || !strings.Contains(textAfter, "未确认的候选记忆不参与引用") {
		t.Fatalf("cited reply text=%q", textAfter)
	}
	chatScrollToBottom(tt)
	if !s2j150HasTextContaining(tt, "引用记忆") || !s2j150HasTextContaining(tt, "来源：站长 · Mio 主对话") || !s2j150HasTextContaining(tt, "查看引用：资料代号为蓝杉三角 v1") {
		t.Fatalf("citation source UI missing: %q", tt.Texts())
	}
	// Citation opens the selected memory, and the source action returns to the
	// original station owner message.
	s2j150Click(t, tt, "查看引用：资料代号为蓝杉三角 v1")
	if a.Page() != 13 || p13StateFor(a).selected.Peek() != confirmedID {
		t.Fatalf("citation opened page=%d selected=%q, want 13/%q", a.Page(), p13StateFor(a).selected.Peek(), confirmedID)
	}
	if !tt.HasText("记忆详情") || !tt.HasText("资料代号为蓝杉三角") {
		t.Fatalf("memory detail missing after citation jump: %q", tt.Texts())
	}
	s2j150Click(t, tt, "查看记忆来源：资料代号为蓝杉三角")
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("memory source jump page=%d session=%q", a.Page(), d.SessionID)
	}
	if got := memoryFocusSignal(a).Peek(); got != userMsg.ID {
		t.Fatalf("memory source focus=%q, want %q", got, userMsg.ID)
	}
	if !tt.HasExactText("记忆来源") {
		t.Fatalf("memory source badge missing: %q", tt.Texts())
	}

	// Create a one-shot schedule from the schedule page and choose the Bot chat.
	s2j150Click(t, tt, "定时")
	if a.Page() != 6 {
		t.Fatalf("schedule page=%d, want 6", a.Page())
	}
	botMsgsBefore := len(d.Session(SessionBotMain).Messages)
	mioMsgsBefore := len(d.Session(SessionMioMain).Messages)
	s2j150Click(t, tt, "新建计划")
	s2j150Focus(t, tt, "计划名称")
	tt.Type("一次性巡检")
	s2j150Click(t, tt, "一次性")
	if _, ok := tt.AccessByRole(ui.RoleTextField, "执行时间"); !ok {
		t.Fatalf("one-shot time input missing: %q", tt.Texts())
	}
	schedChooseSession(t, tt, "RoamBlocks 工程 Bot · 主聊")
	s2j150Click(t, tt, "创建计划")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Fatal("schedule dialog remained open after create")
	}
	for _, want := range []string{"4 项", "一次性巡检", "一次性", "等待首次运行", "下次 今天 10:30 · 一次性", "已新建 1 项计划"} {
		if !tt.HasExactText(want) {
			t.Fatalf("new schedule missing %q: %q", want, tt.Texts())
		}
	}
	if got := s2j150ScheduleCount(a, SessionBotMain, "一次性巡检"); got != 0 {
		t.Fatalf("schedule created sent a message too early: %d", got)
	}
	if len(sched.Plans) != 4 {
		t.Fatalf("schedule plans=%d, want 4", len(sched.Plans))
	}

	// Advance the simulated clock to run the one-shot schedule once.
	s2j150Click(t, tt, "推进到下次")
	for _, want := range []string{"模拟 12-31 10:30", "今天 10:30 · 通过", "已完成", "通过 · 模拟执行"} {
		if !tt.HasExactText(want) {
			t.Fatalf("schedule run missing %q: %q", want, tt.Texts())
		}
	}
	if got := s2j150ScheduleCount(a, SessionBotMain, "一次性巡检"); got != 1 {
		t.Fatalf("Bot session result messages=%d, want 1", got)
	}
	if got := s2j150ScheduleCount(a, SessionMioMain, "一次性巡检"); got != 0 {
		t.Fatalf("schedule result leaked to Mio main: %d", got)
	}
	if len(d.Session(SessionBotMain).Messages) != botMsgsBefore+1 {
		t.Fatalf("Bot messages=%d, want %d", len(d.Session(SessionBotMain).Messages), botMsgsBefore+1)
	}
	if len(d.Session(SessionMioMain).Messages) != mioMsgsBefore {
		t.Fatalf("Mio messages changed by Bot schedule: %d -> %d", mioMsgsBefore, len(d.Session(SessionMioMain).Messages))
	}
	schedMsg := d.Session(SessionBotMain).Messages[botMsgsBefore]
	if schedMsg == nil || schedMsg.Kind != MessageKindScheduleResult || !chatMessageProtected(a, SessionBotMain, schedMsg) ||
		chatMessageCanEdit(a, SessionBotMain, schedMsg) || chatMessageCanRegenerate(a, SessionBotMain, schedMsg) || chatMessageCanRetry(a, SessionBotMain, schedMsg) {
		t.Fatalf("schedule result message not protected: %+v", schedMsg)
	}
	schedBefore := composerMessageText(schedMsg)
	if composerEditAndResend(a, composerConvFor(a, 5), schedMsg.ID, "改写计划结果") || composerRegenerateMessage(a, composerConvFor(a, 5), schedMsg) {
		t.Fatal("schedule result message allowed ordinary chat operations")
	}
	if composerMessageText(schedMsg) != schedBefore {
		t.Fatal("schedule result message text changed")
	}
	// The completed one-shot cannot be run again immediately.
	if btn, ok := tt.AccessByRole(ui.RoleButton, "立即模拟执行：一次性巡检"); !ok || !btn.Disabled {
		t.Fatalf("completed one-shot run button should be disabled: %+v ok=%v", btn, ok)
	}

	// Restart in the same test process on the same workspace: memory, candidate
	// source linkage, plan and its single result remain.
	botAfter := len(d.Session(SessionBotMain).Messages)
	mioAfter := len(d.Session(SessionMioMain).Messages)
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	if a2.Page() != 6 {
		t.Fatalf("restored route page=%d, want 6", a2.Page())
	}
	for _, want := range []string{"一次性巡检", "已完成", "今天 10:30 · 通过", "模拟 12-31 10:30"} {
		if !tt2.HasExactText(want) {
			t.Fatalf("restored schedule missing %q: %q", want, tt2.Texts())
		}
	}
	if len(d2.Session(SessionBotMain).Messages) != botAfter || len(d2.Session(SessionMioMain).Messages) != mioAfter {
		t.Fatalf("restart replayed schedule results: bot %d/%d mio %d/%d", len(d2.Session(SessionBotMain).Messages), botAfter, len(d2.Session(SessionMioMain).Messages), mioAfter)
	}
	if got := s2j150ScheduleCount(a2, SessionBotMain, "一次性巡检"); got != 1 {
		t.Fatalf("restored Bot result messages=%d, want 1", got)
	}
	if got := s2j150ScheduleCount(a2, SessionMioMain, "一次性巡检"); got != 0 {
		t.Fatalf("restored Mio got schedule result: %d", got)
	}
	store2 := memoryStoreFor(a2)
	if c := store2.Candidate(cand.ID); c == nil || c.Status != p13CandConfirmed || c.MemoryID != confirmedID || c.SourceMessageID != userMsg.ID {
		t.Fatalf("restored candidate=%+v, want confirmed %q from %s", c, confirmedID, userMsg.ID)
	}
	restoredMem := store2.Get(confirmedID)
	if restoredMem == nil || store2.Count() != beforeCount+1 {
		t.Fatalf("restored memory count=%d, want %d", store2.Count(), beforeCount+1)
	}
	if restoredMem.SourceMessageID != userMsg.ID || restoredMem.SourceSessionID != SessionMioMain {
		t.Fatalf("restored memory source linkage=%+v", restoredMem)
	}
	if runs := scheduleStoreFor(a2).Runs; len(runs) == 0 {
		t.Fatal("restored schedule runs missing")
	}
	// Open the memory center after restart and verify the confirmed memory shows.
	s2j150Click(t, tt2, "记忆")
	if !tt2.HasExactText("已生效记忆（19）") {
		t.Fatalf("restored memory center count missing: %q", tt2.Texts())
	}
	if c := memoryStoreFor(a2).Candidate(cand.ID); c != nil && c.Status != p13CandConfirmed {
		t.Fatalf("candidate state changed after opening center: %+v", c)
	}
}

func s2j150ScheduleCount(a *App, sessionID, part string) int {
	sess := a.Demo().Session(sessionID)
	if sess == nil {
		return 0
	}
	n := 0
	for _, m := range sess.Messages {
		if m != nil && strings.Contains(composerMessageText(m), part) {
			n++
		}
	}
	return n
}

// Flow 6 · 模型配置到会话覆盖和预算提醒：在设置页依次配置全局默认、项目角色
// 覆盖和单会话模型，新增并切换本地模拟供应商，设置月度预算与提醒阈值；核对
// 继承顺序、只改目标会话、审查模型独立、超支阻断后台且凭据不落盘，重启恢复。
func testS2J150Flow6(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow6-models-budget.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	const w, h float32 = 1440, 900

	// Global default on page 07.
	s2j150Click(t, tt, "设置")
	if a.Page() != 7 {
		t.Fatalf("settings page=%d, want 7", a.Page())
	}
	s2j150Click(t, tt, "日常主聊模型")
	s2j150Click(t, tt, "GPT-5")
	if got := d.GlobalRole(RoleMain); got.Model != "GPT-5" {
		t.Fatalf("global main model=%+v, want GPT-5", got)
	}
	globalReviewerBefore := d.GlobalRole(RoleReviewer)
	globalPlannerBefore := d.GlobalRole(RolePlanner)

	// Project scope overrides: project main and independent reviewer.
	s2j150Click(t, tt, "RoamBlocks")
	s2j150Click(t, tt, "日常主聊模型")
	s2j150Click(t, tt, "Claude Opus 4")
	s2j150Click(t, tt, "独立审查模型")
	s2j150Click(t, tt, "Claude Haiku 4")
	if got, _ := d.ProjectRole(ContactBotID, RoleMain); got.Model != "Claude Opus 4" {
		t.Fatalf("project main override=%+v", got)
	}
	if got, _ := d.ProjectRole(ContactBotID, RoleReviewer); got.Model != "Claude Haiku 4" {
		t.Fatalf("project reviewer override=%+v", got)
	}
	if !d.ProjectRoleOverridden(ContactBotID, RoleReviewer) || !d.ProjectRoleOverridden(ContactBotID, RoleMain) {
		t.Fatal("project overrides not recorded")
	}
	if got := d.GlobalRole(RoleMain); got.Model != "GPT-5" {
		t.Fatalf("project edit changed global main: %+v", got)
	}
	if got := d.GlobalRole(RoleReviewer); got != globalReviewerBefore {
		t.Fatalf("project reviewer changed global reviewer: %+v vs %+v", got, globalReviewerBefore)
	}
	if got := d.GlobalRole(RolePlanner); got != globalPlannerBefore {
		t.Fatalf("project edit changed global planner: %+v", got)
	}

	// Single-session override on the Mio main conversation composer.
	s2j150ClickRole(t, tt, ui.RoleButton, "对话")
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain {
		t.Fatalf("back to Mio: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	if cfg, _ := d.ResolveSessionModel(SessionMioMain); cfg.Model != "GPT-5" {
		t.Fatalf("Mio initial model=%+v, want global main GPT-5 inherited", cfg)
	}
	s2j150Click(t, tt, "模型：GPT-5")
	s2j150Click(t, tt, "Claude Haiku 4")
	if cfg, src := d.ResolveSessionModel(SessionMioMain); cfg.Model != "Claude Haiku 4" || src != ModelSourceSession {
		t.Fatalf("Mio session override=%+v source=%q", cfg, src)
	}
	if !tt.HasText("模型：Claude Haiku 4") {
		t.Fatalf("Mio composer did not follow session override: %q", tt.Texts())
	}
	// Other sessions/roles are untouched: project main session inherits project
	// main override, planner keeps project/global role, reviewer override stands.
	if cfg, src := d.ResolveSessionModel(SessionBotMain); cfg.Model != "Claude Opus 4" {
		t.Fatalf("project main session model=%+v source=%q, want project Opus", cfg, src)
	}
	if cfg, _ := d.ResolveSessionModel(SessionCoord); cfg.Model == "Claude Haiku 4" {
		t.Fatalf("planner session unexpectedly followed Mio override: %+v", cfg)
	}
	if got, _ := d.ProjectRole(ContactBotID, RoleReviewer); got.Model != "Claude Haiku 4" {
		t.Fatalf("reviewer role changed by session override: %+v", got)
	}

	// Add a local simulated provider on page 15 and switch only Mio to it.
	s2j150Click(t, tt, "设置")
	s2j150ClickRole(t, tt, ui.RoleButton, "模型供应商")
	if a.Page() != 15 {
		t.Fatalf("provider page=%d, want 15", a.Page())
	}
	s2j150ScrollClick(t, tt, "添加供应商", w, h)
	s2j150Focus(t, tt, "供应商名称")
	tt.Type("本地模型")
	s2j150Focus(t, tt, "接入地址")
	tt.Type("http://127.0.0.1:9000/v1")
	s2j150Focus(t, tt, "默认模型")
	tt.Type("本地模型 A / 本地模型 B")
	s2j150Focus(t, tt, "API Key")
	tt.Type("submit-secret-150")
	s2j150Click(t, tt, "添加")
	if got := len(d.ModelProviders()); got != 4 {
		t.Fatalf("providers=%d, want 4", got)
	}
	if !d.ModelAvailable("本地模型 A") || !d.ModelAvailable("本地模型 B") {
		t.Fatalf("provider models missing: %v", d.ModelCatalog())
	}
	foundProvider := false
	for _, p := range d.ModelProviders() {
		if p.Name == "本地模型" {
			foundProvider = true
			if !p.KeySet {
				t.Errorf("new provider KeySet=false: %+v", p)
			}
		}
	}
	if !foundProvider {
		t.Fatal("new provider missing from list")
	}
	// Switch only the Mio session to a model from the new provider.
	s2j150ClickRole(t, tt, ui.RoleButton, "对话")
	if a.Page() != 1 {
		t.Fatalf("back to Mio from provider page: %d", a.Page())
	}
	s2j150Click(t, tt, "模型：Claude Haiku 4")
	s2j150Click(t, tt, "本地模型 A")
	if cfg, src := d.ResolveSessionModel(SessionMioMain); cfg.Model != "本地模型 A" || src != ModelSourceSession {
		t.Fatalf("Mio after provider switch=%+v source=%q", cfg, src)
	}
	if !tt.HasText("模型：本地模型 A") {
		t.Fatalf("composer missing new provider model: %q", tt.Texts())
	}
	if cfg, _ := d.ResolveSessionModel(SessionBotMain); cfg.Model != "Claude Opus 4" {
		t.Fatalf("Bot session changed by provider switch: %+v", cfg)
	}

	// Budget: 80% threshold reminder, then over-budget background handling.
	s2j150Click(t, tt, "设置")
	s2j150ClickRole(t, tt, ui.RoleButton, "用量与预算")
	if a.Page() != 15 {
		t.Fatalf("budget page=%d, want 15", a.Page())
	}
	s2j150ScrollReplace(t, tt, "月度预算（Token）", "15000000", w, h)
	s2j150ScrollClick(t, tt, "保存月度预算", w, h)
	if got := d.MonthlyBudgetTokens(); got != 15_000_000 {
		t.Fatalf("saved monthly budget=%d", got)
	}
	for _, want := range []string{"已保存月度预算：15M tokens", "84% · 12.6M / 15M tokens"} {
		if !s2j150HasTextContaining(tt, want) {
			t.Fatalf("80%% budget text missing %q: %q", want, tt.Texts())
		}
	}
	if rem := d.UsageReminder(); !strings.Contains(rem.Text, "84%") || !strings.Contains(rem.Text, "15M") {
		t.Fatalf("80%% reminder=%+v", rem)
	}
	if d.MonthlyBudgetStatus().Held {
		t.Fatal("80% threshold should remind, not hold")
	}
	// Over budget: background blocked, manual still allowed, reminder stays.
	s2j150ScrollReplace(t, tt, "月度预算（Token）", "10000000", w, h)
	s2j150ScrollClick(t, tt, "保存月度预算", w, h)
	if got := d.MonthlyBudgetTokens(); got != 10_000_000 {
		t.Fatalf("saved over budget=%d", got)
	}
	for _, want := range []string{"已保存月度预算：10M tokens", "126% · 12.6M / 10M tokens", "本月用量已超出预算：12.6M / 10M tokens，后台请求将被暂停"} {
		if !s2j150HasTextContaining(tt, want) {
			t.Fatalf("over budget text missing %q: %q", want, tt.Texts())
		}
	}
	if rem := d.UsageReminder(); !strings.Contains(rem.Text, "已超出预算") {
		t.Fatalf("over budget reminder=%+v", rem)
	}
	bg := d.CheckUsageBudget(UsageGateInput{
		RequestID: "flow6-bg-check", SessionID: SessionMioMain, ProjectID: ContactBotID,
		Role: RoleExecutor, Phase: UsagePhaseExecution, Background: true,
	})
	if bg.Allowed || !strings.Contains(bg.Reason, "月度预算已超出上限") {
		t.Fatalf("background decision should be blocked: %+v", bg)
	}
	manual := d.CheckUsageBudget(UsageGateInput{
		RequestID: "flow6-manual-check", SessionID: SessionMioMain,
		Role: RoleMain, Phase: UsagePhaseChat, Background: false, Manual: true,
	})
	if !manual.Allowed {
		t.Fatalf("manual chat should stay allowed over budget: %+v", manual)
	}

	// Save the workspace and verify no credential was written.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	raw := wsTestReadBytes(t, path)
	if strings.Contains(string(raw), "submit-secret-150") {
		t.Fatal("workspace file persisted simulated API key")
	}
	if a2.Page() != 7 {
		t.Fatalf("restored settings route page=%d, want 7", a2.Page())
	}
	if got := d2.GlobalRole(RoleMain); got.Model != "GPT-5" {
		t.Fatalf("restored global main=%+v", got)
	}
	if got, _ := d2.ProjectRole(ContactBotID, RoleMain); got.Model != "Claude Opus 4" {
		t.Fatalf("restored project main=%+v", got)
	}
	if got, _ := d2.ProjectRole(ContactBotID, RoleReviewer); got.Model != "Claude Haiku 4" {
		t.Fatalf("restored project reviewer=%+v", got)
	}
	if cfg, src := d2.ResolveSessionModel(SessionMioMain); cfg.Model != "本地模型 A" || src != ModelSourceSession {
		t.Fatalf("restored Mio override=%+v source=%q", cfg, src)
	}
	if cfg, _ := d2.ResolveSessionModel(SessionBotMain); cfg.Model != "Claude Opus 4" {
		t.Fatalf("restored Bot session=%+v", cfg)
	}
	if !d2.ModelAvailable("本地模型 A") || !d2.ModelAvailable("本地模型 B") {
		t.Fatalf("restored catalog missing provider models: %v", d2.ModelCatalog())
	}
	for _, p := range d2.ModelProviders() {
		if p.Name == "本地模型" && !p.KeySet {
			t.Errorf("restored provider lost KeySet: %+v", p)
		}
	}
	if d2.MonthlyBudgetTokens() != 10_000_000 {
		t.Fatalf("restored monthly budget=%d", d2.MonthlyBudgetTokens())
	}
	if rem := d2.UsageReminder(); !strings.Contains(rem.Text, "已超出预算") {
		t.Fatalf("restored reminder=%+v", rem)
	}
	// Settings page and composer show the restored configuration.
	s2j150Click(t, tt2, "RoamBlocks")
	if !tt2.HasText("Claude Opus 4") || !tt2.HasText("Claude Haiku 4") {
		t.Fatalf("restored page 07 missing overrides: %q", tt2.Texts())
	}
	s2j150ClickRole(t, tt2, ui.RoleButton, "模型供应商")
	s2j150ScrollClick(t, tt2, "用量与预算", w, h) // already on page 15; stays there
	if !s2j150HasTextContaining(tt2, "126% · 12.6M / 10M tokens") {
		t.Fatalf("restored page 15 missing over budget: %q", tt2.Texts())
	}
	s2j150ClickRole(t, tt2, ui.RoleButton, "对话")
	if a2.Page() != 1 || !tt2.HasText("模型：本地模型 A") {
		t.Fatalf("restored Mio composer model missing: page=%d %q", a2.Page(), tt2.Texts())
	}
	if cfg, _ := d2.ResolveSessionModel(SessionBotMain); cfg.Model != "Claude Opus 4" {
		t.Fatalf("restored switch changed Bot model: %+v", cfg)
	}
}

func s2j150ClickRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) {
	t.Helper()
	info := s2j150Role(t, tt, role, name)
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
}

func s2j150ScrollClick(t *testing.T, tt *ui.Tester, label string, w, h float32) {
	t.Helper()
	for i := 0; i < 60; i++ {
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 220)
		tt.Frame()
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("scroll click %q: %v", label, err)
	}
	tt.Frame()
}

func s2j150ScrollFocus(t *testing.T, tt *ui.Tester, label string, w, h float32) {
	t.Helper()
	for i := 0; i < 60; i++ {
		if err := tt.Focus(label); err == nil {
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 220)
		tt.Frame()
	}
	if err := tt.Focus(label); err != nil {
		t.Fatalf("scroll focus %q: %v", label, err)
	}
	tt.Frame()
}

func s2j150ScrollReplace(t *testing.T, tt *ui.Tester, label, value string, w, h float32) {
	t.Helper()
	s2j150ScrollFocus(t, tt, label, w, h)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if value != "" {
		tt.Type(value)
	}
	tt.Frame()
}

// Flow 8 · 审批模拟升级失败与回退不丢现场：从通知中心定位待审批并批准模拟
// 热更新，先模拟失败核对版本与快照保持不变，测试内重启后重试成功更新版本，
// 再从新快照回退到上一版本；全程不丢当前会话草稿、右栏工具、滚动位置和任务
// 记录，命令面板与通知中心状态一致。
func testS2J150Flow8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow8-update-rollback.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt
	w := sessionWorkspaceFor(a)

	// Build a live scene before approval: Mio long chat, scroll, draft, files tool,
	// plus another session's draft.
	s2j150Focus(t, tt, "消息")
	tt.Type(strings.Repeat("审批现场长对话。", 40))
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	s2j150Focus(t, tt, "消息")
	tt.Type("审批现场主聊草稿")
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 600)
	tt.Frame()
	mioScroll := w.ScrollOffset(SessionMioMain)
	if mioScroll <= 0 {
		t.Fatalf("Mio scene scroll not recorded: %v", mioScroll)
	}
	fileTab := s2j150Role(t, tt, ui.RoleTab, "文件")
	tt.ClickAt(fileTab.Bounds.Center())
	tt.Frame()
	if d.Session(SessionMioMain).PaneTab != PaneFiles {
		t.Fatalf("Mio scene tool=%q", d.Session(SessionMioMain).PaneTab)
	}
	mioMsgs := len(d.Session(SessionMioMain).Messages)
	botMsgs := len(d.Session(SessionBotMain).Messages)

	// Locate the pending approval from the notification center (ordinary entry).
	s2j150Click(t, tt, "通知")
	if !tt.HasText("通知中心") || !tt.HasText("待审批：正式环境热更新") {
		t.Fatalf("notification panel missing approval: %q", tt.Texts())
	}
	s2j150NotifClick(t, tt, "定位来源：待审批：正式环境热更新", 1440, 900)
	tt.Frame()
	if a.Page() != 14 || d.Nav != NavUpdate || notificationCenterFor(a).IsOpen() {
		t.Fatalf("approval notification locate: page=%d nav=%q open=%v", a.Page(), d.Nav, notificationCenterFor(a).IsOpen())
	}
	if got := p14StateFor(a).focusApprovalID.Peek(); got != UpdateApprovalID {
		t.Fatalf("located approval focus=%q, want %q", got, UpdateApprovalID)
	}
	approveBtn := s2j150Role(t, tt, ui.RoleButton, "批准 #14 正式环境热更新")
	if approveBtn.Bounds.W <= 0 || approveBtn.Bounds.H <= 0 || approveBtn.Bounds.X < 0 || approveBtn.Bounds.Y < 0 || approveBtn.Bounds.X+approveBtn.Bounds.W > 1440.5 || approveBtn.Bounds.Y+approveBtn.Bounds.H > 900.5 {
		t.Fatalf("located approval button not visible: %+v", approveBtn.Bounds)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("initial update state=%+v", d.Update)
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("initial update state=%+v", d.Update)
	}
	s2j150Click(t, tt, "模拟失败")
	s2j150Click(t, tt, "批准 #14 正式环境热更新")
	if d.UpdateFlowState().Phase != UpdateFlowRunning || d.Update.CurrentVersion != "v0.3.16" {
		t.Fatalf("approved running state=%+v version=%q", d.UpdateFlowState(), d.Update.CurrentVersion)
	}
	if !tt.HasText("模拟执行中 · 正在模拟应用 v0.3.17") {
		t.Fatalf("running copy missing: %q", tt.Texts())
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if d.UpdateFlowState().Phase != UpdateFlowFailed {
		t.Fatalf("failure phase=%+v, want failed", d.UpdateFlowState())
	}
	if d.Update.CurrentVersion != "v0.3.16" || len(d.Update.Snapshots) != 3 {
		t.Fatalf("failed update changed version/snapshots: %+v", d.Update)
	}
	if !tt.HasText("模拟执行失败 · 版本保持 v0.3.16") || !tt.HasText("重试 #14 模拟热更新") {
		t.Fatalf("failure copy missing: %q", tt.Texts())
	}
	// Failure never forces rollback and keeps the live scene.
	if d.Draft(SessionMioMain) != "审批现场主聊草稿" || d.Session(SessionMioMain).PaneTab != PaneFiles || w.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("failure lost scene: draft=%q tool=%q scroll=%v", d.Draft(SessionMioMain), d.Session(SessionMioMain).PaneTab, w.ScrollOffset(SessionMioMain))
	}
	task14 := d.Task("#14")
	if task14 == nil || s2j150TimelineCount(task14, "模拟热更新失败，版本保持 v0.3.16") != 1 {
		t.Fatalf("task #14 failure timeline=%+v", task14)
	}
	// The command palette entry shows the same failed update status.
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.Page() != 14 {
		t.Fatalf("palette changed page to %d", a.Page())
	}
	if !tt.HasText("v0.3.17 更新失败") && !s2j150HasTextContaining(tt, "版本保持 v0.3.16") {
		t.Fatalf("palette update toast missing failure state: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.Page() != 14 {
		t.Fatalf("Esc changed page to %d", a.Page())
	}
	// Notification center reflects the same simulated failure result.
	s2j150Click(t, tt, "通知")
	if !tt.HasText("模拟热更新失败") || !s2j150HasTextContaining(tt, "版本保持 v0.3.16") {
		t.Fatalf("notification failure result missing: %q", tt.Texts())
	}
	s2j150Click(t, tt, "关闭通知")

	// Restart in the same test process on the same workspace: failed approval state and scene survive.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	w2 := sessionWorkspaceFor(a2)
	if a2.Page() != 14 {
		t.Fatalf("restored route page=%d, want 14", a2.Page())
	}
	if d2.UpdateFlowState().Phase != UpdateFlowFailed || d2.Update.CurrentVersion != "v0.3.16" || len(d2.Update.Snapshots) != 3 {
		t.Fatalf("restored failure state=%+v update=%+v", d2.UpdateFlowState(), d2.Update)
	}
	if !tt2.HasText("模拟执行失败 · 版本保持 v0.3.16") || !tt2.HasText("重试 #14 模拟热更新") {
		t.Fatalf("restored failure UI missing: %q", tt2.Texts())
	}
	if d2.Draft(SessionMioMain) != "审批现场主聊草稿" || d2.Session(SessionMioMain).PaneTab != PaneFiles || w2.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("restored scene lost: draft=%q tool=%q scroll=%v", d2.Draft(SessionMioMain), d2.Session(SessionMioMain).PaneTab, w2.ScrollOffset(SessionMioMain))
	}
	if len(d2.Session(SessionMioMain).Messages) != mioMsgs || len(d2.Session(SessionBotMain).Messages) != botMsgs {
		t.Fatal("restored messages changed")
	}

	// Retry as simulated success: version and snapshot update only now.
	s2j150Click(t, tt2, "模拟成功")
	s2j150Click(t, tt2, "重试 #14 模拟热更新")
	if d2.UpdateFlowState().Phase != UpdateFlowRunning {
		t.Fatalf("retry phase=%+v, want running", d2.UpdateFlowState())
	}
	tt2.Advance(700 * time.Millisecond)
	tt2.Frame()
	if d2.UpdateFlowState().Phase != UpdateFlowSucceeded {
		t.Fatalf("retry phase=%+v, want succeeded", d2.UpdateFlowState())
	}
	if d2.Update.CurrentVersion != "v0.3.17" || d2.Snapshot("v0.3.17").State != SnapshotCurrent {
		t.Fatalf("success version/snapshots=%+v", d2.Update)
	}
	if !tt2.HasText("模拟执行成功 · 当前运行 v0.3.17，v0.3.16 可回退") {
		t.Fatalf("success copy missing: %q", tt2.Texts())
	}
	// Scene still intact after success.
	if d2.Draft(SessionMioMain) != "审批现场主聊草稿" || d2.Session(SessionMioMain).PaneTab != PaneFiles || w2.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("success lost scene: draft=%q tool=%q scroll=%v", d2.Draft(SessionMioMain), d2.Session(SessionMioMain).PaneTab, w2.ScrollOffset(SessionMioMain))
	}

	// Roll back to the previous snapshot and keep the scene.
	s2j150Click(t, tt2, "回退到此版本 v0.3.16")
	s2j150Click(t, tt2, "确认回退 v0.3.16")
	if d2.Update.CurrentVersion != "v0.3.16" || d2.Snapshot("v0.3.17").State != SnapshotRollback {
		t.Fatalf("rollback state=%+v", d2.Update)
	}
	if !tt2.HasText("v0.3.16 已回退运行") || !tt2.HasText("已回退 · 当前运行 v0.3.16（本地模拟）") {
		t.Fatalf("rollback copy missing: %q", tt2.Texts())
	}
	if d2.Draft(SessionMioMain) != "审批现场主聊草稿" || d2.Session(SessionMioMain).PaneTab != PaneFiles || w2.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("rollback lost scene: draft=%q tool=%q scroll=%v", d2.Draft(SessionMioMain), d2.Session(SessionMioMain).PaneTab, w2.ScrollOffset(SessionMioMain))
	}
	task14 = d2.Task("#14")
	if task14 == nil {
		t.Fatal("restored task #14 missing")
	}
	for _, text := range []string{
		"模拟热更新失败，版本保持 v0.3.16",
		"模拟热更新成功：已更新到 v0.3.17",
		"回退到 v0.3.16（本地模拟）",
	} {
		if got := s2j150TimelineCount(task14, text); got != 1 {
			t.Errorf("task #14 timeline event %q count=%d, want 1: %+v", text, got, task14.Timeline)
		}
	}

	// Open task #14 detail through the command palette to confirm the task record.
	tt2.MoveTo(ui.Point{X: 0, Y: 0})
	tt2.Key(ui.Cmd, ui.KeyK)
	tt2.Frame()
	tt2.Type("#14")
	tt2.Frame()
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if a2.Page() != 11 || d2.ActiveTask() == nil || d2.ActiveTask().ID != "#14" {
		t.Fatalf("palette open task #14: page=%d active=%+v", a2.Page(), d2.ActiveTask())
	}
	if !tt2.HasText("导航焦点与热更新") {
		t.Fatalf("task #14 detail missing content: %q", tt2.Texts())
	}

	// Return to Mio: draft, files tool and scroll survive; final restart keeps
	// rolled back state and scene.
	s2j150ClickRole(t, tt2, ui.RoleButton, "对话")
	if a2.Page() != 1 || a2.CurrentSessionID() != SessionMioMain {
		t.Fatalf("return to Mio: page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	if !tt2.HasText("审批现场主聊草稿") || d2.Session(SessionMioMain).PaneTab != PaneFiles || !s2j150Role(t, tt2, ui.RoleTab, "文件").Selected {
		t.Fatalf("returned Mio scene missing: tool=%q texts=%q", d2.Session(SessionMioMain).PaneTab, tt2.Texts())
	}
	if got := w2.ScrollOffset(SessionMioMain); got != mioScroll {
		t.Fatalf("returned Mio scroll=%v, want %v", got, mioScroll)
	}
	r3 := r2.restart(t, path, 1440, 900)
	a3, d3, tt3 := r3.a, r3.a.Demo(), r3.tt
	w3 := sessionWorkspaceFor(a3)
	if a3.Page() != 1 || a3.CurrentSessionID() != SessionMioMain {
		t.Fatalf("final restored route page=%d session=%q", a3.Page(), a3.CurrentSessionID())
	}
	if d3.Update.CurrentVersion != "v0.3.16" || d3.Snapshot("v0.3.17").State != SnapshotRollback {
		t.Fatalf("final restored update=%+v", d3.Update)
	}
	if d3.Draft(SessionMioMain) != "审批现场主聊草稿" || d3.Session(SessionMioMain).PaneTab != PaneFiles || w3.ScrollOffset(SessionMioMain) != mioScroll {
		t.Fatalf("final restored scene lost: draft=%q tool=%q scroll=%v", d3.Draft(SessionMioMain), d3.Session(SessionMioMain).PaneTab, w3.ScrollOffset(SessionMioMain))
	}
	if !tt3.HasText("审批现场主聊草稿") || !s2j150Role(t, tt3, ui.RoleTab, "文件").Selected {
		t.Fatalf("final restored Mio UI missing scene: %q", tt3.Texts())
	}
	task14 = d3.Task("#14")
	if task14 == nil {
		t.Fatal("final restored task #14 missing")
	}
	for _, text := range []string{
		"模拟热更新失败，版本保持 v0.3.16",
		"模拟热更新成功：已更新到 v0.3.17",
		"回退到 v0.3.16（本地模拟）",
	} {
		if got := s2j150TimelineCount(task14, text); got != 1 {
			t.Errorf("final restored task #14 timeline %q count=%d", text, got)
		}
	}
	s2j150ClickRole(t, tt3, ui.RoleButton, "版本更新")
	if !tt3.HasText("v0.3.16 已回退运行") || !tt3.HasText("已回退 · 当前运行 v0.3.16（本地模拟）") {
		t.Fatalf("final restored update UI missing rollback state: %q", tt3.Texts())
	}
}

func s2j150TimelineCount(task *Task, text string) int {
	if task == nil {
		return 0
	}
	n := 0
	for _, ev := range task.Timeline {
		if ev.Text == text {
			n++
		}
	}
	return n
}

// TestSecondStageJourney150Capture writes the issue #150 native screenshot when
// MIO_CAPTURE_150 names the output path. It plays the real user path on a fresh
// in-memory client at 1440x900 (normal page-1 launch, explicit delegate, start
// and submit, open the linked dev session files Diff, review return, rework
// second submit, re-review pass, criteria, accept) and renders the done round
// 2 task detail with synthetic local data only. It never touches workspace files.
func TestSecondStageJourney150Capture(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_150")
	if out == "" {
		t.Skip("set MIO_CAPTURE_150=<path.png> to write the issue #150 screenshot")
	}
	a := NewApp()
	d := a.Demo()
	a.startAt(defaultPage)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Now: s2j150Now()})
	defer tt.Close()
	tt.Frame()
	scene := delegateSceneFor(a)

	// Explicit delegate from the normal Mio entry.
	s2j150Focus(t, tt, "消息")
	tt.Type("整理工作区 Diff 与审查返工")
	s2j150Click(t, tt, "交办任务")
	s2j150Click(t, tt, "选择项目 RoamBlocks 工程 Bot")
	s2j150Click(t, tt, "确认交办")
	task := d.Task("#22")
	if task == nil {
		t.Fatalf("capture delegate task missing: %+v", d.Tasks)
	}
	execID := task.SessionID
	s2j150Click(t, tt, "打开交办任务 #22")
	s2j150Click(t, tt, "开始执行")
	s2j150Click(t, tt, "模拟提交")
	rec := d.ExecutionRecord("#22", 1)
	if rec == nil || len(rec.Files) == 0 {
		t.Fatal("capture round 1 evidence missing")
	}
	simPath := rec.Files[0].Path
	info := s2j150Role(t, tt, ui.RoleButton, "打开关联会话 "+d.Task("#22").RelatedLabel)
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	fileRow := s2j150Role(t, tt, ui.RoleButton, simPath)
	tt.ClickAt(fileRow.Bounds.Center())
	tt.Frame()
	s2j150Click(t, tt, "打开任务 #22")
	s2j150Click(t, tt, "审查退回")
	s2j150Replace(t, tt, "审查意见", "请补充窄窗 Diff 证据")
	s2j150Click(t, tt, "确认审查退回")
	s2j150Click(t, tt, "模拟提交")
	s2j150Click(t, tt, "复审通过")
	for _, cr := range d.Task("#22").Criteria {
		s2j150Click(t, tt, cr.Text)
	}
	s2j150Click(t, tt, "验收结案")
	s2j150Replace(t, tt, "验收意见", "复审通过，准予结案")
	s2j150Click(t, tt, "确认结案")
	if d.Task("#22").Status != TaskDone || d.Task("#22").Round != 2 {
		t.Fatalf("capture final task=%+v", d.Task("#22"))
	}
	if d.Task("#22").SessionID != execID {
		t.Fatalf("capture session changed: %q != %q", d.Task("#22").SessionID, execID)
	}
	if got := len(scene.ReportsForTask("#22")); got < 5 {
		t.Fatalf("capture reports=%d", got)
	}
	tt.Frame()
	if !tt.HasExactText("已完成 · 第 2 轮") || !tt.HasText("整理工作区 Diff 与审查返工") {
		t.Fatalf("capture detail state missing: %q", tt.Texts())
	}
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("capture size = %v", img.Rect)
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture dir: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
}

// Flow 7 · 断线保留草稿、重连去重：先交办任务保留任务回报消息，模拟断线时
// 通知中心显示连接异常且任务通知可见。输入并重复发送时草稿与附件保留，测试内
// 重启后读回离线状态、失败开关和待重试请求，重连先失败一次再重试恢复并清除
// 连接异常通知，任务消息仍可见，同一次请求只产生一条消息和一条模拟回复，并
// 核对结构化消息附件与合成附件芯片显示。
func testS2J150Flow7(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow7-offline-dedupe.json")
	r := s2j150Launch(t, path, 1440, 900)
	a, d, tt := r.a, r.a.Demo(), r.tt

	// Leave an unrelated session draft to prove isolation.
	s2j150Click(t, tt, "RoamBlocks 工程 Bot")
	if a.CurrentSessionID() != SessionBotMain {
		t.Fatalf("open bot draft session=%q", a.CurrentSessionID())
	}
	s2j150Focus(t, tt, "消息")
	tt.Type("其它会话旁路草稿")
	if d.Draft(SessionBotMain) != "其它会话旁路草稿" {
		t.Fatalf("bot draft=%q", d.Draft(SessionBotMain))
	}
	s2j150ClickRole(t, tt, ui.RoleButton, "Mio")
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain {
		t.Fatalf("back to Mio: page=%d session=%q", a.Page(), a.CurrentSessionID())
	}

	// Create one delegated task so task progress messages exist before offline
	// and remain visible through pending recovery.
	s2j150Focus(t, tt, "消息")
	tt.Type("离线期间保留任务消息")
	s2j150Click(t, tt, "交办任务")
	s2j150Click(t, tt, "选择项目 RoamBlocks 工程 Bot")
	s2j150Click(t, tt, "确认交办")
	task := d.Task("#22")
	if task == nil || task.Status != TaskQueued {
		t.Fatalf("offline scenario task missing: %+v", task)
	}
	scene := delegateSceneFor(a)
	s2j150Click(t, tt, "后台推进一轮")
	s2j150Click(t, tt, "关闭")
	if d.Task("#22").Status != TaskReviewing {
		t.Fatalf("offline scenario task status=%s", d.Task("#22").Status)
	}
	reports := scene.ReportsForTask("#22")
	if len(reports) != 3 {
		t.Fatalf("offline scenario task reports=%d, want 3", len(reports))
	}
	taskReportText := reports[len(reports)-1].Text
	seed := len(d.Session(SessionMioMain).Messages)
	botMsgs := len(d.Session(SessionBotMain).Messages)

	// Offline: type, attach, try Enter twice and Send once; nothing is sent.
	s2j150Click(t, tt, connectionStateOnlineLabel)
	s2j150Click(t, tt, "模拟断线")
	conn := connectionStoreFor(a)
	if conn.Online() {
		t.Fatal("simulated offline did not take effect")
	}
	// Notification center shows the offline anomaly and the task result remains visible.
	s2j150Click(t, tt, "通知")
	if !tt.HasText("模拟连接已断开") || !tt.HasText("任务 #22") {
		t.Fatalf("offline notification panel missing anomaly/task: %q", tt.Texts())
	}
	s2j150Click(t, tt, "关闭通知")
	if notificationCenterFor(a).IsOpen() {
		t.Fatal("notification panel did not close")
	}
	if field, ok := tt.AccessByRole(ui.RoleTextField, "消息"); !ok || field.Placeholder != connectionOfflinePlaceholder {
		t.Fatalf("offline placeholder mismatch: %+v ok=%v", field, ok)
	}
	s2j150Focus(t, tt, "消息")
	tt.Type("同一次请求的离线草稿")
	s2j150Click(t, tt, "添加附件")
	s2j150Click(t, tt, "guard.log")
	if !tt.HasText("移除附件 guard.log") {
		t.Fatalf("attachment chip missing: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	s2j150Click(t, tt, "发送")
	if len(d.Session(SessionMioMain).Messages) != seed {
		t.Fatalf("offline attempts sent messages: %d -> %d", seed, len(d.Session(SessionMioMain).Messages))
	}
	if d.Draft(SessionMioMain) != "同一次请求的离线草稿" || !tt.HasText("移除附件 guard.log") {
		t.Fatalf("offline draft/attachment lost: draft=%q texts=%q", d.Draft(SessionMioMain), tt.Texts())
	}
	pending := conn.RequestByID("req-1")
	if pending == nil || pending.Status != connectionReqPending || pending.SessionID != SessionMioMain {
		t.Fatalf("offline pending request=%+v", pending)
	}
	reqID := pending.ID
	// Ask for one failed reconnect, then flush while offline and restart.
	s2j150Click(t, tt, connectionStateOfflineLabel)
	s2j150Click(t, tt, "下次重连失败（模拟）")
	if !conn.FailNext {
		t.Fatal("FailNext not set")
	}
	if err := r.st.Flush(); err != nil {
		t.Fatalf("flush offline workspace: %v", err)
	}
	doc := wsTestReadDoc(t, path)
	extRaw := doc.Extensions[connectionExtKey]
	if len(extRaw) == 0 {
		t.Fatal("connection extension not saved")
	}
	if strings.Contains(string(extRaw), "同一次请求的离线草稿") {
		t.Fatal("connection extension saved draft plaintext")
	}

	// Restart on the same workspace: offline state, pending request, draft,
	// attachment and unrelated session stay intact.
	r2 := r.restart(t, path, 1440, 900)
	a2, d2, tt2 := r2.a, r2.a.Demo(), r2.tt
	if a2.Page() != 1 || a2.CurrentSessionID() != SessionMioMain {
		t.Fatalf("restored route page=%d session=%q", a2.Page(), a2.CurrentSessionID())
	}
	conn2 := connectionStoreFor(a2)
	if conn2.Online() || !conn2.FailNext {
		t.Fatalf("restored connection state=%q failNext=%v", conn2.State, conn2.FailNext)
	}
	restoredPending := conn2.RequestByID(reqID)
	if restoredPending == nil || restoredPending.Status != connectionReqPending || restoredPending.SessionID != SessionMioMain {
		t.Fatalf("restored pending request=%+v", restoredPending)
	}
	if d2.Draft(SessionMioMain) != "同一次请求的离线草稿" || !tt2.HasText("同一次请求的离线草稿") || !tt2.HasText("移除附件 guard.log") {
		t.Fatalf("restored draft/attachment missing: draft=%q texts=%q", d2.Draft(SessionMioMain), tt2.Texts())
	}
	if len(d2.Session(SessionMioMain).Messages) != seed || len(d2.Session(SessionBotMain).Messages) != botMsgs {
		t.Fatal("restart changed message counts while offline")
	}
	if d2.Draft(SessionBotMain) != "其它会话旁路草稿" {
		t.Fatalf("restored unrelated draft=%q", d2.Draft(SessionBotMain))
	}
	// Restored offline state keeps the anomaly and task messages visible.
	s2j150Click(t, tt2, "通知")
	if !tt2.HasText("模拟连接已断开") || !tt2.HasText("任务 #22") {
		t.Fatalf("restored offline notification panel missing anomaly/task: %q", tt2.Texts())
	}
	s2j150Click(t, tt2, "关闭通知")

	// First reconnect fails once and keeps everything; retry recovers.
	s2j150Click(t, tt2, p17ReconnectLabel)
	if conn2.State != connectionFailed {
		t.Fatalf("first reconnect state=%q, want failed", conn2.State)
	}
	s2j150Click(t, tt2, "通知")
	if !tt2.HasText("模拟重连失败") || !tt2.HasText("任务 #22") {
		t.Fatalf("failed reconnect notification panel missing anomaly/task: %q", tt2.Texts())
	}
	s2j150Click(t, tt2, "关闭通知")
	if !tt2.HasText(connectionFailedBannerText) || !tt2.HasText(connectionRetryLabel) {
		t.Fatalf("failed reconnect banner missing: %q", tt2.Texts())
	}
	if d2.Draft(SessionMioMain) != "同一次请求的离线草稿" || !tt2.HasText("移除附件 guard.log") {
		t.Fatal("failed reconnect dropped draft or attachment")
	}
	if req := conn2.RequestByID(reqID); req == nil || req.Status != connectionReqPending {
		t.Fatalf("failed reconnect changed pending request: %+v", req)
	}
	s2j150Click(t, tt2, connectionRetryLabel)
	if !conn2.Online() || tt2.HasText(connectionFailedBannerText) {
		t.Fatal("reconnect retry did not restore online")
	}
	if d2.Draft(SessionMioMain) != "同一次请求的离线草稿" || !tt2.HasText("移除附件 guard.log") {
		t.Fatal("reconnect recovery dropped draft or attachment")
	}
	// Recovery clears the connection anomaly notifications while task results stay.
	s2j150Click(t, tt2, "通知")
	if tt2.HasText("模拟连接已断开") || tt2.HasText("模拟重连失败") {
		t.Fatalf("recovered notification panel still shows connection anomaly: %q", tt2.Texts())
	}
	if !tt2.HasText("任务 #22") {
		t.Fatalf("task notification disappeared after recovery: %q", tt2.Texts())
	}
	s2j150Click(t, tt2, "关闭通知")

	// Resend the same pending request once: one user message, one reply, and
	// duplicate Enter during generation adds nothing.
	s2j150Focus(t, tt2, "消息")
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if len(d2.Session(SessionMioMain).Messages) != seed+2 {
		t.Fatalf("reconnect send messages=%d, want %d", len(d2.Session(SessionMioMain).Messages), seed+2)
	}
	sent := d2.Session(SessionMioMain).Messages[seed]
	if sent.Origin != OriginUser || composerMessageText(sent) != "同一次请求的离线草稿\n附件：guard.log" {
		t.Fatalf("sent message=%+v text=%q", sent, composerMessageText(sent))
	}
	if len(sent.Attachments) != 1 || sent.Attachments[0].Name != "guard.log" {
		t.Fatalf("sent structured attachments=%+v, want guard.log", sent.Attachments)
	}
	if len(sessionWorkspaceFor(a2).Attachments(SessionMioMain)) != 0 {
		t.Fatalf("pending attachments not cleared: %+v", sessionWorkspaceFor(a2).Attachments(SessionMioMain))
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if len(d2.Session(SessionMioMain).Messages) != seed+2 {
		t.Fatalf("duplicate enter appended messages: %d", len(d2.Session(SessionMioMain).Messages))
	}
	if d2.Draft(SessionMioMain) != "" || tt2.HasText("移除附件 guard.log") {
		t.Fatal("draft or attachment remained after successful send")
	}
	tt2.Advance(3 * time.Second)
	tt2.Frame()
	reply := d2.Session(SessionMioMain).Messages[seed+1]
	if reply.Origin != OriginMock || len(d2.Session(SessionMioMain).Messages) != seed+2 {
		t.Fatalf("reply=%+v total=%d", reply, len(d2.Session(SessionMioMain).Messages))
	}
	chatScrollToBottom(tt2)
	if !tt2.HasExactText("合成附件：guard.log") || tt2.HasExactText("附件：guard.log") {
		t.Fatalf("attachment chip rendering wrong: %q", tt2.Texts())
	}
	if !s2j150HasTextContaining(tt2, "本地模拟回复（Mio）") {
		t.Fatalf("scenario reply rendering missing: %q", tt2.Texts())
	}
	if conn2.RequestByID(reqID) != nil {
		t.Fatalf("request not cleaned after completion: %+v", conn2.RequestByID(reqID))
	}
	if len(d2.Session(SessionBotMain).Messages) != botMsgs || d2.Draft(SessionBotMain) != "其它会话旁路草稿" {
		t.Fatalf("other session affected: msgs=%d draft=%q", len(d2.Session(SessionBotMain).Messages), d2.Draft(SessionBotMain))
	}
	// Task state, task report message and the right-panel task entry stay visible.
	if got := d2.Task("#22"); got == nil || got.Status != TaskReviewing {
		t.Fatalf("offline recovery changed task #22: %+v", got)
	}
	if !sessionHasMessageText(d2.Session(SessionMioMain), taskReportText) {
		t.Fatal("task #22 report message missing after recovery")
	}
	if !tt2.HasText("打开交办任务 #22") || !s2j150HasTextContaining(tt2, "离线期间保留任务消息") {
		t.Fatalf("task message UI missing after recovery: %q", tt2.Texts())
	}
	chatScrollToBottom(tt2)
	if !s2j150HasTextContaining(tt2, "同一次请求的离线草稿") {
		t.Fatalf("sent message not visible after reconnect: %q", tt2.Texts())
	}
}

func sessionHasMessageText(sess *Session, want string) bool {
	if sess == nil {
		return false
	}
	for _, m := range sess.Messages {
		if m != nil && composerMessageText(m) == want {
			return true
		}
	}
	return false
}

func s2j150NotifClick(t *testing.T, tt *ui.Tester, label string, w, h float32) {
	t.Helper()
	var last error
	for i := 0; i < 30; i++ {
		tt.Frame()
		if err := tt.Click(label); err == nil {
			tt.Frame()
			return
		} else {
			last = err
		}
		tt.Scroll(ui.Point{X: w - 36, Y: h / 2}, 0, 140)
	}
	t.Fatalf("notification click %q: %v; texts %q", label, last, tt.Texts())
}

func s2j150BringIntoView(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	chat, ok := tt.AccessNamed("对话消息")
	if !ok {
		t.Fatalf("conversation scroll missing: %q", tt.Texts())
	}
	center := ui.Point{X: chat.Bounds.X + chat.Bounds.W/2, Y: chat.Bounds.Y + chat.Bounds.H/2}
	var lastErr error
	for i := 0; i < 24; i++ {
		if err := tt.Click(label); err == nil {
			return
		} else {
			lastErr = err
		}
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("missing %q: %q", label, tt.Texts())
		}
		top := chat.Bounds.Y + 8
		dy := info.Bounds.Y - (chat.Bounds.Y + 80)
		if info.Bounds.Y >= top {
			dy = info.Bounds.Y - (chat.Bounds.Y + chat.Bounds.H - 100)
		}
		if dy > -8 && dy < 8 {
			dy = 60
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
		tt.Frame()
	}
	t.Fatalf("could not bring %q into view: %v; texts %q", label, lastErr, tt.Texts())
}

func s2j150CheckDelegateReports(t *testing.T, a *App, d *Demo, scene *DelegateScene, taskID string, want int) {
	t.Helper()
	reports := scene.ReportsForTask(taskID)
	if len(reports) != want {
		t.Fatalf("reports for %s=%d, want %d", taskID, len(reports), want)
	}
	seen := map[string]bool{}
	for _, rep := range reports {
		if rep == nil || rep.ID == "" || rep.Text == "" || rep.DedupeKey == "" || seen[rep.DedupeKey] {
			t.Fatalf("invalid or duplicate report: %+v", rep)
		}
		seen[rep.DedupeKey] = true
		for sid, mid := range rep.MessageIDs {
			msg, _ := chatFindMessage(d.Session(sid), mid)
			if msg == nil || composerMessageText(msg) != rep.Text {
				t.Fatalf("report %s message in %s missing or changed: %+v", rep.ID, sid, msg)
			}
			if !chatMessageProtected(a, sid, msg) || chatMessageCanEdit(a, sid, msg) || chatMessageCanRegenerate(a, sid, msg) || chatMessageCanRetry(a, sid, msg) {
				t.Fatalf("report %s message in %s lost business protection: %+v", rep.ID, sid, msg)
			}
		}
	}
}

func ordinaryUserAfterRestart(d *Demo) *Message {
	if d == nil {
		return nil
	}
	sess := d.Session(SessionMioMain)
	if sess == nil {
		return nil
	}
	for _, m := range sess.Messages {
		if m != nil && m.Origin == OriginUser && strings.Contains(composerMessageText(m), "今天先聊界面动效") {
			return m
		}
	}
	return nil
}
