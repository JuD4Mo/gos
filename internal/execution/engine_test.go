package execution

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"gos/internal/domain"
	"gos/internal/golang"
)

// recorder is a Sink that keeps every event, safe for concurrent use.
type recorder struct {
	mu     sync.Mutex
	events []domain.ExecutionEvent
}

func (r *recorder) Emit(e domain.ExecutionEvent) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}

func (r *recorder) all() []domain.ExecutionEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.ExecutionEvent(nil), r.events...)
}

func (r *recorder) output(id string, stream domain.Stream) string {
	var b strings.Builder
	for _, e := range r.all() {
		if e.ExecutionID == id && e.Type == domain.EventOutput && e.Stream == stream {
			b.WriteString(e.Data)
		}
	}
	return b.String()
}

var (
	sdkOnce sync.Once
	sdk     golang.SDK
	sdkErr  error
)

func testSDK(t *testing.T) golang.SDK {
	t.Helper()
	sdkOnce.Do(func() { sdk, sdkErr = golang.Detect(context.Background(), "") })
	if sdkErr != nil {
		t.Skipf("no Go SDK: %v", sdkErr)
	}
	return sdk
}

type harness struct {
	t       *testing.T
	eng     *Engine
	rec     *recorder
	tmp     string
	results chan domain.Result
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	s := testSDK(t)
	h := &harness{t: t, rec: &recorder{}, tmp: t.TempDir(), results: make(chan domain.Result, 8)}
	h.eng = New(Config{
		SDK:           func(context.Context) (golang.SDK, error) { return s, nil },
		Sink:          h.rec,
		OnFinish:      func(r domain.Result) { h.results <- r },
		TempRoot:      h.tmp,
		EnforceStdlib: true,
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.eng.Shutdown(ctx); err != nil {
			t.Errorf("shutdown: %v", err)
		}
	})
	return h
}

func limits() domain.Limits {
	l := domain.DefaultLimits()
	l.RunTimeout = 10 * time.Second
	return l
}

func (h *harness) start(code string, lim domain.Limits) string {
	h.t.Helper()
	id, err := h.eng.Start(domain.Request{Name: h.t.Name(), Code: code, Limit: lim})
	if err != nil {
		h.t.Fatalf("start: %v", err)
	}
	return id
}

func (h *harness) wait(id string) domain.Result {
	h.t.Helper()
	select {
	case r := <-h.results:
		if r.ExecutionID != id {
			h.t.Fatalf("result for %s, want %s", r.ExecutionID, id)
		}
		return r
	case <-time.After(90 * time.Second):
		h.t.Fatalf("execution %s did not finish", id)
	}
	return domain.Result{}
}

func (h *harness) run(code string) domain.Result {
	h.t.Helper()
	return h.wait(h.start(code, limits()))
}

// waitFor polls until cond is true (used to wait for "the program is now
// running and printed its prompt").
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

const hello = `package main

import "fmt"

func main() {
	fmt.Println("Hello, Go's!")
}
`

func TestHelloWorld(t *testing.T) {
	h := newHarness(t)
	res := h.run(hello)
	if res.Status != domain.StatusSuccess {
		t.Fatalf("status = %s, msg=%s compiler=%s", res.Status, res.Message, res.Compiler)
	}
	if res.Stdout != "Hello, Go's!\n" {
		t.Fatalf("stdout = %q", res.Stdout)
	}
	if res.ExitCode == nil || *res.ExitCode != 0 {
		t.Fatalf("exit code = %v", res.ExitCode)
	}
	if got := h.rec.output(res.ExecutionID, domain.StreamStdout); got != res.Stdout {
		t.Fatalf("streamed %q, result %q", got, res.Stdout)
	}
}

func TestEventsAreOrderedAndComplete(t *testing.T) {
	h := newHarness(t)
	res := h.run(hello)
	var statuses []domain.Status
	var last uint64
	evs := h.rec.all()
	for i, e := range evs {
		if e.ExecutionID != res.ExecutionID {
			t.Fatalf("foreign event %+v", e)
		}
		if e.Seq != last+1 {
			t.Fatalf("seq gap: %d after %d", e.Seq, last)
		}
		last = e.Seq
		if e.Type == domain.EventStatus {
			statuses = append(statuses, e.Status)
		}
		if e.Type == domain.EventResult && i != len(evs)-1 {
			t.Fatalf("result event is not last")
		}
	}
	want := []domain.Status{domain.StatusCompiling, domain.StatusRunning, domain.StatusSuccess}
	if strings.Join(toStrings(statuses), ",") != strings.Join(toStrings(want), ",") {
		t.Fatalf("statuses = %v", statuses)
	}
}

