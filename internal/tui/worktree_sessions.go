package tui

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

type wtEntry struct {
	wt      int // index into its member's worktree list (-1 on a heading)
	sess    domain.SessionID
	task    domain.TaskID // a live headless AI task (a ◆ row)
	member  int           // the workspace member the row belongs to (0 with no workspace)
	heading bool          // a member heading row (workspace_rows.go): never selectable
}

// sub reports a sub-row (an agent session or a ◆ task), not a worktree.
func (e wtEntry) sub() bool { return e.sess != "" || e.task != "" }

// worktreeEntries is the Worktrees list in display order: each worktree
// followed by its agent sessions (this repo's only — other repos' sessions
// live in the ctrl+\ popup).
func (m Model) worktreeEntries() []wtEntry {
	if m.ws != nil {
		ents, _, _ := m.groupedWorktreeEntries()
		return ents
	}
	byDir := map[string][]domain.SessionInfo{}
	for _, info := range m.rowSessions() {
		byDir[filepath.Clean(info.Dir)] = append(byDir[filepath.Clean(info.Dir)], info)
	}
	tasks := m.rowTasks()
	out := make([]wtEntry, 0, len(m.worktrees))
	for i, w := range m.worktrees {
		out = append(out, wtEntry{wt: i})
		for _, info := range byDir[filepath.Clean(w.Path)] {
			out = append(out, wtEntry{wt: i, sess: info.ID})
		}
		for _, info := range tasks {
			if taskHasRow(info) && domain.SameCheckout(info.Worktree, w.Path) {
				out = append(out, wtEntry{wt: i, task: info.ID})
			}
		}
	}
	return out
}

// sessionRowText is the Worktrees sub-row: indented under the worktree's
// two-column marker.
func sessionRowText(info domain.SessionInfo) string { return "  " + sessionRowBody(info) }

// sessionTopicText is what follows a session row's state: what the session is
// about, when the history knows it. It comes last and whole: a narrow panel
// cuts it, never the state, and the cut row's tooltip shows all of it. The
// lists add it in Row, never to the text a / filter matches: a title that
// arrives in the background would bring rows in or out under the cursor.
func sessionTopicText(id domain.SessionID) string {
	if id == "" {
		return ""
	}
	if topic := sanitizeLine(domain.SessionTopic(id)); topic != "" {
		return "  " + topic
	}
	return ""
}

// sessionRowBody is a session sub-row without its indent: "└ ● label  running
// 12s" / "└ ○ label  exited (0)". The Branches tab indents it to its gutter.
func sessionRowBody(info domain.SessionInfo) string {
	if info.State == domain.SessionExited {
		return "└ ○ " + info.Title() + "  " + i18n.T("exited (%d)", info.ExitCode)
	}
	// The row is narrow: a known activity replaces the running age.
	if act := sessionActivityText(info.ID); act != "" {
		return "└ ● " + info.Title() + "  " + act
	}
	return "└ ● " + info.Title() + "  " + i18n.T("running %s", formatElapsed(time.Since(info.Started)))
}

// brEntry is one Branches row: a branch, or an agent session running in the
// worktree that branch is checked out in (a sub-row under it).
type brEntry struct {
	br     int // index into its member's branch list (-1 on a heading)
	sess   domain.SessionID
	review string // an AI review of the branch's current tip: its note id
	// overview is a permanent overview of the branch's current tip: its id.
	overview string
	member   int // the workspace member the row belongs to (0 with no workspace)
	// wt is the worktree a DETACHED row stands for, and of the session
	// sub-rows under it: a worktree on a detached HEAD has no branch to hang
	// its sessions under, so it gets a row of its own (br is -1 on these).
	wt      string
	heading bool // a member heading row (workspace_rows.go): never selectable
}

// sub reports a sub-row (a session, a review or an overview), not a branch.
func (e brEntry) sub() bool { return e.sess != "" || e.review != "" || e.overview != "" }

// detached reports the row of a worktree on a detached HEAD (not one of the
// session sub-rows under it): no branch, so every branch action refuses it.
func (e brEntry) detached() bool { return e.wt != "" && !e.sub() }

// detachedWorktrees are the worktrees no branch row stands for: not bare,
// and holding no branch (HeldBranch — a paused rebase of a branch keeps that
// branch's row). One whose HEAD is not known yet (domain.WorktreeAt) is not
// called detached. In worktree-list order.
func (m Model) detachedWorktrees() []model.Worktree {
	var out []model.Worktree
	for _, w := range m.worktrees {
		if !w.Bare && w.HeldBranch() == "" && (w.Detached || w.Head != "") {
			out = append(out, w)
		}
	}
	return out
}

