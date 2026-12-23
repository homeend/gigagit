package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// killRow ends and removes a session as X does and waits until it has left
// the manager's list — before any message has told the Model.
func killRow(t *testing.T, id domain.SessionID) {
	t.Helper()
	if err := domain.Sessions().KillAndRemove(id); err != nil {
		t.Fatal(err)
	}
	waitRowGone(t, id)
}

// waitRowGone waits until a killed session has left the manager's list.
func waitRowGone(t *testing.T, id domain.SessionID) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := domain.Sessions().Get(id); !ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("session %s was not removed", id)
}

// pumpMsg sends one message through Update and draws the frame, as Bubble Tea does.
func pumpMsg(m Model, msg any) Model {
	nm, _ := m.Update(msg)
	m = nm.(Model)
	_ = m.View()
	return m
}

// onRow puts the cursor of tab p on the row of session id, by hand.
func onRow(t *testing.T, m Model, p panel, id domain.SessionID) Model {
	t.Helper()
	m.focus, m.activeLeftTab = p, p
	for i := range m.panelLen(p) {
		m.sel[p] = i
		if info, ok := m.selectedSession(); ok && info.ID == id {
			return pumpMsg(m, nil)
		}
	}
	t.Fatalf("session %s has no row on the tab", id)
	return m
}

// threeSessions is a workspace of two repositories; the first one's only
// branch holds three sessions, so the next repository's heading follows them.
func threeSessions(t *testing.T) (Model, [3]domain.SessionID) {
	t.Helper()
	m := loadedModel(t)
	m.width, m.height = 160, 50
	installSessionManager(t)
	var ids [3]domain.SessionID
	for i, n := range []string{"A", "B", "C"} {
		ids[i] = startSessionIn(t, m, m.currentWorktree, n)
	}
	m, _ = workspaceOf(t, m)
	return pumpMsg(m, nil), ids
}

