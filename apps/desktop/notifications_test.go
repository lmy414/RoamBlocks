package main

// #148 通知中心自测。
//
// 覆盖独立事件汇总与去重、单条与批量已读、稍后提醒与恢复、定位来源、
// 审批队列计数同步、工作台扩展持久化与安全重置，以及顶栏入口和面板实操。
// 全部数据都是本地模拟值，不发送系统通知，不连接真实模型、终端、文件或网络。

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func notifFind(items []Notification, id string) (Notification, bool) {
	for _, n := range items {
		if n.ID == id {
			return n, true
		}
	}
	return Notification{}, false
}

func notifCountKind(items []Notification, kind string) int {
	n := 0
	for _, item := range items {
		if item.Kind == kind {
			n++
		}
	}
	return n
}

func notifUnique(items []Notification) bool {
	seen := map[string]bool{}
	for _, item := range items {
		if item.ID == "" || seen[item.ID] {
			return false
		}
		seen[item.ID] = true
	}
	return true
}

func TestNotificationAggregatesSourcesAndDedupes(t *testing.T) {
	a := NewApp()
	c := notificationCenterFor(a)
	if c.LoadErr() != nil {
		t.Fatalf("通知中心加载错误：%v", c.LoadErr())
	}
	d := a.Demo()
	items := c.List()
	if !notifUnique(items) {
		t.Fatalf("初始通知含重复编号：%+v", items)
	}
	if got, want := c.PendingApprovalCount(), d.PendingApprovalCount(); got != want || got != 2 {
		t.Fatalf("待批同步 = %d，want %d / 队列 %d", got, want, d.PendingApprovalCount())
	}
	if got := c.Summary().ByKind[NotificationKindApproval]; got != d.PendingApprovalCount() {
		t.Fatalf("审批通知类别计数 = %d，want 队列 %d", got, d.PendingApprovalCount())
	}
	if !c.Has("approval:hot-update-14") || !c.Has("approval:dependency-xterm") {
		t.Fatalf("默认待批没有进入通知：%+v", items)
	}
	if got := notifCountKind(items, NotificationKindPlan); got != 3 {
		t.Fatalf("默认计划上次结果通知 = %d，want 3", got)
	}

	// 六类显式本地模拟事件：重复 ID 只保留第一条。
	events := []Notification{
		{ID: "unread:bot-main", Kind: NotificationKindUnread, Title: "Bot 主会话有 2 条未读消息", Body: "新回复已到达", Time: "19:20", Source: NotificationSource{SessionID: SessionBotMain, Detail: "会话未读"}},
		{ID: "approval:custom", Kind: NotificationKindApproval, Title: "待审批：示例", Source: NotificationSource{ApprovalID: "custom", Detail: "审批队列"}},
		{ID: "plan-run:custom", Kind: NotificationKindPlan, Title: "计划已执行 · 示例", Severity: NotificationSeverityOK, Source: NotificationSource{PlanID: "custom", Page: 6}},
		{ID: "result:task-12", Kind: NotificationKindResult, Title: "任务 #12 审查通过", Source: NotificationSource{TaskID: "#12", Page: 11}},
		{ID: "budget:month", Kind: NotificationKindBudget, Title: "本月用量超出预算", Body: "后台执行已暂停", Source: NotificationSource{Page: 15, Detail: "用量与预算"}},
		{ID: "anomaly:custom", Kind: NotificationKindAnomaly, Title: "示例异常", Severity: NotificationSeverityError, Source: NotificationSource{Page: 17}},
	}
	for _, ev := range events {
		if !c.Ingest(ev) {
			t.Fatalf("首次写入事件 %q 失败", ev.ID)
		}
		if c.Ingest(ev) {
			t.Fatalf("重复事件 %q 未被去重", ev.ID)
		}
	}
	counts := c.Counts()
	for _, kind := range []string{
		NotificationKindUnread, NotificationKindApproval, NotificationKindPlan,
		NotificationKindResult, NotificationKindBudget, NotificationKindAnomaly,
	} {
		if counts[kind] == 0 {
			t.Errorf("类别 %s 计数为 0", kind)
		}
	}
	if got := c.Counts()[NotificationKindAnomaly]; got != 1 {
		t.Fatalf("异常计数 = %d，want 1（默认存储与连接正常）", got)
	}
	all := c.List()
	if !notifUnique(all) {
		t.Fatalf("合并通知含重复编号：%+v", all)
	}
	if len(all) != len(items)+len(events) {
		t.Fatalf("通知总数 = %d，want %d", len(all), len(items)+len(events))
	}

	// 真实来源：更新模拟执行失败产生执行结果通知，待批项同步减少。
	d.SetUpdateOutcome(UpdateOutcomeFailure)
	if !d.ResolveApproval(UpdateApprovalID, true) {
		t.Fatal("批准热更新失败")
	}
	flow := d.UpdateFlowState()
	if !d.CompleteUpdateExecution(flow.RequestID) {
		t.Fatal("完成模拟失败执行失败")
	}
	if c.Has("approval:hot-update-14") {
		t.Error("已批准的待批通知仍存在")
	}
	if !c.Has("update:failed:hot-update-14:1:v0.3.16") {
		t.Fatalf("缺少更新失败结果通知：%+v", c.List())
	}
	failed, _ := notifFind(c.List(), "update:failed:hot-update-14:1:v0.3.16")
	if failed.Kind != NotificationKindResult || failed.Severity != NotificationSeverityError {
		t.Errorf("更新失败通知类别/语气 = %s/%s", failed.Kind, failed.Severity)
	}

	// 真实来源：计划模拟执行失败产生计划通知。
	sched := scheduleStoreFor(a)
	plan, err := sched.CreatePlan("失败演练", scheduleKindOnce, "", sched.Now.Add(time.Hour), SessionBotMain, "eng", scheduleOutcomeErr)
	if err != nil {
		t.Fatalf("创建计划失败：%v", err)
	}
	run, ok := sched.RunNow(plan.ID)
	if !ok || run == nil {
		t.Fatal("立即执行计划失败")
	}
	planID := "plan-run:" + run.ID
	planItem, found := notifFind(c.List(), planID)
	if !found {
		t.Fatalf("缺少计划执行通知 %q：%+v", planID, c.List())
	}
	if planItem.Kind != NotificationKindPlan || planItem.Severity != NotificationSeverityError {
		t.Errorf("计划失败通知 = %+v", planItem)
	}
}

