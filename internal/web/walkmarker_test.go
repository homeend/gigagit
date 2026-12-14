package web

import (
	"strings"
	"testing"
)

// The landing mark (the TUI's Branches cursor after a walk): a Branches
// sub-row open lands on its session, another open clears a mark naming a
// different session, and a worktree's landing row is its checked-out branch.
func TestWalkLandingJS(t *testing.T) {
	t.Parallel()
	var mod strings.Builder
	for _, fn := range []string{"pathKey", "landingAfterOpen", "heldBranch", "worktreeBranch"} {
		mod.WriteString(jsFunc(t, "walk.js", fn) + "\n")
	}
	src := mod.String() + `
const wts = [{path: "/r", branch: "main"}, {path: "/r/wt-a", branch: "wta"}, {path: "/r/wt-b", branch: "", detached: true}];
console.log(JSON.stringify([
  landingAfterOpen(null, "s1", true),           // a Branches sub-row: the mark lands on it
  landingAfterOpen({sid: "s2"}, "s1", true),
  landingAfterOpen({sid: "s2"}, "s1", false),   // another open: a mark naming another session goes
  landingAfterOpen({sid: "s1"}, "s1", false),   // …one naming this session stays
  landingAfterOpen({branch: "wta"}, "s1", false), // a branch mark stays (the TUI cursor does)
  landingAfterOpen(null, "s1", false),
  worktreeBranch(wts, "/r/wt-a/"),              // a spelling, not another worktree
  worktreeBranch(wts, "/r/wt-b"),               // detached: no branch row
  worktreeBranch(wts, "/elsewhere"),
  worktreeBranch(null, "/r"),
]));
`
	want := `[{"sid":"s1"},{"sid":"s1"},null,{"sid":"s1"},{"branch":"wta"},null,"wta","","",""]`
	if got := nodeRun(t, src); got != want {
		t.Errorf("landing =\n%s\nwant\n%s", got, want)
	}
}

// landedClass is the row's class from the mark: a session sub-row by id, a
// branch row by name, nothing else.
func TestLandedClassJS(t *testing.T) {
	t.Parallel()
	src := jsFunc(t, "sidebar.js", "landedClass") + `
console.log(JSON.stringify([
  landedClass({sid: "s1"}, "sid", "s1"),
  landedClass({sid: "s1"}, "sid", "s2"),
  landedClass({sid: "s1"}, "branch", "s1"),
  landedClass({branch: "wta"}, "branch", "wta"),
  landedClass({branch: "wta"}, "sid", "wta"),
  landedClass(null, "branch", "wta"),
  landedClass({branch: ""}, "branch", ""),
]));
`
	want := `[" landed","",""," landed","","",""]`
	if got := nodeRun(t, src); got != want {
		t.Errorf("landedClass =\n%s\nwant\n%s", got, want)
	}
}

// The mark is state, painted by renderBranches (so a repaint keeps it), with
// its own rule; a landing reveals the row.
func TestWalkLandingPainted(t *testing.T) {
	t.Parallel()
	core := readStaticSrc(t, "core.js")
	side := readStaticSrc(t, "sidebar.js")
	css := readStaticSrc(t, "style.css")
	for _, pin := range []struct{ src, want, why string }{
		{core, "landing: null", "state.landing starts empty"},
		{side, `landedClass(state.landing, "branch", b.name)`, "a branch row is painted from the mark"},
		{side, `landedClass(state.landing, "sid", r.id)`, "a session sub-row is painted from the mark"},
		{side, "function land(", "land sets the mark"},
		{side, `if (isCollapsed("branches")) toggleSection("branches")`, "a landing unfolds the branches section"},
		{side, `scrollIntoView({ block: "nearest" })`, "a landing scrolls its row into view"},
		{side, "clearLandingUnless(", "a click on another Branches row clears the mark"},
		{css, "#branches-list li.landed", "the mark has its own rule"},
	} {
		if !strings.Contains(pin.src, pin.want) {
			t.Errorf("%s: missing %q", pin.why, pin.want)
		}
	}
	if !strings.Contains(side, "land,") && !strings.Contains(side, " land ") {
		t.Errorf("sidebar.js must export land")
	}
}

