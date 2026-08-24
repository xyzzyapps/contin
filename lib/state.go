package lib

import (
	"fmt"

	"contin/interp"
)

func registerState(h *interp.Host) {
	h.Def("register_state", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("register_state: name, spec, [k]"))
		}
		name := interp.AsStr(args[0])
		spec := interp.AsObj(args[1])
		if spec == nil {
			return h.Fail(fmt.Errorf("register_state: spec object"))
		}
		h.RegisterState(name, spec)
		if len(args) >= 3 {
			return h.Cont(args[len(args)-1], interp.Null{})
		}
		return nil
	})

	h.Def("transition_to", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("transition_to: target, ..., k"))
		}
		k := args[len(args)-1]
		target := interp.AsStr(args[0])
		enterArgs := args[1 : len(args)-1]
		doEnter := func() interp.Thunk {
			spec := h.State(target)
			if spec == nil {
				return h.Fail(fmt.Errorf("unknown state %s", target))
			}
			h.SetCurrentState(target)
			enter := spec.Get("enter")
			return h.Apply(enter, append(append([]interp.Value{}, enterArgs...), k))
		}
		cur := h.CurrentState()
		if cur != "" {
			if spec := h.State(cur); spec != nil {
				exit := spec.Get("exit")
				return h.Apply(exit, []interp.Value{h.Fn("after_exit", func(_ []interp.Value) interp.Thunk {
					return doEnter()
				})})
			}
		}
		return doEnter()
	})

	h.Def("emit", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("emit: event, ..., k"))
		}
		k := args[len(args)-1]
		ev := interp.AsStr(args[0])
		evArgs := args[1 : len(args)-1]
		spec := h.State(h.CurrentState())
		if spec == nil {
			return h.Fail(fmt.Errorf("emit: no current state"))
		}
		events := interp.AsObj(spec.Get("events"))
		if events == nil {
			return h.Cont(k, interp.Null{})
		}
		hand := events.Get(ev)
		if _, isNull := hand.(interp.Null); isNull {
			return h.Cont(k, interp.Null{})
		}
		return h.Apply(hand, append(append([]interp.Value{}, evArgs...), k))
	})
}
