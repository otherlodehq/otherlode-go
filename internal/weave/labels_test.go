package weave

import (
	"slices"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const initSrc = `package p

import (
	"fmt"
	"io"
)

type Q struct{}

func (Q) Name() string { return "" }
func (Q) hidden()      {}

type T struct{}

func (*T) Write(p []byte) (int, error) { return 0, nil }
func (*T) Extra()                      {}

func f()                    {}
func g()                    {}
func handler()              {}
func wrap(fn func(), x any) any { return nil }

var Reg = []any{Q{}}
var _ = f
var h = handler
var _ io.Writer = (*T)(nil)
var a = wrap(g, b)
var b = wrap(g, nil)
var closure = func() { f() }
var viaClosure = closure
var once = fmt.Sprint(1)
var pair, other = two()
var _, third io.Writer = pairOf()
var constant = 3
var inFunc = func() any { var _ io.Writer = (*T)(nil); return Q{} }

func two() (int, int)                    { return 1, 2 }
func pairOf() (*T, *T)                   { return nil, nil }
`

func initRefsOf(t *testing.T, src string) []manifest.InitRef {
	t.Helper()
	in := func(p string) bool { return p == edgesPath }
	return edgesOf(t, src, Options{InRules: in}).InitRefs
}

func refEdges(r manifest.InitRef) []string {
	var out []string
	for _, e := range r.Edges {
		k := "CALL"
		if e.Kind == manifest.EdgeCreates {
			k = "CREATES"
		}
		out = append(out, k+" "+e.Owner+" "+e.Name)
	}
	return out
}

func refsOf(refs []manifest.InitRef, v string) []manifest.InitRef {
	var out []manifest.InitRef
	for _, r := range refs {
		if r.Var == v {
			out = append(out, r)
		}
	}
	return out
}

func TestAnInitialiserRecordsTheFunctionsAndMethodsItNames(t *testing.T) {
	refs := initRefsOf(t, initSrc)
	for _, tc := range []struct {
		v    string
		want []string
	}{
		{"example.com/p.h", []string{"CREATES example.com/p handler"}},
		{"example.com/p.b", []string{"CALL example.com/p wrap", "CREATES example.com/p g"}},
		{"example.com/p.closure", []string{"CREATES example.com/p/p.go init.func1"}},
	} {
		got := refsOf(refs, tc.v)
		if len(got) != 1 || !slices.Equal(refEdges(got[0]), tc.want) {
			t.Errorf("%s: got %+v, want edges %q", tc.v, got, tc.want)
		}
	}
	for _, v := range []string{"example.com/p.viaClosure", "example.com/p.constant", "example.com/p.once"} {
		if got := refsOf(refs, v); len(got) != 0 {
			t.Errorf("%s: got %+v, want no entry", v, got)
		}
	}
}

func TestAnInitialiserRecordsTheTypesItConvertsToAnInterface(t *testing.T) {
	refs := initRefsOf(t, initSrc)
	reg := refsOf(refs, "example.com/p.Reg")
	if len(reg) != 1 || !slices.Equal(reg[0].Converted, []manifest.Converted{{Type: "example.com/p.Q"}}) || len(reg[0].Edges) != 0 {
		t.Errorf("Reg: %+v", reg)
	}
	var blank []manifest.InitRef
	for _, r := range refsOf(refs, "") {
		blank = append(blank, r)
	}
	var edges, convs int
	for _, r := range blank {
		if slices.Equal(refEdges(r), []string{"CREATES example.com/p f"}) {
			edges++
		}
		if slices.Equal(r.Converted, []manifest.Converted{{Type: "example.com/p.T"}}) {
			convs++
		}
	}
	if edges != 1 || convs < 2 {
		t.Errorf("blank initialisers: %d with an edge to f, %d converting T (want 1 and at least 2): %+v", edges, convs, blank)
	}
}

func TestAnInitialiserNamesItsFirstVariableAndAClosureKeepsItsOwnEdges(t *testing.T) {
	refs := initRefsOf(t, initSrc)
	for _, r := range refs {
		if slices.Contains(refEdges(r), "CALL example.com/p f") {
			t.Errorf("%+v holds an edge the closure's own body makes", r)
		}
	}
	for _, r := range refsOf(refs, "example.com/p.inFunc") {
		if len(r.Converted) != 0 {
			t.Errorf("inFunc holds what its closure body converts: %+v", r)
		}
	}
	m := edgesOf(t, initSrc, Options{InRules: func(p string) bool { return p == edgesPath }})
	if got := edgeLines(probe(t, m, edgesPath+"/p.go", "init.func1")); !slices.Contains(got, "CALL func example.com/p f func()/0") {
		t.Errorf("the closure's probe lacks its edge to f: %q", got)
	}
}

func TestTwoVariablesThatNameOneFunctionGiveItToTheFirstInInitialisationOrder(t *testing.T) {
	refs := initRefsOf(t, initSrc)
	var order []string
	for _, r := range refs {
		if slices.Contains(refEdges(r), "CREATES example.com/p g") {
			order = append(order, r.Var)
		}
	}
	if want := []string{"example.com/p.b", "example.com/p.a"}; !slices.Equal(order, want) {
		t.Errorf("the variables that name g, in the order the manifest lists them: %q, want %q (a is written first and initialises second)", order, want)
	}
}

func TestAMultiValueInitialiserNamesItsFirstVariableOrNoneWhenBlank(t *testing.T) {
	refs := initRefsOf(t, initSrc)
	if got := refsOf(refs, "example.com/p.pair"); len(got) != 1 || !slices.Equal(refEdges(got[0]), []string{"CALL example.com/p two"}) {
		t.Errorf("pair: %+v", got)
	}
	if got := refsOf(refs, "example.com/p.other"); len(got) != 0 {
		t.Errorf("other: %+v", got)
	}
}

func TestAConstantInitialiserRecordsNothingForTheCodeInsideIt(t *testing.T) {
	src := `package p

func g() {}

var n = len([1]func(){func() { g() }})
`
	if refs := initRefsOf(t, src); len(refs) != 0 {
		t.Errorf("got %+v", refs)
	}
}

const linknameSrc = `package p

import _ "unsafe"

//go:linkname pushed example.com/q.Pushed
func pushed() {}

//go:linkname pulled example.com/q.Real
func pulled()

//go:linkname marked
func marked() {}

//go:linkname gen example.com/q.Gen
func gen[T any]() {}

//go:linkname v example.com/q.v
var v int

//go:linkname
//go:linkname a b c
// go:linkname spaced example.com/q.S
func plain() {}
`

func TestALinknameDirectiveRecordsTheLocalFunctionAndTheTarget(t *testing.T) {
	m := edgesOf(t, linknameSrc, Options{})
	want := []manifest.Linkname{
		{Local: "pushed", Target: "example.com/q.Pushed"},
		{Target: "example.com/q.Real"},
		{Local: "marked"},
		{Local: "gen[...]", Target: "example.com/q.Gen"},
		{Target: "example.com/q.v"},
	}
	if !slices.Equal(m.Linknames, want) {
		t.Errorf("got %+v\nwant %+v", m.Linknames, want)
	}
}

func TestAPackageNotedForAssemblyIsMarkedInItsManifest(t *testing.T) {
	if edgesOf(t, initSrc, Options{}).Assembly {
		t.Error("a package compiled without assembly is marked")
	}
	if !edgesOf(t, initSrc, Options{Assembly: true}).Assembly {
		t.Error("a package compiled with assembly is not marked")
	}
}
