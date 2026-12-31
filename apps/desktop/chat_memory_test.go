package main

// #136 记忆确认、引用、来源与持久化回归。
//
// 覆盖站长本人消息生成候选、明确确认前不参与引用、项目范围隔离、手动新增/
// 检索/筛选/撤回、窄窗弹层可滚动与保存可见、工作台存储重启恢复与空集合、
// 删除后编号不复用和坏范围保护。

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func memClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q 失败：%v\n当前文字：%q", label, err, tt.Texts())
	}
}

func memAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("找不到角色 %v、名称 %q；当前文字 %q", role, name, tt.Texts())
	}
	return info
}

// TestChatMemoryOwnerMessageCandidateAndSourceJump 走站长本人消息生成候选、
// 未确认不引用、聊天确认后引用、来源跳回原消息和记忆中心的完整路径。
func TestChatMemoryOwnerMessageCandidateAndSourceJump(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	d := a.Demo()

	// 用真实输入器发送站长原句。
	if !tt.Focused("消息") {
		if err := tt.Focus("消息"); err != nil {
			t.Fatal(err)
		}
	}
	tt.Type("资料代号为蓝杉三角")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	sess := d.Session(SessionMioMain)
	if len(sess.Messages) < 2 {
		t.Fatal("发送后缺少站长消息和模拟回复")
	}
	userMsg := sess.Messages[len(sess.Messages)-2]
	if userMsg.Origin != OriginUser || composerMessageText(userMsg) != "资料代号为蓝杉三角" {
		t.Fatalf("站长消息 = %+v", userMsg)
	}

	// 站长本人消息下方有明确的「记入记忆」入口，打开候选弹层。
	memClick(t, tt, "记入记忆："+userMsg.ID)
	dialog := memAccess(t, tt, ui.RoleDialog, "生成记忆候选")
	if dialog.Bounds.W > 1440 || dialog.Bounds.H > 900 {
		t.Errorf("生成候选弹层超出窗口：%+v", dialog.Bounds)
	}
	if got := memAccess(t, tt, ui.RoleTextField, "候选标题").Value; got != "资料代号为蓝杉三角" {
		t.Errorf("候选标题预填 = %q", got)
	}
	if got := memAccess(t, tt, ui.RoleTextField, "候选内容").Value; got != "资料代号为蓝杉三角" {
		t.Errorf("候选内容预填 = %q", got)
	}
	// 默认中性事项，主聊未指向项目时项目为空且保存不可用。
	if !memAccess(t, tt, ui.RoleButton, "事项").Checked {
		t.Error("默认范围应为事项，不自动推断个人偏好")
	}
	if !memAccess(t, tt, ui.RoleButton, "生成候选").Disabled {
		t.Error("所属项目为空时生成候选应禁用")
	}
	// 先确认所属项目菜单可选，再改选个人范围用于 Mio 主聊召回。
	memClick(t, tt, "所属项目：未指定项目")
	memClick(t, tt, "RoamBlocks 工程 Bot")
	if got := memAccess(t, tt, ui.RoleButton, "生成候选").Disabled; got {
		t.Error("选择项目后生成候选应可用")
	}
	memClick(t, tt, "个人")
	if got := memAccess(t, tt, ui.RoleButton, "生成候选").Disabled; got {
		t.Error("改选个人范围后生成候选应可用")
	}
	memClick(t, tt, "生成候选")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "生成记忆候选"); ok {
		t.Error("保存后弹层应关闭")
	}
	store := memoryStoreFor(a)
	cands := store.Candidates()
	var cand *MemoryCandidate
	for _, c := range cands {
		if c.SourceMessageID == userMsg.ID {
			cand = c
		}
	}
	if cand == nil || cand.Status != p13CandPending {
		t.Fatalf("未生成待确认候选：%+v", cands)
	}
	if cand.SourceSessionID != SessionMioMain || cand.Detail != "资料代号为蓝杉三角" ||
		cand.ProjectID != "" || cand.Scope != MemoryScopePersonal {
		t.Errorf("候选原消息来源或范围不符：%+v", cand)
	}
	if !strings.Contains(cand.Source, "站长") {
		t.Errorf("站长消息来源应标注站长：%q", cand.Source)
	}
	if !tt.HasText("已生成记忆候选：资料代号为蓝杉三角") {
		t.Errorf("聊天区缺少候选提示：%q", tt.Texts())
	}

	// 未确认候选不参与模拟回复引用。
	tt.Focus("消息")
	tt.Type("资料代号为蓝杉三角是什么")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	reply1 := sess.Messages[len(sess.Messages)-1]
	if len(reply1.Citations) != 0 {
		t.Fatalf("未确认候选不应被引用：%+v", reply1.Citations)
	}
	if strings.Contains(composerMessageText(reply1), "蓝杉三角") {
		t.Errorf("未确认候选内容不应出现在回复正文：%q", composerMessageText(reply1))
	}

	// 从聊天提示条明确确认，候选进入已确认记忆。
	memClick(t, tt, "确认纳入：已生成记忆候选：资料代号为蓝杉三角")
	if cand.Status != p13CandConfirmed || cand.MemoryID == "" {
		t.Fatalf("确认后候选状态 = %+v", cand)
	}
	confirmed := store.Get(cand.MemoryID)
	if confirmed == nil || confirmed.Scope != MemoryScopePersonal || confirmed.ProjectID != "" {
		t.Fatalf("确认后的记忆 = %+v", confirmed)
	}
	if confirmed.SourceMessageID != userMsg.ID || confirmed.SourceSessionID != SessionMioMain {
		t.Errorf("确认后未保留原消息来源：%+v", confirmed)
	}
	if !tt.HasText("已纳入记忆：资料代号为蓝杉三角") {
		t.Errorf("确认后提示条未更新：%q", tt.Texts())
	}

	// 再次提问时已确认记忆进入模拟回复引用并展示版本与来源。
	tt.Focus("消息")
	tt.Type("资料代号为蓝杉三角是什么")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	reply2 := sess.Messages[len(sess.Messages)-1]
	if len(reply2.Citations) != 1 || reply2.Citations[0].MemoryID != confirmed.ID {
		t.Fatalf("已确认记忆未被引用：%+v", reply2.Citations)
	}
	text2 := composerMessageText(reply2)
	if !strings.Contains(text2, "《资料代号为蓝杉三角》v1") || !strings.Contains(text2, "未确认的候选记忆不参与引用") {
		t.Errorf("模拟回复正文 = %q", text2)
	}
	for _, want := range []string{"引用记忆", "资料代号为蓝杉三角 · v1", "来源：站长 · Mio 主对话", "查看引用：资料代号为蓝杉三角 v1"} {
		if !tt.HasText(want) && !tt.HasExactText(want) {
			t.Errorf("回复下方缺少引用或来源文字 %q：%q", want, tt.Texts())
		}
	}

	// 点击引用进入 13 页对应记忆，来源按钮再跳回站长原消息并显示来源标记。
	if info, ok := tt.AccessNamed("对话消息"); ok {
		tt.Scroll(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0, 2400)
		tt.Frame()
	}
	memClick(t, tt, "查看引用：资料代号为蓝杉三角 v1")
	if a.Page() != 13 {
		t.Fatalf("点击引用后页面 = %d，期望 13", a.Page())
	}
	if p13StateFor(a).selected.Peek() != confirmed.ID {
		t.Errorf("13 页选中 = %q，期望 %q", p13StateFor(a).selected.Peek(), confirmed.ID)
	}
	if !tt.HasText("记忆详情") || !tt.HasText("资料代号为蓝杉三角") {
		t.Errorf("13 页未展示引用记忆：%q", tt.Texts())
	}
	memClick(t, tt, "查看记忆来源：资料代号为蓝杉三角")
	if a.Page() != 1 || d.SessionID != SessionMioMain {
		t.Fatalf("来源跳转后 page=%d session=%q", a.Page(), d.SessionID)
	}
	if got := memoryFocusSignal(a).Peek(); got != userMsg.ID {
		t.Errorf("来源消息高亮 = %q，期望 %q", got, userMsg.ID)
	}
	if !tt.HasExactText("记忆来源") {
		t.Errorf("来源跳转后未显示记忆来源标记：%q", tt.Texts())
	}
}

