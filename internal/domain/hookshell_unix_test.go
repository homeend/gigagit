//go:build !windows

package domain

import "os/exec"

func hookShell(shell, line string) *exec.Cmd { return exec.Command(shell, "-c", line) }
