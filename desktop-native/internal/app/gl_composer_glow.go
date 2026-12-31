package app

// While the model answers, an ECG trace runs round the composer's edge (as
// FlowDown's input does): the place the next message goes says, without a
// word, that the reply is still coming — and that it is alive. The wave
// walks the outline a beat a second, a bright head sweeping after it
// (gl_ecg.go holds the shape, the walk and how strongly each piece of it
// shows); the field's own hairline border stays the trace's baseline.
// Constant motion, so linear; under reduced motion the edge holds a still
// accent tint instead.

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

const glComposerTurn = 3 * time.Second

// glComposerEdge dresses form, whose corners are radius, while streaming.
func glComposerEdge(c *ui.Context, form ui.Element, p *theme.Palette, radius float32, streaming bool) {
	// A retro look (POI, Win98, XP) has no card round the field
	// (w3Composer): the arc drew a rounded frame of its own round the
	// square field, lit a stretch of its top or bottom, and missed the
	// left (Discord: pseudoyu). The Stop button says a reply is coming.
	if !streaming || w3On() {
		return
	}
	if c.Preferences().ReduceMotion {
		form.Border(1, p.Primary.Alpha(.5))
		return
	}
	// The hairline border stays: it is the baseline the waves rise from.
	form.DrawOver(glEdgePainter(c, p, radius))
}

// glEdgeOverlay is the same trace for a field whose edge is a shadow ring
// (the herdr composer): an overlay of the field's shape, out of the
// layout, so the trace costs the content no room. Build it as the field's
// first child.
func glEdgeOverlay(c *ui.Context, p *theme.Palette, radius float32, on bool) {
	if !on {
		return
	}
	o := ui.Box(c.Key("gl-edge")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough()
	if c.Preferences().ReduceMotion {
		o.Border(1, p.Primary.Alpha(.5))
		return
	}
	o.DrawOver(glEdgePainter(c, p, radius))
}

// The trace's frames a second: an even share of the display's refreshes
// (60 of 60 or 120 Hz, 72 of 144 Hz), 20 behind another app.
const (
	glEdgeFPS           = 60
	glEdgeFPSBackground = 20
)

// glEdgePainter draws the trace at the place the frame being painted puts
// it and asks for the next. It moves at paint time, so its frames paint
// this callback alone, on the display's refreshes: as a Loop on the border
// it rebuilt the whole window on a 30 fps timer of its own, out of step
// with the refreshes (a 144 Hz display showed a step for 4 and 5 of them
// in turn, and a late build dropped one), and stepped 12 degrees a frame,
// tens of points where the trace runs along a wide composer's long edge
// (Omarchy: "the composer's flowing light stutters").
func glEdgePainter(c *ui.Context, p *theme.Palette, radius float32) func(*ui.Painter, ui.Rect) {
	fps := float32(glEdgeFPS)
	if !c.WindowFocused() {
		fps = glEdgeFPSBackground
	}
	return func(pt *ui.Painter, r ui.Rect) {
		glECGPaint(pt, r, p, radius)
		pt.AnimationFrameRate(fps)
	}
}

// glECGPaint draws the trace round the field r: every beat the walk holds,
// each piece of it as a short stroke in the accent, as strong as the head
// behind it leaves it (glECGAlpha). A piece is one rounded rectangle
// turned along its own direction, so a frame costs one fill a piece — some
// 140 across a wide composer — and no mask is rasterized for it.
func glECGPaint(pt *ui.Painter, r ui.Rect, p *theme.Palette, radius float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	k := glWalkOf(r.W, r.H, radius)
	beat, n := glECGBeat(k.l)
	if n == 0 {
		return
	}
	now := pt.Now()
	travel, head := glECGTravel(now, beat), glECGHead(now, k.l)
	col := p.Primary
	for i := 0; i < n; i++ {
		start := float32(math.Mod(float64(float32(i)*beat+travel), float64(k.l)))
		for _, s := range k.shape(start, beat) {
			a := glECGAlpha(s.At, head, k.l, s.Amp)
			glECGStroke(pt, r.X+s.A[0], r.Y+s.A[1], r.X+s.B[0], r.Y+s.B[1], col.Alpha(a))
		}
	}
}

// glECGStroke draws one piece of the trace from (x0, y0) to (x1, y1),
// glECGWidth wide, with round ends that overlap the pieces beside it:
// a short bar turned to its direction.
func glECGStroke(pt *ui.Painter, x0, y0, x1, y1 float32, c ui.Color) {
	dx, dy := x1-x0, y1-y0
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l <= 0 || c.A == 0 {
		return
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	deg := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	w := float32(glECGWidth)
	pt.Transform(ui.Rotation(deg), cx, cy, func() {
		pt.Fill(ui.Rect{X: cx - l/2 - w/2, Y: cy - w/2, W: l + w, H: w}, c, w/2)
	})
}
