package interp

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"contin/ast"
)

// Thunk is a heap-allocated tail step. The trampoline never grows the Go stack
// for language-level calls.
type Thunk func() Thunk

type VM struct {
	Out       io.Writer
	Dir       string // directory of the current file; used to resolve import paths
	Compile   func(src string) (*ast.Program, error)
	ReadFile  func(path string) ([]byte, error)
	halted    bool
	err       error
	handlers  []map[string]Value
	failStack []Thunk
	states    map[string]*Object
	current   string
	restart   Value
	plugins   []func(*Host)
	defers    []func()
	ready     []Thunk
	modules   map[string]*Module
	loading   map[string]bool
}

// DefaultCompile is set by package parser so import can re-enter the compiler.
var DefaultCompile func(src string) (*ast.Program, error)

type Module struct {
	Exports map[string]Value
}

func New() *VM {
	return &VM{
		Out:      os.Stdout,
		states:   map[string]*Object{},
		modules:  map[string]*Module{},
		loading:  map[string]bool{},
		ReadFile: os.ReadFile,
	}
}

// Plugin registers a Go FFI library. It runs after the core prelude.
func (vm *VM) Plugin(p func(*Host)) {
	vm.plugins = append(vm.plugins, p)
}

func (vm *VM) Run(prog *ast.Program) error {
	env := prelude(vm)
	h := &Host{VM: vm, Env: env}
	for _, p := range vm.plugins {
		p(h)
	}
	t := vm.evalStmts(prog.Body, env)
	return vm.Pump(t)
}

// Pump runs the trampoline starting at t, then drains the fiber queue.
// Used by Run and by host callbacks (DOM events) that re-enter Contin.
func (vm *VM) Pump(t Thunk) error {
	for !vm.halted {
		for t != nil && !vm.halted {
			t = t()
		}
		if vm.halted {
			break
		}
		if len(vm.ready) == 0 {
			break
		}
		t = vm.ready[0]
		vm.ready = vm.ready[1:]
	}
	return vm.err
}

func (vm *VM) fail(err error) Thunk {
	vm.err = err
	vm.halted = true
	return nil
}

func (vm *VM) evalStmts(stmts []ast.Stmt, env *Env) Thunk {
	if len(stmts) == 0 {
		return nil
	}
	s := stmts[0]
	rest := stmts[1:]
	switch n := s.(type) {
	case *ast.FnDecl:
		cl := &Closure{Params: n.Params, Body: n.Body, Env: env}
		env.Set(n.Name, cl)
		return func() Thunk { return vm.evalStmts(rest, env) }
	case *ast.VarStmt:
		v, err := vm.evalPure(n.Init, env)
		if err != nil {
			return vm.fail(err)
		}
		if len(n.Names) > 1 {
			arr, ok := v.(*Array)
			if !ok {
				return vm.fail(fmt.Errorf("tuple bind expected array"))
			}
			for i, name := range n.Names {
				var el Value = Null{}
				if i < len(arr.Elems) {
					el = arr.Elems[i]
				}
				if n.Const {
					env.SetConst(name, el)
				} else {
					env.Set(name, el)
				}
			}
		} else if len(n.Names) == 1 {
			if n.Const {
				env.SetConst(n.Names[0], v)
			} else {
				env.Set(n.Names[0], v)
			}
		}
		return func() Thunk { return vm.evalStmts(rest, env) }
	case *ast.AssignStmt:
		v, err := vm.evalPure(n.Value, env)
		if err != nil {
			return vm.fail(err)
		}
		if err := vm.assignPlace(n.Place, v, env); err != nil {
			return vm.fail(err)
		}
		return func() Thunk { return vm.evalStmts(rest, env) }
	case *ast.BlockStmt:
		return func() Thunk { return vm.evalStmts(append(n.Body, rest...), env) }
	case *ast.ImportStmt:
		return vm.evalImport(n, rest, env)
	case *ast.ExportStmt:
		return vm.evalExport(n, rest, env)
	case *ast.ExprStmt:
		if call, ok := n.X.(*ast.CallExpr); ok && len(rest) == 0 {
			return vm.applyCall(call, env)
		}
		_, err := vm.evalPure(n.X, env)
		if err != nil {
			return vm.fail(err)
		}
		return func() Thunk { return vm.evalStmts(rest, env) }
	default:
		return vm.fail(fmt.Errorf("unknown statement"))
	}
}

