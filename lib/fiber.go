package lib

import (
	"fmt"
	"sync"

	"contin/interp"
)

type fiber struct {
	id      int
	done    bool
	result  interp.Value
	waiters []interp.Value
}

type fiberSched struct {
	mu     sync.Mutex
	nextID int
	live   map[int]*fiber
}

var fiberMu sync.Mutex
var fiberByVM = map[*interp.VM]*fiberSched{}

func fibersOf(h *interp.Host) *fiberSched {
	fiberMu.Lock()
	defer fiberMu.Unlock()
	s := fiberByVM[h.VM]
	if s == nil {
		s = &fiberSched{live: map[int]*fiber{}}
		fiberByVM[h.VM] = s
	}
	return s
}

func registerFiber(h *interp.Host) {
	s := fibersOf(h)

	h.Def("spawn", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("spawn: body, k"))
		}
		body, k := args[0], args[len(args)-1]
		s.mu.Lock()
		s.nextID++
		id := s.nextID
		fb := &fiber{id: id}
		s.live[id] = fb
		s.mu.Unlock()

		done := h.Fn("fiber_done", func(a []interp.Value) interp.Thunk {
			res := interp.Value(interp.Null{})
			if len(a) > 0 {
				res = a[0]
			}
			s.mu.Lock()
			fb.done = true
			fb.result = res
			waiters := fb.waiters
			fb.waiters = nil
			s.mu.Unlock()
			for _, w := range waiters {
				h.Enqueue(h.Cont(w, res))
			}
			return h.Dequeue()
		})
		h.Enqueue(h.Apply(body, []interp.Value{done}))
		return h.Cont(k, interp.Number(id))
	})

	h.Def("yield", func(args []interp.Value) interp.Thunk {
		k := args[len(args)-1]
		h.Enqueue(h.Cont(k, interp.Null{}))
		next := h.Dequeue()
		if next == nil {
			return h.Cont(k, interp.Null{})
		}
		return next
	})

	h.Def("join", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("join: id, k"))
		}
		idF, _ := interp.AsNum(args[0])
		k := args[len(args)-1]
		id := int(idF)
		s.mu.Lock()
		fb := s.live[id]
		if fb == nil {
			s.mu.Unlock()
			return h.Fail(fmt.Errorf("join: unknown fiber %d", id))
		}
		if fb.done {
			res := fb.result
			s.mu.Unlock()
			return h.Cont(k, res)
		}
		fb.waiters = append(fb.waiters, k)
		s.mu.Unlock()
		next := h.Dequeue()
		if next == nil {
			return nil
		}
		return next
	})
}
