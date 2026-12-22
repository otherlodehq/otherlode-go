package listing

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const fp = "example.com/p"

func unreadable(t *testing.T, srcs map[string]string, want string) {
	t.Helper()
	got, why := renderFiles(fp, srcs)
	if why == "" || got != nil {
		t.Fatalf("readable, want unreadable with %q", want)
	}
	if !strings.Contains(why, want) {
		t.Fatalf("reason %q lacks %q", why, want)
	}
}

func TestDotImport(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nimport . \"fmt\"\n\nfunc f() { Println() }\n"}, "dot import")
	unreadable(t, map[string]string{"a.go": "package p\n\nfunc f() {}\n", "b.go": "package p\n\nimport . \"fmt\"\n\nvar _ = Sprint\n"}, "dot import")
}

func TestConstantArrayLength(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

const N = 0x10
const (
	M int = 0b101
	K     = 1_0
)

func f(a [N]int, b [M]byte, c [K]string, d [0o7]int, e [(3)]int) {}
`})
	if d := probeOf(t, got, fp+"/a.go", "f").Descriptor; d != "func([16]int, [5]byte, [10]string, [7]int, [3]int)" {
		t.Fatal(d)
	}
	got = agree(t, fp, map[string]string{"a.go": "package p\n\nconst N = 4\nconst M = N*2 + 1\n\nfunc f(a [M]int, b [1 << 3]int, c [N / 3]int, d [-N + 5]int, e [M % N]int) {}\n"})
	if d := probeOf(t, got, fp+"/a.go", "f").Descriptor; d != "func([9]int, [8]int, [1]int, [1]int, [1]int)" {
		t.Fatal(d)
	}
	unreadable(t, map[string]string{"a.go": "package p\n\nconst (\n\tA = iota\n\tB\n)\n\nfunc f(a [B]int) {}\n"}, "array length")
	unreadable(t, map[string]string{"a.go": "package p\n\nimport \"unsafe\"\n\nfunc f(a [unsafe.Sizeof(0)]int) {}\n"}, "array length")
	got = agree(t, fp, map[string]string{"a.go": "package p\n\nconst N = len(\"héllo\")\n\nfunc f(a [N]int) {}\n"})
	if d := probeOf(t, got, fp+"/a.go", "f").Descriptor; d != "func([6]int)" {
		t.Fatal(d)
	}
	unreadable(t, map[string]string{"a.go": "package p\n\nvar v [3]int\n\nconst N = len(v)\n\nfunc f(a [N]int) {}\n"}, "array length")
	unreadable(t, map[string]string{"a.go": "package p\n\nconst N uint8 = 3\n\nfunc f(a [^N]int, b [N.x]int) {}\n"}, "array length")
	unreadable(t, map[string]string{"a.go": "package p\n\nimport \"io\"\n\nfunc f(a [io.SeekEnd]int) {}\n"}, "array length")
}

func TestCgo(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\n// #include <stdio.h>\nimport \"C\"\n\nfunc f() {}\n"}, "cgo")
}

func TestInterfaceLiteral(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import (
	"fmt"
	"io"
)

func f(x interface {
	zeta()
	Beta(a, b int) (n int, err error)
	Alpha(...string) string
	alpha()
	io.Reader
	fmt.Stringer
	error
}, y interface{}, z any) {
}

func g[T interface{ ~int | string }, U interface{ io.Reader }, V ~[]T](v V) {}
`})
	want := "func(interface{Alpha(...string) string; Beta(a int, b int) (n int, err error); alpha(); zeta(); io.Reader; fmt.Stringer; error}, interface{}, any)"
	if d := probeOf(t, got, fp+"/a.go", "f").Descriptor; d != want {
		t.Fatalf("%s\n%s", d, want)
	}
}

