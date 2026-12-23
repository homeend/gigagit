package domain

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/git"
	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/observ"
)

func countedService(dir string) (*Service, *countingRunner) {
	r := newCountingRunner(gitexec.NewExecRunner("git", dir, observ.NewRing(50)))
	return New(&git.Repo{Runner: r}), r
}

func mustGit(t *testing.T, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=a", "-c", "user.email=a@b.c", "-c", "protocol.file.allow=always"}, args...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// mainLayouts are repositories by the shape of their git dir: the checkout to
// ask from, and whether the common dir alone names the main one.
func mainLayouts(t *testing.T) map[string]struct {
	dir   string
	quick bool
} {
	t.Helper()
	base := t.TempDir()
	at := func(p ...string) string { return filepath.Join(append([]string{base}, p...)...) }
	mustGit(t, "init", "-q", "-b", "main", at("plain"))
	mustGit(t, "-C", at("plain"), "commit", "-q", "--allow-empty", "-m", "one")
	mustGit(t, "-C", at("plain"), "worktree", "add", "-q", "-b", "feat/side", at("side"))
	mustGit(t, "-C", at("plain"), "worktree", "add", "-q", "--detach", at("det"))
	mustGit(t, "clone", "-q", "--bare", at("plain"), at("bare.git"))
	mustGit(t, "-C", at("bare.git"), "worktree", "add", "-q", at("bare-wt"), "main")
	mustGit(t, "clone", "-q", "--bare", at("plain"), at("hidden", ".git"))
	mustGit(t, "-C", at("hidden", ".git"), "worktree", "add", "-q", at("hidden", "main"), "main")
	mustGit(t, "clone", "-q", "--separate-git-dir", at("gitdata"), at("plain"), at("separate"))
	mustGit(t, "clone", "-q", at("plain"), at("super"))
	mustGit(t, "-C", at("super"), "submodule", "add", "-q", at("plain"), "sub")
	type l = struct {
		dir   string
		quick bool
	}
	return map[string]l{
		"main checkout": {at("plain"), true}, "linked": {at("side"), true}, "detached": {at("det"), true},
		"bare": {at("bare-wt"), false}, "bare in .git": {at("hidden", "main"), true},
		"separate git dir": {at("separate"), false}, "submodule": {at("super", "sub"), false},
	}
}

// The main checkout's path is the first entry of git's worktree list, whatever
// the repository looks like; most need no list for it.
func TestMainPathIsTheListsFirst(t *testing.T) {
	t.Parallel()
	for name, l := range mainLayouts(t) {
		svc, r := countedService(l.dir)
		got := svc.mainPath(t.Context())
		if quick := r.count("git worktree list") == 0; quick != l.quick {
			t.Errorf("%s: no list = %v, want %v", name, quick, l.quick)
		}
		wts, err := svc.Worktrees(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got != wts[0].Path {
			t.Errorf("%s: main path %q, git's list says %q", name, got, wts[0].Path)
		}
	}
}

// What a session's start asks about its place — the repository's name, the
// main checkout, the branch, the settings — comes without a worktree list,
// which walks every worktree, and is what the list says.
func TestSessionPlaceNeedsNoWorktreeList(t *testing.T) {
	t.Parallel()
	for name, l := range mainLayouts(t) {
		if !l.quick || name == "bare in .git" {
			continue
		}
		svc, r := countedService(l.dir)
		got := svc.sessionPlaceOf(t.Context(), l.dir)
		repo := svc.sessionRepo(t.Context(), l.dir)
		svc.sessionHistoryOff(t.Context())
		if _, _, err := svc.RepoConfigPaths(t.Context()); err != nil {
			t.Error(err)
		}
		if n := r.count("git worktree list"); n != 0 {
			t.Errorf("%s: %d worktree lists", name, n)
		}
		wts, err := svc.Worktrees(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		want := agenthist.Place{RepoPath: wts[0].Path, RepoName: filepath.Base(wts[0].Path), Worktree: l.dir}
		for _, w := range wts {
			if SameCheckout(w.Path, l.dir) {
				want.Branch = w.HeldBranch()
			}
		}
		if got != want || repo != want.RepoName {
			t.Errorf("%s: %+v (%s), want %+v", name, got, repo, want)
		}
	}
}

// Asked through a symlink the main path is still the list's spelling: the
// private config file is found by it.
func TestMainPathThroughASymlink(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege")
	}
	l := mainLayouts(t)["linked"]
	link := filepath.Join(t.TempDir(), "link")
	if out, err := exec.Command("ln", "-s", filepath.Dir(l.dir), link).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	svc, _ := countedService(filepath.Join(link, "side"))
	wts, err := svc.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.mainPath(t.Context()); got != wts[0].Path {
		t.Errorf("%q, the list says %q", got, wts[0].Path)
	}
}
