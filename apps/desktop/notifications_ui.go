package main

// 通知中心入口与面板（#148）。
//
// 入口放在主区顶栏与设置页顶栏，宽窗和窄窗共用同一按钮。点击后在窗口右侧
// 打开通知面板，展示未读、待批与稍后数量，按类别汇总六类通知，支持单条已读、
// 全部已读、稍后提醒、恢复提醒与定位来源。面板只读写本地演示状态，不发送
// 真实系统通知，不连接真实会话、模型、终端、文件或后端。

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	notificationTitle        = "通知中心"
	notificationEntryLabel   = "通知"
	notificationCloseLabel   = "关闭通知"
	notificationReadAllLabel = "全部已读"
	notificationEmptyTitle   = "暂无通知"
	notificationEmptyHint    = "当前没有待处理的本地模拟通知。"
	notificationSnoozedEmpty = "当前没有待处理通知，稍后提醒会显示在下方。"
	notificationLocalNote    = "仅本地模拟，不发送系统通知"
)

// notificationKindLabel 返回类别在面板里的中文标签。
func notificationKindLabel(kind string) string {
	switch kind {
	case NotificationKindUnread:
		return "会话未读"
	case NotificationKindApproval:
		return "审批"
	case NotificationKindPlan:
		return "计划"
	case NotificationKindResult:
		return "执行结果"
	case NotificationKindBudget:
		return "超额"
	case NotificationKindAnomaly:
		return "异常"
	}
	return "通知"
}

func notificationSeverityTone(severity string) kitTone {
	switch severity {
	case NotificationSeverityOK:
		return kitToneOK
	case NotificationSeverityWarn:
		return kitToneWarn
	case NotificationSeverityError:
		return kitToneErr
	case NotificationSeverityInfo:
		return kitToneLive
	}
	return kitToneNeutral
}

// notificationSourceLabel 返回来源说明，显式事件没有 Detail 时按类别兜底。
func notificationSourceLabel(n Notification) string {
	if d := n.Source.Detail; d != "" {
		return d
	}
	return notificationKindLabel(n.Kind)
}

// notificationBellCount 在绑定中读取所有来源版本并返回角标数量。
func notificationBellCount(a *App) int {
	if a == nil {
		return 0
	}
	if lc := liveFor(a); lc != nil {
		return liveNotificationUnreadCount(a, lc)
	}
	c := notificationCenterFor(a)
	_ = c.Version().Get()
	_ = a.DemoVersion().Get()
	_ = connectionStoreFor(a).Version().Get()
	_ = scheduleStoreFor(a).Version().Get()
	_ = sessionWorkspaceFor(a).Version().Get()
	if scene := delegateSceneFor(a); scene != nil {
		_ = scene.Version().Get()
	}
	return c.UnreadCount()
}

// notificationToggle 切换通知面板。
func notificationToggle(a *App) {
	if a == nil {
		return
	}
	c := notificationCenterFor(a)
	if c.IsOpen() {
		c.Close()
		return
	}
	openNotifications(a)
}

func openNotifications(a *App) {
	if lc := liveFor(a); lc != nil {
		liveInboxStateFor(a, lc).showApprovals.Set(false)
	}
	notificationCenterFor(a).Open()
}

// notificationBellButton 是顶栏的通知入口按钮，右上角显示未读角标。
func notificationBellButton(a *App, light bool) ui.Element {
	p := palette(light)
	el := ui.Button("").Style(s.Of(
		s.Width(28), s.Height(28), s.Radius(kitRadiusSmall), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.TextColor(p.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	)).Role(ui.RoleButton).Focusable().Label(notificationEntryLabel).OnClick(func() {
		notificationToggle(a)
	})
	el.Children(func() {
		ui.ZStack().Style(s.Width(16), s.Height(16)).Children(func() {
			icon("activity", 16, p.Muted)
			ui.Dynamic(func() {
				n := notificationBellCount(a)
				if n <= 0 {
					return
				}
				text := strconv.Itoa(n)
				if n > 99 {
					text = "99+"
				}
				ui.Row().Style(s.Of(
					s.Position(s.Absolute), s.Top(-5), s.Right(-8),
					s.MinWidth(15), s.Height(15), s.Padding(0, 4), s.Radius(kitRadiusPill),
					s.Background(p.Ink), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				)).Children(func() {
					ui.Text(text).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(10)), s.FontWeight(s.Semibold),
						s.TextColor(p.OnAccent()), s.NoWrap(true), s.MaxLines(1),
					))
				})
			})
		})
	})
	return el
}

