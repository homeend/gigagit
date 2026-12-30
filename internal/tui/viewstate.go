package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// point is a cell coordinate on the rendered screen (x = column, y = row).
type point struct{ x, y int }

// layoutGeom is the panel geometry renderInterface draws with. boxH holds each
// panel's box height under the current layout; a panel missing from the map
// (or 0) is not visible at this terminal size. pos holds each visible panel's
// top-left corner (the header occupies screen row 0).
type layoutGeom struct {
	w, h, bodyH   int
	leftW, rightW int
	boxH          map[panel]int
	pos           map[panel]point
}

// layout computes panel geometry for the current terminal size. It is the
// single source of truth shared by renderInterface and the paging keys, so
// rendering and navigation can never disagree about a panel's viewport.
func (m Model) layout() layoutGeom {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	bodyH := h - 3
	if bodyH < 6 {
		bodyH = 6
	}
	g := layoutGeom{w: w, h: h, bodyH: bodyH, boxH: map[panel]int{}, pos: map[panel]point{}}

	// Narrow terminals: a single commits column.
	if w < 40 {
		g.rightW = w
		g.boxH[panelCommits] = bodyH
		g.pos[panelCommits] = point{0, 1}
		return g
	}

	leftW := w / 3
	if leftW < 16 {
		leftW = 16
	}
	if leftW > w-24 {
		leftW = w - 24
	}
	g.leftW, g.rightW = leftW, w-leftW

	// Left column: the Branches/Worktrees tab slot, the middle slot (Files OR
	// Tags — whichever is active), and Staged. Each bordered box needs >=3 rows;
	// a short terminal drops Staged. The inactive top tab, the inactive middle
	// tab, and a dropped Staged get no boxH entry (0 ⇒ hidden everywhere;
	// panelAt/render skip boxH<=0) but keep their state. Keying the middle box on
	// m.middleTab() (not always panelFiles) means page steps, windowing, and
	// mouse hit-testing all resolve to whichever tab is on screen.
	mid := m.middleTab()
	bt := m.bottomTab()
	if bodyH >= 12 {
		h1 := bodyH / 3
		h2 := bodyH / 3
		g.boxH[m.activeLeftTab] = h1
		g.boxH[mid] = h2
		g.boxH[bt] = bodyH - h1 - h2
		g.pos[m.activeLeftTab] = point{0, 1}
		g.pos[mid] = point{0, 1 + h1}
		g.pos[bt] = point{0, 1 + h1 + h2}
	} else {
		h1 := bodyH / 2
		g.boxH[m.activeLeftTab] = h1
		g.boxH[mid] = bodyH - h1
		g.pos[m.activeLeftTab] = point{0, 1}
		g.pos[mid] = point{0, 1 + h1}
	}
	// Maximize: a pinned left panel takes the whole left column; the others hide
	// (boxH/pos deleted ⇒ boxH==0, which render/hit-test/paging all skip). Driven
	// off the logical left-panel set so a pin never zeroes a panel reachability
	// still depends on. Commits geometry is untouched. The Contains guard keeps
	// the block correct if the pinned panel ever falls out of the visible set
	// (e.g. a future writer switches the active tab without re-pinning): rather
	// than match nothing and delete every left box (blank column), fall through
	// to the normal split.
	if m.leftMaxed && slices.Contains(m.leftColumnPanels(), m.leftMax) {
		for _, p := range m.leftColumnPanels() {
			if p == m.leftMax {
				g.boxH[p] = bodyH
				g.pos[p] = point{0, 1}
			} else {
				delete(g.boxH, p)
				delete(g.pos, p)
			}
		}
	}

	g.boxH[panelCommits] = bodyH
	g.pos[panelCommits] = point{leftW, 1}

	// Fullscreen: a ctrl+t-pinned panel takes the entire body — both columns. Runs
	// last so it overrides both the normal split and a t column-pin underneath
	// (which stays set: dropping fullscreen returns to it). fullMaxActive
	// carries the stale-pin fallback and yields to the files view / stash list
	// / file preview, which need their own column.
	if m.fullMaxActive() {
		for _, p := range append(m.leftColumnPanels(), panelCommits) {
			if p != m.fullMax {
				delete(g.boxH, p)
				delete(g.pos, p)
			}
		}
		g.boxH[m.fullMax] = bodyH
		g.pos[m.fullMax] = point{0, 1}
		if m.fullMax == panelCommits {
			g.leftW, g.rightW = 0, w
		} else {
			g.leftW, g.rightW = w, 0
		}
	}
	// ctrl+t in F's window, or on a focused commit tree: the files view spans
	// the whole body (no Commits column; the render skips a right column whose
	// box is gone). A commit tree yields it while focus is on the commit list
	// or a preview — the keyboard is never on a hidden column.
	if m.filesView != nil && m.filesFull && (m.inWorktreeFiles() || m.filesTreeFocused) {
		delete(g.boxH, panelCommits)
		delete(g.pos, panelCommits)
		g.leftW, g.rightW = w, 0
	}
	// ctrl+t on a focused file preview: the preview (the right column) spans
	// the whole body and the file list hides.
	if m.previewMaximized() {
		g.leftW, g.rightW = 0, w
		g.pos[panelCommits] = point{0, 1}
	}

	return g
}

