package main

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

var (
	timingColumn = regexp.MustCompile(`(?m)^(ok|FAIL)(\s+\S+\s+)[\d.]+s`)
	durations    = regexp.MustCompile(`\([\d.]+s\)| *[\d.]+ ns/op`)
	addresses    = regexp.MustCompile(`0x[0-9a-f]+`)
	goroutines   = regexp.MustCompile(`goroutine \d+`)
)

func normalise(out string) string {
	out = timingColumn.ReplaceAllString(out, "$1$2TIME")
	out = durations.ReplaceAllString(out, "TIME")
	out = addresses.ReplaceAllString(out, "ADDR")
	return goroutines.ReplaceAllString(out, "goroutine N")
}

func goTestOutput(t *testing.T, dir string, env []string, name string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return string(out), code
}

func TestGoTestOutputIsThePlainGoTestOutput(t *testing.T) {
	dir := fixture(t, "testoutput")
	flags := []string{"test", "-count=1", "-v", "-bench", ".", "-benchtime", "1x", "./..."}
	plain, plainCode := goTestOutput(t, dir, goEnv("OTHERLODE_ENABLED=false"), "go", flags...)
	_, url := newCollector(t)
	woven, wovenCode := goTestOutput(t, dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/testoutput", "OTHERLODE_EXPORT_URL="+url), toolBin, flags...)
	for _, want := range []string{
		"--- FAIL: TestHelperLine", "bad_test.go:18: got 4, want 5", "bad_test.go:22: plain 2", "bad_test.go:28: Double(3) = 6",
		"--- FAIL: ExampleDouble", "got:\n4\nwant:\n5", "panic: boom", "boom_test.go:", "--- PASS: TestSub/neg", "BenchmarkAdd", "=== RUN   FuzzAdd/seed#0",
		"FAIL\texample.com/testoutput/bad", "ok  \texample.com/testoutput/ok",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("the plain output lacks %q:\n%s", want, plain)
		}
	}
	if plainCode != 1 || wovenCode != plainCode {
		t.Errorf("exit code %d with the tool, %d plain", wovenCode, plainCode)
	}
	if p, w := normalise(plain), normalise(woven); p != w {
		t.Errorf("go test output differs\nplain:\n%s\nwith the tool:\n%s", p, w)
	}
}
