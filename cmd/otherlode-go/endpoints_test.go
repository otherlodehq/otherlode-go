package main

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

const (
	endpointsRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/endpoints"
	handlerSig    = "func(net/http.ResponseWriter, *net/http.Request)"
	mainPkg       = "example.com/endpoints"
)

type endpoint struct {
	loc  pbtest.Msg
	hits int64
}

func endpointsIn(got []payload) map[string]*endpoint {
	byID := map[int64]*endpoint{}
	keys := map[int64]string{}
	for _, p := range got {
		switch p.path {
		case "/v1/otherlode/manifest":
			for _, l := range p.msg.Msgs(6) {
				id := l.Int(1)
				if byID[id] == nil {
					byID[id] = &endpoint{}
				}
				byID[id].loc = l
				keys[id] = l.Str(2) + " " + l.Str(3)
			}
		case "/v1/otherlode/deltas":
			for _, d := range p.msg.Msgs(3) {
				if e := byID[d.Int(1)]; e != nil {
					e.hits = max(e.hits, d.Int(3))
				}
			}
		}
	}
	out := map[string]*endpoint{}
	for id, e := range byID {
		out[keys[id]] = e
	}
	return out
}

func disabledIn(got []payload) []pbtest.Msg {
	var out []pbtest.Msg
	for _, p := range got {
		if p.path == "/v1/otherlode/manifest" {
			out = append(out, p.msg.Msgs(7)...)
		}
	}
	return out
}

var serveWant = map[string]int64{
	"* /exact": 2, "* /sub/*": 2, "* /w/{id}": 2, "* /t/*": 1, "* /h": 1, "* /dollar": 1, "GET /g": 2, "POST /p": 1,
	"* /redir/*": 0, "* /viahandler": 3, "* /m/struct": 1, "* /m/value": 1, "* /m/closure": 1, "* /m/generic": 0, "* /m/genericclosure": 0, "* /m/wrapped": 0, "* /m/otel": 1, "* /m/mw": 1,
	"GET /debug/pprof/*": 0, "GET /debug/pprof/cmdline": 1, "GET /debug/vars": 1,
	"* /l/func": 1, "* /l/struct": 1, "* /l/later": 1, "* /y/func": 1, "* /y/struct": 1,
	"* /rep/a": 3, "POST /rep/b": 3,
}

func countsDone(want map[string]int64) func([]payload) bool {
	return func(got []payload) bool {
		eps := endpointsIn(got)
		for k, n := range want {
			if e := eps[k]; e == nil || e.hits < n {
				return false
			}
		}
		return true
	}
}

type endpointApp struct {
	dir, bin string
}

func buildEndpoints(t *testing.T, tool string, flags ...string) endpointApp {
	t.Helper()
	dir := fixture(t, "endpoints")
	args := append([]string{"build"}, flags...)
	args = append(args, "-o", "app", ".")
	out, err := runIn(dir, goEnv(endpointsRule), tool, args...)
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", tool, args, err, out)
	}
	return endpointApp{dir, filepath.Join(dir, "app")}
}

func runEndpoints(t *testing.T, a endpointApp, mode string, done func([]payload) bool, env ...string) ([]payload, string) {
	t.Helper()
	col, url := newCollector(t)
	out := startApp(t, a.bin, appEnv(url, env...), mode)
	deadline := time.After(25 * time.Second)
	for {
		col.mu.Lock()
		got := slices.Clone(col.got)
		col.mu.Unlock()
		if done(got) {
			break
		}
		select {
		case <-col.note:
		case <-deadline:
			eps := endpointsIn(got)
			hits := map[string]int64{}
			for k, e := range eps {
				hits[k] = e.hits
			}
			t.Fatalf("timed out with %d payloads; endpoints %v; disabled %v; app output:\n%s", len(got), hits, disabledIn(got), out)
		}
	}
	time.Sleep(1500 * time.Millisecond)
	col.mu.Lock()
	got := slices.Clone(col.got)
	col.mu.Unlock()
	return got, out.String()
}

