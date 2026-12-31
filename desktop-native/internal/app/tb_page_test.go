package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// tbApp is a window on the session board: one chat for each thing the board
// sorts by, in one project.
func tbApp(t *testing.T, n int) (*App, *ui.Tester) {
	t.Helper()
	old := cvLocalPath
	local := filepath.Join(t.TempDir(), "local.json")
	cvLocalPath = func() string { return local }
	cvLocal.mu.Lock()
	cvLocal.loaded, cvLocal.m = false, nil
	cvLocal.mu.Unlock()
	t.Cleanup(func() {
		cvLocalPath = old
		cvLocal.mu.Lock()
		cvLocal.loaded, cvLocal.m = false, nil
		cvLocal.mu.Unlock()
	})
	s := func(v string) *string { return &v }
	a, _ := liveApp()
	a.settingsTree = map[string]any{}
	a.hds.reg = herdr.NewRegistry("http://127.0.0.1:1", hdmRemote(), hdsPrefs{})
	a.sidebarMode = "simple"
	a.sb.projFilter = map[string]uint8{}
	a.sb.workspaces = []api.Workspace{{ID: "p1", Name: "Website"}}
	now := time.Now().UTC()
	a.threads = nil
	a.unread = map[string]bool{}
	a.msgPend = &msgPendState{}
	a.current = ""
	a.sidebarShown = true
	for i := 0; i < n; i++ {
		a.threads = append(a.threads, api.Thread{ID: fmt.Sprintf("c%d", i), Title: fmt.Sprintf("Chat %d", i),
			WorkspaceID: s("p1"), UpdatedAt: now.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339),
			Metadata: json.RawMessage(`{"gtdStatus":"inbox"}`)})
	}
	a.sbTouch()
	tt := ui.NewTester(a.View, 1440, 800)
	tt.SetScale(2)
	return a, tt
}

func tbFrames(tt *ui.Tester) {
	for i := 0; i < 30; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}

// tbBoard is a window already on the board.
func tbBoard(t *testing.T, n int) (*App, *ui.Tester) {
	t.Helper()
	a, tt := tbApp(t, n)
	a.navigate(tbRoute)
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("route %q, want %q", a.cvRoute(), tbRoute)
	}
	return a, tt
}

func tbIDs(a *App, rows []int) []string {
	out := []string{}
	for _, ti := range rows {
		if t := a.sbThread(ti); t != nil {
			out = append(out, t.ID)
		}
	}
	return out
}

// tbColOf is one chat's column on the board, as the board itself reads it.
func tbColOf(a *App, id string) string {
	t := a.threadByID(id)
	if t == nil {
		return ""
	}
	col, _ := a.tbClass(t, time.Now(), nil)
	return col
}

