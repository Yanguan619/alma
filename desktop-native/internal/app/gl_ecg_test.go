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
	if k := glWalkOf(40, 20, 100); k.l <= 0 {
		t.Fatalf("round walk %v long", k.l)
	}
}

// TestGlECGBeatsTileTheWalk: a beat a second over the head's lap, so a
// composer's edge holds three, and fewer where the edge is too short to
// hold a wave in each — and the beats always fill the walk exactly, so the
// wave wraps on itself without a seam.
func TestGlECGBeatsTileTheWalk(t *testing.T) {
	for _, l := range []float32{180, 240, 470, 900, 1468, 2100, 3600} {
		beat, n := glECGBeat(l)
		if n < 1 {
			t.Fatalf("l=%v: %d beats", l, n)
		}
		if math.Abs(float64(beat*float32(n)-l)) > .01 {
			t.Fatalf("l=%v: %d beats of %v are %v, not the walk", l, n, beat, beat*float32(n))
		}
		// The wave fits in a beat, at most glECGWaveShare of it.
		if w := glECGWaveOf(beat); w > beat*glECGWaveShare+.01 || w > glECGWave+.01 {
			t.Errorf("l=%v: a wave %v long in a beat %v long", l, w, beat)
		}
		if n > int(glComposerTurn/glECGPeriod) {
			t.Errorf("l=%v: %d beats to the lap, faster than a beat a second", l, n)
		}
	}
	// A composer's edge (700 by 110, corners 18.875) holds three beats.
	if k := glWalkOf(700, 110, 18.875); func() bool { _, n := glECGBeat(k.l); return n == 3 }() == false {
		beat, n := glECGBeat(k.l)
		t.Errorf("a 700 wide composer's edge (%v DIPs) holds %d beats of %v, want three", k.l, n, beat)
	}
}

// TestGlECGWaveIsAHeartbeat: the wave has the shape a heart beats out — a
// low P bump, the R spike past every other deflection, S turning into the
// field, then T — and every measured point of the trace stays inside the
// room a composer gives it, so the pane never clips it.
func TestGlECGWaveIsAHeartbeat(t *testing.T) {
	k := glWalkOf(640, 110, 18.875)
	beat, n := glECGBeat(k.l)
	wave := glECGWaveOf(beat)
	if n != 3 {
		t.Fatalf("%d beats, want three on a composer", n)
	}
	// The wave's own shape, sampled through glECGDeflect: the P bump, the
	// R spike, the S dip and the T bump, in that order.
	var maxAmp, minAmp float32
	peaks := map[string]float32{}
	for i := 0; i <= 1000; i++ {
		u := float32(i) / 1000
		a := glECGDeflect((1-u)*wave, beat, wave)
		maxAmp, minAmp = max(maxAmp, a), min(minAmp, a)
		switch {
		case u > .05 && u < .25:
			peaks["P"] = max(peaks["P"], a)
		case u > .30 && u < .39:
			peaks["Q"] = min(peaks["Q"], a)
		case u >= .43 && u <= .47:
			peaks["R"] = max(peaks["R"], a)
		case u > .49 && u < .53:
			peaks["S"] = min(peaks["S"], a)
		case u > .64 && u < .96:
			peaks["T"] = max(peaks["T"], a)
		}
	}
	if maxAmp < .999 {
		t.Fatalf("the tallest deflection is %v of the height, want the R spike at 1", maxAmp)
	}
	if peaks["R"] < .999 {
		t.Errorf("the R spike peaks at %v", peaks["R"])
	}
	if peaks["P"] < .15 || peaks["P"] >= peaks["T"] {
		t.Errorf("the P bump at %v against the T at %v: want P under T", peaks["P"], peaks["T"])
	}
	if peaks["T"] <= .3 {
		t.Errorf("the T bump at %v, want it clear of the baseline", peaks["T"])
	}
	if peaks["Q"] >= 0 || peaks["S"] >= 0 {
		t.Errorf("Q at %v and S at %v: want both turning into the field", peaks["Q"], peaks["S"])
	}
	if minAmp < -.35 {
		t.Errorf("the trace dips %v of its height into the field, too deep for a bottom edge's toolbar", minAmp)
	}
	// The flat run between beats: three quarters of a beat is bare.
	if a := glECGDeflect(wave+(beat-wave)/2, beat, wave); a != 0 {
		t.Errorf("the flat run stands at %v of the height, want none", a)
	}
	// Measured on the walk itself: the trace's furthest point leaves the
	// edge by glECGAmpl and its deepest by a third of it.
	path := k.ecgPath(0, beat, wave, n)
	out, in := float32(0), float32(0)
	for _, s := range path {
		x, y, nx, ny := k.point(-s.Behind * k.l) // the path starts at the head at 0
		d := (s.X-x)*nx + (s.Y-y)*ny
		out, in = max(out, d), min(in, d)
	}
	if out < glECGAmpl-.05 || out > glECGAmpl+.05 {
		t.Errorf("the trace leaves the edge by %.2f DIPs, want %d", out, glECGAmpl)
	}
	if in > -.5 || in < -glECGAmpl*.35 {
		t.Errorf("the trace dips %.2f DIPs into the field, want the Q and S to turn in", in)
	}
	// glECGAmpl plus half the trace's width is what a composer's padding
	// (9.1 DIPs at the least: mainpane's composer column) must hold.
	if half := float32(glECGAmpl) + glECGWidth/2; half > 9.1 {
		t.Errorf("the trace reaches %.2f DIPs out, past the 9.1 the composer is given", half)
	}
}

