package main

// 第 13 页「独立记忆中心 · 偏好、事项与候选确认」。
//
// 定稿：design/mio-ui v12 的 13-Memory-Center.html（1440×900，深色）与本机
// 参考实图 13.webp。主区是候选待确认列表、已生效记忆分页列表、撤销提示条
// 和固定底部分页；右栏是选中记忆的详情、可编辑内容、版本历史与遗忘操作。
// 主栏 52px 顶栏由 #62 绘制（#61 外壳不在 13 页绘制右栏工具页签），本页
// 在 52px 以下画 .page-head 等主体；右栏由本页 registerPanel 注册并自绘
// 52px「记忆详情」标题行。
//
// 共享记忆模型来自 #79 的 page06_memory.go（memoryStoreFor），本页的确认、
// 归并、遗忘、修正和恢复都只改同一个 store 里的模拟记忆并调用 Touch()，
// 因此 06 页右栏「长期记忆」会同步看到条数与列表变化。候选、分页、筛选、
// 选中项和撤销提示是本页 App.Local 里的本地状态。全部为合成数据，不读写
// 真实记忆、文件、网络或服务；重启后按演示默认值恢复。

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(13, "独立记忆中心 · 偏好、事项与候选确认", p13DrawPage)
	registerPanel(13, p13DrawPanel)
}

const (
	p13Page  = 13
	p13Title = "候选待确认"

	// 版式尺寸取自定稿 13-Memory-Center.html 的 CSS。
	p13DocWidth      = 720 // .doc-wrap max-width
	p13PageSize      = 10  // 每页已生效记忆数（定稿 1–10 / 18）
	p13HeadPadH      = 28  // .page-head / .page-scroll 左右内边距
	p13HeadPadV      = 18  // .page-head 上内边距
	p13HeadPadBottom = 14  // .page-head 下内边距
	p13ScrollPadTop  = 20  // .page-scroll 上内边距
	p13ScrollPadBot  = 24  // .page-scroll 下内边距
	p13PagerHeight   = 42  // .pager height
	p13PaneHeadH     = 52  // .rp-head height
	p13PanePadH      = 16  // .rp-head / .rp-body 左右内边距
	p13PaneBodyPadV  = 14  // .rp-body 上下内边距
	p13PaneGap       = 14  // .rp-body 竖排间距
	p13ToastHeight   = 36  // .undo-toast height
	p13NarrowMax     = 768 // 与 #61 外壳一致的窄窗上限：外壳隐藏右栏时主区保留详情

	// 候选状态。
	p13CandPending   = 0
	p13CandIgnored   = 1
	p13CandConfirmed = 2

	// 撤销提示条对应的操作。
	p13ToastIgnore  = "ignore"
	p13ToastConfirm = "confirm"
	p13ToastForget  = "forget"
	p13ToastMerge   = "merge"
)

// p13Candidate 是一条待确认的候选记忆。确认后写入共享 MemoryStore 并保留
// MemoryID，忽略或确认都可用提示条里的「撤回」恢复。
type p13Candidate struct {
	ID       string
	Title    string
	Summary  string
	Detail   string
	Category string // MemoryCategory* 之一
	Source   string
	Time     string
	Status   int
	MemoryID string
}

// p13Toast 是底部撤销提示条的状态，同时保存撤回所需的最小快照。
type p13Toast struct {
	Text         string
	Kind         string
	CandidateID  string
	MemoryID     string // confirm：新记忆；forget：被遗忘记忆；merge：保留项
	DropID       string // merge：被并入的记忆
	KeepSnap     *Memory
	DropSnap     *Memory
	StoreIndex   int
	OrderIndex   int
	PrevSelected string
	PrevPage     int
}

// p13MergePair 是一组可归并的相似记忆：合并后保留 KeepID，并入 DropID。
type p13MergePair struct {
	KeepID string
	DropID string
}

// p13MergePairs 是本地固定的相似判断。只使用合成记忆的固定 ID，不调用模型。
var p13MergePairs = []p13MergePair{
	{KeepID: "mem-01", DropID: "mem-13"},
	{KeepID: "mem-05", DropID: "mem-15"},
}

// p13State 是本页的本地状态，保存在 App.Local("page13") 里。
type p13State struct {
	store      *MemoryStore
	order      []string // 已生效记忆在 13 页的展示顺序
	candidates []*p13Candidate
	filter     *ui.Signal[int]
	page       *ui.Signal[int]
	selected   *ui.Signal[string]
	draft      *ui.Signal[string]
	toast      *ui.Signal[p13Toast]
	mergeOpen  *ui.Signal[bool]
	forgetOpen *ui.Signal[bool]
}

