package muxweave

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/surfacetest"
)

const readRange = "gorilla/mux 1.7.0 to 1.8.1"

func replaceIn(t *testing.T, file, old, new string) func(string) {
	return func(dir string) {
		t.Helper()
		p := filepath.Join(dir, file)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(b), old) != 1 {
			t.Fatalf("%s does not hold %q once", file, old)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func weaveOf(t *testing.T, version string, race bool, change func(dir string)) (Result, Input) {
	t.Helper()
	dir, names := releaseFiles(t, version)
	if change != nil {
		change(dir)
	}
	in := input(t, dir, names, race)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	return res, in
}

func weaveWithExtra(t *testing.T, version, name, src string) Result {
	t.Helper()
	dir, names := releaseFiles(t, version)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Weave(input(t, dir, append(names, name), false))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func editedText(t *testing.T, res Result, in Input) string {
	t.Helper()
	var all strings.Builder
	for _, i := range in.Files {
		b, err := os.ReadFile(res.Args[i])
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func goldenSets(t *testing.T) []string {
	t.Helper()
	entries, err := golden.ReadDir("golden")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

var releaseSets = map[string]string{
	"v1.7.0": "v1.7.0", "v1.7.1": "v1.7.1", "v1.7.2": "v1.7.2", "v1.7.3": "v1.7.3",
	"v1.7.4": "v1.7.4", "v1.8.0": "v1.8.0", "v1.8.1": "v1.8.1",
}

func TestEveryReleaseMatchesItsSet(t *testing.T) {
	versions := muxVersions()
	if len(versions) != 7 || len(releaseSets) != 7 {
		t.Fatalf("%d releases, %d sets", len(versions), len(releaseSets))
	}
	for _, v := range versions {
		dir, names := releaseFiles(t, v)
		reason, set, _, err := plan(input(t, dir, names, false))
		if err != nil {
			t.Fatal(err)
		}
		if reason != "" || set != releaseSets[v] {
			t.Errorf("%s matched %q with reason %q, want %s", v, set, reason, releaseSets[v])
		}
	}
}

func TestEverySetNamesItsReleases(t *testing.T) {
	names := goldenSets(t)
	var want []string
	for _, s := range releaseSets {
		if !slices.Contains(want, s) {
			want = append(want, s)
		}
	}
	slices.Sort(names)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("sets %v, want %v", names, want)
	}
}

func TestEverySetHoldsItsReadBodiesAndLists(t *testing.T) {
	for v, s := range releaseSets {
		dir, names := releaseFiles(t, v)
		in := input(t, dir, names, false)
		declared := map[string]bool{}
		for _, i := range in.Files {
			src, _ := os.ReadFile(in.Args[i])
			ds, _ := fwweave.Declarations(in.Args[i], src)
			for k := range ds {
				declared[k] = true
			}
		}
		for _, k := range read {
			_, err := golden.ReadFile("golden/" + s + "/" + fwweave.GoldenName(k))
			if (err == nil) != declared[k] {
				t.Errorf("%s: set %s holds %s: %t, release declares it: %t", v, s, k, err == nil, declared[k])
			}
		}
		for _, f := range []string{"callers.txt", "sites.txt"} {
			if _, ok := lines(f, s); !ok {
				t.Errorf("%s lacks %s", s, f)
			}
		}
	}
}

func TestEveryEditedFunctionIsRead(t *testing.T) {
	for _, race := range []bool{false, true} {
		for _, e := range edits(race) {
			if !slices.Contains(read, e.decl) {
				t.Errorf("%s is edited and not read", e.decl)
			}
		}
	}
}

func TestEveryRegistrationAndLookupCallerIsRead(t *testing.T) {
	for _, s := range goldenSets(t) {
		callers, _ := lines("callers.txt", s)
		for _, c := range callers {
			_, from, _ := strings.Cut(c, " <- ")
			if !slices.Contains(read, from) {
				t.Errorf("%s: %s is a caller and is not read", s, from)
			}
		}
		for _, k := range []string{"Router.NewRoute <- Router.Handle", "Route.Handler <- Route.HandlerFunc", "Route.addMatcher <- Route.Subrouter", "Route.Match <- Router.Match", "Router.Match <- Router.ServeHTTP"} {
			if !slices.Contains(callers, k) {
				t.Errorf("%s lacks the caller %q: %v", s, k, callers)
			}
		}
	}
}

func TestEveryReadReleaseIsWoven(t *testing.T) {
	for _, v := range muxVersions() {
		for _, race := range []bool{false, true} {
			res, in := weaveOf(t, v, race, nil)
			if res.Reason != "" {
				t.Fatalf("%s race=%t: %s", v, race, res.Reason)
			}
			edited := 0
			for _, i := range in.Files {
				if res.Args[i] == in.Args[i] {
					continue
				}
				edited++
				before, _ := os.ReadFile(in.Args[i])
				after, err := os.ReadFile(res.Args[i])
				if err != nil {
					t.Fatal(err)
				}
				first, rest, _ := strings.Cut(string(after), "\n")
				if !strings.HasPrefix(first, "//line "+in.Args[i]+":1") || strings.Count(rest, "\n") != strings.Count(string(before), "\n") {
					t.Errorf("%s: %s changed its line count", v, in.Args[i])
				}
			}
			if edited != 2 {
				t.Errorf("%s: %d files edited", v, edited)
			}
			want := 4
			if race {
				want = 5
			}
			if added := res.Args[len(in.Args):]; len(added) != want {
				t.Errorf("%s race=%t: %d files added: %v", v, race, len(added), added)
			}
		}
	}
}

func TestTheHitAndTheCheckAreInlineOrTheNoraceFunctions(t *testing.T) {
	for race, c := range map[bool]struct{ hit, check string }{
		false: {
			"handler = match.Handler; if otherlodeRt := match.Route; otherlodeRt != nil { if otherlodeS := otherlodeRt.otherlodeStrict; otherlodeS == 0 || (len(req.URL.Path) > 0 && req.URL.Path[len(req.URL.Path)-1] == '/') == (otherlodeS == 2) { otherlodeHits[otherlodeRt.otherlodeSlot]++ } }",
			"ServeHTTP(w http.ResponseWriter, req *http.Request) { if r.otherlodeGen != otherlodeGen { otherlodeWalk(r) };",
		},
		true: {
			"handler = match.Handler; otherlodeCount(match.Route, req)",
			"ServeHTTP(w http.ResponseWriter, req *http.Request) { if otherlodeStale(r) { otherlodeWalk(r) };",
		},
	} {
		for _, v := range muxVersions() {
			res, in := weaveOf(t, v, race, nil)
			all := editedText(t, res, in)
			if n := strings.Count(all, c.hit); n != 1 {
				t.Errorf("%s race=%t: %d hits of %q", v, race, n, c.hit)
			}
			if n := strings.Count(all, c.check); n != 1 {
				t.Errorf("%s race=%t: %d checks of %q", v, race, n, c.check)
			}
			if n := strings.Count(all, "r.routes = append(r.routes, route); otherlodeTouchRouter(r)"); n != 1 {
				t.Errorf("%s race=%t: %d router raises", v, race, n)
			}
			if n := strings.Count(all, "; otherlodeTouchRoute(r)"); n != 2 {
				t.Errorf("%s race=%t: %d route raises", v, race, n)
			}
			if n := strings.Count(all, "\t\tmatch.Handler = r.handler; if r.handler != nil && match.Route != nil && match.Route != r { otherlodeTaken(r) }\n\t}\n"); n != 2 {
				t.Errorf("%s race=%t: %d take-over checks", v, race, n)
			}
			if strings.Contains(all, "otherlodeStrictHit") || strings.Contains(all, "otherlodeBump") {
				t.Errorf("%s race=%t: an old call is left", v, race)
			}
		}
	}
}

func TestTheSeamCopiesAreTheRawSeamPackage(t *testing.T) {
	for _, f := range []string{"types.go", "capture.go", "table.go"} {
		a, err := os.ReadFile(filepath.Join("seam_" + f + ".txt"))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join("..", "rawseam", "seam", f))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("seam/%s differs from internal/rawseam/seam/%s", f, f)
		}
	}
}

func goDirective(t *testing.T, version string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(muxDir(t, version), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "go ") {
			return l
		}
	}
	return ""
}

func wovenModule(t *testing.T, v string, race bool) string {
	t.Helper()
	res, in := weaveOf(t, v, race, nil)
	if res.Reason != "" {
		t.Fatalf("%s: %s", v, res.Reason)
	}
	dir := t.TempDir()
	for _, a := range res.Args[2:] {
		b, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(a)
		for _, i := range in.Files {
			if res.Args[i] == a {
				name = filepath.Base(in.Args[i])
			}
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+Path+"\n\n"+goDirective(t, v)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEveryWovenReleaseCompilesUnderItsGoDirective(t *testing.T) {
	for _, v := range muxVersions() {
		for _, race := range []bool{false, true} {
			args := []string{"build", "-o", os.DevNull}
			if race {
				args = append(args, "-race")
			}
			cmd := exec.Command("go", append(args, ".")...)
			cmd.Dir = wovenModule(t, v, race)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s race=%t: %v\n%s", v, race, err, out)
			}
		}
	}
}

func TestTheWovenGlueKeepsItsRules(t *testing.T) {
	scenarios, err := os.ReadFile(filepath.Join("testdata", "glue_test.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range muxVersions() {
		for _, race := range []bool{false, true} {
			dir := wovenModule(t, v, race)
			if err := os.WriteFile(filepath.Join(dir, "otherlode_glue_test.go"), scenarios, 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{"test", "-count=1", "-timeout=3m"}
			if race {
				args = append(args, "-race")
			}
			cmd := exec.Command("go", append(args, ".")...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s race=%t: %v\n%s", v, race, err, out)
			}
		}
	}
}

func checkStamp(t *testing.T, res Result, in Input) {
	t.Helper()
	added := res.Args[len(in.Args):]
	if len(added) != 2 {
		t.Fatalf("added %v", added)
	}
	b, err := os.ReadFile(added[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "version: 1") || !strings.Contains(string(b), `reason: "`) || !strings.HasPrefix(string(b), "package mux\n") {
		t.Errorf("stamp:\n%s", b)
	}
	for _, i := range in.Files {
		if res.Args[i] != in.Args[i] {
			t.Errorf("%s was edited", in.Args[i])
		}
	}
}

func TestADifferentBodyLeavesMuxUnwovenWithAnExactReason(t *testing.T) {
	res, in := weaveOf(t, "v1.8.1", false, replaceIn(t, "route.go", "match.Vars = make(map[string]string)\n", "match.Vars = make(map[string]string, 4)\n"))
	want := "the body of Route.Match in gorilla/mux does not match the one otherlode-go read for " + readRange
	if res.Reason != want {
		t.Fatalf("reason %q, want %q", res.Reason, want)
	}
	checkStamp(t, res, in)
}

func TestEachMismatchNamesTheFunctionThatDiffered(t *testing.T) {
	for _, c := range []struct{ name, file, old, new, want string }{
		{"edited: NewRoute", "mux.go", "namedRoutes: r.namedRoutes}\n\tr.routes", "namedRoutes: r.namedRoutes, name: \"\"}\n\tr.routes", "Router.NewRoute"},
		{"edited: ServeHTTP", "mux.go", "handler.ServeHTTP(w, req)\n", "handler.ServeHTTP(w, req) //\n", "Router.ServeHTTP"},
		{"edited: Handler", "route.go", "r.handler = handler\n", "r.handler = handler //\n", "Route.Handler"},
		{"edited: addMatcher", "route.go", "r.matchers = append(r.matchers, m)\n", "r.matchers = append(r.matchers, m) //\n", "Route.addMatcher"},
		{"edited: type Route", "route.go", "buildOnly bool\n", "buildOnly bool // never\n", "type Route"},
		{"edited: type Router", "mux.go", "NotFoundHandler http.Handler\n", "NotFoundHandler http.Handler // 404\n", "type Router"},
		{"read: Router.Match", "mux.go", "if r.NotFoundHandler != nil {\n", "if r.NotFoundHandler != nil && true {\n", "Router.Match"},
		{"read: Route.Match", "route.go", "match.Vars = make(map[string]string)\n", "match.Vars = make(map[string]string, 1)\n", "Route.Match"},
		{"read: setMatch", "regexp.go", "u, _ := url.Parse(req.URL.String())\n", "u, _ := url.Parse(req.URL.String()) //\n", "routeRegexpGroup.setMatch"},
		{"read: addRegexpMatcher", "route.go", "r.addMatcher(rr)\n", "r.addMatcher(rr) //\n", "Route.addRegexpMatcher"},
		{"read: newRouteRegexp", "regexp.go", "defaultPattern := \"[^/]+\"\n", "defaultPattern := \"[^/]+\" //\n", "func newRouteRegexp"},
		{"read: Subrouter", "route.go", "r.addMatcher(router)\n", "r.addMatcher(router) //\n", "Route.Subrouter"},
		{"read: Methods", "route.go", "return r.addMatcher(methodMatcher(methods))\n", "return r.addMatcher(methodMatcher(methods)) //\n", "Route.Methods"},
		{"read: Schemes", "route.go", "return r.addMatcher(schemeMatcher(schemes))\n", "return r.addMatcher(schemeMatcher(schemes)) //\n", "Route.Schemes"},
		{"read: Headers", "route.go", "headers, r.err = mapFromPairsToString(pairs...)\n", "headers, r.err = mapFromPairsToString(pairs...) //\n", "Route.Headers"},
		{"read: HeadersRegexp", "route.go", "headers, r.err = mapFromPairsToRegex(pairs...)\n", "headers, r.err = mapFromPairsToRegex(pairs...) //\n", "Route.HeadersRegexp"},
		{"read: MatcherFunc", "route.go", "return r.addMatcher(f)\n", "return r.addMatcher(f) //\n", "Route.MatcherFunc"},
		{"read: HandlerFunc", "route.go", "return r.Handler(http.HandlerFunc(f))\n", "return r.Handler(http.HandlerFunc(f)) //\n", "Route.HandlerFunc"},
		{"read: Router.Handle", "mux.go", "return r.NewRoute().Path(path).Handler(handler)\n", "return r.NewRoute().Path(path).Handler(handler) //\n", "Router.Handle"},
		{"read: Router.HandleFunc", "mux.go", "return r.NewRoute().Path(path).HandlerFunc(f)\n", "return r.NewRoute().Path(path).HandlerFunc(f) //\n", "Router.HandleFunc"},
		{"read: Router.Path", "mux.go", "return r.NewRoute().Path(tpl)\n", "return r.NewRoute().Path(tpl) //\n", "Router.Path"},
		{"read: Router.Methods", "mux.go", "return r.NewRoute().Methods(methods...)\n", "return r.NewRoute().Methods(methods...) //\n", "Router.Methods"},
		{"read: Router.Name", "mux.go", "return r.NewRoute().Name(name)\n", "return r.NewRoute().Name(name) //\n", "Router.Name"},
		{"read: type RouteMatch", "mux.go", "Vars    map[string]string\n", "Vars    map[string]string // v\n", "type RouteMatch"},
		{"read: type routeConf", "mux.go", "skipClean bool\n", "skipClean bool // s\n", "type routeConf"},
		{"read: type routeRegexp", "regexp.go", "reverse string\n", "reverse string // r\n", "type routeRegexp"},
		{"read: type routeRegexpOptions", "regexp.go", "strictSlash    bool\n", "strictSlash    bool // s\n", "type routeRegexpOptions"},
		{"read: type routeRegexpGroup", "regexp.go", "queries []*routeRegexp\n", "queries []*routeRegexp // q\n", "type routeRegexpGroup"},
		{"read: type regexpType", "regexp.go", "type regexpType int\n", "type regexpType int8\n", "type regexpType"},
		{"read: const block", "regexp.go", "regexpTypeQuery\n)", "regexpTypeQuery\n\tregexpTypeExtra\n)", "const regexpTypePath"},
		{"read: type matcher", "route.go", "Match(*http.Request, *RouteMatch) bool\n", "Match(*http.Request, *RouteMatch) bool // m\n", "type matcher"},
		{"read: type methodMatcher", "route.go", "type methodMatcher []string\n", "type methodMatcher [](string)\n", "type methodMatcher"},
		{"read: type MatcherFunc", "route.go", "type MatcherFunc func(*http.Request, *RouteMatch) bool\n", "type MatcherFunc func(*http.Request, *RouteMatch) (ok bool)\n", "type MatcherFunc"},
		{"read: NewRouter", "mux.go", "return &Router{namedRoutes: make(map[string]*Route)}\n", "return &Router{namedRoutes: make(map[string]*Route, 0)}\n", "func NewRouter"},
		{"read: copyRouteConf", "mux.go", "copy(c.matchers, r.matchers)\n", "copy(c.matchers, r.matchers) //\n", "func copyRouteConf"},
		{"read: getAllMethodsForRoute", "middleware.go", "allMethods = append(allMethods, methods...)\n", "allMethods = append(allMethods, methods...) //\n", "func getAllMethodsForRoute"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, _ := weaveOf(t, "v1.8.1", false, replaceIn(t, c.file, c.old, c.new))
			if !strings.Contains(res.Reason, c.want) || !strings.Contains(res.Reason, "does not match") {
				t.Fatalf("reason %q, want a body mismatch of %q", res.Reason, c.want)
			}
		})
	}
}

func TestAMixOfReleasesLeavesMuxUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v1.8.1")
	b, err := os.ReadFile(filepath.Join(muxDir(t, "v1.7.0"), "route.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "route.go"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	in := input(t, dir, names, false)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "does not match") || !strings.HasSuffix(res.Reason, readRange) {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestAFunctionTheSetLacksIsNamed(t *testing.T) {
	res := weaveWithExtra(t, "v1.7.0", "extra.go", "package mux\n\nfunc getAllMethodsForRoute() {}\n")
	if want := "gorilla/mux declares func getAllMethodsForRoute, which otherlode-go did not read in " + readRange; res.Reason != want {
		t.Fatalf("reason %q, want %q", res.Reason, want)
	}
	res = weaveWithExtra(t, "v1.8.1", "extra.go", "package mux\n\nfunc (r *Router) Walk2() {}\n\nfunc (r *Router) Name(string) {}\n")
	if !strings.Contains(res.Reason, "Router.Name") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAMissingFunctionIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v1.8.1", false, replaceIn(t, "route.go", "func (r *Route) Subrouter(", "func (r *Route) Subrouter2("))
	if want := "gorilla/mux has no Route.Subrouter, which otherlode-go read in " + readRange; res.Reason != want {
		t.Fatalf("reason %q, want %q", res.Reason, want)
	}
}

func TestACoverBuildIsNamed(t *testing.T) {
	dir, names := releaseFiles(t, "v1.8.1")
	for i, n := range names {
		to := strings.TrimSuffix(n, ".go") + ".cover.go"
		if err := os.Rename(filepath.Join(dir, n), filepath.Join(dir, to)); err != nil {
			t.Fatal(err)
		}
		names[i] = to
	}
	res, err := Weave(input(t, dir, names, false))
	if err != nil {
		t.Fatal(err)
	}
	if want := "gorilla/mux was compiled in a cover build, which rewrites its files"; res.Reason != want {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestFilesAreMatchedByContentNotByName(t *testing.T) {
	dir, names := releaseFiles(t, "v1.8.1")
	for i, n := range names {
		to := "renamed" + strings.TrimSuffix(n, ".go") + "_x.go"
		if err := os.Rename(filepath.Join(dir, n), filepath.Join(dir, to)); err != nil {
			t.Fatal(err)
		}
		names[i] = to
	}
	res, err := Weave(input(t, dir, names, false))
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAnImportTheBuildLacksLeavesMuxUnwoven(t *testing.T) {
	for _, p := range []string{"net/http", "strings"} {
		dir, names := releaseFiles(t, "v1.8.1")
		in := input(t, dir, names, false)
		in.Imports = func(q string) bool { return q != p }
		res, err := Weave(in)
		if err != nil {
			t.Fatal(err)
		}
		if want := "gorilla/mux does not import " + p + " in this build"; res.Reason != want {
			t.Fatalf("reason %q, want %q", res.Reason, want)
		}
		checkStamp(t, res, in)
	}
}

func TestACallerOfTheRegistrationOrLookupPathLeavesMuxUnwoven(t *testing.T) {
	for name, c := range map[string]struct{ version, src, in, callee string }{
		"NewRoute":     {"v1.8.1", "package mux\n\nfunc (r *Router) extra() { r.NewRoute() }\n", "Router.extra", "Router.NewRoute"},
		"Handler":      {"v1.8.1", "package mux\n\nfunc (r *Route) extra() { r.Handler(nil) }\n", "Route.extra", "Route.Handler"},
		"addMatcher":   {"v1.8.1", "package mux\n\nfunc (r *Route) extra() { r.addMatcher(nil) }\n", "Route.extra", "Route.addMatcher"},
		"Route.Match":  {"v1.8.1", "package mux\n\nfunc (r *Route) extra() { r.Match(nil, nil) }\n", "Route.extra", "Route.Match"},
		"Router.Match": {"v1.8.1", "package mux\n\nfunc extra(r *Router) { r.Match(nil, nil) }\n", "func extra", "Router.Match"},
		"old NewRoute": {"v1.7.0", "package mux\n\nfunc (r *Router) extra() { r.NewRoute() }\n", "Router.extra", "Router.NewRoute"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", c.src)
			if !strings.Contains(res.Reason, c.in) || !strings.Contains(res.Reason, c.callee) || !strings.Contains(res.Reason, "did not read") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestASecondInitOrBlankFunctionLeavesMuxWoven(t *testing.T) {
	res := weaveWithExtra(t, "v1.8.1", "extra.go", "package mux\n\nfunc init() {}\n\nfunc _() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAReadFunctionDeclaredTwiceLeavesMuxUnwovenOnlyWhenTheWeaveReadsIt(t *testing.T) {
	for decl, src := range map[string]string{
		"Router.ServeHTTP": "func (r *Router) ServeHTTP(http.ResponseWriter, *http.Request) {}",
		"Route.Handler":    "func (r *Route) Handler(http.Handler) *Route { return nil }",
		"Route.addMatcher": "func (r *Route) addMatcher(matcher) *Route { return nil }",
		"Router.NewRoute":  "func (r *Router) NewRoute() *Route { return nil }",
		"func NewRouter":   "func NewRouter() *Router { return nil }",
	} {
		res := weaveWithExtra(t, "v1.8.1", "extra.go", "package mux\n\nimport \"net/http\"\n\nvar _ http.Handler\n\n"+src+"\n")
		if want := "gorilla/mux declares " + decl + " twice"; res.Reason != want {
			t.Errorf("%s: reason %q, want %q", decl, res.Reason, want)
		}
	}
	res := weaveWithExtra(t, "v1.8.1", "extra.go", "package mux\n\nfunc (r *Router) Extra() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACompletenessCheckFindsASiteWithoutAnEdit(t *testing.T) {
	for name, c := range map[string]struct{ version, src, want string }{
		"handler store":     {"v1.8.1", "func (r *Route) extra(h http.Handler) { r.handler = h }", "store handler <- Route.extra"},
		"matchers store":    {"v1.8.1", "func (r *Route) extra() { r.matchers = nil }", "store matchers <- Route.extra"},
		"matchers append":   {"v1.8.1", "func (r *Route) extra(m matcher) { r.matchers = append(r.matchers, m) }", "store matchers <- Route.extra"},
		"routes store":      {"v1.8.1", "func (r *Router) extra() { r.routes = nil }", "store routes <- Router.extra"},
		"route literal":     {"v1.8.1", "func extra() *Route { return &Route{} }", "Route literal <- func extra"},
		"router literal":    {"v1.8.1", "func extra() *Router { return &Router{} }", "Router literal <- func extra"},
		"old handler store": {"v1.7.0", "func (r *Route) extra(h http.Handler) { r.handler = h }", "store handler <- Route.extra"},
		"old router":        {"v1.7.0", "func extra() *Router { return &Router{} }", "Router literal <- func extra"},
		"routes index":      {"v1.8.1", "func (r *Router) extra() { r.routes[0] = nil }", "store routes <- Router.extra"},
		"matchers index":    {"v1.8.1", "func (r *Route) extra(m matcher) { r.matchers[0] = m }", "store matchers <- Route.extra"},
		"matchers copy":     {"v1.8.1", "func (r *Route) extra(m []matcher) { copy(r.matchers, m) }", "store matchers <- Route.extra"},
		"routes copy slice": {"v1.7.0", "func (r *Router) extra(m []*Route) { copy(r.routes[1:], m) }", "store routes <- Router.extra"},
		"routes clear":      {"v1.8.1", "func (r *Router) extra() { clear(r.routes) }", "store routes <- Router.extra"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", "package mux\n\nimport \"net/http\"\n\nvar _ http.Handler\n\n"+c.src+"\n")
			what, from, _ := strings.Cut(c.want, " <- ")
			if !strings.Contains(res.Reason, "gorilla/mux "+from+" has a route site ("+what+")") || !strings.HasSuffix(res.Reason, "which otherlode-go did not read") {
				t.Fatalf("reason %q, want %q", res.Reason, c.want)
			}
		})
	}
}

func TestTheOnlySitesWithoutAnEditAreTheLiteralsAndTheRouteConfCopy(t *testing.T) {
	for _, s := range goldenSets(t) {
		got, _ := lines("sites.txt", s)
		want := []string{"Route literal <- Router.NewRoute", "Router literal <- func NewRouter", "Router literal <- Route.Subrouter", "store matchers <- func copyRouteConf"}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s lists %q, want %q", s, got, want)
		}
	}
}

func TestEveryStoreToARouteOrRouterFieldTheWeaveWatchesHasAnEditOrIsListed(t *testing.T) {
	for _, v := range muxVersions() {
		dir, names := releaseFiles(t, v)
		in := input(t, dir, names, false)
		stores := map[string]int{}
		for _, i := range in.Files {
			b, _ := os.ReadFile(in.Args[i])
			for _, l := range strings.Split(string(b), "\n") {
				l = strings.TrimSpace(l)
				if strings.HasPrefix(l, "//") {
					continue
				}
				for _, f := range []string{".handler = ", ".matchers = ", ".routes = "} {
					if strings.Contains(l, f) {
						stores[f]++
					}
				}
			}
		}
		if stores[".handler = "] != 1 || stores[".matchers = "] < 2 || stores[".routes = "] != 1 {
			t.Errorf("%s: stores %v", v, stores)
		}
	}
}

func TestMuxInTheStampIsReasonedAndStandsAlone(t *testing.T) {
	dir, names := releaseFiles(t, "v1.8.1")
	in := input(t, dir, names, false)
	res, err := Stamp(in, "gorilla/mux is inside the include rules")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason == "" {
		t.Fatal("no reason")
	}
	checkStamp(t, res, in)
}

func TestTheWeaveAddsNothingAnApplicationCanSee(t *testing.T) {
	v := muxVersions()
	res, in := weaveOf(t, v[len(v)-1], false, nil)
	if res.Reason != "" {
		t.Fatal(res.Reason)
	}
	var before, after []string
	for _, i := range in.Files {
		before, after = append(before, in.Args[i]), append(after, res.Args[i])
	}
	surfacetest.Check(t, before, append(after, res.Args[len(in.Args):]...))
}
