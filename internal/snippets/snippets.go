// Package snippets is the user's personal library of Go experiments.
//
// Layout on disk:
//
//	snippets/index.json      metadata of every snippet (schema-versioned)
//	snippets/sources/<id>.go source code, one file per snippet
package snippets

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gos/internal/storage"
)

const (
	schemaVersion = 1
	// MaxSourceBytes bounds imported and saved snippets.
	MaxSourceBytes = 1 << 20
)

var (
	ErrNotFound  = errors.New("snippet not found")
	ErrInvalidID = errors.New("invalid snippet id")
	ErrTooLarge  = fmt.Errorf("snippet exceeds %d KiB", MaxSourceBytes>>10)
	ErrNoName    = errors.New("snippet name is required")
)

var idRE = regexp.MustCompile(`^[a-f0-9]{16}$`)

// Meta is the metadata stored in the index.
type Meta struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Snippet is a snippet with its code.
type Snippet struct {
	Meta
	Code string `json:"code"`
}

// Summary is what list views show.
type Summary struct {
	Meta
	Preview string `json:"preview"`
}

// Input are the user-editable fields.
type Input struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Tags        []string `json:"tags"`
	Code        string   `json:"code"`
}

// Query filters List.
type Query struct {
	Text     string `json:"text"`
	Category string `json:"category"`
	Tag      string `json:"tag"`
	Sort     string `json:"sort"` // "updated" (default) | "created" | "name"
}

type index struct {
	storage.Versioned
	Snippets []Meta `json:"snippets"`
}

// Store manages snippets. A single mutex guards the index and the
// source files, so concurrent operations never observe a half-updated
// library.
type Store struct {
	dir string
	mu  sync.Mutex
	idx index
	now func() time.Time
}

// Open loads the library in dir, creating it if needed.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, now: time.Now}
	if err := os.MkdirAll(s.sourcesDir(), 0o700); err != nil {
		return nil, err
	}
	s.idx = index{Versioned: storage.Versioned{SchemaVersion: schemaVersion}}
	_, err := storage.ReadJSON(s.indexPath(), &s.idx)
	var corrupt *storage.CorruptError
	if errors.As(err, &corrupt) {
		// Rebuild the index from the sources so no code is lost.
		s.idx = s.rebuild()
		if werr := s.writeIndex(); werr != nil {
			return nil, werr
		}
		return s, err
	}
	if err != nil {
		return nil, err
	}
	if s.idx.SchemaVersion > schemaVersion {
		return nil, storage.ErrNewerSchema
	}
	s.idx.SchemaVersion = schemaVersion
	return s, nil
}

func (s *Store) indexPath() string  { return filepath.Join(s.dir, "index.json") }
func (s *Store) sourcesDir() string { return filepath.Join(s.dir, "sources") }
func (s *Store) sourcePath(id string) string {
	return filepath.Join(s.sourcesDir(), id+".go")
}

func (s *Store) rebuild() index {
	idx := index{Versioned: storage.Versioned{SchemaVersion: schemaVersion}}
	entries, _ := os.ReadDir(s.sourcesDir())
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".go")
		if !idRE.MatchString(id) {
			continue
		}
		info, _ := e.Info()
		mod := s.now()
		if info != nil {
			mod = info.ModTime()
		}
		idx.Snippets = append(idx.Snippets, Meta{ID: id, Name: "Recovered " + id[:6], Category: "Recovered", Tags: []string{}, CreatedAt: mod, UpdatedAt: mod})
	}
	return idx
}

func (s *Store) writeIndex() error { return storage.WriteJSON(s.indexPath(), s.idx) }

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func normalize(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	if in.Name == "" {
		return in, ErrNoName
	}
	if utf8.RuneCountInString(in.Name) > 120 {
		in.Name = string([]rune(in.Name)[:120])
	}
	if in.Category == "" {
		in.Category = "General"
	}
	if len(in.Code) > MaxSourceBytes {
		return in, ErrTooLarge
	}
	seen := map[string]bool{}
	tags := []string{}
	for _, t := range in.Tags {
		t = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(t, "#")))
		if t != "" && !seen[t] {
			seen[t] = true
			tags = append(tags, t)
		}
	}
	sort.Strings(tags)
	in.Tags = tags
	return in, nil
}

func (s *Store) find(id string) (int, error) {
	if !idRE.MatchString(id) {
		return -1, ErrInvalidID
	}
	for i, m := range s.idx.Snippets {
		if m.ID == id {
			return i, nil
		}
	}
	return -1, ErrNotFound
}

