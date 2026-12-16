package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

var echo5Releases = []string{"v5.0.0", "v5.0.3", "v5.1.0", "v5.1.1", "v5.2.0", "v5.2.1", "v5.3.0", "v5.3.1", "v5.4.0", "v5.4.1", "v5.4.7", "v5.5.0"}

func echo5AtLeast(version, min string) bool {
	var a, b, c, d int
	fmt.Sscanf(version, "v5.%d.%d", &a, &b)
	fmt.Sscanf(min, "v5.%d.%d", &c, &d)
	return a*100+b >= c*100+d
}

func echo5Want(version string) map[string]int64 {
	wildStatic := echo5AtLeast(version, "v5.4.7")
	assets := func(prefix string) string {
		if wildStatic {
			return "GET " + prefix + "/*"
		}
		return "GET " + prefix + "*"
	}
	inline := "GET /act/{id\\:cancel}"
	if echo5AtLeast(version, "v5.4.1") {
		inline = "GET /act/{id}:cancel"
	}
	order := []string{
		"GET /", "GET /exact", "GET /sp/long", "GET /sp/lo", "GET /user/{id}", "GET /files/*", "GET /users/{id}/settings",
		"GET /api/v1/items", "POST /api/v1/items/{id}", "* /api/v1/gany", assets("/api/v1/gassets"), "* /any", "GET /match", "POST /match",
		"GET /favicon.ico", assets("/assets"), "GET /fs.txt", assets("/fsassets"), "GET /wrapped", "GET /u/{id}", "GET /dup", "GET /s/*",
		"GET /ra", "PURGE /purge", "GET /tslash", "GET /esc/:verb", inline, "GET /hostshared", "GET /m405", "GET /shared", "GET /init",
	}
	want := map[string]int64{"GET /users/profile/edit": 0, "GET /rm": 0}
	for i, k := range order {
		want[k] = int64(33 + i)
	}
	bare := "GET /fsassets"
	if wildStatic {
		want["GET /assets"], want["GET /api/v1/gassets"] = 0, 0
	} else {
		bare = assets("/fsassets")
	}
	want[bare] += int64(33 + len(order))
	want["GET /readd"] = int64(33 + len(order) + 1)
	want["GET /erdup"] = int64(33 + len(order) + 2)
	if echo5AtLeast(version, "v5.3.0") {
		want["GET /headed"] = int64(33 + len(order) + 3)
		want["OPTIONS /optnil"] = int64(33 + len(order) + 4)
	}
	for g := range 4 {
		for k := range 8 {
			want[fmt.Sprintf("GET /conc%d/r%d", g, k)] = int64(g*8 + k + 1)
		}
	}
	return want
}

func echo5Dir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "echoapp")
	if err := os.CopyFS(filepath.Join(dst, "routes"), os.DirFS("testdata/echo5/routes")); err != nil {
		t.Fatal(err)
	}
	for src, to := range map[string]string{"main.go": "main.go", version + "/go.mod": "go.mod", version + "/go.sum": "go.sum", version + "/head.go": "head.go"} {
		b, err := os.ReadFile(filepath.Join("testdata", "echo5", src))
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

func echo5Endpoints(got []payload) map[string]*endpoint {
	out := map[string]*endpoint{}
	for k, e := range endpointsIn(got) {
		if e.loc.Str(5) == "echo-5" {
			out[k] = e
		}
	}
	return out
}

func echo5Counted(want map[string]int64) func([]payload) bool {
	return func(got []payload) bool {
		if len(disabledIn(got)) > 0 {
			return true
		}
		eps := echo5Endpoints(got)
		for k, n := range want {
			if e := eps[k]; e == nil || e.hits < n {
				return false
			}
		}
		return true
	}
}

func checkEcho5Counts(t *testing.T, version string, got []payload, out string) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	want := echo5Want(version)
	eps := echo5Endpoints(got)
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
		if e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) < 24576+2 || e.loc.Int(1) >= 24576+8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
	m := slotsLine.FindStringSubmatch(out)
	notFound := "2"
	if echo5AtLeast(version, "v5.3.0") {
		notFound = "5"
	}
	if m == nil || m[1] != "0" || m[2] != notFound {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 and %s; app output:\n%s", m, notFound, out)
	}
}

