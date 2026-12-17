package otherlode

import (
	"testing"
	"unsafe"
)

func grpcRun(t *testing.T, g *fakeSeam, h *fakeSeam, sink *fakeSink, clock *int64) *run {
	t.Helper()
	return endpointRun(t, h, sink, clock, func(tbl *linkedTable) {
		if g != nil {
			tbl.grpc = unsafe.Pointer(&g.httpSeam)
		}
	})
}

func grpcRecord(slot int, route string) httpRecord {
	return httpRecord{slot: slot, verb: "POST", route: route, pattern: route, handlerKind: 3, handler: "example.com/a.Impl",
		registrant: "example.com/a/pb.RegisterSvcServer", registrantFile: "/src/a/pb/pb.go"}
}

func TestGrpcMethodsAreSentUnderTheirOwnModuleAndIDs(t *testing.T) {
	h, g := newFakeSeam(), newFakeSeam()
	h.records = []httpRecord{record(2, "POST /pkg.Svc/Get", "POST", "/pkg.Svc/Get")}
	g.records = []httpRecord{grpcRecord(2, "/pkg.Svc/Get")}
	h.counts[2], g.counts[2] = 5, 7
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, h, sink, &clock).flush()
	got := sink.take()
	eps := endpointsOf(got[0])
	grpc := eps[grpcIDBase+2]
	if len(eps) != 2 || grpcModuleName != "grpc-go" || grpcIDBase != 57344 || grpc.Str(5) != "grpc-go" || grpc.Str(2) != "POST" ||
		grpc.Str(3) != "/pkg.Svc/Get" || grpc.Str(4) != "/pkg.Svc/Get" || grpc.Uint(10) != templatePath || eps[2].Str(5) != "net-http" {
		t.Fatalf("endpoints %v", eps)
	}
	hits := map[int64]int64{}
	for _, d := range got[1].msg.Msgs(3) {
		hits[d.Int(1)] = d.Int(3)
	}
	if hits[2] != 5 || hits[grpcIDBase+2] != 7 || len(hits) != 2 {
		t.Fatalf("deltas %v", hits)
	}
}

func TestAGrpcRecordNamesTheImplementationTypeAndNoMethod(t *testing.T) {
	g := newFakeSeam()
	g.records = []httpRecord{grpcRecord(2, "/pkg.Svc/Get")}
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	ep := endpointsOf(sink.take()[0])[grpcIDBase+2]
	if ep.Str(7) != "example.com/a.Impl" || ep.Has(8) || ep.Has(9) || ep.Str(11) != "example.com/a/pb" {
		t.Fatalf("location %v", ep)
	}
}

func TestAGrpcRecordWithNoHandlerSendsNoClass(t *testing.T) {
	g := newFakeSeam()
	r := grpcRecord(2, "/pkg.Svc/Get")
	r.handlerKind, r.handler = 0, ""
	g.records = []httpRecord{r}
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	ep := endpointsOf(sink.take()[0])[grpcIDBase+2]
	if ep.Has(7) || ep.Has(8) || ep.Str(11) != "example.com/a/pb" {
		t.Fatalf("location %v", ep)
	}
}

func TestGrpcThatWasNotWovenIsReportedUnmatched(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, &fakeSeam{}, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "grpc-go" || d[0].Uint(4) != disabledHookUnmatched || d[0].Str(2) != "not woven" {
		t.Fatalf("disabled %v", d)
	}
}

func TestGrpcStampReasonIsSentAsItIs(t *testing.T) {
	g := newFakeSeam()
	g.reason = "the body of Server.handleStream in grpc-go does not match"
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "grpc-go" || d[0].Uint(4) != disabledHookUnmatched || d[0].Str(2) != g.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestAGrpcHitOnSlotZeroFailsTheModule(t *testing.T) {
	g := newFakeSeam()
	g.records = []httpRecord{grpcRecord(2, "/pkg.Svc/Get")}
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	want := "a request matched a grpc-go route that has no counter"
	if len(d) != 1 || d[0].Str(1) != "grpc-go" || d[0].Uint(4) != disabledAdviceFailed || d[0].Str(2) != want {
		t.Fatalf("disabled %v", d)
	}
}

func TestAGrpcFailureKeepsItsReasonOverASlotZeroHit(t *testing.T) {
	g := newFakeSeam()
	g.state, g.detail = seamFailed, "boom"
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Uint(4) != disabledAdviceFailed || d[0].Str(2) != "registering a route in grpc-go failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}

func TestGrpcOutOfSlotsIsTooManyRoutes(t *testing.T) {
	g := newFakeSeam()
	g.state, g.detail = seamFull, "POST /pkg.Svc/OneTooMany"
	g.counts[0] = 1
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	want := "no counter was left for the route POST /pkg.Svc/OneTooMany, so grpc-go counts no route"
	if len(d) != 1 || d[0].Str(1) != "grpc-go" || d[0].Uint(4) != disabledTooManyRoutes || d[0].Str(2) != want {
		t.Fatalf("disabled %v", d)
	}
}

func TestGrpcSeamOfAnotherVersionIsAdviceFailed(t *testing.T) {
	g := newFakeSeam()
	g.version = 2
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != "grpc-go" || d[0].Uint(4) != disabledAdviceFailed {
		t.Fatalf("disabled %v", d)
	}
}

func TestAGrpcSeamStateTheRuntimeDoesNotKnowIsAdviceFailed(t *testing.T) {
	g := newFakeSeam()
	g.records = []httpRecord{grpcRecord(2, "/pkg.Svc/Get")}
	g.state = 99
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	want := "the routes of grpc-go are in state 99, which this runtime does not read"
	if len(d) != 1 || d[0].Uint(4) != disabledAdviceFailed || d[0].Str(2) != want {
		t.Fatalf("disabled %v", d)
	}
}

func TestGrpcSwitchesOffOnItsOwn(t *testing.T) {
	g, h := newFakeSeam(), newFakeSeam()
	g.reason = "grpc unmatched"
	h.records = []httpRecord{record(2, "/a", "*", "/a")}
	h.counts[2] = 2
	sink, clock := &fakeSink{}, int64(1000)
	grpcRun(t, g, h, sink, &clock).flush()
	got := sink.take()
	if d := disabledOf(got[0]); len(d) != 1 || d[0].Str(1) != "grpc-go" {
		t.Fatalf("disabled %v", d)
	}
	if n := len(got[1].msg.Msgs(3)); n != 1 {
		t.Fatalf("net-http did not count: %d deltas", n)
	}
}
