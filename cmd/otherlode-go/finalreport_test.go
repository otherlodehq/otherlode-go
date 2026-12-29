package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const closingMain = "example.com/testrun/cmd/closing"

var (
	closingWork    = probeKey{"example.com/testrun/closing/closing.go", "Work"}
	closingCleanup = probeKey{"example.com/testrun/closing/closing.go", "Cleanup"}
)

type appRun struct {
	stdout, stderr string
	code           int
	signal         syscall.Signal
	took           time.Duration
}

func runApp(t *testing.T, bin string, env []string, sig os.Signal, args ...string) appRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env, cmd.Dir = env, t.TempDir()
	t.Cleanup(func() {
		cancel()
		if cmd.ProcessState == nil && cmd.Process != nil {
			cmd.Wait()
		}
	})
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(pipe)
	var out strings.Builder
	if sig != nil {
		line, err := r.ReadString('\n')
		if line != "ready\n" {
			t.Fatalf("the app printed %q first: %v", line, err)
		}
		out.WriteString(line)
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
	}
	rest, _ := io.ReadAll(r)
	out.Write(rest)
	werr := cmd.Wait()
	res := appRun{stdout: out.String(), stderr: errOut.String(), took: time.Since(start)}
	if ee, ok := werr.(*exec.ExitError); ok {
		res.code = ee.ExitCode()
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			res.signal = ws.Signal()
		}
	} else if werr != nil {
		t.Fatal(werr)
	}
	return res
}

func plainClosing(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(workDir, "closing-plain")
	if _, err := os.Stat(bin); err == nil {
		return bin
	}
	if out, err := runIn(testrunDir(t), goEnv(), "go", "build", "-o", bin, "./cmd/closing"); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func wovenClosing(t *testing.T) string {
	t.Helper()
	bin, _ := trBuild(t, toolBin, "build", "./cmd/closing")
	return bin
}

func TestAProductionBinarySendsAFinalReportWhenItExits(t *testing.T) {
	plain, woven := plainClosing(t), wovenClosing(t)
	for _, c := range []struct {
		name    string
		args    []string
		sig     os.Signal
		code    int
		signal  syscall.Signal
		cleanup bool
		report  bool
	}{
		{"main returns", nil, nil, 0, 0, false, true},
		{"os.Exit", []string{"exit"}, nil, 3, 0, false, true},
		{"SIGTERM handled with NotifyContext", []string{"handled"}, syscall.SIGTERM, 0, 0, true, true},
		{"SIGTERM with no handler", []string{"unhandled"}, syscall.SIGTERM, -1, syscall.SIGTERM, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := runApp(t, plain, cleanEnv(), c.sig, c.args...)
			col, url := newCollector(t)
			got := runApp(t, woven, trEnv(url), c.sig, c.args...)
			if got.code != c.code || got.signal != c.signal || want.code != c.code || want.signal != c.signal {
				t.Fatalf("with the agent %+v, without %+v", got, want)
			}
			if got.stdout != want.stdout {
				t.Fatalf("stdout with the agent %q, without %q", got.stdout, want.stdout)
			}
			if got.stderr != "" {
				t.Errorf("stderr %q", got.stderr)
			}
			snap := col.snapshot()
			if !c.report {
				if len(snap) != 0 {
					t.Fatalf("a process that died by a signal sent %d payloads", len(snap))
				}
				return
			}
			hits, _, complete := hitsAfterFirstComplete(snap)
			fin := finalFlushes(snap)
			last := snap[len(snap)-1]
			if snap[0].path != "/v1/otherlode/manifest" || !complete || len(fin) != 1 || last.path != "/v1/otherlode/deltas" || last.msg.Uint(4) != 1 || last.msg.Uint(8) != 1 {
				t.Fatalf("complete %v final flushes %d payloads %d", complete, len(fin), len(snap))
			}
			if hits[closingWork] != 1 || (hits[closingCleanup] == 1) != c.cleanup || hits[closingCleanup] > 1 {
				t.Errorf("hits %v", hits)
			}
			if r := resourceOf(last); r.Uint(7) != 0 || r.Str(1) != "closing" {
				t.Errorf("resource: test_run %d service %q", r.Uint(7), r.Str(1))
			}
		})
	}
}

func TestAFailedFinalSendPrintsOneWarningAndKeepsTheExitStatus(t *testing.T) {
	plain, woven := plainClosing(t), wovenClosing(t)
	var requests atomic.Int64
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(503) }))
	defer answering.Close()
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(400) }))
	defer refusing.Close()
	for name, c := range map[string]struct{ url, reason string }{
		"refused connection": {refusingURL(t), "connection refused\n"},
		"503":                {answering.URL, "unexpected status 503 from " + answering.URL + "/v1/otherlode/manifest\n"},
		"400":                {refusing.URL, "unexpected status 400 from " + refusing.URL + "/v1/otherlode/manifest\n"},
	} {
		t.Run(name, func(t *testing.T) {
			before := requests.Load()
			want := runApp(t, plain, cleanEnv(), nil)
			got := runApp(t, woven, trEnv(c.url), nil)
			if got.code != 0 || got.stdout != want.stdout || !failedFinalWarning(got.stderr, c.reason) {
				t.Fatalf("with the agent %+v, without %+v", got, want)
			}
			if name != "refused connection" && requests.Load() == before {
				t.Error("the exit sent no request")
			}
		})
	}
}

