// Package core is the composition root of Go's. It wires the execution
// engine, language server, stores and learning library together behind a
// UI-agnostic API. The desktop adapter (Wails) is a thin layer over it,
// and tests drive it directly without a window.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gos/assets"
	"gos/internal/domain"
	"gos/internal/execution"
	"gos/internal/golang"
	"gos/internal/history"
	"gos/internal/learning"
	"gos/internal/lsp"
	"gos/internal/process"
	"gos/internal/settings"
	"gos/internal/snippets"
	"gos/internal/storage"
	"gos/internal/workspace"
)

// Version of Go's. Release builds set it from the git tag:
//
//	-ldflags "-X gos/internal/core.Version=0.2.0"
var Version = "0.1.0-dev"

// Event names shared with the frontend.
const (
	EventExecution   = "exec:event"
	EventLSPStatus   = "lsp:status"
	EventDiagnostics = "lsp:diagnostics"
	EventSDK         = "sdk:changed"
)

// Emitter delivers named events to the UI.
type Emitter interface {
	Emit(name string, data any)
}

// Core holds every service.
type Core struct {
	paths    storage.Paths
	emitter  Emitter
	settings *settings.Store
	ws       *workspace.Store
	snippets *snippets.Store
	history  *history.Store
	library  *learning.Library
	engine   *execution.Engine
	lsp      *lsp.Manager

	sdkMu  sync.Mutex
	sdk    *golang.SDK
	sdkErr error

	warnings []string
}

// Options configure New.
type Options struct {
	Paths   storage.Paths
	Emitter Emitter
}

// New opens all stores. Recoverable problems (corrupt files) become
// warnings shown to the user, not fatal errors.
func New(opts Options) (*Core, error) {
	if err := opts.Paths.Ensure(); err != nil {
		return nil, fmt.Errorf("create data directories: %w", err)
	}
	c := &Core{paths: opts.Paths, emitter: opts.Emitter}
	warn := func(err error) {
		if err != nil {
			c.warnings = append(c.warnings, err.Error())
		}
	}

	st, err := settings.Open(opts.Paths.Config)
	if st == nil {
		return nil, err
	}
	warn(err)
	c.settings = st
	cfg := st.Get()

	c.ws = workspace.New(filepath.Join(opts.Paths.State, "workspace"))

	sn, err := snippets.Open(filepath.Join(opts.Paths.Data, "snippets"))
	if sn == nil {
		return nil, err
	}
	warn(err)
	c.snippets = sn

	h, err := history.Open(filepath.Join(opts.Paths.Data, "history"), retention(cfg))
	if h == nil {
		return nil, err
	}
	warn(err)
	c.history = h

	sub, err := fs.Sub(assets.Examples, "_examples")
	if err != nil {
		return nil, err
	}
	if c.library, err = learning.Load(sub); err != nil {
		return nil, err
	}

	c.engine = execution.New(execution.Config{
		SDK:           c.SDK,
		Sink:          execution.SinkFunc(func(e domain.ExecutionEvent) { c.emit(EventExecution, e) }),
		OnFinish:      c.recordHistory,
		TempRoot:      os.TempDir(),
		EnforceStdlib: cfg.EnforceStdlib,
	})

	c.lsp = lsp.NewManager(lsp.Config{
		Workspace: filepath.Join(opts.Paths.Cache, "lsp-workspace"),
		Gopls: func() string {
			sdk, _ := c.SDK(context.Background())
			return lsp.FindGopls(c.settings.Get().GoplsBinary, sdk)
		},
		SDK:           c.SDK,
		OnStatus:      func(s lsp.Status) { c.emit(EventLSPStatus, s) },
		OnDiagnostics: func(d lsp.Diagnostics) { c.emit(EventDiagnostics, d) },
	})
	return c, nil
}

func retention(s settings.Settings) history.Retention {
	return history.Retention{MaxEntries: s.HistoryMaxEntries, MaxAge: time.Duration(s.HistoryMaxAgeDays) * 24 * time.Hour}
}

func (c *Core) emit(name string, data any) {
	if c.emitter != nil {
		c.emitter.Emit(name, data)
	}
}

func (c *Core) recordHistory(r domain.Result) {
	if !c.settings.Get().HistoryEnabled {
		return
	}
	if err := c.history.Add(r); err != nil {
		c.emit(EventExecution, domain.ExecutionEvent{ExecutionID: r.ExecutionID, Type: domain.EventOutput,
			Stream: domain.StreamSystem, Data: "Could not save history: " + err.Error() + "\n", Time: time.Now()})
	}
}

