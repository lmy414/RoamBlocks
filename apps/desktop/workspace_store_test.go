package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
)

// wsTestAttachOn 挂载真实文件存储，并在测试收尾时取消未完成的去抖定时器。
// t.TempDir 的清理在挂载前登记，按 t.Cleanup 的 LIFO 顺序先执行 stopTimer，
// 避免临时目录回收后延迟回调又写盘重建目录（#204）。测试断言仍可自己 Flush。
func wsTestAttachOn(t *testing.T, a *App, path string) *WorkspaceStore {
	t.Helper()
	st := attachWorkspaceStore(a, path)
	if st != nil {
		t.Cleanup(st.stopTimer)
	}
	return st
}

func wsTestAttach(t *testing.T, path string) (*App, *WorkspaceStore) {
	t.Helper()
	a := NewApp()
	st := wsTestAttachOn(t, a, path)
	if st == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	return a, st
}

func wsTestReadBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace file: %v", err)
	}
	return data
}

func wsTestReadDoc(t *testing.T, path string) workspaceDocument {
	t.Helper()
	var doc workspaceDocument
	if err := json.Unmarshal(wsTestReadBytes(t, path), &doc); err != nil {
		t.Fatalf("decode workspace file: %v", err)
	}
	return doc
}

// wsTestFileDraft reads the real workspace file and returns the mio-main draft.
func wsTestFileDraft(t *testing.T, path string) string {
	t.Helper()
	doc := wsTestReadDoc(t, path)
	fresh := newDemo()
	if err := json.Unmarshal(doc.Demo.State, fresh); err != nil {
		t.Fatalf("decode demo state: %v", err)
	}
	return fresh.Draft(SessionMioMain)
}

func wsTestWriteDoc(t *testing.T, path string, mutate func(*Demo)) []byte {
	t.Helper()
	a, st := wsTestAttach(t, path)
	_ = a
	if err := st.Flush(); err != nil {
		t.Fatalf("flush baseline: %v", err)
	}
	doc := wsTestReadDoc(t, path)
	fresh := newDemo()
	if err := json.Unmarshal(doc.Demo.State, fresh); err != nil {
		t.Fatalf("decode baseline demo: %v", err)
	}
	mutate(fresh)
	state, err := json.Marshal(fresh)
	if err != nil {
		t.Fatalf("encode mutated demo: %v", err)
	}
	doc.Demo.State = state
	data, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatalf("encode mutated doc: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write mutated doc: %v", err)
	}
	return data
}

func TestWorkspacePathIsolationAndOverride(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config")
	if got := workspacePathFor("", true, cfg); got != "" {
		t.Errorf("isolated path = %q, want empty", got)
	}
	if got, want := workspacePathFor("", false, cfg), filepath.Join(cfg, "Mio", WorkspaceFileName); got != want {
		t.Errorf("default path = %q, want %q", got, want)
	}
	envPath := filepath.Join(t.TempDir(), "isolated.json")
	if got := workspacePathFor(envPath, false, cfg); got != envPath {
		t.Errorf("env override = %q, want %q", got, envPath)
	}
	if got := workspacePathFor(envPath, true, cfg); got != "" {
		t.Errorf("isolated must beat env override, got %q", got)
	}
	if got := workspacePathFor("  ", false, ""); got != "" {
		t.Errorf("missing config dir path = %q, want empty", got)
	}

	// In a test binary or -capture run, even an explicit MIO_DEMO_PATH is
	// ignored: screenshots and tests never read or write a workspace file.
	t.Setenv("MIO_DEMO_PATH", envPath)
	if got := workspaceDataPath(nil); got != "" {
		t.Errorf("test binary path = %q, want empty", got)
	}
	if got := workspaceDataPath([]string{"-capture", "out.png"}); got != "" {
		t.Errorf("capture path = %q, want empty", got)
	}

	// NewApp() is isolated even with MIO_DEMO_PATH set and WorkspaceStore()
	// used in memory mode: nothing reaches disk.
	a := NewApp()
	a.Demo().SetDraft(SessionMioMain, "内存草稿")
	a.Demo().SetDraft(SessionBotMain, "另一条")
	st := a.WorkspaceStore()
	if !st.Status().Memory {
		t.Fatalf("NewApp workspace store status = %+v, want memory", st.Status())
	}
	if err := st.Touch(); err != nil {
		t.Fatalf("memory touch: %v", err)
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("memory flush: %v", err)
	}
	if _, err := os.Stat(envPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("isolated app touched %s: %v", envPath, err)
	}

	// Two explicitly attached stores use separate files and never cross.
	p1 := filepath.Join(t.TempDir(), "one.json")
	p2 := filepath.Join(t.TempDir(), "two.json")
	a1, st1 := wsTestAttach(t, p1)
	a2, _ := wsTestAttach(t, p2)
	a1.Demo().SetDraft(SessionMioMain, "一号")
	if err := st1.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := a2.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("second store leaked draft %q", got)
	}
	if _, err := os.Stat(p2); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("second store wrote unexpectedly: %v", err)
	}
}

func TestWorkspaceRoundTripRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "workspace.json")
	a1, st1 := wsTestAttach(t, path)
	d := a1.Demo()

	if !d.OpenSession(SessionBotMain) {
		t.Fatal("open bot session failed")
	}
	d.SetDraft(SessionBotMain, "Bot 会话草稿：重启后还在")
	d.SetDraft(SessionMioMain, "Mio 会话草稿")
	// 用公共方法写入单独的会话模型指定，让配置与持久化一起保存。
	if err := d.SetSessionModel(SessionBotMain, "GPT-5", "低"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}
	a1.DemoChanged()
	d.SelectPane(PaneTerminal)
	d.SetBoardFilter(FilterDoing)
	d.SetBoardPage(d.BoardView().Pages)
	d.SetHistoryScope(HistoryScopeAll)
	d.SetHistoryQuery("统筹")
	if d.HistoryView().Pages < 2 {
		t.Fatalf("query fixture needs 2 pages, got %d", d.HistoryView().Pages)
	}
	if !d.SetHistoryPage(2) {
		t.Fatal("set history page 2 failed")
	}
	if !d.ResolveApproval("hot-update-14", true) {
		t.Fatal("resolve approval failed")
	}
	if !d.AddTaskNote("#12", "重启前的备注") {
		t.Fatal("add task note failed")
	}
	created := d.CreateTask("重启后仍存在的任务")
	if created == nil {
		t.Fatal("create task returned nil")
	}
	if c := d.Contact(ContactBotID); c != nil {
		c.Name = "RoamBlocks 工程 Bot · 已重启"
		a1.DemoChanged()
	}
	if !d.UndoArchive() {
		t.Fatal("undo archive failed")
	}
	if !d.OpenTask("#12") {
		t.Fatal("open task failed")
	}
	if !d.SendDraft(SessionMioMain) {
		t.Fatal("send draft failed")
	}
	r1 := d.AppendMockReply(SessionMioMain, "第一条本地回复")
	if r1 == nil {
		t.Fatal("append mock reply failed")
	}
	d.SetDraft(SessionMioMain, "Mio 发送后的新草稿")
	usedIDs := map[string]bool{}
	for _, s := range d.Sessions {
		for _, m := range s.Messages {
			usedIDs[m.ID] = true
		}
	}
	wantCreatedID := created.ID
	wantNextMin := 0
	for id := range usedIDs {
		if n, ok := parseWorkspaceMsgNumber(id); ok && n > wantNextMin {
			wantNextMin = n
		}
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	stStatus := st1.Status()
	if stStatus.Version != WorkspaceVersion || stStatus.Writes == 0 || stStatus.LastError != "" || stStatus.ReadOnly {
		t.Fatalf("status after flush = %+v", stStatus)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("workspace file missing after flush: %v", err)
	}

	// Restart: a fresh App on the same path restores every persisted field.
	a2, st2 := wsTestAttach(t, path)
	d2 := a2.Demo()
	st2Status := st2.Status()
	if !st2Status.Loaded || st2Status.Version != WorkspaceVersion || st2Status.ReadOnly || st2Status.LastError != "" {
		t.Fatalf("status after restore = %+v", st2Status)
	}
	if got := d2.Draft(SessionBotMain); got != "Bot 会话草稿：重启后还在" {
		t.Errorf("bot draft after restart = %q", got)
	}
	if got := d2.Draft(SessionMioMain); got != "Mio 发送后的新草稿" {
		t.Errorf("mio draft after restart = %q", got)
	}
	if s := d2.Session(SessionBotMain); s == nil || s.Model != "GPT-5" || s.Effort != "低" || s.PaneTab != PaneTerminal {
		t.Errorf("session fields not restored: %+v", s)
	}
	if d2.SessionID != SessionBotMain || d2.Nav != NavBoard || d2.TaskID != "#12" {
		t.Errorf("selection not restored: session=%q nav=%q task=%q", d2.SessionID, d2.Nav, d2.TaskID)
	}
	if d2.BoardFilter != FilterDoing || d2.HistoryScope != HistoryScopeAll || d2.HistoryQuery != "统筹" || d2.HistoryPage != 2 {
		t.Errorf("filters/pages not restored: board=%q history=%q/%q/%d", d2.BoardFilter, d2.HistoryScope, d2.HistoryQuery, d2.HistoryPage)
	}
	if ap := d2.Approval("hot-update-14"); ap == nil || ap.Status != ApprovalApproved {
		t.Errorf("approval status not restored: %+v", ap)
	}
	if ct := d2.Contact(ContactBotID); ct == nil || ct.Name != "RoamBlocks 工程 Bot · 已重启" {
		t.Errorf("contact name not restored: %+v", ct)
	}
	if d2.Task(wantCreatedID) == nil {
		t.Errorf("created task %q missing after restart", wantCreatedID)
	}
	if got := d2.Task("#12"); got == nil || len(got.Timeline) == 0 || got.Timeline[len(got.Timeline)-1].Text != "重启前的备注" {
		// OpenTask/SendDraft don't add task events; the last event should be the note.
		if got != nil {
			t.Logf("timeline tail = %+v", got.Timeline)
		}
		t.Errorf("task note not restored")
	}
	if d2.HistoryView().Undo != nil {
		t.Errorf("archived undo toast should stay cleared after restart")
	}
	foundArchived := false
	for _, h := range d2.History {
		if h.ID == "ha-01" {
			foundArchived = true
			break
		}
	}
	if !foundArchived {
		t.Errorf("restored history missing ha-01 from undo archive")
	}
	if len(d2.PendingApprovals()) != 1 {
		t.Errorf("pending approval count after restart = %d, want 1", len(d2.PendingApprovals()))
	}

	// Message numbering never reuses an ID after restart.
	if d2.nextMsg < wantNextMin {
		t.Errorf("nextMsg = %d, want at least %d", d2.nextMsg, wantNextMin)
	}
	d2.SetDraft(SessionMioMain, "重启后的新消息")
	if !d2.SendDraft(SessionMioMain) {
		t.Fatal("send draft after restart failed")
	}
	sess := d2.Session(SessionMioMain)
	last := sess.Messages[len(sess.Messages)-1]
	if last.ID == "" || usedIDs[last.ID] {
		t.Errorf("new message id %q duplicates a restored id", last.ID)
	}
	if !strings.HasPrefix(last.ID, "msg-") {
		t.Errorf("new message id = %q, want msg-N", last.ID)
	}
	if n, ok := parseWorkspaceMsgNumber(last.ID); !ok || n <= wantNextMin {
		t.Errorf("new message number = %d (%v), want > %d", n, ok, wantNextMin)
	}

	// Save again and verify the new message survives another restart.
	if err := st2.Flush(); err != nil {
		t.Fatal(err)
	}
	a3, st3 := wsTestAttach(t, path)
	if st3.Status().LastError != "" {
		t.Fatalf("third load error: %s", st3.Status().LastError)
	}
	sess3 := a3.Demo().Session(SessionMioMain)
	if sess3 == nil || len(sess3.Messages) == 0 || sess3.Messages[len(sess3.Messages)-1].ID != last.ID {
		t.Errorf("new message did not survive second restart")
	}
}

