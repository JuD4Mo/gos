package learning

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gos/assets"
	"gos/internal/domain"
	"gos/internal/execution"
	"gos/internal/golang"
)

func library(t *testing.T) *Library {
	t.Helper()
	sub, err := fs.Sub(assets.Examples, "_examples")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := Load(sub)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func TestCatalogue(t *testing.T) {
	lib := library(t)
	cats := lib.Categories()
	if len(cats) != 5 {
		t.Fatalf("%d categories", len(cats))
	}
	if lib.Count() < 40 {
		t.Fatalf("only %d examples", lib.Count())
	}
	for _, c := range cats {
		for _, ex := range c.Examples {
			if ex.Summary == "" || ex.Expected == "" || ex.Concept == "" {
				t.Errorf("%s: incomplete metadata", ex.ID)
			}
			if strings.HasPrefix(ex.Code, "//") {
				t.Errorf("%s: header leaked into code", ex.ID)
			}
			// gofmt-clean, so loading an example never shows a diff on Format.
			if out, errs := golang.Format(ex.Code); errs != nil || out != ex.Code {
				t.Errorf("%s: not gofmt-formatted (%v)", ex.ID, errs)
			}
		}
	}
	ex, ok := lib.Get("05-problems/01-deadlock")
	if !ok || !ex.Problematic || ex.Outcome != OutcomeDeadlock {
		t.Fatalf("%+v", ex)
	}
}

func TestCategoriesAreCopies(t *testing.T) {
	lib := library(t)
	c := lib.Categories()
	c[0].Examples[0].Code = "tampered"
	if lib.Categories()[0].Examples[0].Code == "tampered" {
		t.Fatal("built-in example was modified")
	}
}

func TestParseRejectsBadHeader(t *testing.T) {
	_, err := Load(fstest.MapFS{"x/a.go": {Data: []byte("// title: A\n// level: expert\n// outcome: success\n// ---\npackage main\n")}})
	if err == nil {
		t.Fatal("expected error")
	}
}

// TestEveryExampleBehavesAsDocumented compiles and runs every built-in
// example with the real engine and checks its documented outcome.
func TestEveryExampleBehavesAsDocumented(t *testing.T) {
	if testing.Short() {
		t.Skip("runs ~40 real programs")
	}
	sdk, err := golang.Detect(context.Background(), "")
	if err != nil {
		t.Skip("no Go SDK")
	}
	results := make(chan domain.Result, 1)
	eng := execution.New(execution.Config{
		SDK:           func(context.Context) (golang.SDK, error) { return sdk, nil },
		Sink:          execution.SinkFunc(func(domain.ExecutionEvent) {}),
		OnFinish:      func(r domain.Result) { results <- r },
		TempRoot:      t.TempDir(),
		EnforceStdlib: true,
	})
	defer eng.Shutdown(context.Background())
	lim := domain.DefaultLimits()
	lim.RunTimeout = 10 * time.Second

	run := func(ex Example, race bool) domain.Result {
		if _, err := eng.Start(domain.Request{Name: ex.ID, Code: ex.Code, Limit: lim, Race: race}); err != nil {
			t.Fatal(err)
		}
		return <-results
	}

	for _, c := range library(t).Categories() {
		for _, ex := range c.Examples {
			t.Run(ex.ID, func(t *testing.T) {
				r := run(ex, false)
				switch ex.Outcome {
				case OutcomeSuccess, OutcomeLeak, OutcomeRace:
					if r.Status != domain.StatusSuccess {
						t.Fatalf("status=%s\ncompiler:%s\nstderr:%s", r.Status, r.Compiler, r.Stderr)
					}
				case OutcomeDeadlock:
					if r.Status != domain.StatusRuntimeError || !strings.Contains(r.Stderr, "deadlock!") {
						t.Fatalf("status=%s stderr=%s", r.Status, r.Stderr)
					}
				case OutcomePanic:
					if r.Status != domain.StatusRuntimeError || !strings.Contains(r.Stderr, "panic:") {
						t.Fatalf("status=%s stderr=%s", r.Status, r.Stderr)
					}
				}
				if ex.Outcome == OutcomeRace && sdk.CGO {
					rr := run(ex, true)
					if !strings.Contains(rr.Stderr, "WARNING: DATA RACE") {
						t.Fatalf("race detector did not report: status=%s compiler=%s", rr.Status, rr.Compiler)
					}
				}
			})
		}
	}
}