func failedFinalWarning(out, reason string) bool {
	return strings.HasPrefix(out, "otherlode: warning: no report from this run was accepted; the final one ") &&
		strings.HasSuffix(out, reason) && strings.Count(out, "\n") == 1
}

func TestTheExitWaitAgainstAnEndpointThatNeverAnswers(t *testing.T) {
	woven := wovenClosing(t)
	url := blackholeURL(t)
	for _, c := range []struct {
		name     string
		env      []string
		min, max time.Duration
	}{
		{"final report off", []string{"OTHERLODE_FINAL_REPORT_ENABLED=false"}, 0, 2500 * time.Millisecond},
		{"agent off", []string{"OTHERLODE_ENABLED=false"}, 0, 2500 * time.Millisecond},
		{"final report on", nil, 4500 * time.Millisecond, 8 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := runApp(t, woven, trEnv(url, c.env...), nil)
			quiet := res.stderr == ""
			if c.env == nil {
				quiet = failedFinalWarning(res.stderr, "had no answer within 5s\n")
			}
			if res.code != 0 || res.stdout != "done\n" || !quiet {
				t.Fatalf("run %+v", res)
			}
			if res.took < c.min || res.took >= c.max {
				t.Errorf("the exit took %v, want from %v to under %v", res.took, c.min, c.max)
			}
		})
	}
}

func TestFinalReportOffSendsNothingAtExitAndAnInvalidValueStaysOn(t *testing.T) {
	woven := wovenClosing(t)
	col, url := newCollector(t)
	res := runApp(t, woven, trEnv(url, "OTHERLODE_FINAL_REPORT_ENABLED=false"), nil, "exit")
	if res.code != 3 || res.stdout != "exiting\n" || res.stderr != "" {
		t.Fatalf("run %+v", res)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("%d payloads", len(got))
	}
	res = runApp(t, woven, trEnv(url, "OTHERLODE_FINAL_REPORT_ENABLED=maybe"), nil)
	if res.code != 0 || !strings.Contains(res.stderr, "OTHERLODE_FINAL_REPORT_ENABLED must be true or false, not 'maybe'") {
		t.Fatalf("run %+v", res)
	}
	if got := col.snapshot(); len(finalFlushes(got)) != 1 {
		t.Errorf("an invalid value sent %d final reports", len(finalFlushes(got)))
	}
}

func TestAProductionMainWithAStampedExitSeamWarnsAtTheLink(t *testing.T) {
	tool := exitMismatchTool(t, "go1.99")
	bin, out := trBuild(t, tool, "build", "./cmd/closing")
	want := "otherlode-go: warning: " + closingMain + " sends no final report when it exits, so it loses the counts made since its last flush: "
	if !strings.Contains(out, want) || !strings.Contains(out, "go1.99") {
		t.Errorf("the link did not print %q:\n%s", want, out)
	}
	if strings.Contains(out, "test run") {
		t.Errorf("the link printed the test binary's text:\n%s", out)
	}
	col, url := newCollector(t)
	res := runApp(t, bin, trEnv(url), nil, "exit")
	if res.code != 3 || res.stdout != "exiting\n" {
		t.Fatalf("run %+v", res)
	}
	if got := col.snapshot(); len(got) != 0 {
		t.Errorf("a main with no hook sent %d payloads at exit", len(got))
	}
	_, ok := trBuild(t, toolBin, "build", "./cmd/closing")
	if strings.Contains(ok, "otherlode-go: warning") {
		t.Errorf("a matched exithook warned:\n%s", ok)
	}
}

func TestAFinalWarningNobodyReadsChangesNeitherTheExitStatusNorTheLimit(t *testing.T) {
	woven, url := wovenClosing(t), refusingURL(t)
	start := func(stderr *os.File, args ...string) (int, time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, woven, args...)
		cmd.Env, cmd.Dir, cmd.Stderr = trEnv(url), t.TempDir(), stderr
		begin := time.Now()
		cmd.Run()
		return cmd.ProcessState.ExitCode(), time.Since(begin)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	r.Close()
	if code, _ := start(w); code != 0 {
		t.Errorf("exit status %d with a closed stderr, want 0", code)
	}
	if code, _ := start(w, "exit"); code != 3 {
		t.Errorf("exit status %d with a closed stderr, want 3", code)
	}

	r, w, err = os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	w.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
	for err == nil {
		_, err = w.Write(make([]byte, 4096))
	}
	if code, took := start(w); code != 0 || took > 4*time.Second {
		t.Errorf("exit status %d after %v with a full stderr, want 0 at once", code, took)
	}
}
