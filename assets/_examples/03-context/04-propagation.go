// title: Context propagation
// concept: Context
// level: advanced
// outcome: success
// summary: Contexts form a tree: cancelling a parent cancels every child, and values flow downward.
// expected: Cancelling the request context stops both the database and cache calls derived from it.
// ---
package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type ctxKey string

func call(ctx context.Context, name string, d time.Duration, wg *sync.WaitGroup) {
	defer wg.Done()
	reqID := ctx.Value(ctxKey("request-id"))
	select {
	case <-time.After(d):
		fmt.Printf("[%v] %s finished\n", reqID, name)
	case <-ctx.Done():
		fmt.Printf("[%v] %s cancelled: %v\n", reqID, name, context.Cause(ctx))
	}
}

func handle(ctx context.Context) {
	var wg sync.WaitGroup
	dbCtx, cancel := context.WithTimeout(ctx, time.Second) // child of ctx
	defer cancel()
	wg.Add(2)
	go call(dbCtx, "database", 500*time.Millisecond, &wg)
	go call(ctx, "cache", 20*time.Millisecond, &wg)
	wg.Wait()
}

func main() {
	root := context.WithValue(context.Background(), ctxKey("request-id"), "req-42")
	ctx, cancel := context.WithCancelCause(root)
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel(fmt.Errorf("client disconnected"))
	}()
	handle(ctx)
}