// The four columns, in the order the rules are read: a chat that runs is in
// progress, one that waits on the person waits on them, and the rest stand
// where their status puts them. Archived chats are not on the board at all.
func TestTbColumns(t *testing.T) {
	a, _ := tbBoard(t, 12)
	set := func(i int, st string) {
		a.threads[i].Metadata = json.RawMessage(`{"gtdStatus":"` + st + `"}`)
	}
	set(1, "todo")
	set(2, "in_progress")
	set(3, "done")
	set(4, "archived")
	set(6, "todo") // put in To do, then started: the card stays in progress
	set(7, "done") // put in Done, then started again
	// 5: inbox, running.
	a.generating = map[string]bool{"c0": true, "c5": true, "c6": true, "c7": true}
	// 8: an approval waiting. 9: a question. 10: a reply that failed.
	a.msgPend.approvals = []api.ApprovalRequest{{RequestID: "r1", ThreadID: "c8"}, {RequestID: "r2", ThreadID: "c8"}}
	a.msgPend.questions = []api.QuestionRequest{{RequestID: "q1", ThreadID: "c9"}}
	a.unread = map[string]bool{"c10": true}
	a.w8().failed = map[string]bool{"c10": true}
	// 11: unread and idle.
	a.unread["c11"] = true
	a.tbMarksChanged() // the writers of these marks bump it; the test writes them itself
	a.sbTouch()

	want := map[string]string{
		"c0":  tbColProg,  // running
		"c1":  tbColTodo,  // to do
		"c2":  tbColProg,  // put in progress by hand
		"c3":  tbColDone,  // done
		"c4":  "",         // archived: off the board
		"c5":  tbColProg,  // running, untriaged
		"c6":  tbColProg,  // running over a to-do
		"c7":  tbColProg,  // running over a done
		"c8":  tbColNeeds, // approvals
		"c9":  tbColNeeds, // a question
		"c10": tbColNeeds, // failed
		"c11": tbColNeeds, // unread, idle
	}
	for id, col := range want {
		if got := tbColOf(a, id); got != col {
			t.Errorf("%s is in %q, want %q", id, got, col)
		}
	}
	// Every chat is in exactly one column, and the archived one in none.
	cols := a.tbColumns(a.tbRows(), time.Now())
	seen := map[string]string{}
	for name, col := range map[string][]int{tbColTodo: cols.todo, tbColProg: cols.prog, tbColNeeds: cols.needs, tbColDone: cols.done} {
		for _, ti := range col {
			id := a.sbThread(ti).ID
			if was, dup := seen[id]; dup {
				t.Fatalf("%s is in both %s and %s", id, was, name)
			}
			seen[id] = name
		}
	}
	if len(seen) != 11 {
		t.Fatalf("%d chats on the board, want 11 of 12", len(seen))
	}
	if cols.archived != 1 {
		t.Fatalf("archived %d, want 1", cols.archived)
	}
	// Done is newest first: c3 was touched three minutes ago.
	for _, ti := range cols.done {
		if id := a.sbThread(ti).ID; id != "c3" {
			t.Fatalf("done holds %s, want only c3", id)
		}
	}
	// The person's own placement standing where a rule would not have put
	// the chat is what the card's chip says.
	if cols.manual["c6"] != true || cols.manual["c7"] != true {
		t.Fatalf("manual %v, want the to-do and the done under running chats", cols.manual)
	}
	if cols.manual["c0"] || cols.manual["c2"] || cols.manual["c5"] || cols.manual["c1"] {
		t.Fatalf("manual %v, want no chip on a chat a rule alone placed", cols.manual)
	}
}

// A chat that runs keeps its card in progress for tbBusyHold after its last
// busy frame, so a turn that ends and starts again inside that window does
// not throw the card out of the column and back in.
func TestTbBusyHold(t *testing.T) {
	a, _ := tbBoard(t, 2)
	now := time.Now()
	rows := a.tbRows()
	a.generating = map[string]bool{"c0": true}
	a.tbMarksChanged()
	a.tbColumns(rows, now)
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("running chat in %q", col)
	}
	a.generating = map[string]bool{}
	a.tbMarksChanged()
	a.tbColumns(rows, now)
	// Half the hold later the card is still there; past it, it has gone.
	a.tbColumns(rows, now.Add(tbBusyHold/2))
	if col := tbColOfCached(a, "c0"); col != tbColProg {
		t.Fatalf("held %q, want it still in progress", col)
	}
	a.tbColumns(rows, now.Add(tbBusyHold+time.Second))
	if col := tbColOfCached(a, "c0"); col == tbColProg {
		t.Fatal("still in progress past the hold")
	}
	// A chat that never ran is not held.
	a.tbColumns(rows, now.Add(tbBusyHold+time.Second))
	if col := tbColOfCached(a, "c1"); col == tbColProg {
		t.Fatalf("an idle chat is in %q", col)
	}
}

// The board is Alma's own page: not an agents path, so Herdr's sidebar never
// takes it over and the herdr side is off while it shows.
func TestTbRouteIsAlmasSide(t *testing.T) {
	if herdr.IsAgentsPath(tbRoute) {
		t.Fatalf("%q is under /agents: the herdr sidebar would take it", tbRoute)
	}
	if !hdsAlmaRoute(tbRoute) {
		t.Fatalf("%q is not an Alma route", tbRoute)
	}
	if got := gb1Path(tbRoute); got != tbRoute {
		t.Fatalf("pageview path %q", got)
	}
	a, _ := tbApp(t, 2)
	a.hds.lastAgents = "/agents/h/p"
	a.navigate(tbRoute)
	if a.hdsOn() {
		t.Fatal("the herdr side is on while the board shows")
	}
	// Back does not leave it: it is a route of its own.
	a.navigate("c0")
	a.goBack()
	if a.cvRoute() != tbRoute {
		t.Fatalf("back landed on %q, want the board", a.cvRoute())
	}
}

