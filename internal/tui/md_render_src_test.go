package tui

import (
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
)

// Every rendered row names the source lines it came from: a code line and a
// table row exactly, prose its block's range; a separator row none.
func TestMdRowsCarrySourceLines(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"# Title",                         // 1
		"",                                // 2
		"a long paragraph that will wrap", // 3
		"over two source lines and rows",  // 4
		"",                                // 5
		"```go",                           // 6
		"x := 1",                          // 7
		"y := 2",                          // 8
		"```",                             // 9
		"- item one",                      // 10
		"- item two that is long enough to wrap around", // 11
		"",          // 12
		"| h | i |", // 13
		"|---|---|", // 14
		"| 1 | 2 |", // 15
		"> quoted",  // 16
	}, "\n")
	rows := mdRows(markdown.ParseWith(src, markdown.Options{SoftBreaks: true, Lines: true}), 24)
	type span struct{ a, b int }
	got := map[string]span{}
	for _, r := range rows {
		key := strings.TrimSpace(r.text)
		if _, dup := got[key]; !dup {
			got[key] = span{r.src, r.srcEnd}
		}
		if r.text == "" && r.src != 0 {
			t.Errorf("a separator row carries lines %d-%d", r.src, r.srcEnd)
		}
		if r.text != "" && r.src == 0 {
			t.Errorf("row %q carries no source line", r.text)
		}
	}
	for text, want := range map[string]span{
		"Title": {1, 1}, "x := 1": {7, 7}, "y := 2": {8, 8}, "• item one": {10, 10},
		"h │ i": {13, 13}, "1 │ 2": {15, 15}, "│ quoted": {16, 16},
	} {
		if got[text] != want {
			t.Errorf("%q = %v, want %v (rows: %v)", text, got[text], want, got)
		}
	}
	para, item := 0, 0
	for _, r := range rows {
		if r.src == 3 && r.srcEnd == 4 {
			para++
		}
		if r.src == 11 && r.srcEnd == 11 {
			item++
		}
	}
	if para < 2 || item < 2 {
		t.Errorf("wrapped rows keep their block's lines: paragraph rows %d, item rows %d", para, item)
	}
}
