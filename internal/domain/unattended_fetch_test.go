package domain

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/repogate"
)

// writeProbe is the cheapest op that needs the tree (Execute's default mode).
type writeProbe struct{}

func (writeProbe) Run(context.Context, engine.OpDeps) (engine.Result, error) {
	return engine.Result{}, nil
}

// readProbe only reads.
type readProbe struct{}

func (readProbe) LockMode() repogate.Mode { return repogate.Read }
func (readProbe) Run(context.Context, engine.OpDeps) (engine.Result, error) {
	return engine.Result{}, nil
}

// slowFetchRepo is a repo whose only remote takes ten seconds to answer, so a
// fetch of it is reliably in flight for the length of a test.
func slowFetchRepo(t *testing.T) (string, *Service) {
	t.Helper()
	dir, svc := newRealRepo(t)
	gitRun(t, dir, "config", "protocol.ext.allow", "always")
	gitRun(t, dir, "remote", "add", "slow", "ext::sleep 10")
	return dir, svc
}

// startUnattended runs FetchUnattended and waits until it holds the
// repository (its ref-write reservation is granted).
func startUnattended(t *testing.T, ctx context.Context, svc *Service) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- svc.FetchUnattended(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, e := range svc.gateFor(ctx).Queue() {
			if e.Label == "op Fetch" && !e.Waiting {
				return done
			}
		}
		select {
		case err := <-done:
			t.Fatalf("the fetch ended before it held the repository: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the fetch never held the repository")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func execProbe(svc *Service, op engine.Operation) (time.Duration, error) {
	events := make(chan engine.Event, 8)
	go func() {
		for range events {
		}
	}()
	start := time.Now()
	_, err := svc.Execute(context.Background(), op, events, engine.MapDecider{})
	close(events)
	return time.Since(start), err
}

// The promise: a fetch nobody asked for never makes an operation wait.
func TestUnattendedFetchYieldsToAWritingOp(t *testing.T) {
	t.Parallel()
	_, svc := slowFetchRepo(t)
	done := startUnattended(t, context.Background(), svc)

	took, err := execProbe(svc, writeProbe{})
	if err != nil {
		t.Fatalf("op: %v", err)
	}
	// Well under gitexec's 2 s cancel grace: git AND the helper holding its
	// pipes (the sleeping remote) must be terminated together.
	if took > time.Second {
		t.Fatalf("the op waited %v behind a background fetch", took)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrFetchYielded) {
			t.Fatalf("fetch = %v, want ErrFetchYielded", err)
		}
		if !FetchMayRetry(err) {
			t.Fatal("a yielded fetch must be retryable")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the fetch was not cancelled")
	}
}

// A read overlaps the fetch: it neither waits nor cancels it.
func TestUnattendedFetchSurvivesARead(t *testing.T) {
	t.Parallel()
	dir, svc := slowFetchRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := startUnattended(t, ctx, svc)

	took, err := execProbe(svc, readProbe{})
	if err != nil || took > 3*time.Second {
		t.Fatalf("read: %v after %v", err, took)
	}
	select {
	case err := <-done:
		t.Fatalf("a read ended the fetch: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	// One per repository — from another Service of the same repository too.
	_, other := newRealRepoAt(t, dir)
	if err := other.FetchUnattended(context.Background()); !errors.Is(err, ErrFetchRunning) {
		t.Fatalf("second fetch = %v, want ErrFetchRunning", err)
	}

	cancel()
	select {
	case err := <-done:
		if errors.Is(err, ErrFetchYielded) || !FetchMayRetry(err) {
			t.Fatalf("a cancelled fetch = %v, want a retryable non-yield error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the fetch ignored its context")
	}
}

func TestFetchMayRetry(t *testing.T) {
	t.Parallel()
	if FetchMayRetry(errors.New("fatal: unable to access remote")) {
		t.Fatal("a real failure must not be retried")
	}
	if !FetchMayRetry(errRepoBusy) {
		t.Fatal("a fetch refused because the repository is busy is retryable")
	}
	if FetchMayRetry(context.DeadlineExceeded) {
		t.Fatal("a remote that never answers must not be retried")
	}
}

// Once per repository per process: a second ask does nothing, from another
// Service of the same repository too; a fetch that gave way may be asked
// again, a genuine failure is not repeated.
func TestFetchOnStartRunsOncePerRepository(t *testing.T) {
	t.Parallel()
	dir, svc := newRealRepo(t) // no remote: `fetch --all` succeeds at once
	if ran, err := svc.FetchOnStart(context.Background()); !ran || err != nil {
		t.Fatalf("first = %v, %v; want ran", ran, err)
	}
	if ran, err := svc.FetchOnStart(context.Background()); ran || err != nil {
		t.Fatalf("second = %v, %v; want not ran", ran, err)
	}
	_, other := newRealRepoAt(t, dir)
	if ran, _ := other.FetchOnStart(context.Background()); ran {
		t.Fatal("another Service of the same repository fetched again")
	}
}

func TestFetchOnStartRetriesOnlyWhatDidNotRun(t *testing.T) {
	t.Parallel()
	_, svc := slowFetchRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := startUnattended(t, ctx, svc)
	// Refused behind the running fetch: not marked.
	if ran, err := svc.FetchOnStart(context.Background()); ran || !errors.Is(err, ErrFetchRunning) {
		t.Fatalf("behind a running fetch = %v, %v", ran, err)
	}
	cancel()
	<-done

	dir, broken := newRealRepo(t)
	gitRun(t, dir, "remote", "add", "gone", filepath.Join(dir, "no-such-remote"))
	if ran, err := broken.FetchOnStart(context.Background()); !ran || err == nil {
		t.Fatalf("a genuine failure = %v, %v; want ran with an error", ran, err)
	}
	if ran, err := broken.FetchOnStart(context.Background()); ran || err != nil {
		t.Fatalf("a genuine failure was repeated: %v, %v", ran, err)
	}
}

// escalateProbe starts on a ref-write reservation and then needs the tree —
// a background pull that turns out to need a merge. holding/release let a
// test act while it holds the repository.
type escalateProbe struct{ holding, release chan struct{} }

func (escalateProbe) LockMode() repogate.Mode { return repogate.RefWrite }
func (p escalateProbe) Run(ctx context.Context, deps engine.OpDeps) (engine.Result, error) {
	close(p.holding)
	<-p.release
	return engine.Result{}, deps.Escalate(ctx)
}

// The fetch never queues: with the repository held it is refused at once
// (a queued writer would stall every later read), retryably.
func TestUnattendedFetchNeverQueues(t *testing.T) {
	t.Parallel()
	_, svc := slowFetchRepo(t)
	p := escalateProbe{holding: make(chan struct{}), release: make(chan struct{})}
	opDone := make(chan error, 1)
	go func() { _, err := execProbe(svc, p); opDone <- err }()
	<-p.holding

	start := time.Now()
	err := svc.FetchUnattended(context.Background())
	if !FetchMayRetry(err) || errors.Is(err, ErrFetchYielded) || time.Since(start) > time.Second {
		t.Fatalf("fetch behind a holder = %v after %v, want an immediate retryable refusal", err, time.Since(start))
	}
	if took, err := execProbe(svc, readProbe{}); err != nil || took > time.Second {
		t.Fatalf("a read stalled behind the refused fetch: %v after %v", err, took)
	}
	close(p.release)
	if err := <-opDone; err != nil {
		t.Fatalf("op: %v", err)
	}
}

// An operation that only needs the tree MID-RUN (Escalate) never passes
// Execute's check; the fetch must still let it through, by noticing it wait.
func TestUnattendedFetchYieldsToAnEscalatingOp(t *testing.T) {
	t.Parallel()
	_, svc := slowFetchRepo(t)
	done := startUnattended(t, context.Background(), svc)
	p := escalateWaiter{}
	took, err := execProbe(svc, p)
	if err != nil {
		t.Fatalf("op: %v", err)
	}
	if took > time.Second {
		t.Fatalf("an escalating op waited %v behind a background fetch", took)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrFetchYielded) {
			t.Fatalf("fetch = %v, want ErrFetchYielded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the fetch was not cancelled")
	}
}

// escalateWaiter reads, then needs the tree: Execute's check does not fire
// for a read, so only the fetch's own watch can let it through.
type escalateWaiter struct{}

func (escalateWaiter) LockMode() repogate.Mode { return repogate.Read }
func (escalateWaiter) Run(ctx context.Context, deps engine.OpDeps) (engine.Result, error) {
	return engine.Result{}, deps.Escalate(ctx)
}
