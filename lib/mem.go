package lib

import (
	"fmt"
	"sync"
	"time"

	"contin/interp"
)

func registerLease(h *interp.Host) {
	h.Def("with_lease", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("with_lease: id, [ttl], [hb], k"))
		}
		k := args[len(args)-1]
		id := interp.AsStr(args[0])
		hb := 1.0
		if len(args) > 3 {
			if n, ok := interp.AsNum(args[2]); ok {
				hb = n
			}
		}
		token := interp.ObjOf(map[string]interp.Value{
			"id":    interp.String(id),
			"alive": interp.Bool(true),
			"beats": interp.Number(0),
		})
		stop := make(chan struct{})
		var once sync.Once
		go func() {
			t := time.NewTicker(time.Duration(hb*50) * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					if b, ok := interp.AsNum(token.Get("beats")); ok {
						token.Fields["beats"] = interp.Number(b + 1)
					}
				}
			}
		}()
		h.Defer(func() {
			once.Do(func() {
				close(stop)
				token.Fields["alive"] = interp.Bool(false)
				h.Print("lease released", id)
			})
		})
		return h.Cont(k, token)
	})
}

func registerBorrow(h *interp.Host) {
	h.Def("borrow", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("borrow: owned, k"))
		}
		owned, k := args[0], args[len(args)-1]
		var once sync.Once
		restoreFn := func() {
			once.Do(func() { h.Print("ownership restored") })
		}
		h.Defer(restoreFn)
		restore := h.Fn("restore_ownership", func(a []interp.Value) interp.Thunk {
			restoreFn()
			rk := a[len(a)-1]
			return h.Cont(rk, owned)
		})
		return h.Apply(k, []interp.Value{owned, restore})
	})
}
