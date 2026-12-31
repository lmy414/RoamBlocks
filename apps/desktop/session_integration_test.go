package main

// #139 集成自测：历史面板最后一页的原始条目、标签新建与管理、草稿/附件/
// 滚动/未读、离线发送保留、归档恢复与重启直接进入续聊。全部使用隔离临时
// 工作台文件，不接触真实用户数据和外部服务。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func session139Tester(t *testing.T, a *App, w, h float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 19, 6, 0, 0, time.Local),
	})
	t.Cleanup(tt.Close)
	return tt
}

func session139AttachInput(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click("添加附件"); err != nil {
		t.Fatalf("open attachments: %v", err)
	}
	tt.Frame()
	if err := tt.Click(name); err != nil {
		t.Fatalf("attach %s: %v", name, err)
	}
	tt.Frame()
}

func session139HasTab(tt *ui.Tester, title string) bool {
	_, ok := tt.AccessByRole(ui.RoleTab, title)
	return ok
}

func session139SwitchViaMenu(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	if err := tt.Click("新建工作会话"); err != nil {
		t.Fatalf("open plus menu: %v", err)
	}
	tt.Frame()
	item, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, title)
	if !ok {
		t.Fatalf("menu session %q missing", title)
	}
	tt.ClickAt(item.Bounds.Center())
	tt.Frame()
}

func session139RevealHistoryRow(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 12; i++ {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		list, lok := tt.Find("会话历史列表")
		if ok && lok && info.Bounds.Y >= list.Y-1 && info.Bounds.Y+info.Bounds.H <= list.Y+list.H+1 {
			return info
		}
		if !lok {
			t.Fatalf("history list missing")
		}
		tt.Scroll(ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}, 0, 600)
		tt.Frame()
	}
	t.Fatalf("history row %q not revealed", label)
	return ui.AccessInfo{}
}

