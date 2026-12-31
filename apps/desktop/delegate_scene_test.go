package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func delegateSessionTexts(d *Demo, sessionID string) []string {
	sess := d.Session(sessionID)
	if sess == nil {
		return nil
	}
	out := make([]string, 0, len(sess.Messages))
	for _, m := range sess.Messages {
		if m == nil {
			continue
		}
		out = append(out, composerMessageText(m))
	}
	return out
}

func delegateCountContaining(d *Demo, sessionID, part string) int {
	n := 0
	for _, text := range delegateSessionTexts(d, sessionID) {
		if strings.Contains(text, part) {
			n++
		}
	}
	return n
}

func delegateMessageTextByID(d *Demo, sessionID, messageID string) (string, bool) {
	sess := d.Session(sessionID)
	if sess == nil || messageID == "" {
		return "", false
	}
	for _, m := range sess.Messages {
		if m != nil && m.ID == messageID {
			return composerMessageText(m), true
		}
	}
	return "", false
}

func delegateReportByKind(t *testing.T, s *DelegateScene, taskID, kind string, round int) *DelegateReport {
	t.Helper()
	var found *DelegateReport
	for _, r := range s.ReportsForTask(taskID) {
		if r == nil || r.Kind != kind {
			continue
		}
		if round > 0 && r.Round != round {
			continue
		}
		found = r
	}
	if found == nil {
		t.Fatalf("找不到任务 %s 第 %d 轮的 %s 回报；现有 %d 条", taskID, round, kind, len(s.ReportsForTask(taskID)))
	}
	return found
}

func delegateAssertReportDelivered(t *testing.T, d *Demo, report *DelegateReport) {
	t.Helper()
	if report == nil {
		t.Fatal("回报为空")
	}
	if strings.TrimSpace(report.Text) == "" {
		t.Fatalf("回报 %s 文本为空", report.ID)
	}
	if len(report.MessageIDs) == 0 {
		t.Fatalf("回报 %s 没有投递到任何会话", report.ID)
	}
	for _, sessionID := range report.DeliveredSessions {
		msgID := report.MessageIDs[sessionID]
		text, ok := delegateMessageTextByID(d, sessionID, msgID)
		if !ok {
			t.Fatalf("回报 %s 的会话 %s 找不到消息 %q", report.ID, sessionID, msgID)
		}
		if text != report.Text {
			t.Fatalf("回报 %s 在会话 %s 的文本不一致：%q != %q", report.ID, sessionID, text, report.Text)
		}
	}
	mioText, mioOK := delegateMessageTextByID(d, SessionMioMain, report.MessageIDs[SessionMioMain])
	if !mioOK {
		t.Fatalf("回报 %s 未投递到 Mio 主会话", report.ID)
	}
	if botID := report.BotSessionID; botID != "" {
		botText, botOK := delegateMessageTextByID(d, botID, report.MessageIDs[botID])
		if !botOK {
			t.Fatalf("回报 %s 未投递到项目 Bot 主会话 %s", report.ID, botID)
		}
		if botText != mioText {
			t.Fatalf("回报 %s 在 Mio 与项目 Bot 的进度文本不一致", report.ID)
		}
	}
	if !strings.Contains(report.Text, "本地模拟") {
		t.Fatalf("回报 %s 未明确说明是本地模拟：%q", report.ID, report.Text)
	}
}

