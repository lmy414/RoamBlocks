package main

// 公共连接横幅与全局模拟连接入口（#138）。
//
// 断线横幅由外壳在所有页面顶部统一绘制（桌面主卡片和窄窗顶部同一位置），
// 不再由第 17 页单独绘制；离线时横幅显示「立即重连」，重连失败时显示
// 「重试重连」并保持草稿与附件。顶部主区标题栏和设置页标题栏都提供全局
// 可见的模拟连接切换入口（宽窗与窄窗都显示），可模拟断线、重连、重试以及
// 「下次重连失败」的一次失败演示。所有操作只改本地模拟状态。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	connectionFailedBannerText   = "重连失败：本机桥接仍不可达（127.0.0.1:4173）· 已保留当前会话与草稿"
	connectionRetryLabel         = "重试重连"
	connectionOfflinePlaceholder = "离线草稿已本地保存，重连后可继续发送…"

	connectionStateOnlineLabel  = "模拟在线"
	connectionStateOfflineLabel = "模拟离线"
	connectionStateFailedLabel  = "模拟重连失败"
)

// connectionBannerDynamic 在当前状态不可发送时绘制公共横幅。它只订阅连接
// 状态版本，状态切换或重连失败时局部更新横幅，不重建页面和右栏搜索。
func connectionBannerDynamic(a *App, light bool) {
	ui.Dynamic(func() {
		c := connectionStoreFor(a)
		_ = c.Version().Get()
		if c.Online() {
			return
		}
		connectionBanner(a, light, c.State)
	})
}

// connectionBanner 是 38px 的公共连接提示条：警告灯、提示文字和重连按钮。
// 离线显示「立即重连」，重连失败显示「重试重连」；按钮只驱动本地模拟连接。
func connectionBanner(a *App, light bool, state string) {
	p := palette(light)
	text := p17OfflineBannerText
	button := p17ReconnectLabel
	if state == connectionFailed {
		text = connectionFailedBannerText
		button = connectionRetryLabel
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p17BannerHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.PaddingLeft(p17BannerPadH), s.PaddingRight(p17BannerPadH),
		s.Background(p17OfflineBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p17OfflineLine),
	)).Role(ui.RoleStatus).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Grow(1), s.MinWidth(0),
		)).Children(func() {
			kitBeacon(light, kitToneWarn)
			ui.Text(text).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
			))
		})
		reconnect := ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Height(26), s.PaddingLeft(10), s.PaddingRight(10), s.Radius(kitRadiusSmall),
			s.NoShrink(true), s.Background(p.Veil(0.06)), s.TextColor(p.Muted),
			s.Cursor(s.CursorPointer), p17HoverMotion,
			s.Hover(s.Background(p.Veil(0.10)), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Veil(0.14)), s.TextColor(p.Ink), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(button).OnClick(func() {
			connectionReconnect(a)
		})
		reconnect.Children(func() {
			icon("rotate-ccw", 12, p.Muted)
			ui.Text(button).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted), s.NoWrap(true),
			))
		})
	})
}

// connectionToggle 是主区标题栏与设置页标题栏共用的全局模拟连接入口：
// 显示当前模拟状态，菜单可模拟断线、重连、重试重连以及切换下一次重连失败。
// 宽窗与窄窗都显示同一个入口，页面切换或打开右栏工具后仍然可见。
func connectionToggle(a *App, light bool) {
	ui.Dynamic(func() {
		c := connectionStoreFor(a)
		_ = c.Version().Get()
		p := palette(light)
		visible := connectionStateOnlineLabel
		label := "模拟连接：在线"
		ink := p.Muted
		switch c.State {
		case connectionOffline:
			visible = connectionStateOfflineLabel
			label = "模拟连接：离线"
			ink = kitToneText(light, kitToneWarn)
		case connectionFailed:
			visible = connectionStateFailedLabel
			label = "模拟连接：重连失败"
			ink = kitToneText(light, kitToneWarn)
		}
		state := c.State
		failNext := c.FailNext
		ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Height(36), s.PaddingLeft(8), s.PaddingRight(8), s.Radius(kitRadiusInner),
			s.NoShrink(true), s.Background(s.Transparent), s.TextColor(ink),
			s.Cursor(s.CursorPointer), kitButtonMotion,
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).
			PopoverMenuButton(func(m *ui.Menu) {
				switch state {
				case connectionOnline:
					m.Item("模拟断线").Subtitle("所有模拟会话离线并保留草稿附件").OnClick(func() {
						connectionSimulateOffline(a)
					})
				case connectionOffline:
					m.Item("模拟重连").Subtitle("失败时可重试恢复").OnClick(func() {
						connectionReconnect(a)
					})
				case connectionFailed:
					m.Item("模拟重试重连").Subtitle("恢复到在线").OnClick(func() {
						connectionReconnect(a)
					})
				}
				m.Separator()
				m.Item("下次重连失败（模拟）").Checked(failNext).OnClick(func() {
					connectionSetFailNext(a, !failNext)
				})
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Offset: 6}}).Children(func() {
			if state == connectionOnline {
				icon("globe", 15, p.Muted)
			} else {
				kitBeacon(light, kitToneWarn)
			}
			ui.Text(visible).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(ink), s.NoWrap(true),
			))
		})
	})
}
