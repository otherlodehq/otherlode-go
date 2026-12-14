package main

import (
	"go/types"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/implcheck"
)

const (
	kindOverrides = 1
	kindVariable  = 3
	kindLinkname  = 4
	kindExport    = 5
	kindAssembly  = 6
)

type labelled struct {
	kind uint64
	name string
}

func sentLabels(t *testing.T, got []payload) map[probeKey]labelled {
	t.Helper()
	out := map[probeKey]labelled{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		if p.msg.Has(28) {
			t.Error("a manifest sets call_edges_recorded")
		}
		for _, l := range p.msg.Msgs(3) {
			ms := l.Msgs(27)
			if len(ms) > 1 {
				t.Errorf("%s %s carries %d outside callers", l.Str(4), l.Str(5), len(ms))
			}
			if l.Uint(3) != 1 && len(ms) > 0 {
				t.Errorf("a branch probe of %s carries an outside caller", l.Str(4))
			}
			for _, m := range ms {
				out[probeKey{l.Str(4), l.Str(5)}] = labelled{m.Uint(1), m.Str(2)}
			}
		}
	}
	return out
}

func outsideFixture(t *testing.T) (dir string, got []payload) {
	t.Helper()
	dir = fixture(t, "outside")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/outside", "OTHERLODE_EXCLUDE_PACKAGES=example.com/outside/out"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got = col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	return dir, got
}

func TestEachReasonALabelNamesReachesTheWireFromABuiltBinary(t *testing.T) {
	_, got := outsideFixture(t)
	labels := sentLabels(t, got)
	const m, l = "example.com/outside", "example.com/outside/lib"
	want := map[probeKey]labelled{
		{l + ".Quiet", "String"}: {kindOverrides, "fmt.Stringer"},
		{l + ".T", "Write"}:      {kindOverrides, "io.Writer"},
		{l + ".Dual", "Read"}:    {kindOverrides, "io.ReadCloser"},
		{l + ".Dual", "Close"}:   {kindOverrides, "io.Closer"},

		{l + ".Q", "Name"}:                          {kindVariable, m + ".Reg"},
		{l + ".T", "Extra"}:                         {kindVariable, ""},
		{l + "/lib.go", "Blank"}:                    {kindVariable, ""},
		{l + "/lib.go", "Handle"}:                   {kindVariable, m + ".Handler"},
		{l + "/lib.go", "handler"}:                  {kindVariable, l + ".h"},
		{l + "/lib.go", "shared"}:                   {kindVariable, l + ".B"},
		{l + "/lib.go", "wrap"}:                     {kindVariable, l + ".B"},
		{l + "/lib.go", "init.func1"}:               {kindVariable, l + ".cl"},
		{"example.com/outside/util/util.go", "Sum"}: {kindVariable, m + ".Sum"},

		{l + "/lib.go", "pushed"}: {kindLinkname, ""},
		{l + "/lib.go", "target"}: {kindLinkname, ""},
	}
	if runtime.GOARCH == "amd64" {
		const u = "example.com/outside/util"
		want[probeKey{u + "/util.go", "AsmAdd"}] = labelled{kindAssembly, u}
		want[probeKey{u + ".Acc", "Add"}] = labelled{kindAssembly, u}
	}
	for k, w := range want {
		if g, ok := labels[k]; !ok || g != w {
			t.Errorf("%v: label %+v (present %v), want %+v", k, g, ok, w)
		}
	}
	for k, g := range labels {
		if _, ok := want[k]; !ok {
			t.Errorf("%v carries an unexpected label %+v", k, g)
		}
	}
	for _, k := range []probeKey{{m + "/main.go", "main"}, {l + "/lib.go", "Unlabelled"}, {l + "/lib.go", "Run"}, {l + "/lib.go", "shared2"}, {l + ".Plain", "Describe"}, {l + ".Q", "hidden"}} {
		if g, ok := labels[k]; ok {
			t.Errorf("%v carries %+v, and nothing gives it a reason", k, g)
		}
	}
}

