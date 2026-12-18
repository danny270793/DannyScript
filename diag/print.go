package diag

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Print shows every error in the style of the Rust compiler: a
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
func Print(out io.Writer, fileName, source string, errs []Error) {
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
func marks(text string, e Error) string {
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
