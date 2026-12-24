package runner

import (
	"encoding/json"
	"io"

	"dscript/ast"
	"dscript/checker"
	"dscript/diag"
	"dscript/lexer"
	"dscript/parser"
)

// Check reads the source without running it and returns the problems it
// finds. path is the file the source belongs to, used to find its modules.
// The parser stops at the first syntax error; once the syntax is right, the
// checker reports everything it finds.
func Check(path, source string) []diag.Error {
	toks, err := lexer.Tokenize(source)
	var prog *ast.Block
	if err == nil {
		prog, err = parser.Parse(toks)
	}
	if err == nil {
		return checker.Check(path, source, prog)
	}
	if problem, ok := err.(diag.Error); ok {
		return []diag.Error{problem}
	}
	return []diag.Error{{Line: 1, Column: 1, Length: 1, Msg: err.Error()}}
}

// problem is the JSON shape an editor reads. Line and column start at 1.
type problem struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Length  int    `json:"length"`
	Message string `json:"message"`
	Help    string `json:"help,omitempty"`
}

// CheckJSON reads a whole source from in and writes the problems found as a
// JSON array to out. It exits 0 whether or not there are problems, because
// the array carries them; any other exit code means the check itself failed.
func CheckJSON(path string, in io.Reader, out io.Writer) int {
	source, err := io.ReadAll(in)
	if err != nil {
		return 2
	}
	found := []problem{}
	for _, e := range Check(path, string(source)) {
		found = append(found, problem{Line: e.Line, Column: e.Column, Length: max(e.Length, 1), Message: e.Msg, Help: e.Help})
	}
	if err := json.NewEncoder(out).Encode(found); err != nil {
		return 2
	}
	return 0
}
