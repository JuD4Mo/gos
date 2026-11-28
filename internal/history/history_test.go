package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gos/internal/domain"
)

func result(i int, at time.Time) domain.Result {
	code := 0
	return domain.Result{
		ExecutionID: fmt.Sprintf("%012x-%08x", at.UnixMilli(), i),
		Name:        "main.go", Code: "package main\n\nfunc main() {}\n", Status: domain.StatusSuccess,
		ExitCode: &code, StartedAt: at, Stdout: "ok\n",
	}
}

func TestAddListGetRestore(t *testing.T) {
	s, err := Open(t.TempDir(), Retention{MaxEntries: 10})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := s.Add(result(i, now.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	l := s.List()
	if len(l) != 3 || !strings.HasSuffix(l[0].ID, "00000002") {
		t.Fatalf("%+v", l)
	}
	e, err := s.Get(l[1].ID)
	if err != nil || e.Code != "package main\n\nfunc main() {}\n" || e.Stdout != "ok\n" || e.Status != domain.StatusSuccess {
		t.Fatalf("%v %+v", err, e)
	}
	if e.Preview != "func main() {}" {
		t.Fatalf("preview %q", e.Preview)
	}
}

func TestRetentionByCountAndAge(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, Retention{MaxEntries: 3, MaxAge: 24 * time.Hour})
	now := time.Now()
	s.Add(result(0, now.Add(-48*time.Hour))) // too old
	for i := 1; i <= 5; i++ {
		s.Add(result(i, now.Add(time.Duration(i)*time.Second)))
	}
	l := s.List()
	if len(l) != 3 || !strings.HasSuffix(l[2].ID, "00000003") {
		t.Fatalf("%+v", l)
	}
	files, _ := os.ReadDir(filepath.Join(dir, "entries"))
	if len(files) != 3 {
		t.Fatalf("%d entry files on disk", len(files))
	}
	s.SetRetention(Retention{MaxEntries: 1})
	if len(s.List()) != 1 {
		t.Fatal("SetRetention did not prune")
	}
}

func TestOutputIsCapped(t *testing.T) {
	s, _ := Open(t.TempDir(), Retention{})
	r := result(1, time.Now())
	r.Stdout = strings.Repeat("x", MaxStoredStream+10)
	s.Add(r)
	e, _ := s.Get(r.ExecutionID)
	if len(e.Stdout) != MaxStoredStream || !e.Truncated {
		t.Fatalf("len=%d truncated=%v", len(e.Stdout), e.Truncated)
	}
}

func TestDeleteAndClear(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, Retention{})
	a, b := result(1, time.Now()), result(2, time.Now())
	s.Add(a)
	s.Add(b)
	if err := s.Delete(a.ExecutionID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(a.ExecutionID); err != ErrNotFound {
		t.Fatalf("%v", err)
	}
	if err := s.Delete("../../x"); err != ErrInvalidID {
		t.Fatal(err)
	}
	s.Clear()
	s2, _ := Open(dir, Retention{})
	if len(s2.List()) != 0 {
		t.Fatal("not cleared")
	}
}

func TestCorruptIndexRebuilt(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, Retention{})
	r := result(7, time.Now())
	s.Add(r)
	os.WriteFile(filepath.Join(dir, "index.json"), []byte("]["), 0o600)
	s2, err := Open(dir, Retention{})
	if err == nil {
		t.Fatal("expected warning")
	}
	if l := s2.List(); len(l) != 1 || l[0].ID != r.ExecutionID {
		t.Fatalf("%+v", l)
	}
}

func TestConcurrentAdds(t *testing.T) {
	s, _ := Open(t.TempDir(), Retention{MaxEntries: 50})
	var wg sync.WaitGroup
	now := time.Now()
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); s.Add(result(i, now)); s.List() }(i)
	}
	wg.Wait()
	if len(s.List()) != 40 {
		t.Fatal(len(s.List()))
	}
}
