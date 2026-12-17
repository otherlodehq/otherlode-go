package otherlode

import (
	"slices"
	"strings"
	"testing"
)

const wantWarning = "OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: "

func recordedRun(t *testing.T, change func(*linkedTable), requested bool) (*run, *fakeSink, *[]string) {
	t.Helper()
	a := pkg(pkgA, fileClass(pkgA+"/a.go", method("run", "func()", callTo(pkgB, "F")), method("other", "func()")))
	b := pkg(pkgB, fileClass(pkgB+"/b.go", method("F", "func()"), method("G", "func()")))
	tbl := tableOf(t, entry(a, true), entry(b, true))
	tbl.wrapped = true
	if change != nil {
		change(tbl)
	}
	sink := &fakeSink{}
	warned := new([]string)
	r := newRun(tbl, resource{serviceName: "m", runID: "r"}, sink.send, func() int64 { return 7 }, func(s string) { *warned = append(*warned, s) }, listingBuild())
	r.applyCallEdgesRecorded(requested)
	return r, sink, warned
}

func manifests(sink *fakeSink) []sent {
	var out []sent
	for _, s := range sink.take() {
		if s.path == manifestPath {
			out = append(out, s)
		}
	}
	return out
}

func TestAPassingGateWithTheSettingOnSetsTheSignalOnEveryManifest(t *testing.T) {
	r, sink, warned := recordedRun(t, nil, true)
	r.maxProbes = 1
	r.flush()
	got := manifests(sink)
	if len(got) < 2 {
		t.Fatalf("%d manifests, want several chunks", len(got))
	}
	for i, m := range got {
		if m.msg.Uint(28) != 1 {
			t.Errorf("manifest %d does not set call_edges_recorded", i)
		}
	}
	if len(*warned) != 0 {
		t.Errorf("warned %q", *warned)
	}
}

func TestAManifestWithNoClassesSetsTheSignalToo(t *testing.T) {
	r, sink, _ := recordedRun(t, nil, true)
	if err := r.sendManifest(chunk{}, 7); err != nil {
		t.Fatal(err)
	}
	got := manifests(sink)
	if len(got) != 1 || len(got[0].msg.Msgs(3)) != 0 || got[0].msg.Uint(28) != 1 {
		t.Errorf("manifests %v", got)
	}
}

func TestTheBaseSizeOfAManifestCountsTheSignalWhetherOrNotItIsSet(t *testing.T) {
	off, _, _ := recordedRun(t, nil, false)
	on, _, _ := recordedRun(t, nil, true)
	if on.baseBytes(true, true) != off.baseBytes(true, true) {
		t.Errorf("base bytes %d on, %d off", on.baseBytes(true, true), off.baseBytes(true, true))
	}
}

func TestTheSettingOffSetsNoSignalAndPrintsNothing(t *testing.T) {
	for name, change := range map[string]func(*linkedTable){
		"a passing gate": nil,
		"a failing gate": func(tbl *linkedTable) { tbl.wrapped = false },
	} {
		r, sink, warned := recordedRun(t, change, false)
		r.flush()
		for _, m := range manifests(sink) {
			if m.msg.Has(28) {
				t.Errorf("%s: a manifest sets call_edges_recorded", name)
			}
		}
		if len(*warned) != 0 {
			t.Errorf("%s: warned %q", name, *warned)
		}
	}
}

func TestAFailingGateWithTheSettingOnLeavesTheSignalUnsetAndWarnsOnceWithEveryReason(t *testing.T) {
	r, sink, warned := recordedRun(t, func(tbl *linkedTable) {
		tbl.wrapped = false
		tbl.overlay = true
		tbl.importers = "example.com/main,example.com/z"
	}, true)
	r.flush()
	for _, m := range manifests(sink) {
		if m.msg.Has(28) {
			t.Error("a manifest sets call_edges_recorded")
		}
	}
	want := wantWarning + "a package outside the include rules imports one inside them: example.com/main, example.com/z; the build used -overlay; the build did not run through the otherlode-go command"
	if !slices.Equal(*warned, []string{want}) {
		t.Errorf("warned %q, want %q", *warned, want)
	}
}

