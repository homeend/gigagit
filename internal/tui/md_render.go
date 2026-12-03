package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/syntax"
)

// Markdown in the TUI: forge text (a pull request's description, comments and
// review threads) arrives parsed (internal/markdown) and is laid out here as
// rows of text plus a per-rune class mask.
//
// The mask is the EXISTING syntax-class channel (contentLine.cls → winRow.cls →
// styledRuns → styles.syntaxStyle), extended with the TUI-local pseudo-classes
// below for inline styles. So a markdown row wraps, scrolls, takes search
// emphasis and obeys the reverse-video rule exactly like a coloured code line,
// with no mask plumbing of its own. A fenced block's token runs keep their
// real syntax classes.
//
// Inline styles are terminal ATTRIBUTES over the host's base style, so they
// read in every theme — the Terminal one included; only code borrows a colour,
// from the syntax palette. Every rune of forge text passes sanitizeLine before
// its mask is built: len(cls) == len([]rune(text)) always, and no escape
// sequence can reach the terminal.
const (
	mdStrong syntax.Class = 100 + iota
	mdEm
	mdStrongEm
	mdDel
	mdCode
	mdLink
	mdDim // a link's " (url)" tail, a suggestion's caption, table and thematic rules
	mdRef // @mention, #123
	mdHeading
	mdQuote
	mdAnchor     // an overview's anchor (overview.go)
	mdAnchorSel  // the selected anchor
	mdAnchorGone // an anchor whose file or note is gone
	mdAnchorHere // the anchor whose band a split's right-hand cursor is in
	mdClassEnd
)

// mdAnchorID0 is the first of the TEMPORARY per-anchor classes: while an
// overview is laid out, anchor k's runes wear mdAnchorID0+k so its spans can
// be read off the rows after wrapping (overviewLines), and are then rewritten
// to mdAnchor. They never reach a style. The class mask is a uint8, which is
// what caps an overview at agentdocs.MaxAnchors (150+100 < 256).
const mdAnchorID0 syntax.Class = 150

// mdStyle is base with one markdown pseudo-class applied.
func (s *styles) mdStyle(base lipgloss.Style, c syntax.Class) lipgloss.Style {
	switch c {
	case mdStrong, mdRef:
		return base.Bold(true)
	case mdEm:
		return base.Italic(true)
	case mdStrongEm:
		return base.Bold(true).Italic(true)
	case mdDel:
		return base.Strikethrough(true)
	case mdCode:
		if col := s.syntaxColor(syntax.String); col != "" {
			return base.Foreground(lipgloss.Color(col))
		}
		return base.Bold(true)
	case mdLink:
		return base.Underline(true)
	case mdDim, mdQuote:
		return base.Faint(true)
	case mdHeading:
		return base.Bold(true).Underline(true)
	case mdAnchor:
		return base.Underline(true)
	case mdAnchorSel:
		return base.Reverse(true).Bold(true)
	case mdAnchorGone:
		return base.Faint(true).Strikethrough(true)
	case mdAnchorHere: // the band colour the cursor sits in on the right
		return st().anchorBand.Inherit(base).Underline(true).Bold(true)
	}
	return base
}

// mdRow is one laid-out line: len(cls) == len([]rune(text)).
type mdRow struct {
	text string
	cls  []syntax.Class
	// pre marks a PREFORMATTED row — a code line, a table row: a host that
	// wraps at draw time must cut it instead (contentLine.noWrap).
	pre bool
	// cont marks a wrap CONTINUATION of the row before it (mdWrap broke a
	// paragraph at width): a copy that spans the break joins the two with
	// one space (charsel.go), never a newline — or with nothing when hard:
	// the break split a word wider than the line (a URL, CJK prose).
	cont bool
	hard bool
	// lead is how many leading runes are LAYOUT (a list item's hang indent, a
	// nested prefix on a continuation row — mdPrefix): a copy strips them.
	lead int
	// src / srcEnd are the SOURCE lines the row was laid out from (1-based,
	// inclusive; 0: none — a separator row, or a text parsed without
	// markdown.Options.Lines): one line for a code line and a table row, the
	// whole block's range for prose, whose lines the inline pass joined.
	src, srcEnd int
	// col is the byte column the row's block starts at on line src, when the
	// line alone does not name its place (markdown.Block.Col: a minified
	// HTML page is one line); 0 otherwise.
	col int
	// art names the DRAWING a row belongs to (a diagram block's row,
	// md_diff_diagrams.go mdArtID): such rows are compared whole, never
	// word by word.
	art string
	// cut: the row was wider than its room and lost its end (mdClip).
	cut bool
	// lvl is a heading row's level (1–6), 0 on every other row. The rows of
	// every level are drawn alike, so the rendered diff — which must still
	// tell a level from another — compares it (mdRowsText) and, where the
	// level is ALL that changed, names it in tag: a note the diff draws after
	// the row, never part of its text (md_diff.go mdLevelTags).
	lvl int
	tag string
}

