// title: Maps
// concept: Maps
// level: beginner
// outcome: success
// summary: Create, read, update and delete map entries; the comma-ok idiom.
// expected: Map iteration order is randomised, so the order of the range loop may change between runs.
// ---
package main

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
