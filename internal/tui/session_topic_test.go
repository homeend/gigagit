package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/domain"
)

// Serial: installs a static state watcher. The row ends with what the session
// is about, so a narrow panel never cuts the state for it.
func TestSessionRowSaysWhatItIsAbout(t *testing.T) {
	w := domain.NewStaticStates(map[domain.SessionID]domain.SessionActivity{"s1": {State: domain.ActivityQuestion, Since: time.Now()}})
	w.SetTopic("s1", "Fix the\tlogin\x1b[31m redirect")
	w.SetTopic("s2", "Race gate")
	defer domain.UseSessionStates(w)()

	got := sessionRowBody(domain.SessionInfo{ID: "s1", Label: "Claude", Started: time.Now()})
	if !strings.HasPrefix(got, "└ ● Claude  needs input  Fix the") || strings.ContainsAny(got, "\t\x1b") {
		t.Errorf("running row = %q", got)
	}
	if got := sessionRowBody(domain.SessionInfo{ID: "s2", Label: "Codex", State: domain.SessionExited}); got != "└ ○ Codex  exited (0)  Race gate" {
		t.Errorf("ended row = %q", got)
	}
	if got := sessionRowBody(domain.SessionInfo{ID: "s3", Label: "Codex", State: domain.SessionExited}); got != "└ ○ Codex  exited (0)" {
		t.Errorf("row without a topic = %q", got)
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
