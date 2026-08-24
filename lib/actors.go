package lib

import (
	"fmt"

	"contin/interp"
)

func registerActors(h *interp.Host) {
	h.Env.Set("Restart", interp.ObjOf(map[string]interp.Value{
		"OneForOne":  interp.String("OneForOne"),
		"RestForOne": interp.String("RestForOne"),
	}))

	h.Def("panic", func(args []interp.Value) interp.Thunk {
		msg := interp.Value(interp.String("panic"))
		if len(args) > 0 {
			msg = args[0]
		}
		if r := h.Restart(); r != nil {
			return h.Apply(r, []interp.Value{msg})
		}
		return h.Fail(fmt.Errorf("%s", interp.AsStr(msg)))
	})

	h.Def("create_supervisor", func(args []interp.Value) interp.Thunk {
		if len(args) != 5 {
			return h.Fail(fmt.Errorf("create_supervisor: policy, max, work, ok, fault"))
		}
		maxN, _ := interp.AsNum(args[1])
		work, okFn, fault := args[2], args[3], args[4]
		retries := 0
		var restart *interp.Builtin
		restart = h.Fn("k_restart", func(a []interp.Value) interp.Thunk {
			retries++
			errv := interp.Value(interp.String("error"))
			if len(a) > 0 {
				errv = a[0]
			}
			if retries > int(maxN) {
				return h.Apply(fault, []interp.Value{errv})
			}
			h.Print("supervisor restart", retries)
			h.SetRestart(restart)
			return h.Apply(work, []interp.Value{restart, okFn})
		})
		h.SetRestart(restart)
		return h.Apply(work, []interp.Value{restart, okFn})
	})

	h.Def("fork_cont", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("fork_cont: branches..., joinK"))
		}
		joinK := args[len(args)-1]
		branches := args[:len(args)-1]
		results := make([]interp.Value, len(branches))
		var run func(int) interp.Thunk
		run = func(i int) interp.Thunk {
			if i >= len(branches) {
				return h.Apply(joinK, results)
			}
			recv := h.Fn("join_recv", func(a []interp.Value) interp.Thunk {
				if len(a) > 0 {
					results[i] = a[0]
				} else {
					results[i] = interp.Null{}
				}
				return run(i + 1)
			})
			return h.Apply(branches[i], []interp.Value{recv})
		}
		return run(0)
	})

	h.Def("evaluate_parallel_continuations", func(args []interp.Value) interp.Thunk {
		if len(args) != 4 {
			return h.Fail(fmt.Errorf("evaluate_parallel: agents, mapper, threshold, k"))
		}
		agents := interp.AsArr(args[0])
		mapper, threshold, k := args[1], args[2], args[3]
		if agents == nil {
			return h.Fail(fmt.Errorf("evaluate_parallel: agents array"))
		}
		results := make([]interp.Value, len(agents.Elems))
		var run func(int) interp.Thunk
		run = func(i int) interp.Thunk {
			if i >= len(agents.Elems) {
				return consensus(h, results, threshold, k)
			}
			recv := h.Fn("agent_recv", func(a []interp.Value) interp.Thunk {
				if len(a) > 0 {
					results[i] = a[0]
				}
				return run(i + 1)
			})
			return h.Apply(mapper, []interp.Value{agents.Elems[i], recv})
		}
		return run(0)
	})

	h.Def("register_lock_wait", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("register_lock_wait: timeout, locks, ok, deadlock"))
		}
		dead := args[len(args)-1]
		okFn := args[len(args)-2]
		timeout, _ := interp.AsNum(args[0])
		var locks interp.Value = interp.Null{}
		if len(args) > 3 {
			locks = args[1]
		}
		deadlock := timeout <= 0
		if arr := interp.AsArr(locks); arr != nil {
			for _, e := range arr.Elems {
				if e.String() == "deadlock" {
					deadlock = true
				}
			}
		}
		if deadlock {
			return h.Apply(dead, []interp.Value{interp.String("deadlock")})
		}
		return h.Apply(okFn, []interp.Value{locks})
	})

	h.Def("run_backpressure", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("run_backpressure: max, source, itemK"))
		}
		source, itemK := args[1], args[2]
		arr := interp.AsArr(source)
		if arr == nil {
			return h.Fail(fmt.Errorf("run_backpressure: source array"))
		}
		var emit func(int) interp.Thunk
		emit = func(i int) interp.Thunk {
			if i >= len(arr.Elems) {
				return nil
			}
			ack := h.Fn("k_ack", func(_ []interp.Value) interp.Thunk { return emit(i + 1) })
			return h.Apply(itemK, []interp.Value{arr.Elems[i], ack})
		}
		return emit(0)
	})

	h.Def("process_item", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("process_item: item, k"))
		}
		item, k := args[0], args[1]
		obj := interp.ObjOf(map[string]interp.Value{"value": item})
		obj.Fields["send"] = h.Fn("send", func(sargs []interp.Value) interp.Thunk {
			sk := sargs[len(sargs)-1]
			h.Print("processed", item.String())
			return h.Cont(sk, interp.Null{})
		})
		return h.Cont(k, obj)
	})
}

func consensus(h *interp.Host, results []interp.Value, threshold interp.Value, k interp.Value) interp.Thunk {
	if len(results) == 0 {
		return h.Cont(k, interp.String("no-consensus"))
	}
	counts := map[string]int{}
	var best interp.Value
	bestN := 0
	for _, r := range results {
		ans := r
		if o := interp.AsObj(r); o != nil {
			ans = o.Get("answer")
		}
		s := ans.String()
		counts[s]++
		if counts[s] > bestN {
			bestN = counts[s]
			best = ans
		}
	}
	th, ok := interp.AsNum(threshold)
	if !ok {
		th = 0.8
	}
	if float64(bestN)/float64(len(results))+1e-9 >= th {
		return h.Cont(k, best)
	}
	return h.Cont(k, interp.String("no-consensus"))
}
