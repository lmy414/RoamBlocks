package main

// #73 · 第 3 页「独立审查与热更新确认」。
//
// 定稿：design/mio-ui v12 的 03-Bunny-Approval-Blocked.html（1440×900 深色）
// 与本机参考实图 3.webp。页面固定为深色主题（01 浅色，其余深色）。
//
// #61 提供 52px 工作台栏、可折叠侧栏、主卡片与顶栏，#62 提供主区 52px 会话标签；
// 本页只画主卡片顶栏以下的内容：上下文条、审查消息（工具行、工具结果块、审查
// 正文与热更新确认卡）、消息操作，以及 #63 的底部输入器（占位「补充审查意见…」）。
// 页面没有右栏，不注册 registerPanel。
//
// 状态全部来自本地演示 a.Demo()（#60）：确认卡读 d.Approval("hot-update-14")，
// 批准/拒绝调用 d.ResolveApproval(id, approve)；同一条记录被第 14 页待批队列与
// 第 18 页窄窗引用，任何一处处理都会同步。所有操作只改内存里的演示状态，不执行
// 任何命令、不热更新、不写入正式环境、不发送数据。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p03Page       = 3
	p03Title      = "独立审查与热更新确认"
	p03SessionID  = SessionReview
	p03ApprovalID = "hot-update-14"

	// 版式尺寸取自定稿 CSS（03-Bunny-Approval-Blocked.html）。
	p03CtxHeight    = 36 // .ctx-strip height
	p03CtxPadH      = 24 // .ctx-strip padding-inline
	p03ChatMaxWidth = 680
	p03ChatPadTop   = 20
	p03ChatPadH     = 28
	p03ChatPadBot   = 12
	p03ChatGap      = 18
	p03BodyIndent   = 32  // .msg-body padding-inline-start
	p03AvSize       = 24  // .msg-head avatar
	p03WellPadV     = 16  // .approval-well padding-block
	p03WellPadH     = 18  // .approval-well padding-inline
	p03WellGap      = 12  // .approval-well gap
	p03KVLabelWidth = 76  // .ap-line first column
	p03ToolHeadH    = 34  // .tool-block-head height
	p03ActionSize   = 26  // .msg-actions .icon-btn
	p03LineHeight   = 1.5 // 定稿 body 行高
)

// p03ProseColor 是定稿深色 .prose 的文字色（#E4E4E7），比一级文字略柔和。
var p03ProseColor = s.Hex("#E4E4E7")

// p03Wash 是行、上下文链接与 26px 图标按钮 140ms 的底色和文字色过渡。
var p03Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

func init() {
	registerPage(p03Page, p03Title, p03Draw)
}

// p03Draw 画第 3 页主卡片内顶栏以下的内容：上下文条、可滚动的审查会话和底部
// 输入器。输入器在静态分支里，不受审查消息的局部重画影响，打字时不会重建或失焦。
func p03Draw(a *App) {
	updateFlowBind(a)
	ui.DynamicOn(func() string {
		_ = a.DemoVersion().Get()
		return workspaceCurrentSessionID(a)
	}, func(sessionID string) {
		if sess := dynamicSessionOf(a); sess != nil && sessionID != p03SessionID {
			drawDynamicSession(a, sess)
			return
		}
		c := palette(false)
		d := a.Demo()
		sess := d.Session(p03SessionID)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(c.Card), s.Font(kitFontSans),
		).Children(func() {
			p03CtxStrip(a, c, sess)
			p03Chat(a, c, sess)
			placeholder := "补充审查意见…"
			if sess != nil && sess.Placeholder != "" {
				placeholder = sess.Placeholder
			}
			composer(a, placeholder)
		})
	})
}

