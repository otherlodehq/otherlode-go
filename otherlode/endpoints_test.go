package otherlode

import (
	"slices"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/pbtest"
)

const handlerSig = "func()"

type fakeSeam struct {
	httpSeam
	counts  [16]uint64
	records []httpRecord
	state   int
	detail  string
}

func newFakeSeam() *fakeSeam {
	f := &fakeSeam{}
	f.version, f.size, f.hits = 1, len(f.counts), unsafe.Pointer(&f.counts)
	f.read = func(from int) ([]httpRecord, int, string) { return slices.Clone(f.records[from:]), f.state, f.detail }
	return f
}

func record(slot int, pattern, verb, route string) httpRecord {
	return httpRecord{slot: slot, verb: verb, route: route, pattern: pattern, handlerKind: 1, handler: "example.com/a.hello", handlerFile: "/src/a/a.go",
		registrant: "example.com/a.Register", registrantFile: "/src/a/a.go"}
}

func endpointRun(t *testing.T, f *fakeSeam, sink *fakeSink, clock *int64, extra ...func(*linkedTable)) *run {
	t.Helper()
	counters := [2]uint64{}
	m := manifest.Encode(pkg("example.com/a", class("example.com/a/a.go", "hello")))
	tbl := &linkedTable{format: tableFormat, include: "example.com/a, example.com/b/", exclude: "example.com/a/gen",
		entries: []tableEntry{{path: "example.com/a", counters: ptrOf(&counters), manifest: &m}},
		dirs:    "/src/a\texample.com/a\n"}
	if f != nil {
		tbl.http = func() unsafe.Pointer { return unsafe.Pointer(&f.httpSeam) }
	}
	for _, e := range extra {
		e(tbl)
	}
	return newRun(tbl, resource{serviceName: "svc", runID: "run-1", flushIntervalSecs: 60}, sink.send, func() int64 { return *clock }, func(string) {}, nil)
}

func endpointsOf(s sent) map[int64]pbtest.Msg {
	out := map[int64]pbtest.Msg{}
	for _, e := range s.msg.Msgs(6) {
		out[e.Int(1)] = e
	}
	return out
}

func TestADeclaredRouteIsSentThenCounted(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "GET example.com/a/", "GET", "/a/*"), record(2, "/b", "*", "/b")}
	f.counts[1] = 3
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || got[1].path != deltaPath {
		t.Fatalf("sent %v", got)
	}
	eps := endpointsOf(got[0])
	a := eps[1]
	if len(eps) != 2 || a.Str(2) != "GET" || a.Str(3) != "/a/*" || a.Str(4) != "GET example.com/a/" || a.Str(5) != "net-http" || a.Uint(6) != 1 || a.Uint(10) != 1 {
		t.Fatalf("endpoints %v", eps)
	}
	if a.Str(7) != "example.com/a/a.go" || a.Str(8) != "hello" || a.Str(9) != handlerSig || a.Str(11) != "example.com/a" {
		t.Errorf("endpoint naming %v", a)
	}
	d := got[1].msg.Msgs(3)
	if len(d) != 1 || d[0].Int(1) != 1 || d[0].Int(2) != 1000 || d[0].Int(3) != 3 {
		t.Fatalf("endpoint deltas %v", d)
	}
	f.counts[1], f.counts[2] = 5, 1
	clock = 2000
	r.flush()
	got = sink.take()
	d = got[len(got)-1].msg.Msgs(3)
	if len(got) != 1 || len(d) != 2 || d[0].Int(3) != 5 || d[0].Int(2) != 1000 || d[1].Int(1) != 2 || d[1].Int(2) != 2000 {
		t.Fatalf("second flush %v", got)
	}
	clock = 3000
	r.flush()
	if got = sink.take(); len(got) != 1 || len(got[0].msg.Msgs(3)) != 0 {
		t.Fatalf("a quiet flush sent %v", got)
	}
}

func TestEveryManifestCarriesTheIncludeRules(t *testing.T) {
	f := newFakeSeam()
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	r.flush()
	n := 0
	for _, s := range sink.take() {
		if s.path != manifestPath {
			continue
		}
		n++
		rules := s.msg.Msg(27)
		if !slices.Equal(rules.Strs(1), []string{"example.com/a", "example.com/b"}) || !slices.Equal(rules.Strs(2), []string{"example.com/a/gen"}) {
			t.Errorf("rules %v", rules)
		}
	}
	if n != 2 {
		t.Fatalf("%d manifests", n)
	}
}

