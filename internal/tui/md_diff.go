package tui

// The rendered view of a markdown file's diff (M in a diff): both whole
// versions are parsed as FILES (markdown.Options.SoftBreaks) and laid out as
// rendered rows at the reading width, and the two row lists are aligned by
// their RENDERED text — so a change that only touches the markdown's
// formatting (a re-wrapped paragraph) is no change. tab switches between two
// rendered columns (old │ new) and one column. A second look at the diff's
// own two versions: nothing here changes the diff view, its hunks or notes.
// Spec: docs/superpowers/specs/2026-12-02-md-rendered-diff-design.md.

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
	"github.com/homeend/gigagit/internal/promptstate"
	"github.com/homeend/gigagit/internal/syntax"
	"github.com/homeend/gigagit/internal/textdiff"
)

// mdDiffContext is how many unchanged rows stay around a change when only
// the changes are shown (f), and how far under the header n/p land one.
const mdDiffContext = 3

type mdLineKind int

const (
	mdLinePair mdLineKind = iota // two columns: an aligned old/new row
	mdLineSame                   // one column: an unchanged row
	mdLineDel                    // one column: an old row of a change
	mdLineAdd                    // one column: a new row of a change
	mdLineFold                   // fold unchanged rows stand here
	mdLineNote                   // one row of a note's box, under its block's last row
)

// mdLine is one display row, kept unpainted: only the rows on screen are
// styled.
type mdLine struct {
	kind mdLineKind
	a, b mdRow         // pair: old and new; otherwise b is the row
	rk   textdiff.Kind // pair: how the two sides differ
	fold int
	// na / nb are the rows' numbers in the old / new layout (0: no row on
	// that side); ea / eb the word marks of a changed pair (one column: eb
	// is the row's own).
	na, nb int
	ea, eb []emphLevel
	// note is a box row and nside the column it sits in (mdLineNote); noted
	// marks a fold that hides a row carrying a note.
	note  noteLine
	nside int
	noted bool
}

type mdDiffLayer struct {
	title, context string
	old, new       string
	pref           promptstate.MdDiff
	offset         int // top visible display row
	cur            int // the focused change (index into starts)

	key       string // what the layout below was built for
	colW      int
	margin    int
	disp      []mdLine
	starts    []int // each change's first display row
	truncated bool  // the aligner skipped the alignment (size guard)

	// The in-view search (textsearch.go) over the display rows, and the
	// scroll esc restores while a query is typed.
	search     textSearch
	searchOrig int
	searchRow  int // the cursor a cancelled search restores
	searchSide int
	// The character selection (charsel.go): locked to one column (csSide:
	// 0 old, 1 new), its rows one per display row.
	cs     textSel
	csRows []charRow
	csSide int
	csPage int

	// The line cursor: a display row and, in two columns, the column asked
	// for (0 old, 1 new; a row with nothing there shows it on the other).
	row, side int
	// rows are the two full layouts (old, new) the display rows number into;
	// threads the diff's notes placed on them (md_diff_notes.go).
	rows    [2][]mdRow
	threads []mdThread
	// srcAt / srcLen name the diff rows the texts were read from: when the
	// diff below reloads, the texts are read again (gen counts the changes).
	srcAt  *textdiff.Row
	srcLen int
	gen    int
	// kind is what the file is read as: markdown or HTML (mddiff.Parse).
	kind mddiff.Kind
	// unfolded opens the folds for a landing (: or a note step) without
	// touching the remembered f choice.
	unfolded bool
	jump     lineJump
	// geo / builtGen are what the rows on screen were laid out for (the
	// geometry part of key, the text generation).
	geo      string
	builtGen int
	builtDg  int // the drawing pass (dgGen) the rows were laid out with
	// Diagrams (md_diff_diagrams.go): dgOn shows them drawn; dgGen counts
	// the background passes that landed, dgSig names what the last one was
	// started for and dgEpoch forces a new one; dgWaiting / dgNotes / dgCut
	// are what the layout found (not drawn yet, refused and why, cut at the
	// column); dgAsked: the install offer was made in this view.
	dgOn      bool
	dgGen     int
	dgSig     string
	dgEpoch   int
	dgWaiting bool
	dgBusy    bool // a pass for dgSig is in flight
	dgNotes   [2][]diagram.Drawn
	dgCut     bool
	dgAsked   bool
	// file: the view shows ONE text (new), a file read outside a diff
	// (md_file.go) — one column, no changes, no diff below to read notes from.
	file bool
	// auto: [ui] rendered_diff opened the view with its diff (leave).
	auto bool
	// stack is the overview split's stacked pane a one-file view was opened
	// from (nil otherwise): N / P step its files (md_step.go).
	stack *stackPane
	// doc is the file document a one-file view was opened over (nil: blame);
	// docAt / docLen name the lines its text was read from, stale: it has no
	// text to read now and the view shows the last one (refreshFile). fnotes
	// are its notes placed on the rows (md_file.go).
	doc    *openFile
	docAt  *contentLine
	docLen int
	stale  bool
	fnotes []mdFileNote
	// docs are the two texts parsed (old, new), for text generation
	// docsFor-1: parsed once, laid out as often as the view changes (parsed).
	docs    [2]markdown.Doc
	docsFor int
	parses  int // how often the texts were parsed (a test's meter)
}

