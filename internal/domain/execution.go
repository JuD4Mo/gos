// Package domain holds the core vocabulary of Go's: execution states,
// events and results. It has no dependencies on Wails, the filesystem or
// the Go toolchain, so every other package can share these types.
package domain

import (
	"fmt"
	"time"
)

// Status is a state in the lifecycle of a single execution.
//
//	idle ──► compiling ──► running ──► success
//	             │            ├──────► runtime_error
//	             │            ├──────► output_limit
//	             ├────────────┴──────► cancelled | timeout | internal_error
//	             └───────────────────► compilation_error
type Status string

const (
	StatusIdle             Status = "idle"
	StatusCompiling        Status = "compiling"
	StatusRunning          Status = "running"
	StatusSuccess          Status = "success"
	StatusCompilationError Status = "compilation_error"
	StatusRuntimeError     Status = "runtime_error"
	StatusCancelled        Status = "cancelled"
	StatusTimeout          Status = "timeout"
	StatusOutputLimit      Status = "output_limit"
	StatusInternalError    Status = "internal_error"
)

var transitions = map[Status][]Status{
	StatusIdle:      {StatusCompiling, StatusInternalError},
	StatusCompiling: {StatusRunning, StatusCompilationError, StatusCancelled, StatusTimeout, StatusInternalError},
	StatusRunning:   {StatusSuccess, StatusRuntimeError, StatusCancelled, StatusTimeout, StatusOutputLimit, StatusInternalError},
}

// CanTransition reports whether the state machine allows moving from one
// status to another. Terminal states have no outgoing transitions.
func CanTransition(from, to Status) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Terminal reports whether s is a final state.
func (s Status) Terminal() bool {
	_, hasNext := transitions[s]
	return !hasNext
}

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusIdle, StatusCompiling, StatusRunning, StatusSuccess, StatusCompilationError,
		StatusRuntimeError, StatusCancelled, StatusTimeout, StatusOutputLimit, StatusInternalError:
		return true
	}
	return false
}

// Stream identifies where a chunk of output came from.
type Stream string

const (
	StreamStdout Stream = "stdout"
	StreamStderr Stream = "stderr"
	// StreamCompiler carries the output of `go build`.
	StreamCompiler Stream = "compiler"
	// StreamSystem carries messages written by Go's itself, never by the program.
	StreamSystem Stream = "system"
	// StreamStdin echoes what the user sent to the program.
	StreamStdin Stream = "stdin"
)

// EventType classifies an ExecutionEvent.
type EventType string

const (
	EventStatus EventType = "status"
	EventOutput EventType = "output"
	EventResult EventType = "result"
)

// ExecutionEvent is the unit streamed from the engine to the UI.
//
// Seq is strictly increasing within one execution and reflects the order in
// which Go's *received* data. The OS gives no ordering guarantee between
// stdout and stderr, so neither do we.
type ExecutionEvent struct {
	ExecutionID string    `json:"executionId"`
	Seq         uint64    `json:"seq"`
	Type        EventType `json:"type"`
	Stream      Stream    `json:"stream,omitempty"`
	Data        string    `json:"data,omitempty"`
	Status      Status    `json:"status,omitempty"`
	Time        time.Time `json:"time"`
	Result      *Result   `json:"result,omitempty"`
}

// Limits bounds one execution. They protect the app's responsiveness; they
// are NOT a security sandbox.
type Limits struct {
	CompileTimeout time.Duration
	RunTimeout     time.Duration
	MaxOutputBytes int64
}

// DefaultLimits are the values suggested by the product spec.
func DefaultLimits() Limits {
	return Limits{
		CompileTimeout: 60 * time.Second,
		RunTimeout:     30 * time.Second,
		MaxOutputBytes: 2 << 20, // 2 MiB
	}
}

// Validate checks that limits are usable.
func (l Limits) Validate() error {
	if l.CompileTimeout <= 0 || l.RunTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if l.MaxOutputBytes < 1024 {
		return fmt.Errorf("output limit must be at least 1 KiB")
	}
	return nil
}

// Request is what the UI asks the engine to run.
type Request struct {
	Name  string `json:"name"`
	Code  string `json:"code"`
	Race  bool   `json:"race"`
	Limit Limits `json:"-"`
}

// Result summarises a finished execution.
type Result struct {
	ExecutionID string    `json:"executionId"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Status      Status    `json:"status"`
	ExitCode    *int      `json:"exitCode,omitempty"`
	StartedAt   time.Time `json:"startedAt"`
	CompileMs   int64     `json:"compileMs"`
	RunMs       int64     `json:"runMs"`
	Stdout      string    `json:"stdout"`
	Stderr      string    `json:"stderr"`
	Compiler    string    `json:"compiler"`
	Truncated   bool      `json:"truncated"`
	Message     string    `json:"message,omitempty"`
	GoVersion   string    `json:"goVersion"`
	Race        bool      `json:"race"`
}
