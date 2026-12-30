package domain

import (
	"errors"
	"io/fs"
	"os"
	"sync"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
)

// What each session is about: its title in the history (alt+r), kept in
// memory because the rows that show it are drawn every frame. Hooks of other
// processes write titles too, so the history FILE is the source.

// topicLog is the StateWatcher's copy. Its lock is its own.
type topicLog struct {
	mu      sync.Mutex
	m       map[SessionID]string
	conv    map[SessionID]string // the history row (its key) each session showed last
	seen    fs.FileInfo          // the file as last read; nil = never
	reading bool
}

func (t *topicLog) get(id SessionID) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[id]
}

// set reports whether the topic changed.
func (t *topicLog) set(id SessionID, topic string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m[id] == topic {
		return false
	}
	if t.m == nil {
		t.m = map[SessionID]string{}
	}
	t.m[id] = topic
	return true
}

// convOf is the row a session shows: now, when its launch names one, else the
// last one it showed.
func (t *topicLog) convOf(id SessionID, now string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now == "" {
		return t.conv[id]
	}
	if t.conv == nil {
		t.conv = map[SessionID]string{}
	}
	t.conv[id] = now
	return now
}

func (t *topicLog) keep(listed map[SessionID]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.m {
		if !listed[id] {
			delete(t.m, id)
		}
	}
	for id := range t.conv {
		if !listed[id] {
			delete(t.conv, id)
		}
	}
}

// claim reports whether the file changed since the last read and none is on
// its way; the caller then reads it and calls done.
func (t *topicLog) claim(now fs.FileInfo) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reading || (t.seen != nil && os.SameFile(t.seen, now) && t.seen.ModTime().Equal(now.ModTime()) && t.seen.Size() == now.Size()) {
		return false
	}
	t.reading = true
	return true
}

func (t *topicLog) done(seen fs.FileInfo) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reading = false
	if seen != nil {
		t.seen = seen
	}
}

// Topic is what a session is about, "" when nothing says so.
func (w *StateWatcher) Topic(id SessionID) string { return w.topics.get(id) }

// SetTopic gives a session its topic and wakes the subscribers (tests; the
// watcher reads its own from the history).
func (w *StateWatcher) SetTopic(id SessionID, topic string) {
	if w.topics.set(id, topic) {
		w.bc.Signal()
	}
}

// readTopics brings the topics up to date with the history. The file is read
// only when it changed, and off the watcher's goroutine: on Windows a read
// waits for a writer. A terminal has no topic of its own.
func (w *StateWatcher) readTopics(list []agentsession.Info) {
	listed, agents := map[SessionID]bool{}, map[SessionID]bool{}
	for _, info := range list {
		listed[info.ID] = true
		if !info.Terminal {
			agents[info.ID] = true
		}
	}
	w.topics.keep(listed)
	if len(agents) == 0 {
		return
	}
	store := sessionLogStore()
	if store == nil {
		return
	}
	// Before the read: a write that lands meanwhile is a change next time.
	seen, err := store.Stat()
	if err != nil || !w.topics.claim(seen) {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		launches, convs, err := store.Load()
		if err != nil {
			if !errors.Is(err, agenthist.ErrNewerFormat) {
				seen = nil // tried again at the next look
			}
			w.topics.done(seen)
			return
		}
		titles := map[string]string{}
		for _, c := range convs {
			titles[c.Key()] = c.Title
		}
		shows := map[SessionID]string{}
		for _, l := range launches {
			if id := localID(l.Session); agents[id] {
				shows[id] = l.Key()
			}
		}
		changed := false
		for id := range agents {
			key, runs := shows[id]
			title, listed := titles[key]
			if listed {
				w.topics.convOf(id, key)
			} else if !runs {
				// Its launch left with it, but its last title may be younger
				// than the last look: the row it showed has it.
				title, listed = titles[w.topics.convOf(id, "")]
			}
			if listed || runs {
				changed = w.topics.set(id, title) || changed
			}
		}
		w.topics.done(seen)
		if changed {
			w.bc.Signal()
		}
	}()
}

// SessionTopic is what a session is about: its title in the alt+r history.
// Memory only, and like SessionActivityOf it never starts the watcher.
func SessionTopic(id SessionID) string {
	statesMu.Lock()
	w := statesW
	statesMu.Unlock()
	if w == nil {
		return ""
	}
	return w.Topic(id)
}
