package weave

import (
	"slices"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const interfaceEdgeSrc = `package p

import "io"

type RC interface {
	io.Closer
	Name() string
}

type E interface {
	error
	Code() int
}

type G[T any] interface{ Get() T }

type C interface{ io.Closer }

func viaStatic(r RC, e E) {
	r.Close()
	r.Name()
	e.Error()
}

func viaConstraint[T C](t T) { t.Close() }

func unnamed[X interface{ M(int) string }](x X)  { x.M(1) }
func generic(g G[int]) { g.Get() }
func methodValue(r RC) { _ = r.Close }
`

func TestACallThroughAnInScopeInterfaceNamesItWhenTheMethodComesFromOutsideTheRules(t *testing.T) {
	m := edgesOf(t, interfaceEdgeSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	for method, want := range map[string][]string{
		"viaStatic": {
			"CALL interface example.com/p.RC Close func() error/0",
			"CALL interface example.com/p.RC Name func() string/0",
			"CALL interface example.com/p.E Error func() string/0",
		},
		"viaConstraint[...]": {"CALL interface example.com/p.C Close func() error/0"},
		"methodValue":        {"CREATES interface example.com/p.RC Close func() error/0"},
	} {
		if got := edgeLines(probe(t, m, file, method)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", method, got, want)
		}
	}
}

func TestAnUnnamedEdgeCarriesTheCanonicalSignatureOfItsCallee(t *testing.T) {
	m := edgesOf(t, interfaceEdgeSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	for method, want := range map[string]string{
		"unnamed[...]": sig([]string{"int"}, "string"),
		"generic":      sig(nil, manifest.TypeParam),
	} {
		pr := probe(t, m, file, method)
		if len(pr.Edges) != 1 || pr.Edges[0].Form != manifest.FormUnnamed || pr.Edges[0].Sig != want {
			t.Errorf("%s: %+v, want an unnamed edge with sig %q", method, pr.Edges, want)
		}
	}
}

const convSrc = `package p

import (
	"fmt"
	"slices"
	"sync/atomic"
)

type A struct{}
type B struct{ a A }
type C struct{}
type D struct{}
type E struct{}
type Kind int

const K Kind = 1

func (A) M() {}

func pair() (A, B) { return A{}, B{} }
func sink(x, y any) {}
func gen[T any](v T) {}

func assign(a A)                        { var x any; x = a; _ = x }
func declare(a A)                       { var x any = a; _ = x }
func argument(b B)                      { fmt.Println(b) }
func argumentPointer(c *C)              { fmt.Println(c) }
func result(d D) any                    { return d }
func resultTuple(e E) (any, error)      { return e, nil }
func element(a A, b B) []any            { return []any{a, b} }
func mapKey(c C) map[any]any            { return map[any]any{c: c} }
func field(d D) struct{ X any }         { return struct{ X any }{X: d} }
func positional(d D) struct{ X any }    { return struct{ X any }{d} }
func explicit(e E)                      { _ = any(e); _ = interface{ Foo() }(nil) }
func send(ch chan any, a A)             { ch <- a }
func compare(x any, c C) bool           { return x == c }
func switched(x any, d D)               { switch x { case d: } }
func indexed(m map[any]int, e E) int    { return m[e] }
func ranged(xs []A)                     { var x any; for _, x = range xs { }; _ = x }
func builtins(s []any, a A, d D)        { s = append(s, a); panic(d) }
func tuple()                            { var x, y any; x, y = pair(); _, _ = x, y }
func forwarded()                        { sink(pair()) }
func pointer(a *A) any                  { return a }
func slice(a []A) any                   { return a }
func nested(b B) any                    { return &b }
func local() any                        { type L struct{ A }; return L{} }
func ofInterface(x any) fmt.Stringer    { return x.(fmt.Stringer) }
func constant() any                     { return K }
func closure(a A) func() any            { return func() any { return a } }
func dropped(a A)                       { if false { var x any = a; _ = x } }
func tparam[T any](v T) any             { return v }
func plain(a A) A                       { return a }
func outOfScopeGeneric()                { var p atomic.Pointer[C]; _ = p; _ = slices.Contains([]D{}, D{}) }
func inScopeGeneric(a A)                { gen(a) }
`

func converted(pr manifest.Probe) []string {
	var out []string
	for _, c := range pr.Converted {
		s := c.Type
		if c.Via != "" {
			s += " via " + c.Via
		}
		out = append(out, s)
	}
	return out
}

func TestEveryConversionToAnInterfaceRecordsTheValuesType(t *testing.T) {
	m := edgesOf(t, convSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	q := func(n ...string) []string {
		var out []string
		for _, s := range n {
			out = append(out, edgesPath+"."+s)
		}
		return out
	}
	for method, want := range map[string][]string{
		"assign":          q("A"),
		"declare":         q("A"),
		"argument":        q("B"),
		"argumentPointer": q("C"),
		"result":          q("D"),
		"resultTuple":     q("E"),
		"element":         q("A", "B"),
		"mapKey":          q("C"),
		"field":           q("D"),
		"positional":      q("D"),
		"explicit":        q("E"),
		"send":            q("A"),
		"compare":         q("C"),
		"switched":        q("D"),
		"indexed":         q("E"),
		"ranged":          q("A"),
		"builtins":        q("A", "D"),
		"tuple":           q("A", "B"),
		"forwarded":       q("A", "B"),
		"pointer":         q("A"),
		"slice":           q("A"),
		"nested":          q("B"),
		"local":           q("A"),
		"ofInterface":     nil,
		"constant":        q("Kind"),
		"closure":         nil,
		"closure.func1":   q("A"),
		"dropped":         nil,
		"plain":           nil,
	} {
		if got := converted(probe(t, m, file, method)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", method, got, want)
		}
	}
}

func TestATypeArgumentIsRecordedWithTheGenericThatTookIt(t *testing.T) {
	m := edgesOf(t, convSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	if got, want := converted(probe(t, m, file, "outOfScopeGeneric")), []string{edgesPath + ".C", edgesPath + ".D"}; !slices.Equal(got, want) {
		t.Errorf("out of scope generics: got %q, want %q", got, want)
	}
	if got, want := converted(probe(t, m, file, "inScopeGeneric")), []string{edgesPath + ".A via " + edgesPath}; !slices.Equal(got, want) {
		t.Errorf("in scope generic: got %q, want %q", got, want)
	}
}

func TestAPackageThatConvertsATypeParameterSaysSo(t *testing.T) {
	if m := edgesOf(t, convSrc, Options{InRules: onlyThePackage}); !m.ConvertsTypeParams {
		t.Error("tparam returns its parameter as any, and the flag is not set")
	}
	const plain = `package p

func id[T any](v T) T { return v }
func use() int       { return id(1) }
`
	if m := edgesOf(t, plain, Options{InRules: onlyThePackage}); m.ConvertsTypeParams {
		t.Error("a generic that converts nothing set the flag")
	}
	const forwarded = `package p

import "slices"

func f[T comparable](xs []T, v T) bool { return slices.Contains(xs, v) }
`
	if m := edgesOf(t, forwarded, Options{InRules: onlyThePackage}); !m.ConvertsTypeParams {
		t.Error("a type parameter passed to an outside generic did not set the flag")
	}
	const selected = `package p

func run[T interface{ Run() }](v T) { v.Run() }
`
	if m := edgesOf(t, selected, Options{InRules: onlyThePackage}); !m.ConvertsTypeParams {
		t.Error("a method called on a type parameter did not set the flag")
	}
	const ownReceiver = `package p

type Pointer[T any] struct{ v *T }

func (x *Pointer[T]) Load() *T { return x.v }
`
	if m := edgesOf(t, ownReceiver, Options{InRules: onlyThePackage}); m.ConvertsTypeParams {
		t.Error("a generic type's method that selects on its own receiver set the flag")
	}
}

const typeParamSrc = `package p

import "fmt"

type Num interface {
	~int
	String() string
}

type Box[T fmt.Stringer] struct{ v T }

func (b Box[T]) Show() string { return b.v.String() }

func named[T fmt.Stringer](x T) string                 { return x.String() }
func literal[T interface{ fmt.Stringer }](x T) string  { return x.String() }
func errored[T error](x T) string                      { return x.Error() }
func term[T Num](x T) string                           { return x.String() }
func plain(s fmt.Stringer) string                      { return s.String() }
`

func TestACallOnATypeParameterThatNamesNoListableInterfaceIsAnUnnamedEdge(t *testing.T) {
	m := edgesOf(t, typeParamSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	for method, name := range map[string]string{
		"named[...]":   "String",
		"literal[...]": "String",
		"errored[...]": "Error",
		"term[...]":    "String",
	} {
		pr := probe(t, m, file, method)
		if len(pr.Edges) != 1 || pr.Edges[0].Form != manifest.FormUnnamed || pr.Edges[0].Name != name || pr.Edges[0].Sig == "" {
			t.Errorf("%s: %+v, want one unnamed edge to %s with a signature", method, pr.Edges, name)
		}
	}
	box := probe(t, m, edgesPath+".Box", "Show")
	if len(box.Edges) != 1 || box.Edges[0].Form != manifest.FormUnnamed {
		t.Errorf("Box.Show: %+v, want an unnamed edge", box.Edges)
	}
	if pr := probe(t, m, file, "plain"); len(pr.Edges) != 1 || pr.Edges[0].Form != manifest.FormUnnamed {
		t.Errorf("a call on an out-of-scope interface value sends %+v, want an unnamed edge", pr.Edges)
	}
}

const heldSrc = `package p

import "sync/atomic"

type A struct{}
type B struct{}
type D struct{}
type E struct{}
type F struct{}
type G struct{}
type H struct{}
type J struct{}
type K struct{}
type L struct{}
type N struct{}
type P struct{}
type Q struct{}

func (A) M() {}

var vb atomic.Pointer[A]

type holder struct{ b atomic.Pointer[B] }

type Exported struct{ B atomic.Pointer[D] }

type named struct{ Exported }

type embeds struct{ atomic.Pointer[E] }

type viaMap struct{ m map[string][]chan *atomic.Pointer[F] }

type recursive struct {
	next *recursive
	v    atomic.Pointer[G]
}

func mk() *atomic.Pointer[H] { return nil }

func global()                  { vb.Load() }
func field(h *holder)          { h.b.Load() }
func result()                  { mk().Load() }
func otherType(x *named)       { x.B.Load() }
func promoted(x *embeds)       { x.Load() }
func throughMap(x viaMap)      { _ = x.m }
func throughRecursive(r *recursive) { _ = r.next.next }
func methodValue()             { f := vb.Load; _ = f }
func methodExpr()              { f := (*atomic.Pointer[A]).Load; _ = f }
func local()                   { type l struct{ b atomic.Pointer[J] }; var x l; x.b.Load() }
func nested()                  { var p atomic.Pointer[[]*K]; p.Load() }
func nestedGeneric()           { var p atomic.Pointer[atomic.Pointer[L]]; p.Load() }
func tparam[X any]()           { var p atomic.Pointer[X]; p.Load() }
func tparamUse()               { tparam[N]() }
func argument(p *atomic.Pointer[B]) any { return take(p) }
func take(p any) any           { return p }
func plain(a A, h *holder)     { a.M(); _ = h }

type phantom[X any] struct{ n int }

func (phantom[X]) do() {}

var ph phantom[atomic.Pointer[P]]

type wrapPh struct{ p phantom[atomic.Pointer[Q]] }

func inScopeInstance()          { ph.do() }
func inScopeField(w *wrapPh)    { w.p.do() }
`

func TestASelectionOnAValueThatHoldsAnInstanceOfAnOutOfScopeGenericConvertsItsTypeArguments(t *testing.T) {
	m := edgesOf(t, heldSrc, Options{InRules: onlyThePackage})
	file := edgesPath + "/p.go"
	q := func(n ...string) []string {
		var out []string
		for _, s := range n {
			out = append(out, edgesPath+"."+s)
		}
		return out
	}
	for method, want := range map[string][]string{
		"global":           q("A"),
		"field":            q("B"),
		"result":           q("H"),
		"otherType":        q("D"),
		"promoted":         q("E"),
		"throughMap":       q("F"),
		"throughRecursive": q("G"),
		"methodValue":      q("A"),
		"methodExpr":       q("A"),
		"local":            q("J"),
		"nested":           q("K"),
		"nestedGeneric":    q("L"),
		"tparamUse":        {edgesPath + ".N via " + edgesPath},
		"argument":         q("B"),
		"plain":            nil,
		"inScopeInstance":  {edgesPath + ".P via " + edgesPath},
		"inScopeField":     {edgesPath + ".Q via " + edgesPath},
	} {
		if got := converted(probe(t, m, file, method)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", method, got, want)
		}
	}
	if !m.ConvertsTypeParams {
		t.Error("tparam holds an instance whose argument is a type parameter, and the flag is not set")
	}
}
