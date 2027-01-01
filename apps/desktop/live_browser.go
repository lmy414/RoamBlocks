package main

// #225 · 实时浏览器面板与视口接入。
//
// 通过 registerLivePanel(PaneBrowser, ...) 接入本机 services/mio 的
// workspace.browser.*（list / open / navigate / input / resize / close）与
// workspace.browser.frames 实时帧流：
//   - 仅在授权项目（lc.ProjectID() != ""）下启用真实标签与操作；私人会话禁用；
//   - 高频 JPEG 帧在流协程解码，只保留最新可用帧并通过原生 ui.Image 绘制；
//   - 鼠标（移动/按下/抬起/滚轮）与键盘（按下/抬起/IME 组合与上屏）按含边缩放
//     精确映射回远端视口坐标，并串行派发避免服务端 tab.busy 冲突；
//   - 断线后自动指数退避重新订阅，收到 closed 或 NOT_FOUND 后清理并刷新标签；
//   - 复用 v12 风格工具栏、地址栏、视口与状态栏，并支持全宽模态浮层。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	liveBrowserLocalKey      = "live.browser"
	liveBrowserDefaultWidth  = 1280
	liveBrowserDefaultHeight = 720
	liveBrowserMobileWidth   = 390
	liveBrowserMobileHeight  = 844
	liveBrowserDirectoryHint = "请在设置 → Bot 与项目选择可用目录。"
)

func init() {
	registerLivePanel(PaneBrowser, liveBrowserPanelDraw)
}

type liveBrowserTab struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Seq    int64  `json:"seq"`
}

