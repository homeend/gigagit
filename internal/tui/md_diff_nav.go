package tui

// The rendered markdown diff as a host of the in-view search (textsearch.go)
// and the character selection (charsel.go), and its word marks. Both work on
// the DISPLAY rows the layout built: a rebuild re-finds a kept query and ends
// a selection. Spec: docs/superpowers/specs/2026-12-02-md-rendered-nav-design.md.

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/syntax"
	"github.com/homeend/gigagit/internal/textdiff"
)

// cell is display row d's rendered row on side (0 old, 1 new): one column
// has one side; a fold line and a pair's absent side have none.
func (l *mdDiffLayer) cell(d mdLine, side int) (mdRow, bool) {
	switch d.kind {
	case mdLineFold, mdLineNote:
		return mdRow{}, false
	case mdLinePair:
		if side == 0 {
			return d.a, d.na > 0
		}
		return d.b, d.nb > 0
	}
	return d.b, true
}

// sides is how many columns a display row has.
func (l *mdDiffLayer) sides() int {
	if l.pref.Single {
		return 1
	}
	return 2
}

// --- word marks ---------------------------------------------------------

// mdWordMarks is the word marks of every changed row, by row number (index
// 0 = no row: nil). Each changed STRETCH is compared as one text — its old
// rows joined against its new rows — so a word the wrap moved to another row
// is the same word; a stretch with one side only (pure add / delete) has no
// marks, nor has a rewrite (textdiff gives up past its edit-distance guard).
func mdWordMarks(rows []textdiff.Row, oldR, newR []mdRow) (eo, en [][]emphLevel) {
	eo, en = make([][]emphLevel, len(oldR)+1), make([][]emphLevel, len(newR)+1)
	for i := 0; i < len(rows); {
		if rows[i].Kind == textdiff.Same {
			i++
			continue
		}
		var on, nn []int
		for ; i < len(rows) && rows[i].Kind != textdiff.Same; i++ {
			if n := rows[i].LeftNo; n > 0 && n <= len(oldR) {
				on = append(on, n)
			}
			if n := rows[i].RightNo; n > 0 && n <= len(newR) {
				nn = append(nn, n)
			}
		}
		if len(on) == 0 || len(nn) == 0 || mdAnyArt(oldR, on) || mdAnyArt(newR, nn) {
			continue // a drawing changes whole: no word of it is "the" change
		}
		a, b := mdJoinRows(oldR, on), mdJoinRows(newR, nn)
		if string(a.text) == string(b.text) { // the same text, drawn differently
			for k := range a.text {
				if a.cls[k] != b.cls[k] {
					a.mark(eo, k, k+1)
					b.mark(en, k, k+1)
				}
			}
			continue
		}
		ls, rs := textdiff.WordSpans(string(a.text), string(b.text))
		for _, sp := range ls {
			a.mark(eo, sp.Start, sp.End)
		}
		for _, sp := range rs {
			b.mark(en, sp.Start, sp.End)
		}
	}
	return eo, en
}

// mdJoined is a stretch's rows as one text: each row without its layout
// lead, a space between rows; at[k] is where joined rune k sits (row number
// and rune index, row 0 for a joining space).
type mdJoined struct {
	text []rune
	cls  []syntax.Class
	at   []pos
	rows []mdRow // by row number - 1, to size a row's mask
}

func mdJoinRows(rows []mdRow, nos []int) mdJoined {
	j := mdJoined{rows: rows}
	for i, no := range nos {
		r := rows[no-1]
		if i > 0 && !(r.cont && r.hard) { // a hard wrap split a word: no space was there
			j.text, j.cls, j.at = append(j.text, ' '), append(j.cls, 0), append(j.at, pos{})
		}
		t := []rune(r.text)
		for k := min(max(r.lead, 0), len(t)); k < len(t); k++ {
			var c syntax.Class
			if k < len(r.cls) {
				c = r.cls[k]
			}
			j.text, j.cls, j.at = append(j.text, t[k]), append(j.cls, c), append(j.at, pos{row: no, col: k})
		}
	}
	return j
}

