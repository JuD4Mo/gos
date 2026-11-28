package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type doc struct {
	Versioned
	Name string `json:"name"`
}

func TestWriteReadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "doc.json")
	if err := WriteJSON(path, doc{Versioned{1}, "hi"}); err != nil {
		t.Fatal(err)
	}
	var d doc
	ok, err := ReadJSON(path, &d)
	if !ok || err != nil || d.Name != "hi" || d.SchemaVersion != 1 {
		t.Fatalf("ok=%v err=%v d=%+v", ok, err, d)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %v", info.Mode().Perm())
	}
}

func TestReadMissing(t *testing.T) {
	var d doc
	ok, err := ReadJSON(filepath.Join(t.TempDir(), "nope.json"), &d)
	if ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestCorruptFileIsMovedAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte("{not json"), 0o600)
	var d doc
	ok, err := ReadJSON(path, &d)
	var ce *CorruptError
	if ok || !errors.As(err, &ce) {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("corrupt file still in place")
	}
	backup, err := os.ReadFile(ce.Backup)
	if err != nil || string(backup) != "{not json" {
		t.Fatalf("backup = %q, %v", backup, err)
	}
}

func TestAtomicWritesUnderConcurrency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.json")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = WriteJSON(path, doc{Versioned{1}, strings.Repeat("x", i*100)})
		}(i)
	}
	wg.Wait()
	var d doc
	if ok, err := ReadJSON(path, &d); !ok || err != nil {
		t.Fatalf("final file unreadable: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestPathsEnsure(t *testing.T) {
	p := UnderRoot(t.TempDir())
	if err := p.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{p.Config, p.Data, p.State, p.Cache} {
		info, err := os.Stat(d)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", d, err, info.Mode())
		}
	}
}

func TestDefaultPathsRespectXDG(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "c"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "d"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "k"))
	p, err := DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	want := Rooted(filepath.Join(root, "c"), filepath.Join(root, "d"), filepath.Join(root, "s"), filepath.Join(root, "k"))
	if p != want {
		t.Fatalf("got %+v want %+v", p, want)
	}
}
