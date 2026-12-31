package app

// While the model answers, an ECG trace runs round the composer's edge (as
// FlowDown's input does): the place the next message goes says, without a
// word, that the reply is still coming — and that it is alive. The wave
// walks the outline a beat a second with a bright head sweeping after it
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

// The trace's own measurements, DIPs: its width, and the head's dot and the
// halo of light round it.
const (
	glECGWidth    = 1.8
	glECGHeadR    = 2.4
	glECGHeadHalo = 9.5
	// glECGBands is how many steps of alpha the head's light is painted in:
	// a band per glECGBands of the fall, each lapping a point over the one
	// beside it so the fall reads as a fall.
	glECGBands = 12
)

// glECGInk is the trace's colour: the sage Alma marks what runs and what is
// well with (a check on a done turn, a copied message, a finished step), one
// step darker in the light look and one lighter in the dark. The palette has
// no hue of its own — the border, the text and the accent are graphite — so
// the trace borrows the one hue the app already draws life in.
func glECGInk(p *theme.Palette) ui.Color {
	if p.Dark {
		return ui.Hex("#9ac3a4")
	}
	return ui.Hex("#709476")
}

// glComposerEdge dresses form, whose corners are radius, while streaming.
func glComposerEdge(c *ui.Context, form ui.Element, p *theme.Palette, radius float32, streaming bool) {
	// A retro look (POI, Win98, XP) has no card round the field
	// (w3Composer): the trace drew a rounded frame of its own round the
	// square field and missed the left (Discord: pseudoyu). The Stop button
	// says a reply is coming.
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
	if c.Preferences().ReduceMotion {
		o := ui.Box(c.Key("gl-edge")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough()
		o.Border(1, p.Primary.Alpha(.5))
		return
	}
	o := ui.Box(c.Key("gl-edge")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough()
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

// glECGPaint draws the trace round the field r: the whole lap at the
// faintest it shows, the beats behind the head brighter in glECGBands
// steps, a spill of light over the beat just written, and the head itself
// a dot with its halo.
//
// Every piece of the trace is painted in the ink mixed with the field's own
// fill — opaque, so that the pieces a line is made of join without the
// darker beads a translucent line of overlapping pieces shows at every
// joint, and so that a piece is one rounded fill rather than a mask the
// window has to rasterize for every frame.
func glECGPaint(pt *ui.Painter, r ui.Rect, p *theme.Palette, radius float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	// The walk is the field's edge band: a border is drawn a DIP inside the
	// box, so the trace is centred half a DIP in and lies along it — the
	// field's own line becomes the trace's baseline instead of standing
	// beside it as a second line.
	const edge = float32(.5)
	k := glWalkOf(r.W-2*edge, r.H-2*edge, max(radius-edge, 0))
	beat, n := glECGBeat(k.l)
	if n == 0 || beat <= 0 {
		return
	}
	wave := glECGWaveOf(beat)
	path := k.ecgPath(glECGHead(pt.Now(), k.l), beat, wave, n)
	if len(path) < 2 {
		return
	}
	pts := make([][2]float32, len(path))
	for i, s := range path {
		pts[i] = [2]float32{r.X + edge + s.X, r.Y + edge + s.Y}
	}
	// The ink over the field's own fill: what the trace shows at alpha a.
	// The field is p.Card wherever it is drawn (the hero's is the same
	// white, and its ComposerBg too), and the page an outward spike crosses
	// is within a step of it either way.
	base := p.Card
	ink := glECGInk(p)
	at := func(a float32) ui.Color { return base.Mix(ink, min(max(a, 0), 1)) }
	// Behind the head, in beats.
	beats := func(i int) float32 { return path[i].Behind * k.l / beat }
	dim := glECGDim(p.Dark)

	// The head's light, under the trace: a dot's halo, wide and faint. It is
	// painted first — the trace and the dot are opaque, as the ink over the
	// card, and would be wiped by a halo laid over them.
	hx, hy := pts[0][0], pts[0][1]
	pt.FillCircle(hx, hy, glECGHeadHalo, at(.07))
	pt.FillCircle(hx, hy, glECGHeadHalo*.62, at(.16))
	pt.FillCircle(hx, hy, glECGHeadHalo*.34, at(.34))

	// The lap: the trace as it stands away from the head.
	glECGLine(pt, pts, glECGWidth, at(dim))

	// The head's light: one band per glECGBands of the fall, each a stretch
	// of the trace a point longer than it at either end, so the bands lap
	// over each other and the fall reads as a fall.
	lit := 0
	for lit < len(path) && beats(lit) <= 1 {
		lit++
	}
	band := func(a float32) int { return min(int((a-dim)/(1-dim)*glECGBands), glECGBands-1) }
	for i := 0; i < lit; {
		b := band(glECGAlpha(beats(i), dim))
		j := i + 1
		for j < lit && band(glECGAlpha(beats(j), dim)) == b {
			j++
		}
		glECGLine(pt, pts[max(i-1, 0):min(j+1, len(pts))], glECGWidth, at(glECGAlpha(beats((i+j-1)/2), dim)))
		i = j
	}

	// The head itself: the point that has just finished a beat, a dot in the
	// ink, as a monitor's cursor. Only the head glows: a glow along the beat
	// behind it read as a highlighter's stroke, wider than the trace and cut
	// off square where it ended.
	pt.FillCircle(hx, hy, glECGHeadR, at(1))
}

// glECGLine draws the trace through pts: one capsule per step of the line,
// round at both ends and a capsule long enough to lap over the next, so the
// steps make one line. Opaque ink makes the laps invisible: the line they
// draw is the line, with no darker bead where two steps meet.
func glECGLine(pt *ui.Painter, pts [][2]float32, width float32, c ui.Color) {
	for i := 1; i < len(pts); i++ {
		glECGStep(pt, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], width, c)
	}
}

// glECGStep draws one step of the trace from (x0, y0) to (x1, y1), width
// DIPs wide: a capsule turned to its direction.
func glECGStep(pt *ui.Painter, x0, y0, x1, y1, width float32, c ui.Color) {
	dx, dy := x1-x0, y1-y0
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l <= 0 {
		return
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	deg := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	pt.Transform(ui.Rotation(deg), cx, cy, func() {
		pt.Fill(ui.Rect{X: cx - l/2 - width/2, Y: cy - width/2, W: l + width, H: width}, c, width/2)
	})
}