// TestMemoryCitationsOnlyConfirmedAndDeletedInvalid 核对引用只来自已确认记忆，
// 删除后旧引用明确失效且不展示可点击入口。
func TestMemoryCitationsOnlyConfirmedAndDeletedInvalid(t *testing.T) {
	a := NewApp()
	a.startAt(13)
	tt := p13TestBoth(a)
	defer tt.Close()
	store := memoryStoreFor(a)

	// 删除一条已确认记忆后，旧引用不可解析也不可打开。
	p13ConfirmCandidate(p13StateFor(a), "cand-01")
	cand := store.Candidate("cand-01")
	if cand == nil || cand.Status != p13CandConfirmed {
		t.Fatalf("cand-01 未确认：%+v", cand)
	}
	ref, ok := store.Cite(cand.MemoryID, 1)
	if !ok || ref.MemoryID != cand.MemoryID {
		t.Fatalf("已确认记忆引用失败：%+v %v", ref, ok)
	}
	p13ForgetMemory(p13StateFor(a), cand.MemoryID)
	if _, ok := store.Cite(cand.MemoryID, 1); ok {
		t.Error("删除后 Cite 应返回 false")
	}
	if OpenMemoryCitation(a, ref) {
		t.Error("删除后 OpenMemoryCitation 应返回 false")
	}

	// 在 Mio 主聊的本地回复中放入被删除记忆的旧引用快照，渲染应明确标出失效。
	d := a.Demo()
	msg := d.AppendMockReply(SessionMioMain, "这是一条引用旧记忆的本地回复")
	msg.Citations = []MemoryCitation{ref}
	d.Touch()
	a.startAt(1)
	tr := ui.NewTester(a.View, 1440, 900)
	defer tr.Close()
	if !tr.HasText("来源记忆已删除") {
		t.Errorf("已删除来源未明确提示：%q", tr.Texts())
	}
	if _, ok := tr.AccessByRole(ui.RoleButton, "查看引用："+ref.Title+" v1"); ok {
		t.Error("已删除来源不应保留可点击引用按钮")
	}
}