// parsed is the two texts as documents. A text is parsed once per change of
// it (gen): tab, f, a resize, a note or a drawing lay the same documents out
// again. Nothing writes into them — diagram.Replace copies what it changes.
func (l *mdDiffLayer) parsed() [2]markdown.Doc {
	if l.docsFor != l.gen+1 {
		l.parses++
		l.docs = [2]markdown.Doc{mddiff.Parse(l.kind, l.old), mddiff.Parse(l.kind, l.new)}
		l.docsFor = l.gen + 1
	}
	return l.docs
}

// single / partial / marks are the remembered choices as this view applies
// them: a file's one text is always one whole column with nothing marked.
func (l *mdDiffLayer) single() bool  { return l.file || l.pref.Single }
func (l *mdDiffLayer) partial() bool { return !l.file && l.pref.Partial && !l.unfolded }
func (l *mdDiffLayer) marks() bool   { return !l.file && !l.pref.Plain }

// isMarkdownPath reports whether path names a markdown file.
func isMarkdownPath(path string) bool { return mddiff.KindOf(path) == mddiff.Markdown }

// renderedPath reports whether the rendered view is offered for path: a
// markdown or an HTML file (mddiff.KindOf — the rule gg web shares).
func renderedPath(path string) bool { return mddiff.KindOf(path) != "" }

// mdDiffSource is the diff being read and its path: the view itself, or the
// cursor's file in a stack.
func (m Model) mdDiffSource() (d *diffView, path string, ok bool) {
	v := m.diffLayer()
	if v == nil {
		return nil, "", false
	}
	if v.stk == nil {
		return v, v.title, true
	}
	i := v.curFile()
	if i < 0 || i >= len(v.stk.files) || v.stk.files[i].summary {
		return nil, "", false
	}
	return v.stk.files[i].d, v.stk.files[i].path, true
}

// mdDiffOffered reports whether the diff being read is a markdown file's —
// what the . menu asks before it lists the row.
func (m Model) mdDiffOffered() bool {
	v := m.diffLayer()
	_, path, ok := m.mdDiffSource()
	return ok && renderedPath(path) && !(v.stk == nil && v.compare)
}

// mdDiffRow is M in the . menu (the diff footer has no room for it): the
// same open the key runs.
func (m Model) mdDiffRow() (actionRow, bool) {
	if _, ok := m.topLayer().(*diffView); !ok || !m.mdDiffOffered() {
		return actionRow{}, false
	}
	label := i18n.T("Rendered markdown")
	if _, path, _ := m.mdDiffSource(); mddiff.KindOf(path).Diagram() {
		label = i18n.T("Rendered diagram")
	} else if !isMarkdownPath(path) {
		label = i18n.T("Rendered HTML")
	}
	return actionRow{id: "diff-rendered", key: "M", label: label, run: func(m Model) (tea.Model, tea.Cmd) {
		nm, why := m.openMdDiff()
		nm.diffNotice = why
		return nm, nil
	}}, true
}

