package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/termprocs"
)

const typedPID = 4242

func putFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func typedHome(t *testing.T) agentHomes {
	dir := t.TempDir()
	return agentHomes{claude: filepath.Join(dir, "claude"), junie: filepath.Join(dir, "junie"), codex: filepath.Join(dir, "codex"), pi: filepath.Join(dir, "pi")}
}

// claudeFile writes Claude's process file: conv "" prompted false = after /clear.
func claudeFile(t *testing.T, h agentHomes, conv, name string, prompted bool, entry string) {
	t.Helper()
	m := map[string]any{"pid": typedPID, "sessionId": conv, "startedAt": time.Now().UnixMilli(), "kind": "interactive", "entrypoint": entry, "name": name}
	if prompted {
		m["promptedAt"] = time.Now().UnixMilli()
	}
	b, _ := json.Marshal(m)
	putFile(t, filepath.Join(h.claude, "sessions", fmt.Sprint(typedPID, ".json")), b)
}

func typedProc(dir string, args ...string) termprocs.Proc {
	return termprocs.Proc{PID: typedPID, PPID: 1, Args: args, Cwd: dir, Started: time.Now(), Foreground: true}
}

func TestTypedAgent(t *testing.T) {
	t.Parallel()
	pr := func(pid, ppid int, fg bool, args ...string) termprocs.Proc {
		return termprocs.Proc{PID: pid, PPID: ppid, Args: args, Foreground: fg}
	}
	for name, c := range map[string]struct {
		ps    []termprocs.Proc
		agent string
		pid   int
	}{
		"claude":                 {[]termprocs.Proc{pr(2, 1, true, "claude", "-x")}, "claude", 2},
		"by path":                {[]termprocs.Proc{pr(2, 1, true, "/opt/bin/codex")}, "codex", 2},
		"junie's launcher":       {[]termprocs.Proc{pr(2, 1, true, "bash", "/x/junie"), pr(3, 2, true, "/y/junie")}, "junie", 3},
		"node script":            {[]termprocs.Proc{pr(2, 1, true, "node", "/x/bin/codex", "resume")}, "codex", 2},
		"started by gg":          {[]termprocs.Proc{pr(2, 1, true, "gg"), pr(3, 2, true, "sh", "-c", "claude"), pr(4, 3, true, "claude")}, "", 0},
		"in the background":      {[]termprocs.Proc{pr(2, 1, false, "claude")}, "", 0},
		"an agent's own helper":  {[]termprocs.Proc{pr(2, 1, false, "claude"), pr(3, 2, true, "claude", "-p")}, "", 0},
		"a file called claude":   {[]termprocs.Proc{pr(2, 1, true, "vim", "claude")}, "", 0},
		"kimi: no id, no signal": {[]termprocs.Proc{pr(2, 1, true, "kimi", "login")}, "", 0},
		"nothing":                {nil, "", 0},
	} {
		agent, p, ok := typedAgent(c.ps)
		if ok != (c.agent != "") || agent != c.agent || p.PID != c.pid {
			t.Errorf("%s: %q %+v %v", name, agent, p, ok)
		}
	}
}

func TestReadTyped(t *testing.T) {
	t.Parallel()
	started := time.UnixMilli(1797985700000)
	for _, c := range []struct {
		name, agent, path, file string
		args                    []string
		started                 time.Time
		want                    typedState
		ok                      bool
	}{
		{"claude", "claude", "claude/sessions/4242.json", "claude-process.json", nil, started,
			typedState{Conv: "1d7ac2cb-aa09-45a7-b636-5ea19e745d69", Title: "Prime number", Used: time.UnixMilli(1797985719369)}, true},
		{"claude -p", "claude", "claude/sessions/4242.json", "claude-process.json", []string{"-p", "x"}, started, typedState{OneShot: true}, true},
		{"claude, a reused pid", "claude", "claude/sessions/4242.json", "claude-process.json", nil, started.Add(time.Hour), typedState{}, false},
		{"claude, nothing yet", "claude", "", "", nil, started, typedState{}, false},
		{"junie", "junie", "junie/processes/4242-session-261223-013329-8ewg-1.json", "junie-process.json", nil, started,
			typedState{Conv: "session-261223-013329-8ewg", Title: "Calculate the Product of Six and Seven", Used: time.UnixMilli(1797986011765)}, true},
		{"junie --task", "junie", "junie/processes/4242-session-261223-013329-8ewg-1.json", "junie-process.json", []string{"--task", "x"}, started, typedState{OneShot: true}, true},
		{"junie --task=", "junie", "", "", []string{"--task=x"}, started, typedState{OneShot: true}, true},
		{"codex exec", "codex", "", "", []string{"exec", "x"}, started, typedState{OneShot: true}, true},
	} {
		dir := t.TempDir()
		h := agentHomes{claude: filepath.Join(dir, "claude"), junie: filepath.Join(dir, "junie"), codex: filepath.Join(dir, "codex"), pi: filepath.Join(dir, "pi")}
		if c.path != "" {
			putFile(t, filepath.Join(dir, c.path), fixture(t, c.file))
			putFile(t, filepath.Join(dir, "junie/sessions/index.jsonl"), fixture(t, "junie-index.jsonl"))
		}
		p := termprocs.Proc{PID: typedPID, Args: append([]string{c.agent}, c.args...), Started: c.started}
		got, ok := readTyped(c.agent, h, p)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v", c.name, got, ok)
		}
	}
	h := typedHome(t)
	putFile(t, filepath.Join(h.claude, "sessions", "4242.json"), []byte(`{"pid":4242,"sess`))
	if _, ok := readTyped("claude", h, termprocs.Proc{PID: typedPID, Args: []string{"claude"}}); ok {
		t.Error("half a file was believed")
	}
	claudeFile(t, h, "x-1", "", true, "sdk-cli")
	if st, ok := readTyped("claude", h, typedProc("", "claude")); !ok || !st.OneShot {
		t.Errorf("%+v %v", st, ok)
	}
}

