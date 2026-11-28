// Package golang wraps everything Go's needs from the locally installed Go
// toolchain: discovering the SDK, building a predictable environment for
// it, knowing which packages belong to the standard library, and
// formatting source code.
package golang

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MinMinor is the oldest supported Go 1.x minor version. Go 1.22 is the
// first release with per-iteration loop variables, which the concurrency
// examples (and most modern Go code written in goroutines) rely on.
const MinMinor = 22

// ErrNotFound is returned when no Go executable can be located.
var ErrNotFound = errors.New("go executable not found")

// SDK describes a detected Go installation.
type SDK struct {
	Path       string `json:"path"`
	Version    string `json:"version"` // e.g. "go1.27.1"
	GOROOT     string `json:"goroot"`
	GOPATH     string `json:"gopath"`
	GOCACHE    string `json:"gocache"`
	GOMODCACHE string `json:"gomodcache"`
	GOOS       string `json:"goos"`
	GOARCH     string `json:"goarch"`
	CGO        bool   `json:"cgo"`
	Supported  bool   `json:"supported"`
	Problem    string `json:"problem,omitempty"`
}

// LanguageVersion returns the "1.N" form used in go.mod files.
func (s SDK) LanguageVersion() string {
	major, minor, ok := parseVersion(s.Version)
	if !ok {
		return "1.22"
	}
	return fmt.Sprintf("%d.%d", major, minor)
}

var versionRE = regexp.MustCompile(`^go(\d+)\.(\d+)`)

func parseVersion(v string) (major, minor int, ok bool) {
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return 0, 0, false
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, true
}

// Candidates lists where Go's looks for the go command, in order. A
// desktop launcher often starts apps with a minimal PATH, so common
// install locations are probed explicitly.
func Candidates(configured string) []string {
	var out []string
	if configured != "" {
		out = append(out, configured)
	}
	if p, err := exec.LookPath("go"); err == nil {
		out = append(out, p)
	}
	if goroot := os.Getenv("GOROOT"); goroot != "" {
		out = append(out, filepath.Join(goroot, "bin", "go"))
	}
	out = append(out, "/usr/local/go/bin/go", "/usr/lib/go/bin/go", "/usr/bin/go", "/snap/bin/go")
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, "go", "bin", "go"), filepath.Join(home, ".local", "go", "bin", "go"))
		// Toolchains installed with golang.org/dl.
		if matches, _ := filepath.Glob(filepath.Join(home, "sdk", "go1.*", "bin", "go")); len(matches) > 0 {
			out = append(out, matches[len(matches)-1])
		}
	}
	return dedupe(out)
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, p := range in {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// Detect finds and inspects a Go SDK. When configured is non-empty and
// points at a working go binary it wins; otherwise the usual locations
// are probed.
func Detect(ctx context.Context, configured string) (SDK, error) {
	return detectFrom(ctx, Candidates(configured))
}

func detectFrom(ctx context.Context, candidates []string) (SDK, error) {
	var lastErr error = ErrNotFound
	for _, cand := range candidates {
		info, err := os.Stat(cand)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		sdk, err := Inspect(ctx, cand)
		if err != nil {
			lastErr = err
			continue
		}
		return sdk, nil
	}
	return SDK{}, lastErr
}

// Inspect runs `go env -json` on the given binary.
func Inspect(ctx context.Context, goBin string) (SDK, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, "env", "-json",
		"GOVERSION", "GOROOT", "GOPATH", "GOCACHE", "GOMODCACHE", "GOOS", "GOARCH", "CGO_ENABLED")
	cmd.Env = BaseEnv(SDK{})
	out, err := cmd.Output()
	if err != nil {
		return SDK{}, fmt.Errorf("inspect %s: %w", goBin, err)
	}
	var env map[string]string
	if err := json.Unmarshal(out, &env); err != nil {
		return SDK{}, fmt.Errorf("inspect %s: %w", goBin, err)
	}
	abs, _ := filepath.Abs(goBin)
	sdk := SDK{
		Path:       abs,
		Version:    env["GOVERSION"],
		GOROOT:     env["GOROOT"],
		GOPATH:     env["GOPATH"],
		GOCACHE:    env["GOCACHE"],
		GOMODCACHE: env["GOMODCACHE"],
		GOOS:       env["GOOS"],
		GOARCH:     env["GOARCH"],
		CGO:        env["CGO_ENABLED"] == "1",
	}
	major, minor, ok := parseVersion(sdk.Version)
	switch {
	case !ok:
		sdk.Problem = fmt.Sprintf("unrecognised Go version %q", sdk.Version)
	case major == 1 && minor < MinMinor:
		sdk.Problem = fmt.Sprintf("%s is too old; Go's needs go1.%d or newer", sdk.Version, MinMinor)
	default:
		sdk.Supported = true
	}
	return sdk, nil
}

