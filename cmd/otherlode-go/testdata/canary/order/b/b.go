package b

import "fmt"

var V = mark("b var")

func mark(s string) string { fmt.Println("init", s); return s }

func init() { fmt.Println("init b") }
