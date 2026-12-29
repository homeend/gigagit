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
		{"files.js", `$("md-btn").classList.toggle("hidden", !md || !renderedKind(md.path));`, "the button follows the file being read"},
		{"files.js", `$("md-btn").addEventListener("click", openRenderedDiff);`, "the button opens the view"},
		{"palette.js", `{ label: "rendered view", detail: "M", run: () => openRenderedDiff() },`, "the command palette"},
		{"palette.js", `{ label: "rendered view (M)", act: () => openRenderedDiff() },`, "the ☰ menu"},
		{"mddiff.js", `key: "M · rendered view",`, "the ? help"},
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
		{"uistate.js", "    md_single: false,\n    md_plain: false,\n    md_partial: false,\n", "the PUT replaces the record: every field is in saveUI's base"},
		{"mddiff.js", `case "h": return take(toggleMarks);`, "h, not m: M opens and leaves the view"},
		{"mddiff.js", `case "N": return take(() => stepFile(1));`, "N / P step files in every mode: the page's own P (push) must never see the key"},
		{"files.js", "openMdDiff({ ...src, step: stepRendered }", "the diff's view walks the file list"},
		{"keys.js", "if (renderedStepPending()) return;\n    inCursorRepo(state.health && state.health.push_follows_cursor, doPush);", "a second P typed while the view steps never pushes"},
		{"files.js", `f.section !== "conflicts"`, "a conflicted row opens the resolver: the step passes it over"},
		{"files.js", "openMdDiff({ ...src, auto: true, step: stepRendered }", "and so does the view the setting opened"},
		{"viewer.js", "line: st.cur.line || 1, step }", "an overview split's stacked files step too"},
		{"mddiff.js", "marks: !ui.md_plain,", "two columns mark the changes unless the user switched that off"},
		{"style.css", `#md-btn.hidden, #mdd.hidden, #mdd-search.hidden, #mdd-truncated.hidden { display: none; }`, "there is no global .hidden rule"},
		{"style.css", `#prdetails .tk-kw, #mdd-body .tk-kw`, "token colours are selector-scoped: the view joins the list"},
		{"style.css", `#mdd-body table.mdd-trow { width: 100%; table-layout: fixed; }`, "separately painted table rows line up"},
		{"mddiff.js", `case ":": return take(() => openGotoLine(gotoLine, { cols: true }));`, "go to line is the shared prompt"},
		{"mddiff.js", `if (!view || !fresh()) return;`, "a write and a landing first check the diff under the view is still the one rendered"},
		{"mddiff.js", `if (!l.diff || l.path !== view.path || !l.ctx || l.ctx.path !== view.path || !view.host.armed(l.ctx)) return null;`, "notes are another file's the moment the pane under the view is: none shown, none written"},
		{"mddiff.js", `if (cur.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_PRECEDING) pick = el; // the last thread ABOVE the cursor`, "E / R / z with no thread on the cursor's unit: the nearest ABOVE, never one below"},
		{"mddiff.js", `view.loading = diff;`, "a newer diff is not the rendered one until its answer lands"},
		{"mddiff.js", `if (view.loading) {`, "no write while the newer text is being read"},
		{"mddiff.js", `Object.assign(view, { loading: null, failed: diff, gone: true });`, "a diff that could not be rendered never passes for the rendered one"},
		{"files.js", `const was = rangeRows(diff.rows, at.side, 1, at.no).block;`, "the guard compares every line down to the note's, not its text alone"},
		{"mddiff.js", `document.addEventListener("gg:diffpaint", () => {`, "the view follows the pane under it (a note write, a CLI note, a refreshed diff)"},
		{"mddiff.js", `document.addEventListener("gg:operr", (e) => {`, "a refusal on the covered op line is said in the view"},
		{"mddiff.js", `if (was || noteSig(notesNow()) !== view.sig) paint(false);`, "nothing changed: no repaint (it would drop a selection)"},
		{"files.js", `queueMicrotask(() => document.dispatchEvent(new Event("gg:diffpaint")));`, "the single diff says when it painted"},
		{"stackview.js", `queueMicrotask(() => document.dispatchEvent(new Event("gg:diffpaint")));`, "so does a stack's file"},
		{"ops.js", `if (text && isErr) document.dispatchEvent(new CustomEvent("gg:operr", { detail: text }));`, "failures are announced for a covering layer"},
		{"files.js", `}, mdNoteHost);`, "the view is handed the diff pane's own note code"},
		{"files.js", `if (!(await noteLinesStill(ctx, diff, at))) {`, "a working-tree note is refused when its lines no longer read as the diff shows them"},
		{"files.js", `if (state.stack) rerenderDiffKeepingPlace(true); // every loaded file of the stack`, "a: the agent layer toggles in a stack too"},
		{"index.html", `<span id="mdd-line"`, "the header names the cursor's source lines"},
		{"style.css", `#mdd-body .mdd-note.collapsed .notebox { padding: 8px 12px 2px; }`, "the fold rules are table.diff-scoped: the view has its own"},
		{"markdown.js", `case "mark": out += ` + "`<mark class=\"md-mark\">${kids()}</mark>`", "the changed text's node"},
	}
	for _, c := range checks {
		if !strings.Contains(read(c.file), c.want) {
			t.Errorf("%s: missing %q — %s", c.file, c.want, c.why)
		}
	}
}

