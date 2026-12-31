package main

import (
	"math"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p06TestPage 把第 6 页画进定稿主卡片内可用的 804×832 区域（顶栏 52px 由
// #62 绘制，本页只画其下的内容）。
func p06TestPage(a *App) *ui.Tester {
	a.startAt(6)
	return ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(6)
		})
	}, 804, 832)
}

// p06TestPanel 把右栏「长期记忆」画进 328×884 的卡片区域。
func p06TestPanel(a *App) *ui.Tester {
	a.startAt(6)
	return ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPanel()
		})
	}, kitPaneWidth, 884)
}

func p06Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v、名称 %q 的控件，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p06Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1.0 {
		t.Errorf("%s = %g，期望 %g", what, got, want)
	}
}

// TestP06MemoryModel 核对与 13 页共用的 18 条模拟记忆、分类标签、详情与版本。
func TestP06MemoryModel(t *testing.T) {
	store := newMemoryStore()
	if got := store.Count(); got != 18 {
		t.Fatalf("记忆条数 = %d，期望 18", got)
	}
	all := store.All()
	if len(all) != 18 {
		t.Fatalf("All() 返回 %d 条，期望 18", len(all))
	}
	ids := map[string]bool{}
	titles := map[string]bool{}
	for _, m := range all {
		if m.ID == "" || ids[m.ID] {
			t.Errorf("记忆 ID 为空或重复：%q", m.ID)
		}
		ids[m.ID] = true
		if m.Title == "" || titles[m.Title] {
			t.Errorf("记忆标题为空或重复：%q", m.Title)
		}
		titles[m.Title] = true
		if m.Summary == "" || m.Detail == "" || m.Source == "" || m.Recency == "" {
			t.Errorf("%s 缺少摘要、详情、来源或时间", m.ID)
		}
		if m.ShortCategory() == "" || m.LongCategory() == "" || m.LongCategory() == m.Category {
			t.Errorf("%s 分类标签不完整：short=%q long=%q raw=%q", m.ID, m.ShortCategory(), m.LongCategory(), m.Category)
		}
		if len(m.Versions) == 0 {
			t.Errorf("%s 没有版本历史", m.ID)
		}
		for i, v := range m.Versions {
			if v.Number != i+1 {
				t.Errorf("%s 第 %d 个版本号 = %d，期望 %d", m.ID, i, v.Number, i+1)
			}
			if v.Title == "" || v.Time == "" || v.Detail == "" {
				t.Errorf("%s 版本 v%d 缺少标题、时间或内容", m.ID, v.Number)
			}
		}
		if got, want := m.CurrentVersion(), len(m.Versions); got != want {
			t.Errorf("%s 当前版本 = %d，期望 %d", m.ID, got, want)
		}
	}

	// 定稿 06 页的四条顺序与标签。
	wantFirst := []string{
		"默认深色无框极简风格", "本地服务仅监听 127.0.0.1",
		"不展示虚构占位 Bot", "高代价批量重置用 Pop Confirm",
	}
	for i, title := range wantFirst {
		if all[i].Title != title {
			t.Errorf("第 %d 条记忆 = %q，期望 %q", i+1, all[i].Title, title)
		}
	}
	if got := all[0].ShortCategory() + " · " + all[0].Recency; got != "偏好 · 2 天前" {
		t.Errorf("首条记忆页脚 = %q", got)
	}
	if got := all[3].ShortCategory() + " · " + all[3].Recency; got != "交互 · 今天" {
		t.Errorf("第四条记忆页脚 = %q", got)
	}
	if got := all[0].LongCategory(); got != "个人偏好" {
		t.Errorf("首条长分类 = %q，期望 个人偏好", got)
	}
	if got := all[1].ShortCategory() + "/" + all[1].LongCategory(); got != "约束/项目约束" {
		t.Errorf("第二条分类 = %q，期望 约束/项目约束", got)
	}

	// 定稿 13 页的高代价批量重置：v3 当前版本、v2、v1，并带详情。
	hero := store.Get("mem-04")
	if hero == nil {
		t.Fatal("找不到 mem-04")
	}
	if hero.CurrentVersion() != 3 || len(hero.Versions) != 3 {
		t.Fatalf("mem-04 版本 = v%d（%d 条），期望 v3（3 条）", hero.CurrentVersion(), len(hero.Versions))
	}
	if hero.Versions[0].Title != "初始记录" || hero.Versions[0].Time != "1 周前" {
		t.Errorf("mem-04 v1 = %+v", hero.Versions[0])
	}
	if hero.Versions[1].Title != "补充批量取消规则" || hero.Versions[1].Time != "3 天前" {
		t.Errorf("mem-04 v2 = %+v", hero.Versions[1])
	}
	if hero.Versions[2].Title != "当前版本" || hero.Versions[2].Note != "合并自会话 #12" || hero.Versions[2].Time != "今天 17:40" {
		t.Errorf("mem-04 v3 = %+v", hero.Versions[2])
	}
	if !strings.Contains(hero.Detail, "Pop Confirm") || !strings.Contains(hero.Detail, "Undo Toast") {
		t.Errorf("mem-04 详情缺少关键规则：%q", hero.Detail)
	}
	def := store.Get("mem-01")
	if def.CurrentVersion() != 2 || def.Versions[1].Time != "2 天前" {
		t.Errorf("mem-01 版本不符：v%d %+v", def.CurrentVersion(), def.Versions)
	}
	if store.Get("missing") != nil {
		t.Error("Get 未知 ID 应返回 nil")
	}

	// 搜索：摘要、详情、分类、大小写不敏感，空查询返回全部。
	if got := len(store.Search("")); got != 18 {
		t.Errorf("空查询返回 %d 条，期望 18", got)
	}
	if got := store.Search("tone"); len(got) != 1 || got[0].ID != "mem-01" {
		t.Errorf("搜索 tone 得到 %v，期望只有 mem-01", p06IDs(got))
	}
	if got := store.Search("127.0.0.1"); len(got) != 1 || got[0].ID != "mem-02" {
		t.Errorf("搜索 127.0.0.1 得到 %v，期望只有 mem-02", p06IDs(got))
	}
	if got := store.Search("POP CONFIRM"); len(got) != 1 || got[0].ID != "mem-04" {
		t.Errorf("搜索 POP CONFIRM 得到 %v，期望只有 mem-04", p06IDs(got))
	}
	if got := store.Search("合并自会话 #12"); len(got) != 1 || got[0].ID != "mem-04" {
		t.Errorf("搜索版本备注得到 %v，期望只有 mem-04", p06IDs(got))
	}
	constraints := store.Search("项目约束")
	if len(constraints) == 0 {
		t.Error("搜索分类「项目约束」应有结果")
	}
	for _, m := range constraints {
		if m.Category != MemoryCategoryConstraint {
			t.Errorf("按分类搜索返回了 %s（%s）", m.ID, m.Category)
		}
	}
	if got := store.Search("不存在的词条"); len(got) != 0 {
		t.Errorf("搜索不存在的词条得到 %d 条", len(got))
	}

	// 同一个 App 共用同一份存储，Touch 推进版本信号。
	a := NewApp()
	s1 := memoryStoreFor(a)
	s2 := memoryStoreFor(a)
	if s1 != s2 {
		t.Fatal("同一个 App 的 memoryStoreFor 应返回同一个存储")
	}
	if s1.Count() != 18 {
		t.Errorf("App 内记忆条数 = %d，期望 18", s1.Count())
	}
	before := s1.Version().Get()
	s1.Touch()
	if s1.Version().Get() != before+1 {
		t.Error("Touch 应递增版本信号")
	}
}

