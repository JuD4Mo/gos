# Contributing to Go's

Thanks for wanting to make this little space for Go better. Bug reports, ideas,
examples and pull requests are all welcome.

Before starting something big, please open an issue so we can agree on the
approach. Go's is intentionally small (see [docs/roadmap.md](docs/roadmap.md)
for what is in and out of scope).

## Development setup

You need:

- Go **1.22+** (`go version`) and, for completion, gopls:
  `go install golang.org/x/tools/gopls@latest`
- Node.js **20+** and npm
- Wails CLI **v2.17.1**: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`
- On Linux, the GTK 3 and WebKit2GTK 4.1 headers:
  `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
  (`wails doctor` tells you what is missing)

```bash
git clone https://github.com/<you>/gos.git
cd gos/frontend && npm ci && cd ..
wails dev        # app with hot reload (build tags come from wails.json)
wails build      # → build/bin/gos
```

`GOS_DATA_DIR=/tmp/gos-dev wails dev` keeps your test data away from your real
snippets and history.

## Before opening a pull request

Run the same checks as CI:

```bash
go vet ./internal/... ./assets/...
go test -race ./internal/... ./assets/...
cd frontend && npx tsc --noEmit && npx vite build
```

`go test ./...` from the root also tries to build the desktop shell, which needs
`frontend/dist` (created by `wails build`); test `./internal/...` instead.

If your change affects the UI, run the app and check it in **both themes**
(Songs of Go and Invitation to Go) and in a small window. Screenshots in the PR
help a lot.

## Where things live

| Area | Location |
|---|---|
| Execution engine (build, run, stdin, limits) | `internal/execution` |
| gopls client | `internal/lsp` |
| Persistence (settings, workspace/tabs, snippets, history) | `internal/settings`, `internal/workspace`, `internal/snippets`, `internal/history` |
| Wiring and the Wails bindings | `internal/core`, `internal/desktop` |
| Frontend | `frontend/src` (vanilla TypeScript, no framework) |
| Design tokens and themes | `frontend/src/styles/tokens.css`, `frontend/src/features/editor/monaco.ts` |

[docs/architecture.md](docs/architecture.md) explains the design and its
trade-offs; [docs/execution-engine.md](docs/execution-engine.md) the goroutines
and channels behind running a program.

### Adding or editing a learning example

Examples are generated: edit the definitions in `scripts/examples_*.py`, not the
files in `assets/_examples/`, then:

```bash
python3 scripts/gen_examples.py
go test ./internal/learning/   # compiles and runs every example
```

Each example must be gofmt-clean and behave as its `outcome` says
(`success`, `deadlock`, `panic`, `race`, `leak`). Intentionally broken examples
go in `05-problems` and their summary starts with `INTENTIONALLY BROKEN:`.

## Guidelines

- **Go**: idiomatic, standard library first, `gofmt`. Every goroutine needs a
  clear owner and an end; run tests with `-race`.
- **Frontend**: TypeScript strict mode; colors only through the CSS tokens; the
  editor area stays free of decoration.
- **Privacy**: Go's is offline and has no telemetry. Do not add network calls,
  analytics or downloads that happen without the user asking.
- **Security**: never build shell commands from strings; use `os/exec` with
  separate arguments. Timeouts and limits are not a sandbox, and docs must not
  claim they are.
- **Art direction**: inspired by Her's, never copied. Do not add the band's
  artwork, photos, logos or music.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/), as the history does:

```
feat(console): copy only the selected output
fix(lsp): restart gopls when the SDK path changes
docs: explain the tab shortcuts
```

Common types: `feat`, `fix`, `docs`, `test`, `refactor`, `chore`, `ci`.

## License

By contributing, you agree that your contributions are licensed under the
[MIT License](LICENSE).
