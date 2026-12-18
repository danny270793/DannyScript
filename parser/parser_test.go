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
	for _, e := range errs {
		t.Errorf("parser error: %s", e.Error())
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
		// Unary minus binds tighter than any binary operator.
		{"-2 * 3", "((-2) * 3)"},
		{"-(2 + 3)", "(-(2 + 3))"},
		{"1 - -2", "(1 - (-2))"},
		{"- -3", "(-(-3))"},
		{"-x + y", "((-x) + y)"},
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
		{"1\n-2", 2},                           // a line starting with - is a new statement
		{"", 0},                                // empty input is fine
	}

	for _, tt := range tests {
		program := parse(t, tt.input)
		if len(program.Statements) != tt.statements {
			t.Errorf("for %q: expected %d statements, got %d", tt.input, tt.statements, len(program.Statements))
		}
	}
}

// TestParserErrors checks the message AND the exact place of each error.
// Every input must produce exactly one error: after the first mistake the
// parser skips the rest of the statement instead of reporting nonsense.
func TestParserErrors(t *testing.T) {
	tests := []struct {
		input  string
		msg    string
		line   int
		column int
		length int
	}{
		// Pieces of a declaration that are missing or wrong.
		{"x: <- 5", "expected next token to be IDENT, got <- instead", 1, 4, 2},
		{"x: int 5", "expected next token to be <-, got INT(5) instead", 1, 8, 1},
		{"x: int = 5", "expected next token to be <-, got = instead", 1, 8, 1},
		{"x: int <- ", "unexpected EOF, expected an expression", 1, 11, 0},
		{"x: int <- ;", "illegal character ';'", 1, 11, 1},
		{"x: int <- 1;", "illegal character ';'", 1, 12, 1},
		{"x: int <- 1 y: int <- 2", "unexpected IDENT(y) after expression, expected a new line", 1, 13, 1},
		// Errors on the second line must say line 2.
		{"x: int <- 1\ny: <- 2", "expected next token to be IDENT, got <- instead", 2, 4, 2},

		// Plain expressions.
		{"(1 + 2", "expected next token to be ), got EOF instead", 1, 7, 0},
		{")", "unexpected ), expected an expression", 1, 1, 1},
		{"-", "unexpected EOF, expected an expression", 1, 2, 0},
		{"(4^2)", "expected next token to be ), got ILLEGAL(^) instead", 1, 3, 1},
		{"1 + 2 ^ 3", "illegal character '^'", 1, 7, 1},
		// Two expressions side by side used to be accepted silently.
		{"danny vaca", "unexpected IDENT(vaca) after expression, expected a new line", 1, 7, 4},
		{"34-3k/4*(4^2-3)-5", "unexpected IDENT(k) after expression, expected a new line", 1, 5, 1},
		// An operator at the start of a line is not a continuation.
		{"1\n+ 2", "unexpected +, expected an expression", 2, 1, 1},
	}

	for _, tt := range tests {
		p := New(lexer.New(tt.input))
		p.ParseProgram()

		errs := p.Errors()
		if len(errs) != 1 {
			t.Errorf("for %q: expected exactly 1 error, got %d: %v", tt.input, len(errs), errs)
			continue
		}

		e := errs[0]
		if e.Msg != tt.msg {
			t.Errorf("for %q: wrong message\n  expected: %q\n       got: %q", tt.input, tt.msg, e.Msg)
		}
		if e.Line != tt.line || e.Column != tt.column || e.Length != tt.length {
			t.Errorf("for %q: expected line %d, column %d, length %d; got line %d, column %d, length %d",
				tt.input, tt.line, tt.column, tt.length, e.Line, e.Column, e.Length)
		}
	}
}

// TestErrorRecovery checks that a bad statement does not hide the good ones
// that come after it.
func TestErrorRecovery(t *testing.T) {
	p := New(lexer.New("x: <- 5\ny: int <- 2\nz: int <- ;\ny * 3"))
	program := p.ParseProgram()

	// Two bad statements: `x: <- 5` and `z: int <- ;`. Each reports once.
	if len(p.Errors()) != 2 {
		t.Fatalf("expected 2 errors, got %d: %v", len(p.Errors()), p.Errors())
	}

	// The two good ones are still in the program.
	want := []string{"y: int <- 2", "(y * 3)"}
	if len(program.Statements) != len(want) {
		t.Fatalf("expected %d statements, got %d: %q", len(want), len(program.Statements), program.String())
	}
	for i, s := range program.Statements {
		if s.String() != want[i] {
			t.Errorf("statement %d: expected %q, got %q", i, want[i], s.String())
		}
	}
}
