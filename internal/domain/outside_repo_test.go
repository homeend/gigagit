package domain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/homeend/gigagit/internal/gitexec"
)

func TestOutsideRepository(t *testing.T) {
	t.Parallel()
	for msg, want := range map[string]bool{
		"rev-parse failed (exit 128): fatal: not a git repository (or any of the parent directories): .git": true,
		"fatal: not a git repository (or any parent up to mount point /)\nStopping at filesystem boundary":  true,
		"fatal: not a git repository: /x/.git/worktrees/y":                                                  false,
		"fatal: detected dubious ownership in repository at '/x'":                                           false,
		`exec: "git": executable file not found in $PATH`:                                                   false,
	} {
		if got := OutsideRepository(errors.New(msg)); got != want {
			t.Errorf("%q: got %v, want %v", msg, got, want)
		}
	}
	if OutsideRepository(nil) {
		t.Error("nil is no error")
	}
}

// A translated git would word the error so that OutsideRepository misses it.
func TestRepoRootAsksInEnglish(t *testing.T) {
	t.Parallel()
	f := gitexec.NewFakeRunner()
	f.SetResponse("git rev-parse (toplevel)", gitexec.Result{Stdout: "/r\n"})
	if _, err := repoRoot(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 1 || !slices.Contains(f.Calls[0].Env, "LC_ALL=C") {
		t.Fatalf("calls: %+v", f.Calls)
	}
}

// The wording is git's, so check the real thing too.
func TestOutsideRepositoryRealGit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := RepoRoot(context.Background(), dir); !OutsideRepository(err) {
		t.Errorf("a plain folder: %v", err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: /nowhere/.git/worktrees/y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RepoRoot(context.Background(), broken); err == nil || OutsideRepository(err) {
		t.Errorf("a broken linked worktree: %v", err)
	}
}
