// Package execution is Go's execution engine: it turns a Request into a
// real `go build` + run of the resulting binary, streams the output as
// domain.ExecutionEvents and reports a final domain.Result.
//
// Concurrency model (one active execution at a time):
//
//	Start ──► lifecycle goroutine (execute)
//	              │ compile: go build (process group, compile timeout)
//	              │ run:     binary (process group, run timeout)
//	              │            ├─ exec copy goroutine (stdout) ─┐ streamWriter.Write
//	              │            ├─ exec copy goroutine (stderr) ─┤     │ (blocks = backpressure)
//	              │            │                                 ▼     ▼
//	              │            │                      chunks chan (bounded, 64)
//	              │            │                                 │
//	              │            ├─ aggregator goroutine ◄─────────┘ batches every ~33ms,
//	              │            │                                   enforces output limit
//	              │            └─ stdin goroutine ◄── stdin chan ◄── WriteStdin/CloseStdin
//	              ▼
//	          Result ──► Sink (final event) + OnFinish hook
//
// Every goroutine has an owner that waits for it, so a finished execution
// leaves nothing behind.
package execution

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"gos/internal/domain"
	"gos/internal/golang"
	"gos/internal/process"
)

// Sink receives execution events. Implementations must not block for long:
// the engine calls Emit from its own goroutines.
type Sink interface {
	Emit(domain.ExecutionEvent)
}

// SinkFunc adapts a function to the Sink interface.
type SinkFunc func(domain.ExecutionEvent)

// Emit implements Sink.
func (f SinkFunc) Emit(e domain.ExecutionEvent) { f(e) }

var (
	ErrBusy        = errors.New("another execution is already active")
	ErrNotRunning  = errors.New("no active execution with that id")
	ErrClosed      = errors.New("execution engine is shut down")
	ErrStdinClosed = errors.New("stdin is closed")
	ErrStdinFull   = errors.New("stdin buffer is full; the program is not reading input")

	// Cancellation causes. context.Cause tells us *why* a context ended,
	// which is how Stop, timeouts and the output limit are told apart.
	ErrStopped        = errors.New("stopped by user")
	errCompileTimeout = errors.New("compile timeout")
	errRunTimeout     = errors.New("run timeout")
	errOutputLimit    = errors.New("output limit exceeded")
)

// Config wires the engine to its environment.
type Config struct {
	// SDK returns the Go SDK to use for a run.
	SDK func(context.Context) (golang.SDK, error)
	// Sink receives every event. Required.
	Sink Sink
	// OnFinish, if set, is called once per execution with the final result.
	OnFinish func(domain.Result)
	// TempRoot is where per-run directories are created (default os.TempDir).
	TempRoot string
	// FlushInterval controls how often output is batched (default 33ms).
	FlushInterval time.Duration
	// EnforceStdlib rejects programs importing non-standard packages.
	EnforceStdlib bool
}

// Engine runs Go programs. It is safe for concurrent use.
type Engine struct {
	cfg Config
	std golang.StdLib

	enforceStdlib atomic.Bool

	mu     sync.Mutex
	active *run
	closed bool
	wg     sync.WaitGroup // one per lifecycle goroutine
}

// New creates an engine.
func New(cfg Config) *Engine {
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 33 * time.Millisecond
	}
	if cfg.TempRoot == "" {
		cfg.TempRoot = os.TempDir()
	}
	e := &Engine{cfg: cfg}
	e.enforceStdlib.Store(cfg.EnforceStdlib)
	return e
}

// SetEnforceStdlib toggles the standard-library-only import policy for
// subsequent runs.
func (e *Engine) SetEnforceStdlib(on bool) { e.enforceStdlib.Store(on) }

type stdinMsg struct {
	text  string
	close bool
}

type run struct {
	id     string
	cancel context.CancelCauseFunc
	stdin  chan stdinMsg
	done   chan struct{}

	mu          sync.Mutex
	status      domain.Status
	stdinClosed bool
}

// Start launches an execution and returns its id immediately. Progress is
// reported through the Sink.
func (e *Engine) Start(req domain.Request) (string, error) {
	if err := req.Limit.Validate(); err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return "", ErrClosed
	}
	if e.active != nil {
		return "", ErrBusy
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	r := &run{
		id:     newID(),
		cancel: cancel,
		stdin:  make(chan stdinMsg, 32),
		done:   make(chan struct{}),
		status: domain.StatusIdle,
	}
	e.active = r
	e.wg.Add(1)
	go e.execute(ctx, r, req)
	return r.id, nil
}

