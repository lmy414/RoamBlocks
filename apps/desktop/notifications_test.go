package main

// #148 通知中心自测。
//
// 覆盖独立事件汇总与去重、单条与批量已读、稍后提醒与恢复、定位来源、
// 审批队列计数同步、工作台扩展持久化与安全重置，以及顶栏入口和面板实操。
// 全部数据都是本地模拟值，不发送系统通知，不连接真实模型、终端、文件或网络。

import (
	"encoding/json"
	"image/png"
	"os"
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

func TestNotificationWiredSessionUnread(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	c := notificationCenterFor(a)
	if err := w.SwitchTab(SessionMioMain); err != nil {
		t.Fatalf("切换到 Mio 主会话失败：%v", err)
	}
	if _, err := w.AppendIncomingReply(SessionBotMain, "后台模拟回复一"); err != nil {
		t.Fatalf("后台模拟回复失败：%v", err)
	}
	if w.Unread(SessionBotMain) != 1 {
		t.Fatalf("会话未读 = %d，want 1", w.Unread(SessionBotMain))
	}
	item, ok := notifFind(c.List(), "unread:"+SessionBotMain)
	if !ok {
		t.Fatalf("未读会话未进入通知：%+v", c.List())
	}
	if item.Kind != NotificationKindUnread || !strings.Contains(item.Title, "1 条未读消息") {
		t.Fatalf("会话未读通知不符：%+v", item)
	}
	if item.Read || item.Snoozed {
		t.Fatalf("新未读通知不应预先已读或稍后：%+v", item)
	}
	if _, err := w.AppendIncomingReply(SessionBotMain, "后台模拟回复二"); err != nil {
		t.Fatalf("第二条后台回复失败：%v", err)
	}
	item, _ = notifFind(c.List(), "unread:"+SessionBotMain)
	if !strings.Contains(item.Title, "2 条未读消息") {
		t.Fatalf("未读计数变化未聚合到同一通知：%+v", item)
	}
	if got := notifCountKind(c.List(), NotificationKindUnread); got != 1 {
		t.Fatalf("同一会话应只保留一条未读汇总通知，got %d", got)
	}

	// 标记已读同步清除 #139 的会话未读，通知随之消失。
	unreadBefore := c.UnreadCount()
	if !c.MarkRead(item.ID) {
		t.Fatal("标记未读通知已读失败")
	}
	if w.Unread(SessionBotMain) != 0 {
		t.Fatalf("已读后会话未读 = %d，want 0", w.Unread(SessionBotMain))
	}
	if c.Has("unread:" + SessionBotMain) {
		t.Error("未读清零后通知仍存在")
	}
	if c.UnreadCount() != unreadBefore-1 {
		t.Errorf("未读角标 = %d，want %d", c.UnreadCount(), unreadBefore-1)
	}

	// 新回复再次到来时重新成为未读通知，而不是沿用旧的已读标记。
	if _, err := w.AppendIncomingReply(SessionBotMain, "新一轮模拟回复"); err != nil {
		t.Fatalf("再次后台回复失败：%v", err)
	}
	again, ok := notifFind(c.List(), "unread:"+SessionBotMain)
	if !ok || again.Read {
		t.Fatalf("新回复未产生新的未读通知：%+v ok=%v", again, ok)
	}

	// 批量已读覆盖多个会话未读。
	if _, err := w.AppendIncomingReply(SessionCoord, "统筹后台回复"); err != nil {
		t.Fatalf("统筹后台回复失败：%v", err)
	}
	if err := w.SwitchTab(SessionDev); err != nil {
		t.Fatalf("切到开发会话失败：%v", err)
	}
	if _, err := w.AppendIncomingReply(SessionBotMain, "第三轮"); err != nil {
		t.Fatalf("追加回复失败：%v", err)
	}
	if w.Unread(SessionCoord) == 0 || w.Unread(SessionBotMain) == 0 {
		t.Fatalf("准备批量未读失败：coord=%d bot=%d", w.Unread(SessionCoord), w.Unread(SessionBotMain))
	}
	if marked := c.MarkAllRead(); marked < 2 {
		t.Fatalf("批量已读条数 = %d，want >=2", marked)
	}
	if w.Unread(SessionCoord) != 0 || w.Unread(SessionBotMain) != 0 {
		t.Fatalf("批量已读后仍残留未读：coord=%d bot=%d", w.Unread(SessionCoord), w.Unread(SessionBotMain))
	}

	// 打开会话入口清除未读时，通知列表与角标同步。
	if err := w.SwitchTab(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AppendIncomingReply(SessionDev, "开发后台回复"); err != nil {
		t.Fatal(err)
	}
	if !c.Has("unread:" + SessionDev) {
		t.Fatal("开发会话未读未进入通知")
	}
	if !a.OpenSession(SessionDev) {
		t.Fatal("打开开发会话失败")
	}
	if w.Unread(SessionDev) != 0 || c.Has("unread:"+SessionDev) {
		t.Fatalf("打开会话后未读未同步：unread=%d has=%v", w.Unread(SessionDev), c.Has("unread:"+SessionDev))
	}
}

func TestNotificationWiredTaskReports(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	s := delegateSceneFor(a)
	c := notificationCenterFor(a)
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID:  SessionMioMain,
		ProjectID:  ContactBotID,
		Text:       "交办：通知联动检查\n- 通过通知测试",
		RequestKey: "notif-task-1",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("显式交办失败：%v res=%+v", err, res)
	}
	taskID := res.Task.ID
	// 只有派单回报时不生成结果通知。
	for _, item := range c.List() {
		if strings.HasPrefix(item.ID, "task-report:") {
			t.Fatalf("派单阶段不应生成任务结果通知：%+v", item)
		}
	}
	if !s.StartDelegatedTask(taskID) || !s.AdvanceDelegatedTask(taskID) {
		t.Fatal("推进交办任务到提交审查失败")
	}
	submitted, ok := notifFind(c.List(), "task-report:"+delegateReportByKind(t, s, taskID, DelegateReportSubmitted, 1).ID)
	if !ok || submitted.Kind != NotificationKindResult || !strings.Contains(submitted.Title, "已提交审查") {
		t.Fatalf("缺少已提交审查通知：%+v ok=%v", submitted, ok)
	}
	if !strings.Contains(submitted.Body, taskID) {
		t.Errorf("任务结果通知正文缺少任务编号：%q", submitted.Body)
	}
	if submitted.Source.TaskID != taskID || submitted.Source.Page != 11 {
		t.Errorf("任务结果通知来源 = %+v", submitted.Source)
	}

	if !s.ReviewDelegatedTaskRound(taskID, 1, true, "检查通过") {
		t.Fatal("审查通过失败")
	}
	awaitReport := delegateReportByKind(t, s, taskID, DelegateReportAwaitingAcceptance, 1)
	awaiting, ok := notifFind(c.List(), "task-report:"+awaitReport.ID)
	if !ok || !strings.Contains(awaiting.Title, "待验收") || awaiting.Severity != NotificationSeverityWarn {
		t.Fatalf("缺少待验收通知：%+v ok=%v", awaiting, ok)
	}
	if d.Task(taskID).Status != TaskAwaitingAcceptance {
		t.Fatalf("任务状态 = %s", d.Task(taskID).Status)
	}

	for i := range d.Task(taskID).Criteria {
		if !d.SetCriterion(taskID, i, true) {
			t.Fatalf("勾选验收标准 %d 失败", i)
		}
	}
	if !s.AcceptDelegatedTask(taskID, "验收通过") {
		t.Fatal("验收结案失败")
	}
	acceptReport := delegateReportByKind(t, s, taskID, DelegateReportAccepted, 1)
	accepted, ok := notifFind(c.List(), "task-report:"+acceptReport.ID)
	if !ok || !strings.Contains(accepted.Title, "已验收结案") || accepted.Severity != NotificationSeverityOK {
		t.Fatalf("缺少验收结案通知：%+v ok=%v", accepted, ok)
	}
	all := c.List()
	if !notifUnique(all) {
		t.Fatalf("任务结果通知存在重复编号：%+v", all)
	}
	if got := notifCountKind(all, NotificationKindResult); got != 3 {
		t.Fatalf("任务结果通知数量 = %d，want 3（提交、待验收、结案）", got)
	}

	// 定位任务结果进入对应任务详情。
	if !c.Locate(accepted.ID) {
		t.Fatal("定位任务结果失败")
	}
	if a.Page() != 11 || d.TaskID != taskID {
		t.Fatalf("定位任务结果 = page %d task %q，want 11/%s", a.Page(), d.TaskID, taskID)
	}
}

func TestNotificationPanelShowsLiveUnreadAndTaskResult(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	s := delegateSceneFor(a)
	if err := w.SwitchTab(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AppendIncomingReply(SessionBotMain, "后台到达的新回复"); err != nil {
		t.Fatal(err)
	}
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Text: "交办：面板任务通知\n- 通过面板检查", RequestKey: "notif-panel-task",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !s.StartDelegatedTask(taskID) || !s.AdvanceDelegatedTask(taskID) || !s.ReviewDelegatedTaskRound(taskID, 1, true, "通过") {
		t.Fatal("推进任务到待验收失败")
	}
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("打开通知面板失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("待验收") || !tt.HasText("有 1 条未读消息") {
		t.Fatalf("面板缺少实时未读或任务结果：%q", tt.Texts())
	}
	if err := tt.Click("标为已读：RoamBlocks 工程 Bot 有 1 条未读消息"); err != nil {
		t.Fatalf("面板标记会话未读失败：%v", err)
	}
	tt.Frame()
	if w.Unread(SessionBotMain) != 0 {
		t.Errorf("面板已读未清除来源未读：%d", w.Unread(SessionBotMain))
	}
	if tt.HasText("有 1 条未读消息") {
		t.Errorf("已读后未读通知仍在面板：%q", tt.Texts())
	}
	if err := tt.Click("定位来源：" + "任务 " + taskID + "「面板任务通知」待验收"); err != nil {
		t.Fatalf("定位待验收通知失败：%v", err)
	}
	tt.Frame()
	if a.Page() != 11 || a.Demo().TaskID != taskID {
		t.Fatalf("定位后页面 = %d task %q，want 11/%s", a.Page(), a.Demo().TaskID, taskID)
	}
	checkViewClean(t, tt)
}

func TestNotificationWiredUsageBudgetAndRelease(t *testing.T) {
	a := NewApp()
	d := a.Demo()
	c := notificationCenterFor(a)
	if notifCountKind(c.List(), NotificationKindBudget) != 0 {
		t.Fatalf("默认预算正常时不应有超额通知：%+v", c.List())
	}

	// 80% 提醒：进入警告区间后产生一条额度提醒，关闭提醒开关后消失。
	if err := d.SetMonthlyBudgetTokens(13_000_000); err != nil {
		t.Fatal(err)
	}
	if st := d.MonthlyBudgetStatus(); st.State != BudgetStateWarn {
		t.Fatalf("月度预算状态 = %+v，want warning", st)
	}
	warnID := "budget:month:" + d.UsageState().Month + ":warn"
	warn, ok := notifFind(c.List(), warnID)
	if !ok || warn.Kind != NotificationKindBudget || warn.Severity != NotificationSeverityWarn {
		t.Fatalf("缺少 80%% 提醒通知：%+v ok=%v", warn, ok)
	}
	if !strings.Contains(warn.Title, "96%") || warn.Source.Page != 15 {
		t.Fatalf("80%% 提醒通知内容不符：%+v", warn)
	}
	cfg := d.ModelConfig
	cfg.Remind80 = false
	d.Touch()
	if c.Has(warnID) {
		t.Error("关闭 80% 提醒后仍显示额度提醒")
	}
	cfg.Remind80 = true
	d.Touch()
	if !c.Has(warnID) {
		t.Error("重新打开 80% 提醒后通知未恢复")
	}

	// 超过月度预算：警告升级为超额通知，未产生暂停前提示后台请求将被暂停。
	if err := d.SetMonthlyBudgetTokens(12_000_000); err != nil {
		t.Fatal(err)
	}
	overID := "budget:month:" + d.UsageState().Month + ":over"
	if c.Has(warnID) {
		t.Error("超额后仍保留 80% 警告通知")
	}
	over, ok := notifFind(c.List(), overID)
	if !ok || over.Severity != NotificationSeverityError || !strings.Contains(over.Title, "超出预算") {
		t.Fatalf("缺少月度超额通知：%+v ok=%v", over, ok)
	}
	if !strings.Contains(over.Body, "后台请求将被暂停") {
		t.Errorf("超额未暂停前文案不符：%q", over.Body)
	}
	if !strings.Contains(over.Body, "设置 → 用量与预算") || strings.Contains(over.Body, "15 页") {
		t.Errorf("超额提醒应指向用户入口而非页码：%q", over.Body)
	}

	// 后台请求触发预算暂停记录，同一编号更新为已暂停。
	if _, dec := d.RecordUsageCall(UsageCall{
		RequestID: "notif:bg:over", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseBackground, Background: true, PromptTokens: 60, CompletionTokens: 6,
	}); dec.Allowed {
		t.Fatal("超额时后台请求应被暂停策略拒绝")
	}
	if !d.MonthlyBudgetStatus().Held {
		t.Fatal("后台请求未产生月度暂停记录")
	}
	over, _ = notifFind(c.List(), overID)
	if !strings.Contains(over.Body, "后台执行已暂停") || !strings.Contains(over.Body, "解除") {
		t.Errorf("暂停后超额通知文案不符：%q", over.Body)
	}
	if !c.MarkRead(overID) {
		t.Fatal("标记超额通知已读失败")
	}

	// 人工解除后同一编号更新为已恢复状态，已读标记保留且不重复成为未读。
	if !d.ReleaseMonthlyBudgetHold() {
		t.Fatal("解除月度预算暂停失败")
	}
	released, ok := notifFind(c.List(), overID)
	if !ok || !released.Read || released.Severity != NotificationSeverityWarn {
		t.Fatalf("解除后通知状态不符：%+v ok=%v", released, ok)
	}
	if !strings.Contains(released.Title, "已解除暂停") || !strings.Contains(released.Body, "后台执行已恢复") {
		t.Fatalf("解除后通知文案不符：%+v", released)
	}
	if notifCountKind(c.List(), NotificationKindBudget) != 1 {
		t.Fatalf("解除后应仍为同一条超额通知：%+v", c.List())
	}
	if c.MarkRead(overID) {
		t.Error("已读的超额通知在解除状态更新后被重复标为未读")
	}

	// 调高预算回到正常区间后，超额通知消失。
	if err := d.SetMonthlyBudgetTokens(30_000_000); err != nil {
		t.Fatal(err)
	}
	if c.Has(overID) || c.Has(warnID) {
		t.Fatalf("预算恢复正常后仍残留通知：%+v", c.List())
	}

	// 任务预算独立于月度预算：超限提醒、暂停、解除与清除覆盖后消失。
	if err := d.SetTaskBudgetTokens("#12", 1_000_000); err != nil {
		t.Fatal(err)
	}
	taskID := "budget:task:#12"
	taskItem, ok := notifFind(c.List(), taskID)
	if !ok || taskItem.Kind != NotificationKindBudget || !strings.Contains(taskItem.Title, "#12") {
		t.Fatalf("缺少任务预算超额通知：%+v ok=%v", taskItem, ok)
	}
	if _, dec := d.RecordUsageCall(UsageCall{
		RequestID: "notif:bg:task", SessionID: SessionDev, ProjectID: ContactBotID,
		TaskID: "#12", Round: 1, Role: RoleExecutor, Phase: UsagePhaseExecution,
		Background: true, PromptTokens: 40, CompletionTokens: 4,
	}); dec.Allowed {
		t.Fatal("任务超限时后台请求应被拒绝")
	}
	taskItem, _ = notifFind(c.List(), taskID)
	if !strings.Contains(taskItem.Body, "该任务后台执行已暂停") {
		t.Fatalf("任务暂停通知文案不符：%q", taskItem.Body)
	}
	if !d.ReleaseTaskBudgetHold("#12") {
		t.Fatal("解除任务预算暂停失败")
	}
	taskItem, _ = notifFind(c.List(), taskID)
	if !strings.Contains(taskItem.Title, "已解除暂停") || !strings.Contains(taskItem.Body, "该任务后台执行已恢复") {
		t.Fatalf("任务解除后通知不符：%+v", taskItem)
	}
	if err := d.ClearTaskBudgetTokens("#12"); err != nil {
		t.Fatal(err)
	}
	if c.Has(taskID) {
		t.Fatal("清除任务预算覆盖后仍残留任务超额通知")
	}
	if !c.Locate(overID) && c.Has(overID) {
		t.Fatal("超额通知定位异常")
	}
}

func TestNotificationCrossRestartDedupesWiredSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wired-notifications.json")
	a1 := NewApp()
	st1 := attachWorkspaceStore(a1, path)
	st1.debounce = time.Hour
	d1 := a1.Demo()
	w1 := sessionWorkspaceFor(a1)
	s1 := delegateSceneFor(a1)
	c1 := notificationCenterFor(a1)
	if c1.LoadErr() != nil {
		t.Fatalf("通知扩展错误：%v", c1.LoadErr())
	}

	if err := w1.SwitchTab(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	if _, err := w1.AppendIncomingReply(SessionBotMain, "重启前未读回复"); err != nil {
		t.Fatal(err)
	}
	res, err := s1.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Text: "交办：重启通知检查\n- 通过重启检查", RequestKey: "notif-restart-1",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !s1.StartDelegatedTask(taskID) || !s1.AdvanceDelegatedTask(taskID) || !s1.ReviewDelegatedTaskRound(taskID, 1, true, "通过") {
		t.Fatal("推进任务到待验收失败")
	}
	if err := d1.SetMonthlyBudgetTokens(13_000_000); err != nil {
		t.Fatal(err)
	}
	beforeIDs := map[string]bool{}
	for _, item := range c1.List() {
		if beforeIDs[item.ID] {
			t.Fatalf("重启前通知重复：%s", item.ID)
		}
		beforeIDs[item.ID] = true
	}
	budgetID := "budget:month:" + d1.UsageState().Month + ":warn"
	if !beforeIDs[budgetID] || !beforeIDs["unread:"+SessionBotMain] {
		t.Fatalf("重启前缺少预算或未读通知：%v", beforeIDs)
	}
	var awaitingID string
	for _, item := range c1.List() {
		if strings.HasPrefix(item.ID, "task-report:") && strings.Contains(item.Title, "待验收") {
			awaitingID = item.ID
		}
	}
	if awaitingID == "" {
		t.Fatalf("重启前缺少任务待验收通知：%v", beforeIDs)
	}
	if !c1.MarkRead(budgetID) || !c1.MarkRead(awaitingID) {
		t.Fatal("标记预算或任务通知已读失败")
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("保存工作台失败：%v", err)
	}

	a2 := NewApp()
	if st2 := attachWorkspaceStore(a2, path); st2.Status().LastError != "" {
		t.Fatalf("重启加载错误：%s", st2.Status().LastError)
	}
	w2 := sessionWorkspaceFor(a2)
	_ = delegateSceneFor(a2)
	c2 := notificationCenterFor(a2)
	if c2.LoadErr() != nil {
		t.Fatalf("重启通知加载错误：%v", c2.LoadErr())
	}
	afterIDs := map[string]bool{}
	for _, item := range c2.List() {
		if afterIDs[item.ID] {
			t.Fatalf("重启后通知重复：%s", item.ID)
		}
		afterIDs[item.ID] = true
	}
	if len(afterIDs) != len(beforeIDs) {
		t.Fatalf("重启前后通知数量不同：%d -> %d", len(beforeIDs), len(afterIDs))
	}
	for id := range beforeIDs {
		if !afterIDs[id] {
			t.Errorf("重启后缺少通知 %s", id)
		}
	}
	if w2.Unread(SessionBotMain) != 1 {
		t.Fatalf("重启后会话未读 = %d，want 1", w2.Unread(SessionBotMain))
	}
	if got, ok := notifFind(c2.List(), budgetID); !ok || !got.Read {
		t.Fatalf("重启后预算通知已读状态丢失：%+v ok=%v", got, ok)
	}
	if got, ok := notifFind(c2.List(), awaitingID); !ok || !got.Read {
		t.Fatalf("重启后任务通知已读状态丢失：%+v ok=%v", got, ok)
	}
	if c2.MarkRead(budgetID) || c2.MarkRead(awaitingID) {
		t.Error("重启后已读通知不应再次变为未读")
	}
	if c2.Ingest(Notification{ID: budgetID, Kind: NotificationKindBudget, Title: "重复"}) {
		t.Error("重启后重复编号事件未被去重")
	}
	// 未读通知仍可正常已读并同步来源。
	if !c2.MarkRead("unread:" + SessionBotMain) {
		t.Fatal("重启后标记未读通知失败")
	}
	if w2.Unread(SessionBotMain) != 0 || c2.Has("unread:"+SessionBotMain) {
		t.Fatal("重启后已读未同步清除来源未读")
	}
}

func TestNotificationTargetDeletionAndNarrowLayout(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	c := notificationCenterFor(a)
	created, err := w.NewSession(ContactBotID, RoleExecutor, "待删除通知会话")
	if err != nil {
		t.Fatalf("新建会话失败：%v", err)
	}
	if err := w.MarkUnread(created.ID); err != nil {
		t.Fatalf("设置未读失败：%v", err)
	}
	if !c.Has("unread:" + created.ID) {
		t.Fatal("新会话未读未进入通知")
	}
	if err := w.DeleteSession(created.ID); err != nil {
		t.Fatalf("删除会话失败：%v", err)
	}
	if c.Has("unread:" + created.ID) {
		t.Fatal("删除会话后未读通知仍存在")
	}
	if c.Locate("unread:" + created.ID) {
		t.Fatal("已删除会话通知不应定位成功")
	}
	// 显式事件指向已删除目标时安全返回 false，不崩溃也不跳到无关任务。
	stale := Notification{
		ID: "task-report:deleted-task", Kind: NotificationKindResult,
		Title: "任务 #999 已验收", Source: NotificationSource{TaskID: "#999", Page: 11},
	}
	if !c.Ingest(stale) {
		t.Fatal("写入过期目标事件失败")
	}
	if c.Locate(stale.ID) {
		t.Fatal("已删除任务目标不应定位成功")
	}
	if a.Page() != 1 {
		t.Errorf("过期目标定位改变了当前页：%d", a.Page())
	}

	// 390 窄窗：入口可见，面板完整留在窗口内，可完成全部已读与关闭。
	aNarrow := NewApp()
	tn := testerFor(t, aNarrow, 390, 796)
	tn.Frame()
	if err := tn.Click("通知"); err != nil {
		t.Fatalf("窄窗通知入口不可点：%v", err)
	}
	tn.Frame()
	info, ok := tn.AccessByRole(ui.RoleDialog, "通知中心")
	if !ok {
		t.Fatal("窄窗未显示通知对话框")
	}
	b := info.Bounds
	if b.X < 0 || b.Y < 0 || b.X+b.W > 390 || b.Y+b.H > 796 || b.W < 320 {
		t.Fatalf("窄窗通知面板越界或过窄：%+v", b)
	}
	if err := tn.Click("全部已读"); err != nil {
		t.Fatalf("窄窗全部已读失败：%v", err)
	}
	tn.Frame()
	if notificationCenterFor(aNarrow).UnreadCount() != 0 {
		t.Errorf("窄窗全部已读后未读 = %d", notificationCenterFor(aNarrow).UnreadCount())
	}
	if err := tn.Click("关闭通知"); err != nil {
		t.Fatalf("窄窗关闭通知失败：%v", err)
	}
	tn.Frame()
	if notificationCenterFor(aNarrow).IsOpen() {
		t.Fatal("窄窗关闭后通知面板仍打开")
	}
	checkViewClean(t, tn)
}

func notifClickPanelScroll(t *testing.T, tt *ui.Tester, label string, width, height float32) error {
	t.Helper()
	var err error
	for i := 0; i < 40; i++ {
		tt.Frame()
		if err = tt.Click(label); err == nil {
			tt.Frame()
			return nil
		}
		tt.Scroll(ui.Point{X: width / 2, Y: height / 2}, 0, 120)
	}
	return err
}

func notifBoundsVisible(b ui.Rect, width, height float32) bool {
	if b.W <= 0 || b.H <= 0 {
		return false
	}
	return b.X >= 0 && b.Y >= 0 && b.X+b.W <= width && b.Y+b.H <= height
}

func TestNotificationLocatePlanUsesStableIDScrollAndSamePage(t *testing.T) {
	// 验收复现路径：390×480 从通知面板定位计划，目标计划必须滚动到可见区，
	// 且实际开关与编辑按钮都可点可见。
	const width, height float32 = 390, 480
	a := NewApp()
	tt := testerFor(t, a, width, height)
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("打开通知失败：%v", err)
	}
	tt.Frame()
	const target = "周报摘要与待验收汇总"
	if err := notifClickPanelScroll(t, tt, "定位来源：计划上次结果 · "+target, width, height); err != nil {
		t.Fatalf("点击计划通知定位失败：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.Page() != 6 || notificationCenterFor(a).IsOpen() {
		t.Fatalf("计划定位后状态 = page %d open %v", a.Page(), notificationCenterFor(a).IsOpen())
	}
	if got := p06StateOf(a).focusPlanID.Peek(); got != "plan-weekly" {
		t.Fatalf("定位计划 ID = %q，want plan-weekly", got)
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, target)
	if !ok || !notifBoundsVisible(sw.Bounds, width, height) {
		t.Fatalf("定位后计划开关不在可见区：%+v ok=%v", sw.Bounds, ok)
	}
	edit, ok := tt.AccessByRole(ui.RoleButton, "编辑："+target)
	if !ok || !notifBoundsVisible(edit.Bounds, width, height) {
		t.Fatalf("定位后计划编辑按钮不在可见区：%+v ok=%v", edit.Bounds, ok)
	}
	checkViewClean(t, tt)

	// 同页定位也滚动到目标，不要求先离开第 6 页。
	b := NewApp()
	b.startAt(6)
	tb := testerFor(t, b, width, height)
	tb.Frame()
	// 先把计划区滚到顶部，再通过通知面板定位最后一项计划。
	if info, ok := tb.AccessNamed("计划与执行记录"); ok {
		tb.Scroll(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0, -2000)
		tb.Frame()
	}
	if err := tb.Click("通知"); err != nil {
		t.Fatalf("同页打开通知失败：%v", err)
	}
	tb.Frame()
	if err := notifClickPanelScroll(t, tb, "定位来源：计划上次结果 · "+target, width, height); err != nil {
		t.Fatalf("同页点击计划定位失败：%v", err)
	}
	tb.Frame()
	tb.Frame()
	if b.Page() != 6 || p06StateOf(b).focusPlanID.Peek() != "plan-weekly" {
		t.Fatalf("同页定位状态 = page %d focus %q", b.Page(), p06StateOf(b).focusPlanID.Peek())
	}
	sw2, ok := tb.AccessByRole(ui.RoleSwitch, target)
	if !ok || !notifBoundsVisible(sw2.Bounds, width, height) {
		t.Fatalf("同页定位后计划开关不在可见区：%+v ok=%v", sw2.Bounds, ok)
	}
	checkViewClean(t, tb)

	// 计划已删除或不存在时定位安全失败，不能误跳到第 6 页。
	c := NewApp()
	tc := testerFor(t, c, 1000, 700)
	tc.Frame()
	cn := notificationCenterFor(c)
	stale := Notification{
		ID: "plan:deleted", Kind: NotificationKindPlan, Title: "计划上次结果 · 已删除计划",
		Source: NotificationSource{PlanID: "deleted-plan", Page: 6, Detail: "定时计划"},
	}
	if !cn.Ingest(stale) {
		t.Fatal("写入已删除计划事件失败")
	}
	if cn.Locate(stale.ID) {
		t.Fatal("已删除计划不应定位成功")
	}
	tc.Frame()
	if c.Page() != 1 {
		t.Fatalf("已删除计划定位改变了页面：%d", c.Page())
	}
	// 已存在计划可定位，且同页再次定位不同计划时更新高亮并滚动。
	d := c.Demo()
	sched := scheduleStoreFor(c)
	other, err := sched.CreatePlan("底部可见计划", scheduleKindOnce, "", sched.Now.Add(2*time.Hour), SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatalf("创建底部计划失败：%v", err)
	}
	_ = d
	loc := Notification{ID: "plan:other", Kind: NotificationKindPlan, Title: "计划已执行 · 底部可见计划", Source: NotificationSource{PlanID: other.ID, Page: 6}}
	if !cn.Ingest(loc) {
		t.Fatal("写入可见计划事件失败")
	}
	if !cn.Locate(loc.ID) {
		t.Fatal("定位新建计划失败")
	}
	tc.Frame()
	tc.Frame()
	if c.Page() != 6 || p06StateOf(c).focusPlanID.Peek() != other.ID {
		t.Fatalf("新建计划定位状态 = page %d focus %q", c.Page(), p06StateOf(c).focusPlanID.Peek())
	}
	if sw, ok := tc.AccessByRole(ui.RoleSwitch, "底部可见计划"); !ok || !notifBoundsVisible(sw.Bounds, 1000, 700) {
		t.Fatalf("新建计划未滚动到可见区：%+v ok=%v", sw.Bounds, ok)
	}
}

func TestNotificationLocateApprovalByID(t *testing.T) {
	const width, height float32 = 390, 480
	a := NewApp()
	tt := testerFor(t, a, width, height)
	tt.Frame()
	if err := tt.Click("通知"); err != nil {
		t.Fatalf("打开通知失败：%v", err)
	}
	tt.Frame()
	if err := tt.Click("定位来源：待审批：新增独立终端依赖包"); err != nil {
		t.Fatalf("点击审批通知定位失败：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.Page() != 14 || a.Demo().Nav != NavUpdate || notificationCenterFor(a).IsOpen() {
		t.Fatalf("审批定位状态 = page %d nav %q open %v", a.Page(), a.Demo().Nav, notificationCenterFor(a).IsOpen())
	}
	if got := p14StateFor(a).focusApprovalID.Peek(); got != "dependency-xterm" {
		t.Fatalf("定位审批 ID = %q，want dependency-xterm", got)
	}
	approve, ok := tt.AccessByRole(ui.RoleButton, "批准 新增独立终端依赖包")
	if !ok || !notifBoundsVisible(approve.Bounds, width, height) {
		t.Fatalf("定位后对应审批按钮不在可见区：%+v ok=%v", approve.Bounds, ok)
	}
	checkViewClean(t, tt)

	// 同页定位另一条审批，高亮 ID 切换且目标可见。
	b := NewApp()
	b.startAt(14)
	tb := testerFor(t, b, width, height)
	tb.Frame()
	cn := notificationCenterFor(b)
	cn.Open()
	tb.Frame()
	if err := notifClickPanelScroll(t, tb, "定位来源：待审批：正式环境热更新", width, height); err != nil {
		t.Fatalf("同页点击热更新审批定位失败：%v", err)
	}
	tb.Frame()
	tb.Frame()
	if b.Page() != 14 || p14StateFor(b).focusApprovalID.Peek() != "hot-update-14" {
		t.Fatalf("同页审批定位状态 = page %d focus %q", b.Page(), p14StateFor(b).focusApprovalID.Peek())
	}
	if btn, ok := tb.AccessByRole(ui.RoleButton, "拒绝 #14 正式环境热更新"); !ok || !notifBoundsVisible(btn.Bounds, width, height) {
		t.Fatalf("同页定位后热更新审批按钮不可见：%+v ok=%v", btn.Bounds, ok)
	}
	checkViewClean(t, tb)

	// 审批不存在时定位失败，不切页也不改高亮。
	c := NewApp()
	tc := testerFor(t, c, 900, 700)
	tc.Frame()
	cc := notificationCenterFor(c)
	stale := Notification{ID: "approval:deleted", Kind: NotificationKindApproval, Title: "待审批：已删除", Source: NotificationSource{ApprovalID: "deleted-approval", Page: 14}}
	if !cc.Ingest(stale) {
		t.Fatal("写入已删除审批事件失败")
	}
	if cc.Locate(stale.ID) {
		t.Fatal("不存在审批不应定位成功")
	}
	if c.Page() != 1 {
		t.Fatalf("不存在审批定位改变了页面：%d", c.Page())
	}
}

func TestNotificationCapture148(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_148"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_148=<path.png> to write the issue 148 screenshot")
	}
	a := NewApp()
	d := a.Demo()
	w := sessionWorkspaceFor(a)
	s := delegateSceneFor(a)
	c := notificationCenterFor(a)
	if err := w.SwitchTab(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AppendIncomingReply(SessionBotMain, "后台模拟回复已到达。"); err != nil {
		t.Fatal(err)
	}
	res, err := s.DelegateChat(DelegateChatRequest{
		SessionID: SessionMioMain, ProjectID: ContactBotID,
		Text: "交办：通知中心面板核对\n- 核对六类通知与定位", RequestKey: "capture-148",
	})
	if err != nil || res == nil || res.Task == nil {
		t.Fatalf("交办失败：%v", err)
	}
	taskID := res.Task.ID
	if !s.StartDelegatedTask(taskID) || !s.AdvanceDelegatedTask(taskID) || !s.ReviewDelegatedTaskRound(taskID, 1, true, "检查通过") {
		t.Fatal("推进任务失败")
	}
	if err := d.SetMonthlyBudgetTokens(12_000_000); err != nil {
		t.Fatal(err)
	}
	if _, dec := d.RecordUsageCall(UsageCall{
		RequestID: "capture:bg:over", SessionID: SessionMioMain, Role: RoleMain,
		Phase: UsagePhaseBackground, Background: true, PromptTokens: 60, CompletionTokens: 6,
	}); dec.Allowed {
		t.Fatal("超额后台请求应被拒绝")
	}
	connectionStoreFor(a).SimulateOffline()
	c.Open()
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{"通知中心", "仅本地模拟，不发送系统通知", "会话未读 1", "审批 2", "计划 3", "执行结果 2", "超额 1", "异常 1"} {
		if !tt.HasText(want) {
			t.Fatalf("截图缺少 %q：%q", want, tt.Texts())
		}
	}
	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("创建截图目录失败：%v", err)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("创建截图文件失败：%v", err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("编码截图失败：%v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("关闭截图文件失败：%v", err)
	}
	checkViewClean(t, tt)
}
