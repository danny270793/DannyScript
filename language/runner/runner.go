// Package runner reads a file and runs it.
package runner

import (
	"fmt"
	"io"
	"os"

	"dscript/checker"
	"dscript/diag"
	"dscript/evaluator"
	"dscript/lexer"
	"dscript/parser"
)

// Run executes the program in path and returns the process exit code.
func Run(path string, stdout, stderr io.Writer, stdin io.Reader) int {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	toks, err := lexer.Tokenize(string(src))
	if err != nil {
		report(stderr, path, string(src), err)
		return 1
	}
	prog, err := parser.Parse(toks)
	if err != nil {
		report(stderr, path, string(src), err)
		return 1
	}
	if problems := checker.Check(path, string(src), prog); len(problems) > 0 {
		for _, problem := range problems {
			diag.Print(stderr, path, string(src), problem)
		}
		return 1
	}
	return evaluator.New(path, stdout, stderr, stdin).Run(prog)
}

// report prints a syntax error with its source line when it has a position.
func report(out io.Writer, path, source string, err error) {
	if problem, ok := err.(diag.Error); ok {
		diag.Print(out, path, source, problem)
		return
	}
	fmt.Fprintf(out, "%s: %v\n", path, err)
}