func newP13State(store *MemoryStore) *p13State {
	order := []string{}
	// 13 页定稿的首屏把「高代价批量重置用 Pop Confirm」放在第一位选中，
	// 第二条是「默认深色无框极简风格」；其余记忆按共享模型的固定顺序接在后面。
	priority := []string{"mem-04", "mem-01"}
	seen := map[string]bool{}
	for _, id := range priority {
		if store.Get(id) != nil && !seen[id] {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, m := range store.All() {
		if !seen[m.ID] {
			order = append(order, m.ID)
			seen[m.ID] = true
		}
	}
	candidates := []*p13Candidate{
		{
			ID: "cand-01", Title: "独立 PTY 密码严禁写入上下文",
			Summary:  "服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。",
			Detail:   "服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。",
			Category: MemoryCategoryFact, Source: "RoamBlocks 工程 Bot", Time: "今天 19:26",
			Status: p13CandPending,
		},
		{
			ID: "cand-02", Title: "长列表按读者意图分流延续方式",
			Summary:  "查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。",
			Detail:   "查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。",
			Category: MemoryCategoryPreference, Source: "Mio", Time: "今天 18:12",
			Status: p13CandPending,
		},
		{
			ID: "cand-03", Title: "交付前先在隔离环境完成自测",
			Summary:  "不安装或热切正式环境，先核对测试、构建与页面错误。",
			Detail:   "不安装或热切正式环境，先核对测试、构建与页面错误，再报告结果。",
			Category: MemoryCategoryFact, Source: "RoamBlocks 工程 Bot", Time: "今天 17:48",
			Status: p13CandIgnored, // 定稿首屏已忽略一条，提示条可撤回
		},
	}
	sel := ""
	draft := ""
	if m := store.Get("mem-04"); m != nil {
		sel, draft = m.ID, m.Detail
	} else if all := store.All(); len(all) > 0 {
		sel, draft = all[0].ID, all[0].Detail
	}
	return &p13State{
		store:      store,
		order:      order,
		candidates: candidates,
		filter:     ui.NewSignal(0),
		page:       ui.NewSignal(1),
		selected:   ui.NewSignal(sel),
		draft:      ui.NewSignal(draft),
		mergeOpen:  ui.NewSignal(false),
		forgetOpen: ui.NewSignal(false),
		toast: ui.NewSignal(p13Toast{
			Text:        "已忽略 1 条候选记忆",
			Kind:        p13ToastIgnore,
			CandidateID: "cand-03",
		}),
	}
}

func p13StateFor(a *App) *p13State {
	return a.Local("page13", func() any {
		return newP13State(memoryStoreFor(a))
	}).(*p13State)
}

// ---------------------------------------------------------------------------
// 模型操作：全部只改共享 store 与本页内存状态。

func p13CopyMemory(m *Memory) *Memory {
	if m == nil {
		return nil
	}
	out := *m
	out.Versions = append([]MemoryVersion(nil), m.Versions...)
	return &out
}

func p13CandidateByID(st *p13State, id string) *p13Candidate {
	for _, c := range st.candidates {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func p13StoreIndexOf(store *MemoryStore, id string) int {
	for i, m := range store.items {
		if m.ID == id {
			return i
		}
	}
	return -1
}

func p13RemoveFromStore(store *MemoryStore, id string) *Memory {
	idx := p13StoreIndexOf(store, id)
	if idx < 0 {
		return nil
	}
	m := store.items[idx]
	store.items = append(store.items[:idx], store.items[idx+1:]...)
	return m
}

func p13InsertStoreAt(store *MemoryStore, idx int, m *Memory) {
	if m == nil {
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx > len(store.items) {
		idx = len(store.items)
	}
	store.items = append(store.items, nil)
	copy(store.items[idx+1:], store.items[idx:])
	store.items[idx] = m
}

func p13OrderIndexOf(st *p13State, id string) int {
	for i, v := range st.order {
		if v == id {
			return i
		}
	}
	return -1
}

func p13RemoveFromOrder(st *p13State, id string) int {
	idx := p13OrderIndexOf(st, id)
	if idx < 0 {
		return -1
	}
	st.order = append(st.order[:idx], st.order[idx+1:]...)
	return idx
}

func p13InsertOrderAt(st *p13State, idx int, id string) {
	if id == "" || p13OrderIndexOf(st, id) >= 0 {
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx > len(st.order) {
		idx = len(st.order)
	}
	st.order = append(st.order, "")
	copy(st.order[idx+1:], st.order[idx:])
	st.order[idx] = id
}

func p13NextMemoryID(store *MemoryStore) string {
	for n := 1; n < 1000; n++ {
		id := fmt.Sprintf("mem-%02d", n)
		if store.Get(id) == nil {
			return id
		}
	}
	return "mem-extra"
}

// p13Active 返回当前已生效记忆：按本页顺序排列，其余 store 中的记忆补在后面。
func p13Active(st *p13State) []*Memory {
	store := st.store
	var out []*Memory
	seen := map[string]bool{}
	for _, id := range st.order {
		if m := store.Get(id); m != nil && !seen[id] {
			out = append(out, m)
			seen[id] = true
		}
	}
	for _, m := range store.All() {
		if !seen[m.ID] {
			out = append(out, m)
			seen[m.ID] = true
		}
	}
	return out
}

func p13Pages(total int) int {
	if total <= 0 {
		return 1
	}
	return (total + p13PageSize - 1) / p13PageSize
}

// p13PageView 根据当前总数与页码信号算出有效页码、起止下标和分页信息。
func p13PageView(st *p13State, total int) (page, pages, from, to int) {
	pages = p13Pages(total)
	page = st.page.Get()
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	if total == 0 {
		return page, pages, 0, 0
	}
	from = (page - 1) * p13PageSize
	if from > total {
		from = total
	}
	to = from + p13PageSize
	if to > total {
		to = total
	}
	return page, pages, from, to
}

// p13ClampPage 在增删记忆后把保存的页码收进有效范围。
func p13ClampPage(st *p13State) {
	total := len(p13Active(st))
	pages := p13Pages(total)
	p := st.page.Peek()
	if p < 1 {
		st.page.Set(1)
	} else if p > pages {
		st.page.Set(pages)
	}
}

func p13VisibleCandidates(st *p13State, filter int) []*p13Candidate {
	var out []*p13Candidate
	for _, c := range st.candidates {
		if c.Status != p13CandPending {
			continue
		}
		switch filter {
		case 1:
			if c.Category != MemoryCategoryPreference {
				continue
			}
		case 2:
			if c.Category != MemoryCategoryFact {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// p13LongCategory 是 13 页使用的长分类标签：交互约定在本页按个人偏好展示
// （定稿 13 页 mem-04 标签为「个人偏好」，与「个人」筛选一致），其余分类
// 沿用 #79 共享模型的 LongCategory；06 页仍保留「交互」短标签。
func p13LongCategory(category string) string {
	if category == MemoryCategoryInteraction {
		return "个人偏好"
	}
	m := &Memory{Category: category}
	return m.LongCategory()
}

// p13UpdatedLabel 把最新版本的显示时间转成记忆行尾的更新标签：今天的具体
// 时刻显示「今天更新」，其余原样显示（如「2 天前」）。
func p13UpdatedLabel(m *Memory) string {
	n := len(m.Versions)
	if n == 0 {
		return m.Recency
	}
	t := strings.TrimSpace(m.Versions[n-1].Time)
	if strings.HasPrefix(t, "今天") || t == "刚刚" {
		return "今天更新"
	}
	if t == "" {
		return m.Recency
	}
	return t
}

func p13ConfirmCandidate(st *p13State, candID string) {
	cand := p13CandidateByID(st, candID)
	if cand == nil || cand.Status != p13CandPending {
		return
	}
	id := p13NextMemoryID(st.store)
	m := &Memory{
		ID: id, Title: cand.Title, Summary: cand.Summary, Detail: cand.Detail,
		Category: cand.Category, Source: cand.Source, Recency: "今天",
		Versions: []MemoryVersion{{Number: 1, Title: "初始记录", Time: cand.Time, Detail: cand.Detail}},
	}
	st.store.items = append(st.store.items, m)
	st.order = append([]string{id}, st.order...)
	cand.Status = p13CandConfirmed
	cand.MemoryID = id

	prevSel := st.selected.Peek()
	prevPage := st.page.Peek()
	st.selected.Set(id)
	st.draft.Set(m.Detail)
	st.forgetOpen.Set(false)
	st.page.Set(1)
	st.toast.Set(p13Toast{
		Text:         "已纳入 1 条候选记忆",
		Kind:         p13ToastConfirm,
		CandidateID:  candID,
		MemoryID:     id,
		PrevSelected: prevSel,
		PrevPage:     prevPage,
	})
	st.store.Touch()
}

func p13IgnoreCandidate(st *p13State, candID string) {
	cand := p13CandidateByID(st, candID)
	if cand == nil || cand.Status != p13CandPending {
		return
	}
	cand.Status = p13CandIgnored
	st.toast.Set(p13Toast{
		Text:        "已忽略 1 条候选记忆",
		Kind:        p13ToastIgnore,
		CandidateID: candID,
	})
	st.store.Touch()
}

func p13SelectMemory(st *p13State, id string) {
	m := st.store.Get(id)
	if m == nil {
		return
	}
	if st.selected.Peek() == id {
		return
	}
	st.selected.Set(id)
	st.draft.Set(m.Detail)
	st.forgetOpen.Set(false)
}

func p13CancelEdit(st *p13State) {
	if m := st.store.Get(st.selected.Peek()); m != nil {
		st.draft.Set(m.Detail)
	} else {
		st.draft.Set("")
	}
	st.forgetOpen.Set(false)
}

func p13SaveEdit(st *p13State) {
	m := st.store.Get(st.selected.Peek())
	if m == nil {
		return
	}
	text := strings.TrimSpace(st.draft.Peek())
	if text == "" || text == strings.TrimSpace(m.Detail) {
		return
	}
	m.Detail = text
	m.Recency = "今天"
	n := m.CurrentVersion() + 1
	m.Versions = append(m.Versions, MemoryVersion{
		Number: n, Title: "修正记忆内容", Time: "今天 18:40", Detail: text,
	})
	st.draft.Set(text)
	st.forgetOpen.Set(false)
	st.store.Touch()
}

func p13RestoreVersion(st *p13State, memID string, version int) {
	m := st.store.Get(memID)
	if m == nil || version == m.CurrentVersion() {
		return
	}
	var src *MemoryVersion
	for i := range m.Versions {
		if m.Versions[i].Number == version {
			src = &m.Versions[i]
			break
		}
	}
	if src == nil {
		return
	}
	detail := src.Detail
	n := m.CurrentVersion() + 1
	m.Detail = detail
	m.Recency = "今天"
	m.Versions = append(m.Versions, MemoryVersion{
		Number: n, Title: fmt.Sprintf("恢复自 v%d", version), Time: "今天 18:45", Detail: detail,
	})
	if st.selected.Peek() == memID {
		st.draft.Set(detail)
	}
	st.forgetOpen.Set(false)
	st.store.Touch()
}

func p13ForgetMemory(st *p13State, memID string) {
	m := st.store.Get(memID)
	if m == nil {
		return
	}
	snap := p13CopyMemory(m)
	storeIdx := p13StoreIndexOf(st.store, memID)
	orderIdx := p13RemoveFromOrder(st, memID)
	p13RemoveFromStore(st.store, memID)

	active := p13Active(st)
	nextID := ""
	if len(active) > 0 {
		idx := orderIdx
		if idx < 0 {
			idx = 0
		}
		if idx >= len(active) {
			idx = len(active) - 1
		}
		nextID = active[idx].ID
	}
	prevPage := st.page.Peek()
	st.selected.Set(nextID)
	if nm := st.store.Get(nextID); nm != nil {
		st.draft.Set(nm.Detail)
	} else {
		st.draft.Set("")
	}
	st.forgetOpen.Set(false)
	st.toast.Set(p13Toast{
		Text:         "已遗忘 1 条记忆",
		Kind:         p13ToastForget,
		MemoryID:     memID,
		KeepSnap:     snap,
		StoreIndex:   storeIdx,
		OrderIndex:   orderIdx,
		PrevSelected: memID,
		PrevPage:     prevPage,
	})
	p13ClampPage(st)
	st.store.Touch()
}

func p13MergeSuggestions(store *MemoryStore) []p13MergePair {
	var out []p13MergePair
	for _, p := range p13MergePairs {
		if store.Get(p.KeepID) != nil && store.Get(p.DropID) != nil {
			out = append(out, p)
		}
	}
	return out
}

func p13MergePairNow(st *p13State, keepID, dropID string) bool {
	keep := st.store.Get(keepID)
	drop := st.store.Get(dropID)
	if keep == nil || drop == nil || keepID == dropID {
		return false
	}
	keepSnap := p13CopyMemory(keep)
	dropSnap := p13CopyMemory(drop)
	storeIdx := p13StoreIndexOf(st.store, dropID)
	orderIdx := p13RemoveFromOrder(st, dropID)
	p13RemoveFromStore(st.store, dropID)

	combined := strings.TrimSpace(keep.Detail) + " " + strings.TrimSpace(drop.Detail)
	combinedSummary := strings.TrimSpace(keep.Summary) + " " + strings.TrimSpace(drop.Summary)
	keep.Detail = combined
	keep.Summary = combinedSummary
	keep.Recency = "今天"
	keep.Versions = append(keep.Versions, MemoryVersion{
		Number: keep.CurrentVersion() + 1,
		Title:  "合并重复条目",
		Note:   "合并自「" + drop.Title + "」",
		Time:   "今天 18:20",
		Detail: combined,
	})

	prevSel := st.selected.Peek()
	prevPage := st.page.Peek()
	st.selected.Set(keepID)
	st.draft.Set(combined)
	st.forgetOpen.Set(false)
	st.page.Set(1)
	if len(p13MergeSuggestions(st.store)) == 0 {
		st.mergeOpen.Set(false)
	}
	st.toast.Set(p13Toast{
		Text:         "已归并 1 组相似记忆",
		Kind:         p13ToastMerge,
		MemoryID:     keepID,
		DropID:       dropID,
		KeepSnap:     keepSnap,
		DropSnap:     dropSnap,
		StoreIndex:   storeIdx,
		OrderIndex:   orderIdx,
		PrevSelected: prevSel,
		PrevPage:     prevPage,
	})
	p13ClampPage(st)
	st.store.Touch()
	return true
}

func p13UndoToast(st *p13State) {
	t := st.toast.Peek()
	switch t.Kind {
	case p13ToastIgnore:
		if c := p13CandidateByID(st, t.CandidateID); c != nil && c.Status == p13CandIgnored {
			c.Status = p13CandPending
		}
		st.toast.Set(p13Toast{})
	case p13ToastConfirm:
		if t.MemoryID != "" {
			p13RemoveFromStore(st.store, t.MemoryID)
			p13RemoveFromOrder(st, t.MemoryID)
		}
		if c := p13CandidateByID(st, t.CandidateID); c != nil && c.Status == p13CandConfirmed {
			c.Status = p13CandPending
			c.MemoryID = ""
		}
		if m := st.store.Get(t.PrevSelected); m != nil {
			st.selected.Set(m.ID)
			st.draft.Set(m.Detail)
		} else if active := p13Active(st); len(active) > 0 {
			st.selected.Set(active[0].ID)
			st.draft.Set(active[0].Detail)
		} else {
			st.selected.Set("")
			st.draft.Set("")
		}
		if t.PrevPage > 0 {
			st.page.Set(t.PrevPage)
		}
		st.forgetOpen.Set(false)
		st.toast.Set(p13Toast{})
	case p13ToastForget:
		if t.KeepSnap != nil {
			p13InsertStoreAt(st.store, t.StoreIndex, p13CopyMemory(t.KeepSnap))
			p13InsertOrderAt(st, t.OrderIndex, t.KeepSnap.ID)
			st.selected.Set(t.KeepSnap.ID)
			st.draft.Set(t.KeepSnap.Detail)
			if t.PrevPage > 0 {
				st.page.Set(t.PrevPage)
			}
		}
		st.forgetOpen.Set(false)
		st.toast.Set(p13Toast{})
	case p13ToastMerge:
		if t.KeepSnap != nil {
			if keep := st.store.Get(t.KeepSnap.ID); keep != nil {
				*keep = *p13CopyMemory(t.KeepSnap)
			}
			if t.DropSnap != nil {
				p13InsertStoreAt(st.store, t.StoreIndex, p13CopyMemory(t.DropSnap))
				p13InsertOrderAt(st, t.OrderIndex, t.DropSnap.ID)
			}
			if m := st.store.Get(t.PrevSelected); m != nil {
				st.selected.Set(m.ID)
				st.draft.Set(m.Detail)
			}
			if t.PrevPage > 0 {
				st.page.Set(t.PrevPage)
			}
		}
		st.toast.Set(p13Toast{})
	default:
		st.toast.Set(p13Toast{})
	}
	p13ClampPage(st)
	st.store.Touch()
}

// ---------------------------------------------------------------------------
// 绘制

func p13Type(size float32, weight s.Weight, color s.Color) s.Attr {
	return s.Of(
		s.Font(kitFontSans), s.FontSize(size), s.FontWeight(weight),
		s.LineHeight(1.5), s.TextColor(color),
	)
}

func p13DrawPage(a *App) {
	st := p13StateFor(a)
	ui.Dynamic(func() { p13Main(st) })
}

func p13DrawPanel(a *App) {
	p13Panel(p13StateFor(a))
}

func p13Main(st *p13State) {
	c := palette(false)
	narrow := ui.Current().Size().Get().Width <= p13NarrowMax
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(c.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	).Children(func() {
		p13PageHead(st, c, narrow)
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Padding(p13ScrollPadTop, p13HeadPadH, p13ScrollPadBot, p13HeadPadH),
		).Label("记忆列表").Children(func() {
			ui.Dynamic(func() {
				_ = st.store.Version().Get()
				_ = st.filter.Get()
				_ = st.page.Get()
				_ = st.selected.Get()
				_ = st.mergeOpen.Get()
				_ = st.forgetOpen.Get()
				p13Content(st, c, narrow)
			})
		})
		ui.Dynamic(func() {
			t := st.toast.Get()
			if t.Text == "" {
				return
			}
			p13ToastDock(st, t, c)
		})
		ui.Dynamic(func() {
			_ = st.store.Version().Get()
			_ = st.page.Get()
			p13Pager(st, c)
		})
	})
}

func p13PageHead(st *p13State, c Colors, narrow bool) {
	titleBlock := func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Text(p13Title).Style(
				s.Font(kitFontSans), s.FontSize(17), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.34), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(fmt.Sprintf("%d 条 · 确认前不参与自动召回", len(st.candidates))).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle),
			)
		})
	}
	filterBlock := func() {
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
			kitSegmented(false, []string{"全部", "个人", "事项"}, st.filter)
		})
	}
	if narrow {
		// 窄窗保留标题、计数和分类筛选，筛选另起一行避免挤出屏幕。
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true),
			s.Padding(p13HeadPadV, 16, p13HeadPadBottom, 16),
			s.Direction(s.Vertical), s.Gap(10),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			titleBlock()
			filterBlock()
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(p13HeadPadV, p13HeadPadH, p13HeadPadBottom, p13HeadPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		titleBlock()
		filterBlock()
	})
}

func p13Content(st *p13State, c Colors, narrow bool) {
	ui.Column().Style(
		s.Width(s.Fill), s.MaxWidth(p13DocWidth), s.AlignSelf(s.Center),
		s.Direction(s.Vertical), s.Gap(20),
	).Children(func() {
		// 候选待确认
		filter := st.filter.Get()
		candidates := p13VisibleCandidates(st, filter)
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			if len(candidates) == 0 {
				ui.Text("没有待确认的候选记忆").Style(
					s.Padding(14, 0), p13Type(kitSizeCaption, s.Regular, c.Subtle),
				)
				return
			}
			for _, cand := range candidates {
				p13CandidateRow(st, cand, c, narrow)
			}
		})

		// 已生效记忆
		active := p13Active(st)
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			p13ActiveHeader(st, len(active), c)
			if st.mergeOpen.Get() {
				p13MergePanel(st, c)
			}
			if len(active) == 0 {
				ui.Text("还没有已生效的记忆，先确认一条候选。").Style(
					s.Padding(14, 0), p13Type(kitSizeCaption, s.Regular, c.Subtle),
				)
				return
			}
			sel := st.selected.Get()
			page, _, from, to := p13PageView(st, len(active))
			_ = page
			for _, m := range active[from:to] {
				p13MemoryRow(st, m, m.ID == sel, c)
			}
		})

		// 窄窗（<=768）外壳隐藏右栏，把选中记忆的详情与版本历史接在列表后，
		// 保证候选、已生效记忆和详情/编辑/恢复/遗忘仍可在主区滚动到达。
		if narrow {
			p13NarrowDetail(st, c)
		}
	})
}

