// Package process contains the OS-specific parts of child-process
// management: putting a child in its own process group and killing the
// whole group, so that grandchildren spawned by user programs (os/exec,
// shell pipelines, ...) do not outlive a Stop or a timeout.
package process

import (
	"os/exec"
	"time"
)

// WaitDelay bounds how long Cmd.Wait keeps waiting for I/O after the
// process exited or was killed. A grandchild that inherited stdout could
// otherwise keep Wait blocked forever.
const WaitDelay = 2 * time.Second

// Configure prepares a command created with exec.CommandContext so that cancelling its context kills the entire
// process tree instead of only the direct child.
func Configure(cmd *exec.Cmd) {
	configureGroup(cmd)
	cmd.Cancel = func() error { return KillTree(cmd) }
	cmd.WaitDelay = WaitDelay
}

// Group puts cmd in its own process group without tying it to a context.
// Use it for long-lived helpers (gopls) that are stopped explicitly with
// KillTree.
func Group(cmd *exec.Cmd) {
	configureGroup(cmd)
	cmd.WaitDelay = WaitDelay
}

// KillTree terminates cmd's process and every process in its group.
// It is safe to call on a command that has not started or already exited.
func KillTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return killGroup(cmd)
}
