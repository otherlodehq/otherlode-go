package otherlode

import (
	"testing"
	"unsafe"
)

func echoRun(t *testing.T, e *fakeSeam, g *fakeSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, nil, sink, clock, func(tbl *linkedTable) {
		if e != nil {
			tbl.echo4 = unsafe.Pointer(&e.httpSeam)
		}
		if g != nil {
			tbl.gin = unsafe.Pointer(&g.httpSeam)
		}
	})
}

func TestEchoRoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	e, g := newFakeSeam(), newFakeSeam()
	g.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e.records = []httpRecord{record(2, "GET /a/:id", "GET", "/a/{id}")}
	g.counts[2], e.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, g, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	if len(eps) != 2 {
		t.Fatalf("endpoints %v", eps)
	}
	echo := eps[echo4IDBase+2]
	if echo4ModuleName != "echo-4" || echo4IDBase != 16384 || echo.Str(5) != "echo-4" || echo.Str(3) != "/a/{id}" || eps[ginIDBase+2].Str(5) != "gin" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[ginIDBase+2] != 5 || hits[echo4IDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestEchoThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, &fakeSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "echo-4" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestEchoStampReasonIsSentAsItIs(t *testing.T) {
	e := newFakeSeam()
	e.reason = "the body of (*Router).Find in echo does not match"
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 5 || d[0].Str(2) != e.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAnEchoHitOnSlotZeroFailsTheModule(t *testing.T) {
	e := newFakeSeam()
	e.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "echo-4" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAnEchoHitOnSlotZeroAfterTheSlotsRanOutIsTooManyRoutes(t *testing.T) {
	e := newFakeSeam()
	e.state, e.detail = 1, "GET /one-too-many"
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 8 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAFailedEchoRegistrationKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	e := newFakeSeam()
	e.state, e.detail = 3, "boom"
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || d[0].Str(2) != "registering a route in echo failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestEchoAndGinSwitchOffOnTheirOwn(t *testing.T) {
	e, g := newFakeSeam(), newFakeSeam()
	e.reason = "echo unmatched"
	g.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	g.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	echoRun(t, e, g, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "echo-4" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("gin did not count: %d deltas", n)
	}
}
