package main

// 长期记忆共享模型（#79 提供，#80 共用，#136 扩展确认、范围、引用与持久化）。
//
// 18 条模拟记忆与 3 条候选记忆全部为合成内容，同时服务 06 页「长期记忆」
// 右栏、13 页「记忆中心」和 01 页 Mio 主聊的消息入口：每条记忆都有分类、
// 范围、摘要、详情、来源、时间和版本历史，可检索。页面通过 memoryStoreFor(a)
// 取得同一个 App 内的共享存储，不读写真实记忆、文件或服务。
//
// #136 在原有模型上增加：
//   - Scope 区分个人（personal）、项目（project）和事项（matter），带项目编号的
//     记忆只在同一项目的会话里参与召回，个人记忆全局可用。
//   - 候选记忆统一放进 MemoryStore，聊天入口和 13 页读写同一份记录，确认前
//     不参与任何引用或召回。
//   - MemoryCitation 与 Recall/Cite/OpenMemoryCitation/OpenMemoryCitationSource
//     供模拟回复展示引用、追溯来源，并供后续 #144 消息操作直接复用。
//   - 首次 memoryStoreFor(a) 注册 #130 的 workspace 扩展，保存记忆、候选与
//     13 页展示顺序；修改后 Touch() 合并落盘，ResetWorkspace() 恢复默认。
//
// API（package main，包内共用）：
//
//	store := memoryStoreFor(a)
//	store.All() []*Memory                    // 已确认记忆，按固定顺序
//	store.Active() []*Memory                 // 按 13 页展示顺序排列
//	store.Candidates() []*MemoryCandidate    // 候选记录（待确认/已忽略/已确认）
//	store.Get(id) *Memory                    // 按 ID 取一条已确认记忆
//	store.Candidate(id) *MemoryCandidate     // 按 ID 取一条候选
//	store.AddCandidate(c) *MemoryCandidate   // 从聊天或页面新增待确认候选
//	store.Search(query) []*Memory            // 不区分大小写，搜索标题、摘要、详情、分类、范围、来源和版本
//	store.Cite(id, version) (MemoryCitation, bool) // 只有已确认记忆可被引用
//	store.Recall(query, projectID, limit) []MemoryCitation // 只召回已确认且范围匹配的记忆
//	store.Version() *ui.Signal[uint64]       // 在绑定中读取即可跟随变更重绘
//	store.Touch()                            // 修改后通知界面并合并保存
//
// 单条记忆的方法：
//
//	m.ShortCategory() // 06 页脚标签：偏好 / 事项 / 约束 / 产品 / 交互
//	m.LongCategory()  // 13 页标签：个人偏好 / 事项资料 / 项目约束 / 产品规则 / 交互约定
//	m.ScopeLabel()    // 范围标签：个人 / 项目 / 事项
//	m.CurrentVersion() // 当前版本号（版本历史的最后一条）
//
// Versions 按版本号从旧到新排列（v1 在前，当前版本在后）。13 页展示版本
// 历史时倒序读取，并可在修改 m.Detail/Summary 后追加一条 MemoryVersion
// 再调用 store.Touch()。

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// MemoryStoreVersion 是工作台扩展 memory 的状态格式版本。
const MemoryStoreVersion = 1

// 记忆分类。每个分类在 06 页使用短标签，在 13 页使用长标签。
const (
	MemoryCategoryPreference  = "preference"  // 偏好 / 个人偏好
	MemoryCategoryFact        = "fact"        // 事项 / 事项资料
	MemoryCategoryConstraint  = "constraint"  // 约束 / 项目约束
	MemoryCategoryProduct     = "product"     // 产品 / 产品规则
	MemoryCategoryInteraction = "interaction" // 交互 / 交互约定
)

// 记忆范围（#136）。个人偏好全局可用，项目和事项带 ProjectID 时只在所属项目
// 会话里召回，实现不同项目之间的范围隔离。
const (
	MemoryScopePersonal = "personal"
	MemoryScopeProject  = "project"
	MemoryScopeMatter   = "matter"
)

// 候选状态（#136 从 13 页移入共享模型，聊天入口与 13 页共用同一份记录）。
const (
	p13CandPending   = 0
	p13CandIgnored   = 1
	p13CandConfirmed = 2
)

// MemoryVersion 是记忆的一条历史版本。
type MemoryVersion struct {
	Number int    `json:"number"`         // 版本号，从 1 开始
	Title  string `json:"title"`          // 版本标题，如「初始记录」「补充批量取消规则」「当前版本」
	Note   string `json:"note,omitempty"` // 可选备注，如「合并自会话 #12」
	Time   string `json:"time"`           // 显示时间，如「今天 17:40」「3 天前」
	Detail string `json:"detail"`         // 该版本的内容
}

