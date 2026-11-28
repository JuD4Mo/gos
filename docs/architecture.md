# Architecture

Go's is a Wails v2 desktop application: a Go backend (the "core") and a
TypeScript frontend rendered by the system WebView (WebKitGTK on Linux).

## Technology decisions

| Decision | Choice | Why | Trade-off |
|---|---|---|---|
| Desktop runtime | **Wails v2.17.1** | Latest *stable* Wails; v3 is still alpha. | v2 bindings are less flexible than v3's. |
| Go | 1.22+ (developed on 1.27.1) | Per-iteration loop variables (1.22) are assumed by the concurrency examples. | Older SDKs are reported as unsupported. |
| Frontend | **Vanilla TypeScript + Vite 8** | The UI is ~10 views with a single shared state; a 60-line store and DOM helpers are enough. No framework to learn, update or bundle. | More manual DOM code than with a framework. |
| Editor | **Monaco 0.58**, modular imports | Only the editor core, its features and *our* Go tokenizer are bundled (no TS/CSS/HTML workers). | Monaco is still the largest part of the bundle (~4 MB, offline anyway). |
| Language intelligence | **Own minimal LSP client in Go** talking to **gopls** over stdio | gopls must run as a local process anyway; a Go client keeps the process lifecycle, restarts and environment in one place. The frontend registers Monaco providers that call `LSPRequest`. | We implement only the LSP subset we use (completion, resolve, hover, signature help, definition, highlights, code actions, diagnostics). |
| Execution | `go build` + run binary (not `go run`) | Distinguishes compile vs runtime errors, gives separate compile/run timeouts, and lets us put **the program itself** in its own process group so Stop kills it and its children. | Slightly more code than `go run`. |
| Persistence | JSON + `.go` files under XDG dirs, atomic writes | Human-readable, no extra dependency. SQLite would add cgo/size for a few hundred records. | Listing history reads an index file, not a query engine. |
| Fonts | `@fontsource-variable/*` bundled by Vite | Offline; no Google Fonts requests. | ~700 KB of woff2 in the binary. |

## Module map

```text
gos/
├── main.go                    Wails entry point (window options, embed of frontend/dist)
├── assets/                    embedded resources: learning examples, brand SVGs
├── internal/
│   ├── domain/                Status state machine, ExecutionEvent, Result, Limits (no deps)
│   ├── execution/             Execution Engine (build, run, stream, stdin, cancel, limits)
│   ├── golang/                SDK detection, toolchain env, stdlib import check, gofmt
│   ├── process/               process groups & tree kill (unix / other build tags)
│   ├── lsp/                   JSON-RPC 2.0 conn + gopls Manager (start, sync, restart, stop)
│   ├── storage/               XDG paths, atomic writes, versioned JSON, corruption recovery
│   ├── settings/              config.json, validation/clamping
│   ├── workspace/             current code + session state (cursor, layout, origin)
│   ├── snippets/              personal library (index.json + sources/<id>.go)
│   ├── history/               execution records with retention policy
│   ├── learning/              parses the embedded example catalogue
│   ├── core/                  composition root: wires everything, UI-agnostic API
│   └── desktop/               Wails adapter: bindings, events, dialogs, lifecycle
├── frontend/src/
│   ├── services/backend.ts    the only file that touches window.go / window.runtime
│   ├── application/store.ts   observable app state
│   ├── components/            DOM helpers, icons, dialog, toast, splitter, original art
│   ├── features/editor/       Monaco setup, Go tokenizer, themes, LSP providers
│   ├── features/console/      streaming console, problems, stdin
│   ├── features/views/        learning, snippets, history, settings, welcome, about
│   └── styles/                design tokens + component styles
└── docs/
```

Dependency direction: `desktop → core → {execution, lsp, stores, learning} → {golang, process, storage, domain}`.
Nothing below `desktop` imports Wails, so the whole core is tested headlessly
(`internal/core/core_test.go` drives runs, history and sessions without a window).

Interfaces exist only at real boundaries:

- `execution.Sink` – where events go (Wails in the app, a recorder in tests).
- `core.Emitter` – named UI events.
- `lsp.Handler` – server-initiated JSON-RPC messages.

