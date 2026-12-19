package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

const chi5Rule = "OTHERLODE_INCLUDE_PACKAGES=example.com/chiapp"

var chi5Releases = []string{"v5.0.0", "v5.0.1", "v5.0.7", "v5.0.8", "v5.0.10", "v5.0.11", "v5.0.12", "v5.1.0", "v5.2.1", "v5.2.2", "v5.2.3", "v5.2.5", "v5.3.0", "v5.3.1", "v5.3.2", "v5.5.0"}

var chi5RaceReleases = []string{"v5.0.0", "v5.0.12", "v5.2.3", "v5.5.0"}

const chi5Slot1 = 612

func chi5Want() map[string]int64 {
	want := map[string]int64{"* /hga": 0, "GET /nilh": 0}
	groups := []string{
		"GET /", "GET /exact", "GET /user/{id}", "GET /num/{id}", "GET /files/*", "GET /ts", "GET /method", "POST /mf", "* /handle", "* /hf",
		"CONNECT /v/connect", "DELETE /v/delete", "HEAD /v/head", "OPTIONS /v/options", "PATCH /v/patch", "POST /v/post", "PUT /v/put", "TRACE /v/trace",
		"GET /with", "GET /group", "GET /api/items", "POST /api/items/{id}", "GET /api", "GET /sub/a", "GET /sub", "GET /mid/inner/deep", "GET /mid/m",
		"* /plain/*", "* /shape/*", "* /wrapped/*|GET /wrapped/x", "* /hx/*|GET /hx/hx/y", "GET /wh", "GET /fn", "GET /init", "GET /z",
	}
	for i, g := range groups {
		for k := range strings.SplitSeq(g, "|") {
			want[k] = int64(33 + i)
		}
	}
	n := int64(len(groups))
	step := func(k int64) int64 { return 33 + n + k }
	want["GET /p/{name}"] = step(1)
	want["GET /dup"] = step(2) + step(8)
	want["* /vh"] = step(3) + step(10)
	want["GET /hg"] = step(4) + step(11)
	want["* /hgb"] = step(5)
	want["GET /hga"] = step(6)
	want["GET /vm/q"] = step(7) + step(15)
	want["POST /vh"] = step(9)
	want["* /hg"] = step(12)
	want["GET /vm/*"] = step(13)
	want["GET /late"] = step(14)
	for g := range 4 {
		for k := range 8 {
			want[fmt.Sprintf("GET /conc%d/r%d", g, k)] = int64(g*8 + k + 1)
		}
	}
	return want
}

func chi5Dir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "chiapp")
	if err := os.CopyFS(filepath.Join(dst, "routes"), os.DirFS("testdata/chi5/routes")); err != nil {
		t.Fatal(err)
	}
	chi5Copy(t, dst, "main.go", "main.go", "")
	chi5Copy(t, dst, version+"/go.mod", "go.mod", "\nreplace go.otherlode.dev/go => "+repoRoot+"\n")
	chi5Copy(t, dst, version+"/go.sum", "go.sum", "")
	return dst
}

func chi5Copy(t *testing.T, dst, src, to, extra string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "chi5", src))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, to), append(b, extra...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chi5Endpoints(got []payload) map[string]*endpoint { return chiEndpoints(got, "chi-5") }

func chiEndpoints(got []payload, module string) map[string]*endpoint {
	out := map[string]*endpoint{}
	for k, e := range endpointsIn(got) {
		if e.loc.Str(5) == module {
			out[k] = e
		}
	}
	return out
}

func chi5Counted(want map[string]int64) func([]payload) bool { return chiCounted(want, "chi-5") }

func chiCounted(want map[string]int64, module string) func([]payload) bool {
	return func(got []payload) bool {
		if len(disabledIn(got)) > 0 {
			return true
		}
		eps := chiEndpoints(got, module)
		for k, n := range want {
			if e := eps[k]; e == nil || e.hits < n {
				return false
			}
		}
		return true
	}
}

func checkChi5Counts(t *testing.T, got []payload, out string) {
	t.Helper()
	checkChiCounts(t, got, out, "chi-5", 32768)
}

func checkChiCounts(t *testing.T, got []payload, out, module string, base int64) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	want := chi5Want()
	eps := chiEndpoints(got, module)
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
		if e.loc.Str(5) != module && e.loc.Str(5) != "net-http" {
			t.Errorf("endpoint %q of module %q", k, e.loc.Str(5))
		}
	}
	ids := map[int64]string{}
	for k, e := range eps {
		if e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) < base+2 || e.loc.Int(1) >= base+8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
	m := slotsLine.FindStringSubmatch(out)
	if m == nil || m[1] != "0" || m[2] != fmt.Sprint(chi5Slot1) {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 and %d; app output:\n%s", m, chi5Slot1, out)
	}
}

