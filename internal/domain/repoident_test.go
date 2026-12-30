package domain

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/repoid"
)

// recorded is what gg's registry says of the repository at dir.
func recorded(t *testing.T, dir string) repoid.Record {
	t.Helper()
	id, err := repoid.Read(filepath.Join(dir, ".git"))
	if err != nil || id == "" {
		t.Fatalf("%s has no ID (%v)", dir, err)
	}
	rs, err := repoid.Load(RepoIDsPath())
	if err != nil {
		t.Fatal(err)
	}
	r, ok := repoid.ByID(rs, id)
	if !ok {
		t.Fatalf("%s is not recorded", dir)
	}
	return r
}

func identOf(dir string) RepoIdent { return Open(dir).EnsureRepoID(context.Background()) }

// renamed moves dir to a neighbour called name.
func renamed(t *testing.T, dir, name string) string {
	t.Helper()
	to := filepath.Join(filepath.Dir(dir), name)
	if err := os.Rename(dir, to); err != nil {
		t.Fatal(err)
	}
	return to
}

// namedRepo is a one-commit repository at <temp>/<name>.
func namedRepo(t *testing.T, name string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, name)
	if err := os.Rename(cleanDir(t), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFirstOpenRecordsID(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	got := identOf(dir)
	if got.ID == "" || got.MovedFrom != "" || got.Taken {
		t.Fatalf("ident = %+v", got)
	}
	r := recorded(t, dir)
	if r.ID != got.ID || !model.SamePath(r.Path, dir) || !model.SamePath(r.Common, filepath.Join(dir, ".git")) {
		t.Fatalf("record = %+v", r)
	}
	if again := identOf(dir); again != got {
		t.Fatalf("second open = %+v, want %+v", again, got)
	}
}

func TestRenamedReportsOldPath(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	first := identOf(dir)
	to := renamed(t, dir, "new")
	for range 2 { // asking changes nothing: it is reported until it is answered
		got := identOf(to)
		if got.ID != first.ID || !model.SamePath(got.MovedFrom, dir) || got.Taken {
			t.Fatalf("ident = %+v", got)
		}
	}
	if r := recorded(t, to); !model.SamePath(r.Path, dir) {
		t.Fatalf("the old path was forgotten: %+v", r)
	}
}

func TestCopyGetsNewID(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	first := identOf(dir)
	cp := filepath.Join(filepath.Dir(dir), "copy")
	if err := os.CopyFS(cp, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	got := identOf(cp)
	if got.ID == "" || got.ID == first.ID || got.MovedFrom != "" || got.Taken {
		t.Fatalf("copy's ident = %+v, original's ID %s", got, first.ID)
	}
	if r := recorded(t, dir); r.ID != first.ID || !model.SamePath(r.Path, dir) {
		t.Fatalf("the original's record changed: %+v", r)
	}
}

func TestOldPathTakenByAnother(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	identOf(dir)
	to := renamed(t, dir, "new")
	if err := os.Rename(cleanDir(t), dir); err != nil {
		t.Fatal(err)
	}
	got := identOf(to)
	if !got.Taken || !model.SamePath(got.MovedFrom, dir) {
		t.Fatalf("ident = %+v", got)
	}
}

func TestAcceptRepoPath(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	identOf(dir)
	to := renamed(t, dir, "new")
	svc := Open(to)
	if got := svc.EnsureRepoID(context.Background()); got.MovedFrom == "" {
		t.Fatal("not reported")
	}
	if err := svc.AcceptRepoPath(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := svc.EnsureRepoID(context.Background()); got.MovedFrom != "" {
		t.Fatalf("still reported after accepting: %+v", got)
	}
	if r := recorded(t, to); !model.SamePath(r.Path, to) {
		t.Fatalf("record = %+v", r)
	}
}

func TestLinkedWorktreeRecordsMain(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	wt := filepath.Join(filepath.Dir(dir), "side")
	gitRunDir(t, dir, "", "worktree", "add", "-q", "-b", "side", wt)
	identOf(wt)
	if r := recorded(t, dir); !model.SamePath(r.Path, dir) {
		t.Fatalf("record = %+v", r)
	}
}

func TestReadOnlyGitDirIsSilent(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a permission refusal")
	}
	dir := namedRepo(t, "old")
	git := filepath.Join(dir, ".git")
	if err := os.Chmod(git, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(git, 0o755) })
	if got := identOf(dir); got != (RepoIdent{}) {
		t.Fatalf("ident = %+v", got)
	}
}

func TestSymlinkSpellingIsNoMove(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege")
	}
	dir := namedRepo(t, "old")
	id := identOf(dir).ID
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	// The recorded spelling is another name of the same folder (a symlink, or
	// a case-only rename where the filesystem folds case).
	if err := repoid.Put(RepoIDsPath(), repoid.Record{ID: id, Path: link, Common: filepath.Join(link, ".git")}); err != nil {
		t.Fatal(err)
	}
	if got := identOf(dir); got.ID != id || got.MovedFrom != "" {
		t.Fatalf("ident = %+v, want the same ID and no move", got)
	}
}

func TestRepoHealthCarriesMovedFrom(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	if _, err := Open(dir).RepoHealth(context.Background()); err != nil {
		t.Fatal(err)
	}
	h, err := Open(renamed(t, dir, "new")).RepoHealth(context.Background())
	if err != nil || !model.SamePath(h.MovedFrom, dir) || h.OldPathTaken {
		t.Fatalf("health = %q %v, %v", h.MovedFrom, h.OldPathTaken, err)
	}
}
