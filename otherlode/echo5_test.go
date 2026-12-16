package otherlode

import (
	"strings"
	"testing"
	"unsafe"
)

func echo5Run(t *testing.T, e5, e4 *fakeSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, nil, sink, clock, func(tbl *linkedTable) {
		if e5 != nil {
			tbl.echo5 = unsafe.Pointer(&e5.httpSeam)
		}
		if e4 != nil {
			tbl.echo4 = unsafe.Pointer(&e4.httpSeam)
		}
	})
}

func TestEcho5RoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	e5, e4 := newFakeSeam(), newFakeSeam()
	e4.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e5.records = []httpRecord{record(2, "GET /a/:id", "GET", "/a/{id}")}
	e4.counts[2], e5.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e5, e4, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	if len(eps) != 2 {
		t.Fatalf("endpoints %v", eps)
	}
	echo := eps[echo5IDBase+2]
	if echo5ModuleName != "echo-5" || echo5IDBase != 24576 || echo.Str(5) != "echo-5" || echo.Str(3) != "/a/{id}" || eps[echo4IDBase+2].Str(5) != "echo-4" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[echo4IDBase+2] != 5 || hits[echo5IDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestEcho5ThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, &fakeSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "echo-5" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestEcho5StampReasonIsSentAsItIs(t *testing.T) {
	e := newFakeSeam()
	e.reason = "the body of (*DefaultRouter).Route in echo does not match"
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 5 || d[0].Str(2) != e.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAnEcho5HitOnSlotZeroFailsTheModule(t *testing.T) {
	e := newFakeSeam()
	e.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "echo-5" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAnEcho5HitOnSlotZeroAfterTheSlotsRanOutIsTooManyRoutes(t *testing.T) {
	e := newFakeSeam()
	e.state, e.detail = seamFull, "GET /one-too-many"
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 8 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAFailedEcho5RegistrationKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	e := newFakeSeam()
	e.state, e.detail = seamFailed, "boom"
	e.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || d[0].Str(2) != "registering a route in echo failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestAnEcho5RouterOfAnotherTypeIsRoutesNotCountedAndNamesTheType(t *testing.T) {
	e := newFakeSeam()
	e.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e.state, e.detail = seamRouter, "*main.myRouter"
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "echo-5" || d[0].Uint(4) != disabledRoutesNotCount || !strings.Contains(d[0].Str(2), "*main.myRouter") {
		t.Fatalf("disabled %v", d)
	}
}

func TestEcho5SwitchesOffOnItsOwn(t *testing.T) {
	e5, e4 := newFakeSeam(), newFakeSeam()
	e5.reason = "echo unmatched"
	e4.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	e4.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	echo5Run(t, e5, e4, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "echo-5" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("echo-4 did not count: %d deltas", n)
	}
}
