package agenthist

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

var t0 = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

const (
	idA = "5a7032d6-b45c-4341-8997-79b6f5d4102a"
	idB = "d4c65ed8-e0f5-47bd-847a-a17e99794cb8"
)

func launch(id string) Launch {
	return Launch{ID: id, Agent: "claude", Label: "Claude", Command: "claude <prompt>", Started: t0,
		Place: Place{RepoPath: "/r", RepoName: "r", Worktree: "/r/wt", Branch: "feat"}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, s Store) ([]Launch, []Conversation) {
	t.Helper()
	ls, cs, err := s.Load()
	must(t, err)
	return ls, cs
}

func TestStartWithoutPromptStoresNoConversation(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, At: t0}))
	ls, cs := load(t, s)
	if len(cs) != 0 || len(ls) != 1 || ls[0].Conv != idA {
		t.Fatalf("launches %+v conversations %+v", ls, cs)
	}
	if ls[0].Worktree != "/r/wt" || ls[0].Branch != "feat" {
		t.Fatalf("the place did not survive the file: %+v", ls[0])
	}
}

func TestClearMakesSecondConversation(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "one", At: t0}))
	must(t, s.Apply("l1", Event{Conv: idB, At: t0.Add(time.Minute)}))
	must(t, s.Apply("l1", Event{Conv: idB, Prompt: "two", At: t0.Add(2 * time.Minute)}))
	ls, cs := load(t, s)
	if len(cs) != 2 || cs[0].ID != idB || cs[0].Title != "two" || cs[1].Title != "one" {
		t.Fatalf("conversations %+v", cs)
	}
	if ls[0].Conv != idB {
		t.Fatalf("the launch shows %q", ls[0].Conv)
	}
}

func TestResumeUpdatesSameRow(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "one", At: t0}))
	l2 := launch("l2")
	l2.Yolo, l2.Command, l2.Worktree = true, "claude --y <prompt>", "/r"
	must(t, s.PutLaunch(l2))
	must(t, s.Apply("l2", Event{Conv: idA, Prompt: "again", At: t0.Add(time.Hour)}))
	_, cs := load(t, s)
	if len(cs) != 1 {
		t.Fatalf("%d rows", len(cs))
	}
	c := cs[0]
	if !c.Yolo || c.Worktree != "/r" || c.Launch != "l2" || c.Title != "one" || !c.Created.Equal(t0) || !c.LastUsed.Equal(t0.Add(time.Hour)) {
		t.Fatalf("%+v", c)
	}
}

// An agent that says where a conversation belongs moves no row by running.
func TestOwnPlace(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	there := Place{RepoPath: "/r", RepoName: "r", Worktree: "/r/b", Branch: "b"}
	l1, l2 := launch("l1"), launch("l2")
	l1.OwnPlace, l2.OwnPlace = true, true
	l2.Command, l2.Worktree = "", "/r/main"
	must(t, s.PutLaunch(l1))
	must(t, s.Apply("l1", Event{Conv: idA, Title: "a", At: t0}))
	if _, cs := load(t, s); cs[0].Place != l1.Place {
		t.Fatalf("a new row, not told where: %+v", cs[0])
	}
	must(t, s.Apply("l1", Event{Conv: idA, Title: "a", At: t0, Place: there, Sub: "x/y"}))
	must(t, s.DropLaunches(func(Launch) bool { return true }))
	l2.Conv = idA
	if _, err := s.ClaimResume(l2, func(Launch) bool { return true }); err != nil {
		t.Fatal(err)
	}
	must(t, s.Apply("l2", Event{Conv: idA, Title: "a2", At: t0, Left: true}))
	ls, cs := load(t, s)
	if c := cs[0]; len(cs) != 1 || c.Place != there || c.Sub != "x/y" || c.Command != l1.Command || c.Title != "a2" || c.Launch != "l2" {
		t.Errorf("%+v", cs)
	}
	if ls[0].Conv != "" {
		t.Errorf("left, and still shown: %+v", ls[0])
	}
}

func TestPromptTitleThenAgentTitle(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "why red", At: t0}))
	must(t, s.Apply("l1", Event{Title: "Race gate", At: t0.Add(time.Hour)})) // the current conversation
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "more", At: t0.Add(time.Minute)}))
	_, cs := load(t, s)
	if len(cs) != 1 || cs[0].Title != "Race gate" {
		t.Fatalf("%+v", cs)
	}
	if !cs[0].LastUsed.Equal(t0.Add(time.Minute)) {
		t.Fatalf("a title is not a use: %v", cs[0].LastUsed)
	}
}