func toStrings(s []domain.Status) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = string(v)
	}
	return out
}

func TestSyntaxErrorIsCompilationError(t *testing.T) {
	h := newHarness(t)
	res := h.run("package main\n\nfunc main() {\n\tfmt.Println(\"x\"\n}\n")
	if res.Status != domain.StatusCompilationError {
		t.Fatalf("status = %s", res.Status)
	}
	if !strings.Contains(res.Compiler, "main.go:") {
		t.Fatalf("compiler output lacks position: %q", res.Compiler)
	}
}

func TestTypeErrorIsCompilationError(t *testing.T) {
	h := newHarness(t)
	res := h.run("package main\n\nfunc main() {\n\tvar x int = \"no\"\n\t_ = x\n}\n")
	if res.Status != domain.StatusCompilationError || !strings.Contains(res.Compiler, "cannot use") {
		t.Fatalf("status = %s, compiler = %q", res.Status, res.Compiler)
	}
}

func TestPanicIsRuntimeError(t *testing.T) {
	h := newHarness(t)
	res := h.run("package main\n\nfunc main() {\n\tvar m map[string]int\n\tm[\"a\"] = 1\n}\n")
	if res.Status != domain.StatusRuntimeError {
		t.Fatalf("status = %s", res.Status)
	}
	if !strings.Contains(res.Stderr, "panic: assignment to entry in nil map") || !strings.Contains(res.Stderr, "goroutine 1") {
		t.Fatalf("stderr = %q", res.Stderr)
	}
	if res.ExitCode == nil || *res.ExitCode != 2 {
		t.Fatalf("exit code = %v", res.ExitCode)
	}
}

func TestDeadlockDetectedByRuntime(t *testing.T) {
	h := newHarness(t)
	res := h.run("package main\n\nfunc main() {\n\tch := make(chan int)\n\tch <- 1\n}\n")
	if res.Status != domain.StatusRuntimeError {
		t.Fatalf("status = %s", res.Status)
	}
	if !strings.Contains(res.Stderr, "all goroutines are asleep - deadlock!") {
		t.Fatalf("stderr = %q", res.Stderr)
	}
}

func TestGoroutinesAndChannels(t *testing.T) {
	h := newHarness(t)
	res := h.run(`package main

import (
	"fmt"
	"sync"
)

func main() {
	unbuf := make(chan int)
	go func() { unbuf <- 42 }()
	fmt.Println("unbuffered", <-unbuf)

	buf := make(chan string, 2)
	buf <- "a"
	buf <- "b"
	close(buf)
	for s := range buf {
		fmt.Println("buffered", s)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	sum := 0
	for i := 1; i <= 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			sum += i
			mu.Unlock()
		}()
	}
	wg.Wait()
	fmt.Println("sum", sum)
}
`)
	want := "unbuffered 42\nbuffered a\nbuffered b\nsum 5050\n"
	if res.Status != domain.StatusSuccess || res.Stdout != want {
		t.Fatalf("status=%s stdout=%q stderr=%q", res.Status, res.Stdout, res.Stderr)
	}
}

func TestStopInfiniteLoop(t *testing.T) {
	h := newHarness(t)
	id := h.start("package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"looping\")\n\tfor {\n\t}\n}\n", limits())
	waitFor(t, "loop to start", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "looping") })
	start := time.Now()
	if err := h.eng.Stop(id); err != nil {
		t.Fatal(err)
	}
	res := h.wait(id)
	if res.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", res.Status)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("stop took %s", d)
	}
}

func TestStopDuringCompile(t *testing.T) {
	h := newHarness(t)
	// A unique constant defeats the build cache so compilation takes a moment.
	code := hello + "\nconst unique = " + strconv.FormatInt(time.Now().UnixNano(), 10) + "\n"
	id := h.start(code, limits())
	_ = h.eng.Stop(id)
	res := h.wait(id)
	if res.Status != domain.StatusCancelled && res.Status != domain.StatusSuccess {
		// Success is acceptable only if the run finished before Stop landed.
		t.Fatalf("status = %s", res.Status)
	}
}

