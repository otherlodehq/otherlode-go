package otherlode

import (
	"errors"
	"runtime/debug"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/attach"
)

func TestTheSeamPathsAreTheRuntimesPaths(t *testing.T) {
	if attach.ManifestPath != manifestPath || attach.DeltaPath != deltaPath {
		t.Fatalf("seam %q %q, runtime %q %q", attach.ManifestPath, attach.DeltaPath, manifestPath, deltaPath)
	}
}

func deltaTotals(got []sent) map[[2]int64]int64 {
	out := map[[2]int64]int64{}
	for _, s := range got {
		if s.path != deltaPath {
			continue
		}
		for _, d := range s.msg.Msgs(2) {
			out[[2]int64{d.Int(1), d.Int(2)}] = d.Int(5)
		}
	}
	return out
}

func TestAttachGivesTheSinkTheWholeManifestAndEveryCountAgain(t *testing.T) {
	network, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, network, &clock)
	counters[0][0] = 3
	r.flush()
	if got := network.take(); len(got) != 2 {
		t.Fatalf("network got %d payloads before the attach", len(got))
	}
	counters[0][1] = 2
	stopped := 0
	r.stopSending = func() { stopped++ }
	sink := &fakeSink{}
	if err := r.attach(sink.send); err != nil {
		t.Fatal(err)
	}
	if stopped != 1 {
		t.Errorf("network sender stopped %d times", stopped)
	}
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || got[1].path != deltaPath {
		t.Fatalf("sink got %v", got)
	}
	if n := len(got[0].msg.Msgs(3)); n != 3 {
		t.Errorf("manifest holds %d probes, want 3", n)
	}
	if want := (map[[2]int64]int64{{1, 0}: 3, {1, 1}: 2}); !equalTotals(deltaTotals(got), want) {
		t.Errorf("totals %v, want %v", deltaTotals(got), want)
	}
	if got[1].msg.Uint(8) != 1 || got[1].msg.Msg(1).Uint(11) != 1 {
		t.Errorf("last batch %v", got[1].msg)
	}
	if got[0].msg.Msg(14).Uint(11) != 0 {
		t.Errorf("the manifest says the receiver already confirmed one")
	}

	counters[0][2] = 1
	r.flush()
	r.finalFlush()
	if n := len(network.take()); n != 0 {
		t.Errorf("network got %d payloads after the attach", n)
	}
	more := sink.take()
	if totals := deltaTotals(more); totals[[2]int64{2, 0}] != 1 || len(totals) != 1 {
		t.Errorf("later totals %v", totals)
	}
	if last := more[len(more)-1].msg; last.Uint(4) != 1 {
		t.Errorf("the final flush did not reach the sink")
	}
}

func equalTotals(a, b map[[2]int64]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestAttachAfterFailedNetworkSendsStillGivesTheSinkEverything(t *testing.T) {
	network, clock := &fakeSink{fail: []error{outage, outage, outage}}, int64(1000)
	r, counters := finalRun(t, network, &clock)
	counters[0][0] = 4
	r.flush()
	sink := &fakeSink{}
	if err := r.attach(sink.send); err != nil {
		t.Fatal(err)
	}
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || deltaTotals(got)[[2]int64{1, 0}] != 4 || got[1].msg.Uint(8) != 1 {
		t.Fatalf("sink got %v", got)
	}
	if got[1].msg.Int(7) != 0 {
		t.Errorf("counts still pending: %d", got[1].msg.Int(7))
	}
}

func TestAttachWithNothingCountedStillSendsTheManifestAndACompleteBatch(t *testing.T) {
	clock := int64(1000)
	r, _ := finalRun(t, &fakeSink{}, &clock)
	sink := &fakeSink{}
	if err := r.attach(sink.send); err != nil {
		t.Fatal(err)
	}
	got := sink.take()
	if len(got) != 2 || len(got[0].msg.Msgs(3)) != 3 || len(got[1].msg.Msgs(2)) != 0 || got[1].msg.Uint(8) != 1 {
		t.Fatalf("sink got %v", got)
	}
}

func TestAttachReportsTheSinksFailure(t *testing.T) {
	clock := int64(1000)
	r, _ := finalRun(t, &fakeSink{}, &clock)
	bad := errors.New("cannot decode")
	sink := &fakeSink{fail: []error{bad}}
	if err := r.attach(sink.send); !errors.Is(err, bad) {
		t.Fatalf("attach error %v", err)
	}
}

func TestFlushNowSendsWhatChangedToTheSinkAndReportsItsFailure(t *testing.T) {
	clock := int64(1000)
	r, counters := finalRun(t, &fakeSink{}, &clock)
	sink := &fakeSink{}
	if err := r.attach(sink.send); err != nil {
		t.Fatal(err)
	}
	sink.take()
	counters[0][1] = 7
	if err := r.flushNow(); err != nil {
		t.Fatal(err)
	}
	got := sink.take()
	if len(got) != 1 || deltaTotals(got)[[2]int64{1, 1}] != 7 || got[0].msg.Uint(8) != 1 {
		t.Fatalf("sink got %v", got)
	}
	bad := errors.New("full")
	sink.fail = []error{bad}
	if err := r.flushNow(); !errors.Is(err, bad) {
		t.Fatalf("flush error %v", err)
	}
}

func TestBeginSaysWhyTheRuntimeIsOff(t *testing.T) {
	old := readBuildInfo
	t.Cleanup(func() { readBuildInfo = old })
	readBuildInfo = func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Path: "example.com/a"}, true }
	for _, tc := range []struct {
		name  string
		tbl   func(*linkedTable)
		env   map[string]string
		args  []string
		check string
	}{
		{"disabled", nil, map[string]string{"OTHERLODE_ENABLED": "false"}, nil, "OTHERLODE_ENABLED"},
		{"fuzz worker", nil, nil, []string{"x.test", "-test.fuzzworker"}, "fuzz worker"},
		{"no table", func(l *linkedTable) { *l = linkedTable{} }, nil, nil, "not built with otherlode-go"},
		{"other format", func(l *linkedTable) { l.format = 1 }, nil, nil, "table format"},
		{"no entries", func(l *linkedTable) { l.entries = nil }, nil, nil, "inside the include rules"},
		{"refused url", nil, map[string]string{"OTHERLODE_EXPORT_URL": "ftp://nope"}, nil, "OTHERLODE_EXPORT_URL"},
	} {
		tbl, _ := startTable(t)
		if tc.tbl != nil {
			tc.tbl(&tbl)
		}
		withTable(t, tbl)
		args := tc.args
		if args == nil {
			args = []string{"x"}
		}
		r, why := begin(env(tc.env), quiet(t), args)
		if r != nil || !strings.Contains(why, tc.check) {
			t.Errorf("%s: run %v, reason %q", tc.name, r, why)
		}
	}
	tbl, _ := startTable(t)
	withTable(t, tbl)
	if r, why := begin(env(nil), quiet(t), []string{"x.test"}); r == nil || why != "" {
		t.Errorf("a running agent: run %v, reason %q", r, why)
	}
}

