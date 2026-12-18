// Package parser builds an ast.Program from the tokens of the lexer.
//
// It uses "Pratt parsing" (also called top-down operator precedence).
// The idea: every operator has a precedence number. When the parser reads
// an expression, it keeps consuming operators as long as they bind tighter
// than the precedence it was called with. That gives the right grouping
// without writing one function per precedence level.
//
// Example with `1 + 2 * 3`:
//   - parse 1
//   - see `+` (SUM) and it is allowed, so parse the right side with SUM
//   - inside, `*` (PRODUCT) binds tighter than SUM, so it takes `2 * 3`
//   - result: (1 + (2 * 3))
//
// Statements end at the end of their line. There is no `;` in the language.
// An expression also stops at a line break, so `1` followed by `-2` on the
// next line are two statements, not `1 - 2`. The exceptions are inside
// parentheses, and after an operator at the end of a line (`1 +` then `2`).
//
// Error handling has three parts:
//   - every error remembers WHERE it happened (line, column, length);
//   - a statement must end at a line break or at the end of the input, so
//     `danny vaca` is an error and not two silent statements;
//   - after an error the parser skips the rest of that statement, so one
//     mistake gives one error instead of a chain of confusing ones.
package parser

import (
	"fmt"
	"strconv"

	"dscript/ast"
	"dscript/diag"
	"dscript/lexer"
	"dscript/token"
)

// Precedence levels, from weakest to strongest binding.
// iota starts at 0 and the blank `_` skips it, so LOWEST is 1. That way the
// zero value of an int is never a real precedence.
const (
	_ int = iota
	LOWEST
	SUM     // + -
	PRODUCT // * /
	PREFIX  // -x, the unary minus: binds tighter than any binary operator
)

// precedences says how strongly each infix operator binds.
// A token that is not listed here has precedence LOWEST, so it ends an expression.
var precedences = map[token.Type]int{
	token.PLUS:     SUM,
	token.MINUS:    SUM,
	token.ASTERISK: PRODUCT,
	token.SLASH:    PRODUCT,
}

// Error is one syntax problem found while parsing. It is the shared
// diag.Error; the alias keeps the name short where the parser uses it.
type Error = diag.Error

// Two kinds of functions the parser calls, one per kind of token:
//   - prefix: the token starts an expression (a number, a name, `(`).
//   - infix:  the token sits between two expressions (`+`, `*`), so it
//     receives the expression already parsed on its left.
type (
	prefixParseFn func() ast.Expression
	infixParseFn  func(ast.Expression) ast.Expression
)

// Parser holds the lexer, the two-token window and the errors found so far.
type Parser struct {
	l      *lexer.Lexer
	errors []Error

	// The parser always keeps the current token and the one after it.
	// Looking one token ahead is enough to decide what to do next.
	curToken  token.Token
	peekToken token.Token

	// parenDepth is how many `(` are open. Inside parentheses a line break
	// is just whitespace, so an expression may continue on the next line.
	parenDepth int

	prefixParseFns map[token.Type]prefixParseFn
	infixParseFns  map[token.Type]infixParseFn
}

// New creates a parser and fills its window with the first two tokens.
func New(l *lexer.Lexer) *Parser {
	p := &Parser{
		l:      l,
		errors: []Error{},
	}

	// Register which function handles each token type. We store the METHOD
	// VALUES (p.parseIdentifier, ...), which are functions bound to p.
	p.prefixParseFns = map[token.Type]prefixParseFn{
		token.IDENT:  p.parseIdentifier,
		token.INT:    p.parseIntegerLiteral,
		token.LPAREN: p.parseGroupedExpression,
		token.MINUS:  p.parsePrefixExpression,
	}
	p.infixParseFns = map[token.Type]infixParseFn{
		token.PLUS:     p.parseInfixExpression,
		token.MINUS:    p.parseInfixExpression,
		token.ASTERISK: p.parseInfixExpression,
		token.SLASH:    p.parseInfixExpression,
	}

	// Call nextToken twice: the first call fills peekToken, the second one
	// moves it to curToken and reads a new peekToken.
	p.nextToken()
	p.nextToken()

	return p
}

// Errors returns every problem found while parsing. An empty list means success.
func (p *Parser) Errors() []Error {
	return p.errors
}

// ParseProgram is the public entry point. It parses statements until EOF.
// A statement that has an error is dropped from the result, and the parser
// skips ahead to the start of the next one.
func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{Statements: []ast.Statement{}}

	for !p.curTokenIs(token.EOF) {
		// We detect "did this statement fail?" by counting the errors
		// before and after parsing it.
		before := len(p.errors)

		stmt := p.parseStatement()
		if len(p.errors) == before {
			p.endStatement()
		}

		if len(p.errors) > before {
			p.synchronize()
		} else if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		}

		p.nextToken()
	}

	return program
}

