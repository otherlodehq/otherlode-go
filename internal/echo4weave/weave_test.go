package echo4weave

import (
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/surfacetest"
)

func echoVersions(t *testing.T) []string {
	t.Helper()
	var out []string
	for minor, last := range map[int]int{11: 4, 12: 0, 13: 4, 14: 0, 15: 4, 16: 6} {
		for patch := 0; patch <= last; patch++ {
			out = append(out, fmt.Sprintf("v4.%d.%d", minor, patch))
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		var am, ap, bm, bp int
		fmt.Sscanf(a, "v4.%d.%d", &am, &ap)
		fmt.Sscanf(b, "v4.%d.%d", &bm, &bp)
		return (am*100 + ap) - (bm*100 + bp)
	})
	return out
}

func echoDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "labstack", "echo", "v4@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("echo %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/labstack/echo/v4@%s", version, version)
	}
	return dir
}

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	src := echoDir(t, version)
	pkg, err := build.ImportDir(src, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	for _, f := range pkg.GoFiles {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, f)
	}
	return dir, names
}

func input(t *testing.T, dir string, names []string, race bool) Input {
	t.Helper()
	args := []string{"-p", Path}
	var files []int
	for _, n := range names {
		files = append(files, len(args))
		args = append(args, filepath.Join(dir, n))
	}
	return Input{Args: args, Files: files, Race: race, Dir: t.TempDir(), Imports: func(string) bool { return true }}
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

func releaseSet(v string) string {
	switch {
	case strings.HasPrefix(v, "v4.11."):
		return "v4.11.0-v4.11.4"
	case v == "v4.12.0":
		return "v4.12.0"
	case strings.HasPrefix(v, "v4.13."):
		return "v4.13.0-v4.13.4"
	case strings.HasPrefix(v, "v4.14."), strings.HasPrefix(v, "v4.15."), v == "v4.16.0":
		return "v4.14.0-v4.16.0"
	}
	return "v4.16.1-v4.16.6"
}

func TestEveryReleaseMatchesASet(t *testing.T) {
	want := map[string]string{}
	for _, v := range echoVersions(t) {
		dir, names := releaseFiles(t, v)
		reason, set, _, err := plan(input(t, dir, names, false))
		if err != nil {
			t.Fatal(err)
		}
		if reason != "" || set == "" {
			t.Errorf("%s: %q", v, reason)
		}
		if w := releaseSet(v); set != w {
			t.Errorf("%s matched %s, want %s", v, set, w)
		}
		want[v] = set
	}
	if len(want) != 24 {
		t.Fatalf("%d releases", len(want))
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
			added := res.Args[len(in.Args):]
			want := 5
			if race {
				want = 6
			}
			if len(added) != want {
				t.Errorf("%s race=%t: %d files added: %v", v, race, len(added), added)
			}
		}
	}
}

func TestTheHitIsOneIncrementOrTheNoraceFunction(t *testing.T) {
	for race, want := range map[bool][2]string{
		false: {"otherlodeHits[matchedRouteMethod.otherlodeSlot]++", "otherlodeHits[1]++"},
		true:  {"otherlodeHit(matchedRouteMethod.otherlodeSlot)", "otherlodeHit(1)"},
	} {
		for _, v := range []string{"v4.11.4", "v4.12.0", "v4.14.0", "v4.16.6"} {
			res, in := weaveOf(t, v, race, nil)
			all := editedText(t, res, in)
			if !strings.Contains(all, "ctx.handler = matchedRouteMethod.handler; "+want[0]) {
				t.Errorf("%s race=%t: no %q", v, race, want[0])
			}
			if !strings.Contains(all, "ctx.handler = currentNode.notFoundHandler.handler; "+want[1]) {
				t.Errorf("%s race=%t: no %q", v, race, want[1])
			}
		}
	}
}

