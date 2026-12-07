//go:build !windows

package commands

import (
	"os/exec"
	"syscall"
)

func detachPreview(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
