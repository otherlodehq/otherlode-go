package util

func Map[A, B any](xs []A, f func(A) B) []B {
	out := make([]B, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func Sum(xs ...int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

type Box[E any] struct{ v []E }

func (b *Box[E]) Add(x E) { b.v = append(b.v, x) }

func (b *Box[E]) Each(f func(E)) {
	for _, x := range b.v {
		f(x)
	}
}

func AsmAdd(a, b int) int { return addAsm(a, b) }
