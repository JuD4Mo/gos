package snippets

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

const code = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tch := make(chan int)\n\tfmt.Println(ch)\n}\n"

func TestCRUD(t *testing.T) {
	s, dir := open(t)
	sn, err := s.Create(Input{Name: "  Channels ", Category: "", Tags: []string{"Chan", "#chan", " basics "}, Code: code})
	if err != nil {
		t.Fatal(err)
	}
	if sn.Name != "Channels" || sn.Category != "General" || len(sn.Tags) != 2 || sn.Tags[0] != "basics" {
		t.Fatalf("%+v", sn.Meta)
	}
	got, err := s.Get(sn.ID)
	if err != nil || got.Code != code {
		t.Fatalf("get: %v %q", err, got.Code)
	}
	time.Sleep(2 * time.Millisecond)
	up, err := s.Update(sn.ID, Input{Name: "Chans", Category: "Concurrency", Code: "package main\n"})
	if err != nil || up.Name != "Chans" || !up.UpdatedAt.After(sn.UpdatedAt) || !up.CreatedAt.Equal(sn.CreatedAt) {
		t.Fatalf("update: %v %+v", err, up.Meta)
	}
	// Reopen from disk.
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, _ = s2.Get(sn.ID)
	if got.Name != "Chans" || got.Code != "package main\n" {
		t.Fatalf("%+v", got)
	}
	if err := s2.Delete(sn.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Get(sn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := os.Stat(s2.sourcePath(sn.ID)); !os.IsNotExist(err) {
		t.Fatal("source file not removed")
	}
}

func TestValidation(t *testing.T) {
	s, _ := open(t)
	if _, err := s.Create(Input{Name: "  "}); !errors.Is(err, ErrNoName) {
		t.Fatal(err)
	}
	if _, err := s.Get("../../etc/passwd"); !errors.Is(err, ErrInvalidID) {
		t.Fatal(err)
	}
	big := make([]byte, MaxSourceBytes+1)
	if _, err := s.Create(Input{Name: "big", Code: string(big)}); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

func TestListFilterSort(t *testing.T) {
	s, _ := open(t)
	a, _ := s.Create(Input{Name: "Worker pool", Category: "Patterns", Tags: []string{"workers"}, Code: code})
	time.Sleep(2 * time.Millisecond)
	b, _ := s.Create(Input{Name: "atomic counter", Category: "Concurrency", Tags: []string{"atomic"}, Code: "package main\n// sync/atomic\n"})
	if l := s.List(Query{}); len(l) != 2 || l[0].ID != b.ID {
		t.Fatalf("default sort: %+v", l)
	}
	if l := s.List(Query{Sort: "name"}); l[0].ID != b.ID || l[1].ID != a.ID {
		t.Fatalf("name sort")
	}
	if l := s.List(Query{Text: "make chan"}); len(l) != 1 || l[0].ID != a.ID {
		t.Fatalf("text search on code: %+v", l)
	}
	if l := s.List(Query{Category: "concurrency"}); len(l) != 1 || l[0].ID != b.ID {
		t.Fatalf("category filter")
	}
	if l := s.List(Query{Tag: "workers"}); len(l) != 1 || l[0].ID != a.ID {
		t.Fatalf("tag filter")
	}
	if l := s.List(Query{}); l[1].Preview != "func main() {\n  ch := make(chan int)\n  fmt.Println(ch)\n}" {
		t.Fatalf("preview = %q", l[1].Preview)
	}
	cats, tags := s.Facets()
	if len(cats) != 2 || len(tags) != 2 {
		t.Fatalf("%v %v", cats, tags)
	}
}

func TestDuplicate(t *testing.T) {
	s, _ := open(t)
	a, _ := s.Create(Input{Name: "Select", Code: code})
	d, err := s.Duplicate(a.ID)
	if err != nil || d.Name != "Select (copy)" || d.Code != code || d.ID == a.ID {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestImportExport(t *testing.T) {
	s, _ := open(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "fan_in.go")
	os.WriteFile(src, []byte(code), 0o644)
	sn, err := s.ImportFile(src)
	if err != nil || sn.Name != "fan_in" || sn.Code != code {
		t.Fatalf("%v %+v", err, sn)
	}
	if _, err := s.ImportFile(filepath.Join(dir, "x.txt")); err == nil {
		t.Fatal("expected error for non-.go file")
	}
	out := filepath.Join(dir, "exported")
	if err := s.ExportFile(sn.ID, out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out + ".go")
	if err != nil || string(raw) != code {
		t.Fatalf("%v %q", err, raw)
	}
	if FileName("Worker Pool: v2!") != "worker_pool_v2.go" {
		t.Fatal(FileName("Worker Pool: v2!"))
	}
}

func TestCorruptIndexIsRebuilt(t *testing.T) {
	s, dir := open(t)
	sn, _ := s.Create(Input{Name: "keep me", Code: code})
	os.WriteFile(filepath.Join(dir, "index.json"), []byte("nope"), 0o600)
	s2, err := Open(dir)
	if err == nil {
		t.Fatal("expected corruption warning")
	}
	got, err := s2.Get(sn.ID)
	if err != nil || got.Code != code {
		t.Fatalf("code lost: %v", err)
	}
}

func TestConcurrentCreates(t *testing.T) {
	s, dir := open(t)
	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Create(Input{Name: "x", Code: code}); err != nil {
				t.Error(err)
			}
			s.List(Query{})
		}()
	}
	wg.Wait()
	s2, _ := Open(dir)
	if n := len(s2.List(Query{})); n != 25 {
		t.Fatalf("persisted %d", n)
	}
}
