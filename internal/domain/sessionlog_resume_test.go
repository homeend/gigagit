package domain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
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

// The kill takes an agent's hook along: one caught while it writes would leave
// the history locked. Serial: process-global manager and state directory.
func TestAKillLetsAHookFinishItsWrite(t *testing.T) {
	defer func(d time.Duration) { killHoldWait = d }(killHoldWait)
	killHoldWait = 10 * time.Second // a loaded machine
	for name, end := range map[string]func(SessionID){
		"quit":   func(SessionID) { EndSessions(context.Background()) },
		"kill":   func(id SessionID) { _ = Sessions().Kill(id) },
		"remove": func(id SessionID) { _ = Sessions().KillAndRemove(id) },
	} {
		t.Run(name, func(t *testing.T) {
			logStore(t)
			file := filepath.Join(sessionLogRoot(os.Getenv), "agent-sessions.toml")
			putFile(t, file, []byte("format = 1\n"))
			lock := file + ".lock"
			sess, err := Sessions().Start(agentsession.StartSpec{Label: "x", Dir: t.TempDir(), Cols: 80, Rows: 20,
				Argv: []string{"/bin/sh", "-c", `echo hook > "$1"; sleep 0.5; rm "$1"; sleep 30`, "sh", lock}})
			if err != nil {
				t.Fatal(err)
			}
			eventually(t, "the hook writes", func() bool { _, err := os.Stat(lock); return err == nil })
			end(sess.Info().ID)
			<-sess.Done()
			waitSessionLogs() // gg's own hold
			if _, err := os.Stat(lock); err == nil {
				t.Error("the history is left locked")
			}
		})
	}
}

// A signalled hook runs on for a moment: gg keeps the history until it is
// gone, and several kills in a row share one hold. Serial: process-global
// manager and state directory.
func TestAKillKeepsTheHistoryForAMoment(t *testing.T) {
	logStore(t)
	file := filepath.Join(sessionLogRoot(os.Getenv), "agent-sessions.toml")
	putFile(t, file, []byte("format = 1\n"))
	begun := time.Now()
	for range 5 {
		holdSessionLog()()
	}
	_, err := os.Stat(file + ".lock")
	if took := time.Since(begun); took > 3*killSettle { // four settles when not shared
		t.Errorf("five kills held their caller for %v", took)
	} else if err != nil && took < killSettle {
		t.Error("the history is free at once")
	}
	waitSessionLogs()
	if _, err := os.Stat(file + ".lock"); err == nil {
		t.Error("the history is left locked")
	}
}

// A lock left by someone else (a killed gg) costs a row of kills one wait, not
// one each: they may come from a UI thread. Serial: process-global state.
func TestKillsWaitOnceForALeftLock(t *testing.T) {
	logStore(t)
	file := filepath.Join(sessionLogRoot(os.Getenv), "agent-sessions.toml")
	holdSessionLog()() // no history yet: nothing to wait for, nothing missed
	waitSessionLogs()
	putFile(t, file, []byte("format = 1\n"))
	putFile(t, file+".lock", []byte("1-dead"))
	begun := time.Now()
	for range 6 {
		holdSessionLog()()
	}
	if took := time.Since(begun); took < killHoldWait || took > 3*killHoldWait {
		t.Errorf("six kills waited %v, want one wait of %v", took, killHoldWait)
	}
	_ = os.Remove(file + ".lock")
	holdSessionLog()()
	if logHold.missed {
		t.Error("a free lock is still counted as missed")
	}
	waitSessionLogs()
}