func checkServeCounts(t *testing.T, got []payload) {
	t.Helper()
	eps := endpointsIn(got)
	for k, n := range serveWant {
		e := eps[k]
		if e == nil {
			t.Errorf("no endpoint %q", k)
			continue
		}
		if e.hits != n {
			t.Errorf("endpoint %q has %d hits, want %d", k, e.hits, n)
		}
	}
	for _, k := range []string{"* /nope", "* /redir", "* /dollar/*", "GET /p", "* /h/*"} {
		if eps[k] != nil {
			t.Errorf("endpoint %q is declared", k)
		}
	}
	for k, e := range eps {
		if e.loc.Str(5) != "net-http" || e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Str(4) == "" {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
	}
	if d := disabledIn(got); len(d) != 0 {
		t.Errorf("disabled modules %v", d)
	}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		rules := p.msg.Msg(27)
		if !slices.Equal(rules.Strs(1), []string{"example.com/endpoints"}) || rules.Has(2) {
			t.Errorf("manifest include rules %v", rules)
		}
	}
	if v := eps["GET /g"]; v != nil && v.loc.Str(4) != "GET /g" {
		t.Errorf("verbatim template %q", v.loc.Str(4))
	}
	if v := eps["* /h"]; v != nil && v.loc.Str(4) != "example.com/h" {
		t.Errorf("host kept in the verbatim template: %q", v.loc.Str(4))
	}
	if v := eps["* /dollar"]; v != nil && v.loc.Str(4) != "/dollar/{$}" {
		t.Errorf("verbatim template %q", v.loc.Str(4))
	}
}

type naming struct{ class, method, registrant string }

func checkNaming(t *testing.T, got []payload) {
	t.Helper()
	eps := endpointsIn(got)
	want := map[string]naming{
		"* /exact":                 {"example.com/endpoints/main.go", "hello", mainPkg},
		"* /m/struct":              {"example.com/endpoints.mainT", "ServeHTTP", mainPkg},
		"* /m/value":               {"example.com/endpoints.mainT", "Method", mainPkg},
		"* /m/closure":             {"example.com/endpoints/main.go", "setup.func1", mainPkg},
		"* /m/generic":             {"example.com/endpoints/main.go", "generic[...]", mainPkg},
		"* /m/genericclosure":      {"example.com/endpoints.controller", "", mainPkg},
		"* /m/wrapped":             {"example.com/endpoints.controller", "", mainPkg},
		"* /m/otel":                {"example.com/endpoints/wrap.handler", "ServeHTTP", mainPkg},
		"GET /debug/pprof/cmdline": {"net/http/pprof/pprof.go", "", "net/http/pprof"},
		"GET /debug/vars":          {"expvar/expvar.go", "", "expvar"},
		"* /l/func":                {"example.com/endpoints/lib/lib.go", "Plain", "example.com/endpoints/lib"},
		"* /l/struct":              {"example.com/endpoints/lib.T", "ServeHTTP", "example.com/endpoints/lib"},
		"* /y/func":                {"gopkg.in/yaml.v3/yaml.go", "", "gopkg.in/yaml.v3"},
		"* /y/struct":              {"gopkg.in/yaml.v3.Doc", "", "gopkg.in/yaml.v3"},
	}
	for k, w := range want {
		e := eps[k]
		if e == nil {
			t.Errorf("no endpoint %q", k)
			continue
		}
		l := e.loc
		if l.Str(7) != w.class || l.Str(11) != w.registrant || l.Str(8) != w.method || (w.method != "" && strings.Replace(l.Str(9), "[T any]", "", 1) != handlerSig) || (w.method == "" && (l.Has(8) || l.Has(9))) {
			t.Errorf("endpoint %q: class %q method %q descriptor %q registrant %q, want %+v", k, l.Str(7), l.Str(8), l.Str(9), l.Str(11), w)
		}
	}
	if l := eps["* /m/mw"].loc; l.Str(7) != "example.com/endpoints/wrap/wrap.go" || (l.Has(8) && l.Str(8) != "Mw.func1") || l.Str(11) != mainPkg {
		t.Errorf("wrapper closure %v", l)
	}
	if l := eps["* /l/later"].loc; l.Str(7) != "example.com/endpoints/lib/lib.go" || (l.Has(8) && l.Str(8) != "Plain") || l.Str(11) != "example.com/endpoints/lib" {
		t.Errorf("route registered by an inlined closure %v", l)
	}
	if l := eps["* /rep/a"].loc; l.Str(7) != "example.com/endpoints/main.go" || l.Str(8) != "hello" {
		t.Errorf("route registered by several muxes %v", l)
	}
}