// endStatement checks that the statement we just parsed ends properly: at
// the end of the input, or because the next token is on a later line.
// Anything else on the same line, like `danny vaca` or `x: int <- 1;`, is an
// error.
func (p *Parser) endStatement() {
	switch {
	case p.peekTokenIs(token.EOF), p.peekToken.Line > p.curToken.Line:
		// Fine: the statement ends here.
	case p.peekTokenIs(token.ILLEGAL):
		p.errorAt(p.peekToken, illegalMessage(p.peekToken))
	default:
		p.errorAt(p.peekToken, fmt.Sprintf(
			"unexpected %s after expression, expected a new line", describe(p.peekToken)))
	}
}

// synchronize is the error recovery ("panic mode"). After a mistake we do not
// know what the tokens that follow mean, so we skip them until the end of
// the line or the end of the input. ParseProgram then continues from the
// next statement.
func (p *Parser) synchronize() {
	for !p.curTokenIs(token.EOF) && p.peekToken.Line <= p.curToken.Line {
		p.nextToken()
	}
}

// parseStatement decides which kind of statement starts at curToken.
func (p *Parser) parseStatement() ast.Statement {
	switch p.curToken.Type {
	case token.IDENT:
		// The token AFTER the name decides what the statement is:
		//   `x: int <- 5`  declaration (`:` comes next)
		//   `x <- 6`       assignment  (`<-` comes next)
		//   `x + 1`        expression  (anything else)
		// This is why the parser keeps a one-token look-ahead (peekToken).
		switch p.peekToken.Type {
		case token.COLON:
			return p.parseDeclarationStatement()
		case token.ARROW:
			return p.parseAssignStatement()
		default:
			return p.parseExpressionStatement()
		}
	default:
		// Anything else is an expression, like `2 + 3`.
		return p.parseExpressionStatement()
	}
}

// parseDeclarationStatement parses `<name>: <type> <- <expression>`.
// The ending (end of line) is checked later by ParseProgram.
//
// parseStatement only calls this when curToken is the name and the next
// token is `:`, so the first two tokens are already known to be right.
func (p *Parser) parseDeclarationStatement() ast.Statement {
	stmt := &ast.DeclarationStatement{Token: p.curToken}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	p.nextToken() // move onto the `:`

	// `mut` is optional and comes right after `:`. Without it the variable
	// is a constant, which is the default.
	if p.peekTokenIs(token.MUT) {
		p.nextToken()
		stmt.Mutable = true
	}

	// The type name must come right after `:` (or after `mut`). expectPeek checks the next
	// token and moves onto it if it matches, or records an error if it
	// does not. The parser accepts any name here (`int`, `foo`...); checking
	// that the type really exists is the job of a later step.
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Type = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(token.ARROW) {
		return nil
	}

	// After `<-` we move onto the first token of the value and parse the
	// whole expression from the lowest precedence, so nothing is cut off.
	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	return stmt
}

// parseAssignStatement parses `<name> <- <expression>`, for example `x <- 6`.
// Whether the variable may be changed is checked later, by the evaluator.
func (p *Parser) parseAssignStatement() ast.Statement {
	stmt := &ast.AssignStatement{Token: p.curToken}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	p.nextToken() // move onto the `<-`
	p.nextToken() // move onto the first token of the value
	stmt.Value = p.parseExpression(LOWEST)

	return stmt
}

// parseExpressionStatement parses an expression that stands on its own.
func (p *Parser) parseExpressionStatement() ast.Statement {
	stmt := &ast.ExpressionStatement{Token: p.curToken}
	stmt.Expression = p.parseExpression(LOWEST)
	return stmt
}

// parseExpression is the heart of Pratt parsing.
//
// `precedence` is the strength of the operator on the left, the one that
// called us. We keep reading operators to the right while they bind
// STRONGER than that. Stopping on equal precedence is what makes `1 - 2 - 3`
// group as `((1 - 2) - 3)` (left-to-right) instead of `(1 - (2 - 3))`.
func (p *Parser) parseExpression(precedence int) ast.Expression {
	// First, the token we are on must be able to START an expression.
	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		p.noPrefixParseFnError(p.curToken)
		return nil
	}
	leftExp := prefix()

	// Then, while the next operator binds stronger than `precedence`,
	// the operator takes the expression we have so far as its left side.
	// If the left side already failed (nil) there is nothing to build on.
	for leftExp != nil && p.canContinue() && precedence < p.peekPrecedence() {
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			return leftExp
		}

		p.nextToken() // move onto the operator
		leftExp = infix(leftExp)
	}

	return leftExp
}

// canContinue reports whether the expression may keep going with the next
// token. It may not if that token is on a later line, unless we are inside
// parentheses.
func (p *Parser) canContinue() bool {
	return p.parenDepth > 0 || p.peekToken.Line == p.curToken.Line
}

