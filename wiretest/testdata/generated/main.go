package main

import (
	_ "go.otherlode.dev/go/otherlode"
)

func ordinary(n int) int {
	if n > 0 {
		return n
	}
	return 0
}

func main() {
	println(ordinary(1), generated(1))
	select {}
}
