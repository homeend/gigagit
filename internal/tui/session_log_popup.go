package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// sessionLogPopup is alt+r: every agent session ever started in gg, grouped
// by day or by repository, searched as the user types, resumed with enter.
// Its rows are read off the UI thread; until then it says so.
type sessionLogPopup struct {
	popupMax
	input  textfield
	view   domain.SessionLogView
	scoped bool // ctrl+s: only the open workspace, or the open repository

	loaded bool
	err    error
	rows   []domain.SessionLogRow
	gone   map[string]bool // worktrees that are no longer there

	lines []domain.SessionLogLine
	sel   int    // index into lines, always a session line; -1 = none
	key   string // the session under the cursor: a reload keeps it
	note  string // why the last key did nothing
	dir   string // the store's directory, "" = the machine's own (headless runs)
}

const sessionLogReload = 2 * time.Second

// sessionLogMsg carries one read of the history to the popup that asked.
type sessionLogMsg struct {
	p    *sessionLogPopup
	rows []domain.SessionLogRow
	gone map[string]bool
	err  error
}

// sessionLogTickMsg asks an open popup to read again.
type sessionLogTickMsg struct{ p *sessionLogPopup }

// openSessionLog opens the window over whatever is on screen.
func (m Model) openSessionLog() (Model, tea.Cmd) {
	p := &sessionLogPopup{input: newTextField(""), sel: -1, dir: m.sessionLogDir}
	if m.promptStore != nil && m.promptStore.SessionLogByRepo() {
		p.view = domain.SessionLogByRepo
	}
	return m.pushLayer(p), tea.Batch(p.load(), p.reloadLater(m))
}

// sessionLogKey is the window's own key from anywhere: it opens it, and
// closes it again. handled=false where alt+w does nothing either (a popup, a
// decision, text being typed).
func (m Model) sessionLogKey(key string) (Model, tea.Cmd, bool) {
	if key != m.historyKey() || m.proc != nil {
		return m, nil, false
	}
	if _, open := m.topLayer().(*sessionLogPopup); open {
		return m.popLayer(), nil, true
	}
	if s, ok := m.topLayer().(*sessionsPopup); m.altCycleBlocked() && (!ok || s.typing || s.quitMode) {
		return m, nil, false
	}
	nm, cmd := m.openSessionLog()
	return nm, cmd, true
}

func (p *sessionLogPopup) load() tea.Cmd {
	return func() tea.Msg {
		rows, err := domain.SessionLogIn(context.Background(), p.dir)
		msg := sessionLogMsg{p: p, rows: rows, err: err, gone: map[string]bool{}}
		for _, r := range rows {
			if _, seen := msg.gone[r.Worktree]; !seen {
				_, serr := os.Stat(r.Worktree)
				msg.gone[r.Worktree] = os.IsNotExist(serr)
			}
		}
		return msg
	}
}

func (p *sessionLogPopup) reloadLater(m Model) tea.Cmd {
	return m.tick(sessionLogReload, func(time.Time) tea.Msg { return sessionLogTickMsg{p} })
}

// onSessionLog lands a read; the cursor stays on its session.
func (m Model) onSessionLog(msg sessionLogMsg) (Model, tea.Cmd) {
	p := msg.p
	p.loaded, p.rows, p.gone, p.err = true, msg.rows, msg.gone, msg.err
	p.layout(m, true)
	return m, nil
}

// onSessionLogTick reads again while the window is open.
func (m Model) onSessionLogTick(msg sessionLogTickMsg) (Model, tea.Cmd) {
	if layerOf[*sessionLogPopup](m) != msg.p {
		return m, nil // closed: its ticking ends
	}
	return m, tea.Batch(msg.p.load(), msg.p.reloadLater(m))
}

// openRepoPaths are the main checkouts on screen: the workspace's members,
// else the one repository.
func (m Model) openRepoPaths() []string {
	if m.ws != nil {
		var out []string
		for _, r := range m.ws.members {
			out = append(out, r.mainPath)
		}
		return out
	}
	if len(m.worktrees) > 0 {
		return []string{m.worktrees[0].Path}
	}
	return []string{m.currentWorktree}
}

// layout regroups the rows for the search and the view. keep holds the
// cursor on its session; else it goes to the best match.
func (p *sessionLogPopup) layout(m Model, keep bool) {
	q := domain.SessionLogQuery{View: p.view, Text: p.input.Value(), Now: clock.Now()}
	if p.scoped {
		q.Only = m.openRepoPaths()
	}
	if m.ws != nil {
		q.First = m.openRepoPaths()
	}
	p.lines, p.sel = domain.SessionLogTree(p.rows, q)
	if keep && p.key != "" {
		for i, l := range p.lines {
			if l.Row != nil && l.Row.Key == p.key {
				p.sel = i
			}
		}
	}
	p.settle()
}

