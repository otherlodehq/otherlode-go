package otherlode

import (
	"testing"
	"unsafe"
)

func ginRun(t *testing.T, g *fakeSeam, h *fakeSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, h, sink, clock, func(tbl *linkedTable) {
		if g != nil {
			tbl.gin = unsafe.Pointer(&g.httpSeam)
		}
	})
}

func TestGinRoutesAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	h, g := newFakeSeam(), newFakeSeam()
	h.records = []httpRecord{record(2, "/a", "*", "/a")}
	g.records = []httpRecord{record(2, "GET /a/:id", "GET", "/a/{id}")}
	h.counts[2], g.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	r := ginRun(t, g, h, sink, &clock)
	r.flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	if len(eps) != 2 {
		t.Fatalf("endpoints %v", eps)
	}
	gin := eps[ginIDBase+2]
	if gin.Str(5) != "gin" || gin.Str(3) != "/a/{id}" || eps[2].Str(5) != "net-http" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[2] != 5 || hits[ginIDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestGinThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	g := &fakeSeam{}
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "gin" || d[0].Uint(4) != 5 || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestGinStampReasonIsSentAsItIs(t *testing.T) {
	g := newFakeSeam()
	g.reason = "the body of (*Engine).addRoute in gin does not match"
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 5 || d[0].Str(2) != g.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAGinHitOnSlotZeroFailsTheModule(t *testing.T) {
	g := newFakeSeam()
	g.records = []httpRecord{record(2, "GET /a", "GET", "/a")}
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	got := sink.take()
	d := disabledOf(got[0])
	if len(d) != 1 || d[0].Str(1) != "gin" || d[0].Uint(4) != 2 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAGinHitOnSlotZeroAfterTheSlotsRanOutIsTooManyRoutes(t *testing.T) {
	g := newFakeSeam()
	g.state, g.detail = 1, "GET /one-too-many"
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 8 {
		t.Fatalf("disabled %v", d)
	}
}

func TestAFailedGinRegistrationKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	g := newFakeSeam()
	g.state, g.detail = 3, "boom"
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || d[0].Str(2) != "registering a route in gin failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestANetHTTPHitOnSlotZeroIsNoFailure(t *testing.T) {
	h := newFakeSeam()
	h.counts[0] = 3
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, nil, h, sink, &clock).flush()
	for _, s := range sink.take() {
		if len(disabledOf(s)) != 0 {
			t.Fatalf("disabled %v", disabledOf(s))
		}
	}
}

func TestEachModuleSwitchesOffOnItsOwn(t *testing.T) {
	h, g := newFakeSeam(), newFakeSeam()
	h.reason, g.reason = "net/http unmatched", "gin unmatched"
	sink, clock := &fakeSink{}, int64(1000)
	r := ginRun(t, g, h, sink, &clock)
	r.flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 2 || d[0].Str(1) != "net-http" || d[1].Str(1) != "gin" {
		t.Fatalf("disabled %v", d)
	}
	r.flush()
	for _, s := range sink.take() {
		if len(disabledOf(s)) != 0 {
			t.Errorf("a module was reported off twice")
		}
	}
	h2, g2 := newFakeSeam(), newFakeSeam()
	g2.reason = "gin unmatched"
	h2.records = []httpRecord{record(1, "/a", "*", "/a")}
	h2.counts[1] = 2
	sink2 := &fakeSink{}
	r2 := ginRun(t, g2, h2, sink2, &clock)
	r2.flush()
	got := sink2.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "gin" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("the module that works did not count: %d deltas", n)
	}
}
