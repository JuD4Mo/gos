EXAMPLES = {}

EXAMPLES["04-patterns/01-worker-pools.go"] = ("Worker pools", "Patterns", "intermediate", "success",
"A fixed number of workers consume jobs from a shared channel, bounding concurrency.",
"Three workers process nine jobs; the total time is about a third of doing them sequentially.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

func worker(id int, jobs <-chan int, results chan<- string, wg *sync.WaitGroup) {
	defer wg.Done()
	for j := range jobs {
		time.Sleep(30 * time.Millisecond)
		results <- fmt.Sprintf("worker %d finished job %d", id, j)
	}
}

func main() {
	start := time.Now()
	jobs := make(chan int, 9)
	results := make(chan string, 9)

	var wg sync.WaitGroup
	for w := 1; w <= 3; w++ {
		wg.Add(1)
		go worker(w, jobs, results, &wg)
	}
	for j := 1; j <= 9; j++ {
		jobs <- j
	}
	close(jobs) // workers exit their range loops

	go func() {
		wg.Wait()
		close(results) // close results once every worker is done
	}()
	n := 0
	for r := range results {
		fmt.Println(r)
		n++
	}
	fmt.Printf("%d jobs in ~%dms\n", n, time.Since(start).Milliseconds()/10*10)
}
''')

EXAMPLES["04-patterns/02-producer-consumer.go"] = ("Producer-consumer", "Patterns", "beginner", "success",
"A producer and a consumer decoupled by a buffered channel.",
"The buffer lets the producer run ahead of the slower consumer by up to three items.",
r'''package main

import (
	"fmt"
	"time"
)

func producer(out chan<- int) {
	defer close(out)
	for i := 1; i <= 6; i++ {
		fmt.Println("produced", i)
		out <- i
	}
}

func consumer(in <-chan int, done chan<- struct{}) {
	defer close(done)
	for v := range in {
		time.Sleep(40 * time.Millisecond) // slower than the producer
		fmt.Println("        consumed", v)
	}
}

func main() {
	ch := make(chan int, 3)
	done := make(chan struct{})
	go producer(ch)
	go consumer(ch, done)
	<-done
}
''')

EXAMPLES["04-patterns/03-fan-in.go"] = ("Fan-in", "Patterns", "intermediate", "success",
"Merge several channels into one.",
"Messages from both sources interleave in a single stream that closes when both are done.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

func source(name string, n int, every time.Duration) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		for i := 1; i <= n; i++ {
			time.Sleep(every)
			ch <- fmt.Sprintf("%s #%d", name, i)
		}
	}()
	return ch
}

func merge(inputs ...<-chan string) <-chan string {
	out := make(chan string)
	var wg sync.WaitGroup
	for _, in := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for v := range in {
				out <- v
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

func main() {
	for msg := range merge(source("guitar", 3, 30*time.Millisecond), source("synth", 3, 45*time.Millisecond)) {
		fmt.Println(msg)
	}
}
''')

EXAMPLES["04-patterns/04-fan-out.go"] = ("Fan-out", "Patterns", "intermediate", "success",
"Distribute work from one channel to several goroutines.",
"Each task is handled by whichever worker is free; per-worker counts vary between runs.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	tasks := make(chan int)
	var mu sync.Mutex
	handled := map[string]int{}

	var wg sync.WaitGroup
	for _, name := range []string{"A", "B", "C"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range tasks {
				time.Sleep(time.Duration(t%3+1) * 10 * time.Millisecond)
				mu.Lock()
				handled[name]++
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < 12; i++ {
		tasks <- i
	}
	close(tasks)
	wg.Wait()

	total := 0
	for _, name := range []string{"A", "B", "C"} {
		fmt.Printf("worker %s handled %d tasks\n", name, handled[name])
		total += handled[name]
	}
	fmt.Println("total:", total)
}
''')

EXAMPLES["04-patterns/05-pipelines.go"] = ("Pipelines", "Patterns", "intermediate", "success",
"Chain stages connected by channels; each stage is a goroutine.",
"Numbers flow through generate -> square -> filter and come out in order.",
r'''package main

import "fmt"

func generate(nums ...int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for _, n := range nums {
			out <- n
		}
	}()
	return out
}

func square(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for n := range in {
			out <- n * n
		}
	}()
	return out
}

func filter(in <-chan int, keep func(int) bool) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for n := range in {
			if keep(n) {
				out <- n
			}
		}
	}()
	return out
}

func main() {
	even := func(n int) bool { return n%2 == 0 }
	for v := range filter(square(generate(1, 2, 3, 4, 5, 6)), even) {
		fmt.Println(v)
	}
}
''')

EXAMPLES["04-patterns/06-semaphore.go"] = ("Semaphore pattern", "Patterns", "intermediate", "success",
"A buffered channel used as a counting semaphore limits how many goroutines run at once.",
"Ten tasks start, but the reported maximum concurrency never exceeds 3.",
r'''package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	sem := make(chan struct{}, 3) // at most 3 holders
	var running, peak atomic.Int32
	var wg sync.WaitGroup

	for i := 1; i <= 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}        // acquire
			defer func() { <-sem }() // release

			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			running.Add(-1)
			fmt.Println("task", i, "done")
		}()
	}
	wg.Wait()
	fmt.Println("max concurrency:", peak.Load())
}
''')

EXAMPLES["04-patterns/07-graceful-shutdown.go"] = ("Graceful shutdown", "Patterns", "advanced", "success",
"Stop accepting work, let in-flight work finish, then exit, triggered by a signal or a context.",
"A timer simulates Ctrl+C after 200ms. Workers finish their current job before exiting. In a real service, signal.NotifyContext reacts to SIGINT/SIGTERM.",
r'''package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Simulate the user pressing Ctrl+C.
	shutdown, trigger := context.WithCancel(ctx)
	time.AfterFunc(200*time.Millisecond, trigger)

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 1; w <= 2; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				time.Sleep(70 * time.Millisecond)
				fmt.Printf("worker %d finished job %d\n", w, j)
			}
			fmt.Printf("worker %d exiting\n", w)
		}()
	}

	func() {
		defer close(jobs) // stop accepting work
		for j := 1; ; j++ {
			select {
			case <-shutdown.Done():
				fmt.Println("shutdown requested: draining...")
				return
			case jobs <- j:
			}
		}
	}()

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		fmt.Println("clean shutdown")
	case <-time.After(2 * time.Second):
		fmt.Println("forced shutdown")
	}
}
''')
