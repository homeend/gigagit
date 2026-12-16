package tui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/model"
)

func pressSpace(t *testing.T, m Model) Model {
	t.Helper()
	return pressType(t, m, tea.KeySpace)
}

func wantMarks(t *testing.T, m Model, want ...string) {
	t.Helper()
	if !slices.Equal(m.branchMarks, want) {
		t.Fatalf("marks = %v, want %v", m.branchMarks, want)
	}
}

func wantPair(t *testing.T, m Model, marked, selected string) {
	t.Helper()
	pp := layerOf[*pairOpPopup](m)
	if pp == nil {
		t.Fatal("no pair menu")
	}
	if pp.marked != marked || pp.selected != selected {
		t.Fatalf("pair = %s + %s, want %s + %s", pp.marked, pp.selected, marked, selected)
	}
}

func TestBranchSpaceMarksThenPairs(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.sel[panelBranches] = 1
	m = pressSpace(t, m)
	wantMarks(t, m, "feat/a")
	if layerOf[*pairOpPopup](m) != nil {
		t.Fatal("the first space must not open the menu")
	}
	m.sel[panelBranches] = 0
	m = pressPair(t, m)
	wantPair(t, m, "feat/a", "main")
	wantMarks(t, m, "feat/a", "main")
}

func TestBranchSpaceUnmarks(t *testing.T) {
	t.Parallel()
	m := pressSpace(t, markModel())
	wantMarks(t, m, "main")
	m = pressSpace(t, m)
	wantMarks(t, m)
}

func TestBranchSpaceThirdRefused(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"main", "feat/a"}
	m.sel[panelBranches] = 2
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = u.(Model)
	wantMarks(t, m, "main", "feat/a")
	if cmd != nil || layerOf[*pairOpPopup](m) != nil {
		t.Fatal("a third space must not pair")
	}
	if want := "2 branches already marked — space a marked one to unmark, esc to unmark all"; m.statusMsg != want {
		t.Fatalf("status %q, want %q", m.statusMsg, want)
	}
}

func TestBranchMThenSpacePairs(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.sel[panelBranches] = 2
	m = pressRune(t, m, "m")
	m.sel[panelBranches] = 0
	m = pressPair(t, m)
	wantPair(t, m, "feat/b", "main")
}

func TestBranchMNeverPairs(t *testing.T) {
	t.Parallel()
	m := markModel()
	for _, row := range []int{2, 0, 1} {
		m.sel[panelBranches] = row
		u, cmd := m.Update(keyMsg("m"))
		m = u.(Model)
		if cmd != nil || layerOf[*pairOpPopup](m) != nil {
			t.Fatal("m must only mark")
		}
	}
	wantMarks(t, m, "feat/b", "main", "feat/a")
	m.sel[panelBranches] = 0
	before := m
	m = pressRune(t, m, "m")
	wantMarks(t, m, "feat/b", "feat/a")
	wantMarks(t, before, "feat/b", "main", "feat/a") // the Model is a value: an older copy keeps its marks
}

func TestBranchPairEscKeepsBoth(t *testing.T) {
	t.Parallel()
	m := pressRune(t, markModel(), "m")
	m.sel[panelBranches] = 1
	m = pressType(t, pressPair(t, m), tea.KeyEsc)
	if layerOf[*pairOpPopup](m) != nil {
		t.Fatal("esc must close the menu")
	}
	wantMarks(t, m, "main", "feat/a")
}

func TestBranchEscClearsOnlyWhenFocused(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"main", "feat/a"}
	m.focus = panelFiles
	m = pressType(t, m, tea.KeyEsc)
	wantMarks(t, m, "main", "feat/a")
	m.focus = panelBranches
	m = pressType(t, m, tea.KeyEsc)
	wantMarks(t, m)
}

func TestBranchMarksPruned(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/a", "main"}
	all := m.branches
	land := func(bs []model.Branch) {
		u, _ := m.Update(dataLoadedMsg{branches: bs})
		m = u.(Model)
	}
	land([]model.Branch{{Name: "main", IsHead: true}, {Name: "feat/b"}})
	wantMarks(t, m, "main")
	land(all)
	wantMarks(t, m, "main")
}

func TestBranchMarksSurviveSortAndFilter(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.sel[panelBranches] = 1
	m = pressRune(t, m, "m")
	m.sortModes[panelBranches] = sortNameDesc // main, feat/b, feat/a
	if got := m.markedDisplayIndices(panelBranches); len(got) != 1 || !got[2] {
		t.Fatalf("marked rows = %v, want row 2", got)
	}
	m.filterQuery, m.filterPanel = "main", panelBranches
	if got := m.markedDisplayIndices(panelBranches); len(got) != 0 {
		t.Fatalf("marked rows = %v while the branch is filtered out", got)
	}
	wantMarks(t, m, "feat/a")
}

// A probe answer for a pair whose branch was unmarked meanwhile opens nothing.
func TestPairProbeStaleAfterUnmark(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/a"}
	m.pairProbe = &pairProbeReq{marked: "feat/a", selected: "main"}
	u, _ := m.Update(pairOpsMsg{marked: "feat/a", selected: "main"})
	if layerOf[*pairOpPopup](u.(Model)) != nil {
		t.Fatal("a pair no longer marked opened the menu")
	}
}