func (vm *VM) assignPlace(place ast.Expr, v Value, env *Env) error {
	switch p := place.(type) {
	case *ast.Ident:
		if !env.Assign(p.Name, v) {
			if _, ok := env.Get(p.Name); ok && env.Frozen(p.Name) {
				return fmt.Errorf("assign to const %s", p.Name)
			}
			return fmt.Errorf("undefined: %s", p.Name)
		}
		return nil
	case *ast.MemberExpr:
		x, err := vm.evalPure(p.X, env)
		if err != nil {
			return err
		}
		o, ok := x.(*Object)
		if !ok {
			return fmt.Errorf("member assign on non-object")
		}
		if o.Fields == nil {
			o.Fields = map[string]Value{}
		}
		o.Fields[p.Name] = v
		return nil
	case *ast.IndexExpr:
		x, err := vm.evalPure(p.X, env)
		if err != nil {
			return err
		}
		arr, ok := x.(*Array)
		if !ok {
			return fmt.Errorf("index assign on non-array")
		}
		iv, err := vm.evalPure(p.Index, env)
		if err != nil {
			return err
		}
		n, err := num(iv)
		if err != nil {
			return err
		}
		i := int(n)
		if i < 0 || i > len(arr.Elems) {
			return fmt.Errorf("index out of range")
		}
		if i == len(arr.Elems) {
			arr.Elems = append(arr.Elems, v)
			return nil
		}
		arr.Elems[i] = v
		return nil
	default:
		return fmt.Errorf("invalid assignment target")
	}
}

func (vm *VM) applyCall(call *ast.CallExpr, env *Env) Thunk {
	fn, err := vm.evalPure(call.Callee, env)
	if err != nil {
		return vm.fail(err)
	}
	args := make([]Value, len(call.Args))
	for i, a := range call.Args {
		v, err := vm.evalPure(a, env)
		if err != nil {
			return vm.fail(err)
		}
		args[i] = v
	}
	return vm.apply(fn, args)
}

func (vm *VM) apply(fn Value, args []Value) Thunk {
	switch f := fn.(type) {
	case *Closure:
		if len(args) != len(f.Params) {
			return vm.fail(fmt.Errorf("function expected %d args, got %d", len(f.Params), len(args)))
		}
		child := NewEnv(f.Env)
		for i, p := range f.Params {
			child.Set(p, args[i])
		}
		return func() Thunk { return vm.evalStmts(f.Body, child) }
	case *Builtin:
		return f.Fn(args)
	default:
		return vm.fail(fmt.Errorf("not a function: %s", fn.String()))
	}
}

func (vm *VM) evalPure(e ast.Expr, env *Env) (Value, error) {
	switch n := e.(type) {
	case *ast.Ident:
		v, ok := env.Get(n.Name)
		if !ok {
			return nil, fmt.Errorf("undefined: %s", n.Name)
		}
		return v, nil
	case *ast.NumberLit:
		return Number(n.Value), nil
	case *ast.StringLit:
		return String(n.Value), nil
	case *ast.BoolLit:
		return Bool(n.Value), nil
	case *ast.NullLit:
		return Null{}, nil
	case *ast.FnExpr:
		return &Closure{Params: n.Params, Body: n.Body, Env: env}, nil
	case *ast.ObjectLit:
		fields := map[string]Value{}
		for i, k := range n.Keys {
			v, err := vm.evalPure(n.Values[i], env)
			if err != nil {
				return nil, err
			}
			fields[k] = v
		}
		return &Object{Fields: fields}, nil
	case *ast.MemberExpr:
		x, err := vm.evalPure(n.X, env)
		if err != nil {
			return nil, err
		}
		o, ok := x.(*Object)
		if !ok {
			return nil, fmt.Errorf("member access on non-object")
		}
		return o.Get(n.Name), nil
	case *ast.ArrayLit:
		elems := make([]Value, len(n.Elems))
		for i, el := range n.Elems {
			v, err := vm.evalPure(el, env)
			if err != nil {
				return nil, err
			}
			elems[i] = v
		}
		return &Array{Elems: elems}, nil
	case *ast.IndexExpr:
		x, err := vm.evalPure(n.X, env)
		if err != nil {
			return nil, err
		}
		i, err := vm.evalPure(n.Index, env)
		if err != nil {
			return nil, err
		}
		arr, ok := x.(*Array)
		if !ok {
			return nil, fmt.Errorf("index of non-array")
		}
		ni, err := num(i)
		if err != nil {
			return nil, err
		}
		idx := int(ni)
		if idx < 0 || idx >= len(arr.Elems) {
			return Null{}, nil
		}
		return arr.Elems[idx], nil
	case *ast.UnaryExpr:
		x, err := vm.evalPure(n.X, env)
		if err != nil {
			return nil, err
		}
		switch n.Op {
		case "!":
			return Bool(!x.Truthy()), nil
		case "-":
			nv, err := num(x)
			if err != nil {
				return nil, err
			}
			return Number(-nv), nil
		}
	case *ast.BinaryExpr:
		l, err := vm.evalPure(n.Left, env)
		if err != nil {
			return nil, err
		}
		if n.Op == "&&" {
			if !l.Truthy() {
				return l, nil
			}
			return vm.evalPure(n.Right, env)
		}
		if n.Op == "||" {
			if l.Truthy() {
				return l, nil
			}
			return vm.evalPure(n.Right, env)
		}
		r, err := vm.evalPure(n.Right, env)
		if err != nil {
			return nil, err
		}
		return bin(n.Op, l, r)
	case *ast.CallExpr:
		return nil, fmt.Errorf("pos %d: call in value position (use var x <- f(...) or pass an explicit continuation)", n.At)
	}
	return nil, fmt.Errorf("cannot evaluate expression")
}

