package z

import (
	"fmt"

	_ "example.com/canary/order/m"
)

var V = mark("z var")

func mark(s string) string { fmt.Println("init", s); return s }

func init() { fmt.Println("init z") }
