// title: Default selection
// concept: Select
// level: intermediate
// outcome: success
// summary: A default case makes select non-blocking: try to send or receive without waiting.
// expected: Sends that would block are dropped instead of stalling the loop.
// ---
package main

import "fmt"

func main() {
	queue := make(chan int, 2)
	for i := 1; i <= 4; i++ {
		select {
		case queue <- i:
			fmt.Println("queued", i)
		default:
			fmt.Println("queue full, dropped", i)
		}
	}

	for {
		select {
		case v := <-queue:
			fmt.Println("processing", v)
		default:
			fmt.Println("nothing left to do")
			return
		}
	}
}
