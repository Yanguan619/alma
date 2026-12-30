package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The board's conversation panel: the chat a card opens, beside the columns,
// so a chat that waits on an approval or a question is answered without
// leaving the board. It is built the way the Team page's private pane is
// (chatview_team_pane.go): the thread's state entered under the pane's own
// chat view state, and a.current put back before the frame goes on, so the
// sidebar and the dock beside it never see another chat open.

// tbPaneTitleMinW is the narrowest the panel's title is squeezed to: the
// status chip gives way first (tbPaneHeader).
const tbPaneTitleMinW = 60

// tbPane is the panel: the chat it shows, its width, its own chat view
// state and its own list state.
type tbPane struct {
	thread string
	width  float32 // DIPs
	pc     cvSplitPane

	resizing bool
	dragFrom float32
	dragAcc  float32

	lists map[string]*ui.ListState
}

// tbPaneWidth is the panel's saved width, read once.
func (a *App) tbPaneWidth() float32 {
	pn := &a.tb.pane
	if pn.width <= 0 {
		pn.width = tbPaneDefaultW
		var w float64
		if artPrefGet(tbPaneKey, &w) && w > 0 {
			pn.width = float32(w)
		}
	}
	return pn.width
}

// tbPaneW is the panel's width in this page: the saved one, kept between
// its own narrowest and what leaves the four columns room to stand at their
// readable narrowest (tbColsMinW).
func (a *App) tbPaneW(pageW float32) float32 {
	pn := &a.tb.pane
	maxW := max(tbPaneMinW, pageW-tbColsMinW)
	w := min(maxW, max(tbPaneMinW, a.tbPaneWidth()))
	if pn.resizing {
		w = min(maxW, max(tbPaneMinW, pn.dragFrom-pn.dragAcc))
		pn.width = w
	}
	return w
}

// tbPaneView is the panel: its divider, its header and the conversation.
func (a *App) tbPaneView(c *ui.Context, p *theme.Palette, pageW float32) {
	id := a.tb.sel
	pn := &a.tb.pane
	if pn.thread != id {
		pn.thread = id
		pn.pc = cvSplitPane{} // another chat: its own view state
	}
	w := a.tbPaneW(pageW)
	if a.tb.readFor != id {
		a.tb.readFor = id
		a.rsRead(id) // opened is read, on every device
	}
	ui.Row(c.Key("tb-pane-" + id)).Width(w).MinWidth(tbPaneMinW).Shrink(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		line := ui.Box(c.Key("tb-pane-div")).Width(0.8125).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			a.tbPaneHeader(c, p, id)
			ui.Column(c.Key("tb-pane-body")).Grow(1).MinHeight(0).Children(func() {
				a.tbPaneChat(c, p, id)
			})
		})
		// A wider hit area than the hairline it draws.
		hit := ui.Box(c.Key("tb-pane-hit")).Absolute().Top(0).Bottom(0).Left(-3.25).Width(0.8125 + 6.5).Cursor(ui.CursorResizeColumn)
		dx, _, pressed := hit.Dragged()
		switch {
		case pressed && !pn.resizing:
			pn.resizing, pn.dragFrom, pn.dragAcc = true, w, 0
		case pressed:
			pn.dragAcc += dx
		case pn.resizing:
			pn.resizing = false
			artPrefSet(tbPaneKey, float64(pn.width)) // the width, once, on release
		}
		switch {
		case pn.resizing:
			line.Background(p.Primary.Alpha(0.6))
		case hit.Hovered():
			line.Background(p.Primary.Alpha(0.4)).Transition(colorFade(hoverDuration))
		default:
			line.Background(p.Border).Transition(colorFade(hoverDuration))
		}
	})
}

// tbPaneFull is the panel in a narrow window: it takes the page, and the
// strip above carries the way back to the columns.
func (a *App) tbPaneFull(c *ui.Context, p *theme.Palette, id string) {
	pn := &a.tb.pane
	if pn.thread != id {
		pn.thread = id
		pn.pc = cvSplitPane{}
	}
	if a.tb.readFor != id {
		a.tb.readFor = id
		a.rsRead(id)
	}
	ui.Column(c.Key("tb-pane-full")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		a.tbPaneHeader(c, p, id)
		ui.Column(c.Key("tb-pane-body")).Grow(1).MinHeight(0).Children(func() {
			a.tbPaneChat(c, p, id)
		})
	})
}

