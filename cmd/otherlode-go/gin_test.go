package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

const ginRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/ginapp"

var ginReleases = []string{"v1.9.1", "v1.10.1", "v1.11.0", "v1.12.0"}

var ginWant = concurrentWant(map[string]int64{
	"GET /exact": 2, "GET /sp/long": 2, "GET /sp/lo": 1, "GET /user/{id}": 1, "GET /files/*": 1,
	"GET /users/profile/edit": 0, "GET /users/{id}/settings": 1, "GET /api/v1/items": 1, "POST /api/v1/items/{id}": 1,
	"* /any": 2, "GET /match": 1, "POST /match": 1, "GET /favicon.ico": 2, "GET /assets/*": 2, "GET /fs.txt": 2,
	"GET /wrapped": 1, "GET /init": 1, "GET /tsr": 0, "GET /shared": 2, "GET /nilfn": 0, "GET /hc": 1,
})

func concurrentWant(m map[string]int64) map[string]int64 {
	for g := range 4 {
		for k := range 8 {
			m[fmt.Sprintf("GET /conc%d/r%d", g, k)] = int64(g*8 + k + 1)
		}
	}
	return m
}

func ginDir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "ginapp")
	if err := os.CopyFS(filepath.Join(dst, "routes"), os.DirFS("testdata/gin/routes")); err != nil {
		t.Fatal(err)
	}
	for src, to := range map[string]string{"main.go": "main.go", version + "/go.mod": "go.mod", version + "/go.sum": "go.sum"} {
		b, err := os.ReadFile(filepath.Join("testdata", "gin", src))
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

func buildGinIn(t *testing.T, tool, dir string, flags ...string) string {
	t.Helper()
	return buildGinRule(t, tool, dir, ginRule, flags...)
}

func buildGinRule(t *testing.T, tool, dir, rule string, flags ...string) string {
	t.Helper()
	args := append([]string{"build"}, flags...)
	args = append(args, "-o", "app", ".")
	if out, err := runIn(dir, goEnv(rule), tool, args...); err != nil {
		t.Fatalf("%s %v: %v\n%s\nIf a module is missing, run: GOPROXY=https://proxy.golang.org go mod download", tool, args, err, out)
	}
	return filepath.Join(dir, "app")
}

func runGinApp(t *testing.T, bin string, done func([]payload) bool) ([]payload, string) {
	t.Helper()
	col, url := newCollector(t)
	out := startApp(t, bin, appEnv(url))
	deadline := time.After(40 * time.Second)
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
			t.Fatalf("timed out with %d payloads; disabled %v; app output:\n%s", len(got), disabledIn(got), out)
		}
	}
	time.Sleep(1500 * time.Millisecond)
	col.mu.Lock()
	got := slices.Clone(col.got)
	col.mu.Unlock()
	return got, out.String()
}

func ginEndpoints(got []payload) map[string]*endpoint {
	out := map[string]*endpoint{}
	for k, e := range endpointsIn(got) {
		if e.loc.Str(5) == "gin" {
			out[k] = e
		}
	}
	return out
}

func ginCounted(got []payload) bool {
	if len(disabledIn(got)) > 0 {
		return true
	}
	eps := ginEndpoints(got)
	for k, n := range ginWant {
		if e := eps[k]; e == nil || e.hits < n {
			return false
		}
	}
	return true
}

func checkGinCounts(t *testing.T, got []payload, out string) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	eps := ginEndpoints(got)
	for k, n := range ginWant {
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
		if _, ok := ginWant[k]; !ok {
			t.Errorf("endpoint %q is declared", k)
		}
	}
	if len(endpointsIn(got)) != len(eps) {
		t.Errorf("endpoints of another module: %v", endpointsIn(got))
	}
	ids := map[int64]string{}
	for k, e := range eps {
		if e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) <= 8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
}

