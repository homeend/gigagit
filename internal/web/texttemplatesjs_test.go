package web

import (
	"strings"
	"testing"
)

const ttFilterPureStart = "// --- text template filter (pure; guarded against Go) ---"
const ttFilterPureEnd = "// --- end text template filter ---"

// The window's `/` filter: titles containing the query, case folded, in list
// order; a cursor the filter hides lands on the first match.
func TestTextTemplatesFilterJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "texttemplates.js", ttFilterPureStart, ttFilterPureEnd, `
const j = JSON.stringify;
const list = [{ title: "Release notes" }, { title: "Bug report" }, { title: "release CHECK" }];
console.log([
  j(ttVisible(list, "rel")), j(ttVisible(list, "")), j(ttVisible(list, "zz")), j(ttVisible(list, "REPORT")), j(ttVisible(list, "e n")),
  ttSnap([0, 2], 1), ttSnap([0, 2], 2), ttSnap([], 1),
  ttStep([0, 2], 0, 1), ttStep([0, 2], 2, 1), ttStep([0, 2], 1, 1), ttStep([], 1, 1), ttStep([0, 2], 2, -5),
].join("\n"));
`)
	want := strings.Join([]string{
		`[0,2]`, `[0,1,2]`, `[]`, `[1]`, `[0]`,
		`0`, `2`, `1`,
		`2`, `2`, `0`, `1`, `0`,
	}, "\n")
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}
