package otherlode

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
)

const (
	pkgA = "example.com/a"
	pkgB = "example.com/b"
)

func outsideCallers(t *testing.T, r *run, sink *fakeSink) map[string]string {
	t.Helper()
	r.flush()
	out := map[string]string{}
	for _, s := range sink.take() {
		if s.path != manifestPath {
			continue
		}
		if s.msg.Has(28) {
			t.Error("the manifest sets call_edges_recorded")
		}
		for _, l := range s.msg.Msgs(3) {
			ms := l.Msgs(27)
			if len(ms) > 1 {
				t.Errorf("%s %s carries %d outside callers", l.Str(4), l.Str(5), len(ms))
			}
			if l.Uint(3) != 1 && len(ms) > 0 {
				t.Errorf("branch probe of %s carries an outside caller", l.Str(4))
			}
			for _, m := range ms {
				out[l.Str(4)+" "+l.Str(5)] = fmt.Sprintf("%d %q", m.Uint(1), m.Str(2))
			}
		}
	}
	return out
}

func wantLabels(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: label %q, want %q", k, got[k], w)
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: unexpected label %q", k, g)
		}
	}
}

func writer(class string) manifest.Type {
	return typeSet(class, nil,
		tmethod("Write", msig([]string{"[]byte"}, "int", "error"), class),
		tmethod("Close", msig(nil, "error"), class),
		tmethod("Extra", msig(nil), class))
}

func writerClass(class string) manifest.Class {
	return typeClass(class, method("Write", "func([]byte) (int, error)"), method("Close", "func() error"), method("Extra", "func()"))
}

func outsideWriter() manifest.Interface {
	return iface("io.Writer", imethod("Write", msig([]string{"[]byte"}, "int", "error"), "func([]byte) (int, error)"))
}

func TestAMethodThatImplementsAnOutOfScopeInterfaceThatSomePackageNamesIsLabelled(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{outsideWriter(), iface("example.com/a.Local", imethod("Close", msig(nil, "error"), "func() error"))}
	b := pkg(pkgB, writerClass(pkgB+".W"), typeClass(pkgB+".Other", method("Read", "func()")))
	b.Types = []manifest.Type{writer(pkgB + ".W"), typeSet(pkgB+".Other", nil, tmethod("Read", msig(nil), pkgB+".Other"))}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".W Write": `1 "io.Writer"`})
}

func TestAnInterfaceNoPackageNamesLabelsNothing(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	b := pkg(pkgB, writerClass(pkgB+".W"))
	b.Types = []manifest.Type{writer(pkgB + ".W")}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), nil)
}

func TestAnInScopeInterfaceIsListedAndNotUsedAsALabel(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{iface(pkgA+".W", imethod("Write", msig([]string{"[]byte"}, "int", "error"), "func([]byte) (int, error)"))}
	b := pkg(pkgB, writerClass(pkgB+".W"))
	b.Types = []manifest.Type{writer(pkgB + ".W")}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), nil)
	if got := r.callees.interfaceNames(pkgB + ".W"); !slices.Equal(got, []string{pkgA + ".W"}) {
		t.Errorf("interface names %q", got)
	}
}

func TestTheUniverseInterfaceErrorIsNamedBare(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{iface("error", imethod("Error", msig(nil, "string"), "func() string"))}
	b := pkg(pkgB, typeClass(pkgB+".E", method("Error", "func() string")))
	b.Types = []manifest.Type{typeSet(pkgB+".E", nil, tmethod("Error", msig(nil, "string"), pkgB+".E"))}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".E Error": `1 "error"`})
}

func TestAMethodThatMatchesTwoOutOfScopeInterfacesTakesTheFirstByName(t *testing.T) {
	read := imethod("Read", msig([]string{"[]byte"}, "int", "error"), "func([]byte) (int, error)")
	closeM := imethod("Close", msig(nil, "error"), "func() error")
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{
		iface("io.Reader", read),
		iface("io.ReadCloser", read, closeM),
		iface("io.Closer", closeM),
	}
	b := pkg(pkgB, typeClass(pkgB+".D", method("Read", "func([]byte) (int, error)"), method("Close", "func() error")))
	b.Types = []manifest.Type{typeSet(pkgB+".D", nil,
		tmethod("Read", msig([]string{"[]byte"}, "int", "error"), pkgB+".D"), tmethod("Close", msig(nil, "error"), pkgB+".D"))}
	for range 20 {
		r, sink := linked(t, a, b)
		wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".D Read": `1 "io.ReadCloser"`, pkgB + ".D Close": `1 "io.Closer"`})
	}
}

