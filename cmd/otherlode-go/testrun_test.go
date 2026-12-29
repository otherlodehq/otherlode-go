package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

const (
	trRule     = "OTHERLODE_INCLUDE_PACKAGES=example.com/testrun"
	trPackage  = "example.com/testrun"
	trUserMain = "example.com/testrun/usermain"
	addProbe   = "Add"
)

var (
	trMu   sync.Mutex
	trDir  string
	trBins = map[string]string{}
)

func testrunDir(t *testing.T) string {
	t.Helper()
	trMu.Lock()
	defer trMu.Unlock()
	if trDir == "" {
		dst := filepath.Join(workDir, "testrun-fixture")
		if err := os.CopyFS(dst, os.DirFS(filepath.Join("testdata", "testrun"))); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(filepath.Join(dst, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", repoRoot)
		f.Close()
		trDir = dst
	}
	return trDir
}

func trBuild(t *testing.T, tool, sub string, args ...string) (string, string) {
	t.Helper()
	dir := testrunDir(t)
	key := tool + " " + sub + " " + strings.Join(args, " ")
	trMu.Lock()
	defer trMu.Unlock()
	if bin, ok := trBins[key]; ok {
		parts := strings.SplitN(bin, "\x00", 2)
		return parts[0], parts[1]
	}
	bin := filepath.Join(workDir, fmt.Sprintf("trbin%d", len(trBins)))
	full := append([]string{"-o", bin}, args...)
	cmd := exec.Command(tool, append([]string{sub}, full...)...)
	cmd.Dir, cmd.Env = dir, goEnv(trRule)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("otherlode-go %v: %v\n%s", full, err, out)
	}
	trBins[key] = bin + "\x00" + string(out)
	return bin, string(out)
}

func testBin(t *testing.T, pkg string, flags ...string) string {
	t.Helper()
	bin, _ := trBuild(t, toolBin, "test", append(append([]string{"-c"}, flags...), pkg)...)
	return bin
}

func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OTHERLODE_") && !strings.HasPrefix(kv, "OTEL_") && !strings.HasPrefix(kv, "TR_") {
			env = append(env, kv)
		}
	}
	return env
}

func trEnv(url string, extra ...string) []string {
	return append(append(cleanEnv(), "OTHERLODE_EXPORT_URL="+url, "OTHERLODE_FLUSH_INTERVAL_SECONDS=300"), extra...)
}

type outcome struct {
	out  string
	code int
	took time.Duration
}

func runBin(t *testing.T, bin string, env []string, args ...string) outcome {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env, cmd.Dir = env, t.TempDir()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	err := cmd.Run()
	res := outcome{out: out.String(), took: time.Since(start)}
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		res.code = ee.ExitCode()
	}
	return res
}

func (c *collector) snapshot() []payload {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]payload(nil), c.got...)
}

func resourceOf(p payload) pbtest.Msg {
	if p.path == "/v1/otherlode/manifest" {
		return p.msg.Msg(14)
	}
	return p.msg.Msg(1)
}

func refusingURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return "http://" + addr
}

func blackholeURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		l.Close()
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
	})
	return "http://" + l.Addr().String()
}

func finalFlushes(got []payload) []payload {
	var out []payload
	for _, p := range got {
		if p.path == "/v1/otherlode/deltas" && p.msg.Uint(4) == 1 {
			out = append(out, p)
		}
	}
	return out
}

func TestTestBinaryReportsAsATestRunWhateverTheEnvironmentSays(t *testing.T) {
	bin := testBin(t, ".")
	col, url := newCollector(t)
	res := runBin(t, bin, trEnv(url, "TR_CASE=pass", "OTHERLODE_TEST_RUN=false"))
	if res.code != 0 || !strings.Contains(res.out, "PASS") {
		t.Fatalf("run: %+v", res)
	}
	got := col.snapshot()
	if len(got) < 3 {
		t.Fatalf("%d payloads", len(got))
	}
	for _, p := range got {
		if r := resourceOf(p); r.Uint(7) != 1 || r.Str(1) != "testrun.test" {
			t.Errorf("%s resource: test_run %d service %q", p.path, r.Uint(7), r.Str(1))
		}
	}
}

