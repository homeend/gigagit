package tui

import (
	"context"
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/syntax"
	"github.com/homeend/gigagit/internal/textdiff"
)

// diffContext is the equal lines kept on each side of a change in partial
// mode; diffLead is the context kept above a change a jump lands on.
const (
	diffContext = 3
	diffLead    = 3
)

// longMode is how the diff view shows lines wider than a pane. The zero value
// (scroll) is the default. z cycles scroll → wrap → truncate → scroll.
type longMode int

const (
	longScroll   longMode = iota // horizontal pan (←/→), the default
	longWrap                     // word-wrap across display rows
	longTruncate                 // cut with a trailing …
)

// diffView is the open full-screen side-by-side viewer; nil = closed.
// offset is the free-scroll viewport; curLine is the independent line
// cursor (see diff_cursor.go) — arrows/wheel move only the former, j/k/pgup/
// pgdown/home/end/n/p move the latter and scroll minimally to follow it.
type diffView struct {
	// mdAutoTag is the load tag [ui] rendered_diff last acted on for this
	// view (md_file.go autoRenderedDiff): once per file opened.
	mdAutoTag  string
	title      string         // file path, shown in the header
	context    string         // "HEAD → working tree" or "@ <short-hash> <subject>"
	rev        string         // commit-ish the NEW side came from; "" = working tree (used by h→history)
	compare    bool           // two-sided compare (title is "a ↔ b", not a path): no single focused file to bookmark/shelve
	notice     string         // shown in place of an empty body (an empty shelved file); "" = none
	full       []textdiff.Row // immutable aligned rows (the comparison result)
	fullBlocks []int          // immutable change-block starts into full
	// oldTok/newTok alias the (shared, cached) domain.Diff runs — READ-ONLY.
	oldTok [][]syntax.Tok // syntax runs per OLD source line (index = LeftNo-1); nil = plain
	newTok [][]syntax.Tok // syntax runs per NEW source line (index = RightNo-1); nil = plain
	// oldSum/newSum name the bytes this view shows (domain.Diff's sums):
	// colours that arrive later apply only to the same bytes. tokReq is the
	// load's Request while its colours are still to come (a TokDefer load
	// left a big side plain); tokCancel stops that colouring when the view
	// is replaced or closed.
	oldSum, newSum string
	tokReq         *domain.Request
	tokCancel      context.CancelFunc
	partial        bool       // mode: collapse unchanged runs (false = full)
	long           longMode   // mode: how lines wider than a pane are shown (default scroll)
	hOffset        int        // scroll mode: horizontal pan column (0 = left edge)
	maxCell        int        // scroll mode: widest cell width (pan clamp); set by relayout
	width          int        // overlay width at last layout (0 = unset → wrap-off)
	fw             int        // [ui] file_width, set by Model.Update (syncDiffWidths): each side's text cap; <= 0 = none
	lines          []diffLine // logical (mode) stream that relayout consumes (diff_stack.go)
	blocks         []int      // change-block starts into lines
	disp           []dRow     // display rows: what offset indexes and render draws
	dispBlocks     []int      // change-block starts as display-row indices (jump targets)
	lineStart      []int      // logical line index → its first display-row index
	offset         int        // top visible display row
	truncated      bool       // alignment skipped (size guard)
	binary         bool
	tooLarge       bool
	// A binary pair whose sides decode as images (diff_images.go): the
	// shrunk images, their info lines, the layout and, one at a time, which
	// side shows. imgKey/imgLines cache the painted lines for one box.
	imgOld, imgNew         image.Image
	imgOldInfo, imgNewInfo string
	imgLayout              imgLayout
	imgShowOld             bool
	imgKey                 string
	imgLines               []string
	loading                bool
	err                    error
	cur                    int // focused change-block index (the "X" in change X/N); set only by n/p/wrap/mode-toggle
	curLine                int // cursor: index into lines (never a display row; never a fold) — see diff_cursor.go
	// onOld is the SIDE the line cursor sits on: false = the new (right) pane,
	// which is where a view opens. alt+←/→ flip it (spec §4.7). It decides
	// which cell wears the marker, which text Copy line / a selection copies,
	// which number the header names, and which review-note anchor comes first.
	// false as the zero value is deliberate: every constructor and the
	// diffViewWith test fixture get the right default with no edit.
	onOld bool
	// lsel is the line selection over v.lines (space/space/enter). Cleared by
	// rebuild(), by ctrl+w's relayout and by a diffMsg reload — anything that
	// changes what a line index MEANS — but never by a resize or a search key.
	// stk is the stacked view's state (diff_stack.go): nil = today's
	// single-file view, and every field above then means what it always did.
	// When set, v.lines is spliced from stk.files and the per-file rows /
	// syntax runs live on each stackFile, not on full/oldTok/newTok.
	stk *diffStack
	// stackHold is where the cursor was before a rebuild that keeps the same
	// files (f, ctrl+w): stacked, the row's line numbers cannot re-find it,
	// because every file has a line 12. Captured by cursorRow's callers
	// through holdStackAnchor.
	stackHold stackAnchor
	lsel      lineSel
	// selKept is the stack's selection as last held, UNCLAMPED, and selKeptAt
	// the lsel restoreSel made from it: while lsel is still that value, a
	// re-splice holds selKept again instead of re-reading ends a fold parked
	// on a header — so folding a file and unfolding it gives the range back.
	selKept   selHold
	selKeptAt lineSel
	// cs is the character selection (charsel.go, spec 2026-10-10) over the
	// CURSOR SIDE's lines; stacked, over ONE element's lines (csFile, its
	// first line csBase — the model's row 0). csPage is the body height the
	// last key saw (pgup/pgdn). Left with the line selection wherever the
	// line indexes change meaning (rebuild, relayout, a reload).
	cs     textSel
	csBase int
	csFile int
	csPage int
	// csLong is the long-line mode v found in truncate: a cut line would let
	// the character cursor walk past what the pane shows, so the mode runs
	// the view in scroll (the pane pans with the cursor) and puts csLong
	// back when it ends (charEnded). csSwapped says there is one to put back.
	csLong    longMode
	csSwapped bool
	wrapArm   wrapDir    // boundary press primed a wrap-around (see wrapDir); cleared on any other key
	fileArm   fileArmDir // top/bottom press primed a step to the prev/next file; cleared on any other key
	// noteVisited: a }/{ jump (or a file step's landing) has put the cursor on
	// one of THIS file's notes. Until then a jump that finds nothing beyond the
	// cursor falls back to the file's first/last note (see jumpNote) — a fresh
	// diff opens on its first change block, which can sit below a note.
	noteVisited bool
	zCycle      cursorAlign // the alignment the NEXT z applies (center → top → bottom); reset by any other key
	// notes are the resolved review notes for this view's address, loaded
	// asynchronously (notesLoadedMsg) and re-loaded after every mutation and
	// srcNotes refresh. relayout turns them into synthetic display rows;
	// nothing here ever touches the shared cached textdiff rows.
	notes []domain.ResolvedNote
	// rangeNotes also draws the notes written in a range review. A commit's
	// own diff leaves them to the review (domain.PlainNotes); View all notes
	// opens a note where it is stored, so its diff sets this.
	rangeNotes bool
	// hideAgent mirrors Model.notesAgentOff onto the view, because relayout
	// (called by rebuild, ctrl+w and every resize) has no Model to ask.
	hideAgent bool
	// collapsed folds a thread (by root id) to one row; o toggles the thread at
	// the cursor, O all of them. View state only — nothing is stored. A forge
	// thread its reviewers resolved starts collapsed, ONCE: collapseSeeded
	// remembers which ids were already seeded, so a notes reload (a comment
	// re-poll, a mutation) never re-folds what the user opened.
	collapsed      map[string]bool
	collapseSeeded map[string]bool
	// noteAddr is the address notes on THIS view hang off — the pair of texts
	// domain.noteSideLines will re-read for the sweep. Stamped by the loader
	// that knows which two sides it is comparing, never derived from Model
	// state at key time: a staged diff and an unstaged diff of the same path
	// look identical to the focus, yet name different old sides. A zero value
	// (Path == "") means "no address": notes are inert on this view, which is
	// what every two-sided compare loader leaves behind (a comparison's old
	// side is the compared revision, which no stored address can name).
	noteAddr model.FileAddress
	// previewSet is non-nil when this diff is one file of a MERGE PREVIEW
	// (target...source). It changes three things and nothing else: notes are
	// gathered along the branch (PreviewNotesFor) rather than read off the
	// tip alone, the old side is not addressable (the merge base is nobody's
	// stored old side), and a stale note renders as "outdated" — in a preview
	// that is the expected state, not an edge case. noteAddr still names the
	// TIP, so every other note surface works unchanged.
	previewSet *domain.PreviewNoteSet
	// cmp is set by the two-sided compare loader: the two endpoints it read
	// and the file's path on each side. It is what `L` builds a link from on a
	// compare that carries no note address (compareLinkText); notes stay inert.
	// Like noteAddr it is the LOADER's stamp, never Model state at key time —
	// a link compare's row may read its own sources (compareSides).
	cmp *compareStamp
	// reviewID is set when this diff was opened from the review view: its
	// notes are that review's (domain.ReviewNotesFor, read-only), never the
	// store's (stampReviewNotes).
	// forgePR is the pull request whose diff this is (0 = none): note boxes
	// wear their sync mark and group bar only there (plan 3, T3). Stamped
	// when the notes arrive (notesLoadedMsg / stackNotesMsg).
	forgePR  int
	reviewID string
	// search is the in-view text search (spec §4.3). It is per VIEW, not per
	// file: stepping to another file (N/P, home/end) replaces the whole
	// diffView, so the query does not follow — the new file is a new search.
	search textSearch
	jump   lineJump // the go-to-line prompt (linejump_diff.go)
	// searchOrig is the view state a live search will restore if esc cancels it.
	searchOrig diffOrigin
	// sanLeft/sanRight are the per-logical-line DISPLAY strings the search
	// matches against (sanitizeLine of the raw side; identical to what the
	// panes paint). Built lazily on the first search and dropped by rebuild,
	// which is the only thing that changes v.lines.
	sanLeft  []string
	sanRight []string
}

