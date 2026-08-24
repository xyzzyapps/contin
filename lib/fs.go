package lib

import (
	"fmt"
	"os"
	"path/filepath"

	"contin/interp"
)

func registerFS(h *interp.Host) {
	h.Def("read_file", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("read_file: path, k"))
		}
		path, k := interp.AsStr(args[0]), args[len(args)-1]
		b, err := os.ReadFile(path)
		if err != nil {
			return h.Fail(err)
		}
		return h.Cont(k, interp.String(string(b)))
	})

	h.Def("write_file", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("write_file: path, contents, k"))
		}
		path := interp.AsStr(args[0])
		body := interp.AsStr(args[1])
		k := args[len(args)-1]
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return h.Fail(err)
		}
		return h.Cont(k, interp.Null{})
	})

	h.Def("append_file", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("append_file: path, contents, k"))
		}
		path := interp.AsStr(args[0])
		body := interp.AsStr(args[1])
		k := args[len(args)-1]
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return h.Fail(err)
		}
		_, err = f.WriteString(body)
		_ = f.Close()
		if err != nil {
			return h.Fail(err)
		}
		return h.Cont(k, interp.Null{})
	})

	h.Def("file_exists", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("file_exists: path, k"))
		}
		_, err := os.Stat(interp.AsStr(args[0]))
		return h.Cont(args[len(args)-1], interp.Bool(err == nil))
	})

	h.Def("list_dir", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("list_dir: path, k"))
		}
		ents, err := os.ReadDir(interp.AsStr(args[0]))
		if err != nil {
			return h.Fail(err)
		}
		var names []interp.Value
		for _, e := range ents {
			names = append(names, interp.String(e.Name()))
		}
		return h.Cont(args[len(args)-1], interp.ArrOf(names...))
	})

	h.Def("mkdir", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("mkdir: path, k"))
		}
		if err := os.MkdirAll(interp.AsStr(args[0]), 0o755); err != nil {
			return h.Fail(err)
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("remove_file", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("remove_file: path, k"))
		}
		if err := os.Remove(interp.AsStr(args[0])); err != nil && !os.IsNotExist(err) {
			return h.Fail(err)
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("cwd", func(args []interp.Value) interp.Thunk {
		wd, err := os.Getwd()
		if err != nil {
			return h.Fail(err)
		}
		return h.Cont(args[len(args)-1], interp.String(wd))
	})

	h.Def("join_path", func(args []interp.Value) interp.Thunk {
		vals, k, ok := interp.SplitK(args)
		if !ok || len(vals) < 1 {
			return h.Fail(fmt.Errorf("join_path: parts..., k"))
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = interp.AsStr(v)
		}
		return h.Cont(k, interp.String(filepath.Join(parts...)))
	})
}
