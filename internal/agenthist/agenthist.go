// Package agenthist is gigagit's machine-local history of the agent sessions
// the user started in gg: LAUNCHES (one start of an agent program) and the
// CONVERSATIONS they held, each resumable by the agent's own id. Records
// only. Owned by internal/domain — frontends never import it.
package agenthist

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	// MaxConversations is how many conversations are kept, newest first.
	MaxConversations = 500
	// MaxTitle caps a title, in runes.
	MaxTitle = 120
	// Format is the file format this gg writes.
	Format = 1
)

// Why a conversation cannot be resumed (Conversation.NoResume).
const (
	NoResumeAgent     = "agent"     // gg cannot learn this agent's conversation id
	NoResumeAmbiguous = "ambiguous" // two sessions fit and gg does not guess
)

var (
	// ErrNoLaunch: the event names a launch gg did not record.
	ErrNoLaunch = errors.New("agenthist: no such launch")
	// ErrNewerFormat: a newer gg wrote the file; it is read by neither side
	// of this one and never rewritten.
	ErrNewerFormat = errors.New("agenthist: the session history was written by a newer gg")
	// ErrRunning: the conversation is open in a live session already.
	ErrRunning = errors.New("agenthist: this conversation is already running")
	// ErrNoRow: the conversation was taken off the list meanwhile.
	ErrNoRow = errors.New("agenthist: this conversation is no longer in the list")
	// ErrBadID: the text is not a conversation id gg would put on a command line.
	ErrBadID = errors.New("agenthist: not a conversation id")
)

// Place is where an agent ran. RepoPath is the main checkout.
type Place struct {
	RepoPath string `toml:"repo_path"`
	RepoName string `toml:"repo_name"`
	Worktree string `toml:"worktree"`
	Branch   string `toml:"branch"`
}

// Launch is one start of an agent. It is dropped once its session is gone.
type Launch struct {
	ID      string `toml:"id"`      // minted before the start; the child's GG_LAUNCH_ID
	Session string `toml:"session"` // the full session id, "" until the start returned
	Agent   string `toml:"agent"`
	Label   string `toml:"label"`
	Name    string `toml:"name"`
	Command string `toml:"command"` // the command template as launched; "" = typed in a terminal
	Yolo    bool   `toml:"yolo"`
	Typed   bool   `toml:"typed"` // no hook of gg's: it finds the conversation itself
	// OwnPlace: the agent itself says where a conversation belongs
	// (Event.Place), so running it from elsewhere moves no row.
	OwnPlace bool `toml:"own_place,omitempty"`
	Place
	Started  time.Time `toml:"started"`
	Conv     string    `toml:"conv"`      // the conversation it shows now
	NoResume string    `toml:"no_resume"` // set: the launch itself is the row
}

// Key names the row the launch shows now; no row has it while the
// conversation is not known.
func (l Launch) Key() string {
	if l.NoResume != "" {
		return key(l.Agent, "", l.ID)
	}
	return key(l.Agent, l.Conv, l.ID)
}

// Conversation is one row of the history.
type Conversation struct {
	Agent   string `toml:"agent"`
	ID      string `toml:"id"`
	Title   string `toml:"title"`
	Label   string `toml:"label"`
	Name    string `toml:"name"`
	Command string `toml:"command"`
	Yolo    bool   `toml:"yolo"`
	Typed   bool   `toml:"typed"`
	Place
	Sub      string    `toml:"sub,omitempty"` // the folder in the worktree it is held in, "" = the root
	Created  time.Time `toml:"created"`
	LastUsed time.Time `toml:"last_used"`
	Launch   string    `toml:"launch"` // the launch it last ran under
	NoResume string    `toml:"no_resume"`
}

// Key identifies the row: the agent's id, else the launch.
func (c Conversation) Key() string { return key(c.Agent, c.ID, c.Launch) }

func key(agent, id, launch string) string {
	if id == "" {
		return "launch/" + launch
	}
	return agent + "/" + id
}

// Event is what an agent said about a launch. Conv "" = the conversation the
// launch shows now. Only a Prompt counts as a use.
type Event struct {
	Conv, Prompt, Title string
	Used                bool // prompted at At, the prompt's text unknown
	At                  time.Time
	Place               Place  // where the agent says Conv belongs; zero = it does not say
	Sub                 string // … and the folder in it
	Left                bool   // the launch shows Conv no longer, and no other
}

// Store persists the history. Every write is one locked read-merge-write.
type Store interface {
	// Load returns the launches and the conversations, last used first.
	Load() ([]Launch, []Conversation, error)
	// PutLaunch adds or replaces a launch by id, keeping a conversation a
	// hook has set meanwhile.
	PutLaunch(l Launch) error
	// Apply records an event under a launch (ErrNoLaunch when unknown). A
	// conversation becomes a row at its first prompt or title.
	Apply(launchID string, e Event) error
	// ClaimResume is PutLaunch for a resume: refused with ErrRunning when a
	// launch alive reports shows l's conversation already, with ErrNoRow when
	// it is not listed any more. was is the row before it, for UndoResume.
	ClaimResume(l Launch, alive func(Launch) bool) (was *Conversation, err error)
	// UndoResume puts the row back when the resumed program did not come up.
	// A row used since, or resumed by another launch, stays.
	UndoResume(launchID string, was Conversation) error
	DropLaunches(dead func(Launch) bool) error
	Forget(key string) error
}

var convID = regexp.MustCompile(`\A[A-Za-z0-9_][A-Za-z0-9_-]{0,127}\z`)

// ValidConvID reports whether id may later go on a command line.
func ValidConvID(id string) bool { return convID.MatchString(id) }

// escapes are terminal sequences: OSC up to its terminator, then CSI.
var escapes = regexp.MustCompile("\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)?|\x1b\\[[0-9;?]*[ -/]*[@-~]?")

// CleanTitle makes one plain line of any text, at most MaxTitle runes.
func CleanTitle(s string) string {
	s = escapes.ReplaceAllString(strings.ToValidUTF8(s, ""), "")
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.IsSpace(r):
			return ' '
		case unicode.Is(unicode.Cf, r):
			return -1 // direction overrides and other invisible marks
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > MaxTitle {
		s = strings.TrimSpace(string(r[:MaxTitle]))
	}
	return s
}
