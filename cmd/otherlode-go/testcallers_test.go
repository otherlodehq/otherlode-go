package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

const (
	tcMod   = "example.com/tcallers"
	tcShop  = tcMod + "/shop"
	tcRules = "OTHERLODE_INCLUDE_PACKAGES=" + tcShop
	tcSvc   = tcShop + ".Service"
	tcFile  = tcShop + "/shop.go"
)

func tcRun(t *testing.T, dir, rules string) []payload {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "shop.test")
	buildWith(t, dir, []string{rules}, "test", "-c", "-o", bin, "./shop")
	col, url := newCollector(t)
	res := runBin(t, bin, trEnv(url), "-test.count=1", "-test.bench=.", "-test.benchtime=1x")
	if res.code != 0 {
		t.Fatalf("the test binary exited %d\n%s", res.code, res.out)
	}
	return col.snapshot()
}

func callersOf(locs map[probeKey]pbtest.Msg) map[probeKey][]probeKey {
	out := map[probeKey][]probeKey{}
	for caller, l := range locs {
		for _, e := range l.Msgs(14) {
			if e.Uint(4) == 0 {
				k := probeKey{e.Str(1), e.Str(2)}
				out[k] = append(out[k], caller)
			}
		}
	}
	return out
}

func callerClasses(callers []probeKey) []string {
	var out []string
	for _, c := range callers {
		out = append(out, c.class)
	}
	return out
}

func isTestClass(class string) bool {
	return strings.HasSuffix(class, "_test.go") || strings.HasPrefix(class, tcShop+"_test/")
}

func TestTestFilesSendEdgesFromTheirEntryProbes(t *testing.T) {
	got := tcRun(t, fixture(t, "tcallers"), tcRules)
	hits, locs, complete := hitsAfterFirstComplete(got)
	if !complete {
		t.Fatalf("no complete flush; %d payloads", len(got))
	}
	callers := callersOf(locs)
	for _, c := range []struct {
		what         string
		target       probeKey
		callerClass  string
		callerMethod string
	}{
		{"an internal test file", probeKey{tcSvc, "CalledByInternal"}, tcShop + "/service_test.go", "TestInternal"},
		{"a t.Run closure", probeKey{tcSvc, "CalledBySubtest"}, tcShop + "/service_test.go", "TestSubtest.func1"},
		{"an external test package", probeKey{tcSvc, "CalledByExternal"}, tcShop + "_test/ext_test.go", "TestExternal"},
		{"export_test.go, a function", probeKey{tcFile, "CalledByExport"}, tcShop + "/export_test.go", "CallExport"},
		{"TestMain", probeKey{tcFile, "CalledByMain"}, tcShop + "/main_test.go", "TestMain"},
		{"a benchmark", probeKey{tcFile, "CalledByBenchmark"}, tcShop + "/bench_test.go", "BenchmarkCalled"},
		{"an example", probeKey{tcFile, "CalledByExample"}, tcShop + "_test/example_test.go", "ExampleCalledByExample"},
		{"a fuzz target", probeKey{tcFile, "CalledByFuzz"}, tcShop + "/fuzz_test.go", "FuzzCalled.func1"},
		{"httptest.NewServer(h)", probeKey{tcSvc, "ServeHTTP"}, tcShop + "_test/ext_test.go", "TestHTTP"},
		{"a method a test file declares on a production type", probeKey{tcSvc, "CalledByExportMethod"}, tcSvc, "OnlyInTests"},
	} {
		if !slices.Contains(callers[c.target], probeKey{c.callerClass, c.callerMethod}) {
			t.Errorf("%s: %s %s has callers %v, want %s %s", c.what, c.target.class, c.target.method, callers[c.target], c.callerClass, c.callerMethod)
		}
	}
	for _, k := range []probeKey{{tcShop + "/service_test.go", "TestInternal"}, {tcShop + "_test/ext_test.go", "TestExternal"}, {tcShop + "/bench_test.go", "BenchmarkCalled"}} {
		if hits[k] == 0 {
			t.Errorf("the entry probe of %s %s has no hit", k.class, k.method)
		}
	}
	if _, ok := locs[probeKey{tcSvc, "OnlyInTests"}]; !ok {
		t.Errorf("a method a test file declares on Service is no probe of Service")
	}
	if cs := callers[probeKey{tcFile, "ThroughAlias"}]; len(cs) != 0 {
		t.Errorf("a call through an export_test.go variable named a caller: %v", cs)
	}
	if s := skippedClasses(got); len(s) != 0 {
		t.Errorf("skipped %v", s)
	}
}

