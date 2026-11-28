# Testing

```bash
go test ./...            # unit + integration (needs the Go SDK; gopls tests skip without gopls)
go test -race ./...      # same, with the race detector
go vet ./internal/... ./assets/...
go test -short ./...     # skips the "run all 41 examples" test
cd frontend && npx tsc --noEmit && npx vite build
```

Integration tests compile and run **real** programs with the installed SDK and
talk to the **real** gopls. Nothing is mocked except the event sink.

## What is covered

| Package | Kind | Highlights |
|---|---|---|
| `domain` | unit | state-machine transitions, terminal states, limit validation |
| `golang` | unit + integration | gofmt equivalence, invalid code left untouched, stdlib import check, env allowlist (no secrets, `GOPROXY=off`…), SDK detection & missing SDK |
| `storage` | unit + concurrency | atomic writes under 20 concurrent writers, corrupt file moved aside, XDG resolution, permissions |
| `settings`, `workspace` | unit | defaults, clamping, round-trips, corrupt/newer-schema handling, concurrent saves |
| `snippets` | unit + concurrency | CRUD, path-traversal rejection, size limit, search/filter/sort, import/export, index rebuild, 25 concurrent creates |
| `history` | unit + concurrency | retention by count and age, output capping, delete/clear, index rebuild, 40 concurrent adds |
| `execution` | integration + concurrency | see table below |
| `lsp` | integration | real gopls: diagnostics, completion, hover, signature help, allowlist, crash → restart → re-open, stop during start, unavailable gopls, JSON-RPC framing |
| `learning` | integration | catalogue metadata; **every one of the 41 examples is compiled and run**, and its documented outcome checked (success / deadlock / panic / race with `-race`) |
| `core` | end-to-end (headless) | run → history → restore, session survives restart, no automatic downloads, format, delete local data |

## Mandatory functional cases

✅ automated test · 🖥 verified by driving the real app (Xvfb + xdotool, screenshots in `docs/screenshots/`)

| # | Case | Status | Where |
|---|---|---|---|
| 1 | Hello World | ✅ | `TestHelloWorld` |
| 2 | Syntax errors | ✅ | `TestSyntaxErrorIsCompilationError`, `TestTypeErrorIsCompilationError` |
| 3 | Panic | ✅ | `TestPanicIsRuntimeError` |
| 4 | Goroutines | ✅ | `TestGoroutinesAndChannels`, examples |
| 5 | Unbuffered channels | ✅ | `TestGoroutinesAndChannels`, examples |
| 6 | Buffered channels | ✅ | same |
| 7 | Intentional deadlock | ✅ | `TestDeadlockDetectedByRuntime`, `05-problems/01-deadlock` |
| 8 | Cancel infinite loop | ✅ | `TestStopInfiniteLoop` (stops in < 5 s) |
| 9 | Timeout | ✅ | `TestRunTimeout` |
| 10 | Large output | ✅ | `TestLargeOutputIsTruncatedAndStopped`, `TestLargeOutputWithinLimit` (batched, UTF-8 safe) |
| 11 | stdin | ✅ | `TestStdinAndEOF`, `TestFmtScan` |
| 12 | Cancel while waiting for stdin | ✅ | `TestStopWhileWaitingForStdin` |
| 13 | Consecutive runs | ✅ | `TestConsecutiveRunsDoNotMix`, `TestOnlyOneActiveExecution` |
| 14 | Format valid code | ✅ | `TestFormatValid`, `TestFormatAndDeleteLocalData` |
| 15 | Format invalid code | ✅ | `TestFormatInvalidKeepsOriginal` |
| 16 | Contextual completion | ✅ + 🖥 | `TestDiagnosticsCompletionHover` |
| 17 | gopls diagnostics | ✅ + 🖥 | same |
| 18 | Without gopls | ✅ backend (UI path not driven) | `TestStopDuringStartAndUnavailable` |
| 19 | Without Go SDK | ✅ | `TestMissingSDK`, `TestDetectNoSDK` |
| 20 | Snippets create/recover | ✅ | `snippets` tests |
| 21 | Restore from history | ✅ | `TestRunRecordsHistoryAndRestores` |
| 22 | Close and recover session | ✅ + 🖥 (code, theme, name restored after restart) | `TestSessionSurvivesRestart` |
| 23 | Switch themes | 🖥 | app + Monaco switch together |
| 24 | Resize panels | 🖥 | window at 820×560: no overlap/clipping (divider drag not driven) |
| 25 | Keyboard shortcuts | 🖥 | Ctrl+Enter, Shift+Alt+F, Ctrl+D, Escape verified |
| 26 | Offline | ✅ | all runs use `GOPROXY=off`; fonts/assets embedded; no network code paths except "Install gopls" |
| 27 | Processes cleaned up on close | ✅ + 🖥 (gopls and helpers exit on SIGTERM) | `TestShutdownStopsActiveRun`, `TestStopKillsChildProcesses`, `TestTempDirsAreRemoved`, LSP `Stop` |
| 28 | No automatic downloads | ✅ | `TestNoAutomaticDownloads` |

## GUI session (2026-11-28)

Driven on Xvfb with xdotool: welcome → Hello World → `fmt.Pr` completion with a live
diagnostic → stdin program (two lines + EOF) → Format on invalid code (code untouched,
error toast) → Learning search → load the deadlock example with the overwrite warning
(and "save as snippet first") → deadlock reported by the runtime with a clickable stack
trace → History → restore → Stop while waiting for stdin → light theme → Snippets,
Settings, About → 820×560 window → restart restores the session → SIGTERM leaves no
gopls or program processes.

Tabs session: v1 session migrated into a tab; example, snippet and history open in new
tabs (re-opening focuses the existing tab); `+`/Ctrl+N give a fresh `main.go`; × and Ctrl+W
close (with a confirmation for unsaved changes); closing the last tab leaves a fresh
`main.go`; Ctrl+Tab and Ctrl+PageUp/PageDown cycle; tabs and cursors survive a restart;
gopls diagnostics follow the active tab. Fixed during it: closing the last tab left an
empty strip (the list was briefly empty while the title was rendered).

Bugs found and fixed in that session: no view rendered on startup; Stop visible while
idle; welcome offered "Continue" on first launch; stdin input landed in the editor (focus
now moves to STDIN while running); sidebar and console metrics clipped in small windows;
wrong description for the deadlock example.

## Manual GUI checklist

Run `wails dev -tags webkit2_41` (or the built binary) and check:

1. First launch shows the welcome sleeve; Escape closes it; it does not reappear.
2. `Ctrl+Enter` runs; Run turns into a spinner; Stop appears; the status pill pulses.
3. Program waiting for input → stdin row appears, Enter sends a line, EOF closes stdin.
4. Type `fmt.` → gopls completions with docs; hover shows documentation; a deliberate
   error shows a squiggle and an entry under Problems.
5. Switch theme from the top bar: app and editor change together.
6. Drag the console divider and the sidebar edge; collapse the sidebar (`Ctrl+B`)
   and console (`Ctrl+J`); shrink the window to ~800×560: no overlaps or horizontal scroll.
7. Close the window mid-edit, reopen: code, cursor, layout and theme are restored.
8. Close the window while a program runs: no `experiment` or `gopls` process remains
   (`pgrep -fa 'gos-run-|gopls'`).
