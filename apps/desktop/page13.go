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

	// 撤销提示条对应的操作。
	p13ToastIgnore  = "ignore"
	p13ToastConfirm = "confirm"
	p13ToastForget  = "forget"
	p13ToastMerge   = "merge"
	p13ToastAdd     = "add"
)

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

// p13State 是本页的本地视图状态，保存在 App.Local("page13") 里。记忆、候选与
// 展示顺序统一放在共享 MemoryStore 并由工作台存储恢复，本页只保留筛选、搜索、
// 页码、选中项、编辑草稿、弹层和撤销提示条。
type p13State struct {
	app        *App
	store      *MemoryStore
	filter     *ui.Signal[int]
	query      *ui.Signal[string]
	page       *ui.Signal[int]
	selected   *ui.Signal[string]
	draft      *ui.Signal[string]
	toast      *ui.Signal[p13Toast]
	mergeOpen  *ui.Signal[bool]
	forgetOpen *ui.Signal[bool]
	addOpen    *ui.Signal[bool]
	addTitle   *ui.Signal[string]
	addDetail  *ui.Signal[string]
	addScope   *ui.Signal[int]
	addProject *ui.Signal[string]
}

func newP13State(a *App, store *MemoryStore) *p13State {
	sel := ""
	draft := ""
	if m := store.Get("mem-04"); m != nil {
		sel, draft = m.ID, m.Detail
	} else if all := store.Active(); len(all) > 0 {
		sel, draft = all[0].ID, all[0].Detail
	}
	toast := p13Toast{}
	if !store.restored {
		if c := store.Candidate("cand-03"); c != nil && c.Status == p13CandIgnored {
			toast = p13Toast{
				Text:        "已忽略 1 条候选记忆",
				Kind:        p13ToastIgnore,
				CandidateID: "cand-03",
			}
		}
	}
	project := ""
	if a != nil {
		project = MemoryDefaultProjectID(a.Demo())
	}
	return &p13State{
		app:        a,
		store:      store,
		filter:     ui.NewSignal(0),
		query:      ui.NewSignal(""),
		page:       ui.NewSignal(1),
		selected:   ui.NewSignal(sel),
		draft:      ui.NewSignal(draft),
		mergeOpen:  ui.NewSignal(false),
		forgetOpen: ui.NewSignal(false),
		addOpen:    ui.NewSignal(false),
		addTitle:   ui.NewSignal(""),
		addDetail:  ui.NewSignal(""),
		addScope:   ui.NewSignal(2),
		addProject: ui.NewSignal(project),
		toast:      ui.NewSignal(toast),
	}
}

