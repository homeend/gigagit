package mddiff

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/textdiff"
)

// text is what a unit shows, marked text in [brackets].
func text(u Unit) string { return shownText(u, true) }

// shownText is the unit's text, rune by rune as the wire would carry it.
func shownText(u Unit, brackets bool) string {
	var b strings.Builder
	open := func(c byte) {
		if brackets {
			b.WriteByte(c)
		}
	}
	var walk func(in []markdown.Inline)
	walk = func(in []markdown.Inline) {
		for _, n := range in {
			if n.Kind == InMark {
				open('[')
				walk(n.In)
				open(']')
				continue
			}
			t, kids := leafText(n)
			b.WriteString(string([]rune(t)))
			if kids {
				walk(n.In)
			}
		}
	}
	switch u.Kind {
	case UnitCode:
		rs := []rune(u.Code.Text)
		for k, r := range rs {
			for _, m := range u.Marks {
				if m.Start == k {
					open('[')
				}
			}
			b.WriteRune(r)
			for _, m := range u.Marks {
				if m.End == k+1 {
					open(']')
				}
			}
		}
	case UnitRow:
		for c, cell := range u.Cells {
			if c > 0 {
				b.WriteByte('|')
			}
			walk(cell)
		}
	default:
		walk(u.Inline)
	}
	return b.String()
}

// hasMarks reports whether any of the unit's text is marked as changed.
func hasMarks(u Unit) bool {
	var in func([]markdown.Inline) bool
	in = func(ns []markdown.Inline) bool {
		for _, n := range ns {
			if n.Kind == InMark || in(n.In) {
				return true
			}
		}
		return false
	}
	for _, c := range u.Cells {
		if in(c) {
			return true
		}
	}
	return len(u.Marks) > 0 || in(u.Inline)
}

func leads(u Unit) string {
	var b strings.Builder
	for _, l := range u.Lead {
		b.WriteString(l.Kind + "(" + l.Mark + ")")
	}
	return b.String()
}

func kinds(rows []Row) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteByte(r.Kind[0])
	}
	return b.String()
}

func TestUnitsFlattenWithTheirContainers(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"# Title",      // 1
		"",             // 2
		"one",          // 3
		"two",          // 4
		"",             // 5
		"- a",          // 6
		"  - [x] deep", // 7
		"",             // 8
		"  more",       // 9
		"3. third",     // 10
		"",             // 11
		"> quoted",     // 12
		"> - in quote", // 13
		"",             // 14
		"```go",        // 15
		"x := 1",       // 16
		"y := 2",       // 17
		"```",          // 18
		"",             // 19
		"| h | i |",    // 20
		"|---|:-:|",    // 21
		"| 1 | 2 |",    // 22
		"",             // 23
		"---",          // 24
	}, "\n")
	type want struct {
		kind, lead, text, pos string
		line, end             int
	}
	wants := []want{
		{UnitHeading, "", "Title", "", 1, 1},
		{UnitPara, "", "one two", "", 3, 4},
		{UnitPara, "li(•)", "a", "", 6, 6},
		{UnitPara, "li()li(☑)", "deep", "", 7, 7},
		{UnitPara, "li()", "more", "", 9, 9},
		{UnitPara, "li(3.)", "third", "", 10, 10},
		{UnitPara, "q()", "quoted", "", 12, 12},
		{UnitPara, "q()li(•)", "in quote", "", 13, 13},
		{UnitCode, "", "x := 1", PosFirst, 16, 16},
		{UnitCode, "", "y := 2", PosLast, 17, 17},
		{UnitRow, "", "h|i", PosFirst, 20, 20},
		{UnitRow, "", "1|2", PosLast, 22, 22},
		{UnitRule, "", "", "", 24, 24},
	}
	got := Units(src)
	if len(got) != len(wants) {
		for _, u := range got {
			t.Logf("%s %q %q %d-%d", u.Kind, leads(u), text(u), u.Line, u.End)
		}
		t.Fatalf("units = %d, want %d", len(got), len(wants))
	}
	for i, w := range wants {
		u := got[i]
		if u.Kind != w.kind || leads(u) != w.lead || text(u) != w.text || u.Pos != w.pos || u.Line != w.line || u.End != w.end {
			t.Errorf("unit %d = %s %q %q %q %d-%d, want %+v", i, u.Kind, leads(u), text(u), u.Pos, u.Line, u.End, w)
		}
	}
	if got[0].Level != 1 || !got[10].Head || got[11].Head || len(got[10].Align) != 2 || got[10].Align[1] != "center" {
		t.Errorf("heading level / table head / align wrong: %+v %+v", got[0], got[10])
	}
	if got[8].Lang != "go" {
		t.Errorf("code lang = %q", got[8].Lang)
	}
}

