package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The board's four columns, as the geometry reads them.
//
// A card is measured as the box the tester finds for its title: that box is
// the card's own width, which is what the rule is about — a card is never
// narrower than tbCardMinW, and where the page cannot hold four columns at
// that width they fold to rails instead (tbPlan). tbColMinW is that floor
// plus the column's inset (tbColumn's Padding(0, 6, 6, 6)).
const tbCardMinW = tbColMinW - 2*tbColPadX // 150

// tbColTitles is the four columns as the board names them, in the row's
// order: to do, in progress, waiting on you, done.
func tbColTitles() [tbNumCols]string {
	return [tbNumCols]string{
		i18n.T("sidebar.gtd.todo", "To Do"),
		i18n.T("sidebar.gtd.inProgress", "In Progress"),
		i18n.T("sidebar.status.needsYou", "Waiting on you"),
		i18n.T("sidebar.gtd.done", "Done"),
	}
}

// tbColBoxes is the four columns as the frame drew them, in the row's
// order: how wide each is and whether it is open. An open column is its own
// box (labeled with its name), a folded one its rail (labeled with the
// action that opens it); every column is one of the two, never both and
// never neither.
func tbColBoxes(t *testing.T, tt *ui.Tester) (boxes [tbNumCols]ui.Rect, open [tbNumCols]bool) {
	t.Helper()
	for i, title := range tbColTitles() {
		// The column itself is as tall as the board; its head's text is one
		// line, and so is the name read down a rail.
		for _, r := range tt.FindAll(title) {
			if r.H > tbColHeadH+20 && r.W > 100 {
				boxes[i], open[i] = r, true
			}
		}
		if r, ok := tt.Find(tbRailLabel(title)); ok {
			if open[i] {
				t.Fatalf("%s is drawn as an open column and as a rail at once", title)
			}
			boxes[i] = r
		}
		if boxes[i].W <= 0 {
			t.Fatalf("%s is not on the board at all; texts: %q", title, tt.Texts())
		}
	}
	return boxes, open
}

// tbKFit is the plan's rule read again in the test, in the rule's own
// numbers: the most columns of 162 whose rest stand at 44 fit the width the
// page leaves the board, with 10 between columns and 14 either side.
func tbKFit(avail float32) int {
	k := 0
	for i := 1; i <= tbNumCols; i++ {
		if float32(i*162+(tbNumCols-i)*44+3*10+2*14) <= avail {
			k = i
		}
	}
	return k
}

