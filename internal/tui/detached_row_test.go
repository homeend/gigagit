package tui

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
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

func TestWorktreeBranchRowFindsDetachedRow(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	if di, ok := m.worktreeBranchRow(detPath); !ok || di != 0 {
		t.Fatalf("worktreeBranchRow = %d %v, want the detached row at 0", di, ok)
	}
	m.sel[panelBranches] = 2
	m = m.selectWorktreeBranch(detPath)
	if m.sel[panelBranches] != 0 {
		t.Fatalf("selectWorktreeBranch left the cursor at %d, want the detached row", m.sel[panelBranches])
	}
	// A bare tree has no row of any kind.
	m.worktrees = append(m.worktrees, model.Worktree{Path: "/repo.git", Bare: true})
	if _, ok := m.worktreeBranchRow("/repo.git"); ok {
		t.Fatal("a bare worktree resolved to a row")
	}
}

func TestCursorWorktreeOnDetachedRow(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	m.sel[panelBranches] = 0
	if p, ok := m.cursorWorktree(); !ok || p != detPath {
		t.Fatalf("cursorWorktree on the detached row = %q %v", p, ok)
	}
}

func TestWorktreeOrderPutsDetachedFirst(t *testing.T) {
	t.Parallel()
	m := detachedModel() // worktrees: /repo main, other (no row), feature, detached; rows: detached, feature, main, loose
	got := m.worktreeOrder()
	want := []int{3, 2, 0, 1}
	if len(got) != len(want) {
		t.Fatalf("worktreeOrder = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("worktreeOrder = %v, want %v (the list's order: the detached row leads)", got, want)
		}
	}
}

// The row lives exactly as long as the tree holds no branch: back on one,
// the cursor that stood on the row follows the worktree to its branch row.
func TestDetachedRowGoneWhenBranchReturns(t *testing.T) {
	t.Parallel()
	m := detachedModel()
	m.sel[panelBranches] = 0
	key := m.panelSelKey(panelBranches)
	m.worktrees[3].Detached, m.worktrees[3].Branch, m.worktrees[3].Paused = false, "loose", ""
	m = m.restorePanelSel(panelBranches, key)
	if detachedRowAt(m, detPath) != -1 {
		t.Fatal("the detached row outlived the detached HEAD")
	}
	if b, ok := m.selectedBranch(); !ok || b.Name != "loose" {
		t.Fatalf("cursor on %+v %v, want the worktree's branch row (loose)", b, ok)
	}
}

// Serial: installs a process-global session manager.
//
// The cursor on a session keeps to that session when its worktree goes
// from a detached HEAD back to a branch, and the other way.
func TestSessionCursorFollowsAcrossDetach(t *testing.T) {
	m := loadedModel(t)
	wt := t.TempDir()
	m.branches = append(m.branches, model.Branch{Name: "zz-stack"})
	m.worktrees = append(m.worktrees, model.Worktree{Path: wt, Detached: true, Head: "fa4e3f56"})
	mm := m
	mm.currentWorktree = wt
	s := startTestSession(t, mm, `sleep 5`)
	id := s.Info().ID
	last := len(m.worktrees) - 1

	m = m.selectSessionRow(id)
	if e, ok := m.selectedBranchEntry(); !ok || e.sess != id || e.wt != wt {
		t.Fatalf("selectSessionRow landed on %+v, want the session under the detached row", e)
	}
	key := m.panelSelKey(panelBranches)
	m.worktrees[last].Detached, m.worktrees[last].Branch = false, "zz-stack"
	m = m.restorePanelSel(panelBranches, key)
	if e, ok := m.selectedBranchEntry(); !ok || e.sess != id || e.wt != "" {
		t.Fatalf("back on a branch the cursor is on %+v, want the same session under zz-stack", e)
	}
	key = m.panelSelKey(panelBranches)
	m.worktrees[last].Detached, m.worktrees[last].Branch = true, ""
	m = m.restorePanelSel(panelBranches, key)
	if e, ok := m.selectedBranchEntry(); !ok || e.sess != id || e.wt != wt {
		t.Fatalf("detached again the cursor is on %+v, want the session under the detached row", e)
	}
}

func TestDetachedRowAppearsUnderActiveFilter(t *testing.T) {
	t.Parallel()
	m := showInWorktreesModel()
	m.filterPanel, m.filterQuery = panelBranches, "loose"
	m.sel[panelBranches] = 0
	key := m.panelSelKey(panelBranches)
	m.worktrees = append(m.worktrees, model.Worktree{Path: detPath, Detached: true, Head: "fa4e3f56"})
	m = m.restorePanelSel(panelBranches, key)
	if n := m.panelLen(panelBranches); n != 1 || m.sel[panelBranches] != 0 {
		t.Fatalf("under /loose: %d rows, cursor %d — the detached row does not match the query", n, m.sel[panelBranches])
	}
	m.filterQuery = "wt-local"
	m = m.restorePanelSel(panelBranches, key)
	if n := m.panelLen(panelBranches); n != 1 || detachedRowAt(m, detPath) != 0 || m.sel[panelBranches] != 0 {
		t.Fatalf("under /wt-local: %d rows, cursor %d, want the detached row alone", n, m.sel[panelBranches])
	}
}

// In a workspace the row sits at the top of its own repository's group.
func TestWorkspaceDetachedRowUnderItsMember(t *testing.T) {
	t.Parallel()
	m := wsFilterModel(t)
	b := m.ws.members[1-m.ws.live]
	b.worktrees = append(b.worktrees, model.Worktree{Path: detPath, Detached: true, Head: "fa4e3f56"})
	ents, rows, _ := m.groupedBranchEntries()
	at := -1
	for i, e := range ents {
		if e.detached() {
			if at >= 0 {
				t.Fatalf("two detached rows: %d and %d", at, i)
			}
			at = i
		}
	}
	if at < 1 || !ents[at-1].heading || ents[at-1].member != ents[at].member || ents[at].member == m.ws.live {
		t.Fatalf("detached row at %d (%+v), want directly under the sleeping member's heading", at, ents)
	}
	if !strings.Contains(rows[at], "(detached) wt-local-providers") {
		t.Fatalf("row = %q", rows[at])
	}
	// Another member's row is no row of the live repository.
	m.sel[panelBranches] = at
	if _, ok := m.selectedDetachedWorktree(); ok {
		t.Fatal("a sleeping member's detached row resolved as the live member's")
	}
	// …but a key that acts on it knows which member and which worktree.
	if mem, heading, p, ok := m.cursorRowMember(panelBranches); !ok || heading || mem != ents[at].member || p != detPath {
		t.Fatalf("cursorRowMember = %d %v %q %v, want the sleeping member and the detached worktree", mem, heading, p, ok)
	}
	if n := m.panelLen(panelBranches); n != 13 {
		t.Fatalf("%d rows, want 13", n)
	}
	_ = m.View()
}

// detachedRealModel is a real repository with a linked worktree on a
// detached HEAD (its first commit), read into the Model.
func detachedRealModel(t *testing.T) (Model, string) {
	t.Helper()
	m := loadedModelLinearCommits(t, 3)
	m.width, m.height = 140, 40
	wt := filepath.Join(t.TempDir(), "wt-det")
	if out, err := exec.Command("git", "-C", m.currentWorktree, "worktree", "add", "--detach", wt, "HEAD~2").CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, out)
	}
	nm, _ := m.Update(m.readSourceCmd(context.Background(), srcWorktrees, reloadOpts{manual: true})())
	m = nm.(Model)
	m.focus, m.activeLeftTab = panelBranches, panelBranches
	at := detachedRowAt(m, wt)
	if at != 0 {
		t.Fatalf("fixture: the detached row is at %d: %+v", at, m.worktrees)
	}
	m.sel[panelBranches] = at
	return m, wt
}