func TestRunTimeout(t *testing.T) {
	h := newHarness(t)
	lim := limits()
	lim.RunTimeout = 1500 * time.Millisecond
	id := h.start("package main\n\nimport \"time\"\n\nfunc main() {\n\ttime.Sleep(time.Hour)\n}\n", lim)
	res := h.wait(id)
	if res.Status != domain.StatusTimeout {
		t.Fatalf("status = %s", res.Status)
	}
	if res.RunMs < 1400 || res.RunMs > 6000 {
		t.Fatalf("run took %dms", res.RunMs)
	}
}

func TestLargeOutputIsTruncatedAndStopped(t *testing.T) {
	h := newHarness(t)
	lim := limits()
	lim.MaxOutputBytes = 256 << 10
	id := h.start(`package main

import "fmt"

func main() {
	for i := 0; ; i++ {
		fmt.Println("line", i, "ñandú 🌷")
	}
}
`, lim)
	res := h.wait(id)
	if res.Status != domain.StatusOutputLimit {
		t.Fatalf("status = %s", res.Status)
	}
	if !res.Truncated {
		t.Fatal("expected truncated")
	}
	if n := len(res.Stdout) + len(res.Stderr); int64(n) > lim.MaxOutputBytes {
		t.Fatalf("kept %d bytes > limit", n)
	}
	streamed := h.rec.output(id, domain.StreamStdout)
	if strings.Contains(streamed, "�") {
		t.Fatal("streamed output contains replacement characters: UTF-8 split across events")
	}
	events := 0
	for _, e := range h.rec.all() {
		if e.Type == domain.EventOutput && e.Stream == domain.StreamStdout {
			events++
		}
	}
	if events > 200 {
		t.Fatalf("output not batched: %d events", events)
	}
}

func TestLargeOutputWithinLimit(t *testing.T) {
	h := newHarness(t)
	res := h.run(`package main

import (
	"fmt"
	"os"
)

func main() {
	for i := 0; i < 20000; i++ {
		fmt.Println("stdout", i)
		if i%1000 == 0 {
			fmt.Fprintln(os.Stderr, "stderr", i)
		}
	}
}
`)
	if res.Status != domain.StatusSuccess || res.Truncated {
		t.Fatalf("status=%s truncated=%v", res.Status, res.Truncated)
	}
	if got := strings.Count(res.Stdout, "\n"); got != 20000 {
		t.Fatalf("stdout lines = %d", got)
	}
	if got := strings.Count(res.Stderr, "\n"); got != 20 {
		t.Fatalf("stderr lines = %d", got)
	}
}

const echo = `package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	fmt.Println("ready")
	sc := bufio.NewScanner(os.Stdin)
	n := 0
	for sc.Scan() {
		n++
		fmt.Println("got:", sc.Text())
	}
	fmt.Println("lines:", n)
}
`

func TestStdinAndEOF(t *testing.T) {
	h := newHarness(t)
	id := h.start(echo, limits())
	waitFor(t, "ready", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "ready") })
	if err := h.eng.WriteStdin(id, "hola\n"); err != nil {
		t.Fatal(err)
	}
	if err := h.eng.WriteStdin(id, "mundo\n"); err != nil {
		t.Fatal(err)
	}
	if err := h.eng.CloseStdin(id); err != nil {
		t.Fatal(err)
	}
	if err := h.eng.WriteStdin(id, "late\n"); err != ErrStdinClosed {
		t.Fatalf("write after close: %v", err)
	}
	res := h.wait(id)
	want := "ready\ngot: hola\ngot: mundo\nlines: 2\n"
	if res.Status != domain.StatusSuccess || res.Stdout != want {
		t.Fatalf("status=%s stdout=%q", res.Status, res.Stdout)
	}
	if got := h.rec.output(id, domain.StreamStdin); got != "hola\nmundo\n" {
		t.Fatalf("stdin echo = %q", got)
	}
}

func TestFmtScan(t *testing.T) {
	h := newHarness(t)
	id := h.start("package main\n\nimport \"fmt\"\n\nfunc main() {\n\tvar a, b int\n\tfmt.Scan(&a, &b)\n\tfmt.Println(a + b)\n}\n", limits())
	_ = h.eng.WriteStdin(id, "40 2\n")
	res := h.wait(id)
	if res.Status != domain.StatusSuccess || res.Stdout != "42\n" {
		t.Fatalf("status=%s stdout=%q", res.Status, res.Stdout)
	}
}