// p03CtxStrip 画上下文条（.ctx-strip）：左侧盾牌图标、角色「独立审查」、分隔点
// 与联系人名称；右侧是关联任务链接（.ctx-link，等宽数字），点击打开 #14 任务详情
// 第 11 页。高 36、左右 24、底部分隔线。
func p03CtxStrip(a *App, c Colors, sess *Session) {
	role := "独立审查"
	contactName := "RoamBlocks 工程 Bot"
	taskID, taskLink := "#14", "#14 导航焦点与热更新"
	if sess != nil {
		if sess.RoleLabel != "" {
			role = sess.RoleLabel
		}
		if ct := a.Demo().Contact(sess.ContactID); ct != nil && ct.Name != "" {
			contactName = ct.Name
		}
		if sess.TaskID != "" {
			taskID = sess.TaskID
		}
		if sess.TaskLink != "" {
			taskLink = sess.TaskLink
		}
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p03CtxHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.PaddingLeft(p03CtxPadH), s.PaddingRight(p03CtxPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
		).Children(func() {
			icon("shield", 13, c.Muted)
			ui.Text(role).Style(p03Type(kitSizeCaption, s.Medium, c.Ink), s.NoWrap(true))
			ui.Text("·").Style(p03Type(kitSizeCaption, s.Regular, c.Subtle), s.NoWrap(true))
			ui.Text(contactName).Style(p03Type(kitSizeCaption, s.Regular, c.Muted), s.NoWrap(true), s.MaxLines(1))
		})
		link := ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			s.Cursor(s.CursorPointer), p03Wash,
			s.Hover(s.Background(c.Hover())),
		).Role(ui.RoleButton).Focusable().Label(taskLink).OnClick(func() {
			a.Demo().OpenTask(taskID)
			a.GoTo(11)
		})
		link.Children(func() {
			ui.Text(taskLink).Style(p03Type(kitSizeCaption, s.Regular, c.Muted), s.NoWrap(true))
			icon("arrow-up-right", 13, c.Muted)
		})
	})
}

// p03Chat 画可滚动的会话区（.chat-scroll）：内容列最大宽 680 居中，左右内边距
// 28、上 20、下 12。初始审查消息由本页负责，局部订阅确认状态；末尾由 #63 的
// chatTurns 画站长新发的审查意见与本地模拟回复。
func p03Chat(a *App, c Colors, sess *Session) {
	sessionID := p03SessionID
	if sess != nil && sess.ID != "" {
		sessionID = sess.ID
	}
	sessionChatScroll(a, sessionID, ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(p03ChatPadTop), s.PaddingLeft(p03ChatPadH), s.PaddingRight(p03ChatPadH), s.PaddingBottom(p03ChatPadBot),
	).Label("独立审查会话")).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p03ChatMaxWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(p03ChatGap),
		).Children(func() {
			// 只订阅确认状态：打字更新草稿会递增 DemoVersion，但快照不变，审查
			// 消息与确认卡不重画，底部输入器也始终留在原处。
			ui.DynamicOn(func() string {
				a.DemoVersion().Get()
				d := a.Demo()
				status := ""
				if ap := d.Approval(p03ApprovalID); ap != nil {
					status = ap.Status
				}
				flow := d.UpdateFlowState()
				return fmt.Sprintf("%s|%s|%s|%s|%d|%s|%v", status, flow.Phase, flow.Outcome,
					flow.RequestID, flow.Attempts, flow.LastError, flow.Snoozed)
			}, func(string) {
				p03SeedMessages(a, c, sessionID)
			})
			chatTurns(a)
		})
	})
}

// p03SeedMessages 画定稿示例消息（OriginSeed）。每次确认状态变化时本段重画，
// 确认卡随之从「待确认」切到「已批准」或「已拒绝」。
func p03SeedMessages(a *App, c Colors, sessionID string) {
	sess := a.Demo().Session(sessionID)
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m == nil || m.Origin != OriginSeed {
			continue
		}
		p03SeedMessage(a, c, sess, m)
	}
}

