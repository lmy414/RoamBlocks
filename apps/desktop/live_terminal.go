package main

// 实时模式受限终端面板（#224）：
// - 通过 init() 注册 PaneTerminal，覆盖 workspace.terminal.* 与 workspace.terminal.output。
// - 沿用 v12 风格与 page09 原生终端控件，不写入主聊、工作台偏好或日志。
// - 按流协议处理 output / gap / exit 与断线重连、项目切换和撤权清理。

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func init() {
	registerLivePanel(PaneTerminal, liveTerminalPanelDraw)
}

const (
	liveTermDefaultCols  = 80
	liveTermDefaultRows  = 24
	liveTermMaxLines     = 300
	liveTermResizeDelay  = 180 * time.Millisecond
	liveTermLocalKey     = "live.terminal"
	liveTermCap          = "workspace.terminal"
	liveTermFilesReadCap = "workspace.files.read"
)

type liveTermProject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	BotName     string   `json:"botName"`
	State       string   `json:"state"`
	Permissions []string `json:"permissions"`
}

type liveTermRoot struct {
	RootID string `json:"rootId"`
	Name   string `json:"name"`
}

type liveTermInfo struct {
	ID     string `json:"id"`
	RootID string `json:"rootId"`
	Cols   int    `json:"cols"`
	Rows   int    `json:"rows"`
	Status string `json:"status"`
	Seq    int64  `json:"seq"`
}

type liveTermStreamEvent struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Seq  int64  `json:"seq"`
	Data string `json:"data"`
	Code int    `json:"code"`
}

type liveTermSession struct {
	info        liveTermInfo
	lastSeq     int64
	hasGap      bool
	gapSeq      int64
	exitCode    *int
	streamState string // "", "connecting", "streaming", "disconnected", "revoked", "exited", "conflict"
	streamErr   string
	streamGen   uint64
	cancel      context.CancelFunc
	lines       []p09Line
	curLine     p09Line
	curCol      int
	escBuf      string
	inEsc       bool
	inOSC       bool
	curTone     p09Tone
	inputQueue  []string
	inputBusy   bool
}

type liveTerminalState struct {
	app *App
	lc  *liveClient

	rev      *ui.Signal[uint64]
	expanded *ui.Signal[bool]

	mu               sync.Mutex
	closed           bool
	unsubEvents      func()
	lastSeenProjID   string
	selectedProjID   string
	projects         []liveTermProject
	projectsLoaded   bool
	projectsErr      string
	roots            []liveTermRoot
	selectedRootID   string
	rootsErr         string
	sessions         map[string]*liveTermSession
	order            []string
	activeID         string
	listLoading      bool
	listErr          string
	opError          string
	revokedNotice    string
	preedit          string
	resizeTimer      *time.Timer
	lastViewportCols int
	lastViewportRows int
	loadGen          uint64
}

func liveTerminalStateFor(a *App, lc *liveClient) *liveTerminalState {
	if a == nil {
		return nil
	}
	st, ok := a.Local(liveTermLocalKey, func() any {
		return newLiveTerminalState(a, lc)
	}).(*liveTerminalState)
	if !ok || st == nil {
		return newLiveTerminalState(a, lc)
	}
	if st.lc != lc && lc != nil {
		st.attachClient(lc)
	}
	return st
}

func newLiveTerminalState(a *App, lc *liveClient) *liveTerminalState {
	st := &liveTerminalState{
		app:      a,
		rev:      ui.NewSignal(uint64(0)),
		expanded: ui.NewSignal(false),
		sessions: map[string]*liveTermSession{},
	}
	if lc != nil {
		st.attachClient(lc)
	}
	return st
}

func (st *liveTerminalState) attachClient(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	st.mu.Lock()
	if st.unsubEvents != nil {
		st.unsubEvents()
		st.unsubEvents = nil
	}
	st.lc = lc
	projID := lc.ProjectID()
	st.lastSeenProjID = projID
	st.selectedProjID = projID
	st.mu.Unlock()

	unsub := lc.SubscribeEvents(func(raw json.RawMessage) {
		st.handleServiceEvent(raw)
	})
	st.mu.Lock()
	if st.closed {
		st.mu.Unlock()
		unsub()
		return
	}
	st.unsubEvents = unsub
	st.mu.Unlock()

	st.loadProjects()
	if projID != "" {
		st.reloadProject(projID)
	}
}

func (st *liveTerminalState) Close() {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.closed {
		st.mu.Unlock()
		return
	}
	st.closed = true
	if st.resizeTimer != nil {
		st.resizeTimer.Stop()
		st.resizeTimer = nil
	}
	unsub := st.unsubEvents
	st.unsubEvents = nil
	for _, s := range st.sessions {
		if s.cancel != nil {
			s.cancel()
			s.cancel = nil
		}
		s.lines = nil
		s.curLine = nil
		s.inputQueue = nil
	}
	st.sessions = map[string]*liveTermSession{}
	st.order = nil
	st.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func (st *liveTerminalState) touch() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveTerminalState) setExpanded(v bool) {
	if st == nil || st.expanded == nil {
		return
	}
	if st.expanded.Peek() != v {
		st.expanded.Set(v)
	}
}

func (st *liveTerminalState) syncActiveProjectFromClient() {
	if st == nil || st.lc == nil {
		return
	}
	lcProj := st.lc.ProjectID()
	st.mu.Lock()
	if lcProj != st.lastSeenProjID {
		st.lastSeenProjID = lcProj
		if lcProj != st.selectedProjID {
			st.mu.Unlock()
			st.selectProject(lcProj)
			return
		}
	}
	st.mu.Unlock()
}

func (st *liveTerminalState) selectProject(projectID string) {
	projectID = strings.TrimSpace(projectID)
	st.mu.Lock()
	st.selectedProjID = projectID
	st.roots = nil
	st.selectedRootID = ""
	st.rootsErr = ""
	st.listErr = ""
	st.opError = ""
	st.revokedNotice = ""
	st.preedit = ""
	for _, sess := range st.sessions {
		if sess.cancel != nil {
			sess.cancel()
			sess.cancel = nil
		}
		if sess.streamState == "streaming" || sess.streamState == "connecting" {
			sess.streamState = "disconnected"
		}
	}
	st.sessions = map[string]*liveTermSession{}
	st.order = nil
	st.activeID = ""
	st.loadGen++
	st.mu.Unlock()
	st.touch()

	if projectID != "" {
		st.reloadProject(projectID)
	}
}

