package main

// 通知中心（#148）：汇总会话未读、审批、计划、执行结果、超额与异常。
//
// 本文件只处理本地模拟通知，不发送真实系统通知，不连接模型、终端、文件、
// 网络或后端。通知有两个来源：
//   - 实时派生：从当前 Demo 的待批审批、更新模拟执行结果、定时计划结果、
//     会话未读（#139）、聊天交办任务回报（#140）、用量预算提醒与暂停解除
//     （#143）、共享模拟连接与本地存储状态读取，不复制业务数据；
//   - 显式事件：后续模块或本单测试用 Ingest 写入带稳定去重键的本地模拟事件。
//
// 所有通知用稳定编号去重，单条已读、全部已读、稍后提醒与恢复只改本机演示
// 扩展状态（Key "notifications"）。审批通知直接取自待批队列，站长在任意页
// 批准或拒绝后立即消失，面板计数始终与待批队列一致。稍后的通知不参与未读
// 角标，恢复后重新计入。定位来源复用统一会话与页面入口，不写死页码身份。
// 只保存本地模拟值，不保存凭据或终端输入。

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	notificationLocalKey      = "notifications.store"
	NotificationExtKey        = "notifications"
	notificationSchemaVersion = 1

	// 六类通知。
	NotificationKindUnread   = "unread"
	NotificationKindApproval = "approval"
	NotificationKindPlan     = "plan"
	NotificationKindResult   = "result"
	NotificationKindBudget   = "budget"
	NotificationKindAnomaly  = "anomaly"

	// 通知语气，对应 kitTone 语义色与条目圆点。
	NotificationSeverityInfo  = "info"
	NotificationSeverityOK    = "ok"
	NotificationSeverityWarn  = "warn"
	NotificationSeverityError = "error"
)

// NotificationSource 记录定位来源所需的最小标识。只保存本地模拟编号。
type NotificationSource struct {
	Page       int    `json:"page,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	TaskID     string `json:"taskId,omitempty"`
	ApprovalID string `json:"approvalId,omitempty"`
	PlanID     string `json:"planId,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// Notification 是一条本地模拟通知。ID 是稳定去重键，同一 ID 只出现一次。
type Notification struct {
	ID       string             `json:"id"`
	Kind     string             `json:"kind"`
	Severity string             `json:"severity,omitempty"`
	Title    string             `json:"title"`
	Body     string             `json:"body,omitempty"`
	Time     string             `json:"time,omitempty"`
	Read     bool               `json:"read,omitempty"`
	Snoozed  bool               `json:"snoozed,omitempty"`
	Order    int                `json:"order,omitempty"`
	Source   NotificationSource `json:"source,omitempty"`
}

// NotificationSummary 是通知面板与角标共用的计数快照。
type NotificationSummary struct {
	Total            int
	Unread           int
	Snoozed          int
	PendingApprovals int
	ByKind           map[string]int
}

type notificationMark struct {
	Read    bool `json:"read,omitempty"`
	Snoozed bool `json:"snoozed,omitempty"`
}

type notificationSnapshot struct {
	Version   int                         `json:"version"`
	NextOrder int                         `json:"nextOrder,omitempty"`
	Events    []*Notification             `json:"events,omitempty"`
	Marks     map[string]notificationMark `json:"marks,omitempty"`
}

// NotificationCenter 是一个 App 内唯一的通知中心状态。
type NotificationCenter struct {
	app     *App
	version *ui.Signal[uint64]
	open    *ui.Signal[bool]

	NextOrder int
	events    []*Notification
	marks     map[string]notificationMark

	loadErr      error
	initializing bool
}

// notificationCenterFor 返回当前 App 的通知中心；首次调用时创建并注册一次
// 工作台扩展，不在每次绘制时重复注册。
func notificationCenterFor(a *App) *NotificationCenter {
	if a == nil {
		return newNotificationCenter(nil)
	}
	if c, ok := a.Local(notificationLocalKey, func() any { return newNotificationCenter(a) }).(*NotificationCenter); ok && c != nil {
		return c
	}
	return newNotificationCenter(a)
}

func newNotificationCenter(a *App) *NotificationCenter {
	c := &NotificationCenter{
		app:     a,
		version: ui.NewSignal(uint64(0)),
		open:    ui.NewSignal(false),
		marks:   map[string]notificationMark{},
	}
	c.initializing = true
	if a != nil {
		err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: NotificationExtKey,
			Save: func() (any, error) {
				return c.snapshot(), nil
			},
			Load: func(raw json.RawMessage) error {
				return c.restore(raw)
			},
			Reset: func() {
				c.resetDefaults()
			},
		})
		if err != nil {
			c.loadErr = err
		}
	}
	c.initializing = false
	return c
}

