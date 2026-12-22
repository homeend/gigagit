package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/branchfilter"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/promptstate"
	"github.com/homeend/gigagit/internal/workspace"
)

// Branch filters in a workspace are PER REPOSITORY (user ruling
// 2026-12-23): alt+N acts on the repository under the cursor, each heading
// carries its own mark, and the cursor never leaves its repository.

// wsSlotModel is wsFilterModel with slot 1 = hide "e…" names, compiled for
// both members and off in both.
//
//	0 heading A, 1 main, 2 alpha, 3 feat-one, 4 beta, 5 gamma, 6 delta, 7 eps,
//	8 heading B, 9 main, 10 feat-two, 11 zeta
func wsSlotModel(t *testing.T, regex string) (Model, *repoView) {
	t.Helper()
	m := wsFilterModel(t)
	m.promptStore = nil // the store is not under test; no writes
	b := m.ws.members[1]
	rules, _ := branchfilter.CompileAll([]branchfilter.Slot{{Slot: 1, Name: "r", Mode: branchfilter.ModeHide, Regex: regex}})
	m.branchFilters, m.bfCfgApplied, m.bfSlotsLoaded = rules, true, true
	b.branchFilters, b.bfCfgApplied, b.bfSlotsLoaded = rules, true, true
	return m, b
}

func cursorName(m Model) (int, string) {
	s := m.sel[panelBranches]
	member, _, _, _ := m.cursorRowMember(panelBranches)
	return member, m.listFor(panelBranches).Name(s)
}

// A filter that hides rows above the cursor leaves the cursor on its branch.
func TestWorkspaceBranchFilterKeepsCursorRow(t *testing.T) {
	t.Parallel()
	m, _ := wsSlotModel(t, "^(alpha|beta)$")
	m.sel[panelBranches] = 7 // eps
	m = m.toggleBranchFilter(1)
	if mi, n := cursorName(m); mi != 0 || n != "eps" {
		t.Fatalf("cursor on member %d %q, want 0 eps", mi, n)
	}
	m = m.toggleBranchFilter(1)
	if mi, n := cursorName(m); mi != 0 || n != "eps" {
		t.Fatalf("after off: cursor on member %d %q, want 0 eps", mi, n)
	}
}

// A filter that hides the cursor's own branch, and every row below it in its
// group, moves the cursor UP within the group — never into the next
// repository, where the next alt+N would act.
func TestWorkspaceBranchFilterCursorStaysInItsRepository(t *testing.T) {
	t.Parallel()
	m, _ := wsSlotModel(t, "^(beta|gamma|delta|eps)$")
	m.sel[panelBranches] = 6 // delta
	m = m.toggleBranchFilter(1)
	if mi, n := cursorName(m); mi != 0 || n != "feat-one" {
		t.Fatalf("cursor on member %d %q, want 0 feat-one", mi, n)
	}
}

// Everything in the group hidden: the cursor rests on its own heading.
func TestWorkspaceBranchFilterEmptyGroupKeepsHeading(t *testing.T) {
	t.Parallel()
	m, _ := wsSlotModel(t, ".")
	for i := range m.branches {
		m.branches[i].IsHead = false
	}
	m.branches[0].Name = "trunk" // no checked-out row is exempt
	m.worktrees = nil
	m.sel[panelBranches] = 5
	m = m.toggleBranchFilter(1)
	member, heading, _, ok := m.cursorRowMember(panelBranches)
	if !ok || !heading || member != 0 {
		t.Fatalf("cursor member %d heading %v, want A's heading", member, heading)
	}
}

// Each heading shows its own repository's filter; the tab title shows none.
func TestWorkspaceHeadingsCarryTheirOwnFilterMark(t *testing.T) {
	t.Parallel()
	m, b := wsSlotModel(t, "^eps$")
	b.branchFilterSlot[panelBranches] = 1
	if got := m.panelLabel(panelBranches, "Branches"); strings.Contains(got, branchFilterGlyph) {
		t.Fatalf("title %q speaks for one repository", got)
	}
	_, rows, _ := m.groupedBranchEntries()
	var heads []string
	for _, r := range rows {
		if strings.HasPrefix(r, "[") {
			heads = append(heads, r)
		}
	}
	if len(heads) != 2 || strings.Contains(heads[0], branchFilterGlyph) || !strings.HasSuffix(heads[1], " "+branchFilterGlyph+"1 r") {
		t.Fatalf("headings = %q", heads)
	}
	m = m.toggleBranchFilter(1)
	_, rows, _ = m.groupedBranchEntries()
	if !strings.HasSuffix(rows[0], " "+branchFilterGlyph+"1 r · 1 hidden") {
		t.Fatalf("A's heading = %q", rows[0])
	}
	_, wt, _ := m.groupedWorktreeEntries()
	if strings.Contains(strings.Join(wt, "\n"), branchFilterGlyph) {
		t.Fatalf("the Worktrees headings show a branch filter: %q", wt)
	}
}

