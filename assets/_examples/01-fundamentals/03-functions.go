// title: Functions
// concept: Functions
// level: beginner
// outcome: success
// summary: Multiple results, variadic parameters, closures and functions as values.
// expected: Shows a function returning two values, a variadic sum and a closure that keeps its own state.
// ---
package main

import (
	"fmt"
	"strings"
)

func divmod(a, b int) (quotient, remainder int) {
	return a / b, a % b
}

func sum(nums ...int) int {
	total := 0
	for _, n := range nums {
		total += n
	}
	return total
}

func counter() func() int {
	n := 0
	return func() int {
		n++
		return n
	}
}

func apply(s []string, f func(string) string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = f(v)
	}
	return out
}

func main() {
	q, r := divmod(17, 5)
	fmt.Println("17 / 5 =", q, "remainder", r)
	fmt.Println("sum:", sum(1, 2, 3, 4))

	next := counter()
	next()
	next()
	fmt.Println("counter:", next())

	fmt.Println(apply([]string{"songs", "of", "go"}, strings.ToUpper))
}
