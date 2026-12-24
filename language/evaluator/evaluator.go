// Package evaluator runs a parsed DannyScript program.
package evaluator

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"dscript/ast"
	"dscript/diag"
	"dscript/lexer"
	"dscript/object"
	"dscript/parser"
)

// These are not errors in the program. They are how a function returns,
// how a loop exits or restarts, and how a panic stops the program. They
// travel up the Go stack as panics and are caught where they belong.
type returnSignal struct{ value object.Value }
type loopSignal struct{ restart bool }
type panicSignal struct{ err *object.Error }

type frame struct {
	name string
	line int
}

// Interp runs one program.
type Interp struct {
	file    string
	stdout  io.Writer
	stderr  io.Writer
	stdin   *bufio.Reader
	system  map[string]map[string]object.Value
	modules map[string]*object.Env
	frames  []frame
	line    int
}

// New prepares an interpreter for the file at path.
func New(path string, stdout, stderr io.Writer, stdin io.Reader) *Interp {
	in := &Interp{
		file:    path,
		stdout:  stdout,
		stderr:  stderr,
		stdin:   bufio.NewReader(stdin),
		modules: map[string]*object.Env{},
	}
	in.system = in.builtins()
	return in
}

// Run executes the program and returns the process exit code.
func (in *Interp) Run(prog *ast.Block) (code int) {
	env := object.NewEnv(nil)
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		switch s := r.(type) {
		case *panicSignal:
			in.reportPanic(s.err)
			code = 1
		case *loopSignal:
			fmt.Fprintln(in.stderr, "panic: exit loop or restart loop used outside a loop")
			code = 1
		case *returnSignal:
			code = 0
		default:
			panic(r)
		}
	}()
	in.execBlock(prog, env)
	return 0
}

// reportPanic shows the line where the error was made, then the stack.
func (in *Interp) reportPanic(e *object.Error) {
	src, err := os.ReadFile(e.File)
	if err != nil || e.Line < 1 {
		fmt.Fprintf(in.stderr, "panic: %s\n%s\n", e.Message, e.Stack)
		return
	}
	column, length := 1, 1
	if lines := strings.Split(string(src), "\n"); e.Line <= len(lines) {
		text := strings.TrimRight(lines[e.Line-1], " \r")
		trimmed := strings.TrimLeft(text, " ")
		column, length = len(text)-len(trimmed)+1, len(trimmed)
	}
	diag.Print(in.stderr, e.File, string(src), diag.Error{Kind: "panic", Msg: e.Message, Line: e.Line, Column: column, Length: length})
	fmt.Fprintf(in.stderr, "stack:\n%s\n", e.Stack)
}

// fail makes a panic with the given message at a line. Use it as panic(in.fail(...)).
func (in *Interp) fail(line int, format string, args ...any) *panicSignal {
	return &panicSignal{err: in.newError(fmt.Sprintf(format, args...), line)}
}

func (in *Interp) newError(msg string, line int) *object.Error {
	if line == 0 {
		line = in.line
	}
	return &object.Error{Message: msg, Stack: in.stackText(line), File: in.file, Line: line}
}

func (in *Interp) stackText(line int) string {
	if line == 0 {
		line = in.line
	}
	var lines []string
	pos := line
	for k := len(in.frames) - 1; k >= -1; k-- {
		name := "main"
		if k >= 0 {
			name = in.frames[k].name
		}
		lines = append(lines, fmt.Sprintf("  at %s (%s:%d)", name, in.file, pos))
		if k >= 0 {
			pos = in.frames[k].line
		}
	}
	return strings.Join(lines, "\n")
}

func (in *Interp) execBlock(b *ast.Block, env *object.Env) object.Value {
	var last object.Value = &object.Unit{}
	for _, s := range b.Stmts {
		last = in.exec(s, env)
	}
	return last
}

