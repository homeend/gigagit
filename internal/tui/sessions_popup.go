package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
)

// sessionsPopup is the ctrl+\ list of every agent session this gg process
// owns, grouped repo → worktree. In quit mode it is what quitting with live
// sessions opens (Task 8's quit guard).
type sessionsPopup struct {
	popupMax    // ctrl+t fills the screen (width and rows)
	quitMode    bool
	histKey     string // the key of the full list (alt+r), for the empty state
	sel         int
	query       string
	typing      bool
	mode        dispMode
	hscroll     int
	confirmKill domain.SessionID // a running session asks once before k kills it

	tab           int                 // tabSessions | tabTasks | tabFiles (task_tab.go)
	agentSel      int                 // the Agents tab's cursor while another tab shows
	fileSel       int                 // the Open files tab's cursor while another tab shows
	nAgentRows    int                 // the Agents tab's row count (headers included)
	nSessions     int                 // the Agents tab's session rows
	nFiles        int                 // the tree tab's document count (its label)
	nFileRows     int                 // the tree tab's row count (its height)
	taskRows      []taskRow           // the Headless tab's rows
	taskSel       int                 // its cursor
	hist          []domain.TaskRecord // the task history, read on open and on each task change (disk I/O: never per frame)
	confirmCancel domain.TaskID       // a live task asks once before k cancels it

	rows  []string           // the Agents or Open files tab's rows, headers included
	ids   []domain.SessionID // parallel to rows; "" = not a session row
	files []*openFile        // parallel to rows; nil = not an open-file row
	nodes []docNode          // the tree tab's nodes, parallel to rows (nil on the other tabs)
	heads []int              // the tree tab's elide lead-in per row (0 = the row is not a path)
}

// sessionsPopupRows lays the sessions out repo → worktree → session. A
// session matches query (case-insensitive) on its title (label and name),
// worktree or repo;
// a header shows only when a session under it does.
func sessionsPopupRows(list []domain.SessionInfo, query string) (rows []string, ids []domain.SessionID) {
	q := strings.ToLower(query)
	byRepo := map[string]map[string][]domain.SessionInfo{}
	for _, info := range list {
		if q != "" && !strings.Contains(strings.ToLower(info.Title()+" "+info.Dir+" "+info.Repo), q) {
			continue
		}
		dirs := byRepo[info.Repo]
		if dirs == nil {
			dirs = map[string][]domain.SessionInfo{}
			byRepo[info.Repo] = dirs
		}
		dirs[info.Dir] = append(dirs[info.Dir], info)
	}
	repos := make([]string, 0, len(byRepo))
	for r := range byRepo {
		repos = append(repos, r)
	}
	sort.Strings(repos)
	for _, r := range repos {
		rows, ids = append(rows, r), append(ids, "")
		dirs := make([]string, 0, len(byRepo[r]))
		for d := range byRepo[r] {
			dirs = append(dirs, d)
		}
		sort.Strings(dirs)
		for _, d := range dirs {
			rows, ids = append(rows, "  "+filepath.Base(d)+"  "+d), append(ids, "")
			for _, info := range byRepo[r][d] {
				rows, ids = append(rows, "    "+sessionStateText(info)), append(ids, info.ID)
			}
		}
	}
	return rows, ids
}

// sessionStateText is "● Claude  running 12m" / "○ Codex  exited (0)"; the
// row is wide, so a known activity is appended: "running 12m · idle 3m".
func sessionStateText(info domain.SessionInfo) string {
	if info.State == domain.SessionExited {
		return "○ " + info.Title() + "  " + i18n.T("exited (%d)", info.ExitCode)
	}
	row := "● " + info.Title() + "  " + i18n.T("running %s", formatElapsed(time.Since(info.Started)))
	if act := sessionActivityText(info.ID); act != "" {
		row += " · " + act
	}
	if line := sessionReportLine(info.ID); line != "" {
		row += " — " + line
	}
	return row
}

