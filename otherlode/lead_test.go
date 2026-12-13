package otherlode

import (
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/pbtest"
)

func refClass(name string, refs []string, probeRefs ...[]string) manifest.Class {
	c := class(name)
	c.References = refs
	for i, pr := range probeRefs {
		c.Probes = append(c.Probes, manifest.Probe{Method: "M" + string(rune('0'+i)), Descriptor: "func()", References: pr})
	}
	return c
}

func listingBuild() *debug.BuildInfo {
	return buildInfo("example.com/app", mod("example.com/lib", "v1.0.0"), mod("example.org/driver", "v2.0.0"), mod("example.net/unused", "v1.1.1"))
}

func listingRun(t *testing.T, sink *fakeSink, clock *int64, bi *debug.BuildInfo, pkgs ...*manifest.Package) *run {
	t.Helper()
	r, _ := testRun(t, sink, clock, pkgs...)
	r.setBuild(bi, []string{"example.com/app/a"}, "")
	return r
}

func externalNames(m pbtest.Msg) map[string]uint64 {
	out := map[string]uint64{}
	for _, e := range m.Msgs(12) {
		out[e.Str(1)] = e.Uint(2)
	}
	return out
}

func TestFirstManifestCarriesTheDependencyListing(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	c := refClass("example.com/app/a.T", []string{"example.org/driver", "example.com/app/a"}, []string{"example.com/lib/x", "example.com/lib"}, []string{"example.com/app/a/sub", "fmt"})
	r := listingRun(t, sink, &clock, listingBuild(), pkg("example.com/app/a", c))
	r.flush()
	got := sink.take()[0].msg
	if d := got.Msgs(10); len(d) != 3 || d[0].Msgs(2)[0].Str(2) != "example.com/lib" || d[2].Uint(1) != 3 {
		t.Fatalf("dependencies %v", d)
	}
	want := map[string]uint64{"example.org/driver": 2, "example.com/lib/x": 1, "example.com/lib": 1}
	if e := externalNames(got); len(e) != len(want) || e["example.org/driver"] != 2 || e["example.com/lib/x"] != 1 || e["example.com/lib"] != 1 {
		t.Fatalf("external classes %v, want %v", e, want)
	}
	if got.Uint(13) != 1 || got.Uint(15) != 1 {
		t.Fatalf("flags %v", got)
	}
	p := got.Msgs(3)
	if len(p) != 2 || !slices.Equal(p[0].Strs(17), []string{"example.com/lib/x", "example.com/lib"}) || !slices.Equal(p[1].Strs(17), []string{"example.com/app/a/sub", "fmt"}) {
		t.Fatalf("probes %v", p)
	}
	cr := got.Msgs(11)
	if len(cr) != 1 || cr[0].Uint(1) != 1 || !slices.Equal(cr[0].Strs(2), []string{"example.org/driver", "example.com/app/a"}) {
		t.Fatalf("class references %v", cr)
	}
}

func TestListingGoesOnlyOnTheFirstChunk(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, listingBuild(), pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib"})))
	r.flush()
	sink.take()
	r.classes = append(r.classes, &classState{id: 9, name: "a.Z", baseline: []uint64{}, firstSeen: []int64{}})
	r.flush()
	got := sink.take()[0].msg
	if got.Has(10) || got.Has(12) || got.Has(26) || got.Uint(13) != 1 || got.Uint(15) != 1 {
		t.Fatalf("later manifest %v", got)
	}
}

func TestSecondChunkOfTheFirstFlushSetsListedWithoutTheLists(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, listingBuild(), pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib"}), refClass("a.B", nil, []string{"example.com/lib"})))
	r.maxElements = 1 + r.classes[0].elements + r.leadElements
	r.flush()
	got := sink.take()
	if len(got) < 3 || got[0].path != manifestPath || got[1].path != manifestPath {
		t.Fatalf("sent %v", got)
	}
	if !got[0].msg.Has(10) || got[1].msg.Has(10) || got[1].msg.Uint(15) != 1 || got[1].msg.Uint(13) != 1 {
		t.Fatalf("chunks %v %v", got[0].msg, got[1].msg)
	}
}

