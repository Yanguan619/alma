package app

// The composer floats: a card resting over the chat, its edges catching the
// light along the top and its shadow laid under it in two layers — a short,
// tight one where the card meets the page, and a wide, faint one that has
// spread out from it — as the surface of a desk lifts a sheet of paper. The
// light look parts its surfaces with hairlines alone and drops every
// blurred shadow (ui.FlatShadows), but the composer is a white sheet on the
// white chat: without its shadow it has no height at all, so the shadow is
// painted by hand, with the blur it is drawn with (Painter.Shadow).
//
// It states a fact, not a mood: no pulse, no breathing — the shadow only
// grows when the field holds the keyboard and again while a reply comes.

import (
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/theme"
)

// glLift is how high the composer stands: at rest, with the keyboard in it,
// or writing a reply.
type glLift int

const (
	glLiftRest glLift = iota
	glLiftFocus
	glLiftBusy
)

// glLiftK is the shadow's strength at each height.
func (l glLift) k() float32 {
	switch l {
	case glLiftFocus:
		return 1.2
	case glLiftBusy:
		return 1.45
	}
	return 1
}

// glLiftShade is one layer of the card's shadow: how far it is pushed down
// and to the side (x, y), how far it is blurred, how much it is shrunk
// (spread, negative), and how dark it is at full strength.
type glLiftShade struct {
	x, y, blur, spread, a float32
}

// glLiftShades is the shadow at rest: the tight contact shadow that fills
// the seam between the card and the page, and the wide ambient one that has
// spread out from it. In the dark the page is dark already, so the same two
// layers carry more weight, as MyGo's own dark shadows do.
func glLiftShades(dark bool) []glLiftShade {
	if dark {
		return []glLiftShade{
			{0, 1, 2, -1, .55},
			{0, 5, 12, -3, .36},
			{0, 11, 26, -8, .36},
		}
	}
	return []glLiftShade{
		{0, 1, 2, -1, .085},
		{0, 3, 8, -2, .07},
		{0, 10, 24, -8, .085},
	}
}

// glComposerLift lifts the composer form, whose corners are radius, off the
// page to level l. A retro look keeps its flat field (w3Composer): it is
// square, in a sheet of its own, and casts nothing.
func glComposerLift(form ui.Element, p *theme.Palette, radius float32, l glLift) {
	if w3On() {
		return
	}
	k := l.k()
	// The sheet's own edges: a hairline of light along the top, where the
	// light falls, and the faintest shade along the bottom, so the card's
	// edge reads as a thickness rather than a line. Both are inset and
	// unblurred, so a flat theme keeps them.
	hi, lo := ui.RGBA(255, 255, 255, .85), ui.RGBA(15, 23, 42, .035)
	if p.Dark {
		hi, lo = ui.RGBA(255, 255, 255, .055), ui.RGBA(0, 0, 0, .35)
	}
	form.InsetShadow(0, 1, 0, 0, hi).InsetShadow(0, -1, 0, 0, lo)
	// The shadow under it, painted with the blur it is drawn with: it shows
	// outside the card alone, so it lifts the card off the page without
	// touching a pixel of it, and it costs the layout nothing.
	shades := glLiftShades(p.Dark)
	form.Draw(func(pt *ui.Painter, r ui.Rect) {
		for _, s := range shades {
			c := ui.RGBA(15, 23, 42, 1)
			if p.Dark {
				c = ui.RGBA(0, 0, 0, 1)
			}
			pt.Shadow(r, radius, s.x, s.y, s.blur, s.spread, c.Alpha(min(s.a*k, 1)))
		}
	})
}

// glComposerLiftOf reads how high the composer stands from the two facts
// that lift it: the field holds the keyboard, a reply is being written.
func glComposerLiftOf(focused, busy bool) glLift {
	switch {
	case busy:
		return glLiftBusy
	case focused:
		return glLiftFocus
	}
	return glLiftRest
}
