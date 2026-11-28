// title: Buffered channels
// concept: Channels
// level: beginner
// outcome: success
// summary: A buffered channel accepts sends without a receiver until its buffer is full.
// expected: len and cap show the buffer filling up and draining.
// ---
package main

import "fmt"

func main() {
	ch := make(chan int, 3)
	for i := 1; i <= 3; i++ {
		ch <- i // does not block: there is room in the buffer
		fmt.Printf("sent %d  len=%d cap=%d\n", i, len(ch), cap(ch))
	}
	// A fourth send would block forever here (no receiver): try it!

	for len(ch) > 0 {
		fmt.Println("received", <-ch, "len now", len(ch))
	}
}
