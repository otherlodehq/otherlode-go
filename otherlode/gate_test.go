package otherlode

import (
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

type gateInput struct {
	a, b  *manifest.Package
	extra []tableEntry
	table linkedTable
}

func gateOf(t *testing.T, change func(*gateInput)) gate {
	t.Helper()
	in := &gateInput{
		a: pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F")), method("pushed", "func()"))),
		b: pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()"), method("Real", "func()"))),
	}
	in.table.wrapped = true
	if change != nil {
		change(in)
	}
	entries := append([]tableEntry{entry(in.a, true), entry(in.b, true)}, in.extra...)
	tbl := tableOf(t, entries...)
	tbl.importers, tbl.overlay, tbl.wrapped, tbl.test = in.table.importers, in.table.overlay, in.table.wrapped, in.table.test
	r := newRun(tbl, resource{serviceName: "m", runID: "r"}, (&fakeSink{}).send, func() int64 { return 7 }, func(string) {}, nil)
	return r.gate
}

func reasonTexts(g gate) []string {
	var out []string
	for _, r := range g.reasons {
		out = append(out, r.why)
	}
	return out
}

func TestTheGatePassesWhenNothingIsMissing(t *testing.T) {
	g := gateOf(t, nil)
	if !g.pass || len(g.reasons) != 0 || g.String() != "pass" {
		t.Errorf("gate %+v %q", g, g)
	}
}

func TestEachGateReasonFailsTheGateOnItsOwn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*gateInput)
		want   string
		pkgs   []string
	}{
		{"a skipped package", func(in *gateInput) {
			in.extra = append(in.extra, entry(&manifest.Package{Path: "example.com/c", Skip: "cgo package, not woven"}, false))
		}, gateSkipped, nil},
		{"a package that was not woven", func(in *gateInput) { in.extra = append(in.extra, tableEntry{path: "example.com/c"}) }, gateSkipped, nil},
		{"a package without counters", func(in *gateInput) {
			in.extra = append(in.extra, entry(pkg("example.com/c", fileClass("example.com/c/c.go", method("G", "func()"))), false))
		}, gateSkipped, nil},
		{"a skipped class", func(in *gateInput) {
			in.b.Skipped = []manifest.Skipped{{Class: pkgB + "/gen.go", Reason: "generated"}}
		}, gateSkipped, nil},
		{"an unresolved edge", func(in *gateInput) {
			in.a.Classes[0].Probes[0].Edges = []manifest.Edge{callTo(pkgB, "Gone")}
		}, gateUnresolved, nil},
		{"an unlabelled initialiser reference", func(in *gateInput) {
			in.a.InitRefs = []manifest.InitRef{{Var: pkgA + ".v", Edges: []manifest.Edge{fnRef(pkgB, "Gone")}}}
		}, gateUnlabelled, nil},
		{"a linkname target with no probe", func(in *gateInput) {
			in.a.Linknames = []manifest.Linkname{{Local: "pushed", Target: pkgB + ".Missing"}}
		}, gateLinkname, nil},
		{"an unwoven importer", func(in *gateInput) { in.table.importers = "example.com/main,example.com/z" }, gateImporters, []string{"example.com/main", "example.com/z"}},
		{"an overlay", func(in *gateInput) { in.table.overlay = true }, gateOverlay, nil},
		{"a build outside the wrapper", func(in *gateInput) { in.table.wrapped = false }, gateUnwrapped, nil},
		{"a test binary", func(in *gateInput) { in.table.test = pkgA }, gateTestBinary, nil},
	} {
		g := gateOf(t, tc.change)
		if g.pass || len(g.reasons) != 1 || g.reasons[0].why != tc.want || !slices.Equal(g.reasons[0].packages, tc.pkgs) {
			t.Errorf("%s: gate %+v", tc.name, g)
			continue
		}
		if s := g.String(); !strings.HasPrefix(s, "fail: "+tc.want) || !strings.Contains(s, strings.Join(tc.pkgs, ", ")) {
			t.Errorf("%s: text %q", tc.name, s)
		}
	}
}

