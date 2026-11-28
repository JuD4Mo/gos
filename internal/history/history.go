// Package history records every execution so experiments can be revisited
// and restored. Restoring only loads code into the editor; it never runs it.
//
//	history/index.json       newest-first summaries
//	history/entries/<id>.json the full record (code + bounded output)
package history

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gos/internal/domain"
	"gos/internal/snippets"
	"gos/internal/storage"
)

const schemaVersion = 1

// MaxStoredStream caps each of stdout/stderr kept in history. Output limits
// can be several MiB; history keeps a useful, bounded excerpt.
const MaxStoredStream = 256 << 10

var (
	ErrNotFound  = errors.New("history entry not found")
	ErrInvalidID = errors.New("invalid history id")
)

var idRE = regexp.MustCompile(`^[0-9a-f]{6,16}-[0-9a-f]{8}$`)

// Summary is one row of the history list.
type Summary struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	StartedAt time.Time     `json:"startedAt"`
	Status    domain.Status `json:"status"`
	ExitCode  *int          `json:"exitCode,omitempty"`
	CompileMs int64         `json:"compileMs"`
	RunMs     int64         `json:"runMs"`
	Truncated bool          `json:"truncated"`
	Preview   string        `json:"preview"`
	GoVersion string        `json:"goVersion"`
}

// Entry is a full record.
type Entry struct {
	storage.Versioned
	Summary
	Code     string `json:"code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Compiler string `json:"compiler"`
	Message  string `json:"message"`
}

// Retention bounds history growth.
type Retention struct {
	MaxEntries int
	MaxAge     time.Duration // 0 = unlimited
}

type index struct {
	storage.Versioned
	Entries []Summary `json:"entries"`
}

// Store is safe for concurrent use.
type Store struct {
	dir string
	mu  sync.Mutex
	idx index
	ret Retention
	now func() time.Time
}

// Open loads the history in dir.
func Open(dir string, ret Retention) (*Store, error) {
	s := &Store{dir: dir, ret: ret, now: time.Now}
	if err := os.MkdirAll(s.entriesDir(), 0o700); err != nil {
		return nil, err
	}
	s.idx = index{Versioned: storage.Versioned{SchemaVersion: schemaVersion}}
	_, err := storage.ReadJSON(s.indexPath(), &s.idx)
	var corrupt *storage.CorruptError
	if errors.As(err, &corrupt) {
		s.idx = s.rebuild()
		_ = s.writeIndex()
		return s, err
	}
	if err != nil {
		return nil, err
	}
	s.idx.SchemaVersion = schemaVersion
	return s, nil
}

func (s *Store) indexPath() string  { return filepath.Join(s.dir, "index.json") }
func (s *Store) entriesDir() string { return filepath.Join(s.dir, "entries") }
func (s *Store) entryPath(id string) string {
	return filepath.Join(s.entriesDir(), id+".json")
}
func (s *Store) writeIndex() error { return storage.WriteJSON(s.indexPath(), s.idx) }

func (s *Store) rebuild() index {
	idx := index{Versioned: storage.Versioned{SchemaVersion: schemaVersion}}
	files, _ := os.ReadDir(s.entriesDir())
	for _, f := range files {
		var e Entry
		if ok, err := storage.ReadJSON(filepath.Join(s.entriesDir(), f.Name()), &e); ok && err == nil && idRE.MatchString(e.ID) {
			idx.Entries = append(idx.Entries, e.Summary)
		}
	}
	slices.SortFunc(idx.Entries, func(a, b Summary) int { return b.StartedAt.Compare(a.StartedAt) })
	return idx
}

func capString(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	// Do not leave half a UTF-8 character at the end.
	return strings.ToValidUTF8(s[:n], ""), true
}

// Add records a finished execution and applies the retention policy.
func (s *Store) Add(r domain.Result) error {
	if !idRE.MatchString(r.ExecutionID) {
		return ErrInvalidID
	}
	stdout, t1 := capString(r.Stdout, MaxStoredStream)
	stderr, t2 := capString(r.Stderr, MaxStoredStream)
	e := Entry{
		Versioned: storage.Versioned{SchemaVersion: schemaVersion},
		Summary: Summary{
			ID: r.ExecutionID, Name: r.Name, StartedAt: r.StartedAt, Status: r.Status,
			ExitCode: r.ExitCode, CompileMs: r.CompileMs, RunMs: r.RunMs,
			Truncated: r.Truncated || t1 || t2, Preview: snippets.Preview(r.Code, 2), GoVersion: r.GoVersion,
		},
		Code: r.Code, Stdout: stdout, Stderr: stderr, Compiler: r.Compiler, Message: r.Message,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := storage.WriteJSON(s.entryPath(e.ID), e); err != nil {
		return err
	}
	s.idx.Entries = append([]Summary{e.Summary}, s.idx.Entries...)
	s.pruneLocked()
	return s.writeIndex()
}

func (s *Store) pruneLocked() {
	keep := s.idx.Entries[:0]
	var drop []string
	cutoff := time.Time{}
	if s.ret.MaxAge > 0 {
		cutoff = s.now().Add(-s.ret.MaxAge)
	}
	for i, e := range s.idx.Entries {
		tooMany := s.ret.MaxEntries > 0 && i >= s.ret.MaxEntries
		tooOld := !cutoff.IsZero() && e.StartedAt.Before(cutoff)
		if tooMany || tooOld {
			drop = append(drop, e.ID)
			continue
		}
		keep = append(keep, e)
	}
	s.idx.Entries = keep
	for _, id := range drop {
		os.Remove(s.entryPath(id))
	}
}

// SetRetention updates the policy and prunes immediately.
func (s *Store) SetRetention(r Retention) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ret = r
	s.pruneLocked()
	return s.writeIndex()
}

// List returns all summaries, newest first.
func (s *Store) List() []Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.idx.Entries)
}

// Get loads a full entry.
func (s *Store) Get(id string) (Entry, error) {
	if !idRE.MatchString(id) {
		return Entry{}, ErrInvalidID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var e Entry
	ok, err := storage.ReadJSON(s.entryPath(id), &e)
	if err != nil {
		return Entry{}, err
	}
	if !ok {
		return Entry{}, ErrNotFound
	}
	return e, nil
}

// Delete removes one entry.
func (s *Store) Delete(id string) error {
	if !idRE.MatchString(id) {
		return ErrInvalidID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.idx.Entries, func(e Summary) bool { return e.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	s.idx.Entries = slices.Delete(s.idx.Entries, i, i+1)
	if err := os.Remove(s.entryPath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.writeIndex()
}

// Clear removes every entry.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idx.Entries = nil
	if err := os.RemoveAll(s.entriesDir()); err != nil {
		return err
	}
	if err := os.MkdirAll(s.entriesDir(), 0o700); err != nil {
		return err
	}
	return s.writeIndex()
}
