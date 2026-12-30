package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// onRelinkDone ends a reconnect: the window gives way to the repository at
// its new path, or says why nothing moved.
func (m Model) onRelinkDone(msg relinkDoneMsg) (Model, tea.Cmd) {
	if msg.reply != nil {
		if msg.err != nil {
			msg.reply <- webWorkspaceReply{err: msg.err}
			return m, nil
		}
		m = m.clearBehindBlock()
		m.relinkMoved = append(m.relinkMoved, relinkMoved{report: msg.report, reply: msg.reply})
		return m, nil
	}
	if msg.err != nil {
		if layerOf[*relinkPopup](m) == msg.p {
			msg.p.fail(msg.err)
		} else {
			m.statusMsg = relinkErrText(msg.err)
		}
		return m, nil
	}
	m = m.removeLayer(msg.p)
	// The Update tail applies it: at once, or when what runs now has ended.
	m.relinkMoved = append(m.relinkMoved, relinkMoved{report: msg.report})
	return m, nil
}

// relinkMoved is a reconnect the terminal has yet to follow.
type relinkMoved struct {
	report domain.RelinkReport
	reply  chan<- webWorkspaceReply // nil = the terminal asked
}

// relinkForWeb runs the reconnect the page asked for; its answer goes out
// when the terminal has followed.
func (m Model) relinkForWeb(msg webWorkspaceRequestMsg) (Model, tea.Cmd) {
	if len(msg.req.Args) != 2 || m.running {
		msg.reply <- webWorkspaceReply{err: errors.New(i18n.T("an operation is running"))}
		return m, nil
	}
	req := domain.RelinkRequest{OldMain: msg.req.Args[0], NewMain: msg.req.Args[1], ReposState: m.statePath}
	return m, func() tea.Msg {
		rep, err := domain.RelinkRepository(context.Background(), req, nil)
		return relinkDoneMsg{report: rep, err: err, reply: msg.reply}
	}
}

// applyRelinked makes the running gg follow a reconnected repository: its
// sessions, its place in the workspace, the view when it was on screen. The
// repository is read afresh at its new path; no program in it is touched.
func (m Model) applyRelinked(moved relinkMoved) (Model, tea.Cmd) {
	rep := moved.report
	mv := rep.Move
	oldName, name := filepath.Base(mv.OldMain), filepath.Base(mv.NewMain)
	domain.Sessions().MoveDirs(mv.Path, oldName, name) // first: a dropped member has no session to ask about then

	live := m.liveRepo()
	shown := live != nil && (model.SamePath(live.mainPath, mv.OldMain) || model.SamePath(live.mainPath, mv.NewMain))
	worktree := ""
	if shown {
		worktree = m.currentWorktree
		if p, ok := mv.Path(worktree); ok {
			worktree = p
		}
		if st, err := os.Stat(worktree); err != nil || !st.IsDir() {
			worktree = mv.NewMain
		}
	}
	var cmd tea.Cmd
	switch {
	case m.ws != nil:
		if m.ws.openedIn == model.KeyOf(mv.OldMain) {
			m.ws.openedIn = model.KeyOf(mv.NewMain)
		}
		m, cmd = m.reopenWorkspaceMoved(m.relinkedEntry(mv.OldMain, mv.NewMain), mv.NewMain, worktree)
		if shown && worktree == m.homeWorktree() {
			cmd = tea.Batch(cmd, m.webRerootCmd()) // the page's service holds what it read before
		}
	case shown:
		var tm tea.Model
		tm, cmd = m.reRoot(worktree)
		m = tm.(Model)
	}
	m.statusMsg = i18n.T("%s is now %s", oldName, name)
	if oldName == name { // moved to another folder under its name
		m.statusMsg = i18n.T("%s is now %s", oldName, mv.NewMain)
	}
	if moved.reply != nil {
		moved.reply <- webWorkspaceReply{reply: domain.WorkspaceReply{Status: m.statusMsg, Left: rep.Left}}
		return m, cmd
	}
	if left := relinkLeftLines(rep.Left); len(left) > 0 {
		m = m.pushLayer(&relinkPopup{old: mv.OldMain, state: relinkReported, left: append([]string{m.statusMsg, ""}, left...)})
	}
	return m, cmd
}

// relinkedEntry is the open workspace as the reconnect left it on disk; one
// that is not there any more is taken from the screen.
func (m Model) relinkedEntry(oldMain, newMain string) workspace.Entry {
	if e, ok := workspace.Find(workspace.Load(m.workspacesPath()), m.ws.name); ok {
		return e
	}
	e := workspace.Entry{Name: m.ws.name, SettingsRepo: m.ws.settings}
	for _, r := range m.ws.members {
		p := r.mainPath
		if model.SamePath(p, oldMain) {
			p = newMain
		}
		_ = e.Add(p) // refuses one already there: two members that became one
	}
	return e
}

// relinkLeftLines says what stayed at the old path, and why.
func relinkLeftLines(left []domain.RelinkLeft) []string {
	var out []string
	for _, l := range left {
		switch l.Reason {
		case domain.RelinkConfigKept:
			out = append(out, i18n.T("The new path already has a private config. The old one was left at %s.", l.Path))
		case domain.RelinkConfigShared:
			out = append(out, i18n.T("Another repository uses the same private config, so it was copied. The old one stays at %s.", l.Path))
		case domain.RelinkNewerGG:
			out = append(out, i18n.T("%s was written by a newer gg and was left as it is.", l.Path))
		case domain.RelinkDocsShared:
			out = append(out, i18n.T("Another repository may own the session documents in %s, so they were left there.", l.Path))
		case domain.RelinkDocsInUse:
			out = append(out, i18n.T("Another running gg shows the session documents in %s, so they were left there. Reconnect the repository in that gg too and they follow.", l.Path))
		case domain.RelinkSubmodules:
			out = append(out, i18n.T("If you opened its submodules as repositories of their own, what gg saved for those stays under the old path."))
		case domain.RelinkWorktreeRepair:
			out = append(out, i18n.T("git could not repair the link of the worktree %s: %s", l.Path, l.Detail))
		default:
			out = append(out, i18n.T("%s could not be carried over: %s", l.Path, l.Detail))
		}
	}
	return out
}
