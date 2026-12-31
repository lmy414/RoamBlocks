package main

import (
	"math"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p15TestView 只画第 15 页主体，画布取定稿主卡片内的可用区域 1140×832，
// 与 #61 外壳的页面插槽一致。
func p15TestView(a *App) func() {
	return func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(15)
		})
	}
}

func p15Tester(t *testing.T, width, height float32) (*App, *p15State, *ui.Tester) {
	t.Helper()
	a := NewApp()
	tt := ui.NewTester(p15TestView(a), width, height)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, p15StateOf(a), tt
}

func p15Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v 名字 %q 的控件，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p15Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tt.Frame()
}

func p15Type(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Type(text)
	tt.Frame()
}

func p15Replace(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type(text)
	tt.Frame()
}

func p15CountText(tt *ui.Tester, want string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == want {
			n++
		}
	}
	return n
}

func p15Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.6 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

func p15CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("有读取不到信号的静态效果 %v", s)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("绑定内写了信号 %v", w)
	}
}

func p15WantTexts(t *testing.T, tt *ui.Tester, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
}

func p15ProviderContains(p p15Provider, needle string) bool {
	for _, field := range []string{p.ID, p.Name, p.URL, p.Models} {
		if strings.Contains(field, needle) {
			return true
		}
	}
	return false
}