// mdRun is a stretch of runes of one class, the unit inline layout works in.
type mdRun struct {
	r   []rune
	cls syntax.Class
}

const mdRuleWidth = 20 // a thematic break when nothing bounds it

// mdRows lays a parsed text out. width > 0 word-wraps prose to it (code and
// tables are clipped, never reflowed); width <= 0 emits one row per logical
// line and leaves wrapping to the host (renderWindow's modeWrap, which hangs a
// continuation under its row's text).
func mdRows(doc markdown.Doc, width int) []mdRow {
	rows := mdBlocks(doc.Blocks, width, false)
	for i := range rows { // code and table rows, and a prefix on a degenerate width: never past the bound
		rows[i] = mdClip(rows[i], width)
	}
	return rows
}

// mdRowsWide is mdRows that leaves preformatted rows (code, tables) whole:
// the host decides how a row past width shows (an overview follows its
// view — cut, wrapped or scrolled).
func mdRowsWide(doc markdown.Doc, width int) []mdRow {
	rows := mdBlocks(doc.Blocks, width, false)
	for i := range rows {
		if !rows[i].pre {
			rows[i] = mdClip(rows[i], width)
		}
	}
	return rows
}

// mdInlineRows lays one inline run out behind a plain lead ("↳ carol: ").
func mdInlineRows(in []markdown.Inline, width int, lead string) []mdRow {
	runs := append([]mdRun{{r: []rune(sanitizeLine(lead)), cls: syntax.Plain}}, mdInlineRuns(in, syntax.Plain)...)
	return mdWrapLines(runs, width)
}

// mdBlocks lays a block list out; tight suppresses the blank row between
// blocks (the inside of a list item).
func mdBlocks(blocks []markdown.Block, width int, tight bool) []mdRow {
	var out []mdRow
	for i, b := range blocks {
		if i > 0 && !tight {
			out = append(out, mdRow{})
		}
		out = append(out, mdBlock(b, width)...)
	}
	return out
}

// mdBlock lays one block out and names its rows' source lines.
func mdBlock(b markdown.Block, width int) []mdRow {
	rows := mdBlockRows(b, width)
	if b.Kind == markdown.KindHeading {
		for i := range rows {
			rows[i].lvl = b.Level
		}
	}
	if b.Line <= 0 {
		return rows
	}
	line := func(i, no int) {
		no = min(no, b.End)
		rows[i].src, rows[i].srcEnd = no, no
	}
	switch b.Kind {
	case markdown.KindList, markdown.KindQuote: // their children named them
	case markdown.KindCode: // the fence line, then one row per line
		for i := range rows {
			k := i - (len(rows) - len(b.Lines)) // past a suggestion's caption
			switch {
			case k < 0:
			case len(b.RowLines) == len(b.Lines): // a source that names each line (HTML)
				rows[i].src, rows[i].srcEnd, rows[i].col = b.RowLines[k].Line, b.RowLines[k].End, b.RowLines[k].Col
			default:
				line(i, b.Line+1+k)
			}
		}
	case markdown.KindTable: // the head, the delimiter row, the body
		if len(b.RowLines) == len(b.Rows)+1 { // a source that names each row (HTML)
			k := 1 // the row of b.RowLines the next body row is
			for i := range rows {
				switch {
				case len(b.Head) > 0 && i < 2: // the head and the rule under it
					rows[i].src, rows[i].srcEnd, rows[i].col = b.RowLines[0].Line, b.RowLines[0].End, b.RowLines[0].Col
				case k < len(b.RowLines):
					rows[i].src, rows[i].srcEnd, rows[i].col = b.RowLines[k].Line, b.RowLines[k].End, b.RowLines[k].Col
					k++
				}
			}
			break
		}
		for i := range rows {
			line(i, b.Line+i)
		}
	default:
		for i := range rows {
			rows[i].src, rows[i].srcEnd, rows[i].col = b.Line, b.End, b.Col
		}
	}
	return rows
}

