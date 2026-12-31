package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p16NewApp 返回停在 16 页的 App，让 App.Page 和 HasPanel 都指向 16 页。
func p16NewApp() *App {
	a := NewApp()
	a.GoTo(16)
	return a
}

// p16TestView 只画第 16 页主体，画布取定稿主卡片内的可用区域 1140×832，
// 与 #61 的页面插槽一致。
func p16TestView(a *App) func() {
	return func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(16)
		})
	}
}

func p16Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到名字为 %q 的控件，现有文字 %q", name, tt.Texts())
	}
	return info
}

// p16ClearInput 点击字段、全选并删除，让下一个 tt.Type 从空开始。
func p16ClearInput(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击字段 %q 失败：%v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
}

func p16Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if diff := got - want; diff > 0.6 || diff < -0.6 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

// TestP16Defaults 核对定稿 16 页的默认文字、开关状态和几何位置。
func TestP16Defaults(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()

	for _, want := range []string{
		"服务器、节点与渠道", "管理本机桥接、独立安全终端主机与事件监听渠道。",
		"运行节点与桥接", "本机运行节点", "仅本机监听",
		"127.0.0.1:4173 · 桥接插件 v1 已连接 · 禁止远程暴露",
		"云端常驻节点", "电脑关机后继续执行长任务（第二期启用）",
		"独立终端主机（PTY）",
		"prod-srv", "SSH 直连 · 密码仅输入 PTY，不落盘、不进模型上下文",
		"local-pwsh", "本机默认工作目录",
		"外部渠道与事件监听",
		"GitHub Issues / PR", "owner/RoamBlocks · 监听新反馈与审查评论",
		"项目网站反馈入口", "未接入 · 启用后自动去重并分派给项目 Bot",
		"桌面系统通知", "待批事项与审查结果提醒",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}

	// 按钮与开关的辅助名称。
	for _, name := range []string{"添加节点", "诊断", "配置", "测试连接 prod-srv", "编辑 prod-srv", "编辑 local-pwsh"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("缺少按钮 %q", name)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "测试连接 local-pwsh"); ok {
		t.Error("本机默认主机不应显示「测试连接」")
	}
	if got := p16Access(t, tt, ui.RoleSwitch, "GitHub 监听"); !got.Checked {
		t.Errorf("GitHub 监听默认应打开：%+v", got)
	}
	if got := p16Access(t, tt, ui.RoleSwitch, "网站反馈入口"); got.Checked {
		t.Error("网站反馈入口默认应关闭")
	}
	if got := p16Access(t, tt, ui.RoleSwitch, "桌面系统通知"); !got.Checked {
		t.Error("桌面系统通知默认应打开")
	}

	// 07 页同款头距：内宽 720 居中（(1140-720)/2=210），上内边距 36。
	r, ok := tt.Find("服务器、节点与渠道")
	if !ok {
		t.Fatal("找不到标题")
	}
	p16Near(t, "标题左边界", r.X, 210)
	p16Near(t, "标题上边界", r.Y, 36)

	if a.Page() != 16 {
		t.Fatalf("测试应停在 16 页，当前 %d 页", a.Page())
	}
	if a.HasPanel() {
		t.Error("16 页不应注册右栏")
	}
	if _, ok := a.routes.panels[16]; ok {
		t.Error("16 页不应注册面板绘制函数")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP16DiagnoseAndCloud 核对「诊断」与云端节点「配置」只改本地示例状态。
func TestP16DiagnoseAndCloud(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)

	if err := tt.Click("诊断"); err != nil {
		t.Fatal(err)
	}
	wantDiag := "诊断通过 · 本地回环 127.0.0.1:4173 响应正常，桥接插件 v1 可用（本地模拟）"
	if got := st.diag.Get(); got != wantDiag {
		t.Errorf("诊断结论 = %q，期望 %q", got, wantDiag)
	}
	if !tt.HasExactText(wantDiag) {
		t.Error("诊断结论应显示在本机运行节点行内")
	}
	if tt.HasExactText("电脑关机后继续执行长任务（第二期启用） · 示例地址") {
		t.Error("未配置前不应显示云端示例地址")
	}

	// 配置云端节点：默认弹层带示例地址，直接保存。
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	p16Access(t, tt, ui.RoleDialog, "配置云端常驻节点")
	if !tt.HasExactText("云端常驻节点在第二期启用。这里只保存本地示例配置，不连接云端、不发起网络请求。") {
		t.Error("云端配置弹层缺少本地模拟说明")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if !st.cloudSaved || st.cloudAddr != "cloud-node.demo.invalid" {
		t.Errorf("云端示例配置未保存：saved=%v addr=%q", st.cloudSaved, st.cloudAddr)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置云端常驻节点"); ok {
		t.Error("保存后弹层应关闭")
	}
	wantDesc := "电脑关机后继续执行长任务（第二期启用） · 示例地址 cloud-node.demo.invalid（仅本地保存，未连接）"
	if !tt.HasExactText(wantDesc) {
		t.Errorf("云端说明未更新，当前 %q", tt.Texts())
	}

	// 再打开，清空后保存应被本地校验拦住。
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	p16ClearInput(t, tt, "节点地址（示例）")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("请输入示例节点地址") {
		t.Error("空地址应显示校验错误")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置云端常驻节点"); !ok {
		t.Error("校验失败时弹层应保持打开")
	}
	if st.cloudAddr != "cloud-node.demo.invalid" {
		t.Errorf("校验失败不应改地址，当前 %q", st.cloudAddr)
	}

	// 输入新地址保存，说明随之更新。
	if err := tt.Click("节点地址（示例）"); err != nil {
		t.Fatal(err)
	}
	tt.Type("node2.demo.invalid")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if st.cloudAddr != "node2.demo.invalid" {
		t.Errorf("云端示例地址 = %q，期望 node2.demo.invalid", st.cloudAddr)
	}
	if !tt.HasExactText("电脑关机后继续执行长任务（第二期启用） · 示例地址 node2.demo.invalid（仅本地保存，未连接）") {
		t.Errorf("云端说明未更新为第二次保存，当前 %q", tt.Texts())
	}

	// 打开后 Esc 关闭且不改值。
	if err := tt.Click("配置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置云端常驻节点"); ok {
		t.Error("Esc 后云端配置弹层应关闭")
	}
	if st.cloudAddr != "node2.demo.invalid" {
		t.Errorf("Esc 不应改地址，当前 %q", st.cloudAddr)
	}
}

// TestP16Hosts 核对终端主机的连接测试、编辑、取消、Esc 与添加节点。
func TestP16Hosts(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)

	// 测试连接：只写本地模拟结论。
	if err := tt.Click("测试连接 prod-srv"); err != nil {
		t.Fatal(err)
	}
	wantTest := "连接测试通过 · 本地模拟，未建立真实连接"
	if st.hosts[0].TestResult != wantTest {
		t.Errorf("测试连接结论 = %q，期望 %q", st.hosts[0].TestResult, wantTest)
	}
	if !tt.HasExactText(wantTest) {
		t.Error("测试结论应显示在 prod-srv 行内")
	}

	// 编辑 prod-srv：预填名称，改名并清掉旧测试结论。
	if err := tt.Click("编辑 prod-srv"); err != nil {
		t.Fatal(err)
	}
	p16Access(t, tt, ui.RoleDialog, "编辑终端主机")
	p16ClearInput(t, tt, "节点名称")
	tt.Type("prod-srv-2")
	p16ClearInput(t, tt, "连接说明")
	tt.Type("SSH 直连 · 经由跳板机（本地示例）")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑终端主机"); ok {
		t.Error("保存后编辑弹层应关闭")
	}
	if st.hosts[0].Name != "prod-srv-2" || st.hosts[0].Desc != "SSH 直连 · 经由跳板机（本地示例）" {
		t.Errorf("编辑结果不对：%+v", st.hosts[0])
	}
	if st.hosts[0].TestResult != "" || tt.HasExactText(wantTest) {
		t.Error("编辑后应清掉旧的测试结论")
	}
	if !tt.HasExactText("prod-srv-2") || tt.HasExactText("prod-srv") {
		t.Errorf("列表应显示新名称，当前 %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "编辑 prod-srv-2"); !ok {
		t.Error("新名称后的编辑按钮名字未更新")
	}

	// 编辑 local-pwsh 后取消，不改值。
	if err := tt.Click("编辑 local-pwsh"); err != nil {
		t.Fatal(err)
	}
	p16ClearInput(t, tt, "节点名称")
	tt.Type("local-renamed")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[1].Name != "local-pwsh" {
		t.Errorf("取消不应改名称，当前 %q", st.hosts[1].Name)
	}

	// Esc 也只关弹层。
	if err := tt.Click("编辑 local-pwsh"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑终端主机"); ok {
		t.Error("Esc 后编辑弹层应关闭")
	}
	if st.hosts[1].Name != "local-pwsh" {
		t.Errorf("Esc 不应改名称，当前 %q", st.hosts[1].Name)
	}

	// 添加节点：空名称先校验，不关闭弹层。
	if err := tt.Click("添加节点"); err != nil {
		t.Fatal(err)
	}
	p16Access(t, tt, ui.RoleDialog, "添加节点")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("请输入节点名称") {
		t.Error("空名称应显示校验错误")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加节点"); !ok {
		t.Error("校验失败时添加弹层应保持打开")
	}
	if len(st.hosts) != 2 {
		t.Errorf("校验失败不应添加主机，当前 %d 条", len(st.hosts))
	}

	// 填名称与说明后添加成功，新主机可测试连接和编辑。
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
		t.Fatalf("添加后应有 3 条主机，当前 %d", len(st.hosts))
	}
	added := st.hosts[2]
	if added.Name != "staging-srv" || added.Desc != "SSH 直连 · 预发布节点（本地示例）" || !added.CanTest {
		t.Errorf("新增主机内容不对：%+v", added)
	}
	if !tt.HasExactText("staging-srv") {
		t.Error("新主机应显示在列表中")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "测试连接 staging-srv"); !ok {
		t.Error("新增主机应有测试连接按钮")
	}
	if err := tt.Click("测试连接 staging-srv"); err != nil {
		t.Fatal(err)
	}
	if st.hosts[2].TestResult != wantTest {
		t.Errorf("新主机测试结论 = %q", st.hosts[2].TestResult)
	}
}