// TestP15Defaults 核对定稿 15 页的默认文字、三条供应商、42% 用量条、两个
// 默认打开的开关和定稿外边距（上 32、左右 40、内宽 720 居中）。
func TestP15Defaults(t *testing.T) {
	a, st, tt := p15Tester(t, 1140, 832)
	chat, exec, review := a.Demo().UsageCategoryTotals()
	wantReset := "重置日期：下月 1 日 · 日常对话 " + UsageFormatTokens(chat) +
		" · 任务执行 " + UsageFormatTokens(exec) + " · 统筹与审查 " + UsageFormatTokens(review) +
		" · 估算费用 " + UsageFormatCost(a.Demo().UsageMonthlySummary().CostMicros)

	p15WantTexts(t, tt, []string{
		"模型供应商与用量",
		"管理模型接入端点与月度用量熔断上限。",
		"添加供应商",
		"已接入供应商",
		"Anthropic",
		"直连 · Claude Opus 4 / Sonnet 4 / Haiku 4 · 延迟 310ms",
		"OpenAI",
		"直连 · GPT-5（用于独立审查隔离）· 延迟 280ms",
		"本机兼容网关",
		"127.0.0.1:4173/v1 · 仅本机回环",
		"月度预算与熔断",
		"本月已用额度",
		"42% · 12.6M / 30M tokens",
		wantReset,
		"80% 用量提醒",
		"达到阈值时在顶栏轻提示，不中断当前任务",
		"超额暂停后台巡检",
		"仍保留 Mio 日常对话与手动触发能力",
	})
	if got := p15CountText(tt, "配置"); got != 3 {
		t.Errorf("配置按钮文字出现 %d 次，期望 3 次", got)
	}
	if len(st.providers) != 3 {
		t.Fatalf("默认供应商 %d 条，期望 3 条", len(st.providers))
	}
	wantNames := []string{"Anthropic", "OpenAI", "本机兼容网关"}
	for i, want := range wantNames {
		if st.providers[i].Name != want {
			t.Errorf("第 %d 条供应商 = %q，期望 %q", i+1, st.providers[i].Name, want)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Error("默认不应打开弹层")
	}

	// 定稿外边距：内宽 720 居中，标题左 210 上 32；主按钮 30 高、右边界 930。
	r, ok := tt.Find("模型供应商与用量")
	if !ok {
		t.Fatal("找不到页标题")
	}
	p15Near(t, "标题左边界", r.X, 210)
	p15Near(t, "标题上边界", r.Y, 32)
	add := p15Access(t, tt, ui.RoleButton, "添加供应商")
	p15Near(t, "添加供应商按钮高", add.Bounds.H, 30)
	p15Near(t, "添加供应商按钮右边界", add.Bounds.X+add.Bounds.W, 930)

	// 42% 用量条：4 高、720 宽，无障碍读数为 0..100 的 42。
	meter := p15Access(t, tt, ui.RoleMeter, "本月已用额度")
	if meter.Min != 0 || meter.Max != 100 || meter.Now != 42 {
		t.Errorf("用量条范围 = %g..%g 当前 %g，期望 0..100 当前 42", meter.Min, meter.Max, meter.Now)
	}
	p15Near(t, "用量条宽", meter.Bounds.W, 720)
	p15Near(t, "用量条高", meter.Bounds.H, 4)

	// 两个提醒开关默认打开，尺寸 34×20。
	for _, name := range []string{"80% 用量提醒", "超额暂停后台巡检"} {
		sw := p15Access(t, tt, ui.RoleSwitch, name)
		if !sw.Checked {
			t.Errorf("%s 开关默认应打开", name)
		}
		p15Near(t, name+"开关宽", sw.Bounds.W, 34)
		p15Near(t, name+"开关高", sw.Bounds.H, 20)
	}
	p15CheckClean(t, tt)
}

// TestP15Switches 核对两个提醒开关可以来回切换并即时反映在无障碍状态上。
func TestP15Switches(t *testing.T) {
	_, st, tt := p15Tester(t, 1140, 832)

	p15Click(t, tt, "80% 用量提醒")
	if st.remind80.Get() {
		t.Error("点击后 80% 用量提醒应关闭")
	}
	if p15Access(t, tt, ui.RoleSwitch, "80% 用量提醒").Checked {
		t.Error("点击后开关无障碍状态应关闭")
	}
	p15Click(t, tt, "80% 用量提醒")
	if !st.remind80.Get() || !p15Access(t, tt, ui.RoleSwitch, "80% 用量提醒").Checked {
		t.Error("再次点击后 80% 用量提醒应打开")
	}

	p15Click(t, tt, "超额暂停后台巡检")
	if st.pauseOverspend.Get() {
		t.Error("点击后超额暂停后台巡检应关闭")
	}
	if p15Access(t, tt, ui.RoleSwitch, "超额暂停后台巡检").Checked {
		t.Error("点击后超额暂停开关无障碍状态应关闭")
	}
	p15CheckClean(t, tt)
}

// TestP15ValidateURL 核对本地地址校验：协议、回环例外、凭据拒绝与格式错误。
func TestP15ValidateURL(t *testing.T) {
	good := []struct {
		raw      string
		want     string
		loopback bool
	}{
		{"https://api.example.test/v1", "https://api.example.test/v1", false},
		{"  https://api.example.test/v1  ", "https://api.example.test/v1", false},
		{"http://127.0.0.1:4173/v1", "http://127.0.0.1:4173/v1", true},
		{"http://localhost:8080/v1", "http://localhost:8080/v1", true},
		{"http://[::1]:9000/v1", "http://[::1]:9000/v1", true},
		{"https://127.0.0.2/v1", "https://127.0.0.2/v1", true},
	}
	for _, tc := range good {
		norm, loopback, msg := p15ValidateURL(tc.raw)
		if msg != "" {
			t.Errorf("p15ValidateURL(%q) 报错 %q，期望通过", tc.raw, msg)
			continue
		}
		if norm != tc.want || loopback != tc.loopback {
			t.Errorf("p15ValidateURL(%q) = %q/%v，期望 %q/%v", tc.raw, norm, loopback, tc.want, tc.loopback)
		}
	}

	bad := []struct {
		raw string
		msg string
	}{
		{"", "接入地址不能为空"},
		{"api.example.test/v1", "请输入有效的 http(s) 接入地址"},
		{"ftp://api.example.test/v1", "请输入有效的 http(s) 接入地址"},
		{"https:///v1", "请输入有效的 http(s) 接入地址"},
		{"http://api.example.test/v1", "除本机回环外请使用 HTTPS"},
		{"https://" + "demo" + ":" + "demo" + "@api.example.test/v1", "接入地址不能包含账号或密码"},
		{"https://api.example.test/v1 x", "接入地址不能包含空白字符"},
		{"https://api.example.test/" + strings.Repeat("a", 200), "接入地址不能超过 200 个字符"},
	}
	for _, tc := range bad {
		_, _, msg := p15ValidateURL(tc.raw)
		if msg != tc.msg {
			t.Errorf("p15ValidateURL(%q) 错误 = %q，期望 %q", tc.raw, msg, tc.msg)
		}
	}
	for _, host := range []string{"localhost", "LOCALHOST", "127.0.0.1", "127.1.2.3", "::1", "[::1]"} {
		if !p15LoopbackHost(host) {
			t.Errorf("p15LoopbackHost(%q) 应为回环", host)
		}
	}
	for _, host := range []string{"api.example.test", "192.168.1.2", "localhost.example.test", ""} {
		if p15LoopbackHost(host) {
			t.Errorf("p15LoopbackHost(%q) 不应为回环", host)
		}
	}
}

// TestP15AddProvider 核对添加弹层的本地校验：空值、短密钥、非本机 HTTP、
// 密码框、修正后添加、不保存密钥，以及重开弹层无残留。
func TestP15AddProvider(t *testing.T) {
	_, st, tt := p15Tester(t, 1140, 832)

	p15Click(t, tt, "添加供应商")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); !ok {
		t.Fatalf("添加弹层未打开，文字 %q", tt.Texts())
	}
	if !tt.Focused("供应商名称") {
		t.Error("打开添加弹层后焦点应在供应商名称")
	}
	if !tt.HasExactText("仅本地校验，不联网；模拟供应商配置保存在本机演示数据，凭据不保存。") {
		t.Error("弹层缺少本地模拟说明")
	}
	keyInfo := p15Access(t, tt, ui.RoleTextField, "API Key")
	if !keyInfo.Password {
		t.Error("API Key 输入框应是密码框")
	}

	// 空表校验：三个必填提示同时出现，不新增供应商。
	p15Click(t, tt, "校验")
	p15WantTexts(t, tt, []string{
		"名称不能为空",
		"接入地址不能为空",
		"API Key 不能为空；本机回环地址可留空",
		"请修正标记的问题后再继续。",
	})
	if len(st.providers) != 3 {
		t.Fatalf("校验失败却新增了供应商：%d 条", len(st.providers))
	}

	// 填写名称、非本机 HTTP 地址与过短密钥：错误随输入实时更新。
	p15Type(t, tt, "供应商名称", "测试供应商")
	p15Type(t, tt, "接入地址", "http://api.example.test/v1")
	p15Type(t, tt, "API Key", "short")
	tt.Frame()
	if tt.HasExactText("名称不能为空") {
		t.Error("填入名称后名称错误应消失")
	}
	p15WantTexts(t, tt, []string{
		"除本机回环外请使用 HTTPS",
		"API Key 至少 8 个字符",
	})
	if !p15Access(t, tt, ui.RoleTextField, "API Key").Password {
		t.Error("输入密钥后仍应是密码框")
	}

	// 非 ASCII 密钥也拒绝。
	p15Replace(t, tt, "API Key", "本地密钥abc123")
	if !tt.HasExactText("API Key 只能包含可见 ASCII 字符") {
		t.Errorf("非 ASCII 密钥未报错，文字 %q", tt.Texts())
	}

	// 修正地址、密钥与模型：本地校验通过。
	p15Replace(t, tt, "接入地址", "https://api.example.test/v1")
	p15Replace(t, tt, "API Key", "demo-key-1234")
	p15Type(t, tt, "默认模型", "Demo Model A / Demo Model B")
	tt.Frame()
	if !tt.HasExactText("本地校验通过 · 仅格式检查，未联网") {
		t.Errorf("修正后应通过本地校验，文字 %q", tt.Texts())
	}
	for _, gone := range []string{
		"除本机回环外请使用 HTTPS",
		"API Key 至少 8 个字符",
		"API Key 只能包含可见 ASCII 字符",
		"请修正标记的问题后再继续。",
	} {
		if tt.HasExactText(gone) {
			t.Errorf("通过校验后不应保留 %q", gone)
		}
	}

	// 添加：写入内存列表，弹层关闭，密钥输入已清空且未写入任何字段。
	p15Click(t, tt, "添加")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); ok {
		t.Fatal("添加后弹层应关闭")
	}
	if len(st.providers) != 4 {
		t.Fatalf("添加后供应商 %d 条，期望 4 条", len(st.providers))
	}
	added := st.providers[3]
	wantDesc := "直连 · Demo Model A / Demo Model B · 延迟 " + itoa(p15SimLatency("测试供应商")) + "ms"
	if added.ID != "custom-1" || added.Name != "测试供应商" || added.URL != "https://api.example.test/v1" ||
		added.Models != "Demo Model A / Demo Model B" || added.Gateway || !added.KeySet ||
		added.Latency != p15SimLatency("测试供应商") {
		t.Errorf("新增供应商 = %+v", added)
	}
	if got, mono := added.desc(); got != wantDesc || mono {
		t.Errorf("新增供应商说明 = %q/%v，期望 %q/false", got, mono, wantDesc)
	}
	if st.edKey.Get() != "" {
		t.Errorf("添加后密钥输入未清空：%q", st.edKey.Get())
	}
	for _, p := range st.providers {
		if p15ProviderContains(p, "demo-key-1234") {
			t.Errorf("供应商记录不应保存密钥原文：%+v", p)
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "demo-key-1234") {
			t.Errorf("界面文字不应回显密钥：%q", text)
		}
	}
	p15WantTexts(t, tt, []string{"测试供应商", wantDesc})
	if _, ok := tt.AccessByRole(ui.RoleButton, "配置 测试供应商"); !ok {
		t.Error("新增供应商行缺少配置按钮")
	}

	// 重开添加弹层：输入框和错误已清空，不残留上次密钥或草稿。
	p15Click(t, tt, "添加供应商")
	for _, field := range []string{"供应商名称", "接入地址", "默认模型", "API Key"} {
		if got := p15Access(t, tt, ui.RoleTextField, field).Value; got != "" {
			t.Errorf("重开添加弹层后 %s = %q，期望为空", field, got)
		}
	}
	if tt.HasExactText("本地校验通过 · 仅格式检查，未联网") {
		t.Error("重开添加弹层不应保留上次校验结论")
	}
	p15Click(t, tt, "取消")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); ok {
		t.Error("取消后弹层应关闭")
	}
	if len(st.providers) != 4 {
		t.Errorf("取消不应改动供应商列表：%d 条", len(st.providers))
	}
	p15CheckClean(t, tt)
}

