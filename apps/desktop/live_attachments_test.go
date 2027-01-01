package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

type fakeLive226Transport struct {
	mu           sync.Mutex
	calls        []string
	keys         []string
	contractJSON json.RawMessage
	runtimeCaps  *liveAttachmentRuntimeLimits
	attachments  map[string]struct {
		file liveAttachmentFile
		data string
	}
	messages     []liveMessage
	drafts       map[string]liveDraft
	sessions     []liveSession
	msgPageSize  int
	sessPageSize int
	failSendErr  error
	nextAttSeq   int
	nextMsgSeq   int
}

func newFakeLive226Transport() *fakeLive226Transport {
	return &fakeLive226Transport{
		contractJSON: json.RawMessage(`{
			"version": 1,
			"methods": {
				"service.status": {},
				"session.list": {},
				"session.topic": {},
				"session.edit": {},
				"message.list": {},
				"message.get": {},
				"message.send": {},
				"message.stop": {},
				"message.recover": {},
				"message.hide": {},
				"draft.get": {},
				"draft.save": {},
				"attachment.put": {},
				"attachment.get": {},
				"events.read": {}
			}
		}`),
		attachments: map[string]struct {
			file liveAttachmentFile
			data string
		}{},
		drafts: map[string]liveDraft{},
		sessions: []liveSession{
			{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
		},
		msgPageSize:  liveMessagePageSize,
		sessPageSize: liveSessionPageSize,
	}
}

func (f *fakeLive226Transport) Contract(context.Context) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.contractJSON, nil
}

