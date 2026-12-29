package otherlode

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/pbtest"
)

func finalRun(t *testing.T, sink *fakeSink, clock *int64) (*run, [][]uint64) {
	t.Helper()
	r, counters := testRun(t, sink, clock, pkg("example.com/a", class("example.com/a.T", "M", "N"), class("example.com/a/f.go", "F")))
	r.final = make(chan chan struct{}, 1)
	r.finalWait = 5 * time.Second
	return r, counters
}

func TestFinalFlushSendsTheManifestThenTheChangedCountsThenAnEmptyFinalBatch(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, sink, &clock)
	counters[0][0], counters[0][2] = 3, 1
	r.finalFlush()
	got := sink.take()
	if len(got) != 3 || got[0].path != manifestPath || got[1].path != deltaPath || got[2].path != deltaPath {
		t.Fatalf("sent %v", got)
	}
	d := got[1].msg.Msgs(2)
	if len(d) != 2 || d[0].Int(5) != 3 || d[1].Int(5) != 1 || got[1].msg.Has(4) || got[1].msg.Has(8) {
		t.Fatalf("counts batch %v", got[1].msg)
	}
	last := got[2].msg
	if last.Uint(4) != 1 || last.Uint(8) != 1 || last.Has(2) || last.Has(3) || last.Int(6) != 3 || last.Int(7) != 0 {
		t.Fatalf("final batch %v", last)
	}
	if got[2].msg.Msg(1).Uint(11) != 1 {
		t.Errorf("manifest_confirmed missing from the final batch's resource")
	}
}

func TestFinalFlushAfterAFlushSendsOnlyWhatChanged(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, sink, &clock)
	counters[0][0] = 1
	r.flush()
	sink.take()
	counters[0][1] = 2
	r.finalFlush()
	got := sink.take()
	if len(got) != 2 || got[0].path != deltaPath || got[1].path != deltaPath {
		t.Fatalf("sent %v", got)
	}
	if d := got[0].msg.Msgs(2); len(d) != 1 || d[0].Uint(1) != 1 || d[0].Int(5) != 2 {
		t.Fatalf("deltas %v", d)
	}
	if got[1].msg.Uint(4) != 1 || got[1].msg.Uint(8) != 1 {
		t.Fatalf("final batch %v", got[1].msg)
	}
}

func TestFinalFlushWithNothingChangedSendsOnlyTheFinalBatch(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := finalRun(t, sink, &clock)
	r.flush()
	sink.take()
	r.finalFlush()
	got := sink.take()
	if len(got) != 1 || got[0].msg.Uint(4) != 1 || got[0].msg.Uint(8) != 1 {
		t.Fatalf("sent %v", got)
	}
}

func TestFinalFlushAfterFailedFlushesSendsEverythingNotConfirmed(t *testing.T) {
	sink, clock := &fakeSink{fail: []error{nil, outage}}, int64(1000)
	r, counters := finalRun(t, sink, &clock)
	counters[0][0] = 4
	r.flush()
	sink.take()
	counters[0][0] = 6
	r.finalFlush()
	got := sink.take()
	if len(got) != 2 || got[0].msg.Msgs(2)[0].Int(5) != 6 || got[1].msg.Uint(8) != 1 || got[1].msg.Int(7) != 0 {
		t.Fatalf("sent %v", got)
	}
}

type counting struct {
	calls int
	paths []string
	fail  map[int]error
}

func (c *counting) send(path string, _ []byte) error {
	c.calls++
	c.paths = append(c.paths, path)
	return c.fail[c.calls]
}

func TestFinalFlushTriesEachPayloadOnceAndStopsAtTheFirstFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  map[int]error
		calls int
	}{
		{"the manifest fails", map[int]error{1: outage}, 1},
		{"the manifest is refused", map[int]error{1: refusal}, 1},
		{"the first counts batch fails", map[int]error{2: outage}, 2},
		{"the second counts batch fails", map[int]error{3: outage}, 3},
		{"the final batch fails", map[int]error{4: outage}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink, clock := &fakeSink{}, int64(1000)
			r, counters := finalRun(t, sink, &clock)
			counters[0][0], counters[0][1] = 1, 1
			r.maxDeltas = 1
			c := &counting{fail: tc.fail}
			r.send = c.send
			r.finalFlush()
			if c.calls != tc.calls {
				t.Fatalf("%d sends %v, want %d", c.calls, c.paths, tc.calls)
			}
		})
	}
}

