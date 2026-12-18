// Package evaluator runs the tree the parser built and produces values.
//
// Every error it finds (undefined variable, assignment to a constant, division
// by zero...) is returned as a diag.Error, with the position of the token
// that caused it, so the REPL can point at it the same way it points at
// syntax errors.
package evaluator

import (
	"fmt"
	"math"

	"dscript/ast"
	"dscript/diag"
	"dscript/object"
	"dscript/token"
)

// Eval runs a node and returns its value.
//
// Statements that do not produce a value (declarations and assignments)
// return nil. A program returns the value of its last statement that has one.
func Eval(node ast.Node, env *Environment) (object.Object, error) {
	switch node := node.(type) {

	case *ast.Program:
		var result object.Object
		for _, stmt := range node.Statements {
			value, err := Eval(stmt, env)
			if err != nil {
				return nil, err // stop at the first runtime error
			}
			if value != nil {
				result = value
			}
		}
		return result, nil

	case *ast.ExpressionStatement:
		return Eval(node.Expression, env)

	case *ast.IntegerLiteral:
		return &object.Integer{Value: node.Value}, nil

	case *ast.Identifier:
		b, ok := env.get(node.Value)
		if !ok {
			return nil, errorAt(node.Token, "undefined variable '%s'", node.Value)
		}
		return b.value, nil

	case *ast.InfixExpression:
		return evalInfix(node, env)

	case *ast.PrefixExpression:
		return evalPrefix(node, env)

	case *ast.DeclarationStatement:
		return nil, evalDeclaration(node, env)

	case *ast.AssignStatement:
		return nil, evalAssignment(node, env)
	}

	return nil, fmt.Errorf("evaluator: unknown node %T", node)
}

// evalDeclaration handles `x: [mut] <type> <- <value>`.
func evalDeclaration(node *ast.DeclarationStatement, env *Environment) error {
	name := node.Name.Value

	if _, exists := env.get(name); exists {
		return errorAt(node.Name.Token, "'%s' is already declared", name)
	}

	// Only `int` exists as a type for now. Any other name is an error.
	if object.Type(node.Type.Value) != object.INTEGER_TYPE {
		return errorAt(node.Type.Token, "unknown type '%s'", node.Type.Value)
	}

	value, err := Eval(node.Value, env)
	if err != nil {
		return err
	}
	if err := checkType(node.Type.Value, value, node.Type.Token); err != nil {
		return err
	}

	env.declare(name, value, node.Mutable)
	return nil
}

// evalAssignment handles `x <- <value>`, which is only allowed for variables
// that were declared with `mut`.
func evalAssignment(node *ast.AssignStatement, env *Environment) error {
	name := node.Name.Value

	b, ok := env.get(name)
	if !ok {
		return errorAt(node.Name.Token, "undefined variable '%s'", name)
	}
	if !b.mutable {
		return errorAt(node.Name.Token,
			"cannot assign to '%s', it was declared without 'mut'", name)
	}

	value, err := Eval(node.Value, env)
	if err != nil {
		return err
	}
	if err := checkType(string(b.value.Type()), value, node.Name.Token); err != nil {
		return err
	}

	env.set(name, value)
	return nil
}

// checkType makes sure a value has the type the variable was declared with.
// Right now every value is an int, so this can only fail once more types
// exist. It is here so the rule is already in place when they do.
func checkType(want string, value object.Object, at token.Token) error {
	if string(value.Type()) != want {
		return errorAt(at, "expected %s, got %s", want, value.Type())
	}
	return nil
}

// evalPrefix runs `<op><operand>`. The only prefix operator is `-`.
func evalPrefix(node *ast.PrefixExpression, env *Environment) (object.Object, error) {
	right, err := Eval(node.Right, env)
	if err != nil {
		return nil, err
	}

	operand, ok := right.(*object.Integer)
	if !ok {
		return nil, errorAt(node.Token, "operator '%s' needs an integer, got %s", node.Operator, right.Type())
	}

	// -MinInt64 is the one negation that does not fit in an int64.
	if operand.Value == math.MinInt64 {
		return nil, errorAt(node.Token, "integer overflow")
	}
	return &object.Integer{Value: -operand.Value}, nil
}

// evalInfix runs `left <op> right` on two integers.
func evalInfix(node *ast.InfixExpression, env *Environment) (object.Object, error) {
	left, err := Eval(node.Left, env)
	if err != nil {
		return nil, err
	}
	right, err := Eval(node.Right, env)
	if err != nil {
		return nil, err
	}

	l, lok := left.(*object.Integer)
	r, rok := right.(*object.Integer)
	if !lok || !rok {
		return nil, errorAt(node.Token, "operator '%s' needs two integers, got %s and %s",
			node.Operator, left.Type(), right.Type())
	}

	switch node.Operator {
	case "+":
		v, ok := addInt(l.Value, r.Value)
		if !ok {
			return nil, errorAt(node.Token, "integer overflow")
		}
		return &object.Integer{Value: v}, nil
	case "-":
		v, ok := subInt(l.Value, r.Value)
		if !ok {
			return nil, errorAt(node.Token, "integer overflow")
		}
		return &object.Integer{Value: v}, nil
	case "*":
		v, ok := mulInt(l.Value, r.Value)
		if !ok {
			return nil, errorAt(node.Token, "integer overflow")
		}
		return &object.Integer{Value: v}, nil
	case "/":
		if r.Value == 0 {
			return nil, errorAt(node.Token, "division by zero")
		}
		v, ok := divInt(l.Value, r.Value)
		if !ok {
			return nil, errorAt(node.Token, "integer overflow")
		}
		return &object.Integer{Value: v}, nil
	}

	return nil, errorAt(node.Token, "unknown operator '%s'", node.Operator)
}

// errorAt builds a diag.Error that points at a token.
func errorAt(tok token.Token, format string, args ...any) error {
	return diag.Error{
		Msg:    fmt.Sprintf(format, args...),
		Line:   tok.Line,
		Column: tok.Column,
		Length: len(tok.Literal),
	}
}
