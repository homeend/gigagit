package tui

// The session and ◆ task sub-rows of the Branches and Worktrees tabs are read
// live from process-global lists that change between two messages: a killed
// session leaves once its process is gone, an agent starts a worker. A tab's
// cursor is a row NUMBER, so every row leaving or arriving above it put it on
// another row — under the last repository row, in the next repository. The
// Model remembers the lists its cursors were set against (syncSubRows) and,
// when they differ, moves each cursor to where its row went.

import (
	"slices"

	"github.com/homeend/gigagit/internal/domain"
)

// subRowLists is what the sub-rows were built from at the end of the last
// message, and where the cursors of the two tabs stood.
type subRowLists struct {
	sessions []domain.SessionInfo
	tasks    []domain.TaskInfo
	sel      map[panel]int
}

var subRowPanels = [...]panel{panelBranches, panelWorktrees}

func liveSubRows() *subRowLists {
	return &subRowLists{sessions: domain.Sessions().List(), tasks: domain.Tasks().List()}
}

// sameRows reports that both lists give the same sub-rows in the same order.
func (l *subRowLists) sameRows(o *subRowLists) bool {
	return slices.EqualFunc(l.sessions, o.sessions, func(a, b domain.SessionInfo) bool {
		return a.ID == b.ID && a.Dir == b.Dir
	}) && slices.EqualFunc(l.tasks, o.tasks, func(a, b domain.TaskInfo) bool {
		return a.ID == b.ID && a.Worktree == b.Worktree && taskHasRow(a) == taskHasRow(b)
	})
}

// taskHasRow: only a live headless AI task has a ◆ row.
func taskHasRow(t domain.TaskInfo) bool {
	return t.Mode == domain.TaskHeadless && t.State.Live()
}

// rowSessions and rowTasks are the lists the sub-rows are built from: the
// live ones, or those of an earlier moment while syncSubRows reads the rows
// as they were.
func (m Model) rowSessions() []domain.SessionInfo {
	if m.subRowsAsOf != nil {
		return m.subRowsAsOf.sessions
	}
	return domain.Sessions().List()
}

func (m Model) rowTasks() []domain.TaskInfo {
	if m.subRowsAsOf != nil {
		return m.subRowsAsOf.tasks
	}
	return domain.Tasks().List()
}

func (m Model) rowSession(id domain.SessionID) (domain.SessionInfo, bool) {
	if m.subRowsAsOf != nil {
		for _, s := range m.subRowsAsOf.sessions {
			if s.ID == id {
				return s, true
			}
		}
		return domain.SessionInfo{}, false
	}
	s, ok := domain.Sessions().Get(id)
	if !ok {
		return domain.SessionInfo{}, false
	}
	return s.Info(), true
}

func (m Model) rowTask(id domain.TaskID) (domain.TaskInfo, bool) {
	if m.subRowsAsOf != nil {
		for _, t := range m.subRowsAsOf.tasks {
			if t.ID == id {
				return t, true
			}
		}
		return domain.TaskInfo{}, false
	}
	return domain.Tasks().Get(id)
}

// syncSubRows runs before every message, right after its dispatch and at the
// end (what the rest of Update moved is noted there): when the sub-rows changed
// since the last run, each tab's cursor goes with its row. Before, so that no
// key or refresh reads the old row number against the new list; after, so
// that a removal made by the message itself (x) is drawn right. A cursor that
// moved in between was set against the new list and stands. The rows are
// built only when the lists differ: on any other message this costs two list
// reads.
func (m Model) syncSubRows() Model {
	now := liveSubRows()
	if old := m.subRows; old != nil && m.sel != nil && !old.sameRows(now) {
		was := m
		was.subRowsAsOf = old
		for _, p := range subRowPanels {
			if m.sel[p] != old.sel[p] {
				continue
			}
			if a := was.subRowAnchor(p); len(a.keys) > 0 {
				m = m.restoreRowAnchor(p, a)
			}
		}
	}
	now.sel = make(map[panel]int, len(subRowPanels))
	for _, p := range subRowPanels {
		now.sel[p] = m.sel[p]
	}
	m.subRows = now
	return m
}

// subRowAnchor is rowAnchor for a list that lost sub-rows: from a sub-row,
// the ones below it under the same parent come before the rows above, so a
// removed session hands the cursor to the next one of its branch, the last
// one to the row above.
func (m Model) subRowAnchor(p panel) rowAnchor {
	a := m.rowAnchor(p)
	if len(a.keys) == 0 {
		return a
	}
	idx, l, sub := m.displayIndices(p), m.listFor(p), m.subRowAt(p)
	sel := m.sel[p]
	if !sub(idx[sel]) {
		return a
	}
	var below []string
	for i := sel + 1; i < len(idx) && sub(idx[i]); i++ {
		below = append(below, l.Key(idx[i]))
	}
	a.keys = slices.Insert(a.keys, 1, below...)
	return a
}

// subRowAt answers whether a backing row of tab p is a sub-row.
func (m Model) subRowAt(p panel) func(u int) bool {
	if p == panelWorktrees {
		ents := m.worktreeEntries()
		return func(u int) bool { return u >= 0 && u < len(ents) && ents[u].sub() }
	}
	ents := m.branchEntries()
	return func(u int) bool { return u >= 0 && u < len(ents) && ents[u].sub() }
}
