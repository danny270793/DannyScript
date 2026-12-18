// Package ast defines the tree that the parser builds from the tokens.
//
// Example: the source `1 + 2 * 3` becomes this tree:
//
//	InfixExpression(+)
//	├── IntegerLiteral(1)
//	└── InfixExpression(*)
//	    ├── IntegerLiteral(2)
//	    └── IntegerLiteral(3)
//
// Every node knows how to print itself (String), so we can check the shape
// of the tree by comparing strings in tests and in the REPL.
package ast

import (
	"bytes"

	"dscript/token"
)

// Node is anything that can be part of the tree.
type Node interface {
	// TokenLiteral is the literal text of the token this node starts with.
	// It is mostly useful for debugging.
	TokenLiteral() string
	// String prints the node back as text, with parentheses around
	// operations so the grouping is visible.
	String() string
}

// Statement is a node that does something on its own, like `x: int <- 5`.
// The marker method statementNode is not called anywhere: it exists so the
// compiler refuses to put an Expression where a Statement is expected.
type Statement interface {
	Node
	statementNode()
}

// Expression is a node that produces a value, like `2 * 3` or `x`.
type Expression interface {
	Node
	expressionNode()
}

// Program is the root of the tree: the whole input, as a list of statements.
type Program struct {
	Statements []Statement
}

// TokenLiteral returns the first token of the program, or "" if it is empty.
func (p *Program) TokenLiteral() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].TokenLiteral()
	}
	return ""
}

// String joins the printed form of every statement, one per line.
func (p *Program) String() string {
	var out bytes.Buffer
	for i, s := range p.Statements {
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(s.String())
	}
	return out.String()
}

// DeclarationStatement is `<name>: <type> <- <value>`, for example
// `x: int <- 5`. It creates a variable with a type and gives it a value.
type DeclarationStatement struct {
	Token   token.Token // the name token; the statement starts with it
	Name    *Identifier // the variable name
	Mutable bool        // true when the declaration has `mut`
	Type    *Identifier // the declared type, for example `int`
	Value   Expression  // the expression assigned to it
}

func (ds *DeclarationStatement) statementNode()       {}
func (ds *DeclarationStatement) TokenLiteral() string { return ds.Token.Literal }

// String prints the statement, for example `x: int <- (2 + 3)`.
func (ds *DeclarationStatement) String() string {
	var out bytes.Buffer
	out.WriteString(ds.Name.String())
	out.WriteString(": ")
	if ds.Mutable {
		out.WriteString("mut ")
	}
	out.WriteString(ds.Type.String())
	out.WriteString(" <- ")
	// Value can be nil if the parser hit an error. Guard it so String never panics.
	if ds.Value != nil {
		out.WriteString(ds.Value.String())
	}
	return out.String()
}

// AssignStatement changes the value of a variable that was declared with
// `mut`: `x <- 6`. The evaluator checks that the variable is mutable.
type AssignStatement struct {
	Token token.Token // the name token; the statement starts with it
	Name  *Identifier
	Value Expression
}

func (as *AssignStatement) statementNode()       {}
func (as *AssignStatement) TokenLiteral() string { return as.Token.Literal }

// String prints the statement, for example `x <- (2 + 3)`.
func (as *AssignStatement) String() string {
	var out bytes.Buffer
	out.WriteString(as.Name.String())
	out.WriteString(" <- ")
	if as.Value != nil {
		out.WriteString(as.Value.String())
	}
	return out.String()
}

// ExpressionStatement is an expression on its own line, like `2 + 3`.
// We need it because the REPL should also accept plain expressions.
type ExpressionStatement struct {
	Token      token.Token // the first token of the expression
	Expression Expression
}

func (es *ExpressionStatement) statementNode()       {}
func (es *ExpressionStatement) TokenLiteral() string { return es.Token.Literal }

// String prints only the expression.
func (es *ExpressionStatement) String() string {
	if es.Expression != nil {
		return es.Expression.String()
	}
	return ""
}

// Identifier is a name, like `x` or `total`.
type Identifier struct {
	Token token.Token // the IDENT token
	Value string      // the name itself
}

func (i *Identifier) expressionNode()      {}
func (i *Identifier) TokenLiteral() string { return i.Token.Literal }
func (i *Identifier) String() string       { return i.Value }

// IntegerLiteral is a number written directly in the code, like `42`.
type IntegerLiteral struct {
	Token token.Token // the INT token
	Value int64       // the number already converted from text
}

func (il *IntegerLiteral) expressionNode()      {}
func (il *IntegerLiteral) TokenLiteral() string { return il.Token.Literal }
func (il *IntegerLiteral) String() string       { return il.Token.Literal }

// PrefixExpression is an operator in front of one operand: `-x`, `-(2 + 3)`.
type PrefixExpression struct {
	Token    token.Token // the operator token, for example `-`
	Operator string
	Right    Expression
}

func (pe *PrefixExpression) expressionNode()      {}
func (pe *PrefixExpression) TokenLiteral() string { return pe.Token.Literal }

// String wraps the operation in parentheses: `-x` prints as `(-x)`.
func (pe *PrefixExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(" + pe.Operator)
	if pe.Right != nil {
		out.WriteString(pe.Right.String())
	}
	out.WriteString(")")
	return out.String()
}

// InfixExpression is a binary operation: `left <operator> right`.
type InfixExpression struct {
	Token    token.Token // the operator token, for example `+`
	Left     Expression
	Operator string // the same text as Token.Literal
	Right    Expression
}

func (ie *InfixExpression) expressionNode()      {}
func (ie *InfixExpression) TokenLiteral() string { return ie.Token.Literal }

// String wraps the whole operation in parentheses, so `1 + 2 * 3` prints
// as `(1 + (2 * 3))` and makes the precedence visible.
func (ie *InfixExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	if ie.Left != nil {
		out.WriteString(ie.Left.String())
	}
	out.WriteString(" " + ie.Operator + " ")
	if ie.Right != nil {
		out.WriteString(ie.Right.String())
	}
	out.WriteString(")")
	return out.String()
}
