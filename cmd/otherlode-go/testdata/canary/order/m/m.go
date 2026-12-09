package m

import "fmt"

var V = mark("m var")

func mark(s string) string { fmt.Println("init", s); return s }

func init() { fmt.Println("init m") }