func bin(op string, l, r Value) (Value, error) {
	if op == "==" || op == "===" {
		return Bool(eq(l, r)), nil
	}
	if op == "!=" || op == "!==" {
		return Bool(!eq(l, r)), nil
	}
	if op == "&&" {
		if !l.Truthy() {
			return l, nil
		}
		return r, nil
	}
	if op == "||" {
		if l.Truthy() {
			return l, nil
		}
		return r, nil
	}
	if op == "+" {
		if ls, ok := l.(String); ok {
			return String(string(ls) + r.String()), nil
		}
		if rs, ok := r.(String); ok {
			return String(l.String() + string(rs)), nil
		}
	}
	ln, err := num(l)
	if err != nil {
		return nil, err
	}
	rn, err := num(r)
	if err != nil {
		return nil, err
	}
	switch op {
	case "+":
		return Number(ln + rn), nil
	case "-":
		return Number(ln - rn), nil
	case "*":
		return Number(ln * rn), nil
	case "/":
		return Number(ln / rn), nil
	case "%":
		return Number(math.Mod(ln, rn)), nil
	case "<":
		return Bool(ln < rn), nil
	case ">":
		return Bool(ln > rn), nil
	case "<=":
		return Bool(ln <= rn), nil
	case ">=":
		return Bool(ln >= rn), nil
	}
	return nil, fmt.Errorf("unknown operator %s", op)
}

func kcall(k Value, v Value, vm *VM) Thunk {
	if cl, ok := k.(*Closure); ok && len(cl.Params) == 0 {
		return vm.apply(k, []Value{})
	}
	return vm.apply(k, []Value{v})
}

func needK(args []Value, n int, name string) error {
	if len(args) != n+1 {
		return fmt.Errorf("%s: expected %d args plus continuation, got %d", name, n, len(args))
	}
	return nil
}

