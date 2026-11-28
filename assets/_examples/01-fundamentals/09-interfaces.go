// title: Interfaces
// concept: Interfaces
// level: intermediate
// outcome: success
// summary: Implicit interface satisfaction, type switches and the Stringer interface.
// expected: Each shape satisfies Shape without declaring it; the type switch inspects the dynamic type.
// ---
package main

import (
	"fmt"
	"math"
)

type Shape interface {
	Area() float64
}

type Circle struct{ R float64 }
type Rect struct{ W, H float64 }

func (c Circle) Area() float64 { return math.Pi * c.R * c.R }
func (r Rect) Area() float64   { return r.W * r.H }
func (r Rect) String() string  { return fmt.Sprintf("Rect(%gx%g)", r.W, r.H) }

func describe(s Shape) {
	switch v := s.(type) {
	case Circle:
		fmt.Printf("circle r=%g area=%.2f\n", v.R, v.Area())
	case fmt.Stringer:
		fmt.Printf("%s area=%.2f\n", v, s.Area())
	default:
		fmt.Println("unknown shape")
	}
}

func main() {
	shapes := []Shape{Circle{1}, Rect{2, 3}}
	for _, s := range shapes {
		describe(s)
	}
	var empty Shape
	fmt.Println("nil interface:", empty == nil)
}
