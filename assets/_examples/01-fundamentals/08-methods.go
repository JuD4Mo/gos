// title: Methods
// concept: Methods
// level: beginner
// outcome: success
// summary: Value receivers versus pointer receivers.
// expected: The value-receiver method works on a copy; the pointer-receiver method changes the original.
// ---
package main

import "fmt"

type Counter struct {
	n int
}

func (c Counter) Value() int { return c.n }

// IncCopy has a value receiver: it modifies a copy.
func (c Counter) IncCopy() { c.n++ }

// Inc has a pointer receiver: it modifies the caller's Counter.
func (c *Counter) Inc() { c.n++ }

func main() {
	var c Counter
	c.IncCopy()
	fmt.Println("after IncCopy:", c.Value())
	c.Inc() // Go takes &c automatically
	c.Inc()
	fmt.Println("after Inc x2:", c.Value())
}