func (st *liveTerminalState) handleServiceEvent(raw json.RawMessage) {
	var env liveEventEnvelope
	if json.Unmarshal(raw, &env) != nil {
		return
	}
	evProj := ""
	if env.ProjectID != nil {
		evProj = *env.ProjectID
	}
	switch env.Type {
	case "project.changed":
		st.loadProjects()
		st.mu.Lock()
		curProj := st.selectedProjID
		st.mu.Unlock()
		if curProj != "" && (evProj == "" || evProj == curProj) {
			st.reloadProject(curProj)
		}
	case "workspace.changed":
		var data struct {
			Kind   string `json:"kind"`
			Action string `json:"action"`
			ID     string `json:"id"`
		}
		_ = json.Unmarshal(env.Data, &data)
		if data.Kind == "terminal" {
			st.mu.Lock()
			curProj := st.selectedProjID
			st.mu.Unlock()
			if curProj != "" && evProj == curProj {
				st.refreshTerminalList(curProj)
			}
		}
	}
}

func (st *liveTerminalState) loadProjects() {
	if st == nil || st.lc == nil {
		return
	}
	st.lc.Call("project.list", "", map[string]any{"limit": 50}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.projectsErr = formatLiveError(err)
			st.mu.Unlock()
			st.touch()
			return
		}
		var resp struct {
			Items []liveTermProject `json:"items"`
		}
		if uErr := json.Unmarshal(raw, &resp); uErr != nil {
			st.projectsErr = uErr.Error()
			st.mu.Unlock()
			st.touch()
			return
		}
		st.projects = resp.Items
		st.projectsLoaded = true
		st.projectsErr = ""
		st.mu.Unlock()
		st.touch()
	})
}

func (st *liveTerminalState) reloadProject(projectID string) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.refreshRoots(projectID)
	st.refreshTerminalList(projectID)
}

func (st *liveTerminalState) refreshRoots(projectID string) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.mu.Lock()
	gen := st.loadGen
	st.mu.Unlock()

	st.lc.Call("workspace.roots", projectID, map[string]any{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		if st.closed || st.selectedProjID != projectID || st.loadGen != gen {
			st.mu.Unlock()
			return
		}
		if err != nil {
			st.roots = nil
			st.selectedRootID = ""
			st.rootsErr = formatLiveError(err)
			st.mu.Unlock()
			st.touch()
			return
		}
		var roots []liveTermRoot
		if uErr := json.Unmarshal(raw, &roots); uErr != nil {
			st.rootsErr = uErr.Error()
			st.mu.Unlock()
			st.touch()
			return
		}
		st.roots = roots
		st.rootsErr = ""
		found := false
		for _, r := range roots {
			if r.RootID == st.selectedRootID {
				found = true
				break
			}
		}
		if !found {
			if len(roots) > 0 {
				st.selectedRootID = roots[0].RootID
			} else {
				st.selectedRootID = ""
			}
		}
		st.mu.Unlock()
		st.touch()
	})
}

func (st *liveTerminalState) refreshTerminalList(projectID string) {
	if st == nil || st.lc == nil || projectID == "" {
		return
	}
	st.mu.Lock()
	gen := st.loadGen
	st.listLoading = true
	st.mu.Unlock()
	st.touch()

	st.lc.Call("workspace.terminal.list", projectID, map[string]any{}, "", func(raw json.RawMessage, err error) {
		var toAttach []*liveTermSession
		st.mu.Lock()
		if st.closed || st.selectedProjID != projectID || st.loadGen != gen {
			st.mu.Unlock()
			return
		}
		st.listLoading = false
		if err != nil {
			code := miosvc.Code(err)
			st.listErr = formatLiveError(err)
			if code == "FORBIDDEN" || code == "UNAUTHENTICATED" {
				st.revokedNotice = "终端权限已被撤销或项目未授权"
				for _, sess := range st.sessions {
					if sess.cancel != nil {
						sess.cancel()
						sess.cancel = nil
					}
					sess.streamState = "revoked"
				}
			}
			st.mu.Unlock()
			st.touch()
			return
		}
		var items []liveTermInfo
		if uErr := json.Unmarshal(raw, &items); uErr != nil {
			st.listErr = uErr.Error()
			st.mu.Unlock()
			st.touch()
			return
		}
		st.listErr = ""
		st.revokedNotice = ""

		seen := make(map[string]bool, len(items))
		newOrder := make([]string, 0, len(items))
		for _, info := range items {
			seen[info.ID] = true
			newOrder = append(newOrder, info.ID)
			sess, ok := st.sessions[info.ID]
			if !ok {
				sess = &liveTermSession{
					info: info,
				}
				st.sessions[info.ID] = sess
			} else {
				sess.info = info
			}
			if info.Status == "exited" {
				if sess.cancel != nil {
					sess.cancel()
					sess.cancel = nil
				}
				sess.streamState = "exited"
			} else if sess.cancel == nil && sess.streamState != "revoked" && sess.streamState != "conflict" {
				toAttach = append(toAttach, sess)
			}
		}

		for id, sess := range st.sessions {
			if !seen[id] {
				if sess.cancel != nil {
					sess.cancel()
					sess.cancel = nil
				}
				delete(st.sessions, id)
			}
		}
		st.order = newOrder
		if !seen[st.activeID] {
			if len(newOrder) > 0 {
				st.activeID = newOrder[0]
			} else {
				st.activeID = ""
			}
		}
		st.mu.Unlock()
		st.touch()

		for _, sess := range toAttach {
			st.startStream(projectID, sess)
		}
	})
}

func (st *liveTerminalState) openTerminal() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	projID := st.selectedProjID
	rootID := st.selectedRootID
	cols := st.lastViewportCols
	rows := st.lastViewportRows
	st.opError = ""
	st.revokedNotice = ""
	st.mu.Unlock()

	if projID == "" {
		st.setOpError("请先选择已授权项目")
		return
	}
	if rootID == "" {
		st.setOpError("缺少可用的项目授权目录（rootId）")
		return
	}
	cols, rows = clampTermSize(cols, rows)
	key := st.lc.NewKey()
	st.lc.Call("workspace.terminal.open", projID, map[string]any{
		"rootId": rootID,
		"cols":   cols,
		"rows":   rows,
	}, key, func(raw json.RawMessage, err error) {
		if err != nil {
			st.setOpError(formatLiveError(err))
			return
		}
		var info liveTermInfo
		if uErr := json.Unmarshal(raw, &info); uErr != nil {
			st.setOpError(uErr.Error())
			return
		}
		st.mu.Lock()
		if st.closed || st.selectedProjID != projID {
			st.mu.Unlock()
			return
		}
		sess := &liveTermSession{
			info: info,
		}
		st.sessions[info.ID] = sess
		found := false
		for _, id := range st.order {
			if id == info.ID {
				found = true
				break
			}
		}
		if !found {
			st.order = append(st.order, info.ID)
		}
		st.activeID = info.ID
		st.opError = ""
		st.mu.Unlock()
		st.touch()
		st.startStream(projID, sess)
	})
}

