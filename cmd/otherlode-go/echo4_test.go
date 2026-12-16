package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

const echoRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/echoapp"

var echo4Releases = []string{"v4.11.4", "v4.12.0", "v4.13.0", "v4.14.0", "v4.16.6"}

func echo4AtLeast(version, min string) bool {
	var a, b, c, d int
	fmt.Sscanf(version, "v4.%d.%d", &a, &b)
	fmt.Sscanf(min, "v4.%d.%d", &c, &d)
	return a*1000+b >= c*1000+d
}

func echo4Want(version string) map[string]int64 {
	latest := echo4AtLeast(version, "v4.16.6")
	wild, inline := "*", "GET /act/{id\\:cancel}"
	assets := func(prefix string) string {
		if latest {
			return "GET " + prefix + "/*"
		}
		return "GET " + prefix + wild
	}
	if latest {
		inline = "GET /act/{id}:cancel"
	}
	order := []string{
		"GET /", "GET /exact", "GET /sp/long", "GET /sp/lo", "GET /user/{id}", "GET /files/*", "GET /users/{id}/settings",
		"GET /api/v1/items", "POST /api/v1/items/{id}", "* /api/v1/gany", assets("/api/v1/gassets"), "* /any", "GET /match", "POST /match",
		"GET /favicon.ico", assets("/assets"), "GET /fs.txt", assets("/fsassets"), "GET /wrapped", "GET /u/{id}", "GET /dup", "GET /s/*",
		"GET /ra", "PURGE /purge", "GET /tslash", "GET /esc/:verb", inline, "GET /hostshared", "GET /m405", "GET /shared", "GET /init",
	}
	want := map[string]int64{"GET /users/profile/edit": 0, "GET /nilfn": 0}
	for i, k := range order {
		want[k] = int64(33 + i)
	}
	if latest {
		want["GET /assets"], want["GET /api/v1/gassets"] = 0, 0
	}
	if bare := int64(33 + len(order)); latest {
		want["GET /fsassets"] = bare
	} else {
		want[assets("/fsassets")] += bare
	}
	for g := range 4 {
		for k := range 8 {
			want[fmt.Sprintf("GET /conc%d/r%d", g, k)] = int64(g*8 + k + 1)
		}
	}
	return want
}

