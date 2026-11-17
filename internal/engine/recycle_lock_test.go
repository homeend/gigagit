package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/git"
	"github.com/homeend/gigagit/internal/wtguard"
)

// Another process's git (an IDE's or an agent's `git status`) takes the
// target worktree's index.lock for a moment. The recycle's own lock check
// runs before the dirty prompt, so the lock can appear while the user
// answers it, or between the op's own steps.

// lockTarget creates the target worktree's index.lock, the way a foreign
// `git status` holds it.
func lockTarget(t *testing.T, wt string) string {
	t.Helper()
	lock := filepath.Join(gitOut(t, wt, "rev-parse", "--absolute-git-dir"), "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return lock
}

// dirtyTarget leaves a modified tracked file and an untracked one.
func dirtyTarget(t *testing.T, wt string) {
	t.Helper()
	os.WriteFile(filepath.Join(wt, "README.md"), []byte("edit\n"), 0o644)
	os.WriteFile(filepath.Join(wt, "new.txt"), []byte("n\n"), 0o644)
}

// lockingDecider answers recycle.dirty with option after taking the target's
// index.lock; release > 0 removes it again after that long.
func lockingDecider(t *testing.T, wt, option string, release time.Duration) Decider {
	return DeciderFunc(func(_ context.Context, req DecisionRequest) (DecisionResponse, error) {
		if req.ID == RecycleDirtyDecisionID {
			lock := lockTarget(t, wt)
			if release > 0 {
				time.AfterFunc(release, func() { os.Remove(lock) })
			}
		}
		return DecisionResponse{Option: option}, nil
	})
}

func TestRecycleWorktreeDiscardWaitsOutAForeignLock(t *testing.T) {
	t.Parallel()
	_, deps, wt := recycleFixture(t)
	dirtyTarget(t, wt)
	deps.Decider = lockingDecider(t, wt, "discard", 300*time.Millisecond)
	var steps []string
	ch := make(chan Event, 64)
	deps.Events = ch
	res, err := RecycleWorktree{Dir: wt, Branch: "target"}.Run(context.Background(), deps)
	close(ch)
	for ev := range ch {
		if p, ok := ev.(Progress); ok {
			steps = append(steps, p.Step)
		}
	}
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(res.Summary, "; changes discarded") {
		t.Fatalf("summary = %q", res.Summary)
	}
	if got := gitOut(t, wt, "status", "--porcelain"); got != "" {
		t.Fatalf("worktree not clean:\n%s", got)
	}
	if got := wtHead(t, wt); got != "target" {
		t.Fatalf("worktree HEAD = %q, want target", got)
	}
	if !strings.Contains(strings.Join(steps, ","), "waiting for a git lock") {
		t.Fatalf("progress steps = %v, want the lock wait announced", steps)
	}
}

func TestRecycleWorktreeCommitWaitsOutAForeignLock(t *testing.T) {
	t.Parallel()
	_, deps, wt := recycleFixture(t)
	dirtyTarget(t, wt)
	deps.Decider = lockingDecider(t, wt, "commit", 300*time.Millisecond)
	if _, err := (RecycleWorktree{Dir: wt, Branch: "target", Now: fixedNow}).Run(context.Background(), deps); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := wtHead(t, wt); got != "target" {
		t.Fatalf("worktree HEAD = %q, want target", got)
	}
	if got := gitOut(t, wt, "log", "-1", "--format=%s", "a"); !strings.Contains(got, "recycle") {
		t.Fatalf("branch a tip = %q, want the recycle commit", got)
	}
}

// shortLockWait shrinks the wait for tests whose lock never goes away.
// Not parallel: it writes a package variable.
func shortLockWait(t *testing.T) {
	old := lockWaitBudget
	lockWaitBudget = 200 * time.Millisecond
	t.Cleanup(func() { lockWaitBudget = old })
}

// A reset git refuses must not be followed by the clean: that would delete
// the untracked files and keep the modified ones, a half-done discard.
func TestRecycleWorktreeLockedResetDiscardsNothing(t *testing.T) {
	shortLockWait(t)
	_, deps, wt := recycleFixture(t)
	dirtyTarget(t, wt)
	deps.Decider = lockingDecider(t, wt, "discard", 0)
	_, err := RecycleWorktree{Dir: wt, Branch: "target"}.Run(context.Background(), deps)
	if err == nil || !strings.Contains(err.Error(), "index.lock") {
		t.Fatalf("err = %v, want git's lock error", err)
	}
	if strings.Contains(err.Error(), "discarded") {
		t.Fatalf("err = %v, must not claim a discard", err)
	}
	if _, serr := os.Stat(filepath.Join(wt, "new.txt")); serr != nil {
		t.Fatal("the untracked file must survive a refused reset")
	}
	if got := wtHead(t, wt); got != "a" {
		t.Fatalf("worktree HEAD = %q, want a", got)
	}
}

// lockAfterClean is the target's GitOps with a foreign lock appearing right
// after the clean, so only the switch meets it.
type lockAfterClean struct {
	GitOps
	t  *testing.T
	wt string
}

func (l lockAfterClean) CleanUntracked(ctx context.Context, paths []string) error {
	err := l.GitOps.CleanUntracked(ctx, paths)
	lockTarget(l.t, l.wt)
	return err
}

// A switch refused after the discard says the changes are already gone, so
// a retry (which finds a clean tree and no prompt) is not a surprise.
func TestRecycleWorktreeLockedSwitchSaysDiscardHappened(t *testing.T) {
	shortLockWait(t)
	_, deps, wt := recycleFixture(t)
	dirtyTarget(t, wt)
	at := deps.RepoAt
	deps.RepoAt = func(d string) GitOps { return lockAfterClean{GitOps: at(d), t: t, wt: wt} }
	deps.Decider = MapDecider{RecycleDirtyDecisionID: "discard"}
	_, err := RecycleWorktree{Dir: wt, Branch: "target"}.Run(context.Background(), deps)
	if err == nil || !strings.Contains(err.Error(), "index.lock") {
		t.Fatalf("err = %v, want git's lock error", err)
	}
	if !strings.Contains(err.Error(), "changes already discarded") || !strings.Contains(err.Error(), "still on a") {
		t.Fatalf("err = %v, want it to say the discard happened and the worktree stayed on a", err)
	}
	if got := gitOut(t, wt, "status", "--porcelain"); got != "" {
		t.Fatalf("worktree not clean:\n%s", got)
	}
}

// A lock that stays (a stranded one) is still refused, once the wait is
// spent. Not parallel: shortLockWait.
func TestRecycleWorktreeRefusesAStrandedLock(t *testing.T) {
	shortLockWait(t)
	_, deps, wt := recycleFixture(t)
	lockTarget(t, wt)
	_, err := RecycleWorktree{Dir: wt, Branch: "target"}.Run(context.Background(), deps)
	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("err = %v", err)
	}
}