// SDK returns the detected Go SDK (cached until settings change).
func (c *Core) SDK(ctx context.Context) (golang.SDK, error) {
	c.sdkMu.Lock()
	defer c.sdkMu.Unlock()
	if c.sdk == nil && c.sdkErr == nil {
		sdk, err := golang.Detect(ctx, c.settings.Get().GoBinary)
		if err != nil {
			c.sdkErr = err
		} else {
			c.sdk = &sdk
		}
	}
	if c.sdkErr != nil {
		return golang.SDK{}, c.sdkErr
	}
	return *c.sdk, nil
}

func (c *Core) invalidateSDK() {
	c.sdkMu.Lock()
	c.sdk, c.sdkErr = nil, nil
	c.sdkMu.Unlock()
}

// Start begins background services (gopls).
func (c *Core) Start(code string) { c.lsp.Start(code) }

// Shutdown stops executions and gopls, waiting at most for ctx.
func (c *Core) Shutdown(ctx context.Context) {
	_ = c.engine.Shutdown(ctx)
	c.lsp.Stop()
}

// ----- bootstrap -----

// SDKInfo is the toolchain status shown in the UI.
type SDKInfo struct {
	Found bool       `json:"found"`
	SDK   golang.SDK `json:"sdk"`
	Error string     `json:"error,omitempty"`
}

// Bootstrap is everything the UI needs on startup.
type Bootstrap struct {
	Version  string            `json:"version"`
	Platform string            `json:"platform"`
	Session  workspace.Session `json:"session"`
	Settings settings.Settings `json:"settings"`
	SDK      SDKInfo           `json:"sdk"`
	LSP      lsp.Status        `json:"lsp"`
	Paths    storage.Paths     `json:"paths"`
	Warnings []string          `json:"warnings"`
}

// Bootstrap loads the session and environment.
func (c *Core) Bootstrap() Bootstrap {
	sess := c.ws.Load()
	warnings := append([]string(nil), c.warnings...)
	if sess.Warning != "" {
		warnings = append(warnings, sess.Warning)
	}
	return Bootstrap{
		Version: Version, Platform: runtime.GOOS, Session: sess, Settings: c.settings.Get(),
		SDK: c.SDKInfo(), LSP: c.lsp.Status(), Paths: c.paths, Warnings: warnings,
	}
}

// SDKInfo reports the current toolchain.
func (c *Core) SDKInfo() SDKInfo {
	sdk, err := c.SDK(context.Background())
	if err != nil {
		msg := err.Error()
		if errors.Is(err, golang.ErrNotFound) {
			msg = "The go command was not found. Install Go from https://go.dev/dl/ or set its path in Settings."
		}
		return SDKInfo{Error: msg}
	}
	info := SDKInfo{Found: true, SDK: sdk}
	if !sdk.Supported {
		info.Error = sdk.Problem
	}
	return info
}

// RedetectSDK forgets the cached SDK and probes again.
func (c *Core) RedetectSDK() SDKInfo {
	c.invalidateSDK()
	info := c.SDKInfo()
	c.emit(EventSDK, info)
	return info
}

// ----- execution -----

// RunRequest comes from the UI.
type RunRequest struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// Run starts an execution with the limits from settings.
func (c *Core) Run(req RunRequest) (string, error) {
	s := c.settings.Get()
	return c.engine.Start(domain.Request{Name: req.Name, Code: req.Code, Race: s.RaceDetector, Limit: s.Limits()})
}

// Stop cancels an execution.
func (c *Core) Stop(id string) error { return c.engine.Stop(id) }

// SendStdin forwards input to the running program.
func (c *Core) SendStdin(id, text string) error { return c.engine.WriteStdin(id, text) }

// CloseStdin sends EOF.
func (c *Core) CloseStdin(id string) error { return c.engine.CloseStdin(id) }

// FormatResult is returned by Format.
type FormatResult struct {
	Code    string               `json:"code"`
	Changed bool                 `json:"changed"`
	Errors  []golang.FormatError `json:"errors"`
}

// Format formats Go source like gofmt.
func (c *Core) Format(code string) FormatResult {
	out, errs := golang.Format(code)
	return FormatResult{Code: out, Changed: out != code, Errors: errs}
}

// ----- workspace -----

// SaveTab autosaves the code of one editor tab.
func (c *Core) SaveTab(id, code string) error { return c.ws.SaveTab(id, code) }

// SaveState autosaves the session state.
func (c *Core) SaveState(st workspace.State) error { return c.ws.SaveState(st) }

// ----- language server -----

// LSPSync sends the full document text to gopls.
func (c *Core) LSPSync(text string) int { return c.lsp.Sync(text) }