func TestDetachedRowEnterJumpsToItsHead(t *testing.T) {
	t.Parallel()
	m, wt := detachedRealModel(t)
	head := m.listedWorktreeAt(wt).Head
	nm, _ := m.Update(keyType(tea.KeyEnter))
	m = nm.(Model)
	if m.focus != panelCommits {
		t.Fatalf("enter on the detached row left the focus on %v", m.focus)
	}
	bi, ok := m.backingIndex(panelCommits)
	if !ok || m.commits[bi].Hash != head {
		t.Fatalf("Commits cursor not on the worktree's HEAD %s", head)
	}
}

// enter on a detached worktree's row shows the Commits list too: a docked
// console covering it is hidden.
func TestDetachedRowEnterHidesConsole(t *testing.T) {
	m, wt := detachedRealModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	m = m.unbindConsole().activateTab(panelBranches)
	m.sel[panelBranches] = detachedRowAt(m, wt)
	nm, _ := m.Update(keyType(tea.KeyEnter))
	m = nm.(Model)
	if m.console != nil || m.focus != panelCommits {
		t.Fatalf("console=%v focus=%v, want the Commits list", m.console != nil, m.focus)
	}
}

func TestDetachedRowSwitchGoesToWorktree(t *testing.T) {
	t.Parallel()
	for _, k := range []tea.KeyMsg{key("s"), {Type: tea.KeyCtrlS}} {
		m, wt := detachedRealModel(t)
		nm, _ := m.Update(k)
		m = nm.(Model)
		if m.modal != nil {
			t.Fatalf("%s raised a question: %+v", k, m.modal.req)
		}
		if m.viewed != model.KeyOf(wt) {
			t.Fatalf("%s: viewed = %q, want the detached worktree %q (status %q)", k, m.viewed, wt, m.statusMsg)
		}
	}
}

