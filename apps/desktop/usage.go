package main

// #143 · 共享的本地模拟用量账本与预算策略。
//
// 本文件只使用合成用量：按会话、项目、任务与轮次记录模型、推理档位、耗时、
// 模拟 Token 和估算费用，不读取真实会话、日志、凭据或网络数据，也不连接
// 真实模型供应商。账本放在 Demo.Usage 导出字段，随工作台演示存储自动保存，
// 重启恢复后同一请求编号不会重复计费；站长重置会恢复默认合成数据。
//
// 预算策略：
//   - 月度预算按当前演示月份汇总，达到 80% 给出提醒（可关闭），超出后按
//     「超额暂停后台巡检」开关决定是否暂停后台执行。
//   - 任务预算覆盖同一任务的全部执行、返工与审查轮次，超出后暂停该任务的
//     后台执行，其他任务不受影响。
//   - 手动请求（Mio 日常对话、手动触发）与后台请求通过 UsageCall.Background
//     区分，超限时手动请求仍可继续，后台请求在真正执行前被拒绝。
//   - 暂停只由对应预算范围记录；人工解除后记录保留，下一次后台执行可以继续。
//   - 模型始终取解析后的指定模型并与目录核对，停用或缺失时明确拒绝，绝不
//     静默切换到其他模型。
//   - 失败请求保留失败记录但不计入 Token、费用和预算；同一请求编号成功重试
//     只计一次，重复成功请求直接忽略。

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
)

const (
	// UsageVersion 是 UsageLedger 的结构版本。
	UsageVersion = 1

	// UsageDemoMonth 是本地演示的默认自然月，与定稿样例保持一致。
	UsageDemoMonth = "2026-12"

	// UsageRemindPercent 是 80% 用量提醒阈值。
	UsageRemindPercent = 80

	// 默认月度预算与单个任务预算（模拟 Token）。
	DefaultMonthlyBudgetTokens int64 = 30_000_000
	DefaultTaskBudgetTokens    int64 = 20_000_000

	// 请求阶段：日常对话、执行、返工、审查、统筹、后台监听与手动触发。
	UsagePhaseChat       = "chat"
	UsagePhaseExecution  = "execution"
	UsagePhaseRework     = "rework"
	UsagePhaseReview     = "review"
	UsagePhasePlanner    = "planner"
	UsagePhaseListener   = "listener"
	UsagePhaseBackground = "background"
	UsagePhaseManual     = "manual"

	// 预算范围与状态。
	BudgetScopeMonth = "month"
	BudgetScopeTask  = "task"

	BudgetStateOK       = "ok"
	BudgetStateWarn     = "warning"
	BudgetStateExceeded = "exceeded"

	// 提醒级别。
	UsageLevelNone  = ""
	UsageLevelWarn  = "warn"
	UsageLevelError = "error"
)

// UsageRecord 是一次本地模拟模型调用的用量记录。Failed 为 true 的记录只
// 用于去重与失败追溯，不计入汇总或预算。
type UsageRecord struct {
	RequestID        string `json:"requestId"`
	Month            string `json:"month,omitempty"`
	SessionID        string `json:"sessionId,omitempty"`
	ProjectID        string `json:"projectId,omitempty"`
	TaskID           string `json:"taskId,omitempty"`
	Round            int    `json:"round,omitempty"`
	Role             string `json:"role,omitempty"`
	Phase            string `json:"phase,omitempty"`
	Model            string `json:"model"`
	Effort           string `json:"effort,omitempty"`
	DurationMs       int    `json:"durationMs,omitempty"`
	PromptTokens     int64  `json:"promptTokens,omitempty"`
	CompletionTokens int64  `json:"completionTokens,omitempty"`
	TotalTokens      int64  `json:"totalTokens,omitempty"`
	CostMicros       int64  `json:"costMicros,omitempty"`
	Estimated        bool   `json:"estimated,omitempty"`
	Failed           bool   `json:"failed,omitempty"`
	FailureReason    string `json:"failureReason,omitempty"`
	Background       bool   `json:"background,omitempty"`
	Manual           bool   `json:"manual,omitempty"`
	Verdict          string `json:"verdict,omitempty"`
	Order            int    `json:"order,omitempty"`
}

// BudgetHold 是某个预算范围的暂停记录。Active 时阻止对应范围的后台请求；
// Released 表示站长已人工解除暂停，后续后台请求可以继续执行，记录仍保留。
type BudgetHold struct {
	Scope       string `json:"scope"`
	Key         string `json:"key,omitempty"`
	Reason      string `json:"reason"`
	LimitTokens int64  `json:"limitTokens"`
	UsedTokens  int64  `json:"usedTokens"`
	RequestID   string `json:"requestId,omitempty"`
	Active      bool   `json:"active"`
	Released    bool   `json:"released,omitempty"`
	ReleasedBy  string `json:"releasedBy,omitempty"`
}

// UsageLedger 是挂在 Demo.Usage 上的本地用量账本与预算配置。
type UsageLedger struct {
	Version                 int                    `json:"version"`
	Month                   string                 `json:"month,omitempty"`
	MonthlyBudgetTokens     int64                  `json:"monthlyBudgetTokens,omitempty"`
	DefaultTaskBudgetTokens int64                  `json:"defaultTaskBudgetTokens,omitempty"`
	TaskBudgets             map[string]int64       `json:"taskBudgets,omitempty"`
	Records                 []*UsageRecord         `json:"records,omitempty"`
	Holds                   map[string]*BudgetHold `json:"holds,omitempty"`
	Order                   int                    `json:"order,omitempty"`
}

// UsageSummary 是成功请求的聚合结果，失败与重复请求不计入。
type UsageSummary struct {
	Calls            int      `json:"calls"`
	Attempts         int      `json:"attempts"`
	Failed           int      `json:"failed"`
	ManualCalls      int      `json:"manualCalls"`
	BackgroundCalls  int      `json:"backgroundCalls"`
	PromptTokens     int64    `json:"promptTokens"`
	CompletionTokens int64    `json:"completionTokens"`
	TotalTokens      int64    `json:"totalTokens"`
	DurationMs       int64    `json:"durationMs"`
	CostMicros       int64    `json:"costMicros"`
	Models           []string `json:"models,omitempty"`
	Efforts          []string `json:"efforts,omitempty"`
}

// BudgetStatus 是一个预算范围的当前状态。LimitTokens 为 0 表示不限额。
type BudgetStatus struct {
	Scope           string      `json:"scope"`
	Key             string      `json:"key,omitempty"`
	Label           string      `json:"label,omitempty"`
	LimitTokens     int64       `json:"limitTokens"`
	UsedTokens      int64       `json:"usedTokens"`
	RemainingTokens int64       `json:"remainingTokens"`
	Percent         int         `json:"percent"`
	State           string      `json:"state"`
	Hold            *BudgetHold `json:"hold,omitempty"`
	Held            bool        `json:"held"`
	Released        bool        `json:"released"`
	HoldReason      string      `json:"holdReason,omitempty"`
}

// TaskUsageRound 是一个任务某一轮的用量、返工与审查结论汇总。
type TaskUsageRound struct {
	Round        int            `json:"round"`
	Rework       bool           `json:"rework"`
	ReviewResult string         `json:"reviewResult,omitempty"`
	Records      []*UsageRecord `json:"records,omitempty"`
	Summary      UsageSummary   `json:"summary"`
}

// TaskUsageSummary 是一个任务的用量汇总与逐轮追溯。
type TaskUsageSummary struct {
	TaskID         string           `json:"taskId"`
	TaskTitle      string           `json:"taskTitle,omitempty"`
	Summary        UsageSummary     `json:"summary"`
	Rounds         []TaskUsageRound `json:"rounds,omitempty"`
	ReworkRounds   int              `json:"reworkRounds"`
	ReviewRounds   int              `json:"reviewRounds"`
	ReviewPassed   int              `json:"reviewPassed"`
	ReviewReturned int              `json:"reviewReturned"`
}

// UsageBucket 是会话或项目维度的用量汇总。
type UsageBucket struct {
	Key     string         `json:"key"`
	Label   string         `json:"label"`
	Summary UsageSummary   `json:"summary"`
	Records []*UsageRecord `json:"records,omitempty"`
}

// UsageGateInput 是后台或手动请求准入检查的输入。
type UsageGateInput struct {
	RequestID  string
	SessionID  string
	ProjectID  string
	TaskID     string
	Round      int
	Role       string
	Phase      string
	Model      string
	Effort     string
	Background bool
	Manual     bool
}

// UsageCall 是一次要记入账本的本地模拟请求。Failed 为 true 表示模拟请求
// 失败（例如上游报错），只保留失败记录不计入用量。Background 区分手动与后台。
type UsageCall struct {
	RequestID        string
	SessionID        string
	ProjectID        string
	TaskID           string
	Round            int
	Role             string
	Phase            string
	Model            string
	Effort           string
	Background       bool
	Manual           bool
	Failed           bool
	FailureReason    string
	DurationMs       int
	PromptTokens     int64
	CompletionTokens int64
	Verdict          string
}

