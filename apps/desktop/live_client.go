package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	liveClientLocalKey  = "live.client"
	liveDefaultSession  = "main"
	liveStateFileName   = "live-state.json"
	liveDraftDebounce   = 350 * time.Millisecond
	liveMessagePageSize = 50
	liveSessionPageSize = 25
)

// liveTransport is the narrow transport interface satisfied by *miosvc.Client.
type liveTransport interface {
	Contract(ctx context.Context) (json.RawMessage, error)
	Call(ctx context.Context, method, projectID string, params any, key string, out any) error
	Events(ctx context.Context, after int64, onEvent func(json.RawMessage) error) error
	Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error
	Close() error
}

type liveAttachmentStorageLimits struct {
	MaxFiles      int   `json:"maxFiles"`
	MaxFileBytes  int64 `json:"maxFileBytes"`
	MaxTotalBytes int64 `json:"maxTotalBytes"`
}

type liveAttachmentRuntimeLimits struct {
	MimeTypes       []string `json:"mimeTypes"`
	MaxItems        int      `json:"maxItems"`
	MaxBytesPerItem int64    `json:"maxBytesPerItem"`
	MaxBytesTotal   int64    `json:"maxBytesTotal"`
	MaxLinesPerItem int      `json:"maxLinesPerItem"`
	MaxNameLength   int      `json:"maxNameLength"`
}

type liveAttachmentCapabilities struct {
	Storage *liveAttachmentStorageLimits `json:"storage"`
	Runtime *liveAttachmentRuntimeLimits `json:"runtime"`
}