// TestHistoryLastEntryUIAttachmentsOfflineArchiveAndRestart covers the user
// path: 统筹 -> 全部 144 条 -> page 6 last entry -> continue chatting ->
// attach a synthetic file -> offline send keeps it -> switch tab -> archive and
// restore -> restart directly into the session without clicking history again
// -> continue chatting with the preserved draft and attachment.
func TestHistoryLastEntryUIAttachmentsOfflineArchiveAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issue139-ui.json")
	a, st := sessionWorkspaceAttach(t, path)
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	a.startAt(2)
	tt := session139Tester(t, a, 1440, 900)

	d.SetHistoryScope(HistoryScopeAll)
	d.SetHistoryPage(6)
	tt.Frame()
	v := d.HistoryView()
	if v.Total != 144 || len(v.Items) == 0 {
		t.Fatalf("all history page 6 = %+v", v)
	}
	last := v.Items[len(v.Items)-1]
	if last.ID != "h-220" {
		t.Fatalf("144th entry = %+v, want h-220", last)
	}
	rowInfo := session139RevealHistoryRow(t, tt, p02HistoryRowLabel(last))
	tt.ClickAt(rowInfo.Bounds.Center())
	tt.Frame()
	sess := d.Session(d.SessionID)
	if sess == nil || a.Page() != 2 || d.SessionID == SessionCoord {
		t.Fatalf("open 144th: page=%d session=%q sess=%+v", a.Page(), d.SessionID, sess)
	}
	sid := sess.ID
	entry := d.historyEntryByID("h-220")
	if entry == nil || entry.SessionID != sid {
		t.Fatalf("h-220 link = %+v, want %s", entry, sid)
	}
	if !tt.HasText(last.Title) {
		t.Fatalf("opened conversation missing title %q: %q", last.Title, tt.Texts())
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第144条UI续聊")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(sess.Messages) != 3 || !strings.Contains(composerMessageText(sess.Messages[1]), "第144条UI续聊") {
		t.Fatalf("144th continue messages = %+v", sess.Messages)
	}

	// Attach a synthetic file, write a draft, then try to send while offline:
	// the draft and attachment stay in this session's workspace state.
	session139AttachInput(t, tt, "guard.log")
	if !tt.HasText("移除附件 guard.log") {
		t.Fatalf("guard.log chip missing: %q", tt.Texts())
	}
	tt.Type("离线保留的草稿")
	composerSetOffline(a, true)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if d.Draft(sid) != "离线保留的草稿" {
		t.Fatalf("offline draft = %q", d.Draft(sid))
	}
	if atts := w.Attachments(sid); len(atts) != 1 || atts[0].Name != "guard.log" {
		t.Fatalf("offline attachments = %+v", atts)
	}
	composerSetOffline(a, false)
	tt.Frame()

	// Switch to the Mio tab and back: this session keeps its draft and chip.
	mioInfo, ok := tt.AccessByRole(ui.RoleButton, "Mio")
	if !ok {
		t.Fatal("Mio home tab missing")
	}
	tt.ClickAt(mioInfo.Bounds.Center())
	tt.Frame()
	if d.SessionID != SessionMioMain {
		t.Fatalf("switch to Mio: %q", d.SessionID)
	}
	session139SwitchViaMenu(t, tt, last.Title)
	if d.SessionID != sid {
		t.Fatalf("switch back: %q want %q", d.SessionID, sid)
	}
	if !tt.HasText("离线保留的草稿") || !tt.HasText("移除附件 guard.log") {
		t.Fatalf("draft/attachment lost after switch: %q", tt.Texts())
	}

	// Right-click the tab -> archive keeps draft and attachment; the archived
	// session is then restored from the plus menu's archived section.
	tabInfo, ok := tt.AccessByRole(ui.RoleTab, last.Title)
	if !ok {
		t.Fatalf("history session tab %q missing", last.Title)
	}
	tt.RightClickAt(tabInfo.Bounds.Center())
	if got := tt.Menu(); len(got) == 0 {
		t.Fatal("tab context menu did not open")
	}
	if err := tt.ChooseMenuItem("归档会话"); err != nil {
		t.Fatalf("archive session: %v", err)
	}
	tt.Frame()
	if !d.SessionArchived(sid) || session139HasTab(tt, last.Title) {
		t.Fatalf("archived state/tab mismatch: archived=%v tab=%v", d.SessionArchived(sid), session139HasTab(tt, last.Title))
	}
	if d.Draft(sid) != "离线保留的草稿" || len(w.Attachments(sid)) != 1 {
		t.Fatal("archive dropped draft or attachment")
	}
	if err := tt.Click("新建工作会话"); err != nil {
		t.Fatalf("open plus menu: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("已归档会话") {
		t.Fatalf("archived section missing: %q", tt.Texts())
	}
	if err := tt.Click(last.Title); err != nil {
		t.Fatalf("restore archived session: %v", err)
	}
	tt.Frame()
	if d.SessionArchived(sid) || !session139HasTab(tt, last.Title) || d.SessionID != sid {
		t.Fatalf("restore failed: archived=%v tab=%v session=%q", d.SessionArchived(sid), session139HasTab(tt, last.Title), d.SessionID)
	}
	if !tt.HasText("离线保留的草稿") || !tt.HasText("移除附件 guard.log") {
		t.Fatalf("draft/attachment lost after archive+restore: %q", tt.Texts())
	}

	// Leave a draft for another session to verify restart does not cross.
	if !w.SetDraft(SessionBotMain, "旧 Bot 草稿") {
		t.Fatal("set old bot draft failed")
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// Restart ordinary launch directly into the restored page/session without
	// clicking history first; the composer restores the attachment and draft
	// and can continue the conversation.
	a2, st2 := sessionWorkspaceAttach(t, path)
	if st2.Status().ReadOnly || !st2.Status().Loaded {
		t.Fatalf("restart store status = %+v", st2.Status())
	}
	openRestoredWorkspacePage(a2)
	if a2.Page() != 2 {
		t.Fatalf("restored page = %d, want 2", a2.Page())
	}
	tt2 := session139Tester(t, a2, 1440, 900)
	d2 := a2.Demo()
	if d2.SessionID != sid || a2.CurrentSessionID() != sid {
		t.Fatalf("restored active session = %q/%q, want %q", d2.SessionID, a2.CurrentSessionID(), sid)
	}
	if !tt2.HasText(last.Title) || !tt2.HasText("离线保留的草稿") || !tt2.HasText("移除附件 guard.log") {
		t.Fatalf("restored view missing title/draft/attachment: %q", tt2.Texts())
	}
	if d2.Draft(SessionBotMain) != "旧 Bot 草稿" {
		t.Fatalf("other session draft changed: %q", d2.Draft(SessionBotMain))
	}
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	sess2 := d2.Session(sid)
	if sess2 == nil {
		t.Fatalf("restored session %q missing", sid)
	}
	lastUser := ""
	for i := len(sess2.Messages) - 1; i >= 0; i-- {
		if sess2.Messages[i] != nil && sess2.Messages[i].Origin == OriginUser {
			lastUser = composerMessageText(sess2.Messages[i])
			break
		}
	}
	if !strings.Contains(lastUser, "离线保留的草稿") || !strings.Contains(lastUser, "附件：guard.log") {
		t.Fatalf("restored continuation = %q", lastUser)
	}
	if len(sessionWorkspaceFor(a2).Attachments(sid)) != 0 {
		t.Fatal("attachment not cleared after restored send")
	}
	entry2 := d2.historyEntryByID("h-220")
	if entry2 == nil || entry2.ID != "h-220" || entry2.SessionID != sid {
		t.Fatalf("restored history link = %+v", entry2)
	}
	d2.SetHistoryScope(HistoryScopeAll)
	if got := d2.HistoryView().Total; got != 144 {
		t.Fatalf("restored all history total = %d, want 144", got)
	}
}

// TestTabsNewManageAndDraftIsolation covers the plus menu's new session,
// tab switch/close/restore, context-menu rename, archive/restore and delete
// confirmation, with drafts and attachments isolated per session.
func TestTabsNewManageAndDraftIsolation(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	a.startAt(1)
	tt := session139Tester(t, a, 1440, 900)

	if err := tt.Click("新建工作会话"); err != nil {
		t.Fatalf("open plus menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("新建会话"); err != nil {
		t.Fatalf("new session menu item: %v", err)
	}
	tt.Frame()
	created := d.Session(d.SessionID)
	if created == nil || created.ID == SessionMioMain || len(w.OpenTabs()) != 6 {
		t.Fatalf("new session = %+v open=%d", created, len(w.OpenTabs()))
	}
	if a.Page() != 10 {
		t.Fatalf("new executor session page = %d, want 10", a.Page())
	}
	if e := d.historyEntryByID(SessionHistoryEntryID(created.ID)); e == nil || e.SessionID != created.ID || e.Title != created.Title {
		t.Fatalf("new session history entry = %+v", e)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("新标签草稿")
	session139AttachInput(t, tt, "sidebar.diff")
	tt.Frame()
	if !tt.HasText("新标签草稿") || !tt.HasText("移除附件 sidebar.diff") {
		t.Fatalf("new tab draft/attachment missing: %q", tt.Texts())
	}

	// Switch to another session and back keeps them.
	other, ok := tt.AccessByRole(ui.RoleTab, "统筹")
	if !ok {
		t.Fatal("coord tab missing")
	}
	tt.ClickAt(other.Bounds.Center())
	tt.Frame()
	if d.Draft(SessionCoord) != "" || len(w.Attachments(SessionCoord)) != 0 {
		t.Fatal("new tab draft/attachment leaked to coord")
	}
	session139SwitchViaMenu(t, tt, created.Title)
	if !tt.HasText("新标签草稿") || !tt.HasText("移除附件 sidebar.diff") {
		t.Fatalf("new tab state lost after switch: %q", tt.Texts())
	}

	// Close the active new tab -> neighbor switches; restore from plus menu.
	if err := tt.Click("关闭" + created.Title); err != nil {
		t.Fatalf("close button for %q: %v", created.Title, err)
	}
	tt.Frame()
	if session139HasTab(tt, created.Title) {
		t.Fatal("new tab still shown after close")
	}
	if !sessionWorkspaceContains(w.ClosedSessionIDs(), created.ID) {
		t.Fatalf("closed list = %v", w.ClosedSessionIDs())
	}
	if err := tt.Click("新建工作会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("最近关闭") {
		t.Fatalf("closed section missing: %q", tt.Texts())
	}
	if err := tt.Click(created.Title); err != nil {
		t.Fatalf("restore closed tab: %v", err)
	}
	tt.Frame()
	if d.SessionID != created.ID || !session139HasTab(tt, created.Title) {
		t.Fatalf("restored tab: session=%q", d.SessionID)
	}
	if !tt.HasText("新标签草稿") || !tt.HasText("移除附件 sidebar.diff") {
		t.Fatalf("restored tab lost state: %q", tt.Texts())
	}

	// Context menu rename -> dialog -> tab and history title update.
	tabInfo, _ := tt.AccessByRole(ui.RoleTab, created.Title)
	tt.RightClickAt(tabInfo.Bounds.Center())
	if err := tt.ChooseMenuItem("重命名…"); err != nil {
		t.Fatalf("open rename: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("重命名会话") {
		t.Fatalf("rename dialog missing: %q", tt.Texts())
	}
	if err := tt.Focus("会话名称"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("改名后的会话")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save rename: %v", err)
	}
	tt.Frame()
	if created.Title != "改名后的会话" {
		t.Fatalf("renamed title = %q", created.Title)
	}
	if e := d.historyEntryByID(SessionHistoryEntryID(created.ID)); e == nil || e.Title != "改名后的会话" {
		t.Fatalf("history title after rename = %+v", e)
	}
	if !session139HasTab(tt, "改名后的会话") {
		t.Fatal("renamed tab missing")
	}
	if d.Draft(created.ID) != "新标签草稿" || len(w.Attachments(created.ID)) != 1 {
		t.Fatal("rename dropped draft or attachment")
	}

	// Archive and restore from plus menu.
	tabInfo, _ = tt.AccessByRole(ui.RoleTab, "改名后的会话")
	tt.RightClickAt(tabInfo.Bounds.Center())
	if err := tt.ChooseMenuItem("归档会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.SessionArchived(created.ID) || session139HasTab(tt, "改名后的会话") {
		t.Fatal("archive did not hide tab")
	}
	if err := tt.Click("新建工作会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("改名后的会话"); err != nil {
		t.Fatalf("restore archived: %v", err)
	}
	tt.Frame()
	if d.SessionArchived(created.ID) || !session139HasTab(tt, "改名后的会话") {
		t.Fatal("restore did not reopen tab")
	}
	if d.Draft(created.ID) != "新标签草稿" || len(w.Attachments(created.ID)) != 1 {
		t.Fatal("restore dropped draft or attachment")
	}

	// Fixed built-in sessions keep archive/delete disabled in the menu.
	fixed, ok := tt.AccessByRole(ui.RoleTab, "统筹")
	if !ok {
		t.Fatal("coord tab missing")
	}
	tt.RightClickAt(fixed.Bounds.Center())
	menu := tt.SystemMenu()
	if menu == nil {
		t.Fatal("built-in tab context menu did not open")
	}
	enabled := map[string]bool{}
	for _, it := range menu.Items {
		enabled[it.Label] = it.Enabled
	}
	if enabled["归档会话"] || enabled["删除会话"] {
		t.Fatalf("built-in menu must keep archive/delete disabled: %v", tt.Menu())
	}
	tt.CloseMenu()
	tt.Frame()

	// Delete the user-created session through the confirmation dialog.
	if d.SessionID != created.ID {
		if err := w.SwitchTab(created.ID); err != nil {
			t.Fatal(err)
		}
		if !a.OpenSession(created.ID) {
			t.Fatal("open created session failed")
		}
		tt.Frame()
	}
	tabInfo, _ = tt.AccessByRole(ui.RoleTab, "改名后的会话")
	tt.RightClickAt(tabInfo.Bounds.Center())
	if err := tt.ChooseMenuItem("删除会话"); err != nil {
		t.Fatalf("open delete: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("删除会话") {
		t.Fatalf("delete confirm missing: %q", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tt.Frame()
	if d.Session(created.ID) != nil || d.Draft(created.ID) != "" || session139HasTab(tt, "改名后的会话") {
		t.Fatalf("delete failed: session=%+v", d.Session(created.ID))
	}
	if len(w.Attachments(created.ID)) != 0 || w.Unread(created.ID) != 0 {
		t.Fatal("delete left session meta")
	}
	if e := d.historyEntryByID(SessionHistoryEntryID(created.ID)); e != nil {
		t.Fatalf("delete left history entry %+v", e)
	}
	// Other sessions remain intact.
	if d.Draft(SessionMioMain) != "" || d.Session(SessionMioMain) == nil {
		t.Fatal("delete damaged other sessions")
	}
}

// TestSessionScrollPersistsAcrossSwitchAndRestart verifies the chat scroll
// binding records a session's own offset while scrolling, restores it after
// switching sessions and keeps it after an isolated workspace restart.
func TestSessionScrollPersistsAcrossSwitchAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issue139-scroll.json")
	a, st := sessionWorkspaceAttach(t, path)
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	sess, err := w.NewSession(ContactBotID, RoleExecutor, "滚动会话")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		if !d.AppendMessage(sess.ID, &Message{FromUser: true, Blocks: []Block{prose("本地模拟长对话 " + string(rune('A'+i%26)))}}) {
			t.Fatal("append scroll message failed")
		}
	}
	if !a.OpenSession(sess.ID) {
		t.Fatal("open scroll session failed")
	}
	tt := session139Tester(t, a, 1440, 900)
	tt.Frame()
	// Wheel over the dynamic chat column (main card middle).
	tt.Scroll(ui.Point{X: 560, Y: 380}, 0, 900)
	tt.Frame()
	saved := w.ScrollOffset(sess.ID)
	if saved <= 0 {
		t.Fatalf("scroll offset not saved: %v", saved)
	}
	// Switch to Mio and back: the same session scroll state returns.
	if !a.OpenSession(SessionMioMain) {
		t.Fatal("switch to Mio failed")
	}
	tt.Frame()
	if w.ScrollOffset(SessionMioMain) != 0 {
		t.Fatalf("Mio inherited another session scroll: %v", w.ScrollOffset(SessionMioMain))
	}
	if !a.OpenSession(sess.ID) {
		t.Fatal("switch back failed")
	}
	tt.Frame()
	if got := float64(w.chatScrollState(sess.ID).Y()); got <= 0 {
		t.Fatalf("scroll state not restored after switch: %v", got)
	}
	saved = w.ScrollOffset(sess.ID)
	if saved <= 0 {
		t.Fatalf("saved scroll lost after switch: %v", saved)
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// Restart directly into the restored session: scroll offset comes back.
	a2, st2 := sessionWorkspaceAttach(t, path)
	if st2.Status().ReadOnly || !st2.Status().Loaded {
		t.Fatalf("restart status = %+v", st2.Status())
	}
	openRestoredWorkspacePage(a2)
	tt2 := session139Tester(t, a2, 1440, 900)
	tt2.Frame()
	if a2.CurrentSessionID() != sess.ID {
		t.Fatalf("restored scroll session = %q, want %q", a2.CurrentSessionID(), sess.ID)
	}
	w2 := sessionWorkspaceFor(a2)
	if got := w2.ScrollOffset(sess.ID); got != saved {
		t.Fatalf("restored saved offset = %v, want %v", got, saved)
	}
	if got := float64(w2.chatScrollState(sess.ID).Y()); got <= 0 {
		t.Fatalf("restored scroll position not applied: %v", got)
	}
}

// TestSessionCapture139 renders a synthetic 1440×900 frame for the PR: the
// 144-entry history panel on its last page, the opened 144th conversation
// continuing locally with a preserved draft and synthetic attachment chip.
// MIO_CAPTURE_139 writes docs/images/desktop/issue-139.png.
func TestSessionCapture139(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_139")
	if out == "" {
		t.Skip("set MIO_CAPTURE_139=<path.png> to write the issue #139 screenshot")
	}
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	a.startAt(2)
	d.SetHistoryScope(HistoryScopeAll)
	d.SetHistoryPage(6)
	tt := session139Tester(t, a, 1440, 900)
	sess, err := w.OpenHistory("h-220")
	if err != nil {
		t.Fatal(err)
	}
	if !a.OpenSession(sess.ID) {
		t.Fatal("open history session failed")
	}
	tt.Frame()
	// A local continuation and a preserved offline draft + attachment.
	if err := w.SendMessage(sess.ID, "继续这条历史的本地模拟续聊", "这是本地模拟回复：历史、标签和草稿都关联同一条会话，不会连接真实服务。"); err != nil {
		t.Fatal(err)
	}
	w.SetDraft(sess.ID, "草稿与附件在切换和重启后保留")
	at, _ := ChatAttachmentByName("guard.log")
	if err := w.ToggleAttachment(sess.ID, at); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// Scroll the history list to its last page's last rows and settle the
	// composer's draft signal for the screenshot.
	if list, ok := tt.Find("会话历史列表"); ok {
		tt.Scroll(ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}, 0, 2000)
		tt.Frame()
	}
	tt.Frame()
	if !tt.HasText("草稿与附件在切换和重启后保留") || !tt.HasText("移除附件 guard.log") {
		t.Fatalf("capture state missing: %q", tt.Texts())
	}
	img := tt.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("capture size = %v", img.Rect)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestOfflineAttachmentAndPendingRequestPersistRestart verifies that after
// merging #138 a blocked offline send keeps its synthetic attachment, draft
// and pending request id across a restart, survives a failed reconnect, and
// delivers exactly one user message and one reply after reconnecting.
func TestOfflineAttachmentAndPendingRequestPersistRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issue139-offline-request.json")
	a, st := sessionWorkspaceAttach(t, path)
	w := sessionWorkspaceFor(a)
	sess, err := w.NewSession(ContactBotID, RoleExecutor, "离线待重试会话")
	if err != nil {
		t.Fatal(err)
	}
	if !a.OpenSession(sess.ID) {
		t.Fatal("open offline session failed")
	}
	tt := session139Tester(t, a, 1440, 900)
	session139AttachInput(t, tt, "guard.log")
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("离线待重试正文")
	composerSetOffline(a, true)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.Demo().Session(sess.ID).Messages) != 0 {
		t.Fatal("offline send appended a message")
	}
	conn := connectionStoreFor(a)
	if !conn.Offline() || len(conn.Requests) != 1 || conn.Requests[0].SessionID != sess.ID {
		t.Fatalf("offline request not recorded: offline=%v requests=%+v", conn.Offline(), conn.Requests)
	}
	reqID := conn.Requests[0].ID
	if a.Demo().Draft(sess.ID) != "离线待重试正文" || len(w.Attachments(sess.ID)) != 1 {
		t.Fatal("offline send did not keep draft/attachment")
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// Restart directly into the restored session while still offline.
	a2, st2 := sessionWorkspaceAttach(t, path)
	if st2.Status().ReadOnly || !st2.Status().Loaded {
		t.Fatalf("restart status = %+v", st2.Status())
	}
	openRestoredWorkspacePage(a2)
	tt2 := session139Tester(t, a2, 1440, 900)
	d2 := a2.Demo()
	w2 := sessionWorkspaceFor(a2)
	conn2 := connectionStoreFor(a2)
	if !conn2.Offline() {
		t.Fatal("restart lost offline state")
	}
	if len(conn2.Requests) != 1 || conn2.Requests[0].ID != reqID || conn2.Requests[0].SessionID != sess.ID {
		t.Fatalf("restart lost pending request: %+v", conn2.Requests)
	}
	if d2.Draft(sess.ID) != "离线待重试正文" || len(w2.Attachments(sess.ID)) != 1 {
		t.Fatalf("restart lost offline draft/attachment: draft=%q atts=%+v", d2.Draft(sess.ID), w2.Attachments(sess.ID))
	}
	if !tt2.HasText("离线待重试正文") || !tt2.HasText("移除附件 guard.log") {
		t.Fatalf("restarted composer missing draft/attachment: %q", tt2.Texts())
	}

	// Failed reconnect keeps everything and asks for retry.
	connectionSetFailNext(a2, true)
	if connectionReconnect(a2) {
		t.Fatal("simulated reconnect failure did not fail")
	}
	tt2.Frame()
	if conn2.Online() || d2.Draft(sess.ID) != "离线待重试正文" || len(w2.Attachments(sess.ID)) != 1 {
		t.Fatal("failed reconnect dropped draft or attachment")
	}
	if !connectionReconnect(a2) {
		t.Fatal("second reconnect did not recover")
	}
	tt2.Frame()
	if err := tt2.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	got := d2.Session(sess.ID)
	if got == nil || len(got.Messages) != 2 {
		t.Fatalf("reconnected send produced %d messages, want user+reply: %+v", len(got.Messages), got)
	}
	if user := got.Messages[0]; user.Origin != OriginUser || !strings.Contains(composerMessageText(user), "离线待重试正文") || !strings.Contains(composerMessageText(user), "附件：guard.log") {
		t.Fatalf("sent user message = %+v", got.Messages[0])
	}
	if reply := got.Messages[1]; reply.Origin != OriginMock {
		t.Fatalf("missing simulated reply: %+v", got.Messages[1])
	}
	if len(w2.Attachments(sess.ID)) != 0 || d2.Draft(sess.ID) != "" {
		t.Fatal("successful resend did not clear draft/attachment")
	}
	if len(conn2.Requests) != 1 {
		t.Fatalf("pending request was duplicated: %+v", conn2.Requests)
	}
	tt2.Advance(3 * time.Second)
	tt2.Frame()
	if got2 := d2.Session(sess.ID); len(got2.Messages) != 2 {
		t.Fatalf("reconnect retry duplicated reply: %d messages", len(got2.Messages))
	}
}
