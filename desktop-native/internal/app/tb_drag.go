package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Dragging a card on the board. A column is the drop target — the board has
// no order of its own inside one (no thread carries a rank), so nothing is
// inserted between cards — and a drop writes the GTD status the column
// stands for, through the sidebar's own write (sbSetStatus), so the list
// and the board never disagree. The waiting column takes no drop: it fills
// by itself.

// tbDropOn makes el (a column) take a card dragged from the board. status is
// the column's status; the waiting column is refused with a word. bg is the
// column's own fill, deepened while a card is over it.
func (a *App) tbDropOn(el ui.Element, p *theme.Palette, status string, bg *ui.Color) {
	changes := func(d cvSplitDrag) bool {
		if d.ThreadID == "" {
			return false
		}
		t := a.threadByID(d.ThreadID)
		if t == nil {
			return false
		}
		if status == tbColNeeds {
			return true // the drop is answered with a word, not taken
		}
		// The card already carries this status: nothing to write, and the
		// column does not light up for it.
		return sbThreadMeta(t).GtdStatus != status
	}
	if d, ok := ui.Drop[cvSplitDrag](el); ok && changes(d) {
		a.tbDrop(d.ThreadID, status)
		return
	}
	if d, over := ui.DragOver[cvSplitDrag](el); over && changes(d) {
		if p.Dark {
			*bg = p.Foreground.Alpha(0.075)
		} else {
			*bg = p.Foreground.Alpha(0.055)
		}
	}
}

// tbDrop is a card dropped on the column of status.
func (a *App) tbDrop(id, status string) {
	t := a.threadByID(id)
	if t == nil {
		return
	}
	if status == tbColNeeds {
		a.showToast(i18n.T("threads.board.toast.needs",
			"This column fills by itself with the chats that wait on you — answer or approve in the board and they leave"))
		return
	}
	// A chat that runs stays in progress whatever the person puts on it: the
	// status is kept for when the turn ends, and the card says so.
	busy := a.sbBusy(id)
	a.sbSetStatus([]string{id}, status)
	if busy && status != tbColProg {
		if a.tb.flash == nil {
			a.tb.flash = map[string]time.Time{}
		}
		a.tb.flash[id] = time.Now()
	}
}

// tbUndoStatus takes the person's placement back: the chat is untriaged
// again, and the automatic rule holds it alone.
func (a *App) tbUndoStatus(id string) {
	a.sbSetStatus([]string{id}, "inbox")
}

// tbPick is a click on a card: it opens in the panel beside the columns,
// and a second click on the open card closes the panel. The chat stays in
// the column it was in while the panel holds it (a.tb.pinnedCol), so
// reading it there does not pull the card out from under the panel.
func (a *App) tbPick(id, col string, manual bool) {
	if a.tb.sel == id {
		a.tbClosePane()
		return
	}
	a.tb.sel = id
	a.tb.pinnedID, a.tb.pinnedCol, a.tb.pinnedManual = id, col, manual
	a.tb.readFor = ""
	if a.selectMode {
		a.sbLeaveSelect()
	}
}

// tbClosePane closes the panel and lets the card go back to its own column.
func (a *App) tbClosePane() {
	a.tb.sel = ""
	a.tb.pinnedID, a.tb.pinnedCol, a.tb.pinnedManual = "", "", false
	a.tb.readFor = ""
	a.tb.pane = tbPane{width: a.tb.pane.width}
}

// tbEscClose is Esc on the board: the panel closes, once the menu and the
// page's own layers have had their turn (shortcuts' order).
func (a *App) tbEscClose() bool {
	if a.cvRoute() != tbRoute || a.tb.sel == "" {
		return false
	}
	a.tbClosePane()
	return true
}
