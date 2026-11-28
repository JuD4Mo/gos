// title: Constants
// concept: Constants
// level: beginner
// outcome: success
// summary: Typed and untyped constants, and iota for enumerations.
// expected: Prints the weekday enumeration generated with iota and a high-precision untyped constant.
// ---
package main

import "fmt"

type Weekday int

const (
	Sunday Weekday = iota
	Monday
	Tuesday
	Wednesday
)

func (d Weekday) String() string {
	return [...]string{"Sunday", "Monday", "Tuesday", "Wednesday"}[d]
}

const (
	KiB = 1 << (10 * (iota + 1))
	MiB
	GiB
)

// Untyped constants keep arbitrary precision until they are used.
const Big = 1 << 100

func main() {
	fmt.Println(Monday, int(Monday))
	fmt.Println(Wednesday)
	fmt.Println(KiB, MiB, GiB)
	fmt.Println(Big >> 98) // 4: computed at compile time
}
