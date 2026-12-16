package tui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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