// The plan is a function of the width the page leaves the columns and of
// the columns the person asked for, and of nothing else: how many columns
// open, how wide a rail is, and what one more column would cost.
func TestTbFoldPlan(t *testing.T) {
	// The widths the plan is built on, checked against each other: four
	// open columns, four rails, the rails at their floor, one column and
	// three rails.
	if got, want := tbColsW(tbNumCols, tbFoldW), float32(tbColsMinW); got != want {
		t.Errorf("four open columns take %v, want %v", got, want)
	}
	if got, want := tbColsW(0, tbFoldW), float32(tbFoldAllW); got != want {
		t.Errorf("four rails take %v, want %v", got, want)
	}
	if got, want := tbColsW(0, tbFoldMinW), float32(tbFoldFloorW); got != want {
		t.Errorf("four rails at their floor take %v, want %v", got, want)
	}
	if got, want := tbColsW(1, tbFoldW), float32(tbFoldOneW); got != want {
		t.Errorf("one column and three rails take %v, want %v", got, want)
	}
	for _, tc := range []struct {
		avail float32
		want  int
	}{
		{0, 0}, {169, 0}, {170, 0}, {233, 0}, {234, 0}, {351, 0},
		{352, 1}, {469, 1}, {470, 2}, {587, 2}, {588, 3}, {705, 3},
		{706, 4}, {742, 4}, {1126, 4}, {1600, 4},
	} {
		if got := tbPlan(tc.avail, nil).k; got != tc.want {
			t.Errorf("tbPlan(%v) opens %d columns, want %d", tc.avail, got, tc.want)
		}
	}
	// Swept: k is the most the width holds, the four always fit what the
	// page leaves them, and a rail is worth between its floor and its own
	// width — never wider than the page can hold.
	for pw := float32(tbFoldFloorW); pw <= 2000; pw++ {
		p := tbPlan(pw, nil)
		if p.k < tbNumCols && tbColsW(p.k+1, tbFoldW) <= pw {
			t.Fatalf("at %v the plan opens %d columns, and %d fit", pw, p.k, p.k+1)
		}
		if p.k > 0 && tbColsW(p.k, tbFoldW) > pw {
			t.Fatalf("at %v the plan opens %d columns at their own width, which do not fit", pw, p.k)
		}
		if p.colsW > pw+0.001 {
			t.Fatalf("at %v the four columns take %v", pw, p.colsW)
		}
		if p.stripW < tbFoldMinW || p.stripW > tbFoldW {
			t.Fatalf("at %v a rail is %v wide, want its floor %d to its own %d", pw, p.stripW, tbFoldMinW, tbFoldW)
		}
		if p.k < tbNumCols {
			// A plan that folds columns leaves the rails exactly the width
			// the page has for them (to the DIP), and the open ones the rest.
			want := min(float32(tbFoldW), max(float32(tbFoldMinW), floorf((pw-float32(p.k*tbColMinW)-3*tbColGap-2*tbPadX)/float32(tbNumCols-p.k))))
			if p.stripW != want {
				t.Fatalf("at %v a rail is %v wide, want %v", pw, p.stripW, want)
			}
		}
	}
	// The four columns' own thresholds, and the page's with the panel open:
	// the panel gives way first, then the columns fold.
	a, _ := tbApp(t, 2)
	for _, tc := range []struct {
		pageW float32
		pane  bool
		want  int
	}{
		{706, false, 4}, {705, false, 3}, {588, false, 3}, {587, false, 2}, {470, false, 2},
		{469, false, 1}, {352, false, 1}, {351, false, 0}, {234, false, 0},
		{1126, true, 4}, {1125, true, 3}, {1008, true, 3}, {1007, true, 2}, {890, true, 2},
		{889, true, 1}, {612, true, 1}, {611, true, 0}, {494, true, 0}, {430, true, 0},
	} {
		paneW := float32(0)
		if tc.pane {
			paneW = a.tbPaneW(tc.pageW)
		}
		if got := tbPlan(tc.pageW-paneW, nil).k; got != tc.want {
			t.Errorf("a %v page (panel %v) opens %d columns, want %d", tc.pageW, tc.pane, got, tc.want)
		}
	}
}

// Which columns are open: the ones the person asked for first, then the
// board's own order — what waits on you, what runs, to do, done.
func TestTbFoldOpenOrder(t *testing.T) {
	name := func(k int) string {
		return tbPlanKey(tbPlanOpen(nil, k))
	}
	if got := name(0); got != "" {
		t.Errorf("no column open: %q", got)
	}
	if got, want := name(1), tbColNeeds; got != want {
		t.Errorf("one column open: %q, want %q", got, want)
	}
	if got, want := name(4), tbColTodo+","+tbColProg+","+tbColNeeds+","+tbColDone; got != want {
		t.Errorf("four columns open: %q, want %q", got, want)
	}
	for _, tc := range []struct {
		k    int
		ask  []string
		want string
	}{
		{1, []string{tbColDone}, tbColDone},
		{2, []string{tbColDone}, tbColNeeds + "," + tbColDone},
		{2, []string{tbColTodo, tbColDone}, tbColTodo + "," + tbColDone},
		{3, []string{tbColTodo, tbColDone}, tbColTodo + "," + tbColNeeds + "," + tbColDone},
		{1, []string{"nonsense"}, tbColNeeds},
		{1, []string{tbColTodo, tbColTodo}, tbColTodo},
		{4, []string{tbColDone}, tbColTodo + "," + tbColProg + "," + tbColNeeds + "," + tbColDone},
	} {
		if got := tbPlanKey(tbPlanOpen(tc.ask, tc.k)); got != tc.want {
			t.Errorf("%d columns open with %v asked: %q, want %q", tc.k, tc.ask, got, tc.want)
		}
	}
}

