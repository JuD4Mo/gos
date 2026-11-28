// title: Unbuffered channels
// concept: Channels
// level: beginner
// outcome: success
// summary: A send on an unbuffered channel blocks until another goroutine receives: a synchronisation point.
// expected: The timestamps show the sender waiting ~200ms until main is ready to receive.
// ---
package main

import (
	"fmt"
	"time"
)

func main() {
	start := time.Now()
	ch := make(chan string) // unbuffered

	go func() {
		fmt.Printf("[%3dms] sender: sending...\n", time.Since(start).Milliseconds())
		ch <- "ping" // blocks until main receives
		fmt.Printf("[%3dms] sender: delivered\n", time.Since(start).Milliseconds())
	}()

	time.Sleep(200 * time.Millisecond)
	msg := <-ch
	fmt.Printf("[%3dms] main: received %q\n", time.Since(start).Milliseconds(), msg)
	time.Sleep(10 * time.Millisecond)
}
