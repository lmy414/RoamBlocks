package main

// Typography: the shared text styles of the Mio design. Every style is a
// style.Attr bundle (so it composes with ui.Text(...).Style(...) and with
// other attributes) and every role has an element constructor for the
// common case.
//
//	kitTitle(false, "模型供应商与用量")
//	ui.Text(draft).Style(kitMutedStyle(false), s.Grow(1))
//
// Sizes come from the design: 19px semibold titles, 14px headings, 13px
// labels and body, 12px secondary text, captions and monospace.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	kitTitleStyles        [2]s.Attr
	kitHeadingStyles      [2]s.Attr
	kitLabelStyles        [2]s.Attr
	kitBodyStyles         [2]s.Attr
	kitSubStyles          [2]s.Attr
	kitMutedStyles        [2]s.Attr
	kitGroupTitleStyles   [2]s.Attr
	kitMonoStyles         [2]s.Attr
	kitSectionTitleStyles [2]s.Attr
)

func init() {
	for i, light := range [2]bool{false, true} {
		p := palette(light)
		kitTitleStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeTitle), s.FontWeight(s.Semibold), s.LetterSpacing(-0.38),
			s.TextColor(p.Ink),
		)
		kitHeadingStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeHeading), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
		)
		kitLabelStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Medium), s.TextColor(p.Ink),
		)
		kitBodyStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeBody), s.FontWeight(s.Regular), s.LineHeight(1.5), s.TextColor(p.Ink),
		)
		kitSubStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Regular), s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		kitMutedStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Regular), s.LineHeight(1.55), s.TextColor(p.Muted),
		)
		kitGroupTitleStyles[i] = s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
		)
		kitMonoStyles[i] = s.Of(
			s.Font(kitFontMono), s.FontSize(kitSizeCaption), s.LineHeight(1.55), s.TextColor(p.Muted),
		)
		kitSectionTitleStyles[i] = s.Of(
			s.Width(s.Fill), s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
		)
	}
}

// kitStyleOf selects the dark (index 0) or light (index 1) cached bundle.
func kitStyleOf(cache *[2]s.Attr, light bool) s.Attr {
	if light {
		return cache[1]
	}
	return cache[0]
}

// kitTitleStyle is the page title: 19px semibold, -0.02em tracking (--st-title).
func kitTitleStyle(light bool) s.Attr { return kitStyleOf(&kitTitleStyles, light) }

// kitHeadingStyle is a section or well heading: 14px semibold.
func kitHeadingStyle(light bool) s.Attr { return kitStyleOf(&kitHeadingStyles, light) }

// kitLabelStyle is a row title: 13px medium ink (--st-row-title).
func kitLabelStyle(light bool) s.Attr { return kitStyleOf(&kitLabelStyles, light) }

// kitBodyStyle is running text: 13px regular ink, 1.5 line height.
func kitBodyStyle(light bool) s.Attr { return kitStyleOf(&kitBodyStyles, light) }

// kitSubStyle is secondary text under a title: 12px subtle, 1.5 line height (--st-sub).
func kitSubStyle(light bool) s.Attr { return kitStyleOf(&kitSubStyles, light) }

// kitMutedStyle is supporting copy: 12px muted (--ink-2), 1.55 line height.
func kitMutedStyle(light bool) s.Attr { return kitStyleOf(&kitMutedStyles, light) }

// kitGroupTitleStyle is a sidebar or list group title: 12px medium subtle.
func kitGroupTitleStyle(light bool) s.Attr { return kitStyleOf(&kitGroupTitleStyles, light) }

// kitMonoStyle is monospace inline text: 12px mono, 1.55 line height.
func kitMonoStyle(light bool) s.Attr { return kitStyleOf(&kitMonoStyles, light) }

// kitTitle is ui.Text in kitTitleStyle.
func kitTitle[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitTitleStyle(light))
}

// kitHeading is ui.Text in kitHeadingStyle.
func kitHeading[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitHeadingStyle(light))
}

// kitLabel is ui.Text in kitLabelStyle.
func kitLabel[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitLabelStyle(light))
}

// kitBody is ui.Text in kitBodyStyle.
func kitBody[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitBodyStyle(light))
}

// kitSub is ui.Text in kitSubStyle.
func kitSub[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitSubStyle(light))
}

// kitMuted is ui.Text in kitMutedStyle.
func kitMuted[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitMutedStyle(light))
}

// kitGroupTitle is ui.Text in kitGroupTitleStyle.
func kitGroupTitle[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitGroupTitleStyle(light))
}

// kitMono is ui.Text in kitMonoStyle.
func kitMono[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitMonoStyle(light))
}

// kitSectionTitle is the divider-topped section label of settings pages
// (--st-sec-title): 12px medium subtle with 8px under the text and a hairline
// rule below.
func kitSectionTitle[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitStyleOf(&kitSectionTitleStyles, light))
}
