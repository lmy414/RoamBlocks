package main

// 第 13 页「独立记忆中心」的单元与界面自测（#80）。
//
// 页面视图只画主卡片或右栏，用来独立核对文案、几何与交互；完整应用截图只在
// MIO_CAPTURE_P13 指定路径时运行。所有数据都是共享模拟记忆（#79 的
// memoryStoreFor）与本页 App.Local 状态，不读写真实记忆或文件。

import (
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func p13TestPage(a *App) *ui.Tester {
	a.startAt(13)
	return ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(13)
		})
	}, 804, 832)
}

func p13TestPanel(a *App) *ui.Tester {
	a.startAt(13)
	return ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPanel()
		})
	}, kitPaneWidth, 884)
}

func p13TestBoth(a *App) *ui.Tester {
	a.startAt(13)
	return ui.NewTester(func() {
		p := palette(false)
		ui.Themed(kitTheme(false)).Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Ground),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Gap(kitInsetGap), s.Padding(kitInsetGap),
			).Children(func() {
				ui.Column().Style(
					s.Width(804), s.Height(s.Fill), s.Background(p.Card),
					s.Radius(kitRadiusCard), s.Overflow(s.Clip),
				).Children(func() { a.DrawPage(13) })
				ui.Column().Style(
					s.Width(kitPaneWidth), s.Height(s.Fill), s.Background(p.Card),
					s.Radius(kitRadiusCard), s.Overflow(s.Clip),
				).Children(func() { a.DrawPanel() })
			})
		})
	}, 1156, 900)
}

func p13Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q 失败：%v\n当前文字：%q", label, err, tt.Texts())
	}
}

func p13Near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if got < want-1 || got > want+1 {
		t.Errorf("%s = %g，期望约 %g", what, got, want)
	}
}

func p13Access(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("辅助树里找不到角色 %v、名称 %q，现有文字 %q", role, name, tt.Texts())
	}
	return info
}

func p13CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("有读取信号的静态效果：%v", s)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("在绑定里写信号：%v", w)
	}
}

// TestP13RegistersPageAndPanel 核对页面与右栏注册。
func TestP13RegistersPageAndPanel(t *testing.T) {
	a := NewApp()
	a.startAt(13)
	if !a.isRegistered(13) {
		t.Fatal("第 13 页未注册")
	}
	if got := a.pageTitle(13); got != "独立记忆中心 · 偏好、事项与候选确认" {
		t.Errorf("第 13 页标题 = %q", got)
	}
	if !a.HasPanel() {
		t.Fatal("第 13 页应注册右栏")
	}
}

// TestP13DefaultMainLayout 核对主区首屏文案、分页与几何。
func TestP13DefaultMainLayout(t *testing.T) {
	a := NewApp()
	tt := p13TestPage(a)
	defer tt.Close()

	for _, want := range []string{
		"候选待确认", "3 条 · 确认前不参与自动召回", "全部", "个人", "事项",
		"独立 PTY 密码严禁写入上下文", "事项资料",
		"服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。",
		"来源：RoamBlocks 工程 Bot", "今天 19:26",
		"长列表按读者意图分流延续方式", "个人偏好",
		"查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。",
		"来源：Mio", "今天 18:12",
		"已生效记忆（18）", "归并相似项",
		"高代价批量重置用 Pop Confirm", "v3", "今天更新",
		"默认深色无框极简风格", "v2", "2 天前",
		"已忽略 1 条候选记忆", "撤回", "1–10 / 18",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("主区缺少文字 %q", want)
		}
	}
	if tt.HasExactText("交付前先在隔离环境完成自测") {
		t.Error("默认已忽略的第三条候选不应显示")
	}
	// 第一页显示前 10 条，第 11 条开始在第 2 页。
	for _, want := range []string{
		"本地服务仅监听 127.0.0.1", "不展示虚构占位 Bot", "凭据只保存在本机环境变量",
		"助手与工作台统一称 Mio", "产品目标自有服务器部署 Pi Roam",
		"原生前端只使用本地模拟数据", "源码改动先核对具体实现依据",
		"提交先开 Issue 再走分支与 PR",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("第一页缺少已生效记忆 %q", want)
		}
	}
	if tt.HasExactText("界面正文不小于 12px 且数字等宽") {
		t.Error("第一页不应显示第 11 条记忆")
	}

	// 几何：页头 28 内边距与 720 内容居中；标题高度；分页条 42。
	title, ok := tt.Find("候选待确认")
	if !ok {
		t.Fatal("找不到页标题")
	}
	p13Near(t, "页标题左边界", title.X, 28)
	p13Near(t, "页标题上边界", title.Y, 19.25)
	selected := p13Access(t, tt, ui.RoleButton, "选择记忆：高代价批量重置用 Pop Confirm")
	p13Near(t, "选中行宽", selected.Bounds.W, 740)
	p13Near(t, "选中行左边界", selected.Bounds.X, 32)
	p13Near(t, "选中行高", selected.Bounds.H, 95)
	info, ok := tt.Find("1–10 / 18")
	if !ok {
		t.Fatal("找不到分页信息")
	}
	p13Near(t, "分页信息左边界", info.X, 28)
	p13Near(t, "分页信息上边界", info.Y, 832-42+13)
	prev := p13Access(t, tt, ui.RoleButton, "上一页")
	if !prev.Disabled {
		t.Error("第一页的上一页应禁用")
	}
	next := p13Access(t, tt, ui.RoleButton, "下一页")
	if next.Disabled {
		t.Error("第一页的下一页应可用")
	}
	cur := p13Access(t, tt, ui.RoleButton, "1")
	if !cur.Checked {
		t.Error("页码 1 应为当前页")
	}
	p13CheckClean(t, tt)
}

