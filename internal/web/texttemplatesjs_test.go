package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The decisions of the text-templates overlay, run under node: when the
// add/edit form may be left, what its notice line says, which keys answer the
// delete question, and which row a reload lands on.
const textTemplatesHarness = `
import { ttFormContent, ttLeaveForm, ttFormNotice, ttConfirmKey, ttSelectIndex, ttAnswerLanding, ttVarsText } from "./tt.mjs";
const seed = ttFormContent("Title", "text");
const edited = ttFormContent("Title", "text more");
const rows = [{ id: "z", scope: "global" }, { id: "a", scope: "global" }, { id: "b", scope: "global" }, { id: "a", scope: "repo" }];
console.log(JSON.stringify({
  vars: ttVarsText({ user_labels: ["URL", "who", "constructor"], user_defaults: { URL: "as before" } }),
  untouched: ttLeaveForm(seed, undefined, ttFormContent("Title", "text")),
  first: ttLeaveForm(seed, undefined, edited),
  again: ttLeaveForm(seed, edited, edited),
  editedAfterNotice: ttLeaveForm(seed, edited, ttFormContent("Title 2", "text more")),
  titleCounts: ttLeaveForm(seed, undefined, ttFormContent("Other", "text")),
  noticeBoth: ttFormNotice("not saved: boom", true),
  noticeErr: ttFormNotice("not saved: boom", false),
  noticeOnly: ttFormNotice("", true),
  noticeNone: ttFormNotice("", false),
  keys: ["y", "n", "Escape", "Y", "Enter", "Shift", "Tab", " "].map(ttConfirmKey),
  selRepo: ttSelectIndex(rows, "a", "repo", 2),
  selGlobal: ttSelectIndex(rows, "a", "global", 2),
  selGone: ttSelectIndex(rows, "zz", "repo", 2),
  selClamped: ttSelectIndex(rows.slice(0, 2), "", "", 5),
  selEmpty: ttSelectIndex([], "", "", 3),
  landings: [[true, false], [false, true], [false, false], [true, true]].map(([same, browsing]) => ttAnswerLanding(same, browsing)),
}));
`

func TestTextTemplatesOverlayDecisions(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	names := []string{"ttFormContent", "ttLeaveForm", "ttFormNotice", "ttConfirmKey", "ttSelectIndex", "ttAnswerLanding", "ttVarsText"}
	var mod strings.Builder
	for _, n := range names {
		mod.WriteString(jsFunc(t, "texttemplates.js", n) + "\n")
	}
	mod.WriteString("export { " + strings.Join(names, ", ") + " };\n")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tt.mjs"), []byte(mod.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(textTemplatesHarness), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join(dir, "run.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got struct {
		Vars                                                    string
		Untouched, First, Again, EditedAfterNotice, TitleCounts string
		NoticeBoth, NoticeErr, NoticeOnly, NoticeNone           string
		Keys, Landings                                          []string
		SelRepo, SelGlobal, SelGone, SelClamped, SelEmpty       *int
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &got); err != nil {
		t.Fatalf("not the harness JSON: %v\n%s", err, out)
	}
	if want := "URL (as before) · who · constructor"; got.Vars != want {
		t.Errorf("variables = %q, want %q", got.Vars, want)
	}
	// An untouched form goes at once; a changed one is kept once, and goes
	// the second time unless it was edited in between.
	if got.Untouched != "leave" || got.First != "warn" || got.Again != "leave" || got.EditedAfterNotice != "warn" || got.TitleCounts != "warn" {
		t.Errorf("leave: untouched %q first %q again %q edited-after %q title %q",
			got.Untouched, got.First, got.Again, got.EditedAfterNotice, got.TitleCounts)
	}
	// The notice names no key (esc, the cancel button and a click outside
	// all leave) and never replaces a pending error.
	const note = "unsaved text — leaving again discards it"
	if got.NoticeBoth != "not saved: boom · "+note || got.NoticeErr != "not saved: boom" || got.NoticeOnly != note || got.NoticeNone != "" {
		t.Errorf("notice: both %q err %q only %q none %q", got.NoticeBoth, got.NoticeErr, got.NoticeOnly, got.NoticeNone)
	}
	// Escape never reaches the question's own keys: the overlay's Escape
	// handling backs out of every step before them.
	if want := "delete,cancel,,,,,,"; strings.Join(got.Keys, ",") != want {
		t.Errorf("confirm keys = %q, want %q", strings.Join(got.Keys, ","), want)
	}
	// A late answer (a save, a delete, the list reload after either) acts in
	// the step that asked while it is still open; back at the list it may
	// redraw the list; with ANOTHER step open it touches nothing on screen.
	if want := "step,browse,elsewhere,step"; strings.Join(got.Landings, ",") != want {
		t.Errorf("save landings = %q, want %q", strings.Join(got.Landings, ","), want)
	}
	// The same id may live in both scopes: the scope picks the row.
	for name, c := range map[string]struct {
		got  *int
		want int
	}{"repo": {got.SelRepo, 3}, "global": {got.SelGlobal, 1}, "gone": {got.SelGone, 2}, "clamped": {got.SelClamped, 1}, "empty": {got.SelEmpty, 0}} {
		if c.got == nil || *c.got != c.want {
			t.Errorf("select %s = %v, want %d", name, c.got, c.want)
		}
	}
}

