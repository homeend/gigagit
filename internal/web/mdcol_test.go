package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/mddiff"
)

// A minified page's units share one line: the server names each one's
// column, and the page's re-anchor (rowForLine with a column) finds the
// unit again instead of the line's first one.
func TestMinifiedHTMLUnitsCarryAColumn(t *testing.T) {
	t.Parallel()
	src := `<html><body><h1>Title</h1><p>First.</p><p>Second.</p><p>Third.</p></body></html>`
	res := mddiff.CompareAs(mddiff.HTML, src, src)
	if len(res.New) != 4 {
		t.Fatalf("units: %d", len(res.New))
	}
	for i, want := range []string{"Title", "First.", "Second.", "Third."} {
		if got := res.New[i].Col; got != strings.Index(src, want)+1 {
			t.Errorf("unit %d: column %d, want %d", i, got, strings.Index(src, want)+1)
		}
	}
	// an ordinary page and a markdown file carry none
	for _, r := range []mddiff.Result{mddiff.CompareAs(mddiff.HTML, "<h1>T</h1>\n<p>a</p>\n", "<h1>T</h1>\n<p>a</p>\n"), mddiff.Compare("# T\n\na\n", "# T\n\na\n")} {
		for _, u := range r.New {
			if u.Col != 0 {
				t.Errorf("a unit with its own line carries column %d", u.Col)
			}
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	dir := t.TempDir()
	for _, f := range []string{"markdown.js", "mdunits.js"} {
		b, err := os.ReadFile(filepath.Join("static", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	js, _ := json.Marshal(res)
	runner := `import { rowForLine, unitCol } from "./mdunits.js";
const res = ` + string(js) + `;
const maps = { old: [1], new: [1] };
const cols = res.new.map(unitCol);
console.log(JSON.stringify({ cols, at: cols.map((c) => rowForLine(res, maps, "new", 1, c).row), plain: rowForLine(res, maps, "new", 1).row, past: rowForLine(res, maps, "new", 1, 99999).row }));`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got struct {
		Cols        []int
		At          []int
		Plain, Past int
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for i, r := range got.At {
		if r != i {
			t.Errorf("column %d lands row %d, want %d", got.Cols[i], r, i)
		}
	}
	if got.Plain != 0 || got.Past != 3 {
		t.Errorf("no column lands row %d (want 0), a column past the end row %d (want 3)", got.Plain, got.Past)
	}
}

// nodeModules runs an ES-module script that may import the named static
// modules (copied beside it); it skips without node.
func nodeModules(t *testing.T, script string, files ...string) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	dir := t.TempDir()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join("static", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"run.mjs": script, "package.json": `{"type":"module"}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return out
}

// A typed line:column lands the unit HOLDING that byte; a place kept across
// a re-read is where a unit STARTS, so a unit after a two-line one is found
// again though the earlier one ends on its line.
func TestRowForLineColumnHoldsAndStarts(t *testing.T) {
	t.Parallel()
	mini := `<html><body><h1>Title</h1><p>First.</p><p>Second.</p><p>Third.</p></body></html>`
	two := "<p>the first paragraph, long enough to push the next one right</p><p>a long paragraph\nthat ends here</p><p>last one</p>"
	a, _ := json.Marshal(mddiff.CompareAs(mddiff.HTML, mini, mini))
	b, _ := json.Marshal(mddiff.CompareAs(mddiff.HTML, two, two))
	second := strings.Index(mini, "Second") + 1
	out := nodeModules(t, `import { rowForLine, unitCol, unitSpan } from "./mdunits.js";
const a = `+string(a)+`, b = `+string(b)+`;
const one = { old: [1], new: [1] }, lines = { old: [1, 2], new: [1, 2] };
const hold = (c) => rowForLine(a, one, "new", 1, c, true).row;
const last = b.new[2];
console.log(JSON.stringify({
  hold: [hold(`+strconv.Itoa(second)+`), hold(`+strconv.Itoa(second+4)+`), hold(`+strconv.Itoa(second-2)+`), hold(1), hold(9999999), hold(0)],
  lastAt: [unitSpan(last, lines.new).first, unitCol(last)],
  again: rowForLine(b, lines, "new", unitSpan(last, lines.new).first, unitCol(last)).row,
  mid: rowForLine(b, lines, "new", 1, unitCol(b.new[1])).row,
  line2: rowForLine(b, lines, "new", 2).row,
  typed: [rowForLine(b, lines, "new", 2, 1, true).row, rowForLine(b, lines, "new", 2, 999, true).row, rowForLine(b, lines, "new", 3, 5, true).past],
}));`, "markdown.js", "mdunits.js")
	want := `{"hold":[2,2,1,0,3,0],"lastAt":[2,` + strconv.Itoa(strings.Index(two, "last")-strings.Index(two, "\n")) + `],"again":2,"mid":1,"line2":1,"typed":[1,2,true]}`
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// The rendered view's prompt takes "line" or "line:column".
func TestParsePlaceJS(t *testing.T) {
	t.Parallel()
	out := nodeModules(t, `const openPrompt = () => {};
`+strings.Replace(staticFile(t, "gotoline.js"), `import { openPrompt } from "./layers.js";`, "", 1)+`
const r = [];
for (const s of ["42", " 1:2345 ", "7:", "", ":5", "1:2:3", "4a", "0:3", "12345678:123456789"]) r.push(placeAnswer(s));
console.log(JSON.stringify(r.map((a) => [a.n, a.col, a.why ? 1 : 0])));`)
	if got, want := strings.TrimSpace(string(out)), `[[42,0,0],[1,2345,0],[7,0,0],[0,0,0],[0,0,1],[0,0,1],[0,0,1],[0,3,0],[1234567,1234567,0]]`; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func staticFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("static", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The place the page keeps across a re-read (unitPlace) finds every unit
// again — also one that spans lines and shares its first line (review: its
// LAST line with its start column named the unit after it).
func TestEveryUnitIsFoundAgainByItsPlace(t *testing.T) {
	t.Parallel()
	docs := []string{
		"<p>x</p><p>a\nb</p><p>c</p>",
		"<table><tr><td>a</td></tr><tr><td>b\nb2</td></tr><tr><td>c</td></tr></table><p>z</p>",
		`<html><body><h1>Title</h1><p>First.</p><ul><li>one</li><li>two</li></ul><pre>l1` + "\n" + `l2</pre><p>Last.</p></body></html>`,
		"<h1>T</h1>\n<p>long\ntext</p>\n<p>end</p>\n",
	}
	var all []string
	for _, d := range docs {
		js, _ := json.Marshal(mddiff.CompareAs(mddiff.HTML, d, d))
		all = append(all, `{ res: `+string(js)+`, n: `+strconv.Itoa(strings.Count(d, "\n")+1)+` }`)
	}
	out := nodeModules(t, `import { rowForLine, unitPlace } from "./mdunits.js";
const bad = [];
[`+strings.Join(all, ",\n")+`].forEach((d, k) => {
  const map = Array.from({ length: d.n }, (_, i) => i + 1), maps = { old: map, new: map };
  d.res.new.forEach((u, i) => {
    const at = unitPlace(u, map);
    const hit = at && rowForLine(d.res, maps, "new", at.line, at.col);
    if (!hit || hit.no !== i + 1) bad.push("doc " + k + " unit " + (i + 1) + " at " + JSON.stringify(at) + " → " + (hit && hit.no));
  });
});
console.log(bad.length ? bad.join("; ") : "ok");`, "markdown.js", "mdunits.js")
	if got := strings.TrimSpace(string(out)); got != "ok" {
		t.Fatal(got)
	}
}
