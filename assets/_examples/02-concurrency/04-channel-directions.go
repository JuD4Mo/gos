// title: Channel directions
// concept: Channels
// level: intermediate
// outcome: success
// summary: Send-only (chan<-) and receive-only (<-chan) types make intent explicit and are checked by the compiler.
// expected: The producer can only send and the consumer can only receive; misuse is a compile error.
// ---
package main

import "fmt"

func produce(out chan<- int) {
	for i := 0; i < 3; i++ {
		out <- i * i
	}
	close(out)
	// v := <-out // compile error: receive from send-only channel
}

func consume(in <-chan int, done chan<- bool) {
	for v := range in {
		fmt.Println("consumed", v)
	}
	done <- true
}

func main() {
	ch := make(chan int)
	done := make(chan bool)
	go produce(ch)
	go consume(ch, done)
	<-done
}
