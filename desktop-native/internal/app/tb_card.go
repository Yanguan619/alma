package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The board's drawing: the columns side by side, and a card for each chat.

const (
	// tbRailNameH is the height a folded column's name is given: the name is
	// drawn turned a quarter about the middle of that box, and Rotate leaves
	// the space layout reserves alone, so the slot is tall enough for the
	// longest of the four names at textXs.
	tbRailNameH = 130
)

// tbRailFadeKey is the rail's own arrow fade, apart from the row's others.
type tbRailFadeKey struct{}

// tbBoard lays the four columns out across the page, all four of them: the
// ones the plan opens share the row between them, the rest are rails at the
// plan's width. Nothing is pushed off the page and nothing scrolls sideways.
func (a *App) tbBoard(c *ui.Context, p *theme.Palette, plan tbFoldPlan, cols tbCols, now time.Time) {
	defs := a.tbColDefs(&cols)
	ui.Row(c.Key("tb-cols")).Grow(1).MinHeight(0).FillWidth().Gap(tbColGap).Padding(2, tbPadX, 14, tbPadX).
		AlignItems(ui.Stretch).Children(func() {
		for i := range defs {
			if plan.open[defs[i].key] {
				a.tbColumn(c, p, &defs[i], cols.manual, now)
			} else {
				a.tbRail(c, p, &defs[i], plan.stripW, plan.k == 0, now)
			}
		}
	})
}

// tbColumn is an open column: its title, count and what the column does,
// then its cards in their own scroll, and the whole column as a drop
// target. It takes its share of the row (Grow: a basis of none, so the open
// columns are as wide as each other whatever they hold) and never goes
// under tbColMinW — the plan opens a column only where it fits at that.
func (a *App) tbColumn(c *ui.Context, p *theme.Palette, col *tbCol, manual map[string]bool, now time.Time) {
	el := ui.Column(c.Key("tb-col:"+col.key)).Label(col.title).MinHeight(0).Radius(10).Padding(0, 6, 6, 6).
		Grow(1).Shrink(1).MinWidth(tbColMinW)
	bg := p.Foreground.Alpha(0.028)
	if p.Dark {
		bg = p.Foreground.Alpha(0.035)
	}
	a.tbDropOn(el, p, col.drop, &bg)
	el.Background(bg).Transition(colorFade(120 * time.Millisecond))
	rows, more := col.rows, 0
	if col.key == tbColDone && len(rows) > tbMaxDone {
		more, rows = len(rows)-tbMaxDone, rows[:tbMaxDone]
	}
	el.Children(func() {
		a.tbColumnHead(c, p, col)
		ui.Scroll(c.Key("tb-cards-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			if len(rows) == 0 {
				ui.Text(c, col.empty).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground.Alpha(.6)).
					TextAlign(ui.Start).Padding(2, 6).MaxLines(2)
				return
			}
			ui.Column(c.Key("tb-cards")).FillWidth().Gap(tbCardGap).Padding(0, 0, 2, 0).Children(func() {
				for _, ti := range rows {
					t := a.sbThread(ti)
					if t == nil {
						continue
					}
					a.tbCard(c, p, t, col.key, manual[t.ID], now)
				}
				if more > 0 {
					ui.Text(c, i18n.T("threads.board.more", "{{count}} more · open the list", "count", more)).
						FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground.Alpha(.6)).Padding(2, 6)
				}
			})
		})
	})
}

