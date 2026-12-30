package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The session board is the chat list laid out in the window's main area:
// every chat of the sidebar as a card, in four columns by what each chat is
// doing — to do, in progress, waiting on the person, done. The columns
// follow the chats by themselves (a running chat is in progress, one that
// waits on you waits on you) and the person can put a card where they want
// it; the card says which of the two put it there. A card opens its
// conversation beside the columns, so a chat that waits on an approval or a
// question is answered without leaving the board.
//
// This is not Boards (bd_page.go, /agents/boards): those are cards a person
// plans work on, on a computer's agents. This is Alma's own thread list, and
// its route sits on Alma's side so the herdr sidebar never takes it over.
const tbRoute = "/board"

// The board's columns. Their keys are the GTD statuses' own where a column
// is one (sidebar_gtd.go), so a drop is that status and nothing else; the
// waiting column has no status to write: it fills by itself.
const (
	tbColTodo  = "todo"
	tbColProg  = "in_progress"
	tbColNeeds = "needs"
	tbColDone  = "done"
)

const (
	// tbColMinW is a column's readable narrowest. The four columns never
	// overflow the page — they share its width and shrink past this when
	// they must — but the panel beside them gives way until the four hold
	// it (tbColsMinW), so a window with room for four readable columns
	// keeps them readable.
	tbColMinW  = 150
	tbColGap   = 10
	tbPadX     = 14
	tbCardGap  = 6
	tbHeadH    = 39   // the page's strip, as bdHeader's
	tbColHeadH = 34   // a column's title row
	tbStackW   = 560  // narrower than this, one column of sections
	tbMaxDone  = 40   // cards in Done before the rest is one line
	tbBusyHold = 400 * time.Millisecond
	tbFlash    = 300 * time.Millisecond // a dropped card's own light, when the drop kept it elsewhere

	// tbSwitchRowH is the room the sidebar gives the switch's row, under
	// the Alma/Herdr toggle: the row the computer pill used to end before
	// upstream moved it to the footer (sb_foot_computer.go).
	tbSwitchRowH = 26
)

// tbColsMinW is the width the four columns ask for: four at their readable
// narrowest, the gaps between them and the page's own padding. The panel
// takes no more than what is left of the page over this.
const tbColsMinW = 4*tbColMinW + 3*tbColGap + 2*tbPadX

// The panel's width, as the Team page's private pane keeps its own.
const (
	tbPaneKey      = "alma.board.panelWidth"
	tbPaneDefaultW = 420
	tbPaneMinW     = 320 * 0.8125
)

// tbState is the board's own state: the header's search, the card whose
// conversation is open in the panel and where it was when it opened, and
// the running hold.
type tbState struct {
	search string
	sel    string // the chat open in the panel, "" for none

	// The chat the panel holds stays in the column it was in when it
	// opened: the panel marks it read, and a card that jumped to Done under
	// the panel that read it would be gone from where the person left it.
	pinnedID, pinnedCol string
	pinnedManual        bool
	readFor             string // the chat the panel last marked read

	// busyAt is when each chat was last seen running (tbBusy).
	busyAt map[string]time.Time

	// flash is the light a card gives just after a drop that kept it in its
	// column anyway (a running chat put in To do), by chat id.
	flash map[string]time.Time

	pane tbPane

	// paneBuilding is true while the panel's conversation is being built:
	// its message list then keeps its own scroll state (chatListState).
	paneBuilding bool
}

// tbCol is one column: its head, its chats as indices into a.threads, and
// the line it shows while it is empty.
type tbCol struct {
	key   string
	title string
	tip   string
	empty string
	rows  []int
	spin  bool // the running column's head carries the spinner
	dot   bool // the waiting column's head carries its orange dot
	drop  string
}

// tbPage is the main area on /board: the header, the columns and the open
// chat's panel.
func (a *App) tbPage(c *ui.Context, p *theme.Palette) {
	root := ui.Column(c.Key("tb-page")).Grow(1).MinHeight(0).FillWidth()
	now := c.Now()
	rows := a.tbRows()
	cols := a.tbColumns(rows, now)
	root.Children(func() {
		pageW := root.LayoutBounds().W
		a.tbHeader(c, p, cols.archived, pageW > 0 && pageW < tbStackW)
		switch {
		case !a.threadsReady:
			ui.Column(c.Key("tb-wait")).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Spinner(c).FontSize(textSm).LineHeight(lhSm)
			})
		case len(a.sbVisible()) == 0:
			a.tbEmpty(c, p)
		default:
			a.tbBody(c, p, pageW, cols, now)
		}
	})
}