// Stop cancels the execution with the given id. Stopping an execution that
// already finished is not an error.
func (e *Engine) Stop(id string) error {
	e.mu.Lock()
	r := e.active
	e.mu.Unlock()
	if r == nil || r.id != id {
		return nil
	}
	r.cancel(ErrStopped)
	return nil
}

// WriteStdin queues text for the program's standard input.
func (e *Engine) WriteStdin(id, text string) error {
	return e.sendStdin(id, stdinMsg{text: text})
}

// CloseStdin closes the program's standard input (EOF).
func (e *Engine) CloseStdin(id string) error {
	return e.sendStdin(id, stdinMsg{close: true})
}

func (e *Engine) sendStdin(id string, m stdinMsg) error {
	e.mu.Lock()
	r := e.active
	e.mu.Unlock()
	if r == nil || r.id != id {
		return ErrNotRunning
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stdinClosed {
		return ErrStdinClosed
	}
	select {
	case r.stdin <- m:
		if m.close {
			r.stdinClosed = true
		}
		return nil
	default:
		return ErrStdinFull
	}
}

// Active returns the id and status of the running execution, if any.
func (e *Engine) Active() (string, domain.Status, bool) {
	e.mu.Lock()
	r := e.active
	e.mu.Unlock()
	if r == nil {
		return "", domain.StatusIdle, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.id, r.status, true
}

// Done returns a channel closed when execution id finishes (or a closed
// channel if it is not active).
func (e *Engine) Done(id string) <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != nil && e.active.id == id {
		return e.active.done
	}
	c := make(chan struct{})
	close(c)
	return c
}

// Shutdown stops any active execution and waits for it to clean up, or
// until ctx is done.
func (e *Engine) Shutdown(ctx context.Context) error {
	e.mu.Lock()
	e.closed = true
	if e.active != nil {
		e.active.cancel(ErrStopped)
	}
	e.mu.Unlock()

	finished := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// execute is the lifecycle goroutine of one run. The order of its final
// steps matters: temp files are removed and the run is detached from the
// engine *before* the result is published, so a client reacting to the
// result can immediately start the next run.
func (e *Engine) execute(ctx context.Context, r *run, req domain.Request) {
	em := &emitter{id: r.id, sink: e.cfg.Sink}
	res := e.perform(ctx, r, req, em) // temp dir already cleaned up here

	r.cancel(nil) // release context resources
	e.mu.Lock()
	if e.active == r {
		e.active = nil
	}
	e.mu.Unlock()

	if res.Message != "" {
		em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamSystem, Data: res.Message + "\n"})
	}
	final := res
	em.emit(domain.ExecutionEvent{Type: domain.EventResult, Status: res.Status, Result: &final})
	if e.cfg.OnFinish != nil {
		e.cfg.OnFinish(final)
	}
	close(r.done)
	e.wg.Done()
}

func (e *Engine) perform(ctx context.Context, r *run, req domain.Request, em *emitter) (res domain.Result) {
	res = domain.Result{
		ExecutionID: r.id,
		Name:        req.Name,
		Code:        req.Code,
		StartedAt:   time.Now(),
		Race:        req.Race,
	}
	finish := func(status domain.Status, msg string) domain.Result {
		// A failure caused by Stop is a cancellation, not an internal error.
		if status == domain.StatusInternalError && errors.Is(context.Cause(ctx), ErrStopped) {
			status, msg = domain.StatusCancelled, "Execution stopped."
		}
		e.transition(r, em, status)
		res.Status = status
		res.Message = msg
		return res
	}

	e.transition(r, em, domain.StatusCompiling)
	if ctx.Err() != nil {
		return finish(domain.StatusCancelled, "Execution stopped.")
	}

	sdk, err := e.cfg.SDK(ctx)
	if err != nil {
		return finish(domain.StatusInternalError, "Go SDK not available: "+err.Error())
	}
	if !sdk.Supported {
		return finish(domain.StatusInternalError, "Go SDK not supported: "+sdk.Problem)
	}
	res.GoVersion = sdk.Version

	if e.enforceStdlib.Load() {
		std, err := e.std.Packages(ctx, sdk)
		if err != nil {
			return finish(domain.StatusInternalError, err.Error())
		}
		if err := golang.CheckImports(req.Code, std); err != nil {
			res.Compiler = err.Error()
			em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamCompiler, Data: err.Error() + "\n"})
			return finish(domain.StatusCompilationError, "")
		}
	}

	dir, err := os.MkdirTemp(e.cfg.TempRoot, "gos-run-")
	if err != nil {
		return finish(domain.StatusInternalError, "create temp dir: "+err.Error())
	}
	defer os.RemoveAll(dir)

	bin, status, msg := e.compile(ctx, dir, sdk, req, &res, em)
	if status != "" {
		return finish(status, msg)
	}

	e.transition(r, em, domain.StatusRunning)
	status, msg = e.runBinary(ctx, r, bin, dir, req.Limit, &res, em)
	return finish(status, msg)
}