func TestATestBinaryNeverSetsTheSignalAndPrintsNothingAboutIt(t *testing.T) {
	for _, requested := range []bool{true, false} {
		r, sink, warned := recordedRun(t, func(tbl *linkedTable) { tbl.test = pkgA }, requested)
		r.flush()
		for _, m := range manifests(sink) {
			if m.msg.Has(28) {
				t.Errorf("setting %v: a manifest sets call_edges_recorded", requested)
			}
		}
		if len(*warned) != 0 {
			t.Errorf("setting %v: warned %q", requested, *warned)
		}
	}
}

func TestTheGateIsComputedWhateverTheSetting(t *testing.T) {
	r, _, _ := recordedRun(t, func(tbl *linkedTable) { tbl.overlay = true }, false)
	if r.gate.pass || r.gate.String() != "fail: the build used -overlay" {
		t.Errorf("gate %q", r.gate)
	}
}

func TestStartReadsTheSettingFromTheEnvironment(t *testing.T) {
	passing, _ := startTable(t)
	passing.test, passing.wrapped = "", true
	failing := passing
	failing.wrapped = false
	testBinary := passing
	testBinary.test = "example.com/a"
	cases := []struct {
		name    string
		tbl     linkedTable
		env     map[string]string
		set     bool
		printed string
	}{
		{"on and passing", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "true"}, true, ""},
		{"on, spaces and case", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": " TRUE "}, true, ""},
		{"off", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "false"}, false, ""},
		{"unset", passing, nil, false, ""},
		{"empty", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": ""}, false, ""},
		{"on and failing", failing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "true"}, false,
			"otherlode: warning: " + wantWarning + "the build did not run through the otherlode-go command\n"},
		{"off and failing", failing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "false"}, false, ""},
		{"on in a test binary", testBinary, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "true"}, false, ""},
		{"a bad value in a test binary", testBinary, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "yes"}, false, ""},
		{"a bad value", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "yes"}, false,
			"otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED must be true or false, not 'yes', so it stays false\n"},
		{"off agent", passing, map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": "true", "OTHERLODE_ENABLED": "false"}, false, ""},
	}
	for _, tc := range cases {
		withTable(t, tc.tbl)
		out := quiet(t)
		args := []string{"app"}
		if tc.tbl.test != "" {
			args = []string{"x.test"}
		}
		r := start(env(tc.env), out, args)
		if got := printed(t, out); got != tc.printed {
			t.Errorf("%s: printed %q, want %q", tc.name, got, tc.printed)
		}
		if tc.name == "off agent" {
			if r != nil {
				t.Errorf("%s: the agent started", tc.name)
			}
			continue
		}
		if r == nil {
			t.Fatalf("%s: no run", tc.name)
		}
		if r.callEdgesRecorded != tc.set {
			t.Errorf("%s: signal %v, want %v", tc.name, r.callEdgesRecorded, tc.set)
		}
	}
}

func TestTheConfigReadsTheCallEdgesSetting(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
		warns bool
	}{
		{"true", true, false}, {"TRUE", true, false}, {"  True ", true, false},
		{"false", false, false}, {" False", false, false}, {"", false, false},
		{"1", false, true}, {"yes", false, true},
	} {
		c, logs := load(map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": tc.value}, "x")
		if c.callEdgesRecorded != tc.want || (len(logs) == 1) != tc.warns || len(logs) > 1 {
			t.Errorf("%q: setting %v logs %q", tc.value, c.callEdgesRecorded, logs)
		}
		if tc.warns && len(logs) == 1 && !strings.Contains(logs[0], "OTHERLODE_CALL_EDGES_RECORDED must be true or false, not '"+tc.value+"', so it stays false") {
			t.Errorf("%q: warning %q", tc.value, logs[0])
		}
	}
	if c, _ := load(nil, "x"); c.callEdgesRecorded {
		t.Error("the default is true")
	}
	for _, v := range []string{"true", "yes"} {
		if c, logs := loadTest(map[string]string{"OTHERLODE_CALL_EDGES_RECORDED": v}, "x", "example.com/a"); c.callEdgesRecorded || len(logs) != 0 {
			t.Errorf("a test binary with %q: setting %v logs %q", v, c.callEdgesRecorded, logs)
		}
	}
}