func (st *liveTerminalState) stopTerminal(id string) {
	if st == nil || st.lc == nil || id == "" {
		return
	}
	st.mu.Lock()
	projID := st.selectedProjID
	if sess, ok := st.sessions[id]; ok {
		if sess.cancel != nil {
			sess.cancel()
			sess.cancel = nil
		}
		sess.streamState = "exited"
	}
	st.mu.Unlock()

	key := st.lc.NewKey()
	st.lc.Call("workspace.terminal.stop", projID, map[string]any{"id": id}, key, func(raw json.RawMessage, err error) {
		if err != nil && miosvc.Code(err) != "NOT_FOUND" {
			st.setOpError(formatLiveError(err))
			return
		}
		st.mu.Lock()
		if sess, ok := st.sessions[id]; ok {
			if sess.cancel != nil {
				sess.cancel()
				sess.cancel = nil
			}
			sess.lines = nil
			sess.curLine = nil
			sess.inputQueue = nil
			delete(st.sessions, id)
		}
		nextOrder := make([]string, 0, len(st.order))
		for _, oid := range st.order {
			if oid != id {
				nextOrder = append(nextOrder, oid)
			}
		}
		st.order = nextOrder
		if st.activeID == id {
			if len(nextOrder) > 0 {
				st.activeID = nextOrder[0]
			} else {
				st.activeID = ""
			}
		}
		st.opError = ""
		st.mu.Unlock()
		st.touch()
	})
}

func (st *liveTerminalState) selectTerminal(id string) {
	st.mu.Lock()
	if _, ok := st.sessions[id]; ok {
		st.activeID = id
		st.preedit = ""
	}
	st.mu.Unlock()
	st.touch()
}

func (st *liveTerminalState) reconnectActive() {
	st.mu.Lock()
	projID := st.selectedProjID
	sess := st.activeSessionLocked()
	if sess == nil || projID == "" {
		st.mu.Unlock()
		return
	}
	sess.streamErr = ""
	sess.streamState = "connecting"
	st.mu.Unlock()
	st.touch()
	st.startStream(projID, sess)
}

func (st *liveTerminalState) startStream(projectID string, sess *liveTermSession) {
	if st == nil || st.lc == nil || sess == nil || projectID == "" {
		return
	}
	st.mu.Lock()
	if st.closed || st.selectedProjID != projectID {
		st.mu.Unlock()
		return
	}
	if sess.info.Status == "exited" {
		st.mu.Unlock()
		return
	}
	if sess.cancel != nil {
		sess.cancel()
	}
	parentCtx := st.lc.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	sess.cancel = cancel
	sess.streamGen++
	gen := sess.streamGen
	sess.streamState = "connecting"
	sess.streamErr = ""
	termID := sess.info.ID
	after := sess.lastSeq
	st.mu.Unlock()
	st.touch()

	go func() {
		defer cancel()
		err := st.lc.Stream(ctx, "workspace.terminal.output", projectID, map[string]any{
			"id":    termID,
			"after": after,
		}, func(raw json.RawMessage) error {
			var ev liveTermStreamEvent
			if uErr := json.Unmarshal(raw, &ev); uErr != nil {
				return uErr
			}
			st.lc.dispatchUI(func() {
				st.applyStreamEvent(projectID, termID, gen, ev)
			})
			return nil
		})
		st.lc.dispatchUI(func() {
			st.handleStreamEnd(projectID, termID, gen, err)
		})
	}()
}

func (st *liveTerminalState) applyStreamEvent(projectID, termID string, gen uint64, ev liveTermStreamEvent) {
	st.mu.Lock()
	if st.closed || st.selectedProjID != projectID {
		st.mu.Unlock()
		return
	}
	sess, ok := st.sessions[termID]
	if !ok || sess.streamGen != gen {
		st.mu.Unlock()
		return
	}
	if ev.Seq > sess.lastSeq {
		sess.lastSeq = ev.Seq
	}
	if ev.Seq > sess.info.Seq {
		sess.info.Seq = ev.Seq
	}
	sess.streamState = "streaming"
	sess.streamErr = ""
	switch ev.Type {
	case "output":
		sess.appendOutput(ev.Data)
	case "gap":
		sess.hasGap = true
		sess.gapSeq = ev.Seq
		sess.appendNoticeLine(fmt.Sprintf("[回放中断] 部分历史输出已超出服务端回放缓冲（已跳至 seq %d）", ev.Seq), p09ToneDim)
	case "exit":
		code := ev.Code
		sess.exitCode = &code
		sess.info.Status = "exited"
		sess.streamState = "exited"
		if sess.cancel != nil {
			sess.cancel()
			sess.cancel = nil
		}
		sess.appendNoticeLine(fmt.Sprintf("[进程已退出，退出码 %d]", code), p09ToneDim)
	}
	st.mu.Unlock()
	st.touch()
}

func (st *liveTerminalState) handleStreamEnd(projectID, termID string, gen uint64, err error) {
	st.mu.Lock()
	if st.closed || st.selectedProjID != projectID {
		st.mu.Unlock()
		return
	}
	sess, ok := st.sessions[termID]
	if !ok || sess.streamGen != gen {
		st.mu.Unlock()
		return
	}
	if sess.cancel != nil {
		sess.cancel()
		sess.cancel = nil
	}
	if sess.info.Status == "exited" || sess.streamState == "exited" {
		st.mu.Unlock()
		st.touch()
		return
	}
	if err == nil {
		sess.streamState = "disconnected"
		st.mu.Unlock()
		st.touch()
		return
	}
	code := miosvc.Code(err)
	sess.streamErr = formatLiveError(err)
	switch code {
	case "FORBIDDEN", "UNAUTHENTICATED", "NOT_FOUND", "UNAVAILABLE":
		sess.streamState = "revoked"
		if code == "FORBIDDEN" || code == "UNAUTHENTICATED" {
			st.revokedNotice = "终端会话权限已撤销"
		} else if code == "NOT_FOUND" {
			st.revokedNotice = "终端会话已关闭或过期"
		}
		sess.appendNoticeLine("[会话中断] "+sess.streamErr, p09ToneDim)
	case "CONFLICT":
		sess.streamState = "conflict"
		sess.appendNoticeLine("[订阅冲突] "+sess.streamErr, p09ToneDim)
	default:
		sess.streamState = "disconnected"
		sess.appendNoticeLine("[连接中断] "+sess.streamErr, p09ToneDim)
	}
	st.mu.Unlock()
	st.touch()
}