// openSessionsPopup opens the ctrl+\ popup; with no sessions (and not in
// quit mode) it only explains how to start one.
func (m Model) openSessionsPopup(quitMode bool) (Model, tea.Cmd) {
	var hist []domain.TaskRecord
	if !quitMode {
		hist = domain.Tasks().History()
	}
	empty := len(domain.Sessions().List()) == 0 && !quitMode && len(m.openFiles.list(m.currentWorktree)) == 0 &&
		len(domain.Tasks().List()) == 0 && len(hist) == 0
	p := &sessionsPopup{quitMode: quitMode, histKey: m.historyKey(), hist: hist}
	switch {
	case empty:
		p.tab = tabFiles // nothing yet: the tab where n writes a text
	case quitMode:
		if domain.Sessions().LiveCount() == 0 {
			p.tab = tabTasks // quitting with only tasks alive
		}
	case len(domain.Sessions().List()) == 0 && len(m.openFiles.list(m.currentWorktree)) == 0:
		p.tab = tabTasks // only tasks to show
	case len(domain.Sessions().List()) == 0:
		p.tab = tabFiles // no sessions, some open files
	case newestTaskTime(hist).After(newestSessionTime()):
		p.tab = tabTasks // the freshest thing is a task
	}
	p.refresh(m)
	p.sel = p.nextSelectable(-1, +1)
	return m.pushLayer(p), nil
}

// refresh re-derives the rows: the live session list on the Agents tab, the
// worktree's open files on the Open files tab (never in quit mode, which is
// only about ending sessions). Both counts are kept for the tab strip.
func (p *sessionsPopup) refresh(m Model) {
	var removed map[domain.TaskID]bool
	if m.taskTrack != nil {
		removed = m.taskTrack.removed
	}
	p.taskRows = taskRows(domain.Tasks().List(), p.hist, p.query, removed)
	if p.taskSel >= len(p.taskRows) {
		p.taskSel = max(len(p.taskRows)-1, 0)
	}
	agentRows, agentIDs := sessionsPopupRows(domain.Sessions().List(), p.query)
	// The tree keeps its cursor on the same node across a rebuild (a key,
	// a store change): its id, else the row it sits under.
	keep, keepParent := "", ""
	if p.tab == tabFiles && p.sel >= 0 && p.sel < len(p.nodes) {
		keep, keepParent = p.nodes[p.sel].id(), p.nodes[p.sel].parentID()
	}
	var fileRows []string
	var docs []*openFile
	var nodes []docNode
	var heads []int
	nDocs := 0
	if !p.quitMode {
		now := clock.Now()
		nodes = m.docTree(p.query)
		for _, n := range nodes {
			row, head := docTreeRowText(m, n, now)
			fileRows, docs, heads = append(fileRows, row), append(docs, n.doc), append(heads, head)
		}
		nDocs = len(m.openFiles.list(m.currentWorktree))
	}
	p.nAgentRows, p.nFiles, p.nFileRows, p.nSessions = len(agentRows), nDocs, len(nodes), 0
	for _, id := range agentIDs {
		if id != "" {
			p.nSessions++
		}
	}
	if p.tab == tabFiles {
		p.rows, p.ids, p.files, p.nodes, p.heads = fileRows, make([]domain.SessionID, len(docs)), docs, nodes, heads
		if keep != "" {
			p.sel = treeIndex(nodes, keep, keepParent, p.sel)
		}
	} else {
		p.rows, p.ids, p.files, p.nodes, p.heads = agentRows, agentIDs, make([]*openFile, len(agentRows)), nil, nil
	}
	if p.sel >= len(p.rows) || (p.sel >= 0 && !p.selectable(p.sel)) {
		p.sel = p.nextSelectable(-1, +1)
	}
}

// openFileRowText is "● path  :12  working tree" — ● on screen, ○ in the
// background; the line is the cursor's. An overview document adds its author
// and age ("· agent · 2h"); now is the drawn clock.
func openFileRowText(d *openFile, shown bool, now time.Time) string {
	mark := "○ "
	if shown {
		mark = "● "
	}
	if d.ov != nil {
		row := mark + sanitizeLine(d.title) + "  " + i18n.T("overview · %d anchors", len(d.ov.anchors))
		if d.ov.plain {
			row = mark + sanitizeLine(d.title) + "  " + i18n.T("text")
		}
		if d.ov.memory {
			row += " · " + i18n.T("memory")
		}
		if d.ovAuthor != "" {
			row += " · " + sanitizeLine(d.ovAuthor) // a file's data: never a control character in the row
		}
		if !d.ovCreated.IsZero() {
			row += " · " + blameAge(now, d.ovCreated)
		}
		return row
	}
	if d.src.kind == srcExternal || d.src.kind == srcNote {
		name := d.title
		if name == "" {
			name = d.path
		}
		if d.src.kind == srcNote {
			return mark + name + "  " + i18n.T("AI review")
		}
		return mark + name + "  " + i18n.T("AI result")
	}
	row := mark + d.path
	if docLoaded(d) {
		row += fmt.Sprintf("  :%d", d.p.cur+1)
	}
	switch n := len(d.notes); {
	case n == 1:
		row += "  " + i18n.T("1 note")
	case n > 1:
		row += "  " + i18n.T("%d notes", n)
	}
	switch d.src.kind {
	case srcCommit:
		return row + "  " + i18n.T("@ %s", shortHash(d.src.rev))
	case srcShelf:
		return row + "  " + i18n.T("shelf")
	}
	return row + "  " + i18n.T("working tree")
}