// typedRig is a watcher over a made-up terminal.
type typedRig struct {
	*typedWatch
	st *agenthist.FileStore
	ps []termprocs.Proc
}

func newTypedRig(t *testing.T, st *agenthist.FileStore, h agentHomes, session string) *typedRig {
	r := &typedRig{st: st}
	r.typedWatch = &typedWatch{store: st, homes: h, session: session, alive: func(agenthist.Launch) bool { return true },
		list:  func() ([]termprocs.Proc, error) { return r.ps, nil },
		place: func(cwd string) (agenthist.Place, bool) { return typedPlace(context.Background(), cwd) }}
	return r
}

func (r *typedRig) load(t *testing.T) ([]agenthist.Launch, []agenthist.Conversation) {
	t.Helper()
	ls, cs, err := r.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	return ls, cs
}

func newHist(t *testing.T) *agenthist.FileStore { return agenthist.NewFileStore(t.TempDir()) }

func TestTypedClearMakesSecondRow(t *testing.T) {
	t.Parallel()
	h, dir := typedHome(t), cleanDir(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	r.ps = []termprocs.Proc{typedProc(dir, "claude", "--dangerously-skip-permissions")}
	r.step()
	claudeFile(t, h, "conv-1", "", false, "cli")
	r.step()
	if ls, cs := r.load(t); len(cs) != 0 || len(ls) != 1 || !ls[0].Typed || ls[0].Session != "p/s1" {
		t.Fatalf("before a prompt: %+v %+v", ls, cs)
	}
	claudeFile(t, h, "conv-1", "First", true, "cli")
	r.step()
	claudeFile(t, h, "conv-2", "First", false, "cli") // /clear: the name is still the old one
	r.step()
	ls, cs := r.load(t)
	if len(cs) != 1 || cs[0].Title != "First" || !cs[0].Yolo || !cs[0].Typed || cs[0].Worktree != dir || cs[0].Branch == "" || cs[0].Command != "" {
		t.Fatalf("%+v", cs)
	}
	if ls[0].Conv != "conv-2" {
		t.Errorf("the first conversation still counts as running: %+v", ls[0])
	}
	claudeFile(t, h, "conv-2", "Second", true, "cli")
	r.step()
	if _, cs = r.load(t); len(cs) != 2 || cs[0].Title != "Second" {
		t.Fatalf("%+v", cs)
	}
	r.ps = nil
	r.step()
	if ls, cs = r.load(t); len(ls) != 0 || len(cs) != 2 {
		t.Errorf("after the program ended: %+v %+v", ls, cs)
	}
}

func TestTypedStaysWhileInTheBackground(t *testing.T) {
	t.Parallel()
	h, dir := typedHome(t), cleanDir(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	r.ps = []termprocs.Proc{typedProc(dir, "claude")}
	claudeFile(t, h, "conv-1", "First", true, "cli")
	r.step()
	r.ps[0].Foreground = false // ctrl+z, or an editor it opened
	r.step()
	if ls, _ := r.load(t); len(ls) != 1 {
		t.Errorf("%+v", ls)
	}
}

func codexRollout(t *testing.T, h agentHomes, id, cwd string, at time.Time) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"payload": map[string]any{"id": id, "timestamp": at.UTC(), "cwd": cwd, "originator": "codex-tui", "source": "cli", "thread_source": "user"}})
	putFile(t, filepath.Join(h.codex, "sessions", at.Local().Format("2006/01/02"), "rollout-x-"+id+".jsonl"), append(b, '\n'))
}