// tbPaneHeader is the panel's strip: the chat's name, what it is doing, and
// the three ways out — the full chat, its menu, and closing the panel. The
// name keeps tbPaneTitleMinW whatever the panel's width; the status chip
// gives way before it does.
func (a *App) tbPaneHeader(c *ui.Context, p *theme.Palette, id string) {
	T := i18n.T
	t := a.threadByID(id)
	title := ""
	if t != nil {
		title = sbTitle(t)
	}
	ui.Row(c.Key("tb-pane-head")).Height(35.75).Shrink(0).AlignItems(ui.Center).Gap(6.5).Padding(0, 9.75, 0, 16.25).Children(func() {
		ui.Text(c, title).FontSize(textSm).LineHeight(lhSm).FontWeight(500).TextColor(p.Foreground).
			Grow(1).Shrink(1).MinWidth(tbPaneTitleMinW).MaxLines(1).Ellipsis("…").TextAlign(ui.Start)
		a.tbPaneStatus(c, p, id)
		g := ghostIcon{w: 22, radius: 6, icon: 12.5, fg: p.MutedForeground, hoverFg: p.Foreground}
		if g.build(c.Key("tb-pane-open"), p, cvciArrowUpRight, T("threads.board.pane.openFull", "Open the full chat")).Clicked() {
			a.navigate(id) // the one way out of the board into the chat
		}
		mb := g.build(c.Key("tb-pane-more"), p, luEllipsis, T("chat.messageMenu.more", "More"))
		if mb.Clicked() {
			bb := mb.Bounds()
			a.sbOpenMenu(id, bb.X+bb.W, bb.Y+bb.H)
		}
		if g.build(c.Key("tb-pane-close"), p, luX, T("threads.board.pane.close", "Close")).Clicked() {
			a.tbClosePane()
		}
	})
}

// tbPaneStatus is the panel's chip: what the chat is doing, in a word.
func (a *App) tbPaneStatus(c *ui.Context, p *theme.Palette, id string) {
	T := i18n.T
	text, ink := "", p.MutedForeground
	ap, q := a.tbWaitsSplit(id)
	switch {
	case a.sbBusy(id):
		text = T("threads.board.pane.running", "Running")
	case ap > 0:
		text, ink = T("threads.board.wait.approvals", "Waiting for approval · {{count}}", "count", ap), hdsOrange500
	case q > 0:
		text, ink = T("threads.board.wait.questions", "Waiting for your answer · {{count}}", "count", q), hdsOrange500
	case a.ux26Failed(id):
		text, ink = T("threads.board.pane.failed", "The reply failed"), p.Destructive
	case a.threadUnread(id):
		text = T("sidebar.status.unread", "Unread reply")
	}
	if text == "" {
		if t := a.threadByID(id); t != nil && sbThreadMeta(t).GtdStatus == "done" {
			text = T("sidebar.gtd.done", "Done")
		}
	}
	if text == "" {
		return
	}
	ui.Row(c).Shrink(1).MinWidth(0).Height(18).Padding(0, 6.5).Radius(9).Background(p.Foreground.Alpha(.05)).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).MinWidth(0).Shrink(1).FontSize(textXs).LineHeight(lhXs).TextColor(ink).
			MaxLines(1).Ellipsis("…")
	})
}

// tbPaneChat builds the panel's thread as a split pane does: entered as
// openThread does without routing to it, under its own chat view state, and
// a.current put back before the frame goes on.
func (a *App) tbPaneChat(c *ui.Context, p *theme.Palette, id string) {
	pn := &a.tb.pane
	pc := &pn.pc
	if pc.ts == nil || a.states[id] != pc.ts {
		ts := a.state(id)
		ts.raiseEntryFence()
		a.fetchThread(id)
		pc.ts = ts
	}
	ts := pc.ts
	ts.usedAt = nowMs()
	routed := a.current
	a.cvSplitSwap(pc, id)
	prevRouted := a.routed
	a.routed = routed
	a.tb.paneBuilding = true
	a.chatOrBotIM(c, p, ts)
	ui.Column(c).Shrink(0).Padding(0, 9.1, 9.75, 9.75).Children(func() {
		a.cvIndAbove(c, p, ts)
		a.composer(c, p, false)
	})
	a.tb.paneBuilding = false
	a.routed = prevRouted
	moved := a.current // a build that navigated (openThread) wins
	a.cvSplitSwap(pc, routed)
	if moved != id {
		a.current = moved
	}
}

// tbPaneList gives the panel's conversation its own list state, as the side
// chat's dock tab has one: the board's panel and the chat's own list never
// share a scroll position.
func (a *App) tbPaneList(ts *threadState) *ui.ListState {
	if a.tb.pane.lists == nil {
		a.tb.pane.lists = map[string]*ui.ListState{}
	}
	ls := a.tb.pane.lists[ts.id]
	if ls == nil {
		ls = &ui.ListState{
			FollowEnd:       true,
			FollowAnimation: &ui.Smooth,
			FollowFrameRate: sfStreamFPS,
			Estimate:        cvRowEstimate,
		}
		a.tb.pane.lists[ts.id] = ls
	}
	if ls.Key == nil {
		ls.Key = func(i int) any { return ts.rowKey(i) }
	}
	return ls
}