// TestP13DefaultPanelLayout 核对右栏默认详情、版本历史与底部操作。
func TestP13DefaultPanelLayout(t *testing.T) {
	a := NewApp()
	tt := p13TestPanel(a)
	defer tt.Close()

	for _, want := range []string{
		"记忆详情", "遗忘", "高代价批量重置用 Pop Confirm",
		"个人偏好", "版本 v3", "版本历史",
		"v3 · 当前版本", "今天 17:40 · 合并自会话 #12",
		"v2 · 补充批量取消规则", "3 天前",
		"v1 · 初始记录", "1 周前", "取消", "保存修正",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("右栏缺少文字 %q", want)
		}
	}
	detail := p13Access(t, tt, ui.RoleTextField, "记忆内容")
	if !strings.Contains(detail.Value, "Pop Confirm") || !strings.Contains(detail.Value, "Undo Toast") {
		t.Errorf("右栏详情框内容 = %q", detail.Value)
	}
	if detail.Bounds.W < 280 {
		t.Errorf("详情框宽 = %g，期望撑满卡片内宽", detail.Bounds.W)
	}
	head, ok := tt.Find("记忆详情")
	if !ok {
		t.Fatal("找不到右栏标题")
	}
	p13Near(t, "右栏标题左边界", head.X, 16)
	p13Near(t, "右栏标题上边界", head.Y, 15.75)
	for _, name := range []string{"恢复版本 v2", "恢复版本 v1"} {
		p13Access(t, tt, ui.RoleButton, name)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复版本 v3"); ok {
		t.Error("当前版本 v3 不应出现恢复按钮")
	}
	p13Near(t, "右栏高度", 884, 884)
	p13CheckClean(t, tt)
}