// The walks set the mark as the TUI's selectSessionRow / selectWorktreeBranch
// do; a Branches sub-row open lands there; any other open goes through
// landingAfterOpen.
func TestWalkLandingWired(t *testing.T) {
	t.Parallel()
	con := readStaticSrc(t, "console.js")
	side := readStaticSrc(t, "sidebar.js")
	for _, pin := range []struct{ src, want, why string }{
		{con, `land({ sid: id })`, "a walk's session stop lands on its sub-row"},
		{con, "landWorktree(dir)", "alt+q's page stop lands on the worktree's branch"},
		{con, "landWorktree(switchingWorktree())", "alt+w that does not move lands on the viewed worktree's branch"},
		{con, "land(worktreeLanding(allWorktreeRows(), path))", "a worktree's landing row is its checked-out branch, or its own row when detached"},
		{con, "landingAfterOpen(state.landing, id, !!opts.fromBranches)", "every open goes through landingAfterOpen"},
		{side, `openConsole(li.dataset.sid, { fromBranches: true })`, "a Branches sub-row click lands there"},
		{side, `const fromBranches = !!li.closest("#branches-list");`, "Open session reads the list when the menu opens (a repaint detaches li)"},
		{side, "landGen++", "every landing bumps the generation"},
		{con, "ok && gen === landingGen() && landWorktree(r.path)", "a late alt+w landing yields to a newer one"},
		{con, "gen === landingGen()) land(mark, false)", "a console's open yields to a walk that landed meanwhile"},
	} {
		if !strings.Contains(pin.src, pin.want) {
			t.Errorf("%s: missing %q", pin.why, pin.want)
		}
	}
}

// A worktree on a detached HEAD has a Branches row of its own (the TUI's
// detached row): which worktrees get one, what the row says, and where a
// worktree's landing goes — its branch row, else its own row.
func TestDetachedWorktreeRowJS(t *testing.T) {
	t.Parallel()
	var mod strings.Builder
	for _, fn := range []string{"pathKey", "wtBase", "heldBranch", "detachedWorktrees", "detachedLabel", "worktreeLanding"} {
		mod.WriteString(jsFunc(t, "walk.js", fn) + "\n")
	}
	src := mod.String() + `
const wts = [
  {path: "/r", branch: "main"},
  {path: "/r/wt-local-providers", branch: "", detached: true, head: "fa4e3f56aa11bb22"},
  {path: "/r/reb", branch: "", detached: true, rebasing: "feat"},
  {path: "/r.git", branch: "", bare: true},
  {path: "/r/nohead", branch: "", detached: true, head: ""},
];
console.log(JSON.stringify([
  detachedWorktrees(wts).map((w) => w.path),
  detachedWorktrees(null),
  detachedLabel(wts[1]),
  detachedLabel(wts[4]),
  worktreeLanding(wts, "/r"),
  worktreeLanding(wts, "/r/wt-local-providers/"), // a spelling of the listed path: the listed one is the key
  worktreeLanding(wts, "/r/reb"),                 // a paused rebase keeps its branch's row
  worktreeLanding(wts, "/r.git"),
  worktreeLanding(wts, "/elsewhere"),
]));
`
	want := `[["/r/wt-local-providers","/r/nohead"],[],"(detached) wt-local-providers  fa4e3f5","(detached) nohead",{"branch":"main"},{"wt":"/r/wt-local-providers"},{"branch":"feat"},null,null]`
	if got := nodeRun(t, src); got != want {
		t.Errorf("detached rows =\n%s\nwant\n%s", got, want)
	}
}

// The walk order follows the Branches list: its detached rows lead, in the
// list's order, before the branches' worktrees.
func TestBranchesWalkOrderDetachedFirstJS(t *testing.T) {
	t.Parallel()
	src := jsFunc(t, "walk.js", "branchesWalkOrder") + `
const rows = [
  { path: "/r", branch: "main" }, { path: "/r/a", branch: "alpha" },
  { path: "/r/d1", branch: "" }, { path: "/r/d2", branch: "" }, { path: "/r/b", branch: "", bare: true },
];
console.log(JSON.stringify([
  branchesWalkOrder(["alpha", "main"], rows, ["/r/d2", "/r/d1"]),
  branchesWalkOrder(["alpha", "main"], rows, ["/r/d1"]),   // d2's row is hidden (a search): it comes last
  branchesWalkOrder(["alpha", "main"], rows, ["/r/b", "/gone"]), // a bare or unlisted path is no stop
  branchesWalkOrder(["alpha", "main"], rows),
]));
`
	want := `[["/r/d2","/r/d1","/r/a","/r"],["/r/d1","/r/a","/r","/r/d2"],["/r/a","/r","/r/d1","/r/d2"],["/r/a","/r","/r/d1","/r/d2"]]`
	if got := nodeRun(t, src); got != want {
		t.Errorf("walk order =\n%s\nwant\n%s", got, want)
	}
}
