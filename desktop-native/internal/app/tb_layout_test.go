package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The board's modes, as the geometry reads them.
//
// A card is measured as the box the tester finds for its title; the column
// it sits in is that box plus the column's own inset (tbColumn's Padding(0,
// 6, 6, 6)). tbColMinW is the column's floor: at the page's narrowest
// beside-mode the columns are 150 and the cards 138, and the words inside
// them are what the 113.25 of content width holds.
const tbColPadX = 6

func tbColW(card ui.Rect) float32 { return card.W + 2*tbColPadX }

// The mode is a function of the page's width and whether a chat is open in
// the panel, and of nothing else.
func TestTbLayoutModes(t *testing.T) {
	a, _ := tbApp(t, 2)
	for _, tc := range []struct {
		pageW float32
		sel   string
		want  tbLayout
	}{
		{0, "", tbLayoutStack}, {360, "", tbLayoutStack}, {559, "", tbLayoutStack}, {657, "", tbLayoutStack},
		{658, "", tbLayoutBoard}, {917, "", tbLayoutBoard}, {918, "", tbLayoutBoard}, {1200, "", tbLayoutBoard},
		{0, "c0", tbLayoutReplace}, {360, "c0", tbLayoutReplace}, {559, "c0", tbLayoutReplace},
		{657, "c0", tbLayoutReplace}, {658, "c0", tbLayoutReplace}, {917, "c0", tbLayoutReplace},
		{918, "c0", tbLayoutBeside}, {1200, "c0", tbLayoutBeside},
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
// is no card between tbColMinW and the stack: nothing is squeezed, and
// nothing is off the page.
func TestTbBoardInvariants(t *testing.T) {
	for _, winW := range []int{500, 600, 700, 760, 860, 928, 960, 1024, 1100, 1188, 1280, 1440, 1920} {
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
						if tbColW(b) < tbColMinW-0.6 {
							t.Errorf("column %d is %v wide, under the %d a column is read at (pageW %v, mode %d)",
								i, tbColW(b), tbColMinW, pageW, lay)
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
						t.Errorf("the columns end at %v, leaving %v of the page unused", colsR, pageR-colsR)
					}
				}
			})
		}
	}
}

// The boundary itself: one point of page width apart, the panel stands
// beside four readable columns, and then it takes the page.
func TestTbBoardBesideBoundary(t *testing.T) {
	// The page is the window less the sidebar and its gutter; the tests
	// measure it rather than trusting a number, so a change of the chrome
	// fails here rather than in the mode.
	a, tt := tbFitApp(t, 1184, true)
	if d := a.tb.pageW - tbColsBesideW; d > 0.5 || d < -0.5 {
		t.Fatalf("pageW is %v at a 1184 window, want the beside boundary %d", a.tb.pageW, tbColsBesideW)
	}
	if got := a.tbLayout(a.tb.pageW); got != tbLayoutBeside {
		t.Fatalf("mode %d at pageW %v, want beside", got, a.tb.pageW)
	}
	if w := a.tbPaneW(a.tb.pageW); w < tbPaneMinW {
		t.Fatalf("the panel is %v wide at the boundary, want at least %v", w, tbPaneMinW)
	}
	for i, b := range tbBoardCards(t, tt) {
		if tbColW(b) < tbColMinW-0.6 {
			t.Errorf("column %d is %v wide at the boundary, want at least %d", i, tbColW(b), tbColMinW)
		}
	}

	// One point narrower: the columns are not drawn, the panel has the page.
	a2, tt2 := tbFitApp(t, 1183, true)
	if d := a2.tb.pageW - (tbColsBesideW - 1); d > 0.5 || d < -0.5 {
		t.Fatalf("pageW is %v at a 1183 window, want %v", a2.tb.pageW, tbColsBesideW-1)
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

// The panel's header at its narrowest: the title keeps tbPaneTitleMinW and
// the status chip gives way, rather than the title going to nothing.
func TestTbPaneHeaderAtItsNarrowest(t *testing.T) {
	a, tt := tbFitApp(t, 1184, true) // pageW 918: the panel is 260, its narrowest
	a.msgPend.approvals = []api.ApprovalRequest{{RequestID: "r1", ThreadID: "c3"}}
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

// The waiting line fits a column at tbColMinW: the words the card shows are
// no wider than the 113.25 of content a 150 column leaves (150, less the
// column's 12 and the card's padding and border).
func TestTbWaitLineFitsItsColumn(t *testing.T) {
	old := i18n.Language()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(old) })
	const content = tbColMinW - 2*tbColPadX - 2*11.375 - 2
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

// The columns are read again only when something they are read from
// changed: two frames that changed nothing read them once, and a mark that
// bumps no counter at all — an unread mark, a pending approval, a turn that
// started — is such a change.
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
	// Unread: no counter moves for it.
	a.unread["c2"] = true
	tt.Frame()
	if n := a.tb.cols.rebuilds; n != 2 {
		t.Fatalf("an unread mark read the columns %d times, want 2", n)
	}
	if col := tbColOfCached(a, "c2"); col != tbColNeeds {
		t.Fatalf("the chat marked unread is in %q, want the waiting column", col)
	}
	// A pending approval: the watcher's list, no counter either.
	a.msgPend.approvals = []api.ApprovalRequest{{RequestID: "r1", ThreadID: "c3"}}
	tt.Frame()
	if n := a.tb.cols.rebuilds; n != 3 {
		t.Fatalf("a pending approval read the columns %d times, want 3", n)
	}
	if col := tbColOfCached(a, "c3"); col != tbColNeeds {
		t.Fatalf("the chat with an approval is in %q, want the waiting column", col)
	}
	// A turn that started.
	a.generating = map[string]bool{"c4": true}
	tt.Frame()
	if n := a.tb.cols.rebuilds; n != 4 {
		t.Fatalf("a running turn read the columns %d times, want 4", n)
	}
	if col := tbColOfCached(a, "c4"); col != tbColProg {
		t.Fatalf("the running chat is in %q, want the running column", col)
	}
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
	tbFrames(tt)
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("the running chat is in %q", col)
	}
	a.generating = nil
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

// The waiting counts are one index a frame, not a walk of the pending lists
// per chat: a settled frame builds nothing, and a new list builds it once.
func TestTbWaitsIndex(t *testing.T) {
	a, tt := tbBoard(t, 4)
	a.msgPend.approvals = []api.ApprovalRequest{
		{RequestID: "r1", ThreadID: "c0"}, {RequestID: "r2", ThreadID: "c0"}}
	a.msgPend.questions = []api.QuestionRequest{{RequestID: "q1", ThreadID: "c1"}}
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
	tt.Frame()
	tt.Frame()
	if a.tb.waitBuilds != built+1 {
		t.Fatalf("a new list built the index %d times, want 1", a.tb.waitBuilds-built)
	}
	if ap, q := a.tbWaitsSplit("c1"); ap != 1 || q != 1 {
		t.Fatalf("c1 waits on %d approvals and %d questions, want 1 and 1", ap, q)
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
