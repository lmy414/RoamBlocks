package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p12NewApp 返回停在 12 页的完整 App（真实外壳与页面注册）。
func p12NewApp() *App {
	a := NewApp()
	a.GoTo(12)
	return a
}

// p12TestView 只画第 12 页主体，画布取定稿主卡片内可用区域 1140×832，
// 与 #61 的页面插槽一致。
func p12TestView(a *App) func() {
	return func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(12)
		})
	}
}

func p12Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v、名称 %q 的控件，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p12ClearInput(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击字段 %q 失败：%v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
}

func p12Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if diff := got - want; diff > 0.6 || diff < -0.6 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p12CountText(tt *ui.Tester, want string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == want {
			n++
		}
	}
	return n
}

// TestP12Defaults 核对定稿 12 页的文字、默认值和控件状态。
func TestP12Defaults(t *testing.T) {
	a := p12NewApp()
	tt := ui.NewTester(p12TestView(a), 1140, 832)
	defer tt.Close()

	for _, want := range []string{
		"RoamBlocks 工程 Bot · Bot 设置", "右键任意项目 Bot 可直接打开此配置页。",
		"头像", "在侧栏与会话顶栏保持一致",
		"Bot 名称", "用于直聊与任务归属标识",
		"获准项目目录", "仅可见并操作所选仓库目录", "owner/RoamBlocks",
		"独立 Git 工作树", "同一任务续派沿用原目录，不污染主分支",
		"源码修改权限", "改码需经站长明确交办，不自动合并发布", "仅只读", "允许改源码",
		"PR 强制独立审查", "未通过时自动退回原开发线程补证",
		"默认模型与推理", "直聊与统筹会话的初始档位", "Claude Opus 4", "高",
		"仅监听 127.0.0.1，不自动开启外部渠道", "取消", "保存配置",
	} {
		if !tt.HasExactText(want) && !tt.HasText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}

	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称"); got.Value != "RoamBlocks 工程 Bot" {
		t.Errorf("Bot 名称输入值 = %q", got.Value)
	}
	if got := p12Access(t, tt, ui.RoleTextField, "示例项目目录"); got.Value != "owner/RoamBlocks" {
		t.Errorf("示例项目目录输入值 = %q", got.Value)
	}
	if got := p12Access(t, tt, ui.RoleRadio, "默认工程 Bot 头像"); !got.Checked {
		t.Errorf("默认应选中默认工程 Bot 头像：%+v", got)
	}
	if got := p12Access(t, tt, ui.RoleRadio, "墨绿 Bot 头像"); got.Checked {
		t.Error("墨绿 Bot 头像默认不应选中")
	}
	if got := p12Access(t, tt, ui.RoleSwitch, "独立 Git 工作树"); !got.Checked {
		t.Errorf("独立 Git 工作树默认应打开：%+v", got)
	}
	if got := p12Access(t, tt, ui.RoleSwitch, "PR 强制独立审查"); !got.Checked {
		t.Errorf("PR 强制独立审查默认应打开：%+v", got)
	}
	if got := p12Access(t, tt, ui.RoleButton, "允许改源码"); !got.Checked {
		t.Errorf("源码修改权限默认应为允许改源码：%+v", got)
	}
	if got := p12Access(t, tt, ui.RolePopUpButton, "默认模型"); got.Value != "" && got.Value != "Claude Opus 4" {
		t.Errorf("默认模型 = %q", got.Value)
	}

	// 内宽 680 居中：主卡片可用宽 1140，标题左边界 (1140-680)/2 = 230，上边距 32。
	r, ok := tt.Find("RoamBlocks 工程 Bot · Bot 设置")
	if !ok {
		t.Fatal("找不到标题")
	}
	p12Near(t, "标题左边界", r.X, 230)
	p12Near(t, "标题上边界", r.Y, 32)

	if a.Page() != 12 {
		t.Fatalf("测试应停在 12 页，当前 %d 页", a.Page())
	}
	if a.HasPanel() {
		t.Error("12 页不应注册右栏")
	}
	if _, ok := a.routes.panels[12]; ok {
		t.Error("12 页不应注册面板绘制函数")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12EditCancel 核对头像、名称、路径、权限、开关与模型的本地编辑，
// 取消丢弃草稿且不写 Demo。
func TestP12EditCancel(t *testing.T) {
	a := p12NewApp()
	tt := ui.NewTester(p12TestView(a), 1140, 832)
	defer tt.Close()
	st := p12StateOf(a)
	d := a.Demo()
	contact := d.Contact(ContactBotID)
	if contact == nil {
		t.Fatal("缺少演示联系人 roamblocks")
	}
	rev := d.Revision()

	// 头像：选墨绿 Bot 头像。
	if err := tt.Click("墨绿 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	if !p12Access(t, tt, ui.RoleRadio, "墨绿 Bot 头像").Checked {
		t.Error("点击后墨绿 Bot 头像应选中")
	}
	// 名称。
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("示例 Bot")
	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称").Value; got != "示例 Bot" {
		t.Errorf("名称输入 = %q", got)
	}
	// 示例项目目录：直接编辑与从示例列表选择。
	p12ClearInput(t, tt, "示例项目目录")
	tt.Type("owner/demo")
	if got := st.dir.Peek(); got != "owner/demo" {
		t.Errorf("目录草稿 = %q", got)
	}
	if err := tt.Click("选择目录"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("owner/RoamBlocks-web") {
		t.Fatalf("选择目录弹层未列出示例路径：%q", tt.Texts())
	}
	if err := tt.Click("owner/RoamBlocks-web"); err != nil {
		t.Fatal(err)
	}
	if got := st.dir.Peek(); got != "owner/RoamBlocks-web" {
		t.Errorf("选示例目录后草稿 = %q", got)
	}
	if err := tt.Click("选择目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("owner/RoamBlocks"); err != nil {
		t.Fatal(err)
	}
	if got := st.dir.Peek(); got != "owner/RoamBlocks" {
		t.Errorf("选回默认示例目录后草稿 = %q", got)
	}
	// 权限分段与两个开关。
	if err := tt.Click("仅只读"); err != nil {
		t.Fatal(err)
	}
	if got := p12Access(t, tt, ui.RoleButton, "仅只读"); !got.Checked {
		t.Error("仅只读应选中")
	}
	if err := tt.Click("独立 Git 工作树"); err != nil {
		t.Fatal(err)
	}
	if p12Access(t, tt, ui.RoleSwitch, "独立 Git 工作树").Checked {
		t.Error("独立 Git 工作树应已关闭")
	}
	if err := tt.Click("PR 强制独立审查"); err != nil {
		t.Fatal(err)
	}
	if p12Access(t, tt, ui.RoleSwitch, "PR 强制独立审查").Checked {
		t.Error("PR 强制独立审查应已关闭")
	}
	// 模型与推理档位。
	if err := tt.Click("默认模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Sonnet 4"); err != nil {
		t.Fatal(err)
	}
	if got := st.model.Peek(); got != "Claude Sonnet 4" {
		t.Errorf("模型草稿 = %q", got)
	}
	if err := tt.Click("默认推理档位"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("中"); err != nil {
		t.Fatal(err)
	}
	if got := st.effort.Peek(); got != "medium" {
		t.Errorf("推理档位草稿 = %q", got)
	}

	// 取消：草稿还原，联系人、保存值和版本都不变。
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称").Value; got != "RoamBlocks 工程 Bot" {
		t.Errorf("取消后名称 = %q", got)
	}
	if got := p12Access(t, tt, ui.RoleTextField, "示例项目目录").Value; got != "owner/RoamBlocks" {
		t.Errorf("取消后目录 = %q", got)
	}
	if !p12Access(t, tt, ui.RoleRadio, "默认工程 Bot 头像").Checked {
		t.Error("取消后头像应回到默认工程 Bot 头像")
	}
	if !p12Access(t, tt, ui.RoleSwitch, "独立 Git 工作树").Checked || !p12Access(t, tt, ui.RoleSwitch, "PR 强制独立审查").Checked {
		t.Error("取消后两个开关应恢复打开")
	}
	if !p12Access(t, tt, ui.RoleButton, "允许改源码").Checked {
		t.Error("取消后权限应恢复允许改源码")
	}
	if got := st.model.Get(); got != "Claude Opus 4" {
		t.Errorf("取消后模型 = %q", got)
	}
	if got := st.effort.Get(); got != "high" {
		t.Errorf("取消后档位 = %q", got)
	}
	if contact.Name != "RoamBlocks 工程 Bot" || contact.Avatar != "eng" {
		t.Errorf("取消不应写联系人：%+v", contact)
	}
	if d.Revision() != rev {
		t.Errorf("取消不应改演示版本：%d -> %d", rev, d.Revision())
	}
	if tt.HasExactText("已保存到本地示例：侧栏与标签已同步。") {
		t.Error("取消后不应显示保存成功提示")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12SaveAndSync 核对保存写入 Demo.Contact，侧栏（以及已集成的标签）
// 跟随新名称与头像。
func TestP12SaveAndSync(t *testing.T) {
	a := NewApp()
	a.GoTo(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	// 从任意页右键 Bot 行进入设置页并打开菜单。
	if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 12 {
		t.Fatalf("右键后应进入 12 页，当前 %d", a.Page())
	}
	p12Access(t, tt, ui.RoleMenu, "Bot 右键菜单")
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
		t.Error("点击 Bot 设置后菜单应关闭")
	}

	d := a.Demo()
	contact := d.Contact(ContactBotID)
	rev := d.Revision()

	if err := tt.Click("米色 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("示例项目 Bot")
	if err := tt.Click("仅只读"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("默认模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Sonnet 4"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("默认推理档位"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("中"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选择目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("owner/mio-docs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("独立 Git 工作树"); err != nil {
		t.Fatal(err)
	}
	// 保存前不写联系人，侧栏仍是旧名称。
	if contact.Name != "RoamBlocks 工程 Bot" || contact.Avatar != "eng" {
		t.Fatalf("保存前不应写联系人：%+v", contact)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "示例项目 Bot"); ok {
		t.Error("保存前侧栏不应显示草稿名称")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("保存前侧栏应仍是旧名称")
	}

	// 保存（页首按钮）。
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if contact.Name != "示例项目 Bot" || contact.Avatar != p12AvatarBot3 {
		t.Errorf("保存后联系人 = %+v", contact)
	}
	if d.Revision() <= rev {
		t.Error("保存后演示版本应递增")
	}
	if !tt.HasExactText("已保存到本地示例：侧栏与标签已同步。") {
		t.Errorf("保存后应显示本地保存提示：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "示例项目 Bot"); !ok {
		t.Errorf("保存后侧栏应显示新名称：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); ok {
		t.Errorf("保存后侧栏不应再显示旧名称：%q", tt.Texts())
	}
	// 侧栏 Bot 行头像跟着保存的头像换色（米色 Bot 头像底色 #2A241B）。
	if row, ok := tt.AccessByRole(ui.RoleButton, "示例项目 Bot"); ok {
		img := tt.Image()
		px := img.RGBAAt(int(row.Bounds.X)+14, int(row.Bounds.Y+row.Bounds.H/2))
		if px.R < 38 || px.R > 46 || px.G < 32 || px.G > 40 || px.B < 23 || px.B > 31 {
			t.Errorf("保存后侧栏头像像素 = %v，期望接近米色 Bot 头像底色 #2A241B", px)
		}
	} else {
		t.Error("保存后找不到侧栏 Bot 行")
	}
	// 标签同步：Bot 标签可见且跟着改名。
	if got := p12Access(t, tt, ui.RoleTab, "示例项目 Bot"); !got.Selected {
		t.Error("保存后 Bot 会话标签应选中并显示新名称")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "RoamBlocks 工程 Bot"); ok {
		t.Error("保存后会话标签不应再显示旧名称")
	}
	// 本地保存值保留：切到其他页再回来仍是新值。
	st := p12StateOf(a)
	if st.saved.dir != "owner/mio-docs" || st.saved.perm != p12PermReadOnly ||
		!st.saved.review || st.saved.worktree || st.saved.model != "Claude Sonnet 4" || st.saved.effort != "medium" {
		t.Errorf("本地保存值不对：%+v", st.saved)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12NameRequired 核对空名称不会保存。
func TestP12NameRequired(t *testing.T) {
	a := p12NewApp()
	tt := ui.NewTester(p12TestView(a), 1140, 832)
	defer tt.Close()
	d := a.Demo()
	contact := d.Contact(ContactBotID)
	rev := d.Revision()
	p12ClearInput(t, tt, "Bot 名称")
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Bot 名称不能为空，未保存。") {
		t.Errorf("空名称应显示校验提示：%q", tt.Texts())
	}
	if contact.Name != "RoamBlocks 工程 Bot" || d.Revision() != rev {
		t.Errorf("空名称不应保存：%+v rev %d->%d", contact, rev, d.Revision())
	}
}

// TestP12Menu 核对项目 Bot 右键菜单的内容、定稿位置、关闭方式和本地动作。
func TestP12Menu(t *testing.T) {
	a := NewApp()
	a.GoTo(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()

	openMenu := func() {
		t.Helper()
		if a.Page() != 12 {
			a.GoTo(12)
			tt.Frame()
		}
		if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
			t.Fatalf("右键 Bot 行失败：%v", err)
		}
		p12Access(t, tt, ui.RoleMenu, "Bot 右键菜单")
	}

	// 从任意页右键 Bot 行：进入 12 页并打开菜单。
	if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 12 {
		t.Fatalf("右键后应进入 12 页，当前 %d", a.Page())
	}
	menu := p12Access(t, tt, ui.RoleMenu, "Bot 右键菜单")
	p12Near(t, "菜单左边界", menu.Bounds.X, p12MenuLeft)
	p12Near(t, "菜单上边界", menu.Bounds.Y, p12MenuTop)
	p12Near(t, "菜单宽", menu.Bounds.W, p12MenuWidth)
	if menu.Bounds.H < 210 || menu.Bounds.H > 230 {
		t.Errorf("菜单高 = %g，期望约 217", menu.Bounds.H)
	}
	for _, item := range []string{"Bot 设置", "新建统筹会话", "打开项目目录", "独立安全终端", "暂停监听", "移除此 Bot"} {
		if _, ok := tt.AccessByRole(ui.RoleMenuItem, item); !ok {
			t.Errorf("菜单缺少条目 %q", item)
		}
	}

	// Bot 设置只关菜单。
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
		t.Error("点击 Bot 设置后菜单应关闭")
	}
	if a.Page() != 12 {
		t.Errorf("Bot 设置后应留在 12 页，当前 %d", a.Page())
	}

	// 打开项目目录：展示合成的示例目录内容，不访问真实目录。
	openMenu()
	if err := tt.Click("打开项目目录"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
		t.Error("选择菜单项后菜单应关闭")
	}
	p12Access(t, tt, ui.RoleDialog, "示例项目目录")
	for _, want := range []string{
		"项目目录（本地示例）", "示例路径：owner/RoamBlocks",
		"仅展示合成的示例目录内容，不读取真实文件系统，也不会打开系统文件管理器。",
		"apps/desktop/", "docs/", "scripts/", "AGENTS.md", "TASKS.md",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("目录示例弹层缺少 %q，当前 %q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "示例项目目录"); ok {
		t.Error("关闭后目录示例弹层应消失")
	}
	// 目录示例弹层里可直接定位到 10 页（示例文件页）。
	openMenu()
	if err := tt.Click("打开项目目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("在文件页查看（示例）"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 10 {
		t.Errorf("在文件页查看应跳到 10 页，当前 %d", a.Page())
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "示例项目目录"); ok {
		t.Error("跳到文件页后目录示例弹层应关闭")
	}
	a.GoTo(12)
	tt.Frame()

	// 暂停监听 / 恢复监听只改本地状态。
	openMenu()
	if err := tt.Click("暂停监听"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("已暂停监听（仅本地示例，不影响真实监听）。") {
		t.Errorf("缺少暂停监听提示：%q", tt.Texts())
	}
	openMenu()
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "恢复监听"); !ok {
		t.Error("暂停后菜单应显示恢复监听")
	}
	if err := tt.Click("恢复监听"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("已恢复监听（仅本地示例）。") {
		t.Errorf("缺少恢复监听提示：%q", tt.Texts())
	}

	// 移除此 Bot：本地可撤销移除，隐藏侧栏行与标签、显示恢复入口，
	// Demo 联系人、会话与默认模拟集保持不变。
	d := a.Demo()
	contactsBefore := len(d.Contacts)
	sessionsBefore := len(d.Sessions)
	openMenu()
	if err := tt.Click("移除此 Bot"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 12 {
		t.Errorf("移除后应留在 12 页，当前 %d", a.Page())
	}
	if !tt.HasExactText("已移除 RoamBlocks 工程 Bot") {
		t.Errorf("缺少本地移除空态：%q", tt.Texts())
	}
	if !tt.HasExactText("仅本地模拟移除，未删除真实 Bot、会话或配置。默认示例数据仍保留，可随时恢复。") {
		t.Error("移除空态缺少本地模拟说明")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); ok {
		t.Error("移除后侧栏不应显示 Bot 行")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "RoamBlocks 工程 Bot"); ok {
		t.Error("移除后不应显示 Bot 标签")
	}
	if d.Contact(ContactBotID) == nil {
		t.Fatal("移除此 Bot 不应删除演示联系人")
	}
	if len(d.Contacts) != contactsBefore || len(d.Sessions) != sessionsBefore {
		t.Errorf("移除此 Bot 不应改默认模拟集：contacts %d->%d sessions %d->%d",
			contactsBefore, len(d.Contacts), sessionsBefore, len(d.Sessions))
	}
	if err := tt.Click("恢复示例 Bot"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("恢复后侧栏应重新显示 Bot 行")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "RoamBlocks 工程 Bot"); !ok {
		t.Error("恢复后应重新显示 Bot 标签")
	}
	if !tt.HasExactText("RoamBlocks 工程 Bot · Bot 设置") {
		t.Errorf("恢复后应回到 Bot 设置表单：%q", tt.Texts())
	}
	if !tt.HasExactText("已恢复 RoamBlocks 工程 Bot（仅本地示例）。") {
		t.Error("恢复后应显示本地恢复提示")
	}
	if len(d.Contacts) != contactsBefore || len(d.Sessions) != sessionsBefore {
		t.Error("恢复后默认模拟集应保持完整")
	}
	// 侧栏恢复行同样可撤销移除。
	openMenu()
	if err := tt.Click("移除此 Bot"); err != nil {
		t.Fatal(err)
	}
	a.GoTo(1)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复 RoamBlocks 工程 Bot"); !ok {
		t.Fatal("移除后侧栏应提供恢复行")
	}
	if err := tt.Click("恢复 RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "RoamBlocks 工程 Bot"); !ok {
		t.Error("点击侧栏恢复行后应还原 Bot 行")
	}
	a.GoTo(12)
	tt.Frame()
	if !tt.HasExactText("RoamBlocks 工程 Bot · Bot 设置") {
		t.Error("侧栏恢复后 12 页应回到设置表单")
	}

	// Esc 关闭。
	openMenu()
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
		t.Error("Esc 应关闭菜单")
	}

	// 点击菜单外关闭。
	openMenu()
	tt.ClickAt(ui.Point{X: 1200, Y: 520})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); ok {
		t.Error("点击菜单外应关闭菜单")
	}

	// 键盘：下移到第二项（新建统筹会话），Enter 跳转 2 页并选中统筹。
	openMenu()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.Page() != 2 {
		t.Errorf("新建统筹会话应跳到 2 页，当前 %d", a.Page())
	}
	if d := a.Demo(); d.SessionID != SessionCoord {
		t.Errorf("新建统筹会话应选中统筹会话，当前 %q", d.SessionID)
	}

	// 独立安全终端：跳到 09 页并选终端面板。
	openMenu()
	if err := tt.Click("独立安全终端"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 9 {
		t.Errorf("独立安全终端应跳到 9 页，当前 %d", a.Page())
	}
	if d := a.Demo(); d.SessionID != SessionBotMain {
		t.Errorf("独立安全终端应选中工程 Bot 主会话，当前 %q", d.SessionID)
	} else if sess := d.Session(SessionBotMain); sess != nil && sess.PaneTab != PaneTerminal {
		t.Errorf("独立安全终端应切到终端面板，当前 %q", sess.PaneTab)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12SaveCancelLinkage 核对头像与权限在保存后再编辑、取消时回到已保存值，
// 以及本地保存的目录、开关和模型在切页后保留。
func TestP12SaveCancelLinkage(t *testing.T) {
	a := p12NewApp()
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	d := a.Demo()
	contact := d.Contact(ContactBotID)
	st := p12StateOf(a)

	if err := tt.Click("墨绿 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("仅只读"); err != nil {
		t.Fatal(err)
	}
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("权限示例 Bot")
	if err := tt.Click("选择目录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("owner/mio-docs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("独立 Git 工作树"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("PR 强制独立审查"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("默认模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("默认推理档位"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("低"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if contact.Name != "权限示例 Bot" || contact.Avatar != p12AvatarBot2 {
		t.Fatalf("保存后联系人 = %+v", contact)
	}
	if st.saved.perm != p12PermReadOnly || st.saved.dir != "owner/mio-docs" ||
		st.saved.worktree || st.saved.review || st.saved.model != "Claude Haiku 4" || st.saved.effort != "low" {
		t.Fatalf("保存后本地字段 = %+v", st.saved)
	}
	if !p12Access(t, tt, ui.RoleRadio, "墨绿 Bot 头像").Checked ||
		p12Access(t, tt, ui.RoleRadio, "米色 Bot 头像").Checked {
		t.Error("保存后头像选中态不对")
	}
	if !p12Access(t, tt, ui.RoleButton, "仅只读").Checked ||
		p12Access(t, tt, ui.RoleButton, "允许改源码").Checked {
		t.Error("保存后权限选中态不对")
	}

	// 保存后再改头像与权限、名称，取消应回到已保存值而不是默认值。
	if err := tt.Click("米色 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("允许改源码"); err != nil {
		t.Fatal(err)
	}
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("未保存 Bot")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if contact.Name != "权限示例 Bot" || contact.Avatar != p12AvatarBot2 {
		t.Errorf("取消不应写联系人：%+v", contact)
	}
	if !p12Access(t, tt, ui.RoleRadio, "墨绿 Bot 头像").Checked ||
		!p12Access(t, tt, ui.RoleButton, "仅只读").Checked {
		t.Error("取消后头像与权限应回到已保存值")
	}
	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称").Value; got != "权限示例 Bot" {
		t.Errorf("取消后名称 = %q", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "权限示例 Bot"); !ok {
		t.Error("取消后侧栏应保留已保存的名称")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "权限示例 Bot"); !ok {
		t.Error("取消后标签应保留已保存的名称")
	}
	if st.dir.Peek() != "owner/mio-docs" || st.model.Peek() != "Claude Haiku 4" || st.effort.Peek() != "low" ||
		st.worktree.Peek() || st.review.Peek() {
		t.Errorf("取消后其余字段应保持已保存值：%+v", st)
	}

	// 切到其他页再从右键进入设置：草稿从已保存状态重置，本地字段保留。
	a.GoTo(5)
	tt.Frame()
	if err := tt.RightClick("权限示例 Bot"); err != nil {
		t.Fatalf("右键已改名的 Bot 行失败：%v", err)
	}
	if a.Page() != 12 {
		t.Fatalf("右键后应回到 12 页，当前 %d", a.Page())
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); !ok {
		t.Error("右键应打开 Bot 菜单")
	}
	if got := p12Access(t, tt, ui.RoleTextField, "示例项目目录").Value; got != "owner/mio-docs" {
		t.Errorf("重新进入后目录 = %q", got)
	}
	if got := p12Access(t, tt, ui.RoleTextField, "Bot 名称").Value; got != "权限示例 Bot" {
		t.Errorf("重新进入后名称 = %q", got)
	}
	if !p12Access(t, tt, ui.RoleRadio, "墨绿 Bot 头像").Checked ||
		!p12Access(t, tt, ui.RoleButton, "仅只读").Checked {
		t.Error("重新进入后应保留已保存的头像与权限")
	}
	if st.model.Get() != "Claude Haiku 4" || st.effort.Get() != "low" || st.worktree.Get() || st.review.Get() {
		t.Errorf("重新进入后本地字段被重置：model=%q effort=%q worktree=%v review=%v",
			st.model.Get(), st.effort.Get(), st.worktree.Get(), st.review.Get())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12DrawerMenuAndSync 核对窄窗抽屉内 Bot 行的右键入口、菜单打开后的
// 抽屉关闭，以及保存后抽屉里的名称与头像同步和本地移除/恢复。
func TestP12DrawerMenuAndSync(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 700, 800)
	defer tt.Close()
	d := a.Demo()
	contact := d.Contact(ContactBotID)
	if contact == nil {
		t.Fatal("缺少演示联系人 roamblocks")
	}

	// 打开抽屉，在 Bot 行上右键：进入 12 页并打开夹在窗口内的菜单。
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("点击导航菜单后抽屉应打开")
	}
	if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
		t.Fatalf("抽屉内右键 Bot 行失败：%v", err)
	}
	if a.Page() != 12 {
		t.Fatalf("抽屉右键后应进入 12 页，当前 %d", a.Page())
	}
	if a.DrawerOpen() {
		t.Error("抽屉右键打开菜单时应关闭抽屉")
	}
	menu := p12Access(t, tt, ui.RoleMenu, "Bot 右键菜单")
	if menu.Bounds.X < 8 || menu.Bounds.Y < 8 ||
		menu.Bounds.X+menu.Bounds.W > 700-8+0.6 || menu.Bounds.Y+menu.Bounds.H > 800-8+0.6 {
		t.Errorf("窄窗菜单越界：%+v", menu.Bounds)
	}
	if err := tt.Click("Bot 设置"); err != nil {
		t.Fatal(err)
	}

	// 窄窗设置页编辑头像与名称并保存。
	if err := tt.Click("墨绿 Bot 头像"); err != nil {
		t.Fatal(err)
	}
	p12ClearInput(t, tt, "Bot 名称")
	tt.Type("窄窗示例 Bot")
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if contact.Name != "窄窗示例 Bot" || contact.Avatar != p12AvatarBot2 {
		t.Errorf("窄窗保存后联系人 = %+v", contact)
	}

	// 再开抽屉：Bot 行显示新名称，头像换成墨绿 Bot 头像底色 #1D2A24。
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	row := p12Access(t, tt, ui.RoleButton, "窄窗示例 Bot")
	img := tt.Image()
	px := img.RGBAAt(int(row.Bounds.X)+14, int(row.Bounds.Y+row.Bounds.H/2))
	if px.R < 25 || px.R > 34 || px.G < 38 || px.G > 47 || px.B < 32 || px.B > 41 {
		t.Errorf("窄窗抽屉头像像素 = %v，期望接近墨绿 Bot 头像底色 #1D2A24", px)
	}

	// 抽屉里右键改名为新名称的 Bot 行，可本地移除并从抽屉恢复行还原。
	if err := tt.RightClick("窄窗示例 Bot"); err != nil {
		t.Fatalf("抽屉内右键改名后的 Bot 行失败：%v", err)
	}
	if err := tt.Click("移除此 Bot"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("已移除 RoamBlocks 工程 Bot") {
		t.Error("窄窗移除后应显示本地移除空态")
	}
	if contact.Name != "窄窗示例 Bot" || contact.Avatar != p12AvatarBot2 {
		t.Errorf("窄窗移除不应改演示联系人：%+v", contact)
	}
	if err := tt.Click("打开导航菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "窄窗示例 Bot"); ok {
		t.Error("移除后抽屉不应显示 Bot 行")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复 RoamBlocks 工程 Bot"); !ok {
		t.Fatal("移除后抽屉应提供恢复行")
	}
	if err := tt.Click("恢复 RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if a.DrawerOpen() {
		t.Error("点击抽屉恢复行后应关闭抽屉")
	}
	if !tt.HasExactText("窄窗示例 Bot · Bot 设置") {
		t.Errorf("恢复后应回到设置表单：%q", tt.Texts())
	}
	if contact.Name != "窄窗示例 Bot" || contact.Avatar != p12AvatarBot2 {
		t.Errorf("恢复后联系人应保持：%+v", contact)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP12Showcase 渲染 1440×900 的第 12 页（右键菜单打开，与定稿参考图一致）；
// 设置 MIO_P12_SCREENSHOT 时写出 PR 使用的原生截图
// docs/images/desktop/issue-81.png。
func TestP12Showcase(t *testing.T) {
	a := NewApp()
	a.startAt(12)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	if err := tt.RightClick("RoamBlocks 工程 Bot"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); !ok {
		t.Fatalf("菜单未打开：%q", tt.Texts())
	}
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("image size = %v", img.Rect)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
	if out := os.Getenv("MIO_P12_SCREENSHOT"); out != "" {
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

// p12Contains 用于检查菜单项等文案集合。
func p12Contains(list []string, want string) bool {
	for _, x := range list {
		if strings.Contains(x, want) {
			return true
		}
	}
	return false
}
