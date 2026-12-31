package main

// 第 15 页「模型供应商与用量」设置。
//
// 定稿：design/mio-ui v12 的 15-Settings-Providers-Budget.html 与 15.webp
// （1440×900，深色）。#61 外壳负责 52px 的「返回工作台 / 设置」顶栏和侧栏，
// 本页只画主体：可用区域约 1140×832，内宽 720 居中，外边距按定稿
// .settings-main（上 32、左右 40、下 48），标题区与 07 页共用同一套标题层级。
//
// 供应商列表、添加 / 配置弹层、校验、月度用量和两个提醒开关全部是本页的
// 内存模拟状态：不联网、不读写文件，也不保存或回显真实凭据。

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(15, "模型供应商与用量", p15Draw)
}

// p15Provider 是共享模型供应商类型在 15 页的别名（#132）。
type p15Provider = ModelProvider

// p15SeedProviders 是定稿 15 页的三条已接入供应商，文案与顺序保持一致。
func p15SeedProviders() []p15Provider {
	return []p15Provider{
		{
			ID: "anthropic", Name: "Anthropic", URL: "https://api.anthropic.com/v1",
			Models: "Claude Opus 4 / Sonnet 4 / Haiku 4", Latency: 310, KeySet: true,
		},
		{
			ID: "openai", Name: "OpenAI", URL: "https://api.openai.com/v1",
			Models: "GPT-5（用于独立审查隔离）", Latency: 280, KeySet: true,
		},
		{
			ID: "local-gateway", Name: "本机兼容网关", URL: "http://127.0.0.1:4173/v1",
			Gateway: true,
		},
	}
}

// p15SimLatency 按名称生成一个固定的模拟延迟（230–379ms），仅用于本地展示。
func p15SimLatency(name string) int {
	sum := 0
	for _, r := range name {
		sum += int(r)
	}
	return 230 + (sum*13)%150
}

// p15EndpointLabel 去掉接入地址的协议前缀，得到定稿里网关行的显示文本。
func p15EndpointLabel(raw string) string {
	u := strings.TrimSpace(raw)
	if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
		return parsed.Host + strings.TrimSuffix(parsed.Path, "/")
	}
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	return strings.TrimSuffix(u, "/")
}

// 编辑弹层的两种模式。
const (
	p15EditorAdd = iota
	p15EditorEdit
)

// p15State 是本页保存在 App.Local 里的本地模拟状态，切页后保留。
type p15State struct {
	providers []p15Provider
	version   *ui.Signal[int]
	nextID    int

	remind80       *ui.Signal[bool]
	pauseOverspend *ui.Signal[bool]

	// 用量预算输入与保存反馈（#143），数值本身保存在共享用量账本。
	budgetInput     *ui.Signal[string]
	budgetMsg       *ui.Signal[string]
	budgetErr       *ui.Signal[bool]
	taskBudgetInput *ui.Signal[string]
	taskBudgetMsg   *ui.Signal[string]
	taskBudgetErr   *ui.Signal[bool]

	edOpen   *ui.Signal[bool]
	edMode   int
	edID     string
	edKeySet bool
	edName   *ui.Signal[string]
	edURL    *ui.Signal[string]
	edModels *ui.Signal[string]
	edKey    *ui.Signal[string]
	edTried  *ui.Signal[bool]
}

func newP15State(a *App) *p15State {
	c := (*ModelConfig)(nil)
	usage := defaultUsageLedger()
	if a != nil {
		c = a.Demo().ensureModelConfig()
		usage = a.Demo().ensureUsage()
	}
	if c == nil {
		c = newModelConfig()
	}
	return &p15State{
		providers:       append([]ModelProvider(nil), c.Providers...),
		version:         ui.NewSignal(0),
		remind80:        ui.NewSignal(c.Remind80),
		pauseOverspend:  ui.NewSignal(c.PauseOverspend),
		budgetInput:     ui.NewSignal(strconv.FormatInt(usage.MonthlyBudgetTokens, 10)),
		budgetMsg:       ui.NewSignal(""),
		budgetErr:       ui.NewSignal(false),
		taskBudgetInput: ui.NewSignal(strconv.FormatInt(usage.DefaultTaskBudgetTokens, 10)),
		taskBudgetMsg:   ui.NewSignal(""),
		taskBudgetErr:   ui.NewSignal(false),
		edOpen:          ui.NewSignal(false),
		edName:          ui.NewSignal(""),
		edURL:           ui.NewSignal(""),
		edModels:        ui.NewSignal(""),
		edKey:           ui.NewSignal(""),
		edTried:         ui.NewSignal(false),
	}
}