// p03SeedMessage 画一条定稿审查消息：头像、作者、时间、缩进 32 的消息体与底部
// 复制/重试操作（.msg-bot / .msg-head / .msg-body / .msg-actions）。
func p03SeedMessage(a *App, c Colors, sess *Session, m *Message) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			p03Avatar(a, sess, p03AvSize)
			ui.Text(m.Author).Style(p03Type(kitSizeBody, s.Medium, c.Ink), s.NoWrap(true))
			ui.Text(m.Time).Style(
				p03Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
			)
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingLeft(p03BodyIndent), s.Gap(10),
		).Children(func() {
			for _, b := range m.Blocks {
				p03Block(a, c, b)
			}
			p03MsgActions(a, c, sess.ID, m)
		})
	})
}

// p03Avatar 画消息作者头像：联系人 Avatar 为 "mio" 用 Mio 头像，其余用工程 Bot
// 头像（#59 的 avatar 无返回值，直接加到当前父节点）。
func p03Avatar(a *App, sess *Session, size float32) {
	mio := false
	if sess != nil {
		if ct := a.Demo().Contact(sess.ContactID); ct != nil {
			mio = ct.Avatar == "mio" || ct.Kind == ContactKindMio
		}
	}
	avatar(mio, size)
}

// p03Block 按块类型画消息内容：工具行、工具结果块、审查正文与热更新确认卡。
// 其他块型不在本页定稿消息里，跳过。
func p03Block(a *App, c Colors, b Block) {
	switch b.Kind {
	case BlockToolRow:
		p03ToolRow(a, c, b)
	case BlockToolBlock:
		p03ToolBlock(a, c, b)
	case BlockProse:
		p03Prose(c, p03ProseText(b.Text))
	case BlockApproval:
		ap := a.Demo().Approval(b.ApprovalID)
		if ap != nil {
			p03ApprovalCard(a, c, ap)
		}
	case BlockDuration:
		ui.Text(b.Text).Style(p03Type(kitSizeCaption, s.Regular, c.Subtle))
	case BlockCompact:
		ui.Text(b.Text).Style(p03Type(kitSizeCaption, s.Regular, c.Subtle))
	default:
		if b.Text != "" {
			ui.Text(b.Text).Style(p03Type(kitSizeBody, s.Regular, c.Ink))
		}
	}
}

// p03ToolRow 画折叠的工具调用行（.tool-row）：14px 图标、等宽命令文字、右侧
// 行数与右向箭头。最小高 30、内边距 4×8、圆角 6，悬停浅色底。
func p03ToolRow(a *App, c Colors, b Block) {
	ui.Row().Style(
		s.Width(s.Fill), s.MinHeight(30), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.Radius(6), s.Background(s.Transparent), p03Wash,
		s.Hover(s.Background(c.Hover())),
	).Children(func() {
		iconName := b.Icon
		if iconName == "" {
			iconName = "file-code"
		}
		icon(iconName, 14, c.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(p03LineHeight),
			s.TextColor(c.Muted), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
		)
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(
					p03Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
				)
			}
			icon("chevron-right", 13, c.Subtle)
		})
		if path := projectToolsPathFromText(b.Text); path != "" {
			p03DiffButton(a, c, path)
		}
	})
}

func p03DiffButton(a *App, c Colors, path string) ui.Element {
	btn := ui.ButtonBase().Label("查看 Diff").Tooltip(path).OnClick(func() {
		a.LocateChatFile(SessionReview, path)
	})
	btn.Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.NoShrink(true),
		s.Height(22), s.Padding(0, 6), s.Radius(5),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
		s.Cursor(s.CursorPointer), p03Wash,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink)),
	)).Children(func() {
		ui.Text("查看 Diff").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted), s.NoWrap(true),
		)
	})
	return btn
}

