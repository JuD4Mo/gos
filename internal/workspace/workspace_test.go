package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestFreshSession(t *testing.T) {
	s := New(t.TempDir())
	sess := s.Load()
	if len(sess.Tabs) != 1 || sess.Tabs[0].Code != DefaultCode || sess.Tabs[0].Name != "main.go" || sess.Warning != "" {
		t.Fatalf("%+v", sess)
	}
	if sess.State.Active != sess.Tabs[0].ID || sess.Tabs[0].Origin.Kind != "scratch" {
		t.Fatalf("%+v", sess.State)
	}
}

func TestTabsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	a, b := ScratchTab("main.go"), Tab{ID: NewTabID(), Name: "select.go", Origin: Origin{Kind: "example", Ref: "02-concurrency/07-select"}, Baseline: "package main // ex\n"}
	b.Cursor = Cursor{Line: 3, Column: 7}
	if err := s.SaveTab(a.ID, "package main // a\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTab(b.ID, "package main // b\n"); err != nil {
		t.Fatal(err)
	}
	st := DefaultState()
	st.Tabs = []Tab{a, b}
	st.Active = b.ID
	st.Layout.SidebarCollapsed = true
	st.WelcomeSeen = true
	if err := s.SaveState(st); err != nil {
		t.Fatal(err)
	}
	got := New(dir).Load()
	if len(got.Tabs) != 2 || got.State.Active != b.ID || !got.State.WelcomeSeen || !got.State.Layout.SidebarCollapsed {
		t.Fatalf("%+v", got.State)
	}
	if got.Tabs[0].Code != "package main // a\n" || got.Tabs[1].Code != "package main // b\n" ||
		got.Tabs[1].Cursor != (Cursor{3, 7}) || got.Tabs[1].Origin.Ref != "02-concurrency/07-select" || got.Tabs[1].Baseline != "package main // ex\n" {
		t.Fatalf("%+v", got.Tabs)
	}
}

func TestClosedTabsAreDeleted(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	a, b := ScratchTab("a.go"), ScratchTab("b.go")
	s.SaveTab(a.ID, "a")
	s.SaveTab(b.ID, "b")
	st := DefaultState()
	st.Tabs, st.Active = []Tab{a}, a.ID
	if err := s.SaveState(st); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tabs", b.ID+".go")); !os.IsNotExist(err) {
		t.Fatal("code of closed tab still on disk")
	}
}

func TestMigrateV1(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main // v1\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"schemaVersion":1,"name":"waitgroups.go","cursor":{"line":4,"column":2},
		"origin":{"kind":"example","ref":"02-concurrency/09-waitgroups"},"layout":{"sidebarWidth":300,"consoleRatio":0.4,"activeView":"editor"},"welcomeSeen":true}`), 0o600)
	sess := New(dir).Load()
	if len(sess.Tabs) != 1 {
		t.Fatalf("%+v", sess)
	}
	tab := sess.Tabs[0]
	if tab.Code != "package main // v1\n" || tab.Name != "waitgroups.go" || tab.Cursor != (Cursor{4, 2}) ||
		tab.Origin.Kind != "example" || tab.Baseline != tab.Code || !sess.State.WelcomeSeen || sess.State.Layout.SidebarWidth != 300 {
		t.Fatalf("%+v %+v", tab, sess.State)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.go")); !os.IsNotExist(err) {
		t.Fatal("legacy main.go not removed after migration")
	}
	// Second load reads the migrated tab, not defaults.
	if again := New(dir).Load(); again.Tabs[0].Code != "package main // v1\n" {
		t.Fatal("migration not persisted")
	}
}

func TestSanitize(t *testing.T) {
	st := DefaultState()
	good := st.Tabs[0]
	st.Tabs = append(st.Tabs, Tab{ID: "../../etc"}, good, Tab{ID: "ok-1", Cursor: Cursor{-1, 0}})
	st.Active = "missing"
	st.Layout.ConsoleRatio = 3
	st = sanitize(st)
	if len(st.Tabs) != 2 || st.Active != good.ID || st.Tabs[1].Cursor != (Cursor{1, 1}) || st.Tabs[1].Name != "main.go" || st.Layout.ConsoleRatio != 0.32 {
		t.Fatalf("%+v", st)
	}
	if err := New(t.TempDir()).SaveTab("../x", "x"); err != ErrInvalidTab {
		t.Fatalf("err = %v", err)
	}
}

func TestCorruptStateKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{{"), 0o600)
	got := New(dir).Load()
	if got.Warning == "" || len(got.Tabs) != 1 || got.Tabs[0].Code != DefaultCode {
		t.Fatalf("%+v", got)
	}
}

func TestConcurrentSaves(t *testing.T) {
	s := New(t.TempDir())
	st := DefaultState()
	id := st.Tabs[0].ID
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(2)
		go func(i int) { defer wg.Done(); _ = s.SaveTab(id, strings.Repeat("a", i)) }(i)
		go func() { defer wg.Done(); _ = s.SaveState(st) }()
	}
	wg.Wait()
	if sess := s.Load(); sess.Warning != "" {
		t.Fatal(sess.Warning)
	}
}
