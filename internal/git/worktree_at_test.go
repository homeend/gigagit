package git

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/observ"
)

// WorktreeAt says what git's own list says, from the files alone.
func TestWorktreeAtMatchesTheList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(at string, args ...string) error {
		out, err := exec.Command("git", append([]string{"-C", at, "-c", "user.name=a", "-c", "user.email=a@b.c"}, args...)...).CombinedOutput()
		t.Logf("%v: %s", args, out)
		return err
	}
	main, side, det, reb := filepath.Join(dir, "main"), filepath.Join(dir, "side"), filepath.Join(dir, "det"), filepath.Join(dir, "reb")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", main},
		{"-C", main, "commit", "-q", "--allow-empty", "-m", "one"},
		{"-C", main, "worktree", "add", "-q", "-b", "feat/side", side},
		{"-C", main, "worktree", "add", "-q", "--detach", det},
		{"-C", main, "worktree", "add", "-q", "-b", "reb", reb},
		{"-C", reb, "commit", "-q", "--allow-empty", "-m", "two"},
	} {
		if err := run(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	_ = run(reb, "rebase", "--force-rebase", "--exec", "false", "HEAD~1") // stops with the branch held
	wts, err := (&Repo{Runner: gitexec.NewExecRunner("git", main, observ.NewRing(50))}).Worktrees(t.Context())
	if err != nil || len(wts) != 4 {
		t.Fatal(wts, err)
	}
	rebasing := ""
	for _, want := range wts[1:] {
		rebasing += want.Rebasing
		got := WorktreeAt(want.Path)
		if want.Branch != "" {
			want.Head = "" // a branch's commit is not in the file
		}
		want.Paused, want.Conflicted = "", false
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	if rebasing != "reb" {
		t.Errorf("no paused rebase to compare: %q", rebasing)
	}
	if got := WorktreeAt(filepath.Join(dir, "none")); got.Branch != "" || got.Detached {
		t.Errorf("%+v", got)
	}
}
