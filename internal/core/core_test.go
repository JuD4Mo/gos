package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"gos/internal/domain"
	"gos/internal/golang"
	"gos/internal/storage"
	"gos/internal/workspace"
)

type events struct {
	mu  sync.Mutex
	all []domain.ExecutionEvent
}

func (e *events) Emit(name string, data any) {
	if ev, ok := data.(domain.ExecutionEvent); ok && name == EventExecution {
		e.mu.Lock()
		e.all = append(e.all, ev)
		e.mu.Unlock()
	}
}

func (e *events) result(id string) *domain.Result {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, ev := range e.all {
		if ev.ExecutionID == id && ev.Type == domain.EventResult {
			return ev.Result
		}
	}
	return nil
}

func newCore(t *testing.T) (*Core, *events) {
	t.Helper()
	if _, err := golang.Detect(context.Background(), ""); err != nil {
		t.Skip("no Go SDK")
	}
	ev := &events{}
	c, err := New(Options{Paths: storage.UnderRoot(t.TempDir()), Emitter: ev})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c.Shutdown(ctx)
	})
	return c, ev
}

func waitResult(t *testing.T, ev *events, id string) domain.Result {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if r := ev.result(id); r != nil {
			return *r
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no result")
	return domain.Result{}
}

func TestRunRecordsHistoryAndRestores(t *testing.T) {
	c, ev := newCore(t)
	b := c.Bootstrap()
	if !b.SDK.Found || b.Session.Tabs[0].Code != workspace.DefaultCode || len(c.LearningCatalog()) != 5 {
		t.Fatalf("bootstrap: %+v", b.SDK)
	}
	id, err := c.Run(RunRequest{Name: "hello.go", Code: b.Session.Tabs[0].Code})
	if err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, ev, id)
	if r.Status != domain.StatusSuccess || !strings.Contains(r.Stdout, "little space") {
		t.Fatalf("%+v", r)
	}
	// History is written in OnFinish, right after the result event.
	var hist []string
	for i := 0; i < 100 && len(hist) == 0; i++ {
		for _, h := range c.ListHistory() {
			hist = append(hist, h.ID)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(hist) != 1 || hist[0] != id {
		t.Fatalf("history = %v", hist)
	}
	entry, err := c.GetHistory(id)
	if err != nil || entry.Code != b.Session.Tabs[0].Code || entry.Name != "hello.go" {
		t.Fatalf("%v %+v", err, entry.Summary)
	}
}

func TestSessionSurvivesRestart(t *testing.T) {
	if _, err := golang.Detect(context.Background(), ""); err != nil {
		t.Skip("no Go SDK")
	}
	paths := storage.UnderRoot(t.TempDir())
	c, err := New(Options{Paths: paths})
	if err != nil {
		t.Fatal(err)
	}
	st := workspace.DefaultState()
	st.Tabs[0].Name = "select.go"
	st.Tabs[0].Cursor = workspace.Cursor{Line: 3, Column: 4}
	second := workspace.ScratchTab("main-2.go")
	st.Tabs = append(st.Tabs, second)
	st.Active = second.ID
	c.SaveTab(st.Tabs[0].ID, "package main\n\nfunc main() {}\n")
	c.SaveTab(second.ID, "package main // two\n")
	c.SaveState(st)
	s := c.GetSettings()
	s.Theme = "invitation-to-go"
	c.SaveSettings(s)
	c.Shutdown(context.Background())

	c2, err := New(Options{Paths: paths})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Shutdown(context.Background())
	b := c2.Bootstrap()
	tabs := b.Session.Tabs
	if len(tabs) != 2 || tabs[0].Code != "package main\n\nfunc main() {}\n" || tabs[0].Name != "select.go" ||
		tabs[0].Cursor.Line != 3 || tabs[1].Code != "package main // two\n" || b.Session.State.Active != tabs[1].ID ||
		b.Settings.Theme != "invitation-to-go" {
		t.Fatalf("%+v %+v", b.Session, b.Settings.Theme)
	}
}

// With the stdlib policy disabled, an external import still cannot trigger
// a download: GOPROXY=off makes the build fail fast and locally.
func TestNoAutomaticDownloads(t *testing.T) {
	c, ev := newCore(t)
	s := c.GetSettings()
	s.EnforceStdlib = false
	if _, err := c.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	id, err := c.Run(RunRequest{Code: "package main\n\nimport \"github.com/google/uuid\"\n\nfunc main() { _ = uuid.New() }\n"})
	if err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, ev, id)
	if r.Status != domain.StatusCompilationError {
		t.Fatalf("status = %s", r.Status)
	}
	if !strings.Contains(r.Compiler, "GOPROXY=off") && !strings.Contains(r.Compiler, "module lookup disabled") && !strings.Contains(r.Compiler, "no required module") {
		t.Fatalf("unexpected compiler output: %s", r.Compiler)
	}
	if time.Since(start) > 30*time.Second {
		t.Fatal("build took suspiciously long (network?)")
	}
}

func TestFormatAndDeleteLocalData(t *testing.T) {
	c, _ := newCore(t)
	f := c.Format("package main\nfunc main(){}\n")
	if !f.Changed || f.Code != "package main\n\nfunc main() {}\n" {
		t.Fatalf("%+v", f)
	}
	if bad := c.Format("package main\nfunc main( {\n"); bad.Changed || len(bad.Errors) == 0 {
		t.Fatalf("%+v", bad)
	}
	c.SaveTab(c.Bootstrap().Session.State.Active, "package main // mine\n")
	if _, err := c.CreateSnippet(snippetInput()); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteLocalData(); err != nil {
		t.Fatal(err)
	}
	if len(c.ListSnippets(snippetQuery())) != 0 || c.Bootstrap().Session.Tabs[0].Code != workspace.DefaultCode {
		t.Fatal("data not deleted")
	}
}
