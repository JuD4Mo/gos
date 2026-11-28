// title: Pointers
// concept: Pointers
// level: beginner
// outcome: success
// summary: Addresses, dereferencing, nil pointers and new.
// expected: Changing a value through a pointer changes the original variable.
// ---
package main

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
