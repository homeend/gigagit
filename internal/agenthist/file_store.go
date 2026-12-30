package agenthist

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/homeend/gigagit/internal/filelock"
)

const fileName = "agent-sessions.toml"

// FileStore keeps the history in one TOML file under root, rewritten
// atomically under a process mutex plus a lock file: every gg process and
// every agent hook writes it.
type FileStore struct {
	root string
	mu   sync.Mutex
}

var _ Store = (*FileStore)(nil)

// NewFileStore roots a store at a directory the caller resolved.
func NewFileStore(root string) *FileStore { return &FileStore{root: root} }

type doc struct {
	Format        int            `toml:"format"`
	Launches      []Launch       `toml:"launch"`
	Conversations []Conversation `toml:"conversation"`
}

func (s *FileStore) path() string { return filepath.Join(s.root, fileName) }

// read parses the file; missing = empty. A corrupt file is moved aside, so
// a later write cannot replace it with an empty history unnoticed.
func (s *FileStore) read() (doc, error) {
	data, err := filelock.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return doc{Format: Format}, nil
	}
	if err != nil {
		return doc{}, err
	}
	// The format first: a newer file need not fit today's records.
	var head struct {
		Format int `toml:"format"`
	}
	if err := toml.Unmarshal(data, &head); err == nil && head.Format > Format {
		return doc{}, ErrNewerFormat
	}
	var d doc
	if err := toml.Unmarshal(data, &d); err != nil {
		aside := s.path() + ".corrupt-" + time.Now().UTC().Format("20060102-150405")
		if err := filelock.Rename(s.path(), aside); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return doc{}, err
		}
		return doc{Format: Format}, nil
	}
	d.Format = Format
	return d, nil
}

