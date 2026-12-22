package otherlode

import (
	"errors"
	"slices"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/pbtest"
)

type sent struct {
	path string
	msg  pbtest.Msg
	size int
}

type fakeSink struct {
	sent []sent
	fail []error
}

func (f *fakeSink) send(path string, body []byte) error {
	var err error
	if len(f.fail) > 0 {
		err, f.fail = f.fail[0], f.fail[1:]
	}
	if err == nil {
		f.sent = append(f.sent, sent{path, pbtest.MustParse(body), len(body)})
	}
	return err
}

func (f *fakeSink) take() []sent {
	s := f.sent
	f.sent = nil
	return s
}

var outage = &sendError{msg: "503"}
var refusal = &sendError{msg: "400", refused: true}

func testRun(t *testing.T, sink *fakeSink, clock *int64, pkgs ...*manifest.Package) (*run, [][]uint64) {
	t.Helper()
	r := &run{res: resource{serviceName: "svc", runID: "run-1", flushIntervalSecs: 60}, send: sink.send, now: func() int64 { return *clock },
		warn: func(string) {}, maxProbes: maxProbesPerManifest, maxDeltas: maxDeltasPerBatch, maxElements: maxManifestElements, maxBytes: maxManifestBytes}
	var all [][]uint64
	for _, p := range pkgs {
		c := make([]uint64, p.Counters)
		all = append(all, c)
		r.addPackage(p, c, *clock)
	}
	return r, all
}

func pkg(path string, classes ...manifest.Class) *manifest.Package {
	p := &manifest.Package{Path: path}
	for ci := range classes {
		for pi := range classes[ci].Probes {
			classes[ci].Probes[pi].Counter = p.Counters
			p.Counters++
		}
	}
	p.Classes = classes
	return p
}

func class(name string, methods ...string) manifest.Class {
	c := manifest.Class{Name: name, SourceFile: "f.go", Kind: manifest.KindType}
	for _, m := range methods {
		c.Probes = append(c.Probes, manifest.Probe{Method: m, Descriptor: "func()"})
	}
	return c
}

func runState(t *testing.T, s sent, seq, pending int64, confirmed bool) {
	t.Helper()
	res := s.msg.Msg(1)
	seqField, pendingField := 6, 7
	if s.path == manifestPath {
		res = s.msg.Msg(14)
		seqField, pendingField = 17, 18
		if s.msg.Uint(21) != 1 || s.msg.Has(20) || s.msg.Has(24) {
			t.Errorf("manifest run state: watched %d unplaced %v starting %v", s.msg.Uint(21), s.msg.Has(20), s.msg.Has(24))
		}
	} else if s.msg.Has(9) || s.msg.Has(4) {
		t.Errorf("delta batch starting or final_flush set")
	}
	if got := s.msg.Int(seqField); got != seq {
		t.Errorf("%s sequence %d, want %d", s.path, got, seq)
	}
	if got := s.msg.Int(pendingField); got != pending {
		t.Errorf("%s counts_pending_since %d, want %d", s.path, got, pending)
	}
	if got := res.Uint(11) == 1; got != confirmed {
		t.Errorf("%s manifest_confirmed %v, want %v", s.path, got, confirmed)
	}
	if res.Has(7) || res.Uint(10) != 60 || res.Str(5) != "run-1" {
		t.Errorf("resource %v", res)
	}
}

func TestFirstFlushSendsManifestThenCounts(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M", "N"), class("example.com/a/f.go", "F")))
	counters[0][0], counters[0][2] = 3, 1
	r.flush()
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || got[1].path != deltaPath {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[0], 1, 0, false)
	runState(t, got[1], 2, 0, true)
	probes := got[0].msg.Msgs(3)
	if len(probes) != 3 || probes[1].Str(4) != "example.com/a.T" || probes[1].Str(5) != "N" || probes[1].Uint(2) != 1 || probes[2].Uint(1) != 2 {
		t.Fatalf("probes %v", probes)
	}
	if got[1].msg.Uint(8) != 1 {
		t.Fatal("flush_complete not set")
	}
	d := got[1].msg.Msgs(2)
	if len(d) != 2 || d[0].Uint(1) != 1 || d[0].Has(2) || d[0].Int(5) != 3 || d[0].Int(4) != 1000 || d[1].Uint(1) != 2 || d[1].Int(5) != 1 {
		t.Fatalf("deltas %v", d)
	}
}

