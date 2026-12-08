# Security policy

## What Go's does and does not protect against

Go's compiles and runs **your** code with **your** user's permissions, exactly
like `go run` in a terminal. Timeouts, output limits, temporary directories and
the standard-library-only policy keep the app responsive; **they are not a
sandbox**. Do not run code you do not trust.

Things Go's does promise, and that count as security issues if broken:

- It never runs code without the user pressing Run (imported files and history
  entries are only loaded).
- It never downloads modules or toolchains automatically (`GOPROXY=off`,
  `GOTOOLCHAIN=local`); the only network action is the explicit "Install gopls".
- It does not pass secrets from the user's environment (tokens, cloud
  credentials) to the toolchain or to programs.
- It does not expose anything on the network and sends no telemetry.
- It does not write outside its own data directories, except files the user
  explicitly exports.

## Reporting a vulnerability

Please **do not open a public issue**. Report it privately through
**GitHub → Security → Report a vulnerability** on this repository.

Include the Go's version (About screen), your OS, the Go version and the steps
to reproduce. You will get an answer as soon as possible; fixes are released as a
new version and credited unless you prefer otherwise.

## Supported versions

Only the latest release receives fixes.
