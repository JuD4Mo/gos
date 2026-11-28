// title: Incorrect channel closing
// concept: Common problems
// level: intermediate
// outcome: panic
// summary: INTENTIONALLY BROKEN: sending on a channel after it was closed.
// expected: The program panics with "send on closed channel" (exit code 2). Rule of thumb: only the sender closes, and only once. Closing twice panics too.
// ---
package main

import (
	"fmt"
	"time"
)

// This program is intentionally broken.
func main() {
	ch := make(chan int, 10)

	go func() {
		for i := 0; i < 5; i++ {
			ch <- i
			time.Sleep(10 * time.Millisecond)
		}
	}()

	time.Sleep(25 * time.Millisecond)
	close(ch) // the receiver closes while the sender is still sending: wrong

	for v := range ch {
		fmt.Println("received", v)
	}
	time.Sleep(50 * time.Millisecond) // the sender panics meanwhile
	fmt.Println("not reached")
}
