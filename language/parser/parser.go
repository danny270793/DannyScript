// Package parser turns tokens into an ast.Block.
package parser

import (
	"fmt"
	"strconv"
	"strings"

	"dscript/ast"
	"dscript/diag"
	"dscript/lexer"
	"dscript/token"
)

type parser struct {
	toks []token.Token
	pos  int
}

// Parse reads a whole file.
func Parse(toks []token.Token) (prog *ast.Block, err error) {
	p := &parser{toks: toks}
	defer recoverParse(&err)
	prog = &ast.Block{}
	for p.cur().Type != token.EOF {
		if p.accept(token.NEWLINE) {
			continue
		}
		prog.Stmts = append(prog.Stmts, p.statement())
	}
	return prog, nil
}

// ParseExpression reads one expression. It is used for the expressions
// inside "${...}" in strings.
func ParseExpression(src string) (e ast.Expr, err error) {
	toks, lexErr := lexer.Tokenize(src)
	if lexErr != nil {
		return nil, lexErr
	}
	p := &parser{toks: toks}
	defer recoverParse(&err)
	e = p.expression()
	p.accept(token.NEWLINE)
	if p.cur().Type != token.EOF {
		panic(p.errorf("unexpected %s after the expression", describe(p.cur())))
	}
	return e, nil
}

func recoverParse(err *error) {
	if r := recover(); r != nil {
		pe, ok := r.(diag.Error)
		if !ok {
			panic(r)
		}
		*err = pe
	}
}

func (p *parser) cur() token.Token { return p.at(0) }

func (p *parser) at(offset int) token.Token {
	if p.pos+offset < len(p.toks) {
		return p.toks[p.pos+offset]
	}
	return p.toks[len(p.toks)-1]
}

func (p *parser) advance() token.Token {
	t := p.cur()
	if t.Type != token.EOF {
		p.pos++
	}
	return t
}

func (p *parser) accept(t token.Type) bool {
	if p.cur().Type == t {
		p.advance()
		return true
	}
	return false
}

func (p *parser) expect(t token.Type) token.Token {
	if p.cur().Type != t {
		e := p.errorf("expected %s, but found %s", describeType(t), describe(p.cur()))
		if t == token.BY {
			e.Help = `write by set <value>, by call <function>, or put an indented block under by`
		}
		panic(e)
	}
	return p.advance()
}

func (p *parser) identName() string {
	if p.cur().Type != token.IDENT {
		e := p.errorf("expected a name, but found %s", describe(p.cur()))
		if token.Lookup(p.cur().Literal) == p.cur().Type && p.cur().Type != token.IDENT {
			e.Help = fmt.Sprintf("%q is a reserved word, so it cannot be used as a name", p.cur().Literal)
		}
		panic(e)
	}
	return p.advance().Literal
}

// errorf builds an error that points at the current token.
func (p *parser) errorf(format string, args ...any) diag.Error {
	t := p.cur()
	return diag.Error{Line: t.Line, Column: t.Column, Length: len(t.Literal), Msg: fmt.Sprintf(format, args...)}
}

func describeType(t token.Type) string {
	switch t {
	case token.NEWLINE:
		return "the end of the line"
	case token.INDENT:
		return "an indented block"
	}
	return fmt.Sprintf("%q", string(t))
}

func describe(t token.Token) string {
	switch t.Type {
	case token.NEWLINE:
		return "end of line"
	case token.INDENT:
		return "indentation"
	case token.DEDENT:
		return "end of block"
	case token.EOF:
		return "end of file"
	case token.IDENT, token.INT, token.DECIMAL:
		return fmt.Sprintf("%q", t.Literal)
	case token.STRING:
		return "text"
	}
	return fmt.Sprintf("%q", string(t.Type))
}

// endLine accepts the end of a statement. A statement that ends with an
// indented block has already consumed its DEDENT, so it needs no newline.
func (p *parser) endLine() {
	if p.accept(token.NEWLINE) {
		return
	}
	if t := p.cur().Type; t == token.EOF || t == token.DEDENT {
		return
	}
	if p.pos > 0 && p.toks[p.pos-1].Type == token.DEDENT {
		return
	}
	e := p.errorf("expected the end of the line, but found %s", describe(p.cur()))
	// The usual cause is a call whose values are missing "with".
	if p.pos >= 2 && canStartValue(p.cur().Type) && p.at(-1).Type == token.IDENT && p.at(-2).Type == token.CALL {
		name := p.at(-1).Literal
		e.Msg = fmt.Sprintf("expected \"with\" before the values for %s, but found %s", name, describe(p.cur()))
		e.Help = fmt.Sprintf("write %s with %s", name, p.cur().Literal)
	}
	panic(e)
}