type liveBrowserFrameEvent struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Seq    int64  `json:"seq"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Format string `json:"format"`
	Data   string `json:"data"`
}

type liveBrowserInputEvent struct {
	Type       string `json:"type"`
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	Modifiers  int    `json:"modifiers,omitempty"`
	Button     string `json:"button,omitempty"`
	Buttons    *int   `json:"buttons,omitempty"`
	ClickCount int    `json:"clickCount,omitempty"`
	DeltaX     int    `json:"deltaX,omitempty"`
	DeltaY     int    `json:"deltaY,omitempty"`
	Key        string `json:"key,omitempty"`
	Code       string `json:"code,omitempty"`
	KeyCode    int    `json:"keyCode,omitempty"`
	Text       string `json:"text,omitempty"`
	Start      int    `json:"start,omitempty"`
	End        int    `json:"end,omitempty"`
}

// MarshalJSON preserves required zero/empty fields without adding fields from
// other variants of the workspace input union.
func (ev liveBrowserInputEvent) MarshalJSON() ([]byte, error) {
	type fields liveBrowserInputEvent
	switch ev.Type {
	case "move", "down", "up":
		return json.Marshal(struct {
			fields
			X int `json:"x"`
			Y int `json:"y"`
		}{fields(ev), ev.X, ev.Y})
	case "wheel":
		return json.Marshal(struct {
			fields
			X      int `json:"x"`
			Y      int `json:"y"`
			DeltaX int `json:"deltaX"`
			DeltaY int `json:"deltaY"`
		}{fields(ev), ev.X, ev.Y, ev.DeltaX, ev.DeltaY})
	case "composition":
		return json.Marshal(struct {
			fields
			Text  string `json:"text"`
			Start int    `json:"start"`
			End   int    `json:"end"`
		}{fields(ev), ev.Text, ev.Start, ev.End})
	case "commit":
		return json.Marshal(struct {
			fields
			Text string `json:"text"`
		}{fields(ev), ev.Text})
	case "keyDown", "keyUp":
		return json.Marshal(struct {
			fields
			KeyCode int `json:"keyCode"`
		}{fields(ev), ev.KeyCode})
	default:
		return json.Marshal(fields(ev))
	}
}

type liveBrowserPendingFrame struct {
	gen    uint64
	tabID  string
	seq    int64
	url    string
	width  int
	height int
	bmp    *ui.Bitmap
}

type liveBrowserOriginRequest struct {
	projectID, tabID, address, url string
	mount                          uint64
}

type liveBrowserState struct {
	app *App

	mu             sync.Mutex
	mounted        bool
	mountGen       uint64
	listGen        uint64
	unsubEvents    func()
	lastProjectID  string
	tabs           []liveBrowserTab
	activeTabID    string
	loading        bool
	errText        string
	streamStatus   string
	streamTabID    string
	streamCancel   context.CancelFunc
	streamGen      uint64
	latestSeq      int64
	frameWidth     int
	frameHeight    int
	pendingFrame   *liveBrowserPendingFrame
	frameScheduled bool

	inputMu      sync.Mutex
	inputQueue   []liveBrowserInputEvent
	inputRunning bool
	inputTabID   string
	inputProjID  string
	pressedBtns  int
	composing    bool

	rev           *ui.Signal[uint64]
	urlInput      *ui.Signal[string]
	frameSig      *ui.Signal[ui.ImageSource]
	fullOpen      *ui.Signal[bool]
	originRequest *ui.Signal[*liveBrowserOriginRequest]
}

func liveBrowserStateFor(a *App) *liveBrowserState {
	if a == nil {
		return newLiveBrowserState(nil)
	}
	st, _ := a.Local(liveBrowserLocalKey, func() any {
		return newLiveBrowserState(a)
	}).(*liveBrowserState)
	if st == nil {
		return newLiveBrowserState(a)
	}
	return st
}

func newLiveBrowserState(a *App) *liveBrowserState {
	st := &liveBrowserState{
		app:           a,
		streamStatus:  "未连接",
		rev:           ui.NewSignal(uint64(0)),
		urlInput:      ui.NewSignal(""),
		frameSig:      ui.NewSignal[ui.ImageSource](nil),
		fullOpen:      ui.NewSignal(false),
		originRequest: ui.NewSignal[*liveBrowserOriginRequest](nil),
	}
	return st
}

func (st *liveBrowserState) bumpUI() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveBrowserState) dispatchUI(lc *liveClient, fn func()) {
	if lc != nil {
		lc.dispatchUI(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

func (st *liveBrowserState) activeTabLocked() (liveBrowserTab, bool) {
	for _, tab := range st.tabs {
		if tab.ID == st.activeTabID {
			return tab, true
		}
	}
	return liveBrowserTab{}, false
}

func (st *liveBrowserState) activeTab() (liveBrowserTab, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.activeTabLocked()
}

func (st *liveBrowserState) viewportDims() (int, int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.frameWidth > 0 && st.frameHeight > 0 {
		return st.frameWidth, st.frameHeight
	}
	if tab, ok := st.activeTabLocked(); ok && tab.Width > 0 && tab.Height > 0 {
		return tab.Width, tab.Height
	}
	return 0, 0
}

func (st *liveBrowserState) ensureMounted(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	st.mu.Lock()
	alreadyMounted := st.mounted
	prevProj := st.lastProjectID
	if !alreadyMounted {
		st.mounted = true
		st.mountGen++
		st.unsubEvents = lc.SubscribeEvents(func(raw json.RawMessage) {
			st.handleServiceEvent(lc, raw)
		})
	}
	if prevProj != projID {
		st.lastProjectID = projID
		st.tabs = nil
		st.activeTabID = ""
		st.errText = ""
		st.latestSeq = 0
		st.frameWidth = 0
		st.frameHeight = 0
		st.pendingFrame = nil
		st.stopStreamLocked()
		st.clearInputQueue(projID, "")
		st.frameSig.Set(nil)
		st.loading = false
		st.streamStatus = "未连接"
		st.urlInput.Set("")
		st.fullOpen.Set(false)
		st.originRequest.Set(nil)
	}
	st.mu.Unlock()

	if projID != "" && (!alreadyMounted || prevProj != projID) {
		st.RefreshTabs(lc)
	}
}

func (st *liveBrowserState) unmount() {
	if st == nil {
		return
	}
	st.mu.Lock()
	unsub := st.unsubEvents
	st.unsubEvents = nil
	st.mounted = false
	st.stopStreamLocked()
	st.pendingFrame = nil
	st.clearInputQueue("", "")
	st.mu.Unlock()
	st.frameSig.Set(nil)
	st.fullOpen.Set(false)
	st.originRequest.Set(nil)
	if unsub != nil {
		unsub()
	}
}

func (st *liveBrowserState) handleServiceEvent(lc *liveClient, raw json.RawMessage) {
	var env struct {
		ProjectID *string         `json:"projectId"`
		Type      string          `json:"type"`
		Data      json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return
	}
	if env.Type != "workspace.changed" {
		return
	}
	projID := lc.ProjectID()
	if projID == "" {
		return
	}
	if env.ProjectID == nil || *env.ProjectID != projID {
		return
	}
	var data struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Action string `json:"action"`
	}
	if json.Unmarshal(env.Data, &data) != nil || data.Kind != "browser" {
		return
	}
	st.RefreshTabs(lc)
}

func (st *liveBrowserState) RefreshTabs(lc *liveClient) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	if projID == "" {
		st.mu.Lock()
		st.tabs = nil
		st.activeTabID = ""
		st.loading = false
		st.errText = ""
		st.streamStatus = "未连接"
		st.stopStreamLocked()
		st.mu.Unlock()
		st.frameSig.Set(nil)
		st.bumpUI()
		return
	}

	st.mu.Lock()
	if !st.mounted || st.lastProjectID != projID {
		st.mu.Unlock()
		return
	}
	st.listGen++
	gen := st.listGen
	mount := st.mountGen
	st.loading = true
	st.errText = ""
	st.mu.Unlock()
	st.bumpUI()

	lc.Call("workspace.browser.list", projID, map[string]any{}, "", func(raw json.RawMessage, err error) {
		if lc.ProjectID() != projID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount || st.listGen != gen {
			st.mu.Unlock()
			return
		}
		st.loading = false
		if err != nil {
			if liveBrowserAccessLost(err) {
				st.originRequest.Set(nil)
				st.tabs = nil
				st.applySelectedTabLocked(lc, projID, "")
			}
			st.errText = liveBrowserErrorText(err)
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		var tabs []liveBrowserTab
		if len(raw) > 0 && string(raw) != "null" {
			if uErr := json.Unmarshal(raw, &tabs); uErr != nil {
				st.errText = "解析浏览器标签失败"
				st.mu.Unlock()
				st.bumpUI()
				return
			}
		}
		st.tabs = tabs
		nextActive := ""
		for _, tab := range tabs {
			if tab.ID == st.activeTabID {
				nextActive = tab.ID
				break
			}
		}
		if nextActive == "" && len(tabs) > 0 {
			nextActive = tabs[0].ID
		}
		st.applySelectedTabLocked(lc, projID, nextActive)
		st.mu.Unlock()
		st.bumpUI()
	})
}

func (st *liveBrowserState) SelectTab(lc *liveClient, tabID string) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	if projID == "" {
		return
	}
	st.mu.Lock()
	if st.activeTabID == tabID && st.streamTabID == tabID && st.streamCancel != nil {
		st.mu.Unlock()
		return
	}
	st.applySelectedTabLocked(lc, projID, tabID)
	st.mu.Unlock()
	st.bumpUI()
}

func (st *liveBrowserState) applySelectedTabLocked(lc *liveClient, projID, tabID string) {
	changed := st.activeTabID != tabID
	if changed {
		st.originRequest.Set(nil)
	}
	st.activeTabID = tabID
	tab, ok := st.activeTabLocked()
	if !ok {
		st.stopStreamLocked()
		st.latestSeq = 0
		st.frameWidth = 0
		st.frameHeight = 0
		st.pendingFrame = nil
		st.streamStatus = "未连接"
		st.clearInputQueue(projID, "")
		st.frameSig.Set(nil)
		if changed {
			st.urlInput.Set("")
		}
		return
	}
	if changed || st.urlInput.Peek() == "" {
		st.urlInput.Set(tab.URL)
	}
	if changed || st.streamTabID != tab.ID || st.streamCancel == nil {
		st.latestSeq = 0
		st.frameWidth = tab.Width
		st.frameHeight = tab.Height
		st.pendingFrame = nil
		st.frameSig.Set(nil)
		st.clearInputQueue(projID, tab.ID)
		st.startStreamLocked(lc, projID, tab.ID)
	}
}

func (st *liveBrowserState) OpenTab(lc *liveClient, rawURL string, width, height int) {
	st.openTab(lc, rawURL, width, height, false)
}

func (st *liveBrowserState) openTab(lc *liveClient, rawURL string, width, height int, confirmed bool) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	if projID == "" {
		return
	}
	targetURL := normalizeBrowserURL(rawURL)
	if targetURL == "" {
		st.setErr("请输入项目已授权的 127.0.0.1 HTTP 地址和端口")
		return
	}
	if width <= 0 {
		width = liveBrowserDefaultWidth
	}
	if height <= 0 {
		height = liveBrowserDefaultHeight
	}

	st.mu.Lock()
	if !st.mounted || st.lastProjectID != projID || st.loading {
		st.mu.Unlock()
		return
	}
	mount := st.mountGen
	active, _ := st.activeTabLocked()
	st.originRequest.Set(nil)
	st.loading = true
	st.errText = ""
	st.mu.Unlock()
	st.bumpUI()
	params := map[string]any{"url": targetURL, "width": width, "height": height}
	if confirmed {
		params["confirmOrigin"] = true
	}
	lc.Call("workspace.browser.open", projID, params, lc.NewKey(), func(raw json.RawMessage, err error) {
		if lc.ProjectID() != projID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount {
			st.mu.Unlock()
			return
		}
		st.listGen++ // Any in-flight list predates the open result.
		st.loading = false
		if err != nil {
			st.errText = liveBrowserErrorText(err)
			if !confirmed {
				st.offerOriginLocked(lc, projID, active.ID, active.URL, rawURL, targetURL, err)
			}
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		var tab liveBrowserTab
		if json.Unmarshal(raw, &tab) != nil || tab.ID == "" {
			st.errText = "打开标签返回无效数据"
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		st.upsertTabLocked(tab)
		st.applySelectedTabLocked(lc, projID, tab.ID)
		st.mu.Unlock()
		st.bumpUI()
	})
}

func (st *liveBrowserState) Navigate(lc *liveClient, action, rawURL string) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	tab, ok := st.activeTab()
	if projID == "" || !ok {
		if action == "goto" {
			st.OpenTab(lc, rawURL, liveBrowserDefaultWidth, liveBrowserDefaultHeight)
		}
		return
	}
	targetURL := ""
	params := map[string]any{
		"id":     tab.ID,
		"action": action,
	}
	if action == "goto" {
		targetURL = normalizeBrowserURL(rawURL)
		if targetURL == "" {
			st.setErr("请输入有效地址（仅支持 127.0.0.1 HTTP）")
			return
		}
		params["url"] = targetURL
	}

	st.mu.Lock()
	if !st.mounted || st.lastProjectID != projID {
		st.mu.Unlock()
		return
	}
	mount := st.mountGen
	st.originRequest.Set(nil)
	st.loading = true
	st.errText = ""
	st.mu.Unlock()
	st.bumpUI()

	lc.Call("workspace.browser.navigate", projID, params, lc.NewKey(), func(raw json.RawMessage, err error) {
		if lc.ProjectID() != projID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount {
			st.mu.Unlock()
			return
		}
		st.listGen++
		st.loading = false
		if err != nil {
			if miosvc.Code(err) == "NOT_FOUND" {
				st.removeTabLocked(lc, projID, tab.ID)
			}
			st.errText = liveBrowserErrorText(err)
			if action == "goto" && miosvc.Code(err) == "FORBIDDEN" {
				st.offerOriginLocked(lc, projID, tab.ID, tab.URL, rawURL, targetURL, err)
			}
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		var updated liveBrowserTab
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			st.upsertTabLocked(updated)
			if st.activeTabID == updated.ID {
				st.urlInput.Set(updated.URL)
			}
		}
		st.mu.Unlock()
		st.bumpUI()
	})
}

// Read the loaded v1 machine contract, not a version guess. The parameter
// must explicitly allow the boolean true; older services reject unknown fields.
func liveBrowserSupportsOriginConfirmation(lc *liveClient) bool {
	lc.mu.Lock()
	raw := lc.contract
	lc.mu.Unlock()
	var contract struct {
		Methods map[string]struct {
			Params struct {
				Properties map[string]struct {
					Type string            `json:"type"`
					Enum []json.RawMessage `json:"enum"`
				} `json:"properties"`
			} `json:"params"`
		} `json:"methods"`
	}
	if json.Unmarshal(raw, &contract) != nil {
		return false
	}
	param := contract.Methods["workspace.browser.open"].Params.Properties["confirmOrigin"]
	_, desktop := contract.Methods["project.pickRoot"]
	return desktop && param.Type == "boolean" && len(param.Enum) == 1 && string(param.Enum[0]) == "true"
}

// Only an explicit address submission can lead to a prompt. A label selected
// from the server list or a reload/back/forward can never grant an origin.
func (st *liveBrowserState) offerOriginLocked(lc *liveClient, projectID, tabID, oldURL, address, targetURL string, err error) {
	code := miosvc.Code(err)
	if (code != "UNAVAILABLE" && code != "FORBIDDEN") || liveBrowserDirectoryInvalid(err) ||
		targetURL == "" || st.activeTabID != tabID || st.urlInput.Peek() != address || !liveBrowserSupportsOriginConfirmation(lc) {
		return
	}
	canConfirm := strings.HasPrefix(strings.TrimSpace(address), "http://127.0.0.1:") && targetURL != oldURL
	if !canConfirm && code != "UNAVAILABLE" {
		return
	}
	// Let the ordinary open run first: a configured origin can work without a
	// directory. Read the current project only before asking for a new grant.
	mount, gen := st.mountGen, st.listGen
	st.loading = true
	lc.Call("project.get", projectID, struct{}{}, "", func(raw json.RawMessage, err error) {
		if lc.ProjectID() != projectID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount || st.listGen != gen {
			st.mu.Unlock()
			return
		}
		st.loading = false
		var project liveProject
		if err == nil && json.Unmarshal(raw, &project) == nil && project.ID == projectID &&
			project.State == "active" && st.activeTabID == tabID && st.urlInput.Peek() == address {
			switch {
			case !slices.Contains(project.Permissions, "workspace.browser"):
				st.errText = "浏览器未获访问授权。"
			case len(project.Roots) == 0:
				st.errText = liveBrowserDirectoryHint
			case canConfirm:
				st.errText = ""
				st.originRequest.Set(&liveBrowserOriginRequest{projectID: projectID, tabID: tabID, address: address, url: targetURL, mount: mount})
			}
		}
		st.mu.Unlock()
		st.bumpUI()
	})
}

func (st *liveBrowserState) confirmOrigin(lc *liveClient, request *liveBrowserOriginRequest) {
	if request == nil || !liveBrowserSupportsOriginConfirmation(lc) {
		return
	}
	st.mu.Lock()
	valid := st.originRequest.Peek() == request && st.mounted && st.mountGen == request.mount &&
		st.lastProjectID == request.projectID && lc.ProjectID() == request.projectID &&
		st.activeTabID == request.tabID && st.urlInput.Peek() == request.address && !st.loading
	if valid {
		st.originRequest.Set(nil)
	}
	st.mu.Unlock()
	if valid {
		st.openTab(lc, request.url, liveBrowserDefaultWidth, liveBrowserDefaultHeight, true)
	}
}

func (st *liveBrowserState) Resize(lc *liveClient, width, height int) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	tab, ok := st.activeTab()
	if projID == "" || !ok {
		return
	}
	if width < 160 {
		width = 160
	} else if width > 1920 {
		width = 1920
	}
	if height < 100 {
		height = 100
	} else if height > 1080 {
		height = 1080
	}

	st.mu.Lock()
	if !st.mounted || st.lastProjectID != projID {
		st.mu.Unlock()
		return
	}
	mount := st.mountGen
	st.loading = true
	st.errText = ""
	st.mu.Unlock()

	lc.Call("workspace.browser.resize", projID, map[string]any{
		"id":     tab.ID,
		"width":  width,
		"height": height,
	}, lc.NewKey(), func(raw json.RawMessage, err error) {
		if lc.ProjectID() != projID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount {
			st.mu.Unlock()
			return
		}
		st.listGen++
		st.loading = false
		if err != nil {
			if miosvc.Code(err) == "NOT_FOUND" {
				st.removeTabLocked(lc, projID, tab.ID)
			}
			st.errText = liveBrowserErrorText(err)
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		var updated liveBrowserTab
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			st.upsertTabLocked(updated)
			if st.activeTabID == updated.ID && (st.frameWidth != updated.Width || st.frameHeight != updated.Height) {
				st.frameWidth, st.frameHeight = 0, 0
				st.latestSeq = max(st.latestSeq, updated.Seq)
				st.pendingFrame = nil
				st.frameSig.Set(nil)
			}
		}
		st.mu.Unlock()
		st.bumpUI()
	})
}

func (st *liveBrowserState) CloseTab(lc *liveClient, tabID string) {
	if st == nil || lc == nil || tabID == "" {
		return
	}
	projID := lc.ProjectID()
	if projID == "" {
		return
	}

	st.mu.Lock()
	if !st.mounted || st.lastProjectID != projID {
		st.mu.Unlock()
		return
	}
	mount := st.mountGen
	st.loading = true
	st.errText = ""
	st.mu.Unlock()
	st.bumpUI()

	lc.Call("workspace.browser.close", projID, map[string]any{
		"id": tabID,
	}, lc.NewKey(), func(_ json.RawMessage, err error) {
		if lc.ProjectID() != projID {
			return
		}
		st.mu.Lock()
		if !st.mounted || st.mountGen != mount {
			st.mu.Unlock()
			return
		}
		st.listGen++
		st.loading = false
		if err != nil && miosvc.Code(err) != "NOT_FOUND" {
			st.errText = liveBrowserErrorText(err)
			st.mu.Unlock()
			st.bumpUI()
			return
		}
		st.removeTabLocked(lc, projID, tabID)
		st.mu.Unlock()
		st.bumpUI()
	})
}

func (st *liveBrowserState) setErr(msg string) {
	st.mu.Lock()
	st.errText = msg
	st.mu.Unlock()
	st.bumpUI()
}

func (st *liveBrowserState) upsertTabLocked(tab liveBrowserTab) {
	for i := range st.tabs {
		if st.tabs[i].ID == tab.ID {
			st.tabs[i] = tab
			return
		}
	}
	st.tabs = append(st.tabs, tab)
}

func (st *liveBrowserState) removeTabLocked(lc *liveClient, projID, tabID string) {
	filtered := st.tabs[:0]
	for _, tab := range st.tabs {
		if tab.ID != tabID {
			filtered = append(filtered, tab)
		}
	}
	st.tabs = filtered
	if st.activeTabID == tabID {
		nextID := ""
		if len(st.tabs) > 0 {
			nextID = st.tabs[0].ID
		}
		st.applySelectedTabLocked(lc, projID, nextID)
	}
}

func (st *liveBrowserState) stopStreamLocked() {
	if st.streamCancel != nil {
		st.streamCancel()
		st.streamCancel = nil
	}
	st.streamTabID = ""
	st.streamGen++
}

func (st *liveBrowserState) startStreamLocked(lc *liveClient, projID, tabID string) {
	st.stopStreamLocked()
	if lc == nil || projID == "" || tabID == "" {
		return
	}
	st.streamGen++
	gen := st.streamGen
	st.streamTabID = tabID
	st.streamStatus = "连接中"
	baseCtx := lc.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)
	st.streamCancel = cancel
	go st.runFrameStream(ctx, lc, gen, projID, tabID)
}

func (st *liveBrowserState) runFrameStream(ctx context.Context, lc *liveClient, gen uint64, projID, tabID string) {
	backoff := 250 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return
		}
		err := lc.Stream(ctx, "workspace.browser.frames", projID, map[string]any{
			"id": tabID,
		}, func(raw json.RawMessage) error {
			backoff = 250 * time.Millisecond
			return st.handleFramePayload(lc, gen, projID, tabID, raw)
		})
		if ctx.Err() != nil {
			return
		}
		if liveBrowserAccessLost(err) {
			st.dispatchUI(lc, func() {
				st.mu.Lock()
				if st.streamGen != gen || lc.ProjectID() != projID {
					st.mu.Unlock()
					return
				}
				st.tabs = nil
				st.applySelectedTabLocked(lc, projID, "")
				st.errText = liveBrowserErrorText(err)
				st.mu.Unlock()
				st.bumpUI()
			})
			return
		}
		if errors.Is(err, errLiveBrowserClosed) || miosvc.Code(err) == "NOT_FOUND" {
			st.dispatchUI(lc, func() {
				st.mu.Lock()
				if st.streamGen != gen || st.activeTabID != tabID || lc.ProjectID() != projID {
					st.mu.Unlock()
					return
				}
				st.streamStatus = "已关闭"
				st.removeTabLocked(lc, projID, tabID)
				st.mu.Unlock()
				st.bumpUI()
			})
			return
		}
		st.dispatchUI(lc, func() {
			st.mu.Lock()
			if st.streamGen == gen {
				st.streamStatus = "重连中"
			}
			st.mu.Unlock()
			st.bumpUI()
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 3*time.Second {
			backoff *= 2
			if backoff > 3*time.Second {
				backoff = 3 * time.Second
			}
		}
	}
}

var errLiveBrowserClosed = errors.New("browser tab closed")

// rootsFor rejects an unavailable or replaced authorized directory before
// dispatching to the browser. Other FORBIDDEN responses are not directory errors.
func liveBrowserDirectoryInvalid(err error) bool {
	var apiErr *miosvc.Error
	return errors.As(err, &apiErr) && apiErr.Code == "FORBIDDEN" && apiErr.Message == "目录授权失效"
}

func liveBrowserErrorText(err error) string {
	if liveBrowserDirectoryInvalid(err) {
		return liveBrowserDirectoryHint
	}
	switch miosvc.Code(err) {
	case "FORBIDDEN":
		return "浏览器未获访问授权。"
	case "UNAVAILABLE", "UNAUTHENTICATED":
		return "浏览器暂不可用。"
	case "NOT_FOUND":
		return "找不到浏览器标签。"
	case "CONFLICT":
		return "浏览器正忙，请重试。"
	case "LIMIT":
		return "浏览器已达使用上限。"
	case "CANCELLED":
		return "已取消浏览器操作。"
	default:
		return "无法完成浏览器操作。"
	}
}

func liveBrowserAccessLost(err error) bool {
	switch miosvc.Code(err) {
	case "FORBIDDEN", "UNAUTHENTICATED":
		return true
	}
	return false
}

func (st *liveBrowserState) handleFramePayload(lc *liveClient, gen uint64, projID, tabID string, raw json.RawMessage) error {
	var ev liveBrowserFrameEvent
	if json.Unmarshal(raw, &ev) != nil || ev.ID != tabID {
		return nil
	}
	if ev.Type == "closed" {
		return errLiveBrowserClosed
	}
	if ev.Type != "frame" || ev.Format != "jpeg" || ev.Seq <= 0 || ev.Data == "" || ev.Width < 160 || ev.Width > 1920 || ev.Height < 100 || ev.Height > 1080 {
		return nil
	}
	jpegBytes, err := base64.StdEncoding.DecodeString(ev.Data)
	if err != nil {
		return nil
	}
	// A resize can race with a screencast frame. Ignore mismatched geometry.
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpegBytes))
	if err != nil || cfg.Width != ev.Width || cfg.Height != ev.Height {
		return nil
	}
	img, err := jpeg.Decode(bytes.NewReader(jpegBytes))
	if err != nil {
		return nil
	}
	bmp := ui.NewBitmap(img)

	st.mu.Lock()
	if st.streamGen != gen || st.activeTabID != tabID {
		st.mu.Unlock()
		return nil
	}
	if ev.Seq > 0 && ev.Seq <= st.latestSeq {
		st.mu.Unlock()
		return nil
	}
	if ev.Seq > 0 {
		st.latestSeq = ev.Seq
	}
	// 只保留最新一帧：覆盖尚未被 UI 线程消费的旧帧。
	st.pendingFrame = &liveBrowserPendingFrame{
		gen:    gen,
		tabID:  tabID,
		seq:    ev.Seq,
		url:    ev.URL,
		width:  ev.Width,
		height: ev.Height,
		bmp:    bmp,
	}
	if st.frameScheduled {
		st.mu.Unlock()
		return nil
	}
	st.frameScheduled = true
	st.mu.Unlock()

	st.dispatchUI(lc, func() {
		st.mu.Lock()
		st.frameScheduled = false
		pf := st.pendingFrame
		st.pendingFrame = nil
		if pf == nil || st.streamGen != pf.gen || st.activeTabID != pf.tabID || lc.ProjectID() != st.lastProjectID {
			st.mu.Unlock()
			return
		}
		needBump := st.streamStatus != "已连接"
		st.streamStatus = "已连接"
		if pf.width > 0 && pf.height > 0 {
			if st.frameWidth != pf.width || st.frameHeight != pf.height {
				needBump = true
			}
			st.frameWidth = pf.width
			st.frameHeight = pf.height
		}
		for i := range st.tabs {
			if st.tabs[i].ID == pf.tabID {
				if pf.url != "" && st.tabs[i].URL != pf.url {
					if st.urlInput.Peek() == st.tabs[i].URL {
						st.urlInput.Set(pf.url)
					}
					st.tabs[i].URL = pf.url
					needBump = true
				}
				if pf.width > 0 && pf.height > 0 {
					st.tabs[i].Width = pf.width
					st.tabs[i].Height = pf.height
				}
				st.tabs[i].Seq = pf.seq
				break
			}
		}
		st.mu.Unlock()
		st.frameSig.Set(pf.bmp)
		if needBump {
			st.bumpUI()
		}
	})
	return nil
}

// ---------------------------------------------------------------------------
// 串行输入派发（避免服务端 tab.busy CONFLICT）

func (st *liveBrowserState) clearInputQueue(projID, tabID string) {
	st.inputMu.Lock()
	st.inputProjID = projID
	st.inputTabID = tabID
	st.inputQueue = nil
	st.pressedBtns = 0
	st.composing = false

	st.inputMu.Unlock()
}

func (st *liveBrowserState) enqueueInput(lc *liveClient, ev liveBrowserInputEvent) {
	if st == nil || lc == nil {
		return
	}
	projID := lc.ProjectID()
	tab, ok := st.activeTab()
	if projID == "" || !ok {
		return
	}

	st.inputMu.Lock()
	if st.inputProjID != projID || st.inputTabID != tab.ID {
		st.inputMu.Unlock()
		return
	}
	n := len(st.inputQueue)
	if n > 0 {
		last := &st.inputQueue[n-1]
		if ev.Type == "move" && last.Type == "move" {
			*last = ev

			st.inputMu.Unlock()
			return
		}
		if ev.Type == "wheel" && last.Type == "wheel" && last.X == ev.X && last.Y == ev.Y && last.Modifiers == ev.Modifiers {
			last.DeltaX = clampInt(last.DeltaX+ev.DeltaX, -5000, 5000)
			last.DeltaY = clampInt(last.DeltaY+ev.DeltaY, -5000, 5000)

			st.inputMu.Unlock()
			return
		}
	}
	st.inputQueue = append(st.inputQueue, ev)
	startWorker := !st.inputRunning
	if startWorker {
		st.inputRunning = true
	}

	st.inputMu.Unlock()

	if startWorker {
		go st.runInputWorker(lc)
	}
}

func (st *liveBrowserState) runInputWorker(lc *liveClient) {
	for {
		st.inputMu.Lock()
		if len(st.inputQueue) == 0 || lc.ctx.Err() != nil {
			st.inputRunning = false
			st.inputQueue = nil
			st.inputMu.Unlock()
			return
		}
		ev := st.inputQueue[0]
		st.inputQueue = st.inputQueue[1:]
		projID := st.inputProjID
		tabID := st.inputTabID
		st.inputMu.Unlock()

		if projID == "" || tabID == "" || lc.ProjectID() != projID || lc.rpc == nil {
			continue
		}
		err := lc.rpc.Call(lc.ctx, "workspace.browser.input", projID, map[string]any{
			"id":    tabID,
			"input": ev,
		}, lc.NewKey(), nil)
		if err != nil && miosvc.Code(err) == "NOT_FOUND" {
			st.dispatchUI(lc, func() {
				st.mu.Lock()
				if st.mounted && st.lastProjectID == projID && lc.ProjectID() == projID {
					st.removeTabLocked(lc, projID, tabID)
				}
				st.mu.Unlock()
				st.bumpUI()
			})
		}
	}
}

// ---------------------------------------------------------------------------
// 坐标与键位映射

// liveBrowserMapPoint 将本地视口盒子坐标映射到远端浏览器像素坐标，精确对齐 Fit(ui.Contain) 居中缩放。
func liveBrowserMapPoint(localX, localY, boxW, boxH float32, frameW, frameH int, clamp bool) (int, int, bool) {
	if boxW <= 0 || boxH <= 0 || frameW <= 0 || frameH <= 0 {
		return 0, 0, false
	}
	scaleX := float64(boxW) / float64(frameW)
	scaleY := float64(boxH) / float64(frameH)
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	if scale <= 0 {
		return 0, 0, false
	}
	drawW := float64(frameW) * scale
	drawH := float64(frameH) * scale
	offX := (float64(boxW) - drawW) / 2
	offY := (float64(boxH) - drawH) / 2
	relX := float64(localX) - offX
	relY := float64(localY) - offY
	if !clamp && (relX < 0 || relY < 0 || relX >= drawW || relY >= drawH) {
		return 0, 0, false
	}
	rx := int(math.Floor(relX / scale))
	ry := int(math.Floor(relY / scale))
	rx = clampInt(rx, 0, frameW-1)
	ry = clampInt(ry, 0, frameH-1)
	return rx, ry, true
}

func liveBrowserModifiers(mods ui.Modifiers) int {
	out := 0
	if mods&ui.Alt != 0 {
		out |= 1
	}
	if mods&ui.Ctrl != 0 {
		out |= 2
	}
	if mods&ui.Super != 0 {
		out |= 4
	}
	if mods&ui.Shift != 0 {
		out |= 8
	}
	return out
}

func liveBrowserButtonName(btn int) string {
	switch btn {
	case 0:
		return "left"
	case 1:
		return "right"
	case 2:
		return "middle"
	default:
		return "none"
	}
}

func liveBrowserButtonMask(btn int) int {
	switch btn {
	case 0:
		return 1
	case 1:
		return 2
	case 2:
		return 4
	default:
		return 0
	}
}

func liveBrowserKeyPayload(k ui.KeyEvent, isDown bool) (key, code string, keyCode int, text string, ok bool) {
	shift := k.Mods&ui.Shift != 0
	switch {
	case k.Key >= ui.KeyA && k.Key <= ui.KeyZ:
		idx := int(k.Key - ui.KeyA)
		ch := byte('a' + idx)
		upper := byte('A' + idx)
		if shift {
			key = string(upper)
		} else {
			key = string(ch)
		}
		code = "Key" + string(upper)
		keyCode = int(upper)
		return key, code, keyCode, "", true
	case k.Key >= ui.Key0 && k.Key <= ui.Key9:
		idx := int(k.Key - ui.Key0)
		ch := byte('0' + idx)
		key = string(ch)
		code = "Digit" + string(ch)
		keyCode = int(ch)
		return key, code, keyCode, "", true
	}

	switch k.Key {
	case ui.KeyEnter:
		if isDown {
			text = "\r"
		}
		return "Enter", "Enter", 13, text, true
	case ui.KeyEscape:
		return "Escape", "Escape", 27, "", true
	case ui.KeyBackspace:
		return "Backspace", "Backspace", 8, "", true
	case ui.KeyTab:
		return "Tab", "Tab", 9, "", true
	case ui.KeySpace:
		return " ", "Space", 32, "", true
	case ui.KeyDelete:
		return "Delete", "Delete", 46, "", true
	case ui.KeyInsert:
		return "Insert", "Insert", 45, "", true
	case ui.KeyHome:
		return "Home", "Home", 36, "", true
	case ui.KeyEnd:
		return "End", "End", 35, "", true
	case ui.KeyPageUp:
		return "PageUp", "PageUp", 33, "", true
	case ui.KeyPageDown:
		return "PageDown", "PageDown", 34, "", true
	case ui.KeyLeft:
		return "ArrowLeft", "ArrowLeft", 37, "", true
	case ui.KeyUp:
		return "ArrowUp", "ArrowUp", 38, "", true
	case ui.KeyRight:
		return "ArrowRight", "ArrowRight", 39, "", true
	case ui.KeyDown:
		return "ArrowDown", "ArrowDown", 40, "", true
	case ui.KeyMinus:
		key, code, keyCode = "-", "Minus", 189
		if shift {
			key = "_"
		}
	case ui.KeyEqual:
		key, code, keyCode = "=", "Equal", 187
		if shift {
			key = "+"
		}
	case ui.KeyComma:
		key, code, keyCode = ",", "Comma", 188
		if shift {
			key = "<"
		}
	case ui.KeyPeriod:
		key, code, keyCode = ".", "Period", 190
		if shift {
			key = ">"
		}
	case ui.KeySlash:
		key, code, keyCode = "/", "Slash", 191
		if shift {
			key = "?"
		}
	case ui.KeySemicolon:
		key, code, keyCode = ";", "Semicolon", 186
		if shift {
			key = ":"
		}
	case ui.KeyQuote:
		key, code, keyCode = "'", "Quote", 222
		if shift {
			key = `"`
		}
	case ui.KeyBracketLeft:
		key, code, keyCode = "[", "BracketLeft", 219
		if shift {
			key = "{"
		}
	case ui.KeyBracketRight:
		key, code, keyCode = "]", "BracketRight", 221
		if shift {
			key = "}"
		}
	case ui.KeyBackslash:
		key, code, keyCode = `\`, "Backslash", 220
		if shift {
			key = "|"
		}
	case ui.KeyBackquote:
		key, code, keyCode = "`", "Backquote", 192
		if shift {
			key = "~"
		}
	}
	if key != "" {
		return key, code, keyCode, "", true
	}
	return "", "", 0, "", false
}