// diffOrigin is where a live search started: the cursor line, the vertical
// scroll and the horizontal pan, restored verbatim when esc cancels.
type diffOrigin struct{ curLine, offset, hOffset int }

// wrapDir records that a change-navigation key hit a boundary and primed a
// wrap-around: the next same-direction press jumps to the far end. Cleared by
// any other key (reset at the top of updateDiffViewKey).
type wrapDir int

const (
	wrapNone    wrapDir = iota
	wrapToStart         // at the last change: next n/ctrl+↓ wraps to the first
	wrapToEnd           // at the first change: next p/ctrl+↑ wraps to the last
)

// wrapCue is the header prompt shown while a wrap-around is primed ("" = none).
func wrapCue(d wrapDir) string {
	switch d {
	case wrapToStart:
		return i18n.T("↻ n again → top")
	case wrapToEnd:
		return i18n.T("↻ p again → bottom")
	}
	return ""
}

// dRow is one display row: a fold marker, or one (possibly continuation) slice
// of an aligned Row. line is the source index into v.lines (resize re-anchor).
// When wrap is off, a dRow carries the whole row (left/right unset) and the
// renderer draws it through diffCell; when wrap is on, left/right hold this
// row's pre-wrapped slice of each side.
type dRow struct {
	line  int          // source logical-line index
	fold  int          // >0: a fold separator of N unchanged lines (whole width)
	row   textdiff.Row // the source aligned row (Kind / gutter numbers / gap)
	left  cellSeg      // wrap-on: this display row's left slice (zero = blank)
	right cellSeg      // wrap-on: right slice
	first bool         // first display row of the source line (gutter shows here)

	note     *noteLine // non-nil: a synthetic note row belonging to `line`
	noteMark bool      // fold row: a note hides under this fold (◆ on the rule)
	kind     lineKind  // stacked: a header / placeholder row (lineBody = an ordinary row)
	file     int       // stacked: the row's file index into diffStack.files
}

// rebuild recomputes the logical (mode) stream, then the display stream, and
// re-finds a committed search over it.
func (v *diffView) rebuild() {
	v.rebuildLines()
	v.refindAfterRebuild()
}

// rebuildLines is rebuild WITHOUT the search re-find. A stack's loader rebuilds
// the stream first and remaps the cursor second (a file arriving above the
// reader shifts every index below it), and a re-find in between would measure
// from a line index the new stream no longer means — the current hit would snap
// to whatever hit is nearest the OLD cursor line.
func (v *diffView) rebuildLines() {
	v.sanLeft, v.sanRight = nil, nil // the line stream is about to change
	if v.stk != nil {
		// A stack re-splices for things that leave every file's own lines
		// alone — a file arriving, a fold, notes landing — so the selection
		// follows its lines by (file, line in file), like the cursor. What
		// DOES change a file's lines (f, a fold opened for a note) clears it
		// itself after the rebuild.
		held := v.holdSel()
		v.lsel.clear()
		// The character selection lives in ONE element: it survives a
		// re-splice that leaves that element's lines alone (another file
		// arriving, a fold elsewhere) at the element's new base, and leaves
		// when the element itself changed (its own file arrived).
		cs, csFile := v.cs, v.csFile
		lo0, hi0 := v.fileLineRange(csFile)
		v.cs.leave()
		v.spliceStack() // the stack builds its own lines/blocks from its files
		v.relayout(v.width)
		v.restoreSel(held)
		if cs.on {
			if lo, hi := v.fileLineRange(csFile); hi-lo == hi0-lo0 {
				v.cs, v.csBase = cs, lo
			}
		}
		if v.charEnded() {
			v.relayout(v.width)
		}
		return
	}
	v.lsel.clear() // …and so do the line indexes it holds
	v.cs.leave()
	v.charEnded() // before the relayout below: the reader's long-line mode back
	if v.partial {
		lines, blocks := textdiff.Collapse(v.full, v.fullBlocks, diffContext)
		v.lines, v.blocks = wrapLines(lines), blocks
	} else {
		v.lines = wrapLines(textdiff.Expand(v.full))
		v.blocks = v.fullBlocks
	}
	v.relayout(v.width)
}

// relayout builds the display-row stream (disp/dispBlocks) from the logical
// lines for the current wrap mode and width. With no notes, wrap off (or width
// unset) is a 1:1 mapping — disp mirrors lines, dispBlocks == blocks — so
// rendering and navigation are byte-identical to the pre-wrap view. Wrap on
// expands each aligned row to max(leftSegs, rightSegs) display rows. Review
// notes append their synthetic rows after each line's content rows (and mark
// the fold that hides their anchor), so a view carrying notes is no longer 1:1.
func (v *diffView) relayout(width int) {
	v.width = width
	v.disp = v.disp[:0]
	v.dispBlocks = v.dispBlocks[:0]
	if cap(v.lineStart) >= len(v.lines) {
		v.lineStart = v.lineStart[:len(v.lines)]
	} else {
		v.lineStart = make([]int, len(v.lines))
	}

	gut := v.gutter()
	paneW := v.paneWFor(width, gut)
	tw := paneW - gut - 1
	if tw < 1 {
		tw = 1
	}

	byLine, foldMark := v.noteRowIndex()

	for li := range v.lines {
		v.lineStart[li] = len(v.disp)
		ln := v.lines[li]
		switch {
		case ln.kind != lineBody:
			// A stack's header / placeholder line: one full-width display row,
			// painted by stackRow.
			v.disp = append(v.disp, dRow{line: li, kind: ln.kind, file: ln.file, first: true})
		case ln.Fold > 0:
			v.disp = append(v.disp, dRow{line: li, fold: ln.Fold, noteMark: foldMark[li], first: true})
		case v.long != longWrap || width <= 0:
			v.disp = append(v.disp, dRow{line: li, row: ln.Row, first: true})
		default:
			ot, nt := v.toksFor(li)
			leftSegs := wrapSide(ln.Row.Left, ln.Row.LeftSpans, tokAt(ot, ln.Row.LeftNo), ln.Row.Kind, false, tw)
			rightSegs := wrapSide(ln.Row.Right, ln.Row.RightSpans, tokAt(nt, ln.Row.RightNo), ln.Row.Kind, true, tw)
			h := len(leftSegs)
			if len(rightSegs) > h {
				h = len(rightSegs)
			}
			if h < 1 {
				h = 1
			}
			for k := 0; k < h; k++ {
				v.disp = append(v.disp, dRow{line: li, row: ln.Row, first: k == 0,
					left: segAt(leftSegs, k), right: segAt(rightSegs, k)})
			}
		}
		// The line's note rows close its block: the next logical line starts
		// after them, so lineStart, the cursor range and the block jumps all
		// keep pointing at content rows only.
		for i := range byLine[li] {
			nl := byLine[li][i]
			v.disp = append(v.disp, dRow{line: li, row: ln.Row, note: &nl})
		}
	}

	for _, b := range v.blocks {
		if b >= 0 && b < len(v.lineStart) {
			v.dispBlocks = append(v.dispBlocks, v.lineStart[b])
		}
	}
	// cur names a change in THIS list: a shorter one (f collapsing a run, a
	// stack folding a file, a file dropping out of a working-tree stack) must
	// not leave it pointing past the end — every reader of dispBlocks[cur]
	// would be indexing out of range.
	if v.cur >= len(v.dispBlocks) {
		v.cur = len(v.dispBlocks) - 1
	}
	if v.cur < 0 {
		v.cur = 0
	}
	if v.long == longScroll {
		v.maxCell = maxCellWidth(v.lines)
		v.clampHOffset()
	}
	v.scroll(0, 1) // clamp offset into the new range (body-agnostic floor)
}