type liveAttachmentFile struct {
	ID        string  `json:"id"`
	ProjectID *string `json:"projectId"`
	Revision  int64   `json:"revision"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
	SessionID string  `json:"sessionId"`
	Name      string  `json:"name"`
	Mime      string  `json:"mime"`
	Size      int64   `json:"size"`
	SHA256    string  `json:"sha256"`
}

// liveServiceStatus mirrors service.status plus local connection state.
type liveServiceStatus struct {
	Connected      bool
	Connecting     bool
	ContractLoaded bool
	Available      bool
	Reason         string
	Workspace      bool
	Cursor         int64
	Attachments    *liveAttachmentCapabilities
	LastError      string
}

type liveSession struct {
	ID              string  `json:"id"`
	ProjectID       *string `json:"projectId"`
	Revision        int64   `json:"revision"`
	CreatedAt       int64   `json:"createdAt"`
	UpdatedAt       int64   `json:"updatedAt"`
	Title           string  `json:"title"`
	Role            string  `json:"role"`
	TaskID          *string `json:"taskId"`
	NativeSessionID *string `json:"nativeSessionId"`
	Archived        bool    `json:"archived"`
}

type liveMessage struct {
	ID            string   `json:"id"`
	ProjectID     *string  `json:"projectId"`
	Revision      int64    `json:"revision"`
	CreatedAt     int64    `json:"createdAt"`
	UpdatedAt     int64    `json:"updatedAt"`
	SessionID     string   `json:"sessionId"`
	Role          string   `json:"role"`
	Text          string   `json:"text"`
	Attachments   []string `json:"attachments"`
	JobID         *string  `json:"jobId"`
	TaskID        *string  `json:"taskId"`
	StepID        *string  `json:"stepId"`
	FailureCode   string   `json:"failureCode"`
	DraftRevision *int64   `json:"draftRevision"`
	State         string   `json:"state"`
	Reason        *string  `json:"reason"`
	Hidden        bool     `json:"hidden"`
}

type liveDraft struct {
	ID          string   `json:"id"`
	ProjectID   *string  `json:"projectId"`
	Revision    int64    `json:"revision"`
	SessionID   string   `json:"sessionId"`
	Text        string   `json:"text"`
	Attachments []string `json:"attachments"`
}

type livePendingSend struct {
	Key           string   `json:"key"`
	ProjectID     string   `json:"projectId"`
	SessionID     string   `json:"sessionId"`
	Text          string   `json:"text"`
	Attachments   []string `json:"attachments,omitempty"`
	DraftRevision int64    `json:"draftRevision"`
}

type livePersistedState struct {
	Version                 int                      `json:"version"`
	LastSeq                 int64                    `json:"lastSeq"`
	ProjectID               string                   `json:"projectId,omitempty"`
	SessionID               string                   `json:"sessionId,omitempty"`
	PendingSend             *livePendingSend         `json:"pendingSend,omitempty"`
	PendingDrafts           map[string]string        `json:"pendingDrafts,omitempty"`
	PendingDraftAttachments map[string][]string      `json:"pendingDraftAttachments,omitempty"`
	HiddenMessages          map[string][]liveMessage `json:"hiddenMessages,omitempty"`
}

type liveEventEnvelope struct {
	Seq       int64           `json:"seq"`
	ProjectID *string         `json:"projectId"`
	Type      string          `json:"type"`
	At        int64           `json:"at"`
	Data      json.RawMessage `json:"data"`
}

// liveClient owns the real-mode connection, contract, session/chat/draft state,
// and deduplicated event subscription for one App window.
type liveClient struct {
	app       *App
	rpc       liveTransport
	clientDir string

	ctx    context.Context
	cancel context.CancelFunc

	draftSaveMu       sync.Mutex
	stateSaveMu       sync.Mutex
	mu                sync.Mutex
	closed            bool
	eventsStarted     bool
	postMain          func(func())
	projectID         string
	projectGen        uint64
	sessionID         string
	activePanelTab    string
	lastSeq           int64
	contract          json.RawMessage
	contractHasMap    bool
	contractNewest    bool
	contractMethods   map[string]bool
	status            liveServiceStatus
	sessions          []liveSession
	sessNext          *int64
	sessLoadingMore   bool
	messages          []liveMessage
	msgNext           *int64
	msgNewest         bool
	msgBaseline       int64
	msgLoaded         bool
	msgPageError      string
	msgLoadingMore    bool
	hiddenByScope     map[string][]liveMessage
	lastHiddenID      string
	progressByJob     map[string]string
	progressRead      uint64
	progressApplied   map[string]uint64
	draftText         string
	draftAttachments  []string
	draftRevision     int64
	draftLoaded       bool
	draftEditGen      uint64
	draftDirty        bool
	draftSaving       bool
	draftTimer        *time.Timer
	draftConflict     string
	draftConflictText string
	draftConflictAtts []string
	draftConflictRev  int64
	pendingDrafts     map[string]string
	pendingDraftAtts  map[string][]string
	attachmentsByID   map[string]liveAttachmentFile
	attachmentLoading map[string]bool
	attachmentErrors  map[string]string
	attachmentNotice  string
	attachmentError   string
	uploadInFlight    bool
	sendInFlight      bool
	sendingScope      string
	sendError         string
	pendingSend       *livePendingSend
	subscribers       map[uint64]func(json.RawMessage)
	nextSubID         uint64
	loadGen           uint64

	// Protected by mu; version restart stops accepting new local mutations.
	desktopRestartFence  bool
	desktopCallsInFlight int

	rev         *ui.Signal[uint64]
	panelTabSig *ui.Signal[string]
	scopeSig    *ui.Signal[string]
}

func liveProjectValue(project *string) string {
	if project == nil {
		return ""
	}
	return *project
}

func liveScopeKey(projectID, sessionID string) string {
	return projectID + "|" + sessionID
}

// liveFor returns the attached liveClient for a, or nil in Demo mode.
func liveFor(a *App) *liveClient {
	if a == nil || a.locals == nil {
		return nil
	}
	lc, _ := a.locals[liveClientLocalKey].(*liveClient)
	return lc
}

// liveModeEnv checks launcher environment variables for live mode.
// Returns (cfg, enabled, err). If neither MIO_PORT nor MIO_TOKEN is set,
// enabled is false and err is nil (Demo mode). If either is set or invalid,
// enabled is true and any validation error is returned explicitly.
func liveModeEnv() (miosvc.EnvConfig, bool, error) {
	hasPort := strings.TrimSpace(os.Getenv("MIO_PORT")) != ""
	hasToken := os.Getenv("MIO_TOKEN") != ""
	if !hasPort && !hasToken {
		return miosvc.EnvConfig{}, false, nil
	}
	cfg, err := miosvc.ReadEnv()
	if err != nil {
		return miosvc.EnvConfig{}, true, err
	}
	if cfg.ClientDir == "" {
		if dir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(dir) != "" {
			cfg.ClientDir = filepath.Join(dir, "Mio", "live")
		}
	}
	return cfg, true, nil
}

// attachLiveClient attaches a real-mode liveClient to a.
func attachLiveClient(a *App, rpc liveTransport, clientDir string) *liveClient {
	if a == nil {
		return nil
	}
	if old := liveFor(a); old != nil {
		_ = old.Close()
	}
	ctx, cancel := context.WithCancel(context.Background())
	lc := &liveClient{
		app:               a,
		rpc:               rpc,
		clientDir:         strings.TrimSpace(clientDir),
		ctx:               ctx,
		cancel:            cancel,
		sessionID:         liveDefaultSession,
		activePanelTab:    PaneHistory,
		contractMethods:   map[string]bool{},
		hiddenByScope:     map[string][]liveMessage{},
		progressByJob:     map[string]string{},
		progressApplied:   map[string]uint64{},
		pendingDrafts:     map[string]string{},
		pendingDraftAtts:  map[string][]string{},
		attachmentsByID:   map[string]liveAttachmentFile{},
		attachmentLoading: map[string]bool{},
		attachmentErrors:  map[string]string{},
		subscribers:       map[uint64]func(json.RawMessage){},
		rev:               ui.NewSignal(uint64(0)),
		panelTabSig:       ui.NewSignal(PaneHistory),
	}
	lc.loadPersistedState()
	lc.scopeSig = ui.NewSignal(liveScopeKey(lc.projectID, lc.sessionID))
	a.locals[liveClientLocalKey] = lc
	return lc
}

// SetPostMain sets the UI main-thread dispatcher used for async callbacks.
func (lc *liveClient) SetPostMain(post func(func())) {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed && post != nil {
		lc.mu.Unlock()
		return
	}
	lc.postMain = post
	lc.mu.Unlock()
}

func (lc *liveClient) dispatchUI(fn func()) {
	if lc == nil || fn == nil {
		return
	}
	lc.mu.Lock()
	post := lc.postMain
	closed := lc.closed
	lc.mu.Unlock()
	if closed {
		return
	}
	if post != nil {
		post(func() {
			lc.mu.Lock()
			closed := lc.closed
			lc.mu.Unlock()
			if closed {
				return
			}
			fn()
		})
		return
	}
	fn()
}

func (lc *liveClient) bumpUI() {
	if lc == nil || lc.rev == nil {
		return
	}
	lc.mu.Lock()
	closed := lc.closed
	lc.mu.Unlock()
	if closed {
		return
	}
	lc.rev.Set(lc.rev.Peek() + 1)
}

func (lc *liveClient) Watch() uint64 {
	if lc == nil || lc.rev == nil {
		return 0
	}
	return lc.rev.Get()
}

func (lc *liveClient) ProjectID() string {
	if lc == nil {
		return ""
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.projectID
}

func (lc *liveClient) SessionID() string {
	if lc == nil {
		return ""
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.sessionID
}

func (lc *liveClient) ActivePanelTab() string {
	if lc == nil {
		return PaneHistory
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.activePanelTab == "" {
		return PaneHistory
	}
	return lc.activePanelTab
}

// WatchPanelTab subscribes the calling binding to right-panel tab changes
// without subscribing to unrelated lc.bumpUI refreshes.
func (lc *liveClient) WatchPanelTab() string {
	if lc == nil {
		return PaneHistory
	}
	if lc.panelTabSig != nil {
		if key := livePanelKey(lc.panelTabSig.Get()); key != "" {
			return key
		}
	}
	return lc.ActivePanelTab()
}

// WatchScope subscribes the calling binding to active project/session changes
// without subscribing to unrelated lc.bumpUI refreshes.
func (lc *liveClient) WatchScope() string {
	if lc == nil {
		return ""
	}
	if lc.scopeSig != nil {
		return lc.scopeSig.Get()
	}
	return liveScopeKey(lc.ProjectID(), lc.SessionID())
}

func (lc *liveClient) SetActivePanelTab(tab string) {
	if lc == nil {
		return
	}
	key := livePanelKey(tab)
	if key == "" {
		return
	}
	lc.mu.Lock()
	lc.activePanelTab = key
	lc.mu.Unlock()
	if lc.panelTabSig != nil {
		lc.panelTabSig.Set(key)
	}
	lc.bumpUI()
}

func (lc *liveClient) NewKey() string {
	return miosvc.NewKey()
}

// Call executes an RPC asynchronously and invokes done on the UI main thread.
func (lc *liveClient) Call(method, projectID string, params any, key string, done func(json.RawMessage, error)) {
	if lc == nil || lc.rpc == nil {
		if done != nil {
			done(nil, errors.New("live client is not initialized"))
		}
		return
	}
	// Every service mutation carries an idempotency key. Count it from
	// enqueue until the UI callback has consumed the result.
	tracked := key != ""
	if tracked {
		lc.mu.Lock()
		if lc.desktopRestartFence {
			lc.mu.Unlock()
			if done != nil {
				lc.dispatchUI(func() { done(nil, errors.New("正在检查是否可以安全重启")) })
			}
			return
		}
		lc.desktopCallsInFlight++
		lc.mu.Unlock()
	}
	go func() {
		var raw json.RawMessage
		err := lc.rpc.Call(lc.ctx, method, projectID, params, key, &raw)
		if done != nil || tracked {
			lc.dispatchUI(func() {
				if tracked {
					defer func() {
						lc.mu.Lock()
						lc.desktopCallsInFlight--
						lc.mu.Unlock()
					}()
				}
				if done != nil {
					done(raw, err)
				}
			})
		}
	}()
}

// Stream subscribes to a /v1/stream resource. Callers manage their own goroutine.
func (lc *liveClient) Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error {
	if lc == nil || lc.rpc == nil {
		return errors.New("live client is not initialized")
	}
	return lc.rpc.Stream(ctx, method, projectID, params, onEvent)
}

// SubscribeEvents registers a listener for deduplicated /v1/events payloads
// delivered on the UI main thread. The returned cancellation is idempotent.
// Subscriptions end when the client closes; a closed client refuses new ones.
func (lc *liveClient) SubscribeEvents(fn func(json.RawMessage)) func() {
	if lc == nil || fn == nil {
		return func() {}
	}
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return func() {}
	}
	lc.nextSubID++
	id := lc.nextSubID
	lc.subscribers[id] = fn
	lc.mu.Unlock()
	return func() {
		lc.mu.Lock()
		delete(lc.subscribers, id)
		lc.mu.Unlock()
	}
}

func (lc *liveClient) Close() error {
	if lc == nil {
		return nil
	}
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return nil
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
		lc.draftTimer = nil
	}
	dirty := lc.draftDirty
	sendInFlight := lc.sendInFlight
	projID := lc.projectID
	sessID := lc.sessionID
	text := lc.draftText
	atts := slices.Clone(lc.draftAttachments)
	rev := lc.draftRevision
	if dirty {
		lc.pendingDrafts[liveScopeKey(projID, sessID)] = text
		if len(atts) > 0 {
			lc.pendingDraftAtts[liveScopeKey(projID, sessID)] = slices.Clone(atts)
		} else {
			delete(lc.pendingDraftAtts, liveScopeKey(projID, sessID))
		}
	}
	lc.mu.Unlock()

	if dirty && !sendInFlight && lc.rpc != nil {
		flushCtx, flushCancel := context.WithTimeout(lc.ctx, 800*time.Millisecond)
		var saved liveDraft
		if err := lc.saveDraftSync(flushCtx, projID, sessID, text, atts, rev, &saved); err == nil {
			lc.mu.Lock()
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text && slices.Equal(lc.draftAttachments, atts) {
				lc.draftDirty = false
				lc.draftRevision = max(lc.draftRevision, saved.Revision)
			}
			delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
			delete(lc.pendingDraftAtts, liveScopeKey(projID, sessID))
			lc.mu.Unlock()
		}
		flushCancel()
	}

	lc.mu.Lock()
	lc.closed = true
	// Window-wide listeners (including the project sidebar) can live for the
	// entire client lifetime. Release their references at the close boundary.
	clear(lc.subscribers)
	lc.postMain = nil
	cancel := lc.cancel
	rpc := lc.rpc
	lc.mu.Unlock()

	lc.savePersistedState()
	if cancel != nil {
		cancel()
	}
	if rpc != nil {
		return rpc.Close()
	}
	return nil
}

// Refresh reloads the contract, service.status, session.list, active session
// messages and draft, and ensures the event subscription loop is running.
func (lc *liveClient) Refresh() {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return
	}
	lc.status.Connecting = true
	lc.status.LastError = ""
	lc.loadGen++
	gen := lc.loadGen
	projID := lc.projectID
	sessID := lc.sessionID
	if sessID == "" {
		sessID = liveDefaultSession
		lc.sessionID = sessID
	}
	startEvents := !lc.eventsStarted
	lc.eventsStarted = true
	lc.mu.Unlock()
	lc.bumpUI()

	go lc.refreshAsync(gen, projID, sessID)
	if startEvents {
		go lc.runEventsLoop()
	}
}

// OpenSession switches the active project/session and loads its history & draft.
func (lc *liveClient) OpenSession(projectID, sessionID string) {
	if lc == nil {
		return
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = liveDefaultSession
	}
	projectID = strings.TrimSpace(projectID)

	lc.mu.Lock()
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
		lc.draftTimer = nil
	}
	prevProj := lc.projectID
	prevSess := lc.sessionID
	prevDirty := lc.draftDirty
	prevText := lc.draftText
	prevAtts := slices.Clone(lc.draftAttachments)
	prevRev := lc.draftRevision
	if prevDirty && prevSess != "" {
		lc.pendingDrafts[liveScopeKey(prevProj, prevSess)] = prevText
		if len(prevAtts) > 0 {
			lc.pendingDraftAtts[liveScopeKey(prevProj, prevSess)] = slices.Clone(prevAtts)
		} else {
			delete(lc.pendingDraftAtts, liveScopeKey(prevProj, prevSess))
		}
	}

	lc.projectID = projectID
	lc.sessionID = sessionID
	if prevProj != projectID {
		lc.projectGen++
		lc.sessions = nil
		lc.sessNext = nil
		lc.sessLoadingMore = false
		lc.activePanelTab = PaneHistory
	}
	lc.messages = nil
	lc.msgNext = nil
	lc.msgNewest = false
	lc.msgLoaded = false
	lc.msgBaseline = 0
	lc.msgPageError = ""
	lc.msgLoadingMore = false
	lc.lastHiddenID = ""
	lc.attachmentError = ""
	lc.attachmentNotice = ""
	lc.progressByJob = map[string]string{}
	lc.progressApplied = map[string]uint64{}
	scope := liveScopeKey(projectID, sessionID)
	if pending, ok := lc.pendingDrafts[scope]; ok {
		lc.draftText = pending
		lc.draftAttachments = slices.Clone(lc.pendingDraftAtts[scope])
		lc.draftDirty = true
	} else if pendingAtts, ok := lc.pendingDraftAtts[scope]; ok {
		lc.draftText = ""
		lc.draftAttachments = slices.Clone(pendingAtts)
		lc.draftDirty = true
	} else {
		lc.draftText = ""
		lc.draftAttachments = nil
		lc.draftDirty = false
	}
	lc.draftRevision = 0
	lc.draftLoaded = false
	lc.draftEditGen++
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictAtts = nil
	lc.draftConflictRev = 0
	lc.sendError = ""
	lc.loadGen++
	gen := lc.loadGen
	newest := lc.contractNewest
	lc.mu.Unlock()

	if prevDirty && prevSess != "" && lc.rpc != nil && (prevProj != projectID || prevSess != sessionID) {
		go lc.flushSpecificDraft(prevProj, prevSess, prevText, prevAtts, prevRev)
	}

	lc.savePersistedState()
	if prevProj != projectID && lc.panelTabSig != nil {
		lc.panelTabSig.Set(PaneHistory)
	}
	if loc, ok := lc.app.locals["live.chat.location"].(*ui.Signal[liveChatLocation]); ok {
		loc.Set(liveChatLocation{Seq: loc.Peek().Seq + 1})
	}

	if lc.scopeSig != nil {
		lc.scopeSig.Set(liveScopeKey(projectID, sessionID))
	}
	lc.bumpUI()

	if lc.rpc != nil {
		go lc.loadConversationAsync(gen, projectID, sessionID, newest, 0)
	}
}

func (lc *liveClient) flushSpecificDraft(projID, sessID, text string, atts []string, rev int64) {
	scope := liveScopeKey(projID, sessID)
	lc.draftSaveMu.Lock()
	lc.mu.Lock()
	pendingText, pending := lc.pendingDrafts[scope]
	if lc.closed || lc.sendingScope == scope || !pending || pendingText != text || !slices.Equal(lc.pendingDraftAtts[scope], atts) {
		lc.mu.Unlock()
		lc.draftSaveMu.Unlock()
		return
	}
	lc.mu.Unlock()

	var saved liveDraft
	err := lc.saveDraftSyncLocked(lc.ctx, projID, sessID, text, atts, rev, &saved)
	lc.draftSaveMu.Unlock()
	if err == nil {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			scope := liveScopeKey(projID, sessID)
			if cur, ok := lc.pendingDrafts[scope]; ok && cur == text && slices.Equal(lc.pendingDraftAtts[scope], atts) {
				delete(lc.pendingDrafts, scope)
				delete(lc.pendingDraftAtts, scope)
			}
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text && slices.Equal(lc.draftAttachments, atts) {
				lc.draftDirty = false
				lc.draftRevision = max(lc.draftRevision, saved.Revision)
			}
			lc.mu.Unlock()
			lc.savePersistedState()
		})
	}
}

func parseContractMethods(contractRaw json.RawMessage) (bool, map[string]bool) {
	var doc struct {
		Methods map[string]json.RawMessage `json:"methods"`
	}
	if len(contractRaw) == 0 || json.Unmarshal(contractRaw, &doc) != nil || doc.Methods == nil {
		return false, nil
	}
	out := make(map[string]bool, len(doc.Methods))
	for k := range doc.Methods {
		out[k] = true
	}
	return true, out
}

func (lc *liveClient) refreshAsync(gen uint64, projID, sessID string) {
	contractRaw, err := lc.rpc.Contract(lc.ctx)
	if err != nil {
		lc.setConnectError(err)
		return
	}
	hasMap, methodsMap := parseContractMethods(contractRaw)
	newest := liveHistoryAccepts(contractRaw, "newest")
	var stRes struct {
		Available   bool                        `json:"available"`
		Reason      string                      `json:"reason"`
		Workspace   bool                        `json:"workspace"`
		Cursor      int64                       `json:"cursor"`
		Attachments *liveAttachmentCapabilities `json:"attachments"`
	}
	if err := lc.rpc.Call(lc.ctx, "service.status", "", struct{}{}, "", &stRes); err != nil {
		lc.setConnectError(err)
		return
	}

	var sessRes struct {
		Items []liveSession `json:"items"`
		Next  *int64        `json:"next"`
	}
	sessErr := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": liveSessionPageSize}, "", &sessRes)

	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		lc.contract = contractRaw
		lc.contractHasMap = hasMap
		lc.contractNewest = newest
		if methodsMap != nil {
			lc.contractMethods = methodsMap
		} else {
			lc.contractMethods = map[string]bool{}
		}
		lc.status = liveServiceStatus{
			Connected:      true,
			Connecting:     false,
			ContractLoaded: true,
			Available:      stRes.Available,
			Reason:         stRes.Reason,
			Workspace:      stRes.Workspace,
			Cursor:         stRes.Cursor,
			Attachments:    stRes.Attachments,
		}
		if sessErr == nil && lc.loadGen == gen && lc.projectID == projID {
			lc.sessions = sessRes.Items
			lc.sessNext = sessRes.Next
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})

	lc.loadConversationAsync(gen, projID, sessID, newest, stRes.Cursor)
}

func (lc *liveClient) loadConversationAsync(gen uint64, projID, sessID string, newest bool, baseline int64) {
	var sessRes struct {
		Items []liveSession `json:"items"`
		Next  *int64        `json:"next"`
	}
	sessErr := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": liveSessionPageSize}, "", &sessRes)

	lc.mu.Lock()
	if lc.closed || lc.loadGen != gen {
		lc.mu.Unlock()
		return
	}
	if newest && !lc.msgLoaded {
		lc.msgBaseline = baseline
	}
	prior := make(map[string]int64, len(lc.messages))
	for _, m := range lc.messages {
		prior[m.ID] = m.Revision
	}
	lc.mu.Unlock()
	page, msgErr := lc.readMessagePage(projID, sessID, newest, nil, "")

	var draftRes json.RawMessage
	draftErr := lc.rpc.Call(lc.ctx, "draft.get", projID, map[string]any{
		"sessionId": sessID,
	}, "", &draftRes)

	var parsedDraft *liveDraft
	if draftErr == nil && len(draftRes) > 0 && string(draftRes) != "null" {
		var d liveDraft
		if err := json.Unmarshal(draftRes, &d); err == nil {
			parsedDraft = &d
		}
	}

	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.loadGen != gen || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		var attIDsToFetch []string
		if sessErr == nil {
			lc.sessions = sessRes.Items
			lc.sessNext = sessRes.Next
		}
		lc.msgLoadingMore = false
		if msgErr != nil {
			lc.msgPageError = "暂时无法读取消息"
		} else {
			lc.msgPageError = ""
			lc.mergeLatestMessagesLocked(page, newest, prior)
			for _, m := range lc.messages {
				if liveMessageKeepsProgress(m) {
					jobID := *m.JobID
					go lc.fetchJobProgress(projID, sessID, jobID)
				}
				attIDsToFetch = append(attIDsToFetch, m.Attachments...)
			}
		}
		if draftErr == nil && (parsedDraft != nil || string(draftRes) == "null") {
			lc.applyDraftReadLocked(parsedDraft)
		}
		if lc.draftDirty && !lc.sendInFlight && lc.draftConflict == "" {
			go lc.flushSpecificDraft(projID, sessID, lc.draftText, slices.Clone(lc.draftAttachments), lc.draftRevision)
		}
		attIDsToFetch = append(attIDsToFetch, lc.draftAttachments...)
		lc.mu.Unlock()
		for _, id := range attIDsToFetch {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
}

func liveMessageKeepsProgress(m liveMessage) bool {
	return m.Role == "owner" && m.JobID != nil && *m.JobID != "" &&
		(m.State == "running" || m.State == "uncertain" || m.State == "stopped")
}

func (lc *liveClient) fetchJobProgress(projID, sessID, jobID string) {
	if lc == nil || lc.rpc == nil || jobID == "" {
		return
	}
	lc.mu.Lock()
	if lc.projectID != projID || lc.sessionID != sessID || !slices.ContainsFunc(lc.messages, func(m liveMessage) bool {
		return liveMessageKeepsProgress(m) && *m.JobID == jobID
	}) {
		lc.mu.Unlock()
		return
	}
	gen := lc.loadGen
	lc.progressRead++
	read := lc.progressRead
	lc.mu.Unlock()
	var res struct {
		Text string `json:"text"`
	}
	if err := lc.rpc.Call(lc.ctx, "job.progress", projID, map[string]any{"id": jobID}, "", &res); err != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.loadGen != gen || lc.projectID != projID || lc.sessionID != sessID ||
			lc.progressApplied[jobID] >= read || !slices.ContainsFunc(lc.messages, func(m liveMessage) bool {
			return liveMessageKeepsProgress(m) && *m.JobID == jobID
		}) {
			lc.mu.Unlock()
			return
		}
		lc.progressApplied[jobID] = read
		lc.progressByJob[jobID] = res.Text
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

func (lc *liveClient) setConnectError(err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	msg := formatLiveError(err)
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		lc.status.Connected = false
		lc.status.Connecting = false
		lc.status.LastError = msg
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

func (lc *liveClient) runEventsLoop() {
	backoff := 250 * time.Millisecond
	for {
		if lc.ctx.Err() != nil {
			return
		}
		lc.syncMissedEvents()
		lc.mu.Lock()
		after := lc.lastSeq
		lc.mu.Unlock()

		err := lc.rpc.Events(lc.ctx, after, func(raw json.RawMessage) error {
			backoff = 250 * time.Millisecond
			lc.handleEventRaw(raw)
			return nil
		})
		if lc.ctx.Err() != nil {
			return
		}
		if err != nil {
			lc.setConnectError(err)
		}
		select {
		case <-lc.ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 2*time.Second {
			backoff *= 2
		}
	}
}

func (lc *liveClient) syncMissedEvents() {
	if lc.ctx.Err() != nil {
		return
	}
	var stRes struct {
		Available   bool                        `json:"available"`
		Reason      string                      `json:"reason"`
		Workspace   bool                        `json:"workspace"`
		Cursor      int64                       `json:"cursor"`
		Attachments *liveAttachmentCapabilities `json:"attachments"`
	}
	if err := lc.rpc.Call(lc.ctx, "service.status", "", struct{}{}, "", &stRes); err == nil {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			if !lc.closed {
				lc.status.Connected = true
				lc.status.Connecting = false
				lc.status.Available = stRes.Available
				lc.status.Reason = stRes.Reason
				lc.status.Workspace = stRes.Workspace
				lc.status.Cursor = stRes.Cursor
				if stRes.Attachments != nil {
					lc.status.Attachments = stRes.Attachments
				}
				lc.status.LastError = ""
				if lc.draftDirty && !lc.sendInFlight && !lc.draftSaving {
					projID := lc.projectID
					sessID := lc.sessionID
					text := lc.draftText
					atts := slices.Clone(lc.draftAttachments)
					rev := lc.draftRevision
					go lc.flushSpecificDraft(projID, sessID, text, atts, rev)
				}
			}
			lc.mu.Unlock()
			lc.bumpUI()
		})
	}
	// The UI queue can apply events later than these calls return. Advance
	// the local read cursor from the wire, and let WS finish the replay.
	lc.mu.Lock()
	after := lc.lastSeq
	lc.mu.Unlock()
	for range 4 {
		if lc.ctx.Err() != nil {
			return
		}
		var res struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := lc.rpc.Call(lc.ctx, "events.read", "", map[string]any{
			"after": after,
			"limit": 100,
		}, "", &res); err != nil {
			return
		}
		for _, item := range res.Items {
			var ev liveEventEnvelope
			if json.Unmarshal(item, &ev) == nil && ev.Seq > after {
				after = ev.Seq
				lc.handleEventRaw(item)
			}
		}
		if len(res.Items) < 100 {
			return
		}
	}

}

func (lc *liveClient) handleEventRaw(raw json.RawMessage) {
	var ev liveEventEnvelope
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		if ev.Seq > 0 && ev.Seq <= lc.lastSeq {
			lc.mu.Unlock()
			return
		}
		if ev.Seq > lc.lastSeq {
			lc.lastSeq = ev.Seq
		}
		projID := lc.projectID
		sessID := lc.sessionID
		subs := make([]uint64, 0, len(lc.subscribers))
		for id := range lc.subscribers {
			subs = append(subs, id)
		}
		lc.mu.Unlock()

		lc.applyEventLockedSide(ev, projID, sessID)
		lc.savePersistedState()
		for _, id := range subs {
			// An earlier UI callback may have unsubscribed or closed the client.
			lc.mu.Lock()
			fn := lc.subscribers[id]
			lc.mu.Unlock()
			if fn != nil {
				fn(raw)
			}
		}
		lc.bumpUI()
	})
}

func (lc *liveClient) applyEventLockedSide(ev liveEventEnvelope, activeProj, activeSess string) {
	evProj := ""
	if ev.ProjectID != nil {
		evProj = *ev.ProjectID
	}
	switch ev.Type {
	case "message.created", "message.changed":
		var ref struct {
			ID       string `json:"id"`
			Revision int64  `json:"revision"`
		}
		if json.Unmarshal(ev.Data, &ref) == nil && ref.ID != "" && evProj == activeProj {
			lc.mu.Lock()
			known := slices.ContainsFunc(lc.messages, func(m liveMessage) bool { return m.ID == ref.ID })
			// A new-tail page already covers old records. Do not insert
			// disjoint old rows as event replay catches up after startup.
			replay := ev.Seq > 0 && ev.Seq <= lc.msgBaseline
			lc.mu.Unlock()
			if known || !replay {
				go lc.fetchMessage(activeProj, activeSess, ref.ID)
			}
		}
	case "job.progress":
		var p struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &p) == nil && p.ID != "" && evProj == activeProj {
			go lc.fetchJobProgress(activeProj, activeSess, p.ID)
		}
	case "draft.created", "draft.changed":
		if evProj == activeProj {
			go lc.fetchDraft(activeProj, activeSess)
		}
	case "attachment.created", "attachment.changed":
		var ref struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &ref) == nil && ref.ID != "" && evProj == activeProj {
			lc.EnsureAttachmentMetadata(activeSess, ref.ID)
		}
	case "session.created", "session.changed":
		if evProj == activeProj {
			go lc.fetchSessionsForGen(lc.loadGen, activeProj)
		}
	}
}

func (lc *liveClient) fetchMessage(projID, sessID, msgID string) {
	var msg liveMessage
	if err := lc.rpc.Call(lc.ctx, "message.get", projID, map[string]any{
		"sessionId": sessID,
		"id":        msgID,
	}, "", &msg); err != nil {
		return
	}
	if msg.SessionID != sessID {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		if lc.msgNewest && lc.msgNext != nil && len(lc.messages) > 0 && msg.CreatedAt < lc.messages[0].CreatedAt &&
			!slices.ContainsFunc(lc.messages, func(m liveMessage) bool { return m.ID == msg.ID }) {
			lc.mu.Unlock()
			return
		}
		if !lc.upsertMessageLocked(msg) {
			lc.mu.Unlock()
			return
		}
		if liveMessageKeepsProgress(msg) {
			go lc.fetchJobProgress(projID, sessID, *msg.JobID)
		} else if msg.JobID != nil && (msg.Role == "assistant" || msg.State == "failed") {
			delete(lc.progressByJob, *msg.JobID)
			delete(lc.progressApplied, *msg.JobID)
		}
		atts := slices.Clone(msg.Attachments)
		lc.mu.Unlock()
		for _, id := range atts {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
}

func (lc *liveClient) fetchDraft(projID, sessID string) {
	lc.mu.Lock()
	gen := lc.loadGen
	lc.mu.Unlock()
	var raw json.RawMessage
	if err := lc.rpc.Call(lc.ctx, "draft.get", projID, map[string]any{
		"sessionId": sessID,
	}, "", &raw); err != nil {
		return
	}
	var d *liveDraft
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.loadGen != gen || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		lc.applyDraftReadLocked(d)
		atts := slices.Clone(lc.draftAttachments)
		lc.mu.Unlock()
		for _, id := range atts {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
}

func (lc *liveClient) applyDraftReadLocked(d *liveDraft) {
	if lc.sendInFlight || (d != nil && d.Revision < lc.draftRevision) {
		return
	}
	lc.draftLoaded = true
	if d == nil {
		return // Late null cannot clear an already loaded or consumed version.
	}
	if lc.draftDirty {
		return // A remote revision is not permission to overwrite its contents.
	}
	lc.draftRevision = d.Revision
	lc.draftText = d.Text
	lc.draftAttachments = slices.Clone(d.Attachments)
}

func (lc *liveClient) fetchSessions(projID string) {
	lc.fetchSessionsForGen(0, projID)
}

func (lc *liveClient) fetchSessionsForGen(gen uint64, projID string) {
	var sessRes struct {
		Items []liveSession `json:"items"`
		Next  *int64        `json:"next"`
	}
	if err := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": liveSessionPageSize}, "", &sessRes); err != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if !lc.closed && lc.projectID == projID && (gen == 0 || lc.loadGen == gen) {
			lc.sessions = sessRes.Items
			lc.sessNext = sessRes.Next
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

var errDraftConflict = errors.New("草稿已在其他窗口更新")

func (lc *liveClient) saveDraftSync(ctx context.Context, projID, sessID, text string, atts []string, rev int64, out *liveDraft) error {
	lc.draftSaveMu.Lock()
	defer lc.draftSaveMu.Unlock()
	return lc.saveDraftSyncLocked(ctx, projID, sessID, text, atts, rev, out)
}

func (lc *liveClient) saveDraftSyncLocked(ctx context.Context, projID, sessID, text string, atts []string, rev int64, out *liveDraft) error {
	lc.mu.Lock()
	if lc.projectID == projID && lc.sessionID == sessID && lc.draftRevision > rev {
		rev = lc.draftRevision
	}
	lc.mu.Unlock()

	if atts == nil {
		atts = []string{}
	}
	var saved liveDraft
	err := lc.rpc.Call(ctx, "draft.save", projID, map[string]any{
		"sessionId":   sessID,
		"revision":    rev,
		"text":        text,
		"attachments": atts,
	}, lc.NewKey(), &saved)
	if err != nil && miosvc.Code(err) == "CONFLICT" {
		var raw json.RawMessage
		if gErr := lc.rpc.Call(ctx, "draft.get", projID, map[string]any{
			"sessionId": sessID,
		}, "", &raw); gErr == nil && len(raw) > 0 && string(raw) != "null" {
			var cur liveDraft
			if json.Unmarshal(raw, &cur) == nil {
				if cur.Text == text && slices.Equal(cur.Attachments, atts) {
					lc.mu.Lock()
					if !lc.closed && lc.projectID == projID && lc.sessionID == sessID && cur.Revision > lc.draftRevision {
						lc.draftRevision = cur.Revision
					}
					lc.mu.Unlock()
					if out != nil {
						*out = cur
					}
					return nil
				}
				lc.dispatchUI(func() {
					lc.mu.Lock()
					if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
						lc.draftConflict = errDraftConflict.Error()
						lc.draftConflictText = cur.Text
						lc.draftConflictAtts = slices.Clone(cur.Attachments)
						lc.draftConflictRev = cur.Revision
					}
					lc.mu.Unlock()
					lc.bumpUI()
				})
				return errDraftConflict
			}
		}
	}
	if err == nil {
		lc.mu.Lock()
		if !lc.closed && lc.projectID == projID && lc.sessionID == sessID && saved.Revision > lc.draftRevision {
			lc.draftRevision = max(lc.draftRevision, saved.Revision)
		}
		lc.mu.Unlock()
		if out != nil {
			*out = saved
		}
	}
	return err
}

// ResolveDraftConflictUseServer adopts the server draft from another window.
func (lc *liveClient) ResolveDraftConflictUseServer() {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	if lc.draftConflict == "" {
		lc.mu.Unlock()
		return
	}
	lc.draftText = lc.draftConflictText
	lc.draftAttachments = slices.Clone(lc.draftConflictAtts)
	lc.draftRevision = lc.draftConflictRev
	lc.draftDirty = false
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictAtts = nil
	lc.draftConflictRev = 0
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	delete(lc.pendingDrafts, scope)
	delete(lc.pendingDraftAtts, scope)
	sessID := lc.sessionID
	atts := slices.Clone(lc.draftAttachments)
	lc.mu.Unlock()
	for _, id := range atts {
		lc.EnsureAttachmentMetadata(sessID, id)
	}
	lc.savePersistedState()
	lc.bumpUI()
}

// ResolveDraftConflictKeepLocal overwrites the server draft with the local draft.
func (lc *liveClient) ResolveDraftConflictKeepLocal() {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	if lc.draftConflict == "" {
		lc.mu.Unlock()
		return
	}
	projID := lc.projectID
	sessID := lc.sessionID
	text := lc.draftText
	atts := slices.Clone(lc.draftAttachments)
	rev := lc.draftConflictRev
	lc.draftRevision = rev
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictAtts = nil
	lc.draftConflictRev = 0
	lc.mu.Unlock()
	go lc.flushSpecificDraft(projID, sessID, text, atts, rev)
}

// UpdateDraftText updates the local draft text and schedules a debounced draft.save.
func (lc *liveClient) UpdateDraftText(text string) {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.desktopRestartFence || lc.draftText == text {
		lc.mu.Unlock()
		return
	}
	lc.draftText = text
	lc.markDraftEditedLocked()
	lc.mu.Unlock()
	lc.bumpUI()
}

func (lc *liveClient) markDraftEditedLocked() {
	lc.draftDirty = true
	lc.draftEditGen++
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	lc.pendingDrafts[scope] = lc.draftText
	if len(lc.draftAttachments) > 0 {
		lc.pendingDraftAtts[scope] = slices.Clone(lc.draftAttachments)
	} else {
		delete(lc.pendingDraftAtts, scope)
	}
	lc.scheduleDraftSaveLocked()
}

func (lc *liveClient) scheduleDraftSaveLocked() {
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
	}
	projID, sessID := lc.projectID, lc.sessionID
	lc.draftTimer = time.AfterFunc(liveDraftDebounce, func() {
		lc.flushDraft(projID, sessID)
	})
}

func (lc *liveClient) flushDraft(projID, sessID string) {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.draftSaveMu.Lock()
	lc.mu.Lock()
	if lc.closed || !lc.draftDirty || lc.sendInFlight || lc.projectID != projID || lc.sessionID != sessID {
		lc.mu.Unlock()
		lc.draftSaveMu.Unlock()
		return
	}
	text := lc.draftText
	atts := slices.Clone(lc.draftAttachments)
	rev := lc.draftRevision
	lc.draftSaving = true
	lc.mu.Unlock()

	var saved liveDraft
	err := lc.saveDraftSyncLocked(lc.ctx, projID, sessID, text, atts, rev, &saved)

	lc.draftSaveMu.Unlock()

	lc.dispatchUI(func() {
		lc.mu.Lock()
		lc.draftSaving = false
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		if err == nil {
			lc.draftRevision = max(lc.draftRevision, saved.Revision)
			lc.draftConflict = ""
			lc.draftConflictText = ""
			lc.draftConflictAtts = nil
			lc.draftConflictRev = 0
			if lc.draftText == text && slices.Equal(lc.draftAttachments, atts) {
				lc.draftDirty = false
				scope := liveScopeKey(projID, sessID)
				delete(lc.pendingDrafts, scope)
				delete(lc.pendingDraftAtts, scope)
			}
		}
		lc.mu.Unlock()
		lc.savePersistedState()
		lc.bumpUI()
	})
}

// SendMessage snapshots the current input. A pending send is never replaced
// by a different payload, even when the active conversation has changed.
func (lc *liveClient) SendMessage(rawText string) {
	lc.sendMessage(rawText, false)
}

func (lc *liveClient) sendMessage(rawText string, retry bool) {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.desktopRestartFence || lc.sendInFlight {
		lc.mu.Unlock()
		return
	}
	fail := func(message string) {
		lc.sendError = message
		lc.mu.Unlock()
		lc.bumpUI()
	}
	projID, sessID := lc.projectID, lc.sessionID
	pending := lc.pendingSend
	if retry && (pending == nil || pending.ProjectID != projID || pending.SessionID != sessID) {
		lc.mu.Unlock()
		return
	}
	if !lc.hasMethodLocked("message.send") {
		fail("当前服务无法发送，已保留草稿与附件")
		return
	}

	var request livePendingSend
	if pending != nil {
		if pending.ProjectID != projID || pending.SessionID != sessID {
			fail("另一会话的发送结果未知。请切回该会话重试原发送，当前草稿未改动")
			return
		}
		if !retry && (pending.Text != rawText || !slices.Equal(pending.Attachments, lc.draftAttachments)) {
			fail("上一条发送结果未知。请先重试原发送，当前草稿未改动")
			return
		}
		// The service checks the original key and complete payload before
		// touching a draft. Do not save, rebase or validate against new input.
		request = *pending
		retry = true
	} else {
		atts := slices.Clone(lc.draftAttachments)
		if strings.TrimSpace(rawText) == "" && len(atts) == 0 {
			lc.mu.Unlock()
			return
		}
		if err := lc.validateRuntimeAttachmentsLocked(atts); err != nil {
			fail(err.Error())
			return
		}
		request = livePendingSend{Key: lc.NewKey(), ProjectID: projID, SessionID: sessID,
			Text: rawText, Attachments: atts, DraftRevision: lc.draftRevision}
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
		lc.draftTimer = nil
	}
	editGen := lc.draftEditGen
	clearOnSuccess := !retry || (!lc.draftDirty && lc.draftRevision == request.DraftRevision)
	lc.sendInFlight = true
	lc.sendingScope = liveScopeKey(projID, sessID)
	lc.sendError = ""
	lc.mu.Unlock()
	lc.bumpUI()

	go lc.submitLiveSend(request, retry, clearOnSuccess, editGen)
}

func (lc *liveClient) submitLiveSend(request livePendingSend, retry, clearOnSuccess bool, editGen uint64) {
	project, session := request.ProjectID, request.SessionID
	lc.draftSaveMu.Lock()
	if !retry {
		lc.mu.Lock()
		current := lc.projectID == project && lc.sessionID == session
		save := !current || lc.draftDirty || lc.draftRevision == 0 || lc.draftText != request.Text ||
			!slices.Equal(lc.draftAttachments, request.Attachments)
		if !save {
			request.DraftRevision = lc.draftRevision
		}
		lc.mu.Unlock()
		if save {
			var saved liveDraft
			if err := lc.saveDraftSyncLocked(lc.ctx, project, session, request.Text, request.Attachments, request.DraftRevision, &saved); err != nil {
				lc.draftSaveMu.Unlock()
				lc.finishLiveSend(request, liveMessage{}, err, false, editGen)
				return
			}
			request.DraftRevision = saved.Revision
		}
		lc.mu.Lock()
		if lc.projectID == project && lc.sessionID == session && lc.draftEditGen == editGen &&
			lc.draftText == request.Text && slices.Equal(lc.draftAttachments, request.Attachments) {
			lc.draftDirty = false
			scope := liveScopeKey(project, session)
			delete(lc.pendingDrafts, scope)
			delete(lc.pendingDraftAtts, scope)
		}
		lc.pendingSend = &request
		lc.mu.Unlock()
		lc.savePersistedState()
	}

	atts := request.Attachments
	if atts == nil {
		atts = []string{}
	}
	var msg liveMessage
	err := lc.rpc.Call(lc.ctx, "message.send", project, map[string]any{
		"sessionId": session, "text": request.Text, "attachments": atts,
		"draftRevision": request.DraftRevision,
	}, request.Key, &msg)
	// Publish the consumed version before another local write can start.
	if err == nil && msg.DraftRevision != nil {
		lc.mu.Lock()
		if lc.projectID == project && lc.sessionID == session {
			lc.draftRevision = max(lc.draftRevision, *msg.DraftRevision)
		}
		lc.mu.Unlock()
	}
	lc.draftSaveMu.Unlock()
	lc.finishLiveSend(request, msg, err, clearOnSuccess, editGen)
}

func (lc *liveClient) finishLiveSend(request livePendingSend, msg liveMessage, err error, clearOnSuccess bool, editGen uint64) {
	lc.dispatchUI(func() {
		lc.mu.Lock()
		lc.sendInFlight = false
		lc.sendingScope = ""
		current := lc.projectID == request.ProjectID && lc.sessionID == request.SessionID
		keyMatches := lc.pendingSend != nil && lc.pendingSend.Key == request.Key
		code := miosvc.Code(err)
		if keyMatches && (err == nil || isExplicitRejection(code)) {
			lc.pendingSend = nil
		}
		if current {
			if err == nil {
				lc.sendError = ""
				lc.upsertMessageLocked(msg)
				if clearOnSuccess && lc.draftEditGen == editGen && lc.draftText == request.Text &&
					slices.Equal(lc.draftAttachments, request.Attachments) {
					lc.draftText = ""
					lc.draftAttachments = nil
					lc.draftDirty = false
					scope := liveScopeKey(request.ProjectID, request.SessionID)
					delete(lc.pendingDrafts, scope)
					delete(lc.pendingDraftAtts, scope)
				}
			} else {
				lc.sendError = formatLiveError(err)
			}
			if keyMatches || code == "CONFLICT" {
				go lc.fetchDraft(request.ProjectID, request.SessionID)
			}
		}
		if lc.draftDirty && lc.draftConflict == "" {
			lc.scheduleDraftSaveLocked()
		}
		lc.mu.Unlock()
		lc.savePersistedState()
		lc.bumpUI()
	})
}

func isExplicitRejection(code string) bool {
	switch code {
	case "INVALID_ARGUMENT", "FORBIDDEN", "NOT_FOUND", "CONFLICT", "LIMIT", "CANCELLED":
		return true
	default:
		return false
	}
}

// RetryPendingSend replays the pending request for this conversation as-is.
func (lc *liveClient) RetryPendingSend() {
	lc.sendMessage("", true)
}

// StopMessage cancels a queued message or asks the runtime to stop a running one.
func (lc *liveClient) StopMessage(msgID string, revision int64) {
	if lc == nil || lc.rpc == nil || msgID == "" {
		return
	}
	lc.mu.Lock()
	projID := lc.projectID
	sessID := lc.sessionID
	lc.mu.Unlock()

	lc.Call("message.stop", projID, map[string]any{
		"sessionId": sessID,
		"id":        msgID,
		"revision":  revision,
	}, lc.NewKey(), func(raw json.RawMessage, err error) {
		lc.mu.Lock()
		isCurrent := !lc.closed && lc.projectID == projID && lc.sessionID == sessID
		if err != nil {
			if isCurrent {
				lc.sendError = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			return
		}
		var msg liveMessage
		if json.Unmarshal(raw, &msg) == nil && msg.ID != "" && isCurrent {
			lc.upsertMessageLocked(msg)
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

// RecoverMessage reconciles an uncertain message without resending it.
func (lc *liveClient) RecoverMessage(msgID string, revision int64) {
	if lc == nil || lc.rpc == nil || msgID == "" {
		return
	}
	lc.mu.Lock()
	projID := lc.projectID
	sessID := lc.sessionID
	lc.mu.Unlock()

	lc.Call("message.recover", projID, map[string]any{
		"id":       msgID,
		"revision": revision,
	}, lc.NewKey(), func(_ json.RawMessage, err error) {
		if err != nil {
			lc.mu.Lock()
			if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
				lc.sendError = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			return
		}
		go lc.fetchMessage(projID, sessID, msgID)
	})
}

// liveSnapshot is a UI-safe copy of the current live state.
type liveSnapshot struct {
	Status            liveServiceStatus
	ProjectID         string
	SessionID         string
	Sessions          []liveSession
	HasMoreSessions   bool
	SessLoadingMore   bool
	Messages          []liveMessage
	HasMoreMessages   bool
	MsgLoadingMore    bool
	MessagesLoaded    bool
	MsgNewest         bool
	MsgPageError      string
	HiddenMessages    []liveMessage
	LastHiddenID      string
	ProgressByJob     map[string]string
	DraftText         string
	DraftAttachments  []string
	DraftConflict     string
	DraftConflictText string
	DraftConflictAtts []string
	AttachmentsByID   map[string]liveAttachmentFile
	AttachmentErrors  map[string]string
	AttachmentNotice  string
	AttachmentError   string
	UploadInFlight    bool
	SendInFlight      bool
	SendError         string
	PendingSend       *livePendingSend
	LastSeq           int64
}

func (lc *liveClient) Snapshot() liveSnapshot {
	if lc == nil {
		return liveSnapshot{}
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	sessions := make([]liveSession, len(lc.sessions))
	copy(sessions, lc.sessions)
	msgs := make([]liveMessage, len(lc.messages))
	copy(msgs, lc.messages)
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	hidden := make([]liveMessage, len(lc.hiddenByScope[scope]))
	copy(hidden, lc.hiddenByScope[scope])
	prog := make(map[string]string, len(lc.progressByJob))
	for k, v := range lc.progressByJob {
		prog[k] = v
	}
	attsByID := make(map[string]liveAttachmentFile, len(lc.attachmentsByID))
	for k, v := range lc.attachmentsByID {
		attsByID[k] = v
	}
	attErrs := make(map[string]string, len(lc.attachmentErrors))
	for k, v := range lc.attachmentErrors {
		attErrs[k] = v
	}
	var pending *livePendingSend
	if lc.pendingSend != nil && lc.pendingSend.ProjectID == lc.projectID && lc.pendingSend.SessionID == lc.sessionID {
		cp := *lc.pendingSend
		cp.Attachments = slices.Clone(lc.pendingSend.Attachments)
		pending = &cp
	}
	return liveSnapshot{
		Status:            lc.status,
		ProjectID:         lc.projectID,
		SessionID:         lc.sessionID,
		Sessions:          sessions,
		HasMoreSessions:   lc.sessNext != nil,
		SessLoadingMore:   lc.sessLoadingMore,
		Messages:          msgs,
		HasMoreMessages:   lc.msgNext != nil,
		MsgLoadingMore:    lc.msgLoadingMore,
		MessagesLoaded:    lc.msgLoaded,
		MsgNewest:         lc.msgNewest,
		MsgPageError:      lc.msgPageError,
		HiddenMessages:    hidden,
		LastHiddenID:      lc.lastHiddenID,
		ProgressByJob:     prog,
		DraftText:         lc.draftText,
		DraftAttachments:  slices.Clone(lc.draftAttachments),
		DraftConflict:     lc.draftConflict,
		DraftConflictText: lc.draftConflictText,
		DraftConflictAtts: slices.Clone(lc.draftConflictAtts),
		AttachmentsByID:   attsByID,
		AttachmentErrors:  attErrs,
		AttachmentNotice:  lc.attachmentNotice,
		AttachmentError:   lc.attachmentError,
		UploadInFlight:    lc.uploadInFlight,
		SendInFlight:      lc.sendInFlight,
		SendError:         lc.sendError,
		PendingSend:       pending,
		LastSeq:           lc.lastSeq,
	}
}

func (lc *liveClient) upsertMessageLocked(msg liveMessage) bool {
	for i := range lc.messages {
		if lc.messages[i].ID == msg.ID {
			if msg.Revision < lc.messages[i].Revision {
				return false
			}
			lc.messages[i] = msg
			return true
		}
	}
	lc.messages = append(lc.messages, msg)
	lc.messages = sortMessages(lc.messages)
	return true
}

func sortMessages(items []liveMessage) []liveMessage {
	if len(items) <= 1 {
		return items
	}
	out := make([]liveMessage, len(items))
	copy(out, items)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

func (lc *liveClient) statePath() string {
	if lc == nil || lc.clientDir == "" {
		return ""
	}
	return filepath.Join(lc.clientDir, liveStateFileName)
}

func (lc *liveClient) loadPersistedState() {
	path := lc.statePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var st livePersistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	lc.mu.Lock()
	lc.lastSeq = st.LastSeq
	lc.projectID = st.ProjectID
	if strings.TrimSpace(st.SessionID) != "" {
		lc.sessionID = st.SessionID
	}
	lc.pendingSend = st.PendingSend
	if st.PendingDrafts != nil {
		lc.pendingDrafts = st.PendingDrafts
	}
	if st.PendingDraftAttachments != nil {
		lc.pendingDraftAtts = st.PendingDraftAttachments
	}
	if st.HiddenMessages != nil {
		lc.hiddenByScope = st.HiddenMessages
	}
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	if pending, ok := lc.pendingDrafts[scope]; ok {
		lc.draftText = pending
		lc.draftDirty = true
	}
	if pendingAtts, ok := lc.pendingDraftAtts[scope]; ok {
		lc.draftAttachments = slices.Clone(pendingAtts)
		lc.draftDirty = true
	}
	lc.mu.Unlock()
}

func (lc *liveClient) savePersistedState() {
	path := lc.statePath()
	if path == "" {
		return
	}
	lc.stateSaveMu.Lock()
	defer lc.stateSaveMu.Unlock()
	lc.mu.Lock()
	draftsCopy := make(map[string]string, len(lc.pendingDrafts))
	for k, v := range lc.pendingDrafts {
		draftsCopy[k] = v
	}
	draftAttsCopy := make(map[string][]string, len(lc.pendingDraftAtts))
	for k, v := range lc.pendingDraftAtts {
		draftAttsCopy[k] = slices.Clone(v)
	}
	hiddenCopy := make(map[string][]liveMessage, len(lc.hiddenByScope))
	for k, v := range lc.hiddenByScope {
		if len(v) > 0 {
			cp := make([]liveMessage, len(v))
			copy(cp, v)
			hiddenCopy[k] = cp
		}
	}
	st := livePersistedState{
		Version:                 1,
		LastSeq:                 lc.lastSeq,
		ProjectID:               lc.projectID,
		SessionID:               lc.sessionID,
		PendingSend:             lc.pendingSend,
		PendingDrafts:           draftsCopy,
		PendingDraftAttachments: draftAttsCopy,
		HiddenMessages:          hiddenCopy,
	}
	lc.mu.Unlock()

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
	}
	tmp := path + ".tmp." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func formatLiveError(err error) string {
	if err == nil {
		return ""
	}
	if code := miosvc.Code(err); code != "" {
		return fmt.Sprintf("[%s] %s", code, err.Error())
	}
	return err.Error()
}

// HasMethod reports whether the loaded contract declares method.
// If the server contract omitted the methods map (minimal test stub),
// it defaults to true once connected.
func (lc *liveClient) HasMethod(method string) bool {
	if lc == nil {
		return false
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.hasMethodLocked(method)
}

func (lc *liveClient) hasMethodLocked(method string) bool {
	if !lc.status.Connected || !lc.status.ContractLoaded {
		return false
	}
	if !lc.contractHasMap {
		return true
	}
	return lc.contractMethods[method]
}

// ClearAttachmentFeedback clears transient attachment notice/error messages.
func (lc *liveClient) ClearAttachmentFeedback() {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	lc.attachmentNotice = ""
	lc.attachmentError = ""
	lc.mu.Unlock()
	lc.bumpUI()
}

func (lc *liveClient) validateStorageAttachmentLocked(name, mime string, raw []byte) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return errors.New("附件文件名无效")
	}
	for _, r := range name {
		if r < 32 {
			return errors.New("附件文件名包含控制字符")
		}
	}
	if !isValidMimeType(mime) {
		return errors.New("附件 MIME 类型无效")
	}
	maxFiles := 20
	maxFileBytes := int64(4 * 1024 * 1024)
	maxTotalBytes := int64(4 * 1024 * 1024)
	if lc.status.Attachments != nil && lc.status.Attachments.Storage != nil {
		st := lc.status.Attachments.Storage
		if st.MaxFiles > 0 {
			maxFiles = st.MaxFiles
		}
		if st.MaxFileBytes > 0 {
			maxFileBytes = st.MaxFileBytes
		}
		if st.MaxTotalBytes > 0 {
			maxTotalBytes = st.MaxTotalBytes
		}
	}
	if len(lc.draftAttachments)+1 > maxFiles {
		return fmt.Errorf("附件数量超过存储上限（最多 %d 个）", maxFiles)
	}
	if int64(len(raw)) > maxFileBytes {
		return fmt.Errorf("单个附件超过存储上限（最大 %s）", formatAttachmentBytes(maxFileBytes))
	}
	var total int64 = int64(len(raw))
	for _, id := range lc.draftAttachments {
		if f, ok := lc.attachmentsByID[id]; ok {
			total += f.Size
		}
	}
	if total > maxTotalBytes {
		return fmt.Errorf("附件总大小超过存储上限（最大 %s）", formatAttachmentBytes(maxTotalBytes))
	}
	return nil
}

func (lc *liveClient) validateRuntimeAttachmentItemLocked(name, mime string, raw []byte, itemCount int) error {
	if lc.status.Attachments == nil || lc.status.Attachments.Runtime == nil {
		return nil
	}
	rt := lc.status.Attachments.Runtime
	if itemCount <= 0 {
		itemCount = 1
	}
	if rt.MaxItems > 0 && itemCount > rt.MaxItems {
		return fmt.Errorf("模型限制：附件数量超过上限（最多 %d 件）", rt.MaxItems)
	}
	if rt.MaxNameLength > 0 && len([]rune(name)) > rt.MaxNameLength {
		return fmt.Errorf("模型限制：附件名称超过 %d 个字符", rt.MaxNameLength)
	}
	if len(rt.MimeTypes) > 0 && !slices.Contains(rt.MimeTypes, mime) {
		return fmt.Errorf("模型限制：不支持 %s，仅支持 %s", mime, strings.Join(rt.MimeTypes, "、"))
	}
	if len(raw) == 0 || bytesContainNUL(raw) || !utf8.Valid(raw) {
		return errors.New("模型限制：仅支持非空 UTF-8 文本附件")
	}
	perItemLimit := rt.MaxBytesPerItem
	if rt.MaxBytesTotal > 0 {
		budget := rt.MaxBytesTotal / int64(itemCount)
		if perItemLimit <= 0 || budget < perItemLimit {
			perItemLimit = budget
		}
	}
	if perItemLimit > 0 && int64(len(raw)) > perItemLimit {
		return fmt.Errorf("模型限制：单件附件超过 %s（%d 件平均预算）", formatAttachmentBytes(perItemLimit), itemCount)
	}
	if rt.MaxLinesPerItem > 0 {
		lines := strings.Count(string(raw), "\n") + 1
		if lines > rt.MaxLinesPerItem {
			return fmt.Errorf("模型限制：附件行数超过 %d 行", rt.MaxLinesPerItem)
		}
	}
	return nil
}

func (lc *liveClient) validateRuntimeAttachmentsLocked(atts []string) error {
	if len(atts) == 0 || lc.status.Attachments == nil || lc.status.Attachments.Runtime == nil {
		return nil
	}
	rt := lc.status.Attachments.Runtime
	if rt.MaxItems > 0 && len(atts) > rt.MaxItems {
		return fmt.Errorf("模型限制：附件数量超过上限（最多 %d 件），已保留当前输入", rt.MaxItems)
	}
	perItemLimit := rt.MaxBytesPerItem
	if rt.MaxBytesTotal > 0 {
		budget := rt.MaxBytesTotal / int64(len(atts))
		if perItemLimit <= 0 || budget < perItemLimit {
			perItemLimit = budget
		}
	}
	for _, id := range atts {
		f, ok := lc.attachmentsByID[id]
		if !ok {
			continue
		}
		if len(rt.MimeTypes) > 0 && !slices.Contains(rt.MimeTypes, f.Mime) {
			return fmt.Errorf("模型限制：附件 %s 类型 %s 不受支持，已保留当前输入", f.Name, f.Mime)
		}
		if perItemLimit > 0 && f.Size > perItemLimit {
			return fmt.Errorf("模型限制：附件 %s（%s）超过单件上限 %s，已保留当前输入", f.Name, formatAttachmentBytes(f.Size), formatAttachmentBytes(perItemLimit))
		}
	}
	return nil
}

// UploadAttachment uploads raw bytes to attachment.put for the active session,
// attaches the resulting file ID to the draft, and saves the draft version.
func (lc *liveClient) UploadAttachment(name, mime string, raw []byte, done func(liveAttachmentFile, error)) {
	lc.uploadAttachment("", name, mime, raw, done)
}

func (lc *liveClient) uploadAttachment(expectedScope, name, mime string, raw []byte, done func(liveAttachmentFile, error)) {
	if lc == nil || lc.rpc == nil {
		err := errors.New("缺少服务能力：客户端未初始化")
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}
	name = strings.TrimSpace(name)
	mime = strings.TrimSpace(mime)
	if mime == "" {
		mime = inferAttachmentMime(name)
	}

	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return
	}
	if expectedScope != "" && expectedScope != liveScopeKey(lc.projectID, lc.sessionID) {
		err := errors.New("会话已切换，未上传附件。请在原会话重新选择文件")
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}
	if !lc.status.Connected {
		err := errors.New("缺少服务能力：未连接本机服务，已保留当前输入与附件")
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}
	if !lc.hasMethodLocked("attachment.put") {
		err := errors.New("缺少服务能力：当前服务未提供 attachment.put，已保留当前输入与附件")
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}
	if err := lc.validateStorageAttachmentLocked(name, mime, raw); err != nil {
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}
	if err := lc.validateRuntimeAttachmentItemLocked(name, mime, raw, len(lc.draftAttachments)+1); err != nil {
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, err)
		}
		return
	}

	projID := lc.projectID
	sessID := lc.sessionID
	lc.uploadInFlight = true
	lc.attachmentError = ""
	lc.attachmentNotice = ""
	lc.mu.Unlock()
	lc.bumpUI()

	b64 := base64.StdEncoding.EncodeToString(raw)
	lc.Call("attachment.put", projID, map[string]any{
		"sessionId": sessID,
		"name":      name,
		"mime":      mime,
		"data":      b64,
	}, lc.NewKey(), func(res json.RawMessage, err error) {
		var file liveAttachmentFile
		if err == nil {
			err = json.Unmarshal(res, &file)
		}
		lc.mu.Lock()
		lc.uploadInFlight = false
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		isCurrent := lc.projectID == projID && lc.sessionID == sessID
		if err == nil && (file.ID == "" || file.SessionID != sessID || liveProjectValue(file.ProjectID) != projID) {
			err = errors.New("服务返回的附件不属于原会话")
		}
		if !isCurrent && err == nil {
			err = errors.New("上传期间切换了会话，附件未加入草稿。请回到原会话重选文件")
		}
		if err != nil {
			if isCurrent {
				lc.attachmentError = "上传失败：" + formatLiveError(err)
			} else {
				lc.attachmentError = "会话已切换，附件未加入草稿。请回到原会话重选文件"
			}
			lc.mu.Unlock()
			lc.bumpUI()
			if done != nil {
				done(liveAttachmentFile{}, err)
			}
			return
		}
		lc.attachmentsByID[file.ID] = file
		delete(lc.attachmentErrors, file.ID)
		if !slices.Contains(lc.draftAttachments, file.ID) {
			lc.draftAttachments = append(lc.draftAttachments, file.ID)
		}
		lc.markDraftEditedLocked()
		lc.attachmentNotice = "已附加 " + file.Name
		lc.mu.Unlock()
		go lc.flushDraft(projID, sessID)
		lc.savePersistedState()
		lc.bumpUI()
		if done != nil {
			done(file, nil)
		}
	})
}

// RemoveDraftAttachment removes an attachment ID from the current draft and schedules draft.save.
func (lc *liveClient) RemoveDraftAttachment(attID string) {
	if lc == nil || attID == "" {
		return
	}
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return
	}
	next := make([]string, 0, len(lc.draftAttachments))
	removed := false
	for _, id := range lc.draftAttachments {
		if id == attID {
			removed = true
			continue
		}
		next = append(next, id)
	}
	if !removed {
		lc.mu.Unlock()
		return
	}
	lc.draftAttachments = next
	lc.markDraftEditedLocked()
	lc.mu.Unlock()
	lc.savePersistedState()
	lc.bumpUI()
}

// EnsureAttachmentMetadata fetches attachment.get metadata for attID in sessID if not cached.
func (lc *liveClient) EnsureAttachmentMetadata(sessID, attID string) {
	if lc == nil || lc.rpc == nil || attID == "" {
		return
	}
	lc.mu.Lock()
	if lc.closed || !lc.hasMethodLocked("attachment.get") {
		lc.mu.Unlock()
		return
	}
	if _, ok := lc.attachmentsByID[attID]; ok {
		lc.mu.Unlock()
		return
	}
	if lc.attachmentLoading[attID] {
		lc.mu.Unlock()
		return
	}
	lc.attachmentLoading[attID] = true
	delete(lc.attachmentErrors, attID)
	projID := lc.projectID
	lc.mu.Unlock()

	lc.Call("attachment.get", projID, map[string]any{
		"sessionId": sessID,
		"id":        attID,
	}, "", func(raw json.RawMessage, err error) {
		lc.mu.Lock()
		delete(lc.attachmentLoading, attID)
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		if err != nil {
			lc.attachmentErrors[attID] = formatLiveError(err)
			lc.mu.Unlock()
			lc.bumpUI()
			return
		}
		var res struct {
			File liveAttachmentFile `json:"file"`
		}
		if uErr := json.Unmarshal(raw, &res); uErr != nil {
			lc.attachmentErrors[attID] = uErr.Error()
		} else if res.File.ID != "" {
			lc.attachmentsByID[res.File.ID] = res.File
			delete(lc.attachmentErrors, res.File.ID)
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

// FetchAttachmentBytes retrieves the attachment metadata and raw bytes via attachment.get.
func (lc *liveClient) FetchAttachmentBytes(sessID, attID string, done func(liveAttachmentFile, []byte, error)) {
	if lc == nil || lc.rpc == nil {
		if done != nil {
			done(liveAttachmentFile{}, nil, errors.New("缺少服务能力：客户端未初始化"))
		}
		return
	}
	lc.mu.Lock()
	if !lc.status.Connected || !lc.hasMethodLocked("attachment.get") {
		err := errors.New("缺少服务能力：当前服务未提供 attachment.get")
		lc.attachmentError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveAttachmentFile{}, nil, err)
		}
		return
	}
	projID := lc.projectID
	if sessID == "" {
		sessID = lc.sessionID
	}
	if sessID != lc.sessionID {
		lc.mu.Unlock()
		if done != nil {
			done(liveAttachmentFile{}, nil, errors.New("会话已切换，未读取附件"))
		}
		return
	}
	lc.mu.Unlock()

	lc.Call("attachment.get", projID, map[string]any{
		"sessionId": sessID,
		"id":        attID,
	}, "", func(raw json.RawMessage, err error) {
		var res struct {
			File liveAttachmentFile `json:"file"`
			Data string             `json:"data"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		if err == nil && (res.File.ID != attID || res.File.SessionID != sessID || liveProjectValue(res.File.ProjectID) != projID) {
			err = errors.New("附件不属于原会话")
		}
		var bytes []byte
		if err == nil {
			bytes, err = base64.StdEncoding.DecodeString(res.Data)
		}
		lc.mu.Lock()
		current := lc.projectID == projID && lc.sessionID == sessID
		if !current {
			err = errors.New("会话已切换，未下载附件")
		} else if err != nil {
			lc.attachmentError = "下载失败：" + formatLiveError(err)
			lc.attachmentErrors[attID] = formatLiveError(err)
		} else {
			lc.attachmentsByID[res.File.ID] = res.File
			delete(lc.attachmentErrors, res.File.ID)
		}
		lc.mu.Unlock()
		if err != nil {
			lc.bumpUI()
			if done != nil {
				done(liveAttachmentFile{}, nil, err)
			}
			return
		}
		lc.bumpUI()
		if done != nil {
			done(res.File, bytes, nil)
		}
	})
}