func TestQuietFlushSendsHeartbeat(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	counters[0][0] = 1
	r.flush()
	sink.take()
	clock = 2000
	r.flush()
	got := sink.take()
	if len(got) != 1 || got[0].path != deltaPath || len(got[0].msg.Msgs(2)) != 0 || got[0].msg.Uint(8) != 1 {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[0], 3, 0, true)
	counters[0][0] = 5
	clock = 3000
	r.flush()
	got = sink.take()
	d := got[0].msg.Msgs(2)
	if len(d) != 1 || d[0].Int(5) != 5 || d[0].Int(4) != 1000 {
		t.Fatalf("deltas %v", d)
	}
}

func TestFailedDeltaMarksCountsPending(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	counters[0][0] = 1
	sink.fail = []error{nil, outage}
	r.flush()
	if got := sink.take(); len(got) != 1 || r.hitsPendingSince != 1000 {
		t.Fatalf("sent %v pending %d", got, r.hitsPendingSince)
	}
	clock = 2000
	r.flush()
	got := sink.take()
	if len(got) != 3 {
		t.Fatalf("sent %d payloads", len(got))
	}
	runState(t, got[0], 3, 1000, true)
	runState(t, got[1], 4, 1000, true)
	runState(t, got[2], 5, 0, true)
	if len(got[0].msg.Msgs(2)) != 0 || got[0].msg.Has(8) {
		t.Fatalf("first payload is not a plain heartbeat: %v", got[0].msg)
	}
	if d := got[1].msg.Msgs(2); len(d) != 1 || d[0].Int(4) != 1000 || got[1].msg.Has(8) {
		t.Fatalf("resent deltas %v", got[1].msg)
	}
	if len(got[2].msg.Msgs(2)) != 0 || got[2].msg.Uint(8) != 1 {
		t.Fatalf("closing heartbeat %v", got[2].msg)
	}
}

func TestRefusedManifestHoldsCountsBack(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	counters[0][0] = 1
	sink.fail = []error{refusal}
	r.flush()
	got := sink.take()
	if len(got) != 1 || got[0].path != deltaPath || len(got[0].msg.Msgs(2)) != 0 || got[0].msg.Has(8) {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[0], 2, 1000, false)
	clock = 2000
	r.flush()
	got = sink.take()
	if len(got) != 3 || got[0].path != manifestPath || len(got[1].msg.Msgs(2)) != 0 || len(got[2].msg.Msgs(2)) != 1 || got[2].msg.Uint(8) != 1 {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[0], 3, 1000, false)
	runState(t, got[1], 4, 0, true)
	runState(t, got[2], 5, 0, true)
}

func TestRefusedChunkStopsLaterChunks(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("a.A", "1", "2"), class("a.B", "1", "2")))
	r.maxProbes = 2
	sink.fail = []error{refusal}
	r.flush()
	for _, s := range sink.take() {
		if s.path == manifestPath {
			t.Fatalf("a later chunk was sent after a refusal: %v", s.msg)
		}
		runState(t, s, 2, 1000, false)
	}
}

func TestManifestOutageStillSendsDeltas(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("a.A", "1")))
	counters[0][0] = 1
	r.flush()
	sink.take()
	r.classes = append(r.classes, &classState{id: 9, name: "a.Z", baseline: []uint64{}, firstSeen: []int64{}})
	counters[0][0] = 2
	sink.fail = []error{outage}
	clock = 2000
	r.flush()
	got := sink.take()
	if len(got) != 1 || got[0].path != deltaPath || got[0].msg.Msgs(2)[0].Int(5) != 2 {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[0], 4, 2000, true)
}

func TestOversizeClassIsSkipped(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.maxElements = 3
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	r.addPackage(pkg("example.com/a", class("a.Big", "1", "2"), class("a.Small")), nil, 5)
	if len(r.classes) != 1 || r.classes[0].name != "a.Small" || len(r.skipped) != 1 || r.skipped[0].reason != oversizeReason || len(warned) != 1 {
		t.Fatalf("classes %v skipped %v warned %q", r.classes, r.skipped, warned)
	}
	r.maxElements, r.maxBytes = maxManifestElements, 10
	r.addPackage(pkg("example.com/b", class("b.Wide", "1")), nil, 5)
	if len(r.skipped) != 2 || r.skipped[1].className != "b.Wide" {
		t.Fatalf("skipped %v", r.skipped)
	}
}