func TestTestFilesGetNoBranchSites(t *testing.T) {
	got := tcRun(t, fixture(t, "tcallers"), tcRules)
	_, locs, _ := hitsAfterFirstComplete(got)
	if _, ok := locs[probeKey{tcShop + ".fakeStore", "Put"}]; !ok {
		t.Fatalf("the test file's own type has no entry probe")
	}
	branches, _ := branchProbesAndHits(got)
	classes := map[string]bool{}
	for k := range branches {
		classes[k.class] = true
	}
	if len(classes) != 1 || !classes[tcSvc] {
		t.Errorf("classes with branch probes %v, want only %s", classes, tcSvc)
	}
}

func TestARuleOnAPackageWeavesItsExternalTestPackageAndNotASiblingWithTheSamePrefix(t *testing.T) {
	got := tcRun(t, fixture(t, "tcallers"), tcRules)
	_, locs, _ := hitsAfterFirstComplete(got)
	var external, sibling bool
	for k := range locs {
		external = external || strings.HasPrefix(k.class, tcShop+"_test/")
		sibling = sibling || strings.HasPrefix(k.class, tcMod+"/shopx")
	}
	if !external || sibling {
		t.Errorf("external test package woven: %v; sibling shopx woven: %v", external, sibling)
	}

	got = tcRun(t, fixture(t, "tcallers"), "OTHERLODE_INCLUDE_PACKAGES="+tcMod+"/shopx")
	_, locs, _ = hitsAfterFirstComplete(got)
	var classes []string
	for k := range locs {
		classes = append(classes, k.class)
	}
	if len(classes) != 1 || classes[0] != tcMod+"/shopx/shopx.go" {
		t.Errorf("rules on a sibling wove %v", classes)
	}
}

func TestANonTestBuildOfAFixtureWithTestFilesReportsNoTestFileClass(t *testing.T) {
	dir := fixture(t, "tcallers")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + tcMod}, "build", "-o", "app", "./cmd/app")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	_, locs, _ := hitsAfterFirstComplete(got)
	var keys []string
	for k := range locs {
		keys = append(keys, k.class+" "+k.method)
	}
	slices.Sort(keys)
	want := []string{
		tcMod + "/cmd/app/main.go main",
		tcFile + " CalledByBenchmark",
		tcFile + " CalledByExample",
		tcFile + " CalledByExport",
		tcFile + " CalledByFuzz",
		tcFile + " CalledByMain",
		tcFile + " New",
		tcFile + " ThroughAlias",
		tcSvc + " CalledByExportMethod",
		tcSvc + " CalledByExternal",
		tcSvc + " CalledByInternal",
		tcSvc + " CalledBySubtest",
		tcSvc + " ServeHTTP",
	}
	slices.Sort(want)
	if !slices.Equal(keys, want) {
		t.Errorf("probes:\n got %q\nwant %q", keys, want)
	}
	branches, _ := branchProbesAndHits(got)
	if len(branches) == 0 {
		t.Error("production code lost its branch sites")
	}
	for k := range branches {
		if k.class != tcSvc {
			t.Errorf("branch probe in %s", k.class)
		}
	}
	if s := skippedClasses(got); len(s) != 0 {
		t.Errorf("skipped %v", s)
	}
}

