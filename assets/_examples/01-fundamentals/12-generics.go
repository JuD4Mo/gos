// title: Generics
// concept: Generics
// level: intermediate
// outcome: success
// summary: Type parameters, constraints and a generic data structure.
// expected: The same Map and Stack code works for several element types, checked at compile time.
// ---
package main

import (
	"cmp"
	"fmt"
)

func Map[T, U any](s []T, f func(T) U) []U {
	out := make([]U, 0, len(s))
	for _, v := range s {
		out = append(out, f(v))
	}
	return out
}

func Max[T cmp.Ordered](a, b T) T {
	if a > b {
		return a
	}
	return b
}

type Stack[T any] struct {
	items []T
}

func (s *Stack[T]) Push(v T) { s.items = append(s.items, v) }

func (s *Stack[T]) Pop() (T, bool) {
	var zero T
	if len(s.items) == 0 {
		return zero, false
	}
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v, true
}

func main() {
	lengths := Map([]string{"go", "gopher", "goroutine"}, func(s string) int { return len(s) })
	fmt.Println(lengths)
	fmt.Println(Max(3, 7), Max("apple", "banana"))

	var st Stack[string]
	st.Push("first")
	st.Push("second")
	v, _ := st.Pop()
	fmt.Println("popped:", v)
}
