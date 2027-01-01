package main

// Windows 原生自绘标题栏（#215）。
//
// 使用 MyGo 的 TitleBarHidden + HideWindowButtons 保留 Windows 原生阴影、
// 圆角与四边调整大小（含顶部边缘），由原生 UI 绘制跟随当前主题与缩放的
// 标题栏：左侧为 Mio 头像与标题，中间空白与标题区支持 DragWindow 拖移及
// 双击最大化/还原，右侧提供最小化、最大化/还原（含 MaximizeButton 贴靠布局
// 命中）与关闭按钮。
//
// 仅在真实窗口入口（main.go 的 runWindow）包裹 a.View，保留 -capture 与
// 各页 ui.NewTester(a.View, ...) 的原有内容区与回归基准。

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// desktopTitleBarHeight 是 Windows 11 标准标题栏高度（DIP）。
	desktopTitleBarHeight = 32
	// titlebarButtonWidth 是 Windows 标准标题栏控制按钮宽度（DIP）。
	titlebarButtonWidth = 46
	titlebarLocalMaxKey = "titlebar.maximized"
)

type windowTitleBarActions struct {
	minimize       func()
	toggleMaximize func()
	close          func()
	maximized      *ui.Signal[bool]
}

type titlebarKey struct {
	rev        uint64
	page       int
	systemDark bool
}

func titlebarMaximizedSignal(a *App) *ui.Signal[bool] {
	if a == nil {
		return ui.NewSignal(false)
	}
	if sig, ok := a.Local(titlebarLocalMaxKey, func() any { return ui.NewSignal(false) }).(*ui.Signal[bool]); ok && sig != nil {
		return sig
	}
	return ui.NewSignal(false)
}

// titlebarPalette 解析标题栏当前使用的调色板与明暗状态，统一对齐 #210 的
// appearanceTitlebarTheme(a)，保证标题栏与窗口底色始终一致。
func titlebarPalette(a *App) (bool, Colors) {
	info := appearanceTitlebarTheme(a)
	return info.IsLight, info.Colors
}

// drawWindowContent 在真实窗口内包裹 a.View：顶部为跟随主题的自绘标题栏，
// 下方为占满剩余高度的原有应用视图。-capture 与原有 Tester 入口仍直接调用 a.View。
func drawWindowContent(a *App) {
	drawWindowContentWith(a, nil)
}

func drawWindowContentWith(a *App, actions *windowTitleBarActions) {
	if a == nil {
		return
	}
	st := appearanceFor(a)
	appearanceSetActive(st)
	applySystemThemes(ui.Current(), st)

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		drawWindowTitleBar(a, actions)
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(a.View)
	})
}

func drawWindowTitleBar(a *App, actions *windowTitleBarActions) {
	c := ui.Current()
	st := appearanceFor(a)
	maxSig := titlebarMaximizedSignal(a)
	if actions != nil && actions.maximized != nil {
		maxSig = actions.maximized
	}
	winActive := c.WindowActive()

	ui.DynamicOnFunc(func() titlebarKey {
		var rev uint64
		if st != nil && st.rev != nil {
			rev = st.rev.Get()
		}
		dark := false
		if st != nil && st.Theme() == appearanceThemeSystem {
			dark = c.Theme().Dark
		}
		return titlebarKey{
			rev:        rev,
			page:       a.Page(),
			systemDark: dark,
		}
	}, func(key titlebarKey) {
		appearanceSetActive(st)
		if st != nil && st.Theme() == appearanceThemeSystem {
			st.setSystemLight(!key.systemDark)
		}
		light, p := titlebarPalette(a)

		onMinimize := func() {
			if actions != nil && actions.minimize != nil {
				actions.minimize()
				return
			}
			if w := mygo.CurrentWindow(); w != nil {
				w.Minimize()
			}
		}
		onToggleMax := func() {
			if actions != nil && actions.toggleMaximize != nil {
				actions.toggleMaximize()
				return
			}
			if w := mygo.CurrentWindow(); w != nil {
				w.ToggleMaximize()
			}
		}
		onClose := func() {
			if actions != nil && actions.close != nil {
				actions.close()
				return
			}
			if w := mygo.CurrentWindow(); w != nil {
				w.Close()
			}
		}

		fgColor := func() s.Color {
			if !winActive.Get() {
				return p.Muted
			}
			return p.Ink
		}

		ui.Row().DragWindow().Style(s.Of(
			s.Width(s.Fill),
			s.Height(desktopTitleBarHeight),
			s.NoShrink(true),
			s.Background(p.Ground),
			s.Direction(s.Horizontal),
			s.Align(s.Center),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Height(desktopTitleBarHeight),
				s.Padding(0, 8, 0, 12),
				s.Direction(s.Horizontal),
				s.Align(s.Center),
				s.Gap(8),
				s.NoShrink(true),
			)).Children(func() {
				avatar(true, 18)
				ui.Text("Mio").Style(
					s.Font(kitFontSans),
					s.FontSize(kitFont(kitSizeCaption)),
					s.FontWeight(s.Medium),
					s.NoWrap(true),
					s.Dynamic(func() s.Attr { return s.TextColor(fgColor()) }),
				)
			})

			ui.Spacer()

			titlebarCaptionButton("最小化", p.Hover(), p.Active(), onMinimize, func() {
				ui.Dynamic(func() { icon("minus", 14, fgColor()) })
			})
			maxLabel := func() string {
				if maxSig.Get() {
					return "还原"
				}
				return "最大化"
			}
			titlebarCaptionButton(maxLabel, p.Hover(), p.Active(), onToggleMax, func() {
				ui.Dynamic(func() {
					name := "square"
					if maxSig.Get() {
						name = "copy"
					}
					icon(name, 12, fgColor())
				})
			}).MaximizeButton()

			closeHover := s.Hex("#C42B1C")
			closePressed := s.Hex("#B02518")
			if light {
				closeHover = s.RGBA(232, 17, 35, 0.16)
				closePressed = s.RGBA(232, 17, 35, 0.24)
			}
			titlebarCaptionButton("关闭", closeHover, closePressed, onClose, func() {
				ui.Dynamic(func() { icon("x", 14, fgColor()) })
			})
		})
	}, func(x, y titlebarKey) bool { return x == y })
}

func titlebarCaptionButton[V ui.StringValue](label V, hoverBg, pressedBg s.Color, onClick func(), children func()) ui.Element {
	btn := ui.Button("").Style(s.Of(
		s.Width(titlebarButtonWidth),
		s.Height(desktopTitleBarHeight),
		s.Padding(0),
		s.Radius(0),
		s.NoShrink(true),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.Cursor(s.CursorPointer),
		shellHoverMotion,
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Background(pressedBg)),
	)).Label(label).OnClick(onClick)
	btn.Children(children)
	return btn
}