// openMdDiff pushes the rendered view over the diff being read, or returns
// why it cannot (a translated notice).
func (m Model) openMdDiff() (Model, string) { return m.openMdDiffAs(false) }

// openMdDiffAs is openMdDiff; auto is the setting opening the view by itself
// ([ui] rendered_diff): a diff with no change in its rendered text stays the
// source diff, since the rendered view would show nothing of it.
func (m Model) openMdDiffAs(auto bool) (Model, string) {
	v := m.diffLayer()
	if v == nil {
		return m, i18n.T("rendered view: not available for this diff")
	}
	if v.stk == nil && v.compare {
		return m, i18n.T("rendered view: not available for this diff")
	}
	d, path, ok := m.mdDiffSource()
	switch {
	case !ok || !renderedPath(path):
		return m, i18n.T("rendered view: markdown, HTML and diagram files only")
	case d == nil:
		if f := v.stk.files[v.curFile()]; f.conflict || f.load == stackLoaded {
			return m, i18n.T("rendered view: not available for this diff")
		}
		return m, i18n.T("rendered view: the diff is still loading")
	case d.loading:
		return m, i18n.T("rendered view: the diff is still loading")
	case d.binary || d.err != nil:
		return m, i18n.T("rendered view: not a text file")
	case d.tooLarge || d.truncated:
		return m, i18n.T("rendered view: the file is too large")
	}
	l := &mdDiffLayer{title: path, context: v.context, side: 1, kind: mddiff.KindOf(path)}
	l.old, l.new = mdDiffTexts(d.full)
	if len(d.full) > 0 {
		l.srcAt, l.srcLen = &d.full[0], len(d.full)
	}
	if len(l.old) > markdown.MaxInput || len(l.new) > markdown.MaxInput {
		return m, i18n.T("rendered view: the file is too large")
	}
	if docs := l.parsed(); len(docs[0].Blocks) == 0 && len(docs[1].Blocks) == 0 {
		// a page built by its scripts, a file of comments: nothing to read
		return m, i18n.T("rendered view: this file shows no text")
	}
	if m.promptStore != nil {
		l.pref = m.promptStore.MdDiff()
	}
	// a diagram file is drawn at once: opening it rendered asks for the drawing
	l.dgOn = l.pref.Diagrams == promptstate.DiagramsOn || l.kind.Diagram()
	m = m.pushLayer(l)
	if auto {
		w, h := m.overlayDims()
		l.layout(m, w, max(h-2, 1))
		if len(l.starts) == 0 && !l.truncated {
			return m.popLayer(), i18n.T("no changes in the rendered text")
		}
		l.auto = true
	}
	if l.pref.Diagrams == "" && !l.kind.Diagram() {
		if n := l.diagramCount(); n > 0 {
			m = m.askDiagrams(n)
		}
	}
	return m, ""
}

// mdDiffTexts is the two whole texts of a diff's rows, line N of each being
// source line N of its side (mddiff.Texts: the rule gg web shares).
func mdDiffTexts(full []textdiff.Row) (old, new string) { return mddiff.Texts(full) }

// refresh reads the texts again when the diff below was reloaded, so a line
// number here is never one of an older text.
func (l *mdDiffLayer) refresh(m Model) {
	if l.file {
		l.refreshFile()
		return
	}
	_, d, ok := l.noteSource(m)
	if !ok || d.loading || len(d.full) == 0 {
		return
	}
	if &d.full[0] == l.srcAt && len(d.full) == l.srcLen {
		return
	}
	l.srcAt, l.srcLen = &d.full[0], len(d.full)
	o, n := mdDiffTexts(d.full)
	if (o == l.old && n == l.new) || len(o) > markdown.MaxInput || len(n) > markdown.MaxInput {
		return
	}
	l.old, l.new = o, n
	l.gen++
}