// panelRowsCap is how many data rows panel p can display right now (0 when the
// layout hides it). Mirrors renderPanel: box height minus borders (2) minus
// the label line (1).
func (m Model) panelRowsCap(p panel) int {
	n := m.layout().boxH[p] - 3
	if n < 0 {
		n = 0
	}
	return n
}

// pageStep is the pgup/pgdown jump: 25% of the focused panel's viewport,
// at least 1 row.
func (m Model) pageStep() int {
	s := m.panelRowsCap(m.focus) / 4
	if s < 1 {
		s = 1
	}
	return s
}

// sortMode is a panel's display order. Cycled by the `o` key.
type sortMode int

const (
	sortDefault sortMode = iota // git's emission order
	sortNameAsc
	sortNameDesc
	sortDateAsc
	sortDateDesc
	sortModeCount
)

// String is the label suffix; empty for the default order.
func (s sortMode) String() string {
	switch s {
	case sortNameAsc:
		return i18n.T("name") + "↑"
	case sortNameDesc:
		return i18n.T("name") + "↓"
	case sortDateAsc:
		return i18n.T("date") + "↑"
	case sortDateDesc:
		return i18n.T("date") + "↓"
	}
	return ""
}

// panelList is the per-panel contract behind generic filtering and sorting.
// Each panel implements its own semantics for name and date; the pipeline
// never inspects concrete types. Row(i) must be the display text of backing
// element i (the existing row builders are 1:1 with their slices).
type panelList interface {
	Len() int
	Row(i int) string  // display text (also the filter-match target, unless haystacker)
	Name(i int) string // what "sort by name" means for THIS panel
	Date(i int) int64  // what "sort by date" means for THIS panel (unix; 0 = unknown)
	Key(i int) string  // stable identity of backing element i (mark survival)
}

// haystacker is an optional panelList capability: a search-match string distinct
// from the displayed Row(i). The Commits panel uses it so the trimmed, id-less
// row can still be searched by full commit id or full branch name.
type haystacker interface{ Haystack(i int) string }

// textRevealer is an optional panelList capability: a compact text-only reveal
// string for the tooltip (no positional decoration like the commit graph, no
// fixed-width padding). When present, the tooltip draws this instead of the raw
// display row once it has decided the row is reveal-worthy.
type textRevealer interface{ TextReveal(i int) string }

// fullRower is an optional panelList capability: a parallel row whose content is
// fully un-elided, shown by the reveal tooltip when it differs from Row(i).
type fullRower interface{ Full(i int) string }

// pinned is an optional panelList capability: rows that stay at the top of
// the list, in backing order, whatever the sort mode.
type pinned interface{ Pinned(i int) bool }

// parented is an optional panelList capability: the backing index of row i's
// parent element for lookups that are per PARENT, not per row — the branch
// filter slots' hidden verdicts are per branch, and a session sub-row shares
// its branch's verdict.
type parented interface{ Parent(i int) int }

// branchList is entry-based like worktreeList: each branch row is followed by
// one row per agent session running in the worktree it is checked out in
// (branchEntries). A session row's Name and Date are its branch's, so the
// stable sort keeps it directly under its parent; backingIndex refuses it.
type branchList struct {
	groups [][]model.Branch // per member (one group with no workspace); an entry's br indexes its member's
	ents   []brEntry
	rows   []string // one per entry
}

// branch is the branch behind entry i (the zero value on a heading).
func (l branchList) branch(i int) model.Branch {
	e := l.ents[i]
	if e.heading || e.member >= len(l.groups) || e.br < 0 || e.br >= len(l.groups[e.member]) {
		return model.Branch{}
	}
	return l.groups[e.member][e.br]
}

func (l branchList) Len() int         { return len(l.ents) }
func (l branchList) Row(i int) string { return l.rows[i] + sessionTopicText(l.ents[i].sess) }
func (l branchList) Name(i int) string {
	if l.ents[i].heading {
		return l.rows[i]
	}
	return l.branch(i).Name
}
func (l branchList) Date(i int) int64 { return l.branch(i).UnixTime }
func (l branchList) Parent(i int) int { return l.ents[i].br }

// Pinned: a detached worktree's row and its sub-rows stay above the sorted
// branches — they have no branch name or tip date to sort by.
func (l branchList) Pinned(i int) bool { return l.ents[i].wt != "" }
func (l branchList) Key(i int) string {
	if l.ents[i].heading {
		return headingKeyPrefix + l.rows[i]
	}
	k := memberKeyPrefix(l.ents[i].member) + l.branch(i).Name // every member has a main: another member's key is qualified
	if wt := l.ents[i].wt; wt != "" {
		// A detached worktree's row: keyed by its checkout (no branch name,
		// and two such rows must not share a key). \x00 cannot start a ref.
		k = memberKeyPrefix(l.ents[i].member) + detachedKeyPrefix + string(model.KeyOf(wt))
	}
	if s := l.ents[i].sess; s != "" {
		k += "\x00" + string(s)
	}
	if r := l.ents[i].review; r != "" {
		k += "\x00" + r
	}
	if o := l.ents[i].overview; o != "" {
		k += "\x00" + o
	}
	return k
}

