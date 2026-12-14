package otherlode

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
)

func method(name, descriptor string, edges ...manifest.Edge) manifest.Probe {
	return manifest.Probe{Method: name, Descriptor: descriptor, Edges: edges}
}

func fileClass(name string, probes ...manifest.Probe) manifest.Class {
	return manifest.Class{Name: name, SourceFile: "f.go", Kind: manifest.KindFile, Probes: probes}
}

func typeClass(name string, probes ...manifest.Probe) manifest.Class {
	return manifest.Class{Name: name, SourceFile: "f.go", Kind: manifest.KindType, Probes: probes}
}

func call(form manifest.Form, owner, name, descriptor string, arity int) manifest.Edge {
	return manifest.Edge{Kind: manifest.EdgeCall, Form: form, Owner: owner, Name: name, Descriptor: descriptor, Arity: arity}
}

func creates(e manifest.Edge) manifest.Edge {
	e.Kind = manifest.EdgeCreates
	return e
}

func linked(t *testing.T, pkgs ...*manifest.Package) (*run, *fakeSink) {
	t.Helper()
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.indexPackages(pkgs)
	for _, p := range pkgs {
		r.addPackage(p, make([]uint64, p.Counters), clock)
	}
	return r, sink
}

func sentEdges(t *testing.T, r *run, sink *fakeSink) map[string][]string {
	t.Helper()
	r.flush()
	out := map[string][]string{}
	for _, s := range sink.take() {
		if s.path != manifestPath {
			continue
		}
		for _, l := range s.msg.Msgs(3) {
			if l.Uint(3) != 1 {
				continue
			}
			for _, e := range l.Msgs(14) {
				k := "CALL"
				if e.Uint(5) == 1 {
					k = "CREATES"
				}
				v := ""
				if e.Uint(4) == 1 {
					v = " virtual"
				}
				out[l.Str(5)] = append(out[l.Str(5)], fmt.Sprintf("%s %s %s %s%s", k, e.Str(1), e.Str(2), e.Str(3), v))
			}
		}
	}
	return out
}

func TestAnEdgeToAMethodNamesTheCalleesProbe(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormMethod, "example.com/b.T", "Do", "func(int) error", 1))))
	b := pkg("example.com/b", typeClass("example.com/b.T", method("Do", "func(int) error")))
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)
	if want := []string{"CALL example.com/b.T Do func(int) error"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
}

func TestAnEdgeToAFunctionIsGivenTheFileClassThePackageDeclares(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "Gen", "func()", 0))))
	b := pkg("example.com/b",
		fileClass("example.com/b/b1.go", method("Other", "func()")),
		fileClass("example.com/b/b2.go", method("Gen", "func()")))
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)
	if want := []string{"CALL example.com/b/b2.go Gen func()"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
}

func TestAClosureIsNotTakenForAFunctionOfThatName(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "f.func1", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", manifest.Probe{Method: "f.func1", Descriptor: "func()", Lambda: true}))
	r, sink := linked(t, a, b)
	if got := sentEdges(t, r, sink); len(got["run"]) != 0 || r.edges.unresolved != 1 {
		t.Fatalf("got %q, unresolved %d", got["run"], r.edges.unresolved)
	}
}

func TestACreatesEdgeKeepsItsKind(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go",
		method("run", "func()", creates(call(manifest.FormMethod, "example.com/a/a.go", "run.func1", "func()", 0))),
		manifest.Probe{Method: "run.func1", Descriptor: "func()", Lambda: true}))
	r, sink := linked(t, a)
	got := sentEdges(t, r, sink)
	if want := []string{"CREATES example.com/a/a.go run.func1 func()"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
}

func TestAGenericCalleeIsMatchedByNameAndArity(t *testing.T) {
	gen := call(manifest.FormFunction, "example.com/b", "Map[...]", "func[A any](A)", 1)
	gen.Generic = true
	wrong := gen
	wrong.Arity = 2
	a := pkg("example.com/a", fileClass("example.com/a/a.go",
		method("run", "func()", gen), method("bad", "func()", wrong)))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", manifest.Probe{Method: "Map[...]", Descriptor: "func[T any](T)", ParamNames: []string{"x"}}))
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)
	if want := []string{"CALL example.com/b/b.go Map[...] func[T any](T)"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
	if len(got["bad"]) != 0 || r.edges.unresolved != 1 {
		t.Fatalf("arity mismatch: got %q, unresolved %d", got["bad"], r.edges.unresolved)
	}
}

