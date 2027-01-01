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
//   - 空结果：空查询展示服务端会话与实时页面快捷入口；非空无命中显式空态；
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
	liveSearchFocusKey   = "live.search.focus"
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

// liveSearchFocus 保存最近一次从服务搜索定位到的稳定目标，供页面/右栏衔接。
type liveSearchFocus struct {
	mu                sync.Mutex
	rev               *ui.Signal[uint64]
	MessageID         string
	ScrolledMessageID string
	TaskProjectID     string
	TaskID            string
	FileProjectID     string
	FileRootID        string
	FilePath          string
}

func liveSearchFocusFor(a *App) *liveSearchFocus {
	if a == nil {
		return nil
	}
	return a.Local(liveSearchFocusKey, func() any {
		return &liveSearchFocus{rev: ui.NewSignal(uint64(0))}
	}).(*liveSearchFocus)
}

func liveSearchFocusVersion(a *App) uint64 {
	if f := liveSearchFocusFor(a); f != nil && f.rev != nil {
		return f.rev.Get()
	}
	return 0
}

func liveFocusedMessageID(a *App) string {
	if f := liveSearchFocusFor(a); f != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.MessageID
	}
	return ""
}

func liveShouldScrollMessage(a *App, msgID string) bool {
	if f := liveSearchFocusFor(a); f != nil && msgID != "" {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.MessageID == msgID && f.ScrolledMessageID != msgID {
			f.ScrolledMessageID = msgID
			return true
		}
	}
	return false
}

func liveSetFocusMessage(a *App, msgID string) {
	if f := liveSearchFocusFor(a); f != nil {
		f.mu.Lock()
		f.MessageID = strings.TrimSpace(msgID)
		f.ScrolledMessageID = ""
		f.mu.Unlock()
		if f.rev != nil {
			f.rev.Set(f.rev.Peek() + 1)
		}
	}
}

func liveSetFocusTask(a *App, projectID, taskID string) {
	if f := liveSearchFocusFor(a); f != nil {
		f.mu.Lock()
		f.TaskProjectID = strings.TrimSpace(projectID)
		f.TaskID = strings.TrimSpace(taskID)
		f.mu.Unlock()
		if f.rev != nil {
			f.rev.Set(f.rev.Peek() + 1)
		}
	}
}

func liveSetFocusFile(a *App, projectID, rootID, path string) {
	if f := liveSearchFocusFor(a); f != nil {
		f.mu.Lock()
		f.FileProjectID = strings.TrimSpace(projectID)
		f.FileRootID = strings.TrimSpace(rootID)
		f.FilePath = strings.TrimSpace(path)
		f.mu.Unlock()
		if f.rev != nil {
			f.rev.Set(f.rev.Peek() + 1)
		}
	}
}

// liveSearchRow 表示一条可执行的实时搜索或快捷跳转条目。
type liveSearchRow struct {
	key      string
	group    string
	kind     string
	label    string
	meta     string
	hit      *liveSearchHit
	file     *liveFileHit
	fileProj string
	run      func(*App, *liveClient) bool
}

// liveQueryState 管理一次实时搜索（全局面板或历史右栏）的查询、分页、权限错误和代数。
type liveQueryState struct {
	query    *ui.Signal[string]
	scope    *ui.Signal[int] // 0 = 当前项目, 1 = 全部项目
	kind     *ui.Signal[string]
	sel      *ui.Signal[int]
	rev      *ui.Signal[uint64]
	searchEl ui.Element
	itemEls  map[string]ui.Element

	mu            sync.Mutex
	postUI        func(func())
	gen           uint64
	loading       bool
	loadingMore   bool
	lastQuery     string
	lastScope     int
	lastKind      string
	lastProjectID string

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
}

func newLiveQueryState(defaultScope int) *liveQueryState {
	return &liveQueryState{
		query:     ui.NewSignal(""),
		scope:     ui.NewSignal(defaultScope),
		kind:      ui.NewSignal(""),
		sel:       ui.NewSignal(0),
		rev:       ui.NewSignal(uint64(0)),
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
		return kind
	}
}