func p06IDs(items []*Memory) []string {
	out := make([]string, len(items))
	for i, m := range items {
		out[i] = m.ID
	}
	return out
}

// TestP06PageDefaults 核对定稿 06 页主区的文字、开关状态与几何位置。
func TestP06PageDefaults(t *testing.T) {
	a := NewApp()
	tt := p06TestPage(a)
	defer tt.Close()

	for _, want := range []string{
		"定时计划", "3 项", "新建计划",
		"每日构建与依赖检查", "0 9 * * 1-5", "今天 09:00 · 通过",
		"会话归档与记忆整理", "0 23 * * *", "昨天 23:00 · 归档 4 条",
		"周报摘要与待验收汇总", "0 18 * * 5", "上周五 · 已暂停",
		"最近执行", "通过 · 42s", "今天 09:00", "归档 4 条", "昨天 23:00",
		"通过 · 39s", "昨天 09:00", "跳过 1 条锁文件", "2 天前",
		"再显示 12 条", "已暂停 1 项计划", "撤回",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	// 折叠中的 12 条执行历史不应出现。
	for _, hidden := range []string{"通过 · 41s", "3 天前", "8 天前"} {
		if tt.HasExactText(hidden) {
			t.Errorf("默认不应显示折叠中的历史 %q", hidden)
		}
	}

	for name, want := range map[string]bool{
		"每日构建与依赖检查":  true,
		"会话归档与记忆整理":  true,
		"周报摘要与待验收汇总": false,
	} {
		sw := p06Access(t, tt, ui.RoleSwitch, name)
		if sw.Checked != want {
			t.Errorf("开关 %q checked = %v，期望 %v", name, sw.Checked, want)
		}
		p06Near(t, "开关 "+name+" 宽", sw.Bounds.W, 34)
		p06Near(t, "开关 "+name+" 高", sw.Bounds.H, 20)
	}

	// 页面标题与内宽 720 居中的列表位置。
	title, ok := tt.Find("定时计划")
	if !ok {
		t.Fatal("找不到标题 定时计划")
	}
	p06Near(t, "标题左边界", title.X, 28)
	p06Near(t, "标题上边界", title.Y, 23.5)
	rowTitle, ok := tt.Find("每日构建与依赖检查")
	if !ok {
		t.Fatal("找不到第一项计划标题")
	}
	p06Near(t, "计划行标题左边界", rowTitle.X, 46)
	p06Near(t, "计划行标题上边界", rowTitle.Y, 84)
	sw := p06Access(t, tt, ui.RoleSwitch, "每日构建与依赖检查")
	p06Near(t, "第一行开关右边界", sw.Bounds.X+sw.Bounds.W, 758)

	create := p06Access(t, tt, ui.RoleButton, "新建计划")
	p06Near(t, "新建计划按钮高", create.Bounds.H, 30)
	p06Near(t, "新建计划按钮右边界", create.Bounds.X+create.Bounds.W, 776)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取 %v", u)
	}
}