// notificationDialog 在当前窗口绘制右侧通知面板，由外壳在每一页调用一次。
func notificationDialog(a *App, light bool) {
	if a == nil {
		return
	}
	c := notificationCenterFor(a)
	ui.DialogBase(c.OpenSignal(), func(backdrop, panel ui.Element) {
		p := palette(light)
		size := ui.Current().Size()
		backdrop.Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(12),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End),
			s.Background(s.RGBA(0, 0, 0, 0.46)),
		))
		var live *liveInboxState
		if lc := liveFor(a); lc != nil {
			live = liveInboxStateFor(a, lc)
		}
		panel.Role(ui.RoleDialog).Label(func() string {
			if live != nil && live.showApprovals.Get() {
				return "审批队列"
			}
			return notificationTitle
		}).Style(s.Of(
			s.Width(func() float32 {
				w := size.Get().Width - 24
				if w > 420 {
					w = 420
				}
				if w < 0 {
					w = 0
				}
				return w
			}),
			s.Height(func() float32 {
				h := size.Get().Height - 24
				if h > 860 {
					h = 860
				}
				if h < 200 {
					h = 200
				}
				return h
			}),
			s.Direction(s.Vertical), s.Background(p.Card), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(p.Strong), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.56)}),
			s.Font(kitFontSans),
		))
		ui.Dynamic(func() {
			if lc := liveFor(a); lc != nil {
				if live.showApprovals.Get() {
					liveApprovalDialogContent(lc, live, c, light, p)
				} else {
					liveNotificationDialogContent(a, lc, c, light, p)
				}
				return
			}
			_ = c.Version().Get()
			_ = a.DemoVersion().Get()
			_ = connectionStoreFor(a).Version().Get()
			_ = scheduleStoreFor(a).Version().Get()
			_ = sessionWorkspaceFor(a).Version().Get()
			if scene := delegateSceneFor(a); scene != nil {
				_ = scene.Version().Get()
			}
			notificationPanelContent(a, c, light, p)
		})
	})
}

func notificationPanelContent(a *App, c *NotificationCenter, light bool, p Colors) {
	summary := c.Summary()
	notificationPanelHeader(c, light, p, summary)
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.Line))
	body := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("通知列表")
	body.Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(4, 14, 14, 14), s.Direction(s.Vertical), s.Gap(2),
		)).Children(func() {
			active := c.Active()
			snoozed := c.SnoozedList()
			if len(active) == 0 && len(snoozed) == 0 {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Align(s.Center), s.Padding(28, 12), s.Gap(6),
				)).Children(func() {
					ui.Text(notificationEmptyTitle).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Muted),
					))
					ui.Text(notificationEmptyHint).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					))
				})
				return
			}
			if len(active) == 0 {
				ui.Text(notificationSnoozedEmpty).Style(s.Of(
					s.Width(s.Fill), s.Padding(10, 2), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.LineHeight(1.55), s.TextColor(p.Subtle),
				))
			}
			for _, n := range active {
				notificationRow(a, c, light, p, n)
			}
			if len(snoozed) > 0 {
				ui.Text(fmt.Sprintf("稍后提醒（%d）", len(snoozed))).Style(s.Of(
					s.Width(s.Fill), s.PaddingTop(14), s.PaddingBottom(6), s.Font(kitFontSans),
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
				))
				for _, n := range snoozed {
					notificationRow(a, c, light, p, n)
				}
			}
		})
	})
}