func p13StateFor(a *App) *p13State {
	return a.Local("page13", func() any {
		return newP13State(a, memoryStoreFor(a))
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
	if st == nil || st.store == nil {
		return nil
	}
	return st.store.Candidate(id)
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

func p13OrderIndexOf(st *p13State, id string) int { return st.store.orderIndexOf(id) }

func p13RemoveFromOrder(st *p13State, id string) int { return st.store.removeOrder(id) }

func p13InsertOrderAt(st *p13State, idx int, id string) { st.store.insertOrder(idx, id) }

func p13NextMemoryID(store *MemoryStore) string { return store.NextMemoryID() }

// p13Active 返回当前全部已确认记忆，按共享存储保存的 13 页展示顺序排列。
func p13Active(st *p13State) []*Memory { return st.store.Active() }

func p13ScopeFilterValue(filter int) string {
	switch filter {
	case 1:
		return MemoryScopePersonal
	case 2:
		return MemoryScopeProject
	case 3:
		return MemoryScopeMatter
	}
	return ""
}

// p13VisibleActive 按当前范围和搜索词筛选已生效记忆。
func p13VisibleActive(st *p13State) []*Memory {
	q := strings.ToLower(strings.TrimSpace(st.query.Peek()))
	scope := p13ScopeFilterValue(st.filter.Peek())
	out := []*Memory{}
	for _, m := range st.store.Active() {
		if scope != "" && m.Scope != scope {
			continue
		}
		if q != "" && !memoryMatches(m, q) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// p13FocusMemoryByID 供引用跳转与测试定位一条已确认记忆：清除筛选和搜索，
// 选中该记忆并翻到它所在的分页。
func p13FocusMemoryByID(a *App, id string) bool {
	if a == nil {
		return false
	}
	store := memoryStoreFor(a)
	m := store.Get(id)
	if m == nil {
		return false
	}
	st := p13StateFor(a)
	st.filter.Set(0)
	st.query.Set("")
	st.mergeOpen.Set(false)
	st.forgetOpen.Set(false)
	st.addOpen.Set(false)
	idx := -1
	for i, item := range store.Active() {
		if item.ID == id {
			idx = i
			break
		}
	}
	st.selected.Set(id)
	st.draft.Set(m.Detail)
	if idx >= 0 {
		st.page.Set(idx/p13PageSize + 1)
	}
	return true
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
	total := len(p13VisibleActive(st))
	if total == 0 {
		total = len(p13Active(st))
	}
	pages := p13Pages(total)
	p := st.page.Peek()
	if p < 1 {
		st.page.Set(1)
	} else if p > pages {
		st.page.Set(pages)
	}
}

func p13VisibleCandidates(st *p13State, filter int) []*p13Candidate {
	q := strings.ToLower(strings.TrimSpace(st.query.Peek()))
	scope := p13ScopeFilterValue(filter)
	var out []*p13Candidate
	for _, c := range st.store.Candidates() {
		if c.Status != p13CandPending {
			continue
		}
		if scope != "" && c.Scope != scope {
			continue
		}
		if q != "" && !memoryCandidateMatches(c, q) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func memoryCandidateMatches(c *MemoryCandidate, lowerQuery string) bool {
	if c == nil {
		return false
	}
	m := &Memory{Category: c.Category}
	fields := []string{
		c.ID, c.Title, c.Summary, c.Detail, c.Category, c.Source, c.Time, c.MemoryID,
		c.ProjectID, MemoryScopeLabel(c.Scope), m.ShortCategory(), m.LongCategory(),
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), lowerQuery) {
			return true
		}
	}
	return false
}

// p13ScopeText 是范围和项目标签：个人直接显示「个人」，项目或事项带项目名。
func p13ScopeText(st *p13State, scope, projectID string) string {
	label := MemoryScopeLabel(scope)
	if scope == MemoryScopePersonal || strings.TrimSpace(projectID) == "" {
		return label
	}
	name := projectID
	if st != nil && st.app != nil {
		name = MemoryProjectName(st.app.Demo(), projectID)
	}
	return label + " · " + name
}

func p13ScopeTag(st *p13State, scope, projectID string) ui.Element {
	return kitTag(false, p13ScopeText(st, scope, projectID))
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
	scope := cand.Scope
	if !validMemoryScope(scope) {
		scope = MemoryScopeMatter
	}
	projectID := cand.ProjectID
	if scope == MemoryScopePersonal {
		projectID = ""
	}
	m := &Memory{
		ID: id, Title: cand.Title, Summary: cand.Summary, Detail: cand.Detail,
		Category: cand.Category, Scope: scope, ProjectID: projectID,
		Source: cand.Source, SourceSessionID: cand.SourceSessionID, SourceMessageID: cand.SourceMessageID,
		Recency:  "今天",
		Versions: []MemoryVersion{{Number: 1, Title: "初始记录", Time: cand.Time, Detail: cand.Detail}},
	}
	st.store.items = append(st.store.items, m)
	st.store.prependOrder(id)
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

	active := p13VisibleActive(st)
	if len(active) == 0 {
		active = p13Active(st)
	}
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
	case p13ToastAdd:
		if t.MemoryID != "" {
			p13RemoveFromStore(st.store, t.MemoryID)
			p13RemoveFromOrder(st, t.MemoryID)
		}
		if m := st.store.Get(t.PrevSelected); m != nil {
			st.selected.Set(m.ID)
			st.draft.Set(m.Detail)
		} else if active := p13VisibleActive(st); len(active) > 0 {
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

func p13Demo(st *p13State) *Demo {
	if st == nil || st.app == nil {
		return nil
	}
	return st.app.Demo()
}

func p13OpenAdd(st *p13State) {
	st.addTitle.Set("")
	st.addDetail.Set("")
	st.addScope.Set(2)
	project := ""
	if st.app != nil {
		project = MemoryDefaultProjectID(st.app.Demo())
	}
	st.addProject.Set(project)
	st.addOpen.Set(true)
}

func p13SaveAdd(st *p13State) {
	title := strings.TrimSpace(st.addTitle.Peek())
	detail := strings.TrimSpace(st.addDetail.Peek())
	if title == "" || detail == "" {
		return
	}
	scope := MemoryScopeByIndex(st.addScope.Peek())
	projectID := ""
	if scope != MemoryScopePersonal {
		projectID = strings.TrimSpace(st.addProject.Peek())
		if projectID == "" {
			return
		}
	}
	prevSel := st.selected.Peek()
	prevPage := st.page.Peek()
	id := st.store.NextMemoryID()
	m := &Memory{
		ID: id, Title: title, Summary: memorySummaryFromDetail(detail), Detail: detail,
		Category: MemoryCategoryForScope(scope), Scope: scope, ProjectID: projectID,
		Source: "站长手动新增", Recency: "今天",
		Versions: []MemoryVersion{{Number: 1, Title: "初始记录", Time: "刚刚", Detail: detail}},
	}
	st.store.items = append(st.store.items, m)
	st.store.prependOrder(id)
	st.filter.Set(0)
	st.query.Set("")
	st.page.Set(1)
	st.selected.Set(id)
	st.draft.Set(detail)
	st.forgetOpen.Set(false)
	st.addOpen.Set(false)
	st.toast.Set(p13Toast{
		Text:         "已新增 1 条记忆",
		Kind:         p13ToastAdd,
		MemoryID:     id,
		PrevSelected: prevSel,
		PrevPage:     prevPage,
	})
	st.store.Touch()
}

func p13AddDialog(st *p13State, c Colors) {
	if !st.addOpen.Get() {
		return
	}
	w, h := memoryDialogSize(420, 560)
	formMax := memoryDialogFormHeight(h)
	ui.Dialog(st.addOpen, func(panel ui.Element) {
		panel.Label("新增记忆").Style(
			s.Width(w), s.MaxHeight(h), s.Direction(s.Vertical), s.Padding(18), s.Gap(12), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Text("新增记忆").Style(
			s.FontSize(kitFont(15)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("仅保存本地模拟记忆。个人记忆全局使用，项目和事项记忆只在所属项目内参与引用。").Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MaxHeight(formMax),
		).Label("新增记忆表单").Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
				ui.Text("记忆标题（必填）").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
				)
				title := kitInput(false, st.addTitle, "例如：周报先列阻塞项")
				title.Style(s.Width(s.Fill))
				title.Label("记忆标题")
				ui.Text("记忆内容（必填）").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
				)
				detail := kitTextArea(false, st.addDetail, "写下需要长期记住的内容", 72)
				detail.Style(s.Width(s.Fill))
				detail.Label("记忆内容")
				ui.Text("记忆范围").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
				)
				kitSegmented(false, MemoryScopeOptions, st.addScope)
				ui.Dynamic(func() {
					if st.addScope.Get() == 0 {
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
						ui.Text("所属项目（必填）").Style(
							s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
						)
						projects := MemoryProjectOptions(p13Demo(st))
						if len(projects) == 0 {
							ui.Text("暂无可选项目 Bot，请先创建项目。").Style(
								s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
							)
							return
						}
						memoryProjectPicker(false, st.addProject, projects)
					})
				})
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() { st.addOpen.Set(false) })
			save := kitButton(false, kitBtnPrimary, "保存记忆", func() { p13SaveAdd(st) })
			save.Disabled(func() bool {
				if strings.TrimSpace(st.addTitle.Get()) == "" || strings.TrimSpace(st.addDetail.Get()) == "" {
					return true
				}
				if st.addScope.Get() != 0 && strings.TrimSpace(st.addProject.Get()) == "" {
					return true
				}
				return false
			})
		})
	})
}

func p13Type(size float32, weight s.Weight, color s.Color) s.Attr {
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(size)), s.FontWeight(weight),
		s.LineHeight(1.5), s.TextColor(color),
	)
}

