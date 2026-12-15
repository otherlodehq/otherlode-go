package s

import "example.com/gate/r"

//go:noinline
func Do() int { return r.Do() * 2 }
