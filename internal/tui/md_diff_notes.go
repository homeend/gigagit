package tui

// The rendered markdown diff's line cursor, its go-to-line, and the review
// notes of the diff below it: shown as the diff's own boxes under the block
// that holds the line a note hangs off, written through the diff's own forms.
// The layer stores no note — it reads the diff's each time it lays out.
// Spec: docs/superpowers/specs/2026-12-02-md-rendered-notes-design.md.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// mdThread is one of the diff's note threads placed on a rendered row: row
// number no of side's layout.
type mdThread struct {
	side, no int
	r        domain.ResolvedNote
}

// --- source lines ---------------------------------------------------------

// srcOf is the source lines of display row d on side (0 old, 1 new); 0, 0
// when it has no row there or the row came from no line (a separator).
func (l *mdDiffLayer) srcOf(d mdLine, side int) (from, to int) {
	no := d.nb
	if side == 0 {
		no = d.na
	}
	if d.kind == mdLineFold || d.kind == mdLineNote || no < 1 || no > len(l.rows[side]) {
		return 0, 0
	}
	r := l.rows[side][no-1]
	return r.src, r.srcEnd
}

// lineCount is how many source lines side's text has.
func (l *mdDiffLayer) lineCount(side int) int {
	text := l.new
	if side == 0 {
		text = l.old
	}
	if strings.TrimSpace(text) == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// mdRowHolding is the number of the LAST row whose lines hold line — where a
// note on that line sits; a line that renders nothing (a blank, a fence) uses
// the nearest row before it, else the first one. 0: no row has a line.
func mdRowHolding(rows []mdRow, line int) int {
	holds, before, first := 0, 0, 0
	for i, r := range rows {
		switch {
		case r.src <= 0:
		case r.src <= line && line <= r.srcEnd:
			holds = i + 1
		case r.srcEnd < line:
			before = i + 1
		}
		if first == 0 && r.src > 0 {
			first = i + 1
		}
	}
	switch {
	case holds > 0:
		return holds
	case before > 0:
		return before
	}
	return first
}

// mdRowAt is the number of the FIRST row whose lines hold line — where : lands
// it; a line that renders nothing lands the next row after it, else the last
// one. 0: no row has a line.
func mdRowAt(rows []mdRow, line int) int { return mdRowAtCol(rows, line, 0) }

// mdRowAtCol is mdRowAt for a place inside a line: rows of blocks that share
// a line are told apart by the byte column they START at (mdRow.col), so the
// place of a row is (its first line, its column). col 0 is mdRowAt: the
// line's first row. col > 0: the first row starting at or past (line, col) —
// a block that began on an earlier line starts before any column of this one.
// The last row when none does.
func mdRowAtCol(rows []mdRow, line, col int) int {
	last := 0
	for i, r := range rows {
		if r.src <= 0 {
			continue
		}
		if col <= 0 && r.srcEnd >= line {
			return i + 1
		}
		if col > 0 && (r.src > line || (r.src == line && r.col >= col)) {
			return i + 1
		}
		last = i + 1
	}
	return last
}

// mdRowHoldingCol is where : lands "line:col": the first row of the block
// that HOLDS that byte of the line — the last block starting at or before
// the column among those whose lines hold the line (one that began on an
// earlier line holds the line's first bytes). A column before the line's
// first block lands that block; a line no row holds lands as mdRowAt.
func mdRowHoldingCol(rows []mdRow, line, col int) int {
	best, bsrc, bcol := 0, 0, 0
	for i, r := range rows {
		if r.src <= 0 || r.src > line || r.srcEnd < line {
			continue
		}
		if best > 0 && r.src == bsrc && r.col == bcol {
			continue // a later row of the block already chosen
		}
		if best == 0 || r.src < line || r.col <= col {
			best, bsrc, bcol = i+1, r.src, r.col
		}
	}
	if best == 0 {
		return mdRowAt(rows, line)
	}
	return best
}

// cursorCol is the column of the cursor's row inside its source line (0:
// the line names it).
func (l *mdDiffLayer) cursorCol() int {
	side, _, _, ok := l.cursorLines()
	if !ok {
		return 0
	}
	no := l.disp[l.row].nb
	if side == 0 {
		no = l.disp[l.row].na
	}
	if no < 1 || no > len(l.rows[side]) {
		return 0
	}
	return l.rows[side][no-1].col
}

// dispOf is the display row showing row number no of side, -1 when a fold
// hides it.
func (l *mdDiffLayer) dispOf(side, no int) int {
	for i, d := range l.disp {
		if d.kind == mdLineFold || d.kind == mdLineNote {
			continue
		}
		if (side == 0 && d.na == no) || (side == 1 && d.nb == no) {
			return i
		}
	}
	return -1
}

// --- the cursor -----------------------------------------------------------

// cursorable reports whether the cursor may sit on display row i: a row that
// came from a source line on some side — not a fold, a note box or a
// separator.
func (l *mdDiffLayer) cursorable(i int) bool {
	if i < 0 || i >= len(l.disp) {
		return false
	}
	a, _ := l.srcOf(l.disp[i], 0)
	b, _ := l.srcOf(l.disp[i], 1)
	return a > 0 || b > 0
}

// snap is the cursorable row at i or the nearest one in direction dir, else
// the nearest the other way; i (clamped) when the view has none.
func (l *mdDiffLayer) snap(i, dir int) int {
	i = max(min(i, len(l.disp)-1), 0)
	for _, d := range [2]int{dir, -dir} {
		for j := i; j >= 0 && j < len(l.disp); j += d {
			if l.cursorable(j) {
				return j
			}
		}
	}
	return i
}

// rowNear is the display row to keep the cursor on after a rebuild: the one
// showing new row cb (old row ca when it had none), else the first row past
// it — a fold took it.
func (l *mdDiffLayer) rowNear(ca, cb int) int {
	if cb > 0 {
		if i := l.dispOf(1, cb); i >= 0 {
			return i
		}
	}
	if ca > 0 {
		if i := l.dispOf(0, ca); i >= 0 {
			return i
		}
	}
	for i, d := range l.disp {
		if l.cursorable(i) && ((cb > 0 && d.nb > cb) || (cb == 0 && d.na > ca)) {
			return i
		}
	}
	return l.snap(len(l.disp)-1, -1)
}

// cursorSide is the column the cursor shows on in display row d: the one
// asked for, the other when d has nothing there. One column: a deleted row
// is the old side, every other the new one.
func (l *mdDiffLayer) cursorSide(d mdLine) int {
	if d.kind != mdLinePair { // by the ROW's kind: the rows may be an older layout's (layout re-anchors)
		if d.kind == mdLineDel {
			return 0
		}
		return 1
	}
	side := l.side
	if a, _ := l.srcOf(d, side); a == 0 {
		if b, _ := l.srcOf(d, 1-side); b > 0 {
			return 1 - side
		}
	}
	return side
}

// cursorLines is the cursor's side and source lines; ok false when the view
// has no row to stand on.
func (l *mdDiffLayer) cursorLines() (side, from, to int, ok bool) {
	if !l.cursorable(l.row) {
		return 0, 0, 0, false
	}
	side = l.cursorSide(l.disp[l.row])
	from, to = l.srcOf(l.disp[l.row], side)
	return side, from, to, from > 0
}

// cursorLabel names the cursor's lines in the header.
func (l *mdDiffLayer) cursorLabel() string {
	side, from, to, ok := l.cursorLines()
	if !ok {
		return ""
	}
	at := i18n.T("line %d", from)
	if to > from {
		at = i18n.T("lines %d–%d", from, to)
	} else if col := l.cursorCol(); col > 0 { // one long line: the place inside it
		at = i18n.T("line %d:%d", from, col)
	}
	if side == 0 {
		at = i18n.T("old: %s", at)
	}
	return at
}

// keep scrolls the least that puts the cursor on screen.
func (l *mdDiffLayer) keep(body int) {
	switch {
	case l.row < l.offset:
		l.offset = l.row
	case l.row >= l.offset+body:
		l.offset = l.row - body + 1
	}
	l.clamp(body)
	l.follow()
}

// move steps the cursor delta rows (one row: to the next row it can stand
// on; a page: the same distance, snapped). With no further row that way the
// view still scrolls, so a box under the last row can be read.
func (l *mdDiffLayer) move(delta, body int) {
	if delta == 0 || len(l.disp) == 0 {
		return
	}
	dir := 1
	if delta < 0 {
		dir = -1
	}
	to := -1
	if delta == dir {
		for j := l.row + dir; j >= 0 && j < len(l.disp); j += dir {
			if l.cursorable(j) {
				to = j
				break
			}
		}
	} else if j := l.snap(l.row+delta, dir); j != l.row {
		to = j
	}
	if to < 0 { // nothing further to stand on: scroll what is left
		l.offset += delta
		l.clamp(body)
		l.follow()
		return
	}
	l.row = to
	if delta != dir && (to == l.snap(0, 1) || to == l.snap(len(l.disp)-1, -1)) {
		l.offset += delta // a page / home / end to the edge shows the edge
	}
	l.keep(body)
}

// cursorIntoView brings the cursor onto the screen after the view scrolled
// under it (the wheel); with no row to stand on there (a tall box) it stays.
func (l *mdDiffLayer) cursorIntoView(body int) {
	switch {
	case l.row < l.offset:
		if j := l.snap(l.offset, 1); j < l.offset+body {
			l.row = j
		}
	case l.row >= l.offset+body:
		if j := l.snap(l.offset+body-1, -1); j >= l.offset {
			l.row = j
		}
	}
}

// reveal scrolls the boxes under the cursor row into view when they fit.
func (l *mdDiffLayer) reveal(body int) {
	end := l.row
	for end+1 < len(l.disp) && l.disp[end+1].kind == mdLineNote {
		end++
	}
	if end >= l.offset+body && end-l.row < body {
		l.offset = end - body + 1
	}
	l.clamp(body)
	l.follow()
}

// --- go to line -----------------------------------------------------------

// jumpKey gives the go-to-line prompt first refusal (linejump.go): : opens
// it, and while it is typed every key is its own.
func (l *mdDiffLayer) jumpKey(m Model, msg tea.KeyMsg, w, body int) (Model, tea.Cmd, bool) {
	if !l.jump.typing {
		if !jumpOpenKey(msg) || l.cs.on || l.search.typing {
			return m, nil, false
		}
		l.jump.cols = true // "line:column": blocks of a minified page share a line
		l.jump.open()
		return m, nil, true
	}
	if ev, n := l.jump.key(msg); ev == jumpGo {
		m = l.jumpToCol(m, n, l.jump.col, w, body)
	}
	return m, nil, true
}

// jumpTo lands source line n: the new side's, the old side's for a file with
// no new side (the diff's rule). A line under a fold opens the folds.
func (l *mdDiffLayer) jumpTo(m Model, n, w, body int) Model { return l.jumpToCol(m, n, 0, w, body) }

// jumpToCol is jumpTo for "line:col": the block holding byte col of line n
// (col 0: the line). In a file whose blocks each have their own line the
// column changes nothing.
func (l *mdDiffLayer) jumpToCol(m Model, n, col, w, body int) Model {
	side := 1
	if len(l.rows[1]) == 0 {
		side = 0
	}
	total := l.lineCount(side)
	if total == 0 {
		return m
	}
	if n > total {
		m.statusMsg = i18n.T("line %d is past the end of %s (%d lines)", n, l.title, total)
		n, col = total, 0
	}
	if !l.landRow(m, side, mdRowHoldingCol(l.rows[side], n, col), w, body) {
		return m
	}
	l.offset = l.row - body/2
	l.clamp(body)
	l.follow()
	return m
}

// landRow puts the cursor on row number no of side, opening the folds when
// one hides it; false when there is no such row.
func (l *mdDiffLayer) landRow(m Model, side, no, w, body int) bool {
	if no < 1 {
		return false
	}
	i := l.dispOf(side, no)
	if i < 0 && l.partial() {
		l.unfolded = true
		l.layout(m, w, body)
		i = l.dispOf(side, no)
	}
	if i < 0 {
		return false
	}
	l.row, l.side = i, side
	l.keep(body)
	return true
}

// --- notes ----------------------------------------------------------------

// noteSource is the diff below: v the view on the stack (its fold map and
// agent filter), d the file's own view (its text, notes and stamps — v
// itself unless stacked). Only while that diff is still on THIS view's file:
// a stack's cursor can leave it under the view (a status refresh dropped the
// file), and the cursor's file is what every note gate of the diff reads.
func (l *mdDiffLayer) noteSource(m Model) (v, d *diffView, ok bool) {
	if l.file { // a file read outside a diff: a diff further down the stack is not its source
		return nil, nil, false
	}
	v = m.diffLayer()
	d, path, ok := m.mdDiffSource()
	return v, d, ok && v != nil && d != nil && path == l.title
}

// noteSig changes whenever the notes drawn here would: the layout is rebuilt
// then.
func (l *mdDiffLayer) noteSig(m Model) string {
	if l.file { // the document's own notes, and whether its text is the one shown
		if ns := l.fileNotes(); len(ns) > 0 {
			return fmt.Sprintf("%v", ns)
		}
		return fmt.Sprint(l.stale)
	}
	v, d, ok := l.noteSource(m)
	if !ok || len(d.notes) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%v", v.hideAgent)
	one := func(r domain.ResolvedNote) { // all a box draws: the note whole, and how it resolved
		fmt.Fprintf(&b, "|%v %v %v %v %v %q %q", r.Note, r.Status, r.Range, r.Resolution != nil, r.Sync, r.SendErr, r.Group)
	}
	for _, r := range d.notes {
		one(r)
		fmt.Fprintf(&b, " %v", v.collapsed[r.Note.ID])
		for _, rep := range r.Replies {
			one(rep)
		}
	}
	return b.String()
}

// placeNotes lays the diff's threads out as boxes paneW wide and names the
// row each sits under: boxes by {side, row number}. A thread the agent filter
// empties, or whose line is in neither text, is not placed.
func (l *mdDiffLayer) placeNotes(m Model, paneW int) map[[2]int][]noteLine {
	l.threads = l.threads[:0]
	if l.file {
		return l.placeFileNotes(paneW)
	}
	v, d, ok := l.noteSource(m)
	if !ok {
		return nil
	}
	innerW := paneW - noteBoxFrame
	if innerW < 8 {
		innerW = 0
	}
	boxes := map[[2]int][]noteLine{}
	for _, r := range d.notes {
		rows := v.noteBoxLines(r, innerW, d)
		if v.hideAgent {
			rows = dropAgentRows(rows)
		}
		if !hasNoteContent(rows) {
			continue
		}
		side := 1
		if r.Note.Side == model.NoteSideOld {
			side = 0
		}
		no := 0
		switch {
		case isFileLevelNote(r): // a forge comment on the whole file: the first row
			no = mdRowAt(l.rows[side], 1)
		case r.Range[1] > 0 && r.Range[1] <= l.lineCount(side): // a line the text has
			no = mdRowHolding(l.rows[side], r.Range[1])
		}
		if no == 0 {
			continue
		}
		boxes[[2]int{side, no}] = append(boxes[[2]int{side, no}], rows...)
		l.threads = append(l.threads, mdThread{side: side, no: no, r: r})
	}
	return boxes
}

// markNotedFolds marks each fold that hides a row carrying a note.
func (l *mdDiffLayer) markNotedFolds(boxes map[[2]int][]noteLine) {
	if len(boxes) == 0 {
		return
	}
	for i := range l.disp {
		if l.disp[i].kind != mdLineFold {
			continue
		}
		var lo, hi [2]int // the rows around the fold, per side
		hi = [2]int{len(l.rows[0]) + 1, len(l.rows[1]) + 1}
		for j := i - 1; j >= 0; j-- {
			lo[0], lo[1] = max(lo[0], l.disp[j].na), max(lo[1], l.disp[j].nb)
		}
		for side := 0; side < 2; side++ {
			for j := i + 1; j < len(l.disp); j++ {
				if no := [2]int{l.disp[j].na, l.disp[j].nb}[side]; no > 0 {
					hi[side] = no
					break
				}
			}
		}
		for k := range boxes {
			if k[1] > lo[k[0]] && k[1] < hi[k[0]] {
				l.disp[i].noted = true
			}
		}
	}
}

// targets are the threads the note keys act on: the ones under the cursor's
// block — placed on a row that came from the same source lines.
func (l *mdDiffLayer) targets(m Model) []noteTarget {
	v, _, ok := l.noteSource(m)
	if !ok || !l.cursorable(l.row) {
		return nil // also: the stack's cursor left this file — nothing is in reach
	}
	var out []noteTarget
	for _, th := range l.threads {
		from, to := l.srcOf(l.disp[l.row], th.side)
		r := l.rows[th.side][th.no-1]
		if from == 0 || r.src > to || r.srcEnd < from {
			continue
		}
		if t, ok := v.noteTargetIn(th.r); ok {
			out = append(out, t)
		}
	}
	return out
}

// noteKey handles the note keys: the diff's own, on the cursor's block.
func (l *mdDiffLayer) noteKey(m Model, msg tea.KeyMsg, w, body int) (Model, tea.Cmd, bool) {
	review := false // E found a review's remark: its own refusal
	open := func(mode noteFormMode, ts []noteTarget, all int) (Model, tea.Cmd, bool) {
		if len(ts) == 0 && all > 0 {
			m.statusMsg = i18n.T("forge comments are read-only")
			if mode == noteEdit && review {
				m.statusMsg = m.reviewReadOnlyNotice()
			}
			return m, nil, true
		}
		nm, cmd := m.withNoteTargetIn(ts, func(m Model, t noteTarget) (tea.Model, tea.Cmd) {
			return m.openNotePopupFor(mode, t)
		})
		return nm.(Model), cmd, true
	}
	switch msg.String() {
	case "c":
		nm, cmd := l.addNote(m)
		return nm, cmd, true
	case "E":
		all := l.targets(m)
		review = len(all) > 0 && model.IsReviewNoteID(all[0].note.ID)
		return open(noteEdit, editableNoteTargets(all), len(all))
	case "R":
		all := l.targets(m)
		return open(noteReply, replyableNoteTargets(all, m.prOfDiff() > 0), len(all))
	case "x":
		nm, cmd := m.toggleThreadResolvedIn(l.targets(m))
		return nm, cmd, true
	case "o":
		v, _, ok := l.noteSource(m)
		ts := l.targets(m)
		if !ok || len(ts) == 0 {
			return m, nil, true
		}
		if v.collapsed == nil {
			v.collapsed = map[string]bool{}
		}
		want := false // any open thread in reach → fold them all; else unfold
		for _, t := range ts {
			want = want || !v.collapsed[t.rootID]
		}
		for _, t := range ts {
			v.collapsed[t.rootID] = want
		}
		m.relayoutKeepingCursor(v)
		return m, nil, true
	case "}", "{":
		dir := 1
		if msg.String() == "{" {
			dir = -1
		}
		return l.stepNote(m, dir, w, body), nil, true
	}
	return m, nil, false
}

// addNote opens the diff's note form on the cursor: ONE line — a code or
// table row's own, else the last line of the row's block (a note hangs off
// the end of its range, so it shows under that block in both views).
func (l *mdDiffLayer) addNote(m Model) (Model, tea.Cmd) {
	_, d, ok := l.noteSource(m)
	if ok && d.reviewID != "" {
		m.statusMsg = m.reviewReadOnlyNotice()
		return m, nil
	}
	side, _, _, at := l.cursorLines()
	if !ok || d.noteAddr.Path == "" || !at {
		m.statusMsg = i18n.T("▸ this diff takes no notes")
		return m, nil
	}
	addr, set := d.noteAddr, d.previewSet
	// hash is the fingerprint of the line AS SHOWN (the diff's rule): a file
	// that changes before the save must not re-pin the note to other text.
	hash := func(old bool, no int) string {
		for _, r := range d.full {
			if old && r.LeftNo == no {
				return model.NoteContextHash([]string{r.Left})
			}
			if !old && r.RightNo == no {
				return model.NoteContextHash([]string{r.Right})
			}
		}
		return ""
	}
	var anchors []noteAnchor
	for _, s := range [2]int{side, 1 - side} { // the cursor's side first
		_, to := l.srcOf(l.disp[l.row], s)
		switch {
		case to == 0:
		case s == 0 && set == nil:
			anchors = append(anchors, noteAnchor{side: model.NoteSideOld, line: to, hash: hash(true, to)})
		case s == 1:
			anchors = append(anchors, noteAnchor{side: model.NoteSideNew, line: to, hash: hash(false, to)})
		}
	}
	if len(anchors) == 0 { // an old-only row of a preview: its old side is the merge base
		m.statusMsg = oldSideRefusal(set)
		return m, nil
	}
	p := &notePopup{mode: noteAdd, addr: addr, author: m.identity.EffectiveName, anchors: anchors}
	p.setPick(0)
	p.summary, p.rationale = newTextField(""), newTextField("")
	if set != nil {
		p.preview = set.Pair()
	}
	return m.pushLayer(p), nil
}

// stepNote moves the cursor to the next (dir > 0) or previous row carrying a
// thread; one under a fold opens the folds first.
func (l *mdDiffLayer) stepNote(m Model, dir, w, body int) Model {
	if len(l.threads) > 0 && l.partial() {
		for _, th := range l.threads {
			if l.dispOf(th.side, th.no) < 0 {
				l.unfolded = true
				l.layout(m, w, body)
				break
			}
		}
	}
	best := -1
	for _, th := range l.threads {
		i := l.dispOf(th.side, th.no)
		if i < 0 || (dir > 0 && i <= l.row) || (dir < 0 && i >= l.row) {
			continue
		}
		if best < 0 || (dir > 0 && i < best) || (dir < 0 && i > best) {
			best = i
		}
	}
	if best < 0 {
		m.statusMsg = i18n.T("no more notes")
		return m
	}
	l.row = best
	if !l.single() {
		for _, th := range l.threads { // the cursor's column: the note's
			if l.dispOf(th.side, th.no) == best {
				l.side = th.side
				break
			}
		}
	}
	l.keep(body)
	l.reveal(body)
	return m
}
