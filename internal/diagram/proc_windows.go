//go:build windows

package diagram

import "os/exec"

// killGroup: on Windows the default cancel (kill the process) stands; a
// wrapper's child JVM ends when its pipes close (WaitDelay).
func killGroup(cmd *exec.Cmd) {}
