package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	liveClientLocalKey = "live.client"
	liveDefaultSession = "main"
	liveStateFileName  = "live-state.json"
	liveDraftDebounce  = 350 * time.Millisecond
)

// liveTransport is the narrow transport interface satisfied by *miosvc.Client.
type liveTransport interface {
	Contract(ctx context.Context) (json.RawMessage, error)
	Call(ctx context.Context, method, projectID string, params any, key string, out any) error
	Events(ctx context.Context, after int64, onEvent func(json.RawMessage) error) error
	Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error
	Close() error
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
	Key           string `json:"key"`
	ProjectID     string `json:"projectId"`
	SessionID     string `json:"sessionId"`
	Text          string `json:"text"`
	DraftRevision int64  `json:"draftRevision"`
}

type livePersistedState struct {
	Version       int               `json:"version"`
	LastSeq       int64             `json:"lastSeq"`
	ProjectID     string            `json:"projectId,omitempty"`
	SessionID     string            `json:"sessionId,omitempty"`
	PendingSend   *livePendingSend  `json:"pendingSend,omitempty"`
	PendingDrafts map[string]string `json:"pendingDrafts,omitempty"`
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

	mu                sync.Mutex
	closed            bool
	eventsStarted     bool
	postMain          func(func())
	projectID         string
	sessionID         string
	activePanelTab    string
	lastSeq           int64
	contract          json.RawMessage
	status            liveServiceStatus
	sessions          []liveSession
	messages          []liveMessage
	progressByJob     map[string]string
	draftText         string
	draftRevision     int64
	draftDirty        bool
	draftSaving       bool
	draftTimer        *time.Timer
	draftConflict     string
	draftConflictText string
	draftConflictRev  int64
	pendingDrafts     map[string]string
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
		app:            a,
		rpc:            rpc,
		clientDir:      strings.TrimSpace(clientDir),
		ctx:            ctx,
		cancel:         cancel,
		sessionID:      liveDefaultSession,
		activePanelTab: PaneHistory,
		progressByJob:  map[string]string{},
		pendingDrafts:  map[string]string{},
		subscribers:    map[uint64]func(json.RawMessage){},
		rev:            ui.NewSignal(uint64(0)),
		panelTabSig:    ui.NewSignal(PaneHistory),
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
	rev := lc.draftRevision
	if dirty {
		lc.pendingDrafts[liveScopeKey(projID, sessID)] = text
	}
	lc.mu.Unlock()

	if dirty && lc.rpc != nil {
		flushCtx, flushCancel := context.WithTimeout(lc.ctx, 800*time.Millisecond)
		var saved liveDraft
		if err := lc.saveDraftSync(flushCtx, projID, sessID, text, rev, &saved); err == nil {
			lc.mu.Lock()
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text {
				lc.draftDirty = false
				lc.draftRevision = saved.Revision
			}
			delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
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
	prevRev := lc.draftRevision
	if prevDirty && prevSess != "" {
		lc.pendingDrafts[liveScopeKey(prevProj, prevSess)] = prevText
	}

	lc.projectID = projectID
	lc.sessionID = sessionID
	if prevProj != projectID {
		lc.sessions = nil
		lc.activePanelTab = PaneHistory
	}
	lc.messages = nil
	lc.progressByJob = map[string]string{}
	if pending, ok := lc.pendingDrafts[liveScopeKey(projectID, sessionID)]; ok {
		lc.draftText = pending
		lc.draftDirty = true
	} else {
		lc.draftText = ""
		lc.draftDirty = false
	}
	lc.draftRevision = 0
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictRev = 0
	lc.sendError = ""
	lc.loadGen++
	gen := lc.loadGen
	lc.mu.Unlock()

	if prevDirty && prevSess != "" && lc.rpc != nil && (prevProj != projectID || prevSess != sessionID) {
		go lc.flushSpecificDraft(prevProj, prevSess, prevText, prevRev)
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
		go lc.loadConversationAsync(gen, projectID, sessionID)
	}
}

func (lc *liveClient) flushSpecificDraft(projID, sessID, text string, rev int64) {
	var saved liveDraft
	if err := lc.saveDraftSync(lc.ctx, projID, sessID, text, rev, &saved); err == nil {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			if cur, ok := lc.pendingDrafts[liveScopeKey(projID, sessID)]; ok && cur == text {
				delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
			}
			if lc.projectID == projID && lc.sessionID == sessID && lc.draftText == text {
				lc.draftDirty = false
				lc.draftRevision = saved.Revision
			}
			lc.mu.Unlock()
			lc.savePersistedState()
		})
	}
}

