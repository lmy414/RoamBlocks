package main

// Tags, badges and status marks: the compact labels, counts, dots, beacons,
// spinning rings and meters shared by the Mio screens. Their tones use the
// design's four dot colors (#60A5FA live, #52C48A ok, #D9A441 warn, #E06C75
// error) for dots, and WCAG AA text colors for tone-colored labels.

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// kitTone is the semantic color of a dot, beacon, tag or status label.
type kitTone int

const (
	kitToneNeutral kitTone = iota
	kitToneLive
	kitToneOK
	kitToneWarn
	kitToneErr
)

// The design's dot colors (--dot-live, --dot-ok, --dot-warn, --dot-err),
// the same in both appearances.
var (
	kitLiveColor = s.Hex("#60A5FA")
	kitOKColor   = s.Hex("#52C48A")
	kitWarnColor = s.Hex("#D9A441")
	kitErrColor  = s.Hex("#E06C75")
)

// kitToneColor returns the dot color of a tone: the exact design values for
// live, ok, warn and error; the palette's subtle ink for neutral.
func kitToneColor(light bool, tone kitTone) s.Color {
	light = effectiveLight(light)
	switch tone {
	case kitToneLive:
		return kitLiveColor
	case kitToneOK:
		return kitOKColor
	case kitToneWarn:
		return kitWarnColor
	case kitToneErr:
		return kitErrColor
	default:
		return palette(light).Subtle
	}
}

// kitToneText returns the text color of a tone, at WCAG AA (>= 4.5:1) on the
// card in both appearances: the dot color on dark, a darker shade on light.
func kitToneText(light bool, tone kitTone) s.Color {
	light = effectiveLight(light)
	switch tone {
	case kitToneLive:
		if light {
			return s.Hex("#2563EB")
		}
		return kitLiveColor
	case kitToneOK:
		if light {
			return s.Hex("#1A7F4B")
		}
		return kitOKColor
	case kitToneWarn:
		if light {
			return s.Hex("#8A5A00")
		}
		return kitWarnColor
	case kitToneErr:
		if light {
			return s.Hex("#B4232E")
		}
		return kitErrColor
	default:
		return palette(light).Muted
	}
}

// kitTag is the small tag pill (.tag-pill): 20px high, 4px corners, a veil
// fill and 12px muted text.
func kitTag[V ui.StringValue](light bool, v V) ui.Element {
	p := palette(light)
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Height(20), s.Padding(0, 7), s.Radius(4), s.Background(p.Veil(0.05)), s.NoShrink(true),
	).Children(func() {
		ui.Text(v).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted), s.NoWrap(true), s.MaxLines(1))
	})
}

// kitCount is the count chip of sidebar rows and lists (.sb-count): at least
// 20×20, 6px corners, a veil fill and 12px semibold text.
func kitCount[V ui.StringValue](light bool, v V) ui.Element {
	p := palette(light)
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Height(20), s.MinWidth(20), s.Padding(0, 6), s.Radius(kitRadiusSmall),
		s.Background(p.Veil(0.05)), s.NoShrink(true),
	).Children(func() {
		ui.Text(v).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(p.Muted), s.NoWrap(true), s.MaxLines(1))
	})
}

// kitKbd is a keyboard shortcut chip (.cmd-kbd): 12px subtle text on a veil
// fill with 4px corners.
func kitKbd[V ui.StringValue](light bool, v V) ui.Element {
	p := palette(light)
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(1, 6), s.Radius(4), s.Background(p.Veil(0.06)), s.NoShrink(true),
	).Children(func() {
		ui.Text(v).Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.NoWrap(true), s.MaxLines(1))
	})
}

// kitPillStyle is the floating pill look (.floating-pill) used for chips
// like "2 个运行中" over the chat: 28px high, fully rounded, elevated fill and
// a strong hairline border.
func kitPillStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(7),
		s.Height(28), s.Padding(0, 12), s.Radius(kitRadiusPill), s.NoShrink(true),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
	)
}

// kitPill is a floating pill showing label.
func kitPill[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Row().Style(kitPillStyle(light)).Children(func() {
		ui.Text(v).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(palette(light).Muted), s.NoWrap(true), s.MaxLines(1))
	})
}

