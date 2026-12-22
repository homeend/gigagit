package tui

import (
	"os"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// Test seams for guardedReRoot's environment probes. Production always uses
// the real stat and GOOS; tests override both to fabricate the repairable
// verdict, which needs a foreign-notation path that "exists" (the copyTexts
// seam precedent).
var (
	guardStat = func(p string) error { _, err := os.Stat(p); return err }
	guardGOOS = runtime.GOOS
)

// guardedReRoot checks a switch target before any reRoot teardown. Reachable
// → switch as today. Reachable only under the other environment's path
// notation AND offerRepair (the Worktrees-panel enter site) → repair/cancel
// modal; repair runs engine.RepairWorktree on the translated path and, on
// success, chains the switch through pendingRepairSwitch (the
// pendingPushTags capture-only-on-success pattern, wired in opFinishedMsg).
// Anything else → refuse with a status message, session untouched — never
// the raw chdir crash.
// byUser is the caller's intent for a same-repository swap: the user's own
// key (enter on a worktree row, a typed path, a link confirmed) may park a
// parkable popup; an async or agent-driven switch refuses under any popup.
func (m Model) guardedReRoot(path string, offerRepair, byUser bool) (tea.Model, tea.Cmd) {
	verdict, translated := checkSwitchTarget(guardStat, guardGOOS, path)
	switch verdict {
	case switchOK:
		if m.ws != nil {
			m = m.learnWorktree(path) // a member's worktree its list does not hold yet is still that member's
		}
		if m.home != "" && m.isRepoWorktree(path) {
			// Same repository: a slot swap, then gg's identity follows.
			// Never a reload — the repo-scoped panels, an open diff and
			// the cursors stay.
			nm, ok := m.switchViewBy(path, byUser)
			if !ok {
				return nm, nil
			}
			return nm.adoptView()
		}
		if r, ok := m.memberAt(path); ok && m.inWorkspace() {
			// Another member of the workspace: the member swap, then gg's
			// identity follows — never a reload, the workspace stays open.
			nm, ok := m.switchRepo(r, path, byUser)
			if !ok {
				return nm, nil
			}
			return nm.adoptView()
		}
		left := ""
		if m.ws != nil {
			left = m.ws.name
		}
		tm, cmd := m.reRoot(path)
		if left != "" {
			nm := tm.(Model)
			nm.statusMsg = i18n.T("left workspace %s", left)
			return nm, cmd
		}
		return tm, cmd
	case switchRepairable:
		if offerRepair {
			return m.offerWorktreeRepair(translated), nil
		}
	}
	m.statusMsg = i18n.T("cannot switch: %s is not reachable from here", path)
	return m, nil
}

// offerWorktreeRepair pushes the frontend-only repair/cancel modal for a
// worktree linked under the other environment's notation. "cancel" is LAST
// so abortOption maps esc to a genuine cancel (never-trap).
func (m Model) offerWorktreeRepair(translated string) Model {
	m.modal = &decisionState{
		repo: m.repoTag(),
		req: engine.DecisionRequest{
			ID:      "worktree-cross-env-repair",
			Prompt:  i18n.T("This worktree is linked for another environment. Repair it for this one? It will stop working there until repaired back."),
			Options: []string{"repair", "cancel"},
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt == "repair" {
				m.pendingRepairSwitch = translated
				return m.startOp(engine.RepairWorktree{Path: translated})
			}
			return m, nil
		},
	}
	return m
}

// sessionPlace decides where a session (agent or terminal) for worktree dir
// runs, by the same probe as guardedReRoot. Reachable: in dir (cwd ""). A
// worktree git recorded under the other environment's notation (/mnt/t/…
// seen from Windows): in its translated path, with a note — git inside
// fails until the worktree is repaired, but the files are all there.
// Unreachable: refusal names why.
func sessionPlace(dir string) (cwd, note, refusal string) {
	switch verdict, translated := checkSwitchTarget(guardStat, guardGOOS, dir); verdict {
	case switchOK:
		return "", "", ""
	case switchRepairable:
		return translated, i18n.T("started in %s — git there fails until the worktree is repaired (enter on its Worktrees row)", translated), ""
	}
	return "", "", i18n.T("cannot start here: %s is not reachable from here", dir)
}