func p13DrawPage(a *App) {
	st := p13StateFor(a)
	ui.Dynamic(func() { p13Main(st) })
	ui.Dynamic(func() { p13AddDialog(st, palette(false)) })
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
				_ = st.query.Get()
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
			_ = st.filter.Get()
			_ = st.query.Get()
			_ = st.page.Get()
			p13Pager(st, c)
		})
	})
}

func p13PageHead(st *p13State, c Colors, narrow bool) {
	titleBlock := func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Text(p13Title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(17)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.34), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(fmt.Sprintf("%d 条 · 确认前不参与自动召回", len(st.store.Candidates()))).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle),
			)
		})
	}
	filterBlock := func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			kitSegmented(false, []string{"全部", "个人", "项目", "事项"}, st.filter)
			kitButton(false, kitBtnPrimary, "新增记忆", func() { p13OpenAdd(st) })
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
		active := p13VisibleActive(st)
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			p13ActiveHeader(st, len(active), c, narrow)
			if st.mergeOpen.Get() {
				p13MergePanel(st, c)
			}
			if len(active) == 0 {
				empty := "还没有已生效的记忆，先确认一条候选。"
				if st.store.Count() > 0 {
					empty = "没有匹配的记忆"
				}
				ui.Text(empty).Style(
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
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Text(cand.Title).Style(p13Type(kitSizeBody, s.Medium, c.Ink))
				kitTag(false, p13LongCategory(cand.Category))
				p13ScopeTag(st, cand.Scope, cand.ProjectID)
			})
			ui.Text(cand.Summary).Style(p13Type(kitSizeCaption, s.Regular, c.Muted))
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(2), s.Wrap(true)).Children(func() {
				ui.Text("来源：" + cand.Source).Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				if cand.Scope != MemoryScopePersonal && strings.TrimSpace(cand.ProjectID) != "" {
					ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
					ui.Text(MemoryProjectName(p13Demo(st), cand.ProjectID)).Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				}
				ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				ui.Text(cand.Time).Style(p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"))
				if cand.SourceSessionID != "" && st.app != nil {
					ref := MemoryCandidateCitation(cand)
					src := kitButtonWith(false, kitBtnGhost, "查看来源", func() {
						OpenMemoryCitationSource(st.app, ref)
					}, func() {
						icon("arrow-up-right", 12, c.Subtle)
						ui.Text("查看来源")
					})
					src.Style(s.Height(22), s.Padding(0, 6), s.Gap(4))
					src.Label("查看候选来源：" + cand.Title)
				}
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

func p13ActiveHeader(st *p13State, total int, c Colors, narrow bool) {
	count := func() {
		ui.Text(fmt.Sprintf("已生效记忆（%d）", total)).Style(
			p13Type(kitSizeCaption, s.Medium, c.Subtle),
		)
	}
	merge := func() {
		btn := kitButtonWith(false, kitBtnGhost, "归并相似项", func() {
			st.mergeOpen.Set(!st.mergeOpen.Peek())
		}, func() {
			icon("git-branch", 12, c.Muted)
			ui.Text("归并相似项")
		})
		btn.Style(s.Height(24), s.Gap(5))
	}
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8),
			s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				count()
				merge()
			})
			p13SearchField(st, c, true)
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		count()
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			p13SearchField(st, c, false)
			merge()
		})
	})
}