func TestStructTagsAreLeftOut(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": "package p\n\nimport \"io\"\n\nfunc f(x struct {\n\tA, B int `json:\"a\\\\b\"`\n\tC string \"k:\\\"v\\\"\\n\"\n\tio.Reader\n\t*T\n\t_ int\n}) {}\n\ntype T struct{}\n"})
	want := "func(struct{A int; B int; C string; io.Reader; *example.com/p.T; _ int})"
	if d := probeOf(t, got, fp+"/a.go", "f").Descriptor; d != want {
		t.Fatalf("%s\n%s", d, want)
	}
}

func TestAliasedImport(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import (
	ctx "context"
	str "strings"
	_ "os"
)

func f(c ctx.Context, b *str.Builder) {}
`})
	pk := got.Classes[0].Packages
	if len(pk) != 3 || pk[1] != (manifest.GoPackage{Path: "context", Name: "context"}) || pk[2] != (manifest.GoPackage{Path: "strings", Name: "strings"}) {
		t.Fatal(pk)
	}
}

func TestImportPathNotEndingInPackageName(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": "package p\n\nimport \"math/rand/v2\"\n\nfunc f(r *rand.Rand) {}\n"})
	if pk := got.Classes[0].Packages[1]; pk != (manifest.GoPackage{Path: "math/rand/v2", Name: "rand"}) {
		t.Fatal(pk)
	}
	got, why := renderFiles(fp, map[string]string{"a.go": "package p\n\nimport \"example.com/yaml.v3\"\n\nfunc f(n *yaml.Node, m yaml.Marshaler) error { return nil }\n"})
	if why != "" {
		t.Fatal(why)
	}
	c := got.Classes[0]
	if c.Probes[0].Descriptor != "func(*example.com/yaml.v3.Node, example.com/yaml.v3.Marshaler) error" || c.Packages[1] != (manifest.GoPackage{Path: "example.com/yaml.v3", Name: "yaml"}) {
		t.Fatalf("%+v", c)
	}
}

func TestGenerics(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import "sort"

type List[T any] struct{ xs []T }

type Pair[K comparable, V any] struct{}

func F[K comparable, V any](m map[K]V) []K { return nil }

func G[T ~int | ~string, S ~[]T](s S, p Pair[K2, T], l List[int]) {}

type K2 string

func (l *List[U]) Add(x U) {}

func (l List[_]) Len() int { return 0 }

func (p Pair[A, B]) Get(a A, b B, s sort.Interface) (A, B) { var a1 A; var b1 B; return a1, b1 }
`})
	if m := probeOf(t, got, fp+"/a.go", "F[...]"); m.Descriptor != "func[K comparable, V any](map[K]V) []K" {
		t.Fatal(m.Descriptor)
	}
	probeOf(t, got, fp+".List", "Add")
	probeOf(t, got, fp+".Pair", "Get")
}

func TestInitAcrossFiles(t *testing.T) {
	got := agree(t, fp, map[string]string{
		"b.go": "package p\n\nfunc init() {}\n\nfunc init() {}\n",
		"a.go": "package p\n\nfunc init() {}\n\nfunc helper() {}\n",
	})
	var names []string
	for _, c := range got.Classes {
		for _, p := range c.Probes {
			names = append(names, c.Name+" "+p.Method)
		}
	}
	if strings.Join(names, ",") != fp+"/a.go init.0,"+fp+"/a.go helper,"+fp+"/b.go init.1,"+fp+"/b.go init.2" {
		t.Fatal(names)
	}
}

func TestReceivers(t *testing.T) {
	agree(t, fp, map[string]string{"a.go": `package p

type T struct{}

func (t T) Value(a int)    {}
func (t *T) Pointer(b int) {}
func (*T) Anonymous(_ int) {}
func (T) init()            {}
`})
}

func TestTypeAndMethodsInDifferentFiles(t *testing.T) {
	got := agree(t, fp, map[string]string{
		"a.go": "package p\n\ntype T struct{}\n\nfunc free() {}\n",
		"b.go": "package p\n\nfunc (T) M() {}\n",
	})
	for _, c := range got.Classes {
		if c.Name == fp+".T" && c.SourceFile != "a.go" {
			t.Fatal(c.SourceFile)
		}
	}
}

