package tui

import (
	"maps"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// startTargets is one model per kind of row A / T act on or refuse; want is
// the worktree ("" = refused).
func startTargets(t *testing.T) map[string]struct {
	m    Model
	want string
} {
	t.Helper()
	type tgt = struct {
		m    Model
		want string
	}
	out := map[string]tgt{}
	dir, repo := newRepoDir(t)
	wt := filepath.Join(filepath.Dir(dir), "wt-feature")
	runGit(t, dir, "worktree", "add", "-b", "feature/a", wt, "main")
	runGit(t, dir, "branch", "loose", "main")
	base := loadModel(t, repo)
	base.width, base.height = 140, 40
	base.cfg.Tools.Command = []config.ToolCommand{
		{Category: "session", Name: "A", Mode: "session", Command: "sleep 5"},
		{Category: "session", Name: "B", Mode: "session", Command: "sleep 6"},
	}
	for name, want := range map[string]string{"feature/a": wt, "main": dir, "loose": ""} {
		m := base
		m.focus, m.activeLeftTab = panelBranches, panelBranches
		m.sel = maps.Clone(m.sel)
		selectBranchRow(t, &m, name)
		out["branch "+name] = tgt{m, want}
	}
	for i, w := range base.worktrees {
		m := base
		m.focus, m.activeLeftTab = panelWorktrees, panelWorktrees
		m.sel = maps.Clone(m.sel)
		m.sel[panelWorktrees] = i
		sel, ok := m.selectedWorktree()
		if !ok {
			t.Fatalf("no worktree row %d of %v", i, w)
		}
		out["worktree "+filepath.Base(sel.Path)] = tgt{m, sel.Path}
	}
	det, detPath := detachedRealModel(t)
	det.cfg.Tools.Command = base.cfg.Tools.Command
	out["detached"] = tgt{det, detPath}
	return out
}

func TestAgentKeyOpensThePopupForTheRow(t *testing.T) {
	t.Parallel()
	refusal := i18n.T("no worktree on this row: pick a worktree, or a branch checked out in one")
	for name, c := range startTargets(t) {
		foot := c.m.footerLine()
		if got := strings.Contains(foot, "[A] agent") && strings.Contains(foot, "[T] terminal"); got != (c.want != "") {
			t.Errorf("%s: hints shown = %v, want %v: %s", name, got, c.want != "", foot)
		}
		nm, _ := c.m.Update(keyMsg("A"))
		m := nm.(Model)
		p, _ := m.topLayer().(*agentStartPopup)
		if c.want == "" {
			nm, cmd := c.m.Update(keyMsg("T"))
			if p != nil || cmd != nil || m.statusMsg != refusal || nm.(Model).statusMsg != refusal {
				t.Errorf("%s: popup=%v terminal=%v status=%q, want the refusal", name, p != nil, cmd != nil, m.statusMsg)
			}
			continue
		}
		if p == nil || p.stage != stageChoose || model.KeyOf(p.worktree) != model.KeyOf(c.want) {
			t.Errorf("%s: popup %+v, want the agent list for %s", name, p, c.want)
		}
	}
}

func TestAgentKeysDoNothingElsewhere(t *testing.T) {
	t.Parallel()
	for _, p := range []panel{panelRemotes, panelFiles, panelStaged, panelTags, panelCommits} {
		m := loadedModel(t)
		m.focus = p
		for _, k := range []string{"A", "T"} {
			nm, cmd := m.Update(keyMsg(k))
			if got := nm.(Model); cmd != nil || got.topLayer() != nil || got.statusMsg != "" {
				t.Errorf("%s on panel %v: cmd=%v layer=%T status=%q", k, p, cmd != nil, got.topLayer(), got.statusMsg)
			}
		}
	}
}

// A fetch or a reload does not hold an agent back: the . menu never did.
func TestAgentKeyWorksWhileBusy(t *testing.T) {
	t.Parallel()
	for _, busy := range []func(*Model){func(m *Model) { m.running = true }, func(m *Model) { m.loading = true }} {
		m := loadedModel(t)
		m.focus = panelBranches
		busy(&m)
		nm, _ := m.Update(keyMsg("A"))
		if _, ok := nm.(Model).topLayer().(*agentStartPopup); !ok {
			t.Error("A did not open the agent list while gg is busy")
		}
	}
}

// Serial: installs a process-global session manager.
func TestTerminalKeyStartsInTheRowsWorktree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	c := startTargets(t)["branch feature/a"]
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() { domain.Sessions().KillAll(t.Context()); restore() })
	c.m.cfg.Console.Shell = "/bin/sh"
	nm, cmd := c.m.Update(keyMsg("T"))
	if cmd == nil {
		t.Fatal("T returned no command")
	}
	m := landStart(t, nm.(Model), cmd)
	s, ok := m.consoleSession()
	if !ok || !m.console.focused || s.Info().Label != "Terminal" {
		t.Fatalf("no focused terminal console: %+v", m.console)
	}
	if model.KeyOf(s.Info().Dir) != model.KeyOf(c.want) {
		t.Fatalf("started in %q, want %q", s.Info().Dir, c.want)
	}
}