func p15StateOf(a *App) *p15State {
	if st, ok := a.Local("page15", func() any { return newP15State(a) }).(*p15State); ok && st != nil {
		return st
	}
	return newP15State(a)
}

// p15SyncFromDemo 把共享模型配置的供应商和预算开关同步到本页状态。
func p15SyncFromDemo(a *App, st *p15State) {
	if a == nil || st == nil {
		return
	}
	c := a.Demo().ensureModelConfig()
	next := append([]ModelProvider(nil), c.Providers...)
	if !providersEqual(st.providers, next) {
		st.providers = next
		st.version.Set(st.version.Peek() + 1)
	}
	if st.remind80.Peek() != c.Remind80 {
		st.remind80.Set(c.Remind80)
	}
	if st.pauseOverspend.Peek() != c.PauseOverspend {
		st.pauseOverspend.Set(c.PauseOverspend)
	}
}

func providersEqual(a, b []ModelProvider) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// p15Errors 是编辑弹层四个字段的校验结果，空串表示该字段通过。
type p15Errors struct {
	Name   string
	URL    string
	Models string
	Key    string
}

func (e p15Errors) any() bool {
	return e.Name != "" || e.URL != "" || e.Models != "" || e.Key != ""
}

// p15LoopbackHost 判断主机名是否是本机回环（localhost、127.0.0.0/8 或 ::1）。
func p15LoopbackHost(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// p15ValidateURL 在本地校验接入地址的格式，不联网。返回去掉首尾空白后的地址、
// 是否本机回环，以及错误说明。
func p15ValidateURL(raw string) (string, bool, string) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return u, false, "接入地址不能为空"
	}
	if len(u) > 200 {
		return u, false, "接入地址不能超过 200 个字符"
	}
	for _, r := range u {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return u, false, "接入地址不能包含空白字符"
		}
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return u, false, "请输入有效的 http(s) 接入地址"
	}
	if parsed.User != nil {
		return u, false, "接入地址不能包含账号或密码"
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return u, false, "接入地址不能包含查询参数或片段"
	}
	host := parsed.Hostname()
	if host == "" {
		return u, false, "请输入有效的 http(s) 接入地址"
	}
	loopback := p15LoopbackHost(host)
	if parsed.Scheme == "http" && !loopback {
		return u, false, "除本机回环外请使用 HTTPS"
	}
	return u, loopback, ""
}