// clampHOffset keeps the horizontal pan within [0, maxCell - tw].
func (v *diffView) clampHOffset() {
	max := v.maxCell - v.textWidth()
	if max < 0 {
		max = 0
	}
	if v.hOffset > max {
		v.hOffset = max
	}
	if v.hOffset < 0 {
		v.hOffset = 0
	}
}

// wrapSide sanitizes+wraps one side of a row into ≤tw segments, or returns nil
// for a gap side (the absent side of an Add/Del) so the renderer draws filler.
func wrapSide(text string, spans []textdiff.Span, toks []syntax.Tok, kind textdiff.Kind, right bool, tw int) []cellSeg {
	if (!right && kind == textdiff.Add) || (right && kind == textdiff.Del) {
		return nil
	}
	disp, emph, cls := sanitizeCell(text, spans, toks)
	return wrapCells(disp, emph, cls, tw)
}

// segAt returns the kth segment or a blank cellSeg (a present-but-shorter side
// renders blank past its last segment).
func segAt(segs []cellSeg, k int) cellSeg {
	if k < len(segs) {
		return segs[k]
	}
	return cellSeg{}
}

// paneWFor is one side's width in a frame width columns wide whose gutter is
// gut: half the frame, at most the gutter, its space and [ui] file_width
// columns of text (v.fw) — on a wide screen the two sides sit together,
// centred (diffMargin), never across the whole frame. Every pane width —
// layout, render, notes, the character selection, the mouse — is this.
func (v *diffView) paneWFor(width, gut int) int {
	p := max((width-1)/2, 4)
	if v.fw > 0 {
		p = min(p, gut+1+v.fw)
	}
	return p
}

// diffMargin is the left margin centring both sides (2·paneW + the │) in a
// frame width columns wide.
func (v *diffView) diffMargin(width, gut int) int {
	return max((width-(2*v.paneWFor(width, gut)+1))/2, 0)
}

// textWidth is one pane's text column count — the pane minus the gutter and
// its separating space. relayout and clampHOffset do this same arithmetic;
// this is the shared copy the search's pan uses.
func (v *diffView) textWidth() int {
	paneW := v.paneWFor(v.width, v.gutter())
	tw := paneW - v.gutter() - 1
	if tw < 1 {
		tw = 1
	}
	return tw
}

// searchLines is what the in-view search matches: the VISIBLE logical lines as
// the display strings the panes paint, so a hit's offsets are already the
// painter's offsets. Partial mode's folded rows are not in v.lines and are
// therefore not searched — this is an in-view search (spec §4.3).
//
// A row whose two sides carry the same text (Same) is searched on the RIGHT
// only: searching both would make ] stop twice on one piece of text.
func (v *diffView) searchLines() []searchLine {
	if v.sanLeft == nil {
		v.sanLeft = make([]string, len(v.lines))
		v.sanRight = make([]string, len(v.lines))
		for i, ln := range v.lines {
			if !ln.isBody() {
				continue
			}
			v.sanLeft[i] = sanitizeLine(ln.Row.Left)
			v.sanRight[i] = sanitizeLine(ln.Row.Right)
		}
	}
	out := make([]searchLine, 0, len(v.lines))
	for i, ln := range v.lines {
		if !ln.isBody() {
			continue
		}
		switch ln.Row.Kind {
		case textdiff.Del:
			out = append(out, searchLine{row: i, side: 0, text: v.sanLeft[i]})
		case textdiff.Add:
			out = append(out, searchLine{row: i, side: 1, text: v.sanRight[i]})
		case textdiff.Changed:
			out = append(out, searchLine{row: i, side: 0, text: v.sanLeft[i]})
			out = append(out, searchLine{row: i, side: 1, text: v.sanRight[i]})
		default: // Same
			out = append(out, searchLine{row: i, side: 1, text: v.sanRight[i]})
		}
	}
	return out
}

// searchPos is where ] and [ measure from: the current hit while the cursor
// still sits on its row (so ] steps OFF it), else the head of the cursor line
// (so ] finds the first hit on the line the user just walked to).
func (v *diffView) searchPos() searchPos {
	if v.search.cur >= 0 && v.search.cur < len(v.search.hits) {
		if h := v.search.hits[v.search.cur]; h.row == v.curLine {
			return searchPos{row: h.row, side: h.side, col: h.start}
		}
	}
	return searchPos{row: v.curLine, side: 0, col: -1}
}

// goToHit selects hits[i]: the cursor moves to its line, the view scrolls
// minimally to show it, and in scroll mode the pane pans so the hit's columns
// are on screen (a hit hidden past the right edge is no hit at all).
func (v *diffView) goToHit(i, body int) {
	if i < 0 || i >= len(v.search.hits) {
		return
	}
	h := v.search.hits[i]
	v.search.cur = i
	v.setCursorLine(h.row, body)
	if v.long == longWrap {
		// A long line wraps over many rows: the hit's may be screens below
		// the line's first, where setCursorLine stopped.
		if r := v.hitDispRow(h); r >= 0 {
			v.revealDispRow(r, body)
		}
		return
	}
	if v.long != longScroll || h.row >= len(v.sanRight) {
		return
	}
	text := v.sanRight[h.row]
	if h.side == 0 {
		text = v.sanLeft[h.row]
	}
	cs, ce := hitCols(text, h)
	v.hOffset = panForMarked(v.hOffset, v.textWidth(), cs, ce, lipgloss.Width(text))
	v.clampHOffset()
}

// hitDispRow is the display row of the cursor's (wrapped) line that holds
// hit h's first rune, or -1.
func (v *diffView) hitDispRow(h searchHit) int {
	start, end := v.cursorDispRange()
	for r := start; r < end && r < len(v.disp); r++ {
		seg := v.disp[r].right
		if h.side == 0 {
			seg = v.disp[r].left
		}
		if h.start >= seg.off && h.start < seg.off+len(seg.disp) {
			return r
		}
	}
	return -1
}

// revealDispRow scrolls minimally so display row r is in the body.
func (v *diffView) revealDispRow(r, body int) {
	switch {
	case r < v.offset:
		v.offset = r
	case r >= v.offset+body:
		v.offset = r - body + 1
	}
	v.scroll(0, body) // clamp
}

// restoreSearchOrigin puts the view back exactly where / or @ found it.
func (v *diffView) restoreSearchOrigin(body int) {
	v.curLine, v.offset, v.hOffset = v.searchOrig.curLine, v.searchOrig.offset, v.searchOrig.hOffset
	v.clampHOffset()
	v.scroll(0, body)
}

// scroll moves the viewport by delta, clamped to [0, len(disp)-body].
func (v *diffView) scroll(delta, body int) {
	v.offset += delta
	max := len(v.disp) - body
	if max < 0 {
		max = 0
	}
	if v.offset > max {
		v.offset = max
	}
	if v.offset < 0 {
		v.offset = 0
	}
}