func p13CandidateRow(st *p13State, cand *p13Candidate, c Colors, narrow bool) {
	body := func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(cand.Title).Style(p13Type(kitSizeBody, s.Medium, c.Ink))
				kitTag(false, p13LongCategory(cand.Category))
			})
			ui.Text(cand.Summary).Style(p13Type(kitSizeCaption, s.Regular, c.Muted))
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(2)).Children(func() {
				ui.Text("来源：" + cand.Source).Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				ui.Text(cand.Time).Style(p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"))
			})
		})
	}
	actions := func() {
		id := cand.ID
		ignore := kitButton(false, kitBtnSecondary, "忽略", func() { p13IgnoreCandidate(st, id) })
		ignore.Label("忽略：" + cand.Title)
		accept := kitButton(false, kitBtnPrimary, "纳入记忆", func() { p13ConfirmCandidate(st, id) })
		accept.Label("纳入记忆：" + cand.Title)
	}
	if narrow {
		// 窄窗把候选标题/说明与操作按钮分成两行，避免文字与按钮互相挤压。
		ui.Column().Style(
			s.Width(s.Fill), s.Align(s.Stretch), s.Direction(s.Vertical), s.Gap(10),
			s.Padding(14, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			body()
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(actions)
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(14, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		body()
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(actions)
	})
}

func p13ActiveHeader(st *p13State, total int, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(fmt.Sprintf("已生效记忆（%d）", total)).Style(
			p13Type(kitSizeCaption, s.Medium, c.Subtle),
		)
		merge := kitButtonWith(false, kitBtnGhost, "归并相似项", func() {
			st.mergeOpen.Set(!st.mergeOpen.Peek())
		}, func() {
			icon("git-branch", 12, c.Muted)
			ui.Text("归并相似项")
		})
		merge.Style(s.Height(24), s.Gap(5))
	})
}

