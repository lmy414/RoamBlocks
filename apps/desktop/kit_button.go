package main

// Buttons: the shared action controls of the Mio design.
//
//	kitButton(light, kitBtnPrimary, "添加供应商", onAdd)
//	kitButtonWith(light, kitBtnSecondary, "配置", onConfig, func() {
//		icon(...) // page's Kubai Line icon
//		ui.Text("配置")
//	})
//
// Every constructor returns ui.Element, so a page can chain .Style(...) to
// adjust a single property (a taller button in a page header, for example)
// and .Disabled(...) to disable it.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// kitButtonKind selects the look of a kit button.
type kitButtonKind int

const (
	// kitBtnPrimary is the one main action: ink fill, ground text (.btn-pri).
	kitBtnPrimary kitButtonKind = iota
	// kitBtnSecondary is a secondary action: a soft veil fill (.btn-sec).
	kitBtnSecondary
	// kitBtnGhost is an inline quiet action with no fill until hovered (.btn-ghost).
	kitBtnGhost
	// kitBtnDanger is the design's .danger-ghost: a quiet 32px action used to
	// open destructive or reset confirms. Color it with kitToneText(light,
	// kitToneErr) when a page wants it red.
	kitBtnDanger
)

// kitButtonMotion animates the hover fill and the 0.96 press scale.
var kitButtonMotion = ui.Animate(&ui.Transition{
	Colors: true, Pose: true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

var kitButtonStyles [2][4]s.Attr

func init() {
	for i, light := range [2]bool{false, true} {
		for kind := kitBtnPrimary; kind <= kitBtnDanger; kind++ {
			kitButtonStyles[i][kind] = kitButtonStyleOf(light, kind)
		}
	}
}

func kitButtonStyleOf(light bool, kind kitButtonKind) s.Attr {
	p := palette(light)
	base := []s.Attr{
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.NoShrink(true),
		s.BorderWidth(0), s.BorderColor(s.Transparent), s.Font(kitFontSans),
		s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
		kitButtonMotion, s.Disabled(s.Cursor(s.CursorDefault)),
	}
	switch kind {
	case kitBtnPrimary:
		return s.Of(append(base,
			s.Height(kitButtonHeight), s.Padding(0, 12), s.Radius(kitRadiusSmall),
			s.Background(p.Ink), s.TextColor(p.OnAccent()),
			s.Hover(s.Background(p.Ink.Alpha(0.9))),
			s.Pressed(s.Background(p.Ink.Alpha(0.82)), s.Scale(0.96)),
		)...)
	case kitBtnSecondary:
		txt := p.Muted
		if light {
			txt = p.Ink // html.theme-light .btn-sec keeps ink text
		}
		return s.Of(append(base,
			s.Height(kitButtonHeight), s.Padding(0, 10), s.Radius(kitRadiusSmall),
			s.Background(p.Veil(0.06)), s.TextColor(txt),
			s.Hover(s.Background(p.Veil(0.10)), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Veil(0.14)), s.TextColor(p.Ink), s.Scale(0.96)),
		)...)
	case kitBtnGhost:
		return s.Of(append(base,
			s.Height(26), s.Padding(0, 8), s.Radius(kitRadiusSmall),
			s.Background(s.Transparent), s.TextColor(p.Muted),
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
		)...)
	default: // kitBtnDanger: the design's .danger-ghost
		return s.Of(append(base,
			s.Height(32), s.Padding(0, 10), s.Radius(kitRadiusField),
			s.Background(s.Transparent), s.TextColor(p.Muted),
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
		)...)
	}
}

// kitButtonStyle returns the style of a kit button, for pages that build
// their own element (a split button, a menu trigger) with the same look.
func kitButtonStyle(light bool, kind kitButtonKind) s.Attr {
	if light {
		return kitButtonStyles[1][kind]
	}
	return kitButtonStyles[0][kind]
}

// kitButton is a kit button showing label and running onClick.
func kitButton(light bool, kind kitButtonKind, label string, onClick func()) ui.Element {
	return kitButtonWith(light, kind, label, onClick, func() { ui.Text(label) })
}

// kitButtonWith is a kit button whose content children builds, for a button
// with an icon and a label. label is the accessible name.
func kitButtonWith(light bool, kind kitButtonKind, label string, onClick func(), children func()) ui.Element {
	el := ui.Button("").Style(kitButtonStyle(light, kind))
	if label != "" {
		el = el.Label(label)
	}
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	if children != nil {
		el = el.Children(children)
	}
	return el
}

// kitTouchButton is the 44px touch-sized button of the mobile screens
// (.m-btn-pri / .m-btn-sec): it grows to share its row, has 8px corners and
// 13px medium text. Kinds other than kitBtnPrimary draw the soft secondary
// fill.
func kitTouchButton(light bool, kind kitButtonKind, label string, onClick func()) ui.Element {
	p := palette(light)
	bg, hover, txt := p.Veil(0.06), p.Veil(0.10), p.Ink
	if kind == kitBtnPrimary {
		bg, hover, txt = p.Ink, p.Ink.Alpha(0.9), p.OnAccent()
	}
	el := ui.Button("").Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Grow(1), s.NoShrink(true), s.MinHeight(kitTouchHeight), s.Padding(0, 14), s.Radius(8),
		s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(bg), s.TextColor(txt),
		s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(hover)),
		s.Pressed(s.Background(hover), s.Scale(0.97)),
		s.Disabled(s.Cursor(s.CursorDefault)),
	)
	if label != "" {
		el = el.Label(label)
	}
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	return el.Children(func() { ui.Text(label) })
}