func TestUnconfirmedFirstChunkSendsTheListingAgain(t *testing.T) {
	sink, clock := &fakeSink{fail: []error{outage}}, int64(1000)
	r := listingRun(t, sink, &clock, listingBuild(), pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib"})))
	r.flush()
	sink.take()
	clock = 2000
	r.flush()
	first := sink.take()[0].msg
	if len(first.Msgs(10)) != 3 || len(first.Msgs(12)) != 1 || first.Uint(15) != 1 {
		t.Fatalf("resent manifest %v", first)
	}
	clock = 3000
	r.flush()
	if got := sink.take(); got[0].msg.Has(10) {
		t.Fatalf("listing resent after it was confirmed: %v", got[0].msg)
	}
}

func TestRunWithNoClassStillSendsTheListing(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, listingBuild())
	r.flush()
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || len(got[0].msg.Msgs(10)) != 3 || got[0].msg.Uint(15) != 1 || got[0].msg.Uint(13) != 1 {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[1], 2, 0, false)
	r.flush()
	if got := sink.take(); len(got) != 1 || got[0].path != deltaPath {
		t.Fatalf("second flush %v", got)
	}
}

func TestRunWithNoDependencyStillSetsListed(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, buildInfo("example.com/app"))
	r.flush()
	got := sink.take()[0].msg
	if got.Has(10) || got.Uint(15) != 1 {
		t.Fatalf("manifest %v", got)
	}
}

func TestUnreadableBuildInfoNeverSetsListed(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, nil, pkg("example.com/app/a", refClass("a.A", []string{"example.com/lib"}, []string{"example.com/lib"})))
	r.flush()
	got := sink.take()[0].msg
	if got.Has(10) || got.Has(12) || got.Has(15) || got.Uint(13) != 1 {
		t.Fatalf("manifest %v", got)
	}
	if len(got.Msgs(11)) != 1 || len(got.Msgs(3)[0].Strs(17)) != 1 {
		t.Fatalf("references %v", got)
	}
	var warned []string
	r, _ = testRun(t, sink, &clock)
	r.warn = func(s string) { warned = append(warned, s) }
	r.setBuild(nil, []string{"example.com/app/a"}, "")
	if len(warned) != 1 || !strings.Contains(warned[0], "no build info") {
		t.Errorf("warned %q", warned)
	}
	r.flush()
	if got := sink.take(); len(got) != 1 || got[0].path != deltaPath {
		t.Fatalf("a run with no listing and no class sent %v", got)
	}
}

func TestClassReferencesNeedAClassThatGotAnId(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.maxElements = 8
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	big := refClass("a.Big", []string{"example.com/lib", "example.com/lib/b", "example.com/lib/c", "example.com/lib/d"}, []string{"example.com/lib"})
	pk := pkg("example.com/app/a", big, refClass("a.Small", []string{"example.com/lib"}), class("a.Plain", "M"))
	r.addPackage(pk, make([]uint64, pk.Counters), 5)
	if len(r.classes) != 2 || len(warned) != 1 {
		t.Fatalf("classes %d warned %q", len(r.classes), warned)
	}
	r.flush()
	got := sink.take()[0].msg
	cr := got.Msgs(11)
	if len(cr) != 1 || cr[0].Uint(1) != 1 {
		t.Fatalf("class references %v", cr)
	}
}

func TestFileReferencesGoOutAsNothingToProbe(t *testing.T) {
	skipped := manifest.Encode(&manifest.Package{Path: "example.com/app/c", Skip: "cgo package", FileReferences: []manifest.ClassReferences{{Class: "example.com/app/c/c.go", References: []string{"example.org/driver", "C"}}}})
	p := pkg("example.com/app/a", class("example.com/app/a.T", "M"))
	p.FileReferences = []manifest.ClassReferences{{Class: "example.com/app/a/doc.go", References: []string{"example.com/lib/z"}}}
	woven := manifest.Encode(p)
	counters := [2]uint64{}
	tbl := &linkedTable{format: tableFormat, entries: []tableEntry{
		{path: "example.com/app/c", manifest: &skipped},
		{path: "example.com/app/a", counters: ptrOf(&counters), manifest: &woven},
	}}
	sink := &fakeSink{}
	r := newRun(tbl, resource{runID: "r"}, sink.send, func() int64 { return 7 }, func(string) {}, listingBuild())
	r.flush()
	got := sink.take()[0].msg
	n := got.Msgs(26)
	if len(n) != 2 || n[0].Str(1) != "example.com/app/c/c.go" || !slices.Equal(n[0].Strs(2), []string{"example.org/driver", "C"}) ||
		n[1].Str(1) != "example.com/app/a/doc.go" || !slices.Equal(n[1].Strs(2), []string{"example.com/lib/z"}) {
		t.Fatalf("nothing to probe %v", n)
	}
	e := externalNames(got)
	if len(e) != 2 || e["example.org/driver"] != 2 || e["example.com/lib/z"] != 1 {
		t.Fatalf("external classes %v", e)
	}
	if len(got.Msgs(4)) != 1 || got.Uint(15) != 1 {
		t.Fatalf("manifest %v", got)
	}
}