// mark sets emphWord on joined runes [from, to) in their rows' masks.
func (j mdJoined) mark(masks [][]emphLevel, from, to int) {
	for k := max(from, 0); k < to && k < len(j.at); k++ {
		p := j.at[k]
		if p.row == 0 {
			continue
		}
		if masks[p.row] == nil {
			masks[p.row] = make([]emphLevel, len([]rune(j.rows[p.row-1].text)))
		}
		masks[p.row][p.col] = emphWord
	}
}

// wordMask is the word marks shown on side of display row d: always in one
// column, in two columns with the marks (m) on.
func (l *mdDiffLayer) wordMask(d mdLine, side int) []emphLevel {
	switch {
	case d.kind != mdLinePair:
		return d.eb
	case !l.pref.Marks:
		return nil
	case side == 0:
		return d.ea
	}
	return d.eb
}

// emph is what paint draws on side of display row i: its text (an empty row
// under the selection gets one cell for the cursor) and the emphasis mask —
// the word marks, the search hits over them, the selection over both.
func (l *mdDiffLayer) emph(i int, d mdLine, side int) (string, []emphLevel) {
	row, ok := l.cell(d, side)
	if !ok {
		return row.text, nil
	}
	if l.pref.Single {
		side = 0
	}
	text := row.text
	n := len([]rune(text))
	mask := overlayHits(l.wordMask(d, side), 0, n, l.search.hitsOn(i, side))
	if !l.cs.on || (!l.pref.Single && side != l.csSide) || !l.cs.touches(i) {
		return text, mask
	}
	lead := min(max(row.lead, 0), n)
	if lead == n { // nothing after the layout lead: one cell for the cursor
		text, n = text+" ", n+1
	}
	spans := charSelSpans(l.cs, i)
	for k := range spans {
		spans[k].start += lead
		if spans[k].end < 1<<29 {
			spans[k].end += lead
		}
	}
	return text, overlayHits(mask, 0, n, spans)
}

// --- search -------------------------------------------------------------

// searchLines is every shown row's text, in document order (row, then side).
func (l *mdDiffLayer) searchLines() []searchLine {
	out := make([]searchLine, 0, len(l.disp)*l.sides())
	for i, d := range l.disp {
		for side := 0; side < l.sides(); side++ {
			if r, ok := l.cell(d, side); ok {
				out = append(out, searchLine{row: i, side: side, text: r.text})
			}
		}
	}
	return out
}

// searchPos is where ] and [ measure from: the current hit while it is on
// screen, else the top row.
func (l *mdDiffLayer) searchPos(body int) searchPos {
	if c := l.search.cur; c >= 0 && c < len(l.search.hits) {
		if h := l.search.hits[c]; h.row >= l.offset && h.row < l.offset+body {
			return hitPos(h)
		}
	}
	return searchPos{row: l.offset, col: -1}
}

// goToHit makes hits[i] the current one and scrolls it into view when it is
// not: a few rows under the header, as n / p land a change.
func (l *mdDiffLayer) goToHit(i, body int) {
	if i < 0 || i >= len(l.search.hits) {
		return
	}
	l.search.cur = i
	h := l.search.hits[i]
	if row := h.row; row < l.offset || row >= l.offset+body {
		l.offset = row - min(mdDiffContext, max(body-1, 0))
	}
	l.clamp(body)
	l.follow()
	if l.cursorable(h.row) { // the cursor goes where the hit is
		l.row = h.row
		if !l.pref.Single {
			l.side = h.side
		}
	}
}

// searchKey gives the search first refusal on a key (the shape every host
// shares, see blameSearchKey).
func (l *mdDiffLayer) searchKey(m Model, msg tea.KeyMsg, body int) (Model, tea.Cmd, bool) {
	if l.search.typing {
		nm, cmd, ev := m.searchTypingKey(&l.search, msg)
		switch ev {
		case searchChanged, searchCommitted:
			l.offset = l.searchOrig
			l.search.refindFrom(l.searchLines(), l.search.origin)
			l.goToHit(l.search.cur, body)
		case searchCancelled:
			l.offset = l.searchOrig
			if l.cursorable(l.searchRow) {
				l.row, l.side = l.searchRow, l.searchSide
			}
		}
		l.clamp(body)
		l.follow()
		l.cursorIntoView(body)
		return nm, cmd, true
	}
	switch searchCommandKey(&l.search, msg) {
	case searchOpenFwd, searchOpenBack:
		l.searchOrig, l.searchRow, l.searchSide = l.offset, l.row, l.side
		l.search.open(msg.String() == "@", l.searchPos(body))
		return m.recallReset(), nil, true
	case searchNext:
		l.goToHit(stepHit(l.search.hits, l.searchPos(body), 1), body)
		return m, nil, true
	case searchPrev:
		l.goToHit(stepHit(l.search.hits, l.searchPos(body), -1), body)
		return m, nil, true
	case searchCleared:
		l.search.clear()
		return m, nil, true
	case searchIgnored:
		return m, nil, true
	}
	return m, nil, false
}

