package web

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
)

func startFetchHub(cfg config.RefreshConfig, ran bool, err *atomic.Pointer[error]) (*liveHub, *atomic.Int32) {
	var calls atomic.Int32
	h := newLiveHub(cfg, false, nil)
	h.startFetch = func(*domain.Service, context.Context) (bool, error) {
		calls.Add(1)
		if err != nil {
			if e := err.Load(); e != nil {
				return false, *e
			}
		}
		return ran, nil
	}
	return h, &calls
}

func waitSettled(t *testing.T, h *liveHub) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.mu.Lock()
		busy := h.startFetching
		h.mu.Unlock()
		if !busy {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the fetch on start never settled")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The page's repository is fetched once, with auto-refresh OFF, and the page
// is told what remote refs feed.
func TestLiveFetchOnStartRunsOnceAndTellsThePage(t *testing.T) {
	t.Parallel()
	h, calls := startFetchHub(config.RefreshConfig{Enabled: false}, true, nil)
	defer h.close()
	ch, cancel := h.subscribe()
	defer cancel()

	h.tickOnce(nil)
	m, ok := recvLive(t, ch, 2*time.Second)
	if !ok || len(m.Changed) != 3 {
		t.Fatalf("the page was not told to re-read after the fetch: %+v %v", m, ok)
	}
	waitSettled(t, h)
	h.tickOnce(nil)
	h.tickOnce(nil)
	waitSettled(t, h)
	if calls.Load() != 1 {
		t.Fatalf("fetched %d times, want once", calls.Load())
	}
}

func TestLiveFetchOnStartOff(t *testing.T) {
	t.Parallel()
	h, calls := startFetchHub(config.RefreshConfig{Enabled: true, DisableFetchOnStart: true}, true, nil)
	defer h.close()
	h.tickOnce(nil)
	waitSettled(t, h)
	if calls.Load() != 0 {
		t.Fatal("fetched with the option off")
	}
}

// A fetch that gave way is asked again on a later tick and says nothing to
// the page; one that then runs settles it.
func TestLiveFetchOnStartRetriesAYield(t *testing.T) {
	t.Parallel()
	var err atomic.Pointer[error]
	yielded := error(domain.ErrFetchYielded)
	err.Store(&yielded)
	h, calls := startFetchHub(config.RefreshConfig{}, true, &err)
	defer h.close()
	ch, cancel := h.subscribe()
	defer cancel()

	h.tickOnce(nil)
	waitSettled(t, h)
	if m, ok := recvLive(t, ch, 50*time.Millisecond); ok {
		t.Fatalf("a fetch that did not run told the page to re-read: %+v", m)
	}
	err.Store(nil)
	h.tickOnce(nil)
	if _, ok := recvLive(t, ch, 2*time.Second); !ok {
		t.Fatal("the retry did not run")
	}
	waitSettled(t, h)

	// A genuine failure is not repeated.
	failed := errors.New("fatal: unable to access remote")
	var ferr atomic.Pointer[error]
	ferr.Store(&failed)
	f, fcalls := startFetchHub(config.RefreshConfig{}, true, &ferr)
	defer f.close()
	f.tickOnce(nil)
	waitSettled(t, f)
	f.tickOnce(nil)
	waitSettled(t, f)
	if fcalls.Load() != 1 || calls.Load() != 2 {
		t.Fatalf("failure asked %d× (want 1), yield path asked %d× (want 2)", fcalls.Load(), calls.Load())
	}
}
