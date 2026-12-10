package main

import (
	_ "go.otherlode.dev/go/otherlode"

	"example.com/cgoapp/native"
)

func main() {
	native.Add(1, 2)
	select {}
}
