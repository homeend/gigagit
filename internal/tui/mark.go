package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// pairOp is one two-branch operation on (marked, selected).
type pairOp struct {
	label   func(marked, selected string) string
	build   func(marked, selected string) engine.Operation // nil when !enabled
	enabled bool
	note    string // shown for disabled entries
	// open, when non-nil, is used instead of build+startOp: the picker calls it
	// to open a view (e.g. the interactive-rebase editor) for (marked, selected).
	open func(m Model, marked, selected string) (Model, tea.Cmd)
	// stacked keeps the picker (and the mark) under what open pushes, so esc
	// there returns to it — a window opened from a popup returns to that
	// popup. The pushed window drops both when it hands off.
	stacked bool
}

// branchPairOps returns the Branches pair operations; the labels spell out the
// direction so marked-vs-selected never carries implicit meaning.
func branchPairOps() []pairOp {
	return []pairOp{
		{
			label: func(marked, selected string) string { return i18n.T("Merge %s into %s", marked, selected) },
			build: func(marked, selected string) engine.Operation {
				return engine.SmartMerge{Source: marked, Target: selected}
			},
			enabled: true,
		},
		{
			label: func(marked, selected string) string { return i18n.T("Rebase %s onto %s", marked, selected) },
			build: func(marked, selected string) engine.Operation {
				return engine.SmartRebase{Branch: marked, Onto: selected}
			},
			enabled: true,
		},
		{
			label:   func(marked, selected string) string { return i18n.T("Interactive rebase %s onto %s", marked, selected) },
			enabled: true,
			open: func(m Model, marked, selected string) (Model, tea.Cmd) {
				return m, m.loadIrebaseCmd(marked, selected)
			},
		},
		{
			label:   func(marked, selected string) string { return i18n.T("Compare %s ↔ %s", marked, selected) },
			enabled: true,
			open: func(m Model, marked, selected string) (Model, tea.Cmd) {
				return m.openBranchCompare(marked, selected)
			},
		},
		{
			// Last: the read-only "what would this merge bring in?" row, right
			// after the other read-only one (Compare). The … says it asks first
			// — show once, show and save, or swap the direction.
			label:   func(marked, selected string) string { return i18n.T("Merge preview %s → %s…", marked, selected) },
			enabled: true,
			open: func(m Model, marked, selected string) (Model, tea.Cmd) {
				return m.openPreviewPairDialog(marked, selected)
			},
		},
		{
			// Two branches that fix the same thing, each measured against a
			// base the user names (no default): saved as ONE comparison and
			// opened at once. The … says it asks for that base first.
			label: func(marked, selected string) string {
				return i18n.T("Symmetric merge preview %s, %s…", marked, selected)
			},
			enabled: true,
			stacked: true,
			open: func(m Model, marked, selected string) (Model, tea.Cmd) {
				return m.openSymmetricBase(marked, selected)
			},
		},
	}
}

// handleMarkKey is the m key: it toggles the cursor row's membership in the
// focused panel's mark set and never opens anything.
func (m Model) handleMarkKey() (tea.Model, tea.Cmd) {
	// Key off the unified list index (the space Key lives in), not backingIndex —
	// for Commits backingIndex is a pure feed index, so Key(backingIndex) would
	// mis-key once WIP rows shift the list (and refuse a WIP row outright).
	key, ok := m.selectedKey(m.focus)
	if !ok {
		return m, nil
	}
	// File panels: m toggles a multi-select set of files (for stashing), kept
	// separate from the single-mark/pair-op machinery used on other panels.
	if m.isFilesPanel(m.focus) {
		if m.fileMarks == nil {
			m.fileMarks = map[string]bool{}
		}
		if m.fileMarks[key] {
			delete(m.fileMarks, key)
		} else {
			m.fileMarks[key] = true
		}
		return m, nil
	}
	// Commits panel: m toggles membership in the compare selection set (◉). The
	// `.` menu then drives Compare or Squash on the selection; the m key itself
	// has no auto-diff — space (handleCommitSpaceKey) is the auto-compare fast
	// path over the same set. A WIP pseudo-row's sentinel key toggles into the
	// same set.
	if m.focus == panelCommits {
		if m.commitCompareSet == nil {
			m.commitCompareSet = map[string]bool{}
		}
		if m.commitCompareSet[key] {
			delete(m.commitCompareSet, key)
		} else {
			m.commitCompareSet[key] = true
		}
		return m, nil
	}
	// Previews tab: m toggles the ◉ compare selection, uncapped and with no
	// auto-diff; the `.` menu compares exactly two (preview_marks.go).
	if m.focus == panelPreviews {
		m, _ = m.togglePreviewMark(0)
		return m, nil
	}
	if name, ok := m.markableBranch(); ok {
		return m.toggleBranchMark(name), nil
	}
	return m, nil
}

// pairProbeReq names the branch pair whose fast-forward probe is in flight;
// only a msg matching Model.pairProbe may open the popup, so a re-pair while
// an older probe runs supersedes it.
type pairProbeReq struct {
	marked, selected string
}

// pairOpsMsg delivers the fast-forward probe for a branch pair; the popup
// opens when it arrives.
type pairOpsMsg struct {
	marked, selected string
	ff               domain.FFPair
}

// loadPairOpsCmd probes the (marked, selected) fast-forward relation off the
// UI thread. A probe error fails open: the popup still opens, just without
// the fast-forward row (the standard ops carry their own guards).
func (m Model) loadPairOpsCmd(marked, selected string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		ff, err := svc.FastForwardPair(context.Background(), marked, selected)
		if err != nil {
			ff = domain.FFPair{}
		}
		return pairOpsMsg{marked: marked, selected: selected, ff: ff}
	}
}

// ffPairOp is the conditional fast-forward row. The probe fixed the
// direction, so the closures ignore the (marked, selected) order.
func ffPairOp(behind, ahead string) pairOp {
	return pairOp{
		label: func(_, _ string) string { return i18n.T("Fast-forward %s to %s", behind, ahead) },
		build: func(_, _ string) engine.Operation {
			return engine.FastForward{Branch: behind, Commit: ahead}
		},
		enabled: true,
	}
}

// markedDisplayIndices returns the display rows of panel p that show ◆: the
// marked branches, or the marked files.
func (m Model) markedDisplayIndices(p panel) map[int]bool {
	out := map[int]bool{}
	if p == panelBranches {
		m.branchMarkRows(out)
	}
	if m.isFilesPanel(p) && len(m.fileMarks) > 0 {
		l := m.listFor(p)
		idx := m.displayIndices(p)
		for n, i := range idx {
			if m.fileMarks[l.Key(i)] {
				out[n] = true
			}
		}
	}
	return out
}
