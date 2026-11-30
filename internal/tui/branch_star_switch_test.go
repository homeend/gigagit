package tui

import (
	"slices"
	"testing"

	"github.com/homeend/gigagit/internal/model"
)

func starOn(bs []model.Branch) string {
	for _, b := range bs {
		if b.IsHead {
			return b.Name
		}
	}
	return ""
}

// homeOnMainWithFeature is a loaded model whose worktree list has the viewed
// worktree on main, plus a second local branch to switch to.
func homeOnMainWithFeature(t *testing.T) Model {
	t.Helper()
	m := loadedModel(t)
	if branch, listed := m.listedBranch(m.currentWorktree); !listed || branch != "main" {
		t.Fatalf("precondition: the viewed worktree is listed on %q (listed=%v), want main", branch, listed)
	}
	m.branches = append(slices.Clone(m.branches), model.Branch{Name: "feature"})
	if starOn(m.branches) != "main" {
		t.Fatalf("precondition: * on %q, want main", starOn(m.branches))
	}
	return m
}

// After a branch switch every source reloads at once, and the branch list
// may land BEFORE the worktree list. A read that ran through the viewed
// worktree carries that worktree's own `%(HEAD)`: it stands, and the
// worktree list — still naming the branch switched away from — must not
// put the `*` back on it.
func TestBranchesReadThroughTheViewedWorktreeKeepsItsHead(t *testing.T) {
	t.Parallel()
	m := homeOnMainWithFeature(t)
	fresh := slices.Clone(m.branches)
	for i := range fresh {
		fresh[i].IsHead = fresh[i].Name == "feature" // git's answer after the switch
	}
	mm, _ := m.Update(dataAvailableMsg{source: srcBranches, gen: m.srcGen[srcBranches], value: fresh, wt: m.currentWorktree})
	m = mm.(Model)
	if got := starOn(m.branches); got != "feature" {
		t.Fatalf("after the switch * is on %q, want feature (the stale worktree list won)", got)
	}
}

// The worktree list is what says which branch the viewed worktree holds:
// when it arrives with another branch, the `*` moves with it — a branch
// list marked from the older list is not left wrong until the next reload.
func TestWorktreeListArrivalMovesTheHeadMark(t *testing.T) {
	t.Parallel()
	m := homeOnMainWithFeature(t)
	wts := slices.Clone(m.worktrees)
	for i := range wts {
		if model.SamePath(wts[i].Path, m.currentWorktree) {
			wts[i].Branch = "feature"
		}
	}
	mm, _ := m.Update(dataAvailableMsg{source: srcWorktrees, gen: m.srcGen[srcWorktrees], value: worktreesPayload{worktrees: wts}})
	m = mm.(Model)
	if got := starOn(m.branches); got != "feature" {
		t.Fatalf("after the worktree list named feature * is on %q", got)
	}
}
