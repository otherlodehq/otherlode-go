package main

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	tkMu  sync.Mutex
	tkDir string
	tkBin = map[string]string{}
)

func testkitBuild(t *testing.T, viaTool bool, flags ...string) string {
	t.Helper()
	tkMu.Lock()
	defer tkMu.Unlock()
	if tkDir == "" {
		dst := filepath.Join(workDir, "testkit-fixture")
		if err := os.CopyFS(dst, os.DirFS(filepath.Join("testdata", "testkit"))); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(filepath.Join(dst, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", repoRoot)
		f.Close()
		tkDir = dst
	}
	key := fmt.Sprint(viaTool, flags)
	if bin, ok := tkBin[key]; ok {
		return bin
	}
	bin := filepath.Join(workDir, fmt.Sprintf("tk-%d.test", len(tkBin)))
	args := append(append([]string{"test", "-c", "-o", bin}, flags...), "./shop")
	cmd := exec.Command("go", args...)
	if viaTool {
		cmd = exec.Command(toolBin, args...)
	}
	cmd.Dir, cmd.Env = tkDir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/testkit")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the testkit fixture: %v\n%s", err, out)
	}
	tkBin[key] = bin
	return bin
}

func tkEnv(url string, extra ...string) []string {
	return append(append(cleanEnv(), "OTHERLODE_EXPORT_URL="+url, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "OTHERLODE_SERVICE_INSTANCE_ID=tk"), extra...)
}

var tkTests = []string{"TestMethodAndBranchCounts", "TestEndpointCounts", "TestUndeclaredProbesAreErrors", "TestDeclaredButNotCountedProbesAreErrors"}

func requirePasses(t *testing.T, out string, names ...string) {
	t.Helper()
	for _, n := range names {
		if !strings.Contains(out, "--- PASS: "+n+" ") {
			t.Errorf("%s did not pass", n)
		}
	}
	if strings.Contains(out, "--- FAIL") {
		t.Errorf("a test failed")
	}
	if t.Failed() {
		t.Fatalf("output:\n%s", out)
	}
}

func TestTestkitAssertsExactCountsAndSendsNothingToTheNetwork(t *testing.T) {
	bin := testkitBuild(t, true)
	var got int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got++
		mu.Unlock()
		w.WriteHeader(202)
	}))
	defer srv.Close()
	res := runBin(t, bin, append(tkEnv(srv.URL), "OTHERLODE_FLUSH_INTERVAL_SECONDS=300"), "-test.v", "-test.count=1")
	if res.code != 0 {
		t.Fatalf("exit %d\n%s", res.code, res.out)
	}
	requirePasses(t, res.out, tkTests...)
	if !strings.Contains(res.out, "--- SKIP: TestEndpointCountsFailWhenTheModuleIsOff") {
		t.Errorf("the module-off test did not skip:\n%s", res.out)
	}
	mu.Lock()
	defer mu.Unlock()
	if got != 0 {
		t.Errorf("the network exporter sent %d payloads after the attach", got)
	}
}

func TestTestkitEndpointCountsFailWhenTheModuleIsOff(t *testing.T) {
	bin := testkitBuild(t, true)
	res := runBin(t, bin, tkEnv("http://127.0.0.1:1", "TK_CASE=httpoff", "GODEBUG=httpmuxgo121=1"), "-test.v", "-test.count=1", "-test.run=TestEndpointCountsFailWhenTheModuleIsOff")
	if res.code != 0 {
		t.Fatalf("exit %d\n%s", res.code, res.out)
	}
	requirePasses(t, res.out, "TestEndpointCountsFailWhenTheModuleIsOff")
}

type streamed struct {
	out           strings.Builder
	beforeAttach  int
	afterAttach   int
	sawBefore     bool
	sawAfterAfter bool
}

func lateAttach(t *testing.T, url string, count func() int) (*streamed, outcome) {
	t.Helper()
	bin := testkitBuild(t, true)
	cmd := exec.Command(bin, "-test.v", "-test.count=1")
	cmd.Env, cmd.Dir = tkEnv(url, "TK_LATE=1"), t.TempDir()
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &streamed{}
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		line := sc.Text()
		s.out.WriteString(line + "\n")
		switch {
		case strings.HasPrefix(line, "TK-BEFORE-ATTACH"):
			s.beforeAttach, s.sawBefore = count(), true
		case strings.HasPrefix(line, "TK-ATTACHED"):
			s.afterAttach, s.sawAfterAfter = count(), true
		}
	}
	res := outcome{out: s.out.String()}
	if err := cmd.Wait(); err != nil {
		res.code = 1
	}
	return s, res
}

func TestTestkitAttachedAfterTheRuntimeSentStillSeesEveryProbeAndTheNetworkGetsNothingMore(t *testing.T) {
	var mu sync.Mutex
	got := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got++
		mu.Unlock()
		w.WriteHeader(202)
	}))
	defer srv.Close()
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return got
	}
	s, res := lateAttach(t, srv.URL, count)
	if res.code != 0 || !s.sawBefore || !s.sawAfterAfter {
		t.Fatalf("exit %d, markers %v %v\n%s", res.code, s.sawBefore, s.sawAfterAfter, res.out)
	}
	requirePasses(t, res.out, tkTests...)
	if s.beforeAttach == 0 {
		t.Errorf("the runtime sent nothing before the attach, so the test proves nothing")
	}
	if final := count(); final != s.afterAttach {
		t.Errorf("the network got %d payloads after the attach (%d at the attach, %d at the end)", final-s.afterAttach, s.afterAttach, final)
	}
}

func TestTestkitAttachedAfterFailedSendsStillSeesEveryProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	url := srv.URL
	srv.Close()
	s, res := lateAttach(t, url, func() int { return 0 })
	if res.code != 0 {
		t.Fatalf("exit %d\n%s", res.code, res.out)
	}
	requirePasses(t, res.out, tkTests...)
	if !s.sawAfterAfter {
		t.Errorf("no attach marker")
	}
}

func TestTestkitFailsLoudlyInABinaryBuiltWithoutTheTool(t *testing.T) {
	bin := testkitBuild(t, false)
	res := runBin(t, bin, tkEnv("http://127.0.0.1:1"), "-test.v", "-test.count=1")
	if res.code != 1 || !strings.Contains(res.out, "not attached") || !strings.Contains(res.out, "not built with otherlode-go") || strings.Contains(res.out, "--- PASS") {
		t.Fatalf("exit %d\n%s", res.code, res.out)
	}
}

func TestTestkitCountsExactlyUnderTheRaceDetector(t *testing.T) {
	bin := testkitBuild(t, true, "-race")
	res := runBin(t, bin, tkEnv("http://127.0.0.1:1"), "-test.v", "-test.count=1")
	if res.code != 0 || strings.Contains(res.out, "DATA RACE") {
		t.Fatalf("exit %d\n%s", res.code, res.out)
	}
	requirePasses(t, res.out, tkTests...)
}
