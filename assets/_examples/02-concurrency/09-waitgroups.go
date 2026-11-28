// title: WaitGroups
// concept: WaitGroups
// level: beginner
// outcome: success
// summary: sync.WaitGroup waits for a collection of goroutines to finish.
// expected: Add before starting each goroutine, Done when it finishes, Wait blocks until the counter is zero.
// ---
package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	urls := []string{"songs", "invitation", "experiments", "tulips"}
	results := make([]string, len(urls))

	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1) // before the goroutine starts, never inside it
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(len(u)) * 10 * time.Millisecond)
			results[i] = "fetched " + u // each goroutine writes its own index: no race
		}()
	}
	wg.Wait()
	for _, r := range results {
		fmt.Println(r)
	}
}
