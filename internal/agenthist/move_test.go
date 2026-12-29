package agenthist

import (
	"strings"
	"testing"
	"time"
)

// mv moves /old to /new.
func mv(p string) (string, bool) {
	if p == "/old" || strings.HasPrefix(p, "/old/") {
		return "/new" + strings.TrimPrefix(p, "/old"), true
	}
	return "", false
}

func TestMoveRepo(t *testing.T) {
	t.Parallel()
	st := NewFileStore(t.TempDir())
	add := func(id, agent string, p Place) {
		t.Helper()
		if err := st.PutLaunch(Launch{ID: id, Agent: agent, Place: p, Started: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if err := st.Apply(id, Event{Conv: "conv-" + id, Prompt: "hi", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	add("in", "claude", Place{RepoPath: "/old", RepoName: "old", Worktree: "/old/wt", Branch: "b"})
	add("out", "claude", Place{RepoPath: "/old", RepoName: "old", Worktree: "/side", Branch: "b"})
	add("tied", "junie", Place{RepoPath: "/old", RepoName: "old", Worktree: "/old", Branch: "b"})
	add("other", "claude", Place{RepoPath: "/older", RepoName: "older", Worktree: "/older"})
	n, err := st.MoveRepo(mv, "new", func(agent string) bool { return agent == "junie" })
	if n != 3 || err != nil {
		t.Fatalf("MoveRepo = %d, %v", n, err)
	}
	want := map[string]Place{
		"conv-in":    {"/new", "new", "/new/wt", "b"},
		"conv-out":   {"/new", "new", "/side", "b"},
		"conv-tied":  {"/new", "new", "/old", "b"}, // it opens in its own folder only, which is gone
		"conv-other": {"/older", "older", "/older", ""},
	}
	ls, cs, err := st.Load()
	if err != nil || len(cs) != 4 || len(ls) != 4 {
		t.Fatalf("%d launches, %d conversations, %v", len(ls), len(cs), err)
	}
	for _, c := range cs {
		if c.Place != want[c.ID] {
			t.Errorf("%s = %+v, want %+v", c.ID, c.Place, want[c.ID])
		}
	}
	for _, l := range ls {
		if l.Place != want[l.Conv] {
			t.Errorf("launch %s = %+v, want %+v", l.ID, l.Place, want[l.Conv])
		}
	}
	if n, err := st.MoveRepo(mv, "new", func(string) bool { return false }); n != 0 || err != nil {
		t.Fatalf("second MoveRepo = %d, %v", n, err)
	}
}
