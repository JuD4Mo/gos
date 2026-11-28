// Package learning exposes the built-in, read-only library of educational
// examples organised by concept.
package learning

import (
	"bufio"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Outcome is what an example is expected to do when run.
type Outcome string

const (
	OutcomeSuccess  Outcome = "success"
	OutcomeDeadlock Outcome = "deadlock"
	OutcomePanic    Outcome = "panic"
	OutcomeRace     Outcome = "race"
	OutcomeLeak     Outcome = "leak"
)

// Example is one runnable program with its explanation.
type Example struct {
	ID          string  `json:"id"` // e.g. "02-concurrency/07-select"
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Concept     string  `json:"concept"`
	Level       string  `json:"level"`
	Outcome     Outcome `json:"outcome"`
	Problematic bool    `json:"problematic"`
	Summary     string  `json:"summary"`
	Expected    string  `json:"expected"`
	Code        string  `json:"code"`
}

// Category groups examples.
type Category struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Blurb    string    `json:"blurb"`
	Examples []Example `json:"examples"`
}

var categoryInfo = map[string][2]string{
	"01-fundamentals": {"Go fundamentals", "The building blocks: values, types, functions and errors."},
	"02-concurrency":  {"Concurrency", "Goroutines, channels and the sync package."},
	"03-context":      {"Context", "Cancellation, deadlines and request-scoped values."},
	"04-patterns":     {"Concurrency patterns", "Shapes that keep showing up in concurrent Go."},
	"05-problems":     {"Common problems", "Intentionally broken programs. Run them, read the failure, fix them."},
}

// Library is the parsed catalogue.
type Library struct {
	categories []Category
	byID       map[string]Example
}

// Load parses every example in fsys (rooted so that categories are its
// top-level directories).
func Load(fsys fs.FS) (*Library, error) {
	lib := &Library{byID: map[string]Example{}}
	dirs, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		info, ok := categoryInfo[d.Name()]
		if !ok {
			info = [2]string{d.Name(), ""}
		}
		cat := Category{ID: d.Name(), Title: info[0], Blurb: info[1]}
		files, err := fs.ReadDir(fsys, d.Name())
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.IsDir() || path.Ext(f.Name()) != ".go" {
				continue
			}
			raw, err := fs.ReadFile(fsys, path.Join(d.Name(), f.Name()))
			if err != nil {
				return nil, err
			}
			ex, err := parse(string(raw))
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", d.Name(), f.Name(), err)
			}
			ex.ID = d.Name() + "/" + strings.TrimSuffix(f.Name(), ".go")
			ex.Category = cat.Title
			cat.Examples = append(cat.Examples, ex)
			lib.byID[ex.ID] = ex
		}
		sort.Slice(cat.Examples, func(i, j int) bool { return cat.Examples[i].ID < cat.Examples[j].ID })
		lib.categories = append(lib.categories, cat)
	}
	sort.Slice(lib.categories, func(i, j int) bool { return lib.categories[i].ID < lib.categories[j].ID })
	return lib, nil
}

func parse(raw string) (Example, error) {
	var ex Example
	sc := bufio.NewScanner(strings.NewReader(raw))
	consumed := 0
	for sc.Scan() {
		line := sc.Text()
		consumed += len(line) + 1
		if line == "// ---" {
			ex.Code = raw[consumed:]
			break
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "// "), ": ")
		if !ok {
			return ex, fmt.Errorf("bad header line %q", line)
		}
		switch k {
		case "title":
			ex.Title = v
		case "concept":
			ex.Concept = v
		case "level":
			ex.Level = v
		case "outcome":
			ex.Outcome = Outcome(v)
		case "summary":
			ex.Summary = v
		case "expected":
			ex.Expected = v
		}
	}
	if ex.Code == "" || ex.Title == "" {
		return ex, fmt.Errorf("missing header or code")
	}
	switch ex.Level {
	case "beginner", "intermediate", "advanced":
	default:
		return ex, fmt.Errorf("invalid level %q", ex.Level)
	}
	switch ex.Outcome {
	case OutcomeSuccess, OutcomeDeadlock, OutcomePanic, OutcomeRace, OutcomeLeak:
	default:
		return ex, fmt.Errorf("invalid outcome %q", ex.Outcome)
	}
	ex.Problematic = ex.Outcome != OutcomeSuccess || strings.HasPrefix(ex.Summary, "INTENTIONALLY BROKEN")
	return ex, nil
}

// Categories returns the catalogue. The slices are copies; callers cannot
// modify the built-in examples.
func (l *Library) Categories() []Category {
	out := make([]Category, len(l.categories))
	for i, c := range l.categories {
		c.Examples = append([]Example(nil), c.Examples...)
		out[i] = c
	}
	return out
}

// Get returns one example by id.
func (l *Library) Get(id string) (Example, bool) {
	ex, ok := l.byID[id]
	return ex, ok
}

// Count returns the number of examples.
func (l *Library) Count() int { return len(l.byID) }
