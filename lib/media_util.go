package lib

import "contin/interp"

func argNum(v interp.Value, def float64) float64 {
	n, ok := interp.AsNum(v)
	if !ok {
		return def
	}
	return n
}

func argStr(v interp.Value) string { return interp.AsStr(v) }

func lastK(args []interp.Value) (vals []interp.Value, k interp.Value, ok bool) {
	return interp.SplitK(args)
}

func colorRGBA(args []interp.Value, i int) (r, g, b, a uint8) {
	r, g, b, a = 255, 255, 255, 255
	if i+2 < len(args) {
		r = uint8(argNum(args[i], 255))
		g = uint8(argNum(args[i+1], 255))
		b = uint8(argNum(args[i+2], 255))
	}
	if i+3 < len(args) {
		a = uint8(argNum(args[i+3], 255))
	}
	if obj := interp.AsObj(args[i]); obj != nil {
		r = uint8(argNum(obj.Get("r"), 255))
		g = uint8(argNum(obj.Get("g"), 255))
		b = uint8(argNum(obj.Get("b"), 255))
		a = uint8(argNum(obj.Get("a"), 255))
	}
	return
}

func runFrame(h *interp.Host, frame interp.Value) {
	called := false
	next := h.Fn("frame_next", func(_ []interp.Value) interp.Thunk {
		called = true
		return nil
	})
	t := h.Apply(frame, []interp.Value{next})
	for t != nil && !called {
		t = t()
	}
}
