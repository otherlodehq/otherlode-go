package seam

import "unsafe"

const otherlodeSlots = 8192

type otherlodeRecord struct {
	slot    int
	verb    string
	route   string
	pattern string
	pc      uintptr
	typ     unsafe.Pointer
	capped  bool
}

type otherlodeSeam struct {
	version int
	reason  string
	size    int
	hits    *[otherlodeSlots]uint64
	read    func(from int) ([]otherlodeRecord, int, string)
}