func TestBeginSaysWhyStartingFailed(t *testing.T) {
	tbl, _ := startTable(t)
	tbl.exit = func(func()) { panic("boom") }
	withTable(t, tbl)
	if r, why := begin(env(nil), quiet(t), []string{"x.test"}); r != nil || !strings.Contains(why, "boom") {
		t.Errorf("run %v, reason %q", r, why)
	}
}

func TestTheRuntimeRegistersItselfWithTheSeam(t *testing.T) {
	rt, why := attach.Get()
	if rt != nil || !strings.Contains(why, "not built with otherlode-go") {
		t.Fatalf("runtime %v, reason %q", rt, why)
	}
}

func TestAFlushCutOffByTheAttachPrintsNothing(t *testing.T) {
	network, clock := &fakeSink{}, int64(1000)
	r, counters := finalRun(t, network, &clock)
	counters[0][0] = 1
	var warned []string
	r.warn = func(s string) { warned = append(warned, s) }
	stopped := &sendError{msg: "sending stopped"}
	r.stopSending = func() {
		network.fail = []error{stopped, stopped, stopped}
		r.safeFlush()
	}
	if err := r.attach((&fakeSink{}).send); err != nil {
		t.Fatal(err)
	}
	if len(warned) != 0 {
		t.Fatalf("warnings %q", warned)
	}
}

func TestTwoStartsWithAPinnedInstanceHaveTwoRunIDs(t *testing.T) {
	tbl, _ := startTable(t)
	tbl.test = ""
	withTable(t, tbl)
	pinned := env(map[string]string{"OTHERLODE_SERVICE_INSTANCE_ID": "i-1"})
	first, second := start(pinned, quiet(t), []string{"app"}), start(pinned, quiet(t), []string{"app"})
	if first == nil || second == nil || first.res.instanceID != "i-1" || second.res.instanceID != "i-1" {
		t.Fatalf("runs %v %v", first, second)
	}
	if first.res.runID == "" || first.res.runID == second.res.runID {
		t.Fatalf("run ids %q and %q", first.res.runID, second.res.runID)
	}
}

func TestEveryPayloadNamesTheAgentVersion(t *testing.T) {
	old := readBuildInfo
	t.Cleanup(func() { readBuildInfo = old })
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Path: "example.com/a", Deps: []*debug.Module{{Path: modulePath, Version: "v0.4.0"}}}, true
	}
	tbl, _ := startTable(t)
	withTable(t, tbl)
	r := start(env(nil), quiet(t), []string{"x.test"})
	if r == nil {
		t.Fatal("no run")
	}
	sink := &fakeSink{}
	r.send, r.quiet = sink.send, false
	r.flush()
	got := sink.take()
	if len(got) != 2 || got[0].path != manifestPath || got[1].path != deltaPath {
		t.Fatalf("sent %v", got)
	}
	for i, res := range []int{14, 1} {
		if v := got[i].msg.Msg(res).Str(8); v != "v0.4.0" {
			t.Errorf("%s names agent version %q", got[i].path, v)
		}
	}
}

func TestARulesSettingThatDiffersFromTheBuildsWarns(t *testing.T) {
	for _, key := range []string{"OTHERLODE_INCLUDE_PACKAGES", "OTHERLODE_EXCLUDE_PACKAGES"} {
		t.Run(key, func(t *testing.T) {
			tbl, _ := startTable(t)
			tbl.include, tbl.exclude = "example.com/a", "example.com/a/gen"
			withTable(t, tbl)
			t.Setenv("OTHERLODE_INCLUDE_PACKAGES", tbl.include)
			t.Setenv("OTHERLODE_EXCLUDE_PACKAGES", tbl.exclude)
			t.Setenv(key, "example.com/other")
			out := quiet(t)
			start(env(nil), out, []string{"x.test"})
			want := "otherlode: warning: " + key + " is 'example.com/other' here but '"
			if got := printed(t, out); strings.Count(got, "only the build's rules apply") != 1 || !strings.Contains(got, want) {
				t.Errorf("printed %q", got)
			}
		})
	}
}