func (p *sessionsPopup) selectable(i int) bool {
	if p.tab == tabFiles {
		return i >= 0 && i < len(p.nodes) // every node of the tree is a row to stand on
	}
	return i >= 0 && i < len(p.ids) && (p.ids[i] != "" || p.files[i] != nil)
}

// treeIndex is where the cursor goes after a rebuild: the node with id,
// else the sibling now at its index, else the row it sat under, else the
// old index (clamped).
func treeIndex(nodes []docNode, id, parent string, old int) int {
	for i, n := range nodes {
		if n.id() == id {
			return i
		}
	}
	// The node left (x closed it): the row now at its place, when it is a
	// sibling, is the next one — as the flat list kept its index.
	if parent != "" && old >= 0 && old < len(nodes) && nodes[old].parentID() == parent {
		return old
	}
	for i, n := range nodes {
		if parent != "" && n.id() == parent {
			return i
		}
	}
	return min(max(old, 0), max(len(nodes)-1, 0))
}

// docTreeRowText is a tree node's row and how many leading runes of it are a
// lead-in kept whole when the path is cut (0: not a path row). The cursor's
// "> " is counted by the caller.
func docTreeRowText(m Model, n docNode, now time.Time) (string, int) {
	arrow := "▸ "
	if n.expanded {
		arrow = "▾ "
	}
	const indent = "    "
	switch n.kind {
	case nodeOverview:
		return arrow + openFileRowText(n.doc, m.docShown(n.doc), now), 4
	case nodeGroup:
		count := i18n.T("%d files", n.count)
		if n.count == 1 {
			count = i18n.T("1 file")
		}
		return arrow + groupLabel(n.group) + "  " + count, 0
	case nodeChild:
		if n.doc != nil {
			return indent + openFileRowText(n.doc, m.docShown(n.doc), now), 6
		}
		if n.rev != "" {
			return indent + "○ " + n.path + "  " + i18n.T("@ %s", shortHash(n.rev)), 6
		}
		return indent + "○ " + n.path + "  " + i18n.T("working tree"), 6
	}
	return indent + openFileRowText(n.doc, m.docShown(n.doc), now), 6
}

// currentNode is the tree node under the cursor.
func (p *sessionsPopup) currentNode() (docNode, bool) {
	if p.tab != tabFiles || p.sel < 0 || p.sel >= len(p.nodes) {
		return docNode{}, false
	}
	return p.nodes[p.sel], true
}

