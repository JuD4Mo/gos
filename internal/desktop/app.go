// Package desktop adapts the core to Wails: it owns the window lifecycle,
// turns core events into Wails events and exposes the bindings the
// frontend calls. It contains no business logic.
package desktop

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"gos/internal/core"
	"gos/internal/history"
	"gos/internal/learning"
	"gos/internal/lsp"
	"gos/internal/settings"
	"gos/internal/snippets"
	"gos/internal/workspace"
)

// App is bound to the frontend; every exported method becomes a JS function.
type App struct {
	core *core.Core

	mu  sync.Mutex
	ctx context.Context

	flushed        chan struct{}
	exerciseLaunch exerciseLink
	exerciseMu     sync.Mutex
	exerciseDir    string
	exerciseLinks  map[string]exerciseLink
}

// NewApp creates the binding object. The core is created in Startup,
// once the Wails context exists.
func NewApp() *App { return &App{flushed: make(chan struct{}, 1)} }

// Emitter forwards core events to Wails.
type emitter struct{ app *App }

func (e emitter) Emit(name string, data any) {
	e.app.mu.Lock()
	ctx := e.app.ctx
	e.app.mu.Unlock()
	if ctx != nil {
		wruntime.EventsEmit(ctx, name, data)
	}
}

// Init builds the core before the window opens.
func (a *App) Init(opts core.Options) error {
	opts.Emitter = emitter{a}
	c, err := core.New(opts)
	if err != nil {
		return err
	}
	a.core = c
	a.exerciseDir = filepath.Join(opts.Paths.State, "learnharness-drafts")
	a.exerciseLinks = make(map[string]exerciseLink)
	return nil
}

// Startup is called by Wails when the window is created.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
}

// DomReady starts gopls once the UI can receive its status events.
func (a *App) DomReady(ctx context.Context) {}

// BeforeClose asks the frontend to flush its pending autosave and waits
// briefly for it, so closing the window never loses the last keystrokes.
func (a *App) BeforeClose(ctx context.Context) bool {
	wruntime.EventsEmit(ctx, "app:before-close")
	select {
	case <-a.flushed:
	case <-time.After(800 * time.Millisecond):
	}
	return false
}

// Shutdown stops running programs and gopls.
func (a *App) Shutdown(ctx context.Context) {
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.core.Shutdown(c)
}

// FlushDone is called by the frontend after it saved everything.
func (a *App) FlushDone() {
	select {
	case a.flushed <- struct{}{}:
	default:
	}
}

func (a *App) context() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctx
}

// ----- bootstrap & environment -----

func (a *App) Bootstrap() core.Bootstrap { return a.core.Bootstrap() }

// StartLanguageServer launches gopls with the initial document.
func (a *App) StartLanguageServer(code string) { a.core.Start(code) }

func (a *App) RedetectSDK() core.SDKInfo { return a.core.RedetectSDK() }

func (a *App) InstallGopls() (string, error) { return a.core.InstallGopls() }

// ----- execution -----

func (a *App) Run(req core.RunRequest) (string, error) { return a.core.Run(req) }
func (a *App) Stop(id string) error                    { return a.core.Stop(id) }
func (a *App) SendStdin(id, text string) error         { return a.core.SendStdin(id, text) }
func (a *App) CloseStdin(id string) error              { return a.core.CloseStdin(id) }
func (a *App) Format(code string) core.FormatResult    { return a.core.Format(code) }

// ----- workspace -----

func (a *App) SaveTab(id, code string) error      { return a.core.SaveTab(id, code) }
func (a *App) SaveState(st workspace.State) error { return a.core.SaveState(st) }

// ----- language server -----

func (a *App) LSPSync(text string) int { return a.core.LSPSync(text) }
func (a *App) LSPRequest(method, params string) (string, error) {
	return a.core.LSPRequest(method, params)
}
func (a *App) LSPStatus() lsp.Status { return a.core.LSPStatus() }
func (a *App) LSPRestart()           { a.core.LSPRestart() }

// ----- settings -----

func (a *App) GetSettings() settings.Settings { return a.core.GetSettings() }
func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	return a.core.SaveSettings(s)
}
func (a *App) ResetSettings() (settings.Settings, error) { return a.core.ResetSettings() }

