package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const edgesSetting = "OTHERLODE_CALL_EDGES_RECORDED=true"
const edgesWarning = "otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: "

func runWithSetting(t *testing.T, dir string, extra ...string) (string, []payload) {
	t.Helper()
	col, url := newCollector(t)
	out, err := runIn(dir, appEnv(url, extra...), filepath.Join(dir, "app"))
	if err != nil {
		t.Fatalf("running the app: %v\n%s", err, out)
	}
	return out, col.snapshot()
}

func manifestsOf(t *testing.T, got []payload) []payload {
	t.Helper()
	var out []payload
	for _, p := range got {
		if p.path == "/v1/otherlode/manifest" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		t.Fatal("no manifest arrived")
	}
	return out
}

func TestABuiltBinaryWithTheSettingOnAndAPassingGateSetsTheSignalOnEveryManifest(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod, "")
	out, got := runWithSetting(t, dir, edgesSetting)
	if gateLine(t, out) != "pass" || strings.Contains(out, "warning") {
		t.Fatalf("output %q", out)
	}
	for i, m := range manifestsOf(t, got) {
		if m.msg.Uint(28) != 1 {
			t.Errorf("manifest %d does not set call_edges_recorded", i)
		}
	}
}

func TestABuiltBinaryWithTheSettingOffSendsNoSignalAndPrintsNothing(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod, "")
	for _, extra := range [][]string{nil, {"OTHERLODE_CALL_EDGES_RECORDED=false"}} {
		out, got := runWithSetting(t, dir, extra...)
		if strings.Contains(out, "warning") {
			t.Errorf("output %q", out)
		}
		for _, m := range manifestsOf(t, got) {
			if m.msg.Has(28) {
				t.Errorf("setting %v: a manifest sets call_edges_recorded", extra)
			}
		}
	}
}

func TestABuiltBinaryWithTheSettingOnAndAFailingGateWarnsOnceAndSendsNoSignal(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, strings.Join([]string{gateMod + "/s", gateMod + "/r", gateMod + "/q", gateMod + "/x"}, ","), "")
	out, got := runWithSetting(t, dir, edgesSetting)
	want := edgesWarning + "a package outside the include rules imports one inside them: " + gateMod + "/cmd/app\n"
	if strings.Count(out, want) != 1 || strings.Count(out, "warning") != 1 {
		t.Errorf("output %q, want one %q", out, want)
	}
	for _, m := range manifestsOf(t, got) {
		if m.msg.Has(28) {
			t.Error("a manifest sets call_edges_recorded")
		}
	}

	env := goEnv("OTHERLODE_INCLUDE_PACKAGES="+gateMod, "OTHERLODE_EXCLUDE_PACKAGES=", "OTHERLODE_GO_LIST_FLAGS=", "OTHERLODE_GO_OVERLAY=")
	if o, err := runIn(dir, env, "go", "build", "-toolexec="+toolBin, "-o", "app", "./cmd/app"); err != nil {
		t.Fatalf("go build: %v\n%s", err, o)
	}
	out, got = runWithSetting(t, dir, edgesSetting)
	want = edgesWarning + "the build did not run through the otherlode-go command\n"
	if strings.Count(out, want) != 1 || strings.Count(out, "warning") != 1 {
		t.Errorf("output %q, want one %q", out, want)
	}
	for _, m := range manifestsOf(t, got) {
		if m.msg.Has(28) {
			t.Error("a manifest sets call_edges_recorded")
		}
	}
}

func TestATestBinaryWithTheSettingOnSendsNoSignalAndPrintsNothingAboutIt(t *testing.T) {
	dir := fixture(t, "gate")
	col, url := newCollector(t)
	out := buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + gateMod + "/x", "OTHERLODE_EXPORT_URL=" + url, edgesSetting}, "test", "-count=1", "-v", "./x")
	if strings.Contains(out, "OTHERLODE_CALL_EDGES_RECORDED") {
		t.Errorf("output %q", out)
	}
	for _, m := range manifestsOf(t, col.snapshot()) {
		if m.msg.Has(28) {
			t.Error("a manifest sets call_edges_recorded")
		}
	}
}
