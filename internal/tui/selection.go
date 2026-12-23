package tui

import "strconv"

// panelSelKey returns a stable identity for the currently-selected row of p,
// so a refresh that reorders or removes rows can restore the selection by
// identity rather than by a now-meaningless index.
// Empty string = no stable identity (out-of-range, empty panel, WIP row).
func (m Model) panelSelKey(p panel) string {
	return m.rowKeyAt(p, m.sel[p])
}

// rowKeyAt returns the stable identity for display row i of panel p.
// i is a display index (0..panelLen(p)-1). Used by restorePanelSel to scan
// the updated list and find a key match.
//
// Implementation note: m.sel[p] is a display index, not a backing index.
// displayIndices(p) maps display positions → backing slice positions (after
// membership filter, text filter, and sort). We resolve i → u (backing) and
// then index the appropriate slice. This ensures identity and length always
// agree with panelLen (which is also len(displayIndices(p))).
//
// Per-panel identity choices:
//   - panelBranches  → Branch.Name (stable across sort/filter)
//   - panelRemotes   → RemoteBranch.Name (e.g. "origin/main")
//   - panelWorktrees → Worktree.Path (absolute path; unique)
//   - panelTags      → Tag.Name
//   - panelFiles     → FileStatus.Path via status.Files[u] (both Files and
//     Staged panels back onto the same status.Files slice; memberOf filters
//     each panel's subset — we index through displayIndices so u is already
//     the correct backing index into that slice)
//   - panelStaged    → same as panelFiles (status.Files[u].Path)
//   - panelCommits   → Commit.Hash via commits[u-wipCount()]; WIP pseudo-rows
//     have no stable hash so they return "" (restore degrades to index-clamp)
//   - panelReflog    → ReflogEntry.Hash (full SHA; stable reflog identity)
//   - panelPreviews  → the saved row's id (derived from the pair; survives a
//     relabel and every refresh); a review sub-row keys as id\x00review
func (m Model) rowKeyAt(p panel, i int) string {
	idx := m.displayIndices(p)
	if i < 0 || i >= len(idx) {
		return ""
	}
	u := idx[i] // backing (or unified-commits) index
	if p == panelFiles && u == reviewRowIdx {
		return "" // the Review row has no file
	}
	switch p {
	case panelBranches:
		return m.listFor(p).Key(u) // entry-aware: a session sub-row keys as name\x00id
	case panelRemotes:
		return m.remoteBranches[u].Name
	case panelWorktrees:
		return m.listFor(p).Key(u) // entry-aware: a session sub-row keys as path\x00id
	case panelTags:
		return m.tags[u].Name
	case panelFiles, panelStaged:
		// Both panels back onto the full m.status.Files slice; displayIndices
		// applies the membership filter (inFilesPanel / inStagedPanel) before
		// returning u, so u is always a valid index into status.Files.
		return m.status.Files[u].Path
	case panelCommits:
		// The unified commit list is: wipRows (0..wipCount-1) ++ commits.
		// WIP pseudo-rows (working tree / staged) have no commit hash;
		// return "" so restore falls back to index-clamping for them.
		if m.isWipRow(u) {
			return ""
		}
		return m.commits[u-m.wipCount()].Hash
	case panelReflog:
		return m.reflog[u].Hash
	case panelPreviews:
		return m.listFor(p).Key(u) // entry-aware: a review sub-row keys as id\x00review
	case panelPRs:
		return strconv.Itoa(m.prs[u].Number)
	}
	return ""
}

// restorePanelSel re-finds key in p's current (post-refresh) list and sets
// m.sel[p] to the matching display index. If key is empty or not found,
// m.sel[p] is clamped to the last valid row (or 0 for an empty panel).
func (m Model) restorePanelSel(p panel, key string) Model {
	n := m.panelLen(p)
	if n == 0 {
		m.sel[p] = 0
		return m
	}
	if key != "" {
		for i := 0; i < n; i++ {
			if m.rowKeyAt(p, i) == key {
				m.sel[p] = i
				return m
			}
		}
	}
	if p == panelBranches {
		if i, ok := m.branchRowMoved(key); ok {
			m.sel[p] = i
			return m
		}
	}
	// Key not found or empty: clamp existing index to valid range.
	if m.sel[p] >= n {
		m.sel[p] = n - 1
	}
	if m.sel[p] < 0 {
		m.sel[p] = 0
	}
	return m
}

