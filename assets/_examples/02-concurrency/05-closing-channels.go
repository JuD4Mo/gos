// title: Closing channels
// concept: Channels
// level: intermediate
// outcome: success
// summary: Closing a channel tells receivers no more values will come. Receives on a closed channel return the zero value and ok=false.
// expected: After close, the receiver drains remaining values and then sees ok=false.
// ---
package main

import "fmt"

func main() {
	jobs := make(chan int, 5)
	for i := 1; i <= 3; i++ {
		jobs <- i
	}
	close(jobs) // only the sender should close

	for {
		j, ok := <-jobs
		if !ok {
			fmt.Println("channel closed and drained")
			break
		}
		fmt.Println("job", j)
	}
	v, ok := <-jobs
	fmt.Printf("receive after close: v=%d ok=%v\n", v, ok)
}