func (in *Interp) exec(s ast.Stmt, env *object.Env) object.Value {
	switch n := s.(type) {
	case *ast.ExprStmt:
		return in.eval(n.E, env)
	case *ast.DefineVar:
		in.defineVar(n, env)
	case *ast.DefineEnum:
		in.defineEnum(n, env)
	case *ast.DefineStruct:
		in.declare(env, n.Name, &object.StructType{Name: n.Name, Fields: n.Fields, Env: env, Methods: map[string]*object.Function{}}, false, n.Line)
	case *ast.DefineFunc:
		in.defineFunc(n, env)
	case *ast.Import:
		in.importNames(n, env)
	case *ast.Add:
		in.addTo(n, env)
	case *ast.Change:
		in.changeTo(n, env)
	case *ast.Exit:
		switch n.Kind {
		case "loop":
			panic(&loopSignal{})
		case "function":
			panic(&returnSignal{value: &object.Unit{}})
		}
		panic(&returnSignal{value: in.eval(n.Value, env)})
	case *ast.Restart:
		panic(&loopSignal{restart: true})
	case *ast.If:
		in.ifStmt(n, env)
	case *ast.Loop:
		in.loopStmt(n, env)
	case *ast.ForEach:
		in.forEach(n, env)
	default:
		panic(in.fail(0, "unknown statement"))
	}
	return &object.Unit{}
}

func (in *Interp) declare(env *object.Env, name string, v object.Value, mutable bool, line int) {
	if env.Defined(name) {
		panic(in.fail(line, "%s is already defined in this block", name))
	}
	env.Define(name, v, mutable)
}

func (in *Interp) defineVar(n *ast.DefineVar, env *object.Env) {
	v := in.eval(n.Value, env)
	if e, ok := v.(*object.Error); ok && (n.Type == nil || !n.Type.Fallible) {
		// A failure that nobody handled goes to the caller if this function can
		// return an error. Otherwise it stops the program.
		if env.Fn != nil && env.Fn.Fallible {
			panic(&returnSignal{value: e})
		}
		panic(&panicSignal{err: e})
	}
	in.declare(env, n.Name, v, n.Mutable, n.Line)
}

func (in *Interp) defineEnum(n *ast.DefineEnum, env *object.Env) {
	et := &object.EnumType{Name: n.Name, Cases: map[string]*object.EnumCase{}}
	for _, c := range n.Cases {
		et.Cases[c.Name] = &object.EnumCase{Type: et, Name: c.Name, Text: c.Text}
	}
	in.declare(env, n.Name, et, false, n.Line)
}

func (in *Interp) defineFunc(n *ast.DefineFunc, env *object.Env) {
	fn := &object.Function{Name: n.Name, Def: n, Env: env}
	if n.ForType == "" {
		in.declare(env, n.Name, fn, false, n.Line)
		return
	}
	slot, ok := env.Lookup(n.ForType)
	if !ok {
		panic(in.fail(n.Line, "%s is not defined", n.ForType))
	}
	st, ok := slot.Value.(*object.StructType)
	if !ok {
		panic(in.fail(n.Line, "methods can only be defined for a struct, and %s is not one", n.ForType))
	}
	st.Methods[n.Name] = fn
}

func (in *Interp) importNames(n *ast.Import, env *object.Env) {
	if strings.HasPrefix(n.Path, "provider/") {
		panic(in.fail(n.Line, "installed packages are not supported yet: %s", n.Path))
	}
	if strings.HasPrefix(n.Path, "system/") {
		members, ok := in.system[n.Path]
		if !ok {
			panic(in.fail(n.Line, "there is no library %s", n.Path))
		}
		for _, name := range n.Names {
			v, ok := members[name]
			if !ok {
				panic(in.fail(n.Line, "%s is not in %s", name, n.Path))
			}
			in.declare(env, name, v, false, n.Line)
		}
		return
	}
	mod := in.loadModule(n.Path, n.Line)
	for _, name := range n.Names {
		if !isPublic(name) {
			panic(in.fail(n.Line, "%s is private to %s and cannot be imported", name, n.Path))
		}
		slot, ok := mod.Slots[name]
		if !ok {
			panic(in.fail(n.Line, "%s is not defined in %s", name, n.Path))
		}
		in.declare(env, name, slot.Value, false, n.Line)
	}
}

// loadModule runs another .ds file once and returns its top-level scope.
// Modules are looked up next to the file that imports them.
func (in *Interp) loadModule(path string, line int) *object.Env {
	file := filepath.Join(filepath.Dir(in.file), path+".ds")
	if env, ok := in.modules[file]; ok {
		return env
	}
	src, err := os.ReadFile(file)
	if err != nil {
		panic(in.fail(line, "cannot open module %s", path))
	}
	toks, err := lexer.Tokenize(string(src))
	if err != nil {
		panic(in.fail(line, "%s: %v", file, err))
	}
	prog, err := parser.Parse(toks)
	if err != nil {
		if problem, ok := err.(diag.Error); ok {
			diag.Print(in.stderr, file, string(src), problem)
		}
		panic(in.fail(line, "module %s has a syntax error", path))
	}
	env := object.NewEnv(nil)
	in.modules[file] = env
	saved := in.file
	in.file = file
	in.execBlock(prog, env)
	in.file = saved
	return env
}