// Version 是通知状态版本信号，界面绑定读取它即可跟随已读、稍后与去重状态。
func (c *NotificationCenter) Version() *ui.Signal[uint64] {
	if c == nil || c.version == nil {
		return ui.NewSignal(uint64(0))
	}
	return c.version
}

// OpenSignal 是通知面板开关信号。
func (c *NotificationCenter) OpenSignal() *ui.Signal[bool] {
	if c == nil || c.open == nil {
		return ui.NewSignal(false)
	}
	return c.open
}

// LoadErr 返回扩展注册或加载错误，正常为空。
func (c *NotificationCenter) LoadErr() error {
	if c == nil {
		return nil
	}
	return c.loadErr
}

func (c *NotificationCenter) bump() {
	if c != nil && c.version != nil {
		c.version.Set(c.version.Peek() + 1)
	}
}

func (c *NotificationCenter) touch() {
	if c == nil || c.initializing || c.app == nil {
		return
	}
	_ = c.app.WorkspaceStore().Touch()
}

func (c *NotificationCenter) publish(touch bool) {
	c.bump()
	if touch {
		c.touch()
	}
}

// Open 打开通知面板。
func (c *NotificationCenter) Open() {
	if c == nil || c.open == nil {
		return
	}
	c.open.Set(true)
}

// Close 关闭通知面板。
func (c *NotificationCenter) Close() {
	if c == nil || c.open == nil {
		return
	}
	c.open.Set(false)
}

// ToggleOpen 切换通知面板；关闭不会改变通知状态。
func (c *NotificationCenter) ToggleOpen() {
	if c == nil || c.open == nil {
		return
	}
	c.open.Set(!c.open.Peek())
}

// IsOpen 报告通知面板当前是否打开。
func (c *NotificationCenter) IsOpen() bool {
	if c == nil || c.open == nil {
		return false
	}
	return c.open.Peek()
}

func notificationValidKind(kind string) bool {
	switch kind {
	case NotificationKindUnread, NotificationKindApproval, NotificationKindPlan,
		NotificationKindResult, NotificationKindBudget, NotificationKindAnomaly:
		return true
	}
	return false
}

func notificationNormalizeSeverity(kind, severity string) string {
	severity = strings.TrimSpace(severity)
	switch severity {
	case NotificationSeverityInfo, NotificationSeverityOK, NotificationSeverityWarn, NotificationSeverityError:
		return severity
	}
	switch kind {
	case NotificationKindApproval, NotificationKindBudget:
		return NotificationSeverityWarn
	case NotificationKindAnomaly:
		return NotificationSeverityError
	case NotificationKindResult:
		return NotificationSeverityOK
	default:
		return NotificationSeverityInfo
	}
}

func notificationNormalize(n Notification) Notification {
	n.ID = strings.TrimSpace(n.ID)
	n.Kind = strings.TrimSpace(n.Kind)
	n.Title = strings.TrimSpace(n.Title)
	n.Body = strings.TrimSpace(n.Body)
	n.Time = strings.TrimSpace(n.Time)
	n.Severity = notificationNormalizeSeverity(n.Kind, n.Severity)
	n.Source.SessionID = strings.TrimSpace(n.Source.SessionID)
	n.Source.TaskID = strings.TrimSpace(n.Source.TaskID)
	n.Source.ApprovalID = strings.TrimSpace(n.Source.ApprovalID)
	n.Source.PlanID = strings.TrimSpace(n.Source.PlanID)
	n.Source.Detail = strings.TrimSpace(n.Source.Detail)
	return n
}

func notificationKindRank(kind string) int {
	switch kind {
	case NotificationKindUnread:
		return 0
	case NotificationKindApproval:
		return 1
	case NotificationKindResult:
		return 2
	case NotificationKindPlan:
		return 3
	case NotificationKindBudget:
		return 4
	case NotificationKindAnomaly:
		return 5
	}
	return 6
}

// Ingest 写入一条本地模拟通知事件。ID 为稳定去重键：已存在同 ID 的事件或
// 实时通知时返回 false，不改变状态也不落盘。
func (c *NotificationCenter) Ingest(n Notification) bool {
	if c == nil {
		return false
	}
	n = notificationNormalize(n)
	if n.ID == "" || n.Title == "" || !notificationValidKind(n.Kind) {
		return false
	}
	if c.hasID(n.ID) {
		return false
	}
	c.NextOrder++
	n.Order = c.NextOrder
	n.Read = false
	n.Snoozed = false
	cp := n
	c.events = append(c.events, &cp)
	c.publish(true)
	return true
}

func (c *NotificationCenter) hasID(id string) bool {
	for _, ev := range c.events {
		if ev != nil && ev.ID == id {
			return true
		}
	}
	for _, item := range c.rawLiveItems() {
		if item.ID == id {
			return true
		}
	}
	return false
}