func TestEndpointsAreDeclaredAndCounted(t *testing.T) {
	app := buildEndpoints(t, toolBin)
	got, out := runEndpoints(t, app, "serve", countsDone(serveWant))
	checkServeCounts(t, got)
	checkNaming(t, got)
	if !strings.Contains(out, "ready") {
		t.Errorf("app output:\n%s", out)
	}
}

func TestEndpointsCountUnderTrimpathAndPie(t *testing.T) {
	for _, flags := range [][]string{{"-trimpath"}, {"-buildmode=pie"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			app := buildEndpoints(t, toolBin, flags...)
			got, _ := runEndpoints(t, app, "serve", countsDone(serveWant))
			checkServeCounts(t, got)
			checkNaming(t, got)
		})
	}
}

func TestEndpointsCountUnderRaceWithoutARace(t *testing.T) {
	app := buildEndpoints(t, toolBin, "-race")
	got, out := runEndpoints(t, app, "concurrent", countsDone(map[string]int64{"* /exact": 100, "* /w/{id}": 100, "* /l/func": 100}))
	if strings.Contains(out, "DATA RACE") {
		t.Fatalf("race report:\n%s", out)
	}
	eps := endpointsIn(got)
	if eps["* /exact"] == nil || eps["* /exact"].hits > 4000 {
		t.Errorf("hits %v", eps["* /exact"])
	}
}

func TestAWovenAppBehavesAsAnUnwovenOne(t *testing.T) {
	for _, trim := range []bool{false, true} {
		t.Run(fmt.Sprintf("trimpath=%v", trim), func(t *testing.T) {
			flags := []string{}
			if trim {
				flags = append(flags, "-trimpath")
			}
			woven := buildEndpoints(t, toolBin, flags...)
			plain := fixture(t, "endpoints")
			if out, err := runIn(plain, goEnv(), "go", append(append([]string{"build", "-o", "plain"}, flags...), ".")...); err != nil {
				t.Fatalf("plain build: %v\n%s", err, out)
			}
			run := func(dir, bin, mode string) string {
				out, err := runIn(dir, []string{"OTHERLODE_ENABLED=false"}, bin, mode)
				if err != nil && mode != "panic" {
					t.Fatalf("%s %s: %v\n%s", bin, mode, err, out)
				}
				return addr.ReplaceAllString(strings.ReplaceAll(out, filepath.Dir(bin), "DIR"), "X")
			}
			for _, mode := range []string{"behave", "panic"} {
				w, p := run(woven.dir, woven.bin, mode), run(plain, filepath.Join(plain, "plain"), mode)
				if w != p {
					t.Errorf("%s: woven output:\n%s\nplain output:\n%s", mode, w, p)
				}
				if mode == "behave" && !strings.Contains(w, "conflicts with pattern") {
					t.Errorf("behave output lacks the conflict panic:\n%s", w)
				}
				if mode == "panic" && !strings.Contains(w, "net/http/server.go:") {
					t.Errorf("panic output lacks the net/http frame:\n%s", w)
				}
			}
		})
	}
}

