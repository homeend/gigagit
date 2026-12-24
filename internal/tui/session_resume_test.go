package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/gittest"
	"github.com/homeend/gigagit/internal/promptstate"
)

// resumeRig is a model with a stored history and a stub claude that writes
// its arguments and stays open. Serial tests only: the state directory and
// the session manager are the process's.
type resumeRig struct {
	bin, args, state string
}

func newResumeRig(t *testing.T) *resumeRig {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	dir := t.TempDir()
	r := &resumeRig{bin: filepath.Join(dir, "claude"), args: filepath.Join(dir, "args"), state: filepath.Join(dir, "state")}
	if err := os.WriteFile(r.bin, []byte("#!/bin/sh\necho \"$@\" >> "+r.args+"\nsleep 20\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", r.state)
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() { domain.Sessions().KillAll(t.Context()); restore() })
	return r
}

type stored struct {
	id, agent, command, repo, worktree, branch string
	yolo                                       bool
}

func (r *resumeRig) store(t *testing.T, convs ...stored) {
	t.Helper()
	out := "format = 1\n"
	for i, c := range convs {
		at := time.Now().Add(-time.Duration(i+1) * time.Minute).UTC().Format(time.RFC3339)
		out += fmt.Sprintf("\n[[conversation]]\nagent = %q\nid = %q\ntitle = %q\nlabel = \"Claude\"\ncommand = %q\nyolo = %v\nrepo_path = %q\nrepo_name = \"r\"\nworktree = %q\nbranch = %q\ncreated = %s\nlast_used = %s\n",
			c.agent, c.id, "title "+c.id, c.command, c.yolo, c.repo, c.worktree, c.branch, at, at)
	}
	if err := os.MkdirAll(filepath.Join(r.state, "gg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.state, "gg", "agent-sessions.toml"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
}

// argv is what the stub was started with, "" when it was not.
func (r *resumeRig) argv(t *testing.T) string {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if raw, err := os.ReadFile(r.args); err == nil && strings.HasSuffix(string(raw), "\n") {
			all := strings.TrimSpace(string(raw))
			if _, after, hooked := strings.Cut(all, "claude-hooks.json "); hooked {
				return after
			}
			return all
		}
	}
	return ""
}

func resumeModel(t *testing.T, m Model) Model {
	t.Helper()
	m.width, m.height = 120, 40
	m.promptStore = promptstate.NewFileStore(filepath.Join(t.TempDir(), "prompts.toml"))
	return m
}

// openLog opens the window with the stored history loaded.
func openLog(t *testing.T, m Model) (Model, *sessionLogPopup) {
	t.Helper()
	m, _ = pressAll(t, m, "alt+r")
	p := m.topLayer().(*sessionLogPopup)
	mm, _ := m.Update(p.load()())
	return mm.(Model), p
}

// landStart runs cmd's parts until the session has started and applies it.
func landResume(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	got := make(chan agentStartedMsg, 1)
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				go run(sub)
			}
		case agentStartedMsg:
			got <- msg
		}
	}
	go run(cmd)
	select {
	case msg := <-got:
		mm, _ := m.Update(msg)
		return mm.(Model)
	case <-time.After(8 * time.Second):
		t.Fatalf("nothing was started (status %q)", m.statusMsg)
		return m
	}
}

func approving(t *testing.T, m Model) *agentStartPopup {
	t.Helper()
	p, ok := m.topLayer().(*agentStartPopup)
	if !ok || p.stage != stageApprove {
		t.Fatalf("no approval: %T, status %q", m.topLayer(), m.statusMsg)
	}
	return p
}

func TestResumeKeepsModeAndAsksPerMode(t *testing.T) {
	r := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	root := m.worktrees[0].Path
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin + " <prompt>", repo: root, worktree: root, branch: "old-branch"})

	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if p := approving(t, m); strings.Contains(p.pick.Command, "c1") || !strings.Contains(m.View(), "Resume this session?") {
		t.Errorf("the approval holds the id: %q", p.pick.Command)
	}
	if _, err := os.Stat(r.args); err == nil {
		t.Fatal("started before the approval")
	}
	m, cmd := pressAll(t, m, "enter")
	m = landResume(t, m, cmd)
	if got := r.argv(t); got != "--resume c1" {
		t.Errorf("argv %q", got)
	}
	if m.console == nil || m.topLayer() != nil || !strings.Contains(m.statusMsg, "old-branch") {
		t.Errorf("console %+v, layer %T, status %q", m.console, m.topLayer(), m.statusMsg)
	}

	// It runs: enter opens it, the other mode is refused.
	id := m.console.id
	m = m.closeConsole()
	m, p := openLog(t, m)
	if m, _ = pressAll(t, m, "ctrl+y"); p.note == "" || m.topLayer() != layer(p) {
		t.Error("the other mode of a running session")
	}
	if m, _ = pressAll(t, m, "enter"); m.console == nil || m.console.id != id || len(domain.Sessions().List()) != 1 {
		t.Fatalf("a second one was started: %+v", domain.Sessions().List())
	}
	_ = domain.Sessions().KillAndRemove(id)
	time.Sleep(50 * time.Millisecond)

	// The other mode is another command: asked for once more, and kept.
	os.Remove(r.args)
	m = m.closeConsole()
	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "ctrl+y")
	approving(t, m)
	m, cmd = pressAll(t, m, "enter")
	m = landResume(t, m, cmd)
	if got := r.argv(t); got != "--resume c1 --dangerously-skip-permissions" {
		t.Errorf("argv %q", got)
	}
	_ = domain.Sessions().KillAndRemove(m.console.id)
	time.Sleep(50 * time.Millisecond)
	os.Remove(r.args)
	m = m.closeConsole()
	m, _ = openLog(t, m)
	m, cmd = pressAll(t, m, "enter") // approved, and yolo is now the row's mode
	landResume(t, m, cmd)
	if got := r.argv(t); got != "--resume c1 --dangerously-skip-permissions" {
		t.Errorf("argv %q", got)
	}
}