// scrollBy free-scrolls the viewport and resyncs the focused change to the new
// offset — but only when the offset actually moved, so a no-op scroll (e.g. j
// at the bottom, or any scroll in a diff smaller than the viewport) leaves the
// n/p focus intact. Used by the scroll keys + wheel; n/p/focusBlock never
// resync (cur stays authoritative for change navigation).
func (v *diffView) scrollBy(delta, body int) {
	before := v.offset
	v.scroll(delta, body)
	if v.offset != before {
		v.cur = v.deriveOrdinal()
	}
}

// deriveOrdinal is the change "under" the current scroll offset: the last block
// at or above the lead line. It's the lower-bound focus after a free scroll;
// n/p step up from there, so a bottom-bunched last change is still reachable.
func (v *diffView) deriveOrdinal() int {
	ord := 0
	for _, b := range v.dispBlocks {
		if b <= v.offset+diffLead {
			ord++
		}
	}
	if ord > 0 {
		ord--
	}
	return ord
}

// jumpTo positions block-start display row b with up to diffLead rows above it.
func (v *diffView) jumpTo(b, body int) {
	v.offset = b - diffLead
	if v.offset < 0 {
		v.offset = 0
	}
	v.scroll(0, body)
}

// focusBlock makes change-block index i the focused change (cur) and scrolls
// it into view. i is clamped to the valid range. cur — not the scroll offset —
// is the source of truth for "which change am I on", so a change that can't be
// top-anchored (bunched against EOF, or a diff smaller than the viewport) is
// still reachable and counted. No-op when there are no changes.
func (v *diffView) focusBlock(i, body int) {
	if len(v.dispBlocks) == 0 {
		return
	}
	if i < 0 {
		i = 0
	}
	if i > len(v.dispBlocks)-1 {
		i = len(v.dispBlocks) - 1
	}
	v.cur = i
	if i < len(v.blocks) {
		v.curLine = v.blocks[i] // blocks index v.lines; the block's first row
	}
	v.jumpTo(v.dispBlocks[i], body)
}

// reseatFromViewport re-seats cur on the change the reader can actually SEE,
// and reports whether that was itself the step.
//
// A free scroll (arrows, wheel) moves the viewport and deliberately not the
// cursor, so the focused change can be far off screen. Stepping from it then
// looks broken: with one change in the file n only primed the wrap, and the
// reader had to press n twice to be taken back to a change they could not see.
// So when the focus is out of the pane, n takes the first change at or below
// the pane's top and p the last one above it — the same rule gg web applies
// through visibleChangeBlock. With the focus on screen this does nothing and
// the shipped stepping (and its wrap arm) stands.
func (v *diffView) reseatFromViewport(body, dir int) bool {
	if len(v.dispBlocks) == 0 {
		return false
	}
	// cur must name a change in THIS list. relayout re-seats it whenever the
	// list shrinks, but a step is also the moment to repair one that got past
	// the end some other way — the alternative is indexing out of range, which
	// is what the first build of this fix did.
	if v.cur >= len(v.dispBlocks) {
		v.cur = len(v.dispBlocks) - 1
	}
	if v.cur < 0 {
		v.cur = 0
	}
	at := v.dispBlocks[v.cur]
	if at >= v.offset && at < v.offset+body {
		return false // the change being stepped from is on screen
	}
	// seat = the first change at or below the pane's top.
	seat := len(v.dispBlocks)
	for i, r := range v.dispBlocks {
		if r >= v.offset {
			seat = i
			break
		}
	}
	if dir > 0 {
		if seat >= len(v.dispBlocks) {
			return false // nothing below: let the wrap arm do its work
		}
		v.focusBlock(seat, body)
		return true
	}
	if seat == 0 {
		return false // nothing above
	}
	v.focusBlock(seat-1, body)
	return true
}

// nextBlock focuses the next change and reports whether it moved (false =
// already on the last change, the boundary the wrap arms on). offset may not
// change — the next change can be off-anchor — but cur always advances.
func (v *diffView) nextBlock(body int) bool {
	if len(v.dispBlocks) == 0 || v.cur >= len(v.dispBlocks)-1 {
		return false
	}
	v.focusBlock(v.cur+1, body)
	return true
}

// prevBlock focuses the previous change and reports whether it moved (false =
// already on the first change).
func (v *diffView) prevBlock(body int) bool {
	if v.cur <= 0 {
		return false
	}
	v.focusBlock(v.cur-1, body)
	return true
}

// currentBlockOrdinal is the focused change index (the "X" in change X/N),
// clamped defensively in case the block set shrank under cur.
func (v *diffView) currentBlockOrdinal() int {
	ord := v.cur
	if ord < 0 {
		ord = 0
	}
	if n := len(v.dispBlocks); n > 0 && ord > n-1 {
		ord = n - 1
	}
	return ord
}

// diffMsg delivers a fully built view from a loader; tag gates stale results
// (same pattern as commitFilesMsg/filesHash).
type diffMsg struct {
	slotStamp // the slot it was asked from (slot_msg.go)
	tag       string
	view      *diffView
}

// diffBodyRows is the viewer's visible row capacity: full height minus the
// header and hint lines.
func (m Model) diffBodyRows() int {
	_, h := m.overlayDims()
	n := h - 2
	if n < 1 {
		n = 1
	}
	return n
}

// diffDiffer returns the Service's diff engine. All code paths that call
// diffDiffer returns the Service's cached differ, or an uncached one for a
// Model built without a Service (minimal test fixtures). Production always
// has a Service via New/reRoot.
func (m Model) diffDiffer() domain.Differ {
	if m.svc == nil {
		return domain.NewDiffer(domain.DifferOptions{Enhanced: true}, nil)
	}
	return m.svc.Differ()
}

// statusDiffTag / statusDiffContext keep the tag and header label in sync
// between the enter handler (which pre-builds the loading view) and the
// loader. The Files panel diffs index → working tree (the unstaged delta); the
// Staged panel diffs HEAD → index (the staged delta). A partially-staged file
// appears in both panels, so the tags must differ to gate stale results.
func statusDiffTag(path string, staged bool) string {
	if staged {
		return "staged:" + path
	}
	return "status:" + path
}

func statusDiffContext(staged bool) string {
	if staged {
		return i18n.T("HEAD → index (staged)")
	}
	return i18n.T("index → working tree")
}

// statusNoteAddress is the note address for a Status/Staged panel diff: the
// state naming exactly the pair of texts this view shows, so the sweep re-reads
// the same two sides later. The Staged panel is HEAD → index (StateStaged); the
// Files panel is index → working file (StateUnstaged), or nothing → working
// file for a file git has no index entry for (StateUntracked).
func (m Model) statusNoteAddress(f model.FileStatus, staged bool) model.FileAddress {
	st := model.StateUnstaged
	switch {
	case staged:
		st = model.StateStaged
	case f.Kind == model.KindUntracked:
		st = model.StateUntracked
	}
	return model.FileAddress{State: st, Worktree: m.currentWorktree, Branch: m.status.Branch, Path: f.Path}
}

// openStatusDiff opens the full-screen diff for a Status (staged=false) or
// Staged (staged=true) panel file and records diffNav so Home/End can step the
// panel. Shared by the panel enter handler (after canShowFileDiff) and the
// file-stepper. The width gate lives in canShowFileDiff at the enter boundary;
// stepping happens at an already-open width, so no re-check here.
func (m Model) openStatusDiff(f model.FileStatus, staged bool) (tea.Model, tea.Cmd) {
	m.diffNotice = "" // drop any stale notice; the stepper re-posts its arrival notice
	if staged {
		m.diffNav = diffNavStaged
	} else {
		m.diffNav = diffNavStatus
	}
	if m.diffStacked {
		// The stacked preference is on: this file opens inside its section's
		// stack, scrolled to it (design §4).
		nav := diffNavStatus
		if staged {
			nav = diffNavStaged
		}
		return m.openStack(nav, f.Path, nil)
	}
	v := &diffView{title: f.Path, context: statusDiffContext(staged), rev: "", loading: true, partial: m.diffPartial, long: m.diffLong, imgLayout: m.diffImgLayout, noteAddr: m.statusNoteAddress(f, staged)}
	if dv := m.diffLayer(); dv != nil {
		dv.cancelTok() // the file left behind needs its colours no more
		*dv = *v       // stepping: reuse the entry already on the stack
		dv.mdAutoTag = mdAutoReused
	} else {
		m = m.pushLayer(v)
	}
	m.diffTag = statusDiffTag(f.Path, staged)
	return m, m.loadStatusDiffCmd(f, staged)
}

