package parser

import (
	"testing"

	"dscript/ast"
	"dscript/lexer"
)

// TestMutableDeclarationsAndAssignments checks the `mut` flag and the `<-`
// assignment statement, which are separate statement kinds in the tree.
func TestMutableDeclarationsAndAssignments(t *testing.T) {
	program := parse(t, "x: mut int <- 1\ny: int <- 2\nx <- 2 + 3")
	if len(program.Statements) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(program.Statements))
	}

	first, ok := program.Statements[0].(*ast.DeclarationStatement)
	if !ok || !first.Mutable {
		t.Errorf("first statement should be a mutable declaration, got %T %+v", program.Statements[0], program.Statements[0])
	}

	second, ok := program.Statements[1].(*ast.DeclarationStatement)
	if !ok || second.Mutable {
		t.Errorf("second statement should be a constant declaration, got %T", program.Statements[1])
	}

	assign, ok := program.Statements[2].(*ast.AssignStatement)
	if !ok {
		t.Fatalf("third statement should be an *ast.AssignStatement, got %T", program.Statements[2])
	}
	if assign.Name.Value != "x" {
		t.Errorf("assignment target: expected x, got %q", assign.Name.Value)
	}
	if got := assign.String(); got != "x <- (2 + 3)" {
		t.Errorf("assignment String: expected %q, got %q", "x <- (2 + 3)", got)
	}
}

// TestMutErrors checks that `mut` is reserved and that its position is required.
func TestMutErrors(t *testing.T) {
	tests := []struct {
		input  string
		msg    string
		line   int
		column int
		length int
	}{
		{"mut: int <- 1", "unexpected mut, expected an expression", 1, 1, 3},
		{"x: mut <- 1", "expected next token to be IDENT, got <- instead", 1, 8, 2},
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
		if e.Msg != tt.msg || e.Line != tt.line || e.Column != tt.column || e.Length != tt.length {
			t.Errorf("for %q: got %q at %d:%d (length %d), want %q at %d:%d (length %d)",
				tt.input, e.Msg, e.Line, e.Column, e.Length, tt.msg, tt.line, tt.column, tt.length)
		}
	}
}