func p13MergePanel(st *p13State, c Colors) {
	pairs := p13MergeSuggestions(st.store)
	ui.Column().Style(
		s.Width(s.Fill), s.MarginTop(8), s.Padding(10, 12), s.Radius(8),
		s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Direction(s.Vertical), s.Gap(8),
	).Children(func() {
		if len(pairs) == 0 {
			ui.Text("暂无相似记忆可归并").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
			return
		}
		ui.Text("相似记忆").Style(p13Type(kitSizeCaption, s.Medium, c.Subtle))
		for _, pair := range pairs {
			keep := st.store.Get(pair.KeepID)
			drop := st.store.Get(pair.DropID)
			if keep == nil || drop == nil {
				continue
			}
			kid, did := pair.KeepID, pair.DropID
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(2)).Children(func() {
					ui.Text("「" + keep.Title + "」与「" + drop.Title + "」").Style(
						p13Type(kitSizeCaption, s.Regular, c.Ink),
					)
					ui.Text("保留前者并记录合并版本。").Style(
						p13Type(kitSizeCaption, s.Regular, c.Subtle),
					)
				})
				btn := kitButton(false, kitBtnSecondary, "合并", func() {
					p13MergePairNow(st, kid, did)
				})
				btn.Label("合并：「" + keep.Title + "」与「" + drop.Title + "」")
			})
		}
	})
}

