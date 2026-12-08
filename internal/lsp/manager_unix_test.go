//go:build unix

package lsp

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRestartAfterCrash(t *testing.T) {
	m, w := setup(t)
	m.Start(src)
	eventually(t, "ready", 60*time.Second, func() bool { return m.Status().State == StateReady })
	m.mu.Lock()
	pid := m.cmd.Process.Pid
	m.mu.Unlock()
	_ = syscall.Kill(pid, syscall.SIGKILL)

	eventually(t, "restart", 60*time.Second, func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		sawRestart := false
		for _, s := range w.states {
			if s == StateRestarting {
				sawRestart = true
			}
		}
		return sawRestart && m.Status().State == StateReady
	})
	m.mu.Lock()
	newPid := m.cmd.Process.Pid
	m.mu.Unlock()
	if newPid == pid {
		t.Fatal("same pid after restart")
	}
	// The document was re-opened: diagnostics flow again.
	m.Sync(src + "\nfunc broken() { return 1 }\n")
	eventually(t, "diagnostics after restart", 60*time.Second, func() bool {
		d, ok := w.lastDiag()
		return ok && strings.Contains(string(d.Diagnostics), "too many return values")
	})
}
