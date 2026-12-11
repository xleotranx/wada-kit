package native

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// ButtonVariant selects a button's visual weight.
type ButtonVariant int

const (
	// ButtonPrimary is the accent-filled main action.
	ButtonPrimary ButtonVariant = iota
	// ButtonSecondary is a bordered action with a subtle text-tinted fill.
	ButtonSecondary
	// ButtonGhost is the borderless quiet action.
	ButtonGhost
)

// Button creates a labeled button in the chosen variant.
func Button(c *ui.Context, label string, variant ButtonVariant) ui.Element {
	b := ui.ButtonBase(c)
	t := c.Theme()
	b.Padding(t.Space(1.5), t.Space(3.5))
	bg, hover, pressed, fg, border := t.Surface, t.SurfaceHover, t.SurfacePressed, t.Text, t.Border
	switch variant {
	case ButtonPrimary:
		bg, hover, pressed, fg, border = t.Accent, t.AccentHover, t.AccentPressed, t.AccentText, ui.Color{}
	case ButtonSecondary:
		bg, fg = t.Background.Mix(t.Text, .08), t.Text
		hover, pressed = t.Background.Mix(t.Text, .12), t.Background.Mix(t.Text, .18)
	case ButtonGhost:
		bg, hover, pressed, border = ui.Color{}, t.SurfaceHover, t.SurfacePressed, ui.Color{}
	}
	if !b.IsDisabled() {
		switch {
		case b.Pressed():
			bg = pressed
		case b.Hovered():
			bg = hover
		}
	}
	if variant == ButtonPrimary {
		border = bg
	}
	b.Radius(t.Radius).Background(bg).TextColor(fg).Border(1, border)
	if label != "" {
		b.Label(label)
		b.Children(func() { ui.Text(c, label).SingleLine() })
	}
	if b.IsDisabled() {
		b.Opacity(0.45)
	}
	return b
}

// Checkbox creates a check box toggling *checked, with a label.
func Checkbox(c *ui.Context, checked *bool, label string) ui.Element {
	return ui.Checkbox(c, checked, label)
}

// SwitchOptions controls the visible label independently of the accessible name.
type SwitchOptions struct {
	// HideLabel hides the adjacent text while retaining the switch's accessible name.
	HideLabel bool
}

// Switch creates a switch toggling *on, with an accessible label.
func Switch(c *ui.Context, on *bool, label string, options ...SwitchOptions) ui.Element {
	var o SwitchOptions
	if len(options) > 0 {
		o = options[0]
	}
	if o.HideLabel || label == "" {
		sw := ui.Switch(c, on)
		if label != "" {
			sw.Label(label)
		}
		return sw
	}
	t := c.Theme()
	row := ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center)
	row.Children(func() {
		sw := ui.Switch(c, on).Label(label)
		_ = sw
		ui.Text(c, label)
	})
	return row
}

// TextBoxOptions configures TextBox editing behavior and appearance.
type TextBoxOptions struct {
	// Multiline accepts line breaks; the default is a single-line input.
	Multiline bool
	// ReadOnly allows focus, selection and copying, but not editing.
	ReadOnly bool
	// LeadingIcon is an optional decorative SVG shown on the left.
	LeadingIcon *ui.SVG
}

// TextBox creates a text input editing *value.
func TextBox(c *ui.Context, value *string, options TextBoxOptions) ui.Element {
	var e ui.Element
	if options.Multiline {
		e = ui.TextAreaBase(c, value)
	} else {
		e = ui.TextInputBase(c, value)
	}
	t := c.Theme()
	if options.Multiline {
		e.MinHeight(t.Space(20))
	}
	e.ReadOnly(options.ReadOnly)
	background, border := t.Surface, t.Border
	if options.ReadOnly {
		background = background.Mix(t.Text, 0.04)
	}
	background = background.Alpha(0.5)
	if !e.IsDisabled() {
		switch {
		case e.Focused() && !options.ReadOnly:
			border = t.Accent
		case e.Focused() || e.Hovered():
			border = t.Border.Mix(t.Text, 0.25)
		}
	}
	e.Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius).Background(background).Border(1, border)
	if options.LeadingIcon != nil {
		e.Padding(t.Space(1.5), t.Space(2.5), t.Space(1.5), t.Space(8))
		e.DrawOver(func(p *ui.Painter, r ui.Rect) {
			size := t.Space(4)
			y := r.Y + (r.H-size)/2
			if options.Multiline {
				y = r.Y + 1 + t.Space(1.5)
			}
			p.Icon(options.LeadingIcon, ui.Rect{X: r.X + t.Space(2.5), Y: y, W: size, H: size}, t.TextMuted)
		})
	}
	if e.IsDisabled() {
		e.Opacity(0.45)
	}
	return e
}

// Popover builds a non-modal panel anchored below anchor while *open is true.
func Popover(c *ui.Context, anchor ui.Element, open *bool, build func(panel ui.Element)) ui.Element {
	t := c.Theme()
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.Column().Padding(t.Space(4)).Gap(t.Space(3)).
			Margin(t.Space(1), 0, 0, 0).Radius(t.Radius*1.5).
			Material(glass.Glass{Tint: t.Background.Alpha(.92)}).TextColor(t.Text).Border(1, t.Border).
			Shadow(0, t.Space(1), t.Space(4), 0, shade(.14))
		if build != nil {
			build(panel)
		}
	})
}