func p13MemoryRow(st *p13State, m *Memory, selected bool, c Colors) {
	attrs := []s.Attr{
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start), s.Gap(4),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line), s.Background(s.Transparent),
		s.Font(kitFontSans), s.TextColor(c.Ink), s.Cursor(s.CursorPointer), kitButtonMotion,
	}
	if selected {
		attrs = append(attrs,
			s.Padding(14, 10), s.MarginLeft(-10), s.MarginRight(-10), s.Radius(8),
			s.Background(c.Veil(0.03)), s.BorderColor(s.Transparent),
		)
	} else {
		attrs = append(attrs, s.Padding(14, 0))
	}
	row := ui.ButtonBase().Label("选择记忆：" + m.Title).Style(attrs...).OnClick(func() {
		p13SelectMemory(st, m.ID)
	})
	row.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(m.Title).Style(p13Type(kitSizeBody, s.Medium, c.Ink))
			kitTag(false, p13LongCategory(m.Category))
		})
		ui.Text(m.Summary).Style(p13Type(kitSizeCaption, s.Regular, c.Muted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(2)).Children(func() {
			ui.Text(fmt.Sprintf("v%d", m.CurrentVersion())).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
			ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
			ui.Text(p13UpdatedLabel(m)).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
		})
	})
}

func p13ToastDock(st *p13State, t p13Toast, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(8, p13HeadPadH, 10, p13HeadPadH),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.MaxWidth(p13DocWidth), s.Height(p13ToastHeight),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
			s.Padding(0, 12), s.Radius(8),
			s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		).Role(ui.RoleStatus).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				icon("brain", 14, c.Ink)
				ui.Text(t.Text).Style(p13Type(kitSizeCaption, s.Regular, c.Ink))
			})
			undo := ui.Button("").Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
				s.Height(24), s.Padding(0, 9), s.Radius(5), s.NoShrink(true),
				s.Background(c.Veil(0.08)), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.14))),
			).Label("撤回").OnClick(func() { p13UndoToast(st) })
			undo.Children(func() {
				icon("undo-2", 12, c.Ink)
				ui.Text("撤回")
			})
		})
	})
}

