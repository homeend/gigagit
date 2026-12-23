// Package termprocs lists the programs running in a terminal: the
// descendants of its shell that are attached to the shell's terminal, with
// their arguments, folder and start time. It only reads what the system says
// about the user's own processes. DAG leaf: stdlib only.
package termprocs

import (
	"errors"
	"time"
)

// Proc is one program in the terminal.
type Proc struct {
	PID, PPID  int
	Args       []string // argv as the program was started
	Cwd        string   // its folder now ("" = unknown)
	Started    time.Time
	Foreground bool // it has the terminal's keyboard
}

// ErrUnsupported: this system does not say which programs a terminal runs.
var ErrUnsupported = errors.New("termprocs: not supported on this system")

// List is the descendants of root on root's terminal, parents first. An
// error when root is gone.
func List(root int) ([]Proc, error) { return list(root) }
