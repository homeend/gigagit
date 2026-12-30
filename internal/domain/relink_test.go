package domain

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/steer"
	"github.com/homeend/gigagit/internal/workspace"
)

// relinkFixture is a repository gg has saved things for, before its rename.
type relinkFixture struct {
	dir, inside, outside string // the main checkout and its two linked worktrees
	commit               string
}

func isolateState(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newRelinkFixture(t *testing.T) relinkFixture {
	t.Helper()
	isolateState(t)
	ctx := t.Context()
	dir := namedRepo(t, "old")
	f := relinkFixture{dir: dir, inside: filepath.Join(dir, ".wt", "in"), outside: filepath.Join(filepath.Dir(dir), "side")}
	gitRunDir(t, dir, "", "worktree", "add", "-q", "-b", "in", f.inside)
	gitRunDir(t, dir, "", "worktree", "add", "-q", "-b", "out", f.outside)
	svc := Open(dir)
	svc.EnsureRepoID(ctx)
	f.commit = headSHA(t, dir)
	for _, a := range []model.FileAddress{
		{State: model.StateCommitted, Commit: f.commit, Path: "f.txt"},
		{State: model.StateUnstaged, Worktree: dir, Path: "f.txt"},
		{State: model.StateUnstaged, Worktree: f.inside, Path: "f.txt"},
		{State: model.StateUnstaged, Worktree: f.outside, Path: "f.txt"},
	} {
		must(svc.NoteAdd(ctx, model.Note{Source: model.NoteSourceUser, Summary: "note", Address: a, Side: model.NoteSideNew, Range: [2]int{1, 1}}))
	}
	must(svc.BookmarkAdd(ctx, model.Bookmark{State: model.StateUnstaged, Worktree: f.inside, Path: "f.txt"}))
	must(svc.ShelfAdd(ctx, model.FileAddress{State: model.StateUnstaged, Worktree: dir, Path: "f.txt"}, ""))
	must(svc.SavedCompareAdd(ctx, "gg://"+filepath.ToSlash(dir)+"@"+f.commit, "", "kept"))
	writeText(t, config.PrivateRepoPath(dir), "# private\n")
	if err := workspace.Save(statePathOf("workspaces.toml"), []workspace.Entry{{Name: "ws", Repos: []string{dir}}}); err != nil {
		t.Fatal(err)
	}
	if err := repos.Touch(repos.DefaultStatePath(), dir, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	common := filepath.Join(dir, ".git")
	writeText(t, filepath.Join(config.SessionSteerDir(common, f.inside), steer.DocsInbox, "abc.md"), "doc\n")
	return f
}

func statePathOf(name string) string {
	return filepath.Join(filepath.Dir(repos.DefaultStatePath()), name)
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func relink(t *testing.T, from, to string) RelinkReport {
	t.Helper()
	rep, err := RelinkRepository(t.Context(), RelinkRequest{OldMain: from, NewMain: to}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func (r RelinkReport) has(reason RelinkReason) bool {
	return slices.ContainsFunc(r.Left, func(l RelinkLeft) bool { return l.Reason == reason })
}

func TestRelinkCarriesEverything(t *testing.T) {
	f := newRelinkFixture(t)
	ctx := t.Context()
	want, err := RelinkSummary(ctx, f.dir)
	if err != nil || want["notes"] != 4 || want["bookmark"] != 1 || want["shelf"] != 1 || want["previews"] != 1 || want["config"] != 1 {
		t.Fatalf("summary = %v, %v", want, err)
	}
	to := renamed(t, f.dir, "new")
	rep := relink(t, f.dir, to)
	if len(rep.Left) != 0 {
		t.Fatalf("left behind: %+v", rep.Left)
	}
	for kind, n := range want {
		if rep.Counts[kind] != n {
			t.Errorf("%s: %d moved, want %d", kind, rep.Counts[kind], n)
		}
	}
	inside := filepath.Join(to, ".wt", "in")
	for _, wt := range []string{to, inside, f.outside} {
		gitRunDir(t, wt, "", "status")
		svc := Open(wt)
		ns, err := svc.NotesAt(ctx, model.FileAddress{State: model.StateUnstaged, Worktree: wt, Path: "f.txt"})
		if err != nil || len(ns) != 1 {
			t.Errorf("%s: %d notes, %v", wt, len(ns), err)
		}
	}
	svc := Open(to)
	if ns, err := svc.NotesAt(ctx, model.FileAddress{State: model.StateCommitted, Commit: f.commit, Path: "f.txt"}); err != nil || len(ns) != 1 {
		t.Errorf("commit notes = %v, %v", ns, err)
	}
	if bs := must(svc.BookmarkList(ctx, 0, 0)); len(bs) != 1 || !model.SamePath(bs[0].Worktree, inside) {
		t.Errorf("bookmarks = %+v", bs)
	} else if b, err := svc.BookmarkBytes(ctx, bs[0]); err != nil || string(b) != "hi\n" {
		t.Errorf("bookmark opens as %q, %v", b, err)
	}
	if es := must(svc.ShelfList(ctx, "", 0, 0)); len(es) != 1 || !model.SamePath(es[0].Origin.Worktree, to) {
		t.Errorf("shelf = %+v", es)
	}
	if cs := must(svc.SavedCompareList(ctx)); len(cs) != 1 {
		t.Errorf("saved comparisons = %+v", cs)
	}
	if b, _ := os.ReadFile(config.PrivateRepoPath(to)); string(b) != "# private\n" {
		t.Errorf("private config = %q", b)
	}
	if _, err := os.Stat(config.PrivateRepoPath(f.dir)); !os.IsNotExist(err) {
		t.Errorf("the old private config: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(config.SessionSteerDir(filepath.Join(to, ".git"), inside), steer.DocsInbox, "abc.md")); string(b) != "doc\n" {
		t.Errorf("session document = %q", b)
	}
	if ws := workspace.Load(statePathOf("workspaces.toml")); len(ws) != 1 || !slices.Equal(ws[0].Repos, []string{to}) {
		t.Errorf("workspaces = %+v", ws)
	}
	if rs := repos.Load(repos.DefaultStatePath()); len(rs) != 1 || !model.SamePath(rs[0].Path, to) {
		t.Errorf("recent list = %+v", rs)
	}
	if id := identOf(to); id.ID == "" || id.MovedFrom != "" {
		t.Errorf("ident afterwards = %+v", id)
	}
}

func TestRelinkMergesWithNewData(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	svc := Open(to)
	addr := model.FileAddress{State: model.StateCommitted, Commit: f.commit, Path: "f.txt"}
	must(svc.NoteAdd(t.Context(), model.Note{Source: model.NoteSourceUser, Summary: "since", Address: addr, Side: model.NoteSideNew, Range: [2]int{1, 1}}))
	if rep := relink(t, f.dir, to); rep.Counts["notes"] != 4 {
		t.Fatalf("counts = %v", rep.Counts)
	}
	if ns := must(Open(to).NotesAt(t.Context(), addr)); len(ns) != 2 {
		t.Fatalf("%d notes on the commit, want 2", len(ns))
	}
}

func TestRelinkBothPrivateConfigs(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	writeText(t, config.PrivateRepoPath(to), "# new\n")
	rep := relink(t, f.dir, to)
	if !rep.has(RelinkConfigKept) || rep.Left[0].Path != config.PrivateRepoPath(f.dir) {
		t.Fatalf("left = %+v", rep.Left)
	}
	if b, _ := os.ReadFile(config.PrivateRepoPath(to)); string(b) != "# new\n" {
		t.Fatalf("new config = %q", b)
	}
	if b, _ := os.ReadFile(config.PrivateRepoPath(f.dir)); string(b) != "# private\n" {
		t.Fatalf("old config = %q", b)
	}
	if id := identOf(to); id.MovedFrom != "" {
		t.Fatal("a kept config is no reason to ask again")
	}
}

func TestRelinkSharedConfigName(t *testing.T) {
	isolateState(t)
	root := must(filepath.EvalSymlinks(t.TempDir()))
	old, other := filepath.Join(root, "b-c"), filepath.Join(root, "b", "c")
	for _, dst := range []string{old, other} {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(cleanDir(t), dst); err != nil {
			t.Fatal(err)
		}
		if err := repos.Touch(repos.DefaultStatePath(), dst, "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	writeText(t, config.PrivateRepoPath(old), "# both\n")
	doc := filepath.Join(config.SessionSteerDir(filepath.Join(other, ".git"), other), steer.DocsInbox, "abc.md")
	writeText(t, doc, "whose?\n") // the two share this folder as well
	to := renamed(t, old, "new")
	if rep := relink(t, old, to); !rep.has(RelinkConfigShared) || !rep.has(RelinkDocsShared) {
		t.Fatalf("left = %+v", rep.Left)
	}
	if !pathExists(doc) {
		t.Error("the other repository's document was taken")
	}
	for _, p := range []string{to, other} {
		if b, _ := os.ReadFile(config.PrivateRepoPath(p)); string(b) != "# both\n" {
			t.Errorf("%s: config = %q", p, b)
		}
	}
}

func TestRelinkOldPathTaken(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	if err := os.Rename(cleanDir(t), f.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := RelinkRepository(t.Context(), RelinkRequest{OldMain: f.dir, NewMain: to}, nil); !errors.Is(err, ErrRelinkOldPathTaken) {
		t.Fatalf("err = %v", err)
	}
	if ns, _ := RelinkSummary(t.Context(), f.dir); ns["notes"] != 4 {
		t.Fatalf("the notes moved all the same: %v", ns)
	}
}

// A second gg goes on saying it is there under the old path, though the folder
// is gone for it as well. That is no reason to refuse: only the session
// documents it is showing stay, and it can reconnect in its turn.
func TestRelinkWhileAnotherGGShowsIt(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	old, now := filepath.Join(f.dir, ".git"), filepath.Join(to, ".git")
	inbox := config.SessionSteerDir(old, f.inside)
	doc := filepath.Join(inbox, steer.DocsInbox, "abc.md")
	if err := steer.Touch(inbox, steer.TUIPresence, steer.Presence{PID: os.Getpid() + 1, Worktree: f.inside}); err != nil {
		t.Fatal(err)
	}
	rep := relink(t, f.dir, to)
	if rep.Counts["notes"] != 4 || len(rep.Left) != 1 || rep.Left[0].Reason != RelinkDocsInUse {
		t.Fatalf("counts %v, left %+v", rep.Counts, rep.Left)
	}
	if !pathExists(doc) {
		t.Fatal("the document the other gg shows was taken from it")
	}
	if id := identOf(to); id.MovedFrom != "" {
		t.Fatalf("still offered: %+v", id)
	}

	// The other gg's turn: its inbox is its own.
	steer.Remove(inbox, steer.TUIPresence)
	if err := steer.Touch(inbox, steer.TUIPresence, steer.Presence{PID: os.Getpid(), Worktree: f.inside}); err != nil {
		t.Fatal(err)
	}
	got := findMoved(t, "", f.dir)
	if got.NoID || len(got.Candidates) != 1 || !got.Candidates[0].Certain || !model.SamePath(got.Candidates[0].Main, to) {
		t.Fatalf("search in the other gg = %+v", got)
	}
	rep = relink(t, f.dir, to)
	if len(rep.Left) != 0 || rep.Counts["notes"] != 0 || pathExists(doc) ||
		!pathExists(filepath.Join(config.SessionSteerDir(now, filepath.Join(to, ".wt", "in")), steer.DocsInbox, "abc.md")) {
		t.Fatalf("second: counts %v, left %+v", rep.Counts, rep.Left)
	}
	if ns := must(Open(to).NotesAt(t.Context(), model.FileAddress{State: model.StateCommitted, Commit: f.commit, Path: "f.txt"})); len(ns) != 1 {
		t.Fatalf("%d notes after the second", len(ns))
	}
}

// One reconnect at a time on the machine; the loser changes nothing.
func TestRelinkConcurrent(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	req := RelinkRequest{OldMain: f.dir, NewMain: to}
	var second error
	asked := false
	if _, err := RelinkRepository(t.Context(), req, func(string) {
		if !asked {
			asked = true
			_, second = RelinkRepository(context.Background(), req, nil)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(second, ErrRelinkBusy) {
		t.Fatalf("the second = %v", second)
	}
}

func TestRelinkResumesAfterFailure(t *testing.T) {
	f := newRelinkFixture(t)
	to := renamed(t, f.dir, "new")
	marks := filepath.Join(stateBaseDir("bookmark"), repoKey(filepath.Join(f.dir, ".git")), "bookmarks.toml")
	good := must(os.ReadFile(marks))
	writeText(t, marks, "[[[")
	rep := relink(t, f.dir, to)
	if !rep.has(RelinkUnreadable) || rep.Counts["notes"] != 4 {
		t.Fatalf("report = %+v", rep)
	}
	if id := identOf(to); !model.SamePath(id.MovedFrom, f.dir) {
		t.Fatalf("an unfinished reconnect must stay on offer: %+v", id)
	}
	writeText(t, marks, string(good))
	rep = relink(t, f.dir, to)
	if len(rep.Left) != 0 || rep.Counts["bookmark"] != 1 || rep.Counts["notes"] != 0 {
		t.Fatalf("second run = %+v", rep)
	}
	if n, _ := RelinkSummary(t.Context(), to); n["notes"] != 4 || n["bookmark"] != 1 {
		t.Fatalf("at the new path: %v", n)
	}
	if id := identOf(to); id.MovedFrom != "" {
		t.Fatalf("ident = %+v", id)
	}
}

func TestRelinkNotARepository(t *testing.T) {
	f := newRelinkFixture(t)
	renamed(t, f.dir, "new")
	for _, to := range []string{t.TempDir(), filepath.Join(t.TempDir(), "none"), f.outside} {
		if _, err := RelinkRepository(t.Context(), RelinkRequest{OldMain: f.dir, NewMain: to}, nil); !errors.Is(err, ErrRelinkNotRepo) {
			t.Errorf("%s: %v", to, err)
		}
	}
}

func TestRelinkNamesSubmodules(t *testing.T) {
	f := newRelinkFixture(t)
	writeText(t, filepath.Join(f.dir, ".gitmodules"), "")
	if rep := relink(t, f.dir, renamed(t, f.dir, "new")); !rep.has(RelinkSubmodules) {
		t.Fatalf("left = %+v", rep.Left)
	}
}

// TestEveryRepoStoreIsRelinked: a new store under the state dir is either
// carried over when its repository is renamed, or named here as none of a
// repository's business.
func TestEveryRepoStoreIsRelinked(t *testing.T) {
	t.Parallel()
	known := map[string]bool{"tasks": true, "task-results": true, "session-hooks": true, "sessions": true, "repo-ids.toml": true, "relink.lock": true}
	for _, st := range relinkStores() {
		known[st.kind] = true
	}
	fset := token.NewFileSet()
	for _, file := range must(filepath.Glob("*.go")) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		ast.Inspect(must(parser.ParseFile(fset, file, nil, 0)), func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || fn.Name != "stateBaseDir" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				if kind := must(strconv.Unquote(lit.Value)); !known[kind] {
					t.Errorf("%s: what %q holds is not carried over when a repository is renamed (relinkStores)", fset.Position(call.Pos()), kind)
				}
			}
			return true
		})
	}
}