func (f *fakeLive226Transport) Call(_ context.Context, method, project string, params any, key string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	if key != "" {
		f.keys = append(f.keys, key)
	}
	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

	encodeOut := func(v any) error {
		if out == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		if rawPtr, ok := out.(*json.RawMessage); ok {
			*rawPtr = b
			return nil
		}
		return json.Unmarshal(b, out)
	}

	switch method {
	case "service.status":
		return encodeOut(map[string]any{
			"available": f.runtimeCaps != nil,
			"reason":    "test",
			"workspace": false,
			"cursor":    1,
			"attachments": map[string]any{
				"storage": map[string]any{
					"maxFiles":      20,
					"maxFileBytes":  4194304,
					"maxTotalBytes": 4194304,
				},
				"runtime": f.runtimeCaps,
			},
		})
	case "session.list":
		after := 0
		if v, ok := p["after"].(float64); ok {
			after = int(v)
		}
		limit := f.sessPageSize
		if v, ok := p["limit"].(float64); ok && int(v) > 0 && int(v) < limit {
			limit = int(v)
		}
		if after >= len(f.sessions) {
			return encodeOut(map[string]any{"items": []liveSession{}, "next": nil})
		}
		end := after + limit
		var next *int64
		if end < len(f.sessions) {
			n := int64(end)
			next = &n
		} else {
			end = len(f.sessions)
		}
		return encodeOut(map[string]any{"items": f.sessions[after:end], "next": next})
	case "session.topic":
		title, _ := p["title"].(string)
		s := liveSession{
			ID:       fmt.Sprintf("topic-%d", len(f.sessions)+1),
			Title:    title,
			Role:     "topic",
			Revision: 1,
		}
		f.sessions = append(f.sessions, s)
		return encodeOut(s)
	case "session.edit":
		id, _ := p["id"].(string)
		for i := range f.sessions {
			if f.sessions[i].ID == id {
				if title, ok := p["title"].(string); ok {
					f.sessions[i].Title = title
				}
				if arch, ok := p["archived"].(bool); ok {
					f.sessions[i].Archived = arch
				}
				f.sessions[i].Revision++
				return encodeOut(f.sessions[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
	case "attachment.put":
		f.nextAttSeq++
		id := fmt.Sprintf("att-%d", f.nextAttSeq)
		sid, _ := p["sessionId"].(string)
		name, _ := p["name"].(string)
		mime, _ := p["mime"].(string)
		data, _ := p["data"].(string)
		raw, _ := base64.StdEncoding.DecodeString(data)
		file := liveAttachmentFile{
			ID:        id,
			Revision:  1,
			SessionID: sid,
			Name:      name,
			Mime:      mime,
			Size:      int64(len(raw)),
		}
		if project != "" {
			file.ProjectID = &project
		}
		f.attachments[id] = struct {
			file liveAttachmentFile
			data string
		}{file: file, data: data}
		return encodeOut(file)
	case "attachment.get":
		id, _ := p["id"].(string)
		sid, _ := p["sessionId"].(string)
		entry, ok := f.attachments[id]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
		}
		if entry.file.SessionID != sid {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "forbidden"}
		}
		return encodeOut(map[string]any{"file": entry.file, "data": entry.data})
	case "draft.get":
		sid, _ := p["sessionId"].(string)
		if d, ok := f.drafts[sid]; ok {
			return encodeOut(d)
		}
		return encodeOut(nil)
	case "draft.save":
		sid, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		var atts []string
		if rawAtts, ok := p["attachments"].([]any); ok {
			for _, a := range rawAtts {
				if s, ok := a.(string); ok {
					atts = append(atts, s)
				}
			}
		}
		d := f.drafts[sid]
		d.ID = sid
		d.SessionID = sid
		d.Text = text
		d.Attachments = atts
		d.Revision++
		f.drafts[sid] = d
		return encodeOut(d)
	case "message.list":
		sid, _ := p["sessionId"].(string)
		after := 0
		if v, ok := p["after"].(float64); ok {
			after = int(v)
		}
		limit := f.msgPageSize
		if v, ok := p["limit"].(float64); ok && int(v) > 0 && int(v) < limit {
			limit = int(v)
		}
		var visible []liveMessage
		for _, m := range f.messages {
			if m.SessionID == sid && !m.Hidden {
				visible = append(visible, m)
			}
		}
		if newest, _ := p["newest"].(bool); newest {
			end := len(visible)
			if anchor, _ := p["anchorId"].(string); anchor != "" {
				end = slices.IndexFunc(visible, func(m liveMessage) bool { return m.ID == anchor }) + 1
				if end == 0 {
					return &miosvc.Error{Code: "NOT_FOUND", Message: "missing anchor"}
				}
			} else if after > 0 {
				end = min(end, after-1)
			}
			start := max(0, end-limit)
			var next *int64
			if start > 0 {
				cursor := int64(start + 1)
				next = &cursor
			}
			page := slices.Clone(visible[start:end])
			slices.Reverse(page)
			return encodeOut(map[string]any{"items": page, "next": next})
		}
		if after >= len(visible) {
			return encodeOut(map[string]any{"items": []liveMessage{}, "next": nil})
		}
		end := after + limit
		var next *int64
		if end < len(visible) {
			n := int64(end)
			next = &n
		} else {
			end = len(visible)
		}
		return encodeOut(map[string]any{"items": visible[after:end], "next": next})
	case "message.get":
		id, _ := p["id"].(string)
		for _, m := range f.messages {
			if m.ID == id && !m.Hidden {
				return encodeOut(m)
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
	case "message.send":
		if f.failSendErr != nil {
			return f.failSendErr
		}
		sid, _ := p["sessionId"].(string)
		text, _ := p["text"].(string)
		var atts []string
		if rawAtts, ok := p["attachments"].([]any); ok {
			for _, a := range rawAtts {
				if s, ok := a.(string); ok {
					atts = append(atts, s)
				}
			}
		}
		f.nextMsgSeq++
		m := liveMessage{
			ID:          fmt.Sprintf("msg-%d", f.nextMsgSeq),
			Revision:    1,
			CreatedAt:   int64(f.nextMsgSeq * 10),
			SessionID:   sid,
			Role:        "owner",
			Text:        text,
			Attachments: atts,
			State:       "queued",
		}
		f.messages = append(f.messages, m)
		if d, ok := f.drafts[sid]; ok {
			d.Text = ""
			d.Attachments = nil
			d.Revision++
			f.drafts[sid] = d
		}
		return encodeOut(m)
	case "message.stop":
		id, _ := p["id"].(string)
		for i := range f.messages {
			if f.messages[i].ID == id {
				f.messages[i].State = "stopped"
				f.messages[i].Revision++
				return encodeOut(f.messages[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
	case "message.hide":
		id, _ := p["id"].(string)
		hidden, _ := p["hidden"].(bool)
		for i := range f.messages {
			if f.messages[i].ID == id {
				f.messages[i].Hidden = hidden
				f.messages[i].Revision++
				return encodeOut(f.messages[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "not found"}
	case "events.read":
		return encodeOut(map[string]any{"items": []json.RawMessage{}})
	}
	return nil
}

func (f *fakeLive226Transport) Events(ctx context.Context, _ int64, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeLive226Transport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeLive226Transport) Close() error { return nil }

func waitUntil226(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	dl := time.Now().Add(3 * time.Second)
	for time.Now().Before(dl) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestLiveAttachmentsUploadRetrieveDownloadAndLimits(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	ft.runtimeCaps = &liveAttachmentRuntimeLimits{
		MimeTypes:       []string{"text/plain", "text/markdown", "text/csv", "application/json"},
		MaxItems:        2,
		MaxBytesPerItem: 100,
		MaxBytesTotal:   120,
		MaxLinesPerItem: 20,
		MaxNameLength:   64,
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.Refresh()
	waitUntil226(t, "connected", func() bool { return lc.Snapshot().Status.Connected })

	// 1. Model limit rejection: unsupported mime preserves draft text.
	lc.UpdateDraftText("保留草稿文本")
	var gotErr error
	lc.UploadAttachment("bad.pdf", "application/pdf", []byte("pdf"), func(_ liveAttachmentFile, err error) {
		gotErr = err
	})
	if gotErr == nil {
		t.Fatal("expected runtime mime limit error")
	}
	if snap := lc.Snapshot(); snap.DraftText != "保留草稿文本" || snap.AttachmentError == "" {
		t.Fatalf("expected preserved draft and attachmentError, got %+v", snap)
	}

	// 2. Valid upload -> attached to draft & saved.
	var uploaded liveAttachmentFile
	lc.UploadAttachment("note.txt", "text/plain", []byte("hello attachment"), func(f liveAttachmentFile, err error) {
		if err != nil {
			t.Fatalf("upload failed: %v", err)
		}
		uploaded = f
	})
	waitUntil226(t, "draft attachment saved", func() bool {
		snap := lc.Snapshot()
		return len(snap.DraftAttachments) == 1 && !snap.UploadInFlight
	})

	// 3. Total budget limit: 2nd file > 120/2=60 bytes must be rejected, preserving 1st attachment & text.
	lc.UploadAttachment("big.txt", "text/plain", make([]byte, 70), func(_ liveAttachmentFile, err error) {
		gotErr = err
	})
	if gotErr == nil {
		t.Fatal("expected per-item budget error for 2nd attachment")
	}
	if snap := lc.Snapshot(); len(snap.DraftAttachments) != 1 || snap.DraftText != "保留草稿文本" {
		t.Fatalf("expected first attachment and draft text preserved, got %+v", snap)
	}

	// 4. Send with attachment, then download to authorized temp path.
	lc.SendMessage("带附件发送")
	waitUntil226(t, "message sent with attachment", func() bool {
		snap := lc.Snapshot()
		return len(snap.Messages) == 1 && len(snap.Messages[0].Attachments) == 1 && len(snap.DraftAttachments) == 0
	})

	destDir := t.TempDir()
	destPath := filepath.Join(destDir, "downloaded-note.txt")
	origSave := liveSaveAttachmentPath
	liveSaveAttachmentPath = func(string) (string, error) { return destPath, nil }
	defer func() { liveSaveAttachmentPath = origSave }()

	liveDownloadAttachmentAsync(lc, "main", uploaded.ID)
	waitUntil226(t, "downloaded file written", func() bool {
		b, err := os.ReadFile(destPath)
		return err == nil && string(b) == "hello attachment"
	})
}

func TestLiveMessageHideRestoreAndPersist(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	ft.messages = []liveMessage{
		{ID: "m1", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "owner", Text: "第一条", State: "completed"},
		{ID: "m2", Revision: 1, CreatedAt: 20, SessionID: "main", Role: "assistant", Text: "第二条回复", State: "completed"},
	}
	clientDir := t.TempDir()
	lc := attachLiveClient(a, ft, clientDir)
	lc.Refresh()
	waitUntil226(t, "messages loaded", func() bool { return len(lc.Snapshot().Messages) == 2 })

	// Hide m2.
	lc.HideMessage("m2", 1, true)
	waitUntil226(t, "m2 hidden", func() bool {
		snap := lc.Snapshot()
		return len(snap.HiddenMessages) == 1 && snap.LastHiddenID == "m2"
	})

	// Close & reopen in new clientDir instance -> hidden message list persists for restore.
	_ = lc.Close()
	a2 := NewApp()
	lc2 := attachLiveClient(a2, ft, clientDir)
	defer lc2.Close()
	lc2.Refresh()
	waitUntil226(t, "m1 loaded and m2 still in hidden list", func() bool {
		snap := lc2.Snapshot()
		return len(snap.Messages) == 1 && len(snap.HiddenMessages) == 1
	})

	// Restore m2.
	hm := lc2.Snapshot().HiddenMessages[0]
	lc2.HideMessage(hm.ID, hm.Revision, false)
	waitUntil226(t, "m2 restored", func() bool {
		snap := lc2.Snapshot()
		return len(snap.HiddenMessages) == 0 && len(snap.Messages) == 2
	})
}

func TestLivePaginatedHistoryAndMissingCapabilities(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	ft.msgPageSize = 2
	ft.sessPageSize = 2
	ft.messages = []liveMessage{
		{ID: "m1", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "owner", Text: "1", State: "completed"},
		{ID: "m2", Revision: 1, CreatedAt: 20, SessionID: "main", Role: "assistant", Text: "2", State: "completed"},
		{ID: "m3", Revision: 1, CreatedAt: 30, SessionID: "main", Role: "owner", Text: "3", State: "completed"},
	}
	ft.sessions = []liveSession{
		{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
		{ID: "t1", Title: "专题一", Role: "topic", Revision: 1},
		{ID: "t2", Title: "专题二", Role: "topic", Revision: 1},
	}

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.Refresh()
	waitUntil226(t, "first pages loaded", func() bool {
		snap := lc.Snapshot()
		return len(snap.Messages) == 2 && snap.HasMoreMessages && len(snap.Sessions) == 2 && snap.HasMoreSessions
	})

	lc.LoadMoreMessages()
	lc.LoadMoreSessions()
	waitUntil226(t, "second pages loaded", func() bool {
		snap := lc.Snapshot()
		return len(snap.Messages) == 3 && !snap.HasMoreMessages && len(snap.Sessions) == 3 && !snap.HasMoreSessions
	})

	// Missing capability contract preserves draft text & attachments.
	ft.mu.Lock()
	ft.contractJSON = json.RawMessage(`{"version":1,"methods":{"service.status":{},"session.list":{},"message.list":{},"draft.get":{},"draft.save":{}}}`)
	ft.mu.Unlock()
	lc.Refresh()
	waitUntil226(t, "restricted contract loaded", func() bool { return !lc.HasMethod("attachment.put") })

	lc.UpdateDraftText("不能丢失的草稿")
	lc.UploadAttachment("x.txt", "text/plain", []byte("hi"), nil)
	lc.HideMessage("m1", 1, true)
	snap := lc.Snapshot()
	if snap.DraftText != "不能丢失的草稿" || snap.AttachmentError == "" || snap.SendError == "" {
		t.Fatalf("expected preserved draft and capability errors, got %+v", snap)
	}
}

// Record the actual wire payload and lose the first successful response after
// Node commits it. Recovery must exercise the service's idempotency store.
type live226LostSendReply struct {
	liveTransport
	sends chan live226WireSend
	lost  bool
}

type live226WireSend struct {
	project, key, params string
}

func (f *live226LostSendReply) Call(ctx context.Context, method, project string, params any, key string, out any) error {
	err := f.liveTransport.Call(ctx, method, project, params, key, out)
	if method != "message.send" {
		return err
	}
	b, _ := json.Marshal(params)
	f.sends <- live226WireSend{project, key, string(b)}
	if err == nil && !f.lost {
		f.lost = true
		return errors.New("synthetic lost response after commit")
	}
	return err
}

func TestLive226WithRealNodeService(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("real node service cli.mjs not present: %v", err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}

	dataDir := t.TempDir()
	clientDir := t.TempDir()
	var tokBytes [32]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes[:])

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "node", cliPath, dataDir)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start cli.mjs: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	port := 0
	scanner := bufio.NewScanner(stdout)
	portCh := make(chan int, 1)
	go func() {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Mio 127.0.0.1:") {
				pStr := strings.TrimPrefix(line, "Mio 127.0.0.1:")
				if p, err := strconv.Atoi(strings.TrimSpace(pStr)); err == nil {
					portCh <- p
					return
				}
			}
		}
	}()
	select {
	case port = <-portCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for cli.mjs port")
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	a := NewApp()
	transport := &live226LostSendReply{liveTransport: client, sends: make(chan live226WireSend, 4)}
	lc := attachLiveClient(a, transport, clientDir)
	defer lc.Close()
	lc.Refresh()

	waitUntil226(t, "node connected", func() bool {
		s := lc.Snapshot()
		return s.Status.Connected && s.Status.ContractLoaded && s.Status.Attachments != nil
	})

	upload := func(name, content string) liveAttachmentFile {
		t.Helper()
		reply := make(chan liveAttachmentFile, 1)
		lc.UploadAttachment(name, "text/plain", []byte(content), func(f liveAttachmentFile, _ error) { reply <- f })
		select {
		case file := <-reply:
			if file.ID == "" {
				t.Fatal("upload failed")
			}
			return file
		case <-ctx.Done():
			t.Fatal("attachment upload timed out")
			return liveAttachmentFile{}
		}
	}
	att := upload("original.txt", "合成附件内容")
	originalText := "  sample message  "
	lc.UpdateDraftText(originalText)
	lc.SendMessage(originalText)
	waitUntil226(t, "original response lost", func() bool {
		s := lc.Snapshot()
		return s.PendingSend != nil && !s.SendInFlight && s.SendError != ""
	})
	first := <-transport.sends
	waitUntil226(t, "consumed server draft version read", func() bool {
		lc.mu.Lock()
		defer lc.mu.Unlock()
		return lc.pendingSend != nil && lc.draftRevision > lc.pendingSend.DraftRevision
	})

	// Reuse the same visible text while switching attachments. Persist the new
	// draft so replays that rebase the version or rewrite the draft are caught.
	lc.RemoveDraftAttachment(att.ID)
	newAtt := upload("replacement.txt", "second sample")
	lc.UpdateDraftText(originalText)
	readDraft := func() liveDraft {
		t.Helper()
		var draft liveDraft
		if err := client.Call(ctx, "draft.get", "", map[string]string{"sessionId": "main"}, "", &draft); err != nil {
			t.Fatal(err)
		}
		return draft
	}
	waitUntil226(t, "replacement draft saved", func() bool {
		draft := readDraft()
		return draft.Text == originalText && slices.Equal(draft.Attachments, []string{newAtt.ID})
	})
	replacementRev := readDraft().Revision
	lc.SendMessage(originalText)
	if s := lc.Snapshot(); s.SendInFlight || s.PendingSend == nil || s.PendingSend.Key != first.key || !strings.Contains(s.SendError, "请先重试原发送") {
		t.Fatal("a normal send with altered attachments did not protect the original request")
	}
	lc.RetryPendingSend()
	waitUntil226(t, "original replay reconciled", func() bool {
		s := lc.Snapshot()
		return len(s.Messages) == 1 && s.PendingSend == nil && !s.SendInFlight && s.SendError == ""
	})
	if replay := <-transport.sends; replay != first {
		t.Fatal("retry did not replay the original scoped request and key")
	}
	var ledger struct {
		Items []liveMessage `json:"items"`
	}
	if err := client.Call(ctx, "message.list", "", map[string]string{"sessionId": "main"}, "", &ledger); err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Text != originalText || !slices.Equal(ledger.Items[0].Attachments, []string{att.ID}) {
		t.Fatal("service history does not contain exactly the original message")
	}
	if draft := readDraft(); draft.Revision != replacementRev || draft.Text != originalText || !slices.Equal(draft.Attachments, []string{newAtt.ID}) {
		t.Fatal("retry modified the replacement server draft")
	}
	if s := lc.Snapshot(); s.DraftText != originalText || !slices.Equal(s.DraftAttachments, []string{newAtt.ID}) {
		t.Fatal("retry modified the replacement local draft")
	}

	// Fetch bytes via attachment.get.
	var gotBytes []byte
	lc.FetchAttachmentBytes("main", att.ID, func(_ liveAttachmentFile, b []byte, e error) {
		if e == nil {
			gotBytes = b
		}
	})
	waitUntil226(t, "real node attachment.get", func() bool {
		return string(gotBytes) == "合成附件内容"
	})

	// Stop -> Hide -> Restore.
	m := lc.Snapshot().Messages[0]
	lc.StopMessage(m.ID, m.Revision)
	waitUntil226(t, "real node message stopped", func() bool {
		return lc.Snapshot().Messages[0].State == "stopped"
	})
	m = lc.Snapshot().Messages[0]
	lc.RestoreMessageToDraft(m)
	if s := lc.Snapshot(); !strings.Contains(s.SendError, "当前草稿已有内容") || !slices.Equal(s.DraftAttachments, []string{newAtt.ID}) {
		t.Fatal("restore did not protect the replacement draft")
	}
	if draft := readDraft(); draft.Revision != replacementRev || !slices.Equal(draft.Attachments, []string{newAtt.ID}) {
		t.Fatal("restore overwrote the service draft")
	}
	lc.HideMessage(m.ID, m.Revision, true)
	waitUntil226(t, "real node message hidden", func() bool {
		return len(lc.Snapshot().HiddenMessages) == 1
	})
	hm := lc.Snapshot().HiddenMessages[0]
	lc.HideMessage(hm.ID, hm.Revision, false)
	waitUntil226(t, "real node message restored", func() bool {
		return len(lc.Snapshot().HiddenMessages) == 0 && !lc.Snapshot().Messages[0].Hidden
	})

	// Create topic & edit topic via liveClient.
	lc.CreateTopic("专题三", nil)
	waitUntil226(t, "real node topic created & opened", func() bool {
		return lc.Snapshot().SessionID != "main"
	})
}

func TestLiveCapture226(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_226"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_226=<path.png> to write the issue #226 screenshot")
	}

	a := NewApp()
	ft := newFakeLive226Transport()
	ft.runtimeCaps = &liveAttachmentRuntimeLimits{
		MimeTypes:       []string{"text/plain", "text/markdown", "text/csv", "application/json"},
		MaxItems:        20,
		MaxBytesPerItem: 51200,
		MaxBytesTotal:   204800,
		MaxLinesPerItem: 2000,
		MaxNameLength:   128,
	}
	ft.attachments["att-1"] = struct {
		file liveAttachmentFile
		data string
	}{
		file: liveAttachmentFile{ID: "att-1", SessionID: "main", Name: "release-notes.md", Mime: "text/markdown", Size: 2048},
		data: base64.StdEncoding.EncodeToString([]byte("# Notes")),
	}
	ft.attachments["att-2"] = struct {
		file liveAttachmentFile
		data string
	}{
		file: liveAttachmentFile{ID: "att-2", SessionID: "main", Name: "draft-plan.txt", Mime: "text/plain", Size: 512},
		data: base64.StdEncoding.EncodeToString([]byte("plan")),
	}
	ft.messages = []liveMessage{
		{ID: "m1", Revision: 1, CreatedAt: 10, SessionID: "main", Role: "owner", Text: "请核对本期桌面端附件与消息操作清单", Attachments: []string{"att-1"}, State: "completed"},
		{ID: "m2", Revision: 1, CreatedAt: 20, SessionID: "main", Role: "assistant", Text: "已核对当前会话的 `attachment.put` / `attachment.get`、`message.hide` 隐藏与还原，以及 `message.list` / `session.list` 分页加载。", State: "completed"},
		{ID: "m3", Revision: 2, CreatedAt: 30, SessionID: "main", Role: "owner", Text: "已隐藏的历史记录示例", State: "completed", Hidden: true},
	}
	ft.drafts["main"] = liveDraft{
		ID:          "main",
		SessionID:   "main",
		Revision:    2,
		Text:        "继续补充下一轮回归用例",
		Attachments: []string{"att-2"},
	}
	ft.sessions = []liveSession{
		{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
		{ID: "t1", Title: "附件与隐藏操作联调", Role: "topic", Revision: 1},
		{ID: "t2", Title: "分页历史验证", Role: "topic", Revision: 1},
	}
	ft.sessPageSize = 2

	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.mu.Lock()
	lc.hiddenByScope[liveScopeKey("", "main")] = []liveMessage{ft.messages[2]}
	lc.lastHiddenID = "m3"
	lc.mu.Unlock()

	drain := setupLiveTestPost(lc)
	lc.Refresh()
	waitUntil226(t, "capture state ready", func() bool {
		drain()
		s := lc.Snapshot()
		return s.Status.Connected && len(s.Messages) == 2 && len(s.DraftAttachments) == 1
	})

	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestLive226And233RestartScopeAttachmentIsolation(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	ft.sessions = []liveSession{
		{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
	}
	clientDir := t.TempDir()
	lc := attachLiveClient(a, ft, clientDir)
	lc.Refresh()
	waitUntil226(t, "connected", func() bool { return lc.Snapshot().Status.Connected })

	// 1. Main session draft text + attachment.
	lc.UpdateDraftText("主聊草稿")
	lc.UploadAttachment("main.txt", "text/plain", []byte("main-body"), nil)
	waitUntil226(t, "main attachment uploaded", func() bool {
		return len(lc.Snapshot().DraftAttachments) == 1
	})
	mainAttID := lc.Snapshot().DraftAttachments[0]

	// 2. Switch to project session, set different draft text + attachment.
	projID := "proj-233"
	projSessID := "sess-233"
	lc.OpenSession(projID, projSessID)
	lc.UpdateDraftText("项目草稿")
	lc.UploadAttachment("proj.txt", "text/plain", []byte("proj-body"), nil)
	waitUntil226(t, "proj attachment uploaded", func() bool {
		s := lc.Snapshot()
		return s.ProjectID == projID && s.SessionID == projSessID && len(s.DraftAttachments) == 1
	})
	projAttID := lc.Snapshot().DraftAttachments[0]
	if projAttID == mainAttID {
		t.Fatalf("expected distinct attachment IDs, got %q", projAttID)
	}

	// 3. Switch back to top Mio ("", "main") and verify isolation before restart.
	lc.OpenSession("", "main")
	waitUntil226(t, "switched back to main", func() bool {
		s := lc.Snapshot()
		return s.ProjectID == "" && s.SessionID == "main" && s.DraftText == "主聊草稿" && len(s.DraftAttachments) == 1
	})
	if got := lc.Snapshot().DraftAttachments[0]; got != mainAttID {
		t.Fatalf("expected main attachment %q, got %q", mainAttID, got)
	}

	// 4. Restart liveClient in same clientDir and verify main vs project drafts/attachments stay isolated.
	_ = lc.Close()
	a2 := NewApp()
	lc2 := attachLiveClient(a2, ft, clientDir)
	defer lc2.Close()
	lc2.Refresh()
	waitUntil226(t, "restored main after restart", func() bool {
		s := lc2.Snapshot()
		return s.Status.Connected && s.ProjectID == "" && s.SessionID == "main" && s.DraftText == "主聊草稿" && len(s.DraftAttachments) == 1
	})
	if got := lc2.Snapshot().DraftAttachments[0]; got != mainAttID {
		t.Fatalf("after restart expected main attachment %q, got %q", mainAttID, got)
	}

	lc2.OpenSession(projID, projSessID)
	waitUntil226(t, "restored project after restart", func() bool {
		s := lc2.Snapshot()
		return s.ProjectID == projID && s.SessionID == projSessID && s.DraftText == "项目草稿" && len(s.DraftAttachments) == 1
	})
	if got := lc2.Snapshot().DraftAttachments[0]; got != projAttID {
		t.Fatalf("after restart expected proj attachment %q, got %q", projAttID, got)
	}
}

func TestLiveRapidSendWithLeadingTrailingSpacesAndDraftFlushRace(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	lc.Refresh()
	waitUntil226(t, "connected", func() bool { return lc.Snapshot().Status.Connected })

	// Upload an attachment, then immediately update draft with leading/trailing spaces
	// and fire SendMessage while racing syncMissedEvents/flushSpecificDraft.
	lc.UploadAttachment("race.txt", "text/plain", []byte("race"), nil)
	waitUntil226(t, "attachment uploaded", func() bool { return len(lc.Snapshot().DraftAttachments) == 1 })

	rapidText := "  第一条秒发消息  "
	lc.UpdateDraftText(rapidText)
	lc.SendMessage(rapidText)
	// Simulate concurrent syncMissedEvents / flushSpecificDraft trying to flush during SendMessage.
	lc.flushSpecificDraft("", "main", rapidText, lc.Snapshot().DraftAttachments, 0)
	lc.flushDraft("", "main")

	waitUntil226(t, "rapid send queued without conflict", func() bool {
		s := lc.Snapshot()
		return len(s.Messages) == 1 && !s.SendInFlight
	})
	snap := lc.Snapshot()
	if snap.SendError != "" {
		t.Fatalf("unexpected sendError: %s", snap.SendError)
	}
	if snap.Messages[0].Text != rapidText {
		t.Fatalf("expected exact text %q, got %q", rapidText, snap.Messages[0].Text)
	}
	if len(snap.Messages[0].Attachments) != 1 {
		t.Fatalf("expected 1 attachment on sent message, got %v", snap.Messages[0].Attachments)
	}
}

func TestLiveRestoreDraftProtectsTextAndAttachmentOnlyInput(t *testing.T) {
	a := NewApp()
	ft := newFakeLive226Transport()
	old := liveMessage{ID: "m1", Revision: 2, SessionID: "main", Role: "owner", Text: "sample to restore", State: "stopped", Attachments: []string{"original"}}
	ft.attachments["original"] = struct {
		file liveAttachmentFile
		data string
	}{liveAttachmentFile{ID: "original", SessionID: "main", Name: "original.txt", Mime: "text/plain", Size: 6}, "c2FtcGxl"}
	ft.messages = []liveMessage{old}
	ft.drafts["main"] = liveDraft{ID: "main", Revision: 8, Text: "sample draft"}
	lc := attachLiveClient(a, ft, t.TempDir())
	tt := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		a.View()
	}, 1440, 900)
	defer func() { _ = lc.Close(); tt.Close() }()
	waitUI := func(desc string, cond func() bool) {
		t.Helper()
		waitUntil226(t, desc, func() bool { tt.Frame(); return cond() })
	}
	clickRestore := func() {
		t.Helper()
		if err := tt.Click("恢复到草稿"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	readDraft := func() liveDraft {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.drafts["main"]
	}
	lc.Refresh()
	waitUI("saved draft and original attachment", func() bool {
		s := lc.Snapshot()
		return s.DraftText == "sample draft" && s.AttachmentsByID["original"].Name == "original.txt"
	})
	clickRestore()
	if s := lc.Snapshot(); s.DraftText != "sample draft" || !strings.Contains(s.SendError, "当前草稿已有内容") || readDraft().Revision != 8 {
		t.Fatal("restore mutated a nonempty text draft")
	}
	if out := os.Getenv("MIO_CAPTURE_226_RESTORE"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("capture: %v %v", err, closeErr)
		}
	}

	lc.UpdateDraftText("")
	lc.UploadAttachment("current.txt", "text/plain", []byte("sample"), nil)
	waitUI("saved attachment-only draft", func() bool { return len(readDraft().Attachments) == 1 })
	before := readDraft()
	clickRestore()
	if s := lc.Snapshot(); s.DraftText != "" || !slices.Equal(s.DraftAttachments, before.Attachments) || readDraft().Revision != before.Revision {
		t.Fatal("restore mutated an attachment-only draft")
	}

	lc.RemoveDraftAttachment(before.Attachments[0])
	waitUI("empty saved draft", func() bool { return len(readDraft().Attachments) == 0 })
	clickRestore()
	waitUI("restored draft persisted", func() bool {
		d := readDraft()
		return d.Text == old.Text && slices.Equal(d.Attachments, old.Attachments)
	})
	field := a.locals["live.draft.sig"].(*ui.Signal[string])
	if field.Peek() != old.Text {
		t.Fatal("restored draft not shown in the native input")
	}
}

func TestLiveUploadRejectsFileChosenForPreviousSession(t *testing.T) {
	ft := newFakeLive226Transport()
	lc := attachLiveClient(NewApp(), ft, t.TempDir())
	defer lc.Close()
	lc.Refresh()
	waitUntil226(t, "client ready", func() bool { return lc.Snapshot().Status.ContractLoaded })
	oldScope := liveScopeKey(lc.ProjectID(), lc.SessionID())
	lc.OpenSession("project-b", "topic-b")
	lc.UpdateDraftText("sample in new conversation")
	lc.uploadAttachment(oldScope, "old.txt", "text/plain", []byte("sample"), nil)
	s := lc.Snapshot()
	if s.DraftText != "sample in new conversation" || len(s.DraftAttachments) != 0 || !strings.Contains(s.AttachmentError, "会话已切换") {
		t.Fatal("file picker result changed the new conversation's draft")
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if slices.Contains(ft.calls, "attachment.put") {
		t.Fatal("stale picker result reached attachment.put")
	}
}