// tbRail is a folded column: the whole column in a strip. Its name is read
// down the rail, its count and the mark that says the column fills by
// itself are at the top, and an arrow says it opens — the whole strip is
// the button and the drop target, so a chat can be dropped on a folded
// column as on an open one.
//
// grow: the board has no open column at all (k == 0), so nothing else in
// the row can take the page's spare width: the rails share it between them
// rather than leave a hole at the page's edge.
func (a *App) tbRail(c *ui.Context, p *theme.Palette, col *tbCol, w float32, grow bool, now time.Time) {
	b := ui.ButtonBase(c.Key("tb-rail:"+col.key)).Width(w).MinHeight(0).Shrink(0).Label(tbRailLabel(col.title)).
		Column().AlignItems(ui.Center).Padding(1.5, 0, 8, 0).Tooltip(a.tbRailTip(col))
	if grow {
		b.Grow(1).Shrink(1)
	}
	bg := p.Foreground.Alpha(0.028)
	if p.Dark {
		bg = p.Foreground.Alpha(0.035)
	}
	a.tbDropOn(b, p, col.drop, &bg)
	b.Background(bg).Transition(colorFade(120 * time.Millisecond))
	hov := b.Hovered()
	b.Children(func() {
		switch {
		case col.spin && len(col.rows) > 0:
			p3ClockSpinner(c).FontSize(textXs).LineHeight(lhXs).Margin(0, 0, 5, 0)
		case col.dot && len(col.rows) > 0:
			ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(hdsOrange500).Margin(0, 0, 5, 0)
		}
		ui.Text(c, tbCount(len(col.rows))).Shrink(0).FontSize(textXs).LineHeight(lhXs).FontFeatures("tnum").
			TextColor(p.MutedForeground).NoWrap()
		ui.Box(c).Grow(1)
		a.tbRailName(c, p, col, w)
		ui.Box(c).Grow(1)
		o := float32(0)
		if hov {
			o = 1
		}
		ic := ui.Icon(c, sbIChevronRight).Size(12, 12).Shrink(0).TextColor(p.MutedForeground)
		if o = ic.AnimateWith(tbRailFadeKey{}, o, 150*time.Millisecond, twEaseOut); o < 1 {
			ic.Opacity(o)
		}
	})
	if b.Clicked() {
		a.tbRailPick(col.key)
	}
}

// tbRailName is a folded column's name, read down the rail: the name turned
// a quarter anticlockwise, so a long name stays inside a 44 wide strip. The
// box keeps the rail's width and a fixed height, the name being drawn
// around that box's middle rather than in its own measure (Rotate leaves
// the space layout reserves untouched).
func (a *App) tbRailName(c *ui.Context, p *theme.Palette, col *tbCol, w float32) {
	ui.Box(c.Key("tb-rail-name:" + col.key)).Width(w).Height(tbRailNameH).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, col.title).FontSize(textXs).LineHeight(lhXs).FontWeight(600).
			TextColor(p.Foreground.Alpha(.85)).NoWrap().Rotate(-90).TransformOrigin(.5, .5)
	})
}

// tbRailLabel is a folded column's name to a screen reader: what the strip
// does, not what it says.
func tbRailLabel(title string) string {
	return i18n.T("threads.board.fold.expand", "Expand {{title}}", "title", title)
}

// tbRailTip is a folded column's tooltip: the column, its count, and what a
// click does. Where the board has no open column at all the click closes the
// panel too — that is the room the column opens into.
func (a *App) tbRailTip(col *tbCol) string {
	key, en := "threads.board.fold.stripTip", "{{title}} · {{count}} — click to expand"
	if a.tb.plan.k == 0 {
		key, en = "threads.board.fold.stripTipNoRoom", "{{title}} · {{count}} — click to expand (closes the chat)"
	}
	return i18n.T(key, en, "title", col.title, "count", len(col.rows))
}

// tbRailPick opens the column a rail stands for: it is the column the
// person asked for most recently, so it is the one that opens where the page
// has room for one. Where the page has room for none the panel goes too:
// the column opens into the room the panel leaves.
func (a *App) tbRailPick(key string) {
	if a.tb.plan.k == 0 && a.tb.sel != "" {
		a.tbClosePane()
	}
	open := make([]string, 0, len(a.tb.open)+1)
	open = append(open, key)
	for _, k := range a.tb.open {
		if k != key {
			open = append(open, k)
		}
	}
	a.tb.open = open
}

// tbColumnHead is a column's title row: what the column does (a spinner
// while a chat runs, an orange dot while one waits), its name and its count.
func (a *App) tbColumnHead(c *ui.Context, p *theme.Palette, col *tbCol) {
	ui.Row(c).Height(tbColHeadH).Shrink(0).AlignItems(ui.Center).Gap(6.5).Padding(0, 6).
		Tooltip(col.tip).Children(func() {
		switch {
		case col.spin && len(col.rows) > 0:
			p3ClockSpinner(c).FontSize(textSm).LineHeight(lhSm)
		case col.dot && len(col.rows) > 0:
			ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(hdsOrange500)
		}
		ui.Text(c, col.title).Shrink(1).MinWidth(0).FontSize(textSm).LineHeight(lhSm).FontWeight(600).
			TextColor(p.Foreground.Alpha(.85)).MaxLines(1).Ellipsis("…")
		ui.Text(c, tbCount(len(col.rows))).Shrink(0).FontSize(textXs).LineHeight(lhXs).FontFeatures("tnum").
			TextColor(p.MutedForeground).NoWrap()
	})
}

