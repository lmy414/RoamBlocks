package main

// Typography: the shared text styles of the Mio design. Every style is a
// style.Attr bundle (so it composes with ui.Text(...).Style(...) and with
// other attributes) and every role has an element constructor for the
// common case. Styles resolve the active appearance and font scale at build
// time, so switching theme or size takes effect without restarting.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// kitTitleStyle is the page title: 19px semibold, -0.02em tracking (--st-title).
func kitTitleStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeTitle)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.38),
		s.TextColor(p.Ink),
	)
}

// kitHeadingStyle is a section or well heading: 14px semibold.
func kitHeadingStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
	)
}

// kitLabelStyle is a row title: 13px medium ink (--st-row-title).
func kitLabelStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
	)
}

// kitBodyStyle is running text: 13px regular ink, 1.5 line height.
func kitBodyStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Regular), s.LineHeight(1.5), s.TextColor(p.Ink),
	)
}

// kitSubStyle is secondary text under a title: 12px subtle, 1.5 line height (--st-sub).
func kitSubStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Regular), s.LineHeight(1.5), s.TextColor(p.Subtle),
	)
}

// kitMutedStyle is supporting copy: 12px muted (--ink-2), 1.55 line height.
func kitMutedStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Regular), s.LineHeight(1.55), s.TextColor(p.Muted),
	)
}

// kitGroupTitleStyle is a sidebar or list group title: 12px medium subtle.
func kitGroupTitleStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
	)
}

// kitMonoStyle is monospace inline text: 12px mono, 1.55 line height.
func kitMonoStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(p.Muted),
	)
}

// kitSectionTitle is the divider-topped section label of settings pages:
// 12px medium subtle with 8px under the text and a hairline rule below.
func kitSectionTitleStyle(light bool) s.Attr {
	p := palette(light)
	return s.Of(
		s.Width(s.Fill), s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
	)
}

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

// kitSectionTitle is the divider-topped section label of settings pages.
func kitSectionTitle[V ui.StringValue](light bool, v V) ui.Element {
	return ui.Text(v).Style(kitSectionTitleStyle(light))
}
