//go:build js && wasm

package lib

import (
	"fmt"
	"strconv"
	"syscall/js"

	"contin/interp"
)

var jsHandles []js.Value
var jsPinned []js.Func // TinyGo GC would otherwise collect js.Func values

func wrapJS(v js.Value) *interp.Object {
	id := len(jsHandles)
	jsHandles = append(jsHandles, v)
	return interp.ObjOf(map[string]interp.Value{"_hid": interp.Number(id)})
}

func unwrapJS(v interp.Value) (js.Value, bool) {
	o := interp.AsObj(v)
	if o == nil {
		return js.Undefined(), false
	}
	n, ok := interp.AsNum(o.Get("_hid"))
	if !ok {
		return js.Undefined(), false
	}
	i := int(n)
	if i < 0 || i >= len(jsHandles) {
		return js.Undefined(), false
	}
	return jsHandles[i], true
}

func jsStrAttr(v js.Value, name string) string {
	a := v.Get(name)
	if a.IsUndefined() || a.IsNull() {
		return ""
	}
	return a.String()
}

func eventObj(ev js.Value) *interp.Object {
	target := ev.Get("target")
	color := ""
	id := ""
	size := 0.0
	if !target.IsUndefined() && !target.IsNull() {
		id = jsStrAttr(target, "id")
		if attr := target.Call("getAttribute", "data-color"); !attr.IsUndefined() && !attr.IsNull() {
			color = attr.String()
		}
		if attr := target.Call("getAttribute", "data-size"); !attr.IsUndefined() && !attr.IsNull() {
			s := attr.String()
			if n, err := strconv.ParseFloat(s, 64); err == nil {
				size = n
			}
		}
	}
	return interp.ObjOf(map[string]interp.Value{
		"type":      interp.String(jsStrAttr(ev, "type")),
		"offsetX":   interp.Number(ev.Get("offsetX").Float()),
		"offsetY":   interp.Number(ev.Get("offsetY").Float()),
		"clientX":   interp.Number(ev.Get("clientX").Float()),
		"clientY":   interp.Number(ev.Get("clientY").Float()),
		"button":    interp.Number(ev.Get("button").Float()),
		"id":        interp.String(id),
		"dataColor": interp.String(color),
		"dataSize":  interp.Number(size),
	})
}

