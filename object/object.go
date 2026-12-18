// Package object defines the values the evaluator produces while running a
// program. Every value has a type and a way to be printed.
package object

import "strconv"

// Type names a kind of value. Dscript uses the same names in the source:
// `x: int <- 5` declares a variable of type "int".
type Type string

const (
	INTEGER_TYPE Type = "int"
)

// Object is any value the program can hold or print.
type Object interface {
	Type() Type
	// Inspect is how the value is shown to the user (the REPL prints it).
	Inspect() string
}

// Integer is a whole number. Dscript only has this numeric type for now.
type Integer struct {
	Value int64
}

func (i *Integer) Type() Type      { return INTEGER_TYPE }
func (i *Integer) Inspect() string { return strconv.FormatInt(i.Value, 10) }
