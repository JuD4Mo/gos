// Package storage implements Go's local persistence primitives: XDG-aware
// directories, atomic file writes and versioned JSON documents that survive
// corruption.
package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Paths are the directories Go's writes to.
type Paths struct {
	Config string `json:"config"` // config.json
	Data   string `json:"data"`   // snippets, history
	State  string `json:"state"`  // workspace session, logs
	Cache  string `json:"cache"`  // gopls workspace, std list
}

// DefaultPaths follows the XDG Base Directory spec on Linux
// ($XDG_CONFIG_HOME, $XDG_DATA_HOME, $XDG_STATE_HOME, $XDG_CACHE_HOME)
// and the platform conventions from package os elsewhere.
func DefaultPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}
	data := xdg("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	state := xdg("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	if _, isUnix := os.LookupEnv("HOME"); !isUnix || os.PathSeparator == '\\' {
		data, state = cfg, cfg
	}
	return Rooted(cfg, data, state, cache), nil
}

func xdg(env, fallback string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v
	}
	return fallback
}

// Rooted builds Paths with a "gos" subdirectory under each base.
func Rooted(config, data, state, cache string) Paths {
	return Paths{
		Config: filepath.Join(config, "gos"),
		Data:   filepath.Join(data, "gos"),
		State:  filepath.Join(state, "gos"),
		Cache:  filepath.Join(cache, "gos"),
	}
}

// UnderRoot puts everything below a single directory (tests, portable mode).
func UnderRoot(root string) Paths {
	return Paths{
		Config: filepath.Join(root, "config"),
		Data:   filepath.Join(root, "data"),
		State:  filepath.Join(root, "state"),
		Cache:  filepath.Join(root, "cache"),
	}
}

// Ensure creates all directories with user-only permissions.
func (p Paths) Ensure() error {
	for _, d := range []string{p.Config, p.Data, p.State, p.Cache} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// WriteFileAtomic writes data to a temporary file in the same directory,
// fsyncs it and renames it over path. Readers see either the old or the
// new content, never a partial write.
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Versioned is embedded by every persisted JSON document.
type Versioned struct {
	SchemaVersion int `json:"schemaVersion"`
}

// ErrNewerSchema means the file was written by a newer Go's.
var ErrNewerSchema = errors.New("file was written by a newer version of Go's")

// ReadJSON decodes path into v. It returns (false, nil) when the file does
// not exist. A file that cannot be decoded is moved aside to
// "<name>.corrupt-<timestamp>" (so nothing is lost) and reported as
// (false, *CorruptError) so callers can fall back to defaults.
func ReadJSON(path string, v any) (bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%s", path, time.Now().Format("20060102-150405"))
		_ = os.Rename(path, backup)
		return false, &CorruptError{Path: path, Backup: backup, Err: err}
	}
	return true, nil
}

// CorruptError reports a file that was moved aside.
type CorruptError struct {
	Path, Backup string
	Err          error
}

func (e *CorruptError) Error() string {
	return fmt.Sprintf("%s was unreadable (%v); a copy was kept at %s", e.Path, e.Err, e.Backup)
}

func (e *CorruptError) Unwrap() error { return e.Err }

// WriteJSON atomically writes v as indented JSON with 0600 permissions.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(data, '\n'), 0o600)
}