// Every window width, with and without the panel: all four columns are on
// the page, each drawn once, and the board's rule holds where it is drawn.
// A card is never narrower than tbCardMinW, a rail is the plan's width, the
// four stand in a row inside the page the panel leaves them, and there are
// as many columns open as fit.
func TestTbBoardInvariants(t *testing.T) {
	for _, winW := range []int{500, 600, 700, 760, 860, 878, 928, 960, 971, 972, 1024, 1100, 1188, 1231, 1232, 1280, 1440, 1920} {
		for _, pane := range []bool{false, true} {
			name := fmt.Sprintf("%d", winW)
			if pane {
				name += "+pane"
			}
			t.Run(name, func(t *testing.T) {
				a, tt := tbFitApp(t, winW, pane)
				avail := a.tb.pageW - a.tb.paneW
				boxes, open := tbColBoxes(t, tt)
				// What the frame drew is what the plan said.
				if a.tb.plan.k != tbKFit(avail) {
					t.Fatalf("%d columns open at avail %v, want %d", a.tb.plan.k, avail, tbKFit(avail))
				}
				k := 0
				for _, o := range open {
					if o {
						k++
					}
				}
				if k != a.tb.plan.k {
					t.Fatalf("%d columns drawn open, the plan opens %d", k, a.tb.plan.k)
				}
				// A column on the page is an open one at tbColMinW or a
				// rail at the plan's width.
				for i := range boxes {
					switch {
					case open[i]:
						if boxes[i].W < tbColMinW-0.6 {
							t.Errorf("column %d is %v wide, under the %d a column is read at", i, boxes[i].W, tbColMinW)
						}
						if w := boxes[i].W - 2*tbColPadX; w < tbCardMinW-0.6 {
							t.Errorf("column %d leaves its cards %v, under the %d a card is read at", i, w, tbCardMinW)
						}
					default:
						want := a.tb.plan.stripW
						if a.tb.plan.k == 0 {
							// No column is open, so the rails share the
							// page's spare width rather than leave a hole.
							want = (avail - 2*tbPadX - 3*tbColGap) / float32(tbNumCols)
						}
						if d := boxes[i].W - want; d > 0.6 || d < -0.6 {
							t.Errorf("rail %d is %v wide, want %v", i, boxes[i].W, want)
						}
						if boxes[i].W < tbFoldMinW-0.6 {
							t.Errorf("rail %d is %v wide, under its floor %d", i, boxes[i].W, tbFoldMinW)
						}
					}
				}
				// The four stand in one row, in their own order, a gap
				// apart, and the last of them is inside the page.
				for i := 1; i < tbNumCols; i++ {
					if d := boxes[i].X - (boxes[i-1].X + boxes[i-1].W) - tbColGap; d > 0.6 || d < -0.6 {
						t.Errorf("the gap between column %d and %d is %v, want %d", i-1, i,
							boxes[i].X-(boxes[i-1].X+boxes[i-1].W), tbColGap)
					}
					if b := boxes[i].Y - boxes[0].Y; b > 0.6 || b < -0.6 {
						t.Errorf("column %d starts at y=%v, column 0 at %v: the four are not one row", i, boxes[i].Y, boxes[0].Y)
					}
				}
				pageL := boxes[0].X - tbPadX
				pageR := pageL + avail
				if colsR := boxes[tbNumCols-1].X + boxes[tbNumCols-1].W + tbPadX; colsR > pageR+0.6 {
					t.Errorf("the columns end at %v, past the %v the page leaves them (window %d, panel %v)",
						colsR, pageR, winW, a.tb.paneW)
				}
				// No card is drawn under tbCardMinW, and no card is drawn at
				// all outside the page.
				for _, title := range []string{"Chat 0", "Chat 1", "Chat 2", "Chat 3"} {
					b := tbCardBox(tt, title)
					if b.W <= 0 {
						continue // its column is folded, or the card is in no column at all
					}
					if b.W < tbCardMinW-0.6 {
						t.Errorf("%s is a card %v wide, under the %d a card is read at", title, b.W, tbCardMinW)
					}
					if b.X+b.W > pageR+0.6 {
						t.Errorf("%s ends at %v, past the page's %v", title, b.X+b.W, pageR)
					}
				}
			})
		}
	}
}