// TestMemoryScopeProjectIsolation 核对个人、项目、事项范围与项目隔离。
func TestMemoryScopeProjectIsolation(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	store := memoryStoreFor(a)

	// 新建第二个项目及其主会话。
	contact, err := d.CreateProject(DefaultProjectConfig("蓝杉项目", "owner/lanshan"))
	if err != nil {
		t.Fatalf("创建项目失败：%v", err)
	}
	projectB := contact.ID
	var sessionB string
	for _, s := range d.Sessions {
		if s != nil && s.ContactID == projectB && s.Role == RoleMain {
			sessionB = s.ID
		}
	}
	if sessionB == "" {
		t.Fatalf("新项目缺少主会话：%+v", d.SessionsOfProject(projectB))
	}

	if got := MemoryProjectForSession(d, SessionMioMain); got != "" {
		t.Errorf("Mio 主聊应无默认项目，实际 %q", got)
	}
	if got := MemoryProjectForSession(d, SessionBotMain); got != ContactBotID {
		t.Errorf("工程 Bot 会话项目 = %q，期望 %q", got, ContactBotID)
	}
	if got := MemoryProjectForSession(d, sessionB); got != projectB {
		t.Errorf("新项目会话项目 = %q，期望 %q", got, projectB)
	}
	if got := MemoryProjectForSession(d, "missing"); got != "" {
		t.Errorf("未知会话项目 = %q，期望空串", got)
	}

	// 个人记忆在任意会话可召回。
	if got := store.Recall("默认深色无框极简风格", "", 3); len(got) == 0 || got[0].MemoryID != "mem-01" {
		t.Errorf("Mio 主聊的个人召回 = %+v", got)
	}
	if got := store.Recall("默认深色无框极简风格", projectB, 3); len(got) == 0 || got[0].MemoryID != "mem-01" {
		t.Errorf("新项目的个人召回 = %+v", got)
	}
	// 带项目的记忆只在所属项目召回，主聊和新项目都不行。
	if got := store.Recall("本地服务仅监听", "", 3); len(got) != 0 {
		t.Errorf("主聊不应召回项目记忆：%+v", got)
	}
	if got := store.Recall("本地服务仅监听", ContactBotID, 3); len(got) == 0 || got[0].MemoryID != "mem-02" {
		t.Errorf("所属项目应召回项目记忆：%+v", got)
	}
	if got := store.Recall("本地服务仅监听", projectB, 3); len(got) != 0 {
		t.Errorf("新项目不应召回其他项目记忆：%+v", got)
	}

	// 新项目专属候选未确认不召回，确认后只在项目 B 召回。
	store.AddCandidate(MemoryCandidate{
		Title: "蓝杉项目只读仓库规则", Summary: "蓝杉项目只读仓库规则", Detail: "蓝杉项目只读仓库规则",
		Category: MemoryCategoryConstraint, Scope: MemoryScopeProject, ProjectID: projectB,
		Source: "测试", Time: "刚刚",
	})
	if got := store.Recall("蓝杉项目只读仓库规则", projectB, 3); len(got) != 0 {
		t.Errorf("未确认候选不应被召回：%+v", got)
	}
	cand := store.Candidate("cand-04")
	p13ConfirmCandidate(p13StateFor(a), cand.ID)
	if got := store.Recall("蓝杉项目只读仓库规则", projectB, 3); len(got) == 0 || got[0].Title != "蓝杉项目只读仓库规则" {
		t.Errorf("项目 B 确认后应可召回：%+v", got)
	}
	if got := store.Recall("蓝杉项目只读仓库规则", ContactBotID, 3); len(got) != 0 {
		t.Errorf("项目 A 不应召回项目 B 记忆：%+v", got)
	}

	// 非个人记忆缺项目、非法范围和未知会话都不扩大可见范围。
	unscoped := &Memory{ID: "mem-99", Title: "缺项目规则", Summary: "缺项目规则", Detail: "缺项目规则", Scope: MemoryScopeProject, ProjectID: ""}
	if MemoryVisibleInProject(unscoped, "") || MemoryVisibleInProject(unscoped, ContactBotID) || MemoryVisibleInProject(unscoped, projectB) {
		t.Error("缺少项目编号的项目记忆不应可见")
	}
	badScope := &Memory{ID: "mem-98", Title: "非法范围", Summary: "非法范围", Detail: "非法范围", Scope: "unknown", ProjectID: ""}
	if MemoryVisibleInProject(badScope, "") || MemoryVisibleInProject(badScope, ContactBotID) {
		t.Error("非法范围不应扩大可见范围")
	}
	if MemoryVisibleInProject(badScope, "unknown") {
		t.Error("非法范围不应按同名项目匹配")
	}
}

