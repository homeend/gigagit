package domain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/progresume"
	"github.com/homeend/gigagit/internal/termprocs"
)

// Lines of a session file of pi 1.11.0, captured 2026-12-24, shortened.
const (
	piHead   = `{"type":"session","version":3,"id":"ID","timestamp":"2026-12-24T09:21:46.541Z","cwd":"/w"}` + "\n"
	piSystem = `{"type":"message","id":"a77f14e7","parentId":null,"timestamp":"2026-12-24T09:21:46.646Z","message":{"role":"system","content":"","sections":{"preamble":"You are \"role\":\"user\""}}}` + "\n"
	piAnswer = `{"type":"message","id":"be1d4ddf","parentId":"22cce3bc","timestamp":"2026-12-24T09:21:50.356Z","message":{"role":"assistant","content":[{"type":"text","text":"Report done."}]}}` + "\n"
)

func piUser(at, text string) string {
	return `{"type":"message","id":"bf7db9cd","parentId":"a77f14e7","timestamp":"` + at + `","message":{"role":"user","content":[{"type":"text","text":"` + text + `"}],"timestamp":1798104106644}}` + "\n"
}

func piName(name string) string {
	return `{"type":"session_info","id":"572b4034","parentId":"be1d4ddf","timestamp":"2026-12-24T09:21:54.984Z","name":"` + name + `"}` + "\n"
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func piAt(s string) time.Time { at, _ := time.Parse(time.RFC3339, s); return at }

func TestPiFileIsReadOn(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	f := piFile{path: path}
	step := func(add, title, used string) {
		t.Helper()
		appendFile(t, path, add)
		f.read()
		if f.title() != title || !f.used.Equal(piAt(used)) {
			t.Fatalf("%q at %v, want %q at %s", f.title(), f.used, title, used)
		}
	}
	const first, second = "2026-12-24T09:21:46.646Z", "2026-12-24T09:30:00Z"
	appendFile(t, path, piHead+piSystem)
	step(piUser(first, "why is it red")+piAnswer, "why is it red", first)
	step(piUser(second, "and now")+piName("Red light"), "Red light", second)
	step(piName(""), "why is it red", second)
	whole := piName("In two writes")
	step(whole[:40], "why is it red", second) // half a line
	step(whole[40:], "In two writes", second)
	step(`{"type":"message","timestamp":"2026-12-24T09:31:00Z","message":{"role":"user","content":"plain text"}}`+"\n", "In two writes", "2026-12-24T09:31:00Z")
	step("not JSON \"role\":\"user\"\n", "In two writes", "2026-12-24T09:31:00Z")
	if err := os.WriteFile(path, []byte(piHead+piUser(first, "new")), 0o600); err != nil { // written anew
		t.Fatal(err)
	}
	step("", "new", first)
}

func TestPiSessionFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	const id = "01a2a75b-462c-7734-af85-356a232595b7"
	name := "2026-12-24T09-21-46-541Z_" + id + ".jsonl"
	for _, c := range []struct {
		file string
		cmd  progresume.Command
	}{
		{at("agent", "sessions", "--w-a[b]--", name), progresume.Command{Argv: []string{"pi", "--session", id}, Cwd: "/w/a[b]"}},
		{at("agent", "sessions", "--C--w--", name), progresume.Command{Argv: []string{"pi", "--session", id}, Cwd: `C:\w`}},
		{at("other", "sessions", "--w--", name), progresume.Command{Argv: []string{"pi", "--agent-dir", at("other"), "--session", id}, Cwd: "/w"}},
		{at("mine", name), progresume.Command{Argv: []string{"pi", "--agent-dir", at("other"), "--session-dir", at("mine"), "--session", id}, Cwd: "/w"}},
	} {
		appendFile(t, c.file, piHead)
		got, ok := piConversation(c.cmd)
		if file := piSessionFile(at("agent"), c.cmd, got); !ok || got != id || file != c.file {
			t.Errorf("%q %v %q, want %q", got, ok, file, c.file)
		}
	}
	for _, argv := range [][]string{nil, {"pi"}, {"pi", "--session"}, {"pi", "--session", "/tmp/x.jsonl"}, {"pi", "--session", "-x"}} {
		if id, ok := piConversation(progresume.Command{Argv: argv}); ok {
			t.Errorf("%q is a conversation: %q", argv, id)
		}
	}
}

