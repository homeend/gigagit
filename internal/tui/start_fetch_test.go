package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
)

// stubStartFetch replaces the fetch itself: it records which services were
// asked and answers what the test sets.
type stubStartFetch struct {
	asked []*domain.Service
	ran   bool
	err   error
}

func withStartFetch(m Model, s *stubStartFetch) Model {
	m.startFetchRun = func(svc *domain.Service, _ context.Context) (bool, error) {
		s.asked = append(s.asked, svc)
		return s.ran, s.err
	}
	return m
}

// landStartFetch runs the launched command and feeds its answer back.
func landStartFetch(t *testing.T, m Model, cmd tea.Cmd, now time.Time) (Model, tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no fetch on start was launched")
	}
	msg, ok := cmd().(startFetchDoneMsg)
	if !ok {
		t.Fatal("the launched command is not the fetch on start")
	}
	return m.startFetchDone(msg, now)
}

func hasItem(q []refreshItem, it refreshItem) bool {
	for _, x := range q {
		if x == it {
			return true
		}
	}
	return false
}

// Opening a repository fetches it once: after the load, outside the
// background lane, and its landing re-reads what remote refs feed.
func TestStartFetchRunsOnceAfterLoad(t *testing.T) {
	t.Parallel()
	stub := &stubStartFetch{ran: true}
	m := withStartFetch(loadedModel(t), stub)
	t0 := time.Unix(4_000_000, 0)

	m, cmd := m.startFetchTick(t0)
	if cmd == nil || m.startFetchSvc != m.svc {
		t.Fatal("the first idle tick did not start the fetch")
	}
	if m.bgBusy {
		t.Fatal("the fetch on start took the background lane")
	}
	if m.startFetchHint() == "" || m.bgRefreshHint() == "" {
		t.Fatal("no status marker while the fetch runs")
	}
	if _, again := m.startFetchTick(t0.Add(time.Second)); again != nil {
		t.Fatal("a second fetch started while the first runs")
	}

	m, _ = landStartFetch(t, m, cmd, t0.Add(2*time.Second))
	if m.startFetchSvc != nil || m.bgRefreshHint() != "" {
		t.Fatal("the landed fetch still shows as running")
	}
	for _, it := range remoteMoveItems() {
		if !hasItem(m.bgQueue, it) {
			t.Fatalf("the landed fetch did not re-read %+v (the behind counts would stay stale)", it)
		}
	}
	if _, again := m.startFetchTick(t0.Add(time.Hour)); again != nil || len(stub.asked) != 1 {
		t.Fatalf("the repository was fetched again in the same session (asked %d×)", len(stub.asked))
	}
}

// Never during the first load (the option cannot be read yet), never beside
// a running operation, never when switched off.
func TestStartFetchHolds(t *testing.T) {
	t.Parallel()
	t0 := time.Unix(4_000_000, 0)
	for name, hold := range map[string]func(Model) Model{
		"loading":  func(m Model) Model { m.loading = true; return m },
		"running":  func(m Model) Model { m.running = true; return m },
		"disabled": func(m Model) Model { m.cfg.Refresh.DisableFetchOnStart = true; return m },
		"blocked":  func(m Model) Model { m.webActive = true; return m },
	} {
		stub := &stubStartFetch{ran: true}
		m := hold(withStartFetch(loadedModel(t), stub))
		if nm, cmd := m.startFetchTick(t0); cmd != nil || nm.startFetchSvc != nil {
			t.Fatalf("%s: a fetch started", name)
		}
	}
	// The control: the same model without a hold does fetch.
	if _, cmd := withStartFetch(loadedModel(t), &stubStartFetch{}).startFetchTick(t0); cmd == nil {
		t.Fatal("control: no fetch without a hold")
	}
}

// A fetch that gave way to an operation is tried again once things are
// quiet; a genuine failure is not repeated and re-reads nothing.
func TestStartFetchRetriesOnlyAYield(t *testing.T) {
	t.Parallel()
	t0 := time.Unix(4_000_000, 0)

	stub := &stubStartFetch{err: domain.ErrFetchYielded}
	m := withStartFetch(loadedModel(t), stub)
	m, cmd := m.startFetchTick(t0)
	m, _ = landStartFetch(t, m, cmd, t0)
	if len(m.bgQueue) != 0 {
		t.Fatal("a fetch that did not run re-read the lists")
	}
	if _, soon := m.startFetchTick(t0.Add(time.Second)); soon != nil {
		t.Fatal("retried at once (a hot loop behind a long operation)")
	}
	m.running = true
	if _, busy := m.startFetchTick(t0.Add(time.Minute)); busy != nil {
		t.Fatal("retried while the operation still runs")
	}
	m.running = false
	// A second yield waits longer than the first: a fetch restarts from nothing.
	m, cmd = m.startFetchTick(t0.Add(6 * time.Second))
	m, _ = landStartFetch(t, m, cmd, t0.Add(6*time.Second))
	if _, again := m.startFetchTick(t0.Add(6*time.Second + startFetchRetryPause + time.Second)); again != nil {
		t.Fatal("the pause did not grow after a second yield")
	}
	stub.ran, stub.err = true, nil
	m, cmd = m.startFetchTick(t0.Add(time.Minute))
	m, _ = landStartFetch(t, m, cmd, t0.Add(time.Minute))
	if len(stub.asked) != 3 || !hasItem(m.bgQueue, remoteMoveItems()[0]) {
		t.Fatalf("the retry did not run and land (asked %d×)", len(stub.asked))
	}

	fail := &stubStartFetch{ran: true, err: errors.New("fatal: unable to access remote")}
	f := withStartFetch(loadedModel(t), fail)
	f, cmd = f.startFetchTick(t0)
	f, _ = landStartFetch(t, f, cmd, t0)
	if len(f.bgQueue) != 0 {
		t.Fatal("a failed fetch re-read the lists")
	}
	if _, again := f.startFetchTick(t0.Add(time.Hour)); again != nil {
		t.Fatal("a genuine failure was repeated")
	}
}