// Haystack: a branch and its session sub-rows match as one unit — the branch
// row plus every sub-row's text — so a / filter never strands a sub-row
// without its parent, and a query naming a session keeps the branch it runs
// under in view.
func (l branchList) Haystack(i int) string {
	p := i
	for p > 0 && l.ents[p].sub() {
		p--
	}
	var sb strings.Builder
	sb.WriteString(l.rows[p])
	for q := p + 1; q < len(l.ents) && l.ents[q].sub(); q++ {
		sb.WriteByte(' ')
		sb.WriteString(l.rows[q])
	}
	return sb.String()
}

// headingKeyPrefix starts the Key of a grouped tab's member heading row.
const headingKeyPrefix = "\x00heading:"

// detachedKeyPrefix starts (after the member prefix) the Key of a detached
// worktree's Branches row.
const detachedKeyPrefix = "\x00wt:"

// memberKeyPrefix qualifies a grouped row's key by its member, so two
// members' `main` rows never restore onto each other; the first member's
// (and the single repository's) keys stay bare.
func memberKeyPrefix(member int) string {
	if member == 0 {
		return ""
	}
	return strconv.Itoa(member) + "\x00"
}

type remoteBranchList struct {
	items []model.RemoteBranch
	rows  []string
}

func (l remoteBranchList) Len() int          { return len(l.items) }
func (l remoteBranchList) Row(i int) string  { return l.rows[i] }
func (l remoteBranchList) Name(i int) string { return l.items[i].Name }
func (l remoteBranchList) Date(i int) int64  { return l.items[i].UnixTime }
func (l remoteBranchList) Key(i int) string  { return l.items[i].Name }

// worktreeList is entry-based: each worktree row is followed by one row per
// agent session running in it (worktreeEntries). A session row's Name and
// Date are its worktree's, so the stable sort keeps it directly under its
// parent; backingIndex maps entries back to m.worktrees and refuses session
// rows, the Commits WIP pseudo-row precedent.
type worktreeList struct {
	groups [][]model.Worktree // per member (one group with no workspace); an entry's wt indexes its member's
	ents   []wtEntry
	rows   []string         // one per entry
	times  map[string]int64 // HEAD sha -> committer time
}

// worktree is the worktree behind entry i (the zero value on a heading).
func (l worktreeList) worktree(i int) model.Worktree {
	e := l.ents[i]
	if e.heading || e.member >= len(l.groups) || e.wt < 0 || e.wt >= len(l.groups[e.member]) {
		return model.Worktree{}
	}
	return l.groups[e.member][e.wt]
}

func (l worktreeList) Len() int         { return len(l.ents) }
func (l worktreeList) Row(i int) string { return l.rows[i] + sessionTopicText(l.ents[i].sess) }
func (l worktreeList) Name(i int) string {
	if l.ents[i].heading {
		return l.rows[i]
	}
	w := l.worktree(i)
	if b := w.HeldBranch(); b != "" {
		return b
	}
	return w.Path // detached/bare fall back to the path
}
func (l worktreeList) Date(i int) int64 { return l.times[l.worktree(i).Head] }
func (l worktreeList) Key(i int) string {
	if l.ents[i].heading {
		return headingKeyPrefix + l.rows[i]
	}
	k := memberKeyPrefix(l.ents[i].member) + l.worktree(i).Path
	if s := l.ents[i].sess; s != "" {
		k += "\x00" + string(s)
	}
	if t := l.ents[i].task; t != "" {
		k += "\x00" + string(t)
	}
	return k
}

// Haystack: a worktree and its sub-rows match as one unit — the worktree row
// plus every sub-row's text — so a / filter never strands a sub-row without
// its parent, and a query naming a session keeps the worktree it runs in
// (the Branches tab's rule).
func (l worktreeList) Haystack(i int) string {
	p := i
	for p > 0 && l.ents[p].sub() {
		p--
	}
	var sb strings.Builder
	sb.WriteString(l.rows[p])
	for q := p + 1; q < len(l.ents) && l.ents[q].sub(); q++ {
		sb.WriteByte(' ')
		sb.WriteString(l.rows[q])
	}
	return sb.String()
}

type tagList struct {
	items []model.Tag
	rows  []string
}

func (l tagList) Len() int          { return len(l.items) }
func (l tagList) Row(i int) string  { return l.rows[i] }
func (l tagList) Name(i int) string { return l.items[i].Name }
func (l tagList) Date(i int) int64  { return 0 } // no per-tag date in v1; git default order is newest-first
func (l tagList) Key(i int) string  { return l.items[i].Name }