func echo4Dir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "echoapp")
	if err := os.CopyFS(filepath.Join(dst, "routes"), os.DirFS("testdata/echo4/routes")); err != nil {
		t.Fatal(err)
	}
	for src, to := range map[string]string{"main.go": "main.go", version + "/go.mod": "go.mod", version + "/go.sum": "go.sum"} {
		b, err := os.ReadFile(filepath.Join("testdata", "echo4", src))
		if err != nil {
			t.Fatal(err)
		}
		if src == version+"/go.mod" {
			b = append(b, []byte("\nreplace go.otherlode.dev/go => "+repoRoot+"\n")...)
		}
		if err := os.WriteFile(filepath.Join(dst, to), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func buildEchoIn(t *testing.T, tool, dir string, flags ...string) string {
	t.Helper()
	return buildEchoRule(t, tool, dir, echoRule, flags...)
}

func buildEchoRule(t *testing.T, tool, dir, rule string, flags ...string) string {
	t.Helper()
	args := append([]string{"build"}, flags...)
	args = append(args, "-o", "app", ".")
	if out, err := runIn(dir, goEnv(rule), tool, args...); err != nil {
		t.Fatalf("%s %v: %v\n%s\nIf a module is missing, run: GOPROXY=https://proxy.golang.org go mod download", tool, args, err, out)
	}
	return filepath.Join(dir, "app")
}

func echoEndpoints(got []payload) map[string]*endpoint {
	out := map[string]*endpoint{}
	for k, e := range endpointsIn(got) {
		if e.loc.Str(5) == "echo-4" {
			out[k] = e
		}
	}
	return out
}

func echoCounted(want map[string]int64) func([]payload) bool {
	return func(got []payload) bool {
		if len(disabledIn(got)) > 0 {
			return true
		}
		eps := echoEndpoints(got)
		for k, n := range want {
			if e := eps[k]; e == nil || e.hits < n {
				return false
			}
		}
		return true
	}
}

var slotsLine = regexp.MustCompile(`(?m)^slots (\d+) (\d+)$`)

func checkEchoCounts(t *testing.T, version string, got []payload, out string) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	want := echo4Want(version)
	eps := echoEndpoints(got)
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
	if len(endpointsIn(got)) != len(eps) {
		t.Errorf("endpoints of another module: %v", endpointsIn(got))
	}
	ids := map[int64]string{}
	for k, e := range eps {
		if e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) < 16384+2 || e.loc.Int(1) >= 16384+8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
	m := slotsLine.FindStringSubmatch(out)
	if m == nil || m[1] != "0" || m[2] != "3" {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 and 3; app output:\n%s", m, out)
	}
}

func checkEchoNaming(t *testing.T, version string, got []payload) {
	t.Helper()
	eps := echoEndpoints(got)
	loc := func(k string) pbtest.Msg {
		if e := eps[k]; e != nil {
			return e.loc
		}
		t.Errorf("no endpoint %q", k)
		return nil
	}
	const routesFile = "example.com/echoapp/routes/routes.go"
	const routesPkg, mainPkg = "example.com/echoapp/routes", "example.com/echoapp"
	for k, w := range map[string]naming{
		"GET /exact":               {routesFile, "Hello", routesPkg},
		"GET /sp/lo":               {routesFile, "Other", routesPkg},
		"GET /users/{id}/settings": {routesFile, "Other", routesPkg},
		"GET /api/v1/items":        {routesFile, "Hello", routesPkg},
		"* /any":                   {routesFile, "Hello", routesPkg},
		"* /api/v1/gany":           {routesFile, "Hello", routesPkg},
		"POST /match":              {routesFile, "Other", routesPkg},
		"GET /init":                {routesFile, "Hello", mainPkg},
		"GET /ra":                  {routesFile, "Hello", mainPkg},
		"PURGE /purge":             {routesFile, "Hello", routesPkg},
	} {
		l := loc(k)
		if l.Str(7) != w.class || l.Str(8) != w.method || l.Str(11) != w.registrant || !l.Has(9) {
			t.Errorf("endpoint %q: class %q method %q descriptor %q registrant %q, want %+v", k, l.Str(7), l.Str(8), l.Str(9), l.Str(11), w)
		}
	}
	for k, v := range map[string]string{
		"GET /user/{id}": "GET /user/:id", "* /any": "/any", "GET /files/*": "GET /files/*", "GET /tslash": "GET /tslash/",
		"POST /api/v1/items/{id}": "POST /api/v1/items/:id", "GET /favicon.ico": "GET /favicon.ico", "GET /esc/:verb": "GET /esc/\\:verb",
		"* /api/v1/gany": "/api/v1/gany", "GET /": "GET /",
	} {
		if l := loc(k); l.Str(4) != v {
			t.Errorf("endpoint %q verbatim template %q, want %q", k, l.Str(4), v)
		}
	}
	if l := loc("GET /nilfn"); l.Has(7) || l.Has(8) || l.Str(11) != mainPkg {
		t.Errorf("a nil handler %v", l)
	}
	for _, k := range []string{"GET /shared", "GET /u/{id}", "GET /dup", "GET /s/*", "GET /hostshared"} {
		if l := loc(k); l.Has(7) || l.Has(8) || l.Has(11) {
			t.Errorf("endpoint %q, which registrations disagree on, names %v", k, l)
		}
	}
	for k := range eps {
		if strings.HasPrefix(k, "echo_route_not_found") || strings.Contains(k, "/panics") || strings.Contains(k, "/rnil") || strings.HasPrefix(k, "GET /u/{name}") {
			t.Errorf("endpoint %q is declared", k)
		}
	}
	for _, k := range []string{"GET /wrapped", "GET /favicon.ico", "GET /fs.txt"} {
		if l := loc(k); !l.Has(7) || l.Str(11) == "" {
			t.Errorf("endpoint %q location %v", k, l)
		}
	}
	if l := loc("GET /wrapped"); l.Str(11) != mainPkg || strings.Contains(l.Str(7), "example.com/echoapp") {
		t.Errorf("wrapped handler %v", l)
	}
	for k, e := range eps {
		if strings.Contains(k, "assets") && (!e.loc.Has(7) || e.loc.Str(11) == "") {
			t.Errorf("static route %q %v", k, e.loc)
		}
	}
}

func TestEcho4RoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range echo4Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoIn(t, toolBin, echo4Dir(t, v))
			got, out := runGinApp(t, app, echoCounted(echo4Want(v)))
			checkEchoCounts(t, v, got, out)
			checkEchoNaming(t, v, got)
		})
	}
}

