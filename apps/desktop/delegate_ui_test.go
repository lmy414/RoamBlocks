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

func delegateUIInside(t *testing.T, name string, r ui.Rect, w, h float32) {
	t.Helper()
	if r.W <= 0 || r.H <= 0 || r.X < -0.75 || r.Y < -0.75 || r.X+r.W > w+0.75 || r.Y+r.H > h+0.75 {
		t.Fatalf("%s 超出 %g×%g 窗口：%+v", name, w, h, r)
	}
}

func delegateUIOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W-0.5 && b.X < a.X+a.W-0.5 && a.Y < b.Y+b.H-0.5 && b.Y < a.Y+a.H-0.5
}

func delegateUIOpenDialog(t *testing.T, tt *ui.Tester, projectName string) {
	t.Helper()
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("打开交办弹层失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if projectName != "" {
		if err := tt.Click("选择项目 " + projectName); err != nil {
			t.Fatalf("选择项目 %q 失败：%v；文字 %q", projectName, err, tt.Texts())
		}
		tt.Frame()
	}
	if err := tt.Click("确认交办"); err != nil {
		t.Fatalf("确认交办失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
}

func delegateUIButtonBounds(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessNamed(label)
	if !ok {
		t.Fatalf("找不到控件 %q；文字 %q", label, tt.Texts())
	}
	return info.Bounds
}

func TestDelegateUIExplicitEntryAndProgressTrace(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()

	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("聚焦输入框失败：%v", err)
	}
	tt.Type("核对导航快捷键")
	beforeTasks := len(d.Tasks)

	// 显式入口打开弹层：未选择项目时确认不可用，不悄悄选首个项目。
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("点击交办任务：%v；文字 %q", err, tt.Texts())
	}
	if !tt.HasText("请明确选择目标项目，不会自动选首个项目。") {
		t.Fatalf("弹层缺少项目显式选择提示：%q", tt.Texts())
	}
	if confirm, ok := tt.AccessByRole(ui.RoleButton, "确认交办"); !ok || !confirm.Disabled {
		t.Fatalf("未选项目时确认交办应禁用：%+v ok=%v", confirm, ok)
	}
	if err := tt.Click("选择项目 RoamBlocks 工程 Bot"); err != nil {
		t.Fatalf("选择项目失败：%v；文字 %q", err, tt.Texts())
	}
	if !tt.HasText("将交办给 RoamBlocks 工程 Bot（本地模拟，不连接真实模型）。") {
		t.Fatalf("缺少可见项目确认：%q", tt.Texts())
	}
	if confirm, ok := tt.AccessByRole(ui.RoleButton, "确认交办"); !ok || confirm.Disabled {
		t.Fatalf("选择项目后确认交办应可用：%+v ok=%v", confirm, ok)
	}
	if err := tt.Click("确认交办"); err != nil {
		t.Fatalf("确认交办失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()

	if len(d.Tasks) != beforeTasks+1 {
		t.Fatalf("交办后任务数 = %d，期望 %d", len(d.Tasks), beforeTasks+1)
	}
	task := d.Task("#22")
	if task == nil || task.Title != "核对导航快捷键" || task.Status != TaskQueued {
		t.Fatalf("新建交办任务 = %+v", task)
	}
	if d.Draft(SessionMioMain) != "" {
		t.Fatalf("交办后来源草稿未清空：%q", d.Draft(SessionMioMain))
	}
	binding, ok := delegateSceneFor(a).BindingForTask(task.ID)
	if !ok || binding.SourceSessionID != SessionMioMain || binding.ProjectID != ContactBotID || binding.Title != "核对导航快捷键" {
		t.Fatalf("交办绑定 = %+v ok=%v", binding, ok)
	}
	exec := d.Session(binding.ExecSessionID)
	if exec == nil || !strings.Contains(exec.Title, task.ID) || !strings.Contains(exec.Title, "核对导航快捷键") {
		t.Fatalf("执行会话标题未带任务号：%+v", exec)
	}
	for _, want := range []string{
		"已交办任务 #22", "核对导航快捷键", "来源会话：Mio",
		"RoamBlocks 工程 Bot", "排队中 · 第 1 轮", "打开交办任务 #22", "后台推进一轮",
	} {
		if !tt.HasText(want) {
			t.Fatalf("确认态缺少 %q：%q", want, tt.Texts())
		}
	}

	// 显式后台推进入口：只推进到待审查，不自动结案，不占主会话生成状态。
	if err := tt.Click("后台推进一轮"); err != nil {
		t.Fatalf("点击后台推进一轮：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if task := d.Task("#22"); task.Status != TaskReviewing {
		t.Fatalf("后台推进后状态 = %s，期望待审查", task.Status)
	}
	if d.Session(SessionMioMain).Running {
		t.Fatal("后台推进不应占用主会话生成状态")
	}
	if !tt.HasText("待审查 · 第 1 轮") || tt.HasText("已完成 · 第 1 轮") {
		t.Fatalf("后台推进后确认态状态错误：%q", tt.Texts())
	}
	reports := delegateSceneFor(a).ReportsForTask("#22")
	if len(reports) != 3 {
		t.Fatalf("后台推进后回报数 = %d，期望派单/开始/提交 3 条", len(reports))
	}
	for _, r := range reports {
		delegateAssertReportDelivered(t, d, r)
		if r.Kind == DelegateReportAccepted {
			t.Fatal("未验收任务不应自动结案")
		}
	}
	execMsgs := len(d.Session(exec.ID).Messages)
	if execMsgs == 0 {
		t.Fatal("执行会话没有收到进度回报")
	}

	// 关闭弹层后主聊继续可用，任务仍停在待审查。
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("关闭确认弹层：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("聚焦主聊输入框：%v", err)
	}
	tt.Type("后台推进时继续聊")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if d.Draft(SessionMioMain) != "" {
		t.Fatalf("主聊发送后草稿 = %q", d.Draft(SessionMioMain))
	}
	if !d.Session(SessionMioMain).Running {
		t.Fatal("主聊发送后应进入本地模拟生成态")
	}
	if d.Task("#22").Status != TaskReviewing {
		t.Fatalf("主聊继续影响了任务状态：%s", d.Task("#22").Status)
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatalf("停止主聊模拟回复：%v", err)
	}
	tt.Frame()
	for _, want := range []string{"最近交办", "待审查 · 第 1 轮 · 验收 0/2 · 检查 3/3"} {
		if !tt.HasText(want) {
			t.Fatalf("右栏最近交办缺少 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("打开交办任务 #22"); err != nil {
		t.Fatalf("从右栏打开交办任务：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if a.Page() != 11 || d.ActiveTask() == nil || d.ActiveTask().ID != "#22" {
		t.Fatalf("打开交办任务后 page=%d active=%+v", a.Page(), d.ActiveTask())
	}
}

func TestDelegateUIPersistentRequestKeyAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delegate-ui.json")
	a1, st1 := wsTestAttach(t, path)
	a1.startAt(1)
	tt1 := ui.NewTester(a1.View, 1440, 900)
	if err := tt1.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt1.Type("核对导航快捷键")
	delegateUIOpenDialog(t, tt1, "RoamBlocks 工程 Bot")
	if !tt1.HasText("已交办任务 #22") {
		t.Fatalf("首次交办确认缺失：%q", tt1.Texts())
	}
	tt1.Close()
	if err := st1.Flush(); err != nil {
		t.Fatalf("首次保存失败：%v", err)
	}
	firstExec := delegateSceneFor(a1).Bindings[0].ExecSessionID

	// 重启后不打开交办弹层，Mio 右栏就能看到恢复的最近交办并继续操作。
	a2, st2 := wsTestAttach(t, path)
	a2.startAt(1)
	tt2 := ui.NewTester(a2.View, 1440, 900)
	if !tt2.HasText("最近交办") || !tt2.HasText("打开交办任务 #22") {
		t.Fatalf("重启后右栏缺少恢复的交办：%q", tt2.Texts())
	}
	// 同标题再次交办必须是新任务，不能复用重启前的 ui-1。
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("核对导航快捷键")
	delegateUIOpenDialog(t, tt2, "RoamBlocks 工程 Bot")
	if !tt2.HasText("已交办任务 #23") {
		t.Fatalf("重启后同标题交办未创建新任务：%q", tt2.Texts())
	}
	d2 := a2.Demo()
	if len(d2.Tasks) != 23 {
		t.Fatalf("重启后再次交办任务数 = %d，期望 23", len(d2.Tasks))
	}
	scene2 := delegateSceneFor(a2)
	if len(scene2.Bindings) != 2 {
		t.Fatalf("重启后再次交办绑定数 = %d，期望 2", len(scene2.Bindings))
	}
	second := d2.Task("#23")
	if second == nil || second.Title != "核对导航快捷键" {
		t.Fatalf("第二张交办任务 = %+v", second)
	}
	secondExecID := scene2.Bindings[1].ExecSessionID
	if secondExecID == firstExec {
		t.Fatal("同标题两次交办复用了同一执行会话")
	}
	firstTitle := d2.Session(firstExec).Title
	secondTitle := d2.Session(secondExecID).Title
	if !strings.Contains(firstTitle, "#22") || !strings.Contains(secondTitle, "#23") || firstTitle == secondTitle {
		t.Fatalf("同标题执行会话不可区分：%q vs %q", firstTitle, secondTitle)
	}
	tt2.Close()
	if err := st2.Flush(); err != nil {
		t.Fatalf("第二次保存失败：%v", err)
	}
	doc := wsTestReadDoc(t, path)
	var snap delegateSnapshot
	if err := json.Unmarshal(doc.Extensions[DelegateExtKey], &snap); err != nil {
		t.Fatalf("读取交办扩展失败：%v", err)
	}
	if len(snap.Bindings) != 2 || snap.Bindings[0].TaskID != "#22" || snap.Bindings[1].TaskID != "#23" {
		t.Fatalf("存档交办绑定 = %+v", snap.Bindings)
	}
	var archived Demo
	if err := json.Unmarshal(doc.Demo.State, &archived); err != nil {
		t.Fatalf("读取存档演示状态失败：%v", err)
	}
	if len(archived.Tasks) != 23 {
		t.Fatalf("存档任务数 = %d，期望 23", len(archived.Tasks))
	}

	// 第三次启动：两个交办都恢复，初始化不重放消息。
	a3, _ := wsTestAttach(t, path)
	a3.startAt(1)
	mainCount := len(a3.Demo().Session(SessionMioMain).Messages)
	botCount := len(a3.Demo().Session(SessionBotMain).Messages)
	tt3 := ui.NewTester(a3.View, 1440, 900)
	defer tt3.Close()
	if !tt3.HasText("打开交办任务 #22") || !tt3.HasText("打开交办任务 #23") {
		t.Fatalf("重启后右栏缺少两张交办：%q", tt3.Texts())
	}
	if len(a3.Demo().Session(SessionMioMain).Messages) != mainCount || len(a3.Demo().Session(SessionBotMain).Messages) != botCount {
		t.Fatal("重启初始化重放了交办消息")
	}
}

func TestDelegateUIRequestKeySameOpenDedupeAndSameTextResend(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	st := delegateUIFor(a)
	before := len(d.Tasks)

	delegateOpenDialog(a, st, SessionMioMain)
	st.project.Set(ContactBotID)
	st.title.Set("同文检查")
	delegateConfirm(a, st, true)
	firstTask := st.confirmed.Peek()
	if firstTask == "" || len(d.Tasks) != before+1 || len(s.Bindings) != 1 {
		t.Fatalf("首次确认失败：task=%q tasks=%d bindings=%d", firstTask, len(d.Tasks), len(s.Bindings))
	}
	reportCount := len(s.ReportsForTask(firstTask))
	// 同一次打开内重复确认仍去重。
	delegateConfirm(a, st, true)
	if st.confirmed.Peek() != firstTask || len(d.Tasks) != before+1 || len(s.Bindings) != 1 {
		t.Fatalf("同次重复确认产生了新任务：task=%q tasks=%d bindings=%d", st.confirmed.Peek(), len(d.Tasks), len(s.Bindings))
	}
	if len(s.ReportsForTask(firstTask)) != reportCount {
		t.Fatal("同次重复确认产生了重复回报")
	}

	// 重新打开弹层后的同文新指令应创建新任务。
	delegateOpenDialog(a, st, SessionMioMain)
	st.project.Set(ContactBotID)
	st.title.Set("同文检查")
	delegateConfirm(a, st, true)
	secondTask := st.confirmed.Peek()
	if secondTask == "" || secondTask == firstTask || len(d.Tasks) != before+2 || len(s.Bindings) != 2 {
		t.Fatalf("同文重发未新建任务：first=%q second=%q tasks=%d bindings=%d", firstTask, secondTask, len(d.Tasks), len(s.Bindings))
	}
	if firstTask != "#22" || secondTask != "#23" {
		t.Fatalf("任务编号 = %q / %q", firstTask, secondTask)
	}

	// 项目会话交办自动绑定当前项目并可见确认，不静默跨项目。
	delegateOpenDialog(a, st, SessionBotMain)
	if got := strings.TrimSpace(st.project.Peek()); got != ContactBotID {
		t.Fatalf("项目会话打开弹层未固定当前项目：%q", got)
	}
	st.title.Set("项目会话交办")
	delegateConfirm(a, st, true)
	third := st.confirmed.Peek()
	if third == "" || third == secondTask {
		t.Fatalf("项目会话交办未创建新任务：%q", third)
	}
	if b, ok := s.BindingForTask(third); !ok || b.SourceSessionID != SessionBotMain || b.ProjectID != ContactBotID {
		t.Fatalf("项目会话交办绑定 = %+v ok=%v", b, ok)
	}
}

func TestDelegateUIRestartFromTaskDetailSyncsProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delegate-detail.json")
	a1, st1 := wsTestAttach(t, path)
	d1 := a1.Demo()
	s1 := delegateSceneFor(a1)
	res, err := s1.DelegateChat(DelegateChatRequest{
		SessionID:  SessionMioMain,
		ProjectID:  ContactBotID,
		Text:       "交办：核对导航快捷键\n- 通过导航快捷键检查",
		RequestKey: "detail-restart",
	})
	if err != nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	execID := res.Binding.ExecSessionID
	if err := st1.Flush(); err != nil {
		t.Fatalf("保存失败：%v", err)
	}
	savedReports := len(s1.ReportsForTask(taskID))
	savedMain := len(d1.Session(SessionMioMain).Messages)
	savedBot := len(d1.Session(SessionBotMain).Messages)
	savedExec := len(d1.Session(execID).Messages)

	// 重启后直接进入任务详情，不先打开交办弹层。
	a2, st2 := wsTestAttach(t, path)
	d2 := a2.Demo()
	d2.OpenTask(taskID)
	openRestoredWorkspacePage(a2)
	tt := ui.NewTester(a2.View, 1440, 900)
	defer tt.Close()
	if a2.Page() != 11 {
		t.Fatalf("恢复后页面 = %d，期望任务详情 11", a2.Page())
	}
	scene2 := delegateSceneFor(a2)
	if len(scene2.ReportsForTask(taskID)) != savedReports {
		t.Fatalf("恢复后回报数 = %d，期望 %d", len(scene2.ReportsForTask(taskID)), savedReports)
	}
	if len(d2.Session(SessionMioMain).Messages) != savedMain || len(d2.Session(SessionBotMain).Messages) != savedBot || len(d2.Session(execID).Messages) != savedExec {
		t.Fatal("恢复初始化重放了消息")
	}
	if !tt.HasText(taskID) || !tt.HasText("任务操作") {
		t.Fatalf("恢复后的任务详情缺少内容：%q", tt.Texts())
	}

	// 直接从任务页操作，进度应回写到 Mio、项目 Bot 与执行会话。
	if err := tt.Click("开始执行"); err != nil {
		t.Fatalf("开始执行：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if d2.Task(taskID).Status != TaskDoing {
		t.Fatalf("开始执行后状态 = %s", d2.Task(taskID).Status)
	}
	if err := tt.Click("暂停任务"); err != nil {
		t.Fatalf("暂停任务：%v", err)
	}
	tt.Frame()
	if err := tt.Click("恢复任务"); err != nil {
		t.Fatalf("恢复任务：%v", err)
	}
	tt.Frame()
	if err := tt.Click("模拟提交"); err != nil {
		t.Fatalf("模拟提交：%v", err)
	}
	tt.Frame()
	if d2.Task(taskID).Status != TaskReviewing {
		t.Fatalf("模拟提交后状态 = %s", d2.Task(taskID).Status)
	}
	if err := tt.Click("审查退回"); err != nil {
		t.Fatalf("审查退回：%v；文字 %q", err, tt.Texts())
	}
	if err := tt.Focus("审查意见"); err != nil {
		t.Fatalf("聚焦审查意见：%v", err)
	}
	tt.Type("请补充窄窗证据")
	if err := tt.Click("确认审查退回"); err != nil {
		t.Fatalf("确认审查退回：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	task := d2.Task(taskID)
	if task.Status != TaskDoing || task.Round != 2 {
		t.Fatalf("退回后状态 = %s 第 %d 轮，期望进行中第 2 轮", task.Status, task.Round)
	}
	if rec := d2.CurrentExecution(taskID); rec == nil || rec.SessionID != execID {
		t.Fatalf("第 2 轮执行会话 = %+v，期望沿用 %q", rec, execID)
	}
	if err := tt.Click("模拟提交"); err != nil {
		t.Fatalf("第 2 轮模拟提交：%v", err)
	}
	tt.Frame()
	if err := tt.Click("复审通过"); err != nil {
		t.Fatalf("复审通过：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	task = d2.Task(taskID)
	if task.Status != TaskAwaitingAcceptance {
		t.Fatalf("复审通过后状态 = %s，期望待验收", task.Status)
	}
	if task.Status == TaskDone {
		t.Fatal("未验收任务不应自动结案")
	}
	for _, r := range scene2.ReportsForTask(taskID) {
		if r.Kind == DelegateReportAccepted {
			t.Fatalf("验收前出现了结案回报：%+v", r)
		}
	}
	awaiting := delegateReportByKind(t, scene2, taskID, DelegateReportAwaitingAcceptance, 2)
	delegateAssertReportDelivered(t, d2, awaiting)
	// 执行会话收到同一进度，不再为空。
	if len(d2.Session(execID).Messages) <= savedExec {
		t.Fatalf("执行会话说消息未增加：%d <= %d", len(d2.Session(execID).Messages), savedExec)
	}
	if delegateCountContaining(d2, execID, awaiting.Text) == 0 {
		t.Fatal("执行会话缺少待验收进度")
	}
	// 保存后重启，待验收回报不重复。
	if err := st2.Flush(); err != nil {
		t.Fatalf("操作后保存失败：%v", err)
	}
	doc := wsTestReadDoc(t, path)
	var snap delegateSnapshot
	if err := json.Unmarshal(doc.Extensions[DelegateExtKey], &snap); err != nil {
		t.Fatalf("解析交办扩展失败：%v", err)
	}
	if len(snap.Reports) != len(scene2.ReportsForTask(taskID)) {
		t.Fatalf("存档回报数 = %d，期望 %d", len(snap.Reports), len(scene2.ReportsForTask(taskID)))
	}
	reportsBefore := len(scene2.ReportsForTask(taskID))

	// 验收标准勾选与结案仍按严格流程，不自动勾选或自动结案。
	for _, cr := range d2.Task(taskID).Criteria {
		if err := tt.Click(cr.Text); err != nil {
			t.Fatalf("勾选验收标准 %q：%v；文字 %q", cr.Text, err, tt.Texts())
		}
		tt.Frame()
	}
	if err := tt.Click("验收结案"); err != nil {
		t.Fatalf("打开结案确认：%v；文字 %q", err, tt.Texts())
	}
	if err := tt.Click("确认结案"); err != nil {
		t.Fatalf("确认结案：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if d2.Task(taskID).Status != TaskDone {
		t.Fatalf("结案后状态 = %s", d2.Task(taskID).Status)
	}
	accepted := delegateReportByKind(t, scene2, taskID, DelegateReportAccepted, 2)
	delegateAssertReportDelivered(t, d2, accepted)
	if delegateCountContaining(d2, execID, accepted.Text) == 0 {
		t.Fatal("执行会话缺少结案回报")
	}
	if len(scene2.ReportsForTask(taskID)) != reportsBefore+1 {
		t.Fatalf("结案后回报数 = %d，期望 %d", len(scene2.ReportsForTask(taskID)), reportsBefore+1)
	}
	mainBefore := len(d2.Session(SessionMioMain).Messages)
	botBefore := len(d2.Session(SessionBotMain).Messages)
	execBefore := len(d2.Session(execID).Messages)
	if err := st2.Flush(); err != nil {
		t.Fatalf("结案后保存失败：%v", err)
	}

	a3, _ := wsTestAttach(t, path)
	a3.startAt(11)
	if got := a3.Demo().Task(taskID); got != nil && got.Status == TaskDone {
		a3.Demo().OpenTask(taskID)
	}
	tt3 := ui.NewTester(a3.View, 1440, 900)
	tt3.Frame()
	if len(a3.Demo().Session(SessionMioMain).Messages) != mainBefore || len(a3.Demo().Session(SessionBotMain).Messages) != botBefore || len(a3.Demo().Session(execID).Messages) != execBefore {
		t.Fatal("结案后重启重放了已保存消息")
	}
	if len(delegateSceneFor(a3).ReportsForTask(taskID)) != reportsBefore+1 {
		t.Fatal("结案后重启回报数不一致")
	}
	tt3.Close()
}

func TestDelegateExecSessionTitleAndProgressView(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	s := delegateSceneFor(a)

	first, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：同标题任务", RequestKey: "same-1"})
	if err != nil || first.Task == nil {
		t.Fatalf("首次交办失败：%v", err)
	}
	second, err := s.DelegateChat(DelegateChatRequest{SessionID: SessionMioMain, ProjectID: ContactBotID, Text: "交办：同标题任务", RequestKey: "same-2"})
	if err != nil || second.Task == nil {
		t.Fatalf("第二次交办失败：%v", err)
	}
	exec1 := d.Session(first.Binding.ExecSessionID)
	exec2 := d.Session(second.Binding.ExecSessionID)
	if exec1 == nil || exec2 == nil || exec1.ID == exec2.ID {
		t.Fatalf("同标题执行会话 = %+v vs %+v", exec1, exec2)
	}
	if !strings.Contains(exec1.Title, "#22") || !strings.Contains(exec2.Title, "#23") || exec1.Title == exec2.Title {
		t.Fatalf("同标题执行会话标题不可区分：%q vs %q", exec1.Title, exec2.Title)
	}

	// 推进第一单到待验收：执行会话收到进度且不自动结案。
	if !s.AdvanceDelegatedTask(first.Task.ID) || !s.ReviewDelegatedTaskRound(first.Task.ID, 1, true, "检查通过") {
		t.Fatal("推进或审查失败")
	}
	if d.Task(first.Task.ID).Status != TaskAwaitingAcceptance {
		t.Fatalf("审查通过后状态 = %s", d.Task(first.Task.ID).Status)
	}
	awaiting := delegateReportByKind(t, s, first.Task.ID, DelegateReportAwaitingAcceptance, 1)
	delegateAssertReportDelivered(t, d, awaiting)
	if len(d.Session(exec1.ID).Messages) == 0 || delegateCountContaining(d, exec1.ID, awaiting.Text) == 0 {
		t.Fatal("执行会话未收到待验收进度回报")
	}

	if !a.OpenSession(exec1.ID) {
		t.Fatalf("打开执行会话 %q 失败", exec1.ID)
	}
	tt := ui.NewTester(a.View, 1440, 900)
	if !tt.HasText("任务 " + first.Task.ID + " · 同标题任务") {
		t.Fatalf("执行会话缺少任务绑定摘要：%q", tt.Texts())
	}
	if !tt.HasText("待验收 · 第 1 轮") {
		t.Fatalf("执行会话缺少同一轮次进度：%q", tt.Texts())
	}
	if !tt.HasText("打开任务 " + first.Task.ID) {
		t.Fatalf("执行会话缺少打开详情入口：%q", tt.Texts())
	}
	if tt.HasText("已完成 · 第 1 轮") {
		t.Fatal("未验收执行会话不应显示已结案")
	}
	if err := tt.Click("打开任务 " + first.Task.ID); err != nil {
		t.Fatalf("从执行会话打开任务详情：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if a.Page() != 11 || d.ActiveTask() == nil || d.ActiveTask().ID != first.Task.ID {
		t.Fatalf("打开详情后 page=%d active=%+v", a.Page(), d.ActiveTask())
	}

	// 严格验收结案后执行会话有结案回报。
	for i := range d.Task(first.Task.ID).Criteria {
		if !d.SetCriterion(first.Task.ID, i, true) {
			t.Fatalf("勾选标准 %d 失败", i)
		}
	}
	if s.AcceptDelegatedTask(first.Task.ID, "验收通过") != true {
		t.Fatal("验收失败")
	}
	accepted := delegateReportByKind(t, s, first.Task.ID, DelegateReportAccepted, 1)
	delegateAssertReportDelivered(t, d, accepted)
	if delegateCountContaining(d, exec1.ID, accepted.Text) == 0 {
		t.Fatal("执行会话缺少结案回报")
	}
	if d.Task(first.Task.ID).Status != TaskDone {
		t.Fatalf("结案后状态 = %s", d.Task(first.Task.ID).Status)
	}
	tt.Close()
}

func TestDelegateComposerNarrowAndDialogFits(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	tt := ui.NewTester(a.View, 390, 480)
	defer tt.Close()
	tt.Frame()

	const w, h float32 = 390, 480
	delegateBtn := delegateUIButtonBounds(t, tt, "交办任务")
	delegateUIInside(t, "交办任务按钮", delegateBtn, w, h)
	send := delegateUIButtonBounds(t, tt, "发送")
	delegateUIInside(t, "发送按钮", send, w, h)
	model := delegateUIButtonBounds(t, tt, "模型：Claude Sonnet 4")
	delegateUIInside(t, "模型按钮", model, w, h)
	if delegateUIOverlap(delegateBtn, send) || delegateUIOverlap(delegateBtn, model) || delegateUIOverlap(model, send) {
		t.Fatalf("窄窗输入器控件重叠：交办 %+v 模型 %+v 发送 %+v", delegateBtn, model, send)
	}
	if delegateBtn.W > 32 {
		t.Fatalf("窄窗交办按钮应为图标按钮，当前宽度 %g 超出 32：%+v", delegateBtn.W, delegateBtn)
	}

	// 窄窗仍可正常发送聊天。
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("窄窗聚焦输入框失败：%v", err)
	}
	tt.Type("窄窗继续聊")
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("窄窗点击发送失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if d.Draft(SessionMioMain) != "" {
		t.Fatalf("窄窗发送后草稿 = %q", d.Draft(SessionMioMain))
	}
	if err := tt.Click("停止生成"); err != nil {
		t.Fatalf("窄窗停止生成失败：%v", err)
	}
	tt.Frame()

	// 窄窗打开交办弹层：选项目、填标题、确认、打开详情按钮都在视野内。
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗交办")
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("窄窗点击交办任务失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	project := delegateUIButtonBounds(t, tt, "选择项目 RoamBlocks 工程 Bot")
	delegateUIInside(t, "窄窗项目选项", project, w, h)
	if err := tt.Click("选择项目 RoamBlocks 工程 Bot"); err != nil {
		t.Fatalf("窄窗选择项目失败：%v", err)
	}
	tt.Frame()
	confirm := delegateUIButtonBounds(t, tt, "确认交办")
	delegateUIInside(t, "窄窗确认交办按钮", confirm, w, h)
	if err := tt.Click("确认交办"); err != nil {
		t.Fatalf("窄窗确认交办失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	openBtn := delegateUIButtonBounds(t, tt, "打开交办任务 #22")
	delegateUIInside(t, "窄窗打开交办任务按钮", openBtn, w, h)
	if !tt.HasText("已交办任务 #22") {
		t.Fatalf("窄窗交办确认缺失：%q", tt.Texts())
	}
	if err := tt.Click("打开交办任务 #22"); err != nil {
		t.Fatalf("窄窗打开交办任务失败：%v；文字 %q", err, tt.Texts())
	}
	tt.Frame()
	if a.Page() != 11 {
		t.Fatalf("窄窗打开详情后 page=%d，期望 11", a.Page())
	}
	if d.Task("#22") == nil || d.Task("#22").Status == TaskDone {
		t.Fatalf("窄窗交办任务状态错误：%+v", d.Task("#22"))
	}
}

func TestDelegateEntryHiddenWhileOffline(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if _, ok := tt.AccessNamed("交办任务"); !ok {
		t.Fatalf("在线时应显示交办任务入口：%q", tt.Texts())
	}
	connectionStoreFor(a).SimulateOffline()
	tt.Frame()
	if _, ok := tt.AccessNamed("交办任务"); ok {
		t.Fatalf("离线时不应显示交办任务入口：%q", tt.Texts())
	}
	before := len(a.Demo().Tasks)
	if err := tt.Focus("消息"); err == nil {
		tt.Type("离线不交办")
		tt.Click("交办任务")
	}
	if len(a.Demo().Tasks) != before {
		t.Fatal("离线时创建了交办任务")
	}
	connectionStoreFor(a).ForceOnline()
	tt.Frame()
	if _, ok := tt.AccessNamed("交办任务"); !ok {
		t.Fatalf("重连后应恢复交办任务入口：%q", tt.Texts())
	}
}

// TestDelegateUICapture140 writes the PR screenshot when MIO_CAPTURE_140 names
// the output path. It renders the real 1440×900 app with synthetic local demo
// data: Mio main chat, explicit delegate confirmation for task #22, recent
// delegation progress and the visible 交办任务 entry.
func TestDelegateUICapture140(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_140")
	if out == "" {
		t.Skip("set MIO_CAPTURE_140=<path.png> to write the issue #140 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	st := delegateUIFor(a)
	delegateOpenDialog(a, st, SessionMioMain)
	st.project.Set(ContactBotID)
	st.title.Set("核对导航快捷键")
	delegateConfirm(a, st, true)
	if !delegateSceneFor(a).AdvanceDelegatedTask("#22") {
		t.Fatal("后台推进失败")
	}
	a.DemoChanged()
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{
		"已交办任务 #22", "核对导航快捷键", "待审查 · 第 1 轮",
		"打开交办任务 #22", "最近交办", "交办任务", "待审查 · 第 1 轮 · 验收 0/2 · 检查 3/3",
	} {
		if !tt.HasText(want) {
			t.Fatalf("截图状态缺少 %q：%q", want, tt.Texts())
		}
	}
	if d.Task("#22").Status != TaskReviewing || d.ActiveTask() != nil {
		t.Fatalf("截图任务状态或当前详情异常：%+v", d.Task("#22"))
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
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
}