func TestPanicMarksCountsPending(t *testing.T) {
	r := &run{send: func(string, []byte) error { panic("boom") }, now: func() int64 { return 42 }, warn: func(string) {}, maxDeltas: 1}
	r.safeFlush()
	if r.hitsPendingSince != 42 || r.manifestPendingSince != 42 {
		t.Fatalf("pending %d %d", r.hitsPendingSince, r.manifestPendingSince)
	}
}

func TestManifestOutageMarksPending(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	sink.fail = []error{outage}
	r.flush()
	got := sink.take()
	if len(got) != 1 || got[0].path != deltaPath || r.manifestPendingSince != 1000 {
		t.Fatalf("sent %v pending %d", got, r.manifestPendingSince)
	}
	runState(t, got[0], 2, 1000, false)
	clock = 2000
	r.flush()
	got = sink.take()
	runState(t, got[0], 3, 1000, false)
	if r.manifestPendingSince != 0 {
		t.Fatal("manifest pending not cleared")
	}
	last := got[len(got)-1]
	runState(t, last, int64(len(got)+2), 0, true)
}

func TestManifestChunksNeverSplitAClass(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("a.A", "1", "2"), class("a.B", "1", "2"), class("a.C", "1", "2", "3", "4", "5")))
	r.maxProbes = 4
	r.flush()
	got := sink.take()
	var sizes []int
	for _, s := range got {
		if s.path == manifestPath {
			sizes = append(sizes, len(s.msg.Msgs(3)))
		}
	}
	if len(sizes) != 2 || sizes[0] != 4 || sizes[1] != 5 {
		t.Fatalf("chunk sizes %v", sizes)
	}
	runState(t, got[0], 1, 0, false)
	runState(t, got[1], 2, 0, true)
}

func TestSkippedClassesSentOnce(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("a.A", "1")))
	r.skipped = []skippedClass{{className: "example.com/c", reason: "cgo package", skippedAt: 900}}
	r.flush()
	got := sink.take()
	if s := got[0].msg.Msgs(4); len(s) != 1 || s[0].Str(1) != "example.com/c" {
		t.Fatalf("skipped %v", s)
	}
	r.classes = append(r.classes, &classState{id: 9, name: "a.Z", baseline: []uint64{}, firstSeen: []int64{}})
	r.flush()
	got = sink.take()
	if got[0].path != manifestPath || got[0].msg.Has(4) {
		t.Fatalf("skipped resent: %v", got[0].msg)
	}
}

func TestOnlySkippedPackagesNeverConfirmManifest(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.skipped = []skippedClass{{className: "example.com/c", reason: "package was not woven"}}
	r.flush()
	got := sink.take()
	if len(got) != 2 {
		t.Fatalf("sent %v", got)
	}
	runState(t, got[1], 2, 0, false)
}

func TestNewRunReadsTable(t *testing.T) {
	counters := [2]uint64{4, 0}
	m := manifest.Encode(pkg("example.com/a", class("example.com/a.T", "M", "N")))
	empty, cgo := "", manifest.Encode(&manifest.Package{Path: "example.com/c", Skip: "cgo package"})
	bad := "\x09"
	tbl := &linkedTable{format: tableFormat, entries: []tableEntry{
		{path: "example.com/a", counters: ptrOf(&counters), manifest: &m},
		{path: "example.com/b", manifest: &empty},
		{path: "example.com/c", manifest: &cgo},
		{path: "example.com/d", manifest: &bad},
	}}
	sink := &fakeSink{}
	r := newRun(tbl, resource{}, sink.send, func() int64 { return 7 }, func(string) {}, nil)
	if len(r.classes) != 1 || readCounter(r.classes[0].counters, r.classes[0].probes[0].Counter) != 4 {
		t.Fatalf("classes %+v", r.classes)
	}
	want := []string{"example.com/b package was not woven", "example.com/c cgo package"}
	for i, w := range want {
		if got := r.skipped[i].className + " " + r.skipped[i].reason; got != w {
			t.Errorf("skipped %d: %q", i, got)
		}
	}
	if len(r.skipped) != 3 || r.skipped[2].className != "example.com/d" {
		t.Fatalf("skipped %+v", r.skipped)
	}
}

