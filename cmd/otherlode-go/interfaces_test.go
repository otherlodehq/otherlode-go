package main

import (
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/implcheck"
)

type wireRun struct {
	probes  map[probeKey]string
	listed  map[[2]string]bool
	callers map[[2]string][]implcheck.Caller
	edges   map[probeKey][]sentEdge
}

func (w *wireRun) Listed(class, iface string) bool { return w.listed[[2]string{class, iface}] }

func (w *wireRun) ProbeDescriptor(class, method string) (string, bool) {
	d, ok := w.probes[probeKey{class, method}]
	return d, ok
}

func (w *wireRun) Callers(iface, method string) []implcheck.Caller {
	return w.callers[[2]string{iface, method}]
}

func readWire(t *testing.T, got []payload) *wireRun {
	t.Helper()
	w := &wireRun{probes: map[probeKey]string{}, listed: map[[2]string]bool{}, callers: map[[2]string][]implcheck.Caller{}, edges: map[probeKey][]sentEdge{}}
	names := map[uint64]string{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			names[l.Uint(1)] = l.Str(4)
			w.probes[probeKey{l.Str(4), l.Str(5)}] = l.Str(6)
		}
		for _, c := range p.msg.Msgs(8) {
			for _, n := range c.Strs(3) {
				w.listed[[2]string{names[c.Uint(1)], n}] = true
			}
		}
	}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			caller := probeKey{l.Str(4), l.Str(5)}
			for _, e := range l.Msgs(14) {
				w.edges[caller] = append(w.edges[caller], sentEdge{e.Str(1), e.Str(2), e.Str(3), e.Uint(4) == 1, e.Uint(5) == 1})
			}
		}
	}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			caller := probeKey{l.Str(4), l.Str(5)}
			for _, e := range l.Msgs(14) {
				if e.Uint(4) != 1 {
					continue
				}
				creates := e.Uint(5) == 1
				w.callers[[2]string{e.Str(1), e.Str(2)}] = append(w.callers[[2]string{e.Str(1), e.Str(2)}], implcheck.Caller{
					Class: caller.class, Method: caller.method, Creates: creates, Descriptor: e.Str(3),
					Direct: func(class, method, descriptor string) bool {
						return slices.Contains(w.edges[caller], sentEdge{class, method, descriptor, false, creates})
					}})
			}
		}
	}
	return w
}

type sentEdge struct {
	class, method, descriptor string
	virtual, creates          bool
}

func checkSentEdgesLand(t *testing.T, w *wireRun) {
	t.Helper()
	listed := map[string]bool{}
	for k := range w.listed {
		listed[k[1]] = true
	}
	for caller, es := range w.edges {
		for _, e := range es {
			if e.virtual {
				continue
			}
			if d, ok := w.probes[probeKey{e.class, e.method}]; !ok || d != e.descriptor {
				t.Errorf("%v sends an edge to %s %s %s that names no such probe (%q)", caller, e.class, e.method, e.descriptor, d)
			}
		}
	}
}

func checkFixtureEdges(t *testing.T, w *wireRun) {
	t.Helper()
	const m = "example.com/edges/iface"
	has := func(caller, method string, e sentEdge) {
		t.Helper()
		if !slices.Contains(w.edges[probeKey{caller, method}], e) {
			t.Errorf("%s %s sends no %+v: %+v", caller, method, e, w.edges[probeKey{caller, method}])
		}
	}
	file := m + "/iface.go"
	quiet, loud := "example.com/edges/iface.Plain", "example.com/edges/iface.Plain"
	has(file, "Run", sentEdge{quiet, "Quiet", "func() string", false, true})
	has(file, "Run", sentEdge{loud, "Loud", "func() string", false, true})
	has(file, "Anon", sentEdge{loud, "Loud", "func() string", false, false})
	has(file, "Constrained[...]", sentEdge{quiet, "Quiet", "func() string", false, false})
	has(file, "Constrained[...]", sentEdge{m + ".Twin", "Quiet", "func() string", false, false})
	has(file, "CallSrc", sentEdge{m + ".IntSrc", "Next", "func() int", true, false})
	has(file, "CallPair", sentEdge{m + ".StrPair", "Put", "func(string, []byte) bool", true, false})
	for _, caller := range []string{"CallW4u", "CallW4uPtr", "CallW2u", "CallGW"} {
		has(file, caller, sentEdge{m + ".I4u", "Name9", "func() string", true, caller == "CallGW"})
	}
	has(file, "CallWE", sentEdge{m + ".E4", "Error", "func() string", true, false})
	has(file, "CallAB", sentEdge{m + ".PartA", "A", "func() string", false, false})
	has(file, "CallAB", sentEdge{m + ".PartB", "B", "func() string", false, false})
	has(file, "Run", sentEdge{m + ".Spelled", "Put", "func(example.com/edges/iface.Bytes, int32) interface{}", false, false})
}