// TestP16Channels 核对三个渠道开关的切换与说明更新。
func TestP16Channels(t *testing.T) {
	a := p16NewApp()
	tt := ui.NewTester(p16TestView(a), 1140, 832)
	defer tt.Close()
	st := p16StateOf(a)

	// GitHub 监听：默认开，关掉后状态与说明更新，再点恢复。
	if err := tt.Click("GitHub 监听"); err != nil {
		t.Fatal(err)
	}
	if st.githubOn.Get() || p16Access(t, tt, ui.RoleSwitch, "GitHub 监听").Checked {
		t.Error("GitHub 监听应关闭")
	}
	if !tt.HasExactText("已停用 · 不再监听新反馈与审查评论（本地示例）") {
		t.Error("GitHub 关闭后的说明未显示")
	}
	if err := tt.Click("GitHub 监听"); err != nil {
		t.Fatal(err)
	}
	if !st.githubOn.Get() || !tt.HasExactText("owner/RoamBlocks · 监听新反馈与审查评论") {
		t.Error("GitHub 监听应重新打开并恢复默认说明")
	}

	// 网站反馈入口：默认关，打开后显示本地示例说明，不连接网站。
	if err := tt.Click("网站反馈入口"); err != nil {
		t.Fatal(err)
	}
	if !st.siteOn.Get() || !p16Access(t, tt, ui.RoleSwitch, "网站反馈入口").Checked {
		t.Error("网站反馈入口应打开")
	}
	if !tt.HasExactText("已启用（本地示例）· 自动去重并分派给项目 Bot，不连接网站") {
		t.Error("网站反馈入口打开后的说明未显示")
	}

	// 桌面系统通知：默认开，关掉后更新说明。
	if err := tt.Click("桌面系统通知"); err != nil {
		t.Fatal(err)
	}
	if st.notifyOn.Get() || p16Access(t, tt, ui.RoleSwitch, "桌面系统通知").Checked {
		t.Error("桌面系统通知应关闭")
	}
	if !tt.HasExactText("已停用 · 不再提醒待批事项与审查结果（本地示例）") {
		t.Error("桌面系统通知关闭后的说明未显示")
	}

	// 空格键切换当前聚焦的开关。
	tt.Key(0, ui.KeySpace)
	if !st.notifyOn.Get() {
		t.Error("空格应重新打开桌面系统通知")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}
