package domain

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/repos"
)

// goneRepo is a repository gg knew at dir and that is at now today.
func goneRepo(t *testing.T) (dir, now string) {
	t.Helper()
	dir = namedRepo(t, "old")
	identOf(dir)
	return dir, renamed(t, dir, "new")
}

func findMoved(t *testing.T, recent, dir string) RelinkSearch {
	t.Helper()
	got, err := FindMovedRepo(t.Context(), recent, dir)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
}

func TestFindSibling(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	if err := os.Rename(cleanDir(t), filepath.Join(filepath.Dir(dir), "another")); err != nil {
		t.Fatal(err)
	}
	got := findMoved(t, "", dir)
	if got.NoID || len(got.Candidates) != 1 {
		t.Fatalf("search = %+v", got)
	}
	c := got.Candidates[0]
	if !model.SamePath(c.Main, now) || !model.SamePath(c.Common, filepath.Join(now, ".git")) || !c.Certain || c.ParentGone {
		t.Fatalf("candidate = %+v", c)
	}
}

func TestFindInKnownRepos(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	far := filepath.Join(t.TempDir(), "far")
	if err := os.Rename(now, far); err != nil {
		t.Fatal(err)
	}
	recent := filepath.Join(t.TempDir(), "repos.toml")
	if err := repos.Touch(recent, far, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := findMoved(t, recent, dir); len(got.Candidates) != 1 || !model.SamePath(got.Candidates[0].Main, far) {
		t.Fatalf("search = %+v", got)
	}
	if got := findMoved(t, "", dir); len(got.Candidates) != 0 {
		t.Fatalf("found without the list: %+v", got)
	}
}

func TestFindSeveral(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	copyTree(t, now, filepath.Join(filepath.Dir(now), "copy"))
	if got := findMoved(t, "", dir); len(got.Candidates) != 2 || filepath.Base(got.Candidates[0].Main) != "copy" {
		t.Fatalf("search = %+v", got)
	}
}

func TestFindSkipsLinkedWorktree(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	gitRunDir(t, now, "", "worktree", "add", "-q", "-b", "x", filepath.Join(filepath.Dir(now), "wt"))
	if got := findMoved(t, "", dir); len(got.Candidates) != 1 || !model.SamePath(got.Candidates[0].Main, now) {
		t.Fatalf("search = %+v", got)
	}
}

func TestFindNone(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	if err := os.RemoveAll(now); err != nil {
		t.Fatal(err)
	}
	if got := findMoved(t, "", dir); got.NoID || len(got.Candidates) != 0 {
		t.Fatalf("search = %+v", got)
	}
}

func TestFindNoID(t *testing.T) {
	t.Parallel()
	dir := namedRepo(t, "old")
	renamed(t, dir, "new")
	if got := findMoved(t, "", dir); !got.NoID || len(got.Candidates) != 0 {
		t.Fatalf("search = %+v", got)
	}
}

func TestFindCancelled(t *testing.T) {
	t.Parallel()
	dir, _ := goneRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := FindMovedRepo(ctx, "", dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckTargetOtherID(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	other := namedRepo(t, "other")
	identOf(other)
	for p, certain := range map[string]bool{now: true, other: false} {
		c, err := CheckRelinkTarget(t.Context(), dir, p)
		if err != nil || c.Certain != certain || !model.SamePath(c.Main, p) {
			t.Errorf("%s: %+v, %v", p, c, err)
		}
	}
	if _, err := CheckRelinkTarget(t.Context(), dir, t.TempDir()); !errors.Is(err, ErrRelinkNotRepo) {
		t.Errorf("no repository: %v", err)
	}
}

// Whoever picks a linked worktree or a folder inside means its repository.
func TestCheckTargetInsideTheRepository(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	wt := filepath.Join(filepath.Dir(now), "wt")
	if out, err := exec.Command("git", "-C", now, "worktree", "add", "-q", "-b", "x", wt).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	sub := filepath.Join(now, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{wt, sub} {
		if c, err := CheckRelinkTarget(t.Context(), dir, p); err != nil || !c.Certain || !model.SamePath(c.Main, now) {
			t.Errorf("%s: %+v, %v", p, c, err)
		}
	}
}

func TestCheckTargetParentGone(t *testing.T) {
	t.Parallel()
	dir, now := goneRepo(t)
	far := filepath.Join(t.TempDir(), "far")
	if err := os.Rename(now, far); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	if c, err := CheckRelinkTarget(t.Context(), dir, far); err != nil || !c.Certain || !c.ParentGone {
		t.Fatalf("%+v, %v", c, err)
	}
}
