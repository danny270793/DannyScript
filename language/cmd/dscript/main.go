// Command dscript runs a DannyScript file, or checks one for errors.
//
//	dscript file.ds    run a file
//	dscript check path read the source of path from standard input and
//	                   print its problems as JSON, for editors
package main

import (
	"fmt"
	"os"

	"dscript/runner"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "check" {
		path := "stdin.ds"
		if len(os.Args) > 2 {
			path = os.Args[2]
		}
		os.Exit(runner.CheckJSON(path, os.Stdin, os.Stdout))
	}
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: dscript file.ds | dscript check [file.ds]")
		os.Exit(2)
	}
	os.Exit(runner.Run(os.Args[1], os.Stdout, os.Stderr, os.Stdin))
}
