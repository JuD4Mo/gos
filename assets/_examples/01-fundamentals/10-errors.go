// title: Error handling
// concept: Error handling
// level: intermediate
// outcome: success
// summary: Errors are values: wrapping with %w, errors.Is and errors.As.
// expected: The wrapped error keeps its chain, so errors.Is and errors.As can find the original cause.
// ---
package main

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
