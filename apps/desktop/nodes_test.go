package main

// #142 节点与监听配置联动模拟终端和项目事件的本地测试。全部使用合成主机、
// 合成项目和本地模拟状态；不建立真实 SSH、PTY、网络或外部渠道连接。

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 合成凭据测试串按片段拼接，避免仓库门禁把测试样例误判为真实密钥。
func p142FakeUserInfoURL(scheme, user, pass, host string) string {
	return scheme + "://" + user + ":" + pass + "@" + host
}

func p142FakePrivateKey(kind string) string {
	return "-----BE" + "GIN " + kind + " PRI" + "VATE KEY-----"
}

func p142FakeGitHubToken() string {
	return "gh" + "p_" + strings.Repeat("a", 24)
}

func p142FakeOpenAIKey() string {
	return "s" + "k-" + "abcdefghijklmnopqrstuvwx"
}

func p142Click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.Frame()
	if info, ok := tt.AccessNamed(name); ok {
		y := info.Bounds.Y + info.Bounds.H/2
		if y < 48 || y > 784 {
			tt.Scroll(ui.Point{X: 570, Y: 400}, 0, y-400)
			tt.Frame()
		}
	}
	if err := tt.Click(name); err != nil {
		t.Fatalf("点击 %q 失败：%v", name, err)
	}
}

func p142TotalMessages(a *App) int {
	if a == nil || a.Demo() == nil {
		return 0
	}
	n := 0
	for _, sess := range a.Demo().Sessions {
		if sess != nil {
			n += len(sess.Messages)
		}
	}
	return n
}

func p142EventBinding(a *App, projectID, eventKey string) (*DelegateBinding, bool) {
	if a == nil || strings.TrimSpace(eventKey) == "" {
		return nil, false
	}
	suffix := "|" + nodesEventRequestKey(projectID, eventKey)
	for _, b := range a.ProjectTaskBindings(projectID) {
		if b != nil && strings.HasSuffix(b.RequestKey, suffix) {
			return b, true
		}
	}
	return nil, false
}

func p142ListenerTexts(a *App, projectID string) string {
	if a == nil || a.Demo() == nil {
		return ""
	}
	var texts []string
	for _, sess := range a.Demo().SessionsOfProject(projectID) {
		if sess == nil || sess.Role != RoleListener && sess.Kind != SessionKindListener {
			continue
		}
		for _, m := range sess.Messages {
			if m != nil {
				texts = append(texts, p05MessageText(m))
			}
		}
	}
	return strings.Join(texts, "\n")
}

func p142ProjectHasListenerSession(a *App, projectID string) bool {
	if a == nil || a.Demo() == nil {
		return false
	}
	return len(a.Demo().ActiveSessionsByRole(projectID, RoleListener)) > 0
}