func TestAMethodOnlyOutOfScopeCodeConvertsHasALabelAndNoEdge(t *testing.T) {
	_, got := outsideFixture(t)
	const quiet = "example.com/outside/lib.Quiet"
	obs := readWire(t, got)
	if l := sentLabels(t, got)[probeKey{quiet, "String"}]; l.kind != kindOverrides {
		t.Fatalf("label %+v", l)
	}
	for caller, es := range obs.edges {
		for _, e := range es {
			if e.class == quiet && !e.virtual {
				t.Errorf("%v sends an edge to %s %s", caller, e.class, e.method)
			}
		}
	}
}

func TestEveryBodyTypesImplementsFindsForAListedOutOfScopeInterfaceCarriesTheLabel(t *testing.T) {
	dir, got := outsideFixture(t)
	labels := sentLabels(t, got)
	const m = "example.com/outside"
	rules := func(map[string]implcheck.Listed) func(string) bool {
		return func(p string) bool {
			return (p == m || strings.HasPrefix(p, m+"/")) && !strings.HasPrefix(p, m+"/out")
		}
	}
	prog, inScope, err := implcheck.Load(dir, goEnv(), false, rules, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []implcheck.Package
	for path, sp := range prog.Source {
		if inScope(path) {
			ip := implcheck.Package{Path: path, Pkg: sp.Pkg}
			for _, inst := range sp.Info.Instances {
				ip.Instances = append(ip.Instances, inst)
			}
			pkgs = append(pkgs, ip)
		}
	}
	concrete, _ := implcheck.Collect(pkgs, inScope)
	listed := map[string]*types.Interface{}
	for _, name := range []string{"fmt.Stringer", "io.Closer", "io.Reader", "io.ReadCloser", "io.Writer"} {
		path, id, _ := strings.Cut(name, ".")
		listed[name] = prog.Source[path].Pkg.Scope().Lookup(id).Type().Underlying().(*types.Interface)
	}
	listed["error"] = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

	justified := map[probeKey][]string{}
	for _, T := range concrete {
		for name, I := range listed {
			if !types.Implements(T, I) && !types.Implements(types.NewPointer(T), I) {
				continue
			}
			ms := types.NewMethodSet(types.NewPointer(T))
			for i := 0; i < I.NumMethods(); i++ {
				sel := ms.Lookup(I.Method(i).Pkg(), I.Method(i).Name())
				f, _ := sel.Obj().(*types.Func)
				recv := f.Origin().Type().(*types.Signature).Recv().Type()
				if pt, ok := recv.(*types.Pointer); ok {
					recv = pt.Elem()
				}
				rn, ok := types.Unalias(recv).(*types.Named)
				if !ok || !inScope(rn.Obj().Pkg().Path()) {
					continue
				}
				k := probeKey{rn.Obj().Pkg().Path() + "." + rn.Obj().Name(), f.Name()}
				justified[k] = append(justified[k], name)
				if g := labels[k]; g.kind != kindOverrides {
					t.Errorf("%v implements %s and carries %+v", k, name, g)
				}
			}
		}
	}
	if len(justified) < 4 {
		t.Errorf("types.Implements found only %d bodies", len(justified))
	}
	for k, g := range labels {
		if g.kind == kindOverrides && !slices.Contains(justified[k], g.name) {
			t.Errorf("extra: %v is labelled %s, which types.Implements does not justify", k, g.name)
		}
	}
	for k, names := range justified {
		slices.Sort(names)
		if g := labels[k]; g.name != names[0] {
			t.Errorf("%v is labelled %s, want the first by name of %q", k, g.name, names)
		}
	}
}

func TestACgoPackageWithAnExportedFunctionSendsNoProbeForIt(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		if _, err := exec.LookPath("cc"); err != nil {
			t.Skip("no C compiler on the path, so a cgo package cannot be built")
		}
	}
	dir := fixture(t, "cgoexport")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/cgoexport", "CGO_ENABLED=1"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	if r := skippedClasses(got)["example.com/cgoexport/native"]; r != "cgo package, not woven" {
		t.Errorf("skipped %v", skippedClasses(got))
	}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			if strings.Contains(l.Str(4), "/native") || l.Str(5) == "goCallback" {
				t.Errorf("a probe for %s %s", l.Str(4), l.Str(5))
			}
		}
	}
	for k, g := range sentLabels(t, got) {
		if g.kind == kindExport {
			t.Errorf("%v carries CGO_EXPORT", k)
		}
	}
}