// UsageDecision 是准入检查与记账的结果。
type UsageDecision struct {
	Allowed    bool         `json:"allowed"`
	Duplicate  bool         `json:"duplicate"`
	Reason     string       `json:"reason,omitempty"`
	Model      string       `json:"model,omitempty"`
	Effort     string       `json:"effort,omitempty"`
	Role       string       `json:"role,omitempty"`
	Source     string       `json:"source,omitempty"`
	Background bool         `json:"background"`
	Manual     bool         `json:"manual"`
	Reminder   string       `json:"reminder,omitempty"`
	ReminderLv string       `json:"reminderLevel,omitempty"`
	HoldKey    string       `json:"holdKey,omitempty"`
	Monthly    BudgetStatus `json:"monthly"`
	Task       BudgetStatus `json:"task"`
	HasTask    bool         `json:"hasTask"`
}

// UsageReminder 是当前生效的用量提醒（顶栏与设置页共用）。
type UsageReminder struct {
	Text  string
	Level string
}

var _ = sort.SliceStable

// ---------------------------------------------------------------------------
// 默认账本与归一化
// ---------------------------------------------------------------------------

func seedUsageRecords(month string) []*UsageRecord {
	reviewReturn := "return"
	reviewPass := "pass"
	return []*UsageRecord{
		{
			RequestID: "seed:chat:mio-main", Month: month, SessionID: SessionMioMain,
			Role: RoleMain, Phase: UsagePhaseChat, Model: "Claude Sonnet 4", Effort: "medium",
			DurationMs: 1450, PromptTokens: 3_200_000, CompletionTokens: 900_000,
			Manual: true, Estimated: true,
		},
		{
			RequestID: "seed:task:#12:exec:r1", Month: month, SessionID: SessionDev,
			ProjectID: ContactBotID, TaskID: "#12", Round: 1, Role: RoleExecutor,
			Phase: UsagePhaseExecution, Model: "Claude Opus 4", Effort: "high",
			DurationMs: 4200, PromptTokens: 2_500_000, CompletionTokens: 600_000,
			Background: true, Estimated: true,
		},
		{
			RequestID: "seed:task:#12:review:r1", Month: month, SessionID: SessionReview,
			ProjectID: ContactBotID, TaskID: "#12", Round: 1, Role: RoleReviewer,
			Phase: UsagePhaseReview, Model: "GPT-5", Effort: "high",
			DurationMs: 2600, PromptTokens: 1_500_000, CompletionTokens: 300_000,
			Background: true, Estimated: true, Verdict: reviewReturn,
		},
		{
			RequestID: "seed:task:#12:exec:r2", Month: month, SessionID: SessionDev,
			ProjectID: ContactBotID, TaskID: "#12", Round: 2, Role: RoleExecutor,
			Phase: UsagePhaseRework, Model: "Claude Opus 4", Effort: "high",
			DurationMs: 3800, PromptTokens: 2_100_000, CompletionTokens: 500_000,
			Background: true, Estimated: true,
		},
		{
			RequestID: "seed:task:#12:review:r2", Month: month, SessionID: SessionReview,
			ProjectID: ContactBotID, TaskID: "#12", Round: 2, Role: RoleReviewer,
			Phase: UsagePhaseReview, Model: "GPT-5", Effort: "high",
			DurationMs: 2100, PromptTokens: 850_000, CompletionTokens: 150_000,
			Background: true, Estimated: true, Verdict: reviewPass,
		},
	}
}

func defaultUsageLedger() *UsageLedger {
	l := &UsageLedger{
		Version:                 UsageVersion,
		Month:                   UsageDemoMonth,
		MonthlyBudgetTokens:     DefaultMonthlyBudgetTokens,
		DefaultTaskBudgetTokens: DefaultTaskBudgetTokens,
		TaskBudgets:             map[string]int64{},
		Holds:                   map[string]*BudgetHold{},
	}
	for _, rec := range seedUsageRecords(l.Month) {
		l.Records = append(l.Records, rec)
	}
	normalizeUsageLedger(l)
	return l
}

func usageRecordSucceeded(r *UsageRecord) bool {
	return r != nil && !r.Failed
}

func normalizeUsageLedger(l *UsageLedger) {
	if l == nil {
		return
	}
	if l.Version < UsageVersion {
		l.Version = UsageVersion
	}
	if strings.TrimSpace(l.Month) == "" {
		l.Month = UsageDemoMonth
	}
	if l.MonthlyBudgetTokens <= 0 {
		l.MonthlyBudgetTokens = DefaultMonthlyBudgetTokens
	}
	if l.DefaultTaskBudgetTokens <= 0 {
		l.DefaultTaskBudgetTokens = DefaultTaskBudgetTokens
	}
	if l.TaskBudgets == nil {
		l.TaskBudgets = map[string]int64{}
	}
	cleanedBudgets := make(map[string]int64, len(l.TaskBudgets))
	for rawID, limit := range l.TaskBudgets {
		id := normalizeTaskID(rawID)
		if id == "" || limit <= 0 {
			continue
		}
		cleanedBudgets[id] = limit
	}
	l.TaskBudgets = cleanedBudgets

	if l.Holds == nil {
		l.Holds = map[string]*BudgetHold{}
	}
	for key, hold := range l.Holds {
		if hold == nil {
			delete(l.Holds, key)
			continue
		}
		if hold.Scope == "" {
			if strings.HasPrefix(key, BudgetScopeTask+":") {
				hold.Scope = BudgetScopeTask
			} else {
				hold.Scope = BudgetScopeMonth
			}
		}
		if hold.Scope == BudgetScopeTask {
			hold.Key = normalizeTaskID(hold.Key)
		} else {
			hold.Key = ""
		}
		if hold.Released {
			hold.Active = false
		}
		if hold.Active || hold.Released {
			l.Holds[budgetHoldKey(hold.Scope, hold.Key)] = hold
		}
	}

	// 按请求编号去重：成功记录优先于失败记录；重复成功只保留第一条。
	kept := make([]*UsageRecord, 0, len(l.Records))
	index := make(map[string]int, len(l.Records))
	for _, rec := range l.Records {
		if rec == nil {
			continue
		}
		rec.RequestID = strings.TrimSpace(rec.RequestID)
		if rec.RequestID == "" {
			continue
		}
		if rec.Month == "" {
			rec.Month = l.Month
		}
		if rec.Failed {
			rec.PromptTokens = 0
			rec.CompletionTokens = 0
			rec.TotalTokens = 0
			rec.CostMicros = 0
			rec.DurationMs = 0
			rec.Estimated = false
			rec.Verdict = ""
		} else {
			if rec.PromptTokens < 0 {
				rec.PromptTokens = 0
			}
			if rec.CompletionTokens < 0 {
				rec.CompletionTokens = 0
			}
			rec.TotalTokens = rec.PromptTokens + rec.CompletionTokens
			rec.CostMicros = usageCostMicros(rec.Model, rec.PromptTokens, rec.CompletionTokens)
			rec.Estimated = true
			if rec.DurationMs < 0 {
				rec.DurationMs = 0
			}
		}
		if rec.TaskID != "" {
			rec.TaskID = normalizeTaskID(rec.TaskID)
		}
		if rec.Phase == "" {
			rec.Phase = usageDefaultPhase(rec)
		}
		if rec.Role == "" {
			rec.Role = usageDefaultRole(rec.Phase)
		}
		if pos, ok := index[rec.RequestID]; ok {
			prev := kept[pos]
			if usageRecordSucceeded(prev) {
				continue
			}
			if rec.Failed {
				// 重复失败请求保留第一条失败记录。
				continue
			}
			kept[pos] = rec
			continue
		}
		index[rec.RequestID] = len(kept)
		kept = append(kept, rec)
	}
	l.Records = kept
	maxOrder := 0
	for i, rec := range l.Records {
		if rec.Order <= 0 {
			rec.Order = i + 1
		}
		if rec.Order > maxOrder {
			maxOrder = rec.Order
		}
	}
	if l.Order < maxOrder {
		l.Order = maxOrder
	}
}

// ---------------------------------------------------------------------------
// Demo 访问与归一化
// ---------------------------------------------------------------------------

// NormalizeUsageState 补齐旧存档缺失的用量账本并去重，重复调用无副作用。
func (d *Demo) NormalizeUsageState() {
	if d == nil {
		return
	}
	if d.Usage == nil {
		d.Usage = defaultUsageLedger()
		return
	}
	normalizeUsageLedger(d.Usage)
}

func (d *Demo) ensureUsage() *UsageLedger {
	if d == nil {
		return defaultUsageLedger()
	}
	if d.Usage == nil {
		d.NormalizeUsageState()
	}
	return d.Usage
}

