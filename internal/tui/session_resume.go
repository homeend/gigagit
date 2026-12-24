package tui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// resumeStart is a listed session on its way back: where it starts and in
// which mode. A switch to another repository carries it (consoleSwitch).
type resumeStart struct {
	row         domain.SessionLogRow
	dir, branch string
	yolo        bool
}

// resume opens or resumes the row under the cursor; other asks for the mode
// it did not have. What cannot be done is said in the window, which stays.
func (p *sessionLogPopup) resume(m Model, other bool) (Model, tea.Cmd) {
	r := p.current()
	if r == nil {
		return m, nil
	}
	switch {
	case r.Run == domain.SessionHere && other:
		p.note = i18n.T("it is running: end it first")
		return m, nil
	case r.Run == domain.SessionHere:
		return p.leave(m).openSessionAnywhere(r.Live)
	case r.Run == domain.SessionElsewhere:
		p.note = i18n.T("it runs in another gg — two agents must not write one conversation")
		return m, nil
	case r.NoResume != "":
		p.note = noResumeText(r)
		return m, nil
	case other && !domain.SwitchesYolo(r.Agent):
		p.note = i18n.T("%s never asks before it acts: it has no other mode", r.Label)
		return m, nil
	}
	rs := resumeStart{row: *r, dir: r.Worktree, branch: r.Branch, yolo: r.Yolo != other}
	if _, _, why := sessionPlace(r.Worktree); why == "" {
		return p.leave(m).resumeSession(rs)
	}
	if _, _, why := sessionPlace(r.RepoPath); why != "" {
		p.note = i18n.T("cannot resume: %s is not reachable from here", r.RepoPath)
		return m, nil
	}
	if !domain.ResumesElsewhere(r.Agent) {
		p.note = i18n.T("cannot resume: its worktree is gone, and %s resumes only there", r.Label)
		return m, nil
	}
	rs.dir, rs.branch = r.RepoPath, ""
	m.modal = &decisionState{
		repo: "", // the prompt names the folder; the row's repository is often not open
		req: engine.DecisionRequest{
			ID:      "session-resume-main",
			Prompt:  i18n.T("The worktree %s is gone. Resume this session in the main checkout %s?", r.Worktree, r.RepoPath),
			Options: []string{"cancel", "resume in main checkout"},
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt == "cancel" || m.topLayer() != layer(p) {
				return m, nil
			}
			return p.leave(m).resumeSession(rs)
		},
	}
	return m, nil
}

// resumeSession goes to the session's repository, then starts it: at once in
// the one on screen, after the adopt in a workspace member, and once the
// switch has loaded in any other.
func (m Model) resumeSession(rs resumeStart) (Model, tea.Cmd) {
	m = m.learnWorktree(rs.dir) // else guardedReRoot learns it: a swap, with no load for the start to wait on
	if r, member := m.memberAt(rs.dir); member {
		if r == m.liveRepo() {
			return m.startResume(rs)
		}
		tm, cmd := m.guardedReRoot(rs.dir, false, true)
		nm := tm.(Model)
		if nm.liveRepo() != r {
			return nm, cmd // refused: the status line says why
		}
		nm, start := nm.startResume(rs)
		return nm, tea.Batch(cmd, start)
	}
	if m.inRepo(domain.SessionInfo{Dir: rs.dir}) {
		return m.startResume(rs)
	}
	if m.steerRefusal() != "" {
		m.statusMsg = i18n.T("that session belongs to another repository — close what is open first, then resume it")
		return m, nil
	}
	tm, cmd := m.guardedReRoot(rs.dir, false, true)
	nm := tm.(Model)
	if nm.svc == nil || nm.switchTarget != rs.dir {
		return nm, cmd // refused: no switch under way
	}
	nm.consoleSwitch.start = &rs
	return nm, cmd
}

// startResume asks for the command's approval when this repository has not
// given it, then starts the session.
func (m Model) startResume(rs resumeStart) (Model, tea.Cmd) {
	plan, err := domain.PlanResume(m.cfg, "tui", rs.row, rs.yolo)
	if err != nil {
		m.statusMsg = i18n.T("cannot resume: %s", err.Error())
		return m, nil
	}
	note := ""
	for _, w := range m.worktrees {
		if domain.SameCheckout(w.Path, rs.dir) && rs.branch != "" && w.HeldBranch() != rs.branch {
			now := w.HeldBranch()
			if now == "" && !w.Detached {
				continue // its HEAD is not known yet
			}
			if now == "" {
				now = i18n.T("(detached HEAD)")
			}
			note = i18n.T("the worktree is on %s now — this session ran on %s", now, rs.branch)
		}
	}
	p := &agentStartPopup{worktree: rs.dir, resume: &plan, note: note,
		pick: config.ToolCommand{Name: plan.Tool.Name, Command: plan.Approve}}
	if m.toolCommandApproved(plan.Approve) {
		nm, cmd := p.start(m, "")
		return nm.(Model), cmd
	}
	p.stage = stageApprove
	return m.pushLayer(p), nil
}

// startResumed is agentStartPopup.start's work for a resumed session.
func startResumed(svc *domain.Service, plan domain.ResumePlan, dir, cwd string, cols, rows int, env []string, url string) (*domain.AgentSession, error) {
	s, err := svc.ResumeSession(context.Background(), plan, dir, cwd, cols, rows, env, url)
	if errors.Is(err, domain.ErrSessionRunning) {
		return nil, errors.New(i18n.T("it runs already"))
	}
	return s, err
}
