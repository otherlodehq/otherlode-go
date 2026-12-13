package main

import (
	"os"

	"example.org/dep"
	_ "example.org/drv"
	"example.org/lazy"
	_ "go.otherlode.dev/go/otherlode"
)

func used() int { return dep.Answer() }

func unused() int { return lazy.Value() }

func main() {
	println(used())
	if len(os.Args) > 99 {
		println(unused())
	}
	select {}
}
