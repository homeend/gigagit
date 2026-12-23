package domain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/config"
)

// A resume whose program never came up leaves the row as it was: in the mode
// and the worktree the conversation really last ran in.
// Serial: process-global session manager and state directory.
func TestFailedResumeKeepsTheRow(t *testing.T) {
	for name, failing := range map[string]struct{ command, dir string }{
		"no such folder":  {"claude", "gone"},
		"no such program": {filepath.Join(t.TempDir(), "claude"), "."},
	} {
		st := logStore(t)
		dir := cleanDir(t)
		at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
		l := agenthist.Launch{ID: "old", Agent: "claude", Label: "Claude", Command: failing.command, Place: agenthist.Place{RepoPath: "/was", Worktree: "/was"}, Started: at}
		if err := st.PutLaunch(l); err != nil {
			t.Fatal(err)
		}
		if err := st.Apply("old", agenthist.Event{Conv: stubConv, Prompt: "why", At: at}); err != nil {
			t.Fatal(err)
		}
		_ = st.DropLaunches(func(agenthist.Launch) bool { return true })
		_, before, _ := st.Load()
		plan, err := planResume(nil, before[0], true)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = Open(dir).ResumeSession(context.Background(), plan, filepath.Join(dir, failing.dir), "", 80, 20, nil, "")
		eventually(t, name+": the launch ends", func() bool { ls, _, _ := st.Load(); return len(ls) == 0 && followers.Load() == 0 })
		if _, after, _ := st.Load(); len(after) != 1 || after[0] != before[0] {
			t.Errorf("%s:\n got %+v\nwant %+v", name, after, before[0])
		}
	}
}

// A start left behind by a gg that was killed goes when the next agent
// starts, not only when the window is opened.
func TestNextStartSweepsLeftoverLaunches(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	if err := st.PutLaunch(agenthist.Launch{ID: "dead", Agent: "claude", Session: "gone-1/s1", Started: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	bin, _ := stubClaude(t)
	if _, _, err := Open(dir).StartAgentSession(context.Background(), sessionTool(bin), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "swept", func() bool { ls, _, _ := st.Load(); return len(ls) == 1 && ls[0].ID != "dead" })
}

// The switch counts from the next start on, in every gg that runs: it is
// read from the file, not from what a frontend loaded earlier. A resume of a
// listed session is still written down.
func TestHistorySwitchCountsAtOnce(t *testing.T) {
	st := logStore(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := cleanDir(t)
	bin, args := stubClaude(t)
	svc := Open(dir)
	start := func() {
		os.Remove(args)
		if _, _, err := svc.StartAgentSession(context.Background(), sessionTool(bin), dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, ""); err != nil {
			t.Fatal(err)
		}
		eventually(t, "the stub runs", func() bool { _, err := os.Stat(args); return err == nil })
	}
	gp := config.DefaultGlobalPath()
	if err := config.SetGlobalDisableSessionHistory(gp, true); err != nil {
		t.Fatal(err)
	}
	start()
	if ls, cs, _ := st.Load(); len(ls)+len(cs) != 0 {
		t.Fatalf("recorded while off: %+v %+v", ls, cs)
	}
	plan, err := planResume(nil, storeConv(t, st, bin), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeSession(context.Background(), plan, dir, "", 80, 20, nil, ""); err != nil {
		t.Fatal(err)
	}
	if ls, _, _ := st.Load(); len(ls) != 1 {
		t.Fatalf("the resume is unguarded while off: %+v", ls)
	}
	if err := config.SetGlobalDisableSessionHistory(gp, false); err != nil {
		t.Fatal(err)
	}
	start()
	if ls, _, _ := st.Load(); len(ls) != 2 {
		t.Fatalf("not recorded after switching on: %+v", ls)
	}
}

// An agent gg ends itself did run, though it leaves with an error code: the
// row keeps the mode it was resumed in.
func TestClosingAResumedAgentKeepsItsMode(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	bin := filepath.Join(t.TempDir(), "claude")
	putFile(t, bin, []byte("#!/bin/sh\ntrap 'exit 143' TERM\necho up\nwhile :; do sleep 0.05; done\n"))
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	row := storeConv(t, st, bin)
	plan, err := planResume(nil, row, true)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := Open(dir).ResumeSession(context.Background(), plan, dir, "", 80, 20, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "up", func() bool { return strings.Contains(strings.Join(sess.Screen().Lines, ""), "up") })
	_ = Sessions().Kill(sess.Info().ID)
	<-sess.Done()
	waitSessionLogs()
	if _, cs, _ := st.Load(); len(cs) != 1 || !cs[0].Yolo {
		t.Errorf("exit %d: %+v", sess.Info().ExitCode, cs)
	}
}

// storeConv lists one ended conversation of command.
func storeConv(t *testing.T, st *agenthist.FileStore, command string) agenthist.Conversation {
	t.Helper()
	if err := st.PutLaunch(agenthist.Launch{ID: "old", Agent: "claude", Label: "Claude", Command: command, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply("old", agenthist.Event{Conv: stubConv, Prompt: "why", At: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := st.DropLaunches(func(agenthist.Launch) bool { return true }); err != nil {
		t.Fatal(err)
	}
	_, cs, _ := st.Load()
	return cs[0]
}

// A session taken off the list meanwhile is not resumed: it would come back
// as a row without a title.
func TestResumeOfARemovedRowIsRefused(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	plan, err := planResume(nil, storeConv(t, st, "claude"), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Forget("claude/" + stubConv); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir).ResumeSession(context.Background(), plan, dir, "", 80, 20, nil, ""); err == nil {
		t.Error("resumed")
	}
	if ls, cs, _ := st.Load(); len(ls)+len(cs) != 0 {
		t.Errorf("%+v %+v", ls, cs)
	}
}

// Off stays off when a config file cannot be read.
func TestHistoryOffWithABrokenConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := cleanDir(t)
	svc, ctx := Open(dir), context.Background()
	putFile(t, filepath.Join(dir, ".gg.toml"), []byte("[console\n"))
	if !svc.sessionHistoryOff(ctx) {
		t.Error("a broken repository file: the user may have said off")
	}
	os.Remove(filepath.Join(dir, ".gg.toml"))
	if svc.sessionHistoryOff(ctx) {
		t.Error("off without a setting")
	}
	if err := config.SetGlobalDisableSessionHistory(config.DefaultGlobalPath(), true); err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if !Open(t.TempDir()).sessionHistoryOff(gone) {
		t.Error("the global switch is lost when the worktrees cannot be read")
	}
}
