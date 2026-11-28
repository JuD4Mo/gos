// title: Race conditions
// concept: Common problems
// level: intermediate
// outcome: race
// summary: INTENTIONALLY BROKEN: many goroutines increment a shared counter without synchronisation.
// expected: The final count is usually less than 2000 and changes between runs. Enable the race detector in Settings (needs cgo) and Go reports "WARNING: DATA RACE" with both stack traces. Fix: sync.Mutex or atomic.Int64.
// ---
package main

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
