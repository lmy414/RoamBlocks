package main

import (
	"fmt"
	"sort"
	"strings"
)

// 本文件是 Mio 桌面端本地演示的统一数据与本地状态（#60）。
//
// 数据全部为合成数据，取自本机 v12 定稿：
//   - design/mio-ui/screens/01-bunny-main-light/01-Bunny-Main-Light.html
//   - design/mio-ui/screens/02-bot-direct-chat/02-Bot-Direct-Chat.html
//   - design/mio-ui/screens/03-bunny-approval-blocked/03-Bunny-Approval-Blocked.html
//   - design/mio-ui/screens/04-bunny-main-dark/04-Bunny-Main-Dark.html
//   - design/mio-ui/screens/05-server-terminal/05-Server-Terminal.html
//   - design/mio-ui/screens/09-secure-terminal/09-Secure-Terminal.html
//   - design/mio-ui/screens/10-workspace-files-diff/10-Workspace-Files-Diff.html
//   - design/mio-ui/screens/11-task-detail-timeline/11-Task-Detail-Timeline.html
//   - design/mio-ui/screens/14-updates-approvals/14-Updates-Approvals.html
//   - design/mio-ui/screens/17-empty-error-recovery/17-Empty-Error-Recovery.html
//
// 不读写任何真实服务、Pi 会话、文件系统、GitHub、终端或网络；所有操作只改内存里的演示状态，
// 重启后按演示默认值恢复。本文件仅依赖 Go 标准库，独立单测不需要 App / MyGo。
// 应用内的单一状态入口与可观察版本在 demo_app.go。

// 联系人、会话与导航标识。页面跨页引用同一标识即可保持状态一致。
const (
	ContactMioID = "mio"
	ContactBotID = "roamblocks"

	ContactKindMio = "mio"
	ContactKindBot = "bot"

	SessionMioMain = "mio-main"
	SessionBotMain = "bot-main"
	SessionCoord   = "coord"
	SessionDev     = "dev"
	SessionReview  = "review"

	SessionKindMio    = "mio"
	SessionKindBot    = "bot"
	SessionKindCoord  = "coord"
	SessionKindDev    = "dev"
	SessionKindReview = "review"

	// 05、09、17 共用 SessionBotMain，只切换右栏页签。
	PaneBoard    = "board"
	PaneHistory  = "history"
	PaneBrowser  = "browser"
	PaneTerminal = "terminal"
	PaneFiles    = "files"

	NavChat     = "chat"
	NavBoard    = "board"
	NavSchedule = "schedule"
	NavMemory   = "memory"
	NavUpdate   = "update"
	NavSettings = "settings"
)

// 看板筛选与任务状态。
const (
	FilterAll       = "全部"
	FilterDoing     = "进行中"
	FilterReviewing = "待审查"
	FilterDone      = "已完成"

	TaskDoing     = FilterDoing
	TaskReviewing = FilterReviewing
	TaskDone      = FilterDone
)

// 消息来源：区分定稿示例与本地新增内容。
const (
	OriginSeed   = "seed" // 定稿示例消息
	OriginUser   = "user" // 站长新发送的消息
	OriginMock   = "mock" // 本地模拟回复（可流式追加/停止）
	OriginCustom = "custom"
)

// 消息块类型。
const (
	BlockProse     = "prose"
	BlockDuration  = "duration"
	BlockToolRow   = "tool-row"
	BlockToolBlock = "tool-block"
	BlockCompact   = "compact"
	BlockCoord     = "coord"
	BlockApproval  = "approval"
	BlockActions   = "actions"
)

// 任务时间线的视角：页面可按视角筛选。
const (
	EventViewActivity = "activity" // 01 右侧「活动」视角（旧→新）
	EventViewRound    = "round"    // 11「多轮执行与补证」视角（新→旧）
	EventViewBoth     = "both"     // 两个视角都出现
)

// 审批状态与版本快照状态。
const (
	ApprovalPending  = "待确认"
	ApprovalApproved = "已批准"
	ApprovalRejected = "已拒绝"

	SnapshotCurrent  = "当前运行"
	SnapshotRollback = "可回退"
	SnapshotArchived = "已归档"
)

// 历史面板范围与分页大小（对应定稿 128 条 / 1–25 / 128）。
const (
	HistoryScopeCurrentBot = "当前 Bot"
	HistoryScopeAll        = "全部"
	HistoryPageSize        = 25
	BoardPageSize          = 10
)

// Contact 是侧栏联系人：Mio 与每个项目 Bot。
type Contact struct {
	ID     string // "mio" | "roamblocks"
	Name   string // "Mio" | "RoamBlocks 工程 Bot"
	Kind   string // ContactKindMio | ContactKindBot
	Avatar string // "mio" | "eng"

	// 项目 Bot 的资料、目录、权限、四角色与监听状态；Mio 为 nil。见 project_model.go。
	Profile *ProjectProfile `json:"profile,omitempty"`
}

