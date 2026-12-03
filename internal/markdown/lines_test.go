package markdown

import (
	"encoding/json"
	"strings"
	"testing"
)

var withLines = Options{SoftBreaks: true, Lines: true}

func TestLinesStampEveryBlock(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"# Title",        // 1
		"",               // 2
		"one",            // 3
		"two",            // 4
		"",               // 5
		"```go",          // 6
		"x := 1",         // 7
		"```",            // 8
		"- a",            // 9
		"- b",            // 10
		"  more",         // 11
		"",               // 12
		"  second para",  // 13
		"> q1",           // 14
		"> q2",           // 15
		"",               // 16
		"| h | i |",      // 17
		"|---|---|",      // 18
		"| 1 | 2 |",      // 19
		"",               // 20
		"---",            // 21
		"<!-- gone -->",  // 22
		"<!-- c --> end", // 23
	}, "\n")
	b := ParseWith(src, withLines).Blocks
	type want struct {
		kind      string
		line, end int
	}
	wants := []want{
		{KindHeading, 1, 1}, {KindPara, 3, 4}, {KindCode, 6, 8}, {KindList, 9, 13},
		{KindQuote, 14, 15}, {KindTable, 17, 19}, {KindRule, 21, 21}, {KindPara, 23, 23},
	}
	if len(b) != len(wants) {
		t.Fatalf("blocks = %d, want %d: %+v", len(b), len(wants), b)
	}
	for i, w := range wants {
		if b[i].Kind != w.kind || b[i].Line != w.line || b[i].End != w.end {
			t.Errorf("block %d = %s %d-%d, want %s %d-%d", i, b[i].Kind, b[i].Line, b[i].End, w.kind, w.line, w.end)
		}
	}
	items := b[3].Items
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if p := items[0].Blocks[0]; p.Line != 9 || p.End != 9 {
		t.Errorf("item 1 para = %d-%d, want 9-9", p.Line, p.End)
	}
	if len(items[1].Blocks) != 2 || items[1].Blocks[0].Line != 10 || items[1].Blocks[0].End != 11 || items[1].Blocks[1].Line != 13 {
		t.Errorf("item 2 blocks = %+v", items[1].Blocks)
	}
	if q := b[4].Blocks[0]; q.Line != 14 || q.End != 15 {
		t.Errorf("quote para = %d-%d, want 14-15", q.Line, q.End)
	}
}

// An unclosed fence runs to the end; a nested quote in a list keeps counting
// in the FILE's lines.
func TestLinesNestedAndUnclosed(t *testing.T) {
	t.Parallel()
	b := ParseWith("- a\n  > q\n  > r\n\n```\ncode", withLines).Blocks
	if len(b) != 2 {
		t.Fatalf("blocks = %+v", b)
	}
	q := b[0].Items[0].Blocks[1]
	if q.Kind != KindQuote || q.Line != 2 || q.End != 3 || q.Blocks[0].Line != 2 || q.Blocks[0].End != 3 {
		t.Errorf("nested quote = %+v", q)
	}
	if b[1].Line != 5 || b[1].End != 6 {
		t.Errorf("unclosed fence = %d-%d, want 5-6", b[1].Line, b[1].End)
	}
}

// Without the option nothing is stamped and the wire shape is unchanged.
func TestLinesOffByDefault(t *testing.T) {
	t.Parallel()
	d := Parse("# a\n\nb\n\n- c")
	js, _ := json.Marshal(d)
	if strings.Contains(string(js), `"l":`) || strings.Contains(string(js), `"e":`) {
		t.Fatalf("lines on the wire without the option: %s", js)
	}
}

// Every stamped block lies inside the text and inside its parent.
func checkLines(t *testing.T, blocks []Block, lo, hi int) {
	t.Helper()
	for _, b := range blocks {
		if b.Line < lo || b.End < b.Line || b.End > hi {
			t.Fatalf("%s block %d-%d outside %d-%d", b.Kind, b.Line, b.End, lo, hi)
		}
		checkLines(t, b.Blocks, b.Line, b.End)
		for _, it := range b.Items {
			checkLines(t, it.Blocks, b.Line, b.End)
		}
	}
}

func TestLinesStayInsideTheText(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"a", "\n\na\n\n", "- [x] t\n\n  x\n- y", "> > > - 1. x\n> lazy", "|\n-", "```\n", "<!--\nx\n--> y\nz",
		"1. a\n   ```\n   c\n   ```\n2. b", "a\r\nb\rc",
	} {
		n := len(strings.Split(normalise(src), "\n"))
		checkLines(t, ParseWith(src, withLines).Blocks, 1, n)
	}
}