func TestDelegateParseExplicitAndOrdinaryNoTask(t *testing.T) {
	positive := []struct {
		text     string
		title    string
		criteria []string
	}{
		{"/交办：修复登录按钮", "修复登录按钮", nil},
		{"/交办:修复登录按钮", "修复登录按钮", nil},
		{"/交办 修复登录按钮", "修复登录按钮", nil},
		{"/delegate 修复登录", "修复登录", nil},
		{"交办：修复登录", "修复登录", nil},
		{"交办:修复登录", "修复登录", nil},
		{"请交办：修复登录", "修复登录", nil},
		{"/交办 修复登录按钮\n- 通过测试\n验收：无溢出", "修复登录按钮", []string{"通过测试", "无溢出"}},
	}
	for _, c := range positive {
		intent, ok := ParseDelegateText(c.text)
		if !ok {
			t.Errorf("ParseDelegateText(%q) 应识别为显式交办", c.text)
			continue
		}
		if intent.Title != c.title {
			t.Errorf("ParseDelegateText(%q) 标题 = %q，期望 %q", c.text, intent.Title, c.title)
		}
		if len(intent.Criteria) != len(c.criteria) {
			t.Errorf("ParseDelegateText(%q) 标准 = %v，期望 %v", c.text, intent.Criteria, c.criteria)
			continue
		}
		for i := range c.criteria {
			if intent.Criteria[i] != c.criteria[i] {
				t.Errorf("ParseDelegateText(%q) 标准[%d] = %q，期望 %q", c.text, i, intent.Criteria[i], c.criteria[i])
			}
		}
	}
	ordinary := []string{
		"", "今天进度怎么样", "这个交办一下吧", "帮我看看侧栏", "/交办", "交办：", "/交办修复登录",
	}
	for _, text := range ordinary {
		if _, ok := ParseDelegateText(text); ok {
			t.Errorf("ParseDelegateText(%q) 不应识别为显式交办", text)
		}
	}

	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	beforeTasks := len(d.Tasks)
	beforeSessions := len(d.Sessions)
	mioCount := len(d.Session(SessionMioMain).Messages)
	for _, text := range []string{"今天进度怎么样", "这个交办一下吧"} {
		reply := s.ChatTurnForProject(SessionMioMain, text, ContactBotID)
		if reply.Explicit || reply.Task != nil || reply.Created {
			t.Fatalf("普通聊天 %q 不应交办：%+v", text, reply)
		}
		if !strings.Contains(reply.Reply, "普通聊天") || !strings.Contains(reply.Reply, "本地模拟") {
			t.Fatalf("普通聊天回复 %q 应明确本地模拟且不建单", reply.Reply)
		}
	}
	if len(d.Tasks) != beforeTasks || len(d.Sessions) != beforeSessions || len(s.Bindings) != 0 || len(s.Reports) != 0 {
		t.Fatalf("普通聊天改变了任务/会话/派单状态：tasks %d->%d sessions %d->%d bindings %d reports %d",
			beforeTasks, len(d.Tasks), beforeSessions, len(d.Sessions), len(s.Bindings), len(s.Reports))
	}
	if len(d.Session(SessionMioMain).Messages) != mioCount {
		t.Fatalf("普通聊天不应追加交办消息")
	}

	// Mio 主会话未明确选择项目时不悄悄派给首个项目。
	noProject := s.ChatTurn(SessionMioMain, "/交办：修复登录")
	if noProject.Task != nil || noProject.Created {
		t.Fatalf("Mio 主会话缺少项目选择时不应建单：%+v", noProject)
	}
	if !strings.Contains(noProject.Reply, "选择目标项目") {
		t.Fatalf("缺少项目选择的提示 = %q", noProject.Reply)
	}
	if len(d.Tasks) != beforeTasks || len(s.Bindings) != 0 {
		t.Fatalf("缺少项目选择时创建了任务或绑定")
	}

	// 明确项目后的显式交办：建单、绑定当前对话、统筹安排独立执行会话。
	reply := s.ChatTurnForProject(SessionMioMain, "/交办：修复登录按钮\n- 通过 go test", ContactBotID)
	if !reply.Explicit || !reply.Created || reply.Task == nil || reply.Binding == nil {
		t.Fatalf("显式交办应创建任务：%+v", reply)
	}
	task := reply.Task
	binding := reply.Binding
	if task.Status != TaskQueued || task.Round != 1 {
		t.Fatalf("新交办任务 = %s 第 %d 轮，期望排队中第 1 轮", task.Status, task.Round)
	}
	if task.OwnerID != ContactBotID || task.Owner != "RoamBlocks 工程 Bot" {
		t.Fatalf("任务负责人 = %q/%q", task.OwnerID, task.Owner)
	}
	if len(task.Criteria) != 1 || task.Criteria[0].Text != "通过 go test" || task.Criteria[0].Done {
		t.Fatalf("任务验收标准 = %+v", task.Criteria)
	}
	exec := d.Session(task.SessionID)
	if exec == nil || exec.Role != RoleExecutor || exec.ContactID != ContactBotID {
		t.Fatalf("独立执行会话 = %+v", exec)
	}
	if exec.ParentID != SessionCoord {
		t.Fatalf("独立执行会话挂靠 = %q，期望统筹 %q", exec.ParentID, SessionCoord)
	}
	if binding.ProjectID != ContactBotID || binding.SourceSessionID != SessionMioMain ||
		binding.ExecSessionID != exec.ID || binding.CoordinatorSessionID != SessionCoord ||
		binding.SourceMessageID == "" || binding.Title != "修复登录按钮" {
		t.Fatalf("交办绑定 = %+v", binding)
	}
	msgText, ok := delegateMessageTextByID(d, SessionMioMain, binding.SourceMessageID)
	if !ok || msgText != "/交办：修复登录按钮\n- 通过 go test" {
		t.Fatalf("来源消息 = %q ok=%v", msgText, ok)
	}
	if !strings.Contains(reply.Reply, task.ID) || !strings.Contains(reply.Reply, "未验收不结案") {
		t.Fatalf("交办回复 = %q", reply.Reply)
	}
	foundEvent := false
	for _, ev := range task.Timeline {
		if strings.Contains(ev.Text, "从对话") && strings.Contains(ev.Text, exec.Title) {
			foundEvent = true
		}
	}
	if !foundEvent {
		t.Fatalf("任务时间线缺少来源与独立会话记录：%+v", task.Timeline)
	}
	reports := s.ReportsForTask(task.ID)
	if len(reports) != 1 || reports[0].Kind != DelegateReportDispatched {
		t.Fatalf("派单回报 = %+v", reports)
	}
	delegateAssertReportDelivered(t, d, reports[0])
	if !strings.Contains(reports[0].Text, task.ID) || !strings.Contains(reports[0].Text, "修复登录按钮") {
		t.Fatalf("派单回报文本 = %q", reports[0].Text)
	}
}

