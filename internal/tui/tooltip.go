package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// st().tooltip highlights the inline full-text reveal drawn over a truncated
// row. Distinct from st().selectedRow (reverse video): black on yellow reads
// as an annotation layered over the UI.

// tooltip returns the styled line and overlay position of the full-text reveal
// for the focused panel's selected row, when that row is truncated in its
// panel. The reveal is drawn inline on the row's own line and overflows the
// panel's right border (up to the screen edge), so it never covers the panel's
// top bar. ok is false when nothing should be shown. Geometry comes from the
// same layout()/panelView/windowRows sources the renderer uses, so the two
// cannot drift.
func (m Model) tooltip() (lines []string, x, y int, ok bool) {
	// The commit files tree is a separate left-column slot (not a panel). When
	// its side is focused it owns the selection, so reveal its truncated row.
	if m.filesView != nil && m.filesTreeFocused {
		return m.filesTreeReveal()
	}
	// The file preview owns the right column (it replaced the Commits panel) and
	// is a content pager with no truncated-row reveal of its own. Without this the
	// panel branch below would surface the hidden commit row's reveal — a long
	// commit subject that shifts left and lands over the file tree. (Reached only
	// when the preview, not the tree, is focused; the tree-focused path returned
	// above.)
	if m.filesPreview != nil {
		return nil, 0, 0, false
	}
	// An agent console docked in the Commits column hides the Commits panel the
	// same way; the hidden commit row's reveal would land as a strip across the
	// terminal. The left panels stay on screen beside it and reveal as ever (a
	// session's row is read there with its console open), unless it is maximised.
	if m.console != nil && (m.focus == panelCommits || m.console.maximized) {
		return nil, 0, 0, false
	}
	// The stash list owns the right column the same way, hiding the Commits
	// panel — but the left panels stay visible and focusable (← releases focus
	// there), so only a panelCommits focus is suppressed: it would reveal the
	// HIDDEN commit row's text over the stash box.
	if m.stashView != nil && m.focus == panelCommits {
		return nil, 0, 0, false
	}
	// While the files view's tree side is focused, the commits selection is
	// not the active row — describing it would be misleading.
	if !m.panelFocused(m.focus) {
		return nil, 0, 0, false
	}
	// The reveal only makes sense in cutoff mode. In wrap the row is already
	// fully visible across wrapped lines; in scroll the user pans to read it.
	if m.dispModes[m.focus] != modeCutoff {
		return nil, 0, 0, false
	}
	g := m.layout()
	p := m.focus
	boxH := g.boxH[p]
	if boxH <= 0 {
		return nil, 0, 0, false
	}
	idx := m.displayIndices(p)
	sel := m.sel[p]
	if len(idx) == 0 || sel < 0 || sel >= len(idx) {
		return nil, 0, 0, false
	}
	// Only the selected row is materialized (the Commits panel styles rows
	// lazily; fetching all of them here would re-introduce the per-frame cost).
	l := m.listFor(p)
	rowSel := l.Row(idx[sel])
	// A panel may supply an UN-elided parallel row (the Commits panel does, for
	// the trimmed branch-name column). When it differs from the displayed row,
	// reveal it even if the row otherwise fits; the displayed row still contains
	// the … so the plain truncation check below would miss it.
	content := rowSel
	if fr, ok := l.(fullRower); ok {
		if full := fr.Full(idx[sel]); full != content {
			content = full
		}
	}
	boxW := g.leftW
	if p == panelCommits {
		boxW = g.rightW
	}
	innerW := boxW - 4 // mirrors renderPanel: border (2) + padding (2)
	if content == rowSel && !rowTruncated("> "+rowSel, innerW) {
		return nil, 0, 0, false // shown in full and nothing extra to reveal
	}
	rowsCap := boxH - 3 // mirrors renderPanel: borders + label line
	if rowsCap < 1 {
		return nil, 0, 0, false
	}
	selInWin := sel - windowStart(len(idx), rowsCap, sel)
	origin := g.pos[p]
	rowY := origin.y + 2 + selInWin // top border + label line

	if g.w < 1 {
		return nil, 0, 0, false
	}
	// The decision above (using Full, which carries the graph + padded identity)
	// settles WHEN to reveal. A panel may offer a compact text-only reveal for
	// WHAT to draw — the Commits panel does, so its graph lanes and identity
	// padding don't end up in the reveal strip.
	reveal := content
	if tr, ok := l.(textRevealer); ok {
		if t := tr.TextReveal(idx[sel]); t != "" {
			reveal = t
		}
	}
	lead := ""
	if m.compareSetDisplayIndices(p)[sel] {
		lead = "◉ " // renderPanel's prefixes: the strip covers the row's own
	} else if m.markedDisplayIndices(p)[sel] {
		lead = "◆ "
	}
	line, x := revealLine(lead, reveal, origin.x+2, innerW, g.w)
	return []string{line}, x, rowY, true
}