// geometry is one column's text width and the left margin that centres the
// layout: a column is at most the reading width, as an overview is.
func (l *mdDiffLayer) geometry(m Model, w int) (colW, margin int) {
	rw := m.readingWidth()
	if l.single() {
		return readingColumn(max(w-2, 1), rw) // 2 = the +/- sign column
	}
	colW = max(min(rw, (w-3)/2), 1) // 3 = the " │ " between the columns
	return colW, max((w-(2*colW+3))/2, 0)
}

// layout (re)builds the display rows for width w when the width, the layout
// or the fold changed. A rebuild keeps the focused change in view.
func (l *mdDiffLayer) layout(m Model, w, body int) {
	colW, margin := l.geometry(m, w)
	partial := l.partial()
	geo := fmt.Sprintf("%d/%d/%v/%v", w, colW, l.single(), partial)
	if l.cs.on && geo == l.geo {
		return // a reload under a selection waits: a rebuild would end it
	}
	l.refresh(m)
	key := fmt.Sprintf("%s/%d/%s/%v/%d", geo, l.gen, l.noteSig(m), l.dgOn, l.dgGen)
	if key == l.key {
		return
	}
	first := l.key == ""
	l.geo = geo
	// The cursor's rows, its source line, and where it sat on screen.
	ca, cb, rel, wasW := 0, 0, l.row-l.offset, l.colW
	cside, cline, _, _ := l.cursorLines()
	ccol := l.cursorCol()
	if l.row >= 0 && l.row < len(l.disp) {
		ca, cb = l.disp[l.row].na, l.disp[l.row].nb
	}
	l.key, l.colW, l.margin = key, colW, margin
	l.dgWaiting, l.dgNotes, l.dgCut = false, [2][]diagram.Drawn{}, false
	docs := l.parsed()
	oldR := mdRows(l.drawn(docs[0], colW, 0), colW)
	newR := mdRows(l.drawn(docs[1], colW, 1), colW)
	l.dgCut = mdArtCut(oldR) || mdArtCut(newR)
	if strings.TrimSpace(l.old) == "" { // an added file has no old rows, not one blank one
		oldR = nil
	}
	if strings.TrimSpace(l.new) == "" {
		newR = nil
	}
	var res textdiff.Result
	var lines []textdiff.Line
	var blocks []int
	if !l.file { // a file's one text has nothing to align
		res = textdiff.Compare(mdRowsText(oldR), mdRowsText(newR), textdiff.Options{})
		lines, blocks = textdiff.Expand(res.Rows), res.Blocks
		if partial {
			lines, blocks = textdiff.Collapse(res.Rows, res.Blocks, mdDiffContext)
		}
	}
	l.truncated = res.Truncated
	mdLevelTags(res.Rows, oldR, newR)
	l.rows = [2][]mdRow{oldR, newR}
	boxes := l.placeNotes(m, colW)
	// with is a display row and, under it, the boxes of the notes on it.
	with := func(d mdLine) []mdLine {
		out := []mdLine{d}
		for side, no := range [2]int{d.na, d.nb} {
			for _, nl := range boxes[[2]int{side, no}] {
				out = append(out, mdLine{kind: mdLineNote, note: nl, nside: side})
			}
		}
		return out
	}
	row := func(rows []mdRow, no int) mdRow {
		if no < 1 || no > len(rows) {
			return mdRow{}
		}
		return rows[no-1]
	}
	eo, en := mdWordMarks(res.Rows, oldR, newR)
	l.disp = l.disp[:0]
	lineAt := make([]int, len(lines)) // line index → its display row (a change's first line: the change's first row)
	if l.file {
		for i := range newR {
			l.disp = append(l.disp, with(mdLine{kind: mdLineSame, b: newR[i], nb: i + 1})...)
		}
	}
	var dels, adds []mdLine
	flush := func() {
		l.disp = append(append(l.disp, dels...), adds...)
		dels, adds = nil, nil
	}
	for i, ln := range lines {
		lineAt[i] = len(l.disp) + len(dels) + len(adds)
		r := ln.Row
		switch {
		case ln.Fold > 0:
			flush()
			lineAt[i] = len(l.disp)
			l.disp = append(l.disp, mdLine{kind: mdLineFold, fold: ln.Fold})
		case !l.single():
			l.disp = append(l.disp, with(mdLine{kind: mdLinePair, a: row(oldR, r.LeftNo), b: row(newR, r.RightNo), rk: r.Kind,
				na: r.LeftNo, nb: r.RightNo, ea: eo[r.LeftNo], eb: en[r.RightNo]})...)
		case r.Kind == textdiff.Same:
			flush()
			lineAt[i] = len(l.disp)
			l.disp = append(l.disp, with(mdLine{kind: mdLineSame, b: row(newR, r.RightNo), na: r.LeftNo, nb: r.RightNo})...)
		default: // a changed run: every old row first, then every new one
			if r.LeftNo > 0 {
				dels = append(dels, with(mdLine{kind: mdLineDel, b: row(oldR, r.LeftNo), na: r.LeftNo, eb: eo[r.LeftNo]})...)
			}
			if r.RightNo > 0 {
				adds = append(adds, with(mdLine{kind: mdLineAdd, b: row(newR, r.RightNo), nb: r.RightNo, eb: en[r.RightNo]})...)
			}
		}
	}
	flush()
	l.starts = l.starts[:0]
	for _, b := range blocks {
		if b >= 0 && b < len(lineAt) {
			l.starts = append(l.starts, lineAt[b])
		}
	}
	l.cur = max(min(l.cur, len(l.starts)-1), 0)
	l.markNotedFolds(boxes)
	if first {
		l.row = l.snap(0, 1)
	} else { // the cursor stays on its row, and where it was on screen
		if (colW != wasW || l.gen != l.builtGen || l.dgGen != l.builtDg) && cline > 0 { // the rows were laid out anew: only the source line still names the place
			ca, cb = 0, 0
			if no := mdRowAtCol(l.rows[cside], cline, ccol); cside == 0 {
				ca = no
			} else {
				cb = no
			}
		}
		l.row = l.rowNear(ca, cb)
		if !l.single() && cline > 0 {
			l.side = cside
		}
		l.offset = l.row - rel
		l.clamp(body)
		l.follow()
		// A change the cursor stands in keeps the focus (n / p put the cursor
		// on the change they land): an earlier change on screen above it must
		// not take the focus because the rows were laid out again. Only while
		// that change starts on screen — a focus above the top row means "past
		// the last change" to step, and n would stop working.
		if l.row >= 0 && l.row < len(l.disp) {
			d := l.disp[l.row]
			if d.kind == mdLineDel || d.kind == mdLineAdd || (d.kind == mdLinePair && d.rk != textdiff.Same) {
				at := -1
				for i, s := range l.starts {
					if s <= l.row {
						at = i
					}
				}
				if at >= 0 && l.starts[at] >= l.offset {
					l.cur = at
				}
			}
		}
	}
	l.builtGen, l.builtDg = l.gen, l.dgGen
	// The rows moved: a selection over them is gone, a kept query is found
	// again from the top row.
	l.cs.leave()
	l.csRows = nil
	if l.search.query != "" {
		l.clamp(body)
		top := searchPos{row: l.offset, col: -1}
		if l.search.typing { // what esc restores and the next rune measures from
			l.searchOrig, l.search.origin = l.offset, top
		}
		l.search.refindFrom(l.searchLines(), top)
	}
}

