package util

func Sum(xs ...int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func AsmAdd(a, b int) int { return addAsm(a, b) }

type Acc struct{ n int }

func (a *Acc) Add(x int) { a.n += x }