// A typed Pi: only the program on the screen speaks for its conversation, and
// /new makes a second row.
func TestTypedPi(t *testing.T) {
	t.Parallel()
	h, dir := typedHome(t), cleanDir(t)
	r := newTypedRig(t, newHist(t), h, "p/s1")
	var cmd progresume.Command
	r.resume = func() (_, _ progresume.Command) { return cmd, progresume.Command{} }
	r.ps = []termprocs.Proc{typedProc(dir, "pi")}
	report := func(pid int, id string) {
		cmd = progresume.Command{PID: pid, Time: 1, Argv: []string{"pi", "--session", id}, Cwd: "/w"}
	}
	file := func(id string) string { return filepath.Join(h.pi, "sessions", "--w--", "t_"+id+".jsonl") }
	report(1, "of-another-program")
	appendFile(t, file("of-another-program"), piHead+piUser("2026-12-24T09:00:00Z", "old"))
	r.step()
	if ls, cs := r.load(t); len(cs) != 0 || len(ls) != 1 || ls[0].Agent != "pi" || ls[0].Label != "Pi" {
		t.Fatalf("before a report: %+v %+v", ls, cs)
	}
	report(typedPID, "conv-1")
	r.step() // the file is not there yet
	appendFile(t, file("conv-1"), piHead+piUser("2026-12-24T09:21:46Z", "why is it red"))
	r.step()
	report(typedPID, "conv-2")
	appendFile(t, file("conv-2"), piHead+piUser("2026-12-24T09:22:00Z", "second"))
	r.step()
	appendFile(t, file("conv-2"), piName("Named last"))
	r.ps = nil // it quits before the next look
	r.step()
	ls, cs := r.load(t)
	if len(ls) != 0 || len(cs) != 2 || cs[0].ID != "conv-2" || cs[0].Title != "Named last" || cs[1].Title != "why is it red" ||
		!cs[1].LastUsed.Equal(piAt("2026-12-24T09:21:46Z")) || cs[0].Worktree != dir || cs[0].NoResume != "" {
		t.Fatalf("%+v %+v", ls, cs)
	}
}

// piRig is a Pi typed in dir, and what it says to its terminal.
type piRig struct {
	*typedRig
	cmd, gone progresume.Command
}

func newPiRig(t *testing.T, st *agenthist.FileStore, dir string) *piRig {
	r := &piRig{typedRig: newTypedRig(t, st, typedHome(t), "p/s1")}
	r.resume = func() (last, gone progresume.Command) { return r.cmd, r.gone }
	r.ps = []termprocs.Proc{typedProc(dir, "pi")}
	r.step()
	return r
}

// holds is a report of conversation id, held in folder cwd, and its file.
func (r *piRig) holds(t *testing.T, id, cwd string) {
	t.Helper()
	r.gone = progresume.Command{}
	r.cmd = progresume.Command{PID: typedPID, Time: r.cmd.Time + 1, Argv: []string{"pi", "--session", id}, Cwd: cwd}
	folder := "--" + strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(strings.TrimPrefix(cwd, "/")) + "--"
	if file := filepath.Join(r.homes.pi, "sessions", folder, "t_"+id+".jsonl"); piSessionFile(r.homes.pi, r.cmd, id) == "" {
		appendFile(t, file, piHead+piUser("2026-12-24T09:21:46Z", "about "+id))
	}
	r.step()
}

// A conversation belongs to the folder it is held in, whatever folder Pi was
// started in: that is the only one Pi reopens it in.
func TestPiConversationStaysInItsFolder(t *testing.T) {
	t.Parallel()
	a, b, st := cleanDir(t), cleanDir(t), newHist(t)
	sub := filepath.Join(a, "deep", "down")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A row of Start agent in a, with its flags.
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.PutLaunch(agenthist.Launch{ID: "x", Agent: "pi", Label: "Pi", Command: "pi <prompt> --model m", OwnPlace: true, Place: agenthist.Place{Worktree: a, Branch: "old"}}))
	must(st.Apply("x", agenthist.Event{Conv: "conv-a", Title: "t", At: piAt("2026-12-24T09:00:00Z")}))
	must(st.DropLaunches(func(agenthist.Launch) bool { return true }))

	r := newPiRig(t, st, b)
	r.holds(t, "conv-a", a) // picked from Pi's /resume list
	r.holds(t, "conv-sub", sub)
	r.holds(t, "conv-out", t.TempDir()) // in no repository: listed where Pi runs
	_, cs := r.load(t)
	got := map[string]agenthist.Conversation{}
	for _, c := range cs {
		got[c.ID] = c
	}
	if c := got["conv-a"]; c.Worktree != a || c.Sub != "" || c.Branch != "main" || c.Command != "pi <prompt> --model m" || c.Title != "about conv-a" {
		t.Errorf("moved by /resume: %+v", c)
	}
	if c := got["conv-sub"]; c.Worktree != a || c.Sub != "deep/down" {
		t.Errorf("in a subfolder: %+v", c)
	}
	if c := got["conv-out"]; c.Worktree != b || c.Sub != "" {
		t.Errorf("outside: %+v", c)
	}
}