func TestPanicInFlushIsContained(t *testing.T) {
	var warned []string
	r := &run{send: func(string, []byte) error { panic(errors.New("boom")) }, now: func() int64 { return 1 }, warn: func(s string) { warned = append(warned, s) }, maxDeltas: 1}
	r.safeFlush()
	if len(warned) != 1 {
		t.Fatalf("warned %q", warned)
	}
}

func ptrOf(a *[2]uint64) unsafe.Pointer { return unsafe.Pointer(a) }

func TestSizeCheckMatchesWhatIsSent(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("a.T", "M", "N")))
	r.flush()
	size := sink.take()[0].size
	for _, c := range []struct {
		max  int
		kept bool
	}{{size - 1, false}, {size + 32, true}} {
		r, _ := testRun(t, &fakeSink{}, &clock)
		r.maxBytes = c.max
		r.addPackage(pkg("example.com/a", class("a.T", "M", "N")), nil, 5)
		if (len(r.classes) == 1) != c.kept {
			t.Errorf("max %d (sent %d): classes %d", c.max, size, len(r.classes))
		}
	}
}

func TestChunksCutByBytes(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	one, _ := testRun(t, &fakeSink{}, &clock, pkg("example.com/a", class("a.A", "M")))
	r.maxBytes = one.baseBytes(false, false) + one.classes[0].bytes + 10
	r.addPackage(pkg("example.com/a", class("a.A", "M"), class("a.B", "M")), make([]uint64, 2), 5)
	if len(r.classes) != 2 {
		t.Fatalf("classes %d", len(r.classes))
	}
	if n := len(r.manifestChunks()); n != 2 {
		t.Fatalf("chunks %d", n)
	}
}

func TestWeightCountsTheClassKind(t *testing.T) {
	for _, k := range []manifest.Kind{manifest.KindType, manifest.KindFile} {
		c := &classState{id: 1, name: "a.T", source: "f.go", kind: k, probes: []manifest.Probe{{Method: "M", Descriptor: "func()"}}}
		m := probeManifest{classes: []classLocation{{classID: 1, sourceFile: "f.go", goKind: uint64(k)}}, probes: locations(c)}
		if got, _ := weight(c); got != len(m.marshal())-len((&probeManifest{}).marshal()) {
			t.Errorf("kind %d: weight %d, manifest adds %d", k, got, len(m.marshal())-len((&probeManifest{}).marshal()))
		}
	}
}

func branchClass() manifest.Class {
	return manifest.Class{Name: "a.T", SourceFile: "f.go", Kind: manifest.KindType, Probes: []manifest.Probe{
		{Method: "M", Descriptor: "func()", Line: 3, Sites: []manifest.Site{
			{Index: 0, Line: 4, Key: "s0", Guard: -1, Outcomes: []manifest.Outcome{{Branch: 0, Role: manifest.RoleFallThrough, Key: "b0"}, {Branch: 1, Role: manifest.RoleTaken}}},
			{Index: 1, Line: 8, Guard: 0, Outcomes: []manifest.Outcome{{Branch: 2, Role: manifest.RoleLoopBody}}},
		}},
		{Method: "N", Descriptor: "func()", Line: 12},
		{Method: "O", Descriptor: "func()", Line: 15, Sites: []manifest.Site{
			{Index: 2, Line: 16, Guard: -1, Outcomes: []manifest.Outcome{{Branch: 3, Role: manifest.RoleCase}, {Branch: 4, Role: manifest.RoleDefault}}},
		}},
	}}
}

func branchPkg() *manifest.Package {
	p := &manifest.Package{Path: "example.com/a"}
	p.Classes = []manifest.Class{branchClass()}
	numberCounters(p)
	return p
}

func numberCounters(p *manifest.Package) {
	for ci := range p.Classes {
		c := &p.Classes[ci]
		for i := range c.Probes {
			c.Probes[i].Counter = p.Counters
			p.Counters++
		}
		for i := range c.Probes {
			for j := range c.Probes[i].Sites {
				outs := c.Probes[i].Sites[j].Outcomes
				for k := len(outs) - 1; k >= 0; k-- {
					outs[k].Counter = p.Counters
					p.Counters++
				}
			}
		}
	}
}

