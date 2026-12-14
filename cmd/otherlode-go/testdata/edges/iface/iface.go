package iface

import (
	"fmt"
	"io"
)

type Bytes = []byte

type Sink interface{ Put(b []byte, r rune) any }

type Spelled struct{}

func (Spelled) Put(b Bytes, r int32) interface{} { return len(b) }

type Named interface{ Get() (int, error) }

type NamedResults struct{}

func (NamedResults) Get() (n int, err error) { return 1, nil }

type Handler = func(int) string

type Apply interface{ Do(f func(int) string) }

type Applier struct{}

func (Applier) Do(f Handler) { f(1) }

type Source[E any] interface{ Next() E }

type Counter[E any] struct{ v E }

func (c Counter[E]) Next() E { return c.v }

type IntSource interface{ Next() int }

type Base struct{}

func (*Base) Ping() string { return "ping" }

type Mid struct{ *Base }

type Top struct{ Mid }

type Pinger interface{ Ping() string }

type Wrapped struct{ io.Reader }

type Reader2 interface{ Read([]byte) (int, error) }

type Plain struct{}

func (Plain) Quiet() string { return "q" }

func (Plain) Loud() string { return "l" }

type Twin struct{}

func (Twin) Quiet() string { return "t" }

func Local() string {
	type local interface{ Quiet() string }
	var l local = Plain{}
	return l.Quiet()
}

func Anon(x interface{ Loud() string }) string { return x.Loud() }

func Constrained[T interface{ Quiet() string }](x T) string { return x.Quiet() }

func Generic[T Source[int]](x T) int { return x.Next() }

func Sprint(v any) string { return fmt.Sprint(v) }

type Holder struct{ P Plain }

func Run() {
	var s Sink = Spelled{}
	s.Put(nil, 'x')
	var n Named = NamedResults{}
	n.Get()
	var a Apply = Applier{}
	a.Do(func(i int) string { return "" })
	var is IntSource = Counter[int]{2}
	is.Next()
	var p Pinger = Top{}
	p.Ping()
	var r Reader2 = Wrapped{}
	_ = r
	Local()
	Anon(Plain{})
	Constrained(Twin{})
	Generic(Counter[int]{3})
	Sprint(Holder{})
}
