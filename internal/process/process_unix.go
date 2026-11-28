//go:build unix

package process

import (
	"errors"
	"os/exec"
	"syscall"
)

func configureGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// Setpgid with Pgid 0 makes the child the leader of a new group whose
	// id equals its pid. Every descendant inherits that group.
	cmd.SysProcAttr.Setpgid = true
	cmd.SysProcAttr.Pgid = 0
}

func killGroup(cmd *exec.Cmd) error {
	pid := cmd.Process.Pid
	// A negative pid targets the whole process group.
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		// Group already gone; make sure the leader is reaped by Wait.
		return nil
	}
	if err != nil {
		// Fall back to the leader alone.
		return cmd.Process.Kill()
	}
	return nil
}