func (st *liveTerminalState) sendInput(text string) {
	if st == nil || st.lc == nil || text == "" {
		return
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, '\x00') {
		return
	}
	st.mu.Lock()
	projID := st.selectedProjID
	sess := st.activeSessionLocked()
	if sess == nil || projID == "" || sess.info.Status != "running" {
		st.mu.Unlock()
		return
	}
	for len(text) > 0 {
		chunk := text
		if len(chunk) > 4096 {
			// Split on rune boundary at <= 4096 bytes.
			n := 4096
			for n > 0 && !utf8.RuneStart(chunk[n]) {
				n--
			}
			if n == 0 {
				n = 4096
			}
			chunk = text[:n]
			text = text[n:]
		} else {
			text = ""
		}
		sess.inputQueue = append(sess.inputQueue, chunk)
	}
	if sess.inputBusy {
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	st.pumpInputQueue(projID, sess.info.ID)
}

func (st *liveTerminalState) pumpInputQueue(projectID, termID string) {
	st.mu.Lock()
	if st.closed || st.selectedProjID != projectID {
		st.mu.Unlock()
		return
	}
	sess, ok := st.sessions[termID]
	if !ok || sess.inputBusy || len(sess.inputQueue) == 0 || sess.info.Status != "running" {
		st.mu.Unlock()
		return
	}
	// Merge queued chunks up to 4096 bytes to minimize RPC roundtrips.
	var b strings.Builder
	consumed := 0
	for i, chunk := range sess.inputQueue {
		if b.Len()+len(chunk) > 4096 && b.Len() > 0 {
			break
		}
		b.WriteString(chunk)
		consumed = i + 1
	}
	sess.inputQueue = sess.inputQueue[consumed:]
	sess.inputBusy = true
	payload := b.String()
	st.mu.Unlock()

	key := st.lc.NewKey()
	st.lc.Call("workspace.terminal.input", projectID, map[string]any{
		"id":   termID,
		"text": payload,
	}, key, func(_ json.RawMessage, err error) {
		st.mu.Lock()
		sess, ok := st.sessions[termID]
		if !ok {
			st.mu.Unlock()
			return
		}
		sess.inputBusy = false
		if err != nil {
			code := miosvc.Code(err)
			if code == "FORBIDDEN" || code == "NOT_FOUND" || code == "UNAUTHENTICATED" {
				sess.inputQueue = nil
				sess.streamState = "revoked"
				st.opError = formatLiveError(err)
				st.mu.Unlock()
				st.touch()
				return
			}
			st.opError = formatLiveError(err)
			st.mu.Unlock()
			st.touch()
			return
		}
		hasMore := len(sess.inputQueue) > 0 && sess.info.Status == "running" && st.selectedProjID == projectID
		st.mu.Unlock()
		if hasMore {
			st.pumpInputQueue(projectID, termID)
		}
	})
}

func viewportTermSize(width, height float32) (int, int) {
	if width <= 0 || height <= 0 {
		return liveTermDefaultCols, liveTermDefaultRows
	}
	// Reserve the left padding and a matching gutter for the scrollbar.
	cols := int(math.Floor(float64(width-28) / float64(kitFont(12)*0.6)))
	rows := int(math.Floor(float64(height-32) / p09LineHeight))
	return clampTermSize(max(1, cols), max(1, rows))
}

func (st *liveTerminalState) scheduleResizeColsRows(cols, rows int) {
	if st == nil || st.lc == nil {
		return
	}
	cols, rows = clampTermSize(cols, rows)

	st.mu.Lock()
	if st.closed {
		st.mu.Unlock()
		return
	}
	st.lastViewportCols = cols
	st.lastViewportRows = rows
	if st.resizeTimer != nil {
		st.resizeTimer.Stop()
		st.resizeTimer = nil
	}
	sess := st.activeSessionLocked()
	projID := st.selectedProjID
	if sess == nil || projID == "" || sess.info.Status != "running" || (sess.info.Cols == cols && sess.info.Rows == rows) {
		st.mu.Unlock()
		return
	}
	termID := sess.info.ID
	var timer *time.Timer
	timer = time.AfterFunc(liveTermResizeDelay, func() {
		st.lc.dispatchUI(func() {
			st.mu.Lock()
			// The pointer may have returned to the original width, or the
			// active terminal may have changed while the timer was queued.
			current := st.resizeTimer == timer && st.activeID == termID && st.selectedProjID == projID
			st.mu.Unlock()
			if current {
				st.sendResize(projID, termID, cols, rows)
			}
		})
	})
	st.resizeTimer = timer
	st.mu.Unlock()
}

func (st *liveTerminalState) sendResize(projectID, termID string, cols, rows int) {
	if st == nil || st.lc == nil || projectID == "" || termID == "" {
		return
	}
	cols, rows = clampTermSize(cols, rows)
	st.mu.Lock()
	if st.closed || st.selectedProjID != projectID {
		st.mu.Unlock()
		return
	}
	sess, ok := st.sessions[termID]
	if !ok || sess.info.Status != "running" || (sess.info.Cols == cols && sess.info.Rows == rows) {
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()

	key := st.lc.NewKey()
	st.lc.Call("workspace.terminal.resize", projectID, map[string]any{
		"id":   termID,
		"cols": cols,
		"rows": rows,
	}, key, func(raw json.RawMessage, err error) {
		if err != nil {
			if miosvc.Code(err) != "CONFLICT" {
				st.setOpError(formatLiveError(err))
			}
			return
		}
		var info liveTermInfo
		if json.Unmarshal(raw, &info) != nil {
			return
		}
		st.mu.Lock()
		if sess, ok := st.sessions[termID]; ok && st.selectedProjID == projectID {
			sess.info = info
		}
		st.mu.Unlock()
		st.touch()
	})
}

func (st *liveTerminalState) clearActiveBuffer() {
	st.mu.Lock()
	if sess := st.activeSessionLocked(); sess != nil {
		sess.lines = nil
		sess.curLine = nil
		sess.curCol = 0
	}
	st.mu.Unlock()
	st.touch()
}

func (st *liveTerminalState) setOpError(msg string) {
	st.mu.Lock()
	st.opError = msg
	st.mu.Unlock()
	st.touch()
}

func (st *liveTerminalState) activeSessionLocked() *liveTermSession {
	if st.activeID == "" {
		return nil
	}
	return st.sessions[st.activeID]
}

func clampTermSize(cols, rows int) (int, int) {
	if cols <= 0 {
		cols = liveTermDefaultCols
	}
	if rows <= 0 {
		rows = liveTermDefaultRows
	}
	if cols < 10 {
		cols = 10
	} else if cols > 400 {
		cols = 400
	}
	if rows < 2 {
		rows = 2
	} else if rows > 200 {
		rows = 200
	}
	return cols, rows
}

// ---------------------------------------------------------------------------
// Lightweight VT/ANSI stream buffer (keeps terminal output clean & bounded)

func (sess *liveTermSession) appendNoticeLine(text string, tone p09Tone) {
	if len(sess.curLine) > 0 {
		sess.commitLine()
	}
	sess.lines = p09TruncateLines(sess.lines, p09Line{{Text: text, Tone: tone}})
}

func (sess *liveTermSession) commitLine() {
	line := append(p09Line(nil), sess.curLine...)
	sess.lines = append(sess.lines, line)
	if len(sess.lines) > liveTermMaxLines {
		sess.lines = sess.lines[len(sess.lines)-liveTermMaxLines:]
	}
	sess.curLine = nil
	sess.curCol = 0
}

func (sess *liveTermSession) appendOutput(data string) {
	for _, r := range data {
		if sess.inOSC {
			if r == '\x07' {
				sess.inOSC = false
				sess.escBuf = ""
			} else if r == '\\' && strings.HasSuffix(sess.escBuf, "\x1b") {
				sess.inOSC = false
				sess.escBuf = ""
			} else {
				if len(sess.escBuf) < 256 {
					sess.escBuf += string(r)
				}
			}
			continue
		}
		if sess.inEsc {
			if sess.escBuf == "" && r == ']' {
				sess.inEsc = false
				sess.inOSC = true
				sess.escBuf = ""
				continue
			}
			if sess.escBuf == "" && r == '[' {
				sess.escBuf = "["
				continue
			}
			if strings.HasPrefix(sess.escBuf, "[") {
				if r >= 0x40 && r <= 0x7e {
					sess.handleCSI(sess.escBuf[1:], r)
					sess.inEsc = false
					sess.escBuf = ""
				} else if len(sess.escBuf) < 64 {
					sess.escBuf += string(r)
				} else {
					sess.inEsc = false
					sess.escBuf = ""
				}
				continue
			}
			// Single-char or unknown ESC sequence: drop it.
			sess.inEsc = false
			sess.escBuf = ""
			continue
		}
		switch r {
		case '\x1b':
			sess.inEsc = true
			sess.escBuf = ""
		case '\r':
			sess.curCol = 0
		case '\n':
			sess.commitLine()
		case '\b':
			if sess.curCol > 0 {
				sess.curCol--
			}
		case '\t':
			spaces := 4 - (sess.curCol % 4)
			for range spaces {
				sess.putRune(' ')
			}
		default:
			if r >= 0x20 && r != 0x7f {
				sess.putRune(r)
			}
		}
	}
}

func (sess *liveTermSession) handleCSI(params string, final rune) {
	switch final {
	case 'm':
		if params == "" || params == "0" {
			sess.curTone = p09TonePlain
			return
		}
		for part := range strings.SplitSeq(params, ";") {
			switch part {
			case "0", "39":
				sess.curTone = p09TonePlain
			case "1":
				sess.curTone = p09ToneHi
			case "2", "90":
				sess.curTone = p09ToneDim
			case "32", "92":
				sess.curTone = p09ToneOK
			case "34", "36", "94", "96":
				sess.curTone = p09ToneAcc
			}
		}
	case 'K':
		// Erase from cursor to end of line.
		sess.truncateCurLineAt(sess.curCol)
	case 'J':
		if params == "2" || params == "3" {
			sess.lines = nil
			sess.curLine = nil
			sess.curCol = 0
		}
	}
}

func (sess *liveTermSession) truncateCurLineAt(col int) {
	if col <= 0 {
		sess.curLine = nil
		return
	}
	var out p09Line
	pos := 0
	for _, sp := range sess.curLine {
		runes := []rune(sp.Text)
		if pos+len(runes) <= col {
			out = append(out, sp)
			pos += len(runes)
			continue
		}
		if pos < col {
			out = append(out, p09Span{Text: string(runes[:col-pos]), Tone: sp.Tone})
		}
		break
	}
	sess.curLine = out
}

func (sess *liveTermSession) putRune(r rune) {
	// Fast path: appending at the end of the line.
	total := 0
	for _, sp := range sess.curLine {
		total += utf8.RuneCountInString(sp.Text)
	}
	if sess.curCol == total {
		if n := len(sess.curLine); n > 0 && sess.curLine[n-1].Tone == sess.curTone {
			sess.curLine[n-1].Text += string(r)
		} else {
			sess.curLine = append(sess.curLine, p09Span{Text: string(r), Tone: sess.curTone})
		}
		sess.curCol++
		return
	}
	// Overwrite or pad up to curCol.
	var lineRunes []rune
	var lineTones []p09Tone
	for _, sp := range sess.curLine {
		for _, cr := range sp.Text {
			lineRunes = append(lineRunes, cr)
			lineTones = append(lineTones, sp.Tone)
		}
	}
	for len(lineRunes) <= sess.curCol {
		lineRunes = append(lineRunes, ' ')
		lineTones = append(lineTones, p09TonePlain)
	}
	lineRunes[sess.curCol] = r
	lineTones[sess.curCol] = sess.curTone
	sess.curCol++

	var rebuilt p09Line
	for i, cr := range lineRunes {
		t := lineTones[i]
		if n := len(rebuilt); n > 0 && rebuilt[n-1].Tone == t {
			rebuilt[n-1].Text += string(cr)
		} else {
			rebuilt = append(rebuilt, p09Span{Text: string(cr), Tone: t})
		}
	}
	sess.curLine = rebuilt
}

// ---------------------------------------------------------------------------
// TextClient & Key handling for live terminal

type liveTermTextClient struct{ st *liveTerminalState }

func (c liveTermTextClient) InsertText(text string, _ bool, _, _ int) {
	if c.st == nil || text == "" {
		return
	}
	c.st.mu.Lock()
	c.st.preedit = ""
	c.st.mu.Unlock()
	c.st.sendInput(text)
}

func (c liveTermTextClient) Compose(text string, _ int, _ bool, _, _ int) {
	if c.st == nil {
		return
	}
	c.st.mu.Lock()
	if c.st.preedit == text {
		c.st.mu.Unlock()
		return
	}
	c.st.preedit = text
	c.st.mu.Unlock()
	c.st.touch()
}

func (c liveTermTextClient) EndComposition() {
	if c.st == nil {
		return
	}
	c.st.mu.Lock()
	if c.st.preedit == "" {
		c.st.mu.Unlock()
		return
	}
	c.st.preedit = ""
	c.st.mu.Unlock()
	c.st.touch()
}

func (c liveTermTextClient) TextInputState() ui.TextInputState {
	c.st.mu.Lock()
	pre := c.st.preedit
	c.st.mu.Unlock()
	n := utf8.RuneCountInString(pre)
	return ui.TextInputState{
		Caret: ui.Rect{W: 7, H: 14},
		Text:  pre, Start: n, End: n,
	}
}

func (c liveTermTextClient) RefusesComposition() bool {
	c.st.mu.Lock()
	sess := c.st.activeSessionLocked()
	disabled := sess == nil || sess.info.Status != "running"
	c.st.mu.Unlock()
	return disabled
}

func liveTermScreenKey(st *liveTerminalState, k ui.KeyEvent) bool {
	if st == nil {
		return false
	}
	if k.Mods == ui.Ctrl {
		switch k.Key {
		case ui.KeyC:
			st.sendInput("\x03")
			return true
		case ui.KeyD:
			st.sendInput("\x04")
			return true
		case ui.KeyL:
			st.sendInput("\x0c")
			return true
		}
		return false
	}
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyEnter:
		st.sendInput("\r")
		return true
	case ui.KeyBackspace:
		st.sendInput("\x7f")
		return true
	case ui.KeyUp:
		st.sendInput("\x1b[A")
		return true
	case ui.KeyDown:
		st.sendInput("\x1b[B")
		return true
	case ui.KeyRight:
		st.sendInput("\x1b[C")
		return true
	case ui.KeyLeft:
		st.sendInput("\x1b[D")
		return true
	case ui.KeyEscape, ui.KeyTab:
		return false
	}
	return false
}

// ---------------------------------------------------------------------------
// UI Rendering (v12 style, matching page09.go controls)

func liveTerminalPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveTerminalStateFor(a, lc)
	p := palette(false)

	ui.Watch(lc.Watch, func(_, _ uint64) {
		st.syncActiveProjectFromClient()
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	)).Children(func() {
		liveTermBody(a, st, p, false)
	})

	ui.Show(st.expanded.Get, func() {
		ui.Overlay(func() {
			root := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Ground),
				s.Padding(kitInsetGap), s.Direction(s.Horizontal), s.Align(s.Stretch),
				s.Overflow(s.Clip),
			)).Modal().Role(ui.RoleDialog).Label("受限终端 · 实时会话").
				OverlayShortcut(0, ui.KeyEscape, func() { st.setExpanded(false) }).
				OnClick(func() {})
			root.Children(func() {
				ui.Column().Style(s.Of(
					kitCardStyle(false), s.Grow(1), s.Width(s.Fill), s.Height(s.Fill),
					s.Direction(s.Vertical),
				)).Children(func() {
					liveTermOverlayHeader(p)
					liveTermBody(a, st, p, true)
				})
			})
		})
	})
}

