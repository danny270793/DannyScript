// Package lexer turns source text into a stream of tokens.
package lexer

import "dscript/token"

// Lexer walks over the input one character at a time.
//
// It only works with ASCII for now. Supporting Unicode would mean reading
// runes instead of bytes; we skip that to keep the first version simple.
type Lexer struct {
	input        string
	position     int  // index of the character in `ch` (the one being examined)
	readPosition int  // index of the NEXT character to read (always position+1)
	ch           byte // the current character; 0 means "nothing left"

	// Where `ch` is in the source, counting from 1. They are copied into
	// every token so errors can say "line 2, column 5".
	line   int
	column int
}

// New creates a lexer and loads the first character so it is ready to use.
func New(input string) *Lexer {
	l := &Lexer{input: input, line: 1}
	l.readChar()
	return l
}

// readChar advances one character. At the end of the input it sets ch to 0,
// which we use as the "end of file" marker.
func (l *Lexer) readChar() {
	// We are about to leave a newline: the next character is the first one
	// of a new line. Column goes back to 0 because it is incremented below.
	if l.ch == '\n' {
		l.line++
		l.column = 0
	}

	if l.readPosition >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition

	// The EOF marker sits one column after the last character. We stop
	// counting after that, so asking for EOF many times keeps the same column.
	if l.readPosition <= len(l.input) {
		l.column++
	}
	l.readPosition++
}

// NextToken returns the next token and moves past it. Call it repeatedly
// until it returns an EOF token.
func (l *Lexer) NextToken() token.Token {
	l.skipWhitespace()

	// Remember where the token STARTS, before we read any of its characters.
	line, column := l.line, l.column

	var tok token.Token

	switch l.ch {
	case '=':
		tok = newToken(token.EQUAL, l.ch)
	case ':':
		tok = newToken(token.COLON, l.ch)
	case '<':
		// `<-` has two characters, so we look at the next one before
		// deciding. A lone `<` is not valid yet (no comparisons).
		if l.peekChar() == '-' {
			l.readChar() // now ch is the '-'; the readChar at the bottom moves past it
			tok = token.Token{Type: token.ARROW, Literal: "<-"}
		} else {
			tok = newToken(token.ILLEGAL, l.ch)
		}
	case '+':
		tok = newToken(token.PLUS, l.ch)
	case '-':
		tok = newToken(token.MINUS, l.ch)
	case '*':
		tok = newToken(token.ASTERISK, l.ch)
	case '/':
		tok = newToken(token.SLASH, l.ch)
	case '(':
		tok = newToken(token.LPAREN, l.ch)
	case ')':
		tok = newToken(token.RPAREN, l.ch)
	case 0:
		tok = token.Token{Type: token.EOF, Literal: ""}
	default:
		if isLetter(l.ch) {
			// readIdentifier already moved past the whole word, so we
			// return directly and skip the readChar() at the bottom.
			word := l.readIdentifier()
			return token.Token{Type: token.LookupIdent(word), Literal: word, Line: line, Column: column}
		}
		if isDigit(l.ch) {
			return token.Token{Type: token.INT, Literal: l.readNumber(), Line: line, Column: column}
		}
		tok = newToken(token.ILLEGAL, l.ch)
	}

	tok.Line, tok.Column = line, column

	// Single-character tokens: move to the character after them.
	l.readChar()
	return tok
}

// peekChar returns the next character WITHOUT moving forward.
// It is how the lexer tells `<-` from a lone `<`.
func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

// readIdentifier reads a full word (letters, digits and underscores, but it
// can't start with a digit: NextToken only calls it when ch is a letter).
func (l *Lexer) readIdentifier() string {
	start := l.position
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[start:l.position]
}

// readNumber reads a full run of digits.
func (l *Lexer) readNumber() string {
	start := l.position
	for isDigit(l.ch) {
		l.readChar()
	}
	return l.input[start:l.position]
}

// skipWhitespace ignores spaces, tabs and newlines between tokens.
func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func newToken(t token.Type, ch byte) token.Token {
	return token.Token{Type: t, Literal: string(ch)}
}

func isLetter(ch byte) bool {
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || ch == '_'
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}