// revealPad is the breathing-room margin (columns of blank highlight) kept on
// each side of the revealed text whenever the strip is wider than the text, so
// the tooltip text is never flush against the underlying text it overflows onto.
// It is dropped only when the text fills (or exceeds) the whole viewport, where
// nothing shows underneath anyway.
const revealPad = 2

// revealLine builds the styled inline reveal for a row whose full text is
// `content`, displayed at column `contentEdge` in a window of inner width
// `innerW` on a `screenW`-wide viewport, and returns the line plus its start
// column. Shared by the panel reveal and the files-tree reveal (never a floating
// strip, which covered the panel's top bar when the top row was selected).
//
// lead, when not empty, is the row's mark (revealPad columns): it takes the
// place of the leading margin, so a marked row still reads as marked.
//
// Geometry:
//   - Width is the text plus a revealPad margin on each side, but never narrower
//     than the window's inner width — so a short trimmed reveal still covers the
//     selected-row reverse-video highlight beneath (which spans that inner width).
//   - It is anchored to where the original truncated text sits: if that text ends
//     at the viewport's right edge (the right-hand Commits panel) the strip's
//     RIGHT edge pins there and it grows LEFT; otherwise its LEFT edge pins to
//     where the text starts (left panels / files tree) and it grows RIGHT. Either
//     way it may spill across neighbouring windows.
//   - It never exceeds the viewport. When the text itself is wider than the
//     viewport the strip fills the full width and the text is clipped with … (no
//     margin — nothing shows underneath); when only the margins don't fit they
//     are dropped. Single line, never wrapped.
func revealLine(lead, content string, contentEdge, innerW, screenW int) (line string, x int) {
	t := lipgloss.Width(content)
	visEnd := contentEdge + innerW // column just past where the truncated original text ends

	revealW := t + 2*revealPad
	if revealW < innerW {
		revealW = innerW // floor: cover the selected-row highlight for a short reveal
	}

	if lead == "" {
		lead = strings.Repeat(" ", revealPad)
	}
	body := lead + content // leading margin; padRight adds the trailing one
	if revealW >= screenW {
		revealW = screenW
		if t >= screenW {
			body = truncate(content, screenW) // text overflows the viewport: fill it, … at the edge, no margin
		} else {
			body = content // text fits but the margins don't: drop them
		}
	}

	if screenW-visEnd <= contentEdge {
		x = visEnd - revealW // right-anchored: the strip ends where the original text ends
	} else {
		x = contentEdge // left-anchored: the strip starts where the original text starts
	}
	if x+revealW > screenW {
		x = screenW - revealW
	}
	if x < 0 {
		x = 0
	}
	return st().tooltip.Render(padRight(body, revealW)), x
}

// filesTreeReveal builds the inline reveal for the commit files tree's selected
// row when it is truncated in the left column. The tree is a separate slot, so
// its geometry is computed here (mirroring renderFilesView) rather than from the
// panel layout. Returns ok=false when nothing should be revealed.
func (m Model) filesTreeReveal() (lines []string, x, y int, ok bool) {
	p := m.filesView
	if p == nil {
		return nil, 0, 0, false
	}
	// Reveal only in cutoff mode (wrap shows the row in full; scroll pans to it).
	if p.mode != modeCutoff {
		return nil, 0, 0, false
	}
	vis := p.visible()
	if len(vis) == 0 || p.sel < 0 || p.sel >= len(vis) {
		return nil, 0, 0, false
	}
	g := m.layout()
	if g.w < 1 || g.leftW < 5 {
		return nil, 0, 0, false
	}
	innerW := g.leftW - 4 // mirrors renderFilesView: border (2) + padding (2)
	content := vis[p.sel].text
	if !rowTruncated("> "+content, innerW) {
		return nil, 0, 0, false // the row is shown in full
	}
	// The same geometry renderFilesView paints with: the box top is screen row
	// 1 (the header is row 0), then its border, the chrome lines (title, date,
	// search) and the rows — the sticky heading line first.
	geom := filesGeometry(vis, p.sel, m.filesRowsCap(g.bodyH))
	rowY := 1 + 1 + m.filesChromeLines() + geom.cursorLine()
	line, x := revealLine("", content, 2, innerW, g.w) // left column content edge = 2
	return []string{line}, x, rowY, true
}

// wrapWidth greedily wraps s into display-width-aware lines of at most w
// columns, capped at maxLines. If content remains past the cap, the last
// line is re-truncated to end in …
func wrapWidth(s string, w, maxLines int) []string {
	if w < 1 {
		w = 1
	}
	var out []string
	r := []rune(s)
	for len(r) > 0 && len(out) < maxLines {
		n, width := 0, 0
		for n < len(r) {
			cw := lipgloss.Width(string(r[n]))
			if width+cw > w {
				break
			}
			width += cw
			n++
		}
		if n == 0 {
			n = 1 // a single glyph wider than w: emit it rather than loop forever
		}
		out = append(out, string(r[:n]))
		r = r[n:]
	}
	if len(r) > 0 && len(out) > 0 {
		// Remainder exists: force an ellipsis onto the (full-width) last line.
		out[len(out)-1] = truncate(out[len(out)-1]+string(r), w)
	}
	return out
}
