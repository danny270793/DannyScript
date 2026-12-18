// Package repl implements the interactive read-eval-print loop.
//
// REPL = Read, Eval, Print, Loop:
//  1. Read:  take a line typed by the user.
//  2. Eval:  run it (not implemented yet, for now we skip this step).
//  3. Print: show the result.
//  4. Loop:  go back to step 1 until the user quits.
package repl

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"dscript/lexer"
	"dscript/parser"
)

// prompt is the text shown before every line the user types.
const prompt = ">> "

// Start reads lines from in until EOF or the "exit" command.
// For now each line is parsed and the tree is printed; evaluation comes in
// later steps.
//
// It takes an io.Reader and an io.Writer instead of using os.Stdin/os.Stdout
// directly. That way main passes the real terminal, and tests can pass
// in-memory buffers (strings.NewReader / bytes.Buffer) without a terminal.
func Start(in io.Reader, out io.Writer) {
	// bufio.Scanner reads the input in chunks and hands it back one line
	// at a time. By default "a token" is one line, with the trailing
	// newline removed.
	scanner := bufio.NewScanner(in)

	// Infinite loop: the only ways out are the two `return`s below.
	for {
		// Print the prompt. We use Fprint (no newline) so the cursor stays
		// on the same line and the user types right after ">> ".
		fmt.Fprint(out, prompt)

		// scanner.Scan() tries to read the next line. It BLOCKS here
		// until the user presses Enter.
		//   - returns true:  a line was read, get it with scanner.Text().
		//   - returns false: there is nothing more to read. That happens when
		//     the input ended (EOF) or when there was a read error.
		//
		// EOF in a terminal is Ctrl+D (Ctrl+Z then Enter on Windows). With
		// piped input (`echo hi | dscript`) it happens when the data runs out.
		if !scanner.Scan() {
			// The prompt ">> " was printed WITHOUT a newline. If we returned
			// now, the shell prompt would appear glued to it (">> $ ").
			// Printing an empty line moves the cursor to the next line.
			fmt.Fprintln(out)

			// Leave Start, which ends the REPL. We return and not `continue`
			// because after EOF every later Scan() would also return false,
			// so looping again would spin forever.
			return
		}

		// Text() is the line just read, without the "\n". TrimSpace also
		// removes spaces and tabs at both ends, and the "\r" that Windows
		// adds to line endings.
		line := strings.TrimSpace(scanner.Text())

		// Empty line (the user only pressed Enter): nothing to do. `continue`
		// jumps to the next iteration, which prints a new prompt.
		if line == "" {
			continue
		}

		// Built-in command to quit. Unlike EOF there is no need to print an
		// empty line: the user pressed Enter, so the cursor is already on a
		// new line.
		if line == "exit" {
			return
		}

		// "Eval" and "Print" steps. For now we parse the line and print the
		// tree; later the evaluator runs it. If parsing failed, we show the
		// errors and skip the printing.
		p := parser.New(lexer.New(line))
		program := p.ParseProgram()
		if len(p.Errors()) != 0 {
			printParserErrors(out, p.Errors())
			continue
		}
		fmt.Fprintln(out, program.String())
	}
}

// printParserErrors shows each parser error on its own line, indented so
// it stands out from the normal output.
func printParserErrors(out io.Writer, errors []string) {
	for _, msg := range errors {
		fmt.Fprintf(out, "\tparser error: %s\n", msg)
	}
}
