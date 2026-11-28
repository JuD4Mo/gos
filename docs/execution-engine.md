# Execution engine

`internal/execution` turns a request ("run this code") into a real compile and
run, streaming events to the UI. It is also a working example of most of the
concurrency tools Go's is meant to help you learn.

## State machine

```text
idle ──► compiling ──► running ──► success
             │            ├──────► runtime_error   (non-zero exit, panic, deadlock)
             │            ├──────► output_limit    (killed: output budget exceeded)
             ├────────────┴──────► cancelled | timeout | internal_error
             └───────────────────► compilation_error
```

`domain.CanTransition` encodes the allowed edges; the engine refuses illegal
ones (they become `internal_error`, which would show up in tests).

## Lifecycle of one run

1. `Start` validates limits, checks there is no active run (`ErrBusy`), creates
   `ctx, cancel := context.WithCancelCause(...)` and starts the **lifecycle
   goroutine** (`execute`). It returns the execution id immediately.
2. **Compile:** detect SDK → (optional) stdlib import check via `go/parser` +
   `go list std` → `os.MkdirTemp` → write `go.mod` and `main.go` →
   `go build -o experiment [-race] .` under `context.WithTimeoutCause(ctx, compileTimeout, errCompileTimeout)`.
3. **Run:** the binary is started in its own process group with
   `context.WithTimeoutCause(ctx, runTimeout, errRunTimeout)` and a further
   `context.WithCancelCause` used by the output limit.
4. **Finish:** the temp dir is removed, the run is detached from the engine,
   *then* the `result` event is emitted and `OnFinish` (history) is called — so
   a client reacting to the result can start the next run immediately.

`context.Cause` is how the engine tells *why* the program was killed: `ErrStopped`
(user), `errRunTimeout`, `errOutputLimit` or a compile timeout.

## Goroutines and channels

```text
lifecycle goroutine (execute)
   │
   ├── exec copy goroutine (stdout) ──► streamWriter.Write ─┐
   ├── exec copy goroutine (stderr) ──► streamWriter.Write ─┤  chunks: chan chunk (cap 64)
   │                                                        ▼
   ├── aggregator goroutine ◄──────────────────────────────┘  batches every 33 ms,
   │        │                                                  enforces byte budget
   │        └──► emitter (mutex: seq++ + Sink.Emit) ──► Wails event ──► console
   │
   └── stdin goroutine ◄── r.stdin: chan stdinMsg (cap 32) ◄── WriteStdin / CloseStdin
```

| Goroutine | Owner / joined by | Ends when |
|---|---|---|
| lifecycle | `Engine.wg` (Shutdown waits) | result published |
| exec copiers | `cmd.Wait` (bounded by `WaitDelay = 2s`) | pipe EOF, or abort channel closed |
| aggregator | `aggDone` channel | `finishAgg` closed after `Wait`, after draining buffered chunks |
| stdin writer | `helpers` WaitGroup | stdin closed by user, or run context cancelled |

### Backpressure

`streamWriter.Write` blocks on `chunks <- c`. If the UI side is slow, the
channel fills, the copy goroutine blocks, the OS pipe buffer fills and **the
child process blocks on write**. Memory stays bounded by the channel capacity
plus the output budget; nothing grows without limit.

### Never closing a channel that someone may still send on

`chunks` is never closed. After `cmd.Wait` returns we close the `abort`
channel, which unblocks any writer still stuck in a send (a grandchild
holding the pipe past `WaitDelay`), and close `finishAgg`, which tells the
aggregator to drain what is buffered and exit. Senders select on both the
channel and `abort`, so there is no "send on closed channel" panic and no
leaked goroutine.

### Ordering

`seq` is assigned under the emitter's mutex together with `Sink.Emit`, so the
UI receives events in `seq` order. It reflects the order *Go's received* the
bytes. The OS gives no ordering guarantee between stdout and stderr, so neither
do we.

### UTF-8 safety

The aggregator never emits a chunk that ends in the middle of a multi-byte
character (JSON would turn each half into U+FFFD); incomplete trailing bytes
are carried into the next batch.

## Limits

| Limit | Default | Effect |
|---|---|---|
| Compile timeout | 60 s | `timeout` status, build killed |
| Run timeout | 30 s | `timeout` status, process group killed |
| Output | 2 MiB | output truncated at exactly the budget, program killed, `output_limit` status |

Limits are configurable in Settings. **They are not a security sandbox.**

## Process management

`internal/process` puts each child in a new process group (`Setpgid`) and
kills with `kill(-pgid, SIGKILL)`. `exec.Cmd.Cancel` is set to that function,
so cancelling the context kills the whole tree, not just the direct child
(`TestStopKillsChildProcesses` verifies that a `sleep 300` started by the user
program dies on Stop). On non-unix platforms only the direct child is killed
for now (Windows Job Objects are on the roadmap).

## Toolchain environment

See `golang.BaseEnv`: an allowlist of variables plus
`GOPROXY=off`, `GOTOOLCHAIN=local`, `GOWORK=off`, `GOFLAGS=-mod=mod`,
`GOSUMDB=off`, `GOTELEMETRY=off`. The user's `GOCACHE` is reused so rebuilding
`fmt` & co. is instant. With the stdlib-only policy disabled, an external
import still cannot download anything: the build fails fast with
"module lookup disabled by GOPROXY=off" (`TestNoAutomaticDownloads`).