func TestTitleIsOneCleanLine(t *testing.T) {
	t.Parallel()
	got := CleanTitle("\x1b[31mfix\nthe  gate\x1b]0;evil\x07 \u202e" + strings.Repeat("界", 200))
	if !strings.HasPrefix(got, "fix the gate 界") {
		t.Fatalf("%q", got)
	}
	if n := utf8.RuneCountInString(got); n > MaxTitle {
		t.Fatalf("%d runes", n)
	}
	for _, r := range got {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Fatalf("%q holds %U", got, r)
		}
	}
	if got := CleanTitle("bad \xff byte"); !utf8.ValidString(got) {
		t.Fatalf("%q", got)
	}
}

func TestUnresumableLaunchIsARow(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	l := launch("l1")
	l.Agent, l.NoResume = "kimi", "agent"
	must(t, s.PutLaunch(l))
	l.Session = "p/s1"
	must(t, s.PutLaunch(l)) // the start returned: no second row
	_, cs := load(t, s)
	if len(cs) != 1 || cs[0].NoResume != "agent" || cs[0].ID != "" || cs[0].Key() != "launch/l1" {
		t.Fatalf("%+v", cs)
	}
}

func TestPutLaunchKeepsTheConversationAHookSet(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, At: t0})) // the hook beat the start's return
	l := launch("l1")
	l.Session = "p/s1"
	must(t, s.PutLaunch(l))
	ls, _ := load(t, s)
	if len(ls) != 1 || ls[0].Conv != idA || ls[0].Session != "p/s1" {
		t.Fatalf("%+v", ls)
	}
}

func TestApplyRefusals(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	if err := s.Apply("nope", Event{Conv: idA, Prompt: "x", At: t0}); !errors.Is(err, ErrNoLaunch) {
		t.Fatalf("unknown launch: %v", err)
	}
	must(t, s.PutLaunch(launch("l1")))
	if err := s.Apply("l1", Event{Conv: "$(x)", Prompt: "x", At: t0}); err == nil {
		t.Fatal("a bad id was accepted")
	}
	if _, cs := load(t, s); len(cs) != 0 {
		t.Fatalf("%+v", cs)
	}
}

func TestClaimResume(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	a, b := launch("l1"), launch("l2")
	a.Conv, b.Conv = idA, idA
	alive := func(Launch) bool { return true }
	claim := func(l Launch, alive func(Launch) bool) error { _, err := s.ClaimResume(l, alive); return err }
	if err := claim(a, alive); !errors.Is(err, ErrNoRow) {
		t.Fatalf("a row that is not listed: %v", err)
	}
	must(t, s.PutLaunch(launch("l0")))
	must(t, s.Apply("l0", Event{Conv: idA, Prompt: "one", At: t0}))
	must(t, s.DropLaunches(func(Launch) bool { return true }))
	must(t, claim(a, alive))
	if err := claim(b, alive); !errors.Is(err, ErrRunning) {
		t.Fatalf("the second resume: %v", err)
	}
	must(t, claim(b, func(Launch) bool { return false }))
}

func TestUndoResume(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	must(t, s.PutLaunch(launch("l1")))
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "one", At: t0}))
	_, before := load(t, s)
	l2 := launch("l2")
	l2.Conv, l2.Yolo, l2.Started = idA, true, t0.Add(time.Hour)
	dead := func(Launch) bool { return false }
	was, err := s.ClaimResume(l2, dead)
	if _, cs := load(t, s); err != nil || was == nil || !cs[0].Yolo {
		t.Fatalf("%v %v %+v", was, err, cs)
	}
	must(t, s.UndoResume("another", *was))
	if _, cs := load(t, s); !cs[0].Yolo {
		t.Error("undone for another launch")
	}
	must(t, s.UndoResume("l2", *was))
	if _, cs := load(t, s); cs[0] != before[0] {
		t.Errorf("\n got %+v\nwant %+v", cs[0], before[0])
	}
	_, err = s.ClaimResume(l2, dead)
	must(t, err)
	must(t, s.Apply("l2", Event{Conv: idA, Prompt: "two", At: t0.Add(2 * time.Hour)}))
	must(t, s.UndoResume("l2", *was))
	if _, cs := load(t, s); !cs[0].Yolo {
		t.Error("a conversation used since was put back")
	}
}