func TestWorkspaceInterruptedStreamDoesNotHang(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stream.json")
	a1, st1 := wsTestAttach(t, path)
	d := a1.Demo()
	if d.StartMockReply(SessionMioMain) == nil {
		t.Fatal("start mock reply failed")
	}
	if !d.AppendMockReplyChunk(SessionMioMain, "半截输出") {
		t.Fatal("append chunk failed")
	}
	if !d.Session(SessionCoord).Running {
		t.Fatal("coord seed session should start running")
	}
	if err := st1.Flush(); err != nil {
		t.Fatal(err)
	}

	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" {
		t.Fatalf("load error: %s", st2.Status().LastError)
	}
	d2 := a2.Demo()
	mio := d2.Session(SessionMioMain)
	if mio == nil || mio.Running {
		t.Fatalf("interrupted session should not stay running: %+v", mio)
	}
	var stream *Message
	for _, m := range mio.Messages {
		if m.Stopped || m.Streaming {
			stream = m
		}
	}
	if stream == nil || stream.Streaming || !stream.Stopped {
		t.Fatalf("interrupted message state wrong: %+v", stream)
	}
	if len(stream.Blocks) == 0 || stream.Blocks[0].Text != "半截输出" {
		t.Errorf("interrupted message partial text = %+v", stream.Blocks)
	}
	if coord := d2.Session(SessionCoord); coord == nil || !coord.Running {
		t.Errorf("coord default stop-button state should be preserved: %+v", coord)
	}
}

func TestWorkspaceCorruptFilePreservedAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	original := []byte("{not valid json")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	a1, st1 := wsTestAttach(t, path)
	st := st1.Status()
	if !st.ReadOnly || st.LastError == "" || st.Loaded || st.Memory {
		t.Fatalf("corrupt load status = %+v", st)
	}
	if got := a1.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("corrupt load should keep default empty draft, got %q", got)
	}
	a1.Demo().SetDraft(SessionMioMain, "不能覆盖坏文件")
	if err := st1.Touch(); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("Touch on corrupt = %v, want ErrWorkspaceReadOnly", err)
	}
	if err := st1.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("Flush on corrupt = %v, want ErrWorkspaceReadOnly", err)
	}
	if err := flushWorkspaceOnExit(a1); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("exit flush on corrupt = %v, want ErrWorkspaceReadOnly", err)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("corrupt file was overwritten: %q", got)
	}

	if err := st1.Reset(); err != nil {
		t.Fatalf("reset after corrupt: %v", err)
	}
	st = st1.Status()
	if st.ReadOnly || st.LastError != "" || st.BackupPath == "" || st.Version != WorkspaceVersion || st.Writes == 0 {
		t.Fatalf("status after corrupt reset = %+v", st)
	}
	if got := wsTestReadBytes(t, st.BackupPath); string(got) != string(original) {
		t.Errorf("backup does not hold the original corrupt bytes: %q", got)
	}
	if got := a1.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("reset should restore default demo, draft = %q", got)
	}
	doc := wsTestReadDoc(t, path)
	if doc.Version != WorkspaceVersion || doc.Demo == nil {
		t.Fatalf("reset workspace doc invalid: %+v", doc)
	}
	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" || st2.Status().ReadOnly || !st2.Status().Loaded {
		t.Fatalf("load after reset status = %+v", st2.Status())
	}
	if got := a2.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("reset defaults not loaded: %q", got)
	}

	// A second reset keeps the previous file too and picks a fresh backup name.
	prev := wsTestReadBytes(t, path)
	if err := st2.Reset(); err != nil {
		t.Fatalf("second reset: %v", err)
	}
	backup2 := st2.Status().BackupPath
	if backup2 == "" || backup2 == st.BackupPath {
		t.Fatalf("second backup path = %q (first %q)", backup2, st.BackupPath)
	}
	if got := wsTestReadBytes(t, backup2); string(got) != string(prev) {
		t.Errorf("second backup mismatch")
	}
}

func TestWorkspaceFutureAndInvalidVersionsProtected(t *testing.T) {
	cases := []struct {
		name        string
		content     string
		wantVersion int
		wantErrPart string
	}{
		{
			name:        "future version",
			content:     `{"version":99,"futureField":{"a":1},"demo":{"state":{}}}`,
			wantVersion: 99,
			wantErrPart: "future version 99",
		},
		{
			name:        "version zero",
			content:     `{"version":0,"demo":{"state":{}}}`,
			wantErrPart: "invalid version 0",
		},
		{
			name:        "missing version",
			content:     `{"demo":{"state":{}}}`,
			wantErrPart: "invalid version 0",
		},
		{
			name:        "missing demo state",
			content:     `{"version":1}`,
			wantVersion: 1,
			wantErrPart: "missing demo state",
		},
		{
			name:        "empty demo object",
			content:     `{"version":1,"demo":{"state":{}}}`,
			wantVersion: 1,
			wantErrPart: "contacts empty",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "case.json")
			original := []byte(tc.content)
			if err := os.WriteFile(path, original, 0o644); err != nil {
				t.Fatal(err)
			}
			a, st := wsTestAttach(t, path)
			s := st.Status()
			if !s.ReadOnly || s.Loaded {
				t.Fatalf("status = %+v, want read-only, not loaded", s)
			}
			if !strings.Contains(s.LastError, tc.wantErrPart) {
				t.Errorf("LastError = %q, want substring %q", s.LastError, tc.wantErrPart)
			}
			if tc.wantVersion != 0 && s.Version != tc.wantVersion {
				t.Errorf("Version = %d, want %d", s.Version, tc.wantVersion)
			}
			a.Demo().SetDraft(SessionMioMain, "不应覆盖")
			if err := st.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
				t.Errorf("Flush = %v, want ErrWorkspaceReadOnly", err)
			}
			if got := wsTestReadBytes(t, path); string(got) != string(original) {
				t.Errorf("protected file changed")
			}
			if err := st.Reset(); err != nil {
				t.Fatalf("Reset: %v", err)
			}
			if got := wsTestReadBytes(t, st.Status().BackupPath); string(got) != string(original) {
				t.Errorf("Reset backup did not preserve original")
			}
			if got := a.Demo().Draft(SessionMioMain); got != "" {
				t.Errorf("Reset did not restore defaults: draft %q", got)
			}
			if err := st.Flush(); err != nil {
				t.Errorf("Flush after Reset: %v", err)
			}
			if got := wsTestReadDoc(t, path); got.Version != WorkspaceVersion {
				t.Errorf("reset file version = %d, want %d", got.Version, WorkspaceVersion)
			}
		})
	}
}

func TestWorkspaceRejectsBrokenDemoShapes(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Demo)
		wantErr string
	}{
		{
			name: "missing contacts",
			mutate: func(d *Demo) {
				d.Contacts = nil
			},
			wantErr: "contacts empty",
		},
		{
			name: "missing sessions",
			mutate: func(d *Demo) {
				d.Sessions = nil
			},
			wantErr: "sessions empty",
		},
		{
			name: "missing tasks",
			mutate: func(d *Demo) {
				d.Tasks = nil
			},
			wantErr: "tasks empty",
		},
		{
			name: "missing required contact",
			mutate: func(d *Demo) {
				out := d.Contacts[:0]
				for _, c := range d.Contacts {
					if c.ID != ContactMioID {
						out = append(out, c)
					}
				}
				d.Contacts = out
				// Keep sessions referencing an existing contact so the missing
				// fixed contact check is what fires.
				for _, s := range d.Sessions {
					if s.ContactID == ContactMioID {
						s.ContactID = ContactBotID
					}
				}
			},
			wantErr: "missing required contact",
		},
		{
			name: "missing required session",
			mutate: func(d *Demo) {
				out := d.Sessions[:0]
				for _, s := range d.Sessions {
					if s.ID != SessionCoord {
						out = append(out, s)
					}
				}
				d.Sessions = out
			},
			wantErr: "missing required session",
		},
		{
			name: "duplicate session id",
			mutate: func(d *Demo) {
				var src *Session
				for _, s := range d.Sessions {
					if s.ID == SessionDev {
						src = s
						break
					}
				}
				d.Sessions = append(d.Sessions, src)
			},
			wantErr: "duplicate session id",
		},
		{
			name: "session missing contact",
			mutate: func(d *Demo) {
				for _, s := range d.Sessions {
					if s.ID == SessionMioMain {
						s.ContactID = "ghost-contact"
						break
					}
				}
			},
			wantErr: "missing contact",
		},
		{
			name: "duplicate contact id",
			mutate: func(d *Demo) {
				cp := *d.Contacts[1]
				d.Contacts = append(d.Contacts, &cp)
			},
			wantErr: "duplicate contact id",
		},
		{
			name: "duplicate task id",
			mutate: func(d *Demo) {
				cp := *d.Tasks[0]
				d.Tasks = append(d.Tasks, &cp)
			},
			wantErr: "duplicate task id",
		},
		{
			name: "duplicate message id",
			mutate: func(d *Demo) {
				for _, s := range d.Sessions {
					if s.ID == SessionMioMain && len(s.Messages) >= 2 {
						s.Messages[1].ID = s.Messages[0].ID
						break
					}
				}
			},
			wantErr: "duplicate message id",
		},
		{
			name: "task missing session",
			mutate: func(d *Demo) {
				d.Tasks[0].SessionID = "ghost-session"
			},
			wantErr: "missing session",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad-shape.json")
			original := wsTestWriteDoc(t, path, tc.mutate)
			a, st := wsTestAttach(t, path)
			s := st.Status()
			if !s.ReadOnly || s.Loaded {
				t.Fatalf("status = %+v, want read-only, not loaded", s)
			}
			if !strings.Contains(s.LastError, tc.wantErr) {
				t.Errorf("LastError = %q, want substring %q", s.LastError, tc.wantErr)
			}
			if got := a.Demo().Draft(SessionMioMain); got != "" {
				t.Errorf("bad shape should fall back to defaults, draft = %q", got)
			}
			if err := st.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
				t.Errorf("Flush = %v, want ErrWorkspaceReadOnly", err)
			}
			if got := wsTestReadBytes(t, path); string(got) != string(original) {
				t.Errorf("bad shape file was overwritten")
			}
		})
	}
}

