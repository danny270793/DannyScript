package lexer

import (
	"testing"

	"dscript/token"
)

// TestTokenPositions checks that every token knows where it starts.
func TestTokenPositions(t *testing.T) {
	// Line 2 begins with two spaces, so `<-` is at column 3.
	input := "x: int\n  <- 5"

	tests := []struct {
		expectedType   token.Type
		expectedLine   int
		expectedColumn int
	}{
		{token.IDENT, 1, 1},
		{token.COLON, 1, 2},
		{token.IDENT, 1, 4},
		{token.ARROW, 2, 3},
		{token.INT, 2, 6},
		{token.EOF, 2, 7}, // one column after the last character
		{token.EOF, 2, 7}, // asking again must not move it
	}

	l := New(input)
	for i, tt := range tests {
		tok := l.NextToken()
		if tok.Type != tt.expectedType {
			t.Fatalf("tests[%d] - wrong type: expected=%q, got=%q", i, tt.expectedType, tok.Type)
		}
		if tok.Line != tt.expectedLine || tok.Column != tt.expectedColumn {
			t.Errorf("tests[%d] - %q: expected %d:%d, got %d:%d",
				i, tok.Type, tt.expectedLine, tt.expectedColumn, tok.Line, tok.Column)
		}
	}
}

func TestNextToken(t *testing.T) {
	input := "x: int <- 5 + 2\ntotal_2: int <- (x * 10) - 4 / 2\ny = 1 < @ ;"

	tests := []struct {
		expectedType    token.Type
		expectedLiteral string
	}{
		{token.IDENT, "x"},
		{token.COLON, ":"},
		{token.IDENT, "int"},
		{token.ARROW, "<-"},
		{token.INT, "5"},
		{token.PLUS, "+"},
		{token.INT, "2"},

		{token.IDENT, "total_2"},
		{token.COLON, ":"},
		{token.IDENT, "int"},
		{token.ARROW, "<-"},
		{token.LPAREN, "("},
		{token.IDENT, "x"},
		{token.ASTERISK, "*"},
		{token.INT, "10"},
		{token.RPAREN, ")"},
		{token.MINUS, "-"},
		{token.INT, "4"},
		{token.SLASH, "/"},
		{token.INT, "2"},

		{token.IDENT, "y"},
		{token.EQUAL, "="},
		{token.INT, "1"},
		{token.ILLEGAL, "<"}, // a lone `<` is not `<-`
		{token.ILLEGAL, "@"},
		{token.ILLEGAL, ";"}, // there are no semicolons in the language
		{token.EOF, ""},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()
		if tok.Type != tt.expectedType {
			t.Fatalf("tests[%d] - wrong type: expected=%q, got=%q", i, tt.expectedType, tok.Type)
		}
		if tok.Literal != tt.expectedLiteral {
			t.Fatalf("tests[%d] - wrong literal: expected=%q, got=%q", i, tt.expectedLiteral, tok.Literal)
		}
	}
}
