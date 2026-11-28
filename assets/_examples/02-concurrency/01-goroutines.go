// title: Introduction to goroutines
// concept: Goroutines
// level: beginner
// outcome: success
// summary: Start functions concurrently with the go keyword and wait for them.
// expected: The order of the worker lines changes between runs: the scheduler decides. main waits with a WaitGroup; without it the program could exit before the goroutines print.
// ---
package main

import (
	"fmt"
	"runtime"
	"sync"
	"time"
)

func worker(id int, wg *sync.WaitGroup) {
	defer wg.Done()
	time.Sleep(time.Duration(10*id) * time.Millisecond)
	fmt.Printf("worker %d done\n", id)
}

func main() {
	fmt.Println("CPUs:", runtime.NumCPU())
	var wg sync.WaitGroup
	for i := 1; i <= 5; i++ {
		wg.Add(1)
		go worker(i, &wg)
	}
	fmt.Println("goroutines running:", runtime.NumGoroutine())
	wg.Wait()
	fmt.Println("all workers finished")
}