// slotOf finds the place a change or add writes to: a name, or a field.
func (in *Interp) slotOf(e ast.Expr, env *object.Env, line int) *object.Slot {
	switch n := e.(type) {
	case *ast.Ident:
		slot, ok := env.Lookup(n.Name)
		if !ok {
			panic(in.fail(line, "%s is not defined", n.Name))
		}
		return slot
	case *ast.Member:
		obj := in.eval(n.Object, env)
		st, ok := obj.(*object.Struct)
		if !ok {
			panic(in.fail(line, "%s has no fields", obj.Inspect()))
		}
		slot, ok := st.Slots[n.Name]
		if !ok {
			panic(in.fail(line, "%s has no field %s", st.Type.Name, n.Name))
		}
		in.checkPrivate(st.Type, n.Name, env, line)
		return slot
	}
	panic(in.fail(line, "only a name or a field can be changed or added to"))
}

func (in *Interp) needMutable(slot *object.Slot, e ast.Expr, line int) {
	if !slot.Mutable {
		panic(in.fail(line, "%s is not mutable; declare it with mutable to change it", nameOf(e)))
	}
}

func nameOf(e ast.Expr) string {
	switch n := e.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.Member:
		return n.Name
	}
	return "this value"
}

func (in *Interp) changeTo(n *ast.Change, env *object.Env) {
	v := in.eval(n.Value, env)
	slot := in.slotOf(n.Target, env, n.Line)
	in.needMutable(slot, n.Target, n.Line)
	slot.Value = v
}

func (in *Interp) addTo(n *ast.Add, env *object.Env) {
	v := in.eval(n.Value, env)
	if ix, ok := n.Target.(*ast.Index); ok {
		slot := in.slotOf(ix.Object, env, n.Line)
		in.needMutable(slot, ix.Object, n.Line)
		key := in.eval(ix.Key, env)
		m, ok := slot.Value.(*object.Map)
		if !ok {
			panic(in.fail(n.Line, "at with add needs a map"))
		}
		if !m.Set(key, v) {
			panic(in.fail(n.Line, "a map key must be a whole number, a decimal, text or a boolean"))
		}
		return
	}
	slot := in.slotOf(n.Target, env, n.Line)
	in.needMutable(slot, n.Target, n.Line)
	list, ok := slot.Value.(*object.List)
	if !ok {
		panic(in.fail(n.Line, "add puts a value in a list; use at to put one in a map"))
	}
	list.Items = append(list.Items, v)
}

func (in *Interp) ifStmt(n *ast.If, env *object.Env) {
	if in.boolean(in.eval(n.Cond, env), n.Line) {
		in.execBlock(n.Then, object.NewEnv(env))
	} else if n.Else != nil {
		in.execBlock(n.Else, object.NewEnv(env))
	}
}

func (in *Interp) loopStmt(n *ast.Loop, env *object.Env) {
	for {
		if n.While != nil && !in.boolean(in.eval(n.While, env), n.Line) {
			return
		}
		sig := in.runLoopBody(n.Body, object.NewEnv(env))
		if sig != nil && !sig.restart {
			return
		}
	}
}

func (in *Interp) forEach(n *ast.ForEach, env *object.Env) {
	if n.RangeEnd != nil {
		from := in.integer(in.eval(n.Iter, env), n.Line)
		to := in.integer(in.eval(n.RangeEnd, env), n.Line)
		for k := from; k <= to; k++ {
			if in.iterate(n, env, &object.Integer{Value: k}) {
				return
			}
		}
		return
	}
	list, ok := in.eval(n.Iter, env).(*object.List)
	if !ok {
		panic(in.fail(n.Line, "for each needs a list or a range"))
	}
	for k := 0; k < len(list.Items); k++ {
		if in.iterate(n, env, list.Items[k]) {
			return
		}
	}
}

// iterate runs one round of a for each. It returns true when the loop must stop.
func (in *Interp) iterate(n *ast.ForEach, env *object.Env, v object.Value) bool {
	inner := object.NewEnv(env)
	inner.Define(n.Name, v, false)
	sig := in.runLoopBody(n.Body, inner)
	return sig != nil && !sig.restart
}