type liveBrowserTextClient struct {
	st *liveBrowserState
	lc *liveClient
}

func (tc *liveBrowserTextClient) InsertText(s string, _ bool, _, _ int) {
	if s == "" || s == "\r" || s == "\n" || tc.st == nil || tc.lc == nil {
		return
	}
	tc.st.inputMu.Lock()
	tc.st.composing = false
	tc.st.inputMu.Unlock()
	tc.st.enqueueInput(tc.lc, liveBrowserInputEvent{
		Type: "commit",
		Text: s,
	})
}

func (tc *liveBrowserTextClient) Compose(s string, caret int, _ bool, _, _ int) {
	if tc.st == nil || tc.lc == nil {
		return
	}
	// MyGo reports a rune index; Chromium uses UTF-16.
	runes := []rune(s)
	caret = len(utf16.Encode(runes[:clampInt(caret, 0, len(runes))]))
	tc.st.inputMu.Lock()
	tc.st.composing = s != ""
	tc.st.inputMu.Unlock()
	tc.st.enqueueInput(tc.lc, liveBrowserInputEvent{
		Type:  "composition",
		Text:  s,
		Start: caret,
		End:   caret,
	})
}

func (tc *liveBrowserTextClient) EndComposition() {
	if tc.st == nil || tc.lc == nil {
		return
	}
	tc.st.inputMu.Lock()
	was := tc.st.composing
	tc.st.composing = false
	tc.st.inputMu.Unlock()
	if was {
		tc.st.enqueueInput(tc.lc, liveBrowserInputEvent{
			Type:  "composition",
			Text:  "",
			Start: 0,
			End:   0,
		})
	}
}