// loadStatusDiffCmd fetches both sides of f's pending change and compares them
// off the UI thread. With staged=true (Staged panel) it diffs HEAD → the index
// blob (`git show :<path>`, the staged delta). With staged=false (Files panel)
// it diffs the index blob → the file on disk (the UNSTAGED delta, matching the
// Files panel's status letter): a partially-staged file's staged hunk is
// excluded here and shows in the Staged panel instead. The disk path is rooted
// at the current worktree because porcelain paths are repo-root-relative and
// the process cwd may be a subdirectory. Both are uncached (Key: "") because
// the working tree and the index are mutable.
func (m Model) loadStatusDiffCmd(f model.FileStatus, staged bool) tea.Cmd {
	svc := m.svc
	differ := m.diffDiffer()
	root := m.currentWorktree
	body := m.diffBodyRows()
	width, _ := m.overlayDims()
	tag := statusDiffTag(f.Path, staged)
	v := &diffView{title: f.Path, context: statusDiffContext(staged), rev: "", partial: m.diffPartial, long: m.diffLong, imgLayout: m.diffImgLayout, width: width, fw: m.fileWidth(), noteAddr: m.statusNoteAddress(f, staged)}

	// Staged (HEAD → index): old side is the HEAD blob, absent when the file
	// isn't in HEAD (untracked, or staged-new 'A'); renames fetch the old name.
	// New side is the index blob, absent for a staged delete ('D').
	if staged {
		var oldSrc domain.ByteSource
		if f.Kind != model.KindUntracked && f.Staged != 'A' {
			p := f.Path
			if f.OrigPath != "" {
				p = f.OrigPath
			}
			oldSrc = func(ctx context.Context) ([]byte, error) { return svc.ShowFile(ctx, "HEAD", p) }
		}
		var newSrc domain.ByteSource
		if f.Staged != 'D' {
			newSrc = func(ctx context.Context) ([]byte, error) { return svc.ShowFile(ctx, "", f.Path) }
		}
		slot := m.stamp()
		return func() tea.Msg {
			runDiff(differ, v, domain.Request{Key: "", Path: f.Path, OldPath: f.OrigPath, Old: oldSrc, New: newSrc}, body)
			return diffMsg{slotStamp: slot, tag: tag, view: v}
		}
	}

	// Files (index → working tree): old side is the INDEX blob at the file's
	// path, absent for an untracked file (no index entry → all-add). New side
	// is the file on disk (built below).
	var oldSrc domain.ByteSource
	if f.Kind != model.KindUntracked {
		oldSrc = func(ctx context.Context) ([]byte, error) { return svc.ShowFile(ctx, "", f.Path) }
	}

	full := filepath.Join(root, f.Path)

	slot := m.stamp()
	return func() tea.Msg {
		// New side: the working file. Stat first to size-guard without reading
		// a giant file into memory; not-exists means deleted (absorbs the
		// delete/re-create porcelain combinations and races).
		var newSrc domain.ByteSource
		switch st, err := os.Stat(full); {
		case err == nil && st.Size() > domain.MaxDiffBytes:
			v.tooLarge = true
			return diffMsg{slotStamp: slot, tag: tag, view: v}
		case err == nil:
			newSrc = func(ctx context.Context) ([]byte, error) {
				b, rerr := os.ReadFile(full)
				if rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
					return nil, rerr
				}
				return b, nil // ErrNotExist ⇒ nil ⇒ deleted
			}
		case !errors.Is(err, fs.ErrNotExist):
			v.err = err
			return diffMsg{slotStamp: slot, tag: tag, view: v}
		}
		// Working-tree diffs are never cached (Key: "").
		runDiff(differ, v, domain.Request{Key: "", Path: f.Path, Old: oldSrc, New: newSrc}, body)
		return diffMsg{slotStamp: slot, tag: tag, view: v}
	}
}

// runDiff is the diff loaders' one Differ call: TokDefer, so a big file
// shows plain at once; a pending result keeps its Request on the view for
// diffTokCmd to fetch the colours. An error lands on v.err.
func runDiff(differ domain.Differ, v *diffView, req domain.Request, body int) {
	req.Tok = domain.TokDefer
	out, err := differ.Diff(context.Background(), req)
	if err != nil {
		v.err = err
		return
	}
	applyDiff(v, out, body)
	if out.TokPending {
		v.tokReq = &req
	}
}

// diffTokMsg carries the colours of a view loaded plain (diffTokCmd); hist
// names the history pane it was asked for, nil = the diff layer.
type diffTokMsg struct {
	tag  string
	hist *historyView
	out  domain.Diff
	err  error
}

// diffTokCmd fetches the colours a TokDefer load left out (nil when there
// are none to fetch). The lex is cancelled through v.tokCancel when the view
// is replaced or closed — the reader has moved on.
func (m Model) diffTokCmd(v *diffView, tag string, hist *historyView) tea.Cmd {
	if v == nil || v.tokReq == nil {
		return nil
	}
	differ := m.diffDiffer()
	req := *v.tokReq
	req.Tok = domain.TokOnly
	v.tokReq = nil
	ctx, cancel := context.WithCancel(context.Background())
	v.tokCancel = cancel
	return func() tea.Msg {
		out, err := differ.Diff(ctx, req)
		return diffTokMsg{tag: tag, hist: hist, out: out, err: err}
	}
}

// cancelTok stops a view's pending colouring (nil-safe).
func (v *diffView) cancelTok() {
	if v != nil && v.tokCancel != nil {
		v.tokCancel()
		v.tokCancel = nil
	}
}

// applyTokens paints colours that arrived after the rows: only when they
// are of the very bytes shown, keeping the reader's place (wrap mode
// re-lays out the wrapped rows, which carry their runs).
func (v *diffView) applyTokens(out domain.Diff, body int) bool {
	if v == nil || out.OldSum != v.oldSum || out.NewSum != v.newSum {
		return false
	}
	cr, hadRow := v.cursorRow()
	wasVisible := v.cursorVisible(body)
	v.oldTok, v.newTok = out.OldTok, out.NewTok
	v.tokCancel = nil
	v.relayout(v.width)
	v.reanchorAfterRebuild(cr, hadRow, wasVisible, body)
	return true
}

// applyDiff maps a domain.Diff outcome onto the view: size/binary state, or
// the aligned rows plus the open-at-first-difference jump.
func applyDiff(v *diffView, out domain.Diff, body int) {
	switch {
	case out.TooLarge:
		v.tooLarge = true
	case out.Binary:
		v.binary = true
		v.setImages(out)
	default:
		v.full = out.Result.Rows
		v.fullBlocks = out.Result.Blocks
		v.oldTok, v.newTok = out.OldTok, out.NewTok
		v.oldSum, v.newSum = out.OldSum, out.NewSum
		v.truncated = out.Result.Truncated
		v.rebuild()
		if len(v.dispBlocks) > 0 {
			v.focusBlock(0, body) // open on the first change (cur = 0, cursor on its first row)
		} else {
			v.setCursorLine(0, body)
		}
	}
}

