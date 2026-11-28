// title: Worker pools
// concept: Patterns
// level: intermediate
// outcome: success
// summary: A fixed number of workers consume jobs from a shared channel, bounding concurrency.
// expected: Three workers process nine jobs; the total time is about a third of doing them sequentially.
// ---
package main

import (
	"fmt"
	"sync"
	"time"
)

func worker(id int, jobs <-chan int, results chan<- string, wg *sync.WaitGroup) {
	defer wg.Done()
	for j := range jobs {
		time.Sleep(30 * time.Millisecond)
		results <- fmt.Sprintf("worker %d finished job %d", id, j)
	}
}

func main() {
	start := time.Now()
	jobs := make(chan int, 9)
	results := make(chan string, 9)

	var wg sync.WaitGroup
	for w := 1; w <= 3; w++ {
		wg.Add(1)
		go worker(w, jobs, results, &wg)
	}
	for j := 1; j <= 9; j++ {
		jobs <- j
	}
	close(jobs) // workers exit their range loops

	go func() {
		wg.Wait()
		close(results) // close results once every worker is done
	}()
	n := 0
	for r := range results {
		fmt.Println(r)
		n++
	}
	fmt.Printf("%d jobs in ~%dms\n", n, time.Since(start).Milliseconds()/10*10)
}
