package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/model"
)

func markMenuLabels(m Model) []string {
	var out []string
	for _, r := range availableActions(m) {
		out = append(out, r.label)
	}
	return out
}

func TestMarkedMenuOnlyMarkedRows(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/a", "feat/b", "main"}
	if got, want := markMenuLabels(m), []string{"Delete 3 marked branches…", "Unmark all branches"}; !slices.Equal(got, want) {
		t.Fatalf("3 marks: %q", got)
	}
	m.branchMarks = []string{"feat/a", "main"}
	two := []string{"Delete 2 marked branches…", "Merge, rebase, compare feat/a and main…", "Unmark all branches"}
	if got := markMenuLabels(m); !slices.Equal(got, two) {
		t.Fatalf("2 marks: %q", got)
	}
	m.focus = panelCommits
	if got := markMenuLabels(m); slices.Contains(got, two[0]) {
		t.Fatalf("the Commits menu offers the branch marks: %q", got)
	}
}

// The cursor's row does not matter with several marked: a detached
// worktree's row (no branch) shows the marks' menu too, and d deletes them.
func TestMarksOwnMenuAndDOnDetachedRow(t *testing.T) {
	t.Parallel()
	m, _ := detachedRealModel(t)
	runGit(t, m.currentWorktree, "branch", "a")
	runGit(t, m.currentWorktree, "branch", "b")
	m.branchMarks = []string{"a", "b"}
	if got := markMenuLabels(m); got[0] != "Delete 2 marked branches…" || len(got) != 3 {
		t.Fatalf("menu %q", got)
	}
	u, cmd := m.Update(keyMsg("d"))
	m, cmd = driveToModal(t, u.(Model), cmd)
	if m.modal.req.ID != engine.DeleteBranchesDecisionID {
		t.Fatalf("d asked %q", m.modal.req.ID)
	}
	answerModal(t, m, cmd, "abort")
}

func TestOneMarkMenuKeepsBranchRows(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/a"}
	m.sel[panelBranches] = 1
	if got := markMenuLabels(m); !slices.Contains(got, "Unmark branch") || !slices.Contains(got, "Delete branch…") || slices.Contains(got, "Unmark all branches") {
		t.Fatalf("cursor on the mark: %q", got)
	}
	m.sel[panelBranches] = 2
	if got := markMenuLabels(m); !slices.Contains(got, "Delete branch…") || !slices.Contains(got, "Unmark all branches") {
		t.Fatalf("cursor off the mark: %q", got)
	}
}

func markMenuRow(t *testing.T, m Model, label string) actionRow {
	t.Helper()
	for _, r := range availableActions(m) {
		if r.label == label {
			return r
		}
	}
	t.Fatalf("no %q in %q", label, markMenuLabels(m))
	return actionRow{}
}

func TestPairRowUsesMarkOrder(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/b", "main"}
	u, _ := markMenuRow(t, m, "Merge, rebase, compare feat/b and main…").run(m)
	wantPair(t, u.(Model), "feat/b", "main")
}

func TestUnmarkAllRow(t *testing.T) {
	t.Parallel()
	m := markModel()
	m.branchMarks = []string{"feat/b", "main"}
	u, _ := markMenuRow(t, m, "Unmark all branches").run(m)
	wantMarks(t, u.(Model))
}

// driveToModal runs the op's messages until it asks something.
func driveToModal(t *testing.T, m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	for i := 0; i < 100 && m.modal == nil; i++ {
		if cmd == nil || !m.running {
			t.Fatalf("the op ended without a question (status %q)", m.statusMsg)
		}
		u, next := m.Update(cmd())
		m, cmd = u.(Model), next
	}
	return m, cmd
}

// answerModal picks opt and lets the op end; cmd is the one waiting on it.
func answerModal(t *testing.T, m Model, cmd tea.Cmd, opt string) Model {
	t.Helper()
	at := slices.Index(m.modal.req.Options, opt)
	if at < 0 {
		t.Fatalf("no %q in %v", opt, m.modal.req.Options)
	}
	if m.modal.sel != 0 {
		t.Fatalf("the cursor starts on option %d", m.modal.sel)
	}
	for range at {
		m = pressType(t, m, tea.KeyDown)
	}
	m = pressType(t, m, tea.KeyEnter)
	return driveOp(t, m, cmd)
}

