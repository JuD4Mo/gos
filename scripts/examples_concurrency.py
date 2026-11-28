EXAMPLES = {}

EXAMPLES["02-concurrency/01-goroutines.go"] = ("Introduction to goroutines", "Goroutines", "beginner", "success",
"Start functions concurrently with the go keyword and wait for them.",
"The order of the worker lines changes between runs: the scheduler decides. main waits with a WaitGroup; without it the program could exit before the goroutines print.",
r'''package main

import (
	"fmt"
	"runtime"
	"sync"
	"time"
)

func worker(id int, wg *sync.WaitGroup) {
	defer wg.Done()
	time.Sleep(time.Duration(10*id) * time.Millisecond)
	fmt.Printf("worker %d done\n", id)
}

func main() {
	fmt.Println("CPUs:", runtime.NumCPU())
	var wg sync.WaitGroup
	for i := 1; i <= 5; i++ {
		wg.Add(1)
		go worker(i, &wg)
	}
	fmt.Println("goroutines running:", runtime.NumGoroutine())
	wg.Wait()
	fmt.Println("all workers finished")
}
''')

EXAMPLES["02-concurrency/02-unbuffered-channels.go"] = ("Unbuffered channels", "Channels", "beginner", "success",
"A send on an unbuffered channel blocks until another goroutine receives: a synchronisation point.",
"The timestamps show the sender waiting ~200ms until main is ready to receive.",
r'''package main

import (
	"fmt"
	"time"
)

func main() {
	start := time.Now()
	ch := make(chan string) // unbuffered

	go func() {
		fmt.Printf("[%3dms] sender: sending...\n", time.Since(start).Milliseconds())
		ch <- "ping" // blocks until main receives
		fmt.Printf("[%3dms] sender: delivered\n", time.Since(start).Milliseconds())
	}()

	time.Sleep(200 * time.Millisecond)
	msg := <-ch
	fmt.Printf("[%3dms] main: received %q\n", time.Since(start).Milliseconds(), msg)
	time.Sleep(10 * time.Millisecond)
}
''')

EXAMPLES["02-concurrency/03-buffered-channels.go"] = ("Buffered channels", "Channels", "beginner", "success",
"A buffered channel accepts sends without a receiver until its buffer is full.",
"len and cap show the buffer filling up and draining.",
r'''package main

import "fmt"

func main() {
	ch := make(chan int, 3)
	for i := 1; i <= 3; i++ {
		ch <- i // does not block: there is room in the buffer
		fmt.Printf("sent %d  len=%d cap=%d\n", i, len(ch), cap(ch))
	}
	// A fourth send would block forever here (no receiver): try it!

	for len(ch) > 0 {
		fmt.Println("received", <-ch, "len now", len(ch))
	}
}
''')

EXAMPLES["02-concurrency/04-channel-directions.go"] = ("Channel directions", "Channels", "intermediate", "success",
"Send-only (chan<-) and receive-only (<-chan) types make intent explicit and are checked by the compiler.",
"The producer can only send and the consumer can only receive; misuse is a compile error.",
r'''package main

import "fmt"

func produce(out chan<- int) {
	for i := 0; i < 3; i++ {
		out <- i * i
	}
	close(out)
	// v := <-out // compile error: receive from send-only channel
}

func consume(in <-chan int, done chan<- bool) {
	for v := range in {
		fmt.Println("consumed", v)
	}
	done <- true
}

func main() {
	ch := make(chan int)
	done := make(chan bool)
	go produce(ch)
	go consume(ch, done)
	<-done
}
''')

EXAMPLES["02-concurrency/05-closing-channels.go"] = ("Closing channels", "Channels", "intermediate", "success",
"Closing a channel tells receivers no more values will come. Receives on a closed channel return the zero value and ok=false.",
"After close, the receiver drains remaining values and then sees ok=false.",
r'''package main

import "fmt"

func main() {
	jobs := make(chan int, 5)
	for i := 1; i <= 3; i++ {
		jobs <- i
	}
	close(jobs) // only the sender should close

	for {
		j, ok := <-jobs
		if !ok {
			fmt.Println("channel closed and drained")
			break
		}
		fmt.Println("job", j)
	}
	v, ok := <-jobs
	fmt.Printf("receive after close: v=%d ok=%v\n", v, ok)
}
''')

