// Package workspace persists the open experiments (editor tabs): their
// source code and the editor/layout state needed to restore the session on
// the next launch.
//
// Layout on disk:
//
//	workspace/state.json      tabs, active tab, layout (schema v2)
//	workspace/tabs/<id>.go    source of each open tab
//	workspace/main.go         schema v1 (single document), migrated on load
package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gos/internal/storage"
)

const schemaVersion = 2

// MaxTabs bounds how many tabs a session keeps.
const MaxTabs = 40

// DefaultCode is what a brand-new experiment contains.
const DefaultCode = `package main

import "fmt"

func main() {
	fmt.Println("Hello from a little space for Go.")
}
`

// ErrInvalidTab is returned for malformed tab ids.
var ErrInvalidTab = errors.New("invalid tab id")

var tabIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Cursor is a 1-based editor position.
type Cursor struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// Layout captures panel geometry.
type Layout struct {
	SidebarCollapsed bool    `json:"sidebarCollapsed"`
	SidebarWidth     int     `json:"sidebarWidth"`
	ConsoleRatio     float64 `json:"consoleRatio"` // console height / editor area
	ConsoleCollapsed bool    `json:"consoleCollapsed"`
	ActiveView       string  `json:"activeView"`
}

// Origin records where a tab's code came from, so "Save snippet" can update
// the snippet instead of creating a duplicate, and so opening the same
// example twice focuses the existing tab.
type Origin struct {
	Kind string `json:"kind"` // "scratch" | "snippet" | "example" | "history"
	Ref  string `json:"ref,omitempty"`
}

// Tab is one open experiment (without its code).
type Tab struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Origin    Origin  `json:"origin"`
	Cursor    Cursor  `json:"cursor"`
	ScrollTop float64 `json:"scrollTop"`
	// Baseline is the code as it was loaded or last saved as a snippet;
	// the tab is "dirty" while its code differs from it.
	Baseline string `json:"baseline"`
}

// State is everything about the session except the code.
type State struct {
	storage.Versioned
	Tabs        []Tab     `json:"tabs"`
	Active      string    `json:"active"`
	Layout      Layout    `json:"layout"`
	WelcomeSeen bool      `json:"welcomeSeen"`
	SavedAt     time.Time `json:"savedAt"`

	// Schema v1 fields, read only for migration.
	LegacyName   string  `json:"name,omitempty"`
	LegacyCursor *Cursor `json:"cursor,omitempty"`
	LegacyOrigin *Origin `json:"origin,omitempty"`
}

// TabCode is a tab together with its source.
type TabCode struct {
	Tab
	Code string `json:"code"`
}

// Session is what the frontend receives on startup.
type Session struct {
	Tabs    []TabCode `json:"tabs"`
	State   State     `json:"state"`
	Warning string    `json:"warning,omitempty"`
}

// NewTabID returns a fresh random tab id.
func NewTabID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "t" + hex.EncodeToString(b[:])
}

// ScratchTab is a new playground tab with the default code.
func ScratchTab(name string) Tab {
	return Tab{ID: NewTabID(), Name: name, Origin: Origin{Kind: "scratch"}, Cursor: Cursor{Line: 6, Column: 2}}
}

// DefaultState is the state of a first launch: one scratch tab.
func DefaultState() State {
	t := ScratchTab("main.go")
	return State{
		Versioned: storage.Versioned{SchemaVersion: schemaVersion},
		Tabs:      []Tab{t},
		Active:    t.ID,
		Layout:    Layout{SidebarWidth: 248, ConsoleRatio: 0.32, ActiveView: "editor"},
	}
}

// Store persists the workspace under dir. Writes are serialised by a mutex
// so overlapping autosaves cannot interleave.
type Store struct {
	dir string
	mu  sync.Mutex
}

// New creates a store rooted at dir.
func New(dir string) *Store { return &Store{dir: dir} }

func (s *Store) legacyCodePath() string { return filepath.Join(s.dir, "main.go") }
func (s *Store) statePath() string      { return filepath.Join(s.dir, "state.json") }
func (s *Store) tabsDir() string        { return filepath.Join(s.dir, "tabs") }
func (s *Store) tabPath(id string) string {
	return filepath.Join(s.tabsDir(), id+".go")
}

