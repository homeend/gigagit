package tui

import (
	"strings"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// A worktree on a detached HEAD holds no branch, so the Branches tab gives
// it a row of its own to hang its agents and terminals under (spec
// 2026-12-14-detached-worktree-row). The row is never a branch: brEntry.br
// is -1, backingIndex refuses it, and what its keys do lives here.

// detachedRowIndex is the Branches display row of the live repository's
// detached worktree at path; false when it has none shown (a / filter).
func (m Model) detachedRowIndex(path string) (int, bool) {
	ents := m.branchEntries()
	for di, u := range m.displayIndices(panelBranches) {
		if u < len(ents) && ents[u].detached() && ents[u].member == m.liveMember() && model.SamePath(ents[u].wt, path) {
			return di, true
		}
	}
	return 0, false
}

// selectedDetachedWorktree resolves the Branches cursor on a detached
// worktree's row of the live repository (not a session sub-row under it,
// not another workspace member's).
func (m Model) selectedDetachedWorktree() (model.Worktree, bool) {
	e, ok := m.selectedBranchEntry()
	if !ok || !e.detached() || e.heading || e.member != m.liveMember() {
		return model.Worktree{}, false
	}
	w := m.listedWorktreeAt(e.wt)
	return w, w.Path != ""
}

// branchRowMoved finds where the row behind a Branches key went when the
// key itself is gone — a worktree left its detached HEAD for a branch, or a
// branch for a detached HEAD: a session sub-row is followed to its session's
// new place, a detached worktree's row to that worktree's branch row.
func (m Model) branchRowMoved(key string) (int, bool) {
	if key == "" {
		return 0, false
	}
	ents := m.branchEntries()
	idx := m.displayIndices(panelBranches)
	if i := strings.LastIndexByte(key, 0); i > 0 {
		if id := domain.SessionID(key[i+1:]); id != "" {
			for di, u := range idx {
				if u < len(ents) && ents[u].sess == id {
					return di, true
				}
			}
		}
	}
	_, wtKey, ok := strings.Cut(key, detachedKeyPrefix)
	if !ok || strings.IndexByte(wtKey, 0) >= 0 {
		return 0, false // not a detached row's key (or one of its sub-rows, handled above)
	}
	for _, w := range m.worktrees {
		if string(model.KeyOf(w.Path)) == wtKey {
			return m.worktreeBranchRow(w.Path)
		}
	}
	return 0, false
}