func TestNotificationReadBatchSnoozeAndApprovalSync(t *testing.T) {
	a := NewApp()
	c := notificationCenterFor(a)
	d := a.Demo()
	beforeUnread := c.UnreadCount()
	beforePending := c.PendingApprovalCount()
	if beforePending != 2 || beforeUnread < 2 {
		t.Fatalf("初始计数不符：unread=%d pending=%d", beforeUnread, beforePending)
	}

	// 外部审批队列变化后通知列表、类别计数与未读角标同步。
	if !d.ResolveApproval("dependency-xterm", false) {
		t.Fatal("拒绝依赖审批失败")
	}
	if c.PendingApprovalCount() != 1 || c.Summary().PendingApprovals != 1 {
		t.Fatalf("审批队列同步失败：%d / %d", c.PendingApprovalCount(), c.Summary().PendingApprovals)
	}
	if c.Summary().ByKind[NotificationKindApproval] != 1 {
		t.Fatalf("审批类别计数未同步：%d", c.Summary().ByKind[NotificationKindApproval])
	}
	if c.Has("approval:dependency-xterm") {
		t.Error("已拒绝的审批仍在通知列表")
	}
	if c.UnreadCount() != beforeUnread-1 {
		t.Errorf("外部拒绝后未读 = %d，want %d", c.UnreadCount(), beforeUnread-1)
	}

	// 单条已读与批量已读。
	c.Ingest(Notification{ID: "unread:coord", Kind: NotificationKindUnread, Title: "统筹会话有新回复", Body: "本地模拟回复", Source: NotificationSource{SessionID: SessionCoord}})
	c.Ingest(Notification{ID: "budget:test", Kind: NotificationKindBudget, Title: "本月用量已达 80%", Body: "仅本地模拟提醒", Source: NotificationSource{Page: 15}})
	if !c.MarkRead("unread:coord") {
		t.Fatal("单条已读失败")
	}
	if c.MarkRead("unread:coord") {
		t.Error("重复单条已读应返回 false")
	}
	item, _ := notifFind(c.List(), "unread:coord")
	if !item.Read {
		t.Error("单条已读未写入")
	}

	// 稍后提醒不参与未读角标与当前列表，恢复后重新出现。
	unreadBeforeSnooze := c.UnreadCount()
	if !c.Snooze("budget:test") {
		t.Fatal("稍后提醒失败")
	}
	if c.Snooze("budget:test") {
		t.Error("重复稍后应返回 false")
	}
	if c.UnreadCount() != unreadBeforeSnooze-1 {
		t.Errorf("稍后后未读 = %d，want %d", c.UnreadCount(), unreadBeforeSnooze-1)
	}
	for _, n := range c.Active() {
		if n.ID == "budget:test" {
			t.Error("稍后通知仍在当前列表")
		}
	}
	snoozed, ok := notifFind(c.SnoozedList(), "budget:test")
	if !ok || !snoozed.Snoozed {
		t.Fatalf("稍后列表缺少通知：%+v", c.SnoozedList())
	}
	if !c.Restore("budget:test") {
		t.Fatal("恢复提醒失败")
	}
	if c.UnreadCount() != unreadBeforeSnooze {
		t.Errorf("恢复后未读 = %d，want %d", c.UnreadCount(), unreadBeforeSnooze)
	}

	// 全部已读只处理当前未稍后通知，可重复调用。
	c.Snooze("budget:test")
	marked := c.MarkAllRead()
	if marked == 0 {
		t.Fatal("全部已读未处理任何通知")
	}
	if c.UnreadCount() != 0 {
		t.Errorf("全部已读后未读 = %d，want 0", c.UnreadCount())
	}
	if c.MarkAllRead() != 0 {
		t.Error("全部已读重复调用应返回 0")
	}
	if got, _ := notifFind(c.List(), "budget:test"); !got.Snoozed || got.Read {
		t.Errorf("稍后通知不应被全部已读改写：%+v", got)
	}
	if c.Restore("budget:test"); c.UnreadCount() != 1 {
		t.Errorf("恢复稍后未读通知后角标 = %d，want 1", c.UnreadCount())
	}
}