// p15ValidateEditor 校验编辑弹层的四个字段。它只读取传入的值和页面的内存
// 供应商列表，不读写任何外部数据。
func p15ValidateEditor(st *p15State, name, rawURL, models, key string) p15Errors {
	var errs p15Errors

	trimName := strings.TrimSpace(name)
	switch {
	case trimName == "":
		errs.Name = "名称不能为空"
	case strings.ContainsAny(trimName, "\r\n\t"):
		errs.Name = "名称不能包含换行或制表符"
	case utf8.RuneCountInString(trimName) > 24:
		errs.Name = "名称不能超过 24 个字符"
	default:
		for _, p := range st.providers {
			if p.ID == st.edID && st.edMode == p15EditorEdit {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(p.Name), trimName) {
				errs.Name = "名称已存在"
				break
			}
		}
	}

	_, loopback, urlMsg := p15ValidateURL(rawURL)
	if urlMsg != "" {
		errs.URL = urlMsg
	}

	trimModels := strings.TrimSpace(models)
	switch {
	case strings.ContainsAny(trimModels, "\r\n\t"):
		errs.Models = "模型说明不能包含换行或制表符"
	case utf8.RuneCountInString(trimModels) > 60:
		errs.Models = "模型说明不能超过 60 个字符"
	}

	trimKey := strings.TrimSpace(key)
	keepExisting := st.edMode == p15EditorEdit && st.edKeySet
	switch {
	case trimKey == "":
		if !keepExisting && !loopback {
			errs.Key = "API Key 不能为空；本机回环地址可留空"
		}
	case len(trimKey) < 8:
		errs.Key = "API Key 至少 8 个字符"
	case len(trimKey) > 200:
		errs.Key = "API Key 不能超过 200 个字符"
	default:
		for _, r := range trimKey {
			if r < 33 || r > 126 {
				errs.Key = "API Key 只能包含可见 ASCII 字符"
				break
			}
		}
	}
	return errs
}

// p15KeyHint 是 API Key 字段下的本地模拟说明。
func p15KeyHint(st *p15State) string {
	if st.edMode == p15EditorEdit && st.edKeySet {
		return "已配置模拟凭据；留空保持不变。新输入只做格式校验，提交后立即丢弃。"
	}
	return "仅做本地格式校验，提交后立即丢弃；本机回环地址可留空。"
}

func p15KeyPlaceholder(st *p15State) string {
	if st.edMode == p15EditorEdit && st.edKeySet {
		return "已配置 · 留空保持不变"
	}
	return "输入本地模拟密钥（不会保存）"
}

// p15ClearEditor 清空编辑弹层的输入与校验状态，尤其会立即丢弃密钥输入。
func p15ClearEditor(st *p15State) {
	st.edName.Set("")
	st.edURL.Set("")
	st.edModels.Set("")
	st.edKey.Set("")
	st.edTried.Set(false)
	st.edKeySet = false
}

