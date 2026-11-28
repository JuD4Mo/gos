package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gos/internal/storage"
)

func TestDefaultsAreValid(t *testing.T) {
	d := Defaults()
	if d.Sanitize() != d {
		t.Fatalf("defaults change when sanitized: %+v", d.Sanitize())
	}
	l := d.Limits()
	if l.CompileTimeout != 60*time.Second || l.RunTimeout != 30*time.Second || l.MaxOutputBytes != 2<<20 {
		t.Fatalf("limits = %+v", l)
	}
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSanitizeClamps(t *testing.T) {
	s := Settings{Theme: "neon", FontSize: 99, TabSize: 3, RunTimeoutSec: -4, MaxOutputKiB: 1, GoBinary: "relative/go"}
	s = s.Sanitize()
	if s.Theme != ThemeSongs || s.FontSize != 32 || s.TabSize != 4 || s.RunTimeoutSec != 1 || s.MaxOutputKiB != 16 || s.GoBinary != "" {
		t.Fatalf("%+v", s)
	}
}

func TestZoomSanitize(t *testing.T) {
	cases := map[float64]float64{0: 1, -3: 1, 0.2: 0.5, 1.25: 1.25, 9: 2}
	for in, want := range cases {
		if got := (Settings{Zoom: in}).Sanitize().Zoom; got != want {
			t.Errorf("zoom %v -> %v, want %v", in, got, want)
		}
	}
}

func TestSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Get()
	s.Theme = ThemeInvitation
	s.FontSize = 18
	if _, err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st2.Get(); got.Theme != ThemeInvitation || got.FontSize != 18 {
		t.Fatalf("%+v", got)
	}
}

func TestCorruptConfigFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.json"), []byte("garbage"), 0o600)
	st, err := Open(dir)
	var ce *storage.CorruptError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v", err)
	}
	if st.Get() != Defaults() {
		t.Fatal("expected defaults")
	}
}

func TestNewerSchemaIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"schemaVersion": 99, "theme": "future"}`), 0o600)
	st, err := Open(dir)
	if !errors.Is(err, storage.ErrNewerSchema) || st.Get() != Defaults() {
		t.Fatalf("err=%v", err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != `{"schemaVersion": 99, "theme": "future"}` {
		t.Fatal("file modified")
	}
}
