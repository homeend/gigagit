package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
