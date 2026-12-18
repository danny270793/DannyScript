// Package diag holds the error type shared by every stage of the language:
// the parser reports syntax errors with it, and the evaluator reports
// runtime errors with it. The REPL then prints them all the same way.
package diag

import "fmt"

// Error is one problem found in the source code, with the place where it is.
// Line and Column start at 1. Length is how many characters of the source
// belong to the offending token, so the caller can underline them.
type Error struct {
	Msg    string
	Line   int
	Column int
	Length int
}

// Error makes Error usable as a normal Go error.
func (e Error) Error() string {
	return fmt.Sprintf("%s (line: %d, column: %d)", e.Msg, e.Line, e.Column)
}
