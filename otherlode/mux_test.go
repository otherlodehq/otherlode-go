package otherlode

import (
	"testing"
	"unsafe"
)

func muxRun(t *testing.T, m *fakeRawSeam, c *fakeRawSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, nil, sink, clock, func(tbl *linkedTable) {
		if m != nil {
			tbl.mux = unsafe.Pointer(&m.rawSeam)
		}
		if c != nil {
			tbl.chi5 = unsafe.Pointer(&c.rawSeam)
		}
	})
}

func TestMuxRoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	m, c := newFakeRawSeam(), newFakeRawSeam()
	m.records = []rawRecord{rawRec(2, "GET /a/{id:[0-9]+}", "GET", "/a/{id}")}
	c.records = []rawRecord{rawRec(2, "GET /a/{id}", "GET", "/a/{id}")}
	m.counts[2], c.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, c, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	mux := eps[muxIDBase+2]
	if len(eps) != 2 || muxModuleName != "gorilla-mux" || muxIDBase != 40960 || mux.Str(5) != "gorilla-mux" || mux.Str(3) != "/a/{id}" || mux.Str(4) != "GET /a/{id:[0-9]+}" || eps[chi5IDBase+2].Str(5) != "chi-5" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[muxIDBase+2] != 5 || hits[chi5IDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestAMuxRecordNamesTheHandlerFromItsWords(t *testing.T) {
	m := newFakeRawSeam()
	r := rawRec(2, "GET /a", "GET", "/a")
	r.pc, r.typ = otherlodeWords(rawVal{})
	m.records = []rawRecord{r}
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	ep := endpointsOf(sink.take()[0])[muxIDBase+2]
	if ep.Str(7) != "go.otherlode.dev/go/otherlode.rawVal" || ep.Has(11) {
		t.Fatalf("location %v", ep)
	}
}

func TestMuxThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, &fakeRawSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "gorilla-mux" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestMuxStampReasonIsSentAsItIs(t *testing.T) {
	m := newFakeRawSeam()
	m.reason = "the body of Route.Match in gorilla/mux does not match"
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 5 || d[0].Str(2) != m.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAMuxHitOnSlotZeroFailsTheModule(t *testing.T) {
	m := newFakeRawSeam()
	m.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	m.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "gorilla-mux" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAMuxFailureKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	m := newFakeRawSeam()
	m.state, m.detail = seamFailed, "boom"
	m.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || d[0].Str(2) != "registering a route in gorilla/mux failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestMuxOutOfSlotsIsTooManyRoutes(t *testing.T) {
	m := newFakeRawSeam()
	m.state, m.detail = seamFull, "GET /one-too-many"
	m.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 8 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAMuxRouteShapeIsRoutesNotCountedAndNamesTheShapeAndTheTemplate(t *testing.T) {
	for _, c := range []struct {
		state int
		want  string
	}{
		{seamHandlerAndSubrouter, "a gorilla/mux route /api/* has a handler and a sub-router, and gorilla/mux counts no route"},
		{seamMatcherAfterSubrouter, "a gorilla/mux route /api/* has a matcher after its sub-router, and gorilla/mux counts no route"},
		{seamTakenOver, "a gorilla/mux route /api/* served a request that another route had matched, and gorilla/mux counts no route"},
	} {
		m := newFakeRawSeam()
		m.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
		m.state, m.detail = c.state, "/api/*"
		m.counts[0] = 1
		sink, clock := &fakeSink{}, int64(1000)
		muxRun(t, m, nil, sink, &clock).flush()
		d := disabledOf(sink.take()[0])
		if len(d) != 1 || d[0].Str(1) != "gorilla-mux" || d[0].Uint(4) != disabledRoutesNotCount || d[0].Str(2) != c.want {
			t.Fatalf("state %d: disabled %v, want %q", c.state, d, c.want)
		}
	}
	if seamHandlerAndSubrouter != 6 || seamMatcherAfterSubrouter != 7 || seamTakenOver != 8 {
		t.Fatal("seam states moved")
	}
}

func TestMuxSwitchesOffOnItsOwn(t *testing.T) {
	m, c := newFakeRawSeam(), newFakeRawSeam()
	m.reason = "mux unmatched"
	c.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	c.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, c, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "gorilla-mux" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("chi-5 did not count: %d deltas", n)
	}
}

func TestMuxSeamOfAnotherVersionIsAdviceFailed(t *testing.T) {
	m := newFakeRawSeam()
	m.version = 2
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "gorilla-mux" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestASeamStateTheRuntimeDoesNotKnowIsAdviceFailed(t *testing.T) {
	m := newFakeRawSeam()
	m.records = []rawRecord{rawRec(2, "GET /a", "GET", "/a")}
	m.state, m.detail = 99, "/x/*"
	sink, clock := &fakeSink{}, int64(1000)
	muxRun(t, m, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	want := "the routes of gorilla/mux are in state 99, which this runtime does not read"
	if len(d) != 1 || d[0].Str(1) != "gorilla-mux" || d[0].Uint(4) != disabledAdviceFailed || d[0].Str(2) != want {
		t.Fatalf("disabled %v", d)
	}
}