// treeKey is the tree tab's own keys: → expands, ← collapses (from a child
// or a group's file: its parent), enter on a group toggles it and on a
// child opens its overview. handled false: the shared keys take it.
func (p *sessionsPopup) treeKey(m Model, key string) (Model, tea.Cmd, bool) {
	n, ok := p.currentNode()
	if !ok {
		return m, nil, false
	}
	wt := m.currentWorktree
	if p.query != "" {
		// Under a filter the tree is the filter's: nothing is saved, ←
		// from a file only moves to the row it sits under.
		switch key {
		case "right", "left":
			if parent := n.parentID(); key == "left" && parent != "" {
				for i, o := range p.nodes {
					if o.id() == parent {
						p.sel = i
					}
				}
			}
			return m, nil, true
		case "enter":
			if n.kind == nodeGroup {
				return m, nil, true
			}
		}
	}
	switch key {
	case "y":
		// Copy an overview's gg link (spec 2026-10-28-overview-links-design);
		// on any other row y does nothing — never the Agents tab's kill.
		if n.kind == nodeOverview {
			u, cmd := m.overviewLinkRow(n.doc).run(m)
			return u.(Model), cmd, true
		}
		return m, nil, true
	case "right":
		if n.kind == nodeOverview || n.kind == nodeGroup {
			m.openFiles.setExpanded(wt, n.expandKey(), true)
		}
		return m, nil, true
	case "left":
		switch n.kind {
		case nodeOverview, nodeGroup:
			m.openFiles.setExpanded(wt, n.expandKey(), false)
		case nodeChild, nodeGroupFile:
			parent := n.parentID()
			for i, o := range p.nodes {
				if o.id() == parent {
					p.sel = i
					m.openFiles.setExpanded(wt, o.expandKey(), false)
					break
				}
			}
		}
		return m, nil, true
	case "enter":
		switch n.kind {
		case nodeGroup:
			m.openFiles.setExpanded(wt, n.expandKey(), !n.expanded)
			return m, nil, true
		case nodeChild:
			m = m.popLayer()
			nm, cmd := m.openOverviewAt(n.ov, n.anchor)
			return nm, cmd, true
		}
	}
	return m, nil, false
}

// currentFile is the open file under the cursor, if it is a file row.
func (p *sessionsPopup) currentFile() (*openFile, bool) {
	if p.sel < 0 || p.sel >= len(p.files) || p.files[p.sel] == nil {
		return nil, false
	}
	return p.files[p.sel], true
}

// nextSelectable is the next session row from `from` in direction dir, or
// `from` when there is none.
func (p *sessionsPopup) nextSelectable(from, dir int) int {
	for i := from + dir; i >= 0 && i < len(p.ids); i += dir {
		if p.selectable(i) {
			return i
		}
	}
	if from < 0 {
		return 0
	}
	return from
}

func (p *sessionsPopup) current() (domain.SessionID, bool) {
	if p.sel < 0 || p.sel >= len(p.ids) || p.ids[p.sel] == "" {
		return "", false
	}
	return p.ids[p.sel], true
}

func (p *sessionsPopup) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	p.refresh(m)
	key := msg.String()
	if key == "ctrl+c" && !p.quitMode {
		return m, tea.Quit
	}
	if p.typing {
		switch msg.Type {
		case tea.KeyEsc:
			p.typing, p.query = false, ""
		case tea.KeyEnter:
			p.typing = false
		case tea.KeyBackspace:
			if r := []rune(p.query); len(r) > 0 {
				p.query = string(r[:len(r)-1])
			}
		case tea.KeySpace:
			p.query += " "
		case tea.KeyRunes:
			p.query += string(msg.Runes)
		}
		p.refresh(m)
		return m, nil
	}
	if key == "tab" || key == "shift+tab" {
		dir := +1
		if key == "shift+tab" {
			dir = -1
		}
		p.switchTab(m, dir)
		return m, nil
	}
	if p.tab == tabTasks && !p.quitMode {
		switch key {
		case "esc":
			return m.popLayer(), nil
		case "/":
			p.typing = true
			return m, nil
		case "z", "shift+left", "shift+right":
			// shared with the sessions tab below
		default:
			return p.updateTasks(m, key)
		}
	}
	if key != "k" && key != "y" {
		p.confirmKill = ""
	}
	if p.tab == tabFiles {
		if nm, cmd, done := p.treeKey(m, key); done {
			p.refresh(nm)
			return nm, cmd
		}
	}
	switch key {
	case "esc":
		return m.popLayer(), nil
	case "Q":
		if p.quitMode {
			m = m.popLayer()
			m.quitConfirmed = true
			m.statusMsg = i18n.T("ending agent sessions…")
			return m, killAllAndQuitCmd()
		}
	case "z":
		p.mode, p.hscroll = p.mode.next(), 0
	case "shift+left":
		if p.mode == modeScroll && p.hscroll > 0 {
			p.hscroll = max(p.hscroll-m.hscrollStep(), 0)
		}
	case "shift+right":
		if p.mode == modeScroll {
			p.hscroll += m.hscrollStep()
		}
	case "up", "ctrl+p":
		p.sel = p.nextSelectable(p.sel, -1)
	case "down", "ctrl+n", "j":
		p.sel = p.nextSelectable(p.sel, +1)
	case "/":
		p.typing = true
	case "enter":
		if d, ok := p.currentFile(); ok {
			m = m.popLayer()
			return m.bringToFront(d)
		}
		if id, ok := p.current(); ok {
			m = m.popLayer()
			return m.openSessionAnywhere(id) // another repo's session switches there first
		}
	case "k", "y":
		id, ok := p.current()
		if !ok {
			return m, nil
		}
		s, ok := domain.Sessions().Get(id)
		if !ok || s.Info().State != domain.SessionRunning {
			return m, nil
		}
		if p.confirmKill != id {
			p.confirmKill = id
			m.statusMsg = i18n.T("press k again to kill %s", s.Info().Title())
			return m, nil
		}
		p.confirmKill = ""
		m = m.killSession(id)
	case "x":
		if d, ok := p.currentFile(); ok {
			m = m.closeDoc(d)
			p.refresh(m)
			return m, nil
		}
		if id, ok := p.current(); ok {
			if err := domain.Sessions().Remove(id); err != nil {
				m.statusMsg = i18n.T("only an exited session can be removed — kill it first (k)")
			}
			p.refresh(m)
		}
	case "n":
		if p.tab == tabFiles {
			return m.pushLayer(&memdocPopup{}), nil
		}
	case "D":
		if d, ok := p.currentFile(); ok {
			m, cmd := m.sessionsDeleteRow(d)
			p.refresh(m)
			return m, cmd
		}
	}
	return m, nil
}