func TestAnEdgeWhoseDescriptorDiffersIsNotSent(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormMethod, "example.com/b.T", "Do", "func(string)", 1))))
	b := pkg("example.com/b", typeClass("example.com/b.T", method("Do", "func(int)")))
	r, sink := linked(t, a, b)
	if got := sentEdges(t, r, sink); len(got["run"]) != 0 || r.edges.unresolved != 1 {
		t.Fatalf("got %q, unresolved %d", got["run"], r.edges.unresolved)
	}
}

func TestAnInterfaceEdgeIsVirtualAndNeedsNoProbe(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormInterface, "example.com/b.I", "Do", "func() error", 0),
		call(manifest.FormInterface, "io.Reader", "Read", "func([]byte) (int, error)", 1))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")), typeClass("example.com/b.T", method("Do", "func() error")))
	b.Interfaces = []manifest.Interface{{Class: "example.com/b.I", Methods: []manifest.InterfaceMethod{{Name: "Do", Sig: msig(nil, "error"), Descriptor: "func() error"}}}}
	b.Types = []manifest.Type{typeSet("example.com/b.T", nil, tmethod("Do", msig(nil, "error"), "example.com/b.T"))}
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)
	if want := []string{"CALL example.com/b.I Do func() error virtual"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
	if r.edges.outside != 1 {
		t.Fatalf("outside %d", r.edges.outside)
	}
}

func TestEdgesToCodeNoProbeCoversAreCountedNotSent(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "fmt", "Println", "func()", 0),
		call(manifest.FormFunction, "example.com/cgo", "C", "func()", 0),
		call(manifest.FormFunction, "example.com/b", "asm", "func()", 0),
		call(manifest.FormUnnamed, "interface{M()}", "M", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	b.Skipped = []manifest.Skipped{{Class: "example.com/b/asm.go", Reason: manifest.BodylessReason("asm")}}
	cgo := &manifest.Package{Path: "example.com/cgo", Skip: "cgo package, not woven"}
	r, sink := linked(t, a, b, cgo)
	if got := sentEdges(t, r, sink); len(got["run"]) != 0 {
		t.Fatalf("got %q", got["run"])
	}
	if e := r.edges; e.outside != 3 || e.unnamed != 1 || e.unresolved != 0 {
		t.Fatalf("stats %+v", e)
	}
}

func TestAnEdgeToAnUnprobedFunctionOfAWovenPackageIsUnresolved(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "Gone", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	r, _ := linked(t, a, b)
	if r.edges.unresolved != 1 {
		t.Fatalf("stats %+v", r.edges)
	}
}

func TestRepeatedEdgesAreSentOnce(t *testing.T) {
	e := call(manifest.FormFunction, "example.com/b", "F", "func()", 0)
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()", e, e)))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	r, sink := linked(t, a, b)
	if got := sentEdges(t, r, sink); len(got["run"]) != 1 {
		t.Fatalf("got %q", got["run"])
	}
}

func TestEdgesCountTowardTheManifestLimits(t *testing.T) {
	e := call(manifest.FormFunction, "example.com/b", "F", "func()", 0)
	c := fileClass("example.com/a/a.go", method("run", "func()", e, creates(e)))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	a := pkg("example.com/a", c)
	r, _ := linked(t, a, b)
	_, elements := weight(r.classes[0])
	if want := 1 + 1 + 2; elements != want {
		t.Fatalf("elements %d, want %d (class, probe, two edges)", elements, want)
	}
}

func TestNewRunResolvesEdgesAcrossPackagesInEitherOrder(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "F", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	for _, order := range [][]*manifest.Package{{a, b}, {b, a}} {
		r, sink := linked(t, order...)
		if got := sentEdges(t, r, sink); len(got["run"]) != 1 {
			t.Fatalf("got %q", got["run"])
		}
	}
}