// tbBody is the page under its header: the columns, and the open chat's
// panel beside them (over them in a narrow window).
func (a *App) tbBody(c *ui.Context, p *theme.Palette, pageW float32, cols tbCols, now time.Time) {
	if pageW > 0 && pageW < tbStackW && a.tb.sel != "" {
		a.tbPaneFull(c, p, a.tb.sel) // one column of sections: the panel takes the page
		return
	}
	ui.Row(c.Key("tb-body")).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
		// The columns take whatever the panel leaves: the row shares it
		// out (tbBoard), so they never need the width worked out here.
		wrap := ui.Column(c.Key("tb-cols-wrap")).Grow(1).MinWidth(0).MinHeight(0)
		wrap.Children(func() {
			a.tbBoard(c, p, pageW, cols, now)
		})
		// A click on the board's own ground closes the panel: the cards and
		// the columns' own controls are inside this, and take their own.
		if a.tb.sel != "" && wrap.Clicked() {
			a.tbClosePane()
		}
		if a.tb.sel != "" {
			a.tbPaneView(c, p, pageW)
		}
	})
}

// tbHeader is the board's strip: its name, the search over the chats and
// how many are archived (off the board). narrow: the panel took the page, so
// the strip offers the way back to the columns.
func (a *App) tbHeader(c *ui.Context, p *theme.Palette, archived int, narrow bool) {
	ui.Row(c.Key("tb-head")).Height(tbHeadH).Shrink(0).AlignItems(ui.Center).Gap(6.5).PaddingStart(16).PaddingEnd(18).Children(func() {
		if a.tb.sel != "" && narrow {
			// The panel took the page: the way back to the columns.
			if g4Btn(c.Key("tb-head-back"), p, g4B{v: g4Ghost, sm: true, icon: cviArrowLeft,
				label: i18n.T("threads.board.pane.back", "Board")}).Clicked() {
				a.tbClosePane()
			}
		}
		ui.Text(c, i18n.T("threads.board.title", "Session board")).FontSize(13).LineHeight(16.25 / 13).FontWeight(500).
			TextColor(p.Foreground).NoWrap()
		ui.Spacer(c).Grow(1)
		if archived > 0 {
			ui.Row(c.Key("tb-archived")).Shrink(0).Height(20).Gap(4).Padding(0, 6.5).Radius(10).
				Background(p.Foreground.Alpha(.05)).AlignItems(ui.Center).
				Tooltip(i18n.T("threads.board.archivedTip", "Archived chats are in the sidebar's Archived section")).Children(func() {
				ui.Icon(c, sbIArchive).Size(10, 10).Shrink(0).TextColor(p.MutedForeground)
				ui.Text(c, i18n.T("threads.board.archived", "{{count}} archived", "count", archived)).
					FontSize(textXs).LineHeight(lhXs).FontFeatures("tnum").TextColor(p.MutedForeground).NoWrap()
			})
		}
		a.tbSearchBox(c, p)
	})
}

// tbSearchBox is the header's search: it narrows the board to the chats
// whose title holds what was typed, on this window alone.
func (a *App) tbSearchBox(c *ui.Context, p *theme.Palette) {
	label := i18n.T("threads.board.search", "Search sessions")
	box := ui.Row(c.Key("tb-search")).Width(182).Height(22.75).Shrink(0).Gap(4.875).Padding(0, 6.5).Radius(radiusMd).
		AlignItems(ui.Center).Border(1, ui.Transparent)
	if box.FocusWithin() || a.tb.search != "" {
		box.Background(p.Background).BorderColor(p.Border)
	} else {
		box.Background(p.Muted.Alpha(0.5))
	}
	box.Transition(colorFade(hoverDuration))
	box.Children(func() {
		ui.Icon(c, luSearch).Size(12, 12).TextColor(p.MutedForeground).Shrink(0)
		in := ui.TextInputBase(c.Key("tb-search-in"), &a.tb.search).Placeholder(label).
			PlaceholderColor(p.MutedForeground.Alpha(0.7)).Label(label).TextColor(p.Foreground).
			FontSize(textXs).LineHeight(lhXs).Background(ui.Transparent).BorderWidth(0).Padding(0).Grow(1).MinWidth(0).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					k.SetText("")
					a.tb.search = ""
					return true
				}
				return false
			})
		if a.tb.search != "" && in.Shortcut(0, ui.KeyEscape) {
			a.tb.search = ""
		}
	})
}