type wsProbeState struct {
	Items  []string `json:"items"`
	Resets int      `json:"-"`
	Loads  int      `json:"-"`
}

func wsProbeExtension(state *wsProbeState) WorkspaceExtension {
	return WorkspaceExtension{
		Key: "probe",
		Save: func() (any, error) {
			return map[string]any{"items": append([]string(nil), state.Items...)}, nil
		},
		Load: func(raw json.RawMessage) error {
			var payload struct {
				Items []string `json:"items"`
			}
			if err := json.Unmarshal(raw, &payload); err != nil {
				return err
			}
			state.Items = payload.Items
			state.Loads++
			return nil
		},
		Reset: func() {
			state.Items = []string{"初始"}
			state.Resets++
		},
	}
}

func TestWorkspaceExtensionsMountPreserveAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ext.json")
	a1, st1 := wsTestAttach(t, path)
	probe := &wsProbeState{Items: []string{"初始"}}
	if err := a1.RegisterWorkspaceExtension(wsProbeExtension(probe)); err != nil {
		t.Fatalf("register: %v", err)
	}
	probe.Items = []string{"改动一", "改动二"}
	if err := st1.Touch(); err != nil {
		t.Fatalf("touch: %v", err)
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// Add an unregistered extension slice to verify it is preserved.
	doc := wsTestReadDoc(t, path)
	if doc.Extensions == nil {
		doc.Extensions = map[string]json.RawMessage{}
	}
	doc.Extensions["otherModule"] = json.RawMessage(`{"keep":true}`)
	rawDoc, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(rawDoc, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	// Registration after load applies the saved JSON immediately.
	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" {
		t.Fatalf("load error: %s", st2.Status().LastError)
	}
	probe2 := &wsProbeState{Items: []string{"初始"}}
	if err := a2.RegisterWorkspaceExtension(wsProbeExtension(probe2)); err != nil {
		t.Fatalf("register after load: %v", err)
	}
	if probe2.Loads != 1 || len(probe2.Items) != 2 || probe2.Items[0] != "改动一" {
		t.Fatalf("extension state not restored: %+v", probe2)
	}
	probe2.Items = append(probe2.Items, "重启后改动")
	if err := st2.Flush(); err != nil {
		t.Fatalf("flush after load: %v", err)
	}
	doc2 := wsTestReadDoc(t, path)
	var other struct {
		Keep bool `json:"keep"`
	}
	if err := json.Unmarshal(doc2.Extensions["otherModule"], &other); err != nil || !other.Keep {
		t.Errorf("unknown extension slice = %s (err %v), want preserved", doc2.Extensions["otherModule"], err)
	}
	var probeRaw struct {
		Items []string `json:"items"`
	}
	if err := json.Unmarshal(doc2.Extensions["probe"], &probeRaw); err != nil {
		t.Fatal(err)
	}
	if len(probeRaw.Items) != 3 || probeRaw.Items[2] != "重启后改动" {
		t.Errorf("probe saved items = %v", probeRaw.Items)
	}

	// Reset calls extension Reset, drops unregistered slices and writes fresh.
	if err := st2.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if probe2.Resets != 1 || len(probe2.Items) != 1 || probe2.Items[0] != "初始" {
		t.Errorf("probe after reset = %+v", probe2)
	}
	doc3 := wsTestReadDoc(t, path)
	if _, exists := doc3.Extensions["otherModule"]; exists {
		t.Errorf("reset should clear extension state, found otherModule")
	}
	var probeAfterReset struct {
		Items []string `json:"items"`
	}
	if raw, exists := doc3.Extensions["probe"]; !exists {
		t.Errorf("probe key missing after reset")
	} else if err := json.Unmarshal(raw, &probeAfterReset); err != nil || len(probeAfterReset.Items) != 1 || probeAfterReset.Items[0] != "初始" {
		t.Errorf("probe after reset file = %s (err %v)", raw, err)
	}
	a3, st3 := wsTestAttach(t, path)
	if st3.Status().LastError != "" {
		t.Fatalf("load after reset error: %s", st3.Status().LastError)
	}
	probe3 := &wsProbeState{Items: []string{"初始"}}
	if err := a3.RegisterWorkspaceExtension(wsProbeExtension(probe3)); err != nil {
		t.Fatal(err)
	}
	if len(probe3.Items) != 1 || probe3.Items[0] != "初始" {
		t.Errorf("probe after reset reload = %v", probe3.Items)
	}
}

func TestWorkspaceExtensionRegistrationPanicsAndErrors(t *testing.T) {
	a, st := wsTestAttach(t, filepath.Join(t.TempDir(), "ext-errors.json"))
	expectPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	expectPanic("empty key", func() {
		_ = a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "", Save: func() (any, error) { return nil, nil },
			Load: func(json.RawMessage) error { return nil }, Reset: func() {},
		})
	})
	expectPanic("nil save", func() {
		_ = a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "x", Load: func(json.RawMessage) error { return nil }, Reset: func() {},
		})
	})
	expectPanic("nil load", func() {
		_ = a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "x", Save: func() (any, error) { return nil, nil }, Reset: func() {},
		})
	})
	expectPanic("nil reset", func() {
		_ = a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "x", Save: func() (any, error) { return nil, nil },
			Load: func(json.RawMessage) error { return nil },
		})
	})
	good := WorkspaceExtension{
		Key: "dup", Save: func() (any, error) { return nil, nil },
		Load: func(json.RawMessage) error { return nil }, Reset: func() {},
	}
	if err := a.RegisterWorkspaceExtension(good); err != nil {
		t.Fatalf("first register: %v", err)
	}
	expectPanic("duplicate key", func() {
		_ = a.RegisterWorkspaceExtension(good)
	})

	// Save errors are reported by Touch/Flush and never create a partial file.
	path := filepath.Join(t.TempDir(), "save-err.json")
	a2, st2 := wsTestAttach(t, path)
	if err := a2.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: "runaway",
		Save: func() (any, error) {
			return nil, errors.New("save boom")
		},
		Load:  func(json.RawMessage) error { return nil },
		Reset: func() {},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st2.Touch(); err == nil || !strings.Contains(err.Error(), "save boom") {
		t.Errorf("Touch save error = %v", err)
	}
	if err := st2.Flush(); err == nil || !strings.Contains(err.Error(), "save boom") {
		t.Errorf("Flush save error = %v", err)
	}
	if st2.Status().LastError == "" {
		t.Errorf("status missing save diagnostic")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("save failure should not leave a workspace file: %v", err)
	}
	_ = st

	// Load error marks the store read-only and keeps the file untouched.
	loadPath := filepath.Join(t.TempDir(), "load-err.json")
	_, baseline := wsTestAttach(t, loadPath)
	if err := baseline.Flush(); err != nil {
		t.Fatal(err)
	}
	doc := wsTestReadDoc(t, loadPath)
	doc.Extensions = map[string]json.RawMessage{"bad": json.RawMessage(`{"wrong":1}`)}
	raw, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	original := append(raw, '\n')
	if err := os.WriteFile(loadPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	a3, st3 := wsTestAttach(t, loadPath)
	if st3.Status().LastError != "" {
		t.Fatalf("baseline load should succeed: %s", st3.Status().LastError)
	}
	resetCalls := 0
	err = a3.RegisterWorkspaceExtension(WorkspaceExtension{
		Key:   "bad",
		Save:  func() (any, error) { return map[string]any{"ok": true}, nil },
		Load:  func(json.RawMessage) error { return errors.New("load boom") },
		Reset: func() { resetCalls++ },
	})
	if err == nil || !strings.Contains(err.Error(), "load boom") {
		t.Errorf("register load error = %v", err)
	}
	if resetCalls != 1 {
		t.Errorf("resetCalls = %d, want 1 after failed load", resetCalls)
	}
	if s := st3.Status(); !s.ReadOnly || !strings.Contains(s.LastError, "load boom") {
		t.Errorf("status after extension load failure = %+v", s)
	}
	if err := st3.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("Flush after load failure = %v", err)
	}
	if got := wsTestReadBytes(t, loadPath); string(got) != string(original) {
		t.Errorf("file changed after extension load failure")
	}
}

func TestWorkspaceResetFailureIsReported(t *testing.T) {
	// Extension Reset failure: error returned, file and Demo left untouched.
	path := filepath.Join(t.TempDir(), "reset-ext.json")
	a, st := wsTestAttach(t, path)
	a.Demo().SetDraft(SessionMioMain, "保留的草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	original := wsTestReadBytes(t, path)
	if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: "broken",
		Save: func() (any, error) {
			return map[string]any{"ok": true}, nil
		},
		Load:  func(json.RawMessage) error { return nil },
		Reset: func() { panic("reset boom") },
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Reset(); err == nil || !strings.Contains(err.Error(), "reset boom") {
		t.Fatalf("Reset with panicking extension = %v, want error", err)
	}
	if got := a.Demo().Draft(SessionMioMain); got != "保留的草稿" {
		t.Errorf("Demo changed by failed Reset: draft %q", got)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("file changed by failed Reset")
	}
	if st.Status().LastError == "" {
		t.Errorf("failed Reset not reported in status")
	}

	// Quarantine rename failure (target replaced by a directory) is reported.
	dirPath := filepath.Join(t.TempDir(), "as-dir.json")
	if err := os.Mkdir(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	_, stDir := wsTestAttach(t, dirPath)
	if err := stDir.Reset(); err == nil {
		t.Fatalf("Reset on directory path succeeded, want error")
	}
	if info, err := os.Stat(dirPath); err != nil || !info.IsDir() {
		t.Errorf("directory path was disturbed: info=%v err=%v", info, err)
	}
}

func TestWorkspaceCoalescesWritesAndFlushesOnClose(t *testing.T) {
	// Use a deterministic virtual clock so slow host scheduling cannot
	// split the rapid typing batch into extra writes.
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(dir, "debounce.json")
		a, st := wsTestAttach(t, path)
		st.debounce = 60 * time.Millisecond

		// Rapid typing coalesces into one debounced write with the latest draft.
		for i := 0; i < 20; i++ {
			a.Demo().SetDraft(SessionMioMain, "草稿-"+strings.Repeat("x", i))
		}
		if err := flushWorkspaceOnExit(a); err != nil {
			t.Fatal(err)
		}
		if got := wsTestReadDoc(t, path); got.Demo == nil {
			t.Fatal("missing demo after flush")
		}
		var restored Demo
		doc := wsTestReadDoc(t, path)
		fresh := newDemo()
		if err := json.Unmarshal(doc.Demo.State, fresh); err != nil {
			t.Fatal(err)
		}
		restored = *fresh
		if got := restored.Draft(SessionMioMain); got != "草稿-"+strings.Repeat("x", 19) {
			t.Errorf("immediate flush draft = %q", got)
		}
		firstWrites := st.Status().Writes
		if firstWrites != 1 {
			t.Errorf("writes after rapid touch + flush = %d, want 1", firstWrites)
		}
		// The stopped timer must not write a stale second copy after close.
		time.Sleep(110 * time.Millisecond)
		if got := st.Status().Writes; got != firstWrites {
			t.Errorf("writes after timer window = %d, want %d", got, firstWrites)
		}

		// Debounced write without an explicit flush writes once with latest state.
		p2 := filepath.Join(dir, "debounced.json")
		a2, st2 := wsTestAttach(t, p2)
		st2.debounce = 40 * time.Millisecond
		for i := 0; i < 15; i++ {
			a2.Demo().SetDraft(SessionMioMain, "批次-"+strings.Repeat("y", i))
		}
		deadline := time.Now().Add(time.Second)
		for st2.Status().Writes == 0 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if st2.Status().Writes != 1 {
			t.Fatalf("debounced writes = %d, want 1", st2.Status().Writes)
		}
		time.Sleep(90 * time.Millisecond)
		if st2.Status().Writes != 1 {
			t.Errorf("debounced writes after wait = %d, want 1", st2.Status().Writes)
		}
		var payload workspaceDocument
		if err := json.Unmarshal(wsTestReadBytes(t, p2), &payload); err != nil {
			t.Fatal(err)
		}
		fresh2 := newDemo()
		if err := json.Unmarshal(payload.Demo.State, fresh2); err != nil {
			t.Fatal(err)
		}
		if got := fresh2.Draft(SessionMioMain); got != "批次-"+strings.Repeat("y", 14) {
			t.Errorf("debounced file draft = %q", got)
		}
	})
}