func TestResumeInMemberStaysInWorkspace(t *testing.T) {
	r := newResumeRig(t)
	m, b := workspaceOf(t, resumeModel(t, loadedModel(t)))
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin, repo: b.mainPath, worktree: b.mainPath, branch: "main"})
	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if m.ws == nil || m.liveRepo() != b {
		t.Fatalf("not in the member: ws %v, status %q", m.ws != nil, m.statusMsg)
	}
	approving(t, m)
	m, cmd := pressAll(t, m, "enter")
	m = landResume(t, m, cmd)
	if s, ok := domain.Sessions().Get(m.console.id); !ok || !domain.SameCheckout(s.Info().Dir, b.mainPath) {
		t.Errorf("%+v", m.console)
	}
}

func TestResumeElsewhereSwitchesThenStarts(t *testing.T) {
	r := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	other := gittest.BasicRepo(t, "b\n")
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin, repo: other, worktree: other, branch: "main"})
	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if m.switchTarget != other || m.consoleSwitch.start == nil {
		t.Fatalf("no switch under way: %q, status %q", m.switchTarget, m.statusMsg)
	}
	if _, ok := m.topLayer().(*agentStartPopup); ok {
		t.Fatal("it asked before the repository was there")
	}
	m = landLoad(t, m)
	approving(t, m)
	m, cmd := pressAll(t, m, "enter")
	if m = landResume(t, m, cmd); m.console == nil || r.argv(t) != "--resume c1" {
		t.Errorf("console %+v argv %q", m.console, r.argv(t))
	}
}

func TestSwitchRefusedStartsNothing(t *testing.T) {
	r := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	other := gittest.BasicRepo(t, "b\n")
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin, repo: other, worktree: other})
	m.running = true
	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if m.switchTarget == other || m.consoleSwitch.start != nil || !strings.Contains(m.statusMsg, "another repository") {
		t.Errorf("switched under a running operation: %q, status %q", m.switchTarget, m.statusMsg)
	}
}

func TestRemovedWorktreeOpensOnCancel(t *testing.T) {
	r := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	root := m.worktrees[0].Path
	gone := filepath.Join(root, "gone")
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin, repo: root, worktree: gone, branch: "x"},
		stored{id: "c2", agent: "junie", command: "junie", repo: root, worktree: gone, branch: "x"},
		stored{id: "c3", agent: "claude", command: r.bin, repo: "/nowhere", worktree: "/nowhere/x", branch: "x"})
	m, p := openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if m.modal == nil || m.modal.req.Options[m.modal.sel] != "cancel" {
		t.Fatalf("%+v", m.modal)
	}
	m, cmd := pressAll(t, m, "enter")
	if cmd != nil || m.topLayer() != layer(p) {
		t.Fatal("cancel must return to the list")
	}
	m, _ = pressAll(t, m, "enter", "down", "enter")
	approving(t, m)
	m, cmd = pressAll(t, m, "enter")
	m = landResume(t, m, cmd)
	if s, _ := domain.Sessions().Get(m.console.id); !domain.SameCheckout(s.Info().Dir, root) {
		t.Errorf("started in %s", s.Info().Dir)
	}

	m = m.closeConsole()
	m, p = openLog(t, m)
	for key, want := range map[string]string{"junie/c2": "resumes only there", "claude/c3": "not reachable"} {
		for i, l := range p.lines {
			if l.Row != nil && l.Row.Key == key {
				p.sel = i
			}
		}
		if m, _ = pressAll(t, m, "enter"); m.modal != nil || !strings.Contains(p.note, want) || m.topLayer() != layer(p) {
			t.Errorf("%s: modal %v note %q", key, m.modal != nil, p.note)
		}
	}
}

func TestUnresumableRowSaysWhy(t *testing.T) {
	m, p := logModel(t, 120, 40)
	m, cmd := pressAll(t, m, "pgdown", "enter")
	if p.key != "launch/k" || cmd != nil || p.note == "" || m.topLayer() != layer(p) {
		t.Errorf("on %s, note %q", p.key, p.note)
	}
	p.rows[0].Run = domain.SessionElsewhere
	p.layout(m, true)
	if m, cmd = pressAll(t, m, "pgup", "enter"); p.key != "claude/a" || cmd != nil || !strings.Contains(p.note, "another gg") {
		t.Errorf("on %s, note %q", p.key, p.note)
	}
	_ = m
}

