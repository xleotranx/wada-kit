package native

import (
	"sync"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Toast types for ui.Toast.Type select a colored leading status icon.
const (
	ToastInfo    = "info"
	ToastSuccess = "success"
	ToastWarning = "warning"
	ToastError   = "error"
)

// ToastPlacement selects the window edge and side where toasts stack.
type ToastPlacement int

const (
	ToastTop ToastPlacement = iota
	ToastTopStart
	ToastTopEnd
	ToastBottom
	ToastBottomStart
	ToastBottomEnd
)

func (p ToastPlacement) top() bool { return p >= ToastTop && p <= ToastTopEnd }

func (p ToastPlacement) align() ui.Align {
	switch p {
	case ToastBottomStart, ToastTopStart:
		return ui.Start
	case ToastBottomEnd, ToastTopEnd:
		return ui.End
	case ToastTop, ToastBottom:
		return ui.Center
	}
	return ui.Center
}

// ToastOptions customizes where Toasts places the window's toasts.
type ToastOptions struct {
	Placement ToastPlacement
	Inset     float32
}

// Toasts builds the window's toast stack and returns the viewport.
func Toasts(c *ui.Context, options ...ToastOptions) ui.Element {
	var o ToastOptions
	if len(options) > 0 {
		o = options[0]
	}
	t := c.Theme()
	width, _ := c.Size()
	margin, inset := t.Space(4), max(0, o.Inset)
	top := o.Placement.top()
	dir, origin := float32(-1), float32(0)
	if top {
		dir, origin = 1, 1
	}
	gap, peek := t.Space(2), t.Space(3.5)
	padY, border := t.Space(3), float32(1)
	spring := ui.Snappy
	motion := ui.ElementTransition{Animation: &spring, Size: true,
		Enter: &ui.Motion{Y: -dir * t.Space(16)}, Exit: &ui.Motion{Scale: .96}}
	return ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.AlignItems(o.Placement.align())
		if top {
			viewport.Justify(ui.Start).Padding(margin+inset, margin, margin, margin)
		} else {
			viewport.Padding(margin, margin, margin+inset, margin)
		}
		stack := ui.Box(c.Key("native.toasts")).Width(min(max(0, width-2*margin), t.Space(90)))
		expanded := stack.Hovered() || stack.FocusWithin()
		n := len(toasts)
		roots := make([]ui.Element, n)
		heights := make([]float32, n)
		stack.Children(func() {
			for i, toast := range toasts {
				parts := ui.ToastBase(c, toast)
				roots[i] = parts.Root.Absolute().Left(0).Right(0).Clip().
					Padding(padY, t.Space(2), padY, t.Space(4)).Radius(t.Radius*1.5).
					Material(glass.Glass{Tint: t.Background.Alpha(.92)}).TextColor(t.Text).Border(border, t.Border).
					Shadow(0, t.Space(1), t.Space(4), 0, shade(.14)).
					Transition(motion).TransformOrigin(.5, origin)
				if top {
					roots[i].Top(0)
				} else {
					roots[i].Bottom(0)
				}
				fade := float32(0)
				if i < n-1 && !expanded {
					fade = 1
				}
				roots[i].Children(func() {
					content := toastContent(c, parts, toast, fade, spring)
					if h := content.LayoutBounds().H; h > 0 {
						heights[i] = h + 2*padY + 2*border
					}
				})
			}
		})
		var front float32
		for i := n - 1; i >= 0 && front == 0; i-- {
			front = heights[i]
		}
		stackHeight := front + peek*float32(max(0, n-1))
		var offset float32
		for i := n - 1; i >= 0; i-- {
			depth := float32(n - 1 - i)
			pose := ui.Pose{Y: dir * offset}
			offset += heights[i] + gap
			if depth > 0 && !expanded {
				pose = ui.Pose{Y: dir * peek * depth, Scale: 1 - .05*depth}
				if front > 0 {
					roots[i].Height(front)
				}
			}
			roots[i].AnimatePose(pose, spring)
		}
		if expanded {
			stackHeight = max(0, offset-gap)
		}
		stack.Height(stackHeight)
	})
}

func toastContent(c *ui.Context, parts ui.ToastParts, toast ui.Toast, fade float32, a ui.Animation) ui.Element {
	t := c.Theme()
	align := ui.Center
	if toast.Description != "" {
		align = ui.Start
	}
	return ui.Row(c).Shrink(0).AlignItems(align).Gap(t.Space(3)).AnimatePose(ui.Pose{Fade: fade}, a).Children(func() {
		toastLeading(c, toast)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(t.Space(.5)).Children(func() {
			ui.Text(c, toast.Title).FontWeight(500)
			if toast.Description != "" {
				ui.Text(c, toast.Description).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			}
		})
		if toast.Action != "" {
			b := parts.ActionButton().Shrink(0).Padding(t.Space(1.5), t.Space(3.5)).Radius(t.Radius).
				Background(t.Background.Mix(t.Text, .08)).TextColor(t.Text).Border(1, t.Border).Label(toast.Action)
			if b.Hovered() {
				b.Background(t.Background.Mix(t.Text, .12))
			}
			b.Children(func() { ui.Text(c, toast.Action).SingleLine() })
		}
		size := t.Space(6)
		closeBtn := parts.CloseButton().Label("Close").Size(size, size).Padding(0).Radius(t.Radius).Shrink(0).
			Center().Background(ui.Color{}).TextColor(t.TextMuted)
		if closeBtn.Hovered() {
			closeBtn.Background(t.SurfaceHover)
		}
		closeBtn.Children(func() {
			ui.Icon(c, toastCloseIcon()).FontSize(t.Rem(.875)).TextColor(t.TextMuted)
		})
	})
}