func checkEcho5Naming(t *testing.T, version string, got []payload) {
	t.Helper()
	eps := echo5Endpoints(got)
	loc := func(k string) pbtest.Msg {
		if e := eps[k]; e != nil {
			return e.loc
		}
		t.Errorf("no endpoint %q", k)
		return nil
	}
	const routesFile = "example.com/echoapp/routes/routes.go"
	const routesPkg, mainPkg = "example.com/echoapp/routes", "example.com/echoapp"
	named := map[string]naming{
		"GET /exact":               {routesFile, "Hello", routesPkg},
		"GET /sp/lo":               {routesFile, "Other", routesPkg},
		"GET /users/{id}/settings": {routesFile, "Other", routesPkg},
		"GET /api/v1/items":        {routesFile, "Hello", routesPkg},
		"* /any":                   {routesFile, "Hello", routesPkg},
		"* /api/v1/gany":           {routesFile, "Hello", routesPkg},
		"POST /match":              {routesFile, "Other", routesPkg},
		"GET /init":                {routesFile, "Hello", mainPkg},
		"GET /ra":                  {routesFile, "Hello", mainPkg},
		"GET /erdup":               {routesFile, "Hello", mainPkg},
		"PURGE /purge":             {routesFile, "Hello", routesPkg},
	}
	unnamed := []string{"GET /shared", "GET /u/{id}", "GET /hostshared", "GET /readd"}
	if echo5AtLeast(version, "v5.3.0") {
		unnamed = append(unnamed, "GET /dup", "GET /s/*")
		named["GET /headed"] = naming{routesFile, "Hello", mainPkg}
	} else {
		named["GET /dup"] = naming{routesFile, "Hello", routesPkg}
		named["GET /s/*"] = naming{routesFile, "Hello", routesPkg}
	}
	for k, w := range named {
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
	if echo5AtLeast(version, "v5.3.0") {
		if l := loc("OPTIONS /optnil"); l.Has(7) || l.Has(8) || l.Str(11) != mainPkg || l.Str(4) != "OPTIONS /optnil" {
			t.Errorf("a nil OPTIONS handler %v", l)
		}
	}
	for _, k := range unnamed {
		if l := loc(k); l.Has(7) || l.Has(8) || l.Has(11) {
			t.Errorf("endpoint %q, which registrations disagree on, names %v", k, l)
		}
	}
	for k := range eps {
		if strings.HasPrefix(k, "echo_route_not_found") || strings.Contains(k, "/panics") || strings.Contains(k, "/rnil") || strings.Contains(k, "/nilfn") || strings.HasPrefix(k, "GET /u/{name}") {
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

func TestEcho5RoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range echo5Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoIn(t, toolBin, echo5Dir(t, v))
			got, out := runGinApp(t, app, echo5Counted(echo5Want(v)))
			checkEcho5Counts(t, v, got, out)
			checkEcho5Naming(t, v, got)
		})
	}
}

func TestEcho5RoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range echo5Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoIn(t, toolBin, echo5Dir(t, v), "-race")
			got, out := runGinApp(t, app, echo5Counted(echo5Want(v)))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkEcho5Counts(t, v, got, out)
			checkEcho5Naming(t, v, got)
		})
	}
}

func TestEcho5OnACustomRouterIsRoutesNotCountedAndNamesTheType(t *testing.T) {
	for _, v := range []string{"v5.0.0", "v5.5.0"} {
		t.Run(v, func(t *testing.T) {
			dir := echo5Dir(t, v)
			b, err := os.ReadFile("testdata/echo5/custom/main.go")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "main.go"), b, 0o644); err != nil {
				t.Fatal(err)
			}
			os.Remove(filepath.Join(dir, "head.go"))
			got, out := runGinApp(t, buildEchoIn(t, toolBin, dir), ginDisabled)
			var d []pbtest.Msg
			for _, m := range disabledIn(got) {
				if m.Str(1) == "echo-5" {
					d = append(d, m)
				}
			}
			if len(d) != 1 || d[0].Uint(4) != 7 || !strings.Contains(d[0].Str(2), "*main.myRouter") {
				t.Fatalf("disabled %v, want echo-5 routes not counted naming *main.myRouter", d)
			}
			if eps := echo5Endpoints(got); eps["GET /c"] != nil {
				t.Errorf("a route of the custom router was declared: %v", slices.Sorted(maps.Keys(eps)))
			}
			if !strings.Contains(out, "served 200 200") || !strings.Contains(out, "ready") {
				t.Errorf("the app did not serve:\n%s", out)
			}
		})
	}
}

func echo5ModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "github.com", "labstack", "echo", "v5@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("echo %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/labstack/echo/v5@%s", version, version)
	}
	return dir
}

func checkEcho5Off(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "echo-5" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want echo-5 unmatched with %q", d, reason)
	}
	if eps := echo5Endpoints(got); len(eps) != 0 {
		t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
	}
	if !strings.Contains(out, "ready") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestEcho5WithAChangedBodyStaysUnwovenAndLinks(t *testing.T) {
	dir := echo5Dir(t, "v5.5.0")
	copyWritable(t, echo5ModuleCache(t, "v5.5.0"), filepath.Join(dir, "echo"))
	p := filepath.Join(dir, "echo", "router.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "pathValues = pathValues[0:currentNode.paramsCount]\n", "pathValues = pathValues[0:currentNode.paramsCount:currentNode.paramsCount]\n", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/labstack/echo/v5 => ./echo\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoIn(t, toolBin, dir), ginDisabled)
	checkEcho5Off(t, got, out, "(*DefaultRouter).Route")
}

func TestEcho5InACoverBuildStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoIn(t, toolBin, echo5Dir(t, "v5.5.0"), "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkEcho5Off(t, got, out, "cover build")
}

func TestEcho5InsideTheIncludeRulesStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, echo5Dir(t, "v5.5.0"), echoRule+",github.com/labstack/echo/v5")
	got, out := runGinApp(t, app, ginDisabled)
	checkEcho5Off(t, got, out, "inside the include rules")
}