func TestAPromotedMethodLabelsTheTypeThatDeclaresItsBody(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{outsideWriter()}
	b := pkg(pkgB, typeClass(pkgB+".Base", method("Write", "func([]byte) (int, error)")), typeClass(pkgB+".Outer", method("Own", "func()")))
	b.Types = []manifest.Type{
		typeSet(pkgB+".Outer", nil, tmethod("Write", msig([]string{"[]byte"}, "int", "error"), pkgB+".Base"), tmethod("Own", msig(nil), pkgB+".Outer")),
	}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".Base Write": `1 "io.Writer"`})
}

func TestAMethodThroughAnEmbeddedInterfaceLabelsEveryDeclaredMethodThatMatches(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{outsideWriter()}
	b := pkg(pkgB, typeClass(pkgB+".Wrap", method("Own", "func()")), typeClass(pkgB+".Impl", method("Write", "func([]byte) (int, error)")))
	b.Types = []manifest.Type{
		typeSet(pkgB+".Wrap", nil, tmethod("Write", msig([]string{"[]byte"}, "int", "error"), manifest.DynamicDecl)),
		typeSet(pkgB+".Impl", nil, tmethod("Write", msig([]string{"[]byte"}, "int", "error"), pkgB+".Impl")),
	}
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".Impl Write": `1 "io.Writer"`})
}

func TestAnInterfaceOfASkippedPackageLabelsLikeAnyOutOfScopeInterface(t *testing.T) {
	cgo := &manifest.Package{Path: "example.com/cgo", Skip: "cgo package, not woven"}
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("use", "func()")))
	a.Interfaces = []manifest.Interface{iface("example.com/cgo.W", imethod("Write", msig([]string{"[]byte"}, "int", "error"), "func([]byte) (int, error)"))}
	b := pkg(pkgB, writerClass(pkgB+".W"))
	b.Types = []manifest.Type{writer(pkgB + ".W")}
	r, sink := linked(t, cgo, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".W Write": `1 "example.com/cgo.W"`})
}

func fnRef(owner, name string) manifest.Edge {
	return manifest.Edge{Kind: manifest.EdgeCreates, Form: manifest.FormFunction, Owner: owner, Name: name, Descriptor: "func()"}
}

func TestAFunctionAnInitialiserNamesIsLabelledWithTheVariable(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("handler", "func()"), method("blank", "func()"), method("Plain", "func()"), manifest.Probe{Method: "init.func1", Descriptor: "func()", Lambda: true}),
		typeClass(pkgA+".T", method("Do", "func()")))
	a.InitRefs = []manifest.InitRef{
		{Var: pkgA + ".h", Edges: []manifest.Edge{fnRef(pkgA, "handler")}},
		{Edges: []manifest.Edge{fnRef(pkgA, "blank")}},
		{Var: pkgA + ".m", Edges: []manifest.Edge{{Kind: manifest.EdgeCreates, Form: manifest.FormMethod, Owner: pkgA + ".T", Name: "Do", Descriptor: "func()"}}},
		{Var: pkgA + ".c", Edges: []manifest.Edge{{Kind: manifest.EdgeCreates, Form: manifest.FormMethod, Owner: pkgA + "/a.go", Name: "init.func1", Descriptor: "func()"}}},
	}
	r, sink := linked(t, a)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{
		pkgA + "/a.go handler":    `3 "example.com/a.h"`,
		pkgA + "/a.go blank":      `3 ""`,
		pkgA + ".T Do":            `3 "example.com/a.m"`,
		pkgA + "/a.go init.func1": `3 "example.com/a.c"`,
	})
}

func TestAFunctionOfAnotherPackageAnInitialiserNamesIsLabelled(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".h", Edges: []manifest.Edge{fnRef(pkgB, "F")}}}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()")))
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + "/b.go F": `3 "example.com/a.h"`})
}

