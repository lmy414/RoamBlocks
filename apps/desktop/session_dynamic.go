package main

// #133 · 动态项目 Bot 会话视图与统一入口。
//
// 新建或已有的项目 Bot 可以拥有独立的主聊、监听、统筹、执行与独立审查
// 会话。它们的 Kind 与一期五条固定会话相同，因此复用同一套页面外壳：
// 主聊/监听 → 05 页外壳，统筹 → 02 页外壳，执行 → 10 页外壳，独立审查 →
// 03 页外壳。页面通过 workspaceCurrentSessionID 解析当前会话；若不是该页
// 的定稿样例会话，就画这里的通用本地会话视图（身份上下文条、消息列、
// 本地输入器与模拟回复）。
//
// 其他模块统一使用 App.OpenSession / App.OpenSessionAt 进入任意会话，
// 用 App.CurrentSessionID 解析当前身份；不要写死页面或会话编号。
// 全部是本地模拟数据：不连接真实模型、终端、文件、后端或网络。

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CurrentSessionID returns the unified active conversation identity for the
// current page, including dynamic project Bot sessions that share a design
// shell with a sample session.
func (a *App) CurrentSessionID() string {
	return workspaceActiveSessionID(a)
}

// CurrentSession returns the session resolved by CurrentSessionID.
func (a *App) CurrentSession() *Session {
	if a == nil {
		return nil
	}
	id := workspaceActiveSessionID(a)
	if id == "" {
		return nil
	}
	return a.Demo().Session(id)
}

// SessionRoute maps any existing session to the design shell page it opens.
func (a *App) SessionRoute(sessionID string) (int, bool) {
	if a == nil || a.Demo() == nil {
		return 0, false
	}
	return workspaceSessionPage(a.Demo(), sessionID)
}

// OpenProjectMain opens a project Bot's main conversation through the shared
// session entry. Archived projects or missing main sessions return false.
func (a *App) OpenProjectMain(projectID string) bool {
	if a == nil || a.Demo() == nil {
		return false
	}
	d := a.Demo()
	main := d.PrimarySession(projectID)
	if main == nil || main.Role != RoleMain && main.Kind != SessionKindBot {
		return false
	}
	return a.OpenSession(main.ID)
}

// dynamicSessionIsActive reports whether the current page shows a dynamic
// session instead of its built-in sample session.
func dynamicSessionIsActive(a *App, sampleID string) bool {
	id := workspaceCurrentSessionID(a)
	return id != "" && id != sampleID
}

func dynamicSessionOf(a *App) *Session {
	id := workspaceCurrentSessionID(a)
	if id == "" || a == nil || a.Demo() == nil {
		return nil
	}
	return a.Demo().Session(id)
}

// dynamicRoleIcon returns the Kubai Line icon used by a role's context row.
func dynamicRoleIcon(role string) string {
	switch role {
	case RolePlanner:
		return "git-branch"
	case RoleReviewer:
		return "shield"
	case RoleExecutor:
		return "code"
	case RoleListener:
		return "clock"
	default:
		return "message-square"
	}
}

// drawDynamicSession is the shared local conversation view of dynamic
// project Bot sessions. It keeps the v12 dark card geometry: a 36px identity
// context row, a 680px centered scroll column and the shared composer.
func drawDynamicSession(a *App, sess *Session) {
	if sess == nil {
		return
	}
	c := palette(false)
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		dynamicSessionContext(a, sess, c)
		delegateExecSessionBar(a, sess, c)
		dynamicSessionChat(a, sess, c)
		placeholder := dynamicSessionPlaceholder(a, sess)
		composer(a, placeholder)
	})
}

// dynamicSessionPlaceholder names the Bot in the input so the composer shows
// which identity the draft belongs to (#133).
func dynamicSessionPlaceholder(a *App, sess *Session) string {
	if sess == nil {
		return "发消息，@ 或 /"
	}
	name := ""
	if d := a.Demo(); d != nil {
		if ct := d.Contact(sess.ContactID); ct != nil {
			name = ct.Name
		}
	}
	if name != "" {
		return "发消息给 " + name + "，@ 或 /"
	}
	if sess.Placeholder != "" {
		return sess.Placeholder
	}
	return "发消息，@ 或 /"
}

