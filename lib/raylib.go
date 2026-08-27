//go:build cgo && !tinygo

package lib

import (
	"fmt"

	"contin/interp"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func registerRaylib(h *interp.Host) {
	h.Def("ray_init", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("ray_init: w, h, title, k"))
		}
		w := int32(argNum(args[0], 800))
		ht := int32(argNum(args[1], 450))
		title := argStr(args[2])
		k := args[len(args)-1]
		rl.InitWindow(w, ht, title)
		h.Defer(func() {
			if rl.IsWindowReady() {
				rl.CloseWindow()
			}
		})
		return h.Cont(k, interp.Null{})
	})

	h.Def("ray_close", func(args []interp.Value) interp.Thunk {
		k := args[len(args)-1]
		if rl.IsWindowReady() {
			rl.CloseWindow()
		}
		return h.Cont(k, interp.Null{})
	})

	h.Def("ray_set_fps", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("ray_set_fps: n, k"))
		}
		rl.SetTargetFPS(int32(argNum(args[0], 60)))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_should_close", func(args []interp.Value) interp.Thunk {
		k := args[len(args)-1]
		return h.Cont(k, interp.Bool(rl.WindowShouldClose()))
	})

	h.Def("ray_loop", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("ray_loop: frame, k"))
		}
		frame, k := args[0], args[len(args)-1]
		for !rl.WindowShouldClose() {
			runFrame(h, frame)
		}
		if rl.IsWindowReady() {
			rl.CloseWindow()
		}
		return h.Cont(k, interp.Null{})
	})

	h.Def("ray_begin_draw", func(args []interp.Value) interp.Thunk {
		rl.BeginDrawing()
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_end_draw", func(args []interp.Value) interp.Thunk {
		rl.EndDrawing()
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_clear", func(args []interp.Value) interp.Thunk {
		r, g, b, a := colorRGBA(args, 0)
		rl.ClearBackground(rl.NewColor(r, g, b, a))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_text", func(args []interp.Value) interp.Thunk {
		if len(args) < 5 {
			return h.Fail(fmt.Errorf("ray_text: text, x, y, size, [rgba], k"))
		}
		text := argStr(args[0])
		x := int32(argNum(args[1], 0))
		y := int32(argNum(args[2], 0))
		size := int32(argNum(args[3], 20))
		cr, cg, cb, ca := colorRGBA(args, 4)
		rl.DrawText(text, x, y, size, rl.NewColor(cr, cg, cb, ca))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_rect", func(args []interp.Value) interp.Thunk {
		if len(args) < 5 {
			return h.Fail(fmt.Errorf("ray_rect: x, y, w, h, [rgba], k"))
		}
		x := float32(argNum(args[0], 0))
		y := float32(argNum(args[1], 0))
		w := float32(argNum(args[2], 10))
		ht := float32(argNum(args[3], 10))
		cr, cg, cb, ca := colorRGBA(args, 4)
		rl.DrawRectangle(int32(x), int32(y), int32(w), int32(ht), rl.NewColor(cr, cg, cb, ca))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_circle", func(args []interp.Value) interp.Thunk {
		if len(args) < 4 {
			return h.Fail(fmt.Errorf("ray_circle: x, y, radius, [rgba], k"))
		}
		x := float32(argNum(args[0], 0))
		y := float32(argNum(args[1], 0))
		rad := float32(argNum(args[2], 10))
		cr, cg, cb, ca := colorRGBA(args, 3)
		rl.DrawCircle(int32(x), int32(y), rad, rl.NewColor(cr, cg, cb, ca))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ray_key_down", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("ray_key_down: key, k"))
		}
		key := int32(argNum(args[0], 0))
		return h.Cont(args[len(args)-1], interp.Bool(rl.IsKeyDown(key)))
	})

	h.Def("ray_dt", func(args []interp.Value) interp.Thunk {
		return h.Cont(args[len(args)-1], interp.Number(rl.GetFrameTime()))
	})
}