// --- character selection --------------------------------------------------

func (l *mdDiffLayer) charRows() []charRow { return l.csRows }
func (l *mdDiffLayer) charPage() int       { return max(l.csPage, 1) }

// charRowsFor is the selection's rows on side: one per display row, the
// layout's lead (a list item's hang indent) left out, a row with nothing on
// that side dead.
func (l *mdDiffLayer) charRowsFor(side int) []charRow {
	rows := make([]charRow, len(l.disp))
	for i, d := range l.disp {
		r, ok := l.cell(d, side)
		if !ok {
			rows[i] = charRow{dead: true}
			continue
		}
		t := []rune(r.text)
		rows[i] = charRow{text: t[min(max(r.lead, 0), len(t)):], wraps: r.cont, hard: r.cont && r.hard}
	}
	return rows
}

// charEnter starts the selection on side at display row `row` (the nearest
// live one); false when that side has nothing to select.
func (l *mdDiffLayer) charEnter(side, row int) bool {
	rows := l.charRowsFor(side)
	var cs textSel
	if !cs.enter(rows, pos{row: row}) {
		return false
	}
	l.cs, l.csRows, l.csSide = cs, rows, side
	return true
}

// charFollow keeps the selection's cursor on screen.
func (l *mdDiffLayer) charFollow(body int) {
	switch r := l.cs.cur.row; {
	case r < l.offset:
		l.offset = r
	case r >= l.offset+body:
		l.offset = r - body + 1
	}
	l.clamp(body)
	l.follow()
}

// charKey gives the character selection every key while it is on, and v
// when it is off; it runs before the search.
func (l *mdDiffLayer) charKey(m Model, msg tea.KeyMsg, body int) (Model, tea.Cmd, bool) {
	l.csPage = body
	if !l.cs.on {
		if msg.String() != "v" || l.search.typing {
			return m, nil, false
		}
		// Where the reader is: the current hit's row and column while it is
		// on screen, else the cursor's.
		at, side := l.row, 1
		if at >= 0 && at < len(l.disp) && !l.pref.Single {
			side = l.cursorSide(l.disp[at])
		}
		if c := l.search.cur; c >= 0 && c < len(l.search.hits) {
			if h := l.search.hits[c]; h.row >= l.offset && h.row < l.offset+body {
				at, side = h.row, h.side
				if l.pref.Single {
					side = 1
				}
			}
		}
		if !l.charEnter(side, at) && !l.charEnter(1-side, at) {
			m.statusMsg = i18n.T("▸ nothing to select")
			return m, nil, true
		}
		l.charFollow(body)
		return m, nil, true
	}
	if msg.Type == tea.KeyTab { // two columns: the other column, same row
		if !l.pref.Single {
			side, row := l.csSide, l.cs.cur.row
			if !l.charEnter(1-side, row) {
				m.statusMsg = i18n.T("▸ nothing to select")
				return m, nil, true
			}
			l.charFollow(body)
		}
		return m, nil, true
	}
	last := l.cs.cur.row
	res := charSelKey(&l.cs, l, msg)
	if !res.handled {
		return m, nil, false
	}
	if l.cs.on {
		l.charFollow(body)
	} else if l.cursorable(last) { // the cursor stays where the selection ended
		l.row = last
	}
	if res.notice != "" {
		m.statusMsg = res.notice
	}
	if res.copy != "" {
		return m, m.copyToClipboardCmd(copiedCharsText(res.count), res.copy), true
	}
	return m, nil, true
}

// mdAnyArt reports whether one of the numbered rows is a drawing's.
func mdAnyArt(rows []mdRow, nos []int) bool {
	for _, n := range nos {
		if rows[n-1].art != "" {
			return true
		}
	}
	return false
}
