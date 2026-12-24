// Package diag holds the error type shared by every stage of the language,
// and prints errors with the source line and marks under the problem.
package diag

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Error is one problem in the source. Line and Column start at 1. Length is
// how many characters to underline. Help, if set, says how to fix it.
type Error struct {
	Kind   string // "error" when empty
	Msg    string
	Line   int
	Column int
	Length int
	Help   string
}

func (e Error) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Msg)
}

// Print shows an error in the style of the Rust compiler:
//
//	error: expected a value, but found end of line
//	 --> main.ds:1:27
//	  |
//	1 | define x as integer by set
//	  |                           ^
func Print(out io.Writer, fileName, source string, e Error) {
	lines := strings.Split(source, "\n")
	text := ""
	if e.Line >= 1 && e.Line <= len(lines) {
		text = strings.TrimRight(lines[e.Line-1], "\r")
	}
	number := strconv.Itoa(e.Line)
	pad := strings.Repeat(" ", len(number))
	kind := e.Kind
	if kind == "" {
		kind = "error"
	}

	fmt.Fprintf(out, "%s: %s\n", kind, e.Msg)
	fmt.Fprintf(out, "%s--> %s:%d:%d\n", pad, fileName, e.Line, e.Column)
	fmt.Fprintf(out, "%s |\n", pad)
	fmt.Fprintf(out, "%s | %s\n", number, text)
	fmt.Fprintf(out, "%s | %s%s\n", pad, strings.Repeat(" ", max(e.Column-1, 0)), strings.Repeat("^", max(e.Length, 1)))
	if e.Help != "" {
		fmt.Fprintf(out, "%s |\n", pad)
		fmt.Fprintf(out, "%s = help: %s\n", pad, e.Help)
	}
}