func TestDetachedRowSwitchWhenAlreadyThere(t *testing.T) {
	t.Parallel()
	m, wt := detachedRealModel(t)
	nm, _ := m.Update(key("s"))
	m = nm.(Model)
	m.focus, m.activeLeftTab = panelBranches, panelBranches
	m.sel[panelBranches] = detachedRowAt(m, wt)
	m.statusMsg = ""
	nm, cmd := m.Update(key("s"))
	m = nm.(Model)
	if cmd != nil || m.statusMsg != i18n.T("already in this worktree") || m.viewed != model.KeyOf(wt) {
		t.Fatalf("s on the row of the worktree on screen: cmd=%v status=%q viewed=%q", cmd != nil, m.statusMsg, m.viewed)
	}
}

func TestDetachedRowRefusesBranchKeys(t *testing.T) {
	t.Parallel()
	want := i18n.T("no branch on this row: the worktree is on a detached HEAD")
	for _, k := range []tea.KeyMsg{key("b"), key("B"), key("w"), key("W"), key("d"), key("m"), {Type: tea.KeySpace}, {Type: tea.KeyCtrlG}} {
		m, _ := detachedRealModel(t)
		before := m
		nm, cmd := m.Update(k)
		m = nm.(Model)
		if m.statusMsg != want {
			t.Errorf("%s: status = %q, want %q", k, m.statusMsg, want)
		}
		if cmd != nil || m.modal != nil || m.topLayer() != nil || m.running || m.focus != before.focus || m.sel[panelBranches] != before.sel[panelBranches] {
			t.Errorf("%s did something on a row with no branch: cmd=%v modal=%v layer=%v running=%v", k, cmd != nil, m.modal != nil, m.topLayer() != nil, m.running)
		}
	}
	// On a branch row the same keys are untouched by the refusal.
	m, _ := detachedRealModel(t)
	m.sel[panelBranches] = 1
	nm, _ := m.Update(key("b"))
	if got := nm.(Model); got.statusMsg == want || got.topLayer() == nil {
		t.Fatalf("b on a branch row: status %q popup %v", got.statusMsg, got.topLayer() != nil)
	}
}

func TestDetachedRowMenu(t *testing.T) {
	t.Parallel()
	m, wt := detachedRealModel(t)
	rows := availableActions(m)
	got := ids(rows)
	for _, id := range []string{"detached-goto-worktree", "detached-show-commits", "start-agent", "open-terminal"} {
		if !got[id] {
			t.Errorf("menu lacks %q: %v", id, got)
		}
	}
	for _, id := range []string{"switch", "branch", "worktree", "delete-branch", "branch-merge", "branch-rebase", "commits-goto-tip", "mark"} {
		if got[id] {
			t.Errorf("branch action %q offered on the detached row", id)
		}
	}
	r, _ := rowByID(rows, "start-agent")
	if !strings.Contains(r.label, filepath.Base(wt)) {
		t.Errorf("Start agent label %q does not name the worktree", r.label)
	}
	r, _ = rowByID(rows, "detached-goto-worktree")
	if r.label != i18n.T("Go to worktree") || r.key != "s" {
		t.Fatalf("Go to worktree row = %+v", r)
	}
	nm, _ := m.Update(key(r.key)) // a footer binding's row: the menu replays its key
	if v := nm.(Model).viewed; v != model.KeyOf(wt) {
		t.Fatalf("Go to worktree: viewed = %q", v)
	}
	r, _ = rowByID(rows, "detached-show-commits")
	nm, _ = r.run(m)
	if f := nm.(Model).focus; f != panelCommits {
		t.Fatalf("Show commits left the focus on %v", f)
	}
}

