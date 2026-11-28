// title: Deadlocks
// concept: Common problems
// level: beginner
// outcome: deadlock
// summary: INTENTIONALLY BROKEN: main sends on an unbuffered channel that nobody will ever receive from, so it blocks forever.
// expected: The Go runtime detects that every goroutine is blocked and aborts with "fatal error: all goroutines are asleep - deadlock!" and exit code 2. Fix: send in a separate goroutine or use a buffered channel.
// ---
package main

import "fmt"

// This program is intentionally broken.
func main() {
	ch := make(chan int)

	fmt.Println("sending on an unbuffered channel with no receiver...")
	ch <- 1 // blocks forever: nobody will ever receive

	fmt.Println("never printed", <-ch)
}