// p13SearchField 是记忆中心的检索框，只过滤本地已确认记忆和待确认候选。
func p13SearchField(st *p13State, c Colors, fill bool) {
	in := ui.TextInput(st.query).Placeholder("搜索记忆…")
	in.Label("搜索记忆")
	style := s.Of(
		s.Height(24), s.Padding(0, 8), s.Radius(6),
		s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
		s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink), s.SelectionColor(c.Ink.Alpha(0.2)),
		s.Focused(s.BorderColor(c.Strong)),
	)
	if fill {
		style = s.Of(style, s.Width(s.Fill))
	} else {
		style = s.Of(style, s.Width(168))
	}
	in.Style(style)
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
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(m.Title).Style(p13Type(kitSizeBody, s.Medium, c.Ink))
			kitTag(false, p13LongCategory(m.Category))
			p13ScopeTag(st, m.Scope, m.ProjectID)
		})
		ui.Text(m.Summary).Style(p13Type(kitSizeCaption, s.Regular, c.Muted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginTop(2), s.Wrap(true)).Children(func() {
			ui.Text(fmt.Sprintf("v%d", m.CurrentVersion())).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
			ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
			ui.Text(p13UpdatedLabel(m)).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
			if m.Scope != MemoryScopePersonal && strings.TrimSpace(m.ProjectID) != "" {
				ui.Text("·").Style(p13Type(kitSizeCaption, s.Regular, c.Subtle))
				ui.Text(MemoryProjectName(p13Demo(st), m.ProjectID)).Style(
					p13Type(kitSizeCaption, s.Regular, c.Subtle),
				)
			}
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
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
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
	total := len(p13VisibleActive(st))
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
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontFeatures("tnum"),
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
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Semibold),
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
		p13DetailInfo(st, m, c)
		p13DetailEditor(st, c)
		p13DetailHistory(st, m, c)
		p13DetailCitations(st, m, c)
	})
}