// liveLocateHit 按服务稳定 ID 定位到对应会话、消息、任务或实时页面。
func liveLocateHit(a *App, lc *liveClient, hit liveSearchHit) bool {
	if a == nil || lc == nil {
		return false
	}
	projID := derefLiveStr(hit.ProjectID)
	sessID := derefLiveStr(hit.SessionID)
	switch hit.Kind {
	case "project":
		if hit.ID == "" {
			return false
		}
		liveProjectsStateOf(a, lc).selectProject(hit.ID)
		a.GoTo(12)
		return true
	case "session":
		if hit.ID == "" {
			return false
		}
		lc.OpenSession(projID, hit.ID)
		a.GoTo(1)
		return true
	case "message":
		if sessID == "" || hit.ID == "" {
			return false
		}
		lc.openSession(projID, sessID, hit.ID)
		liveSetFocusMessage(a, hit.ID)
		a.GoTo(1)
		return true
	case "task":
		liveSetFocusTask(a, projID, hit.ID)
		liveTasksFor(a).OpenTask(projID, hit.ID)
		a.GoTo(11)
		return true
	case "memory":
		a.GoTo(13)
		return true
	case "plan":
		a.GoTo(6)
		return true
	case "node":
		a.GoTo(16)
		return true
	case "model":
		a.GoTo(7)
		return true
	case "approval", "notification":
		a.GoTo(14)
		return true
	default:
		return false
	}
}