func TestDelegateDedupeSameOperationAndNewInstruction(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)

	// 同一条来源消息重复 / 双击不重复建单、不重复追加消息。
	if !d.SetDraft(SessionMioMain, "/交办：修复导出") || !d.SendDraft(SessionMioMain) {
		t.Fatal("发送来源消息失败")
	}
	msgs := d.Session(SessionMioMain).Messages
	firstMsgID := msgs[len(msgs)-1].ID
	beforeTasks := len(d.Tasks)
	first, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, MessageID: firstMsgID})
	if err != nil || !first.Created || first.Task == nil {
		t.Fatalf("首次交办失败：%+v err=%v", first, err)
	}
	firstCountMain := len(d.Session(SessionMioMain).Messages)
	firstSessions := len(d.Sessions)
	second, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, MessageID: firstMsgID})
	if err != nil || second.Created || !second.Deduped || second.Task == nil {
		t.Fatalf("重复消息交办应去重：%+v err=%v", second, err)
	}
	if second.Task.ID != first.Task.ID {
		t.Fatalf("重复消息命中任务 %s，期望 %s", second.Task.ID, first.Task.ID)
	}
	if len(d.Tasks) != beforeTasks+1 || len(d.Sessions) != firstSessions {
		t.Fatalf("重复消息创建了多余任务/会话：tasks %d sessions %d", len(d.Tasks), len(d.Sessions))
	}
	if len(d.Session(SessionMioMain).Messages) != firstCountMain {
		t.Fatalf("重复消息交办追加了额外消息")
	}
	if len(s.ReportsForTask(first.Task.ID)) != 1 {
		t.Fatalf("重复消息交办产生了重复回报")
	}

	// 相同请求键双击（即使未传来源消息编号）也不重复建单。
	keyTasks := len(d.Tasks)
	keyFirst, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：整理按钮", RequestKey: "dbl-1"})
	if err != nil || !keyFirst.Created {
		t.Fatalf("请求键首次交办失败：%+v err=%v", keyFirst, err)
	}
	keyMsgCount := len(d.Session(SessionMioMain).Messages)
	keySecond, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：整理按钮", RequestKey: "dbl-1"})
	if err != nil || keySecond.Created || !keySecond.Deduped || keySecond.Task.ID != keyFirst.Task.ID {
		t.Fatalf("请求键重复交办应去重：%+v err=%v", keySecond, err)
	}
	if len(d.Tasks) != keyTasks+1 {
		t.Fatalf("请求键重复创建了多余任务")
	}
	if len(d.Session(SessionMioMain).Messages) != keyMsgCount {
		t.Fatalf("请求键重复追加了额外消息")
	}

	// 相同文本的另一条消息是指令，应创建新任务。
	if !d.SetDraft(SessionMioMain, "/交办：修复导出") || !d.SendDraft(SessionMioMain) {
		t.Fatal("发送第二条同文指令失败")
	}
	msgs = d.Session(SessionMioMain).Messages
	secondMsgID := msgs[len(msgs)-1].ID
	if secondMsgID == firstMsgID {
		t.Fatal("第二条消息编号未新增")
	}
	third, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, MessageID: secondMsgID})
	if err != nil || !third.Created || third.Task == nil {
		t.Fatalf("同文新指令应创建新任务：%+v err=%v", third, err)
	}
	if third.Task.ID == first.Task.ID {
		t.Fatalf("同文新指令命中旧任务 %s", third.Task.ID)
	}

	// ChatTurn 对同一来源消息的重试不重复，另一条消息可新建。
	if !d.SetDraft(SessionMioMain, "交办：再次整理") || !d.SendDraft(SessionMioMain) {
		t.Fatal("发送 ChatTurn 来源消息失败")
	}
	turnFirst := s.ChatTurnForProject(SessionMioMain, "交办：再次整理", ContactBotID)
	if !turnFirst.Created || turnFirst.Task == nil {
		t.Fatalf("ChatTurn 首次交办失败：%+v", turnFirst)
	}
	tasksAfterTurn := len(d.Tasks)
	turnRetry := s.ChatTurnForProject(SessionMioMain, "交办：再次整理", ContactBotID)
	if turnRetry.Created || !turnRetry.Deduped || turnRetry.Task == nil || turnRetry.Task.ID != turnFirst.Task.ID {
		t.Fatalf("ChatTurn 重试应去重：%+v", turnRetry)
	}
	if len(d.Tasks) != tasksAfterTurn {
		t.Fatalf("ChatTurn 重试创建了多余任务")
	}
}

