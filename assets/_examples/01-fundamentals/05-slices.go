// title: Slices
// concept: Slices
// level: beginner
// outcome: success
// summary: Slices are views over arrays: length, capacity, append and shared backing arrays.
// expected: Watch capacity grow as append reallocates, and see two slices sharing the same memory.
// ---
package main

import "fmt"

func main() {
	var s []int
	for i := 0; i < 6; i++ {
		s = append(s, i)
		fmt.Printf("len=%d cap=%d %v\n", len(s), cap(s), s)
	}

	a := []string{"a", "b", "c", "d"}
	b := a[1:3] // shares a's backing array
	b[0] = "B"
	fmt.Println("a:", a, "b:", b)

	c := make([]string, len(b))
	copy(c, b) // an independent copy
	c[0] = "copy"
	fmt.Println("b:", b, "c:", c)
}