// runLoopBody runs a loop body. It catches exit loop and restart loop, and
// returns them; anything else keeps going up.
func (in *Interp) runLoopBody(body *ast.Block, env *object.Env) (sig *loopSignal) {
	defer func() {
		if r := recover(); r != nil {
			s, ok := r.(*loopSignal)
			if !ok {
				panic(r)
			}
			sig = s
		}
	}()
	in.execBlock(body, env)
	return nil
}

// runBody runs a function body and returns the value of exit with.
func (in *Interp) runBody(body *ast.Block, env *object.Env) (result object.Value) {
	defer func() {
		if r := recover(); r != nil {
			s, ok := r.(*returnSignal)
			if !ok {
				panic(r)
			}
			result = s.value
		}
	}()
	in.execBlock(body, env)
	return &object.Unit{}
}

func (in *Interp) eval(e ast.Expr, env *object.Env) object.Value {
	switch n := e.(type) {
	case *ast.IntLit:
		return &object.Integer{Value: n.Value}
	case *ast.DecimalLit:
		return &object.Decimal{Value: n.Value}
	case *ast.BoolLit:
		return &object.Boolean{Value: n.Value}
	case *ast.StringLit:
		var sb strings.Builder
		for _, p := range n.Parts {
			if p.IsExpr {
				sb.WriteString(in.eval(p.Expr, env).Inspect())
			} else {
				sb.WriteString(p.Text)
			}
		}
		return &object.String{Value: sb.String()}
	case *ast.Ident:
		slot, ok := env.Lookup(n.Name)
		if !ok {
			panic(in.fail(n.Line, "%s is not defined", n.Name))
		}
		return slot.Value
	case *ast.SelfRef:
		slot, ok := env.Lookup("self")
		if !ok {
			panic(in.fail(n.Line, "self can only be used inside a method"))
		}
		return slot.Value
	case *ast.Member:
		return in.member(in.eval(n.Object, env), n.Name, env, n.Line)
	case *ast.Index:
		return in.index(in.eval(n.Object, env), in.eval(n.Key, env), n.Line)
	case *ast.Unary:
		return in.unary(n, env)
	case *ast.Binary:
		return in.binary(n, env)
	case *ast.Or:
		return in.or(n, env)
	case *ast.Call:
		return in.call(n, env)
	case *ast.With:
		return in.with(n, env)
	case *ast.NewCall:
		return in.newCall(n, env)
	case *ast.Panic:
		v := in.eval(n.Arg, env)
		if err, ok := v.(*object.Error); ok {
			panic(&panicSignal{err: err})
		}
		panic(in.fail(n.Line, "%s", v.Inspect()))
	case *ast.Match:
		return in.match(n, env)
	case *ast.BlockExpr:
		return in.execBlock(n.Body, object.NewEnv(env))
	}
	panic(in.fail(0, "unknown expression"))
}

func (in *Interp) member(obj object.Value, name string, env *object.Env, line int) object.Value {
	switch o := obj.(type) {
	case *object.Struct:
		slot, ok := o.Slots[name]
		if !ok {
			panic(in.fail(line, "%s has no field %s", o.Type.Name, name))
		}
		in.checkPrivate(o.Type, name, env, line)
		return slot.Value
	case *object.EnumType:
		c, ok := o.Cases[name]
		if !ok {
			panic(in.fail(line, "%s has no case %s", o.Name, name))
		}
		return c
	case *object.EnumCase:
		if name == "Text" {
			return &object.String{Value: o.Text}
		}
	case *object.Namespace:
		v, ok := o.Members[name]
		if !ok {
			panic(in.fail(line, "%s has no %s", o.Name, name))
		}
		if b, ok := v.(*object.Builtin); ok && b.Constant {
			return b.Fn(nil)
		}
		return v
	case *object.Error:
		switch name {
		case "Message":
			return &object.String{Value: o.Message}
		case "Stack":
			return &object.String{Value: o.Stack}
		case "HasCause":
			return &object.Boolean{Value: o.Cause != nil}
		case "Cause":
			if o.Cause == nil {
				panic(in.fail(line, "this error has no cause; check HasCause first"))
			}
			return o.Cause
		case "IsOk":
			return &object.Boolean{Value: false}
		case "Error":
			return o
		case "Value":
			panic(in.fail(line, "this result holds an error; check IsOk before reading Value"))
		}
		panic(in.fail(line, "an error has no %s", name))
	}
	// Any other value is a result that holds a value.
	switch name {
	case "IsOk":
		return &object.Boolean{Value: true}
	case "Value":
		return obj
	case "Error":
		panic(in.fail(line, "this result holds a value; check IsOk before reading Error"))
	}
	panic(in.fail(line, "%s has no %s", obj.Inspect(), name))
}