EXAMPLES["02-concurrency/06-range-over-channels.go"] = ("Range over channels", "Channels", "beginner", "success",
"for range on a channel receives until the channel is closed.",
"The loop ends by itself once the generator closes the channel.",
r'''package main

import "fmt"

func fibonacci(n int) <-chan int {
	ch := make(chan int)
	go func() {
		defer close(ch) // without this, range would block forever
		a, b := 0, 1
		for i := 0; i < n; i++ {
			ch <- a
			a, b = b, a+b
		}
	}()
	return ch
}

func main() {
	for v := range fibonacci(10) {
		fmt.Print(v, " ")
	}
	fmt.Println()
}
''')

EXAMPLES["02-concurrency/07-select.go"] = ("Select", "Select", "intermediate", "success",
"select waits on several channel operations and runs the first one that is ready.",
"Messages arrive in order of their delays; the timeout case fires when nothing else is ready.",
r'''package main

import (
	"fmt"
	"time"
)

func after(d time.Duration, msg string) <-chan string {
	ch := make(chan string, 1)
	go func() {
		time.Sleep(d)
		ch <- msg
	}()
	return ch
}

func main() {
	fast := after(50*time.Millisecond, "fast")
	slow := after(150*time.Millisecond, "slow")
	never := make(chan string)

	for i := 0; i < 3; i++ {
		select {
		case m := <-fast:
			fmt.Println("received", m)
		case m := <-slow:
			fmt.Println("received", m)
		case m := <-never:
			fmt.Println("impossible", m)
		case <-time.After(300 * time.Millisecond):
			fmt.Println("timeout: nothing ready")
		}
	}
}
''')

EXAMPLES["02-concurrency/08-default-selection.go"] = ("Default selection", "Select", "intermediate", "success",
"A default case makes select non-blocking: try to send or receive without waiting.",
"Sends that would block are dropped instead of stalling the loop.",
r'''package main

import "fmt"

func main() {
	queue := make(chan int, 2)
	for i := 1; i <= 4; i++ {
		select {
		case queue <- i:
			fmt.Println("queued", i)
		default:
			fmt.Println("queue full, dropped", i)
		}
	}

	for {
		select {
		case v := <-queue:
			fmt.Println("processing", v)
		default:
			fmt.Println("nothing left to do")
			return
		}
	}
}
''')

EXAMPLES["02-concurrency/09-waitgroups.go"] = ("WaitGroups", "WaitGroups", "beginner", "success",
"sync.WaitGroup waits for a collection of goroutines to finish.",
"Add before starting each goroutine, Done when it finishes, Wait blocks until the counter is zero.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	urls := []string{"songs", "invitation", "experiments", "tulips"}
	results := make([]string, len(urls))

	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1) // before the goroutine starts, never inside it
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(len(u)) * 10 * time.Millisecond)
			results[i] = "fetched " + u // each goroutine writes its own index: no race
		}()
	}
	wg.Wait()
	for _, r := range results {
		fmt.Println(r)
	}
}
''')

EXAMPLES["02-concurrency/10-mutexes.go"] = ("Mutexes", "Mutexes", "intermediate", "success",
"sync.Mutex makes a critical section exclusive so goroutines can share state safely.",
"With the mutex the final count is always 1000. Remove Lock/Unlock and run with the race detector to see why it matters.",
r'''package main

import (
	"fmt"
	"sync"
)

type SafeCounter struct {
	mu sync.Mutex
	m  map[string]int
}

func (c *SafeCounter) Inc(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key]++
}

func (c *SafeCounter) Value(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[key]
}

func main() {
	c := SafeCounter{m: make(map[string]int)}
	var wg sync.WaitGroup
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Inc("plays")
		}()
	}
	wg.Wait()
	fmt.Println("plays:", c.Value("plays"))
}
''')

EXAMPLES["02-concurrency/11-rwmutexes.go"] = ("RWMutexes", "Mutexes", "intermediate", "success",
"sync.RWMutex lets many readers proceed together while writers get exclusive access.",
"Readers overlap (total time is close to one read, not five), while the writer runs alone.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

type Cache struct {
	mu   sync.RWMutex
	data map[string]string
}

func (c *Cache) Get(k string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	time.Sleep(50 * time.Millisecond) // a slow read
	return c.data[k]
}

func (c *Cache) Set(k, v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[k] = v
}

func main() {
	c := &Cache{data: map[string]string{"mood": "calm"}}
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Get("mood")
		}()
	}
	wg.Wait()
	fmt.Printf("5 concurrent reads took ~%dms\n", time.Since(start).Milliseconds()/10*10)

	c.Set("mood", "curious")
	fmt.Println("mood is now", c.Get("mood"))
}
''')

