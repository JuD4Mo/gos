# Language intelligence (gopls)

Monaco only knows Go *syntax* (via Go's own Monarch tokenizer in
`frontend/src/features/editor/monaco.ts`). Everything semantic comes from
**gopls**, the official Go language server, running as a local child process.

## Why a custom client

- gopls must be a local process; its lifecycle (start, crash, restart,
  shutdown, environment) is naturally managed in Go next to the execution engine.
- Browser LSP stacks (`monaco-languageclient`) pull in large parts of the VS Code
  API and expect a WebSocket or worker transport, which we would have to expose.
- We need ~8 LSP methods. A 250-line JSON-RPC connection plus a manager is easier
  to understand (and to learn from) than a framework.

## Pieces

`internal/lsp/jsonrpc.go` — `Conn`: LSP base protocol (`Content-Length` framing),
one reader goroutine that dispatches responses to per-request channels, server
requests answered in their own goroutine, `$/cancelRequest` when a caller's
context ends, and every pending call failed with `ErrClosed` when the server dies.

`internal/lsp/manager.go` — `Manager`:

- **Workspace.** `$XDG_CACHE_HOME/gos/lsp-workspace/` with the *same* `go.mod`
  the build uses (`module gos.local/experiment`, `go <sdk version>`) and the same
  toolchain environment (`GOPROXY=off`, `GOTOOLCHAIN=local`, …). gopls and the
  compiler therefore agree on what the program is.
- **Initialize.** Declares client capabilities (snippets, markdown docs, resolve
  support, signature-help label offsets, quick-fix code actions, versioned diagnostics)
  and sends gopls settings (`usePlaceholders`, `completeUnimported`, no staticcheck).
- **Document sync.** One document, full-text `didChange` (playground files are small).
  The frontend debounces changes by 120 ms and flushes before any request, so
  completions never run against stale text. Each sync bumps the document version.
- **Requests.** `Request(method, params)` accepts an allowlist
  (completion, completionItem/resolve, hover, signatureHelp, definition,
  documentHighlight, codeAction) and injects the `textDocument` URI.
- **Diagnostics.** `publishDiagnostics` for our URI is forwarded as `lsp:diagnostics`
  with its version; the frontend drops versions older than what it last sent.
- **Crash recovery.** If gopls exits unexpectedly it is restarted with exponential
  backoff and the current text is re-opened. More than 4 crashes in 2 minutes →
  state `failed` (the status bar offers a manual restart).
- **Shutdown.** `shutdown` request → `exit` notification → kill the process group
  after 2 s if it is still alive.

## Frontend providers (`features/editor/lsp.ts`)

| Monaco provider | LSP method |
|---|---|
| completion (+ resolve) | `textDocument/completion`, `completionItem/resolve` — snippets, `additionalTextEdits` (auto-imports) |
| hover | `textDocument/hover` (markdown) |
| signature help | `textDocument/signatureHelp` |
| definition | `textDocument/definition` (navigates within the document; std-lib locations are ignored) |
| document highlights | `textDocument/documentHighlight` |
| code actions | `textDocument/codeAction` (quick fixes with edits, e.g. add missing import) |
| markers | `publishDiagnostics` |

Positions: LSP is 0-based with UTF-16 character offsets; Monaco is 1-based
with UTF-16 columns — conversion is ±1.

## Without gopls

Providers return nothing while gopls is not `ready`, so the editor behaves as a
normal code editor: writing, formatting (gofmt via `go/format` in the backend)
and running all keep working. Compile errors from `go build` and gofmt syntax
errors are still shown as editor markers.

gopls is never installed silently. Settings → Toolchain shows an
**Install gopls…** button only when it is missing; after a confirmation it runs
`go install golang.org/x/tools/gopls@latest` — the single network operation in Go's.