func TestBranchProbesFollowMethodProbes(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, branchPkg())
	r.flush()
	probes := sink.take()[0].msg.Msgs(3)
	if len(probes) != 8 {
		t.Fatalf("probes %d", len(probes))
	}
	for i, p := range probes {
		if p.Uint(2) != uint64(i) && i != 0 {
			t.Errorf("probe %d has index %d", i, p.Uint(2))
		}
		wantKind := uint64(1)
		if i >= 3 {
			wantKind = 2
		}
		if p.Uint(3) != wantKind || p.Uint(1) != 1 || p.Str(4) != "a.T" {
			t.Errorf("probe %d %v", i, p)
		}
	}
	wantMethod := []string{"M", "M", "M", "M", "M", "O", "O"}
	wantLine := []uint64{4, 4, 8, 16, 16}
	wantSite := []uint64{0, 0, 1, 2, 2}
	for i, p := range probes[3:] {
		if p.Str(5) != wantMethod[i+2] || p.Uint(7) != wantLine[i] || p.Uint(8) != uint64(i) || p.Uint(21) != wantSite[i] || p.Str(6) != "func()" {
			t.Errorf("branch probe %d %v", i, p)
		}
	}
	if probes[3].Str(18) != "b0" || probes[4].Has(18) {
		t.Errorf("branch keys %v %v", probes[3], probes[4])
	}
	if n := len(probes[0].Msgs(20)); n != 2 || len(probes[1].Msgs(20)) != 0 || len(probes[2].Msgs(20)) != 1 {
		t.Errorf("sites %d", n)
	}
	if s := probes[0].Msgs(20)[0]; s.Str(2) != "s0" || s.Has(5) || !probes[0].Msgs(20)[1].Has(5) {
		t.Errorf("site %v", s)
	}
}

func TestBranchDeltasCarryTheirKind(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, branchPkg())
	counters[0][1], counters[0][4], counters[0][5], counters[0][6] = 2, 3, 5, 1
	r.flush()
	got := sink.take()
	d := got[1].msg.Msgs(2)
	if len(d) != 4 {
		t.Fatalf("deltas %v", d)
	}
	want := [][3]uint64{{1, 1, 2}, {3, 2, 3}, {5, 2, 5}, {7, 2, 1}}
	for i, w := range want {
		if d[i].Uint(2) != w[0] || d[i].Uint(3) != w[1] || d[i].Uint(5) != w[2] || d[i].Int(4) != 1000 {
			t.Errorf("delta %d %v", i, d[i])
		}
	}
	counters[0][5] = 6
	clock = 2000
	r.flush()
	d = sink.take()[0].msg.Msgs(2)
	if len(d) != 1 || d[0].Uint(2) != 5 || d[0].Uint(3) != 2 || d[0].Int(5) != 6 || d[0].Int(4) != 1000 {
		t.Fatalf("second flush %v", d)
	}
}

func TestChunkLimitCountsBranchProbes(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.maxProbes = 10
	p := &manifest.Package{Path: "example.com/a", Classes: []manifest.Class{branchClass(), branchClass()}}
	p.Classes[1].Name = "a.U"
	numberCounters(p)
	r.addPackage(p, make([]uint64, p.Counters), 5)
	if n := len(r.manifestChunks()); n != 2 {
		t.Fatalf("chunks %d", n)
	}
}

func TestWeightCountsBranchSites(t *testing.T) {
	plain := &classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindType, probes: []manifest.Probe{{Method: "M", Descriptor: "func()"}}}
	pb, pe := weight(plain)
	rich := []manifest.Probe{{Method: "M", Descriptor: "func(int, int)", ParamNames: []string{"a", "b"}, Sites: []manifest.Site{{
		Index: 0, Line: 4, Key: "k", Guard: -1,
		Condition: []manifest.Part{{Kind: manifest.PartCode, Text: "a == "}, {Kind: manifest.PartStringLiteral, Text: "x"}},
		Outcomes: []manifest.Outcome{
			{Branch: 0, Role: manifest.RoleCase, Label: []manifest.Part{{Kind: manifest.PartCode, Text: "case "}, {Kind: manifest.PartStringLiteral, Text: "y"}},
				Guarded: []manifest.LineRange{{File: "f.go", First: 5, Last: 6}, {File: "f.go", First: 8, Last: 8}},
				Partly:  []manifest.LineRange{{File: "f.go", First: 7, Last: 7}}},
			{Branch: 1, Role: manifest.RoleDefault},
		},
	}}}}
	for _, c := range []struct {
		name     string
		probes   []manifest.Probe
		elements int
	}{
		{"plain sites", branchClass().Probes, 1 + 3 + 5 + 3 + 5},
		{"described site", rich, 1 + 1 + 2 + 1 + 2 + 2 + 2 + 2 + 2 + 1},
	} {
		cs := &classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindType, probes: c.probes}
		bytes, elements := weight(cs)
		m := probeManifest{classes: []classLocation{cs.location()}, probes: locations(cs)}
		if bytes != len(m.marshal())-len((&probeManifest{}).marshal()) {
			t.Errorf("%s: weight %d, manifest adds %d", c.name, bytes, len(m.marshal())-len((&probeManifest{}).marshal()))
		}
		if elements != c.elements || bytes <= pb || elements <= pe {
			t.Errorf("%s: %d bytes and %d elements, want %d elements over %d bytes and %d elements", c.name, bytes, elements, c.elements, pb, pe)
		}
	}
}