// threeSessionsSlowMiddle is threeSessions whose middle session, once killed,
// keeps dying until letDie is called — a shell takes seconds to go.
func threeSessionsSlowMiddle(t *testing.T) (m Model, ids [3]domain.SessionID, letDie func()) {
	t.Helper()
	m = loadedModel(t)
	m.width, m.height = 160, 50
	installSessionManager(t)
	gate := filepath.Join(t.TempDir(), "die")
	ids[0] = startSessionIn(t, m, m.currentWorktree, "A")
	slow, err := m.svc.StartSession(t.Context(), config.ToolCommand{Category: "session", Name: "B", Mode: "session",
		Command: "trap 'while [ ! -e " + gate + " ]; do sleep 0.02; done; exit 0' TERM; echo armed; while :; do sleep 0.02; done"},
		m.currentWorktree, "", 80, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitScreen(t, slow, "armed") // the trap is set
	ids[1] = slow.Info().ID
	ids[2] = startSessionIn(t, m, m.currentWorktree, "C")
	m, _ = workspaceOf(t, m)
	return pumpMsg(m, nil), ids, func() {
		if err := os.WriteFile(gate, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func wantOnSession(t *testing.T, m Model, id domain.SessionID) {
	t.Helper()
	if info, ok := m.selectedSession(); !ok || info.ID != id {
		member, heading, path, _ := m.cursorRowMember(m.focus)
		t.Fatalf("cursor on session %q (ok %v; member %d heading %v path %q), want %q", info.ID, ok, member, heading, path, id)
	}
}

// Serial (all of this file): installs a process-global session manager.
//
// X on the middle of three sessions, then the cursor moved to the last one:
// when the killed session leaves the list the cursor stays on the last one.
// It went to the next repository of the workspace. The same whatever message
// comes first after the removal.
func TestCursorStaysOnItsSessionWhenOneAboveIsRemoved(t *testing.T) {
	for _, p := range []panel{panelBranches, panelWorktrees} {
		for name, first := range map[string]any{"list": sessionsChangedMsg{}, "other": sessionActivityMsg{}} {
			t.Run(name, func(t *testing.T) {
				m, ids, letDie := threeSessionsSlowMiddle(t)
				m = onRow(t, m, p, ids[1])
				m = pumpMsg(m, keyMsg("X"))
				if m.modal == nil {
					t.Fatal("X asked nothing")
				}
				m = pumpMsg(m, keyMsg("up")) // Cancel → Kill
				nm, _ := m.Update(keyMsg("enter"))
				m = nm.(Model)
				m = pumpMsg(m, keyMsg("down"))
				if _, ok := domain.Sessions().Get(ids[1]); !ok {
					t.Fatal("precondition: the killed session left before the cursor moved")
				}
				wantOnSession(t, m, ids[2]) // still dying: the row is listed
				letDie()
				waitRowGone(t, ids[1])
				m = pumpMsg(m, first)
				wantOnSession(t, m, ids[2])
				m = pumpMsg(m, sessionsChangedMsg{})
				wantOnSession(t, m, ids[2])
			})
		}
	}
}

// The key that comes right after the removal, before its message, moves from
// the row the user sees.
func TestKeyAfterARemovalMovesFromTheShownRow(t *testing.T) {
	m, ids := threeSessions(t)
	m = onRow(t, m, panelBranches, ids[2])
	killRow(t, ids[0])
	m = pumpMsg(m, keyMsg("up"))
	wantOnSession(t, m, ids[1])
}

// The cursor's own session goes: the cursor stays under its branch — the
// session below it, for the last one the row above — never in the next
// repository.
func TestCursorOnTheRemovedSessionStaysUnderItsBranch(t *testing.T) {
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m, ids := threeSessions(t)
		m = onRow(t, m, p, ids[1])
		killRow(t, ids[1])
		m = pumpMsg(m, sessionsChangedMsg{})
		wantOnSession(t, m, ids[2])
		killRow(t, ids[2])
		m = pumpMsg(m, sessionsChangedMsg{})
		wantOnSession(t, m, ids[0])
		killRow(t, ids[0])
		m = pumpMsg(m, sessionsChangedMsg{})
		if member, heading, path, ok := m.cursorRowMember(p); !ok || member != 0 || heading || !model.SamePath(path, m.currentWorktree) {
			t.Fatalf("panel %v: cursor on member %d heading %v path %q, want the branch the sessions were under", p, member, heading, path)
		}
	}
}

// x removes an exited session inside the key's own Update: the frame it
// draws already has the cursor under the same branch.
func TestRemoveKeyKeepsTheCursorUnderTheBranch(t *testing.T) {
	m, ids := threeSessions(t)
	m = onRow(t, m, panelBranches, ids[2])
	s, _ := domain.Sessions().Get(ids[2])
	_ = domain.Sessions().Kill(ids[2])
	<-s.Done()
	m = pumpMsg(m, sessionsChangedMsg{})
	wantOnSession(t, m, ids[2])
	m = pumpMsg(m, keyMsg("x"))
	wantOnSession(t, m, ids[1])
}

// A session that starts above the cursor (an agent's worker, gg web) pushes
// the rows down: the cursor goes with its row.
func TestCursorKeepsItsRowWhenASessionStartsAbove(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, other := addWorktree(t, m, "aaa")
	installSessionManager(t)
	home := m.currentWorktree
	m = pumpMsg(m, nil)
	first, second := home, other
	if m.worktreeIndex(other) < m.worktreeIndex(home) {
		first, second = other, home
	}
	low := startSessionIn(t, m, second, "low")
	m = onRow(t, pumpMsg(m, sessionsChangedMsg{}), panelBranches, low)
	high := startSessionIn(t, m, first, "high")
	m = pumpMsg(m, sessionsChangedMsg{})
	wantOnSession(t, m, low)
	// The walks put the cursor on a session's row themselves: that stands.
	m = m.selectSessionRow(high)
	m = pumpMsg(m, sessionsChangedMsg{})
	wantOnSession(t, m, high)
}

// A review that lands on a branch above the cursor adds a row there: the
// cursor goes with its row.
func TestCursorKeepsItsRowWhenAReviewLandsAbove(t *testing.T) {
	m, ids := threeSessions(t)
	m.ws = nil
	m.branches = append([]model.Branch{{Name: "aaa", Hash: "abcdef1234", UnixTime: 1 << 40}}, m.branches...)
	m = onRow(t, m, panelBranches, ids[1])
	m = pumpMsg(m, dataAvailableMsg{source: srcNotes, gen: m.srcGen[srcNotes], value: domain.NoteCounts{
		Reviews: []domain.ReviewHead{{ID: "r1", Branch: "aaa", Commit: "abcdef1234567890"}}}})
	if len(m.branchReviewHeads(m.branches[0])) != 1 {
		t.Fatal("precondition: the review row did not land")
	}
	wantOnSession(t, m, ids[1])
}

// Without a workspace: a branch below the sessions must not take the cursor.
func TestCursorStaysOnItsSessionInASingleRepository(t *testing.T) {
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m, ids := threeSessions(t)
		m.ws = nil
		m.branches = append(m.branches, model.Branch{Name: "zzz"})
		m = onRow(t, m, p, ids[2])
		killRow(t, ids[1])
		m = pumpMsg(m, sessionsChangedMsg{})
		wantOnSession(t, m, ids[2])
		killRow(t, ids[2])
		m = pumpMsg(m, sessionsChangedMsg{})
		wantOnSession(t, m, ids[0])
	}
}

// A headless AI task's ◆ row leaves when the task ends: the cursor on a
// worktree below it goes with its row.
func TestCursorKeepsItsRowWhenATaskAboveEnds(t *testing.T) {
	m := withOneWorktree(launchTestModel(t))
	m.activeLeftTab = panelWorktrees
	below := t.TempDir()
	m.worktrees = append(m.worktrees, model.Worktree{Path: below, Branch: "below"}, model.Worktree{Path: t.TempDir(), Branch: "last"})
	id := submitReview(t, m, "sleep 5")
	for i := range m.panelLen(panelWorktrees) {
		if m.rowKeyAt(panelWorktrees, i) == below {
			m.sel[panelWorktrees] = i
		}
	}
	m = pumpMsg(m, nil)
	if e, ok := m.selectedWorktreeEntry(); !ok || e.sub() || m.worktrees[e.wt].Path != below || m.sel[panelWorktrees] != 2 {
		t.Fatalf("precondition: cursor at %d, entry %+v", m.sel[panelWorktrees], e)
	}
	_ = domain.Tasks().Cancel(id)
	waitTaskState(t, id, taskEndedFn)
	m = pumpMsg(m, nil)
	if e, ok := m.selectedWorktreeEntry(); !ok || e.sub() || m.worktrees[e.wt].Path != below {
		t.Fatalf("cursor at %d (%+v), want the worktree it was on", m.sel[panelWorktrees], e)
	}
}