func TestTheFirstVariableInTheManifestOrderNamesAFunctionTwoVariablesHold(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("f", "func()")))
	a.InitRefs = []manifest.InitRef{
		{Var: pkgA + ".b", Edges: []manifest.Edge{fnRef(pkgA, "f")}},
		{Var: pkgA + ".a", Edges: []manifest.Edge{fnRef(pkgA, "f")}},
	}
	r, sink := linked(t, a)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgA + "/a.go f": `3 "example.com/a.b"`})
}

func TestAFunctionTwoPackagesHoldInVariablesTakesTheFirstPackagePath(t *testing.T) {
	c := pkg("example.com/c", fileClass("example.com/c/c.go", method("main", "func()")))
	c.InitRefs = []manifest.InitRef{{Var: "example.com/c.v", Edges: []manifest.Edge{fnRef(pkgB, "F")}}}
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{fnRef(pkgB, "F")}}}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()")))
	for _, order := range [][]*manifest.Package{{c, a, b}, {b, a, c}} {
		r, sink := linked(t, order...)
		wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + "/b.go F": `3 "example.com/a.v"`})
	}
}

func TestATypeAnInitialiserConvertsLabelsItsExportedMethods(t *testing.T) {
	a := pkg(pkgA, typeClass(pkgA+".Q", method("Name", "func() string"), method("hidden", "func()")))
	a.Types = []manifest.Type{typeSet(pkgA+".Q", nil, tmethod("Name", msig(nil, "string"), pkgA+".Q"), tmethod("hidden", msig(nil), pkgA+".Q"))}
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".Reg", Converted: []manifest.Converted{{Type: pkgA + ".Q"}}}}
	r, sink := linked(t, a)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgA + ".Q Name": `3 "example.com/a.Reg"`})
}

func TestAConversionAsATypeArgumentOfAGenericOutsideTheRulesReachesNothingWhenThePackageDoesNotConvert(t *testing.T) {
	a := pkg(pkgA, typeClass(pkgA+".Q", method("Name", "func() string")))
	a.Types = []manifest.Type{typeSet(pkgA+".Q", nil, tmethod("Name", msig(nil, "string"), pkgA+".Q"))}
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".Reg", Converted: []manifest.Converted{{Type: pkgA + ".Q", Via: pkgB}}}}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()")))
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), nil)
}

func TestAnInitialiserReferenceThatNamesNoProbeIsCountedAndNotAnUnresolvedEdge(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("f", "func()")))
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{fnRef(pkgA, "gone")}}}
	r, _ := linked(t, a)
	if r.edges.unlabelled != 1 || r.edges.unresolved != 0 || r.edges.outside != 0 {
		t.Errorf("stats %+v", r.edges)
	}
}

func TestALinknameLabelsTheLocalFunctionAndTheTargetInAWovenPackage(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("pushed", "func()"), method("gen[...]", "func()"), method("marked", "func()")))
	a.Linknames = []manifest.Linkname{
		{Local: "pushed", Target: "example.com/other.Pushed"},
		{Target: "example.com/b.Real"},
		{Target: "example.com/b.Gen"},
		{Local: "marked"},
		{Target: "runtime.nanotime"},
		{Target: "example.com/b.(*T).M"},
		{Target: "nodot"},
	}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("Real", "func()"), method("Gen[...]", "func()"), method("Untouched", "func()")),
		typeClass(pkgB+".T", method("M", "func()")))
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{
		pkgA + "/a.go pushed": `4 ""`, pkgA + "/a.go marked": `4 ""`, pkgB + "/b.go Real": `4 ""`, pkgB + "/b.go Gen[...]": `4 ""`,
	})
}

