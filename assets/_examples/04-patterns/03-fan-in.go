// title: Fan-in
// concept: Patterns
// level: intermediate
// outcome: success
// summary: Merge several channels into one.
// expected: Messages from both sources interleave in a single stream that closes when both are done.
// ---
package main

import (
	"fmt"
	"sync"
	"time"
)

func source(name string, n int, every time.Duration) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		for i := 1; i <= n; i++ {
			time.Sleep(every)
			ch <- fmt.Sprintf("%s #%d", name, i)
		}
	}()
	return ch
}

func merge(inputs ...<-chan string) <-chan string {
	out := make(chan string)
	var wg sync.WaitGroup
	for _, in := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for v := range in {
				out <- v
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

func main() {
	for msg := range merge(source("guitar", 3, 30*time.Millisecond), source("synth", 3, 45*time.Millisecond)) {
		fmt.Println(msg)
	}
}
