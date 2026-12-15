package main

import (
	"fmt"
	_ "unsafe"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/gate/s"
	"example.com/gate/x"
)

//go:linkname gateReport go.otherlode.dev/go/otherlode.gateReport
var gateReport string

func main() {
	fmt.Println("gate:", gateReport)
	fmt.Println(s.Do(), x.H())
}