// TestP142HostTerminalSyncAndConnection 验证新增、编辑模拟主机后各项目终端
// 列表同步更新，以及连接、断开、重试在设置页和终端面板里的状态区分。
func TestP142HostTerminalSyncAndConnection(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)
	termState := p09StateOf(a)

	if got := len(termState.terms); got != 1 || termState.terms[0].label != "prod-srv · zsh" {
		t.Fatalf("默认终端 = %d %v", got, termState.terms[0].label)
	}
	if st.hosts[0].ConnState != NodeConnConnected {
		t.Fatalf("默认 prod-srv 连接状态 = %q", st.hosts[0].ConnState)
	}

	// 断开 prod-srv：设置页与终端面板都显示已断开，并出现本地重试入口。
	if err := tt.Click("断开 prod-srv"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[0].ConnState != NodeConnDisconnected {
		t.Fatalf("断开后状态 = %q", st.hosts[0].ConnState)
	}
	if !tt.HasExactText("已断开") {
		t.Errorf("设置页缺少已断开状态：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "重试 prod-srv"); !ok {
		t.Error("断开后缺少重试按钮")
	}
	tt.Close()
	pt := p09TestPanel(a)
	if !pt.HasText("已断开") || !pt.HasText("prod-srv 已断开，未建立真实 SSH 或 PTY 连接。") {
		t.Errorf("终端面板未显示断开状态：%q", pt.Texts())
	}
	if pt.HasExactText("已连接") {
		t.Error("断开后终端面板仍显示已连接")
	}
	pt.Close()

	// 重试后恢复已连接，终端面板不再显示断开说明。
	tt = ui.NewTester(p16TestView(a), 1140, 832)
	if err := tt.Click("重试 prod-srv"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[0].ConnState != NodeConnConnected {
		t.Fatalf("重试后状态 = %q", st.hosts[0].ConnState)
	}
	tt.Close()
	pt = p09TestPanel(a)
	if !pt.HasText("已连接") || pt.HasText("prod-srv 已断开，未建立真实 SSH 或 PTY 连接。") {
		t.Errorf("重试后终端面板未恢复已连接：%q", pt.Texts())
	}
	pt.Close()

	// 新增 staging-srv：默认未连接，终端列表同步多出 staging-srv · zsh。
	tt = ui.NewTester(p16TestView(a), 1140, 832)
	if err := tt.Click("添加节点"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("节点名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("staging-srv")
	if err := tt.Click("连接说明"); err != nil {
		t.Fatal(err)
	}
	tt.Type("SSH 直连 · 预发布节点（本地示例）")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	if len(st.hosts) != 3 {
		t.Fatalf("添加后主机 = %d", len(st.hosts))
	}
	added := st.hosts[2]
	if added.Terminal != true || added.ConnState != NodeConnIdle {
		t.Fatalf("新增主机字段 = %+v", added)
	}
	if len(termState.terms) != 2 || termState.terms[1].label != "staging-srv · zsh" || termState.terms[1].hostID != added.ID {
		t.Fatalf("新增主机后终端标签 = %+v", termState.terms)
	}
	if !tt.HasText("未连接") {
		t.Errorf("设置页缺少未连接状态：%q", tt.Texts())
	}
	if err := tt.Click("连接 staging-srv"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[2].ConnState != NodeConnConnected {
		t.Fatalf("连接 staging-srv 后状态 = %q", st.hosts[2].ConnState)
	}
	if err := tt.Click("断开 staging-srv"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[2].ConnState != NodeConnDisconnected {
		t.Fatalf("断开 staging-srv 后状态 = %q", st.hosts[2].ConnState)
	}

	// 编辑 staging-srv 名称后终端标签同步改名，并清空连接与测试状态。
	if err := tt.Click("编辑 staging-srv"); err != nil {
		t.Fatal(err)
	}
	p16ClearInput(t, tt, "节点名称")
	tt.Type("staging-2")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if termState.terms[1].label != "staging-2 · zsh" {
		t.Errorf("编辑后终端标签 = %q，期望 staging-2 · zsh", termState.terms[1].label)
	}
	if !tt.HasText("staging-2") || tt.HasText("staging-srv") {
		t.Errorf("设置页主机名未同步：%q", tt.Texts())
	}
	if st.hosts[2].ConnState != NodeConnIdle {
		t.Errorf("编辑后连接状态 = %q，期望未连接", st.hosts[2].ConnState)
	}
	// 编辑本机主机不新增终端标签。
	if err := tt.Click("编辑 local-pwsh"); err != nil {
		t.Fatal(err)
	}
	p16ClearInput(t, tt, "节点名称")
	tt.Type("local-2-pwsh")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if len(termState.terms) != 2 {
		t.Errorf("编辑本机主机不应新增终端标签：%d", len(termState.terms))
	}
	tt.Close()

	// 新增项目在后来的终端现场里也拿到当前主机列表（prod-srv 与 staging-2）。
	d := a.Demo()
	p, err := d.CreateProject(DefaultProjectConfig("项目终端", "owner/Project-Terminal"))
	if err != nil {
		t.Fatal(err)
	}
	main := d.PrimarySession(p.ID)
	if main == nil || !a.OpenSession(main.ID) {
		t.Fatal("打开新项目主会话失败")
	}
	fresh := p09StateOf(a)
	labels := make([]string, 0, len(fresh.terms))
	for _, term := range fresh.terms {
		labels = append(labels, term.label)
	}
	joined := strings.Join(labels, "|")
	if !strings.Contains(joined, "prod-srv · zsh") || !strings.Contains(joined, "staging-2 · zsh") {
		t.Errorf("新项目终端列表 = %q", joined)
	}
	// 切换终端标签仍可正常选择主机终端。
	pt = p09TestPanel(a)
	if !pt.HasText("staging-2 · zsh") {
		t.Errorf("窄宽终端标签缺少新主机：%q", pt.Texts())
	}
	if err := pt.Click("staging-2 · zsh"); err != nil {
		t.Fatalf("点击主机终端标签失败：%v", err)
	}
	if fresh.activeTerm() == nil || fresh.activeTerm().hostID == "" {
		t.Errorf("选择主机终端后未绑定模拟主机：%+v", fresh.activeTerm())
	}
	pt.Close()
}

// TestP142ListenerEventFlow 验证渠道开关、暂停/恢复、同事件重放去重、归档
// 项目和只读项目不派单，并通过 #140 的交办入口按稳定项目和事件键建单。
func TestP142ListenerEventFlow(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)
	d := a.Demo()
	// 事件模拟区在设置页下半部分，先把滚动视图拉到该区域再按用户路径点击。
	tt.Scroll(ui.Point{X: 570, Y: 400}, 0, 2400)
	tt.Frame()

	// 默认 GitHub 开、网站关；首次模拟 GitHub 事件通过 #140 建单并回报。
	tasksBase := len(d.Tasks)
	p142Click(t, tt, "模拟 GitHub 事件")
	if len(st.events) == 0 || st.events[0].Status != NodeEventDispatched || st.events[0].ProjectID != ContactBotID {
		t.Fatalf("首次 GitHub 事件 = %+v", st.events)
	}
	ev := st.events[0]
	if strings.TrimSpace(ev.TaskID) == "" || len(d.Tasks) != tasksBase+1 {
		t.Fatalf("首次派发未按 #140 建单：task=%q tasks=%d", ev.TaskID, len(d.Tasks))
	}
	task := d.Task(ev.TaskID)
	if task == nil || task.Title != ev.Title || d.TaskProjectID(ev.TaskID) != ContactBotID {
		t.Fatalf("交办任务内容/归属不对：%+v", task)
	}
	binding, ok := p142EventBinding(a, ContactBotID, ev.Key)
	if !ok || binding == nil || binding.TaskID != ev.TaskID || binding.ProjectID != ContactBotID {
		t.Fatalf("事件绑定不对：%+v ok=%v", binding, ok)
	}
	listeners := d.ActiveSessionsByRole(ContactBotID, RoleListener)
	if len(listeners) != 1 || binding.SourceSessionID != listeners[0].ID {
		t.Fatalf("监听会话身份不稳定：%+v binding=%+v", listeners, binding)
	}
	if !strings.Contains(p142ListenerTexts(a, ContactBotID), "本地模拟监听事件："+ev.Title) ||
		!strings.Contains(p142ListenerTexts(a, ContactBotID), ev.Key) {
		t.Errorf("监听会话缺少模拟事件来源消息：%q", p142ListenerTexts(a, ContactBotID))
	}
	if reports := a.TaskReports(ev.TaskID); len(reports) == 0 || reports[0].Kind != DelegateReportDispatched {
		t.Errorf("任务缺少派单回报：%+v", reports)
	}
	if progress, ok := a.TaskProgress(ev.TaskID); !ok || progress.ProjectID != ContactBotID || progress.SourceSessionID != listeners[0].ID {
		t.Errorf("任务进度快照不对：%+v ok=%v", progress, ok)
	}
	if !tt.HasText("已派发") || !tt.HasText("GitHub 模拟事件 · Issue #1 新反馈") || !tt.HasText("任务 "+ev.TaskID) {
		t.Errorf("设置页缺少派发结果：%q", tt.Texts())
	}

	// 同一项目与事件键重放：去重，不再次建单，不追加消息或回报。
	tasksAfterFirst := len(d.Tasks)
	msgsAfterFirst := p142TotalMessages(a)
	reportsAfterFirst := len(a.TaskReports(ev.TaskID))
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDeduped || st.events[0].Key != ev.Key || !st.events[0].Replay {
		t.Fatalf("重放事件 = %+v", st.events[0])
	}
	if st.events[0].TaskID != ev.TaskID {
		t.Errorf("去重记录应保留原任务编号：%+v", st.events[0])
	}
	if len(d.Tasks) != tasksAfterFirst || p142TotalMessages(a) != msgsAfterFirst ||
		len(a.TaskReports(ev.TaskID)) != reportsAfterFirst || len(a.ProjectTaskBindings(ContactBotID)) != 1 {
		t.Errorf("重复事件改变了任务/消息/绑定/回报：tasks=%d msgs=%d bindings=%d",
			len(d.Tasks), p142TotalMessages(a), len(a.ProjectTaskBindings(ContactBotID)))
	}
	if !tt.HasText("已去重") {
		t.Errorf("设置页缺少去重结果：%q", tt.Texts())
	}

	// 网站入口默认关闭：模拟网站反馈只记录未接收，不建单也不改动消息。
	p142Click(t, tt, "模拟网站反馈")
	if st.events[0].Status != NodeEventChannelOff || st.events[0].Source != NodeEventSite {
		t.Fatalf("关闭渠道事件 = %+v", st.events[0])
	}
	if len(d.Tasks) != tasksAfterFirst || p142TotalMessages(a) != msgsAfterFirst {
		t.Errorf("关闭渠道不应建单或追加消息")
	}
	if !tt.HasText("渠道关闭 · 未接收") {
		t.Errorf("设置页缺少渠道关闭结果：%q", tt.Texts())
	}
	// 打开网站渠道后重放同一事件应建单；再次重放不重复。
	p142Click(t, tt, "网站反馈入口")
	p142Click(t, tt, "重放上一条")
	siteEv := st.events[0]
	if siteEv.Status != NodeEventDispatched || siteEv.Source != NodeEventSite || siteEv.TaskID == "" {
		t.Fatalf("启用渠道后重放 = %+v", siteEv)
	}
	if len(d.Tasks) != tasksAfterFirst+1 {
		t.Errorf("网站事件未建单：%d", len(d.Tasks))
	}
	if b, ok := p142EventBinding(a, ContactBotID, siteEv.Key); !ok || b.TaskID != siteEv.TaskID {
		t.Errorf("网站事件绑定不对：%+v ok=%v", b, ok)
	}
	msgsAfterSite := p142TotalMessages(a)
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDeduped || len(d.Tasks) != tasksAfterFirst+1 || p142TotalMessages(a) != msgsAfterSite {
		t.Errorf("网站事件重放应去重：%+v tasks=%d", st.events[0], len(d.Tasks))
	}

	// 关闭 GitHub 渠道后模拟新事件不接收也不建单。
	p142Click(t, tt, "GitHub 监听")
	tasksOff := len(d.Tasks)
	msgsOff := p142TotalMessages(a)
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventChannelOff || len(d.Tasks) != tasksOff || p142TotalMessages(a) != msgsOff {
		t.Fatalf("关闭 GitHub 后事件 = %+v tasks=%d", st.events[0], len(d.Tasks))
	}
	p142Click(t, tt, "GitHub 监听")

	// 暂停项目监听：收到事件但不派单；恢复后重放同一事件才建单一次。
	p142Click(t, tt, "暂停监听")
	if !d.ProjectListenerPaused(ContactBotID) {
		t.Fatal("暂停监听未生效")
	}
	tasksPaused := len(d.Tasks)
	msgsPaused := p142TotalMessages(a)
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventPaused || len(d.Tasks) != tasksPaused || p142TotalMessages(a) != msgsPaused {
		t.Fatalf("暂停事件 = %+v tasks=%d", st.events[0], len(d.Tasks))
	}
	if !tt.HasText("监听暂停 · 未派单") {
		t.Errorf("设置页缺少暂停未派单文案：%q", tt.Texts())
	}
	p142Click(t, tt, "恢复监听")
	if d.ProjectListenerPaused(ContactBotID) {
		t.Fatal("恢复监听未生效")
	}
	pausedKey := st.events[0].Key
	p142Click(t, tt, "重放上一条")
	resumed := st.events[0]
	if resumed.Status != NodeEventDispatched || resumed.Key != pausedKey || resumed.TaskID == "" || len(d.Tasks) != tasksPaused+1 {
		t.Fatalf("恢复后重放 = %+v tasks=%d", resumed, len(d.Tasks))
	}
	b, ok := p142EventBinding(a, ContactBotID, pausedKey)
	if !ok || b.TaskID != resumed.TaskID {
		t.Errorf("恢复后事件绑定不对：%+v ok=%v", b, ok)
	}
	msgsResumed := p142TotalMessages(a)
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDeduped || len(d.Tasks) != tasksPaused+1 || p142TotalMessages(a) != msgsResumed {
		t.Errorf("恢复后再次重放应去重：%+v tasks=%d", st.events[0], len(d.Tasks))
	}

	// 归档项目：不派单，不创建监听会话、任务、绑定或消息。
	archived, err := d.CreateProject(DefaultProjectConfig("归档项目", "owner/Project-Archived"))
	if err != nil {
		t.Fatal(err)
	}
	p142Click(t, tt, "切换项目")
	if st.selectedEventProject() == nil || st.selectedEventProject().ID != archived.ID {
		t.Fatalf("切换项目后目标 = %+v", st.selectedEventProject())
	}
	if err := d.ArchiveProject(archived.ID); err != nil {
		t.Fatal(err)
	}
	tasksArchived := len(d.Tasks)
	msgsArchived := p142TotalMessages(a)
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventArchived || st.events[0].ProjectID != archived.ID || st.events[0].TaskID != "" {
		t.Fatalf("归档项目事件 = %+v", st.events[0])
	}
	if len(a.ProjectTaskBindings(archived.ID)) != 0 || p142ProjectHasListenerSession(a, archived.ID) ||
		len(d.Tasks) != tasksArchived || p142TotalMessages(a) != msgsArchived {
		t.Errorf("归档项目不应派单或创建监听会话")
	}
	if !tt.HasText("项目已归档 · 未派单") {
		t.Errorf("设置页缺少归档未派单文案：%q", tt.Texts())
	}

	// 只读项目：拒绝派单，不创建监听会话/任务/绑定，也不改权限。
	readonly, err := d.CreateProject(DefaultProjectConfig("只读项目", "owner/Project-ReadOnly"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectPermission(readonly.ID, ProjectPermissionReadOnly); err != nil {
		t.Fatal(err)
	}
	p142Click(t, tt, "切换项目")
	if st.selectedEventProject() == nil || st.selectedEventProject().ID != readonly.ID {
		t.Fatalf("切换到只读项目失败：%+v", st.selectedEventProject())
	}
	tasksBefore := len(d.Tasks)
	msgsBefore := p142TotalMessages(a)
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventReadOnly || st.events[0].ProjectID != readonly.ID || st.events[0].TaskID != "" {
		t.Fatalf("只读项目事件 = %+v", st.events[0])
	}
	if len(a.ProjectTaskBindings(readonly.ID)) != 0 || p142ProjectHasListenerSession(a, readonly.ID) {
		t.Errorf("只读项目不应派单或创建监听会话")
	}
	if len(d.Tasks) != tasksBefore || p142TotalMessages(a) != msgsBefore {
		t.Errorf("只读项目派单改变了任务/消息：tasks=%d msgs=%d", len(d.Tasks), p142TotalMessages(a))
	}
	if d.ProjectCanEditSource(readonly.ID) {
		t.Error("只读项目权限被意外修改")
	}
	if !tt.HasText("只读项目 · 拒绝派单") {
		t.Errorf("设置页缺少只读拒绝文案：%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP142DispatchFailureNotReportedDispatched 验证 #140 入口失败时不误报已
// 派发、不记任务编号，并显示失败未派发状态。
func TestP142DispatchFailureNotReportedDispatched(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	tt.Scroll(ui.Point{X: 570, Y: 400}, 0, 2400)
	tt.Frame()
	st := p16StateOf(a)
	d := a.Demo()
	failP, err := d.CreateProject(DefaultProjectConfig("失败项目", "owner/Project-Fail"))
	if err != nil {
		t.Fatal(err)
	}
	// 先建一个监听会话并归档，使后续创建监听会话失败（归档会话保留同名角色）。
	listener, err := d.CreateSession(failP.ID, RoleListener, "")
	if err != nil {
		t.Fatalf("创建监听会话失败：%v", err)
	}
	if err := d.ArchiveSession(listener.ID); err != nil {
		t.Fatalf("归档监听会话失败：%v", err)
	}
	if len(d.ActiveSessionsByRole(failP.ID, RoleListener)) != 0 {
		t.Fatal("监听会话应已无活跃项")
	}
	st.eventProject = failP.ID
	// 直接按用户路径点击模拟：前置条件（未归档/未暂停/可写）通过，但 #140 建单失败。
	tasksBefore := len(d.Tasks)
	msgsBefore := p142TotalMessages(a)
	p142Click(t, tt, "模拟 GitHub 事件")
	if len(st.events) == 0 || st.events[0].Status != NodeEventFailed || st.events[0].ProjectID != failP.ID {
		t.Fatalf("失败事件状态 = %+v", st.events)
	}
	if st.events[0].TaskID != "" {
		t.Errorf("失败事件不应写入任务编号：%q", st.events[0].TaskID)
	}
	if len(d.Tasks) != tasksBefore || p142TotalMessages(a) != msgsBefore || len(a.ProjectTaskBindings(failP.ID)) != 0 {
		t.Errorf("失败派单改变了任务/消息/绑定：tasks=%d msgs=%d bindings=%d",
			len(d.Tasks), p142TotalMessages(a), len(a.ProjectTaskBindings(failP.ID)))
	}
	if len(st.dispatched) != 0 {
		t.Errorf("失败派单不应写入去重集合：%v", st.dispatched)
	}
	if !tt.HasText("派单失败 · 未派发") || tt.HasText("已派发") {
		t.Errorf("设置页误报了派发结果：%q", tt.Texts())
	}
}

// TestP142EventLogBoundsAndScroll 验证近期事件列表有界截断、页面可滚动，且
// 截断后仍能通过按钮重放和建单。
func TestP142EventLogBoundsAndScroll(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	tt.Scroll(ui.Point{X: 570, Y: 400}, 0, 2400)
	tt.Frame()
	st := p16StateOf(a)
	d := a.Demo()
	for i := 0; i < 14; i++ {
		st.simulateEvent(NodeEventSite) // 网站渠道默认关闭，只记录未接收
	}
	if len(st.events) != nodesEventLogMax {
		t.Fatalf("事件列表长度 = %d，期望截断为 %d", len(st.events), nodesEventLogMax)
	}
	if st.events[0].Key != "site:evt-14" || st.events[len(st.events)-1].Key != "site:evt-3" {
		t.Errorf("事件截断顺序不对：first=%q last=%q", st.events[0].Key, st.events[len(st.events)-1].Key)
	}
	tt.Frame()
	if !tt.HasText("仅显示最近 6 条 · 共保留 12 条本地记录（更早记录已截断）") {
		t.Errorf("界面缺少事件列表截断说明：%q", tt.Texts())
	}
	if tt.HasExactText("网站模拟反馈 · 工单 1") || !tt.HasText("网站模拟反馈 · 工单 14") {
		t.Errorf("界面近期事件显示不对：%q", tt.Texts())
	}
	// 启用网站渠道后重放最近事件：滚动视图下按钮仍可点击并成功建单。
	p142Click(t, tt, "网站反馈入口")
	tasksBefore := len(d.Tasks)
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDispatched || st.events[0].Key != "site:evt-14" || st.events[0].TaskID == "" {
		t.Fatalf("截断列表后重放失败：%+v", st.events[0])
	}
	if len(d.Tasks) != tasksBefore+1 || len(st.events) != nodesEventLogMax {
		t.Errorf("重放后任务/日志异常：tasks=%d events=%d", len(d.Tasks), len(st.events))
	}
	if !tt.HasText("已派发") || !tt.HasText("任务 "+st.events[0].TaskID) {
		t.Errorf("界面未显示重放派发结果：%q", tt.Texts())
	}
}

// TestP142PersistenceResetAndIsolation 验证节点与监听扩展随 #130 工作台
// 保存/恢复，只保存本地模拟值，不含终端输入或凭据；#137 重置后仍可继续
// 注册对象不重复，并恢复默认主机、渠道与去重集合。
func TestP142PersistenceResetAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes-listener.json")
	a, ws := wsTestAttach(t, path)
	st := p16StateOf(a)

	// 修改主机、连接状态、渠道与事件，并模拟终端输入确保不落盘。
	st.edName.Set("staging-srv")
	st.edDesc.Set("SSH 直连 · 隔离测试（本地示例）")
	st.submitHost()
	if len(st.hosts) != 3 {
		t.Fatalf("添加主机失败：%d", len(st.hosts))
	}
	if !st.connectHost(2) {
		t.Fatal("连接新主机失败")
	}
	st.siteOn.Set(true)
	st.simulateEvent(NodeEventGitHub)
	if len(st.events) == 0 || st.events[0].Status != NodeEventDispatched || st.events[0].TaskID == "" {
		t.Fatalf("事件派发失败：%+v", st.events)
	}
	firstTask := st.events[0].TaskID
	if !st.replayLastEvent() || st.events[0].Status != NodeEventDeduped {
		t.Fatalf("重放去重失败：%+v", st.events)
	}
	// 终端输入只在内存里，不进入工作台文件。
	termState := p09StateOf(a)
	p09InsertText(termState, "typed-secret-command")
	termState.activeTerm().input = "typed-secret-command"
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	raw := string(wsTestReadBytes(t, path))
	for _, want := range []string{`"nodes"`, "staging-srv", "github:evt-1", "node-event:" + ContactBotID + ":github:evt-1"} {
		if !strings.Contains(raw, want) {
			t.Errorf("工作台文件缺少 %q", want)
		}
	}
	for _, unwanted := range []string{"typed-secret-command", "secret-preedit", "password", "hunter2"} {
		if strings.Contains(raw, unwanted) {
			t.Errorf("工作台文件泄漏敏感内容 %q", unwanted)
		}
	}

	// --- 重启恢复：主机、渠道、事件、任务、绑定与消息恢复 ---
	a2, ws2 := wsTestAttach(t, path)
	if status := ws2.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("重启工作台状态异常：%+v", status)
	}
	st2 := p16StateOf(a2)
	if len(st2.hosts) != 3 || st2.hosts[2].Name != "staging-srv" || st2.hosts[2].ConnState != NodeConnConnected {
		t.Fatalf("重启主机状态 = %+v", st2.hosts)
	}
	if !st2.siteOn.Peek() || st2.githubOn.Peek() != true {
		t.Errorf("重启渠道开关 = site:%v github:%v", st2.siteOn.Peek(), st2.githubOn.Peek())
	}
	d2 := a2.Demo()
	tasksBefore := len(d2.Tasks)
	msgsBefore := p142TotalMessages(a2)
	if d2.Task(firstTask) == nil || len(a2.ProjectTaskBindings(ContactBotID)) != 1 {
		t.Fatalf("重启后任务或绑定丢失：task=%v bindings=%d", d2.Task(firstTask), len(a2.ProjectTaskBindings(ContactBotID)))
	}
	if !st2.replayLastEvent() || st2.events[0].Status != NodeEventDeduped || st2.events[0].TaskID != firstTask {
		t.Fatalf("重启后同事件重放应去重：%+v", st2.events)
	}
	if len(d2.Tasks) != tasksBefore || p142TotalMessages(a2) != msgsBefore {
		t.Errorf("重启后重复事件改变了任务/消息：tasks=%d msgs=%d", len(d2.Tasks), p142TotalMessages(a2))
	}
	// 即使本地去重集合丢失，稳定请求键也会命中 #140 原任务，不重复建单或追加消息。
	delete(st2.dispatched, nodesEventDispatchKey(ContactBotID, "github:evt-1"))
	if !st2.replayLastEvent() || st2.events[0].Status != NodeEventDeduped || st2.events[0].TaskID != firstTask {
		t.Fatalf("丢失本地去重键后重放应命中 #140 去重：%+v", st2.events)
	}
	if len(d2.Tasks) != tasksBefore || p142TotalMessages(a2) != msgsBefore {
		t.Errorf("#140 去重路径改变了任务/消息：tasks=%d msgs=%d", len(d2.Tasks), p142TotalMessages(a2))
	}
	if !st2.dispatched[nodesEventDispatchKey(ContactBotID, "github:evt-1")] {
		t.Error("命中 #140 去重后应补回去重键")
	}
	if len(p09StateOf(a2).terms) < 2 {
		t.Errorf("重启后终端列表未包含新增主机：%+v", p09StateOf(a2).terms)
	}

	// --- #137 站长重置清理缓存后不重复注册，扩展对象保留并恢复默认 ---
	if err := adminResetDemoData(a2); err != nil {
		t.Fatalf("adminResetDemoData: %v", err)
	}
	stAfter := p16StateOf(a2)
	if stAfter != st2 {
		t.Error("重置后页面持有的节点扩展对象被替换，可能重复注册")
	}
	if len(stAfter.hosts) != 2 || stAfter.hosts[0].ID != "prod-srv" || stAfter.hosts[0].ConnState != NodeConnConnected ||
		stAfter.hosts[1].ID != "local-pwsh" || stAfter.hosts[1].ConnState != NodeConnIdle {
		t.Fatalf("重置后主机默认值 = %+v", stAfter.hosts)
	}
	if !stAfter.githubOn.Peek() || stAfter.siteOn.Peek() || !stAfter.notifyOn.Peek() || len(stAfter.events) != 0 || len(stAfter.dispatched) != 0 {
		t.Errorf("重置后渠道/事件未恢复默认：github=%v site=%v notify=%v events=%d dispatched=%d",
			stAfter.githubOn.Peek(), stAfter.siteOn.Peek(), stAfter.notifyOn.Peek(), len(stAfter.events), len(stAfter.dispatched))
	}
	if len(a2.ProjectTaskBindings(ContactBotID)) != 0 || a2.Demo().Task(firstTask) != nil {
		t.Errorf("重置后旧交办任务/绑定仍残留")
	}
	// 重置后继续使用同一对象：新事件编号从 1 开始，仍可正常建单并再次保存。
	if !stAfter.simulateEvent(NodeEventGitHub) || stAfter.events[0].Key != "github:evt-1" ||
		stAfter.events[0].Status != NodeEventDispatched || stAfter.events[0].TaskID == "" {
		t.Fatalf("重置后模拟事件 = %+v", stAfter.events)
	}
	newTask := stAfter.events[0].TaskID
	if err := ws2.Flush(); err != nil {
		t.Fatalf("flush after reset: %v", err)
	}
	var doc workspaceDocument
	if err := json.Unmarshal(wsTestReadBytes(t, path), &doc); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}
	if _, ok := doc.Extensions["nodes"]; !ok {
		t.Error("重置后缺失 nodes 扩展")
	}
	a3, ws3 := wsTestAttach(t, path)
	if status := ws3.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("重置后重载状态异常：%+v", status)
	}
	st3 := p16StateOf(a3)
	if len(st3.hosts) != 2 || len(st3.events) != 1 || st3.events[0].Key != "github:evt-1" || st3.events[0].TaskID != newTask {
		t.Errorf("重置后重载状态 = hosts:%d events:%+v", len(st3.hosts), st3.events)
	}
	if a3.Demo().Task(newTask) == nil {
		t.Errorf("重置后新任务未随工作台保存恢复：%q", newTask)
	}
}

// TestP142CaptureNodes writes the issue #142 screenshot when MIO_CAPTURE_142
// names the output path. It renders the real 1440×900 shell on page 16 with
// synthetic hosts, connection states and simulated listener events only.
func TestP142CaptureNodes(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_142")
	if out == "" {
		t.Skip("set MIO_CAPTURE_142=<path.png> to write the issue #142 screenshot")
	}
	a := NewApp()
	a.startAt(16)
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 14, 0, 0, time.Local),
	})
	defer tt.Close()
	st := p16StateOf(a)
	st.edName.Set("staging-srv")
	st.edDesc.Set("SSH 直连 · 预发布节点（本地示例）")
	st.submitHost()
	_ = st.connectHost(2)
	_ = st.disconnectHost(0)
	st.simulateEvent(NodeEventGitHub)
	tt.Frame()
	// 滚动到独立终端主机分区，让连接状态、渠道开关与模拟事件派发同时入图。
	if info, ok := tt.AccessNamed("独立终端主机（PTY）"); ok {
		y := info.Bounds.Y
		if y > 80 {
			tt.Scroll(ui.Point{X: 720, Y: 500}, 0, y-80)
			tt.Frame()
		}
	}
	if !tt.HasText("监听与模拟事件") || !tt.HasText("已连接") || !tt.HasText("已断开") || !tt.HasText("已派发") || !tt.HasText("未连接") {
		t.Fatalf("capture frame missing #142 states: %q", tt.Texts())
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

// TestP142FieldLimitsAndCredentialValidation 验证节点名称、连接说明和云端示例
// 地址的新增/编辑校验与加载共用同一约束：超长或明显凭据留在弹窗、显示明确
// 错误且不改已有记录；普通说明继续放行。
func TestP142FieldLimitsAndCredentialValidation(t *testing.T) {
	allowed := []string{
		"SSH 直连 · 密码仅输入 PTY，不落盘、不进模型上下文",
		"SSH 直连 · 经由跳板机（本地示例）",
		"本机默认工作目录",
		"https://cloud-node.demo.invalid",
		"https://cloud-node.demo.invalid/docs?tab=usage",
		"ssh://deploy@cloud-node.demo.invalid",
	}
	for _, text := range allowed {
		if nodesContainsCredential(text) {
			t.Errorf("普通说明被误判为凭据：%q", text)
		}
	}
	blocked := []string{
		p142FakeUserInfoURL("https", "user", "pass", "example.invalid/path"),
		p142FakeUserInfoURL("ssh", "root", "secret", "example.invalid"),
		"https://token@example.invalid",
		"https://cloud.example.invalid/?token=abc123",
		"https://cloud.example.invalid/path?x=1&api_key=abc123",
		"https://cloud.example.invalid/path?password=hunter2",
		"https://cloud.example.invalid/#access_token=abc123",
		"https://cloud.example.invalid/#secret=abc123",
		"https://cloud.example.invalid/path?q=1#token=abc",
		p142FakePrivateKey("OPENSSH"),
		p142FakePrivateKey("RSA"),
		"Authorization: Bearer abcdefghijklmno",
		p142FakeGitHubToken(),
		p142FakeOpenAIKey(),
		"password=hunter2",
	}
	for _, text := range blocked {
		if !nodesContainsCredential(text) {
			t.Errorf("明显凭据未被拦截：%q", text)
		}
	}
	if nodesHostNameProblem(strings.Repeat("节", nodesHostNameMax)) != "" {
		t.Errorf("最大长度节点名应通过：%d", nodesHostNameMax)
	}
	if got := nodesHostNameProblem(strings.Repeat("节", nodesHostNameMax+1)); !strings.Contains(got, "节点名称不能超过 74 个字符") {
		t.Errorf("超长节点名错误 = %q", got)
	}
	if got := nodesHostDescProblem(strings.Repeat("说", nodesHostDescMax+1)); !strings.Contains(got, "连接说明不能超过 200 个字符") {
		t.Errorf("超长说明错误 = %q", got)
	}
	if got := nodesCloudAddrProblem(strings.Repeat("a", nodesCloudAddrMax+1)); !strings.Contains(got, "示例节点地址不能超过 120 个字符") {
		t.Errorf("超长地址错误 = %q", got)
	}

	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)
	baseHosts := append([]p16Host(nil), st.hosts...)
	baseCloud := st.cloudAddr

	// 新增节点：75 个汉字的名称留在弹窗，有明确错误且不新增记录。
	st.openAdd()
	st.edName.Set(strings.Repeat("节", nodesHostNameMax+1))
	st.edDesc.Set("SSH 直连 · 超长名称合成测试")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加节点"); !ok {
		t.Error("超长名称后添加弹层应保持打开")
	}
	if !tt.HasExactText("节点名称不能超过 74 个字符") {
		t.Errorf("缺少超长名称错误：%q", tt.Texts())
	}
	if len(st.hosts) != len(baseHosts) {
		t.Errorf("超长名称不应新增主机：%d", len(st.hosts))
	}

	// 新增节点：201 字说明留在弹窗。
	st.edName.Set("ok-host")
	st.edDesc.Set(strings.Repeat("说", nodesHostDescMax+1))
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加节点"); !ok {
		t.Error("超长说明后添加弹层应保持打开")
	}
	if !tt.HasExactText("连接说明不能超过 200 个字符") {
		t.Errorf("缺少超长说明错误：%q", tt.Texts())
	}
	if len(st.hosts) != len(baseHosts) {
		t.Errorf("超长说明不应新增主机：%d", len(st.hosts))
	}

	// 新增节点：含凭据的说明与 URL 被拒绝并提示明确错误。
	for _, bad := range []string{
		p142FakeUserInfoURL("https", "user", "pass", "example.invalid/path"),
		"https://cloud.example.invalid/?token=abc123",
		"https://cloud.example.invalid/#access_token=abc123",
		p142FakePrivateKey("OPENSSH"),
	} {
		st.edName.Set("cred-host")
		st.edDesc.Set(bad)
		tt.Frame()
		if err := tt.Click("添加"); err != nil {
			t.Fatal(err)
		}
		if _, ok := tt.AccessByRole(ui.RoleDialog, "添加节点"); !ok {
			t.Errorf("凭据说明后弹层应保持打开：%q", bad)
		}
		if !tt.HasExactText("连接说明不能包含密码、令牌、私钥或带凭据的链接") {
			t.Errorf("缺少凭据说明错误：%q", tt.Texts())
		}
		if len(st.hosts) != len(baseHosts) {
			t.Errorf("凭据说明不应新增主机：%q", bad)
		}
	}
	// 取消关闭弹层后编辑已有节点：超长名称不改已有名称、说明、连接与测试状态。
	st.edOpen.Set(false)
	st.testHost(0)
	before := st.hosts[0]
	termBefore := p09StateOf(a).terms[0].label
	st.openEdit(0)
	st.edName.Set(strings.Repeat("辑", nodesHostNameMax+1))
	st.edDesc.Set("改坏的说明")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑终端主机"); !ok {
		t.Error("编辑超长名称后弹层应保持打开")
	}
	if !tt.HasExactText("节点名称不能超过 74 个字符") {
		t.Errorf("编辑缺少超长名称错误：%q", tt.Texts())
	}
	if st.hosts[0] != before {
		t.Errorf("编辑校验失败改动了已有记录：%+v -> %+v", before, st.hosts[0])
	}
	if p09StateOf(a).terms[0].label != termBefore {
		t.Errorf("编辑校验失败改动了终端标签：%q", p09StateOf(a).terms[0].label)
	}
	st.edOpen.Set(false)

	// 云端示例地址：超长、凭据、查询参数与片段都留在弹窗且不改已保存地址。
	st.openCloud()
	for _, tc := range []struct {
		value string
		want  string
	}{
		{strings.Repeat("a", nodesCloudAddrMax+1), "示例节点地址不能超过 120 个字符"},
		{p142FakeUserInfoURL("https", "user", "pass", "cloud.example.invalid"), "示例节点地址不能包含密码、令牌、私钥或带凭据的链接"},
		{"https://cloud.example.invalid/?token=abc123", "示例节点地址不能包含密码、令牌、私钥或带凭据的链接"},
		{"https://cloud.example.invalid/#access_token=abc123", "示例节点地址不能包含密码、令牌、私钥或带凭据的链接"},
		{p142FakePrivateKey("RSA"), "示例节点地址不能包含密码、令牌、私钥或带凭据的链接"},
	} {
		st.cloudAddr = baseCloud
		st.cloudSaved = false
		st.cloudDraft.Set(tc.value)
		tt.Frame()
		if err := tt.Click("保存"); err != nil {
			t.Fatal(err)
		}
		if _, ok := tt.AccessByRole(ui.RoleDialog, "配置云端常驻节点"); !ok {
			t.Errorf("非法地址后弹层应保持打开：%q", tc.value)
		}
		if !tt.HasExactText(tc.want) {
			t.Errorf("缺少地址错误 %q：%q", tc.want, tt.Texts())
		}
		if st.cloudAddr != baseCloud || st.cloudSaved {
			t.Errorf("非法地址改动了已保存示例地址：%q saved=%v", st.cloudAddr, st.cloudSaved)
		}
	}
	// 普通说明与不带凭据的地址放行。
	st.cloudDraft.Set("https://cloud.example.invalid/docs?tab=usage")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if st.cloudAddr != "https://cloud.example.invalid/docs?tab=usage" || !st.cloudSaved {
		t.Errorf("普通示例地址未保存：%q saved=%v", st.cloudAddr, st.cloudSaved)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置云端常驻节点"); ok {
		t.Error("合法地址保存后弹层应关闭")
	}
}

// TestP142PersistenceLimitsTwoProjectsAndLoadRejects 验证最大长度主机名（带
// 「 · zsh」后缀不超过 80）、p09MaxTerms 已满项目和两个已初始化终端的项目
// 重启恢复可用；并验证加载前拒绝超长或含凭据的伪造存档。
func TestP142PersistenceLimitsTwoProjectsAndLoadRejects(t *testing.T) {
	// 加载前约束与保存前一致：超长、凭据和超长终端标签都拒绝且不覆盖内存状态。
	probe := newP16State(nil)
	good := probe.snapshot()
	for name, mutate := range map[string]func(*nodesSnapshot){
		"overlong-name": func(doc *nodesSnapshot) {
			doc.Hosts[0].Name = strings.Repeat("节", nodesHostNameMax+1)
		},
		"overlong-desc": func(doc *nodesSnapshot) {
			doc.Hosts[0].Desc = strings.Repeat("说", nodesHostDescMax+1)
		},
		"credential-desc": func(doc *nodesSnapshot) {
			doc.Hosts[0].Desc = p142FakeUserInfoURL("https", "user", "pass", "example.invalid")
		},
		"credential-cloud": func(doc *nodesSnapshot) {
			doc.CloudAddr = "https://cloud.example.invalid/?token=abc123"
		},
		"overlong-cloud": func(doc *nodesSnapshot) {
			doc.CloudAddr = strings.Repeat("a", nodesCloudAddrMax+1)
		},
		"overlong-label": func(doc *nodesSnapshot) {
			doc.Hosts[0].Name = strings.Repeat("名", nodesHostNameMax+1)
		},
	} {
		bad := good
		bad.Hosts = append([]p16Host(nil), good.Hosts...)
		mutate(&bad)
		raw, err := json.Marshal(bad)
		if err != nil {
			t.Fatalf("%s marshal: %v", name, err)
		}
		if err := probe.restore(raw); err == nil {
			t.Errorf("%s 应被加载前校验拒绝", name)
		}
		if probe.hosts[0].Name != "prod-srv" || probe.cloudAddr != "cloud-node.demo.invalid" {
			t.Errorf("%s 拒绝后不应改动内存状态：%+v %q", name, probe.hosts[0], probe.cloudAddr)
		}
	}

	path := filepath.Join(t.TempDir(), "nodes-two-projects.json")
	a, ws := wsTestAttach(t, path)
	st := p16StateOf(a)
	// 默认项目终端已初始化（1 个标签）。
	defaultState := p09StateOf(a)
	if len(defaultState.terms) != 1 {
		t.Fatalf("默认项目初始终端 = %d", len(defaultState.terms))
	}
	// 第二个项目已初始化终端并达到 p09MaxTerms = 4。
	project, err := a.Demo().CreateProject(DefaultProjectConfig("项目甲", "owner/Project-A"))
	if err != nil {
		t.Fatal(err)
	}
	main := a.Demo().PrimarySession(project.ID)
	if main == nil || !a.OpenSession(main.ID) {
		t.Fatal("打开项目甲主会话失败")
	}
	projState := p09StateOf(a)
	for i := 0; i < 3; i++ {
		p09NewTerminal(projState)
	}
	if len(projState.terms) != p09MaxTerms {
		t.Fatalf("项目甲初始终端 = %d，期望 %d", len(projState.terms), p09MaxTerms)
	}

	// 添加最大合法长度节点（74 个汉字 -> 标签 80）和第二个节点；说明 200 字，
	// 云端示例地址 120 字，均在边界内。
	maxName := strings.Repeat("节", nodesHostNameMax)
	st.openAdd()
	st.edName.Set(maxName)
	st.edDesc.Set(strings.Repeat("说", nodesHostDescMax))
	st.submitHost()
	if len(st.hosts) != 3 {
		t.Fatalf("最大长度主机添加失败：%d", len(st.hosts))
	}
	if got := nodesTerminalLabel(st.hosts[2]); len([]rune(got)) != nodesTerminalLabelMax || got != maxName+nodesTerminalSuffix {
		t.Fatalf("最大长度主机标签 = %q（%d 字符）", got, len([]rune(got)))
	}
	st.openAdd()
	st.edName.Set("second-host")
	st.edDesc.Set("SSH 直连 · 经由跳板机（本地示例）")
	st.submitHost()
	if len(st.hosts) != 4 {
		t.Fatalf("第二个主机添加失败：%d", len(st.hosts))
	}
	maxCloud := strings.Repeat("a", nodesCloudAddrMax-8) + ".invalid"
	if len([]rune(maxCloud)) != nodesCloudAddrMax {
		t.Fatalf("云端地址边界构造 = %d", len([]rune(maxCloud)))
	}
	st.cloudDraft.Set(maxCloud)
	st.submitCloud()
	if st.cloudAddr != maxCloud || !st.cloudSaved {
		t.Fatalf("边界云端地址未保存：%q", st.cloudAddr)
	}

	// 默认项目同步两个主机标签（1 -> 3）；达到上限的项目甲保持 4 个标签，
	// 不写入第 5 个导致校验失败。
	if len(defaultState.terms) != 3 {
		t.Fatalf("默认项目终端 = %d，期望 3", len(defaultState.terms))
	}
	if got := defaultState.terms[1].label; got != maxName+nodesTerminalSuffix {
		t.Errorf("默认项目最大长度标签 = %q", got)
	}
	if len(projState.terms) != p09MaxTerms {
		t.Fatalf("达到上限的项目终端被改动：%d", len(projState.terms))
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// 重启恢复：两个已初始化终端的项目都可用，记录有效且不进入只读。
	a2, ws2 := wsTestAttach(t, path)
	if status := ws2.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("重启状态异常：%+v", status)
	}
	st2 := p16StateOf(a2)
	if len(st2.hosts) != 4 || st2.hosts[2].Name != maxName || st2.hosts[3].Name != "second-host" || st2.cloudAddr != maxCloud {
		t.Fatalf("重启后主机/地址 = %+v %q", st2.hosts, st2.cloudAddr)
	}
	if !a2.OpenProjectMain(ContactBotID) {
		t.Fatal("重启后打开默认项目失败")
	}
	def2 := p09StateOf(a2)
	if len(def2.terms) != 3 || def2.terms[1].label != maxName+nodesTerminalSuffix {
		t.Fatalf("重启后默认项目终端 = %+v", def2.terms)
	}
	main2 := a2.Demo().PrimarySession(project.ID)
	if main2 == nil || !a2.OpenSession(main2.ID) {
		t.Fatal("重启后打开项目甲失败")
	}
	proj2 := p09StateOf(a2)
	if len(proj2.terms) != p09MaxTerms {
		t.Fatalf("重启后项目甲终端 = %d，期望 %d", len(proj2.terms), p09MaxTerms)
	}
	// 重启后编辑最大长度主机为短名：两项目同步不超限且再次保存恢复干净。
	st2.openEdit(2)
	st2.edName.Set("短名")
	st2.submitHost()
	if st2.hosts[2].Name != "短名" {
		t.Fatalf("重启后编辑主机失败：%+v", st2.hosts[2])
	}
	if !a2.OpenProjectMain(ContactBotID) {
		t.Fatal("重新打开默认项目失败")
	}
	if got := p09StateOf(a2).terms[1].label; got != "短名"+nodesTerminalSuffix {
		t.Errorf("编辑后默认项目标签 = %q", got)
	}
	if err := ws2.Flush(); err != nil {
		t.Fatalf("flush after edit: %v", err)
	}
	a3, ws3 := wsTestAttach(t, path)
	if status := ws3.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("再次重启状态异常：%+v", status)
	}
	if !a3.OpenProjectMain(ContactBotID) {
		t.Fatal("再次重启打开默认项目失败")
	}
	if got := p09StateOf(a3).terms[1].label; got != "短名"+nodesTerminalSuffix {
		t.Errorf("再次重启默认项目标签 = %q", got)
	}
	if len(p09StateOf(a3).terms) != 3 {
		t.Errorf("再次重启默认项目终端 = %d", len(p09StateOf(a3).terms))
	}
}