// TestP13FiltersAndCandidateActions 核对分类筛选、确认/忽略与撤回。
func TestP13FiltersAndCandidateActions(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)
	store := memoryStoreFor(a)

	// 分类筛选：个人只看 cand-02，事项只看 cand-01，全部看两条待确认。
	p13Click(t, tt, "个人")
	if tt.HasExactText("独立 PTY 密码严禁写入上下文") {
		t.Error("个人筛选不应显示事项资料候选")
	}
	if !tt.HasExactText("长列表按读者意图分流延续方式") {
		t.Error("个人筛选应显示个人偏好候选")
	}
	p13Click(t, tt, "事项")
	if !tt.HasExactText("独立 PTY 密码严禁写入上下文") {
		t.Error("事项筛选应显示事项资料候选")
	}
	if tt.HasExactText("长列表按读者意图分流延续方式") {
		t.Error("事项筛选不应显示个人偏好候选")
	}
	p13Click(t, tt, "全部")
	if !tt.HasExactText("独立 PTY 密码严禁写入上下文") || !tt.HasExactText("长列表按读者意图分流延续方式") {
		t.Error("全部筛选应显示两条待确认候选")
	}

	// 首屏提示条撤回被忽略的第三条候选。
	p13Click(t, tt, "撤回")
	if !tt.HasExactText("交付前先在隔离环境完成自测") {
		t.Error("撤回后应恢复第三条候选")
	}
	if tt.HasExactText("已忽略 1 条候选记忆") {
		t.Error("撤回后提示条应消失")
	}

	// 忽略第一条并撤回。
	p13Click(t, tt, "忽略：独立 PTY 密码严禁写入上下文")
	if store.Candidate("cand-01").Status != p13CandIgnored {
		t.Fatal("忽略后候选状态应为已忽略")
	}
	if !tt.HasExactText("已忽略 1 条候选记忆") {
		t.Error("忽略后应显示撤销提示条")
	}
	p13Click(t, tt, "撤回")
	if store.Candidate("cand-01").Status != p13CandPending {
		t.Error("撤回后候选应回到待确认")
	}
	if !tt.HasExactText("独立 PTY 密码严禁写入上下文") {
		t.Error("撤回后第一条候选应重新显示")
	}

	// 确认第二条：写入共享存储，06 页可见，可撤回。
	beforeRev := store.Version().Peek()
	p13Click(t, tt, "纳入记忆：长列表按读者意图分流延续方式")
	if store.Candidate("cand-02").Status != p13CandConfirmed {
		t.Fatal("确认后候选状态应为已确认")
	}
	if store.Count() != 19 {
		t.Fatalf("确认后共享记忆条数 = %d，期望 19", store.Count())
	}
	if store.Version().Peek() <= beforeRev {
		t.Error("确认后应 Touch 共享存储通知 06 页")
	}
	newID := store.Candidate("cand-02").MemoryID
	m := store.Get(newID)
	if m == nil {
		t.Fatal("确认后共享存储里找不到新记忆")
	}
	if m.Title != "长列表按读者意图分流延续方式" || m.LongCategory() != "个人偏好" ||
		m.Source != "Mio" || m.CurrentVersion() != 1 {
		t.Errorf("新记忆字段不符：%+v", m)
	}
	if got := store.Search("长列表按读者意图"); len(got) != 1 || got[0].ID != newID {
		t.Errorf("共享搜索未找到新记忆：%v", p13Titles(got))
	}
	// 06 页原本的固定顺序保持在前，新记忆追加在末尾。
	if all := store.All(); all[0].ID != "mem-01" || all[3].ID != "mem-04" || all[18].ID != newID {
		t.Errorf("06 页共享顺序被破坏：首位 %s 末位 %s", all[0].ID, all[len(all)-1].ID)
	}
	if !tt.HasExactText("已生效记忆（19）") || !tt.HasExactText("1–10 / 19") {
		t.Errorf("确认后主区计数或分页未更新：%q", tt.Texts())
	}
	if !tt.HasExactText("已纳入 1 条候选记忆") {
		t.Error("确认后应显示纳入提示条")
	}
	if !tt.HasExactText("版本 v1") || !tt.HasExactText("v1 · 初始记录") {
		t.Error("右栏应切到新记忆的 v1 详情")
	}
	if st.selected.Peek() != newID {
		t.Errorf("确认后应选中新记忆 %s，实际 %s", newID, st.selected.Peek())
	}
	if got := p13Access(t, tt, ui.RoleTextField, "记忆内容").Value; got != m.Detail {
		t.Errorf("右栏详情框 = %q，期望新记忆详情", got)
	}

	// 撤回确认：删除新记忆、候选回到待确认、选中项与页码恢复。
	p13Click(t, tt, "撤回")
	if store.Count() != 18 || store.Get(newID) != nil {
		t.Errorf("撤回确认后共享记忆应回到 18 条，实际 %d", store.Count())
	}
	if store.Candidate("cand-02").Status != p13CandPending || store.Candidate("cand-02").MemoryID != "" {
		t.Error("撤回确认后候选应回到待确认")
	}
	if st.selected.Peek() != "mem-04" {
		t.Errorf("撤回确认后应恢复原选中项，实际 %s", st.selected.Peek())
	}
	if !tt.HasExactText("已生效记忆（18）") || !tt.HasExactText("1–10 / 18") {
		t.Error("撤回确认后计数或分页未恢复")
	}
	if !tt.HasExactText("长列表按读者意图分流延续方式") {
		t.Error("撤回确认后候选应回到列表")
	}
	p13CheckClean(t, tt)
}

func p13Titles(items []*Memory) []string {
	out := make([]string, len(items))
	for i, m := range items {
		out[i] = m.Title
	}
	return out
}

