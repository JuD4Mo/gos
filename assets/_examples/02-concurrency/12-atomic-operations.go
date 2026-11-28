// title: Atomic operations
// concept: Atomics
// level: intermediate
// outcome: success
// summary: sync/atomic provides lock-free operations on single values.
// expected: The atomic counter always reaches 10000 without a mutex.
// ---
package main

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
