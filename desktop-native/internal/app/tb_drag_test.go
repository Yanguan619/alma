package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// tbFindBoard is the rect of a text on the board: the rightmost of its
// matches, the sidebar's own row being to the left of the page.
func tbFindBoard(tt *ui.Tester, s string) ui.Rect {
	for _, r := range tt.FindAll(s) {
		if r.X > 270 {
			return r
		}
	}
	return ui.Rect{}
}

// tbDragCard drags the card titled title onto the column whose head reads
// head.
func tbDragCard(t *testing.T, tt *ui.Tester, title, head string) {
	t.Helper()
	from := tbFindBoard(tt, title)
	if from.W == 0 {
		t.Fatalf("no %q card on the board; texts: %q", title, tt.Texts())
	}
	to := tbFindBoard(tt, head)
	if to.W == 0 {
		t.Fatalf("no %q column; texts: %q", head, tt.Texts())
	}
	x, y := from.X+from.W/2, from.Y+from.H/2
	tx, ty := to.X+to.W/2, to.Y+to.H/2
	tt.Press(x, y)
	tt.Advance(16 * 1e6)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		tt.Move(x+(tx-x)*float32(i)/8, y+(ty-y)*float32(i)/8)
		tt.Advance(16 * 1e6)
		tt.Frame()
	}
	tt.Move(tx, ty)
	for i := 0; i < 4; i++ {
		tt.Advance(16 * 1e6)
		tt.Frame()
	}
	tt.Release(tx, ty)
	for i := 0; i < 10; i++ {
		tt.Advance(16 * 1e6)
		tt.Frame()
	}
}

func tbStatus(a *App, id string) string { return sbThreadMeta(a.threadByID(id)).GtdStatus }

func tbSetStatus(a *App, i int, st string) {
	a.threads[i].Metadata = json.RawMessage(`{"gtdStatus":"` + st + `"}`)
}

// A card dragged to another column writes that column's status, through the
// sidebar's own write.
func TestTbDropWritesStatus(t *testing.T) {
	a, tt := tbBoard(t, 3)
	tbSetStatus(a, 1, "todo")
	tbSetStatus(a, 2, "in_progress")
	a.sbTouch()
	tbFrames(tt)
	tbDragCard(t, tt, "Chat 1", i18n.T("sidebar.gtd.done", "Done"))
	if got := tbStatus(a, "c1"); got != "done" {
		t.Fatalf("dropped on Done, the chat is %q", got)
	}
	tbDragCard(t, tt, "Chat 2", i18n.T("sidebar.gtd.todo", "To Do"))
	if got := tbStatus(a, "c2"); got != "todo" {
		t.Fatalf("dropped on To Do, the chat is %q", got)
	}
	tbDragCard(t, tt, "Chat 1", i18n.T("sidebar.gtd.inProgress", "In Progress"))
	if got := tbStatus(a, "c1"); got != "in_progress" {
		t.Fatalf("dropped on In Progress, the chat is %q", got)
	}
}

// A chat that runs stays in progress whatever the person puts on it: the
// status is kept for later, and the card says who put it there.
func TestTbDropRunningCardKeepsProgress(t *testing.T) {
	a, tt := tbBoard(t, 2)
	a.generating = map[string]bool{"c0": true}
	a.tbMarksChanged()
	a.sbTouch()
	tbFrames(tt)
	if col := tbColOf(a, "c0"); col != tbColProg {
		t.Fatalf("the running chat is in %q", col)
	}
	tbDragCard(t, tt, "Chat 0", i18n.T("sidebar.gtd.todo", "To Do"))
	if got := tbStatus(a, "c0"); got != "todo" {
		t.Fatalf("the status is %q, want the drop kept as todo", got)
	}
	if col := tbColOf(a, "c0"); col != tbColProg {
		t.Fatalf("the card moved to %q, want it still in progress", col)
	}
	chip := i18n.T("threads.board.chip.before", "{{status}} · put there before",
		"status", i18n.T("sidebar.gtd.todo", "To Do"))
	if _, ok := tt.Find(chip); !ok {
		t.Fatalf("no %q chip on the card; texts: %q", chip, tt.Texts())
	}
	// The ✕ takes the placement back: the chat is untriaged again.
	a.tbUndoStatus("c0")
	if got := tbStatus(a, "c0"); got != "inbox" {
		t.Fatalf("undone to %q, want inbox", got)
	}
}

// The waiting column takes no drop: it fills by itself, and a drop there
// says so instead of writing anything.
func TestTbDropOnWaitingRefused(t *testing.T) {
	a, tt := tbBoard(t, 2)
	tbSetStatus(a, 1, "todo")
	a.sbTouch()
	tbFrames(tt)
	before := len(a.toasts)
	tbDragCard(t, tt, "Chat 1", i18n.T("sidebar.status.needsYou", "Waiting on you"))
	if got := tbStatus(a, "c1"); got != "todo" {
		t.Fatalf("the refused drop wrote %q", got)
	}
	if len(a.toasts) == before {
		t.Fatal("the refused drop said nothing")
	}
	if got := a.toasts[0].title; got != i18n.T("threads.board.toast.needs",
		"This column fills by itself with the chats that wait on you — answer or approve in the board and they leave") {
		t.Fatalf("the toast reads %q", got)
	}
}

// A card dropped on the column it is already in writes nothing.
func TestTbDropSameColumnWritesNothing(t *testing.T) {
	a, tt := tbBoard(t, 2)
	tbSetStatus(a, 1, "todo")
	a.sbTouch()
	tbFrames(tt)
	tbDragCard(t, tt, "Chat 1", i18n.T("sidebar.gtd.todo", "To Do"))
	if got := tbStatus(a, "c1"); got != "todo" {
		t.Fatalf("the status is %q", got)
	}
	if _, ok := tt.Find(i18n.T("threads.board.chip.mine", "{{status}} · put by you", "status", i18n.T("sidebar.gtd.todo", "To Do"))); ok {
		t.Fatal("a drop that changed nothing put a chip on the card")
	}
}

// The card the panel holds does not drag: the panel is working on it.
func TestTbDropHeldCardDoesNotDrag(t *testing.T) {
	a, tt := tbBoard(t, 2)
	tbSetStatus(a, 1, "todo")
	a.sbTouch()
	tbFrames(tt)
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	tbDragCard(t, tt, "Chat 1", i18n.T("sidebar.gtd.inProgress", "In Progress"))
	if got := tbStatus(a, "c1"); got != "todo" {
		t.Fatalf("the held card dragged: %q", got)
	}
}