func TestARouteRegisteredLaterGetsAManifestOfItsOwn(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	sink.take()
	f.records = append(f.records, record(2, "/late", "*", "/late"))
	f.counts[2] = 1
	r.flush()
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || len(got[0].msg.Msgs(3)) != 0 || len(endpointsOf(got[0])) != 1 || endpointsOf(got[0])[2].Str(3) != "/late" {
		t.Fatalf("sent %v", got)
	}
	if d := got[1].msg.Msgs(3); len(d) != 1 || d[0].Int(1) != 2 {
		t.Fatalf("deltas %v", d)
	}
	r.flush()
	if got = sink.take(); len(got) != 1 {
		t.Fatalf("the route was sent again: %v", got)
	}
}

func TestAnUnconfirmedRouteIsResentAndNeverCounted(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	f.counts[1] = 2
	sink, clock := &fakeSink{fail: []error{refusal}}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	got := sink.take()
	for _, s := range got {
		if len(s.msg.Msgs(3)) > 0 && s.path == deltaPath {
			t.Fatalf("a route no manifest confirmed was counted: %v", s.msg)
		}
	}
	r.flush()
	got = sink.take()
	if len(got) < 2 || got[0].path != manifestPath || len(endpointsOf(got[0])) != 1 || len(got[len(got)-1].msg.Msgs(3)) != 1 {
		t.Fatalf("second flush %v", got)
	}
}

func TestAChangedAnswerSendsTheRouteAgainWithoutTheClearedFields(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	sink.take()
	other := record(1, "/a/{$}", "*", "/a")
	other.registrant, other.registrantFile = "example.com/b.Register", "/src/b/b.go"
	f.records = append(f.records, other)
	r.flush()
	got := sink.take()
	a := endpointsOf(got[0])[1]
	if len(got) < 1 || got[0].path != manifestPath || a.Str(3) != "/a" || a.Has(7) || a.Has(8) || a.Has(9) || a.Has(11) || a.Str(4) != "/a" {
		t.Fatalf("resent route %v", got)
	}
}

func TestTwoHandlerClassesLeaveNoHandlerAndNoRegistrant(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	other := record(1, "/a", "*", "/a")
	other.handler = "example.com/a.world"
	other.handlerKind = 2
	other.handler = "example.com/a.T"
	f.records = append(f.records, other)
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	a := endpointsOf(sink.take()[0])[1]
	if a.Has(7) || a.Has(8) || a.Has(9) || a.Has(11) {
		t.Fatalf("endpoint %v", a)
	}
}

func TestTwoRegistrantsLeaveNeitherHandlerNorRegistrant(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	other := record(1, "/a", "*", "/a")
	other.registrant, other.registrantFile = "example.com/b.Register", "/src/b/b.go"
	f.records = append(f.records, other)
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	a := endpointsOf(sink.take()[0])[1]
	if a.Has(7) || a.Has(11) {
		t.Fatalf("endpoint %v", a)
	}
}

func TestTwoRegistrationsInOnePackageKeepTheRegistrant(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	other := record(1, "/a", "*", "/a")
	other.registrant = "example.com/a.Other"
	f.records = append(f.records, other)
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	a := endpointsOf(sink.take()[0])[1]
	if a.Str(11) != "example.com/a" || a.Str(7) != "example.com/a/a.go" {
		t.Fatalf("endpoint %v", a)
	}
}

func disabledOf(s sent) []pbtest.Msg { return s.msg.Msgs(7) }

func TestRunningOutOfRouteSlotsSwitchesTheModuleOff(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	f.counts[1] = 4
	f.state, f.detail = 1, "* /too-many"
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	got := sink.take()
	d := disabledOf(got[0])
	if len(d) != 1 || d[0].Str(1) != "net-http" || d[0].Uint(4) != 8 || d[0].Int(3) != 1000 || d[0].Str(2) == "" {
		t.Fatalf("disabled %v", d)
	}
	if len(endpointsOf(got[0])) != 1 {
		t.Errorf("the route declared before the overflow was not sent")
	}
	for _, s := range got {
		if s.path == deltaPath && len(s.msg.Msgs(3)) != 0 {
			t.Errorf("a switched-off module counted: %v", s.msg)
		}
	}
	r.flush()
	for _, s := range sink.take() {
		if len(disabledOf(s)) != 0 {
			t.Errorf("the module was reported off twice")
		}
	}
}