// TestP06PauseUndoNew 核对暂停/恢复、撤回提示条与新建计划弹层。
func TestP06PauseUndoNew(t *testing.T) {
	a := NewApp()
	tt := p06TestPage(a)
	defer tt.Close()

	// 暂停一项计划：开关关闭，状态改为已暂停，出现撤销提示条。
	if err := tt.Click("每日构建与依赖检查"); err != nil {
		t.Fatal(err)
	}
	if p06Access(t, tt, ui.RoleSwitch, "每日构建与依赖检查").Checked {
		t.Error("点击后开关应关闭")
	}
	if !tt.HasExactText("今天 09:00 · 已暂停") {
		t.Errorf("暂停后状态未更新：%q", tt.Texts())
	}
	if !tt.HasExactText("已暂停 1 项计划") {
		t.Error("暂停后应显示撤销提示条")
	}

	// 撤回恢复启用和通过状态，提示条消失。
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	if !p06Access(t, tt, ui.RoleSwitch, "每日构建与依赖检查").Checked {
		t.Error("撤回后开关应重新打开")
	}
	if !tt.HasExactText("今天 09:00 · 通过") {
		t.Error("撤回后应恢复原状态")
	}
	if tt.HasExactText("已暂停 1 项计划") {
		t.Error("撤回后提示条应消失")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "撤回"); ok {
		t.Error("撤回后不应保留撤回按钮")
	}

	// 恢复已暂停的周报计划，再用撤回恢复为暂停。
	if err := tt.Click("周报摘要与待验收汇总"); err != nil {
		t.Fatal(err)
	}
	if !p06Access(t, tt, ui.RoleSwitch, "周报摘要与待验收汇总").Checked {
		t.Error("点击后周报计划应启用")
	}
	if !tt.HasExactText("上周五 · 已生成周报") || !tt.HasExactText("已恢复 1 项计划") {
		t.Errorf("恢复后状态或提示条不对：%q", tt.Texts())
	}
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	if p06Access(t, tt, ui.RoleSwitch, "周报摘要与待验收汇总").Checked {
		t.Error("撤回后周报计划应回到暂停")
	}
	if !tt.HasExactText("上周五 · 已暂停") {
		t.Error("撤回后应恢复已暂停文字")
	}

	// 新建计划：空名称时创建按钮禁用。
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); !ok {
		t.Fatalf("新建计划弹层未打开，文字 %q", tt.Texts())
	}
	if !tt.HasExactText("仅保存本地模拟状态，不启动系统定时器；执行只写回本地演示会话。") {
		t.Error("弹层缺少本地模拟说明")
	}
	create := p06Access(t, tt, ui.RoleButton, "创建计划")
	if !create.Disabled {
		t.Error("名称为空时创建按钮应禁用")
	}

	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("每周依赖巡检")
	if p06Access(t, tt, ui.RoleButton, "创建计划").Disabled {
		t.Error("填写名称后创建按钮应可用")
	}
	if err := tt.Focus("Cron 表达式"); err != nil {
		t.Fatal(err)
	}
	tt.Type("0 10 * * 1")
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("创建后弹层应关闭")
	}
	for _, want := range []string{"4 项", "每周依赖巡检", "0 10 * * 1", "等待首次运行"} {
		if !tt.HasExactText(want) {
			t.Errorf("新建后缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	if !p06Access(t, tt, ui.RoleSwitch, "每周依赖巡检").Checked {
		t.Error("新建计划默认启用")
	}
	// 不启动任何定时执行：推进时间后仍只有示例文字，条数不变。
	tt.Advance(10_000_000_000)
	if !tt.HasExactText("4 项") || !tt.HasExactText("等待首次运行") {
		t.Error("推进时间后不应有模拟执行改变计划")
	}

	// Esc 关闭弹层，不新增计划。
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); !ok {
		t.Fatal("再次打开新建弹层失败")
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("Esc 应关闭新建弹层")
	}
	if !tt.HasExactText("4 项") {
		t.Error("关闭弹层不应新增计划")
	}
}