## Interface zoom

Zoom uses WebKitGTK's native page zoom (`webkit_web_view_set_zoom_level`), the
same mechanism as Ctrl+ in a browser, so Monaco keeps correct mouse
coordinates. Wails v2 does not expose the WebView, so
`internal/desktop/zoom_linux.go` (cgo) finds it in the GTK widget tree and
applies the level on the GTK main loop (`g_idle_add`). On other platforms the
frontend falls back to CSS `zoom`. The level (0.5–2.0) is stored in
`config.json` as `zoom`. Shortcuts are handled in the capture phase by `e.key`,
so they work on any keyboard layout and before Monaco sees them.

## Frontend ↔ backend contract

Bindings (all on `window.go.desktop.App`) are thin wrappers over `core.Core`.
Events emitted by the backend:

| Event | Payload | Notes |
|---|---|---|
| `exec:event` | `ExecutionEvent` | `executionId`, `seq`, `type` (status/output/result), `stream`, `data`, `status`, `result` |
| `lsp:status` | `{state, version, path, message}` | starting → ready, restarting, failed, unavailable |
| `lsp:diagnostics` | `{version, diagnostics[]}` | stale versions are ignored by the frontend |
| `sdk:changed` | `SDKInfo` | after re-detection |
| `app:before-close` | – | frontend flushes autosave, then calls `FlushDone` |

The frontend ignores `exec:event`s whose `executionId` is not the current run,
so output of an earlier run can never leak into a new one.

## Persistence layout (Linux)

| Directory | Contents |
|---|---|
| `$XDG_CONFIG_HOME/gos/` | `config.json` |
| `$XDG_DATA_HOME/gos/` | `snippets/index.json`, `snippets/sources/*.go`, `history/index.json`, `history/entries/*.json` |
| `$XDG_STATE_HOME/gos/` | `workspace/state.json` (open tabs, active tab, layout), `workspace/tabs/<id>.go` (code of each tab), `gos.log` |
| `$XDG_CACHE_HOME/gos/` | `lsp-workspace/` (go.mod + main.go seen by gopls) |

`GOS_DATA_DIR=/some/dir` puts everything under one directory (portable mode, tests).

**Tabs.** The workspace schema is v2: a list of tabs, each with its origin
(`scratch`, `example`, `snippet`, `history` + ref), cursor and *baseline* (the
code as loaded or last saved as a snippet; a tab is dirty while its code
differs). Saving the state deletes the code files of closed tabs. A v1 session
(single `workspace/main.go`) is migrated into one tab on first load; the new
state is written before the old file is removed. In the editor every tab is its
own Monaco model (own undo stack); gopls sees one document, the active tab, and
receives its full text on every switch.

Every JSON document has a `schemaVersion`. Writes are atomic (temp file + fsync +
rename, 0600). An unreadable file is renamed to `*.corrupt-<timestamp>` and
defaults (or, for snippets/history, an index rebuilt from the per-item files)
are used, so a bad file never blocks startup and never silently loses code.
A file with a *newer* schema is left untouched.

## Security model

Go's runs **your** code with **your** user's permissions, exactly like `go run`
in a terminal. Timeouts, output limits, temp directories and the stdlib-only
policy keep the app responsive and predictable; **they are not a sandbox**.

What is done:

- Processes are started with `os/exec` and separate arguments; no shell, no string concatenation.
- The toolchain gets an **allowlisted** environment (HOME, PATH, LANG, … plus GOROOT/GOPATH/GOCACHE)
  and `GOPROXY=off GOTOOLCHAIN=local GOWORK=off GOSUMDB=off GOTELEMETRY=off`. Tokens and cloud
  credentials in your shell are not passed to the toolchain or to programs.
- Each run gets a private `0700` temp directory that is removed afterwards.
- The program runs in its own process group; Stop/timeout/limit kill the whole group.
- Imported files and history entries are only loaded into the editor, never executed automatically.
- Nothing listens on the network; there is no telemetry. The only network access is the explicit
  "Install gopls…" action, behind a confirmation dialog.

The `execution.Engine` is the seam where a real sandbox (containers, namespaces,
seccomp) could be added later without touching the UI.
