package domain

import (
	"os"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
)

// Serial: the state directory is the process's. The store here stands for
// another process (an agent's hook): the watcher learns of a title from the
// file alone.
func TestSessionTopicFollowsTheHistory(t *testing.T) {
	store := logStore(t)
	w, f := oneSession("claude")
	defer w.wg.Wait()
	ch, cancel := w.Subscribe()
	defer cancel()
	look := func() { w.observe(actT0); w.wg.Wait() }
	apply := func(launch string, e agenthist.Event) {
		t.Helper()
		if err := store.Apply(launch, e); err != nil {
			t.Fatal(err)
		}
		look()
	}
	expect := func(when, want string) {
		t.Helper()
		if got := w.Topic("s1"); got != want {
			t.Fatalf("%s: topic %q, want %q", when, got, want)
		}
	}

	look()
	expect("no history file", "")
	if err := store.PutLaunch(agenthist.Launch{ID: "l1", Agent: "claude", Session: FullSessionID("s1"), Started: actT0}); err != nil {
		t.Fatal(err)
	}
	look()
	expect("no conversation yet", "")
	woken(ch)

	apply("l1", agenthist.Event{Conv: "a1", Prompt: "why is it red", At: actT0})
	expect("first prompt", "why is it red")
	if !woken(ch) {
		t.Error("a new topic woke nobody")
	}
	apply("l1", agenthist.Event{Title: "Race gate", At: actT0})
	expect("named", "Race gate")

	// An unchanged file is left alone.
	w.SetTopic("s1", "probe")
	look()
	expect("unchanged file", "probe")

	// After /clear the launch shows a new conversation, still without a title.
	apply("l1", agenthist.Event{Conv: "a2", At: actT0})
	expect("cleared", "")
	apply("l1", agenthist.Event{Title: "Second", At: actT0})
	expect("second conversation", "Second")

	// Pi takes its conversation back as it quits (Left); a title written just
	// before the end is read after it.
	apply("l1", agenthist.Event{Title: "Last words", Left: true, At: actT0})
	expect("left", "")
	// The launch leaves with its session; the ended row has its last title
	// until it is removed.
	f.infos[0].State = agentsession.Exited
	if err := store.DropLaunches(func(agenthist.Launch) bool { return true }); err != nil {
		t.Fatal(err)
	}
	look()
	expect("ended", "Last words")
	f.infos = nil
	look()
	expect("removed", "")
}

// Serial: as above. An agent typed into a terminal is listed in the history,
// but the terminal's row stays a terminal's.
func TestTerminalHasNoTopic(t *testing.T) {
	store := logStore(t)
	w, f := oneSession("")
	f.infos[0].Terminal = true
	f.infos = append(f.infos, agentsession.Info{ID: "s2", AgentID: "claude", Started: actT0})
	for id, sess := range map[string]SessionID{"l1": "s1", "l2": "s2"} {
		_ = store.PutLaunch(agenthist.Launch{ID: id, Agent: "claude", Session: FullSessionID(sess), Started: actT0})
		if err := store.Apply(id, agenthist.Event{Conv: id, Title: "T " + id, At: actT0}); err != nil {
			t.Fatal(err)
		}
	}
	w.observe(actT0)
	w.wg.Wait()
	if a, b := w.Topic("s1"), w.Topic("s2"); a != "" || b != "T l2" {
		t.Errorf("terminal %q, agent %q", a, b)
	}
}

// Serial: as above. A history that cannot be read is tried again.
func TestTopicsRetryAFailedRead(t *testing.T) {
	store := logStore(t)
	w, _ := oneSession("claude")
	_ = store.PutLaunch(agenthist.Launch{ID: "l1", Agent: "claude", Session: FullSessionID("s1"), Started: actT0})
	if err := store.Apply("l1", agenthist.Event{Conv: "a1", Title: "Race gate", At: actT0}); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	file := sessionLogRoot(os.Getenv) + "/agent-sessions.toml"
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	w.observe(actT0)
	w.wg.Wait()
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	w.observe(actT0.Add(time.Second))
	w.wg.Wait()
	if got := w.Topic("s1"); got != "Race gate" {
		t.Errorf("topic %q", got)
	}
}