// TestP15AddLocalGatewayAndDuplicate 核对本机回环可免密钥、重复名称与重名被拒绝。
func TestP15AddLocalGatewayAndDuplicate(t *testing.T) {
	_, st, tt := p15Tester(t, 1140, 832)

	// 本机回环网关：无需 API Key。
	p15Click(t, tt, "添加供应商")
	p15Type(t, tt, "供应商名称", "本地测试网关")
	p15Type(t, tt, "接入地址", "http://127.0.0.1:9000/v1")
	p15Click(t, tt, "校验")
	if !tt.HasExactText("本地校验通过 · 仅格式检查，未联网") {
		t.Errorf("本机回环网关应免密钥通过校验，文字 %q", tt.Texts())
	}
	p15Click(t, tt, "添加")
	if len(st.providers) != 4 {
		t.Fatalf("添加本机网关后 %d 条，期望 4 条", len(st.providers))
	}
	gw := st.providers[3]
	if !gw.Gateway || gw.KeySet || gw.Latency != 0 {
		t.Errorf("本机网关记录 = %+v，期望 gateway/无密钥/无延迟", gw)
	}
	if got, mono := gw.desc(); got != "127.0.0.1:9000/v1 · 仅本机回环" || !mono {
		t.Errorf("本机网关说明 = %q/%v", got, mono)
	}
	p15WantTexts(t, tt, []string{"本地测试网关", "127.0.0.1:9000/v1 · 仅本机回环"})

	// 直连地址空密钥：拒绝。
	p15Click(t, tt, "添加供应商")
	p15Type(t, tt, "供应商名称", "无密钥直连")
	p15Type(t, tt, "接入地址", "https://api.example.test/v1")
	p15Click(t, tt, "添加")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); !ok {
		t.Fatal("缺少密钥时弹层不应关闭")
	}
	if !tt.HasExactText("API Key 不能为空；本机回环地址可留空") {
		t.Errorf("缺少密钥提示缺失，文字 %q", tt.Texts())
	}
	if len(st.providers) != 4 {
		t.Errorf("校验失败不应新增：%d 条", len(st.providers))
	}

	// 重名（不区分大小写）：拒绝。
	p15Replace(t, tt, "供应商名称", "openai")
	p15Replace(t, tt, "接入地址", "https://api.example.test/v1")
	p15Type(t, tt, "API Key", "demo-key-5678")
	p15Click(t, tt, "添加")
	if !tt.HasExactText("名称已存在") {
		t.Errorf("重名未报错，文字 %q", tt.Texts())
	}
	if len(st.providers) != 4 {
		t.Errorf("重名不应新增：%d 条", len(st.providers))
	}

	// Esc 关闭弹层：丢弃密钥与草稿，不新增。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); ok {
		t.Fatal("Esc 应关闭添加弹层")
	}
	if len(st.providers) != 4 {
		t.Errorf("Esc 关闭不应新增：%d 条", len(st.providers))
	}
	if st.edKey.Get() != "" || st.edName.Get() != "" {
		t.Errorf("Esc 关闭后弹层输入未清空：key=%q name=%q", st.edKey.Get(), st.edName.Get())
	}
	p15CheckClean(t, tt)
}

