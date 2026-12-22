package otherlode

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func otherlodeWords(h http.Handler) (pc uintptr, typ unsafe.Pointer) {
	if f, ok := h.(http.HandlerFunc); ok {
		if fv := *(*unsafe.Pointer)(unsafe.Pointer(&f)); fv != nil {
			pc = *(*uintptr)(fv)
		}
		return pc, nil
	}
	var e interface{} = h
	return 0, (*[2]unsafe.Pointer)(unsafe.Pointer(&e))[0]
}

func refHandler(h http.Handler) (kind int, name, file string) {
	if f, ok := h.(http.HandlerFunc); ok {
		fn := runtime.FuncForPC(reflect.ValueOf(f).Pointer())
		if fn == nil {
			return 0, "", ""
		}
		file, _ = fn.FileLine(fn.Entry())
		return 1, fn.Name(), file
	}
	t := reflect.TypeOf(h)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Name() == "" || t.PkgPath() == "" {
		return 0, "", ""
	}
	// Name() returns part of a struct tag when a type argument's tag holds a bracket.
	name, _, _ = strings.Cut(t.String(), "[")
	return 2, t.PkgPath() + name[strings.LastIndexByte(name, '.'):], ""
}

func rawHello(http.ResponseWriter, *http.Request) {}

func rawGen[T any](http.ResponseWriter, *http.Request) {}

type rawPtr struct {
	n   int
	pad [64]byte
}

func (*rawPtr) ServeHTTP(http.ResponseWriter, *http.Request) {}

func (*rawPtr) serve(http.ResponseWriter, *http.Request) {}

type rawVal struct{ a, b, c, d, e int }

func (rawVal) ServeHTTP(http.ResponseWriter, *http.Request) {}

type rawFunc func(http.ResponseWriter, *http.Request)

func (rawFunc) ServeHTTP(http.ResponseWriter, *http.Request) {}

type rawGenType[T any] struct {
	v   T
	pad [64]byte
}

func (*rawGenType[T]) ServeHTTP(http.ResponseWriter, *http.Request) {}

//go:noinline
func rawClosure(p *rawPtr) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) { p.n++ }
}

type rawShape struct {
	name string
	h    http.Handler
}

func rawShapes() []rawShape {
	return []rawShape{
		{"plain func", http.HandlerFunc(rawHello)},
		{"closure", rawClosure(&rawPtr{})},
		{"method value", http.HandlerFunc((&rawPtr{}).serve)},
		{"generic func instance", http.HandlerFunc(rawGen[int])},
		{"named func type", rawFunc(rawHello)},
		{"pointer", &rawPtr{}},
		{"struct", rawVal{}},
		{"generic type", &rawGenType[int]{}},
		{"anonymous struct", struct{ *rawPtr }{}},
		{"nil func", http.HandlerFunc(nil)},
		{"nil pointer", (*rawPtr)(nil)},
		{"strip prefix", http.StripPrefix("/a", http.NotFoundHandler())},
		{"file server", http.FileServer(http.Dir("."))},
		{"nil interface", nil},
	}
}

func TestRawWordsAreNamedAsTheNetHTTPGlueNamesTheHandler(t *testing.T) {
	for _, s := range rawShapes() {
		pc, typ := otherlodeWords(s.h)
		kind, name, file := nameWords(pc, typ)
		if s.h == nil {
			if kind != 0 || name != "" || file != "" {
				t.Errorf("%s: got %d %q %q, want kind 0", s.name, kind, name, file)
			}
			continue
		}
		wk, wn, wf := refHandler(s.h)
		if kind != wk || name != wn || file != wf {
			t.Errorf("%s: got %d %q %q, want %d %q %q", s.name, kind, name, file, wk, wn, wf)
		}
	}
}

