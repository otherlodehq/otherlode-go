package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const probeRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/probe"

func runProbe(t *testing.T, mode string, want map[string]int64, flags ...string) []payload {
	t.Helper()
	dir := fixture(t, "probe")
	args := append(append([]string{"build"}, flags...), "-o", "app", ".")
	if out, err := runIn(dir, goEnv(probeRule), toolBin, args...); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	got, _ := runEndpoints(t, endpointApp{dir, filepath.Join(dir, "app")}, mode, countsDone(want))
	return got
}

func TestAMuxThatNetHTTPBuildsDeclaresNothing(t *testing.T) {
	got := runProbe(t, "bypass", map[string]int64{"POST /hook": 3})
	eps := endpointsIn(got)
	if len(eps) != 1 || eps["POST /hook"] == nil {
		t.Fatalf("endpoints %v", eps)
	}
	e := eps["POST /hook"]
	l := e.loc
	if e.hits != 3 || l.Str(7) != "example.com/probe/main.go" || l.Str(8) != "hello" || l.Str(11) != "example.com/probe" {
		t.Errorf("POST /hook: hits %d class %q method %q registrant %q", e.hits, l.Str(7), l.Str(8), l.Str(11))
	}
}

func TestAnInlinedClosureIsNamedAfterItsFile(t *testing.T) {
	for _, flags := range [][]string{nil, {"-trimpath"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			got := runProbe(t, "names", map[string]int64{"* /factory": 1, "* /strip/*": 1, "* /maxbytes": 1}, flags...)
			eps := endpointsIn(got)
			for key, class := range map[string]string{
				"* /factory":  "example.com/probe/names.go",
				"* /strip/*":  "net/http/server.go",
				"* /maxbytes": "net/http/server.go",
			} {
				l := eps[key].loc
				if l.Str(7) != class || (l.Has(8) && key != "* /factory") || (key == "* /factory" && l.Has(8) && l.Str(8) != "factory.func1") || l.Str(11) != "example.com/probe" {
					t.Errorf("%s: class %q method %q registrant %q, want class %q", key, l.Str(7), l.Str(8), l.Str(11), class)
				}
			}
		})
	}
}

func TestOneRegistrantPackageKeepsItsAnswer(t *testing.T) {
	got := runProbe(t, "cap", map[string]int64{"* /cap": 1})
	l := endpointsIn(got)["* /cap"].loc
	if l.Str(7) != "example.com/probe/main.go" || l.Str(8) != "hello" || l.Str(11) != "example.com/probe" {
		t.Errorf("class %q method %q registrant %q", l.Str(7), l.Str(8), l.Str(11))
	}
}

func TestAnExternalTestPackageDoesNotRenameItsPackage(t *testing.T) {
	for _, flags := range [][]string{nil, {"-trimpath"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			dir := fixture(t, "probe")
			col, url := newCollector(t)
			env := append([]string{"OTHERLODE_INCLUDE_PACKAGES=example.com/probe/p"}, appEnv(url, "PROBE_WAIT=1")...)
			args := append(append([]string{"test", "-count=1"}, flags...), "-run", "TestRegisterAndServe", "./p")
			if out, err := runIn(dir, goEnv(env...), toolBin, args...); err != nil {
				t.Fatalf("test: %v\n%s", err, out)
			}
			got := col.waitFor(t, countsDone(map[string]int64{"* /plain": 1}))
			l := endpointsIn(got)["* /plain"].loc
			if l.Str(7) != "example.com/probe/p/p.go" || l.Str(8) != "Plain" || l.Str(11) != "example.com/probe/p" {
				t.Errorf("class %q method %q registrant %q", l.Str(7), l.Str(8), l.Str(11))
			}
		})
	}
}

func TestTrimpathBuildsFromDifferentDirectoriesAreIdentical(t *testing.T) {
	var bins [2][]byte
	for i := range bins {
		app := buildEndpoints(t, toolBin, "-trimpath")
		b, err := os.ReadFile(app.bin)
		if err != nil {
			t.Fatal(err)
		}
		bins[i] = b
	}
	if !bytes.Equal(bins[0], bins[1]) {
		t.Errorf("the two binaries differ (%d and %d bytes)", len(bins[0]), len(bins[1]))
	}
}

func TestTwoRegistrantsThatShareANameSendNeither(t *testing.T) {
	for _, flags := range [][]string{nil, {"-trimpath"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			got := runProbe(t, "viaclosure", map[string]int64{"* /viaclosure": 2}, flags...)
			l := endpointsIn(got)["* /viaclosure"].loc
			if l.Has(11) || l.Has(7) {
				t.Errorf("class %q registrant %q", l.Str(7), l.Str(11))
			}
		})
	}
}

func TestARenamedClosureInAPointerMethodIsNamedAfterItsFile(t *testing.T) {
	got := runProbe(t, "ptrfactory", map[string]int64{"* /ptrfactory": 1})
	l := endpointsIn(got)["* /ptrfactory"].loc
	if l.Str(7) != "example.com/probe/names.go" || l.Str(11) != "example.com/probe" {
		t.Errorf("class %q method %q registrant %q", l.Str(7), l.Str(8), l.Str(11))
	}
}

func TestOneFactoryInlinedIntoNineCallersKeepsItsClass(t *testing.T) {
	got := runProbe(t, "nine", map[string]int64{"* /nine": 9})
	l := endpointsIn(got)["* /nine"].loc
	if l.Str(7) != "example.com/probe/names.go" || l.Str(11) != "example.com/probe" {
		t.Errorf("class %q method %q registrant %q", l.Str(7), l.Str(8), l.Str(11))
	}
}

func TestAnOverlayBuildKeepsItsDirectoryTable(t *testing.T) {
	dir := fixture(t, "probe")
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	over := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(over, src, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "overlay.json")
	body := fmt.Sprintf(`{"Replace":{%q:%q}}`, filepath.Join(dir, "main.go"), over)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runIn(dir, goEnv(probeRule), toolBin, "build", "-overlay", cfg, "-o", "app", "."); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	got, _ := runEndpoints(t, endpointApp{dir, filepath.Join(dir, "app")}, "ptrfactory", countsDone(map[string]int64{"* /ptrfactory": 1}))
	if l := endpointsIn(got)["* /ptrfactory"].loc; l.Str(7) != "example.com/probe/names.go" {
		t.Errorf("class %q", l.Str(7))
	}
}
