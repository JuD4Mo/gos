// title: Structs
// concept: Structs
// level: beginner
// outcome: success
// summary: Group fields into types, use composite literals and embedding.
// expected: Prints a struct with %+v and accesses a promoted field from an embedded struct.
// ---
package main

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
	Name  string
	Track // embedded: its fields are promoted
}

func main() {
	t := Track{Title: "Low Beam", Seconds: 215}
	t.Position.X = 3
	fmt.Printf("%+v\n", t)

	a := Album{Name: "Experiments", Track: t}
	fmt.Println(a.Title) // promoted from Track

	anon := struct{ Mood string }{"calm"}
	fmt.Println(anon.Mood)
}
