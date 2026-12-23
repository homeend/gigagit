package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/domain"
)

// logRows is a small history: two repositories, two days.
func logRows(root string) []domain.SessionLogRow {
	now := clock.Now()
	at := func(d time.Duration) time.Time { return now.Add(-d) }
	return []domain.SessionLogRow{
		{Key: "claude/a", Agent: "claude", Label: "Claude (yolo)", Name: "spec", Title: "Session history", Yolo: true, Repo: "here", RepoPath: root, Worktree: root, Branch: "main", LastUsed: at(time.Second)},
		{Key: "codex/b", Agent: "codex", Label: "Codex", Title: "Race gate", Repo: "here", RepoPath: root, Worktree: root, Branch: "main", LastUsed: at(2 * time.Second)},
		{Key: "junie/c", Agent: "junie", Label: "Junie", Title: "Anchors page", Repo: "notes", RepoPath: "/nowhere/notes", Worktree: "/nowhere/notes", Branch: "fix/x", LastUsed: at(72 * time.Hour)},
		{Key: "launch/k", Agent: "kimi", Label: "Kimi", NoResume: domain.NoResumeAgent, Repo: "notes", RepoPath: "/nowhere/notes", Worktree: "/nowhere/notes", Branch: "fix/x", LastUsed: at(73 * time.Hour)},
	}
}

func pressAll(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var mm tea.Model
		mm, cmd = m.Update(keyMsg(k))
		m = mm.(Model)
	}
	return m, cmd
}

// logModel has the window open over rows.
func logModel(t *testing.T, w, h int) (Model, *sessionLogPopup) {
	t.Helper()
	m := loadedModel(t)
	m.width, m.height = w, h
	m, _ = pressAll(t, m, "alt+r")
	p, ok := m.topLayer().(*sessionLogPopup)
	if !ok {
		t.Fatalf("alt+r opened %T", m.topLayer())
	}
	if !strings.Contains(m.View(), "Loading…") {
		t.Error("no word while it loads")
	}
	mm, _ := m.Update(sessionLogMsg{p: p, rows: logRows(m.worktrees[0].Path), gone: map[string]bool{"/nowhere/notes": true}})
	return mm.(Model), p
}

func TestAltRTogglesFromPanelsAndBoundConsole(t *testing.T) {
	m, _ := logModel(t, 120, 40)
	if m, _ = pressAll(t, m, "alt+r"); m.topLayer() != nil {
		t.Error("the second alt+r leaves it open")
	}
	s := startTestSession(t, m, "cat -v; sleep 5")
	m, _ = m.openConsole(s.Info().ID)
	m.console.focused, m.focus = true, panelCommits
	m, _ = pressAll(t, m, "alt+r")
	if _, ok := m.topLayer().(*sessionLogPopup); !ok {
		t.Fatalf("a bound console swallowed alt+r: %T", m.topLayer())
	}
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(s.Text(), "^[r") {
		t.Error("the agent got the key")
	}
}

func TestAltRWaitsForOtherInput(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	m, _ = pressAll(t, m, "ctrl+p", "alt+r")
	if _, ok := m.topLayer().(*commandPalette); !ok {
		t.Errorf("alt+r opened over a popup being typed in: %T", m.topLayer())
	}
	m, _ = pressAll(t, m, "esc")
	m, _ = m.openSessionsPopup(false)
	m, _ = pressAll(t, m, "alt+r")
	if _, ok := m.topLayer().(*sessionLogPopup); !ok {
		t.Errorf("not over ctrl+\\'s list: %T", m.topLayer())
	}
}

func TestHistoryKeyIsConfigurable(t *testing.T) {
	m := loadedModel(t)
	m.cfg.Console.HistoryKey = "ctrl+y"
	if m, _ = pressAll(t, m, "alt+r"); m.topLayer() != nil {
		t.Error("alt+r still opens it")
	}
	m, _ = pressAll(t, m, "ctrl+y")
	if _, ok := m.topLayer().(*sessionLogPopup); !ok {
		t.Error("the configured key does not")
	}
}

func TestTypingFiltersAndMovesCursor(t *testing.T) {
	m, p := logModel(t, 120, 40)
	if p.key != "claude/a" {
		t.Fatalf("the cursor starts on %q, want the newest", p.key)
	}
	m = typeText(t, m, "anchors")
	if v := m.View(); p.key != "junie/c" || strings.Contains(v, "Race gate") || !strings.Contains(v, "[notes]") || !strings.Contains(v, "(worktree removed)") {
		t.Errorf("on %q\n%s", p.key, v)
	}
	if m = typeText(t, m, "zz"); p.current() != nil || !strings.Contains(m.View(), "(no match)") {
		t.Error("no match is not said")
	}
}

func TestEscClearsThenCloses(t *testing.T) {
	m, p := logModel(t, 120, 40)
	m = typeText(t, m, "race")
	if m, _ = pressAll(t, m, "esc"); m.topLayer() == nil || p.input.Value() != "" || p.key != "claude/a" {
		t.Fatalf("esc must clear first: %q on %q", p.input.Value(), p.key)
	}
	if m, _ = pressAll(t, m, "esc"); m.topLayer() != nil {
		t.Error("then close")
	}
}

