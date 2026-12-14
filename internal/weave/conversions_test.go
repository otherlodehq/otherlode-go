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
