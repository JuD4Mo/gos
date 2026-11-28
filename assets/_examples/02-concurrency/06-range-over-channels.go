// title: Range over channels
// concept: Channels
// level: beginner
// outcome: success
// summary: for range on a channel receives until the channel is closed.
// expected: The loop ends by itself once the generator closes the channel.
// ---
package main

import "fmt"

func fibonacci(n int) <-chan int {
	ch := make(chan int)
	go func() {
		defer close(ch) // without this, range would block forever
		a, b := 0, 1
		for i := 0; i < n; i++ {
			ch <- a
			a, b = b, a+b
		}
	}()
	return ch
}

func main() {
	for v := range fibonacci(10) {
		fmt.Print(v, " ")
	}
	fmt.Println()
}