func TestFileWithNoFunction(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": "package p\n\ntype T struct{}\n\nvar V = 1\n"})
	if len(got.Classes) != 0 {
		t.Fatal(got.Classes)
	}
	unreadable(t, map[string]string{"a.go": "package p\n\nfunc f() {}\n", "b.go": "package p\n\nimport . \"fmt\"\n\nvar _ = Sprint\n"}, "dot import")
}

func TestGeneratedFile(t *testing.T) {
	got := agree(t, fp, map[string]string{
		"a.go": "// Code generated by tool. DO NOT EDIT.\n\npackage p\n\nfunc f() {}\n",
		"b.go": "package p\n\nfunc g() {}\n",
	})
	if !probeOf(t, got, fp+"/a.go", "f").Generated || probeOf(t, got, fp+"/b.go", "g").Generated {
		t.Fatal("generated marks")
	}
}

func TestParseError(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nfunc f( {\n"}, "does not parse")
}

func TestReceiverOnAlias(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": "package p\n\ntype T struct{}\n\ntype A = T\n\ntype B = A\n\nfunc (*B) M(x int) {}\n"})
	probeOf(t, got, fp+".T", "M")
	unreadable(t, map[string]string{"a.go": "package p\n\ntype A = struct{}\n\nfunc (A) M() {}\n"}, "alias")
	unreadable(t, map[string]string{"a.go": "package p\n\ntype A[P any] = []P\n\nfunc (A) M() {}\n"}, "alias")
	unreadable(t, map[string]string{"a.go": "package p\n\nimport \"io\"\n\nfunc (io.Reader) M() {}\n"}, "receiver")
}

func TestUnresolvableImport(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nimport \"example.com/unknown\"\n\nfunc f(x unknown.T) {}\n"}, "could not be read")
}

func TestReservedIdentifierAndLineDirective(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nfunc otherlode_x() {}\n"}, "reserves")
	unreadable(t, map[string]string{"a.go": "//line orig.go:1\npackage p\n\nfunc f() {}\n"}, "//line")
	if _, why := renderFiles(fp, map[string]string{"a.go": "//line :1\npackage p\n\nfunc f() {}\n"}); why != "" {
		t.Fatal(why)
	}
}

func TestShadowedBuiltinsAndAliases(t *testing.T) {
	agree(t, fp, map[string]string{"a.go": `package p

type error struct{}
type any = int
type byte uint16

type A = struct{ x int }

func f(a error, b any, c byte, d A, e []rune, g map[string]interface{}) {}
`})
}

func TestTypeExpressionShapes(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import (
	"context"
	"unsafe"
)

type Opt func(*T)

type T struct{}

func f(a chan<- int, b <-chan int, c chan (<-chan int), d chan<- chan int, e <-chan chan int, g chan<- (<-chan int)) {}

func h(fn func(ctx context.Context, opts ...Opt) (n int, err error), p unsafe.Pointer, q (int), r [][2]*[3]T, s func(int, string) error, t func() (int, error), u func(x int) (y string)) {}

func v(xs ...func(a, b int)) (int, string, error) { return 0, "", nil }

func w(a ...interface{}) {}

func x() (r struct{}) { return }
`})
	_ = got
}

func TestFunctionLiteralPackages(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import (
	"io"
	"net/http"
	"sync"
)

func f(err error, x int) {
	go func(r io.Reader) {}(nil)
	if err != nil {
		defer func(w http.ResponseWriter) {}(nil)
	}
	for i := 0; i < x; i++ {
		_ = func(m *sync.Mutex) {}
	}
}

var h = func(w http.ResponseWriter, r *http.Request) {}
`})
	if len(got.Classes[0].Packages) != 4 {
		t.Fatal(got.Classes[0].Packages)
	}
}

