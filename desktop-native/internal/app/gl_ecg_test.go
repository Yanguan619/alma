package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/theme"
)

// TestGlEdgeWalkRoundsItsCorners: the walk is the outline it claims to be —
// as long as a rounded rectangle, closed, on the box' edges and turns, its
// outward normal pointing away from the box all the way round.
func TestGlEdgeWalkRoundsItsCorners(t *testing.T) {
	const w, h, r = 640, 110, 18.875
	k := glWalkOf(w, h, r)
	want := float32(2*(w-2*r) + 2*(h-2*r) + 2*math.Pi*r)
	if math.Abs(float64(k.l-want)) > .01 {
		t.Fatalf("walk %v long, want %v", k.l, want)
	}
	// A sample every 2 DIPs keeps its place, stays on the outline and
	// points its normal outwards.
	step := float32(2)
	prev := [2]float32{}
	for i, s := 0, float32(0); s < k.l; i, s = i+1, s+step {
		x, y, nx, ny := k.point(s)
		if n := float32(math.Hypot(float64(nx), float64(ny))); math.Abs(float64(n-1)) > 1e-4 {
			t.Fatalf("s=%v: normal (%v, %v) is %v long", s, nx, ny, n)
		}
		// On the outline: inside the box, and outside the box shrunk by r.
		if x < -0.01 || y < -0.01 || x > w+0.01 || y > h+0.01 {
			t.Fatalf("s=%v: (%v, %v) is off the box", s, x, y)
		}
		if x > r && x < w-r && y > r && y < h-r {
			t.Fatalf("s=%v: (%v, %v) is inside the outline", s, x, y)
		}
		// Outward: the point is farther from the middle along the normal.
		if d := (x-w/2)*nx + (y-h/2)*ny; d <= 0 {
			t.Fatalf("s=%v: (%v, %v) is not outside along (%v, %v)", s, x, y, nx, ny)
		}
		// Continuous: 2 DIPs along the walk is at most 2 DIPs apart.
		if i > 0 {
			if d := float32(math.Hypot(float64(x-prev[0]), float64(y-prev[1]))); d > step+.02 {
				t.Fatalf("s=%v: jumped %v DIPs over %v", s, d, step)
			}
		}
		prev = [2]float32{x, y}
	}
	// A square corner (radius 0) and an impossible radius both stay sane.
	if k := glWalkOf(200, 80, 0); math.Abs(float64(k.l-560)) > .01 {
		t.Fatalf("square walk %v long, want 560", k.l)
	}
	if k := glWalkOf(40, 20, 100); math.Abs(float64(k.l-(2*(40-20)))) > .01 && k.l <= 0 {
		t.Fatalf("round walk %v long", k.l)
	}
}

// TestGlECGBeatsTileTheWalk: the beats fill the walk exactly, so a wave
// that advances one beat a second wraps on itself without a seam, and a
// wide composer's beat stays within the bounds a heartbeat can be read at.
func TestGlECGBeatsTileTheWalk(t *testing.T) {
	for _, l := range []float32{240, 470, 900, 1468, 2100, 3600} {
		beat, n := glECGBeat(l)
		if n < 2 {
			t.Fatalf("l=%v: %d beats", l, n)
		}
		if math.Abs(float64(beat*float32(n)-l)) > .01 {
			t.Fatalf("l=%v: %d beats of %v are %v, not the walk", l, n, beat, beat*float32(n))
		}
		if l > 4*glECGBeatMax && beat > glECGBeatMax {
			t.Errorf("l=%v: a beat %v long, past the %v bound", l, beat, glECGBeatMax)
		}
	}
}

// TestGlECGShapeIsAHeartbeat: one beat of the trace leaves the edge — P,
// the R spike past every other deflection, S, then T — and every point of
// it stays inside the room a composer is given, so the pane never clips
// it.
func TestGlECGShapeIsAHeartbeat(t *testing.T) {
	k := glWalkOf(640, 110, 18.875)
	beat, _ := glECGBeat(k.l)
	segs := k.shape(0, beat)
	if len(segs) < len(glECGKnots)-1 {
		t.Fatalf("%d segments, want at least one a knot pair", len(segs))
	}
	// The furthest a point of the trace leaves the edge, and how far into
	// the field it dips.
	out, in, peak := float32(0), float32(0), float32(0)
	var peakAt float32
	for _, s := range segs {
		for _, p := range [2][2]float32{s.A, s.B} {
			x, y, _, _ := k.point(s.At)
			// How far p stands off the outline: along the normal there.
			_, _, nx, ny := k.point(s.At)
			d := (p[0]-x)*nx + (p[1]-y)*ny
			out, in = max(out, d), min(in, d)
		}
		if s.Amp > peak {
			peak, peakAt = s.Amp, s.At
		}
	}
	// The R spike: full height, at its knot, and the tallest thing there.
	if peak < .999 {
		t.Fatalf("the tallest deflection is %v of the height, want the R spike at 1", peak)
	}
	if want := float32(glECGAmpl); out < want-.05 {
		t.Errorf("the trace leaves the edge by %.2f DIPs, want %.2f", out, want)
	}
	if out > glECGAmpl+.35 {
		t.Errorf("the trace leaves the edge by %.2f DIPs, past the %d it is sized for", out, glECGAmpl)
	}
	if in > -.5 {
		t.Errorf("the trace dips %.2f DIPs into the field, want the Q and S to turn in", in)
	}
	if in < -glECGAmpl*.35 {
		t.Errorf("the trace dips %.2f DIPs into the field: too deep for a bottom edge's toolbar", in)
	}
	// glECGAmpl plus half the trace's width is what a composer's padding
	// (9.1 DIPs at the least: mainpane's composer column) must hold.
	if half := float32(glECGAmpl) + glECGWidth/2; half > 9.1 {
		t.Errorf("the trace reaches %.2f DIPs out, past the 9.1 the composer is given", half)
	}
	if peakAt <= 0 || peakAt >= k.l {
		t.Errorf("the R spike at %v, not round the walk", peakAt)
	}
	// The knot table makes the shape: three deflections, P, QRS and T.
	up, down := 0, 0
	for _, s := range segs {
		switch {
		case s.Amp > .1 && s.Amp < .5:
			up++
		case s.Amp <= .1:
			down++
		}
	}
	if up < 4 {
		t.Errorf("%d segments on the small waves, want the P and T bumps", up)
	}
	if down < 4 {
		t.Errorf("%d segments on the baseline, want the trace between beats", down)
	}
}

