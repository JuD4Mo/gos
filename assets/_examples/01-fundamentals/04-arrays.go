// title: Arrays
// concept: Arrays
// level: beginner
// outcome: success
// summary: Arrays have a fixed length that is part of their type, and they are copied by value.
// expected: Modifying the copy does not change the original array.
// ---
package main

import "fmt"

func main() {
	var notes [4]string
	notes[0] = "do"
	notes[1] = "re"

	primes := [...]int{2, 3, 5, 7, 11}
	fmt.Println(len(notes), notes)
	fmt.Println(len(primes), primes)

	copyOf := primes // arrays are values: this copies all elements
	copyOf[0] = 100
	fmt.Println("original:", primes)
	fmt.Println("copy:    ", copyOf)

	var grid [2][3]int
	grid[1][2] = 9
	fmt.Println(grid)
}
