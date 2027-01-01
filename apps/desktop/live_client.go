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
	mu                sync.Mutex
	closed            bool
	eventsStarted     bool
	postMain          func(func())
	projectID         string
	sessionID         string
	activePanelTab    string
	lastSeq           int64
	contract          json.RawMessage
	contractHasMap    bool
	contractMethods   map[string]bool
	status            liveServiceStatus
	sessions          []liveSession
	sessNext          *int64
	sessLoadingMore   bool
	messages          []liveMessage
	msgNext           *int64
	msgLoadingMore    bool
	hiddenByScope     map[string][]liveMessage
	lastHiddenID      string
	progressByJob     map[string]string
	draftText         string
	draftAttachments  []string
	draftRevision     int64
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
	sendError         string
	pendingSend       *livePendingSend
	subscribers       map[uint64]func(json.RawMessage)
	nextSubID         uint64
	loadGen           uint64

	rev         *ui.Signal[uint64]
	panelTabSig *ui.Signal[string]
	scopeSig    *ui.Signal[string]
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
	go func() {
		var raw json.RawMessage
		err := lc.rpc.Call(lc.ctx, method, projectID, params, key, &raw)
		if done != nil {
			lc.dispatchUI(func() {
				done(raw, err)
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
// delivered on the UI main thread. Returns an unsubscribe function.
func (lc *liveClient) SubscribeEvents(fn func(json.RawMessage)) func() {
	if lc == nil || fn == nil {
		return func() {}
	}
	lc.mu.Lock()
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

	if dirty && lc.rpc != nil {
		flushCtx, flushCancel := context.WithTimeout(lc.ctx, 800*time.Millisecond)
		var saved liveDraft
		if err := lc.saveDraftSync(flushCtx, projID, sessID, text, atts, rev, &saved); err == nil {
			lc.mu.Lock()
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text && slices.Equal(lc.draftAttachments, atts) {
				lc.draftDirty = false
				lc.draftRevision = saved.Revision
			}
			delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
			delete(lc.pendingDraftAtts, liveScopeKey(projID, sessID))
			lc.mu.Unlock()
		}
		flushCancel()
	}

	lc.mu.Lock()
	lc.closed = true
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
	lc.openSession(projectID, sessionID, "")
}

// openSession can restore a search match outside the first chat page without
// moving the ordinary history cursor or loading all intervening pages.
func (lc *liveClient) openSession(projectID, sessionID, messageID string) {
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
		lc.sessions = nil
		lc.sessNext = nil
		lc.sessLoadingMore = false
		lc.activePanelTab = PaneHistory
	}
	lc.messages = nil
	lc.msgNext = nil
	lc.msgLoadingMore = false
	lc.lastHiddenID = ""
	lc.attachmentError = ""
	lc.attachmentNotice = ""
	lc.progressByJob = map[string]string{}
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
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictAtts = nil
	lc.draftConflictRev = 0
	lc.sendError = ""
	lc.loadGen++
	gen := lc.loadGen
	lc.mu.Unlock()

	if prevDirty && prevSess != "" && lc.rpc != nil && (prevProj != projectID || prevSess != sessionID) {
		go lc.flushSpecificDraft(prevProj, prevSess, prevText, prevAtts, prevRev)
	}

	lc.savePersistedState()
	if prevProj != projectID && lc.panelTabSig != nil {
		lc.panelTabSig.Set(PaneHistory)
	}
	if lc.scopeSig != nil {
		lc.scopeSig.Set(liveScopeKey(projectID, sessionID))
	}
	lc.bumpUI()

	if lc.rpc != nil {
		go lc.loadConversationAsync(gen, projectID, sessionID, messageID)
	}
}

func (lc *liveClient) flushSpecificDraft(projID, sessID, text string, atts []string, rev int64) {
	lc.mu.Lock()
	if lc.closed || (lc.sendInFlight && lc.projectID == projID && lc.sessionID == sessID) {
		lc.mu.Unlock()
		return
	}
	lc.mu.Unlock()

	var saved liveDraft
	if err := lc.saveDraftSync(lc.ctx, projID, sessID, text, atts, rev, &saved); err == nil {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			scope := liveScopeKey(projID, sessID)
			if cur, ok := lc.pendingDrafts[scope]; ok && cur == text {
				delete(lc.pendingDrafts, scope)
			}
			if curAtts, ok := lc.pendingDraftAtts[scope]; ok && slices.Equal(curAtts, atts) {
				delete(lc.pendingDraftAtts, scope)
			}
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text && slices.Equal(lc.draftAttachments, atts) {
				lc.draftDirty = false
				lc.draftRevision = saved.Revision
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

	lc.loadConversationAsync(gen, projID, sessID, "")
}

func (lc *liveClient) loadConversationAsync(gen uint64, projID, sessID, messageID string) {
	var sessRes struct {
		Items []liveSession `json:"items"`
		Next  *int64        `json:"next"`
	}
	sessErr := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": liveSessionPageSize}, "", &sessRes)

	params := map[string]any{
		"sessionId": sessID,
		"limit":     liveMessagePageSize,
	}
	var msgRes struct {
		Items []liveMessage `json:"items"`
		Next  *int64        `json:"next"`
	}
	msgErr := lc.rpc.Call(lc.ctx, "message.list", projID, params, "", &msgRes)
	var locateErr error
	if msgErr == nil && messageID != "" && !slices.ContainsFunc(msgRes.Items, func(m liveMessage) bool {
		return m.ID == messageID && !m.Hidden
	}) {
		var target liveMessage
		locateErr = lc.rpc.Call(lc.ctx, "message.get", projID, map[string]any{
			"sessionId": sessID, "id": messageID,
		}, "", &target)
		if locateErr == nil {
			if target.ID != messageID || target.SessionID != sessID || target.Hidden || derefLiveStr(target.ProjectID) != projID {
				locateErr = errors.New("消息不在当前会话或已隐藏")
			} else {
				msgRes.Items = append(msgRes.Items, target)
			}
		}
	}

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
		if msgErr != nil {
			lc.status.LastError = formatLiveError(msgErr)
		} else {
			lc.messages = sortMessages(msgRes.Items)
			lc.msgNext = msgRes.Next
			if locateErr != nil {
				lc.status.LastError = "定位消息失败：" + formatLiveError(locateErr)
			}
			for _, m := range lc.messages {
				if m.State == "running" && m.JobID != nil && *m.JobID != "" {
					jobID := *m.JobID
					go lc.fetchJobProgress(projID, sessID, jobID)
				}
				attIDsToFetch = append(attIDsToFetch, m.Attachments...)
			}
		}
		if parsedDraft != nil {
			if parsedDraft.Revision > lc.draftRevision {
				lc.draftRevision = parsedDraft.Revision
			}
		} else if draftErr == nil && !lc.draftDirty && len(lc.draftAttachments) == 0 && lc.draftText == "" {
			lc.draftRevision = 0
		}
		scope := liveScopeKey(projID, sessID)
		pendingText, hasPendingText := lc.pendingDrafts[scope]
		pendingAtts, hasPendingAtts := lc.pendingDraftAtts[scope]
		if hasPendingText || hasPendingAtts {
			lc.draftText = pendingText
			lc.draftAttachments = slices.Clone(pendingAtts)
			lc.draftDirty = true
			go lc.flushSpecificDraft(projID, sessID, lc.draftText, slices.Clone(lc.draftAttachments), lc.draftRevision)
		} else if !lc.draftDirty {
			if parsedDraft != nil {
				lc.draftText = parsedDraft.Text
				lc.draftAttachments = slices.Clone(parsedDraft.Attachments)
			} else if draftErr == nil {
				lc.draftText = ""
				lc.draftAttachments = nil
			}
		}
		attIDsToFetch = append(attIDsToFetch, lc.draftAttachments...)
		lc.mu.Unlock()
		for _, id := range attIDsToFetch {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
}

func (lc *liveClient) fetchJobProgress(projID, sessID, jobID string) {
	if lc == nil || lc.rpc == nil || jobID == "" {
		return
	}
	var res struct {
		Text string `json:"text"`
	}
	if err := lc.rpc.Call(lc.ctx, "job.progress", projID, map[string]any{"id": jobID}, "", &res); err != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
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
	for {
		if lc.ctx.Err() != nil {
			return
		}
		lc.mu.Lock()
		after := lc.lastSeq
		lc.mu.Unlock()

		var res struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := lc.rpc.Call(lc.ctx, "events.read", "", map[string]any{
			"after": after,
			"limit": 100,
		}, "", &res); err != nil {
			return
		}
		if len(res.Items) == 0 {
			return
		}
		for _, item := range res.Items {
			lc.handleEventRaw(item)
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
		subs := make([]func(json.RawMessage), 0, len(lc.subscribers))
		for _, fn := range lc.subscribers {
			subs = append(subs, fn)
		}
		lc.mu.Unlock()

		lc.applyEventLockedSide(ev, projID, sessID)
		lc.savePersistedState()
		for _, fn := range subs {
			fn(raw)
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
			go lc.fetchMessage(activeProj, activeSess, ref.ID)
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
		lc.upsertMessageLocked(msg)
		if msg.JobID != nil && *msg.JobID != "" && msg.State != "running" {
			delete(lc.progressByJob, *msg.JobID)
		}
		if msg.State == "running" && msg.JobID != nil && *msg.JobID != "" {
			jobID := *msg.JobID
			go lc.fetchJobProgress(projID, sessID, jobID)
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
	var raw json.RawMessage
	if err := lc.rpc.Call(lc.ctx, "draft.get", projID, map[string]any{
		"sessionId": sessID,
	}, "", &raw); err != nil {
		return
	}
	var d liveDraft
	hasDraft := len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &d) == nil
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		var atts []string
		if hasDraft {
			if d.Revision >= lc.draftRevision {
				lc.draftRevision = d.Revision
				if !lc.draftDirty {
					lc.draftText = d.Text
					lc.draftAttachments = slices.Clone(d.Attachments)
					atts = slices.Clone(d.Attachments)
				}
			}
		} else if !lc.draftDirty {
			lc.draftText = ""
			lc.draftAttachments = nil
			lc.draftRevision = 0
		}
		lc.mu.Unlock()
		for _, id := range atts {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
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
			lc.draftRevision = saved.Revision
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
	if lc.closed || lc.draftText == text {
		lc.mu.Unlock()
		return
	}
	lc.draftText = text
	lc.draftDirty = true
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	lc.pendingDrafts[scope] = text
	if len(lc.draftAttachments) > 0 {
		lc.pendingDraftAtts[scope] = slices.Clone(lc.draftAttachments)
	} else {
		delete(lc.pendingDraftAtts, scope)
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
	}
	projID := lc.projectID
	sessID := lc.sessionID
	lc.draftTimer = time.AfterFunc(liveDraftDebounce, func() {
		lc.flushDraft(projID, sessID)
	})
	lc.mu.Unlock()
	lc.bumpUI()
}

func (lc *liveClient) flushDraft(projID, sessID string) {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || !lc.draftDirty || lc.sendInFlight || lc.projectID != projID || lc.sessionID != sessID {
		lc.mu.Unlock()
		return
	}
	text := lc.draftText
	atts := slices.Clone(lc.draftAttachments)
	rev := lc.draftRevision
	lc.draftSaving = true
	lc.mu.Unlock()

	var saved liveDraft
	err := lc.saveDraftSync(lc.ctx, projID, sessID, text, atts, rev, &saved)

	lc.dispatchUI(func() {
		lc.mu.Lock()
		lc.draftSaving = false
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		if err == nil {
			lc.draftRevision = saved.Revision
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

// SendMessage explicitly submits rawText. Before message.send with draftRevision,
// it serially ensures draft.save has committed the exact rawText & attachments
// so services/mio's draft-match check always passes. Retries after unknown/network
// errors reuse the exact same Idempotency-Key.
func (lc *liveClient) SendMessage(rawText string) {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.sendInFlight {
		lc.mu.Unlock()
		return
	}
	atts := slices.Clone(lc.draftAttachments)
	if strings.TrimSpace(rawText) == "" && len(atts) == 0 {
		lc.mu.Unlock()
		return
	}
	if !lc.status.Connected {
		lc.sendError = "缺少服务能力：未连接本机服务，已保留当前输入与附件"
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	if !lc.hasMethodLocked("message.send") {
		lc.sendError = "缺少服务能力：当前服务未提供 message.send，已保留当前输入与附件"
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	if err := lc.validateRuntimeAttachmentsLocked(atts); err != nil {
		lc.sendError = err.Error()
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
		lc.draftTimer = nil
	}
	projID := lc.projectID
	sessID := lc.sessionID
	rev := lc.draftRevision
	dirty := lc.draftDirty || lc.draftText != rawText || rev == 0

	var key string
	reusePending := lc.pendingSend != nil &&
		lc.pendingSend.ProjectID == projID &&
		lc.pendingSend.SessionID == sessID &&
		lc.pendingSend.Text == rawText &&
		slices.Equal(lc.pendingSend.Attachments, atts)
	if reusePending {
		key = lc.pendingSend.Key
		rev = lc.pendingSend.DraftRevision
		dirty = false
	} else {
		key = lc.NewKey()
	}

	lc.sendInFlight = true
	lc.sendError = ""
	lc.mu.Unlock()
	lc.bumpUI()

	go func() {
		lc.draftSaveMu.Lock()
		if dirty {
			var saved liveDraft
			if err := lc.saveDraftSyncLocked(lc.ctx, projID, sessID, rawText, atts, rev, &saved); err != nil {
				lc.draftSaveMu.Unlock()
				lc.dispatchUI(func() {
					lc.mu.Lock()
					lc.sendInFlight = false
					if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
						lc.sendError = formatLiveError(err)
					}
					lc.mu.Unlock()
					lc.bumpUI()
				})
				return
			}
			rev = saved.Revision
			lc.mu.Lock()
			if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
				lc.draftRevision = saved.Revision
				if lc.draftText == rawText && slices.Equal(lc.draftAttachments, atts) {
					lc.draftDirty = false
					scope := liveScopeKey(projID, sessID)
					delete(lc.pendingDrafts, scope)
					delete(lc.pendingDraftAtts, scope)
				}
			}
			lc.mu.Unlock()
		}

		lc.dispatchUI(func() {
			lc.mu.Lock()
			if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
				lc.pendingSend = &livePendingSend{
					Key:           key,
					ProjectID:     projID,
					SessionID:     sessID,
					Text:          rawText,
					Attachments:   slices.Clone(atts),
					DraftRevision: rev,
				}
			}
			lc.mu.Unlock()
			lc.savePersistedState()
		})

		sendAtts := atts
		if sendAtts == nil {
			sendAtts = []string{}
		}
		var msg liveMessage
		err := lc.rpc.Call(lc.ctx, "message.send", projID, map[string]any{
			"sessionId":     sessID,
			"text":          rawText,
			"attachments":   sendAtts,
			"draftRevision": rev,
		}, key, &msg)
		lc.draftSaveMu.Unlock()

		lc.dispatchUI(func() {
			lc.mu.Lock()
			lc.sendInFlight = false
			if lc.closed {
				lc.mu.Unlock()
				return
			}
			isCurrent := lc.projectID == projID && lc.sessionID == sessID
			if err == nil {
				if lc.pendingSend != nil && lc.pendingSend.Key == key {
					lc.pendingSend = nil
				}
				if isCurrent {
					lc.sendError = ""
					lc.upsertMessageLocked(msg)
					if lc.draftText == rawText && slices.Equal(lc.draftAttachments, atts) {
						lc.draftText = ""
						lc.draftAttachments = nil
						lc.draftDirty = false
						scope := liveScopeKey(projID, sessID)
						delete(lc.pendingDrafts, scope)
						delete(lc.pendingDraftAtts, scope)
					}
					go lc.fetchDraft(projID, sessID)
				}
			} else {
				code := miosvc.Code(err)
				if isExplicitRejection(code) && lc.pendingSend != nil && lc.pendingSend.Key == key {
					// Explicit server rejection (e.g. CONFLICT/INVALID_ARGUMENT/LIMIT):
					// clear pending idempotency key so user can adjust and resend,
					// preserve draft text & attachments, and resync draft revision.
					lc.pendingSend = nil
					if isCurrent && code == "CONFLICT" {
						go lc.fetchDraft(projID, sessID)
					}
				}
				if isCurrent {
					lc.sendError = formatLiveError(err)
				}
			}
			lc.mu.Unlock()
			lc.savePersistedState()
			lc.bumpUI()
		})
	}()
}

func isExplicitRejection(code string) bool {
	switch code {
	case "INVALID_ARGUMENT", "FORBIDDEN", "NOT_FOUND", "CONFLICT", "LIMIT", "CANCELLED":
		return true
	default:
		return false
	}
}

// RetryPendingSend retries the last unknown/failed send for the active session
// using the preserved Idempotency-Key.
func (lc *liveClient) RetryPendingSend() {
	if lc == nil {
		return
	}
	lc.mu.Lock()
	pending := lc.pendingSend
	sameScope := pending != nil && pending.ProjectID == lc.projectID && pending.SessionID == lc.sessionID
	lc.mu.Unlock()
	if !sameScope {
		return
	}
	lc.SendMessage(pending.Text)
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
			if msg.JobID != nil {
				delete(lc.progressByJob, *msg.JobID)
			}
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

func (lc *liveClient) upsertMessageLocked(msg liveMessage) {
	for i := range lc.messages {
		if lc.messages[i].ID == msg.ID {
			if msg.Revision >= lc.messages[i].Revision {
				lc.messages[i] = msg
			}
			return
		}
	}
	lc.messages = append(lc.messages, msg)
	lc.messages = sortMessages(lc.messages)
}

func sortMessages(items []liveMessage) []liveMessage {
	if len(items) <= 1 {
		return items
	}
	out := make([]liveMessage, len(items))
	copy(out, items)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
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
		if err != nil {
			lc.attachmentError = "上传失败：" + formatLiveError(err)
			lc.mu.Unlock()
			lc.bumpUI()
			if done != nil {
				done(liveAttachmentFile{}, err)
			}
			return
		}
		lc.attachmentsByID[file.ID] = file
		delete(lc.attachmentErrors, file.ID)
		isCurrent := lc.projectID == projID && lc.sessionID == sessID
		if isCurrent {
			if !slices.Contains(lc.draftAttachments, file.ID) {
				lc.draftAttachments = append(lc.draftAttachments, file.ID)
			}
			lc.draftDirty = true
			scope := liveScopeKey(projID, sessID)
			lc.pendingDraftAtts[scope] = slices.Clone(lc.draftAttachments)
			lc.attachmentNotice = "已附加 " + file.Name
		}
		lc.mu.Unlock()
		if isCurrent {
			go lc.flushDraft(projID, sessID)
		}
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
	lc.draftDirty = true
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	if len(next) > 0 {
		lc.pendingDraftAtts[scope] = slices.Clone(next)
	} else {
		delete(lc.pendingDraftAtts, scope)
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
	}
	projID := lc.projectID
	sessID := lc.sessionID
	lc.draftTimer = time.AfterFunc(liveDraftDebounce, func() {
		lc.flushDraft(projID, sessID)
	})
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
	lc.mu.Unlock()

	lc.Call("attachment.get", projID, map[string]any{
		"sessionId": sessID,
		"id":        attID,
	}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			lc.mu.Lock()
			if !lc.closed {
				lc.attachmentError = "下载失败：" + formatLiveError(err)
				lc.attachmentErrors[attID] = formatLiveError(err)
			}
			lc.mu.Unlock()
			lc.bumpUI()
			if done != nil {
				done(liveAttachmentFile{}, nil, err)
			}
			return
		}
		var res struct {
			File liveAttachmentFile `json:"file"`
			Data string             `json:"data"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			if done != nil {
				done(liveAttachmentFile{}, nil, err)
			}
			return
		}
		bytes, decErr := base64.StdEncoding.DecodeString(res.Data)
		if decErr != nil {
			if done != nil {
				done(res.File, nil, decErr)
			}
			return
		}
		lc.mu.Lock()
		if !lc.closed && res.File.ID != "" {
			lc.attachmentsByID[res.File.ID] = res.File
			delete(lc.attachmentErrors, res.File.ID)
		}
		lc.mu.Unlock()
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
	if lc.closed {
		lc.mu.Unlock()
		return
	}
	lc.draftText = m.Text
	lc.draftAttachments = slices.Clone(m.Attachments)
	lc.draftDirty = true
	scope := liveScopeKey(lc.projectID, lc.sessionID)
	lc.pendingDrafts[scope] = m.Text
	if len(lc.draftAttachments) > 0 {
		lc.pendingDraftAtts[scope] = slices.Clone(lc.draftAttachments)
	} else {
		delete(lc.pendingDraftAtts, scope)
	}
	if lc.draftTimer != nil {
		lc.draftTimer.Stop()
	}
	projID := lc.projectID
	sessID := lc.sessionID
	lc.draftTimer = time.AfterFunc(liveDraftDebounce, func() {
		lc.flushDraft(projID, sessID)
	})
	lc.mu.Unlock()
	for _, id := range m.Attachments {
		lc.EnsureAttachmentMetadata(sessID, id)
	}
	lc.savePersistedState()
	lc.bumpUI()
}

// LoadMoreMessages fetches the next page of messages for the active session.
func (lc *liveClient) LoadMoreMessages() {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.msgLoadingMore || lc.msgNext == nil {
		lc.mu.Unlock()
		return
	}
	projID := lc.projectID
	sessID := lc.sessionID
	after := *lc.msgNext
	lc.msgLoadingMore = true
	lc.mu.Unlock()
	lc.bumpUI()

	lc.Call("message.list", projID, map[string]any{
		"sessionId": sessID,
		"limit":     liveMessagePageSize,
		"after":     after,
	}, "", func(raw json.RawMessage, err error) {
		var res struct {
			Items []liveMessage `json:"items"`
			Next  *int64        `json:"next"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		lc.mu.Lock()
		lc.msgLoadingMore = false
		if lc.closed || lc.projectID != projID || lc.sessionID != sessID {
			lc.mu.Unlock()
			return
		}
		var attIDs []string
		if err != nil {
			lc.status.LastError = formatLiveError(err)
		} else {
			for _, m := range res.Items {
				lc.upsertMessageLocked(m)
				attIDs = append(attIDs, m.Attachments...)
			}
			lc.msgNext = res.Next
		}
		lc.mu.Unlock()
		for _, id := range attIDs {
			lc.EnsureAttachmentMetadata(sessID, id)
		}
		lc.bumpUI()
	})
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
