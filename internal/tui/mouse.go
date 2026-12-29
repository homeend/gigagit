package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// doubleClickWindow is how close two left-clicks on the same target must land
// to count as a double-click. A double-click acts as enter on that control.
const doubleClickWindow = 400 * time.Millisecond

// clickZone names the control a left-click landed on. The zone (plus the
// per-zone fields of clickTarget) is what must match between two presses for
// them to form a double-click.
type clickZone int

const (
	zoneNone clickZone = iota
	zonePanel
	zoneFilesTree
	zoneFilesCommits
	zoneLayer
	zoneActionMenu
)

// clickTarget identifies what a left-click landed on. The zero value never
// matches a real target.
type clickTarget struct {
	zone  clickZone
	panel panel // zonePanel
	row   int   // zonePanel / zoneFilesTree / zoneFilesCommits
	layer layer // zoneLayer: the popup's identity, so a stale record from a
	// closed popup can't pair with a click on the next one
}

// registerClick records a left-click on tgt and reports whether it completed a
// double-click. A completing click clears the record, so a triple-click starts
// a fresh cycle instead of firing enter twice.
func (m Model) registerClick(tgt clickTarget) (Model, bool) {
	if m.lastClick == tgt && time.Since(m.lastClickAt) <= doubleClickWindow {
		m.lastClick, m.lastClickAt = clickTarget{}, time.Time{}
		return m, true
	}
	m.lastClick, m.lastClickAt = tgt, time.Now()
	return m, false
}

// clickEnterLayer reports whether the top layer is a list-style control where a
// double-click may act as enter (enter is the row's primary, deliberate
// action). Text-entry popups stay excluded: enter SUBMITS there, and a stray
// double-click must never submit a form. The decision modal is excluded for the
// same reason — enter commits a decision option.
func clickEnterLayer(l layer) bool {
	switch v := l.(type) {
	case *repoPopup, *bookmarkPopup, *shelfPopup, *commandPalette, *pairOpPopup, *contentPopup:
		return true
	case *themeEditorPopup:
		// A list while browsing (enter opens the row's editor), a text field once
		// that editor is open (enter SAVES), a yes/no question while the reset
		// confirm is up — so it joins the safe set only in the first state, per
		// the rule above.
		return !v.editing && !v.confirming
	}
	return false
}

// rightClickMenuLayer reports whether the top layer handles "." itself (the
// full-screen readers open the action menu on it); right-click replays that
// key. Every other layer swallows the right button.
func rightClickMenuLayer(l layer) bool {
	switch l.(type) {
	case *historyView, *blameView, *diffView, *splitView:
		return true
	}
	return false
}