func checkChi5Naming(t *testing.T, got []payload) {
	t.Helper()
	checkChiNaming(t, got, "chi-5", "github.com/go-chi/chi/v5")
}

func checkChiNaming(t *testing.T, got []payload, module, pkg string) {
	t.Helper()
	eps := chiEndpoints(got, module)
	loc := func(k string) pbtest.Msg {
		if e := eps[k]; e != nil {
			return e.loc
		}
		t.Errorf("no endpoint %q", k)
		return nil
	}
	const routesFile = "example.com/chiapp/routes/routes.go"
	const mainFile = "example.com/chiapp/main.go"
	named := map[string]naming{
		"GET /exact": {routesFile, "Hello", ""}, "GET /method": {routesFile, "Other", ""}, "POST /mf": {routesFile, "Other", ""},
		"* /handle": {routesFile, "Hello", ""}, "* /hf": {routesFile, "Other", ""}, "GET /with": {routesFile, "Hello", ""},
		"GET /group": {routesFile, "Other", ""}, "GET /api/items": {routesFile, "Hello", ""}, "POST /api/items/{id}": {routesFile, "Other", ""},
		"GET /api": {routesFile, "Other", ""}, "GET /sub/a": {routesFile, "Hello", ""}, "GET /mid/m": {routesFile, "Other", ""},
		"* /plain/*": {routesFile, "Hello", ""}, "* /shape/*": {"example.com/chiapp/routes.Shape", "", ""},
		"* /wrapped/*": {mainFile, "wrap.func1", ""}, "GET /wrapped/x": {routesFile, "Hello", ""}, "GET /fn": {mainFile, "main.func1", ""},
		"GET /wh": {"example.com/chiapp.named", "", ""}, "POST /vh": {routesFile, "Other", ""}, "* /vh": {routesFile, "Hello", ""},
		"* /hg": {routesFile, "Other", ""}, "* /hgb": {routesFile, "Other", ""}, "GET /hga": {routesFile, "Hello", ""},
		"GET /dup": {routesFile, "", ""}, "GET /hg": {routesFile, "", ""}, "GET /num/{id}": {routesFile, "", ""},
		"GET /vm/*": {routesFile, "Other", ""}, "GET /late": {routesFile, "Hello", ""}, "GET /init": {routesFile, "Hello", ""},
		"GET /z": {routesFile, "Hello", ""}, "GET /hx/hx/y": {routesFile, "Other", ""}, "* /hx/*": {pkg + ".Mux", "", ""},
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
	if l := loc("GET /nilh"); l.Has(7) || l.Has(8) || l.Has(11) {
		t.Errorf("a nil handler names %v", l)
	}
	for k, v := range map[string]string{
		"GET /num/{id}": "GET /num/{id:[0-9]+}", "GET /ts": "GET /ts", "GET /api": "GET /api/", "GET /sub": "GET /sub/", "GET /files/*": "GET /files/*",
		"GET /": "GET /", "GET /hx/hx/y": "GET /hx/hx/y", "* /handle": "/handle", "GET /mid/inner/deep": "GET /mid/inner/deep",
		"GET /vm/q": "GET /vm/q", "POST /api/items/{id}": "POST /api/items/{id}",
	} {
		if l := loc(k); l.Str(4) != v {
			t.Errorf("endpoint %q verbatim template %q, want %q", k, l.Str(4), v)
		}
	}
	for k := range eps {
		if strings.Contains(k, "never") || k == "GET /p/{id}" || strings.HasPrefix(k, "GET /nf") {
			t.Errorf("endpoint %q is declared", k)
		}
	}
}

func TestChi5RoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range chi5Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, chi5Dir(t, v), chi5Rule)
			got, out := runGinApp(t, app, chi5Counted(chi5Want()))
			checkChi5Counts(t, got, out)
			checkChi5Naming(t, got)
		})
	}
}

func TestChi5RoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range chi5RaceReleases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, chi5Dir(t, v), chi5Rule, "-race")
			got, out := runGinApp(t, app, chi5Counted(chi5Want()))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkChi5Counts(t, got, out)
			checkChi5Naming(t, got)
		})
	}
}

