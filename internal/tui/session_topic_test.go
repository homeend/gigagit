package tui

import (
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/domain"
)

// Serial: installs a static state watcher.
func TestSessionTopicText(t *testing.T) {
	w := domain.NewStaticStates(nil)
	w.SetTopic("s1", "Fix the\tlogin\x1b[31m redirect")
	defer domain.UseSessionStates(w)()
	if got := sessionTopicText("s1"); !strings.HasPrefix(got, "  Fix the") || strings.ContainsAny(got, "\t\x1b") {
		t.Errorf("topic = %q", got)
	}
	if got := sessionTopicText("s2") + sessionTopicText(""); got != "" {
		t.Errorf("no topic = %q", got)
	}
}

// The selected row's tooltip shows the topic the panel cuts.
func TestSessionTopicTooltip(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	id := startTestSession(t, m, "sleep 60").Info().ID
	w := domain.NewStaticStates(nil) // after the start: a new manager brings its own watcher
	defer domain.UseSessionStates(w)()
	const topic = "Workspace repository rename detection"
	w.SetTopic(id, topic)
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m = m.activateTab(p)
		m.focus = p
		found := false
		for i := range m.displayIndices(p) {
			m.sel[p] = i
			if s, ok := m.selectedSession(); ok && s.ID == id {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("panel %v: no session row", p)
		}
		lines, _, _, ok := m.tooltip()
		if !ok || !strings.Contains(strings.Join(lines, ""), topic) {
			t.Errorf("panel %v: tooltip %v %q", p, ok, lines)
		}
		// With its console open beside the panels, the usual way to be on the row.
		m.console = &consoleState{id: id}
		if lines, _, _, ok := m.tooltip(); !ok || !strings.Contains(strings.Join(lines, ""), topic) || !strings.Contains(m.View(), topic) {
			t.Errorf("panel %v, console open: tooltip %v %q", p, ok, lines)
		}
		m.console.maximized = true
		if _, _, _, ok := m.tooltip(); ok {
			t.Errorf("panel %v: a tooltip over a maximised console", p)
		}
		m.console = nil
		// A title comes by itself: it must not decide which rows a filter shows.
		l := m.listFor(p)
		i := m.displayIndices(p)[m.sel[p]]
		if row := l.Row(i); !strings.HasSuffix(row, "  "+topic) || !strings.Contains(row, "running") {
			t.Errorf("panel %v: row %q", p, row)
		}
		if h := l.(haystacker).Haystack(i); strings.Contains(h, topic) || !strings.Contains(h, "running") {
			t.Errorf("panel %v: filter text %q", p, h)
		}
	}
}

// The main groups stand apart and start in the title's column; the cursor
// stands in its row's indent and stays on screen.
func TestSessionLogGroups(t *testing.T) {
	m, p := logModel(t, 120, 40)
	inside := func(m Model) []string {
		var out []string
		for _, l := range strings.Split(m.View(), "\n") {
			if a := strings.Index(l, "║"); a >= 0 {
				l = l[a+len("║"):]
				out = append(out, strings.TrimRight(l[:strings.Index(l, "║")], " "))
			}
		}
		return out
	}
	at := func(lines []string, want string) int {
		for i, l := range lines {
			if strings.HasPrefix(l, want) {
				return i
			}
		}
		t.Fatalf("no line starts with %q:\n%s", want, strings.Join(lines, "\n"))
		return -1
	}
	check := func(first, second string) {
		t.Helper()
		lines := inside(m)
		at(lines, "  Agent sessions")
		a, b := at(lines, "  "+first), at(lines, "  "+second)
		if lines[a-1] != "" || lines[a-2] == "" {
			t.Errorf("not exactly one empty line above the first group:\n%s", strings.Join(lines, "\n"))
		}
		if lines[b-1] != "" || lines[b-2] == "" {
			t.Errorf("not exactly one empty line between the groups:\n%s", strings.Join(lines, "\n"))
		}
		at(lines, "  >     └ ○ Claude (yolo)")
	}
	day := logDayText(p.lines[0].Day)
	last := ""
	for _, l := range p.lines {
		if l.Kind == domain.LineDay {
			last = logDayText(l.Day)
		}
	}
	check(day, last)
	m, _ = pressAll(t, m, "tab")
	check("[here]", "[notes]")

	m.height = 20
	for range 5 {
		m, _ = pressAll(t, m, "down")
		if v := strings.Join(inside(m), "\n"); !strings.Contains(v, "\n  >     └") {
			t.Fatalf("the cursor left the window:\n%s", v)
		}
	}
}