func (lc *liveClient) refreshAsync(gen uint64, projID, sessID string) {
	contractRaw, err := lc.rpc.Contract(lc.ctx)
	if err != nil {
		lc.setConnectError(err)
		return
	}
	var stRes struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
		Workspace bool   `json:"workspace"`
		Cursor    int64  `json:"cursor"`
	}
	if err := lc.rpc.Call(lc.ctx, "service.status", "", struct{}{}, "", &stRes); err != nil {
		lc.setConnectError(err)
		return
	}

	var sessRes struct {
		Items []liveSession `json:"items"`
	}
	sessErr := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": 100}, "", &sessRes)

	lc.dispatchUI(func() {
		lc.mu.Lock()
		if lc.closed {
			lc.mu.Unlock()
			return
		}
		lc.contract = contractRaw
		lc.status = liveServiceStatus{
			Connected:      true,
			Connecting:     false,
			ContractLoaded: true,
			Available:      stRes.Available,
			Reason:         stRes.Reason,
			Workspace:      stRes.Workspace,
			Cursor:         stRes.Cursor,
		}
		if sessErr == nil && lc.loadGen == gen && lc.projectID == projID {
			lc.sessions = sessRes.Items
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})

	lc.loadConversationAsync(gen, projID, sessID)
}