// rawLiveItems 从当前本地演示状态派生实时通知，不修改任何信号或存储。
func (c *NotificationCenter) rawLiveItems() []Notification {
	if c == nil || c.app == nil {
		return nil
	}
	a := c.app
	d := a.Demo()
	if d == nil {
		return nil
	}
	var items []Notification
	if pending := d.PendingApprovals(); len(pending) > 0 {
		for _, ap := range pending {
			if ap == nil || ap.ID == "" {
				continue
			}
			title := strings.TrimSpace(ap.Title)
			if title == "" {
				title = strings.TrimSpace(ap.ChatTitle)
			}
			if title == "" {
				title = "待批事项"
			}
			body := strings.TrimSpace(ap.Summary)
			if body == "" {
				body = strings.TrimSpace(ap.Detail)
			}
			if body == "" && strings.TrimSpace(ap.RequestedBy) != "" {
				body = ap.RequestedBy + " 请求确认"
			}
			items = append(items, Notification{
				ID:       "approval:" + ap.ID,
				Kind:     NotificationKindApproval,
				Severity: NotificationSeverityWarn,
				Title:    "待审批：" + title,
				Body:     body,
				Time:     ap.Time,
				Source: NotificationSource{
					Page:       14,
					ApprovalID: ap.ID,
					TaskID:     ap.TaskID,
					Detail:     "审批队列",
				},
			})
		}
	}

	items = append(items, notificationUnreadItems(a, d)...)
	items = append(items, notificationTaskResultItems(a, d)...)
	items = append(items, notificationBudgetItems(d)...)

	flow := d.UpdateFlowState()
	if n, ok := notificationUpdateFlowItem(d, flow); ok {
		items = append(items, n)
	}

	items = append(items, notificationScheduleItems(a)...)

	if conn := connectionStoreFor(a); conn != nil && conn.State != connectionOnline {
		title := "模拟连接已断开"
		body := "所有模拟会话暂停发送，草稿与附件已保留，可在顶栏重连。"
		if conn.State == connectionFailed {
			title = "模拟重连失败"
			body = "本机桥接仍不可达，草稿与附件已保留，可重试重连。"
		}
		items = append(items, Notification{
			ID:       "anomaly:connection:" + conn.State,
			Kind:     NotificationKindAnomaly,
			Severity: NotificationSeverityError,
			Title:    title,
			Body:     body,
			Time:     "刚刚",
			Source: NotificationSource{
				Page:   17,
				Detail: "模拟连接",
			},
		})
	}

	status := a.WorkspaceStore().Status()
	if status.ReadOnly || strings.TrimSpace(status.LastError) != "" {
		body := adminFriendlyStorageError(status.LastError)
		if body == "" {
			body = "本地演示存储处于只读诊断状态，等待备份并重置。"
		}
		items = append(items, Notification{
			ID:       "anomaly:storage",
			Kind:     NotificationKindAnomaly,
			Severity: NotificationSeverityError,
			Title:    "本地演示存储异常",
			Body:     body,
			Time:     "刚刚",
			Source: NotificationSource{
				Page:   ownerPage,
				Detail: "本地演示存储",
			},
		})
	}
	return items
}

// notificationUnreadItems 从 #139 的共享会话工作区读取未读计数，每个会话聚合
// 为一条通知，使用稳定会话编号去重。
func notificationUnreadItems(a *App, d *Demo) []Notification {
	if a == nil || d == nil {
		return nil
	}
	w := sessionWorkspaceFor(a)
	if w == nil {
		return nil
	}
	var items []Notification
	for _, sess := range d.Sessions {
		if sess == nil || sess.ID == "" {
			continue
		}
		if sess.Archived || sessionProjectArchived(d, sess) {
			continue
		}
		count := w.Unread(sess.ID)
		if count <= 0 {
			continue
		}
		name := strings.TrimSpace(sess.Title)
		if name == "" {
			if c := d.Contact(sess.ContactID); c != nil {
				name = strings.TrimSpace(c.Name)
			}
		}
		if name == "" {
			name = "会话"
		}
		timeText := "刚刚"
		if n := len(sess.Messages); n > 0 {
			if last := sess.Messages[n-1]; last != nil && strings.TrimSpace(last.Time) != "" {
				timeText = strings.TrimSpace(last.Time)
			}
		}
		items = append(items, Notification{
			ID:       "unread:" + sess.ID,
			Kind:     NotificationKindUnread,
			Severity: NotificationSeverityInfo,
			Title:    fmt.Sprintf("%s 有 %d 条未读消息", name, count),
			Body:     "打开该会话查看未读回复，标记已读后未读计数同步清零。",
			Time:     timeText,
			Source: NotificationSource{
				SessionID: sess.ID,
				Detail:    "会话未读",
			},
		})
	}
	return items
}