// branchEntries is the Branches list in display order: each branch followed
// by the sessions of its worktree (worktreePathOf — the same lookup the row's
// path marker uses, so a sub-row appears exactly under a row that names a
// checkout), after one row per worktree on a detached HEAD with ITS
// sessions. Sessions only: ◆ tasks stay on the Worktrees and Headless tabs.
func (m Model) branchEntries() []brEntry {
	if m.ws != nil {
		ents, _, _ := m.groupedBranchEntries()
		return ents
	}
	byDir := map[string][]domain.SessionInfo{}
	for _, info := range m.rowSessions() {
		byDir[filepath.Clean(info.Dir)] = append(byDir[filepath.Clean(info.Dir)], info)
	}
	out := make([]brEntry, 0, len(m.branches))
	// The detached worktrees lead the list (displayIndicesBase pins them
	// there under every sort), each with its sessions.
	for _, w := range m.detachedWorktrees() {
		out = append(out, brEntry{br: -1, wt: w.Path})
		for _, info := range byDir[filepath.Clean(w.Path)] {
			out = append(out, brEntry{br: -1, wt: w.Path, sess: info.ID})
		}
	}
	for i, b := range m.branches {
		out = append(out, brEntry{br: i})
		if len(byDir) > 0 {
			if path, ok := m.worktreePathOf(b.Name); ok {
				for _, info := range byDir[filepath.Clean(path)] {
					out = append(out, brEntry{br: i, sess: info.ID})
				}
			}
		}
		// The AI reviews of the branch's current tip (branch_reviews.go).
		for _, r := range m.branchReviewHeads(b) {
			out = append(out, brEntry{br: i, review: r.ID})
		}
		// The permanent overviews of the branch's current tip (commit_overview_rows.go).
		for _, o := range m.branchOverviewHeads(b) {
			out = append(out, brEntry{br: i, overview: o.ID})
		}
	}
	return out
}

// selectedSession resolves a session sub-row under the cursor of the focused
// tab — Worktrees or Branches, which both interleave them.
func (m Model) selectedSession() (domain.SessionInfo, bool) {
	var id domain.SessionID
	switch m.focus {
	case panelWorktrees:
		e, ok := m.selectedWorktreeEntry()
		if !ok {
			return domain.SessionInfo{}, false
		}
		id = e.sess
	case panelBranches:
		e, ok := m.selectedBranchEntry()
		if !ok {
			return domain.SessionInfo{}, false
		}
		id = e.sess
	}
	if id == "" {
		return domain.SessionInfo{}, false
	}
	s, ok := domain.Sessions().Get(id)
	if !ok {
		return domain.SessionInfo{}, false
	}
	return s.Info(), true
}

func (m Model) selectedBranchEntry() (brEntry, bool) {
	idx := m.displayIndices(panelBranches)
	sel := m.sel[panelBranches]
	if sel < 0 || sel >= len(idx) {
		return brEntry{}, false
	}
	ents := m.branchEntries()
	if idx[sel] >= len(ents) {
		return brEntry{}, false
	}
	return ents[idx[sel]], true
}

func (m Model) selectedWorktreeEntry() (wtEntry, bool) {
	idx := m.displayIndices(panelWorktrees)
	sel := m.sel[panelWorktrees]
	if sel < 0 || sel >= len(idx) {
		return wtEntry{}, false
	}
	ents := m.worktreeEntries()
	if idx[sel] >= len(ents) {
		return wtEntry{}, false
	}
	return ents[idx[sel]], true
}

// taskSubRowText is "  └ ◆ review a1b2c3d..9f8e7d6  queued": the kind,
// then the key's target.
func taskSubRowText(info domain.TaskInfo) string {
	target := info.Key
	if _, t, ok := strings.Cut(info.Key, " — "); ok {
		target = t
	}
	state := taskStateLabel(info.State)
	if info.State != domain.TaskQueued && !info.Started.IsZero() {
		state += " " + formatElapsed(time.Since(info.Started))
	}
	return "  └ ◆ " + taskKindLabel(info.Kind) + " " + target + "  " + state
}

// selectedTask resolves a ◆ row under the Worktrees cursor — only while that
// tab is focused: the cursor is per tab, and a ◆ row parked under it must not
// act from the Branches tab (which lists no tasks).
func (m Model) selectedTask() (domain.TaskInfo, bool) {
	if m.focus != panelWorktrees {
		return domain.TaskInfo{}, false
	}
	e, ok := m.selectedWorktreeEntry()
	if !ok || e.task == "" {
		return domain.TaskInfo{}, false
	}
	return domain.Tasks().Get(e.task)
}
