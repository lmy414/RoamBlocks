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
	systemDark bool
	maximized  bool
	active     bool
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

// titlebarPalette 解析标题栏当前使用的调色板与明暗状态。
// 独立开发阶段复用 appearanceGlobalLight(appearanceFor(a)) 与 palette；
// 待 #210 合入后可直接切换为 appearanceTitlebarTheme(a)。
func titlebarPalette(a *App) (bool, Colors) {
	light := appearanceGlobalLight(appearanceFor(a))
	p := palette(light)
	return p.IsLight(), p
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
			systemDark: dark,
			maximized:  maxSig.Get(),
			active:     winActive.Get(),
		}
	}, func(key titlebarKey) {
		appearanceSetActive(st)
		if st != nil && st.Theme() == appearanceThemeSystem {
			st.setSystemLight(!key.systemDark)
		}
		light, p := titlebarPalette(a)
		fg := p.Ink
		if !key.active {
			fg = p.Muted
		}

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
					s.TextColor(fg),
					s.NoWrap(true),
				)
			})

			ui.Spacer()

			titlebarCaptionButton("最小化", "minus", 14, fg, p.Hover(), onMinimize)
			maxIcon, maxLabel := "square", "最大化"
			if key.maximized {
				maxIcon, maxLabel = "copy", "还原"
			}
			titlebarCaptionButton(maxLabel, maxIcon, 12, fg, p.Hover(), onToggleMax).MaximizeButton()

			closeHover := s.Hex("#C42B1C")
			if light {
				closeHover = s.RGBA(232, 17, 35, 0.16)
			}
			titlebarCaptionButton("关闭", "x", 14, fg, closeHover, onClose)
		})
	}, func(x, y titlebarKey) bool { return x == y })
}

func titlebarCaptionButton(label, iconName string, iconSize float32, fg, hoverBg s.Color, onClick func()) ui.Element {
	btn := ui.Row().Style(s.Of(
		s.Width(titlebarButtonWidth),
		s.Height(desktopTitleBarHeight),
		s.NoShrink(true),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		shellHoverMotion,
		s.Hover(s.Background(hoverBg)),
	)).Label(label).Role(ui.RoleButton).Focusable().OnClick(onClick)
	btn.Children(func() {
		icon(iconName, iconSize, fg)
	})
	return btn
}