func (tc *liveBrowserTextClient) TextInputState() ui.TextInputState {
	return ui.TextInputState{}
}

func (tc *liveBrowserTextClient) KeyReleased(k ui.KeyEvent) bool {
	if tc.st == nil || tc.lc == nil {
		return false
	}
	key, code, keyCode, _, ok := liveBrowserKeyPayload(k, false)
	if !ok {
		return false
	}
	tc.st.enqueueInput(tc.lc, liveBrowserInputEvent{
		Type:      "keyUp",
		Key:       key,
		Code:      code,
		KeyCode:   keyCode,
		Modifiers: liveBrowserModifiers(k.Mods),
	})
	return true
}

func normalizeBrowserURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "127.0.0.1:") {
		trimmed = "http://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil {
		return ""
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || port == 80 {
		return ""
	}
	u.Host = "127.0.0.1:" + strconv.Itoa(port)
	if u.Path == "" {
		u.Path = "/"
	}
	if len(u.String()) > 2048 {
		return ""
	}
	return u.String()
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---------------------------------------------------------------------------
// 原生界面绘制（v12 风格）

func liveBrowserPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveBrowserStateFor(a)
	st.ensureMounted(lc)
	ui.OnCleanup(func() { st.unmount() })

	ui.Dynamic(func() {
		_ = lc.Watch()
		_ = st.rev.Get()
		c := palette(a.Page() == 1)
		liveBrowserBody(a, lc, st, c, false)
	})

	ui.Show(func() bool {
		return st.fullOpen != nil && st.fullOpen.Get()
	}, func() {
		ui.Overlay(func() {
			liveBrowserOverlayModal(a, lc, st)
		})
	})
}

