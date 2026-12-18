// Package repl implements the interactive read-eval-print loop.
//
// REPL = Read, Eval, Print, Loop:
//  1. Read:  take a line typed by the user.
//  2. Eval:  parse it and run it with the evaluator.
//  3. Print: show the result.
//  4. Loop:  go back to step 1 until the user quits.
package repl

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/peterh/liner"

	"dscript/diag"
	"dscript/evaluator"
	"dscript/lexer"
	"dscript/parser"
)

// prompt is the text shown before every line the user types.
const prompt = ">> "

// fileName is what error messages call the source. Later, when Dscript can
// run files, the real file name goes here instead.
const fileName = "stdin"

// Start runs the REPL reading plain lines from `in`, with no line editing and
// no history. Use it for pipes and tests; for a real terminal use
// StartInteractive.
//
// It takes an io.Reader and an io.Writer instead of using os.Stdin/os.Stdout
// directly. That way tests can pass in-memory buffers (strings.NewReader /
// bytes.Buffer) without a terminal.
func Start(in io.Reader, out io.Writer) {
	run(newScannerReader(in, out), out)
}

// StartInteractive runs the REPL on a real terminal. The up arrow brings back
// the previous lines, the down arrow goes forward again, and the left and
// right arrows let you edit the line. The history lives only while the REPL
// is running.
func StartInteractive(out io.Writer) {
	state := liner.NewLiner()
	// Close puts the terminal back in its normal mode. If we forgot it, the
	// user's shell would be left without echo after leaving the REPL.
	defer state.Close()

	// With this, Ctrl+C returns ErrPromptAborted instead of killing the
	// program, so we can just cancel the current line.
	state.SetCtrlCAborts(true)

	run(&linerReader{state: state}, out)
}

// run is the loop itself. It does not know where the lines come from: that
// is the lineReader's job.
func run(r lineReader, out io.Writer) {
	// The environment lives as long as the session, so a variable declared on
	// one line can be used on the next one.
	env := evaluator.NewEnvironment()

	// Infinite loop: the only ways out are the `return`s below.
	for {
		// Text is the line just read, without the "\n".
		// We keep it as `source` exactly as typed, because error columns
		// count from the first character the user wrote (spaces included).
		source, err := r.ReadLine(prompt)

		// Ctrl+C: forget the line being typed and show a new prompt.
		if errors.Is(err, errInterrupted) {
			continue
		}

		// Any other error means there is nothing more to read. The usual one
		// is io.EOF, which in a terminal is Ctrl+D (Ctrl+Z then Enter on
		// Windows) and with piped input happens when the data runs out.
		if err != nil {
			// The prompt ">> " was printed WITHOUT a newline. If we returned
			// now, the shell prompt would appear glued to it (">> $ ").
			// Printing an empty line moves the cursor to the next line.
			fmt.Fprintln(out)

			// Leave run, which ends the REPL. We return and not `continue`
			// because after EOF every later read would fail too, so looping
			// again would spin forever.
			return
		}

		// TrimSpace removes spaces and tabs at both ends, and the "\r" that
		// Windows adds to line endings. We only use it to look at the line,
		// never to parse it.
		line := strings.TrimSpace(source)

		// Empty line (the user only pressed Enter): nothing to do. `continue`
		// jumps to the next iteration, which prints a new prompt.
		if line == "" {
			continue
		}

		// Built-in command to quit. Unlike EOF there is no need to print an
		// empty line: the user pressed Enter, so the cursor is already on a
		// new line. It is not saved in the history.
		if line == "exit" {
			return
		}

		// Save it so the up arrow can bring it back. Lines with errors are
		// saved too: the most common reason to press up is to fix a typo.
		r.AddHistory(source)

		// Read (the parser), Eval and Print. A syntax error or a runtime
		// error is shown with the same format; the program is not run if
		// the parser failed.
		p := parser.New(lexer.New(source))
		program := p.ParseProgram()
		if len(p.Errors()) != 0 {
			printErrors(out, source, p.Errors())
			continue
		}

		result, err := evaluator.Eval(program, env)
		if err != nil {
			var runtimeErr diag.Error
			if errors.As(err, &runtimeErr) {
				printErrors(out, source, []diag.Error{runtimeErr})
			} else {
				fmt.Fprintf(out, "error: %v\n", err)
			}
			continue
		}

		// Declarations and assignments have no value, so nothing is printed.
		if result != nil {
			fmt.Fprintln(out, result.Inspect())
		}
	}
}

// printErrors shows every error in the style of the Rust compiler: a
// header with the message, where it happened, and the source line with
// marks under the bad token.
//
//	error: unexpected EOF, expected an expression
//	 --> stdin:1:15
//	  |
//	1 | y: int <- (1 +
//	  |               ^
//
// The source line is printed again (even though the user just typed it) so
// the marks never depend on the width of the prompt, and so the same code
// can be used later for files, where the line is not on the screen.
func printErrors(out io.Writer, source string, errs []diag.Error) {
	lines := strings.Split(source, "\n")

	for _, e := range errs {
		// The line the error is on. It can be missing, for example an EOF
		// right after a final newline; then we show an empty line.
		text := ""
		if e.Line >= 1 && e.Line <= len(lines) {
			text = lines[e.Line-1]
		}

		// Every line of the block is indented by the width of the line
		// number, so the `|` signs form one straight column.
		lineNumber := strconv.Itoa(e.Line)
		pad := strings.Repeat(" ", len(lineNumber))

		fmt.Fprintf(out, "error: %s\n", e.Msg)
		fmt.Fprintf(out, "%s--> %s:%d:%d\n", pad, fileName, e.Line, e.Column)
		fmt.Fprintf(out, "%s |\n", pad)
		fmt.Fprintf(out, "%s | %s\n", lineNumber, text)
		fmt.Fprintf(out, "%s | %s\n", pad, marks(text, e))
		fmt.Fprintln(out) // a blank line separates one error from the next
	}
}

// marks builds the line with the ^ under the bad token: spaces up to its
// column, then one ^ per character of the token.
func marks(text string, e diag.Error) string {
	var b strings.Builder

	// One space for every character before the bad token. A tab stays a tab,
	// so the marks line up even if the user indented with tabs.
	for i := 0; i < e.Column-1; i++ {
		if i < len(text) && text[i] == '\t' {
			b.WriteByte('\t')
		} else {
			b.WriteByte(' ')
		}
	}

	// EOF has length 0, but we still want to see a mark, so we draw at least one.
	b.WriteString(strings.Repeat("^", max(e.Length, 1)))

	return b.String()
}
