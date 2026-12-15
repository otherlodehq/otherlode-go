package r

import "example.com/gate/q"

//go:noinline
func Do() int { return q.F() + 1 }
