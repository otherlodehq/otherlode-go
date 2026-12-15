//go:build link

package q

import "example.com/gate/x"

//go:noinline
func G() int { return x.G() }