// The panel gives way before the columns do: it narrows to its own floor
// and then to the four rails' floor, and only then folds a column.
func TestTbPaneGivesWayToTheColumns(t *testing.T) {
	// The narrowest page that still has a column open with the panel beside
	// it (tbFoldOneW): the page holds one column and three rails.
	a, tt := tbFitApp(t, 878, true) // pageW 612: the panel at its narrowest
	if d := a.tb.pageW - 612; d > 0.6 || d < -0.6 {
		t.Fatalf("pageW is %v at an 878 window, want 612", a.tb.pageW)
	}
	if w := a.tbPaneW(a.tb.pageW); w != tbPaneMinW {
		t.Fatalf("the panel is %v wide, want its narrowest %d", w, tbPaneMinW)
	}
	boxes, open := tbColBoxes(t, tt)
	k := 0
	for _, o := range open {
		if o {
			k++
		}
	}
	if k != 1 {
		t.Fatalf("%d columns open at avail %v, want 1", k, a.tb.pageW-a.tb.paneW)
	}
	// The open column is the one that answers itself (tbOpenOrder), and the
	// three beside it are rails of the plan's width: the four still take the
	// page the panel leaves them, to the DIP.
	if !open[tbColIndex(tbColNeeds)] {
		t.Errorf("the open column is %v, want the one that waits on you", open)
	}
	for i := range boxes {
		if open[i] {
			if boxes[i].W < tbColMinW-0.6 {
				t.Errorf("the open column is %v wide, under %d", boxes[i].W, tbColMinW)
			}
			continue
		}
		if d := boxes[i].W - a.tb.plan.stripW; d > 0.6 || d < -0.6 {
			t.Errorf("rail %d is %v wide, want %v", i, boxes[i].W, a.tb.plan.stripW)
		}
	}
	if colsW := boxes[tbNumCols-1].X + boxes[tbNumCols-1].W - boxes[0].X + 2*tbPadX; colsW > a.tb.pageW-a.tb.paneW+0.6 {
		t.Errorf("the four take %v of the %v the page leaves them", colsW, a.tb.pageW-a.tb.paneW)
	}
	// And below that page the panel keeps its own narrowest and the columns
	// fold to their rails: all four are still there, still to be clicked.
	a2, tt2 := tbFitApp(t, 700, true) // pageW 434, panel 260
	if w := a2.tbPaneW(a2.tb.pageW); w != tbPaneMinW {
		t.Fatalf("the panel is %v wide at pageW %v, want %d", w, a2.tb.pageW, tbPaneMinW)
	}
	boxes2, open2 := tbColBoxes(t, tt2)
	for i := range boxes2 {
		if open2[i] {
			t.Errorf("column %d is open at avail %v, want all four folded", i, a2.tb.pageW-a2.tb.paneW)
		}
		if boxes2[i].W < tbFoldMinW-0.6 {
			t.Errorf("rail %d is %v wide, under the %d a rail is clicked at", i, boxes2[i].W, tbFoldMinW)
		}
	}
	// The panel and the columns do not overlap: the panel is the page's own
	// right-hand width, and the last rail ends before it.
	pageL := boxes2[0].X - tbPadX
	if panel := pageL + a2.tb.pageW - a2.tb.paneW; boxes2[tbNumCols-1].X+boxes2[tbNumCols-1].W > panel+0.6 {
		t.Errorf("the rails end at %v, past the panel at %v", boxes2[tbNumCols-1].X+boxes2[tbNumCols-1].W, panel)
	}
}

// The panel's header at its narrowest: the title keeps tbPaneTitleMinW and
// the status chip gives way, rather than the title going to nothing.
func TestTbPaneHeaderAtItsNarrowest(t *testing.T) {
	a, tt := tbFitApp(t, 878, true) // pageW 612: the panel is 260, its narrowest
	a.msgPend.approvals = []api.ApprovalRequest{{RequestID: "r1", ThreadID: "c3"}}
	a.tbMarksChanged()
	a.sbTouch()
	tbFrames(tt)
	if w := a.tbPaneW(a.tb.pageW); w != tbPaneMinW {
		t.Fatalf("the panel is %v wide, want its narrowest %v", w, tbPaneMinW)
	}
	title, ok := tt.Find("Chat 3")
	if !ok {
		t.Fatalf("no title in the panel's header; texts: %q", tt.Texts())
	}
	// The narrowest of the boxes showing the title is the header's own (the
	// card beside it and the sidebar's row are others).
	for _, r := range tt.FindAll("Chat 3") {
		if r.W > 0 && r.W < title.W {
			title = r
		}
	}
	if title.W < tbPaneTitleMinW-0.6 {
		t.Errorf("the panel's title is %v wide, want at least %d", title.W, tbPaneTitleMinW)
	}
	chip, ok := tt.Find(i18n.T("threads.board.wait.approvals", "Approval · {{count}}", "count", 1))
	if !ok {
		t.Fatalf("no status chip; texts: %q", tt.Texts())
	}
	open, ok := tt.Find(i18n.T("threads.board.pane.openFull", "Open the full chat"))
	if !ok {
		t.Fatalf("no open-the-chat button; texts: %q", tt.Texts())
	}
	if chip.X+chip.W > open.X+0.6 {
		t.Errorf("the status chip ends at %v, past the first button at %v", chip.X+chip.W, open.X)
	}
}