// TestWorkspaceStopTimerCancelsPendingDebouncedWrite 覆盖 #204 测试资源回收：
// 挂载存储并修改后，测试收尾用 stopTimer 取消去抖定时器，再移除临时目录；
// 无窗口写盘路径和已投递主线程的回调都不能在窗口结束后重建目录或写盘。
func TestWorkspaceStopTimerCancelsPendingDebouncedWrite(t *testing.T) {
	t.Run("no-window", func(t *testing.T) {
		root := t.TempDir()
		synctest.Test(t, func(t *testing.T) {
			dir := filepath.Join(root, "store")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "desktop-demo.json")
			a, st := wsTestAttach(t, path)
			st.debounce = 40 * time.Millisecond
			a.Demo().SetDraft(SessionMioMain, "未落盘草稿")
			st.stopTimer()
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			time.Sleep(200 * time.Millisecond)
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stopped debounce timer recreated removed directory: %v", err)
			}
			if got := st.Status().Writes; got != 0 {
				t.Fatalf("writes after stopTimer = %d, want 0", got)
			}
		})
	})

	t.Run("posted-callback", func(t *testing.T) {
		root := t.TempDir()
		synctest.Test(t, func(t *testing.T) {
			dir := filepath.Join(root, "posted-store")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "desktop-demo.json")
			a, st := wsTestAttach(t, path)
			st.debounce = 40 * time.Millisecond
			callbacks := make(chan func(), 2)
			st.setMainPost(func(fn func()) { callbacks <- fn })
			a.Demo().SetDraft(SessionMioMain, "主线程未落盘草稿")
			time.Sleep(50 * time.Millisecond)
			var stale func()
			select {
			case stale = <-callbacks:
			default:
				t.Fatal("debounced callback was not posted")
			}
			st.stopTimer()
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			stale()
			time.Sleep(200 * time.Millisecond)
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stale posted callback recreated removed directory: %v", err)
			}
			if got := st.Status().Writes; got != 0 {
				t.Fatalf("writes after stopTimer = %d, want 0", got)
			}
		})
	})
}

func TestWorkspaceMainThreadPosterSkipsKeystrokeEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "posted.json")
	a, st := wsTestAttach(t, path)
	st.debounce = 25 * time.Millisecond

	var saves atomic.Int64
	if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: "counter",
		Save: func() (any, error) {
			saves.Add(1)
			return map[string]any{"n": saves.Load()}, nil
		},
		Load:  func(json.RawMessage) error { return nil },
		Reset: func() {},
	}); err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 1)
	st.setMainPost(func(fn func()) {
		posted <- fn
	})
	for i := 0; i < 50; i++ {
		a.Demo().SetDraft(SessionMioMain, "连续输入-"+strings.Repeat("z", i))
	}
	if got := saves.Load(); got != 0 {
		t.Fatalf("serialization happened during typing: %d saves", got)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file written before debounce: %v", err)
	}
	var flush func()
	select {
	case fn := <-posted:
		flush = fn
	case <-time.After(time.Second):
		t.Fatal("timer did not post main-thread flush")
	}
	flush()
	if st.Status().Writes != 1 {
		t.Errorf("writes after posted flush = %d, want 1", st.Status().Writes)
	}
	if got := saves.Load(); got != 1 {
		t.Errorf("save calls after posted flush = %d, want 1", got)
	}
	// Rapid changes followed by immediate close still flush the latest draft.
	a.Demo().SetDraft(SessionMioMain, "退出前最后一笔")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	doc := wsTestReadDoc(t, path)
	fresh := newDemo()
	if err := json.Unmarshal(doc.Demo.State, fresh); err != nil {
		t.Fatal(err)
	}
	if got := fresh.Draft(SessionMioMain); got != "退出前最后一笔" {
		t.Errorf("draft after immediate close flush = %q", got)
	}
}

func TestWorkspaceDebounceResetsFromLastEditRealFile(t *testing.T) {
	for _, posted := range []bool{false, true} {
		name := "headless"
		if posted {
			name = "main-post"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "debounce-reset.json")
			synctest.Test(t, func(t *testing.T) {
				a, st := wsTestAttach(t, path)
				if st.debounce != workspaceDefaultDebounce {
					t.Fatalf("default debounce = %v, want %v", st.debounce, workspaceDefaultDebounce)
				}
				var saves atomic.Int64
				if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
					Key: "counter",
					Save: func() (any, error) {
						saves.Add(1)
						return map[string]any{"n": saves.Load()}, nil
					},
					Load:  func(json.RawMessage) error { return nil },
					Reset: func() {},
				}); err != nil {
					t.Fatal(err)
				}
				var callbacks chan func()
				if posted {
					callbacks = make(chan func(), 8)
					st.setMainPost(func(fn func()) { callbacks <- fn })
				}
				expectNoCallback := func() {
					t.Helper()
					if !posted {
						return
					}
					select {
					case <-callbacks:
						t.Fatal("debounced callback posted before silence elapsed")
					default:
					}
				}
				runPosted := func(label string) {
					t.Helper()
					if !posted {
						return
					}
					select {
					case fn := <-callbacks:
						fn()
					default:
						t.Fatalf("%s: debounced callback was not posted", label)
					}
				}

				// A batch of edits each 100ms apart (< 250ms) spans past the
				// original first window and must still coalesce into one save.
				edits := []string{"第1笔", "第2笔", "第3笔", "第4笔", "第5笔"}
				for i, text := range edits {
					a.Demo().SetDraft(SessionMioMain, text)
					if posted && saves.Load() != 0 {
						t.Fatalf("serialized during typing after %q: %d saves", text, saves.Load())
					}
					if st.Status().Writes != 0 {
						t.Fatalf("wrote during active typing after %q: %d", text, st.Status().Writes)
					}
					if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("file appeared during active typing after %q: %v", text, err)
					}
					if i < len(edits)-1 {
						time.Sleep(100 * time.Millisecond)
					}
				}
				// Last edit is at t=400ms; the first edit's window ended at
				// 250ms, yet nothing may be written before 250ms of silence.
				expectNoCallback()
				time.Sleep(240 * time.Millisecond)
				expectNoCallback()
				if got := st.Status().Writes; got != 0 {
					t.Fatalf("writes after 240ms of silence = %d, want 0", got)
				}
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("file written before silence elapsed: %v", err)
				}
				time.Sleep(30 * time.Millisecond)
				runPosted("same batch")
				if got := st.Status().Writes; got != 1 {
					t.Fatalf("writes after same batch = %d, want 1", got)
				}
				if posted && saves.Load() != 1 {
					t.Fatalf("save calls after same batch = %d, want 1", saves.Load())
				}
				if got := wsTestFileDraft(t, path); got != "第5笔" {
					t.Fatalf("file draft after same batch = %q, want 第5笔", got)
				}

				// A gap longer than the silence window starts a second batch.
				a.Demo().SetDraft(SessionMioMain, "第二批")
				expectNoCallback()
				time.Sleep(240 * time.Millisecond)
				expectNoCallback()
				if got := st.Status().Writes; got != 1 {
					t.Fatalf("writes after second batch 240ms = %d, want 1", got)
				}
				time.Sleep(30 * time.Millisecond)
				runPosted("second batch")
				if got := st.Status().Writes; got != 2 {
					t.Fatalf("writes after second batch = %d, want 2", got)
				}
				if posted && saves.Load() != 2 {
					t.Fatalf("save calls after second batch = %d, want 2", saves.Load())
				}
				if got := wsTestFileDraft(t, path); got != "第二批" {
					t.Fatalf("file draft after second batch = %q, want 第二批", got)
				}

				// Waiting with no further edits must not write again.
				expectNoCallback()
				time.Sleep(2 * time.Second)
				expectNoCallback()
				if got := st.Status().Writes; got != 2 {
					t.Fatalf("writes after idle wait = %d, want 2", got)
				}
				if got := wsTestFileDraft(t, path); got != "第二批" {
					t.Fatalf("final file draft = %q, want 第二批", got)
				}
			})
		})
	}
}

