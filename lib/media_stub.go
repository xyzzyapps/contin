//go:build !cgo || tinygo

package lib

import (
	"fmt"

	"contin/interp"
)

func registerRaylib(h *interp.Host) {
	stub := func(name string) {
		h.Def(name, func(args []interp.Value) interp.Thunk {
			return h.Fail(fmt.Errorf("%s: rebuild with CGO_ENABLED=1 (raylib)", name))
		})
	}
	for _, n := range []string{
		"ray_init", "ray_close", "ray_set_fps", "ray_should_close", "ray_loop",
		"ray_begin_draw", "ray_end_draw", "ray_clear", "ray_text", "ray_rect",
		"ray_circle", "ray_key_down", "ray_dt",
	} {
		stub(n)
	}
}

func registerMiniAudio(h *interp.Host) {
	stub := func(name string) {
		h.Def(name, func(args []interp.Value) interp.Thunk {
			return h.Fail(fmt.Errorf("%s: rebuild with CGO_ENABLED=1 (miniaudio)", name))
		})
	}
	for _, n := range []string{"audio_init", "audio_tone", "audio_silence", "audio_beep", "audio_uninit"} {
		stub(n)
	}
}
