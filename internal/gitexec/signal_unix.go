//go:build !windows

package gitexec

import (
	"os"
	"os/exec"
	"syscall"
)

// terminate asks a git subprocess to stop the way git itself expects.
//
// git registers a sigchain handler that removes every lockfile it holds
// (.git/index.lock, refs/…lock, FETCH_HEAD.lock, …) and then re-raises, so a
// SIGTERM'd git leaves the repository clean. SIGKILL — Go's default cancel
// action for exec.CommandContext — cannot be trapped, so it leaves those
// lockfiles behind and the next operation fails with "Another git process
// seems to be running in this repository". gg cancels git constantly (every
// user action preempts the background refresh lane), so the difference is the
// difference between a usable repo and one the user has to unlock by hand.
func terminate(p *os.Process) error { return p.Signal(syscall.SIGTERM) }

// gracefulCancel reports whether cancellation gives git a chance to clean up
// its lockfiles. False on Windows, where only a hard kill is available — the
// stale-lock notice is the recovery path there.
const gracefulCancel = true

// setOwnGroup puts cmd in a process group of its own and makes cancellation
// terminate the whole group (WithOwnGroup). git runs helpers — a `git fetch`
// per remote, ssh, git-remote-https — that inherit its output pipes; with
// only the parent signalled, Wait sits out the full WaitDelay for a pipe an
// orphan still holds, and the orphan keeps working in the repository.
func setOwnGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
}
