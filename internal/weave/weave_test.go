package weave

import (
	"go/importer"
	"go/token"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

func weaveOne(t *testing.T, opts Options, files ...Input) *Result {
	t.Helper()
	fset := token.NewFileSet()
	opts.Fset = fset
	opts.Importer = importer.ForCompiler(fset, "gc", nil)
	res, err := Weave(files, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

type probeName struct{ class, method string }

func names(p *manifest.Package) []probeName {
	var out []probeName
	for _, c := range p.Classes {
		for _, pr := range c.Probes {
			out = append(out, probeName{c.Name, pr.Method})
		}
	}
	return out
}

func probe(t *testing.T, p *manifest.Package, class, method string) manifest.Probe {
	t.Helper()
	for _, c := range p.Classes {
		if c.Name != class {
			continue
		}
		for _, pr := range c.Probes {
			if pr.Method == method {
				return pr
			}
		}
	}
	t.Fatalf("no probe %s %s in %+v", class, method, names(p))
	return manifest.Probe{}
}

const shopSrc = `package orders

import "context"

type Service struct{ n int }

func (s *Service) Place(ctx context.Context, id string) error {
	f := func() { s.n++ }
	f()
	return nil
}

func (Service) Count(_ int, xs ...string) (int, error) { return len(xs), nil }

func helper(a, b int) int {
	return a + b
}
`

func TestEntryProbesKeepLines(t *testing.T) {
	res := weaveOne(t, Options{Path: "example.com/shop/orders"}, Input{Name: "/src/orders/service.go", Src: []byte(shopSrc)})
	got := string(res.Files[0])
	want := "//line /src/orders/service.go:1\n" + strings.NewReplacer(
		"error {\n", "error {otherlode_c[0]++;\n",
		"f := func() {", "f := func() {otherlode_c[1]++;",
		"(int, error) {", "(int, error) {otherlode_c[2]++;",
		"b int) int {", "b int) int {otherlode_c[3]++;",
	).Replace(shopSrc)
	if got != want {
		t.Fatalf("woven source:\n%s\nwant:\n%s", got, want)
	}
	if res.Manifest.Counters != 4 || res.Manifest.Path != "example.com/shop/orders" {
		t.Fatalf("manifest %+v", res.Manifest)
	}
}

func TestManifestShape(t *testing.T) {
	res := weaveOne(t, Options{Path: "example.com/shop/orders"}, Input{Name: "/src/orders/service.go", Src: []byte(shopSrc)})
	m := res.Manifest
	want := []manifest.Class{
		{Name: "example.com/shop/orders.Service", SourceFile: "service.go", Kind: manifest.KindType, Probes: []manifest.Probe{
			{Counter: 0, Method: "Place", Descriptor: "func(context.Context, string) error", Line: 7, ParamNames: []string{"ctx", "id"}},
			{Counter: 1, Method: "Place.func1", Descriptor: "func()", Line: 8, Lambda: true},
			{Counter: 2, Method: "Count", Descriptor: "func(int, ...string) (int, error)", Line: 13, ParamNames: []string{"_", "xs"}},
		}},
		{Name: "example.com/shop/orders/service.go", SourceFile: "service.go", Kind: manifest.KindFile, Probes: []manifest.Probe{
			{Counter: 3, Method: "helper", Descriptor: "func(int, int) int", Line: 15, Static: true, ParamNames: []string{"a", "b"}},
		}},
	}
	if !slices.EqualFunc(m.Classes, want, classEqual) {
		t.Fatalf("classes:\n got %+v\nwant %+v", m.Classes, want)
	}
}

func classEqual(a, b manifest.Class) bool {
	return a.Name == b.Name && a.SourceFile == b.SourceFile && a.Kind == b.Kind && slices.EqualFunc(a.Probes, b.Probes, func(x, y manifest.Probe) bool {
		return x.Counter == y.Counter && x.Method == y.Method && x.Descriptor == y.Descriptor && x.Line == y.Line &&
			x.Lambda == y.Lambda && x.Static == y.Static && slices.Equal(x.ParamNames, y.ParamNames)
	})
}

func TestQualifiedDescriptorTypes(t *testing.T) {
	src := `package p

type Order struct{}

func Take(o *Order, m map[string][]Order, c chan<- error) func() {
	return nil
}

func Gen[T any, K comparable](x T, k K) T {
	return x
}
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
	if d := probe(t, m, "example.com/p/p.go", "Take").Descriptor; d != "func(*example.com/p.Order, map[string][]example.com/p.Order, chan<- error) func()" {
		t.Fatalf("Take descriptor %q", d)
	}
	if d := probe(t, m, "example.com/p/p.go", "Gen[...]").Descriptor; d != "func[T any, K comparable](T, K) T" {
		t.Fatalf("Gen descriptor %q", d)
	}
}

func TestInitAndPackageClosureNames(t *testing.T) {
	a := `package p

var f = func() int { return 1 }

func init() { func() {}() }
`
	b := `package p

var g, h = func() {}, func() { func() {}() }

func init() {}
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/a.go", Src: []byte(a)}, Input{Name: "/p/b.go", Src: []byte(b)}).Manifest
	want := []probeName{
		{"example.com/p/a.go", "init.func1"},
		{"example.com/p/a.go", "init.0"},
		{"example.com/p/a.go", "init.0.func1"},
		{"example.com/p/b.go", "init.func2"},
		{"example.com/p/b.go", "init.func3"},
		{"example.com/p/b.go", "init.func3.1"},
		{"example.com/p/b.go", "init.1"},
	}
	sameNames(t, m, want)
}

func sameNames(t *testing.T, m *manifest.Package, want []probeName) {
	t.Helper()
	got := names(m)
	cmp := func(a, b probeName) int { return strings.Compare(a.class+" "+a.method, b.class+" "+b.method) }
	slices.SortFunc(got, cmp)
	slices.SortFunc(want, cmp)
	if !slices.Equal(got, want) {
		t.Fatalf("names:\n got %v\nwant %v", got, want)
	}
}

func TestPackageClosuresFollowInitOrder(t *testing.T) {
	a := `package p

var A = func() int { return B() }()

var C = func() int { return D }()

var D = 1 + func() int { return 1 }()
`
	b := `package p

var B = func() func() int { return func() int { return 1 } }()
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/a.go", Src: []byte(a)}, Input{Name: "/p/b.go", Src: []byte(b)}).Manifest
	sameNames(t, m, []probeName{
		{"example.com/p/a.go", "init.func1"},
		{"example.com/p/a.go", "init.func2"},
		{"example.com/p/b.go", "init.func3"},
		{"example.com/p/b.go", "init.func3.1"},
		{"example.com/p/a.go", "init.func4"},
	})
	if p := probe(t, m, "example.com/p/a.go", "init.func1"); p.Line != 7 {
		t.Fatalf("D's closure is %+v", p)
	}
}

func TestCodeTheCompilerDropsHasNoProbe(t *testing.T) {
	src := `package p

const debug = false

func F(x bool) int {
	if debug {
		func() {}()
	}
	if !debug {
	} else {
		func() {}()
	}
	for false {
		func() {}()
	}
	for func() {}(); false; func() {}() {
	}
	if debug && func() bool { return true }() {
	}
	if true || func() bool { return true }() {
	}
	if x && debug {
		func() {}()
	}
	func() {}()
	if true {
		return 1
	}
	func() {}()
	return 2
}

func G() {
	goto L
	func() {}()
L:
	func() {}()
	panic(1)
	func() {}()
}
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
	sameNames(t, m, []probeName{
		{"example.com/p/p.go", "F"},
		{"example.com/p/p.go", "F.func1"},
		{"example.com/p/p.go", "F.func2"},
		{"example.com/p/p.go", "G"},
		{"example.com/p/p.go", "G.func1"},
		{"example.com/p/p.go", "G.func2"},
	})
	if p := probe(t, m, "example.com/p/p.go", "F.func2"); p.Line != 25 {
		t.Fatalf("F.func2 is %+v", p)
	}
}

func TestConstantSwitchKeepsOneClause(t *testing.T) {
	src := `package p

import "unsafe"

const debug = false

func A() {
	switch "linux" {
	case "windows":
		func() {}()
	case "linux":
		func() {}()
	}
	func() {}()
}

func B(x int) {
	switch {
	case x > 1:
		func() {}()
	case debug:
		func() {}()
	}
	switch {
	default:
		func() {}()
	case false:
		func() {}()
	}
	switch {
	case true:
		func() {}()
		fallthrough
	case func() bool { return true }():
		func() {}()
	}
	switch 2 {
	case 1:
		func() {}()
	}
	_ = unsafe.Sizeof(func() {})
	func() {}()
}
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
	sameNames(t, m, []probeName{
		{"example.com/p/p.go", "A"},
		{"example.com/p/p.go", "A.func1"},
		{"example.com/p/p.go", "A.func2"},
		{"example.com/p/p.go", "B"},
		{"example.com/p/p.go", "B.func1"},
		{"example.com/p/p.go", "B.func2"},
		{"example.com/p/p.go", "B.func3"},
		{"example.com/p/p.go", "B.func4"},
		{"example.com/p/p.go", "B.func5"},
		{"example.com/p/p.go", "B.func6"},
		{"example.com/p/p.go", "B.func7"},
	})
	if p := probe(t, m, "example.com/p/p.go", "A.func1"); p.Line != 12 {
		t.Fatalf("A.func1 is %+v", p)
	}
	if p := probe(t, m, "example.com/p/p.go", "B.func3"); p.Line != 26 {
		t.Fatalf("B.func3 is %+v", p)
	}
	if p := probe(t, m, "example.com/p/p.go", "B.func7"); p.Line != 42 {
		t.Fatalf("B.func7 is %+v", p)
	}
}

func TestRangeOverFuncTypeParameter(t *testing.T) {
	src := `package p

func G[S ~func(func(int) bool)](s S) {
	for range s {
		func() {}()
	}
	func() {}()
}

func H[S interface{ ~func(func(int) bool) | ~func(func(int) bool, int) }](s S) {}

func I[S func(func(int) bool)](s S) {
	for range s {
		func() {}()
	}
}
`
	got := methods(weaveOne(t, Options{Path: "example.com/p", ScopedRanges: true}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest)
	want := []string{"G[...]", "G[...]-range1.1", "G[...].func1", "H[...]", "I[...]", "I[...]-range1.1"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestLeadingByteOrderMarkIsDropped(t *testing.T) {
	src := "\xef\xbb\xbfpackage p\n\nfunc F() {}\n"
	res := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte(src)})
	if want := "//line /p/p.go:1\npackage p\n\nfunc F() {otherlode_c[0]++;}\n"; string(res.Files[0]) != want {
		t.Fatalf("woven %q", res.Files[0])
	}
}

const rangeSrc = `package p

func seq(yield func(int) bool) { yield(1) }

func a() {
	f := func() {
		for range seq {
			func() {}()
			for range seq {
				func() { func() {}() }()
			}
		}
		func() {}()
	}
	f()
	for range seq {
		func() {
			for range seq {
				func() {}()
			}
		}()
	}
	for range []int{1} {
		func() {}()
	}
	func() {}()
}

type T struct{}

func (T) M() {
	for range seq {
		func() {}()
	}
	func() {}()
}

type B[V any] struct{ v V }

func (b *B[V]) Get() V { f := func() V { return b.v }; return f() }

func Gen[V any](x V) V { func() {}(); return x }
`

func TestClosureNamesGo126(t *testing.T) {
	m := weaveOne(t, Options{Path: "example.com/p", ScopedRanges: false}, Input{Name: "/p/p.go", Src: []byte(rangeSrc)}).Manifest
	want := []string{"seq", "a", "a.func1", "a.func1.1", "a.func1.2", "a.func1.2.1", "a.func1.3", "a.func2", "a.func2.1", "a.func3", "a.func4", "M", "M.func1", "M.func2", "Get", "Get.func1", "Gen[...]", "Gen[...].func1"}
	if got := methods(m); !slices.Equal(got, want) {
		t.Fatalf("names:\n got %v\nwant %v", got, want)
	}
}

func TestClosureNamesGo127(t *testing.T) {
	m := weaveOne(t, Options{Path: "example.com/p", ScopedRanges: true}, Input{Name: "/p/p.go", Src: []byte(rangeSrc)}).Manifest
	want := []string{"seq", "a", "a.func1", "a.func1-range1.1", "a.func1-range1-range1.1", "a.func1-range1-range1.1.1", "a.func1.1", "a-range1.1", "a-range1.1-range1.1", "a.func2", "a.func3", "M", "M-range1.1", "M.func1", "Get", "Get.func1", "Gen[...]", "Gen[...].func1"}
	if got := methods(m); !slices.Equal(got, want) {
		t.Fatalf("names:\n got %v\nwant %v", got, want)
	}
}

func methods(m *manifest.Package) []string {
	var probes []manifest.Probe
	for _, c := range m.Classes {
		probes = append(probes, c.Probes...)
	}
	slices.SortFunc(probes, func(a, b manifest.Probe) int { return a.Counter - b.Counter })
	var out []string
	for _, p := range probes {
		out = append(out, p.Method)
	}
	return out
}

func TestRaceBuildCallsNoraceHelper(t *testing.T) {
	res := weaveOne(t, Options{Path: "example.com/p", Race: true}, Input{Name: "/p/p.go", Src: []byte("package p\n\nfunc F() {}\n")})
	if got := string(res.Files[0]); !strings.Contains(got, "func F() {otherlode_h(0);}") {
		t.Fatalf("woven: %s", got)
	}
	gen := string(res.Gen)
	if !strings.Contains(gen, "//go:norace\n//go:nosplit\nfunc otherlode_h(i int) { otherlode_c[i]++ }") {
		t.Fatalf("gen: %s", gen)
	}
}

func TestGeneratedFileHoldsCountersAndManifest(t *testing.T) {
	res := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte("package p\n\nfunc F() {}\n")})
	gen := string(res.Gen)
	for _, s := range []string{"package p\n", "var otherlode_c [1]uint64\n", "var otherlode_m = \""} {
		if !strings.Contains(gen, s) {
			t.Fatalf("gen lacks %q:\n%s", s, gen)
		}
	}
	if strings.Contains(gen, "otherlode_h") {
		t.Fatalf("non-race gen has the helper:\n%s", gen)
	}
}

func TestRefusesOurPrefixInSource(t *testing.T) {
	fset := token.NewFileSet()
	_, err := Weave([]Input{{Name: "/p/p.go", Src: []byte("package p\n\nfunc F(otherlode_c []int) {}\n")}}, Options{Path: "example.com/p", Fset: fset, Importer: importer.ForCompiler(fset, "gc", nil)})
	if err == nil || !strings.Contains(err.Error(), "otherlode_c") {
		t.Fatalf("err = %v", err)
	}
}

func TestBodylessFunctionIsSkipped(t *testing.T) {
	src := "package p\n\nimport _ \"unsafe\"\n\n//go:linkname now runtime.nanotime\nfunc now() int64\n\nfunc F() {}\n"
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
	want := []manifest.Skipped{{Class: "example.com/p/p.go", Reason: "function now has no Go body"}}
	if !slices.Equal(m.Skipped, want) {
		t.Fatalf("skipped %+v", m.Skipped)
	}
	if got := methods(m); !slices.Equal(got, []string{"F"}) {
		t.Fatalf("probes %v", got)
	}
}

func TestBlankFunctionsHaveNoProbe(t *testing.T) {
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p.go", Src: []byte("package p\n\nfunc _() {}\n\nfunc F() {}\n")}).Manifest
	if got := methods(m); !slices.Equal(got, []string{"F"}) {
		t.Fatalf("probes %v", got)
	}
}

const kindSrc = `package util

type T struct{}

func (T) M() { func() {}() }

type G[V any] struct{ v V }

func (g *G[V]) Get() V { f := func() V { return g.v }; return f() }

type PA = *T

func (PA) N() {}

func F() { func() {}() }

var V = func() int { return 1 }
`

func TestClassKindComesFromTheWeaversChoice(t *testing.T) {
	m := weaveOne(t, Options{Path: "example.com/x/util.go"}, Input{Name: "/x/util.go/util.go", Src: []byte(kindSrc)},
		Input{Name: "/x/util.go/vars.go", Src: []byte("package util\n\nvar W = func() {}\n")}).Manifest
	want := map[string]manifest.Kind{
		"example.com/x/util.go.T":       manifest.KindType,
		"example.com/x/util.go.G":       manifest.KindType,
		"example.com/x/util.go/util.go": manifest.KindFile,
		"example.com/x/util.go/vars.go": manifest.KindFile,
	}
	if len(m.Classes) != len(want) {
		t.Fatalf("classes %+v", m.Classes)
	}
	for _, c := range m.Classes {
		if k, ok := want[c.Name]; !ok || c.Kind != k {
			t.Errorf("class %s kind %d, want %d", c.Name, c.Kind, k)
		}
	}
	for class, methods := range map[string][]string{
		"example.com/x/util.go.T":       {"M", "M.func1", "N"},
		"example.com/x/util.go.G":       {"Get", "Get.func1"},
		"example.com/x/util.go/util.go": {"F", "F.func1", "init.func1"},
	} {
		for _, me := range methods {
			probe(t, m, class, me)
		}
	}
}
