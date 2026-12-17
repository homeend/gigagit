package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const branchMarksPureStart = "// --- branch marks (pure; guarded against Go) ---"
const branchMarksPureEnd = "// --- end branch marks ---"

// The terminal's rules over the sidebar's marks: ordered, never edited in
// place, space pairs on the second and refuses a third.
func TestBranchMarksRulesJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "branchmarks.js", branchMarksPureStart, branchMarksPureEnd, `
const j = JSON.stringify;
const m = ["b", "a"];
const names = ["a", "b", "c", "d"];
console.log([
  j(toggleBMark(m, "c")), j(toggleBMark(m, "b")), j(m),
  j(pruneBMarks(m, [{ name: "a" }, { name: "z" }])),
  j(marksOnList(m, "/r", "/r", [{ name: "a" }])), j(marksOnList(m, "/r", "/other", [{ name: "a" }, { name: "b" }])), j(marksOnList(m, "/r", "", [{ name: "a" }])),
  j(branchRun(names, "b", "d")), j(branchRun(names, "d", "b")), j(branchRun(names, "gone", "c")), j(branchRun(names, null, "c")),
  j(addBMarks(m, ["a", "c"])),
  j(spaceBMark([], "a")), j(spaceBMark(["b"], "a")), j(spaceBMark(m, "a")), j(spaceBMark(m, "c")), j(spaceBMark(["a", "b", "c"], "c")),
  bmarkHint([]) + "|" + bmarkHint(["a"]) + "|" + bmarkHint(names),
].join("\n"));
`)
	want := strings.Join([]string{
		`["b","a","c"]`, `["a"]`, `["b","a"]`,
		`["a"]`,
		`["a"]`, `[]`, `[]`,
		`["b","c","d"]`, `["d","c","b"]`, `["c"]`, `["c"]`,
		`["b","a","c"]`,
		`{"marks":["a"],"pair":null,"refused":false}`,
		`{"marks":["b","a"],"pair":["b","a"],"refused":false}`,
		`{"marks":["b"],"pair":null,"refused":false}`,
		`{"marks":["b","a"],"pair":null,"refused":true}`,
		`{"marks":["a","b"],"pair":null,"refused":false}`,
		`|◆ marked: a|◆ 4 branches marked`,
	}, "\n")
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}

// With several marked the menu is the marked actions and nothing else.
func TestMarkedMenuJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "branchmarks.js", branchMarksPureStart, branchMarksPureEnd, `
const show = (m) => markedMenu(m).map((r) => r.id + (r.danger ? "!" : "") + " " + r.label).join(" / ");
console.log([show([]), show(["a"]), show(["b", "a"]), show(["a", "b", "c"])].join("\n"));
`)
	want := "\n\ndelete! delete 2 marked branches… / pair merge, rebase, compare b and a… / unmark unmark all branches" +
		"\ndelete! delete 3 marked branches… / unmark unmark all branches"
	if "\n\n"+strings.TrimLeft(out, "\n") != want {
		t.Fatalf("got\n%q\nwant\n%q", out, want)
	}
}

func TestBranchMarksWiring(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("static", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	side, pane, ops := read("sidebar.js"), read("panefocus.js"), read("ops.js")
	if a, p := strings.Count(side, "state.branches = "), strings.Count(side, "takeBranches(b, w);"); a != 1 || p != 2 {
		t.Errorf("%d places set the branch list (want only takeBranches), %d lanes use it", a, p)
	}
	// before one, after another, in the same file
	order := func(file, src, first, then, why string) {
		i := strings.Index(src, first)
		if i < 0 || strings.Index(src[i:], then) < 0 {
			t.Errorf("%s: want %q before %q — %s", file, first, then, why)
		}
	}
	order("ops.js", ops, "if (crossing) state.bmarks = [];", "renderBranches();", "marks belong to the repository left behind")
	press := pane[strings.Index(pane, "function focusFromPointer"):]
	press = press[:strings.Index(press, "\n}\n")]
	order("panefocus.js", press, `pressedFrom = sideIdx >= 0 && sideSectionOf(sideRow()) === "branches" ? sideRow() : null;`, "setSideRow(row);", "shift+click runs from the cursor as the press found it")
	order("panefocus.js", pane, "branchRowKey(e, row)", "SIDE_DEAD.has(e.key)", "space and m reach the marks")
	order("panefocus.js", pane, "branchRowKey(e, row)", `e.key === "Escape"`, "esc unmarks before it leaves the sidebar")
	menu := side[strings.Index(side, `$("branches-list").addEventListener("contextmenu"`):]
	order("sidebar.js", menu, "state.bmarks.length >= 2", "li.dataset.review", "the marked actions show wherever the click lands")
}
