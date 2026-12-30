package agentsession

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestManagerLifecycle(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	a, err := m.Start(StartSpec{Label: "a", Dir: t.TempDir(), Argv: []string{"sh", "-c", "sleep 30"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Start(StartSpec{Label: "b", Dir: t.TempDir(), Argv: []string{"sh", "-c", "exit 4"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, b)
	if got := m.LiveCount(); got != 1 {
		t.Fatalf("LiveCount = %d, want 1", got)
	}
	l := m.List()
	if len(l) != 2 || l[0].ID != a.Info().ID || l[1].ExitCode != 4 {
		t.Fatalf("List = %+v", l)
	}
	if got, ok := m.Get(a.Info().ID); !ok || got != a {
		t.Fatal("Get did not return the started session")
	}
	if err := m.Remove(a.Info().ID); !errors.Is(err, ErrRunning) {
		t.Fatalf("Remove(running) = %v, want ErrRunning", err)
	}
	if err := m.Remove(b.Info().ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Get(b.Info().ID); ok {
		t.Fatal("removed session still listed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m.KillAll(ctx)
	if m.LiveCount() != 0 {
		t.Fatal("KillAll left a live session")
	}
}

func TestLifecycleMisuse(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	if err := m.Kill("nope"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Kill(unknown) = %v", err)
	}
	if err := m.Remove("nope"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Remove(unknown) = %v", err)
	}
	s, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"sh", "-c", "exit 0"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s)
	if err := m.Kill(s.Info().ID); err != nil { // exited: no-op
		t.Fatalf("Kill(exited) = %v", err)
	}
	if err := m.Kill(s.Info().ID); err != nil { // twice: still no-op
		t.Fatalf("second Kill = %v", err)
	}
	s.SendText("late") // must not panic
}

func TestTapDropsWhenFull(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	s, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"sh", "-c", `sleep 0.3; i=0; while [ $i -lt 5000 ]; do echo $i; i=$((i+1)); done`}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	ch, cancel := s.Tap() // never read: the child must still run to completion
	defer cancel()
	waitDone(t, s)
	if len(ch) == 0 {
		t.Fatal("tap received nothing")
	}
}

func TestManagerChangedOnStartAndExit(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	ch, cancel := m.Subscribe()
	defer cancel()
	s, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"sh", "-c", "exit 0"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s)
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no manager-level change signal")
	}
}

func TestStartMissingBinary(t *testing.T) {
	t.Parallel()
	m := NewManager()
	if _, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"gg-no-such-binary-xyz"}}); err == nil {
		t.Fatal("Start of a missing binary must fail")
	}
	if len(m.List()) != 0 {
		t.Fatal("a failed start must not register a session")
	}
}

func TestManagerSubscribeWakesTwoSubscribersOnStart(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	a, cancelA := m.Subscribe()
	defer cancelA()
	b, cancelB := m.Subscribe()
	defer cancelB()
	s, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"sh", "-c", "exit 0"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !recv(t, a) || !recv(t, b) {
		t.Fatal("both subscribers must see the start")
	}
	waitDone(t, s)
}

func TestSessionSubscribeWakesTwoSubscribersOnOutput(t *testing.T) {
	t.Parallel()
	needSh(t)
	s := startSh(t, "sleep 0.2; echo hi; sleep 0.2")
	a, cancelA := s.Subscribe()
	defer cancelA()
	b, cancelB := s.Subscribe()
	defer cancelB()
	deadline := time.After(3 * time.Second)
	gotA, gotB := false, false
	for !(gotA && gotB) {
		select {
		case <-a:
			gotA = true
		case <-b:
			gotB = true
		case <-deadline:
			t.Fatalf("subscribers woke: a=%v b=%v — both must see the screen change", gotA, gotB)
		}
	}
	waitDone(t, s)
}

// KillAndRemove ends a running session and forgets it once the exit is
// recorded — the session stays listed (and counted live) until then, so a
// quit guard or KillAll still sees the dying process. On an exited session it
// is a plain Remove; on an unknown id it says so.
func TestKillAndRemove(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	if err := m.KillAndRemove("nope"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("KillAndRemove(unknown) = %v, want ErrNoSession", err)
	}
	a, err := m.Start(StartSpec{Label: "a", Dir: t.TempDir(), Argv: []string{"sh", "-c", "sleep 30"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.KillAndRemove(a.Info().ID); err != nil {
		t.Fatal(err)
	}
	waitDone(t, a)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := m.Get(a.Info().ID); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("killed session was never removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if m.LiveCount() != 0 {
		t.Fatal("LiveCount after KillAndRemove")
	}
	b, err := m.Start(StartSpec{Label: "b", Dir: t.TempDir(), Argv: []string{"sh", "-c", "exit 0"}, Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, b)
	if err := m.KillAndRemove(b.Info().ID); err != nil {
		t.Fatalf("KillAndRemove(exited) = %v", err)
	}
	if _, ok := m.Get(b.Info().ID); ok {
		t.Fatal("exited session still listed after KillAndRemove")
	}
}

// The guard spans the signals of one kill call, and only runs for something
// that runs.
func TestKillsRunUnderTheGuard(t *testing.T) {
	t.Parallel()
	needSh(t)
	m := NewManager()
	var steps []string
	m.GuardKills(func() func() {
		steps = append(steps, "in")
		return func() { steps = append(steps, "out") }
	})
	var ss []*Session
	for range 3 {
		s, err := m.Start(StartSpec{Dir: t.TempDir(), Argv: []string{"sh", "-c", "sleep 30"}, Cols: 40, Rows: 10})
		if err != nil {
			t.Fatal(err)
		}
		ss = append(ss, s)
	}
	_ = m.Kill(ss[0].Info().ID)
	waitDone(t, ss[0])
	_ = m.Kill(ss[0].Info().ID) // exited
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m.KillAll(ctx)
	m.KillAll(ctx) // nothing left
	if got := strings.Join(steps, " "); got != "in out in out" {
		t.Errorf("guard ran %q", got)
	}
}

func TestMoveDirs(t *testing.T) {
	m := NewManager()
	m.sessions["a"] = &Session{info: Info{ID: "a", Dir: "/w/old/sub", Repo: "old"}}
	m.sessions["b"] = &Session{info: Info{ID: "b", Dir: "/w/other", Repo: "old"}}
	wake, cancel := m.Subscribe()
	defer cancel()
	m.MoveDirs(func(p string) (string, bool) {
		if p == "/w/old/sub" {
			return "/w/new/sub", true
		}
		return p, false
	}, "old", "new")
	a, b := m.sessions["a"].Info(), m.sessions["b"].Info()
	if a.Dir != "/w/new/sub" || a.Repo != "new" || b.Dir != "/w/other" || b.Repo != "old" {
		t.Fatalf("a = %+v, b = %+v", a, b)
	}
	select {
	case <-wake:
	default:
		t.Fatal("nobody was told")
	}
}