func TestWorkspacePostedCallbackDiscardedAfterEditFlushReset(t *testing.T) {
	t.Run("new-edit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "posted-new-edit.json")
		synctest.Test(t, func(t *testing.T) {
			a, st := wsTestAttach(t, path)
			var saves atomic.Int64
			if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
				Key: "counter",
				Save: func() (any, error) {
					saves.Add(1)
					return map[string]any{"n": saves.Load()}, nil
				},
				Load:  func(json.RawMessage) error { return nil },
				Reset: func() {},
			}); err != nil {
				t.Fatal(err)
			}
			callbacks := make(chan func(), 4)
			st.setMainPost(func(fn func()) { callbacks <- fn })

			a.Demo().SetDraft(SessionMioMain, "旧稿")
			time.Sleep(270 * time.Millisecond)
			var stale func()
			select {
			case stale = <-callbacks:
			default:
				t.Fatal("old debounced callback was not delivered")
			}
			if saves.Load() != 0 {
				t.Fatalf("old callback serialized before running: %d", saves.Load())
			}
			a.Demo().SetDraft(SessionMioMain, "新稿")
			stale()
			if got := st.Status().Writes; got != 0 {
				t.Fatalf("stale callback wrote after new edit: %d", got)
			}
			if got := saves.Load(); got != 0 {
				t.Fatalf("stale callback encoded after new edit: %d", got)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stale callback created the file: %v", err)
			}
			time.Sleep(240 * time.Millisecond)
			select {
			case <-callbacks:
				t.Fatal("new callback posted before silence elapsed")
			default:
			}
			time.Sleep(30 * time.Millisecond)
			var fresh func()
			select {
			case fresh = <-callbacks:
			default:
				t.Fatal("callback for new edit was not delivered")
			}
			fresh()
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("writes after fresh callback = %d, want 1", got)
			}
			if got := saves.Load(); got != 1 {
				t.Fatalf("save calls after fresh callback = %d, want 1", got)
			}
			if got := wsTestFileDraft(t, path); got != "新稿" {
				t.Fatalf("file draft = %q, want 新稿", got)
			}
		})
	})

	t.Run("flush", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "posted-flush.json")
		synctest.Test(t, func(t *testing.T) {
			a, st := wsTestAttach(t, path)
			var saves atomic.Int64
			if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
				Key: "counter",
				Save: func() (any, error) {
					saves.Add(1)
					return map[string]any{"n": saves.Load()}, nil
				},
				Load:  func(json.RawMessage) error { return nil },
				Reset: func() {},
			}); err != nil {
				t.Fatal(err)
			}
			callbacks := make(chan func(), 4)
			st.setMainPost(func(fn func()) { callbacks <- fn })

			a.Demo().SetDraft(SessionMioMain, "退出前最新稿")
			time.Sleep(270 * time.Millisecond)
			var stale func()
			select {
			case stale = <-callbacks:
			default:
				t.Fatal("debounced callback was not delivered")
			}
			if err := flushWorkspaceOnExit(a); err != nil {
				t.Fatal(err)
			}
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("writes after exit flush = %d, want 1", got)
			}
			if got := saves.Load(); got != 1 {
				t.Fatalf("save calls after exit flush = %d, want 1", got)
			}
			before := wsTestReadBytes(t, path)
			stale()
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("stale callback wrote after Flush: %d", got)
			}
			if got := saves.Load(); got != 1 {
				t.Fatalf("stale callback encoded after Flush: %d", got)
			}
			if after := wsTestReadBytes(t, path); string(after) != string(before) {
				t.Fatal("stale callback changed the file after Flush")
			}
			time.Sleep(time.Second)
			select {
			case <-callbacks:
				t.Fatal("unexpected callback after Flush")
			default:
			}
			if got := wsTestFileDraft(t, path); got != "退出前最新稿" {
				t.Fatalf("file draft after exit flush = %q", got)
			}
		})
	})

	t.Run("reset", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "posted-reset.json")
		synctest.Test(t, func(t *testing.T) {
			a, st := wsTestAttach(t, path)
			var saves atomic.Int64
			if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
				Key: "counter",
				Save: func() (any, error) {
					saves.Add(1)
					return map[string]any{"n": saves.Load()}, nil
				},
				Load:  func(json.RawMessage) error { return nil },
				Reset: func() {},
			}); err != nil {
				t.Fatal(err)
			}
			callbacks := make(chan func(), 4)
			st.setMainPost(func(fn func()) { callbacks <- fn })

			a.Demo().SetDraft(SessionMioMain, "重置前稿")
			time.Sleep(270 * time.Millisecond)
			var stale func()
			select {
			case stale = <-callbacks:
			default:
				t.Fatal("debounced callback was not delivered")
			}
			if err := st.Reset(); err != nil {
				t.Fatal(err)
			}
			status := st.Status()
			if status.Writes != 1 {
				t.Fatalf("writes after Reset = %d, want 1", status.Writes)
			}
			if status.BackupPath == "" {
				t.Fatal("Reset did not preserve pending state in a backup")
			}
			backup := wsTestReadBytes(t, status.BackupPath)
			if !strings.Contains(string(backup), "重置前稿") {
				t.Fatalf("backup misses pending draft: %s", backup)
			}
			fresh := wsTestReadBytes(t, path)
			if strings.Contains(string(fresh), "重置前稿") {
				t.Fatal("reset file still contains old draft")
			}
			savesAfterReset := saves.Load()
			stale()
			if got := st.Status().Writes; got != status.Writes {
				t.Fatalf("stale callback wrote after Reset: %d -> %d", status.Writes, got)
			}
			if got := saves.Load(); got != savesAfterReset {
				t.Fatalf("stale callback encoded after Reset: %d -> %d", savesAfterReset, got)
			}
			if after := wsTestReadBytes(t, path); string(after) != string(fresh) {
				t.Fatal("stale callback changed the reset file")
			}
			time.Sleep(time.Second)
			if after := wsTestReadBytes(t, path); string(after) != string(fresh) {
				t.Fatal("reset file changed after waiting")
			}
		})
	})
}

func TestWorkspaceNoWindowSlowEncodeCancelsPreviousTimer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slow-encode.json")
	synctest.Test(t, func(t *testing.T) {
		a, st := wsTestAttach(t, path)
		var slow atomic.Bool
		var saves atomic.Int64
		if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "slow",
			Save: func() (any, error) {
				saves.Add(1)
				if slow.Load() {
					time.Sleep(300 * time.Millisecond)
				}
				return map[string]any{"ok": true}, nil
			},
			Load:  func(json.RawMessage) error { return nil },
			Reset: func() {},
		}); err != nil {
			t.Fatal(err)
		}

		a.Demo().SetDraft(SessionMioMain, "第一笔")
		time.Sleep(100 * time.Millisecond)
		if got := st.Status().Writes; got != 0 {
			t.Fatalf("writes before second edit = %d, want 0", got)
		}
		slow.Store(true)
		// The second Touch stops the first timer before encoding. Encoding
		// sleeps 300ms and crosses the first deadline (t=250ms); the stopped
		// timer must not write the earlier draft in the meantime.
		a.Demo().SetDraft(SessionMioMain, "第二笔")
		if got := st.Status().Writes; got != 0 {
			t.Fatalf("previous timer wrote during slow encode: %d", got)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("file written during slow encode: %v", err)
		}
		time.Sleep(240 * time.Millisecond)
		if got := st.Status().Writes; got != 0 {
			t.Fatalf("writes after 240ms silence = %d, want 0", got)
		}
		time.Sleep(30 * time.Millisecond)
		if got := st.Status().Writes; got != 1 {
			t.Fatalf("writes after silence = %d, want 1", got)
		}
		if got := wsTestFileDraft(t, path); got != "第二笔" {
			t.Fatalf("file draft = %q, want 第二笔", got)
		}
		if got := saves.Load(); got != 2 {
			t.Fatalf("save calls = %d, want 2", got)
		}
		time.Sleep(time.Second)
		if got := st.Status().Writes; got != 1 {
			t.Fatalf("extra write after idle wait = %d, want 1", got)
		}
	})
}

func TestWorkspaceFlushAndResetDuringNoWindowEncode(t *testing.T) {
	setup := func(t *testing.T, path string) (*App, *WorkspaceStore, *atomic.Bool, chan struct{}, chan struct{}, *atomic.Int64) {
		t.Helper()
		a, st := wsTestAttach(t, path)
		var gate atomic.Bool
		var used atomic.Bool
		entered := make(chan struct{})
		release := make(chan struct{})
		var saves atomic.Int64
		if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "gate",
			Save: func() (any, error) {
				saves.Add(1)
				if gate.Load() && used.CompareAndSwap(false, true) {
					entered <- struct{}{}
					<-release
				}
				return map[string]any{"ok": true}, nil
			},
			Load:  func(json.RawMessage) error { return nil },
			Reset: func() {},
		}); err != nil {
			t.Fatal(err)
		}
		return a, st, &gate, entered, release, &saves
	}

	t.Run("flush", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "flush-during-encode.json")
		synctest.Test(t, func(t *testing.T) {
			a, st, gate, entered, release, _ := setup(t, path)
			a.Demo().SetDraft(SessionMioMain, "第一笔")
			time.Sleep(100 * time.Millisecond)
			gate.Store(true)
			done := make(chan struct{})
			go func() {
				a.Demo().SetDraft(SessionMioMain, "第二笔")
				close(done)
			}()
			<-entered
			if err := st.Flush(); err != nil {
				t.Fatal(err)
			}
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("Flush writes during encode = %d, want 1", got)
			}
			if got := wsTestFileDraft(t, path); got != "第二笔" {
				t.Fatalf("file draft after Flush = %q, want 第二笔", got)
			}
			close(release)
			<-done
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("Touch wrote again after Flush: %d", got)
			}
			time.Sleep(time.Second)
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("writes after waiting = %d, want 1", got)
			}
			if got := wsTestFileDraft(t, path); got != "第二笔" {
				t.Fatalf("final file draft = %q, want 第二笔", got)
			}
		})
	})

	t.Run("reset", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "reset-during-encode.json")
		synctest.Test(t, func(t *testing.T) {
			a, st, gate, entered, release, _ := setup(t, path)
			a.Demo().SetDraft(SessionMioMain, "第一笔")
			time.Sleep(100 * time.Millisecond)
			gate.Store(true)
			done := make(chan struct{})
			go func() {
				a.Demo().SetDraft(SessionMioMain, "第二笔")
				close(done)
			}()
			<-entered
			if err := st.Reset(); err != nil {
				t.Fatal(err)
			}
			status := st.Status()
			if status.Writes != 1 {
				t.Fatalf("Reset writes during encode = %d, want 1", status.Writes)
			}
			if status.BackupPath == "" {
				t.Fatal("Reset did not back up pending state")
			}
			if backup := wsTestReadBytes(t, status.BackupPath); !strings.Contains(string(backup), "第二笔") {
				t.Fatalf("backup misses in-flight draft: %s", backup)
			}
			fresh := wsTestReadBytes(t, path)
			if strings.Contains(string(fresh), "第二笔") || strings.Contains(string(fresh), "第一笔") {
				t.Fatalf("reset file contains old drafts: %s", fresh)
			}
			close(release)
			<-done
			if got := st.Status().Writes; got != 1 {
				t.Fatalf("Touch wrote after Reset: %d", got)
			}
			time.Sleep(time.Second)
			if after := wsTestReadBytes(t, path); string(after) != string(fresh) {
				t.Fatal("reset file changed after in-flight Touch finished")
			}
		})
	})
}