// mdRowsText is what the aligner compares, one row per line: the row's text
// and how each rune is drawn — so text that only changes its look (bold to
// plain) is a change, and markup that renders the same is not.
func mdRowsText(rows []mdRow) []byte {
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(r.text)
		b.WriteByte(0x1f)
		for _, c := range r.cls {
			b.WriteByte('a' + byte(c)%26)
		}
		if r.art != "" { // a drawing's row: equal only to a row of the same drawing
			b.WriteByte(0x1e)
			b.WriteString(r.art)
		}
		if r.lvl > 0 { // a heading: equal only to one of its level, though all levels are drawn alike
			b.WriteByte(0x1d)
			b.WriteByte('0' + byte(r.lvl))
		}
	}
	return []byte(b.String())
}

// mdLevelTags finds the headings whose LEVEL is all that changed — the same
// text, drawn the same, on both sides of one changed stretch — and names the
// level on each (mdRow.tag, on the heading's last row). The view draws every
// level alike, so without the tag such a change would be two identical rows
// marked as different; with it the rows say what differs.
func mdLevelTags(rows []textdiff.Row, oldR, newR []mdRow) {
	same := func(a, b mdRow) bool {
		return a.text == b.text && slices.Equal(a.cls, b.cls)
	}
	ends := func(rs []mdRow, no int) bool { return no >= len(rs) || !rs[no].cont }
	for i := 0; i < len(rows); {
		if rows[i].Kind == textdiff.Same {
			i++
			continue
		}
		var on, nn []int
		for ; i < len(rows) && rows[i].Kind != textdiff.Same; i++ {
			if n := rows[i].LeftNo; n > 0 && n <= len(oldR) && oldR[n-1].lvl > 0 {
				on = append(on, n)
			}
			if n := rows[i].RightNo; n > 0 && n <= len(newR) && newR[n-1].lvl > 0 {
				nn = append(nn, n)
			}
		}
		used := map[int]bool{}
		for _, a := range on {
			for _, b := range nn {
				o, n := &oldR[a-1], &newR[b-1]
				if used[b] || o.lvl == n.lvl || !same(*o, *n) {
					continue
				}
				used[b] = true
				if ends(oldR, a) && ends(newR, b) {
					o.tag, n.tag = i18n.T("(level %d)", o.lvl), i18n.T("(level %d)", n.lvl)
				}
				break
			}
		}
	}
}