type statusList struct {
	files []model.FileStatus
	p     panel // Files vs Staged — drives which status byte fileGlyph shows
	root  string
	mtime map[int]int64  // dedupes os.Stat within one sort pass; 0 = unknown (sorts last)
	notes map[string]int // NoteCounts.ByPath: the trailing ◆N badge (display only); nil = no badges
	// review is the Files panel's Review row (backing index reviewRowIdx);
	// reviewed marks the files a current working review matches (✎).
	review   string
	reviewed map[string]bool
}

func (l statusList) Len() int { return len(l.files) }

// Row is built lazily per index (not precomputed for all files in listFor) so the
// many idx-only callers per keystroke — displayIndices, marks, nav, the mouse
// hit-test — never materialize 40k strings. Matches the old statusRows format.
//
// The ◆N note badge is DISPLAY ONLY: Haystack below feeds the / filter the
// unbadged text, so typing a digit never matches a file because of its note
// count. With no notes the badge is "" and the row is byte-identical to before.
func (l statusList) Row(i int) string {
	if i < 0 {
		return l.review
	}
	mark := ""
	if l.reviewed[l.files[i].Path] {
		mark = " ✎"
	}
	return l.Haystack(i) + mark + noteBadge(l.notes[l.files[i].Path])
}

// Haystack is the filter-match text: the row WITHOUT its note badge.
func (l statusList) Haystack(i int) string {
	if i < 0 {
		return ""
	}
	return fmt.Sprintf("%c %s", fileGlyph(l.p, l.files[i]), l.files[i].Path)
}
func (l statusList) Name(i int) string {
	if i < 0 {
		return ""
	}
	return l.files[i].Path
}
func (l statusList) Key(i int) string { return l.Name(i) }
func (l statusList) Date(i int) int64 {
	if i < 0 {
		return 0
	}
	if t, ok := l.mtime[i]; ok {
		return t
	}
	var t int64
	if fi, err := os.Stat(filepath.Join(l.root, l.files[i].Path)); err == nil {
		t = fi.ModTime().Unix()
	}
	// value receiver: writing through the shared map backing store is intentional
	l.mtime[i] = t
	return t
}

type commitList struct {
	items  []model.Commit
	m      *Model // source for lazy per-index row/full/text/haystack (built on demand, not all-n per frame)
	identW int    // shared identity-column width
}

// commitList spans the unified Commits space: the WIP pseudo-rows (the first
// wipCount entries) followed by the real feed. Index methods dispatch on
// wipRowAt so a wip row never indexes l.items out of range.
func (l commitList) wip() int {
	if l.m == nil {
		return 0
	}
	return l.m.wipCount()
}
func (l commitList) wipAt(i int) (wipRow, bool) {
	if l.m == nil {
		return wipRow{}, false
	}
	return l.m.wipRowAt(i)
}
func (l commitList) Len() int {
	if l.m == nil {
		return len(l.items)
	}
	return l.m.commitsTotal()
}
func (l commitList) Row(i int) string {
	if l.m == nil {
		return ""
	}
	return l.m.commitIdentRowAt(i, l.identW, false, -1)
}
func (l commitList) Name(i int) string {
	if r, ok := l.wipAt(i); ok {
		return r.label()
	}
	return l.items[i-l.wip()].Subject
}
func (l commitList) Date(i int) int64 {
	if _, ok := l.wipAt(i); ok {
		return 1<<62 - 1 // wip rows are "newest": sort to the top under date sort
	}
	return l.items[i-l.wip()].UnixTime
}
func (l commitList) Key(i int) string {
	if r, ok := l.wipAt(i); ok {
		return wipKey(r)
	}
	return l.items[i-l.wip()].Hash
}

// Haystack decouples the filter-match text from the (trimmed, id-less) display
// row so id-prefix and full-branch-name searches keep working. Full supplies the
// untrimmed-identity row the reveal tooltip shows. Both are computed per-index on
// demand (only when a filter is active / the tooltip reads one row) rather than
// materialized for the whole feed every frame.
func (l commitList) Haystack(i int) string {
	if l.m == nil || i >= l.Len() {
		return ""
	}
	return l.m.commitHaystackAt(i)
}
func (l commitList) Full(i int) string {
	if l.m == nil || i >= l.Len() {
		return ""
	}
	return l.m.commitIdentRowAt(i, l.identW, true, -1)
}

// TextReveal supplies the compact text-only reveal (branch + subject, no graph
// glyphs, no fixed-width padding) the tooltip draws once it has decided the row
// is reveal-worthy. See textRevealer.
func (l commitList) TextReveal(i int) string {
	if l.m == nil || i >= l.Len() {
		return ""
	}
	return l.m.commitTextRevealAt(i)
}

// inFilesPanel reports whether f belongs in the Files panel: any working-tree
// change (Unstaged side), including untracked and conflicts.
func inFilesPanel(f model.FileStatus) bool {
	return f.Kind == model.KindUntracked || (f.Unstaged != '.' && f.Unstaged != 0)
}

