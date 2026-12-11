package native

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// DialogOptions controls modal dismissal and accessible labeling.
type DialogOptions struct {
	DisableBackdropClose bool
	DisableEscapeClose   bool
	Label                string
}

type dialogDepthKey struct{}

func dialogDepth(c *ui.Context) *int {
	return ui.Local(c.Root(), dialogDepthKey{}, func() int { return 0 })
}

var (
	dialogFade = ui.ElementTransition{Duration: 180 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}}
	dialogPop = ui.ElementTransition{Duration: 180 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{Opacity: 0, Scale: .96, Y: 8}, Exit: &ui.Motion{Opacity: 0, Scale: .98}}
)

// DialogPanel builds arbitrary content in a centered modal panel while *open is true.
func DialogPanel(c *ui.Context, open *bool, options DialogOptions, build func(panel ui.Element)) ui.Element {
	var panel ui.Element
	if !*open {
		ui.Overlay(c, func() {})
		return panel
	}
	t := c.Theme()
	w, h := c.Size()
	const inset = float32(20)
	depth := dialogDepth(c)
	fade, pop := dialogFade, dialogPop
	if *depth > 0 {
		fade.Exit, pop.Exit = nil, nil
	}
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(shade(.18)).Transition(fade)
		back := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			AlignItems(ui.Center).Padding(inset).Modal().Transition(pop)
		clicked := back.Clicked()
		escape := back.OverlayShortcut(0, ui.KeyEscape)
		if clicked && !options.DisableBackdropClose || escape && !options.DisableEscapeClose {
			*open = false
		}
		back.Children(func() {
			ui.Box(c).Grow(1).MinHeight(0)
			panel = ui.Column(c).Role(ui.RoleDialog).Label(options.Label).
				Width(t.Space(110)).MaxWidth(max(0, w-2*inset)).MaxHeight(max(0, h-2*inset)).Shrink(0).
				Padding(t.Space(5)).Gap(t.Space(3)).Radius(t.Radius*2).
				Material(glass.Glass{Tint: t.Background.Alpha(.96)}).TextColor(t.Text).
				Border(1, t.Background.Mix(t.Text, .25)).
				Shadow(0, t.Space(2), t.Space(6), 0, shade(.12))
			// Register a hit target so blank panel space never dismisses the backdrop.
			panel.Clicked()
			panel.Children(func() {
				if build != nil {
					*depth++
					defer func() { *depth-- }()
					build(panel)
				}
			})
			ui.Box(c).Grow(2).MinHeight(0)
		})
	})
	return panel
}

// Dialog shows a centered modal dialog of width DIPs while *open is true.
func Dialog(c *ui.Context, open *bool, width float32, label string, fn func()) {
	DialogPanel(c, open, DialogOptions{Label: label}, func(panel ui.Element) {
		panel.Width(width).MaxWidth(width)
		ui.Column(c).Gap(12).Children(fn)
	})
}
