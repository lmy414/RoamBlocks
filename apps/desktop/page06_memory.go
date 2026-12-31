package main

// 长期记忆共享模型（#79 提供，#80 共用）。
//
// 18 条模拟记忆全部为合成内容，同时服务 06 页「长期记忆」右栏与 13 页
// 「记忆中心」：每条都有分类、摘要、详情、来源、时间和版本历史，可搜索。
// 页面通过 memoryStoreFor(a) 取得同一个 App 内的共享存储，不读写真实记忆、
// 文件或服务。
//
// API（package main，包内共用）：
//
//	store := memoryStoreFor(a)
//	store.All() []*Memory          // 18 条，按固定顺序
//	store.Count() int              // 18
//	store.Get(id) *Memory          // 按 ID 取一条，找不到返回 nil
//	store.Search(query) []*Memory  // 不区分大小写，搜索标题、摘要、详情、分类、来源和版本
//	store.Version() *ui.Signal[uint64] // 在绑定中读取即可跟随变更重绘
//	store.Touch()                  // 13 页修改字段后调用，通知已订阅的界面
//
// 单条记忆的方法：
//
//	m.ShortCategory() // 06 页脚标签：偏好 / 事项 / 约束 / 产品 / 交互
//	m.LongCategory()  // 13 页标签：个人偏好 / 事项资料 / 项目约束 / 产品规则 / 交互约定
//	m.CurrentVersion() // 当前版本号（版本历史的最后一条）
//
// Versions 按版本号从旧到新排列（v1 在前，当前版本在后）。13 页展示版本
// 历史时可倒序读取，并可在修改 m.Detail/Summary 后追加一条 MemoryVersion
// 再调用 store.Touch()。候选确认、忽略和归并属于 13 页自己的本地状态。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 记忆分类。每个分类在 06 页使用短标签，在 13 页使用长标签。
const (
	MemoryCategoryPreference  = "preference"  // 偏好 / 个人偏好
	MemoryCategoryFact        = "fact"        // 事项 / 事项资料
	MemoryCategoryConstraint  = "constraint"  // 约束 / 项目约束
	MemoryCategoryProduct     = "product"     // 产品 / 产品规则
	MemoryCategoryInteraction = "interaction" // 交互 / 交互约定
)

// MemoryVersion 是记忆的一条历史版本。
type MemoryVersion struct {
	Number int    // 版本号，从 1 开始
	Title  string // 版本标题，如「初始记录」「补充批量取消规则」「当前版本」
	Note   string // 可选备注，如「合并自会话 #12」
	Time   string // 显示时间，如「今天 17:40」「3 天前」
	Detail string // 该版本的内容
}

// Memory 是一条长期记忆。
type Memory struct {
	ID       string
	Title    string
	Summary  string // 06 页列表的简短说明
	Detail   string // 13 页详情的完整内容
	Category string // MemoryCategory* 之一
	Source   string // 来源，如「Mio」「RoamBlocks 工程 Bot」「会话 #12」
	Recency  string // 06 页脚的时间，如「今天」「2 天前」
	Versions []MemoryVersion
}

// ShortCategory 返回 06 页使用的短分类标签。
func (m *Memory) ShortCategory() string {
	switch m.Category {
	case MemoryCategoryPreference:
		return "偏好"
	case MemoryCategoryFact:
		return "事项"
	case MemoryCategoryConstraint:
		return "约束"
	case MemoryCategoryProduct:
		return "产品"
	case MemoryCategoryInteraction:
		return "交互"
	}
	return m.Category
}

// LongCategory 返回 13 页使用的长分类标签。
func (m *Memory) LongCategory() string {
	switch m.Category {
	case MemoryCategoryPreference:
		return "个人偏好"
	case MemoryCategoryFact:
		return "事项资料"
	case MemoryCategoryConstraint:
		return "项目约束"
	case MemoryCategoryProduct:
		return "产品规则"
	case MemoryCategoryInteraction:
		return "交互约定"
	}
	return m.Category
}

// CurrentVersion 返回当前版本号，即版本历史的最后一条。
func (m *Memory) CurrentVersion() int {
	if len(m.Versions) == 0 {
		return 0
	}
	return m.Versions[len(m.Versions)-1].Number
}

// MemoryStore 是一个 App 内的长期记忆存储，18 条初始数据全部为模拟内容。
type MemoryStore struct {
	items []*Memory
	rev   *ui.Signal[uint64]
}

func newMemoryStore() *MemoryStore {
	return &MemoryStore{items: seedMemories(), rev: ui.NewSignal(uint64(0))}
}