func isPublic(name string) bool {
	if name == "" {
		return false
	}
	return unicode.IsUpper([]rune(name)[0])
}

// checkPrivate stops access to a lowercase name from outside its struct.
func (in *Interp) checkPrivate(st *object.StructType, name string, env *object.Env, line int) {
	if isPublic(name) || (env.Fn != nil && env.Fn.Self == st) {
		return
	}
	panic(in.fail(line, "%s is private to %s", name, st.Name))
}

func (in *Interp) index(obj, key object.Value, line int) object.Value {
	switch o := obj.(type) {
	case *object.List:
		i, ok := key.(*object.Integer)
		if !ok {
			panic(in.fail(line, "a list is read with a whole number"))
		}
		idx := int(i.Value)
		if idx < 0 {
			idx += len(o.Items)
		}
		if idx < 0 || idx >= len(o.Items) {
			return in.newError(fmt.Sprintf("index %d is out of range", i.Value), line)
		}
		return o.Items[idx]
	case *object.Map:
		v, ok := o.Get(key)
		if !ok {
			return in.newError(fmt.Sprintf("there is no value for %s", key.Inspect()), line)
		}
		return v
	}
	panic(in.fail(line, "only a list or a map can be read with at"))
}

func (in *Interp) unary(n *ast.Unary, env *object.Env) object.Value {
	v := in.eval(n.Right, env)
	if n.Op == "not" {
		return &object.Boolean{Value: !in.boolean(v, n.Line)}
	}
	switch x := v.(type) {
	case *object.Integer:
		return &object.Integer{Value: -x.Value}
	case *object.Decimal:
		return &object.Decimal{Value: -x.Value}
	}
	panic(in.fail(n.Line, "minus needs a number"))
}

func (in *Interp) binary(n *ast.Binary, env *object.Env) object.Value {
	left := in.eval(n.Left, env)
	if n.Op == "and" {
		if !in.boolean(left, n.Line) {
			return &object.Boolean{Value: false}
		}
		return &object.Boolean{Value: in.boolean(in.eval(n.Right, env), n.Line)}
	}
	right := in.eval(n.Right, env)
	switch n.Op {
	case "equals":
		return &object.Boolean{Value: valuesEqual(left, right)}
	case "less":
		return &object.Boolean{Value: in.compare(left, right, n.Line) < 0}
	case "greater":
		return &object.Boolean{Value: in.compare(left, right, n.Line) > 0}
	}
	return in.arithmetic(n.Op, left, right, n.Line)
}

func (in *Interp) arithmetic(op string, l, r object.Value, line int) object.Value {
	if ls, ok := l.(*object.String); ok && op == "+" {
		if rs, ok := r.(*object.String); ok {
			return &object.String{Value: ls.Value + rs.Value}
		}
	}
	li, lok := l.(*object.Integer)
	ri, rok := r.(*object.Integer)
	if lok && rok {
		switch op {
		case "+":
			return &object.Integer{Value: li.Value + ri.Value}
		case "-":
			return &object.Integer{Value: li.Value - ri.Value}
		case "*":
			return &object.Integer{Value: li.Value * ri.Value}
		case "/":
			if ri.Value == 0 {
				return in.newError("cannot divide by zero", line)
			}
			return &object.Integer{Value: li.Value / ri.Value}
		}
	}
	lf, lnum := number(l)
	rf, rnum := number(r)
	if !lnum || !rnum {
		panic(in.fail(line, "%s needs numbers", op))
	}
	switch op {
	case "+":
		return &object.Decimal{Value: lf + rf}
	case "-":
		return &object.Decimal{Value: lf - rf}
	case "*":
		return &object.Decimal{Value: lf * rf}
	case "/":
		if rf == 0 {
			return in.newError("cannot divide by zero", line)
		}
		return &object.Decimal{Value: lf / rf}
	}
	panic(in.fail(line, "unknown operator %s", op))
}

func number(v object.Value) (float64, bool) {
	switch x := v.(type) {
	case *object.Integer:
		return float64(x.Value), true
	case *object.Decimal:
		return x.Value, true
	}
	return 0, false
}

