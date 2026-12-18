// Command dscript is the entry point of the Dscript interpreter.
package main

import (
	"fmt"
	"os"

	"dscript/repl"
)

func main() {
	// On a real terminal we use the interactive REPL (arrow keys and history)
	// and greet the user. When the input comes from a pipe or a file
	// (`cat file.ds | dscript`), we print only the results, like `python < file.py`.
	if isTerminal(os.Stdin) {
		fmt.Println("Dscript REPL. Escribe 'exit' para salir.")
		repl.StartInteractive(os.Stdout)
	} else {
		repl.Start(os.Stdin, os.Stdout)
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
