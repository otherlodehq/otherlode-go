package names

import "runtime"

var Seen []string

func rec() {
	pc, _, _, _ := runtime.Caller(1)
	Seen = append(Seen, runtime.FuncForPC(pc).Name())
}

var pkgVar = func() int { rec(); return 1 }()

var pkgA, pkgB = func() { rec() }, func() { rec(); func() { rec() }() }

func init() { rec(); func() { rec() }() }

func init() { rec() }

func seq(yield func(int) bool) { rec(); yield(1) }

func outer() {
	rec()
	f := func() {
		rec()
		for range seq {
			rec()
			func() { rec() }()
			for range seq {
				func() { rec(); func() { rec() }() }()
			}
		}
		func() { rec() }()
	}
	f()
	for range seq {
		func() {
			rec()
			for range seq {
				func() { rec() }()
			}
		}()
	}
	for range []int{1} {
		func() { rec() }()
	}
	defer func() { rec() }()
	func() { rec() }()
}

type T struct{}

func (T) M() {
	rec()
	for range seq {
		func() { rec() }()
	}
	func() { rec() }()
}

type B[V any] struct{ v V }

func (b *B[V]) Get() V {
	rec()
	f := func() V { rec(); return b.v }
	return f()
}

func gen[V any](x V) V {
	rec()
	func() { rec() }()
	return x
}

func Run() {
	rec()
	pkgA()
	pkgB()
	outer()
	T{}.M()
	(&B[int]{}).Get()
	gen(1)
	gen("s")
}
