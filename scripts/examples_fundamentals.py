EXAMPLES = {}

EXAMPLES["01-fundamentals/01-variables.go"] = ("Variables", "Variables", "beginner", "success",
"Declare variables with var, short declarations and zero values.",
"Prints each variable. Unassigned variables hold their type's zero value: 0, \"\", false.",
'''package main

import "fmt"

func main() {
	var name string = "Gopher"
	var age int // zero value: 0
	city := "Manchester" // short declaration infers the type
	var ready bool

	x, y := 3, 4
	x, y = y, x // swap without a temporary

	fmt.Println("name:", name)
	fmt.Println("age:", age)
	fmt.Println("city:", city)
	fmt.Println("ready:", ready)
	fmt.Printf("x=%d y=%d (%T)\\n", x, y, x)
}
''')

EXAMPLES["01-fundamentals/02-constants.go"] = ("Constants", "Constants", "beginner", "success",
"Typed and untyped constants, and iota for enumerations.",
"Prints the weekday enumeration generated with iota and a high-precision untyped constant.",
'''package main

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
''')

EXAMPLES["01-fundamentals/03-functions.go"] = ("Functions", "Functions", "beginner", "success",
"Multiple results, variadic parameters, closures and functions as values.",
"Shows a function returning two values, a variadic sum and a closure that keeps its own state.",
'''package main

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
''')

EXAMPLES["01-fundamentals/04-arrays.go"] = ("Arrays", "Arrays", "beginner", "success",
"Arrays have a fixed length that is part of their type, and they are copied by value.",
"Modifying the copy does not change the original array.",
'''package main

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
''')

EXAMPLES["01-fundamentals/05-slices.go"] = ("Slices", "Slices", "beginner", "success",
"Slices are views over arrays: length, capacity, append and shared backing arrays.",
"Watch capacity grow as append reallocates, and see two slices sharing the same memory.",
'''package main

import "fmt"

func main() {
	var s []int
	for i := 0; i < 6; i++ {
		s = append(s, i)
		fmt.Printf("len=%d cap=%d %v\\n", len(s), cap(s), s)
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
''')

EXAMPLES["01-fundamentals/06-maps.go"] = ("Maps", "Maps", "beginner", "success",
"Create, read, update and delete map entries; the comma-ok idiom.",
"Map iteration order is randomised, so the order of the range loop may change between runs.",
'''package main

import (
	"fmt"
	"sort"
)

func main() {
	albums := map[string]int{
		"Songs of Her's":      2017,
		"Invitation to Her's": 2018,
	}
	albums["Gopher Tapes"] = 2024

	if year, ok := albums["Songs of Her's"]; ok {
		fmt.Println("found:", year)
	}
	if _, ok := albums["missing"]; !ok {
		fmt.Println("missing key -> zero value and ok=false")
	}

	delete(albums, "Gopher Tapes")
	fmt.Println("entries:", len(albums))

	keys := make([]string, 0, len(albums))
	for k := range albums {
		keys = append(keys, k)
	}
	sort.Strings(keys) // sort for a deterministic order
	for _, k := range keys {
		fmt.Println(k, albums[k])
	}
}
''')

EXAMPLES["01-fundamentals/07-structs.go"] = ("Structs", "Structs", "beginner", "success",
"Group fields into types, use composite literals and embedding.",
"Prints a struct with %+v and accesses a promoted field from an embedded struct.",
'''package main

import "fmt"

type Point struct {
	X, Y int
}

type Track struct {
	Title    string
	Seconds  int
	Position Point
}

type Album struct {
	Name string
	Track // embedded: its fields are promoted
}

func main() {
	t := Track{Title: "Low Beam", Seconds: 215}
	t.Position.X = 3
	fmt.Printf("%+v\\n", t)

	a := Album{Name: "Experiments", Track: t}
	fmt.Println(a.Title) // promoted from Track

	anon := struct{ Mood string }{"calm"}
	fmt.Println(anon.Mood)
}
''')

EXAMPLES["01-fundamentals/08-methods.go"] = ("Methods", "Methods", "beginner", "success",
"Value receivers versus pointer receivers.",
"The value-receiver method works on a copy; the pointer-receiver method changes the original.",
'''package main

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
''')

EXAMPLES["01-fundamentals/09-interfaces.go"] = ("Interfaces", "Interfaces", "intermediate", "success",
"Implicit interface satisfaction, type switches and the Stringer interface.",
"Each shape satisfies Shape without declaring it; the type switch inspects the dynamic type.",
'''package main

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
		fmt.Printf("circle r=%g area=%.2f\\n", v.R, v.Area())
	case fmt.Stringer:
		fmt.Printf("%s area=%.2f\\n", v, s.Area())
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
''')

EXAMPLES["01-fundamentals/10-errors.go"] = ("Error handling", "Error handling", "intermediate", "success",
"Errors are values: wrapping with %w, errors.Is and errors.As.",
"The wrapped error keeps its chain, so errors.Is and errors.As can find the original cause.",
'''package main

import (
	"errors"
	"fmt"
	"strconv"
)

var ErrNotFound = errors.New("not found")

type ParseError struct {
	Input string
}

func (e *ParseError) Error() string { return "cannot parse " + strconv.Quote(e.Input) }

func find(id int) error {
	if id > 10 {
		return fmt.Errorf("find %d: %w", id, ErrNotFound)
	}
	return nil
}

func parse(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("parse: %w", &ParseError{Input: s})
	}
	return n, nil
}

func main() {
	err := find(42)
	fmt.Println(err)
	fmt.Println("is ErrNotFound:", errors.Is(err, ErrNotFound))

	_, err = parse("four")
	var pe *ParseError
	if errors.As(err, &pe) {
		fmt.Println("bad input was:", pe.Input)
	}
}
''')

EXAMPLES["01-fundamentals/11-pointers.go"] = ("Pointers", "Pointers", "beginner", "success",
"Addresses, dereferencing, nil pointers and new.",
"Changing a value through a pointer changes the original variable.",
'''package main

import "fmt"

func double(n *int) {
	*n *= 2
}

type Node struct {
	Value int
	Next  *Node
}

func main() {
	x := 21
	p := &x
	double(p)
	fmt.Println("x =", x, "*p =", *p)

	q := new(int) // pointer to a zeroed int
	fmt.Println("*q =", *q)

	list := &Node{1, &Node{2, &Node{3, nil}}}
	for n := list; n != nil; n = n.Next {
		fmt.Print(n.Value, " ")
	}
	fmt.Println()

	var nilPtr *Node
	fmt.Println("nil pointer:", nilPtr == nil)
}
''')

EXAMPLES["01-fundamentals/12-generics.go"] = ("Generics", "Generics", "intermediate", "success",
"Type parameters, constraints and a generic data structure.",
"The same Map and Stack code works for several element types, checked at compile time.",
'''package main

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
''')
