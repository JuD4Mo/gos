//go:build unix

package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"gos/internal/domain"
)

func TestStopKillsChildProcesses(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("no sleep binary")
	}
	h := newHarness(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	code := `package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

func main() {
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	os.WriteFile(` + strconv.Quote(pidFile) + `, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	fmt.Println("child started")
	cmd.Wait()
}
`
	id := h.start(code, limits())
	waitFor(t, "child", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "child started") })
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))
	_ = h.eng.Stop(id)
	if res := h.wait(id); res.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", res.Status)
	}
	waitFor(t, "grandchild to die", func() bool {
		// Signal 0 checks existence. A zombie may linger until reaped by init,
		// so also accept a "Z" state in /proc.
		if err := syscall.Kill(pid, 0); err != nil {
			return true
		}
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		return err != nil || strings.Contains(string(stat), ") Z ")
	})
}
