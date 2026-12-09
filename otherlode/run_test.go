package otherlode

import (
	"errors"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/pbtest"
)

type sent struct {
	path string
	msg  pbtest.Msg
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
		f.sent = append(f.sent, sent{path, pbtest.MustParse(body)})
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
		warn: func(string) {}, maxProbes: maxProbesPerManifest, maxDeltas: maxDeltasPerBatch}
	var all [][]uint64
	for _, p := range pkgs {
		c := make([]uint64, p.Counters)
		all = append(all, c)
		r.addPackage(p, c)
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
	c := manifest.Class{Name: name, SourceFile: "f.go"}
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
	runState(t, got[0], 2, 0, false)
	r.flush()
	got = sink.take()
	if len(got) != 2 || got[0].path != manifestPath || len(got[1].msg.Msgs(2)) != 1 {
		t.Fatalf("sent %v", got)
	}
}

func TestManifestOutageMarksPending(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := testRun(t, sink, &clock, pkg("example.com/a", class("example.com/a.T", "M")))
	sink.fail = []error{outage}
	r.flush()
	if got := sink.take(); len(got) != 0 || r.manifestPendingSince != 1000 {
		t.Fatalf("sent %v pending %d", got, r.manifestPendingSince)
	}
	clock = 2000
	r.flush()
	got := sink.take()
	runState(t, got[0], 2, 1000, false)
	if r.manifestPendingSince != 0 {
		t.Fatal("manifest pending not cleared")
	}
	last := got[len(got)-1]
	runState(t, last, int64(len(got)+1), 0, true)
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
	r := newRun(tbl, resource{}, sink.send, func() int64 { return 7 }, func(string) {})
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