func (in *Interp) compare(l, r object.Value, line int) int {
	if li, ok := l.(*object.Integer); ok {
		if ri, ok := r.(*object.Integer); ok {
			switch {
			case li.Value < ri.Value:
				return -1
			case li.Value > ri.Value:
				return 1
			}
			return 0
		}
	}
	if ls, ok := l.(*object.String); ok {
		if rs, ok := r.(*object.String); ok {
			return strings.Compare(ls.Value, rs.Value)
		}
	}
	lf, lok := number(l)
	rf, rok := number(r)
	if lok && rok {
		switch {
		case lf < rf:
			return -1
		case lf > rf:
			return 1
		}
		return 0
	}
	panic(in.fail(line, "only numbers or text can be compared"))
}

func valuesEqual(a, b object.Value) bool {
	if lf, ok := number(a); ok {
		rf, ok := number(b)
		return ok && lf == rf
	}
	switch x := a.(type) {
	case *object.String:
		y, ok := b.(*object.String)
		return ok && x.Value == y.Value
	case *object.Boolean:
		y, ok := b.(*object.Boolean)
		return ok && x.Value == y.Value
	case *object.EnumCase:
		y, ok := b.(*object.EnumCase)
		return ok && x.Type == y.Type && x.Name == y.Name
	}
	return a == b
}

func (in *Interp) boolean(v object.Value, line int) bool {
	b, ok := v.(*object.Boolean)
	if !ok {
		panic(in.fail(line, "expected True or False, found %s", v.Inspect()))
	}
	return b.Value
}

func (in *Interp) integer(v object.Value, line int) int64 {
	i, ok := v.(*object.Integer)
	if !ok {
		panic(in.fail(line, "expected a whole number, found %s", v.Inspect()))
	}
	return i.Value
}

// or handles an error on the left. For a boolean on the left it is logic.
// For any other value, the value is kept.
func (in *Interp) or(n *ast.Or, env *object.Env) object.Value {
	left := in.eval(n.Left, env)
	switch l := left.(type) {
	case *object.Error:
		handler := object.NewEnv(env)
		handler.Define("error", l, false)
		return in.eval(n.Right, handler)
	case *object.Boolean:
		if l.Value {
			return l
		}
		return in.eval(n.Right, env)
	}
	return left
}

func (in *Interp) match(n *ast.Match, env *object.Env) object.Value {
	subject := in.eval(n.Subject, env)
	for _, c := range n.Cases {
		if valuesEqual(subject, in.eval(c.Value, env)) {
			return in.eval(c.Body, env)
		}
	}
	if n.Otherwise != nil {
		return in.eval(n.Otherwise, env)
	}
	panic(in.fail(n.Line, "no when matched %s and there is no otherwise", subject.Inspect()))
}

func (in *Interp) call(n *ast.Call, env *object.Env) object.Value {
	in.line = n.Line
	if n.Receiver == nil {
		slot, ok := env.Lookup(n.Name)
		if !ok {
			panic(in.fail(n.Line, "%s is not defined", n.Name))
		}
		return in.invoke(slot.Value, nil, in.evalArgs(n.Args, env), n.Name, n.Line)
	}
	recv := in.eval(n.Receiver, env)
	switch r := recv.(type) {
	case *object.Namespace:
		m, ok := r.Members[n.Name]
		if !ok {
			panic(in.fail(n.Line, "%s has no %s", r.Name, n.Name))
		}
		return in.invoke(m, nil, in.evalArgs(n.Args, env), n.Name, n.Line)
	case *object.Struct:
		fn, ok := r.Type.Methods[n.Name]
		if !ok {
			panic(in.fail(n.Line, "%s has no method %s", r.Type.Name, n.Name))
		}
		in.checkPrivate(r.Type, n.Name, env, n.Line)
		return in.invoke(fn, r, in.evalArgs(n.Args, env), n.Name, n.Line)
	}
	panic(in.fail(n.Line, "%s cannot be called", recv.Inspect()))
}

func (in *Interp) evalArgs(args []ast.Expr, env *object.Env) []object.Value {
	out := make([]object.Value, len(args))
	for i, a := range args {
		out[i] = in.eval(a, env)
	}
	return out
}