// The heartbeat is what drives it — and a landed answer arrives as a message.
func TestStartFetchRidesTheHeartbeat(t *testing.T) {
	t.Parallel()
	stub := &stubStartFetch{ran: true}
	m := withStartFetch(loadedModel(t), stub)
	nm, _ := m.Update(heartbeatMsg{})
	m = nm.(Model)
	if m.startFetchSvc == nil {
		t.Fatal("the heartbeat did not start the fetch")
	}
	nm, _ = m.Update(startFetchDoneMsg{svc: m.startFetchSvc, ran: true})
	if m = nm.(Model); m.startFetchSvc != nil || !m.startFetchAsked[m.svc] {
		t.Fatal("the answer did not land through Update")
	}
	// Fetched already this session (through another worktree's service, or by
	// the hosted page): nothing ran here, but the lists are still re-read.
	fresh := withStartFetch(loadedModel(t), &stubStartFetch{ran: false})
	fresh, cmd := fresh.startFetchTick(time.Unix(4_000_000, 0))
	fresh, _ = landStartFetch(t, fresh, cmd, time.Unix(4_000_000, 0))
	if !hasItem(fresh.bgQueue, remoteMoveItems()[0]) || !fresh.startFetchAsked[fresh.svc] {
		t.Fatal("a repository fetched elsewhere was not re-read, or not settled")
	}
	// An answer for a fetch this model is not waiting for is ignored.
	nm, _ = m.Update(startFetchDoneMsg{svc: nil, ran: true})
	if nm.(Model).startFetchAsked[nil] {
		t.Fatal("a stray answer was recorded")
	}
}

// In a workspace every loaded member is fetched once: the one on screen
// first, then the others one after another, each by its own option.
func TestStartFetchWalksWorkspaceMembers(t *testing.T) {
	m := loadedModel(t)
	m, b, c := openThree(t, m)
	m.loading = false
	stub := &stubStartFetch{ran: true}
	m = withStartFetch(m, stub)
	b.closeWatch()
	b.polling = true
	t0 := time.Unix(4_000_000, 0)

	m, cmd := m.startFetchTick(t0)
	if m.startFetchSvc != m.svc {
		t.Fatal("the repository on screen was not first")
	}
	m, _ = landStartFetch(t, m, cmd, t0)

	m, cmd = m.startFetchTick(t0)
	if m.startFetchSvc != b.svc {
		t.Fatal("the second member was not next")
	}
	if _, beside := m.startFetchTick(t0); beside != nil {
		t.Fatal("two members were fetched side by side")
	}
	m, reread := landStartFetch(t, m, cmd, t0)
	var loaded bool
	for _, msg := range drainTimed(reread) {
		if ml, ok := msg.(memberLoadedMsg); ok && ml.svc == b.svc {
			loaded = true
		}
	}
	if !loaded {
		t.Fatal("a member without a watcher was not re-read after its fetch")
	}

	// B keeps giving way: C is not kept waiting behind it.
	delete(m.startFetchAsked, b.svc)
	stub.err = domain.ErrFetchYielded
	m, cmd = m.startFetchTick(t0)
	if m.startFetchSvc != b.svc {
		t.Fatal("fixture: B should be asked again")
	}
	m, _ = landStartFetch(t, m, cmd, t0)
	stub.err = nil
	if nm, _ := m.startFetchTick(t0); nm.startFetchSvc != c.svc {
		t.Fatal("a member that gave way kept the next member waiting")
	}
	m.startFetchAsked[b.svc] = true // settle B again for the rest

	c.cfg.Refresh.DisableFetchOnStart = true
	if _, off := m.startFetchTick(t0); off != nil {
		t.Fatal("a member with the option off was fetched")
	}
	c.cfg.Refresh.DisableFetchOnStart = false
	m, cmd = m.startFetchTick(t0)
	if m.startFetchSvc != c.svc {
		t.Fatal("the third member was not fetched")
	}
	m, _ = landStartFetch(t, m, cmd, t0)
	if _, more := m.startFetchTick(t0.Add(time.Hour)); more != nil || len(stub.asked) != 4 {
		t.Fatalf("asked %d×, want each of the three once plus B's retry", len(stub.asked))
	}
}

func TestToggleFetchOnStart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // don't write the real user config
	m := newTestModel(t)
	if m.cfg.Refresh.DisableFetchOnStart {
		t.Fatal("precondition: fetch on start is on by default")
	}
	if m = m.toggleFetchOnStart(); !m.cfg.Refresh.DisableFetchOnStart {
		t.Fatal("the toggle did not switch it off")
	}
	if m = m.toggleFetchOnStart(); m.cfg.Refresh.DisableFetchOnStart {
		t.Fatal("the toggle did not switch it back on")
	}
}
