// title: Select
// concept: Select
// level: intermediate
// outcome: success
// summary: select waits on several channel operations and runs the first one that is ready.
// expected: Messages arrive in order of their delays; the timeout case fires when nothing else is ready.
// ---
package main

import (
	"fmt"
	"time"
)

func after(d time.Duration, msg string) <-chan string {
	ch := make(chan string, 1)
	go func() {
		time.Sleep(d)
		ch <- msg
	}()
	return ch
}

func main() {
	fast := after(50*time.Millisecond, "fast")
	slow := after(150*time.Millisecond, "slow")
	never := make(chan string)

	for i := 0; i < 3; i++ {
		select {
		case m := <-fast:
			fmt.Println("received", m)
		case m := <-slow:
			fmt.Println("received", m)
		case m := <-never:
			fmt.Println("impossible", m)
		case <-time.After(300 * time.Millisecond):
			fmt.Println("timeout: nothing ready")
		}
	}
}
