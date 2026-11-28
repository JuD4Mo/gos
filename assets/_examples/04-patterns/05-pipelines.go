// title: Pipelines
// concept: Patterns
// level: intermediate
// outcome: success
// summary: Chain stages connected by channels; each stage is a goroutine.
// expected: Numbers flow through generate -> square -> filter and come out in order.
// ---
package main

import "fmt"

func generate(nums ...int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for _, n := range nums {
			out <- n
		}
	}()
	return out
}

func square(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for n := range in {
			out <- n * n
		}
	}()
	return out
}

func filter(in <-chan int, keep func(int) bool) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for n := range in {
			if keep(n) {
				out <- n
			}
		}
	}()
	return out
}

func main() {
	even := func(n int) bool { return n%2 == 0 }
	for v := range filter(square(generate(1, 2, 3, 4, 5, 6)), even) {
		fmt.Println(v)
	}
}