// Create adds a snippet.
func (s *Store) Create(in Input) (Snippet, error) {
	in, err := normalize(in)
	if err != nil {
		return Snippet{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	m := Meta{ID: newID(), Name: in.Name, Description: in.Description, Category: in.Category, Tags: in.Tags, CreatedAt: now, UpdatedAt: now}
	if err := storage.WriteFileAtomic(s.sourcePath(m.ID), []byte(in.Code), 0o600); err != nil {
		return Snippet{}, err
	}
	s.idx.Snippets = append(s.idx.Snippets, m)
	if err := s.writeIndex(); err != nil {
		s.idx.Snippets = s.idx.Snippets[:len(s.idx.Snippets)-1]
		os.Remove(s.sourcePath(m.ID))
		return Snippet{}, err
	}
	return Snippet{Meta: m, Code: in.Code}, nil
}

// Update replaces a snippet's fields.
func (s *Store) Update(id string, in Input) (Snippet, error) {
	in, err := normalize(in)
	if err != nil {
		return Snippet{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.find(id)
	if err != nil {
		return Snippet{}, err
	}
	if err := storage.WriteFileAtomic(s.sourcePath(id), []byte(in.Code), 0o600); err != nil {
		return Snippet{}, err
	}
	old := s.idx.Snippets[i]
	m := old
	m.Name, m.Description, m.Category, m.Tags, m.UpdatedAt = in.Name, in.Description, in.Category, in.Tags, s.now()
	s.idx.Snippets[i] = m
	if err := s.writeIndex(); err != nil {
		s.idx.Snippets[i] = old
		return Snippet{}, err
	}
	return Snippet{Meta: m, Code: in.Code}, nil
}

// Get returns a snippet with its code.
func (s *Store) Get(id string) (Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.find(id)
	if err != nil {
		return Snippet{}, err
	}
	code, err := os.ReadFile(s.sourcePath(id))
	if errors.Is(err, fs.ErrNotExist) {
		code, err = nil, nil
	}
	if err != nil {
		return Snippet{}, err
	}
	return Snippet{Meta: s.idx.Snippets[i], Code: string(code)}, nil
}

// Delete removes a snippet.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.find(id)
	if err != nil {
		return err
	}
	old := slices.Clone(s.idx.Snippets)
	s.idx.Snippets = slices.Delete(s.idx.Snippets, i, i+1)
	if err := s.writeIndex(); err != nil {
		s.idx.Snippets = old
		return err
	}
	if err := os.Remove(s.sourcePath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Duplicate copies a snippet as "<name> (copy)".
func (s *Store) Duplicate(id string) (Snippet, error) {
	src, err := s.Get(id)
	if err != nil {
		return Snippet{}, err
	}
	return s.Create(Input{Name: src.Name + " (copy)", Description: src.Description, Category: src.Category, Tags: src.Tags, Code: src.Code})
}

// List returns summaries matching q.
func (s *Store) List(q Query) []Summary {
	s.mu.Lock()
	metas := slices.Clone(s.idx.Snippets)
	s.mu.Unlock()

	text := strings.ToLower(strings.TrimSpace(q.Text))
	out := make([]Summary, 0, len(metas))
	for _, m := range metas {
		if q.Category != "" && !strings.EqualFold(m.Category, q.Category) {
			continue
		}
		if q.Tag != "" && !slices.Contains(m.Tags, strings.ToLower(q.Tag)) {
			continue
		}
		code, _ := os.ReadFile(s.sourcePath(m.ID))
		if text != "" && !matches(m, string(code), text) {
			continue
		}
		out = append(out, Summary{Meta: m, Preview: Preview(string(code), 4)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		switch q.Sort {
		case "name":
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		case "created":
			return out[i].CreatedAt.After(out[j].CreatedAt)
		default:
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
	})
	return out
}

func matches(m Meta, code, text string) bool {
	hay := strings.ToLower(m.Name + "\n" + m.Description + "\n" + m.Category + "\n" + strings.Join(m.Tags, " ") + "\n" + code)
	for _, word := range strings.Fields(text) {
		if !strings.Contains(hay, word) {
			return false
		}
	}
	return true
}

// Facets returns the distinct categories and tags in the library.
func (s *Store) Facets() (categories, tags []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, ts := map[string]bool{}, map[string]bool{}
	for _, m := range s.idx.Snippets {
		cs[m.Category] = true
		for _, t := range m.Tags {
			ts[t] = true
		}
	}
	categories, tags = []string{}, []string{}
	for c := range cs {
		categories = append(categories, c)
	}
	for t := range ts {
		tags = append(tags, t)
	}
	sort.Strings(categories)
	sort.Strings(tags)
	return categories, tags
}

// Preview returns up to n interesting lines of code: it skips the package
// clause and import block, which are the same in almost every snippet.
func Preview(code string, n int) string {
	lines := strings.Split(code, "\n")
	var out []string
	inImport := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "package "):
			continue
		case strings.HasPrefix(t, "import ("):
			inImport = true
			continue
		case inImport:
			if t == ")" {
				inImport = false
			}
			continue
		case strings.HasPrefix(t, "import "), t == "":
			continue
		}
		out = append(out, strings.ReplaceAll(l, "\t", "  "))
		if len(out) == n {
			break
		}
	}
	return strings.Join(out, "\n")
}

// ImportFile creates a snippet from a .go file on disk. The code is only
// stored, never executed.
func (s *Store) ImportFile(path string) (Snippet, error) {
	if !strings.EqualFold(filepath.Ext(path), ".go") {
		return Snippet{}, errors.New("only .go files can be imported")
	}
	info, err := os.Stat(path)
	if err != nil {
		return Snippet{}, err
	}
	if !info.Mode().IsRegular() {
		return Snippet{}, errors.New("not a regular file")
	}
	if info.Size() > MaxSourceBytes {
		return Snippet{}, ErrTooLarge
	}
	code, err := os.ReadFile(path)
	if err != nil {
		return Snippet{}, err
	}
	if !utf8.Valid(code) {
		return Snippet{}, errors.New("file is not valid UTF-8 text")
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return s.Create(Input{Name: name, Category: "Imported", Tags: []string{"imported"}, Code: string(code)})
}

// ExportFile writes a snippet's code to path.
func (s *Store) ExportFile(id, path string) error {
	sn, err := s.Get(id)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		return errors.New("export path must be absolute")
	}
	if filepath.Ext(path) == "" {
		path += ".go"
	}
	return storage.WriteFileAtomic(path, []byte(sn.Code), 0o644)
}

// FileName suggests a file name for exporting a snippet.
func FileName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('_')
		}
	}
	base := strings.Trim(b.String(), "_")
	if base == "" {
		base = "snippet"
	}
	return base + ".go"
}