// p03ToolBlock 画工具结果块（.tool-block）：井色底、8px 圆角、细线边框；头部高
// 34 带图标、等宽命令、耗时与结果图标，正文是等宽输出（可选中复制）。
func p03ToolBlock(a *App, c Colors, b Block) {
	headH := float32(p03ToolHeadH)
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Well), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(c.Line), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(headH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.PaddingLeft(12), s.PaddingRight(12),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			iconName := b.Icon
			if iconName == "" {
				iconName = "terminal"
			}
			icon(iconName, 14, c.Muted)
			ui.Text(b.Text).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(p03LineHeight),
				s.TextColor(c.Ink), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
			)
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
			).Children(func() {
				if b.Meta != "" {
					ui.Text(b.Meta).Style(
						p03Type(kitSizeCaption, s.Regular, c.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
					)
				}
				switch b.State {
				case "ok":
					icon("check", 13, c.Subtle)
				case "error":
					icon("x", 13, kitToneText(false, kitToneErr))
				default:
					icon("chevron-down", 13, c.Subtle)
				}
			})
			if path := projectToolsPathFromText(b.Text); path != "" {
				p03DiffButton(a, c, path)
			}
		})
		if len(b.Output) > 0 {
			ui.Column().Style(
				s.Width(s.Fill), s.Direction(s.Vertical),
				s.PaddingTop(10), s.PaddingLeft(12), s.PaddingRight(12), s.PaddingBottom(10),
			).Children(func() {
				ui.Text(strings.Join(b.Output, "\n")).Selectable().Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.65),
					s.TextColor(c.Muted),
				)
			})
		}
	})
}

// p03LegacyProse 与 p03LocalProse 是旧存档与新版 03 审查正文。显示时替换旧
// 样例，避免旧档继续声称会改动正式环境。
const (
	p03LegacyProse = "键盘焦点与 1440×900 / 390×844 折叠复核已通过，可以热更新到当前窗口。该操作会改动正式环境，请确认后执行。"
	p03LocalProse  = "键盘焦点与 1440×900 / 390×844 折叠复核已通过。这里只做本地模拟：批准后进入模拟执行，不执行真实命令，也不改动正式环境，只有模拟成功才更新版本与快照。"
)

// p03ProseText 把旧档审查正文替换为本地演示说明。
func p03ProseText(text string) string {
	if text == p03LegacyProse {
		return p03LocalProse
	}
	return text
}

// p03Prose 画审查正文（.prose）：13px、行高 1.65、深色正文色 #E4E4E7；句子里的
// 尺寸数字按定稿排成行内代码（等宽 12px、浅色叠加底、4px 圆角、左右 5px 内边距）。
func p03Prose(c Colors, text string) {
	if text == "" {
		return
	}
	codeStyle := s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
		s.Background(c.Veil(0.06)), s.Padding(1, 5), s.Radius(4),
	)
	inline := []string{"1440×900", "390×844"}
	ui.RichText(func() {
		rest := text
		for rest != "" {
			idx, token := p03NextInlineCode(rest, inline)
			if idx < 0 {
				ui.Text(rest)
				break
			}
			if idx > 0 {
				ui.Text(rest[:idx])
			}
			ui.Text(token).Style(codeStyle)
			rest = rest[idx+len(token):]
		}
	}).Style(
		s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		s.LineHeight(1.65), s.TextColor(proseInkFor(c)),
	)
}

// p03NextInlineCode 找出 text 中最先出现的行内代码片段，返回字节位置与片段；
// 没有时返回 -1。
func p03NextInlineCode(text string, tokens []string) (int, string) {
	best := -1
	bestToken := ""
	for _, token := range tokens {
		if i := strings.Index(text, token); i >= 0 && (best < 0 || i < best) {
			best = i
			bestToken = token
		}
	}
	return best, bestToken
}