func TestBlankTextHasNoUnits(t *testing.T) {
	t.Parallel()
	r := Compare("", "# new\n\ntext")
	if len(r.Old) != 0 || len(r.New) != 2 || kinds(r.Rows) != "aa" || len(r.Changes) != 1 || r.Changes[0] != 0 {
		t.Fatalf("added file = %+v", r)
	}
	r = Compare("gone", " \n")
	if kinds(r.Rows) != "d" {
		t.Fatalf("deleted file rows = %q", kinds(r.Rows))
	}
	r = Compare("", "")
	js, _ := json.Marshal(r)
	if string(js) != `{"old":[],"new":[],"rows":[],"changes":[]}` {
		t.Fatalf("empty wire = %s", js)
	}
}

// What only changes the SOURCE is no change: a re-wrapped paragraph, another
// bullet character, a re-aligned table.
func TestFormattingOnlyIsNoChange(t *testing.T) {
	t.Parallel()
	old := "one two\nthree\n\n- a\n- b\n\n| h | i |\n|---|---|\n| 1 | 2 |"
	new := "one\ntwo three\n\n* a\n* b\n\n| h   | i   |\n| --- | --- |\n| 1   | 2   |"
	r := Compare(old, new)
	if kinds(r.Rows) != "sssss" || len(r.Changes) != 0 {
		t.Fatalf("rows = %q changes = %v", kinds(r.Rows), r.Changes)
	}
}

func TestChangedWordsAreMarked(t *testing.T) {
	t.Parallel()
	r := Compare("# T\n\nthe quick brown fox\n\nsame", "# T\n\nthe slow brown fox\n\nsame")
	if kinds(r.Rows) != "scs" {
		t.Fatalf("rows = %q", kinds(r.Rows))
	}
	if len(r.Changes) != 1 || r.Changes[0] != 1 {
		t.Fatalf("changes = %v", r.Changes)
	}
	if a, b := text(r.Old[1]), text(r.New[1]); a != "the [quick] brown fox" || b != "the [slow] brown fox" {
		t.Fatalf("marks = %q / %q", a, b)
	}
	if text(r.Old[0]) != "T" || text(r.Old[2]) != "same" {
		t.Fatalf("an unchanged unit was marked")
	}
}

// A mark splits the text INSIDE its styling: the pieces keep their node kind.
func TestMarksKeepTheStyling(t *testing.T) {
	t.Parallel()
	r := Compare("a **bold one** z", "a **bold two** z")
	in := r.New[0].Inline
	var strong *markdown.Inline
	for i := range in {
		if in[i].Kind == markdown.InStrong {
			strong = &in[i]
		}
	}
	if strong == nil || len(strong.In) != 2 || strong.In[0].Text != "bold " || strong.In[1].Kind != InMark || strong.In[1].In[0].Text != "two" {
		t.Fatalf("inline = %+v", in)
	}
}

// The same text drawn differently is a change, and the runes drawn
// differently are the marked ones.
func TestRestyledTextIsAChange(t *testing.T) {
	t.Parallel()
	r := Compare("plain word here", "plain **word** here")
	if kinds(r.Rows) != "c" {
		t.Fatalf("rows = %q", kinds(r.Rows))
	}
	if a, b := text(r.Old[0]), text(r.New[0]); a != "plain [word] here" || b != "plain [word] here" {
		t.Fatalf("marks = %q / %q", a, b)
	}
}

