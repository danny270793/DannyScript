// Package lexer turns source text into tokens. It is where indentation
// becomes INDENT and DEDENT tokens, and where comments disappear.
package lexer

import (
	"fmt"
	"strings"

	"dscript/diag"
	"dscript/token"
)

type lexer struct {
	src     string
	pos     int
	line    int
	col     int
	tokens  []token.Token
	indents []int
	parens  int
}

// Tokenize returns every token of the source, ending with EOF.
func Tokenize(src string) ([]token.Token, error) {
	l := &lexer{src: src, line: 1, col: 1, indents: []int{0}}
	if err := l.run(); err != nil {
		return nil, err
	}
	return l.tokens, nil
}

func (l *lexer) errorf(line, col int, format string, args ...any) error {
	return diag.Error{Line: line, Column: col, Length: 1, Msg: fmt.Sprintf(format, args...)}
}

func (l *lexer) emit(t token.Type, lit string, line, col int) {
	l.tokens = append(l.tokens, token.Token{Type: t, Literal: lit, Line: line, Column: col})
}

// at looks at the character `offset` places ahead. It returns 0 past the end.
func (l *lexer) at(offset int) byte {
	if l.pos+offset < len(l.src) {
		return l.src[l.pos+offset]
	}
	return 0
}

func (l *lexer) advance() {
	if l.pos >= len(l.src) {
		return
	}
	if l.src[l.pos] == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	l.pos++
}

func (l *lexer) run() error {
	for l.pos < len(l.src) {
		indent := 0
		for l.at(0) == ' ' {
			l.advance()
			indent++
		}
		if l.pos >= len(l.src) {
			break
		}
		c := l.at(0)
		if c == '\n' || c == '\r' {
			l.advance()
			continue
		}
		if c == '\t' {
			return l.errorf(l.line, l.col, "use spaces for indentation, not tabs")
		}
		if l.isCommentWord() {
			block := l.commentIsBlock()
			l.skipLine()
			if block {
				l.skipCommentBlock(indent)
			}
			continue
		}
		if err := l.indentTo(indent); err != nil {
			return err
		}
		if err := l.lexLine(); err != nil {
			return err
		}
	}
	if n := len(l.tokens); n > 0 && l.tokens[n-1].Type != token.NEWLINE && l.tokens[n-1].Type != token.DEDENT {
		l.emit(token.NEWLINE, "", l.line, l.col)
	}
	for len(l.indents) > 1 {
		l.indents = l.indents[:len(l.indents)-1]
		l.emit(token.DEDENT, "", l.line, l.col)
	}
	l.emit(token.EOF, "", l.line, l.col)
	return nil
}

// isCommentWord says whether the word "comment" starts at the current position.
func (l *lexer) isCommentWord() bool {
	const word = "comment"
	if !strings.HasPrefix(l.src[l.pos:], word) {
		return false
	}
	next := l.pos + len(word)
	return next >= len(l.src) || !isWordChar(l.src[next])
}

// commentIsBlock says whether a comment line has nothing after the word
// "comment". Such a comment owns the indented lines below it.
func (l *lexer) commentIsBlock() bool {
	rest := l.src[l.pos+len("comment"):]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[:i]
	}
	return strings.TrimSpace(rest) == ""
}

// skipCommentBlock skips every line that is indented more than the comment
// line, along with blank lines.
func (l *lexer) skipCommentBlock(base int) {
	for l.pos < len(l.src) {
		p, ind := l.pos, 0
		for p < len(l.src) && l.src[p] == ' ' {
			p++
			ind++
		}
		blank := p >= len(l.src) || l.src[p] == '\n' || l.src[p] == '\r'
		if !blank && ind <= base {
			return
		}
		l.skipLine()
	}
}

// skipLine moves past the current line, including its newline.
func (l *lexer) skipLine() {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		l.advance()
		if c == '\n' {
			return
		}
	}
}

// indentTo emits INDENT or DEDENT tokens so the indentation stack matches
// the line that is about to start.
func (l *lexer) indentTo(indent int) error {
	top := l.indents[len(l.indents)-1]
	if indent > top {
		l.indents = append(l.indents, indent)
		l.emit(token.INDENT, "", l.line, 1)
		return nil
	}
	for indent < l.indents[len(l.indents)-1] {
		l.indents = l.indents[:len(l.indents)-1]
		l.emit(token.DEDENT, "", l.line, 1)
	}
	if indent != l.indents[len(l.indents)-1] {
		return l.errorf(l.line, 1, "this line is not indented like the lines around it")
	}
	return nil
}