// p03ApprovalCard 画完整的热更新确认卡（.approval-well）：井色底、10px 圆角、
// 强细线边框、内边距 16×18、块间距 12。标题行是盾牌图标、确认卡标题与状态
// （待确认时为呼吸警示点与警示色文字；决定后换成绿/红点与结果标签）。键值区是
// 目标命令、回退快照、影响范围三行；底部左侧提示，待确认时右侧是「拒绝」与
// 「批准并热更新」两个按钮。
//
// 批准与拒绝只调用 d.ResolveApproval，与第 14 页待批队列及第 18 页共用同一条
// Approval 记录；本页不执行任何真实命令或热更新。
func p03ApprovalCard(a *App, c Colors, ap *Approval) {
	pending := ap.Status == ApprovalPending || ap.Status == ""
	tone := kitToneWarn
	switch ap.Status {
	case ApprovalApproved:
		tone = kitToneOK
	case ApprovalRejected:
		tone = kitToneErr
	}
	title := ap.ChatTitle
	if title == "" {
		title = ap.Title
	}
	status := ap.Status
	if status == "" {
		status = ApprovalPending
	}

	// 区域的可访问名称跟随确认状态变化：待确认时说明正在等待确认，决定后
	// 改为标题与结果（如「热更新到正式环境 · 已拒绝」），避免辅助树仍读出
	// 过期的「等待确认热更新」。
	regionLabel := "等待确认热更新"
	if !pending {
		regionLabel = "热更新到正式环境 · " + status
	}
	card := ui.Column().Style(
		kitWellStyle(false), s.Width(s.Fill), s.Direction(s.Vertical),
		s.Padding(p03WellPadV, p03WellPadH), s.Gap(p03WellGap),
	).Role(ui.RoleRegion).Label(regionLabel)
	card.Children(func() {
		// 标题行 .ap-head
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(10),
		).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
			).Children(func() {
				icon("shield", 16, c.Ink)
				ui.Text(title).Style(p03Type(kitSizeHeading, s.Semibold, c.Ink))
			})
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
			).Children(func() {
				if pending {
					kitBeacon(false, kitToneWarn)
				} else {
					kitDot(false, tone)
				}
				ui.Text(status).Role(ui.RoleStatus).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(p03LineHeight), s.TextColor(kitToneText(false, tone)), s.NoWrap(true),
				)
			})
		})

		// 键值区 .ap-kv
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6),
			s.PaddingTop(10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Children(func() {
			p03ApprovalLine(c, "目标命令", ap.Command, true, false)
			p03ApprovalLine(c, "回退快照", updateFlowRollbackNote(a.Demo()), false, true)
			p03ApprovalLine(c, "影响范围", ap.Scope, false, false)
		})

		flow := a.Demo().UpdateFlowState()
		if pending || flow.Phase == UpdateFlowFailed || flow.Phase == UpdateFlowStale {
			updateOutcomeRow(false, a.Demo())
		}
		if !pending {
			if text, tone := updateFlowStatus(a.Demo()); text != "" {
				p03ExecutionStatus(c, text, tone, flow.Phase == UpdateFlowRunning)
			}
		}

		// 底部 .ap-foot：提示与待确认时的两个按钮。
		hint := updateFlowApprovalHint(pending)
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
			s.PaddingTop(10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Children(func() {
			if hint != "" {
				ui.Text(hint).Style(p03Type(kitSizeCaption, s.Regular, c.Subtle))
			}
			if pending {
				reject := ap.RejectLabel
				if reject == "" {
					reject = "拒绝"
				}
				approve := ap.ApproveLabel
				if approve == "" {
					approve = "批准并热更新"
				}
				id := ap.ID
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
				).Children(func() {
					kitButton(false, kitBtnSecondary, reject, func() {
						updateFlowReject(a, id)
					})
					kitButton(false, kitBtnPrimary, approve, func() {
						updateFlowApprove(a, id)
					})
				})
			} else if flow.Phase == UpdateFlowFailed || flow.Phase == UpdateFlowStale {
				kitButtonWith(false, kitBtnSecondary, "重试模拟执行", func() {
					updateFlowRetry(a)
				}, func() {
					icon("rotate-ccw", 12, c.Muted)
					ui.Text("重试模拟执行")
				})
			}
		})
	})
}