func TestALinkTargetSplitsAtTheFirstDotAfterTheLastSlashAndUnescapesItsPath(t *testing.T) {
	for _, tc := range []struct{ in, path, name string }{
		{"example.com/a.F", "example.com/a", "F"},
		{"gopkg.in/yaml%2ev3.Marshal", "gopkg.in/yaml.v3", "Marshal"},
		{"runtime.nanotime", "runtime", "nanotime"},
		{"github.com/x/y/z.name", "github.com/x/y/z", "name"},
		{"a.b/c.d/e.F", "a.b/c.d/e", "F"},
	} {
		path, name, ok := splitLinkTarget(tc.in)
		if !ok || path != tc.path || name != tc.name {
			t.Errorf("%s: %q %q %v, want %q %q", tc.in, path, name, ok, tc.path, tc.name)
		}
	}
	if _, _, ok := splitLinkTarget("nodot"); ok {
		t.Error("a target with no dot split")
	}
	if _, _, ok := splitLinkTarget(""); ok {
		t.Error("an empty target split")
	}
}

func TestEveryFunctionAndMethodOfAnAssemblyPackageIsLabelledAndNoClosure(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("F", "func()"), manifest.Probe{Method: "F.func1", Descriptor: "func()", Lambda: true}), typeClass(pkgA+".T", method("M", "func()")))
	a.Assembly = true
	r, sink := linked(t, a)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{
		pkgA + "/a.go F": `6 "example.com/a"`, pkgA + ".T M": `6 "example.com/a"`,
	})
}

func TestTheFirstReasonThatAppliesWins(t *testing.T) {
	const write = "func([]byte) (int, error)"
	ref := func(form manifest.Form, owner, name, desc string) []manifest.InitRef {
		return []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{{Kind: manifest.EdgeCreates, Form: form, Owner: owner, Name: name, Descriptor: desc}}}}
	}
	ofMethod := func(overrides, variable, assembly bool) string {
		a := pkg(pkgA, typeClass(pkgA+".W", method("Write", write)))
		a.Interfaces = []manifest.Interface{outsideWriter()}
		a.Types = []manifest.Type{typeSet(pkgA+".W", nil, tmethod("Write", msig([]string{"[]byte"}, "int", "error"), pkgA+".W"))}
		if !overrides {
			a.Interfaces = nil
		}
		if variable {
			a.InitRefs = ref(manifest.FormMethod, pkgA+".W", "Write", write)
		}
		a.Assembly = assembly
		r, sink := linked(t, a)
		return outsideCallers(t, r, sink)[pkgA+".W Write"]
	}
	ofFunction := func(variable, linkname, assembly bool) string {
		a := pkg(pkgA, fileClass(pkgA+"/a.go", method("F", "func()")))
		if variable {
			a.InitRefs = ref(manifest.FormFunction, pkgA, "F", "func()")
		}
		if linkname {
			a.Linknames = []manifest.Linkname{{Local: "F"}}
		}
		a.Assembly = assembly
		r, sink := linked(t, a)
		return outsideCallers(t, r, sink)[pkgA+"/a.go F"]
	}
	for _, tc := range []struct{ name, got, want string }{
		{"method with all three", ofMethod(true, true, true), `1 "io.Writer"`},
		{"method without the override", ofMethod(false, true, true), `3 "example.com/a.v"`},
		{"method with assembly only", ofMethod(false, false, true), `6 "example.com/a"`},
		{"function with all three", ofFunction(true, true, true), `3 "example.com/a.v"`},
		{"function without the variable", ofFunction(false, true, true), `4 ""`},
		{"function with assembly only", ofFunction(false, false, true), `6 "example.com/a"`},
		{"function with none", ofFunction(false, false, false), ``},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestALabelCountsAsOneElementOfItsClass(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("F", "func()"), method("G", "func()")))
	r, _ := linked(t, a)
	_, bare := weight(r.classes[0])
	a.Assembly = true
	r, _ = linked(t, a)
	_, labelled := weight(r.classes[0])
	if labelled != bare+2 {
		t.Errorf("elements %d with two labels, %d without", labelled, bare)
	}
}

func tableOf(t *testing.T, entries ...tableEntry) *linkedTable {
	t.Helper()
	return &linkedTable{format: tableFormat, entries: entries}
}

func entry(p *manifest.Package, counters bool) tableEntry {
	s := manifest.Encode(p)
	e := tableEntry{path: p.Path, manifest: &s}
	if counters {
		c := make([]uint64, p.Counters+1)
		e.counters = unsafe.Pointer(&c[0])
	}
	return e
}