// The waiting line fits a card at tbCardMinW: the words the card shows are
// no wider than the 125.25 of content a 150 card leaves (150, less the
// card's padding and border).
func TestTbWaitLineFitsItsColumn(t *testing.T) {
	old := i18n.Language()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(old) })
	const content = tbCardMinW - 2*11.375 - 2
	for _, s := range []string{
		i18n.T("threads.board.wait.approvals", "Approval · {{count}}", "count", 1),
		i18n.T("threads.board.wait.questions", "Answer · {{count}}", "count", 1),
	} {
		w := tbTextW(t, s)
		if w < 20 {
			t.Fatalf("%q measures %v: the measurement is not reading the text", s, w)
		}
		if w > content {
			t.Errorf("%q is %v wide, wider than the %v a column leaves it: the card would ellipsize it", s, w, content)
		}
	}
}

// tbTextW is how wide s is drawn at the waiting line's size: a text in a row
// with no room asked for is its own width.
func tbTextW(t *testing.T, s string) float32 {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s).FontSize(textXs).LineHeight(lhXs).FontWeight(500).NoWrap()
		})
	}, 400, 60)
	tt.Frame()
	r, ok := tt.Find(s)
	if !ok || r.W <= 0 {
		t.Fatalf("could not measure %q", s)
	}
	return r.W
}

// The columns are read again when the marks' version moves, and only then:
// two frames that changed nothing read them once, and every mark the board
// sorts by — unread, a pending approval or question, a failed reply, a turn
// that started, a compaction, an active subagent — bumps it where it is
// written. Each of those is a chat's column changing with no other counter
// to say so.
func TestTbColumnsMemo(t *testing.T) {
	a, tt := tbBoard(t, 6)
	tbFrames(tt)
	a.tb.cols.valid = false
	a.tb.cols.rebuilds = 0
	tt.Frame()
	tt.Frame()
	if n := a.tb.cols.rebuilds; n != 1 {
		t.Fatalf("two frames that changed nothing read the columns %d times, want 1", n)
	}
	step := func(n int, what, id, want string) {
		t.Helper()
		tt.Frame()
		if got := a.tb.cols.rebuilds; got != n {
			t.Fatalf("%s read the columns %d times, want %d", what, got, n)
		}
		if got := tbColOfCached(a, id); got != want {
			t.Fatalf("after %s, %s is in %q, want %q", what, id, got, want)
		}
	}
	// Unread, through the writer the chat's menu and the palette use.
	a.ux36SetUnread([]string{"c2"}, true)
	step(2, "an unread mark", "c2", tbColNeeds)
	// A pending approval: the watcher's list, replaced whole.
	a.msgPend.approvals = []api.ApprovalRequest{{RequestID: "r1", ThreadID: "c3"}}
	a.tbMarksChanged()
	step(3, "a pending approval", "c3", tbColNeeds)
	// A question waiting on the person.
	a.msgPend.questions = []api.QuestionRequest{{RequestID: "q1", ThreadID: "c1"}}
	a.tbMarksChanged()
	step(4, "a pending question", "c1", tbColNeeds)
	// A reply that failed, through generation_error's own writer.
	a.ux26OnError("c5")
	step(5, "a failed reply", "c5", tbColNeeds)
	// A turn that started.
	a.generating = map[string]bool{"c4": true}
	a.tbMarksChanged()
	step(6, "a running turn", "c4", tbColProg)
	// A compaction in flight.
	a.cvSetCompacting("c0", true)
	step(7, "a compaction", "c0", tbColProg)
	// An active subagent run.
	a.msgSubApplySnapshot([]string{"c0"})
	step(8, "an active subagent", "c0", tbColProg)
	// And nothing changes again.
	base := a.tb.cols.rebuilds
	tt.Frame()
	tt.Frame()
	if n := a.tb.cols.rebuilds; n != base {
		t.Fatalf("the columns were read %d more times with nothing changed", n-base)
	}
}

