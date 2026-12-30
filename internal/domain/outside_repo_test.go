package domain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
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

// The wording is git's, so check the real thing too.
func TestOutsideRepositoryRealGit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := OpenTUI(dir).TopLevel(context.Background()); !OutsideRepository(err) {
		t.Errorf("a plain folder: %v", err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: /nowhere/.git/worktrees/y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenTUI(broken).TopLevel(context.Background()); err == nil || OutsideRepository(err) {
		t.Errorf("a broken linked worktree: %v", err)
	}
}
