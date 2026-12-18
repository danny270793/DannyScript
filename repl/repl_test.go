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

func TestLinesAreEchoed(t *testing.T) {
	got := runInput("hola\n1 + 2\nexit\n")
	want := ">> hola\n>> 1 + 2\n>> "
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestEmptyLinesAreSkipped(t *testing.T) {
	got := runInput("\n   \nhola\nexit\n")
	want := ">> >> >> hola\n>> "
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestEndOfInputPrintsANewline(t *testing.T) {
	// No `exit`: the input just ends, like Ctrl+D. The loop must stop and
	// leave the cursor on a fresh line.
	got := runInput("hola\n")
	want := ">> hola\n>> \n"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}
