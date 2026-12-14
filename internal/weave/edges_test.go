package weave

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const edgesPath = "example.com/p"

const edgesSrc = `package p

import (
	"fmt"
	"sort"
	"strings"
)

type T struct{ n int }

func (t *T) Inc()     { t.n++ }
func (t T) Get() int  { return t.n }

type Base struct{}

func (Base) Hello() string { return "hi" }

type Derived struct {
	Base
	*T
}

type Iface interface{ Hello() string }

type Outer interface {
	Iface
	Close() error
}

type Box[E any] struct{ v []E }

func (b *Box[E]) Add(x E) { b.v = append(b.v, x) }

func Map[A, B any](xs []A, f func(A) B) []B { return nil }

func target()          {}
func other(x int) int  { return x }

func direct()  { target(); other(1) }

func method(t *T) { t.Inc(); _ = t.Get() }

func promoted(d Derived) { d.Hello(); d.Inc() }

func iface(i Iface) { i.Hello() }

func outer(o Outer) { o.Hello(); o.Close() }

func goDefer() {
	go target()
	defer other(2)
}

func value() {
	f := target
	_ = f
	apply(other)
}

func apply(f func(int) int) int { return f(0) }

func methodValue(t *T, i Iface) {
	f := t.Inc
	g := t.Get
	h := i.Hello
	_, _, _ = f, g, h
}

func methodExpr() {
	f := (*T).Inc
	g := T.Get
	h := Iface.Hello
	_, _, _ = f, g, h
	_ = T.Get(T{})
}

func closure() {
	f := func() { target() }
	f()
}

func nested() {
	func() {
		func() { other(3) }()
		target()
	}()
}

func generic(b *Box[int]) {
	Map([]int{1}, func(x int) string { return "" })
	b.Add(1)
	_ = Map[int, string]
}

func stdlib() {
	strings.ToUpper("x")
	fmt.Println()
	sort.Ints(nil)
	var sb strings.Builder
	sb.WriteString("x")
}

func throughVar(f func()) { f() }

func inRange(seq func(func(int) bool)) {
	for range seq {
		target()
		func() { other(5) }()
	}
}

func constraint[S fmt.Stringer](s S) string { return s.String() }

func anonymous[X interface{ M() }](x X) { x.M() }

func again() { target(); target() }

var pkgClosure = func() { target() }

var table = map[string]func(){"a": target}
`

func edgeLines(pr manifest.Probe) []string {
	var out []string
	for _, e := range pr.Edges {
		k := map[manifest.EdgeKind]string{manifest.EdgeCall: "CALL", manifest.EdgeCreates: "CREATES"}[e.Kind]
		f := map[manifest.Form]string{manifest.FormMethod: "method", manifest.FormFunction: "func", manifest.FormInterface: "interface", manifest.FormUnnamed: "unnamed"}[e.Form]
		g := ""
		if e.Generic {
			g = " generic"
		}
		out = append(out, fmt.Sprintf("%s %s %s %s %s%s/%d", k, f, e.Owner, e.Name, e.Descriptor, g, e.Arity))
	}
	return out
}

func allRules(string) bool { return true }

func edgesOf(t *testing.T, src string, opts Options) *manifest.Package {
	t.Helper()
	if opts.Path == "" {
		opts.Path = edgesPath
	}
	if opts.InRules == nil {
		opts.InRules = allRules
	}
	return weaveOne(t, opts, Input{Name: "/src/p/p.go", Src: []byte(src)}).Manifest
}