func p15OpenAdd(st *p15State) {
	st.edMode = p15EditorAdd
	st.edID = ""
	st.edKeySet = false
	st.edName.Set("")
	st.edURL.Set("")
	st.edModels.Set("")
	st.edKey.Set("")
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

func p15OpenEdit(st *p15State, id string) {
	idx := -1
	for i := range st.providers {
		if st.providers[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	p := st.providers[idx]
	st.edMode = p15EditorEdit
	st.edID = p.ID
	st.edKeySet = p.KeySet
	st.edName.Set(p.Name)
	st.edURL.Set(p.URL)
	st.edModels.Set(p.Models)
	st.edKey.Set("")
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

func p15CancelEditor(st *p15State) {
	if st.edOpen.Peek() {
		st.edOpen.Set(false)
	}
	p15ClearEditor(st)
}

func p15NextProviderID(st *p15State) string {
	for {
		st.nextID++
		id := "custom-" + strconv.Itoa(st.nextID)
		used := false
		for _, p := range st.providers {
			if p.ID == id {
				used = true
				break
			}
		}
		if !used {
			return id
		}
	}
}

// p15SubmitEditor 只在本地校验通过后把改动写进内存供应商列表；输入的 API Key
// 只参与校验，从不写入供应商记录，随后清空。
func p15SubmitEditor(a *App, st *p15State) {
	name := strings.TrimSpace(st.edName.Peek())
	rawURL := strings.TrimSpace(st.edURL.Peek())
	models := strings.TrimSpace(st.edModels.Peek())
	key := strings.TrimSpace(st.edKey.Peek())
	if errs := p15ValidateEditor(st, name, rawURL, models, key); errs.any() {
		st.edTried.Set(true)
		return
	}
	normURL, loopback, _ := p15ValidateURL(rawURL)
	hadKey := key != ""
	mode, id := st.edMode, st.edID

	var p ModelProvider
	if mode == p15EditorEdit {
		found := false
		for i := range st.providers {
			if st.providers[i].ID != id {
				continue
			}
			p = st.providers[i]
			found = true
			break
		}
		if !found {
			return
		}
	} else {
		p = ModelProvider{ID: p15NextProviderID(st)}
	}
	p.Name = name
	p.URL = normURL
	p.Models = models
	p.Gateway = loopback
	if loopback {
		p.Latency = 0
	} else if p.Latency <= 0 {
		p.Latency = p15SimLatency(name)
	}
	if hadKey {
		p.KeySet = true
	}
	if a != nil {
		if err := a.Demo().SaveModelProvider(p); err != nil {
			st.edTried.Set(true)
			return
		}
		st.providers = a.Demo().ModelProviders()
	} else {
		if mode == p15EditorEdit {
			for i := range st.providers {
				if st.providers[i].ID == id {
					st.providers[i] = p
					break
				}
			}
		} else {
			st.providers = append(st.providers, p)
		}
	}

	st.edOpen.Set(false)
	p15ClearEditor(st)
	st.version.Set(st.version.Peek() + 1)
}

// p15Draw 画第 15 页的主体：内宽 720 居中，外边距与 15 定稿的
// .settings-main 一致（上 32、左右 40、下 48）。
func p15Draw(a *App) {
	st := p15StateOf(a)
	ui.Watch(a.DemoVersion().Get, func(_, _ uint64) {
		p15SyncFromDemo(a, st)
	})
	c := palette(false)
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(32, 40, 48),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
		).Children(func() {
			p15Head(st, c)
			p15Providers(st, c)
			p15Budget(a, st, c)
			p15UsageDetails(a, c)
		})
	})
	p15EditorDialog(a, st, c)
}

// p15Head 是标题区：页标题、说明和「添加供应商」主按钮。
func p15Head(st *p15State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("模型供应商与用量").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(19)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.38), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("管理模型接入端点与月度用量熔断上限。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		kitButtonWith(false, kitBtnPrimary, "添加供应商", func() { p15OpenAdd(st) }, func() {
			icon("plus", 13, c.OnAccent())
			ui.Text("添加供应商")
		}).Style(s.Height(30), s.Padding(0, 12))
	})
}

// p15Providers 是「已接入供应商」分区和随状态刷新的供应商行。
func p15Providers(st *p15State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "已接入供应商").Style(s.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = st.version.Get()
			for _, p := range st.providers {
				p15ProviderRow(st, p, c)
			}
		})
	})
}

// p15ProviderRow 画一条供应商：状态圆点、名称、说明和「配置」按钮。
func p15ProviderRow(st *p15State, p p15Provider, c Colors) {
	desc, mono := p.desc()
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
			).Children(func() {
				kitBeacon(false, kitToneOK)
				ui.Text(p.Name).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				)
			})
			descStyle := []s.Attr{
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(3), s.FontFeatures("tnum"),
			}
			if mono {
				descStyle[0] = s.Font(kitFontMono)
			}
			ui.Text(desc).Style(descStyle...)
		})
		kitButtonWith(false, kitBtnSecondary, "配置 "+p.Name, func() { p15OpenEdit(st, p.ID) }, func() {
			ui.Text("配置")
		})
	})
}