func TestDelegateBackgroundProgressTraceAndAcceptance(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)

	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID:  SessionMioMain,
		ProjectID:  ContactBotID,
		Text:       "交办：侧栏溢出检查\n- 通过 1440×900 检查\n- 通过 390×844 检查",
		RequestKey: "progress-1",
	})
	if err != nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !strings.Contains(res.Task.Criteria[0].Text, "1440") || strings.Contains(res.Task.Criteria[1].Text, "站长验收") {
		t.Fatalf("显式验收标准被改动：%+v", res.Task.Criteria)
	}

	if !d.SetDraft(SessionMioMain, "继续主聊草稿") {
		t.Fatal("设置主聊草稿失败")
	}
	mainBefore := d.Session(SessionMioMain)
	if mainBefore.Running {
		t.Fatal("Mio 主会话默认不应在生成中")
	}
	if !s.StartDelegatedTask(taskID) {
		t.Fatal("开始交办任务失败")
	}
	if d.Task(taskID).Status != TaskDoing {
		t.Fatalf("开始后状态 = %s", d.Task(taskID).Status)
	}
	if d.Session(SessionMioMain).Running {
		t.Fatal("后台开始执行不应占用主会话生成状态")
	}
	if d.Draft(SessionMioMain) != "继续主聊草稿" {
		t.Fatalf("后台推进清空了主聊草稿：%q", d.Draft(SessionMioMain))
	}
	started := delegateReportByKind(t, s, taskID, DelegateReportStarted, 1)
	delegateAssertReportDelivered(t, d, started)

	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("模拟推进失败")
	}
	task := d.Task(taskID)
	if task.Status != TaskReviewing {
		t.Fatalf("推进后状态 = %s，期望待审查", task.Status)
	}
	rec := d.CurrentExecution(taskID)
	if rec == nil || len(rec.Checks) != 3 || len(rec.Files) != 2 || len(rec.Commits) != 1 {
		t.Fatalf("模拟执行记录 = %+v", rec)
	}
	submitted := delegateReportByKind(t, s, taskID, DelegateReportSubmitted, 1)
	delegateAssertReportDelivered(t, d, submitted)
	if !strings.Contains(submitted.Text, "检查 3/3") || !strings.Contains(submitted.Text, "验收 0/2") {
		t.Fatalf("提交回报文本 = %q", submitted.Text)
	}

	// 重复后台推进幂等，不追加事件。
	reportsBefore := len(s.ReportsForTask(taskID))
	mainCount := len(d.Session(SessionMioMain).Messages)
	botCount := len(d.Session(SessionBotMain).Messages)
	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("待审查状态重复推进应幂等成功")
	}
	if len(s.ReportsForTask(taskID)) != reportsBefore || len(d.Session(SessionMioMain).Messages) != mainCount || len(d.Session(SessionBotMain).Messages) != botCount {
		t.Fatal("重复推进产生了重复回报或消息")
	}

	// 后台推进期间主聊可继续发送消息，普通聊天不建单。
	if !d.SetDraft(SessionMioMain, "后台在跑，我先聊别的") || !d.SendDraft(SessionMioMain) {
		t.Fatal("主聊继续发送失败")
	}
	if d.AppendMockReply(SessionMioMain, "本地模拟回复：主聊继续。") == nil {
		t.Fatal("主聊模拟回复失败")
	}
	if d.Task(taskID).Status != TaskReviewing {
		t.Fatalf("主聊继续影响了任务状态：%s", d.Task(taskID).Status)
	}
	tasksBefore := len(d.Tasks)
	ordinary := s.ChatTurnForProject(SessionMioMain, "任务进度怎么样了", ContactBotID)
	if ordinary.Task != nil || ordinary.Created || len(d.Tasks) != tasksBefore {
		t.Fatalf("后台任务存在时普通聊天仍不应建单：%+v", ordinary)
	}

	// 独立审查通过：停在待验收，未验收不结案。
	if !s.ReviewDelegatedTaskRound(taskID, 1, true, "检查通过") {
		t.Fatal("独立审查通过失败")
	}
	if d.Task(taskID).Status != TaskAwaitingAcceptance {
		t.Fatalf("审查通过后状态 = %s，期望待验收", d.Task(taskID).Status)
	}
	awaiting := delegateReportByKind(t, s, taskID, DelegateReportAwaitingAcceptance, 1)
	delegateAssertReportDelivered(t, d, awaiting)
	if !strings.Contains(awaiting.Text, "待站长验收") || !strings.Contains(awaiting.Text, "尚未结案") {
		t.Fatalf("待验收回报文本 = %q", awaiting.Text)
	}

	// 验收标准未勾选时严格验收被阻止，不产生结案回报。
	acceptReportsBefore := len(s.ReportsForTask(taskID))
	if s.AcceptDelegatedTask(taskID, "") || d.AcceptTask(taskID, "") {
		t.Fatal("验收标准未满足时不应结案")
	}
	if d.Task(taskID).Status != TaskAwaitingAcceptance {
		t.Fatalf("被阻止的验收改变了状态：%s", d.Task(taskID).Status)
	}
	if len(s.ReportsForTask(taskID)) != acceptReportsBefore {
		t.Fatal("被阻止的验收产生了结案回报")
	}
	if state := d.TaskAcceptance(taskID); state.Ready {
		t.Fatalf("验收条件不应就绪：%+v", state)
	}
	for i := range d.Task(taskID).Criteria {
		if !d.SetCriterion(taskID, i, true) {
			t.Fatalf("勾选验收标准 %d 失败", i)
		}
	}
	if !s.AcceptDelegatedTask(taskID, "验收通过") {
		t.Fatal("满足条件后验收结案失败")
	}
	if d.Task(taskID).Status != TaskDone {
		t.Fatalf("结案后状态 = %s", d.Task(taskID).Status)
	}
	accepted := delegateReportByKind(t, s, taskID, DelegateReportAccepted, 1)
	delegateAssertReportDelivered(t, d, accepted)
	if !strings.Contains(accepted.Text, "验收 2/2") {
		t.Fatalf("结案回报文本 = %q", accepted.Text)
	}

	// 重复结案与同步不重复追加。
	counts := len(s.ReportsForTask(taskID))
	if s.SyncTaskProgress(taskID) || len(s.ReportsForTask(taskID)) != counts {
		t.Fatal("终态同步不应追加重复回报")
	}

	// 统一进度与下游读取接口。
	progress, ok := a.TaskProgress(taskID)
	if !ok {
		t.Fatal("读取任务进度失败")
	}
	if progress.ProjectID != ContactBotID || progress.SourceSessionID != SessionMioMain ||
		progress.ExecSessionID != res.Binding.ExecSessionID || progress.CoordinatorSessionID != SessionCoord ||
		progress.Round != 1 || progress.Accepted != true || !progress.ReviewPassed ||
		progress.CriteriaDone != 2 || progress.CriteriaTotal != 2 ||
		progress.ChecksPassed != 3 || progress.ChecksTotal != 3 ||
		progress.FilesChanged != 2 || progress.Commits != 1 {
		t.Fatalf("任务进度快照 = %+v", progress)
	}
	if !strings.Contains(progress.Summary, "验收 2/2") || !strings.Contains(progress.Summary, "检查 3/3") {
		t.Fatalf("进度摘要 = %q", progress.Summary)
	}
	if got := d.TaskProjectID(taskID); got != ContactBotID {
		t.Fatalf("TaskProjectID = %q，期望 %q", got, ContactBotID)
	}
	if b, ok := a.TaskBinding(taskID); !ok || b.ID != res.Binding.ID {
		t.Fatalf("TaskBinding = %+v ok=%v", b, ok)
	}
	if bindings := a.SessionTaskBindings(res.Binding.ExecSessionID); len(bindings) != 1 || bindings[0].TaskID != taskID {
		t.Fatalf("执行会话绑定 = %+v", bindings)
	}
	if bindings := a.ProjectTaskBindings(ContactBotID); len(bindings) != 1 || bindings[0].TaskID != taskID {
		t.Fatalf("项目绑定 = %+v", bindings)
	}
	seenKeys := map[string]bool{}
	seenIDs := map[string]bool{}
	for _, r := range a.TaskReports(taskID) {
		if seenKeys[r.DedupeKey] || seenIDs[r.ID] {
			t.Fatalf("回报键或编号重复：%+v", r)
		}
		seenKeys[r.DedupeKey] = true
		seenIDs[r.ID] = true
		if r.TaskID != taskID || r.ProjectID != ContactBotID || r.ExecSessionID != res.Binding.ExecSessionID {
			t.Fatalf("回报字段不完整：%+v", r)
		}
	}
}

