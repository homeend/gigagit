// Package mddiff compares two versions of a markdown file by what they
// RENDER, for a frontend that lets its own renderer wrap the text (gg web).
//
// Each version is parsed (internal/markdown, file mode) and flattened into
// UNITS — the leaves a reader sees one under another: a paragraph, a heading,
// one line of a fenced block, one table row, a rule. A unit carries the
// containers it sat in (its Lead: quote bars, list markers), so it can be
// painted on its own, in a row beside the unit it is aligned with. The two
// unit lists are aligned with the line aligner over what each unit shows —
// its text and how every rune of it is drawn — so a re-wrapped paragraph or a
// different bullet character is no change, and bold turned plain is one.
//
// The TUI compares rows laid out at its column width (internal/tui/md_diff.go)
// instead: a terminal wraps the text itself. Pure; a DAG leaf over markdown
// and textdiff.
package mddiff

import (
	"strconv"
	"strings"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/textdiff"
)

// Unit kinds.
const (
	UnitPara    = "p"
	UnitHeading = "h"
	UnitCode    = "code" // one line of a fenced block
	// UnitDiagram is a whole drawn diagram (a code block internal/diagram
	// turned into its drawing): one unit, compared whole — text-art is never
	// compared line by line.
	UnitDiagram = "diagram"
	UnitRow     = "row" // one table row
	UnitRule    = "hr"
)

// Lead kinds: the containers a unit sat in, outermost first.
const (
	LeadQuote = "q"
	LeadItem  = "li"
)

// InMark is the inline node Compare wraps a changed stretch of text in; its
// children are the marked nodes. Only this package produces it.
const InMark = "mark"

// Where a code line or a table row sits in its block, so separately painted
// units can still be drawn as one box.
const (
	PosOnly  = "only"
	PosFirst = "first"
	PosMid   = "mid"
	PosLast  = "last"
)

// Lead is one container around a unit. An item's Mark ("•", "3.", "☐", "☑")
// is set on the item's first unit only; its later units keep the indent.
type Lead struct {
	Kind string `json:"k"`
	Mark string `json:"m,omitempty"`
}

// Unit is one rendered leaf.
type Unit struct {
	Kind   string              `json:"k"`
	Level  int                 `json:"level,omitempty"` // h: 1–6
	Lead   []Lead              `json:"lead,omitempty"`
	Inline []markdown.Inline   `json:"in,omitempty"`    // p, h
	Code   *markdown.CodeLine  `json:"line,omitempty"`  // code
	Lang   string              `json:"lang,omitempty"`  // code
	Cells  [][]markdown.Inline `json:"cells,omitempty"` // row
	Head   bool                `json:"head,omitempty"`  // row: the header row
	Align  []string            `json:"align,omitempty"` // row
	Pos    string              `json:"pos,omitempty"`   // code, row
	Art    []string            `json:"art,omitempty"`   // diagram: its rows as text
	SVG    string              `json:"svg,omitempty"`   // diagram: its picture, when the tool made one
	// Line / End are the unit's source lines in its version's text, 1-based
	// and inclusive; 0 when it has none (an empty list item).
	Line int `json:"l,omitempty"`
	End  int `json:"e,omitempty"`
	// Col is the byte column the unit starts at on Line, when the line alone
	// does not name its place (markdown.Block.Col: a minified HTML page).
	Col int `json:"c,omitempty"`
	// Marks are the changed rune ranges of a code line's text. A paragraph's,
	// heading's or cell's changed text is wrapped in InMark nodes instead.
	Marks []Span `json:"marks,omitempty"`
}

// Span is a half-open rune range.
type Span struct {
	Start int `json:"s"`
	End   int `json:"e"`
}

// Row kinds on the wire.
const (
	RowSame   = "same"
	RowChange = "change"
	RowDel    = "del"
	RowAdd    = "add"
)

// Row aligns one old unit with one new one. A / B are 1-based unit numbers,
// 0 for a gap.
type Row struct {
	Kind string `json:"k"`
	A    int    `json:"a,omitempty"`
	B    int    `json:"b,omitempty"`
}

