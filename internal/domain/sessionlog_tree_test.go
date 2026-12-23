package domain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/sessionreg"
)

var logNow = time.Date(2026, 12, 23, 12, 0, 0, 0, time.FixedZone("x", 3600))

func logAt(day, h, m int) time.Time {
	return time.Date(2026, 12, day, h, m, 0, 0, logNow.Location()).UTC()
}

// sampleLog is the spec's drawing.
func sampleLog() []SessionLogRow {
	gg, notes := "/work/gigagit", "/work/gg-notes"
	return []SessionLogRow{
		{Key: "junie/a", Agent: "junie", Label: "Junie", Title: "add the anchors page", Repo: "gg-notes", RepoPath: notes, Worktree: notes, Branch: "main", LastUsed: logAt(23, 8, 40)},
		{Key: "claude/spec", Agent: "claude", Label: "Claude (yolo)", Name: "spec", Title: "Agent session history", Yolo: true, Repo: "gigagit", RepoPath: gg, Worktree: gg + "/.claude/worktrees/session-history", Branch: "feat/session-history", LastUsed: logAt(23, 11, 57)},
		{Key: "claude/filters", Agent: "claude", Label: "Claude", Title: "Branch filters per repository", Repo: "gigagit", RepoPath: gg, Worktree: gg + "/.claude/worktrees/wf", Branch: "fix/workspace-filter", LastUsed: logAt(22, 23, 51)},
		{Key: "codex/race", Agent: "codex", Label: "Codex", Title: "why does the race gate time out", Repo: "gigagit", RepoPath: gg, Worktree: gg, Branch: "main", LastUsed: logAt(23, 9, 12)},
	}
}

func drawLog(lines []SessionLogLine) []string {
	var out []string
	for _, l := range lines {
		s := strings.Repeat(" ", l.Depth)
		switch l.Kind {
		case LineDay:
			s += l.Day.Format("Jan 2")
		case LineRepo:
			s += "[" + l.Text + "]"
		case LineBranch:
			s += l.Text + " @" + l.Path
		case LineSession:
			s += l.Row.Key
		}
		out = append(out, s)
	}
	return out
}

func wantLog(t *testing.T, q SessionLogQuery, rows []SessionLogRow, best string, want ...string) {
	t.Helper()
	if q.Now.IsZero() {
		q.Now = logNow
	}
	lines, i := SessionLogTree(rows, q)
	if got := drawLog(lines); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	got := ""
	if i >= 0 {
		got = lines[i].Row.Key
	}
	if got != best {
		t.Errorf("the cursor is on %q, want %q", got, best)
	}
}

func TestTreeByDay(t *testing.T) {
	t.Parallel()
	wantLog(t, SessionLogQuery{}, sampleLog(), "claude/spec",
		"Dec 23", " [gigagit]",
		"  feat/session-history @/work/gigagit/.claude/worktrees/session-history", "   claude/spec",
		"  main @/work/gigagit", "   codex/race",
		" [gg-notes]", "  main @/work/gg-notes", "   junie/a",
		"Dec 22", " [gigagit]", "  fix/workspace-filter @/work/gigagit/.claude/worktrees/wf", "   claude/filters")
}

func TestTreeByRepo(t *testing.T) {
	t.Parallel()
	wantLog(t, SessionLogQuery{View: SessionLogByRepo}, sampleLog(), "claude/spec",
		"[gigagit]", " Dec 23",
		"  feat/session-history @/work/gigagit/.claude/worktrees/session-history", "   claude/spec",
		"  main @/work/gigagit", "   codex/race",
		" Dec 22", "  fix/workspace-filter @/work/gigagit/.claude/worktrees/wf", "   claude/filters",
		"[gg-notes]", " Dec 23", "  main @/work/gg-notes", "   junie/a")
}

func TestSearchKeepsGroups(t *testing.T) {
	t.Parallel()
	wantLog(t, SessionLogQuery{Text: "anchors"}, sampleLog(), "junie/a", "Dec 23", " [gg-notes]", "  main @/work/gg-notes", "   junie/a")
	wantLog(t, SessionLogQuery{Text: "gg-notes junie"}, sampleLog(), "junie/a", "Dec 23", " [gg-notes]", "  main @/work/gg-notes", "   junie/a")
	// "gack" is scattered over every /work/gigagit/.claude/worktrees path: no
	// match there.
	wantLog(t, SessionLogQuery{Text: "gack"}, sampleLog(), "")
	wantLog(t, SessionLogQuery{Text: "worktrees/wf"}, sampleLog(), "claude/filters", "Dec 22", " [gigagit]", "  fix/workspace-filter @/work/gigagit/.claude/worktrees/wf", "   claude/filters")
	wantLog(t, SessionLogQuery{Text: "zzzz"}, sampleLog(), "")
	wantLog(t, SessionLogQuery{}, nil, "")
}

func TestSearchYoloAndNegation(t *testing.T) {
	t.Parallel()
	rows := sampleLog()
	rows[3].Yolo = true
	wantLog(t, SessionLogQuery{Text: "'yolo !codex"}, rows, "claude/spec", "Dec 23", " [gigagit]",
		"  feat/session-history @/work/gigagit/.claude/worktrees/session-history", "   claude/spec")
	wantLog(t, SessionLogQuery{Text: "'spec"}, rows, "claude/spec", "Dec 23", " [gigagit]",
		"  feat/session-history @/work/gigagit/.claude/worktrees/session-history", "   claude/spec")
}

