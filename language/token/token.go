// Package token defines the pieces the lexer produces.
package token

// Type says what kind of token it is. Keywords use their own word as the
// type, so a keyword token prints as, for example, "define".
type Type string

// Token is one lexed piece of source text and where it starts.
type Token struct {
	Type    Type
	Literal string
	Line    int
	Column  int
	// Parts is only set on STRING tokens: the text with its $name and
	// ${expression} pieces, in order.
	Parts []StringPart
}

// StringPart is a piece of a string literal. Plain text has IsExpr false.
// For $name and ${expression}, IsExpr is true and Expr holds the source of
// the expression to evaluate.
type StringPart struct {
	Text   string
	Expr   string
	IsExpr bool
}

const (
	ILLEGAL Type = "ILLEGAL"
	EOF     Type = "EOF"
	NEWLINE Type = "NEWLINE"
	INDENT  Type = "INDENT"
	DEDENT  Type = "DEDENT"

	IDENT   Type = "IDENT"
	INT     Type = "INT"
	DECIMAL Type = "DECIMAL"
	STRING  Type = "STRING"

	LPAREN Type = "("
	RPAREN Type = ")"
	DOT    Type = "."
	PLUS   Type = "+"
	MINUS  Type = "-"
	STAR   Type = "*"
	SLASH  Type = "/"

	ADD       Type = "add"
	AND       Type = "and"
	AS        Type = "as"
	AT        Type = "at"
	BY        Type = "by"
	CALL      Type = "call"
	CHANGE    Type = "change"
	COMMENT   Type = "comment"
	DEFINE    Type = "define"
	DO        Type = "do"
	EACH      Type = "each"
	ELSE      Type = "else"
	EQUALS    Type = "equals"
	EXIT      Type = "exit"
	FALSE     Type = "False"
	FOR       Type = "for"
	FOREVER   Type = "forever"
	FROM      Type = "from"
	FUNCTION  Type = "function"
	GREATER   Type = "greater"
	HAS       Type = "has"
	IF        Type = "if"
	IMPORT    Type = "import"
	IN        Type = "in"
	IS        Type = "is"
	LESS      Type = "less"
	LOOP      Type = "loop"
	MATCH     Type = "match"
	MUTABLE   Type = "mutable"
	NOT       Type = "not"
	OF        Type = "of"
	ONE       Type = "one"
	OR        Type = "or"
	OTHERWISE Type = "otherwise"
	PANIC     Type = "panic"
	RECEIVES  Type = "receives"
	RESTART   Type = "restart"
	RETURNS   Type = "returns"
	SELF      Type = "self"
	SET       Type = "set"
	THAN      Type = "than"
	TO        Type = "to"
	TRUE      Type = "True"
	WHEN      Type = "when"
	WHICH     Type = "which"
	WHILE     Type = "while"
	WITH      Type = "with"
)

var keywords = map[string]Type{
	"add": ADD, "and": AND, "as": AS, "at": AT, "by": BY, "call": CALL,
	"change": CHANGE, "comment": COMMENT, "define": DEFINE, "do": DO,
	"each": EACH, "else": ELSE, "equals": EQUALS, "exit": EXIT,
	"False": FALSE, "for": FOR, "forever": FOREVER, "from": FROM,
	"function": FUNCTION, "greater": GREATER, "has": HAS, "if": IF,
	"import": IMPORT, "in": IN, "is": IS, "less": LESS, "loop": LOOP,
	"match": MATCH, "mutable": MUTABLE, "not": NOT, "of": OF, "one": ONE,
	"or": OR, "otherwise": OTHERWISE, "panic": PANIC, "receives": RECEIVES,
	"restart": RESTART, "returns": RETURNS, "self": SELF, "set": SET,
	"than": THAN, "to": TO, "True": TRUE, "when": WHEN, "which": WHICH,
	"while": WHILE, "with": WITH,
}

// Lookup says whether a word is a keyword or a plain name.
func Lookup(word string) Type {
	if t, ok := keywords[word]; ok {
		return t
	}
	return IDENT
}
