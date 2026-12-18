package evaluator

import "dscript/object"

// binding is one variable: its current value and whether it may change.
type binding struct {
	value   object.Object
	mutable bool
}

// Environment is where the variables live. It is created once per REPL
// session, so a variable declared on one line can be used on the next.
type Environment struct {
	store map[string]binding
}

// NewEnvironment creates an empty environment.
func NewEnvironment() *Environment {
	return &Environment{store: map[string]binding{}}
}

// get returns the variable called name, and whether it exists.
func (e *Environment) get(name string) (binding, bool) {
	b, ok := e.store[name]
	return b, ok
}

// declare creates a new variable. The caller must check first that the name
// is free: declare itself does not look at existing names.
func (e *Environment) declare(name string, value object.Object, mutable bool) {
	e.store[name] = binding{value: value, mutable: mutable}
}

// set changes the value of an existing variable. It keeps its mutability.
// The caller must check that the variable exists and is mutable.
func (e *Environment) set(name string, value object.Object) {
	b := e.store[name]
	b.value = value
	e.store[name] = b
}
