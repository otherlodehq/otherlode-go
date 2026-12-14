package iface

import (
	"fmt"
	"io"

	"example.com/edges/out/gensrc"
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

func Show[T fmt.Stringer](x T) string               { return x.String() }
func Show3[T interface{ fmt.Stringer }](x T) string { return x.String() }
func ShowErr[T error](x T) string                   { return x.Error() }

type Box[T fmt.Stringer] struct{ v T }

func (b Box[T]) Show() string { return b.v.String() }

type S1 struct{}

func (S1) String() string { return "s1" }

type S3 struct{}

func (S3) String() string { return "s3" }

type S5 struct{}

func (S5) String() string { return "s5" }

type SE struct{}

func (SE) Error() string { return "se" }

type Num interface {
	~int
	String() string
}

func Show2[T Num](x T) string { return x.String() }

type S2 int

func (S2) String() string { return "s2" }

type IntSrc interface{ gensrc.Src[int] }

type StrPair interface {
	gensrc.Pair[string, []byte]
	Close() error
}

func CallSrc(s IntSrc) int    { return s.Next() }
func CallPair(p StrPair) bool { return p.Put("", nil) }

type Ints struct{}

func (Ints) Next() int { return 1 }

type Puts struct{}

func (*Puts) Put(k string, v []byte) bool { return true }
func (*Puts) Close() error                { return nil }

type AB interface {
	A() string
	B() string
}

type PartA struct{}

func (PartA) A() string { return "a" }

type PartB struct{}

func (PartB) B() string { return "b" }

func CallAB(x AB) string { return x.A() + x.B() }

type I4u interface{ gensrc.Namer }

type W4u struct{ I4u }

type W2u struct{ W4u }

type H4u struct{}

func (H4u) Name9() string { return "h4u" }

type E4 interface {
	error
	Code() int
}

type WE struct{ E4 }

type HE struct{}

func (HE) Error() string { return "he" }
func (HE) Code() int     { return 1 }

type GW[T any] struct {
	I4u
	v T
}

func CallW4u(w W4u) string           { return w.Name9() }
func CallW4uPtr(w *W4u) string       { return w.Name9() }
func CallW2u(w W2u) string           { return w.Name9() }
func CallWE(w WE) string             { return w.Error() }
func CallGW(w GW[int]) func() string { return w.Name9 }

func Run2(ab AB) {
	CallW4u(W4u{H4u{}})
	CallW4uPtr(&W4u{H4u{}})
	CallW2u(W2u{W4u{H4u{}}})
	CallWE(WE{HE{}})
	CallGW(GW[int]{I4u: H4u{}})
	var bx Box[S5]
	bx.Show()
	Show(S1{})
	Show3(S3{})
	ShowErr(SE{})
	Show2(S2(1))
	CallSrc(Ints{})
	CallPair(&Puts{})
	CallAB(ab)
}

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
