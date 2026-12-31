package app

import (
	"slices"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The board's columns are its own reading of each chat: one place
// (tbClass) that says which column a chat is in and whether the person put
// it there. The sidebar's GTD list and this share the statuses and the
// running/needs-you facts, so a chat that reads "In progress" in the list is
// in progress here.

// tbCols are the board's four columns, as indices into a.threads, the chats
// the person put where a rule would not have (the chip on the card), and
// how many chats are archived (off the board, counted in the header).
type tbCols struct {
	todo, prog, needs, done []int
	manual                  map[string]bool
	archived                int
}

// tbLeads is what tbClass reads of the Lead links: the maps sbGtdBuild
// builds for the statuses, built once for a board.
type tbLeads struct {
	active  map[string]bool
	parents map[string]string
	byID    map[string]*api.Thread
	memo    map[string]string
}

// tbLeadsFor builds the Lead maps for rows (nil: every visible chat).
func (a *App) tbLeadsFor(rows []int) *tbLeads {
	if rows == nil {
		rows = a.sbVisible()
	}
	lc := &tbLeads{
		active:  a.sbGtdActiveLeads(),
		parents: a.sbLeadParentMap(),
		byID:    make(map[string]*api.Thread, len(rows)),
		memo:    make(map[string]string, len(rows)),
	}
	for _, ti := range rows {
		if ti >= 0 && ti < len(a.threads) {
			t := &a.threads[ti]
			lc.byID[t.ID] = t
		}
	}
	return lc
}

// tbColsKey is what the columns are read from. Every field is O(1) to read:
// the sidebar's own visible-list key, the statuses' revision, the settings
// and the Lead links, the search, the chat the panel holds, and the version
// the marks carry (tbMarksChanged) — running, waiting, unread, failed.
type tbColsKey struct {
	vis      sbVisKey
	gtdRev   int
	settings int
	leadVer  int
	search   string
	pinID    string
	pinCol   string
	pinMan   bool
	marks    int
	n        int
}

// tbColsCache is the columns of the last read, when they must be read again
// (hold: a chat that just stopped running keeps its card in progress for
// tbBusyHold, and nothing else changes in that time), and how many times
// they have been read — the last for the tests.
type tbColsCache struct {
	valid    bool
	key      tbColsKey
	cols     tbCols
	rebuilds int
	hold     time.Time
}

// tbColsKeyNow is the key the columns are read under: a struct of counters
// and pointers, none of which walks the chats. The per-chat facts (running,
// waiting, unread, failed) are in it as their writers' version
// (tbMarksChanged), so a frame that changes nothing pays nothing.
func (a *App) tbColsKeyNow(rows []int) tbColsKey {
	return tbColsKey{
		vis: a.sbVisKeyNow(), gtdRev: a.sb.gtdRev, settings: a.sb.settingsVer,
		leadVer: a.leadHub().allVer, search: a.tb.search,
		pinID: a.tb.pinnedID, pinCol: a.tb.pinnedCol, pinMan: a.tb.pinnedManual,
		marks: a.tb.marksVer, n: len(rows),
	}
}

// tbColumns sorts the chats into the board's four columns and counts the
// archived ones. A chat lands in exactly one column; Done is newest first.
//
// The columns are read again only when tbColsKeyNow says something they are
// read from changed — which includes every mark the chats carry, through the
// version their writers bump (tbMarksChanged). A held card keeps the columns
// as they were until tbBusyHold runs out; tbPage wakes the page for it
// (c.After).
func (a *App) tbColumns(rows []int, now time.Time) tbCols {
	cc := &a.tb.cols
	k := a.tbColsKeyNow(rows)
	if cc.valid && cc.key == k && (cc.hold.IsZero() || now.Before(cc.hold)) {
		return cc.cols
	}
	out := tbCols{manual: map[string]bool{}}
	lc := a.tbLeadsFor(rows)
	a.tbBusyBook(rows, now)
	hold := time.Time{}
	for _, ti := range rows {
		t := a.sbThread(ti)
		if t == nil {
			continue
		}
		col, manual := a.tbClass(t, now, lc)
		if manual {
			out.manual[t.ID] = true
		}
		switch col {
		case tbColTodo:
			out.todo = append(out.todo, ti)
		case tbColProg:
			out.prog = append(out.prog, ti)
		case tbColNeeds:
			out.needs = append(out.needs, ti)
		case tbColDone:
			out.done = append(out.done, ti)
		}
	}
	// A chat that has stopped but is still held in progress says when the
	// hold ends; the columns must be read again by then.
	for _, until := range a.tb.busyHeld {
		if until.After(now) && (hold.IsZero() || until.Before(hold)) {
			hold = until
		}
	}
	slices.SortStableFunc(out.done, func(x, y int) int {
		tx, ty := a.sbThread(x), a.sbThread(y)
		if tx == nil || ty == nil {
			return 0
		}
		return sbParseTime(ty.UpdatedAt).Compare(sbParseTime(tx.UpdatedAt))
	})
	// Archived chats are off the board; the header counts them, and the
	// count does not depend on the search (a hidden chat is not one the
	// person is looking for).
	for i := range a.threads {
		t := &a.threads[i]
		if a.goneThreads[t.ID] || hiddenFromThreadList(*t) || a.sb.mo.smoked[t.ID] {
			continue
		}
		if sbThreadMeta(t).GtdStatus == "archived" {
			out.archived++
		}
	}
	cc.valid, cc.key, cc.cols, cc.hold = true, k, out, hold
	cc.rebuilds++
	return out
}

// tbColOfStatus is the column a GTD status puts a chat in. Untriaged (inbox)
// sits in To do, marked as unsorted; archived is off the board.
func tbColOfStatus(st string) string {
	switch st {
	case "inbox", "todo":
		return tbColTodo
	case "in_progress":
		return tbColProg
	case "done":
		return tbColDone
	}
	return "" // archived, or a status this build does not know
}

// tbClass sorts one chat into a column, the first rule that holds winning:
//
//  1. a chat that runs is in progress, whatever the person put on it: the
//     fact of it running comes first (tbBusy keeps it there a moment past
//     the last busy frame);
//  2. one that waits on the person — a tool approval or a question, a reply
//     that failed, a reply not read yet — waits on them;
//  3. the status the person put on it, or the one it settled to.
//
// manual reports the person's own placement standing where an automatic
// rule would not have put the chat: the chip and its undo on the card.
func (a *App) tbClass(t *api.Thread, now time.Time, lc *tbLeads) (col string, manual bool) {
	if t == nil {
		return "", false
	}
	id := t.ID
	// The panel holds the chat it shows in the column it opened in.
	if a.tb.pinnedID == id && a.tb.pinnedCol != "" {
		return a.tb.pinnedCol, a.tb.pinnedManual
	}
	if lc == nil {
		lc = a.tbLeadsFor(nil)
	}
	st, _ := a.sbGtdEffectiveStatus(t, lc.active, lc.parents, lc.byID, lc.memo)
	if st == "archived" {
		return "", false
	}
	raw := sbThreadMeta(t).GtdStatus
	mine := tbColOfStatus(raw)
	if a.tbBusy(id, now) {
		return tbColProg, mine != "" && raw != "inbox" && mine != tbColProg
	}
	if a.tbWaits(id) > 0 || a.ux26Failed(id) || a.threadUnread(id) {
		return tbColNeeds, mine != "" && raw != "inbox" && mine != tbColNeeds
	}
	if col = tbColOfStatus(st); col == "" {
		col = tbColTodo
	}
	return col, false
}

// tbBusyBook rebuilds the running hold for the chats the board has: one that
// runs is seen, one seen running that has stopped holds its card in progress
// for tbBusyHold from now, and one still inside its hold keeps it. The book
// is built from the rows each time, so a chat the board no longer shows is
// not carried in it.
func (a *App) tbBusyBook(rows []int, now time.Time) {
	seen := make(map[string]bool, len(rows))
	held := map[string]time.Time{}
	for _, ti := range rows {
		t := a.sbThread(ti)
		if t == nil {
			continue
		}
		id := t.ID
		switch {
		case a.sbBusy(id):
			seen[id] = true
		case a.tb.busySeen[id]:
			held[id] = now.Add(tbBusyHold) // it stopped since the last read
		default:
			if until, ok := a.tb.busyHeld[id]; ok && now.Before(until) {
				held[id] = until
			}
		}
	}
	a.tb.busySeen, a.tb.busyHeld = seen, held
}

// tbBusy is sbBusy with a hold: a chat that just stopped keeps its card in
// progress for tbBusyHold (400ms), so a compaction or a turn that ends and
// starts again inside that window does not throw the card out of the column
// and back in.
//
// The hold is read from the book tbColumns rebuilt for this read of the
// columns; a frame that reads them from its cache asks nothing of it.
func (a *App) tbBusy(id string, now time.Time) bool {
	if a.sbBusy(id) {
		return true
	}
	until, ok := a.tb.busyHeld[id]
	return ok && now.Before(until)
}

// tbColDefs are the columns in their order: to do, in progress, waiting on
// the person, done.
func (a *App) tbColDefs(cols *tbCols) []tbCol {
	return []tbCol{
		{key: tbColTodo, title: i18n.T("sidebar.gtd.todo", "To Do"), drop: tbColTodo,
			tip:   i18n.T("threads.board.colTip.todo", "Drop a chat here to plan it; a chat that runs stays in progress"),
			empty: i18n.T("threads.board.empty.todo", "Nothing to do"), rows: cols.todo},
		{key: tbColProg, title: i18n.T("sidebar.gtd.inProgress", "In Progress"), drop: tbColProg, spin: true,
			tip:   i18n.T("threads.board.colTip.progress", "Chats that are running come here by themselves; you can drop one here too"),
			empty: i18n.T("threads.board.empty.progress", "Nothing is running"), rows: cols.prog},
		{key: tbColNeeds, title: i18n.T("sidebar.status.needsYou", "Waiting on you"), drop: tbColNeeds, dot: true,
			tip:   i18n.T("threads.board.colTip.needs", "Chats that wait on you come here by themselves; answer in the board and they leave"),
			empty: i18n.T("threads.board.empty.needs", "Nothing waits on you"), rows: cols.needs},
		{key: tbColDone, title: i18n.T("sidebar.gtd.done", "Done"), drop: tbColDone,
			tip:   i18n.T("threads.board.colTip.done", "Drop a chat here when it is finished"),
			empty: i18n.T("threads.board.empty.done", "Nothing finished yet"), rows: cols.done},
	}
}

// tbColIndex is the column's index in tbColDefs' order.
func tbColIndex(key string) int {
	for i, k := range []string{tbColTodo, tbColProg, tbColNeeds, tbColDone} {
		if k == key {
			return i
		}
	}
	return -1
}
