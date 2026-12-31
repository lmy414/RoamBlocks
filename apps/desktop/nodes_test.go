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

func p142ListenerMessages(a *App, projectID string) int {
	if a == nil || a.Demo() == nil {
		return 0
	}
	d := a.Demo()
	n := 0
	for _, sess := range d.SessionsOfProject(projectID) {
		if sess == nil {
			continue
		}
		for _, m := range sess.Messages {
			if m != nil && m.Origin == OriginMock && strings.Contains(p05MessageText(m), "本地模拟监听事件") {
				n++
			}
		}
	}
	return n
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
// 项目和只读项目不派单，以及它们对模拟监听会话消息的实际影响。
func TestP142ListenerEventFlow(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)
	d := a.Demo()
	// 事件模拟区在设置页下半部分，先把滚动视图拉到该区域再按用户路径点击。
	tt.Scroll(ui.Point{X: 570, Y: 400}, 0, 2400)
	tt.Frame()

	// 默认 GitHub 开、网站关；首次模拟 GitHub 事件应派发到项目监听会话。
	p142Click(t, tt, "模拟 GitHub 事件")
	if len(st.events) == 0 || st.events[0].Status != NodeEventDispatched || st.events[0].ProjectID != ContactBotID {
		t.Fatalf("首次 GitHub 事件 = %+v", st.events)
	}
	if p142ListenerMessages(a, ContactBotID) != 1 {
		t.Fatalf("派发后监听消息 = %d，期望 1", p142ListenerMessages(a, ContactBotID))
	}
	firstKey := st.events[0].Key
	if !tt.HasText("已派发") || !tt.HasText("GitHub 模拟事件 · Issue #1 新反馈") {
		t.Errorf("设置页缺少派发结果：%q", tt.Texts())
	}

	// 同一事件键重放：去重，不重复派单，不追加消息。
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDeduped || st.events[0].Key != firstKey || !st.events[0].Replay {
		t.Fatalf("重放事件 = %+v", st.events[0])
	}
	if p142ListenerMessages(a, ContactBotID) != 1 {
		t.Fatalf("重复事件追加了监听消息：%d", p142ListenerMessages(a, ContactBotID))
	}
	if !tt.HasText("已去重") {
		t.Errorf("设置页缺少去重结果：%q", tt.Texts())
	}

	// 网站入口默认关闭：模拟网站反馈只记录未接收，不派发。
	p142Click(t, tt, "模拟网站反馈")
	if st.events[0].Status != NodeEventChannelOff || st.events[0].Source != NodeEventSite {
		t.Fatalf("关闭渠道事件 = %+v", st.events[0])
	}
	if p142ListenerMessages(a, ContactBotID) != 1 {
		t.Errorf("关闭渠道不应派单：%d", p142ListenerMessages(a, ContactBotID))
	}
	if !tt.HasText("渠道关闭 · 未接收") {
		t.Errorf("设置页缺少渠道关闭结果：%q", tt.Texts())
	}
	// 打开网站渠道后重放同一事件应派发，且不会重复追加同一键。
	p142Click(t, tt, "网站反馈入口")
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDispatched {
		t.Fatalf("启用渠道后重放 = %+v", st.events[0])
	}
	if p142ListenerMessages(a, ContactBotID) != 2 {
		t.Errorf("网站事件派发后监听消息 = %d，期望 2", p142ListenerMessages(a, ContactBotID))
	}

	// 关闭 GitHub 渠道后模拟新事件不接收。
	p142Click(t, tt, "GitHub 监听")
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventChannelOff || p142ListenerMessages(a, ContactBotID) != 2 {
		t.Fatalf("关闭 GitHub 后事件 = %+v messages=%d", st.events[0], p142ListenerMessages(a, ContactBotID))
	}
	p142Click(t, tt, "GitHub 监听")

	// 暂停项目监听：收到事件但不派单；恢复后重放同一事件才派发。
	p142Click(t, tt, "暂停监听")
	if !d.ProjectListenerPaused(ContactBotID) {
		t.Fatal("暂停监听未生效")
	}
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventPaused || p142ListenerMessages(a, ContactBotID) != 2 {
		t.Fatalf("暂停事件 = %+v messages=%d", st.events[0], p142ListenerMessages(a, ContactBotID))
	}
	if !tt.HasText("监听暂停 · 未派单") {
		t.Errorf("设置页缺少暂停未派单文案：%q", tt.Texts())
	}
	p142Click(t, tt, "恢复监听")
	if d.ProjectListenerPaused(ContactBotID) {
		t.Fatal("恢复监听未生效")
	}
	p142Click(t, tt, "重放上一条")
	if st.events[0].Status != NodeEventDispatched || p142ListenerMessages(a, ContactBotID) != 3 {
		t.Fatalf("恢复后重放 = %+v messages=%d", st.events[0], p142ListenerMessages(a, ContactBotID))
	}

	// 归档项目：不派单，也不产生监听会话或消息。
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
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventArchived || st.events[0].ProjectID != archived.ID {
		t.Fatalf("归档项目事件 = %+v", st.events[0])
	}
	if p142ListenerMessages(a, archived.ID) != 0 || p142ProjectHasListenerSession(a, archived.ID) {
		t.Errorf("归档项目不应派单或创建监听会话")
	}
	if !tt.HasText("项目已归档 · 未派单") {
		t.Errorf("设置页缺少归档未派单文案：%q", tt.Texts())
	}

	// 只读项目：拒绝派单，不创建监听会话/任务，保持权限不越权。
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
	p142Click(t, tt, "模拟 GitHub 事件")
	if st.events[0].Status != NodeEventReadOnly || st.events[0].ProjectID != readonly.ID {
		t.Fatalf("只读项目事件 = %+v", st.events[0])
	}
	if p142ListenerMessages(a, readonly.ID) != 0 || p142ProjectHasListenerSession(a, readonly.ID) {
		t.Errorf("只读项目不应派单或创建监听会话")
	}
	if len(d.Tasks) != tasksBefore {
		t.Errorf("只读项目派单创建了任务：%d -> %d", tasksBefore, len(d.Tasks))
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
	if len(st.events) == 0 || st.events[0].Status != NodeEventDispatched {
		t.Fatalf("事件派发失败：%+v", st.events)
	}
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
	if !strings.Contains(raw, `"nodes"`) || !strings.Contains(raw, "staging-srv") || !strings.Contains(raw, "github:evt-1") {
		t.Errorf("工作台文件缺少节点/监听扩展：%s", raw)
	}
	for _, unwanted := range []string{"typed-secret-command", "secret-preedit", "password", "hunter2"} {
		if strings.Contains(raw, unwanted) {
			t.Errorf("工作台文件泄漏敏感内容 %q", unwanted)
		}
	}

	// --- 重启恢复：主机、渠道、事件去重集合与 Demo 消息恢复 ---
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
	msgsBefore := p142ListenerMessages(a2, ContactBotID)
	if msgsBefore != 1 {
		t.Errorf("重启后监听消息 = %d，期望 1", msgsBefore)
	}
	if !st2.replayLastEvent() || st2.events[0].Status != NodeEventDeduped {
		t.Fatalf("重启后同事件重放应去重：%+v", st2.events)
	}
	if p142ListenerMessages(a2, ContactBotID) != msgsBefore {
		t.Errorf("重启后重复事件追加了消息")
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
	// 重置后继续使用同一对象：新事件编号从 1 开始，仍可正常派发并能再次保存。
	if !stAfter.simulateEvent(NodeEventGitHub) || stAfter.events[0].Key != "github:evt-1" || stAfter.events[0].Status != NodeEventDispatched {
		t.Fatalf("重置后模拟事件 = %+v", stAfter.events)
	}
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
	if len(st3.hosts) != 2 || len(st3.events) != 1 || st3.events[0].Key != "github:evt-1" {
		t.Errorf("重置后重载状态 = hosts:%d events:%+v", len(st3.hosts), st3.events)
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