func p13Pager(st *p13State, c Colors) {
	total := len(p13Active(st))
	page, pages, from, to := p13PageView(st, total)
	info := "0 / 0"
	if total > 0 {
		info = fmt.Sprintf("%d\u2013%d / %d", from+1, to, total)
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p13PagerHeight), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(0, p13HeadPadH), s.Background(c.Card),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Role(ui.RoleNavigation).Label("记忆分页").Children(func() {
		ui.Text(info).Style(
			p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
		)
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
			p13PagerStep("上一页", "chevron-left", page > 1, c, func() {
				if page > 1 {
					st.page.Set(page - 1)
				}
			})
			for n := 1; n <= pages; n++ {
				target := n
				p13PageButton(n, n == page, c, func() { st.page.Set(target) })
			}
			p13PagerStep("下一页", "chevron-right", page < pages, c, func() {
				if page < pages {
					st.page.Set(page + 1)
				}
			})
		})
	})
}

func p13PageButton(page int, current bool, c Colors, onClick func()) {
	ui.ButtonBase().Label(strconv.Itoa(page)).Style(
		s.Width(26), s.Height(26), s.Radius(kitRadiusSmall), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Background(s.Transparent), s.TextColor(c.Muted),
		s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontFeatures("tnum"),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink)),
		s.Checked(s.Background(c.Ink), s.TextColor(c.Ground), s.FontWeight(s.Semibold)),
	).Checked(current).OnClick(onClick).Children(func() {
		ui.Text(strconv.Itoa(page))
	})
}

