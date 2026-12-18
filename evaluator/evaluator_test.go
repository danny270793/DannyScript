package evaluator

import (
	"errors"
	"testing"

	"dscript/diag"
	"dscript/lexer"
	"dscript/object"
	"dscript/parser"
)

// evalInput parses and runs a whole program in a fresh environment.
func evalInput(t *testing.T, input string) (object.Object, error) {
	t.Helper()
	p := parser.New(lexer.New(input))
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		t.Fatalf("unexpected parse error for %q: %v", input, p.Errors())
	}
	return Eval(program, NewEnvironment())
}

func TestEvalValues(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1 + 2 * 3", "7"},
		{"(1 + 2) * 3", "9"},
		{"10 - 4 / 2", "8"},
		{"-5", "-5"},
		{"3 - -2", "5"},
		{"-(2 + 3)", "-5"},
		{"-2 * 3", "-6"},
		{"x: mut int <- 4\n-x", "-4"},
		{"x: int <- 5\nx", "5"},
		{"x: mut int <- 3\nx <- 6\nx", "6"},
		{"a: int <- 2\nb: int <- a * 3\nb", "6"},
		{"x: mut int <- 1\nx <- x + 1\nx <- x * 10\nx", "20"},
	}

	for _, tt := range tests {
		got, err := evalInput(t, tt.input)
		if err != nil {
			t.Errorf("for %q: unexpected error: %v", tt.input, err)
			continue
		}
		if got == nil {
			t.Errorf("for %q: expected a value, got nothing", tt.input)
			continue
		}
		if got.Inspect() != tt.expected {
			t.Errorf("for %q: expected %s, got %s", tt.input, tt.expected, got.Inspect())
		}
	}
}

// TestEvalErrors checks the message and the exact place of each runtime error.
func TestEvalErrors(t *testing.T) {
	tests := []struct {
		input  string
		msg    string
		line   int
		column int
		length int
	}{
		{"x: int <- 3\nx <- 6", "cannot assign to 'x', it was declared without 'mut'", 2, 1, 1},
		{"y", "undefined variable 'y'", 1, 1, 1},
		{"y <- 1", "undefined variable 'y'", 1, 1, 1},
		{"x: int <- y", "undefined variable 'y'", 1, 11, 1},
		{"x: mut int <- 1\nx <- y", "undefined variable 'y'", 2, 6, 1},
		{"x: int <- 1\nx: int <- 2", "'x' is already declared", 2, 1, 1},
		{"x: float <- 1", "unknown type 'float'", 1, 4, 5},
		{"x: int <- 1 / 0", "division by zero", 1, 13, 1},
		{"x: mut int <- 1\nx <- 2 / 0", "division by zero", 2, 8, 1},
		// Overflow is an error at the operator, never a silently wrapped value.
		{"9223372036854775807 + 1", "integer overflow", 1, 21, 1},
		// -MinInt64 does not fit in an int64; the error points at the minus.
		{"m: int <- 0 - 9223372036854775807 - 1\n-m", "integer overflow", 2, 1, 1},
		{"0 - 9223372036854775807 - 2", "integer overflow", 1, 25, 1},
		{"4611686018427387904 * 2", "integer overflow", 1, 21, 1},
		{"m: int <- 0 - 9223372036854775807 - 1\nm / (0 - 1)", "integer overflow", 2, 3, 1},
	}

	for _, tt := range tests {
		_, err := evalInput(t, tt.input)
		if err == nil {
			t.Errorf("for %q: expected an error, got none", tt.input)
			continue
		}

		var de diag.Error
		if !errors.As(err, &de) {
			t.Errorf("for %q: expected a diag.Error, got %T: %v", tt.input, err, err)
			continue
		}
		if de.Msg != tt.msg {
			t.Errorf("for %q: wrong message\n  expected: %q\n       got: %q", tt.input, tt.msg, de.Msg)
		}
		if de.Line != tt.line || de.Column != tt.column || de.Length != tt.length {
			t.Errorf("for %q: expected line %d, column %d, length %d; got line %d, column %d, length %d",
				tt.input, tt.line, tt.column, tt.length, de.Line, de.Column, de.Length)
		}
	}
}

// TestEnvironmentSurvivesLines checks that variables live across calls to
// Eval, which is how the REPL keeps them between lines.
func TestEnvironmentSurvivesLines(t *testing.T) {
	env := NewEnvironment()

	run := func(input string) (object.Object, error) {
		p := parser.New(lexer.New(input))
		return Eval(p.ParseProgram(), env)
	}

	if _, err := run("x: mut int <- 1"); err != nil {
		t.Fatalf("declaring x: %v", err)
	}
	if _, err := run("x <- 41 + 1"); err != nil {
		t.Fatalf("assigning x: %v", err)
	}
	got, err := run("x")
	if err != nil {
		t.Fatalf("reading x: %v", err)
	}
	if got == nil || got.Inspect() != "42" {
		t.Errorf("expected x to be 42 on the next line, got %v", got)
	}
}

// TestEvalLimitsStillWork checks the values right at the edges of int64: the
// largest and smallest results that DO fit must not be rejected.
func TestEvalLimitsStillWork(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"9223372036854775807 - 1", "9223372036854775806"},
		{"9223372036854775807 + 0", "9223372036854775807"},
		{"0 - 9223372036854775807 - 1", "-9223372036854775808"},
		{"4611686018427387903 * 2", "9223372036854775806"},
		{"9223372036854775807 / 9223372036854775807", "1"},
	}
	for _, tt := range tests {
		got, err := evalInput(t, tt.input)
		if err != nil {
			t.Errorf("for %q: unexpected error: %v", tt.input, err)
			continue
		}
		if got.Inspect() != tt.expected {
			t.Errorf("for %q: expected %s, got %s", tt.input, tt.expected, got.Inspect())
		}
	}
}