// UsageState 返回当前演示状态里的共享用量账本。
func (d *Demo) UsageState() *UsageLedger {
	return d.ensureUsage()
}

func usageRecordCopy(r *UsageRecord) *UsageRecord {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

func (d *Demo) usageRecordsCopy() []*UsageRecord {
	if d == nil {
		return nil
	}
	l := d.ensureUsage()
	out := make([]*UsageRecord, 0, len(l.Records))
	for _, r := range l.Records {
		out = append(out, usageRecordCopy(r))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].RequestID < out[j].RequestID
	})
	return out
}

// UsageRecords 返回全部用量记录副本（包含失败记录），按记录顺序排列。
func (d *Demo) UsageRecords() []*UsageRecord {
	return d.usageRecordsCopy()
}

func usageFilter(records []*UsageRecord, keep func(*UsageRecord) bool) []*UsageRecord {
	out := make([]*UsageRecord, 0, len(records))
	for _, r := range records {
		if r != nil && keep(r) {
			out = append(out, usageRecordCopy(r))
		}
	}
	return out
}

// UsageRecordsForSession 返回某会话的全部用量记录。
func (d *Demo) UsageRecordsForSession(sessionID string) []*UsageRecord {
	return usageFilter(d.usageRecordsCopy(), func(r *UsageRecord) bool { return r.SessionID == sessionID })
}

// UsageRecordsForProject 返回某项目的全部用量记录。
func (d *Demo) UsageRecordsForProject(projectID string) []*UsageRecord {
	return usageFilter(d.usageRecordsCopy(), func(r *UsageRecord) bool { return r.ProjectID == projectID })
}

// UsageRecordsForTask 返回某任务的全部用量记录。
func (d *Demo) UsageRecordsForTask(taskID string) []*UsageRecord {
	id := normalizeTaskID(taskID)
	return usageFilter(d.usageRecordsCopy(), func(r *UsageRecord) bool { return r.TaskID == id })
}

func (d *Demo) usageMonthRecords() []*UsageRecord {
	l := d.ensureUsage()
	return usageFilter(l.Records, func(r *UsageRecord) bool {
		return r.Month == "" || r.Month == l.Month
	})
}

// ---------------------------------------------------------------------------
// 汇总
// ---------------------------------------------------------------------------

func usageAddUnique(list []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return list
	}
	for _, have := range list {
		if have == value {
			return list
		}
	}
	return append(list, value)
}

func usageSummarize(records []*UsageRecord) UsageSummary {
	var sum UsageSummary
	for _, r := range records {
		if r == nil {
			continue
		}
		sum.Attempts++
		if r.Failed {
			sum.Failed++
			continue
		}
		sum.Calls++
		if r.Manual {
			sum.ManualCalls++
		}
		if r.Background {
			sum.BackgroundCalls++
		}
		sum.PromptTokens += r.PromptTokens
		sum.CompletionTokens += r.CompletionTokens
		sum.TotalTokens += r.TotalTokens
		sum.DurationMs += int64(r.DurationMs)
		sum.CostMicros += r.CostMicros
		sum.Models = usageAddUnique(sum.Models, r.Model)
		sum.Efforts = usageAddUnique(sum.Efforts, r.Effort)
	}
	return sum
}

// UsageSummaryForMonth 返回指定月份的用量汇总。
func (d *Demo) UsageSummaryForMonth(month string) UsageSummary {
	month = strings.TrimSpace(month)
	if month == "" {
		month = d.ensureUsage().Month
	}
	return usageSummarize(usageFilter(d.usageRecordsCopy(), func(r *UsageRecord) bool {
		return r.Month == "" || r.Month == month
	}))
}

// UsageMonthlySummary 返回当前演示月份的用量汇总。
func (d *Demo) UsageMonthlySummary() UsageSummary {
	return d.UsageSummaryForMonth(d.ensureUsage().Month)
}

// UsageSummaryForSession 返回某会话的用量汇总。
func (d *Demo) UsageSummaryForSession(sessionID string) UsageSummary {
	return usageSummarize(d.UsageRecordsForSession(sessionID))
}

// UsageSummaryForProject 返回某项目的用量汇总。
func (d *Demo) UsageSummaryForProject(projectID string) UsageSummary {
	return usageSummarize(d.UsageRecordsForProject(projectID))
}

// UsageSummaryForTask 返回某任务的用量汇总。
func (d *Demo) UsageSummaryForTask(taskID string) UsageSummary {
	return usageSummarize(d.UsageRecordsForTask(taskID))
}

// SessionUsageSummaries 返回按会话汇总的用量，按会话首次出现顺序。
func (d *Demo) SessionUsageSummaries() []UsageBucket {
	records := d.usageMonthRecords()
	return usageBuckets(records, func(r *UsageRecord) string { return r.SessionID }, func(id string) string {
		if s := d.Session(id); s != nil && strings.TrimSpace(s.Title) != "" {
			return s.Title
		}
		if id == SessionMioMain {
			if c := d.Contact(ContactMioID); c != nil && strings.TrimSpace(c.Name) != "" {
				return c.Name + " 主对话"
			}
		}
		return id
	})
}

// ProjectUsageSummaries 返回按项目汇总的用量，按首次出现顺序。
func (d *Demo) ProjectUsageSummaries() []UsageBucket {
	records := d.usageMonthRecords()
	return usageBuckets(records, func(r *UsageRecord) string { return r.ProjectID }, func(id string) string {
		if c := d.Contact(id); c != nil && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
		return id
	})
}

func usageBuckets(records []*UsageRecord, keyOf func(*UsageRecord) string, labelOf func(string) string) []UsageBucket {
	index := map[string]int{}
	var out []UsageBucket
	for _, r := range records {
		if r == nil {
			continue
		}
		key := strings.TrimSpace(keyOf(r))
		if key == "" {
			continue
		}
		pos, ok := index[key]
		if !ok {
			pos = len(out)
			index[key] = pos
			out = append(out, UsageBucket{Key: key, Label: labelOf(key)})
		}
		out[pos].Records = append(out[pos].Records, usageRecordCopy(r))
	}
	for i := range out {
		out[i].Summary = usageSummarize(out[i].Records)
	}
	return out
}

// TaskUsageRounds 返回任务按轮次归组的用量记录，返工与审查结论可追溯。
func (d *Demo) TaskUsageRounds(taskID string) []TaskUsageRound {
	id := normalizeTaskID(taskID)
	records := d.UsageRecordsForTask(id)
	return usageRounds(records)
}

func usageRoundOrder(r *UsageRecord) int {
	switch r.Phase {
	case UsagePhaseExecution, UsagePhaseRework:
		return 0
	case UsagePhaseReview:
		return 1
	default:
		return 2
	}
}

func usageRounds(records []*UsageRecord) []TaskUsageRound {
	index := map[int]int{}
	var rounds []TaskUsageRound
	for _, r := range records {
		if r == nil {
			continue
		}
		round := r.Round
		if round < 1 {
			round = 1
		}
		pos, ok := index[round]
		if !ok {
			pos = len(rounds)
			index[round] = pos
			rounds = append(rounds, TaskUsageRound{Round: round})
		}
		rounds[pos].Records = append(rounds[pos].Records, r)
		if r.Phase == UsagePhaseRework {
			rounds[pos].Rework = true
		}
		if r.Phase == UsagePhaseReview && r.Verdict != "" {
			rounds[pos].ReviewResult = r.Verdict
		}
	}
	sort.SliceStable(rounds, func(i, j int) bool { return rounds[i].Round < rounds[j].Round })
	for i := range rounds {
		sort.SliceStable(rounds[i].Records, func(a, b int) bool {
			oa, ob := usageRoundOrder(rounds[i].Records[a]), usageRoundOrder(rounds[i].Records[b])
			if oa != ob {
				return oa < ob
			}
			return rounds[i].Records[a].Order < rounds[i].Records[b].Order
		})
		rounds[i].Summary = usageSummarize(rounds[i].Records)
	}
	return rounds
}

// TaskUsageSummaries 返回有用量记录的任务汇总，按看板任务顺序排列。
func (d *Demo) TaskUsageSummaries() []TaskUsageSummary {
	records := d.usageMonthRecords()
	byTask := map[string][]*UsageRecord{}
	var order []string
	for _, r := range records {
		if r == nil || r.TaskID == "" {
			continue
		}
		id := normalizeTaskID(r.TaskID)
		if _, ok := byTask[id]; !ok {
			order = append(order, id)
		}
		byTask[id] = append(byTask[id], r)
	}
	ordered := make([]string, 0, len(order))
	seenTask := map[string]bool{}
	for _, t := range d.Tasks {
		if t == nil {
			continue
		}
		id := normalizeTaskID(t.ID)
		if _, ok := byTask[id]; ok && !seenTask[id] {
			seenTask[id] = true
			ordered = append(ordered, id)
		}
	}
	for _, id := range order {
		if _, ok := byTask[id]; ok && !seenTask[id] {
			seenTask[id] = true
			ordered = append(ordered, id)
		}
	}
	out := make([]TaskUsageSummary, 0, len(ordered))
	for _, id := range ordered {
		recs := byTask[id]
		item := TaskUsageSummary{
			TaskID:  id,
			Summary: usageSummarize(recs),
			Rounds:  usageRounds(recs),
		}
		if t := d.Task(id); t != nil {
			item.TaskTitle = t.Title
		}
		for _, r := range recs {
			if r == nil || r.Phase != UsagePhaseReview {
				continue
			}
			item.ReviewRounds++
			if r.Verdict == "pass" {
				item.ReviewPassed++
			} else if r.Verdict == "return" {
				item.ReviewReturned++
			}
		}
		for _, rd := range item.Rounds {
			if rd.Rework {
				item.ReworkRounds++
			}
		}
		out = append(out, item)
	}
	return out
}