// The page draws its four columns with their counts, a click on a card opens
// it in the panel beside them (not another page), and the sidebar keeps its
// own list.
func TestTbPageRenders(t *testing.T) {
	a, tt := tbBoard(t, 5)
	a.generating = map[string]bool{"c0": true}
	a.unread = map[string]bool{"c1": true}
	a.tbMarksChanged()
	a.sbTouch()
	tbFrames(tt)
	for _, h := range []string{
		i18n.T("sidebar.gtd.todo", "To Do"),
		i18n.T("sidebar.gtd.inProgress", "In Progress"),
		i18n.T("sidebar.status.needsYou", "Waiting on you"),
		i18n.T("sidebar.gtd.done", "Done"),
	} {
		if _, ok := tt.Find(h); !ok {
			t.Fatalf("no %q column head; texts: %q", h, tt.Texts())
		}
	}
	if !tt.HasText("Chat 0") || !tt.HasText("Chat 4") {
		t.Fatalf("cards missing; texts: %q", tt.Texts())
	}
	// The sidebar keeps its own list beside the board: each chat is drawn
	// twice, in the list and on the board.
	cards := tt.FindAll("Chat 0")
	if len(cards) < 2 {
		t.Fatalf("Chat 0 drawn %d times, want the list and the board", len(cards))
	}
	card := cards[len(cards)-1] // the board is to the right of the sidebar
	tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
	tbFrames(tt)
	if a.tb.sel != "c0" {
		t.Fatalf("clicking a card opened %q, want c0 in the panel", a.tb.sel)
	}
	if a.cvRoute() != tbRoute || a.current != "" {
		t.Fatalf("the click navigated: route %q, current %q", a.cvRoute(), a.current)
	}
	if a.tb.pinnedID != "c0" || a.tb.pinnedCol != tbColProg {
		t.Fatalf("pinned %q in %q, want c0 in progress", a.tb.pinnedID, a.tb.pinnedCol)
	}
}

// A chat the panel holds stays in the column it opened in, even when reading
// it there takes away the reason it was in that column.
func TestTbPinnedHoldsColumn(t *testing.T) {
	a, _ := tbBoard(t, 3)
	a.unread = map[string]bool{"c1": true}
	a.sbTouch()
	if col := tbColOf(a, "c1"); col != tbColNeeds {
		t.Fatalf("unread idle chat in %q, want the waiting column", col)
	}
	a.tbPick("c1", tbColNeeds, false)
	a.rsRead("c1") // opened in the panel: read
	if col := tbColOf(a, "c1"); col != tbColNeeds {
		t.Fatalf("read in the panel, the card is in %q, want it held in waiting", col)
	}
	a.tbClosePane()
	if col := tbColOf(a, "c1"); col != tbColTodo {
		t.Fatalf("after the panel closed the card is in %q, want to do", col)
	}
}

// With no chats at all the board says so and offers a new one; a column with
// nothing in it says so in a line of its own.
func TestTbEmpty(t *testing.T) {
	a, tt := tbBoard(t, 0)
	tbFrames(tt)
	if _, ok := tt.Find(i18n.T("threads.board.empty.title", "No sessions yet")); !ok {
		t.Fatalf("no empty state; texts: %q", tt.Texts())
	}
	if _, ok := tt.Find(i18n.T("chat.newChat", "New Chat")); !ok {
		t.Fatalf("no New Chat button; texts: %q", tt.Texts())
	}
	if tt.HasText(i18n.T("sidebar.gtd.done", "Done")) {
		t.Fatal("four empty columns with no chats at all")
	}
	// One chat, untriaged: the other three columns say they are empty.
	a.threads = []api.Thread{{ID: "c0", Title: "Only chat", UpdatedAt: time.Now().UTC().Format(time.RFC3339)}}
	a.sbTouch()
	tbFrames(tt)
	for _, h := range []string{
		i18n.T("threads.board.empty.progress", "Nothing is running"),
		i18n.T("threads.board.empty.needs", "Nothing waits on you"),
		i18n.T("threads.board.empty.done", "Nothing finished yet"),
	} {
		if _, ok := tt.Find(h); !ok {
			t.Fatalf("no %q line; texts: %q", h, tt.Texts())
		}
	}
	if _, ok := tt.Find(i18n.T("threads.board.empty.todo", "Nothing to do")); ok {
		t.Fatal("the to-do column says it is empty with a chat in it")
	}
}