func (p *sessionLogPopup) settle() {
	p.key = ""
	if r := p.current(); r != nil {
		p.key = r.Key
	}
}

func (p *sessionLogPopup) current() *domain.SessionLogRow {
	if p.sel < 0 || p.sel >= len(p.lines) {
		return nil
	}
	return p.lines[p.sel].Row
}

// move steps n sessions down (up when negative), over the headings.
func (p *sessionLogPopup) move(n int) {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for i := p.sel + step; i >= 0 && i < len(p.lines) && n > 0; i += step {
		if p.lines[i].Row != nil {
			p.sel = i
			n--
		}
	}
	p.settle()
}

func (p *sessionLogPopup) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	p.note = ""
	switch key := msg.String(); key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		if p.input.Value() == "" {
			return m.popLayer(), nil
		}
		p.input = newTextField("")
		p.layout(m, false)
	case "up":
		p.move(-1)
	case "down":
		p.move(1)
	case "pgup":
		p.move(-popupFilterPage)
	case "pgdown":
		p.move(popupFilterPage)
	case "tab":
		p.view = domain.SessionLogByRepo - p.view
		if m.promptStore != nil {
			if err := m.promptStore.SetSessionLogByRepo(p.view == domain.SessionLogByRepo); err != nil {
				m.statusMsg = i18n.T("could not save: %s", err.Error())
			}
		}
		p.layout(m, true)
	case "ctrl+s":
		p.scoped = !p.scoped
		p.layout(m, true)
	case "ctrl+x":
		return p.forget(m)
	case "enter":
		return p.resume(m, false)
	case "ctrl+y":
		return p.resume(m, true)
	default:
		before := p.input.Value()
		p.input.HandleEditKey(msg)
		if p.input.Value() != before {
			p.layout(m, false)
		}
	}
	return m, nil
}

// leave closes the window, and the sessions popup it was opened from.
func (p *sessionLogPopup) leave(m Model) Model {
	m = m.popLayer()
	if _, ok := m.topLayer().(*sessionsPopup); ok {
		m = m.popLayer()
	}
	return m
}

// forget asks, then takes the row off the list.
func (p *sessionLogPopup) forget(m Model) (Model, tea.Cmd) {
	r := p.current()
	if r == nil {
		return m, nil
	}
	if r.Run != domain.SessionNotRunning {
		p.note = i18n.T("it is running: end it first")
		return m, nil
	}
	key, name := r.Key, domain.SessionTitle(r.Label, r.Name)
	if r.Title != "" {
		name += " — " + sanitizeLine(r.Title)
	}
	m.modal = &decisionState{
		repo: "", // about a row of the list, often of a repository that is not open
		req: engine.DecisionRequest{
			ID:      "session-log-forget",
			Prompt:  i18n.T("Remove this session from the list? The agent keeps its conversation.\n\n%s", name),
			Options: []string{"cancel", "remove"},
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt != "remove" {
				return m, nil
			}
			return m, func() tea.Msg {
				if err := domain.ForgetSessionIn(p.dir, key); err != nil {
					return sessionLogMsg{p: p, err: err}
				}
				return p.load()()
			}
		},
	}
	return m, nil
}

// noResumeText says why a row cannot be resumed.
func noResumeText(r *domain.SessionLogRow) string {
	switch r.NoResume {
	case "":
		return ""
	case domain.NoResumeAmbiguous:
		return i18n.T("cannot be resumed: two Codex sessions started here at the same moment")
	}
	return i18n.T("cannot be resumed: gg does not know this agent's session id")
}

// logDayText names a day: Today, Yesterday, else the date.
func logDayText(day time.Time) string {
	y, mo, d := clock.Now().In(day.Location()).Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, day.Location())
	switch {
	case day.Equal(today):
		return i18n.T("Today")
	case day.Equal(today.AddDate(0, 0, -1)):
		return i18n.T("Yesterday")
	}
	return day.Format(time.DateOnly)
}