func registerDOM(h *interp.Host) {
	vm := h.VM
	noop := &interp.Builtin{Name: "event_k", Fn: func(args []interp.Value) interp.Thunk { return nil }}

	h.Def("dom_by_id", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("dom_by_id: id, k"))
		}
		id := interp.AsStr(args[0])
		k := args[len(args)-1]
		el := js.Global().Get("document").Call("getElementById", id)
		if el.IsNull() || el.IsUndefined() {
			return h.Fail(fmt.Errorf("dom_by_id: no element %q", id))
		}
		return h.Cont(k, wrapJS(el))
	})

	h.Def("dom_create", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("dom_create: tag, k"))
		}
		tag := interp.AsStr(args[0])
		k := args[len(args)-1]
		el := js.Global().Get("document").Call("createElement", tag)
		return h.Cont(k, wrapJS(el))
	})

	h.Def("dom_append", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("dom_append: parent, child, k"))
		}
		parent, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("dom_append: parent is not a DOM handle"))
		}
		child, ok := unwrapJS(args[1])
		if !ok {
			return h.Fail(fmt.Errorf("dom_append: child is not a DOM handle"))
		}
		parent.Call("appendChild", child)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("dom_set_text", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("dom_set_text: el, text, k"))
		}
		el, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("dom_set_text: not a DOM handle"))
		}
		el.Set("textContent", interp.AsStr(args[1]))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("dom_get_value", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("dom_get_value: el, k"))
		}
		el, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("dom_get_value: not a DOM handle"))
		}
		return h.Cont(args[len(args)-1], interp.String(el.Get("value").String()))
	})

	h.Def("dom_set_attr", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("dom_set_attr: el, name, value, k"))
		}
		el, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("dom_set_attr: not a DOM handle"))
		}
		el.Call("setAttribute", interp.AsStr(args[1]), interp.AsStr(args[2]))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("dom_on", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("dom_on: el, event, handler, k"))
		}
		el, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("dom_on: not a DOM handle"))
		}
		name := interp.AsStr(args[1])
		handler := args[2]
		k := args[len(args)-1]
		fn := js.FuncOf(func(this js.Value, a []js.Value) any {
			ev := eventObj(a[0])
			var t interp.Thunk
			if cl, ok := handler.(*interp.Closure); ok && len(cl.Params) == 1 {
				t = h.Apply(handler, []interp.Value{ev})
			} else {
				t = h.Apply(handler, []interp.Value{ev, noop})
			}
			if err := vm.Pump(t); err != nil {
				js.Global().Get("console").Call("error", err.Error())
			}
			return nil
		})
		jsPinned = append(jsPinned, fn)
		el.Call("addEventListener", name, fn)
		return h.Cont(k, interp.Null{})
	})

	h.Def("canvas_get_context", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("canvas_get_context: canvas, [type], k"))
		}
		el, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("canvas_get_context: not a DOM handle"))
		}
		kind := "2d"
		k := args[len(args)-1]
		if len(args) >= 3 {
			if s, ok := args[1].(interp.String); ok {
				kind = string(s)
			}
		}
		ctx := el.Call("getContext", kind)
		return h.Cont(k, wrapJS(ctx))
	})

	h.Def("canvas_set", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("canvas_set: ctx, prop, value, k"))
		}
		ctx, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("canvas_set: not a canvas context"))
		}
		prop := interp.AsStr(args[1])
		val := args[2]
		if n, ok := interp.AsNum(val); ok {
			ctx.Set(prop, n)
		} else {
			ctx.Set(prop, interp.AsStr(val))
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_fill_rect", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok || len(args) < 6 {
			return h.Fail(fmt.Errorf("canvas_fill_rect: ctx, x, y, w, h, k"))
		}
		x, _ := interp.AsNum(args[1])
		y, _ := interp.AsNum(args[2])
		w, _ := interp.AsNum(args[3])
		ht, _ := interp.AsNum(args[4])
		ctx.Call("fillRect", x, y, w, ht)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_clear_rect", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok || len(args) < 6 {
			return h.Fail(fmt.Errorf("canvas_clear_rect: ctx, x, y, w, h, k"))
		}
		x, _ := interp.AsNum(args[1])
		y, _ := interp.AsNum(args[2])
		w, _ := interp.AsNum(args[3])
		ht, _ := interp.AsNum(args[4])
		ctx.Call("clearRect", x, y, w, ht)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_begin_path", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("canvas_begin_path: ctx, k"))
		}
		ctx.Call("beginPath")
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_move_to", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok || len(args) < 4 {
			return h.Fail(fmt.Errorf("canvas_move_to: ctx, x, y, k"))
		}
		x, _ := interp.AsNum(args[1])
		y, _ := interp.AsNum(args[2])
		ctx.Call("moveTo", x, y)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_line_to", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok || len(args) < 4 {
			return h.Fail(fmt.Errorf("canvas_line_to: ctx, x, y, k"))
		}
		x, _ := interp.AsNum(args[1])
		y, _ := interp.AsNum(args[2])
		ctx.Call("lineTo", x, y)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_stroke", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("canvas_stroke: ctx, k"))
		}
		ctx.Call("stroke")
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_arc", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok || len(args) < 7 {
			return h.Fail(fmt.Errorf("canvas_arc: ctx, x, y, r, a0, a1, k"))
		}
		x, _ := interp.AsNum(args[1])
		y, _ := interp.AsNum(args[2])
		r, _ := interp.AsNum(args[3])
		a0, _ := interp.AsNum(args[4])
		a1, _ := interp.AsNum(args[5])
		ctx.Call("arc", x, y, r, a0, a1)
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("canvas_fill", func(args []interp.Value) interp.Thunk {
		ctx, ok := unwrapJS(args[0])
		if !ok {
			return h.Fail(fmt.Errorf("canvas_fill: ctx, k"))
		}
		ctx.Call("fill")
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	alias := func(dst, src string) {
		v, ok := h.Env.Get(src)
		if ok {
			h.Env.Set(dst, v)
		}
	}
	alias("getElementById", "dom_by_id")
	alias("addEventListener", "dom_on")
	alias("getContext", "canvas_get_context")
	if v, ok := h.Env.Get("getElementById"); ok {
		h.Env.Set("document", interp.ObjOf(map[string]interp.Value{"getElementById": v}))
	}

	// Pages keep the JS event loop; halt must not freeze listeners.
	h.Def("halt", func(args []interp.Value) interp.Thunk {
		return nil
	})

	h.Def("setTimeout", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("setTimeout: fn, ms, k"))
		}
		fn, ms, k := args[0], args[1], args[len(args)-1]
		n, _ := interp.AsNum(ms)
		var wrapped js.Func
		wrapped = js.FuncOf(func(this js.Value, a []js.Value) any {
			t := applyJSHandler(h, fn, noop)
			if err := vm.Pump(t); err != nil {
				js.Global().Get("console").Call("error", err.Error())
			}
			return nil
		})
		jsPinned = append(jsPinned, wrapped)
		js.Global().Call("setTimeout", wrapped, n)
		return h.Cont(k, interp.Null{})
	})

	h.Def("requestAnimationFrame", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("requestAnimationFrame: fn, k"))
		}
		fn, k := args[0], args[len(args)-1]
		var wrapped js.Func
		wrapped = js.FuncOf(func(this js.Value, a []js.Value) any {
			t := applyJSHandler(h, fn, noop)
			if err := vm.Pump(t); err != nil {
				js.Global().Get("console").Call("error", err.Error())
			}
			return nil
		})
		jsPinned = append(jsPinned, wrapped)
		js.Global().Call("requestAnimationFrame", wrapped)
		return h.Cont(k, interp.Null{})
	})

	h.Def("fetch", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("fetch: url, k"))
		}
		url := interp.AsStr(args[0])
		k := args[len(args)-1]
		prom := js.Global().Call("fetch", url)
		prom.Call("then", js.FuncOf(func(this js.Value, a []js.Value) any {
			if len(a) == 0 {
				return nil
			}
			a[0].Call("text").Call("then", js.FuncOf(func(this js.Value, a []js.Value) any {
				text := ""
				if len(a) > 0 {
					text = a[0].String()
				}
				if err := vm.Pump(h.Cont(k, interp.String(text))); err != nil {
					js.Global().Get("console").Call("error", err.Error())
				}
				return nil
			}))
			return nil
		}))
		prom.Call("catch", js.FuncOf(func(this js.Value, a []js.Value) any {
			msg := "fetch failed"
			if len(a) > 0 {
				msg = a[0].String()
			}
			if err := vm.Pump(h.Fail(fmt.Errorf("%s", msg))); err != nil {
				js.Global().Get("console").Call("error", err.Error())
			}
			return nil
		}))
		return nil
	})
}

func applyJSHandler(h *interp.Host, handler interp.Value, noop interp.Value) interp.Thunk {
	if cl, ok := handler.(*interp.Closure); ok && len(cl.Params) == 0 {
		return h.Apply(handler, []interp.Value{})
	}
	if cl, ok := handler.(*interp.Closure); ok && len(cl.Params) == 1 {
		return h.Apply(handler, []interp.Value{noop})
	}
	return h.Apply(handler, []interp.Value{interp.Null{}, noop})
}