func TestDelegateReturnReworkKeepsOriginalSession(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID:  SessionMioMain,
		ProjectID:  ContactBotID,
		Text:       "交办：修复滚动条\n- 通过测试",
		RequestKey: "rework-1",
	})
	if err != nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	execID := res.Binding.ExecSessionID
	rec1 := d.CurrentExecution(taskID)
	worktree, branch := rec1.Worktree, rec1.Branch
	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("第 1 轮模拟推进失败")
	}
	if !d.SetCriterion(taskID, 0, true) {
		t.Fatal("勾选第 1 轮验收标准失败")
	}

	// 独立审查退回：第 2 轮沿用原执行会话、工作树与分支。
	if !s.ReviewDelegatedTaskRound(taskID, 1, false, "缺少窄窗实测") {
		t.Fatal("审查退回失败")
	}
	task := d.Task(taskID)
	if task.Status != TaskDoing || task.Round != 2 {
		t.Fatalf("退回后 = %s 第 %d 轮，期望进行中第 2 轮", task.Status, task.Round)
	}
	rec2 := d.CurrentExecution(taskID)
	if rec2 == nil || rec2.SessionID != execID || rec2.Worktree != worktree || rec2.Branch != branch {
		t.Fatalf("返工第 2 轮记录 = %+v，期望沿用 %s / %s / %s", rec2, execID, worktree, branch)
	}
	if task.SessionID != execID || task.SessionID == SessionMioMain {
		t.Fatalf("任务关联会话 = %q，期望原执行会话 %q", task.SessionID, execID)
	}
	if task.Criteria[0].Done {
		t.Fatal("退回后验收标准应清零")
	}
	if b, ok := s.BindingForTask(taskID); !ok || b.ExecSessionID != execID {
		t.Fatalf("绑定执行会话被改动：%+v", b)
	}
	returned1 := delegateReportByKind(t, s, taskID, DelegateReportReturned, 1)
	delegateAssertReportDelivered(t, d, returned1)
	if !strings.Contains(returned1.Text, "缺少窄窗实测") || !strings.Contains(returned1.Text, "沿用原执行会话") || !strings.Contains(returned1.Text, execID) {
		t.Fatalf("退回回报文本 = %q", returned1.Text)
	}
	// 新一轮开始回报应当来自同一执行会话。
	started2 := delegateReportByKind(t, s, taskID, DelegateReportStarted, 2)
	if !strings.Contains(started2.Text, execID) {
		t.Fatalf("第 2 轮开始回报未带原执行会话：%q", started2.Text)
	}

	// 第 2 轮提交并审查通过，停在待验收；站长再退回后第 3 轮仍沿用原会话。
	if !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("第 2 轮模拟推进失败")
	}
	if !s.ReviewDelegatedTaskRound(taskID, 2, true, "检查通过") {
		t.Fatal("第 2 轮审查通过失败")
	}
	if d.Task(taskID).Status != TaskAwaitingAcceptance {
		t.Fatalf("第 2 轮审查通过后状态 = %s", d.Task(taskID).Status)
	}
	if !d.SetCriterion(taskID, 0, true) {
		t.Fatal("勾选第 2 轮验收标准失败")
	}
	if !s.ReturnDelegatedTask(taskID, "站长要求补充说明") {
		t.Fatal("待验收退回失败")
	}
	task = d.Task(taskID)
	if task.Status != TaskDoing || task.Round != 3 {
		t.Fatalf("待验收退回后 = %s 第 %d 轮，期望进行中第 3 轮", task.Status, task.Round)
	}
	rec3 := d.CurrentExecution(taskID)
	if rec3 == nil || rec3.SessionID != execID || rec3.Worktree != worktree || rec3.Branch != branch {
		t.Fatalf("返工第 3 轮记录 = %+v", rec3)
	}
	if task.Criteria[0].Done {
		t.Fatal("站长退回后验收标准应清零")
	}
	returned2 := delegateReportByKind(t, s, taskID, DelegateReportReturned, 2)
	delegateAssertReportDelivered(t, d, returned2)
	if !strings.Contains(returned2.Text, "站长要求补充说明") || !strings.Contains(returned2.Text, execID) {
		t.Fatalf("站长退回回报文本 = %q", returned2.Text)
	}
	if len(d.ExecutionRecords(taskID)) != 3 {
		t.Fatalf("执行记录轮次数 = %d，期望 3", len(d.ExecutionRecords(taskID)))
	}

	// 第 3 轮完成并验收结案，全部轮次证据保留。
	if !s.AdvanceDelegatedTask(taskID) || !s.ReviewDelegatedTaskRound(taskID, 3, true, "补充完成") {
		t.Fatal("第 3 轮推进或审查失败")
	}
	if d.Task(taskID).Status != TaskAwaitingAcceptance {
		t.Fatalf("第 3 轮状态 = %s", d.Task(taskID).Status)
	}
	if d.SetCriterion(taskID, 0, true) && !s.AcceptDelegatedTask(taskID, "") {
		t.Fatal("第 3 轮验收失败")
	}
	if d.Task(taskID).Status != TaskDone {
		t.Fatalf("第 3 轮结案后状态 = %s", d.Task(taskID).Status)
	}
	for _, rec := range d.ExecutionRecords(taskID) {
		if rec.SessionID != execID {
			t.Fatalf("第 %d 轮执行会话 = %q，期望始终沿用 %q", rec.Round, rec.SessionID, execID)
		}
	}
	progress, ok := a.TaskProgress(taskID)
	if !ok || progress.Round != 3 || !progress.Accepted || progress.ExecSessionID != execID {
		t.Fatalf("第 3 轮进度 = %+v ok=%v", progress, ok)
	}
}

