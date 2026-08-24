package interp

import (
	"fmt"
)

// Host is the Go FFI surface for libraries. Libraries may only use this API
// plus exported Value types — they never parse or desugar syntax.
type Host struct {
	VM  *VM
	Env *Env
}

func (h *Host) Def(name string, fn func(args []Value) Thunk) {
	h.Env.Set(name, &Builtin{Name: name, Fn: fn})
}

func (h *Host) Apply(fn Value, args []Value) Thunk { return h.VM.apply(fn, args) }

func (h *Host) Cont(k Value, v ...Value) Thunk {
	if len(v) == 0 {
		return h.VM.apply(k, []Value{})
	}
	if len(v) == 1 {
		return kcall(k, v[0], h.VM)
	}
	return h.VM.apply(k, v)
}

func (h *Host) Fail(err error) Thunk { return h.VM.fail(err) }

func (h *Host) Print(a ...any) {
	fmt.Fprintln(h.VM.Out, a...)
}

func (h *Host) Defer(fn func()) {
	h.VM.defers = append(h.VM.defers, fn)
}

func (h *Host) PushFail(t Thunk) { h.VM.failStack = append(h.VM.failStack, t) }
func (h *Host) PopFail() (Thunk, bool) {
	if len(h.VM.failStack) == 0 {
		return nil, false
	}
	f := h.VM.failStack[len(h.VM.failStack)-1]
	h.VM.failStack = h.VM.failStack[:len(h.VM.failStack)-1]
	return f, true
}

func (h *Host) SetRestart(v Value) { h.VM.restart = v }
func (h *Host) Restart() Value     { return h.VM.restart }

func (h *Host) RegisterState(name string, spec *Object) {
	h.VM.states[name] = spec
	if h.VM.current == "" {
		h.VM.current = name
	}
}
func (h *Host) State(name string) *Object { return h.VM.states[name] }
func (h *Host) CurrentState() string      { return h.VM.current }
func (h *Host) SetCurrentState(n string)  { h.VM.current = n }

func (h *Host) PushHandler(m map[string]Value) {
	h.VM.handlers = append(h.VM.handlers, m)
}
func (h *Host) PopHandler() {
	if len(h.VM.handlers) > 0 {
		h.VM.handlers = h.VM.handlers[:len(h.VM.handlers)-1]
	}
}
func (h *Host) LookupHandler(tag string) Value {
	for i := len(h.VM.handlers) - 1; i >= 0; i-- {
		if v, ok := h.VM.handlers[i][tag]; ok {
			return v
		}
	}
	return nil
}

func (h *Host) Enqueue(t Thunk) {
	if t != nil {
		h.VM.ready = append(h.VM.ready, t)
	}
}

func (h *Host) Dequeue() Thunk {
	if len(h.VM.ready) == 0 {
		return nil
	}
	t := h.VM.ready[0]
	h.VM.ready = h.VM.ready[1:]
	return t
}

func (h *Host) Go(t Thunk) {
	go func() {
		for t != nil && !h.VM.halted {
			t = t()
		}
	}()
}

func SplitK(args []Value) (vals []Value, k Value, ok bool) {
	if len(args) < 1 {
		return nil, nil, false
	}
	return args[:len(args)-1], args[len(args)-1], true
}

func AsNum(v Value) (float64, bool) {
	n, ok := v.(Number)
	return float64(n), ok
}

func AsStr(v Value) string { return v.String() }

func AsObj(v Value) *Object {
	o, _ := v.(*Object)
	return o
}

func AsArr(v Value) *Array {
	a, _ := v.(*Array)
	return a
}

func ObjOf(fields map[string]Value) *Object { return &Object{Fields: fields} }

func ArrOf(elems ...Value) *Array { return &Array{Elems: elems} }

func (h *Host) Fn(name string, impl func(args []Value) Thunk) *Builtin {
	return &Builtin{Name: name, Fn: impl}
}