func TestBinaryBuiltAsATestIsFlaggedByItsMainAndNotByItsName(t *testing.T) {
	col, url := newCollector(t)
	res := runBin(t, testBin(t, "."), trEnv(url, "TR_CASE=pass"))
	if res.code != 0 || len(col.snapshot()) == 0 {
		t.Fatalf("a test binary named without .test: %+v, %d payloads", res, len(col.snapshot()))
	}
	for _, p := range col.snapshot() {
		if resourceOf(p).Uint(7) != 1 {
			t.Fatalf("test binary without a .test name sent a production run: %v", p.msg)
		}
	}

	named := filepath.Join(workDir, "app.test")
	buildWith(t, testrunDir(t), []string{trRule}, "build", "-o", named, "./cmd/app")
	prod, produrl := newCollector(t)
	startApp(t, named, trEnv(produrl, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "OTHERLODE_TEST_RUN=false"), "wait")
	got := prod.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	for _, p := range got {
		if r := resourceOf(p); r.Uint(7) != 0 {
			t.Fatalf("a main built as app.test reported as a test run: %v", p.msg)
		}
	}
}

func TestTestBinaryInstanceIDIsItsPackage(t *testing.T) {
	for _, c := range []struct {
		name, pkg string
		env       []string
		want      string
	}{
		{"default", ".", nil, trPackage},
		{"pinned", ".", []string{"OTHERLODE_SERVICE_INSTANCE_ID=ci-7"}, "ci-7/" + trPackage},
		{"pinned in another package", "./usermain", []string{"OTHERLODE_SERVICE_INSTANCE_ID=ci-7"}, "ci-7/" + trUserMain},
		{"default in another package", "./usermain", nil, trUserMain},
	} {
		t.Run(c.name, func(t *testing.T) {
			col, url := newCollector(t)
			res := runBin(t, testBin(t, c.pkg), trEnv(url, append([]string{"TR_CASE=pass"}, c.env...)...))
			if res.code != 0 {
				t.Fatalf("run: %+v", res)
			}
			got := col.snapshot()
			if len(got) == 0 {
				t.Fatal("no payloads")
			}
			for _, p := range got {
				if id := resourceOf(p).Str(3); id != c.want {
					t.Errorf("%s instance %q, want %q", p.path, id, c.want)
				}
			}
		})
	}
}

func TestTestBinaryKeepsItsServiceNameAndAPinnedOne(t *testing.T) {
	bin := testBin(t, "./usermain")
	for _, c := range []struct {
		env  []string
		want string
	}{{nil, "usermain.test"}, {[]string{"OTHERLODE_SERVICE_NAME=shop"}, "shop"}} {
		col, url := newCollector(t)
		runBin(t, bin, trEnv(url, c.env...))
		got := col.snapshot()
		if len(got) == 0 || resourceOf(got[0]).Str(1) != c.want {
			t.Errorf("env %v: payloads %d, service %q", c.env, len(got), c.want)
		}
	}
}

func TestExitSendsTheFinalReport(t *testing.T) {
	for _, c := range []struct {
		name, pkg string
		env       []string
		code      int
		probe     probeKey
	}{
		{"pass", ".", []string{"TR_CASE=pass"}, 0, probeKey{"example.com/testrun/lib.go", addProbe}},
		{"t.FailNow", ".", []string{"TR_CASE=failnow"}, 1, probeKey{"example.com/testrun/lib.go", addProbe}},
		{"os.Exit in a test", ".", []string{"TR_CASE=osexit"}, 1, probeKey{"example.com/testrun/lib.go", addProbe}},
		{"a TestMain that exits itself", "./usermain", nil, 0, probeKey{"example.com/testrun/usermain/twice.go", "Twice"}},
		{"a TestMain that exits with its own code", "./usermain", []string{"TR_EXIT=3"}, 3, probeKey{"example.com/testrun/usermain/twice.go", "Twice"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			col, url := newCollector(t)
			res := runBin(t, testBin(t, c.pkg), trEnv(url, c.env...))
			if res.code != c.code {
				t.Fatalf("exit code %d, want %d\n%s", res.code, c.code, res.out)
			}
			got := col.snapshot()
			hits, _, complete := hitsAfterFirstComplete(got)
			if hits[c.probe] != 1 || !complete {
				t.Fatalf("hits %v complete %v", hits, complete)
			}
			if got[0].path != "/v1/otherlode/manifest" {
				t.Errorf("the first payload is %s", got[0].path)
			}
			fin := finalFlushes(got)
			last := got[len(got)-1]
			if len(fin) != 1 || fin[0].msg.Uint(6) != last.msg.Uint(6) || last.msg.Uint(8) != 1 || last.msg.Has(2) || last.msg.Has(3) {
				t.Fatalf("final flush batches %d; last payload %s %v", len(fin), last.path, last.msg)
			}
			for _, p := range got {
				if p.path == "/v1/otherlode/deltas" && p.msg.Uint(8) == 1 && p.msg.Uint(4) != 1 {
					t.Errorf("a delta batch before the final one claims the flush complete: %v", p.msg)
				}
			}
			if strings.Contains(res.out, "otherlode") {
				t.Errorf("the run printed:\n%s", res.out)
			}
		})
	}
}

