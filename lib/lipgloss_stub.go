//go:build tinygo || js

package lib

import (
	"fmt"

	"contin/interp"
)

func registerLipgloss(h *interp.Host) {
	stub := func(name string) {
		h.Def(name, func(args []interp.Value) interp.Thunk {
			return h.Fail(fmt.Errorf("%s: not available in this build", name))
		})
	}
	for _, n := range []string{"style", "style_print", "join_horizontal", "join_vertical"} {
		stub(n)
	}
}