func TestEveryShapeOfReferenceGetsItsEdge(t *testing.T) {
	m := edgesOf(t, edgesSrc, Options{})
	file := edgesPath + "/p.go"
	for _, tc := range []struct {
		class, method string
		want          []string
	}{
		{file, "direct", []string{
			"CALL func example.com/p target func()/0",
			"CALL func example.com/p other func(int) int/1",
		}},
		{file, "method", []string{
			"CALL method example.com/p.T Inc func()/0",
			"CALL method example.com/p.T Get func() int/0",
		}},
		{file, "promoted", []string{
			"CALL method example.com/p.Base Hello func() string/0",
			"CALL method example.com/p.T Inc func()/0",
		}},
		{file, "iface", []string{"CALL interface example.com/p.Iface Hello func() string/0"}},
		{file, "outer", []string{
			"CALL interface example.com/p.Iface Hello func() string/0",
			"CALL interface example.com/p.Outer Close func() error/0",
		}},
		{file, "goDefer", []string{
			"CALL func example.com/p target func()/0",
			"CALL func example.com/p other func(int) int/1",
		}},
		{file, "value", []string{
			"CREATES func example.com/p target func()/0",
			"CALL func example.com/p apply func(func(int) int) int/1",
			"CREATES func example.com/p other func(int) int/1",
		}},
		{file, "methodValue", []string{
			"CREATES method example.com/p.T Inc func()/0",
			"CREATES method example.com/p.T Get func() int/0",
			"CREATES interface example.com/p.Iface Hello func() string/0",
		}},
		{file, "methodExpr", []string{
			"CREATES method example.com/p.T Inc func()/0",
			"CREATES method example.com/p.T Get func() int/0",
			"CREATES interface example.com/p.Iface Hello func() string/0",
			"CALL method example.com/p.T Get func() int/0",
		}},
		{file, "closure", []string{"CREATES method example.com/p/p.go closure.func1 func()/0"}},
		{file, "closure.func1", []string{"CALL func example.com/p target func()/0"}},
		{file, "nested", []string{"CREATES method example.com/p/p.go nested.func1 func()/0"}},
		{file, "nested.func1", []string{
			"CREATES method example.com/p/p.go nested.func1.1 func()/0",
			"CALL func example.com/p target func()/0",
		}},
		{file, "nested.func1.1", []string{"CALL func example.com/p other func(int) int/1"}},
		{file, "generic", []string{
			"CALL func example.com/p Map[...] func[A any, B any]([]A, func(A) B) []B generic/2",
			"CREATES method example.com/p/p.go generic.func1 func(int) string/1",
			"CALL method example.com/p.Box Add func(E) generic/1",
			"CREATES func example.com/p Map[...] func[A any, B any]([]A, func(A) B) []B generic/2",
		}},
		{file, "stdlib", []string{
			"CALL func strings ToUpper func(string) string/1",
			"CALL func fmt Println func(...any) (int, error)/1",
			"CALL func sort Ints func([]int)/1",
			"CALL method strings.Builder WriteString func(string) (int, error)/1",
		}},
		{file, "throughVar", nil},
		{file, "inRange", []string{
			"CALL func example.com/p target func()/0",
			"CREATES method example.com/p/p.go inRange.func1 func()/0",
		}},
		{file, "inRange.func1", []string{"CALL func example.com/p other func(int) int/1"}},
		{file, "constraint[...]", []string{"CALL interface fmt.Stringer String func() string/0"}},
		{file, "anonymous[...]", []string{"CALL unnamed interface{M()} M func()/0"}},
		{file, "again", []string{"CALL func example.com/p target func()/0"}},
		{file, "init.func1", []string{"CALL func example.com/p target func()/0"}},
	} {
		if got := edgeLines(probe(t, m, tc.class, tc.method)); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.method, got, tc.want)
		}
	}
}

const droppedSrc = `package p

import "unsafe"

const debug = false

func target()         {}
func other(x int) int { return x }

func afterReturn() {
	return
	target()
}

func afterPanic() {
	panic("x")
	target()
}

func constantFalse() {
	if false {
		other(4)
	}
}

func namedConstant() {
	if debug {
		target()
	} else {
		other(1)
	}
}

func shortCircuit() {
	if false && other(1) == 0 {
		target()
	}
}

func switchDead() {
	switch 1 {
	case 1:
	case 2:
		target()
	}
}

func loopNever() {
	for false {
		target()
	}
}

func sizeof() uintptr {
	return unsafe.Sizeof(func() { target() })
}

func live() {
	if true {
		target()
	}
	_ = unsafe.Sizeof(0)
}
`

func TestNoEdgeFromCodeTheCompilerDrops(t *testing.T) {
	m := edgesOf(t, droppedSrc, Options{})
	file := edgesPath + "/p.go"
	for _, tc := range []struct {
		method string
		want   []string
	}{
		{"afterReturn", nil},
		{"afterPanic", nil},
		{"constantFalse", nil},
		{"namedConstant", []string{"CALL func example.com/p other func(int) int/1"}},
		{"shortCircuit", nil},
		{"switchDead", nil},
		{"loopNever", nil},
		{"sizeof", nil},
		{"live", []string{"CALL func example.com/p target func()/0"}},
	} {
		if got := edgeLines(probe(t, m, file, tc.method)); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.method, got, tc.want)
		}
	}
}

const unnamedSrc = `package p

type G[T any] interface{ M(T) }

func local() {
	type l interface{ N() }
	var x l
	x.N()
}

func generic(g G[int]) { g.M(1) }
`

func TestAnInterfaceTheServerCannotNameGetsAnUnnamedEdge(t *testing.T) {
	m := edgesOf(t, unnamedSrc, Options{})
	file := edgesPath + "/p.go"
	for method, want := range map[string]string{
		"local":   "CALL unnamed example.com/p.l N func()/0",
		"generic": "CALL unnamed example.com/p.G M func(T) generic/1",
	} {
		got := edgeLines(probe(t, m, file, method))
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: got %q, want %q", method, got, want)
		}
	}
}

func TestCallbackThroughAPackageVariableHasNoCaller(t *testing.T) {
	m := edgesOf(t, edgesSrc, Options{})
	for _, c := range m.Classes {
		for _, pr := range c.Probes {
			for _, e := range pr.Edges {
				if e.Name == "target" && e.Kind == manifest.EdgeCreates && pr.Method != "value" {
					t.Errorf("%s has a CREATES edge to target, which only the package variable's table creates", pr.Method)
				}
			}
		}
	}
}