func chi5LockWant() map[string]int64 {
	want := map[string]int64{"GET /root": 40, "GET /api/a": 40, "GET /da": 40, "GET /db": 40, "GET /m/s39": 40}
	for i := range 8 {
		want[fmt.Sprintf("GET /api/n%d", i)] = 40
		want[fmt.Sprintf("GET /late%d", i)] = 40
	}
	for i := range 39 {
		want[fmt.Sprintf("GET /m/s%d", i)] = 0
	}
	return want
}

func TestChi5RegistrationsDuringAFirstRequestAreAllDeclaredAndCounted(t *testing.T) {
	for _, c := range []struct {
		version string
		flags   []string
	}{{"v5.0.0", nil}, {"v5.5.0", nil}, {"v5.0.0", []string{"-race"}}, {"v5.5.0", []string{"-race"}}} {
		t.Run(c.version+strings.Join(c.flags, ""), func(t *testing.T) {
			dir := chi5Dir(t, c.version)
			chi5Copy(t, dir, "lock/main.go", "main.go", "")
			app := buildEchoRule(t, toolBin, dir, chi5Rule, c.flags...)
			want := chi5LockWant()
			got, out := runGinApp(t, app, chi5Counted(want))
			if strings.Contains(out, "DATA RACE") || strings.Contains(out, "panic") {
				t.Fatalf("race report or crash:\n%s", out)
			}
			if d := disabledIn(got); len(d) != 0 {
				t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
			}
			eps := chi5Endpoints(got)
			for k, n := range want {
				switch e := eps[k]; {
				case e == nil:
					t.Errorf("no endpoint %q", k)
				case e.hits != n:
					t.Errorf("endpoint %q has %d hits, want %d", k, e.hits, n)
				}
			}
			if len(eps) != len(want) {
				t.Errorf("%d endpoints are declared, want %d", len(eps), len(want))
			}
		})
	}
}

func TestChi5ASubMuxUnderTwoPrefixesSwitchesTheModuleOff(t *testing.T) {
	for _, v := range []string{"v5.0.0", "v5.5.0"} {
		t.Run(v, func(t *testing.T) {
			dir := chi5Dir(t, v)
			chi5Copy(t, dir, "double/main.go", "main.go", "")
			got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, chi5Rule), ginDisabled)
			var d []pbtest.Msg
			for _, m := range disabledIn(got) {
				if m.Str(1) == "chi-5" {
					d = append(d, m)
				}
			}
			if len(d) != 1 || d[0].Uint(4) != 7 || !strings.Contains(d[0].Str(2), "one of them /two/*, and chi counts no route") {
				t.Fatalf("disabled %v, want chi-5 routes not counted naming /two/*", d)
			}
			for k, e := range chi5Endpoints(got) {
				if e.hits != 0 {
					t.Errorf("endpoint %q has %d hits after the module switched off", k, e.hits)
				}
			}
			if !strings.Contains(out, "served 200 200 200") || !strings.Contains(out, "ready") {
				t.Errorf("the app did not serve:\n%s", out)
			}
		})
	}
}

func chi5ModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "github.com", "go-chi", "chi", "v5@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("chi %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/go-chi/chi/v5@%s", version, version)
	}
	return dir
}

func checkChi5Off(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	checkChiOff(t, got, out, "chi-5", reason)
}

func checkChiOff(t *testing.T, got []payload, out, module, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == module {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want %s unmatched with %q", d, module, reason)
	}
	if eps := chiEndpoints(got, module); len(eps) != 0 {
		t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
	}
	if !strings.Contains(out, "ready") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestChi5WithAChangedBodyStaysUnwovenAndLinks(t *testing.T) {
	dir := chi5Dir(t, "v5.5.0")
	copyWritable(t, chi5ModuleCache(t, "v5.5.0"), filepath.Join(dir, "chi"))
	p := filepath.Join(dir, "chi", "tree.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "rctx.routeParams.Keys = append(rctx.routeParams.Keys, h.paramKeys...)\n\t\t\t\t\treturn xn", "rctx.routeParams.Keys = append(rctx.routeParams.Keys, h.paramKeys[:]...)\n\t\t\t\t\treturn xn", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/go-chi/chi/v5 => ./chi\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, chi5Rule), ginDisabled)
	checkChi5Off(t, got, out, "node.findRoute")
}

func TestChi5InACoverBuildStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi5Dir(t, "v5.5.0"), chi5Rule, "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkChi5Off(t, got, out, "cover build")
}

func TestChi5InsideTheIncludeRulesStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi5Dir(t, "v5.5.0"), chi5Rule+",github.com/go-chi/chi/v5")
	got, out := runGinApp(t, app, ginDisabled)
	checkChi5Off(t, got, out, "inside the include rules")
}