func liveTermOverlayHeader(p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
				s.Height(30), s.Padding(0, 8), s.Radius(9), s.NoShrink(true),
				s.Background(p.Active()), s.TextColor(p.Ink),
			)).Children(func() {
				icon("terminal", 12, p.Ink)
				ui.Text("终端").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				))
			})
			ui.Text("受限终端 · 实时会话").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.NoWrap(true), s.MaxLines(1),
			))
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		)).Children(func() {
			kitKbd(false, "Esc")
			ui.Text("返回对话").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			))
		})
	})
}

func liveTermBody(a *App, st *liveTerminalState, p Colors, full bool) {
	ui.Dynamic(func() {
		_ = st.rev.Get()
		liveTermBar(st, p, full)
	})
	liveTermNotice(st, p)
	blink := ui.Loop(1050*time.Millisecond, ui.Linear)
	liveTermScreen(st, p, blink, full)
	liveTermStatusBar(st, p, full)
}

func (st *liveTerminalState) projectPermittedLocked(projID string) (known bool, allowed bool, projName string) {
	if projID == "" {
		return false, false, ""
	}
	for _, p := range st.projects {
		if p.ID == projID {
			name := p.Name
			if name == "" {
				name = p.BotName
			}
			if name == "" {
				name = p.ID
			}
			if p.State != "" && p.State != "active" {
				return true, false, name
			}
			for _, perm := range p.Permissions {
				if perm == liveTermCap {
					return true, true, name
				}
			}
			return true, false, name
		}
	}
	return false, false, projID
}