// In a workspace A and T act on the row's own repository: it is switched to first.
func TestAgentKeyOnOtherMemberSwitchesFirst(t *testing.T) {
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m := loadedModel(t) // its own: a switch changes the workspace its copies share
		m.width, m.height = 160, 50
		m, b := openTwo(t, m)
		m = m.activateTab(p)
		row, _ := rowOfMember(m, p, 1)
		m.sel[p] = row
		var nm tea.Model
		nm, _ = m.Update(keyMsg("A"))
		got := nm.(Model)
		pop, _ := got.topLayer().(*agentStartPopup)
		if got.liveRepo() != b || pop == nil || model.KeyOf(pop.worktree) != b.key {
			t.Errorf("panel %v: live is B = %v, popup %+v", p, got.liveRepo() == b, pop)
		}

		m2 := loadedModel(t)
		m2.width, m2.height = 160, 50
		m2, b2 := openTwo(t, m2)
		m2 = m2.activateTab(p)
		m2.sel[p] = row
		nm, cmd := m2.Update(keyMsg("T")) // the start itself is the cmd, not run here
		if got := nm.(Model); got.liveRepo() != b2 || cmd == nil || got.statusMsg != i18n.T("starting a terminal…") {
			t.Errorf("panel %v: T: live is B = %v, cmd %v, status %q", p, got.liveRepo() == b2, cmd != nil, got.statusMsg)
		}
	}
}

// selectSessionRow puts panel p's cursor on session id's sub-row.
func selectSessionRow(t *testing.T, m Model, p panel, id domain.SessionID) Model {
	t.Helper()
	m = m.activateTab(p)
	m.sel = maps.Clone(m.sel)
	for i := range m.panelLen(p) {
		m.sel[p] = i
		if info, ok := m.selectedSession(); ok && info.ID == id {
			return m
		}
	}
	t.Fatalf("panel %v lists no sub-row of %s", p, id)
	return m
}

// On a session's sub-row A and T act on the worktree it is listed under;
// its . menu stays the session's own.
// Serial: installs a process-global session manager.
func TestAgentKeysOnASessionRow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	c := startTargets(t)["branch feature/a"]
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() { domain.Sessions().KillAll(t.Context()); restore() })
	c.m.cfg.Console.Shell = "/bin/sh"
	s, err := domain.Sessions().Start(agentsession.StartSpec{
		Label: "Agent", Dir: c.want, Argv: []string{"/bin/sh", "-c", "sleep 30"}, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m := selectSessionRow(t, c.m, p, s.Info().ID)
		if foot := m.footerLine(); !strings.Contains(foot, "[A] agent") || !strings.Contains(foot, "[T] terminal") {
			t.Errorf("panel %v: no hints: %s", p, foot)
		}
		if got := ids(availableActions(m)); got["start-agent"] || got["open-terminal"] || !got["session-open"] {
			t.Errorf("panel %v: the session's menu changed: %v", p, got)
		}
		nm, _ := m.Update(keyMsg("A"))
		pop, _ := nm.(Model).topLayer().(*agentStartPopup)
		if pop == nil || model.KeyOf(pop.worktree) != model.KeyOf(c.want) {
			t.Errorf("panel %v: A: popup %+v, want one for %s", p, pop, c.want)
		}
		nm, cmd := m.Update(keyMsg("T"))
		if cmd == nil {
			t.Fatalf("panel %v: T returned no command (status %q)", p, nm.(Model).statusMsg)
		}
		got := landStart(t, nm.(Model), cmd)
		term, ok := got.consoleSession()
		if !ok || term.Info().Label != "Terminal" || model.KeyOf(term.Info().Dir) != model.KeyOf(c.want) {
			t.Errorf("panel %v: T started %+v, want a terminal in %s", p, got.console, c.want)
		}
	}
}

// The same on a session row of another repository of the workspace.
// Serial: installs a process-global session manager.
func TestAgentKeyOnOtherMembersSessionRow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, b := openTwo(t, m)
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() { domain.Sessions().KillAll(t.Context()); restore() })
	s, err := domain.Sessions().Start(agentsession.StartSpec{
		Label: "Agent", Dir: b.defaultWorktree(), Argv: []string{"/bin/sh", "-c", "sleep 30"}, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	m = selectSessionRow(t, m, panelBranches, s.Info().ID)
	nm, _ := m.Update(keyMsg("A"))
	got := nm.(Model)
	pop, _ := got.topLayer().(*agentStartPopup)
	if got.liveRepo() != b || pop == nil || model.KeyOf(pop.worktree) != b.key {
		t.Fatalf("live is B = %v, popup %+v", got.liveRepo() == b, pop)
	}
}