// Load restores the previous session, or a fresh one.
func (s *Store) Load() Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	var warnings []string
	st := State{}
	ok, err := storage.ReadJSON(s.statePath(), &st)
	if err != nil {
		warnings = append(warnings, err.Error())
		ok = false
	}
	if !ok {
		st = State{}
	}

	// Migrate schema v1: one document in workspace/main.go.
	if len(st.Tabs) == 0 {
		code, rerr := os.ReadFile(s.legacyCodePath())
		if rerr == nil || ok {
			t := ScratchTab("main.go")
			if st.LegacyName != "" {
				t.Name = st.LegacyName
			}
			if st.LegacyCursor != nil {
				t.Cursor = *st.LegacyCursor
			}
			if st.LegacyOrigin != nil && st.LegacyOrigin.Kind != "" {
				t.Origin = *st.LegacyOrigin
			}
			code := string(code)
			if rerr != nil {
				code = DefaultCode
			}
			if t.Origin.Kind != "scratch" {
				t.Baseline = code
			}
			if werr := s.writeTabLocked(t.ID, code); werr == nil {
				st.Tabs, st.Active = []Tab{t}, t.ID
				// Persist the migrated state before dropping the v1 file, so a
				// crash in between can never lose the code.
				if werr := storage.WriteJSON(s.statePath(), sanitize(st)); werr == nil {
					_ = os.Remove(s.legacyCodePath())
				}
			}
		}
	}

	st = sanitize(st)
	sess := Session{State: st}
	for _, t := range st.Tabs {
		raw, err := os.ReadFile(s.tabPath(t.ID))
		code := string(raw)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			code = DefaultCode
		case err != nil:
			warnings = append(warnings, "Could not read "+t.Name+": "+err.Error())
			code = DefaultCode
		}
		sess.Tabs = append(sess.Tabs, TabCode{Tab: t, Code: code})
	}
	sess.Warning = strings.Join(warnings, "\n")
	return sess
}

func sanitize(st State) State {
	d := DefaultState()
	st.SchemaVersion = schemaVersion
	st.LegacyName, st.LegacyCursor, st.LegacyOrigin = "", nil, nil

	seen := map[string]bool{}
	tabs := make([]Tab, 0, len(st.Tabs))
	for _, t := range st.Tabs {
		if !tabIDRE.MatchString(t.ID) || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			t.Name = "main.go"
		}
		if t.Origin.Kind == "" {
			t.Origin.Kind = "scratch"
		}
		t.Cursor.Line = max(1, t.Cursor.Line)
		t.Cursor.Column = max(1, t.Cursor.Column)
		tabs = append(tabs, t)
		if len(tabs) == MaxTabs {
			break
		}
	}
	if len(tabs) == 0 {
		tabs = d.Tabs
	}
	st.Tabs = tabs
	if !seen[st.Active] {
		st.Active = tabs[0].ID
	}

	if st.Layout.SidebarWidth < 180 || st.Layout.SidebarWidth > 480 {
		st.Layout.SidebarWidth = d.Layout.SidebarWidth
	}
	if st.Layout.ConsoleRatio < 0.1 || st.Layout.ConsoleRatio > 0.85 {
		st.Layout.ConsoleRatio = d.Layout.ConsoleRatio
	}
	if st.Layout.ActiveView == "" {
		st.Layout.ActiveView = d.Layout.ActiveView
	}
	return st
}

func (s *Store) writeTabLocked(id, code string) error {
	if !tabIDRE.MatchString(id) {
		return ErrInvalidTab
	}
	return storage.WriteFileAtomic(s.tabPath(id), []byte(code), 0o600)
}

// SaveTab atomically stores the source of one tab.
func (s *Store) SaveTab(id, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeTabLocked(id, code)
}

// SaveState stores the session state and deletes the code of tabs that are
// no longer open.
func (s *Store) SaveState(st State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st = sanitize(st)
	st.SavedAt = time.Now()
	if err := storage.WriteJSON(s.statePath(), st); err != nil {
		return err
	}
	open := map[string]bool{}
	for _, t := range st.Tabs {
		open[t.ID] = true
	}
	entries, _ := os.ReadDir(s.tabsDir())
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".go")
		if strings.HasSuffix(e.Name(), ".go") && !open[id] {
			_ = os.Remove(filepath.Join(s.tabsDir(), e.Name()))
		}
	}
	return nil
}

// Clear removes the saved session.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.RemoveAll(s.tabsDir()); err != nil {
		return err
	}
	for _, p := range []string{s.legacyCodePath(), s.statePath()} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