// A stretch is compared as ONE text: a paragraph split in two marks only the
// words that changed, not the whole second paragraph.
func TestStretchIsComparedAsOneText(t *testing.T) {
	t.Parallel()
	r := Compare("alpha beta gamma delta", "alpha beta\n\ngamma DELTA")
	if len(r.New) != 2 {
		t.Fatalf("new units = %d", len(r.New))
	}
	if a, b := text(r.New[0]), text(r.New[1]); a != "alpha beta" || b != "gamma [DELTA]" {
		t.Fatalf("marks = %q / %q", a, b)
	}
}

func TestCodeAndTableMarks(t *testing.T) {
	t.Parallel()
	r := Compare("```\nx := 1\n```\n\n| a | b |\n|---|---|\n| one | two |", "```\nx := 22\n```\n\n| a | b |\n|---|---|\n| one | three |")
	if kinds(r.Rows) != "csc" {
		t.Fatalf("rows = %q", kinds(r.Rows))
	}
	if got := text(r.New[0]); got != "x := [22]" {
		t.Fatalf("code marks = %q", got)
	}
	if got := text(r.New[2]); got != "one|[three]" {
		t.Fatalf("cell marks = %q", got)
	}
	if got := text(r.Old[2]); got != "one|[two]" {
		t.Fatalf("old cell marks = %q", got)
	}
}

// A list number is rendered text: renumbering is a change; so is moving an
// item a level in.
func TestLeadIsCompared(t *testing.T) {
	t.Parallel()
	if r := Compare("5. a", "6. a"); kinds(r.Rows) != "c" {
		t.Fatalf("restarted list rows = %q", kinds(r.Rows))
	}
	if r := Compare("- a\n- b", "- a\n  - b"); kinds(r.Rows) != "sc" {
		t.Fatalf("nested rows = %q", kinds(r.Rows))
	}
}

func TestTextsRebuildsBothSides(t *testing.T) {
	t.Parallel()
	rows := []textdiff.Row{
		{Kind: textdiff.Same, Left: "a\r", Right: "a\r", LeftNo: 1, RightNo: 1},
		{Kind: textdiff.Del, Left: "x\ry", LeftNo: 2},
		{Kind: textdiff.Add, Right: "new", RightNo: 2},
	}
	o, n := Texts(rows)
	if o != "a\nx y" || n != "a\nnew" {
		t.Fatalf("texts = %q / %q", o, n)
	}
	if !Fits(o, n) || Fits(strings.Repeat("x", markdown.MaxInput+1), "") {
		t.Fatal("Fits is wrong about the parser's bound")
	}
}

// check holds for every comparison: each unit is in exactly one row, in
// order; a row's kind agrees with its numbers; Changes are the run starts;
// marking changed no text; code marks are in bounds.
func check(t *testing.T, old, new string) {
	t.Helper()
	r := Compare(old, new)
	a, b := 0, 0
	for i, row := range r.Rows {
		if row.A != 0 {
			if a++; row.A != a {
				t.Fatalf("row %d: old unit %d, want %d", i, row.A, a)
			}
		}
		if row.B != 0 {
			if b++; row.B != b {
				t.Fatalf("row %d: new unit %d, want %d", i, row.B, b)
			}
		}
		if row.Kind == RowSame && (hasMarks(r.Old[row.A-1]) || hasMarks(r.New[row.B-1])) {
			t.Fatalf("row %d is unchanged and carries marks", i)
		}
		ok := map[string]bool{RowSame: row.A > 0 && row.B > 0, RowChange: row.A > 0 && row.B > 0, RowDel: row.A > 0 && row.B == 0, RowAdd: row.A == 0 && row.B > 0}[row.Kind]
		if !ok {
			t.Fatalf("row %d = %+v", i, row)
		}
	}
	if a != len(r.Old) || b != len(r.New) {
		t.Fatalf("rows hold %d/%d units of %d/%d", a, b, len(r.Old), len(r.New))
	}
	var starts []int
	for i, row := range r.Rows {
		if row.Kind != RowSame && (i == 0 || r.Rows[i-1].Kind == RowSame) {
			starts = append(starts, i)
		}
	}
	if len(starts) != len(r.Changes) {
		t.Fatalf("changes = %v, want %v", r.Changes, starts)
	}
	for i := range starts {
		if starts[i] != r.Changes[i] {
			t.Fatalf("changes = %v, want %v", r.Changes, starts)
		}
	}
	for side, pair := range [2][2][]Unit{{r.Old, Units(old)}, {r.New, Units(new)}} {
		if len(pair[0]) != len(pair[1]) {
			t.Fatalf("side %d: %d units, alone %d", side, len(pair[0]), len(pair[1]))
		}
		for i, u := range pair[0] {
			if got, want := shownText(u, false), shownText(pair[1][i], false); got != want {
				t.Fatalf("side %d unit %d: marking changed the text: %q, was %q", side, i, got, want)
			}
			n := 0
			if u.Code != nil {
				n = len([]rune(u.Code.Text))
			}
			at := 0
			for _, m := range u.Marks {
				if m.Start < at || m.End <= m.Start || m.End > n {
					t.Fatalf("side %d unit %d: mark %+v outside 0-%d", side, i, m, n)
				}
				at = m.End
			}
		}
	}
}