func TestEachWayTheModuleSwitchesOffHasItsKind(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(*fakeSeam)
		kind  uint64
	}{
		{"httpmuxgo121", func(f *fakeSeam) { f.state = 2 }, 7},
		{"failure", func(f *fakeSeam) { f.state, f.detail = 3, "boom" }, 2},
		{"unmatched", func(f *fakeSeam) { f.reason = "the body of (*ServeMux).findHandler does not match" }, 5},
	} {
		f := newFakeSeam()
		c.setup(f)
		sink, clock := &fakeSink{}, int64(1000)
		endpointRun(t, f, sink, &clock).flush()
		d := disabledOf(sink.take()[0])
		if len(d) != 1 || d[0].Uint(4) != c.kind || d[0].Str(2) == "" {
			t.Errorf("%s: disabled %v", c.name, d)
		}
	}
}

func TestAnUnwovenNetHTTPNamesItsReason(t *testing.T) {
	f := newFakeSeam()
	f.reason = "otherlode-go has read no net/http source for go1.99"
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(2) != f.reason {
		t.Fatalf("disabled %v", d)
	}
}

func TestABinaryWithoutNetHTTPReportsNoModule(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, nil, sink, &clock).flush()
	for _, s := range sink.take() {
		if s.path == manifestPath && (len(disabledOf(s)) != 0 || len(s.msg.Msgs(6)) != 0) {
			t.Fatalf("manifest %v", s.msg)
		}
	}
}

func TestMarkersAreSentOnTheFirstManifestUntilConfirmed(t *testing.T) {
	sink, clock := &fakeSink{fail: []error{refusal}}, int64(1000)
	r := endpointRun(t, nil, sink, &clock, func(t *linkedTable) {
		t.markers = "go-gin\tgithub.com/gin-gonic/gin\ngo-echo\tgithub.com/labstack/echo/v4,github.com/labstack/echo\n"
	})
	r.flush()
	for _, s := range sink.take() {
		if s.path == manifestPath {
			t.Fatalf("a refused manifest was kept: %v", s.msg)
		}
	}
	clock = 2000
	r.flush()
	got := sink.take()
	m := got[0].msg.Msgs(22)
	if len(m) != 2 || m[0].Str(1) != "go-gin" || !slices.Equal(m[0].Strs(2), []string{"github.com/gin-gonic/gin"}) || m[0].Int(3) != 1000 ||
		m[1].Str(1) != "go-echo" || len(m[1].Strs(2)) != 2 {
		t.Fatalf("markers %v", m)
	}
	r.flush()
	for _, s := range sink.take() {
		if len(s.msg.Msgs(22)) != 0 {
			t.Fatalf("a confirmed marker was sent again")
		}
	}
}

func TestMarkersGoOutWhateverModulesExist(t *testing.T) {
	f := newFakeSeam()
	f.reason = "unmatched"
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock, func(t *linkedTable) { t.markers = "go-grpc\tgoogle.golang.org/grpc\n" }).flush()
	if m := sink.take()[0].msg.Msgs(22); len(m) != 1 {
		t.Fatalf("markers %v", m)
	}
}

func TestEndpointDeltasStayWithinTheBatchLimit(t *testing.T) {
	f := newFakeSeam()
	for i := 1; i <= 5; i++ {
		f.records = append(f.records, record(i, "/r", "*", "/r"))
		f.counts[i] = 1
	}
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.maxDeltas = 2
	r.flush()
	n := 0
	for _, s := range sink.take() {
		if s.path == deltaPath {
			if c := len(s.msg.Msgs(3)) + len(s.msg.Msgs(2)); c > 2 {
				t.Errorf("batch of %d deltas", c)
			}
			n += len(s.msg.Msgs(3))
		}
	}
	if n != 5 {
		t.Fatalf("%d endpoint deltas", n)
	}
}

func TestACounterThatFellIsNotSentBack(t *testing.T) {
	f := newFakeSeam()
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	f.counts[1] = 5
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	r.flush()
	sink.take()
	f.counts[1] = 4
	r.flush()
	for _, s := range sink.take() {
		if len(s.msg.Msgs(3)) != 0 {
			t.Fatalf("a lower total was sent: %v", s.msg)
		}
	}
}