// inStagedPanel reports whether f belongs in the Staged panel: an index change.
// Untracked and unmerged (conflict) entries are excluded.
func inStagedPanel(f model.FileStatus) bool {
	if f.Kind == model.KindUntracked || f.Kind == model.KindUnmerged {
		return false
	}
	return f.Staged != '.' && f.Staged != 0 && f.Staged != '?'
}

// memberOf reports whether backing element i of panel p is shown there. Only the
// Files/Staged split filters; every other panel shows all of its rows.
func (m Model) memberOf(p panel, i int) bool {
	switch p {
	case panelFiles:
		return inFilesPanel(m.status.Files[i])
	case panelStaged:
		return inStagedPanel(m.status.Files[i])
	}
	return true
}

// withStatus assigns a new working-tree status and derives the Files/Staged
// membership splits once (see filesIdx/stagedIdx). ALL writes to m.status must go
// through here so the derived indices never desync — a stray `m.status = …` would
// leave the file panels showing the wrong rows.
func (m Model) withStatus(st model.WorkingTreeStatus) Model {
	m.status = st
	m.statusCarried = false
	m.filesIdx = m.fileMembership(panelFiles)
	m.stagedIdx = m.fileMembership(panelStaged)
	m = m.withReviewRowIdx()
	// An open working-tree stack shows one of these two sections, so it is
	// reconciled here — the one place the section membership is derived.
	return m.reconcileStatusStack()
}

// fileMembership returns the backing indices of status.Files that belong to file
// panel p (the Files/Staged split). Computed once per status write, not per frame.
func (m Model) fileMembership(p panel) []int {
	idx := make([]int, 0, len(m.status.Files))
	for i := range m.status.Files {
		if m.memberOf(p, i) {
			idx = append(idx, i)
		}
	}
	return idx
}

// listFor builds panel p's panelList from the current model snapshot.
func (m Model) listFor(p panel) panelList {
	switch p {
	case panelBranches:
		if m.ws != nil {
			ents, rows, groups := m.groupedBranchEntries()
			return branchList{groups: groups, ents: ents, rows: rows}
		}
		ents := m.branchEntries()
		return branchList{groups: [][]model.Branch{m.branches}, ents: ents, rows: m.branchRowsFor(ents)}
	case panelRemotes:
		return remoteBranchList{items: m.remoteBranches, rows: m.remoteRows()}
	case panelWorktrees:
		if m.ws != nil {
			ents, rows, groups := m.groupedWorktreeEntries()
			return worktreeList{groups: groups, ents: ents, rows: rows, times: m.headTimes}
		}
		ents := m.worktreeEntries()
		return worktreeList{groups: [][]model.Worktree{m.worktrees}, ents: ents, rows: m.worktreeRows(ents), times: m.headTimes}
	case panelTags:
		return tagList{items: m.tags, rows: m.tagRows()}
	case panelReflog:
		return reflogList{items: m.reflog, rows: m.reflogRows()}
	case panelPreviews:
		ents := m.previewEntries()
		return previewList{rows: m.previews, ents: ents, text: m.previewRowsFor(ents)}
	case panelPRs:
		return prList{items: m.prs, text: m.prRows()}
	case panelFiles, panelStaged:
		// Both file panels back onto the FULL status slice; panelView's
		// membership filter selects each panel's subset, so backingIndex keeps
		// returning indices into m.status.Files for the action handlers.
		l := statusList{files: m.status.Files, p: p, root: m.currentWorktree,
			mtime: map[int]int64{}, notes: m.noteCounts.ByPath}
		if p == panelFiles {
			l.reviewed = m.reviewedPaths()
			if r, ok := m.currentWorkingReview(); ok {
				l.review = workingReviewRowText(r)
			}
		}
		return l
	case panelCommits:
		return commitList{items: m.commits, m: &m, identW: m.commitIdentWidth()}
	}
	return commitList{}
}

// sortIndices orders backing indices in place under mode. sortDefault is a
// no-op. Ties and unknown comparisons keep backing order (stable).
func sortIndices(l panelList, mode sortMode, idx []int) {
	if mode == sortDefault {
		return
	}
	sort.SliceStable(idx, func(a, b int) bool { return viewLess(l, mode, idx[a], idx[b]) })
}

// viewLess orders two backing indices under mode. Unknown dates (0) sort last
// in BOTH directions so missing data never floats to the top.
func viewLess(l panelList, mode sortMode, a, b int) bool {
	switch mode {
	case sortNameAsc, sortNameDesc:
		na, nb := strings.ToLower(l.Name(a)), strings.ToLower(l.Name(b))
		if na == nb {
			return false
		}
		if mode == sortNameAsc {
			return na < nb
		}
		return na > nb
	case sortDateAsc, sortDateDesc:
		da, db := l.Date(a), l.Date(b)
		if da == 0 || db == 0 {
			return da != 0 && db == 0
		}
		if da == db {
			return false
		}
		if mode == sortDateAsc {
			return da < db
		}
		return da > db
	}
	return false
}

