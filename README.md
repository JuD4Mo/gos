<p align="center"><img src="assets/brand/icon.svg" width="112" alt="Go's icon"></p>

<h1 align="center">Go's</h1>
<p align="center"><em>A little space for Go.</em><br>Write. Run. Experiment. Repeat.</p>

Go's is a local, offline desktop playground for Go. Open it, write a program,
press <kbd>Ctrl</kbd>+<kbd>Enter</kbd>, read what the compiler and runtime say,
change something, run it again. No browser tab, no project setup, no
`go run main.go` in a terminal.

It was built as a companion for learning Go's concurrency (goroutines, channels,
`select`, `sync`, `context`) and has a visual identity inspired by the indie-pop
band Her's.

![Welcome](docs/screenshots/welcome.png)

| | |
|---|---|
| ![Workspace](docs/screenshots/workspace.png) | ![gopls completion](docs/screenshots/completion.png) |
| ![stdin and EOF](docs/screenshots/stdin.png) | ![Runtime deadlock](docs/screenshots/deadlock.png) |
| ![Learning library](docs/screenshots/learning.png) | ![Invitation to Go (light)](docs/screenshots/light-theme.png) |
| ![History](docs/screenshots/history.png) | ![About](docs/screenshots/about.png) |

*Real screenshots of the running app (Linux, WebKitGTK).*

## Features

- **Monaco editor** with an own Go tokenizer and two hand-tuned themes.
- **gopls** language intelligence: contextual completion (with auto-imports),
  diagnostics, hover docs, signature help, go-to-definition, quick fixes.
- **Real execution**: `go build` + run with your installed SDK; output streams live;
  compile errors, panics, stack traces and runtime deadlocks are shown as Go prints them,
  with clickable `main.go:line` links.
- **stdin** input with an explicit EOF, **Stop** that kills the whole process tree,
  configurable **timeouts** and **output limit**, optional **race detector**.
- **gofmt** formatting (never loses code on syntax errors), optional format-on-run.
- **Tabs**: a free-coding `main.go` playground plus any examples, snippets or history entries you open, each in its own tab with its own undo history. Closing the last tab gives you a fresh `main.go`.
- **Autosave & session restore**: every open tab, cursor, layout, theme.
- **Snippets** library (search, filter, tags, import/export `.go`).
- **History** of every run with status, timings and output; restore without re-running.
- **41 built-in examples** across fundamentals, concurrency, context, patterns and
  intentionally broken programs (deadlock, race, leak, bad close).
- Command palette, keyboard shortcuts, resizable panels, dark & light themes, interface zoom (50–200 %).
- **Private by design**: offline, no telemetry, nothing leaves your machine.

## Download