// lexLine reads tokens up to the end of the line. A newline inside
// parentheses does not end the statement.
func (l *lexer) lexLine() error {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		line, col := l.line, l.col
		switch {
		case c == '\n':
			l.advance()
			if l.parens == 0 {
				l.emit(token.NEWLINE, "", line, col)
				return nil
			}
		case c == ' ' || c == '\t' || c == '\r':
			l.advance()
		case c == '"' || c == '\'':
			if err := l.lexString(); err != nil {
				return err
			}
		case isDigit(c):
			l.lexNumber()
		case isLetter(c):
			word := l.readWord()
			l.emit(token.Lookup(word), word, line, col)
		default:
			if err := l.lexSymbol(c, line, col); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *lexer) readWord() string {
	start := l.pos
	for l.pos < len(l.src) && isWordChar(l.src[l.pos]) {
		l.advance()
	}
	return l.src[start:l.pos]
}

func (l *lexer) lexNumber() {
	line, col := l.line, l.col
	start := l.pos
	for isDigit(l.at(0)) {
		l.advance()
	}
	if l.at(0) == '.' && isDigit(l.at(1)) {
		l.advance()
		for isDigit(l.at(0)) {
			l.advance()
		}
		l.emit(token.DECIMAL, l.src[start:l.pos], line, col)
		return
	}
	l.emit(token.INT, l.src[start:l.pos], line, col)
}

func (l *lexer) lexSymbol(c byte, line, col int) error {
	var kind token.Type
	switch c {
	case '(':
		l.parens++
		kind = token.LPAREN
	case ')':
		if l.parens == 0 {
			return l.errorf(line, col, "')' has no matching '('")
		}
		l.parens--
		kind = token.RPAREN
	case '.':
		kind = token.DOT
	case '+':
		kind = token.PLUS
	case '-':
		kind = token.MINUS
	case '*':
		kind = token.STAR
	case '/':
		kind = token.SLASH
	case ',':
		return l.errorf(line, col, "commas are not used; separate values with spaces")
	default:
		help := map[byte]string{
			'=': `use "by set" to give a value, or "change x to" to change it`,
			'<': `write "is less than"`,
			'>': `write "is greater than"`,
			'[': `read a list item with "at", as in names at 0`,
			':': `write "as" before a type, as in x as integer`,
			';': "a statement ends at the end of its line",
		}[c]
		return diag.Error{Line: line, Column: col, Length: 1, Help: help, Msg: fmt.Sprintf("%q is not used in DannyScript", string(c))}
	}
	l.advance()
	l.emit(kind, string(c), line, col)
	return nil
}

// lexString reads a "..." or '...' string. Inside it, $name and ${expression}
// are kept as parts so the parser can read the expressions.
func (l *lexer) lexString() error {
	quote := l.src[l.pos]
	begin := l.pos
	line, col := l.line, l.col
	l.advance()

	var parts []token.StringPart
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, token.StringPart{Text: text.String()})
			text.Reset()
		}
	}

	for {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			return l.errorf(line, col, "text is not closed")
		}
		c := l.src[l.pos]
		if c == quote {
			l.advance()
			break
		}
		if c == '\\' {
			l.advance()
			escaped, ok := map[byte]byte{'n': '\n', 't': '\t', '\\': '\\', '"': '"', '\'': '\'', '$': '$'}[l.at(0)]
			if !ok {
				return l.errorf(l.line, l.col, "unknown escape \\%c", l.at(0))
			}
			text.WriteByte(escaped)
			l.advance()
			continue
		}
		if c == '$' && l.at(1) == '{' {
			flush()
			l.advance()
			l.advance()
			expr, err := l.readInterpolation(line, col)
			if err != nil {
				return err
			}
			parts = append(parts, token.StringPart{Expr: expr, IsExpr: true})
			continue
		}
		if c == '$' && isLetter(l.at(1)) {
			flush()
			l.advance()
			parts = append(parts, token.StringPart{Expr: l.readWord(), IsExpr: true})
			continue
		}
		text.WriteByte(c)
		l.advance()
	}
	flush()
	l.tokens = append(l.tokens, token.Token{Type: token.STRING, Literal: l.src[begin:l.pos], Line: line, Column: col, Parts: parts})
	return nil
}

// readInterpolation reads the source of a ${...} expression up to its
// closing brace. Strings inside the expression may contain braces and quotes.
func (l *lexer) readInterpolation(line, col int) (string, error) {
	start := l.pos
	depth := 0
	for {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			return "", l.errorf(line, col, "${ is not closed")
		}
		d := l.src[l.pos]
		if d == '"' || d == '\'' {
			l.advance()
			for l.pos < len(l.src) && l.src[l.pos] != d && l.src[l.pos] != '\n' {
				if l.src[l.pos] == '\\' {
					l.advance()
				}
				l.advance()
			}
			if l.pos < len(l.src) && l.src[l.pos] == d {
				l.advance()
			}
			continue
		}
		if d == '{' {
			depth++
		} else if d == '}' {
			if depth == 0 {
				break
			}
			depth--
		}
		l.advance()
	}
	expr := l.src[start:l.pos]
	l.advance()
	return expr, nil
}

func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
}

func isDigit(c byte) bool {
	return '0' <= c && c <= '9'
}

func isWordChar(c byte) bool {
	return isLetter(c) || isDigit(c)
}