func TestFunctionLiteralShapesAgreeWithTheWeave(t *testing.T) {
	agree(t, fp, map[string]string{
		"a.go": `package p

import (
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type S struct{ mu sync.Mutex }

func (s *S) m(n int, ch chan int, v any) {
	switch n {
	case 1:
		_ = func(w http.ResponseWriter) {}
	}
	switch v := v.(type) {
	case int:
		_ = func(r io.Reader) { _ = v }
	}
	select {
	case <-ch:
		_ = func(d time.Duration) {}
	default:
	}
	for range ch {
		defer func(b *strings.Builder) {}(nil)
	}
	if x := n; x > 1 {
		return
	}
	goto end
end:
	_ = func(s sort.Interface) {}
}

func after(n int) {
	panic("x")
	_ = func(f os.File) {}
}

func shadow(n int) {
	panic := func(string) {}
	panic("x")
	_ = func(f os.File) {}
}

func nested(n int) {
	f := func() {
		_ = func(r io.Reader) {}
	}
	f()
}

func loops(n int) {
	for i := 0; i < n; i++ {
		_ = func(w http.Handler) {}
	}
	for i := range n {
		_ = i
	}
	for {
		break
	}
}

func blockReturn(n int) {
	{
		return
	}
	_ = func(f os.FileInfo) {}
}

type G[T any] struct{}

func (g G[T]) m(x T) {
	_ = func(y T, r io.Reader) {}
}

var tbl = map[string]func(w http.ResponseWriter){"a": func(w http.ResponseWriter) {}}
`,
		"b.go": `package p

import "net/http"

var h = func(w http.Handler) {}
`,
	})
}

func TestTypedConstantLength(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nconst F float64 = 5\n\nfunc f(a [F / 2 * 2]int) {}\n"}, "array length")
	agree(t, fp, map[string]string{"a.go": "package p\n\nconst F uint8 = 5\nconst G uint8 = F * 2\n\nfunc f(a [F / 2 * 2]int, b [G]int) {}\n"})
}

func TestTypeParameterNamedLikeAPredeclaredIdentifier(t *testing.T) {
	unreadable(t, map[string]string{"a.go": "package p\n\nfunc F[int any](x int) {}\n"}, "type parameter")
	unreadable(t, map[string]string{"a.go": "package p\n\ntype L[T any] struct{}\n\nfunc (l L[len]) M(x len) {}\n"}, "type parameter")
}

