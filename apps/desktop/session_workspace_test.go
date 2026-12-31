package main

// #139 会话历史、标签与独立草稿的模块自测。全部使用本地模拟状态和临时
// 目录里的隔离工作台文件，不接触真实模型、会话、文件或用户配置。

import (
	"path/filepath"
	"strings"
	"testing"
)

func sessionWorkspaceAttach(t *testing.T, path string) (*App, *WorkspaceStore) {
	t.Helper()
	a := NewApp()
	st := attachWorkspaceStore(a, path)
	if st == nil {
		t.Fatal("attachWorkspaceStore returned nil")
	}
	return a, st
}

func sessionWorkspaceHistoryIDs(t *testing.T, d *Demo) []string {
	t.Helper()
	if !d.SetHistoryScope(HistoryScopeAll) {
		t.Fatal("set scope all failed")
	}
	var ids []string
	for page := 1; ; page++ {
		if !d.SetHistoryPage(page) {
			t.Fatalf("set history page %d failed", page)
		}
		v := d.HistoryView()
		for _, e := range v.Items {
			ids = append(ids, e.ID)
		}
		if page >= v.Pages {
			break
		}
	}
	if !d.SetHistoryPage(1) {
		t.Fatal("return to history page 1 failed")
	}
	return ids
}

// TestHistory144EntriesOpenOwnSessionsAndSearch 验证原始 144 条模拟历史都能
// 搜索、打开并关联到各自的稳定会话，除一期显式关联的三条外不复用固定会话 ID。
func TestHistory144EntriesOpenOwnSessionsAndSearch(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()

	ids := sessionWorkspaceHistoryIDs(t, d)
	if len(ids) != 144 {
		t.Fatalf("全部历史 = %d 条，want 144", len(ids))
	}
	if ids[len(ids)-1] != "h-220" {
		t.Fatalf("第 144 条 = %s，want h-220", ids[len(ids)-1])
	}
	preset := map[string]string{
		"h-001": SessionCoord,
		"h-002": SessionReview,
		"h-003": SessionBotMain,
	}
	fixed := map[string]bool{
		SessionMioMain: true, SessionBotMain: true, SessionCoord: true,
		SessionDev: true, SessionReview: true,
	}
	seen := map[string]string{}
	byEntry := map[string]string{}
	for _, id := range ids {
		sess, err := w.OpenHistory(id)
		if err != nil {
			t.Fatalf("打开历史 %s 失败：%v", id, err)
		}
		if want, ok := preset[id]; ok {
			if sess.ID != want {
				t.Fatalf("显式关联历史 %s 会话 = %s，want %s", id, sess.ID, want)
			}
		} else {
			if fixed[sess.ID] {
				t.Fatalf("历史 %s 被映射到固定会话 %s", id, sess.ID)
			}
			if entry := d.historyEntryByID(id); entry == nil || entry.SessionID != sess.ID {
				t.Fatalf("历史 %s 未写回稳定会话关联：%+v", id, entry)
			}
		}
		if prev, dup := seen[sess.ID]; dup {
			t.Fatalf("历史 %s 与 %s 共用会话 %s", prev, id, sess.ID)
		}
		seen[sess.ID] = id
		byEntry[id] = sess.ID
		if len(sess.Messages) == 0 {
			t.Fatalf("历史 %s 的会话没有初始消息", id)
		}
	}
	if len(seen) != 144 {
		t.Fatalf("独立会话数 = %d，want 144", len(seen))
	}
	wantLast := byEntry["h-220"]
	entry := d.historyEntryByID("h-220")
	if entry == nil || entry.SessionID == "" || entry.SessionID != wantLast {
		t.Fatalf("第 144 条关联未保留原始 ID：%+v", entry)
	}
	if got := len(d.History); got != 144 {
		t.Fatalf("打开历史不应新增历史条目：%d", got)
	}

	// 搜索仍命中原始条目，且打开后仍是同一个会话。
	if !d.SetHistoryQuery("周报摘要") {
		t.Fatal("设置搜索词失败")
	}
	view := d.HistoryView()
	if view.Total == 0 {
		t.Fatal("搜索周报摘要没有结果")
	}
	foundMio := false
	for _, e := range view.Items {
		if strings.HasPrefix(e.ID, "hm-") {
			foundMio = true
			sess, err := w.OpenHistory(e.ID)
			if err != nil {
				t.Fatalf("打开 Mio 历史 %s 失败：%v", e.ID, err)
			}
			if sess.ContactID != ContactMioID || d.historyEntryByID(e.ID).SessionID != sess.ID {
				t.Fatalf("Mio 历史会话不符：%+v", sess)
			}
		}
	}
	if !foundMio {
		t.Fatalf("全部范围搜索未包含 Mio 历史：%+v", view.Items)
	}
	d.SetHistoryQuery("")

	// 用户新建会话和项目主会话都能登记为可检索、可继续对话的独立会话。
	created, err := w.NewSession(ContactBotID, RoleExecutor, "每周巡检会话")
	if err != nil {
		t.Fatal(err)
	}
	d.SetHistoryQuery("每周巡检")
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != created.ID || v.Items[0].ID != SessionHistoryEntryID(created.ID) {
		t.Fatalf("新建会话搜索 = %+v", v)
	}
	d.SetHistoryQuery("")
	project, err := d.CreateProject(DefaultProjectConfig("第二项目", "owner/second"))
	if err != nil {
		t.Fatal(err)
	}
	main := d.PrimarySession(project.ID)
	if main == nil {
		t.Fatal("新项目缺少主会话")
	}
	if _, err := w.AdoptSession(main.ID); err != nil {
		t.Fatalf("登记项目主会话失败：%v", err)
	}
	d.SetHistoryQuery("第二项目")
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != main.ID {
		t.Fatalf("项目主会话搜索 = %+v", v)
	}
	if err := w.SwitchTab(main.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.SendMessage(main.ID, "继续项目主会话", "模拟回复"); err != nil {
		t.Fatalf("继续项目主会话失败：%v", err)
	}
	if len(main.Messages) < 2 {
		t.Fatalf("项目主会话消息未追加：%+v", main.Messages)
	}
}

// TestHistoryLastEntryCurrentAndAllContinuesChatAndPersists 验证当前 Bot 与
// 全部范围的末页末条都是第 144 条，打开后能继续聊天并随 #130 存储重启恢复。
func TestHistoryLastEntryCurrentAndAllContinuesChatAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-last.json")
	a, st := sessionWorkspaceAttach(t, path)
	w := sessionWorkspaceFor(a)
	d := a.Demo()

	// 当前 Bot：128 条，第 6 页 126–128。
	d.SetHistoryScope(HistoryScopeCurrentBot)
	if !d.SetHistoryPage(6) {
		t.Fatal("当前 Bot 第 6 页不可用")
	}
	v := d.HistoryView()
	if v.Total != 128 || v.From != 126 || v.To != 128 {
		t.Fatalf("当前 Bot 末页分页 = %+v", v)
	}
	if len(v.Items) == 0 || v.Items[len(v.Items)-1].ID != "h-220" {
		t.Fatalf("当前 Bot 末条 = %+v", v.Items)
	}

	// 全部：144 条，第 6 页 126–144。
	d.SetHistoryScope(HistoryScopeAll)
	if !d.SetHistoryPage(6) {
		t.Fatal("全部范围第 6 页不可用")
	}
	v = d.HistoryView()
	if v.Total != 144 || v.From != 126 || v.To != 144 || v.Pages != 6 {
		t.Fatalf("全部范围末页分页 = %+v", v)
	}
	last := v.Items[len(v.Items)-1]
	if last.ID != "h-220" {
		t.Fatalf("第 144 条 = %+v，want h-220", last)
	}
	beforeFixed := len(d.Session(SessionBotMain).Messages)

	sess, err := w.OpenHistory(last.ID)
	if err != nil {
		t.Fatalf("打开第 144 条失败：%v", err)
	}
	if sess.ID == "" || sess.ID == SessionBotMain || sess.ID == SessionCoord ||
		sess.ID == SessionMioMain || sess.ID == SessionDev || sess.ID == SessionReview {
		t.Fatalf("第 144 条会话 = %q，不能映射到固定会话", sess.ID)
	}
	if e := d.historyEntryByID("h-220"); e == nil || e.SessionID != sess.ID {
		t.Fatalf("第 144 条未写回原条目关联：%+v", e)
	}
	if w.ActiveSessionID() != sess.ID || d.SessionID != sess.ID {
		t.Fatalf("第 144 条未成为当前会话：ws=%q demo=%q", w.ActiveSessionID(), d.SessionID)
	}
	if len(d.Session(SessionBotMain).Messages) != beforeFixed {
		t.Fatal("打开第 144 条改动了固定 Bot 会话消息")
	}

	at, ok := ChatAttachmentByName("guard.log")
	if !ok {
		t.Fatal("缺少合成附件样例")
	}
	if err := w.ToggleAttachment(sess.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := w.SetScrollOffset(sess.ID, 88); err != nil {
		t.Fatal(err)
	}
	if err := w.SendMessage(sess.ID, "继续第 144 条历史", "第 144 条模拟回复"); err != nil {
		t.Fatal(err)
	}
	if got := w.Draft(sess.ID); got != "" {
		t.Fatalf("发送后草稿 = %q", got)
	}
	if got := len(w.Attachments(sess.ID)); got != 0 {
		t.Fatalf("发送后附件未清空：%d", got)
	}
	if len(sess.Messages) != 3 {
		t.Fatalf("第 144 条消息数 = %d，want 3", len(sess.Messages))
	}
	if text := composerMessageText(sess.Messages[1]); text != "继续第 144 条历史\n附件：guard.log" {
		t.Fatalf("用户续聊消息 = %q", text)
	}
	if text := composerMessageText(sess.Messages[2]); text != "第 144 条模拟回复" {
		t.Fatalf("模拟回复 = %q", text)
	}

	// 发送后再留下草稿与附件，验证保存后重启恢复。
	w.SetDraft(sess.ID, "第 144 条保存前草稿")
	at2, _ := ChatAttachmentByName("sidebar.diff")
	if err := w.ToggleAttachment(sess.ID, at2); err != nil {
		t.Fatal(err)
	}
	if err := st.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	a2, st2 := sessionWorkspaceAttach(t, path)
	stStatus := st2.Status()
	if stStatus.ReadOnly || !stStatus.Loaded || stStatus.LastError != "" {
		t.Fatalf("重启存储状态异常：%+v", stStatus)
	}
	w2 := sessionWorkspaceFor(a2)
	d2 := a2.Demo()
	if w2.ActiveSessionID() != sess.ID {
		t.Fatalf("重启后活动会话 = %q，want %q", w2.ActiveSessionID(), sess.ID)
	}
	s2 := d2.Session(sess.ID)
	if s2 == nil {
		t.Fatalf("重启后缺少会话 %q", sess.ID)
	}
	if got := d2.Draft(sess.ID); got != "第 144 条保存前草稿" {
		t.Fatalf("重启后草稿 = %q", got)
	}
	if len(s2.Messages) != 3 || composerMessageText(s2.Messages[2]) != "第 144 条模拟回复" {
		t.Fatalf("重启后消息不符：%+v", s2.Messages)
	}
	if got := w2.ScrollOffset(sess.ID); got != 88 {
		t.Fatalf("重启后滚动 = %v，want 88", got)
	}
	if atts := w2.Attachments(sess.ID); len(atts) != 1 || atts[0].Name != at2.Name {
		t.Fatalf("重启后附件 = %+v", atts)
	}
	if entry := d2.historyEntryByID("h-220"); entry == nil || entry.ID != "h-220" || entry.SessionID != sess.ID {
		t.Fatalf("重启后原始条目关联丢失：%+v", entry)
	}
	fixed := d2.Session(SessionBotMain)
	if fixed == nil || len(fixed.Messages) != beforeFixed || fixed.Draft != "" {
		t.Fatalf("重启后固定会话被串改：%+v", fixed)
	}
}

// TestSessionTabsNewSwitchCloseRestoreAndRename 验证多标签新建、切换、关闭、
// 恢复、改名与每个会话草稿/附件/滚动/未读的隔离保留。
func TestSessionTabsNewSwitchCloseRestoreAndRename(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()

	if got := w.OpenSessionIDs(); len(got) != 5 || w.ActiveSessionID() != SessionMioMain {
		t.Fatalf("初始标签 = %v active=%q", got, w.ActiveSessionID())
	}
	if err := w.CloseTab(SessionMioMain); err == nil {
		t.Fatal("Mio 主标签不应可关闭")
	}
	if err := w.CloseTab(SessionBotMain); err == nil {
		t.Fatal("Bot 主标签不应可关闭")
	}

	s1, err := w.NewSession(ContactBotID, RoleExecutor, "会话甲")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := w.NewSession(ContactBotID, RolePlanner, "会话乙")
	if err != nil {
		t.Fatal(err)
	}
	if s1.ID == s2.ID || w.ActiveSessionID() != s2.ID {
		t.Fatalf("新建标签不符：s1=%s s2=%s active=%s", s1.ID, s2.ID, w.ActiveSessionID())
	}
	if got := w.OpenSessionIDs(); len(got) != 7 {
		t.Fatalf("新建后标签数 = %d，want 7", len(got))
	}
	if d.History[0].ID != SessionHistoryEntryID(s2.ID) || d.History[0].SessionID != s2.ID {
		t.Fatalf("新建会话未生成历史条目：%+v", d.History[0])
	}
	if !d.SetHistoryQuery("会话甲") {
		t.Fatal("搜索新建会话失败")
	}
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != s1.ID {
		t.Fatalf("当前 Bot 搜索新建会话 = %+v", v)
	}
	d.SetHistoryScope(HistoryScopeAll)
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != s1.ID {
		t.Fatalf("全部搜索新建会话 = %+v", v)
	}
	d.SetHistoryQuery("")
	d.SetHistoryScope(HistoryScopeCurrentBot)

	if !w.SetDraft(s1.ID, "甲草稿") || !w.SetDraft(s2.ID, "乙草稿") {
		t.Fatal("设置会话草稿失败")
	}
	at1, _ := ChatAttachmentByName("guard.log")
	at2, _ := ChatAttachmentByName("sidebar.diff")
	if err := w.ToggleAttachment(s1.ID, at1); err != nil {
		t.Fatal(err)
	}
	if err := w.ToggleAttachment(s2.ID, at2); err != nil {
		t.Fatal(err)
	}
	if err := w.SetScrollOffset(s1.ID, 120); err != nil {
		t.Fatal(err)
	}
	if err := w.SetScrollOffset(s2.ID, 456); err != nil {
		t.Fatal(err)
	}
	_ = w.MarkUnread(s1.ID)
	_ = w.MarkUnread(s1.ID)
	if w.Unread(s1.ID) != 2 {
		t.Fatalf("s1 未读 = %d", w.Unread(s1.ID))
	}

	if err := w.SwitchTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if w.ActiveSessionID() != s1.ID || d.SessionID != s1.ID {
		t.Fatalf("切换 s1 失败：active=%q demo=%q", w.ActiveSessionID(), d.SessionID)
	}
	if w.Unread(s1.ID) != 0 || w.Unread(s2.ID) != 0 {
		t.Fatalf("切换后未读 = s1:%d s2:%d", w.Unread(s1.ID), w.Unread(s2.ID))
	}

	// 关闭活动 s1：切到相邻 s2，保留 s1 草稿/附件/滚动。
	if err := w.CloseTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if w.HasOpenTab(s1.ID) {
		t.Fatal("关闭后 s1 仍在打开标签")
	}
	if got := w.ClosedSessionIDs(); len(got) != 1 || got[0] != s1.ID {
		t.Fatalf("最近关闭 = %v", got)
	}
	if w.ActiveSessionID() != s2.ID || d.SessionID != s2.ID {
		t.Fatalf("关闭活动标签后活动 = %q，want %q", w.ActiveSessionID(), s2.ID)
	}
	if w.Draft(s1.ID) != "甲草稿" || w.ScrollOffset(s1.ID) != 120 || len(w.Attachments(s1.ID)) != 1 {
		t.Fatalf("关闭丢失 s1 状态：draft=%q scroll=%v atts=%+v", w.Draft(s1.ID), w.ScrollOffset(s1.ID), w.Attachments(s1.ID))
	}
	if w.Draft(s2.ID) != "乙草稿" || w.ScrollOffset(s2.ID) != 456 || len(w.Attachments(s2.ID)) != 1 {
		t.Fatalf("关闭 s1 影响 s2 状态")
	}

	// 关闭非活动 s2 保持当前活动 mio，移除前的未读保留。
	if err := w.SwitchTab(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	_ = w.MarkUnread(s1.ID)
	_ = w.MarkUnread(s2.ID)
	_ = w.MarkUnread(s2.ID)
	if err := w.CloseTab(s2.ID); err != nil {
		t.Fatal(err)
	}
	if w.ActiveSessionID() != SessionMioMain {
		t.Fatalf("关闭非活动标签改了活动会话：%q", w.ActiveSessionID())
	}
	if w.Unread(s1.ID) != 1 || w.Unread(s2.ID) != 2 {
		t.Fatalf("关闭后未读 = s1:%d s2:%d", w.Unread(s1.ID), w.Unread(s2.ID))
	}
	if got := w.ClosedSessionIDs(); len(got) != 2 || got[0] != s1.ID || got[1] != s2.ID {
		t.Fatalf("最近关闭顺序 = %v", got)
	}

	// 恢复 s1 激活并清 s1 未读，不影响 s2 未读与草稿。
	if err := w.RestoreTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if w.ActiveSessionID() != s1.ID || !w.HasOpenTab(s1.ID) {
		t.Fatalf("恢复 s1 失败：active=%q closed=%v", w.ActiveSessionID(), w.ClosedSessionIDs())
	}
	if w.Unread(s1.ID) != 0 || w.Unread(s2.ID) != 2 {
		t.Fatalf("恢复后未读 = s1:%d s2:%d", w.Unread(s1.ID), w.Unread(s2.ID))
	}
	if w.Draft(s1.ID) != "甲草稿" || len(w.Attachments(s1.ID)) != 1 {
		t.Fatalf("恢复 s1 丢失草稿或附件")
	}
	if err := w.RestoreTab(s2.ID); err != nil {
		t.Fatal(err)
	}
	if w.ActiveSessionID() != s2.ID || w.Unread(s2.ID) != 0 || w.Draft(s2.ID) != "乙草稿" {
		t.Fatalf("恢复 s2 状态不符：active=%q unread=%d draft=%q", w.ActiveSessionID(), w.Unread(s2.ID), w.Draft(s2.ID))
	}
	if err := w.RestoreTab("missing"); err == nil {
		t.Fatal("恢复不存在的标签应失败")
	}

	// 改名同步标签与历史条目标题，不丢草稿和附属状态。
	if err := w.RenameSession(s1.ID, "  "); err == nil {
		t.Fatal("空标题改名应失败")
	}
	if err := w.RenameSession(s1.ID, "  会话甲改名  "); err != nil {
		t.Fatal(err)
	}
	if d.Session(s1.ID).Title != "会话甲改名" {
		t.Fatalf("改名后标题 = %q", d.Session(s1.ID).Title)
	}
	if e := d.historyEntryByID(SessionHistoryEntryID(s1.ID)); e == nil || e.Title != "会话甲改名" {
		t.Fatalf("改名未同步历史条目：%+v", e)
	}
	if w.Draft(s1.ID) != "甲草稿" || w.ScrollOffset(s1.ID) != 120 || len(w.Attachments(s1.ID)) != 1 {
		t.Fatal("改名影响草稿或附属状态")
	}
	d.SetHistoryQuery("会话甲改名")
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != s1.ID {
		t.Fatalf("改名后历史搜索 = %+v", v)
	}
	d.SetHistoryQuery("")
}

// TestSessionArchiveRestoreDeleteProtection 验证归档/恢复保留草稿和附属状态，
// 归档不可打开，删除保护拒绝被引用/固定会话且不误伤其他会话。
func TestSessionArchiveRestoreDeleteProtection(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()

	s1, err := w.NewSession(ContactBotID, RoleExecutor, "归档甲")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := w.NewSession(ContactBotID, RolePlanner, "归档乙")
	if err != nil {
		t.Fatal(err)
	}
	w.SetDraft(s1.ID, "甲草稿")
	w.SetDraft(s2.ID, "乙草稿")
	at, _ := ChatAttachmentByName("guard.log")
	if err := w.ToggleAttachment(s1.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := w.SetScrollOffset(s1.ID, 64); err != nil {
		t.Fatal(err)
	}
	_ = w.MarkUnread(s1.ID)
	_ = w.MarkUnread(s1.ID)

	if err := w.ArchiveSession(s1.ID); err != nil {
		t.Fatalf("归档 s1 失败：%v", err)
	}
	if !d.SessionArchived(s1.ID) {
		t.Fatal("s1 未标记归档")
	}
	if w.HasOpenTab(s1.ID) || sessionWorkspaceContains(w.ClosedSessionIDs(), s1.ID) {
		t.Fatalf("归档后标签状态不符：open=%v closed=%v", w.OpenSessionIDs(), w.ClosedSessionIDs())
	}
	if w.Draft(s1.ID) != "甲草稿" || w.ScrollOffset(s1.ID) != 64 || len(w.Attachments(s1.ID)) != 1 || w.Unread(s1.ID) != 2 {
		t.Fatalf("归档丢失 s1 状态：draft=%q scroll=%v atts=%+v unread=%d",
			w.Draft(s1.ID), w.ScrollOffset(s1.ID), w.Attachments(s1.ID), w.Unread(s1.ID))
	}
	if w.Draft(s2.ID) != "乙草稿" || w.ActiveSessionID() != s2.ID {
		t.Fatal("归档 s1 影响 s2 草稿或活动标签")
	}
	if _, err := w.OpenHistory(SessionHistoryEntryID(s1.ID)); err == nil {
		t.Fatal("归档会话不应能从历史打开")
	}
	d.SetHistoryQuery("归档甲")
	if v := d.HistoryView(); v.Total != 1 || v.Items[0].SessionID != s1.ID {
		t.Fatalf("归档后历史条目仍应可检索：%+v", v)
	}
	d.SetHistoryQuery("")

	if err := w.RestoreSession(s1.ID); err != nil {
		t.Fatalf("恢复 s1 失败：%v", err)
	}
	if d.SessionArchived(s1.ID) || !w.HasOpenTab(s1.ID) {
		t.Fatalf("恢复后状态不符：archived=%v open=%v", d.SessionArchived(s1.ID), w.OpenSessionIDs())
	}
	if err := w.SwitchTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if w.Draft(s1.ID) != "甲草稿" || w.ScrollOffset(s1.ID) != 64 || len(w.Attachments(s1.ID)) != 1 {
		t.Fatal("恢复后丢失 s1 草稿或附属状态")
	}

	// 一期固定会话受保护。
	for _, id := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		if err := w.ArchiveSession(id); err == nil {
			t.Fatalf("固定会话 %s 不应可归档", id)
		}
		if err := w.DeleteSession(id); err == nil {
			t.Fatalf("固定会话 %s 不应可删除", id)
		}
	}
	if len(d.Tabs()) < 5 {
		t.Fatal("固定会话被保护失败后丢失")
	}

	// 子会话与任务/消息引用保护。
	parent, err := w.NewSession(ContactBotID, RolePlanner, "父会话")
	if err != nil {
		t.Fatal(err)
	}
	child, err := d.CreateSessionWith(SessionSpec{ProjectID: ContactBotID, Role: RoleExecutor, Title: "子会话", ParentID: parent.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.DeleteSession(parent.ID); err == nil {
		t.Fatal("有子会话的父会话不应可删除")
	}
	if err := w.ArchiveSession(parent.ID); err == nil {
		t.Fatal("有子会话的父会话不应可归档")
	}
	if d.Session(parent.ID) == nil || d.Session(parent.ID).Archived || !w.HasOpenTab(parent.ID) {
		t.Fatal("保护失败改变了父会话或标签")
	}
	if err := d.DeleteSession(child.ID); err != nil {
		t.Fatalf("清理子会话：%v", err)
	}

	taskLinked, err := d.CreateSessionWith(SessionSpec{ProjectID: ContactBotID, Role: RoleExecutor, Title: "任务会话", TaskID: "#12"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.DeleteSession(taskLinked.ID); err == nil {
		t.Fatal("关联任务的会话不应可删除")
	}
	if err := w.ArchiveSession(taskLinked.ID); err == nil {
		t.Fatal("关联任务的会话不应可归档")
	}

	target, err := w.NewSession(ContactBotID, RoleReviewer, "被引用会话")
	if err != nil {
		t.Fatal(err)
	}
	referrer, err := w.NewSession(ContactBotID, RolePlanner, "引用者")
	if err != nil {
		t.Fatal(err)
	}
	d.AppendMessage(referrer.ID, &Message{Blocks: []Block{{Kind: BlockCoord, TargetSessionID: target.ID}}})
	if err := w.DeleteSession(target.ID); err == nil {
		t.Fatal("被消息引用的会话不应可删除")
	}
	if err := w.ArchiveSession(target.ID); err == nil {
		t.Fatal("被消息引用的会话不应可归档")
	}

	// 失败的保护操作不应破坏其他会话草稿和附属状态。
	if w.Draft(s1.ID) != "甲草稿" || w.Draft(s2.ID) != "乙草稿" ||
		w.ScrollOffset(s1.ID) != 64 || len(w.Attachments(s1.ID)) != 1 {
		t.Fatal("保护失败的操作串改了其他会话状态")
	}

	// 删除普通新建会话：清理它的草稿、附属状态和 hc- 历史条目，其他会话不动。
	w.SetDraft(s2.ID, "乙待删草稿")
	if err := w.DeleteSession(s2.ID); err != nil {
		t.Fatalf("删除 s2 失败：%v", err)
	}
	if d.Session(s2.ID) != nil || d.Draft(s2.ID) != "" {
		t.Fatal("删除 s2 未清理会话或草稿")
	}
	if w.Unread(s2.ID) != 0 || w.ScrollOffset(s2.ID) != 0 || len(w.Attachments(s2.ID)) != 0 {
		t.Fatal("删除 s2 未清理附属状态")
	}
	if e := d.historyEntryByID(SessionHistoryEntryID(s2.ID)); e != nil {
		t.Fatalf("删除 s2 未清理自动历史条目：%+v", e)
	}
	if w.HasOpenTab(s2.ID) || sessionWorkspaceContains(w.ClosedSessionIDs(), s2.ID) {
		t.Fatal("删除 s2 后标签仍在")
	}
	if d.Session(s1.ID) == nil || w.Draft(s1.ID) != "甲草稿" || w.ScrollOffset(s1.ID) != 64 || len(w.Attachments(s1.ID)) != 1 {
		t.Fatal("删除 s2 影响了 s1")
	}

	// 删除原始历史会话后原始条目仍保留，再打开仍按原始 ID 建立独立会话。
	hist, err := w.OpenHistory("h-220")
	if err != nil {
		t.Fatal(err)
	}
	w.SetDraft(hist.ID, "末条草稿")
	if err := w.DeleteSession(hist.ID); err != nil {
		t.Fatalf("删除原始历史会话失败：%v", err)
	}
	entry := d.historyEntryByID("h-220")
	if entry == nil || entry.SessionID != "" {
		t.Fatalf("删除后原始历史条目应保留并清空关联：%+v", entry)
	}
	reopened, err := w.OpenHistory("h-220")
	if err != nil {
		t.Fatalf("重新打开原始历史失败：%v", err)
	}
	if reopened.ID == hist.ID || reopened.ID == "" || reopened.Draft != "" || len(reopened.Messages) != 1 {
		t.Fatalf("重新建立的原始历史会话不应回收旧 ID：old=%s new=%+v", hist.ID, reopened)
	}
	if e := d.historyEntryByID("h-220"); e == nil || e.SessionID != reopened.ID {
		t.Fatalf("重新关联未写回原条目：%+v", e)
	}
}

// TestSessionChatStopAndUnreadIsolation 验证终止生成、切换与后台回复不会串话。
func TestSessionChatStopAndUnreadIsolation(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()

	s1, err := w.NewSession(ContactBotID, RoleExecutor, "隔离甲")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := w.NewSession(ContactBotID, RolePlanner, "隔离乙")
	if err != nil {
		t.Fatal(err)
	}
	w.SetDraft(s1.ID, "甲草稿")
	w.SetDraft(s2.ID, "乙草稿")
	at1, _ := ChatAttachmentByName("guard.log")
	at2, _ := ChatAttachmentByName("sidebar.diff")
	_ = w.ToggleAttachment(s1.ID, at1)
	_ = w.ToggleAttachment(s2.ID, at2)
	_ = w.SetScrollOffset(s1.ID, 111)
	_ = w.SetScrollOffset(s2.ID, 222)

	if err := w.SwitchTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if d.StartMockReply(s1.ID) == nil {
		t.Fatal("启动 s1 模拟回复失败")
	}
	if !d.AppendMockReplyChunk(s1.ID, "正在生成") {
		t.Fatal("追加 s1 流式内容失败")
	}
	if !w.StopGeneration(s1.ID) {
		t.Fatal("停止 s1 生成失败")
	}
	got1 := d.Session(s1.ID)
	if got1.Running {
		t.Fatal("停止后 s1 仍 Running")
	}
	stopped := false
	for _, m := range got1.Messages {
		if m.Origin == OriginMock && m.Stopped && composerMessageText(m) == "正在生成" {
			stopped = true
		}
	}
	if !stopped {
		t.Fatalf("停止后 s1 流式内容未保留为 Stopped：%+v", got1.Messages)
	}
	got2 := d.Session(s2.ID)
	if got2.Running || len(got2.Messages) != 0 {
		t.Fatalf("停止 s1 影响了 s2：%+v", got2)
	}
	if w.Draft(s2.ID) != "乙草稿" || w.ScrollOffset(s2.ID) != 222 || len(w.Attachments(s2.ID)) != 1 || w.Unread(s2.ID) != 0 {
		t.Fatal("停止 s1 串改了 s2 状态")
	}

	// 切到 s2 后向后台上一条 s1 发消息：s2 草稿/消息/附件不变，s1 未读加一。
	if err := w.SwitchTab(s2.ID); err != nil {
		t.Fatal(err)
	}
	s2Count := len(d.Session(s2.ID).Messages)
	if err := w.SendMessage(s1.ID, "后台发送", "后台回复"); err != nil {
		t.Fatal(err)
	}
	if w.Unread(s1.ID) != 1 {
		t.Fatalf("后台回复未读 = %d，want 1", w.Unread(s1.ID))
	}
	if len(d.Session(s2.ID).Messages) != s2Count {
		t.Fatal("后台发送串到 s2 消息")
	}
	if w.Draft(s2.ID) != "乙草稿" || w.ScrollOffset(s2.ID) != 222 || len(w.Attachments(s2.ID)) != 1 {
		t.Fatal("后台发送串改 s2 草稿/滚动/附件")
	}
	if w.Draft(s1.ID) != "" || len(w.Attachments(s1.ID)) != 0 {
		t.Fatal("后台发送未清空 s1 自己的草稿/附件")
	}

	// 切换只清目标会话未读。
	_ = w.MarkUnread(s2.ID)
	if err := w.SwitchTab(s1.ID); err != nil {
		t.Fatal(err)
	}
	if w.Unread(s1.ID) != 0 || w.Unread(s2.ID) != 1 {
		t.Fatalf("切换未读隔离 = s1:%d s2:%d", w.Unread(s1.ID), w.Unread(s2.ID))
	}
}

// TestSessionWorkspacePersistenceRegisterOnceAndReset 验证 #130 扩展只注册一次，
// 重启恢复标签/草稿/附件/滚动/未读/历史关联，以及 ResetWorkspace 恢复初始状态。
func TestSessionWorkspacePersistenceRegisterOnceAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session-workspace.json")
	a1, st1 := sessionWorkspaceAttach(t, path)
	w1 := sessionWorkspaceFor(a1)
	if sessionWorkspaceFor(a1) != w1 {
		t.Fatal("sessionWorkspaceFor 未复用同一个实例")
	}
	d1 := a1.Demo()
	if s := w1.OpenSessionIDs(); len(s) != 5 {
		t.Fatalf("初始打开标签 = %v", s)
	}

	d1.SetHistoryScope(HistoryScopeAll)
	d1.SetHistoryPage(6)
	v := d1.HistoryView()
	last := v.Items[len(v.Items)-1]
	hs, err := w1.OpenHistory(last.ID)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := w1.NewSession(ContactBotID, RoleExecutor, "持久化会话")
	if err != nil {
		t.Fatal(err)
	}
	w1.SetDraft(hs.ID, "历史草稿")
	w1.SetDraft(ns.ID, "新会话草稿")
	atH, _ := ChatAttachmentByName("sidebar.diff")
	atN, _ := ChatAttachmentByName("guard.log")
	_ = w1.ToggleAttachment(hs.ID, atH)
	_ = w1.ToggleAttachment(ns.ID, atN)
	_ = w1.SetScrollOffset(hs.ID, 42)
	_ = w1.SetScrollOffset(ns.ID, 99)
	// 后台模拟回复只追加消息并记未读，不消费用户尚未发送的草稿与附件。
	if _, err := w1.AppendIncomingReply(hs.ID, "后台模拟回复"); err != nil {
		t.Fatal(err)
	}
	if w1.Unread(hs.ID) != 1 {
		t.Fatalf("后台回复后未读 = %d", w1.Unread(hs.ID))
	}
	if w1.Draft(hs.ID) != "历史草稿" || len(w1.Attachments(hs.ID)) != 1 || w1.ScrollOffset(hs.ID) != 42 {
		t.Fatal("后台回复消费了未发送草稿、附件或滚动")
	}
	if err := w1.RenameSession(ns.ID, "持久化会话改名"); err != nil {
		t.Fatal(err)
	}
	if err := w1.CloseTab(SessionCoord); err != nil {
		t.Fatalf("关闭统筹标签失败：%v", err)
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	wantOpen := append([]string(nil), w1.OpenSessionIDs()...)
	wantClosed := append([]string(nil), w1.ClosedSessionIDs()...)
	wantActive := w1.ActiveSessionID()

	a2, st2 := sessionWorkspaceAttach(t, path)
	stStatus := st2.Status()
	if stStatus.ReadOnly || !stStatus.Loaded || stStatus.LastError != "" || stStatus.Memory {
		t.Fatalf("重启存储状态异常：%+v", stStatus)
	}
	w2 := sessionWorkspaceFor(a2)
	if sessionWorkspaceFor(a2) != w2 {
		t.Fatal("重启后扩展实例未复用")
	}
	d2 := a2.Demo()
	if got := w2.OpenSessionIDs(); strings.Join(got, ",") != strings.Join(wantOpen, ",") {
		t.Fatalf("重启打开标签 = %v，want %v", got, wantOpen)
	}
	if got := w2.ClosedSessionIDs(); strings.Join(got, ",") != strings.Join(wantClosed, ",") {
		t.Fatalf("重启最近关闭 = %v，want %v", got, wantClosed)
	}
	if w2.ActiveSessionID() != wantActive {
		t.Fatalf("重启活动标签 = %q，want %q", w2.ActiveSessionID(), wantActive)
	}
	if got := w2.Draft(hs.ID); got != "历史草稿" {
		t.Fatalf("重启历史会话草稿 = %q", got)
	}
	if got := w2.Draft(ns.ID); got != "新会话草稿" {
		t.Fatalf("重启新会话草稿 = %q", got)
	}
	if atts := w2.Attachments(hs.ID); len(atts) != 1 || atts[0].Name != atH.Name {
		t.Fatalf("重启历史会话附件 = %+v", atts)
	}
	if atts := w2.Attachments(ns.ID); len(atts) != 1 || atts[0].Name != atN.Name {
		t.Fatalf("重启新会话附件 = %+v", atts)
	}
	if w2.ScrollOffset(hs.ID) != 42 || w2.ScrollOffset(ns.ID) != 99 {
		t.Fatalf("重启滚动 = %v/%v", w2.ScrollOffset(hs.ID), w2.ScrollOffset(ns.ID))
	}
	if w2.Unread(hs.ID) != 1 {
		t.Fatalf("重启未读 = %d", w2.Unread(hs.ID))
	}
	if d2.Session(ns.ID) == nil || d2.Session(ns.ID).Title != "持久化会话改名" {
		t.Fatalf("重启新会话标题不符：%+v", d2.Session(ns.ID))
	}
	if e := d2.historyEntryByID(SessionHistoryEntryID(ns.ID)); e == nil || e.Title != "持久化会话改名" {
		t.Fatalf("重启新会话历史条目不符：%+v", e)
	}
	hs2 := d2.Session(hs.ID)
	if hs2 == nil || len(hs2.Messages) != 2 || composerMessageText(hs2.Messages[1]) != "后台模拟回复" {
		t.Fatalf("重启历史会话消息不符：%+v", hs2)
	}
	if e := d2.historyEntryByID("h-220"); e == nil || e.SessionID != hs.ID {
		t.Fatalf("重启原始历史关联不符：%+v", e)
	}

	// ResetWorkspace: 备份旧文件并恢复 Demo 与扩展默认状态。
	if err := a2.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if got := st2.Status().BackupPath; got == "" {
		t.Fatal("重置后缺少旧文件备份路径")
	}
	if got := w2.OpenSessionIDs(); len(got) != 5 || w2.ActiveSessionID() != SessionMioMain {
		t.Fatalf("重置后标签 = %v active=%q", got, w2.ActiveSessionID())
	}
	if got := w2.ClosedSessionIDs(); len(got) != 0 {
		t.Fatalf("重置后最近关闭 = %v", got)
	}
	if w2.Unread(hs.ID) != 0 || w2.ScrollOffset(hs.ID) != 0 || len(w2.Attachments(hs.ID)) != 0 || w2.Draft(hs.ID) != "" {
		t.Fatalf("重置后仍残留附属状态：unread=%d scroll=%v atts=%+v draft=%q",
			w2.Unread(hs.ID), w2.ScrollOffset(hs.ID), w2.Attachments(hs.ID), w2.Draft(hs.ID))
	}
	if d2.Session(ns.ID) != nil || d2.Session(hs.ID) != nil {
		t.Fatal("重置后新建会话仍存在")
	}
	if sessionWorkspaceFor(a2) != w2 {
		t.Fatal("重置后丢弃了已注册的扩展对象")
	}
	if at3, ok := ChatAttachmentByName("guard.log"); !ok || w2.ToggleAttachment(SessionMioMain, at3) != nil {
		t.Fatal("重置后无法继续使用同一个扩展对象")
	}
	if err := w2.ClearAttachments(SessionMioMain); err != nil {
		t.Fatal(err)
	}
	d2.SetHistoryScope(HistoryScopeCurrentBot)
	if got := d2.HistoryView().Total; got != 128 {
		t.Fatalf("重置后当前 Bot 历史 = %d，want 128", got)
	}
	d2.SetHistoryScope(HistoryScopeAll)
	if got := d2.HistoryView().Total; got != 144 {
		t.Fatalf("重置后全部历史 = %d，want 144", got)
	}
}

// TestSessionWorkspaceRestoreValidation 验证扩展拒绝坏 JSON、版本不符和
// 非合成附件/非法滚动/未读数据，失败时不改当前状态。
func TestSessionWorkspaceRestoreValidation(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	before := w.snapshot()
	bad := []string{
		`{`,
		`{"version":2,"open":["mio-main"]}`,
		`{"version":1,"open":["mio-main","mio-main"]}`,
		`{"version":1,"open":[""],"active":"mio-main"}`,
		`{"version":1,"open":["mio-main"],"meta":{"mio-main":{"attachments":[{"name":"secret.txt","meta":"1 KB"}]}}}`,
		`{"version":1,"open":["mio-main"],"meta":{"mio-main":{"attachments":[{"name":"guard.log","meta":"错大小"}]}}}`,
		`{"version":1,"open":["mio-main"],"meta":{"mio-main":{"scroll":-1}}}`,
		`{"version":1,"open":["mio-main"],"meta":{"mio-main":{"unread":-1}}}`,
	}
	for _, raw := range bad {
		if err := w.restore([]byte(raw)); err == nil {
			t.Errorf("restore(%s) 应失败", raw)
		}
	}
	after := w.snapshot()
	if strings.Join(after.Open, ",") != strings.Join(before.Open, ",") ||
		after.Active != before.Active || len(after.Meta) != len(before.Meta) {
		t.Fatalf("失败的 restore 修改了状态：before=%+v after=%+v", before, after)
	}
	if err := w.SetScrollOffset(SessionMioMain, -1); err == nil {
		t.Fatal("负滚动偏移应失败")
	}
	if err := w.ToggleAttachment(SessionMioMain, ChatAttachment{Name: "secret.txt", Meta: "1 KB"}); err == nil {
		t.Fatal("未知附件应被拒绝")
	}
}

// TestHistoryEntryMissingContactDoesNotFallback 验证明确填写了不存在联系人的
// 历史条目不会兜底到默认项目 Bot，也不会创建或复用任何会话。
func TestHistoryEntryMissingContactDoesNotFallback(t *testing.T) {
	a := NewApp()
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	d.History = append(d.History, HistoryEntry{
		ID: "h-missing-contact", SessionID: "", ContactID: "project-gone",
		Title: "缺失项目历史", Desc: "所属项目已不存在", Time: "刚刚",
	})
	before := len(d.Sessions)
	if _, err := w.OpenHistory("h-missing-contact"); err == nil {
		t.Fatal("明确联系人缺失时不应兜底到默认 Bot")
	}
	if len(d.Sessions) != before {
		t.Fatal("失败的历史打开不应创建会话")
	}
	entry := d.historyEntryByID("h-missing-contact")
	if entry == nil || entry.SessionID != "" {
		t.Fatalf("失败的历史打开不应写入会话关联：%+v", entry)
	}
	if len(d.Session(SessionBotMain).Messages) != len(newBotMainSession().Messages) {
		t.Fatal("失败的历史打开串改了默认 Bot 消息")
	}
}
