//go:build !tinygo && !js

package lib

import (
	"fmt"

	"contin/interp"
	"github.com/charmbracelet/lipgloss"
)

func registerLipgloss(h *interp.Host) {
	h.Def("style", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("style: spec, text, k"))
		}
		spec := interp.AsObj(args[0])
		text := argStr(args[1])
		k := args[len(args)-1]
		s := lipgloss.NewStyle()
		if spec != nil {
			if v := spec.Get("fg"); v != nil {
				if _, isNull := v.(interp.Null); !isNull {
					s = s.Foreground(lipgloss.Color(interp.AsStr(v)))
				}
			}
			if v := spec.Get("bg"); v != nil {
				if _, isNull := v.(interp.Null); !isNull {
					s = s.Background(lipgloss.Color(interp.AsStr(v)))
				}
			}
			if spec.Get("bold").Truthy() {
				s = s.Bold(true)
			}
			if spec.Get("italic").Truthy() {
				s = s.Italic(true)
			}
			if spec.Get("underline").Truthy() {
				s = s.Underline(true)
			}
			if n, ok := interp.AsNum(spec.Get("width")); ok {
				s = s.Width(int(n))
			}
			if n, ok := interp.AsNum(spec.Get("padding")); ok {
				s = s.Padding(int(n))
			}
			if spec.Get("border").Truthy() {
				s = s.Border(lipgloss.RoundedBorder())
			}
		}
		return h.Cont(k, interp.String(s.Render(text)))
	})

	h.Def("style_print", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("style_print: spec, text, k"))
		}
		spec, text, k := args[0], args[1], args[len(args)-1]
		styler, _ := h.Env.Get("style")
		return h.Apply(styler, []interp.Value{spec, text, h.Fn("styled", func(a []interp.Value) interp.Thunk {
			out := interp.Value(interp.String(""))
			if len(a) > 0 {
				out = a[0]
			}
			fmt.Fprintln(h.VM.Out, interp.AsStr(out))
			return h.Cont(k, out)
		})})
	})

	h.Def("join_horizontal", func(args []interp.Value) interp.Thunk {
		vals, k, ok := lastK(args)
		if !ok {
			return h.Fail(fmt.Errorf("join_horizontal: blocks..., k"))
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = interp.AsStr(v)
		}
		return h.Cont(k, interp.String(lipgloss.JoinHorizontal(lipgloss.Top, parts...)))
	})

	h.Def("join_vertical", func(args []interp.Value) interp.Thunk {
		vals, k, ok := lastK(args)
		if !ok {
			return h.Fail(fmt.Errorf("join_vertical: blocks..., k"))
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = interp.AsStr(v)
		}
		return h.Cont(k, interp.String(lipgloss.JoinVertical(lipgloss.Left, parts...)))
	})
}