func TestFinalFlushUsesItsOwnSenderAndPrintsNothing(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, sink, &clock)
	counters[0][0] = 1
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	once := &counting{fail: map[int]error{1: outage}}
	r.once = once.send
	r.finalFlush()
	if once.calls != 1 || len(sink.sent) != 0 || len(warned) != 0 {
		t.Fatalf("once %d, regular %d, warned %q", once.calls, len(sink.sent), warned)
	}
}

func TestPanicInTheFinalFlushIsContainedAndSilent(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := finalRun(t, sink, &clock)
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	r.send = func(string, []byte) error { panic(errors.New("boom")) }
	done := make(chan struct{})
	r.safeFinalFlush(done)
	select {
	case <-done:
	default:
		t.Fatal("the request was not answered")
	}
	if len(warned) != 0 {
		t.Fatalf("warned %q", warned)
	}
}

func TestExitHookRunsTheFinalFlushOnTheLoop(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, sink, &clock)
	counters[0][0] = 2
	go r.loop(time.Hour)
	r.exitHook()
	got := sink.take()
	if len(got) != 3 || got[2].msg.Uint(4) != 1 {
		t.Fatalf("sent %v", got)
	}
	r.exitHook()
	if more := sink.take(); len(more) != 0 {
		t.Fatalf("a second exit sent %v", more)
	}
}

func TestExitHookGivesUpAfterTheWait(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := finalRun(t, sink, &clock)
	r.finalWait = 250 * time.Millisecond
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	r.send = func(string, []byte) error { <-block; return nil }
	go r.loop(time.Hour)
	start := time.Now()
	r.exitHook()
	if took := time.Since(start); took < 100*time.Millisecond || took > 2*time.Second {
		t.Fatalf("the hook waited %v", took)
	}
}

func TestExitHookGivesUpWhenALongFlushHoldsTheLoop(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := finalRun(t, sink, &clock)
	r.finalWait = 150 * time.Millisecond
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	r.send = func(string, []byte) error { <-block; return nil }
	go r.loop(time.Nanosecond)
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	r.exitHook()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the hook waited %v", took)
	}
}

func TestExitHookNeverPanics(t *testing.T) {
	var r run
	r.exitHook()
}

func startTable(t *testing.T) (linkedTable, *int) {
	t.Helper()
	counters := new([2]uint64)
	counters[0] = 5
	m := manifest.Encode(pkg("example.com/a", class("example.com/a.T", "M", "N")))
	tbl := linkedTable{format: tableFormat, test: "example.com/a", entries: []tableEntry{{path: "example.com/a", counters: ptrOf(counters), manifest: &m}}}
	added := new(int)
	tbl.exit = func(f func()) { *added++ }
	return tbl, added
}

func withTable(t *testing.T, tbl linkedTable) {
	t.Helper()
	old := table
	table = tbl
	t.Cleanup(func() { table = old })
}

