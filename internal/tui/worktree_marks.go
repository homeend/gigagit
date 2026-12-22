package tui

import (
	"context"
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// publishedWT is the TUI's current worktree for the session registry
// (domain.PublishSessions reads it from its own goroutine).
var publishedWT atomic.Value // string

func publishedWorktree() string { s, _ := publishedWT.Load().(string); return s }

// publishedView is the worktree the panels show (the fast switch's viewed
// slot; equal to the published worktree when the user is home) — the
// registry lists it beside gg's own so another gg process's guard refuses
// to take it.
var publishedView atomic.Value // string

func publishedViewed() string { s, _ := publishedView.Load().(string); return s }

// worktreeMarkPrefix is the Worktrees-row mark column: ⚑ <agent> for a live
// claim, ⊘ for a reserve, "" otherwise.
func (m Model) worktreeMarkPrefix(path string) string {
	mk, ok := m.worktreeMarks[path]
	if !ok {
		return ""
	}
	s := ""
	if mk.Claim != nil {
		agent := mk.Claim.Agent
		if agent == "" {
			agent = i18n.T("agent")
		}
		s += "⚑ " + agent + "  "
	}
	if mk.Reserved {
		s += "⊘  "
	}
	return s
}

// pausedMark is a worktree's paused-op mark: what stopped there, ✗ when
// conflicts are holding it. "" with nothing paused.
func pausedMark(w model.Worktree) string {
	if w.Conflicted {
		switch w.Paused {
		case "merge":
			return "✗ " + i18n.T("merge conflict")
		case "rebase":
			return "✗ " + i18n.T("rebase conflict")
		case "cherry-pick":
			return "✗ " + i18n.T("cherry-pick conflict")
		case "revert":
			return "✗ " + i18n.T("revert conflict")
		}
	}
	switch w.Paused {
	case "merge":
		return "⑂ " + i18n.T("merge in progress")
	case "rebase":
		return "↻ " + i18n.T("rebase in progress")
	case "cherry-pick":
		return "↻ " + i18n.T("cherry-pick in progress")
	case "revert":
		return "↻ " + i18n.T("revert in progress")
	}
	return ""
}

// branchPausedMark is the mark of the worktree holding branch, its row's word
// on what is going on in there.
func (m Model) branchPausedMark(branch string) string {
	for _, w := range m.worktrees {
		if w.HeldBranch() == branch {
			return pausedMark(w)
		}
	}
	return ""
}

// pausedWorktrees are the worktrees of every open repository with an op paused,
// without the one on screen: its own banner says so.
func (m Model) pausedWorktrees() []model.Worktree {
	var out []model.Worktree
	add := func(wts []model.Worktree) {
		for _, w := range wts {
			if w.Paused != "" && !samePathTUI(w.Path, m.currentWorktree) {
				out = append(out, w)
			}
		}
	}
	add(m.worktrees)
	if m.ws != nil {
		for i, r := range m.ws.members {
			if i != m.ws.live {
				add(r.worktrees)
			}
		}
	}
	return out
}

// pausedWorktreeNotices is one notice per paused worktree elsewhere. It goes by
// itself when the op ends, so there is no "never" to offer.
func pausedWorktreeNotices(m Model) []notice {
	var out []notice
	for _, w := range m.pausedWorktrees() {
		path, name := w.Path, shortWorktreeName(w.Path)
		out = append(out, notice{
			id:      w.PausedNoticeID(),
			repoKey: m.repoHealth.GitCommonDir,
			title:   i18n.T("%s in %s", pausedMark(w), name),
			detail:  []string{path, i18n.T("Another worktree is stopped here; finish or abort it there.")},
			actions: []noticeAction{
				// sourced: a refused switch leaves the notice, a landed one drops it.
				{label: i18n.T("Switch to %s", name), sourced: true, run: func(m Model) (Model, tea.Cmd) {
					nm, cmd := m.guardedReRoot(path, true, true)
					return nm.(Model), cmd
				}},
				{label: i18n.T("Not now (ask again next load)")},
			},
		})
	}
	return out
}

// syncPausedNotices keeps the notices on the worktree lists, whichever load or
// member swap changed them, and blinks for a new one. A dismissal ends with its
// op: the next merge conflict in that worktree is news. Run after every message:
// a list of worktrees is short and a paused one rare.
func (m Model) syncPausedNotices() (Model, tea.Cmd) {
	live := map[string]bool{}
	for _, w := range m.pausedWorktrees() {
		live[w.PausedNoticeID()] = true
	}
	for id := range m.noticeSessionDismissed {
		if strings.HasPrefix(id, model.PausedNoticePrefix) && !live[id] {
			delete(m.noticeSessionDismissed, id)
		}
	}
	want := 0
	for id := range live {
		if !m.noticeSessionDismissed[id] {
			want++
		}
	}
	have, stale := 0, false
	for _, n := range m.notices {
		if strings.HasPrefix(n.id, model.PausedNoticePrefix) {
			have++
			stale = stale || !live[n.id] || m.noticeSessionDismissed[n.id]
		}
	}
	if have == want && !stale {
		return m, nil
	}
	prev := m.noticeIDs()
	return m.rebuildNotices().armBlinkForNew(prev)
}

// worktreeClaimHint puts the selected worktree's claim (or reserve) in the
// bottom bar.
func (m Model) worktreeClaimHint() string {
	if m.focus != panelWorktrees {
		return ""
	}
	e, ok := m.selectedWorktreeEntry()
	if !ok || e.sess != "" || e.task != "" || e.heading || e.member != m.liveMember() || e.wt < 0 || e.wt >= len(m.worktrees) {
		return ""
	}
	mk := m.worktreeMarks[m.worktrees[e.wt].Path]
	if mk.Claim == nil {
		if mk.Reserved {
			return i18n.T("⊘ reserved: agents never take this worktree")
		}
		return ""
	}
	c := mk.Claim
	h := i18n.T("⚑ claimed by %s since %s", c.Agent, c.Since.Local().Format("2006-01-02 15:04"))
	if c.Note != "" {
		h += " · " + c.Note
	}
	return h
}

// worktreeMarkRows are the Worktrees row's reserve / release-claim rows.
func (m Model) worktreeMarkRows(wt model.Worktree) []actionRow {
	if !m.opsIdle() {
		return nil // they read through the gate on the Update goroutine
	}
	path := wt.Path
	mk := m.worktreeMarks[path]
	var rows []actionRow
	if mk.Claim != nil {
		agent := mk.Claim.Agent
		rows = append(rows, actionRow{id: "worktree-release-claim", label: i18n.T("Release claim (%s)", agent),
			run: func(m Model) (tea.Model, tea.Cmd) { return m.confirmReleaseClaim(path, agent), nil }})
	}
	if mk.Reserved {
		rows = append(rows, actionRow{id: "worktree-unreserve", label: i18n.T("Unreserve"),
			run: func(m Model) (tea.Model, tea.Cmd) { return m.setReserved(path, false) }})
	} else {
		rows = append(rows, actionRow{id: "worktree-reserve", label: i18n.T("Reserve (no agents)"),
			run: func(m Model) (tea.Model, tea.Cmd) { return m.setReserved(path, true) }})
	}
	return rows
}

// confirmReleaseClaim asks before taking a worktree away from a live agent.
func (m Model) confirmReleaseClaim(path, agent string) Model {
	dir := shortWorktreeName(path)
	m.modal = &decisionState{
		repo: m.repoTag(),
		req: engine.DecisionRequest{
			ID:      "worktree-release-claim",
			Prompt:  i18n.T("%s is working in %s. Release its claim?", agent, dir),
			Options: []string{"Release", "Cancel"},
		},
		sel: 1, // default highlight = Cancel
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt != "Release" {
				return m, nil
			}
			if _, err := m.svc.ReleaseWorktree(context.Background(), path, "", true); err != nil {
				m.statusMsg = i18n.T("release claim: %s", err.Error())
				return m, nil
			}
			m.statusMsg = i18n.T("released the claim on %s", dir)
			return m.reloadSourcesCmd([]sourceKey{srcWorktrees}, reloadOpts{})
		},
	}
	return m
}

// setReserved writes [agents] reserved through the domain's main-anchored
// config (never m.repoConfigPath, which follows the cwd worktree).
func (m Model) setReserved(path string, on bool) (tea.Model, tea.Cmd) {
	ctx := context.Background()
	ac, cfgPath, err := m.svc.AgentsConfig(ctx)
	if err == nil {
		err = m.svc.SetWorktreeReserved(ctx, cfgPath, ac.Reserved, path, on)
	}
	if err != nil {
		m.statusMsg = i18n.T("reserve: %s", err.Error())
		return m, nil
	}
	return m.reloadSourcesCmd([]sourceKey{srcWorktrees}, reloadOpts{})
}