// TestGlECGAlphaLightsTheHead: the trace is faint all round the edge and
// brightest where the head has just passed, and the R spike there is the
// accent at full strength.
func TestGlECGAlphaLightsTheHead(t *testing.T) {
	const l = 1468
	head := float32(200)
	atHead := glECGAlpha(head, head, l, 1)
	far := glECGAlpha(head+400, head, l, 1)
	baseHead := glECGAlpha(head, head, l, 0)
	baseFar := glECGAlpha(head+400, head, l, 0)
	if atHead < .99 {
		t.Errorf("the spike under the head shows at %v, want near 1", atHead)
	}
	if far > atHead*.6 {
		t.Errorf("a spike away from the head shows at %v against %v under it", far, atHead)
	}
	if baseHead <= baseFar*1.5 {
		t.Errorf("the baseline under the head shows at %v against %v away from it: no head", baseHead, baseFar)
	}
	if baseFar < .15 || baseFar > .4 {
		t.Errorf("the baseline far from the head shows at %v, want a faint trace all round", baseFar)
	}
	if glECGAlpha(head-10, head, l, 0) <= baseFar {
		t.Errorf("the trace ahead of the head is not dimmer than behind it")
	}
}

// TestGlECGTravelAndHeadWrap: a beat a second and a lap in glComposerTurn,
// both taken modulo their own period, so neither jumps at a boundary.
func TestGlECGTravelAndHeadWrap(t *testing.T) {
	base := time.Unix(0, 0)
	beat := float32(200)
	if a, b := glECGTravel(base, beat), glECGTravel(base.Add(time.Second), beat); math.Abs(float64(a-b)) > 1e-3 {
		t.Errorf("the wave jumps at the second: %v then %v", a, b)
	}
	if d := glECGTravel(base.Add(500*time.Millisecond), beat); math.Abs(float64(d-beat/2)) > .01 {
		t.Errorf("half a second moved %v DIPs, want half a beat (%v)", d, beat/2)
	}
	if a, b := glECGHead(base, 1468), glECGHead(base.Add(glComposerTurn), 1468); math.Abs(float64(a-b)) > .01 {
		t.Errorf("the head jumps at the turn: %v then %v", a, b)
	}
	if h := glECGHead(base.Add(glComposerTurn/2), 1468); math.Abs(float64(h-734)) > 1 {
		t.Errorf("half a turn put the head at %v, want the far side of the edge", h)
	}
}

// TestGlComposerLiftStacksItsSteps: the composer casts a shadow, a heavier
// one with the keyboard in it and again while a reply comes — and a retro
// look, which has no card to lift, casts none.
func TestGlComposerLiftStacksItsSteps(t *testing.T) {
	defer func() { w3Cur = w3State{} }()
	// The card: 20 DIPs in from the box' edges, 400 by 60, so its bottom
	// edge is at y = 80 and the page below it at y = 120.
	sample := func(l glLift, retro bool) uint8 {
		w3Cur = w3State{}
		if retro {
			for name, o := range poiChromes {
				w3Cur = w3State{name: name, sk: o.skin(), poi: o}
				break
			}
		}
		p := theme.Light()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Size(420, 160).Padding(20).Background(p.Background).Children(func() {
				form := ui.Column(c).Height(60).Radius(18.875).Border(1, p.Border).Background(p.Card)
				glComposerLift(form, p, l)
			})
		}, 420, 160)
		tt.SetScale(2)
		tt.Frame()
		return tt.Image().RGBAAt(420, 164).R // y = 82 DIPs: the first step under the card
	}
	rest, focus, busy := sample(glLiftRest, false), sample(glLiftFocus, false), sample(glLiftBusy, false)
	page := uint8(theme.Light().Background.R)
	if rest >= page {
		t.Errorf("at rest the page under the composer is %d, the page alone %d: no shadow", rest, page)
	}
	if !(busy < focus && focus < rest) {
		t.Errorf("the lift does not grow: rest %d, focus %d, busy %d", rest, focus, busy)
	}
	if got := sample(glLiftBusy, true); got != page {
		t.Errorf("the retro composer casts a shadow: %d under it, the page %d", got, page)
	}
}
