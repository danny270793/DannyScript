package repl

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/peterh/liner"
)

// errInterrupted is returned by a reader when the user pressed Ctrl+C.
// It is not a failure: the REPL just drops the current line and asks again.
var errInterrupted = errors.New("interrupted")

// lineReader is "where the lines come from". The REPL loop only needs these
// two things, so it does not care if the lines come from a real terminal
// (with arrow keys and history) or from a pipe or a test.
type lineReader interface {
	// ReadLine shows the prompt and returns the next line, without the "\n".
	// It returns io.EOF when there is no more input (Ctrl+D),
	// and errInterrupted when the user pressed Ctrl+C.
	ReadLine(prompt string) (string, error)

	// AddHistory remembers a line, so the up arrow can bring it back.
	AddHistory(line string)
}

// scannerReader reads plain lines from any io.Reader. It has no editing and
// no history: it is used for pipes (`echo "1 + 2" | dscript`) and for tests.
type scannerReader struct {
	// bufio.Scanner reads the input in chunks and hands it back one line
	// at a time. By default "a token" is one line, with the trailing
	// newline removed.
	scanner *bufio.Scanner
	out     io.Writer

	// showPrompt is true when a person is typing at a prompt (the REPL
	// session is echoed by the terminal). It is false for pipes and files:
	// there the prompt would only be noise, like `python < file.py`.
	showPrompt bool
}

func newScannerReader(in io.Reader, out io.Writer, showPrompt bool) *scannerReader {
	return &scannerReader{scanner: bufio.NewScanner(in), out: out, showPrompt: showPrompt}
}

func (r *scannerReader) ReadLine(prompt string) (string, error) {
	if r.showPrompt {
		// Fprint (no newline) keeps the cursor on the same line, so the user
		// types right after ">> ".
		fmt.Fprint(r.out, prompt)
	}

	// scanner.Scan() BLOCKS until the user presses Enter.
	//   - returns true:  a line was read, get it with scanner.Text().
	//   - returns false: there is nothing more to read (EOF), or a read error.
	if !r.scanner.Scan() {
		if err := r.scanner.Err(); err != nil {
			return "", err
		}
		if r.showPrompt {
			// The prompt was printed WITHOUT a newline. Move to the next line
			// so the shell prompt does not appear glued to it (">> $ ").
			fmt.Fprintln(r.out)
		}
		return "", io.EOF
	}
	return r.scanner.Text(), nil
}

// AddHistory does nothing: without a terminal there is no up arrow.
func (r *scannerReader) AddHistory(string) {}

// linerReader reads from a real terminal using the liner library. liner puts
// the terminal in raw mode while the user types, which is what allows:
//   - up / down arrows to walk through the history,
//   - left / right arrows, Home / End, Ctrl+A / Ctrl+E to edit the line,
//   - Ctrl+C to cancel the line and Ctrl+D to quit.
type linerReader struct {
	state *liner.State
	out   io.Writer
	last  string // the last line added to the history
}

func (r *linerReader) ReadLine(prompt string) (string, error) {
	// liner prints the prompt itself.
	line, err := r.state.Prompt(prompt)
	if errors.Is(err, liner.ErrPromptAborted) {
		return "", errInterrupted
	}
	if errors.Is(err, io.EOF) {
		// Ctrl+D: the cursor is still after the prompt. Move to a new line.
		fmt.Fprintln(r.out)
	}
	return line, err
}

// AddHistory saves the line, unless it is the same as the previous one. That
// way pressing Enter on the same command five times does not mean pressing
// the up arrow five times to get past it.
func (r *linerReader) AddHistory(line string) {
	if line == r.last {
		return
	}
	r.state.AppendHistory(line)
	r.last = line
}
