package agentsession

import (
	"time"

	"github.com/homeend/gigagit/internal/progresume"
	"github.com/homeend/gigagit/internal/progstatus"
)

// ID names a session within its Manager ("s1", "s2", …).
type ID string

// State is a session's lifecycle state.
type State int

const (
	// Running: the child process is alive.
	Running State = iota
	// Exited: the child exited (or was killed); its last screen stays readable.
	Exited
)

// Info is a copied snapshot of a session's metadata.
type Info struct {
	ID      ID
	Label   string    // menu label, e.g. "Claude" / "Claude (yolo)"
	Name    string    // the user's name for this session ("" = unnamed), e.g. "viewer"
	AgentID string    // exttool tool id ("claude"), "" for a custom command
	Repo    string    // repository NAME for grouping (caller-computed)
	Dir     string    // worktree path = the child's cwd
	Started time.Time // when Start returned
	// LastUsed is the last time someone used the session: input sent to it
	// (SendKey/SendText/Paste) or a frontend focusing it (Touch). Starts at
	// Started; the TUI's alt+a / alt+t cycle running sessions by it.
	LastUsed time.Time
	Terminal bool // an interactive shell (Open terminal), not an agent
	State    State
	ExitCode int // valid when State == Exited; -1 = killed by a signal / unknown
	// Killed: gg ended it (Kill, KillAll). Its exit code is then whatever a
	// stopped program leaves with, not an error of its own.
	Killed bool
}

// StartSpec describes the program to run.
type StartSpec struct {
	Label, AgentID, Repo, Dir string
	Name                      string // the user's name for the session; "" = unnamed
	Terminal                  bool   // an interactive shell (Open terminal), not an agent
	// Cwd is where the process runs when that differs from Dir — a worktree
	// git recorded under the other environment's notation, reached through
	// its translated path. Dir stays the identity frontends group by. "" = Dir.
	Cwd  string
	Argv []string // argv[0] is resolved via exec.LookPath inside Start
	Env  []string // extra KEY=VALUE, appended after os.Environ()
	// CmdLine, when set, is the raw Windows command line handed to the
	// process verbatim (SysProcAttr.CmdLine) instead of one composed from
	// Argv — cmd.exe does not parse the \" escaping that composition uses.
	// Ignored on other systems.
	CmdLine    string
	Cols, Rows int
	// TracePath, when set, receives the child's raw output bytes from the
	// first one on — evidence for replaying an emulator mismatch offline.
	TracePath string
}

// Title is how a session is shown: its label, then the user's name in
// brackets when it has one — "Claude (yolo) [viewer]".
func Title(label, name string) string {
	if name == "" {
		return label
	}
	return label + " [" + name + "]"
}

// Title is the session's display title (see Title).
func (i Info) Title() string { return Title(i.Label, i.Name) }

// ScrollbackLines caps the emulator's scrollback per session.
const ScrollbackLines = 10000

// Signals is what the agent announces outside the screen: the last window
// title (OSC 0/2) and the last OSC 9;4 progress state (0 clear, 1 normal,
// 2 error, 3 busy, 4 paused; −1 before any), and what the program says about
// itself (OSC 7501).
type Signals struct {
	Title    string
	Progress int
	Status   progstatus.Set
	// Resume is the last command a program said it comes back with (OSC
	// 7577). Read from it, never run it. ResumeGone is the report that took it
	// back since (no Argv), zero while it holds: Resume is kept then.
	Resume, ResumeGone progresume.Command
}

// Clip is the last clipboard write the child asked for (OSC 52). Seq counts
// writes (0 = none yet); Over = the last was over the cap and dropped.
type Clip struct {
	Text string
	Seq  int
	Over bool
}