// PickExecutable lets the user choose the go or gopls binary.
func (a *App) PickExecutable(title string) (string, error) {
	return wruntime.OpenFileDialog(a.context(), wruntime.OpenDialogOptions{Title: title})
}

// ----- snippets -----

func (a *App) ListSnippets(q snippets.Query) []snippets.Summary { return a.core.ListSnippets(q) }
func (a *App) GetSnippet(id string) (snippets.Snippet, error)   { return a.core.GetSnippet(id) }
func (a *App) CreateSnippet(in snippets.Input) (snippets.Snippet, error) {
	return a.core.CreateSnippet(in)
}
func (a *App) UpdateSnippet(id string, in snippets.Input) (snippets.Snippet, error) {
	return a.core.UpdateSnippet(id, in)
}
func (a *App) DeleteSnippet(id string) error { return a.core.DeleteSnippet(id) }
func (a *App) DuplicateSnippet(id string) (snippets.Snippet, error) {
	return a.core.DuplicateSnippet(id)
}
func (a *App) SnippetFacets() core.Facets { return a.core.SnippetFacets() }

// ImportSnippets opens a file dialog and imports the chosen .go files. The
// code is stored, never executed.
func (a *App) ImportSnippets() ([]snippets.Snippet, error) {
	paths, err := wruntime.OpenMultipleFilesDialog(a.context(), wruntime.OpenDialogOptions{
		Title:   "Import Go files as snippets",
		Filters: []wruntime.FileFilter{{DisplayName: "Go source (*.go)", Pattern: "*.go"}},
	})
	if err != nil {
		return nil, err
	}
	var out []snippets.Snippet
	var errs []error
	for _, p := range paths {
		s, err := a.core.ImportSnippet(p)
		if err != nil {
			errs = append(errs, errors.New(filepath.Base(p)+": "+err.Error()))
			continue
		}
		out = append(out, s)
	}
	return out, errors.Join(errs...)
}

// ExportSnippet opens a save dialog and writes the snippet as a .go file.
// It returns the chosen path ("" if cancelled).
func (a *App) ExportSnippet(id string) (string, error) {
	sn, err := a.core.GetSnippet(id)
	if err != nil {
		return "", err
	}
	path, err := wruntime.SaveFileDialog(a.context(), wruntime.SaveDialogOptions{
		Title:           "Export snippet",
		DefaultFilename: snippets.FileName(sn.Name),
		Filters:         []wruntime.FileFilter{{DisplayName: "Go source (*.go)", Pattern: "*.go"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, a.core.ExportSnippet(id, path)
}

// ExportCode saves arbitrary editor content as a .go file.
func (a *App) ExportCode(name, code string) (string, error) {
	path, err := wruntime.SaveFileDialog(a.context(), wruntime.SaveDialogOptions{
		Title:           "Export experiment",
		DefaultFilename: snippets.FileName(name),
		Filters:         []wruntime.FileFilter{{DisplayName: "Go source (*.go)", Pattern: "*.go"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += ".go"
	}
	return path, writeFile(path, code)
}

// ----- history -----

func (a *App) ListHistory() []history.Summary              { return a.core.ListHistory() }
func (a *App) GetHistory(id string) (history.Entry, error) { return a.core.GetHistory(id) }
func (a *App) DeleteHistory(id string) error               { return a.core.DeleteHistory(id) }
func (a *App) ClearHistory() error                         { return a.core.ClearHistory() }

// ----- learning -----

func (a *App) LearningCatalog() []learning.Category { return a.core.LearningCatalog() }

// ----- data -----

func (a *App) DeleteLocalData() error { return a.core.DeleteLocalData() }

// CopyText puts text on the system clipboard (more reliable than the web
// clipboard API inside WebKitGTK).
func (a *App) CopyText(text string) error { return wruntime.ClipboardSetText(a.context(), text) }

// SetZoom applies the interface zoom factor (0.5–2.0). It returns false when
// the platform has no native page zoom, so the frontend can fall back.
func (a *App) SetZoom(level float64) bool {
	return nativeZoom(clampZoom(level))
}

func clampZoom(z float64) float64 {
	if z != z || z <= 0 { // NaN or nonsense
		return 1
	}
	return max(0.5, min(z, 2))
}