// sessionLogRowText lays one session out in w columns: what it is on the
// left, its mode and state on the right.
func sessionLogRowText(r *domain.SessionLogRow, w int) string {
	mark, state := "○", r.LastUsed.In(clock.Now().Location()).Format("15:04")
	switch r.Run {
	case domain.SessionHere:
		mark = "●"
		if state = sessionActivityText(r.Live); state == "" {
			state = i18n.T("running")
		}
	case domain.SessionElsewhere:
		mark, state = "●", i18n.T("runs in another gg")
	}
	if r.Yolo {
		state = "yolo  " + state
	}
	title := sanitizeLine(r.Title)
	if title == "" {
		title = i18n.T("(no title yet)")
	}
	left := "└ " + mark + " " + sanitizeLine(domain.SessionTitle(r.Label, r.Name)) + "  " + title
	room := w - runewidth.StringWidth(state) - 2
	if room < 10 {
		return truncate(left, w)
	}
	return padRight(truncate(left, room), room) + "  " + state
}

func (p *sessionLogPopup) lineText(l domain.SessionLogLine, w int) (string, lipgloss.Style) {
	switch l.Kind {
	case domain.LineDay:
		return logDayText(l.Day), lipgloss.NewStyle().Bold(true)
	case domain.LineRepo:
		return headingText(sanitizeLine(l.Text)), lipgloss.NewStyle().Bold(true)
	case domain.LineBranch:
		name := sanitizeLine(l.Text)
		if name == "" {
			name = i18n.T("(detached HEAD)")
		}
		name = truncate(name, max(w-12, 8))
		if p.gone[l.Path] {
			return truncate(name+"  "+i18n.T("(worktree removed)"), w), st().dim
		}
		return name + "  " + elidePath(l.Path, max(w-runewidth.StringWidth(name)-2, 8)), lipgloss.NewStyle()
	}
	style := lipgloss.NewStyle()
	if l.Row.NoResume != "" && l.Row.Run == domain.SessionNotRunning {
		style = st().dim
	}
	return sessionLogRowText(l.Row, w), style
}

func (p *sessionLogPopup) title(m Model) string {
	view, scope := i18n.T("by day"), i18n.T("all repositories")
	if p.view == domain.SessionLogByRepo {
		view = i18n.T("by repository")
	}
	switch {
	case p.scoped && m.ws != nil:
		scope = i18n.T("this workspace")
	case p.scoped:
		scope = i18n.T("this repository")
	}
	return i18n.T("Agent sessions") + " ─ " + view + " · " + scope
}

func (p *sessionLogPopup) render(m Model, below string) string {
	w, h := m.overlayDims()
	inner := popupResolveWidth(w, p.maximized, popupWideInnerWidth(w))
	cw := popupTextWidth(inner)
	rowsH := popupResolveRowCap(p.maximized, h, max(min(h-14, 24), 3)) // the box keeps its height while the list shrinks

	var body []string
	switch {
	case p.err != nil:
		body = []string{truncate(i18n.T("cannot read the session history: %s", p.err.Error()), cw)}
	case !p.loaded:
		body = []string{i18n.T("Loading…")}
	case len(p.rows) == 0:
		body = []string{truncate(i18n.T("No sessions yet. Agents you start here will be listed."), cw)}
	case len(p.lines) == 0:
		body = []string{i18n.T("(no match)")}
	default:
		rows, anchor := make([]winRow, 0, len(p.lines)), 0
		for i, l := range p.lines {
			if l.Depth == 0 && i > 0 {
				rows = append(rows, winRow{}) // the main groups stand apart
			}
			lead := strings.Repeat(" ", 2*l.Depth)
			text, style := p.lineText(l, max(cw-len(lead), 10))
			if i == p.sel {
				// A session is always indented: the cursor stands in its indent.
				lead, style, anchor = "> "+lead[2:], st().selectedRow, len(rows)
			}
			rows = append(rows, winRow{text: lead + text, style: style})
		}
		body = renderWindow(rows, winOpts{w: cw, h: rowsH, anchor: anchor})
	}
	for len(body) < rowsH {
		body = append(body, "")
	}
	note := p.note
	if r := p.current(); note == "" && r != nil && r.Run == domain.SessionNotRunning {
		note = noResumeText(r)
	}
	lines := append([]string{p.title(m), viewField("> ", p.input, true, cw), ""}, body...)
	lines = append(lines, st().dim.Render(truncate(note, cw)))
	lines = append(lines, hintLines(cw, strings.Split(p.hint(), "  ")...))
	return overlayCenter(clipToHeight(below, h), popupBox(inner, strings.Join(lines, "\n")), w, h)
}

func (p *sessionLogPopup) hint() string {
	other := i18n.T("by repository")
	if p.view == domain.SessionLogByRepo {
		other = i18n.T("by day")
	}
	return i18n.T("[enter] open/resume  [ctrl+y] other mode  [tab] %s  [ctrl+s] scope  [ctrl+x] remove  [ctrl+t] full  [esc] close", other)
}
