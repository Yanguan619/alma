package app

// The heartbeat the composer's edge draws while a reply comes: an ECG trace
// running round the field's rounded edge as a monitor writes one. The wave
// is a heart's: a low P bump, the QRS spike that leaves the edge and dips
// back into it, then the T wave. It travels the edge a beat a second, its
// brightest point the head that has just finished a beat, the beats behind
// it fading back into the faint trace that runs the rest of the way round.
//
// The edge's own hairline stays where it was — the trace is drawn along it,
// its flat run lying on the border — and the trace is in the sage Alma
// marks what is well and what runs with, so the edge reads as alive rather
// than as a second grey line.
//
// Everything here is pure: the walk's geometry, one beat's shape, how
// strongly a piece of it shows and where the trace's points fall, so the
// shape can be measured without painting it (gl_composer_glow.go paints).

import (
	"math"
	"time"
)

const (
	// glECGAmpl is how far the R spike leaves the edge, DIPs. A composer
	// gives its field at least 9.1 DIPs of room (mainpane's composer
	// column), so the spike and the width of the trace stay inside it and
	// the pane never clips them.
	glECGAmpl = 8
	// glECGWave is one beat's wave, DIPs: the P wave, the QRS complex and
	// the T wave. The rest of a beat is its flat run, the baseline between
	// beats, which is the field's own border.
	glECGWave = 78
	// glECGWaveShare is the most of a beat the wave may take: a field whose
	// beats are shorter than the wave (a composer napped round a narrow
	// pane) shrinks its wave to this share and keeps the rest flat.
	glECGWaveShare = .92
	// glECGPeriod is one heartbeat; the head takes glComposerTurn (3 s) to
	// go round the edge, so a lap holds three beats and the wave passes any
	// point of the edge once a second, as a monitor's does.
	glECGPeriod = time.Second
	// glECGFade is how quickly the head's light falls off behind it, in
	// e-folds over a beat: a beat behind the head the trace is at
	// glECGDim, where the rest of the lap stands.
	glECGFade = 2.6
	// glECGCornerStep is the longest chord a corner's turn is cut into,
	// DIPs: at 3 DIPs a radius of 18.875 sags 0.06 DIP between two of them.
	glECGCornerStep = 3
)

// glECGKnot is a point of one beat's wave: At is its share of the wave's
// own length (glECGWave DIPs, the beat's last), Amp its height as a share of
// glECGAmpl, negative where it turns into the field.
type glECGKnot struct {
	At  float32
	Amp float32
}

// glECGWaveKnots is one beat: the P wave, the PR segment, Q, the R spike, S,
// the J point and the ST segment, then the T wave. The first knot opens the
// wave on the baseline and the last closes it there. The runs between knots
// are straight, as a monitor draws them; the QRS is cut close enough that
// its spike stays a spike.
var glECGWaveKnots = [...]glECGKnot{
	{0.000, 0},
	{0.045, .07}, {0.090, .15}, {0.135, .19}, {0.180, .17}, {0.225, .07}, {0.270, 0}, // P
	{0.385, 0},                                                                                     // the PR segment
	{0.418, -.14},                                                                                  // Q
	{0.450, 1},                                                                                     // R
	{0.482, -.28},                                                                                  // S
	{0.510, 0},                                                                                     // the J point
	{0.605, 0},                                                                                     // the ST segment
	{0.655, .09}, {0.715, .22}, {0.775, .30}, {0.825, .32}, {0.875, .24}, {0.935, .09}, {1.000, 0}, // T
}