func liveTermBar(st *liveTerminalState, p Colors, full bool) {
	st.mu.Lock()
	projID := st.selectedProjID
	projects := append([]liveTermProject(nil), st.projects...)
	order := append([]string(nil), st.order...)
	activeID := st.activeID
	sessions := make(map[string]*liveTermInfo, len(st.sessions))
	streamStates := make(map[string]string, len(st.sessions))
	for id, s := range st.sessions {
		infoCopy := s.info
		sessions[id] = &infoCopy
		streamStates[id] = s.streamState
	}
	roots := append([]liveTermRoot(nil), st.roots...)
	selectedRoot := st.selectedRootID
	known, permitted, projName := st.projectPermittedLocked(projID)
	canOpen := projID != "" && selectedRoot != "" && (!known || permitted)
	st.mu.Unlock()

	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(40), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(12), s.PaddingRight(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		if len(order) == 0 {
			label := "未选择项目"
			tone := kitToneNeutral
			if projID != "" {
				label = projName + " · 受限终端"
				if known && !permitted {
					tone = kitToneWarn
				}
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
				s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip),
			)).Children(func() {
				kitDot(false, tone)
				ui.Text(label).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.FontWeight(s.Medium),
					s.TextColor(p.Ink), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
					s.MinWidth(0), s.Shrink(1),
				))
				if len(projects) > 0 {
					liveTermProjectChip(st, p, projects, projID)
				}
			})
		} else {
			strip := ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center),
				s.Grow(1), s.MinWidth(0), s.Height(26), s.Overflow(s.ScrollX),
			)).Scrollbars(false)
			var activeEl ui.Element
			strip.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					s.Height(26), s.NoShrink(true),
				)).Role(ui.RoleTabList).Label("受限终端会话").Children(func() {
					for i, id := range order {
						info := sessions[id]
						if info == nil {
							continue
						}
						active := id == activeID
						chip := liveTermSessionChip(st, p, info, streamStates[id], i+1, roots, active, full)
						if active {
							activeEl = chip
						}
					}
				})
			})
			if activeEl.Valid() {
				activeEl.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
			}
		}

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
		)).Children(func() {
			tip := !full
			if canOpen {
				p09ToolButton(p, "打开终端", "plus", 14, tip, func() { st.openTerminal() })
			}
			if activeID != "" {
				p09ToolButton(p, "关闭终端", "square", 12, tip, func() { st.stopTerminal(activeID) })
				p09ToolButton(p, "清屏", "rotate-ccw", 13, tip, func() { st.clearActiveBuffer() })
			}
			if projID != "" {
				p09ToolButton(p, "刷新列表", "activity", 13, tip, func() { st.reloadProject(projID) })
			}
			if full {
				p09ToolButton(p, "退出全宽", "x", 14, tip, func() { st.setExpanded(false) })
			} else {
				p09ToolButton(p, "全宽打开", "expand", 14, tip, func() { st.setExpanded(true) })
			}
		})
	})
}

