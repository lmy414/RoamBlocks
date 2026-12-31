package main

// Mio desktop design kit (issue #58).
//
// This is the shared visual language of the Mio desktop app: the light and
// dark palettes, typography, spacing, and the small native controls every
// screen composes (text, buttons, tags, inputs, switches, meters). It draws
// with MyGo's native UI (package ui) alone — no web view, no HTML.
//
// The values follow design/mio-ui (v12 Inset dual-card shell): a 52px
// workbench rail on the ground, a 240px collapsible sidebar and floating
// cards with an 8px inset and 20px corners. The dark palette is pages 02–18;
// the light palette is page 01.
//
//	func view() {
//		ui.Current().SetTheme(kitTheme(false))
//		p := palette(false)
//		ui.Column().Style(s.Background(p.Ground), s.Padding(24), s.Gap(12)).Children(func() {
//			kitTitle(false, "模型供应商与用量")
//			kitSub(false, "管理模型接入端点与月度用量熔断上限。")
//			kitButton(false, kitBtnPrimary, "添加供应商", func() { /* … */ })
//		})
//	}

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Colors is one appearance of the Mio palette: every field is a
// style.Color that style attributes (s.Background, s.TextColor…) take
// directly. Use palette(light) to get the light or dark set.
type Colors struct {
	Ground   s.Color // window ground behind the cards (--bg-ground)
	Card     s.Color // main and side card surfaces (--bg-card)
	Well     s.Color // code blocks, tool output, inset wells (--bg-well)
	Elevated s.Color // inputs, controls and floating pills (--bg-elevated)
	Ink      s.Color // primary text and the accent fill (--ink, --accent)
	Muted    s.Color // secondary text (--ink-2)
	Subtle   s.Color // tertiary text and placeholders (--ink-3)
	Line     s.Color // hairline dividers and borders (--line)
	Strong   s.Color // stronger borders (--line-strong)
}

// The design tokens from design/mio-ui/DESIGN.md §3, parsed once.
var (
	lightColors = Colors{
		Ground:   s.Hex("#F3F3F7"),
		Card:     s.Hex("#FFFFFF"),
		Well:     s.Hex("#F7F7FA"),
		Elevated: s.Hex("#F1F1F5"),
		Ink:      s.Hex("#09090B"),
		Muted:    s.Hex("#52525B"),
		Subtle:   s.Hex("#63636D"),
		Line:     s.RGBA(9, 9, 11, 0.08),
		Strong:   s.RGBA(9, 9, 11, 0.14),
	}
	darkColors = Colors{
		Ground:   s.Hex("#0A0A0B"),
		Card:     s.Hex("#141416"),
		Well:     s.Hex("#0E0E10"),
		Elevated: s.Hex("#1C1C1F"),
		Ink:      s.Hex("#F4F4F5"),
		Muted:    s.Hex("#B4B4BC"),
		Subtle:   s.Hex("#8E8E96"),
		Line:     s.RGBA(255, 255, 255, 0.07),
		Strong:   s.RGBA(255, 255, 255, 0.12),
	}
)

// palette returns the Mio colors for the appearance: light is page 01,
// dark is pages 02–18. The returned Colors is the kit's own value, so
// Colors' methods (Hover, Active, Veil, OnAccent) know the appearance.
// paletteBase returns the raw Mio colors of one appearance, without the
// global appearance override. Tests and style caches use it directly.
func paletteBase(light bool) Colors {
	if light {
		return lightColors
	}
	return darkColors
}

// palette returns the Mio colors for the appearance requested by the design
// (light is page 01, dark is pages 02–18). When the app has an active
// appearance preference (#145), light/dark/system overrides the per-page
// design hint so every page tool and dialog follows the same theme.
func palette(light bool) Colors {
	return paletteBase(effectiveLight(light))
}

// IsLight reports whether c is the light palette returned by palette(true).
func (c Colors) IsLight() bool { return c == lightColors }

// Hover is the --bg-hover wash behind hovered rows, icon buttons and ghost
// buttons: rgba(255,255,255,0.05) dark, rgba(9,9,11,0.045) light.
func (c Colors) Hover() s.Color {
	if c.IsLight() {
		return s.RGBA(9, 9, 11, 0.045)
	}
	return s.RGBA(255, 255, 255, 0.05)
}

// Active is the --bg-active wash of selected rows and active icon buttons:
// rgba(255,255,255,0.085) dark, rgba(9,9,11,0.075) light.
func (c Colors) Active() s.Color {
	if c.IsLight() {
		return s.RGBA(9, 9, 11, 0.075)
	}
	return s.RGBA(255, 255, 255, 0.085)
}

// Veil returns a translucent ink wash for the appearance: white in the dark
// theme, near-black in the light one. The design writes these as
// rgba(255,255,255,a) / rgba(9,9,11,a) pairs for secondary buttons, tags,
// the meter track and the switch track.
func (c Colors) Veil(alpha float32) s.Color {
	if c.IsLight() {
		return s.RGBA(9, 9, 11, alpha)
	}
	return s.RGBA(255, 255, 255, alpha)
}

// OnAccent is the text color on an ink filled control (primary buttons,
// switches): the ground, as .btn-pri's var(--bg-chrome) resolves.
func (c Colors) OnAccent() s.Color { return c.Ground }