func TestRunningOutOfRouteSlotsSwitchesEndpointsOff(t *testing.T) {
	app := buildEndpoints(t, toolBin)
	got, _ := runEndpoints(t, app, "overflow", func(got []payload) bool { return len(disabledIn(got)) > 0 })
	d := disabledIn(got)
	if len(d) != 1 || d[0].Str(1) != "net-http" || d[0].Uint(4) != 8 || !strings.Contains(d[0].Str(2), "/o/") {
		t.Fatalf("disabled %v", d)
	}
	for _, p := range got {
		if len(p.msg.Msgs(3)) != 0 && p.path == "/v1/otherlode/deltas" {
			t.Errorf("a switched-off module counted: %v", p.msg.Msgs(3))
		}
	}
	if eps := endpointsIn(got); len(eps) == 0 || len(eps) > 8192 {
		t.Errorf("%d routes were declared", len(eps))
	}
}

func TestMuxGo121DeclaresNothing(t *testing.T) {
	app := buildEndpoints(t, toolBin)
	got, _ := runEndpoints(t, app, "serve", func(got []payload) bool { return len(disabledIn(got)) > 0 }, "GODEBUG=httpmuxgo121=1")
	d := disabledIn(got)
	if len(d) != 1 || d[0].Str(1) != "net-http" || d[0].Uint(4) != 7 || !strings.Contains(d[0].Str(2), "httpmuxgo121") {
		t.Fatalf("disabled %v", d)
	}
	if eps := endpointsIn(got); len(eps) != 0 {
		t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
	}
}

func mismatchTool(t *testing.T, line string) string {
	t.Helper()
	tool := filepath.Join(workDir, "otherlode-go-"+line)
	cmd := exec.Command("go", "build", "-ldflags=-X main.httpLine="+line, "-o", tool, ".")
	cmd.Env = goEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the tool: %v\n%s", err, out)
	}
	return tool
}

func TestNetHTTPThatDoesNotMatchStaysUnwoven(t *testing.T) {
	other := "go1.27"
	if strings.HasPrefix(runtime.Version(), "go1.27") {
		other = "go1.26"
	}
	for _, c := range []struct{ line, reason string }{
		{other, "findHandler"},
		{"go1.99", "no net/http source for go1.99"},
	} {
		t.Run(c.line, func(t *testing.T) {
			app := buildEndpoints(t, mismatchTool(t, c.line))
			got, out := runEndpoints(t, app, "serve", func(got []payload) bool { return len(disabledIn(got)) > 0 })
			d := disabledIn(got)
			if len(d) != 1 || d[0].Str(1) != "net-http" || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), c.reason) {
				t.Fatalf("disabled %v", d)
			}
			if eps := endpointsIn(got); len(eps) != 0 {
				t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
			}
			if !strings.Contains(out, "ready") {
				t.Errorf("the app did not serve:\n%s", out)
			}
		})
	}
}

func TestFrameworkMarkersNameTheLinkedPackages(t *testing.T) {
	dir := fixture(t, "frameworks")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/frameworks"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	markers := map[string][]string{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, m := range p.msg.Msgs(22) {
			markers[m.Str(1)] = m.Strs(2)
			if m.Int(3) == 0 {
				t.Errorf("marker %s has no time", m.Str(1))
			}
		}
	}
	want := map[string][]string{
		"go-gin":         {"github.com/gin-gonic/gin"},
		"go-chi":         {"github.com/go-chi/chi/v5"},
		"go-echo":        {"github.com/labstack/echo/v4"},
		"go-gorilla-mux": {"github.com/gorilla/mux"},
	}
	if len(markers) != len(want) {
		t.Errorf("markers %v, want %v", markers, want)
	}
	for id, classes := range want {
		if !slices.Equal(markers[id], classes) {
			t.Errorf("marker %s names %v, want %v", id, markers[id], classes)
		}
	}
	d := disabledIn(got)
	names := []string{}
	for _, m := range d {
		if m.Uint(4) != 5 {
			t.Errorf("disabled module %v has reason code %d, want 5", m, m.Uint(4))
		}
		names = append(names, m.Str(1))
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"chi-5", "echo-4", "gin", "gorilla-mux"}) {
		t.Errorf("disabled modules %v, want only the stub gin, echo, chi and mux, which no weave matches", names)
	}
}
