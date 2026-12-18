// Command dscript is the entry point of the Dscript interpreter.
package main

import (
	"fmt"
	"os"

	"dscript/repl"
)

func main() {
	fmt.Println("Dscript REPL. Escribe 'exit' para salir.")
	repl.Start(os.Stdin, os.Stdout)
}