func TestDetachedRowFooterAndHelp(t *testing.T) {
	t.Parallel()
	m, _ := detachedRealModel(t)
	line := m.footerLine()
	for _, want := range []string{i18n.T("[s]witch"), i18n.T("[enter] tip")} {
		if !strings.Contains(line, want) {
			t.Errorf("footer %q lacks %q", line, want)
		}
	}
	for _, no := range []string{i18n.T("[b]ranch"), i18n.T("[d]elete"), i18n.T("[m]ark")} {
		if strings.Contains(line, no) {
			t.Errorf("footer %q offers %q on a row with no branch", line, no)
		}
	}
}

// Serial: installs a process-global session manager.
func TestSessionSubRowUnderDetachedRowKeepsItsKeys(t *testing.T) {
	m, wt := detachedRealModel(t)
	mm := m
	mm.currentWorktree = wt
	s := startTestSession(t, mm, `sleep 5`)
	m = m.selectSessionRow(s.Info().ID)
	if _, ok := m.selectedDetachedWorktree(); ok {
		t.Fatal("a session sub-row resolved as the detached row")
	}
	nm, _ := m.Update(key("d"))
	if got := nm.(Model).statusMsg; got == i18n.T("no branch on this row: the worktree is on a detached HEAD") {
		t.Fatal("the detached row's refusal fired on a session sub-row")
	}
	nm, _ = m.Update(keyType(tea.KeyEnter))
	if got := nm.(Model); got.console == nil && got.focus == panelCommits {
		t.Fatal("enter on the sub-row ran the detached row's action, not the session's")
	}
}

// The report's own shape: the detached worktree's commits are on NO branch
// (picked there), so the feed of another worktree does not hold them. enter
// must not start a history search for a commit it can never find.
func TestDetachedRowEnterOnCommitOutsideTheFeed(t *testing.T) {
	t.Parallel()
	m, wt := detachedRealModel(t)
	for _, args := range [][]string{{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-m", "picked"}} {
		if out, err := exec.Command("git", append([]string{"-C", wt}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	nm, _ := m.Update(m.readSourceCmd(context.Background(), srcWorktrees, reloadOpts{manual: true})())
	m = nm.(Model)
	m.sel[panelBranches] = detachedRowAt(m, wt)
	nm, cmd := m.Update(keyType(tea.KeyEnter))
	m = nm.(Model)
	if cmd != nil || m.modal != nil || m.focus != panelBranches {
		t.Fatalf("enter searched for a commit no branch holds: cmd=%v modal=%v focus=%v", cmd != nil, m.modal != nil, m.focus)
	}
	if m.statusMsg != i18n.T("that commit is not in this Commits list: s goes to its worktree, where it shows") {
		t.Fatalf("status = %q", m.statusMsg)
	}
}

// w / W act on the Branches selection from any panel: with the cursor there
// on a detached row they say so instead of doing nothing.
func TestDetachedRowRefusesWorktreeKeyFromAnotherPanel(t *testing.T) {
	t.Parallel()
	want := i18n.T("no branch on this row: the worktree is on a detached HEAD")
	for _, k := range []string{"w", "W"} {
		m, _ := detachedRealModel(t)
		m.focus = panelCommits
		nm, _ := m.Update(key(k))
		if got := nm.(Model); got.statusMsg != want || got.topLayer() != nil {
			t.Errorf("%s from Commits: status %q layer %v", k, got.statusMsg, got.topLayer() != nil)
		}
		// Every other branch key belongs to the focused panel there.
		m.statusMsg = ""
		nm, _ = m.Update(key("d"))
		if got := nm.(Model); got.statusMsg == want {
			t.Errorf("d from Commits was taken for the Branches row")
		}
	}
}