func TestDelegateProjectIsolationAndReadOnly(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	other, err := d.CreateProject(DefaultProjectConfig("Lagrange 工程 Bot", "owner/lagrange"))
	if err != nil {
		t.Fatalf("创建第二个项目失败：%v", err)
	}
	otherID := other.ID
	otherMain := d.PrimarySession(otherID)
	if otherMain == nil || otherMain.ID == SessionBotMain {
		t.Fatalf("第二个项目主会话 = %+v", otherMain)
	}

	resA, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "/交办 默认项目任务", RequestKey: "k-shared"})
	if err != nil || !resA.Created {
		t.Fatalf("默认项目交办失败：%v", err)
	}
	resB, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: otherID, Text: "/交办 另一个项目任务", RequestKey: "k-shared"})
	if err != nil || !resB.Created {
		t.Fatalf("第二个项目交办失败：%v", err)
	}
	if resA.Task.ID == resB.Task.ID || resA.Binding.ProjectID != ContactBotID || resB.Binding.ProjectID != otherID {
		t.Fatalf("跨项目任务绑定串单：A=%+v B=%+v", resA.Binding, resB.Binding)
	}
	execA := d.Session(resA.Binding.ExecSessionID)
	execB := d.Session(resB.Binding.ExecSessionID)
	if execA == nil || execB == nil || execA.ContactID != ContactBotID || execB.ContactID != otherID {
		t.Fatalf("执行会话归属错误：A=%+v B=%+v", execA, execB)
	}
	coordB := d.Session(resB.Binding.CoordinatorSessionID)
	if coordB == nil || coordB.ContactID != otherID || coordB.Role != RolePlanner || coordB.ID == SessionCoord {
		t.Fatalf("第二个项目统筹会话 = %+v", coordB)
	}
	if d.TaskProjectID(resA.Task.ID) != ContactBotID || d.TaskProjectID(resB.Task.ID) != otherID {
		t.Fatalf("任务项目归属错误")
	}
	if got := a.ProjectTaskBindings(otherID); len(got) != 1 || got[0].TaskID != resB.Task.ID {
		t.Fatalf("第二个项目绑定列表 = %+v", got)
	}
	if got := a.ProjectTaskBindings(ContactBotID); len(got) != 1 || got[0].TaskID != resA.Task.ID {
		t.Fatalf("默认项目绑定列表 = %+v", got)
	}

	// 从项目 A 的会话不能交办到项目 B。
	beforeTasks := len(d.Tasks)
	beforeBindings := len(s.Bindings)
	if _, err := s.DelegateChat(DelegateChatRequest{SessionID: otherMain.ID, ProjectID: ContactBotID, Text: "/交办 越权任务"}); err == nil {
		t.Fatal("从项目会话交办到其他项目应被拒绝")
	}
	if len(d.Tasks) != beforeTasks || len(s.Bindings) != beforeBindings {
		t.Fatal("越权交办创建了任务或绑定")
	}

	// 推进项目 A 只把回报送到 Mio 与项目 A，不污染项目 B。
	otherMainBefore := len(d.Session(otherMain.ID).Messages)
	if !s.AdvanceDelegatedTask(resA.Task.ID) {
		t.Fatal("推进默认项目任务失败")
	}
	if len(d.Session(otherMain.ID).Messages) != otherMainBefore {
		t.Fatal("默认项目回报写入了第二个项目会话")
	}
	if delegateCountContaining(d, otherMain.ID, resA.Task.ID) != 0 {
		t.Fatal("第二个项目会话出现默认项目任务回报")
	}
	if delegateCountContaining(d, SessionBotMain, resA.Task.ID) == 0 {
		t.Fatal("默认项目会话缺少默认项目任务回报")
	}

	// 推进项目 B 只写 Mio 与项目 B，不污染默认项目。
	defaultBotBefore := len(d.Session(SessionBotMain).Messages)
	if !s.AdvanceDelegatedTask(resB.Task.ID) {
		t.Fatal("推进第二个项目任务失败")
	}
	if len(d.Session(SessionBotMain).Messages) != defaultBotBefore {
		t.Fatal("第二个项目回报写入了默认项目会话")
	}
	if delegateCountContaining(d, SessionBotMain, resB.Task.ID) != 0 {
		t.Fatal("默认项目会话出现第二个项目任务回报")
	}
	if delegateCountContaining(d, otherMain.ID, resB.Task.ID) == 0 {
		t.Fatal("第二个项目主会话缺少本项目任务回报")
	}

	// 归档项目不能交办，也不产生新会话或任务。
	if err := d.ArchiveProject(otherID); err != nil {
		t.Fatalf("归档第二个项目失败：%v", err)
	}
	tasksAfterArchive := len(d.Tasks)
	sessionsAfterArchive := len(d.Sessions)
	if _, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: otherID, Text: "/交办 归档项目任务"}); err == nil {
		t.Fatal("已归档项目不应接受交办")
	}
	if len(d.Tasks) != tasksAfterArchive || len(d.Sessions) != sessionsAfterArchive {
		t.Fatal("归档项目交办创建了任务或会话")
	}

	// 只读项目不允许交办会产生模拟改动的任务。
	cfgRO := DefaultProjectConfig("只读工程 Bot", "owner/readonly")
	cfgRO.Permission = ProjectPermissionReadOnly
	ro, err := d.CreateProject(cfgRO)
	if err != nil {
		t.Fatalf("创建只读项目失败：%v", err)
	}
	roTasks := len(d.Tasks)
	roSessions := len(d.Sessions)
	if _, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ro.ID, Text: "/交办 只读改动"}); err == nil || !strings.Contains(err.Error(), "只读") {
		t.Fatalf("只读项目交办应被拒绝：%v", err)
	}
	if len(d.Tasks) != roTasks || len(d.Sessions) != roSessions || len(a.ProjectTaskBindings(ro.ID)) != 0 {
		t.Fatal("只读项目交办创建了任务、会话或绑定")
	}

	// 项目权限后来改为只读时，后台推进不产生文件、提交或检查。
	a2 := NewApp()
	d2 := a2.Demo()
	s2 := delegateSceneFor(a2)
	resRO, err := s2.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "/交办 权限收紧检查", RequestKey: "ro-later"})
	if err != nil {
		t.Fatalf("交办失败：%v", err)
	}
	if err := d2.SetProjectPermission(ContactBotID, ProjectPermissionReadOnly); err != nil {
		t.Fatalf("设置只读权限失败：%v", err)
	}
	if s2.StartDelegatedTask(resRO.Task.ID) || s2.AdvanceDelegatedTask(resRO.Task.ID) {
		t.Fatal("只读项目不应推进模拟执行")
	}
	taskRO := d2.Task(resRO.Task.ID)
	if taskRO.Status != TaskQueued {
		t.Fatalf("只读阻止后状态 = %s，期望排队中", taskRO.Status)
	}
	recRO := d2.CurrentExecution(resRO.Task.ID)
	if recRO == nil || len(recRO.Files) != 0 || len(recRO.Commits) != 0 || len(recRO.Checks) != 0 || recRO.SubmittedAt != "" {
		t.Fatalf("只读项目产生了模拟改动：%+v", recRO)
	}
	for _, r := range s2.ReportsForTask(resRO.Task.ID) {
		if r.Kind != DelegateReportDispatched {
			t.Fatalf("只读阻止后产生了进度回报：%+v", r)
		}
	}
}

func TestDelegateWorkspaceRestartNoReplayAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delegate.json")
	a1, st1 := wsTestAttach(t, path)
	d1 := a1.Demo()
	s1 := delegateSceneFor(a1)
	res, err := s1.DelegateChat(DelegateChatRequest{
		SessionID:  SessionMioMain,
		ProjectID:  ContactBotID,
		Text:       "交办：持久化检查\n- 通过持久化测试",
		RequestKey: "persist-1",
	})
	if err != nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !s1.AdvanceDelegatedTask(taskID) {
		t.Fatal("推进失败")
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("保存失败：%v", err)
	}
	raw := wsTestReadBytes(t, path)
	if !strings.Contains(string(raw), `"delegate"`) || !strings.Contains(string(raw), `"dl-1"`) {
		t.Fatalf("工作台文件未保存交办扩展")
	}
	mainCount := len(d1.Session(SessionMioMain).Messages)
	botCount := len(d1.Session(SessionBotMain).Messages)
	reports1 := s1.ReportsForTask(taskID)
	if len(reports1) != 3 {
		t.Fatalf("保存前回报数 = %d，期望派单/开始/提交 3 条", len(reports1))
	}

	// 重启恢复：绑定、回报与消息一致，不重放事件。
	a2, st2 := wsTestAttach(t, path)
	d2 := a2.Demo()
	if len(d2.Session(SessionMioMain).Messages) != mainCount || len(d2.Session(SessionBotMain).Messages) != botCount {
		t.Fatalf("恢复后的消息数不一致：main %d/%d bot %d/%d",
			len(d2.Session(SessionMioMain).Messages), mainCount, len(d2.Session(SessionBotMain).Messages), botCount)
	}
	s2 := delegateSceneFor(a2)
	if s2.LoadErr() != nil {
		t.Fatalf("交办扩展加载失败：%v", s2.LoadErr())
	}
	if len(d2.Session(SessionMioMain).Messages) != mainCount || len(d2.Session(SessionBotMain).Messages) != botCount {
		t.Fatal("恢复交办扩展时重放了事件消息")
	}
	binding, ok := s2.BindingForTask(taskID)
	if !ok || binding.ID != res.Binding.ID || binding.ExecSessionID != res.Binding.ExecSessionID ||
		binding.SourceSessionID != SessionMioMain || binding.SourceMessageID != res.Binding.SourceMessageID ||
		binding.ProjectID != ContactBotID || binding.RequestKey != res.Binding.RequestKey {
		t.Fatalf("恢复后的绑定 = %+v ok=%v", binding, ok)
	}
	reports2 := s2.ReportsForTask(taskID)
	if len(reports2) != len(reports1) {
		t.Fatalf("恢复后的回报数 = %d，期望 %d", len(reports2), len(reports1))
	}
	for i := range reports1 {
		if reports2[i].ID != reports1[i].ID || reports2[i].DedupeKey != reports1[i].DedupeKey || reports2[i].Kind != reports1[i].Kind {
			t.Fatalf("恢复后的回报[%d] 不一致：%+v vs %+v", i, reports2[i], reports1[i])
		}
	}
	if s2.SyncTaskProgress(taskID) {
		t.Fatal("重启后同步不应重发已有回报")
	}
	if len(d2.Session(SessionMioMain).Messages) != mainCount || len(d2.Session(SessionBotMain).Messages) != botCount {
		t.Fatal("重启后同步追加了重复消息")
	}
	// 重启后重复交办同一请求键仍命中原任务。
	dup, err := s2.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：持久化检查", RequestKey: "persist-1"})
	if err != nil || dup.Created || !dup.Deduped || dup.Task == nil || dup.Task.ID != taskID {
		t.Fatalf("重启后重复交办应去重：%+v err=%v", dup, err)
	}

	// 从恢复状态继续审查通过，只追加一条新的待验收回报。
	if !s2.ReviewDelegatedTaskRound(taskID, 1, true, "恢复后通过") {
		t.Fatal("恢复后审查通过失败")
	}
	reports3 := s2.ReportsForTask(taskID)
	if len(reports3) != len(reports2)+1 {
		t.Fatalf("审查后回报数 = %d，期望 %d", len(reports3), len(reports2)+1)
	}
	latest := reports3[len(reports3)-1]
	if latest.Kind != DelegateReportAwaitingAcceptance || latest.Round != 1 {
		t.Fatalf("新增回报 = %+v", latest)
	}
	delegateAssertReportDelivered(t, d2, latest)
	if err := st2.Flush(); err != nil {
		t.Fatalf("第二次保存失败：%v", err)
	}
	mainCount2 := len(d2.Session(SessionMioMain).Messages)
	botCount2 := len(d2.Session(SessionBotMain).Messages)

	// 再次重启不重复追加待验收回报。
	a3, st3 := wsTestAttach(t, path)
	d3 := a3.Demo()
	s3 := delegateSceneFor(a3)
	if len(d3.Session(SessionMioMain).Messages) != mainCount2 || len(d3.Session(SessionBotMain).Messages) != botCount2 {
		t.Fatal("第二次重启重放了待验收回报")
	}
	if len(s3.ReportsForTask(taskID)) != len(reports3) || s3.SyncTaskProgress(taskID) {
		t.Fatal("第二次重启后回报状态不一致或重复发送")
	}

	// 工作台重置：交办绑定与回报清空，任务恢复初始数据，场景仍可重新使用。
	if err := a3.ResetWorkspace(); err != nil {
		t.Fatalf("重置失败：%v", err)
	}
	if len(s3.Bindings) != 0 || len(s3.Reports) != 0 {
		t.Fatalf("重置后交办状态未清空：bindings %d reports %d", len(s3.Bindings), len(s3.Reports))
	}
	if d3.Task(taskID) != nil {
		t.Fatalf("重置后仍存在交办任务 %s", taskID)
	}
	_ = st3
	fresh, err := s3.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：重置后任务", RequestKey: "persist-1"})
	if err != nil || !fresh.Created || fresh.Task == nil {
		t.Fatalf("重置后重新交办失败：%+v err=%v", fresh, err)
	}
	if len(s3.Bindings) != 1 || len(s3.ReportsForTask(fresh.Task.ID)) != 1 {
		t.Fatalf("重置后新交办状态 = bindings %d reports %d", len(s3.Bindings), len(s3.ReportsForTask(fresh.Task.ID)))
	}
	// 重置后同一场景对象继续使用，不重复注册扩展；新交办的新绑定与任务能保存。
	if !strings.HasSuffix(delegateLocalKey, ".store") || !strings.HasSuffix(delegateUIStateKey, ".store") {
		t.Fatalf("持久化本地键必须以 .store 结尾：%q %q", delegateLocalKey, delegateUIStateKey)
	}
	if again := delegateSceneFor(a3); again != s3 {
		t.Fatal("重置后重复注册了交办场景")
	}
	if err := st3.Flush(); err != nil {
		t.Fatalf("重置后保存失败：%v", err)
	}
	doc := wsTestReadDoc(t, path)
	var snap delegateSnapshot
	if err := json.Unmarshal(doc.Extensions[DelegateExtKey], &snap); err != nil {
		t.Fatalf("重置后交办扩展无法解析：%v", err)
	}
	if len(snap.Bindings) != 1 || snap.Bindings[0].TaskID != fresh.Task.ID {
		t.Fatalf("重置后新交办未写入存档：%+v", snap.Bindings)
	}
	var archivedDemo Demo
	if err := json.Unmarshal(doc.Demo.State, &archivedDemo); err != nil {
		t.Fatalf("重置后演示状态无法解析：%v", err)
	}
	if archivedDemo.Task(fresh.Task.ID) == nil {
		t.Fatalf("重置后新交办任务未保存：%s", fresh.Task.ID)
	}
	// 再次重启：新交办可恢复，初始化不重复注册、不重放消息。
	a4, st4 := wsTestAttach(t, path)
	s4 := delegateSceneFor(a4)
	if s4.LoadErr() != nil {
		t.Fatalf("重置后的存档加载失败：%v", s4.LoadErr())
	}
	if b, ok := s4.BindingForTask(fresh.Task.ID); !ok || b.ID != fresh.Binding.ID {
		t.Fatalf("重置后新交办绑定未恢复：%+v ok=%v", b, ok)
	}
	if len(wsTestReadDoc(t, path).Extensions) == 0 {
		t.Fatal("重置后的存档缺少扩展")
	}
	// 第二次安全重置仍能继续交办并保存。
	if err := a4.ResetWorkspace(); err != nil {
		t.Fatalf("再次重置失败：%v", err)
	}
	if again := delegateSceneFor(a4); again != s4 {
		t.Fatal("再次重置后重复注册了交办场景")
	}
	second, err := s4.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：再次重置后任务", RequestKey: "persist-2"})
	if err != nil || !second.Created || second.Task == nil {
		t.Fatalf("再次重置后交办失败：%+v err=%v", second, err)
	}
	if err := st4.Flush(); err != nil {
		t.Fatalf("再次重置后保存失败：%v", err)
	}
	var snap2 delegateSnapshot
	if err := json.Unmarshal(wsTestReadDoc(t, path).Extensions[DelegateExtKey], &snap2); err != nil {
		t.Fatalf("再次重置后扩展无法解析：%v", err)
	}
	if len(snap2.Bindings) != 1 || snap2.Bindings[0].TaskID != second.Task.ID {
		t.Fatalf("再次重置后新绑定未保存：%+v", snap2.Bindings)
	}
}