// UsageTaskSummary 返回单个任务汇总，没有记录时也返回标题和空汇总。
func (d *Demo) UsageTaskSummary(taskID string) TaskUsageSummary {
	id := normalizeTaskID(taskID)
	recs := d.UsageRecordsForTask(id)
	item := TaskUsageSummary{TaskID: id, Summary: usageSummarize(recs), Rounds: usageRounds(recs)}
	if t := d.Task(id); t != nil {
		item.TaskTitle = t.Title
	}
	for _, r := range recs {
		if r == nil || r.Phase != UsagePhaseReview {
			continue
		}
		item.ReviewRounds++
		if r.Verdict == "pass" {
			item.ReviewPassed++
		} else if r.Verdict == "return" {
			item.ReviewReturned++
		}
	}
	for _, rd := range item.Rounds {
		if rd.Rework {
			item.ReworkRounds++
		}
	}
	return item
}

// ---------------------------------------------------------------------------
// 定价与合成用量
// ---------------------------------------------------------------------------

// usageModelRates 返回模型每百万 Token 的输入、输出估算价格（美元 * 1e6 微元）。
// 未知模型按模型名稳定派生一个合成费率，绝不读取网络报价。
func usageModelRates(model string) (inMicrosMillion, outMicrosMillion int64) {
	lower := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(lower, "opus"):
		return 15_000_000, 75_000_000
	case strings.Contains(lower, "sonnet"):
		return 3_000_000, 15_000_000
	case strings.Contains(lower, "haiku"):
		return 800_000, 4_000_000
	case strings.Contains(lower, "gpt-5"):
		return 1_250_000, 10_000_000
	}
	h := usageHash(model)
	in := int64(1+h%5) * 1_000_000
	out := int64(4+h%12) * 1_000_000
	return in, out
}

func usageCostMicros(model string, prompt, completion int64) int64 {
	if prompt <= 0 && completion <= 0 {
		return 0
	}
	inRate, outRate := usageModelRates(model)
	return (prompt*inRate + completion*outRate) / 1_000_000
}

func usageHash(text string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))
	return h.Sum64()
}

func usageEffortScale(effort string) int {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "off":
		return 50
	case "minimal":
		return 60
	case "low":
		return 80
	case "medium":
		return 100
	case "high":
		return 125
	case "xhigh":
		return 150
	case "max":
		return 180
	}
	return 100
}

// usageSyntheticMeter 根据请求编号、阶段、模型与推理档位生成确定性的模拟
// 耗时与 Token，同一请求重试得到相同结果。
func usageSyntheticMeter(call UsageCall, model, effort string) (durationMs int, prompt, completion int64) {
	key := strings.Join([]string{call.RequestID, call.Phase, model, effort, call.TaskID, strconv.Itoa(call.Round)}, "|")
	h := usageHash(key)
	scale := int64(usageEffortScale(effort))
	promptBase := int64(1200 + h%3600)
	completionBase := int64(300 + (h>>17)%900)
	durationBase := int64(600 + (h>>33)%1200)
	switch call.Phase {
	case UsagePhaseReview:
		promptBase = promptBase * 115 / 100
		completionBase = completionBase * 80 / 100
	case UsagePhaseRework:
		promptBase = promptBase * 120 / 100
		completionBase = completionBase * 115 / 100
	case UsagePhaseChat:
		promptBase = promptBase * 70 / 100
		completionBase = completionBase * 90 / 100
	}
	prompt = promptBase * scale / 100
	completion = completionBase * scale / 100
	durationMs = int(durationBase * scale / 100)
	if prompt < 1 {
		prompt = 1
	}
	if completion < 1 {
		completion = 1
	}
	if durationMs < 1 {
		durationMs = 1
	}
	return durationMs, prompt, completion
}

// ---------------------------------------------------------------------------
// 预算配置与状态
// ---------------------------------------------------------------------------

// MonthlyBudgetTokens 返回月度模拟 Token 预算。
func (d *Demo) MonthlyBudgetTokens() int64 {
	return d.ensureUsage().MonthlyBudgetTokens
}

// DefaultTaskBudgetTokens 返回单个任务的默认模拟 Token 预算。
func (d *Demo) DefaultTaskBudgetTokens() int64 {
	return d.ensureUsage().DefaultTaskBudgetTokens
}

// TaskBudgetTokens 返回某任务生效的预算：优先任务单独覆盖，其次默认任务预算。
func (d *Demo) TaskBudgetTokens(taskID string) int64 {
	l := d.ensureUsage()
	id := normalizeTaskID(taskID)
	if id != "" {
		if limit, ok := l.TaskBudgets[id]; ok && limit > 0 {
			return limit
		}
	}
	return l.DefaultTaskBudgetTokens
}

// SetMonthlyBudgetTokens 设置月度预算。调高或清除预算不会自动解除已有暂停。
func (d *Demo) SetMonthlyBudgetTokens(limit int64) error {
	if limit <= 0 {
		return errors.New("月度预算必须大于 0")
	}
	if limit > 1_000_000_000_000 {
		return errors.New("月度预算过大")
	}
	l := d.ensureUsage()
	if l.MonthlyBudgetTokens == limit {
		return nil
	}
	l.MonthlyBudgetTokens = limit
	d.bump()
	return nil
}

// SetDefaultTaskBudgetTokens 设置单个任务的默认预算。
func (d *Demo) SetDefaultTaskBudgetTokens(limit int64) error {
	if limit <= 0 {
		return errors.New("任务预算必须大于 0")
	}
	if limit > 1_000_000_000_000 {
		return errors.New("任务预算过大")
	}
	l := d.ensureUsage()
	if l.DefaultTaskBudgetTokens == limit {
		return nil
	}
	l.DefaultTaskBudgetTokens = limit
	d.bump()
	return nil
}

// SetTaskBudgetTokens 为单个任务设置预算覆盖；limit 为 0 时清除覆盖恢复默认。
func (d *Demo) SetTaskBudgetTokens(taskID string, limit int64) error {
	id := normalizeTaskID(taskID)
	if id == "" {
		return errors.New("任务编号不能为空")
	}
	if limit < 0 {
		return errors.New("任务预算不能为负数")
	}
	if limit > 1_000_000_000_000 {
		return errors.New("任务预算过大")
	}
	l := d.ensureUsage()
	if l.TaskBudgets == nil {
		l.TaskBudgets = map[string]int64{}
	}
	changed := false
	if limit == 0 {
		if _, ok := l.TaskBudgets[id]; ok {
			delete(l.TaskBudgets, id)
			changed = true
		}
	} else if l.TaskBudgets[id] != limit {
		l.TaskBudgets[id] = limit
		changed = true
	}
	if changed {
		d.bump()
	}
	return nil
}

// ClearTaskBudgetTokens 清除某任务的预算覆盖，恢复默认任务预算。
func (d *Demo) ClearTaskBudgetTokens(taskID string) error {
	return d.SetTaskBudgetTokens(taskID, 0)
}

func usageBudgetState(used, limit int64) (int, string) {
	if limit <= 0 {
		return 0, BudgetStateOK
	}
	pct := int(used * 100 / limit)
	if used >= limit {
		return pct, BudgetStateExceeded
	}
	if used*100 >= limit*UsageRemindPercent {
		return pct, BudgetStateWarn
	}
	return pct, BudgetStateOK
}

func budgetHoldKey(scope, key string) string {
	if scope == BudgetScopeTask {
		return scope + ":" + normalizeTaskID(key)
	}
	return scope
}

func copyBudgetHold(h *BudgetHold) *BudgetHold {
	if h == nil {
		return nil
	}
	cp := *h
	return &cp
}

func (d *Demo) budgetStatusFor(scope, key, label string, used, limit int64) BudgetStatus {
	l := d.ensureUsage()
	st := BudgetStatus{
		Scope:       scope,
		Key:         key,
		Label:       label,
		LimitTokens: limit,
		UsedTokens:  used,
	}
	st.Percent, st.State = usageBudgetState(used, limit)
	st.RemainingTokens = limit - used
	if st.RemainingTokens < 0 {
		st.RemainingTokens = 0
	}
	if hold := l.Holds[budgetHoldKey(scope, key)]; hold != nil {
		st.Hold = copyBudgetHold(hold)
		st.Held = hold.Active
		st.Released = hold.Released
		st.HoldReason = hold.Reason
	}
	return st
}