// p09AssertTabVisible 检查一个终端标签（RoleTab 完整可访问名）当前实际位于
// 横向滚动条的可视范围内。
func p09AssertTabVisible(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	strip, ok := tt.AccessByRole(ui.RoleTabList, "终端主机标签")
	if !ok {
		t.Fatalf("找不到终端主机标签条，现有控件 %v", tt.Texts())
	}
	tab, ok := tt.AccessByRole(ui.RoleTab, label)
	if !ok {
		t.Fatalf("找不到终端标签 %q 的完整可访问名称", label)
	}
	if tab.Bounds.X < strip.Bounds.X-0.6 || tab.Bounds.X+tab.Bounds.W > strip.Bounds.X+strip.Bounds.W+0.6 {
		t.Errorf("标签 %q 未在可见范围内：tab=%+v strip=%+v", label, tab.Bounds, strip.Bounds)
	}
}

// p09StripCenter 返回终端标签条中心点，用于横向滚动模拟。
func p09StripCenter(t *testing.T, tt *ui.Tester) ui.Point {
	t.Helper()
	strip, ok := tt.AccessByRole(ui.RoleTabList, "终端主机标签")
	if !ok {
		t.Fatalf("找不到终端主机标签条")
	}
	return ui.Point{
		X: strip.Bounds.X + strip.Bounds.W/2,
		Y: strip.Bounds.Y + strip.Bounds.H/2,
	}
}