// The header's search narrows the board to the chats whose title holds it.
func TestTbSearch(t *testing.T) {
	a, tt := tbBoard(t, 4)
	a.threads[2].Title = "Deploy the website"
	a.sbTouch()
	tbFrames(tt)
	a.tb.search = "deploy"
	if got, want := fmt.Sprint(tbIDs(a, a.tbRows())), "[c2]"; got != want {
		t.Fatalf("search rows %s, want %s", got, want)
	}
	tbFrames(tt)
	// The sidebar keeps its own list; the board draws only what the search
	// keeps. A row is found twice: its own label and its text.
	if n := len(tt.FindAll("Chat 0")); n != 2 {
		t.Fatalf("a chat the search leaves out is drawn %d times, want only the sidebar's row", n)
	}
	if n := len(tt.FindAll("Deploy the website")); n != 4 {
		t.Fatalf("the chat the search keeps is drawn %d times, want the list and the board", n)
	}
	a.tb.search = ""
	if n := len(a.tbRows()); n != 4 {
		t.Fatalf("clearing the search left %d chats, want 4", n)
	}
}

// The Done column shows tbMaxDone cards and counts the rest in a line under
// them.
func TestTbDoneCap(t *testing.T) {
	a, tt := tbBoard(t, tbMaxDone+5)
	for i := range a.threads {
		a.threads[i].Metadata = json.RawMessage(`{"gtdStatus":"done"}`)
	}
	a.sbTouch()
	tbFrames(tt)
	more := i18n.T("threads.board.more", "{{count}} more · open the list", "count", 5)
	if _, ok := tt.Find(more); !ok {
		t.Fatalf("no %q line; texts: %q", more, tt.Texts())
	}
	// The five past the cap are not on the board: the list may still draw
	// them (it scrolls), the board may not. A row is found twice, its label
	// and its text.
	for i := tbMaxDone; i < tbMaxDone+5; i++ {
		if n := len(tt.FindAll(fmt.Sprintf("Chat %d", i))); n > 2 {
			t.Fatalf("Chat %d is on the board past the cap (%d times drawn)", i, n)
		}
	}
	if n := len(tt.FindAll("Chat 0")); n != 4 {
		t.Fatalf("Chat 0 drawn %d times, want the list and the board", n)
	}
}

