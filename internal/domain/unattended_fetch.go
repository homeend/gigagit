package domain

import (
	"context"
	"errors"
	"sync"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/repogate"
)

// ErrFetchYielded is FetchUnattended's result when an operation needed the
// repository and the fetch was cancelled to let it through.
var ErrFetchYielded = errors.New("background fetch gave way to an operation")

// ErrFetchRunning is FetchUnattended's result when this repository already
// has an unattended fetch in flight (from any frontend in the process).
var ErrFetchRunning = errors.New("a background fetch of this repository is already running")

// unattendedFetches holds the cancel of the one unattended fetch in flight
// per repository: *repogate.Gate → context.CancelCauseFunc. The gate is the
// repository's identity in this process (one per git common dir), so every
// Service of every worktree of a repository meets here.
var unattendedFetches sync.Map

// FetchUnattended fetches all remotes for nobody in particular — on start, on
// a timer, for a sleeping workspace member. It is the ONE way a frontend
// fetches without the user asking, because of what it promises:
//
//   - It never makes an operation wait. It holds a ref-write reservation,
//     which reads overlap, and any Execute that needs more cancels it first
//     (yieldUnattendedFetch) — the caller gets ErrFetchYielded and may try
//     again later.
//   - It has no side effect a user would notice (engine.Fetch.Unattended: no
//     auto maintenance, no credential window).
//   - One per repository at a time (ErrFetchRunning).
func (s *Service) FetchUnattended(ctx context.Context) error {
	gate := s.gateFor(ctx)
	fctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if _, running := unattendedFetches.LoadOrStore(gate, cancel); running {
		return ErrFetchRunning
	}
	defer unattendedFetches.Delete(gate)

	events := make(chan engine.Event, 8)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range events {
		}
	}()
	// Fetch does not fork, so an empty MapDecider (which errors on any
	// decision) is the right decider: nothing unattended ever answers one.
	_, err := s.execute(fctx, engine.Fetch{Unattended: true}, events, engine.MapDecider{}, false)
	close(events)
	<-drained
	if err != nil && errors.Is(context.Cause(fctx), ErrFetchYielded) {
		return ErrFetchYielded
	}
	return err
}

// FetchMayRetry reports whether an unattended fetch that ended with err did
// not really run — it gave way, was refused, or was cancelled — so trying
// again later is right. A genuine failure (offline, no credentials) is not:
// retrying it would only repeat it.
func FetchMayRetry(err error) bool {
	var busy *repogate.BusyError
	return errors.Is(err, ErrFetchYielded) || errors.Is(err, ErrFetchRunning) ||
		errors.Is(err, context.Canceled) || errors.As(err, &busy)
}

// yieldUnattendedFetch cancels the unattended fetch running on gate, if any.
// The cancel reaches git as SIGTERM, so it releases its lockfiles and the
// reservation the caller is about to ask for frees within moments.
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
