package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/domain"
)

type logConv struct {
	id, agent, command, repo, worktree, branch string
	ago                                        time.Duration
	yolo                                       bool
}

// storeLog writes the history a lifecycleServer reads.
func storeLog(t *testing.T, convs ...logConv) {
	t.Helper()
	out := "format = 1\n"
	for _, c := range convs {
		at := time.Now().Add(-c.ago).UTC().Format(time.RFC3339)
		if c.agent == "" {
			c.agent = "claude"
		}
		out += fmt.Sprintf("\n[[conversation]]\nagent = %q\nid = %q\ntitle = %q\nlabel = \"Claude\"\ncommand = %q\nyolo = %v\nrepo_path = %q\nrepo_name = %q\nworktree = %q\nbranch = %q\ncreated = %s\nlast_used = %s\n",
			c.agent, c.id, "title "+c.id, c.command, c.yolo, c.repo, filepath.Base(c.repo), c.worktree, c.branch, at, at)
	}
	dir := filepath.Join(os.Getenv("XDG_STATE_HOME"), "gg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent-sessions.toml"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
}

// stubClaude is a program named claude that writes its arguments and waits.
func stubClaude(t *testing.T) (bin, args string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	dir := t.TempDir()
	bin, args = filepath.Join(dir, "claude"), filepath.Join(dir, "args")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" >> "+args+"\nsleep 20\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, args
}

func waitArgs(t *testing.T, args string) string {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if raw, err := os.ReadFile(args); err == nil && strings.HasSuffix(string(raw), "\n") {
			return string(raw)
		}
	}
	t.Fatal("the stub never ran")
	return ""
}

func TestSessionLogWire(t *testing.T) {
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "a", repo: root, worktree: root, branch: "main", command: "claude"},
		logConv{id: "b", repo: "/nowhere", worktree: "/nowhere", branch: "x", command: "claude", yolo: true, ago: 72 * time.Hour})
	ts := serve(t, srv)
	var got sessionLogWire
	if code := getJSON(t, ts, "/api/session-log?view=day", &got); code != http.StatusOK {
		t.Fatal(code)
	}
	kinds := ""
	for _, l := range got.Lines {
		kinds += l.Kind + " "
	}
	if kinds != "day repo branch session day repo branch session " || got.Lines[0].Text != "Today" || got.Total != 2 || got.View != "day" {
		t.Fatalf("%s %+v", kinds, got)
	}
	a, b := got.Lines[3], got.Lines[7]
	if a.Row.Key != "claude/a" || a.Row.Title != "title a" || a.Row.Yolo || got.Lines[2].Gone || got.Best != 3 || !b.Row.Yolo || !got.Lines[6].Gone {
		t.Errorf("%+v %+v best %d", a.Row, b.Row, got.Best)
	}
	for q, want := range map[string]int{"?scope=open": 1, "?q=yolo": 1, "?q=nosuchword": 0, "?view=repo": 2} {
		var g sessionLogWire
		getJSON(t, ts, "/api/session-log"+q, &g)
		n := 0
		for _, l := range g.Lines {
			if l.Row != nil {
				n++
			}
		}
		if n != want {
			t.Errorf("%s: %d sessions, want %d", q, n, want)
		}
	}
	// The way of grouping is remembered, for the terminal too.
	if code, body := postJSONAny(t, ts, "/api/session-log-view", `{"view":"repo"}`); code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	got = sessionLogWire{}
	getJSON(t, ts, "/api/session-log", &got)
	if got.View != "repo" || got.Lines[0].Kind != "repo" {
		t.Errorf("%+v", got)
	}
}

func TestResumeUnknownKey(t *testing.T) {
	srv, _ := lifecycleServer(t, "")
	if code, body := postJSONAny(t, serve(t, srv), "/api/session-resume", `{"key":"claude/none"}`); code != http.StatusNotFound {
		t.Errorf("%d %v", code, body)
	}
}

func TestResumeNeedsApprovalThenStartsOnce(t *testing.T) {
	bin, args := stubClaude(t)
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "a", repo: root, worktree: root, branch: "was-here", command: bin + " <prompt>"})
	ts := serve(t, srv)
	code, body := postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/a"}`)
	if cmd, _ := body["command"].(string); code != http.StatusForbidden || body["needs_approval"] != true || !strings.Contains(cmd, "claude") || strings.Contains(cmd, "--resume") {
		t.Fatalf("%d %v", code, body)
	}
	code, body = postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/a","approve":true,"cols":90,"rows":20}`)
	sess, _ := body["session"].(map[string]any)
	if note, _ := body["note"].(string); code != http.StatusOK || sess["id"] == "" || !strings.Contains(note, "was-here") {
		t.Fatalf("%d %v", code, body)
	}
	if a := waitArgs(t, args); !strings.Contains(a, "--resume a") {
		t.Errorf("argv %q", a)
	}
	// Again: the running one is shown; the other mode is refused.
	code, body = postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/a"}`)
	if again, _ := body["session"].(map[string]any); code != http.StatusOK || again["id"] != sess["id"] || len(domain.Sessions().List()) != 1 {
		t.Errorf("%d %v", code, body)
	}
	if code, _ = postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/a","yolo":true}`); code != http.StatusConflict {
		t.Errorf("the other mode of a running one: %d", code)
	}
	if code, _ = postJSONAny(t, ts, "/api/session-forget", `{"key":"claude/a"}`); code != http.StatusConflict {
		t.Errorf("forgot a running one: %d", code)
	}
}

