package consumer

import _ "unsafe"

//go:linkname Pushed
func Pushed() int