func TestNotificationSnoozeRestoreAndLocateSources(t *testing.T) {
	a := NewApp()
	c := notificationCenterFor(a)
	c.Ingest(Notification{
		ID: "unread:bot", Kind: NotificationKindUnread, Title: "Bot 主会话有新回复",
		Source: NotificationSource{SessionID: SessionBotMain, Detail: "会话未读"},
	})
	c.Ingest(Notification{
		ID: "plan:demo", Kind: NotificationKindPlan, Title: "计划已执行 · 示例",
		Source: NotificationSource{PlanID: "plan-build", Page: 6, Detail: "定时计划"},
	})
	c.Ingest(Notification{
		ID: "result:task-12", Kind: NotificationKindResult, Title: "任务 #12 审查通过",
		Source: NotificationSource{TaskID: "#12", Page: 11, Detail: "任务详情"},
	})
	c.Ingest(Notification{
		ID: "budget:demo", Kind: NotificationKindBudget, Title: "本月用量超出预算",
		Source: NotificationSource{Page: 15, Detail: "用量与预算"},
	})
	c.Ingest(Notification{
		ID: "anomaly:demo", Kind: NotificationKindAnomaly, Title: "示例异常",
		Source: NotificationSource{Page: 17, Detail: "异常恢复"},
	})

	c.Open()
	if !c.IsOpen() {
		t.Fatal("打开通知面板失败")
	}
	if !c.Locate("approval:hot-update-14") {
		t.Fatal("定位审批通知失败")
	}
	if c.IsOpen() {
		t.Error("定位后通知面板应关闭")
	}
	if a.Page() != 14 || a.Demo().Nav != NavUpdate {
		t.Fatalf("审批定位 = page %d nav %q，want 14/%s", a.Page(), a.Demo().Nav, NavUpdate)
	}

	if !c.Locate("unread:bot") {
		t.Fatal("定位会话未读失败")
	}
	if a.Page() != 5 || a.Demo().SessionID != SessionBotMain {
		t.Fatalf("会话定位 = page %d session %q", a.Page(), a.Demo().SessionID)
	}

	if !c.Locate("plan:demo") {
		t.Fatal("定位计划通知失败")
	}
	if a.Page() != 6 || a.Demo().Nav != NavSchedule {
		t.Fatalf("计划定位 = page %d nav %q", a.Page(), a.Demo().Nav)
	}

	if !c.Locate("result:task-12") {
		t.Fatal("定位任务结果失败")
	}
	if a.Page() != 11 || a.Demo().TaskID != "#12" {
		t.Fatalf("任务定位 = page %d task %q", a.Page(), a.Demo().TaskID)
	}

	if !c.Locate("budget:demo") {
		t.Fatal("定位超额通知失败")
	}
	if a.Page() != 15 || a.Demo().Nav != NavSettings {
		t.Fatalf("超额定位 = page %d nav %q", a.Page(), a.Demo().Nav)
	}

	if !c.Locate("anomaly:demo") {
		t.Fatal("定位异常通知失败")
	}
	if a.Page() != 17 {
		t.Fatalf("异常定位 = page %d，want 17", a.Page())
	}

	// 稍后与恢复在真实 App 上同样生效并持久化状态字段。
	if c.Snooze("plan:demo") != true || c.Restore("plan:demo") != true {
		t.Fatal("稍后或恢复失败")
	}
}

func TestNotificationPersistenceResetAndNoSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notifications.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	st1.debounce = time.Hour
	c1 := notificationCenterFor(a1)
	if c1.LoadErr() != nil {
		t.Fatalf("通知扩展注册失败：%v", c1.LoadErr())
	}
	c1.Ingest(Notification{
		ID: "unread:persist", Kind: NotificationKindUnread, Title: "持久化未读示例",
		Body: "只保存本地模拟值", Source: NotificationSource{SessionID: SessionMioMain},
	})
	c1.Ingest(Notification{
		ID: "budget:persist", Kind: NotificationKindBudget, Title: "持久化超额示例",
		Body: "模拟预算提醒", Source: NotificationSource{Page: 15},
	})
	if !c1.MarkRead("unread:persist") || !c1.Snooze("budget:persist") || !c1.MarkRead("approval:hot-update-14") {
		t.Fatal("写入已读或稍后状态失败")
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("保存通知工作台失败：%v", err)
	}
	raw := wsTestReadBytes(t, path)
	var doc workspaceDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("解析工作台文件失败：%v", err)
	}
	if len(doc.Extensions[NotificationExtKey]) == 0 {
		t.Fatal("工作台文件缺少通知扩展")
	}
	extRaw := string(doc.Extensions[NotificationExtKey])
	for _, banned := range []string{"password", "密码", "sudo", "ssh-rsa", "secret", "token="} {
		if strings.Contains(strings.ToLower(extRaw), strings.ToLower(banned)) {
			t.Errorf("通知扩展含敏感样例 %q", banned)
		}
	}
	var snap notificationSnapshot
	if err := json.Unmarshal(doc.Extensions[NotificationExtKey], &snap); err != nil {
		t.Fatalf("解析通知扩展失败：%v", err)
	}
	if len(snap.Events) != 2 || !snap.Marks["unread:persist"].Read || !snap.Marks["budget:persist"].Snoozed || !snap.Marks["approval:hot-update-14"].Read {
		t.Fatalf("通知扩展快照不符：%+v", snap)
	}

	a2 := NewApp()
	st2 := attachWorkspaceStore(a2, path)
	c2 := notificationCenterFor(a2)
	if c2.LoadErr() != nil {
		t.Fatalf("重启加载通知失败：%v", c2.LoadErr())
	}
	if item, ok := notifFind(c2.List(), "unread:persist"); !ok || !item.Read {
		t.Fatalf("重启未恢复已读事件：%+v", item)
	}
	if item, ok := notifFind(c2.List(), "budget:persist"); !ok || !item.Snoozed {
		t.Fatalf("重启未恢复稍后事件：%+v", item)
	}
	if item, ok := notifFind(c2.List(), "approval:hot-update-14"); !ok || !item.Read {
		t.Fatalf("重启未恢复审批已读状态：%+v", item)
	}
	if c2.Ingest(Notification{ID: "unread:persist", Kind: NotificationKindUnread, Title: "重复"}) {
		t.Error("重启后重复事件未被去重")
	}

	// 安全重置清空已读、稍后与显式事件，实时审批与计划回到初始未读。
	if err := a2.ResetWorkspace(); err != nil {
		t.Fatalf("重置工作台失败：%v", err)
	}
	if c2.Has("unread:persist") || c2.Has("budget:persist") {
		t.Fatal("重置后仍保留显式事件")
	}
	if item, _ := notifFind(c2.List(), "approval:hot-update-14"); item.Read {
		t.Errorf("重置后审批仍为已读：%+v", item)
	}
	if c2.PendingApprovalCount() != 2 || c2.UnreadCount() == 0 {
		t.Fatalf("重置后计数不符：pending=%d unread=%d", c2.PendingApprovalCount(), c2.UnreadCount())
	}
	if err := st2.Flush(); err != nil {
		t.Fatalf("重置后保存失败：%v", err)
	}
	doc2 := wsTestReadDoc(t, path)
	if rawExt, ok := doc2.Extensions[NotificationExtKey]; ok {
		var after notificationSnapshot
		if err := json.Unmarshal(rawExt, &after); err != nil {
			t.Fatalf("解析重置后扩展失败：%v", err)
		}
		if len(after.Events) != 0 || len(after.Marks) != 0 {
			t.Errorf("重置后通知扩展不为空：%+v", after)
		}
	}
}