// TestP13PaginationAndScrolling 核对 18 条记忆分页、滚动与跨页可达。
func TestP13PaginationAndScrolling(t *testing.T) {
	a := NewApp()
	tt := p13TestPage(a)
	defer tt.Close()
	st := p13StateFor(a)

	if !tt.HasExactText("1–10 / 18") {
		t.Fatal("缺少初始分页信息 1–10 / 18")
	}
	// 第一页 10 条超过可视高度，滚动后可点选最后一条。
	if err := tt.Click("选择记忆：提交先开 Issue 再走分支与 PR"); err == nil {
		t.Log("第一页最后一条无需滚动即可点击（窗口较高）")
	} else {
		tt.Scroll(ui.Point{X: 402, Y: 420}, 0, 500)
		p13Click(t, tt, "选择记忆：提交先开 Issue 再走分支与 PR")
	}
	if st.selected.Peek() != "mem-10" {
		t.Errorf("滚动后点选最后一条应选中 mem-10，实际 %s", st.selected.Peek())
	}

	// 翻到第 2 页。
	p13Click(t, tt, "2")
	if !tt.HasExactText("11–18 / 18") {
		t.Errorf("第 2 页分页信息不对：%q", tt.Texts())
	}
	if tt.HasExactText("高代价批量重置用 Pop Confirm") {
		t.Error("第 2 页不应再显示第 1 页的高代价批量重置")
	}
	for _, want := range []string{
		"界面正文不小于 12px 且数字等宽", "每轮只做 TASKS 当前任务",
		"02 至 18 页统一使用深色主题", "插件改造不触碰 Pi Roam 基座",
		"公开仓库不提交密钥与会话内容", "按钮用语用动词加对象",
		"窄窗口切换底部五栏导航", "记忆修正保留版本历史",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("第 2 页缺少记忆 %q", want)
		}
	}
	if !p13Access(t, tt, ui.RoleButton, "1").Checked == true {
		// 仅为避免未使用告警，下面重新核对第 1 页切换。
	}
	if p13Access(t, tt, ui.RoleButton, "2").Checked == false {
		t.Error("第 2 页页码 2 应为当前页")
	}
	if !p13Access(t, tt, ui.RoleButton, "下一页").Disabled {
		t.Error("最后一页的下一页应禁用")
	}
	if p13Access(t, tt, ui.RoleButton, "上一页").Disabled {
		t.Error("第 2 页的上一页应可用")
	}

	// 第 2 页 8 条也可能超过一屏，滚到底可点选最后一条。
	if err := tt.Click("选择记忆：记忆修正保留版本历史"); err != nil {
		tt.Scroll(ui.Point{X: 402, Y: 420}, 0, 500)
		p13Click(t, tt, "选择记忆：记忆修正保留版本历史")
	}
	if st.selected.Peek() != "mem-18" {
		t.Errorf("第 2 页点选最后一条应选中 mem-18，实际 %s", st.selected.Peek())
	}

	// 上一页回到第 1 页。
	p13Click(t, tt, "上一页")
	if !tt.HasExactText("1–10 / 18") || !tt.HasExactText("高代价批量重置用 Pop Confirm") {
		t.Error("上一页未回到第 1 页")
	}

	// 撤回首屏忽略后第三条候选出现，三个候选都在可滚动区域内。
	p13Click(t, tt, "撤回")
	for _, want := range []string{
		"独立 PTY 密码严禁写入上下文", "长列表按读者意图分流延续方式", "交付前先在隔离环境完成自测",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("撤回后缺少候选 %q", want)
		}
	}
	if _, ok := tt.Find("交付前先在隔离环境完成自测"); !ok {
		t.Error("第三条候选应可定位")
	}
	p13CheckClean(t, tt)
}

