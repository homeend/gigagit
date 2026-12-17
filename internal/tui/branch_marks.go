package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// The Branches tab's ◆ marks, the Commits gestures on branches: space marks a
// pair and opens the pair menu the moment the second mark lands, m collects
// any number for the . menu. Both work on branchMarks — bare branch names of
// the LIVE repository in marking order, since the pair menu has a direction
// (first marked = source). The slice is replaced, never edited in place: the
// Model is copied by value. A row shows ◆, not the ◉ of Commits: on a branch
// row ◉ already says "shown in the commit view".

// markableBranch is the branch under the Branches cursor; false on every row
// that is not a branch of the live repository (a heading, a session, a
// review, an overview, a detached worktree, another member's row).
func (m Model) markableBranch() (string, bool) {
	if m.focus != panelBranches {
		return "", false
	}
	b, ok := m.selectedBranch()
	return b.Name, ok
}

func (m Model) branchMarked(name string) bool { return slices.Contains(m.branchMarks, name) }

func (m Model) toggleBranchMark(name string) Model {
	if m.branchMarked(name) {
		var rest []string
		for _, n := range m.branchMarks {
			if n != name {
				rest = append(rest, n)
			}
		}
		m.branchMarks = rest
		return m
	}
	m.branchMarks = append(slices.Clone(m.branchMarks), name)
	return m
}

// pruneBranchMarks drops the marks of branches that are gone, so a later
// branch of the same name does not come back marked. Run wherever a fresh
// branch list lands.
func (m Model) pruneBranchMarks() Model {
	if len(m.branchMarks) == 0 {
		return m
	}
	var live []string
	for _, n := range m.branchMarks {
		if slices.ContainsFunc(m.branches, func(b model.Branch) bool { return b.Name == n }) {
			live = append(live, n)
		}
	}
	m.branchMarks = live
	return m
}

// handleBranchSpaceKey is space on the Branches tab: handleCommitSpaceKey's
// rules over the branch marks.
func (m Model) handleBranchSpaceKey() (tea.Model, tea.Cmd) {
	if !m.opsIdle() {
		return m, nil
	}
	name, ok := m.markableBranch()
	if !ok {
		return m, nil
	}
	if !m.branchMarked(name) && len(m.branchMarks) >= 2 {
		m.statusMsg = i18n.T("2 branches already marked — space a marked one to unmark, esc to unmark all")
		return m, nil
	}
	m = m.toggleBranchMark(name)
	if len(m.branchMarks) == 2 && m.branchMarked(name) {
		return m.openBranchPair(m.branchMarks[0], name)
	}
	return m, nil
}

// branchMarkKey reports the keys that mark on the Branches tab.
func branchMarkKey(key string) bool {
	switch key {
	case " ", "m", "shift+up", "shift+down":
		return true
	}
	return false
}

// growBranchMarks is shift+↑/↓: it marks the cursor's branch and the next
// one in that direction, and moves there. Sub-rows are passed over; a run
// stops at the end of the live repository's branches.
func (m Model) growBranchMarks(down bool) Model {
	if !m.opsIdle() {
		return m
	}
	step := -1
	if down {
		step = 1
	}
	if name, ok := m.markableBranch(); ok && !m.branchMarked(name) {
		m = m.toggleBranchMark(name)
	}
	ents, idx := m.branchEntries(), m.displayIndices(panelBranches)
	for n := m.sel[panelBranches] + step; n >= 0 && n < len(idx) && idx[n] < len(ents); n += step {
		e := ents[idx[n]]
		if e.member != m.liveMember() {
			m.statusMsg = i18n.T("marks stay within one repository")
			return m
		}
		if e.sub() || e.heading || e.br < 0 || e.br >= len(m.branches) {
			continue
		}
		m.sel[panelBranches] = n
		if name := m.branches[e.br].Name; !m.branchMarked(name) {
			m = m.toggleBranchMark(name)
		}
		return m
	}
	return m
}

// openBranchPair opens the pair menu on (marked, selected). It first probes
// whether one branch can fast-forward to the other, so the menu can offer that
// row only when it applies, in the right direction: two ref reads + at most
// two ancestry checks, cheap even on a huge repo.
func (m Model) openBranchPair(marked, selected string) (tea.Model, tea.Cmd) {
	if m.svc != nil {
		m.pairProbe = &pairProbeReq{marked: marked, selected: selected}
		return m, m.loadPairOpsCmd(marked, selected)
	}
	w, _ := m.overlayDims()
	return m.pushLayer(newPairOpPopup(w, marked, selected, branchPairOps())), nil
}

// branchMarksActive: several branches are marked on the focused tab, so d and
// the . menu act on them and not on the cursor's row.
func (m Model) branchMarksActive() bool {
	return m.focus == panelBranches && m.opsIdle() && len(m.branchMarks) >= 2
}

// deleteMarkedBranches asks about, then deletes, every marked branch. The op
// names them all in its question, the ones a filter hides included.
func (m Model) deleteMarkedBranches() (tea.Model, tea.Cmd) {
	nm, cmd := m.startOp(engine.DeleteBranches{Names: slices.Clone(m.branchMarks)})
	nm.pendingMarksClear = true
	return nm, cmd
}

// branchMarksMenu is the whole . menu while several branches are marked.
func (m Model) branchMarksMenu() ([]actionRow, bool) {
	if !m.branchMarksActive() {
		return nil, false
	}
	rows := []actionRow{{
		id:    "branches-delete-marked",
		label: i18n.T("Delete %d marked branches…", len(m.branchMarks)),
		run:   func(m Model) (tea.Model, tea.Cmd) { return m.deleteMarkedBranches() },
	}}
	if len(m.branchMarks) == 2 {
		a, b := m.branchMarks[0], m.branchMarks[1]
		rows = append(rows, actionRow{
			id:    "branches-pair-marked",
			label: i18n.T("Merge, rebase, compare %s and %s…", a, b),
			run:   func(m Model) (tea.Model, tea.Cmd) { return m.openBranchPair(a, b) },
		})
	}
	return append(rows, m.unmarkBranchesRow()), true
}

func (m Model) unmarkBranchesRow() actionRow {
	return actionRow{id: "branches-unmark-all", label: i18n.T("Unmark all branches"), run: func(m Model) (tea.Model, tea.Cmd) {
		m.branchMarks = nil
		return m, nil
	}}
}

// branchMarkHint is the status line's word on the marks, "" with none.
func (m Model) branchMarkHint() string {
	switch n := len(m.branchMarks); n {
	case 0:
		return ""
	case 1:
		return i18n.T("◆ marked: %s", m.branchMarks[0])
	default:
		return i18n.T("◆ %d branches marked", n)
	}
}

// branchMarkRows adds the display rows of marked branches to out.
func (m Model) branchMarkRows(out map[int]bool) {
	if len(m.branchMarks) == 0 {
		return
	}
	ents := m.branchEntries()
	for n, u := range m.displayIndices(panelBranches) {
		if u >= len(ents) {
			continue
		}
		if e := ents[u]; !e.sub() && !e.heading && e.br >= 0 && e.br < len(m.branches) &&
			e.member == m.liveMember() && m.branchMarked(m.branches[e.br].Name) {
			out[n] = true
		}
	}
}