// kitPillWith is a floating pill whose content children builds (an icon and
// a label, a dot and a count).
func kitPillWith(light bool, children func()) ui.Element {
	return ui.Row().Style(kitPillStyle(light)).Children(children)
}

// kitDot is the 5px status dot (.sdot) of a tone.
func kitDot(light bool, tone kitTone) ui.Element {
	return ui.Box().Style(
		s.Width(5), s.Height(5), s.Radius(kitRadiusPill), s.NoShrink(true),
		s.Background(kitToneColor(light, tone)),
	)
}

// kitBeacon is the 6px activity beacon of the design: live pulses a ring out
// (1.8s), warn breathes in opacity and scale (2.2s), and ok/error/neutral
// hold still. Motion is transform and opacity only and rests when the
// desktop asks for reduced motion (ui.Loop handles that).
func kitBeacon(light bool, tone kitTone) ui.Element {
	col := kitToneColor(light, tone)
	switch tone {
	case kitToneLive:
		pulse := ui.Loop(1800*time.Millisecond, ui.EaseOut)
		return ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true)).Children(func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(6), s.Height(6), s.Radius(kitRadiusPill),
				s.Background(col),
				s.Opacity(func() float64 {
					t := float64(pulse.Get())
					return 0.65 * (1 - t)
				}),
				s.Scale(func() float64 {
					t := float64(pulse.Get())
					return 1 + 1.5*t
				}),
			)
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(kitRadiusPill), s.Background(col))
		})
	case kitToneWarn:
		breath := ui.Loop(2200*time.Millisecond, ui.EaseInOut)
		// 0%/100%: opacity .95, scale 1; 50%: opacity .45, scale .82.
		k := func() float64 { return 1 - math.Abs(2*float64(breath.Get())-1) }
		return ui.Box().Style(
			s.Width(6), s.Height(6), s.Radius(kitRadiusPill), s.NoShrink(true), s.Background(col),
			s.Opacity(func() float64 { return 0.95 - 0.5*k() }),
			s.Scale(func() float64 { return 1 - 0.18*k() }),
		)
	default:
		return ui.Box().Style(s.Width(6), s.Height(6), s.Radius(kitRadiusPill), s.NoShrink(true), s.Background(col))
	}
}

// kitSpinRing is the semantic "working" spinner (.spin-ring): an 11px ring
// whose live-blue arc turns once every 900ms. It is drawn natively with a
// trimmed circle path and rotated through the pose.
func kitSpinRing() ui.Element {
	spin := ui.Loop(900*time.Millisecond, ui.Linear)
	return ui.Box().Style(
		s.Width(11), s.Height(11), s.NoShrink(true),
		s.Rotate(func() float64 { return float64(spin.Get()) * 360 }),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := r.W/2 - 0.75
		var track ui.Path
		track.Circle(cx, cy, rad)
		p.StrokePath(&track, 1.5, kitLiveColor.Alpha(0.28))
		var arc ui.Path
		arc.Circle(cx, cy, rad).Trim(0.625, 0.875)
		p.StrokePath(&arc, 1.5, kitLiveColor)
	})
}

// kitStatus is a status dot followed by 12px subtle text, as in the list
// rows and kanban: a dot, 6px gap, the label.
func kitStatus[V ui.StringValue](light bool, tone kitTone, label V) ui.Element {
	return ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		kitDot(light, tone)
		ui.Text(label).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(palette(light).Subtle), s.NoWrap(true), s.MaxLines(1))
	})
}

// kitMeter is the 4px progress bar used by budgets (.meter-track / .meter-fill).
// fraction is clamped to 0..1.
func kitMeter(light bool, fraction float32) ui.Element {
	p := palette(light)
	f := max(0, min(fraction, 1))
	return ui.Box().Style(
		s.Width(s.Fill), s.Height(4), s.Radius(kitRadiusPill),
		s.Background(p.Veil(0.08)), s.Overflow(s.Clip), s.NoShrink(true),
	).Children(func() {
		ui.Box().Style(s.Width(s.Percent(f*100)), s.Height(s.Fill), s.Radius(kitRadiusPill), s.Background(p.Ink))
	})
}