// A chat that stops running keeps its card in the running column for
// tbBusyHold, and the page is awake for the moment it ends: no earlier, and
// no later than the frame the board is asked for.
func TestTbColumnsBusyHoldWithMemo(t *testing.T) {
	a, tt := tbBoard(t, 2)
	a.generating = map[string]bool{"c0": true}
	a.tbMarksChanged()
	tbFrames(tt)
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("the running chat is in %q", col)
	}
	a.generating = nil
	a.tbMarksChanged()
	tt.Frame()
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("the chat left the running column at once (%q)", col)
	}
	// Just under the hold: still held, and the page has not been asked for.
	tt.Advance(tbBusyHold - 40*time.Millisecond)
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("the chat left the running column after %v, before the %v hold", tbBusyHold-40*time.Millisecond, tbBusyHold)
	}
	// Past it: the page was asked for by then, and the card has moved on.
	tt.Advance(40*time.Millisecond + 16*time.Millisecond)
	if col := tbColOfCached(a, "c0"); col == tbColProg {
		t.Fatal("the chat is still in the running column past the hold")
	}
	// The book is rebuilt with the columns: a chat that ran and then left
	// the board is not carried in it.
	if len(a.tb.busyHeld) != 0 {
		t.Fatalf("busyHeld still holds %v after the hold ran out", a.tb.busyHeld)
	}
	if len(a.tb.busySeen) != 0 {
		t.Fatalf("busySeen still holds %v with nothing running", a.tb.busySeen)
	}
}

// A chat that leaves the board takes its place in the running book with it:
// the book is as big as the board, not as big as the account.
func TestTbBusyBookFollowsTheRows(t *testing.T) {
	a, tt := tbBoard(t, 3)
	a.generating = map[string]bool{"c0": true, "c2": true}
	a.tbMarksChanged()
	tbFrames(tt)
	if !a.tb.busySeen["c0"] || !a.tb.busySeen["c2"] {
		t.Fatalf("busySeen %v, want the two running chats", a.tb.busySeen)
	}
	// c2 goes (archived): its place in the book goes with it.
	a.threads[2].Metadata = json.RawMessage(`{"gtdStatus":"archived"}`)
	a.sbTouch()
	a.tbMarksChanged()
	tbFrames(tt)
	if a.tb.busySeen["c2"] {
		t.Fatalf("busySeen %v still holds the chat the board no longer shows", a.tb.busySeen)
	}
	if len(a.tb.busySeen) != 1 || len(a.tb.busyHeld) != 0 {
		t.Fatalf("busySeen %v busyHeld %v, want one running chat and no holds", a.tb.busySeen, a.tb.busyHeld)
	}
}

// tbColOfCached is one chat's column as the board last read it, not a fresh
// read of the rules.
func tbColOfCached(a *App, id string) string {
	cols := a.tb.cols.cols
	for key, rows := range map[string][]int{
		tbColTodo: cols.todo, tbColProg: cols.prog, tbColNeeds: cols.needs, tbColDone: cols.done,
	} {
		for _, ti := range rows {
			if t := a.sbThread(ti); t != nil && t.ID == id {
				return key
			}
		}
	}
	return ""
}