func (e *Engine) transition(r *run, em *emitter, to domain.Status) {
	r.mu.Lock()
	from := r.status
	if !domain.CanTransition(from, to) {
		// A programming error: surface it instead of hiding it.
		to = domain.StatusInternalError
	}
	r.status = to
	r.mu.Unlock()
	em.emit(domain.ExecutionEvent{Type: domain.EventStatus, Status: to})
}

// compile writes the module and runs `go build`. On success it returns the
// binary path and an empty status.
func (e *Engine) compile(ctx context.Context, dir string, sdk golang.SDK, req domain.Request, res *domain.Result, em *emitter) (string, domain.Status, string) {
	gomod := fmt.Sprintf("module gos.local/experiment\n\ngo %s\n", sdk.LanguageVersion())
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o600); err != nil {
		return "", domain.StatusInternalError, "write go.mod: " + err.Error()
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(req.Code), 0o600); err != nil {
		return "", domain.StatusInternalError, "write main.go: " + err.Error()
	}

	bin := filepath.Join(dir, "experiment")
	args := []string{"build", "-o", bin}
	if req.Race {
		args = append(args, "-race")
	}
	args = append(args, ".")

	cctx, cancel := context.WithTimeoutCause(ctx, req.Limit.CompileTimeout, errCompileTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, sdk.Path, args...)
	cmd.Dir = dir
	cmd.Env = golang.BaseEnv(sdk)
	if req.Race {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=1")
	}
	out := &cappedBuffer{max: 256 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	process.Configure(cmd)

	start := time.Now()
	err := cmd.Run()
	res.CompileMs = time.Since(start).Milliseconds()
	res.Compiler = out.String()
	if out.Len() > 0 {
		em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamCompiler, Data: out.String()})
	}

	if err == nil {
		return bin, "", ""
	}
	switch cause := context.Cause(cctx); {
	case cctx.Err() != nil && errors.Is(cause, ErrStopped):
		return "", domain.StatusCancelled, "Compilation cancelled."
	case cctx.Err() != nil && errors.Is(cause, errCompileTimeout):
		return "", domain.StatusTimeout, fmt.Sprintf("Compilation exceeded the %s limit.", req.Limit.CompileTimeout)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "", domain.StatusCompilationError, ""
	}
	return "", domain.StatusInternalError, "go build: " + err.Error()
}

type chunk struct {
	stream domain.Stream
	data   []byte
}