func checkGinNaming(t *testing.T, got []payload) {
	t.Helper()
	eps := ginEndpoints(got)
	const routesFile = "example.com/ginapp/routes/routes.go"
	const routesPkg, mainPkg = "example.com/ginapp/routes", "example.com/ginapp"
	for k, w := range map[string]naming{
		"GET /exact":               {routesFile, "Hello", routesPkg},
		"GET /sp/lo":               {routesFile, "Other", routesPkg},
		"GET /users/{id}/settings": {routesFile, "Other", routesPkg},
		"GET /api/v1/items":        {routesFile, "Hello", routesPkg},
		"* /any":                   {routesFile, "Hello", routesPkg},
		"POST /match":              {routesFile, "Other", routesPkg},
		"GET /init":                {routesFile, "Hello", mainPkg},
	} {
		l := eps[k].loc
		if l.Str(7) != w.class || l.Str(8) != w.method || l.Str(11) != w.registrant || !l.Has(9) {
			t.Errorf("endpoint %q: class %q method %q descriptor %q registrant %q, want %+v", k, l.Str(7), l.Str(8), l.Str(9), l.Str(11), w)
		}
	}
	for k, v := range map[string]string{
		"GET /user/{id}": "GET /user/:id", "* /any": "/any", "GET /files/*": "GET /files/*path", "GET /assets/*": "GET /assets/*filepath",
		"POST /api/v1/items/{id}": "POST /api/v1/items/:id", "GET /favicon.ico": "GET /favicon.ico",
	} {
		if l := eps[k].loc; l.Str(4) != v {
			t.Errorf("endpoint %q verbatim template %q, want %q", k, l.Str(4), v)
		}
	}
	if l := eps["GET /nilfn"].loc; l.Has(7) || l.Has(8) || l.Str(11) != mainPkg {
		t.Errorf("a nil handler %v", l)
	}
	if l := eps["GET /shared"].loc; l.Has(7) || l.Has(8) || l.Has(11) {
		t.Errorf("a route two registrations disagree on names %v", l)
	}
	for _, k := range []string{"GET /wrapped", "GET /assets/*", "GET /favicon.ico"} {
		if l := eps[k].loc; !l.Has(7) || l.Str(11) == "" {
			t.Errorf("endpoint %q location %v", k, l)
		}
	}
	if l := eps["GET /wrapped"].loc; l.Str(11) != mainPkg || strings.Contains(l.Str(7), "example.com/ginapp") {
		t.Errorf("wrapped handler %v", l)
	}
	if l := eps["GET /assets/*"].loc; l.Str(11) != routesPkg {
		t.Errorf("static route %v", l)
	}
}

func TestGinRoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range ginReleases {
		t.Run(v, func(t *testing.T) {
			app := buildGinIn(t, toolBin, ginDir(t, v))
			got, out := runGinApp(t, app, ginCounted)
			checkGinCounts(t, got, out)
			checkGinNaming(t, got)
		})
	}
}

func TestGinRoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range ginReleases {
		t.Run(v, func(t *testing.T) {
			app := buildGinIn(t, toolBin, ginDir(t, v), "-race")
			got, out := runGinApp(t, app, ginCounted)
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkGinCounts(t, got, out)
			checkGinNaming(t, got)
		})
	}
}

func copyWritable(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func ginModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "github.com", "gin-gonic", "gin@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("gin %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/gin-gonic/gin@%s", version, version)
	}
	return dir
}

func checkGinOff(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "gin" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want gin unmatched with %q", d, reason)
	}
	if eps := ginEndpoints(got); len(eps) != 0 {
		t.Errorf("routes were declared: %v", slices.Sorted(maps.Keys(eps)))
	}
	if !strings.Contains(out, "ready") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func ginDisabled(got []payload) bool { return len(disabledIn(got)) > 0 }

func TestGinWithAChangedBodyStaysUnwovenAndLinks(t *testing.T) {
	dir := ginDir(t, "v1.12.0")
	copyWritable(t, ginModuleCache(t, "v1.12.0"), filepath.Join(dir, "gin"))
	p := filepath.Join(dir, "gin", "gin.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "rPath := c.Request.URL.Path\n", "rPath := c.Request.URL.Path + \"\"\n", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/gin-gonic/gin => ./gin\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildGinIn(t, toolBin, dir), ginDisabled)
	checkGinOff(t, got, out, "(*Engine).handleHTTPRequest")
}

func TestGinInACoverBuildStaysUnwovenAndLinks(t *testing.T) {
	app := buildGinIn(t, toolBin, ginDir(t, "v1.12.0"), "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkGinOff(t, got, out, "cover build")
}

func TestGinInsideTheIncludeRulesStaysUnwovenAndLinks(t *testing.T) {
	app := buildGinRule(t, toolBin, ginDir(t, "v1.12.0"), ginRule+",github.com/gin-gonic/gin")
	got, out := runGinApp(t, app, ginDisabled)
	checkGinOff(t, got, out, "inside the include rules")
}

func TestGinCountsInAPGOBuild(t *testing.T) {
	dir := ginDir(t, "v1.12.0")
	if out, err := runIn(dir, goEnv(), "go", "build", "-o", "plain", "."); err != nil {
		t.Fatalf("plain build: %v\n%s", err, out)
	}
	prof := filepath.Join(dir, "default.pgo")
	if out, err := runIn(dir, []string{"OTHERLODE_ENABLED=false"}, filepath.Join(dir, "plain"), "profile", prof); err != nil {
		t.Fatalf("profile run: %v\n%s", err, out)
	}
	app := buildGinIn(t, toolBin, dir, "-pgo="+prof)
	got, out := runGinApp(t, app, ginCounted)
	checkGinCounts(t, got, out)
	checkGinNaming(t, got)
}
