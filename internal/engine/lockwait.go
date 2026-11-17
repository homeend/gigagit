package engine

import (
	"context"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/git"
)

// lockWaitBudget bounds how long a step waits out another process's git
// lock. Another git (an IDE's or an agent's `git status`, a terminal) takes
// index.lock for a moment, and on a very large checkout that moment can last
// seconds. A lock still held after the budget is reported as git's own lock
// error. Tests shorten it.
var lockWaitBudget = 15 * time.Second

// lockWaitMaxDelay caps the pause between attempts.
const lockWaitMaxDelay = 500 * time.Millisecond

// lockWaiter waits out other processes' git locks in one worktree for one
// op run; the first wait emits one Progress so the frontend shows why the
// op pauses.
type lockWaiter struct {
	deps      OpDeps
	where     string // the worktree, shown in the Progress
	announced bool
}

// pause sleeps delay (capped at the deadline) and returns the next delay;
// false when ctx ended.
func (w *lockWaiter) pause(ctx context.Context, delay time.Duration, deadline time.Time) (time.Duration, bool) {
	if !w.announced {
		w.deps.emit(ctx, Progress{Step: "waiting for a git lock", Detail: w.where})
		w.announced = true
	}
	t := time.NewTimer(min(delay, time.Until(deadline)))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return delay, false
	case <-t.C:
	}
	return min(delay*2, lockWaitMaxDelay), true
}

// retry runs step, and while git refuses it because index.lock exists runs
// it again after a short, growing pause, until lockWaitBudget is spent or
// ctx ends (then ctx's error). index.lock only: reset, switch, add and
// commit take it FIRST, so that refusal changes nothing (no tree write, no
// commit hook); a HEAD.lock or ref lock refuses after the tree or the hooks
// ran, and a re-run there is not the same step.
func (w *lockWaiter) retry(ctx context.Context, step func() error) error {
	deadline := time.Now().Add(lockWaitBudget)
	delay := 25 * time.Millisecond
	for {
		err := step()
		if err == nil || !isIndexLockError(err) || !time.Now().Before(deadline) {
			return err
		}
		var ok bool
		if delay, ok = w.pause(ctx, delay, deadline); !ok {
			return ctx.Err()
		}
	}
}

// isIndexLockError: git refused because index.lock exists.
func isIndexLockError(err error) bool {
	return git.IsLockError(err) && strings.Contains(err.Error(), "index.lock")
}

// clear waits until gitDir holds none of the lockfiles git.LockFiles probes,
// or deadline passes: the stat-level twin of retry for the up-front checks
// that refuse a locked worktree. True = no lock at the last probe.
func (w *lockWaiter) clear(ctx context.Context, gitDir string, deadline time.Time) bool {
	delay := 25 * time.Millisecond
	for len(git.LockFiles(gitDir)) > 0 {
		if !time.Now().Before(deadline) {
			return false
		}
		var ok bool
		if delay, ok = w.pause(ctx, delay, deadline); !ok {
			return false
		}
	}
	return true
}