func p13PagerStep(label, iconName string, enabled bool, c Colors, onClick func()) {
	ui.ButtonBase().Label(label).Style(
		s.Width(26), s.Height(26), s.Radius(kitRadiusSmall), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(c.Hover())),
		s.Pressed(s.Background(c.Active())),
		s.Disabled(s.Opacity(0.3), s.Cursor(s.CursorDefault), s.Background(s.Transparent)),
	).Disabled(!enabled).OnClick(func() {
		if enabled {
			onClick()
		}
	}).Children(func() {
		icon(iconName, 13, c.Muted)
	})
}

// ---------------------------------------------------------------------------
// 右栏「记忆详情」

func p13Panel(st *p13State) {
	c := palette(false)
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(c.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	).Children(func() {
		ui.Dynamic(func() {
			_ = st.selected.Get()
			_ = st.store.Version().Get()
			_ = st.forgetOpen.Get()
			p13PanelHead(st, c)
		})
		ui.Dynamic(func() {
			_ = st.selected.Get()
			_ = st.store.Version().Get()
			p13PanelBody(st, c)
		})
		p13PanelFoot(st, c)
	})
}

func p13PanelHead(st *p13State, c Colors) {
	m := st.store.Get(st.selected.Get())
	confirm := st.forgetOpen.Get()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p13PaneHeadH), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(0, p13PanePadH), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text("记忆详情").Style(
			s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Semibold),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		if m == nil {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
			p13DetailActions(st, m, confirm, c)
		})
	})
}