func liveBrowserBody(a *App, lc *liveClient, st *liveBrowserState, c Colors, full bool) {
	projID := lc.ProjectID()
	st.mu.Lock()
	tabs := append([]liveBrowserTab(nil), st.tabs...)
	activeID := st.activeTabID
	loading := st.loading
	errText := st.errText
	streamStatus := st.streamStatus
	st.mu.Unlock()

	if projID == "" {
		liveBrowserDisabledView(c)
		return
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(c.Card),
	).Children(func() {
		liveBrowserTabStrip(lc, st, c, tabs, activeID, loading)
		liveBrowserBar(lc, st, c, tabs, activeID, full)
		ui.Dynamic(func() {
			req := st.originRequest.Get()
			if req != nil && st.urlInput.Get() == req.address {
				liveBrowserOriginPrompt(lc, st, c, req)
			} else if errText != "" && !loading {
				var editProject func()
				if errText == liveBrowserDirectoryHint && lc.HasMethod("project.pickRoot") {
					editProject = func() {
						if lc.ProjectID() == projID {
							openLiveProjectEditor(a, projID)
						}
					}
				}
				liveBrowserErrorBanner(c, errText, editProject)
			}
		})
		liveBrowserViewport(lc, st, c, activeID, loading, errText == "")
		liveBrowserStatusBar(lc, st, c, streamStatus)
	})
}