func TestNewRunSendsEdgesBetweenTheTablesPackages(t *testing.T) {
	ca, cb := [1]uint64{}, [1]uint64{}
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "F", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	ma, mb := manifest.Encode(a), manifest.Encode(b)
	tbl := &linkedTable{format: tableFormat, entries: []tableEntry{
		{path: "example.com/a", counters: unsafe.Pointer(&ca), manifest: &ma},
		{path: "example.com/b", counters: unsafe.Pointer(&cb), manifest: &mb},
	}}
	sink := &fakeSink{}
	r := newRun(tbl, resource{}, sink.send, func() int64 { return 7 }, func(string) {}, nil)
	if r.callees != nil || len(r.classes[0].probes[0].Edges) != 0 {
		t.Fatal("the run keeps the unresolved edges or the index after it has resolved them")
	}
	got := sentEdges(t, r, sink)
	if want := []string{"CALL example.com/b/b.go F func()"}; !slices.Equal(got["run"], want) {
		t.Fatalf("got %q, want %q", got["run"], want)
	}
}

func limited(t *testing.T, maxElements int) (*run, *[]string, *manifest.Package, *manifest.Package) {
	t.Helper()
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "F", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	r.indexPackages([]*manifest.Package{a, b})
	r.addPackage(b, nil, clock)
	r.maxElements = maxElements
	return r, &warned, a, b
}

func TestAClassOverTheLimitsWithItsEdgesKeepsItsProbes(t *testing.T) {
	r, warned, a, _ := limited(t, 3)
	r.addPackage(a, nil, 5)
	if len(r.classes) != 2 || r.classes[1].name != "example.com/a/a.go" || len(r.skipped) != 0 {
		t.Fatalf("classes %d skipped %v", len(r.classes), r.skipped)
	}
	if len(r.classes[1].edges) != 0 {
		t.Fatalf("edges %v", r.classes[1].edges)
	}
	if r.edges.sent != 0 || r.edges.dropped != 1 {
		t.Fatalf("stats %+v", r.edges)
	}
	if len(*warned) != 1 || !strings.Contains((*warned)[0], "example.com/a/a.go") {
		t.Fatalf("warned %q", *warned)
	}
}

func TestAClassOverTheLimitsWithoutEdgesIsSkipped(t *testing.T) {
	r, warned, a, _ := limited(t, 2)
	r.addPackage(a, nil, 5)
	if len(r.classes) != 1 || len(r.skipped) != 1 || r.skipped[0].reason != oversizeReason {
		t.Fatalf("classes %d skipped %v", len(r.classes), r.skipped)
	}
	if r.edges.sent != 0 || r.edges.dropped != 1 {
		t.Fatalf("stats %+v", r.edges)
	}
	if len(*warned) != 1 || strings.Contains((*warned)[0], "call edges") {
		t.Fatalf("warned %q", *warned)
	}
}

func TestNewRunWarnsOnceWhenAnEdgeIsUnresolved(t *testing.T) {
	ca, cb := [1]uint64{}, [1]uint64{}
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "Gone", "func()", 0),
		call(manifest.FormFunction, "example.com/b", "AlsoGone", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	ma, mb := manifest.Encode(a), manifest.Encode(b)
	tbl := &linkedTable{format: tableFormat, entries: []tableEntry{
		{path: "example.com/a", counters: unsafe.Pointer(&ca), manifest: &ma},
		{path: "example.com/b", counters: unsafe.Pointer(&cb), manifest: &mb},
	}}
	var warned []string
	newRun(tbl, resource{}, (&fakeSink{}).send, func() int64 { return 7 }, func(s string) { warned = append(warned, s) }, nil)
	n := 0
	for _, w := range warned {
		if strings.HasPrefix(w, "2 call edges") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("warned %q", warned)
	}
}

func TestNewRunWarnsOfNothingWhenEveryEdgeResolves(t *testing.T) {
	ca, cb := [1]uint64{}, [1]uint64{}
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormFunction, "example.com/b", "F", "func()", 0))))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	ma, mb := manifest.Encode(a), manifest.Encode(b)
	tbl := &linkedTable{format: tableFormat, entries: []tableEntry{
		{path: "example.com/a", counters: unsafe.Pointer(&ca), manifest: &ma},
		{path: "example.com/b", counters: unsafe.Pointer(&cb), manifest: &mb},
	}}
	var warned []string
	newRun(tbl, resource{}, (&fakeSink{}).send, func() int64 { return 7 }, func(s string) { warned = append(warned, s) }, nil)
	for _, w := range warned {
		if strings.Contains(w, "call edge") {
			t.Fatalf("warned %q", warned)
		}
	}
}