// kitIconButton is the 36×36 icon button of card headers and toolbars
// (.icon-btn): no fill at rest, the hover wash when hovered, the active wash
// while active. children draws the icon; label is its accessible name.
func kitIconButton(light bool, active bool, label string, onClick func(), children func()) ui.Element {
	p := palette(light)
	el := ui.Button("").Style(
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.TextColor(p.Muted), s.Cursor(s.CursorPointer),
		kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
		s.Checked(s.Background(p.Active()), s.TextColor(p.Ink)),
		s.Disabled(s.Cursor(s.CursorDefault)),
	).Checked(active)
	if label != "" {
		el = el.Label(label)
	}
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	if children != nil {
		el = el.Children(children)
	}
	return el
}

// kitSelectButton is the closed select look (.st-select): a 32px elevated
// field with a strong border, the current value on the left and a chevron on
// the right. Callers open their menu or pop confirm from onClick and can
// override s.MinWidth (the default is 136, the small variant 78–82).
func kitSelectButton[V ui.StringValue](light bool, value V, onClick func()) ui.Element {
	el := ui.Button("").Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Height(kitInputHeight), s.MinWidth(136), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(kitRadiusField), s.Background(palette(light).Elevated),
		s.BorderWidth(1), s.BorderColor(palette(light).Strong),
		s.TextColor(palette(light).Ink), s.Font(kitFontSans), s.FontSize(kitSizeCaption),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.BorderColor(palette(light).Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
		s.Disabled(s.Cursor(s.CursorDefault)),
	).Label(value)
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	return el.Children(func() {
		ui.Text(value).Style(s.Grow(1), s.NoWrap(true), s.MaxLines(1))
		kitChevronDown(light)
	})
}

// kitChevronDown draws the small downward chevron of a select button in the
// palette's subtle ink. It is a 10×10 drawing, not a font glyph, so it looks
// the same in every fallback font.
func kitChevronDown(light bool) ui.Element {
	col := palette(light).Subtle
	return ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		pts := [][2]float32{
			{r.X + 1.25, r.Y + 3.25},
			{r.X + r.W/2, r.Y + 6.75},
			{r.X + r.W - 1.25, r.Y + 3.25},
		}
		p.StrokePolyline(pts, 1.5, col)
	})
}