func liveBrowserDisabledView(c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(8), s.Background(c.Card),
	).Children(func() {
		icon("globe", 22, c.Subtle)
		ui.Text("浏览器仅在授权项目下可用").Style(
			p05Type(kitSizeBody, s.Medium, c.Ink), s.NoWrap(true),
		)
		ui.Text("请先进入一个已授权项目会话，再查看或操作隔离 Chromium").Style(
			p05Type(kitSizeCaption, s.Regular, c.Subtle), s.TextAlign(s.Center),
		)
	})
}

func liveBrowserTabStrip(lc *liveClient, st *liveBrowserState, c Colors, tabs []liveBrowserTab, activeID string, loading bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(36), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
		s.PaddingLeft(p05BarPadH), s.PaddingRight(p05BarPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.ScrollView().Style(
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(30), s.Overflow(s.ScrollX),
		).Scrollbars(false).Children(func() {
			ui.Row().Style(s.Height(30), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Role(ui.RoleTabList).Label("浏览器标签列表").Children(func() {
				if len(tabs) == 0 {
					ui.Text("暂无浏览器标签").Style(p05Type(kitSizeCaption, s.Regular, c.Subtle), s.NoWrap(true))
					return
				}
				for i, tab := range tabs {
					tab := tab
					active := tab.ID == activeID
					bg := s.Transparent
					fg := c.Muted
					hoverBg := c.Hover()
					if active {
						bg = c.Active()
						fg = c.Ink
						hoverBg = c.Active()
					}
					label := fmt.Sprintf("标签 %d", i+1)
					if u, err := url.Parse(tab.URL); err == nil && u.Host != "" {
						if u.Path != "" && u.Path != "/" {
							label = u.Host + u.Path
						} else {
							label = u.Host
						}
					}
					ui.Row().Style(s.Of(
						s.Height(24), s.PaddingLeft(8), s.PaddingRight(6), s.Radius(6),
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.NoShrink(true),
						s.Background(bg), s.Cursor(s.CursorPointer), tabsHoverMotion,
						s.Hover(s.Background(hoverBg)),
					)).Role(ui.RoleTab).Focusable().Checked(active).Label(label).OnClick(func() {
						st.SelectTab(lc, tab.ID)
					}).Children(func() {
						ui.Text(label).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(11)), s.TextColor(fg),
							s.MaxWidth(120), s.MaxLines(1), s.Ellipsis("…"),
						)
						ui.Box().Style(
							s.Width(16), s.Height(16), s.Radius(4),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(c.Veil(0.12))),
						).Role(ui.RoleButton).Focusable().Label("关闭标签 " + label).OnClick(func() {
							st.CloseTab(lc, tab.ID)
						}).Children(func() {
							icon("x", 11, c.Subtle)
						})
					})
				}
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
			p05ToolbarButton("新建标签", "plus", 13, false, loading, true, func() {
				st.OpenTab(lc, st.urlInput.Peek(), liveBrowserDefaultWidth, liveBrowserDefaultHeight)
			})
			p05ToolbarButton("刷新标签列表", "rotate-ccw", 12, false, loading, true, func() {
				st.RefreshTabs(lc)
			})
		})
	})
}

