package lib

import (
	"fmt"

	"contin/interp"
)

func registerShadow(h *interp.Host) {
	h.Def("shadow", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("shadow: canary, primary, payload, k"))
		}
		canary, primary, payload, k := args[0], args[1], args[2], args[3]
		recv := h.Fn("primary_recv", func(a []interp.Value) interp.Thunk {
			main := interp.Value(interp.Null{})
			if len(a) > 0 {
				main = a[0]
			}
			h.Enqueue(h.Apply(canary, []interp.Value{payload, h.Fn("shadow_recv", func(s []interp.Value) interp.Thunk {
				sr := interp.Value(interp.Null{})
				if len(s) > 0 {
					sr = s[0]
				}
				if main.String() != sr.String() {
					h.Print("drift", main.String(), sr.String())
				}
				return nil
			})}))
			return h.Cont(k, main)
		})
		return h.Apply(primary, []interp.Value{payload, recv})
	})
}

func registerGC(h *interp.Host) {
	var ticks int
	h.Def("gc_safepoint", func(args []interp.Value) interp.Thunk {
		if len(args) < 1 {
			return h.Fail(fmt.Errorf("gc_safepoint: k"))
		}
		k := args[len(args)-1]
		ticks++
		if ticks%8 == 0 {
			h.Print("gc compact")
		}
		return h.Cont(k, interp.Null{})
	})
}
