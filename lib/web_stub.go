//go:build js

package lib

import (
	"fmt"

	"contin/interp"
)

func registerWeb(h *interp.Host) {
	stub := func(name string) {
		h.Def(name, func(args []interp.Value) interp.Thunk {
			return h.Fail(fmt.Errorf("%s: continuation web server requires the native CLI (not WASM)", name))
		})
	}
	for _, n := range []string{
		"web_listen", "web_page", "web_html", "web_text", "web_redirect", "web_field", "web_ws",
		"ws_send", "ws_recv", "ws_close",
	} {
		stub(n)
	}
}