// handleMouse routes all mouse input. Precedence mirrors the key routing:
// the modal swallows everything; then the full-screen diff view; then
// the help window owns the wheel; under
// any other popup mouse input is ignored entirely (centered overlays —
// hit-testing the background would act on hidden state); then the files
// view's two sides; then the normal panels. Click-to-focus and wheel are
// ungated on running/loading (pure focus/selection movement, like the arrow
// keys). Two additions ride the same precedence: a right-click selects the row
// under the cursor and opens the . menu (a shortcut for ., never the only
// path — terminals differ on forwarding the right button), and a double
// left-click acts as enter on the active control. Both are key-synthesis
// (synthKey), so they can never drift from what the keys do — and they act on
// the control's own selected state, never on hidden background state.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// The agent console takes press, motion and release over its box (and a
	// drag it forwarded, wherever it goes) ahead of the press-only gate.
	nm, lost, ok := m.consoleMouse(msg)
	if ok {
		return nm, lost
	}
	if lost != nil { // the console ended a drag whose release was lost; the press is the panels'
		next, cmd := nm.handleMouse(msg)
		return next, tea.Batch(lost, cmd)
	}
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	wheel := 0
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		wheel = -m.wheelStep()
	case tea.MouseButtonWheelDown:
		wheel = m.wheelStep()
	}
	if m.modal != nil {
		return m, nil
	}
	// A process owns the keyboard; mouse is swallowed (v1), just below the modal.
	if m.proc != nil {
		return m, nil
	}
	// The action menu is an overlay above the whole layer stack (view.go draws
	// it over whatever is open), so it takes the mouse before any layer does.
	if m.actionMenu != nil {
		if wheel != 0 {
			m.actionMenu.move(wheel)
			return m, nil
		}
		if msg.Button == tea.MouseButtonLeft {
			// A click is positional: it moves the highlight to the row under
			// the pointer, and only a double-click ON THAT ROW runs it. The
			// old "double-click runs whatever is highlighted" ran a Delete
			// row after the user clicked Reply. A click off the rows (the
			// header, the hint, the frame) leaves the highlight alone.
			row := -1
			if i, ok := m.actionMenuRowAt(msg.Y); ok {
				m.actionMenu.sel = i
				row = i
			}
			var double bool
			if m, double = m.registerClick(clickTarget{zone: zoneActionMenu, row: row}); double && row >= 0 {
				return m.updateActionMenuKey(synthKey("enter"))
			}
		}
		if msg.Button == tea.MouseButtonMiddle {
			return m.updateActionMenuKey(synthKey("esc"))
		}
		return m, nil
	}
	// The layer stack (surfaces + centered popups) is above any content window;
	// surfaces (history/blame) are keyboard-only (v1) and popups swallow mouse
	// rather than hit-test the hidden background — except the help / `?` cheat-sheet
	// viewer (a contentPopup) and the review's Summary, which scroll with the
	// wheel. List-style popups
	// accept a double-click as enter; the full-screen readers accept a
	// right-click as `.`.
	if l := m.topLayer(); l != nil {
		if sv, ok := l.(*splitView); ok && m.actionMenu == nil {
			return m.splitMouse(sv, msg, wheel)
		}
		if cp, ok := l.(*contentPopup); ok && wheel != 0 {
			cp.move(wheel)
		}
		// The review's Summary is a pager too (it embeds the content popup).
		// In the copy mode the wheel moves the pager only, never the
		// character cursor — the next key brings the view back to it.
		if sp, ok := l.(*reviewSummaryPopup); ok && wheel != 0 {
			sp.move(wheel)
		}
		if fv, ok := l.(*fileViewer); ok && fv.ov != nil && msg.Button == tea.MouseButtonLeft && m.actionMenu == nil {
			return m.overviewClick(fv, msg.X, msg.Y)
		}
		if fv, ok := l.(*fileViewer); ok && wheel != 0 {
			// The preview's rule: the wheel moves the pager, never the cursor.
			rows, _ := fv.geom(m)
			fv.shownP().scrollBy(wheel, rows) // a review diff showing: its rows
		}
		if te, ok := l.(*themeEditorPopup); ok && wheel != 0 && !te.editing && !te.confirming {
			te.move(wheel)
		}
		if ml, ok := l.(*mdDiffLayer); ok && wheel != 0 {
			ml.scroll(m, wheel)
		}
		if dv, ok := l.(*diffView); ok {
			if wheel != 0 {
				dv.scrollBy(wheel, m.diffBodyRows())
				dv.carryCursor(m.diffBodyRows())
				dv.syncStackTitle()
			}
			// Left click on a body row places the cursor there (y 0 is the
			// header; the body starts at y 1). Fold rows are ignored. Not while
			// the . menu is open over the diff: that click belongs to the menu,
			// and the cursor it would move is hidden behind it.
			if msg.Button == tea.MouseButtonLeft && m.actionMenu == nil && msg.Y >= 1 && msg.Y <= m.diffBodyRows() {
				dv.setCursorDisp(dv.offset+msg.Y-1, m.diffBodyRows())
				// …and on the PANE the click landed in. The layer draws at
				// 0,0 and the two sides sit diffMargin columns in (centred
				// when [ui] file_width caps them), so msg.X less the margin
				// is the pane column; paneWFor mirrors diffPaneLines exactly.
				// A click on the │ separator leaves the side alone, and a live
				// selection is locked to its side, so only the row moves then.
				if !dv.lsel.on && !dv.cs.on { // a character selection is locked to its side too
					w, _ := m.overlayDims()
					gut := dv.gutter()
					paneW, x := dv.paneWFor(w, gut), msg.X-dv.diffMargin(w, gut)
					switch {
					case x < paneW:
						dv.onOld = true
					case x > paneW:
						dv.onOld = false
					}
				}
			}
			// A stack loads what the wheel brought near the viewport, as it
			// does after a key (diffView.update): the queue is pumped by
			// every move, or a wheel-read stack stops at "not loaded yet".
			if dv.stk != nil && (wheel != 0 || msg.Button == tea.MouseButtonLeft) {
				return m.pumpStack()
			}
		}
		if msg.Button == tea.MouseButtonLeft && clickEnterLayer(l) {
			var double bool
			if m, double = m.registerClick(clickTarget{zone: zoneLayer, layer: l}); double {
				nm, cmd := l.update(m, synthKey("enter"))
				return nm, cmd
			}
		}
		if msg.Button == tea.MouseButtonRight && rightClickMenuLayer(l) {
			nm, cmd := l.update(m, synthKey("."))
			return nm, cmd
		}
		// Middle-click = esc, on the same safe set: closing a reader or a
		// list popup loses nothing. Text-entry popups and the editors stay
		// inert — an accidental wheel-press must never discard typed input.
		ml, md := l.(*mdDiffLayer)
		md = md && !ml.search.typing && !ml.cs.on && !ml.jump.typing // a typed query or line, a selection: kept
		if msg.Button == tea.MouseButtonMiddle && (clickEnterLayer(l) || rightClickMenuLayer(l) || md) {
			nm, cmd := l.update(m, synthKey("esc"))
			return nm, cmd
		}
		return m, nil
	}
	// A docked agent console owns the Commits column (a maximised one the whole
	// body): the mouse there is swallowed (v1) rather than hit-testing the
	// HIDDEN commit list — the wheel scrolled it and dragged the reveal tooltip
	// across the terminal. Ahead of the files view, whose commits side is the
	// same hidden list. Mirrors the keyboard rule in updateConsoleKey.
	// A left click on the console is the one exception: it focuses the
	// console, as enter does (a click on a left panel takes focus away).
	if m.console != nil {
		if m.console.maximized {
			return m, nil
		}
		if p, ok := m.panelAt(msg.X, msg.Y); ok && p == panelCommits {
			if msg.Button == tea.MouseButtonLeft {
				return m.focusConsoleByClick(), nil
			}
			return m, nil
		}
	}
	if m.filesView != nil {
		return m.mouseInFilesView(msg, wheel)
	}
	// Middle-click at the base layout = esc (whatever esc currently does:
	// clear a filter, collapse a state) — esc isn't positional, so neither
	// is this.
	if msg.Button == tea.MouseButtonMiddle {
		return m.Update(synthKey("esc"))
	}

	p, ok := m.panelAt(msg.X, msg.Y)
	if !ok {
		return m, nil
	}
	if wheel != 0 {
		// Position-targeted: scroll the hovered panel, focus untouched.
		if n := m.panelLen(p); n > 0 {
			s := m.sel[p] + wheel
			if s > n-1 {
				s = n - 1
			}
			if s < 0 {
				s = 0
			}
			m.sel[p] = s
		}
		// Wheeling the commit list toward the end pages in more, like the
		// keyboard movement does.
		if p == panelCommits {
			return m.maybeLoadMoreCommits()
		}
		return m, nil
	}
	// Right-click: select what's under the cursor (same as a left click), then
	// open the . menu on it.
	if msg.Button == tea.MouseButtonRight {
		m.filterTyping = false
		if p != m.focus {
			m = m.rememberLeftFocus()
			m.focus = p
		}
		if idx, ok := m.panelRowAt(p, msg.Y); ok {
			m.sel[p] = idx
			if _, missing := m.missingAtCursor(); missing {
				return m.openActionMenu(), nil
			}
			if m.isHeadingRow(p, idx) {
				return m.clickHeading(p, idx)
			}
			if m.groupedPanel(p) {
				if nm, stop := m.switchForCursorRow("."); stop {
					return nm, nil
				} else {
					m = nm
				}
			}
		}
		return m.openActionMenu(), nil
	}
	if msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	// A click commits /-input mode the way enter does (the query stays):
	// otherwise focus would move while typing kept capturing keys for the
	// old panel.
	m.filterTyping = false
	// A click on the tab-bar line of a left-column slot switches to that tab
	// (and focuses it), mirroring ctrl+←/→. Off the tabs, the click falls
	// through to plain focus/selection below.
	if tp, ok := m.tabClickAt(p, msg.X, msg.Y); ok {
		return m.activateTab(tp), nil
	}
	if p != m.focus {
		m = m.rememberLeftFocus()
		m.focus = p
	}
	if idx, ok := m.panelRowAt(p, msg.Y); ok {
		m.sel[p] = idx
		if m.isHeadingRow(p, idx) {
			return m.clickHeading(p, idx) // a member heading: adopt into it (workspace_tabs.go)
		}
		if m.groupedPanel(p) {
			if nm, stop := m.switchForCursorRow("click"); stop { // another member's row: show it
				return nm, nil
			} else {
				m = nm
			}
		}
		// A second click on the same row within the double-click window acts
		// as enter on it (the first click already selected it).
		var double bool
		if m, double = m.registerClick(clickTarget{zone: zonePanel, panel: p, row: idx}); double {
			return m.Update(synthKey("enter"))
		}
	}
	return m, nil
}