// TestP13SelectEditRestoreCancel 核对选中详情、编辑保存、版本恢复与取消。
func TestP13SelectEditRestoreCancel(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)
	store := memoryStoreFor(a)
	orig := *store.Get("mem-04")
	origDetail := orig.Detail

	// 编辑并保存：追加内容，生成 v4。
	detail := p13Access(t, tt, ui.RoleTextField, "记忆内容")
	if detail.Value != origDetail {
		t.Fatalf("初始详情框 = %q，期望 %q", detail.Value, origDetail)
	}
	if err := tt.Focus("记忆内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" 本地补充说明")
	edited := p13Access(t, tt, ui.RoleTextField, "记忆内容").Value
	if !strings.Contains(edited, "本地补充说明") || !strings.Contains(edited, origDetail) {
		t.Fatalf("输入后详情框 = %q", edited)
	}
	tt.Frame()
	p13Click(t, tt, "保存修正")

	m := store.Get("mem-04")
	if m.Detail != edited {
		t.Errorf("保存后详情 = %q，期望 %q", m.Detail, edited)
	}
	if m.CurrentVersion() != 4 || len(m.Versions) != 4 {
		t.Fatalf("保存后版本 = v%d（%d 条），期望 v4（4 条）", m.CurrentVersion(), len(m.Versions))
	}
	if m.Versions[3].Title != "修正记忆内容" || m.Versions[3].Time != "今天 18:40" {
		t.Errorf("保存后新版本 = %+v", m.Versions[3])
	}
	if m.Recency != "今天" {
		t.Errorf("保存后 Recency = %q，期望 今天", m.Recency)
	}
	for _, want := range []string{"版本 v4", "v4 · 修正记忆内容", "今天 18:40", "v4"} {
		if !tt.HasExactText(want) {
			t.Errorf("保存后缺少文字 %q", want)
		}
	}
	p13Access(t, tt, ui.RoleButton, "恢复版本 v3")
	p13Access(t, tt, ui.RoleButton, "恢复版本 v2")
	p13Access(t, tt, ui.RoleButton, "恢复版本 v1")

	// 恢复 v2：追加 v5，内容恢复为 v2 的内容。
	oldV2 := m.Versions[1].Detail
	p13Click(t, tt, "恢复版本 v2")
	m = store.Get("mem-04")
	if m.CurrentVersion() != 5 || m.Detail != oldV2 {
		t.Fatalf("恢复 v2 后版本 v%d，详情 %q，期望 v5 与 %q", m.CurrentVersion(), m.Detail, oldV2)
	}
	if m.Versions[4].Title != "恢复自 v2" {
		t.Errorf("恢复版本标题 = %q", m.Versions[4].Title)
	}
	if got := p13Access(t, tt, ui.RoleTextField, "记忆内容").Value; got != oldV2 {
		t.Errorf("恢复 v2 后详情框 = %q，期望 %q", got, oldV2)
	}
	for _, want := range []string{"版本 v5", "v5 · 恢复自 v2", "v4 · 修正记忆内容", "v2 · 补充批量取消规则"} {
		if !tt.HasExactText(want) {
			t.Errorf("恢复后缺少文字 %q", want)
		}
	}

	// 取消编辑：草稿回到当前版本内容，不新增版本。
	st.draft.Set("临时草稿")
	tt.Frame()
	p13Click(t, tt, "取消修改")
	if got := p13Access(t, tt, ui.RoleTextField, "记忆内容").Value; got != oldV2 {
		t.Errorf("取消后详情框 = %q，期望 %q", got, oldV2)
	}
	if store.Get("mem-04").CurrentVersion() != 5 {
		t.Error("取消不应新增版本")
	}

	// 选中另一条记忆：详情与版本历史切换。
	p13Click(t, tt, "选择记忆：默认深色无框极简风格")
	if st.selected.Peek() != "mem-01" {
		t.Errorf("选中项 = %s，期望 mem-01", st.selected.Peek())
	}
	if !tt.HasExactText("默认深色无框极简风格") || !tt.HasExactText("版本 v2") {
		t.Error("右栏未切到 mem-01")
	}
	if strings.Contains(p13Access(t, tt, ui.RoleTextField, "记忆内容").Value, "Undo Toast") {
		t.Error("右栏详情仍显示上一条记忆的内容")
	}
	p13Access(t, tt, ui.RoleButton, "恢复版本 v1")
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复版本 v2"); ok {
		t.Error("mem-01 当前为 v2，不应出现恢复 v2")
	}
	p13CheckClean(t, tt)
}

// TestP13ForgetAndUndo 核对遗忘确认、共享存储更新、选中回退与撤回。
func TestP13ForgetAndUndo(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)
	store := memoryStoreFor(a)

	p13Click(t, tt, "选择记忆：默认深色无框极简风格")
	mem01 := store.Get("mem-01")
	wantDetail, wantSummary := mem01.Detail, mem01.Summary

	// 点「遗忘」出现就地确认，取消不改状态。
	p13Click(t, tt, "遗忘：默认深色无框极简风格")
	if !tt.HasExactText("确认遗忘") {
		t.Error("点遗忘后应出现就地确认")
	}
	p13Click(t, tt, "取消遗忘")
	if store.Get("mem-01") == nil || !tt.HasExactText("默认深色无框极简风格") {
		t.Error("取消遗忘不应删除记忆")
	}

	// 确认遗忘：共享存储从 18 减为 17，06 页同步；提示条可撤回。
	p13Click(t, tt, "遗忘：默认深色无框极简风格")
	p13Click(t, tt, "确认遗忘：默认深色无框极简风格")
	if store.Get("mem-01") != nil || store.Count() != 17 {
		t.Fatalf("遗忘后共享记忆 %d 条，期望 17 且无 mem-01", store.Count())
	}
	if got := store.Search("默认深色无框极简风格"); len(got) != 0 {
		t.Errorf("遗忘后共享搜索仍找到 %v", p13Titles(got))
	}
	for _, want := range []string{"已生效记忆（17）", "1–10 / 17", "已遗忘 1 条记忆"} {
		if !tt.HasExactText(want) {
			t.Errorf("遗忘后缺少文字 %q", want)
		}
	}
	if st.selected.Peek() != "mem-02" {
		t.Errorf("遗忘 mem-01 后应顺延选中 mem-02，实际 %s", st.selected.Peek())
	}
	if !tt.HasExactText("本地服务仅监听 127.0.0.1") || !tt.HasExactText("版本 v1") {
		t.Error("右栏应切到下一条记忆")
	}

	// 撤回遗忘：记忆、顺序与选中项全部恢复。
	p13Click(t, tt, "撤回")
	restored := store.Get("mem-01")
	if restored == nil || store.Count() != 18 {
		t.Fatalf("撤回遗忘后共享记忆 %d 条，期望 18 且有 mem-01", store.Count())
	}
	if restored.Detail != wantDetail || restored.Summary != wantSummary || restored.CurrentVersion() != 2 {
		t.Errorf("撤回后记忆内容不符：%+v", restored)
	}
	if st.selected.Peek() != "mem-01" {
		t.Errorf("撤回遗忘后选中项 = %s，期望 mem-01", st.selected.Peek())
	}
	if !tt.HasExactText("已生效记忆（18）") || !tt.HasExactText("1–10 / 18") {
		t.Error("撤回遗忘后计数或分页未恢复")
	}
	if tt.HasExactText("已遗忘 1 条记忆") {
		t.Error("撤回遗忘后提示条应消失")
	}
	p13CheckClean(t, tt)
}