func TestExitAfterAPanicOrATimeoutSendsNothing(t *testing.T) {
	bin := testBin(t, ".")
	for _, c := range []struct {
		name string
		env  []string
		args []string
	}{
		{"panic", []string{"TR_CASE=panic"}, nil},
		{"timeout", []string{"TR_CASE=sleep"}, []string{"-test.timeout=1s"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			col, url := newCollector(t)
			res := runBin(t, bin, trEnv(url, c.env...), c.args...)
			if res.code != 2 {
				t.Fatalf("exit code %d\n%s", res.code, res.out)
			}
			if got := col.snapshot(); len(got) != 0 {
				t.Errorf("%d payloads after a %s", len(got), c.name)
			}
		})
	}
}

func disabled(env []string) []string { return append(env, "OTHERLODE_ENABLED=false") }

func TestExitWithNothingListeningAddsNoTimeAndPrintsOneWarning(t *testing.T) {
	bin := testBin(t, ".")
	url := refusingURL(t)
	with := runBin(t, bin, trEnv(url, "TR_CASE=pass"))
	without := runBin(t, bin, disabled(trEnv(url, "TR_CASE=pass")))
	warning, ok := strings.CutPrefix(with.out, without.out)
	if with.code != 0 || !ok || !failedFinalWarning(warning, "connection refused\n") {
		t.Fatalf("with the agent:\n%q\nwithout:\n%q", with.out, without.out)
	}
	if with.took > without.took+time.Second {
		t.Errorf("the run took %v with the agent and %v without", with.took, without.took)
	}
}

func TestExitWithAnEndpointThatNeverAnswersWaitsAtMostFiveSeconds(t *testing.T) {
	bin := testBin(t, ".")
	url := blackholeURL(t)
	with := runBin(t, bin, trEnv(url, "TR_CASE=pass"))
	without := runBin(t, bin, disabled(trEnv(url, "TR_CASE=pass")))
	warning, ok := strings.CutPrefix(with.out, without.out)
	if with.code != 0 || !ok || !failedFinalWarning(warning, "had no answer within 5s\n") {
		t.Fatalf("with the agent:\n%q\nwithout:\n%q", with.out, without.out)
	}
	if extra := with.took - without.took; extra < 4*time.Second || extra > 7*time.Second {
		t.Errorf("the exit waited %v, want about 5s", extra)
	}
}

func TestAChildProcessOfATestPrintsWhatItPrintsWithoutTheAgent(t *testing.T) {
	bin := testBin(t, ".")
	for name, url := range map[string]string{"refused": refusingURL(t), "collector": func() string { _, u := newCollector(t); return u }()} {
		t.Run(name, func(t *testing.T) {
			if res := runBin(t, bin, trEnv(url, "TR_CASE=reexec")); res.code != 0 {
				t.Fatalf("the test that runs the child failed:\n%s", res.out)
			}
			child := []string{"-test.run=^TestHelper$"}
			with := runBin(t, bin, trEnv(url, "TR_HELPER=1"), child...)
			without := runBin(t, bin, disabled(trEnv(url, "TR_HELPER=1")), child...)
			if with.code != 0 || with.out != "helper says hi\nPASS\n" || with.out != without.out {
				t.Fatalf("with the agent %q, without %q", with.out, without.out)
			}
		})
	}
}

func TestAFuzzWorkerReportsNothing(t *testing.T) {
	bin := testBin(t, ".")
	col, url := newCollector(t)
	with := runBin(t, bin, trEnv(url), "-test.fuzzworker")
	without := runBin(t, bin, disabled(trEnv(url)), "-test.fuzzworker")
	if with.code != without.code || with.out != without.out || with.out != "" {
		t.Fatalf("with the agent %+v, without %+v", with, without)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("a fuzz worker sent %d payloads", len(got))
	}
}