// Where a thread sits and where a line lands are pure: run against the
// server's own units, whose l / e the page maps back to file lines.
func TestMdUnitsNotesJS(t *testing.T) {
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
	// line: 1 title, 3-4 para (two lines), 6 code fence, 7-8 code, 9 fence,
	// 11 table head, 12 delimiter, 13 row, 15.. p1–p9, last.
	lines := []string{
		"# Title", "", "first line", "second line", "",
		"```go", "x := 1", "y := 2", "```", "",
		"| a | b |", "|---|---|", "| 1 | 2 |", "",
		"p1", "", "p2", "", "p3", "", "p4", "", "p5", "", "p6", "", "p7", "", "p8", "", "p9", "", "the end",
	}
	old := strings.Join(lines, "\n")
	new := strings.Replace(strings.Replace(old, "second line", "second LINE", 1), "the end", "the END", 1)
	res, _ := json.Marshal(mddiff.Compare(old, new))
	if err := os.WriteFile(filepath.Join(dir, "res.json"), res, 0o644); err != nil {
		t.Fatal(err)
	}
	const runner = `
import { readFileSync } from "node:fs";
import { planRows, lineMaps, unitSpan, anchorLine, placeNotes, rowForLine } from "./mdunits.js";
const res = JSON.parse(readFileSync(new URL("./res.json", import.meta.url)));
const N = 33;
// the diff's rows: every line on both sides, the file's lines shifted by 100
// on the new side (a diff's numbers are not the sent text's)
const rows = Array.from({ length: N }, (_, i) => ({ left_no: i + 1, right_no: i + 101 }));
const maps = lineMaps(rows);
const note = (id, side, line, extra) => Object.assign({ id, side, line }, extra || {});
const notes = [
  note("para", "new", 104), note("paraFirst", "new", 103), note("blank", "new", 105), note("fence", "new", 109),
  note("code", "new", 108), note("delim", "new", 112), note("old", "old", 4), note("file", "new", 0, { file_level: true }),
  note("hidden", "new", 123), note("past", "new", 999), note("top", "old", 0),
];
const place = placeNotes(res, maps, notes);
const where = (id) => {
  for (const side of ["old", "new"]) for (const [no, list] of place[side]) if (list.some((n) => n.id === id)) return side + ":" + JSON.stringify(unitSpan(res[side][no - 1], maps[side]));
  return place.file.some((n) => n.id === id) ? "file" : "LOST";
};
const count = (plan) => plan.reduce((s, e) => s + (e.kind !== "notes" ? 0 : e.list ? e.list.length : e.l.length + e.r.length), 0);
const shape = (plan) => plan.map((e) => e.kind === "fold" ? "F" + e.n + (e.notes ? "◆" + e.notes : "") : e.kind === "notes" ? "N" + (e.file ? "f" : e.list ? e.list.map((n) => n.id).join("+") : "[" + e.l.map((n) => n.id) + "|" + e.r.map((n) => n.id) + "]") : e.kind[0]).join(" ");
const land = (side, line) => { const r = rowForLine(res, maps, side, line); return r ? [r.row, r.past, r.last, JSON.stringify(unitSpan(res[side][r.no - 1], maps[side]))].join(",") : "null"; };
console.log(JSON.stringify({
  where: Object.fromEntries(notes.map((n) => [n.id, where(n.id)])),
  counts: [count(planRows(res, { place })), count(planRows(res, { single: true, place })), count(planRows(res, { partial: true, open: true, place }))],
  two: shape(planRows(res, { place })),
  one: shape(planRows(res, { single: true, place })),
  partial: shape(planRows(res, { partial: true, place })),
  none: shape(planRows(res, {})).includes("N"),
  land: [land("new", 104), land("new", 105), land("new", 106), land("new", 112), land("new", 133), land("new", 500), land("old", 3), land("new", 1)],
  anchor: [anchorLine(res.new[1], maps.new), anchorLine(res.new[2], maps.new), anchorLine({ k: "p" }, maps.new), anchorLine(null, null)],
  junk: [JSON.stringify(lineMaps(null)), rowForLine(null, null, "new", 1), placeNotes(null, null, [null, 3, { id: "x" }]).file.length],
}));
`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, raw)
	}
	var got struct {
		Where   map[string]string
		Counts  []int
		Two     string
		One     string
		Partial string
		None    bool
		Land    []string
		Anchor  []int
		Junk    []any
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	para, code2, head := `new:{"first":103,"last":104}`, `new:{"first":108,"last":108}`, `new:{"first":111,"last":111}`
	want := map[string]string{
		"para": para, "paraFirst": para, // anywhere in the block: under the block
		"blank":  para,                           // a line that renders nothing: the unit before
		"fence":  code2,                          // the closing fence: the last code line
		"code":   code2,                          // a code line is its own unit
		"delim":  head,                           // the delimiter row: the header row before it
		"old":    `old:{"first":3,"last":4}`,     // its own side's numbers
		"file":   "file",                         // a whole-file thread leads
		"hidden": `new:{"first":123,"last":123}`, // p5, under a fold in changes-only
		"past":   `new:{"first":133,"last":133}`, // past the end: the last unit
		"top":    "file",                         // no line at all
	}
	for id, w := range want {
		if got.Where[id] != w {
			t.Errorf("thread %q sits at %s, want %s", id, got.Where[id], w)
		}
	}
	for i, c := range got.Counts {
		if c != len(want) {
			t.Errorf("layout %d shows %d threads, want each of the %d exactly once", i, c, len(want))
		}
	}
	if w := "Nf p p N[old|para,paraFirst,blank] p p N[|fence,code] p N[|delim] p p p p p p N[|hidden] p p p p p N[|past]"; got.Two != w {
		t.Errorf("two columns = %q\nwant         %q", got.Two, w)
	}
	if w := "Nf s d Nold a Npara+paraFirst+blank s s Nfence+code s Ndelim s s s s s s Nhidden s s s s d a Npast"; got.One != w {
		t.Errorf("one column = %q\nwant        %q", got.One, w)
	}
	// rows: 0 title, 1 para, 2-3 code, 4-5 table, 6–14 p1–p9, 15 the end
	if w := "Nf p p N[old|para,paraFirst,blank] p p N[|fence,code] p N[|delim] F7◆1 p p p p N[|past]"; got.Partial != w {
		t.Errorf("changes only = %q\nwant          %q", got.Partial, w)
	}
	if got.None {
		t.Error("no placement given: no note entries")
	}
	wantLand := []string{
		`1,false,133,{"first":103,"last":104}`, // inside the paragraph
		`2,false,133,{"first":107,"last":107}`, // a blank line: the next unit
		`2,false,133,{"first":107,"last":107}`, // the opening fence: the first code line
		`5,false,133,{"first":113,"last":113}`, // the delimiter row: the row after
		`15,false,133,{"first":133,"last":133}`,
		`15,true,133,{"first":133,"last":133}`, // past the end: the last row, said so
		`1,false,33,{"first":3,"last":4}`,
		`0,false,133,{"first":101,"last":101}`, // before the first line of this diff
	}
	if strings.Join(got.Land, " ") != strings.Join(wantLand, " ") {
		t.Errorf("landings = %q\nwant       %q", got.Land, wantLand)
	}
	if len(got.Anchor) != 4 || got.Anchor[0] != 104 || got.Anchor[1] != 107 || got.Anchor[2] != 0 || got.Anchor[3] != 0 {
		t.Errorf("anchors = %v, want a paragraph's last line, a code line's own, 0 for none", got.Anchor)
	}
	if len(got.Junk) != 3 || got.Junk[0] != `{"old":[],"new":[]}` || got.Junk[1] != nil || got.Junk[2] != float64(1) {
		t.Errorf("junk input = %v", got.Junk)
	}
}