func TestADroppedEdgeFailsTheGate(t *testing.T) {
	r, warned, a, _ := limited(t, 3)
	r.addPackage(a, nil, 5)
	g := r.computeGate(&linkedTable{wrapped: true})
	if g.pass || !slices.Equal(reasonTexts(g), []string{gateDropped}) {
		t.Errorf("gate %+v (warned %q)", g, *warned)
	}
}

func TestAClassTooLargeToReportFailsTheGate(t *testing.T) {
	r, _, a, _ := limited(t, 2)
	r.addPackage(a, nil, 5)
	g := r.computeGate(&linkedTable{wrapped: true})
	if g.pass || !slices.Contains(reasonTexts(g), gateSkipped) {
		t.Errorf("gate %+v", g)
	}
}

func TestAFunctionWithNoGoBodyDoesNotFailTheGate(t *testing.T) {
	g := gateOf(t, func(in *gateInput) {
		in.b.Skipped = []manifest.Skipped{{Class: pkgB + "/b.go", Reason: manifest.BodylessReason("Stub")}}
		in.a.Classes[0].Probes[0].Edges = []manifest.Edge{callTo(pkgB, "Stub")}
	})
	if !g.pass {
		t.Errorf("gate %+v", g)
	}
}

func TestALinknameThatFindsItsTargetOrLeavesTheTableDoesNotFailTheGate(t *testing.T) {
	for name, l := range map[string]manifest.Linkname{
		"a target with a probe":               {Local: "pushed", Target: pkgB + ".Real"},
		"a pulled target with a probe":        {Target: pkgB + ".Real"},
		"a target with no body":               {Local: "pushed", Target: pkgB + ".Stub"},
		"a target in a package outside":       {Local: "pushed", Target: "example.com/other.Missing"},
		"a target in the standard library":    {Target: "runtime.nanotime"},
		"a directive with no target":          {Local: "pushed"},
		"a target with no package path split": {Local: "pushed", Target: "nodot"},
		"a target in main when none is woven": {Target: "main.Missing"},
	} {
		g := gateOf(t, func(in *gateInput) {
			in.b.Skipped = []manifest.Skipped{{Class: pkgB + "/b.go", Reason: manifest.BodylessReason("Stub")}}
			in.a.Linknames = []manifest.Linkname{l}
		})
		if !g.pass {
			t.Errorf("%s: gate %+v", name, g)
		}
	}
}

func TestALinknameTargetThatNamesNoProbeFailsTheGateWhateverItsLocal(t *testing.T) {
	for name, l := range map[string]manifest.Linkname{
		"a pushed function":      {Local: "pushed", Target: pkgB + ".Missing"},
		"a pulled function":      {Target: pkgB + ".Missing"},
		"a method of a type":     {Target: pkgB + ".(*T).M"},
		"a function of main":     {Target: "main.F"},
		"a generic that is gone": {Target: pkgB + ".Gen"},
	} {
		g := gateOf(t, func(in *gateInput) {
			in.b.Classes = pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()"), method("Real", "func()")), typeClass(pkgB+".T", method("M", "func()"))).Classes
			in.b.Counters = 3
			app := pkg("example.com/app", fileClass("example.com/app/main.go", method("F", "func()")))
			app.Name = "main"
			in.extra = append(in.extra, entry(app, true))
			in.a.Linknames = []manifest.Linkname{l}
		})
		if g.pass || !slices.Contains(reasonTexts(g), gateLinkname) {
			t.Errorf("%s: gate %+v", name, g)
		}
	}
}

func TestEveryFailingReasonIsListed(t *testing.T) {
	g := gateOf(t, func(in *gateInput) {
		in.table = linkedTable{importers: "example.com/main", overlay: true, test: pkgA}
		in.extra = append(in.extra, tableEntry{path: "example.com/c"})
	})
	want := []string{gateSkipped, gateImporters, gateOverlay, gateUnwrapped, gateTestBinary}
	if g.pass || !slices.Equal(reasonTexts(g), want) {
		t.Errorf("gate %+v", g)
	}
}