func liveTermProjectChip(st *liveTerminalState, p Colors, projects []liveTermProject, curProjID string) {
	label := "切换项目"
	for _, pr := range projects {
		if pr.ID == curProjID {
			if pr.Name != "" {
				label = pr.Name
			} else if pr.BotName != "" {
				label = pr.BotName
			}
			break
		}
	}
	el := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Height(22), s.Padding(0, 7), s.Radius(5), s.NoShrink(true),
		s.Background(p.Elevated), s.TextColor(p.Muted),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label("切换终端项目")
	el.OnClick(func() {
		// Cycle to next project with terminal permission (or next project).
		if len(projects) == 0 {
			return
		}
		idx := -1
		for i, pr := range projects {
			if pr.ID == curProjID {
				idx = i
				break
			}
		}
		next := projects[(idx+1)%len(projects)]
		st.selectProject(next.ID)
	})
	el.Children(func() {
		ui.Text(label).Style(s.NoWrap(true), s.MaxLines(1))
	})
}

func liveTermSessionChip(st *liveTerminalState, p Colors, info *liveTermInfo, streamState string, num int, roots []liveTermRoot, active, full bool) ui.Element {
	bg := s.Transparent
	fg := p.Muted
	hoverBg := p.Hover()
	if active {
		bg = p.Active()
		fg = p.Ink
		hoverBg = p.Active()
	}
	rootName := ""
	for _, r := range roots {
		if r.RootID == info.RootID {
			rootName = r.Name
			break
		}
	}
	label := fmt.Sprintf("终端 %d", num)
	if rootName != "" {
		label = rootName
	}
	tone := kitToneOK
	if info.Status == "exited" || streamState == "revoked" {
		tone = kitToneWarn
	} else if streamState == "disconnected" || streamState == "conflict" {
		tone = kitToneWarn
	} else if streamState == "connecting" {
		tone = kitToneNeutral
	}
	maxW := float32(p09TabChipMaxW)
	if full {
		maxW = p09TabChipMaxFullW
	}
	id := info.ID
	chip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.Height(26), s.Padding(0, 7), s.Radius(6), s.NoShrink(true), s.MaxWidth(maxW),
		s.Background(bg), s.TextColor(fg),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)).Role(ui.RoleTab).Label(label).Checked(active).Focusable().
		OnClick(func() { st.selectTerminal(id) })
	chip.Children(func() {
		kitDot(false, tone)
		ui.Text(label).Style(s.Of(
			s.MinWidth(0), s.Shrink(1), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
	})
	return chip
}

func liveTermNotice(st *liveTerminalState, p Colors) {
	ui.Dynamic(func() {
		_ = st.rev.Get()
		st.mu.Lock()
		revoked := st.revokedNotice
		opErr := st.opError
		listErr := st.listErr
		sess := st.activeSessionLocked()
		hasGap := sess != nil && sess.hasGap
		gapSeq := int64(0)
		if sess != nil {
			gapSeq = sess.gapSeq
		}
		st.mu.Unlock()

		msg := "受限终端 · 内容不写入主聊、偏好或日志"
		iconName := "shield"
		fg := p.Muted
		if revoked != "" {
			msg = revoked
			iconName = "shield"
		} else if opErr != "" {
			msg = opErr
			iconName = "shield"
		} else if listErr != "" {
			msg = listErr
			iconName = "shield"
		} else if hasGap {
			msg = fmt.Sprintf("回放中断：部分输出已丢弃（跳至 seq %d）", gapSeq)
			iconName = "shield"
		}

		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Height(32), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
			s.Padding(0, 12), s.Background(p09NoticeBG),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		)).Children(func() {
			icon(iconName, 13, fg)
			ui.Text(msg).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.TextColor(fg), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
				s.MinWidth(0), s.Shrink(1),
			))
		})
	})
}

