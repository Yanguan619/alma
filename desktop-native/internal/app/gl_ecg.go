package app

// The heartbeat the composer's edge draws while a reply comes: an ECG
// trace walking the rounded outline of the field, its flat run the field's
// own hairline border, its P wave, QRS spike and T wave leaving the edge
// (and the Q and S dipping back into it). The wave travels round the edge
// a beat a second, and a bright head sweeps after it, the trace glowing
// where the head has just passed, as a monitor's cursor lights what it
// writes (glCamera, the field's own painting, is gl_composer_glow.go).
//
// Everything here is pure: the walk's geometry, one beat's shape and how
// strongly a piece of it shows, so the shape can be measured without
// painting it.

import (
	"math"
	"time"
)

const (
	// glECGWidth is the trace's width, DIPs.
	glECGWidth = 1.8
	// glECGAmpl is how far the R spike leaves the edge, DIPs. It stays
	// inside the padding a composer is given (9.1 DIPs at the least), so
	// the spike never reaches the pane's edge it would be clipped at.
	glECGAmpl = 8
	// glECGBeats is how many beats the walk holds, when it can: a
	// heartbeat takes a seventh of the walk, so a wide composer's beats
	// are longer and travel faster, and the beat still passes any point
	// once a second.
	glECGBeats = 7
	// glECGBeatMin and glECGBeatMax bound a beat, DIPs: a short edge (a
	// side chat's field) keeps a beat it can show, a long one does not
	// stretch into a straight.
	glECGBeatMin, glECGBeatMax = 110, 340
	// glECGTrail is the head's tail as a share of the walk: past it, the
	// trace is at its dimmest.
	glECGTrail = 0.14
	// glECGDim is how strongly the trace shows far from the head: a faint
	// trace all round the edge, the head's beat at full strength.
	glECGDim = 0.24
)

// glECGKnot is a point of one beat of the trace: At is its share of the
// beat's length, Amp its height as a share of glECGAmpl, negative where it
// turns into the field.
type glECGKnot struct {
	At  float32
	Amp float32
}

// glECGKnots is one beat: the flat run between beats, the P wave, the PR
// segment, Q, the R spike, S, the J point and the ST segment, then the T
// wave. The last knot closes the beat on the baseline, as the first opens
// it.
var glECGKnots = [...]glECGKnot{
	{0.000, 0}, {0.045, 0},
	{0.065, 0.10}, {0.085, 0.22}, {0.105, 0.27}, {0.125, 0.22}, {0.145, 0.10}, {0.165, 0}, // P
	{0.285, 0},             // PR
	{0.315, -0.12},         // Q
	{0.345, 1.00},          // R
	{0.375, -0.28},         // S
	{0.410, 0}, {0.500, 0}, // J and ST
	{0.525, 0.10}, {0.550, 0.26}, {0.575, 0.40}, {0.600, 0.46}, {0.625, 0.40}, {0.650, 0.26}, {0.675, 0.10}, {0.700, 0}, // T
	{1.000, 0},
}

// glEdgeWalk is a rounded rectangle's outline as a length to walk: the
// straights and the four quarter turns in order, from the end of the
// top-left corner, clockwise. At holds where each of the eight parts
// starts, and L the walk's length.
type glEdgeWalk struct {
	w, h, r, l float32
	at         [8]float32
}

// glWalkOf walks the outline of a w by h box with corners r.
func glWalkOf(w, h, r float32) glEdgeWalk {
	if w < 0 || h < 0 {
		return glEdgeWalk{}
	}
	r = max(0, min(r, min(w, h)/2))
	q := float32(math.Pi) * r / 2 // a quarter turn
	k := glEdgeWalk{w: w, h: h, r: r}
	s := float32(0)
	for i, n := range [8]float32{w - 2*r, q, h - 2*r, q, w - 2*r, q, h - 2*r, q} {
		k.at[i] = s
		s += max(n, 0)
	}
	k.l = s
	return k
}

// point is where the walk stands at s DIPs along it, and the outward
// normal of the edge there: the direction a deflection leaves the field.
func (k glEdgeWalk) point(s float32) (x, y, nx, ny float32) {
	if k.l <= 0 {
		return 0, 0, 0, -1
	}
	s = float32(math.Mod(float64(s), float64(k.l)))
	if s < 0 {
		s += k.l
	}
	i := 0
	for i < 7 && s >= k.at[i+1] {
		i++
	}
	d, r := s-k.at[i], k.r
	switch i {
	case 0: // the top, left to right
		return r + d, 0, 0, -1
	case 1: // the top-right turn, -90° to 0°
		return glArc(k.w-r, r, r, -math.Pi/2+float64(d)/float64(max(r, 1e-6)))
	case 2: // the right edge, down
		return k.w, r + d, 1, 0
	case 3: // the bottom-right turn, 0° to 90°
		return glArc(k.w-r, k.h-r, r, float64(d)/float64(max(r, 1e-6)))
	case 4: // the bottom, right to left
		return k.w - r - d, k.h, 0, 1
	case 5: // the bottom-left turn, 90° to 180°
		return glArc(r, k.h-r, r, math.Pi/2+float64(d)/float64(max(r, 1e-6)))
	case 6: // the left edge, up
		return 0, k.h - r - d, -1, 0
	default: // the top-left turn, 180° to 270°
		return glArc(r, r, r, math.Pi+float64(d)/float64(max(r, 1e-6)))
	}
}