// TestMemoryCenterAddSearchFilterAndUndo 核对 13 页新增、检索、范围筛选和撤回。
func TestMemoryCenterAddSearchFilterAndUndo(t *testing.T) {
	a := NewApp()
	tt := p13TestBoth(a)
	defer tt.Close()
	st := p13StateFor(a)
	store := memoryStoreFor(a)

	// 检索已确认记忆与候选。
	if err := tt.Focus("搜索记忆"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Tone")
	if !tt.HasExactText("已生效记忆（1）") || !tt.HasText("默认深色无框极简风格") {
		t.Errorf("检索 Tone 后列表不对：%q", tt.Texts())
	}
	if tt.HasText("本地服务仅监听 127.0.0.1") {
		t.Error("检索 Tone 不应显示本地服务记忆")
	}
	st.query.Set("没有这个记忆")
	tt.Frame()
	if !tt.HasExactText("没有匹配的记忆") || !tt.HasExactText("0 / 0") {
		t.Errorf("无匹配检索显示不对：%q", tt.Texts())
	}
	st.query.Set("")
	tt.Frame()

	// 按个人、项目、事项筛选同时作用于候选和已生效记忆。
	p13Click(t, tt, "项目")
	if _, ok := tt.AccessByRole(ui.RoleButton, "纳入记忆：长列表按读者意图分流延续方式"); ok {
		t.Error("项目筛选不应显示个人候选")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：高代价批量重置用 Pop Confirm"); ok {
		t.Error("项目筛选不应显示个人记忆行")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：不展示虚构占位 Bot"); !ok {
		t.Error("项目筛选应显示项目范围记忆")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：本地服务仅监听 127.0.0.1"); ok {
		t.Error("项目筛选不应显示事项范围记忆")
	}
	p13Click(t, tt, "个人")
	if _, ok := tt.AccessByRole(ui.RoleButton, "纳入记忆：长列表按读者意图分流延续方式"); !ok {
		t.Error("个人筛选应显示个人候选")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：高代价批量重置用 Pop Confirm"); !ok {
		t.Error("个人筛选应显示个人记忆行")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：本地服务仅监听 127.0.0.1"); ok {
		t.Error("个人筛选不应显示项目或事项记忆")
	}
	p13Click(t, tt, "事项")
	if _, ok := tt.AccessByRole(ui.RoleButton, "纳入记忆：独立 PTY 密码严禁写入上下文"); !ok {
		t.Error("事项筛选应显示事项候选")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择记忆：不展示虚构占位 Bot"); ok {
		t.Error("事项筛选不应显示项目范围记忆")
	}
	p13Click(t, tt, "全部")

	// 新增一条事项记忆：弹层填写、保存、共享存储增加，可撤回。
	p13Click(t, tt, "新增记忆")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新增记忆"); !ok {
		t.Fatal("新增记忆弹层未打开")
	}
	if !memAccess(t, tt, ui.RoleButton, "保存记忆").Disabled {
		t.Error("标题和内容为空时保存应禁用")
	}
	if err := tt.Focus("记忆标题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("发布前先跑门禁")
	if err := tt.Focus("记忆内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type("提交前运行 guard 和全量测试。")
	if memAccess(t, tt, ui.RoleButton, "保存记忆").Disabled {
		t.Error("填写标题、内容和默认项目后保存应可用")
	}
	memClick(t, tt, "保存记忆")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新增记忆"); ok {
		t.Error("保存后弹层应关闭")
	}
	if store.Count() != 19 {
		t.Fatalf("新增后条数 = %d，期望 19", store.Count())
	}
	added := store.Get(st.selected.Peek())
	if added == nil || added.Title != "发布前先跑门禁" || added.Scope != MemoryScopeMatter ||
		added.ProjectID != ContactBotID || added.Source != "站长手动新增" || added.CurrentVersion() != 1 {
		t.Fatalf("新增记忆字段不符：%+v", added)
	}
	if !tt.HasExactText("已新增 1 条记忆") || !tt.HasText("信息") && !tt.HasText("发布前先跑门禁") {
		t.Errorf("新增后缺少提示或列表：%q", tt.Texts())
	}
	p13Click(t, tt, "撤回")
	if store.Count() != 18 || store.Get(added.ID) != nil {
		t.Errorf("撤回新增后条数 = %d", store.Count())
	}
}

// TestMemoryNarrowDialogsFitWindow 在 390×480 窄窗核对两个弹层不超宽、表单可
// 滚动且保存按钮在窗口内可点。
func TestMemoryNarrowDialogsFitWindow(t *testing.T) {
	// 13 页新增记忆弹层。
	a := NewApp()
	a.startAt(13)
	tt := ui.NewTester(a.View, 390, 480)
	defer tt.Close()
	memClick(t, tt, "新增记忆")
	dialog := memAccess(t, tt, ui.RoleDialog, "新增记忆")
	if dialog.Bounds.X < 0 || dialog.Bounds.W > 390 {
		t.Errorf("窄窗新增记忆弹层超出宽度：%+v", dialog.Bounds)
	}
	save := memAccess(t, tt, ui.RoleButton, "保存记忆")
	if save.Bounds.Y+save.Bounds.H > 480 || save.Bounds.X+save.Bounds.W > 390 {
		t.Errorf("窄窗保存按钮被裁切：%+v", save.Bounds)
	}
	if _, ok := tt.AccessNamed("新增记忆表单"); !ok {
		t.Error("新增记忆表单缺少可滚动区域")
	}
	if err := tt.Focus("记忆标题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗记忆")
	if err := tt.Focus("记忆内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗下也可以保存的模拟记忆内容。")
	memClick(t, tt, "保存记忆")
	if got := memoryStoreFor(a).Count(); got != 19 {
		t.Errorf("窄窗保存后记忆条数 = %d，期望 19", got)
	}
	tt.Close()

	// 01 页生成候选弹层。
	b := NewApp()
	b.startAt(1)
	tb := ui.NewTester(p01PageView(b), 390, 480)
	defer tb.Close()
	memClick(t, tb, "记入记忆：m01-1")
	cd := memAccess(t, tb, ui.RoleDialog, "生成记忆候选")
	if cd.Bounds.X < 0 || cd.Bounds.W > 390 {
		t.Errorf("窄窗生成候选弹层超出宽度：%+v", cd.Bounds)
	}
	ca := memAccess(t, tb, ui.RoleButton, "生成候选")
	if ca.Bounds.Y+ca.Bounds.H > 480 || ca.Bounds.X+ca.Bounds.W > 390 {
		t.Errorf("窄窗生成候选按钮被裁切：%+v", ca.Bounds)
	}
	if _, ok := tb.AccessNamed("记忆候选表单"); !ok {
		t.Error("生成候选表单缺少可滚动区域")
	}
	// 缩小到个人范围后不要求项目，可直接用真实控件保存。
	memClick(t, tb, "个人")
	if memAccess(t, tb, ui.RoleButton, "生成候选").Disabled {
		t.Error("个人范围填写完整后生成候选应可用")
	}
	memClick(t, tb, "生成候选")
	if _, ok := tb.AccessByRole(ui.RoleDialog, "生成记忆候选"); ok {
		t.Error("窄窗保存后弹层应关闭")
	}
	if got := len(memoryStoreFor(b).Candidates()); got != 4 {
		t.Errorf("窄窗生成候选后条数 = %d，期望 4", got)
	}
}

// TestMemoryWorkspacePersistenceEmptyAndIDs 核对保存后重启恢复、删空后空集合
// 恢复、编号不复用与坏范围保护。
func TestMemoryWorkspacePersistenceEmptyAndIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	a, ws := wsTestAttach(t, path)
	store := memoryStoreFor(a)
	// 确认候选、修正成 v2、加入一条带引用的本地回复。
	cand := store.AddCandidate(MemoryCandidate{
		Title: "重启保留的记忆", Summary: "重启保留的记忆", Detail: "v1 内容",
		Category: MemoryCategoryFact, Scope: MemoryScopeMatter, ProjectID: ContactBotID,
		Source: "测试", SourceSessionID: SessionMioMain, SourceMessageID: "m01-1", Time: "刚刚",
	})
	p13ConfirmCandidate(p13StateFor(a), cand.ID)
	mem := store.Get(cand.MemoryID)
	if mem == nil {
		t.Fatal("确认候选后找不到记忆")
	}
	mem.Detail = "v2 修正内容"
	mem.Versions = append(mem.Versions, MemoryVersion{Number: 2, Title: "修正记忆内容", Time: "今天 18:40", Detail: "v2 修正内容"})
	store.Touch()
	d := a.Demo()
	d.SetDraft(SessionMioMain, "重启保留引用回复")
	if !d.SendDraft(SessionMioMain) {
		t.Fatal("发送草稿失败")
	}
	reply := d.AppendMockReply(SessionMioMain, "带引用的本地回复")
	ref, ok := store.Cite(mem.ID, 2)
	if !ok {
		t.Fatal("生成引用失败")
	}
	reply.Citations = []MemoryCitation{ref}
	d.Touch()
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	a2, _ := wsTestAttach(t, path)
	store2 := memoryStoreFor(a2)
	got := store2.Get(mem.ID)
	if got == nil || got.Detail != "v2 修正内容" || got.CurrentVersion() != 2 {
		t.Fatalf("重启后记忆未恢复：%+v", got)
	}
	if c := store2.Candidate(cand.ID); c == nil || c.Status != p13CandConfirmed || c.MemoryID != mem.ID {
		t.Errorf("重启后候选状态未恢复：%+v", c)
	}
	nextID := store2.NextMemoryID()
	if nextID == mem.ID || nextID != "mem-20" {
		t.Errorf("重启后编号游标 = %q，期望 mem-20 且不复用 %q", nextID, mem.ID)
	}
	// 重启后消息引用仍保留。
	found := false
	for _, m := range a2.Demo().Session(SessionMioMain).Messages {
		if m != nil && len(m.Citations) == 1 && m.Citations[0].MemoryID == mem.ID && m.Citations[0].Version == 2 {
			found = true
		}
	}
	if !found {
		t.Error("重启后消息引用未恢复")
	}

	// 删空全部记忆保存后重启，空集合合法且不回填样例。
	store2.items = nil
	store2.order = nil
	store2.Touch()
	if err := a2.WorkspaceStore().Flush(); err != nil {
		t.Fatalf("flush empty: %v", err)
	}
	a3, ws3 := wsTestAttach(t, path)
	store3 := memoryStoreFor(a3)
	if ws3.Status().LastError != "" || ws3.Status().ReadOnly {
		t.Fatalf("空集合被误判为损坏：%+v", ws3.Status())
	}
	if store3.Count() != 0 || len(store3.Active()) != 0 {
		t.Fatalf("删空重启后条数 = %d，期望 0", store3.Count())
	}

	// 删除全部后编号仍按已分配游标继续（mem-19 已分配、mem-20 已取号），不复用。
	id := store3.NextMemoryID()
	if id != "mem-21" {
		t.Errorf("下一编号 = %q，期望 mem-21（不复用已分配编号）", id)
	}
	if _, ok := store3.Cite("mem-05", 0); ok {
		t.Error("不存在的记忆不应可引用")
	}

	// 空集合仍可在安全重置后恢复初始 18 条。
	if err := a3.ResetWorkspace(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := memoryStoreFor(a3).Count(); got != 18 {
		t.Errorf("重置后记忆条数 = %d，期望 18", got)
	}
	if c := memoryStoreFor(a3).Candidate("cand-03"); c == nil || c.Status != p13CandIgnored {
		t.Errorf("重置后候选未恢复默认：%+v", c)
	}
}

// TestMemoryInvalidScopeRestoreProtected 核对坏范围数据进入只读保护，不覆盖
// 原文件，也不把非法范围当作个人记忆扩大可见范围。
func TestMemoryInvalidScopeRestoreProtected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad-scope.json")
	a, ws := wsTestAttach(t, path)
	store := memoryStoreFor(a)
	_ = store
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	doc := wsTestReadDoc(t, path)
	raw := doc.Extensions["memory"]
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	items, _ := rec["items"].([]any)
	if len(items) == 0 {
		t.Fatal("memory extension missing items")
	}
	if first, ok := items[0].(map[string]any); ok {
		first["scope"] = "unknown"
	}
	bad, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	doc.Extensions["memory"] = bad
	data, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	original := append(data, '\n')
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	a2, ws2 := wsTestAttach(t, path)
	store2 := memoryStoreFor(a2)
	status := ws2.Status()
	if !status.ReadOnly || status.LastError == "" {
		t.Fatalf("坏范围未进入只读保护：%+v", status)
	}
	if store2.Count() != 18 {
		t.Errorf("坏数据恢复后应保留默认记忆，实际 %d", store2.Count())
	}
	if err := ws2.Flush(); err == nil {
		t.Error("只读状态 Flush 应返回错误")
	}
	if got, _ := os.ReadFile(path); string(got) != string(original) {
		t.Error("只读保护不应覆盖原文件")
	}
}