// tbEmpty is the board with nothing to show: a chat has to exist first.
func (a *App) tbEmpty(c *ui.Context, p *theme.Palette) {
	ui.Column(c.Key("tb-empty")).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(13).Padding(32).Children(func() {
		ui.Icon(c, bdIKanban).Size(22, 22).TextColor(p.MutedForeground.Alpha(0.7))
		ui.Text(c, i18n.T("threads.board.empty.title", "No sessions yet")).FontSize(14).FontWeight(500).LineHeight(1.4).
			TextColor(p.Foreground)
		if g4Btn(c.Key("tb-new"), p, g4B{v: g4Primary, icon: bdIPlus, label: i18n.T("chat.newChat", "New Chat")}).Clicked() {
			a.newChat()
		}
	})
}

// tbRows is the board's chats: the sidebar's list, narrowed by the header's
// search. Same source as the list, so both show the same chats.
func (a *App) tbRows() []int {
	vis := a.sbVisible()
	q := strings.ToLower(strings.TrimSpace(a.tb.search))
	if q == "" {
		return vis
	}
	out := make([]int, 0, len(vis))
	for _, ti := range vis {
		t := a.sbThread(ti)
		if t == nil {
			continue
		}
		if strings.Contains(strings.ToLower(sbTitle(t)), q) {
			out = append(out, ti)
		}
	}
	return out
}

// tbWaits is how many tool approvals and ask-user questions wait on id.
func (a *App) tbWaits(id string) int {
	if sbWaitingCounts == nil {
		return 0
	}
	ap, q := sbWaitingCounts(a, id)
	return ap + q
}

// tbWaitsSplit is how many tool approvals and ask-user questions wait on
// id, apart: the card says which.
func (a *App) tbWaitsSplit(id string) (approvals, questions int) {
	if sbWaitingCounts == nil {
		return 0, 0
	}
	return sbWaitingCounts(a, id)
}

// tbSubCount is how many subagents thread id has running, for the panel's
// header (read only: the Subagents panel is the conversation's own).
func (a *App) tbSubCount(id string) int {
	s := a.msgToolsPeek()
	if s == nil {
		return 0
	}
	n := 0
	for _, r := range s.subs {
		if r.streaming && r.threadID == id {
			n++
		}
	}
	if n == 0 && s.subSnap[id] {
		n = 1
	}
	return n
}

// tbSwitchRow is the row the board's switch ends, under the Alma/Herdr
// toggle. Every Alma sidebar mode draws it, so the board is reachable from
// each of them: it is a view of the whole window, not a thread of any one
// mode's list, and the mode must not decide whether it can be opened.
func (a *App) tbSwitchRow(c *ui.Context, p *theme.Palette) {
	ui.Row(c.Key("tb-switch-row")).Shrink(0).FillWidth().Height(tbSwitchRowH).
		Padding(0, 8, 4.875, 8).AlignItems(ui.Center).Children(func() {
		ui.Spacer(c)
		a.tbToggle(c, p)
	})
}

// tbToggle is the switch between the chat list and the session board, at
// the end of the sidebar's switch row (tbSwitchRow): the board's columns
// while the list shows, the list's lines while the board does.
func (a *App) tbToggle(c *ui.Context, p *theme.Palette) {
	on := a.cvRoute() == tbRoute
	icon, label := bdIKanban, i18n.T("threads.board.open", "Open the session board")
	if on {
		icon, label = luList, i18n.T("threads.board.back", "Back to the chat list")
	}
	g := ghostIcon{w: 22, radius: 6, icon: 13.5, fg: p.Foreground.Alpha(0.78), hoverFg: p.Foreground,
		hoverBg: sbHoverFill(p), dur: 150 * time.Millisecond}
	if on {
		g.fg = p.Foreground // the board is open: the button says so
	}
	b := g.build(c.Key("tb-toggle"), p, icon, label)
	if !b.Clicked() {
		return
	}
	if !on {
		a.navigate(tbRoute)
		return
	}
	if a.canGoBack() {
		a.goBack()
		return
	}
	a.navigate("")
}

// tbAgo is the card's age, as the sidebar's rows show it.
func tbAgo(t *api.Thread, now time.Time) string {
	if t == nil {
		return ""
	}
	return sbShortAgo(sbParseTime(t.UpdatedAt), now)
}

// tbCount is a count as the board writes it: tnum, no locale grouping (a
// card's badge is one or two digits, and the header's numbers line up).
func tbCount(n int) string { return strconv.Itoa(n) }
