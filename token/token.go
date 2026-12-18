// Package token defines the smallest pieces the lexer produces.
//
// A token is a labeled piece of source text. For example the line
//
//	x: int <- 5 + 2
//
// becomes: IDENT("x"), COLON, IDENT("int"), ARROW, INT("5"), PLUS, INT("2").
package token

// Type says what kind of token it is. A string (instead of an int) makes
// debugging easier: printing a token shows "PLUS", not "7".
type Type string

// Token is one lexed piece: its kind plus the exact text it came from,
// and where that text starts in the source. Line and Column start at 1.
// The parser uses the position to point at the exact place of an error.
type Token struct {
	Type    Type
	Literal string
	Line    int
	Column  int
}

const (
	// ILLEGAL is a character the language does not know (for example "@").
	ILLEGAL Type = "ILLEGAL"
	// EOF means the input ended. The parser uses it to know where to stop.
	EOF Type = "EOF"

	// Identifiers and literals.
	IDENT Type = "IDENT" // x, total, foo_bar
	INT   Type = "INT"   // 5, 42

	// Operators.
	ARROW    Type = "<-" // assignment: x: int <- 5
	PLUS     Type = "+"
	MINUS    Type = "-"
	ASTERISK Type = "*"
	SLASH    Type = "/"

	// EQUAL is not an operator of the language yet (assignment is `<-`).
	// We keep it as a token so that a mistake like `x: int = 5` says
	// "expected <-, got =" instead of "illegal character".
	EQUAL Type = "="

	// Delimiters.
	// There is no `;` in the language: a statement ends at the end of its
	// line (or at the end of the input). A `;` is an illegal character.
	COLON  Type = ":" // between a name and its type: x: int
	LPAREN Type = "("
	RPAREN Type = ")"

	// Keywords. They cannot be used as variable names.
	MUT Type = "mut" // makes a variable reassignable: y: mut int <- 3
)

// keywords maps reserved words to their token type. Anything else that looks
// like a word is a normal identifier (a variable name or a type name like
// `int`).
var keywords = map[string]Type{
	"mut": MUT,
}

// LookupIdent decides if a word is a keyword or a plain identifier.
func LookupIdent(word string) Type {
	if t, ok := keywords[word]; ok {
		return t
	}
	return IDENT
}