// TestGlECGPathIsOneLine: the trace's points keep their order round the lap,
// from the head to the head, with no jump across the outline — the line they
// make is one line, and it closes on itself.
func TestGlECGPathIsOneLine(t *testing.T) {
	const head = 300
	k := glWalkOf(640, 110, 18.875)
	beat, n := glECGBeat(k.l)
	wave := glECGWaveOf(beat)
	path := k.ecgPath(head, beat, wave, n)
	if len(path) < n*len(glECGWaveKnots) {
		t.Fatalf("%d points, want a point a knot of every beat at least", len(path))
	}
	if path[0].Behind != 0 {
		t.Errorf("the path opens %v of the lap behind the head, want at the head", path[0].Behind)
	}
	if last := path[len(path)-1].Behind; last < .99 {
		t.Errorf("the path ends %v of the lap round, want it closed on the head", last)
	}
	for i := 1; i < len(path); i++ {
		if path[i].Behind <= path[i-1].Behind {
			t.Fatalf("point %d stands %v behind the head, the one before %v", i, path[i].Behind, path[i-1].Behind)
		}
		d := float32(math.Hypot(float64(path[i].X-path[i-1].X), float64(path[i].Y-path[i-1].Y)))
		// A step is a chord of the walk: never longer than the distance
		// along it, and never a jump across the field.
		along := (path[i].Behind - path[i-1].Behind) * k.l
		if d > along+glECGAmpl+.05 && d > glECGCornerStep+glECGAmpl {
			t.Fatalf("point %d jumps %.2f DIPs over %.2f along the walk", i, d, along)
		}
	}
	// A corner's turn is walked, not cut across: the path carries a point at
	// the turn's start, its end and between them.
	q := float32(math.Pi) * k.r / 2
	for i := 1; i < 8; i += 2 {
		for _, at := range []float32{k.at[i], k.at[i] + q/2, k.at[i] + q} {
			want := k.behind(head, at) / k.l
			found := false
			for _, s := range path {
				if math.Abs(float64(s.Behind-want)) < .01 {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("no point of the trace at the turn %v DIPs along the walk", at)
			}
		}
	}
}

// TestGlECGAlphaLightsTheHead: the trace is faint away from the head,
// brighter where the head has just written a beat, and the head itself is
// at full strength.
func TestGlECGAlphaLightsTheHead(t *testing.T) {
	for _, dark := range []bool{false, true} {
		dim := glECGDim(dark)
		if a := glECGAlpha(0, dim); a < .999 {
			t.Errorf("dark=%v: at the head the trace shows at %v, want it full", dark, a)
		}
		if glECGAlpha(.2, dim) <= glECGAlpha(.6, dim) {
			t.Errorf("dark=%v: a fifth of a beat behind the head is not brighter than two thirds back", dark)
		}
		if far := glECGAlpha(1, dim); far > dim+.05 {
			t.Errorf("dark=%v: a beat behind the head the trace shows at %v, want it down to the %v it stands at all round", dark, far, dim)
		}
		if dim < .35 || dim > .7 {
			t.Errorf("dark=%v: the trace away from the head shows at %v, want a line all round", dark, dim)
		}
		if glECGAlpha(-3, dim) != glECGAlpha(0, dim) {
			t.Errorf("dark=%v: a point ahead of the head is brighter than the head", dark)
		}
	}
	if glECGDim(false) <= glECGDim(true) {
		t.Errorf("light %v dark %v: the trace does not stand nearer its ink on the white card", glECGDim(false), glECGDim(true))
	}
}

// TestGlECGHeadAndPace: the head keeps its place round the walk, taken
// modulo its lap, so it wraps without a jump; a beat a second comes off the
// lap it takes.
func TestGlECGHeadAndPace(t *testing.T) {
	base := time.Unix(0, 0)
	if a, b := glECGHead(base, 1468), glECGHead(base.Add(glComposerTurn), 1468); math.Abs(float64(a-b)) > .01 {
		t.Errorf("the head jumps at the turn: %v then %v", a, b)
	}
	if h := glECGHead(base.Add(glComposerTurn/2), 1468); math.Abs(float64(h-734)) > 1 {
		t.Errorf("half a turn put the head at %v, want the far side of the edge", h)
	}
	// Three beats a lap of three seconds: one a second.
	if n := int(glComposerTurn / glECGPeriod); n != 3 {
		t.Errorf("%d beats to the lap, want one a second over glComposerTurn", n)
	}
}

// TestGlComposerLiftIsSoftAndGrows: the composer casts a soft shadow — a
// light one, not a step cut from paper: the pixel a couple of DIPs under
// the card is barely shaded, and one fifteen DIPs under it still catches the
// wide layer. It stands higher with the keyboard in the field and again
// while a reply comes, and a retro look, which has no card to lift, casts
// none at all.
func TestGlComposerLiftIsSoftAndGrows(t *testing.T) {
	defer func() { w3Cur = w3State{} }()
	// The card: 20 DIPs in from the box' edges, 400 by 60, so its bottom
	// edge is at y = 80 and the page below it at y = 120.
	sample := func(l glLift, retro bool, y int) uint8 {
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
				glComposerLift(form, p, 18.875, l)
			})
		}, 420, 160)
		tt.SetScale(2)
		tt.Frame()
		return tt.Image().RGBAAt(420, y*2).R
	}
	page := uint8(theme.Light().Background.R)
	near, far := 82, 94 // DIPs: 2 and 14 under the card's bottom edge
	restNear, restFar := sample(glLiftRest, false, near), sample(glLiftRest, false, far)
	focusNear, busyNear := sample(glLiftFocus, false, near), sample(glLiftBusy, false, near)
	if restNear >= page {
		t.Errorf("at rest the page %d DIPs under the composer is %d, the page alone %d: no shadow", near-80, restNear, page)
	}
	if restFar >= page {
		t.Errorf("the wide layer is missing: the page %d DIPs under the card is %d, the page alone %d", far-80, restFar, page)
	}
	if !(busyNear < focusNear && focusNear < restNear) {
		t.Errorf("the lift does not grow: rest %d, focus %d, busy %d", restNear, focusNear, busyNear)
	}
	// A soft shadow: the seam under the card is shaded by a few steps of
	// grey, not by the black of a hard band, and it thins out with distance.
	if shade := int(page) - int(restNear); shade > 24 {
		t.Errorf("the shadow under the card is %d steps of grey, want the faint contact of a lifted card", shade)
	}
	if restFar <= restNear {
		t.Errorf("the shadow does not thin out: %d at %d DIPs under the card, %d at %d", restNear, near-80, restFar, far-80)
	}
	if got := sample(glLiftBusy, true, near); got != page {
		t.Errorf("the retro composer casts a shadow: %d under it, the page %d", got, page)
	}
}