func TestAMainBuiltThroughTheToolAddsTheHookAndSendsAFinalReport(t *testing.T) {
	app, out := trBuild(t, toolBin, "build", "./cmd/app")
	if strings.Contains(out, "otherlode-go: warning") {
		t.Fatalf("the build printed:\n%s", out)
	}
	url := refusingURL(t)
	res := runBin(t, app, trEnv(url), "exit")
	if res.code != 0 || res.took > 3*time.Second || res.out != "3\n" {
		t.Fatalf("run %+v", res)
	}
	col, curl := newCollector(t)
	if res := runBin(t, app, trEnv(curl)); res.code != 0 || res.out != "3\n" {
		t.Fatalf("run %+v", res)
	}
	got := col.snapshot()
	hits, _, complete := hitsAfterFirstComplete(got)
	if len(got) != 3 || hits[probeKey{"example.com/testrun/lib.go", addProbe}] != 1 || !complete || len(finalFlushes(got)) != 1 {
		t.Errorf("a main that returned sent %d payloads, hits %v, complete %v", len(got), hits, complete)
	}
	syms, err := exec.Command("go", "tool", "nm", app).Output()
	if err != nil || !bytes.Contains(syms, []byte("internal/runtime/exithook.otherlodeExitAdd")) {
		t.Errorf("the woven exithook is not in the binary: %v", err)
	}
}

func TestFinalReportUnderRaceAndCover(t *testing.T) {
	for _, c := range []struct {
		name  string
		flags []string
		args  []string
	}{
		{"race", []string{"-race"}, nil},
		{"cover", []string{"-cover"}, []string{"-test.coverprofile=cover.out"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			bin := testBin(t, ".", c.flags...)
			col, url := newCollector(t)
			cwd := t.TempDir()
			args := []string{}
			for _, a := range c.args {
				args = append(args, strings.Replace(a, "cover.out", filepath.Join(cwd, "cover.out"), 1))
			}
			res := runBin(t, bin, trEnv(url, "TR_CASE=pass"), args...)
			if res.code != 0 || strings.Contains(res.out, "DATA RACE") {
				t.Fatalf("run %+v", res)
			}
			got := col.snapshot()
			hits, _, complete := hitsAfterFirstComplete(got)
			if hits[probeKey{"example.com/testrun/lib.go", addProbe}] != 1 || !complete || len(finalFlushes(got)) != 1 {
				t.Fatalf("hits %v complete %v final flushes %d", hits, complete, len(finalFlushes(got)))
			}
			if c.name == "cover" {
				b, err := os.ReadFile(filepath.Join(cwd, "cover.out"))
				if err != nil || !strings.HasPrefix(string(b), "mode: ") || strings.Count(string(b), "\n") < 2 {
					t.Fatalf("coverage file: %v\n%s", err, b)
				}
			}
		})
	}
}

func exitMismatchTool(t *testing.T, line string) string {
	t.Helper()
	tool := filepath.Join(workDir, "otherlode-go-exit-"+line)
	cmd := exec.Command("go", "build", "-ldflags=-X main.exitLine="+line, "-o", tool, ".")
	cmd.Env = goEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the tool: %v\n%s", err, out)
	}
	return tool
}

func TestExithookThatDoesNotMatchLinksWithoutAHookAndTheLinkSaysSo(t *testing.T) {
	tool := exitMismatchTool(t, "go1.99")
	bin, out := trBuild(t, tool, "test", "-c", ".")
	for _, want := range []string{"otherlode-go: warning:", trPackage + ".test", "final report", "go1.99"} {
		if !strings.Contains(out, want) {
			t.Errorf("the link did not print %q:\n%s", want, out)
		}
	}
	col, url := newCollector(t)
	res := runBin(t, bin, trEnv(url, "TR_CASE=pass"))
	plain := runBin(t, bin, disabled(trEnv(url, "TR_CASE=pass")))
	if res.code != 0 || res.out != plain.out {
		t.Fatalf("with the agent %q, without %q", res.out, plain.out)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("a binary with no hook sent %d payloads at exit", len(got))
	}
	_, appOut := trBuild(t, tool, "build", "./cmd/app")
	if want := "otherlode-go: warning: example.com/testrun/cmd/app sends no final report when it exits, so it loses the counts made since its last flush: "; !strings.Contains(appOut, want) || !strings.Contains(appOut, "go1.99") || strings.Contains(appOut, "test run") {
		t.Errorf("a main that is no test binary did not get the production warning:\n%s", appOut)
	}
}

func TestMatchedExithookLinksWithoutAWarning(t *testing.T) {
	_, out := trBuild(t, toolBin, "test", "-c", ".")
	if strings.Contains(out, "warning") {
		t.Errorf("the build printed:\n%s", out)
	}
}