// p15Budget 是「月度预算与熔断」分区：由共享用量账本计算的用量条、
// 月度与任务预算设置、80% 提醒和超额暂停开关、暂停记录与解除入口。
func p15Budget(a *App, st *p15State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "月度预算与熔断").Style(s.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			p15Usage(a, c)
			p15UsageNotice(a, c)
		})
		p15ToggleRow("80% 用量提醒", "达到阈值时在顶栏轻提示，不中断当前任务", st.remind80, func(v bool) {
			if a != nil {
				cfg := a.Demo().ensureModelConfig()
				if cfg.Remind80 != v {
					cfg.Remind80 = v
					a.Demo().Touch()
				}
			}
		}, c)
		p15ToggleRow("超额暂停后台巡检", "仍保留 Mio 日常对话与手动触发能力", st.pauseOverspend, func(v bool) {
			if a != nil {
				cfg := a.Demo().ensureModelConfig()
				if cfg.PauseOverspend != v {
					cfg.PauseOverspend = v
					a.Demo().Touch()
				}
			}
		}, c)
		p15BudgetSettingRow(a, st, "月度预算", "超出上限后按下方开关暂停后台巡检；仍保留日常对话与手动触发",
			st.budgetInput, "月度预算（Token）", "保存月度预算", st.budgetMsg, st.budgetErr,
			func(a *App, limit int64) error { return a.Demo().SetMonthlyBudgetTokens(limit) },
			"已保存月度预算：", c)
		p15BudgetSettingRow(a, st, "任务默认预算", "单个任务覆盖执行、返工与审查；可按任务单独覆盖",
			st.taskBudgetInput, "任务默认预算（Token）", "保存任务预算", st.taskBudgetMsg, st.taskBudgetErr,
			func(a *App, limit int64) error { return a.Demo().SetDefaultTaskBudgetTokens(limit) },
			"已保存任务预算：", c)
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			p15BudgetHolds(a, c)
		})
	})
}

// p15Usage 是本月已用额度的计算进度条、分类构成和估算费用，数字全部来自
// 共享用量账本与月度预算，不在页面里写死。
func p15Usage(a *App, c Colors) {
	d := a.Demo()
	status := d.MonthlyBudgetStatus()
	sum := d.UsageMonthlySummary()
	fraction := float32(status.Percent) / 100
	meterNow := status.Percent
	if meterNow < 0 {
		meterNow = 0
	}
	if meterNow > 100 {
		meterNow = 100
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(16),
		).Children(func() {
			ui.Text("本月已用额度").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(fmt.Sprintf("%d%% · %s / %s tokens", status.Percent,
				UsageFormatTokens(status.UsedTokens), UsageFormatTokens(status.LimitTokens))).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Muted), s.FontFeatures("tnum"),
			)
		})
		meter := kitMeter(false, fraction)
		meter.Style(s.MarginTop(10)).Role(ui.RoleMeter).Label("本月已用额度").Range(0, 100, meterNow)
		ui.Text("重置日期：下月 1 日 · "+p15UsageBreakdown(d)+" · 估算费用 "+UsageFormatCost(sum.CostMicros)).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),

			s.TextColor(c.Subtle), s.MarginTop(8), s.FontFeatures("tnum"),
		)
	})
}

// p15UsageBreakdown 汇总当前月份按日常对话、任务执行、统筹与审查分类的 Token。
func p15UsageBreakdown(d *Demo) string {
	chat, exec, review := d.UsageCategoryTotals()
	parts := make([]string, 0, 3)
	if chat > 0 {
		parts = append(parts, "日常对话 "+UsageFormatTokens(chat))
	}
	if exec > 0 {
		parts = append(parts, "任务执行 "+UsageFormatTokens(exec))
	}
	if review > 0 {
		parts = append(parts, "统筹与审查 "+UsageFormatTokens(review))
	}
	if len(parts) == 0 {
		return "暂无用量"
	}
	return strings.Join(parts, " · ")
}

// p15UsageNotice 显示当前生效的 80% 提醒或超限提示；没有提醒时不占空间。
func p15UsageNotice(a *App, c Colors) {
	rem := a.Demo().UsageReminder()
	if strings.TrimSpace(rem.Text) == "" {
		return
	}
	tone := kitToneWarn
	if rem.Level == UsageLevelError {
		tone = kitToneErr
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(10, 0), s.PaddingLeft(12), s.PaddingRight(12), s.Radius(kitRadiusSmall),
		s.Background(c.Well),
	).Children(func() {
		kitDot(false, tone)
		ui.Text(rem.Text).Style(
			s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(kitToneText(false, tone)), s.FontFeatures("tnum"),
		)
	})
}

