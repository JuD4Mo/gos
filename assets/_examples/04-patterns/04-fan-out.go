// title: Fan-out
// concept: Patterns
// level: intermediate
// outcome: success
// summary: Distribute work from one channel to several goroutines.
// expected: Each task is handled by whichever worker is free; per-worker counts vary between runs.
// ---
package main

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