func TestWeightCountsReferences(t *testing.T) {
	base := &classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindFile, probes: []manifest.Probe{{Method: "M", Descriptor: "func()"}}}
	b0, e0 := weight(base)
	withProbe := &classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindFile, probes: []manifest.Probe{{Method: "M", Descriptor: "func()", References: []string{"example.com/a", "example.com/b"}}}}
	b1, e1 := weight(withProbe)
	if e1 != e0+2 || b1 <= b0 {
		t.Errorf("probe references: elements %d, want %d; bytes %d over %d", e1, e0+2, b1, b0)
	}
	withClass := &classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindFile, references: []string{"example.com/a", "example.com/b", "example.com/c"}, probes: base.probes}
	b2, e2 := weight(withClass)
	if e2 != e0+1+3 || b2 <= b0 {
		t.Errorf("class references: elements %d, want %d; bytes %d over %d", e2, e0+4, b2, b0)
	}
	m := probeManifest{classes: []classLocation{withClass.location()}, probes: locations(withClass), classRefs: []classRefs{withClass.classReferences()}}
	if b2 != len(m.marshal())-len((&probeManifest{}).marshal()) {
		t.Errorf("bytes %d, manifest adds %d", b2, len(m.marshal())-len((&probeManifest{}).marshal()))
	}
}

func TestListingCountsTowardTheLimits(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r := listingRun(t, sink, &clock, listingBuild(), pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib", "example.org/driver"})))
	if want := 3*2 + 2; r.leadElements != want {
		t.Errorf("lead elements %d, want %d", r.leadElements, want)
	}
	r.flush()
	size := sink.take()[0].size
	if size > r.maxBytes {
		t.Fatalf("size %d", size)
	}
	if got := r.baseBytes(false, true) + r.classes[0].bytes; got < size || got > size+40 {
		t.Errorf("estimate %d, sent %d", got, size)
	}
	r2 := listingRun(t, &fakeSink{}, &clock, listingBuild(), pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib"}), refClass("a.B", nil, []string{"example.com/lib"})))
	r2.maxElements = 1 + r2.leadElements + r2.classes[0].elements
	chunks := r2.manifestChunks()
	if len(chunks) != 2 || len(chunks[0].classes) != 1 || !chunks[0].deps || chunks[1].deps {
		t.Fatalf("chunks %+v", chunks)
	}
	r2.maxElements--
	chunks = r2.manifestChunks()
	if len(chunks) != 2 || len(chunks[0].classes) != 0 || !chunks[0].deps || len(chunks[1].classes) != 2 {
		t.Fatalf("a first chunk with no room for a class: %+v", chunks)
	}
}

func TestListingTooLargeForOneManifestIsTrimmedAndWarned(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/app/a", refClass("a.A", nil, []string{"example.com/lib", "example.org/driver"})))
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	r.maxElements = 1 + 3*2 + 1
	r.setBuild(listingBuild(), []string{"example.com/app/a"}, "")
	if len(r.deps) != 3 || len(r.externals) != 1 || len(warned) != 1 || r.listed {
		t.Fatalf("deps %d externals %d warned %q listed %v", len(r.deps), len(r.externals), warned, r.listed)
	}
	if !strings.Contains(warned[0], "left out") {
		t.Errorf("warning %q", warned[0])
	}
	r.flush()
	got := sink.take()[0].msg
	if len(got.Msgs(10)) != 3 || len(got.Msgs(12)) != 1 || got.Has(15) {
		t.Fatalf("manifest %v", got)
	}
}

func TestTrimmingKeepsTheMappingsOfKeptDependencies(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/app/a", refClass("a.A", nil, []string{"a.org/x", "b.org/y"})))
	r.warn = func(string) {}
	r.maxElements = 1 + 2 + 1
	r.setBuild(buildInfo("example.com/app", mod("b.org/y", "v1.0.0"), mod("a.org/x", "v1.0.0")), []string{"example.com/app/a"}, "")
	if len(r.deps) != 1 || r.deps[0].module != "b.org/y" || len(r.externals) != 1 || r.externals[0].name != "b.org/y" || r.listed {
		t.Fatalf("deps %v externals %v listed %v", r.deps, r.externals, r.listed)
	}
}