func TestInvariants(t *testing.T) {
	t.Parallel()
	docs := []string{
		"", "a", "# h\n\np *e* **s** `c` [l](http://x) ![i](http://y)\n\n- a\n  - b\n\n> q\n\n```\nc\n```\n\n| a |\n|---|\n| b |",
		"- \n- x", ">", "```\n```", "a  \nb", "| a | b |\n|---|---|", "1. a\n\n   b\n2. c", "x\n\n---\n\ny", "a\tb",
	}
	for _, o := range docs {
		for _, n := range docs {
			check(t, o, n)
		}
	}
}

func FuzzCompare(f *testing.F) {
	f.Add("# a\n\nb c", "# a\n\nb d")
	f.Add("- a\n- b", "* a\n  * b")
	f.Add("| a |\n|-|\n| b |", "```\nx\n```")
	f.Fuzz(func(t *testing.T, old, new string) {
		if len(old) > 4096 || len(new) > 4096 {
			return
		}
		check(t, old, new)
	})
}

// A unit that only changed its look still pairs with ITSELF when a new unit
// arrives beside it — and each gets its own marks.
func TestRestyledUnitPairsWithItself(t *testing.T) {
	t.Parallel()
	r := Compare("- one\n- third with **bold** text", "- one\n- a new item\n- third with bold text")
	if kinds(r.Rows) != "sac" {
		t.Fatalf("rows = %q", kinds(r.Rows))
	}
	if r.Rows[2].A != 2 || r.Rows[2].B != 3 {
		t.Fatalf("restyled pair = %+v", r.Rows[2])
	}
	if a, b, c := text(r.Old[1]), text(r.New[2]), text(r.New[1]); a != "third with [bold] text" || b != "third with [bold] text" || c != "a new item" {
		t.Fatalf("marks = %q / %q / %q", a, b, c)
	}
}

// Inserting an item renumbers every later one: each still pairs with ITSELF
// (its number changed — a change, with nothing to mark in its text).
func TestRenumberedItemsStayPaired(t *testing.T) {
	t.Parallel()
	r := Compare("1. a\n2. b\n3. c", "1. N\n2. a\n3. b\n4. c")
	if kinds(r.Rows) != "accc" {
		t.Fatalf("rows = %q", kinds(r.Rows))
	}
	for i, want := range [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}} {
		if r.Rows[i].A != want[0] || r.Rows[i].B != want[1] {
			t.Fatalf("row %d = %+v, want %v", i, r.Rows[i], want)
		}
	}
	for _, u := range append(append([]Unit{}, r.Old...), r.New...) {
		if strings.Contains(text(u), "[") {
			t.Fatalf("a renumbered item's text was marked: %q", text(u))
		}
	}
}

// A ticked task is still its item: one changed row, not a removal and an addition.
func TestTickedTaskStaysPaired(t *testing.T) {
	t.Parallel()
	r := Compare("- [ ] a\n- [ ] b", "- [ ] a\n- [x] b")
	if kinds(r.Rows) != "sc" || r.New[1].Lead[0].Mark != "☑" {
		t.Fatalf("rows = %q, new = %+v", kinds(r.Rows), r.New)
	}
}
