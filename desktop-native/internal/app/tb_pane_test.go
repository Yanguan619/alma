package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// tbPaneApp is a board with two chats that have messages of their own, so
// the panel has something to show.
func tbPaneApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a, tt := tbBoard(t, 3)
	now := time.Now().UTC().Format(time.RFC3339)
	a.threads[0].Metadata = json.RawMessage(`{"gtdStatus":"inbox"}`)
	a.threads[1].Metadata = json.RawMessage(`{"gtdStatus":"todo"}`)
	a.threads[2].Metadata = json.RawMessage(`{"gtdStatus":"done"}`)
	a.threads[0].UpdatedAt, a.threads[1].UpdatedAt, a.threads[2].UpdatedAt = now, now, now
	for i, id := range []string{"c0", "c1", "c2"} {
		ts := a.state(id)
		ts.data = &api.ThreadWithMessages{Thread: a.threads[i], Messages: []api.Message{
			mustMsg(id+"-m1", "user", "hello from "+id, 0),
			mustMsg(id+"-m2", "assistant", "answer from "+id, 1),
		}}
	}
	a.sbTouch()
	tbFrames(tt)
	return a, tt
}

// A card's click opens its chat in the panel: the conversation is built
// there, the sidebar and the dock beside it still see no chat open, and the
// chat is marked read once.
func TestTbPaneOpensChat(t *testing.T) {
	a, tt := tbPaneApp(t)
	a.unread = map[string]bool{"c0": true}
	a.tbMarksChanged()
	a.sbTouch()
	tbFrames(tt)
	a.tbPick("c0", tbColProg, false)
	tbFrames(tt)
	if a.tb.sel != "c0" {
		t.Fatalf("the panel shows %q", a.tb.sel)
	}
	if !tt.HasText("hello from c0") || !tt.HasText("answer from c0") {
		t.Fatalf("the panel drew no conversation; texts: %q", tt.Texts())
	}
	// The panel put a.current back before the frame went on: the sidebar
	// and the dock beside it saw no chat open.
	if a.current != "" {
		t.Fatalf("a.current is %q after the frame, want no chat open", a.current)
	}
	if a.cvRoute() != tbRoute {
		t.Fatalf("route %q, want the board", a.cvRoute())
	}
	// Opened is read.
	if a.unread["c0"] {
		t.Fatal("opening the chat in the panel left it unread")
	}
	if a.tb.readFor != "c0" {
		t.Fatalf("readFor %q", a.tb.readFor)
	}
	// The other chats' messages are not drawn: one conversation at a time.
	if tt.HasText("hello from c1") {
		t.Fatal("another chat's conversation is in the panel")
	}
}

// Another card's click switches the panel to that chat, and its own
// conversation.
func TestTbPaneSwitchesChat(t *testing.T) {
	a, tt := tbPaneApp(t)
	a.tbPick("c0", tbColProg, false)
	tbFrames(tt)
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	if a.tb.sel != "c1" {
		t.Fatalf("the panel shows %q", a.tb.sel)
	}
	if !tt.HasText("hello from c1") {
		t.Fatalf("the panel did not switch; texts: %q", tt.Texts())
	}
	if tt.HasText("hello from c0") {
		t.Fatal("the first chat is still drawn")
	}
	// The chat the panel left goes back to its own column: it was held in
	// progress while the panel held it, and it is untriaged.
	if col := tbColOf(a, "c0"); col != tbColTodo {
		t.Fatalf("the chat the panel left is in %q", col)
	}
	if a.tb.pinnedID != "c1" || a.tb.pinnedCol != tbColTodo {
		t.Fatalf("pinned %q in %q, want c1 in to do", a.tb.pinnedID, a.tb.pinnedCol)
	}
}