func callTo(owner, name string) manifest.Edge {
	return manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormFunction, Owner: owner, Name: name, Descriptor: "func()"}
}

func TestAnEdgeIntoAPackageWithoutCountersIsNotSentAndIsCounted(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"))))
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()")))
	sink := &fakeSink{}
	r := newRun(tableOf(t, entry(a, true), entry(b, false)), resource{serviceName: "m", runID: "r"}, sink.send, func() int64 { return 7 }, func(string) {}, nil)
	if got := sentEdges(t, r, sink); len(got["run"]) != 0 {
		t.Errorf("sent %q", got["run"])
	}
	if e := r.edges; e.intoSkipped != 1 || e.unresolved != 0 || e.outside != 0 || e.sent != 0 {
		t.Errorf("stats %+v", e)
	}
	if len(r.skipped) != 1 || r.skipped[0].className != pkgB || r.skipped[0].reason != "package counters missing" {
		t.Errorf("skipped %+v", r.skipped)
	}
}

func TestAnInterfaceEdgeThroughAPackageWithoutCountersIsSentAndItsDirectEdgeIsCounted(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()",
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: pkgB + ".I", Name: "M", Descriptor: "func()"},
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormMethod, Owner: pkgB + ".T", Name: "M", Descriptor: "func()"})))
	b := pkg(pkgB, typeClass(pkgB+".T", method("M", "func()")))
	b.Interfaces = []manifest.Interface{iface(pkgB+".I", imethod("M", msig(nil), "func()"))}
	b.Types = []manifest.Type{typeSet(pkgB+".T", nil, tmethod("M", msig(nil), pkgB+".T"))}
	r, sink := runOf(t, entry(a, true), entry(b, false))
	if got := sentEdges(t, r, sink); !slices.Equal(got["run"], []string{"CALL example.com/b.I M func() virtual"}) {
		t.Errorf("sent %q", got["run"])
	}
	if e := r.edges; e.intoSkipped != 1 || e.unresolved != 0 || e.outside != 0 || e.sent != 1 {
		t.Errorf("stats %+v", e)
	}
}

func TestAnImplementerOfAnInterfaceOfAPackageWithoutCountersKeepsItsCaller(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()",
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: pkgB + ".I", Name: "M", Descriptor: "func()"})),
		typeClass(pkgA+".T", method("M", "func()")))
	a.Types = []manifest.Type{typeSet(pkgA+".T", nil, tmethod("M", msig(nil), pkgA+".T"))}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("G", "func()")))
	b.Interfaces = []manifest.Interface{iface(pkgB+".I", imethod("M", msig(nil), "func()"))}
	r, sink := runOf(t, entry(a, true), entry(b, false))
	if got := sentEdges(t, r, sink); !slices.Equal(got["run"], []string{"CALL example.com/b.I M func() virtual"}) {
		t.Errorf("sent %q", got["run"])
	}
	for _, c := range r.classes {
		if c.name == pkgA+".T" && !slices.Equal(c.interfaces, []string{pkgB + ".I"}) {
			t.Errorf("a.T lists %q", c.interfaces)
		}
	}
	if e := r.edges; e.intoSkipped != 0 || e.sent != 1 {
		t.Errorf("stats %+v", e)
	}
}

func TestAnInterfaceEdgeThroughAnAddedPackageIsKeptWhenAnImplementerIsSkipped(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()",
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: pkgA + ".I", Name: "M", Descriptor: "func()"})),
		typeClass(pkgA+".T", method("M", "func()")))
	a.Interfaces = []manifest.Interface{iface(pkgA+".I", imethod("M", msig(nil), "func()"))}
	a.Types = []manifest.Type{typeSet(pkgA+".T", nil, tmethod("M", msig(nil), pkgA+".T"))}
	b := pkg(pkgB, typeClass(pkgB+".U", method("M", "func(x)")))
	b.Types = []manifest.Type{typeSet(pkgB+".U", nil, tmethod("M", msig(nil), pkgB+".U"))}
	r, sink := runOf(t, entry(a, true), entry(b, false))
	if got := sentEdges(t, r, sink); !slices.Equal(got["run"], []string{"CALL example.com/a.I M func() virtual"}) {
		t.Errorf("sent %q", got["run"])
	}
	if e := r.edges; e.intoSkipped != 1 || e.sent != 1 {
		t.Errorf("stats %+v", e)
	}
}

