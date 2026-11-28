package golang

import (
	"errors"
	"go/format"
	"go/scanner"
)

// FormatError describes why source could not be formatted.
type FormatError struct {
	Message string `json:"message"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

// Format returns src formatted exactly like gofmt would. When src has
// syntax errors the original text is untouched and the errors are
// returned instead, so formatting can never lose the user's code.
func Format(src string) (string, []FormatError) {
	out, err := format.Source([]byte(src))
	if err == nil {
		return string(out), nil
	}
	var list scanner.ErrorList
	if errors.As(err, &list) {
		errs := make([]FormatError, 0, len(list))
		for _, e := range list {
			errs = append(errs, FormatError{Message: e.Msg, Line: e.Pos.Line, Column: e.Pos.Column})
		}
		return src, errs
	}
	return src, []FormatError{{Message: err.Error()}}
}
