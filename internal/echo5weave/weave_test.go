package echo5weave

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/surfacetest"
)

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
	"v5.0.0": "v5.0.0-v5.0.2", "v5.0.1": "v5.0.0-v5.0.2", "v5.0.2": "v5.0.0-v5.0.2",
	"v5.0.3": "v5.0.3-v5.0.4", "v5.0.4": "v5.0.3-v5.0.4",
	"v5.1.0": "v5.1.0", "v5.1.1": "v5.1.1", "v5.2.0": "v5.2.0", "v5.2.1": "v5.2.1",
	"v5.3.0": "v5.3.0", "v5.3.1": "v5.3.1", "v5.4.0": "v5.4.0",
	"v5.4.1": "v5.4.1-v5.4.2", "v5.4.2": "v5.4.1-v5.4.2",
	"v5.4.3": "v5.4.3-v5.4.7", "v5.4.4": "v5.4.3-v5.4.7", "v5.4.5": "v5.4.3-v5.4.7", "v5.4.6": "v5.4.3-v5.4.7", "v5.4.7": "v5.4.3-v5.4.7",
	"v5.5.0": "v5.5.0",
}

func TestEveryReleaseMatchesItsSet(t *testing.T) {
	versions := echoVersions(t)
	if len(versions) != 20 || len(releaseSets) != 20 {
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

func TestEverySetHasAShapeAndNamesItsReleases(t *testing.T) {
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
	for _, n := range names {
		if _, ok := shapes[n]; !ok {
			t.Errorf("%s has no shape", n)
		}
	}
	if len(shapes) != len(names) {
		t.Errorf("%d shapes", len(shapes))
	}
}

func TestEverySetHoldsItsReadBodiesAndLists(t *testing.T) {
	for _, s := range goldenSets(t) {
		for _, k := range read {
			if _, err := golden.ReadFile("golden/" + s + "/" + goldenName(k)); err != nil {
				switch k {
				case "Echo.buildRouterChains":
					if s != "v5.0.0-v5.0.2" && s != "v5.0.3-v5.0.4" && s != "v5.1.0" && s != "v5.1.1" {
						t.Errorf("%s lacks %s", s, k)
					}
				case "func parseRoutePath", "func walkRoutePath", "func isEscapedColon", "func isInlineVerb":
					if strings.HasPrefix(s, "v5.4.") && s != "v5.4.0" || s == "v5.5.0" {
						t.Errorf("%s lacks %s", s, k)
					}
				default:
					t.Errorf("%s lacks %s", s, k)
				}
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
	for _, s := range shapes {
		for _, e := range edits(s, true) {
			if !slices.Contains(read, e.decl) {
				t.Errorf("%s is edited and not read", e.decl)
			}
		}
	}
}

func TestEveryReadReleaseIsWoven(t *testing.T) {
	for _, v := range echoVersions(t) {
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
			want := 5
			if race {
				want = 6
			}
			if added := res.Args[len(in.Args):]; len(added) != want {
				t.Errorf("%s race=%t: %d files added: %v", v, race, len(added), added)
			}
		}
	}
}

func TestTheHitIsOneIncrementOrTheNoraceFunction(t *testing.T) {
	for race, want := range map[bool]string{
		false: "otherlodeHits[matchedRouteMethod.otherlodeSlot]++",
		true:  "otherlodeHit(matchedRouteMethod.otherlodeSlot)",
	} {
		for _, v := range echoVersions(t) {
			res, in := weaveOf(t, v, race, nil)
			all := editedText(t, res, in)
			if n := strings.Count(all, "rHandler = matchedRouteMethod.handler; "+want); n != 2 {
				t.Errorf("%s race=%t: %d hits of %q", v, race, n, want)
			}
		}
	}
}

func TestADifferentBodyLeavesEchoUnwoven(t *testing.T) {
	res, in := weaveOf(t, "v5.5.0", false, replaceIn(t, "router.go", "pathValues = pathValues[0:currentNode.paramsCount]\n", "pathValues = pathValues[0:currentNode.paramsCount:currentNode.paramsCount]\n"))
	if !strings.Contains(res.Reason, "(*DefaultRouter).Route") || !strings.Contains(res.Reason, "does not match") {
		t.Fatalf("reason %q", res.Reason)
	}
	for _, i := range in.Files {
		if res.Args[i] != in.Args[i] {
			t.Errorf("%s was edited", in.Args[i])
		}
	}
	checkStamp(t, res, in)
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
	if !strings.Contains(string(b), "version: 1") || !strings.Contains(string(b), `reason: "`) || !strings.HasPrefix(string(b), "package echo\n") {
		t.Errorf("stamp:\n%s", b)
	}
}

func TestEachMismatchNamesTheFunctionThatDiffered(t *testing.T) {
	const router = "router.go"
	for _, c := range []struct{ name, version, file, old, new, want string }{
		{"edited: Add", "v5.5.0", router, "route.ToRouteInfo(paramNames)\n", "route.ToRouteInfo(paramNames[:len(paramNames):len(paramNames)])\n", "(*DefaultRouter).Add"},
		{"edited: setHandler", "v5.5.0", router, "n.isHandler = n.methods.isHandler()\n", "n.isHandler = n.methods.isHandler() || false\n", "(*node).setHandler"},
		{"edited: Route", "v5.5.0", router, "rPath = matchedRouteMethod.Path\n\t\trInfo = matchedRouteMethod.RouteInfo\n", "rPath = matchedRouteMethod.Path + \"\"\n\t\trInfo = matchedRouteMethod.RouteInfo\n", "(*DefaultRouter).Route"},
		{"edited: routeMethod", "v5.5.0", router, "wrappedHeadHandler HandlerFunc // non-nil", "wrappedHeadHandler HandlerFunc // Non-nil", "type routeMethod"},
		{"read: find", "v5.5.0", router, "if autoHandleHEAD && r == nil {\n", "if autoHandleHEAD && r == nil && true {\n", "(*routeMethods).find"},
		{"read: set", "v5.5.0", router, "m.any = r\n", "m.any = r\n\t\tm.any = r\n", "(*routeMethods).set"},
		{"read: insert", "v5.5.0", router, "currentNode.refreshLeaf()\n\t\t} else if lcpLen < prefixLen {", "currentNode.refreshLeaf()\n\t\t\t_ = 1\n\t\t} else if lcpLen < prefixLen {", "(*DefaultRouter).insert"},
		{"read: Remove", "v5.5.0", router, "return errors.New(\"router has no routes to remove\")\n", "return errors.New(\"router has no routes to remove \")\n", "(*DefaultRouter).Remove"},
		{"dispatcher: ServeHTTP", "v5.5.0", "echo.go", "e.serveHTTPFunc(w, r)\n", "e.serveHTTPFunc(w, r)\n\t_ = 1\n", "(*Echo).ServeHTTP"},
		{"dispatcher: serveHTTP", "v5.5.0", "echo.go", "c.Reset(r, w)\n", "c.Reset(r, w)\n\t_ = 1\n", "(*Echo).serveHTTP"},
		{"dispatcher: buildRouterChains", "v5.5.0", "echo.go", "e.chain = applyMiddleware(dispatch, e.middleware...)\n", "e.chain = applyMiddleware(dispatch, e.middleware...)\n\t_ = 1\n", "(*Echo).buildRouterChains"},
		{"dispatcher: old serveHTTP", "v5.0.0", "echo.go", "defer e.contextPool.Put(c)\n", "defer e.contextPool.Put(c) //\n", "(*Echo).serveHTTP"},
		{"Group.Use", "v5.5.0", "group.go", "g.middleware = append(g.middleware, middleware...)\n", "g.middleware = append(g.middleware, middleware...)\n\t_ = 1\n", "(*Group).Use"},
		{"Group.RouteNotFound", "v5.5.0", "group.go", "return g.Add(RouteNotFound, path, h, m...)\n", "return g.Add(RouteNotFound, path, h, m[:0]...)\n", "(*Group).RouteNotFound"},
		{"Echo.RouteNotFound", "v5.5.0", "echo.go", "return e.Add(RouteNotFound, path, h, m...)\n", "return e.Add(RouteNotFound, path, h, m[:0]...)\n", "(*Echo).RouteNotFound"},
		{"router setter: NewWithConfig", "v5.5.0", "echo.go", "e.router = config.Router\n", "e.router = config.Router\n\t\t_ = 1\n", "NewWithConfig"},
		{"router setter: New", "v5.5.0", "echo.go", "e.serveHTTPFunc = e.serveHTTP\n", "e.serveHTTPFunc = e.serveHTTP\n\t_ = 1\n", "func New"},
		{"concurrent router", "v5.5.0", "router_concurrent.go", "return r.router.Add(routable)\n", "return r.router.Add(routable) //\n", "(*concurrentRouter).Add"},
		{"Echo.add", "v5.5.0", "echo.go", "ri, err := e.router.Add(route)\n", "ri, err := e.router.Add(route) //\n", "(*Echo).add"},
		{"Group.AddRoute", "v5.5.0", "group.go", "groupRoute := route.WithPrefix(g.prefix, append([]MiddlewareFunc{}, g.middleware...))\n", "groupRoute := route.WithPrefix(g.prefix+\"\", append([]MiddlewareFunc{}, g.middleware...))\n", "(*Group).AddRoute"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, _ := weaveOf(t, c.version, false, replaceIn(t, c.file, c.old, c.new))
			if !strings.Contains(res.Reason, c.want) {
				t.Fatalf("reason %q, want %q", res.Reason, c.want)
			}
		})
	}
}

func TestAMixOfReleasesLeavesEchoUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	b, err := os.ReadFile(filepath.Join(echoDir(t, "v5.4.1"), "router.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "router.go"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	in := input(t, dir, names, false)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "does not match") {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestAFunctionTheSetLacksIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v5.5.0", false, replaceIn(t, "route_path.go", "func isInlineVerb(", "func isInlineVerb2("))
	if !strings.Contains(res.Reason, "func isInlineVerb") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v5.3.1", "extra.go", "package echo\n\nfunc isEscapedColon(string, int) bool { return false }\n")
	if !strings.Contains(res.Reason, "func isEscapedColon") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v5.1.1", "extra.go", "package echo\n\nfunc (e *Echo) buildRouterChains() {}\n")
	if !strings.Contains(res.Reason, "buildRouterChains") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAMissingFunctionIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v5.5.0", false, replaceIn(t, "group.go", "func (g *Group) Add(", "func (g *Group) Add2("))
	if !strings.Contains(res.Reason, "(*Group).Add") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACoverBuildIsNamed(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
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
	if !strings.Contains(res.Reason, "cover build") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestFilesAreMatchedByContentNotByName(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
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

func TestAnImportTheBuildLacksLeavesEchoUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	in := input(t, dir, names, false)
	in.Imports = func(p string) bool { return p != "reflect" }
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "reflect") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACallerOfARegistrationOrRoutePathLeavesEchoUnwoven(t *testing.T) {
	for name, c := range map[string]struct{ version, src, in, callee string }{
		"insert":              {"v5.5.0", "package echo\n\nfunc (r *DefaultRouter) extra() { r.insert(staticKind, \"/x\", \"GET\", routeMethod{}, nil) }\n", "(*DefaultRouter).extra", "insert"},
		"DefaultRouter.Add":   {"v5.5.0", "package echo\n\nfunc (r *DefaultRouter) extra() { r.Add(Route{}) }\n", "(*DefaultRouter).extra", "Add"},
		"Router.Add":          {"v5.5.0", "package echo\n\nfunc (e *Echo) extra() { e.router.Add(Route{}) }\n", "(*Echo).extra", "Add"},
		"Echo.add":            {"v5.5.0", "package echo\n\nfunc (e *Echo) extra() { e.add(Route{}) }\n", "(*Echo).extra", "add"},
		"store":               {"v5.5.0", "package echo\n\nfunc (n *node) extra(h *routeMethod) { n.setHandler(\"GET\", h) }\n", "(*node).extra", "setHandler"},
		"set":                 {"v5.5.0", "package echo\n\nfunc (n *node) extra(h *routeMethod) { n.methods.set(\"GET\", h) }\n", "(*node).extra", "set"},
		"Router.Route":        {"v5.5.0", "package echo\n\nfunc (e *Echo) extra(c *Context) { e.router.Route(c) }\n", "(*Echo).extra", "Route"},
		"DefaultRouter.Route": {"v5.5.0", "package echo\n\nfunc extra(r *DefaultRouter, c *Context) { r.Route(c) }\n", "func extra", "Route"},
		"concurrent Route":    {"v5.5.0", "package echo\n\nfunc extra(r *concurrentRouter, c *Context) { r.Route(c) }\n", "func extra", "Route"},
		"old":                 {"v5.0.0", "package echo\n\nfunc (e *Echo) extra(c *Context) { e.router.Route(c) }\n", "(*Echo).extra", "Route"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", c.src)
			if !strings.Contains(res.Reason, c.in) || !strings.Contains(res.Reason, c.callee) || !strings.Contains(res.Reason, "did not read") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestASecondInitOrBlankFunctionLeavesEchoWoven(t *testing.T) {
	res := weaveWithExtra(t, "v5.5.0", "extra.go", "package echo\n\nfunc init() {}\n\nfunc _() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAReadFunctionDeclaredTwiceLeavesEchoUnwovenOnlyWhenTheWeaveReadsIt(t *testing.T) {
	for decl, src := range map[string]string{
		"(*Group).Use":         "func (g *Group) Use(...MiddlewareFunc) {}",
		"(*Echo).serveHTTP":    "func (e *Echo) serveHTTP(http.ResponseWriter, *http.Request) {}",
		"(*DefaultRouter).Add": "func (r *DefaultRouter) Add(Route) (RouteInfo, error) { return RouteInfo{}, nil }",
		"(*node).setHandler":   "func (n *node) setHandler(string, *routeMethod) {}",
		"func New":             "func New() *Echo { return nil }",
	} {
		res := weaveWithExtra(t, "v5.5.0", "extra.go", "package echo\n\nimport \"net/http\"\n\nvar _ http.Handler\n\n"+src+"\n")
		if !strings.Contains(res.Reason, decl) || !strings.Contains(res.Reason, "twice") {
			t.Errorf("%s: reason %q", decl, res.Reason)
		}
	}
	res := weaveWithExtra(t, "v5.5.0", "extra.go", "package echo\n\nfunc (e *Echo) Routes() Routes { return nil }\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACompletenessCheckFindsASiteWithoutAnEdit(t *testing.T) {
	for name, c := range map[string]struct{ version, src string }{
		"assignment":         {"v5.5.0", "package echo\n\nfunc (rm *routeMethod) extra(h HandlerFunc) { rm.handler = h }\n"},
		"keyed literal":      {"v5.5.0", "package echo\n\nfunc extra(h HandlerFunc) *routeMethod { return &routeMethod{handler: h} }\n"},
		"positional":         {"v5.5.0", "package echo\n\nfunc extra(h HandlerFunc) *routeMethod { return &routeMethod{nil, h, nil, RouteInfo{}} }\n"},
		"old keyed literal":  {"v5.0.0", "package echo\n\nfunc extra(h HandlerFunc) *routeMethod { return &routeMethod{handler: h} }\n"},
		"copy":               {"v5.5.0", "package echo\n\nfunc extra(rm *routeMethod) routeMethod { return *rm }\n"},
		"copy by value":      {"v5.5.0", "package echo\n\nfunc extra(a routeMethod) routeMethod { b := a; return b }\n"},
		"read":               {"v5.5.0", "package echo\n\nfunc extra(rm *routeMethod) HandlerFunc { return rm.handler }\n"},
		"literal no handler": {"v5.5.0", "package echo\n\nfunc extra() routeMethod { return routeMethod{RouteInfo: &RouteInfo{}} }\n"},
		"empty literal":      {"v5.5.0", "package echo\n\nfunc extra() routeMethod { return routeMethod{} }\n"},
		"router assignment":  {"v5.5.0", "package echo\n\nfunc (e *Echo) extra(r Router) { e.router = r }\n"},
		"router literal":     {"v5.5.0", "package echo\n\nfunc extra(r Router) *Echo { return &Echo{router: r} }\n"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", c.src)
			if res.Reason == "" || !strings.Contains(res.Reason, "extra") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestAHandlerReadInRouteWithoutAnEditFailsTheCheck(t *testing.T) {
	for _, v := range []string{"v5.0.0", "v5.5.0"} {
		dir, names := releaseFiles(t, v)
		replaceIn(t, "router.go", "\t\t\trInfo = matchedRouteMethod.RouteInfo\n", "\t\t\trInfo = matchedRouteMethod.RouteInfo\n\t\t_ = matchedRouteMethod.handler\n")(dir)
		in := input(t, dir, names, false)
		srcs := make([][]byte, len(in.Files))
		locs := map[string]located{}
		for n, i := range in.Files {
			srcs[n], _ = os.ReadFile(in.Args[i])
			ds, _ := fwweave.Declarations(in.Args[i], srcs[n])
			for k, span := range ds {
				locs[k] = located{n, span}
			}
		}
		_, planned, reason := placeEdits(shapes[releaseSets[v]], false, srcs, locs)
		if reason != "" {
			t.Fatal(reason)
		}
		_, _, reason = analyze(in, srcs, planned, "")
		if !strings.Contains(reason, "(*DefaultRouter).Route") || !strings.Contains(reason, "reads the handler of a matched route") {
			t.Fatalf("%s: reason %q", v, reason)
		}
	}
}

func TestSitesThatCannotHoldARouteAreListedAndNeedNoEdit(t *testing.T) {
	for _, s := range goldenSets(t) {
		got, _ := lines("sites.txt", s)
		for _, want := range []string{"literal without a handler <- DefaultRouter.Add", "router <- func New"} {
			if !slices.Contains(got, want) {
				t.Errorf("%s lists %v, not %q", s, got, want)
			}
		}
		for _, g := range got {
			if strings.HasPrefix(g, "unresolved handler assignment <- ") && g != "unresolved handler assignment <- Echo.serveHTTP" {
				t.Errorf("%s lists %q", s, g)
			}
		}
	}
	res := weaveWithExtra(t, "v5.5.0", "extra.go", "package echo\n\nfunc (c *Context) extra() { x := missing(); x.handler = nil }\n")
	if !strings.Contains(res.Reason, "(*Context).extra") || !strings.Contains(res.Reason, "did not read") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v5.5.0", "extra.go", "package echo\n\nfunc (r *concurrentRouter) swap(x Router) { r.router = x }\n")
	if !strings.Contains(res.Reason, "(*concurrentRouter).swap") || !strings.Contains(res.Reason, "did not read") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestEveryUnresolvedHandlerAssignmentStoresARouteLookupOnTheContext(t *testing.T) {
	for _, v := range echoVersions(t) {
		dir, names := releaseFiles(t, v)
		in := input(t, dir, names, false)
		for _, i := range in.Files {
			b, _ := os.ReadFile(in.Args[i])
			ds, _ := fwweave.Declarations(in.Args[i], b)
			for _, name := range []string{"Echo.serveHTTP", "Echo.ServeHTTP"} {
				span, ok := ds[name]
				if !ok {
					continue
				}
				body := string(b[span[0]:span[1]])
				for _, line := range strings.Split(body, "\n") {
					if strings.Contains(line, ".handler = ") && !strings.Contains(line, "c.handler = e.router.Route(c)") {
						t.Errorf("%s %s: %q", v, name, line)
					}
				}
			}
		}
	}
}

func TestAnInlineVerbFollowsTheSet(t *testing.T) {
	for v, want := range map[string]string{"v5.0.0": "false", "v5.3.1": "false", "v5.4.0": "false", "v5.4.1": "true", "v5.5.0": "true"} {
		res, in := weaveOf(t, v, false, nil)
		var got []byte
		for _, a := range res.Args[len(in.Args):] {
			if filepath.Base(a) == "otherlode_echo_release.go" {
				got, _ = os.ReadFile(a)
			}
		}
		if !strings.Contains(string(got), "const otherlodeInlineVerbs = "+want+"\n") {
			t.Errorf("%s: %q", v, got)
		}
	}
}

func TestTheFindCallFollowsTheSet(t *testing.T) {
	for v, want := range map[string]string{"v5.2.1": "m.find(method, false)", "v5.3.0": "m.find(method, false, false)", "v5.5.0": "m.find(method, false, false)"} {
		res, in := weaveOf(t, v, false, nil)
		var got []byte
		for _, a := range res.Args[len(in.Args):] {
			if filepath.Base(a) == "otherlode_echo_release.go" {
				got, _ = os.ReadFile(a)
			}
		}
		if !strings.Contains(string(got), want) {
			t.Errorf("%s: %q", v, got)
		}
	}
}

func TestEchoInTheStampIsReasonedAndStandsAlone(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	in := input(t, dir, names, false)
	res, err := Stamp(in, "echo is inside the include rules")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason == "" {
		t.Fatal("no reason")
	}
	checkStamp(t, res, in)
}

func TestTheWeaveAddsNothingAnApplicationCanSee(t *testing.T) {
	v := echoVersions(t)
	res, in := weaveOf(t, v[len(v)-1], false, nil)
	if res.Reason != "" {
		t.Fatal(res.Reason)
	}
	var before, after []string
	for _, i := range in.Files {
		before, after = append(before, in.Args[i]), append(after, res.Args[i])
	}
	after = append(after, res.Args[len(in.Args):]...)
	surfacetest.Check(t, before, after)
	surfacetest.CheckNoInitWork(t, before, after)
}