func TestRawWordsNameTheExpectedShapes(t *testing.T) {
	for name, want := range map[string]string{
		"plain func":       "1 go.otherlode.dev/go/otherlode.rawHello",
		"named func type":  "2 go.otherlode.dev/go/otherlode.rawFunc",
		"pointer":          "2 go.otherlode.dev/go/otherlode.rawPtr",
		"struct":           "2 go.otherlode.dev/go/otherlode.rawVal",
		"generic type":     "2 go.otherlode.dev/go/otherlode.rawGenType",
		"anonymous struct": "0 ",
		"nil func":         "0 ",
		"nil pointer":      "2 go.otherlode.dev/go/otherlode.rawPtr",
		"file server":      "2 net/http.fileHandler",
	} {
		for _, s := range rawShapes() {
			if s.name != name {
				continue
			}
			pc, typ := otherlodeWords(s.h)
			kind, n, _ := nameWords(pc, typ)
			if got := fmt.Sprint(kind, " ", n); got != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
		}
	}
}

type rawWords struct {
	pc  uintptr
	typ unsafe.Pointer
}

//go:noinline
func rawDroppedHandlers(finalized *[4]atomic.Bool) (words []rawWords, want [][3]string) {
	mark := func(i int) { finalized[i].Store(true) }
	p := &rawPtr{}
	runtime.SetFinalizer(p, func(*rawPtr) { mark(0) })
	q := &rawPtr{}
	runtime.SetFinalizer(q, func(*rawPtr) { mark(1) })
	r := &rawPtr{}
	runtime.SetFinalizer(r, func(*rawPtr) { mark(2) })
	c := rawGenType[int]{}
	handlers := []http.Handler{rawClosure(p), http.HandlerFunc(q.serve), r, &c}
	runtime.SetFinalizer(&c, func(*rawGenType[int]) { mark(3) })
	for _, h := range handlers {
		pc, typ := otherlodeWords(h)
		words = append(words, rawWords{pc, typ})
		k, n, f := refHandler(h)
		want = append(want, [3]string{fmt.Sprint(k), n, f})
	}
	return words, want
}

func TestRawNamesSurviveTheHandlersBeingCollected(t *testing.T) {
	var finalized [4]atomic.Bool
	words, want := rawDroppedHandlers(&finalized)
	for range 50 {
		runtime.GC()
		time.Sleep(time.Millisecond)
		if rawAllFinalized(&finalized) {
			break
		}
	}
	var churn [][]byte
	for range 1 << 12 {
		churn = append(churn, make([]byte, 1024))
	}
	_ = churn
	runtime.GC()
	for i, w := range words {
		k, n, f := nameWords(w.pc, w.typ)
		if got := [3]string{fmt.Sprint(k), n, f}; got != want[i] {
			t.Errorf("handler %d: got %q, want %q", i, got, want[i])
		}
	}
	if !rawAllFinalized(&finalized) {
		t.Errorf("handlers kept alive")
	}
}

func rawAllFinalized(f *[4]atomic.Bool) bool {
	for i := range f {
		if !f[i].Load() {
			return false
		}
	}
	return true
}

func TestTheCaptureCopyIsTheSeamPackagesCapture(t *testing.T) {
	a := funcText(t, "../internal/rawseam/seam/capture.go", "otherlodeWords")
	b := funcText(t, "rawseam_test.go", "otherlodeWords")
	if a != b {
		t.Fatalf("the seam package's capture is\n%s\nthe test's copy is\n%s", a, b)
	}
}

func TestTheReferenceNamingIsHTTPWeavesNaming(t *testing.T) {
	a := funcText(t, "../internal/httpweave/glue.go.txt", "otherlodeHandler")
	b := funcText(t, "rawseam_test.go", "refHandler")
	b = strings.ReplaceAll(strings.ReplaceAll(b, "refHandler", "otherlodeHandler"), "http.Handler", "Handler")
	if a != b {
		t.Fatalf("httpweave's naming is\n%s\nthe test's copy is\n%s", a, b)
	}
}