// HideMessage hides or restores a message in the active session via message.hide.
func (lc *liveClient) HideMessage(msgID string, revision int64, hidden bool) {
	if lc == nil || lc.rpc == nil || msgID == "" {
		return
	}
	lc.mu.Lock()
	if !lc.status.Connected || !lc.hasMethodLocked("message.hide") {
		lc.sendError = "缺少服务能力：当前服务未提供 message.hide，已保留当前消息与输入"
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	projID := lc.projectID
	sessID := lc.sessionID
	lc.mu.Unlock()

	lc.Call("message.hide", projID, map[string]any{
		"sessionId": sessID,
		"id":        msgID,
		"revision":  revision,
		"hidden":    hidden,
	}, lc.NewKey(), func(raw json.RawMessage, err error) {
		lc.mu.Lock()
		isCurrent := !lc.closed && lc.projectID == projID && lc.sessionID == sessID
		if err != nil {
			if isCurrent {
				lc.sendError = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			return
		}
		var msg liveMessage
		if json.Unmarshal(raw, &msg) == nil && msg.ID != "" && isCurrent {
			scope := liveScopeKey(projID, sessID)
			if hidden {
				msg.Hidden = true
				lc.upsertMessageLocked(msg)
				list := lc.hiddenByScope[scope]
				replaced := false
				for i := range list {
					if list[i].ID == msg.ID {
						list[i] = msg
						replaced = true
						break
					}
				}
				if !replaced {
					list = append(list, msg)
				}
				lc.hiddenByScope[scope] = list
				lc.lastHiddenID = msg.ID
			} else {
				msg.Hidden = false
				lc.upsertMessageLocked(msg)
				list := lc.hiddenByScope[scope]
				filtered := list[:0]
				for _, item := range list {
					if item.ID != msg.ID {
						filtered = append(filtered, item)
					}
				}
				if len(filtered) > 0 {
					lc.hiddenByScope[scope] = filtered
				} else {
					delete(lc.hiddenByScope, scope)
				}
				if lc.lastHiddenID == msg.ID {
					lc.lastHiddenID = ""
				}
			}
		}
		lc.mu.Unlock()
		lc.savePersistedState()
		lc.bumpUI()
	})
}

// RestoreMessageToDraft copies a message's text and attachments into the active draft.
func (lc *liveClient) RestoreMessageToDraft(m liveMessage) {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || m.SessionID != lc.sessionID || liveProjectValue(m.ProjectID) != lc.projectID {
		lc.mu.Unlock()
		return
	}
	var blocked string
	switch {
	case lc.draftText != "" || len(lc.draftAttachments) > 0:
		blocked = "未恢复旧消息：当前草稿已有内容。请先保留或清空现有草稿，再恢复"
	case !lc.draftLoaded || lc.sendInFlight || lc.uploadInFlight || lc.draftConflict != "":
		blocked = "暂不能恢复旧消息：请等当前草稿同步或操作结束后再试"
	}
	if blocked != "" {
		lc.sendError = blocked
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	lc.sendError = ""
	lc.draftText = m.Text
	lc.draftAttachments = slices.Clone(m.Attachments)
	lc.markDraftEditedLocked()
	sessID := lc.sessionID
	lc.mu.Unlock()
	for _, id := range m.Attachments {
		lc.EnsureAttachmentMetadata(sessID, id)
	}
	lc.savePersistedState()
	lc.bumpUI()
}

// LoadMoreSessions fetches the next page of sessions via session.list.
func (lc *liveClient) LoadMoreSessions() {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.sessLoadingMore || lc.sessNext == nil {
		lc.mu.Unlock()
		return
	}
	projID := lc.projectID
	after := *lc.sessNext
	lc.sessLoadingMore = true
	lc.mu.Unlock()
	lc.bumpUI()

	lc.Call("session.list", projID, map[string]any{
		"limit": liveSessionPageSize,
		"after": after,
	}, "", func(raw json.RawMessage, err error) {
		var res struct {
			Items []liveSession `json:"items"`
			Next  *int64        `json:"next"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		lc.mu.Lock()
		lc.sessLoadingMore = false
		if lc.closed || lc.projectID != projID {
			lc.mu.Unlock()
			return
		}
		if err != nil {
			lc.status.LastError = formatLiveError(err)
		} else {
			seen := make(map[string]bool, len(lc.sessions))
			for _, s := range lc.sessions {
				seen[s.ID] = true
			}
			for _, s := range res.Items {
				if !seen[s.ID] {
					lc.sessions = append(lc.sessions, s)
					seen[s.ID] = true
				}
			}
			lc.sessNext = res.Next
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

// CreateTopic creates a new private topic session via session.topic and opens it.
func (lc *liveClient) CreateTopic(title string, done func(liveSession, error)) {
	if lc == nil || lc.rpc == nil {
		return
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return
	}
	lc.mu.Lock()
	if !lc.status.Connected || !lc.hasMethodLocked("session.topic") {
		err := errors.New("缺少服务能力：当前服务未提供 session.topic，已保留当前输入")
		lc.sendError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		if done != nil {
			done(liveSession{}, err)
		}
		return
	}
	lc.mu.Unlock()

	lc.Call("session.topic", "", map[string]any{"title": title}, lc.NewKey(), func(raw json.RawMessage, err error) {
		var sess liveSession
		if err == nil {
			err = json.Unmarshal(raw, &sess)
		}
		if err != nil {
			lc.mu.Lock()
			if !lc.closed {
				lc.sendError = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			if done != nil {
				done(liveSession{}, err)
			}
			return
		}
		lc.mu.Lock()
		if !lc.closed {
			lc.sessions = append([]liveSession{sess}, lc.sessions...)
		}
		lc.mu.Unlock()
		lc.OpenSession("", sess.ID)
		if done != nil {
			done(sess, nil)
		}
	})
}

// EditTopic renames or archives/unarchives a private topic via session.edit.
func (lc *liveClient) EditTopic(id string, revision int64, title *string, archived *bool) {
	if lc == nil || lc.rpc == nil || id == "" {
		return
	}
	lc.mu.Lock()
	if !lc.status.Connected || !lc.hasMethodLocked("session.edit") {
		lc.sendError = "缺少服务能力：当前服务未提供 session.edit"
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	lc.mu.Unlock()

	params := map[string]any{
		"id":       id,
		"revision": revision,
	}
	if title != nil {
		params["title"] = strings.TrimSpace(*title)
	}
	if archived != nil {
		params["archived"] = *archived
	}
	lc.Call("session.edit", "", params, lc.NewKey(), func(raw json.RawMessage, err error) {
		if err != nil {
			lc.mu.Lock()
			if !lc.closed {
				lc.sendError = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			return
		}
		var updated liveSession
		if json.Unmarshal(raw, &updated) == nil && updated.ID != "" {
			lc.mu.Lock()
			for i := range lc.sessions {
				if lc.sessions[i].ID == updated.ID {
					lc.sessions[i] = updated
					break
				}
			}
			lc.mu.Unlock()
			lc.bumpUI()
		}
	})
}

func isValidMimeType(mime string) bool {
	parts := strings.Split(mime, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	for _, part := range parts {
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '+' || r == '-') {
				return false
			}
		}
	}
	return true
}

func bytesContainNUL(b []byte) bool {
	for _, c := range b {
		if c == 0 {
			return true
		}
	}
	return false
}

func inferAttachmentMime(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".log", ".diff", ".go", ".mjs", ".js", ".ts", ".py", ".yaml", ".yml":
		return "text/plain"
	case ".md", ".markdown":
		return "text/markdown"
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}

func formatAttachmentBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
}

func liveRoleLabel(role string) string {
	switch role {
	case "private":
		return "Mio"
	case "topic":
		return "私人专题"
	case "main":
		return "项目主聊"
	case "listener":
		return "项目监听"
	case "planner":
		return "项目统筹"
	case "reviewer":
		return "独立审查"
	case "executor":
		return "执行会话"
	default:
		return "会话"
	}
}

func liveSessionDisplayTitle(sess liveSession) string {
	if t := strings.TrimSpace(sess.Title); t != "" {
		return t
	}
	return liveRoleLabel(sess.Role)
}

func liveActiveSessionTitle(snap liveSnapshot) string {
	if snap.ProjectID == "" && (snap.SessionID == "" || snap.SessionID == liveDefaultSession) {
		return "Mio"
	}
	for _, sess := range snap.Sessions {
		sessProj := ""
		if sess.ProjectID != nil {
			sessProj = *sess.ProjectID
		}
		if sess.ID == snap.SessionID && sessProj == snap.ProjectID {
			return liveSessionDisplayTitle(sess)
		}
	}
	if snap.ProjectID != "" {
		return "项目会话"
	}
	return "私人专题"
}
