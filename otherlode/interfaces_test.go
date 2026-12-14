package otherlode

import (
	"slices"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

func msig(params []string, results ...string) string { return manifest.JoinSig("", params, results) }

func iface(class string, methods ...manifest.InterfaceMethod) manifest.Interface {
	return manifest.Interface{Class: class, Methods: methods}
}

func imethod(name, sig, desc string) manifest.InterfaceMethod {
	return manifest.InterfaceMethod{Name: name, Sig: sig, Descriptor: desc}
}

func typeSet(class string, reach []string, methods ...manifest.Method) manifest.Type {
	return manifest.Type{Class: class, Methods: methods, Reach: reach}
}

func tmethod(name, sig, decl string) manifest.Method {
	return manifest.Method{Name: name, Sig: sig, Decl: decl}
}

func interfaceNames(t *testing.T, r *run, sink *fakeSink) map[string][]string {
	t.Helper()
	r.flush()
	out := map[string][]string{}
	for _, s := range sink.take() {
		if s.path != manifestPath {
			continue
		}
		names := map[int64]string{}
		for _, p := range s.msg.Msgs(3) {
			names[p.Int(1)] = p.Str(4)
		}
		for _, c := range s.msg.Msgs(8) {
			out[names[c.Int(1)]] = c.Strs(3)
		}
	}
	return out
}

func TestATypeListsEveryInterfaceItImplementsAndOnlyThose(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{
		iface("example.com/a.I", imethod("M", msig(nil), "func()")),
		iface("example.com/a.Both", imethod("M", msig(nil), "func()"), imethod("N", msig([]string{"int"}), "func(int)")),
		iface("example.com/a.Other", imethod("M", msig([]string{"string"}), "func(string)")),
	}
	b := pkg("example.com/b", typeClass("example.com/b.T", method("M", "func()"), method("N", "func(int)")),
		typeClass("example.com/b.U", method("M", "func()")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.T", nil, tmethod("M", msig(nil), "example.com/b.T"), tmethod("N", msig([]string{"int"}), "example.com/b.T")),
		typeSet("example.com/b.U", nil, tmethod("M", msig(nil), "example.com/b.U")),
	}
	r, sink := linked(t, a, b)
	got := interfaceNames(t, r, sink)
	if want := []string{"example.com/a.Both", "example.com/a.I"}; !slices.Equal(got["example.com/b.T"], want) {
		t.Errorf("T: got %q, want %q", got["example.com/b.T"], want)
	}
	if want := []string{"example.com/a.I"}; !slices.Equal(got["example.com/b.U"], want) {
		t.Errorf("U: got %q, want %q", got["example.com/b.U"], want)
	}
}

func TestAPromotedMethodListsTheInterfaceOnTheTypeThatDeclaresItsBody(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.AB",
		imethod("A", msig(nil), "func()"), imethod("B", msig(nil), "func()"))}
	b := pkg("example.com/b",
		typeClass("example.com/b.E1", method("A", "func()")),
		typeClass("example.com/b.E2", method("B", "func()")),
		typeClass("example.com/b.Lonely", method("A", "func()")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.E1", nil, tmethod("A", msig(nil), "example.com/b.E1")),
		typeSet("example.com/b.E2", nil, tmethod("B", msig(nil), "example.com/b.E2")),
		typeSet("example.com/b.Lonely", nil, tmethod("A", msig(nil), "example.com/b.Lonely")),
		typeSet("example.com/b.Outer2", nil, tmethod("A", msig(nil), "example.com/b.E1"), tmethod("B", msig(nil), "example.com/b.E2")),
		typeSet("", nil, tmethod("A", msig(nil), "example.com/b.E1"), tmethod("B", msig(nil), "example.com/b.E2")),
	}
	r, sink := linked(t, a, b)
	got := interfaceNames(t, r, sink)
	for _, c := range []string{"example.com/b.E1", "example.com/b.E2"} {
		if want := []string{"example.com/a.AB"}; !slices.Equal(got[c], want) {
			t.Errorf("%s: got %q, want %q", c, got[c], want)
		}
	}
	if len(got["example.com/b.Lonely"]) != 0 {
		t.Errorf("a type that has one of two methods lists %q", got["example.com/b.Lonely"])
	}
}

func TestAMethodWithNoBodyInScopeListsNothingButDoesNotStopTheTypeImplementing(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.AB",
		imethod("A", msig(nil), "func()"), imethod("Lock", msig(nil), "func()"))}
	b := pkg("example.com/b", typeClass("example.com/b.E1", method("A", "func()")))
	b.Types = []manifest.Type{typeSet("example.com/b.Outer", nil,
		tmethod("A", msig(nil), "example.com/b.E1"), tmethod("Lock", msig(nil), ""))}
	r, sink := linked(t, a, b)
	got := interfaceNames(t, r, sink)
	if want := []string{"example.com/a.AB"}; !slices.Equal(got["example.com/b.E1"], want) {
		t.Fatalf("E1: got %q, want %q", got["example.com/b.E1"], want)
	}
}