func mdBlockRows(b markdown.Block, width int) []mdRow {
	switch b.Kind {
	case markdown.KindHeading:
		return mdWrapLines(mdInlineRuns(b.Inline, mdHeading), width)
	case markdown.KindList:
		return mdList(b, width)
	case markdown.KindQuote:
		inner := mdBlocks(b.Blocks, mdInnerWidth(width, 2), false)
		for i := range inner {
			for j, c := range inner[i].cls {
				if c == syntax.Plain {
					inner[i].cls[j] = mdQuote
				}
			}
		}
		return mdPrefix(inner, "│ ", "│ ", mdQuote)
	case markdown.KindCode:
		return mdCodeBlock(b)
	case markdown.KindTable:
		return mdTable(b)
	case markdown.KindRule:
		n := mdRuleWidth
		if width > 0 {
			n = min(width, 40)
		}
		return []mdRow{mdPlainRow(strings.Repeat("─", n), mdDim)}
	default: // a paragraph, and any kind a newer parser might add
		return mdWrapLines(mdInlineRuns(b.Inline, syntax.Plain), width)
	}
}

// mdInnerWidth is the width left inside a prefix of n columns; an unbounded
// width stays unbounded, and a bounded one never drops below 1.
func mdInnerWidth(width, n int) int {
	if width <= 0 {
		return width
	}
	return max(width-n, 1)
}

func mdPlainRow(text string, c syntax.Class) mdRow {
	text = sanitizeLine(text)
	cls := make([]syntax.Class, len([]rune(text)))
	for i := range cls {
		cls[i] = c
	}
	return mdRow{text: text, cls: cls}
}

// mdPrefix puts first before rows[0] and rest before every other row.
func mdPrefix(rows []mdRow, first, rest string, c syntax.Class) []mdRow {
	for i := range rows {
		p := rest
		if i == 0 {
			p = first
		}
		lead := mdPlainRow(p, c)
		extra := 0
		if i > 0 { // a continuation's prefix is layout; the first row's marker is text
			extra = len([]rune(lead.text))
		}
		// every other field is the row's own (its lines, its drawing's name)
		rows[i].text, rows[i].cls, rows[i].lead = lead.text+rows[i].text, append(lead.cls, rows[i].cls...), rows[i].lead+extra
	}
	return rows
}

func mdList(b markdown.Block, width int) []mdRow {
	var out []mdRow
	for i, it := range b.Items {
		marker := "• "
		switch {
		case it.Task == markdown.TaskDone:
			marker = "☑ "
		case it.Task == markdown.TaskOpen:
			marker = "☐ "
		case b.Ordered:
			marker = strconv.Itoa(b.Start+i) + ". "
		}
		mw := lipgloss.Width(marker)
		rows := mdBlocks(it.Blocks, mdInnerWidth(width, mw), true)
		if len(rows) == 0 {
			rows = []mdRow{{}}
		}
		out = append(out, mdPrefix(rows, marker, strings.Repeat(" ", mw), syntax.Plain)...)
	}
	return out
}

// mdCodeBlock: a caption for a suggestion, then each line indented two
// columns with its token runs. Never wrapped: preformatted (mdRows clips).
func mdCodeBlock(b markdown.Block) []mdRow {
	var out []mdRow
	if strings.EqualFold(b.Lang, markdown.LangSuggestion) {
		out = append(out, mdPlainRow(i18n.T("suggestion"), mdDim))
	}
	art := ""
	if b.Diagram != "" {
		art = mdArtID(b)
	}
	for _, l := range b.Lines {
		disp, at := mdSanitizeMapped(l.Text)
		cls := make([]syntax.Class, len(disp))
		src := len(at) - 1 // source rune count
		for _, tk := range l.Toks {
			if tk.Start < 0 || tk.End > src || tk.Start >= tk.End {
				continue
			}
			c := mdTokClass(tk.Class)
			for k := at[tk.Start]; k < at[tk.End]; k++ {
				cls[k] = c
			}
		}
		out = append(out, mdRow{text: "  " + string(disp), cls: append([]syntax.Class{syntax.Plain, syntax.Plain}, cls...), pre: true, art: art})
	}
	return out
}

// mdSanitizeMapped is sanitizeLine that also reports where each SOURCE rune
// landed: at[i] is the display index of source rune i, at[len] the end. A tab
// widens, so the parser's rune offsets have to be carried across.
func mdSanitizeMapped(s string) ([]rune, []int) {
	src := []rune(strings.TrimSuffix(s, "\r"))
	at := make([]int, 0, len(src)+1)
	var out []rune
	for _, r := range src {
		at = append(at, len(out))
		switch {
		case r == '\t':
			for n := 4 - len(out)%4; n > 0; n-- {
				out = append(out, ' ')
			}
		case r < 0x20 || r == 0x7f:
			out = append(out, '·')
		default:
			out = append(out, r)
		}
	}
	return out, append(at, len(out))
}