// Session 是一条会话；草稿、消息、模型和右栏页签都按会话保存。
type Session struct {
	ID          string
	ContactID   string
	Kind        string
	Title       string // 侧栏与顶栏标签
	RoleLabel   string // 上下文条左侧角色：统筹 / 独立审查 / 开发
	Running     bool   // 是否正在生成（定稿 02 的停止生成态）
	Model       string
	Effort      string
	ContextPct  int
	Placeholder string
	Draft       string
	TaskID      string // 关联任务
	TaskLink    string // 上下文条任务链接文字
	PaneTab     string // 右栏页签：board/history/browser/terminal/files；空表示无右栏
	Messages    []*Message

	// 身份会话模型（#129）。初始五个会话按 Kind 推断，新会话显式写入。
	Role     string `json:"role,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	ParentID string `json:"parentId,omitempty"`
}

// Message 是会话中的一条消息。Origin 区分定稿示例与本地新增内容。
type Message struct {
	ID          string
	Origin      string // OriginSeed | OriginUser | OriginMock | OriginCustom
	FromUser    bool
	Author      string
	Time        string
	Blocks      []Block
	Streaming   bool // 模拟回复仍在生成
	Stopped     bool // 模拟回复被停止
	Interrupted bool // 模拟回复因连接断开中断，保留已输出内容（#138）
	// Citations 是这条模拟回复引用的已确认记忆快照（#136）。只保存本地模拟值，
	// 随 Demo 导出字段自动持久化，供追溯引用与来源跳转复用。
	Citations []MemoryCitation `json:"citations,omitempty"`
	// Attachments 是消息携带的本地合成附件（#144），只记录合成样例名称与大小说明，
	// 不保存真实文件内容、路径或凭据。
	Attachments []MessageAttachment `json:"attachments,omitempty"`
	// ReplyTo 记录这条模拟回复所回应的站长消息编号，用于重新生成、中断
	// 重试和编辑重发在保留后续轮次时仍能找回正确上下文与引用。
	ReplyTo string `json:"replyTo,omitempty"`
	// Kind 标记业务消息来源（#144），空字符串表示普通聊天问答。业务消息
	// （交办来源与回报、计划结果、通知、记忆来源等）不允许编辑重发、重新
	// 生成或重试覆盖。
	Kind string `json:"kind,omitempty"`
}

// Block 是消息内的一个结构化块。
type Block struct {
	Kind            string
	Text            string
	Icon            string // Kubai Line 图标名
	Meta            string
	State           string // "" | "ok" | "error"
	Output          []string
	MoreLines       int
	Add             int
	Del             int
	Diff            []DiffLine
	Count           int
	TargetSessionID string
	ApprovalID      string
	Hint            string
	ActionLabel     string
	Actions         []BlockAction
}

// DiffLine 是一行代码差异。
type DiffLine struct {
	Kind string // "ctx" | "add" | "del"
	Text string
}

// BlockAction 是消息里的行内操作按钮。
type BlockAction struct {
	Label string
	Icon  string
}

// Task 是共享任务记录；01 右栏卡、04 看板行、11 详情和 14 待批事项引用同一份。
type Task struct {
	ID           string // "#12"
	Title        string
	Status       string // TaskDoing | TaskReviewing | TaskDone
	Round        int
	OwnerID      string
	Owner        string
	RequesterID  string
	Requester    string
	SessionID    string // 主关联会话
	SessionLabel string // 看板/右栏链接文字，如「统筹 · 侧栏重构」
	RelatedLabel string // 详情「关联会话」，如「统筹 / 开发 · 侧栏重构」
	SessionIcon  string
	Time         string
	Standard     string // 01 右栏「完成标准」
	Worktree     string
	ReviewLine   string
	ReviewOK     bool
	Criteria     []Criterion
	Background   string // 11「背景说明」全文
	Timeline     []TaskEvent
	Checks       []Check
	ChecksOK     bool
	Files        []ChangedFile

	// Flow 是 #128 的新任务生命周期状态；旧演示任务为 nil，继续使用原有操作。
	Flow *TaskFlowState `json:"flow,omitempty"`
}

// Criterion 是任务的一条验收标准。
type Criterion struct {
	Text string
	Done bool
}

// TaskEvent 是任务时间线的一条记录。View 决定它出现在哪些页面视角。
type TaskEvent struct {
	AuthorID string
	Author   string
	Time     string
	Text     string
	View     string // EventViewActivity | EventViewRound | EventViewBoth
}

// Check 是任务交付前的一项自动检查。
type Check struct {
	Name   string
	Result string
}

// ChangedFile 是任务工作树中的改动文件。
type ChangedFile struct {
	Path string
	Add  int
	Del  int
}

// Approval 是待批事项；03 会话内的确认卡与 14 右侧队列引用同一条记录。
type Approval struct {
	ID                string
	Kind              string // "hot-update" | "dependency"
	TaskID            string // 关联任务，如 "#14"；无关联为空
	Title             string // 14 队列标题（无 TaskID 时直接显示）
	ChatTitle         string // 03 确认卡标题
	Time              string
	RequestedBy       string
	RequestedByID     string
	Summary           string // 14 队列说明
	Detail            string // 「查看详情」内容
	Command           string // 03 目标命令
	RollbackNote      string // 03 回退快照
	Scope             string // 03 影响范围
	Hint              string // 03 底部提示
	ReviewLine        string
	ReviewOK          bool
	ApproveLabel      string // 03 按钮文字（如「批准并热更新」）
	QueueApproveLabel string // 14 队列按钮文字（「批准」）
	RejectLabel       string
	Status            string // ApprovalPending | ApprovalApproved | ApprovalRejected
}

// ChangelogItem 是版本变更摘要的一行。
type ChangelogItem struct {
	Text string
	Ref  string
}

// Snapshot 是一份保留的历史快照。
type Snapshot struct {
	Version string
	State   string // SnapshotCurrent | SnapshotRollback | SnapshotArchived
	Meta    string
}

// UpdateState 是 14 页的版本与快照状态。
type UpdateState struct {
	CurrentVersion   string
	AvailableVersion string
	Changelog        []ChangelogItem
	Snapshots        []*Snapshot
}

// HistoryEntry 是右侧「历史」列表的一条会话记录。
type HistoryEntry struct {
	ID        string
	SessionID string // 有对应会话时可打开；空表示仅演示记录
	ContactID string
	Title     string
	Desc      string
	Time      string
}

// UndoToast 是「已归档 N 条旧会话 / 撤回」的撤销提示。
type UndoToast struct {
	Text      string
	UndoLabel string
	Count     int
}

// HistoryView 是当前范围、搜索词和页码下的历史列表视图。
type HistoryView struct {
	Scope    string
	Query    string
	Page     int
	PageSize int
	Pages    int
	Total    int
	From     int
	To       int
	Items    []HistoryEntry
	Undo     *UndoToast
}

// TaskGroup 是看板某一状态分组在当前页内的行。
type TaskGroup struct {
	Status string
	Label  string
	Tasks  []*Task
}

// BoardView 是当前筛选和页码下的看板视图。
type BoardView struct {
	Filter   string
	Page     int
	PageSize int
	Pages    int
	Total    int // 当前筛选下的总数
	AllTotal int // 全部任务数（定稿 21 项）
	From     int
	To       int
	Groups   []TaskGroup
}

// Demo 是应用内唯一的本地演示状态。
type Demo struct {
	Nav       string // NavChat | NavBoard | NavSchedule | NavMemory | NavUpdate | NavSettings
	SessionID string // 当前会话
	TaskID    string // 当前任务详情；空表示看板列表

	BoardFilter string
	BoardPage   int

	HistoryScope string
	HistoryQuery string
	HistoryPage  int

	Contacts   []*Contact
	Sessions   []*Session
	Tasks      []*Task
	Approvals  []*Approval
	History    []HistoryEntry
	Update     UpdateState
	UpdateFlow UpdateFlow

	// 统一模型供应商、角色默认值与会话选择（#132），随 Demo 导出字段持久化。
	ModelConfig *ModelConfig `json:"modelConfig,omitempty"`

	// 本地模拟用量账本与预算配置（#143），随 Demo 导出字段持久化。
	Usage *UsageLedger `json:"usage,omitempty"`

	archived []HistoryEntry
	nextMsg  int
	rev      uint64
	observer func(uint64)

	// 稳定的项目 Bot 与会话编号游标（导出字段随 json.Marshal 持久化，不回退重用）。
	NextProject int
	NextSession int
	// NextChatOp 是主动聊天操作（如重新生成）的持久序号游标，重启不回退
	// 重用，避免同一目标消息的操作请求编号撞车而被 #143 误去重。
	NextChatOp int

	updateFlowLive bool // 当前进程内的模拟执行计时器是否仍有效（不随 JSON 保存）
}

// newDemo 构建定稿默认状态：01 Mio 主对话、01 右侧看板停在 #12、看板 21 项、
// 历史 128 条（当前 Bot）与 2 项待批。
func newDemo() *Demo {
	d := &Demo{
		Nav:          NavChat,
		SessionID:    SessionMioMain,
		BoardFilter:  FilterAll,
		BoardPage:    1,
		HistoryScope: HistoryScopeCurrentBot,
		HistoryPage:  1,
	}
	d.Contacts = []*Contact{
		{ID: ContactMioID, Name: "Mio", Kind: ContactKindMio, Avatar: "mio"},
		{ID: ContactBotID, Name: "RoamBlocks 工程 Bot", Kind: ContactKindBot, Avatar: "eng"},
	}
	d.Sessions = []*Session{
		newMioMainSession(),
		newBotMainSession(),
		newCoordSession(),
		newDevSession(),
		newReviewSession(),
	}
	d.Tasks = newTasks()
	d.Approvals = newApprovals()
	d.Update = newUpdateState()
	updateTask := "#14"
	for _, ap := range d.Approvals {
		if ap != nil && ap.ID == UpdateApprovalID && ap.TaskID != "" {
			updateTask = ap.TaskID
		}
	}
	d.UpdateFlow = newUpdateFlow(d.Update, updateTask)
	d.History = newHistory()
	d.archived = newArchivedHistory()
	d.initProjectModel()
	d.NormalizeModelState()
	return d
}

// ---------------------------------------------------------------------------
// 定稿会话数据
// ---------------------------------------------------------------------------

func prose(text string) Block { return Block{Kind: BlockProse, Text: text} }

func toolRow(icon, text, meta, state string) Block {
	return Block{Kind: BlockToolRow, Icon: icon, Text: text, Meta: meta, State: state}
}

func toolBlock(icon, text, meta, state string, output []string) Block {
	return Block{Kind: BlockToolBlock, Icon: icon, Text: text, Meta: meta, State: state, Output: output}
}

func seedUserMessage(id, text string) *Message {
	return &Message{ID: id, Origin: OriginSeed, FromUser: true, Author: "站长", Blocks: []Block{prose(text)}}
}

func seedBotMessage(id, author, time string, blocks ...Block) *Message {
	return &Message{ID: id, Origin: OriginSeed, Author: author, Time: time, Blocks: blocks}
}

// newMioMainSession 对应定稿 01：Mio 主对话 + 右侧看板（#12）。
func newMioMainSession() *Session {
	return &Session{
		ID:          SessionMioMain,
		ContactID:   ContactMioID,
		Kind:        SessionKindMio,
		Title:       "Mio",
		Running:     false,
		Model:       "Claude Sonnet 4",
		Effort:      "高",
		ContextPct:  28,
		Placeholder: "发消息，@ 或 /",
		TaskID:      "#12",
		PaneTab:     PaneBoard,
		Messages: []*Message{
			seedUserMessage("m01-1", "把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。"),
			seedBotMessage("m01-2", "Mio", "19:04",
				Block{Kind: BlockDuration, Text: "工作了 1 分 42 秒"},
				toolRow("file-code", "read_file · ui/tone/sidebar.css", "42 行", ""),
				Block{
					Kind:      BlockToolBlock,
					Icon:      "terminal",
					Text:      "node scripts/check-tone-ui.mjs --only sidebar,panels",
					Meta:      "1.8s",
					State:     "ok",
					MoreLines: 24,
					Output: []string{
						"PASS  sidebar  (6 assertions, 412ms)",
						"PASS  panels   (9 assertions, 688ms)",
						"PASS  overflow (1440×900 & 390×844)",
						"INFO  removed nested border wrappers: 11 → 0",
						"INFO  tone audit MUST issues: 0",
						"INFO  layout shift check: 0.00 CLS",
					},
				},
				Block{Kind: BlockCompact, Text: "上下文已压缩 · 184k → 48k"},
				Block{
					Kind:            BlockCoord,
					Icon:            "git-branch",
					Text:            "统筹 · RoamBlocks 工程 Bot · 3 条更新",
					Count:           3,
					TargetSessionID: SessionCoord,
				},
				prose("已让工程 Bot 去掉嵌套边框并改用底色差与 1px 细线，检查全部通过。右侧可看 #12 看板，点顶栏工作标签可切进去细看。"),
			),
		},
	}
}

// newBotMainSession 对应定稿 05 → 09 → 17：工程 Bot 直聊共用同一条会话，
// 页面只切换右栏页签（browser / terminal / history）。
func newBotMainSession() *Session {
	return &Session{
		ID:          SessionBotMain,
		ContactID:   ContactBotID,
		Kind:        SessionKindBot,
		Title:       "RoamBlocks 工程 Bot",
		Running:     false,
		Model:       "Claude Sonnet 4",
		Effort:      "中",
		ContextPct:  34, // 05/09/17 定稿分别为 31/33/34，共享会话取最新值
		Placeholder: "发消息，@ 或 /",
		PaneTab:     PaneBrowser,
		Messages: []*Message{
			// 05-server-terminal
			seedUserMessage("m05-1", "在右侧内置浏览器打开本地预览，顺便看看服务状态需不需要输密码。"),
			seedBotMessage("m05-2", "RoamBlocks 工程 Bot", "19:22",
				toolRow("globe", "open_browser · 127.0.0.1:5173/workbench", "200 OK", "ok"),
				prose("页面已打开在右侧「浏览器」，点顶部工具栏可切手机视口、截屏回传，或全宽展开成顶栏标签。"),
				prose("服务器检查需要输入 sudo 密码，已准备好独立的「终端」标签，按键直连 PTY，不会写入聊天上下文。"),
				Block{Kind: BlockActions, Actions: []BlockAction{
					{Label: "切到安全终端", Icon: "terminal"},
					{Label: "全宽打开浏览器", Icon: "expand"},
				}},
			),
			seedUserMessage("m05-3", "好，我先看下响应式排版，没问题再去终端输密码。"),
			seedBotMessage("m05-4", "RoamBlocks 工程 Bot", "19:24",
				prose("行，截屏丢进来我直接帮你核对边距和折叠点。"),
			),
			// 09-secure-terminal
			seedUserMessage("m09-1", "帮我重启一下服务，应该要输 sudo 密码。"),
			seedBotMessage("m09-2", "RoamBlocks 工程 Bot", "19:26",
				prose("已打开右侧「终端」。按键直连独立 PTY，密码不会写入聊天上下文或日志。"),
				prose("输入完成后若状态显示 active (running)，告诉我一声我继续做联调检查。"),
			),
			// 17-empty-error-recovery（离线中断的步骤保留在会话里）
			seedUserMessage("m17-1", "跑一遍 Mio 单元测试并把结果汇总给我。"),
			seedBotMessage("m17-2", "RoamBlocks 工程 Bot", "19:38",
				toolRow("file-code", "read_file · scripts/check-bunny.mjs", "已保留", "ok"),
				Block{
					Kind:        BlockToolBlock,
					Icon:        "terminal",
					Text:        "node scripts/check-bunny.mjs --plugin-check",
					Meta:        "已中断",
					State:       "error",
					Hint:        "桥接连接断开，已完成输出已保留（不会自动无限重试）",
					ActionLabel: "重试此步骤",
					Output: []string{
						"PASS  unit-tests (73/73)",
						"PASS  page-tests (19/19)",
						"WAIT  integration-tests (11/19)...",
					},
				},
				prose("桥接连接断开，已完成输出已保留（不会自动无限重试）"),
			),
		},
	}
}

// newCoordSession 对应定稿 02：统筹工具流 + 右侧历史。
func newCoordSession() *Session {
	return &Session{
		ID:          SessionCoord,
		ContactID:   ContactBotID,
		Kind:        SessionKindCoord,
		Title:       "统筹",
		RoleLabel:   "统筹",
		Running:     true,
		Model:       "Claude Opus 4",
		Effort:      "高",
		ContextPct:  46,
		Placeholder: "继续补充统筹要求…",
		TaskID:      "#12",
		TaskLink:    "#12 侧栏重构",
		PaneTab:     PaneHistory,
		Messages: []*Message{
			seedBotMessage("m02-1", "RoamBlocks 工程 Bot", "19:06",
				toolRow("search", "search_files · border: 1px solid · 14 处", "0.2s", ""),
				Block{
					Kind:  BlockToolBlock,
					Icon:  "code",
					Text:  "edit_file · ui/tone/styles/surface.css",
					Add:   18,
					Del:   44,
					State: "ok",
					Diff: []DiffLine{
						{Kind: "ctx", Text: " .panel-card {"},
						{Kind: "del", Text: "-  background: #141417;"},
						{Kind: "del", Text: "-  border: 1px solid rgba(255,255,255,0.12);"},
						{Kind: "del", Text: "-  box-shadow: 0 4px 16px rgba(0,0,0,0.35);"},
						{Kind: "add", Text: "+  background: var(--bg-panel);"},
						{Kind: "add", Text: "+  border-bottom: 1px solid var(--line);"},
						{Kind: "ctx", Text: " }"},
					},
				},
				toolBlock("terminal", "node scripts/guard.mjs staged", "0.9s", "ok", []string{
					"guard: staged clean (0 secrets, 0 oversized files)",
				}),
				prose("表面样式已收敛，正在等独立审查复核键盘焦点和窄屏折叠。"),
			),
		},
	}
}

// newReviewSession 对应定稿 03：独立审查与热更新确认卡。
func newReviewSession() *Session {
	return &Session{
		ID:          SessionReview,
		ContactID:   ContactBotID,
		Kind:        SessionKindReview,
		Title:       "独立审查 · #14",
		RoleLabel:   "独立审查",
		Running:     false,
		Model:       "GPT-5",
		Effort:      "高",
		ContextPct:  19,
		Placeholder: "补充审查意见…",
		TaskID:      "#14",
		TaskLink:    "#14 导航焦点与热更新",
		PaneTab:     "",
		Messages: []*Message{
			seedBotMessage("m03-1", "RoamBlocks 工程 Bot", "19:31",
				toolRow("file-code", "read_file · ui/tone/focus-ring.css", "28 行", ""),
				toolBlock("terminal", "node scripts/guard.mjs all", "1.4s", "ok", []string{
					"guard: all checks clean (0 secrets, 0 warnings, 14 files)",
				}),
				prose("键盘焦点与 1440×900 / 390×844 折叠复核已通过。这里只做本地模拟：批准后进入模拟执行，不执行真实命令，也不改动正式环境，只有模拟成功才更新版本与快照。"),
				Block{Kind: BlockApproval, ApprovalID: "hot-update-14"},
			),
		},
	}
}

// newDevSession 对应定稿 10：开发 · 侧栏重构的独立执行会话。
func newDevSession() *Session {
	return &Session{
		ID:          SessionDev,
		ContactID:   ContactBotID,
		Kind:        SessionKindDev,
		Title:       "开发 · 侧栏重构",
		RoleLabel:   "开发",
		Running:     false,
		Model:       "Claude Opus 4",
		Effort:      "高",
		ContextPct:  41,
		Placeholder: "发消息，@ 或 /",
		TaskID:      "#12",
		TaskLink:    "#12 侧栏与看板去杂乱",
		PaneTab:     PaneFiles,
		Messages: []*Message{
			seedUserMessage("m10-1", "改完后把侧栏和分页条的 Diff 列在右侧，我核对完就交给独立审查。"),
			seedBotMessage("m10-2", "RoamBlocks 工程 Bot", "19:14",
				toolRow("file-code", "git diff --stat wt/sidebar-cleanup", "+34 -18", "ok"),
				prose("已在独立工作树 wt/sidebar-cleanup 完成清理：去掉侧栏嵌套边框，固定历史底部分页条高度为 42px，并保留原仓库主分支未改动。"),
				prose("右侧「文件」面板已定位到 ui/tone/sidebar.css，可直接核对 3 处改动。"),
			),
		},
	}
}

// ---------------------------------------------------------------------------
// 定稿任务数据
// ---------------------------------------------------------------------------

func taskEvent(authorID, author, time, text, view string) TaskEvent {
	return TaskEvent{AuthorID: authorID, Author: author, Time: time, Text: text, View: view}
}

// task12Timeline 合并定稿 01「活动」与 11「多轮执行与补证」两处明确写出的记录，
// 并补齐合成条目，使两个视角分别有 8 条与 7 条（01 显示 2+6，11 显示 3+4）。
func task12Timeline() []TaskEvent {
	return []TaskEvent{
		taskEvent(ContactMioID, "Mio", "18:40", "创建任务并同步给工程 Bot", EventViewBoth),
		taskEvent(ContactMioID, "Mio", "18:44", "拆分验收条件并派发给统筹 · 侧栏重构", EventViewRound),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "18:48", "创建独立工作树 wt/sidebar-cleanup", EventViewRound),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "18:52", "第 1 轮开始：核对侧栏与看板嵌套边框", EventViewRound),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "18:56", "第 1 轮改动完成（+34 -18），沿用工作树 wt/sidebar-cleanup。", EventViewRound),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:04", "移除 11 处嵌套边框，UI 检查通过", EventViewActivity),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:06", "独立审查 #14 开始复核本轮改动", EventViewActivity),
		taskEvent(ContactMioID, "Mio", "19:10", "登记 3 项自动检查结果到任务记录", EventViewActivity),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:14", "更新工作树改动文件清单（3 个文件）", EventViewActivity),
		taskEvent(ContactMioID, "Mio", "19:18", "已核对 3 项自动检查并同步给独立审查线程，未触碰正式窗口。", EventViewRound),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:20", "键盘焦点复核通过", EventViewActivity),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:24", "390×844 窄屏折叠复核通过", EventViewActivity),
		taskEvent(ContactMioID, "Mio", "19:28", "复核意见同步给统筹与开发", EventViewActivity),
		taskEvent(ContactBotID, "RoamBlocks 工程 Bot", "19:31", "完成第 2 轮补证：附 1440×900 实测截图，独立审查 #14 通过，等待站长验收。", EventViewRound),
	}
}

func botTask(id, title, status, sessionID, sessionLabel, icon, time string) *Task {
	return &Task{
		ID:           id,
		Title:        title,
		Status:       status,
		Round:        1,
		OwnerID:      ContactBotID,
		Owner:        "RoamBlocks 工程 Bot",
		RequesterID:  ContactMioID,
		Requester:    "Mio",
		SessionID:    sessionID,
		SessionLabel: sessionLabel,
		RelatedLabel: sessionLabel,
		SessionIcon:  icon,
		Time:         time,
	}
}

func mioTask(id, title, status, time string) *Task {
	return &Task{
		ID:           id,
		Title:        title,
		Status:       status,
		Round:        1,
		OwnerID:      ContactMioID,
		Owner:        "Mio",
		RequesterID:  ContactMioID,
		Requester:    "Mio",
		SessionID:    SessionMioMain,
		SessionLabel: "Mio",
		RelatedLabel: "Mio",
		SessionIcon:  "message-square",
		Time:         time,
	}
}

// newTasks 返回 21 项任务：定稿 04 明列的 10 项 + 11 项合成已完成历史任务，
// 使「1–10 / 21」分页可真实翻到第 2、3 页。
func newTasks() []*Task {
	t12 := &Task{
		ID:           "#12",
		Title:        "侧栏与看板去杂乱",
		Status:       TaskDoing,
		Round:        2,
		OwnerID:      ContactBotID,
		Owner:        "RoamBlocks 工程 Bot",
		RequesterID:  ContactMioID,
		Requester:    "Mio",
		SessionID:    SessionCoord,
		SessionLabel: "统筹 · 侧栏重构",
		RelatedLabel: "统筹 / 开发 · 侧栏重构",
		SessionIcon:  "git-branch",
		Time:         "18:40",
		Standard:     "左侧与右侧统一为无框文档流，禁止嵌套卡片与彩色药丸。会话历史使用固定底边分页条，长输出与说明用渐隐折叠，不裁切任何费用或警告。1440 与 390 视口下无横向溢出。",
		Worktree:     "wt/sidebar-cleanup",
		ReviewLine:   "独立审查 #14 已通过",
		ReviewOK:     true,
		Criteria: []Criterion{
			{Text: "Mio 与项目 Bots 物理隔离，执行会话缩进挂在统筹下", Done: true},
			{Text: "侧栏与看板去掉嵌套边框卡片（TONE-020 为 0）", Done: true},
			{Text: "1440×900 与 390×844 实图复核无裁切溢出", Done: true},
			{Text: "站长确认后批准热更新并保留 v0.3.15 快照", Done: false},
		},
		Background: "背景说明：本轮沿用 Tone UI v1.3 90/9/1 无框深色基线，图标统一为 Kubai Line（1.5px 描边）。历史会话列表改为底边固定 42px 分页条，避免无限滚动导致返回丢位或页脚漂移。后续前端迁移可直接按此结构拆分为组件。",
		Timeline:   task12Timeline(),
		Checks: []Check{
			{Name: "typecheck", Result: "通过 · 2.1s"},
			{Name: "guard.mjs all", Result: "0 告警"},
			{Name: "tone audit", Result: "MUST 0"},
		},
		ChecksOK: true,
		Files: []ChangedFile{
			{Path: "ui/tone/sidebar.css", Add: 18, Del: 9},
			{Path: "ui/tone/pager.tsx", Add: 12, Del: 4},
			{Path: "plugins/bridge/client.ts", Add: 4, Del: 5},
		},
	}

	tasks := []*Task{
		t12,
		// 进行中
		mioTask("#15", "同步 v10 规范至全量界面", TaskDoing, "19:18"),
		botTask("#16", "独立安全终端 PTY 接入方案", TaskDoing, SessionCoord, "统筹 · 桥接协议", "git-branch", "19:26"),
		// 待审查
		botTask("#14", "导航焦点与热更新", TaskReviewing, SessionReview, "独立审查 · #14", "shield", "19:31"),
		botTask("#13", "内置浏览器手机视口切换", TaskReviewing, SessionReview, "独立审查 · #14", "shield", "17:52"),
		// 已完成
		mioTask("#11", "物理隔离 Mio 与工作会话", TaskDone, "今天"),
		botTask("#10", "会话历史接入固定底边分页条", TaskDone, SessionCoord, "统筹 · 侧栏重构", "git-branch", "今天"),
		botTask("#9", "重构设置中心三组无框层级", TaskDone, SessionCoord, "统筹 · 输入框工具栏", "git-branch", "昨天"),
		botTask("#8", "Kubai Line 图标全量替换", TaskDone, SessionCoord, "统筹 · 输入框工具栏", "git-branch", "昨天"),
		mioTask("#7", "长区块 72px 渐隐折叠规范", TaskDone, "2 天前"),
	}
	// 合成历史任务（定稿 04 只列第 1 页 10 项，总数 21 项与分页需要其余 11 项）。
	tasks = append(tasks,
		botTask("#21", "修正会话历史分页键盘焦点", TaskDone, SessionCoord, "统筹 · 侧栏重构", "git-branch", "3 天前"),
		botTask("#20", "补齐命令面板快速跳转项", TaskDone, SessionCoord, "统筹 · 输入框工具栏", "git-branch", "4 天前"),
		mioTask("#19", "整理长期记忆候选标签", TaskDone, "5 天前"),
		botTask("#18", "核对原生窗口缩放最小尺寸", TaskDone, SessionCoord, "统筹 · 桥接协议", "git-branch", "6 天前"),
		botTask("#17", "统一空状态与重试提示", TaskDone, SessionCoord, "统筹 · 输入框工具栏", "git-branch", "1 周前"),
		botTask("#6", "整理定时计划失败重试说明", TaskDone, SessionCoord, "统筹 · 输入框工具栏", "git-branch", "1 周前"),
		botTask("#5", "校准深色主题弱文字对比度", TaskDone, SessionCoord, "统筹 · 侧栏重构", "git-branch", "2 周前"),
		botTask("#4", "清理设置中心旧版分组入口", TaskDone, SessionCoord, "统筹 · 侧栏重构", "git-branch", "2 周前"),
		botTask("#3", "补齐工作树 Diff 折叠规则", TaskDone, SessionCoord, "统筹 · 桥接协议", "git-branch", "3 周前"),
		mioTask("#2", "核对终端密码掩码显示", TaskDone, "3 周前"),
		mioTask("#1", "建立 18 页定稿对照清单", TaskDone, "1 个月前"),
	)
	return tasks
}

// ---------------------------------------------------------------------------
// 审批与版本数据
// ---------------------------------------------------------------------------

func newApprovals() []*Approval {
	return []*Approval{
		{
			ID:                "hot-update-14",
			Kind:              "hot-update",
			TaskID:            "#14",
			Title:             "正式环境热更新",
			ChatTitle:         "热更新到正式环境",
			Time:              "19:31",
			RequestedBy:       "RoamBlocks 工程 Bot",
			RequestedByID:     ContactBotID,
			Summary:           "RoamBlocks 工程 Bot 请求应用当前窗口 UI 插件，自动保留 v0.3.16 快照。",
			Detail:            "RoamBlocks 工程 Bot 请求应用当前窗口 UI 插件，自动保留 v0.3.16 快照。",
			Command:           "pi-roam --dir .local/pi-roam apply",
			RollbackNote:      "模拟成功后才保留当前版本快照，失败保持当前版本不变",
			Scope:             "当前工作台窗口 UI 插件，不重启会话进程",
			Hint:              "本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境",
			ReviewLine:        "独立审查已通过",
			ReviewOK:          true,
			ApproveLabel:      "批准并热更新",
			QueueApproveLabel: "批准",
			RejectLabel:       "拒绝",
			Status:            ApprovalPending,
		},
		{
			ID:                "dependency-xterm",
			Kind:              "dependency",
			TaskID:            "",
			Title:             "新增独立终端依赖包",
			ChatTitle:         "",
			Time:              "18:45",
			RequestedBy:       "开发",
			RequestedByID:     "",
			Summary:           "开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。",
			Detail:            "开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。",
			ApproveLabel:      "批准",
			QueueApproveLabel: "批准",
			RejectLabel:       "拒绝",
			Status:            ApprovalPending,
		},
	}
}

func newUpdateState() UpdateState {
	return UpdateState{
		CurrentVersion:   "v0.3.16",
		AvailableVersion: "v0.3.17",
		Changelog: []ChangelogItem{
			{Text: "修复独立 PTY 终端在 1440px 下缩放折行问题", Ref: "#16"},
			{Text: "右侧工作区新增项目文件与 Worktree Diff 视图", Ref: "#15"},
			{Text: "会话历史底边固定 42px 分页条支持键盘导航", Ref: "#10"},
		},
		Snapshots: []*Snapshot{
			{Version: "v0.3.16", State: SnapshotCurrent, Meta: "今天 14:12 · 92 个已验证文件"},
			{Version: "v0.3.15", State: SnapshotRollback, Meta: "昨天 21:05 · 上一稳定版快照"},
			{Version: "v0.3.14", State: SnapshotArchived, Meta: "3 天前 · 已归档快照"},
		},
	}
}

// ---------------------------------------------------------------------------
// 会话历史：定稿 8 条 + 120 条合成（当前 Bot 128 条），另 16 条 Mio（全部 144 条）
// ---------------------------------------------------------------------------

type agedHistory struct {
	entry HistoryEntry
	age   int // 相对现在的分钟数，用于合成条目与「全部」排序
}

var botHistoryPool = [][2]string{
	{"统筹 · 侧栏重构", "核对历史底边分页条高度与键盘焦点"},
	{"独立审查 · #14 导航焦点", "复核焦点环对比度与 Tab 顺序"},
	{"日常协作", "确认内置浏览器与终端入口位置"},
	{"统筹 · 输入框工具栏", "统一模型、思考档位与上下文环"},
	{"独立审查 · 深色对比度", "校准次要文字与 12px 下限"},
	{"统筹 · 定时计划迁移", "接入 Cron 摘要与失败重试"},
	{"记忆检索", "清理旧偏好并合并重复词条"},
	{"统筹 · 桥接协议", "WebSocket 断线重连与去重"},
	{"开发 · 侧栏重构", "移除嵌套边框并保留独立工作树"},
	{"独立审查 · #10 分页条", "核对 42px 分页条键盘导航"},
	{"统筹 · 设置中心", "整理角色与推理的默认档位"},
	{"统筹 · 工作树回收", "确认归档后清理临时工作树"},
	{"记忆整理", "合并重复偏好并记录版本"},
	{"独立审查 · #12 验收", "复核 1440×900 与 390×844 实图"},
	{"统筹 · 终端接入", "核对独立 PTY 密码掩码说明"},
	{"日常协作 · 周报", "整理本周进展与待验收事项"},
}

var mioHistoryPool = [][2]string{
	{"日常协作", "确认今日安排与提醒时间"},
	{"记忆检索", "整理长期偏好词条"},
	{"资料整理", "汇总本机文档要点"},
	{"日程安排", "调整本周计划与空闲时段"},
	{"周报摘要", "汇总项目进展与待办"},
	{"出行方案", "比较两种通勤时间与费用"},
	{"阅读清单", "整理待读文章与笔记"},
	{"预算回顾", "核对本月用量与提醒阈值"},
	{"提醒设置", "确认一次性提醒触发时间"},
	{"项目跟进", "查看 #12 任务最近活动"},
	{"记录整理", "归档已完成对话要点"},
	{"习惯回顾", "整理近期偏好变化"},
}

func historyTimeLabel(age int) string {
	days := age / (24 * 60)
	if days < 1 {
		return "今天"
	}
	if days < 30 {
		return fmt.Sprintf("%d 天前", days)
	}
	if days < 60 {
		return fmt.Sprintf("%d 周前", days/7)
	}
	return fmt.Sprintf("%d 个月前", days/30)
}

func newHistory() []HistoryEntry {
	aged := make([]agedHistory, 0, 144)

	// 定稿 02 明列的 8 条（当前 Bot 首页顺序）。
	explicit := []HistoryEntry{
		{ID: "h-001", SessionID: SessionCoord, ContactID: ContactBotID, Title: "统筹 · 侧栏重构", Desc: "去除嵌套边框，接入分页历史条", Time: "刚刚"},
		{ID: "h-002", SessionID: SessionReview, ContactID: ContactBotID, Title: "独立审查 · #14 导航焦点", Desc: "键盘可达性与对比度复核", Time: "8m"},
		{ID: "h-003", SessionID: SessionBotMain, ContactID: ContactBotID, Title: "日常协作", Desc: "确认内置浏览器与终端位置", Time: "18:40"},
		{ID: "h-004", ContactID: ContactBotID, Title: "统筹 · 输入框工具栏", Desc: "统一模型、思考档位与上下文环", Time: "昨天"},
		{ID: "h-005", ContactID: ContactBotID, Title: "独立审查 · 深色对比度", Desc: "正文字号 >=12px 与弱文校准", Time: "昨天"},
		{ID: "h-006", ContactID: ContactBotID, Title: "统筹 · 定时计划迁移", Desc: "接入 Cron 摘要与失败重试", Time: "2 天前"},
		{ID: "h-007", ContactID: ContactBotID, Title: "记忆检索", Desc: "清理旧偏好并合并重复词条", Time: "3 天前"},
		{ID: "h-008", ContactID: ContactBotID, Title: "统筹 · 桥接协议", Desc: "WebSocket 断线重连与去重", Time: "5 天前"},
	}
	explicitAges := []int{0, 8, 40, 24 * 60, 24*60 + 30, 2 * 24 * 60, 3 * 24 * 60, 5 * 24 * 60}
	for i, e := range explicit {
		aged = append(aged, agedHistory{entry: e, age: explicitAges[i]})
	}

	// 120 条合成 Bot 历史：6 天前起，每天一条。
	for i := 0; i < 120; i++ {
		pair := botHistoryPool[i%len(botHistoryPool)]
		age := (6 + i) * 24 * 60
		aged = append(aged, agedHistory{
			entry: HistoryEntry{
				ID:        fmt.Sprintf("h-%03d", 101+i),
				ContactID: ContactBotID,
				Title:     pair[0],
				Desc:      pair[1],
				Time:      historyTimeLabel(age),
			},
			age: age,
		})
	}

	// 16 条 Mio 历史：用于「全部」范围与搜索筛选。
	for i := 0; i < 16; i++ {
		pair := mioHistoryPool[i%len(mioHistoryPool)]
		age := 6*24*60 + 6*60 + i*9*60
		aged = append(aged, agedHistory{
			entry: HistoryEntry{
				ID:        fmt.Sprintf("hm-%02d", i+1),
				ContactID: ContactMioID,
				Title:     pair[0],
				Desc:      pair[1],
				Time:      historyTimeLabel(age),
			},
			age: age,
		})
	}

	sort.SliceStable(aged, func(i, j int) bool { return aged[i].age < aged[j].age })
	out := make([]HistoryEntry, len(aged))
	for i, a := range aged {
		out[i] = a.entry
	}
	return out
}

// newArchivedHistory 是「已归档 3 条旧会话」中可撤回的合成记录。
func newArchivedHistory() []HistoryEntry {
	return []HistoryEntry{
		{ID: "ha-01", ContactID: ContactBotID, Title: "统筹 · 片段清理", Desc: "归档旧会话并保留草稿", Time: "6 天前"},
		{ID: "ha-02", ContactID: ContactBotID, Title: "独立审查 · #8 图标替换", Desc: "核对 Kubai Line 描边与尺寸", Time: "1 周前"},
		{ID: "ha-03", ContactID: ContactBotID, Title: "统筹 · 监听核对", Desc: "核对仅监听 127.0.0.1", Time: "1 周前"},
	}
}

// ---------------------------------------------------------------------------
// 读取与计算
// ---------------------------------------------------------------------------

func normalizeTaskID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if !strings.HasPrefix(id, "#") {
		return "#" + id
	}
	return id
}

// Contact 返回联系人；找不到返回 nil。
func (d *Demo) Contact(id string) *Contact {
	for _, c := range d.Contacts {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// Session 返回会话；找不到返回 nil。
func (d *Demo) Session(id string) *Session {
	for _, s := range d.Sessions {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// Task 返回任务（自动把 "12" 归一为 "#12"）；找不到返回 nil。
func (d *Demo) Task(id string) *Task {
	id = normalizeTaskID(id)
	for _, t := range d.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Approval 返回待批事项；找不到返回 nil。
func (d *Demo) Approval(id string) *Approval {
	for _, a := range d.Approvals {
		if a != nil && a.ID == id {
			return a
		}
	}
	return nil
}

// ActiveSession 返回当前会话；默认回到 Mio 主对话。
func (d *Demo) ActiveSession() *Session {
	if s := d.Session(d.SessionID); s != nil && !s.Archived && !sessionProjectArchived(d, s) {
		return s
	}
	for _, s := range d.Sessions {
		if s != nil && !s.Archived && !sessionProjectArchived(d, s) {
			return s
		}
	}
	if len(d.Sessions) > 0 {
		return d.Sessions[0]
	}
	return nil
}

// ActiveTask 返回当前打开的任务详情；看板列表态返回 nil。
func (d *Demo) ActiveTask() *Task {
	if d.TaskID == "" {
		return nil
	}
	return d.Task(d.TaskID)
}

// Tabs 返回顶栏会话标签顺序：Mio、工程 Bot、统筹、开发、独立审查。
func (d *Demo) Tabs() []*Session {
	out := make([]*Session, 0, len(d.Sessions))
	for _, s := range d.Sessions {
		if s == nil || s.Archived || sessionProjectArchived(d, s) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// PrimarySession 返回联系人的主会话：Mio → mio-main，工程 Bot → bot-main。
func (d *Demo) PrimarySession(contactID string) *Session {
	for _, s := range d.Sessions {
		if s.ContactID != contactID {
			continue
		}
		if s.Kind == SessionKindMio || s.Kind == SessionKindBot {
			return s
		}
	}
	for _, s := range d.Sessions {
		if s.ContactID == contactID {
			return s
		}
	}
	return nil
}

// SessionsForContact 返回某联系人的全部会话（工程 Bot 含主聊、统筹、开发、独立审查）。
func (d *Demo) SessionsForContact(contactID string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s.ContactID == contactID {
			out = append(out, s)
		}
	}
	return out
}

// SubSessions 返回侧栏项目 Bot 下缩进显示的会话：统筹、开发 · 侧栏重构、独立审查 · #14。
func (d *Demo) SubSessions(contactID string) []*Session {
	var out []*Session
	for _, s := range d.Sessions {
		if s == nil || s.ContactID != contactID || s.Archived || sessionProjectArchived(d, s) {
			continue
		}
		if s.Kind == SessionKindCoord || s.Kind == SessionKindDev || s.Kind == SessionKindReview {
			out = append(out, s)
		}
	}
	return out
}

// RunningTasks 返回某负责人正在进行的任务；工程 Bot 初始为 #12、#16。
func (d *Demo) RunningTasks(contactID string) []*Task {
	var out []*Task
	for _, t := range d.Tasks {
		if t.Status == TaskDoing && t.OwnerID == contactID {
			out = append(out, t)
		}
	}
	return out
}

// RunningCount 返回某负责人正在进行的任务数。
func (d *Demo) RunningCount(contactID string) int {
	return len(d.RunningTasks(contactID))
}

// BackgroundRunningCount 是定稿「2 个运行中」的计数：工程 Bot 正在进行的任务数。
func (d *Demo) BackgroundRunningCount() int {
	return d.RunningCount(ContactBotID)
}

// BackgroundRunningTasks 是定稿「2 个运行中」展开后的任务列表。
func (d *Demo) BackgroundRunningTasks() []*Task {
	return d.RunningTasks(ContactBotID)
}

// TaskEvents 按视角返回 #12 等任务的时间线：
//   - EventViewActivity：01 右侧「活动」，旧→新（定稿 18:40、19:04 在前）。
//   - EventViewRound：11「多轮执行与补证」，新→旧（定稿 19:31、19:18、18:56 在前）。
//   - "all" 或其他：完整记录，旧→新。
func (d *Demo) TaskEvents(taskID, view string) []TaskEvent {
	t := d.Task(taskID)
	if t == nil {
		return nil
	}
	if view == EventViewActivity {
		out := make([]TaskEvent, 0, len(t.Timeline))
		for _, e := range t.Timeline {
			if e.View == EventViewActivity || e.View == EventViewBoth {
				out = append(out, e)
			}
		}
		return out
	}
	if view == EventViewRound {
		tmp := make([]TaskEvent, 0, len(t.Timeline))
		for _, e := range t.Timeline {
			if e.View == EventViewRound || e.View == EventViewBoth {
				tmp = append(tmp, e)
			}
		}
		out := make([]TaskEvent, len(tmp))
		for i := range tmp {
			out[i] = tmp[len(tmp)-1-i]
		}
		return out
	}
	out := make([]TaskEvent, len(t.Timeline))
	copy(out, t.Timeline)
	return out
}

// PendingApprovals 返回尚未决定的待批事项（初始 2 项）。
func (d *Demo) PendingApprovals() []*Approval {
	out := make([]*Approval, 0, len(d.Approvals))
	for _, a := range d.Approvals {
		if a.Status == ApprovalPending {
			out = append(out, a)
		}
	}
	return out
}

// PendingApprovalCount 返回待批事项数量（14 页「2 项待定」）。
func (d *Demo) PendingApprovalCount() int {
	return len(d.PendingApprovals())
}

// BoardView 返回当前筛选和页码下的看板分组与分页信息。
func (d *Demo) BoardView() BoardView {
	filter := d.BoardFilter
	if !validBoardFilter(filter) {
		filter = FilterAll
	}
	filtered := make([]*Task, 0, len(d.Tasks))
	for _, t := range d.Tasks {
		if filter == FilterAll || t.Status == filter {
			filtered = append(filtered, t)
		}
	}
	order := taskStatusOrder()
	ordered := make([]*Task, 0, len(filtered))
	for _, st := range order {
		for _, t := range filtered {
			if t.Status == st {
				ordered = append(ordered, t)
			}
		}
	}
	total := len(ordered)
	pages := (total + BoardPageSize - 1) / BoardPageSize
	if pages < 1 {
		pages = 1
	}
	page := d.BoardPage
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	from, to := 0, 0
	var rows []*Task
	if total > 0 {
		start := (page - 1) * BoardPageSize
		end := start + BoardPageSize
		if end > total {
			end = total
		}
		rows = ordered[start:end]
		from, to = start+1, end
	}
	var groups []TaskGroup
	for _, st := range order {
		var ts []*Task
		for _, t := range rows {
			if t.Status == st {
				ts = append(ts, t)
			}
		}
		if len(ts) > 0 {
			groups = append(groups, TaskGroup{Status: st, Label: st, Tasks: ts})
		}
	}
	return BoardView{
		Filter:   filter,
		Page:     page,
		PageSize: BoardPageSize,
		Pages:    pages,
		Total:    total,
		AllTotal: len(d.Tasks),
		From:     from,
		To:       to,
		Groups:   groups,
	}
}

// HistoryView 返回当前范围、搜索词和页码下的历史列表与分页信息。
// 空搜索时当前 Bot 为定稿的 128 条、1–25 / 128；「全部」为 144 条（含 Mio 的 16 条）。
func (d *Demo) HistoryView() HistoryView {
	scope := d.HistoryScope
	if scope != HistoryScopeCurrentBot && scope != HistoryScopeAll {
		scope = HistoryScopeCurrentBot
	}
	// 「当前 Bot」按活动会话所属项目 Bot 过滤；Mio 不是项目 Bot，只在
	// 「全部」范围出现，保持 02 与 17 的 128 条计数。动态项目 Bot 只看到
	// 自己的历史（#133）。
	contactID := ContactBotID
	if s := d.Session(d.SessionID); s != nil {
		if c := d.Contact(s.ContactID); c != nil && c.Kind == ContactKindBot {
			contactID = c.ID
		}
	}
	query := strings.TrimSpace(d.HistoryQuery)
	lowerQuery := strings.ToLower(query)
	matches := make([]HistoryEntry, 0, len(d.History))
	for _, e := range d.History {
		if scope == HistoryScopeCurrentBot && e.ContactID != contactID {
			continue
		}
		if lowerQuery != "" &&
			!strings.Contains(strings.ToLower(e.Title), lowerQuery) &&
			!strings.Contains(strings.ToLower(e.Desc), lowerQuery) {
			continue
		}
		matches = append(matches, e)
	}
	total := len(matches)
	pages := (total + HistoryPageSize - 1) / HistoryPageSize
	if pages < 1 {
		pages = 1
	}
	page := d.HistoryPage
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	from, to := 0, 0
	var items []HistoryEntry
	if total > 0 {
		start := (page - 1) * HistoryPageSize
		end := start + HistoryPageSize
		if end > total {
			end = total
		}
		items = make([]HistoryEntry, 0, end-start)
		items = append(items, matches[start:end]...)
		from, to = start+1, end
	}
	view := HistoryView{
		Scope:    scope,
		Query:    d.HistoryQuery,
		Page:     page,
		PageSize: HistoryPageSize,
		Pages:    pages,
		Total:    total,
		From:     from,
		To:       to,
		Items:    items,
	}
	if len(d.archived) > 0 {
		view.Undo = &UndoToast{
			Text:      fmt.Sprintf("已归档 %d 条旧会话", len(d.archived)),
			UndoLabel: "撤回",
			Count:     len(d.archived),
		}
	}
	return view
}

// UpdateHeadline 返回 14 页标题与副标题；未安装时对应定稿「v0.3.17 可用」。
// 拒绝后与回退后不再误称「已是最新」。
func (d *Demo) UpdateHeadline() (title, sub string) {
	flow := d.UpdateFlowState()
	if d.Update.AvailableVersion != "" {
		sub = "当前运行 " + d.Update.CurrentVersion + " · 仅站长点击后安装"
		if flow.Phase == UpdateFlowRejected {
			sub = "当前运行 " + d.Update.CurrentVersion + " · 热更新已拒绝，未执行模拟安装"
		}
		return d.Update.AvailableVersion + " 可用", sub
	}
	if flow.Phase == UpdateFlowRolledBack && flow.RolledBackVersion == d.Update.CurrentVersion {
		return d.Update.CurrentVersion + " 已回退运行",
			"当前运行 " + d.Update.CurrentVersion + " · 本地模拟回退，历史快照保留"
	}
	return d.Update.CurrentVersion + " 已是最新",
		"当前运行 " + d.Update.CurrentVersion + " · 已在本机演示生效"
}

// Snapshot 返回指定版本的快照；找不到返回 nil。
func (d *Demo) Snapshot(version string) *Snapshot {
	for _, s := range d.Update.Snapshots {
		if s.Version == version {
			return s
		}
	}
	return nil
}

// CanRollback 报告某快照当前是否可回退（仅「可回退」状态）。
func (d *Demo) CanRollback(version string) bool {
	s := d.Snapshot(version)
	return s != nil && s.State == SnapshotRollback
}

// Revision 返回演示状态的单调版本号；每次通过 Demo 方法修改都会递增。
func (d *Demo) Revision() uint64 { return d.rev }

// SetObserver 注册变化回调（demo_app.go 用它把版本写入可重绘的观察信号）。
func (d *Demo) SetObserver(fn func(uint64)) {
	d.observer = fn
}

// Touch 递增版本并通知观察者，用于直接修改导出字段之后触发重绘。
func (d *Demo) Touch() {
	d.bump()
}

func (d *Demo) bump() {
	d.rev++
	if d.observer != nil {
		d.observer(d.rev)
	}
}

// ---------------------------------------------------------------------------
// 导航与选中状态
// ---------------------------------------------------------------------------

func validNav(nav string) bool {
	switch nav {
	case NavChat, NavBoard, NavSchedule, NavMemory, NavUpdate, NavSettings:
		return true
	}
	return false
}

func validBoardFilter(filter string) bool {
	return validTaskFilter(filter)
}

func validPaneTab(tab string) bool {
	switch tab {
	case PaneBoard, PaneHistory, PaneBrowser, PaneTerminal, PaneFiles:
		return true
	}
	return false
}

// SelectNav 切换最左侧工作台入口；离开看板时同时清掉任务详情选中。
func (d *Demo) SelectNav(nav string) bool {
	if !validNav(nav) {
		return false
	}
	changed := d.Nav != nav
	d.Nav = nav
	if nav != NavBoard && d.TaskID != "" {
		d.TaskID = ""
		changed = true
	}
	if d.SessionID == "" {
		d.SessionID = SessionMioMain
		changed = true
	}
	if changed {
		d.bump()
	}
	return true
}

// OpenContact 打开联系人的主会话：Mio → mio-main，工程 Bot → bot-main。
func (d *Demo) OpenContact(contactID string) bool {
	s := d.PrimarySession(contactID)
	if s == nil {
		return false
	}
	return d.OpenSession(s.ID)
}

// OpenSession 打开会话；保留所有会话的草稿与 PaneTab。
// 已归档会话或已归档项目的会话不能通过任何入口重新打开（#129）。
func (d *Demo) OpenSession(sessionID string) bool {
	s := d.Session(sessionID)
	if s == nil || s.Archived || sessionProjectArchived(d, s) {
		return false
	}
	d.Nav = NavChat
	d.SessionID = sessionID
	d.TaskID = ""
	d.bump()
	return true
}

// OpenTask 打开任务详情（"12" 或 "#12"）；传空等价于返回看板列表。
func (d *Demo) OpenTask(taskID string) bool {
	id := normalizeTaskID(taskID)
	if id == "" {
		d.BackToBoard()
		return true
	}
	if d.Task(id) == nil {
		return false
	}
	d.Nav = NavBoard
	d.TaskID = id
	d.bump()
	return true
}

// BackToBoard 返回全局看板列表。
func (d *Demo) BackToBoard() {
	d.Nav = NavBoard
	d.TaskID = ""
	d.bump()
}

// SelectPane 切换当前会话右侧工具卡片的页签（board/history/browser/terminal/files）。
// 05、09、17 共用 bot-main 时，用它切换右栏即可保持同一会话与草稿。
func (d *Demo) SelectPane(tab string) bool {
	if !validPaneTab(tab) {
		return false
	}
	s := d.ActiveSession()
	if s == nil {
		return false
	}
	if s.PaneTab == tab {
		return true
	}
	s.PaneTab = tab
	d.bump()
	return true
}

// OpenHistoryEntry 打开历史记录对应的会话；没有会话关联时返回 false。
func (d *Demo) OpenHistoryEntry(entryID string) bool {
	for _, e := range d.History {
		if e.ID == entryID {
			if e.SessionID == "" {
				return false
			}
			return d.OpenSession(e.SessionID)
		}
	}
	for _, e := range d.archived {
		if e.ID == entryID {
			return false
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 看板与历史筛选、分页状态
// ---------------------------------------------------------------------------

// SetBoardFilter 切换看板筛选（全部/进行中/待审查/已完成）并回到第 1 页。
func (d *Demo) SetBoardFilter(filter string) bool {
	if !validBoardFilter(filter) {
		return false
	}
	if d.BoardFilter == filter && d.BoardPage == 1 {
		return true
	}
	d.BoardFilter = filter
	d.BoardPage = 1
	d.bump()
	return true
}

// SetBoardPage 切换看板页码；越界返回 false。
func (d *Demo) SetBoardPage(page int) bool {
	v := d.BoardView()
	if page < 1 || page > v.Pages {
		return false
	}
	if d.BoardPage == page {
		return true
	}
	d.BoardPage = page
	d.bump()
	return true
}

// SetHistoryScope 切换历史范围（当前 Bot / 全部）并回到第 1 页。
func (d *Demo) SetHistoryScope(scope string) bool {
	if scope != HistoryScopeCurrentBot && scope != HistoryScopeAll {
		return false
	}
	if d.HistoryScope == scope && d.HistoryPage == 1 {
		return true
	}
	d.HistoryScope = scope
	d.HistoryPage = 1
	d.bump()
	return true
}

// SetHistoryQuery 更新历史搜索词并回到第 1 页。
func (d *Demo) SetHistoryQuery(query string) bool {
	if d.HistoryQuery == query && d.HistoryPage == 1 {
		return true
	}
	d.HistoryQuery = query
	d.HistoryPage = 1
	d.bump()
	return true
}

// SetHistoryPage 切换历史页码；越界返回 false。
func (d *Demo) SetHistoryPage(page int) bool {
	v := d.HistoryView()
	if page < 1 || page > v.Pages {
		return false
	}
	if d.HistoryPage == page {
		return true
	}
	d.HistoryPage = page
	d.bump()
	return true
}

// UndoArchive 撤回最近一次归档的 3 条旧会话；可撤回记录为空时返回 false。
func (d *Demo) UndoArchive() bool {
	if len(d.archived) == 0 {
		return false
	}
	restored := d.archived
	d.archived = nil
	d.History = append(d.History, restored...)
	d.bump()
	return true
}

// ---------------------------------------------------------------------------
// 草稿、消息与模拟回复
// ---------------------------------------------------------------------------

func (d *Demo) nextMessageID() string {
	d.nextMsg++
	return fmt.Sprintf("msg-%d", d.nextMsg)
}

// authorForSession keeps the #60 global helper for other modules (#135) that
// only carry a session. Dynamic project Bot sessions call the Demo method
// d.authorForSession(s) so replies follow the owning Bot's name.
func authorForSession(s *Session) string {
	if s != nil && s.Kind == SessionKindMio {
		return "Mio"
	}
	return "RoamBlocks 工程 Bot"
}

func (d *Demo) authorForSession(s *Session) string {
	if s != nil && s.Kind == SessionKindMio {
		return "Mio"
	}
	if d != nil && s != nil {
		if c := d.Contact(s.ContactID); c != nil && c.Name != "" {
			return c.Name
		}
	}
	return "RoamBlocks 工程 Bot"
}

// Draft 返回会话当前草稿。
func (d *Demo) Draft(sessionID string) string {
	s := d.Session(sessionID)
	if s == nil {
		return ""
	}
	return s.Draft
}

// SetDraft 更新并保存会话草稿；切换会话、任务、看板、审批或版本都不清空。
func (d *Demo) SetDraft(sessionID, text string) bool {
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	if s.Draft == text {
		return true
	}
	s.Draft = text
	d.bump()
	return true
}

// SendDraft 发送当前草稿：trim 后非空才追加一条站长消息并清空草稿。
// 只追加本地消息，不自动生成回复；需要模拟回复时调用 AppendMockReply / StartMockReply。
func (d *Demo) SendDraft(sessionID string) bool {
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	text := strings.TrimSpace(s.Draft)
	if text == "" {
		return false
	}
	msg := &Message{
		ID:       d.nextMessageID(),
		Origin:   OriginUser,
		FromUser: true,
		Author:   "站长",
		Time:     "刚刚",
		Blocks:   []Block{prose(text)},
	}
	s.Messages = append(s.Messages, msg)
	s.Draft = ""
	d.bump()
	return true
}

// AppendMessage 直接追加一条消息（例如页面自备的重试结果）。
// 空字段会补齐 ID、作者、时间与 Origin("custom")。
func (d *Demo) AppendMessage(sessionID string, msg *Message) bool {
	s := d.Session(sessionID)
	if s == nil || msg == nil {
		return false
	}
	if msg.ID == "" {
		msg.ID = d.nextMessageID()
	}
	if msg.Origin == "" {
		msg.Origin = OriginCustom
	}
	if msg.Author == "" {
		if msg.FromUser {
			msg.Author = "站长"
		} else {
			msg.Author = d.authorForSession(s)
		}
	}
	if msg.Time == "" {
		msg.Time = "刚刚"
	}
	s.Messages = append(s.Messages, msg)
	d.bump()
	return true
}

// AppendMockReply 追加一条完整的本地模拟回复（Origin "mock"）。
// text 为空时使用默认短句。
func (d *Demo) AppendMockReply(sessionID, text string) *Message {
	s := d.Session(sessionID)
	if s == nil {
		return nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		text = "（本地模拟回复）已收到，本期只演示本机交互，不会发送到真实服务。"
	}
	msg := &Message{
		ID:     d.nextMessageID(),
		Origin: OriginMock,
		Author: d.authorForSession(s),
		Time:   "刚刚",
		Blocks: []Block{prose(text)},
	}
	s.Messages = append(s.Messages, msg)
	d.bump()
	return msg
}

// StartMockReply 追加一条流式本地模拟回复并置会话为生成中（Running=true）。
// 已存在流式回复时直接返回该条，不重复创建。
func (d *Demo) StartMockReply(sessionID string) *Message {
	s := d.Session(sessionID)
	if s == nil {
		return nil
	}
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Streaming {
			return s.Messages[i]
		}
	}
	msg := &Message{
		ID:        d.nextMessageID(),
		Origin:    OriginMock,
		Author:    d.authorForSession(s),
		Time:      "刚刚",
		Blocks:    []Block{prose("")},
		Streaming: true,
	}
	s.Messages = append(s.Messages, msg)
	s.Running = true
	d.bump()
	return msg
}

// AppendMockReplyChunk 向最后一条流式模拟回复追加文本。
func (d *Demo) AppendMockReplyChunk(sessionID, text string) bool {
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	var streaming *Message
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Streaming {
			streaming = s.Messages[i]
			break
		}
	}
	if streaming == nil {
		return false
	}
	appended := false
	for i := range streaming.Blocks {
		if streaming.Blocks[i].Kind == BlockProse {
			streaming.Blocks[i].Text += text
			appended = true
			break
		}
	}
	if !appended {
		streaming.Blocks = append(streaming.Blocks, prose(text))
	}
	d.bump()
	return true
}

// FinishMockReply 正常结束流式模拟回复（不标记 Stopped）。
func (d *Demo) FinishMockReply(sessionID string) bool {
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	changed := false
	for _, m := range s.Messages {
		if m.Streaming {
			m.Streaming = false
			changed = true
		}
	}
	if s.Running {
		s.Running = false
		changed = true
	}
	if changed {
		d.bump()
	}
	return changed
}

// StopGeneration 停止当前生成：Running=false，流式模拟回复保留已输出内容并标记 Stopped。
func (d *Demo) StopGeneration(sessionID string) bool {
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	changed := false
	if s.Running {
		s.Running = false
		changed = true
	}
	for _, m := range s.Messages {
		if m.Streaming {
			m.Streaming = false
			m.Stopped = true
			changed = true
		}
	}
	if changed {
		d.bump()
	}
	return changed
}

// ---------------------------------------------------------------------------
// 任务操作
// ---------------------------------------------------------------------------

func appendTaskEvent(t *Task, authorID, author, text, view string) {
	t.Timeline = append(t.Timeline, TaskEvent{
		AuthorID: authorID,
		Author:   author,
		Time:     "刚刚",
		Text:     text,
		View:     view,
	})
}

// SetCriterion 设置任务某条验收标准的完成状态。
func (d *Demo) SetCriterion(taskID string, index int, done bool) bool {
	t := d.Task(taskID)
	if t == nil || index < 0 || index >= len(t.Criteria) {
		return false
	}
	if t.Flow != nil && (t.Status == TaskDone || t.Status == TaskCancelled) {
		return false
	}
	if t.Criteria[index].Done == done {
		return true
	}
	t.Criteria[index].Done = done
	d.bump()
	return true
}

// ToggleCriterion 切换任务某条验收标准的完成状态。
func (d *Demo) ToggleCriterion(taskID string, index int) bool {
	t := d.Task(taskID)
	if t == nil || index < 0 || index >= len(t.Criteria) {
		return false
	}
	if t.Flow != nil && (t.Status == TaskDone || t.Status == TaskCancelled) {
		return false
	}
	t.Criteria[index].Done = !t.Criteria[index].Done
	d.bump()
	return true
}

// AddTaskNote 追加站长备注/验收意见；01 右侧「添加备注」与 11 底部输入共用。
func (d *Demo) AddTaskNote(taskID, text string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}

// ReturnTask 退回修改：新流程任务开启同一执行会话的下一轮返工；
// 旧演示任务保持原行为：状态回到进行中，轮次+1，并追加一条站长事件。
func (d *Demo) ReturnTask(taskID, reason string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Flow != nil && t.Status == TaskCancelled {
		return false
	}
	if t.Flow != nil && !t.Flow.FromLegacy {
		switch t.Status {
		case TaskDoing, TaskReviewing, TaskAwaitingAcceptance:
			trimmed := strings.TrimSpace(reason)
			// 刚从上一轮退回、本轮尚无任何执行进度时，重复的同原因退回不再开启新一轮。
			if t.Status == TaskDoing && t.Round > 1 &&
				t.Flow.LastReturnFrom == t.Round-1 && t.Flow.LastReturnReason == trimmed &&
				isFreshReworkExecution(t.Flow.execution(t.Round)) {
				return true
			}
			return d.ReturnTaskRound(t.ID, t.Round, reason)
		default:
			return false
		}
	}
	t.Status = TaskDoing
	t.Round++
	text := "退回修改"
	if reason = strings.TrimSpace(reason); reason != "" {
		text += "：" + reason
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}

// AcceptTask 验收结案：新流程任务走有条件验收（见 TaskAcceptance）；
// 旧演示任务保持原行为：状态改为已完成，全部验收标准勾选，并追加一条站长事件。
func (d *Demo) AcceptTask(taskID, note string) bool {
	t := d.Task(taskID)
	if t == nil {
		return false
	}
	if t.Flow != nil && t.Status == TaskCancelled {
		return false
	}
	if t.Flow != nil && !t.Flow.FromLegacy {
		return d.acceptTaskFlow(t, note)
	}
	t.Status = TaskDone
	for i := range t.Criteria {
		t.Criteria[i].Done = true
	}
	text := "验收结案"
	if note = strings.TrimSpace(note); note != "" {
		text += "：" + note
	}
	appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
	d.bump()
	return true
}

// CreateTask 新建一条本地演示任务：编号取当前最大值+1，默认进入排队，负责人 Mio。
// 需要开始执行时调用 StartTask；title 为空时返回 nil。
func (d *Demo) CreateTask(title string) *Task {
	return d.CreateTaskFlow(title, ContactMioID, SessionMioMain)
}

// ---------------------------------------------------------------------------
// 审批与版本操作
// ---------------------------------------------------------------------------

// ResolveApproval 批准或拒绝一条待批事项；只有待确认状态可改。
// 03 会话内确认卡与 14 待批队列引用同一条记录，因此两处同时更新；
// 关联任务时追加一条站长任务事件。
func (d *Demo) ResolveApproval(id string, approve bool) bool {
	a := d.Approval(id)
	if a == nil || a.Status != ApprovalPending {
		return false
	}
	if approve {
		a.Status = ApprovalApproved
	} else {
		a.Status = ApprovalRejected
	}
	if a.TaskID != "" {
		if t := d.Task(a.TaskID); t != nil {
			text := "拒绝 " + a.Title
			if approve {
				text = "批准 " + a.Title
			}
			appendTaskEvent(t, "owner", "站长", text, EventViewBoth)
		}
	}
	if a.Kind == "hot-update" {
		d.ensureUpdateFlowLocked()
		if approve {
			d.beginUpdateAttemptLocked()
		} else {
			f := &d.UpdateFlow
			f.Phase = UpdateFlowRejected
			f.RequestID = ""
			f.LastOutcome = ""
			f.LastError = ""
			f.CompletedVersion = ""
			f.Snoozed = false
			f.Sequence++
			d.updateFlowLive = false
		}
	}
	d.bump()
	return true
}

// Upgrade 兼容旧调用：按成功路径完成一次本地模拟安装。界面统一走
// ResolveApproval 后的模拟执行；本方法仍会补全审批与流程状态，不绕过结果记录。
func (d *Demo) Upgrade() bool {
	if strings.TrimSpace(d.Update.AvailableVersion) == "" {
		return false
	}
	d.ensureUpdateFlowLocked()
	if ap := d.Approval(UpdateApprovalID); ap != nil && ap.Status == ApprovalPending {
		if !d.ResolveApproval(UpdateApprovalID, true) {
			return false
		}
	}
	f := &d.UpdateFlow
	if f.Phase != UpdateFlowRunning || !d.updateFlowLive {
		if !d.beginUpdateAttemptLocked() {
			return false
		}
		d.bump()
	}
	prev := f.Outcome
	f.Outcome = UpdateOutcomeSuccess
	ok := d.CompleteUpdateExecution(f.RequestID)
	d.UpdateFlow.Outcome = prev
	return ok
}

// Rollback 本地演示回退到指定快照；只允许「可回退」快照。
// 会话、消息与草稿完全保留。
func (d *Demo) Rollback(version string) bool {
	target := d.Snapshot(strings.TrimSpace(version))
	if target == nil || target.State != SnapshotRollback {
		return false
	}
	for _, s := range d.Update.Snapshots {
		if s.State == SnapshotCurrent {
			s.State = SnapshotRollback
		}
	}
	target.State = SnapshotCurrent
	d.Update.CurrentVersion = target.Version
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	// 回退会让进行中的模拟请求过期，旧请求完成后不再生效。
	f.Sequence++
	f.RequestID = ""
	f.Phase = UpdateFlowRolledBack
	f.RolledBackVersion = target.Version
	f.LastOutcome = ""
	f.LastError = ""
	f.CompletedVersion = ""
	f.Snoozed = false
	d.updateFlowLive = false
	d.appendUpdateTaskEvent("回退到 " + target.Version + "（本地模拟）")
	d.bump()
	return true
}
