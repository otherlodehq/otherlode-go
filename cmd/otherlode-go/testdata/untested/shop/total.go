package shop

func Total(xs ...int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

func unused() {}

func Boom() {
	var m map[string]int
	m["x"] = 1
}
