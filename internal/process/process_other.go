//go:build !unix

package process

import "os/exec"

// On non-unix platforms Go's currently kills only the direct child.
// Windows support would use a Job Object here (see docs/roadmap.md).
func configureGroup(cmd *exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error { return cmd.Process.Kill() }