func TestWorkspaceResetDuringPostedFlushEncode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "posted-reset-encode.json")
	synctest.Test(t, func(t *testing.T) {
		a, st := wsTestAttach(t, path)
		var gate atomic.Bool
		var used atomic.Bool
		entered := make(chan struct{})
		release := make(chan struct{})
		if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: "gate",
			Save: func() (any, error) {
				if gate.Load() && used.CompareAndSwap(false, true) {
					entered <- struct{}{}
					<-release
				}
				return map[string]any{"ok": true}, nil
			},
			Load:  func(json.RawMessage) error { return nil },
			Reset: func() {},
		}); err != nil {
			t.Fatal(err)
		}
		callbacks := make(chan func(), 4)
		st.setMainPost(func(fn func()) { callbacks <- fn })

		gate.Store(true)
		a.Demo().SetDraft(SessionMioMain, "保存中重置稿")
		time.Sleep(270 * time.Millisecond)
		var flush func()
		select {
		case flush = <-callbacks:
		default:
			t.Fatal("debounced callback was not delivered")
		}
		done := make(chan struct{})
		go func() {
			flush()
			close(done)
		}()
		<-entered
		if err := st.Reset(); err != nil {
			t.Fatal(err)
		}
		status := st.Status()
		if status.Writes != 1 {
			t.Fatalf("Reset writes during posted encode = %d, want 1", status.Writes)
		}
		if status.BackupPath == "" {
			t.Fatal("Reset did not back up in-flight posted state")
		}
		if backup := wsTestReadBytes(t, status.BackupPath); !strings.Contains(string(backup), "保存中重置稿") {
			t.Fatalf("backup misses in-flight posted draft: %s", backup)
		}
		fresh := wsTestReadBytes(t, path)
		if strings.Contains(string(fresh), "保存中重置稿") {
			t.Fatal("reset file contains old posted draft")
		}
		close(release)
		<-done
		if got := st.Status().Writes; got != 1 {
			t.Fatalf("stale posted flush wrote after Reset: %d", got)
		}
		if after := wsTestReadBytes(t, path); string(after) != string(fresh) {
			t.Fatal("stale posted flush changed the reset file")
		}
		time.Sleep(time.Second)
		if after := wsTestReadBytes(t, path); string(after) != string(fresh) {
			t.Fatal("reset file changed after waiting")
		}
	})
}

func TestWorkspaceDoesNotPersistTerminalSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	a, st := wsTestAttach(t, path)
	a.startAt(9)
	termSecret := "super-secret-terminal-password-42"
	term := p09StateOf(a)
	if len(term.terms) == 0 {
		t.Fatal("page09 has no terminal")
	}
	term.terms[0].mode = p09ModePrompt
	term.terms[0].input = termSecret
	a.Demo().SetDraft(SessionBotMain, "正常聊天草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	raw := string(wsTestReadBytes(t, path))
	if strings.Contains(raw, termSecret) {
		t.Errorf("terminal input leaked into workspace file")
	}
	if strings.Contains(raw, "page09") {
		t.Errorf("page-local terminal state leaked into workspace file")
	}
	if !strings.Contains(raw, "正常聊天草稿") {
		t.Errorf("demo draft missing from workspace file")
	}
}