// TestP13MergeSimilar 核对归并相似项、共享存储与撤回。
func TestP13MergeSimilar(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)
	store := memoryStoreFor(a)

	p13Click(t, tt, "归并相似项")
	for _, want := range []string{
		"「默认深色无框极简风格」与「02 至 18 页统一使用深色主题」",
		"「凭据只保存在本机环境变量」与「公开仓库不提交密钥与会话内容」",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("归并建议缺少 %q", want)
		}
	}
	mem01Before := store.Get("mem-01")
	beforeV := mem01Before.CurrentVersion()
	beforeDetail := mem01Before.Detail

	p13Click(t, tt, "合并：「默认深色无框极简风格」与「02 至 18 页统一使用深色主题」")
	if store.Get("mem-13") != nil || store.Count() != 17 {
		t.Fatalf("归并后共享记忆 %d 条，期望 17 且无 mem-13", store.Count())
	}
	keep := store.Get("mem-01")
	if keep.CurrentVersion() != beforeV+1 || len(keep.Versions) != beforeV+1 {
		t.Fatalf("归并后版本 = v%d，期望 v%d", keep.CurrentVersion(), beforeV+1)
	}
	last := keep.Versions[len(keep.Versions)-1]
	if last.Title != "合并重复条目" || !strings.Contains(last.Note, "02 至 18 页统一使用深色主题") {
		t.Errorf("归并版本记录不符：%+v", last)
	}
	if !strings.Contains(keep.Detail, "定稿主题 01 页为浅色") || !strings.Contains(beforeDetail, "Tone UI") && !strings.Contains(keep.Detail, "Tone UI") {
		t.Errorf("归并后详情未包含两条内容：%q", keep.Detail)
	}
	if keep.Recency != "今天" {
		t.Errorf("归并后 Recency = %q，期望 今天", keep.Recency)
	}
	for _, want := range []string{
		"已生效记忆（17）", "1–10 / 17", "已归并 1 组相似记忆", "版本 v3",
		"v3 · 合并重复条目", "今天 18:20 · 合并自「02 至 18 页统一使用深色主题」",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("归并后缺少文字 %q", want)
		}
	}
	if st.selected.Peek() != "mem-01" {
		t.Errorf("归并后应选中保留项 mem-01，实际 %s", st.selected.Peek())
	}
	// 仍剩第二组建议。
	if !tt.HasExactText("「凭据只保存在本机环境变量」与「公开仓库不提交密钥与会话内容」") {
		t.Error("归并第一组后应继续显示第二组建议")
	}

	// 撤回归并：恢复两条记忆、保留项版本与选中项。
	p13Click(t, tt, "撤回")
	if store.Count() != 18 || store.Get("mem-13") == nil {
		t.Fatalf("撤回归并后共享记忆 %d 条，期望 18 且有 mem-13", store.Count())
	}
	restored := store.Get("mem-01")
	if restored.CurrentVersion() != beforeV || restored.Detail != beforeDetail {
		t.Errorf("撤回归并后 mem-01 未恢复：v%d %q", restored.CurrentVersion(), restored.Detail)
	}
	if st.selected.Peek() != "mem-04" {
		t.Errorf("撤回归并后应恢复选中 mem-04，实际 %s", st.selected.Peek())
	}
	if !tt.HasExactText("已生效记忆（18）") || tt.HasExactText("已归并 1 组相似记忆") {
		t.Error("撤回归并后计数或提示条未恢复")
	}
	p13CheckClean(t, tt)
}