// TestMemorySourceJumpScrollsIntoView 在 960×600 长对话里从记忆详情跳回来源，
// 来源消息应滚动到可见区域，而不只是设置高亮标记。
func TestMemorySourceJumpScrollsIntoView(t *testing.T) {
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTester(a.View, 960, 600)
	defer tt.Close()
	store := memoryStoreFor(a)
	cand := store.AddCandidate(MemoryCandidate{
		Title: "来源滚动测试", Summary: "来源滚动测试", Detail: "来源滚动测试",
		Category: MemoryCategoryFact, Scope: MemoryScopePersonal, Source: "测试",
		SourceSessionID: SessionMioMain, SourceMessageID: "m01-1", Time: "刚刚",
	})
	p13ConfirmCandidate(p13StateFor(a), cand.ID)
	ref, ok := store.Cite(cand.MemoryID, 0)
	if !ok {
		t.Fatal("引用生成失败")
	}
	// 先把对话滚到底部，让首屏站长消息离开可见区。
	if info, ok := tt.AccessNamed("对话消息"); ok {
		tt.Scroll(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0, 2400)
	}
	tt.Frame()
	// 切到 13 页再跳回来，模拟记忆详情里的「查看来源」。
	a.GoTo(13)
	tt.Frame()
	if !OpenMemoryCitationSource(a, ref) {
		t.Fatal("来源跳转失败")
	}
	tt.Frame()
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("来源跳转后页面 = %d，期望 1", a.Page())
	}
	badge, ok := tt.Find("记忆来源")
	if !ok {
		t.Fatalf("来源消息未显示记忆来源标记：%q", tt.Texts())
	}
	if badge.Y < 0 || badge.Y+badge.H > 600 {
		t.Errorf("来源标记滚动后仍不在可见区：%+v（窗口高 600）", badge)
	}
}