// MonthlyBudgetStatus 返回当前演示月份的预算状态。
func (d *Demo) MonthlyBudgetStatus() BudgetStatus {
	l := d.ensureUsage()
	used := int64(0)
	for _, r := range l.Records {
		if r == nil || r.Failed {
			continue
		}
		if r.Month != "" && r.Month != l.Month {
			continue
		}
		used += r.TotalTokens
	}
	return d.budgetStatusFor(BudgetScopeMonth, l.Month, "月度预算", used, l.MonthlyBudgetTokens)
}

// TaskBudgetStatus 返回指定任务的预算状态。
func (d *Demo) TaskBudgetStatus(taskID string) BudgetStatus {
	id := normalizeTaskID(taskID)
	used := int64(0)
	for _, r := range d.ensureUsage().Records {
		if r == nil || r.Failed || r.TaskID != id {
			continue
		}
		used += r.TotalTokens
	}
	label := "任务预算 " + id
	if t := d.Task(id); t != nil && strings.TrimSpace(t.Title) != "" {
		label = "任务预算 " + id + " · " + t.Title
	}
	return d.budgetStatusFor(BudgetScopeTask, id, label, used, d.TaskBudgetTokens(id))
}

// BudgetHolds 返回全部预算暂停记录副本（含已人工解除的记录）。
func (d *Demo) BudgetHolds() []*BudgetHold {
	l := d.ensureUsage()
	keys := make([]string, 0, len(l.Holds))
	for key := range l.Holds {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]*BudgetHold, 0, len(keys))
	for _, key := range keys {
		if hold := l.Holds[key]; hold != nil {
			out = append(out, copyBudgetHold(hold))
		}
	}
	return out
}

// ActiveBudgetHolds 返回当前仍处于暂停状态的预算记录。
func (d *Demo) ActiveBudgetHolds() []*BudgetHold {
	all := d.BudgetHolds()
	out := make([]*BudgetHold, 0, len(all))
	for _, h := range all {
		if h != nil && h.Active {
			out = append(out, h)
		}
	}
	return out
}

// ReleaseBudgetHold 由站长人工解除指定范围的预算暂停。解除后记录保留，
// 对应范围的后台请求可以继续执行；无效范围返回 false。
func (d *Demo) ReleaseBudgetHold(scope, key string) bool {
	scope = strings.TrimSpace(scope)
	if scope != BudgetScopeMonth && scope != BudgetScopeTask {
		return false
	}
	if scope == BudgetScopeTask {
		key = normalizeTaskID(key)
		if key == "" {
			return false
		}
	} else {
		key = ""
	}
	l := d.ensureUsage()
	hkey := budgetHoldKey(scope, key)
	hold := l.Holds[hkey]
	if hold == nil {
		return false
	}
	if hold.Released {
		return true
	}
	hold.Active = false
	hold.Released = true
	hold.ReleasedBy = "站长"
	d.bump()
	return true
}

// ReleaseMonthlyBudgetHold 人工解除月度预算暂停。
func (d *Demo) ReleaseMonthlyBudgetHold() bool {
	return d.ReleaseBudgetHold(BudgetScopeMonth, "")
}

// ReleaseTaskBudgetHold 人工解除指定任务的预算暂停。
func (d *Demo) ReleaseTaskBudgetHold(taskID string) bool {
	return d.ReleaseBudgetHold(BudgetScopeTask, taskID)
}

// UsageReminder 返回顶栏与设置页当前显示的用量提醒；没有提醒时为空。
func (d *Demo) UsageReminder() UsageReminder {
	cfg := d.ensureModelConfig()
	monthly := d.MonthlyBudgetStatus()
	if monthly.State == BudgetStateExceeded {
		text := fmt.Sprintf("本月用量已超出预算：%s / %s tokens", UsageFormatTokens(monthly.UsedTokens), UsageFormatTokens(monthly.LimitTokens))
		switch {
		case monthly.Held && cfg.PauseOverspend:
			text += "，后台已暂停，等待人工解除"
		case monthly.Released:
			text += "，已人工解除暂停"
		case cfg.PauseOverspend:
			text += "，后台请求将被暂停"
		}
		return UsageReminder{Text: text, Level: UsageLevelError}
	}
	if monthly.State == BudgetStateWarn && cfg.Remind80 {
		return UsageReminder{
			Text: fmt.Sprintf("本月用量已达 %d%%：%s / %s tokens", monthly.Percent,
				UsageFormatTokens(monthly.UsedTokens), UsageFormatTokens(monthly.LimitTokens)),
			Level: UsageLevelWarn,
		}
	}
	for _, hold := range d.ActiveBudgetHolds() {
		if hold.Scope != BudgetScopeTask {
			continue
		}
		text := fmt.Sprintf("任务 %s 预算已超出上限，后台执行已暂停，等待人工解除", hold.Key)
		return UsageReminder{Text: text, Level: UsageLevelError}
	}
	return UsageReminder{}
}

// ---------------------------------------------------------------------------
// 模型解析与准入
// ---------------------------------------------------------------------------

func usageDefaultPhase(rec *UsageRecord) string {
	if rec.Phase != "" {
		return rec.Phase
	}
	if rec.TaskID != "" {
		return UsagePhaseExecution
	}
	if rec.Role == RoleMain || rec.SessionID == SessionMioMain {
		return UsagePhaseChat
	}
	return UsagePhaseBackground
}

func usageDefaultRole(phase string) string {
	switch phase {
	case UsagePhaseChat:
		return RoleMain
	case UsagePhaseExecution, UsagePhaseRework:
		return RoleExecutor
	case UsagePhaseReview:
		return RoleReviewer
	case UsagePhasePlanner:
		return RolePlanner
	case UsagePhaseListener:
		return RoleListener
	}
	return RoleMain
}

func usageResolveTarget(d *Demo, input UsageGateInput) (model, effort, role, source, projectID, sessionID, reason string) {
	role = strings.TrimSpace(input.Role)
	sessionID = strings.TrimSpace(input.SessionID)
	projectID = strings.TrimSpace(input.ProjectID)
	taskID := normalizeTaskID(input.TaskID)
	if taskID != "" {
		if t := d.Task(taskID); t != nil && sessionID == "" {
			sessionID = t.SessionID
			if rec := executionForRead(t); rec != nil && rec.SessionID != "" {
				sessionID = rec.SessionID
			}
		}
	}
	// 显式传入的模型优先；档位与来源从会话/项目/全局解析补齐。
	if input.Model == "" {
		if session := d.Session(sessionID); session != nil {
			if role == "" {
				role = d.SessionRole(sessionID)
			}
			if projectID == "" {
				if c := d.Contact(session.ContactID); c != nil && c.Kind == ContactKindBot && c.Profile != nil {
					projectID = c.ID
				}
			}
			cfg, src := d.ResolveSessionModel(sessionID)
			model = cfg.Model
			effort = cfg.Effort
			source = string(src)
		} else if projectID != "" && d.ProjectProfile(projectID) != nil && role != "" {
			if cfg, ok := d.ProjectRole(projectID, role); ok {
				model = cfg.Model
				effort = cfg.Effort
				if role == RoleExecutor {
					if d.ProjectDefaultModelOverridden(projectID) {
						source = string(ModelSourceProject)
					} else {
						source = string(ModelSourceGlobal)
					}
				} else if d.ProjectRoleOverridden(projectID, role) {
					source = string(ModelSourceProject)
				} else {
					source = string(ModelSourceGlobal)
				}
			}
		} else {
			if role == "" {
				role = RoleMain
			}
			if role == RoleExecutor {
				cfg := d.GlobalDefaultModel()
				model, effort = cfg.Model, cfg.Effort
			} else {
				cfg := d.GlobalRole(role)
				model, effort = cfg.Model, cfg.Effort
			}
			source = string(ModelSourceGlobal)
		}
	}
	if input.Model != "" {
		model = strings.TrimSpace(input.Model)
		source = "explicit"
		if session := d.Session(sessionID); session != nil {
			if role == "" {
				role = d.SessionRole(sessionID)
			}
			cfg, _ := d.ResolveSessionModel(sessionID)
			effort = cfg.Effort
		} else if projectID != "" && d.ProjectProfile(projectID) != nil && role != "" {
			if cfg, ok := d.ProjectRole(projectID, role); ok {
				effort = cfg.Effort
			}
		} else {
			if role == "" {
				role = RoleMain
			}
			if role == RoleExecutor {
				effort = d.GlobalDefaultModel().Effort
			} else {
				effort = d.GlobalRole(role).Effort
			}
		}
	}
	if input.Effort != "" {
		canonical, err := NormalizeEffort(input.Effort)
		if err != nil {
			reason = fmt.Sprintf("不支持的推理档位：%s", input.Effort)
			return
		}
		effort = canonical
	}
	if effort == "" {
		effort = ProjectDefaultEffort
	}
	if strings.TrimSpace(model) == "" {
		reason = "没有可用的指定模型"
		return
	}
	if !d.ModelAvailable(model) {
		if modelExplicitlyDisabled(d.ensureModelConfig(), model) {
			reason = fmt.Sprintf("指定模型已停用：%s，不会自动更换为其他模型", model)
		} else {
			reason = fmt.Sprintf("指定模型不可用：%s，不会自动更换为其他模型", model)
		}
		return
	}
	return
}

