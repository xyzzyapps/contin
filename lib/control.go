package lib

import (
	"fmt"

	"contin/interp"
)

func registerControl(h *interp.Host) {
	h.Def("while", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("while: test, body, k"))
		}
		test, body, k := args[0], args[1], args[len(args)-1]
		var loop func() interp.Thunk
		loop = func() interp.Thunk {
			recv := h.Fn("while_test", func(a []interp.Value) interp.Thunk {
				b := interp.Value(interp.Bool(false))
				if len(a) > 0 {
					b = a[0]
				}
				if b.Truthy() {
					return h.Apply(body, []interp.Value{h.Fn("while_next", func(_ []interp.Value) interp.Thunk { return loop() })})
				}
				return h.Cont(k, interp.Null{})
			})
			return h.Apply(test, []interp.Value{recv})
		}
		return loop()
	})

	h.Def("foreach", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("foreach: arr, body, k"))
		}
		arr := interp.AsArr(args[0])
		body, k := args[1], args[len(args)-1]
		if arr == nil {
			return h.Fail(fmt.Errorf("foreach: expected array"))
		}
		var walk func(int) interp.Thunk
		walk = func(i int) interp.Thunk {
			if i >= len(arr.Elems) {
				return h.Cont(k, interp.Null{})
			}
			next := h.Fn("foreach_next", func(_ []interp.Value) interp.Thunk { return walk(i + 1) })
			return h.Apply(body, []interp.Value{arr.Elems[i], next})
		}
		return walk(0)
	})

	h.Def("try_match", func(args []interp.Value) interp.Thunk {
		if len(args) != 4 {
			return h.Fail(fmt.Errorf("try_match: val, tag, ok, fail"))
		}
		val, tagV, okFn, failFn := args[0], args[1], args[2], args[3]
		obj := interp.AsObj(val)
		if obj != nil && obj.Get("tag").String() == interp.AsStr(tagV) {
			return h.Apply(okFn, []interp.Value{val})
		}
		return h.Apply(failFn, []interp.Value{})
	})

	h.Def("fail", func(args []interp.Value) interp.Thunk {
		f, ok := h.PopFail()
		if !ok {
			return h.Fail(fmt.Errorf("fail: no choice to backtrack"))
		}
		return f
	})

	h.Def("choice", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("choice: arr, k"))
		}
		arr := interp.AsArr(args[0])
		k := args[len(args)-1]
		if arr == nil {
			return h.Fail(fmt.Errorf("choice: expected array"))
		}
		var try func(int) interp.Thunk
		try = func(i int) interp.Thunk {
			if i >= len(arr.Elems) {
				f, ok := h.PopFail()
				if !ok {
					return nil
				}
				return f
			}
			h.PushFail(func() interp.Thunk { return try(i + 1) })
			return h.Apply(k, []interp.Value{arr.Elems[i]})
		}
		return try(0)
	})

	h.Def("perform", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("perform: tag, payload..., resume"))
		}
		tag := interp.AsStr(args[0])
		resume := args[len(args)-1]
		payload := args[1 : len(args)-1]
		handler := h.LookupHandler(tag)
		if handler == nil {
			return h.Fail(fmt.Errorf("unhandled effect %s", tag))
		}
		return h.Apply(handler, append(append([]interp.Value{}, payload...), resume))
	})

	h.Def("with_handler", func(args []interp.Value) interp.Thunk {
		if len(args) != 3 {
			return h.Fail(fmt.Errorf("with_handler: handlers, body, k"))
		}
		obj := interp.AsObj(args[0])
		body, k := args[1], args[2]
		if obj == nil {
			return h.Fail(fmt.Errorf("with_handler: expected object"))
		}
		table := map[string]interp.Value{}
		for key, v := range obj.Fields {
			table[key] = v
		}
		h.PushHandler(table)
		done := h.Fn("handler_done", func(a []interp.Value) interp.Thunk {
			h.PopHandler()
			v := interp.Value(interp.Null{})
			if len(a) > 0 {
				v = a[0]
			}
			return h.Cont(k, v)
		})
		return h.Apply(body, []interp.Value{done})
	})

	h.Def("with_resource", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("with_resource: res, body, k"))
		}
		res, body, k := args[0], args[1], args[len(args)-1]
		h.Defer(func() { h.Print("closed", res.String()) })
		return h.Apply(body, []interp.Value{res, k})
	})

	h.Def("open_file", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("open_file: path, k"))
		}
		path, k := args[0], args[len(args)-1]
		return h.Cont(k, interp.ObjOf(map[string]interp.Value{
			"path":  path,
			"bytes": interp.String("hello from " + interp.AsStr(path)),
		}))
	})

	h.Def("divide", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("divide: a, b, ok, [err]"))
		}
		a, _ := interp.AsNum(args[0])
		b, _ := interp.AsNum(args[1])
		ok := args[2]
		if b == 0 {
			if len(args) >= 4 {
				return h.Cont(args[3], interp.String("division by zero"))
			}
			return h.Fail(fmt.Errorf("division by zero"))
		}
		return h.Cont(ok, interp.Number(a/b))
	})
}