EXAMPLES["02-concurrency/12-atomic-operations.go"] = ("Atomic operations", "Atomics", "intermediate", "success",
"sync/atomic provides lock-free operations on single values.",
"The atomic counter always reaches 10000 without a mutex.",
r'''package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	var ops atomic.Int64
	var ready atomic.Bool

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				ops.Add(1)
			}
		}()
	}
	wg.Wait()
	ready.Store(true)

	fmt.Println("ops:", ops.Load())
	fmt.Println("ready:", ready.Load())

	var config atomic.Value
	config.Store("v1")
	old := config.Swap("v2")
	fmt.Println("config:", old, "->", config.Load())
}
''')

EXAMPLES["03-context/01-cancellation.go"] = ("Context cancellation", "Context", "intermediate", "success",
"context.WithCancel lets one goroutine tell others to stop.",
"The worker stops shortly after cancel is called and reports context.Canceled.",
r'''package main

import (
	"context"
	"fmt"
	"time"
)

func worker(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			fmt.Println("worker stopping:", ctx.Err())
			return
		case <-time.After(40 * time.Millisecond):
			fmt.Println("working", i)
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go worker(ctx, done)

	time.Sleep(150 * time.Millisecond)
	cancel()
	<-done
	fmt.Println("main: worker finished")
}
''')

EXAMPLES["03-context/02-timeout.go"] = ("Context timeout", "Context", "intermediate", "success",
"context.WithTimeout cancels automatically after a duration.",
"The slow operation is abandoned with context.DeadlineExceeded; the fast one completes.",
r'''package main

import (
	"context"
	"fmt"
	"time"
)

func fetch(ctx context.Context, d time.Duration) (string, error) {
	select {
	case <-time.After(d):
		return fmt.Sprintf("result after %v", d), nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func main() {
	for _, d := range []time.Duration{50 * time.Millisecond, 500 * time.Millisecond} {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		res, err := fetch(ctx, d)
		cancel() // always release the timer
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(res)
	}
}
''')

EXAMPLES["03-context/03-deadline.go"] = ("Context deadline", "Context", "intermediate", "success",
"context.WithDeadline cancels at an absolute time; ctx.Deadline reports it.",
"Each step checks the remaining time and stops once the deadline passes.",
r'''package main

import (
	"context"
	"fmt"
	"time"
)

func main() {
	deadline := time.Now().Add(250 * time.Millisecond)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	if d, ok := ctx.Deadline(); ok {
		fmt.Printf("deadline in ~%dms\n", time.Until(d).Round(10*time.Millisecond).Milliseconds())
	}

	for step := 1; ; step++ {
		select {
		case <-ctx.Done():
			fmt.Println("stopped at step", step, "->", ctx.Err())
			return
		case <-time.After(100 * time.Millisecond):
			fmt.Println("step", step, "complete")
		}
	}
}
''')

EXAMPLES["03-context/04-propagation.go"] = ("Context propagation", "Context", "advanced", "success",
"Contexts form a tree: cancelling a parent cancels every child, and values flow downward.",
"Cancelling the request context stops both the database and cache calls derived from it.",
r'''package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type ctxKey string

func call(ctx context.Context, name string, d time.Duration, wg *sync.WaitGroup) {
	defer wg.Done()
	reqID := ctx.Value(ctxKey("request-id"))
	select {
	case <-time.After(d):
		fmt.Printf("[%v] %s finished\n", reqID, name)
	case <-ctx.Done():
		fmt.Printf("[%v] %s cancelled: %v\n", reqID, name, context.Cause(ctx))
	}
}

func handle(ctx context.Context) {
	var wg sync.WaitGroup
	dbCtx, cancel := context.WithTimeout(ctx, time.Second) // child of ctx
	defer cancel()
	wg.Add(2)
	go call(dbCtx, "database", 500*time.Millisecond, &wg)
	go call(ctx, "cache", 20*time.Millisecond, &wg)
	wg.Wait()
}

func main() {
	root := context.WithValue(context.Background(), ctxKey("request-id"), "req-42")
	ctx, cancel := context.WithCancelCause(root)
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel(fmt.Errorf("client disconnected"))
	}()
	handle(ctx)
}
''')
