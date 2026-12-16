package otherlode

import (
	"slices"
	"strings"
	"testing"
	"unsafe"
)

type fakeRawSeam struct {
	rawSeam
	counts  [16]uint64
	records []rawRecord
	state   int
	detail  string
}

func newFakeRawSeam() *fakeRawSeam {
	f := &fakeRawSeam{}
	f.version, f.size, f.hits = rawSeamVersion, len(f.counts), unsafe.Pointer(&f.counts)
	f.read = func(from int) ([]rawRecord, int, string) { return slices.Clone(f.records[from:]), f.state, f.detail }
	return f
}

func rawRec(slot int, pattern, verb, route string) rawRecord {
	return rawRecord{slot: slot, verb: verb, route: route, pattern: pattern}
}

func chi5Run(t *testing.T, c *fakeRawSeam, e5 *fakeSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, nil, sink, clock, func(tbl *linkedTable) {
		if c != nil {
			tbl.chi5 = unsafe.Pointer(&c.rawSeam)
		}
		if e5 != nil {
			tbl.echo5 = unsafe.Pointer(&e5.httpSeam)
		}
	})
}

func TestChi5RoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	c, e5 := newFakeRawSeam(), newFakeSeam()
	c.records = []rawRecord{rawRec(2, "GET /a/{id:[0-9]+}", "GET", "/a/{id}")}
	e5.records = []httpRecord{record(2, "GET /a/:id", "GET", "/a/{id}")}
	c.counts[2], e5.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, e5, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	if len(eps) != 2 {
		t.Fatalf("endpoints %v", eps)
	}
	chi := eps[chi5IDBase+2]
	if chi5ModuleName != "chi-5" || chi5IDBase != 32768 || chi.Str(5) != "chi-5" || chi.Str(3) != "/a/{id}" || chi.Str(4) != "GET /a/{id:[0-9]+}" || eps[echo5IDBase+2].Str(5) != "echo-5" {
		t.Fatalf("endpoints %v", eps)
	}
	if chi.Has(7) || chi.Has(11) {
		t.Errorf("a record with no handler words names %v", chi)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[chi5IDBase+2] != 5 || hits[echo5IDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestAChi5RecordNamesTheHandlerFromItsWords(t *testing.T) {
	c := newFakeRawSeam()
	r := rawRec(2, "GET /a", "GET", "/a")
	r.pc, r.typ = otherlodeWords(rawVal{})
	c.records = []rawRecord{r}
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	chi := endpointsOf(sink.take()[0])[chi5IDBase+2]
	if chi.Str(7) != "go.otherlode.dev/go/otherlode.rawVal" || chi.Has(11) {
		t.Fatalf("location %v", chi)
	}
}

func TestChi5ThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, &fakeRawSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-5" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestChi5StampReasonIsSentAsItIs(t *testing.T) {
	c := newFakeRawSeam()
	c.reason = "the body of Mux.routeHTTP in chi does not match"
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 5 || d[0].Str(2) != c.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAChi5HitOnSlotZeroFailsTheModule(t *testing.T) {
	c := newFakeRawSeam()
	c.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	c.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-5" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAChi5HitOnSlotZeroAfterTheSlotsRanOutIsTooManyRoutes(t *testing.T) {
	c := newFakeRawSeam()
	c.state, c.detail = seamFull, "GET /one-too-many"
	c.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 8 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAFailedChi5WalkKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	c := newFakeRawSeam()
	c.state, c.detail = seamFailed, "boom"
	c.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || d[0].Str(2) != "registering a route in chi failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestAChi5DoubleMountIsRoutesNotCountedAndNamesThePattern(t *testing.T) {
	c := newFakeRawSeam()
	c.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	c.state, c.detail = seamDoubleMount, "/b/*"
	c.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-5" || d[0].Uint(4) != disabledRoutesNotCount || !strings.Contains(d[0].Str(2), "/b/*") {
		t.Fatalf("disabled %v", d)
	}
}

func TestChi5SwitchesOffOnItsOwn(t *testing.T) {
	c, e5 := newFakeRawSeam(), newFakeSeam()
	c.reason = "chi unmatched"
	e5.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e5.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, e5, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "chi-5" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("echo-5 did not count: %d deltas", n)
	}
}

func TestChi5SeamOfAnotherVersionIsAdviceFailed(t *testing.T) {
	c := newFakeRawSeam()
	c.version = 2
	sink, clock := &fakeSink{}, int64(1000)
	chi5Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-5" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}
