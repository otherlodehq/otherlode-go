package chiweave

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	in := inputOf(t, version, dir, names, race)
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
	"v5.0.0": "v5.0.0", "v5.0.1": "v5.0.1",
	"v5.0.2": "v5.0.2-v5.0.7", "v5.0.3": "v5.0.2-v5.0.7", "v5.0.4": "v5.0.2-v5.0.7", "v5.0.5": "v5.0.2-v5.0.7", "v5.0.6": "v5.0.2-v5.0.7", "v5.0.7": "v5.0.2-v5.0.7",
	"v5.0.8": "v5.0.8", "v5.0.9": "v5.0.9-v5.0.10", "v5.0.10": "v5.0.9-v5.0.10", "v5.0.11": "v5.0.11", "v5.0.12": "v5.0.12",
	"v5.0.13": "v5.0.13-v5.1.0", "v5.0.14": "v5.0.13-v5.1.0", "v5.1.0": "v5.0.13-v5.1.0",
	"v5.2.0": "v5.2.0-v5.2.1", "v5.2.1": "v5.2.0-v5.2.1", "v5.2.2": "v5.2.2", "v5.2.3": "v5.2.3",
	"v5.2.4": "v5.2.4-v5.2.5", "v5.2.5": "v5.2.4-v5.2.5",
	"v5.3.0": "v5.3.0", "v5.3.1": "v5.3.1", "v5.3.2": "v5.3.2",
	"v5.4.0": "v5.4.0-v5.5.0", "v5.5.0": "v5.4.0-v5.5.0",
}