func prelude(vm *VM) *Env {
	env := NewEnv(nil)

	arith := func(name string, narg int, fn func([]Value) (Value, error)) *Builtin {
		return &Builtin{Name: name, Fn: func(args []Value) Thunk {
			if err := needK(args, narg, name); err != nil {
				return vm.fail(err)
			}
			v, err := fn(args[:narg])
			if err != nil {
				return vm.fail(err)
			}
			return kcall(args[narg], v, vm)
		}}
	}

	binN := func(name, op string) *Builtin {
		return arith(name, 2, func(a []Value) (Value, error) { return bin(op, a[0], a[1]) })
	}

	env.Set("add", binN("add", "+"))
	env.Set("sub", binN("sub", "-"))
	env.Set("mul", binN("mul", "*"))
	env.Set("div", binN("div", "/"))
	env.Set("mod", binN("mod", "%"))
	env.Set("eq", binN("eq", "=="))
	env.Set("ne", binN("ne", "!="))
	env.Set("lt", binN("lt", "<"))
	env.Set("gt", binN("gt", ">"))
	env.Set("le", binN("le", "<="))
	env.Set("ge", binN("ge", ">="))
	env.Set("and", binN("and", "&&"))
	env.Set("or", binN("or", "||"))

	env.Set("sqrt", arith("sqrt", 1, func(a []Value) (Value, error) {
		n, err := num(a[0])
		if err != nil {
			return nil, err
		}
		return Number(math.Sqrt(n)), nil
	}))
	env.Set("neg", arith("neg", 1, func(a []Value) (Value, error) {
		n, err := num(a[0])
		if err != nil {
			return nil, err
		}
		return Number(-n), nil
	}))
	env.Set("not", arith("not", 1, func(a []Value) (Value, error) {
		return Bool(!a[0].Truthy()), nil
	}))
	env.Set("id", arith("id", 1, func(a []Value) (Value, error) {
		return a[0], nil
	}))
	env.Set("len", arith("len", 1, func(a []Value) (Value, error) {
		switch v := a[0].(type) {
		case *Array:
			return Number(len(v.Elems)), nil
		case String:
			return Number(len(v)), nil
		default:
			return nil, fmt.Errorf("len: expected array or string")
		}
	}))
	env.Set("get", arith("get", 2, func(a []Value) (Value, error) {
		arr, ok := a[0].(*Array)
		if !ok {
			return nil, fmt.Errorf("get: expected array")
		}
		n, err := num(a[1])
		if err != nil {
			return nil, err
		}
		i := int(n)
		if i < 0 || i >= len(arr.Elems) {
			return Null{}, nil
		}
		return arr.Elems[i], nil
	}))
	env.Set("push", arith("push", 2, func(a []Value) (Value, error) {
		arr, ok := a[0].(*Array)
		if !ok {
			return nil, fmt.Errorf("push: expected array")
		}
		out := append(append([]Value{}, arr.Elems...), a[1])
		return &Array{Elems: out}, nil
	}))

	env.Set("print", &Builtin{Name: "print", Fn: func(args []Value) Thunk {
		if len(args) < 1 {
			return vm.fail(fmt.Errorf("print: missing argument"))
		}
		k := args[len(args)-1]
		for i, a := range args[:len(args)-1] {
			if i > 0 {
				fmt.Fprint(vm.Out, " ")
			}
			fmt.Fprint(vm.Out, a.String())
		}
		fmt.Fprintln(vm.Out)
		return kcall(k, Null{}, vm)
	}})

	env.Set("halt", &Builtin{Name: "halt", Fn: func(args []Value) Thunk {
		for i := len(vm.defers) - 1; i >= 0; i-- {
			vm.defers[i]()
		}
		vm.defers = nil
		vm.halted = true
		return nil
	}})

	// callcc(f, k) applies f(jump) where jump is a multi-shot aborting
	// continuation: jump(v) delivers v to k and discards any extra
	// continuation the desugarer attached (Scheme call/cc abort).
	env.Set("callcc", &Builtin{Name: "callcc", Fn: func(args []Value) Thunk {
		if err := needK(args, 1, "callcc"); err != nil {
			return vm.fail(err)
		}
		f, k := args[0], args[1]
		jump := &Builtin{Name: "continuation", Fn: func(a []Value) Thunk {
			var v Value = Null{}
			if len(a) > 0 {
				v = a[0]
			}
			return kcall(k, v, vm)
		}}
		return vm.apply(f, []Value{jump})
	}})

	env.Set("if", &Builtin{Name: "if", Fn: func(args []Value) Thunk {
		if len(args) < 2 {
			return vm.fail(fmt.Errorf("if: cond, then, else"))
		}
		thenFn := args[1]
		var elseFn Value
		if len(args) >= 3 {
			elseFn = args[2]
		}
		if args[0].Truthy() {
			return vm.apply(thenFn, []Value{})
		}
		if elseFn != nil {
			if _, ok := elseFn.(*Closure); ok {
				return vm.apply(elseFn, []Value{})
			}
			if _, ok := elseFn.(*Builtin); ok {
				return vm.apply(elseFn, []Value{})
			}
		}
		return nil
	}})

	return env
}