// parsePrefixExpression parses `-<expression>`. The operand is parsed with
// PREFIX precedence, so `-2 * 3` is `(-2) * 3`, while `-(2 + 3)` negates the
// whole group.
func (p *Parser) parsePrefixExpression() ast.Expression {
	expr := &ast.PrefixExpression{Token: p.curToken, Operator: p.curToken.Literal}

	p.nextToken() // move past the `-` onto the operand
	expr.Right = p.parseExpression(PREFIX)
	if expr.Right == nil {
		return nil // the operand already failed; that error is enough
	}
	return expr
}

// parseIdentifier turns an IDENT token into an ast.Identifier.
func (p *Parser) parseIdentifier() ast.Expression {
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
}

// parseIntegerLiteral converts the text "42" into the number 42.
func (p *Parser) parseIntegerLiteral() ast.Expression {
	// Base 10 on purpose. With base 0, "010" would be read as octal (8).
	value, err := strconv.ParseInt(p.curToken.Literal, 10, 64)
	if err != nil {
		p.errorAt(p.curToken, fmt.Sprintf("could not parse %q as integer", p.curToken.Literal))
		return nil
	}
	return &ast.IntegerLiteral{Token: p.curToken, Value: value}
}

// parseGroupedExpression handles `( ... )`. The parentheses only change the
// grouping, so we parse the inside from LOWEST and then require `)`.
func (p *Parser) parseGroupedExpression() ast.Expression {
	p.nextToken() // skip the `(`

	// Inside the parentheses line breaks do not end the expression.
	p.parenDepth++
	exp := p.parseExpression(LOWEST)
	p.parenDepth--

	if exp == nil {
		return nil // the inside already failed; that error is enough
	}

	if !p.expectPeek(token.RPAREN) {
		return nil
	}
	return exp
}

// parseInfixExpression is called when an operator sits after an expression.
// `left` is the expression we already parsed; this builds `left <op> right`.
func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	expr := &ast.InfixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
		Left:     left,
	}

	// The right side is parsed with THIS operator's precedence, so only
	// stronger operators get pulled inside it.
	precedence := p.curPrecedence()
	p.nextToken() // move past the operator onto the first token of the right side
	expr.Right = p.parseExpression(precedence)
	if expr.Right == nil {
		// Do not return a half-built node: the error is already recorded.
		return nil
	}

	return expr
}

// nextToken moves the two-token window one step forward.
func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
}

func (p *Parser) curTokenIs(t token.Type) bool {
	return p.curToken.Type == t
}

func (p *Parser) peekTokenIs(t token.Type) bool {
	return p.peekToken.Type == t
}

// expectPeek is the usual way to require a token. If the next token is what
// we need, it advances onto it and returns true. Otherwise it records an error
// (pointing at that next token) and returns false.
func (p *Parser) expectPeek(t token.Type) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	}
	p.errorAt(p.peekToken, fmt.Sprintf(
		"expected next token to be %s, got %s instead", t, describe(p.peekToken)))
	return false
}

// noPrefixParseFnError is reported when a token appears where an expression
// should start, for example the `;` in `x: int <- ;`.
func (p *Parser) noPrefixParseFnError(tok token.Token) {
	if tok.Type == token.ILLEGAL {
		p.errorAt(tok, illegalMessage(tok))
		return
	}
	p.errorAt(tok, fmt.Sprintf("unexpected %s, expected an expression", describe(tok)))
}

// errorAt records an error located at the given token.
func (p *Parser) errorAt(tok token.Token, msg string) {
	p.errors = append(p.errors, Error{
		Msg:    msg,
		Line:   tok.Line,
		Column: tok.Column,
		Length: len(tok.Literal),
	})
}

// describe shows a token the way a human wants to read it in a message.
//
//	)            -> )
//	EOF          -> EOF
//	IDENT "vaca" -> IDENT(vaca)
//
// When the type and the text are the same (operators), only one is shown.
func describe(tok token.Token) string {
	if tok.Type == token.EOF {
		return "EOF"
	}
	if string(tok.Type) == tok.Literal {
		return tok.Literal
	}
	return fmt.Sprintf("%s(%s)", tok.Type, tok.Literal)
}

func illegalMessage(tok token.Token) string {
	return fmt.Sprintf("illegal character '%s'", tok.Literal)
}

// peekPrecedence gives the precedence of the next token. Tokens that are not
// operators get LOWEST, so the expression stops there.
func (p *Parser) peekPrecedence() int {
	if pr, ok := precedences[p.peekToken.Type]; ok {
		return pr
	}
	return LOWEST
}

// curPrecedence is the same as peekPrecedence, but for the current token.
func (p *Parser) curPrecedence() int {
	if pr, ok := precedences[p.curToken.Type]; ok {
		return pr
	}
	return LOWEST
}