// rowAnchor is the cursor's place in panel p by identity: the keys to look
// for, in order, once rows were hidden or shown — the cursor's own row, the
// rows above it (nearest first), then those below — and, on a grouped tab,
// the member it stands in. Only that member's rows are named, so a cursor
// restored from it never crosses into another repository, where the next
// key would act.
type rowAnchor struct {
	keys   []string
	member int
}

func (m Model) rowAnchor(p panel) rowAnchor {
	idx, l := m.displayIndices(p), m.listFor(p)
	member := m.rowMembers(p)
	sel := m.sel[p]
	if sel < 0 || sel >= len(idx) {
		return rowAnchor{member: -1}
	}
	a := rowAnchor{member: member(idx[sel])}
	add := func(i int) bool {
		if member(idx[i]) != a.member {
			return false
		}
		a.keys = append(a.keys, l.Key(idx[i]))
		return true
	}
	for i := sel; i >= 0 && add(i); i-- {
	}
	for i := sel + 1; i < len(idx) && add(i); i++ {
	}
	return a
}

// restoreRowAnchor puts the cursor of panel p on the first of the anchor's
// rows still listed; a member heading is the last resort (its group is
// empty). With none left the cursor is clamped.
func (m Model) restoreRowAnchor(p panel, a rowAnchor) Model {
	idx, l := m.displayIndices(p), m.listFor(p)
	member := m.rowMembers(p)
	at := make(map[string]int, len(idx))
	heading := -1
	for i, u := range idx {
		if member(u) != a.member {
			continue
		}
		if m.groupedPanel(p) && heading < 0 {
			heading = i // a group's first row
			continue
		}
		at[l.Key(u)] = i
	}
	for n, k := range a.keys {
		if n == 1 && p == panelBranches { // the cursor's own row is gone: did it move (a detached worktree's, a session's)?
			if i, ok := m.branchRowMoved(a.keys[0]); ok && member(idx[i]) == a.member {
				m.sel[p] = i
				return m
			}
		}
		if i, ok := at[k]; ok && k != "" {
			m.sel[p] = i
			return m
		}
	}
	if heading >= 0 {
		m.sel[p] = heading // cursorIntoHeadingGroup steps down when there is a row
		return m
	}
	m.sel[p] = max(0, min(m.sel[p], len(idx)-1))
	return m
}

// restoreBranchSel is restorePanelSel for the Branches tab after a refresh: a
// row that is gone leaves the index where it was, but never in another
// member's group (a branch a filter hides once it is no longer checked out).
func (m Model) restoreBranchSel(key string, a rowAnchor) Model {
	m = m.restorePanelSel(panelBranches, key)
	if member, _, _, ok := m.cursorRowMember(panelBranches); ok && a.member >= 0 && member != a.member {
		m = m.restoreRowAnchor(panelBranches, a)
	}
	return m
}

// rowMembers answers which member a backing row of panel p belongs to (0 for
// every row outside a grouped tab), building the entry list once.
func (m Model) rowMembers(p panel) func(u int) int {
	if m.groupedPanel(p) && p == panelBranches {
		ents := m.branchEntries()
		return func(u int) int {
			if u < 0 || u >= len(ents) {
				return -1
			}
			return ents[u].member
		}
	}
	if m.groupedPanel(p) && p == panelWorktrees {
		ents := m.worktreeEntries()
		return func(u int) int {
			if u < 0 || u >= len(ents) {
				return -1
			}
			return ents[u].member
		}
	}
	return func(int) int { return 0 }
}
