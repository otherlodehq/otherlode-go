package main

import (
	_ "go.otherlode.dev/go/otherlode"

	"example.com/tagged/core"
)

var hooks []func()

func main() {
	core.Do()
	for _, h := range hooks {
		h()
	}
	select {}
}
