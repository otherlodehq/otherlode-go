package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

const muxRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/muxapp"

var muxReleases = []string{"v1.7.0", "v1.8.1"}

const muxSlot1 = 29

func muxWant() map[string]int64 {
	want := map[string]int64{
		"GET /": 3, "GET /exact": 3, "GET /user/{id}": 5, "GET /num/{id}": 5, "* /files/*": 7, "GET /ts": 7, "GET /m": 9,
		"* /multi": 10, "* /any": 11, "* /q": 12, "* /h": 13, "* /hd": 14, "GET /fn": 15, "GET /wh": 16, "* /cors": 17,
		"GET /dup": 37, "GET /api/items": 20, "POST /api/items/{id}": 21, "GET /hs": 22, "GET /ps/a": 23, "GET /nest/x": 24,
		"GET /wrapped/x": 25, "* /wrapped/*": 25, "GET /y": 26, "* /hx/*": 26, "GET /c": 27, "GET /sa": 27, "GET /sb": 28,
		"POST /users/{id}": 30, "GET /users/{id}": 31, "GET /init": 32, "GET /z": 33,
		"GET /p/{id}": 35, "GET /late": 36, "* /lp/*": 37,
	}
	for g := range 4 {
		for k := range 8 {
			want[fmt.Sprintf("GET /conc%d/r%d", g, k)] = int64(g*8 + k + 1)
		}
	}
	return want
}

func muxCopy(t *testing.T, dst, src, to, extra string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "mux", src))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, to), append(b, extra...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func muxDir(t *testing.T, version, main string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "muxapp")
	if err := os.CopyFS(filepath.Join(dst, "routes"), os.DirFS("testdata/mux/routes")); err != nil {
		t.Fatal(err)
	}
	muxCopy(t, dst, main, "main.go", "")
	muxCopy(t, dst, version+"/go.mod", "go.mod", "\nreplace go.otherlode.dev/go => "+repoRoot+"\n")
	muxCopy(t, dst, version+"/go.sum", "go.sum", "")
	return dst
}

func muxEndpoints(got []payload) map[string]*endpoint { return chiEndpoints(got, "gorilla-mux") }

func muxCounted(want map[string]int64) func([]payload) bool { return chiCounted(want, "gorilla-mux") }

func checkMuxCounts(t *testing.T, got []payload, out string) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	want := muxWant()
	eps := muxEndpoints(got)
	for k, n := range want {
		e := eps[k]
		if e == nil {
			t.Errorf("no endpoint %q", k)
			continue
		}
		if e.hits != n {
			t.Errorf("endpoint %q has %d hits, want %d", k, e.hits, n)
		}
	}
	for k := range eps {
		if _, ok := want[k]; !ok {
			t.Errorf("endpoint %q is declared", k)
		}
	}
	for k, e := range endpointsIn(got) {
		if e.loc.Str(5) != "gorilla-mux" && e.loc.Str(5) != "net-http" {
			t.Errorf("endpoint %q of module %q", k, e.loc.Str(5))
		}
	}
	ids := map[int64]string{}
	for k, e := range eps {
		if e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) < 40960+2 || e.loc.Int(1) >= 40960+8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
	m := slotsLine.FindStringSubmatch(out)
	if m == nil || m[1] != "0" || m[2] != fmt.Sprint(muxSlot1) {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 and %d; app output:\n%s", m, muxSlot1, out)
	}
}

func checkMuxNaming(t *testing.T, got []payload) {
	t.Helper()
	eps := muxEndpoints(got)
	loc := func(k string) pbtest.Msg {
		if e := eps[k]; e != nil {
			return e.loc
		}
		t.Errorf("no endpoint %q", k)
		return nil
	}
	const routesFile = "example.com/muxapp/routes/routes.go"
	const mainFile = "example.com/muxapp/main.go"
	named := map[string]naming{
		"GET /": {routesFile, "Hello", ""}, "GET /m": {routesFile, "Other", ""}, "* /multi": {routesFile, "Other", ""},
		"* /files/*": {routesFile, "Hello", ""}, "* /h": {routesFile, "Other", ""}, "GET /fn": {mainFile, "main.func1", ""},
		"GET /wh": {"example.com/muxapp.named", "", ""}, "* /wrapped/*": {mainFile, "wrap.func1", ""},
		"GET /wrapped/x": {routesFile, "Hello", ""}, "GET /y": {routesFile, "Other", ""}, "GET /dup": {routesFile, "", ""},
		"GET /api/items": {routesFile, "Hello", ""}, "POST /api/items/{id}": {routesFile, "Other", ""},
		"GET /init": {routesFile, "Hello", ""}, "GET /z": {routesFile, "Hello", ""}, "GET /late": {routesFile, "Hello", ""},
		"* /lp/*": {routesFile, "Other", ""},
	}
	if !strings.HasPrefix(runtime.Version(), "go1.27") {
		named["* /wrapped/*"] = naming{mainFile, "", ""}
	}
	for k, w := range named {
		l := loc(k)
		if l.Str(7) != w.class || l.Str(8) != w.method || l.Has(11) {
			t.Errorf("endpoint %q: class %q method %q registrant %q, want %+v and no registrant", k, l.Str(7), l.Str(8), l.Str(11), w)
		}
	}
	for k, v := range map[string]string{
		"GET /num/{id}": "GET /num/{id:[0-9]+}", "GET /ts": "GET /ts/", "* /files/*": "/files/", "GET /": "GET /",
		"* /h": "example.com/h", "GET /hs": "GET {sub}.example.com/hs", "POST /api/items/{id}": "POST /api/items/{id}",
		"* /any": "/any", "GET /dup": "GET /dup", "GET /users/{id}": "GET /users/{id:[0-9]+}",
	} {
		if l := loc(k); l.Str(4) != v {
			t.Errorf("endpoint %q verbatim template %q, want %q", k, l.Str(4), v)
		}
	}
	for _, k := range []string{"GET /nilh", "* /nest/*", "* /api/*", "GET /nf/x"} {
		if eps[k] != nil {
			t.Errorf("endpoint %q is declared", k)
		}
	}
}

func TestMuxRoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range muxReleases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, muxDir(t, v, "main.go"), muxRule)
			got, out := runGinApp(t, app, muxCounted(muxWant()))
			checkMuxCounts(t, got, out)
			checkMuxNaming(t, got)
		})
	}
}

func TestMuxRoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range muxReleases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, muxDir(t, v, "main.go"), muxRule, "-race")
			got, out := runGinApp(t, app, muxCounted(muxWant()))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkMuxCounts(t, got, out)
			checkMuxNaming(t, got)
		})
	}
}

func checkMuxShapeOff(t *testing.T, version, main, template, shape string) {
	t.Helper()
	got, out := runGinApp(t, buildEchoRule(t, toolBin, muxDir(t, version, main), muxRule), ginDisabled)
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "gorilla-mux" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 7 || !strings.Contains(d[0].Str(2), template) || !strings.Contains(d[0].Str(2), shape) {
		t.Fatalf("disabled %v, want gorilla-mux routes not counted naming %s and %s", d, template, shape)
	}
	for k, e := range muxEndpoints(got) {
		if e.hits != 0 {
			t.Errorf("endpoint %q has %d hits after the module switched off", k, e.hits)
		}
	}
	if !strings.Contains(out, "served 200 200") || !strings.Contains(out, "ready") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestMuxARouteWithAHandlerAndASubRouterSwitchesTheModuleOff(t *testing.T) {
	for _, v := range muxReleases {
		t.Run(v, func(t *testing.T) {
			checkMuxShapeOff(t, v, "handler-sub/main.go", "/api", "a handler and a sub-router")
		})
	}
}

func TestMuxARouteWithAMatcherAfterItsSubRouterSwitchesTheModuleOff(t *testing.T) {
	for _, v := range muxReleases {
		t.Run(v, func(t *testing.T) {
			checkMuxShapeOff(t, v, "matcher-after/main.go", "/m", "a matcher after its sub-router")
		})
	}
}

func muxModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "github.com", "gorilla", "mux@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("mux %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/gorilla/mux@%s", version, version)
	}
	return dir
}

func checkMuxUnmatched(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "gorilla-mux" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want gorilla-mux unmatched with %q", d, reason)
	}
	if eps := muxEndpoints(got); len(eps) != 0 {
		t.Errorf("routes were declared: %v", eps)
	}
	if !strings.Contains(out, "ready") || !strings.Contains(out, "served 200") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestMuxBeforeTheReadReleasesStaysUnwovenAndServes(t *testing.T) {
	for _, v := range []string{"v1.6.2"} {
		t.Run(v, func(t *testing.T) {
			dir := muxDir(t, v, "plain/main.go")
			got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, muxRule), ginDisabled)
			checkMuxUnmatched(t, got, out, "the body of type Route in gorilla/mux does not match the one otherlode-go read for gorilla/mux 1.7.0 to 1.8.1")
		})
	}
}

func TestMuxWithAChangedBodyStaysUnwovenAndServes(t *testing.T) {
	dir := muxDir(t, "v1.8.1", "plain/main.go")
	copyWritable(t, muxModuleCache(t, "v1.8.1"), filepath.Join(dir, "mux"))
	p := filepath.Join(dir, "mux", "route.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "\tif r.err == nil {\n\t\tr.handler = handler", "\tif r.err == nil {\n\t\t_ = handler\n\t\tr.handler = handler", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/gorilla/mux => ./mux\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, muxRule), ginDisabled)
	checkMuxUnmatched(t, got, out, "the body of Route.Handler in gorilla/mux does not match")
}

func TestMuxInACoverBuildStaysUnwovenAndServes(t *testing.T) {
	app := buildEchoRule(t, toolBin, muxDir(t, "v1.8.1", "plain/main.go"), muxRule, "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkMuxUnmatched(t, got, out, "cover build")
}

func TestMuxInsideTheIncludeRulesStaysUnwovenAndServes(t *testing.T) {
	app := buildEchoRule(t, toolBin, muxDir(t, "v1.8.1", "plain/main.go"), muxRule+",github.com/gorilla/mux")
	got, out := runGinApp(t, app, ginDisabled)
	checkMuxUnmatched(t, got, out, "inside the include rules")
}