func toastLeading(c *ui.Context, toast ui.Toast) {
	t := c.Theme()
	var icon *ui.SVG
	var color ui.Color
	switch toast.Type {
	case ToastInfo:
		icon, color = toastInfoIcon(), t.Accent
	case ToastSuccess:
		icon, color = toastSuccessIcon(), t.Success
	case ToastWarning:
		icon, color = toastWarningIcon(), t.Warning
	case ToastError:
		icon, color = toastErrorIcon(), t.Danger
	default:
		return
	}
	ui.Icon(c, icon).FontSize(t.Rem(1.125)).Shrink(0).TextColor(color).Role(ui.RoleNone)
}

type lazySVG struct {
	once sync.Once
	svg  *ui.SVG
}

func (l *lazySVG) get(src string) *ui.SVG {
	l.once.Do(func() { l.svg, _ = ui.ParseSVG([]byte(src)) })
	return l.svg
}

var (
	svgClose   lazySVG
	svgInfo    lazySVG
	svgSuccess lazySVG
	svgWarning lazySVG
	svgError   lazySVG
)

func toastCloseIcon() *ui.SVG {
	return svgClose.get("<svg\n  xmlns=\"http://www.w3.org/2000/svg\"\n  width=\"24\"\n  height=\"24\"\n  viewBox=\"0 0 24 24\"\n  fill=\"none\"\n  stroke=\"currentColor\"\n  stroke-width=\"2\"\n  stroke-linecap=\"round\"\n  stroke-linejoin=\"round\"\n>\n  <path d=\"M18 6 6 18\" />\n  <path d=\"m6 6 12 12\" />\n</svg>\n")
}

func toastInfoIcon() *ui.SVG {
	return svgInfo.get("<svg\n  xmlns=\"http://www.w3.org/2000/svg\"\n  width=\"24\"\n  height=\"24\"\n  viewBox=\"0 0 24 24\"\n  fill=\"none\"\n  stroke=\"currentColor\"\n  stroke-width=\"2\"\n  stroke-linecap=\"round\"\n  stroke-linejoin=\"round\"\n>\n  <circle cx=\"12\" cy=\"12\" r=\"10\" />\n  <path d=\"M12 16v-4\" />\n  <path d=\"M12 8h.01\" />\n</svg>\n")
}

func toastSuccessIcon() *ui.SVG {
	return svgSuccess.get("<svg\n  xmlns=\"http://www.w3.org/2000/svg\"\n  width=\"24\"\n  height=\"24\"\n  viewBox=\"0 0 24 24\"\n  fill=\"none\"\n  stroke=\"currentColor\"\n  stroke-width=\"2\"\n  stroke-linecap=\"round\"\n  stroke-linejoin=\"round\"\n>\n  <circle cx=\"12\" cy=\"12\" r=\"10\" />\n  <path d=\"m16 9-5.5 5.5L8 12\" />\n</svg>\n")
}

func toastWarningIcon() *ui.SVG {
	return svgWarning.get("<svg\n  xmlns=\"http://www.w3.org/2000/svg\"\n  width=\"24\"\n  height=\"24\"\n  viewBox=\"0 0 24 24\"\n  fill=\"none\"\n  stroke=\"currentColor\"\n  stroke-width=\"2\"\n  stroke-linecap=\"round\"\n  stroke-linejoin=\"round\"\n>\n  <path d=\"m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3\" />\n  <path d=\"M12 9v4\" />\n  <path d=\"M12 17h.01\" />\n</svg>\n")
}

func toastErrorIcon() *ui.SVG {
	return svgError.get("<svg\n  xmlns=\"http://www.w3.org/2000/svg\"\n  width=\"24\"\n  height=\"24\"\n  viewBox=\"0 0 24 24\"\n  fill=\"none\"\n  stroke=\"currentColor\"\n  stroke-width=\"2\"\n  stroke-linecap=\"round\"\n  stroke-linejoin=\"round\"\n>\n  <circle cx=\"12\" cy=\"12\" r=\"10\" />\n  <path d=\"m15 9-6 6\" />\n  <path d=\"m9 9 6 6\" />\n</svg>\n")
}