func TestEveryReleaseMatchesItsSet(t *testing.T) {
	versions := chiVersions()
	if len(versions) != 27 || len(releaseSets) != 27 {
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
	for _, s := range shapes {
		for _, e := range edits(s, true) {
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
	}
}

func TestEverySetCallsSetEndpointOnlyFromInsertRouteAndInsertRouteOnlyFromHandle(t *testing.T) {
	setCall := regexp.MustCompile(`(\w+)\.setEndpoint\(method, handler, pattern\)`)
	setThenReturn := regexp.MustCompile(`(\w+)\.setEndpoint\(method, handler, pattern\)\n\s+return (\w+)\n`)
	for _, set := range goldenSets(t) {
		callers, _ := lines("callers.txt", set)
		var toSet, toInsert []string
		for _, c := range callers {
			switch {
			case strings.HasPrefix(c, "node.setEndpoint <- "):
				toSet = append(toSet, c)
			case strings.HasPrefix(c, "node.InsertRoute <- "):
				toInsert = append(toInsert, c)
			}
		}
		if !slices.Equal(toSet, []string{"node.setEndpoint <- node.InsertRoute"}) {
			t.Errorf("%s: setEndpoint is called from %v", set, toSet)
		}
		if !slices.Equal(toInsert, []string{"node.InsertRoute <- Mux.handle"}) {
			t.Errorf("%s: InsertRoute is called from %v", set, toInsert)
		}
		for _, k := range []string{"node.setEndpoint", "node.InsertRoute", "Mux.handle"} {
			if !slices.Contains(read, k) {
				t.Errorf("%s is not read", k)
			}
		}
		insert, err := golden.ReadFile("golden/" + set + "/" + fwweave.GoldenName("node.InsertRoute"))
		if err != nil {
			t.Fatal(err)
		}
		calls, pairs := setCall.FindAllSubmatch(insert, -1), setThenReturn.FindAllSubmatch(insert, -1)
		if len(calls) == 0 || len(calls) != len(pairs) {
			t.Errorf("%s: %d setEndpoint calls and %d followed by a return of the same node", set, len(calls), len(pairs))
		}
		for _, p := range pairs {
			if !bytes.Equal(p[1], p[2]) {
				t.Errorf("%s: %s.setEndpoint is followed by return %s", set, p[1], p[2])
			}
		}
		handle, err := golden.ReadFile("golden/" + set + "/" + fwweave.GoldenName("Mux.handle"))
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(handle, []byte("return mx.tree.InsertRoute(method, pattern, h)\n")); n != 1 || bytes.Count(handle, []byte("InsertRoute")) != 1 {
			t.Errorf("%s: Mux.handle calls InsertRoute %d times in a return", set, n)
		}
	}
}

func TestTheRegistrationHookWrapsTheInsertRouteReturnOnce(t *testing.T) {
	const want = "otherlodeR := otherlodeBegin(mx, method, pattern, handler); defer otherlodeEnd(&otherlodeR); return otherlodeAfter(&otherlodeR, mx.tree.InsertRoute(method, pattern, h))"
	for _, v := range chiVersions() {
		res, in := weaveOf(t, v, false, nil)
		all := editedText(t, res, in)
		if n := strings.Count(all, want); n != 1 {
			t.Errorf("%s: %d hooks", v, n)
		}
		if strings.Contains(all, "otherlodeWrote") || strings.Contains(all, "otherlodeCur") {
			t.Errorf("%s: the old write hook is woven", v)
		}
	}
}

func TestEveryReadReleaseIsWoven(t *testing.T) {
	for _, v := range chiVersions() {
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
			if edited != 3 {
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

func TestTheHitIsOneIncrementOrTheNoraceFunction(t *testing.T) {
	for race, c := range map[bool]struct{ hit, slot, late string }{
		false: {"otherlodeHits[rctx.otherlodeSlot]++; h.ServeHTTP(w, r)", "rctx.otherlodeSlot = h.otherlodeSlot; return xn", "if rctx != nil { if mx.otherlodeState == nil { otherlodeLate(mx, rctx) };"},
		true:  {"otherlodeHit(rctx.otherlodeSlot); h.ServeHTTP(w, r)", "rctx.otherlodeSlot = otherlodeSlotOf(h); return xn", "if rctx != nil { if otherlodeUnseen(mx) { otherlodeLate(mx, rctx) };"},
	} {
		for _, v := range chiVersions() {
			res, in := weaveOf(t, v, race, nil)
			all := editedText(t, res, in)
			if n := strings.Count(all, c.hit); n != 1 {
				t.Errorf("%s race=%t: %d hits of %q", v, race, n, c.hit)
			}
			if n := strings.Count(all, c.slot); n != 2 {
				t.Errorf("%s race=%t: %d slot stores of %q", v, race, n, c.slot)
			}
			if n := strings.Count(all, c.late); n != 1 {
				t.Errorf("%s race=%t: %d late checks of %q", v, race, n, c.late)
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
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+pathOf(v)+"\n\n"+goDirective(t, v)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEveryWovenReleaseCompiles(t *testing.T) {
	for _, v := range chiVersions() {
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

func initSymbols(t *testing.T, dir string) []string {
	t.Helper()
	cmd := exec.Command("go", "build", "-buildmode=archive", "-o", filepath.Join(dir, "x.a"), ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := exec.Command("go", "tool", "nm", "-size", filepath.Join(dir, "x.a")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var syms []string
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); strings.Contains(l, "init") && len(f) >= 3 {
			syms = append(syms, strings.Join(f[1:], " "))
		}
	}
	slices.Sort(syms)
	return syms
}

func TestAWovenChiAddsNoInitWork(t *testing.T) {
	for _, v := range []string{"v5.0.0", "v5.5.0", "v1.5.5"} {
		dir, _ := releaseFiles(t, v)
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+pathOf(v)+"\n\n"+goDirective(t, v)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		plain, woven := initSymbols(t, dir), initSymbols(t, wovenModule(t, v, false))
		if len(plain) == 0 || !slices.Equal(plain, woven) {
			t.Errorf("%s: init symbols differ\nplain %v\nwoven %v", v, plain, woven)
		}
	}
}

func TestTheWovenGlueKeepsItsRules(t *testing.T) {
	scenarios, err := os.ReadFile(filepath.Join("testdata", "glue_test.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"v5.0.0", "v5.5.0", "v1.5.5"} {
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

func goDirective(t *testing.T, version string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(chiDir(t, version), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "go ") {
			return l
		}
	}
	t.Fatalf("%s go.mod has no go directive", version)
	return ""
}

func TestADifferentBodyLeavesChiUnwoven(t *testing.T) {
	res, in := weaveOf(t, "v5.5.0", false, replaceIn(t, "tree.go", "if xsearch == \"\" {\n\t\t\t\tcontinue\n\t\t\t}", "if xsearch == \"\" || false {\n\t\t\t\tcontinue\n\t\t\t}"))
	if !strings.Contains(res.Reason, "node.findRoute") || !strings.Contains(res.Reason, "does not match") {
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
	if !strings.Contains(string(b), "version: 1") || !strings.Contains(string(b), `reason: "`) || !strings.HasPrefix(string(b), "package chi\n") {
		t.Errorf("stamp:\n%s", b)
	}
}

func TestEachMismatchNamesTheFunctionThatDiffered(t *testing.T) {
	for _, c := range []struct{ name, version, file, old, new, want string }{
		{"edited: handle", "v5.5.0", "mux.go", "return mx.tree.InsertRoute(method, pattern, h)\n", "return mx.tree.InsertRoute(method, pattern, h) //\n", "Mux.handle"},
		{"edited: routeHTTP", "v5.5.0", "mux.go", "// Find the route\n", "// Find the route.\n\t_ = 1\n", "Mux.routeHTTP"},
		{"edited: Mount", "v5.5.0", "mux.go", "mx.handle(mALL|mSTUB, pattern+\"/\", mountHandler)\n", "mx.handle(mALL|mSTUB, pattern+\"/\", mountHandler) //\n", "Mux.Mount"},
		{"edited: ServeHTTP", "v5.5.0", "mux.go", "rctx.Reset()\n", "rctx.Reset()\n\t_ = 1\n", "Mux.ServeHTTP"},
		{"edited: NewMux", "v5.5.0", "mux.go", "return NewRouteContext()\n", "return NewRouteContext() //\n", "func NewMux"},
		{"edited: setEndpoint", "v5.5.0", "tree.go", "paramKeys := patParamKeys(pattern)\n", "paramKeys := patParamKeys(pattern) //\n", "node.setEndpoint"},
		{"edited: findRoute", "v5.5.0", "tree.go", "// recursively find the next node..\n", "// recursively find the next node.\n\t\t_ = 1\n", "node.findRoute"},
		{"edited: type endpoint", "v5.5.0", "tree.go", "paramKeys []string\n", "paramKeys []string // keys\n", "type endpoint"},
		{"edited: type Context", "v5.5.0", "context.go", "methodNotAllowed bool\n", "methodNotAllowed bool // 405\n", "type Context"},
		{"edited: type Mux", "v5.5.0", "mux.go", "tree *node\n", "tree *node // trie\n", "type Mux"},
		{"read: FindRoute", "v5.5.0", "tree.go", "// Reset the context routing pattern and params\n", "// Reset the context routing pattern and params.\n\t_ = 1\n", "node.FindRoute"},
		{"read: InsertRoute", "v5.5.0", "tree.go", "// Look for the edge to attach to\n", "// Look for the edge to attach to.\n\t\t_ = 1\n", "node.InsertRoute"},
		{"read: Value", "v5.5.0", "tree.go", "mh = &endpoint{}\n", "mh = &endpoint{} //\n", "endpoints.Value"},
		{"read: With", "v5.5.0", "mux.go", "// Copy middlewares from parent inline muxs\n", "// Copy middlewares from parent inline muxs.\n\t_ = 1\n", "Mux.With"},
		{"read: Group", "v5.5.0", "mux.go", "im := mx.With()\n", "im := mx.With() //\n", "Mux.Group"},
		{"read: Find", "v5.5.0", "mux.go", "node, _, _ := mx.tree.FindRoute(rctx, m, path)\n", "node, _, _ := mx.tree.FindRoute(rctx, m, path) //\n", "Mux.Find"},
		{"read: Get", "v5.5.0", "mux.go", "mx.handle(mGET, pattern, handlerFn)\n", "mx.handle(mGET, pattern, handlerFn) //\n", "Mux.Get"},
		{"read: Handle", "v5.5.0", "mux.go", "mx.handle(mALL, pattern, handler)\n", "mx.handle(mALL, pattern, handler) //\n", "Mux.Handle"},
		{"read: Method", "v5.5.0", "mux.go", "mx.handle(m, pattern, handler)\n", "mx.handle(m, pattern, handler) //\n", "Mux.Method"},
		{"read: Handler", "v5.5.0", "chain.go", "Handler(h http.Handler) http.Handler {\n\treturn &ChainHandler{h, chain(mws, h), mws}\n", "Handler(h http.Handler) http.Handler {\n\treturn &ChainHandler{h, chain(mws, h), mws} //\n", "Middlewares.Handler"},
		{"read: type ChainHandler", "v5.5.0", "chain.go", "Endpoint    http.Handler\n", "Endpoint    http.Handler // end\n", "type ChainHandler"},
		{"read: methodMap", "v5.5.0", "tree.go", "http.MethodGet:     mGET,\n", "http.MethodGet: mGET,\n", "var methodMap"},
		{"read: const block", "v5.5.0", "tree.go", "mTRACE\n)", "mTRACE\n\tmEXTRA\n)", "const mSTUB"},
		{"read: type nodes", "v5.5.0", "tree.go", "type nodes []*node\n", "type nodes [](*node)\n", "type nodes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, _ := weaveOf(t, c.version, false, replaceIn(t, c.file, c.old, c.new))
			if !strings.Contains(res.Reason, c.want) {
				t.Fatalf("reason %q, want %q", res.Reason, c.want)
			}
		})
	}
}

func TestAMixOfReleasesLeavesChiUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	b, err := os.ReadFile(filepath.Join(chiDir(t, "v5.2.0"), "tree.go"))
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
	if !strings.Contains(res.Reason, "does not match") {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestAFunctionTheSetLacksIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v5.5.0", false, replaceIn(t, "chain.go", "func chain(", "func chain2("))
	if !strings.Contains(res.Reason, "func chain") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v5.3.0", "extra.go", "package chi\n\nfunc (mx *Mux) Query(pattern string, handlerFn http.HandlerFunc) {}\n")
	if !strings.Contains(res.Reason, "Mux.Query") {
		t.Fatalf("reason %q", res.Reason)
	}
	res = weaveWithExtra(t, "v5.0.0", "extra.go", "package chi\n\nfunc setPattern() {}\n")
	if !strings.Contains(res.Reason, "func setPattern") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAMissingFunctionIsNamed(t *testing.T) {
	res, _ := weaveOf(t, "v5.5.0", false, replaceIn(t, "mux.go", "func (mx *Mux) Trace(", "func (mx *Mux) Trace2("))
	if !strings.Contains(res.Reason, "Mux.Trace") {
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

func TestAnImportTheBuildLacksLeavesChiUnwoven(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	in := input(t, dir, names, false)
	in.Imports = func(p string) bool { return p != "strings" }
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "strings") {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACallerOfTheRegistrationOrLookupPathLeavesChiUnwoven(t *testing.T) {
	for name, c := range map[string]struct{ version, src, in, callee string }{
		"handle":        {"v5.5.0", "package chi\n\nfunc (mx *Mux) extra() { mx.handle(mGET, \"/x\", nil) }\n", "Mux.extra", "handle"},
		"InsertRoute":   {"v5.5.0", "package chi\n\nfunc (mx *Mux) extra() { mx.tree.InsertRoute(mGET, \"/x\", nil) }\n", "Mux.extra", "InsertRoute"},
		"setEndpoint":   {"v5.5.0", "package chi\n\nfunc (n *node) extra() { n.setEndpoint(mGET, nil, \"/x\") }\n", "node.extra", "setEndpoint"},
		"Value":         {"v5.5.0", "package chi\n\nfunc (n *node) extra() { n.endpoints.Value(mGET) }\n", "node.extra", "Value"},
		"FindRoute":     {"v5.5.0", "package chi\n\nfunc (mx *Mux) extra(c *Context) { mx.tree.FindRoute(c, mGET, \"/\") }\n", "Mux.extra", "FindRoute"},
		"findRoute":     {"v5.5.0", "package chi\n\nfunc (mx *Mux) extra(c *Context) { mx.tree.findRoute(c, mGET, \"/\") }\n", "Mux.extra", "findRoute"},
		"old handle":    {"v5.0.0", "package chi\n\nfunc (mx *Mux) extra() { mx.handle(mGET, \"/x\", nil) }\n", "Mux.extra", "handle"},
		"old FindRoute": {"v5.0.0", "package chi\n\nfunc extra(n *node, c *Context) { n.FindRoute(c, mGET, \"/\") }\n", "func extra", "FindRoute"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", c.src)
			if !strings.Contains(res.Reason, c.in) || !strings.Contains(res.Reason, c.callee) || !strings.Contains(res.Reason, "did not read") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestASecondInitOrBlankFunctionLeavesChiWoven(t *testing.T) {
	res := weaveWithExtra(t, "v5.5.0", "extra.go", "package chi\n\nfunc init() {}\n\nfunc _() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestAReadFunctionDeclaredTwiceLeavesChiUnwovenOnlyWhenTheWeaveReadsIt(t *testing.T) {
	for decl, src := range map[string]string{
		"Mux.routeHTTP":    "func (mx *Mux) routeHTTP(http.ResponseWriter, *http.Request) {}",
		"Mux.handle":       "func (mx *Mux) handle(methodTyp, string, http.Handler) *node { return nil }",
		"node.setEndpoint": "func (n *node) setEndpoint(methodTyp, http.Handler, string) {}",
		"func NewMux":      "func NewMux() *Mux { return nil }",
		"Mux.Get":          "func (mx *Mux) Get(string, http.HandlerFunc) {}",
	} {
		res := weaveWithExtra(t, "v5.5.0", "extra.go", "package chi\n\nimport \"net/http\"\n\nvar _ http.Handler\n\n"+src+"\n")
		if !strings.Contains(res.Reason, decl) || !strings.Contains(res.Reason, "twice") {
			t.Errorf("%s: reason %q", decl, res.Reason)
		}
	}
	res := weaveWithExtra(t, "v5.5.0", "extra.go", "package chi\n\nfunc (mx *Mux) Routes() []Route { return nil }\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACompletenessCheckFindsASiteWithoutAnEdit(t *testing.T) {
	for name, c := range map[string]struct{ version, src string }{
		"assignment":         {"v5.5.0", "package chi\n\nfunc (e *endpoint) extra(h http.Handler) { e.handler = h }\n"},
		"keyed literal":      {"v5.5.0", "package chi\n\nfunc extra(h http.Handler) *endpoint { return &endpoint{handler: h} }\n"},
		"positional":         {"v5.5.0", "package chi\n\nfunc extra(h http.Handler) *endpoint { return &endpoint{h, \"\", nil} }\n"},
		"old keyed literal":  {"v5.0.0", "package chi\n\nfunc extra(h http.Handler) *endpoint { return &endpoint{handler: h} }\n"},
		"copy":               {"v5.5.0", "package chi\n\nfunc extra(e *endpoint) endpoint { return *e }\n"},
		"copy by value":      {"v5.5.0", "package chi\n\nfunc extra(a endpoint) endpoint { b := a; return b }\n"},
		"literal no handler": {"v5.5.0", "package chi\n\nfunc extra() endpoint { return endpoint{pattern: \"/\"} }\n"},
		"empty literal":      {"v5.5.0", "package chi\n\nfunc extra() endpoint { return endpoint{} }\n"},
		"stub write":         {"v5.5.0", "package chi\n\nfunc (n *node) extra(h http.Handler) { n.endpoints.Value(mGET).handler = h }\n"},
		"pool":               {"v5.5.0", "package chi\n\nfunc extra(mx *Mux) { mx.pool.New = func() any { return nil } }\n"},
		"mux literal":        {"v5.5.0", "package chi\n\nfunc extra() *Mux { return &Mux{} }\n"},
	} {
		t.Run(name, func(t *testing.T) {
			res := weaveWithExtra(t, c.version, "extra.go", "package chi\n\nimport \"net/http\"\n\nvar _ http.Handler\n\n"+strings.TrimPrefix(c.src, "package chi\n\n"))
			if res.Reason == "" || !strings.Contains(res.Reason, "extra") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestAFindRouteReturnWithoutAnEditFailsTheCheck(t *testing.T) {
	for _, v := range []string{"v5.0.0", "v5.5.0"} {
		dir, names := releaseFiles(t, v)
		replaceIn(t, "tree.go", "h.paramKeys...)\n\t\t\t\t\treturn xn\n", "h.paramKeys...)\n\t\t\t\t\treturn xn\n\t\t\t\t}\n\t\t\t\tif false {\n\t\t\t\t\treturn nodes{xn}[0]\n")(dir)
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
		set := shapes[releaseSets[v]]
		_, planned, reason := placeEdits(set, false, srcs, locs)
		if reason == "" {
			_, _, reason = analyze(in, srcs, planned, "")
		}
		if !strings.Contains(reason, "node.findRoute") || !strings.Contains(reason, "returns a node") {
			t.Fatalf("%s: reason %q", v, reason)
		}
	}
}

func TestEveryFindRouteReturnIsNilTheRecursiveCallOrAnEditedLeaf(t *testing.T) {
	for _, v := range chiVersions() {
		res, in := weaveOf(t, v, false, nil)
		if res.Reason != "" {
			t.Fatalf("%s: %s", v, res.Reason)
		}
		all := editedText(t, res, in)
		if n := strings.Count(all, "rctx.otherlodeSlot = h.otherlodeSlot; return xn"); n != 2 {
			t.Errorf("%s: %d edited leaves", v, n)
		}
	}
}

func TestTheOnlyEndpointWriteWithoutAnEditIsTheStubWrite(t *testing.T) {
	for _, s := range goldenSets(t) {
		got, _ := lines("sites.txt", s)
		if !slices.Contains(got, "stub write <- node.setEndpoint") {
			t.Errorf("%s lists %v", s, got)
		}
		for _, g := range got {
			if strings.HasPrefix(g, "unresolved handler assignment") || strings.HasPrefix(g, "copy") {
				t.Errorf("%s lists %q", s, g)
			}
		}
	}
	for _, v := range chiVersions() {
		dir, names := releaseFiles(t, v)
		in := input(t, dir, names, false)
		for _, i := range in.Files {
			b, _ := os.ReadFile(in.Args[i])
			ds, _ := fwweave.Declarations(in.Args[i], b)
			span, ok := ds["node.setEndpoint"]
			if !ok {
				continue
			}
			var writes []string
			for _, l := range strings.Split(string(b[span[0]:span[1]]), "\n") {
				if strings.Contains(l, ".handler = ") {
					writes = append(writes, strings.TrimSpace(l))
				}
			}
			want := []string{"n.endpoints.Value(mSTUB).handler = handler", "h.handler = handler", "h.handler = handler", "h.handler = handler"}
			if !slices.Equal(writes, want) {
				t.Errorf("%s: setEndpoint writes %q", v, writes)
			}
		}
	}
}

func TestChiInTheStampIsReasonedAndStandsAlone(t *testing.T) {
	dir, names := releaseFiles(t, "v5.5.0")
	in := input(t, dir, names, false)
	res, err := Stamp(in, "chi is inside the include rules")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason == "" {
		t.Fatal("no reason")
	}
	checkStamp(t, res, in)
}

func TestTheWeaveAddsNothingAnApplicationCanSee(t *testing.T) {
	v := chiVersions()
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