// notificationTaskResultItems 读取 #140 去重后的任务进度回报，把提交审查、
// 待验收、退回返工、验收结案、取消与重新打开转换成任务结果通知。同一条回报
// 使用回报编号去重，即使它投递到多个会话也只通知一次。
func notificationTaskResultItems(a *App, d *Demo) []Notification {
	if a == nil || d == nil {
		return nil
	}
	var items []Notification
	seen := map[string]bool{}
	for _, task := range d.Tasks {
		if task == nil || task.ID == "" {
			continue
		}
		for _, report := range a.TaskReports(task.ID) {
			if report == nil || report.ID == "" || report.TaskID == "" || seen[report.ID] {
				continue
			}
			var kindLabel, severity string
			switch report.Kind {
			case DelegateReportSubmitted:
				kindLabel, severity = "已提交审查", NotificationSeverityInfo
			case DelegateReportAwaitingAcceptance:
				kindLabel, severity = "待验收", NotificationSeverityWarn
			case DelegateReportReturned:
				kindLabel, severity = "被退回返工", NotificationSeverityError
			case DelegateReportAccepted:
				kindLabel, severity = "已验收结案", NotificationSeverityOK
			case DelegateReportCancelled:
				kindLabel, severity = "已取消", NotificationSeverityWarn
			case DelegateReportReopened:
				kindLabel, severity = "已重新打开", NotificationSeverityInfo
			default:
				continue
			}
			seen[report.ID] = true
			title := "任务 " + report.TaskID
			body := strings.TrimSpace(report.Text)
			if progress, ok := a.TaskProgress(report.TaskID); ok {
				if strings.TrimSpace(progress.Title) != "" {
					title += "「" + strings.TrimSpace(progress.Title) + "」"
				}
				if summary := strings.TrimSpace(progress.SummaryText()); summary != "" {
					body = summary
				}
			} else if task.Title != "" {
				title += "「" + strings.TrimSpace(task.Title) + "」"
			}
			items = append(items, Notification{
				ID:       "task-report:" + report.ID,
				Kind:     NotificationKindResult,
				Severity: severity,
				Title:    title + kindLabel,
				Body:     body,
				Time:     report.Time,
				Source: NotificationSource{
					Page:   11,
					TaskID: report.TaskID,
					Detail: "任务进度",
				},
			})
		}
	}
	return items
}

// notificationBudgetItems 从 #143 共享用量账本派生超额与 80% 提醒。月度与
// 任务预算各用稳定编号，人工解除暂停后同一编号更新为已解除状态，不会重复
// 产生未读通知。预算恢复且无生效暂停时通知消失。
func notificationBudgetItems(d *Demo) []Notification {
	if d == nil || d.Usage == nil || d.ModelConfig == nil {
		return nil
	}
	cfg := d.ModelConfig
	month := strings.TrimSpace(d.Usage.Month)
	if month == "" {
		month = UsageDemoMonth
	}
	monthly := d.MonthlyBudgetStatus()
	var items []Notification

	if monthly.State == BudgetStateWarn && cfg.Remind80 {
		items = append(items, Notification{
			ID:       "budget:month:" + month + ":warn",
			Kind:     NotificationKindBudget,
			Severity: NotificationSeverityWarn,
			Title:    fmt.Sprintf("本月用量已达 %d%%", monthly.Percent),
			Body: fmt.Sprintf("已使用 %s / %s tokens，达到 80%% 提醒阈值，可在「设置 → 用量与预算」调整。",
				UsageFormatTokens(monthly.UsedTokens), UsageFormatTokens(monthly.LimitTokens)),
			Time: "最近",
			Source: NotificationSource{
				Page:   15,
				Detail: "用量与预算",
			},
		})
	}

	if monthly.State == BudgetStateExceeded || monthly.Held {
		title := "本月用量超出预算"
		severity := NotificationSeverityError
		body := fmt.Sprintf("已使用 %s / %s tokens（%d%%）。", UsageFormatTokens(monthly.UsedTokens),
			UsageFormatTokens(monthly.LimitTokens), monthly.Percent)
		switch {
		case monthly.Held:
			if monthly.State == BudgetStateExceeded {
				body += "后台执行已暂停，可在「设置 → 用量与预算」解除。"
			} else {
				title = "月度预算暂停仍生效"
				body = "月度预算已调整，但暂停记录仍生效，后台执行已暂停，可在「设置 → 用量与预算」解除。"
			}
		case monthly.State == BudgetStateExceeded && monthly.Released:
			title = "本月用量超出预算 · 已解除暂停"
			severity = NotificationSeverityWarn
			body += "站长已人工解除暂停，后台执行已恢复，用量仍超出模拟预算。"
		case monthly.State == BudgetStateExceeded && !cfg.PauseOverspend:
			body += "当前设置不会暂停后台执行，可在「设置 → 用量与预算」调整。"
		default:
			body += "后台请求将被暂停，可在「设置 → 用量与预算」调整。"
		}
		items = append(items, Notification{
			ID:       "budget:month:" + month + ":over",
			Kind:     NotificationKindBudget,
			Severity: severity,
			Title:    title,
			Body:     body,
			Time:     "最近",
			Source: NotificationSource{
				Page:   15,
				Detail: "用量与预算",
			},
		})
	}

	for _, task := range d.Tasks {
		if task == nil || task.ID == "" {
			continue
		}
		status := d.TaskBudgetStatus(task.ID)
		if status.State != BudgetStateExceeded && !status.Held {
			continue
		}
		name := "任务 " + normalizeTaskID(task.ID)
		if title := strings.TrimSpace(task.Title); title != "" {
			name += "「" + title + "」"
		}
		title := name + " 预算超出上限"
		severity := NotificationSeverityError
		body := fmt.Sprintf("已使用 %s / %s tokens（%d%%）。", UsageFormatTokens(status.UsedTokens),
			UsageFormatTokens(status.LimitTokens), status.Percent)
		switch {
		case status.Held:
			body += "该任务后台执行已暂停，可在「设置 → 用量与预算」解除。"
		case status.State == BudgetStateExceeded && status.Released:
			title = name + " 预算超出上限 · 已解除暂停"
			severity = NotificationSeverityWarn
			body += "站长已人工解除暂停，该任务后台执行已恢复，用量仍超出模拟预算。"
		case status.State == BudgetStateExceeded:
			body += "该任务后台执行将被暂停，可在「设置 → 用量与预算」调整。"
		default:
			body += "该任务后台执行仍受预算暂停记录限制，可在「设置 → 用量与预算」解除。"
		}
		items = append(items, Notification{
			ID:       "budget:task:" + normalizeTaskID(task.ID),
			Kind:     NotificationKindBudget,
			Severity: severity,
			Title:    title,
			Body:     body,
			Time:     "最近",
			Source: NotificationSource{
				Page:   15,
				Detail: "用量与预算",
			},
		})
	}
	return items
}