// Memory 是一条已确认的长期记忆。
type Memory struct {
	ID              string          `json:"id"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`  // 06 页列表的简短说明
	Detail          string          `json:"detail"`   // 13 页详情的完整内容
	Category        string          `json:"category"` // MemoryCategory* 之一
	Scope           string          `json:"scope"`    // MemoryScope* 之一
	ProjectID       string          `json:"projectId,omitempty"`
	Source          string          `json:"source"` // 来源，如「Mio」「RoamBlocks 工程 Bot」「会话 #12」
	SourceSessionID string          `json:"sourceSessionId,omitempty"`
	SourceMessageID string          `json:"sourceMessageId,omitempty"`
	Recency         string          `json:"recency"` // 06 页脚的时间，如「今天」「2 天前」
	Versions        []MemoryVersion `json:"versions"`
}

// MemoryCandidate 是一条待确认或已处理的候选记忆。确认后写入 MemoryStore
// 并保留 MemoryID，忽略或确认都可用提示条里的「撤回」恢复。
type MemoryCandidate struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	Detail          string `json:"detail"`
	Category        string `json:"category"`
	Scope           string `json:"scope"`
	ProjectID       string `json:"projectId,omitempty"`
	Source          string `json:"source"`
	SourceSessionID string `json:"sourceSessionId,omitempty"`
	SourceMessageID string `json:"sourceMessageId,omitempty"`
	Time            string `json:"time"`
	Status          int    `json:"status"`
	MemoryID        string `json:"memoryId,omitempty"`
}

// p13Candidate 保留旧名称作为别名，原 13 页代码与测试仍可沿用。
type p13Candidate = MemoryCandidate

// MemoryCitation 是一条已确认记忆在某个版本上的引用快照。模拟回复和后续
// #144 的消息操作都用它展示引用与来源，并跳回记忆或原始消息。
type MemoryCitation struct {
	MemoryID        string `json:"memoryId"`
	Version         int    `json:"version"`
	Title           string `json:"title"`
	Detail          string `json:"detail"`
	Scope           string `json:"scope,omitempty"`
	ProjectID       string `json:"projectId,omitempty"`
	Source          string `json:"source"`
	SourceSessionID string `json:"sourceSessionId,omitempty"`
	SourceMessageID string `json:"sourceMessageId,omitempty"`
}

// SourceLabel 返回引用展示的来源文字。
func (c MemoryCitation) SourceLabel() string {
	if s := strings.TrimSpace(c.Source); s != "" {
		return s
	}
	return "本地记忆"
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

// ScopeLabel 返回记忆范围的中文标签。
func (m *Memory) ScopeLabel() string { return MemoryScopeLabel(m.Scope) }

// MemoryScopeLabel 把范围常量转为界面标签。
func MemoryScopeLabel(scope string) string {
	switch scope {
	case MemoryScopeProject:
		return "项目"
	case MemoryScopeMatter:
		return "事项"
	default:
		return "个人"
	}
}

// MemoryScopeOptions 是范围和筛选共用的顺序：个人、项目、事项。
var MemoryScopeOptions = []string{"个人", "项目", "事项"}

// MemoryScopeByIndex 把 0 至 2 的界面选项映射为范围常量。
func MemoryScopeByIndex(index int) string {
	switch index {
	case 1:
		return MemoryScopeProject
	case 2:
		return MemoryScopeMatter
	default:
		return MemoryScopePersonal
	}
}

// MemoryScopeIndex 把范围常量映射回 0 至 2 的界面选项。
func MemoryScopeIndex(scope string) int {
	switch scope {
	case MemoryScopeProject:
		return 1
	case MemoryScopeMatter:
		return 2
	default:
		return 0
	}
}

// MemoryCategoryForScope 是手动新增和聊天候选的默认分类：个人偏好、项目约束、
// 事项资料。站长明确选择范围后使用对应分类，不自动推断私人偏好。
func MemoryCategoryForScope(scope string) string {
	switch scope {
	case MemoryScopeProject:
		return MemoryCategoryConstraint
	case MemoryScopeMatter:
		return MemoryCategoryFact
	default:
		return MemoryCategoryPreference
	}
}

func validMemoryScope(scope string) bool {
	switch scope {
	case MemoryScopePersonal, MemoryScopeProject, MemoryScopeMatter:
		return true
	}
	return false
}

// CurrentVersion 返回当前版本号，即版本历史的最后一条。
func (m *Memory) CurrentVersion() int {
	if len(m.Versions) == 0 {
		return 0
	}
	return m.Versions[len(m.Versions)-1].Number
}

// MemoryStore 是一个 App 内的长期记忆存储，初始数据全部为模拟内容。
type MemoryStore struct {
	items      []*Memory
	candidates []*MemoryCandidate
	order      []string // 13 页展示顺序，持久化到 workspace 扩展 memory
	rev        *ui.Signal[uint64]
	app        *App
	restored   bool // 从本地演示存档恢复过，用于决定是否展示首屏初始提示条
	nextNumber int  // 下一个 mem-NN 编号游标，持久递增，删除后不复用旧编号
}

func newMemoryStore() *MemoryStore {
	items := seedMemories()
	return &MemoryStore{
		items:      items,
		candidates: seedCandidates(),
		order:      defaultMemoryOrder(items),
		nextNumber: memoryNextNumber(items),
		rev:        ui.NewSignal(uint64(0)),
	}
}

// memoryStoreFor 返回当前 App 的共享记忆存储；06 页、13 页和 01 页聊天入口
// 都通过它读取同一份数据。首次初始化时向 #130 工作台存储注册 memory 扩展，
// 已有存档会立即 Load，后续修改由 Touch 合并落盘。NewApp、测试和 -capture
// 使用内存存储，不读写任何用户文件。
func memoryStoreFor(a *App) *MemoryStore {
	return a.Local("memory.store", func() any {
		s := newMemoryStore()
		s.app = a
		if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key:   "memory",
			Save:  func() (any, error) { return s.Snapshot(), nil },
			Load:  func(raw json.RawMessage) error { return s.Restore(raw) },
			Reset: func() { s.Reset() },
		}); err != nil {
			// RegisterExtension 已调用 Reset 并让工作台进入只读诊断，内存默认值保留。
			s.restored = false
		}
		return s
	}).(*MemoryStore)
}