// p15BudgetSettingRow 是一行预算设置：左侧标题说明与保存反馈，右侧输入与保存按钮。
func p15BudgetSettingRow(a *App, st *p15State, title, desc string, input *ui.Signal[string],
	fieldLabel, btnLabel string, msg *ui.Signal[string], msgErr *ui.Signal[bool],
	save func(*App, int64) error, okPrefix string, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(16), s.Wrap(true),
		s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(desc).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(3),
			)
			ui.Dynamic(func() {
				text := msg.Get()
				if strings.TrimSpace(text) == "" {
					return
				}
				col := kitToneText(false, kitToneOK)
				if msgErr.Get() {
					col = kitToneText(false, kitToneErr)
				}
				ui.Text(text).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(col), s.FontFeatures("tnum"),
				)
			})
		})
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		).Children(func() {
			in := kitInput(false, input, "30000000")
			in.Label(fieldLabel)
			in.Style(s.Width(126))
			in.OnSubmit(func() { p15SaveBudget(a, input, msg, msgErr, save, okPrefix) })
			kitButton(false, kitBtnSecondary, btnLabel, func() {
				p15SaveBudget(a, input, msg, msgErr, save, okPrefix)
			})
		})
	})
	_ = st
}

// p15SaveBudget 校验并保存一行预算输入；失败保留原值并显示错误，不写账本。
func p15SaveBudget(a *App, input *ui.Signal[string], msg *ui.Signal[string], msgErr *ui.Signal[bool],
	save func(*App, int64) error, okPrefix string) {
	if input == nil {
		return
	}
	raw := strings.TrimSpace(input.Get())
	limit, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || limit <= 0 || limit > 1_000_000_000_000 {
		if msgErr != nil {
			msgErr.Set(true)
		}
		if msg != nil {
			msg.Set("请输入大于 0 的整数 Token")
		}
		return
	}
	if a != nil && save != nil {
		if err := save(a, limit); err != nil {
			if msgErr != nil {
				msgErr.Set(true)
			}
			if msg != nil {
				msg.Set("预算未保存：" + err.Error())
			}
			return
		}
	}
	input.Set(strconv.FormatInt(limit, 10))
	if msgErr != nil {
		msgErr.Set(false)
	}
	if msg != nil {
		msg.Set(okPrefix + UsageFormatTokens(limit) + " tokens")
	}
}

// p15BudgetHolds 列出当前仍生效的预算暂停，并提供人工解除后继续的入口。
func p15BudgetHolds(a *App, c Colors) {
	holds := a.Demo().ActiveBudgetHolds()
	if len(holds) == 0 {
		return
	}
	for _, hold := range holds {
		if hold == nil {
			continue
		}
		hold := hold
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(10, 0),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
				kitDot(false, kitToneErr)
				ui.Text(hold.Reason).Style(
					s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.LineHeight(1.5), s.TextColor(kitToneText(false, kitToneErr)), s.FontFeatures("tnum"),
				)
			})
			label := "解除暂停"
			if hold.Scope == BudgetScopeMonth {
				label = "解除月度暂停"
			} else if hold.Scope == BudgetScopeTask {
				label = "解除任务暂停 " + hold.Key
			}
			kitButton(false, kitBtnSecondary, label, func() {
				a.Demo().ReleaseBudgetHold(hold.Scope, hold.Key)
			})
		})
	}
}

// p15UsageDetails 汇总任务逐轮用量与会话/项目用量，全部读取共享用量账本。
func p15UsageDetails(a *App, c Colors) {
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		p15TaskUsageSection(a, c)
		p15BucketUsageSection(a, c)
	})
}