// TestMemoryDialogsKeyboardEscape 核对两个新弹层可用键盘 Esc 关闭且不改状态。
func TestMemoryDialogsKeyboardEscape(t *testing.T) {
	a := NewApp()
	a.startAt(13)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	memClick(t, tt, "新增记忆")
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新增记忆"); !ok {
		t.Fatal("新增记忆弹层未打开")
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新增记忆"); ok {
		t.Error("Esc 应关闭新增记忆弹层")
	}
	if got := memoryStoreFor(a).Count(); got != 18 {
		t.Errorf("Esc 关闭后记忆条数 = %d，期望 18", got)
	}
	tt.Close()

	b := NewApp()
	b.startAt(1)
	tb := ui.NewTester(p01PageView(b), 390, 480)
	defer tb.Close()
	memClick(t, tb, "记入记忆：m01-1")
	if _, ok := tb.AccessByRole(ui.RoleDialog, "生成记忆候选"); !ok {
		t.Fatal("生成候选弹层未打开")
	}
	tb.Key(0, ui.KeyEscape)
	if _, ok := tb.AccessByRole(ui.RoleDialog, "生成记忆候选"); ok {
		t.Error("Esc 应关闭生成候选弹层")
	}
	if got := len(memoryStoreFor(b).Candidates()); got != 3 {
		t.Errorf("Esc 关闭后候选条数 = %d，期望 3", got)
	}
}