func notificationUpdateFlowItem(d *Demo, flow UpdateFlow) (Notification, bool) {
	if d == nil {
		return Notification{}, false
	}
	seq := flow.Sequence
	approvalID := strings.TrimSpace(flow.ApprovalID)
	if approvalID == "" {
		approvalID = UpdateApprovalID
	}
	taskID := strings.TrimSpace(flow.TaskID)
	base := Notification{
		Kind:   NotificationKindResult,
		Time:   "刚刚",
		Source: NotificationSource{Page: 14, ApprovalID: approvalID, TaskID: taskID, Detail: "更新与审批"},
	}
	switch flow.Phase {
	case UpdateFlowSucceeded:
		base.ID = fmt.Sprintf("update:success:%s:%d:%s", approvalID, seq, flow.CompletedVersion)
		base.Severity = NotificationSeverityOK
		base.Title = "模拟热更新成功"
		base.Body = fmt.Sprintf("已更新到 %s，%s 可回退（仅本地模拟）。", d.Update.CurrentVersion, flow.BaseVersion)
		return base, true
	case UpdateFlowFailed:
		base.ID = fmt.Sprintf("update:failed:%s:%d:%s", approvalID, seq, flow.BaseVersion)
		base.Severity = NotificationSeverityError
		base.Title = "模拟热更新失败"
		body := "版本保持 " + d.Update.CurrentVersion
		if strings.TrimSpace(flow.LastError) != "" {
			body += " · " + flow.LastError
		}
		base.Body = body
		return base, true
	case UpdateFlowRejected:
		base.ID = fmt.Sprintf("update:rejected:%s:%d", approvalID, seq)
		base.Severity = NotificationSeverityWarn
		base.Title = "热更新审批已拒绝"
		base.Body = "未进入模拟执行，版本保持 " + d.Update.CurrentVersion + "。"
		return base, true
	case UpdateFlowRolledBack:
		ver := flow.RolledBackVersion
		if ver == "" {
			ver = d.Update.CurrentVersion
		}
		base.ID = fmt.Sprintf("update:rollback:%s:%d:%s", approvalID, seq, ver)
		base.Severity = NotificationSeverityInfo
		base.Title = "已回退版本（模拟）"
		base.Body = "当前运行 " + d.Update.CurrentVersion + "，历史快照保留。"
		return base, true
	case UpdateFlowStale:
		base.ID = fmt.Sprintf("update:stale:%s:%d", approvalID, seq)
		base.Kind = NotificationKindAnomaly
		base.Severity = NotificationSeverityWarn
		base.Title = "更新请求已过期"
		body := "版本保持 " + d.Update.CurrentVersion
		if strings.TrimSpace(flow.LastError) != "" {
			body += " · " + flow.LastError
		}
		base.Body = body
		return base, true
	}
	return Notification{}, false
}

