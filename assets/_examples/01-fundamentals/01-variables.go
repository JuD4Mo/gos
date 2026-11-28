// title: Variables
// concept: Variables
// level: beginner
// outcome: success
// summary: Declare variables with var, short declarations and zero values.
// expected: Prints each variable. Unassigned variables hold their type's zero value: 0, "", false.
// ---
package main

import "fmt"

func main() {
	var name string = "Gopher"
	var age int          // zero value: 0
	city := "Manchester" // short declaration infers the type
	var ready bool

	x, y := 3, 4
	x, y = y, x // swap without a temporary

	fmt.Println("name:", name)
	fmt.Println("age:", age)
	fmt.Println("city:", city)
	fmt.Println("ready:", ready)
	fmt.Printf("x=%d y=%d (%T)\n", x, y, x)
}