// glArc is a point on a turn of radius r around (cx, cy) at angle a, with
// the turn's outward normal: the radius' own direction.
func glArc(cx, cy, r float32, a float64) (x, y, nx, ny float32) {
	sin, cos := math.Sincos(a)
	sa, ca := float32(sin), float32(cos)
	return cx + ca*r, cy + sa*r, ca, sa
}

// glECGBeat is how long a beat is along a walk of length l, and how many
// the walk holds: the walk divided as evenly as the bounds allow, so the
// beats tile it exactly and the wave wraps without a seam.
func glECGBeat(l float32) (beat float32, n int) {
	if l <= 0 {
		return 0, 0
	}
	n = int(math.Round(float64(l) / float64(max(glECGBeatMin, min(glECGBeatMax, l/glECGBeats)))))
	n = max(n, 2)
	return l / float32(n), n
}

// glECGHead is where the bright head stands at now, DIPs along a walk of
// length l: a lap every glComposerTurn, as the arc went round before.
func glECGHead(now time.Time, l float32) float32 {
	t := now.UnixNano() % int64(glComposerTurn)
	if t < 0 {
		t += int64(glComposerTurn)
	}
	return float32(t) / float32(glComposerTurn) * l
}

// glECGTravel is how far the wave has moved at now, DIPs along the walk: a
// beat a second, taken modulo one so the pattern, which repeats every
// beat, wraps without a seam.
func glECGTravel(now time.Time, beat float32) float32 {
	t := now.UnixNano() % int64(time.Second)
	if t < 0 {
		t += int64(time.Second)
	}
	return float32(t) / float32(time.Second) * beat
}

// glECGAlpha is how strongly a piece of the trace whose peak deflection is
// amp (a share of glECGAmpl, 0 to 1) shows when it stands s DIPs along the
// walk of length l and the head is at head: the head's own beat at full
// strength, a tail glECGTrail of the walk long fading behind it, and a
// faint trace the rest of the way round.
func glECGAlpha(s, head, l, amp float32) float32 {
	if l <= 0 {
		return 0
	}
	behind := float32(math.Mod(float64(head-s), float64(l)))
	if behind < 0 {
		behind += l
	}
	glow := float32(math.Exp(-float64(behind) / float64(glECGTrail*l)))
	peak := float32(math.Pow(float64(max(amp, 0)), 0.7))
	return glECGDim + (1-glECGDim)*glow*(.5+.5*peak)
}

// glECGShape is one beat of the trace drawn at start, DIPs along the walk:
// its segments, as pairs of points in the box' space. The flat runs stand
// on the field's own hairline border, which stays its baseline. A piece
// that crosses a corner's turn is cut into chords short enough to draw the
// turn itself, so the trace rounds the corner as the border does.
func (k glEdgeWalk) shape(start, beat float32) []glECGSeg {
	if k.l <= 0 || beat <= 0 {
		return nil
	}
	out := make([]glECGSeg, 0, len(glECGKnots)+20)
	for i := 0; i+1 < len(glECGKnots); i++ {
		a, b := glECGKnots[i], glECGKnots[i+1]
		s0, s1 := start+a.At*beat, start+b.At*beat
		for s := s0; s < s1-1e-4; {
			t := min(s1, s+k.turnStep(s))
			if t <= s {
				t = s1
			}
			f, g := (s-s0)/(s1-s0), (t-s0)/(s1-s0)
			amp0, amp1 := a.Amp+(b.Amp-a.Amp)*f, a.Amp+(b.Amp-a.Amp)*g
			x0, y0, nx0, ny0 := k.point(s)
			x1, y1, nx1, ny1 := k.point(t)
			out = append(out, glECGSeg{
				A:   [2]float32{x0 + nx0*amp0*glECGAmpl, y0 + ny0*amp0*glECGAmpl},
				B:   [2]float32{x1 + nx1*amp1*glECGAmpl, y1 + ny1*amp1*glECGAmpl},
				At:  float32(math.Mod(float64(s+t)/2, float64(k.l))),
				Amp: max(abs32f(amp0), abs32f(amp1)),
			})
			s = t
		}
	}
	return out
}

// glECGCornerStep is the longest chord a corner's turn is cut into, DIPs:
// at 3 DIPs a radius of 18.875 sags 0.06 DIP between two of them.
const glECGCornerStep = 3

// turnStep is how far a piece of the trace may run from s: on the straight
// runs as far as the piece goes, round a corner no farther than
// glECGCornerStep, and never across a corner's edge — a piece that would
// reach into a turn ends where the turn starts, so no chord cuts it.
func (k glEdgeWalk) turnStep(s float32) float32 {
	const far float32 = 1e6
	if k.r <= 0 || k.l <= 0 {
		return far
	}
	s = float32(math.Mod(math.Mod(float64(s), float64(k.l))+float64(k.l), float64(k.l)))
	q := float32(math.Pi) * k.r / 2
	step := far
	// A walk is made of eight parts, the turns being parts 1, 3, 5 and 7.
	for i := 1; i < 8; i += 2 {
		d := s - k.at[i]
		if d < 0 {
			d += k.l
		}
		switch {
		case d < q: // on the turn: a chord glECGCornerStep long at most
			step = min(step, max(min(glECGCornerStep, q-d), .01))
		case k.l-d < glECGCornerStep: // just before it: stop at its start
			step = min(step, k.l-d)
		}
	}
	return step
}

// glECGSeg is one piece of the trace: from A to B in the field's own
// space, standing at At DIPs along the walk, its peak deflection Amp.
type glECGSeg struct {
	A, B [2]float32
	At   float32
	Amp  float32
}