// TestMemoryCaptureScreenshot 只在设置 MIO_CAPTURE_136 时运行：整窗渲染 01 页
// 站长消息的记入记忆入口与已确认记忆的引用来源卡片（docs/images/desktop/issue-136.png）。
func TestMemoryCaptureScreenshot(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_136")
	if out == "" {
		t.Skip("set MIO_CAPTURE_136=<path.png> to write the issue 136 screenshot")
	}
	a := NewApp()
	a.startAt(1)
	d := a.Demo()
	d.SetDraft(SessionMioMain, "默认深色无框极简风格怎么定的？")
	if !d.SendDraft(SessionMioMain) {
		t.Fatal("发送示例消息失败")
	}
	reply := d.AppendMockReply(SessionMioMain, "本地模拟回复：按已确认记忆参考了《默认深色无框极简风格》v2。未确认的候选记忆不参与引用，也不会连接真实模型或真实会话。")
	reply.Citations = RecallMemories(memoryStoreFor(a), d, SessionMioMain, "默认深色无框极简风格", 1)
	d.Touch()
	tr := ui.NewTester(a.View, 1440, 900)
	defer tr.Close()
	if info, ok := tr.AccessNamed("对话消息"); ok {
		tr.Scroll(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0, 2400)
		tr.Frame()
	}
	for _, want := range []string{"记入记忆", "引用记忆", "查看引用：默认深色无框极简风格 v2", "来源：Mio"} {
		if !tr.HasText(want) && !tr.HasExactText(want) {
			t.Fatalf("截图缺少 %q：%q", want, tr.Texts())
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