// mdTagged is what paint draws for a row that carries a level tag: the text,
// two spaces, the tag (dim). The tag always shows: a row with no room for it
// gives up its end, with an ellipsis. Not part of the row's text — a search
// does not find it and a copy does not take it.
func mdTagged(text string, cls []syntax.Class, r mdRow, colW int) (string, []syntax.Class) {
	if r.tag == "" {
		return text, cls
	}
	tail := "  " + r.tag
	if room := colW - lipgloss.Width(tail); room < 2 {
		return text, cls // a column too narrow to hold the tag at all
	} else if lipgloss.Width(text) > room {
		c := mdClip(mdRow{text: text, cls: sliceMask(cls, 0, len([]rune(text)))}, max(room-1, 0))
		text, cls = c.text+"…", append(c.cls, syntax.Plain)
	}
	out := append([]syntax.Class{}, sliceMask(cls, 0, len([]rune(text)))...)
	for range []rune(tail) {
		out = append(out, syntax.Comment)
	}
	return text + tail, out
}

func (l *mdDiffLayer) clamp(body int) {
	l.offset = max(min(l.offset, len(l.disp)-body), 0)
}

// land scrolls the focused change a few rows under the header.
func (l *mdDiffLayer) land(body int) {
	if l.cur >= 0 && l.cur < len(l.starts) {
		l.offset = l.starts[l.cur] - min(mdDiffContext, max(body-1, 0))
	}
	l.clamp(body)
}

// follow makes the focused change the first one at or under the top row
// (the last one when none is) — what a scroll leaves in focus.
func (l *mdDiffLayer) follow() {
	for i, s := range l.starts {
		if s >= l.offset {
			l.cur = i
			return
		}
	}
	l.cur = max(len(l.starts)-1, 0)
}

// scroll moves the view by delta rows (keys and the mouse wheel). While the
// selection is on the view follows its cursor: the wheel does nothing.
func (l *mdDiffLayer) scroll(m Model, delta int) {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	l.layout(m, w, body)
	if l.cs.on || l.search.typing || l.jump.typing {
		return
	}
	l.offset += delta
	l.clamp(body)
	l.follow()
	l.cursorIntoView(body)
}

// step moves the focus to the next (dir > 0) or previous change. The focused
// change is the first one at or under the top row (follow), or the last one
// when the view is past them all — so a focused change that lies off screen
// in the direction asked for is itself the answer.
func (l *mdDiffLayer) step(dir, body int) {
	if len(l.starts) == 0 {
		return
	}
	s := l.starts[l.cur]
	above, under := s < l.offset, s >= l.offset+body
	switch {
	case dir > 0 && above: // past the last change: nothing further down
		return
	case dir > 0 && !under && l.cur < len(l.starts)-1:
		l.cur++
	case dir < 0 && !above && l.cur > 0:
		l.cur--
	}
	l.land(body)
	l.row = l.snap(l.starts[l.cur], 1)
}