// What Pi took back runs no longer, so it can be resumed beside it.
func TestPiLeavesAConversation(t *testing.T) {
	t.Parallel()
	dir := cleanDir(t)
	r := newPiRig(t, newHist(t), dir)
	shows := func(want string) {
		t.Helper()
		if ls, _ := r.load(t); len(ls) != 1 || ls[0].Conv != want {
			t.Fatalf("it shows %+v, want %q", ls, want)
		}
	}
	r.holds(t, "conv-1", dir)
	shows("conv-1")
	r.gone = progresume.Command{PID: 1, Time: 9} // another program's
	r.step()
	shows("conv-1")
	r.gone.PID = typedPID // /new
	r.step()
	shows("")
	// Another Pi goes on with it: not this one's to write.
	_, before := r.load(t)
	appendFile(t, r.run.pi.path, piUser("2026-12-24T10:00:00Z", "elsewhere"))
	r.step()
	if _, cs := r.load(t); len(cs) != 1 || cs[0] != before[0] {
		t.Errorf("%+v, was %+v", cs, before)
	}
	r.holds(t, "conv-1", dir) // and back
	shows("conv-1")
	r.cmd.Argv = []string{"pi", "--session", "/tmp/x.jsonl"} // one gg cannot name
	r.step()
	shows("")
	if _, cs := r.load(t); len(cs) != 1 || cs[0].Title != "about conv-1" || cs[0].NoResume != "" {
		t.Errorf("%+v", cs)
	}
}

// A Pi that cannot say its command is listed all the same, as not resumable.
func TestPiThatCannotSay(t *testing.T) {
	t.Parallel()
	r := newPiRig(t, newHist(t), cleanDir(t))
	r.gone = progresume.Command{PID: 1, Time: 1}
	r.step()
	if _, cs := r.load(t); len(cs) != 0 {
		t.Fatalf("another program's report: %+v", cs)
	}
	r.gone.PID = typedPID
	r.step()
	r.step()
	if _, cs := r.load(t); len(cs) != 1 || cs[0].NoResume != agenthist.NoResumeAgent {
		t.Fatalf("%+v", cs)
	}
}

// A conversation Pi names by a path cannot be resumed; the next one can.
func TestPiAfterOneItCannotName(t *testing.T) {
	t.Parallel()
	dir := cleanDir(t)
	r := newPiRig(t, newHist(t), dir)
	r.cmd = progresume.Command{PID: typedPID, Time: 1, Argv: []string{"pi", "--session", "/tmp/x.jsonl"}, Cwd: dir}
	r.step()
	if ls, cs := r.load(t); len(cs) != 1 || cs[0].NoResume != agenthist.NoResumeAgent || ls[0].NoResume == "" {
		t.Fatalf("%+v %+v", ls, cs)
	}
	r.holds(t, "conv-1", dir)
	ls, cs := r.load(t)
	if len(cs) != 2 || len(ls) != 1 || ls[0].Conv != "conv-1" || ls[0].NoResume != "" {
		t.Fatalf("%+v %+v", ls, cs)
	}
	for _, c := range cs {
		if (c.ID == "conv-1") != (c.NoResume == "") {
			t.Errorf("%+v", c)
		}
	}
}

// stubPi is a `pi` that reports its conversation as the real one does: the id
// behind --session, else its own.
func stubPi(t *testing.T) (bin, home string) {
	t.Helper()
	dir := t.TempDir()
	bin, home = filepath.Join(dir, "pi"), filepath.Join(dir, "home")
	script := `#!/bin/sh
pwd > "$0.pwd"; id=conv-new; [ "$1" = --session ] && id=$2
[ "$id" = gone ] && { echo "No session found"; exit 1; }
f='` + home + `/sessions/--w--'; mkdir -p "$f"; f="$f/t_$id.jsonl"
[ -f "$f" ] || printf '%s\n' '{"type":"message","timestamp":"2026-12-24T09:21:46Z","message":{"role":"user","content":"why is it red"}}' > "$f"
b64() { printf %s "$1" | base64 | tr -d '\n'; }
b="pid=$$:time=$(date +%s):argv=$(b64 pi),$(b64 --agent-dir),$(b64 '` + home + `'),$(b64 --session),$(b64 $id):cwd=$(b64 /w)"
m=$(printf '%s:%s' "$b" "$OSC7577_TOKEN" | { sha256sum 2>/dev/null || shasum -a 256; } | cut -d' ' -f1)
printf '\033]7577;%s:mac=%s\033\\' "$b" "$m"
sleep 30
`
	putFile(t, bin, []byte(script))
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, home
}

