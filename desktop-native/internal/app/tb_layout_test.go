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

// The board's modes, as the geometry reads them.
//
// A card is measured as the box the tester finds for its title: that box is
// the card's own width, which is what the rule is about — a card is never
// narrower than tbCardMinW, and where four of them do not fit the page they
// are stacked instead (tbLayout). tbColMinW is that floor plus the column's
// inset (tbColumn's Padding(0, 6, 6, 6)).
const tbCardMinW = tbColMinW - 2*tbColPadX // 150

// The mode is a function of the page's width and whether a chat is open in
// the panel, and of nothing else.
func TestTbLayoutModes(t *testing.T) {
	a, _ := tbApp(t, 2)
	for _, tc := range []struct {
		pageW float32
		sel   string
		want  tbLayout
	}{
		{0, "", tbLayoutStack}, {360, "", tbLayoutStack}, {559, "", tbLayoutStack}, {705, "", tbLayoutStack},
		{706, "", tbLayoutBoard}, {965, "", tbLayoutBoard}, {966, "", tbLayoutBoard}, {1200, "", tbLayoutBoard},
		{0, "c0", tbLayoutReplace}, {360, "c0", tbLayoutReplace}, {559, "c0", tbLayoutReplace},
		{705, "c0", tbLayoutReplace}, {706, "c0", tbLayoutReplace}, {965, "c0", tbLayoutReplace},
		{966, "c0", tbLayoutBeside}, {1200, "c0", tbLayoutBeside},
	} {
		a.tb.sel = tc.sel
		if got := a.tbLayout(tc.pageW); got != tc.want {
			t.Errorf("tbLayout(%v, sel %q) = %d, want %d", tc.pageW, tc.sel, got, tc.want)
		}
	}
	// The two rules the table is made of, swept: the panel never stands
	// beside the columns under tbColsBesideW, and the columns are never
	// stacked where four of them fit.
	for pw := float32(0); pw <= 1600; pw += 1 {
		a.tb.sel = "c0"
		if a.tbLayout(pw) == tbLayoutBeside && pw < tbColsBesideW {
			t.Fatalf("beside at pageW %v", pw)
		}
		a.tb.sel = ""
		if a.tbLayout(pw) == tbLayoutStack && pw >= tbColsMinW {
			t.Fatalf("stacked at pageW %v, with room for four columns", pw)
		}
	}
}

// Every window width, with and without the panel: the board is always in one
// of the four modes, and the cards are where that mode says they are. There
// is no card narrower than tbCardMinW outside the stack: nothing is squeezed,
// and nothing is off the page.
func TestTbBoardInvariants(t *testing.T) {
	for _, winW := range []int{500, 600, 700, 760, 860, 928, 960, 971, 972, 1024, 1100, 1188, 1231, 1232, 1280, 1440, 1920} {
		for _, pane := range []bool{false, true} {
			name := fmt.Sprintf("%d", winW)
			if pane {
				name += "+pane"
			}
			t.Run(name, func(t *testing.T) {
				a, tt := tbFitApp(t, winW, pane)
				pageW := a.tb.pageW
				lay := a.tbLayout(pageW)
				switch lay {
				case tbLayoutReplace:
					// The panel took the page: no card is drawn at all, and
					// the strip carries the way back to the columns.
					for _, title := range []string{"Chat 0", "Chat 1", "Chat 2", "Chat 3"} {
						if b := tbCardBox(tt, title); b.W > 0 {
							t.Fatalf("%s has a card %v wide in replace mode (pageW %v)", title, b.W, pageW)
						}
					}
					if _, ok := tt.Find(i18n.T("threads.board.pane.back", "Board")); !ok {
						t.Fatalf("replace mode has no way back; texts: %q", tt.Texts())
					}
				case tbLayoutStack:
					boxes := tbBoardCards(t, tt)
					prev := float32(-1)
					for i, b := range boxes {
						if d := b.X - boxes[0].X; d > 0.6 || d < -0.6 {
							t.Errorf("section %d starts at x=%v, not at the stack's %v", i, b.X, boxes[0].X)
						}
						if b.Y <= prev {
							t.Errorf("section %d starts at y=%v, not under the one above it (y=%v)", i, b.Y, prev)
						}
						prev = b.Y
						if b.W > tbStackMaxW+0.6 || b.W < 300 {
							t.Errorf("section %d is %v wide, want a stacked section (300 to %d)", i, b.W, tbStackMaxW)
						}
					}
				default: // board, beside
					boxes := tbBoardCards(t, tt)
					for i, b := range boxes {
						if b.W < tbCardMinW-0.6 {
							t.Errorf("card %d is %v wide, under the %d a card is read at (pageW %v, mode %d)",
								i, b.W, tbCardMinW, pageW, lay)
						}
						if d := b.W - boxes[0].W; d > 0.6 || d < -0.6 {
							t.Errorf("column %d is %v wide, column 0 is %v: the columns are not equal", i, b.W, boxes[0].W)
						}
					}
					right := float32(0)
					for _, b := range boxes {
						right = max(right, b.X+b.W)
					}
					paneW := float32(0)
					if pane {
						paneW = a.tbPaneW(pageW)
					}
					pageR := float32(winW) - paneW
					colsR := right + tbColPadX + tbPadX
					if colsR > pageR+0.6 {
						t.Errorf("the columns end at %v, past the %v the page leaves them (window %d, panel %v)",
							colsR, pageR, winW, paneW)
					}
					if colsR < pageR-1 {
						t.Errorf("the columns end at %v, leaving %v of the page unused (mode %d)", colsR, pageR-colsR, lay)
					}
				}
			})
		}
	}
}

