package mk

import "example.com/edges/iface"

func Make() iface.AB {
	return struct {
		iface.PartA
		iface.PartB
	}{}
}
