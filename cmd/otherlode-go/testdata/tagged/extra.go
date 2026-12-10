//go:build extra

package main

import "example.com/tagged/extra"

func init() { hooks = append(hooks, extra.Hello) }