// tbCard is a chat on the board: its title, its project and age, what it
// waits on, the labels it carries and, when the person put it here and a
// rule disagrees, that too. A click opens it in the panel beside the
// columns, the ⋯ and a right click open the sidebar's own chat menu.
func (a *App) tbCard(c *ui.Context, p *theme.Palette, t *api.Thread, col string, manual bool, now time.Time) {
	id, title := t.ID, sbTitle(t)
	busy, waits := a.sbBusy(id), a.tbWaits(id)
	failed, unread := a.ux26Failed(id), a.threadUnread(id)
	menuOpen := a.sb.menu != nil && a.sb.menu.threadID == id
	held := a.tb.sel == id // the panel holds this card
	b := ui.ButtonBase(c.Key("tb-card:"+id)).FillWidth().Shrink(0).Column().Gap(6.5).Padding(9.75, 11.375).Radius(9).
		AlignItems(ui.Stretch).Label(title)
	if !held {
		a.w8ThreadDrag(b, id, title) // to the panel's side, or to a composer
	}
	a.tbCardMove(b, id)
	bg, edge := p.Background, p.Border.Alpha(.8)
	if p.Dark {
		bg, edge = p.Foreground.Alpha(.06), p.Foreground.Alpha(.07)
	}
	hovered := b.Hovered()
	switch {
	case held:
		edge = p.Primary
	case col == tbColNeeds && (waits > 0 || failed):
		edge = hdsOrange500.Alpha(.55)
	case hovered || menuOpen:
		edge = p.Foreground.Alpha(.18)
	}
	if at, ok := a.tb.flash[id]; ok && now.Sub(at) < tbFlash {
		edge = p.Primary.Alpha(.55)
	}
	b.Background(bg).Border(1, edge).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .04))
	if b.Dragging() {
		b.Opacity(.35)
	}
	sc := float32(1)
	if b.Pressed() && !b.Dragging() {
		sc = .98
	}
	if sc = b.AnimateWith(bdPressKey{}, sc, bdPressDur, bdEaseOut); sc != 1 {
		b.TransformOrigin(.5, .5).Scale(sc, sc)
	}
	more := false
	b.Children(func() {
		ui.Row(c).Gap(4.875).AlignItems(ui.Start).Children(func() {
			if busy {
				p3ClockSpinner(c).FontSize(textSm).LineHeight(lhSm).Margin(1.5, 0, 0, 0)
			}
			a.tbMarks(c, p, t)
			ui.Text(c, title).Grow(1).MinWidth(0).FontSize(textSm).LineHeight(lhSm).FontWeight(500).
				TextColor(p.Foreground).TextAlign(ui.Start).MaxLines(2).Ellipsis("…")
			if hovered || menuOpen {
				g := ghostIcon{w: 22, radius: 6, icon: 16, fg: p.MutedForeground, hoverFg: p.Foreground}
				mb := g.build(c.Key("tb-more:"+id), p, luEllipsis, i18n.T("chat.messageMenu.more", "More"))
				mb.Margin(-3.5, -5, -3.5, 0)
				if mb.Clicked() {
					more = true
					bb := mb.Bounds()
					a.sbOpenMenu(id, bb.X+bb.W, bb.Y+bb.H)
				}
			}
		})
		ui.Row(c).Gap(5.5).AlignItems(ui.Center).Children(func() {
			if name := a.sbThreadProjectName(t); name != "" {
				ui.Text(c, name).MinWidth(0).Shrink(1).MaxLines(1).Ellipsis("…").FontSize(textXs).LineHeight(lhXs).
					TextColor(p.MutedForeground).TextAlign(ui.Start)
				ui.Text(c, "·").Shrink(0).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground.Alpha(.6))
			}
			if ago := tbAgo(t, now); ago != "" {
				ui.Text(c, ago).Shrink(0).FontSize(textXs).LineHeight(lhXs).FontFeatures("tnum").TextColor(p.MutedForeground)
			}
			ui.Box(c).Grow(1)
			if hovered && !menuOpen {
				a.tbQuick(c, p, id, col)
			}
			if waits > 0 {
				tbCountBadge(c, p, waits)
			}
			if failed || unread {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(a.ux26DotColor(p, id)).
					Tooltip(a.ux26DotTip(id))
			}
		})
		if waits > 0 {
			a.tbWaitLine(c, p, id)
		}
		a.tbLabelChips(c, p, t)
		if manual {
			a.tbManualChip(c, p, t, busy)
		}
		if held && col == tbColNeeds && waits == 0 && !failed && !unread {
			ui.Text(c, i18n.T("threads.board.pinned", "Read, still waiting on you · leaves when the panel closes")).
				FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground.Alpha(.8)).TextAlign(ui.Start).MaxLines(2)
		}
	})
	if more {
		return
	}
	if b.RightClicked() {
		bb := b.Bounds()
		x, y, _ := b.PointerPosition()
		a.sbOpenMenu(id, bb.X+x, bb.Y+y)
		return
	}
	if b.Clicked() {
		a.tbPick(id, col, manual)
	}
}

