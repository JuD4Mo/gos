# Roadmap

Ideas deliberately left out of v0.1 to keep the playground small and fast.

## Next

- **Windows & macOS builds.** The core is portable; `internal/process` needs a
  Windows Job Object implementation to kill process trees (today only the direct
  child is killed on non-unix systems).
- **Packaging.** `.deb`/AppImage with a desktop entry and the generated icon.
- **Interleaved history output.** History stores stdout and stderr separately;
  storing the ordered event stream would let restored output look exactly as it did live.
- **Multiple files** per experiment (the engine already writes a module directory).

## Later

- **Concurrency Explorer** built on `runtime/trace` and controlled
  instrumentation. It must show *real* scheduler data, never an animation
  presented as runtime observation.
- **External modules** with an explicit, per-experiment opt-in (`GOPROXY` only
  when the user asks), and a module cache view.
- **Real sandbox** for untrusted code (containers or Linux namespaces + seccomp),
  plugged in behind `execution.Engine`.
- Delve-based debugging.

## Not planned

Accounts, cloud sync, telemetry, AI features, marketplace. Learn Harness stays
the place for courses and exercises; Go's is the place to try things.