func notificationScheduleItems(a *App) []Notification {
	if a == nil {
		return nil
	}
	st := scheduleStoreFor(a)
	if st == nil {
		return nil
	}
	var items []Notification
	plansWithRuns := map[string]bool{}
	for _, run := range st.Runs {
		if run == nil || strings.TrimSpace(run.ID) == "" {
			continue
		}
		plansWithRuns[run.PlanID] = true
		title := strings.TrimSpace(run.PlanTitle)
		if title == "" {
			if p := st.findPlan(run.PlanID); p != nil {
				title = strings.TrimSpace(p.Title)
			}
		}
		if title == "" {
			title = "定时计划"
		}
		severity := NotificationSeverityOK
		body := strings.TrimSpace(run.Note)
		if run.Status == scheduleStatusErr || run.Status == scheduleOutcomeErr {
			severity = NotificationSeverityError
			if body == "" {
				body = scheduleResultErr
			} else if !strings.Contains(body, "失败") {
				body = "失败：" + body
			}
		} else if body == "" {
			body = scheduleResultOK
		}
		items = append(items, Notification{
			ID:       "plan-run:" + run.ID,
			Kind:     NotificationKindPlan,
			Severity: severity,
			Title:    "计划已执行 · " + title,
			Body:     body,
			Time:     notificationFormatTime(run.At),
			Order:    int(run.At.Unix()),
			Source: NotificationSource{
				Page:   6,
				PlanID: run.PlanID,
				Detail: "定时计划",
			},
		})
	}
	for _, p := range st.Plans {
		if p == nil || p.ID == "" || plansWithRuns[p.ID] {
			continue
		}
		if strings.TrimSpace(p.LastStatus) == "" && strings.TrimSpace(p.LastResult) == "" {
			continue
		}
		severity := NotificationSeverityOK
		if p.LastStatus == scheduleStatusErr || p.LastStatus == scheduleOutcomeErr {
			severity = NotificationSeverityError
		}
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = "定时计划"
		}
		body := strings.TrimSpace(p.LastResult)
		if body == "" {
			if severity == NotificationSeverityError {
				body = scheduleResultErr
			} else {
				body = scheduleResultOK
			}
		}
		items = append(items, Notification{
			ID:       fmt.Sprintf("plan-last:%s:%d:%s", p.ID, p.LastAt.UnixNano(), p.LastStatus),
			Kind:     NotificationKindPlan,
			Severity: severity,
			Title:    "计划上次结果 · " + title,
			Body:     body,
			Time:     notificationFormatTime(p.LastAt),
			Order:    int(p.LastAt.Unix()),
			Source: NotificationSource{
				Page:   6,
				PlanID: p.ID,
				Detail: "定时计划",
			},
		})
	}
	return items
}

func notificationFormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("01-02 15:04")
}

func (c *NotificationCenter) rawItems() []Notification {
	items := make([]Notification, 0, len(c.events)+8)
	seen := map[string]bool{}
	add := func(n Notification) {
		n = notificationNormalize(n)
		if n.ID == "" || seen[n.ID] {
			return
		}
		seen[n.ID] = true
		n.Read = false
		n.Snoozed = false
		items = append(items, n)
	}
	for _, n := range c.rawLiveItems() {
		add(n)
	}
	for _, ev := range c.events {
		if ev == nil {
			continue
		}
		add(*ev)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if notificationKindRank(a.Kind) != notificationKindRank(b.Kind) {
			return notificationKindRank(a.Kind) < notificationKindRank(b.Kind)
		}
		if a.Order != b.Order {
			return a.Order > b.Order
		}
		return a.ID < b.ID
	})
	return items
}

// List 返回全部通知（含稍后提醒），已应用已读与稍后状态。
func (c *NotificationCenter) List() []Notification {
	if c == nil {
		return nil
	}
	raw := c.rawItems()
	out := make([]Notification, 0, len(raw))
	for _, n := range raw {
		mark := c.marks[n.ID]
		n.Read = mark.Read
		n.Snoozed = mark.Snoozed
		out = append(out, n)
	}
	return out
}

// Active 返回当前不在稍后提醒中的通知。
func (c *NotificationCenter) Active() []Notification {
	out := make([]Notification, 0)
	for _, n := range c.List() {
		if !n.Snoozed {
			out = append(out, n)
		}
	}
	return out
}

// Snoozed 返回稍后提醒中的通知。
func (c *NotificationCenter) SnoozedList() []Notification {
	out := make([]Notification, 0)
	for _, n := range c.List() {
		if n.Snoozed {
			out = append(out, n)
		}
	}
	return out
}

// Has 报告当前是否存在指定编号的通知。
func (c *NotificationCenter) Has(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	for _, n := range c.List() {
		if n.ID == id {
			return true
		}
	}
	return false
}

