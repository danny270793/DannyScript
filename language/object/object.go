// Package object holds the values a running program works with.
package object

import (
	"strconv"
	"strings"

	"dscript/ast"
)

// Value is anything a DannyScript expression can produce.
type Value interface {
	Inspect() string
}

type Integer struct{ Value int64 }

func (v *Integer) Inspect() string { return strconv.FormatInt(v.Value, 10) }

type Decimal struct{ Value float64 }

func (v *Decimal) Inspect() string { return strconv.FormatFloat(v.Value, 'f', -1, 64) }

type String struct{ Value string }

func (v *String) Inspect() string { return v.Value }

type Boolean struct{ Value bool }

func (v *Boolean) Inspect() string {
	if v.Value {
		return "True"
	}
	return "False"
}

// Unit is the value of a statement that gives nothing back.
type Unit struct{}

func (*Unit) Inspect() string { return "" }

// EnumType is a named set of cases, such as Country.
type EnumType struct {
	Name  string
	Cases map[string]*EnumCase
}

func (v *EnumType) Inspect() string { return v.Name }

// EnumCase is one case of an enum. Text is its text value, like "+".
type EnumCase struct {
	Type *EnumType
	Name string
	Text string
}

func (v *EnumCase) Inspect() string { return v.Name }

// StructType is a struct definition: its fields and its methods.
type StructType struct {
	Name    string
	Fields  []ast.FieldDef
	Env     *Env
	Methods map[string]*Function
}

func (v *StructType) Inspect() string { return v.Name }

// Slot is a named place that holds a value. Mutable says whether the value
// may be changed or added to.
type Slot struct {
	Value   Value
	Mutable bool
}

// Struct is one built struct. It is shared by reference, like a list.
type Struct struct {
	Type  *StructType
	Slots map[string]*Slot
}

func (v *Struct) Inspect() string { return v.Type.Name }

// List is an ordered list of values.
type List struct{ Items []Value }

func (v *List) Inspect() string {
	parts := make([]string, len(v.Items))
	for i, item := range v.Items {
		parts[i] = item.Inspect()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Map keeps its keys in the order they were added.
type Map struct {
	Keys  []Value
	Vals  []Value
	index map[string]int
}

func NewMap() *Map { return &Map{index: map[string]int{}} }

// keyOf turns a primitive value into a map key. Other values cannot be keys.
func keyOf(v Value) (string, bool) {
	switch k := v.(type) {
	case *Integer:
		return "i" + strconv.FormatInt(k.Value, 10), true
	case *Decimal:
		return "d" + strconv.FormatFloat(k.Value, 'g', -1, 64), true
	case *String:
		return "s" + k.Value, true
	case *Boolean:
		return "b" + strconv.FormatBool(k.Value), true
	}
	return "", false
}

func (m *Map) Get(key Value) (Value, bool) {
	k, ok := keyOf(key)
	if !ok {
		return nil, false
	}
	i, found := m.index[k]
	if !found {
		return nil, false
	}
	return m.Vals[i], true
}

// Set stores a value under a key. It returns false if the key is not primitive.
func (m *Map) Set(key, val Value) bool {
	k, ok := keyOf(key)
	if !ok {
		return false
	}
	if i, found := m.index[k]; found {
		m.Vals[i] = val
		return true
	}
	m.index[k] = len(m.Keys)
	m.Keys = append(m.Keys, key)
	m.Vals = append(m.Vals, val)
	return true
}

func (m *Map) Inspect() string {
	parts := make([]string, len(m.Keys))
	for i := range m.Keys {
		parts[i] = m.Keys[i].Inspect() + ": " + m.Vals[i].Inspect()
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Error is a failure. Stack says where it was made; Cause is the error it wraps.
type Error struct {
	File    string
	Line    int
	Message string
	Stack   string
	Cause   *Error
}

func (v *Error) Inspect() string { return v.Message }

// Function is a user-defined function or method.
type Function struct {
	Name string
	Def  *ast.DefineFunc
	Env  *Env
}

func (v *Function) Inspect() string { return "function " + v.Name }

// Builtin is a function written in Go. Arity -1 means any number of values.
// Constant builtins are read as values, like List.Empty, instead of called.
type Builtin struct {
	Name     string
	Arity    int
	Constant bool
	Fn       func(args []Value) Value
}

func (v *Builtin) Inspect() string { return "builtin " + v.Name }

// Namespace is a built-in library such as Stdout.
type Namespace struct {
	Name    string
	Members map[string]Value
}

func (v *Namespace) Inspect() string { return v.Name }

// FuncCtx describes the function a scope belongs to.
type FuncCtx struct {
	Fallible bool
	Self     *StructType
}

// Env is a scope: the names defined in one block, and the block around it.
type Env struct {
	Parent *Env
	Slots  map[string]*Slot
	Fn     *FuncCtx
}

// NewEnv makes a scope inside parent. A nil parent starts a new file.
func NewEnv(parent *Env) *Env {
	e := &Env{Parent: parent, Slots: map[string]*Slot{}}
	if parent != nil {
		e.Fn = parent.Fn
	}
	return e
}

// Lookup finds a name in this scope or the ones around it.
func (e *Env) Lookup(name string) (*Slot, bool) {
	for env := e; env != nil; env = env.Parent {
		if slot, ok := env.Slots[name]; ok {
			return slot, true
		}
	}
	return nil, false
}

// Defined says whether a name is already defined in this scope only.
func (e *Env) Defined(name string) bool {
	_, ok := e.Slots[name]
	return ok
}

func (e *Env) Define(name string, v Value, mutable bool) {
	e.Slots[name] = &Slot{Value: v, Mutable: mutable}
}
