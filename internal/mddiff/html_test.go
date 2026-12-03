package mddiff

import (
	"strings"
	"testing"
)

func TestKindOf(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]Kind{
		"README.md": Markdown, "a/B.MARKDOWN": Markdown, "x.mdown": Markdown,
		"index.html": HTML, "A.HTM": HTML, "d/page.xhtml": HTML,
		"a.go": "", "html": "", "x.mdx": "", "a.html.tmpl": "", "": "",
	} {
		if got := KindOf(path); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", path, got, want)
		}
	}
	if !Markdown.Valid() || !HTML.Valid() || Kind("").Valid() || Kind("svg").Valid() {
		t.Error("Valid")
	}
}

// The reason for the view: markup that reads the same is no change.
func TestHTMLMarkupOnlyIsNoChange(t *testing.T) {
	t.Parallel()
	old := `<div class="a"><h1>Title</h1><p>Some <b>bold</b> text.</p><ul><li>one</li><li>two</li></ul></div>`
	new := "<main id=\"m\">\n <h1 class=\"x\">\n  Title</h1>\n <p>Some\n  <b>bold</b>\n  text.</p>\n <ul>\n  <li>one\n  <li>two\n </ul>\n</main>"
	res := CompareAs(HTML, old, new)
	if len(res.Changes) != 0 || len(res.Rows) != 4 {
		t.Fatalf("changes = %v, rows = %+v", res.Changes, res.Rows)
	}
	res = CompareAs(HTML, old, strings.Replace(new, "bold", "<i>bold</i>", 1))
	if len(res.Changes) != 1 || res.Rows[1].Kind != RowChange {
		t.Fatalf("a restyled word: changes = %v, rows = %+v", res.Changes, res.Rows)
	}
	res = CompareAs(HTML, old, strings.Replace(new, "two", "three", 1))
	if len(res.Changes) != 1 || res.Rows[3].Kind != RowChange {
		t.Fatalf("a changed word: changes = %v, rows = %+v", res.Changes, res.Rows)
	}
	// the same bytes read as markdown are text with tags in it: the kind matters
	if md := Compare(old, new); len(md.Changes) == 0 {
		t.Error("read as markdown, re-written markup is a change — the test cannot tell the kinds apart")
	}
}

// A preformatted line and a table row name their own source lines; a table
// with no header row has no head unit.
func TestHTMLUnitsNameTheirLines(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"<pre>",                         // 1
		"one",                           // 2
		"two</pre>",                     // 3
		"<table>",                       // 4
		"<tr><td>a</td><td>b</td></tr>", // 5
		"<tr>",                          // 6
		" <td>c</td>",                   // 7
		" <td>d</td>",                   // 8
		"</tr></table>",                 // 9
		"<table><tr><th>h</th></tr>",    // 10
		"<tr><td>r</td></tr></table>",   // 11
	}, "\n")
	type want struct {
		kind      string
		head      bool
		line, end int
		pos       string
	}
	wants := []want{
		{UnitCode, false, 2, 2, PosFirst}, {UnitCode, false, 3, 3, PosLast},
		{UnitRow, false, 5, 5, PosFirst}, {UnitRow, false, 7, 8, PosLast},
		{UnitRow, true, 10, 10, PosFirst}, {UnitRow, false, 11, 11, PosLast},
	}
	got := UnitsOf(HTML, src)
	if len(got) != len(wants) {
		t.Fatalf("units = %d, want %d: %+v", len(got), len(wants), got)
	}
	for i, w := range wants {
		u := got[i]
		if u.Kind != w.kind || u.Head != w.head || u.Line != w.line || u.End != w.end || u.Pos != w.pos {
			t.Errorf("unit %d = {%s head=%v %d-%d %s}, want %+v", i, u.Kind, u.Head, u.Line, u.End, u.Pos, w)
		}
	}
}