// A second click on the open card closes the panel, and Esc closes it too.
func TestTbPaneCloses(t *testing.T) {
	a, tt := tbPaneApp(t)
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	a.tbPick("c1", tbColTodo, false) // the same card again
	tbFrames(tt)
	if a.tb.sel != "" {
		t.Fatalf("the panel is still open on %q", a.tb.sel)
	}
	if tt.HasText("hello from c1") {
		t.Fatal("the closed panel still draws its conversation")
	}
	// Esc.
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	if !a.tbEscClose() {
		t.Fatal("Esc did not close the panel")
	}
	if a.tb.sel != "" || a.tb.pinnedID != "" {
		t.Fatalf("after Esc: sel %q, pinned %q", a.tb.sel, a.tb.pinnedID)
	}
	if a.tbEscClose() {
		t.Fatal("Esc closed a panel that was not open")
	}
	// The ✕ in the panel's header.
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	close := i18n.T("threads.board.pane.close", "Close")
	r, ok := tt.Find(close)
	if !ok {
		t.Fatalf("no %q button; texts: %q", close, tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tbFrames(tt)
	if a.tb.sel != "" {
		t.Fatalf("the ✕ left the panel open on %q", a.tb.sel)
	}
}

// The one way out of the board into the chat itself is the panel's own
// button: it navigates, and the board is where Back returns to.
func TestTbPaneOpensFullChat(t *testing.T) {
	a, tt := tbPaneApp(t)
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	open := i18n.T("threads.board.pane.openFull", "Open the full chat")
	r, ok := tt.Find(open)
	if !ok {
		t.Fatalf("no %q button; texts: %q", open, tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tbFrames(tt)
	if a.current != "c1" {
		t.Fatalf("the button opened %q, want the chat itself", a.current)
	}
	if a.cvRoute() != "c1" {
		t.Fatalf("route %q, want the chat", a.cvRoute())
	}
	a.goBack()
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("Back landed on %q, want the board", a.cvRoute())
	}
}

// A click on the board's own ground closes the panel; a click on a card
// does not.
func TestTbPaneBlankClickCloses(t *testing.T) {
	a, tt := tbPaneApp(t)
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	// The to-do column's own ground, under its cards: the board's ground.
	head := tbFindBoard(tt, i18n.T("sidebar.gtd.todo", "To Do"))
	if head.W == 0 {
		t.Skip("the to-do column is not on screen beside the panel")
	}
	tt.ClickAt(head.X+head.W/2, head.Y+400)
	tbFrames(tt)
	if a.tb.sel != "" {
		t.Fatalf("a click on the board's ground left the panel open on %q", a.tb.sel)
	}
	// And a click on a card still opens it.
	a.tbPick("c1", tbColTodo, false)
	tbFrames(tt)
	card := tbFindBoard(tt, "Chat 0")
	tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
	tbFrames(tt)
	if a.tb.sel != "c0" {
		t.Fatalf("a click on a card left the panel on %q", a.tb.sel)
	}
}

// The panel's own width is remembered, between its narrowest and what
// leaves the columns room for one open column with a rail beside it; and it
// never takes the width the four rails need, however wide it was saved.
func TestTbPaneWidth(t *testing.T) {
	a, _ := tbPaneApp(t)
	if got := a.tbPaneW(1440); got != tbPaneDefaultW {
		t.Fatalf("the panel is %v wide, want %v", got, tbPaneDefaultW)
	}
	artPrefSet(tbPaneKey, 500.0)
	a.tb.pane.width = 0
	if got := a.tbPaneW(1440); got != 500 {
		t.Fatalf("the saved width reads %v, want 500", got)
	}
	// A page wide enough for one open column and three rails (tbFoldOneW)
	// gives the panel everything it asks for; a narrower one gives it what
	// is left over, down to its own narrowest.
	artPrefSet(tbPaneKey, 800.0)
	a.tb.pane.width = 0
	if got := a.tbPaneW(tbFoldOneW + 400); got != 400 {
		t.Fatalf("beside tbFoldOneW the panel is %v, want 400", got)
	}
	if got, want := a.tbPaneW(tbFoldOneW+tbPaneMinW), float32(tbPaneMinW); got != want {
		t.Fatalf("the panel is %v wide at its own boundary, want %v", got, want)
	}
	// Under that the panel keeps its own narrowest — the columns fold to
	// their rails rather than the panel go under tbPaneMinW.
	if got, want := a.tbPaneW(tbFoldOneW+120), float32(tbPaneMinW); got != want {
		t.Fatalf("the panel is %v wide on a %v page, want its narrowest %v", got, tbFoldOneW+120, want)
	}
	// Under that the panel keeps its own narrowest and the columns fold to
	// their rails: the rails' floor (tbFoldFloorW) comes before the panel's
	// width, so the panel is what gives way.
	if got, want := a.tbPaneW(tbFoldOneW+tbPaneMinW-1), float32(tbPaneMinW); got != want {
		t.Fatalf("the panel is %v wide, want its narrowest %v", got, want)
	}
	if got, want := a.tbPaneW(tbFoldFloorW+tbPaneMinW), float32(tbPaneMinW); got != want {
		t.Fatalf("the panel is %v wide with the rails at their floor, want %v", got, want)
	}
	if got, want := a.tbPaneW(tbFoldFloorW+120), float32(120); got != want {
		t.Fatalf("the panel is %v wide and the rails are left %v, want %v", got, tbFoldFloorW, want)
	}
	if got, want := a.tbPaneW(300), float32(130); got != want {
		t.Fatalf("the panel is %v wide on a 300 page, want the rails' floor 170 left to them", got)
	}
}