func TestEcho4RoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range echo4Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoIn(t, toolBin, echo4Dir(t, v), "-race")
			got, out := runGinApp(t, app, echoCounted(echo4Want(v)))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkEchoCounts(t, v, got, out)
			checkEchoNaming(t, v, got)
		})
	}
}

func echoModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "github.com", "labstack", "echo", "v4@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("echo %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/labstack/echo/v4@%s", version, version)
	}
	return dir
}

func checkEchoOff(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "echo-4" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want echo-4 unmatched with %q", d, reason)
	}
	if eps := echoEndpoints(got); len(eps) != 0 {
		t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
	}
	if !strings.Contains(out, "ready") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestEcho4WithAChangedBodyStaysUnwovenAndLinks(t *testing.T) {
	dir := echo4Dir(t, "v4.16.6")
	copyWritable(t, echoModuleCache(t, "v4.16.6"), filepath.Join(dir, "echo"))
	p := filepath.Join(dir, "echo", "router.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "ctx.pnames = rPNames\n", "ctx.pnames = rPNames[:len(rPNames):len(rPNames)]\n", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/labstack/echo/v4 => ./echo\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoIn(t, toolBin, dir), ginDisabled)
	checkEchoOff(t, got, out, "(*Router).Find")
}

func TestEcho4InACoverBuildStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoIn(t, toolBin, echo4Dir(t, "v4.16.6"), "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkEchoOff(t, got, out, "cover build")
}

func TestEcho4InsideTheIncludeRulesStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, echo4Dir(t, "v4.16.6"), echoRule+",github.com/labstack/echo/v4")
	got, out := runGinApp(t, app, ginDisabled)
	checkEchoOff(t, got, out, "inside the include rules")
}

func TestGinEchoV4EchoV5AndChiV5LinkedTogetherAreCountedByTheirOwnModules(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "echoapp")
	copyWritable(t, "testdata/echo4/both", dst)
	gomod, _ := os.ReadFile(filepath.Join(dst, "go.mod"))
	if err := os.WriteFile(filepath.Join(dst, "go.mod"), append(gomod, []byte("\nreplace go.otherlode.dev/go => "+repoRoot+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	app := buildEchoIn(t, toolBin, dst)
	got, out := runGinApp(t, app, func(got []payload) bool {
		e, g, f, c := echoEndpoints(got)["GET /e/{id}"], ginEndpoints(got)["GET /g/{id}"], echo5Endpoints(got)["GET /f/{id}"], chi5Endpoints(got)["GET /c/{id}"]
		return len(disabledIn(got)) > 0 || e != nil && g != nil && f != nil && c != nil && e.hits == 2 && g.hits == 1 && f.hits == 3 && c.hits == 4
	})
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled %v\n%s", d, out)
	}
	e, g, f, c := echoEndpoints(got)["GET /e/{id}"], ginEndpoints(got)["GET /g/{id}"], echo5Endpoints(got)["GET /f/{id}"], chi5Endpoints(got)["GET /c/{id}"]
	if c == nil || c.hits != 4 || c.loc.Int(1) < 32768 {
		t.Fatalf("chi v5 %v", c)
	}
	if e == nil || g == nil || f == nil || e.hits != 2 || g.hits != 1 || f.hits != 3 || e.loc.Int(1) < 16384 || e.loc.Int(1) >= 24576 || g.loc.Int(1) < 8192 || g.loc.Int(1) >= 16384 || f.loc.Int(1) < 24576 || f.loc.Int(1) >= 32768 {
		t.Fatalf("echo v4 %v gin %v echo v5 %v", e, g, f)
	}
}