func quiet(t *testing.T) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func printed(t *testing.T, f *os.File) string {
	t.Helper()
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func env(kv map[string]string) func(string) string {
	m := map[string]string{"OTHERLODE_FLUSH_INTERVAL_SECONDS": "86400"}
	for k, v := range kv {
		m[k] = v
	}
	return func(k string) string { return m[k] }
}

func TestStartAddsTheExitHookInEveryBinary(t *testing.T) {
	tbl, added := startTable(t)
	withTable(t, tbl)
	out := quiet(t)
	if r := start(env(nil), out, []string{"x.test"}); r == nil || *added != 1 {
		t.Fatalf("run %v, hooks added %d", r, *added)
	}
	tbl.test = ""
	*added = 0
	withTable(t, tbl)
	if r := start(env(nil), out, []string{"app"}); r == nil || *added != 1 {
		t.Fatalf("run %v, hooks added %d", r, *added)
	}
	if s := printed(t, out); s != "" {
		t.Fatalf("start printed %q", s)
	}
}

func TestStartAddsNoHookInAnyBinaryWhenTheFinalReportIsOff(t *testing.T) {
	for _, test := range []string{"example.com/a", ""} {
		tbl, added := startTable(t)
		tbl.test = test
		withTable(t, tbl)
		out := quiet(t)
		if r := start(env(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": "false"}), out, []string{"app"}); r == nil || *added != 0 {
			t.Fatalf("test %q: run %v, hooks added %d", test, r, *added)
		}
		if s := printed(t, out); s != "" {
			t.Fatalf("test %q: start printed %q", test, s)
		}
	}
}

func TestAnInvalidFinalReportValueWarnsAndKeepsTheHook(t *testing.T) {
	tbl, added := startTable(t)
	tbl.test = ""
	withTable(t, tbl)
	out := quiet(t)
	if r := start(env(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": "maybe"}), out, []string{"app"}); r == nil || *added != 1 {
		t.Fatalf("run %v, hooks added %d", r, *added)
	}
	if s := printed(t, out); !strings.Contains(s, "otherlode: warning: OTHERLODE_FINAL_REPORT_ENABLED must be true or false, not 'maybe'") {
		t.Fatalf("start printed %q", s)
	}
}

func TestStartAddsNoHookWhenTheRuntimeIsOffOrTheTableHasNone(t *testing.T) {
	tbl, added := startTable(t)
	withTable(t, tbl)
	if r := start(env(map[string]string{"OTHERLODE_ENABLED": "false"}), quiet(t), []string{"x.test"}); r != nil || *added != 0 {
		t.Fatalf("run %v, hooks added %d", r, *added)
	}
	tbl.exit = nil
	withTable(t, tbl)
	out := quiet(t)
	if r := start(env(nil), out, []string{"x.test"}); r == nil || printed(t, out) != "" {
		t.Fatalf("run %v, printed %q", r, printed(t, out))
	}
}

func TestStartInAFuzzWorkerStaysOffAndPrintsNothing(t *testing.T) {
	for _, arg := range []string{"-test.fuzzworker", "--test.fuzzworker", "-test.fuzzworker=true"} {
		tbl, added := startTable(t)
		withTable(t, tbl)
		out := quiet(t)
		r := start(env(map[string]string{"OTHERLODE_EXPORT_URL": "ftp://nope", "OTHERLODE_TEST_RUN": "banana"}), out, []string{"x.test", "-test.run=X", arg})
		if r != nil || *added != 0 || printed(t, out) != "" {
			t.Errorf("%s: run %v, hooks added %d, printed %q", arg, r, *added, printed(t, out))
		}
	}
	tbl, _ := startTable(t)
	tbl.test = ""
	withTable(t, tbl)
	if r := start(env(nil), quiet(t), []string{"app", "-test.fuzzworker"}); r == nil {
		t.Error("a binary that is no test binary went off for an argument")
	}
}

func TestTheExitHookStartAddsSendsTheFinalFlush(t *testing.T) {
	var mu sync.Mutex
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		mu.Lock()
		got = append(got, sent{req.URL.Path, pbtest.MustParse(b), len(b)})
		mu.Unlock()
		w.WriteHeader(202)
	}))
	defer srv.Close()
	tbl, _ := startTable(t)
	var hook func()
	tbl.exit = func(f func()) { hook = f }
	withTable(t, tbl)
	out := quiet(t)
	if r := start(env(map[string]string{"OTHERLODE_EXPORT_URL": srv.URL}), out, []string{"x.test"}); r == nil || hook == nil {
		t.Fatalf("run %v hook %v", r, hook != nil)
	}
	hook()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0].path != manifestPath || got[2].msg.Uint(4) != 1 || got[2].msg.Uint(8) != 1 {
		t.Fatalf("received %v", got)
	}
	for _, p := range got {
		if r := map[bool]pbtest.Msg{true: p.msg.Msg(14), false: p.msg.Msg(1)}[p.path == manifestPath]; r.Uint(7) != 1 || r.Str(3) != "example.com/a" {
			t.Errorf("%s resource %v", p.path, r)
		}
	}
	if s := printed(t, out); s != "" {
		t.Errorf("printed %q", s)
	}
}

func TestAnOtherFormatTableIsNotReadForItsTestFlag(t *testing.T) {
	for _, format := range []int{tableFormat - 1, tableFormat + 1} {
		tbl, added := startTable(t)
		tbl.format = format
		withTable(t, tbl)
		out := quiet(t)
		r := start(env(nil), out, []string{"x.test", "-test.fuzzworker"})
		if r != nil || *added != 0 || !strings.Contains(printed(t, out), "otherlode: error:") {
			t.Errorf("format %d: run %v, hooks added %d, printed %q", format, r, *added, printed(t, out))
		}
	}
}

func TestExitHookStopsTheScheduledSender(t *testing.T) {
	sink, clock := &fakeSink{}, int64(1000)
	r, _ := finalRun(t, sink, &clock)
	stops := 0
	r.stopSending = func() { stops++ }
	r.exitHook()
	if stops != 1 || !r.exiting.Load() {
		t.Fatalf("stops %d exiting %v", stops, r.exiting.Load())
	}
}