// glECGWaveAt is the wave's height at u, its share of its own length.
func glECGWaveAt(u float32) float32 {
	if u <= 0 || u >= 1 {
		return 0
	}
	for i := 0; i+1 < len(glECGWaveKnots); i++ {
		a, b := glECGWaveKnots[i], glECGWaveKnots[i+1]
		if u <= b.At {
			return a.Amp + (b.Amp-a.Amp)*(u-a.At)/max(b.At-a.At, 1e-6)
		}
	}
	return 0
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
// the walk holds: as many as a beat a second gives over the head's lap
// (glComposerTurn), and fewer where the walk is too short to hold a wave in
// each — so the beats tile the walk exactly and the wave wraps on itself
// without a seam.
func glECGBeat(l float32) (beat float32, n int) {
	if l <= 0 {
		return 0, 0
	}
	n = int(glComposerTurn / glECGPeriod)
	for n > 1 && l/float32(n) < glECGWave/glECGWaveShare {
		n--
	}
	return l / float32(n), n
}

// glECGWaveOf is how long the wave is in a beat of length beat, DIPs: the
// wave itself, or as much of the beat as it may take.
func glECGWaveOf(beat float32) float32 {
	return min(glECGWave, beat*glECGWaveShare)
}

// glECGDeflect is the trace's height at d DIPs behind the head of a walk
// whose beats are beat long: nothing along the flat run, and the wave over
// the last waveLen of each beat, read from its end back to its start — the
// head stands where the wave it has just written ends.
func glECGDeflect(d, beat, waveLen float32) float32 {
	if beat <= 0 || waveLen <= 0 {
		return 0
	}
	f := float32(math.Mod(float64(d), float64(beat)))
	if f >= waveLen {
		return 0
	}
	return glECGWaveAt(1 - f/waveLen)
}

// glECGHead is where the head stands at now, DIPs along a walk of length l:
// a lap every glComposerTurn, taken modulo it, so it wraps without a jump.
func glECGHead(now time.Time, l float32) float32 {
	t := now.UnixNano() % int64(glComposerTurn)
	if t < 0 {
		t += int64(glComposerTurn)
	}
	return float32(t) / float32(glComposerTurn) * l
}

// glECGDim is how strongly the trace shows away from the head, a faint line
// on the border all the way round so the wave reads all the way round and
// not as a lone spike in the dark. It stands nearer the ink in the light
// look: a white card swallows a pale line, and the edge is the one place the
// reply's coming is said.
func glECGDim(dark bool) float32 {
	if dark {
		return .45
	}
	return .62
}

// glECGAlpha is how strongly the trace shows behind the head, as a share of
// its full strength: full at the head, falling glECGFade e-folds over the
// beat behind it, and down to dim beyond.
func glECGAlpha(beatsBehind, dim float32) float32 {
	if beatsBehind < 0 {
		beatsBehind = 0
	}
	return dim + (1-dim)*float32(math.Exp(-float64(glECGFade)*float64(beatsBehind)))
}

// glECGPoint is one point of the trace in the field's own space, and how
// far it stands behind the head, as a share of the lap.
type glECGPoint struct {
	X, Y   float32
	Behind float32
}

// ecgPath samples the trace round the walk, from the head one lap round the
// edge the other way: a point at every knot of every beat's wave, at either
// end of each flat run, and one every glECGCornerStep of every corner's
// turn, so the trace is the wave it claims all the way round and rounds the
// corners as the border does.
func (k glEdgeWalk) ecgPath(head, beat, waveLen float32, n int) []glECGPoint {
	if k.l <= 0 || beat <= 0 || n <= 0 {
		return nil
	}
	ds := make([]float32, 0, n*(len(glECGWaveKnots)+2)+4*(8+4))
	for i := 0; i < n; i++ {
		base := float32(i) * beat
		ds = append(ds, base, base+beat) // either end of the flat run
		for _, kn := range glECGWaveKnots {
			ds = append(ds, base+(1-kn.At)*waveLen)
		}
	}
	if q := float32(math.Pi) * k.r / 2; q > 0 {
		for i := 1; i < 8; i += 2 {
			for s := float32(0); s < q; s += glECGCornerStep {
				ds = append(ds, k.behind(head, k.at[i]+s))
			}
			ds = append(ds, k.behind(head, k.at[i]+q))
		}
	}
	ds = append(ds, k.l-.01) // close the lap on the head it opened at
	sortFloats(ds)
	out := make([]glECGPoint, 0, len(ds))
	for _, d := range ds {
		if len(out) > 0 && d-out[len(out)-1].Behind*k.l < .05 {
			continue // the same place twice
		}
		x, y, nx, ny := k.point(head - d)
		amp := glECGDeflect(d, beat, waveLen) * glECGAmpl
		out = append(out, glECGPoint{X: x + nx*amp, Y: y + ny*amp, Behind: d / k.l})
	}
	return out
}

// behind is how far s stands behind head along the walk, DIPs round from
// none to the walk's own length.
func (k glEdgeWalk) behind(head, s float32) float32 {
	d := float32(math.Mod(float64(head-s), float64(k.l)))
	if d < 0 {
		d += k.l
	}
	return d
}

// sortFloats sorts a short list of DIPs, a sample's place along the walk.
func sortFloats(v []float32) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