func TestDropAndForget(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	for i, id := range []string{idA, idB} {
		l := launch(fmt.Sprint("l", i))
		must(t, s.PutLaunch(l))
		must(t, s.Apply(l.ID, Event{Conv: id, Prompt: "p", At: t0}))
	}
	must(t, s.DropLaunches(func(l Launch) bool { return l.ID == "l0" }))
	must(t, s.Forget("claude/"+idB))
	ls, cs := load(t, s)
	if len(ls) != 1 || ls[0].ID != "l1" || len(cs) != 1 || cs[0].ID != idA {
		t.Fatalf("%+v %+v", ls, cs)
	}
}

func TestCapKeepsNewest500(t *testing.T) {
	t.Parallel()
	d := doc{Format: Format, Launches: []Launch{launch("l1")}}
	for i := range MaxConversations {
		d.Conversations = append(d.Conversations, Conversation{Agent: "claude", ID: fmt.Sprintf("c%04d", i), LastUsed: t0.Add(time.Duration(i) * time.Second)})
	}
	s := NewFileStore(t.TempDir())
	must(t, s.write(d))
	must(t, s.Apply("l1", Event{Conv: idA, Prompt: "new", At: t0.Add(time.Hour)}))
	_, cs := load(t, s)
	if len(cs) != 500 || cs[0].ID != idA || cs[499].ID != "c0001" {
		t.Fatalf("%d rows, first %s, last %s", len(cs), cs[0].ID, cs[len(cs)-1].ID)
	}
}

func TestConcurrentWriters(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := []*FileStore{NewFileStore(root), NewFileStore(root)}
	must(t, stores[0].PutLaunch(launch("l1")))
	var wg sync.WaitGroup
	for n, s := range stores {
		for i := range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := s.Apply("l1", Event{Conv: fmt.Sprintf("c-%d-%d", n, i), Prompt: "p", At: t0}); err != nil {
					t.Error(err)
				}
			}()
		}
	}
	wg.Wait()
	if _, cs := load(t, stores[0]); len(cs) != 40 {
		t.Fatalf("%d rows, want 40", len(cs))
	}
}

func TestCorruptFileIsSetAside(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, fileName), []byte("not = = toml"), 0o600))
	s := NewFileStore(root)
	if ls, cs := load(t, s); len(ls)+len(cs) != 0 {
		t.Fatal("rows out of a corrupt file")
	}
	if kept, _ := filepath.Glob(filepath.Join(root, "*.corrupt-*")); len(kept) != 1 {
		t.Fatalf("set aside: %v", kept)
	}
	must(t, s.PutLaunch(launch("l1")))
}

func TestNewerFormatIsReadOnly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, fileName)
	raw := "format = 2\nfuture = true\n"
	must(t, os.WriteFile(path, []byte(raw), 0o600))
	s := NewFileStore(root)
	_, _, lerr := s.Load()
	for name, err := range map[string]error{
		"Load":         lerr,
		"PutLaunch":    s.PutLaunch(launch("l1")),
		"Apply":        s.Apply("l1", Event{Conv: idA, Prompt: "x", At: t0}),
		"DropLaunches": s.DropLaunches(func(Launch) bool { return true }),
		"Forget":       s.Forget("x"),
		"ClaimResume":  func() error { _, err := s.ClaimResume(launch("l1"), func(Launch) bool { return false }); return err }(),
	} {
		if !errors.Is(err, ErrNewerFormat) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != raw {
		t.Fatalf("rewritten: %q", got)
	}
}

func TestFileMode0600(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX modes")
	}
	root := t.TempDir()
	must(t, NewFileStore(root).PutLaunch(launch("l1")))
	fi, err := os.Stat(filepath.Join(root, fileName))
	must(t, err)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestValidConvID(t *testing.T) {
	t.Parallel()
	for _, id := range []string{idA, "session-261223-013329-8ewg", "01a2a052-dcf8-72b1-b9e1-14143221e002"} {
		if !ValidConvID(id) {
			t.Errorf("%q refused", id)
		}
	}
	for _, id := range []string{"", "-x", "a b", "$(x)", "a\n", strings.Repeat("a", 129)} {
		if ValidConvID(id) {
			t.Errorf("%q accepted", id)
		}
	}
}