func p13DetailInfo(st *p13State, m *Memory, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
		ui.Text(m.Title).Style(p13Type(kitSizeHeading, s.Semibold, c.Ink))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			kitTag(false, p13LongCategory(m.Category))
			p13ScopeTag(st, m.Scope, m.ProjectID)
			ui.Text(fmt.Sprintf("版本 v%d", m.CurrentVersion())).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text("来源：" + m.Source).Style(
				p13Type(kitSizeCaption, s.Regular, c.Subtle),
			)
			if m.SourceSessionID != "" && st.app != nil {
				ref, ok := MemoryCitationFromMemory(m)
				if ok {
					src := kitButtonWith(false, kitBtnGhost, "查看来源", func() {
						OpenMemoryCitationSource(st.app, ref)
					}, func() {
						icon("arrow-up-right", 12, c.Muted)
						ui.Text("查看来源")
					})
					src.Style(s.Height(22), s.Padding(0, 4), s.Gap(4))
					src.Label("查看记忆来源：" + m.Title)
				}
			}
		})
	})
}

type p13MessageCitation struct {
	SessionID string
	MessageID string
	Preview   string
	Citation  MemoryCitation
}

func p13MessageCitations(a *App, memoryID string) []p13MessageCitation {
	if a == nil || memoryID == "" {
		return nil
	}
	d := a.Demo()
	if d == nil {
		return nil
	}
	var out []p13MessageCitation
	for _, sess := range d.Sessions {
		if sess == nil {
			continue
		}
		for _, m := range sess.Messages {
			if m == nil {
				continue
			}
			for _, c := range m.Citations {
				if c.MemoryID != memoryID {
					continue
				}
				preview := strings.TrimSpace(composerMessageText(m))
				if runes := []rune(preview); len(runes) > 36 {
					preview = string(runes[:36]) + "…"
				}
				if preview == "" {
					preview = m.ID
				}
				ref := c
				ref.SourceSessionID = sess.ID
				ref.SourceMessageID = m.ID
				out = append(out, p13MessageCitation{
					SessionID: sess.ID, MessageID: m.ID, Preview: preview, Citation: ref,
				})
			}
		}
	}
	return out
}

// p13DetailCitations 展示哪些模拟回复引用过当前记忆，并可跳回引用消息。
func p13DetailCitations(st *p13State, m *Memory, c Colors) {
	refs := p13MessageCitations(st.app, m.ID)
	if len(refs) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		ui.Text(fmt.Sprintf("引用记录（%d）", len(refs))).Style(
			kitSectionTitleStyle(false), s.MarginBottom(8),
		)
		for _, ref := range refs {
			ref := ref
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
				s.Padding(8, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				ui.Text("v"+strconv.Itoa(ref.Citation.Version)+" · "+ref.Preview).Style(
					p13Type(kitSizeCaption, s.Regular, c.Muted), s.Grow(1), s.MinWidth(0),
				)
				btn := kitButton(false, kitBtnGhost, "打开引用消息", func() {
					OpenMemoryCitationSource(st.app, ref.Citation)
				})
				btn.Label("打开引用消息：" + ref.MessageID)
			})
		}
	})
}

func p13DetailEditor(st *p13State, c Colors) {
	editor := ui.TextArea(st.draft).Placeholder("记忆内容")
	editor.Label("记忆内容")
	editor.Lines(2, 10)
	editor.Style(
		s.Width(s.Fill), s.MinHeight(60), s.Padding(12), s.Radius(8),
		s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.6),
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
			kitSectionTitleStyle(false), s.MarginBottom(8),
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