// The boundary itself: one point of page width apart, the panel stands
// beside four cards at their readable narrowest, and then it takes the page.
func TestTbBoardBesideBoundary(t *testing.T) {
	// The page is the window less the sidebar and its gutter; the tests
	// measure it rather than trusting a number, so a change of the chrome
	// fails here rather than in the mode.
	const winW = 1232 // pageW 966: tbColsBesideW
	a, tt := tbFitApp(t, winW, true)
	if d := a.tb.pageW - tbColsBesideW; d > 0.5 || d < -0.5 {
		t.Fatalf("pageW is %v at a %d window, want the beside boundary %d", a.tb.pageW, winW, tbColsBesideW)
	}
	if got := a.tbLayout(a.tb.pageW); got != tbLayoutBeside {
		t.Fatalf("mode %d at pageW %v, want beside", got, a.tb.pageW)
	}
	if w := a.tbPaneW(a.tb.pageW); w < tbPaneMinW {
		t.Fatalf("the panel is %v wide at the boundary, want at least %v", w, tbPaneMinW)
	}
	for i, b := range tbBoardCards(t, tt) {
		if b.W < tbCardMinW-0.6 {
			t.Errorf("card %d is %v wide at the boundary, want at least %d", i, b.W, tbCardMinW)
		}
	}

	// One point narrower: the columns are not drawn, the panel has the page.
	a2, tt2 := tbFitApp(t, winW-1, true)
	if d := a2.tb.pageW - (tbColsBesideW - 1); d > 0.5 || d < -0.5 {
		t.Fatalf("pageW is %v at a %d window, want %v", a2.tb.pageW, winW-1, tbColsBesideW-1)
	}
	if got := a2.tbLayout(a2.tb.pageW); got != tbLayoutReplace {
		t.Fatalf("mode %d one point under the boundary, want replace", got)
	}
	for _, title := range []string{"Chat 0", "Chat 1", "Chat 2", "Chat 3"} {
		if b := tbCardBox(tt2, title); b.W > 0 {
			t.Fatalf("%s still has a card %v wide under the boundary", title, b.W)
		}
	}
}

// The other boundary: the window at which four columns stand on their own
// (tbColsMinW) and one point under it, where they stack.
func TestTbBoardStackBoundary(t *testing.T) {
	const winW = 972 // pageW 706: tbColsMinW
	a, tt := tbFitApp(t, winW, false)
	if d := a.tb.pageW - tbColsMinW; d > 0.5 || d < -0.5 {
		t.Fatalf("pageW is %v at a %d window, want the columns' boundary %d", a.tb.pageW, winW, tbColsMinW)
	}
	if got := a.tbLayout(a.tb.pageW); got != tbLayoutBoard {
		t.Fatalf("mode %d at pageW %v, want the four columns", got, a.tb.pageW)
	}
	for i, b := range tbBoardCards(t, tt) {
		if b.W < tbCardMinW-0.6 {
			t.Errorf("card %d is %v wide at the boundary, want at least %d", i, b.W, tbCardMinW)
		}
	}
	// One point narrower: one section above the other, full width.
	a2, tt2 := tbFitApp(t, winW-1, false)
	if got := a2.tbLayout(a2.tb.pageW); got != tbLayoutStack {
		t.Fatalf("mode %d one point under the boundary, want the stack", got)
	}
	boxes := tbBoardCards(t, tt2)
	for i, b := range boxes {
		if i > 0 && b.Y <= boxes[i-1].Y {
			t.Errorf("section %d is not under the one above it", i)
		}
	}
}

// The panel's header at its narrowest: the title keeps tbPaneTitleMinW and
// the status chip gives way, rather than the title going to nothing.
func TestTbPaneHeaderAtItsNarrowest(t *testing.T) {
	a, tt := tbFitApp(t, 1232, true) // pageW 966: the panel is 260, its narrowest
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
// the move would be a lie: on the frame the layout mode changed, and while
// the panel's divider is being dragged.
func TestTbCardMoveSkips(t *testing.T) {
	a, _ := tbApp(t, 2)
	// The mode changed this frame: no move, or the whole board flies.
	a.tb.layout, a.tb.layoutPrev = tbLayoutStack, tbLayoutBoard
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
		t.Fatal("a card took the board's move on the frame the layout changed")
	}
	// The panel's divider is being dragged: every card would fly with it.
	a.tb.layout, a.tb.layoutPrev = tbLayoutBoard, tbLayoutBoard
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