// block reads a newline, an indent, the statements, and the closing dedent.
func (p *parser) block() *ast.Block {
	p.expect(token.NEWLINE)
	p.expect(token.INDENT)
	b := &ast.Block{}
	for {
		if p.accept(token.NEWLINE) {
			continue
		}
		if p.accept(token.DEDENT) {
			return b
		}
		if p.cur().Type == token.EOF {
			panic(p.errorf("this block is not closed"))
		}
		b.Stmts = append(b.Stmts, p.statement())
	}
}

func (p *parser) statement() ast.Stmt {
	t := p.cur()
	switch t.Type {
	case token.DEFINE:
		return p.define()
	case token.ADD:
		return p.addStmt()
	case token.CHANGE:
		return p.changeStmt()
	case token.EXIT:
		return p.exitStmt()
	case token.RESTART:
		p.advance()
		p.expect(token.LOOP)
		p.endLine()
		return &ast.Restart{Line: t.Line}
	case token.IF:
		return p.ifStmt()
	case token.LOOP:
		return p.loopStmt()
	case token.FOR:
		return p.forStmt()
	case token.FROM:
		if p.isImport() {
			return p.importStmt()
		}
	}
	e := p.expression()
	p.endLine()
	return &ast.ExprStmt{E: e}
}

func (p *parser) isImport() bool {
	i := p.pos + 1
	if p.at(i-p.pos).Type != token.IDENT {
		return false
	}
	i++
	for p.at(i-p.pos).Type == token.SLASH && p.at(i+1-p.pos).Type == token.IDENT {
		i += 2
	}
	return p.at(i-p.pos).Type == token.IMPORT
}

func (p *parser) importStmt() ast.Stmt {
	line := p.advance().Line
	path := p.identName()
	for p.accept(token.SLASH) {
		path += "/" + p.identName()
	}
	p.expect(token.IMPORT)
	var names []string
	for p.cur().Type == token.IDENT {
		names = append(names, p.advance().Literal)
	}
	p.endLine()
	return &ast.Import{Path: path, Names: names, Line: line}
}

func (p *parser) define() ast.Stmt {
	line := p.advance().Line
	name := p.identName()
	switch p.cur().Type {
	case token.AS:
		p.advance()
		if p.accept(token.ONE) {
			p.expect(token.OF)
			return p.enumDef(name, line)
		}
		return p.varDef(name, line)
	case token.FOR:
		p.advance()
		return p.funcDef(name, p.identName(), line)
	case token.WHICH:
		if p.at(1).Type == token.HAS {
			p.advance()
			p.advance()
			return p.structDef(name, line)
		}
	}
	return p.funcDef(name, "", line)
}

func (p *parser) varDef(name string, line int) ast.Stmt {
	n := &ast.DefineVar{Name: name, Line: line}
	if p.cur().Type == token.IDENT && p.cur().Literal == "New" && p.at(1).Type == token.IDENT {
		n.Value = p.expression()
		p.endLine()
		return n
	}
	n.Type = p.parseType()
	n.Mutable = n.Type.Mutable
	if p.accept(token.WITH) {
		n.Value = &ast.With{Name: n.Type.Name, Args: p.args(), Line: line}
	} else {
		p.expect(token.BY)
		n.Value = p.byValue()
	}
	p.endLine()
	return n
}

// byValue reads what comes after "by": a block on the next lines, or a value.
func (p *parser) byValue() ast.Expr {
	if p.cur().Type == token.NEWLINE {
		return &ast.BlockExpr{Body: p.block()}
	}
	p.accept(token.SET)
	return p.expression()
}

func (p *parser) enumDef(name string, line int) ast.Stmt {
	n := &ast.DefineEnum{Name: name, Line: line}
	addCase := func() {
		c := ast.EnumCase{Name: p.identName()}
		c.Text = c.Name
		if p.accept(token.AS) {
			c.Text = p.plainText()
		}
		n.Cases = append(n.Cases, c)
	}
	if p.cur().Type == token.NEWLINE {
		p.expect(token.NEWLINE)
		p.expect(token.INDENT)
		for {
			if p.accept(token.NEWLINE) {
				continue
			}
			if p.accept(token.DEDENT) {
				return n
			}
			addCase()
			p.endLine()
		}
	}
	for p.cur().Type == token.IDENT {
		addCase()
	}
	p.endLine()
	return n
}