func p15TaskUsageSection(a *App, c Colors) {
	d := a.Demo()
	items := d.TaskUsageSummaries()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "任务用量与轮次").Style(s.LineHeight(1.5))
		if len(items) == 0 {
			ui.Text("暂无任务用量记录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		for _, ts := range items {
			ts := ts
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
				s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				title := ts.TaskID
				if strings.TrimSpace(ts.TaskTitle) != "" {
					title += " " + ts.TaskTitle
				}
				meta := fmt.Sprintf("%s · 估算 %s · %d 次",
					UsageFormatTokens(ts.Summary.TotalTokens), UsageFormatCost(ts.Summary.CostMicros), ts.Summary.Calls)
				if ts.ReworkRounds > 0 {
					meta += fmt.Sprintf(" · 返工 %d 轮", ts.ReworkRounds)
				}
				if ts.ReviewRounds > 0 {
					meta += fmt.Sprintf(" · 审查 %d 次", ts.ReviewRounds)
					if ts.ReviewReturned > 0 {
						meta += fmt.Sprintf("（退回 %d）", ts.ReviewReturned)
					}
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(12),
				).Children(func() {
					ui.Text(title).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(c.Ink),
					)
					ui.Text(meta).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(c.Muted), s.FontFeatures("tnum"),
					)
				})
				for _, rd := range ts.Rounds {
					for _, rec := range rd.Records {
						if rec == nil {
							continue
						}
						line := p15UsageRecordLine(rd.Round, rec)
						ui.Text(line).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(c.Subtle), s.FontFeatures("tnum"),
						)
					}
				}
			})
		}
	})
}

func p15UsageRecordLine(round int, rec *UsageRecord) string {
	phase := UsagePhaseLabel(rec.Phase)
	if rec.Failed {
		return fmt.Sprintf("第 %d 轮%s · %s · 失败请求（不计费）", roundAtLeastOne(round), phase, rec.Model)
	}
	effort := EffortLabel(rec.Effort)
	if effort == "" {
		effort = rec.Effort
	}
	line := fmt.Sprintf("第 %d 轮%s · %s · %s · %s · %s · 估算 %s",
		roundAtLeastOne(round), phase, rec.Model, effort,
		UsageFormatDuration(rec.DurationMs), UsageFormatTokens(rec.TotalTokens), UsageFormatCost(rec.CostMicros))
	if rec.Phase == UsagePhaseReview {
		switch rec.Verdict {
		case "pass":
			line += " · 通过"
		case "return":
			line += " · 退回"
		}
	}
	return line
}

func p15BucketUsageSection(a *App, c Colors) {
	d := a.Demo()
	sessions := d.SessionUsageSummaries()
	projects := d.ProjectUsageSummaries()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "会话与项目用量").Style(s.LineHeight(1.5))
		if len(sessions) == 0 && len(projects) == 0 {
			ui.Text("暂无会话或项目用量记录。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.Padding(12, 0),
			)
			return
		}
		for _, b := range sessions {
			b := b
			p15BucketUsageRow("会话", b, c)
		}
		for _, b := range projects {
			b := b
			p15BucketUsageRow("项目", b, c)
		}
	})
}

func p15BucketUsageRow(kind string, b UsageBucket, c Colors) {
	sum := b.Summary
	meta := fmt.Sprintf("%s · %s · 估算 %s · %d 次（手动 %d / 后台 %d）",
		UsageFormatTokens(sum.TotalTokens), UsageFormatDuration(int(sum.DurationMs)),
		UsageFormatCost(sum.CostMicros), sum.Calls, sum.ManualCalls, sum.BackgroundCalls)
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(3),
		s.Padding(10, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(12),
		).Children(func() {
			ui.Text(kind+" · "+b.Label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(meta).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Muted), s.FontFeatures("tnum"),
			)
		})
		ui.Text(UsageSummaryModelsText(sum)).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle),
		)
	})
}

// p15ToggleRow 是一行预算开关：标题、说明和右侧 34×20 开关。
func p15ToggleRow(title, desc string, on *ui.Signal[bool], onChange func(bool), c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(desc).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(3),
			)
		})
		sw := kitSwitch(false, on).Label(title)
		if onChange != nil {
			sw.OnChange(func() { onChange(on.Peek()) })
		}
	})
}

// p15FieldLabel 是弹层里的字段标签。
func p15FieldLabel(text string, c Colors) {
	ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Muted),
	)
}

