package app

// The composer floats: a card resting on the chat, its edge catching the
// light along its top and a stack of hard-edged steps under it, as a sheet
// cut from paper lies on the one below (the papercut look Alma's shadows
// keep: crisp bands of a low alpha, not one wide haze). In light mode MyGo
// drops every blurred shadow (ui.FlatShadows: hairlines and fills part the
// surfaces), so the steps are all there is and they carry the lift alone;
// in the dark they are joined by a short pool of shade the window's light
// cannot make. It states a fact, not a mood: no pulse, no breathing — the
// stack only grows a step when the field holds the keyboard and again
// while a reply comes.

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

// glLiftK is the stack's strength at each height.
func (l glLift) k() float32 {
	switch l {
	case glLiftFocus:
		return 1.25
	case glLiftBusy:
		return 1.5
	}
	return 1
}

// glComposerLift lifts the composer form off the page to level l. A retro
// look keeps its flat field (w3Composer): it is square, in a sheet of its
// own, and casts nothing.
func glComposerLift(form ui.Element, p *theme.Palette, l glLift) {
	if w3On() {
		return
	}
	k := l.k()
	if p.Dark {
		// The window is dark: a shadow reads as a hole, so the card is
		// parted from the chat by one hard step under it, a second and a
		// short pool of deeper shade below, and its top edge by a hairline
		// of light.
		form.Shadow(0, 1, 0, 0, ui.RGBA(0, 0, 0, min(.62*k, .85))).
			Shadow(0, 3, 0, -1, ui.RGBA(0, 0, 0, min(.28*k, .5))).
			Shadow(0, 7, 0, -2, ui.RGBA(0, 0, 0, min(.2*k, .4))).
			Shadow(0, 12, 14, -6, ui.RGBA(0, 0, 0, min(.36*k, .55)))
	} else {
		// The window is light: five steps cut from paper, each one lower,
		// narrower and fainter than the one above it, so the card stands on
		// a stair rather than in a haze.
		ink := ui.RGBA(15, 23, 42, 1)
		form.Shadow(0, 1, 0, 0, ink.Alpha(min(.06*k, .09))).
			Shadow(0, 3, 0, -1, ink.Alpha(min(.045*k, .07))).
			Shadow(0, 5.5, 0, -2, ink.Alpha(min(.036*k, .055))).
			Shadow(0, 8.5, 0, -3, ink.Alpha(min(.028*k, .045))).
			Shadow(0, 12, 0, -4.5, ink.Alpha(min(.022*k, .036)))
	}
	// The sheet's own edges: a hairline of light along the top, where the
	// light falls, and the faintest shade along the bottom, so the card's
	// edge reads as a thickness rather than a line.
	hi, lo := ui.RGBA(255, 255, 255, .85), ui.RGBA(15, 23, 42, .045)
	if p.Dark {
		hi, lo = ui.RGBA(255, 255, 255, .055), ui.RGBA(0, 0, 0, .35)
	}
	form.InsetShadow(0, 1, 0, 0, hi).InsetShadow(0, -1, 0, 0, lo)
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