func TestEveryInterfaceEdgeOfABuiltBinaryReachesEachImplementerTypesImplementsFinds(t *testing.T) {
	dir := fixture(t, "edges")
	col, url := newCollector(t)
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/edges", "OTHERLODE_EXCLUDE_PACKAGES=example.com/edges/out"}, "build", "-o", "app", ".")
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	obs := readWire(t, got)
	checkSentEdgesLand(t, obs)
	checkFixtureEdges(t, obs)

	rules := func(map[string]implcheck.Listed) func(string) bool {
		return func(p string) bool {
			return p == "example.com/edges" || strings.HasPrefix(p, "example.com/edges/") && !strings.HasPrefix(p, "example.com/edges/out")
		}
	}
	prog, inScope, err := implcheck.Load(dir, goEnv(), false, rules, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []implcheck.Package
	for path, sp := range prog.Source {
		if !inScope(path) {
			continue
		}
		ip := implcheck.Package{Path: path, Pkg: sp.Pkg}
		for _, inst := range sp.Info.Instances {
			ip.Instances = append(ip.Instances, inst)
		}
		pkgs = append(pkgs, ip)
	}
	concrete, ifaces := implcheck.Collect(pkgs, inScope)
	rep := implcheck.Check(concrete, ifaces, inScope, obs)
	checkCallsOnTypeParameters(t, obs, prog, concrete)
	for _, m := range rep.Misses {
		t.Errorf("miss: %s", m)
	}
	t.Logf("%d pairs, %d bodies, %d fallback checks", rep.Pairs, rep.Bodies, rep.Fallback)
	if rep.Pairs < 8 || rep.Bodies < 8 {
		t.Errorf("only %d pairs and %d bodies", rep.Pairs, rep.Bodies)
	}
	if rep.Fallback == 0 {
		t.Error("no interface method needed a direct edge: the fixture lost its mismatched spellings")
	}
	for _, want := range [][2]string{
		{"example.com/edges/iface.Spelled", "example.com/edges/iface.Sink"},
		{"example.com/edges/iface.NamedResults", "example.com/edges/iface.Named"},
		{"example.com/edges/iface.Applier", "example.com/edges/iface.Apply"},
		{"example.com/edges/iface.Counter", "example.com/edges/iface.IntSource"},
		{"example.com/edges/iface.Base", "example.com/edges/iface.Pinger"},
		{"example.com/edges/iface.H4u", "example.com/edges/iface.I4u"},
		{"example.com/edges/iface.HE", "example.com/edges/iface.E4"},
	} {
		if !obs.listed[want] {
			t.Errorf("%s does not list %s", want[0], want[1])
		}
	}
}

// checkCallsOnTypeParameters asks types.Implements which fixture types a
// call on a type parameter can reach, and looks for an edge to each body.
func checkCallsOnTypeParameters(t *testing.T, w *wireRun, prog *implcheck.Program, concrete []types.Type) {
	t.Helper()
	const m = "example.com/edges/iface"
	stringer := prog.Source["fmt"].Pkg.Scope().Lookup("Stringer").Type().Underlying().(*types.Interface)
	errorI := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	num := prog.Source[m].Pkg.Scope().Lookup("Num").Type().Underlying().(*types.Interface)
	file := m + "/iface.go"
	for _, c := range []struct {
		caller probeKey
		method string
		in     *types.Interface
		want   int
	}{
		{probeKey{file, "Show[...]"}, "String", stringer, 4},
		{probeKey{file, "Show3[...]"}, "String", stringer, 4},
		{probeKey{file, "ShowErr[...]"}, "Error", errorI, 2},
		{probeKey{m + ".Box", "Show"}, "String", stringer, 4},
		{probeKey{file, "Show2[...]"}, "String", num, 1},
	} {
		found := 0
		for _, T := range concrete {
			n, ok := T.(*types.Named)
			if !ok || n.Obj().Pkg().Path() != m || !(types.Implements(T, c.in) || types.Implements(types.NewPointer(T), c.in)) {
				continue
			}
			if sel := types.NewMethodSet(types.NewPointer(T)).Lookup(nil, c.method); sel != nil {
				if f, ok := sel.Obj().(*types.Func); ok {
					if _, abstract := f.Type().(*types.Signature).Recv().Type().Underlying().(*types.Interface); abstract {
						continue
					}
				}
			}
			found++
			class := m + "." + n.Obj().Name()
			if !slices.ContainsFunc(w.edges[c.caller], func(e sentEdge) bool {
				return !e.virtual && e.class == class && e.method == c.method
			}) {
				t.Errorf("%v sends no edge to %s %s, which types.Implements says its type parameter can hold: %+v", c.caller, class, c.method, w.edges[c.caller])
			}
		}
		if found != c.want {
			t.Errorf("%v: types.Implements found %d fixture types, want %d", c.caller, found, c.want)
		}
	}
}