// tbCardMove is a card's own move between columns: bd_page.go's card
// transition, matched by chat id so a card that changed column is carried
// from where it was to where it is.
//
// It is not started while the card is being dragged (the pointer is carrying
// it), while the panel's divider is being dragged (every card would fly with
// it), or on the frame the columns themselves changed (a column folding is
// every card in the row moving at once).
func (a *App) tbCardMove(b ui.Element, id string) bool {
	if b.Dragging() || a.tb.pane.resizing || a.tb.foldKey != a.tb.foldKeyPrev {
		return false
	}
	b.Transition(ui.ElementTransition{Duration: bdMoveDur, Ease: bdEaseInOut, Position: true, Match: tbCardMatch{id},
		Enter: &ui.Motion{Opacity: 0, Scale: .97}, Exit: &ui.Motion{Opacity: 0, Scale: .97}})
	if a.tb.moved == nil {
		a.tb.moved = map[string]bool{}
	}
	a.tb.moved[id] = true
	return true
}

// tbCardMatch is the board's own match for a card's move (bdCardMatch is
// Boards': the two boards keep their cards apart).
type tbCardMatch struct{ id string }

// tbMarks is the chat's marks before its title, as a sidebar row shows
// them: a favourite's star, an incognito chat's eye. A routine's run is not
// one of them: a chat a routine started is not in the list at all
// (hiddenFromThreadList), so its mark would never be drawn.
func (a *App) tbMarks(c *ui.Context, p *theme.Palette, t *api.Thread) {
	ink := p.MutedForeground
	if t.IsFavorited {
		ui.Icon(c, sbIStarFill).Size(12, 12).Shrink(0).TextColor(sbAmber.Alpha(0.6))
	}
	if t.IsIncognito {
		ui.Icon(c, luEye).Size(12, 12).Shrink(0).TextColor(ink)
	}
}

// tbWaitLine says what the chat waits on: how many approvals, how many
// questions, or that its reply failed.
func (a *App) tbWaitLine(c *ui.Context, p *theme.Palette, id string) {
	ap, q := a.tbWaitsSplit(id)
	line := ""
	switch {
	case ap > 0:
		line = i18n.T("threads.board.wait.approvals", "Waiting for approval · {{count}}", "count", ap)
	case q > 0:
		line = i18n.T("threads.board.wait.questions", "Waiting for your answer · {{count}}", "count", q)
	}
	if line == "" {
		return
	}
	ui.Row(c).Gap(4.875).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(5, 5).Radius(2.5).Shrink(0).Background(hdsOrange500)
		ui.Text(c, line).Grow(1).MinWidth(0).FontSize(textXs).LineHeight(lhXs).FontWeight(500).
			TextColor(hdsOrange500).TextAlign(ui.Start).MaxLines(1).Ellipsis("…")
	})
}

