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

func TestTokensArePrinted(t *testing.T) {
	got := runInput("x: int <- 5\nexit\n")

	// One token per line, each with its position (columns start at 1).
	want := "{Type:IDENT Literal:x Line:1 Column:1}\n" +
		"{Type:: Literal:: Line:1 Column:2}\n" +
		"{Type:IDENT Literal:int Line:1 Column:4}\n" +
		"{Type:<- Literal:<- Line:1 Column:8}\n" +
		"{Type:INT Literal:5 Line:1 Column:11}\n"

	if !strings.Contains(got, want) {
		t.Errorf("expected output to contain:\n%s\ngot:\n%s", want, got)
	}
}
