EXAMPLES = {}

EXAMPLES["05-problems/01-deadlock.go"] = ("Deadlocks", "Common problems", "beginner", "deadlock",
"INTENTIONALLY BROKEN: main sends on an unbuffered channel that nobody will ever receive from, so it blocks forever.",
"The Go runtime detects that every goroutine is blocked and aborts with \"fatal error: all goroutines are asleep - deadlock!\" and exit code 2. Fix: send in a separate goroutine or use a buffered channel.",
r'''package main

import "fmt"

// This program is intentionally broken.
func main() {
	ch := make(chan int)

	fmt.Println("sending on an unbuffered channel with no receiver...")
	ch <- 1 // blocks forever: nobody will ever receive

	fmt.Println("never printed", <-ch)
}
''')

EXAMPLES["05-problems/02-race-condition.go"] = ("Race conditions", "Common problems", "intermediate", "race",
"INTENTIONALLY BROKEN: many goroutines increment a shared counter without synchronisation.",
"The final count is usually less than 2000 and changes between runs. Enable the race detector in Settings (needs cgo) and Go reports \"WARNING: DATA RACE\" with both stack traces. Fix: sync.Mutex or atomic.Int64.",
r'''package main

import (
	"fmt"
	"sync"
)

// This program is intentionally broken.
func main() {
	counter := 0
	var wg sync.WaitGroup
	for i := 0; i < 2000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			counter++ // read-modify-write from many goroutines: a data race
		}()
	}
	wg.Wait()
	fmt.Println("expected 2000, got", counter)
}
''')

EXAMPLES["05-problems/03-goroutine-leak.go"] = ("Goroutine leaks", "Common problems", "intermediate", "leak",
"INTENTIONALLY BROKEN: goroutines blocked on a channel nobody reads are never collected.",
"runtime.NumGoroutine grows with every call to leaky. The fixed version uses a buffered channel so the sender can always finish.",
r'''package main

import (
	"fmt"
	"runtime"
	"time"
)

// leaky returns the first result and abandons the slower goroutines,
// which stay blocked on their send forever.
func leaky() int {
	ch := make(chan int) // unbuffered: the bug
	for i := 0; i < 3; i++ {
		go func() {
			time.Sleep(time.Duration(i) * time.Millisecond)
			ch <- i
		}()
	}
	return <-ch
}

func fixed() int {
	ch := make(chan int, 3) // room for every sender
	for i := 0; i < 3; i++ {
		go func() { ch <- i }()
	}
	return <-ch
}

func main() {
	fmt.Println("goroutines at start:", runtime.NumGoroutine())
	for i := 0; i < 5; i++ {
		leaky()
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Println("after 5 leaky calls:", runtime.NumGoroutine())

	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		fixed()
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Println("after 5 fixed calls: ", runtime.NumGoroutine(), "(unchanged from", before, ")")
}
''')

EXAMPLES["05-problems/04-blocking-operations.go"] = ("Blocking operations", "Common problems", "beginner", "success",
"Spot operations that block: unbuffered sends, receives on nil channels, empty selects, locks held too long.",
"Each blocking operation is guarded by a timeout so the program reports what would block instead of hanging.",
r'''package main

import (
	"fmt"
	"sync"
	"time"
)

func blocks(name string, op func()) {
	done := make(chan struct{})
	go func() {
		op()
		close(done)
	}()
	select {
	case <-done:
		fmt.Printf("%-32s returned\n", name)
	case <-time.After(100 * time.Millisecond):
		fmt.Printf("%-32s BLOCKS\n", name)
	}
}

func main() {
	var nilCh chan int
	unbuf := make(chan int)
	buf := make(chan int, 1)
	var mu sync.Mutex
	mu.Lock() // held and never released

	blocks("send on unbuffered (no reader)", func() { unbuf <- 1 })
	blocks("send on buffered (has room)", func() { buf <- 1 })
	blocks("receive from nil channel", func() { <-nilCh })
	blocks("lock an already locked mutex", func() { mu.Lock() })
	blocks("time.Sleep(10ms)", func() { time.Sleep(10 * time.Millisecond) })
	// The goroutines that BLOCK are leaked here; fine for a demo that exits.
}
''')

EXAMPLES["05-problems/05-incorrect-channel-closing.go"] = ("Incorrect channel closing", "Common problems", "intermediate", "panic",
"INTENTIONALLY BROKEN: sending on a channel after it was closed.",
"The program panics with \"send on closed channel\" (exit code 2). Rule of thumb: only the sender closes, and only once. Closing twice panics too.",
r'''package main

import (
	"fmt"
	"time"
)

// This program is intentionally broken.
func main() {
	ch := make(chan int, 10)

	go func() {
		for i := 0; i < 5; i++ {
			ch <- i
			time.Sleep(10 * time.Millisecond)
		}
	}()

	time.Sleep(25 * time.Millisecond)
	close(ch) // the receiver closes while the sender is still sending: wrong

	for v := range ch {
		fmt.Println("received", v)
	}
	time.Sleep(50 * time.Millisecond) // the sender panics meanwhile
	fmt.Println("not reached")
}
''')

EXAMPLES["05-problems/06-improper-synchronization.go"] = ("Improper synchronization", "Common problems", "advanced", "success",
"INTENTIONALLY BROKEN: using time.Sleep instead of real synchronisation, and calling wg.Add inside the goroutine.",
"The sleep-based version may print before all work is done, so its count varies. The fixed version is always correct because wg.Add happens before go and main waits on wg.Wait.",
r'''package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

func broken() int64 {
	var done atomic.Int64
	for i := 0; i < 50; i++ {
		go func() {
			time.Sleep(time.Duration(i%7) * time.Millisecond)
			done.Add(1)
		}()
	}
	time.Sleep(3 * time.Millisecond) // "should be enough": it is not
	return done.Load()
}

func fixed() int64 {
	var done atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1) // before go, not inside the goroutine
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(i%7) * time.Millisecond)
			done.Add(1)
		}()
	}
	wg.Wait()
	return done.Load()
}

func main() {
	fmt.Println("sleep-based 'sync':", broken(), "of 50 finished")
	fmt.Println("WaitGroup:         ", fixed(), "of 50 finished")
}
''')