// memberWithRememberedSlot opens a workspace whose member B has a rule in
// slot 1 and remembers it as active; the member loads have not landed yet
// when settle is false.
func memberWithRememberedSlot(t *testing.T, settle bool) (Model, *repoView) {
	t.Helper()
	m := loadedModel(t)
	m.width, m.height = 160, 50
	if m.promptStore == nil {
		t.Skip("no prompt store")
	}
	second := secondRepo(t)
	if err := os.WriteFile(memberConfigPath(second), []byte("[[branches.filter]]\nslot = 1\nname = \"r\"\nprefix = \"zz\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nm, cmd := m.openWorkspace(workspace.Entry{Name: "shop", Repos: []string{m.homeRepo().mainPath, second}})
	b := nm.ws.members[1]
	common := memberLoadCmd(b)().(memberLoadedMsg).common
	if err := nm.promptStore.SetBranchFilterSlot(common, promptstate.BranchFilterListBranches, 1); err != nil {
		t.Fatal(err)
	}
	if settle {
		nm = settleWorkspace(t, nm, cmd)
	}
	return nm, b
}

// A repository nobody visited yet applies the filter it remembers.
func TestSleepingMemberAppliesRememberedFilter(t *testing.T) {
	m, b := memberWithRememberedSlot(t, true)
	if got := b.branchFilterSlot[panelBranches]; got != 1 {
		t.Fatalf("B's slot = %d, want the remembered 1", got)
	}
	if c := m.asMember(1).activeBranchFilter(panelBranches); c == nil || c.Name != "r" {
		t.Fatalf("B's active filter = %+v", c)
	}
}

// Visited before its first load landed, it still ends with that filter.
func TestMemberVisitedBeforeItsLoadAppliesRememberedFilter(t *testing.T) {
	m, b := memberWithRememberedSlot(t, false)
	load := memberLoadCmd(b)()
	m, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatalf("switch refused: %s", m.statusMsg)
	}
	nm, _ := m.Update(nil) // the tail's first-visit reads
	m = nm.(Model)
	hm, _ := m.Update(m.repoHealthCmd(m.noticeGen)())
	m = hm.(Model)
	lm, _ := m.Update(load)
	m = lm.(Model)
	closeWatchersOnExit(t, m)
	if got := m.branchFilterSlot[panelBranches]; got != 1 {
		t.Fatalf("slot = %d, want the remembered 1", got)
	}
}

// alt+N before the rules are read is refused, never "slot 0" switched on.
func TestAltDigitBeforeRulesAreReadIsRefused(t *testing.T) {
	t.Parallel()
	m, _ := wsSlotModel(t, "^eps$")
	m.branchFilters, m.bfCfgApplied, m.bfSlotsLoaded = [branchfilter.MaxSlots]branchfilter.Compiled{}, false, false
	m = m.toggleBranchFilter(1)
	if m.branchFilterSlot[panelBranches] != 0 || !strings.Contains(m.statusMsg, "still loading") {
		t.Fatalf("slot %d status %q", m.branchFilterSlot[panelBranches], m.statusMsg)
	}
}

// A sleeping member's re-read keeps its slot and re-judges its new rows.
func TestSleepingMemberReloadKeepsItsFilter(t *testing.T) {
	m, b := memberWithRememberedSlot(t, true)
	msg := memberLoadCmd(b)().(memberLoadedMsg)
	msg.branches = append([]model.Branch{{Name: "zz-old"}}, msg.branches...)
	nm, _ := m.Update(msg)
	m = nm.(Model)
	if _, _, n := m.asMember(1).branchFilterHidden(panelBranches); n != 1 {
		t.Fatalf("hidden = %d, want 1", n)
	}
}

// A filter changed on the web page while the terminal was blocked shows once
// the terminal is active again, in every repository.
func TestFilterChangedOnThePageIsReadBack(t *testing.T) {
	m, b := memberWithRememberedSlot(t, true)
	if err := m.promptStore.SetBranchFilterSlot(b.commonDir, promptstate.BranchFilterListBranches, 0); err != nil {
		t.Fatal(err)
	}
	m.webActive = true
	m, _ = m.activateTUI()
	if got := b.branchFilterSlot[panelBranches]; got != 0 {
		t.Fatalf("B's slot = %d, want 0", got)
	}
	_ = m
}

// A rule written to the global config reaches the repositories not on screen.
func TestGlobalFilterWriteReachesSleepingMembers(t *testing.T) {
	m, b := memberWithRememberedSlot(t, true)
	if err := os.WriteFile(memberConfigPath(b.mainPath), []byte("[[branches.filter]]\nslot = 1\nname = \"new\"\nprefix = \"yy\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = m.reloadConfigAfterBranchFilterWrite()
	if c := m.asMember(1).activeBranchFilter(panelBranches); c == nil || c.Name != "new" {
		t.Fatalf("B's filter = %+v", c)
	}
}

// A member left before its first load landed is read again once asleep.
func TestMemberLeftBeforeItsLoadIsReadAgain(t *testing.T) {
	m, b := memberWithRememberedSlot(t, false)
	m, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatalf("switch refused: %s", m.statusMsg)
	}
	nm, _ := m.Update(nil)
	m = nm.(Model)
	m, ok = m.switchRepo(m.ws.members[0], "", true)
	if !ok {
		t.Fatalf("switch back refused: %s", m.statusMsg)
	}
	nm, cmd := m.Update(nil)
	m = settleWorkspace(t, nm.(Model), cmd)
	if got := b.branchFilterSlot[panelBranches]; got != 1 {
		t.Fatalf("B's slot = %d, want the remembered 1", got)
	}
}

// A first visit with no load in flight (a revived member) reads the config.
func TestFirstVisitReadsAnUnreadMember(t *testing.T) {
	m, b := memberWithRememberedSlot(t, false)
	m, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatalf("switch refused: %s", m.statusMsg)
	}
	nm, cmd := m.Update(nil) // the open's own load is never delivered
	m = settleWorkspace(t, nm.(Model), cmd)
	if got := m.branchFilterSlot[panelBranches]; got != 1 {
		t.Fatalf("slot = %d, want the remembered 1", got)
	}
}

// A rule made AND switched on in the page shows in the terminal after.
func TestRuleMadeOnThePageIsReadBackWithItsSlot(t *testing.T) {
	m, b := memberWithRememberedSlot(t, true)
	if err := os.WriteFile(memberConfigPath(b.mainPath), []byte("[[branches.filter]]\nslot = 3\nname = \"new\"\nprefix = \"yy\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.promptStore.SetBranchFilterSlot(b.commonDir, promptstate.BranchFilterListBranches, 3); err != nil {
		t.Fatal(err)
	}
	m.webActive = true
	m, _ = m.activateTUI()
	if c := m.asMember(1).activeBranchFilter(panelBranches); c == nil || c.Name != "new" {
		t.Fatalf("B's filter = %+v", c)
	}
}

// A refresh that hides the cursor's branch (no longer checked out) keeps the
// cursor in its repository.
func TestRefreshHidingCursorBranchStaysInRepository(t *testing.T) {
	t.Parallel()
	m, _ := wsSlotModel(t, "^eps$")
	m.branches[6].IsHead = true // eps: exempt while checked out
	m.branchFilterSlot[panelBranches] = 1
	m.sel[panelBranches] = 7
	if mi, n := cursorName(m); mi != 0 || n != "eps" {
		t.Fatalf("fixture: member %d %q", mi, n)
	}
	key, anchor := m.panelSelKey(panelBranches), m.rowAnchor(panelBranches)
	bs := append([]model.Branch(nil), m.branches...)
	bs[6].IsHead = false
	m.branches = bs
	m.bfMemo.invalidate()
	m = m.restoreBranchSel(key, anchor)
	if mi, n := cursorName(m); mi != 0 || n != "delta" {
		t.Fatalf("cursor on member %d %q, want 0 delta", mi, n)
	}
}

// Editing a rule in Settings so it hides more keeps the cursor's repository.
func TestRuleEditKeepsCursorInItsRepository(t *testing.T) {
	m, _ := memberWithRememberedSlot(t, true)
	home := memberConfigPath(m.homeRepo().mainPath)
	m.branches = []model.Branch{{Name: "main", IsHead: true}, {Name: "a1"}, {Name: "a2"}, {Name: "a3"}}
	m.worktrees = nil
	m.sortModes[panelBranches] = sortDefault
	m.focus = panelBranches
	m.sel[panelBranches] = 4 // a3, the last row of the first group
	m.branchFilterSlot[panelBranches], m.bfSlotsLoaded = 1, true
	if err := os.WriteFile(home, []byte("[[branches.filter]]\nslot = 1\nname = \"n\"\nprefix = \"a\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = m.reloadConfigAfterBranchFilterWrite()
	if mi, n := cursorName(m); mi != 0 || n != "main" {
		t.Fatalf("cursor on member %d %q, want 0 main", mi, n)
	}
}
