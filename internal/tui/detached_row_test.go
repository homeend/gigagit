package tui

import (
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// detPath is the detached worktree of detachedModel.
const detPath = "/repo-wt/wt-local-providers"

// detachedModel is showInWorktreesModel (feature, main*, loose) plus a
// worktree on a detached HEAD, stopped in a cherry-pick — the report's
// state: an agent rebasing a stack by detaching and picking.
func detachedModel() Model {
	m := showInWorktreesModel()
	m.worktrees = append(m.worktrees, model.Worktree{
		Path: detPath, Detached: true, Head: "fa4e3f56aa11bb22", Paused: "cherry-pick", Conflicted: true,
	})
	m.currentWorktree = "/repo"
	return m
}

// detachedRowAt is the Branches display index of path's detached row, or -1.
func detachedRowAt(m Model, path string) int {
	ents := m.branchEntries()
	for di, u := range m.displayIndices(panelBranches) {
		if u < len(ents) && ents[u].detached() && ents[u].wt == path {
			return di
		}
	}
	return -1
}

// Serial: installs a process-global session manager.
//
// The report: a worktree on a detached HEAD mid cherry-pick runs an agent,
// and the Branches tab must still list it.
func TestDetachedWorktreeListsItsSessions(t *testing.T) {
	m := loadedModel(t)
	wt := t.TempDir()
	m.worktrees = append(m.worktrees, model.Worktree{Path: wt, Detached: true, Head: "fa4e3f56aa11bb22", Paused: "cherry-pick"})
	mm := m
	mm.currentWorktree = wt
	s := startTestSession(t, mm, `sleep 5`)

	ents := m.branchEntries()
	if len(ents) < 3 {
		t.Fatalf("entries = %+v, want the detached row, its session, then the branches", ents)
	}
	if e := ents[0]; e.br != -1 || e.wt != wt || e.sub() || !e.detached() {
		t.Fatalf("entry 0 = %+v, want the detached row of %s", e, wt)
	}
	if e := ents[1]; e.br != -1 || e.wt != wt || e.sess != s.Info().ID {
		t.Fatalf("entry 1 = %+v, want session %s under the detached row", e, s.Info().ID)
	}
	if ents[2].br < 0 || ents[2].wt != "" {
		t.Fatalf("entry 2 = %+v, want a branch", ents[2])
	}
	rows, _ := m.panelView(panelBranches)
	if !strings.Contains(rows[0], "(detached)") || !strings.Contains(rows[1], "└ ●") {
		t.Fatalf("rows = %q, want the detached row and its session sub-row", rows[:2])
	}
	if info, ok := func() (domain.SessionInfo, bool) {
		m.focus, m.activeLeftTab = panelBranches, panelBranches
		m.sel[panelBranches] = 1
		return m.selectedSession()
	}(); !ok || info.ID != s.Info().ID {
		t.Fatalf("selectedSession on the sub-row = %+v %v", info, ok)
	}
}

func TestDetachedRowWithoutSessions(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	ents := m.branchEntries()
	if len(ents) != 1+len(m.branches) {
		t.Fatalf("%d entries, want the detached row + %d branches: %+v", len(ents), len(m.branches), ents)
	}
	if !ents[0].detached() || ents[0].wt != detPath {
		t.Fatalf("entry 0 = %+v", ents[0])
	}
}

func TestBareAndRebasingWorktreesGetNoDetachedRow(t *testing.T) {
	t.Parallel()
	m := showInWorktreesModel()
	m.worktrees = append(m.worktrees,
		model.Worktree{Path: "/repo.git", Bare: true},
		model.Worktree{Path: "/repo-wt/reb", Detached: true, Rebasing: "loose", Paused: "rebase"},
	)
	for _, e := range m.branchEntries() {
		if e.wt != "" {
			t.Fatalf("entry %+v: a bare or rebasing worktree got a detached row", e)
		}
	}
	if p, ok := m.worktreePathOf("loose"); !ok || p != "/repo-wt/reb" {
		t.Fatalf("the rebasing worktree no longer stands for its branch: %q %v", p, ok)
	}
}

func TestTwoDetachedWorktreesHaveDistinctKeys(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	m.worktrees = append(m.worktrees, model.Worktree{Path: "/repo-wt/second", Detached: true, Head: "0123456789"})
	a, b := detachedRowAt(m, detPath), detachedRowAt(m, "/repo-wt/second")
	if a != 0 || b != 1 {
		t.Fatalf("rows at %d and %d, want 0 and 1 (worktree-list order)", a, b)
	}
	ka, kb := m.rowKeyAt(panelBranches, a), m.rowKeyAt(panelBranches, b)
	if ka == "" || ka == kb {
		t.Fatalf("keys %q and %q must differ and be non-empty", ka, kb)
	}
	for i := range m.branches {
		if k := m.rowKeyAt(panelBranches, 2+i); k == ka || k == kb {
			t.Fatalf("branch row %d shares a detached row's key %q", i, k)
		}
	}
}

func TestDetachedBlockStaysOnTopUnderEverySort(t *testing.T) {
	t.Parallel()
	for _, mode := range []sortMode{sortDefault, sortNameAsc, sortNameDesc, sortDateAsc, sortDateDesc} {
		m := detachedModel()
		for i := range m.branches {
			m.branches[i].UnixTime = int64(1000 + i)
		}
		m.sortModes[panelBranches] = mode
		if at := detachedRowAt(m, detPath); at != 0 {
			t.Errorf("sort %v: the detached row is at %d, want 0", mode, at)
		}
		if n := len(m.displayIndices(panelBranches)); n != 1+len(m.branches) {
			t.Errorf("sort %v: %d rows, want %d", mode, n, 1+len(m.branches))
		}
	}
}

func TestBranchFilterSlotNeverHidesDetachedRow(t *testing.T) {
	t.Parallel()
	m := bfModel(t)
	m.worktrees = append(m.worktrees, model.Worktree{Path: detPath, Detached: true, Head: "fa4e3f56"})
	mm, _ := m.Update(altKey('3')) // show only fix/…
	m = mm.(Model)
	if at := detachedRowAt(m, detPath); at != 0 {
		t.Fatalf("under a show-only slot the detached row is at %d, want 0", at)
	}
	if got := strings.Join(names(m, panelBranches)[1:], ","); got != "main,fix/b,feat/wt" {
		t.Fatalf("branch rows under the slot = %s", got)
	}
}

// Serial: installs a process-global session manager.
func TestTextFilterMatchesDetachedRowBySubRow(t *testing.T) {
	m := loadedModel(t)
	wt := t.TempDir()
	m.worktrees = append(m.worktrees, model.Worktree{Path: wt, Detached: true, Head: "fa4e3f56"})
	mm := m
	mm.currentWorktree = wt
	s := startTestSession(t, mm, `sleep 5`)

	m.filterPanel, m.filterQuery = panelBranches, strings.ToLower(s.Info().Title())
	idx := m.displayIndices(panelBranches)
	ents := m.branchEntries()
	if len(idx) < 2 || !ents[idx[0]].detached() || ents[idx[1]].sess != s.Info().ID {
		t.Fatalf("a query naming the session must keep the detached row and the sub-row: %v", idx)
	}
	m.filterQuery = "no-such-text-anywhere"
	if n := len(m.displayIndices(panelBranches)); n != 0 {
		t.Fatalf("%d rows match nothing", n)
	}
}

func TestDetachedRowIsNoBranch(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	m.sel[panelBranches] = detachedRowAt(m, detPath)
	if b, ok := m.selectedBranch(); ok {
		t.Fatalf("selectedBranch resolved the detached row to %+v", b)
	}
	if _, ok := m.backingIndex(panelBranches); ok {
		t.Fatal("backingIndex accepted the detached row")
	}
	got := ids(availableActions(m))
	for _, id := range []string{"branch-merge", "branch-rebase", "branch-checkout", "branch-delete", "show-in-worktrees"} {
		if got[id] {
			t.Errorf("branch action %q offered on the detached row", id)
		}
	}
	// The branches under it still resolve.
	m.sel[panelBranches] = 1
	if b, ok := m.selectedBranch(); !ok || b.Name != "feature" {
		t.Fatalf("row 1 = %+v %v, want feature", b, ok)
	}
}

// rowOf is the rendered Branches row at display index di.
func rowOf(m Model, di int) string {
	rows, _ := m.panelView(panelBranches)
	return rows[di]
}

func TestDetachedRowText(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	if got, want := strings.TrimSpace(rowOf(m, 0)), "(detached) wt-local-providers  fa4e3f5 "+pausedMark(m.worktrees[3]); got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	if !strings.Contains(rowOf(m, 0), "cherry-pick conflict") {
		t.Errorf("row %q does not say what is stopped there", rowOf(m, 0))
	}
	m.worktrees[3].Paused, m.worktrees[3].Conflicted = "", false
	if got, want := strings.TrimSpace(rowOf(m, 0)), "(detached) wt-local-providers  fa4e3f5"; got != want {
		t.Errorf("nothing paused: row = %q, want %q", got, want)
	}
	// A listing without a head (a prunable tree): the name alone, no panic.
	m.worktrees[3].Head = ""
	if got, want := strings.TrimSpace(rowOf(m, 0)), "(detached) wt-local-providers"; got != want {
		t.Errorf("no head: row = %q, want %q", got, want)
	}
	m.worktrees[3].Head = "abc"
	if got, want := strings.TrimSpace(rowOf(m, 0)), "(detached) wt-local-providers  abc"; got != want {
		t.Errorf("short head: row = %q, want %q", got, want)
	}
}

func TestDetachedRowGutterMarks(t *testing.T) {
	t.Parallel()
	m := detachedModel() // main is HEAD: the head column is in play
	col := func(row, text string) int { return len([]rune(row[:strings.Index(row, text)])) }
	if a, b := col(rowOf(m, 0), "(detached)"), col(rowOf(m, 1), "feature"); a != b {
		t.Fatalf("the detached row's text starts at column %d, a branch's at %d", a, b)
	}
	if strings.Contains(rowOf(m, 0), "*") {
		t.Fatalf("row %q carries the head mark, yet gg stands in /repo", rowOf(m, 0))
	}
	// gg stands in the detached worktree: no branch is HEAD, the row is.
	for i := range m.branches {
		m.branches[i].IsHead = false
	}
	m.currentWorktree = detPath
	if !strings.HasPrefix(rowOf(m, 0), "* (detached)") {
		t.Fatalf("row = %q, want the head mark on the detached row", rowOf(m, 0))
	}
	if a, b := col(rowOf(m, 0), "(detached)"), col(rowOf(m, 1), "feature"); a != b {
		t.Fatalf("with the head mark: the detached row's text starts at %d, a branch's at %d", a, b)
	}
	// A workspace member's copy marks the viewed worktree with ':'.
	m.markViewedBranch = true
	if g := rowOf(m, 0)[:strings.Index(rowOf(m, 0), "(detached)")]; !strings.Contains(g, ":") || strings.Contains(g, "◉") {
		t.Fatalf("gutter = %q, want ':' and never the scope mark", g)
	}
}
