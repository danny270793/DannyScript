// Package runner runs a whole Dscript program: the source of a file, read
// at once. It is the non-interactive counterpart of the REPL.
package runner

import (
	"errors"
	"fmt"
	"io"

	"dscript/diag"
	"dscript/evaluator"
	"dscript/lexer"
	"dscript/parser"
)

// Source parses and runs a complete program. name is what error messages
// call the source (usually the file path). It returns false when the program
// could not be parsed or stopped with a runtime error; the error is printed
// to out.
//
// Unlike the REPL, a file prints nothing for its expression statements, the
// same way a Python script does not print every value it computes. Output
// comes only from the program itself.
func Source(name, source string, out io.Writer) bool {
	p := parser.New(lexer.New(source))
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		diag.Print(out, name, source, p.Errors())
		return false
	}

	if _, err := evaluator.Eval(program, evaluator.NewEnvironment()); err != nil {
		var runtimeErr diag.Error
		if errors.As(err, &runtimeErr) {
			diag.Print(out, name, source, []diag.Error{runtimeErr})
		} else {
			fmt.Fprintf(out, "error: %v\n", err)
		}
		return false
	}
	return true
}