// A switch of the scope alone is not unsaved text (user ruling): the form's
// content is its title and text, and both its exits ask the same guard.
func TestTextTemplatesFormContentIgnoresScope(t *testing.T) {
	t.Parallel()
	if fn := jsFunc(t, "texttemplates.js", "ttFormContent"); strings.Contains(fn, "scope") {
		t.Errorf("ttFormContent reads the scope:\n%s", fn)
	}
	if fn := jsFunc(t, "texttemplates.js", "formContent"); strings.Contains(fn, "scope") || !strings.Contains(fn, "ttFormContent(") {
		t.Errorf("formContent must hand the title and the text to ttFormContent:\n%s", fn)
	}
}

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

// The browse step lays EVERY template's text and variables in one stack, all
// but the selected hidden, and keeps the list's height and the closed search
// row's space: that is what holds the window's height still.
func TestTextTemplatesBrowseKeepsItsHeight(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	src := `
const esc = (s) => s;
const scopeTag = (s) => s;
const list = ["Alpha", "Beta", "Gamma"].map((title) => ({ title, scope: "repo", user_labels: ["v" + title], user_defaults: {}, automatic: [] }));
let filterOpen = false, filterQ = "", sel = 1;
const rows = () => list;
const shownIdx = () => rows().map((_, i) => i).filter((i) => list[i].title.toLowerCase().includes(filterQ));
const current = () => (shownIdx().includes(sel) ? rows()[sel] : null);
` + jsFunc(t, "texttemplates.js", "ttVarsText") + "\n" + jsFunc(t, "texttemplates.js", "browseHTML") + `
const n = (html, s) => html.split(s).length - 1;
const shape = (q, open) => {
  filterQ = q; filterOpen = open;
  const h = browseHTML();
  return [n(h, "<pre"), n(h, "ttoff"), n(h, "Variables: "), n(h, "height: 78px"), n(h, "ttfilter"), n(h, "ttclosed"), n(h, "<button")].join(" ");
};
console.log([shape("", false), shape("", true), shape("bet", true), shape("zz", false)].join("\n"));
`
	f := filepath.Join(t.TempDir(), "run.mjs")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, f).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	// texts, hidden cells, variable lines, list height, search row, its closed
	// form, buttons — with no match every cell is hidden, none is missing.
	want := "3 4 3 1 1 1 4\n3 4 3 1 1 0 4\n3 4 3 1 1 0 4\n3 6 3 1 1 0 4"
	if got := strings.TrimSpace(string(out)); got != want {
		t.Errorf("browse shapes =\n%s\nwant\n%s", got, want)
	}
}