func TestAnInterfaceOutsideTheWovenPackagesIsNeverListed(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{iface("io.Closer", imethod("Close", msig(nil, "error"), "func() error")), iface("error", imethod("Error", msig(nil, "string"), "func() string"))}
	b := pkg("example.com/b", typeClass("example.com/b.T", method("Close", "func() error")))
	b.Types = []manifest.Type{typeSet("example.com/b.T", nil, tmethod("Close", msig(nil, "error"), "example.com/b.T"))}
	r, sink := linked(t, a, b)
	if got := interfaceNames(t, r, sink); len(got["example.com/b.T"]) != 0 {
		t.Fatalf("got %q", got["example.com/b.T"])
	}
}

func TestAMethodFromAnEmbeddedInterfaceListsTheInterfaceOnEveryMethodThatCouldAnswer(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.K", imethod("M", msig([]string{"int"}), "func(int)"))}
	b := pkg("example.com/b",
		typeClass("example.com/b.Impl", method("M", "func(int)")),
		typeClass("example.com/b.Wrong", method("M", "func(string)")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.Impl", nil, tmethod("M", msig([]string{"int"}), "example.com/b.Impl")),
		typeSet("example.com/b.Wrong", nil, tmethod("M", msig([]string{"string"}), "example.com/b.Wrong")),
		typeSet("example.com/b.Wrapper", nil, tmethod("M", msig([]string{"int"}), manifest.DynamicDecl)),
	}
	r, sink := linked(t, a, b)
	got := interfaceNames(t, r, sink)
	if want := []string{"example.com/a.K"}; !slices.Equal(got["example.com/b.Impl"], want) {
		t.Errorf("Impl: got %q, want %q", got["example.com/b.Impl"], want)
	}
	if len(got["example.com/b.Wrong"]) != 0 {
		t.Errorf("Wrong: got %q", got["example.com/b.Wrong"])
	}
}

func TestAGenericTypeImplementsByNameAndShape(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormInterface, "example.com/a.Getter", "Get", "func() int", 0))))
	a.Interfaces = []manifest.Interface{iface("example.com/a.Getter", imethod("Get", msig(nil, "int"), "func() int"))}
	b := pkg("example.com/b", typeClass("example.com/b.Box", method("Get", "func() E")), typeClass("example.com/b.Two", method("Get", "func() (int, error)")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.Box", nil, tmethod("Get", msig(nil, manifest.TypeParam), "example.com/b.Box")),
		typeSet("example.com/b.Two", nil, tmethod("Get", msig(nil, "int", "error"), "example.com/b.Two")),
	}
	r, sink := linked(t, a, b)
	if got := interfaceNames(t, r, sink); !slices.Equal(got["example.com/b.Box"], []string{"example.com/a.Getter"}) || len(got["example.com/b.Two"]) != 0 {
		t.Fatalf("got %q", got)
	}
}