func (c *NotificationCenter) find(id string) (Notification, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Notification{}, false
	}
	for _, n := range c.List() {
		if n.ID == id {
			return n, true
		}
	}
	return Notification{}, false
}

// Counts 返回全部通知按类别计数；审批类别直接等于待批队列数量。
func (c *NotificationCenter) Counts() map[string]int {
	counts := map[string]int{
		NotificationKindUnread:   0,
		NotificationKindApproval: 0,
		NotificationKindPlan:     0,
		NotificationKindResult:   0,
		NotificationKindBudget:   0,
		NotificationKindAnomaly:  0,
	}
	if c == nil {
		return counts
	}
	for _, n := range c.List() {
		counts[n.Kind]++
	}
	return counts
}

// UnreadCount 返回未读且未稍后的通知数量，用于通知入口角标。
func (c *NotificationCenter) UnreadCount() int {
	if c == nil {
		return 0
	}
	n := 0
	for _, item := range c.List() {
		if !item.Read && !item.Snoozed {
			n++
		}
	}
	return n
}

// PendingApprovalCount 返回实时待批队列数量。
func (c *NotificationCenter) PendingApprovalCount() int {
	if c == nil || c.app == nil {
		return 0
	}
	d := c.app.Demo()
	if d == nil {
		return 0
	}
	return len(d.PendingApprovals())
}

// Summary 返回通知面板需要的计数汇总。
func (c *NotificationCenter) Summary() NotificationSummary {
	items := c.List()
	s := NotificationSummary{ByKind: c.Counts()}
	for _, item := range items {
		s.Total++
		if item.Snoozed {
			s.Snoozed++
		} else if !item.Read {
			s.Unread++
		}
	}
	s.PendingApprovals = c.PendingApprovalCount()
	return s
}

func (c *NotificationCenter) markChanged(id string, fn func(*notificationMark)) bool {
	if c == nil {
		return false
	}
	if c.marks == nil {
		c.marks = map[string]notificationMark{}
	}
	m := c.marks[id]
	before := m
	fn(&m)
	if m == before {
		return false
	}
	if m.Read || m.Snoozed {
		c.marks[id] = m
	} else {
		delete(c.marks, id)
	}
	return true
}

// MarkRead 把单条通知标为已读。不存在或已读返回 false。
func (c *NotificationCenter) MarkRead(id string) bool {
	n, ok := c.find(id)
	if !ok || n.Read {
		return false
	}
	if !c.markChanged(n.ID, func(m *notificationMark) { m.Read = true }) {
		return false
	}
	c.notifySourceRead(n)
	c.publish(true)
	return true
}

// MarkAllRead 把全部未稍后的未读通知标为已读，返回本次标为已读的条数。
func (c *NotificationCenter) MarkAllRead() int {
	if c == nil {
		return 0
	}
	changed := []Notification{}
	for _, n := range c.List() {
		if n.Read || n.Snoozed {
			continue
		}
		if c.markChanged(n.ID, func(m *notificationMark) { m.Read = true }) {
			changed = append(changed, n)
		}
	}
	if len(changed) == 0 {
		return 0
	}
	for _, n := range changed {
		c.notifySourceRead(n)
	}
	c.publish(true)
	return len(changed)
}

// Snooze 把单条通知放入稍后提醒，不参与未读角标。
func (c *NotificationCenter) Snooze(id string) bool {
	n, ok := c.find(id)
	if !ok || n.Snoozed {
		return false
	}
	if !c.markChanged(n.ID, func(m *notificationMark) { m.Snoozed = true }) {
		return false
	}
	c.publish(true)
	return true
}

// Restore 把稍后提醒中的通知恢复显示。
func (c *NotificationCenter) Restore(id string) bool {
	n, ok := c.find(id)
	if !ok || !n.Snoozed {
		return false
	}
	if !c.markChanged(n.ID, func(m *notificationMark) { m.Snoozed = false }) {
		return false
	}
	c.publish(true)
	return true
}

// hasStoredEvent 报告指定编号是否属于显式写入的事件。
func (c *NotificationCenter) hasStoredEvent(id string) bool {
	if c == nil {
		return false
	}
	for _, ev := range c.events {
		if ev != nil && ev.ID == id {
			return true
		}
	}
	return false
}

// notifySourceRead 把已读同步回来源模块：会话未读通知按 #139 的共享工作区
// 清除对应会话未读计数，后续新回复再次到达时重新成为未读通知。
func (c *NotificationCenter) notifySourceRead(n Notification) {
	if c == nil || c.app == nil {
		return
	}
	if n.Kind == NotificationKindUnread && n.Source.SessionID != "" {
		if w := sessionWorkspaceFor(c.app); w != nil {
			_ = w.ClearUnread(n.Source.SessionID)
		}
		if !c.hasStoredEvent(n.ID) {
			delete(c.marks, n.ID)
		}
	}
}