// liveLocateFile 按服务文件检索结果定位到项目文件面板并在授权根中打开目标文件。
func liveLocateFile(a *App, lc *liveClient, projID string, f liveFileHit) bool {
	if a == nil || lc == nil || f.Path == "" || f.RootID == "" || projID == "" || projID != lc.ProjectID() {
		return false
	}
	liveSetFocusFile(a, projID, f.RootID, f.Path)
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
	activeProj := lc.ProjectID()
	projID := ""
	if scope == 0 {
		projID = activeProj
	}

	loadFiles := !loadMore && (kind == "" || kind == "file") && activeProj != "" && trimmed != "" && !strings.ContainsAny(trimmed, "/\\")
	st.mu.Lock()
	var after *int64
	if loadMore {
		if st.nextCursor == nil || st.loadingMore || st.lastProjectID != activeProj || st.lastQuery != trimmed || st.lastScope != scope || st.lastKind != kind {
			st.mu.Unlock()
			return
		}
		afterVal := *st.nextCursor
		after = &afterVal
		st.loadingMore = true
	} else {
		st.gen++
		st.lastQuery = trimmed
		st.lastKind = kind
		st.lastScope = scope
		st.lastProjectID = activeProj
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
			if gen != st.gen || lc.ProjectID() != activeProj {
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
				st.searchErr = formatLiveError(err)
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			var resp liveSearchResp
			if uErr := json.Unmarshal(raw, &resp); uErr != nil {
				st.searchErr = formatLiveError(uErr)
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
			if gen != st.gen || lc.ProjectID() != activeProj {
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
				st.filesErr = formatLiveError(err)
				st.mu.Unlock()
				st.bumpAsync()
				return
			}
			var resp liveSearchFilesResp
			if uErr := json.Unmarshal(raw, &resp); uErr != nil {
				st.filesErr = formatLiveError(uErr)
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
	project := lc.ProjectID()
	st.mu.Lock()
	if loadMore && (st.loading || st.loadingMore || st.lastScope != scope || st.lastProjectID != project || st.sessScopeIdx >= len(st.sessScopes)) {
		st.mu.Unlock()
		return
	}
	if !loadMore {
		st.gen++
		st.lastScope, st.lastProjectID = scope, project
		st.sessions, st.sessNext = nil, nil
		st.sessScopes, st.sessScopeIdx = []string{project}, 0
		st.loading = true
	} else {
		st.loadingMore = true
	}
	st.sessErr = ""
	gen := st.gen
	st.mu.Unlock()
	st.bump()

	fail := func(err error) {
		st.mu.Lock()
		if st.gen != gen || lc.ProjectID() != project {
			st.mu.Unlock()
			return
		}
		st.loading, st.loadingMore = false, false
		st.sessErr = formatLiveError(err)
		if isLiveAuthError(err) {
			st.sessions, st.sessNext, st.sessScopes = nil, nil, nil
		}
		st.mu.Unlock()
		st.bumpAsync()
	}
	var loadPage func()
	loadPage = func() {
		st.mu.Lock()
		if st.gen != gen || lc.ProjectID() != project {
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
			if st.gen != gen || lc.ProjectID() != project {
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
			if st.gen != gen || lc.ProjectID() != project {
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
			"message.created", "message.changed",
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
	rows := []liveSearchRow{
		{
			key: "quick:mio", group: "快速跳转", kind: "session",
			label: "Mio 主聊", meta: "主对话",
			run: func(a *App, lc *liveClient) bool {
				lc.OpenSession("", liveDefaultSession)
				a.GoTo(1)
				return true
			},
		},
	}
	for _, sess := range snap.Sessions {
		if sess.Archived || sess.ID == liveDefaultSession {
			continue
		}
		sCopy := sess
		projID := derefLiveStr(sCopy.ProjectID)
		title := sCopy.Title
		if title == "" {
			title = sCopy.ID
		}
		rows = append(rows, liveSearchRow{
			key: "quick:sess:" + sCopy.ID, group: "服务端会话", kind: "session",
			label: title, meta: sCopy.Role,
			run: func(a *App, lc *liveClient) bool {
				lc.OpenSession(projID, sCopy.ID)
				a.GoTo(1)
				return true
			},
		})
	}
	navs := []struct {
		id    string
		page  int
		label string
		meta  string
	}{
		{"live:page:12", 12, "项目管理", "第 12 页"},
		{"live:page:4", 4, "全局看板", "第 4 页"},
		{"live:page:11", 11, "交办与任务详情", "第 11 页"},
		{"live:page:6", 6, "定时计划", "第 6 页"},
		{"live:page:13", 13, "记忆中心", "第 13 页"},
		{"live:page:7", 7, "模型配置", "第 7 页"},
		{"live:page:15", 15, "预算与用量", "第 15 页"},
		{"live:page:14", 14, "通知与审批", "第 14 页"},
		{"live:page:16", 16, "节点与监听", "第 16 页"},
		{"live:page:20", prefsPage, "外观与快捷键", "第 20 页"},
	}
	for _, n := range navs {
		n := n
		rows = append(rows, liveSearchRow{
			key: n.id, group: "实时页面", kind: "page",
			label: n.label, meta: n.meta,
			run: func(a *App, _ *liveClient) bool {
				a.GoTo(n.page)
				return true
			},
		})
	}
	rows = append(rows, liveSearchRow{
		key: "live:cmd:refresh", group: "服务操作", kind: "cmd",
		label: "刷新服务状态与会话", meta: "RPC",
		run: func(_ *App, lc *liveClient) bool {
			lc.Refresh()
			return true
		},
	})
	return rows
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
	activeProj := st.lastProjectID
	st.mu.Unlock()
	if activeProj != lc.ProjectID() {
		return nil, "", false, true, false
	}

	for _, h := range hits {
		h := h
		lbl := strings.TrimSpace(h.Label)
		if lbl == "" {
			lbl = h.ID
		}
		rows = append(rows, liveSearchRow{
			key:   "hit:" + h.Kind + ":" + h.ID,
			group: "服务结果",
			kind:  h.Kind,
			label: lbl,
			meta:  liveSearchKindLabel(h.Kind),
			hit:   &h,
			run: func(a *App, lc *liveClient) bool {
				return liveLocateHit(a, lc, h)
			},
		})
	}
	for _, f := range files {
		f := f
		rows = append(rows, liveSearchRow{
			key:      "file:" + f.RootID + ":" + f.Path,
			group:    "项目文件",
			kind:     "file",
			label:    f.Path,
			meta:     "文件",
			file:     &f,
			fileProj: activeProj,
			run: func(a *App, lc *liveClient) bool {
				return liveLocateFile(a, lc, activeProj, f)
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
	if a.Page() == overlaysPage {
		a.closeOverlays()
		return
	}
	a.palette.Set(false)
}

func liveExecuteRow(a *App, lc *liveClient, row liveSearchRow) {
	if a == nil || lc == nil || row.run == nil {
		return
	}
	if a.Page() == overlaysPage {
		a.closeOverlays()
	} else {
		a.palette.Set(false)
	}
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
	ui.Watch(func() string {
		_ = lc.WatchScope()
		return lc.ProjectID()
	}, func(_, _ string) { refresh() })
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
			input.Placeholder("搜索服务端会话、消息、任务或项目文件…")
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
						ui.Text("正在检索服务端数据…").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
						)
					})
					return
				}
				if len(rows) == 0 && q != "" && !hasMore && errMsg == "" {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(24, 14), s.Align(s.Center), s.Gap(4),
					)).Children(func() {
						ui.Text("没有匹配的服务端结果").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
						)
						ui.Text("仅展示来自 Mio 服务的会话、消息、任务和项目文件。").Style(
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
	p := palette(a.Page() == 1)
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
	st.mu.Lock()
	st.gen++
	st.sessions, st.hits, st.files = nil, nil, nil
	st.sessNext, st.nextCursor = nil, nil
	st.sessScopeIdx = 0
	st.filesLoading, st.filesTrunc = false, false
	st.loading, st.loadingMore = true, false
	st.sessScopes = nil
	st.sessErr, st.searchErr, st.filesErr = "", "", ""
	st.mu.Unlock()
	ui.Current().Post(refresh)
	ui.OnCleanup(func() { mounted = false; st.mu.Lock(); st.gen++; st.mu.Unlock() })
	liveSubscribeSearchEvents(lc, st, refresh)
	ui.Watch(st.scope.Get, func(_, _ int) { refresh() })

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
				kitSegmented(a.Page() == 1, []string{currentLabel, liveHistoryScopeAll}, st.scope)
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
				kitSegmented(a.Page() == 1, []string{"进行中", "全部", "已归档"}, filterSig)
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
				activeProj := st.lastProjectID
				st.mu.Unlock()

				if q == "" {
					if sessErr != "" {
						liveHistoryNoticeRow(p, sessErr, true)
					}
					if loading && len(sessions) == 0 {
						liveHistoryEmptyState(p, "正在加载服务端会话…")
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
						liveHistoryEmptyState(p, "暂无服务端会话")
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical))).Children(func() {
						for _, sess := range filtered {
							sess := sess
							title := liveSessionDisplayTitle(sess)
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
								lc.OpenSession(projID, sess.ID)
								a.GoTo(1)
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
											lc.EditTopic(sess.ID, sess.Revision, nil, &nextArch)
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
				if loading && len(hits)+len(files) == 0 {
					liveHistoryEmptyState(p, "正在检索服务端历史…")
					return
				}
				if len(hits)+len(files) == 0 && searchErr == "" && filesErr == "" {
					liveHistoryEmptyState(p, "没有匹配的服务端结果")
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical))).Children(func() {
					for _, h := range hits {
						h := h
						lbl := strings.TrimSpace(h.Label)
						if lbl == "" {
							lbl = h.ID
						}
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 14),
							s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
						)).Role(ui.RoleButton).Focusable().Label(lbl).OnClick(func() {
							if liveLocateHit(a, lc, h) {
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
							liveLocateFile(a, lc, activeProj, f)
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