func TestDelegateRestoreDropsStaleAndRejectsFuture(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	beforeMain := len(d.Session(SessionMioMain).Messages)
	beforeBot := len(d.Session(SessionBotMain).Messages)
	raw := []byte(`{
		"version": 1,
		"nextBinding": 4,
		"nextReport": 7,
		"bindings": [
			{"id":"dl-4","taskId":"#9999","projectId":"roamblocks","origin":"mio-chat","sourceSessionId":"mio-main","coordinatorSessionId":"coord","execSessionId":"session-999","requestKey":"stale","title":"旧任务"}
		],
		"reports": [
			{"id":"dr-7","taskId":"#9999","projectId":"roamblocks","round":1,"kind":"dispatched","text":"旧回报","dedupeKey":"#9999|dispatched"}
		]
	}`)
	if err := s.restore(raw); err != nil {
		t.Fatalf("恢复旧存档不应失败：%v", err)
	}
	if len(s.Bindings) != 0 || len(s.Reports) != 0 {
		t.Fatalf("旧存档的失效绑定或回报应被丢弃：bindings %d reports %d", len(s.Bindings), len(s.Reports))
	}
	if len(d.Session(SessionMioMain).Messages) != beforeMain || len(d.Session(SessionBotMain).Messages) != beforeBot {
		t.Fatal("恢复旧存档时追加了消息")
	}
	if err := s.restore([]byte(`{"version":99}`)); err == nil {
		t.Fatal("未来版本应被拒绝")
	}
}

func TestDelegateOrdinaryNewMessageSameTextCreatesNewTask(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	other, err := d.CreateProject(DefaultProjectConfig("第二个项目", "owner/second"))
	if err != nil {
		t.Fatal(err)
	}
	// 同一个请求键在不同项目间不串单、不互相去重。
	first, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：两个项目同键", RequestKey: "same"})
	if err != nil || !first.Created {
		t.Fatalf("第一个项目交办失败：%v", err)
	}
	second, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: other.ID, Text: "交办：两个项目同键", RequestKey: "same"})
	if err != nil || !second.Created || second.Task.ID == first.Task.ID {
		t.Fatalf("第二个项目同键交办应新建任务：%+v err=%v", second, err)
	}
	if second.Binding.ProjectID != other.ID || first.Binding.ProjectID != ContactBotID {
		t.Fatalf("同键交办项目绑定错误：%+v vs %+v", first.Binding, second.Binding)
	}
	// Mio 从项目会话交办时自动使用当前项目。
	projectTurn := s.ChatTurn(d.PrimarySession(other.ID).ID, "/交办：项目内任务")
	if !projectTurn.Created || projectTurn.Task == nil || projectTurn.Binding.ProjectID != other.ID {
		t.Fatalf("项目会话交办应绑定当前项目：%+v", projectTurn)
	}
}
