// title: Context cancellation
// concept: Context
// level: intermediate
// outcome: success
// summary: context.WithCancel lets one goroutine tell others to stop.
// expected: The worker stops shortly after cancel is called and reports context.Canceled.
// ---
package main

import (
	"context"
	"fmt"
	"time"
)

func worker(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			fmt.Println("worker stopping:", ctx.Err())
			return
		case <-time.After(40 * time.Millisecond):
			fmt.Println("working", i)
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go worker(ctx, done)

	time.Sleep(150 * time.Millisecond)
	cancel()
	<-done
	fmt.Println("main: worker finished")
}
