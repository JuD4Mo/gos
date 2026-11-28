// title: Goroutine leaks
// concept: Common problems
// level: intermediate
// outcome: leak
// summary: INTENTIONALLY BROKEN: goroutines blocked on a channel nobody reads are never collected.
// expected: runtime.NumGoroutine grows with every call to leaky. The fixed version uses a buffered channel so the sender can always finish.
// ---
package main

import (
	"fmt"
	"runtime"
	"time"
)

// leaky returns the first result and abandons the slower goroutines,
// which stay blocked on their send forever.
func leaky() int {
	ch := make(chan int) // unbuffered: the bug
	for i := 0; i < 3; i++ {
		go func() {
			time.Sleep(time.Duration(i) * time.Millisecond)
			ch <- i
		}()
	}
	return <-ch
}

func fixed() int {
	ch := make(chan int, 3) // room for every sender
	for i := 0; i < 3; i++ {
		go func() { ch <- i }()
	}
	return <-ch
}

func main() {
	fmt.Println("goroutines at start:", runtime.NumGoroutine())
	for i := 0; i < 5; i++ {
		leaky()
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Println("after 5 leaky calls:", runtime.NumGoroutine())

	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		fixed()
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Println("after 5 fixed calls: ", runtime.NumGoroutine(), "(unchanged from", before, ")")
}
