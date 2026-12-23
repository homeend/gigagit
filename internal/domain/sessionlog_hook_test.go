package domain

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "sessionlog", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// codexHome lays out a ~/.codex holding the captured threads.
func codexHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	day := filepath.Join(home, "sessions", "2026", "12", "23")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	for to, from := range map[string]string{
		filepath.Join(day, "rollout-2026-12-23T01-35-00-01a2a052-dcf8-72b1-b9e1-14143221e002.jsonl"): "codex-rollout-main.jsonl",
		filepath.Join(day, "rollout-2026-12-23T01-35-02-01a2a052-f812-70d1-b749-57164920c991.jsonl"): "codex-rollout-subagent.jsonl",
		filepath.Join(home, "session_index.jsonl"):                                                   "codex-index.jsonl",
	} {
		if err := os.WriteFile(to, fixture(t, from), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestParseHook(t *testing.T) {
	t.Parallel()
	home := codexHome(t)
	for _, c := range []struct {
		agent, file, conv, prompt, title string
		ok                               bool
	}{
		{"claude", "claude-start.json", "d4c65ed8-e0f5-47bd-847a-a17e99794cb8", "", "", true},
		{"claude", "claude-prompt.json", "5a7032d6-b45c-4341-8997-79b6f5d4102a", "reply with the word ok", "", true},
		{"junie", "junie-prompt.json", "session-261223-013329-8ewg", "What is 6 times 7? Answer with the number only", "", true},
		{"codex", "codex-main.json", "01a2a052-dcf8-72b1-b9e1-14143221e002", "Spawn one subagent whose only task is to reply with the word pear. Then tell me its reply.", "Spawn subagent to reply pear", true},
		{"codex", "codex-title.json", "", "", "", false},    // its own title writer: no session file
		{"codex", "codex-subagent.json", "", "", "", false}, // a helper of the real one
		{"kimi", "claude-prompt.json", "", "", "", false},
	} {
		e, ok := ParseHook(c.agent, fixture(t, c.file), home)
		if ok != c.ok || e.Conv != c.conv || e.Prompt != c.prompt || e.Title != c.title {
			t.Errorf("%s: %v %+v", c.file, ok, e)
		}
	}
	for _, bad := range []string{"", "x", "{}", `{"session_id":"$(x)","prompt":"p"}`} {
		if _, ok := ParseHook("claude", []byte(bad), home); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSessionHookRecords(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	st := agenthist.NewFileStore(filepath.Join(state, "gg"))
	if err := st.PutLaunch(agenthist.Launch{ID: "l1", Agent: "claude", Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	env := func(id string) func(string) string {
		return func(k string) string { return map[string]string{"GG_LAUNCH_ID": id, "XDG_STATE_HOME": state}[k] }
	}
	for name, run := range map[string]func() int{
		"a prompt": func() int {
			return SessionHook([]string{"claude"}, bytes.NewReader(fixture(t, "claude-prompt.json")), env("l1"))
		},
		"bad JSON": func() int { return SessionHook([]string{"claude"}, bytes.NewReader([]byte("x")), env("l1")) },
		"no launch id": func() int {
			return SessionHook([]string{"claude"}, bytes.NewReader(fixture(t, "claude-prompt.json")), env(""))
		},
		"unknown launch": func() int {
			return SessionHook([]string{"claude"}, bytes.NewReader(fixture(t, "claude-prompt.json")), env("zz"))
		},
		"no arguments":   func() int { return SessionHook(nil, bytes.NewReader(nil), env("l1")) },
		"codex, no JSON": func() int { return SessionHook([]string{"codex"}, bytes.NewReader(nil), env("l1")) },
	} {
		if code := run(); code != 0 {
			t.Errorf("%s: exit %d", name, code)
		}
	}
	_, cs, err := st.Load()
	if err != nil || len(cs) != 1 || cs[0].Title != "reply with the word ok" {
		t.Fatalf("%+v %v", cs, err)
	}
}

func TestSessionHookGivesUp(t *testing.T) {
	t.Parallel()
	r, w := io.Pipe() // never closed: an agent that keeps the hook's stdin open
	defer w.Close()
	done := make(chan int, 1)
	go func() {
		done <- sessionHook([]string{"claude"}, r, func(string) string { return "l1" }, 50*time.Millisecond)
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the hook hangs on an open stdin")
	}
}
