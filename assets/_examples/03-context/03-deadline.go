// title: Context deadline
// concept: Context
// level: intermediate
// outcome: success
// summary: context.WithDeadline cancels at an absolute time; ctx.Deadline reports it.
// expected: Each step checks the remaining time and stops once the deadline passes.
// ---
package main

import (
	"context"
	"fmt"
	"time"
)

func main() {
	deadline := time.Now().Add(250 * time.Millisecond)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	if d, ok := ctx.Deadline(); ok {
		fmt.Printf("deadline in ~%dms\n", time.Until(d).Round(10*time.Millisecond).Milliseconds())
	}

	for step := 1; ; step++ {
		select {
		case <-ctx.Done():
			fmt.Println("stopped at step", step, "->", ctx.Err())
			return
		case <-time.After(100 * time.Millisecond):
			fmt.Println("step", step, "complete")
		}
	}
}