func TestCursorSkipsHeadings(t *testing.T) {
	m, p := logModel(t, 120, 40)
	var seen []string
	for range 5 {
		seen = append(seen, p.key)
		m, _ = pressAll(t, m, "down")
	}
	if got := strings.Join(seen, " "); got != "claude/a codex/b junie/c launch/k launch/k" {
		t.Errorf("down walks %s", got)
	}
	if !strings.Contains(m.View(), "gg does not know this agent's session id") {
		t.Error("the reason is not shown")
	}
	if m, _ = pressAll(t, m, "pgup"); p.key != "claude/a" {
		t.Errorf("pgup lands on %s", p.key)
	}
}

func TestTabSwitchesViewAndIsRemembered(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m, p := logModel(t, 120, 40)
	m, _ = pressAll(t, m, "down", "tab")
	if p.key != "codex/b" || p.lines[0].Kind != domain.LineRepo || !strings.Contains(m.View(), "by repository") {
		t.Fatalf("on %s, first line %v", p.key, p.lines[0].Kind)
	}
	m, _ = pressAll(t, m, "alt+r", "alt+r")
	if q := m.topLayer().(*sessionLogPopup); q.view != domain.SessionLogByRepo {
		t.Error("the view is not remembered")
	}
}

func TestCtrlSScopesToRepository(t *testing.T) {
	m, p := logModel(t, 120, 40)
	m, _ = pressAll(t, m, "ctrl+s")
	if v := m.View(); strings.Contains(v, "Anchors page") || !strings.Contains(v, "this repository") || !strings.Contains(v, "Race gate") {
		t.Errorf("%s", v)
	}
	if m, _ = pressAll(t, m, "ctrl+s"); len(p.lines) < 8 {
		t.Error("the second press shows all again")
	}
}

func TestCtrlSScopesToWorkspace(t *testing.T) {
	m := wsFilterModel(t)
	p := &sessionLogPopup{input: newTextField(""), loaded: true, scoped: true}
	for _, r := range m.ws.members {
		p.rows = append(p.rows, domain.SessionLogRow{Key: r.mainPath, RepoPath: r.mainPath, LastUsed: clock.Now()})
	}
	p.rows = append(p.rows, domain.SessionLogRow{Key: "other", RepoPath: "/nowhere", LastUsed: clock.Now()})
	p.layout(m, false)
	n := 0
	for _, l := range p.lines {
		if l.Row != nil {
			n++
		}
	}
	if n != len(m.ws.members) || n < 2 {
		t.Errorf("%d sessions of %d members", n, len(m.ws.members))
	}
}

func TestReloadKeepsTheCursor(t *testing.T) {
	m, p := logModel(t, 120, 40)
	m, _ = pressAll(t, m, "down")
	rows := logRows(m.worktrees[0].Path)
	rows = append(rows, domain.SessionLogRow{Key: "claude/new", Title: "new", RepoPath: "/z", LastUsed: clock.Now().Add(time.Second)})
	mm, _ := m.Update(sessionLogMsg{p: p, rows: rows})
	if p.key != "codex/b" {
		t.Errorf("a reload moved the cursor to %s", p.key)
	}
	_, cmd := mm.(Model).popLayer().onSessionLogTick(sessionLogTickMsg{p})
	if cmd != nil {
		t.Error("a closed window keeps reading")
	}
}

func TestCtrlXAsksCancelFirst(t *testing.T) {
	m, p := logModel(t, 120, 40)
	m, _ = pressAll(t, m, "ctrl+x")
	if m.modal == nil || m.modal.req.Options[m.modal.sel] != "cancel" {
		t.Fatalf("%+v", m.modal)
	}
	m, cmd := pressAll(t, m, "enter")
	if m.modal != nil || cmd != nil || len(p.rows) != 4 || m.topLayer() == nil {
		t.Error("cancel must change nothing")
	}
	p.rows[0].Run = domain.SessionHere
	p.layout(m, true)
	if m, _ = pressAll(t, m, "ctrl+x"); m.modal != nil || p.note == "" {
		t.Error("a running session is removed from the list")
	}
}

func TestEnterOpensTheRunningConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, "sleep 5")
	m, _ = pressAll(t, m, "alt+r")
	p := m.topLayer().(*sessionLogPopup)
	rows := logRows(m.worktrees[0].Path)
	rows[0].Run, rows[0].Live = domain.SessionHere, s.Info().ID
	mm, _ := m.Update(sessionLogMsg{p: p, rows: rows})
	m, _ = pressAll(t, mm.(Model), "enter")
	if m.topLayer() != nil || m.console == nil || m.console.id != s.Info().ID {
		t.Errorf("layer %T console %+v", m.topLayer(), m.console)
	}
}

func TestSessionLogFitsItsWindow(t *testing.T) {
	for _, size := range [][2]int{{60, 20}, {80, 24}, {200, 50}} {
		m, p := logModel(t, size[0], size[1])
		p.rows[0].Title = strings.Repeat("漢字のとても長い題名 ", 12)
		p.rows[1].Branch = strings.Repeat("very/long/branch", 8)
		p.rows[1].Worktree = filepath.Join("/a", strings.Repeat("deep/", 40), "leaf")
		p.layout(m, true)
		for _, max := range []bool{false, true} {
			p.maximized = max
			lines := strings.Split(m.View(), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v max=%v: %d lines", size, max, len(lines))
			}
			for _, l := range lines {
				if lipgloss.Width(l) > size[0] {
					t.Fatalf("%v max=%v: %d columns: %q", size, max, lipgloss.Width(l), l)
				}
			}
			if v := m.View(); !strings.Contains(v, "yolo") || !strings.Contains(v, "╰") || (size[0] >= 80 && !strings.Contains(v, "leaf")) {
				t.Errorf("%v max=%v: something is cut away\n%s", size, max, v)
			}
		}
	}
}