func tcWrite(t *testing.T, dir, rel, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestATestFileTheWeaveCannotTakeIsSkippedAndTheBuildStillPasses(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		skipped  map[string]string
		external bool
		helper   string
	}{
		{"internal //line", map[string]string{
			"lined_test.go": "//line generated.go:1\npackage shop\n\nfunc linedHelper() int { return 1 }\n",
		}, map[string]string{tcShop + "/lined_test.go": "//line"}, false, "linedHelper"},
		{"internal otherlode_ identifier", map[string]string{
			"reserved_test.go": "package shop\n\nvar otherlode_x = 1\n\nfunc reservedHelper() int { return otherlode_x }\n",
		}, map[string]string{tcShop + "/reserved_test.go": "otherlode_x"}, false, "reservedHelper"},
		{"external //line", map[string]string{
			"lined_ext_test.go": "//line generated.go:1\npackage shop_test\n\nfunc linedHelper() int { return 1 }\n",
		}, map[string]string{
			tcShop + "_test/lined_ext_test.go": "//line",
			tcShop + "_test/ext_test.go":       "not woven",
			tcShop + "_test/example_test.go":   "not woven",
		}, true, ""},
		{"external otherlode_ identifier", map[string]string{
			"reserved_ext_test.go": "package shop_test\n\nvar otherlode_y = 1\n",
		}, map[string]string{
			tcShop + "_test/reserved_ext_test.go": "otherlode_y",
			tcShop + "_test/ext_test.go":          "not woven",
			tcShop + "_test/example_test.go":      "not woven",
		}, true, ""},
		{"external declaration of the generated names", map[string]string{
			"reserved_ext_test.go": "package shop_test\n\nvar otherlode_m = 1\n\nvar otherlode_c = 2\n",
		}, map[string]string{
			tcShop + "_test/reserved_ext_test.go": "otherlode_",
			tcShop + "_test/ext_test.go":          "not woven",
			tcShop + "_test/example_test.go":      "not woven",
		}, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := fixture(t, "tcallers")
			for name, src := range c.files {
				tcWrite(t, filepath.Join(dir, "shop"), name, src)
			}
			if !c.external {
				tcWrite(t, filepath.Join(dir, "shop"), "uses_test.go",
					"package shop\n\nimport \"testing\"\n\nfunc TestUses(t *testing.T) {\n\tif "+c.helper+"() != 1 {\n\t\tt.Fatal(\"helper\")\n\t}\n}\n")
			}
			if out, err := runIn(dir, goEnv(), "go", "test", "-count=1", "./shop"); err != nil {
				t.Fatalf("plain go test: %v\n%s", err, out)
			}
			got := tcRun(t, dir, tcRules)
			skipped := skippedClasses(got)
			if len(skipped) != len(c.skipped) {
				t.Errorf("skipped %v, want the classes of %v", skipped, c.skipped)
			}
			for class, why := range c.skipped {
				if !strings.Contains(skipped[class], why) {
					t.Errorf("skipped[%s] = %q, want it to say %q", class, skipped[class], why)
				}
			}
			for class := range skipped {
				if !strings.HasSuffix(class, "_test.go") {
					t.Errorf("a skip names %s, which is no test file", class)
				}
			}
			hits, locs, complete := hitsAfterFirstComplete(got)
			if !complete {
				t.Fatal("no complete flush")
			}
			if hits[probeKey{tcSvc, "CalledByInternal"}] == 0 && hits[probeKey{tcFile, "New"}] == 0 {
				t.Errorf("production probes were not hit: %v", hits)
			}
			branches, _ := branchProbesAndHits(got)
			if len(branches) == 0 {
				t.Error("production code lost its branch sites")
			}
			callers := callersOf(locs)
			internal := slices.Contains(callerClasses(callers[probeKey{tcSvc, "CalledByInternal"}]), tcShop+"/service_test.go")
			external := slices.Contains(callerClasses(callers[probeKey{tcSvc, "CalledByExternal"}]), tcShop+"_test/ext_test.go")
			if !internal {
				t.Errorf("the internal test files are no longer woven: %v", callers[probeKey{tcSvc, "CalledByInternal"}])
			}
			if external == c.external {
				t.Errorf("external test package woven: %v, want %v", external, !c.external)
			}
		})
	}
}

