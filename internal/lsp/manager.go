package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gos/internal/golang"
	"gos/internal/process"
	"gos/internal/storage"
)

// State of the language server as shown in the status bar.
type State string

const (
	StateUnavailable State = "unavailable" // gopls not found
	StateStarting    State = "starting"
	StateReady       State = "ready"
	StateRestarting  State = "restarting"
	StateFailed      State = "failed" // gave up after repeated crashes
	StateStopped     State = "stopped"
)

// Status is reported to the UI.
type Status struct {
	State   State  `json:"state"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
}

// Diagnostics as published by gopls for the open document.
type Diagnostics struct {
	Version     int             `json:"version"`
	Diagnostics json.RawMessage `json:"diagnostics"`
}

// Config configures the manager.
type Config struct {
	// Workspace is a directory owned by Go's where the go.mod and the
	// document live. gopls must see the same module setup as the build.
	Workspace string
	// Gopls returns the binary to run ("" = not available).
	Gopls func() string
	// SDK returns the Go SDK, used for the environment and go.mod.
	SDK func(context.Context) (golang.SDK, error)
	// OnStatus and OnDiagnostics are called from manager goroutines.
	OnStatus      func(Status)
	OnDiagnostics func(Diagnostics)
	// MaxRestarts within RestartWindow before giving up (default 4 in 2 min).
	MaxRestarts   int
	RestartWindow time.Duration
}

// requests that operate on the open document get its URI injected.
var documentMethods = map[string]bool{
	"textDocument/completion":        true,
	"textDocument/hover":             true,
	"textDocument/signatureHelp":     true,
	"textDocument/definition":        true,
	"textDocument/codeAction":        true,
	"textDocument/documentHighlight": true,
}

var otherMethods = map[string]bool{
	"completionItem/resolve": true,
}

// ErrUnavailable is returned when gopls is not running.
var ErrUnavailable = errors.New("language server not available")

// Manager owns the gopls process: it starts it, keeps the document in sync,
// restarts it after crashes and shuts it down cleanly.
type Manager struct {
	cfg Config

	mu      sync.Mutex
	conn    *Conn
	cmd     *exec.Cmd
	status  Status
	text    string
	version int
	opened  bool
	stopped bool
	crashes []time.Time
	gen     int // incremented per process; stale supervisors exit

	wg sync.WaitGroup
}

// NewManager creates a manager; call Start to launch gopls.
func NewManager(cfg Config) *Manager {
	if cfg.MaxRestarts == 0 {
		cfg.MaxRestarts = 4
	}
	if cfg.RestartWindow == 0 {
		cfg.RestartWindow = 2 * time.Minute
	}
	return &Manager{cfg: cfg, status: Status{State: StateStopped}}
}

// DocumentURI is the URI of the single document.
func (m *Manager) DocumentURI() string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(m.cfg.Workspace, "main.go"))}).String()
}

// Status returns the current status.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) setStatus(s Status) {
	m.mu.Lock()
	m.status = s
	m.mu.Unlock()
	if m.cfg.OnStatus != nil {
		m.cfg.OnStatus(s)
	}
}

// Start launches gopls in the background. It returns immediately.
func (m *Manager) Start(text string) {
	m.mu.Lock()
	m.stopped = false
	m.crashes = nil
	if text != "" || m.text == "" {
		m.text = text
	}
	m.gen++
	gen := m.gen
	m.mu.Unlock()
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.launch(gen, StateStarting)
	}()
}

// Restart stops the current process (if any) and starts a fresh one.
func (m *Manager) Restart() {
	m.Stop()
	m.Start("")
}

func (m *Manager) launch(gen int, state State) {
	bin := ""
	if m.cfg.Gopls != nil {
		bin = m.cfg.Gopls()
	}
	if bin == "" {
		m.setStatus(Status{State: StateUnavailable, Message: "gopls was not found. Install it with: go install golang.org/x/tools/gopls@latest"})
		return
	}
	m.setStatus(Status{State: state, Path: bin})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sdk, err := m.cfg.SDK(ctx)
	if err != nil {
		m.setStatus(Status{State: StateUnavailable, Path: bin, Message: "gopls needs a Go SDK: " + err.Error()})
		return
	}
	if err := m.prepareWorkspace(sdk); err != nil {
		m.setStatus(Status{State: StateFailed, Path: bin, Message: err.Error()})
		return
	}

	cmd := exec.Command(bin, "serve")
	cmd.Dir = m.cfg.Workspace
	cmd.Env = golang.BaseEnv(sdk)
	stderr := &tailBuffer{max: 8 << 10}
	cmd.Stderr = stderr
	process.Group(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		m.setStatus(Status{State: StateFailed, Path: bin, Message: err.Error()})
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.setStatus(Status{State: StateFailed, Path: bin, Message: err.Error()})
		return
	}
	if err := cmd.Start(); err != nil {
		m.setStatus(Status{State: StateUnavailable, Path: bin, Message: "could not start gopls: " + err.Error()})
		return
	}
	// Publish the process right away so Stop can kill it even while
	// initialize is still in flight.
	m.mu.Lock()
	if m.stopped || gen != m.gen {
		m.mu.Unlock()
		_ = process.KillTree(cmd)
		_ = cmd.Wait()
		return
	}
	m.cmd = cmd
	m.mu.Unlock()
	conn := NewConn(stdout, stdin, &serverHandler{m: m, gen: gen})

	version, err := m.initialize(ctx, conn)
	if err != nil {
		_ = process.KillTree(cmd)
		_ = cmd.Wait()
		m.handleExit(gen, fmt.Errorf("initialize: %w (%s)", err, strings.TrimSpace(stderr.String())))
		return
	}

	m.mu.Lock()
	if m.stopped || gen != m.gen {
		m.mu.Unlock()
		m.shutdownConn(conn, cmd)
		_ = cmd.Wait()
		return
	}
	m.conn = conn
	m.opened = false
	text := m.text
	m.mu.Unlock()

	m.openDocument(conn, text)
	m.setStatus(Status{State: StateReady, Path: bin, Version: version})

	// Supervise: when the process dies unexpectedly, restart it.
	waitErr := cmd.Wait()
	m.mu.Lock()
	expected := m.stopped || gen != m.gen
	if m.cmd == cmd {
		m.conn, m.cmd = nil, nil
	}
	m.mu.Unlock()
	if expected {
		return
	}
	m.handleExit(gen, fmt.Errorf("gopls exited: %v %s", waitErr, strings.TrimSpace(stderr.String())))
}

func (m *Manager) handleExit(gen int, cause error) {
	m.mu.Lock()
	if m.stopped || gen != m.gen {
		m.mu.Unlock()
		return
	}
	now := time.Now()
	recent := m.crashes[:0]
	for _, t := range m.crashes {
		if now.Sub(t) < m.cfg.RestartWindow {
			recent = append(recent, t)
		}
	}
	m.crashes = append(recent, now)
	attempts := len(m.crashes)
	m.mu.Unlock()

	if attempts > m.cfg.MaxRestarts {
		m.setStatus(Status{State: StateFailed, Message: "gopls keeps crashing; use Restart in the status bar. Last error: " + cause.Error()})
		return
	}
	backoff := time.Duration(1<<(attempts-1)) * 500 * time.Millisecond
	m.setStatus(Status{State: StateRestarting, Message: cause.Error()})
	time.Sleep(backoff)
	m.mu.Lock()
	stale := m.stopped || gen != m.gen
	m.mu.Unlock()
	if !stale {
		m.launch(gen, StateRestarting)
	}
}

func (m *Manager) prepareWorkspace(sdk golang.SDK) error {
	if err := os.MkdirAll(m.cfg.Workspace, 0o700); err != nil {
		return err
	}
	gomod := fmt.Sprintf("module gos.local/experiment\n\ngo %s\n", sdk.LanguageVersion())
	if err := storage.WriteFileAtomic(filepath.Join(m.cfg.Workspace, "go.mod"), []byte(gomod), 0o600); err != nil {
		return err
	}
	// The real content arrives through didOpen/didChange; the file on disk
	// only has to exist so gopls considers the package.
	main := filepath.Join(m.cfg.Workspace, "main.go")
	if _, err := os.Stat(main); err != nil {
		return storage.WriteFileAtomic(main, []byte("package main\n"), 0o600)
	}
	return nil
}

func (m *Manager) initialize(ctx context.Context, conn *Conn) (string, error) {
	root := (&url.URL{Scheme: "file", Path: filepath.ToSlash(m.cfg.Workspace)}).String()
	params := map[string]any{
		"processId":  os.Getpid(),
		"clientInfo": map[string]string{"name": "Go's", "version": "1"},
		"rootUri":    root,
		"workspaceFolders": []map[string]string{
			{"uri": root, "name": "experiment"},
		},
		"initializationOptions": goplsSettings,
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
			"workspace": map[string]any{
				"configuration":    true,
				"workspaceFolders": true,
			},
			"textDocument": map[string]any{
				"synchronization": map[string]any{"dynamicRegistration": false, "didSave": false},
				"completion": map[string]any{
					"contextSupport": true,
					"completionItem": map[string]any{
						"snippetSupport":       true,
						"documentationFormat":  []string{"markdown", "plaintext"},
						"deprecatedSupport":    true,
						"insertReplaceSupport": false,
						"labelDetailsSupport":  true,
						"resolveSupport":       map[string]any{"properties": []string{"documentation", "detail", "additionalTextEdits"}},
					},
				},
				"hover": map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"signatureHelp": map[string]any{
					"contextSupport": true,
					"signatureInformation": map[string]any{
						"documentationFormat":    []string{"markdown", "plaintext"},
						"parameterInformation":   map[string]any{"labelOffsetSupport": true},
						"activeParameterSupport": true,
					},
				},
				"definition":        map[string]any{"linkSupport": false},
				"documentHighlight": map[string]any{},
				"codeAction": map[string]any{
					"codeActionLiteralSupport": map[string]any{
						"codeActionKind": map[string]any{"valueSet": []string{"quickfix", "source.organizeImports", "refactor", "refactor.rewrite", "source"}},
					},
					"isPreferredSupport": true,
				},
				"publishDiagnostics": map[string]any{"relatedInformation": true, "versionSupport": true, "tagSupport": map[string]any{"valueSet": []int{1, 2}}},
			},
		},
	}
	raw, err := conn.Call(ctx, "initialize", params)
	if err != nil {
		return "", err
	}
	var res struct {
		ServerInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	_ = json.Unmarshal(raw, &res)
	if err := conn.Notify("initialized", map[string]any{}); err != nil {
		return "", err
	}
	return goplsVersion(res.ServerInfo.Version), nil
}

// gopls reports its version as a JSON blob; extract the module version.
func goplsVersion(v string) string {
	var info struct {
		Version string `json:"Version"`
	}
	if json.Unmarshal([]byte(v), &info) == nil && info.Version != "" {
		return info.Version
	}
	return v
}

// goplsSettings keep gopls local and predictable.
var goplsSettings = map[string]any{
	"usePlaceholders":    true,
	"completeUnimported": true,
	"staticcheck":        false,
	"semanticTokens":     false,
	"linksInHover":       false,
	"analyses":           map[string]bool{"unusedvariable": true},
}

func (m *Manager) openDocument(conn *Conn, text string) {
	m.mu.Lock()
	m.version++
	v := m.version
	m.opened = true
	m.mu.Unlock()
	_ = conn.Notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": m.DocumentURI(), "languageId": "go", "version": v, "text": text},
	})
}

// Sync replaces the document content (full synchronisation; playground
// files are small, so this is simpler and robust). It returns the new
// document version.
func (m *Manager) Sync(text string) int {
	m.mu.Lock()
	m.text = text
	m.version++
	v := m.version
	conn, opened := m.conn, m.opened
	m.mu.Unlock()
	if conn != nil && opened {
		_ = conn.Notify("textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": m.DocumentURI(), "version": v},
			"contentChanges": []map[string]string{{"text": text}},
		})
	}
	return v
}

// Request forwards an allowlisted LSP request. For document methods the
// textDocument parameter is filled in, so the frontend never deals with
// file paths.
func (m *Manager) Request(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	if !documentMethods[method] && !otherMethods[method] {
		return nil, fmt.Errorf("method %q not allowed", method)
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return nil, ErrUnavailable
	}
	if params == nil {
		params = map[string]any{}
	}
	if documentMethods[method] {
		params["textDocument"] = map[string]string{"uri": m.DocumentURI()}
	}
	return conn.Call(ctx, method, params)
}

// Stop shuts gopls down: shutdown request, exit notification, then kill if
// it does not leave within two seconds.
func (m *Manager) Stop() {
	m.mu.Lock()
	m.stopped = true
	m.gen++
	conn, cmd := m.conn, m.cmd
	m.conn, m.cmd = nil, nil
	m.mu.Unlock()
	switch {
	case conn != nil:
		m.shutdownConn(conn, cmd)
	case cmd != nil:
		_ = process.KillTree(cmd) // still initialising
	}
	m.wg.Wait()
	m.setStatus(Status{State: StateStopped})
}

func (m *Manager) shutdownConn(conn *Conn, cmd *exec.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = conn.Call(ctx, "shutdown", nil)
	_ = conn.Notify("exit", nil)
	select {
	case <-conn.Done():
	case <-ctx.Done():
	}
	_ = process.KillTree(cmd)
}

type serverHandler struct {
	m   *Manager
	gen int
}

func (h *serverHandler) Notify(method string, params json.RawMessage) {
	if method != "textDocument/publishDiagnostics" || h.m.cfg.OnDiagnostics == nil {
		return
	}
	var p struct {
		URI         string          `json:"uri"`
		Version     int             `json:"version"`
		Diagnostics json.RawMessage `json:"diagnostics"`
	}
	if json.Unmarshal(params, &p) != nil || p.URI != h.m.DocumentURI() {
		return
	}
	h.m.cfg.OnDiagnostics(Diagnostics{Version: p.Version, Diagnostics: p.Diagnostics})
}

func (h *serverHandler) Request(method string, params json.RawMessage) (any, *RPCError) {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		for i := range out {
			out[i] = goplsSettings
		}
		return out, nil
	case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability":
		return nil, nil
	case "workspace/workspaceFolders":
		root := (&url.URL{Scheme: "file", Path: filepath.ToSlash(h.m.cfg.Workspace)}).String()
		return []map[string]string{{"uri": root, "name": "experiment"}}, nil
	case "workspace/applyEdit":
		return map[string]bool{"applied": false}, nil
	case "window/showMessageRequest":
		return nil, nil
	}
	return nil, &RPCError{Code: -32601, Message: "method not supported by Go's: " + method}
}

// tailBuffer keeps the last max bytes written to it (gopls stderr).
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if over := t.buf.Len() - t.max; over > 0 {
		t.buf.Next(over)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// FindGopls locates gopls: configured path, PATH, then $GOPATH/bin and
// ~/go/bin (where `go install` puts it).
func FindGopls(configured string, sdk golang.SDK) string {
	cands := []string{}
	if configured != "" {
		cands = append(cands, configured)
	}
	if p, err := exec.LookPath("gopls"); err == nil {
		cands = append(cands, p)
	}
	if sdk.GOPATH != "" {
		for _, gp := range filepath.SplitList(sdk.GOPATH) {
			cands = append(cands, filepath.Join(gp, "bin", "gopls"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands, filepath.Join(home, "go", "bin", "gopls"))
	}
	for _, c := range cands {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return c
		}
	}
	return ""
}
