package main

import (
	"fmt"
	"io"
	"os"

	"contin/desugar"
	"contin/interp"
	"contin/lib"
	"contin/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: contin <file.cont>\n")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := run(string(src), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(src string, out io.Writer) error {
	prog, err := parser.Parse(src)
	if err != nil {
		return err
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	vm.Out = out
	lib.Install(vm)
	return vm.Run(prog)
}