func TestADifferentBodyLeavesEchoUnwoven(t *testing.T) {
	res, in := weaveOf(t, "v4.16.6", false, replaceIn(t, "router.go", "ctx.pnames = rPNames\n", "ctx.pnames = rPNames[:len(rPNames):len(rPNames)]\n"))
	if !strings.Contains(res.Reason, "(*Router).Find") || !strings.Contains(res.Reason, "does not match") {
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
	for _, c := range []struct{ version, file, old, new, want string }{
		{"v4.16.6", "echo.go", "route := router.add(method, path, name, func(c Context) error {\n", "route := router.add(method, path, name+\"\", func(c Context) error {\n", "(*Echo).add"},
		{"v4.16.6", "router.go", "r.insert(method, path, h)\n", "r.insert(method, path, h)\n\t_ = 1\n", "(*Router).add"},
		{"v4.16.6", "router.go", "\tswitch method {\n\tcase http.MethodConnect:\n\t\tn.methods.connect = h\n", "\tswitch method {\n\tcase http.MethodConnect:\n\t\tn.methods.connect = h\n\t\t_ = 1\n", "(*node).addMethod"},
		{"v4.16.6", "group.go", "func (g *Group) Any(", "func (g *Group) Any2(", "(*Group).Any"},
		{"v4.16.6", "echo.go", "func (e *Echo) Any(", "func (e *Echo) Any2(", "(*Echo).Any"},
		{"v4.16.6", "route_path.go", "func isEscapedColon(path string, i int) bool {\n", "func isEscapedColon(path string, i int) bool {\n\t_ = 1\n", "func isEscapedColon"},
		{"v4.16.6", "echo.go", "func (e *Echo) ServeHTTP(w http.ResponseWriter, r *http.Request) {\n", "func (e *Echo) ServeHTTP(w http.ResponseWriter, r *http.Request) {\n\t_ = 1\n", "(*Echo).ServeHTTP"},
		{"v4.16.6", "group.go", "func (g *Group) Use(middleware ...MiddlewareFunc) {\n", "func (g *Group) Use(middleware ...MiddlewareFunc) {\n\t_ = 1\n", "(*Group).Use"},
		{"v4.16.6", "echo.go", "func (e *Echo) RouteNotFound(path string, h HandlerFunc, m ...MiddlewareFunc) *Route {\n", "func (e *Echo) RouteNotFound(path string, h HandlerFunc, m ...MiddlewareFunc) *Route {\n\t_ = 1\n", "(*Echo).RouteNotFound"},
		{"v4.16.6", "group.go", "func (g *Group) RouteNotFound(path string, h HandlerFunc, m ...MiddlewareFunc) *Route {\n", "func (g *Group) RouteNotFound(path string, h HandlerFunc, m ...MiddlewareFunc) *Route {\n\t_ = 1\n", "(*Group).RouteNotFound"},
		{"v4.11.4", "router.go", "ppath := path        // Pristine path\n", "ppath := path + \"\"  // Pristine path\n", "(*Router).Add"},
		{"v4.12.0", "router.go", "ppath := path        // Pristine path\n", "ppath := path + \"\"  // Pristine path\n", "(*Router).insert"},
	} {
		t.Run(c.version+" "+c.want, func(t *testing.T) {
			res, _ := weaveOf(t, c.version, false, replaceIn(t, c.file, c.old, c.new))
			if !strings.Contains(res.Reason, c.want) {
				t.Fatalf("reason %q, want %q", res.Reason, c.want)
			}
		})
	}
}

func TestAMixOfReleasesLeavesEchoUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v4.16.6")
	b, err := os.ReadFile(filepath.Join(echoDir(t, "v4.14.0"), "router.go"))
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
	if res.Reason == "" || !strings.Contains(res.Reason, "does not match") {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestAFunctionTheSetLacksIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v4.16.6", false, replaceIn(t, "route_path.go", "func isInlineVerb(", "func isInlineVerb2("))
	if !strings.Contains(res.Reason, "func isInlineVerb") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v4.13.0", "extra.go", "package echo\n\nfunc isEscapedColon(string, int) bool { return false }\n")
	if !strings.Contains(res.Reason, "func isEscapedColon") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAMissingFunctionIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v4.16.6", false, replaceIn(t, "group.go", "func (g *Group) Add(", "func (g *Group) Add2("))
	if !strings.Contains(res.Reason, "(*Group).Add") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACoverBuildIsNamed(t *testing.T) {
	dir, names := releaseFiles(t, "v4.16.6")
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
	dir, names := releaseFiles(t, "v4.16.6")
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
	dir, names := releaseFiles(t, "v4.16.6")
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

func TestACallerOfARegistrationFunctionLeavesEchoUnwoven(t *testing.T) {
	for name, c := range map[string]struct{ version, src, in, callee string }{
		"parser":             {"v4.16.6", "package echo\n\nfunc (r *Router) extra() { r.insert(\"GET\", \"/x\", nil) }\n", "(*Router).extra", "insert"},
		"parser old":         {"v4.11.4", "package echo\n\nfunc (r *Router) extra() { r.Add(\"GET\", \"/x\", nil) }\n", "(*Router).extra", "Add"},
		"Router.add":         {"v4.16.6", "package echo\n\nfunc (r *Router) extra() { r.add(\"GET\", \"/x\", \"\", nil) }\n", "(*Router).extra", "add"},
		"Echo.add":           {"v4.16.6", "package echo\n\nfunc (e *Echo) extra() { e.add(\"\", \"GET\", \"/x\", nil) }\n", "(*Echo).extra", "add"},
		"store":              {"v4.16.6", "package echo\n\nfunc (n *node) extra(h *routeMethod) { n.addMethod(\"GET\", h) }\n", "(*node).extra", "addMethod"},
		"insertNode":         {"v4.16.6", "package echo\n\nfunc (r *Router) extra(rm routeMethod) { r.insertNode(\"GET\", \"/x\", staticKind, rm, nil) }\n", "(*Router).extra", "insertNode"},
		"Find":               {"v4.16.6", "package echo\n\nfunc (e *Echo) extra(c Context) { e.router.Find(\"GET\", \"/x\", c) }\n", "(*Echo).extra", "Find"},
		"Find in a function": {"v4.16.6", "package echo\n\nfunc extra(r *Router, c Context) { r.Find(\"GET\", \"/x\", c) }\n", "func extra", "Find"},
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
	res := weaveWithExtra(t, "v4.16.6", "extra.go", "package echo\n\nfunc init() {}\n\nfunc _() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAReadFunctionDeclaredTwiceLeavesEchoUnwoven(t *testing.T) {
	res := weaveWithExtra(t, "v4.16.6", "extra.go", "package echo\n\nfunc (g *Group) Any(string, HandlerFunc, ...MiddlewareFunc) []*Route { return nil }\n")
	if !strings.Contains(res.Reason, "(*Group).Any") || !strings.Contains(res.Reason, "twice") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAFunctionTheWeaveDoesNotReadMayBeDeclaredTwice(t *testing.T) {
	res := weaveWithExtra(t, "v4.16.6", "extra.go", "package echo\n\nfunc (e *Echo) Routes() []*Route { return nil }\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACompletenessCheckFindsASiteWithoutAnEdit(t *testing.T) {
	for name, c := range map[string]struct{ version, src string }{
		"assignment":    {"v4.16.6", "package echo\n\nfunc (rm *routeMethod) extra(h HandlerFunc) { rm.handler = h }\n"},
		"keyed literal": {"v4.16.6", "package echo\n\nfunc extra(h HandlerFunc) *routeMethod { return &routeMethod{handler: h} }\n"},
		"old literal":   {"v4.11.4", "package echo\n\nfunc extra(h HandlerFunc) routeMethod { return routeMethod{\"\", nil, h} }\n"},
		"copy":          {"v4.16.6", "package echo\n\nfunc extra(rm *routeMethod) routeMethod { return *rm }\n"},
		"copy by value": {"v4.16.6", "package echo\n\nfunc extra(a routeMethod) routeMethod { b := a; return b }\n"},
		"read":          {"v4.16.6", "package echo\n\nfunc extra(rm *routeMethod) HandlerFunc { return rm.handler }\n"},
		"find read":     {"v4.16.6", "package echo\n\nfunc (r *Router) extraFind(n *node) HandlerFunc { return n.notFoundHandler.handler }\n"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", c.src)
			if res.Reason == "" || !strings.Contains(res.Reason, "extra") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestAHandlerReadInFindWithoutAnEditFailsTheCheck(t *testing.T) {
	dir, names := releaseFiles(t, "v4.16.6")
	replaceIn(t, "router.go", "\t\trPath = matchedRouteMethod.ppath\n", "\t\trPath = matchedRouteMethod.ppath\n\t\t_ = matchedRouteMethod.handler\n")(dir)
	in := input(t, dir, names, false)
	srcs := make([][]byte, len(in.Files))
	for n, i := range in.Files {
		srcs[n], _ = os.ReadFile(in.Args[i])
	}
	locs := map[string]located{}
	for n, i := range in.Files {
		ds, _ := fwweave.Declarations(in.Args[i], srcs[n])
		for k, span := range ds {
			locs[k] = located{n, span}
		}
	}
	_, planned, reason := placeEdits(shapes["v4.16.1-v4.16.6"], false, srcs, locs)
	if reason != "" {
		t.Fatal(reason)
	}
	_, _, reason = analyze(in, srcs, planned, "")
	if !strings.Contains(reason, "(*Router).Find") || !strings.Contains(reason, "reads the handler of a matched route") {
		t.Fatalf("reason %q", reason)
	}
}

func TestSitesThatCannotHoldARouteNeedNoEdit(t *testing.T) {
	res := weaveWithExtra(t, "v4.16.6", "extra.go", "package echo\n\nfunc extraEmpty() routeMethod { return routeMethod{} }\n\nfunc (c *context) extra(h HandlerFunc) { c.handler = h }\n")
	if !strings.Contains(res.Reason, "did not read") {
		t.Fatalf("an unlisted empty literal: %q", res.Reason)
	}
	for _, s := range goldenSets(t) {
		got, ok := lines("sites.txt", s)
		if !ok || !slices.Contains(got, "empty literal <- Router.insert") && !slices.Contains(got, "empty literal <- Router.insertNode") && !slices.Contains(got, "empty literal <- Router.Add") {
			t.Errorf("%s lists %v", s, got)
		}
	}
	res = weaveWithExtra(t, "v4.16.6", "extra.go", "package echo\n\nfunc (c *context) extra(h HandlerFunc) { c.handler = h }\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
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

func TestEverySetHasAShapeAndNamesItsReleases(t *testing.T) {
	names := goldenSets(t)
	slices.Sort(names)
	want := []string{"v4.11.0-v4.11.4", "v4.12.0", "v4.13.0-v4.13.4", "v4.14.0-v4.16.0", "v4.16.1-v4.16.6"}
	if !slices.Equal(names, want) {
		t.Fatalf("sets %v", names)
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
				case "Router.insertNode":
					if s != "v4.11.0-v4.11.4" {
						t.Errorf("%s lacks %s", s, k)
					}
				case "func parseRoutePath", "func walkRoutePath", "func isEscapedColon", "func isInlineVerb":
					if s == "v4.16.1-v4.16.6" {
						t.Errorf("%s lacks %s", s, k)
					}
				default:
					t.Errorf("%s lacks %s", s, k)
				}
			}
		}
	}
}

func TestAnInlineVerbFollowsTheSet(t *testing.T) {
	for v, want := range map[string]string{"v4.11.4": "false", "v4.12.0": "false", "v4.13.0": "false", "v4.14.0": "false", "v4.16.0": "false", "v4.16.1": "true", "v4.16.6": "true"} {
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

func TestEchoInTheStampIsReasonedAndStandsAlone(t *testing.T) {
	dir, names := releaseFiles(t, "v4.16.6")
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