// A lock already there when the recycle starts, gone a moment later, is
// waited out by the up-front check instead of refused.
func TestRecycleWorktreeWaitsOutALockAtStart(t *testing.T) {
	t.Parallel()
	_, deps, wt := recycleFixture(t)
	dirtyTarget(t, wt)
	lock := lockTarget(t, wt)
	time.AfterFunc(300*time.Millisecond, func() { os.Remove(lock) })
	deps.Decider = MapDecider{RecycleDirtyDecisionID: "discard"}
	if _, err := (RecycleWorktree{Dir: wt, Branch: "target"}).Run(context.Background(), deps); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := wtHead(t, wt); got != "target" {
		t.Fatalf("worktree HEAD = %q, want target", got)
	}
}

// lockGuards is the composed guard set reduced to its git-lock guard (the
// domain one: a hard blocker while the target's git dir holds a lockfile).
func lockGuards(_ context.Context, t wtguard.Target) (wtguard.Report, error) {
	if locks := git.LockFiles(git.GitDirAt(t.Dir)); len(locks) > 0 {
		return wtguard.Report{Blockers: []wtguard.Blocker{{Reason: "git-lock", Detail: locks[0].Name, Hard: true}}}, nil
	}
	return wtguard.Report{}, nil
}

// The guards' git-lock blocker is a hard refusal, but a moment's lock is
// waited out and the guards asked again.
func TestRecycleWorktreeGuardWaitsOutALock(t *testing.T) {
	t.Parallel()
	_, deps, wt := recycleFixture(t)
	deps.Guards = lockGuards
	lock := lockTarget(t, wt)
	time.AfterFunc(300*time.Millisecond, func() { os.Remove(lock) })
	if _, err := (RecycleWorktree{Dir: wt, Branch: "target"}).Run(context.Background(), deps); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := wtHead(t, wt); got != "target" {
		t.Fatalf("worktree HEAD = %q, want target", got)
	}
}

// A lock that never goes away is still the guards' hard refusal.
// Not parallel: shortLockWait.
func TestRecycleWorktreeGuardRefusesAStrandedLock(t *testing.T) {
	shortLockWait(t)
	_, deps, wt := recycleFixture(t)
	deps.Guards = lockGuards
	lockTarget(t, wt)
	_, err := RecycleWorktree{Dir: wt, Branch: "target"}.Run(context.Background(), deps)
	if err == nil || !strings.Contains(err.Error(), "git-lock") {
		t.Fatalf("err = %v, want the git-lock refusal", err)
	}
}

// Only index.lock is retried: git takes it before touching anything, while
// a HEAD.lock refusal comes after the tree (or a commit's hooks) ran.
func TestLockWaiterRetriesOnlyIndexLock(t *testing.T) {
	t.Parallel()
	calls := 0
	headLock := errors.New("fatal: Unable to create '/r/.git/HEAD.lock': File exists.")
	err := (&lockWaiter{}).retry(context.Background(), func() error { calls++; return headLock })
	if err != headLock || calls != 1 {
		t.Fatalf("err = %v after %d calls, want the HEAD.lock error after 1", err, calls)
	}
}

// A cancelled wait reports the cancellation, not the lock (the TUI would
// otherwise offer to remove a lock the user never asked about).
func TestLockWaiterCancelReturnsCtxErr(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	indexLock := errors.New("fatal: Unable to create '/r/.git/index.lock': File exists.")
	err := (&lockWaiter{}).retry(ctx, func() error { cancel(); return indexLock })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
