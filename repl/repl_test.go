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

func TestParserErrorsArePrinted(t *testing.T) {
	got := runInput("(1 + 2\nexit\n")
	want := "\tparser error: expected next token to be ), got EOF instead\n"
	if !strings.Contains(got, want) {
		t.Errorf("expected output to contain %q, got %q", want, got)
	}
}
