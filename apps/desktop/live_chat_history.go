package main

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/egoist/mygo/ui"
)

type liveMessagePage struct {
	Items []liveMessage `json:"items"`
	Next  *int64        `json:"next"`
}

func liveHistoryAccepts(contract json.RawMessage, field string) bool {
	var api struct {
		Methods map[string]struct {
			Params struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"params"`
		} `json:"methods"`
	}
	return json.Unmarshal(contract, &api) == nil && api.Methods["message.list"].Params.Properties[field] != nil
}

func (lc *liveClient) readMessagePage(project, session string, newest bool, after *int64, anchor string) (liveMessagePage, error) {
	params := map[string]any{"sessionId": session, "limit": liveMessagePageSize}
	if newest {
		params["newest"] = true
	}
	if after != nil {
		params["after"] = *after
	}
	if anchor != "" {
		params["anchorId"] = anchor
	}
	var page liveMessagePage
	err := lc.rpc.Call(lc.ctx, "message.list", project, params, "", &page)
	if err != nil {
		return liveMessagePage{}, err
	}
	if page.Next != nil && (len(page.Items) == 0 || (after != nil &&
		((newest && *page.Next >= *after) || (!newest && *page.Next <= *after)))) {
		return liveMessagePage{}, errors.New("消息游标没有推进")
	}
	for _, m := range page.Items {
		if m.SessionID != session || (m.ProjectID != nil && liveProjectValue(m.ProjectID) != project) || m.Hidden {
			return liveMessagePage{}, errors.New("消息不属于当前会话或不可见")
		}
	}
	if newest {
		slices.Reverse(page.Items)
	}
	return page, nil
}

// The first slice supplies creation order. Later batches update matching IDs
// only at an equal or newer revision, without moving them.
func mergeLiveMessages(first, second []liveMessage) []liveMessage {
	out := make([]liveMessage, 0, len(first)+len(second))
	index := make(map[string]int, len(first)+len(second))
	for _, batch := range [][]liveMessage{first, second} {
		for _, m := range batch {
			if i, ok := index[m.ID]; ok {
				if m.Revision >= out[i].Revision {
					out[i] = m
				}
				continue
			}
			index[m.ID] = len(out)
			out = append(out, m)
		}
	}
	return out
}

func (lc *liveClient) mergeLatestMessagesLocked(page liveMessagePage, newest bool, prior map[string]int64) {
	// Keep older loaded pages only if the refreshed newest window bridges
	// them. After a longer outage the newest window may be disjoint.
	current := lc.messages
	if lc.msgLoaded && newest && lc.msgNewest && len(page.Items) > 0 {
		if at := slices.IndexFunc(current, func(m liveMessage) bool { return m.ID == page.Items[0].ID }); at >= 0 {
			page.Items = mergeLiveMessages(current[:at], page.Items)
			page.Next = lc.msgNext
		}
	}
	seen := make(map[string]bool, len(page.Items))
	for _, m := range page.Items {
		seen[m.ID] = true
	}
	var duringRead []liveMessage
	for _, m := range current {
		if seen[m.ID] || (prior[m.ID] < m.Revision && !m.Hidden &&
			(len(page.Items) == 0 || m.CreatedAt >= page.Items[len(page.Items)-1].CreatedAt)) {
			duringRead = append(duringRead, m)
		}
	}
	lc.messages = mergeLiveMessages(page.Items, duringRead)
	lc.msgNext, lc.msgNewest, lc.msgLoaded = page.Next, newest, true
}

// LoadMoreMessages reads exactly one page in the direction declared by the
// active contract. Scope generation guards both the results and loading flag.
func (lc *liveClient) LoadMoreMessages() {
	if lc == nil || lc.rpc == nil {
		return
	}
	lc.mu.Lock()
	if lc.closed || !lc.status.Connected || lc.status.Connecting || lc.msgLoadingMore || lc.msgNext == nil {
		lc.mu.Unlock()
		return
	}
	project, session, gen := lc.projectID, lc.sessionID, lc.loadGen
	after, newest := *lc.msgNext, lc.msgNewest
	lc.msgLoadingMore = true
	lc.msgPageError = ""
	lc.mu.Unlock()
	lc.bumpUI()
	go func() {
		page, err := lc.readMessagePage(project, session, newest, &after, "")
		lc.dispatchUI(func() {
			lc.mu.Lock()
			if lc.closed || lc.loadGen != gen || lc.projectID != project || lc.sessionID != session {
				lc.mu.Unlock()
				return
			}
			lc.msgLoadingMore = false
			if err != nil {
				lc.msgPageError = "暂时无法读取消息"
			} else {
				if newest {
					lc.messages = mergeLiveMessages(page.Items, lc.messages)
				} else {
					lc.messages = sortMessages(mergeLiveMessages(lc.messages, page.Items))
				}
				lc.msgNext = page.Next
			}
			lc.mu.Unlock()
			for _, m := range page.Items {
				for _, id := range m.Attachments {
					lc.EnsureAttachmentMetadata(session, id)
				}
			}
			lc.bumpUI()
		})
	}()
}

type liveChatLocation struct {
	Scope   string
	ID      string
	Seq     uint64
	Loading bool
	Error   string
	Window  *liveMessagePage
}

func liveChatLocationFor(a *App) *ui.Signal[liveChatLocation] {
	return a.Local("live.chat.location", func() any { return ui.NewSignal(liveChatLocation{}) }).(*ui.Signal[liveChatLocation])
}

// LocateLiveChatMessage opens a real conversation and reveals a search hit
// without scanning earlier pages or joining disjoint portions of history.
func (a *App) LocateLiveChatMessage(projectID, sessionID, messageID string) {
	lc := liveFor(a)
	if lc == nil || sessionID == "" || messageID == "" {
		return
	}
	sig := liveChatLocationFor(a)
	snap := lc.Snapshot()
	if snap.ProjectID != projectID || snap.SessionID != sessionID {
		lc.OpenSession(projectID, sessionID)
	}
	next := liveChatLocation{Scope: liveScopeKey(projectID, sessionID), ID: messageID, Seq: sig.Peek().Seq + 1}
	a.GoTo(1)
	if snap.ProjectID == projectID && snap.SessionID == sessionID && slices.ContainsFunc(snap.Messages, func(m liveMessage) bool {
		return m.ID == messageID && !m.Hidden
	}) {
		sig.Set(next)
		return
	}
	lc.mu.Lock()
	supported := lc.status.Connected && lc.contractNewest && liveHistoryAccepts(lc.contract, "anchorId")
	lc.mu.Unlock()
	if !supported {
		next.Error = "暂时无法定位这条消息"
		sig.Set(next)
		return
	}
	next.Loading = true
	sig.Set(next)
	loadLiveChatLocation(lc, sig, next, projectID, sessionID, nil)
}

func loadLiveChatLocation(lc *liveClient, sig *ui.Signal[liveChatLocation], location liveChatLocation, project, session string, after *int64) {
	anchor := location.ID
	if after != nil {
		anchor = ""
	}
	go func() {
		page, err := lc.readMessagePage(project, session, true, after, anchor)
		if err == nil && anchor != "" && (len(page.Items) == 0 || page.Items[len(page.Items)-1].ID != anchor) {
			err = errors.New("未找到原消息")
		}
		lc.dispatchUI(func() {
			if sig.Peek() != location || lc.ProjectID() != project || lc.SessionID() != session {
				return
			}
			location.Loading = false
			if err != nil {
				location.Error = "暂时无法读取这段历史"
			} else {
				location.Error = ""
				if location.Window != nil {
					page.Items = mergeLiveMessages(page.Items, location.Window.Items)
				}
				location.Window = &page
				for _, m := range page.Items {
					for _, id := range m.Attachments {
						lc.EnsureAttachmentMetadata(session, id)
					}
				}
			}
			sig.Set(location)
		})
	}()
}
