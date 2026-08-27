//go:build !js

package main

import "fmt"

func main() {
	fmt.Println("contin-wasm is built with GOOS=js GOARCH=wasm")
}