func TestResumeRefusals(t *testing.T) {
	bin, args := stubClaude(t)
	srv, root := lifecycleServer(t, "")
	other := newRepoDir(t, 1)
	gone := filepath.Join(root, "gone")
	storeLog(t, logConv{id: "gone", repo: root, worktree: gone, command: bin},
		logConv{id: "junie", agent: "junie", repo: root, worktree: gone, command: "junie"},
		logConv{id: "norepo", repo: "/nowhere", worktree: "/nowhere/x", command: bin},
		logConv{id: "other", repo: other, worktree: other, command: bin})
	ts := serve(t, srv)
	for body, want := range map[string]string{
		`{"key":"claude/gone"}`:   "worktree_gone",
		`{"key":"junie/junie"}`:   "worktree_only",
		`{"key":"claude/norepo"}`: "repo_gone",
		`{"key":"claude/other"}`:  "switch",
	} {
		code, got := postJSONAny(t, ts, "/api/session-resume", body)
		if code != http.StatusConflict || got["reason"] != want {
			t.Errorf("%s: %d %v", body, code, got)
		}
		if want == "switch" && got["worktree"] != other {
			t.Errorf("switch where? %v", got)
		}
	}
	if n := len(domain.Sessions().List()); n != 0 {
		t.Fatalf("%d started", n)
	}
	code, got := postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/gone","main_checkout":true,"approve":true}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, got)
	}
	waitArgs(t, args)
	if d := domain.Sessions().List()[0].Dir; !domain.SameCheckout(d, root) {
		t.Errorf("started in %s", d)
	}
}

// Pi has one mode, and gg adds no hook to it.
func TestPiResumesInItsOneMode(t *testing.T) {
	claude, args := stubClaude(t)
	pi := filepath.Join(filepath.Dir(claude), "pi")
	if err := os.Rename(claude, pi); err != nil {
		t.Fatal(err)
	}
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "p", agent: "pi", repo: root, worktree: root, command: pi + " <prompt>"},
		logConv{id: "c", repo: root, worktree: root, command: "claude"})
	ts := serve(t, srv)
	var log sessionLogWire
	getJSON(t, ts, "/api/session-log", &log)
	for _, l := range log.Lines {
		if l.Row != nil && l.Row.OneMode != (l.Row.Key == "pi/p") {
			t.Errorf("%s: one mode %v", l.Row.Key, l.Row.OneMode)
		}
	}
	code, got := postJSONAny(t, ts, "/api/session-resume", `{"key":"pi/p","yolo":true}`)
	if msg, _ := got["error"].(string); code != http.StatusConflict || got["reason"] != "no_resume" || !strings.Contains(msg, "no other mode") {
		t.Errorf("%d %v", code, got)
	}
	if code, got = postJSONAny(t, ts, "/api/session-resume", `{"key":"pi/p"}`); code != http.StatusForbidden || got["hook"] != false {
		t.Errorf("%d %v", code, got)
	}
	if code, got = postJSONAny(t, ts, "/api/session-resume", `{"key":"claude/c"}`); code != http.StatusForbidden || got["hook"] != true {
		t.Errorf("%d %v", code, got)
	}
	if code, got = postJSONAny(t, ts, "/api/session-resume", `{"key":"pi/p","approve":true}`); code != http.StatusOK {
		t.Fatalf("%d %v", code, got)
	}
	if a := waitArgs(t, args); strings.TrimSpace(a) != "--session p" {
		t.Errorf("argv %q", a)
	}
}

func TestHostedResumeGoesToTerminal(t *testing.T) {
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "a", repo: root, worktree: root, command: "claude"})
	var got domain.SessionStartRequest
	srv.SetSessionStarter(func(_ context.Context, req domain.SessionStartRequest) (domain.SessionID, error) {
		got = req
		return "", domain.ErrSessionRunning
	})
	code, body := postJSONAny(t, serve(t, srv), "/api/session-resume", `{"key":"claude/a","yolo":true,"approve":true}`)
	if code != http.StatusConflict || got.Resume == nil || got.Worktree != root || got.Command.Name != "Claude (yolo)" || !strings.Contains(got.Command.Command, "--resume a") {
		t.Errorf("%d %v %+v", code, body, got)
	}
}

func TestSessionLogForget(t *testing.T) {
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "a", repo: root, worktree: root, command: "claude"})
	ts := serve(t, srv)
	if code, body := postJSONAny(t, ts, "/api/session-forget", `{"key":"claude/a"}`); code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	var got sessionLogWire
	if getJSON(t, ts, "/api/session-log", &got); got.Total != 0 || len(got.Lines) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestSessionLogWritesAreGuarded(t *testing.T) {
	srv, root := lifecycleServer(t, "")
	storeLog(t, logConv{id: "a", repo: root, worktree: root, command: "claude"})
	ts := serve(t, srv)
	for _, p := range []string{"/api/session-resume", "/api/session-forget", "/api/session-log-view"} {
		if code := postJSON(t, ts, p, `{"key":"claude/a","approve":true,"view":"repo"}`, "application/json", "http://evil.example", nil); code != http.StatusForbidden {
			t.Errorf("%s from another origin: %d", p, code)
		}
	}
	if rows, _ := domain.SessionLog(context.Background()); len(rows) != 1 || len(domain.Sessions().List()) != 0 {
		t.Error("a refused request did something")
	}
}