func TestDeliveryWarningsAreHeldBackWhenQuietAndAtExit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*run)
		want  int
	}{
		{"loud", func(*run) {}, 2},
		{"quiet", func(r *run) { r.quiet = true }, 0},
		{"exiting", func(r *run) { r.exiting.Store(true) }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink, clock := &fakeSink{fail: []error{outage, outage}}, int64(1000)
			r, counters := finalRun(t, sink, &clock)
			counters[0][0] = 1
			var warned []string
			r.warn = func(s string) { warned = append(warned, s) }
			tc.setup(r)
			r.flush()
			if len(warned) != tc.want {
				t.Fatalf("warned %q", warned)
			}
		})
	}
}

func TestStartIsQuietAboutDeliveryOnlyInATestBinaryWithNoExportURL(t *testing.T) {
	for _, tc := range []struct {
		test string
		env  map[string]string
		want bool
	}{
		{"example.com/a", nil, true},
		{"example.com/a", map[string]string{"OTHERLODE_EXPORT_URL": "http://127.0.0.1:1"}, false},
		{"", nil, false},
	} {
		tbl, _ := startTable(t)
		tbl.test = tc.test
		withTable(t, tbl)
		r := start(env(tc.env), quiet(t), []string{"x"})
		if r == nil || r.quiet != tc.want {
			t.Errorf("test %q env %v: quiet %v, want %v", tc.test, tc.env, r != nil && r.quiet, tc.want)
		}
	}
}

func TestATestBinaryWithNoTableStaysOffAndPrintsNothing(t *testing.T) {
	old := readBuildInfo
	t.Cleanup(func() { readBuildInfo = old })
	for _, tc := range []struct {
		path      string
		wantError bool
	}{
		{"example.com/shop.test", false},
		{"example.com/shop", true},
	} {
		readBuildInfo = func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Path: tc.path}, true }
		withTable(t, linkedTable{})
		out := quiet(t)
		if r := start(env(nil), out, []string{"x"}); r != nil {
			t.Errorf("%s: run %v", tc.path, r)
		}
		if got := strings.Contains(printed(t, out), "not built with otherlode-go"); got != tc.wantError {
			t.Errorf("%s: printed %q", tc.path, printed(t, out))
		}
	}
}

func TestAFuzzWorkerFlagCountsOnlyWhereTheFlagParserReads(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"x.test", "-test.fuzzworker"}, true},
		{[]string{"x.test", "-test.run=X", "-test.fuzzworker", "arg"}, true},
		{[]string{"x.test", "-test.run=X", "--", "-test.fuzzworker"}, false},
		{[]string{"x.test", "arg", "-test.fuzzworker"}, false},
		{[]string{"x.test"}, false},
		{nil, false},
	} {
		if got := fuzzWorker(tc.args); got != tc.want {
			t.Errorf("%q: got %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestExitHookWarnsWhenNoReportOfTheRunWasAccepted(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	refusal := &sendError{msg: "unexpected status 401 from http://c/x", refused: true}
	const failed = "no report from this run was accepted; the final one failed: "
	for _, tc := range []struct {
		name  string
		setup func(*run, *fakeSink)
		want  string
	}{
		{"accepted", func(*run, *fakeSink) {}, ""},
		{"manifest refused", func(_ *run, s *fakeSink) { s.fail = []error{refusal} }, failed + refusal.msg},
		{"counts refused after the manifest", func(_ *run, s *fakeSink) { s.fail = []error{nil, refusal} }, ""},
		{"refused after an accepted flush", func(r *run, s *fakeSink) {
			r.flush()
			s.fail = []error{refusal}
		}, ""},
		{"refused in a quiet test binary", func(r *run, s *fakeSink) { r.quiet, s.fail = true, []error{refusal} }, ""},
		{"refused once attached", func(r *run, s *fakeSink) {
			r.attached.Store(true)
			s.fail = []error{refusal}
		}, ""},
		{"panicked", func(r *run, _ *fakeSink) { r.send = func(string, []byte) error { panic("boom") } }, failed + "flush failed: boom"},
		{"no answer", func(r *run, _ *fakeSink) {
			r.finalWait = 200 * time.Millisecond
			r.send = func(string, []byte) error { <-block; return nil }
		}, "no report from this run was accepted; the final one had no answer within 200ms"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink, clock := &fakeSink{}, int64(1000)
			r, counters := finalRun(t, sink, &clock)
			counters[0][0] = 1
			var warned []string
			r.exitWarn = func(s string) { warned = append(warned, s) }
			tc.setup(r, sink)
			go r.loop(time.Hour)
			r.exitHook()
			if got := strings.Join(warned, "|"); got != tc.want {
				t.Errorf("warned %q, want %q", got, tc.want)
			}
		})
	}
}
