// title: RWMutexes
// concept: Mutexes
// level: intermediate
// outcome: success
// summary: sync.RWMutex lets many readers proceed together while writers get exclusive access.
// expected: Readers overlap (total time is close to one read, not five), while the writer runs alone.
// ---
package main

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