// TestP15ConfigureAndCancel 核对配置弹层预填、只读密钥、校验、保存更新和
// 取消 / Esc 放弃修改。
func TestP15ConfigureAndCancel(t *testing.T) {
	_, st, tt := p15Tester(t, 1140, 832)

	p15Click(t, tt, "配置 Anthropic")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置供应商"); !ok {
		t.Fatalf("配置弹层未打开，文字 %q", tt.Texts())
	}
	if got := p15Access(t, tt, ui.RoleTextField, "供应商名称").Value; got != "Anthropic" {
		t.Errorf("配置弹层名称预填 = %q", got)
	}
	if got := p15Access(t, tt, ui.RoleTextField, "接入地址").Value; got != "https://api.anthropic.com/v1" {
		t.Errorf("配置弹层地址预填 = %q", got)
	}
	if got := p15Access(t, tt, ui.RoleTextField, "默认模型").Value; got != "Claude Opus 4 / Sonnet 4 / Haiku 4" {
		t.Errorf("配置弹层模型预填 = %q", got)
	}
	key := p15Access(t, tt, ui.RoleTextField, "API Key")
	if key.Value != "" || !key.Password {
		t.Errorf("配置弹层密钥应留空且为密码框：value=%q password=%v", key.Value, key.Password)
	}
	if !tt.HasExactText("已配置模拟凭据；留空保持不变。新输入只做格式校验，提交后立即丢弃。") {
		t.Error("配置弹层缺少已配置说明")
	}

	// 改成已有名称 OpenAI：拒绝重名。
	p15Replace(t, tt, "供应商名称", "OpenAI")
	p15Click(t, tt, "校验")
	if !tt.HasExactText("名称已存在") {
		t.Errorf("配置重名未报错，文字 %q", tt.Texts())
	}

	// 改名为 Anthropic 主、保留模型与地址变更，命中非本机 HTTP 错误。
	p15Replace(t, tt, "供应商名称", "Anthropic 主")
	p15Replace(t, tt, "接入地址", "http://api.example.test/v1")
	p15Replace(t, tt, "默认模型", "Claude Opus 4 / Sonnet 4")
	tt.Frame()
	if !tt.HasExactText("除本机回环外请使用 HTTPS") || tt.HasExactText("名称已存在") {
		t.Errorf("地址或名称校验不符合预期，文字 %q", tt.Texts())
	}

	// 修成 HTTPS 后通过本地校验；留空密钥保持已配置。
	p15Replace(t, tt, "接入地址", "https://api.anthropic.com/v2")
	tt.Frame()
	if !tt.HasExactText("本地校验通过 · 仅格式检查，未联网") {
		t.Errorf("修正后应通过本地校验，文字 %q", tt.Texts())
	}
	p15Click(t, tt, "保存")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置供应商"); ok {
		t.Fatal("保存后配置弹层应关闭")
	}
	p := st.providers[0]
	if p.Name != "Anthropic 主" || p.URL != "https://api.anthropic.com/v2" ||
		p.Models != "Claude Opus 4 / Sonnet 4" || !p.KeySet || p.Gateway || p.Latency != 310 {
		t.Errorf("保存后供应商 = %+v", p)
	}
	if got, _ := p.desc(); got != "直连 · Claude Opus 4 / Sonnet 4 · 延迟 310ms" {
		t.Errorf("保存后说明 = %q", got)
	}
	p15WantTexts(t, tt, []string{"Anthropic 主", "直连 · Claude Opus 4 / Sonnet 4 · 延迟 310ms"})
	if tt.HasExactText("Anthropic") {
		t.Error("保存后不应继续显示旧名称")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "配置 Anthropic 主"); !ok {
		t.Error("更新后的供应商行缺少配置按钮")
	}

	// 配置时输入新密钥：只校验格式，保存后立即丢弃，不写入任何字段。
	p15Click(t, tt, "配置 OpenAI")
	p15Type(t, tt, "API Key", "demo-never-store-42")
	p15Click(t, tt, "保存")
	if len(st.providers) != 3 || !st.providers[1].KeySet || st.providers[1].Name != "OpenAI" {
		t.Errorf("保存 OpenAI 模拟密钥后状态异常：%+v", st.providers)
	}
	if st.edKey.Get() != "" {
		t.Errorf("保存后密钥输入未清空：%q", st.edKey.Get())
	}
	for _, p := range st.providers {
		if p15ProviderContains(p, "demo-never-store-42") {
			t.Errorf("供应商记录不应保存密钥原文：%+v", p)
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "demo-never-store-42") {
			t.Errorf("界面文字不应回显密钥：%q", text)
		}
	}

	// 配置本机网关后取消：改动丢弃，列表不变。
	before := st.providers[2]
	p15Click(t, tt, "配置 本机兼容网关")
	if got := p15Access(t, tt, ui.RoleTextField, "供应商名称").Value; got != "本机兼容网关" {
		t.Errorf("网关配置预填名称 = %q", got)
	}
	p15Replace(t, tt, "供应商名称", "取消掉的网关")
	p15Replace(t, tt, "接入地址", "http://127.0.0.1:9999/v1")
	p15Click(t, tt, "取消")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置供应商"); ok {
		t.Fatal("取消后配置弹层应关闭")
	}
	if st.providers[2] != before {
		t.Errorf("取消后网关被改动：%+v，期望 %+v", st.providers[2], before)
	}

	// 再次打开配置并改字段，Esc 关闭也要放弃修改。
	p15Click(t, tt, "配置 本机兼容网关")
	p15Replace(t, tt, "供应商名称", "Esc 丢弃的网关")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, "配置供应商"); ok {
		t.Fatal("Esc 应关闭配置弹层")
	}
	if st.providers[2] != before {
		t.Errorf("Esc 后网关被改动：%+v，期望 %+v", st.providers[2], before)
	}
	p15Click(t, tt, "配置 本机兼容网关")
	if got := p15Access(t, tt, ui.RoleTextField, "供应商名称").Value; got != "本机兼容网关" {
		t.Errorf("重开配置弹层残留草稿：%q", got)
	}
	p15Click(t, tt, "取消")
	p15CheckClean(t, tt)
}

// TestP15NarrowAndPerApp 核对窄宽度可用、两个 App 状态互不影响。
func TestP15NarrowAndPerApp(t *testing.T) {
	a, st, tt := p15Tester(t, 390, 796)
	p15WantTexts(t, tt, []string{
		"模型供应商与用量", "添加供应商", "Anthropic", "本机兼容网关",
		"月度预算与熔断", "本月已用额度", "80% 用量提醒", "超额暂停后台巡检",
	})
	p15Click(t, tt, "80% 用量提醒")
	if st.remind80.Get() {
		t.Error("窄宽度下开关应可切换")
	}
	p15Click(t, tt, "添加供应商")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "添加供应商"); !ok {
		t.Error("窄宽度下应能打开添加弹层")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	p15CheckClean(t, tt)

	b := NewApp()
	other := p15StateOf(b)
	if len(other.providers) != 3 || !other.remind80.Get() || !other.pauseOverspend.Get() {
		t.Error("另一个 App 应使用独立的默认状态")
	}
	if a == b || st == other {
		t.Error("两个 App 不应共享状态")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
