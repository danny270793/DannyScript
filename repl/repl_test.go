package repl

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
)

// runInput feeds `input` to the REPL and returns everything it printed.
// This is why Start takes an io.Reader and an io.Writer: no terminal needed.
func runInput(input string) string {
	var out bytes.Buffer
	Start(strings.NewReader(input), &out)
	return out.String()
}

// fakeReader plays the part of a terminal: it gives the loop a fixed list of
// results one by one and records which lines the loop saved in the history.
type fakeReader struct {
	inputs  []readResult
	history []string
}

type readResult struct {
	line string
	err  error
}

func (f *fakeReader) ReadLine(string) (string, error) {
	if len(f.inputs) == 0 {
		return "", io.EOF
	}
	next := f.inputs[0]
	f.inputs = f.inputs[1:]
	return next.line, next.err
}

func (f *fakeReader) AddHistory(line string) {
	f.history = append(f.history, line)
}

// TestHistory checks WHAT gets saved for the up arrow. (The arrows themselves
// belong to the liner library and need a real terminal.)
func TestHistory(t *testing.T) {
	r := &fakeReader{inputs: []readResult{
		{"x: int <- 1", nil},
		{"", nil},            // empty line: not saved
		{"   ", nil},         // only spaces: not saved
		{"", errInterrupted}, // Ctrl+C: not saved, and the loop keeps going
		{"danny vaca", nil},  // a line with an error IS saved, to fix it later
		{"  1 + 2", nil},     // saved exactly as typed
		{"exit", nil},        // not saved
		{"never read", nil},  // exit stops the loop before this one
	}}

	var out bytes.Buffer
	run(r, &out)

	want := []string{"x: int <- 1", "danny vaca", "  1 + 2"}
	if !slices.Equal(r.history, want) {
		t.Errorf("history: expected %q, got %q", want, r.history)
	}
}

// TestVariablesPersistBetweenLines checks that the REPL keeps one environment
// for the whole session, and prints only values, not declarations.
func TestVariablesPersistBetweenLines(t *testing.T) {
	// The two declarations/assignments print nothing; only `x` prints 14.
	// No prompts: the input is not a terminal.
	got := runInput("x: mut int <- 1 + 2 * 3\nx <- x * 2\nx\nexit\n")
	want := "14\n"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestRuntimeErrorIsShownLikeRust(t *testing.T) {
	got := runInput("x: int <- 3\nx <- 6\nexit\n")
	want := "error: cannot assign to 'x', it was declared without 'mut'\n" +
		" --> stdin:1:1\n"
	if !strings.Contains(got, want) {
		t.Errorf("expected output to contain %q, got %q", want, got)
	}
}

func TestErrorIsShownLikeRust(t *testing.T) {
	got := runInput("y: int <- (1 +\nexit\n")

	// The caret goes under column 15, so 14 spaces come before it.
	want := "error: unexpected EOF, expected an expression\n" +
		" --> stdin:1:15\n" +
		"  |\n" +
		"1 | y: int <- (1 +\n" +
		"  | " + strings.Repeat(" ", 14) + "^\n"

	if !strings.Contains(got, want) {
		t.Errorf("error block not found.\nexpected to contain:\n%s\ngot:\n%s", want, got)
	}
}

func TestErrorUnderlinesTheWholeToken(t *testing.T) {
	got := runInput("danny vaca\nexit\n")

	// `vaca` starts at column 7 and has 4 letters.
	want := "1 | danny vaca\n" +
		"  | " + strings.Repeat(" ", 6) + "^^^^\n"

	if !strings.Contains(got, want) {
		t.Errorf("expected output to contain:\n%s\ngot:\n%s", want, got)
	}
}

// TestPipedFilePrintsOnlyResults is the case that looked strange: a file
// piped into the REPL must print the results and nothing else.
func TestPipedFilePrintsOnlyResults(t *testing.T) {
	got := runInput("x: mut int <- 5\nx\nx <- 3\nx\n")
	want := "5\n3\n"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

// TestInteractivePromptsAndEOFNewline checks the terminal-style mode: the
// prompt is shown, and the end of input moves the cursor to a new line.
func TestInteractivePromptsAndEOFNewline(t *testing.T) {
	var out bytes.Buffer
	r := newScannerReader(strings.NewReader("1 + 2\n"), &out, true)
	run(r, &out)
	want := ">> 3\n>> \n"
	if out.String() != want {
		t.Errorf("expected %q, got %q", want, out.String())
	}
}
