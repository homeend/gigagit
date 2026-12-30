package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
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

// detachedRowKey handles a key on a detached worktree's Branches row; ok is
// false anywhere else, and for a key the row has no word on (navigation,
// the tab's own keys, the whole-tree keys). enter goes to the worktree's
// HEAD commit, s / ctrl+s to the worktree itself; a key that acts on the
// cursor's BRANCH says there is none rather than doing nothing.
func (m Model) detachedRowKey(key string) (tea.Model, tea.Cmd, bool) {
	if m.topLayer() != nil || m.filterTyping {
		return m, nil, false
	}
	if m.focus != panelBranches && key != "w" && key != "W" {
		return m, nil, false // every key of every panel passes here: no list work for them
	}
	w, ok := m.selectedDetachedWorktree()
	if !ok {
		return m, nil, false
	}
	if m.focus != panelBranches {
		// w / W make a worktree from the Branches selection whatever panel
		// has the keys (canOpenWorktreePopup): the one key to answer here.
		if (key == "w" || key == "W") && m.console == nil && m.filesView == nil && m.stashView == nil {
			m.statusMsg = i18n.T("no branch on this row: the worktree is on a detached HEAD")
			return m, nil, true
		}
		return m, nil, false
	}
	switch key {
	case "enter":
		nm, cmd := m.detachedShowCommits(w)
		return nm, cmd, true
	case "s", "ctrl+s":
		nm, cmd := m.detachedGoToWorktree(w)
		return nm, cmd, true
	case "b", "B", "w", "W", "d", "m", " ", "ctrl+g":
		m.statusMsg = i18n.T("no branch on this row: the worktree is on a detached HEAD")
		return m, nil, true
	}
	return m, nil, false
}

// detachedGoToWorktree is s on the row: gg goes to that worktree, the way
// ctrl+s goes to the one a branch is checked out in.
func (m Model) detachedGoToWorktree(w model.Worktree) (tea.Model, tea.Cmd) {
	if !m.opsIdle() {
		m.statusMsg = i18n.T("an operation is running — switch once it has finished")
		return m, nil
	}
	if samePathTUI(w.Path, m.currentWorktree) {
		m.statusMsg = i18n.T("already in this worktree")
		return m, nil
	}
	return m.guardedReRoot(w.Path, true, true)
}

// detachedShowCommits is enter on the row: the Commits cursor goes to the
// worktree's HEAD commit when the list holds it, as it goes to a branch
// row's tip.
func (m Model) detachedShowCommits(w model.Worktree) (tea.Model, tea.Cmd) {
	if w.Head == "" {
		return m, nil
	}
	// Only a LOADED commit: the feed walks the branches and the viewed
	// tree's HEAD, so another worktree's detached commits (picked there, on
	// no branch) are not in it at any depth — a deep search would page the
	// whole history to say "not found". The status holds for a commit past
	// the loaded page too.
	m, parked := m.uncoverCommits()
	if nm, _, ok := m.gotoLoadedCommit(w.Head); ok {
		return nm, parked
	}
	m.statusMsg = i18n.T("that commit is not in this Commits list: s goes to its worktree, where it shows")
	return m, parked
}

// detachedRowActions are the row's own . menu rows beside the footer's.
func (m Model) detachedRowActions() []actionRow {
	if m.focus != panelBranches {
		return nil
	}
	w, ok := m.selectedDetachedWorktree()
	if !ok {
		return nil
	}
	var rows []actionRow // "Go to worktree" is the footer's s binding (contextBindings)
	if w.Head != "" {
		rows = append(rows, actionRow{id: "detached-show-commits", key: "enter", label: i18n.T("Show commits"), run: func(m Model) (tea.Model, tea.Cmd) {
			return m.detachedShowCommits(w)
		}})
	}
	return rows
}