func deleteMarksModel(t *testing.T) (Model, string) {
	t.Helper()
	dir, repo := newRepoDir(t)
	for _, b := range []string{"a", "b", "c"} {
		runGit(t, dir, "branch", b)
	}
	m := loadModel(t, repo)
	m.focus = panelBranches
	m.branchMarks = []string{"a", "b"}
	return m, dir
}

func TestDeleteMarkedRealRepo(t *testing.T) {
	t.Parallel()
	m, dir := deleteMarksModel(t)
	m.filterPanel, m.filterQuery = panelBranches, "a" // b is marked but hidden
	u, cmd := m.Update(keyMsg("d"))
	m, cmd = driveToModal(t, u.(Model), cmd)
	if p := m.modal.req.Prompt; !strings.HasSuffix(p, "\n\na\nb") {
		t.Fatalf("the question must name both, the hidden one too: %q", p)
	}
	m = answerModal(t, m, cmd, "delete")
	if tuiBranchExists(t, dir, "a") || tuiBranchExists(t, dir, "b") || !tuiBranchExists(t, dir, "c") {
		t.Fatal("want a and b gone, c kept")
	}
	wantMarks(t, m)
	if m.statusMsg != "deleted 2 branches" {
		t.Fatalf("status %q", m.statusMsg)
	}
}

func TestDeleteMarkedAbortKeepsMarks(t *testing.T) {
	t.Parallel()
	m, dir := deleteMarksModel(t)
	u, cmd := m.Update(keyMsg("d"))
	m, cmd = driveToModal(t, u.(Model), cmd)
	m = answerModal(t, m, cmd, "abort")
	wantMarks(t, m, "a", "b")
	if !tuiBranchExists(t, dir, "a") {
		t.Fatal("abort deleted a branch")
	}
	// The cancelled delete leaves no promise behind: another op's success
	// must not eat the marks.
	if m.pendingMarksClear {
		t.Fatal("pendingMarksClear survived the op")
	}
}

func TestDOneMarkDeletesCursorBranch(t *testing.T) {
	t.Parallel()
	m, _ := deleteMarksModel(t)
	m.branchMarks = []string{"a"}
	for i, u := range m.displayIndices(panelBranches) {
		if m.branches[m.branchEntries()[u].br].Name == "c" {
			m.sel[panelBranches] = i
		}
	}
	u, cmd := m.Update(keyMsg("d"))
	m, cmd = driveToModal(t, u.(Model), cmd)
	if m.modal.req.ID != "delete-branch" || m.modal.req.Prompt != "Delete branch c?" {
		t.Fatalf("asked %q: %q", m.modal.req.ID, m.modal.req.Prompt)
	}
	answerModal(t, m, cmd, "abort")
}

func TestFooterDeleteMarked(t *testing.T) {
	t.Parallel()
	m := footerModel()
	m.branches = append(slices.Clone(m.branches), model.Branch{Name: "zz"})
	m.sel[panelBranches] = 1
	if f := m.footerLine(); strings.Contains(f, "delete marked") || !strings.Contains(f, "[d]elete") {
		t.Fatalf("no marks: %q", f)
	}
	m.branchMarks = []string{"feat/x", "zz"}
	if f := m.footerLine(); !strings.Contains(f, "[d]elete marked") {
		t.Fatalf("two marks: %q", f)
	}
}

// A delete that was cut off says what it already did beside the error.
func TestDeleteMarkedErrorStillReports(t *testing.T) {
	t.Parallel()
	m, _ := deleteMarksModel(t)
	m.running, m.pendingMarksClear = true, true
	res := engine.Result{Changed: true, DeletedBranches: []string{"a"}}.WithSummary("deleted 1 branch")
	u, _ := m.Update(opFinishedMsg{res: res, err: errors.New("boom")})
	m = u.(Model)
	if !strings.Contains(m.statusMsg, "boom") || !strings.Contains(m.statusMsg, "deleted 1 branch") {
		t.Fatalf("status %q", m.statusMsg)
	}
}