// TestP06ExpandHistory 核对执行历史的展开更多与收起。
func TestP06ExpandHistory(t *testing.T) {
	a := NewApp()
	tt := p06TestPage(a)
	defer tt.Close()

	if err := tt.Click("再显示 12 条"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"通过 · 41s", "3 天前", "跳过：无待验收项", "8 天前"} {
		if !tt.HasExactText(want) {
			t.Errorf("展开后缺少历史 %q", want)
		}
	}
	if !tt.HasExactText("收起") {
		t.Error("展开后按钮应变成收起")
	}
	// 16 条历史超过一屏，滚到底再收起。
	tt.Scroll(ui.Point{X: 402, Y: 420}, 0, 2000)
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText("通过 · 41s") {
		t.Error("收起后应隐藏额外的 12 条历史")
	}
	if !tt.HasExactText("再显示 12 条") {
		t.Error("收起后按钮应恢复为再显示 12 条")
	}
}

// TestP06MemoryPanel 核对右栏长期记忆列表、展开更多和搜索。
func TestP06MemoryPanel(t *testing.T) {
	a := NewApp()
	tt := p06TestPanel(a)
	defer tt.Close()

	for _, want := range []string{
		"长期记忆", "18 条",
		"默认深色无框极简风格", "偏好 · 2 天前",
		"本地服务仅监听 127.0.0.1", "约束 · 5 天前",
		"不展示虚构占位 Bot", "产品 · 1 周前",
		"高代价批量重置用 Pop Confirm", "交互 · 今天",
		"再显示 14 条",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("右栏缺少文字 %q，当前 %q", want, tt.Texts())
		}
	}
	store := memoryStoreFor(a)
	if tt.HasExactText(store.All()[4].Title) {
		t.Errorf("默认不应显示第 5 条记忆 %q", store.All()[4].Title)
	}

	// 标题左边界 16，搜索框可聚焦并带占位文字。
	first, ok := tt.Find("默认深色无框极简风格")
	if !ok {
		t.Fatal("找不到第一条记忆")
	}
	p06Near(t, "记忆标题左边界", first.X, 16)
	search := p06Access(t, tt, ui.RoleTextField, "搜索记忆")
	if search.Placeholder != "搜索记忆…" {
		t.Errorf("搜索占位 = %q，期望 搜索记忆…", search.Placeholder)
	}
	if search.Bounds.W < 200 {
		t.Errorf("搜索框宽 = %g，期望占满卡片内宽", search.Bounds.W)
	}
	head, ok := tt.Find("长期记忆")
	if !ok {
		t.Fatal("找不到右栏标题")
	}
	p06Near(t, "右栏标题左边界", head.X, 16+14+7)

	// 展开更多显示全部 18 条。
	if err := tt.Click("再显示 14 条"); err != nil {
		t.Fatal(err)
	}
	for _, m := range store.All() {
		if !tt.HasExactText(m.Title) {
			t.Errorf("展开后缺少记忆 %q", m.Title)
		}
	}
	if !tt.HasExactText("收起") {
		t.Error("展开后应显示收起")
	}
	// 18 条记忆超过一屏，滚到列表底部再收起。
	tt.Scroll(ui.Point{X: 164, Y: 500}, 0, 3000)
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText(store.All()[4].Title) {
		t.Error("收起后应恢复只显示 4 条")
	}

	// 搜索：「Tone」只命中第一条，计数显示 1 / 18 条，折叠按钮隐藏。
	if err := tt.Focus("搜索记忆"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Tone")
	if !tt.HasExactText("默认深色无框极简风格") {
		t.Error("搜索 Tone 应显示第一条记忆")
	}
	if tt.HasExactText("本地服务仅监听 127.0.0.1") {
		t.Error("搜索 Tone 不应显示第二条记忆")
	}
	if !tt.HasExactText("1 / 18 条") {
		t.Errorf("搜索计数未更新：%q", tt.Texts())
	}
	if tt.HasExactText("再显示 14 条") || tt.HasExactText("收起") {
		t.Error("搜索时不显示折叠按钮")
	}

	// 搜索不存在的词：空结果文案和 0 / 18 条。
	mp := p06StateOf(a)
	mp.query.Set("zzzz")
	tt.Frame()
	if !tt.HasExactText("没有匹配的记忆") {
		t.Errorf("无结果时缺少空态文案：%q", tt.Texts())
	}
	if !tt.HasExactText("0 / 18 条") {
		t.Errorf("无结果计数 = %q", tt.Texts())
	}

	// 搜索大小写与分类：小写 tone 也命中，分类「约束」返回对应条目。
	mp.query.Set("tone")
	tt.Frame()
	if !tt.HasExactText("默认深色无框极简风格") {
		t.Error("小写 tone 也应命中")
	}
	mp.query.Set("约束")
	tt.Frame()
	if !tt.HasExactText("本地服务仅监听 127.0.0.1") || !tt.HasExactText("凭据只保存在本机环境变量") {
		t.Errorf("按分类搜索缺少约束类记忆：%q", tt.Texts())
	}

	// 清空搜索恢复 18 条与折叠按钮。
	mp.query.Set("")
	tt.Frame()
	if !tt.HasExactText("18 条") || !tt.HasExactText("再显示 14 条") {
		t.Errorf("清空搜索后未恢复默认列表：%q", tt.Texts())
	}

	// 13 页直接改共享存储并 Touch，06 页右栏跟随刷新。
	store.Get("mem-01").Summary = "共享修改后的说明"
	store.Touch()
	tt.Frame()
	if !tt.HasExactText("共享修改后的说明") {
		t.Error("共享存储修改后右栏应刷新")
	}
}
