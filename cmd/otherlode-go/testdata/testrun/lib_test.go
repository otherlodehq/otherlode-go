package testrun

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	_ "go.otherlode.dev/go/otherlode"
)

func only(t *testing.T, name string) {
	t.Helper()
	if c := os.Getenv("TR_CASE"); c != name {
		t.Skip("set TR_CASE=" + name)
	}
}

func TestPass(t *testing.T) {
	only(t, "pass")
	if Add(1, 2) != 3 {
		t.Fatal("Add")
	}
}

func TestFailNow(t *testing.T) {
	only(t, "failnow")
	Add(1, 2)
	t.FailNow()
}

func TestOsExit(t *testing.T) {
	only(t, "osexit")
	Add(1, 2)
	os.Exit(1)
}

func TestPanic(t *testing.T) {
	only(t, "panic")
	Add(1, 2)
	panic("boom")
}

func TestSleep(t *testing.T) {
	only(t, "sleep")
	Add(1, 2)
	d := 5 * time.Second
	if ms, err := strconv.Atoi(os.Getenv("TR_SLEEP_MS")); err == nil {
		d = time.Duration(ms) * time.Millisecond
	}
	time.Sleep(d)
}

func TestHelper(t *testing.T) {
	if os.Getenv("TR_HELPER") == "" {
		t.Skip("a child process runs this")
	}
	os.Stdout.WriteString("helper says hi\n")
}

func TestReexec(t *testing.T) {
	only(t, "reexec")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelper$")
	cmd.Env = append(os.Environ(), "TR_HELPER=1", "TR_CASE=helper")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	if string(out) != "helper says hi\nPASS\n" {
		t.Fatalf("child output %q", out)
	}
}