// Typefaces: the design's --font and --mono stacks, in DirectWrite's order.
// MyGo falls back through the list and then the system's own for scripts
// the first family lacks (Chinese uses Microsoft YaHei on Windows).
const (
	kitFontSans = "Segoe UI, Microsoft YaHei UI, Microsoft YaHei, PingFang SC, Noto Sans SC, sans-serif"
	kitFontMono = "JetBrains Mono, Cascadia Mono, Consolas, Courier New, monospace"
)

// Type scale, in DIPs. 13 is the 1x body size; nothing goes below 12.
const (
	kitSizeCaption = 12
	kitSizeBody    = 13
	kitSizeHeading = 14
	kitSizeTitle   = 19
)

// Geometry of the Inset shell and its controls, in DIPs.
const (
	kitInsetGap    = 8   // window edge and gap between the two cards
	kitRadiusCard  = 20  // floating card corners
	kitRadiusInner = 12  // 36px controls inside a card (20 − 8)
	kitRadiusField = 7   // inputs, selects, segmented control
	kitRadiusSmall = 6   // compact buttons, pager, count, kbd
	kitRadiusPill  = 999 // switches, dots, pills

	kitRailWidth        = 52  // leftmost workbench rail
	kitSidebarWidth     = 240 // collapsible session/settings sidebar
	kitPaneWidth        = 328 // right card
	kitCardHeaderHeight = 52  // card header bar (36px controls + 8px padding)
	kitButtonHeight     = 28  // .btn-pri / .btn-sec
	kitInputHeight      = 32  // .st-input / .st-select / search boxes
	kitTouchHeight      = 44  // mobile tap targets (>= 44px)
)

// Motion durations, in the order the design uses them.
const (
	kitDurFast   = 140 * time.Millisecond // hover washes, color changes
	kitDurPress  = 100 * time.Millisecond // press scale
	kitDurSwitch = 180 * time.Millisecond // switch track and knob
	kitDurReveal = 580 * time.Millisecond // sidebar and pane width reveal
)

// kitEaseInset is the Inset shell curve for the 580ms sidebar/pane
// transition: cubic-bezier(0.32, 0.72, 0, 1).
func kitEaseInset() ui.Easing { return ui.CubicBezier(0.32, 0.72, 0, 1) }

// kitTheme returns the MyGo window theme for an appearance, so built-in
// widgets (menus, toasts, scroll bars, carets, focus rings) and text
// defaults follow the Mio palette. Apply it with ui.Current().SetTheme
// while a view is made, or ui.Themed(kitTheme(light)).
func kitTheme(light bool) *ui.Theme {
	p := palette(light)
	return kitThemeFor(p, appearanceFontScale())
}

// kitThemeFor builds the MyGo theme for one palette and font scale.
func kitThemeFor(p Colors, fontScale float32) *ui.Theme {
	light := p.IsLight()
	var base *ui.Theme
	if light {
		base = ui.LightTheme()
	} else {
		base = ui.DarkTheme()
	}
	t := *base
	t.Dark = !light
	t.Background = p.Ground
	t.Surface = p.Elevated
	t.SurfaceHover = p.Elevated.Mix(p.Ink, 0.06)
	t.SurfacePressed = p.Elevated.Mix(p.Ink, 0.12)
	t.Border = p.Line
	t.BorderStrong = p.Strong
	t.Text = p.Ink
	t.TextMuted = p.Muted
	t.Accent = p.Ink
	t.AccentHover = p.Ink.Alpha(0.9)
	t.AccentPressed = p.Ink.Alpha(0.8)
	t.AccentText = p.OnAccent()
	t.InactiveAccent = p.Subtle
	t.Danger = kitToneText(light, kitToneErr)
	t.Warning = kitToneText(light, kitToneWarn)
	t.Success = kitToneText(light, kitToneOK)
	t.Selection = p.Ink.Alpha(0.2)
	t.Focus = p.Ink
	t.FocusRingWidth = 2
	t.FocusRingOffset = -2
	t.Scrollbar = p.Muted.Alpha(0.35)
	t.Radius = 8
	t.Font = kitFontSans
	t.FontSize = kitSizeBody * fontScale
	t.Spacing = 4
	return &t
}

// kitDivider is a 1px hairline rule in the palette's Line color, filling
// its column horizontally.
func kitDivider(light bool) ui.Element {
	return ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(palette(light).Line))
}

// kitCardStyle is the surface of a floating Inset card: the card color, 20px
// corners, clipped contents, and the light theme's 1px hairline ring. Pair
// it with s.Grow(1), s.MinWidth(0) or a fixed width as the shell lays out.
func kitCardStyle(light bool) s.Attr {
	p := palette(light)
	if p.IsLight() {
		return s.Of(
			s.Direction(s.Vertical), s.Background(p.Card), s.Radius(kitRadiusCard), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Spread: 1, Color: p.Line}),
		)
	}
	return s.Of(s.Direction(s.Vertical), s.Background(p.Card), s.Radius(kitRadiusCard), s.Overflow(s.Clip))
}

// kitWellStyle is the inset well used for approval blocks, tool output and
// code blocks: the well color, 10px corners and a strong hairline border.
func kitWellStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(s.Background(p.Well), s.Radius(10), s.BorderWidth(1), s.BorderColor(p.Strong))
}

// proseInkFor returns the running-text color: the palette ink on light and
// the design's softer #E4E4E7 on dark.
func proseInkFor(p Colors) s.Color {
	if p.IsLight() {
		return p.Ink
	}
	return s.Hex("#E4E4E7")
}