Get the latest build from [Releases](https://github.com/JuD4Mo/gos/releases):

- **Linux** (tested): `gos-<version>-linux-amd64.tar.gz` → extract and run `./install.sh`
  (installs to `~/.local` and adds Go's to the app menu; `./uninstall.sh` removes it).
- **Windows / macOS** (experimental, untested, unsigned): `.zip` files.

Go's needs the **Go SDK (1.22+)** installed to run programs, and gopls for completion.

## Releasing

Releases are built by GitHub Actions (`.github/workflows/release.yml`) when a tag is pushed:

```bash
make release V=0.2.0   # checks, then tags v0.2.0 and pushes the tag
```

`make release` refuses to run with uncommitted changes, outside `main`, when `main`
is not in sync with `origin/main`, or if the tag exists; it runs `make check` first.

The workflow runs the tests, builds Linux, Windows and macOS packages with the version
taken from the tag, and publishes them with `SHA256SUMS.txt`. CI (`ci.yml`) runs the
same tests on every push and pull request.

## Requirements (Linux)

- Go **1.22+** (`go version`)
- gopls (optional, for completion/diagnostics): `go install golang.org/x/tools/gopls@latest`
- Node.js 20+ and npm (to build the frontend)
- GTK 3 and WebKit2GTK 4.1 development packages:

  ```bash
  sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev
  ```

  > If apt reports `libxtst-dev : Depends: libxtst6 (= …) but … is to be installed`,
  > your `libxtst6` comes from a non-Ubuntu source. Align it with Ubuntu's version:
  > `sudo apt install --allow-downgrades libxtst6=2:1.2.3-1.1ubuntu0.1 libgtk-3-dev libwebkit2gtk-4.1-dev`
- Wails CLI v2.17.1: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`

## Develop, build, run

```bash
make deps        # npm ci + toolchain check
make dev         # hot-reload app (test data in /tmp/gos-dev)
make build       # → build/bin/gos, version taken from git
make run         # build and start
make check       # vet + race tests + TypeScript, like CI
make help        # every target
```

Without make: `cd frontend && npm install && cd .. && wails dev` / `wails build`.
`wails.json` sets the `webkit2_41` build tag required on Ubuntu 24.04+.
Set `GOS_DATA_DIR=/some/dir` to keep all data in one folder (portable mode).

Other targets: `make build-windows` (cross-compiles `gos.exe` from Linux),
`make package` (the Linux `.tar.gz` in `dist/`), `make install` / `make uninstall`
(into `~/.local` with an app-menu entry). macOS builds need a Mac, or the release workflow.

## Configuration

**Go SDK.** Detected from Settings → Go executable, then `PATH`, `$GOROOT/bin`,
`/usr/local/go/bin`, `/usr/lib/go/bin`, `~/go/bin`, `~/sdk/go1.*`. Desktop launchers
often start apps with a minimal `PATH`; set the path explicitly if detection fails.

**gopls.** Detected from Settings → gopls executable, `PATH`, `$GOPATH/bin`, `~/go/bin`.
If it is missing, Settings offers *Install gopls…*, which runs `go install` only after
you confirm (the only network access Go's ever makes).

Toolchain commands run with `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOWORK=off`: no module
or toolchain is ever downloaded automatically. By default only standard-library imports
are accepted (Settings → *Standard library only*).

## Keyboard shortcuts

| Action | Shortcut |
|---|---|
| Run | <kbd>Ctrl</kbd>+<kbd>Enter</kbd> |
| Stop | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Enter</kbd> |
| Save snippet | <kbd>Ctrl</kbd>+<kbd>S</kbd> |
| Format | <kbd>Shift</kbd>+<kbd>Alt</kbd>+<kbd>F</kbd> |
| New experiment (new tab) | <kbd>Ctrl</kbd>+<kbd>N</kbd> |
| Close tab | <kbd>Ctrl</kbd>+<kbd>W</kbd> (or middle click) |
| Next / previous tab | <kbd>Ctrl</kbd>+<kbd>Tab</kbd>, <kbd>Ctrl</kbd>+<kbd>PageDown</kbd> / <kbd>Ctrl</kbd>+<kbd>PageUp</kbd> |
| Find in editor / output | <kbd>Ctrl</kbd>+<kbd>F</kbd> |
| Settings | <kbd>Ctrl</kbd>+<kbd>,</kbd> |
| Toggle sidebar / console | <kbd>Ctrl</kbd>+<kbd>B</kbd> / <kbd>Ctrl</kbd>+<kbd>J</kbd> |
| Zoom in / out / reset | <kbd>Ctrl</kbd>+<kbd>+</kbd> / <kbd>Ctrl</kbd>+<kbd>-</kbd> / <kbd>Ctrl</kbd>+<kbd>0</kbd> (or <kbd>Ctrl</kbd>+mouse wheel) |
| Command palette | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>P</kbd> (Monaco's own: <kbd>F1</kbd>) |
| Send EOF to stdin | <kbd>Ctrl</kbd>+<kbd>D</kbd> in the stdin field |

## Security

Go's executes your code **with your user's permissions**, just like `go run`.
Timeouts, output limits, temporary directories and the stdlib-only policy keep the
app responsive; **they are not a sandbox**. Don't run code you don't trust.
Environment variables are passed through an allowlist, so shell secrets
(tokens, cloud credentials) do not reach your programs.
See [docs/architecture.md](docs/architecture.md#security-model).

## Architecture

Clean, port-and-adapter style at the scale of the project: a Wails-free core
(`internal/…`) and a thin desktop adapter. Details and trade-offs:

- [docs/architecture.md](docs/architecture.md) — modules, decisions, persistence, security
- [docs/execution-engine.md](docs/execution-engine.md) — goroutines, channels, context, backpressure
- [docs/lsp-integration.md](docs/lsp-integration.md) — the gopls client
- [docs/design-system.md](docs/design-system.md) — tokens, type, brand, motion, contrast
- [docs/testing.md](docs/testing.md) — test suite and functional checklist
- [docs/roadmap.md](docs/roadmap.md)

## Testing

```bash
go test -race ./...
cd frontend && npx tsc --noEmit
```

## Limitations

- Each tab is a single-file program; standard library only (by default); one run at a time.
- <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Tab</kbd> is taken by GTK focus navigation on Linux; use <kbd>Ctrl</kbd>+<kbd>PageUp</kbd> for the previous tab.
- No PTY: programs that need a real terminal (raw mode, cursor control) won't behave as in a shell.
- On non-Linux platforms Stop kills only the direct child process (not yet tested there).
- History stores stdout and stderr separately, so restored output is not interleaved.

## Contributing

Contributions are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md) for setup,
checks and conventions, and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
Security issues: please follow [SECURITY.md](SECURITY.md).

## License

Go's is released under the [MIT License](LICENSE). Third-party licenses
(fonts, Monaco, Lucide, Wails) are in [LICENSES/](LICENSES).

## Credits

Built with Go, gopls, Wails, Monaco Editor, Lucide, Vite and TypeScript.
Typefaces: Fraunces, DM Sans, JetBrains Mono (SIL OFL 1.1). License texts in [LICENSES/](LICENSES).

Visual direction inspired by the warmth, nostalgia and creative spirit of **Her's**.
Go's is an independent personal project and is not affiliated with, sponsored or
endorsed by Her's, their label, or the Go project. All lettering and illustrations are original.