func liveBrowserBar(lc *liveClient, st *liveBrowserState, c Colors, tabs []liveBrowserTab, activeID string, full bool) {
	hasTab := activeID != "" && len(tabs) > 0
	_, h := st.viewportDims()
	w, _ := st.viewportDims()
	isMobile := w > 0 && w <= 480 && h >= w
	tip := !full

	ui.Row().Style(
		s.Width(s.Fill), s.Height(p05BarHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.PaddingLeft(p05BarPadH), s.PaddingRight(p05BarPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		p05ToolbarButton("后退", "arrow-left", 14, false, !hasTab, tip, func() {
			st.Navigate(lc, "back", "")
		})
		p05ToolbarButton("前进", "arrow-right", 14, false, !hasTab, tip, func() {
			st.Navigate(lc, "forward", "")
		})
		p05ToolbarButton("刷新", "rotate-ccw", 13, false, !hasTab, tip, func() {
			st.Navigate(lc, "reload", "")
		})
		addr := ui.TextInput(st.urlInput).Placeholder("http://127.0.0.1:...")
		addr.OnSubmit(func() {
			st.Navigate(lc, "goto", st.urlInput.Peek())
		}).Style(
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(p05UrlHeight),
			s.PaddingLeft(8), s.PaddingRight(8), s.Radius(6),
			s.Background(c.Veil(0.04)), s.BorderWidth(1), s.BorderColor(c.Line),
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
			s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
			s.Focused(s.BorderColor(c.Ink.Alpha(0.45))),
		).Label("浏览器地址栏")
		p05ToolbarButton("桌面视口", "monitor", 14, hasTab && !isMobile, !hasTab, tip, func() {
			st.Resize(lc, liveBrowserDefaultWidth, liveBrowserDefaultHeight)
		})
		p05ToolbarButton("手机视口", "smartphone", 14, hasTab && isMobile, !hasTab, tip, func() {
			st.Resize(lc, liveBrowserMobileWidth, liveBrowserMobileHeight)
		})
		if !full {
			p05ToolbarButton("全宽打开", "expand", 14, false, !hasTab, tip, func() {
				if st.fullOpen != nil {
					st.fullOpen.Set(true)
				}
			})
		}
	})
}

func liveBrowserOriginPrompt(lc *liveClient, st *liveBrowserState, c Colors, request *liveBrowserOriginRequest) {
	origin, _ := url.Parse(request.url)
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 10), s.Gap(6), s.Background(c.Well)).Children(func() {
		ui.Text("允许访问 "+origin.Host+"？仅限本次新标签。").Style(p05Type(kitSizeCaption, s.Medium, c.Ink), s.Width(s.Fill))
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
			kitButton(c.IsLight(), kitBtnPrimary, "授权并打开", func() { st.confirmOrigin(lc, request) })
			kitButton(c.IsLight(), kitBtnGhost, "取消", func() { st.originRequest.Set(nil) })
		})
	})
}

func liveBrowserErrorBanner(c Colors, errText string, editProject func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(6, 10), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Background(kitToneColor(c.IsLight(), kitToneErr).Alpha(0.14)),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(errText).Style(
			p05Type(kitSizeCaption, s.Regular, kitToneText(c.IsLight(), kitToneErr)),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(2), s.Ellipsis("…"),
		)
		if editProject != nil {
			kitButton(c.IsLight(), kitBtnGhost, "编辑项目", editProject).Style(s.NoShrink(true))
		}
	})
}

