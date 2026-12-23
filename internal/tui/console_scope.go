package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
)

// A console shows only a session of the repository on screen: one that runs
// in one of its worktrees (the Worktrees sub-rows' rule). Another
// repository's sessions are reached through the ctrl+\ popup, which switches
// to their repository first.

// consoleSwitch is what a repo switch leaves for its snapshot to settle.
type consoleSwitch struct {
	armed bool             // reRoot ran; the console has not been checked against the new repo yet
	open  domain.SessionID // the session the switch was asked for, opened once the repo has loaded
	start *resumeStart     // the listed session the switch was asked for (alt+r), started then
	gen   int              // counts reRoots: tells a switch a call made from one already in flight
}

// inRepo reports whether a session runs in one of this repository's worktrees.
func (m Model) inRepo(info domain.SessionInfo) bool {
	if m.ws != nil {
		_, ok := m.memberAt(info.Dir) // any member's worktree: the workspace is one repository to the walks
		return ok
	}
	return m.isRepoWorktree(info.Dir) // guardedReRoot's rule: the two must agree on what is a switch
}

// repoSessions keeps the sessions of this repository.
func (m Model) repoSessions(list []domain.SessionInfo) []domain.SessionInfo {
	var out []domain.SessionInfo
	for _, info := range list {
		if m.inRepo(info) {
			out = append(out, info)
		}
	}
	return out
}

// hasRepoSessions reports a running session of one kind (terminals or agents)
// in this repository — what alt+a / alt+t cycle.
func (m Model) hasRepoSessions(terminal bool) bool {
	return len(m.sessionRing(terminal)) > 0
}

// openSessionAnywhere opens a session's console; one of another repository's
// sessions switches to that repository first, and its console opens once the
// switch has loaded. ctrl+\ opens over anything, so — like a switch asked
// from the hosted web page — the switch is refused while what is still open
// owns the screen (steerRefusal).
func (m Model) openSessionAnywhere(id domain.SessionID) (Model, tea.Cmd) {
	s, ok := domain.Sessions().Get(id)
	if !ok {
		return m.openConsole(id) // a gone session says so there
	}
	m = m.learnWorktree(s.Info().Dir) // else guardedReRoot learns it: a swap, with no load for the console to wait on
	if r, member := m.memberAt(s.Info().Dir); member && r != m.liveRepo() {
		// Another member's session: an ADOPT into that member (spec §4 —
		// ctrl+\ moves home, as R and a link do), then its console.
		tm, cmd := m.guardedReRoot(s.Info().Dir, false, true)
		nm := tm.(Model)
		if nm.liveRepo() != r {
			return nm, cmd // refused: the status line says why
		}
		nm, open := nm.openConsole(id)
		return nm, tea.Batch(cmd, open)
	}
	if m.inRepo(s.Info()) {
		return m.openConsole(id)
	}
	if m.steerRefusal() != "" {
		m.statusMsg = i18n.T("that session runs in another repository — close what is open first, then open it again")
		return m, nil
	}
	dir := s.Info().Dir
	nm, cmd := m.guardedReRoot(dir, false, true) // an unreachable dir is refused on the status line; a workspace left says so
	m = nm.(Model)
	if m.svc == nil || m.switchTarget != dir {
		return m, cmd // refused: no switch under way
	}
	m.consoleSwitch.open = id
	return m, cmd
}

// settleConsoleAfterSwitch runs when a switch's snapshot has landed (so
// m.worktrees lists the new repository's): the session the switch was asked
// for opens; otherwise a console showing a session the new repository does
// not own closes. The session itself keeps running.
func (m Model) settleConsoleAfterSwitch() (Model, tea.Cmd) {
	tour := m.tour
	m.tour = "" // consumed here (a window field now: the switch reset no longer zeroes it)
	m, cmd := m.settleConsole()
	if tour != "" {
		var show tea.Cmd
		m, show = m.showTour(tour) // the snapshot synced the worktree's overviews first
		cmd = tea.Batch(cmd, show)
	}
	return m, cmd
}

func (m Model) settleConsole() (Model, tea.Cmd) {
	if !m.consoleSwitch.armed {
		return m, nil
	}
	open, start := m.consoleSwitch.open, m.consoleSwitch.start
	m.consoleSwitch = consoleSwitch{}
	m = m.forgetConsoleReturn() // reRoot did; a settle without one too
	if open != "" {
		return m.openConsole(open)
	}
	if start != nil {
		return m.startResume(*start)
	}
	if m.console == nil {
		return m, nil
	}
	s, ok := domain.Sessions().Get(m.console.id)
	if ok && m.inRepo(s.Info()) {
		return m, nil
	}
	if ok {
		info := s.Info()
		m.statusMsg = i18n.T("%s in %s keeps running in its repository — ctrl+\\ brings it back", info.Title(), shortWorktreeName(info.Dir))
	}
	return m.closeConsole(), nil
}