func (p *sessionsPopup) render(m Model, below string) string {
	p.refresh(m)
	w, h := m.overlayDims()
	inner := popupResolveWidth(w, p.maxed(), popupWideInnerWidth(w))
	textW := popupTextWidth(inner)
	s := st()

	// The header: the quit question (quit mode), then the tab strip — the
	// panels' tab convention (the active tab bracketed), the active one bold
	// and the other dim, each with its row count — and a rule under it.
	var head []string
	if p.quitMode {
		head = append(head, i18n.T("agents and AI tasks still running: %d — quit gg?", liveWork()), "")
	}
	strip := p.tabStrip(s)
	if p.typing || p.query != "" {
		q := "  /" + p.query
		if p.typing {
			q += "█"
		}
		strip += q
	}
	head = append(head, strip, s.dim.Render(strings.Repeat("─", textW)))

	// Fixed height: every tab gets the tallest tab's row count, so switching
	// never resizes the box.
	rowsH := min(max(p.sessionRowCount(), p.taskRowCount(), p.fileRowCount(), 1), max(h-10, 3))
	if p.maxed() { // maximised: every row the screen holds
		rowsH = max(h-11, 3)
		if p.quitMode {
			rowsH = max(rowsH-2, 3)
		}
	}
	var body, hints []string
	switch p.tab {
	case tabTasks:
		body = p.renderTaskRows(m, textW, rowsH)
		hints = []string{p.taskHint()}
	case tabFiles:
		body = p.renderSessionRows(textW, rowsH)
		hints = []string{i18n.T("[enter] open  [n] new text  [y] copy link  [→/←] expand/collapse  [x] close  [D] delete  [/] filter  [z] mode  [tab] agents  [ctrl+t] full  [esc] close")}
	default:
		body = p.renderSessionRows(textW, rowsH)
		hints = []string{i18n.T("[enter] open  [k] kill  [x] remove  [/] filter  [z] mode  [tab] AI tasks  [ctrl+t] full  [esc] close")}
	}
	if p.quitMode {
		hints = append(hints, i18n.T("[Q] kill all and quit  [esc] cancel"))
	}
	for len(body) < rowsH+1 { // +1: the tasks tab's table header
		body = append(body, padRight("", textW))
	}
	lines := append(append(head, body...), "")
	lines = append(lines, hints...)
	box := popupBox(inner, strings.Join(lines, "\n"))
	return overlayCenter(clipToHeight(below, h), box, w, h)
}

// tabs is the popup's tab cycle: quit mode has no Open files tab.
func (p *sessionsPopup) tabs() []int {
	if p.quitMode {
		return []int{tabSessions, tabTasks}
	}
	return []int{tabSessions, tabTasks, tabFiles}
}

