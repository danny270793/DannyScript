// Command dscript is the entry point of the Dscript interpreter.
package main

import (
	"fmt"
	"os"

	"dscript/repl"
	"dscript/runner"
)

func main() {
	// `dscript file.ds` runs the file and prints only what the program prints.
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: dscript [file.ds]")
		os.Exit(2)
	}
	if len(os.Args) == 2 {
		runFile(os.Args[1])
		return
	}

	// On a real terminal we use the interactive REPL (arrow keys and history)
	// and greet the user. When the input comes from a pipe (`cat file.ds | dscript`),
	// we print only the results, like `python < file.py`.
	if isTerminal(os.Stdin) {
		fmt.Println("Dscript REPL. Escribe 'exit' para salir.")
		repl.StartInteractive(os.Stdout)
	} else {
		repl.Start(os.Stdin, os.Stdout)
	}
}

// runFile reads the whole file and runs it. A failure exits with status 1, so
// scripts and CI can tell that the program did not succeed.
func runFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot read %s: %v\n", path, err)
		os.Exit(1)
	}
	if !runner.Source(path, string(data), os.Stdout) {
		os.Exit(1)
	}
}

// isTerminal reports whether f is a terminal and not a pipe or a regular
// file. A terminal is a "character device" for the operating system.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