var mdTokClasses = func() map[string]syntax.Class {
	m := map[string]syntax.Class{}
	for c := syntax.Plain; c <= syntax.Attr; c++ {
		if n := c.String(); n != "" {
			m[n] = c
		}
	}
	return m
}()

func mdTokClass(name string) syntax.Class { return mdTokClasses[name] }

// mdClip cuts a row to width display columns (width <= 0: untouched).
func mdClip(row mdRow, width int) mdRow {
	if width <= 0 || lipgloss.Width(row.text) <= width {
		return row
	}
	r := []rune(row.text)
	w, n := 0, 0
	for n < len(r) {
		cw := lipgloss.Width(string(r[n]))
		if w+cw > width {
			break
		}
		w += cw
		n++
	}
	return mdRow{text: string(r[:n]), cls: row.cls[:n], pre: row.pre, src: row.src, srcEnd: row.srcEnd, col: row.col, art: row.art, cut: true, lvl: row.lvl}
}

// mdTable lays a table out in aligned columns sized to their widest cell.
func mdTable(b markdown.Block) []mdRow {
	cols, head := len(b.Head), len(b.Head) > 0
	if !head { // an HTML table need not have a header row (markdown's always has)
		for _, r := range b.Rows {
			cols = max(cols, len(r))
		}
	}
	if cols == 0 {
		return nil
	}
	cell := func(in []markdown.Inline, base syntax.Class) mdRow {
		var row mdRow
		for _, run := range mdInlineRuns(in, base) {
			for _, r := range run.r {
				if r == '\n' {
					r = ' '
				}
				row.text += string(r)
				row.cls = append(row.cls, run.cls)
			}
		}
		return row
	}
	var grid [][]mdRow
	if head {
		grid = append(grid, make([]mdRow, cols))
		for c := range b.Head {
			grid[0][c] = cell(b.Head[c], mdStrong)
		}
	}
	for _, r := range b.Rows {
		line := make([]mdRow, cols)
		for c := 0; c < cols && c < len(r); c++ {
			line[c] = cell(r[c], syntax.Plain)
		}
		grid = append(grid, line)
	}
	widths := make([]int, cols)
	for _, line := range grid {
		for c, x := range line {
			widths[c] = max(widths[c], lipgloss.Width(x.text))
		}
	}
	pad := func(x mdRow, c int) mdRow {
		gap := widths[c] - lipgloss.Width(x.text)
		left := 0
		if c < len(b.Align) {
			switch b.Align[c] {
			case "right":
				left = gap
			case "center":
				left = gap / 2
			}
		}
		l, r := mdPlainRow(strings.Repeat(" ", left), syntax.Plain), mdPlainRow(strings.Repeat(" ", gap-left), syntax.Plain)
		return mdRow{text: l.text + x.text + r.text, cls: append(append(l.cls, x.cls...), r.cls...)}
	}
	join := func(parts []mdRow, sep string) mdRow {
		var row mdRow
		for i, p := range parts {
			if i > 0 {
				s := mdPlainRow(sep, mdDim)
				row.text += s.text
				row.cls = append(row.cls, s.cls...)
			}
			row.text += p.text
			row.cls = append(row.cls, p.cls...)
		}
		return row
	}
	var out []mdRow
	for i, line := range grid {
		parts := make([]mdRow, cols)
		for c := range line {
			parts[c] = pad(line[c], c)
		}
		line := join(parts, " │ ")
		line.pre = true
		out = append(out, line)
		if i == 0 && head {
			rules := make([]mdRow, cols)
			for c := range rules {
				rules[c] = mdPlainRow(strings.Repeat("─", widths[c]), mdDim)
			}
			rule := join(rules, "─┼─")
			rule.pre = true
			out = append(out, rule)
		}
	}
	return out
}

// ---- inline ----------------------------------------------------------------

