package tui

// SPIKE (throwaway): a rendered view of a markdown file's diff, opened with M
// from a diff. Both whole versions are parsed and laid out as rendered rows;
// the two row lists are aligned by their RENDERED text, so a change that only
// touches the markdown's formatting (a re-wrapped paragraph) is no change.
// tab switches the layout: two rendered columns (old | new) or one column.

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/textdiff"
)

type mdDiffLayer struct {
	title    string
	old, new string
	single   bool // one column (false = two columns side by side)
	marks    bool // two columns: tint the changed rows
	partial  bool // only the changed rows, three rows around each
	offset   int

	key        string // what the cache below was laid out for
	oldR, newR []mdRow
	lines      []textdiff.Line
	nChanges   int
}

// isMarkdownPath reports whether path names a markdown file.
func isMarkdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown":
		return true
	}
	return false
}

// openMdDiffSpike opens the rendered view over the diff being read (the
// cursor's file in a stack).
func (m Model) openMdDiffSpike() (Model, bool) {
	v := m.diffLayer()
	if v == nil {
		return m, false
	}
	d, title := v, v.title
	if v.stk != nil {
		i := v.curFile()
		if i < 0 || i >= len(v.stk.files) || v.stk.files[i].d == nil {
			return m, false
		}
		d, title = v.stk.files[i].d, v.stk.files[i].path
	}
	if !isMarkdownPath(title) || d.binary || d.tooLarge || d.loading {
		return m, false
	}
	var o, n []string
	for _, r := range d.full {
		if r.LeftNo > 0 {
			o = append(o, r.Left)
		}
		if r.RightNo > 0 {
			n = append(n, r.Right)
		}
	}
	return m.pushLayer(&mdDiffLayer{title: title, old: strings.Join(o, "\n"), new: strings.Join(n, "\n")}), true
}

// geometry is the text width of one column and the left margin that centres
// the layout: each column is at most the reading width, as an overview is.
func (l *mdDiffLayer) geometry(m Model, w int) (colW, margin int) {
	rw := m.readingWidth()
	if l.single {
		col, mg := readingColumn(w-2, rw) // 2 = the +/- sign column
		return col, mg
	}
	colW = min(rw, (w-3)/2) // 3 = the " │ " between the columns
	if colW < 10 {
		colW = 10
	}
	return colW, max((w-(2*colW+3))/2, 0)
}

func (l *mdDiffLayer) layout(m Model, w int) (colW, margin int) {
	colW, margin = l.geometry(m, w)
	key := fmt.Sprintf("%d/%v", colW, l.partial)
	if key == l.key {
		return
	}
	l.key = key
	l.oldR = mdRows(softBreaks(markdown.Parse(l.old)), colW)
	l.newR = mdRows(softBreaks(markdown.Parse(l.new)), colW)
	text := func(rows []mdRow) []byte {
		var b strings.Builder
		for i, r := range rows {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(r.text)
		}
		return []byte(b.String())
	}
	res := textdiff.Compare(text(l.oldR), text(l.newR), textdiff.Options{})
	l.nChanges = len(res.Blocks)
	if l.partial {
		l.lines, _ = textdiff.Collapse(res.Rows, res.Blocks, 3)
	} else {
		l.lines = textdiff.Expand(res.Rows)
	}
	return
}

func (l *mdDiffLayer) row(rows []mdRow, no int) mdRow {
	if no < 1 || no > len(rows) {
		return mdRow{}
	}
	return rows[no-1]
}

