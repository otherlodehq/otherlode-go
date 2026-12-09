package a

import "fmt"

var V = mark("a var")

func mark(s string) string { fmt.Println("init", s); return s }

func init() { fmt.Println("init a") }
