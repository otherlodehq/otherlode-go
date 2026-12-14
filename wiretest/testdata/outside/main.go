package main

import (
	"fmt"

	_ "go.otherlode.dev/go/otherlode"
)

type Loud struct{}

func (Loud) String() string { return "loud" }

func take(fmt.Stringer) {}

func held() {}

func blank() {}

var Hold = held
var _ = blank

func main() {
	take(nil)
	select {}
}