// TestP09TermBarLongHostTabsScrollAndRestart 验证 74 汉字主机标签在右栏按宽度
// 省略、完整可访问名保留、右侧新建/清屏/全宽按钮保留，后续新建的本地终端
// 标签可横向滚回并点击切换，当前选中标签自动进入可见范围，窄窗浮层与重启
// 恢复同样可用。
func TestP09TermBarLongHostTabsScrollAndRestart(t *testing.T) {
	maxName := strings.Repeat("节", nodesHostNameMax)
	longLabel := maxName + nodesTerminalSuffix
	if len([]rune(longLabel)) != nodesTerminalLabelMax {
		t.Fatalf("长名标签长度 = %d", len([]rune(longLabel)))
	}

	// --- 右栏 328 宽：默认主机改名 74 汉字，再新建两个本地标签 ---
	a := NewApp()
	st := p16StateOf(a)
	st.openEdit(0)
	st.edName.Set(maxName)
	st.edDesc.Set("SSH 直连 · 长名终端标签合成测试")
	st.submitHost()
	tt := p09TestPanel(a)
	defer tt.Close()
	terms := p09StateOf(a).terms
	if len(terms) != 1 || terms[0].label != longLabel {
		t.Fatalf("默认单终端长名列表 = %+v", terms)
	}
	// 单终端默认视图：长名按宽度省略，完整名称仍可访问，右侧工具保留。
	if !tt.HasText(longLabel) {
		t.Errorf("单终端缺少完整可访问名称 %q：%q", longLabel, tt.Texts())
	}
	btnNew, _ := tt.AccessByRole(ui.RoleButton, "新建终端")
	if r, ok := tt.Find(longLabel); ok {
		if r.X+r.W > btnNew.Bounds.X+0.6 {
			t.Errorf("单终端长名文本越过了右侧按钮：text=%+v button=%+v", r, btnNew.Bounds)
		}
	} else if _, ok := tt.AccessNamed(longLabel); !ok {
		t.Errorf("单终端长名文本不可访问：%q", tt.Texts())
	}
	for _, btn := range []string{"新建终端", "清屏", "全宽打开"} {
		info, ok := tt.AccessByRole(ui.RoleButton, btn)
		if !ok || info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > kitPaneWidth+0.6 {
			t.Errorf("右侧按钮 %q 不在右栏可见范围：%+v ok=%v", btn, info.Bounds, ok)
		}
	}

	// 新建两个本地终端：新标签自动进入可见范围且可点击，长名标签宽度受限。
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	terms = p09StateOf(a).terms
	if len(terms) != 3 || terms[2].label != "local-2 · zsh" {
		t.Fatalf("新建后终端列表 = %+v", terms)
	}
	if got := p09StateOf(a).activeTerm().label; got != "local-2 · zsh" {
		t.Fatalf("新建后当前标签 = %q", got)
	}
	p09AssertTabVisible(t, tt, "local-2 · zsh")
	if info, ok := tt.AccessByRole(ui.RoleTab, longLabel); !ok {
		t.Errorf("长名主机标签缺少完整可访问名 %q", longLabel)
	} else if info.Bounds.W > p09TabChipMaxW+0.6 {
		t.Errorf("长名主机标签可见宽度 = %g，期望不超过 %d（按宽度省略）", info.Bounds.W, p09TabChipMaxW)
	}

	// 横向滚回左侧：长名主机标签可点击并切为当前，且自动滚入可见范围。
	tt.Scroll(p09StripCenter(t, tt), -1000, 0)
	tt.Frame()
	if err := tt.Click(longLabel); err != nil {
		t.Fatalf("横向滚回后点击长名主机标签失败：%v", err)
	}
	if got := p09StateOf(a).activeTerm().label; got != longLabel {
		t.Fatalf("切换后当前标签 = %q，期望长名主机标签", got)
	}
	p09AssertTabVisible(t, tt, longLabel)

	// 再横向滚到右侧，后续新建的 local-2 标签可点击切回并保持可见。
	tt.Scroll(p09StripCenter(t, tt), 1000, 0)
	tt.Frame()
	if err := tt.Click("local-2 · zsh"); err != nil {
		t.Fatalf("横向滚动后点击 local-2 标签失败：%v", err)
	}
	if got := p09StateOf(a).activeTerm().label; got != "local-2 · zsh" {
		t.Fatalf("切回后当前标签 = %q", got)
	}
	p09AssertTabVisible(t, tt, "local-2 · zsh")

	// --- 390 窄窗全宽终端浮层：长名 + 新建标签仍可切换、按钮可见 ---
	an := NewApp()
	stn := p16StateOf(an)
	stn.openEdit(0)
	stn.edName.Set(maxName)
	stn.edDesc.Set("SSH 直连 · 窄窗长名测试")
	stn.submitHost()
	an.startAt(9)
	ttn := ui.NewTesterWith(an.View, 390, 796, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 26, 0, 0, time.Local),
	})
	defer ttn.Close()
	if err := ttn.Click("打开安全终端"); err != nil {
		t.Fatal(err)
	}
	if err := ttn.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	if err := ttn.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	if got := p09StateOf(an).activeTerm().label; got != "local-2 · zsh" {
		t.Fatalf("窄窗新建后当前标签 = %q", got)
	}
	p09AssertTabVisible(t, ttn, "local-2 · zsh")
	for _, btn := range []string{"新建终端", "清屏", "退出全宽"} {
		info, ok := ttn.AccessByRole(ui.RoleButton, btn)
		if !ok || info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 390+0.6 {
			t.Errorf("窄窗右侧按钮 %q 不在可见范围：%+v ok=%v", btn, info.Bounds, ok)
		}
	}
	ttn.Scroll(p09StripCenter(t, ttn), -1000, 0)
	ttn.Frame()
	if err := ttn.Click(longLabel); err != nil {
		t.Fatalf("窄窗横向滚回后点击长名标签失败：%v", err)
	}
	p09AssertTabVisible(t, ttn, longLabel)

	// --- 重启恢复：长名主机与新建终端持久化后仍可见可切 ---
	path := filepath.Join(t.TempDir(), "term-bar.json")
	ar, ws := wsTestAttach(t, path)
	str := p16StateOf(ar)
	str.openEdit(0)
	str.edName.Set(maxName)
	str.edDesc.Set("SSH 直连 · 重启长名测试")
	str.submitHost()
	p09StateOf(ar)
	p09NewTerminal(p09StateOf(ar))
	p09NewTerminal(p09StateOf(ar))
	if len(p09StateOf(ar).terms) != 3 || p09StateOf(ar).activeTerm().label != "local-2 · zsh" {
		t.Fatalf("重启前终端现场 = %+v active=%q", p09StateOf(ar).terms, p09StateOf(ar).activeTerm().label)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	ar2, ws2 := wsTestAttach(t, path)
	if status := ws2.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("重启工作台状态异常：%+v", status)
	}
	ttr := p09TestPanel(ar2)
	defer ttr.Close()
	terms2 := p09StateOf(ar2).terms
	if len(terms2) != 3 || terms2[0].label != longLabel || terms2[2].label != "local-2 · zsh" {
		t.Fatalf("重启后终端列表 = %+v", terms2)
	}
	if got := p09StateOf(ar2).activeTerm().label; got != "local-2 · zsh" {
		t.Fatalf("重启后当前标签 = %q", got)
	}
	p09AssertTabVisible(t, ttr, "local-2 · zsh")
	ttr.Scroll(p09StripCenter(t, ttr), -1000, 0)
	ttr.Frame()
	if err := ttr.Click(longLabel); err != nil {
		t.Fatalf("重启后横向滚回点击长名标签失败：%v", err)
	}
	p09AssertTabVisible(t, ttr, longLabel)
	if info, ok := ttr.AccessByRole(ui.RoleTab, longLabel); !ok || info.Bounds.W > p09TabChipMaxW+0.6 {
		t.Errorf("重启后长名标签宽度/可访问名异常：%+v ok=%v", info.Bounds, ok)
	}
}