func TestEdgesToPackagesOutsideTheRulesAreNotRecorded(t *testing.T) {
	in := func(p string) bool { return p == edgesPath }
	m := edgesOf(t, edgesSrc, Options{InRules: in})
	for _, c := range m.Classes {
		for _, pr := range c.Probes {
			for _, e := range pr.Edges {
				if e.Form != manifest.FormUnnamed && !strings.HasPrefix(e.Owner, edgesPath) {
					t.Errorf("%s has an edge to %s", pr.Method, e.Owner)
				}
			}
		}
	}
	if got := edgeLines(probe(t, m, edgesPath+"/p.go", "stdlib")); len(got) != 0 {
		t.Fatalf("stdlib: %q", got)
	}
}

func TestEdgesAreInSourceOrderOncePerCallee(t *testing.T) {
	m := edgesOf(t, edgesSrc, Options{})
	if got := edgeLines(probe(t, m, edgesPath+"/p.go", "again")); len(got) != 1 {
		t.Fatalf("again: %q", got)
	}
}

type refKey struct {
	caller int
	callee string
}

func oracle(t *testing.T, src string) map[refKey]bool {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "/src/p/p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", nil)}
	if _, err := conf.Check(edgesPath, fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	out := map[refKey]bool{}
	var visit func(root ast.Node, caller int)
	visit = func(root ast.Node, caller int) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				if n == root {
					return true
				}
				if caller != 0 {
					out[refKey{caller, fmt.Sprintf("lit@%d", line(n.Pos()))}] = true
				}
				visit(n.Body, line(n.Pos()))
				return false
			case *ast.Ident:
				fn, ok := info.Uses[n].(*types.Func)
				if !ok || caller == 0 || fn.Pkg() == nil {
					return true
				}
				name := strings.TrimSuffix(fn.Name(), "[...]")
				if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
					if _, ok := types.Unalias(recv.Type()).(*types.Interface); ok {
						out[refKey{caller, "unnamed." + name}] = true
						return true
					}
				}
				out[refKey{caller, fn.Pkg().Path() + "." + name}] = true
			}
			return true
		})
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				visit(d.Body, line(d.Pos()))
			}
		case *ast.GenDecl:
			visit(d, 0)
		}
	}
	return out
}

func TestNoReferenceIsDropped(t *testing.T) {
	m := edgesOf(t, edgesSrc, Options{})
	lambdaLine := map[string]int{}
	for _, c := range m.Classes {
		for _, pr := range c.Probes {
			if pr.Lambda {
				lambdaLine[c.Name+" "+pr.Method] = pr.Line
			}
		}
	}
	have := map[refKey]bool{}
	for _, c := range m.Classes {
		for _, pr := range c.Probes {
			for _, e := range pr.Edges {
				if e.Kind != manifest.EdgeCall && e.Kind != manifest.EdgeCreates {
					t.Errorf("%s: edge kind %d", pr.Method, e.Kind)
				}
				key := ""
				switch l, isLit := lambdaLine[e.Owner+" "+e.Name]; {
				case isLit:
					key = fmt.Sprintf("lit@%d", l)
				case e.Form == manifest.FormUnnamed:
					key = "unnamed." + e.Name
				case e.Form == manifest.FormFunction:
					key = e.Owner + "." + strings.TrimSuffix(e.Name, "[...]")
				default:
					key = e.Owner[:strings.LastIndex(e.Owner, ".")] + "." + e.Name
				}
				have[refKey{pr.Line, key}] = true
			}
		}
	}
	want := oracle(t, edgesSrc)
	for k := range want {
		if !have[k] {
			t.Errorf("reference %v has no edge", k)
		}
	}
	if len(want) < 40 {
		t.Fatalf("oracle found only %d references", len(want))
	}
}

func TestAGeneratedFileCarriesEdges(t *testing.T) {
	gen := "// Code generated by tool. DO NOT EDIT.\n\npackage p\n\nfunc Register(s *T) { s.Inc(); wire() }\n"
	hand := "package p\n\ntype T struct{}\n\nfunc (*T) Inc() {}\n\nfunc wire() {}\n"
	opts := Options{Path: edgesPath, InRules: allRules}
	res := weaveOne(t, opts, Input{Name: "/src/p/gen.go", Src: []byte(gen)}, Input{Name: "/src/p/t.go", Src: []byte(hand)})
	pr := probe(t, res.Manifest, edgesPath+"/gen.go", "Register")
	if !pr.Generated {
		t.Fatal("Register is not marked generated")
	}
	want := []string{"CALL method example.com/p.T Inc func()/0", "CALL func example.com/p wire func()/0"}
	if got := edgeLines(pr); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEdgesToThePackageItselfNeedNoRule(t *testing.T) {
	m := edgesOf(t, "package p\n\nfunc a() { b() }\n\nfunc b() {}\n", Options{InRules: func(string) bool { return false }})
	if got := edgeLines(probe(t, m, edgesPath+"/p.go", "a")); !slices.Equal(got, []string{"CALL func example.com/p b func()/0"}) {
		t.Fatalf("got %q", got)
	}
}