// memoryStoreFor 返回当前 App 的共享记忆存储；06 页和 13 页都通过它读取
// 同一份数据。
func memoryStoreFor(a *App) *MemoryStore {
	if s, ok := a.Local("memory.store", func() any { return newMemoryStore() }).(*MemoryStore); ok && s != nil {
		return s
	}
	return newMemoryStore()
}

// All 返回全部记忆，按固定顺序。
func (s *MemoryStore) All() []*Memory {
	return append([]*Memory(nil), s.items...)
}

// Count 返回记忆条数（初始为 18）。
func (s *MemoryStore) Count() int { return len(s.items) }

// Get 按 ID 取一条记忆，找不到时返回 nil。
func (s *MemoryStore) Get(id string) *Memory {
	for _, m := range s.items {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Version 是存储的变更版本信号，界面在绑定里读取它会跟随修改重绘。
func (s *MemoryStore) Version() *ui.Signal[uint64] { return s.rev }

// Touch 通知已订阅的界面重新读取：直接改记忆字段后调用。
func (s *MemoryStore) Touch() {
	if s != nil && s.rev != nil {
		s.rev.Set(s.rev.Peek() + 1)
	}
}

// Search 返回标题、摘要、详情、分类标签、来源、时间或任一版本内容匹配
// query 的记忆；query 为空时返回全部 18 条。
func (s *MemoryStore) Search(query string) []*Memory {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return s.All()
	}
	var out []*Memory
	for _, m := range s.items {
		if memoryMatches(m, q) {
			out = append(out, m)
		}
	}
	return out
}

func memoryMatches(m *Memory, lowerQuery string) bool {
	fields := []string{
		m.ID, m.Title, m.Summary, m.Detail, m.Category,
		m.ShortCategory(), m.LongCategory(), m.Source, m.Recency,
	}
	for _, v := range m.Versions {
		fields = append(fields, v.Title, v.Note, v.Time, v.Detail)
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), lowerQuery) {
			return true
		}
	}
	return false
}

