package main

// 服务模式的全局搜索、命令面板与历史定位（#231）。
//
// 复用 v12 第 08 页（560 宽居中浮层、48px 搜索行、36px 结果行、34px 页脚）
// 与历史右栏（分段范围、搜索框、分页加载）布局和现有原生控件，全部数据来自
// services/mio 的 session.list、search、search.files 与事件订阅，绝不混入
// Demo 演示数据。
//
// 处理：
//   - 分页：session.list 与 search 通过 after/next 游标增量加载更多；
//   - 空结果：空查询展示会话与实时页面快捷入口；非空无命中显式空态；
//   - 授权变化：401/403 立即清空过期受保护结果并提示，订阅 project.changed /
//     approval.changed 等事件同步失效或刷新；
//   - 过期响应：每次异步请求递增请求代数 gen，回调核对当前代数与作用域，
//     过期响应直接丢弃，不覆盖最新查询状态。

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func init() {
	registerLivePage(overlaysPage, liveSearchPageDraw)
}

const (
	liveSearchLimit      = 20
	liveHistoryLimit     = 25
	liveHistoryScopeProj = "当前项目"
	liveHistoryScopeAll  = "全部项目"
	livePaletteStateKey  = "live.palette.state"
	liveHistoryStateKey  = "live.history.state"
)

type liveSearchHit struct {
	Kind      string  `json:"kind"`
	ID        string  `json:"id"`
	ProjectID *string `json:"projectId"`
	SessionID *string `json:"sessionId"`
	Label     string  `json:"label"`
	Revision  int64   `json:"revision"`
}

type liveSearchResp struct {
	Items []liveSearchHit `json:"items"`
	Next  *int64          `json:"next"`
}