// clickTree is a click's focus move onto the files tree. The tree shares
// the Commits column's focus with a console docked beside it, so the
// console's "focus left the column" step-out never sees it: a focused
// console steps out here, as ctrl+] would, and the keys are gg's again.
func (m Model) clickTree() Model {
	if m.console != nil && m.console.focused {
		m = m.unbindConsole()
	}
	return m.focusTree()
}

// mouseInFilesView routes mouse input while the commit files view is open:
// the left column is the tree box (border y=1, title y=2, windowed rows
// from y=3), the right column the normally-rendered Commits panel. Wheel
// and click both target whatever is under the cursor; commit-side selection
// changes go through the follow-live path (clamped, deduped, one reload).
// Right-click selects then opens the . menu; a double left-click on the same
// row acts as enter.
func (m Model) mouseInFilesView(msg tea.MouseMsg, wheel int) (tea.Model, tea.Cmd) {
	g := m.layout()
	inTree := g.leftW > 0 && msg.X < g.leftW && msg.Y >= 1 && msg.Y < 1+g.bodyH
	inCommits := false
	if p, ok := m.panelAt(msg.X, msg.Y); ok && p == panelCommits {
		inCommits = true
	}
	switch {
	case msg.Button == tea.MouseButtonMiddle:
		// Middle-click = esc: close the files view through the normal esc
		// path (not positional — anywhere over the view counts).
		return m.Update(synthKey("esc"))
	case wheel != 0 && inTree:
		m.filesView.move(wheel)
	case wheel != 0 && inCommits:
		// Route through moveListUnderFilesView so the wheel scrolls whatever owns
		// the right column: a live file preview (pager) or a stash list, falling
		// back to the commit list — never reloading a commit under an open preview.
		return m.moveListUnderFilesView(wheel)
	case msg.Button == tea.MouseButtonLeft && inTree:
		m = m.clickTree()
		i := msg.Y - 3 // box top (y=1) + border + title line
		if i >= 0 && i < m.filesPageRows() {
			vis := m.filesView.visible()
			if idx := windowStart(len(vis), m.filesPageRows(), m.filesView.sel) + i; idx < len(vis) {
				m.filesView.sel = idx
			}
		}
		var double bool
		if m, double = m.registerClick(clickTarget{zone: zoneFilesTree, row: m.filesView.sel}); double {
			return m.Update(synthKey("enter"))
		}
	case msg.Button == tea.MouseButtonLeft && inCommits:
		m = m.focusRight()
		if idx, ok := m.panelRowAt(panelCommits, msg.Y); ok {
			var double bool
			if m, double = m.registerClick(clickTarget{zone: zoneFilesCommits, row: idx}); double {
				// Same row twice: the first click already moved the selection,
				// so the delta is 0 and this is a plain enter on it.
				return m.Update(synthKey("enter"))
			}
			return m.moveCommitUnderFilesView(idx - m.sel[panelCommits])
		}
	case msg.Button == tea.MouseButtonRight && inTree:
		m = m.clickTree()
		i := msg.Y - 3
		if i >= 0 && i < m.filesPageRows() {
			vis := m.filesView.visible()
			if idx := windowStart(len(vis), m.filesPageRows(), m.filesView.sel) + i; idx < len(vis) {
				m.filesView.sel = idx
			}
		}
		return m.openActionMenu(), nil
	case msg.Button == tea.MouseButtonRight && inCommits:
		m = m.focusRight()
		if idx, ok := m.panelRowAt(panelCommits, msg.Y); ok {
			nm, cmd := m.moveCommitUnderFilesView(idx - m.sel[panelCommits])
			return nm.(Model).openActionMenu(), cmd
		}
		return m.openActionMenu(), nil
	}
	return m, nil
}
