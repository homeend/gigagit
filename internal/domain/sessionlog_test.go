package domain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/config"
)

const stubConv = "5a7032d6-b45c-4341-8997-79b6f5d4102a"

// logStore installs a session history over a temp directory and a session
// manager of its own (serial tests only).
func logStore(t *testing.T) *agenthist.FileStore {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Cleanup(UseSessionManager(agentsession.NewManager()))
	t.Cleanup(func() { Sessions().KillAll(context.Background()) })
	return agenthist.NewFileStore(sessionLogRoot(os.Getenv))
}

// stubClaude is a `claude` that runs its own hooks as the real one does —
// from the file --settings names — then stays open, writing its arguments
// to args and setting a title.
func stubClaude(t *testing.T) (bin, args string) {
	t.Helper()
	dir := t.TempDir()
	bin, args = filepath.Join(dir, "claude"), filepath.Join(dir, "args")
	script := `#!/bin/sh
printf '%s\n' "$@" > ` + args + `
printf '\033]0;\342\234\263 Claude Code\007'
if [ "$1" = --settings ]; then
  cmd=$(sed -n 's/^ *"command": "\(.*\)",*$/\1/p' "$2" | head -1)
  echo '{"session_id":"` + stubConv + `","hook_event_name":"UserPromptSubmit","prompt":"why is it red"}' | sh -c "$cmd"
  printf '\033]0;\342\234\263 Race gate\007'
fi
sleep 30
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, args
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

func sessionTool(command string) config.ToolCommand {
	return config.ToolCommand{Category: "session", Name: "Claude", Mode: "session", Command: command}
}

// Serial: process-global session manager and state directory.
func TestStartAgentIsRecorded(t *testing.T) {
	st := logStore(t)
	defer UseTitleSettle(10 * time.Millisecond)()
	SessionStates()
	bin, args := stubClaude(t)
	dir := cleanDir(t)
	svc := Open(dir)
	sess, _, err := svc.StartAgentSession(context.Background(), sessionTool(bin+" --dangerously-skip-permissions <prompt>"), dir, "", 80, 20, nil, "",
		SpawnRecord{Name: "gate", Record: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	var c agenthist.Conversation
	eventually(t, "the conversation with claude's own title", func() bool {
		_, cs, _ := st.Load()
		if len(cs) == 1 {
			c = cs[0]
		}
		return c.Title == "Race gate"
	})
	branch, _ := svc.CurrentBranch(context.Background())
	if c.ID != stubConv || !c.Yolo || c.Name != "gate" || c.Agent != "claude" || c.Worktree != dir || c.RepoPath != dir || c.Branch != branch || c.Branch == "" {
		t.Errorf("%+v", c)
	}
	if c.Command != bin+" --dangerously-skip-permissions <prompt>" {
		t.Errorf("the stored command is not the user's: %q", c.Command)
	}
	ls, _, _ := st.Load()
	if len(ls) != 1 || ls[0].Session != FullSessionID(sess.Info().ID) || ls[0].Conv != stubConv {
		t.Errorf("%+v", ls)
	}
	if raw, _ := os.ReadFile(args); !strings.HasPrefix(string(raw), "--settings\n") {
		t.Errorf("argv %q", raw)
	}
}

func TestLaunchEndsWithItsSession(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	sess, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool("sleep 30"), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if ls, _, _ := st.Load(); len(ls) != 1 {
		t.Fatalf("%+v", ls)
	}
	_ = Sessions().Kill(sess.Info().ID)
	eventually(t, "the launch is gone, the row stays", func() bool { ls, cs, _ := st.Load(); return len(ls) == 0 && len(cs) == 1 })
}

func TestStartSurvivesBrokenStore(t *testing.T) {
	logStore(t)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked) // no directory can be made under a file
	bin, args := stubClaude(t)
	dir := cleanDir(t)
	if _, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool(bin+" -x"), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the original command", func() bool { raw, _ := os.ReadFile(args); return string(raw) == "-x\n" })
}

func TestAgentWithoutAnIDIsARow(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	for i, cmd := range []string{"sleep 30", "cd . && sleep 30"} {
		if _, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool(cmd), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err != nil {
			t.Fatal(err)
		}
		if _, cs, _ := st.Load(); len(cs) != i+1 || cs[0].NoResume != agenthist.NoResumeAgent {
			t.Fatalf("%+v", cs)
		}
	}
}

func TestFailedStartLeavesNothing(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	gone := filepath.Join(dir, "gone")
	if _, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool("sleep 30"), gone, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err == nil {
		t.Fatal("started in a missing folder")
	}
	if ls, cs, _ := st.Load(); len(ls)+len(cs) != 0 {
		t.Fatalf("%+v %+v", ls, cs)
	}
}

// Only Start agent asks for a record; every other start leaves no trace.
func TestOnlyStartAgentIsRecorded(t *testing.T) {
	st := logStore(t)
	bin, args := stubClaude(t)
	dir := cleanDir(t)
	svc, ctx, tc := Open(dir), context.Background(), sessionTool(bin)
	starts := map[string]func() error{
		"an agent started by an agent": func() error {
			_, _, err := svc.StartAgentSession(ctx, tc, dir, "", 80, 20, nil, "", SpawnRecord{Spawned: true, Parent: "p/s1"}, "task")
			return err
		},
		"a plain session": func() error { _, err := svc.StartSession(ctx, tc, dir, "", 80, 20, nil); return err },
		"an interactive task": func() error {
			_, err := svc.startLine(ctx, Sessions(), "Claude — commit message", "", "claude", bin, dir, "", 80, 20, nil)
			return err
		},
		"a conflict tool in gg web": func() error {
			_, err := svc.StartToolSession(ctx, "Claude", bin, dir, "", 80, 20, nil)
			return err
		},
	}
	for name, start := range starts {
		os.Remove(args)
		if err := start(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		eventually(t, name+" runs", func() bool { _, err := os.Stat(args); return err == nil })
		if raw, _ := os.ReadFile(args); strings.Contains(string(raw), "--settings") {
			t.Errorf("%s got a hook: %q", name, raw)
		}
		if ls, cs, _ := st.Load(); len(ls)+len(cs) != 0 {
			t.Errorf("%s was recorded: %+v %+v", name, ls, cs)
		}
	}
}

func TestAgentTitle(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ agent, raw, want string }{
		{"claude", "✳ Race gate", "Race gate"}, {"claude", "⠐ Race gate", "Race gate"},
		{"claude", "✳ Claude Code", ""}, {"claude", "", ""}, {"claude", "~/repo", ""},
		{"junie", "Calculate the Product", "Calculate the Product"}, {"junie", "Junie", ""},
		{"codex", "repo", ""}, {"codex", "Reply with pear | repo", "Reply with pear"},
		{"codex", "⠧ Reply with pear | repo", "Reply with pear"}, {"codex", "[ . ] Action Required | Reply with pear | repo", "Reply with pear"},
		{"codex", "⠋ repo", ""}, {"codex", "[ ! ] Action Required | repo", ""}, {"", "vim", ""},
	} {
		if got := agentTitle(c.agent, c.raw, false); got != c.want {
			t.Errorf("%s %q → %q, want %q", c.agent, c.raw, got, c.want)
		}
	}
	// A Claude that reports its state leaves the state glyph out of its title.
	for raw, want := range map[string]string{"Race gate": "Race gate", "✳ Race gate": "Race gate", "Claude Code": "", "✳ Claude Code": "", "": ""} {
		if got := agentTitle("claude", raw, true); got != want {
			t.Errorf("reporting claude %q → %q, want %q", raw, got, want)
		}
	}
}

func TestCodexOwnNotifyIsLeftAlone(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]bool{"": false, "model = \"x\"\n": false, "notify = [\"mine\"]\n": true, "= broken": true} {
		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := codexNotifies(home); got != want {
			t.Errorf("%q → %v", body, got)
		}
	}
	if codexNotifies(filepath.Join(t.TempDir(), fmt.Sprint("none"))) {
		t.Error("no config")
	}
}
