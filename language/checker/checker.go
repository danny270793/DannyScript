// Package checker finds mistakes that can be seen without running a program:
// imports that do not exist, unknown names, fields and methods, names defined
// twice, and changes to values that are not mutable.
package checker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"dscript/ast"
	"dscript/diag"
	"dscript/evaluator"
	"dscript/lexer"
	"dscript/parser"
)

type structInfo struct {
	name    string
	fields  map[string]ast.FieldDef
	order   []string
	methods map[string]bool
}

// symbol is what the checker knows about a name.
type symbol struct {
	kind    string // "library", "function", "struct", "enum", "value"
	mutable bool
	members map[string]bool // library members or enum cases
	info    *structInfo     // for a struct, or a value holding one
}

type scope struct {
	parent *scope
	names  map[string]*symbol
}

func (s *scope) child() *scope { return &scope{parent: s, names: map[string]*symbol{}} }

func (s *scope) lookup(name string) *symbol {
	for ; s != nil; s = s.parent {
		if found, ok := s.names[name]; ok {
			return found
		}
	}
	return nil
}

type checker struct {
	dir       string
	lines     []string
	libraries map[string]map[string]map[string]bool
	methods   map[string][]string // struct name to its methods, in this file
	problems  []diag.Error
}

// Check returns every problem found in a parsed program. path is the file the
// source belongs to; modules are looked up next to it.
func Check(path, source string, prog *ast.Block) []diag.Error {
	c := &checker{
		dir:       filepath.Dir(path),
		lines:     strings.Split(source, "\n"),
		libraries: evaluator.Libraries(),
		methods:   methodsOf(prog),
	}
	c.block(prog, (&scope{}).child())
	return c.problems
}

func methodsOf(prog *ast.Block) map[string][]string {
	out := map[string][]string{}
	for _, s := range prog.Stmts {
		if f, ok := s.(*ast.DefineFunc); ok && f.ForType != "" {
			out[f.ForType] = append(out[f.ForType], f.Name)
		}
	}
	return out
}

// report records a problem, underlining word where it appears on the line.
func (c *checker) report(line int, word, help, format string, args ...any) {
	e := diag.Error{Line: max(line, 1), Column: 1, Length: 1, Help: help, Msg: fmt.Sprintf(format, args...)}
	if line >= 1 && line <= len(c.lines) {
		text := strings.TrimRight(c.lines[line-1], " \r")
		trimmed := strings.TrimLeft(text, " ")
		e.Column, e.Length = len(text)-len(trimmed)+1, len(trimmed)
		if word != "" {
			pattern := regexp.MustCompile(`(^|[^A-Za-z0-9_])(` + regexp.QuoteMeta(word) + `)($|[^A-Za-z0-9_])`)
			if at := pattern.FindStringSubmatchIndex(text); at != nil {
				e.Column, e.Length = at[4]+1, len(word)
			}
		}
	}
	c.problems = append(c.problems, e)
}

func (c *checker) define(s *scope, line int, name string, sym *symbol) {
	if _, ok := s.names[name]; ok {
		c.report(line, name, "", "%s is already defined in this block", name)
	}
	s.names[name] = sym
}

func (c *checker) block(b *ast.Block, s *scope) {
	for _, stmt := range b.Stmts {
		c.stmt(stmt, s)
	}
}

