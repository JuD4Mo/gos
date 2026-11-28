// title: Improper synchronization
// concept: Common problems
// level: advanced
// outcome: success
// summary: INTENTIONALLY BROKEN: using time.Sleep instead of real synchronisation, and calling wg.Add inside the goroutine.
// expected: The sleep-based version may print before all work is done, so its count varies. The fixed version is always correct because wg.Add happens before go and main waits on wg.Wait.
// ---
package main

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