// filterActive reports whether panel p currently has a committed or in-progress
// filter query.
func (m Model) filterActive(p panel) bool {
	return p == m.filterPanel && m.filterQuery != ""
}

// panelView applies panel p's sort and filter, returning the display rows and
// the matching backing indices (display row n shows backing element idx[n]).
// It is the single source of truth for what a panel shows; selection, paging,
// clamping, rendering, and action keys all consume it.
// displayIndices applies panel p's membership filter, text filter, and sort,
// returning the backing indices in display order WITHOUT materializing any row
// strings. panelView builds rows on top of this; idx-only callers use it
// directly so they never pay for styling — important for the Commits panel,
// whose Row styling (graph window + identity token) is the per-frame hot cost.
func (m Model) displayIndices(p panel) []int {
	if p == panelFiles && m.reviewRowShown() {
		// The Review row heads the Files panel (working_review_row.go).
		if m.sortModes[p] == sortDefault && m.filesIdxReview != nil {
			return m.filesIdxReview
		}
		return append([]int{reviewRowIdx}, m.displayIndicesBase(p)...)
	}
	return m.displayIndicesBase(p)
}

// displayIndicesBase is displayIndices without the Files panel's Review row.
func (m Model) displayIndicesBase(p panel) (idx []int) {
	// A grouped tab (a workspace's Branches/Worktrees) is built in display
	// order group by group — each member's own sort, text filter and
	// branch-filter slot applied by asMember — so its order is the identity.
	if m.groupedPanel(p) {
		n := m.listFor(p).Len()
		idx = make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	// Fast path: an unsorted, unfiltered file panel is exactly its precomputed
	// membership split (derived on every status write). This returns a shared,
	// read-only slice in O(1) — the file panels' displayIndices is called many
	// times per keystroke, and rescanning 40k files each time made scrolling lag.
	// The derived slices are non-nil once withStatus has run (even when empty);
	// a nil slice means status was set without deriving (e.g. a test assigning
	// m.status directly), so fall through and recompute for correctness.
	if m.sortModes[p] == sortDefault && !m.filterActive(p) {
		if p == panelFiles && m.filesIdx != nil {
			return m.filesIdx
		}
		if p == panelStaged && m.stagedIdx != nil {
			return m.stagedIdx
		}
		// Commits membership is always-true, so the unfiltered natural order is
		// the identity permutation — return the cached slice (maintained by
		// rebuildCommitGraph) instead of refilling an O(n) index per call; this
		// is on the per-keystroke path of a 100k-commit feed. A stale length
		// (e.g. a test assigning m.commits directly) falls through and recomputes.
		if p == panelCommits && m.commitsIdx != nil && len(m.commitsIdx) == m.commitsTotal() {
			return m.commitsIdx
		}
	}
	// Commits + active filter: the memoized path (see commitFilterMemo). The
	// unfiltered commitsIdx fast path above cannot serve it, and the generic
	// scan below is O(feed) per call — fired many times per keypress, that
	// measured ~5.6s per arrow key at 600k commits.
	if p == panelCommits && m.filterActive(p) {
		return m.commitFilterIndices()
	}
	l := m.listFor(p)
	q := ""
	if m.filterActive(p) {
		q = strings.ToLower(m.filterQuery)
	}
	// Branch filters (alt+1…5) drop rows BEFORE the / text check, so a typed
	// query narrows what the slot left visible rather than fighting it. nil
	// unless the panel is Branches/Remotes with a usable slot active; the
	// verdicts are memoised (branch_filter.go) because this runs many times
	// per keystroke.
	bfHidden, _, _ := m.branchFilterHidden(p)
	idx = make([]int, 0, l.Len())
	for i := 0; i < l.Len(); i++ {
		if !m.memberOf(p, i) {
			continue // Files/Staged split: each panel shows only its subset
		}
		if bfHidden != nil {
			// The verdicts are per branch; a session sub-row takes its
			// parent's.
			pi := i
			if pp, ok := l.(parented); ok {
				pi = pp.Parent(i)
			}
			if pi >= 0 && pi < len(bfHidden) && bfHidden[pi] { // pi < 0: a detached worktree's row, never hidden
				continue
			}
		}
		if q != "" {
			// Prefer the cheap haystack; only fall back to Row(i) for panels that
			// don't implement haystacker. For commits Row(i) is now full styling
			// (graph window + identity), so calling it per row here would re-add
			// O(n) styling on every filtered frame.
			var text string
			if h, ok := l.(haystacker); ok {
				text = h.Haystack(i) // search hidden full id + branch name, not the trimmed row
			} else {
				text = l.Row(i)
			}
			if !strings.Contains(strings.ToLower(text), q) {
				continue
			}
		}
		idx = append(idx, i)
	}
	sortIndices(l, m.sortModes[p], idx)
	if pl, ok := l.(pinned); ok && m.sortModes[p] != sortDefault {
		idx = pinFirst(pl, idx)
	}
	return idx
}

// pinFirst moves the pinned rows of a sorted idx back to the top, in backing
// order (the order they were built in: a row, then its sub-rows). One pass;
// idx itself when nothing is pinned — the usual case, on a per-key path.
func pinFirst(pl pinned, idx []int) []int {
	var top []int
	for _, u := range idx {
		if pl.Pinned(u) {
			top = append(top, u)
		}
	}
	if len(top) == 0 {
		return idx
	}
	sort.Ints(top)
	out := make([]int, 0, len(idx))
	out = append(out, top...)
	for _, u := range idx {
		if !pl.Pinned(u) {
			out = append(out, u)
		}
	}
	return out
}

func (m Model) panelView(p panel) (rows []string, idx []int) {
	idx = m.displayIndices(p)
	l := m.listFor(p)
	rows = make([]string, len(idx))
	for n, i := range idx {
		rows[n] = l.Row(i)
	}
	return rows, idx
}

// panelViewWindowed is panelView for the render path: it materializes only the
// row strings the panel's window can show (off-window entries stay ""), so a
// 40k-row panel doesn't build every row every frame. idx stays full-length,
// keeping selection/mark/hit-test indexing intact, and the span it fills
// matches the one renderPanel/renderWindow re-derive from the same sel +
// rowsCap: the exact window in cutoff/scroll (one line per row), and
// [sel-rowsCap, sel+rowsCap] in wrap mode (a row is ≥1 lines, so the window
// can never show rows further from the anchor than its own height). boxH is
// the panel's outer box height.
func (m Model) panelViewWindowed(p panel, boxH int) (rows []string, idx []int) {
	idx = m.displayIndices(p)
	l := m.listFor(p)
	rows = make([]string, len(idx))
	rowsCap := boxH - 3 // mirrors renderPanel: borders (2) + label line
	if rowsCap < 1 || len(idx) <= rowsCap {
		for n, i := range idx {
			rows[n] = l.Row(i)
		}
		return rows, idx
	}
	sel := m.sel[p]
	var start, end int
	if m.dispModes[p] != modeWrap {
		start = windowStart(len(idx), rowsCap, sel)
		end = start + rowsCap
	} else {
		// Nearest-edge clamp for a stale out-of-range sel, mirroring renderPanel's
		// anchor clamp so the two spans coincide.
		if sel < 0 {
			sel = 0
		} else if sel >= len(idx) {
			sel = len(idx) - 1
		}
		if start = sel - rowsCap; start < 0 {
			start = 0
		}
		end = sel + rowsCap + 1
	}
	if end > len(idx) {
		end = len(idx)
	}
	for n := start; n < end; n++ {
		rows[n] = l.Row(idx[n])
	}
	return rows, idx
}

// backingIndex resolves panel p's current selection to an index into its
// backing slice, accounting for the view transforms. ok is false when the
// visible list is empty or the selection is out of range.
func (m Model) backingIndex(p panel) (int, bool) {
	idx := m.displayIndices(p)
	s := m.sel[p]
	if s < 0 || s >= len(idx) {
		return 0, false
	}
	u := idx[s]
	if p == panelFiles && u == reviewRowIdx {
		return 0, false // the Review row is not a file
	}
	if p == panelCommits {
		// The Commits list is unified (WIP pseudo-rows ++ feed). A pseudo-row is
		// not a real commit, so refuse it (ok=false) — every caller already guards
		// ok, which makes them all wip-safe. A real commit maps back to the pure
		// feed by subtracting the wip offset.
		if m.isWipRow(u) {
			return 0, false
		}
		return u - m.wipCount(), true
	}
	if p == panelWorktrees {
		// Entries interleave agent-session sub-rows; a session row is not a
		// worktree (refused like a WIP pseudo-row), a worktree row maps back
		// to its m.worktrees index.
		ents := m.worktreeEntries()
		if u >= len(ents) || ents[u].sub() || ents[u].heading || ents[u].member != m.liveMember() {
			return 0, false // a sub-row, a heading, or another member's row (its actions switch first: Task 11)
		}
		return ents[u].wt, true
	}
	if p == panelBranches {
		// The same interleave: a session sub-row is not a branch.
		ents := m.branchEntries()
		if u >= len(ents) || ents[u].sub() || ents[u].heading || ents[u].br < 0 || ents[u].member != m.liveMember() {
			return 0, false // a sub-row, a heading, a detached worktree's row, or another member's row
		}
		return ents[u].br, true
	}
	if p == panelPreviews {
		// A review sub-row is not a saved row.
		ents := m.previewEntries()
		if u >= len(ents) || ents[u].sub() {
			return 0, false
		}
		return ents[u].pv, true
	}
	return u, true
}

// commitsLoadingGlyph marks the Commits title while a feed reload or page is in
// flight — on a huge repo a scope change or paging walk takes seconds, so the
// title shows it is working rather than appearing frozen.
const commitsLoadingGlyph = "⏳"

// panelLoading reports whether any source feeding p is mid manual-refresh, so
// the panel's title shows the ⏳ glyph. This is the per-panel generalization of
// the old softReload flag.
func (m Model) panelLoading(p panel) bool {
	for s, panels := range srcConsumers {
		if !m.srcLoading[s] {
			continue
		}
		for _, cp := range panels {
			if cp == p {
				return true
			}
		}
	}
	return false
}

// panelLabel decorates a panel title with commit count (Commits panel only),
// active sort mode, and filter.
func (m Model) panelLabel(p panel, base string) string {
	if p == panelCommits {
		n := len(m.commits)
		if m.commitsExhausted {
			base += " " + strconv.Itoa(n)
		} else {
			base += " " + strconv.Itoa(n) + "+"
		}
	}
	// Loading glyph: the Commits panel shows it during a feed reload/page
	// (commitsLoading); a manual per-source refresh shows it on each panel
	// whose data source is mid-flight (panelLoading).
	if m.panelLoading(p) || (p == panelCommits && m.commitsLoading) {
		base += " " + commitsLoadingGlyph
	}
	if s := m.sortModes[p].String(); s != "" {
		base += " ·" + s
	}
	if !m.groupedPanel(p) { // a grouped tab: one mark per member, on its heading
		base += m.branchFilterDecoration(p)
	}
	if m.filterTyping && p == m.filterPanel {
		base += " /" + m.filterQuery + "█"
	} else if m.filterActive(p) {
		base += " /" + m.filterQuery
	}
	if p == panelCommits {
		if m.highlightTyping {
			base += " @" + m.highlightQuery + "█"
		} else if m.highlightQuery != "" {
			base += " @" + m.highlightQuery
		}
	}
	return base
}

// panelAt returns the panel whose box contains screen cell (x, y) under the
// current layout (border cells count as the panel). ok is false on the
// header/footer/status rows and any gap; panels the layout hides never match.
func (m Model) panelAt(x, y int) (panel, bool) {
	g := m.layout()
	for p := panel(0); p < panelCount; p++ {
		h := g.boxH[p]
		if h <= 0 {
			continue
		}
		w := g.leftW
		if p == panelCommits {
			w = g.rightW
		}
		pos := g.pos[p]
		if x >= pos.x && x < pos.x+w && y >= pos.y && y < pos.y+h {
			return p, true
		}
	}
	return 0, false
}

// tabSegsFor returns the clickable tabs of the left-column slot that p belongs
// to (top/middle/bottom), built from the slot's currently-active tab so the segs
// match exactly what renderPanel drew. Returns nil for non-tab panels (Commits).
// p is always the slot's active tab here — panelAt only ever returns the visible
// (active) panel of a slot.
func (m Model) tabSegsFor(p panel) []tabSeg {
	switch p {
	case panelBranches, panelRemotes, panelWorktrees, panelPreviews, panelPRs:
		return topTabSegsWith(m.activeLeftTab, m.forgeShown)
	case panelFiles, panelTags:
		return filesTabSegs(m.middleTab(), m.panelLen(panelFiles), m.panelLen(panelTags))
	case panelStaged, panelReflog:
		return bottomTabSegs(m.bottomTab(), m.panelLen(panelStaged), m.panelLen(panelReflog))
	}
	return nil
}

// tabClickAt maps a click on panel p's header (the tab-bar line) to the tab the
// click landed on. ok is false unless (x, y) is on p's label row and over a tab
// segment; in every other case the click falls through to plain focus. The label
// row is pos.y+1 (top border + label line) and the header text begins at pos.x+2
// (left border + Padding(0,1) left), matching renderPanel and panelRowAt.
func (m Model) tabClickAt(p panel, x, y int) (panel, bool) {
	segs := m.tabSegsFor(p)
	if segs == nil {
		return 0, false
	}
	g := m.layout()
	pos := g.pos[p]
	if y != pos.y+1 {
		return 0, false
	}
	col := x - (pos.x + 2)
	// renderPanel truncates the header to innerW = boxW-4 (border 2 + padding 2),
	// with boxW = g.leftW at the left-column call site. A tab cut off by that
	// truncation isn't on screen, so the dead cells past it (padding/border, or a
	// half-drawn tab) must not be clickable — bound col by the same innerW.
	if col >= g.leftW-4 {
		return 0, false
	}
	return tabSegAt(segs, col)
}

// panelRowAt maps screen row y inside panel p to an index into p's display
// rows (panelView order). ok is false on the border, the label line, and
// the padding below the last row. Uses the same windowStart the renderer
// uses, so the mapping cannot drift from what is on screen.
func (m Model) panelRowAt(p panel, y int) (int, bool) {
	g := m.layout()
	rowsCap := m.panelRowsCap(p)
	i := y - g.pos[p].y - 2 // top border + label line
	if i < 0 || i >= rowsCap {
		return 0, false
	}
	di := m.displayIndices(p) // count only; no need to materialize row strings
	idx := windowStart(len(di), rowsCap, m.sel[p]) + i
	if idx >= len(di) {
		return 0, false
	}
	return idx, true
}