// loadCommitDiffCmd fetches both sides of line's file in commit hash:
// first parent → commit. The tree was built by CommitFiles with
// --first-parent -m, and hash^ is the first parent, so the sides always
// match the tree's status letters (merge commits included). Root commits
// never dereference hash^ — all their files carry status "A".
func (m Model) loadCommitDiffCmd(hash string, line contentLine) tea.Cmd {
	svc := m.svc
	differ := m.diffDiffer()
	body := m.diffBodyRows()
	width, _ := m.overlayDims()
	tag := "commit:" + hash + ":" + line.path
	v := &diffView{title: line.path, context: "@ " + m.filesContext, rev: hash, partial: m.diffPartial, long: m.diffLong, imgLayout: m.diffImgLayout, width: width, fw: m.fileWidth(),
		// hash^ → hash is exactly StateCommitted's pair (noteSideLines).
		noteAddr: model.FileAddress{State: model.StateCommitted, Commit: hash, Path: line.path}}
	// Immutable: parent(hash)→hash for a path always yields the same bytes.
	key := hash + "^.." + hash + ":" + line.path

	var oldSrc, newSrc domain.ByteSource
	if line.status != "A" {
		p := line.path
		if line.oldPath != "" {
			p = line.oldPath
		}
		oldSrc = func(ctx context.Context) ([]byte, error) { return svc.ShowFile(ctx, hash+"^", p) }
	}
	if line.status != "D" {
		newSrc = func(ctx context.Context) ([]byte, error) { return svc.ShowFile(ctx, hash, line.path) }
	}
	slot := m.stamp()
	return func() tea.Msg {
		runDiff(differ, v, domain.Request{Key: key, Path: line.path, OldPath: line.oldPath, Old: oldSrc, New: newSrc}, body)
		return diffMsg{slotStamp: slot, tag: tag, view: v}
	}
}

// compareDiffKey is the per-file diff cache key for a comparison. It returns ""
// (cache bypass) whenever either side is a live endpoint (working tree/index),
// whose bytes change on disk; commit↔commit is immutable and stays cached.
func compareDiffKey(left, right model.Endpoint, path string) string {
	if left.IsLive() || right.IsLive() {
		return ""
	}
	return left.CacheTag() + ".." + right.CacheTag() + ":" + path
}

// compareStamp names the two sides of a compare diff: the endpoints and the
// file's path on each (oldPath is "" unless the file was renamed).
type compareStamp struct {
	left, right   model.Endpoint
	path, oldPath string
}

// inheritIdentity carries the OPENER's identity onto a freshly built view.
// The loaders construct their view with no Model to ask, and diffMsg replaces
// the whole value (`*dv = *msg.view`), so anything the opener stamped — the
// context line, the provenance rev, the note address, the merge-preview set —
// has to travel here or it is silently lost the moment the diff lands.
// A nil source is a fresh open with no layer yet: a no-op.
func (v *diffView) inheritIdentity(from *diffView) {
	if from == nil {
		return
	}
	v.context, v.rev = from.context, from.rev
	v.noteAddr, v.previewSet, v.reviewID = from.noteAddr, from.previewSet, from.reviewID
}

// loadCompareDiffCmd computes one file's diff between two endpoints. Each side
// resolves through ResolveBytes (commit / staged / unstaged); an "A" status has
// no old side, a "D" status no new side. The result fills a PRIVATE view (the
// loadCommitDiffCmd pattern) applied by the tag-gated diffMsg handler — the
// closure must never touch the live layer, or a superseded load (file-stepping
// outrunning a slow read; easy when cached commit↔commit neighbors answer
// instantly) clobbers the file the view has since moved to. Scalars snapshot
// the layer the caller just built (context/rev vary per caller).
func (m Model) loadCompareDiffCmd(left, right model.Endpoint, line contentLine) tea.Cmd {
	svc := m.svc
	differ := m.diffDiffer()
	body := m.diffBodyRows()
	width, _ := m.overlayDims()
	tag := "cmp:" + left.CacheTag() + ":" + right.CacheTag() + ":" + line.path
	v := &diffView{title: line.path, partial: m.diffPartial, long: m.diffLong, imgLayout: m.diffImgLayout, width: width, fw: m.fileWidth()}
	v.inheritIdentity(m.diffLayer())
	v.cmp = &compareStamp{left: left, right: right, path: line.path, oldPath: line.oldPath}
	key := compareDiffKey(left, right, line.path)

	oldP := line.path
	if line.oldPath != "" {
		oldP = line.oldPath
	}
	var oldSrc, newSrc domain.ByteSource
	if line.status != "A" {
		ref := left.FileRef(oldP)
		oldSrc = func(ctx context.Context) ([]byte, error) { return svc.ResolveBytes(ctx, ref) }
	}
	if line.status != "D" {
		ref := right.FileRef(line.path)
		newSrc = func(ctx context.Context) ([]byte, error) { return svc.ResolveBytes(ctx, ref) }
	}
	slot := m.stamp()
	return func() tea.Msg {
		runDiff(differ, v, domain.Request{Key: key, Path: line.path, OldPath: line.oldPath, Old: oldSrc, New: newSrc}, body)
		return diffMsg{slotStamp: slot, tag: tag, view: v}
	}
}

// resolveHeadEndpoint resolves HEAD to a FULL sha through the domain service
// and builds the resulting Endpoint. HEAD must be resolved before it reaches
// model.CommitEndpoint: Endpoint.CacheTag() returns Hash verbatim and is the
// session diff-cache key, so the literal "HEAD" there would key the cache on
// a name that moves — a commit↔commit compare re-opened after HEAD advanced
// could then be served the PREVIOUS diff (a live side bypasses the cache
// entirely, see compareDiffKey; commit↔commit is the pair that caches).
//
// It resolves via svc.ResolveRev, NOT svc.CommitLookup: CommitLookup reads
// `git log --format=%h`, whose width honours core.abbrev — legal down to 4 —
// and model.CommitEndpoint requires 7..64, so a repo with core.abbrev < 7
// would turn every resolve here into a hard failure. ResolveRev is
// `git rev-parse --verify`, always a full 40/64-hex sha, and follows the same
// "missing is not an error" convention.
//
// Called on the UPDATE thread (file_finder.go's "ff-diff" action) and pinned
// directly by TestCompareTagDoesNotKeyOnAMovingRev — which is why the read is
// deadlined: see updateThreadGitTimeout for why a synchronous domain read
// here can otherwise wedge the whole UI.
func (m Model) resolveHeadEndpoint() (model.Endpoint, error) {
	return m.resolveHeadEndpointWithin(updateThreadGitTimeout)
}

// resolveHeadEndpointWithin is resolveHeadEndpoint with the deadline exposed,
// so a test can drive the expiry path without racing a real reservation.
func (m Model) resolveHeadEndpointWithin(d time.Duration) (model.Endpoint, error) {
	ctx, cancel := updateThreadCtx(d)
	defer cancel()
	sha, ok, err := m.svc.ResolveRev(ctx, "HEAD")
	if err != nil {
		return model.Endpoint{}, busyOr(err)
	}
	if !ok {
		return model.Endpoint{}, errors.New("no commit yet")
	}
	return model.CommitEndpoint(sha)
}

// update lets a diffView live on the layer stack: it delegates to the existing
// Model-side key handler (which finds this diff via m.diffLayer()) and adapts the
// tea.Model return to the layer interface's Model.
func (v *diffView) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	nm, cmd := m.updateDiffViewKey(msg)
	mm := nm.(Model)
	// A stack loads what the key press brought near the viewport: the queue is
	// a function of where the user is, not a background worker.
	mm, load := mm.pumpStack()
	return mm, tea.Batch(cmd, load)
}

// render draws the full-screen diff. Like the other surfaces it owns the screen
// and ignores the backdrop.
func (v *diffView) render(m Model, below string) string {
	return m.renderDiffView()
}