// p15ErrorLine 在字段下方显示该字段的校验错误；点过「校验」或提交前不显示。
func p15ErrorLine(st *p15State, pick func(p15Errors) string, c Colors) {
	ui.Dynamic(func() {
		if !st.edTried.Get() {
			return
		}
		errs := p15ValidateEditor(st, st.edName.Get(), st.edURL.Get(), st.edModels.Get(), st.edKey.Get())
		if msg := pick(errs); msg != "" {
			ui.Text(msg).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneErr)),
			)
		}
	})
}

// p15EditorDialog 是本地模拟的添加 / 配置供应商弹层。校验只在本地按格式进行，
// 不访问网络；密钥输入使用密码框，只在本次校验时读取，提交、取消或关闭即清空。
func p15EditorDialog(a *App, st *p15State, c Colors) {
	// 点外面或按 Esc 关闭弹层时，同样立即丢弃输入的密钥和草稿字段。
	ui.Watch(st.edOpen.Get, func(open, prev bool) {
		if prev && !open {
			p15ClearEditor(st)
		}
	})
	ui.Dialog(st.edOpen, func(panel ui.Element) {
		editing := st.edMode == p15EditorEdit
		title := "添加供应商"
		if editing {
			title = "配置供应商"
		}
		panel.Label(title).Style(
			s.Width(s.Fill), s.MaxWidth(440), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("仅本地校验，不联网；模拟供应商配置保存在本机演示数据，凭据不保存。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle),
			)

			// 名称
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p15FieldLabel("供应商名称（必填）", c)
				in := kitInput(false, st.edName, "例如：Anthropic")
				in.Label("供应商名称")
				in.Style(s.Width(s.Fill))
				in.AutoFocus()
				in.OnSubmit(func() { p15SubmitEditor(a, st) })
				p15ErrorLine(st, func(e p15Errors) string { return e.Name }, c)
			})

			// 接入地址
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p15FieldLabel("接入地址（必填）", c)
				in := kitInput(false, st.edURL, "https://api.example.com/v1")
				in.Label("接入地址")
				in.Style(s.Width(s.Fill))
				in.OnSubmit(func() { p15SubmitEditor(a, st) })
				p15ErrorLine(st, func(e p15Errors) string { return e.URL }, c)
			})

			// 默认模型（可选）
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p15FieldLabel("默认模型（可选）", c)
				in := kitInput(false, st.edModels, "例如：Claude Sonnet 4 / Haiku 4")
				in.Label("默认模型")
				in.Style(s.Width(s.Fill))
				in.OnSubmit(func() { p15SubmitEditor(a, st) })
				p15ErrorLine(st, func(e p15Errors) string { return e.Models }, c)
			})

			// API Key（密码框，仅本地格式校验）
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p15FieldLabel("API Key（仅本地校验）", c)
				in := kitInput(false, st.edKey, p15KeyPlaceholder(st))
				in.Label("API Key")
				in.Password(true)
				in.Style(s.Width(s.Fill))
				in.OnSubmit(func() { p15SubmitEditor(a, st) })
				p15ErrorLine(st, func(e p15Errors) string { return e.Key }, c)
				ui.Text(p15KeyHint(st)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			})

			// 校验结论
			ui.Dynamic(func() {
				if !st.edTried.Get() {
					return
				}
				errs := p15ValidateEditor(st, st.edName.Get(), st.edURL.Get(), st.edModels.Get(), st.edKey.Get())
				if errs.any() {
					ui.Text("请修正标记的问题后再继续。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(kitToneText(false, kitToneErr)),
					)
					return
				}
				ui.Text("本地校验通过 · 仅格式检查，未联网").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneOK)),
				)
			})
		})

		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(8),
			s.Padding(12, 18, 18, 18),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() { p15CancelEditor(st) })
			kitButton(false, kitBtnSecondary, "校验", func() { st.edTried.Set(true) })
			primary := "添加"
			if editing {
				primary = "保存"
			}
			kitButton(false, kitBtnPrimary, primary, func() { p15SubmitEditor(a, st) })
		})
	})
}