func (c *checker) stmt(stmt ast.Stmt, s *scope) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		c.expr(n.E, s)
	case *ast.Import:
		c.imports(n, s)
	case *ast.DefineVar:
		c.expr(n.Value, s)
		sym := &symbol{kind: "value", mutable: n.Mutable}
		if t := n.Type; t != nil && !t.Fallible {
			sym.info = structNamed(s, t.Name)
		} else if made, ok := n.Value.(*ast.NewCall); ok {
			sym.info = structNamed(s, made.Type)
		}
		c.define(s, n.Line, n.Name, sym)
	case *ast.DefineEnum:
		cases := map[string]bool{}
		for _, e := range n.Cases {
			cases[e.Name] = true
		}
		c.define(s, n.Line, n.Name, &symbol{kind: "enum", members: cases})
	case *ast.DefineStruct:
		info := newStruct(n, c.methods[n.Name])
		for _, f := range n.Fields {
			if f.Default != nil {
				c.expr(f.Default, s)
			}
		}
		c.define(s, n.Line, n.Name, &symbol{kind: "struct", info: info})
	case *ast.DefineFunc:
		c.function(n, s)
	case *ast.Change:
		c.expr(n.Value, s)
		c.expr(n.Target, s)
		c.mutable(n.Target, s, n.Line)
	case *ast.Add:
		c.expr(n.Value, s)
		target := n.Target
		if at, ok := target.(*ast.Index); ok {
			c.expr(at.Key, s)
			target = at.Object
		}
		c.expr(target, s)
		c.mutable(target, s, n.Line)
	case *ast.Exit:
		if n.Value != nil {
			c.expr(n.Value, s)
		}
	case *ast.If:
		c.expr(n.Cond, s)
		c.block(n.Then, s.child())
		if n.Else != nil {
			c.block(n.Else, s.child())
		}
	case *ast.Loop:
		if n.While != nil {
			c.expr(n.While, s)
		}
		c.block(n.Body, s.child())
	case *ast.ForEach:
		c.expr(n.Iter, s)
		if n.RangeEnd != nil {
			c.expr(n.RangeEnd, s)
		}
		inner := s.child()
		inner.names[n.Name] = &symbol{kind: "value"}
		c.block(n.Body, inner)
	}
}

func newStruct(n *ast.DefineStruct, methods []string) *structInfo {
	info := &structInfo{name: n.Name, fields: map[string]ast.FieldDef{}, methods: map[string]bool{}}
	for _, f := range n.Fields {
		info.fields[f.Name] = f
		info.order = append(info.order, f.Name)
	}
	for _, m := range methods {
		info.methods[m] = true
	}
	return info
}

func structNamed(s *scope, name string) *structInfo {
	if sym := s.lookup(name); sym != nil && sym.kind == "struct" {
		return sym.info
	}
	return nil
}

func (c *checker) function(n *ast.DefineFunc, s *scope) {
	inner := s.child()
	if n.ForType == "" {
		// Defined first, so a function can call itself.
		c.define(s, n.Line, n.Name, &symbol{kind: "function"})
	} else {
		owner := structNamed(s, n.ForType)
		if owner == nil {
			c.report(n.Line, n.ForType, "", "%s is not a struct that is defined above", n.ForType)
		}
		inner.names["self"] = &symbol{kind: "value", info: owner}
	}
	for _, p := range n.Params {
		sym := &symbol{kind: "value"}
		if !p.Type.Fallible {
			sym.info = structNamed(s, p.Type.Name)
		}
		inner.names[p.Name] = sym
	}
	c.block(n.Body, inner)
}

func (c *checker) imports(n *ast.Import, s *scope) {
	switch {
	case strings.HasPrefix(n.Path, "provider/"):
		c.report(n.Line, "", "", "installed packages are not supported yet: %s", n.Path)
		c.unknown(n, s)
	case strings.HasPrefix(n.Path, "system/"):
		library, ok := c.libraries[n.Path]
		if !ok {
			c.report(n.Line, "", "the built-in libraries are system/io, system/filesystem and system/types", "there is no library %s", n.Path)
			c.unknown(n, s)
			return
		}
		for _, name := range n.Names {
			members, ok := library[name]
			if !ok {
				c.report(n.Line, name, "", "%s is not in %s", name, n.Path)
			}
			c.define(s, n.Line, name, &symbol{kind: "library", members: members})
		}
	default:
		c.module(n, s)
	}
}

// unknown defines the names of a failed import, so that one mistake is not
// reported again on every line that uses them.
func (c *checker) unknown(n *ast.Import, s *scope) {
	for _, name := range n.Names {
		s.names[name] = &symbol{kind: "value"}
	}
}