func seedMemories() []*Memory {
	single := func(number int, title, time, detail string) []MemoryVersion {
		return []MemoryVersion{{Number: number, Title: title, Time: time, Detail: detail}}
	}
	return []*Memory{
		{
			ID: "mem-01", Title: "默认深色无框极简风格",
			Summary:  "严格遵循 90/9/1，用底色差与 1px 细线替代嵌套边框卡片。",
			Detail:   "严格遵循 Tone UI v1.3 90/9/1，用底色差与 1px 细线替代嵌套边框。",
			Category: MemoryCategoryPreference, Source: "Mio", Recency: "2 天前",
			Versions: []MemoryVersion{
				{Number: 1, Title: "初始记录", Time: "1 周前", Detail: "默认深色无框风格，减少卡片嵌套。"},
				{Number: 2, Title: "补充 90/9/1 配比", Time: "2 天前", Detail: "严格遵循 Tone UI v1.3 90/9/1，用底色差与 1px 细线替代嵌套边框。"},
			},
		},
		{
			ID: "mem-02", Title: "本地服务仅监听 127.0.0.1",
			Summary:  "禁止远程访问、自动部署或向外部发送会话内容。",
			Detail:   "所有本地服务仅监听 127.0.0.1，禁止远程访问、自动部署或向外部发送会话内容与凭据。",
			Category: MemoryCategoryConstraint, Source: "Mio", Recency: "5 天前",
			Versions: single(1, "初始记录", "5 天前", "所有本地服务仅监听 127.0.0.1，禁止远程访问、自动部署或向外部发送会话内容与凭据。"),
		},
		{
			ID: "mem-03", Title: "不展示虚构占位 Bot",
			Summary:  "工作台仅保留 Mio 与 RoamBlocks 工程 Bot，不加文档站或知识库。",
			Detail:   "工作台只保留真实联系人与项目 Bot，不展示文档站、知识库等虚构占位 Bot。",
			Category: MemoryCategoryProduct, Source: "Mio", Recency: "1 周前",
			Versions: single(1, "初始记录", "1 周前", "工作台只保留真实联系人与项目 Bot，不展示文档站、知识库等虚构占位 Bot。"),
		},
		{
			ID: "mem-04", Title: "高代价批量重置用 Pop Confirm",
			Summary:  "低代价可逆操作直接生效并提供 Undo Toast。",
			Detail:   "低代价且存在批量连续取消的场景直接生效并添加 Undo Toast；有一定代价的批量操作使用就地 Pop Confirm。",
			Category: MemoryCategoryInteraction, Source: "会话 #12", Recency: "今天",
			Versions: []MemoryVersion{
				{Number: 1, Title: "初始记录", Time: "1 周前", Detail: "批量重置前先弹出确认弹窗。"},
				{Number: 2, Title: "补充批量取消规则", Time: "3 天前", Detail: "低代价操作直接生效并提供 Undo Toast；批量重置使用就地确认。"},
				{Number: 3, Title: "当前版本", Note: "合并自会话 #12", Time: "今天 17:40", Detail: "低代价且存在批量连续取消的场景直接生效并添加 Undo Toast；有一定代价的批量操作使用就地 Pop Confirm。"},
			},
		},
		{
			ID: "mem-05", Title: "凭据只保存在本机环境变量",
			Summary:  "密钥、令牌与登录链接不写入仓库、日志或会话摘要。",
			Detail:   "凭据仅存放在本机环境变量和受限配置中，不提交到仓库、不写入日志或会话摘要。",
			Category: MemoryCategoryConstraint, Source: "Mio", Recency: "3 天前",
			Versions: single(1, "初始记录", "3 天前", "凭据仅存放在本机环境变量和受限配置中，不提交到仓库、不写入日志或会话摘要。"),
		},
		{
			ID: "mem-06", Title: "助手与工作台统一称 Mio",
			Summary:  "界面显示 Mio，仓库、目录与程序标识保留 RoamBlocks 历史名称。",
			Detail:   "助手和工作台对外统一称 Mio；仓库地址、目录与程序标识保留 RoamBlocks 历史名称。",
			Category: MemoryCategoryPreference, Source: "Mio", Recency: "3 天前",
			Versions: single(1, "初始记录", "3 天前", "助手和工作台对外统一称 Mio；仓库地址、目录与程序标识保留 RoamBlocks 历史名称。"),
		},
		{
			ID: "mem-07", Title: "产品目标自有服务器部署 Pi Roam",
			Summary:  "部署 Pi Roam 后安装本仓库插件包获得完整能力。",
			Detail:   "产品目标是自有服务器部署 Pi Roam 后安装本仓库插件包获得完整能力，现行仍只允许本机运行。",
			Category: MemoryCategoryProduct, Source: "Mio", Recency: "4 天前",
			Versions: single(1, "初始记录", "4 天前", "产品目标是自有服务器部署 Pi Roam 后安装本仓库插件包获得完整能力，现行仍只允许本机运行。"),
		},
		{
			ID: "mem-08", Title: "原生前端只使用本地模拟数据",
			Summary:  "页面不接入真实会话、模型、文件、终端或外部渠道。",
			Detail:   "Windows 原生前端页面只使用本地模拟数据与演示状态，不接入真实服务，不安装或热更新正式环境。",
			Category: MemoryCategoryConstraint, Source: "Mio", Recency: "6 天前",
			Versions: single(1, "初始记录", "6 天前", "Windows 原生前端页面只使用本地模拟数据与演示状态，不接入真实服务，不安装或热更新正式环境。"),
		},
		{
			ID: "mem-09", Title: "源码改动先核对具体实现依据",
			Summary:  "记录固定版本、源码位置、选用理由、适配差异和验证方法。",
			Detail:   "每个功能和源码改动先核对固定版本、源码位置、选用理由、适配差异和验证方法，缺少依据时继续调研。",
			Category: MemoryCategoryInteraction, Source: "Mio", Recency: "1 周前",
			Versions: single(1, "初始记录", "1 周前", "每个功能和源码改动先核对固定版本、源码位置、选用理由、适配差异和验证方法，缺少依据时继续调研。"),
		},
		{
			ID: "mem-10", Title: "提交先开 Issue 再走分支与 PR",
			Summary:  "禁止直接推送主干，合并前需独立审查和门禁检查。",
			Detail:   "遇到问题或需求先开本仓库 Issue，再建独立分支开发；所有代码经 PR 审查和门禁通过后合入 main。",
			Category: MemoryCategoryInteraction, Source: "Mio", Recency: "1 周前",
			Versions: single(1, "初始记录", "1 周前", "遇到问题或需求先开本仓库 Issue，再建独立分支开发；所有代码经 PR 审查和门禁通过后合入 main。"),
		},
		{
			ID: "mem-11", Title: "界面正文不小于 12px 且数字等宽",
			Summary:  "正文 12px 起，数字使用等宽数字并保持 90/9/1 比例。",
			Detail:   "界面正文不小于 12px，数字使用等宽数字，颜色按 90/9/1 分配，交互焦点清晰可见。",
			Category: MemoryCategoryProduct, Source: "Mio", Recency: "2 周前",
			Versions: single(1, "初始记录", "2 周前", "界面正文不小于 12px，数字使用等宽数字，颜色按 90/9/1 分配，交互焦点清晰可见。"),
		},
		{
			ID: "mem-12", Title: "每轮只做 TASKS 当前任务",
			Summary:  "任务以 TASKS.md 当前条目为准，不顺手做下一条。",
			Detail:   "每轮只做 TASKS.md 里当前这一条，不顺手做下一条；站长验收本期后再开始下一期。",
			Category: MemoryCategoryInteraction, Source: "Mio", Recency: "2 周前",
			Versions: single(1, "初始记录", "2 周前", "每轮只做 TASKS.md 里当前这一条，不顺手做下一条；站长验收本期后再开始下一期。"),
		},
		{
			ID: "mem-13", Title: "02 至 18 页统一使用深色主题",
			Summary:  "只有 01 页为浅色，其余页面跟随深色配色。",
			Detail:   "定稿主题 01 页为浅色，02 至 18 页统一使用深色配色，设计参考 1440×900。",
			Category: MemoryCategoryPreference, Source: "Mio", Recency: "2 周前",
			Versions: single(1, "初始记录", "2 周前", "定稿主题 01 页为浅色，02 至 18 页统一使用深色配色，设计参考 1440×900。"),
		},
		{
			ID: "mem-14", Title: "插件改造不触碰 Pi Roam 基座",
			Summary:  "RoamBlocks 插件保持独立，禁止修改 Pi Roam 基座。",
			Detail:   "改造对象仅限 RoamBlocks，禁止修改 Pi Roam 基座；插件组件需要错误边界，出错时退回内置界面。",
			Category: MemoryCategoryConstraint, Source: "Mio", Recency: "3 周前",
			Versions: single(1, "初始记录", "3 周前", "改造对象仅限 RoamBlocks，禁止修改 Pi Roam 基座；插件组件需要错误边界，出错时退回内置界面。"),
		},
		{
			ID: "mem-15", Title: "公开仓库不提交密钥与会话内容",
			Summary:  "提交前检查差异，排除密钥、登录链接、会话内容与日志。",
			Detail:   "仓库公开且历史永久，提交前检查差异，排除个人信息、会话内容、密钥、owner 登录链接、日志、.local/ 与 node_modules/。",
			Category: MemoryCategoryConstraint, Source: "Mio", Recency: "3 周前",
			Versions: single(1, "初始记录", "3 周前", "仓库公开且历史永久，提交前检查差异，排除个人信息、会话内容、密钥、owner 登录链接、日志、.local/ 与 node_modules/。"),
		},
		{
			ID: "mem-16", Title: "按钮用语用动词加对象",
			Summary:  "按钮与操作使用「动词 + 对象」，不用填充词和编号前缀。",
			Detail:   "界面文案使用简洁的「动词 + 对象」，不出现填充词、编号前缀和占位名称。",
			Category: MemoryCategoryPreference, Source: "Mio", Recency: "3 周前",
			Versions: single(1, "初始记录", "3 周前", "界面文案使用简洁的「动词 + 对象」，不出现填充词、编号前缀和占位名称。"),
		},
		{
			ID: "mem-17", Title: "窄窗口切换底部五栏导航",
			Summary:  "窗口 ≤768px 时隐藏侧栏，侧栏抽屉宽 84vw、上限 360px。",
			Detail:   "窗口窄于等于 768px 时切换底部五栏导航，侧栏改为 84vw 且上限 360px 的抽屉，支持遮罩和 Esc 关闭。",
			Category: MemoryCategoryProduct, Source: "Mio", Recency: "4 周前",
			Versions: single(1, "初始记录", "4 周前", "窗口窄于等于 768px 时切换底部五栏导航，侧栏改为 84vw 且上限 360px 的抽屉，支持遮罩和 Esc 关闭。"),
		},
		{
			ID: "mem-18", Title: "记忆修正保留版本历史",
			Summary:  "每次修正新增版本，旧版本可恢复，遗忘需明确确认。",
			Detail:   "记忆内容每次修正保留版本历史，可恢复到旧版本；遗忘与批量重置需要就地确认。",
			Category: MemoryCategoryFact, Source: "Mio", Recency: "4 周前",
			Versions: single(1, "初始记录", "4 周前", "记忆内容每次修正保留版本历史，可恢复到旧版本；遗忘与批量重置需要就地确认。"),
		},
	}
}