func (in *Interp) invoke(callee, self object.Value, args []object.Value, name string, line int) object.Value {
	switch f := callee.(type) {
	case *object.Function:
		return in.callFunction(f, self, args, name, line)
	case *object.Builtin:
		if f.Arity >= 0 && len(args) != f.Arity {
			panic(in.fail(line, "%s takes %d value(s), got %d", name, f.Arity, len(args)))
		}
		return f.Fn(args)
	}
	panic(in.fail(line, "%s is not a function", name))
}

func (in *Interp) callFunction(fn *object.Function, self object.Value, args []object.Value, name string, line int) object.Value {
	if len(args) != len(fn.Def.Params) {
		panic(in.fail(line, "%s takes %d value(s), got %d", name, len(fn.Def.Params), len(args)))
	}
	env := object.NewEnv(fn.Env)
	ctx := &object.FuncCtx{Fallible: fn.Def.Returns != nil && fn.Def.Returns.Fallible}
	if s, ok := self.(*object.Struct); ok {
		ctx.Self = s.Type
		env.Define("self", s, false)
	}
	env.Fn = ctx
	for i, p := range fn.Def.Params {
		env.Define(p.Name, args[i], false)
	}
	in.frames = append(in.frames, frame{name: name, line: line})
	defer func() { in.frames = in.frames[:len(in.frames)-1] }()
	return in.runBody(fn.Def.Body, env)
}

// with builds a struct from "Name value" pairs, or makes an Error.
func (in *Interp) with(n *ast.With, env *object.Env) object.Value {
	in.line = n.Line
	if n.Name == "Error" {
		if len(n.Args) < 1 || len(n.Args) > 2 {
			panic(in.fail(n.Line, "Error takes a text and an optional error to wrap"))
		}
		msg, ok := in.eval(n.Args[0], env).(*object.String)
		if !ok {
			panic(in.fail(n.Line, "Error needs a text message"))
		}
		e := in.newError(msg.Value, n.Line)
		if len(n.Args) == 2 {
			cause, ok := in.eval(n.Args[1], env).(*object.Error)
			if !ok {
				panic(in.fail(n.Line, "the error to wrap must be an error"))
			}
			e.Cause = cause
		}
		return e
	}
	slot, ok := env.Lookup(n.Name)
	if !ok {
		panic(in.fail(n.Line, "%s is not defined", n.Name))
	}
	st, ok := slot.Value.(*object.StructType)
	if !ok {
		panic(in.fail(n.Line, "%s is not a struct; call takes a function", n.Name))
	}
	return in.construct(st, n.Args, env, n.Line)
}

func (in *Interp) construct(st *object.StructType, args []ast.Expr, env *object.Env, line int) object.Value {
	if len(args)%2 != 0 {
		panic(in.fail(line, "%s is built with a name and a value for each field", st.Name))
	}
	given := map[string]ast.Expr{}
	for i := 0; i < len(args); i += 2 {
		id, ok := args[i].(*ast.Ident)
		if !ok {
			panic(in.fail(line, "expected a field name for %s", st.Name))
		}
		given[id.Name] = args[i+1]
	}
	s := &object.Struct{Type: st, Slots: map[string]*object.Slot{}}
	for _, f := range st.Fields {
		var v object.Value
		if expr, ok := given[f.Name]; ok {
			v = in.eval(expr, env)
			delete(given, f.Name)
		} else if f.Default != nil {
			v = in.eval(f.Default, st.Env)
		} else {
			panic(in.fail(line, "%s needs a value for %s", st.Name, f.Name))
		}
		s.Slots[f.Name] = &object.Slot{Value: v, Mutable: f.Mutable}
	}
	for name := range given {
		panic(in.fail(line, "%s has no field %s", st.Name, name))
	}
	return s
}

func (in *Interp) newCall(n *ast.NewCall, env *object.Env) object.Value {
	in.line = n.Line
	slot, ok := env.Lookup(n.Type)
	if !ok {
		panic(in.fail(n.Line, "%s is not defined", n.Type))
	}
	st, ok := slot.Value.(*object.StructType)
	if !ok {
		panic(in.fail(n.Line, "%s is not a struct", n.Type))
	}
	fn, ok := st.Methods["New"]
	if !ok {
		panic(in.fail(n.Line, "%s has no constructor New", st.Name))
	}
	return in.callFunction(fn, nil, in.evalArgs(n.Args, env), "New", n.Line)
}