func (d *Demo) ensureHold(scope, key, reason, requestID string, limit, used int64) *BudgetHold {
	l := d.ensureUsage()
	hkey := budgetHoldKey(scope, key)
	hold := l.Holds[hkey]
	if hold == nil {
		hold = &BudgetHold{
			Scope:       scope,
			Key:         key,
			Reason:      reason,
			LimitTokens: limit,
			UsedTokens:  used,
			RequestID:   requestID,
			Active:      true,
		}
		l.Holds[hkey] = hold
		return hold
	}
	if hold.Released {
		return hold
	}
	hold.Active = true
	hold.Reason = reason
	hold.LimitTokens = limit
	hold.UsedTokens = used
	hold.RequestID = requestID
	return hold
}

// UsageGate 在发起后台或手动模拟请求前核对模型与预算。Background 为 true 时
// 应用月度与任务预算策略；Background 为 false 的手动请求仍可继续。返回
// Allowed=false 时调用方不得执行，也不得静默切换模型。
func (d *Demo) UsageGate(input UsageGateInput) UsageDecision {
	l := d.ensureUsage()
	cfg := d.ensureModelConfig()
	model, effort, role, source, projectID, sessionID, reason := usageResolveTarget(d, input)
	decision := UsageDecision{
		Model:      model,
		Effort:     effort,
		Role:       role,
		Source:     source,
		Background: input.Background,
		Manual:     input.Manual || !input.Background,
	}
	decision.Monthly = d.MonthlyBudgetStatus()
	if taskID := normalizeTaskID(input.TaskID); taskID != "" {
		decision.Task = d.TaskBudgetStatus(taskID)
		decision.HasTask = true
	}
	if rem := d.UsageReminder(); rem.Text != "" {
		decision.Reminder = rem.Text
		decision.ReminderLv = rem.Level
	}
	if reason != "" {
		decision.Allowed = false
		decision.Reason = reason
		return decision
	}
	_ = projectID
	_ = sessionID
	changed := false
	if input.Background {
		// 月度预算：已有的暂停记录优先，调高预算不会自动解除暂停。
		monthKey := budgetHoldKey(BudgetScopeMonth, "")
		if hold := l.Holds[monthKey]; hold != nil && hold.Active {
			decision.Allowed = false
			decision.HoldKey = monthKey
			decision.Reason = hold.Reason
			if decision.Reason == "" {
				decision.Reason = "月度预算已超出上限，后台执行已暂停，等待人工解除"
			}
			return decision
		}
		if decision.Monthly.State == BudgetStateExceeded && cfg.PauseOverspend {
			if hold := l.Holds[monthKey]; hold == nil || !hold.Released {
				reason := fmt.Sprintf("月度预算已超出上限：%s / %s tokens，后台执行已暂停，等待人工解除",
					UsageFormatTokens(decision.Monthly.UsedTokens), UsageFormatTokens(decision.Monthly.LimitTokens))
				d.ensureHold(BudgetScopeMonth, "", reason, input.RequestID,
					decision.Monthly.LimitTokens, decision.Monthly.UsedTokens)
				changed = true
				decision.Allowed = false
				decision.HoldKey = monthKey
				decision.Reason = reason
				if changed {
					d.bump()
				}
				return decision
			}
		}
		// 任务预算：只阻止该任务的后台执行，不影响其他任务与手动对话。
		if decision.HasTask && decision.Task.State == BudgetStateExceeded {
			taskKey := budgetHoldKey(BudgetScopeTask, decision.Task.Key)
			if hold := l.Holds[taskKey]; hold != nil && hold.Active {
				decision.Allowed = false
				decision.HoldKey = taskKey
				decision.Reason = hold.Reason
				if decision.Reason == "" {
					decision.Reason = "任务预算已超出上限，等待人工解除"
				}
				return decision
			}
			if hold := l.Holds[taskKey]; hold == nil || !hold.Released {
				reason := fmt.Sprintf("任务 %s 预算已超出上限：%s / %s tokens，后台执行已暂停，等待人工解除",
					decision.Task.Key, UsageFormatTokens(decision.Task.UsedTokens), UsageFormatTokens(decision.Task.LimitTokens))
				d.ensureHold(BudgetScopeTask, decision.Task.Key, reason, input.RequestID,
					decision.Task.LimitTokens, decision.Task.UsedTokens)
				changed = true
				decision.Allowed = false
				decision.HoldKey = taskKey
				decision.Reason = reason
				if changed {
					d.bump()
				}
				return decision
			}
		}
	}
	decision.Allowed = true
	return decision
}

// CheckUsageBudget 是只读的预算与模型检查，不创建暂停记录。
func (d *Demo) CheckUsageBudget(input UsageGateInput) UsageDecision {
	model, effort, role, source, _, _, reason := usageResolveTarget(d, input)
	decision := UsageDecision{
		Model: model, Effort: effort, Role: role, Source: source,
		Background: input.Background, Manual: input.Manual || !input.Background,
	}
	decision.Monthly = d.MonthlyBudgetStatus()
	if taskID := normalizeTaskID(input.TaskID); taskID != "" {
		decision.Task = d.TaskBudgetStatus(taskID)
		decision.HasTask = true
	}
	if rem := d.UsageReminder(); rem.Text != "" {
		decision.Reminder = rem.Text
		decision.ReminderLv = rem.Level
	}
	if reason != "" {
		decision.Reason = reason
		return decision
	}
	if input.Background {
		cfg := d.ensureModelConfig()
		month := decision.Monthly
		if h := month.Hold; h != nil && h.Active {
			decision.Reason = h.Reason
			return decision
		}
		if month.State == BudgetStateExceeded && cfg.PauseOverspend {
			if h := month.Hold; h == nil || !h.Released {
				decision.Reason = fmt.Sprintf("月度预算已超出上限：%s / %s tokens，后台执行已暂停",
					UsageFormatTokens(month.UsedTokens), UsageFormatTokens(month.LimitTokens))
				return decision
			}
		}
		if decision.HasTask && decision.Task.State == BudgetStateExceeded {
			task := decision.Task
			if h := task.Hold; h != nil && h.Active {
				decision.Reason = h.Reason
				return decision
			}
			if h := task.Hold; h == nil || !h.Released {
				decision.Reason = fmt.Sprintf("任务 %s 预算已超出上限：%s / %s tokens，后台执行已暂停",
					task.Key, UsageFormatTokens(task.UsedTokens), UsageFormatTokens(task.LimitTokens))
				return decision
			}
		}
	}
	decision.Allowed = true
	return decision
}

// ---------------------------------------------------------------------------
// 记账
// ---------------------------------------------------------------------------

func usageFindRecordIndex(l *UsageLedger, requestID string) int {
	if l == nil {
		return -1
	}
	for i, r := range l.Records {
		if r != nil && r.RequestID == requestID {
			return i
		}
	}
	return -1
}

func (d *Demo) usageAfterRecord(l *UsageLedger, rec *UsageRecord) {
	if l == nil || rec == nil {
		return
	}
	cfg := d.ensureModelConfig()
	monthly := d.MonthlyBudgetStatus()
	if monthly.State == BudgetStateExceeded && cfg.PauseOverspend {
		key := budgetHoldKey(BudgetScopeMonth, "")
		if h := l.Holds[key]; h == nil {
			reason := fmt.Sprintf("月度预算已超出上限：%s / %s tokens，后台执行已暂停，等待人工解除",
				UsageFormatTokens(monthly.UsedTokens), UsageFormatTokens(monthly.LimitTokens))
			d.ensureHold(BudgetScopeMonth, "", reason, rec.RequestID, monthly.LimitTokens, monthly.UsedTokens)
		} else if h.Active && !h.Released {
			h.LimitTokens = monthly.LimitTokens
			h.UsedTokens = monthly.UsedTokens
		}
	}
	if rec.TaskID != "" {
		task := d.TaskBudgetStatus(rec.TaskID)
		if task.State == BudgetStateExceeded {
			key := budgetHoldKey(BudgetScopeTask, task.Key)
			if h := l.Holds[key]; h == nil {
				reason := fmt.Sprintf("任务 %s 预算已超出上限：%s / %s tokens，后台执行已暂停，等待人工解除",
					task.Key, UsageFormatTokens(task.UsedTokens), UsageFormatTokens(task.LimitTokens))
				d.ensureHold(BudgetScopeTask, task.Key, reason, rec.RequestID, task.LimitTokens, task.UsedTokens)
			} else if h.Active && !h.Released {
				h.LimitTokens = task.LimitTokens
				h.UsedTokens = task.UsedTokens
			}
		}
	}
}

