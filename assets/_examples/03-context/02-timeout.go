// title: Context timeout
// concept: Context
// level: intermediate
// outcome: success
// summary: context.WithTimeout cancels automatically after a duration.
// expected: The slow operation is abandoned with context.DeadlineExceeded; the fast one completes.
// ---
package main

import (
	"context"
	"fmt"
	"time"
)

func fetch(ctx context.Context, d time.Duration) (string, error) {
	select {
	case <-time.After(d):
		return fmt.Sprintf("result after %v", d), nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func main() {
	for _, d := range []time.Duration{50 * time.Millisecond, 500 * time.Millisecond} {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		res, err := fetch(ctx, d)
		cancel() // always release the timer
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(res)
	}
}