func TestBestMatchGetsCursor(t *testing.T) {
	t.Parallel()
	rows := []SessionLogRow{
		{Key: "new", Title: "r-a-c-e apart", RepoPath: "/r", LastUsed: logAt(23, 11, 0)},
		{Key: "old", Title: "race gate", RepoPath: "/r", LastUsed: logAt(23, 9, 0)},
		{Key: "older", Title: "race gate", RepoPath: "/r", LastUsed: logAt(23, 8, 0)},
	}
	lines, i := SessionLogTree(rows, SessionLogQuery{Text: "race", Now: logNow})
	if lines[i].Row.Key != "old" {
		t.Errorf("%s", lines[i].Row.Key)
	}
}

func TestMembersFirst(t *testing.T) {
	t.Parallel()
	for _, v := range []SessionLogView{SessionLogByDay, SessionLogByRepo} {
		lines, best := SessionLogTree(sampleLog(), SessionLogQuery{View: v, First: []string{"/work/gg-notes"}, Now: logNow})
		var repos []string
		for _, l := range lines {
			if l.Kind == LineRepo {
				repos = append(repos, l.Text)
			}
		}
		if repos[0] != "gg-notes" || repos[1] != "gigagit" {
			t.Errorf("%v: %v", v, repos)
		}
		if lines[best].Row.Key != "claude/spec" {
			t.Errorf("the cursor left the newest: %s", lines[best].Row.Key)
		}
	}
}

func TestOnlyScope(t *testing.T) {
	t.Parallel()
	wantLog(t, SessionLogQuery{Only: []string{"/work/gg-notes/"}}, sampleLog(), "junie/a", "Dec 23", " [gg-notes]", "  main @/work/gg-notes", "   junie/a")
}

func TestDayBoundaryLocal(t *testing.T) {
	t.Parallel()
	rows := []SessionLogRow{{Key: "a", RepoPath: "/r", LastUsed: logAt(23, 0, 1)}, {Key: "b", RepoPath: "/r", LastUsed: logAt(22, 23, 59)}}
	lines, _ := SessionLogTree(rows, SessionLogQuery{Now: logNow})
	var days []time.Time
	for _, l := range lines {
		if l.Kind == LineDay {
			days = append(days, l.Day)
		}
	}
	if len(days) != 2 || !days[0].Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, logNow.Location())) || days[1].Day() != 22 {
		t.Errorf("%v", days)
	}
}

func TestSameNamedRepos(t *testing.T) {
	t.Parallel()
	rows := []SessionLogRow{{Key: "a", Repo: "app", RepoPath: "/x/app", LastUsed: logAt(23, 2, 0)}, {Key: "b", Repo: "app", RepoPath: "/y/app", LastUsed: logAt(23, 1, 0)}}
	lines, _ := SessionLogTree(rows, SessionLogQuery{View: SessionLogByRepo, Now: logNow})
	if lines[0].Text != "app (x)" || lines[0].Path != "/x/app" || lines[4].Text != "app (y)" {
		t.Errorf("%v", drawLog(lines))
	}
}

func seedConv(t *testing.T, st *agenthist.FileStore, launch, session, conv string) {
	t.Helper()
	l := agenthist.Launch{ID: launch, Session: session, Agent: "claude", Label: "Claude", Started: time.Now().Add(-time.Hour), Place: agenthist.Place{RepoPath: "/r", RepoName: "r", Worktree: "/r", Branch: "main"}}
	if err := st.PutLaunch(l); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(launch, agenthist.Event{Conv: conv, Prompt: conv + " prompt", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func rowOf(t *testing.T, key string) SessionLogRow {
	t.Helper()
	rows, err := SessionLog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Key == key {
			return r
		}
	}
	t.Fatalf("no %s in %+v", key, rows)
	return SessionLogRow{}
}

func TestRowNotRunningAfterOwnerDied(t *testing.T) {
	st := logStore(t)
	seedConv(t, st, "l1", "999999999-1-x/s1", "c1")
	if r := rowOf(t, "claude/c1"); r.Run != SessionNotRunning || r.Title != "c1 prompt" || r.Repo != "r" || r.Branch != "main" {
		t.Errorf("%+v", r)
	}
	if ls, _, _ := st.Load(); len(ls) != 0 {
		t.Errorf("the dead launch stays: %+v", ls)
	}
}

func TestRowElsewhere(t *testing.T) {
	st := logStore(t)
	proc := fmt.Sprintf("%s-other", agentsession.ProcTag())
	if err := sessionreg.Write(SessionRegistryDir(), proc, sessionreg.Registry{Sessions: []sessionreg.Entry{{ID: proc + "/s1", State: "running"}}}); err != nil {
		t.Fatal(err)
	}
	seedConv(t, st, "l1", proc+"/s1", "c1")
	if r := rowOf(t, "claude/c1"); r.Run != SessionElsewhere || r.Live != "" {
		t.Errorf("%+v", r)
	}
}

func TestOldConversationOfRunningConsoleIsIdle(t *testing.T) {
	st := logStore(t)
	dir := cleanDir(t)
	s, err := Open(dir).StartSession(context.Background(), sessionTool("sleep 30"), dir, "", 80, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	seedConv(t, st, "l1", FullSessionID(s.Info().ID), "c1")
	if err := st.Apply("l1", agenthist.Event{Conv: "c2", Prompt: "after /clear", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if a, b := rowOf(t, "claude/c1"), rowOf(t, "claude/c2"); a.Run != SessionNotRunning || b.Run != SessionHere || b.Live != s.Info().ID {
		t.Errorf("%+v\n%+v", a, b)
	}
	if err := ForgetSession("claude/c1"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := SessionLog(context.Background()); len(rows) != 1 {
		t.Errorf("%+v", rows)
	}
}
