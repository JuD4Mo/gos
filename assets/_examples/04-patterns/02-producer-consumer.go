// title: Producer-consumer
// concept: Patterns
// level: beginner
// outcome: success
// summary: A producer and a consumer decoupled by a buffered channel.
// expected: The buffer lets the producer run ahead of the slower consumer by up to three items.
// ---
package main

import (
	"fmt"
	"time"
)

func producer(out chan<- int) {
	defer close(out)
	for i := 1; i <= 6; i++ {
		fmt.Println("produced", i)
		out <- i
	}
}

func consumer(in <-chan int, done chan<- struct{}) {
	defer close(done)
	for v := range in {
		time.Sleep(40 * time.Millisecond) // slower than the producer
		fmt.Println("        consumed", v)
	}
}

func main() {
	ch := make(chan int, 3)
	done := make(chan struct{})
	go producer(ch)
	go consumer(ch, done)
	<-done
}
