package main

import (
	"fmt"
	"io"
	_ "unsafe"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/outside/consumer"
	"example.com/outside/lib"
	"example.com/outside/out"
	"example.com/outside/util"
)

//go:linkname pulled example.com/outside/lib.target
func pulled() int

var Reg = []any{lib.Q{}}
var _ = lib.Blank
var Handler = lib.Handle
var _ io.Writer = (*lib.T)(nil)
var Sum = util.Sum

func main() {
	fmt.Println(pulled(), lib.Run(), consumer.Pushed(), util.AsmAdd(1, 2))
	fmt.Println(out.Make())
	lib.Unlabelled()
	select {}
}