// Start, end, resume, and a resume Pi refuses. Serial: process-global session
// manager and state directory.
func TestStartedPiIsListedAndResumed(t *testing.T) {
	st := logStore(t)
	defer func(d time.Duration) { typedPoll = d }(typedPoll)
	typedPoll = 20 * time.Millisecond
	bin, _ := stubPi(t)
	dir, ctx := cleanDir(t), context.Background()
	tc := sessionTool(bin + " <prompt> --model x")
	tc.Name = "Pi"
	sess, _, err := Open(dir).StartAgentSession(ctx, tc, dir, "", 80, 20, nil, "", SpawnRecord{Name: "gate", Record: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the conversation is found", func() bool { _, cs, _ := st.Load(); return len(cs) == 1 && cs[0].ID == "conv-new" })
	_, cs, _ := st.Load()
	if c := cs[0]; c.NoResume != "" || c.Title != "why is it red" || c.Label != "Pi" || c.Name != "gate" || c.Command != tc.Command || c.Yolo {
		t.Fatalf("%+v", c)
	}
	_ = Sessions().Kill(sess.Info().ID)
	eventually(t, "it ended", func() bool { ls, _, _ := st.Load(); return len(ls) == 0 })

	plan, err := planResume(nil, cs[0], false)
	if err != nil || plan.Tool.Command != bin+" --session conv-new --model x" {
		t.Fatalf("%q %v", plan.Tool.Command, err)
	}
	if _, err := planResume(nil, cs[0], true); err == nil {
		t.Error("a yolo mode Pi does not have")
	}
	sess, err = Open(dir).ResumeSession(ctx, plan, dir, "", 80, 20, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir).ResumeSession(ctx, plan, dir, "", 80, 20, nil, ""); err != ErrSessionRunning {
		t.Errorf("a second Pi on one conversation: %v", err)
	}
	eventually(t, "the resumed one reports", func() bool { return len(sess.Signals().Resume.Argv) > 0 })
	EndSessions(ctx)
	if _, cs, _ = st.Load(); len(cs) != 1 || cs[0].Name != "gate" {
		t.Errorf("%+v", cs)
	}

	// From elsewhere: the row stays where its conversation is, and Pi starts in
	// the folder it is held in.
	main := cleanDir(t)
	if err := os.MkdirAll(filepath.Join(main, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan.sub = "deep"
	if sess, err = Open(main).ResumeSession(ctx, plan, main, "", 80, 20, nil, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it is resumed there", func() bool { return len(sess.Signals().Resume.Argv) > 0 })
	EndSessions(ctx)
	if in, _ := os.ReadFile(bin + ".pwd"); !SameCheckout(strings.TrimSpace(string(in)), filepath.Join(main, "deep")) || sess.Info().Dir != main {
		t.Errorf("started in %q", in)
	}
	if _, cs, _ = st.Load(); len(cs) != 1 || cs[0].Worktree != dir {
		t.Errorf("the row moved: %+v", cs)
	}

	// Pi no longer has it: the row is as it was.
	lost := agenthist.Launch{ID: "x", Agent: "pi", Label: "Pi", Command: tc.Command, Place: cs[0].Place, Started: cs[0].LastUsed}
	if err := st.PutLaunch(lost); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply("x", agenthist.Event{Conv: "gone", Prompt: "lost", At: cs[0].LastUsed}); err != nil {
		t.Fatal(err)
	}
	_ = st.DropLaunches(func(agenthist.Launch) bool { return true })
	gone := func() agenthist.Conversation {
		_, cs, _ := st.Load()
		for _, c := range cs {
			if c.ID == "gone" {
				return c
			}
		}
		return agenthist.Conversation{}
	}
	was := gone()
	plan, err = planResume(nil, was, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(main).ResumeSession(ctx, plan, main, "", 80, 20, nil, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the refused resume is over", func() bool { ls, _, _ := st.Load(); return len(ls) == 0 })
	if now := gone(); now != was || was.Launch != "x" {
		t.Errorf("%+v, was %+v", now, was)
	}
}