// switchTab steps dir tabs along the cycle; the Agents and Open files tabs
// each keep their own cursor.
func (p *sessionsPopup) switchTab(m Model, dir int) {
	switch p.tab {
	case tabSessions:
		p.agentSel = p.sel
	case tabFiles:
		p.fileSel = p.sel
	}
	tabs := p.tabs()
	i := 0
	for j, t := range tabs {
		if t == p.tab {
			i = j
		}
	}
	p.tab = tabs[(i+dir+len(tabs))%len(tabs)]
	p.confirmKill, p.confirmCancel = "", ""
	switch p.tab {
	case tabSessions:
		p.sel = p.agentSel
	case tabFiles:
		p.sel = p.fileSel
	}
	p.refresh(m)
}

// tabStrip is "[Agents 2]  AI tasks 5  Open files 3" with the active tab
// bold and bracketed, the others dim.
func (p *sessionsPopup) tabStrip(s *styles) string {
	bold := lipgloss.NewStyle().Bold(true)
	var parts []string
	for _, t := range p.tabs() {
		var label string
		switch t {
		case tabSessions:
			label = i18n.T("Agents %d", p.sessionCount())
		case tabTasks:
			label = i18n.T("AI tasks %d", len(p.taskRows))
		default:
			label = i18n.T("Overviews & notes %d", p.nFiles)
		}
		if t == p.tab {
			parts = append(parts, bold.Render("["+label+"]"))
		} else {
			parts = append(parts, s.dim.Render(" "+label+" "))
		}
	}
	return strings.Join(parts, " ")
}

// sessionCount counts the Agents tab's sessions (not the repo and worktree
// headers), whichever tab shows.
func (p *sessionsPopup) sessionCount() int { return p.nSessions }

// sessionRowCount / taskRowCount / fileRowCount are each tab's body height
// (1 for the empty-state line).
func (p *sessionsPopup) sessionRowCount() int { return max(p.nAgentRows, 1) }
func (p *sessionsPopup) taskRowCount() int    { return max(len(p.taskRows), 1) }
func (p *sessionsPopup) fileRowCount() int    { return max(p.nFileRows, 1) }

// renderSessionRows lays out the Agents or Open files tab's rows in rowsH
// lines.
func (p *sessionsPopup) renderSessionRows(textW, rowsH int) []string {
	if len(p.rows) == 0 {
		if p.tab == tabFiles {
			return []string{padRight(i18n.T("  (no overviews, notes or open files)"), textW)}
		}
		return []string{padRight(truncate(i18n.T("  (no agent sessions running — %s lists every earlier one)", p.histKey), textW), textW)}
	}
	s := st()
	wr := make([]winRow, len(p.rows))
	for i, r := range p.rows {
		var style lipgloss.Style
		switch {
		case i == p.sel && p.selectable(i):
			r, style = "> "+r, s.selectedRow
		case !p.selectable(i) && !strings.HasPrefix(r, " "):
			r, style = "  "+r, lipgloss.NewStyle().Bold(true)
		default:
			r = "  " + r
		}
		// An open-file row keeps its file name: "> ● " is the lead-in,
		// the path loses its middle.
		elide, head := i < len(p.files) && p.files[i] != nil, 4
		if p.tab == tabFiles && i < len(p.heads) { // the tree: a path row keeps its lead-in and indent
			elide, head = p.heads[i] > 0, 2+p.heads[i]
		}
		wr[i] = winRow{text: r, style: style, elide: elide, elideHead: head}
	}
	return renderWindow(wr, winOpts{w: textW, h: rowsH, mode: p.mode, anchor: p.sel, hscroll: p.hscroll})
}

// newestSessionTime is when the newest agent session started (zero: none).
func newestSessionTime() time.Time {
	var t time.Time
	for _, info := range domain.Sessions().List() {
		if info.Started.After(t) {
			t = info.Started
		}
	}
	return t
}

// newestTaskTime is the newest AI-task event — submitted, started or ended —
// over the live tasks and the history (zero: none).
func newestTaskTime(hist []domain.TaskRecord) time.Time {
	var t time.Time
	later := func(c time.Time) {
		if c.After(t) {
			t = c
		}
	}
	for _, info := range domain.Tasks().List() {
		later(info.Submitted)
		later(info.Started)
		later(info.Ended)
	}
	for _, r := range hist {
		later(r.Started)
		later(r.Ended)
	}
	return t
}