// display paints every row of the current layout at width w.
func (l *mdDiffLayer) display(m Model, w int) []string {
	colW, margin := l.layout(m, w)
	s := st()
	plain := lipgloss.NewStyle()
	lead := strings.Repeat(" ", margin)
	var out []string
	fold := func(n int) {
		out = append(out, s.diffFold.Render(padRight(lead+fmt.Sprintf("⋯ %d unchanged rows", n), w)))
	}
	if !l.single {
		for _, ln := range l.lines {
			if ln.Fold > 0 {
				fold(ln.Fold)
				continue
			}
			r := ln.Row
			ls, rs := plain, plain
			if l.marks {
				if r.Kind == textdiff.Del || r.Kind == textdiff.Changed {
					ls = s.diffDelCell
				}
				if r.Kind == textdiff.Add || r.Kind == textdiff.Changed {
					rs = s.diffAddCell
				}
			}
			a, b := l.row(l.oldR, r.LeftNo), l.row(l.newR, r.RightNo)
			out = append(out, lead+colouredLine("", a.text, a.cls, nil, ls, nil, colW)+
				s.diffFold.Render(" │ ")+colouredLine("", b.text, b.cls, nil, rs, nil, colW))
		}
		return out
	}
	// One column: unchanged rows once; in a changed run the old rows first
	// (red, "-"), then the new ones (green, "+").
	var dels, adds []string
	flush := func() {
		out = append(out, dels...)
		out = append(out, adds...)
		dels, adds = nil, nil
	}
	for _, ln := range l.lines {
		if ln.Fold > 0 {
			flush()
			fold(ln.Fold)
			continue
		}
		r := ln.Row
		if r.Kind == textdiff.Same {
			flush()
			b := l.row(l.newR, r.RightNo)
			out = append(out, lead+colouredLine("  ", b.text, b.cls, nil, plain, nil, colW+2))
			continue
		}
		if r.LeftNo > 0 {
			a := l.row(l.oldR, r.LeftNo)
			dels = append(dels, lead+colouredLine("- ", a.text, a.cls, nil, s.diffDelCell, nil, colW+2))
		}
		if r.RightNo > 0 {
			b := l.row(l.newR, r.RightNo)
			adds = append(adds, lead+colouredLine("+ ", b.text, b.cls, nil, s.diffAddCell, nil, colW+2))
		}
	}
	flush()
	return out
}

func (l *mdDiffLayer) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	n := len(l.display(m, w))
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "M":
		return m.popLayer(), nil
	case "tab":
		l.single = !l.single
	case "m":
		l.marks = !l.marks
	case "f":
		l.partial = !l.partial
		l.offset = 0
	case "up", "k":
		l.offset--
	case "down", "j":
		l.offset++
	case "pgup":
		l.offset -= body
	case "pgdown", " ":
		l.offset += body
	case "home":
		l.offset = 0
	case "end":
		l.offset = n
	}
	n = len(l.display(m, w))
	l.offset = max(min(l.offset, n-body), 0)
	return m, nil
}

func (l *mdDiffLayer) render(m Model, below string) string {
	w, h := m.overlayDims()
	body := max(h-2, 1)
	rows := l.display(m, w)
	l.offset = max(min(l.offset, len(rows)-body), 0)
	mode := "two columns (old │ new)"
	if l.single {
		mode = "one column"
	}
	colW, _ := l.geometry(m, w)
	head := fmt.Sprintf("rendered diff [PROTOTYPE]: %s  ·  %s  ·  column %d of %d  ·  %d changes", l.title, mode, colW, w, l.nChanges)
	out := make([]string, 0, h)
	out = append(out, padRight(truncate(head, w), w))
	for i := 0; i < body; i++ {
		if j := l.offset + i; j < len(rows) {
			out = append(out, rows[j])
		} else {
			out = append(out, strings.Repeat(" ", w))
		}
	}
	hint := "[tab] two columns ↔ one column  [m] marks in two columns  [f] changed rows only  [↑↓ pgup pgdn home end] scroll  [esc] back to the diff"
	out = append(out, st().diffFold.Render(padRight(truncate(hint, w), w)))
	return strings.Join(out, "\n")
}

// softBreaks turns every line break inside a text into a space: the parser
// reads a newline as a break (right for a forge comment), a FILE's paragraph
// is re-flowed. SPIKE: a real hard break (two trailing spaces) is lost too.
func softBreaks(doc markdown.Doc) markdown.Doc {
	var inl func(in []markdown.Inline)
	inl = func(in []markdown.Inline) {
		for i := range in {
			if in[i].Kind == markdown.InBreak {
				in[i] = markdown.Inline{Kind: markdown.InText, Text: " "}
			}
			inl(in[i].In)
		}
	}
	var blocks func(bs []markdown.Block)
	blocks = func(bs []markdown.Block) {
		for i := range bs {
			inl(bs[i].Inline)
			blocks(bs[i].Blocks)
			for j := range bs[i].Items {
				blocks(bs[i].Items[j].Blocks)
			}
		}
	}
	blocks(doc.Blocks)
	return doc
}