func linksWithoutAHook(t *testing.T, name, reason string, sub string, args ...string) {
	t.Helper()
	bin, out := trBuild(t, toolBin, sub, args...)
	if sub == "build" {
		if want := "otherlode-go: warning: example.com/testrun/cmd/app sends no final report when it exits, so it loses the counts made since its last flush: "; !strings.Contains(out, want) || !strings.Contains(out, reason) || strings.Contains(out, "test run") {
			t.Errorf("%s: the link did not print the production warning %q:\n%s", name, want, out)
		}
		col, url := newCollector(t)
		res := runBin(t, bin, trEnv(url, "GOCOVERDIR="+t.TempDir()), "exit")
		if res.code != 0 || res.out != "3\n" || res.took > 2*time.Second {
			t.Fatalf("%s: run %+v", name, res)
		}
		if got := col.snapshot(); len(got) != 0 {
			t.Errorf("%s: a main that exited sent %d payloads", name, len(got))
		}
		return
	}
	for _, want := range []string{"otherlode-go: warning:", trPackage + ".test sends no final report", reason} {
		if !strings.Contains(out, want) {
			t.Errorf("%s: the link did not print %q:\n%s", name, want, out)
		}
	}
	col, url := newCollector(t)
	res := runBin(t, bin, trEnv(url, "TR_CASE=pass"))
	plain := runBin(t, bin, disabled(trEnv(url, "TR_CASE=pass")))
	if res.code != 0 || !strings.HasPrefix(res.out, "PASS\n") || strings.Contains(res.out, "otherlode") || !strings.HasPrefix(plain.out, "PASS\n") {
		t.Fatalf("%s: with the agent %q, without %q", name, res.out, plain.out)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("%s: a binary with no hook sent %d payloads at exit", name, len(got))
	}
}

func TestCoverageOfEveryPackageLinksAndLeavesExithookWithoutAHook(t *testing.T) {
	const reason = "hooks.go is not among the files the compiler received"
	linksWithoutAHook(t, "test -coverpkg=all", reason, "test", "-c", "-coverpkg=all", ".")
	linksWithoutAHook(t, "test -race -coverpkg=all", reason, "test", "-c", "-race", "-coverpkg=all", ".")
	linksWithoutAHook(t, "build -cover -coverpkg=all", reason, "build", "-cover", "-coverpkg=all", "./cmd/app")
}

func TestAProcessThatOutlivesSeveralFlushesPrintsNothingUnderDefaultSettings(t *testing.T) {
	if c, err := net.DialTimeout("tcp", "127.0.0.1:4319", time.Second); err == nil {
		c.Close()
		t.Skip("something listens on the default export port")
	}
	bin := testBin(t, ".")
	env := append(cleanEnv(), "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "TR_CASE=sleep", "TR_SLEEP_MS=4000")
	with := runBin(t, bin, env)
	without := runBin(t, bin, disabled(env))
	if with.code != 0 || with.out != without.out || strings.Contains(with.out, "otherlode") {
		t.Fatalf("with the agent:\n%q\nwithout:\n%q", with.out, without.out)
	}
	if with.took > without.took+time.Second {
		t.Errorf("the run took %v with the agent and %v without", with.took, without.took)
	}
}

func TestExitDuringAScheduledSendsBackoffAddsNoTimeAndPrintsOneWarning(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.WriteHeader(503)
	}))
	defer srv.Close()
	bin := testBin(t, ".")
	env := trEnv(srv.URL, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "TR_CASE=sleep", "TR_SLEEP_MS=2000")
	with := runBin(t, bin, env)
	mu.Lock()
	n := requests
	mu.Unlock()
	without := runBin(t, bin, disabled(env))
	if n == 0 {
		t.Fatal("no scheduled send was in flight at exit")
	}
	warning, ok := strings.CutPrefix(with.out, without.out)
	if with.code != 0 || !ok || !strings.HasSuffix(without.out, "PASS\n") || !failedFinalWarning(warning, "unexpected status 503 from "+srv.URL+"/v1/otherlode/manifest\n") {
		t.Fatalf("with the agent:\n%q\nwithout:\n%q", with.out, without.out)
	}
	if with.took > without.took+time.Second {
		t.Errorf("the run took %v with the agent and %v without", with.took, without.took)
	}
}

func TestATestBinaryBuiltWithPlainGoTestStaysOffAndPrintsNothing(t *testing.T) {
	dir := testrunDir(t)
	bin := filepath.Join(workDir, "plain-testrun")
	if out, err := runIn(dir, goEnv(), "go", "test", "-c", "-o", bin, "."); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}
	col, url := newCollector(t)
	res := runBin(t, bin, trEnv(url, "TR_CASE=reexec"))
	if res.code != 0 || !strings.HasSuffix(res.out, "PASS\n") || strings.Contains(res.out, "otherlode") {
		t.Fatalf("run %+v", res)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("%d payloads", len(got))
	}
}
