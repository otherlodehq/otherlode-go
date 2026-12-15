//go:build race

package q

import "example.com/gate/x"

//go:noinline
func R() int { return x.H() }
