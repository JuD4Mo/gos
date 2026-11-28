package lsp

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"gos/internal/golang"
)

type watcher struct {
	mu     sync.Mutex
	states []State
	diags  []Diagnostics
}

func (w *watcher) status(s Status) {
	w.mu.Lock()
	w.states = append(w.states, s.State)
	w.mu.Unlock()
}

func (w *watcher) diag(d Diagnostics) {
	w.mu.Lock()
	w.diags = append(w.diags, d)
	w.mu.Unlock()
}

func (w *watcher) lastDiag() (Diagnostics, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.diags) == 0 {
		return Diagnostics{}, false
	}
	return w.diags[len(w.diags)-1], true
}

func eventually(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func setup(t *testing.T) (*Manager, *watcher) {
	t.Helper()
	sdk, err := golang.Detect(context.Background(), "")
	if err != nil {
		t.Skip("no Go SDK")
	}
	bin := FindGopls("", sdk)
	if bin == "" {
		t.Skip("gopls not installed")
	}
	w := &watcher{}
	m := NewManager(Config{
		Workspace:     t.TempDir(),
		Gopls:         func() string { return bin },
		SDK:           func(context.Context) (golang.SDK, error) { return sdk, nil },
		OnStatus:      w.status,
		OnDiagnostics: w.diag,
	})
	t.Cleanup(m.Stop)
	return m, w
}

const src = `package main

import "fmt"

func main() {
	var unused int
	fmt.Println("hi")
}
`

func TestDiagnosticsCompletionHover(t *testing.T) {
	m, w := setup(t)
	m.Start(src)
	eventually(t, "ready", 60*time.Second, func() bool { return m.Status().State == StateReady })
	if m.Status().Version == "" {
		t.Error("no gopls version")
	}

	// Diagnostics: "declared and not used: unused".
	eventually(t, "diagnostics", 60*time.Second, func() bool {
		d, ok := w.lastDiag()
		return ok && strings.Contains(string(d.Diagnostics), "declared and not used")
	})

	// Completion after "fmt.P" on a new line.
	code := strings.Replace(src, "\tfmt.Println(\"hi\")", "\tfmt.Println(\"hi\")\n\tfmt.Pr", 1)
	m.Sync(code)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw, err := m.Request(ctx, "textDocument/completion", map[string]any{
		"position": map[string]int{"line": 7, "character": 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Items []struct {
			Label string `json:"label"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	labels := []string{}
	for _, it := range list.Items {
		labels = append(labels, it.Label)
	}
	if !strings.Contains(strings.Join(labels, ","), "Println") || !strings.Contains(strings.Join(labels, ","), "Printf") {
		t.Fatalf("completion labels = %v", labels)
	}

	// Hover on Println documents it.
	m.Sync(src)
	raw, err = m.Request(ctx, "textDocument/hover", map[string]any{
		"position": map[string]int{"line": 6, "character": 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Println") {
		t.Fatalf("hover = %s", raw)
	}

	// Signature help inside the call.
	raw, err = m.Request(ctx, "textDocument/signatureHelp", map[string]any{
		"position": map[string]int{"line": 6, "character": 15},
		"context":  map[string]any{"triggerKind": 1, "isRetrigger": false},
	})
	if err != nil || !strings.Contains(string(raw), "a ...any") {
		t.Fatalf("signatureHelp = %s, %v", raw, err)
	}

	if _, err := m.Request(ctx, "workspace/executeCommand", nil); err == nil {
		t.Fatal("non-allowlisted method was forwarded")
	}
}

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

func TestStopDuringStartAndUnavailable(t *testing.T) {
	m, _ := setup(t)
	m.Start(src)
	m.Stop() // must not hang or leak
	if m.Status().State != StateStopped {
		t.Fatalf("state = %s", m.Status().State)
	}

	none := NewManager(Config{Workspace: t.TempDir(), Gopls: func() string { return "" },
		SDK: func(context.Context) (golang.SDK, error) { return golang.SDK{}, nil }})
	none.Start(src)
	eventually(t, "unavailable", 5*time.Second, func() bool { return none.Status().State == StateUnavailable })
	if _, err := none.Request(context.Background(), "textDocument/hover", nil); err != ErrUnavailable {
		t.Fatalf("err = %v", err)
	}
	none.Stop()
}

// TestConnFraming exercises the JSON-RPC layer against an in-memory peer.
func TestConnFraming(t *testing.T) {
	cr, sw := io.Pipe() // server -> client
	sr, cw := io.Pipe() // client -> server
	h := &recordHandler{}
	c := NewConn(cr, cw, h)

	// Fake server: read one request, answer it, then send a notification.
	go func() {
		srv := NewConn(sr, sw, &echoHandler{})
		<-srv.Done()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := c.Call(ctx, "echo", map[string]string{"x": "ñ"})
	if err != nil || string(raw) != `{"x":"ñ"}` {
		t.Fatalf("%s %v", raw, err)
	}
	cw.Close()
	sw.Close()
	<-c.Done()
	if _, err := c.Call(ctx, "echo", nil); err != ErrClosed {
		t.Fatalf("after close: %v", err)
	}
}

type recordHandler struct{}

func (recordHandler) Notify(string, json.RawMessage) {}
func (recordHandler) Request(string, json.RawMessage) (any, *RPCError) {
	return nil, nil
}

type echoHandler struct{}

func (echoHandler) Notify(string, json.RawMessage) {}
func (echoHandler) Request(_ string, p json.RawMessage) (any, *RPCError) {
	return p, nil
}