// runBinary executes the compiled program and streams its output.
func (e *Engine) runBinary(ctx context.Context, r *run, bin, dir string, lim domain.Limits, res *domain.Result, em *emitter) (domain.Status, string) {
	rctx, cancel := context.WithTimeoutCause(ctx, lim.RunTimeout, errRunTimeout)
	defer cancel()

	// Bounded channel: when the UI side is slow, writers block, the OS pipe
	// fills up and the child blocks on write. That is the backpressure.
	chunks := make(chan chunk, 64)
	abort := make(chan struct{})
	var abortOnce sync.Once
	closeAbort := func() { abortOnce.Do(func() { close(abort) }) }

	// limitCtx ends on Stop (parent ctx), on the run timeout (rctx) or when
	// the aggregator reports the output limit; context.Cause says which.
	limitCtx, limitCancel := context.WithCancelCause(rctx)
	defer limitCancel(nil)

	cmd := exec.CommandContext(limitCtx, bin)
	cmd.Dir = dir
	cmd.Env = golang.ProgramEnv()
	cmd.Stdout = &streamWriter{stream: domain.StreamStdout, ch: chunks, abort: abort}
	cmd.Stderr = &streamWriter{stream: domain.StreamStderr, ch: chunks, abort: abort}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return domain.StatusInternalError, "stdin pipe: " + err.Error()
	}
	process.Configure(cmd)

	agg := &aggregator{
		max:      lim.MaxOutputBytes,
		em:       em,
		interval: e.cfg.FlushInterval,
		onLimit: func() {
			closeAbort()
			limitCancel(errOutputLimit)
		},
	}

	aggDone := make(chan struct{})
	finishAgg := make(chan struct{})
	go func() {
		defer close(aggDone)
		agg.loop(chunks, finishAgg)
	}()

	start := time.Now()
	if err := cmd.Start(); err != nil {
		close(finishAgg)
		<-aggDone
		return domain.StatusInternalError, "start program: " + err.Error()
	}

	var helpers sync.WaitGroup
	helpers.Add(1)
	go func() { // stdin writer
		defer helpers.Done()
		defer stdin.Close()
		for {
			select {
			case <-limitCtx.Done():
				return
			case m := <-r.stdin:
				if m.close {
					em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamSystem, Data: "stdin closed (EOF)\n"})
					return
				}
				if _, err := stdin.Write([]byte(m.text)); err != nil {
					em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamSystem, Data: "stdin: program is no longer reading input\n"})
					return
				}
				em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: domain.StreamStdin, Data: m.text})
			}
		}
	}()

	waitErr := cmd.Wait()
	res.RunMs = time.Since(start).Milliseconds()
	cause := context.Cause(limitCtx)
	killed := limitCtx.Err() != nil

	// Wait has returned: normally the copy goroutines finished and every
	// chunk is in the channel. Abort any write still stuck (a grandchild
	// holding the pipe past WaitDelay), then let the aggregator drain.
	closeAbort()
	limitCancel(nil) // stops the stdin goroutine
	close(finishAgg)
	<-aggDone
	helpers.Wait()

	res.Stdout, res.Stderr = agg.stdout.String(), agg.stderr.String()
	res.Truncated = agg.truncated

	if waitErr == nil {
		code := 0
		res.ExitCode = &code
		return domain.StatusSuccess, ""
	}
	if killed {
		switch {
		case errors.Is(cause, ErrStopped):
			return domain.StatusCancelled, "Execution stopped."
		case errors.Is(cause, errRunTimeout):
			return domain.StatusTimeout, fmt.Sprintf("Execution exceeded the %s limit and was stopped.", lim.RunTimeout)
		case errors.Is(cause, errOutputLimit):
			return domain.StatusOutputLimit, fmt.Sprintf("Output exceeded %s; the program was stopped and the output truncated.", formatBytes(lim.MaxOutputBytes))
		}
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return domain.StatusRuntimeError, fmt.Sprintf("Program terminated by signal: %s.", ws.Signal())
		}
		code := exitErr.ExitCode()
		res.ExitCode = &code
		return domain.StatusRuntimeError, ""
	}
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		code := cmd.ProcessState.ExitCode()
		res.ExitCode = &code
		if code == 0 {
			return domain.StatusSuccess, "A background process kept the output open; it was stopped."
		}
		return domain.StatusRuntimeError, ""
	}
	return domain.StatusInternalError, "wait: " + waitErr.Error()
}

// streamWriter forwards each Write as a chunk. exec copies the child's pipe
// into it from its own goroutine, so a blocking send here is backpressure.
type streamWriter struct {
	stream domain.Stream
	ch     chan<- chunk
	abort  <-chan struct{}
}

var errAborted = errors.New("output aborted")

func (w *streamWriter) Write(p []byte) (int, error) {
	data := bytes.Clone(p) // exec reuses its buffer
	select {
	case w.ch <- chunk{stream: w.stream, data: data}:
		return len(p), nil
	case <-w.abort:
		return 0, errAborted
	}
}

// emitter stamps events with the execution id and a monotonically
// increasing sequence number. The mutex makes "assign seq + emit" atomic,
// so the sink observes events in seq order.
type emitter struct {
	mu   sync.Mutex
	id   string
	seq  uint64
	sink Sink
}

func (e *emitter) emit(ev domain.ExecutionEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seq++
	ev.ExecutionID = e.id
	ev.Seq = e.seq
	ev.Time = time.Now()
	e.sink.Emit(ev)
}

// cappedBuffer keeps at most max bytes.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room > 0 {
		if len(p) > room {
			b.Buffer.Write(p[:room])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}

func newID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%x-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%d MiB", n>>20)
	case n >= 1<<10:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
