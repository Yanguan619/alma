package app

import (
	"math"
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
	// tbColMinW is the narrowest an open column is drawn: a card's own
	// readable narrowest (150) plus the column's own inset (tbColPadX, both
	// sides). It is a floor, not a wish: a column that cannot stand at it on
	// the page folds to a rail (tbPlan) rather than be squeezed.
	tbColMinW  = 150 + 2*tbColPadX // 162
	tbColGap   = 10
	tbPadX     = 14
	tbCardGap  = 6
	tbHeadH    = 39 // the page's strip, as bdHeader's
	tbColHeadH = 34 // a column's title row
	tbMaxDone  = 40 // cards in Done before the rest is one line
	tbBusyHold = 400 * time.Millisecond
	tbFlash    = 300 * time.Millisecond // a dropped card's own light, when the drop kept it elsewhere

	// tbSwitchRowH is the room the sidebar gives the switch's row, under
	// the Alma/Herdr toggle: the row the computer pill used to end before
	// upstream moved it to the footer (sb_foot_computer.go).
	tbSwitchRowH = 26
)

// tbColPadX is a column's inset either side of its cards: the width a card
// loses to the column it sits in (tbColumn's Padding(0, 6, 6, 6)).
const tbColPadX = 6

// tbColsMinW is the width four open columns ask for: four at their
// readable narrowest, the gaps between them and the page's own padding.
const tbColsMinW = 4*tbColMinW + 3*tbColGap + 2*tbPadX // 706

// The panel's width, as the Team page's private pane keeps its own.
const (
	tbPaneKey      = "alma.board.panelWidth"
	tbPaneDefaultW = 420
	tbPaneMinW     = 260
)

// The board's four columns are always all there, side by side: a column the
// page cannot hold at tbColMinW folds to a rail the width of tbFoldW, and
// the board keeps its four columns on the page whatever width it has. A
// rail is the whole column in a strip — its name read down it, its count,
// and the mark that says the column fills by itself — so nothing is ever
// off the page and nothing scrolls sideways.
const (
	tbNumCols = 4

	// A folded column's width, and its floor where even four rails are
	// tight.
	tbFoldW    = 44
	tbFoldMinW = 28
	// The widths the plan turns on: four rails with the gaps and the page's
	// padding (234), the same at their floor (170), and one column open with
	// three rails beside it (352).
	tbFoldAllW   = tbNumCols*tbFoldW + 3*tbColGap + 2*tbPadX
	tbFoldFloorW = tbNumCols*tbFoldMinW + 3*tbColGap + 2*tbPadX
	tbFoldOneW   = tbColMinW + 3*tbFoldW + 3*tbColGap + 2*tbPadX

	// tbBoardMinW is the width the board keeps for its columns when the
	// sidebar is asked for room: four rails at their floor plus the panel's
	// own narrowest (sidebar_narrow.go).
	tbBoardMinW = 430
)

// tbColsW is the width the four columns take with k of them open and the
// rest rails stripW wide: the columns, the gaps between them and the page's
// own padding on both sides.
func tbColsW(k int, stripW float32) float32 {
	return float32(k*tbColMinW) + float32(tbNumCols-k)*stripW + 3*tbColGap + 2*tbPadX
}

// tbFoldPlan is how the board's four columns fit the width the page leaves
// them (avail: the page less the panel open beside it). It is a function of
// that width and of the columns the person asked for, and of nothing else,
// so the page and the tests read the same rule.
type tbFoldPlan struct {
	avail  float32
	k      int             // how many columns are open
	stripW float32         // a rail's width
	open   map[string]bool // the columns that are open
	colsW  float32         // the width the four take of avail
	key    string          // the open set, in the row's order
}

// tbPlan is the board's plan for avail DIPs: as many columns open as fit at
// tbColMinW with the rest rails at tbFoldW, and where even four rails at
// tbFoldW do not fit the rails narrow towards tbFoldMinW rather than a
// column be dropped or the page scroll. k is the most columns that fit:
// tbColsW(k+1, tbFoldW) > avail for every k < tbNumCols.
func tbPlan(avail float32, ask []string) tbFoldPlan {
	k := 0
	for i := 1; i <= tbNumCols; i++ {
		if tbColsW(i, tbFoldW) <= avail {
			k = i
		}
	}
	stripW := float32(tbFoldW)
	if k < tbNumCols {
		rest := avail - float32(k*tbColMinW) - 3*tbColGap - 2*tbPadX
		stripW = min(float32(tbFoldW), max(float32(tbFoldMinW), floorf(rest/float32(tbNumCols-k))))
	}
	open := tbPlanOpen(ask, k)
	return tbFoldPlan{avail: avail, k: k, stripW: stripW, open: open,
		colsW: tbColsW(k, stripW), key: tbPlanKey(open)}
}