func notifClickScrolled(t *testing.T, tt *ui.Tester, label string, width, height float32) error {
	t.Helper()
	var err error
	for i := 0; i < 30; i++ {
		tt.Frame()
		if err = tt.Click(label); err == nil {
			tt.Frame()
			return nil
		}
		tt.Scroll(ui.Point{X: width - 36, Y: height / 2}, 0, 140)
	}
	return err
}

func TestNotificationPanelEntryAndInteractions(t *testing.T) {
	a := NewApp()
	c := notificationCenterFor(a)
	c.Ingest(Notification{
		ID: "unread:panel", Kind: NotificationKindUnread, Title: "Bot 主会话有 2 条未读消息",
		Body: "本地模拟回复已到达", Time: "19:20",
		Source: NotificationSource{SessionID: SessionBotMain, Detail: "会话未读"},
	})
	c.Ingest(Notification{
		ID: "budget:panel", Kind: NotificationKindBudget, Title: "本月用量超出预算",
		Body: "后台执行已暂停，等待人工解除", Time: "19:25",
		Source: NotificationSource{Page: 15, Detail: "用量与预算"},
	})
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("点击通知入口失败：%v", err)
	}
	tt.Frame()
	if !c.IsOpen() {
		t.Fatal("点击通知入口未打开面板")
	}
	for _, want := range []string{
		"通知中心", "全部已读", "会话未读", "审批", "计划", "执行结果", "超额", "异常",
		"仅本地模拟，不发送系统通知", "Bot 主会话有 2 条未读消息", "待审批：正式环境热更新",
		"待审批：新增独立终端依赖包", "本月用量超出预算",
	} {
		if !tt.HasText(want) {
			t.Errorf("通知面板缺少 %q；texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)

	if err := tt.Click("标为已读：Bot 主会话有 2 条未读消息"); err != nil {
		t.Fatalf("单条已读失败：%v", err)
	}
	tt.Frame()
	if item, _ := notifFind(c.List(), "unread:panel"); !item.Read {
		t.Error("界面单条已读未同步到状态")
	}
	if err := tt.Click("稍后提醒：" + "待审批：正式环境热更新"); err != nil {
		t.Fatalf("稍后提醒失败：%v", err)
	}
	tt.Frame()
	if item, _ := notifFind(c.List(), "approval:hot-update-14"); !item.Snoozed {
		t.Error("界面稍后未同步到状态")
	}
	if !tt.HasText("稍后提醒（1）") {
		t.Errorf("面板缺少稍后分组：%q", tt.Texts())
	}
	if err := notifClickScrolled(t, tt, "恢复提醒：待审批：正式环境热更新", 1440, 900); err != nil {
		t.Fatalf("恢复提醒失败：%v", err)
	}
	tt.Frame()
	if item, _ := notifFind(c.List(), "approval:hot-update-14"); item.Snoozed {
		t.Error("界面恢复提醒未同步到状态")
	}

	if err := tt.Click("全部已读"); err != nil {
		t.Fatalf("全部已读失败：%v", err)
	}
	tt.Frame()
	if c.UnreadCount() != 0 {
		t.Errorf("界面全部已读后未读 = %d", c.UnreadCount())
	}
	if !tt.HasText("未读 0") {
		t.Errorf("面板未读计数未刷新：%q", tt.Texts())
	}

	// 定位来源：关闭面板并进入 Bot 主会话。
	if err := tt.Click("定位来源：Bot 主会话有 2 条未读消息"); err != nil {
		t.Fatalf("定位来源失败：%v", err)
	}
	tt.Frame()
	if c.IsOpen() || a.Page() != 5 || a.Demo().SessionID != SessionBotMain {
		t.Fatalf("定位后状态 = open:%v page:%d session:%q", c.IsOpen(), a.Page(), a.Demo().SessionID)
	}
	checkViewClean(t, tt)

	// 窄窗仍有通知入口并可打开面板。
	aNarrow := NewApp()
	tn := testerFor(t, aNarrow, 390, 796)
	tn.Frame()
	if err := tn.Click("通知"); err != nil {
		t.Fatalf("窄窗通知入口不可点：%v", err)
	}
	tn.Frame()
	if !notificationCenterFor(aNarrow).IsOpen() || !tn.HasText("通知中心") {
		t.Fatal("窄窗通知面板未打开")
	}
	if err := tn.Click("关闭通知"); err != nil {
		t.Fatalf("窄窗关闭通知失败：%v", err)
	}
	tn.Frame()
	if notificationCenterFor(aNarrow).IsOpen() {
		t.Fatal("窄窗关闭通知后面板仍打开")
	}
	checkViewClean(t, tn)

	// 设置页标题栏也保留同一入口。
	aSet := NewApp()
	aSet.GoTo(7)
	ts := testerFor(t, aSet, 1440, 900)
	ts.Frame()
	if err := ts.Click("通知"); err != nil {
		t.Fatalf("设置页通知入口不可点：%v", err)
	}
	ts.Frame()
	if !ts.HasText("通知中心") {
		t.Fatal("设置页未打开通知面板")
	}
	checkViewClean(t, ts)
}