// Pi has one mode: enter resumes it, ctrl+y says why there is no other.
func TestPiResumesInItsOneMode(t *testing.T) {
	r := newResumeRig(t)
	pi := filepath.Join(filepath.Dir(r.bin), "pi")
	if err := os.WriteFile(pi, []byte("#!/bin/sh\necho \"$@\" >> "+r.args+"\nsleep 20\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := resumeModel(t, loadedModel(t))
	root := m.worktrees[0].Path
	r.store(t, stored{id: "p1", agent: "pi", command: pi + " <prompt>", repo: root, worktree: root, branch: "main"})
	m, p := openLog(t, m)
	m, cmd := pressAll(t, m, "ctrl+y")
	if cmd != nil || m.topLayer() != layer(p) || !strings.Contains(p.note, "no other mode") {
		t.Fatalf("note %q, top %T", p.note, m.topLayer())
	}
	m, _ = pressAll(t, m, "enter")
	approving(t, m)
	if strings.Contains(m.View(), "adds a hook") {
		t.Error("gg adds no hook to Pi")
	}
	m, cmd = pressAll(t, m, "enter")
	landResume(t, m, cmd)
	if got := r.argv(t); got != "--session p1" {
		t.Errorf("argv %q", got)
	}
}

// The page's resume starts in the terminal, as its Start agent does.
func TestWebResumeStartsInTheTerminal(t *testing.T) {
	r := newResumeRig(t)
	installFakeHost(t)
	m := resumeModel(t, loadedModel(t)).ensureWeb()
	root := m.worktrees[0].Path
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin + " <prompt>", repo: root, worktree: root, branch: "main"})
	rows, err := domain.SessionLog(t.Context())
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	plan, err := domain.PlanResume(m.cfg, "web", rows[0], true)
	if err != nil {
		t.Fatal(err)
	}
	reply := make(chan webSessionReply, 1)
	m, leaf, why := m.webSessionStartLeaf(webSessionRequestMsg{reply: reply, req: domain.SessionStartRequest{Worktree: root, Command: plan.Tool, Resume: &plan, Cols: 90, Rows: 30}})
	if why != "" {
		t.Fatal(why)
	}
	_, _ = m.onWebSessionStarted(leaf().(webSessionStartedMsg))
	if got := <-reply; got.err != nil || r.argv(t) != "--resume c1 --dangerously-skip-permissions" {
		t.Errorf("%+v argv %q", got, r.argv(t))
	}
}

// The Settings row writes the global file and says when a repository's own
// settings keep the history off.
func TestToggleSessionHistory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := footerModel()
	m.repoConfigPath = filepath.Join(t.TempDir(), ".gg.toml")
	stored := func() bool {
		c, err := config.Load(config.DefaultGlobalPath(), "")
		if err != nil {
			t.Fatal(err)
		}
		return c.Console.DisableSessionHistory
	}
	if m = m.toggleSessionHistory(); !m.cfg.Console.DisableSessionHistory || !stored() {
		t.Fatalf("not off: %q", m.statusMsg)
	}
	if m = m.toggleSessionHistory(); m.cfg.Console.DisableSessionHistory || stored() || !strings.Contains(m.statusMsg, "alt+r") {
		t.Fatalf("not on: %q", m.statusMsg)
	}
	m = m.toggleSessionHistory()
	if err := os.WriteFile(m.repoConfigPath, []byte("[console]\ndisable_session_history = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m = m.toggleSessionHistory(); !m.cfg.Console.DisableSessionHistory || stored() || !strings.Contains(m.statusMsg, "this repo's settings turn it off") {
		t.Fatalf("the repo's setting: off=%v %q", m.cfg.Console.DisableSessionHistory, m.statusMsg)
	}
	// Not saved: the row keeps what is in effect.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", file)
	was := m.cfg.Console.DisableSessionHistory
	if m = m.toggleSessionHistory(); m.cfg.Console.DisableSessionHistory != was || !strings.Contains(m.statusMsg, "not saved") {
		t.Fatalf("a failed save: off=%v %q", m.cfg.Console.DisableSessionHistory, m.statusMsg)
	}
}

// Another switch before the first one landed: the session asked for with the
// first is not started in the second's repository.
func TestSecondSwitchDropsThePendingResume(t *testing.T) {
	r := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	b, c := gittest.BasicRepo(t, "b\n"), gittest.BasicRepo(t, "c\n")
	r.store(t, stored{id: "c1", agent: "claude", command: r.bin, repo: b, worktree: b, branch: "main"})
	m, _ = openLog(t, m)
	m, _ = pressAll(t, m, "enter")
	if m.consoleSwitch.start == nil {
		t.Fatal("no resume pending")
	}
	m = switchAndLoad(t, m, c)
	if p, ok := m.topLayer().(*agentStartPopup); ok {
		t.Errorf("asks to start %q in the wrong repository", p.pick.Command)
	}
}