// RecordUsageCall 记录一次本地模拟请求。同一 RequestID 成功重试只计一次，
// 重复成功请求忽略；Failed 请求只保留失败记录不计入用量。成功请求在记账前
// 经过模型与预算准入检查，被拒绝时不写入用量记录也不执行真实动作。
func (d *Demo) RecordUsageCall(call UsageCall) (*UsageRecord, UsageDecision) {
	l := d.ensureUsage()
	call.RequestID = strings.TrimSpace(call.RequestID)
	if call.RequestID == "" {
		return nil, UsageDecision{Allowed: false, Reason: "缺少请求编号，未记录用量"}
	}
	call.TaskID = normalizeTaskID(call.TaskID)
	call.Phase = strings.TrimSpace(call.Phase)
	if call.Phase == "" {
		call.Phase = usageDefaultPhase(&UsageRecord{TaskID: call.TaskID, SessionID: call.SessionID, Role: call.Role})
	}
	call.Role = strings.TrimSpace(call.Role)
	if call.Role == "" {
		call.Role = usageDefaultRole(call.Phase)
	}

	idx := usageFindRecordIndex(l, call.RequestID)
	if idx >= 0 {
		existing := l.Records[idx]
		if usageRecordSucceeded(existing) {
			decision := UsageDecision{
				Allowed: true, Duplicate: true, Model: existing.Model, Effort: existing.Effort,
				Role: existing.Role, Background: existing.Background, Manual: existing.Manual,
				Monthly: d.MonthlyBudgetStatus(),
			}
			if existing.TaskID != "" {
				decision.Task = d.TaskBudgetStatus(existing.TaskID)
				decision.HasTask = true
			}
			return usageRecordCopy(existing), decision
		}
		if call.Failed {
			// 重复失败请求保持幂等，只保留第一条失败记录。
			model := call.Model
			effort := call.Effort
			if model == "" {
				model = existing.Model
			}
			if effort == "" {
				effort = existing.Effort
			}
			return usageRecordCopy(existing), UsageDecision{
				Allowed: true, Duplicate: true, Model: model, Effort: effort,
				Role: existing.Role, Background: existing.Background, Manual: existing.Manual,
				Reason: existing.FailureReason,
			}
		}
		// 失败后以同一请求编号成功重试：移除失败记录并记录一次成功用量。
		l.Records = append(l.Records[:idx], l.Records[idx+1:]...)
	}

	if call.Failed {
		model, effort, role, source, _, _, _ := usageResolveTarget(d, UsageGateInput{
			RequestID: call.RequestID, SessionID: call.SessionID, ProjectID: call.ProjectID,
			TaskID: call.TaskID, Round: call.Round, Role: call.Role, Phase: call.Phase,
			Model: call.Model, Effort: call.Effort, Background: call.Background, Manual: call.Manual,
		})
		if model == "" {
			model = strings.TrimSpace(call.Model)
		}
		if effort == "" {
			effort = attemptEffort(call.Effort)
		}
		if role == "" {
			role = call.Role
		}
		if strings.TrimSpace(call.FailureReason) == "" {
			call.FailureReason = "模拟请求失败"
		}
		l.Order++
		rec := &UsageRecord{
			RequestID:     call.RequestID,
			Month:         l.Month,
			SessionID:     call.SessionID,
			ProjectID:     call.ProjectID,
			TaskID:        call.TaskID,
			Round:         call.Round,
			Role:          role,
			Phase:         call.Phase,
			Model:         model,
			Effort:        effort,
			Failed:        true,
			FailureReason: call.FailureReason,
			Background:    call.Background,
			Manual:        call.Manual || !call.Background,
			Order:         l.Order,
		}
		l.Records = append(l.Records, rec)
		d.bump()
		return usageRecordCopy(rec), UsageDecision{
			Allowed: true, Model: model, Effort: effort, Role: role, Source: source,
			Background: call.Background, Manual: call.Manual || !call.Background,
			Reason: call.FailureReason, Monthly: d.MonthlyBudgetStatus(),
		}
	}

	gateInput := UsageGateInput{
		RequestID: call.RequestID, SessionID: call.SessionID, ProjectID: call.ProjectID,
		TaskID: call.TaskID, Round: call.Round, Role: call.Role, Phase: call.Phase,
		Model: call.Model, Effort: call.Effort, Background: call.Background, Manual: call.Manual,
	}
	decision := d.UsageGate(gateInput)
	if !decision.Allowed {
		return nil, decision
	}
	model := decision.Model
	effort := decision.Effort
	role := decision.Role
	if role == "" {
		role = call.Role
	}
	projectID := call.ProjectID
	if projectID == "" {
		projectID = call.ProjectID
	}
	if projectID == "" && call.SessionID != "" {
		if s := d.Session(call.SessionID); s != nil {
			if c := d.Contact(s.ContactID); c != nil && c.Kind == ContactKindBot && c.Profile != nil {
				projectID = c.ID
			}
		}
	}
	if projectID == "" && call.TaskID != "" {
		if t := d.Task(call.TaskID); t != nil {
			projectID = d.taskProjectID(t)
		}
	}
	prompt := call.PromptTokens
	completion := call.CompletionTokens
	duration := call.DurationMs
	if prompt == 0 && completion == 0 {
		duration, prompt, completion = usageSyntheticMeter(call, model, effort)
	} else if duration == 0 {
		duration, _, _ = usageSyntheticMeter(call, model, effort)
	}
	l.Order++
	rec := &UsageRecord{
		RequestID:        call.RequestID,
		Month:            l.Month,
		SessionID:        call.SessionID,
		ProjectID:        projectID,
		TaskID:           call.TaskID,
		Round:            call.Round,
		Role:             role,
		Phase:            call.Phase,
		Model:            model,
		Effort:           effort,
		DurationMs:       duration,
		PromptTokens:     prompt,
		CompletionTokens: completion,
		TotalTokens:      prompt + completion,
		CostMicros:       usageCostMicros(model, prompt, completion),
		Estimated:        true,
		Background:       call.Background,
		Manual:           call.Manual || !call.Background,
		Verdict:          strings.TrimSpace(call.Verdict),
		Order:            l.Order,
	}
	l.Records = append(l.Records, rec)
	d.usageAfterRecord(l, rec)
	d.bump()
	decision.Monthly = d.MonthlyBudgetStatus()
	if rec.TaskID != "" {
		decision.Task = d.TaskBudgetStatus(rec.TaskID)
		decision.HasTask = true
	}
	if rem := d.UsageReminder(); rem.Text != "" {
		decision.Reminder = rem.Text
		decision.ReminderLv = rem.Level
	}
	return usageRecordCopy(rec), decision
}

// SimulateChatUsage 为一次本地模拟聊天回复记入手动用量；手动请求在超限时
// 仍可继续，但停用或缺失的指定模型仍会被明确拒绝，不静默换模型。
func (d *Demo) SimulateChatUsage(sessionID, requestID string) (*UsageRecord, UsageDecision) {
	if d.Session(sessionID) == nil {
		return nil, UsageDecision{Allowed: false, Reason: "会话不存在"}
	}
	role := d.SessionRole(sessionID)
	phase := UsagePhaseChat
	if role != "" && role != RoleMain {
		phase = UsagePhaseManual
	}
	return d.RecordUsageCall(UsageCall{
		RequestID: requestID, SessionID: sessionID, Role: role, Phase: phase,
		Background: false, Manual: true,
	})
}

// SimulateBackgroundUsage 记录一次本地模拟后台请求（如巡检或定时任务）。
// 后台请求受月度与任务预算策略约束，被暂停时返回 nil 与拒绝原因。
func (d *Demo) SimulateBackgroundUsage(call UsageCall) (*UsageRecord, UsageDecision) {
	call.Background = true
	call.Manual = false
	if call.Phase == "" {
		call.Phase = UsagePhaseBackground
	}
	return d.RecordUsageCall(call)
}

func (d *Demo) taskRoundUsagePhase(t *Task) string {
	if t == nil {
		return UsagePhaseExecution
	}
	if t.Flow != nil {
		if t.Flow.LastReturnFrom == t.Round-1 && t.Flow.ReopenFrom != t.Round-1 {
			return UsagePhaseRework
		}
	}
	return UsagePhaseExecution
}