// tbOpenOrder is the order the board opens columns in by itself, where the
// person has not asked for one: what waits on them first, then what runs,
// then their own list, then what is finished. Folding goes the other way —
// done first, and the column that answers itself last.
var tbOpenOrder = [tbNumCols]string{tbColNeeds, tbColProg, tbColTodo, tbColDone}

// tbPlanKey is the open set as one string, in the row's own order: two
// plans with the same key draw the same columns.
func tbPlanKey(open map[string]bool) string {
	out := make([]string, 0, len(open))
	for _, key := range []string{tbColTodo, tbColProg, tbColNeeds, tbColDone} {
		if open[key] {
			out = append(out, key)
		}
	}
	return strings.Join(out, ",")
}

// tbPlanOpen is the columns open in a plan: the ones the person asked for
// first (a.tb.open, most recent first) and the rest by tbOpenOrder, as many
// as the width holds.
func tbPlanOpen(ask []string, k int) map[string]bool {
	open := make(map[string]bool, k)
	for _, key := range ask {
		if len(open) >= k {
			break
		}
		if tbColIndex(key) >= 0 {
			open[key] = true
		}
	}
	for _, key := range tbOpenOrder {
		if len(open) >= k {
			break
		}
		open[key] = true
	}
	return open
}

// floorf is a width to whole DIPs: a rail half a pixel wider than its share
// would push the column beside it off the page.
func floorf(x float32) float32 { return float32(math.Floor(float64(x))) }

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

	// pageW is the page's width as last laid out: the first frame of a page
	// has no bounds yet, and the plan must not flip for it. paneW is the
	// width the panel takes of it this frame, and plan how the four columns
	// fit what is left (tbPlan).
	pageW, paneW float32
	plan         tbFoldPlan
	// foldKey is this frame's open set, foldKeyPrev the frame before's: the
	// cards move between columns with an animation, but not on the frame the
	// columns themselves changed (that would fly the whole board).
	foldKey, foldKeyPrev string
	// open is the columns the person asked for, most recent first: a rail
	// they clicked. It is the board's own, not the list's: it lives as long
	// as the window does and is written nowhere, and widening the page and
	// narrowing it again puts the same columns back.
	open []string

	// cols is the columns as last read (tbColumns): they are read again when
	// something they are read from changed, not every frame.
	cols tbColsCache

	// waitIdx is every chat's waiting approvals and questions, built once
	// per marks version (tbWaitsIndex) and reused until one changes.
	waitIdx    map[string][2]int
	waitVer    int
	waitBuilds int

	// marksVer is the version of the marks the columns are read from. Every
	// place one of them changes bumps it (tbMarksChanged): an unread mark, a
	// failed reply, a waiting approval or question, a turn that starts or
	// stops, an active subagent, a compaction. The columns' key holds the
	// version, so asking whether they must be read again costs one integer
	// compare instead of a walk of the chats.
	marksVer int

	// busySeen is the chats that were running at the last read of the
	// columns; busyHeld is when the hold runs out for a chat that has
	// stopped (tbBusy). Both are rebuilt with the columns from the rows the
	// board has, so a chat the board no longer shows leaves them.
	busySeen map[string]bool
	busyHeld map[string]time.Time

	// flash is the light a card gives just after a drop that kept it in its
	// column anyway (a running chat put in To do), by chat id.
	flash map[string]time.Time

	// moved is the cards that took the board's move this frame (tbCardMove),
	// by chat id: what the tests read to see that a move was not started.
	moved map[string]bool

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
	clear(a.tb.moved)
	rows := a.tbRows()
	cols := a.tbColumns(rows, now)
	if h := a.tb.cols.hold; !h.IsZero() {
		// A chat that stopped running keeps its card in progress for
		// tbBusyHold; the cached columns are read again when that ends, and
		// the page has to be awake for it.
		if d := h.Sub(now); d > 0 {
			c.After(d)
		}
	}
	root.Children(func() {
		pageW := root.LayoutBounds().W
		if pageW <= 0 {
			pageW = a.tb.pageW // the first frame: the page has no bounds yet
		}
		a.tb.pageW = pageW
		a.tbHeader(c, p, cols.archived, pageW)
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

// tbBody is the page under its header: the four columns, and the open
// chat's panel beside them. The panel never takes the page — the columns
// fold to their rails instead — so the columns and the panel are always
// both there, and the plan says how wide each is.
func (a *App) tbBody(c *ui.Context, p *theme.Palette, pageW float32, cols tbCols, now time.Time) {
	paneW := float32(0)
	if a.tb.sel != "" {
		paneW = a.tbPaneW(pageW)
	}
	a.tb.paneW = paneW
	plan := tbPlan(pageW-paneW, a.tb.open)
	a.tb.plan = plan
	a.tb.foldKeyPrev, a.tb.foldKey = a.tb.foldKey, plan.key
	ui.Row(c.Key("tb-body")).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
		// The columns take whatever the panel leaves: the row shares it out
		// between the four (tbBoard), so they never need the width worked
		// out here.
		wrap := ui.Column(c.Key("tb-cols-wrap")).Grow(1).MinWidth(0).MinHeight(0)
		wrap.Children(func() {
			a.tbBoard(c, p, plan, cols, now)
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
// how many are archived (off the board). The count is only drawn where the
// strip has the room for it: four columns at their full width.
func (a *App) tbHeader(c *ui.Context, p *theme.Palette, archived int, pageW float32) {
	ui.Row(c.Key("tb-head")).Height(tbHeadH).Shrink(0).AlignItems(ui.Center).Gap(6.5).PaddingStart(16).PaddingEnd(18).Children(func() {
		ui.Text(c, i18n.T("threads.board.title", "Session board")).FontSize(13).LineHeight(16.25 / 13).FontWeight(500).
			TextColor(p.Foreground).NoWrap()
		ui.Spacer(c).Grow(1)
		if archived > 0 && pageW >= tbColsMinW {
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
// whose title holds what was typed, on this window alone. It gives way in a
// narrow page rather than pushing the strip out of it.
func (a *App) tbSearchBox(c *ui.Context, p *theme.Palette) {
	label := i18n.T("threads.board.search", "Search sessions")
	box := ui.Row(c.Key("tb-search")).Width(182).Shrink(1).MinWidth(96).Height(22.75).Gap(4.875).Padding(0, 6.5).
		Radius(radiusMd).AlignItems(ui.Center).Border(1, ui.Transparent)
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

// tbMarksChanged records that a mark the board's columns are read from has
// changed: an unread mark, a failed reply, a waiting approval or question, a
// turn that starts or stops, an active subagent, a compaction. It is the one
// place that version lives, and every writer of those marks calls it — the
// columns' key (tbColsKeyNow) and the waiting index (tbWaitsIndex) are read
// under it, so both are one integer compare per frame.
//
// TestTbMarksBumpAtEveryWrite scans this package for the writes and fails if
// one of them does not bump it.
func (a *App) tbMarksChanged() { a.tb.marksVer++ }

// tbWaitsIndex is every chat's waiting approvals and questions, in one map,
// built again only when the marks' version moves (tbMarksChanged). The board
// asks for a chat's count several times a frame — the column rule, the card,
// the panel's chip — and each answer used to walk every pending request:
// that is the O(chats × requests) the index takes away.
//
// The version, not the shape of the lists, says when to build it again: an
// approval whose thread changes in place, at the same length, is a change
// like any other.
func (a *App) tbWaitsIndex() map[string][2]int {
	s := a.msgPending()
	if s == nil {
		return nil
	}
	if a.tb.waitIdx != nil && a.tb.waitVer == a.tb.marksVer {
		return a.tb.waitIdx
	}
	idx := make(map[string][2]int, len(s.approvals)+len(s.questions))
	for i := range s.approvals {
		id := s.approvals[i].ThreadID
		e := idx[id]
		e[0]++
		idx[id] = e
	}
	for i := range s.questions {
		id := s.questions[i].ThreadID
		e := idx[id]
		e[1]++
		idx[id] = e
	}
	a.tb.waitIdx, a.tb.waitVer = idx, a.tb.marksVer
	a.tb.waitBuilds++
	return idx
}

// tbWaits is how many tool approvals and ask-user questions wait on id.
func (a *App) tbWaits(id string) int {
	ap, q := a.tbWaitsSplit(id)
	return ap + q
}

// tbWaitsSplit is how many tool approvals and ask-user questions wait on
// id, apart: the card says which. It reads the index of the current marks
// version (tbWaitsIndex); with no watcher state to index it falls back to
// the hook that scans the lists.
func (a *App) tbWaitsSplit(id string) (approvals, questions int) {
	if sbWaitingCounts == nil {
		return 0, 0
	}
	if a.msgPend == nil {
		return sbWaitingCounts(a, id)
	}
	e := a.tbWaitsIndex()[id]
	return e[0], e[1]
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

// The board is a page of the window (tbRoute), so it is also offered as a
// command: the sidebar's switch row is the button, the palette the way in
// from anywhere — a collapsed or hidden sidebar, the herdr side, or a
// keybinding-only person. One name for both, from threads.board.open.
func init() {
	palHooks["action:open-board"] = func(a *App) {
		if a.cvRoute() != tbRoute {
			a.navigate(tbRoute)
		}
	}
	paletteActions = append(paletteActions,
		paletteActionItem{id: "action:open-board", labelKey: "threads.board.open", label: "Open the session board",
			keywords: []string{"board", "session board", "kanban", "columns", "to do", "triage", "会话看板", "看板", "待办"}, icon: bdIKanban})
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