func (l *mdDiffLayer) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	l.layout(m, w, body)
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	if nm, cmd, done := l.jumpKey(m, msg, w, body); done {
		return nm, cmd
	}
	if nm, cmd, done := l.charKey(m, msg, body); done {
		return nm, cmd
	}
	if nm, cmd, done := l.searchKey(m, msg, body); done {
		return nm, cmd
	}
	if l.file {
		return l.updateFile(m, msg, body)
	}
	if nm, cmd, done := l.noteKey(m, msg, w, body); done {
		return nm, cmd
	}
	save := false
	switch msg.String() {
	case "esc":
		return l.leave(m, true)
	case "M":
		return l.leave(m, false)
	case "?":
		return m.pushLayer(newContentPopup(i18n.T("Help — keys"), helpFor(i18n.T("Rendered diff (M)"), mdDiffHint()))), nil
	case "tab":
		l.pref.Single, save = !l.pref.Single, true
	case "h": // not m: M opens and leaves this view
		l.pref.Plain, save = !l.pref.Plain, true
	case "g":
		return l.toggleDiagrams(m), nil
	case "f":
		if l.unfolded && l.pref.Partial { // a landing opened the folds: f closes them again
			l.unfolded = false
			l.layout(m, w, body)
			break
		}
		l.unfolded = false
		l.pref.Partial, save = !l.pref.Partial, true
	case "N":
		return l.stepFile(m, 1)
	case "P":
		return l.stepFile(m, -1)
	case "n":
		l.step(1, body)
	case "p":
		l.step(-1, body)
	case "alt+left":
		l.side = 0
	case "alt+right":
		l.side = 1
	case "up", "k":
		l.move(-1, body)
	case "down", "j":
		l.move(1, body)
	case "pgup":
		l.move(-body, body)
	case "pgdown", " ":
		l.move(body, body)
	case "home":
		l.move(-len(l.disp), body)
	case "end":
		l.move(len(l.disp), body)
	}
	if save {
		l.layout(m, w, body)
		if m.promptStore != nil {
			_ = m.promptStore.SetMdDiff(l.pref) // UX memory is best-effort
		}
	}
	return m, nil
}

// mdDiffHint is the view's key line.
func mdDiffHint() string {
	return i18n.T("[tab] cols  [h] highlight  [f] changes  [g] charts  [n/p] next  [N/P] file  [/] find  [v] copy  [c] note  [:] line  [esc] back")
}

