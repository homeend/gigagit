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

// mdunits.js is the pure half of the rendered markdown diff: it runs under
// node against the server's OWN comparison, so the wire shape and the page's
// reading of it cannot drift apart unseen.
func TestMdUnitsJS(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	dir := t.TempDir()
	for _, f := range []string{"markdown.js", "mdunits.js"} {
		src, err := os.ReadFile(filepath.Join("static", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	old := strings.Join([]string{
		"# Title", "", "intro stays", "", "the quick brown fox", "",
		"- one", "- two", "  - deep", "", "> quoted", "",
		"```go", "x := 1", "```", "", "| a | b |", "|---|:-:|", "| 1 | 2 |", "",
		"p1", "", "p2", "", "p3", "", "p4", "", "p5", "", "p6", "", "p7", "", "p8", "", "last old",
	}, "\n")
	new := strings.Replace(strings.Replace(strings.Replace(old, "quick", "slow", 1), "x := 1", "x := 22", 1), "last old", "last <b>new</b>", 1)
	res, _ := json.Marshal(mddiff.Compare(old, new))
	if err := os.WriteFile(filepath.Join(dir, "res.json"), res, 0o644); err != nil {
		t.Fatal(err)
	}
	const runner = `
import { readFileSync } from "node:fs";
import { planRows, unitHTML, isMarkdownPath, sideLines, diffPathOf } from "./mdunits.js";
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const res = JSON.parse(readFileSync(new URL("./res.json", import.meta.url)));
const shape = (plan) => plan.map((e) => e.kind === "fold" ? "F" + e.n : e.kind[0] + (e.change !== undefined ? e.change : "")).join(" ");
const evil = { k: "p", lead: [{ k: "li", m: "<i>x</i>" }, { k: "zz" }, null], in: [{ k: "mark", in: [{ k: "text", t: "<script>" }] }] };
const out = {
  two: shape(planRows(res, {})),
  one: shape(planRows(res, { single: true })),
  twoPartial: shape(planRows(res, { partial: true })),
  onePartial: shape(planRows(res, { single: true, partial: true })),
  opened: shape(planRows(res, { partial: true, open: new Set([planRows(res, { partial: true }).find((e) => e.kind === "fold").from]) })),
  html: res.new.map((u) => unitHTML(u, esc)),
  oldHtml: res.old.map((u) => unitHTML(u, esc)),
  evil: unitHTML(evil, esc),
  junk: [unitHTML(null, esc), unitHTML({ k: "code", line: 7, marks: [{ s: -4, e: 99 }] }, esc), unitHTML({ k: "row", cells: "x" }, esc), shape(planRows(null)), shape(planRows({ rows: [{ k: "change", a: 9, b: -1 }, 3] }))],
  md: [isMarkdownPath("a/README.MD"), isMarkdownPath("x.markdown"), isMarkdownPath("x.mdown"), isMarkdownPath("x.mdx"), isMarkdownPath(null)],
  paths: [diffPathOf({ url: "/api/diff?sha=abc&path=docs%2Fa%20b.md&status=M" }), diffPathOf({ url: "/api/entry-diff?left=x&right=y&path=n.md" }), diffPathOf({ url: "/api/diff" }), diffPathOf({}), diffPathOf(null)],
  lines: [sideLines([{ left: "a", left_no: 1, right: "a", right_no: 1 }, { left: "b", left_no: 2 }, { right: "c", right_no: 2 }], "old"), sideLines([{ left: "a", left_no: 1, right: "a", right_no: 1 }, { right: "c", right_no: 2 }], "new")],
};
console.log(JSON.stringify(out));
`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, raw)
	}
	var got struct {
		Two, One, TwoPartial, OnePartial, Opened string
		Html                                     []string `json:"html"`
		OldHtml                                  []string `json:"oldHtml"`
		Evil                                     string
		Junk                                     []string
		Md                                       []bool
		Lines                                    [][]string
		Paths                                    []string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	// 17 units a side: title, intro, fox, 3 list, quote, code, 2 table rows, p1–p8, last.
	// Changes: the fox paragraph (row 2), the code line (row 7), the last paragraph (row 18).
	if want := "p p p0 p p p p p1 p p p p p p p p p p p2"; got.Two != want {
		t.Errorf("two columns = %q\nwant         %q", got.Two, want)
	}
	if want := "s s d0 a s s s s d1 a s s s s s s s s s s d2 a"; got.One != want {
		t.Errorf("one column = %q\nwant        %q", got.One, want)
	}
	if want := "p p p0 p p p p p1 p p p F4 p p p p2"; got.TwoPartial != want {
		t.Errorf("two columns, changes only = %q\nwant                       %q", got.TwoPartial, want)
	}
	if want := "s s d0 a s s s s d1 a s s s F4 s s s d2 a"; got.OnePartial != want {
		t.Errorf("one column, changes only = %q\nwant                      %q", got.OnePartial, want)
	}
	if got.Opened != got.Two {
		t.Errorf("an opened fold = %q, want every row %q", got.Opened, got.Two)
	}
	has := func(i int, html []string, want string) {
		t.Helper()
		if i >= len(html) || !strings.Contains(html[i], want) {
			t.Errorf("unit %d = %q, want it to hold %q", i, html, want)
		}
	}
	has(0, got.Html, `<div class="md-h md-h1">Title</div>`)
	has(2, got.Html, `<p>the <mark class="md-mark">slow</mark> brown fox</p>`)
	has(2, got.OldHtml, `<mark class="md-mark">quick</mark>`)
	has(3, got.Html, `<div class="mdd-li"><span class="mdd-mk">•</span><div class="mdd-lib"><p>one</p></div></div>`)
	has(5, got.Html, `<div class="mdd-li"><span class="mdd-mk"></span><div class="mdd-lib"><div class="mdd-li"><span class="mdd-mk">•</span>`)
	has(6, got.Html, `<div class="mdd-q"><p>quoted</p></div>`)
	has(7, got.Html, `<pre class="md-code mdd-code mdd-only" data-lang="go">`)
	has(7, got.Html, `<mark class="md-mark">`)
	has(7, got.Html, `class="tk-`)
	has(8, got.Html, `<table class="md-table mdd-trow mdd-first"><tr><th>a</th><th class="md-al-center">b</th></tr></table>`)
	has(9, got.Html, `<table class="md-table mdd-trow mdd-last"><tr><td>1</td><td class="md-al-center">2</td></tr></table>`)
	has(18, got.Html, `&lt;b&gt;`)
	if strings.Contains(got.Evil, "<i>") || strings.Contains(got.Evil, "<script>") || !strings.Contains(got.Evil, "&lt;script&gt;") {
		t.Errorf("a hostile unit was painted as markup: %s", got.Evil)
	}
	if len(got.Junk) != 5 || got.Junk[0] != "" || !strings.Contains(got.Junk[1], "<pre") || !strings.Contains(got.Junk[2], "<table") || got.Junk[3] != "" || got.Junk[4] != "p0" {
		t.Errorf("junk input = %q", got.Junk)
	}
	if len(got.Md) != 5 || !got.Md[0] || !got.Md[1] || !got.Md[2] || got.Md[3] || got.Md[4] {
		t.Errorf("markdown paths = %v", got.Md)
	}
	if strings.Join(got.Paths, "|") != "docs/a b.md|n.md|||" {
		t.Errorf("diff paths = %q", got.Paths)
	}
	if len(got.Lines) != 2 || strings.Join(got.Lines[0], ",") != "a,b" || strings.Join(got.Lines[1], ",") != "a,c" {
		t.Errorf("side lines = %v", got.Lines)
	}
}

// The rendered view is a key, a button, two palette rows, a layer, three
// stored choices and a route: every hop is a place it can silently half-work.
func TestMdDiffIsWiredEverywhere(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("static", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	server, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(server), `mux.HandleFunc("POST /api/mddiff", writeGuard(s.handleMdDiff))`) {
		t.Error("server.go: the route must sit behind writeGuard (a POST)")
	}
	checks := []struct{ file, want, why string }{
		{"keys.js", `} else if (e.key === "M" && diffKeys && !e.ctrlKey && !e.metaKey && !e.altKey) {`, "M in the diff pane"},
		{"keys.js", `openRenderedDiff(); // the TUI's M`, "the key opens the view"},
		{"index.html", `<button id="md-btn" class="hidden"`, "the pointer path: a toolbar button, hidden until a markdown file is read"},
		{"files.js", `$("md-btn").classList.toggle("hidden", !md || !isMarkdownPath(md.path));`, "the button follows the file being read"},
		{"files.js", `$("md-btn").addEventListener("click", openRenderedDiff);`, "the button opens the view"},
		{"palette.js", `{ label: "rendered markdown", detail: "M", run: () => openRenderedDiff() },`, "the command palette"},
		{"palette.js", `{ label: "rendered markdown (M)", act: () => openRenderedDiff() },`, "the ☰ menu"},
		{"mddiff.js", `key: "M · rendered markdown",`, "the ? help"},
		{"mddiff.js", `pushLayer("mdd", $("mdd"), { onKey,`, "a layer: it owns the keys while open"},
		{"mddiff.js", `if (e.key === "Escape") return false;`, "esc is left to the stack, which closes the view"},
		{"mddiff.js", `doc.render(); // a kept query follows the repaint`, "a repaint re-finds a kept search"},
		{"mddiff.js", `if (mine !== gen || !still()) return; // another open, or the reader moved on`, "a late answer never opens over a newer view or another diff"},
		{"files.js", `return !!now && now.diff === src.diff;`, "still(): the diff on screen is the one that was sent"},
		{"files.js", `const path = diffPathOf(d);`, "the path is the diff's own, never a list cursor's"},
		{"files.js", `if (shown.startsWith("loading")) return ctxPath ? { path: ctxPath, diff: null } : null;`, "a file still loading is refused, not shown as the previous file"},
		{"style.css", `#mdd-box.sel-l:not(.single) #mdd-body .mdd-cell.r, #mdd-box.sel-r:not(.single) #mdd-body .mdd-cell.l { user-select: none; }`, "two columns select one column; one column selects across a change"},
		{"index.html", `id="mdd-close"`, "a pointer-only reader can leave"},
		{"index.html", `id="mdd-layout"`, "tab has a button"},
		{"index.html", `id="mdd-marks"`, "m has a button"},
		{"index.html", `id="mdd-fold"`, "f has a button"},
		{"index.html", `id="mdd-prev"`, "the change step has buttons"},
		{"uistate.js", "    md_single: false,\n    md_marks: false,\n    md_partial: false,\n", "the PUT replaces the record: every field is in saveUI's base"},
		{"style.css", `#md-btn.hidden, #mdd.hidden, #mdd-search.hidden, #mdd-truncated.hidden { display: none; }`, "there is no global .hidden rule"},
		{"style.css", `#prdetails .tk-kw, #mdd-body .tk-kw`, "token colours are selector-scoped: the view joins the list"},
		{"style.css", `#mdd-body table.mdd-trow { width: 100%; table-layout: fixed; }`, "separately painted table rows line up"},
		{"markdown.js", `case "mark": out += ` + "`<mark class=\"md-mark\">${kids()}</mark>`", "the changed text's node"},
	}
	for _, c := range checks {
		if !strings.Contains(read(c.file), c.want) {
			t.Errorf("%s: missing %q — %s", c.file, c.want, c.why)
		}
	}
}