func TestAnEdgeIntoAnUndecodablePackageCountsAsIntoSkipped(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"),
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: pkgB + ".I", Name: "M", Descriptor: "func()"},
		manifest.Edge{Kind: manifest.EdgeCall, Form: manifest.FormMethod, Owner: pkgB + ".T", Name: "M", Descriptor: "func()"})))
	bad := "\x7fgarbage"
	r, _ := runOf(t, entry(a, true), tableEntry{path: pkgB, manifest: &bad})
	if e := r.edges; e.intoSkipped != 3 || e.outside != 0 || e.unresolved != 0 {
		t.Errorf("stats %+v", e)
	}
	if len(r.skipped) != 1 {
		t.Errorf("skipped %+v", r.skipped)
	}
}

func TestAnEdgeIntoAClassSkippedForItsSizeIsNotSentAndIsCounted(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"), callTo(pkgA, "other")), method("other", "func()")))
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()"), method("G", "func()"), method("H", "func()"), method("I", "func()"), method("J", "func()")))
	r.indexPackages([]*manifest.Package{a, b})
	r.maxElements = 6
	r.addPackage(a, make([]uint64, a.Counters), clock)
	r.addPackage(b, make([]uint64, b.Counters), clock)
	if len(r.classes) != 1 || len(r.skipped) != 1 || r.skipped[0].reason != oversizeReason {
		t.Fatalf("classes %d skipped %+v", len(r.classes), r.skipped)
	}
	if r.edges.sent != 2 {
		t.Fatalf("before the drop: stats %+v", r.edges)
	}
	r.dropEdgesToUndeclaredClasses()
	if got := sentEdges(t, r, sink); !slices.Equal(got["run"], []string{"CALL example.com/a/a.go other func()"}) {
		t.Errorf("sent %q", got["run"])
	}
	if e := r.edges; e.intoSkipped != 1 || e.unresolved != 0 || e.sent != 1 {
		t.Errorf("stats %+v", e)
	}
}

func runOf(t *testing.T, entries ...tableEntry) (*run, *fakeSink) {
	sink := &fakeSink{}
	r := newRun(tableOf(t, entries...), resource{serviceName: "m", runID: "r"}, sink.send, func() int64 { return 7 }, func(string) {}, nil)
	return r, sink
}

func TestAnEdgeIntoACgoSkippedPackageCountsAsIntoSkipped(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"))))
	b := &manifest.Package{Path: pkgB, Skip: "cgo package, not woven"}
	r, _ := runOf(t, entry(a, true), entry(b, false))
	if r.edges.intoSkipped != 1 || r.edges.outside != 0 {
		t.Errorf("stats %+v", r.edges)
	}
}

func TestAnEdgeIntoAPackageNotWovenCountsAsIntoSkipped(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"))))
	r, _ := runOf(t, entry(a, true), tableEntry{path: pkgB})
	if r.edges.intoSkipped != 1 || r.edges.outside != 0 {
		t.Errorf("stats %+v", r.edges)
	}
}

func TestAPackageWithoutCountersStillLabelsWhatItsInitialiserNames(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("F", "func()")))
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("G", "func()")))
	b.InitRefs = []manifest.InitRef{{Var: pkgB + ".h", Edges: []manifest.Edge{fnRef(pkgA, "F")}}}
	r, sink := runOf(t, entry(a, true), entry(b, false))
	if got := outsideCallers(t, r, sink); got[pkgA+"/a.go F"] == "" {
		t.Errorf("labels %v", got)
	}
}

func TestNewRunDropsAnEdgeIntoAnOversizeClass(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F"))))
	big := method("F", "func()")
	for i := 0; i < maxManifestElements; i++ {
		big.ParamNames = append(big.ParamNames, "p")
	}
	b := pkg(pkgB, fileClass(pkgB+"/b.go", big))
	r, sink := runOf(t, entry(a, true), entry(b, true))
	if len(r.skipped) != 1 || r.skipped[0].reason != oversizeReason {
		t.Fatalf("skipped %+v", r.skipped)
	}
	if got := sentEdges(t, r, sink); len(got["run"]) != 0 {
		t.Errorf("sent %q", got["run"])
	}
	if r.edges.intoSkipped != 1 || r.edges.sent != 0 {
		t.Errorf("stats %+v", r.edges)
	}
}