// updateDiffViewKey routes keys while the diff view is open: scrolling,
// change-block jumps, close/quit. Everything else is swallowed — no action
// key can reach the panels behind a full-screen view.
func (m Model) updateDiffViewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := m.diffLayer()
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	// A wrap-around is primed by a boundary press and survives only until the
	// very next key: capture it, then disarm. Any case other than the matching
	// n/p re-arm leaves it cleared (so scrolling away cancels a primed wrap).
	armed := v.wrapArm
	v.wrapArm = wrapNone
	// The file-step arm and the transient bottom-left notice both live exactly
	// until the next key: capture the arm, then clear both. Any case other than a
	// matching home/end re-arm leaves them cleared (so any other key cancels a
	// primed step and dismisses the notice).
	fileArmed := v.fileArm
	v.fileArm = fileArmNone
	m.diffNotice = ""
	// A parked }/{ landing lives until the next key too: once the user has
	// touched the cursor themselves, a notes load arriving late must not yank it
	// away. The }/{ cases below re-park their own.
	m.noteLand = nil
	// …and so does a parked ] / [ hunt: it belongs to that gesture alone, so
	// any other key abandons it and the answer already out cannot yank the
	// cursor away from wherever the reader has since gone (design D5).
	if v.stk != nil && v.stk.hunt != nil && !v.stk.hunt.ownsKey(msg.String()) {
		v.stk.hunt = nil
	}
	if v.stk != nil {
		v.stk.jumpLand = nil // a parked go-to-line belongs to its enter alone
	}
	zc := v.zCycle
	v.zCycle = alignCenter
	body := m.diffBodyRows()
	// Order (spec §4.7): a search being TYPED owns every key, then the line
	// selection, then a committed query, then the view's own esc. diffSearchKey
	// handles the first and third in one call, so the selection hook runs first
	// and declines while the search is typing.
	// The character selection (charsel.go) is MODAL: while it is on, every
	// key is its own, before the line selection and the search hooks.
	if nm, cmd, handled := m.diffJumpKey(v, msg); handled { // a go-to-line being typed owns every key
		return nm, cmd
	}
	if nm, cmd, handled := m.diffCharKey(v, msg); handled {
		return nm, cmd
	}
	if nm, cmd, handled := m.diffSelectKey(v, msg); handled {
		return nm, cmd
	}
	if nm, cmd, handled := m.diffSearchKey(v, msg, body); handled {
		return nm, cmd
	}
	// The stacked view's own keys, and the single-file keys that do not apply
	// in a stack (diff_stack_keys.go). S itself is handled there for both.
	if nm, cmd, handled := m.stackKey(v, msg, body); handled {
		return nm, cmd
	}
	if v.hasImages() {
		// An image pair has no text modes: ctrl+w cycles its layout instead
		// (kept for the session), tab flips the side shown one at a time.
		switch msg.String() {
		case "ctrl+w":
			v.imgLayout = (v.imgLayout + 1) % 3
			m.diffImgLayout = v.imgLayout
			return m, nil
		case "tab":
			if v.imgLayout == imgSingle {
				v.imgShowOld = !v.imgShowOld
			}
			return m, nil
		}
	}
	switch msg.String() {
	case ".":
		return m.openActionMenu(), nil
	case "g": // global bookmark quick-switcher
		return m.openBookmarkSwitcher()
	case "G": // global shelf quick-switcher
		return m.openShelfSwitcher()
	case "F": // the working-tree files window (F)
		return m.openWorktreeFilesHere()
	// q is inert here: only the base layout quits on q. esc is the back key;
	// ctrl+c (handled above) remains the universal quit.
	case "esc":
		m = m.popLayer()
		m.diffTag = ""
		return m, nil
	case "h":
		ctx := navContext{path: v.title, rev: v.rev}
		hv := newHistoryView(ctx)
		m = m.pushLayer(hv)
		return m, m.loadHistoryListCmd(hv)
	case "H":
		// Hunk staging for the file being read — the cursor's file in a stack
		// (diff_stack_hunks.go). The picker opens as a layer over this view.
		return m.diffHunkKey()
	case "b":
		ctx := navContext{path: v.title, rev: v.rev}
		bv := newBlameView(ctx)
		m = m.pushLayer(bv)
		return m, m.loadBlameCmd(ctx, bv.tag)
	case "?":
		// The diff footer is packed and truncates on a narrow terminal: the
		// help opens with this window's keys first, then the Diff view section.
		return m.pushLayer(newContentPopup(i18n.T("Help — keys"), helpFor(i18n.T("Diff view (enter)"), diffHintFor(v.long, v.stk != nil, m.hunkKeyApplies())))), nil
	case "e":
		if r, ok := m.diffEditRow(); ok {
			nm, cmd := r.run(m)
			return nm.(Model), cmd
		}
	case "r": // a PR's diff: re-read its review comments (inert elsewhere)
		if m.openPRNumber() > 0 {
			return m.prCommentsCmd(true)
		}
	case "i": // a PR's diff: the pull request's hub (title, description, conversation)
		if m.openPRNumber() > 0 {
			return m.openPRHubFromDiff()
		}
	case "o":
		return m.toggleNoteCollapse(), nil
	case "O":
		return m.toggleAllNotesCollapse(), nil
	case "x":
		// Layers get keys before the model's own x (session row / conflict):
		// in a diff, x is the thread's Resolve / Reopen.
		return m.toggleThreadResolved()
	case "c":
		return m.openNotePopup(noteAdd)
	case "E":
		return m.openNotePopup(noteEdit)
	case "M": // a markdown file rendered, old and new (md_diff.go)
		nm, why := m.openMdDiff()
		nm.diffNotice = why
		return nm, nil
	case "R":
		return m.openNotePopup(noteReply)
	case "L":
		// A portable address for the cursor line — paste it in a chat and
		// `gg diff` / `gg note add` / `gg session navigate` take it back.
		// Help-and-menu-only: the footer already measures 139 of its 140
		// columns (diffHintFor).
		// Through contextLinkRow — the SAME row the `.` menu runs — so the key
		// and the menu can never copy different text, and a test can read the
		// exact payload off the row's copyText (there is no seam under
		// copyToClipboardCmd itself). On a thread's lines L copies the
		// thread's link — a remark's review link, a note's note link (R13).
		if r, ok := m.noteLinkAtCursorRow(); ok {
			nm, cmd := r.run(m)
			return nm.(Model), cmd
		}
		r, ok := m.contextLinkRow()
		if !ok {
			m.diffNotice = i18n.T("▸ no gg link for this place")
			if sel, on := m.diffLinkSelection(); on && sel.refusal != "" {
				m.diffNotice = sel.refusal
			}
			return m, nil
		}
		nm, cmd := r.run(m)
		return nm.(Model), cmd
	case "a":
		// Session-scoped: the flag lives on the Model and is mirrored onto
		// every view that relayouts (relayout has no Model to ask).
		m.notesAgentOff = !m.notesAgentOff
		v.hideAgent = m.notesAgentOff
		cr, hadRow := v.cursorRow()
		v.stackHold = v.anchorAt(v.curLine)
		wasVisible := v.cursorVisible(body)
		v.relayout(v.width)
		v.reanchorAfterRebuild(cr, hadRow, wasVisible, body)
	case "}":
		var moved bool
		if m, moved = m.jumpNote(1); !moved {
			if v.stk != nil {
				// A stack holds every file of the list already: there is no
				// file to step TO, so the walk simply continues into the next
				// file that carries notes — unfolding and fetching it if need
				// be — with nothing to arm.
				nm, cmd, stepped := m.stackNoteStep(v, 1)
				if !stepped {
					nm.diffNotice = i18n.T("▸ no next file with notes")
				}
				return nm, cmd
			}
			switch {
			case m.diffNav == diffNavNone || !m.peekNotedFile(1):
				m.diffNotice = i18n.T("▸ no next file with notes")
			case fileArmed == fileArmNextNote:
				return m.stepNotedFile(1)
			default:
				v.fileArm = fileArmNextNote
			}
		}
	case "{":
		var moved bool
		if m, moved = m.jumpNote(-1); !moved {
			if v.stk != nil {
				nm, cmd, stepped := m.stackNoteStep(v, -1)
				if !stepped {
					nm.diffNotice = i18n.T("▸ no previous file with notes")
				}
				return nm, cmd
			}
			switch {
			case m.diffNav == diffNavNone || !m.peekNotedFile(-1):
				m.diffNotice = i18n.T("▸ no previous file with notes")
			case fileArmed == fileArmPrevNote:
				return m.stepNotedFile(-1)
			default:
				v.fileArm = fileArmPrevNote
			}
		}
	case "alt+left", "alt+right":
		// The cursor sits on one pane; these move it across the SAME aligned
		// row. Plain ←/→ keep panning in scroll mode.
		if v.lsel.on {
			// A selection is locked to the side it started on (the user's
			// ruling): a range that mixed the two sides' text would copy
			// nonsense. Say so instead of silently doing nothing.
			m.diffNotice = lockedSideNotice(v.onOld)
			return m, nil
		}
		v.onOld = msg.String() == "alt+left"
	case "up":
		v.scrollBy(-1, body)
		v.carryCursor(body)
	case "down":
		v.scrollBy(1, body)
		v.carryCursor(body)
	case "k", "alt+up":
		v.moveCursor(-1, body)
	case "j", "alt+down":
		v.moveCursor(1, body)
	case "pgup":
		v.scrollBy(-body, body)
		v.pageCursor(-body, body)
	case "pgdown":
		v.scrollBy(body, body)
		v.pageCursor(body, body)
	case "z":
		v.alignCursor(zc, body)
		v.zCycle = (zc + 1) % 3
	case "home":
		// First press jumps to the top of this file. At the top, a press primes a
		// step (bottom-left cue); the next home performs it (with an arrival
		// notice). No previous file → a "no previous file" notice instead. The
		// top/bottom check reads offset from BEFORE the cursor jump below —
		// setCursorLine's own minimal scroll must not masquerade as "already
		// there" and skip straight to arming on the very first press.
		wasTop := v.offset <= 0
		v.setCursorLine(0, body)
		if !wasTop {
			v.scrollBy(-len(v.disp), body)
		} else if m.diffNav != diffNavNone {
			switch {
			case !m.peekDiffFile(-1):
				m.diffNotice = i18n.T("▸ no previous file")
			case fileArmed == fileArmPrev:
				return m.stepDiffFile(-1)
			default:
				v.fileArm = fileArmPrev
			}
		}
	case "end":
		// Mirror of home: first press jumps to the bottom, then prime, then step.
		wasBottom := v.offset >= len(v.disp)-body
		v.setCursorLine(len(v.lines)-1, body)
		if !wasBottom {
			v.scrollBy(len(v.disp), body)
		} else if m.diffNav != diffNavNone {
			switch {
			case !m.peekDiffFile(1):
				m.diffNotice = i18n.T("▸ no next file")
			case fileArmed == fileArmNext:
				return m.stepDiffFile(1)
			default:
				v.fileArm = fileArmNext
			}
		}
	case "n", "ctrl+down":
		if v.reseatFromViewport(body, 1) {
			break // the focused change was off screen: landing on a visible one IS the step
		}
		if !v.nextBlock(body) { // already on the last change
			if armed == wrapToStart && len(v.dispBlocks) > 0 {
				v.focusBlock(0, body) // second press wraps to the first
			} else {
				v.wrapArm = wrapToStart // first press primes the wrap
			}
		}
	case "p", "ctrl+up":
		if v.reseatFromViewport(body, -1) {
			break
		}
		if !v.prevBlock(body) { // already on the first change
			if armed == wrapToEnd && len(v.dispBlocks) > 0 {
				v.focusBlock(len(v.dispBlocks)-1, body) // wraps to the last
			} else {
				v.wrapArm = wrapToEnd
			}
		}
	case "N":
		// From the last change only — the mirror of n's wrap, but stepping files.
		// Double-press: the first press primes fileArmNext (the same arm End uses),
		// the second steps to the next file. Inert on any earlier change.
		if v.onLastBlock() && m.diffNav != diffNavNone {
			switch {
			case !m.peekDiffFile(1):
				m.diffNotice = i18n.T("▸ no next file")
			case fileArmed == fileArmNext:
				return m.stepDiffFile(1)
			default:
				v.fileArm = fileArmNext
			}
		}
	case "P":
		// Mirror of N from the first change: double-press steps to the previous file.
		if v.onFirstBlock() && m.diffNav != diffNavNone {
			switch {
			case !m.peekDiffFile(-1):
				m.diffNotice = i18n.T("▸ no previous file")
			case fileArmed == fileArmPrev:
				return m.stepDiffFile(-1)
			default:
				v.fileArm = fileArmPrev
			}
		}
	case "f":
		ord := v.currentBlockOrdinal()
		cr, hadRow := v.cursorRow()
		v.stackHold = v.anchorAt(v.curLine)
		wasVisible := v.cursorVisible(body)
		v.partial = !v.partial
		v.rebuild()
		v.lsel.clear() // folded runs appear or open: a stack's held ends mean other lines now
		v.cs.leave()
		m.diffPartial = v.partial
		if len(v.dispBlocks) > 0 {
			v.focusBlock(ord, body) // re-anchor the same change (count is mode-invariant)
		} else {
			v.cur, v.offset = 0, 0
		}
		v.reanchorAfterRebuild(cr, hadRow, wasVisible, body)
		// rebuild() already re-found the hits against the new line stream, but
		// focusBlock/reanchorAfterRebuild above may have moved the cursor AFTER
		// that re-find (they re-anchor the SAME change, not the search) — re-snap
		// cur from the cursor's new position so the badge and the current-hit
		// highlight track where the cursor actually landed, not the stale
		// pre-toggle line.
		v.refindAfterRebuild()
	case "ctrl+w":
		v.lsel.clear() // relayout + reanchor moves what a line index means
		v.cs.leave()
		ord := v.currentBlockOrdinal()
		cr, hadRow := v.cursorRow()
		v.stackHold = v.anchorAt(v.curLine)
		wasVisible := v.cursorVisible(body)
		v.long = (v.long + 1) % 3
		v.hOffset = 0
		v.relayout(v.width)
		v.refindAfterRebuild()
		m.diffLong = v.long
		if len(v.dispBlocks) > 0 {
			v.focusBlock(ord, body)
		} else {
			v.cur, v.offset = 0, 0
		}
		v.reanchorAfterRebuild(cr, hadRow, wasVisible, body)
	case "left":
		if v.long == longScroll {
			v.hOffset -= m.hscrollStep()
			v.clampHOffset()
		}
	case "right":
		if v.long == longScroll {
			v.hOffset += m.hscrollStep()
			v.clampHOffset()
		}
	case "0":
		if v.long == longScroll {
			v.hOffset = 0
		}
	}
	// Whatever the key moved the cursor to, the view's title (and with it every
	// per-file action) names the file the cursor is now in.
	v.syncStackTitle()
	return m, nil
}

