package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func schedAt(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, scheduleZone)
}

func schedSessionTexts(a *App, sessionID string) []string {
	sess := a.Demo().Session(sessionID)
	if sess == nil {
		return nil
	}
	out := make([]string, 0, len(sess.Messages))
	for _, m := range sess.Messages {
		if m == nil {
			continue
		}
		out = append(out, composerMessageText(m))
	}
	return out
}

func schedCountContaining(a *App, sessionID, part string) int {
	n := 0
	for _, text := range schedSessionTexts(a, sessionID) {
		if strings.Contains(text, part) {
			n++
		}
	}
	return n
}

func schedPlanByID(t *testing.T, st *ScheduleStore, id string) *SchedulePlan {
	t.Helper()
	p := st.findPlan(id)
	if p == nil {
		t.Fatalf("找不到计划 %q", id)
	}
	return p
}

func schedChooseSession(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click("回传会话"); err != nil {
		t.Fatalf("打开回传会话下拉失败：%v", err)
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("选择回传会话 %q 失败：%v", label, err)
	}
}

func schedClearAndType(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 48; i++ {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type(text)
}

// TestScheduleCronValidationAndNext 核对 Cron 解析、非法表达式报错和下次时间。
func TestScheduleCronValidationAndNext(t *testing.T) {
	now := schedAt(2026, time.December, 31, 9, 30)
	cases := []struct {
		expr string
		want time.Time
	}{
		{"0 9 * * 1-5", schedAt(2027, time.January, 1, 9, 0)},
		{"0 23 * * *", schedAt(2026, time.December, 31, 23, 0)},
		{"*/15 * * * *", schedAt(2026, time.December, 31, 9, 45)},
		{"0 18 * * 5", schedAt(2027, time.January, 1, 18, 0)},
		{"0 8,10 * * 1-5", schedAt(2026, time.December, 31, 10, 0)},
		{"30 10 * * 7", schedAt(2027, time.January, 3, 10, 30)},
	}
	for _, c := range cases {
		got, ok := nextCronAfterExpr(c.expr, now)
		if !ok || !got.Equal(c.want) {
			t.Errorf("nextCronAfterExpr(%q) = %v ok=%v，期望 %v", c.expr, got, ok, c.want)
		}
	}

	bad := []string{
		"", "0 9 * *", "0 9 * * * *", "60 9 * * *", "0 24 * * *",
		"0 9 32 * *", "0 9 * 13 *", "0 9 * * 8", "0-60/100 9 * * *",
		"0-61 9 * * *", "0 9 * * 1-8", "5/2 9 * * *", "0 9 * * 5-3",
		"0 0-23/0 * * *", "a 9 * * *", "0 9 * * 1,,2",
	}
	for _, expr := range bad {
		if _, err := parseCron(expr); err == nil {
			t.Errorf("parseCron(%q) 应报错", expr)
		}
	}

	if got := formatScheduleLabel(schedAt(2026, time.December, 31, 9, 0), now); got != "今天 09:00" {
		t.Errorf("今天标签 = %q", got)
	}
	if got := formatScheduleLabel(schedAt(2026, time.December, 30, 23, 0), now); got != "昨天 23:00" {
		t.Errorf("昨天标签 = %q", got)
	}
	if got := formatScheduleLabel(schedAt(2026, time.December, 25, 18, 0), now); got != "上周五" {
		t.Errorf("上周标签 = %q", got)
	}
	if got := formatScheduleLabel(schedAt(2027, time.January, 1, 9, 0), now); got != "明天 09:00" {
		t.Errorf("明天标签 = %q", got)
	}
}

// TestScheduleDefaultsAndOnlyExplicit 核对默认计划、下次与上次显示，绘制不会改状态。
func TestScheduleDefaultsAndOnlyExplicit(t *testing.T) {
	a := NewApp()
	st := scheduleStoreFor(a)
	if len(st.Plans) != 3 {
		t.Fatalf("默认计划 %d 项，期望 3", len(st.Plans))
	}
	if !st.Now.Equal(schedAt(2026, time.December, 31, 9, 30)) {
		t.Errorf("默认模拟时钟 = %v", st.Now)
	}
	defs := []struct {
		id, meta, next string
	}{
		{"plan-build", "今天 09:00 · 通过", "下次 明天 09:00"},
		{"plan-archive", "昨天 23:00 · 归档 4 条", "下次 今天 23:00"},
		{"plan-weekly", "上周五 · 已暂停", "下次 明天 18:00"},
	}
	for _, d := range defs {
		p := schedPlanByID(t, st, d.id)
		if got := st.metaText(p); got != d.meta {
			t.Errorf("%s meta = %q，期望 %q", d.id, got, d.meta)
		}
		if got := st.nextLabel(p); got != d.next {
			t.Errorf("%s next = %q，期望 %q", d.id, got, d.next)
		}
	}
	if st.Undo == nil || st.Undo.Text != "已暂停 1 项计划" {
		t.Errorf("默认撤销提示 = %+v", st.Undo)
	}

	// 绘制、推进 Tester 时间或反复读取不会改变计划、时钟或执行记录。
	beforePlans := len(st.Plans)
	beforeRuns := len(st.Runs)
	beforeNow := st.Now
	beforeUndo := st.Undo.Text
	tt := p06TestPage(a)
	defer tt.Close()
	tt.Frame()
	tt.Advance(10_000_000_000)
	tt.Frame()
	if len(st.Plans) != beforePlans || len(st.Runs) != beforeRuns || !st.Now.Equal(beforeNow) || st.Undo.Text != beforeUndo {
		t.Errorf("绘制不应改变计划状态：plans=%d runs=%d now=%v undo=%q", len(st.Plans), len(st.Runs), st.Now, st.Undo.Text)
	}
	if scheduleStoreFor(a) != st {
		t.Error("scheduleStoreFor 应返回同一个存储")
	}

	// 未执行前默认计划不应出现在任何会话消息里。
	if len(schedSessionTexts(a, SessionBotMain)) != len(newBotMainSession().Messages) {
		t.Error("默认状态不应自动回传消息")
	}
}

// TestScheduleUnifiedEditAdjustCancelUndo 核对一次性与周期统一模型及编辑、暂停、恢复、撤销、仅调整下一次、取消。
func TestScheduleUnifiedEditAdjustCancelUndo(t *testing.T) {
	a := NewApp()
	st := scheduleStoreFor(a)

	if _, err := st.CreatePlan(" ", scheduleKindRepeat, "0 9 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK); err == nil {
		t.Error("空名称应报错")
	}
	if _, err := st.CreatePlan("坏 Cron", scheduleKindRepeat, "60 9 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK); err == nil {
		t.Error("非法 Cron 应报错")
	}
	if _, err := st.CreatePlan("过去的一次", scheduleKindOnce, "", schedAt(2026, time.December, 31, 9, 0), SessionMioMain, "mio", scheduleOutcomeOK); err == nil {
		t.Error("过去的一次性计划应报错")
	}
	if _, err := st.CreatePlan("无会话", scheduleKindRepeat, "0 9 * * *", time.Time{}, "missing", "mio", scheduleOutcomeOK); err == nil {
		t.Error("不存在的会话应报错")
	}

	periodic, err := st.CreatePlan("每周巡检", scheduleKindRepeat, "0 10 * * 1", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	once, err := st.CreatePlan("一次性检查", scheduleKindOnce, "", schedAt(2026, time.December, 31, 11, 0), SessionDev, "eng", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Plans) != 5 {
		t.Fatalf("新建后计划 %d 项，期望 5", len(st.Plans))
	}
	if got := st.metaText(once); got != "等待首次运行" {
		t.Errorf("新一次性计划状态 = %q", got)
	}
	if got := st.nextLabel(once); got != "下次 今天 11:00 · 一次性" {
		t.Errorf("新一次性计划下次 = %q", got)
	}
	if got := st.nextLabel(periodic); got != "下次 周一 10:00" {
		t.Errorf("周期计划下次 = %q", got)
	}

	// 暂停/恢复与撤销。
	if !st.TogglePaused(periodic.ID) || !periodic.Paused || st.Undo.Text != "已暂停 1 项计划" {
		t.Error("暂停状态或提示不对")
	}
	if !st.UndoLast() || periodic.Paused || st.Undo != nil {
		t.Error("撤回暂停应恢复启用")
	}

	// 编辑周期计划：改名、改 Cron、改会话和结果；按模拟时钟重算下次。
	if err := st.UpdatePlan(periodic.ID, "工作日巡检", scheduleKindRepeat, "0 8 * * 1-5", time.Time{}, SessionCoord, "eng", scheduleOutcomeErr); err != nil {
		t.Fatal(err)
	}
	if periodic.Title != "工作日巡检" || periodic.Cron != "0 8 * * 1-5" || periodic.SessionID != SessionCoord || periodic.Outcome != scheduleOutcomeErr {
		t.Errorf("编辑结果不符：%+v", periodic)
	}
	if got := st.nextLabel(periodic); got != "下次 明天 08:00" {
		t.Errorf("编辑后下次 = %q", got)
	}
	if err := st.UpdatePlan(periodic.ID, "坏 Cron", scheduleKindRepeat, "61 8 * * *", time.Time{}, SessionCoord, "eng", scheduleOutcomeOK); err == nil {
		t.Error("编辑为非法 Cron 应报错")
	}
	if st.Undo == nil || st.Undo.Text != "已更新 1 项计划" {
		t.Error("编辑后应能撤回")
	}
	if !st.UndoLast() || periodic.Title != "每周巡检" || periodic.Cron != "0 10 * * 1" || periodic.SessionID != SessionMioMain {
		t.Errorf("撤回编辑失败：%+v", periodic)
	}

	// 仅调整下一次：只改 NextAt，Cron 不变；执行后仍按原 Cron 计算下次。
	archive := schedPlanByID(t, st, "plan-archive")
	if err := st.AdjustNext(archive.ID, schedAt(2026, time.December, 31, 10, 0)); err != nil {
		t.Fatal(err)
	}
	if archive.Cron != "0 23 * * *" {
		t.Errorf("调整下一次不应改 Cron：%q", archive.Cron)
	}
	if got := st.nextLabel(archive); got != "下次 今天 10:00" {
		t.Errorf("调整后下次 = %q", got)
	}
	if err := st.AdjustNext(archive.ID, schedAt(2026, time.December, 31, 9, 0)); err == nil {
		t.Error("早于模拟时钟的下次时间应报错")
	}
	if _, _, ok := st.AdvanceToNextDue(); !ok {
		t.Fatal("应能推进到调整后的时间")
	}
	if got := st.nextLabel(archive); got != "下次 今天 23:00" {
		t.Errorf("调整后的那次执行完应回到原 Cron 下次，得到 %q", got)
	}

	// 取消与撤回。
	weekly := schedPlanByID(t, st, "plan-weekly")
	if !st.CancelPlan(weekly.ID) || !weekly.Cancelled || weekly.Paused {
		t.Error("取消计划状态不对")
	}
	if weekly.isSchedulable() {
		t.Error("已取消计划不应参与到点执行")
	}
	if got := st.nextLabel(weekly); got != "已取消" {
		t.Errorf("取消后下次 = %q", got)
	}
	if st.TogglePaused(weekly.ID) {
		t.Error("已取消计划开关不应响应")
	}
	if !st.UndoLast() || weekly.Cancelled || !weekly.Paused {
		t.Errorf("撤回取消应恢复原暂停状态：%+v", weekly)
	}

	// 已完成的一次性计划立即执行应被拒绝，避免重复触发。
	beforeRuns := len(st.Runs)
	if _, ok := st.RunNow(once.ID); !ok {
		t.Fatal("未完成的一次性计划应立即执行")
	}
	if !once.Completed {
		t.Error("立即执行后一次性计划应完成")
	}
	if got := st.nextLabel(once); got != "已完成" {
		t.Errorf("完成后状态 = %q", got)
	}
	runsAfter := len(st.Runs)
	if _, ok := st.RunNow(once.ID); ok {
		t.Error("已完成的一次性计划不应再次立即执行")
	}
	if len(st.Runs) != runsAfter || runsAfter != beforeRuns+1 {
		t.Errorf("重复触发改变了执行记录：%d -> %d", runsAfter, len(st.Runs))
	}
}

// TestScheduleFailureRetryAndContextIsolation 核对失败、重试、原会话回传和编辑后旧记录重试不污染新计划。
func TestScheduleFailureRetryAndContextIsolation(t *testing.T) {
	a := NewApp()
	st := scheduleStoreFor(a)
	botBefore := len(a.Demo().Session(SessionBotMain).Messages)

	p, err := st.CreatePlan("失败演练", scheduleKindOnce, "", schedAt(2026, time.December, 31, 10, 0), SessionBotMain, "eng", scheduleOutcomeErr)
	if err != nil {
		t.Fatal(err)
	}
	_, due, ok := st.AdvanceToNextDue()
	if !ok || len(due) != 1 || due[0].Status != scheduleStatusErr {
		t.Fatalf("到点失败执行不符：ok=%v due=%+v", ok, due)
	}
	failed := due[0]
	if got := st.metaText(p); got != "今天 10:00 · 失败：模拟中断" {
		t.Errorf("失败后上次结果 = %q", got)
	}
	if got := st.nextLabel(p); got != "已执行 · 失败，可重试" {
		t.Errorf("失败后一次性状态 = %q", got)
	}
	if got := schedCountContaining(a, SessionBotMain, "失败演练"); got != 1 {
		t.Errorf("失败结果回传消息 %d 条，期望 1", got)
	}
	if got := schedCountContaining(a, SessionBotMain, "模拟执行失败"); got != 1 {
		t.Errorf("失败消息 %d 条，期望 1", got)
	}
	if len(a.Demo().Session(SessionBotMain).Messages) != botBefore+1 {
		t.Error("失败执行应只追加一条消息")
	}

	retry, ok := st.RetryRun(failed.ID)
	if !ok || retry.Status != scheduleStatusOK || !failed.Retried {
		t.Fatalf("重试失败：%+v ok=%v", retry, ok)
	}
	if got := st.metaText(p); got != "今天 10:00 · 通过（重试）" {
		t.Errorf("重试后上次结果 = %q", got)
	}
	if got := st.nextLabel(p); got != "已完成" {
		t.Errorf("重试成功后状态 = %q", got)
	}
	if got := schedCountContaining(a, SessionBotMain, "模拟重试成功"); got != 1 {
		t.Errorf("重试成功消息 %d 条，期望 1", got)
	}
	if _, ok := st.RetryRun(failed.ID); ok {
		t.Error("同一条失败记录不应重复重试")
	}
	if _, ok := st.RunNow(p.ID); ok {
		t.Error("已完成的一次性计划不应再次立即执行")
	}

	// 编辑到另一个会话后重试旧失败记录：结果回到原会话，不污染新计划。
	oldPlan, err := st.CreatePlan("原会话计划", scheduleKindOnce, "", schedAt(2026, time.December, 31, 11, 0), SessionMioMain, "mio", scheduleOutcomeErr)
	if err != nil {
		t.Fatal(err)
	}
	_, due, ok = st.AdvanceToNextDue()
	if !ok || len(due) != 1 {
		t.Fatalf("原会话计划到点失败未执行：%+v", due)
	}
	oldFailed := due[0]
	mioBefore := schedCountContaining(a, SessionMioMain, "原会话计划")
	devBefore := schedCountContaining(a, SessionDev, "原会话计划")
	if err := st.UpdatePlan(oldPlan.ID, "新会话计划", scheduleKindRepeat, "0 9 * * 1-5", time.Time{}, SessionDev, "eng", scheduleOutcomeOK); err != nil {
		t.Fatal(err)
	}
	retryOld, ok := st.RetryRun(oldFailed.ID)
	if !ok {
		t.Fatal("编辑后仍应能重试旧失败记录")
	}
	if retryOld.SessionID != SessionMioMain || retryOld.PlanTitle != "原会话计划" {
		t.Errorf("重试应沿用原会话和原标题：%+v", retryOld)
	}
	if got := schedCountContaining(a, SessionMioMain, "模拟重试成功"); got != 1 {
		t.Errorf("原会话应收到重试成功消息 %d 条，期望 1", got)
	}
	if got := schedCountContaining(a, SessionMioMain, "原会话计划"); got != mioBefore+1 {
		t.Errorf("原会话消息数 %d，期望 %d", got, mioBefore+1)
	}
	if got := schedCountContaining(a, SessionDev, "原会话计划"); got != devBefore {
		t.Errorf("新会话不应收到旧记录结果 %d，期望 %d", got, devBefore)
	}
	if oldPlan.SessionID != SessionDev || oldPlan.Title != "新会话计划" || oldPlan.Completed || oldPlan.LastStatus != scheduleStatusErr {
		t.Errorf("重试旧记录不应覆盖或完成新计划：%+v", oldPlan)
	}
}

// TestScheduleAdvanceRoutingAndConversation 核对模拟时钟、到点执行、暂停跳过、多会话回传和对话可见。
func TestScheduleAdvanceRoutingAndConversation(t *testing.T) {
	a := NewApp()
	st := scheduleStoreFor(a)
	mioSeed := len(a.Demo().Session(SessionMioMain).Messages)
	botSeed := len(a.Demo().Session(SessionBotMain).Messages)
	coordSeed := len(a.Demo().Session(SessionCoord).Messages)
	devSeed := len(a.Demo().Session(SessionDev).Messages)
	reviewSeed := len(a.Demo().Session(SessionReview).Messages)

	// 默认最早到点的是今天的归档（Mio 主会话）。
	now, due, ok := st.AdvanceToNextDue()
	if !ok || len(due) != 1 || !now.Equal(schedAt(2026, time.December, 31, 23, 0)) {
		t.Fatalf("第一次推进 = %v due=%d ok=%v", now, len(due), ok)
	}
	if due[0].SessionID != SessionMioMain {
		t.Errorf("归档结果目标会话 = %q", due[0].SessionID)
	}
	if got := schedCountContaining(a, SessionMioMain, "会话归档与记忆整理"); got != 1 {
		t.Errorf("Mio 主会话结果消息 %d 条，期望 1", got)
	}
	if len(a.Demo().Session(SessionMioMain).Messages) != mioSeed+1 {
		t.Error("Mio 主会话应只增加一条结果消息")
	}
	if len(a.Demo().Session(SessionBotMain).Messages) != botSeed || len(a.Demo().Session(SessionCoord).Messages) != coordSeed || len(a.Demo().Session(SessionDev).Messages) != devSeed || len(a.Demo().Session(SessionReview).Messages) != reviewSeed {
		t.Error("其他会话不应收到本条结果")
	}

	// 在对话里能读到结果。
	ttMio := openComposer(t, a, 1)
	if !ttMio.HasText("定时计划「会话归档与记忆整理」模拟执行成功") {
		t.Errorf("Mio 主对话未显示计划结果：%v", ttMio.Texts())
	}

	// 暂停的计划不到点执行；取消的计划也不执行。
	build := schedPlanByID(t, st, "plan-build")
	st.TogglePaused(build.ID)
	weekly := schedPlanByID(t, st, "plan-weekly")
	st.CancelPlan(weekly.ID)
	// 下一次默认到点的是明天的构建（已暂停），再下一次是明天的日报？
	// 由于构建暂停、周报取消，下一次到点是明天的归档。
	now, due, ok = st.AdvanceToNextDue()
	if !ok || len(due) != 1 || !now.Equal(schedAt(2027, time.January, 1, 23, 0)) {
		t.Fatalf("暂停/取消后推进 = %v due=%+v ok=%v", now, due, ok)
	}
	if due[0].PlanID != "plan-archive" {
		t.Errorf("应只执行归档，得到 %q", due[0].PlanID)
	}
	if _, ok := st.RunNow(build.ID); !ok {
		t.Fatal("暂停的计划仍应支持显式立即模拟执行")
	}
	if got := schedCountContaining(a, SessionBotMain, "每日构建与依赖检查"); got != 1 {
		t.Errorf("工程 Bot 会话结果消息 %d 条，期望 1", got)
	}
	ttBot := openComposer(t, a, 5)
	if !ttBot.HasText("定时计划「每日构建与依赖检查」模拟执行成功") {
		t.Errorf("工程 Bot 对话未显示结果：%v", ttBot.Texts())
	}
	if ttBot.HasText("会话归档与记忆整理") {
		t.Error("工程 Bot 对话不应显示其他会话的归档结果")
	}

	// 一次性计划与周期计划同一时刻到点：两条结果分别回传开发与独立审查会话。
	dueTime := st.Now.Add(30 * time.Minute)
	devPlan, err := st.CreatePlan("开发检查", scheduleKindOnce, "", dueTime, SessionDev, "eng", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	reviewPlan, err := st.CreatePlan("审查检查", scheduleKindOnce, "", dueTime, SessionReview, "eng", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePlan("周期检查", scheduleKindRepeat, "0 0 * * *", time.Time{}, SessionCoord, "eng", scheduleOutcomeOK); err != nil {
		t.Fatal(err)
	}
	_, due, ok = st.AdvanceToNextDue()
	if !ok || len(due) != 2 {
		t.Fatalf("同一时刻应执行两项一次性计划：due=%d ok=%v", len(due), ok)
	}
	if got := schedCountContaining(a, SessionDev, "开发检查"); got != 1 {
		t.Errorf("开发会话结果 %d 条，期望 1", got)
	}
	if got := schedCountContaining(a, SessionReview, "审查检查"); got != 1 {
		t.Errorf("审查会话结果 %d 条，期望 1", got)
	}
	if !devPlan.Completed || !reviewPlan.Completed {
		t.Error("到点执行后一次性计划应完成")
	}
	ttDev := openComposer(t, a, 10)
	if !ttDev.HasText("定时计划「开发检查」模拟执行成功") {
		t.Errorf("开发会话未显示结果：%v", ttDev.Texts())
	}
}

// TestSchedulePersistenceRestartNoDuplicate 核对持久化恢复、跨重启重试和同一次安排不重复。
func TestSchedulePersistenceRestartNoDuplicate(t *testing.T) {
	path := t.TempDir() + "/desktop-demo.json"
	a, ws := wsTestAttach(t, path)
	st := scheduleStoreFor(a)
	if st.loadErr != nil {
		t.Fatalf("注册计划扩展失败：%v", st.loadErr)
	}
	// 反复绘制只注册一次扩展，不 panic。
	tt := p06TestPage(a)
	tt.Frame()
	_ = scheduleStoreFor(a)
	if got := len(ws.Status().LastError); got != 0 {
		t.Errorf("扩展状态异常：%s", ws.Status().LastError)
	}

	botBase := len(a.Demo().Session(SessionBotMain).Messages)
	p, err := st.CreatePlan("跨重启失败", scheduleKindOnce, "", schedAt(2026, time.December, 31, 10, 0), SessionBotMain, "eng", scheduleOutcomeErr)
	if err != nil {
		t.Fatal(err)
	}
	_, due, ok := st.AdvanceToNextDue()
	if !ok || len(due) != 1 || due[0].Status != scheduleStatusErr {
		t.Fatalf("首次到点失败不符：%+v", due)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := schedCountContaining(a, SessionBotMain, "跨重启失败"); got != 1 {
		t.Errorf("重启前结果消息 %d 条，期望 1", got)
	}
	if got := len(a.Demo().Session(SessionBotMain).Messages); got != botBase+1 {
		t.Errorf("重启前工程 Bot 消息 %d，期望 %d", got, botBase+1)
	}
	tt.Close()

	// 第一次重启：失败记录与时钟恢复，不重复追加消息。
	a2, ws2 := wsTestAttach(t, path)
	st2 := scheduleStoreFor(a2)
	if st2.loadErr != nil {
		t.Fatalf("重启加载计划失败：%v", st2.loadErr)
	}
	if !ws2.Status().Loaded {
		t.Error("工作台文件应成功恢复")
	}
	p2 := schedPlanByID(t, st2, p.ID)
	if got := st2.nextLabel(p2); got != "已执行 · 失败，可重试" {
		t.Errorf("重启后失败状态 = %q", got)
	}
	if !st2.Now.Equal(schedAt(2026, time.December, 31, 10, 0)) {
		t.Errorf("重启后模拟时钟 = %v", st2.Now)
	}
	if got := len(a2.Demo().Session(SessionBotMain).Messages); got != botBase+1 {
		t.Errorf("重启不应重复发消息：消息 %d，期望 %d", got, botBase+1)
	}
	if got := schedCountContaining(a2, SessionBotMain, "失败演练"); got != 0 {
		t.Errorf("串入了其他测试计划 %d", got)
	}
	if got := schedCountContaining(a2, SessionBotMain, "跨重启失败"); got != 1 {
		t.Errorf("重启后失败结果应保留 1 条，得到 %d", got)
	}
	if len(st2.Runs) != 1 || len(st2.Runs[0].MessageID) == 0 || !st2.Runs[0].Delivered {
		t.Errorf("恢复的执行记录不完整：%+v", st2.Runs)
	}

	// 重启后重试成功，结果仍回传工程 Bot 会话并只多一条消息。
	retry, ok := st2.RetryRun(st2.Runs[0].ID)
	if !ok || retry.Status != scheduleStatusOK {
		t.Fatalf("重启后重试失败：%+v ok=%v", retry, ok)
	}
	p2 = schedPlanByID(t, st2, p.ID)
	if got := st2.nextLabel(p2); got != "已完成" {
		t.Errorf("重试成功后状态 = %q", got)
	}
	if got := len(a2.Demo().Session(SessionBotMain).Messages); got != botBase+2 {
		t.Errorf("重试后工程 Bot 消息 %d，期望 %d", got, botBase+2)
	}
	if got := schedCountContaining(a2, SessionBotMain, "模拟重试成功"); got != 1 {
		t.Errorf("重试成功结果 %d 条，期望 1", got)
	}
	if err := ws2.Flush(); err != nil {
		t.Fatalf("flush2: %v", err)
	}

	// 第二次重启：失败和重试两条结果都在，不重复追加。
	a3, ws3 := wsTestAttach(t, path)
	st3 := scheduleStoreFor(a3)
	if st3.loadErr != nil {
		t.Fatalf("第二次重启加载失败：%v", st3.loadErr)
	}
	if got := len(a3.Demo().Session(SessionBotMain).Messages); got != botBase+2 {
		t.Errorf("第二次重启后消息 %d，期望 %d", got, botBase+2)
	}
	if got := schedCountContaining(a3, SessionBotMain, "跨重启失败"); got != 2 {
		t.Errorf("失败与重试两条结果应保留，得到 %d", got)
	}
	if len(st3.Runs) != 2 || !st3.Runs[0].Retried || st3.Runs[1].RetryOf != st3.Runs[0].ID {
		t.Errorf("重启后执行记录不符：%+v", st3.Runs)
	}
	if _, ok := st3.RetryRun(st3.Runs[0].ID); ok {
		t.Error("重启后已重试的失败记录不应再次重试")
	}

	// 周期计划跨重启不会重复执行同一安排：先推进归档一次，重启后再推进到下一次。
	// 先确保构建暂停、周报取消，避免更早的安排先到点。
	build3 := schedPlanByID(t, st3, "plan-build")
	if !build3.Paused {
		st3.TogglePaused(build3.ID)
	}
	st3.CancelPlan("plan-weekly")
	if err := ws3.Flush(); err != nil {
		t.Fatalf("flush3: %v", err)
	}
	// 当前时钟 10:00，下一次到点的是今天 23:00 的归档。
	_, due, ok = st3.AdvanceToNextDue()
	if !ok || len(due) != 1 || due[0].PlanID != "plan-archive" {
		t.Fatalf("推进归档失败：%+v", due)
	}
	if got := schedCountContaining(a3, SessionMioMain, "会话归档与记忆整理"); got != 1 {
		t.Errorf("归档结果 %d 条，期望 1", got)
	}
	if err := ws3.Flush(); err != nil {
		t.Fatalf("flush4: %v", err)
	}
	a4, _ := wsTestAttach(t, path)
	st4 := scheduleStoreFor(a4)
	if got := schedCountContaining(a4, SessionMioMain, "会话归档与记忆整理"); got != 1 {
		t.Errorf("重启后归档结果重复：%d 条", got)
	}
	// 重启后继续推进到下一个不同安排（今天 23:00 已过，下一次是明天 23:00 的归档）。
	_, due, ok = st4.AdvanceToNextDue()
	if !ok || len(due) != 1 || due[0].PlanID != "plan-archive" || !due[0].At.Equal(schedAt(2027, time.January, 1, 23, 0)) {
		t.Fatalf("重启后下一次推进应为明天归档：%+v", due)
	}
	if got := schedCountContaining(a4, SessionMioMain, "会话归档与记忆整理"); got != 2 {
		t.Errorf("只应新增下一次安排的结果：%d 条", got)
	}

	// 安全重置恢复初始计划与默认状态。
	if err := a4.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if len(st4.Plans) != 3 || len(st4.Runs) != 0 || !st4.Now.Equal(schedAt(2026, time.December, 31, 9, 30)) {
		t.Errorf("重置后计划状态未恢复：plans=%d runs=%d now=%v", len(st4.Plans), len(st4.Runs), st4.Now)
	}
	if got := schedCountContaining(a4, SessionMioMain, "定时计划「"); got != 0 {
		t.Errorf("重置后不应保留模拟结果消息：%d", got)
	}
}

// TestSchedulePersistBadDataReadOnly 核对损坏的扩展数据被拒绝并进入只读诊断。
func TestSchedulePersistBadDataReadOnly(t *testing.T) {
	path := t.TempDir() + "/desktop-demo.json"
	a, ws := wsTestAttach(t, path)
	_ = scheduleStoreFor(a)
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	// 手工把 schedule 扩展写成无效内容，模拟坏数据。
	raw := wsTestReadBytes(t, path)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	exts, _ := doc["extensions"].(map[string]any)
	exts["schedule"] = map[string]any{"version": 99}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	a2, ws2 := wsTestAttach(t, path)
	st2 := scheduleStoreFor(a2)
	if st2.loadErr == nil {
		t.Error("无效版本应返回加载错误")
	}
	if !ws2.Status().ReadOnly || ws2.Status().LastError == "" {
		t.Errorf("坏扩展数据应进入只读诊断：%+v", ws2.Status())
	}
	if len(st2.Plans) != 3 {
		t.Errorf("加载失败应回到默认计划，得到 %d", len(st2.Plans))
	}
}

// TestP06ScheduleUserPath 通过真实控件点按与键盘操作走完计划新建、编辑、仅调整下一次、取消、撤销、失败重试。
func TestP06ScheduleUserPath(t *testing.T) {
	a := NewApp()
	tt := p06TestPage(a)
	defer tt.Close()
	st := scheduleStoreFor(a)

	for _, want := range []string{"模拟 12-31 09:30", "推进到下次", "下次 明天 09:00", "下次 今天 23:00", "下次 明天 18:00"} {
		if !tt.HasExactText(want) {
			t.Errorf("默认计划区缺少 %q：%q", want, tt.Texts())
		}
	}
	for _, label := range []string{"编辑：每日构建与依赖检查", "立即模拟执行：每日构建与依赖检查"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
			t.Errorf("计划行缺少按钮 %q", label)
		}
	}

	// 新建一次性计划，指定回传工程 Bot 会话；类型切换后只显示执行时间。
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("一次性巡检")
	if err := tt.Click("一次性"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "执行时间"); !ok {
		t.Errorf("切换一次性后缺少执行时间输入：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "Cron 表达式"); ok {
		t.Error("切换一次性后不应显示 Cron 输入")
	}
	schedChooseSession(t, tt, "RoamBlocks 工程 Bot · 主聊")
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("创建后弹层应关闭")
	}
	for _, want := range []string{"4 项", "一次性巡检", "一次性", "等待首次运行", "下次 今天 10:30 · 一次性", "已新建 1 项计划"} {
		if !tt.HasExactText(want) {
			t.Errorf("新建一次性计划后缺少 %q：%q", want, tt.Texts())
		}
	}
	if got := schedCountContaining(a, SessionBotMain, "一次性巡检"); got != 0 {
		t.Errorf("创建不应立即回传消息：%d", got)
	}

	// 推进模拟时钟到点执行：结果只回传工程 Bot 会话，一次性计划完成。
	if err := tt.Click("推进到下次"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"模拟 12-31 10:30", "今天 10:30 · 通过", "已完成", "通过 · 模拟执行"} {
		if !tt.HasExactText(want) {
			t.Errorf("到点执行后缺少 %q：%q", want, tt.Texts())
		}
	}
	if got := schedCountContaining(a, SessionBotMain, "一次性巡检"); got != 1 {
		t.Errorf("工程 Bot 会话应收到 1 条结果，得到 %d", got)
	}
	if got := schedCountContaining(a, SessionMioMain, "一次性巡检"); got != 0 {
		t.Errorf("Mio 主会话不应收到工程 Bot 计划结果：%d", got)
	}
	if button, ok := tt.AccessByRole(ui.RoleButton, "立即模拟执行：一次性巡检"); !ok || !button.Disabled {
		t.Errorf("已完成的一次性计划应立即执行按钮禁用：%+v ok=%v", button, ok)
	}

	// 编辑周期计划：修改 Cron 后下次重算，撤回恢复原规则。
	if err := tt.Click("编辑：每日构建与依赖检查"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑计划"); !ok {
		t.Fatalf("编辑弹层未打开：%q", tt.Texts())
	}
	schedClearAndType(t, tt, "编辑 Cron 表达式", "0 8 * * 1-5")
	if err := tt.Click("保存修改"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0 8 * * 1-5", "下次 明天 08:00", "已更新 1 项计划"} {
		if !tt.HasExactText(want) {
			t.Errorf("保存编辑后缺少 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("0 9 * * 1-5") || !tt.HasExactText("下次 明天 09:00") {
		t.Errorf("撤回编辑未恢复：%q", tt.Texts())
	}

	// 仅调整下一次：只改下次时间，Cron 不变；早于模拟时钟被拒绝。
	if err := tt.Click("编辑：每日构建与依赖检查"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("仅调整下一次"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "仅调整下一次"); !ok {
		t.Fatalf("仅调整下一次弹层未打开：%q", tt.Texts())
	}
	schedClearAndType(t, tt, "下次执行时间", "2026-12-30 09:00")
	if err := tt.Click("保存下次"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("下次执行时间需晚于模拟时钟") {
		t.Errorf("过去时间应显示校验错误：%q", tt.Texts())
	}
	schedClearAndType(t, tt, "下次执行时间", "2026-12-31 12:00")
	if err := tt.Click("保存下次"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "仅调整下一次"); ok {
		t.Error("保存后弹层应关闭")
	}
	for _, want := range []string{"0 9 * * 1-5", "下次 今天 12:00", "已调整下次执行时间"} {
		if !tt.HasExactText(want) {
			t.Errorf("仅调整下一次后缺少 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("下次 明天 09:00") {
		t.Errorf("撤回调整未恢复：%q", tt.Texts())
	}

	// 取消计划与撤回恢复暂停状态。
	if err := tt.Click("编辑：周报摘要与待验收汇总"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("取消计划"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"上周五 · 已取消", "已取消", "已取消 1 项计划"} {
		if !tt.HasExactText(want) {
			t.Errorf("取消计划后缺少 %q：%q", want, tt.Texts())
		}
	}
	if weekly := schedPlanByID(t, st, "plan-weekly"); !weekly.Cancelled {
		t.Error("取消计划未写入模型")
	}
	if err := tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"上周五 · 已暂停", "下次 明天 18:00"} {
		if !tt.HasExactText(want) {
			t.Errorf("撤回取消后缺少 %q：%q", want, tt.Texts())
		}
	}

	// 新建失败结果的周期计划，立即模拟执行失败并可重试成功。
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("失败任务")
	if err := tt.Click("失败"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("立即模拟执行：失败任务"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"今天 10:30 · 失败：模拟中断", "下次 明天 09:00", msgPreviewFailure} {
		if !tt.HasExactText(want) {
			t.Errorf("失败执行后缺少 %q：%q", want, tt.Texts())
		}
	}
	if got := schedCountContaining(a, SessionMioMain, "失败任务"); got != 1 {
		t.Errorf("失败结果应回传 Mio 主会话 1 条，得到 %d", got)
	}
	retryLabel := "重试：失败任务（今天 10:30）"
	if _, ok := tt.AccessByRole(ui.RoleButton, retryLabel); !ok {
		t.Fatalf("失败记录缺少重试按钮 %q：%q", retryLabel, tt.Texts())
	}
	if err := tt.Click(retryLabel); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"今天 10:30 · 通过（重试）", "通过 · 重试成功"} {
		if !tt.HasExactText(want) {
			t.Errorf("重试成功后缺少 %q：%q", want, tt.Texts())
		}
	}
	if got := schedCountContaining(a, SessionMioMain, "失败任务"); got != 2 {
		t.Errorf("失败加重试应回传 2 条结果，得到 %d", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, retryLabel); ok {
		t.Error("重试后不应继续显示同一失败记录的重试按钮")
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", got)
	}
}

const msgPreviewFailure = "失败：模拟中断"

// TestP06ScheduleDialogValidation 核对弹层校验错误和 Esc 取消不改变计划。
func TestP06ScheduleDialogValidation(t *testing.T) {
	a := NewApp()
	tt := p06TestPage(a)
	defer tt.Close()
	st := scheduleStoreFor(a)
	before := len(st.Plans)

	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("坏时间计划")
	if err := tt.Click("一次性"); err != nil {
		t.Fatal(err)
	}
	schedClearAndType(t, tt, "执行时间", "明天上午")
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("时间格式应为 YYYY-MM-DD HH:MM") {
		t.Errorf("坏时间格式应提示：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); !ok {
		t.Error("校验失败时弹层不应关闭")
	}
	schedClearAndType(t, tt, "执行时间", "2026-12-30 10:00")
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("执行时间需晚于模拟时钟") {
		t.Errorf("过去时间应提示：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("Esc 应关闭新建弹层")
	}
	if len(st.Plans) != before {
		t.Errorf("校验失败与 Esc 不应新增计划：%d -> %d", before, len(st.Plans))
	}

	// 周期计划 Cron 非法时保留弹层与错误提示。
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("坏 Cron 计划")
	schedClearAndType(t, tt, "Cron 表达式", "0-60/100 9 * * *")
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("超出") {
		t.Errorf("超界 Cron 应提示错误：%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if len(st.Plans) != before {
		t.Error("取消不应新增计划")
	}
}

// TestP06ScheduleNarrowAndKeyboard 核对窄窗操作、实时缩放切换和键盘打开/关闭弹层。
func TestP06ScheduleNarrowAndKeyboard(t *testing.T) {
	a := NewApp()
	a.startAt(6)
	tt := ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(6)
		})
	}, 390, 760)
	defer tt.Close()

	for _, want := range []string{"模拟时钟 12-31 09:30", "推进到下次", "下次 明天 09:00"} {
		if !tt.HasExactText(want) {
			t.Errorf("窄窗缺少文字 %q：%q", want, tt.Texts())
		}
	}
	for _, label := range []string{"推进到下次", "新建计划", "编辑：每日构建与依赖检查", "立即模拟执行：每日构建与依赖检查"} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("窄窗缺少按钮 %q", label)
		}
		if info.Bounds.X < -0.5 || info.Bounds.X+info.Bounds.W > 390.5 {
			t.Errorf("窄窗按钮 %q 超出窗口：%+v", label, info.Bounds)
		}
	}
	if sw := p06Access(t, tt, ui.RoleSwitch, "每日构建与依赖检查"); sw.Bounds.W < 33.5 || sw.Bounds.W > 34.5 {
		t.Errorf("窄窗开关宽度 = %g", sw.Bounds.W)
	}

	// 键盘打开新建弹层并 Esc 关闭；焦点在按钮上回车可打开编辑。
	if err := tt.Focus("新建计划"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); !ok {
		t.Errorf("键盘回车未打开新建弹层：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("键盘 Esc 未关闭新建弹层")
	}
	if err := tt.Focus("编辑：每日构建与依赖检查"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑计划"); !ok {
		t.Errorf("键盘回车未打开编辑弹层：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)

	// 窄窗点按推进模拟时钟。
	if err := tt.Click("推进到下次"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("模拟时钟 12-31 23:00") {
		t.Errorf("窄窗推进时钟未更新：%q", tt.Texts())
	}

	// 实时缩放：宽窗与窄窗头部控件随宽度切换。
	tt.Resize(804, 832)
	tt.Frame()
	if !tt.HasExactText("模拟 12-31 23:00") {
		t.Errorf("宽窗头部未切换：%q", tt.Texts())
	}
	if tt.HasExactText("模拟时钟 12-31 23:00") {
		t.Error("宽窗不应重复显示窄窗时钟行")
	}
	tt.Resize(390, 760)
	tt.Frame()
	if !tt.HasExactText("模拟时钟 12-31 23:00") {
		t.Errorf("缩回窄窗未恢复时钟行：%q", tt.Texts())
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", got)
	}
}

// TestP06ScheduleOneShotRestartRetryUI 走真实窗口路径：一次性计划回传工程 Bot，到点失败，重启后重试成功，再重启两条结果都在且不重复。
func TestP06ScheduleOneShotRestartRetryUI(t *testing.T) {
	path := t.TempDir() + "/desktop-demo-window.json"
	a, ws := wsTestAttach(t, path)
	botBase := len(a.Demo().Session(SessionBotMain).Messages)

	tt := p06TestPage(a)
	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窗口失败演练")
	if err := tt.Click("一次性"); err != nil {
		t.Fatal(err)
	}
	schedChooseSession(t, tt, "RoamBlocks 工程 Bot · 主聊")
	if err := tt.Click("失败"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("创建计划"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("推进到下次"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"已执行 · 失败，可重试", "今天 10:30 · 失败：模拟中断", "模拟 12-31 10:30"} {
		if !tt.HasExactText(want) {
			t.Errorf("首次失败后缺少 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasExactText("已完成") {
		t.Error("一次性失败不应显示为已完成")
	}
	if got := schedCountContaining(a, SessionBotMain, "窗口失败演练"); got != 1 {
		t.Errorf("首次失败应回传工程 Bot 1 条，得到 %d", got)
	}
	if got := schedCountContaining(a, SessionBotMain, "模拟执行失败"); got != 1 {
		t.Errorf("失败结果应为 1 条，得到 %d", got)
	}
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	tt.Close()

	// 第一次重启：首次失败保留，不重复发消息；不先初始化存储，直接绘制页面。
	a2, ws2 := wsTestAttach(t, path)
	tt2 := p06TestPage(a2)
	if got := tt2.Untracked(); len(got) > 0 {
		t.Errorf("恢复绘制有信号在绑定之外被读取：%v", got)
	}
	for _, want := range []string{"已执行 · 失败，可重试", "今天 10:30 · 失败：模拟中断", "模拟 12-31 10:30"} {
		if !tt2.HasExactText(want) {
			t.Errorf("重启后缺少 %q：%q", want, tt2.Texts())
		}
	}
	if got := len(a2.Demo().Session(SessionBotMain).Messages); got != botBase+1 {
		t.Errorf("重启后消息 %d，期望 %d", got, botBase+1)
	}
	retryLabel := "重试：窗口失败演练（今天 10:30）"
	if _, ok := tt2.AccessByRole(ui.RoleButton, retryLabel); !ok {
		t.Fatalf("重启后缺少重试按钮 %q：%q", retryLabel, tt2.Texts())
	}
	if err := tt2.Click(retryLabel); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"已完成", "今天 10:30 · 通过（重试）", "通过 · 重试成功"} {
		if !tt2.HasExactText(want) {
			t.Errorf("重启重试后缺少 %q：%q", want, tt2.Texts())
		}
	}
	if got := schedCountContaining(a2, SessionBotMain, "窗口失败演练"); got != 2 {
		t.Errorf("重试后应回传两条结果，得到 %d", got)
	}
	if got := len(a2.Demo().Session(SessionBotMain).Messages); got != botBase+2 {
		t.Errorf("重试后消息 %d，期望 %d", got, botBase+2)
	}
	if err := ws2.Flush(); err != nil {
		t.Fatalf("flush2: %v", err)
	}
	tt2.Close()

	// 第二次重启：两条结果保留且不重复，在工程 Bot 对话中都能读到。
	a3, _ := wsTestAttach(t, path)
	tt3 := p06TestPage(a3)
	for _, want := range []string{"已完成", "今天 10:30 · 通过（重试）", "通过 · 重试成功"} {
		if !tt3.HasExactText(want) {
			t.Errorf("第二次重启后缺少 %q：%q", want, tt3.Texts())
		}
	}
	if got := len(a3.Demo().Session(SessionBotMain).Messages); got != botBase+2 {
		t.Errorf("第二次重启后消息 %d，期望 %d", got, botBase+2)
	}
	if got := schedCountContaining(a3, SessionBotMain, "模拟执行失败"); got != 1 {
		t.Errorf("失败结果应保留 1 条，得到 %d", got)
	}
	if got := schedCountContaining(a3, SessionBotMain, "模拟重试成功"); got != 1 {
		t.Errorf("重试结果应保留 1 条，得到 %d", got)
	}
	if got := schedCountContaining(a3, SessionMioMain, "窗口失败演练"); got != 0 {
		t.Errorf("结果不应串到 Mio 主会话：%d", got)
	}
	tt3.Close()
	ttConv := openComposer(t, a3, 5)
	if !ttConv.HasText("窗口失败演练」模拟执行失败") || !ttConv.HasText("窗口失败演练」模拟重试成功") {
		t.Errorf("工程 Bot 对话未同时显示失败与重试结果：%v", ttConv.Texts())
	}
}

// TestP06ScheduleNarrowDialogAndSessionSelect 核对 390×480 下弹层内容可滚动、底栏固定，以及多项目同名会话下拉不溢出。
func TestP06ScheduleNarrowDialogAndSessionSelect(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	d.Contacts = append(d.Contacts, &Contact{ID: "proj-long", Name: "长期维护项目 Bot", Kind: ContactKindBot, Avatar: "eng"})
	d.Sessions = append(d.Sessions,
		&Session{ID: "proj-long-coord", ContactID: "proj-long", Kind: SessionKindCoord, Title: "统筹", RoleLabel: "统筹", Role: RolePlanner},
		&Session{ID: "proj-long-dev", ContactID: "proj-long", Kind: SessionKindDev, Title: "开发 · 一个很长很长用于验证下拉不溢出的会话名称", RoleLabel: "开发", Role: RoleExecutor},
	)
	for i := 0; i < 14; i++ {
		id := "extra-proj-" + string(rune('a'+i))
		d.Contacts = append(d.Contacts, &Contact{ID: id, Name: "扩展项目 " + string(rune('A'+i)) + " 工程 Bot", Kind: ContactKindBot, Avatar: "eng"})
		d.Sessions = append(d.Sessions, &Session{
			ID: id + "-review", ContactID: id, Kind: SessionKindReview, Title: "独立审查 · #" + string(rune('1'+i)), RoleLabel: "独立审查", Role: RoleReviewer,
		})
	}
	a.startAt(6)
	tt := ui.NewTester(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
		).Children(func() {
			a.DrawPage(6)
		})
	}, 390, 480)
	defer tt.Close()

	if err := tt.Click("新建计划"); err != nil {
		t.Fatal(err)
	}
	dialog, ok := tt.AccessByRole(ui.RoleDialog, "新建计划")
	if !ok {
		t.Fatalf("390×480 新建弹层未打开：%q", tt.Texts())
	}
	if dialog.Bounds.H > 480 {
		t.Errorf("新建弹层高度 %g 超出 480", dialog.Bounds.H)
	}
	create := p06Access(t, tt, ui.RoleButton, "创建计划")
	if create.Bounds.Y < 0 || create.Bounds.Y+create.Bounds.H > 480 {
		t.Errorf("创建计划按钮应在可视窗口内：%+v", create.Bounds)
	}
	createY := create.Bounds.Y

	// 在滚动区滚动后底栏保持固定位置，表单字段可滚动到可视区。
	center := ui.Point{X: dialog.Bounds.X + dialog.Bounds.W/2, Y: dialog.Bounds.Y + dialog.Bounds.H/2}
	tt.Scroll(center, 0, 600)
	after := p06Access(t, tt, ui.RoleButton, "创建计划")
	if mathAbs(after.Bounds.Y-createY) > 1.5 {
		t.Errorf("滚动后底栏移动了：%g -> %g", createY, after.Bounds.Y)
	}
	if after.Bounds.Y+after.Bounds.H > 480 {
		t.Errorf("滚动后创建按钮不在窗口内：%+v", after.Bounds)
	}

	// 多会话下拉按项目区分同名会话，长名称与多条记录不撑破窄窗。
	if err := tt.Focus("计划名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗一次性发布")
	if err := tt.Click("一次性"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("回传会话"); err != nil {
		t.Fatalf("打开回传会话下拉失败：%v", err)
	}
	longOption := "长期维护项目 Bot · 开发 · 一个很长很长用于验证下拉不溢出的会话名称"
	longInfo, ok := tt.AccessNamed(longOption)
	if !ok {
		t.Fatalf("下拉缺少第二项目的同名长会话 %q", longOption)
	}
	if longInfo.Bounds.X < -0.5 || longInfo.Bounds.X+longInfo.Bounds.W > 390.5 {
		t.Errorf("长会话选项超出窄窗：%+v", longInfo.Bounds)
	}
	if _, ok := tt.AccessNamed("RoamBlocks 工程 Bot · 统筹"); !ok {
		t.Error("下拉缺少原项目统筹会话")
	}
	if _, ok := tt.AccessNamed("长期维护项目 Bot · 统筹"); !ok {
		t.Error("下拉缺少第二项目同名统筹会话的区分标签")
	}
	if err := tt.Click(longOption); err != nil {
		t.Fatalf("选择长会话失败：%v", err)
	}
	// 选中后触发器显示长名称且不溢出面板。
	trigger, ok := tt.AccessNamed("回传会话")
	if !ok {
		t.Fatal("找不到回传会话触发器")
	}
	if trigger.Bounds.X < -0.5 || trigger.Bounds.X+trigger.Bounds.W > 389.5 {
		t.Errorf("回传会话触发器超出窄窗：%+v", trigger.Bounds)
	}
	if err := tt.Click("创建计划"); err != nil {
		t.Fatalf("390×480 点击创建计划失败：%v", err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "新建计划"); ok {
		t.Error("创建后弹层应关闭")
	}
	st := scheduleStoreFor(a)
	var created *SchedulePlan
	for _, p := range st.Plans {
		if p.Title == "窄窗一次性发布" {
			created = p
		}
	}
	if created == nil || created.SessionID != "proj-long-dev" {
		t.Fatalf("创建的计划未选择第二项目会话：%+v", created)
	}

	// 390×480 编辑弹层：保存修改按钮固定在可视窗口内，滚动后仍可点按。
	tt.Scroll(ui.Point{X: 195, Y: 320}, 0, 900)
	if err := tt.Click("编辑：窄窗一次性发布"); err != nil {
		t.Fatalf("窄窗编辑长计划失败：%v", err)
	}
	editDialog, ok := tt.AccessByRole(ui.RoleDialog, "编辑计划")
	if !ok {
		t.Fatalf("编辑弹层未打开：%q", tt.Texts())
	}
	save := p06Access(t, tt, ui.RoleButton, "保存修改")
	if save.Bounds.Y < 0 || save.Bounds.Y+save.Bounds.H > 480 {
		t.Errorf("保存修改按钮应在可视窗口内：%+v", save.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "仅调整下一次"); !ok {
		t.Error("编辑弹层底栏应固定显示仅调整下一次")
	}
	tt.Scroll(ui.Point{X: editDialog.Bounds.X + editDialog.Bounds.W/2, Y: editDialog.Bounds.Y + editDialog.Bounds.H/2}, 0, 600)
	saveAfter := p06Access(t, tt, ui.RoleButton, "保存修改")
	if mathAbs(saveAfter.Bounds.Y-save.Bounds.Y) > 1.5 || saveAfter.Bounds.Y+saveAfter.Bounds.H > 480 {
		t.Errorf("编辑弹层滚动后底栏位置异常：%+v -> %+v", save.Bounds, saveAfter.Bounds)
	}
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("390×480 点击保存修改失败：%v", err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "编辑计划"); ok {
		t.Error("保存后编辑弹层应关闭")
	}
}

func mathAbs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
