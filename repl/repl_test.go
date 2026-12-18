package repl

import (
	"bytes"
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

func TestValidInputPrintsTree(t *testing.T) {
	got := runInput("x: int <- 1 + 2 * 3\nexit\n")
	want := "x: int <- (1 + (2 * 3))\n"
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
