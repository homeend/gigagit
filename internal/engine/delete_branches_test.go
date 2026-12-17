package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// askLog answers decisions from a map and keeps every request it was asked.
type askLog struct {
	answers map[string]string
	reqs    []DecisionRequest
}

func (a *askLog) Decide(ctx context.Context, req DecisionRequest) (DecisionResponse, error) {
	a.reqs = append(a.reqs, req)
	return MapDecider(a.answers).Decide(ctx, req)
}

func (a *askLog) ids() []string {
	var out []string
	for _, r := range a.reqs {
		out = append(out, r.ID)
	}
	return out
}

// promptLines are the name rows of a list question.
func promptHas(req DecisionRequest, line string) bool {
	return slices.Contains(strings.Split(req.Prompt, "\n"), line)
}

func deleteAll(force string) *askLog {
	return &askLog{answers: map[string]string{"delete-branches": "delete", "branches-unmerged": force}}
}

func wantBranches(t *testing.T, dir string, gone, kept []string) {
	t.Helper()
	for _, b := range gone {
		if branchExists(t, dir, b) {
			t.Errorf("%s still exists", b)
		}
	}
	for _, b := range kept {
		if !branchExists(t, dir, b) {
			t.Errorf("%s is gone", b)
		}
	}
}

func TestDeleteBranchesMerged(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	gitIn(t, dir, "branch", "b")
	ask := deleteAll("keep")
	res, err := DeleteBranches{Names: []string{"a", "b"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a", "b"}, []string{"main"})
	if !slices.Equal(ask.ids(), []string{"delete-branches"}) {
		t.Fatalf("asked %v", ask.ids())
	}
	if !slices.Equal(ask.reqs[0].Options, []string{"abort", "delete"}) {
		t.Fatalf("options %v", ask.reqs[0].Options)
	}
	if res.Summary != "deleted 2 branches" || !res.Changed {
		t.Fatalf("result %+v", res)
	}
}

func TestDeleteBranchesUnmergedAskedOnce(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	unmergedBranch(t, dir, "x")
	unmergedBranch(t, dir, "y")
	ask := deleteAll("force-delete")
	res, err := DeleteBranches{Names: []string{"x", "a", "y"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a", "x", "y"}, nil)
	if !slices.Equal(ask.ids(), []string{"delete-branches", "branches-unmerged"}) {
		t.Fatalf("asked %v", ask.ids())
	}
	q := ask.reqs[1]
	if !promptHas(q, "x") || !promptHas(q, "y") || promptHas(q, "a") {
		t.Fatalf("unmerged prompt: %q", q.Prompt)
	}
	if !slices.Equal(q.Options, []string{"keep", "force-delete"}) {
		t.Fatalf("options %v", q.Options)
	}
	if res.Summary != "deleted 3 branches" {
		t.Fatalf("summary %q", res.Summary)
	}
}

func TestDeleteBranchesUnmergedKept(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	unmergedBranch(t, dir, "x")
	unmergedBranch(t, dir, "y")
	res, err := DeleteBranches{Names: []string{"a", "x", "y"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: deleteAll("keep")})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a"}, []string{"x", "y"})
	if !res.Changed || res.Summary != "deleted 1 branch; kept x, y (not fully merged)" {
		t.Fatalf("result %+v", res)
	}
}

func TestDeleteBranchesSkipsCheckedOut(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	addWorktree(t, dir, "wt", "wt-multi")
	ask := deleteAll("keep")
	res, err := DeleteBranches{Names: []string{"main", "a", "wt"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a"}, []string{"main", "wt"})
	if p := ask.reqs[0].Prompt; !strings.Contains(p, "Skipped, checked out in a worktree:\nmain\nwt") || !strings.HasPrefix(p, "Delete 1 branch?\n\na\n") {
		t.Fatalf("prompt %q", p)
	}
	if res.Summary != "deleted 1 branch; skipped main, wt (checked out)" {
		t.Fatalf("summary %q", res.Summary)
	}
}

func TestDeleteBranchesSkipsRebaseHeld(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	wt := addWorktree(t, dir, "r", "wt-held")
	write := func(d, s string) {
		if err := os.WriteFile(filepath.Join(d, "README.md"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, d, "commit", "-am", s)
	}
	write(wt, "theirs\n")
	write(dir, "ours\n")
	if err := exec.Command("git", "-C", wt, "-c", "user.name=t", "-c", "user.email=t@t", "rebase", "main").Run(); err == nil {
		t.Fatal("setup: the rebase must stop on a conflict")
	}
	ask := deleteAll("force-delete")
	res, err := DeleteBranches{Names: []string{"a", "r"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a"}, []string{"r"})
	if !strings.HasSuffix(res.Summary, "; skipped r (checked out)") || len(ask.reqs) != 1 {
		t.Fatalf("summary %q, asked %v", res.Summary, ask.ids())
	}
}

func TestDeleteBranchesNothingToDelete(t *testing.T) {
	t.Parallel()
	_, repo := newRepo(t)
	ask := deleteAll("keep")
	_, err := DeleteBranches{Names: []string{"main"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err == nil || !strings.Contains(err.Error(), "checked out") || len(ask.reqs) != 0 {
		t.Fatalf("err %v, asked %v", err, ask.ids())
	}
}

func TestDeleteBranchesMissingReported(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	ask := deleteAll("force-delete")
	res, err := DeleteBranches{Names: []string{"a", "ghost"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a"}, nil)
	if res.Summary != "deleted 1 branch; no such branch: ghost" || len(ask.reqs) != 1 {
		t.Fatalf("summary %q, asked %v", res.Summary, ask.ids())
	}
}

func TestDeleteBranchesOneFailureGoesOn(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	for _, b := range []string{"a", "b", "c"} {
		gitIn(t, dir, "branch", b)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", "b.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ask := deleteAll("force-delete")
	res, err := DeleteBranches{Names: []string{"a", "b", "c"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil {
		t.Fatal(err)
	}
	wantBranches(t, dir, []string{"a", "c"}, []string{"b"})
	// b is merged: a lock is not "not fully merged", so nothing is asked.
	if !slices.Equal(ask.ids(), []string{"delete-branches"}) {
		t.Fatalf("asked %v", ask.ids())
	}
	if !res.Changed || !strings.HasPrefix(res.Summary, "deleted 2 branches; not deleted: b (") || !strings.Contains(res.Summary, "b.lock") || strings.Contains(res.Summary, "\n") {
		t.Fatalf("result %+v", res)
	}
}

// Nothing deleted because git cannot write: the op fails with git's own
// error, so a frontend can tell a stale lock and offer to remove it.
func TestDeleteBranchesAllFail(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	unmergedBranch(t, dir, "x")
	for _, b := range []string{"a", "x"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", b+".lock"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ask := deleteAll("force-delete")
	res, err := DeleteBranches{Names: []string{"a", "x"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err == nil || !strings.Contains(err.Error(), "a.lock") || res.Changed {
		t.Fatalf("result %+v, err %v", res, err)
	}
	if len(ask.reqs) != 2 || !promptHas(ask.reqs[1], "x") || promptHas(ask.reqs[1], "a") {
		t.Fatalf("only x is unmerged; asked %+v", ask.reqs)
	}
}

// Merged into HEAD but not into its upstream: git refuses that one, and it
// must be asked about, not reported as a failure.
func TestDeleteBranchesUnmergedToUpstream(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "base")
	unmergedBranch(t, dir, "x")
	gitIn(t, dir, "merge", "-q", "x")
	gitIn(t, dir, "branch", "--set-upstream-to=base", "x")
	ask := deleteAll("keep")
	res, err := DeleteBranches{Names: []string{"x"}}.Run(context.Background(), OpDeps{Repo: repo, Decider: ask})
	if err != nil || len(ask.reqs) != 2 || res.Summary != "no branch deleted; kept x (not fully merged)" {
		t.Fatalf("result %+v, err %v, asked %v", res, err, ask.ids())
	}
}

func TestDeleteBranchesAbort(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	res, err := DeleteBranches{Names: []string{"a"}}.Run(context.Background(),
		OpDeps{Repo: repo, Decider: MapDecider{"delete-branches": "abort"}})
	if err != nil || res.Changed || res.Summary != "cancelled" {
		t.Fatalf("result %+v, err %v", res, err)
	}
	wantBranches(t, dir, nil, []string{"a"})
}

func TestDeleteBranchesUnmergedDeciderError(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	unmergedBranch(t, dir, "x")
	res, err := DeleteBranches{Names: []string{"a", "x"}}.Run(context.Background(),
		OpDeps{Repo: repo, Decider: MapDecider{"delete-branches": "delete"}})
	if !errors.Is(err, ErrDecisionRequired) || !res.Changed {
		t.Fatalf("result %+v, err %v", res, err)
	}
	wantBranches(t, dir, []string{"a"}, []string{"x"})
}

func TestDeleteBranchesRestorable(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	unmergedBranch(t, dir, "x")
	deps := OpDeps{Repo: repo, Versions: VersionsPolicy{Enabled: true, MaxAgeDays: 90, Format: 1}, Decider: deleteAll("force-delete")}
	if _, err := (DeleteBranches{Names: []string{"a", "x"}}).Run(context.Background(), deps); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", dir, "for-each-ref", "--format=%(refname)").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"a", "x"} {
		found := false
		for _, ref := range strings.Fields(string(out)) {
			found = found || strings.Contains(ref, "/"+b+"/") && strings.Contains(ref, "delete-branch")
		}
		if !found {
			t.Errorf("no delete-branch version of %s in\n%s", b, out)
		}
	}
}

func TestDeleteBranchesDuplicatesAndEmpty(t *testing.T) {
	t.Parallel()
	dir, repo := newRepo(t)
	gitIn(t, dir, "branch", "a")
	res, err := DeleteBranches{Names: []string{"a", "a", ""}}.Run(context.Background(), OpDeps{Repo: repo, Decider: deleteAll("keep")})
	if err != nil || res.Summary != "deleted 1 branch" {
		t.Fatalf("result %+v, err %v", res, err)
	}
	wantBranches(t, dir, []string{"a"}, nil)
	if _, err := (DeleteBranches{}).Run(context.Background(), OpDeps{Repo: repo}); err == nil || err.Error() != "delete branches: no branches named" {
		t.Fatalf("err %v", err)
	}
}