func TestAModuleThatSwitchesOffWarnsOnce(t *testing.T) {
	f := newFakeSeam()
	f.reason = "otherlode-go has read no net/http source for go1.99"
	sink, clock := &fakeSink{}, int64(1000)
	r := endpointRun(t, f, sink, &clock)
	var warns []string
	r.warn = func(s string) { warns = append(warns, s) }
	r.flush()
	r.flush()
	want := "endpoint module net-http disabled itself: " + f.reason
	if len(warns) != 1 || warns[0] != want {
		t.Fatalf("warnings %q, want one %q", warns, want)
	}
}

func TestASeamOfAnotherVersionSwitchesTheModuleOff(t *testing.T) {
	f := newFakeSeam()
	f.version = 2
	f.records = []httpRecord{record(1, "/a", "*", "/a")}
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	got := sink.take()
	d := disabledOf(got[0])
	if len(d) != 1 || d[0].Uint(4) != 2 || len(endpointsOf(got[0])) != 0 {
		t.Fatalf("disabled %v endpoints %v", d, endpointsOf(got[0]))
	}
}

func TestAHitAfterTheSlotsRunOutMidFlushIsNotCounted(t *testing.T) {
	for _, final := range []bool{false, true} {
		f := newFakeSeam()
		f.records = []httpRecord{record(1, "/a", "*", "/a")}
		sink, clock := &fakeSink{}, int64(1000)
		r := endpointRun(t, f, sink, &clock)
		send := r.send
		r.send = func(path string, body []byte) error {
			if path == manifestPath && f.state == 0 {
				f.state, f.detail = 1, "* /too-many"
				f.counts[1] = 1
			}
			return send(path, body)
		}
		if final {
			r.finalFlush()
		} else {
			r.flush()
		}
		var disabled int
		for _, s := range sink.take() {
			disabled += len(disabledOf(s))
			if s.path == deltaPath && len(s.msg.Msgs(3)) != 0 {
				t.Errorf("final=%v: a switched-off module counted: %v", final, s.msg.Msgs(3))
			}
		}
		if disabled != 1 {
			t.Errorf("final=%v: the flush reported the module off %d times", final, disabled)
		}
	}
}

func TestSlotsRunningOutAfterTheCountersAreReadDropsTheReading(t *testing.T) {
	for _, final := range []bool{false, true} {
		f := newFakeSeam()
		f.records = []httpRecord{record(1, "/a", "*", "/a")}
		reads := -1
		f.read = func(from int) ([]httpRecord, int, string) {
			if reads >= 0 {
				if reads++; reads == 2 {
					f.state, f.detail = 1, "* /too-many"
				}
			}
			return slices.Clone(f.records[from:]), f.state, f.detail
		}
		sink, clock := &fakeSink{}, int64(1000)
		r := endpointRun(t, f, sink, &clock)
		r.flush()
		sink.take()
		f.counts[1], reads = 2, 0
		clock = 2000
		if final {
			r.finalFlush()
		} else {
			r.flush()
		}
		disabledAt, firstDelta := -1, -1
		for i, s := range sink.take() {
			if len(disabledOf(s)) != 0 {
				disabledAt = i
			}
			if s.path == deltaPath && firstDelta < 0 {
				firstDelta = i
			}
			if s.path == deltaPath && len(s.msg.Msgs(3)) != 0 {
				t.Errorf("final=%v: a reading taken before the switch-off was sent: %v", final, s.msg.Msgs(3))
			}
		}
		if disabledAt < 0 || (firstDelta >= 0 && disabledAt > firstDelta) {
			t.Errorf("final=%v: disabled at payload %d, first delta at %d", final, disabledAt, firstDelta)
		}
	}
}

func TestAPanicWhileReadingRoutesDisablesTheModule(t *testing.T) {
	f := newFakeSeam()
	f.read = func(int) ([]httpRecord, int, string) { panic("boom") }
	sink, clock := &fakeSink{}, int64(1000)
	endpointRun(t, f, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 || d[0].Str(1) != httpModuleName || d[0].Uint(4) != disabledAdviceFailed || d[0].Str(2) != "reading the routes of net/http failed: boom" {
		t.Fatalf("disabled %v", d)
	}
}