func liveTermScreen(st *liveTerminalState, p Colors, blink *ui.Animated, full bool) {
	el := ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p09ScreenBG),
		s.PaddingTop(16), s.PaddingBottom(16), s.PaddingLeft(14),
		s.Font(p09FontMono), s.FontSize(kitFont(12)), s.TextColor(p09PlainColor),
	)).Label("受限终端输出").TextClient(liveTermTextClient{st: st}).OnKey(func(k ui.KeyEvent) bool {
		return liveTermScreenKey(st, k)
	})
	if full {
		el.AutoFocus()
	}
	winSize, viewport := ui.Current().Size(), el.Size()
	type termLayout struct {
		cols, rows               int
		projectID, termID        string
		appliedCols, appliedRows int
		running                  bool
	}
	ui.Watch(func() termLayout {
		if st.expanded.Get() != full || (!full && st.app.EffectivePaneWidth(winSize.Get().Width) == 0) {
			return termLayout{}
		}
		sz := viewport.Get()
		if sz.Width <= 0 || sz.Height <= 0 {
			return termLayout{} // wait for the native element's first layout
		}
		cols, rows := viewportTermSize(sz.Width, sz.Height)
		_ = st.rev.Get()
		st.mu.Lock()
		defer st.mu.Unlock()
		layout := termLayout{cols: cols, rows: rows, projectID: st.selectedProjID, termID: st.activeID}
		if sess := st.activeSessionLocked(); sess != nil {
			layout.appliedCols, layout.appliedRows = sess.info.Cols, sess.info.Rows
			layout.running = sess.info.Status == "running"
		}
		return layout
	}, func(cur, _ termLayout) {
		if cur.cols > 0 {
			st.scheduleResizeColsRows(cur.cols, cur.rows)
		}
	})
	el.Children(func() {
		ui.Dynamic(func() {
			_ = st.rev.Get()
			st.mu.Lock()
			projID := st.selectedProjID
			known, permitted, projName := st.projectPermittedLocked(projID)
			roots := append([]liveTermRoot(nil), st.roots...)
			rootsErr := st.rootsErr
			listErr := st.listErr
			sess := st.activeSessionLocked()
			var lines []p09Line
			var curLine p09Line
			var preedit string
			var running bool
			if sess != nil {
				lines = append([]p09Line(nil), sess.lines...)
				curLine = append(p09Line(nil), sess.curLine...)
				running = sess.info.Status == "running"
				if running {
					preedit = st.preedit
				}
			}
			st.mu.Unlock()

			if sess == nil {
				liveTermEmptyState(st, p, projID, projName, known, permitted, roots, rootsErr, listErr)
				return
			}
			for _, ln := range lines {
				p09LineRow(ln, false, blink)
			}
			if preedit != "" {
				curLine = append(curLine, p09Span{Text: preedit, Tone: p09ToneAcc})
			}
			if len(curLine) > 0 || running {
				p09LineRow(curLine, running, blink)
			}
		})
	})
}

func liveTermEmptyState(st *liveTerminalState, p Colors, projID, projName string, known, permitted bool, roots []liveTermRoot, rootsErr, listErr string) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 6), s.Gap(8), s.Direction(s.Vertical),
	)).Children(func() {
		if projID == "" {
			ui.Text("当前处于私人主聊，未绑定项目。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(p09PlainColor),
			)
			ui.Text("请在顶部切换项目，或在左侧打开项目会话后创建受限终端。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p09DimColor),
			)
			return
		}
		if known && !permitted {
			ui.Text(projName+" 未开启受限终端权限（workspace.terminal）。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(p09PlainColor),
			)
			return
		}
		if listErr != "" {
			ui.Text("终端状态不可用："+listErr).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(p09DimColor),
			)
			return
		}
		if len(roots) > 0 {
			ui.Text("选择授权目录并打开受限终端：").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p09DimColor),
			)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6),
			)).Children(func() {
				st.mu.Lock()
				selRoot := st.selectedRootID
				st.mu.Unlock()
				for _, rt := range roots {
					rt := rt
					active := rt.RootID == selRoot
					bg := p.Elevated
					if active {
						bg = p.Active()
					}
					ui.Button(rt.Name).Style(s.Of(
						s.Padding(4, 10), s.Radius(6), s.Background(bg), s.TextColor(p.Ink),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.Cursor(s.CursorPointer),
					)).OnClick(func() {
						st.mu.Lock()
						st.selectedRootID = rt.RootID
						st.mu.Unlock()
						st.touch()
					})
				}
			})
			ui.Button("打开受限终端").Style(s.Of(
				s.Padding(6, 12), s.Radius(6), s.Background(p.Ink), s.TextColor(p.OnAccent()),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer),
			)).OnClick(func() { st.openTerminal() })
			return
		}
		if rootsErr != "" {
			ui.Text("无法读取项目授权目录："+rootsErr).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p09DimColor),
			)
			return
		}
		ui.Text("该项目暂无活动受限终端。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p09DimColor),
		)
	})
}

func liveTermStatusBar(st *liveTerminalState, p Colors, full bool) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(32), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Dynamic(func() {
			_ = st.rev.Get()
			st.mu.Lock()
			sess := st.activeSessionLocked()
			projID := st.selectedProjID
			statusText := "ConPTY · 未连接"
			canReconnect := false
			canInterrupt := false
			if sess != nil {
				stateLabel := sess.info.Status
				switch sess.streamState {
				case "connecting":
					stateLabel = "连接中"
				case "disconnected":
					stateLabel = "已断开"
					canReconnect = sess.info.Status == "running"
				case "conflict":
					stateLabel = "流冲突"
					canReconnect = sess.info.Status == "running"
				case "revoked":
					stateLabel = "已撤权"
				case "exited":
					if sess.exitCode != nil {
						stateLabel = fmt.Sprintf("已退出(%d)", *sess.exitCode)
					} else {
						stateLabel = "已退出"
					}
				case "streaming":
					stateLabel = "运行中"
					canInterrupt = sess.info.Status == "running"
				}
				statusText = fmt.Sprintf("ConPTY · %s · %d×%d · seq %d", stateLabel, sess.info.Rows, sess.info.Cols, sess.lastSeq)
			} else if projID != "" {
				statusText = "ConPTY · 待打开"
			}
			st.mu.Unlock()

			ui.Text(statusText).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
			))

			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
			)).Children(func() {
				if canInterrupt {
					liveTermMiniAction(p, "Ctrl+C", func() { st.sendInput("\x03") })
				}
				if canReconnect {
					liveTermMiniAction(p, "重连回放", func() { st.reconnectActive() })
				}
			})
		})
	})
}

func liveTermMiniAction(p Colors, label string, onClick func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center),
		s.Height(22), s.Padding(0, 7), s.Radius(5), s.NoShrink(true),
		s.Background(s.Transparent), s.TextColor(p.Muted),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).Label(label).Role(ui.RoleButton).Focusable().OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.NoWrap(true),
		))
	})
}