func TestTypedCodex(t *testing.T) {
	t.Parallel()
	h, dir := typedHome(t), cleanDir(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	codexRollout(t, h, "old", dir, time.Now().Add(-time.Hour))
	codexRollout(t, h, "elsewhere", t.TempDir(), time.Now())
	r.ps = []termprocs.Proc{typedProc(dir, "codex")}
	r.step()
	if _, cs := r.load(t); len(cs) != 0 {
		t.Fatalf("%+v", cs)
	}
	codexRollout(t, h, "mine", dir, time.Now())
	r.step()
	codexRollout(t, h, "later", dir, time.Now()) // another one: the id is kept
	putFile(t, filepath.Join(h.codex, "session_index.jsonl"), []byte(`{"id":"mine","thread_name":"Fix it"}`+"\n"))
	r.step()
	if _, cs := r.load(t); len(cs) != 1 || cs[0].ID != "mine" || cs[0].Title != "Fix it" || cs[0].NoResume != "" {
		t.Fatalf("%+v", cs)
	}
	// A resumed one names its conversation itself, or stays unknown.
	r.ps = []termprocs.Proc{typedProc(dir, "codex", "resume", "old")}
	r.ps[0].PID++
	r.step()
	if ls, _ := r.load(t); len(ls) != 1 || ls[0].Conv != "old" {
		t.Fatalf("%+v", ls)
	}
	r.ps = []termprocs.Proc{typedProc(dir, "codex", "resume")}
	r.ps[0].PID += 2
	r.step()
	if ls, cs := r.load(t); len(ls) != 1 || ls[0].Conv != "" || len(cs) != 2 {
		t.Fatalf("a picked conversation was guessed: %+v %+v", ls, cs)
	}
}

func TestTwoCodexInOneFolderIsAmbiguous(t *testing.T) {
	t.Parallel()
	h, dir, st := typedHome(t), cleanDir(t), newHist(t)
	a, b := newTypedRig(t, st, h, "p/s1"), newTypedRig(t, st, h, "p/s2")
	a.ps, b.ps = []termprocs.Proc{typedProc(dir, "codex")}, []termprocs.Proc{typedProc(dir, "codex")}
	b.ps[0].PID++
	a.step()
	b.step()
	codexRollout(t, h, "whose", dir, time.Now())
	a.step()
	a.step()
	_, cs := a.load(t)
	if len(cs) != 1 || cs[0].NoResume != agenthist.NoResumeAmbiguous || cs[0].ID != "" {
		t.Fatalf("%+v", cs)
	}
}

func TestSecondCodexIsNotConfusedByTheFirst(t *testing.T) {
	t.Parallel()
	h, dir, st := typedHome(t), cleanDir(t), newHist(t)
	a, b := newTypedRig(t, st, h, "p/s1"), newTypedRig(t, st, h, "p/s2")
	a.ps = []termprocs.Proc{typedProc(dir, "codex")}
	a.step()
	codexRollout(t, h, "first", dir, time.Now())
	a.step()
	b.ps = []termprocs.Proc{typedProc(dir, "codex")}
	b.ps[0].PID++
	b.step()
	codexRollout(t, h, "second", dir, time.Now())
	b.step()
	_, cs := a.load(t)
	if len(cs) != 2 || cs[0].NoResume+cs[1].NoResume != "" {
		t.Fatalf("%+v", cs)
	}
}

func TestTypedOutsideRepoNotStored(t *testing.T) {
	t.Parallel()
	h := typedHome(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	r.ps = []termprocs.Proc{typedProc(t.TempDir(), "claude")}
	claudeFile(t, h, "conv-1", "First", true, "cli")
	r.step()
	if ls, cs := r.load(t); len(ls)+len(cs) != 0 {
		t.Errorf("%+v %+v", ls, cs)
	}
}

func TestTypedOneShotNotStored(t *testing.T) {
	t.Parallel()
	h := typedHome(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	r.ps = []termprocs.Proc{typedProc(cleanDir(t), "claude")}
	claudeFile(t, h, "conv-1", "First", true, "sdk-cli")
	r.step()
	r.step()
	if ls, cs := r.load(t); len(ls)+len(cs) != 0 {
		t.Errorf("%+v %+v", ls, cs)
	}
}

func TestTypedUsesProgramsFolder(t *testing.T) {
	t.Parallel()
	main := cleanDir(t)
	wt := filepath.Join(cleanDir(t) + "-wt")
	gitRunDir(t, main, "", "worktree", "add", "-q", "-b", "side", wt)
	sub := filepath.Join(wt, "deep")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p, ok := typedPlace(context.Background(), sub)
	if !ok || p.Worktree != wt || p.Branch != "side" || p.RepoPath != main || p.RepoName != filepath.Base(main) {
		t.Errorf("%+v %v", p, ok)
	}
}

// Serial: process-global session manager and state directory. A real
// terminal runs a stub claude; a conflict tool's terminal is not watched.
func TestTerminalIsWatchedToolSessionIsNot(t *testing.T) {
	st := logStore(t)
	if runtime.GOOS != "linux" {
		t.Skip("typed agents are seen on Linux only")
	}
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	defer func(d time.Duration) { typedPoll = d }(typedPoll)
	typedPoll = 20 * time.Millisecond
	bin := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
mkdir -p "$CLAUDE_CONFIG_DIR/sessions"
now=$(date +%s)000
echo "{\"pid\":$$,\"sessionId\":\"typed-1\",\"startedAt\":$now,\"entrypoint\":\"cli\",\"name\":\"Typed one\",\"promptedAt\":$now}" > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
sleep 30
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := cleanDir(t)
	svc, ctx := Open(dir), context.Background()
	if _, err := svc.StartToolSession(ctx, "Claude", bin, dir, "", 80, 20, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if ls, cs, _ := st.Load(); len(ls)+len(cs) != 0 {
		t.Fatalf("a conflict tool was recorded: %+v %+v", ls, cs)
	}
	term, err := svc.StartTerminal(ctx, "/bin/sh", dir, "", 80, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	term.SendText(bin + "\r")
	eventually(t, "the typed agent is listed", func() bool {
		ls, cs, _ := st.Load()
		return len(cs) == 1 && cs[0].Title == "Typed one" && len(ls) == 1 && ls[0].Session == FullSessionID(term.Info().ID)
	})
	_ = Sessions().Kill(term.Info().ID)
	eventually(t, "it ends with its terminal", func() bool { ls, _, _ := st.Load(); return len(ls) == 0 })
}

// A user with a notify of their own in Codex's settings: gg adds nothing and
// finds the conversation as it does for a typed one. Serial.
func TestStartedCodexWithItsOwnNotify(t *testing.T) {
	st := logStore(t)
	h, dir := typedHome(t), cleanDir(t)
	t.Setenv("CODEX_HOME", h.codex)
	putFile(t, filepath.Join(h.codex, "config.toml"), []byte("notify = [\"mine\"]\n"))
	defer func(d time.Duration) { typedPoll = d }(typedPoll)
	typedPoll = 20 * time.Millisecond
	bin := filepath.Join(t.TempDir(), "codex")
	putFile(t, bin, []byte("#!/bin/sh\nexec sleep 20\n"))
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	tc := sessionTool(bin + " <prompt>")
	tc.Name = "My Codex"
	if _, _, err := Open(dir).StartAgentSession(context.Background(), tc, dir, "", 80, 20, nil, "", SpawnRecord{Name: "gate", Record: true}, ""); err != nil {
		t.Fatal(err)
	}
	codexRollout(t, h, "mine", dir, time.Now())
	eventually(t, "the conversation is found", func() bool { _, cs, _ := st.Load(); return len(cs) == 1 && cs[0].ID == "mine" })
	_, cs, _ := st.Load()
	if c := cs[0]; c.NoResume != "" || c.Label != "My Codex" || c.Name != "gate" || c.Command != tc.Command {
		t.Errorf("%+v", c)
	}
	EndSessions(context.Background())
}

// A started Codex gg cannot follow at all keeps a typed one from guessing,
// not from being listed.
func TestTypedCodexBesideAnUnfollowedOne(t *testing.T) {
	t.Parallel()
	h, dir, st := typedHome(t), cleanDir(t), newHist(t)
	r := newTypedRig(t, st, h, "p/s1")
	r.ps = []termprocs.Proc{typedProc(dir, "codex")}
	r.step()
	ls, _ := r.load(t)
	if err := st.PutLaunch(agenthist.Launch{ID: "w", Session: "p/s2", Agent: "codex", NoResume: agenthist.NoResumeAgent, Place: ls[0].Place, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	codexRollout(t, h, "whose", dir, time.Now())
	r.step()
	_, cs := r.load(t)
	for _, c := range cs {
		if c.NoResume == agenthist.NoResumeAmbiguous {
			return
		}
	}
	t.Errorf("not listed: %+v", cs)
}