// passthroughEnv are variables forwarded from Go's own environment. The
// list is an allowlist on purpose: cloud credentials, tokens and other
// secrets in the user's shell never reach user programs or the toolchain.
var passthroughEnv = []string{
	"HOME", "USER", "LOGNAME", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "TMPDIR",
	"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "CC", "CXX", "PKG_CONFIG_PATH",
}

// BaseEnv returns the environment used to invoke the go command. It pins
// the toolchain to the local SDK and disables every network path.
func BaseEnv(sdk SDK) []string {
	env := make([]string, 0, 24)
	for _, k := range passthroughEnv {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	path := os.Getenv("PATH")
	if sdk.GOROOT != "" {
		path = filepath.Join(sdk.GOROOT, "bin") + string(os.PathListSeparator) + path
	}
	env = append(env, "PATH="+path)
	if sdk.GOROOT != "" {
		env = append(env, "GOROOT="+sdk.GOROOT)
	}
	if sdk.GOPATH != "" {
		env = append(env, "GOPATH="+sdk.GOPATH)
	}
	if sdk.GOCACHE != "" {
		// Reusing the user's build cache keeps rebuilds of fmt & co. instant.
		env = append(env, "GOCACHE="+sdk.GOCACHE)
	}
	if sdk.GOMODCACHE != "" {
		env = append(env, "GOMODCACHE="+sdk.GOMODCACHE)
	}
	env = append(env,
		"GOPROXY=off",       // never download modules
		"GOTOOLCHAIN=local", // never download a different toolchain
		"GOWORK=off",        // ignore any go.work in parent dirs
		"GOFLAGS=-mod=mod",
		"GONOSUMDB=*",
		"GOSUMDB=off",
		"GOTELEMETRY=off",
	)
	return env
}

// ProgramEnv is the environment for the compiled user program: the same
// allowlist without toolchain configuration.
func ProgramEnv() []string {
	env := make([]string, 0, 16)
	for _, k := range passthroughEnv {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	env = append(env, "PATH="+os.Getenv("PATH"), "TERM=dumb", "GOS_PLAYGROUND=1")
	return env
}

// StdLib caches the set of standard-library import paths per SDK.
type StdLib struct {
	mu    sync.Mutex
	cache map[string]map[string]bool // key: sdk path + version
}

// Packages returns the import paths of the standard library of sdk,
// obtained from `go list std` (computed once per SDK).
func (s *StdLib) Packages(ctx context.Context, sdk SDK) (map[string]bool, error) {
	key := sdk.Path + "@" + sdk.Version
	s.mu.Lock()
	defer s.mu.Unlock()
	if pkgs, ok := s.cache[key]; ok {
		return pkgs, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sdk.Path, "list", "std")
	cmd.Env = BaseEnv(sdk)
	cmd.Dir = os.TempDir()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list std: %w", err)
	}
	pkgs := make(map[string]bool, 400)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			pkgs[line] = true
		}
	}
	if s.cache == nil {
		s.cache = make(map[string]map[string]bool)
	}
	s.cache[key] = pkgs
	return pkgs, nil
}