// LSPRequest forwards an allowlisted request; params and result are JSON.
func (c *Core) LSPRequest(method, params string) (string, error) {
	var p map[string]any
	if params != "" {
		if err := json.Unmarshal([]byte(params), &p); err != nil {
			return "", fmt.Errorf("invalid params: %w", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := c.lsp.Request(ctx, method, p)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// LSPStatus returns gopls status.
func (c *Core) LSPStatus() lsp.Status { return c.lsp.Status() }

// LSPRestart restarts gopls.
func (c *Core) LSPRestart() { go c.lsp.Restart() }

// InstallGopls runs `go install golang.org/x/tools/gopls@latest`. It is
// only ever called after the user explicitly asks for it, and it is the
// single operation in Go's that uses the network (through the Go proxy).
func (c *Core) InstallGopls() (string, error) {
	sdk, err := c.SDK(context.Background())
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, sdk.Path, "install", "golang.org/x/tools/gopls@latest")
	env := []string{}
	for _, kv := range golang.BaseEnv(sdk) {
		// Allow the module download for this explicit action only.
		if !strings.HasPrefix(kv, "GOPROXY=") && !strings.HasPrefix(kv, "GOSUMDB=") && !strings.HasPrefix(kv, "GONOSUMDB=") && !strings.HasPrefix(kv, "GOTOOLCHAIN=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "GOTOOLCHAIN=auto")
	cmd.Dir = os.TempDir()
	process.Configure(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("go install failed: %w", err)
	}
	c.LSPRestart()
	return string(out), nil
}

// ----- settings -----

// GetSettings returns current settings.
func (c *Core) GetSettings() settings.Settings { return c.settings.Get() }

// SaveSettings validates, persists and applies settings.
func (c *Core) SaveSettings(s settings.Settings) (settings.Settings, error) {
	old := c.settings.Get()
	saved, err := c.settings.Save(s)
	if err != nil {
		return saved, err
	}
	if saved.HistoryMaxEntries != old.HistoryMaxEntries || saved.HistoryMaxAgeDays != old.HistoryMaxAgeDays {
		_ = c.history.SetRetention(retention(saved))
	}
	if saved.GoBinary != old.GoBinary {
		c.RedetectSDK()
	}
	if saved.GoBinary != old.GoBinary || saved.GoplsBinary != old.GoplsBinary {
		c.LSPRestart()
	}
	if saved.EnforceStdlib != old.EnforceStdlib {
		c.engine.SetEnforceStdlib(saved.EnforceStdlib)
	}
	return saved, nil
}

// ResetSettings restores defaults.
func (c *Core) ResetSettings() (settings.Settings, error) { return c.SaveSettings(settings.Defaults()) }

// ----- snippets -----

func (c *Core) ListSnippets(q snippets.Query) []snippets.Summary { return c.snippets.List(q) }
func (c *Core) GetSnippet(id string) (snippets.Snippet, error)   { return c.snippets.Get(id) }
func (c *Core) CreateSnippet(in snippets.Input) (snippets.Snippet, error) {
	return c.snippets.Create(in)
}
func (c *Core) UpdateSnippet(id string, in snippets.Input) (snippets.Snippet, error) {
	return c.snippets.Update(id, in)
}
func (c *Core) DeleteSnippet(id string) error                        { return c.snippets.Delete(id) }
func (c *Core) DuplicateSnippet(id string) (snippets.Snippet, error) { return c.snippets.Duplicate(id) }
func (c *Core) ImportSnippet(path string) (snippets.Snippet, error) {
	return c.snippets.ImportFile(path)
}
func (c *Core) ExportSnippet(id, path string) error { return c.snippets.ExportFile(id, path) }

// Facets lists categories and tags.
type Facets struct {
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`
}

func (c *Core) SnippetFacets() Facets {
	cs, ts := c.snippets.Facets()
	return Facets{Categories: cs, Tags: ts}
}

// ----- history -----

func (c *Core) ListHistory() []history.Summary              { return c.history.List() }
func (c *Core) GetHistory(id string) (history.Entry, error) { return c.history.Get(id) }
func (c *Core) DeleteHistory(id string) error               { return c.history.Delete(id) }
func (c *Core) ClearHistory() error                         { return c.history.Clear() }

// ----- learning -----

func (c *Core) LearningCatalog() []learning.Category { return c.library.Categories() }

// ----- local data -----

// DeleteLocalData removes history, snippets and the saved session. Settings
// are reset to defaults.
func (c *Core) DeleteLocalData() error {
	var errs []error
	errs = append(errs, c.history.Clear())
	for _, s := range c.snippets.List(snippets.Query{}) {
		errs = append(errs, c.snippets.Delete(s.ID))
	}
	errs = append(errs, c.ws.Clear())
	_, err := c.settings.Reset()
	errs = append(errs, err)
	return errors.Join(errs...)
}