// plainText reads a string that has no $ or ${} pieces.
func (p *parser) plainText() string {
	if p.cur().Type != token.STRING {
		panic(p.errorf("expected a text value, but found %s", describe(p.cur())))
	}
	var sb strings.Builder
	for _, part := range p.advance().Parts {
		if part.IsExpr {
			panic(p.errorf("this text cannot have $ or ${} in it"))
		}
		sb.WriteString(part.Text)
	}
	return sb.String()
}

func (p *parser) structDef(name string, line int) ast.Stmt {
	n := &ast.DefineStruct{Name: name, Line: line}
	p.expect(token.NEWLINE)
	p.expect(token.INDENT)
	for {
		if p.accept(token.NEWLINE) {
			continue
		}
		if p.accept(token.DEDENT) {
			return n
		}
		f := ast.FieldDef{Name: p.identName()}
		p.expect(token.AS)
		f.Type = p.parseType()
		f.Mutable = f.Type.Mutable
		if p.accept(token.BY) {
			p.accept(token.SET)
			f.Default = p.expression()
		}
		p.endLine()
		n.Fields = append(n.Fields, f)
	}
}

func (p *parser) funcDef(name, forType string, line int) ast.Stmt {
	n := &ast.DefineFunc{Name: name, ForType: forType, Line: line}
	if p.accept(token.WHICH) {
		if p.accept(token.RECEIVES) {
			for p.cur().Type == token.IDENT && p.at(1).Type == token.AS {
				paramName := p.identName()
				p.advance()
				n.Params = append(n.Params, ast.Param{Name: paramName, Type: p.parseType()})
			}
			p.accept(token.AND)
		}
		if p.accept(token.RETURNS) {
			n.Returns = p.parseType()
		}
	}
	n.Body = p.block()
	return n
}

// parseType reads a type. A type can start with "mutable" and end with "or Error".
func (p *parser) parseType() *ast.TypeRef {
	t := &ast.TypeRef{Mutable: p.accept(token.MUTABLE)}
	switch {
	case p.cur().Type == token.IDENT && p.cur().Literal == "list" && p.at(1).Type == token.OF:
		p.advance()
		p.advance()
		t.Name = "list"
		t.Args = []*ast.TypeRef{p.parseType()}
	case p.cur().Type == token.IDENT && p.cur().Literal == "Map" && p.at(1).Type == token.OF:
		p.advance()
		p.advance()
		t.Name = "Map"
		key := p.parseType()
		p.expect(token.AND)
		t.Args = []*ast.TypeRef{key, p.parseType()}
	default:
		t.Name = p.identName()
	}
	if p.cur().Type == token.OR && p.at(1).Type == token.IDENT && p.at(1).Literal == "Error" {
		p.advance()
		p.advance()
		t.Fallible = true
	}
	return t
}

func (p *parser) addStmt() ast.Stmt {
	line := p.advance().Line
	value := p.expression()
	p.expect(token.TO)
	target := p.expression()
	p.endLine()
	return &ast.Add{Value: value, Target: target, Line: line}
}

func (p *parser) changeStmt() ast.Stmt {
	line := p.advance().Line
	target := p.expression()
	p.expect(token.TO)
	value := p.expression()
	p.endLine()
	return &ast.Change{Target: target, Value: value, Line: line}
}

func (p *parser) exitStmt() ast.Stmt {
	line := p.advance().Line
	switch {
	case p.accept(token.FUNCTION):
		p.endLine()
		return &ast.Exit{Kind: "function", Line: line}
	case p.accept(token.LOOP):
		p.endLine()
		return &ast.Exit{Kind: "loop", Line: line}
	}
	p.expect(token.WITH)
	value := p.expression()
	p.endLine()
	return &ast.Exit{Kind: "value", Value: value, Line: line}
}

func (p *parser) ifStmt() ast.Stmt {
	line := p.advance().Line
	cond := p.expression()
	n := &ast.If{Cond: cond, Then: p.block(), Line: line}
	if p.accept(token.ELSE) {
		if p.cur().Type == token.IF {
			n.Else = &ast.Block{Stmts: []ast.Stmt{p.ifStmt()}}
		} else {
			n.Else = p.block()
		}
	}
	return n
}

