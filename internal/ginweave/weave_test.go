package ginweave

import (
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/surfacetest"
)

var releases = []string{"v1.9.0", "v1.9.1", "v1.10.0", "v1.10.1", "v1.11.0", "v1.12.0"}

func ginDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "gin-gonic", "gin@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("gin %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/gin-gonic/gin@%s", version, version)
	}
	return dir
}

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	src := ginDir(t, version)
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

func TestEveryReadReleaseIsWoven(t *testing.T) {
	for _, v := range releases {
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
	for race, want := range map[bool]string{false: "otherlodeHits[value.otherlodeSlot]++", true: "otherlodeHit(value.otherlodeSlot)"} {
		res, in := weaveOf(t, "v1.12.0", race, nil)
		var all strings.Builder
		for _, i := range in.Files {
			b, _ := os.ReadFile(res.Args[i])
			all.Write(b)
		}
		if !strings.Contains(all.String(), "if value.handlers != nil { "+want) {
			t.Errorf("race=%t: no %q", race, want)
		}
	}
}

func TestADifferentBodyLeavesGinUnwoven(t *testing.T) {
	res, in := weaveOf(t, "v1.12.0", false, replaceIn(t, "gin.go", "c.fullPath = value.fullPath\n", "c.fullPath = value.fullPath + \"\"\n"))
	if !strings.Contains(res.Reason, "(*Engine).handleHTTPRequest") || !strings.Contains(res.Reason, "does not match") {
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
	if !strings.Contains(string(b), "version: 1") || !strings.Contains(string(b), `reason: "`) || !strings.HasPrefix(string(b), "package gin\n") {
		t.Errorf("stamp:\n%s", b)
	}
}

func TestAMixOfReleasesLeavesGinUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v1.12.0")
	old := ginDir(t, "v1.9.1")
	b, err := os.ReadFile(filepath.Join(old, "tree.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tree.go"), b, 0o644); err != nil {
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

func TestAMissingFunctionIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v1.12.0", false, replaceIn(t, "routergroup.go", "func (group *RouterGroup) Match(", "func (group *RouterGroup) Matches("))
	if !strings.Contains(res.Reason, "(*RouterGroup).Match") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACoverBuildIsNamed(t *testing.T) {
	dir, names := releaseFiles(t, "v1.12.0")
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

func TestAnImportTheBuildLacksLeavesGinUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v1.12.0")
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

func extraFile(t *testing.T, name, src string) func(string) {
	return func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func weaveWithExtra(t *testing.T, name, src string) Result {
	t.Helper()
	dir, names := releaseFiles(t, "v1.12.0")
	extraFile(t, name, src)(dir)
	res, err := Weave(input(t, dir, append(names, name), false))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestACallerOfARegistrationFunctionLeavesGinUnwoven(t *testing.T) {
	res := weaveWithExtra(t, "extra.go", "package gin\n\nfunc (engine *Engine) extra() { engine.addRoute(\"GET\", \"/x\", nil) }\n")
	if !strings.Contains(res.Reason, "(*Engine).extra") || !strings.Contains(res.Reason, "addRoute") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestADispatchOutsideHandleHTTPRequestLeavesGinUnwoven(t *testing.T) {
	res := weaveWithExtra(t, "extra.go", "package gin\n\nfunc (engine *Engine) extra(n *node) { n.getValue(\"/x\", nil, nil, false) }\n")
	if !strings.Contains(res.Reason, "(*Engine).extra") || !strings.Contains(res.Reason, "getValue") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestASecondInitOrBlankFunctionLeavesGinWoven(t *testing.T) {
	res := weaveWithExtra(t, "extra.go", "package gin\n\nfunc init() {}\n\nfunc _() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAReadFunctionDeclaredTwiceLeavesGinUnwoven(t *testing.T) {
	res := weaveWithExtra(t, "extra.go", "package gin\n\nfunc (group *RouterGroup) Any(string, ...HandlerFunc) IRoutes { return nil }\n")
	if !strings.Contains(res.Reason, "(*RouterGroup).Any") || !strings.Contains(res.Reason, "twice") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestTheAppengineBuildIsWoven(t *testing.T) {
	src := ginDir(t, "v1.12.0")
	ctx := build.Default
	ctx.BuildTags = []string{"appengine"}
	pkg, err := ctx.ImportDir(src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(pkg.GoFiles, "context_appengine.go") {
		t.Fatalf("files %v", pkg.GoFiles)
	}
	dir := t.TempDir()
	for _, f := range pkg.GoFiles {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Weave(input(t, dir, pkg.GoFiles, false))
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAnEscapedColonFollowsTheRelease(t *testing.T) {
	for v, want := range map[string]string{"v1.9.1": "false", "v1.10.1": "false", "v1.11.0": "true", "v1.12.0": "true"} {
		res, in := weaveOf(t, v, false, nil)
		var got []byte
		for _, a := range res.Args[len(in.Args):] {
			if filepath.Base(a) == "otherlode_gin_release.go" {
				got, _ = os.ReadFile(a)
			}
		}
		if !strings.Contains(string(got), "const otherlodeEscapedColon = "+want+"\n") {
			t.Errorf("%s: %q", v, got)
		}
	}
}

func TestACompletenessCheckFindsASiteWithoutAnEdit(t *testing.T) {
	for name, src := range map[string]string{
		"assignment": "package gin\n\nfunc (n *node) extra(h HandlersChain) { n.handlers = h }\n",
		"result":     "package gin\n\nfunc extra(h HandlersChain) (v nodeValue) { v.handlers = h; return }\n",
		"literal":    "package gin\n\nfunc extra(h HandlersChain) *node { return &node{handlers: h} }\n",
		"unkeyed":    "package gin\n\nfunc extra() nodeValue { return nodeValue{nil, nil, false, \"\"} }\n",
		"copy":       "package gin\n\nfunc extra(n *node) node { return *n }\n",
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, "extra.go", src)
			if !strings.Contains(res.Reason, "extra") || !strings.Contains(res.Reason, "no edit") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestASiteThatCannotHoldARouteNeedsNoEdit(t *testing.T) {
	res := weaveWithExtra(t, "extra.go", "package gin\n\nfunc (c *Context) extra(h HandlersChain) { c.handlers = h }\n\nfunc extraNode() *node { return &node{fullPath: \"/\"} }\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestASkippedNodeHoldsNoRoute(t *testing.T) {
	sets := goldenSets(t)
	if len(sets) != 4 {
		t.Fatalf("%d sets", len(sets))
	}
	for _, s := range sets {
		b, err := golden.ReadFile("golden/" + s + "/" + goldenName("type skippedNode"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "handlers") || strings.Contains(string(b), "otherlode") || !strings.Contains(string(b), "node        *node") {
			t.Errorf("%s: %s", s, b)
		}
	}
}

func TestEverySetNamesItsReleases(t *testing.T) {
	names := goldenSets(t)
	slices.Sort(names)
	want := []string{"v1.10.0-v1.10.1", "v1.11.0", "v1.12.0", "v1.9.0-v1.9.1"}
	if !slices.Equal(names, want) {
		t.Fatalf("sets %v", names)
	}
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
	res, in := weaveOf(t, releases[len(releases)-1], false, nil)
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