// All 返回全部已确认记忆，按固定顺序。
func (s *MemoryStore) All() []*Memory {
	return append([]*Memory(nil), s.items...)
}

// Count 返回已确认记忆条数（初始为 18）。
func (s *MemoryStore) Count() int { return len(s.items) }

// Get 按 ID 取一条已确认记忆，找不到时返回 nil。
func (s *MemoryStore) Get(id string) *Memory {
	for _, m := range s.items {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Candidates 返回候选记忆的只读快照切片。
func (s *MemoryStore) Candidates() []*MemoryCandidate {
	return append([]*MemoryCandidate(nil), s.candidates...)
}

// Candidate 按 ID 取一条候选，找不到返回 nil。
func (s *MemoryStore) Candidate(id string) *MemoryCandidate {
	for _, c := range s.candidates {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// PendingCandidates 返回待确认候选，顺序与存储一致。
func (s *MemoryStore) PendingCandidates() []*MemoryCandidate {
	var out []*MemoryCandidate
	for _, c := range s.candidates {
		if c.Status == p13CandPending {
			out = append(out, c)
		}
	}
	return out
}

func (s *MemoryStore) nextCandidateID() string {
	for n := 1; n < 1000; n++ {
		id := fmt.Sprintf("cand-%02d", n)
		if s.Candidate(id) == nil {
			return id
		}
	}
	return "cand-extra"
}

// AddCandidate 新增一条待确认候选记忆；空 ID、默认范围与空时间自动补齐。
// 只写入本地模拟存储并 Touch 通知界面与落盘，不代表已确认记忆。
func (s *MemoryStore) AddCandidate(c MemoryCandidate) *MemoryCandidate {
	if strings.TrimSpace(c.ID) == "" || s.Candidate(c.ID) != nil {
		c.ID = s.nextCandidateID()
	}
	if !validMemoryScope(c.Scope) {
		c.Scope = MemoryScopeMatter
	}
	if c.Scope == MemoryScopePersonal {
		c.ProjectID = ""
	}
	if c.Category == "" {
		c.Category = MemoryCategoryForScope(c.Scope)
	}
	if strings.TrimSpace(c.Time) == "" {
		c.Time = "刚刚"
	}
	if strings.TrimSpace(c.Summary) == "" {
		c.Summary = memorySummaryFromDetail(c.Detail)
	}
	cp := c
	cp.Status = p13CandPending
	cp.MemoryID = ""
	s.candidates = append(s.candidates, &cp)
	s.Touch()
	return &cp
}

func memorySummaryFromDetail(detail string) string {
	text := strings.TrimSpace(strings.ReplaceAll(detail, "\n", " "))
	runes := []rune(text)
	if len(runes) > 60 {
		return string(runes[:60]) + "…"
	}
	if text == "" {
		return "来自对话的候选记忆"
	}
	return text
}

// NextMemoryID 返回下一个 mem-NN 编号。游标只增不减，删除记忆后也不复用旧编号，
// 避免旧的引用跳到另一个项目或另一条新记忆。
func (s *MemoryStore) NextMemoryID() string {
	if s.nextNumber < 1 {
		s.nextNumber = memoryNextNumber(s.items)
	}
	for {
		id := fmt.Sprintf("mem-%02d", s.nextNumber)
		s.nextNumber++
		if s.Get(id) == nil {
			return id
		}
	}
}

func memoryNextNumber(items []*Memory) int {
	max := 0
	for _, m := range items {
		if m == nil || !strings.HasPrefix(m.ID, "mem-") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(m.ID, "mem-"))
		if err == nil && n > max {
			max = n
		}
	}
	if max < 18 {
		max = 18
	}
	return max + 1
}

// Version 是存储的变更版本信号，界面在绑定里读取它会跟随修改重绘。
func (s *MemoryStore) Version() *ui.Signal[uint64] { return s.rev }

// Touch 通知已订阅的界面重新读取，并通知工作台存储合并落盘。
func (s *MemoryStore) Touch() {
	if s == nil {
		return
	}
	if s.rev != nil {
		s.rev.Set(s.rev.Peek() + 1)
	}
	if s.app != nil {
		if st := workspaceStoreIfPresent(s.app); st != nil {
			_ = st.Touch()
		}
	}
}

// Search 返回标题、摘要、详情、分类标签、范围、来源、时间或任一版本内容匹配
// query 的已确认记忆；query 为空时返回全部记忆。候选记忆不在 Search 内。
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
		m.ShortCategory(), m.LongCategory(), m.ScopeLabel(), m.Scope,
		m.ProjectID, m.Source, m.Recency,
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

// Active 返回按 13 页展示顺序排列的全部已确认记忆。
func (s *MemoryStore) Active() []*Memory {
	var out []*Memory
	seen := map[string]bool{}
	for _, id := range s.order {
		if m := s.Get(id); m != nil && !seen[id] {
			out = append(out, m)
			seen[id] = true
		}
	}
	for _, m := range s.items {
		if !seen[m.ID] {
			out = append(out, m)
			seen[m.ID] = true
		}
	}
	return out
}

func (s *MemoryStore) orderIndexOf(id string) int {
	for i, v := range s.order {
		if v == id {
			return i
		}
	}
	return -1
}

func (s *MemoryStore) removeOrder(id string) int {
	idx := s.orderIndexOf(id)
	if idx < 0 {
		return -1
	}
	s.order = append(s.order[:idx], s.order[idx+1:]...)
	return idx
}

func (s *MemoryStore) insertOrder(idx int, id string) {
	if id == "" || s.orderIndexOf(id) >= 0 || s.Get(id) == nil {
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx > len(s.order) {
		idx = len(s.order)
	}
	s.order = append(s.order, "")
	copy(s.order[idx+1:], s.order[idx:])
	s.order[idx] = id
}

func (s *MemoryStore) prependOrder(id string) {
	if id == "" || s.orderIndexOf(id) >= 0 || s.Get(id) == nil {
		return
	}
	s.order = append([]string{id}, s.order...)
}

func defaultMemoryOrder(items []*Memory) []string {
	// 13 页定稿的首屏把「高代价批量重置用 Pop Confirm」放在第一位选中，
	// 第二条是「默认深色无框极简风格」；其余记忆按共享模型的固定顺序接在后面。
	order := []string{}
	seen := map[string]bool{}
	for _, id := range []string{"mem-04", "mem-01"} {
		for _, m := range items {
			if m.ID == id && !seen[id] {
				order = append(order, id)
				seen[id] = true
			}
		}
	}
	for _, m := range items {
		if !seen[m.ID] {
			order = append(order, m.ID)
			seen[m.ID] = true
		}
	}
	return order
}

func normalizeMemoryOrder(saved []string, items []*Memory) []string {
	order := []string{}
	seen := map[string]bool{}
	exists := map[string]bool{}
	for _, m := range items {
		exists[m.ID] = true
	}
	for _, id := range saved {
		if id != "" && exists[id] && !seen[id] {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, m := range items {
		if !seen[m.ID] {
			order = append(order, m.ID)
			seen[m.ID] = true
		}
	}
	return order
}

func copyMemoryVersion(v MemoryVersion) MemoryVersion { return v }

func copyMemoryDeep(m *Memory) *Memory {
	if m == nil {
		return nil
	}
	out := *m
	out.Versions = make([]MemoryVersion, len(m.Versions))
	for i, v := range m.Versions {
		out.Versions[i] = copyMemoryVersion(v)
	}
	return &out
}

func copyCandidateDeep(c *MemoryCandidate) *MemoryCandidate {
	if c == nil {
		return nil
	}
	out := *c
	return &out
}

// memoryStoreRecord 是 workspace 扩展 memory 保存的 JSON 结构。
type memoryStoreRecord struct {
	Version    int                `json:"version"`
	Items      []*Memory          `json:"items"`
	Candidates []*MemoryCandidate `json:"candidates"`
	Order      []string           `json:"order,omitempty"`
	NextNumber int                `json:"nextNumber,omitempty"`
}

// Snapshot 返回可序列化的记忆、候选与展示顺序副本，供 workspace 扩展保存。
func (s *MemoryStore) Snapshot() memoryStoreRecord {
	rec := memoryStoreRecord{
		Version:    MemoryStoreVersion,
		Items:      make([]*Memory, 0, len(s.items)),
		Candidates: make([]*MemoryCandidate, 0, len(s.candidates)),
		Order:      append([]string(nil), s.order...),
		NextNumber: s.nextNumber,
	}
	for _, m := range s.items {
		rec.Items = append(rec.Items, copyMemoryDeep(m))
	}
	for _, c := range s.candidates {
		rec.Candidates = append(rec.Candidates, copyCandidateDeep(c))
	}
	return rec
}

// Restore 从工作台扩展读取记忆和候选。结构校验失败时返回错误，不修改内存
// 默认值，由工作台存储转入只读保护或调用 Reset 恢复初始数据。
func (s *MemoryStore) Restore(raw json.RawMessage) error {
	var rec memoryStoreRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return fmt.Errorf("memory: decode: %w", err)
	}
	if rec.Version != MemoryStoreVersion {
		return fmt.Errorf("memory: unsupported version %d", rec.Version)
	}
	// 删空全部记忆后的空集合是合法状态，不回填样例，也不判为损坏。
	if rec.Items == nil {
		return errors.New("memory: missing items")
	}
	items := make([]*Memory, 0, len(rec.Items))
	seenMem := map[string]bool{}
	for i, m := range rec.Items {
		if m == nil || strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Title) == "" {
			return fmt.Errorf("memory: item %d invalid", i)
		}
		if seenMem[m.ID] {
			return fmt.Errorf("memory: duplicate id %q", m.ID)
		}
		if len(m.Versions) == 0 {
			return fmt.Errorf("memory: %q has no versions", m.ID)
		}
		if !validMemoryScope(m.Scope) {
			return fmt.Errorf("memory: %q has invalid scope %q", m.ID, m.Scope)
		}
		if m.Scope == MemoryScopePersonal {
			m.ProjectID = ""
		}
		seenMem[m.ID] = true
		items = append(items, copyMemoryDeep(m))
	}
	candidates := make([]*MemoryCandidate, 0, len(rec.Candidates))
	seenCand := map[string]bool{}
	for i, c := range rec.Candidates {
		if c == nil || strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Title) == "" {
			return fmt.Errorf("memory: candidate %d invalid", i)
		}
		if seenCand[c.ID] {
			return fmt.Errorf("memory: duplicate candidate id %q", c.ID)
		}
		if c.Status < p13CandPending || c.Status > p13CandConfirmed {
			return fmt.Errorf("memory: candidate %q invalid status %d", c.ID, c.Status)
		}
		if !validMemoryScope(c.Scope) {
			return fmt.Errorf("memory: candidate %q has invalid scope %q", c.ID, c.Scope)
		}
		if c.Scope == MemoryScopePersonal {
			c.ProjectID = ""
		}
		if c.Category == "" {
			c.Category = MemoryCategoryForScope(c.Scope)
		}
		seenCand[c.ID] = true
		candidates = append(candidates, copyCandidateDeep(c))
	}
	order := normalizeMemoryOrder(rec.Order, items)
	next := rec.NextNumber
	if minNext := memoryNextNumber(items); next < minNext {
		next = minNext
	}
	s.items = items
	s.candidates = candidates
	s.order = order
	s.nextNumber = next
	s.restored = true
	if s.rev != nil {
		s.rev.Set(s.rev.Peek() + 1)
	}
	return nil
}

// Reset 恢复 18 条初始记忆、3 条初始候选与默认展示顺序。由工作台存储的
// 安全重置、扩展加载失败和测试调用。
func (s *MemoryStore) Reset() {
	items := seedMemories()
	s.items = items
	s.candidates = seedCandidates()
	s.order = defaultMemoryOrder(items)
	s.nextNumber = memoryNextNumber(items)
	s.restored = false
	if s.app != nil {
		delete(s.app.locals, "page13")
		delete(s.app.locals, "memory.chatEntry")
		if sig, ok := s.app.locals["memory.focus"].(*ui.Signal[string]); ok {
			sig.Set("")
		}
	}
	if s.rev != nil {
		s.rev.Set(s.rev.Peek() + 1)
	}
}

// ---------------------------------------------------------------------------
// 引用、召回与来源跳转（#136 提供，供模拟回复和 #144 消息操作复用）

// Cite 返回指定记忆和版本的引用快照。只有已确认记忆可以引用，version 为 0
// 或负数时取当前版本；候选记忆或不存在版本返回 false。
func (s *MemoryStore) Cite(memoryID string, version int) (MemoryCitation, bool) {
	if s == nil {
		return MemoryCitation{}, false
	}
	m := s.Get(memoryID)
	if m == nil || len(m.Versions) == 0 {
		return MemoryCitation{}, false
	}
	if version <= 0 {
		version = m.CurrentVersion()
	}
	for _, v := range m.Versions {
		if v.Number == version {
			return MemoryCitation{
				MemoryID:        m.ID,
				Version:         v.Number,
				Title:           m.Title,
				Detail:          v.Detail,
				Scope:           m.Scope,
				ProjectID:       m.ProjectID,
				Source:          m.Source,
				SourceSessionID: m.SourceSessionID,
				SourceMessageID: m.SourceMessageID,
			}, true
		}
	}
	return MemoryCitation{}, false
}

// MemoryProjectForSession 返回会话明确所属的项目编号：只有项目 Bot 会话取
// Contact.ID。Mio 主聊、未知会话和没有项目身份的会话返回空串，只召回明确
// 授权的个人记忆，不把主聊默认认作 RoamBlocks，也不让跨项目记忆泄漏。
func MemoryProjectForSession(d *Demo, sessionID string) string {
	if d == nil {
		return ""
	}
	sess := d.Session(sessionID)
	if sess == nil {
		return ""
	}
	c := d.Contact(sess.ContactID)
	if c != nil && c.Kind == ContactKindBot && !d.ProjectArchived(c.ID) {
		return c.ID
	}
	return ""
}

// MemoryVisibleInProject 判断记忆是否可在指定项目范围召回：只有明确标记为
// 个人的记忆全局可用。项目与事项记忆必须带有项目编号，并且只在同一项目的
// 会话里可见。项目缺失、非法范围或未知会话都不会扩大可见范围。
func MemoryVisibleInProject(m *Memory, projectID string) bool {
	if m == nil {
		return false
	}
	if m.Scope == MemoryScopePersonal {
		return true
	}
	if m.Scope != MemoryScopeProject && m.Scope != MemoryScopeMatter {
		return false
	}
	pid := strings.TrimSpace(m.ProjectID)
	want := strings.TrimSpace(projectID)
	if pid == "" || want == "" {
		return false
	}
	return pid == want
}

func memoryQueryTerms(query string) []string {
	var terms []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			terms = append(terms, b.String())
			b.Reset()
		}
	}
	for _, r := range strings.ToLower(strings.TrimSpace(query)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return terms
}

func memoryRecallScore(m *Memory, q string) int {
	if m == nil || q == "" {
		return 0
	}
	title := strings.ToLower(m.Title)
	summary := strings.ToLower(m.Summary)
	detail := strings.ToLower(m.Detail)
	category := strings.ToLower(m.LongCategory() + " " + m.ShortCategory())
	scope := strings.ToLower(m.ScopeLabel())
	score := 0
	if len([]rune(title)) >= 2 && strings.Contains(q, title) {
		score += 12
	}
	if len([]rune(q)) >= 2 && strings.Contains(title, q) {
		score += 8
	}
	if len([]rune(q)) >= 2 {
		if strings.Contains(summary, q) {
			score += 3
		}
		if strings.Contains(detail, q) {
			score += 2
		}
	}
	for _, term := range memoryQueryTerms(q) {
		if len([]rune(term)) < 2 {
			continue
		}
		switch {
		case strings.Contains(title, term):
			score += 5
		case strings.Contains(summary, term):
			score += 3
		case strings.Contains(detail, term):
			score += 2
		case strings.Contains(category, term) || strings.Contains(scope, term):
			score++
		}
	}
	for _, v := range m.Versions {
		if len([]rune(q)) >= 2 && strings.Contains(strings.ToLower(v.Title+" "+v.Note+" "+v.Detail), q) {
			score++
		}
	}
	return score
}

// Recall 按查询和项目范围召回可引用的已确认记忆。未确认候选不在 items 中，
// 永不参与引用；带项目编号的记忆只在同一项目可见。
func (s *MemoryStore) Recall(query, projectID string, limit int) []MemoryCitation {
	if s == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	type scored struct {
		idx   int
		score int
		m     *Memory
	}
	var hits []scored
	for i, m := range s.items {
		if !MemoryVisibleInProject(m, projectID) {
			continue
		}
		if sc := memoryRecallScore(m, q); sc > 0 {
			hits = append(hits, scored{idx: i, score: sc, m: m})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score == hits[j].score {
			return hits[i].idx < hits[j].idx
		}
		return hits[i].score > hits[j].score
	})
	if limit <= 0 {
		limit = 3
	}
	var out []MemoryCitation
	seen := map[string]bool{}
	for _, h := range hits {
		if len(out) >= limit {
			break
		}
		if seen[h.m.ID] {
			continue
		}
		if c, ok := s.Cite(h.m.ID, 0); ok {
			out = append(out, c)
			seen[h.m.ID] = true
		}
	}
	return out
}

// RecallMemories 是模拟回复和 #144 消息操作的统一召回入口：解析会话所属项目，
// 只返回当前已确认且范围匹配的记忆引用。
func RecallMemories(store *MemoryStore, d *Demo, sessionID, query string, limit int) []MemoryCitation {
	if store == nil {
		return nil
	}
	return store.Recall(query, MemoryProjectForSession(d, sessionID), limit)
}

// MemoryProjectName 返回项目显示名称，找不到时回退到编号或默认名称。
func MemoryProjectName(d *Demo, projectID string) string {
	id := strings.TrimSpace(projectID)
	if d != nil && id != "" {
		if c := d.Contact(id); c != nil && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
	}
	if id == ContactBotID {
		return "RoamBlocks 工程 Bot"
	}
	if id == "" {
		return "未指定项目"
	}
	return id
}

// MemoryDefaultProjectID 返回新增项目范围记忆时的默认项目编号。
func MemoryDefaultProjectID(d *Demo) string {
	if d == nil {
		return ""
	}
	if c := d.Contact(ContactBotID); c != nil && c.Kind == ContactKindBot && !d.ProjectArchived(ContactBotID) {
		return ContactBotID
	}
	for _, b := range d.ProjectBots() {
		if b != nil {
			return b.ID
		}
	}
	for _, b := range d.AllProjectBots() {
		if b != nil {
			return b.ID
		}
	}
	return ""
}

// MemoryProjectOptions 返回可用于选择项目范围的项目 Bot 列表。
func MemoryProjectOptions(d *Demo) []*Contact {
	if d == nil {
		return nil
	}
	opts := d.ProjectBots()
	if len(opts) == 0 {
		opts = d.AllProjectBots()
	}
	return opts
}

// memoryFocusSignal 保存当前高亮的来源消息编号，供聊天页显示「记忆来源」。
func memoryFocusSignal(a *App) *ui.Signal[string] {
	return a.Local("memory.focus", func() any { return ui.NewSignal("") }).(*ui.Signal[string])
}

// MemoryCandidateCitation 把候选记忆的来源字段转为可跳转引用的最小信息。
func MemoryCandidateCitation(c *MemoryCandidate) MemoryCitation {
	if c == nil {
		return MemoryCitation{}
	}
	return MemoryCitation{
		Title: c.Title, Detail: c.Detail, Scope: c.Scope, ProjectID: c.ProjectID,
		Source: c.Source, SourceSessionID: c.SourceSessionID, SourceMessageID: c.SourceMessageID,
	}
}

// MemoryCitationFromMemory 把已确认记忆转为当前版本引用，供来源或 #144 使用。
func MemoryCitationFromMemory(m *Memory) (MemoryCitation, bool) {
	if m == nil || len(m.Versions) == 0 {
		return MemoryCitation{}, false
	}
	v := m.Versions[len(m.Versions)-1]
	return MemoryCitation{
		MemoryID: m.ID, Version: v.Number, Title: m.Title, Detail: v.Detail,
		Scope: m.Scope, ProjectID: m.ProjectID, Source: m.Source,
		SourceSessionID: m.SourceSessionID, SourceMessageID: m.SourceMessageID,
	}, true
}

// OpenMemoryCitation 从引用跳转到 13 页并选中对应记忆，恢复原筛选和页码。
// 记忆已被删除时返回 false。后续 #144 可直接调用。
func OpenMemoryCitation(a *App, c MemoryCitation) bool {
	if a == nil || strings.TrimSpace(c.MemoryID) == "" {
		return false
	}
	if !p13FocusMemoryByID(a, c.MemoryID) {
		return false
	}
	if a.Page() != 13 {
		a.GoTo(13)
	}
	return true
}

func memoryMessageExists(d *Demo, sessionID, messageID string) bool {
	if d == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(messageID) == "" {
		return false
	}
	sess := d.Session(sessionID)
	if sess == nil {
		return false
	}
	for _, m := range sess.Messages {
		if m != nil && m.ID == messageID {
			return true
		}
	}
	return false
}

// OpenMemoryCitationSource 从引用或记忆跳回原始会话消息，设置来源消息高亮并
// 通过 #127 的统一会话入口打开对应聊天页。源会话或源消息不存在时回落到记忆
// 详情，记忆也已删除时返回 false。后续 #144 可直接调用。
func OpenMemoryCitationSource(a *App, c MemoryCitation) bool {
	if a == nil {
		return false
	}
	if c.SourceSessionID != "" {
		d := a.Demo()
		if memoryMessageExists(d, c.SourceSessionID, c.SourceMessageID) {
			memoryFocusSignal(a).Set(c.SourceMessageID)
			memoryRequestReveal(a, c.SourceMessageID)
			if workspaceOpenSession(a, c.SourceSessionID) {
				return true
			}
			memoryFocusSignal(a).Set("")
		}
	}
	return OpenMemoryCitation(a, c)
}

func seedMemories() []*Memory {
	single := func(number int, title, time, detail string) []MemoryVersion {
		return []MemoryVersion{{Number: number, Title: title, Time: time, Detail: detail}}
	}
	items := []*Memory{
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
	for _, m := range items {
		scope, projectID, ok := seedMemoryScope(m.ID)
		if !ok {
			scope, projectID = MemoryScopePersonal, ""
		}
		m.Scope = scope
		m.ProjectID = projectID
	}
	return items
}

// seedMemoryScope 给 18 条定稿模拟记忆分配范围：个人偏好与交互约定归个人，
// 其余项目约束、产品规则和流程事实归当前主项目；与版本无关的流程事项不绑项目。
func seedMemoryScope(id string) (string, string, bool) {
	switch id {
	case "mem-01", "mem-04", "mem-13", "mem-16":
		return MemoryScopePersonal, "", true
	case "mem-18":
		return MemoryScopeMatter, ContactBotID, true
	case "mem-03", "mem-06", "mem-07", "mem-11":
		return MemoryScopeProject, ContactBotID, true
	case "mem-02", "mem-05", "mem-08", "mem-09", "mem-10", "mem-12", "mem-14", "mem-15", "mem-17":
		return MemoryScopeMatter, ContactBotID, true
	}
	return MemoryScopePersonal, "", false
}

func seedCandidates() []*MemoryCandidate {
	return []*MemoryCandidate{
		{
			ID: "cand-01", Title: "独立 PTY 密码严禁写入上下文",
			Summary:  "服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。",
			Detail:   "服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。",
			Category: MemoryCategoryFact, Scope: MemoryScopeMatter, ProjectID: ContactBotID,
			Source: "RoamBlocks 工程 Bot", Time: "今天 19:26", Status: p13CandPending,
		},
		{
			ID: "cand-02", Title: "长列表按读者意图分流延续方式",
			Summary:  "查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。",
			Detail:   "查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。",
			Category: MemoryCategoryPreference, Scope: MemoryScopePersonal,
			Source: "Mio", Time: "今天 18:12", Status: p13CandPending,
		},
		{
			ID: "cand-03", Title: "交付前先在隔离环境完成自测",
			Summary:  "不安装或热切正式环境，先核对测试、构建与页面错误。",
			Detail:   "不安装或热切正式环境，先核对测试、构建与页面错误，再报告结果。",
			Category: MemoryCategoryFact, Scope: MemoryScopeMatter, ProjectID: ContactBotID,
			Source: "RoamBlocks 工程 Bot", Time: "今天 17:48", Status: p13CandIgnored,
		},
	}
}