// RecordTaskExecutionUsage 为任务当前轮记录一次模拟执行用量，供任务流程与
// 后续后台执行共用；同一任务同一轮的请求编号固定，重复调用只计一次。
func (d *Demo) RecordTaskExecutionUsage(taskID string) (*UsageRecord, UsageDecision) {
	t := d.Task(taskID)
	if t == nil {
		return nil, UsageDecision{Allowed: false, Reason: "任务不存在"}
	}
	round := roundAtLeastOne(t.Round)
	rec := t.Flow.execution(round)
	if rec == nil {
		rec = executionForRead(t)
	}
	sessionID := ""
	if rec != nil {
		sessionID = rec.SessionID
	}
	if sessionID == "" {
		sessionID = t.SessionID
	}
	role := ""
	if sessionID != "" {
		role = d.SessionRole(sessionID)
	}
	if role == "" {
		role = RoleExecutor
	}
	return d.RecordUsageCall(UsageCall{
		RequestID:  fmt.Sprintf("task:%s:exec:r%d", normalizeTaskID(t.ID), round),
		SessionID:  sessionID,
		ProjectID:  d.taskProjectID(t),
		TaskID:     normalizeTaskID(t.ID),
		Round:      round,
		Role:       role,
		Phase:      d.taskRoundUsagePhase(t),
		Background: true,
	})
}

// RecordTaskReviewUsage 为任务当前轮记录一次独立审查模拟用量；通过和退回
// 都是成功完成的审查调用，均计入任务成本，同一轮重复审查只计一次。
func (d *Demo) RecordTaskReviewUsage(taskID string, round int, passed bool, reviewerSessionID string) (*UsageRecord, UsageDecision) {
	t := d.Task(taskID)
	if t == nil {
		return nil, UsageDecision{Allowed: false, Reason: "任务不存在"}
	}
	if round < 1 {
		round = roundAtLeastOne(t.Round)
	}
	verdict := "return"
	if passed {
		verdict = "pass"
	}
	sessionID := strings.TrimSpace(reviewerSessionID)
	if d.Session(sessionID) == nil {
		sessionID = ""
	}
	return d.RecordUsageCall(UsageCall{
		RequestID:  fmt.Sprintf("task:%s:review:r%d", normalizeTaskID(t.ID), round),
		SessionID:  sessionID,
		ProjectID:  d.taskProjectID(t),
		TaskID:     normalizeTaskID(t.ID),
		Round:      round,
		Role:       RoleReviewer,
		Phase:      UsagePhaseReview,
		Background: true,
		Verdict:    verdict,
	})
}

// TaskBlockReason 返回任务当前状态下后台推进被预算或模型阻止的原因；
// 空串表示当前没有阻断。供 #140 交办确认、最近交办、任务详情与窄窗界面
// 统一给出原因和解除路径，不改变任务状态。
func (d *Demo) TaskBlockReason(taskID string) string {
	if d == nil {
		return ""
	}
	t := d.Task(taskID)
	if t == nil {
		return ""
	}
	switch t.Status {
	case TaskQueued, TaskDoing, TaskPaused:
		return d.TaskExecutionBudgetBlocked(t.ID)
	case TaskReviewing:
		return d.TaskReviewBudgetBlocked(t.ID, roundAtLeastOne(t.Round))
	}
	for _, hold := range d.ActiveBudgetHolds() {
		if hold != nil && hold.Scope == BudgetScopeTask && hold.Key == normalizeTaskID(t.ID) {
			return hold.Reason
		}
	}
	return ""
}

// TaskExecutionBudgetBlocked 返回任务当前轮后台执行被预算或模型阻止的原因，
// 空串表示可以继续执行。供界面与后续后台接线只读查询。
func (d *Demo) TaskExecutionBudgetBlocked(taskID string) string {
	t := d.Task(taskID)
	if t == nil {
		return "任务不存在"
	}
	round := roundAtLeastOne(t.Round)
	rec := t.Flow.execution(round)
	sessionID := t.SessionID
	if rec != nil {
		if rec.SessionID != "" {
			sessionID = rec.SessionID
		}
	}
	role := ""
	if sessionID != "" {
		role = d.SessionRole(sessionID)
	}
	if role == "" {
		role = RoleExecutor
	}
	decision := d.CheckUsageBudget(UsageGateInput{
		RequestID:  fmt.Sprintf("task:%s:exec:r%d", normalizeTaskID(t.ID), round),
		SessionID:  sessionID,
		ProjectID:  d.taskProjectID(t),
		TaskID:     normalizeTaskID(t.ID),
		Round:      round,
		Role:       role,
		Phase:      d.taskRoundUsagePhase(t),
		Background: true,
	})
	if decision.Allowed {
		return ""
	}
	return decision.Reason
}

// TaskReviewBudgetBlocked 返回任务当前轮独立审查被预算或模型阻止的原因。
func (d *Demo) TaskReviewBudgetBlocked(taskID string, round int) string {
	t := d.Task(taskID)
	if t == nil {
		return "任务不存在"
	}
	if round < 1 {
		round = roundAtLeastOne(t.Round)
	}
	_, _, reviewerID, _ := d.reviewIdentity(t)
	decision := d.CheckUsageBudget(UsageGateInput{
		RequestID:  fmt.Sprintf("task:%s:review:r%d", normalizeTaskID(t.ID), round),
		SessionID:  reviewerID,
		ProjectID:  d.taskProjectID(t),
		TaskID:     normalizeTaskID(t.ID),
		Round:      round,
		Role:       RoleReviewer,
		Phase:      UsagePhaseReview,
		Background: true,
	})
	if decision.Allowed {
		return ""
	}
	return decision.Reason
}

// ---------------------------------------------------------------------------
// 展示格式化
// ---------------------------------------------------------------------------

// UsageFormatTokens 把模拟 Token 数格式化为 12.6M / 30M / 850 形式。
func UsageFormatTokens(n int64) string {
	if n < 0 {
		return "-" + UsageFormatTokens(-n)
	}
	switch {
	case n >= 1_000_000:
		return usageFormatScaled(n, 1_000_000, "M")
	case n >= 1_000:
		return usageFormatScaled(n, 1_000, "K")
	default:
		return strconv.FormatInt(n, 10)
	}
}

func usageFormatScaled(n, unit int64, suffix string) string {
	whole := n / unit
	frac := (n % unit) * 10 / unit
	if frac == 0 {
		return strconv.FormatInt(whole, 10) + suffix
	}
	return fmt.Sprintf("%d.%d%s", whole, frac, suffix)
}

// UsageFormatCost 把估算费用微元格式化为美元金额。
func UsageFormatCost(micros int64) string {
	if micros < 0 {
		micros = 0
	}
	return fmt.Sprintf("$%.2f", float64(micros)/1_000_000)
}

// UsageFormatDuration 把模拟耗时格式化为 1.5s 或 820ms。
func UsageFormatDuration(ms int) string {
	if ms < 0 {
		ms = 0
	}
	if ms >= 1000 {
		whole := ms / 1000
		tenths := (ms % 1000) / 100
		if tenths == 0 {
			return fmt.Sprintf("%ds", whole)
		}
		return fmt.Sprintf("%d.%ds", whole, tenths)
	}
	return fmt.Sprintf("%dms", ms)
}

// UsagePhaseLabel 返回阶段的中文显示名。
func UsagePhaseLabel(phase string) string {
	switch phase {
	case UsagePhaseChat:
		return "日常对话"
	case UsagePhaseExecution:
		return "执行"
	case UsagePhaseRework:
		return "返工"
	case UsagePhaseReview:
		return "审查"
	case UsagePhasePlanner:
		return "统筹"
	case UsagePhaseListener:
		return "后台监听"
	case UsagePhaseBackground:
		return "后台巡检"
	case UsagePhaseManual:
		return "手动触发"
	}
	return "请求"
}

// UsageCategoryTotals 返回当前月份按日常对话、任务执行、统筹与审查分组的 Token。
func (d *Demo) UsageCategoryTotals() (chat, exec, review int64) {
	for _, r := range d.usageMonthRecords() {
		if r == nil || r.Failed {
			continue
		}
		switch r.Phase {
		case UsagePhaseChat:
			chat += r.TotalTokens
		case UsagePhaseExecution, UsagePhaseRework:
			exec += r.TotalTokens
		default:
			review += r.TotalTokens
		}
	}
	return
}

// UsageSummaryModelsText 返回会话或项目汇总里的模型与推理档位显示文本。
func UsageSummaryModelsText(sum UsageSummary) string {
	if len(sum.Models) == 0 {
		return "暂无用量"
	}
	parts := make([]string, 0, len(sum.Models))
	for _, model := range sum.Models {
		parts = append(parts, model)
	}
	efforts := make([]string, 0, len(sum.Efforts))
	for _, e := range sum.Efforts {
		if e == "" {
			continue
		}
		label := EffortLabel(e)
		if label == "" {
			label = e
		}
		efforts = append(efforts, label)
	}
	text := strings.Join(parts, " / ")
	if len(efforts) > 0 {
		text += "（" + strings.Join(efforts, " / ") + "）"
	}
	return text
}