func (p *parser) loopStmt() ast.Stmt {
	line := p.advance().Line
	n := &ast.Loop{Line: line}
	switch {
	case p.accept(token.WHILE):
		n.While = p.expression()
	case p.accept(token.FOREVER):
	default:
		panic(p.errorf("expected while or forever after loop, but found %s", describe(p.cur())))
	}
	n.Body = p.block()
	return n
}

func (p *parser) forStmt() ast.Stmt {
	line := p.advance().Line
	p.expect(token.EACH)
	n := &ast.ForEach{Name: p.identName(), Line: line}
	p.expect(token.IN)
	n.Iter = p.expression()
	if p.accept(token.TO) {
		n.RangeEnd = p.expression()
	}
	n.Body = p.block()
	return n
}

// Expressions, from the loosest binding to the tightest.

func (p *parser) expression() ast.Expr {
	left := p.andExpr()
	for p.cur().Type == token.OR {
		line := p.advance().Line
		var right ast.Expr
		if p.accept(token.DO) {
			right = &ast.BlockExpr{Body: p.block()}
		} else {
			right = p.andExpr()
		}
		left = &ast.Or{Left: left, Right: right, Line: line}
	}
	return left
}

func (p *parser) andExpr() ast.Expr {
	left := p.notExpr()
	for p.cur().Type == token.AND {
		line := p.advance().Line
		right := p.notExpr()
		left = &ast.Binary{Op: "and", Left: left, Right: right, Line: line}
	}
	return left
}

func (p *parser) notExpr() ast.Expr {
	if p.cur().Type == token.NOT {
		line := p.advance().Line
		return &ast.Unary{Op: "not", Right: p.notExpr(), Line: line}
	}
	return p.comparison()
}

func (p *parser) comparison() ast.Expr {
	left := p.additive()
	for {
		t := p.cur()
		switch {
		case t.Type == token.EQUALS:
			p.advance()
			left = &ast.Binary{Op: "equals", Left: left, Right: p.additive(), Line: t.Line}
		case t.Type == token.IS && p.at(1).Type == token.LESS:
			p.advance()
			p.advance()
			p.expect(token.THAN)
			left = &ast.Binary{Op: "less", Left: left, Right: p.additive(), Line: t.Line}
		case t.Type == token.IS && p.at(1).Type == token.GREATER:
			p.advance()
			p.advance()
			p.expect(token.THAN)
			left = &ast.Binary{Op: "greater", Left: left, Right: p.additive(), Line: t.Line}
		default:
			return left
		}
	}
}

func (p *parser) additive() ast.Expr {
	left := p.multiplicative()
	for p.cur().Type == token.PLUS || p.cur().Type == token.MINUS {
		op := p.advance()
		left = &ast.Binary{Op: op.Literal, Left: left, Right: p.multiplicative(), Line: op.Line}
	}
	return left
}

func (p *parser) multiplicative() ast.Expr {
	left := p.unary()
	for p.cur().Type == token.STAR || p.cur().Type == token.SLASH {
		op := p.advance()
		opText := "*"
		if op.Type == token.SLASH {
			opText = "/"
		}
		left = &ast.Binary{Op: opText, Left: left, Right: p.unary(), Line: op.Line}
	}
	return left
}

func (p *parser) unary() ast.Expr {
	if p.cur().Type == token.MINUS {
		line := p.advance().Line
		return &ast.Unary{Op: "-", Right: p.unary(), Line: line}
	}
	return p.postfix()
}

// postfix handles ".Field" and "at key" after a value.
func (p *parser) postfix() ast.Expr {
	e := p.primary()
	for {
		switch p.cur().Type {
		case token.DOT:
			line := p.advance().Line
			e = &ast.Member{Object: e, Name: p.identName(), Line: line}
		case token.AT:
			line := p.advance().Line
			e = &ast.Index{Object: e, Key: p.unary(), Line: line}
		default:
			return e
		}
	}
}