// The button at the end of the sidebar's computer row switches between the
// list and the board, and says which way it goes.
func TestTbToggle(t *testing.T) {
	a, tt := tbApp(t, 3)
	tbFrames(tt)
	open := i18n.T("threads.board.open", "Open the session board")
	r, ok := tt.Find(open)
	if !ok {
		t.Fatalf("no board button in the sidebar; texts: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("the button went to %q, want %q", a.cvRoute(), tbRoute)
	}
	back := i18n.T("threads.board.back", "Back to the chat list")
	rb, ok := tt.Find(back)
	if !ok {
		t.Fatalf("the button does not offer the way back; texts: %q", tt.Texts())
	}
	if _, still := tt.Find(open); still {
		t.Fatal("the board button is still the one that opens the board")
	}
	if rb.X < r.X-1 {
		t.Fatalf("the button moved from %v to %v", r.X, rb.X)
	}
	tt.ClickAt(rb.X+rb.W/2, rb.Y+rb.H/2)
	tbFrames(tt)
	if a.cvRoute() != "" {
		t.Fatalf("the way back went to %q, want home", a.cvRoute())
	}
	// And from a chat, back to the chat the person came from.
	a.navigate("c1")
	tbFrames(tt)
	r, ok = tt.Find(open)
	if !ok {
		t.Fatalf("no board button beside a chat; texts: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("the button went to %q, want %q", a.cvRoute(), tbRoute)
	}
	rb, _ = tt.Find(back)
	tt.ClickAt(rb.X+rb.W/2, rb.Y+rb.H/2)
	tbFrames(tt)
	if a.current != "c1" {
		t.Fatalf("the way back opened %q, want the chat it came from", a.current)
	}
}

// The switch sits on the computer row every Alma sidebar mode draws: Simple,
// Projects, GTD and Smart. A mode without it is a mode where the board
// cannot be found (Discord: it was the Simple sidebar's alone, so it was
// missing in Projects, and the board looked unreachable).
func TestTbToggleInEverySidebarMode(t *testing.T) {
	open := i18n.T("threads.board.open", "Open the session board")
	for _, mode := range []string{"simple", "project", "gtd", "smart"} {
		t.Run(mode, func(t *testing.T) {
			a, tt := tbApp(t, 2)
			a.sidebarMode = mode
			a.sbTouch()
			tbFrames(tt)
			r, ok := tt.Find(open)
			if !ok {
				t.Fatalf("no board switch in the %s sidebar; texts: %q", mode, tt.Texts())
			}
			// On the row's end, on the sidebar's own right edge: not on top
			// of the computer picker.
			if r.X < a.sb.width/2 {
				t.Fatalf("the %s sidebar's switch is at x %v, not at the row's end (%v wide)", mode, r.X, a.sb.width)
			}
			if r.W > 28 || r.H > 28 || r.W <= 0 || r.H <= 0 {
				t.Fatalf("the %s sidebar's switch is %v×%v, want a 22pt ghost button", mode, r.W, r.H)
			}
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			tbFrames(tt)
			if a.cvRoute() != tbRoute {
				t.Fatalf("the %s sidebar's switch went to %q, want %q", mode, a.cvRoute(), tbRoute)
			}
			// The board is open and the sidebar keeps its own list, so the
			// way back is the same button, now showing the list.
			back := i18n.T("threads.board.back", "Back to the chat list")
			rb, ok := tt.Find(back)
			if !ok {
				t.Fatalf("the %s sidebar does not offer the way back; texts: %q", mode, tt.Texts())
			}
			tt.ClickAt(rb.X+rb.W/2, rb.Y+rb.H/2)
			tbFrames(tt)
			if a.cvRoute() != "" {
				t.Fatalf("the %s sidebar's way back went to %q, want home", mode, a.cvRoute())
			}
		})
	}
}

// The board is a page, so it is a command too: the way in from anywhere —
// a hidden sidebar, the herdr side, or the palette alone.
func TestTbPaletteAction(t *testing.T) {
	a, tt := tbApp(t, 2)
	tbFrames(tt)
	it := paletteActionByID("action:open-board")
	if it == nil {
		t.Fatal("no action:open-board in the command palette")
	}
	if it.labelKey != "threads.board.open" {
		t.Fatalf("the palette action is labelled %q, want the sidebar button's own name", it.labelKey)
	}
	if got := i18n.T(it.labelKey, it.label); got == "" || got == it.labelKey {
		t.Fatalf("the palette action's name is %q", got)
	}
	a.palRun(it.id, i18n.T(it.labelKey, it.label))
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("the palette action went to %q, want %q", a.cvRoute(), tbRoute)
	}
	// Run again from the board: it stays there instead of pushing a second
	// board onto the history.
	a.palRun(it.id, i18n.T(it.labelKey, it.label))
	tbFrames(tt)
	if a.cvRoute() != tbRoute {
		t.Fatalf("running the action on the board went to %q", a.cvRoute())
	}
}

// paletteActionByID is the palette's registered action with this id.
func paletteActionByID(id string) *paletteActionItem {
	for i := range paletteActions {
		if paletteActions[i].id == id {
			return &paletteActions[i]
		}
	}
	return nil
}

// tbCardBox is the box of a chat's card on the board: the widest of the
// boxes showing its title that are taller than a line — the card itself,
// not the title inside it, the sidebar's row (30 high) or the panel's own
// header.
func tbCardBox(tt *ui.Tester, title string) ui.Rect {
	var best ui.Rect
	for _, r := range tt.FindAll(title) {
		if r.H > 40 && r.W > best.W {
			best = r
		}
	}
	return best
}

// tbFitApp is a board with one chat in each column (to do, in progress,
// waiting on you, done) in a window winW wide, with the panel open on the
// waiting chat when pane.
func tbFitApp(t *testing.T, winW int, pane bool) (*App, *ui.Tester) {
	t.Helper()
	a, tt := tbApp(t, 4)
	tt.SetSize(winW, 800)
	a.threads[0].Metadata = json.RawMessage(`{"gtdStatus":"todo"}`)
	a.threads[1].Metadata = json.RawMessage(`{"gtdStatus":"in_progress"}`)
	a.threads[2].Metadata = json.RawMessage(`{"gtdStatus":"done"}`)
	a.unread = map[string]bool{"c3": true}
	a.tbMarksChanged()
	a.sbTouch()
	a.navigate(tbRoute)
	tbFrames(tt)
	if pane {
		a.tbPick("c3", tbColNeeds, false)
		tbFrames(tt)
	}
	return a, tt
}

// tbBoardCards is the four columns' cards, in the columns' order: to do,
// in progress, waiting on you, done.
func tbBoardCards(t *testing.T, tt *ui.Tester) []ui.Rect {
	t.Helper()
	out := make([]ui.Rect, 4)
	for i, title := range []string{"Chat 0", "Chat 1", "Chat 3", "Chat 2"} {
		out[i] = tbCardBox(tt, title)
		if out[i].W <= 0 || out[i].H <= 0 {
			t.Fatalf("no card for %s on the board; texts: %q", title, tt.Texts())
		}
	}
	return out
}

// The four columns share the page: four of them open, they are as wide as
// each other whatever they hold, and all four stay on screen — no column is
// pushed past the page to be scrolled to.
func TestTbColumnsFitPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		winW int
		pane bool
	}{
		{"1440 with the panel open", 1440, true},
		{"1440 alone", 1440, false},
		{"1920 alone", 1920, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := tbFitApp(t, tc.winW, tc.pane)
			if a.tb.plan.k != tbNumCols {
				t.Fatalf("%d columns open at pageW %v, want all four", a.tb.plan.k, a.tb.pageW)
			}
			boxes := tbBoardCards(t, tt)
			// Equal shares: the row hands every column the same width.
			for i, b := range boxes {
				if d := b.W - boxes[0].W; d > 0.6 || d < -0.6 {
					t.Errorf("column %d is %v wide, column 0 is %v: the columns are not equal", i, b.W, boxes[0].W)
				}
			}
			// The page's own edges: the first card sits inside the
			// column's padding and the page's; the page runs to the
			// window's right edge, less the panel.
			pageL := boxes[0].X - tbColPadX - tbPadX
			paneW := a.tb.paneW
			pageR := pageL + a.tb.pageW - paneW
			right := float32(0)
			for _, b := range boxes {
				right = max(right, b.X+b.W)
			}
			colsR := right + tbColPadX + tbPadX // the column's padding, then the page's
			if colsR > pageR+0.6 {
				t.Errorf("the columns end at %v, past the %v the page leaves them (window %d, panel %v): a column is off the page",
					colsR, pageR, tc.winW, paneW)
			}
			if colsR < pageR-1 {
				t.Errorf("the columns end at %v, leaving %v of the page unused", colsR, pageR-colsR)
			}
			if boxes[0].W < tbCardMinW-0.6 {
				t.Errorf("a card is only %v wide in a %d window, under the %d it is read at", boxes[0].W, tc.winW, tbCardMinW)
			}
		})
	}
}