func runIface() manifest.Interface {
	return iface(pkgA+".I", imethod("Run", msig(nil), "func()"))
}

func runTypes(b *manifest.Package) {
	b.Types = []manifest.Type{
		typeSet(pkgB+".W", nil, tmethod("Run", msig(nil), pkgB+".W"), tmethod("Other", msig(nil), pkgB+".W")),
		typeSet(pkgB+".X", nil, tmethod("Run", msig([]string{"int"}), pkgB+".X")),
		typeSet(pkgB+".Y", nil, tmethod("Stop", msig(nil), pkgB+".Y")),
	}
}

func runClasses() []manifest.Class {
	return []manifest.Class{
		typeClass(pkgB+".W", method("Run", "func()"), method("Other", "func()")),
		typeClass(pkgB+".X", method("Run", "func(int)")),
		typeClass(pkgB+".Y", method("Stop", "func()")),
	}
}

func TestAReferenceThroughAnInScopeInterfaceInAnInitialiserLabelsTheMethodsOfTheTypesThatListIt(t *testing.T) {
	for name, kind := range map[string]manifest.EdgeKind{"call": manifest.EdgeCall, "value": manifest.EdgeCreates} {
		t.Run(name, func(t *testing.T) {
			a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
			a.Interfaces = []manifest.Interface{runIface()}
			a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{{Kind: kind, Form: manifest.FormInterface, Owner: pkgA + ".I", Name: "Run", Descriptor: "func()"}}}}
			b := pkg(pkgB, runClasses()...)
			runTypes(b)
			r, sink := linked(t, a, b)
			wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".W Run": `3 "example.com/a.v"`})
			if r.edges.unlabelled != 0 {
				t.Errorf("stats %+v", r.edges)
			}
		})
	}
}

func TestAReferenceThroughAnInterfaceNoTypeListsInAnInitialiserLabelsEveryMethodThatMatches(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
	a.Interfaces = []manifest.Interface{iface(pkgA+".I", imethod("Run", msig(nil), "func()"), imethod("Missing", msig(nil), "func()"))}
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: pkgA + ".I", Name: "Run", Descriptor: "func()"}}}}
	b := pkg(pkgB, runClasses()...)
	runTypes(b)
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{pkgB + ".W Run": `3 "example.com/a.v"`})
}

func TestAReferenceThroughAnAnonymousInterfaceInAnInitialiserLabelsEveryMethodThatMatches(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
	a.InitRefs = []manifest.InitRef{
		{Var: pkgA + ".call", Edges: []manifest.Edge{{Kind: manifest.EdgeCall, Form: manifest.FormUnnamed, Owner: "interface{Run()}", Name: "Run", Descriptor: "func()", Sig: msig(nil)}}},
		{Var: pkgA + ".value", Edges: []manifest.Edge{{Kind: manifest.EdgeCreates, Form: manifest.FormUnnamed, Owner: "interface{Stop()}", Name: "Stop", Descriptor: "func()", Sig: msig(nil)}}},
	}
	b := pkg(pkgB, runClasses()...)
	runTypes(b)
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), map[string]string{
		pkgB + ".W Run":  `3 "example.com/a.call"`,
		pkgB + ".Y Stop": `3 "example.com/a.value"`,
	})
}

func TestAReferenceThroughAnInterfaceOutsideTheRulesInAnInitialiserLabelsNothingAndIsNotUnlabelled(t *testing.T) {
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("main", "func()")))
	a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{{Kind: manifest.EdgeCall, Form: manifest.FormInterface, Owner: "example.com/out.I", Name: "Run", Descriptor: "func()"}}}}
	b := pkg(pkgB, runClasses()...)
	runTypes(b)
	r, sink := linked(t, a, b)
	wantLabels(t, outsideCallers(t, r, sink), nil)
	if r.edges.unlabelled != 0 {
		t.Errorf("stats %+v", r.edges)
	}
}