// builtins lists the libraries that "from system/..." can import.
func (in *Interp) builtins() map[string]map[string]object.Value {
	writer := func(w io.Writer) map[string]object.Value {
		return map[string]object.Value{
			"PrintLine": &object.Builtin{Name: "PrintLine", Arity: -1, Fn: func(args []object.Value) object.Value {
				parts := make([]string, len(args))
				for i, a := range args {
					parts[i] = a.Inspect()
				}
				fmt.Fprintln(w, strings.Join(parts, " "))
				return &object.Unit{}
			}},
			"PrintError": &object.Builtin{Name: "PrintError", Arity: 1, Fn: func(args []object.Value) object.Value {
				if e, ok := args[0].(*object.Error); ok {
					fmt.Fprintf(w, "error: %s\n%s\n", e.Message, e.Stack)
				} else {
					fmt.Fprintln(w, args[0].Inspect())
				}
				return &object.Unit{}
			}},
		}
	}
	namespace := func(name string, members map[string]object.Value) object.Value {
		return &object.Namespace{Name: name, Members: members}
	}
	return map[string]map[string]object.Value{
		"system/io": {
			"Stdout": namespace("Stdout", writer(in.stdout)),
			"Stderr": namespace("Stderr", writer(in.stderr)),
			"Stdin": namespace("Stdin", map[string]object.Value{
				"ReadLine": &object.Builtin{Name: "ReadLine", Arity: 1, Fn: func(args []object.Value) object.Value {
					fmt.Fprint(in.stdout, args[0].Inspect())
					line, err := in.stdin.ReadString('\n')
					if err != nil && line == "" {
						return in.newError("the input is closed", 0)
					}
					return &object.String{Value: strings.TrimRight(line, "\r\n")}
				}},
			}),
		},
		"system/filesystem": {
			"File": fileType,
			"Directory": namespace("Directory", map[string]object.Value{
				"GetFilesAndFolders": &object.Builtin{Name: "GetFilesAndFolders", Arity: 1, Fn: func(args []object.Value) object.Value {
					folder := args[0].Inspect()
					entries, err := os.ReadDir(folder)
					if err != nil {
						return in.newError(err.Error(), 0)
					}
					list := &object.List{}
					for _, entry := range entries {
						info, err := entry.Info()
						if err != nil {
							return in.newError(err.Error(), 0)
						}
						size := int64(0)
						if !entry.IsDir() {
							size = info.Size()
						}
						list.Items = append(list.Items, newFile(entry.Name(), folder, size, entry.IsDir()))
					}
					return list
				}},
			}),
		},
		"system/types": {
			"Integer": namespace("Integer", map[string]object.Value{
				"fromString": &object.Builtin{Name: "fromString", Arity: 1, Fn: func(args []object.Value) object.Value {
					text := args[0].Inspect()
					n, err := strconv.ParseInt(text, 10, 64)
					if err != nil {
						return in.newError(fmt.Sprintf("%q is not a whole number", text), 0)
					}
					return &object.Integer{Value: n}
				}},
			}),
			"List": namespace("List", map[string]object.Value{
				"Empty": &object.Builtin{Name: "Empty", Arity: 0, Constant: true, Fn: func([]object.Value) object.Value {
					return &object.List{}
				}},
			}),
			"Map": namespace("Map", map[string]object.Value{
				"Empty": &object.Builtin{Name: "Empty", Arity: 0, Constant: true, Fn: func([]object.Value) object.Value {
					return object.NewMap()
				}},
			}),
		},
	}
}

// fileType is the struct every entry of GetFilesAndFolders is built from.
var fileType = &object.StructType{
	Name: "File",
	Fields: []ast.FieldDef{
		{Name: "Name", Type: &ast.TypeRef{Name: "string"}},
		{Name: "Parent", Type: &ast.TypeRef{Name: "string"}},
		{Name: "Size", Type: &ast.TypeRef{Name: "integer"}},
		{Name: "IsFolder", Type: &ast.TypeRef{Name: "boolean"}},
	},
	Methods: map[string]*object.Function{},
}

// newFile builds one File. Size is in bytes; a folder has size 0.
func newFile(name, parent string, size int64, isFolder bool) *object.Struct {
	return &object.Struct{Type: fileType, Slots: map[string]*object.Slot{
		"Name":     {Value: &object.String{Value: name}},
		"Parent":   {Value: &object.String{Value: parent}},
		"Size":     {Value: &object.Integer{Value: size}},
		"IsFolder": {Value: &object.Boolean{Value: isFolder}},
	}}
}
