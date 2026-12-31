package main

// 会话标签的右键管理：重命名、归档、删除与从已归档恢复（#139）。
//
// 标签页用 ContextMenu 打开本地菜单；重命名在模态对话框里输入标题，删除
// 使用确认对话框。归档/删除沿用 #129 的保护规则（主会话、固定会话、任务、
// 子会话或消息引用不可操作），只改本地模拟会话与历史关联，不连接真实数据。

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sessionManageState struct {
	renameOpen *ui.Signal[bool]
	renameID   *ui.Signal[string]
	renameText *ui.Signal[string]
	deleteOpen *ui.Signal[bool]
	deleteID   *ui.Signal[string]
}

func sessionManageFor(a *App) *sessionManageState {
	return a.Local("session.manage.ui", func() any {
		return &sessionManageState{
			renameOpen: ui.NewSignal(false),
			renameID:   ui.NewSignal(""),
			renameText: ui.NewSignal(""),
			deleteOpen: ui.NewSignal(false),
			deleteID:   ui.NewSignal(""),
		}
	}).(*sessionManageState)
}

func tabsOpenRename(a *App, sessionID string) {
	d := a.Demo()
	if d == nil || d.Session(sessionID) == nil {
		return
	}
	st := sessionManageFor(a)
	st.renameID.Set(sessionID)
	st.renameText.Set(tabsTitleNow(a, sessionID, tabsFallbackTitle(d.Session(sessionID).Kind)))
	st.renameOpen.Set(true)
}

func sessionManageCommitRename(a *App) {
	st := sessionManageFor(a)
	id := st.renameID.Peek()
	title := strings.TrimSpace(st.renameText.Peek())
	if id == "" || title == "" {
		return
	}
	if err := sessionWorkspaceFor(a).RenameSession(id, title); err != nil {
		return
	}
	st.renameOpen.Set(false)
	tabsStateFor(a).bump()
}

func tabsAskDelete(a *App, sessionID string) {
	if a == nil || a.Demo() == nil || a.Demo().Session(sessionID) == nil {
		return
	}
	st := sessionManageFor(a)
	st.deleteID.Set(sessionID)
	st.deleteOpen.Set(true)
}

func tabsArchiveSession(a *App, sessionID string) {
	w := sessionWorkspaceFor(a)
	d := a.Demo()
	wasActive := w.ActiveSessionID() == sessionID || (d != nil && d.SessionID == sessionID)
	if err := w.ArchiveSession(sessionID); err != nil {
		return
	}
	if wasActive {
		if active := w.ActiveSessionID(); active != "" {
			_ = a.OpenSession(active)
		}
	}
	tabsStateFor(a).bump()
}

// sessionManageMenu builds the tab context menu. Protected sessions keep the
// rename entry but archive and delete stay disabled with the #129 rules.
func sessionManageMenu(a *App, sessionID string, m *ui.Menu) {
	if m == nil || a == nil {
		return
	}
	d := a.Demo()
	sess := d.Session(sessionID)
	if sess == nil {
		return
	}
	m.Item("重命名…").OnClick(func() { tabsOpenRename(a, sessionID) })
	protected := isPrimarySession(sess) || isBuiltInSessionID(sess.ID) || sessionLinkBlocker(d, sess, "归档") != nil
	if protected {
		m.Item("归档会话").Disabled(true)
		m.Item("删除会话").Danger().Disabled(true)
		return
	}
	m.Item("归档会话").OnClick(func() { tabsArchiveSession(a, sessionID) })
	m.Separator()
	m.Item("删除会话").Danger().OnClick(func() { tabsAskDelete(a, sessionID) })
}

// sessionManageDialogs draws the rename dialog and delete confirmation over
// the window while open. Called once by the top chrome so every tab page
// shares the same dialogs.
func sessionManageDialogs(a *App) {
	st := sessionManageFor(a)
	ui.Dialog(st.renameOpen, func(panel ui.Element) {
		p := palette(false)
		panel.Style(s.Width(300), s.Gap(10), s.Direction(s.Vertical), s.Padding(16))
		ui.Text("重命名会话").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Ink), s.NoShrink(true),
		)
		in := kitInput(false, st.renameText, "会话名称")
		in.Label("会话名称")
		in.AutoFocus()
		in.Style(s.Width(s.Fill), s.NoShrink(false))
		in.OnSubmit(func() { sessionManageCommitRename(a) })
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			kitButton(false, kitBtnGhost, "取消", func() { st.renameOpen.Set(false) })
			kitButton(false, kitBtnPrimary, "保存", func() { sessionManageCommitRename(a) })
		})
	})
	ui.AlertDialog(st.deleteOpen, "删除会话",
		"仅删除本地模拟会话及其草稿、附件记录，不影响其他会话。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			id := st.deleteID.Peek()
			if id == "" {
				return
			}
			w := sessionWorkspaceFor(a)
			wasActive := w.ActiveSessionID() == id
			if err := w.DeleteSession(id); err != nil {
				return
			}
			if wasActive {
				if active := w.ActiveSessionID(); active != "" {
					_ = a.OpenSession(active)
				}
			}
			tabsStateFor(a).bump()
		}})
}
