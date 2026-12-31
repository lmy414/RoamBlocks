package main

// Inputs and toggles: the shared form controls of the Mio design.
//
//	kitInput(light, &name, "RoamBlocks 工程 Bot")
//	kitSearchInput(light, &query, "搜索会话或任务…")
//	kitTextArea(light, &draft, "发消息，@ 或 /", 72)
//	kitSwitch(light, &autoDowngrade)
//	kitSegmented(light, []string{"只读", "允许改源码"}, &mode)
//
// The text fields are MyGo's native editors (IME composition, selection,
// undo and context menus come with them); the kit only sets the Mio look.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// kitSwitchMotion is the 180ms cubic-bezier(0.2, 0, 0, 1) of .switch and its
// knob in the design.
var kitSwitchMotion = ui.Animate(&ui.Transition{
	Colors: true, Pose: true,
	Animation: ui.Animation{Duration: kitDurSwitch, Ease: ui.CubicBezier(0.2, 0, 0, 1)},
})

// kitInput is the standard 32px text field (.st-input): elevated fill, 7px
// corners, a strong hairline border, 12px ink text and a subtle placeholder.
// The border strengthens while hovered and lights with a soft ink ring while
// focused.
func kitInput(light bool, value *ui.Signal[string], placeholder string) *ui.TextInputElement {
	p := palette(light)
	in := ui.TextInput(value).Placeholder(placeholder)
	in.Style(
		s.Height(kitInputHeight), s.Padding(0, 10), s.Radius(kitRadiusField),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
		s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
		s.Hover(s.BorderColor(p.Ink.Alpha(0.28))),
		s.Focused(s.BorderColor(p.Ink.Alpha(0.55))),
	)
	return in
}

// kitSearchInput is the borderless search field (.hist-search): a 32px veil
// filled field with 7px corners, 12px ink text and a subtle placeholder, for
// search rows and filter boxes.
func kitSearchInput(light bool, value *ui.Signal[string], placeholder string) *ui.TextInputElement {
	p := palette(light)
	in := ui.TextInput(value).Placeholder(placeholder)
	in.Style(
		s.Height(kitInputHeight), s.Padding(0, 10), s.Radius(kitRadiusField),
		s.Background(p.Veil(0.04)), s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
		s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
		s.Hover(s.Background(p.Veil(0.06)), s.BorderColor(s.Transparent)),
		s.Focused(s.Background(p.Veil(0.06)), s.BorderColor(p.Ink.Alpha(0.35))),
	)
	return in
}

// kitTextArea is the multiline field: elevated fill, 1px strong border, 8px
// corners, 13px ink text and a subtle placeholder. minHeight is the least
// height (80 when zero or less); the field grows with its text up to its
// Height or MaxHeight if the page gives one.
func kitTextArea(light bool, value *ui.Signal[string], placeholder string, minHeight float32) *ui.TextAreaElement {
	p := palette(light)
	if minHeight <= 0 {
		minHeight = 80
	}
	ta := ui.TextArea(value).Placeholder(placeholder)
	ta.Style(
		s.MinHeight(minHeight), s.Padding(8, 10), s.Radius(8),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Ink),
		s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
		s.Hover(s.BorderColor(p.Ink.Alpha(0.28))),
		s.Focused(s.BorderColor(p.Ink.Alpha(0.55))),
	)
	return ta
}

// kitSwitch is the 34×20 toggle of the design (.switch): an ink track with
// the ground-colored knob at the end when on, a veil track with the knob at
// the start when off (the light theme keeps a card-white knob). It is a
// native switch for assistive technology and toggles on itself when clicked.
func kitSwitch(light bool, on *ui.Signal[bool]) ui.Element {
	p := palette(light)
	knob := p.Ground
	if p.IsLight() {
		knob = p.Card
	}
	return ui.SwitchBase(on).Style(
		s.Width(34), s.Height(20), s.Padding(2), s.Radius(kitRadiusPill), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
		s.Background(p.Veil(0.14)), s.Cursor(s.CursorPointer),
		s.Checked(s.Background(p.Ink)),
		kitSwitchMotion,
	).Children(func() {
		ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(kitRadiusPill), s.NoShrink(true),
			s.Background(knob),
			s.X(func() float64 {
				if on.Get() {
					return 14
				}
				return 0
			}),
			kitSwitchMotion,
		)
	})
}

// kitSegmented is the segmented control (.seg): a 7px rounded veil track with
// 5px rounded buttons; the chosen option wears the elevated fill and ink
// text, the others subtle text. options are the labels in order; selected
// holds the chosen index and is updated on click.
func kitSegmented(light bool, options []string, selected *ui.Signal[int]) ui.Element {
	p := palette(light)
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(kitRadiusField),
		s.Background(p.Veil(0.04)), s.NoShrink(true),
	).Children(func() {
		for i, label := range options {
			idx := i
			el := ui.Button("").Style(
				s.Height(24), s.Padding(0, 10), s.Radius(5), s.NoShrink(true),
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Background(s.Transparent), s.TextColor(p.Subtle),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(s.Transparent), s.TextColor(p.Muted)),
				s.Pressed(s.Background(p.Veil(0.06))),
				s.Checked(s.Background(p.Elevated), s.TextColor(p.Ink)),
			).Checked(func() bool { return selected.Get() == idx }).Label(label).OnClick(func() {
				selected.Set(idx)
			})
			el.Children(func() { ui.Text(label) })
		}
	})
}