// mdInlineRuns flattens an inline tree to runs. base is the class plain text
// wears here (mdHeading inside a heading); a hard break is a "\n" run.
func mdInlineRuns(in []markdown.Inline, base syntax.Class) []mdRun {
	var out []mdRun
	text := func(s string, c syntax.Class) {
		if r := []rune(sanitizeLine(s)); len(r) > 0 {
			out = append(out, mdRun{r: r, cls: c})
		}
	}
	for _, n := range in {
		switch n.Kind {
		case markdown.InText:
			text(n.Text, base)
		case markdown.InBreak:
			out = append(out, mdRun{r: []rune{'\n'}, cls: base})
		case markdown.InCode:
			text(n.Text, mdCode)
		case markdown.InRef:
			text(n.Text, mdRef)
		case markdown.InStrong:
			out = append(out, mdInlineRuns(n.In, mdMix(base, mdStrong))...)
		case markdown.InEm:
			out = append(out, mdInlineRuns(n.In, mdMix(base, mdEm))...)
		case markdown.InDel:
			out = append(out, mdInlineRuns(n.In, mdDel)...)
		case markdown.InLink:
			label := mdFlat(n.In)
			out = append(out, mdInlineRuns(n.In, mdLink)...)
			if label != n.URL && n.URL != "" { // an HTML file's local link has no destination to show
				text(" ("+n.URL+")", mdDim)
			}
		case markdown.InAnchor:
			// An overview's anchor, numbered in Text by overviewLines: the label
			// is flattened so an emphasis inside it cannot overwrite the id.
			c := mdLink
			if k, err := strconv.Atoi(n.Text); err == nil && k >= 0 && k < agentdocs.MaxAnchors {
				c = mdAnchorID0 + syntax.Class(k)
			}
			text(mdFlat(n.In), c)
		case markdown.InImage:
			label := i18n.T("[image]")
			if n.Text != "" {
				label = i18n.T("[image: %s]", n.Text)
			}
			text(label, mdLink)
			if n.URL != "" {
				text(" ("+n.URL+")", mdDim)
			}
		default:
			text(n.Text, base)
			out = append(out, mdInlineRuns(n.In, base)...)
		}
	}
	return out
}

// mdMix nests emphasis: strong inside em (or the reverse) is both.
func mdMix(outer, inner syntax.Class) syntax.Class {
	if (outer == mdStrong && inner == mdEm) || (outer == mdEm && inner == mdStrong) || outer == mdStrongEm {
		return mdStrongEm
	}
	return inner
}

func mdFlat(in []markdown.Inline) string {
	var sb strings.Builder
	for _, n := range in {
		if n.Kind == markdown.InBreak { // a label over a line break reads as two words
			sb.WriteByte(' ')
			continue
		}
		sb.WriteString(n.Text)
		sb.WriteString(mdFlat(n.In))
	}
	return sb.String()
}

// mdWrapLines splits runs at their hard breaks and word-wraps each line.
func mdWrapLines(runs []mdRun, width int) []mdRow {
	var out []mdRow
	var text []rune
	var cls []syntax.Class
	flush := func() {
		out = append(out, mdWrap(text, cls, width)...)
		text, cls = nil, nil
	}
	for _, run := range runs {
		for _, r := range run.r {
			if r == '\n' {
				flush()
				continue
			}
			text = append(text, r)
			cls = append(cls, run.cls)
		}
	}
	flush()
	return out
}

// mdWrap word-wraps one line to width display columns, carrying the mask. A
// word wider than the width is hard-split; the spaces a break falls on are
// dropped. width <= 0: the line as it is. An empty line is one empty row.
func mdWrap(text []rune, cls []syntax.Class, width int) []mdRow {
	if width <= 0 || lipgloss.Width(string(text)) <= width {
		return []mdRow{{text: string(text), cls: cls}}
	}
	var out []mdRow
	hardNext := false // the next row follows a break with no space at it
	emit := func(a, b int) {
		for b > a && text[b-1] == ' ' {
			b--
		}
		out = append(out, mdRow{text: string(text[a:b]), cls: cls[a:b:b], hard: hardNext})
		hardNext = false
	}
	start, w, lastSpace := 0, 0, -1
	for i := 0; i < len(text); i++ {
		cw := lipgloss.Width(string(text[i]))
		if w+cw > width && i > start {
			if text[i] == ' ' {
				emit(start, i)
				for i < len(text) && text[i] == ' ' {
					i++
				}
				start = i
			} else if lastSpace > start {
				emit(start, lastSpace)
				start = lastSpace + 1
			} else {
				emit(start, i) // a word wider than the line: split it
				start = i
				hardNext = true
			}
			w, lastSpace = 0, -1
			for k := start; k < i && k < len(text); k++ {
				w += lipgloss.Width(string(text[k]))
			}
			if i >= len(text) {
				break
			}
			cw = lipgloss.Width(string(text[i]))
		}
		if text[i] == ' ' {
			lastSpace = i
		}
		w += cw
	}
	if start < len(text) {
		emit(start, len(text))
	}
	for i := 1; i < len(out); i++ {
		out[i].cont = true
	}
	return out
}
