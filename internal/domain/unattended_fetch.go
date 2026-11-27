package domain

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/repogate"
)

// ErrFetchYielded is FetchUnattended's result when an operation needed the
// repository and the fetch was cancelled to let it through.
var ErrFetchYielded = errors.New("background fetch gave way to an operation")

// ErrFetchRunning is FetchUnattended's result when this repository already
// has an unattended fetch in flight (from any frontend in the process).
var ErrFetchRunning = errors.New("a background fetch of this repository is already running")

// errRepoBusy is execute's refusal for the unattended fetch when the
// repository is held or waited for: the fetch does not queue.
var errRepoBusy = errors.New("the repository is busy")

// unattendedFetchBudget bounds one unattended fetch: a stalled remote must
// not hold the repository's fetch slot (and the "fetch" marker) for good.
const unattendedFetchBudget = 10 * time.Minute

// unattendedFetches holds the cancel of the one unattended fetch in flight
// per repository: *repogate.Gate → context.CancelCauseFunc. The gate is the
// repository's identity in this process (one per git common dir), so every
// Service of every worktree of a repository meets here.
var unattendedFetches sync.Map

// FetchUnattended fetches all remotes for nobody in particular — on start, on
// a timer, for a sleeping workspace member. It is the ONE way a frontend
// fetches without the user asking, because of what it promises:
//
//   - It never makes anything wait. It takes the repository only when it is
//     free (never as a queued writer, which would stall reads behind it); it
//     holds a ref-write reservation, which reads overlap; any Execute that
//     needs more cancels it first (yieldUnattendedFetch); and it cancels
//     itself the moment anyone waits behind it (an operation escalating to
//     the tree mid-run never passes the Execute check). Cancelled, git and
//     its helpers are terminated as a group, so the repository frees at
//     once. The caller gets ErrFetchYielded and may try again later.
//   - It has no side effect a user would notice (engine.Fetch.Unattended: no
//     auto maintenance, no credential window, no config repair).
//   - One per repository at a time (ErrFetchRunning), for at most
//     unattendedFetchBudget.
func (s *Service) FetchUnattended(ctx context.Context) error {
	gate := s.gateFor(ctx)
	tctx, stopTimer := context.WithTimeout(ctx, unattendedFetchBudget)
	defer stopTimer()
	fctx, cancel := context.WithCancelCause(tctx)
	defer cancel(nil)
	if _, running := unattendedFetches.LoadOrStore(gate, cancel); running {
		return ErrFetchRunning
	}
	defer unattendedFetches.Delete(gate)

	watched := make(chan struct{})
	defer close(watched)
	go func() { // anyone queued behind the fetch ends it
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-watched:
				return
			case <-t.C:
				for _, e := range gate.Queue() {
					if e.Waiting {
						cancel(ErrFetchYielded)
						return
					}
				}
			}
		}
	}()

	events := make(chan engine.Event, 8)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range events {
		}
	}()
	// Fetch does not fork, so an empty MapDecider (which errors on any
	// decision) is the right decider: nothing unattended ever answers one.
	_, err := s.execute(fctx, engine.Fetch{Unattended: true}, events, engine.MapDecider{}, true)
	close(events)
	<-drained
	if err != nil && errors.Is(context.Cause(fctx), ErrFetchYielded) {
		return ErrFetchYielded
	}
	return err
}

// FetchMayRetry reports whether an unattended fetch that ended with err did
// not really run — it gave way, found the repository busy, or was cancelled
// — so trying again later is right. A genuine failure (offline, no
// credentials, a remote that never answers) is not: retrying it would only
// repeat it.
func FetchMayRetry(err error) bool {
	return errors.Is(err, ErrFetchYielded) || errors.Is(err, ErrFetchRunning) ||
		errors.Is(err, errRepoBusy) || errors.Is(err, context.Canceled)
}

// yieldUnattendedFetch cancels the unattended fetch running on gate, if any.
// The cancel reaches git and its helpers as SIGTERM, so they release their
// lockfiles and the reservation the caller is about to ask for frees within
// moments.
func yieldUnattendedFetch(gate *repogate.Gate) {
	if c, ok := unattendedFetches.Load(gate); ok {
		c.(context.CancelCauseFunc)(ErrFetchYielded)
	}
}

// startFetched is the set of repositories (by gate) whose fetch on start has
// run in this process — successfully or with a genuine failure.
var startFetched sync.Map

// FetchOnStart is the one unattended fetch a repository gets when a frontend
// opens it: at most once per repository per process, whichever Service of
// whichever worktree asks. ran reports whether THIS call fetched (true even
// when the fetch then failed for a real reason — it is not repeated). A fetch
// that did not really run (FetchMayRetry) leaves the repository unmarked and
// returns its error, so the caller may ask again later.
func (s *Service) FetchOnStart(ctx context.Context) (ran bool, err error) {
	gate := s.gateFor(ctx)
	if _, done := startFetched.Load(gate); done {
		return false, nil
	}
	if err = s.FetchUnattended(ctx); FetchMayRetry(err) {
		return false, err
	}
	startFetched.Store(gate, struct{}{})
	return true, err
}