// The page decides which files get the rendered button and what kind it
// sends; the server and the TUI ask mddiff.KindOf. One rule, held here.
func TestRenderedKindIsTheServersRule(t *testing.T) {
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
	paths := []string{"README.md", "a/B.MARKDOWN", "x.mdown", "x.mdx", "index.html", "A.HTM", "d/page.xhtml", "a.html.tmpl", "html", "a.go", "dir.html/x.txt", "", "flow.mmd", "A.MERMAID", "s/seq.puml", "x.plantuml", "x.pu", "x.pum", "mmd"}
	html := mddiff.CompareAs(mddiff.HTML, "",
		"<h1>T</h1><p>a <a href=\"/local\">link</a> <a href=\"https://x.example/\">far</a> <img src=\"https://x.example/i.png\" alt=\"pic\"></p>"+
			"<table><tr><td>a</td><td>&lt;script&gt;</td></tr></table><pre>x &lt; y</pre>")
	in, _ := json.Marshal(map[string]any{"paths": paths, "res": html})
	if err := os.WriteFile(filepath.Join(dir, "in.json"), in, 0o644); err != nil {
		t.Fatal(err)
	}
	const runner = `
import { readFileSync } from "node:fs";
import { renderedKind, unitHTML } from "./mdunits.js";
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const inp = JSON.parse(readFileSync(new URL("./in.json", import.meta.url)));
console.log(JSON.stringify({ kinds: inp.paths.map(renderedKind).concat([renderedKind(null)]), html: inp.res.new.map((u) => unitHTML(u, esc)) }));
`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, raw)
	}
	var got struct {
		Kinds []string
		Html  []string `json:"html"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	for i, p := range paths {
		if want := string(mddiff.KindOf(p)); got.Kinds[i] != want {
			t.Errorf("renderedKind(%q) = %q, the server says %q", p, got.Kinds[i], want)
		}
	}
	if got.Kinds[len(paths)] != "" {
		t.Errorf("renderedKind(null) = %q", got.Kinds[len(paths)])
	}
	// An HTML file's units are painted by the markdown painter: a table with
	// no header row is cells, a local link is its text, nothing is fetched.
	page := strings.Join(got.Html, "\n")
	for _, want := range []string{"<td>a</td>", "&lt;script&gt;", `href="https://x.example/"`, "[image: pic]", "x &lt; y"} {
		if !strings.Contains(page, want) {
			t.Errorf("the painted page lacks %q:\n%s", want, page)
		}
	}
	for _, bad := range []string{"<th>", "<img", "<script", `href="/local"`} {
		if strings.Contains(page, bad) {
			t.Errorf("the painted page holds %q:\n%s", bad, page)
		}
	}
}
