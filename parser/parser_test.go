package parser

import (
	"testing"

	"dscript/ast"
	"dscript/lexer"
)

// parse runs the parser and fails the test if it recorded any error.
func parse(t *testing.T, input string) *ast.Program {
	t.Helper()
	p := New(lexer.New(input))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	return program
}

func checkParserErrors(t *testing.T, p *Parser) {
	t.Helper()
	errs := p.Errors()
	if len(errs) == 0 {
		return
	}
	t.Errorf("parser has %d errors", len(errs))
	for _, msg := range errs {
		t.Errorf("parser error: %q", msg)
	}
	t.FailNow()
}

func TestDeclarations(t *testing.T) {
	input := "x: int <- 5\ny: int <- 10\nfoobar: int <- 838383"

	program := parse(t, input)
	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements, got %d", len(program.Statements))
	}

	names := []string{"x", "y", "foobar"}
	for i, name := range names {
		stmt := program.Statements[i]

		ds, ok := stmt.(*ast.DeclarationStatement)
		if !ok {
			t.Fatalf("stmt is not *ast.DeclarationStatement, got %T", stmt)
		}
		if ds.Name.Value != name {
			t.Errorf("ds.Name.Value is not %q, got %q", name, ds.Name.Value)
		}
		if ds.Type.Value != "int" {
			t.Errorf("ds.Type.Value is not \"int\", got %q", ds.Type.Value)
		}
		if ds.Value == nil {
			t.Errorf("ds.Value is nil for %q", name)
		}
	}
}

func TestOperatorPrecedence(t *testing.T) {
	// Each row: the input and the tree it must produce, printed with String().
	tests := []struct {
		input    string
		expected string
	}{
		{"1 + 2 * 3", "(1 + (2 * 3))"},   // * binds tighter than +
		{"1 * 2 + 3", "((1 * 2) + 3)"},   // same, the other way around
		{"1 + 2 + 3", "((1 + 2) + 3)"},   // equal precedence: left to right
		{"1 - 2 - 3", "((1 - 2) - 3)"},   // same with minus
		{"8 / 4 * 2", "((8 / 4) * 2)"},   // same level, left to right
		{"(1 + 2) * 3", "((1 + 2) * 3)"}, // parentheses change the grouping
		{"x: int <- 1 + 2 * 3", "x: int <- (1 + (2 * 3))"},
		{"x * y + z", "((x * y) + z)"}, // identifiers behave like numbers
		// A line break inside parentheses, or after an operator, does not end the expression.
		{"(1 +\n2) * 3", "((1 + 2) * 3)"},
		{"1 +\n2", "(1 + 2)"},
	}

	for _, tt := range tests {
		program := parse(t, tt.input)
		got := program.String()
		if got != tt.expected {
			t.Errorf("for %q: expected %q, got %q", tt.input, tt.expected, got)
		}
	}
}

// TestStatementEndings checks that a line break ends a statement.
func TestStatementEndings(t *testing.T) {
	tests := []struct {
		input      string
		statements int
	}{
		{"a: int <- 1\nb: int <- 2\na + b", 3}, // a new line ends a statement
		{"1\n\n2", 2},                          // blank lines are nothing
		{"", 0},                                // empty input is fine
	}

	for _, tt := range tests {
		program := parse(t, tt.input)
		if len(program.Statements) != tt.statements {
			t.Errorf("for %q: expected %d statements, got %d", tt.input, tt.statements, len(program.Statements))
		}
	}
}

// TestParserErrors checks the FIRST error message of each broken input. The
// parser does not recover yet, so one mistake can also produce more errors
// after the first one.
func TestParserErrors(t *testing.T) {
	tests := []struct {
		input string
		msg   string
	}{
		{"x: <- 5", "expected next token to be IDENT, got <- instead"},
		{"x: int 5", "expected next token to be <-, got INT instead"},
		{"x: int <- ", "no prefix parse function for EOF found"},
		{"(1 + 2", "expected next token to be ), got EOF instead"},
		{")", "no prefix parse function for ) found"},
	}

	for _, tt := range tests {
		p := New(lexer.New(tt.input))
		p.ParseProgram()

		errs := p.Errors()
		if len(errs) == 0 {
			t.Errorf("for %q: expected an error, got none", tt.input)
			continue
		}
		if errs[0] != tt.msg {
			t.Errorf("for %q: wrong first message\n  expected: %q\n       got: %q", tt.input, tt.msg, errs[0])
		}
	}
}
