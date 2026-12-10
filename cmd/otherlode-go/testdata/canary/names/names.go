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

var early = func() int { rec(); return late() }()

var late = func() func() int { rec(); return func() int { rec(); return 1 } }()

var crossA = func() int { rec(); return crossB }()

const debug = false

func dropped(x bool) {
	rec()
	if debug {
		func() { rec() }()
	}
	if !debug {
	} else {
		func() { rec() }()
	}
	for false {
		func() { rec() }()
	}
	for func() { rec() }(); false; func() { rec() }() {
	}
	if debug && func() bool { rec(); return true }() {
	}
	if true || func() bool { rec(); return true }() {
	}
	if x && debug {
		func() { rec() }()
	}
	switch runtime.GOOS {
	case "plan9":
		func() { rec() }()
	case runtime.GOOS:
		func() { rec() }()
	default:
		func() { rec() }()
	}
	switch {
	case debug:
		func() { rec() }()
	default:
		func() { rec() }()
	}
	switch {
	case false, true:
		func() { rec() }()
		fallthrough
	default:
		func() { rec() }()
	}
	_ = len([1]func(){func() { rec() }})
	func() { rec() }()
	if true {
		func() { rec() }()
		return
	}
	func() { rec() }()
}

func ranger[S ~func(func(int) bool)](s S) {
	rec()
	for range s {
		func() { rec() }()
	}
	func() { rec() }()
}

func Run() {
	rec()
	dropped(true)
	ranger(seq)
	bom()
	pkgA()
	pkgB()
	outer()
	T{}.M()
	(&B[int]{}).Get()
	gen(1)
	gen("s")
}