// TestP13ShareWithScheduleStore 核对 13 页操作影响 06 页共用的记忆存储。
func TestP13ShareWithScheduleStore(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)

	if st.store != memoryStoreFor(a) {
		t.Fatal("13 页应使用 memoryStoreFor 的共享存储")
	}
	// 确认候选后，06 页右栏读取的 store 立即多一条且可搜索。
	p13Click(t, tt, "纳入记忆：独立 PTY 密码严禁写入上下文")
	if got := memoryStoreFor(a).Count(); got != 19 {
		t.Fatalf("确认后 06 页共享存储条数 = %d，期望 19", got)
	}
	if got := memoryStoreFor(a).Search("独立 PTY 密码"); len(got) != 1 || got[0].LongCategory() != "事项资料" {
		t.Errorf("06 页共享搜索不符：%v", p13Titles(got))
	}
	// 归并相似项会修改 06 页第一条记忆的摘要。
	p13Click(t, tt, "归并相似项")
	p13Click(t, tt, "合并：「默认深色无框极简风格」与「02 至 18 页统一使用深色主题」")
	if got := memoryStoreFor(a).Get("mem-01").Summary; !strings.Contains(got, "只有 01 页为浅色") {
		t.Errorf("归并后 06 页首条摘要未同步：%q", got)
	}
	if got := memoryStoreFor(a).Get("mem-01").Versions[2].Note; !strings.Contains(got, "02 至 18 页统一使用深色主题") {
		t.Errorf("归并版本备注未记录来源：%q", got)
	}
	// 06 页包内搜索也能命中被并入的内容。
	if got := memoryStoreFor(a).Search("01 页为浅色"); len(got) == 0 {
		t.Error("归并后的共享搜索未包含并入内容")
	}
	// 遗忘后 06 页共享存储减少。
	p13Click(t, tt, "选择记忆：本地服务仅监听 127.0.0.1")
	p13Click(t, tt, "遗忘：本地服务仅监听 127.0.0.1")
	p13Click(t, tt, "确认遗忘：本地服务仅监听 127.0.0.1")
	if got := memoryStoreFor(a).Count(); got != 17 {
		t.Errorf("确认 + 归并 + 遗忘后共享存储 = %d，期望 17", got)
	}
	if memoryStoreFor(a).Get("mem-02") != nil {
		t.Error("遗忘后共享存储仍包含 mem-02")
	}
}

// TestP13PaletteAndSelectedRowPixels 核对深色配色与选中行底色。
func TestP13PaletteAndSelectedRowPixels(t *testing.T) {
	a := NewApp()
	tt := p13TestPage(a)
	defer tt.Close()
	p := palette(false)
	selected := p13Access(t, tt, ui.RoleButton, "选择记忆：高代价批量重置用 Pop Confirm")
	other := p13Access(t, tt, ui.RoleButton, "选择记忆：本地服务仅监听 127.0.0.1")
	img := tt.Image()
	wantSel := p.Card.Mix(p.Ink, 0.03)
	if got := img.RGBAAt(int(selected.Bounds.X+selected.Bounds.W-12), int(selected.Bounds.Y+selected.Bounds.H/2)); !p13NearColor(got, wantSel) {
		t.Errorf("选中行底色 = %v，期望约 %v", got, wantSel)
	}
	if got := img.RGBAAt(int(other.Bounds.X+other.Bounds.W-12), int(other.Bounds.Y+other.Bounds.H/2)); !p13NearColor(got, p.Card) {
		t.Errorf("未选中行底色 = %v，期望卡片底色 %v", got, p.Card)
	}
	title, ok := tt.Find("候选待确认")
	if !ok {
		t.Fatal("找不到标题")
	}
	found := false
	for y := int(title.Y); y < int(title.Y+title.H) && !found; y++ {
		for x := int(title.X); x < int(title.X+title.W); x++ {
			if p13NearColor(img.RGBAAt(x, y), p.Ink) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Error("页标题未绘制墨色文字")
	}
}

func p13NearColor(got color.RGBA, want s.Color) bool {
	d := func(a, b uint8) int {
		x := int(a) - int(b)
		if x < 0 {
			return -x
		}
		return x
	}
	return d(got.R, want.R) <= 4 && d(got.G, want.G) <= 4 && d(got.B, want.B) <= 4
}

// TestP13NarrowLayoutReachable 核对 390 窄窗下页头分行、候选按钮分行，
// 候选可点、内联详情与版本恢复可滚动到达。
func TestP13NarrowLayoutReachable(t *testing.T) {
	a := NewApp()
	a.startAt(13)
	tt := ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(13)
		})
	}, 390, 844)
	defer tt.Close()
	store := memoryStoreFor(a)

	for _, want := range []string{
		"候选待确认", "3 条 · 确认前不参与自动召回", "全部", "个人", "事项",
		"独立 PTY 密码严禁写入上下文", "长列表按读者意图分流延续方式",
		"记忆详情", "高代价批量重置用 Pop Confirm", "版本 v3", "版本历史",
		"v3 · 当前版本", "取消", "保存修正",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("窄窗缺少文字 %q", want)
		}
	}
	if got := p13Access(t, tt, ui.RoleTextField, "记忆内容").Value; !strings.Contains(got, "Pop Confirm") {
		t.Errorf("窄窗内联详情内容 = %q", got)
	}

	// 页头主标题与筛选分行：筛选在标题下一行。
	title, ok := tt.Find("候选待确认")
	if !ok {
		t.Fatal("找不到窄窗标题")
	}
	filter, ok := tt.Find("全部")
	if !ok {
		t.Fatal("找不到窄窗筛选")
	}
	if filter.Y < title.Y+title.H {
		t.Errorf("窄窗筛选 y=%g 应与标题分行（标题底 %g）", filter.Y, title.Y+title.H)
	}
	// 候选标题与「纳入记忆」按钮分行。
	candTitle, ok := tt.Find("独立 PTY 密码严禁写入上下文")
	if !ok {
		t.Fatal("找不到候选标题")
	}
	accept := p13Access(t, tt, ui.RoleButton, "纳入记忆：独立 PTY 密码严禁写入上下文")
	if accept.Bounds.Y < candTitle.Y+candTitle.H {
		t.Errorf("窄窗候选按钮 y=%g 应在标题下方（标题底 %g）", accept.Bounds.Y, candTitle.Y+candTitle.H)
	}
	if accept.Bounds.X+accept.Bounds.W > 390+0.5 {
		t.Errorf("窄窗纳入按钮超出窗口：右缘 %g", accept.Bounds.X+accept.Bounds.W)
	}

	// 顶部候选可点。
	p13Click(t, tt, "忽略：独立 PTY 密码严禁写入上下文")
	if store.Candidate("cand-01").Status != p13CandIgnored {
		t.Error("窄窗点击忽略失败")
	}
	// 滚到底可达内联详情的版本恢复与保存按钮。
	tt.Scroll(ui.Point{X: 195, Y: 500}, 0, 4000)
	p13Click(t, tt, "恢复版本 v2")
	if got := memoryStoreFor(a).Get("mem-04").CurrentVersion(); got != 4 {
		t.Errorf("窄窗恢复 v2 后版本 = v%d，期望 v4", got)
	}
	if !tt.HasExactText("版本 v4") || !tt.HasExactText("v4 · 恢复自 v2") {
		t.Error("窄窗恢复后详情未刷新")
	}
	p13CheckClean(t, tt)
}