// TestGlECGEdgeIsOneUnbrokenLine: painted, the trace is one line the whole
// way round — never a row of dashes or a string of darker beads where its
// pieces meet (the flat run away from the head is one colour, edge to edge,
// pixel to pixel) — and it carries the sage it is drawn in rather than the
// graphite of the border.
func TestGlECGEdgeIsOneUnbrokenLine(t *testing.T) {
	p := theme.Light()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Size(700, 200).Padding(40, 40).Background(p.Background).Children(func() {
			form := ui.Column(c).Height(110).Radius(18.875).Border(1, p.Border).Background(p.Card)
			glComposerEdge(c, form, p, 18.875, true)
			glComposerLift(form, p, 18.875, glLiftRest)
		})
	}, 700, 200)
	tt.SetScale(2)
	tt.Frame()
	im := tt.Image()
	// The top edge, a stretch of it away from the head and its wave: the
	// trace stands half a DIP in, so its centre is row 81 of 400 at 2x.
	x0, x1 := 400, 1200
	greenAt := func(x, yy int) int {
		r, g, _, _ := im.At(x, yy).RGBA()
		return int(g>>8) - int(r>>8)
	}
	// The trace stands half a DIP in from the box' edge, up to a wave's
	// height out of it: the flat run's own colour is the most ink a column
	// there carries.
	first := 0
	for yy := 60; yy <= 100; yy++ {
		first = max(first, greenAt(x0, yy))
	}
	inkG := int(glECGInk(p).G) - int(glECGInk(p).R)
	if first < 20 {
		t.Fatalf("no trace on the top edge at %d: greenness %d", x0, first)
	}
	for x := x0; x <= x1; x++ {
		// No gap: every column carries the trace — on its flat run along the
		// border, or up the side of a wave.
		best := 0
		for yy := 60; yy <= 100; yy++ {
			if g := greenAt(x, yy); g > best {
				best = g
			}
		}
		if best < first/2 {
			t.Fatalf("the trace breaks at x=%d: its strongest ink is %d, the flat run's %d", x, best, first)
		}
		// No beads: nothing is inked darker than the ink itself. A line built
		// of translucent pieces goes past its own colour where two lap, and
		// reads as a string of beads.
		if best > inkG+1 {
			t.Fatalf("the trace darkens past its ink at x=%d: %d against the ink's %d", x, best, inkG)
		}
	}
}

// TestGlECGInkIsAlive: the trace carries a hue of its own rather than the
// palette's graphite — it is the sage the app marks a live or a done thing
// with — and it is the lighter step of it in the dark.
func TestGlECGInkIsAlive(t *testing.T) {
	for _, p := range []*theme.Palette{theme.Light(), theme.Dark()} {
		c := glECGInk(p)
		if c.G <= c.R || c.G <= c.B {
			t.Errorf("dark=%v: ink %v is not green", p.Dark, c)
		}
		if p.Dark && c.R < 128 {
			t.Errorf("dark: ink %v is too dark to read on the dark page", c)
		}
		if !p.Dark && c.R > 160 {
			t.Errorf("light: ink %v is too pale to read on the white card", c)
		}
	}
	if a, b := glECGInk(theme.Light()), glECGInk(theme.Dark()); a == b {
		t.Error("the light and dark looks draw the trace in the same ink")
	}
}
