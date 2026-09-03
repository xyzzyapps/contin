package lib

import "contin/interp"

func Install(vm *interp.VM) {
	vm.Plugin(func(h *interp.Host) {
		registerControl(h)
		registerActors(h)
		registerState(h)
		registerLease(h)
		registerBorrow(h)
		registerShadow(h)
		registerGC(h)
		registerRaylib(h)
		registerMiniAudio(h)
		registerLipgloss(h)
		registerFiber(h)
		registerFS(h)
		registerDOM(h)
		registerWeb(h)
		if v, ok := h.Env.Get("print"); ok {
			h.Env.Set("console", interp.ObjOf(map[string]interp.Value{"log": v}))
		}
	})
}