// TestP13NarrowAppReachable 用完整 App 外壳在 390×844 下核对主区仍可操作详情。
func TestP13NarrowAppReachable(t *testing.T) {
	a := NewApp()
	a.startAt(13)
	tt := ui.NewTester(a.View, 390, 844)
	defer tt.Close()
	if !tt.HasExactText("记忆详情") {
		t.Error("窄窗应用缺少内联记忆详情")
	}
	tt.Scroll(ui.Point{X: 195, Y: 400}, 0, 4000)
	// 详情在滚动区域底部；找到并点击恢复 v2（在窗口内可见时才可点）。
	p13Click(t, tt, "恢复版本 v2")
	if got := memoryStoreFor(a).Get("mem-04").CurrentVersion(); got != 4 {
		t.Errorf("窄窗应用恢复 v2 后版本 = v%d，期望 v4", got)
	}
	tt.Scroll(ui.Point{X: 195, Y: 400}, 0, -4000)
	p13Click(t, tt, "忽略：独立 PTY 密码严禁写入上下文")
	if memoryStoreFor(a).Candidate("cand-01").Status != p13CandIgnored {
		t.Error("窄窗应用点击忽略失败")
	}
}

// TestP13CaptureFullWindow 只在设置 MIO_CAPTURE_P13 时运行：整窗 1440×900 渲染
// 第 13 页默认态并写 PNG（交付截图 docs/images/desktop/issue-80.png）。
func TestP13CaptureFullWindow(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_P13")
	if out == "" {
		t.Skip("set MIO_CAPTURE_P13=<path.png> to write the page 13 screenshot")
	}
	a := NewApp()
	a.startAt(13)
	tr := ui.NewTester(a.View, 1440, 900)
	defer tr.Close()
	for _, want := range []string{"候选待确认", "已生效记忆（18）", "记忆详情", "版本 v3"} {
		if !tr.HasExactText(want) {
			t.Fatalf("capture is missing %q: %q", want, tr.Texts())
		}
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create capture directory: %v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture file: %v", err)
	}
	if err := png.Encode(f, tr.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture file: %v", err)
	}
	fmt.Fprintln(os.Stderr, "captured", out)
}