// p03ExecutionStatus 画审批之后的模拟执行结果行，把批准状态与执行结果分开。
func p03ExecutionStatus(c Colors, text string, tone kitTone, running bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
	).Children(func() {
		if running {
			kitSpinRing()
		} else {
			kitDot(false, tone)
		}
		ui.Text(text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(p03LineHeight), s.TextColor(kitToneText(false, tone)),
			s.Grow(1), s.MinWidth(0),
		)
	})
}

// p03ApprovalLine 画确认卡的一行键值（.ap-line）：左列 76px 三级文字标签，
// 右列值与标签基线对齐；mono 为真时值用 12px 等宽一级文字（目标命令），
// tnum 为真时值用等宽数字（版本号）。
func p03ApprovalLine(c Colors, label, value string, mono, tnum bool) {
	if value == "" {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10),
	).Children(func() {
		ui.Text(label).Style(
			s.Width(p03KVLabelWidth), s.NoShrink(true),
			p03Type(kitSizeCaption, s.Regular, c.Subtle),
		)
		valStyle := p03Type(kitSizeCaption, s.Regular, c.Muted)
		switch {
		case mono:
			valStyle = s.Of(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(p03LineHeight),
				s.TextColor(c.Ink),
			)
		case tnum:
			valStyle = s.Of(valStyle, s.FontFeatures("tnum"))
		}
		ui.Text(value).Style(valStyle, s.Grow(1), s.MinWidth(0))
	})
}

// p03MsgActions 画消息底部的复制与重试（.msg-actions）。复制把审查文字写入本机
// 剪贴板；重试追加一条本地模拟回复（不执行任何命令，不改动真实会话）。
func p03MsgActions(a *App, c Colors, sessionID string, m *Message) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MarginTop(2),
	).Children(func() {
		p03ActionButton(c, "复制", "copy", func() {
			ui.Current().WriteClipboard(p03MessageText(m))
		})
		p03ActionButton(c, "重试", "rotate-ccw", func() {
			if sessionID == "" {
				sessionID = p03SessionID
			}
			a.Demo().AppendMockReply(sessionID,
				"（本地模拟）已重新核对独立审查结论：键盘焦点与 1440×900 / 390×844 折叠复核通过，未执行任何真实命令。")
		})
	})
}

// p03ActionButton 画 26×26 的安静图标按钮（.msg-actions .icon-btn）：无底色、
// 悬停浅色叠加；label 同时作为可访问名称与提示。
func p03ActionButton(c Colors, label, iconName string, onClick func()) {
	ui.Box().Style(
		s.Width(p03ActionSize), s.Height(p03ActionSize), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(c.Subtle), s.Cursor(s.CursorPointer),
		p03Wash, s.Hover(s.Background(c.Hover())),
		s.Pressed(s.Background(c.Active())),
	).Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		icon(iconName, 14, c.Subtle)
	})
}

// p03MessageText 把一条消息的审查文字拼成纯文本，供复制按钮写入剪贴板。
func p03MessageText(m *Message) string {
	if m == nil {
		return ""
	}
	var parts []string
	for _, b := range m.Blocks {
		if b.Text != "" {
			parts = append(parts, p03ProseText(b.Text))
		}
		if len(b.Output) > 0 {
			parts = append(parts, strings.Join(b.Output, "\n"))
		}
	}
	return strings.Join(parts, "\n")
}

// p03Type 是本页的常规文字样式：套件字体、字号、字重、颜色与定稿 1.5 行高。
func p03Type(size float32, weight s.Weight, col s.Color) s.Attr {
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(size)), s.FontWeight(weight),
		s.TextColor(col), s.LineHeight(p03LineHeight),
	)
}