// Locate 定位通知来源并关闭面板。返回是否成功跳转。
func (c *NotificationCenter) Locate(id string) bool {
	if c == nil || c.app == nil {
		return false
	}
	n, ok := c.find(id)
	if !ok {
		return false
	}
	a := c.app
	src := n.Source
	c.Close()
	if src.ApprovalID != "" && (n.Kind == NotificationKindApproval || n.Kind == NotificationKindResult) {
		if p14FocusApproval(a, src.ApprovalID) {
			return notificationGoPage(a, 14)
		}
		if n.Kind == NotificationKindApproval {
			return false
		}
		return notificationGoPage(a, 14)
	}
	if src.SessionID != "" {
		d := a.Demo()
		if d == nil || d.Session(src.SessionID) == nil {
			return false
		}
		return a.OpenSession(src.SessionID)
	}
	if src.TaskID != "" {
		d := a.Demo()
		if d == nil {
			return false
		}
		taskID := normalizeTaskID(src.TaskID)
		if taskID == "" || d.Task(taskID) == nil {
			return false
		}
		d.OpenTask(taskID)
		if a.Page() != 11 {
			a.GoTo(11)
		}
		return true
	}
	if src.PlanID != "" {
		if !p06FocusPlan(a, src.PlanID) {
			return false
		}
		return notificationGoPage(a, 6)
	}
	if src.Page > 0 {
		return notificationGoPage(a, src.Page)
	}
	return false
}

func notificationGoPage(a *App, page int) bool {
	if a == nil || page <= 0 {
		return false
	}
	if !a.validTarget(page) {
		return false
	}
	if d := a.Demo(); d != nil {
		switch page {
		case 7, 15, 16, ownerPage, prefsPage:
			d.SelectNav(NavSettings)
		case 14:
			d.SelectNav(NavUpdate)
		case 6:
			d.SelectNav(NavSchedule)
		case 13:
			d.SelectNav(NavMemory)
		case 4:
			d.BackToBoard()
		case 11:
			if d.TaskID == "" {
				d.OpenTask("#12")
			}
		}
	}
	if a.Page() != page {
		a.GoTo(page)
	}
	return true
}

// ---------------------------------------------------------------------------
// 工作台扩展持久化

func (c *NotificationCenter) snapshot() any {
	if c == nil {
		return nil
	}
	if len(c.events) == 0 && len(c.marks) == 0 {
		return nil
	}
	snap := notificationSnapshot{
		Version:   notificationSchemaVersion,
		NextOrder: c.NextOrder,
	}
	for _, ev := range c.events {
		if ev == nil {
			continue
		}
		cp := *ev
		cp.Read = false
		cp.Snoozed = false
		snap.Events = append(snap.Events, &cp)
	}
	if len(c.marks) > 0 {
		snap.Marks = map[string]notificationMark{}
		for id, m := range c.marks {
			if id == "" || (!m.Read && !m.Snoozed) {
				continue
			}
			snap.Marks[id] = m
		}
	}
	return snap
}

func (c *NotificationCenter) restore(raw json.RawMessage) error {
	if c == nil {
		return errors.New("通知中心不可用")
	}
	var snap notificationSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return fmt.Errorf("通知扩展格式无效: %w", err)
	}
	if snap.Version != notificationSchemaVersion {
		return fmt.Errorf("通知扩展版本不受支持: %d", snap.Version)
	}
	if snap.NextOrder < 0 {
		return errors.New("通知扩展序号无效")
	}
	events := make([]*Notification, 0, len(snap.Events))
	seen := map[string]bool{}
	maxOrder := 0
	for _, ev := range snap.Events {
		if ev == nil {
			continue
		}
		n := notificationNormalize(*ev)
		if n.ID == "" || n.Title == "" || !notificationValidKind(n.Kind) {
			return fmt.Errorf("通知扩展含无效事件: %q", n.ID)
		}
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		n.Read = false
		n.Snoozed = false
		if n.Order <= 0 {
			maxOrder++
			n.Order = maxOrder
		} else if n.Order > maxOrder {
			maxOrder = n.Order
		}
		cp := n
		events = append(events, &cp)
	}
	marks := map[string]notificationMark{}
	for id, m := range snap.Marks {
		id = strings.TrimSpace(id)
		if id == "" || (!m.Read && !m.Snoozed) {
			continue
		}
		marks[id] = m
	}
	c.events = events
	c.marks = marks
	c.NextOrder = snap.NextOrder
	if maxOrder > c.NextOrder {
		c.NextOrder = maxOrder
	}
	c.publish(false)
	return nil
}

func (c *NotificationCenter) resetDefaults() {
	if c == nil {
		return
	}
	c.events = nil
	c.marks = map[string]notificationMark{}
	c.NextOrder = 0
	c.Close()
	if !c.initializing {
		c.bump()
	}
}