func TestBranchMarkStatusLine(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.width, m.height = 100, 24
	m.branchMarks = []string{"feat/a"}
	if out := m.render(); !strings.Contains(out, "◆ marked: feat/a") || !strings.Contains(out, "│ ◆   feat/a") {
		t.Fatalf("one mark:\n%s", out)
	}
	m.branchMarks = []string{"feat/a", "feat/b", "main"}
	if out := m.render(); !strings.Contains(out, "◆ 3 branches marked") {
		t.Fatalf("three marks:\n%s", out)
	}
}

func TestBranchShiftMarksRun(t *testing.T) {
	t.Parallel()
	m := markModel()
	m = pressType(t, m, tea.KeyShiftDown)
	wantMarks(t, m, "main", "feat/a")
	m = pressType(t, m, tea.KeyShiftDown)
	m = pressType(t, m, tea.KeyShiftDown) // the last branch: nowhere to go
	wantMarks(t, m, "main", "feat/a", "feat/b")
	if m.sel[panelBranches] != 2 {
		t.Fatalf("cursor at %d, want 2", m.sel[panelBranches])
	}
	m = pressType(t, m, tea.KeyShiftUp) // marking a marked row keeps it marked
	wantMarks(t, m, "main", "feat/a", "feat/b")
	if m.sel[panelBranches] != 1 {
		t.Fatalf("cursor at %d, want 1", m.sel[panelBranches])
	}
	m.running = true
	m.branchMarks = nil
	m = pressType(t, m, tea.KeyShiftDown)
	wantMarks(t, m)
}

// Session rows under a branch are not branches: the mark keys do nothing on
// one, and a run passes over them. SERIAL: the process's session manager.
func TestBranchMarkNotOnSubRows(t *testing.T) {
	m := loadedModel(t)
	startTestSession(t, m, `sleep 5`)
	m.branches = append(slices.Clone(m.branches), model.Branch{Name: "zz"})
	m.focus, m.activeLeftTab = panelBranches, panelBranches
	sub := -1
	for di, u := range m.displayIndices(panelBranches) {
		if m.branchEntries()[u].sub() {
			sub = di
		}
	}
	if sub != 1 {
		t.Fatalf("fixture: session row at %d, want 1 (under the first branch)", sub)
	}
	m.sel[panelBranches] = sub
	m = pressRune(t, pressSpace(t, m), "m")
	wantMarks(t, m)
	m.sel[panelBranches] = 0
	m = pressType(t, m, tea.KeyShiftDown)
	if len(m.branchMarks) != 2 || m.sel[panelBranches] != 2 {
		t.Fatalf("marks %v, cursor %d: want both branches and row 2", m.branchMarks, m.sel[panelBranches])
	}
}

// Space on another member's row with nothing marked goes to that member and
// marks there, by the bare branch name; the pair menu gets bare names too.
func TestSpaceOnOtherMemberSwitches(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, b := openTwo(t, m)
	runGit(t, b.mainPath, "branch", "zz")
	b.branches = append(slices.Clone(b.branches), model.Branch{Name: "zz"})
	m = m.activateTab(panelBranches)
	row, _ := rowOfMember(m, panelBranches, 1)
	m.sel[panelBranches] = row
	m = pressSpace(t, m)
	if m.liveRepo() != b || len(m.branchMarks) != 1 || strings.Contains(m.branchMarks[0], "\x00") {
		t.Fatalf("live is B=%v marks=%q status=%q", m.liveRepo() == b, m.branchMarks, m.statusMsg)
	}
	first := m.branchMarks[0]
	m.sel[panelBranches] = m.sel[panelBranches] + 1
	m = pressPair(t, m)
	wantPair(t, m, first, "zz")
}

func TestMarkKeysRefusedAcrossMembers(t *testing.T) {
	for _, k := range []tea.KeyMsg{{Type: tea.KeySpace}, keyMsg("m"), {Type: tea.KeyShiftDown}} {
		m := loadedModel(t)
		m.width, m.height = 160, 50
		m, b := openTwo(t, m)
		m = m.activateTab(panelBranches)
		m.branchMarks = []string{"main"}
		row, _ := rowOfMember(m, panelBranches, 1)
		if k.Type == tea.KeyShiftDown {
			row, _ = rowOfMember(m, panelBranches, 0) // a run that would leave the live member
		}
		m.sel[panelBranches] = row
		u, _ := m.Update(k)
		m = u.(Model)
		wantMarks(t, m, "main")
		if m.liveRepo() == b || m.sel[panelBranches] != row || m.statusMsg != "marks stay within one repository" {
			t.Fatalf("%s: live is B=%v row %d (want %d) status=%q", k, m.liveRepo() == b, m.sel[panelBranches], row, m.statusMsg)
		}
	}
}

// The reveal drawn over a cut selected row starts where the row's mark is:
// it must repeat the mark, or marking a long row shows nothing.
func TestRevealKeepsTheMark(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.width, m.height = 100, 30
	m.branches = append(slices.Clone(m.branches), model.Branch{Name: "feat/" + strings.Repeat("long-", 14) + "end"})
	m.sel[panelBranches] = 3
	lines, _, _, ok := m.tooltip()
	if !ok || !strings.HasPrefix(ansi.Strip(lines[0]), "  ") {
		t.Fatalf("fixture: the row must be cut and revealed: %q", lines)
	}
	m = pressSpace(t, m)
	if lines, _, _, _ = m.tooltip(); !strings.HasPrefix(ansi.Strip(lines[0]), "◆ ") {
		t.Fatalf("the reveal hides the mark: %q", ansi.Strip(lines[0]))
	}
}