// A column the page cannot hold open is folded to a rail: the four are
// still there, in a row, and a click on a rail opens that column — and,
// where only one column fits, folds the one that was open.
func TestTbFoldClickOpens(t *testing.T) {
	// 700 wide, no panel: pageW 434, room for one column (the one that
	// waits on you) and three rails.
	a, tt := tbFitApp(t, 700, false)
	if a.tb.plan.k != 1 {
		t.Fatalf("%d columns open at pageW %v, want 1", a.tb.plan.k, a.tb.pageW)
	}
	_, open := tbColBoxes(t, tt)
	if !open[tbColIndex(tbColNeeds)] {
		t.Fatalf("the open column is %v, want the one that waits on you", open)
	}
	title := tbColTitles()[tbColIndex(tbColDone)]
	rail, ok := tt.Find(tbRailLabel(title))
	if !ok || rail.W <= 0 {
		t.Fatalf("no %q rail; texts: %q", title, tt.Texts())
	}
	tt.ClickAt(rail.X+rail.W/2, rail.Y+rail.H/2)
	tbFrames(tt)
	if got, want := a.tb.plan.key, tbColDone; got != want {
		t.Fatalf("after clicking the rail the open columns are %q, want %q", got, want)
	}
	_, open = tbColBoxes(t, tt)
	if !open[tbColIndex(tbColDone)] || open[tbColIndex(tbColNeeds)] {
		t.Fatalf("after the click the open columns are %v: want Done open and the one before it folded", open)
	}
	// Its card is on the board now, and the column it left says nothing.
	if b := tbCardBox(tt, "Chat 2"); b.W < tbCardMinW-0.6 {
		t.Errorf("the Done card is %v wide, want a card on the board", b.W)
	}
	// Two columns open (500 wide, sidebar aside): the rail clicked is the
	// one that opens, and the board's own order fills the rest.
	b, tt2 := tbFitApp(t, 500, false)
	if b.tb.plan.k != 2 {
		t.Fatalf("%d columns open at pageW %v, want 2", b.tb.plan.k, b.tb.pageW)
	}
	todo := tbColTitles()[tbColIndex(tbColTodo)]
	r2, ok := tt2.Find(tbRailLabel(todo))
	if !ok || r2.W <= 0 {
		t.Fatalf("no %q rail; texts: %q", todo, tt2.Texts())
	}
	tt2.ClickAt(r2.X+r2.W/2, r2.Y+r2.H/2)
	tbFrames(tt2)
	if got, want := b.tb.plan.key, tbColTodo+","+tbColNeeds; got != want {
		t.Fatalf("after clicking the To do rail the open columns are %q, want %q", got, want)
	}
}

