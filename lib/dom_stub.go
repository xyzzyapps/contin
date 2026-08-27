//go:build !js

package lib

import (
	"fmt"

	"contin/interp"
)

func registerDOM(h *interp.Host) {
	stub := func(name string) {
		h.Def(name, func(args []interp.Value) interp.Thunk {
			return h.Fail(fmt.Errorf("%s: DOM bindings require GOOS=js GOARCH=wasm", name))
		})
	}
	for _, n := range []string{
		"dom_by_id", "dom_create", "dom_append", "dom_set_text", "dom_get_value",
		"dom_set_attr", "dom_on",
		"canvas_get_context", "canvas_set", "canvas_fill_rect", "canvas_clear_rect",
		"canvas_begin_path", "canvas_move_to", "canvas_line_to", "canvas_stroke",
		"canvas_arc", "canvas_fill",
		"getElementById", "addEventListener", "getContext",
		"setTimeout", "requestAnimationFrame", "fetch",
	} {
		stub(n)
	}
}