type liveFileHit struct {
	RootID string `json:"rootId"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
}

type liveSearchFilesResp struct {
	Items     []liveFileHit `json:"items"`
	Truncated bool          `json:"truncated"`
}

type liveSessionListResp struct {
	Items []liveSession `json:"items"`
	Next  *int64        `json:"next"`
}

// liveSearchRow 表示一条可执行的实时搜索或快捷跳转条目。
type liveSearchRow struct {
	key   string
	group string
	kind  string
	label string
	meta  string
	check func() string // 非空时保留搜索面板，提示重新选择。
	run   func(*App, *liveClient) bool
}

// liveQueryState 管理一次实时搜索（全局面板或历史右栏）的查询、分页、权限错误和代数。
type liveQueryState struct {
	query    *ui.Signal[string]
	scope    *ui.Signal[int] // 0 = 当前项目, 1 = 全部项目
	kind     *ui.Signal[string]
	sel      *ui.Signal[int]
	rev      *ui.Signal[uint64]
	notice   *ui.Signal[string]
	searchEl ui.Element
	itemEls  map[string]ui.Element

	mu             sync.Mutex
	postUI         func(func())
	gen            uint64
	loading        bool
	loadingMore    bool
	lastQuery      string
	lastScope      int
	lastKind       string
	lastProjectID  string
	lastProjectGen uint64

	hits          []liveSearchHit
	nextCursor    *int64
	searchErr     string
	searchAuthErr bool

	files        []liveFileHit
	filesTrunc   bool
	filesLoading bool
	filesErr     string
	filesAuthErr bool

	sessions     []liveSession
	sessNext     *int64
	sessErr      string
	sessScopes   []string
	sessScopeIdx int
	sessStamp    liveHistoryStamp
}

// 同一会话离开设置返回时可继续使用历史分页。切换客户端、会话、
// 重连或收到新事件后，重新核对服务列表。
type liveHistoryStamp struct {
	client     *liveClient
	loadGen    uint64
	lastSeq    int64
	cursor     int64
	connected  bool
	connecting bool
}

func liveHistoryStampNow(lc *liveClient) liveHistoryStamp {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return liveHistoryStamp{lc, lc.loadGen, lc.lastSeq, lc.status.Cursor, lc.status.Connected, lc.status.Connecting}
}

func newLiveQueryState(defaultScope int) *liveQueryState {
	return &liveQueryState{
		query:     ui.NewSignal(""),
		scope:     ui.NewSignal(defaultScope),
		kind:      ui.NewSignal(""),
		sel:       ui.NewSignal(0),
		rev:       ui.NewSignal(uint64(0)),
		notice:    ui.NewSignal(""),
		itemEls:   map[string]ui.Element{},
		lastScope: defaultScope,
	}
}

func livePaletteStateFor(a *App) *liveQueryState {
	return a.Local(livePaletteStateKey, func() any {
		return newLiveQueryState(1) // 全局搜索默认跨全部已授权范围
	}).(*liveQueryState)
}

func liveHistoryStateFor(a *App) *liveQueryState {
	return a.Local(liveHistoryStateKey, func() any {
		return newLiveQueryState(0) // 历史右栏默认当前项目
	}).(*liveQueryState)
}

func (st *liveQueryState) setPostUI(fn func(func())) {
	if st == nil || fn == nil {
		return
	}
	st.mu.Lock()
	st.postUI = fn
	st.mu.Unlock()
}

func (st *liveQueryState) bump() {
	if st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *liveQueryState) bumpAsync() {
	if st == nil {
		return
	}
	st.mu.Lock()
	post := st.postUI
	st.mu.Unlock()
	if post != nil {
		post(st.bump)
		return
	}
	st.bump()
}

func (st *liveQueryState) resetPalette() {
	if st == nil {
		return
	}
	st.mu.Lock()
	st.gen++
	st.loading = false
	st.loadingMore = false
	st.lastQuery = ""
	st.hits = nil
	st.nextCursor = nil
	st.searchErr = ""
	st.searchAuthErr = false
	st.files = nil
	st.filesLoading = false
	st.filesTrunc = false
	st.filesErr = ""
	st.filesAuthErr = false
	st.mu.Unlock()
	st.query = ui.NewSignal("")
	st.notice = ui.NewSignal("")
	st.kind = ui.NewSignal("")
	st.sel = ui.NewSignal(0)
	st.itemEls = map[string]ui.Element{}
	st.searchEl = ui.Element{}
}

func isLiveAuthError(err error) bool {
	code := miosvc.Code(err)
	return code == "UNAUTHENTICATED" || code == "FORBIDDEN"
}

func derefLiveStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// liveSearchProject 用项目代数区分离开后又返回同一项目的旧结果。
type liveSearchProject struct {
	id  string
	gen uint64
}

func liveSearchProjectNow(lc *liveClient) liveSearchProject {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return liveSearchProject{lc.projectID, lc.projectGen}
}

func liveSearchError(err error, failure string) string {
	switch miosvc.Code(err) {
	case "UNAUTHENTICATED":
		return "登录已失效，请重新连接。"
	case "FORBIDDEN":
		return "没有访问权限。"
	case "NOT_FOUND":
		return "内容已不可用。"
	default:
		return failure
	}
}

func liveSearchUsableTitle(label, id string) string {
	label = strings.Join(strings.Fields(label), " ")
	if label == "" || strings.EqualFold(label, id) {
		return ""
	}
	// 某些旧记录使用 UUID 充当标题，不将内部编号展示为名称。
	if len(label) == 36 {
		uuid := true
		for i, b := range []byte(strings.ToLower(label)) {
			if i == 8 || i == 13 || i == 18 || i == 23 {
				uuid = uuid && b == '-'
			} else {
				uuid = uuid && strings.ContainsRune("0123456789abcdef", rune(b))
			}
		}
		if uuid {
			return ""
		}
	}
	return label
}

func liveSearchSessionTitle(sess liveSession) string {
	if title := liveSearchUsableTitle(sess.Title, sess.ID); title != "" {
		return title
	}
	if sess.ID == liveDefaultSession && sess.ProjectID == nil {
		return "Mio 主聊"
	}
	return "未命名会话"
}

func liveSearchHitTitle(hit liveSearchHit) string {
	if hit.Kind == "model" {
		for _, role := range liveModelRoleOrder {
			if role.Key == hit.Label {
				return role.Title
			}
		}
		return "模型设置"
	}
	if title := liveSearchUsableTitle(hit.Label, hit.ID); title != "" {
		return title
	}
	if hit.Kind == "session" && hit.ID == liveDefaultSession && hit.ProjectID == nil {
		return "Mio 主聊"
	}
	if hit.Kind == "message" {
		return "无正文的消息"
	}
	return "未命名" + liveSearchKindLabel(hit.Kind)
}

func liveSearchPageAvailable(a *App, page int) bool {
	return a.routes.livePages[page] != nil
}

func liveSearchHitAvailable(a *App, hit liveSearchHit) bool {
	if strings.TrimSpace(hit.ID) == "" {
		return false
	}
	switch hit.Kind {
	case "project":
		return liveSearchPageAvailable(a, 12)
	case "session":
		return liveSearchPageAvailable(a, 1)
	case "message":
		return derefLiveStr(hit.SessionID) != "" && liveSearchPageAvailable(a, 1)
	case "task":
		return derefLiveStr(hit.ProjectID) != "" && liveSearchPageAvailable(a, 11)
	case "memory":
		return liveSearchPageAvailable(a, 13)
	case "plan":
		return liveSearchPageAvailable(a, 6)
	case "node":
		return liveSearchPageAvailable(a, 16)
	case "model":
		return liveSearchPageAvailable(a, 7)
	case "approval", "notification":
		return true
	default:
		return false
	}
}

func liveSearchSelectionCheck(lc *liveClient, st *liveQueryState, project liveSearchProject, gen uint64) func() string {
	return func() string {
		if liveSearchProjectNow(lc) != project {
			return "项目已切换，请重新选择。"
		}
		if st != nil {
			st.mu.Lock()
			current := st.gen == gen
			st.mu.Unlock()
			if !current {
				return "结果已更新，请重新选择。"
			}
		}
		return ""
	}
}

// liveSearchKindLabel 返回服务结果类型的中文标签。
func liveSearchKindLabel(kind string) string {
	switch kind {
	case "project":
		return "项目"
	case "session":
		return "会话"
	case "task":
		return "任务"
	case "message":
		return "消息"
	case "memory":
		return "记忆"
	case "plan":
		return "计划"
	case "node":
		return "节点"
	case "model":
		return "模型"
	case "approval":
		return "审批"
	case "notification":
		return "通知"
	case "file":
		return "文件"
	default:
		return "结果"
	}
}

// liveLocateHit 按服务稳定 ID 定位到对应会话、消息、任务或实时页面。
func liveLocateHit(a *App, lc *liveClient, hit liveSearchHit) bool {
	if a == nil || lc == nil || !liveSearchHitAvailable(a, hit) {
		return false
	}
	projID := derefLiveStr(hit.ProjectID)
	sessID := derefLiveStr(hit.SessionID)
	switch hit.Kind {
	case "project":
		liveProjectsStateOf(a, lc).selectProject(hit.ID)
		a.GoTo(12)
		return true
	case "session":
		liveSearchOpenSession(a, lc, projID, hit.ID)
		return true
	case "message":
		a.LocateLiveChatMessage(projID, sessID, hit.ID)
		return true
	case "task":
		liveTasksFor(a).OpenTask(projID, hit.ID)
		a.GoTo(11)
		return true
	case "memory":
		liveMemoryPlanStoreFor(a).setScope(projID)
		a.GoTo(13)
		return true
	case "plan":
		st := liveMemoryPlanStoreFor(a)
		st.setScope(projID)
		st.selectPlan(hit.ID)
		a.GoTo(6)
		return true
	case "node":
		a.GoTo(16)
		return true
	case "model":
		a.GoTo(7)
		return true
	case "approval":
		openLiveApprovalQueue(a, projID, hit.ID)
		return true
	case "notification":
		inbox := liveInboxStateFor(a, lc)
		inbox.setNotifFilter("all")
		inbox.setNotifScope(lc, "")
		openNotifications(a)
		return true
	default:
		return false
	}
}

func liveSearchOpenSession(a *App, lc *liveClient, project, session string) {
	if lc.ProjectID() != project || lc.SessionID() != session {
		lc.OpenSession(project, session)
	}
	a.GoTo(1)
}

// liveLocateFile 按服务文件检索结果定位到项目文件面板并在授权根中打开目标文件。
func liveLocateFile(a *App, lc *liveClient, projID string, f liveFileHit) bool {
	if a == nil || lc == nil || !liveFilesRelative(f.Path) || f.RootID == "" || projID == "" || projID != lc.ProjectID() {
		return false
	}
	liveFilesStateFor(a, lc).openLocatedFile(projID, f.RootID, f.Path)
	lc.SetActivePanelTab(PaneFiles)
	a.GoTo(1)
	a.projectToolsShowLocatedFile()
	return true
}

// liveRunSearch 执行服务模式的 search 与 search.files 查询，使用请求代数丢弃过期响应。
func liveRunSearch(lc *liveClient, st *liveQueryState, query, kind string, scope int, loadMore bool) {
	if lc == nil || st == nil {
		return
	}
	trimmed := strings.TrimSpace(query)
	project := liveSearchProjectNow(lc)
	activeProj := project.id
	projID := ""
	if scope == 0 {
		projID = activeProj
	}

	loadFiles := !loadMore && (kind == "" || kind == "file") && activeProj != "" && trimmed != "" && !strings.ContainsAny(trimmed, "/\\")
	st.mu.Lock()
	var after *int64
	if loadMore {
		if st.nextCursor == nil || st.loadingMore || (liveSearchProject{st.lastProjectID, st.lastProjectGen}) != project || st.lastQuery != trimmed || st.lastScope != scope || st.lastKind != kind {
			st.mu.Unlock()
			return
		}
		afterVal := *st.nextCursor
		after = &afterVal
		st.loadingMore = true
	} else {
		st.gen++
		st.lastQuery = trimmed
		st.sessStamp = liveHistoryStamp{}
		st.lastKind = kind
		st.lastScope = scope
		st.lastProjectID, st.lastProjectGen = activeProj, project.gen
		st.filesLoading = loadFiles
		if trimmed == "" {
			st.loading = false
			st.loadingMore = false
			st.hits = nil
			st.nextCursor = nil
			st.searchErr = ""
			st.searchAuthErr = false
			st.files = nil
			st.filesTrunc = false
			st.filesErr = ""
			st.filesAuthErr = false
			st.mu.Unlock()
			st.notice.Set("")
			st.bump()
			return
		}
		st.loading = true
		st.loadingMore = false
		st.hits = nil
		st.nextCursor = nil
		st.searchErr = ""
		st.searchAuthErr = false
		st.files = nil
		st.filesTrunc = false
		st.filesErr = ""
		st.filesAuthErr = false
	}
	gen := st.gen
	st.mu.Unlock()
	st.notice.Set("")
	st.bump()

	if kind != "file" {
		params := map[string]any{
			"query": trimmed,
			"limit": liveSearchLimit,
		}
		if kind != "" {
			params["kind"] = kind
		}
		if after != nil {
			params["after"] = *after
		}
		lc.Call("search", projID, params, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			if gen != st.gen || liveSearchProjectNow(lc) != project {
				st.mu.Unlock()
				return
			}
			st.loading = false
			st.loadingMore = false
			if err != nil {
				if isLiveAuthError(err) {
					st.hits = nil
					st.nextCursor = nil
					st.searchAuthErr = true
				}
				st.searchErr = liveSearchError(err, "暂时无法搜索，请重试。")
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			var resp liveSearchResp
			if uErr := json.Unmarshal(raw, &resp); uErr != nil {
				st.searchErr = "暂时无法搜索，请重试。"
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			st.searchErr = ""
			st.searchAuthErr = false
			if scope == 0 && projID == "" {
				// Unscoped search spans the ledger, unlike session.list.
				kept := resp.Items[:0]
				for _, hit := range resp.Items {
					if hit.ProjectID == nil && hit.Kind != "project" {
						kept = append(kept, hit)
					}
				}
				resp.Items = kept
			}
			if loadMore {
				st.hits = append(st.hits, resp.Items...)
			} else {
				st.hits = resp.Items
			}
			st.nextCursor = resp.Next
			st.mu.Unlock()
			st.bumpAsync()
		})
	} else {
		st.mu.Lock()
		if gen == st.gen {
			st.loading = false
			st.loadingMore = false
		}
		st.mu.Unlock()
	}

	// 文件检索：仅在首次查询且存在活动项目、且不含路径分隔符时调用 search.files。
	if loadFiles {
		lc.Call("search.files", activeProj, map[string]any{
			"query": trimmed,
		}, "", func(raw json.RawMessage, err error) {
			st.mu.Lock()
			if gen != st.gen || liveSearchProjectNow(lc) != project {
				st.mu.Unlock()
				return
			}
			st.filesLoading = false
			if err != nil {
				if isLiveAuthError(err) {
					st.files = nil
					st.filesTrunc = false
					st.filesAuthErr = true
				}
				st.filesErr = liveSearchError(err, "暂时无法搜索项目文件，请重试。")
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			var resp liveSearchFilesResp
			if uErr := json.Unmarshal(raw, &resp); uErr != nil {
				st.filesErr = "暂时无法搜索项目文件，请重试。"
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			st.files = resp.Items
			st.filesTrunc = resp.Truncated
			st.filesErr = ""
			st.filesAuthErr = false
			st.mu.Unlock()
			st.bumpAsync()
		})
	}
}

// liveLoadSessions keeps a cursor per project. An unscoped session.list is
// private-only: enumerate project.list before walking each project's history.
func liveLoadSessions(lc *liveClient, st *liveQueryState, scope int, loadMore bool) {
	scopeProject := liveSearchProjectNow(lc)
	project := scopeProject.id
	stamp := liveHistoryStampNow(lc)
	st.mu.Lock()
	if loadMore && (st.loading || st.loadingMore || st.lastScope != scope || (liveSearchProject{st.lastProjectID, st.lastProjectGen}) != scopeProject || st.sessScopeIdx >= len(st.sessScopes)) {
		st.mu.Unlock()
		return
	}
	if !loadMore {
		st.gen++
		st.sessStamp = stamp
		st.lastScope, st.lastProjectID, st.lastProjectGen = scope, project, scopeProject.gen
		st.sessions, st.sessNext = nil, nil
		st.sessScopes, st.sessScopeIdx = []string{project}, 0
		st.loading = true
	} else {
		st.loadingMore = true
	}
	st.sessErr = ""
	gen := st.gen
	st.mu.Unlock()
	st.notice.Set("")
	st.bump()

	fail := func(err error) {
		st.mu.Lock()
		if st.gen != gen || liveSearchProjectNow(lc) != scopeProject {
			st.mu.Unlock()
			return
		}
		st.loading, st.loadingMore = false, false
		st.sessErr = liveSearchError(err, "暂时无法读取会话，请重试。")
		if isLiveAuthError(err) {
			st.sessions, st.sessNext, st.sessScopes = nil, nil, nil
		}
		st.mu.Unlock()
		st.bumpAsync()
	}
	var loadPage func()
	loadPage = func() {
		st.mu.Lock()
		if st.gen != gen || liveSearchProjectNow(lc) != scopeProject {
			st.mu.Unlock()
			return
		}
		projectID := st.sessScopes[st.sessScopeIdx]
		params := map[string]any{"limit": liveHistoryLimit}
		if st.sessNext != nil {
			params["after"] = *st.sessNext
		}
		st.mu.Unlock()
		lc.Call("session.list", projectID, params, "", func(raw json.RawMessage, err error) {
			var page liveSessionListResp
			if err == nil {
				err = json.Unmarshal(raw, &page)
			}
			if err != nil {
				fail(err)
				return
			}
			st.mu.Lock()
			if st.gen != gen || liveSearchProjectNow(lc) != scopeProject {
				st.mu.Unlock()
				return
			}
			st.loading, st.loadingMore = false, false
			for _, sess := range page.Items {
				if derefLiveStr(sess.ProjectID) == projectID {
					st.sessions = append(st.sessions, sess)
				}
			}
			st.sessNext = page.Next
			if page.Next == nil {
				st.sessScopeIdx++
			}
			st.mu.Unlock()
			st.bumpAsync()
		})
	}
	if loadMore || scope == 0 {
		loadPage()
		return
	}

	scopes := []string{""}
	var listProjects func(int64)
	listProjects = func(after int64) {
		lc.Call("project.list", "", map[string]any{"limit": 100, "after": after}, "", func(raw json.RawMessage, err error) {
			var page struct {
				Items []struct{ ID string } `json:"items"`
				Next  *int64                `json:"next"`
			}
			if err == nil {
				err = json.Unmarshal(raw, &page)
			}
			if err != nil {
				fail(err)
				return
			}
			st.mu.Lock()
			if st.gen != gen || liveSearchProjectNow(lc) != scopeProject {
				st.mu.Unlock()
				return
			}
			for _, proj := range page.Items {
				if proj.ID != "" {
					scopes = append(scopes, proj.ID)
				}
			}
			st.sessScopes = scopes
			st.mu.Unlock()
			if page.Next == nil {
				loadPage()
			} else if *page.Next > after {
				listProjects(*page.Next)
			} else {
				fail(errors.New("项目列表游标未前进"))
			}
		})
	}
	listProjects(0)
}

func liveSubscribeSearchEvents(lc *liveClient, st *liveQueryState, onRefresh func()) {
	if lc == nil || st == nil {
		return
	}
	unsub := lc.SubscribeEvents(func(raw json.RawMessage) {
		var ev struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &ev) != nil {
			return
		}
		switch ev.Type {
		case "project.created", "project.changed", "approval.changed",
			"session.created", "session.changed",
			"message.created", "message.changed", "notification.created", "notification.changed",
			"task.created", "task.changed":
			if onRefresh != nil {
				onRefresh()
			}
		}
	})
	ui.OnCleanup(unsub)
}

// ---------------------------------------------------------------------------
// 全局搜索与命令面板（第 8 页 & 原位 Ctrl+K）

func liveQuickRows(a *App, lc *liveClient) []liveSearchRow {
	snap := lc.Snapshot()
	var rows []liveSearchRow
	if liveSearchPageAvailable(a, 1) {
		rows = append(rows, liveSearchRow{
			key: "quick:mio", group: "工作台", kind: "session", label: "Mio 主聊",
			run: func(a *App, lc *liveClient) bool {
				liveSearchOpenSession(a, lc, "", liveDefaultSession)
				return true
			},
		})
	}
	addPage := func(group, label string, page int) {
		if !liveSearchPageAvailable(a, page) {
			return
		}
		rows = append(rows, liveSearchRow{
			key: "page:" + label, group: group, kind: "page", label: label,
			run: func(a *App, _ *liveClient) bool {
				if !liveSearchPageAvailable(a, page) {
					return false
				}
				if shellIsSettingsPage(a, page) {
					shellStateFor(a).liveBudgetSelected.Set(label == "用量与预算")
				}
				a.GoTo(page)
				return true
			},
		})
	}
	for _, tab := range shellMobileTabs {
		switch tab.section {
		case "board", "schedule", "memory":
			addPage("工作台", tab.label, tab.page)
		}
	}
	rows = append(rows,
		liveSearchRow{key: "quick:notifications", group: "工作台", kind: "notification", label: "通知", run: func(a *App, _ *liveClient) bool {
			openNotifications(a)
			return true
		}},
		liveSearchRow{key: "quick:approvals", group: "工作台", kind: "approval", label: "审批队列", run: func(a *App, _ *liveClient) bool {
			openLiveApprovalQueue(a, "", "")
			return true
		}},
	)
	check := liveSearchSelectionCheck(lc, nil, liveSearchProjectNow(lc), 0)
	if liveSearchPageAvailable(a, 1) {
		for _, sess := range snap.Sessions {
			projID := derefLiveStr(sess.ProjectID)
			if sess.Archived || sess.ID == "" || sess.ID == liveDefaultSession || projID != snap.ProjectID {
				continue
			}
			rows = append(rows, liveSearchRow{
				key: "quick:sess:" + sess.ID, group: "会话", kind: "session",
				label: liveSearchSessionTitle(sess), meta: liveRoleLabel(sess.Role), check: check,
				run: func(a *App, lc *liveClient) bool {
					liveSearchOpenSession(a, lc, projID, sess.ID)
					return true
				},
			})
		}
	}
	for _, group := range shellLiveSettingsGroups {
		for _, item := range group.items {
			addPage("设置", item.label, item.target)
		}
	}
	return append(rows, liveSearchRow{
		key: "quick:refresh", group: "操作", kind: "cmd", label: "刷新工作台",
		run: func(_ *App, lc *liveClient) bool { lc.Refresh(); return true },
	})
}

func liveBuildSearchRows(a *App, lc *liveClient, st *liveQueryState) (rows []liveSearchRow, errMsg string, hasMore bool, loading bool, truncFiles bool) {
	q := strings.TrimSpace(st.query.Get())
	if q == "" {
		return liveQuickRows(a, lc), "", false, false, false
	}
	st.mu.Lock()
	hits := append([]liveSearchHit(nil), st.hits...)
	files := append([]liveFileHit(nil), st.files...)
	next := st.nextCursor
	searchErr := st.searchErr
	filesErr := st.filesErr
	loading = st.loading || st.filesLoading
	truncFiles = st.filesTrunc
	project := liveSearchProject{st.lastProjectID, st.lastProjectGen}
	gen := st.gen
	st.mu.Unlock()
	if project != liveSearchProjectNow(lc) {
		return nil, "", false, true, false
	}

	check := liveSearchSelectionCheck(lc, st, project, gen)
	for _, h := range hits {
		if !liveSearchHitAvailable(a, h) {
			continue
		}
		rows = append(rows, liveSearchRow{
			key:   "hit:" + h.Kind + ":" + h.ID,
			group: "搜索结果",
			kind:  h.Kind,
			label: liveSearchHitTitle(h),
			meta:  liveSearchKindLabel(h.Kind),
			check: check,
			run: func(a *App, lc *liveClient) bool {
				return liveLocateHit(a, lc, h)
			},
		})
	}
	for _, f := range files {
		f := f
		rows = append(rows, liveSearchRow{
			key:   "file:" + f.RootID + ":" + f.Path,
			group: "项目文件",
			kind:  "file",
			label: f.Path,
			meta:  "文件",
			check: check,
			run: func(a *App, lc *liveClient) bool {
				return liveLocateFile(a, lc, project.id, f)
			},
		})
	}
	if searchErr != "" {
		errMsg = searchErr
	} else if filesErr != "" {
		errMsg = filesErr
	}
	return rows, errMsg, next != nil, loading, truncFiles
}

func liveClosePalette(a *App) {
	if a == nil {
		return
	}
	if a.page.Peek() == overlaysPage {
		a.closeOverlays()
		return
	}
	a.palette.Set(false)
}

func liveExecuteRow(a *App, lc *liveClient, row liveSearchRow) {
	if a == nil || lc == nil || row.run == nil {
		return
	}
	if row.check != nil {
		if msg := row.check(); msg != "" {
			livePaletteStateFor(a).notice.Set(msg)
			return
		}
	}
	liveClosePalette(a)
	if row.run(a, lc) {
		if row.kind != "file" {
			shellStateFor(a).toolViewOpen.Set(false)
		}
		p08CloseDrawerAfterAction(a)
	}
}

func liveMovePaletteSel(a *App, lc *liveClient, st *liveQueryState, delta int) {
	rows, _, _, _, _ := liveBuildSearchRows(a, lc, st)
	n := len(rows)
	if n == 0 {
		return
	}
	cur := p08ClampSel(st.sel.Peek(), n)
	next := (cur + delta) % n
	if next < 0 {
		next += n
	}
	st.sel.Set(next)
	if el, ok := st.itemEls[rows[next].key]; ok && el.Valid() {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
}

func liveActivatePaletteSel(a *App, lc *liveClient, st *liveQueryState) {
	rows, _, _, _, _ := liveBuildSearchRows(a, lc, st)
	idx := p08ClampSel(st.sel.Peek(), len(rows))
	if idx < 0 {
		return
	}
	liveExecuteRow(a, lc, rows[idx])
}

// drawLiveCommandPalette 在服务模式下于当前页之上原位绘制命令面板（Ctrl+K）。
func drawLiveCommandPalette(a *App) {
	if a == nil {
		return
	}
	lc := liveFor(a)
	if lc == nil {
		return
	}
	ui.Show(func() bool {
		return a.palette.Get() && a.page.Get() != overlaysPage
	}, func() {
		st := livePaletteStateFor(a)
		st.resetPalette()
		ui.Overlay(func() {
			drawLivePaletteLayer(a, lc, st)
		})
	})
}

// liveSearchPageDraw 是服务模式第 8 页（a.GoTo(8) 或 -page 8）。
func liveSearchPageDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := livePaletteStateFor(a)
	st.resetPalette()
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Ground))).Children(func() {
		ui.Overlay(func() {
			drawLivePaletteLayer(a, lc, st)
		})
	})
}

func drawLivePaletteLayer(a *App, lc *liveClient, st *liveQueryState) {
	p := palette(false)
	c := ui.Current()
	if c != nil {
		st.setPostUI(c.Post)
	}
	motionOn := func() bool { return !c.Preferences().ReduceMotion }

	refresh := func() {
		if q := strings.TrimSpace(st.query.Peek()); q != "" {
			st.sel.Set(0)
			liveRunSearch(lc, st, q, st.kind.Peek(), st.scope.Peek(), false)
		}
	}
	liveSubscribeSearchEvents(lc, st, refresh)
	ui.Watch(func() liveSearchProject {
		_ = lc.WatchScope()
		return liveSearchProjectNow(lc)
	}, func(_, _ liveSearchProject) { refresh() })
	ui.OnCleanup(func() { st.mu.Lock(); st.gen++; st.mu.Unlock() })

	shortcutBind(a, shortcutActionOpenPalette, func() { liveClosePalette(a) })
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(p08Scrim),
	)).Modal().
		OverlayShortcut(0, ui.KeyEscape, func() { liveClosePalette(a) }).
		OnClick(func() { liveClosePalette(a) })

	panel := ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Top(p08PaletteTop),
		s.Left(func() float32 {
			w := c.Size().Get().Width
			return (w - p08PaletteWidth(w)) / 2
		}),
		s.Width(func() float32 { return p08PaletteWidth(c.Size().Get().Width) }),
		s.Direction(s.Vertical), s.Background(page08PopupBG(p)),
		s.Radius(12), s.BorderWidth(1), s.BorderColor(p.Strong), s.Overflow(s.Clip),
		s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.58)}),
		p08PopMotion,
		s.When(motionOn, s.Enter(s.Opacity(0), s.Y(-4), s.Scale(0.98))),
	)).Role(ui.RoleDialog).Label("全局搜索").OnClick(func() {})
	panel.Children(func() {
		// 48px 搜索行
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Height(p08SearchH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
			s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		)).Children(func() {
			icon("search", 16, p.Subtle)
			input := ui.TextInput(st.query)
			input.Label(p08SearchLabel)
			input.Placeholder("搜索会话、消息、任务或项目文件…")
			input.Style(s.Of(
				s.Grow(1), s.MinWidth(0), s.Height(24), s.Padding(0), s.Radius(0),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Hover(s.BorderColor(s.Transparent)), s.Focused(s.BorderColor(s.Transparent)),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.TextColor(p.Ink),
				s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
			))
			input.OnChange(func() {
				st.sel.Set(0)
				liveRunSearch(lc, st, st.query.Peek(), st.kind.Peek(), st.scope.Peek(), false)
			})
			input.OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyUp:
					liveMovePaletteSel(a, lc, st, -1)
					return true
				case ui.KeyDown:
					liveMovePaletteSel(a, lc, st, 1)
					return true
				case ui.KeyEnter:
					liveActivatePaletteSel(a, lc, st)
					return true
				case ui.KeyEscape:
					liveClosePalette(a)
					return true
				}
				return false
			})
			st.searchEl = input.Element
			input.Focus()
			ui.Text("Esc").Style(s.Of(
				s.Padding(2, 7), s.Radius(5),
				s.Background(p.Veil(0.06)),
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
				s.NoShrink(true),
			))
		})

		// 结果列表
		ui.Dynamic(func() {
			_ = st.rev.Get()
			q := strings.TrimSpace(st.query.Get())
			if q == "" {
				_ = lc.Watch()
			}
			rows, errMsg, hasMore, loading, truncFiles := liveBuildSearchRows(a, lc, st)
			st.itemEls = map[string]ui.Element{}

			maxH := p08ResultsMaxHeight(c.Size().Get().Height, false)
			scroll := ui.ScrollView().Style(s.Of(
				s.Width(s.Fill), s.MaxHeight(maxH), s.Padding(6),
			))
			scroll.Children(func() {
				ui.DynamicOn(st.notice.Get, func(notice string) {
					if notice != "" {
						liveHistoryNoticeRow(p, notice, false)
					}
				})
				if errMsg != "" {
					ui.Row().Style(s.Of(
						s.Width(s.Fill), s.Padding(8, 10), s.MarginBottom(4), s.Radius(kitRadiusInner),
						s.Background(kitToneText(false, kitToneErr).Alpha(0.1)),
						s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
					)).Children(func() {
						ui.Text(errMsg).Style(
							s.Grow(1), s.MinWidth(0),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.TextColor(kitToneText(false, kitToneErr)),
						)
						ui.Button("重试").Style(s.Of(
							s.Padding(2, 8), s.Radius(kitRadiusInner),
							s.Background(p.Card), s.TextColor(p.Ink),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(func() {
							liveRunSearch(lc, st, st.query.Peek(), st.kind.Peek(), st.scope.Peek(), false)
						})
					})
				}
				if loading && len(rows) == 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20, 12), s.Align(s.Center))).Children(func() {
						ui.Text("正在搜索…").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
						)
					})
					return
				}
				if len(rows) == 0 && q != "" && !hasMore && errMsg == "" {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(24, 14), s.Align(s.Center), s.Gap(4),
					)).Children(func() {
						ui.Text("没有匹配的结果").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
						)
						ui.Text("试试其他关键词。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						)
					})
					return
				}

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical))).Children(func() {
					lastGroup := ""
					for idx, row := range rows {
						if row.group != "" && row.group != lastGroup {
							lastGroup = row.group
							ui.Text(row.group).Style(s.Of(
								s.Padding(8, 10, 4, 10),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
								s.FontWeight(s.Medium), s.TextColor(p.Subtle),
							))
						}
						idx := idx
						row := row
						selected := func() bool { return p08ClampSel(st.sel.Get(), len(rows)) == idx }
						el := ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Height(p08ItemH), s.NoShrink(true),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
							s.Padding(0, 10), s.Radius(kitRadiusField),
							s.Background(s.Transparent), s.TextColor(p.Muted),
							s.Cursor(s.CursorPointer), p08Wash,
							s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
							s.Checked(s.Background(p.Active()), s.TextColor(p.Ink)),
						)).Role(ui.RoleButton).Focusable().Label(row.label).Checked(selected).
							OnHover(func(inside bool) {
								if inside {
									st.sel.Set(idx)
								}
							}).
							OnClick(func() {
								liveExecuteRow(a, lc, row)
							})
						el.Children(func() {
							ui.Text(row.label).Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Ink),
							))
							if row.meta != "" {
								ui.Text(row.meta).Style(s.Of(
									s.NoShrink(true), s.NoWrap(true),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
								))
							}
						})
						st.itemEls[row.key] = el
					}
					if truncFiles {
						ui.Text("文件搜索结果已截断，仅显示部分匹配项。").Style(s.Of(
							s.Padding(6, 10),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						))
					}
					if hasMore {
						ui.Button("加载更多结果").Style(s.Of(
							s.Width(s.Fill), s.Padding(6, 10), s.MarginTop(4), s.Radius(kitRadiusInner),
							s.Background(p.Elevated), s.TextColor(p.Ink),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
							s.Cursor(s.CursorPointer),
						)).OnClick(func() {
							liveRunSearch(lc, st, st.query.Peek(), st.kind.Peek(), st.scope.Peek(), true)
						})
					}
				})
			})

			// 34px 页脚
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(p08FootH), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Padding(0, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
			)).Children(func() {
				ui.Text(p08FootHint).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				))
				ui.Text(fmt.Sprintf("%d 项结果", len(rows))).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.FontFeatures("tnum"), s.TextColor(p.Subtle),
				))
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 历史右栏（PaneHistory 实时搜索与分页定位）

func liveHistorySearchPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	light := a.page.Peek() == 1
	p := palette(light)
	st := liveHistoryStateFor(a)
	if c := ui.Current(); c != nil {
		st.setPostUI(c.Post)
	}
	filterSig := a.Local("live.history.filter", func() any { return ui.NewSignal(0) }).(*ui.Signal[int])
	newTopicOpen := a.Local("live.history.newtopic.open", func() any { return ui.NewSignal(false) }).(*ui.Signal[bool])
	newTopicTitle := a.Local("live.history.newtopic.title", func() any { return ui.NewSignal("") }).(*ui.Signal[string])

	// #243 remounts the panel on a scope change. Never reuse another project's
	// history, nor fall back to the chat cache after a denied/empty reply.
	mounted := true
	refresh := func() {
		if !mounted {
			return
		}
		if q := strings.TrimSpace(st.query.Peek()); q != "" {
			liveRunSearch(lc, st, q, st.kind.Peek(), st.scope.Peek(), false)
		} else {
			liveLoadSessions(lc, st, st.scope.Peek(), false)
		}
	}
	stamp := liveHistoryStampNow(lc)
	st.mu.Lock()
	reuse := strings.TrimSpace(st.query.Peek()) == "" && st.sessStamp == stamp &&
		(liveSearchProject{st.lastProjectID, st.lastProjectGen}) == liveSearchProjectNow(lc) && st.lastScope == st.scope.Peek()
	if !reuse {
		st.gen++
		st.sessStamp = liveHistoryStamp{}
		st.sessions, st.hits, st.files = nil, nil, nil
		st.sessNext, st.nextCursor = nil, nil
		st.sessScopeIdx = 0
		st.filesLoading, st.filesTrunc = false, false
		st.loading, st.loadingMore = true, false
		st.sessScopes = nil
		st.sessErr, st.searchErr, st.filesErr = "", "", ""
		st.searchAuthErr, st.filesAuthErr = false, false
	}
	st.mu.Unlock()
	if !reuse {
		ui.Current().Post(refresh)
	}
	ui.OnCleanup(func() {
		mounted = false
		// 列表请求可在同一客户端的面板关闭时完成，避免设置往返触发重载。
		// 检索结果仍随面板卸载作废，尤其是需要重新核权的文件命中。
		if strings.TrimSpace(st.query.Peek()) != "" {
			st.mu.Lock()
			st.gen++
			st.mu.Unlock()
		}
	})
	liveSubscribeSearchEvents(lc, st, refresh)
	observedScope := st.scope.Peek()
	ui.Watch(st.scope.Get, func(scope, _ int) {
		if scope != observedScope {
			observedScope = scope
			refresh()
		}
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p.Card),
	)).Children(func() {
		// 顶部工具栏：范围切换、新建专题、状态筛选与搜索框
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 14, 10, 14), s.Gap(8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.SpaceBetween), s.Gap(6),
			)).Children(func() {
				currentLabel := liveHistoryScopeProj
				if lc.ProjectID() == "" {
					currentLabel = "私人会话"
				}
				kitSegmented(light, []string{currentLabel, liveHistoryScopeAll}, st.scope)
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Text(func() string {
						_ = st.rev.Get()
						q := strings.TrimSpace(st.query.Get())
						st.mu.Lock()
						defer st.mu.Unlock()
						if q == "" {
							return fmt.Sprintf("%d 条", len(st.sessions))
						}
						return fmt.Sprintf("%d 条", len(st.hits)+len(st.files))
					}).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						s.FontFeatures("tnum"), s.NoWrap(true),
					))
					ui.Button("新建专题").Style(s.Of(
						s.Padding(2, 8), s.Radius(kitRadiusInner),
						s.Background(p.Elevated), s.TextColor(p.Ink),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(func() { newTopicOpen.Set(!newTopicOpen.Peek()) })
					ui.Button("刷新").Style(s.Of(
						s.Padding(2, 8), s.Radius(kitRadiusInner),
						s.Background(p.Elevated), s.TextColor(p.Ink),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(func() {
						lc.Refresh()
						if q := strings.TrimSpace(st.query.Peek()); q != "" {
							liveRunSearch(lc, st, q, st.kind.Peek(), st.scope.Peek(), false)
						} else {
							liveLoadSessions(lc, st, st.scope.Peek(), false)
						}
					})
				})
			})

			ui.Show(newTopicOpen, func() {
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				)).Children(func() {
					in := ui.TextInput(newTopicTitle).Placeholder("输入专题标题…")
					in.Label("专题标题")
					in.Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 8),
						s.Radius(kitRadiusInner), s.Background(p.Elevated),
						s.BorderWidth(1), s.BorderColor(p.Line),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
					))
					ui.Button("创建").Style(s.Of(
						s.Height(30), s.Padding(0, 10), s.Radius(kitRadiusInner),
						s.Background(p.Ink), s.TextColor(p.OnAccent()),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).OnClick(func() {
						title := strings.TrimSpace(newTopicTitle.Peek())
						if title == "" {
							return
						}
						lc.CreateTopic(title, func(_ liveSession, err error) {
							if err == nil {
								newTopicTitle.Set("")
								newTopicOpen.Set(false)
								liveLoadSessions(lc, st, st.scope.Peek(), false)
								a.GoTo(1)
							}
						})
					})
				})
			})

			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			)).Children(func() {
				kitSegmented(light, []string{"进行中", "全部", "已归档"}, filterSig)
			})

			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(kitInputHeight), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.Padding(0, 10), s.Radius(kitRadiusField), s.Background(p.Veil(0.04)),
			)).Children(func() {
				icon("search", 14, p.Subtle)
				in := ui.TextInput(st.query).Placeholder("搜索历史会话、消息、任务或文件…")
				in.Label("搜索历史")
				in.Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Height(30), s.MinHeight(0), s.Padding(0),
					s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
					s.Hover(s.BorderColor(s.Transparent)), s.Focused(s.BorderColor(s.Transparent)),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
					s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
				))
				in.OnChange(func() {
					q := st.query.Peek()
					if strings.TrimSpace(q) == "" {
						liveLoadSessions(lc, st, st.scope.Peek(), false)
					} else {
						liveRunSearch(lc, st, q, st.kind.Peek(), st.scope.Peek(), false)
					}
				})
			})
		})

		// 列表区
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				_ = st.rev.Get()
				snap := lc.Snapshot()
				q := strings.TrimSpace(st.query.Get())

				st.mu.Lock()
				loading := st.loading || (q != "" && st.filesLoading)
				loadingMore := st.loadingMore
				sessions := append([]liveSession(nil), st.sessions...)
				hasMoreSessions := st.sessScopeIdx < len(st.sessScopes)
				sessErr := st.sessErr
				hits := append([]liveSearchHit(nil), st.hits...)
				files := append([]liveFileHit(nil), st.files...)
				hitsNext := st.nextCursor
				searchErr := st.searchErr
				filesErr := st.filesErr
				truncFiles := st.filesTrunc
				project := liveSearchProject{st.lastProjectID, st.lastProjectGen}
				gen := st.gen
				st.mu.Unlock()
				if project != liveSearchProjectNow(lc) {
					liveHistoryEmptyState(p, "正在加载…")
					return
				}
				check := liveSearchSelectionCheck(lc, st, project, gen)
				canChoose := func() bool {
					if msg := check(); msg != "" {
						st.notice.Set(msg)
						return false
					}
					return true
				}
				ui.DynamicOn(st.notice.Get, func(notice string) {
					if notice != "" {
						liveHistoryNoticeRow(p, notice, false)
					}
				})

				if q == "" {
					if sessErr != "" {
						liveHistoryNoticeRow(p, sessErr, true)
					}
					if loading && len(sessions) == 0 {
						liveHistoryEmptyState(p, "正在加载会话…")
						return
					}
					mode := filterSig.Get()
					var filtered []liveSession
					for _, sess := range sessions {
						if mode == 0 && sess.Archived {
							continue
						}
						if mode == 2 && !sess.Archived {
							continue
						}
						filtered = append(filtered, sess)
					}
					if len(filtered) == 0 && sessErr == "" {
						liveHistoryEmptyState(p, "暂无会话")
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical))).Children(func() {
						for _, sess := range filtered {
							sess := sess
							title := liveSearchSessionTitle(sess)
							projID := derefLiveStr(sess.ProjectID)
							active := sess.ID == snap.SessionID && projID == snap.ProjectID
							bg := s.Transparent
							if active {
								bg = p.Active()
							}
							ui.Row().Style(s.Of(
								s.Width(s.Fill), s.Padding(10, 14),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
								s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
								s.Background(bg), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(p.Hover())),
							)).Role(ui.RoleButton).Label(title).OnClick(func() {
								if !canChoose() || sess.ID == "" || !liveSearchPageAvailable(a, 1) {
									return
								}
								liveSearchOpenSession(a, lc, projID, sess.ID)
								shellStateFor(a).toolViewOpen.Set(false)
							}).Children(func() {
								ui.Text(title).Style(s.Of(
									s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Ink),
								))
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
									ui.Text(liveRoleLabel(sess.Role)).Style(s.Of(
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
									))
									if sess.Role == "topic" && lc.HasMethod("session.edit") {
										archLabel := "归档"
										nextArch := true
										if sess.Archived {
											archLabel = "恢复"
											nextArch = false
										}
										liveInlineAction(p, archLabel, func() {
											if canChoose() {
												lc.EditTopic(sess.ID, sess.Revision, nil, &nextArch)
											}
										})
									}
								})
							})
						}
						if hasMoreSessions {
							liveHistoryLoadMoreButton(p, loadingMore, func() {
								liveLoadSessions(lc, st, st.scope.Peek(), true)
							})
						}
					})
					return
				}

				if searchErr != "" {
					liveHistoryNoticeRow(p, searchErr, true)
				} else if filesErr != "" {
					liveHistoryNoticeRow(p, filesErr, true)
				}
				selectable := hits[:0]
				for _, h := range hits {
					if liveSearchHitAvailable(a, h) {
						selectable = append(selectable, h)
					}
				}
				hits = selectable
				if loading && len(hits)+len(files) == 0 {
					liveHistoryEmptyState(p, "正在搜索历史…")
					return
				}
				if len(hits)+len(files) == 0 && hitsNext == nil && searchErr == "" && filesErr == "" {
					liveHistoryEmptyState(p, "没有匹配的结果")
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical))).Children(func() {
					for _, h := range hits {
						lbl := liveSearchHitTitle(h)
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 14),
							s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
						)).Role(ui.RoleButton).Focusable().Label(lbl).OnClick(func() {
							if canChoose() && liveLocateHit(a, lc, h) {
								shellStateFor(a).toolViewOpen.Set(false)
							}
						}).Children(func() {
							ui.Text(lbl).Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Ink),
							))
							ui.Text(liveSearchKindLabel(h.Kind)).Style(s.Of(
								s.NoShrink(true),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
							))
						})
					}
					for _, f := range files {
						f := f
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 14),
							s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
						)).Role(ui.RoleButton).Focusable().Label(f.Path).OnClick(func() {
							if canChoose() {
								liveLocateFile(a, lc, project.id, f)
							}
						}).Children(func() {
							ui.Text(f.Path).Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Ink),
							))
							ui.Text("文件").Style(s.Of(
								s.NoShrink(true),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
							))
						})
					}
					if truncFiles {
						liveHistoryNoticeRow(p, "文件结果已截断，仅显示部分匹配", false)
					}
					if hitsNext != nil {
						liveHistoryLoadMoreButton(p, loadingMore, func() {
							liveRunSearch(lc, st, st.query.Peek(), st.kind.Peek(), st.scope.Peek(), true)
						})
					}
				})
			})
		})
	})
}

func liveHistoryNoticeRow(p Colors, msg string, isErr bool) {
	col := p.Subtle
	bg := p.Elevated
	if isErr {
		col = kitToneText(false, kitToneErr)
		bg = col.Alpha(0.1)
	}
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 14), s.Background(bg),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Text(msg).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(col),
		)
	})
}

func liveHistoryEmptyState(p Colors, msg string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(24, 14))).Children(func() {
		ui.Text(msg).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		)
	})
}

func liveHistoryLoadMoreButton(p Colors, loading bool, onClick func()) {
	label := "加载更多"
	if loading {
		label = "正在加载…"
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(10, 14))).Children(func() {
		ui.Button(label).Disabled(loading).Style(s.Of(
			s.Width(s.Fill), s.Padding(6, 10), s.Radius(kitRadiusInner),
			s.Background(p.Elevated), s.TextColor(p.Ink),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.Cursor(s.CursorPointer),
		)).OnClick(onClick)
	})
}