// The waiting counts are one index, built once per marks version, not a walk
// of the pending lists per chat: a settled frame builds nothing, a new list
// builds it once, and an approval that changes thread in place — same length,
// same first element — is a change like any other.
func TestTbWaitsIndex(t *testing.T) {
	a, tt := tbBoard(t, 4)
	a.msgPend.approvals = []api.ApprovalRequest{
		{RequestID: "r1", ThreadID: "c0"}, {RequestID: "r2", ThreadID: "c0"}}
	a.msgPend.questions = []api.QuestionRequest{{RequestID: "q1", ThreadID: "c1"}}
	a.tbMarksChanged()
	tbFrames(tt)
	built := a.tb.waitBuilds
	if built == 0 {
		t.Fatal("no index was built")
	}
	if ap, q := a.tbWaitsSplit("c0"); ap != 2 || q != 0 {
		t.Fatalf("c0 waits on %d approvals and %d questions, want 2 and 0", ap, q)
	}
	if ap, q := a.tbWaitsSplit("c1"); ap != 0 || q != 1 {
		t.Fatalf("c1 waits on %d approvals and %d questions, want 0 and 1", ap, q)
	}
	if n := a.tbWaits("c0"); n != 2 {
		t.Fatalf("tbWaits(c0) = %d, want 2", n)
	}
	// A frame that changes nothing asks again and finds the index it has.
	tt.Frame()
	tt.Frame()
	if a.tb.waitBuilds != built {
		t.Fatalf("the index was built %d more times with the same lists", a.tb.waitBuilds-built)
	}
	// A new list: built again, once.
	a.msgPend.approvals = append(a.msgPend.approvals, api.ApprovalRequest{RequestID: "r3", ThreadID: "c1"})
	a.tbMarksChanged()
	tt.Frame()
	tt.Frame()
	if a.tb.waitBuilds != built+1 {
		t.Fatalf("a new list built the index %d times, want 1", a.tb.waitBuilds-built)
	}
	if ap, q := a.tbWaitsSplit("c1"); ap != 1 || q != 1 {
		t.Fatalf("c1 waits on %d approvals and %d questions, want 1 and 1", ap, q)
	}
	// The same list, one entry pointing at another chat: the index is built
	// again, and the chat it moved to is the one that waits.
	a.msgPend.approvals[1] = api.ApprovalRequest{RequestID: "r2", ThreadID: "c3"}
	a.tbMarksChanged()
	tt.Frame()
	tt.Frame()
	if a.tb.waitBuilds != built+2 {
		t.Fatalf("an approval that changed chat built the index %d times, want 1", a.tb.waitBuilds-built-1)
	}
	if ap, _ := a.tbWaitsSplit("c3"); ap != 1 {
		t.Fatalf("c3 waits on %d approvals, want 1", ap)
	}
	if ap, _ := a.tbWaitsSplit("c0"); ap != 1 {
		t.Fatalf("c0 waits on %d approvals, want 1", ap)
	}
}

// A card moves between columns with bd_page.go's transition, except where
// the move would be a lie: on the frame the columns themselves changed, and
// while the panel's divider is being dragged.
func TestTbCardMoveSkips(t *testing.T) {
	a, _ := tbApp(t, 2)
	// A column folded or opened this frame: no move, or the whole board
	// flies across the page.
	a.tb.foldKey, a.tb.foldKeyPrev = tbColNeeds, tbColNeeds+","+tbColProg
	attach := func() bool {
		var got bool
		tt := ui.NewTester(func(c *ui.Context) {
			b := ui.ButtonBase(c.Key("tb-card:c0")).FillWidth().Column().Children(func() {
				ui.Text(c, "Chat 0")
			})
			got = a.tbCardMove(b, "c0")
		}, 300, 200)
		tt.Frame()
		return got
	}
	if attach() {
		t.Fatal("a card took the board's move on the frame the columns changed")
	}
	// The panel's divider is being dragged: every card would fly with it.
	a.tb.foldKey, a.tb.foldKeyPrev = tbColNeeds, tbColNeeds
	a.tb.pane.resizing = true
	if attach() {
		t.Fatal("a card took the board's move while the panel was being resized")
	}
	a.tb.pane.resizing = false
	if !attach() {
		t.Fatal("a card took no move in a settled board")
	}
	if !a.tb.moved["c0"] {
		t.Fatal("the move is not recorded for the frame")
	}
}

// A card being dragged is carried by the pointer: it takes no move of its
// own, while the cards around it still do.
func TestTbCardMoveWhileDragging(t *testing.T) {
	a, tt := tbBoard(t, 3)
	tbFrames(tt)
	if !a.tb.moved["c0"] || !a.tb.moved["c1"] {
		t.Fatalf("the cards took no move on a settled board: %v", a.tb.moved)
	}
	card := tbFindBoard(tt, "Chat 1")
	head := tbFindBoard(tt, i18n.T("sidebar.gtd.done", "Done"))
	if card.W == 0 || head.W == 0 {
		t.Fatalf("no card or column to drag on; texts: %q", tt.Texts())
	}
	x, y := card.X+card.W/2, card.Y+card.H/2
	tt.Press(x, y)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	tt.Move(x+10, y+40)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if a.tb.moved["c1"] {
		t.Fatal("the dragged card took a move of its own")
	}
	if !a.tb.moved["c0"] {
		t.Fatal("the cards beside the dragged one took no move")
	}
	tt.Release(x+10, y+40)
	tbFrames(tt)
}
