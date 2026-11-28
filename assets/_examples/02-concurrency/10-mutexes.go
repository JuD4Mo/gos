// title: Mutexes
// concept: Mutexes
// level: intermediate
// outcome: success
// summary: sync.Mutex makes a critical section exclusive so goroutines can share state safely.
// expected: With the mutex the final count is always 1000. Remove Lock/Unlock and run with the race detector to see why it matters.
// ---
package main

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