func (c *checker) module(n *ast.Import, s *scope) {
	source, err := os.ReadFile(filepath.Join(c.dir, n.Path+".ds"))
	if err != nil {
		c.report(n.Line, n.Path, "a module is a .ds file next to this one", "there is no module %s", n.Path)
		c.unknown(n, s)
		return
	}
	var prog *ast.Block
	toks, err := lexer.Tokenize(string(source))
	if err == nil {
		prog, err = parser.Parse(toks)
	}
	if err != nil {
		c.report(n.Line, n.Path, "", "module %s has a syntax error at %v", n.Path, err)
		c.unknown(n, s)
		return
	}
	methods := methodsOf(prog)
	exported := map[string]*symbol{}
	for _, stmt := range prog.Stmts {
		switch d := stmt.(type) {
		case *ast.DefineVar:
			exported[d.Name] = &symbol{kind: "value"}
		case *ast.DefineEnum:
			cases := map[string]bool{}
			for _, e := range d.Cases {
				cases[e.Name] = true
			}
			exported[d.Name] = &symbol{kind: "enum", members: cases}
		case *ast.DefineStruct:
			exported[d.Name] = &symbol{kind: "struct", info: newStruct(d, methods[d.Name])}
		case *ast.DefineFunc:
			if d.ForType == "" {
				exported[d.Name] = &symbol{kind: "function"}
			}
		}
	}
	for _, name := range n.Names {
		sym, ok := exported[name]
		switch {
		case !ok:
			c.report(n.Line, name, "", "%s is not defined in %s", name, n.Path)
			sym = &symbol{kind: "value"}
		case !unicode.IsUpper([]rune(name)[0]):
			c.report(n.Line, name, "start the name with a capital letter to make it public", "%s is private to %s", name, n.Path)
		}
		c.define(s, n.Line, name, sym)
	}
}

func (c *checker) mutable(target ast.Expr, s *scope, line int) {
	const help = "declare it with mutable, as in: as mutable integer"
	switch t := target.(type) {
	case *ast.Ident:
		if sym := s.lookup(t.Name); sym != nil && !sym.mutable {
			c.report(line, t.Name, help, "%s is not mutable", t.Name)
		}
	case *ast.Member:
		if info := c.structOf(t.Object, s); info != nil {
			if field, ok := info.fields[t.Name]; ok && !field.Mutable {
				c.report(line, t.Name, help, "%s is not mutable", t.Name)
			}
		}
	}
}

// structOf returns the struct an expression holds, when that is certain.
func (c *checker) structOf(e ast.Expr, s *scope) *structInfo {
	var name string
	switch n := e.(type) {
	case *ast.Ident:
		name = n.Name
	case *ast.SelfRef:
		name = "self"
	case *ast.Member:
		if owner := c.structOf(n.Object, s); owner != nil {
			if field, ok := owner.fields[n.Name]; ok {
				return structNamed(s, field.Type.Name)
			}
		}
		return nil
	default:
		return nil
	}
	if sym := s.lookup(name); sym != nil && sym.kind == "value" {
		return sym.info
	}
	return nil
}

func (c *checker) need(s *scope, name string, line int) *symbol {
	sym := s.lookup(name)
	if sym == nil {
		c.report(line, name, "a name must be defined or imported above the line that uses it", "%s is not defined", name)
	}
	return sym
}

func (c *checker) exprs(list []ast.Expr, s *scope) {
	for _, e := range list {
		c.expr(e, s)
	}
}