func TestAnInterfaceEdgeNeedsNoDirectEdgeWhenTheImplementersDescriptorMatches(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormInterface, "example.com/a.I", "M", "func(int)", 1))))
	a.Interfaces = []manifest.Interface{iface("example.com/a.I", imethod("M", msig([]string{"int"}), "func(int)"))}
	b := pkg("example.com/b", typeClass("example.com/b.T", method("M", "func(int)")))
	b.Types = []manifest.Type{typeSet("example.com/b.T", nil, tmethod("M", msig([]string{"int"}), "example.com/b.T"))}
	r, sink := linked(t, a, b)
	if got, want := sentEdges(t, r, sink)["run"], []string{"CALL example.com/a.I M func(int) virtual"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestADirectEdgeReachesAnImplementerWhoseDescriptorIsSpelledDifferently(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go",
		method("run", "func()", call(manifest.FormInterface, "example.com/a.I", "M", "func(example.com/a.Bytes)", 1)),
		method("later", "func()", creates(call(manifest.FormInterface, "example.com/a.I", "M", "func(example.com/a.Bytes)", 1)))))
	a.Interfaces = []manifest.Interface{iface("example.com/a.I", imethod("M", msig([]string{"[]uint8"}), "func(example.com/a.Bytes)"))}
	b := pkg("example.com/b",
		typeClass("example.com/b.Same", method("M", "func(example.com/a.Bytes)")),
		typeClass("example.com/b.Spelled", method("M", "func([]uint8)")),
		typeClass("example.com/b.Box", method("M", "func(E)")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.Same", nil, tmethod("M", msig([]string{"[]uint8"}), "example.com/b.Same")),
		typeSet("example.com/b.Spelled", nil, tmethod("M", msig([]string{"[]uint8"}), "example.com/b.Spelled")),
		typeSet("example.com/b.Box", nil, tmethod("M", msig([]string{manifest.TypeParam}), "example.com/b.Box")),
	}
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)
	want := []string{
		"CALL example.com/a.I M func(example.com/a.Bytes) virtual",
		"CALL example.com/b.Box M func(E)",
		"CALL example.com/b.Spelled M func([]uint8)",
	}
	slices.Sort(got["run"])
	if !slices.Equal(got["run"], want) {
		t.Errorf("run: got %q, want %q", got["run"], want)
	}
	wantLater := []string{
		"CREATES example.com/a.I M func(example.com/a.Bytes) virtual",
		"CREATES example.com/b.Box M func(E)",
		"CREATES example.com/b.Spelled M func([]uint8)",
	}
	slices.Sort(got["later"])
	if !slices.Equal(got["later"], wantLater) {
		t.Errorf("later: got %q, want %q", got["later"], wantLater)
	}
	if r.edges.fallback != 4 {
		t.Errorf("fallback %d, want 4", r.edges.fallback)
	}
}

func TestAnInterfaceEdgeIsUnresolvedWhenNoManifestDeclaresTheInterface(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormInterface, "example.com/a.Gone", "M", "func()", 0))))
	r, sink := linked(t, a)
	if got := sentEdges(t, r, sink)["run"]; len(got) != 0 || r.edges.unresolved != 1 {
		t.Fatalf("got %q, unresolved %d", got, r.edges.unresolved)
	}
}

func TestAnInterfaceNoTypeListsIsWidenedByNameAndSignature(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		call(manifest.FormInterface, "example.com/a.I", "M", "func()", 0))),
		typeClass("example.com/a.T", method("M", "func()"), method("X", "func()")),
		typeClass("example.com/a.U", method("M", "func(int)")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.I", imethod("M", msig(nil), "func()"), imethod("N", msig(nil), "func()"))}
	a.Types = []manifest.Type{
		typeSet("example.com/a.T", nil, tmethod("M", msig(nil), "example.com/a.T")),
		typeSet("example.com/a.U", nil, tmethod("M", msig([]string{"int"}), "example.com/a.U")),
	}
	r, sink := linked(t, a)
	got := sentEdges(t, r, sink)["run"]
	if want := []string{"CALL example.com/a.T M func()"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if r.edges.unresolved != 0 || r.edges.widened != 1 || r.edges.unnamed != 1 {
		t.Fatalf("stats %+v", r.edges)
	}
}

func unnamedEdge(name, sig string, generic bool) manifest.Edge {
	e := call(manifest.FormUnnamed, "interface{...}", name, "func()", 0)
	e.Sig, e.Generic = sig, generic
	return e
}

func TestAnUnnamedEdgeReachesEveryMethodOfThatNameAndSignature(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()",
		unnamedEdge("M", msig([]string{"int"}, "string"), false),
		creates(unnamedEdge("M", msig([]string{"int"}, "string"), false)),
		unnamedEdge("G", msig([]string{manifest.TypeParam}), true))))
	b := pkg("example.com/b",
		typeClass("example.com/b.T", method("M", "func(int) string"), method("G", "func(int)")),
		typeClass("example.com/b.U", method("M", "func(string) string"), method("G", "func(string, int)")),
		typeClass("example.com/b.V", method("M", "func(int) string"), method("G", "func(...int)")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.T", nil, tmethod("M", msig([]string{"int"}, "string"), "example.com/b.T"), tmethod("G", msig([]string{"int"}), "example.com/b.T")),
		typeSet("example.com/b.U", nil, tmethod("M", msig([]string{"string"}, "string"), "example.com/b.U"), tmethod("G", msig([]string{"string", "int"}), "example.com/b.U")),
		typeSet("example.com/b.V", nil, tmethod("M", msig([]string{"int"}, "string"), "example.com/b.V"), tmethod("G", msig([]string{"...int"}), "example.com/b.V")),
		typeSet("example.com/b.Outer", nil, tmethod("M", msig([]string{"int"}, "string"), "example.com/b.T")),
	}
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)["run"]
	slices.Sort(got)
	want := []string{
		"CALL example.com/b.T G func(int)",
		"CALL example.com/b.T M func(int) string",
		"CALL example.com/b.V M func(int) string",
		"CREATES example.com/b.T M func(int) string",
		"CREATES example.com/b.V M func(int) string",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if r.edges.unnamed != 3 || r.edges.widened != 5 {
		t.Fatalf("stats %+v", r.edges)
	}
}

