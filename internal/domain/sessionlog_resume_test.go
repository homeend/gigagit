package domain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/config"
)

func TestPlanResume(t *testing.T) {
	t.Parallel()
	cfg := []config.ToolCommand{
		{Name: "Mine", Command: "claude --model opus <prompt>", ScreenWaiting: []string{"x"}},
		{Name: "Claude (yolo)", Command: "claude --dangerously-skip-permissions <prompt>"},
	}
	for _, c := range []struct {
		name, agent, label, command string
		yolo                        bool
		tool, line, approve         string
	}{
		{"as launched", "claude", "Claude", "claude -x <prompt>", false, "Claude", "claude --resume c1 -x", "claude -x <prompt>"},
		{"to yolo", "claude", "Claude", "claude -x <prompt>", true, "Claude (yolo)", "claude --resume c1 --dangerously-skip-permissions -x", "claude --dangerously-skip-permissions -x <prompt>"},
		{"from yolo", "junie", "Junie (yolo)", "junie --brave <prompt:--prompt>", false, "Junie", "junie --resume --session-id=c1", "junie <prompt:--prompt>"},
		{"the configured one", "claude", "Claude", "claude --model opus <prompt>", false, "Mine", "claude --resume c1 --model opus", "claude --model opus <prompt>"},
		{"typed", "claude", "Claude Code", "", false, "Mine", "claude --resume c1 --model opus", "claude --model opus <prompt>"},
		{"typed yolo", "claude", "Claude Code", "", true, "Claude (yolo)", "claude --resume c1 --dangerously-skip-permissions", "claude --dangerously-skip-permissions <prompt>"},
		{"typed, not configured", "codex", "OpenAI Codex", "", true, "OpenAI Codex (yolo)", "codex --dangerously-bypass-approvals-and-sandbox -C . resume c1", "codex --dangerously-bypass-approvals-and-sandbox <prompt>"},
		{"a wrapper", "claude", "W", "my-claude <prompt>", false, "", "", ""},
	} {
		p, err := planResume(cfg, agenthist.Conversation{Agent: c.agent, ID: "c1", Label: c.label, Command: c.command, Yolo: !c.yolo}, c.yolo)
		if (err != nil) != (c.line == "") || p.Tool.Name != c.tool || p.Tool.Command != c.line || p.Approve != c.approve {
			t.Errorf("%s: %+v %v", c.name, p, err)
		}
	}
	p, _ := planResume(cfg, agenthist.Conversation{Agent: "claude", ID: "c1"}, false)
	if !p.Tool.HasScreenRules() {
		t.Error("the configured command's screen rules are lost")
	}
	if _, err := planResume(cfg, agenthist.Conversation{Agent: "claude", ID: "c1; rm -rf /", Command: "claude"}, false); err == nil {
		t.Error("an id with shell text went on the command line")
	}
}

// Serial: process-global session manager and state directory.
func TestResumeNeverSendsPromptAndStartsOnce(t *testing.T) {
	st := logStore(t)
	bin, args := stubClaude(t)
	dir := cleanDir(t)
	svc, ctx := Open(dir), context.Background()
	first, _, err := svc.StartAgentSession(ctx, sessionTool(bin+" <prompt>"), dir, "", 80, 20, nil, "", SpawnRecord{Name: "gate", Record: true}, "the first task")
	if err != nil {
		t.Fatal(err)
	}
	key := "claude/" + stubConv
	eventually(t, "recorded", func() bool { _, cs, _ := st.Load(); return len(cs) == 1 })
	plan, err := PlanResume(config.Config{}, "tui", rowOf(t, key), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeSession(ctx, plan, dir, "", 80, 20, nil, ""); !errors.Is(err, ErrSessionRunning) {
		t.Fatalf("resumed while it runs: %v", err)
	}
	_ = Sessions().Kill(first.Info().ID)
	eventually(t, "ended", func() bool { ls, _, _ := st.Load(); return len(ls) == 0 })

	os.Remove(args)
	if plan, err = PlanResume(config.Config{}, "tui", rowOf(t, key), true); err != nil {
		t.Fatal(err)
	}
	sess, err := svc.ResumeSession(ctx, plan, dir, "", 80, 20, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeSession(ctx, plan, dir, "", 80, 20, nil, ""); !errors.Is(err, ErrSessionRunning) {
		t.Fatalf("the second enter started a second one: %v", err)
	}
	eventually(t, "the stub's arguments", func() bool { _, err := os.Stat(args); return err == nil })
	raw, _ := os.ReadFile(args)
	if a := strings.Split(strings.TrimSpace(string(raw)), "\n"); len(a) != 5 || a[0] != "--settings" || strings.Join(a[2:], " ") != "--resume "+stubConv+" --dangerously-skip-permissions" {
		t.Errorf("%q", a)
	}
	if r := rowOf(t, key); r.Run != SessionHere || r.Live != sess.Info().ID || !r.Yolo || r.Name != "gate" || r.Title == "" {
		t.Errorf("the row does not follow the new mode: %+v", r)
	}
	if rows, _ := SessionLog(ctx); len(rows) != 1 {
		t.Errorf("resuming added a row: %+v", rows)
	}
}

// A history gg cannot write cannot keep a second agent off the conversation:
// no resume then. Serial: process-global session manager and state directory.
func TestResumeWithoutTheClaimStartsNothing(t *testing.T) {
	logStore(t)
	dir := cleanDir(t)
	plan, err := planResume(nil, agenthist.Conversation{Agent: "claude", ID: "c1", Command: "claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(sessionLogRoot(os.Getenv), "agent-sessions.toml"), []byte("format = 99\n"))
	if _, err := Open(dir).ResumeSession(context.Background(), plan, dir, "", 80, 20, nil, ""); err == nil || len(Sessions().List()) != 0 {
		t.Errorf("started unguarded: %v, %d sessions", err, len(Sessions().List()))
	}
}

// Quitting waits for the history: a lock left behind would block the next gg.
func TestEndSessionsWaitsForTheHistory(t *testing.T) {
	st := logStore(t)
	bin, _ := stubClaude(t)
	dir := cleanDir(t)
	for range 4 {
		if _, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool(bin), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err != nil {
			t.Fatal(err)
		}
	}
	EndSessions(context.Background())
	if n := followers.Load(); n != 0 {
		t.Errorf("%d writers still at work", n)
	}
	if ls, _, _ := st.Load(); len(ls) != 0 {
		t.Errorf("%d launches left", len(ls))
	}
}