func (lc *liveClient) loadConversationAsync(gen uint64, projID, sessID string) {
	var sessRes struct {
		Items []liveSession `json:"items"`
	}
	sessErr := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": 100}, "", &sessRes)

	var allMsgs []liveMessage
	var msgErr error
	var after *int64
	for {
		params := map[string]any{
			"sessionId": sessID,
			"limit":     100,
		}
		if after != nil {
			params["after"] = *after
		}
		var msgRes struct {
			Items []liveMessage `json:"items"`
			Next  *int64        `json:"next"`
		}
		if err := lc.rpc.Call(lc.ctx, "message.list", projID, params, "", &msgRes); err != nil {
			msgErr = err
			break
		}
		allMsgs = append(allMsgs, msgRes.Items...)
		if msgRes.Next == nil || len(msgRes.Items) == 0 {
			break
		}
		after = msgRes.Next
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
		if sessErr == nil {
			lc.sessions = sessRes.Items
		}
		if msgErr != nil {
			lc.status.LastError = formatLiveError(msgErr)
		} else {
			lc.messages = sortMessages(allMsgs)
			for _, m := range lc.messages {
				if m.State == "running" && m.JobID != nil && *m.JobID != "" {
					jobID := *m.JobID
					go lc.fetchJobProgress(projID, sessID, jobID)
				}
			}
		}
		if parsedDraft != nil {
			lc.draftRevision = parsedDraft.Revision
		} else if draftErr == nil {
			lc.draftRevision = 0
		}
		if pending, ok := lc.pendingDrafts[liveScopeKey(projID, sessID)]; ok {
			lc.draftText = pending
			lc.draftDirty = true
			go lc.flushSpecificDraft(projID, sessID, pending, lc.draftRevision)
		} else if !lc.draftDirty {
			if parsedDraft != nil {
				lc.draftText = parsedDraft.Text
			} else if draftErr == nil {
				lc.draftText = ""
			}
		}
		lc.mu.Unlock()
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
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
		Workspace bool   `json:"workspace"`
		Cursor    int64  `json:"cursor"`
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
				lc.status.LastError = ""
				if lc.draftDirty {
					projID := lc.projectID
					sessID := lc.sessionID
					text := lc.draftText
					rev := lc.draftRevision
					go lc.flushSpecificDraft(projID, sessID, text, rev)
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
		lc.mu.Unlock()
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
		if hasDraft {
			if d.Revision >= lc.draftRevision {
				lc.draftRevision = d.Revision
				if !lc.draftDirty {
					lc.draftText = d.Text
				}
			}
		} else if !lc.draftDirty {
			lc.draftText = ""
			lc.draftRevision = 0
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

func (lc *liveClient) fetchSessions(projID string) {
	lc.fetchSessionsForGen(0, projID)
}

func (lc *liveClient) fetchSessionsForGen(gen uint64, projID string) {
	var sessRes struct {
		Items []liveSession `json:"items"`
	}
	if err := lc.rpc.Call(lc.ctx, "session.list", projID, map[string]any{"limit": 100}, "", &sessRes); err != nil {
		return
	}
	lc.dispatchUI(func() {
		lc.mu.Lock()
		if !lc.closed && lc.projectID == projID && (gen == 0 || lc.loadGen == gen) {
			lc.sessions = sessRes.Items
		}
		lc.mu.Unlock()
		lc.bumpUI()
	})
}

var errDraftConflict = errors.New("草稿已在其他窗口更新")

func (lc *liveClient) saveDraftSync(ctx context.Context, projID, sessID, text string, rev int64, out *liveDraft) error {
	var saved liveDraft
	err := lc.rpc.Call(ctx, "draft.save", projID, map[string]any{
		"sessionId":   sessID,
		"revision":    rev,
		"text":        text,
		"attachments": []string{},
	}, lc.NewKey(), &saved)
	if err != nil && miosvc.Code(err) == "CONFLICT" {
		var raw json.RawMessage
		if gErr := lc.rpc.Call(ctx, "draft.get", projID, map[string]any{
			"sessionId": sessID,
		}, "", &raw); gErr == nil && len(raw) > 0 && string(raw) != "null" {
			var cur liveDraft
			if json.Unmarshal(raw, &cur) == nil {
				if cur.Text == text && len(cur.Attachments) == 0 {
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
						lc.draftConflictRev = cur.Revision
					}
					lc.mu.Unlock()
					lc.bumpUI()
				})
				return errDraftConflict
			}
		}
	}
	if err == nil && out != nil {
		*out = saved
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
	lc.draftRevision = lc.draftConflictRev
	lc.draftDirty = false
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictRev = 0
	delete(lc.pendingDrafts, liveScopeKey(lc.projectID, lc.sessionID))
	lc.mu.Unlock()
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
	rev := lc.draftConflictRev
	lc.draftRevision = rev
	lc.draftConflict = ""
	lc.draftConflictText = ""
	lc.draftConflictRev = 0
	lc.mu.Unlock()
	go lc.flushSpecificDraft(projID, sessID, text, rev)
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
	lc.pendingDrafts[liveScopeKey(lc.projectID, lc.sessionID)] = text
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
	if lc.closed || !lc.draftDirty || lc.projectID != projID || lc.sessionID != sessID {
		lc.mu.Unlock()
		return
	}
	text := lc.draftText
	rev := lc.draftRevision
	lc.draftSaving = true
	lc.mu.Unlock()

	var saved liveDraft
	err := lc.saveDraftSync(lc.ctx, projID, sessID, text, rev, &saved)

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
			lc.draftConflictRev = 0
			if lc.draftText == text {
				lc.draftDirty = false
				delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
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
	if strings.TrimSpace(rawText) == "" {
		return
	}
	lc.mu.Lock()
	if lc.closed || lc.sendInFlight {
		lc.mu.Unlock()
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
		lc.pendingSend.Text == rawText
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
		if dirty {
			var saved liveDraft
			if err := lc.saveDraftSync(lc.ctx, projID, sessID, rawText, rev, &saved); err != nil {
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
			lc.dispatchUI(func() {
				lc.mu.Lock()
				if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
					lc.draftRevision = saved.Revision
					if lc.draftText == rawText {
						lc.draftDirty = false
						delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
					}
				}
				lc.mu.Unlock()
			})
		}

		lc.dispatchUI(func() {
			lc.mu.Lock()
			if !lc.closed && lc.projectID == projID && lc.sessionID == sessID {
				lc.pendingSend = &livePendingSend{
					Key:           key,
					ProjectID:     projID,
					SessionID:     sessID,
					Text:          rawText,
					DraftRevision: rev,
				}
			}
			lc.mu.Unlock()
			lc.savePersistedState()
		})

		var msg liveMessage
		err := lc.rpc.Call(lc.ctx, "message.send", projID, map[string]any{
			"sessionId":     sessID,
			"text":          rawText,
			"attachments":   []string{},
			"draftRevision": rev,
		}, key, &msg)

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
					if lc.draftText == rawText {
						lc.draftText = ""
						lc.draftDirty = false
						delete(lc.pendingDrafts, liveScopeKey(projID, sessID))
					}
					go lc.fetchDraft(projID, sessID)
				}
			} else {
				code := miosvc.Code(err)
				if isExplicitRejection(code) && lc.pendingSend != nil && lc.pendingSend.Key == key {
					// Explicit server rejection (e.g. CONFLICT/INVALID_ARGUMENT):
					// clear pending idempotency key so user can adjust and resend,
					// and resync draft revision.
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
	Messages          []liveMessage
	ProgressByJob     map[string]string
	DraftText         string
	DraftConflict     string
	DraftConflictText string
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
	prog := make(map[string]string, len(lc.progressByJob))
	for k, v := range lc.progressByJob {
		prog[k] = v
	}
	var pending *livePendingSend
	if lc.pendingSend != nil && lc.pendingSend.ProjectID == lc.projectID && lc.pendingSend.SessionID == lc.sessionID {
		cp := *lc.pendingSend
		pending = &cp
	}
	return liveSnapshot{
		Status:            lc.status,
		ProjectID:         lc.projectID,
		SessionID:         lc.sessionID,
		Sessions:          sessions,
		Messages:          msgs,
		ProgressByJob:     prog,
		DraftText:         lc.draftText,
		DraftConflict:     lc.draftConflict,
		DraftConflictText: lc.draftConflictText,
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
		if pending, ok := lc.pendingDrafts[liveScopeKey(lc.projectID, lc.sessionID)]; ok {
			lc.draftText = pending
			lc.draftDirty = true
		}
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
	st := livePersistedState{
		Version:       1,
		LastSeq:       lc.lastSeq,
		ProjectID:     lc.projectID,
		SessionID:     lc.sessionID,
		PendingSend:   lc.pendingSend,
		PendingDrafts: draftsCopy,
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