// tbLabelChips is the labels the chat carries: the first two, then a count
// of the rest. The sidebar's rows show none of this; the board has room.
func (a *App) tbLabelChips(c *ui.Context, p *theme.Palette, t *api.Thread) {
	ids := sbThreadMeta(t).LabelIDs
	if len(ids) == 0 {
		return
	}
	labels := a.sbSortedLabels()
	byID := make(map[string]api.UISThreadLabel, len(labels))
	for _, lb := range labels {
		byID[lb.ID] = lb
	}
	shown := make([]api.UISThreadLabel, 0, 2)
	for _, id := range ids {
		if lb, ok := byID[id]; ok {
			shown = append(shown, lb)
		}
	}
	if len(shown) == 0 {
		return
	}
	rest := len(shown) - 2
	if rest < 0 {
		rest = 0
	}
	if len(shown) > 2 {
		shown = shown[:2]
	}
	ui.Row(c).Gap(4.875).AlignItems(ui.Center).Children(func() {
		for _, lb := range shown {
			ui.Row(c).Shrink(1).MinWidth(0).Gap(3.25).Padding(1.625, 5).Radius(radiusXs).
				Background(p.Foreground.Alpha(.05)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(ui.Hex(lb.Color))
				ui.Text(c, lb.Name).MinWidth(0).Shrink(1).MaxLines(1).Ellipsis("…").FontSize(textXs).
					LineHeight(lhXs).TextColor(p.MutedForeground).NoWrap()
			})
		}
		if rest > 0 {
			ui.Text(c, "+"+tbCount(rest)).Shrink(0).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground.Alpha(.7))
		}
	})
}

// tbManualChip is where the person put a chat that a rule holds elsewhere,
// with the ✕ that takes their placement back.
func (a *App) tbManualChip(c *ui.Context, p *theme.Palette, t *api.Thread, busy bool) {
	st := sbThreadMeta(t).GtdStatus
	key, fallback := "threads.board.chip.mine", "{{status}} · put by you"
	if busy {
		key, fallback = "threads.board.chip.before", "{{status}} · put there before"
	}
	name := a.tbStatusName(st)
	if name == "" {
		return
	}
	ui.Row(c).Shrink(0).AlignSelf(ui.Start).Height(18).Gap(3.25).Padding(0, 4.875).Radius(9).
		Background(p.Foreground.Alpha(.05)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T(key, fallback, "status", name)).FontSize(textXs).LineHeight(lhXs).
			TextColor(p.MutedForeground).NoWrap()
		if (ghostIcon{w: 14, radius: 7, icon: 9, fg: p.MutedForeground, hoverFg: p.Foreground}).build(c.Key("tb-undo:"+t.ID), p,
			luX, i18n.T("threads.board.chip.undo", "Undo")).Clicked() {
			a.tbUndoStatus(t.ID)
		}
	})
}

// tbStatusName is a GTD status as the person reads it in the sidebar.
func (a *App) tbStatusName(st string) string {
	for _, s := range sbGtdStatuses {
		if s.id == st {
			return i18n.T(s.key, s.en)
		}
	}
	return ""
}

// tbQuick is the card's own quick actions, on hover: stop a chat that is
// running, finish one that waits on the person.
func (a *App) tbQuick(c *ui.Context, p *theme.Palette, id, col string) {
	switch col {
	case tbColProg:
		if g4Btn(c.Key("tb-stop:"+id), p, g4B{v: g4Ghost, sm: true, label: i18n.T("threads.board.act.stop", "Stop"),
			fs: textXs, h: 18, px: 5}).Clicked() {
			a.ux1Stop(id)
		}
	case tbColNeeds:
		if g4Btn(c.Key("tb-done:"+id), p, g4B{v: g4Ghost, sm: true, icon: bdICheck, iconSize: 10,
			label: i18n.T("threads.board.act.done", "Done"), fs: textXs, h: 18, px: 5}).Clicked() {
			a.sbSetStatus([]string{id}, "done")
		}
	}
}

// tbCountBadge is the count of approvals and questions waiting on a chat,
// bdNeedsCount's pill.
func tbCountBadge(c *ui.Context, p *theme.Palette, n int) {
	bdNeedsCount(c, p, n)
}