func liveBrowserViewport(lc *liveClient, st *liveBrowserState, c Colors, activeID string, loading, showEmptyHint bool) {
	viewportBG := p05ViewportColor
	if c.IsLight() {
		viewportBG = c.Well
	}
	if activeID == "" {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(viewportBG),
			s.Align(s.Center), s.Justify(s.Center), s.Padding(20), s.Gap(8),
		).Children(func() {
			if loading {
				ui.Text("加载中…").Style(p05Type(kitSizeCaption, s.Regular, c.Muted))
			} else if showEmptyHint {
				ui.Text("打开一个回环地址开始实时浏览").Style(p05Type(kitSizeCaption, s.Regular, c.Subtle))
			}
		})
		return
	}

	var boxSize ui.Reader[ui.Size]
	tc := &liveBrowserTextClient{st: st, lc: lc}

	box := ui.Box().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Background(viewportBG), s.Overflow(s.Clip),
		s.Align(s.Stretch), s.Justify(s.Stretch),
	).Role(ui.RoleImage).Label("实时浏览器画面").TextClient(tc)

	boxSize = box.Size()

	mapPoint := func(x, y float32, clamp bool) (int, int, bool) {
		if st.frameSig.Peek() == nil {
			return 0, 0, false
		}
		sz := boxSize.Get()
		fw, fh := st.viewportDims()
		return liveBrowserMapPoint(x, y, sz.Width, sz.Height, fw, fh, clamp)
	}

	box.OnPointer(func(ev ui.PointerEvent) {
		mods := liveBrowserModifiers(ev.Mods)
		switch ev.Kind {
		case ui.PointerPress:
			box.Focus()
			rx, ry, ok := mapPoint(ev.X, ev.Y, false)
			if !ok {
				return
			}
			mask := liveBrowserButtonMask(ev.Button)
			st.inputMu.Lock()
			st.pressedBtns |= mask
			btns := st.pressedBtns
			st.inputMu.Unlock()
			clicks := ev.Clicks
			if clicks < 1 {
				clicks = 1
			} else if clicks > 3 {
				clicks = 3
			}
			st.enqueueInput(lc, liveBrowserInputEvent{
				Type:       "down",
				X:          rx,
				Y:          ry,
				Modifiers:  mods,
				Button:     liveBrowserButtonName(ev.Button),
				Buttons:    &btns,
				ClickCount: clicks,
			})
		case ui.PointerRelease, ui.PointerCancel:
			mask := liveBrowserButtonMask(ev.Button)
			st.inputMu.Lock()
			if st.pressedBtns&mask == 0 {
				st.inputMu.Unlock()
				return
			}
			st.pressedBtns &^= mask
			btns := st.pressedBtns
			st.inputMu.Unlock()
			rx, ry, ok := mapPoint(ev.X, ev.Y, true)
			if !ok {
				return
			}
			st.enqueueInput(lc, liveBrowserInputEvent{
				Type:       "up",
				X:          rx,
				Y:          ry,
				Modifiers:  mods,
				Button:     liveBrowserButtonName(ev.Button),
				Buttons:    &btns,
				ClickCount: 1,
			})
		case ui.PointerMove:
			st.inputMu.Lock()
			btns := st.pressedBtns
			st.inputMu.Unlock()
			rx, ry, ok := mapPoint(ev.X, ev.Y, btns != 0)
			if !ok {
				return
			}
			st.enqueueInput(lc, liveBrowserInputEvent{
				Type:      "move",
				X:         rx,
				Y:         ry,
				Modifiers: mods,
				Button:    "none",
				Buttons:   &btns,
			})
		}
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		rx, ry, ok := mapPoint(ev.X, ev.Y, false)
		if !ok {
			return false
		}
		st.enqueueInput(lc, liveBrowserInputEvent{
			Type:      "wheel",
			X:         rx,
			Y:         ry,
			Modifiers: liveBrowserModifiers(ev.Mods),
			DeltaX:    clampInt(int(math.Round(float64(ev.DX))), -5000, 5000),
			DeltaY:    clampInt(int(math.Round(float64(ev.DY))), -5000, 5000),
		})
		return true
	}).OnKey(func(k ui.KeyEvent) bool {
		key, code, keyCode, text, ok := liveBrowserKeyPayload(k, true)
		if !ok {
			return false
		}
		st.enqueueInput(lc, liveBrowserInputEvent{
			Type:      "keyDown",
			Key:       key,
			Code:      code,
			KeyCode:   keyCode,
			Modifiers: liveBrowserModifiers(k.Mods),
			Text:      text,
		})
		return true
	})

	box.Children(func() {
		ui.Image(st.frameSig).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func liveBrowserStatusBar(lc *liveClient, st *liveBrowserState, c Colors, streamStatus string) {
	fw, fh := st.viewportDims()
	status := "实时浏览器 · " + streamStatus
	if fw > 0 && fh > 0 {
		status += fmt.Sprintf(" · %d×%d", fw, fh)
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p05StatusHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.PaddingLeft(p05StatusPadH), s.PaddingRight(p05StatusPadH),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(status).Style(
			p05Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
		)
		tab, ok := st.activeTab()
		if ok {
			ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
				s.Cursor(s.CursorPointer), p05Wash, s.Hover(s.TextColor(c.Ink)),
			)).Role(ui.RoleButton).Focusable().Label("关闭当前标签").OnClick(func() {
				st.CloseTab(lc, tab.ID)
			}).Children(func() {
				icon("x", 12, c.Muted)
				ui.Text("关闭标签").Style(p05Type(kitSizeCaption, s.Regular, c.Muted), s.NoWrap(true))
			})
		}
	})
}

func liveBrowserOverlayModal(a *App, lc *liveClient, st *liveBrowserState) {
	c := palette(false)
	root := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
	)).Modal().Role(ui.RoleDialog).Label("实时浏览器 · 全宽视图").
		OverlayShortcut(0, ui.KeyEscape, func() { st.fullOpen.Set(false) })
	root.Children(func() {
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(s.RGBA(0, 0, 0, 0.55)),
		))
		ui.Column().Style(s.Of(
			s.Position(s.Absolute),
			s.Top(p05OverlayInset), s.Right(p05OverlayInset),
			s.Bottom(p05OverlayInset), s.Left(p05OverlayInset),
			s.Direction(s.Vertical), s.Background(c.Card), s.Radius(kitRadiusCard),
			s.BorderWidth(1), s.BorderColor(c.Strong), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.5)}),
		)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(p05OverlayHeaderH), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
				).Children(func() {
					icon("globe", 14, c.Muted)
					ui.Text("实时浏览器 · 全宽视图").Style(
						p05Type(kitSizeBody, s.Medium, c.Ink), s.NoWrap(true),
					)
				})
				kitIconButton(false, false, "退出全宽", func() { st.fullOpen.Set(false) }, func() {
					icon("x", 16, c.Muted)
				})
			})
			ui.Dynamic(func() {
				_ = lc.Watch()
				_ = st.rev.Get()
				liveBrowserBody(a, lc, st, c, true)
			})
		})
	})
}
