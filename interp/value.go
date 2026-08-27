package interp

import (
	"fmt"
	"strconv"
	"strings"

	"contin/ast"
)

type Value interface {
	String() string
	Truthy() bool
}

type Null struct{}

func (Null) String() string { return "null" }
func (Null) Truthy() bool   { return false }

type Number float64

func (n Number) String() string {
	s := strconv.FormatFloat(float64(n), 'f', -1, 64)
	return s
}
func (n Number) Truthy() bool { return n != 0 }

type Bool bool

func (b Bool) String() string {
	if b {
		return "true"
	}
	return "false"
}
func (b Bool) Truthy() bool { return bool(b) }

type String string

func (s String) String() string { return string(s) }
func (s String) Truthy() bool   { return s != "" }

type Array struct {
	Elems []Value
}

func (a *Array) String() string {
	var b strings.Builder
	b.WriteByte('[')
	for i, e := range a.Elems {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(e.String())
	}
	b.WriteByte(']')
	return b.String()
}
func (a *Array) Truthy() bool { return true }

type Closure struct {
	Params []string
	Body   []ast.Stmt
	Env    *Env
}

func (c *Closure) String() string { return "[function]" }
func (c *Closure) Truthy() bool   { return true }

type Builtin struct {
	Name string
	Fn   func(args []Value) Thunk
}

func (b *Builtin) String() string { return "[builtin " + b.Name + "]" }
func (b *Builtin) Truthy() bool   { return true }

type Object struct {
	Fields map[string]Value
}

func (o *Object) String() string {
	var b strings.Builder
	b.WriteByte('{')
	first := true
	for k, v := range o.Fields {
		if !first {
			b.WriteString(", ")
		}
		first = false
		b.WriteString(k)
		b.WriteString(": ")
		b.WriteString(v.String())
	}
	b.WriteByte('}')
	return b.String()
}
func (o *Object) Truthy() bool { return true }

func (o *Object) Get(name string) Value {
	if o == nil || o.Fields == nil {
		return Null{}
	}
	if v, ok := o.Fields[name]; ok {
		return v
	}
	return Null{}
}

type Env struct {
	parent   *Env
	vars     map[string]Value
	frozen   map[string]bool
	exported map[string]bool
}

func NewEnv(parent *Env) *Env {
	return &Env{parent: parent, vars: map[string]Value{}, frozen: map[string]bool{}, exported: map[string]bool{}}
}

func (e *Env) Get(name string) (Value, bool) {
	for cur := e; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (e *Env) Set(name string, v Value) {
	e.vars[name] = v
	if e.frozen == nil {
		e.frozen = map[string]bool{}
	}
	e.frozen[name] = false
}

func (e *Env) MarkExport(name string) {
	if e.exported == nil {
		e.exported = map[string]bool{}
	}
	e.exported[name] = true
}

func (e *Env) SetConst(name string, v Value) {
	e.vars[name] = v
	if e.frozen == nil {
		e.frozen = map[string]bool{}
	}
	e.frozen[name] = true
}

func (e *Env) Assign(name string, v Value) bool {
	for cur := e; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			if cur.frozen[name] {
				return false
			}
			cur.vars[name] = v
			return true
		}
	}
	return false
}

func (e *Env) Frozen(name string) bool {
	for cur := e; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			return cur.frozen[name]
		}
	}
	return false
}

func eq(a, b Value) bool {
	switch x := a.(type) {
	case Number:
		y, ok := b.(Number)
		return ok && x == y
	case Bool:
		y, ok := b.(Bool)
		return ok && x == y
	case String:
		y, ok := b.(String)
		return ok && x == y
	case Null:
		_, ok := b.(Null)
		return ok
	default:
		return a == b
	}
}

func num(v Value) (float64, error) {
	n, ok := v.(Number)
	if !ok {
		return 0, fmt.Errorf("expected number, got %s", v.String())
	}
	return float64(n), nil
}
