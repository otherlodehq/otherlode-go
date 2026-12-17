package otherlode

import (
	"testing"
	"unsafe"
)

func chi1Run(t *testing.T, old, current *fakeRawSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, nil, sink, clock, func(tbl *linkedTable) {
		if old != nil {
			tbl.chi1 = unsafe.Pointer(&old.rawSeam)
		}
		if current != nil {
			tbl.chi5 = unsafe.Pointer(&current.rawSeam)
		}
	})
}

func TestChi1RoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	old, current := newFakeRawSeam(), newFakeRawSeam()
	old.records = []rawRecord{rawRec(2, "GET /a/{id:[0-9]+}", "GET", "/a/{id}")}
	current.records = []rawRecord{rawRec(2, "GET /a/{id}", "GET", "/a/{id}")}
	old.counts[2], current.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, old, current, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	if len(eps) != 2 {
		t.Fatalf("endpoints %v", eps)
	}
	o, c := eps[chi1IDBase+2], eps[chi5IDBase+2]
	if chi1ModuleName != "chi-1" || chi1IDBase != 49152 || o.Str(5) != "chi-1" || o.Str(3) != "/a/{id}" || o.Str(4) != "GET /a/{id:[0-9]+}" || c.Str(5) != "chi-5" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[chi1IDBase+2] != 5 || hits[chi5IDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestAChi1RecordNamesTheHandlerFromItsWords(t *testing.T) {
	c := newFakeRawSeam()
	r := rawRec(2, "GET /a", "GET", "/a")
	r.pc, r.typ = otherlodeWords(rawVal{})
	c.records = []rawRecord{r}
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, c, nil, sink, &clock).flush()
	chi := endpointsOf(sink.take()[0])[chi1IDBase+2]
	if chi.Str(7) != "go.otherlode.dev/go/otherlode.rawVal" || chi.Has(11) {
		t.Fatalf("location %v", chi)
	}
}

func TestChi1ThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, &fakeRawSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-1" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestChi1StampReasonIsSentAsItIs(t *testing.T) {
	c := newFakeRawSeam()
	c.reason = "the body of Mux.routeHTTP in chi does not match"
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-1" || d[0].Uint(4) != 5 || d[0].Str(2) != c.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAChi1HitOnSlotZeroFailsTheModule(t *testing.T) {
	c := newFakeRawSeam()
	c.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	c.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-1" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestChi1SwitchesOffOnItsOwn(t *testing.T) {
	old, current := newFakeRawSeam(), newFakeRawSeam()
	old.reason = "chi unmatched"
	current.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	current.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, old, current, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "chi-1" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("chi-5 did not count: %d deltas", n)
	}
}

func TestChi1SeamOfAnotherVersionIsAdviceFailed(t *testing.T) {
	c := newFakeRawSeam()
	c.version = 2
	sink, clock := &fakeSink{}, int64(1000)
	chi1Run(t, c, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "chi-1" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}
