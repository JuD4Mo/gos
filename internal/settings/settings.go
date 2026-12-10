// Package settings stores user preferences in config.json.
package settings

import (
	"errors"
	"path/filepath"
	"sync"
	"time"

	"gos/internal/domain"
	"gos/internal/storage"
)

const schemaVersion = 1

// Theme identifiers.
const (
	ThemeSongs      = "songs-of-go"      // dark
	ThemeInvitation = "invitation-to-go" // light
)

// Settings are all user preferences. Field names are part of the JSON
// schema and of the frontend contract.
type Settings struct {
	storage.Versioned
	Theme string `json:"theme"`

	FontSize     int  `json:"fontSize"`
	TabSize      int  `json:"tabSize"`
	InsertSpaces bool `json:"insertSpaces"`
	WordWrap     bool `json:"wordWrap"`
	Minimap      bool `json:"minimap"`
	Ligatures    bool `json:"ligatures"`
	// Zoom scales the whole interface (1 = 100 %).
	Zoom float64 `json:"zoom"`

	GoBinary      string `json:"goBinary"`    // empty = auto-detect
	GoplsBinary   string `json:"goplsBinary"` // empty = auto-detect
	EnforceStdlib bool   `json:"enforceStdlib"`
	RaceDetector  bool   `json:"raceDetector"`

	CompileTimeoutSec int `json:"compileTimeoutSec"`
	RunTimeoutSec     int `json:"runTimeoutSec"`
	MaxOutputKiB      int `json:"maxOutputKiB"`

	HistoryEnabled    bool `json:"historyEnabled"`
	HistoryMaxEntries int  `json:"historyMaxEntries"`
	HistoryMaxAgeDays int  `json:"historyMaxAgeDays"` // 0 = keep forever

	FormatOnRun     bool `json:"formatOnRun"`
	Autosave        bool `json:"autosave"`
	AutosaveDelayMs int  `json:"autosaveDelayMs"`
	LearnHarness    bool `json:"learnHarness"`
}

// Defaults returns the factory settings.
func Defaults() Settings {
	return Settings{
		Versioned:         storage.Versioned{SchemaVersion: schemaVersion},
		Theme:             ThemeSongs,
		FontSize:          14,
		TabSize:           4,
		InsertSpaces:      false, // gofmt uses tabs
		WordWrap:          false,
		Minimap:           false,
		Ligatures:         false,
		Zoom:              1,
		EnforceStdlib:     true,
		CompileTimeoutSec: 60,
		RunTimeoutSec:     30,
		MaxOutputKiB:      2048,
		HistoryEnabled:    true,
		HistoryMaxEntries: 200,
		HistoryMaxAgeDays: 30,
		FormatOnRun:       false,
		Autosave:          true,
		AutosaveDelayMs:   600,
	}
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// Sanitize forces every value into its valid range. Unknown themes fall
// back to the default; tab sizes snap to 2, 4 or 8.
func (s Settings) Sanitize() Settings {
	d := Defaults()
	s.SchemaVersion = schemaVersion
	if s.Theme != ThemeSongs && s.Theme != ThemeInvitation {
		s.Theme = d.Theme
	}
	s.FontSize = clamp(s.FontSize, 10, 32)
	switch s.TabSize {
	case 2, 4, 8:
	default:
		s.TabSize = d.TabSize
	}
	s.CompileTimeoutSec = clamp(s.CompileTimeoutSec, 5, 600)
	s.RunTimeoutSec = clamp(s.RunTimeoutSec, 1, 3600)
	s.MaxOutputKiB = clamp(s.MaxOutputKiB, 16, 64*1024)
	s.HistoryMaxEntries = clamp(s.HistoryMaxEntries, 1, 5000)
	s.HistoryMaxAgeDays = clamp(s.HistoryMaxAgeDays, 0, 3650)
	s.AutosaveDelayMs = clamp(s.AutosaveDelayMs, 200, 10000)
	if s.Zoom != s.Zoom || s.Zoom <= 0 { // NaN, missing (old config) or invalid
		s.Zoom = 1
	}
	s.Zoom = max(0.5, min(s.Zoom, 2))
	if s.GoBinary != "" && !filepath.IsAbs(s.GoBinary) {
		s.GoBinary = ""
	}
	if s.GoplsBinary != "" && !filepath.IsAbs(s.GoplsBinary) {
		s.GoplsBinary = ""
	}
	return s
}

// Limits converts the settings into execution limits.
func (s Settings) Limits() domain.Limits {
	return domain.Limits{
		CompileTimeout: time.Duration(s.CompileTimeoutSec) * time.Second,
		RunTimeout:     time.Duration(s.RunTimeoutSec) * time.Second,
		MaxOutputBytes: int64(s.MaxOutputKiB) << 10,
	}
}

// Store persists Settings. Safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	cur  Settings
}

// Open loads config.json from dir, falling back to defaults. A corrupt file
// is preserved and reported through the returned warning.
func Open(dir string) (*Store, error) {
	st := &Store{path: filepath.Join(dir, "config.json")}
	s := Defaults()
	_, err := storage.ReadJSON(st.path, &s)
	var corrupt *storage.CorruptError
	if err != nil && !errors.As(err, &corrupt) {
		return nil, err
	}
	if s.SchemaVersion > schemaVersion {
		// Written by a newer Go's: keep it untouched, run with defaults.
		st.cur = Defaults()
		return st, storage.ErrNewerSchema
	}
	st.cur = s.Sanitize()
	return st, err
}

// Get returns a copy of the current settings.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cur
}

// Save validates and persists s, returning what was stored.
func (st *Store) Save(s Settings) (Settings, error) {
	s = s.Sanitize()
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := storage.WriteJSON(st.path, s); err != nil {
		return st.cur, err
	}
	st.cur = s
	return s, nil
}

// Reset restores the defaults.
func (st *Store) Reset() (Settings, error) { return st.Save(Defaults()) }