func TestConvertedTypesGiveCreatesEdgesToTheirExportedMethodsAndWhatTheyReach(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Classes[0].Probes[0].Converted = []manifest.Converted{{Type: "example.com/b.T"}, {Type: "example.com/b.Gone"}}
	b := pkg("example.com/b",
		typeClass("example.com/b.T", method("Run", "func()"), method("hidden", "func()")),
		typeClass("example.com/b.Inner", method("Deep", "func()")),
		typeClass("example.com/b.Far", method("Far", "func()")),
		typeClass("example.com/b.Unreached", method("Nope", "func()")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.T", []string{"example.com/b.Inner"},
			tmethod("Run", msig(nil), "example.com/b.T"), tmethod("hidden", msig(nil), "example.com/b.T"),
			tmethod("Deep", msig(nil), "example.com/b.Inner"), tmethod("Dyn", msig(nil), manifest.DynamicDecl), tmethod("Lock", msig(nil), "")),
		typeSet("example.com/b.Inner", []string{"example.com/b.Far", "example.com/b.T"}, tmethod("Deep", msig(nil), "example.com/b.Inner")),
		typeSet("example.com/b.Far", nil, tmethod("Far", msig(nil), "example.com/b.Far")),
		typeSet("example.com/b.Unreached", nil, tmethod("Nope", msig(nil), "example.com/b.Unreached")),
	}
	r, sink := linked(t, a, b)
	got := sentEdges(t, r, sink)["run"]
	slices.Sort(got)
	want := []string{
		"CREATES example.com/b.Inner Deep func()",
		"CREATES example.com/b.Far Far func()",
		"CREATES example.com/b.T Run func()",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if r.edges.converted != 3 {
		t.Fatalf("stats %+v", r.edges)
	}
}

func TestATypeArgumentToAnInScopeGenericCountsOnlyWhenThatPackageConvertsItsTypeParameters(t *testing.T) {
	for _, flag := range []bool{false, true} {
		a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
		a.Classes[0].Probes[0].Converted = []manifest.Converted{{Type: "example.com/b.T", Via: "example.com/g"}, {Type: "example.com/b.U", Via: "example.com/skipped"}}
		g := pkg("example.com/g", fileClass("example.com/g/g.go", method("G", "func()")))
		g.ConvertsTypeParams = flag
		skipped := &manifest.Package{Path: "example.com/skipped", Skip: "cgo package, not woven"}
		b := pkg("example.com/b", typeClass("example.com/b.T", method("Run", "func()")), typeClass("example.com/b.U", method("Use", "func()")))
		b.Types = []manifest.Type{
			typeSet("example.com/b.T", nil, tmethod("Run", msig(nil), "example.com/b.T")),
			typeSet("example.com/b.U", nil, tmethod("Use", msig(nil), "example.com/b.U")),
		}
		r, sink := linked(t, a, g, skipped, b)
		got := sentEdges(t, r, sink)["run"]
		slices.Sort(got)
		want := []string{"CREATES example.com/b.U Use func()"}
		if flag {
			want = []string{"CREATES example.com/b.T Run func()", "CREATES example.com/b.U Use func()"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("flag %v: got %q, want %q", flag, got, want)
		}
	}
}

func TestEdgesAreCountedAfterDuplicatesAreRemoved(t *testing.T) {
	e := call(manifest.FormFunction, "example.com/b", "F", "func()", 0)
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()", e, e, e)))
	b := pkg("example.com/b", fileClass("example.com/b/b.go", method("F", "func()")))
	r, _ := linked(t, a, b)
	if r.edges.sent != 1 {
		t.Fatalf("sent %d, want 1", r.edges.sent)
	}
}

func TestInterfaceNamesCountTowardTheClassElementsAndAreSentSorted(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{
		iface("example.com/a.Z", imethod("M", msig(nil), "func()")),
		iface("example.com/a.A", imethod("M", msig(nil), "func()")),
	}
	b := pkg("example.com/b", typeClass("example.com/b.T", method("M", "func()")))
	b.Types = []manifest.Type{typeSet("example.com/b.T", nil, tmethod("M", msig(nil), "example.com/b.T"))}
	r, sink := linked(t, a, b)
	_, elements := weight(r.classes[1])
	if want := 1 + 1 + 2; elements != want {
		t.Fatalf("elements %d, want %d (class, probe, two interface names)", elements, want)
	}
	if got, want := interfaceNames(t, r, sink)["example.com/b.T"], []string{"example.com/a.A", "example.com/a.Z"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAnInterfaceMethodPromotedFromAnEmbeddedInterfaceListsTheTypesThatDeclareIt(t *testing.T) {
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.K", imethod("M", msig(nil), "func()"), imethod("N", msig(nil), "func()"))}
	b := pkg("example.com/b",
		typeClass("example.com/b.W", method("Own", "func()")),
		typeClass("example.com/b.A", method("M", "func()")),
		typeClass("example.com/b.B", method("N", "func()")))
	b.Types = []manifest.Type{
		typeSet("example.com/b.W", nil, tmethod("M", msig(nil), manifest.DynamicDecl), tmethod("N", msig(nil), manifest.DynamicDecl)),
		typeSet("example.com/b.A", nil, tmethod("M", msig(nil), "example.com/b.A")),
		typeSet("example.com/b.B", nil, tmethod("N", msig(nil), "example.com/b.B")),
	}
	r, sink := linked(t, a, b)
	got := interfaceNames(t, r, sink)
	for _, c := range []string{"example.com/b.A", "example.com/b.B"} {
		if !slices.Equal(got[c], []string{"example.com/a.K"}) {
			t.Errorf("%s lists %q, want a.K", c, got[c])
		}
	}
}

func TestAnInterfaceEdgeWhoseDescriptorDiffersFromABodyGetsADirectEdge(t *testing.T) {
	e := call(manifest.FormInterface, "example.com/a.S", "Next", "func() E", 0)
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()", e)),
		typeClass("example.com/a.Ints", method("Next", "func() int")))
	a.Interfaces = []manifest.Interface{iface("example.com/a.S", imethod("Next", msig(nil, "int"), "func() int"))}
	a.Types = []manifest.Type{typeSet("example.com/a.Ints", nil, tmethod("Next", msig(nil, "int"), "example.com/a.Ints"))}
	r, sink := linked(t, a)
	got := sentEdges(t, r, sink)["run"]
	slices.Sort(got)
	want := []string{"CALL example.com/a.Ints Next func() int", "CALL example.com/a.S Next func() E virtual"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWideningAndFallbackAreCountedAfterDuplicatesAreRemoved(t *testing.T) {
	u := unnamedEdge("M", msig(nil), false)
	a := pkg("example.com/a", fileClass("example.com/a/a.go", method("run", "func()", u,
		call(manifest.FormUnnamed, "other{...}", "M", "func()", 0))),
		typeClass("example.com/a.T", method("M", "func()")))
	a.Types = []manifest.Type{typeSet("example.com/a.T", nil, tmethod("M", msig(nil), "example.com/a.T"))}
	a.Classes[0].Probes[0].Edges[1].Sig = msig(nil)
	r, sink := linked(t, a)
	if got := sentEdges(t, r, sink)["run"]; len(got) != 1 || r.edges.widened != 1 || r.edges.sent != 1 {
		t.Fatalf("got %q, stats %+v", got, r.edges)
	}
}
