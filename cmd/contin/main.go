package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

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
	path := os.Args[1]
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir := filepath.Dir(path)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if err := run(string(src), dir, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(src, dir string, out io.Writer) error {
	prog, err := parser.Parse(src)
	if err != nil {
		return err
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	vm.Out = out
	vm.Dir = dir
	lib.Install(vm)
	return vm.Run(prog)
}
