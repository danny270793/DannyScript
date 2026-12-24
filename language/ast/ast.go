// Package ast describes the shape of a parsed DannyScript program.
package ast

// Expr is anything that has a value.
type Expr interface{ expr() }

// Stmt is anything that runs but may not have a value.
type Stmt interface{ stmt() }

// Block is a run of statements. Its value is the value of its last statement.
type Block struct {
	Stmts []Stmt
}

// TypeRef is a type as written: integer, list of Country, Map of K and V,
// or any of those followed by "or Error".
type TypeRef struct {
	Name     string
	Args     []*TypeRef
	Mutable  bool
	Fallible bool
}

// Expressions.

type IntLit struct{ Value int64 }
type DecimalLit struct{ Value float64 }
type BoolLit struct{ Value bool }

type StringLit struct{ Parts []StrPart }

// StrPart is a piece of a string. Expr is set when IsExpr is true.
type StrPart struct {
	Text   string
	Expr   Expr
	IsExpr bool
}

type Ident struct {
	Name string
	Line int
}

type SelfRef struct{ Line int }

type Member struct {
	Object Expr
	Name   string
	Line   int
}

type Index struct {
	Object Expr
	Key    Expr
	Line   int
}

type Unary struct {
	Op    string
	Right Expr
	Line  int
}

type Binary struct {
	Op    string // "+", "-", "*", "/", "equals", "less", "greater", "and"
	Left  Expr
	Right Expr
	Line  int
}

// Or is "left or right". It handles an error on the left, or it is logic
// when the left side is a boolean.
type Or struct {
	Left  Expr
	Right Expr
	Line  int
}

// Call runs a function. Receiver is nil for "call F", and set for "from X call F".
type Call struct {
	Receiver Expr
	Name     string
	Args     []Expr
	Line     int
}

// With builds a struct from name and value pairs, or makes an Error.
type With struct {
	Name string
	Args []Expr
	Line int
}

// NewCall runs the constructor New of a struct: "New Person with ...".
type NewCall struct {
	Type string
	Args []Expr
	Line int
}

type Panic struct {
	Arg  Expr
	Line int
}

type Match struct {
	Subject   Expr
	Cases     []MatchCase
	Otherwise Expr
	Line      int
}

type MatchCase struct {
	Value Expr
	Body  Expr
}

// BlockExpr is an indented block used where a value is expected.
type BlockExpr struct{ Body *Block }

// Statements.

type ExprStmt struct{ E Expr }

type DefineVar struct {
	Name    string
	Mutable bool
	Type    *TypeRef
	Value   Expr
	Line    int
}

type EnumCase struct {
	Name string
	Text string
}

type DefineEnum struct {
	Name  string
	Cases []EnumCase
	Line  int
}

type FieldDef struct {
	Name    string
	Mutable bool
	Type    *TypeRef
	Default Expr
}

type DefineStruct struct {
	Name   string
	Fields []FieldDef
	Line   int
}

type Param struct {
	Name string
	Type *TypeRef
}

// DefineFunc is a function, or a method when ForType is set.
type DefineFunc struct {
	Name    string
	ForType string
	Params  []Param
	Returns *TypeRef
	Body    *Block
	Line    int
}

type Import struct {
	Path  string
	Names []string
	Line  int
}

type Add struct {
	Value  Expr
	Target Expr
	Line   int
}

type Change struct {
	Target Expr
	Value  Expr
	Line   int
}

// Exit leaves a function or a loop. Kind is "value", "function" or "loop".
type Exit struct {
	Kind  string
	Value Expr
	Line  int
}

type Restart struct{ Line int }

type If struct {
	Cond Expr
	Then *Block
	Else *Block
	Line int
}

// Loop is "loop while" (While set) or "loop forever" (While nil).
type Loop struct {
	While Expr
	Body  *Block
	Line  int
}

// ForEach runs over a list, or over a range when RangeEnd is set.
type ForEach struct {
	Name     string
	Iter     Expr
	RangeEnd Expr
	Body     *Block
	Line     int
}

func (*IntLit) expr()     {}
func (*DecimalLit) expr() {}
func (*BoolLit) expr()    {}
func (*StringLit) expr()  {}
func (*Ident) expr()      {}
func (*SelfRef) expr()    {}
func (*Member) expr()     {}
func (*Index) expr()      {}
func (*Unary) expr()      {}
func (*Binary) expr()     {}
func (*Or) expr()         {}
func (*Call) expr()       {}
func (*With) expr()       {}
func (*NewCall) expr()    {}
func (*Panic) expr()      {}
func (*Match) expr()      {}
func (*BlockExpr) expr()  {}

func (*ExprStmt) stmt()     {}
func (*DefineVar) stmt()    {}
func (*DefineEnum) stmt()   {}
func (*DefineStruct) stmt() {}
func (*DefineFunc) stmt()   {}
func (*Import) stmt()       {}
func (*Add) stmt()          {}
func (*Change) stmt()       {}
func (*Exit) stmt()         {}
func (*Restart) stmt()      {}
func (*If) stmt()           {}
func (*Loop) stmt()         {}
func (*ForEach) stmt()      {}