func (c *checker) expr(e ast.Expr, s *scope) {
	switch n := e.(type) {
	case *ast.StringLit:
		for _, p := range n.Parts {
			if p.IsExpr {
				c.expr(p.Expr, s)
			}
		}
	case *ast.Ident:
		c.need(s, n.Name, n.Line)
	case *ast.SelfRef:
		if s.lookup("self") == nil {
			c.report(n.Line, "self", "", "self can only be used inside a method")
		}
	case *ast.Member:
		c.expr(n.Object, s)
		c.member(n, s)
	case *ast.Index:
		c.expr(n.Object, s)
		c.expr(n.Key, s)
	case *ast.Unary:
		c.expr(n.Right, s)
	case *ast.Binary:
		c.expr(n.Left, s)
		c.expr(n.Right, s)
	case *ast.Or:
		c.expr(n.Left, s)
		handler := s.child()
		handler.names["error"] = &symbol{kind: "value"}
		c.expr(n.Right, handler)
	case *ast.Call:
		c.call(n, s)
		c.exprs(n.Args, s)
	case *ast.With:
		c.with(n, s)
	case *ast.NewCall:
		if sym := c.need(s, n.Type, n.Line); sym != nil && sym.info != nil && !sym.info.methods["New"] {
			c.report(n.Line, n.Type, "", "%s has no constructor New", n.Type)
		}
		c.exprs(n.Args, s)
	case *ast.Panic:
		c.expr(n.Arg, s)
	case *ast.Match:
		c.expr(n.Subject, s)
		for _, m := range n.Cases {
			c.expr(m.Value, s)
			c.expr(m.Body, s)
		}
		if n.Otherwise != nil {
			c.expr(n.Otherwise, s)
		}
	case *ast.BlockExpr:
		c.block(n.Body, s.child())
	}
}

func (c *checker) member(n *ast.Member, s *scope) {
	if info := c.structOf(n.Object, s); info != nil {
		if _, ok := info.fields[n.Name]; !ok {
			c.report(n.Line, n.Name, "", "%s has no field %s", info.name, n.Name)
		}
		return
	}
	id, ok := n.Object.(*ast.Ident)
	if !ok {
		return
	}
	sym := s.lookup(id.Name)
	if sym == nil || sym.members == nil || sym.members[n.Name] {
		return
	}
	switch sym.kind {
	case "library":
		c.report(n.Line, n.Name, "", "%s has no %s", id.Name, n.Name)
	case "enum":
		c.report(n.Line, n.Name, "", "%s has no case %s", id.Name, n.Name)
	}
}

func (c *checker) call(n *ast.Call, s *scope) {
	if n.Receiver == nil {
		if sym := c.need(s, n.Name, n.Line); sym != nil && sym.kind != "function" && sym.kind != "value" {
			c.report(n.Line, n.Name, "", "%s is not a function", n.Name)
		}
		return
	}
	c.expr(n.Receiver, s)
	if info := c.structOf(n.Receiver, s); info != nil {
		if !info.methods[n.Name] {
			c.report(n.Line, n.Name, "", "%s has no method %s", info.name, n.Name)
		}
		return
	}
	if id, ok := n.Receiver.(*ast.Ident); ok {
		if sym := s.lookup(id.Name); sym != nil && sym.kind == "library" && sym.members != nil && !sym.members[n.Name] {
			c.report(n.Line, n.Name, "", "%s has no %s", id.Name, n.Name)
		}
	}
}

func (c *checker) with(n *ast.With, s *scope) {
	if n.Name == "Error" {
		c.exprs(n.Args, s)
		return
	}
	sym := c.need(s, n.Name, n.Line)
	if sym == nil || sym.info == nil || sym.kind != "struct" {
		return
	}
	// The values come as name and value pairs; only the values are expressions.
	given := map[string]bool{}
	for i := 0; i+1 < len(n.Args); i += 2 {
		if id, ok := n.Args[i].(*ast.Ident); ok {
			given[id.Name] = true
			if _, found := sym.info.fields[id.Name]; !found {
				c.report(n.Line, id.Name, "", "%s has no field %s", n.Name, id.Name)
			}
		}
		c.expr(n.Args[i+1], s)
	}
	for _, name := range sym.info.order {
		if !given[name] && sym.info.fields[name].Default == nil {
			c.report(n.Line, n.Name, "", "%s needs a value for %s", n.Name, name)
		}
	}
}
