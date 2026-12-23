//go:build windows

package domain

import (
	"os/exec"
	"syscall"
)

func hookShell(shell, line string) *exec.Cmd {
	if shell != "cmd" {
		return exec.Command(shell, "-c", line)
	}
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "` + line + `"`} // as Node starts one
	return cmd
}
