package hard

import "unsafe"

type List[T any] = []T

func Count(l List[int]) int { return len(l) }

func Tags(s struct {
	A int    `json:"a"`
	B string `json:"b,omitempty"`
}) int {
	return s.A + len(s.B)
}

func Send(c chan<- int, v int) { c <- v }

func Recv(c <-chan int) int { return <-c }

func Addr(p unsafe.Pointer) uintptr { return uintptr(p) }

type Inner struct{ n int }

func (i *Inner) Deep() int { return i.n }

func (i Inner) Val() int { return i.n }

type Middle struct{ *Inner }

type Outer struct{ Middle }

type Pair[K comparable, V any] struct {
	k K
	v V
}

func (p *Pair[K, V]) Set(k K, v V) { p.k, p.v = k, v }

func (p *Pair[K, V]) Swap(f func(K, V) V) V {
	run := func() V { return f(p.k, p.v) }
	return run()
}
