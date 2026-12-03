//go:build !windows

package diagram

import (
	"os/exec"
	"syscall"
)

// killGroup makes cmd its own process group and has a cancel kill the whole
// group: `plantuml` is usually a wrapper script, and killing only the script
// would leave its JVM running.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
