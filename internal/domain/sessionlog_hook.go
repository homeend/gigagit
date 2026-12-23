package domain

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/clock"
)

// LaunchIDEnv carries a launch's id to the agent's hook. It is minted before
// the start: GG_SESSION_ID exists only once the start returned.
const LaunchIDEnv = "GG_LAUNCH_ID"

const (
	sessionHookLimit = 5 * time.Second
	hookInputMax     = 4 << 20
)

// SessionHook is `gg __session-hook <agent> [json]`, run by the agent
// itself: Claude and Junie hand their JSON on stdin, Codex as the last
// argument. It prints nothing (what a Claude hook prints goes to the model)
// and always answers 0, so the history can never disturb an agent.
func SessionHook(args []string, stdin io.Reader, getenv func(string) string) int {
	return sessionHook(args, stdin, getenv, sessionHookLimit)
}

func sessionHook(args []string, stdin io.Reader, getenv func(string) string, limit time.Duration) int {
	launch := getenv(LaunchIDEnv)
	if launch == "" || len(args) == 0 {
		return 0
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var data []byte
		if args[0] == "codex" {
			data = []byte(args[len(args)-1])
		} else {
			data, _ = io.ReadAll(io.LimitReader(stdin, hookInputMax))
		}
		if e, ok := ParseHook(args[0], data, codexHomeDir(getenv)); ok {
			_ = agenthist.NewFileStore(sessionLogRoot(getenv)).Apply(launch, e)
		}
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
	return 0
}

// sessionLogRoot is where the session history lives ("" = nowhere).
func sessionLogRoot(getenv func(string) string) string { return stateBaseDirFrom("", getenv) }

func codexHomeDir(getenv func(string) string) string {
	if h := getenv("CODEX_HOME"); h != "" {
		return h
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

// ParseHook reads what an agent reports about its conversation; ok=false for
// anything that is not the user's own conversation.
func ParseHook(agentID string, data []byte, codexHome string) (agenthist.Event, bool) {
	var in struct {
		SessionID string   `json:"session_id"`
		Prompt    string   `json:"prompt"`
		ThreadID  string   `json:"thread-id"`
		Messages  []string `json:"input-messages"`
	}
	if json.Unmarshal(data, &in) != nil {
		return agenthist.Event{}, false
	}
	e := agenthist.Event{Conv: in.SessionID, Prompt: in.Prompt, At: clock.Now()}
	switch agentID {
	case "claude", "junie": // junie's cwd is its own folder, never the project's: unused
	case "codex":
		e.Conv, e.Prompt = in.ThreadID, ""
		if len(in.Messages) > 0 {
			e.Prompt = in.Messages[0]
		}
		// Codex announces its own title writer and every subagent too.
		if !agenthist.ValidConvID(e.Conv) || !codexUserThread(codexHome, e.Conv) {
			return agenthist.Event{}, false
		}
		e.Title = codexTitle(codexHome, e.Conv)
	default:
		return agenthist.Event{}, false
	}
	if !agenthist.ValidConvID(e.Conv) {
		return agenthist.Event{}, false
	}
	return e, true
}

// codexMeta is the first line of a Codex session file.
type codexMeta struct {
	ID           string          `json:"id"`
	Timestamp    time.Time       `json:"timestamp"`
	Cwd          string          `json:"cwd"`
	Originator   string          `json:"originator"`
	ThreadSource string          `json:"thread_source"`
	Source       json.RawMessage `json:"source"` // a word, or {"subagent": …}
}

func (m codexMeta) subagent() bool {
	return m.ThreadSource == "subagent" || bytes.HasPrefix(bytes.TrimSpace(m.Source), []byte("{"))
}

func readCodexMeta(path string) (codexMeta, bool) {
	f, err := os.Open(path)
	if err != nil {
		return codexMeta{}, false
	}
	defer f.Close()
	line, err := bufio.NewReader(io.LimitReader(f, hookInputMax)).ReadBytes('\n')
	if err != nil {
		return codexMeta{}, false
	}
	var head struct {
		Payload codexMeta `json:"payload"`
	}
	if json.Unmarshal(line, &head) != nil || head.Payload.ID == "" {
		return codexMeta{}, false
	}
	return head.Payload, true
}

// codexUserThread reports a conversation the user holds: it has a session
// file (the title writer has none) and no parent thread.
func codexUserThread(home, id string) bool {
	files, _ := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"))
	if len(files) == 0 {
		return false
	}
	m, ok := readCodexMeta(files[0])
	return ok && m.ID == id && !m.subagent()
}

// codexTitle is the name Codex gave the thread ("" = none yet); the last
// line about it wins.
func codexTitle(home, id string) string {
	return lastJSONLine(filepath.Join(home, "session_index.jsonl"), "id", id, "thread_name")
}

// lastJSONLine is field of the last line of a JSONL file whose key is value.
func lastJSONLine(path, key, value, field string) string {
	s, _ := lastJSONObject(path, key, value)[field].(string)
	return s
}

// lastJSONObject is that line whole; nil = there is none.
func lastJSONObject(path, key, value string) map[string]any {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if !bytes.Contains(lines[i], []byte(value)) {
			continue
		}
		var m map[string]any
		if json.Unmarshal(lines[i], &m) == nil && m[key] == value {
			return m
		}
	}
	return nil
}