// dynamicSessionContext draws the 36px context strip (same geometry as the
// design .ctx-strip): role icon + role label + contact identity on the left,
// and a quiet local-demo note on the right.
func dynamicSessionContext(a *App, sess *Session, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(36), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.PaddingLeft(24), s.PaddingRight(24),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
		).Children(func() {
			d := a.Demo()
			role := d.SessionRole(sess.ID)
			if role == "" {
				role = RoleMain
			}
			iconName := dynamicRoleIcon(role)
			icon(iconName, 13, c.Muted)
			ui.Text(SessionRoleDisplay(role)).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.NoWrap(true),
			)
			ui.Text("·").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.NoWrap(true),
			)
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				cur := d.Contact(sess.ContactID)
				name := "项目 Bot"
				avatarID := p12AvatarEng
				if cur != nil {
					if cur.Name != "" {
						name = cur.Name
					}
					if cur.Avatar != "" {
						avatarID = cur.Avatar
					}
				}
				p12Avatar(avatarID, 16)
				ui.Text(name).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
					s.NoWrap(true), s.MaxLines(1),
				)
				if d.ProjectListenerPaused(sess.ContactID) && role == RoleListener {
					ui.Text("· 监听已暂停").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.NoWrap(true),
					)
				}
			})
		})
		ui.Text("仅本地模拟").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.NoWrap(true),
		)
	})
}

// dynamicSessionChat is the scrollable 680px conversation column. Dynamic
// sessions start empty and show an honest local-demo empty state; local turns
// and simulated replies come from the shared chatTurns (#63).
func dynamicSessionChat(a *App, sess *Session, c Colors) {
	scroll := sessionChatScroll(a, sess.ID, ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(20), s.PaddingLeft(28), s.PaddingRight(28), s.PaddingBottom(12),
	).Label("项目 Bot 会话"))
	scroll.Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(680), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(18),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				d := a.Demo()
				cur := d.Contact(sess.ContactID)
				name := "项目 Bot"
				if cur != nil && cur.Name != "" {
					name = cur.Name
				}
				role := SessionRoleDisplay(d.SessionRole(sess.ID))
				ui.Show(func() bool {
					live := d.Session(sess.ID)
					return live == nil || len(live.Messages) == 0
				}, func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(28, 24), s.Gap(8), s.Radius(12),
						s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Line),
					).Children(func() {
						ui.Text(fmt.Sprintf("已进入 %s · %s（本地模拟）", name, role)).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
							s.TextColor(c.Ink),
						)
						ui.Text("在下方输入消息即可查看本地模拟回复；草稿与消息按会话独立保存，不会连接真实模型、终端、文件或后端。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.6), s.TextColor(c.Muted),
						)
					})
				})
				for _, m := range sess.Messages {
					if m == nil || m.Origin == OriginUser || m.Origin == OriginMock {
						continue
					}
					text := composerMessageText(m)
					if text == "" {
						continue
					}
					if m.FromUser {
						ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End)).Children(func() {
							ui.Text(text).Selectable().Style(
								s.MaxWidth(composerBubbleMax), s.Background(c.Elevated), s.Padding(10, 14),
								s.Radius(12), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
								s.LineHeight(1.55), s.TextColor(c.Ink),
							)
						})
						continue
					}
					ui.Text(text).Selectable().Style(
						s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
						s.LineHeight(1.65), s.TextColor(c.Ink),
					)
				}
			})
			chatTurns(a)
		})
	})
}

// createProjectRoleSession is the shared local action for the Bot settings
// page and context menu: it creates a session for the role (unique default
// title), optionally under the Bot's planner, and returns it.
func createProjectRoleSession(a *App, projectID, role string) (*Session, error) {
	if a == nil || a.Demo() == nil {
		return nil, fmt.Errorf("本地演示状态不可用")
	}
	d := a.Demo()
	base := ""
	switch role {
	case RolePlanner:
		base = "统筹"
	case RoleExecutor:
		base = "开发"
	case RoleReviewer:
		base = "独立审查"
	case RoleListener:
		base = "项目监听"
	default:
		base = "会话"
	}
	existing := d.SessionsOfProject(projectID)
	baseTitle := base
	if c := d.Contact(projectID); c != nil && c.Name != "" && projectID != ContactBotID {
		baseTitle = base + " · " + c.Name
	}
	title := baseTitle
	for n := 2; ; n++ {
		used := false
		for _, s := range existing {
			if s != nil && s.Title == title && !s.Archived {
				used = true
				break
			}
		}
		if !used {
			break
		}
		title = fmt.Sprintf("%s %d", baseTitle, n)
	}
	parentID := ""
	if role == RoleExecutor || role == RoleReviewer {
		if planners := d.ActiveSessionsByRole(projectID, RolePlanner); len(planners) > 0 {
			parentID = planners[0].ID
		}
	}
	spec := SessionSpec{ProjectID: projectID, Role: role, Title: title, ParentID: parentID}
	return d.CreateSessionWith(spec)
}

// ensureProjectRoleSession returns the first active session of role for the
// project, creating one when none exists yet.
func ensureProjectRoleSession(a *App, projectID, role string) (*Session, error) {
	if a == nil || a.Demo() == nil {
		return nil, fmt.Errorf("本地演示状态不可用")
	}
	d := a.Demo()
	if active := d.ActiveSessionsByRole(projectID, role); len(active) > 0 {
		return active[0], nil
	}
	return createProjectRoleSession(a, projectID, role)
}