func (vm *VM) evalExport(n *ast.ExportStmt, rest []ast.Stmt, env *Env) Thunk {
	switch d := n.Inner.(type) {
	case *ast.FnDecl:
		cl := &Closure{Params: d.Params, Body: d.Body, Env: env}
		env.Set(d.Name, cl)
		env.MarkExport(d.Name)
		return func() Thunk { return vm.evalStmts(rest, env) }
	case *ast.VarStmt:
		v, err := vm.evalPure(d.Init, env)
		if err != nil {
			return vm.fail(err)
		}
		if len(d.Names) == 1 {
			if d.Const {
				env.SetConst(d.Names[0], v)
			} else {
				env.Set(d.Names[0], v)
			}
			env.MarkExport(d.Names[0])
		} else {
			arr, ok := v.(*Array)
			if !ok {
				return vm.fail(fmt.Errorf("tuple bind expected array"))
			}
			for i, name := range d.Names {
				var el Value = Null{}
				if i < len(arr.Elems) {
					el = arr.Elems[i]
				}
				if d.Const {
					env.SetConst(name, el)
				} else {
					env.Set(name, el)
				}
				env.MarkExport(name)
			}
		}
		return func() Thunk { return vm.evalStmts(rest, env) }
	default:
		return vm.evalStmts(append([]ast.Stmt{n.Inner}, rest...), env)
	}
}

func (vm *VM) evalImport(n *ast.ImportStmt, rest []ast.Stmt, env *Env) Thunk {
	mod, err := vm.loadModule(n.Path)
	if err != nil {
		return vm.fail(err)
	}
	if n.Alias != "" {
		fields := map[string]Value{}
		for k, v := range mod.Exports {
			fields[k] = v
		}
		env.Set(n.Alias, &Object{Fields: fields})
		return func() Thunk { return vm.evalStmts(rest, env) }
	}
	names := n.Names
	if len(names) == 0 {
		for k := range mod.Exports {
			names = append(names, k)
		}
	}
	for _, name := range names {
		v, ok := mod.Exports[name]
		if !ok {
			return vm.fail(fmt.Errorf("import: %s has no export %s", n.Path, name))
		}
		env.Set(name, v)
	}
	return func() Thunk { return vm.evalStmts(rest, env) }
}

func (vm *VM) loadModule(spec string) (*Module, error) {
	abs, err := vm.resolve(spec)
	if err != nil {
		return nil, err
	}
	if m, ok := vm.modules[abs]; ok {
		if vm.loading[abs] {
			return nil, fmt.Errorf("import cycle: %s", spec)
		}
		return m, nil
	}
	read := vm.ReadFile
	if read == nil {
		read = os.ReadFile
	}
	src, err := read(abs)
	if err != nil {
		return nil, err
	}
	comp := vm.Compile
	if comp == nil {
		comp = DefaultCompile
	}
	if comp == nil {
		return nil, fmt.Errorf("import: compiler not registered")
	}
	prog, err := comp(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", spec, err)
	}
	vm.modules[abs] = &Module{Exports: map[string]Value{}}
	vm.loading[abs] = true
	oldDir := vm.Dir
	vm.Dir = filepath.Dir(abs)
	env := prelude(vm)
	h := &Host{VM: vm, Env: env}
	for _, p := range vm.plugins {
		p(h)
	}
	if err := vm.Pump(vm.evalStmts(prog.Body, env)); err != nil {
		vm.Dir = oldDir
		delete(vm.loading, abs)
		delete(vm.modules, abs)
		return nil, err
	}
	if vm.halted && vm.err == nil {
		vm.Dir = oldDir
		delete(vm.loading, abs)
		delete(vm.modules, abs)
		vm.halted = false
		return nil, fmt.Errorf("import %s: module called halt", spec)
	}
	vm.Dir = oldDir
	delete(vm.loading, abs)
	ex := map[string]Value{}
	for name := range env.exported {
		if v, ok := env.Get(name); ok {
			ex[name] = v
		}
	}
	m := &Module{Exports: ex}
	vm.modules[abs] = m
	return m, nil
}

func (vm *VM) resolve(spec string) (string, error) {
	dir := vm.Dir
	if dir == "" {
		dir = "."
	}
	p := spec
	if !filepath.IsAbs(spec) {
		p = filepath.Join(dir, spec)
	}
	p = filepath.Clean(p)
	read := vm.ReadFile
	if read == nil {
		read = os.ReadFile
	}
	if _, err := read(p); err != nil {
		return "", fmt.Errorf("import %q: %w", spec, err)
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs, nil
	}
	return p, nil
}