func funcText(t *testing.T, file, name string) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
			var buf bytes.Buffer
			if err := printer.Fprint(&buf, fset, fn); err != nil {
				t.Fatal(err)
			}
			return buf.String()
		}
	}
	t.Fatalf("no function %s in %s", name, file)
	return ""
}

func rawLayoutOf(t *testing.T) *types.Package {
	t.Helper()
	src, err := os.ReadFile("../internal/rawseam/seam/types.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "types.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.Default(), Sizes: types.SizesFor("gc", runtime.GOARCH)}
	pkg, err := conf.Check("seam", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func sameLayout(sizes types.Sizes, gt types.Type, rt reflect.Type, path string, t *testing.T) {
	t.Helper()
	if got, want := sizes.Sizeof(gt), int64(rt.Size()); got != want {
		t.Errorf("%s: size %d in the seam package, %d here", path, got, want)
	}
	if got, want := sizes.Alignof(gt), int64(rt.Align()); got != want {
		t.Errorf("%s: alignment %d in the seam package, %d here", path, got, want)
	}
	switch u := gt.Underlying().(type) {
	case *types.Struct:
		if rt.Kind() != reflect.Struct || rt.NumField() != u.NumFields() {
			t.Errorf("%s: %s is not a struct of %d fields", path, rt, u.NumFields())
			return
		}
		fields := make([]*types.Var, u.NumFields())
		for i := range fields {
			fields[i] = u.Field(i)
		}
		offsets := sizes.Offsetsof(fields)
		for i, f := range fields {
			rf := rt.Field(i)
			if f.Name() != rf.Name || offsets[i] != int64(rf.Offset) {
				t.Errorf("%s: field %d is %s at %d in the seam package, %s at %d here", path, i, f.Name(), offsets[i], rf.Name, rf.Offset)
			}
			sameLayout(sizes, f.Type(), rf.Type, path+"."+f.Name(), t)
		}
	case *types.Slice:
		if rt.Kind() != reflect.Slice {
			t.Errorf("%s: %s is not a slice", path, rt)
			return
		}
		sameLayout(sizes, u.Elem(), rt.Elem(), path+"[]", t)
	case *types.Signature:
		if rt.Kind() != reflect.Func || rt.NumIn() != u.Params().Len() || rt.NumOut() != u.Results().Len() {
			t.Errorf("%s: %s differs in its parameters or results", path, rt)
			return
		}
		for i := range rt.NumIn() {
			sameLayout(sizes, u.Params().At(i).Type(), rt.In(i), fmt.Sprint(path, ".in", i), t)
		}
		for i := range rt.NumOut() {
			sameLayout(sizes, u.Results().At(i).Type(), rt.Out(i), fmt.Sprint(path, ".out", i), t)
		}
	case *types.Basic:
		want := map[types.BasicKind]reflect.Kind{
			types.Int: reflect.Int, types.String: reflect.String, types.Uintptr: reflect.Uintptr,
			types.Bool: reflect.Bool, types.UnsafePointer: reflect.UnsafePointer,
		}[u.Kind()]
		if want == reflect.Invalid || rt.Kind() != want {
			t.Errorf("%s: %s in the seam package, %s here", path, u, rt)
		}
	case *types.Pointer:
		if rt.Kind() != reflect.UnsafePointer && rt.Kind() != reflect.Pointer {
			t.Errorf("%s: %s is not a pointer", path, rt)
		}
	default:
		t.Errorf("%s: no layout rule for %s", path, gt)
	}
}

func TestTheRawTypesMatchTheSeamPackagesLayout(t *testing.T) {
	pkg := rawLayoutOf(t)
	sizes := types.SizesFor("gc", runtime.GOARCH)
	for name, rt := range map[string]reflect.Type{"otherlodeRecord": reflect.TypeFor[rawRecord](), "otherlodeSeam": reflect.TypeFor[rawSeam]()} {
		obj := pkg.Scope().Lookup(name)
		if obj == nil {
			t.Fatalf("no type %s in the seam package", name)
		}
		sameLayout(sizes, obj.Type(), rt, name, t)
	}
}

func rawModule(seam *rawSeam) *httpModule {
	return newRawModule("raw", "raw", 0, seam, "example.com/app", "", func() map[string]map[string]string { return nil })
}

func TestARawSeamFeedsTheModulePipeline(t *testing.T) {
	var counts [4]uint64
	var recs []rawRecord
	seam := &rawSeam{version: 1, size: len(counts), hits: unsafe.Pointer(&counts)}
	seam.read = func(from int) ([]rawRecord, int, string) { return recs[from:], 0, "" }
	pc, typ := otherlodeWords(http.HandlerFunc(rawHello))
	pc2, typ2 := otherlodeWords(&rawPtr{})
	recs = []rawRecord{
		{slot: 2, verb: "GET", route: "/a", pattern: "/a", pc: pc, typ: typ},
		{slot: 3, verb: "*", route: "/b/*", pattern: "/b/{rest}*", pc: pc2, typ: typ2},
		{slot: 4, verb: "GET", route: "/c", pattern: "/c", capped: true},
		{slot: 5, verb: "GET", route: "/d", pattern: "/d"},
	}
	m := rawModule(seam)
	m.poll(10)
	if m.off() || len(m.order) != 4 || len(m.hits) != 4 {
		t.Fatalf("disabled %v, %d endpoints, %d counters", m.disabled, len(m.order), len(m.hits))
	}
	a, b, c, d := m.bySlot[2].loc, m.bySlot[3].loc, m.bySlot[4].loc, m.bySlot[5].loc
	if a.id != 2 || a.verb != "GET" || a.route != "/a" || a.verbatim != "/a" || a.handlerClass == nil || a.registrant != nil {
		t.Fatalf("function route %+v", a)
	}
	if b.handlerClass == nil || *b.handlerClass != "go.otherlode.dev/go/otherlode.rawPtr" || b.handlerMethod != nil || b.registrant != nil {
		t.Fatalf("type route %+v", b)
	}
	if c.handlerClass != nil || d.handlerClass != nil {
		t.Fatalf("capped route %+v, unnamed route %+v", c, d)
	}
	recs = append(recs, rawRecord{slot: 2, verb: "GET", route: "/a", pattern: "/a", typ: typ2})
	m.poll(11)
	if len(m.bySlot[2].records) != 2 || m.bySlot[2].loc.handlerClass != nil {
		t.Fatalf("a second answer left %+v", m.bySlot[2].loc)
	}
}

func TestARawSeamStateDisablesTheModuleAsTheHTTPSeamDoes(t *testing.T) {
	for state, kind := range map[int]uint64{seamFull: disabledTooManyRoutes, seamFailed: disabledAdviceFailed} {
		seam := &rawSeam{version: 1, size: 1}
		seam.read = func(int) ([]rawRecord, int, string) { return nil, state, "GET /x" }
		m := rawModule(seam)
		m.poll(10)
		if m.disabled == nil || m.disabled.kind != kind {
			t.Errorf("state %d: disabled %+v", state, m.disabled)
		}
	}
}

func TestARawSeamOfAnotherVersionSwitchesTheModuleOff(t *testing.T) {
	called := false
	seam := &rawSeam{version: 2, size: 1}
	seam.read = func(int) ([]rawRecord, int, string) { called = true; return nil, 0, "" }
	m := rawModule(seam)
	m.poll(10)
	if m.disabled == nil || m.disabled.kind != disabledAdviceFailed || called || len(m.hits) != 0 {
		t.Fatalf("disabled %+v, read called %v", m.disabled, called)
	}
}

func TestARawSeamWithNoReaderSwitchesTheModuleOff(t *testing.T) {
	m := rawModule(&rawSeam{version: 1, size: 1})
	m.poll(10)
	if m.disabled == nil || m.disabled.kind != disabledAdviceFailed {
		t.Fatalf("disabled %+v", m.disabled)
	}
}
