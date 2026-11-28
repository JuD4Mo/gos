// title: Semaphore pattern
// concept: Patterns
// level: intermediate
// outcome: success
// summary: A buffered channel used as a counting semaphore limits how many goroutines run at once.
// expected: Ten tasks start, but the reported maximum concurrency never exceeds 3.
// ---
package main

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