func TestStopWhileWaitingForStdin(t *testing.T) {
	h := newHarness(t)
	id := h.start(echo, limits())
	waitFor(t, "ready", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "ready") })
	_ = h.eng.Stop(id)
	if res := h.wait(id); res.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", res.Status)
	}
}

func TestStopKillsChildProcesses(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("no sleep binary")
	}
	h := newHarness(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	code := `package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

func main() {
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	os.WriteFile(` + strconv.Quote(pidFile) + `, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	fmt.Println("child started")
	cmd.Wait()
}
`
	id := h.start(code, limits())
	waitFor(t, "child", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "child started") })
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))
	_ = h.eng.Stop(id)
	if res := h.wait(id); res.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", res.Status)
	}
	waitFor(t, "grandchild to die", func() bool {
		// Signal 0 checks existence. A zombie may linger until reaped by init,
		// so also accept a "Z" state in /proc.
		if err := syscall.Kill(pid, 0); err != nil {
			return true
		}
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		return err != nil || strings.Contains(string(stat), ") Z ")
	})
}

func TestTempDirsAreRemoved(t *testing.T) {
	h := newHarness(t)
	h.run(hello)
	h.run("package main\n\nfunc main() { panic(1) }\n")
	entries, err := os.ReadDir(h.tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover temp entries: %v", entries)
	}
}

func TestNonStdlibImportRejected(t *testing.T) {
	h := newHarness(t)
	res := h.run("package main\n\nimport (\n\t\"fmt\"\n\t\"github.com/example/nope\"\n)\n\nfunc main() { fmt.Println(nope.X) }\n")
	if res.Status != domain.StatusCompilationError {
		t.Fatalf("status = %s", res.Status)
	}
	if !strings.Contains(res.Compiler, `main.go:5: import "github.com/example/nope" is not in the standard library`) {
		t.Fatalf("compiler = %q", res.Compiler)
	}
}

func TestConsecutiveRunsDoNotMix(t *testing.T) {
	h := newHarness(t)
	var ids []string
	for i := 0; i < 4; i++ {
		res := h.run("package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(" + strconv.Itoa(i) + ") }\n")
		if res.Stdout != strconv.Itoa(i)+"\n" {
			t.Fatalf("run %d stdout = %q", i, res.Stdout)
		}
		ids = append(ids, res.ExecutionID)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = true
	}
	for _, e := range h.rec.all() {
		if !seen[e.ExecutionID] {
			t.Fatalf("event with unknown id %s", e.ExecutionID)
		}
	}
}

func TestOnlyOneActiveExecution(t *testing.T) {
	h := newHarness(t)
	id := h.start(echo, limits())
	if _, err := h.eng.Start(domain.Request{Code: hello, Limit: limits()}); err != ErrBusy {
		t.Fatalf("second start: %v", err)
	}
	_ = h.eng.Stop(id)
	h.wait(id)
	// Now a new run is accepted.
	h.run(hello)
}

func TestConcurrentStopsAndStdin(t *testing.T) {
	h := newHarness(t)
	id := h.start(echo, limits())
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = h.eng.WriteStdin(id, "x\n") }()
		go func() { defer wg.Done(); _ = h.eng.Stop(id) }()
	}
	wg.Wait()
	if res := h.wait(id); res.Status != domain.StatusCancelled && res.Status != domain.StatusSuccess {
		t.Fatalf("status = %s", res.Status)
	}
}

func TestShutdownStopsActiveRun(t *testing.T) {
	h := newHarness(t)
	id := h.start(echo, limits())
	waitFor(t, "ready", func() bool { return strings.Contains(h.rec.output(id, domain.StreamStdout), "ready") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.eng.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if res := h.wait(id); res.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", res.Status)
	}
	if _, err := h.eng.Start(domain.Request{Code: hello, Limit: limits()}); err != ErrClosed {
		t.Fatalf("start after shutdown: %v", err)
	}
}

func TestMissingSDK(t *testing.T) {
	results := make(chan domain.Result, 1)
	eng := New(Config{
		SDK:      func(context.Context) (golang.SDK, error) { return golang.SDK{}, golang.ErrNotFound },
		Sink:     SinkFunc(func(domain.ExecutionEvent) {}),
		OnFinish: func(r domain.Result) { results <- r },
	})
	if _, err := eng.Start(domain.Request{Code: hello, Limit: limits()}); err != nil {
		t.Fatal(err)
	}
	if r := <-results; r.Status != domain.StatusInternalError || !strings.Contains(r.Message, "not available") {
		t.Fatalf("result = %+v", r)
	}
}
