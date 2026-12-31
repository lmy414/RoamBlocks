package main

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p07TestView 只画第 7 页主体，画布取定稿主卡片内的可用区域 1140×832，
// 与 #61 的页面插槽一致。
func p07TestView(a *App) func() {
	return func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(7)
		})
	}
}

func p07Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到名字为 %q 的控件，现有文字 %q", name, tt.Texts())
	}
	return info
}

func p07CountText(tt *ui.Tester, want string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == want {
			n++
		}
	}
	return n
}

func p07Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.6 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

// TestP07Defaults 核对定稿 07 页的文字、默认选中态和几何位置。
func TestP07Defaults(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()

	for _, want := range []string{
		"角色与推理", "按会话角色分配默认模型与推理档位。",
		"日常主聊", "直接对话与常规协作", "Claude Sonnet 4", "中",
		"项目监听", "后台事件筛选与简短摘要", "Claude Haiku 4", "关闭",
		"项目统筹", "任务拆分、源码改动与推进", "Claude Opus 4", "高",
		"独立审查", "与执行模型隔离的质量复核", "GPT-5",
		"预算内自动降级", "接近上限时优先切换轻量模型",
		"恢复默认配置", "用量与预算请前往左侧独立页管理",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}

	if got := p07Access(t, tt, ui.RoleTab, "全局默认"); !got.Selected {
		t.Error("默认应选中全局默认作用域")
	}
	if got := p07Access(t, tt, ui.RoleTab, "RoamBlocks"); got.Selected {
		t.Error("RoamBlocks 作用域默认不选中")
	}
	if got := p07Access(t, tt, ui.RoleSwitch, "预算内自动降级"); !got.Checked || got.Expanded {
		t.Errorf("降级开关默认打开，得到 checked=%v expanded=%v", got.Checked, got.Expanded)
	}
	if got := p07Access(t, tt, ui.RoleButton, "恢复默认配置"); got.Expanded {
		t.Error("重置弹层默认收起")
	}
	if _, ok := tt.AccessByRole(ui.RoleList, ""); ok {
		t.Error("默认不应有展开的下拉")
	}

	// 内宽 720 居中：标题左边界 (1140-720)/2 = 210，上内边距 36。
	r, ok := tt.Find("角色与推理")
	if !ok {
		t.Fatal("找不到标题")
	}
	p07Near(t, "标题左边界", r.X, 210)
	p07Near(t, "标题上边界", r.Y, 36)

	// 下拉尺寸与定稿一致：模型 136×32，档位 82×32，间距 8，右边界 930。
	model := p07Access(t, tt, ui.RolePopUpButton, "日常主聊模型")
	effort := p07Access(t, tt, ui.RolePopUpButton, "日常主聊推理档位")
	p07Near(t, "模型下拉宽", model.Bounds.W, 136)
	p07Near(t, "模型下拉高", model.Bounds.H, 32)
	p07Near(t, "档位下拉宽", effort.Bounds.W, 82)
	p07Near(t, "档位下拉高", effort.Bounds.H, 32)
	p07Near(t, "两个下拉的间距", effort.Bounds.X-(model.Bounds.X+model.Bounds.W), 8)
	p07Near(t, "档位下拉的右边界", effort.Bounds.X+effort.Bounds.W, 930)
	p07Near(t, "模型下拉的垂直位置", model.Bounds.Y, effort.Bounds.Y)

	// 恢复按钮与预算入口在最后一行，同高对齐。
	reset := p07Access(t, tt, ui.RoleButton, "恢复默认配置")
	if reset.Bounds.H != 32 {
		t.Errorf("恢复按钮高 %g，期望 32", reset.Bounds.H)
	}
	if reset.Bounds.X != 210 {
		t.Errorf("恢复按钮左边界 %g，期望 210", reset.Bounds.X)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP07RoleSelects 核对每一行的模型与档位下拉都能展开并写回状态。
func TestP07RoleSelects(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()
	st := p07StateOf(a)

	// 档位：打开后七个档位都在，选「极低」后该行显示极低。
	if err := tt.Click("日常主聊推理档位"); err != nil {
		t.Fatal(err)
	}
	if !p07Access(t, tt, ui.RolePopUpButton, "日常主聊推理档位").Expanded {
		t.Error("打开后触发器应带展开状态")
	}
	for _, want := range []string{"关闭", "极低", "低", "中", "高", "极高", "最大"} {
		if !tt.HasExactText(want) {
			t.Errorf("档位下拉里缺少 %q", want)
		}
	}
	if err := tt.Click("极低"); err != nil {
		t.Fatal(err)
	}
	if got := st.values[p07ScopeGlobal][0].effort.Get(); got != "minimal" {
		t.Errorf("日常主聊档位写成 %q，期望 minimal", got)
	}
	if got := p07CountText(tt, "极低"); got != 1 {
		t.Errorf("选完后「极低」出现 %d 次，期望只在触发框里显示 1 次", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleList, ""); ok {
		t.Error("选完后下拉应收起")
	}

	// 模型：把日常主聊改成 GPT-5 会让 GPT-5 出现两次（它和独立审查）。
	if err := tt.Click("日常主聊模型"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleList, ""); !ok {
		t.Error("模型下拉未展开")
	}
	for _, want := range []string{"Claude Opus 4", "Claude Sonnet 4", "Claude Haiku 4", "GPT-5"} {
		if !tt.HasExactText(want) {
			t.Errorf("模型下拉里缺少 %q", want)
		}
	}
	if err := tt.Click("GPT-5"); err != nil {
		t.Fatal(err)
	}
	if got := st.values[p07ScopeGlobal][0].model.Get(); got != "GPT-5" {
		t.Errorf("日常主聊模型写成 %q，期望 GPT-5", got)
	}
	if got := p07CountText(tt, "GPT-5"); got != 2 {
		t.Errorf("选完后 GPT-5 出现 %d 次，期望 2 次", got)
	}

	// 每行各自独立：改第二行的档位不动第一行。
	if err := tt.Click("项目监听模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Opus 4"); err != nil {
		t.Fatal(err)
	}
	if got := st.values[p07ScopeGlobal][1].model.Get(); got != "Claude Opus 4" {
		t.Errorf("项目监听模型写成 %q", got)
	}
	if got := st.values[p07ScopeGlobal][0].model.Get(); got != "GPT-5" {
		t.Errorf("改第二行影响到了第一行：%q", got)
	}
	if got := st.values[p07ScopeGlobal][2].model.Get(); got != "Claude Opus 4" {
		t.Errorf("改第二行影响到了第三行：%q", got)
	}
}

// TestP07ScopeAndReset 核对作用域切换、就地重置弹层的取消、Esc 和确认。
func TestP07ScopeAndReset(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()
	st := p07StateOf(a)

	// 切到 RoamBlocks，选中态跟着变。
	if err := tt.Click("RoamBlocks"); err != nil {
		t.Fatal(err)
	}
	if !p07Access(t, tt, ui.RoleTab, "RoamBlocks").Selected || p07Access(t, tt, ui.RoleTab, "全局默认").Selected {
		t.Error("切到 RoamBlocks 后选中状态不对")
	}

	// 把 RoamBlocks 的独立审查改成 Claude Haiku 4，全局不受影响。
	if err := tt.Click("独立审查模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Claude Haiku 4"); err != nil {
		t.Fatal(err)
	}
	if got := st.values[p07ScopeProject][3].model.Get(); got != "Claude Haiku 4" {
		t.Errorf("项目作用域的独立审查模型写成 %q", got)
	}
	if got := st.values[p07ScopeGlobal][3].model.Get(); got != "GPT-5" {
		t.Errorf("全局作用域被项目改动影响：%q", got)
	}
	if tt.HasExactText("GPT-5") {
		t.Error("RoamBlocks 作用域里不该再出现 GPT-5")
	}

	// 切回全局仍是 GPT-5，再切回项目改动还在。
	if err := tt.Click("全局默认"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("GPT-5") {
		t.Error("全局默认应保留 GPT-5")
	}
	if err := tt.Click("RoamBlocks"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText("GPT-5") {
		t.Error("RoamBlocks 的改动切回来应保留")
	}

	// 重置弹层：文案跟作用域走，位置贴恢复按钮下方 2 DIP，宽 268。
	if err := tt.Click("恢复默认配置"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("重置 4 项角色配置？") {
		t.Error("弹层标题没显示")
	}
	if !tt.HasExactText("仅影响当前「RoamBlocks」作用域。") {
		t.Errorf("弹层说明没跟作用域：%q", tt.Texts())
	}
	if !p07Access(t, tt, ui.RoleButton, "恢复默认配置").Expanded {
		t.Error("弹层打开后恢复按钮应带展开状态")
	}
	dialog := p07Access(t, tt, ui.RoleAlertDialog, "确认恢复默认配置")
	p07Near(t, "弹层宽", dialog.Bounds.W, 268)
	reset := p07Access(t, tt, ui.RoleButton, "恢复默认配置")
	p07Near(t, "弹层左边界", dialog.Bounds.X, reset.Bounds.X)
	p07Near(t, "弹层上边界", dialog.Bounds.Y, reset.Bounds.Y+reset.Bounds.H+2)
	if !tt.Focused("取消") {
		t.Error("弹层打开后焦点应落在取消")
	}

	// 取消只关弹层，不改值。
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText("重置 4 项角色配置？") {
		t.Error("取消后弹层仍显示")
	}
	if p07Access(t, tt, ui.RoleButton, "恢复默认配置").Expanded {
		t.Error("取消后展开状态应清掉")
	}
	if got := st.values[p07ScopeProject][3].model.Get(); got != "Claude Haiku 4" {
		t.Errorf("取消不该改值，当前 %q", got)
	}
	if !tt.Focused("恢复默认配置") {
		t.Error("弹层关闭后焦点应回到恢复按钮")
	}

	// Esc 也只关弹层。
	if err := tt.Click("恢复默认配置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasExactText("重置 4 项角色配置？") {
		t.Error("Esc 后弹层仍显示")
	}
	if got := st.values[p07ScopeProject][3].model.Get(); got != "Claude Haiku 4" {
		t.Errorf("Esc 不该改值，当前 %q", got)
	}

	// 确认重置：只还原 RoamBlocks 的四行，作用域不变，降级开关不变。
	if err := tt.Click("预算内自动降级"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("恢复默认配置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认重置"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText("重置 4 项角色配置？") {
		t.Error("确认后弹层仍显示")
	}
	if got := st.values[p07ScopeProject][3].model.Get(); got != "GPT-5" {
		t.Errorf("重置后项目独立审查模型是 %q，期望 GPT-5", got)
	}
	if !tt.HasExactText("GPT-5") {
		t.Error("重置后应显示默认的 GPT-5")
	}
	if !p07Access(t, tt, ui.RoleTab, "RoamBlocks").Selected {
		t.Error("重置不应切换作用域")
	}
	if p07Access(t, tt, ui.RoleSwitch, "预算内自动降级").Checked {
		t.Error("重置 4 项角色配置不该动降级开关")
	}
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "确认恢复默认配置"); ok {
		t.Error("确认后弹层应关闭")
	}

	// 全局作用域的四行不受项目重置影响。
	if err := tt.Click("全局默认"); err != nil {
		t.Fatal(err)
	}
	if got := st.values[p07ScopeGlobal][3].model.Get(); got != "GPT-5" {
		t.Errorf("全局独立审查模型被改动：%q", got)
	}
}

// TestP07SwitchAndBudget 核对降级开关的点击与键盘切换，以及预算入口跳 15 页。
func TestP07SwitchAndBudget(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()
	st := p07StateOf(a)

	if err := tt.Click("预算内自动降级"); err != nil {
		t.Fatal(err)
	}
	if st.downgrade.Get() {
		t.Error("点击后降级开关应关闭")
	}
	if p07Access(t, tt, ui.RoleSwitch, "预算内自动降级").Checked {
		t.Error("关闭后辅助状态仍为开")
	}
	// 点击把焦点给了开关，空格再切回打开。
	tt.Key(0, ui.KeySpace)
	if !st.downgrade.Get() {
		t.Error("空格应重新打开降级开关")
	}
	if !p07Access(t, tt, ui.RoleSwitch, "预算内自动降级").Checked {
		t.Error("空格后辅助状态未同步")
	}

	// 作用域切换不改降级开关。
	if err := tt.Click("RoamBlocks"); err != nil {
		t.Fatal(err)
	}
	if !p07Access(t, tt, ui.RoleSwitch, "预算内自动降级").Checked {
		t.Error("切换作用域不该改降级开关")
	}

	if err := tt.Click("用量与预算请前往左侧独立页管理"); err != nil {
		t.Fatal(err)
	}
	if a.Page() != 15 {
		t.Errorf("预算入口应跳到 15 页，当前 %d 页", a.Page())
	}
}

// TestP07Keyboard 核对作用域分段的方向键切换与下拉的键盘开关。
func TestP07Keyboard(t *testing.T) {
	a := NewApp()
	tt := ui.NewTester(p07TestView(a), 1140, 832)
	defer tt.Close()
	st := p07StateOf(a)

	if err := tt.Click("全局默认"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if st.scope.Get() != p07ScopeProject {
		t.Errorf("方向键右应切到 RoamBlocks，当前作用域 %d", st.scope.Get())
	}
	if !p07Access(t, tt, ui.RoleTab, "RoamBlocks").Selected {
		t.Error("方向键切换后选中态未同步")
	}
	tt.Key(0, ui.KeyLeft)
	if st.scope.Get() != p07ScopeGlobal {
		t.Errorf("方向键左应切回全局默认，当前作用域 %d", st.scope.Get())
	}

	// 下拉：聚焦后按方向键展开，Esc 收起且不改值。
	if err := tt.Focus("日常主聊模型"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	if _, ok := tt.AccessByRole(ui.RoleList, ""); !ok {
		t.Error("方向键应展开模型下拉")
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleList, ""); ok {
		t.Error("Esc 应收起模型下拉")
	}
	if got := st.values[p07ScopeGlobal][0].model.Get(); got != "Claude Sonnet 4" {
		t.Errorf("Esc 不该改模型，当前 %q", got)
	}
}