func (s *FileStore) write(d doc) error {
	slices.SortStableFunc(d.Conversations, func(a, b Conversation) int { return b.LastUsed.Compare(a.LastUsed) })
	if len(d.Conversations) > MaxConversations {
		d.Conversations = d.Conversations[:MaxConversations]
	}
	data, err := toml.Marshal(d)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.root, "agent-sessions-*.tmp") // CreateTemp makes it 0600
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := filelock.Rename(tmp.Name(), s.path()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// update runs change over the file as one locked step; change reports
// whether anything is to be written.
func (s *FileStore) update(change func(*doc) (bool, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := filelock.Acquire(s.path() + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	d, err := s.read()
	if err != nil {
		return err
	}
	if write, err := change(&d); err != nil || !write {
		return err
	}
	return s.write(d)
}

// Hold keeps every writer out for a moment, waiting up to wait for one at
// work; ok=false: the lock could not be had. Without a file there is nothing
// to hold: a launch is stored before its agent starts, so no hook writes.
func (s *FileStore) Hold(wait time.Duration) (release func(), ok bool) {
	if _, err := os.Stat(s.path()); err != nil {
		return func() {}, true
	}
	release, err := filelock.AcquireWithin(s.path()+".lock", wait)
	return release, err == nil
}

// Stat is the history file's state, to tell whether it was replaced since the
// last look.
func (s *FileStore) Stat() (fs.FileInfo, error) { return os.Stat(s.path()) }

// Load reads without the lock: a rename makes every read whole, and on
// Windows filelock waits out the moment the two meet.
func (s *FileStore) Load() ([]Launch, []Conversation, error) {
	d, err := s.read()
	return d.Launches, d.Conversations, err
}

func (d *doc) launch(id string) *Launch {
	for i := range d.Launches {
		if d.Launches[i].ID == id {
			return &d.Launches[i]
		}
	}
	return nil
}

func (d *doc) put(l Launch) {
	if old := d.launch(l.ID); old != nil {
		if l.Conv == "" {
			l.Conv = old.Conv
		}
		*old = l
	} else {
		d.Launches = append(d.Launches, l)
	}
	if l.NoResume != "" {
		d.touch(l, "", l.Started)
	}
}

// touch returns the row for a launch's conversation, made when missing, with
// how and where it runs now.
func (d *doc) touch(l Launch, id string, at time.Time) *Conversation {
	k, i := key(l.Agent, id, l.ID), -1
	for n := range d.Conversations {
		if d.Conversations[n].Key() == k {
			i = n
		}
	}
	known := i >= 0
	if !known {
		d.Conversations = append(d.Conversations, Conversation{Agent: l.Agent, ID: id, Created: at, LastUsed: at})
		i = len(d.Conversations) - 1
	}
	c := &d.Conversations[i]
	c.Label, c.Yolo, c.Typed = l.Label, l.Yolo, l.Typed
	if stays := known && l.OwnPlace; !stays {
		c.Command, c.Place, c.Sub = l.Command, l.Place, ""
	} else if l.Command != "" {
		c.Command = l.Command
	}
	c.Launch, c.NoResume = l.ID, l.NoResume
	if l.Name != "" {
		c.Name = l.Name
	}
	return c
}

func (s *FileStore) PutLaunch(l Launch) error {
	return s.update(func(d *doc) (bool, error) { d.put(l); return true, nil })
}

func (s *FileStore) ClaimResume(l Launch, alive func(Launch) bool) (was *Conversation, err error) {
	err = s.update(func(d *doc) (bool, error) {
		for _, o := range d.Launches {
			if o.ID != l.ID && o.Agent == l.Agent && o.Conv == l.Conv && alive(o) {
				return false, ErrRunning
			}
		}
		for _, c := range d.Conversations {
			if c.Agent == l.Agent && c.ID == l.Conv {
				was = &c
			}
		}
		if was == nil {
			return false, ErrNoRow
		}
		d.put(l)
		d.touch(l, l.Conv, l.Started) // the row has the new mode and place at once
		return true, nil
	})
	return was, err
}

func (s *FileStore) UndoResume(launchID string, was Conversation) error {
	return s.update(func(d *doc) (bool, error) {
		for i, c := range d.Conversations {
			if c.Launch == launchID && c.Key() == was.Key() && c.LastUsed.Equal(was.LastUsed) {
				d.Conversations[i] = was
				return true, nil
			}
		}
		return false, nil
	})
}

func (s *FileStore) Apply(launchID string, e Event) error {
	if e.Conv != "" && !ValidConvID(e.Conv) {
		return ErrBadID
	}
	return s.update(func(d *doc) (bool, error) {
		l := d.launch(launchID)
		if l == nil {
			return false, ErrNoLaunch
		}
		if e.Conv != "" {
			l.Conv = e.Conv
		}
		id := l.Conv
		if e.Left {
			l.Conv = ""
		}
		prompt, title := CleanTitle(e.Prompt), CleanTitle(e.Title)
		if id == "" || (e.Prompt == "" && title == "" && !e.Used) {
			return e.Conv != "" || e.Left, nil
		}
		c := d.touch(*l, id, e.At)
		if e.Place != (Place{}) {
			c.Place, c.Sub = e.Place, e.Sub
		}
		if title != "" {
			c.Title = title
		} else if c.Title == "" {
			c.Title = prompt
		}
		if (e.Prompt != "" || e.Used) && e.At.After(c.LastUsed) {
			c.LastUsed = e.At
		}
		return true, nil
	})
}

func (s *FileStore) DropLaunches(dead func(Launch) bool) error {
	return s.update(func(d *doc) (bool, error) {
		n := len(d.Launches)
		d.Launches = slices.DeleteFunc(d.Launches, dead)
		return len(d.Launches) != n, nil
	})
}

func (s *FileStore) Forget(key string) error {
	return s.update(func(d *doc) (bool, error) {
		n := len(d.Conversations)
		d.Conversations = slices.DeleteFunc(d.Conversations, func(c Conversation) bool { return c.Key() == key })
		return len(d.Conversations) != n, nil
	})
}
