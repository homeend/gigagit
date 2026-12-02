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
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/promptstate"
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
	// The character selection (charsel.go): locked to one column (csSide:
	// 0 old, 1 new), its rows one per display row.
	cs     textSel
	csRows []charRow
	csSide int
	csPage int
}

// isMarkdownPath reports whether path names a markdown file.
func isMarkdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown":
		return true
	}
	return false
}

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
	return ok && isMarkdownPath(path) && !(v.stk == nil && v.compare)
}

// mdDiffRow is M in the . menu (the diff footer has no room for it): the
// same open the key runs.
func (m Model) mdDiffRow() (actionRow, bool) {
	if _, ok := m.topLayer().(*diffView); !ok || !m.mdDiffOffered() {
		return actionRow{}, false
	}
	return actionRow{id: "diff-rendered", key: "M", label: i18n.T("Rendered markdown"), run: func(m Model) (tea.Model, tea.Cmd) {
		nm, why := m.openMdDiff()
		nm.diffNotice = why
		return nm, nil
	}}, true
}

// openMdDiff pushes the rendered view over the diff being read, or returns
// why it cannot (a translated notice).
func (m Model) openMdDiff() (Model, string) {
	v := m.diffLayer()
	if v == nil {
		return m, i18n.T("rendered view: not available for this diff")
	}
	if v.stk == nil && v.compare {
		return m, i18n.T("rendered view: not available for this diff")
	}
	d, path, ok := m.mdDiffSource()
	switch {
	case !ok || !isMarkdownPath(path):
		return m, i18n.T("rendered view: markdown files only")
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
	var o, n []string
	for _, r := range d.full {
		if r.LeftNo > 0 {
			o = append(o, strings.TrimSuffix(r.Left, "\r"))
		}
		if r.RightNo > 0 {
			n = append(n, strings.TrimSuffix(r.Right, "\r"))
		}
	}
	l := &mdDiffLayer{title: path, context: v.context, old: strings.Join(o, "\n"), new: strings.Join(n, "\n")}
	if len(l.old) > markdown.MaxInput || len(l.new) > markdown.MaxInput {
		return m, i18n.T("rendered view: the file is too large")
	}
	if m.promptStore != nil {
		l.pref = m.promptStore.MdDiff()
	}
	return m.pushLayer(l), ""
}

// geometry is one column's text width and the left margin that centres the
// layout: a column is at most the reading width, as an overview is.
func (l *mdDiffLayer) geometry(m Model, w int) (colW, margin int) {
	rw := m.readingWidth()
	if l.pref.Single {
		return readingColumn(max(w-2, 1), rw) // 2 = the +/- sign column
	}
	colW = max(min(rw, (w-3)/2), 1) // 3 = the " │ " between the columns
	return colW, max((w-(2*colW+3))/2, 0)
}

// layout (re)builds the display rows for width w when the width, the layout
// or the fold changed. A rebuild keeps the focused change in view.
func (l *mdDiffLayer) layout(m Model, w, body int) {
	colW, margin := l.geometry(m, w)
	key := fmt.Sprintf("%d/%d/%v/%v", w, colW, l.pref.Single, l.pref.Partial)
	if key == l.key {
		return
	}
	first := l.key == ""
	l.key, l.colW, l.margin = key, colW, margin
	opts := markdown.Options{SoftBreaks: true}
	oldR := mdRows(markdown.ParseWith(l.old, opts), colW)
	newR := mdRows(markdown.ParseWith(l.new, opts), colW)
	if strings.TrimSpace(l.old) == "" { // an added file has no old rows, not one blank one
		oldR = nil
	}
	if strings.TrimSpace(l.new) == "" {
		newR = nil
	}
	res := textdiff.Compare(mdRowsText(oldR), mdRowsText(newR), textdiff.Options{})
	l.truncated = res.Truncated
	lines, blocks := textdiff.Expand(res.Rows), res.Blocks
	if l.pref.Partial {
		lines, blocks = textdiff.Collapse(res.Rows, res.Blocks, mdDiffContext)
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
		case !l.pref.Single:
			l.disp = append(l.disp, mdLine{kind: mdLinePair, a: row(oldR, r.LeftNo), b: row(newR, r.RightNo), rk: r.Kind,
				na: r.LeftNo, nb: r.RightNo, ea: eo[r.LeftNo], eb: en[r.RightNo]})
		case r.Kind == textdiff.Same:
			flush()
			lineAt[i] = len(l.disp)
			l.disp = append(l.disp, mdLine{kind: mdLineSame, b: row(newR, r.RightNo), na: r.LeftNo, nb: r.RightNo})
		default: // a changed run: every old row first, then every new one
			if r.LeftNo > 0 {
				dels = append(dels, mdLine{kind: mdLineDel, b: row(oldR, r.LeftNo), na: r.LeftNo, eb: eo[r.LeftNo]})
			}
			if r.RightNo > 0 {
				adds = append(adds, mdLine{kind: mdLineAdd, b: row(newR, r.RightNo), nb: r.RightNo, eb: en[r.RightNo]})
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
	if !first {
		l.land(body)
	}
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
	}
	return []byte(b.String())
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
	if l.cs.on || l.search.typing {
		return
	}
	l.offset += delta
	l.clamp(body)
	l.follow()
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
}

func (l *mdDiffLayer) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	l.layout(m, w, body)
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	if nm, cmd, done := l.charKey(m, msg, body); done {
		return nm, cmd
	}
	if nm, cmd, done := l.searchKey(m, msg, body); done {
		return nm, cmd
	}
	save := false
	switch msg.String() {
	case "esc", "M":
		return m.popLayer(), nil
	case "?":
		return m.pushLayer(newContentPopup(i18n.T("Help — keys"), helpFor(i18n.T("Rendered markdown diff (M)"), mdDiffHint()))), nil
	case "tab":
		l.pref.Single, save = !l.pref.Single, true
	case "m":
		l.pref.Marks, save = !l.pref.Marks, true
	case "f":
		l.pref.Partial, save = !l.pref.Partial, true
	case "n":
		l.step(1, body)
	case "p":
		l.step(-1, body)
	case "up", "k":
		l.scroll(m, -1)
	case "down", "j":
		l.scroll(m, 1)
	case "pgup":
		l.scroll(m, -body)
	case "pgdown", " ":
		l.scroll(m, body)
	case "home":
		l.scroll(m, -len(l.disp))
	case "end":
		l.scroll(m, len(l.disp))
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
	return i18n.T("[tab] 1/2 columns  [m] marks  [f] changes only  [n/p] change  [/] search  [v] select  [esc] back")
}

// paint styles display row i at width w.
func (l *mdDiffLayer) paint(i int, ln mdLine, w int) string {
	s := st()
	plain := lipgloss.NewStyle()
	lead := strings.Repeat(" ", l.margin)
	switch ln.kind {
	case mdLineFold:
		return s.diffFold.Render(padRight(truncate(lead+i18n.T("⋯ %d unchanged lines", ln.fold), w), w))
	case mdLinePair:
		ls, rs := plain, plain
		if l.pref.Marks {
			if ln.rk == textdiff.Del || ln.rk == textdiff.Changed {
				ls = s.diffDelCell
			}
			if ln.rk == textdiff.Add || ln.rk == textdiff.Changed {
				rs = s.diffAddCell
			}
		}
		used := l.margin + 2*l.colW + 3
		at, ae := l.emph(i, ln, 0)
		bt, be := l.emph(i, ln, 1)
		return lead + colouredLine("", at, ln.a.cls, ae, ls, nil, l.colW) +
			s.diffFold.Render(" │ ") + colouredLine("", bt, ln.b.cls, be, rs, nil, l.colW) +
			strings.Repeat(" ", max(w-used, 0))
	}
	sign, style := "  ", plain
	switch ln.kind {
	case mdLineDel:
		sign, style = "- ", s.diffDelCell
	case mdLineAdd:
		sign, style = "+ ", s.diffAddCell
	}
	used := l.margin + l.colW + 2
	text, emph := l.emph(i, ln, l.csSide)
	return lead + colouredLine(sign, text, ln.b.cls, emph, style, nil, l.colW+2) + strings.Repeat(" ", max(w-used, 0))
}

func (l *mdDiffLayer) render(m Model, below string) string {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	l.layout(m, w, body)
	l.clamp(body)

	right := ""
	if n := len(l.starts); n > 0 {
		right = i18n.T("change %d/%d", l.cur+1, n)
	} else {
		right = i18n.T("no changes in the rendered text")
	}
	if n := len(l.disp); n > 0 {
		right += "  " + i18n.T("rows %d–%d/%d", l.offset+1, min(l.offset+body, n), n)
	}
	if bd := l.search.badge(); bd != "" {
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
	if l.cs.on {
		hint = charSelHint(l.cs, l.csRows)
		if !l.pref.Single {
			hint += "  " + i18n.T("[tab] other column")
		}
	}
	out = append(out, st().diffFold.Render(padRight(truncate(hint, w), w)))
	return strings.Join(out, "\n")
}