// diffSearchKey gives the in-view search first refusal on a key. It reports
// handled == true when the key was the search's, in which case the caller must
// return immediately: while typing, every key belongs to the query.
func (m Model) diffSearchKey(v *diffView, msg tea.KeyMsg, body int) (Model, tea.Cmd, bool) {
	if v.search.typing {
		nm, cmd, ev := m.searchTypingKey(&v.search, msg)
		m = nm
		switch ev {
		case searchChanged, searchCommitted:
			// searchCommitted re-finds too: recall's enter can commit a phrase
			// the user never typed.
			v.search.refindFrom(v.searchLines(), v.search.origin)
			if v.search.cur >= 0 {
				v.goToHit(v.search.cur, body)
			} else {
				v.restoreSearchOrigin(body)
			}
		case searchCancelled:
			v.restoreSearchOrigin(body)
		}
		return m, cmd, true
	}
	switch searchCommandKey(&v.search, msg) {
	case searchOpenFwd, searchOpenBack:
		v.searchOrig = diffOrigin{curLine: v.curLine, offset: v.offset, hOffset: v.hOffset}
		v.search.open(msg.String() == "@", v.searchPos())
		return m.recallReset(), nil, true
	case searchNext:
		if v.stk != nil {
			if nm, cmd, ok := m.stackHitStep(v, 1, body); ok {
				return nm, cmd, true
			}
		}
		v.goToHit(stepHit(v.search.hits, v.searchPos(), 1), body)
		return m, nil, true
	case searchPrev:
		if v.stk != nil {
			if nm, cmd, ok := m.stackHitStep(v, -1, body); ok {
				return nm, cmd, true
			}
		}
		v.goToHit(stepHit(v.search.hits, v.searchPos(), -1), body)
		return m, nil, true
	case searchCleared:
		v.search.clear()
		return m, nil, true
	case searchIgnored:
		return m, nil, true
	}
	return m, nil, false
}

// refindAfterRebuild re-runs a committed search over the new line stream and
// re-snaps to the hit nearest the cursor. Partial mode hides rows, so the hits
// (and their row indices) genuinely change.
func (v *diffView) refindAfterRebuild() {
	if v.search.query == "" {
		return
	}
	v.search.refindFrom(v.searchLines(), v.searchPos())
}
