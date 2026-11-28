// title: Blocking operations
// concept: Common problems
// level: beginner
// outcome: success
// summary: Spot operations that block: unbuffered sends, receives on nil channels, empty selects, locks held too long.
// expected: Each blocking operation is guarded by a timeout so the program reports what would block instead of hanging.
// ---
package main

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
