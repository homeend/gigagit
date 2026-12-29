package agentsession

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"sync"
)

var (
	// ErrNoSession: the id names no session of this Manager.
	ErrNoSession = errors.New("agentsession: no such session")
	// ErrRunning: the operation needs an exited session.
	ErrRunning = errors.New("agentsession: session is still running")
)

// Manager owns every session of the process.
type Manager struct {
	mu       sync.Mutex
	next     int
	sessions map[ID]*Session
	bc       Broadcaster
	guard    func() (release func())
}

// NewManager returns an empty Manager.
func NewManager() *Manager {
	return &Manager{sessions: map[ID]*Session{}}
}

// GuardKills sets what runs around every kill: guard before the signals go
// out, the func it returns right after. A kill takes the program's children
// along, so the owner can keep them out of a file they share meanwhile. Set it
// before the first Start.
func (m *Manager) GuardKills(guard func() (release func())) { m.guard = guard }

// kill ends the running ones among ss under the guard.
func (m *Manager) kill(ss ...*Session) {
	if m.guard != nil && slices.ContainsFunc(ss, (*Session).running) {
		defer m.guard()()
	}
	for _, s := range ss {
		s.kill()
	}
}

func (m *Manager) signal() { m.bc.Signal() }

// Subscribe wakes the returned channel on every list change (start, exit,
// remove); bursts coalesce per subscriber. cancel drops the subscription.
func (m *Manager) Subscribe() (<-chan struct{}, func()) { return m.bc.Subscribe() }

// Start runs spec and registers the session under a fresh id.
func (m *Manager) Start(spec StartSpec) (*Session, error) {
	m.mu.Lock()
	m.next++
	id := ID("s" + strconv.Itoa(m.next))
	m.mu.Unlock()
	s, err := start(id, spec)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	m.signal()
	go func() { <-s.Done(); m.signal() }()
	return s, nil
}

// Get returns the session with id.
func (m *Manager) Get(id ID) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

// List snapshots every session, oldest first.
func (m *Manager) List() []Info {
	m.mu.Lock()
	out := make([]Info, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s.Info())
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Started.Equal(out[j].Started) {
			return out[i].Started.Before(out[j].Started)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// MoveDirs gives every session whose folder was renamed its new one (mv maps
// an old path to the new), and the repository's new name where it went under
// the old. The programs run on: the system moved their working directory.
func (m *Manager) MoveDirs(mv func(string) (string, bool), oldName, newName string) {
	m.mu.Lock()
	for _, s := range m.sessions {
		s.mu.Lock()
		if dir, ok := mv(s.info.Dir); ok {
			s.info.Dir = dir
			if s.info.Repo == oldName {
				s.info.Repo = newName
			}
		}
		s.mu.Unlock()
	}
	m.mu.Unlock()
	m.signal()
}

// LiveCount is the number of running sessions.
func (m *Manager) LiveCount() int {
	n := 0
	for _, i := range m.List() {
		if i.State == Running {
			n++
		}
	}
	return n
}

// Kill ends the session's process tree. Killing an exited session is a no-op.
func (m *Manager) Kill(id ID) error {
	s, ok := m.Get(id)
	if !ok {
		return ErrNoSession
	}
	m.kill(s)
	return nil
}

// KillAndRemove ends a running session and forgets it once its exit is
// recorded; an exited session is removed at once. The session stays listed
// (and live-counted) while it dies, so KillAll and a quit guard still see it;
// the removal then arrives through Changed like any exit. The wait always
// ends: kill escalates to SIGKILL on its own.
func (m *Manager) KillAndRemove(id ID) error {
	s, ok := m.Get(id)
	if !ok {
		return ErrNoSession
	}
	m.kill(s)
	select {
	case <-s.Done():
		return m.Remove(id)
	default:
	}
	go func() {
		<-s.Done()
		_ = m.Remove(id) // ErrNoSession when something removed it first
	}()
	return nil
}

// Remove forgets an exited session.
func (m *Manager) Remove(id ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return ErrNoSession
	}
	if s.Info().State == Running {
		return ErrRunning
	}
	delete(m.sessions, id)
	m.signal()
	return nil
}

// KillAll kills every session and returns once all have exited or ctx is done.
func (m *Manager) KillAll(ctx context.Context) {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	m.kill(all...)
	for _, s := range all {
		select {
		case <-s.Done():
		case <-ctx.Done():
			return
		}
	}
}