func TestAPlainPackageNamedLikeAnExternalTestPackageStillLinks(t *testing.T) {
	dir := fixture(t, "tcallers")
	for _, f := range []string{"ext_test.go", "example_test.go"} {
		if err := os.Remove(filepath.Join(dir, "shop", f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "shop_test"), 0o755); err != nil {
		t.Fatal(err)
	}
	tcWrite(t, filepath.Join(dir, "shop_test"), "helper.go", "package helper\n\nvar otherlode_cache = 1\n\nfunc One() int { return otherlode_cache }\n")
	tcWrite(t, filepath.Join(dir, "shop"), "helper_test.go",
		"package shop\n\nimport (\n\t\"testing\"\n\n\thelper \""+tcShop+"_test\"\n)\n\nfunc TestHelper(t *testing.T) {\n\tif helper.One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n")
	if out, err := runIn(dir, goEnv(), "go", "test", "-count=1", "./shop"); err != nil {
		t.Fatalf("plain go test: %v\n%s", err, out)
	}
	buildWith(t, dir, []string{tcRules}, "test", "-count=1", "./shop")
}

func TestRulesThatLeaveOutTheExternalTestPackageStillLink(t *testing.T) {
	dir := fixture(t, "tcallers")
	for _, rules := range [][]string{
		{"OTHERLODE_INCLUDE_PACKAGES=" + tcMod, "OTHERLODE_EXCLUDE_PACKAGES=" + tcShop},
		{"OTHERLODE_INCLUDE_PACKAGES=" + tcShop + "_test"},
		{"OTHERLODE_INCLUDE_PACKAGES=" + tcShop + "," + tcShop + "_test", "OTHERLODE_EXCLUDE_PACKAGES=" + tcShop},
	} {
		t.Run(strings.Join(rules, " "), func(t *testing.T) {
			buildWith(t, dir, rules, "test", "-count=1", "./shop")
		})
	}
}

func TestAnExternalTestFileWithACommaInItsNameBuilds(t *testing.T) {
	dir := fixture(t, "tcallers")
	tcWrite(t, filepath.Join(dir, "shop"), "a,b_test.go", "package shop_test\n\nimport \"testing\"\n\nfunc TestComma(t *testing.T) {}\n")
	if out, err := runIn(dir, goEnv(), "go", "test", "-count=1", "./shop"); err != nil {
		t.Fatalf("plain go test: %v\n%s", err, out)
	}
	buildWith(t, dir, []string{tcRules}, "test", "-count=1", "./shop")
}

func TestAnExternalTestPackageTheListingMissesFailsTheLink(t *testing.T) {
	for _, c := range []struct{ name, extra string }{
		{"woven", ""},
		{"skipped", "package shop_test\n\nvar otherlode_z = 1\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := fixture(t, "tcallers")
			for _, f := range []string{"ext_test.go", "example_test.go"} {
				src, err := os.ReadFile(filepath.Join(dir, "shop", f))
				if err != nil {
					t.Fatal(err)
				}
				tcWrite(t, filepath.Join(dir, "shop"), f, "//go:build x\n\n"+string(src))
			}
			if c.extra != "" {
				tcWrite(t, filepath.Join(dir, "shop"), "res_test.go", "//go:build x\n\n"+c.extra)
			}
			out, err := runIn(dir, goEnv(tcRules), "go", "test", "-tags=x", "-toolexec="+toolBin, "-c", "-o", filepath.Join(t.TempDir(), "shop.test"), "./shop")
			if err == nil || !strings.Contains(out, tcShop+"_test") || !strings.Contains(out, "did not list it") {
				t.Fatalf("want the link to fail on %s_test, got %v\n%s", tcShop, err, out)
			}
		})
	}
}

func TestATestFileWithALineBreakInItsNameIsSkipped(t *testing.T) {
	for _, pkg := range []string{"shop", "shop_test"} {
		t.Run(pkg, func(t *testing.T) {
			dir := fixture(t, "tcallers")
			tcWrite(t, filepath.Join(dir, "shop"), "nl\nb_test.go", "package "+pkg+"\n\nimport \"testing\"\n\nfunc TestBreak(t *testing.T) {}\n")
			if out, err := runIn(dir, goEnv(), "go", "test", "-count=1", "./shop"); err != nil {
				t.Fatalf("plain go test: %v\n%s", err, out)
			}
			buildWith(t, dir, []string{tcRules}, "test", "-count=1", "./shop")
		})
	}
}

func TestAnOverlaidExternalTestFileIsATestFileWhateverItsName(t *testing.T) {
	dir := fixture(t, "tcallers")
	ov := filepath.Join(t.TempDir(), "ov.go")
	tcWrite(t, filepath.Dir(ov), "ov.go", "package shop_test\n\nimport \"testing\"\n\nvar otherlode_z = 1\n\nfunc TestOverlay(t *testing.T) { _ = otherlode_z }\n")
	cfg := filepath.Join(t.TempDir(), "overlay.json")
	tcWrite(t, filepath.Dir(cfg), "overlay.json", `{"Replace":{"`+filepath.Join(dir, "shop", "ext_test.go")+`":"`+ov+`"}}`)
	buildWith(t, dir, []string{tcRules}, "test", "-overlay="+cfg, "-count=1", "./shop")
}
