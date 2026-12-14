package main

import (
	_ "go.otherlode.dev/go/otherlode"

	"example.com/cgoexport/native"
)

func main() {
	native.Call(1)
	select {}
}