func TestWorkspaceEmptyObjectCloseKeepsBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty-object.json")
	original := []byte(`{"version":1,"demo":{"state":{}}}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	a, st := wsTestAttach(t, path)
	if s := st.Status(); !s.ReadOnly || s.Loaded || !strings.Contains(s.LastError, "contacts empty") {
		t.Fatalf("empty state status = %+v", s)
	}
	// Opening and closing must keep bad bytes exactly as they were.
	if err := flushWorkspaceOnExit(a); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("exit flush = %v, want ErrWorkspaceReadOnly", err)
	}
	if err := st.Flush(); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("explicit flush = %v, want ErrWorkspaceReadOnly", err)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Fatalf("empty state file overwritten: %d bytes -> %d bytes", len(original), len(got))
	}
}

func TestWorkspaceSparseOptionalFieldsDoNotInheritSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sparse.json")
	doc := workspaceDocument{Version: WorkspaceVersion}
	d := newDemo()
	// Core identity stays valid; optional sections are intentionally absent.
	d.Nav = ""
	d.SessionID = ""
	d.TaskID = ""
	d.BoardFilter = ""
	d.BoardPage = 0
	d.HistoryScope = ""
	d.HistoryQuery = ""
	d.HistoryPage = 0
	d.History = nil
	d.Approvals = nil
	d.Update = UpdateState{}
	d.ModelConfig = nil
	for _, sess := range d.Sessions {
		sess.PaneTab = ""
		sess.Model = ""
		sess.Effort = ""
		sess.Draft = ""
		sess.Messages = nil
	}
	state, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	doc.Demo = &workspaceDemoRecord{State: state}
	data, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	a, st := wsTestAttach(t, path)
	if status := st.Status(); status.LastError != "" || status.ReadOnly || !status.Loaded {
		t.Fatalf("sparse load status = %+v", status)
	}
	got := a.Demo()
	if len(got.History) != 0 {
		t.Errorf("sparse state inherited sample history: %d", len(got.History))
	}
	if len(got.Approvals) != 0 {
		t.Errorf("sparse state inherited sample approvals: %d", len(got.Approvals))
	}
	if got.Update.CurrentVersion != "" || len(got.Update.Snapshots) != 0 || len(got.Update.Changelog) != 0 {
		t.Errorf("sparse state inherited sample update: %+v", got.Update)
	}
	if got.HistoryView().Undo != nil {
		t.Errorf("sparse state inherited sample archived history")
	}
	if got.Nav != NavChat || got.BoardFilter != FilterAll || got.HistoryScope != HistoryScopeCurrentBot {
		t.Errorf("normalized sparse defaults wrong: nav=%q filter=%q scope=%q", got.Nav, got.BoardFilter, got.HistoryScope)
	}
	if got.BoardPage != 1 || got.HistoryPage != 1 || got.SessionID != SessionMioMain || got.TaskID != "" {
		t.Errorf("normalized sparse selection wrong: board=%d history=%d session=%q task=%q", got.BoardPage, got.HistoryPage, got.SessionID, got.TaskID)
	}
	mio := got.Session(SessionMioMain)
	if mio == nil {
		t.Fatal("sparse load lost mio main session")
	}
	if len(mio.Messages) != 0 || mio.Draft != "" || mio.PaneTab != "" || mio.Model != "" {
		t.Errorf("sparse session inherited sample fields: msgs=%d draft=%q pane=%q model=%q", len(mio.Messages), mio.Draft, mio.PaneTab, mio.Model)
	}
}

func TestWorkspaceRestoredRouteAndPageFlag(t *testing.T) {
	// -page explicit flag is tracked separately from its default value.
	o, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.pageSet {
		t.Errorf("default options marked page explicit")
	}
	o, err = parseOptions([]string{"-page", "1"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !o.pageSet || o.page != 1 {
		t.Errorf("explicit -page 1 = %+v, want pageSet true", o)
	}
	o, err = parseOptions([]string{"-width", "1024"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.pageSet {
		t.Errorf("-width should not mark page explicit")
	}

	path := filepath.Join(t.TempDir(), "route.json")
	a, st := wsTestAttach(t, path)
	d := a.Demo()
	// Simulate the #127 scenario: Mio keeps terminal while Bot main keeps files.
	mio := d.Session(SessionMioMain)
	bot := d.Session(SessionBotMain)
	mio.PaneTab = PaneTerminal
	bot.PaneTab = PaneFiles
	d.SetDraft(SessionMioMain, "Mio 草稿")
	d.SetDraft(SessionBotMain, "Bot 草稿")
	d.OpenSession(SessionBotMain)
	a.DemoChanged()
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}

	a2, st2 := wsTestAttach(t, path)
	if st2.Status().LastError != "" {
		t.Fatalf("load error: %s", st2.Status().LastError)
	}
	if a2.Page() != defaultPage {
		t.Fatalf("newApp page = %d, want default before routing", a2.Page())
	}
	openRestoredWorkspacePage(a2)
	d2 := a2.Demo()
	if d2.SessionID != SessionBotMain {
		t.Errorf("restored active session = %q, want bot-main", d2.SessionID)
	}
	if got := d2.Session(SessionMioMain).PaneTab; got != PaneTerminal {
		t.Errorf("restored mio pane = %q, want terminal", got)
	}
	if got := d2.Session(SessionBotMain).PaneTab; got != PaneFiles {
		t.Errorf("restored bot pane = %q, want files", got)
	}
	if got := d2.Draft(SessionMioMain); got != "Mio 草稿" {
		t.Errorf("restored mio draft = %q", got)
	}
	if got := d2.Draft(SessionBotMain); got != "Bot 草稿" {
		t.Errorf("restored bot draft = %q", got)
	}
	if got := a2.Page(); got != 5 {
		t.Errorf("restored page for bot-main = %d, want 5", got)
	}
	if len(a2.history) != 0 {
		t.Errorf("restored direct route should not push back history: %v", a2.history)
	}

	// Native NewApp render: the restored composer shows the Bot draft, and
	// typing edits the restored session draft through the real input field.
	tt := ui.NewTester(a2.View, 1440, 900)
	if !tt.HasText("Bot 草稿") {
		t.Fatalf("restored page 5 composer does not show Bot draft: %v", tt.Texts())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus restored composer: %v", err)
	}
	tt.Type("！")
	if got := d2.Draft(SessionBotMain); got != "Bot 草稿！" {
		t.Errorf("restored composer typing draft = %q", got)
	}
	tt.Close()
	if err := st2.Flush(); err != nil {
		t.Fatalf("flush after rendered typing: %v", err)
	}
	if got := d2.Session(SessionMioMain).PaneTab; got != PaneTerminal {
		t.Errorf("render/routing changed mio pane to %q", got)
	}

	// Mio active with a terminal pane restores page 1 and its own draft.
	mioPath := filepath.Join(t.TempDir(), "route-mio.json")
	mioApp, mioStore := wsTestAttach(t, mioPath)
	mioD := mioApp.Demo()
	mioD.Session(SessionMioMain).PaneTab = PaneTerminal
	mioD.Session(SessionBotMain).PaneTab = PaneFiles
	mioD.SetDraft(SessionMioMain, "Mio 终端草稿")
	mioD.SetDraft(SessionBotMain, "Bot 文件草稿")
	mioD.OpenSession(SessionMioMain)
	mioApp.DemoChanged()
	if err := mioStore.Flush(); err != nil {
		t.Fatal(err)
	}
	mioRestored, mioRestoredStore := wsTestAttach(t, mioPath)
	if mioRestoredStore.Status().LastError != "" {
		t.Fatalf("mio restore error: %s", mioRestoredStore.Status().LastError)
	}
	openRestoredWorkspacePage(mioRestored)
	if got := mioRestored.Page(); got != 1 {
		t.Errorf("restored page for mio-main = %d, want 1", got)
	}
	if got := mioRestored.Demo().Session(SessionMioMain).PaneTab; got != PaneTerminal {
		t.Errorf("restored mio pane = %q, want terminal", got)
	}
	mioTT := ui.NewTester(mioRestored.View, 1440, 900)
	if !mioTT.HasText("Mio 终端草稿") {
		t.Fatalf("restored page 1 composer does not show Mio draft: %v", mioTT.Texts())
	}
	mioTT.Close()
	_ = mioRestoredStore.Flush()
	_ = mioApp

	// Other restored selections map to their matching pages.
	cases := []struct {
		name string
		set  func(*Demo)
		want int
	}{
		{"mio board", func(d *Demo) { d.OpenSession(SessionMioMain); d.SelectPane(PaneBoard) }, 1},
		{"mio terminal", func(d *Demo) { d.OpenSession(SessionMioMain); d.SelectPane(PaneTerminal) }, 1},
		{"bot browser", func(d *Demo) { d.OpenSession(SessionBotMain); d.SelectPane(PaneBrowser) }, 5},
		{"bot terminal", func(d *Demo) { d.OpenSession(SessionBotMain); d.SelectPane(PaneTerminal) }, 5},
		{"bot history", func(d *Demo) { d.OpenSession(SessionBotMain); d.SelectPane(PaneHistory) }, 5},
		{"bot files", func(d *Demo) { d.OpenSession(SessionBotMain); d.SelectPane(PaneFiles) }, 5},
		{"coord history", func(d *Demo) { d.OpenSession(SessionCoord); d.SelectPane(PaneHistory) }, 2},
		{"review", func(d *Demo) { d.OpenSession(SessionReview) }, 3},
		{"dev files", func(d *Demo) { d.OpenSession(SessionDev); d.SelectPane(PaneFiles) }, 10},
		{"board list", func(d *Demo) { d.BackToBoard() }, 4},
		{"task detail", func(d *Demo) { d.OpenTask("#12") }, 11},
		{"schedule", func(d *Demo) { d.SelectNav(NavSchedule) }, 6},
		{"memory", func(d *Demo) { d.SelectNav(NavMemory) }, 13},
		{"update", func(d *Demo) { d.SelectNav(NavUpdate) }, 14},
		{"settings", func(d *Demo) { d.SelectNav(NavSettings) }, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := NewApp()
			tc.set(other.Demo())
			if got := workspaceRestoredPage(other); got != tc.want {
				t.Errorf("restored page = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestWorkspaceRestoreNormalizesProjectState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old-project.json")
	a, st := wsTestAttach(t, path)
	d := a.Demo()
	d.Contacts[1].Profile = nil
	d.NextProject = 0
	d.NextSession = 0
	for _, sess := range d.Sessions {
		sess.Role = ""
		sess.ParentID = ""
	}
	d.SetDraft(SessionBotMain, "旧数据草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	// Remove the optional profile/role fields from the saved JSON as old
	// first-phase data would have them.
	doc := wsTestReadDoc(t, path)
	var raw map[string]any
	if err := json.Unmarshal(doc.Demo.State, &raw); err != nil {
		t.Fatal(err)
	}
	contacts, _ := raw["Contacts"].([]any)
	if len(contacts) >= 2 {
		if c, ok := contacts[1].(map[string]any); ok {
			delete(c, "profile")
		}
	}
	if sessions, ok := raw["Sessions"].([]any); ok {
		for _, item := range sessions {
			if sess, ok := item.(map[string]any); ok {
				delete(sess, "role")
				delete(sess, "parentId")
			}
		}
	}
	delete(raw, "NextProject")
	delete(raw, "NextSession")
	state, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc.Demo.State = state
	data, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	a2, st2 := wsTestAttach(t, path)
	if status := st2.Status(); status.LastError != "" || status.ReadOnly || !status.Loaded {
		t.Fatalf("old project data status = %+v", status)
	}
	got := a2.Demo()
	bot := got.Contact(ContactBotID)
	if bot == nil || bot.Profile == nil || bot.Profile.Dir == "" || bot.Profile.Archived {
		t.Fatalf("old project data missing normalized profile: %+v", bot)
	}
	if got.NextProject < 1 || got.NextSession < 1 {
		t.Errorf("cursors not normalized: project=%d session=%d", got.NextProject, got.NextSession)
	}
	for _, id := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		sess := got.Session(id)
		if sess == nil || sess.Role == "" {
			t.Errorf("session %q role not normalized: %+v", id, sess)
		}
	}
	if got.Draft(SessionBotMain) != "旧数据草稿" {
		t.Errorf("draft lost during normalization: %q", got.Draft(SessionBotMain))
	}
}

func TestWorkspaceResetRollsBackExtensionFailureWithRealStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset-real-ext.json")
	a, st := wsTestAttach(t, path)
	st.debounce = time.Hour
	sched := scheduleStoreFor(a)
	mem := memoryStoreFor(a)

	plan, err := sched.CreatePlan("重置前计划", scheduleKindRepeat, "0 8 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sched.RunNow(plan.ID); !ok {
		t.Fatal("first run failed")
	}
	if _, ok := sched.RunNow(plan.ID); !ok {
		t.Fatal("second run failed")
	}
	mem.AddCandidate(MemoryCandidate{Title: "重置前候选", Detail: "本地模拟候选"})
	a.Demo().SetDraft(SessionMioMain, "已落盘草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	original := wsTestReadBytes(t, path)

	// An older backup must survive both a failed and a later successful reset.
	existingBackup := path + ".bak"
	sentinel := []byte("existing-backup")
	if err := os.WriteFile(existingBackup, sentinel, 0o644); err != nil {
		t.Fatal(err)
	}

	// Pending changes within the debounce window.
	a.Demo().SetDraft(SessionMioMain, "未落盘草稿")
	if _, err := sched.CreatePlan("未落盘计划", scheduleKindOnce, "", time.Date(2027, 1, 2, 10, 0, 0, 0, scheduleZone), SessionDev, "eng", scheduleOutcomeOK); err != nil {
		t.Fatal(err)
	}
	mem.AddCandidate(MemoryCandidate{Title: "未落盘候选", Detail: "尚未写盘的候选"})

	fail := true
	resetCalls := 0
	brokenValue := ""
	if err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: "zz-broken",
		Save: func() (any, error) {
			return map[string]any{"value": brokenValue}, nil
		},
		Load: func(raw json.RawMessage) error {
			var payload struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal(raw, &payload); err != nil {
				return err
			}
			brokenValue = payload.Value
			return nil
		},
		Reset: func() {
			resetCalls++
			brokenValue = "reset-state"
			if fail {
				panic("zz reset boom")
			}
		},
	}); err != nil {
		t.Fatal(err)
	}
	brokenValue = "原始状态"

	demoPtr := a.Demo()
	sessPtr := a.Demo().Session(SessionMioMain)
	if err := st.Reset(); err == nil || !strings.Contains(err.Error(), "zz reset boom") {
		t.Fatalf("Reset with real stores and failing extension = %v, want zz reset boom", err)
	}
	if resetCalls != 1 {
		t.Errorf("failing extension Reset calls = %d, want 1", resetCalls)
	}
	if a.Demo() != demoPtr || a.Demo().Session(SessionMioMain) != sessPtr {
		t.Errorf("failed Reset rebuilt untouched Demo or session pointers")
	}
	if got := a.Demo().Draft(SessionMioMain); got != "未落盘草稿" {
		t.Errorf("draft after failed reset = %q", got)
	}
	if len(sched.Plans) != 5 || len(sched.Runs) != 2 {
		t.Errorf("schedule after failed reset: plans=%d runs=%d, want 5/2", len(sched.Plans), len(sched.Runs))
	}
	if len(mem.Candidates()) != 5 {
		t.Errorf("memory candidates after failed reset = %d, want 5", len(mem.Candidates()))
	}
	if brokenValue != "原始状态" {
		t.Errorf("failing extension state after rollback = %q", brokenValue)
	}
	if s := st.Status(); !s.ReadOnly || !strings.Contains(s.LastError, "zz reset boom") {
		t.Errorf("status after failed reset = %+v", s)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original file changed by failed reset")
	}
	if got := wsTestReadBytes(t, existingBackup); string(got) != string(sentinel) {
		t.Errorf("existing backup changed by failed reset: %q", got)
	}
	if _, err := os.Stat(path + ".bak.2"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed reset created a new backup: %v", err)
	}
	if err := flushWorkspaceOnExit(a); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("exit flush after failed reset = %v, want ErrWorkspaceReadOnly", err)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original file changed by exit flush after failed reset")
	}

	// Retry after the failure is fixed: both real extensions reset, and the
	// backup captures the pending pre-reset modifications, not the old file.
	fail = false
	if err := st.Reset(); err != nil {
		t.Fatalf("retry reset: %v", err)
	}
	if s := st.Status(); s.ReadOnly || s.LastError != "" || s.BackupPath != path+".bak.2" || s.Writes == 0 {
		t.Fatalf("status after retry reset = %+v", s)
	}
	if got := wsTestReadBytes(t, existingBackup); string(got) != string(sentinel) {
		t.Errorf("existing backup changed by successful reset: %q", got)
	}
	backupDoc := wsTestReadDoc(t, st.Status().BackupPath)
	var backupDemo Demo
	if err := json.Unmarshal(backupDoc.Demo.State, &backupDemo); err != nil {
		t.Fatal(err)
	}
	if got := backupDemo.Draft(SessionMioMain); got != "未落盘草稿" {
		t.Errorf("backup draft = %q, want pending pre-reset draft", got)
	}
	var backupSched scheduleSnapshot
	if err := json.Unmarshal(backupDoc.Extensions["schedule"], &backupSched); err != nil {
		t.Fatal(err)
	}
	if len(backupSched.Plans) != 5 || len(backupSched.Runs) != 2 {
		t.Errorf("backup schedule plans=%d runs=%d, want 5/2", len(backupSched.Plans), len(backupSched.Runs))
	}
	var backupMem memoryStoreRecord
	if err := json.Unmarshal(backupDoc.Extensions["memory"], &backupMem); err != nil {
		t.Fatal(err)
	}
	if len(backupMem.Candidates) != 5 {
		t.Errorf("backup memory candidates = %d, want 5", len(backupMem.Candidates))
	}
	var backupBroken struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(backupDoc.Extensions["zz-broken"], &backupBroken); err != nil || backupBroken.Value != "原始状态" {
		t.Errorf("backup failing extension = %s (err %v)", backupDoc.Extensions["zz-broken"], err)
	}
	if got := wsTestReadDoc(t, path); got.Version != WorkspaceVersion {
		t.Errorf("reset file version = %d, want %d", got.Version, WorkspaceVersion)
	}

	// Reload through the real extension interfaces: defaults restored.
	a2, st2 := wsTestAttach(t, path)
	if s := st2.Status(); s.LastError != "" || s.ReadOnly || !s.Loaded {
		t.Fatalf("reload after reset status = %+v", s)
	}
	sched2 := scheduleStoreFor(a2)
	mem2 := memoryStoreFor(a2)
	if len(sched2.Plans) != 3 || len(sched2.Runs) != 0 {
		t.Errorf("reloaded schedule plans=%d runs=%d, want defaults 3/0", len(sched2.Plans), len(sched2.Runs))
	}
	if len(mem2.Candidates()) != 3 {
		t.Errorf("reloaded memory candidates = %d, want defaults 3", len(mem2.Candidates()))
	}
	if got := a2.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("reloaded draft after reset = %q", got)
	}
}

func TestWorkspaceResetBackupRenameFailurePreservesRealStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset-rename.json")
	a, st := wsTestAttach(t, path)
	st.debounce = time.Hour
	sched := scheduleStoreFor(a)
	mem := memoryStoreFor(a)

	plan, err := sched.CreatePlan("锁定测试计划", scheduleKindRepeat, "0 9 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sched.RunNow(plan.ID); !ok {
		t.Fatal("first run failed")
	}
	if _, ok := sched.RunNow(plan.ID); !ok {
		t.Fatal("second run failed")
	}
	mem.AddCandidate(MemoryCandidate{Title: "锁定前候选", Detail: "本地模拟候选"})
	a.Demo().SetDraft(SessionMioMain, "落盘草稿")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	original := wsTestReadBytes(t, path)

	a.Demo().SetDraft(SessionMioMain, "未落盘修改")
	if _, err := sched.CreatePlan("未落盘计划", scheduleKindOnce, "", time.Date(2027, 1, 2, 11, 0, 0, 0, scheduleZone), SessionDev, "eng", scheduleOutcomeOK); err != nil {
		t.Fatal(err)
	}
	mem.AddCandidate(MemoryCandidate{Title: "锁定前未落盘候选", Detail: "尚未写盘"})

	origRename := renameWorkspaceFile
	renameWorkspaceFile = func(oldPath, newPath string) error {
		if oldPath == path && strings.HasPrefix(newPath, path+".bak") {
			return errors.New("simulated share lock")
		}
		return origRename(oldPath, newPath)
	}
	demoPtr := a.Demo()
	sessPtr := a.Demo().Session(SessionMioMain)
	err = st.Reset()
	renameWorkspaceFile = origRename
	if err == nil || !strings.Contains(err.Error(), "simulated share lock") {
		t.Fatalf("Reset with locked backup rename = %v, want simulated share lock", err)
	}
	if a.Demo() != demoPtr || a.Demo().Session(SessionMioMain) != sessPtr {
		t.Errorf("backup failure rebuilt untouched Demo or session pointers")
	}
	if got := a.Demo().Draft(SessionMioMain); got != "未落盘修改" {
		t.Errorf("draft after backup failure = %q", got)
	}
	if len(sched.Plans) != 5 || len(sched.Runs) != 2 {
		t.Errorf("schedule after backup failure: plans=%d runs=%d, want 5/2", len(sched.Plans), len(sched.Runs))
	}
	if len(mem.Candidates()) != 5 {
		t.Errorf("memory candidates after backup failure = %d, want 5", len(mem.Candidates()))
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original file changed by backup failure")
	}
	if s := st.Status(); !s.ReadOnly || !strings.Contains(s.LastError, "simulated share lock") {
		t.Errorf("status after backup failure = %+v", s)
	}
	if err := flushWorkspaceOnExit(a); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("exit flush after backup failure = %v, want ErrWorkspaceReadOnly", err)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original file changed by exit flush after backup failure")
	}

	if err := st.Reset(); err != nil {
		t.Fatalf("retry reset after unlock: %v", err)
	}
	if s := st.Status(); s.ReadOnly || s.LastError != "" || s.BackupPath == "" {
		t.Fatalf("status after retry reset = %+v", s)
	}
	backupDoc := wsTestReadDoc(t, st.Status().BackupPath)
	var backupDemo Demo
	if err := json.Unmarshal(backupDoc.Demo.State, &backupDemo); err != nil {
		t.Fatal(err)
	}
	if got := backupDemo.Draft(SessionMioMain); got != "未落盘修改" {
		t.Errorf("backup draft = %q, want pending pre-reset draft", got)
	}
	var backupSched scheduleSnapshot
	if err := json.Unmarshal(backupDoc.Extensions["schedule"], &backupSched); err != nil {
		t.Fatal(err)
	}
	if len(backupSched.Plans) != 5 || len(backupSched.Runs) != 2 {
		t.Errorf("backup schedule plans=%d runs=%d, want 5/2", len(backupSched.Plans), len(backupSched.Runs))
	}
	var backupMem memoryStoreRecord
	if err := json.Unmarshal(backupDoc.Extensions["memory"], &backupMem); err != nil {
		t.Fatal(err)
	}
	if len(backupMem.Candidates) != 5 {
		t.Errorf("backup memory candidates = %d, want 5", len(backupMem.Candidates))
	}
}

func TestWorkspaceResetFreshWriteFailureKeepsOriginalAndPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset-write-fail.json")
	a, st := wsTestAttach(t, path)
	st.debounce = time.Hour
	sched := scheduleStoreFor(a)
	mem := memoryStoreFor(a)
	a.Demo().SetDraft(SessionMioMain, "旧草稿")
	if _, err := sched.CreatePlan("旧计划", scheduleKindRepeat, "0 8 * * *", time.Time{}, SessionMioMain, "mio", scheduleOutcomeOK); err != nil {
		t.Fatal(err)
	}
	mem.AddCandidate(MemoryCandidate{Title: "旧候选", Detail: "本地模拟候选"})
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	original := wsTestReadBytes(t, path)

	a.Demo().SetDraft(SessionMioMain, "新未落盘草稿")
	mem.AddCandidate(MemoryCandidate{Title: "新未落盘候选", Detail: "尚未写盘"})

	origRename := renameWorkspaceFile
	failed := false
	renameWorkspaceFile = func(oldPath, newPath string) error {
		if !failed && newPath == path && strings.Contains(filepath.Base(oldPath), ".tmp") {
			failed = true
			return errors.New("simulated fresh write failure")
		}
		return origRename(oldPath, newPath)
	}
	demoPtr := a.Demo()
	err := st.Reset()
	renameWorkspaceFile = origRename
	if err == nil || !strings.Contains(err.Error(), "simulated fresh write failure") {
		t.Fatalf("Reset with fresh write failure = %v, want simulated fresh write failure", err)
	}
	if a.Demo() != demoPtr {
		t.Errorf("fresh write failure rebuilt untouched Demo pointer")
	}
	if got := a.Demo().Draft(SessionMioMain); got != "新未落盘草稿" {
		t.Errorf("draft after fresh write failure = %q", got)
	}
	if len(sched.Plans) != 4 || len(mem.Candidates()) != 5 {
		t.Errorf("extensions after fresh write failure: plans=%d candidates=%d, want 4/5", len(sched.Plans), len(mem.Candidates()))
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original bytes replaced after fresh write failure")
	}
	if _, err := os.Stat(path + ".bak"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("merged original backup left behind after fresh write failure: %v", err)
	}
	if s := st.Status(); !s.ReadOnly || !strings.Contains(s.LastError, "simulated fresh write failure") {
		t.Errorf("status after fresh write failure = %+v", s)
	}
	if err := flushWorkspaceOnExit(a); !errors.Is(err, ErrWorkspaceReadOnly) {
		t.Errorf("exit flush after fresh write failure = %v, want ErrWorkspaceReadOnly", err)
	}
	if got := wsTestReadBytes(t, path); string(got) != string(original) {
		t.Errorf("original bytes changed by exit flush")
	}

	if err := st.Reset(); err != nil {
		t.Fatalf("retry reset: %v", err)
	}
	backupDoc := wsTestReadDoc(t, st.Status().BackupPath)
	var backupDemo Demo
	if err := json.Unmarshal(backupDoc.Demo.State, &backupDemo); err != nil {
		t.Fatal(err)
	}
	if got := backupDemo.Draft(SessionMioMain); got != "新未落盘草稿" {
		t.Errorf("backup draft after retry = %q, want pending pre-reset draft", got)
	}
	var backupMem memoryStoreRecord
	if err := json.Unmarshal(backupDoc.Extensions["memory"], &backupMem); err != nil {
		t.Fatal(err)
	}
	if len(backupMem.Candidates) != 5 {
		t.Errorf("backup memory candidates = %d, want 5", len(backupMem.Candidates))
	}
}

func TestWorkspaceResetFailureRestoresReadOnlyBadFileBytes(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"corrupt json", "{not valid json"},
		{"future version", `{"version":99,"futureField":{"a":1},"demo":{"state":{}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "readonly-bad.json")
			original := []byte(tc.content)
			if err := os.WriteFile(path, original, 0o644); err != nil {
				t.Fatal(err)
			}
			a, st := wsTestAttach(t, path)
			if s := st.Status(); !s.ReadOnly {
				t.Fatalf("bad file status = %+v, want read-only", s)
			}
			origRename := renameWorkspaceFile
			failed := false
			renameWorkspaceFile = func(oldPath, newPath string) error {
				if !failed && newPath == path && strings.Contains(filepath.Base(oldPath), ".tmp") {
					failed = true
					return errors.New("simulated initial write failure")
				}
				return origRename(oldPath, newPath)
			}
			err := st.Reset()
			renameWorkspaceFile = origRename
			if err == nil || !strings.Contains(err.Error(), "simulated initial write failure") {
				t.Fatalf("Reset on bad file with write failure = %v", err)
			}
			if got := wsTestReadBytes(t, path); string(got) != string(original) {
				t.Errorf("bad file bytes changed after failed reset: %q", got)
			}
			if _, err := os.Stat(path + ".bak"); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("failed reset left a backup behind: %v", err)
			}
			if s := st.Status(); !s.ReadOnly || s.LastError == "" {
				t.Errorf("status after failed bad-file reset = %+v", s)
			}
			if err := flushWorkspaceOnExit(a); !errors.Is(err, ErrWorkspaceReadOnly) {
				t.Errorf("exit flush after failed bad-file reset = %v", err)
			}
			if got := wsTestReadBytes(t, path); string(got) != string(original) {
				t.Errorf("bad file bytes changed by exit flush")
			}

			if err := st.Reset(); err != nil {
				t.Fatalf("retry reset on bad file: %v", err)
			}
			s := st.Status()
			if s.ReadOnly || s.LastError != "" || s.BackupPath == "" {
				t.Fatalf("status after bad-file retry = %+v", s)
			}
			if got := wsTestReadBytes(t, s.BackupPath); string(got) != string(original) {
				t.Errorf("backup did not preserve bad file bytes: %q", got)
			}
			if got := wsTestReadDoc(t, path); got.Version != WorkspaceVersion {
				t.Errorf("reset bad file version = %d, want %d", got.Version, WorkspaceVersion)
			}
		})
	}
}