func notificationPanelHeader(c *NotificationCenter, light bool, p Colors, summary NotificationSummary) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 12, 16), s.Gap(8),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			icon("activity", 16, p.Muted)
			ui.Text(notificationTitle).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold),
				s.TextColor(p.Ink), s.NoWrap(true),
			))
			ui.Spacer()
			readAll := kitButtonWith(light, kitBtnGhost, notificationReadAllLabel, func() {
				c.MarkAllRead()
			}, func() {
				ui.Text(notificationReadAllLabel)
			})
			readAll = readAll.Disabled(summary.Unread == 0)
			closeBtn := ui.Button("").Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(kitRadiusSmall), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(p.Hover())),
			)).Label(notificationCloseLabel).Focusable().OnClick(func() { c.Close() })
			closeBtn.Children(func() { icon("x", 14, p.Muted) })
		})
		ui.Text(fmt.Sprintf("未读 %d · 待批 %d · 稍后 %d", summary.Unread, summary.PendingApprovals, summary.Snoozed)).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.FontWeight(s.Medium), s.TextColor(p.Muted), s.FontFeatures("tnum"),
		))
		ui.Text(fmt.Sprintf("会话未读 %d · 审批 %d · 计划 %d · 执行结果 %d · 超额 %d · 异常 %d",
			summary.ByKind[NotificationKindUnread],
			summary.ByKind[NotificationKindApproval],
			summary.ByKind[NotificationKindPlan],
			summary.ByKind[NotificationKindResult],
			summary.ByKind[NotificationKindBudget],
			summary.ByKind[NotificationKindAnomaly],
		)).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.55), s.TextColor(p.Subtle), s.FontFeatures("tnum"),
		))
		ui.Text(notificationLocalNote).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		))
	})
}

func notificationRow(a *App, c *NotificationCenter, light bool, p Colors, n Notification) {
	tone := notificationSeverityTone(n.Severity)
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(10, 8), s.Direction(s.Vertical), s.Gap(5),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			if !n.Read {
				kitDot(light, tone)
			}
			kitTag(light, notificationKindLabel(n.Kind))
			if n.Snoozed {
				kitTag(light, "稍后")
			}
			ui.Spacer()
			if n.Time != "" {
				ui.Text(n.Time).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true),
				))
			}
			if n.Read {
				ui.Text("已读").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.NoWrap(true),
				))
			}
		})
		titleColor := p.Ink
		if n.Read {
			titleColor = p.Muted
		}
		ui.Text(n.Title).Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(titleColor),
		))
		if n.Body != "" {
			ui.Text(n.Body).Style(s.Of(
				s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.LineHeight(1.55), s.TextColor(p.Muted),
			))
		}
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Wrap(true),
		)).Children(func() {
			ui.Text("来源：" + notificationSourceLabel(n)).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.SingleLine(true), s.Ellipsis("…"),
			))
			notificationAction(light, "定位", "定位来源："+n.Title, func() {
				c.Locate(n.ID)
			})
			if !n.Read {
				notificationAction(light, "标为已读", "标为已读："+n.Title, func() {
					c.MarkRead(n.ID)
				})
			}
			if n.Snoozed {
				notificationAction(light, "恢复提醒", "恢复提醒："+n.Title, func() {
					c.Restore(n.ID)
				})
			} else {
				notificationAction(light, "稍后", "稍后提醒："+n.Title, func() {
					c.Snooze(n.ID)
				})
			}
		})
	})
	_ = a
	_ = row
}

func notificationAction(light bool, visible, label string, onClick func()) ui.Element {
	return kitButtonWith(light, kitBtnGhost, label, onClick, func() {
		ui.Text(visible)
	}).Style(s.Height(26), s.Padding(0, 7), s.FontSize(kitFont(kitSizeCaption)))
}