// paint styles display row i at width w.
func (l *mdDiffLayer) paint(i int, ln mdLine, w int) string {
	s := st()
	plain := lipgloss.NewStyle()
	lead := strings.Repeat(" ", l.margin)
	switch ln.kind {
	case mdLineFold:
		text := i18n.T("⋯ %d unchanged lines", ln.fold)
		if ln.noted {
			text += " ◆"
		}
		return s.diffFold.Render(padRight(truncate(lead+text, w), w))
	case mdLineNote:
		box := noteBoxCell(ln.note, l.colW)
		box += strings.Repeat(" ", max(l.colW-lipgloss.Width(box), 0))
		blank := strings.Repeat(" ", l.colW)
		var out string
		switch {
		case l.single():
			out = lead + "  " + box
		case ln.nside == 0:
			out = lead + box + s.diffFold.Render(" │ ") + blank
		default:
			out = lead + blank + s.diffFold.Render(" │ ") + box
		}
		return out + strings.Repeat(" ", max(w-lipgloss.Width(out), 0))
	case mdLinePair:
		ls, rs := plain, plain
		if l.marks() {
			if ln.rk == textdiff.Del || ln.rk == textdiff.Changed {
				ls = s.diffDelCell
			}
			if ln.rk == textdiff.Add || ln.rk == textdiff.Changed {
				rs = s.diffAddCell
			}
		}
		if i == l.row && !l.cs.on { // the cursor: its column's whole row
			if l.cursorSide(ln) == 0 {
				ls = s.diffCursorRow
			} else {
				rs = s.diffCursorRow
			}
		}
		used := l.margin + 2*l.colW + 3
		at, ae := l.emph(i, ln, 0)
		bt, be := l.emph(i, ln, 1)
		at, acls := mdTagged(at, ln.a.cls, ln.a, l.colW)
		bt, bcls := mdTagged(bt, ln.b.cls, ln.b, l.colW)
		return lead + colouredLine("", at, acls, ae, ls, nil, l.colW) +
			s.diffFold.Render(" │ ") + colouredLine("", bt, bcls, be, rs, nil, l.colW) +
			strings.Repeat(" ", max(w-used, 0))
	}
	sign, style := "  ", plain
	switch ln.kind {
	case mdLineDel:
		sign, style = "- ", s.diffDelCell
	case mdLineAdd:
		sign, style = "+ ", s.diffAddCell
	}
	if i == l.row && !l.cs.on {
		style = s.diffCursorRow
	}
	used := l.margin + l.colW + 2
	text, emph := l.emph(i, ln, l.csSide)
	text, cls := mdTagged(text, ln.b.cls, ln.b, l.colW)
	return lead + colouredLine(sign, text, cls, emph, style, nil, l.colW+2) + strings.Repeat(" ", max(w-used, 0))
}

func (l *mdDiffLayer) render(m Model, below string) string {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	l.layout(m, w, body)
	l.clamp(body)

	right := ""
	if n := len(l.starts); n > 0 {
		right = i18n.T("change %d/%d", l.cur+1, n)
	} else if !l.file {
		right = i18n.T("no changes in the rendered text")
	}
	if n := len(l.disp); n > 0 {
		right += "  " + i18n.T("rows %d–%d/%d", l.offset+1, min(l.offset+body, n), n)
	}
	if at := l.cursorLabel(); at != "" {
		right = at + "  " + right
	}
	if bd := l.search.badge(); bd != "" && !l.jump.typing {
		right = bd + "  " + right
	}
	if bd := l.jump.badge(); bd != "" {
		right = bd + "  " + right
	}
	if m.statusMsg != "" && !m.running && m.statusMsg != m.stickyMsg {
		// The view covers the status bar: a copy's message and the
		// selection's notices sit on the header until the next key.
		right = m.statusMsg + "  " + right
	}
	note := ""
	if l.truncated {
		note = i18n.T("  (alignment skipped: large file)")
	}
	if l.file && l.stale {
		note += i18n.T("  (the file changed — showing the last text read)")
	}
	note += l.diagramNote()
	avail := max(w-lipgloss.Width(right)-2, 1)
	tail := "  " + l.context + note
	// A path that does not fit is cut in the middle: the file name stays.
	title := elidePath(l.title, max(avail-lipgloss.Width(i18n.T("rendered: %s", ""))-lipgloss.Width(tail), 12))
	head := i18n.T("rendered: %s", title) + tail
	header := truncate(padRight(truncate(head, avail), avail)+"  "+right, w)

	out := make([]string, 0, h)
	out = append(out, padRight(header, w))
	for i := 0; i < body; i++ {
		if j := l.offset + i; j < len(l.disp) {
			out = append(out, l.paint(j, l.disp[j], w))
		} else {
			out = append(out, strings.Repeat(" ", w))
		}
	}
	hint := mdDiffHint()
	if l.file {
		hint = mdFileHint()
		if len(l.fnotes) > 0 {
			hint = mdFileNoteHint()
		}
		if l.stack != nil {
			hint = i18n.T("[N/P] file") + "  " + hint
		}
	}
	hint = fitHint(hint, w)
	if l.cs.on {
		hint = charSelHint(l.cs, l.csRows)
		if !l.single() {
			hint += "  " + i18n.T("[tab] other column")
		}
	}
	out = append(out, st().diffFold.Render(padRight(truncate(hint, w), w)))
	return strings.Join(out, "\n")
}