// A page with room for no column at all still holds the four rails, and a
// click on one gives the panel back so the column can open: the rails are
// the way in, never a dead end.
func TestTbFoldClickWithNoRoom(t *testing.T) {
	a, tt := tbFitApp(t, 700, true) // pageW 434, panel 260: four rails
	if a.tb.sel == "" {
		t.Fatal("the panel is not open")
	}
	if a.tb.plan.k != 0 {
		t.Fatalf("%d columns open at avail %v, want none", a.tb.plan.k, a.tb.pageW-a.tb.paneW)
	}
	title := tbColTitles()[tbColIndex(tbColTodo)]
	rail, ok := tt.Find(tbRailLabel(title))
	if !ok || rail.W <= 0 {
		t.Fatalf("no %q rail beside the panel; texts: %q", title, tt.Texts())
	}
	tt.ClickAt(rail.X+rail.W/2, rail.Y+rail.H/2)
	tbFrames(tt)
	if a.tb.sel != "" {
		t.Fatalf("the click left the panel open on %q", a.tb.sel)
	}
	if a.tb.plan.k != 1 || a.tb.plan.key != tbColTodo {
		t.Fatalf("after the click %d columns are open (%q), want To do alone", a.tb.plan.k, a.tb.plan.key)
	}
	_, open := tbColBoxes(t, tt)
	if !open[tbColIndex(tbColTodo)] {
		t.Fatalf("the open column is %v, want To do", open)
	}
}

// The columns the person opened are the board's own, kept across a widening
// and a narrowing, and across leaving the board and coming back — and
// written nowhere: another window starts from the board's own order.
func TestTbFoldOpenIsKept(t *testing.T) {
	a, tt := tbFitApp(t, 700, false) // pageW 434: one column open
	todo := tbColTitles()[tbColIndex(tbColTodo)]
	rail, ok := tt.Find(tbRailLabel(todo))
	if !ok || rail.W <= 0 {
		t.Fatalf("no %q rail; texts: %q", todo, tt.Texts())
	}
	tt.ClickAt(rail.X+rail.W/2, rail.Y+rail.H/2)
	tbFrames(tt)
	if got := a.tb.plan.key; got != tbColTodo {
		t.Fatalf("the open column is %q, want %q", got, tbColTodo)
	}
	// Wide enough for all four: everything opens.
	tt.SetSize(1440, 800)
	tbFrames(tt)
	if a.tb.plan.k != tbNumCols {
		t.Fatalf("%d columns open at pageW %v, want all four", a.tb.plan.k, a.tb.pageW)
	}
	// Narrow again: the column the person opened is the one that is open.
	tt.SetSize(700, 800)
	tbFrames(tt)
	if got := a.tb.plan.key; got != tbColTodo {
		t.Fatalf("narrow again, the open column is %q, want %q", got, tbColTodo)
	}
	// Off the board and back: the board keeps what was asked of it.
	a.navigate("")
	tbFrames(tt)
	a.navigate(tbRoute)
	tbFrames(tt)
	if got := a.tb.plan.key; got != tbColTodo {
		t.Fatalf("back on the board the open column is %q, want %q", got, tbColTodo)
	}
	// And another window knows nothing of it: the set is the window's own,
	// not the app's.
	b, _ := tbApp(t, 2)
	if len(b.tb.open) != 0 {
		t.Fatalf("a fresh window starts with %v asked for", b.tb.open)
	}
}
