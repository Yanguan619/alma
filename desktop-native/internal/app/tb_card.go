package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The board's drawing: the columns side by side, and a card for each chat.

// tbBoard lays the four columns out across the page: the row shares its
// width between them, so all four stay on screen whatever the panel beside
// them takes (a column is never wider than its share, and nothing scrolls
// sideways). Where the page cannot hold four columns at tbColMinW the board
// stacks them instead, one section above the other (tbLayout).
func (a *App) tbBoard(c *ui.Context, p *theme.Palette, pageW float32, lay tbLayout, cols tbCols, now time.Time) {
	defs := a.tbColDefs(&cols)
	if lay == tbLayoutStack {
		// A stacked section is one column of the board, no wider than a
		// card should be read across, centred in what the page has.
		w := min(pageW-2*tbPadX, float32(tbStackMaxW))
		ui.Scroll(c.Key("tb-stack")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c.Key("tb-stack-in")).FillWidth().AlignItems(ui.Center).Padding(2, tbPadX, 14, tbPadX).Children(func() {
				ui.Column(c.Key("tb-stack-secs")).Width(w).Shrink(0).Gap(14).Children(func() {
					for i := range defs {
						a.tbColumn(c, p, &defs[i], cols.manual, false, now) // false: one section of the stack
					}
				})
			})
		})
		return
	}
	ui.Row(c.Key("tb-cols")).Grow(1).MinHeight(0).FillWidth().Gap(tbColGap).Padding(2, tbPadX, 14, tbPadX).
		AlignItems(ui.Stretch).Children(func() {
		for i := range defs {
			a.tbColumn(c, p, &defs[i], cols.manual, true, now)
		}
	})
}

// tbColumn is one column: its title, count and what the column does, then
// its cards in their own scroll, and the whole column as a drop target.
// share: the column takes an equal share of the row (the board beside its
// panel); otherwise it is a full-width section of the stacked page, where
// the page's own scroll already carries it.
func (a *App) tbColumn(c *ui.Context, p *theme.Palette, col *tbCol, manual map[string]bool, share bool, now time.Time) {
	el := ui.Column(c.Key("tb-col:"+col.key)).MinHeight(0).Radius(10).Padding(0, 6, 6, 6)
	if share {
		// MinWidth(0): a column gives way to its share of the row rather
		// than holding its content's width and pushing the next column off
		// the page; the cards ellipsize instead.
		el.Grow(1).Shrink(1).MinWidth(0)
	} else {
		el.FillWidth().Shrink(0)
	}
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
		body := func() {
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
		}
		if share {
			ui.Scroll(c.Key("tb-cards-scroll")).Grow(1).MinHeight(0).FillWidth().Children(body)
			return
		}
		body()
	})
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
// it), or on the frame the layout mode changed (four columns becoming a
// stack would fly the whole board across the page).
func (a *App) tbCardMove(b ui.Element, id string) bool {
	if b.Dragging() || a.tb.pane.resizing || a.tb.layout != a.tb.layoutPrev {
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