func TestClassWithManySitesIsSkipped(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock)
	r.maxElements = 20
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	probe := manifest.Probe{Method: "M", Descriptor: "func()"}
	for i := 0; i < 5; i++ {
		probe.Sites = append(probe.Sites, manifest.Site{Index: i, Line: i + 1, Guard: -1, Outcomes: []manifest.Outcome{
			{Branch: 2 * i, Role: manifest.RoleFallThrough, Counter: 2*i + 1}, {Branch: 2*i + 1, Role: manifest.RoleTaken, Counter: 2*i + 2}}})
	}
	r.addPackage(&manifest.Package{Counters: 11, Classes: []manifest.Class{{Name: "a.Wide", SourceFile: "f.go", Kind: manifest.KindType, Probes: []manifest.Probe{probe}}}}, make([]uint64, 11), 5)
	if len(r.classes) != 0 || len(r.skipped) != 1 || r.skipped[0].reason != oversizeReason || len(warned) != 1 {
		t.Fatalf("classes %d skipped %v warned %q", len(r.classes), r.skipped, warned)
	}
}

func TestLocationCarriesThePackagesInManifestOrder(t *testing.T) {
	c := class("a.T", "M")
	c.Packages = []manifest.GoPackage{{Path: "example.com/a", Name: "a"}, {Path: "math/rand/v2", Name: "rand"}}
	clock := int64(1000)
	r, _ := testRun(t, &fakeSink{}, &clock, pkg("example.com/a", c))
	cs := r.classes[0]
	if !slices.Equal(cs.location().packages, c.Packages) {
		t.Fatalf("packages %v", cs.location().packages)
	}
	m := probeManifest{classes: []classLocation{cs.location()}, probes: locations(cs)}
	if got, _ := weight(cs); got != len(m.marshal())-len((&probeManifest{}).marshal()) {
		t.Errorf("weight %d, manifest adds %d", got, len(m.marshal())-len((&probeManifest{}).marshal()))
	}
	without, withoutElements := weight(&classState{id: 1, name: "a.T", source: "f.go", kind: manifest.KindType, probes: c.Probes})
	if without >= cs.bytes {
		t.Errorf("weight %d does not count the packages over %d", cs.bytes, without)
	}
	if _, elements := weight(cs); elements != withoutElements+2 {
		t.Errorf("elements %d, want %d plus one for each package", elements, withoutElements)
	}
}

func TestARefusedDeltaIsSentAgain(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	counters[0][0] = 1
	sink.fail = []error{nil, refusal}
	r.flush()
	sink.take()
	if r.hitsPendingSince != 1000 {
		t.Fatalf("pending since %d", r.hitsPendingSince)
	}
	clock = 2000
	r.flush()
	got := sink.take()
	if len(got) != 3 {
		t.Fatalf("sent %d payloads", len(got))
	}
	runState(t, got[0], 4, 1000, true)
	runState(t, got[1], 5, 1000, true)
	runState(t, got[2], 6, 0, true)
	if d := got[1].msg.Msgs(2); len(d) != 1 || d[0].Int(5) != 1 || d[0].Int(4) != 1000 {
		t.Fatalf("resent deltas %v", got[1].msg)
	}
}

func TestOneManifestIsLimitedToWhatTheReceiversTake(t *testing.T) {
	r := newRun(&linkedTable{format: tableFormat}, resource{}, (&fakeSink{}).send, func() int64 { return 1 }, func(string) {}, nil)
	if r.maxElements != 100_000 || r.maxBytes != 16<<20 {
		t.Fatalf("a manifest holds %d elements and %d bytes", r.maxElements, r.maxBytes)
	}
}
