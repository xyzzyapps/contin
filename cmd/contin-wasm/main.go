//go:build js && wasm

package main

import (
	"bytes"
	"fmt"
	"syscall/js"

	"contin/desugar"
	"contin/interp"
	"contin/lib"
	"contin/parser"
)

type consoleWriter struct{}

func (consoleWriter) Write(p []byte) (int, error) {
	js.Global().Get("console").Call("log", string(bytes.TrimRight(p, "\n")))
	return len(p), nil
}

func runSrc(src string) error {
	prog, err := parser.Parse(src)
	if err != nil {
		return err
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	vm.Out = consoleWriter{}
	lib.Install(vm)
	return vm.Run(prog)
}

var continRunFn js.Func

func main() {
	continRunFn = js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 1 {
			return "continRun(source)"
		}
		if err := runSrc(args[0].String()); err != nil {
			fmt.Println(err)
			return err.Error()
		}
		return nil
	})
	js.Global().Set("continRun", continRunFn)
	<-make(chan struct{})
}