func (p *parser) primary() ast.Expr {
	t := p.cur()
	switch t.Type {
	case token.INT:
		p.advance()
		v, err := strconv.ParseInt(t.Literal, 10, 64)
		if err != nil {
			panic(p.errorf("%s is too big for an integer", t.Literal))
		}
		return &ast.IntLit{Value: v}
	case token.DECIMAL:
		p.advance()
		v, _ := strconv.ParseFloat(t.Literal, 64)
		return &ast.DecimalLit{Value: v}
	case token.STRING:
		p.advance()
		return p.stringLit(t)
	case token.TRUE:
		p.advance()
		return &ast.BoolLit{Value: true}
	case token.FALSE:
		p.advance()
		return &ast.BoolLit{Value: false}
	case token.SELF:
		p.advance()
		return &ast.SelfRef{Line: t.Line}
	case token.LPAREN:
		p.advance()
		e := p.expression()
		p.expect(token.RPAREN)
		return e
	case token.CALL:
		p.advance()
		name := p.identName()
		return &ast.Call{Name: name, Args: p.optionalArgs(), Line: t.Line}
	case token.FROM:
		p.advance()
		var recv ast.Expr
		if p.cur().Type == token.SELF {
			p.advance()
			recv = &ast.SelfRef{Line: t.Line}
		} else {
			recv = &ast.Ident{Name: p.identName(), Line: t.Line}
		}
		if p.accept(token.CALL) {
			name := p.identName()
			return &ast.Call{Receiver: recv, Name: name, Args: p.optionalArgs(), Line: t.Line}
		}
		return &ast.Member{Object: recv, Name: p.identName(), Line: t.Line}
	case token.PANIC:
		p.advance()
		p.expect(token.WITH)
		return &ast.Panic{Arg: p.expression(), Line: t.Line}
	case token.MATCH:
		return p.matchExpr()
	case token.IDENT:
		p.advance()
		if t.Literal == "New" && p.cur().Type == token.IDENT {
			typeName := p.advance().Literal
			p.expect(token.WITH)
			return &ast.NewCall{Type: typeName, Args: p.args(), Line: t.Line}
		}
		if p.accept(token.WITH) {
			return &ast.With{Name: t.Literal, Args: p.args(), Line: t.Line}
		}
		return &ast.Ident{Name: t.Literal, Line: t.Line}
	}
	panic(p.errorf("expected a value, but found %s", describe(t)))
}

func (p *parser) stringLit(t token.Token) ast.Expr {
	n := &ast.StringLit{}
	for _, part := range t.Parts {
		if !part.IsExpr {
			n.Parts = append(n.Parts, ast.StrPart{Text: part.Text})
			continue
		}
		e, err := ParseExpression(strings.Repeat("\n", t.Line-1) + part.Expr)
		if err != nil {
			msg := err.Error()
			if inner, ok := err.(diag.Error); ok {
				msg = inner.Msg
			}
			panic(diag.Error{Line: t.Line, Column: t.Column, Length: len(t.Literal), Msg: "inside this text: " + msg})
		}
		n.Parts = append(n.Parts, ast.StrPart{Expr: e, IsExpr: true})
	}
	return n
}

func (p *parser) optionalArgs() []ast.Expr {
	if p.accept(token.WITH) {
		return p.args()
	}
	return nil
}

// args reads values separated by spaces, until something that cannot start
// a value. Each value is read below "or", so "or" after a call handles it.
func (p *parser) args() []ast.Expr {
	var out []ast.Expr
	for canStartValue(p.cur().Type) {
		out = append(out, p.comparison())
	}
	return out
}

func canStartValue(t token.Type) bool {
	switch t {
	case token.IDENT, token.INT, token.DECIMAL, token.STRING, token.TRUE,
		token.FALSE, token.SELF, token.LPAREN, token.MINUS, token.NOT,
		token.CALL, token.FROM, token.PANIC, token.MATCH:
		return true
	}
	return false
}

func (p *parser) matchExpr() ast.Expr {
	line := p.advance().Line
	n := &ast.Match{Subject: p.expression(), Line: line}
	p.expect(token.NEWLINE)
	p.expect(token.INDENT)
	for {
		if p.accept(token.NEWLINE) {
			continue
		}
		if p.accept(token.DEDENT) {
			return n
		}
		switch {
		case p.accept(token.WHEN):
			p.expect(token.IS)
			value := p.expression()
			n.Cases = append(n.Cases, ast.MatchCase{Value: value, Body: p.caseBody()})
		case p.accept(token.OTHERWISE):
			n.Otherwise = p.caseBody()
		default:
			panic(p.errorf("expected when or otherwise, but found %s", describe(p.cur())))
		}
	}
}

func (p *parser) caseBody() ast.Expr {
	if p.cur().Type == token.NEWLINE {
		return &ast.BlockExpr{Body: p.block()}
	}
	e := p.expression()
	p.endLine()
	return e
}