// p13DetailActions 是详情标题行右侧的遗忘 / 就地确认按钮。
func p13DetailActions(st *p13State, m *Memory, confirm bool, c Colors) {
	if m == nil {
		return
	}
	if confirm {
		cancel := kitButton(false, kitBtnGhost, "取消", func() { st.forgetOpen.Set(false) })
		cancel.Label("取消遗忘")
		ok := kitButton(false, kitBtnPrimary, "确认遗忘", func() { p13ForgetMemory(st, m.ID) })
		ok.Style(s.Height(26), s.Padding(0, 10))
		ok.Label("确认遗忘：" + m.Title)
		return
	}
	forget := kitButton(false, kitBtnGhost, "遗忘", func() { st.forgetOpen.Set(true) })
	forget.Style(s.TextColor(c.Subtle))
	forget.Label("遗忘：" + m.Title)
}

func p13PanelBody(st *p13State, c Colors) {
	m := st.store.Get(st.selected.Get())
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(p13PaneBodyPadV, p13PanePadH, p13PaneBodyPadV, p13PanePadH),
	).Label("记忆详情与版本历史").Children(func() {
		if m == nil {
			ui.Text("没有可查看的记忆").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
			return
		}
		p13DetailContent(st, m, c)
	})
}

// p13DetailContent 是选中记忆的标题、可编辑内容与版本历史，右栏和窄窗内联详情共用。
func p13DetailContent(st *p13State, m *Memory, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(p13PaneGap),
	).Children(func() {
		p13DetailInfo(m, c)
		p13DetailEditor(st, c)
		p13DetailHistory(st, m, c)
	})
}

func p13DetailInfo(m *Memory, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
		ui.Text(m.Title).Style(p13Type(kitSizeHeading, s.Semibold, c.Ink))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kitTag(false, p13LongCategory(m.Category))
			ui.Text(fmt.Sprintf("版本 v%d", m.CurrentVersion())).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
		})
	})
}

func p13DetailEditor(st *p13State, c Colors) {
	editor := ui.TextArea(st.draft).Placeholder("记忆内容")
	editor.Label("记忆内容")
	editor.Lines(2, 10)
	editor.Style(
		s.Width(s.Fill), s.MinHeight(60), s.Padding(12), s.Radius(8),
		s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.6),
		s.TextColor(c.Ink), s.PlaceholderColor(c.Subtle),
		s.CaretColor(c.Ink), s.SelectionColor(c.Ink.Alpha(0.2)),
		s.Hover(s.BorderColor(c.Strong)), s.Focused(s.BorderColor(c.Strong)),
	)
}

func p13DetailHistory(st *p13State, m *Memory, c Colors) {
	// 2px 顶距补偿 MyGo 12px 文本行盒比定稿 CSS 18px 行盒少掉的 2px，
	// 使「版本历史」分隔线与各版本行和定稿 13.webp 对齐。
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.MarginTop(2)).Children(func() {
		ui.Text("版本历史").Style(
			kitStyleOf(&kitSectionTitleStyles, false), s.MarginBottom(8),
		)
		for i := len(m.Versions) - 1; i >= 0; i-- {
			v := m.Versions[i]
			current := i == len(m.Versions)-1
			p13VersionRow(st, m, v, current, c)
		}
	})
}

// p13NarrowDetail 是窄窗主区里内联的「记忆详情」，外壳在 <=768 时隐藏右栏。
func p13NarrowDetail(st *p13State, c Colors) {
	m := st.store.Get(st.selected.Get())
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(14), s.Radius(12),
		s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Direction(s.Vertical), s.Gap(p13PaneGap),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		).Children(func() {
			ui.Text("记忆详情").Style(p13Type(kitSizeBody, s.Semibold, c.Ink))
			if m != nil {
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					p13DetailActions(st, m, st.forgetOpen.Get(), c)
				})
			}
		})
		if m == nil {
			ui.Text("没有可查看的记忆").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
			return
		}
		p13DetailContent(st, m, c)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			p13DetailFootButtons(st)
		})
	})
}

func p13VersionRow(st *p13State, m *Memory, v MemoryVersion, current bool, c Colors) {
	titleColor := c.Muted
	if current {
		titleColor = c.Ink
	}
	desc := v.Time
	if v.Note != "" {
		desc += " · " + v.Note
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(10, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(3)).Children(func() {
			ui.Text(fmt.Sprintf("v%d · %s", v.Number, v.Title)).Style(
				p13Type(kitSizeCaption, s.Regular, titleColor),
			)
			ui.Text(desc).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
		})
		if !current {
			num, memID := v.Number, m.ID
			restore := kitButton(false, kitBtnGhost, "恢复", func() {
				p13RestoreVersion(st, memID, num)
			})
			restore.Label(fmt.Sprintf("恢复版本 v%d", num))
		}
	})
}

func p13PanelFoot(st *p13State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(8),
		s.Padding(10, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Children(func() {
		p13DetailFootButtons(st)
	})
}

func p13DetailFootButtons(st *p13State) {
	cancel := kitButton(false, kitBtnSecondary, "取消", func() { p13CancelEdit(st) })
	cancel.Label("取消修改")
	kitButton(false, kitBtnPrimary, "保存修正", func() { p13SaveEdit(st) })
}