// Result is a whole comparison. Changes holds the index of the first row of
// each run of changed rows.
type Result struct {
	Old       []Unit `json:"old"`
	New       []Unit `json:"new"`
	Rows      []Row  `json:"rows"`
	Changes   []int  `json:"changes"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Texts is the two whole texts of a file diff's rows, line N of each being
// source line N of its side.
func Texts(rows []textdiff.Row) (old, new string) {
	var o, n []string
	for _, r := range rows {
		if r.LeftNo > 0 {
			o = append(o, r.Left)
		}
		if r.RightNo > 0 {
			n = append(n, r.Right)
		}
	}
	return Join(o), Join(n)
}

// Join is a text of the given lines, line N staying source line N: a line's
// own \r goes, and a bare \r or \n inside a line becomes a space — the parser
// would read it as a line end and shift every later line number.
func Join(lines []string) string {
	inner := strings.NewReplacer("\r", " ", "\n", " ")
	clean := make([]string, len(lines))
	for i, l := range lines {
		clean[i] = inner.Replace(strings.TrimSuffix(l, "\r"))
	}
	return strings.Join(clean, "\n")
}

// Fits reports whether both texts are within the parser's bound; past it the
// parser degrades to plain paragraphs, which is not a rendering to compare.
func Fits(old, new string) bool {
	return len(old) <= markdown.MaxInput && len(new) <= markdown.MaxInput
}

// Compare is CompareAs for a markdown file.
func Compare(old, new string) Result { return CompareAs(Markdown, old, new) }

// CompareAs renders and aligns the two texts of a file of kind k. A blank
// text has no units.
func CompareAs(k Kind, old, new string) Result { return CompareWith(k, old, new, Options{}) }

// Options change what a comparison is made of. Doc, when set, is handed each
// parsed text before it is flattened (0 the old one, 1 the new) and returns
// the doc to show — how a caller puts drawn diagrams in (internal/diagram);
// this package draws nothing itself.
type Options struct {
	Doc func(side int, doc markdown.Doc) markdown.Doc
}

// CompareWith is CompareAs with options.
func CompareWith(k Kind, old, new string, o Options) Result {
	a, b := unitsOf(k, old, 0, o), unitsOf(k, new, 1, o)
	res := Result{Old: a, New: b, Rows: []Row{}, Changes: []int{}}
	if len(a) == 0 && len(b) == 0 {
		return res
	}
	var st styler
	sa, sb := st.views(a), st.views(b)
	cmp := textdiff.Compare(keys(a, sa), keys(b, sb), textdiff.Options{})
	res.Truncated = cmp.Truncated
	changed := false
	for _, r := range cmp.Rows {
		l, rt := r.LeftNo, r.RightNo
		if l > len(a) {
			l = 0
		}
		if rt > len(b) {
			rt = 0
		}
		row := Row{A: l, B: rt}
		switch {
		case l == 0 && rt == 0:
			continue
		case l == 0:
			row.Kind = RowAdd
		case rt == 0:
			row.Kind = RowDel
		case r.Kind == textdiff.Same && drawnSame(a[l-1], b[rt-1], sa[l-1], sb[rt-1]):
			row.Kind = RowSame
		default:
			row.Kind = RowChange
		}
		if row.Kind == RowSame {
			changed = false
		} else if !changed {
			changed = true
			res.Changes = append(res.Changes, len(res.Rows))
		}
		res.Rows = append(res.Rows, row)
	}
	mark(res, sa, sb)
	return res
}

// Units is UnitsOf for a markdown file.
func Units(text string) []Unit { return UnitsOf(Markdown, text) }

// UnitsOf parses one text as a file of kind k and flattens it.
func UnitsOf(k Kind, text string) []Unit { return unitsOf(k, text, 0, Options{}) }

func unitsOf(k Kind, text string, side int, o Options) []Unit {
	if strings.TrimSpace(text) == "" {
		return []Unit{}
	}
	doc := Parse(k, text)
	if o.Doc != nil {
		doc = o.Doc(side, doc)
	}
	f := flattener{out: []Unit{}}
	f.blocks(doc.Blocks)
	return f.out
}

type flattener struct {
	lead []Lead
	out  []Unit
}

func (f *flattener) emit(u Unit) {
	if len(f.lead) > 0 {
		u.Lead = append([]Lead(nil), f.lead...)
		for i := range f.lead { // a marker is drawn once, on the item's first unit
			f.lead[i].Mark = ""
		}
	}
	f.out = append(f.out, u)
}

func (f *flattener) blocks(blocks []markdown.Block) {
	for _, b := range blocks {
		switch b.Kind {
		case markdown.KindHeading:
			f.emit(Unit{Kind: UnitHeading, Level: b.Level, Inline: b.Inline, Line: b.Line, End: b.End, Col: b.Col})
		case markdown.KindQuote:
			f.lead = append(f.lead, Lead{Kind: LeadQuote})
			if len(b.Blocks) == 0 {
				f.emit(Unit{Kind: UnitPara})
			}
			f.blocks(b.Blocks)
			f.lead = f.lead[:len(f.lead)-1]
		case markdown.KindList:
			for i, it := range b.Items {
				m := "•"
				if b.Ordered {
					m = strconv.Itoa(b.Start+i) + "."
				}
				switch it.Task {
				case markdown.TaskOpen:
					m = "☐"
				case markdown.TaskDone:
					m = "☑"
				}
				f.lead = append(f.lead, Lead{Kind: LeadItem, Mark: m})
				if len(it.Blocks) == 0 {
					f.emit(Unit{Kind: UnitPara})
				}
				f.blocks(it.Blocks)
				f.lead = f.lead[:len(f.lead)-1]
			}
		case markdown.KindCode:
			if b.Diagram != "" { // a drawing: one unit, the fence's lines
				art := make([]string, len(b.Lines))
				for i, l := range b.Lines {
					art[i] = l.Text
				}
				f.emit(Unit{Kind: UnitDiagram, Lang: b.Diagram, Art: art, SVG: b.SVG, Line: b.Line, End: b.End})
				continue
			}
			lines := b.Lines
			if len(lines) == 0 {
				lines = []markdown.CodeLine{{}}
			}
			for i := range lines {
				sp := markdown.LineSpan{Line: within(b, b.Line+1+i), End: within(b, b.Line+1+i)}
				if len(b.RowLines) == len(lines) { // a source that names each line (HTML)
					sp = b.RowLines[i]
				}
				f.emit(Unit{Kind: UnitCode, Lang: b.Lang, Code: &lines[i], Pos: posOf(i, len(lines)), Line: sp.Line, End: sp.End, Col: sp.Col})
			}
		case markdown.KindTable:
			named := len(b.RowLines) == len(b.Rows)+1 // a source that names each row (HTML)
			head := 1
			if named && len(b.Head) == 0 { // an HTML table need not have a header row
				head = 0
			}
			n := head + len(b.Rows)
			if head == 1 {
				sp := markdown.LineSpan{Line: b.Line, End: b.Line}
				if named {
					sp = b.RowLines[0]
				}
				f.emit(Unit{Kind: UnitRow, Head: true, Cells: cellsOf(b.Head), Align: b.Align, Pos: posOf(0, n), Line: sp.Line, End: sp.End, Col: sp.Col})
			}
			for i, r := range b.Rows { // markdown: the delimiter row sits between the header and the first row
				sp := markdown.LineSpan{Line: within(b, b.Line+2+i), End: within(b, b.Line+2+i)}
				if named {
					sp = b.RowLines[i+1]
				}
				f.emit(Unit{Kind: UnitRow, Cells: cellsOf(r), Align: b.Align, Pos: posOf(i+head, n), Line: sp.Line, End: sp.End, Col: sp.Col})
			}
		case markdown.KindRule:
			f.emit(Unit{Kind: UnitRule, Line: b.Line, End: b.End, Col: b.Col})
		default:
			f.emit(Unit{Kind: UnitPara, Inline: b.Inline, Line: b.Line, End: b.End, Col: b.Col})
		}
	}
}

// cellsOf never hands out a nil row: a row of no cells is still a row.
func cellsOf(cells [][]markdown.Inline) [][]markdown.Inline {
	if cells == nil {
		return [][]markdown.Inline{}
	}
	return cells
}

// within keeps a computed line inside its block (an unclosed fence, a table
// cut short); 0 when the block carries no lines at all.
func within(b markdown.Block, line int) int {
	if b.Line == 0 {
		return 0
	}
	return min(max(line, b.Line), max(b.End, b.Line))
}

func posOf(i, n int) string {
	switch {
	case n <= 1:
		return PosOnly
	case i == 0:
		return PosFirst
	case i == n-1:
		return PosLast
	}
	return PosMid
}
