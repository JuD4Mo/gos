// title: Graceful shutdown
// concept: Patterns
// level: advanced
// outcome: success
// summary: Stop accepting work, let in-flight work finish, then exit, triggered by a signal or a context.
// expected: A timer simulates Ctrl+C after 200ms. Workers finish their current job before exiting. In a real service, signal.NotifyContext reacts to SIGINT/SIGTERM.
// ---
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Simulate the user pressing Ctrl+C.
	shutdown, trigger := context.WithCancel(ctx)
	time.AfterFunc(200*time.Millisecond, trigger)

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 1; w <= 2; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				time.Sleep(70 * time.Millisecond)
				fmt.Printf("worker %d finished job %d\n", w, j)
			}
			fmt.Printf("worker %d exiting\n", w)
		}()
	}

	func() {
		defer close(jobs) // stop accepting work
		for j := 1; ; j++ {
			select {
			case <-shutdown.Done():
				fmt.Println("shutdown requested: draining...")
				return
			case jobs <- j:
			}
		}
	}()

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		fmt.Println("clean shutdown")
	case <-time.After(2 * time.Second):
		fmt.Println("forced shutdown")
	}
}
