package golang

import (
	"fmt"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// ImportError lists imports that are not part of the standard library.
type ImportError struct {
	Paths []string
	Lines []int
}

func (e *ImportError) Error() string {
	var b strings.Builder
	for i, p := range e.Paths {
		fmt.Fprintf(&b, "main.go:%d: import %q is not in the standard library\n", e.Lines[i], p)
	}
	b.WriteString("Go's runs programs that use only the Go standard library (external modules are not downloaded).")
	return b.String()
}

// CheckImports parses only the import block of src and returns an
// *ImportError if any import is not in std. A syntax error is NOT
// reported here: the compiler produces a better message for it, so the
// caller should let `go build` run.
func CheckImports(src string, std map[string]bool) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", src, parser.ImportsOnly)
	if err != nil {
		return nil
	}
	ie := &ImportError{}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if !std[path] {
			ie.Paths = append(ie.Paths, path)
			ie.Lines = append(ie.Lines, fset.Position(spec.Pos()).Line)
		}
	}
	if len(ie.Paths) == 0 {
		return nil
	}
	sort.Sort(byLine{ie})
	return ie
}

type byLine struct{ *ImportError }

func (b byLine) Len() int           { return len(b.Paths) }
func (b byLine) Less(i, j int) bool { return b.Lines[i] < b.Lines[j] }
func (b byLine) Swap(i, j int) {
	b.Paths[i], b.Paths[j] = b.Paths[j], b.Paths[i]
	b.Lines[i], b.Lines[j] = b.Lines[j], b.Lines[i]
}