func TestEveryFunctionLiteralNamesItsPackages(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

import (
	"io"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"
)

const debug = false

const mode = 1

var x [3]int

func f() int {
	if debug {
		_ = func(w http.ResponseWriter) {}
	}
	switch mode {
	case 2:
		_ = func(r io.Reader) {}
	}
	if len([3]int(x)) > 5 {
		_ = func(d time.Duration) {}
	}
	if runtime.GOOS == "windows" {
		_ = func(s sort.Interface) {}
	}
	n := int(unsafe.Sizeof(func(b *strings.Builder) {}))
	return n
	_ = func(f *os.File) {}
	return 0
}
`})
	var paths []string
	for _, g := range got.Classes[0].Packages {
		paths = append(paths, g.Path)
	}
	want := []string{fp, "io", "net/http", "os", "sort", "strings", "time"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("packages %v, want %v", paths, want)
	}
}

func TestNoListingWhenGoTypesDropsAliases(t *testing.T) {
	if os.Getenv("LISTING_ALIAS_CHILD") == "1" {
		_, why := renderFiles(fp, map[string]string{"a.go": "package p\n\nfunc f(x int) {}\n"})
		fmt.Print(why)
		return
	}
	if !strings.HasPrefix(runtime.Version(), "go1.26") {
		t.Skip("a binary of this release refuses to start with gotypesalias=0")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestNoListingWhenGoTypesDropsAliases$")
	cmd.Env = append(os.Environ(), "LISTING_ALIAS_CHILD=1", "GODEBUG=gotypesalias=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err, string(out))
	}
	if !strings.Contains(string(out), "gotypesalias") {
		t.Fatalf("readable under gotypesalias=0: %q", out)
	}
}

func TestTypeArgumentWithAFunctionTypeOrInterfaceLiteral(t *testing.T) {
	list := "\n\ntype List[T any] []T\n\ntype A[T any] = []T\n"
	for name, srcs := range map[string]map[string]string{
		"parameter names":       {"a.go": "package p" + list + "\nfunc A(x List[func(a int)]) {}\nfunc B(x List[func(b int)]) {}\n"},
		"unnamed parameter":     {"a.go": "package p" + list + "\nfunc A(x List[func(int)]) {}\n"},
		"later type":            {"a.go": "package p" + list + "\nfunc A(x List[func(a int)]) {}\n\ntype X List[func(z int)]\n"},
		"embedded interface":    {"a.go": "package p\n\nimport \"io\"" + list + "\nfunc A(x List[interface{ io.Reader }]) {}\n"},
		"in a function literal": {"a.go": "package p" + list + "\nfunc A() {\n\t_ = func(x List[interface{ M() }]) {}\n}\n"},
		"in a body":             {"a.go": "package p" + list + "\nfunc A() {\n\tvar x List[struct{ f func(a int) }]\n\t_ = x\n}\n"},
		"generic alias":         {"a.go": "package p" + list + "\nfunc A(x A[func(a int)]) {}\n"},
		"imported generic":      {"a.go": "package p\n\nimport \"iter\"\n\nfunc A(x iter.Seq[func(a int)]) {}\n"},
		"type list":             {"a.go": "package p\n\ntype Pair[K, V any] struct{}\n\nfunc A(x Pair[int, interface{}]) {}\n"},
		"generic function":      {"a.go": "package p\n\nfunc F[T any](T) {}\n\nvar v = F[func(a int)]\n\nfunc A() {}\n"},
	} {
		t.Run(name, func(t *testing.T) { unreadable(t, srcs, "type argument") })
	}
	agree(t, fp, map[string]string{"a.go": `package p

import "time"

type List[T any] []T

type D = time.Duration

func A(x List[time.Duration], y List[D], z List[[]byte], m map[string]func(int)) {
	_ = m["k"]
	_ = func(l List[*int]) {}
}
`})
}

func TestOtelcHeaderMarksAGeneratedFile(t *testing.T) {
	const header = "// This file is generated by the opentelemetry-go-compile-instrumentation tool. DO NOT EDIT.\n\n"
	got := agree(t, fp, map[string]string{
		"a.go": header + "package p\n\nfunc f() {}\n",
		"b.go": "package p\n\n" + header + "func g() {}\n",
		"c.go": strings.Replace(header, "tool.", "tool,", 1) + "package p\n\nfunc h() {}\n",
	})
	if !probeOf(t, got, fp+"/a.go", "f").Generated || probeOf(t, got, fp+"/b.go", "g").Generated || probeOf(t, got, fp+"/c.go", "h").Generated {
		t.Fatal("generated marks")
	}
}

func TestStructTagsAreLeftOutOfNestedTypes(t *testing.T) {
	got := agree(t, fp, map[string]string{"a.go": `package p

type Box[T any] struct{ v T }

func f(*struct{ A int "secret" }, []struct{ A int "secret" }, map[struct{ A int "secret" }]func(struct{ A int "secret" }), chan struct{ A int "secret" }, Box[struct{ A int "secret" }], interface{ M(struct{ A int "secret" }) }, ...struct{ A struct{ B int "secret" } "secret" }) {
}

func g[T ~struct{ A int "secret" }](T) (x struct{ A int "secret" }) { return }
`})
	for _, name := range []string{"f", "g[...]"} {
		if d := probeOf(t, got, fp+"/a.go", name).Descriptor; strings.Contains(d, "secret") {
			t.Errorf("%s: %s", name, d)
		}
	}
}
