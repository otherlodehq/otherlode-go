package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const genMethodMod = "example.com/genmethod"

var genMethodFiles = map[string]string{
	"go.mod": "module " + genMethodMod + "\n\ngo 1.27\n\nrequire go.otherlode.dev/go v0.0.0\n",
	"dep/dep.go": `package dep

type Runner interface{ Run() }

type Conv struct{}

func (Conv) Do[X Runner](x X) { x.Run() }
`,
	"t/t.go": `package t

type U struct{}

func (U) Run() {}
`,
	"main.go": `package main

import (
	"fmt"
	"runtime"
	_ "unsafe"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/genmethod/dep"
	"example.com/genmethod/t"
)

//go:linkname gateReport go.otherlode.dev/go/otherlode.gateReport
var gateReport string

type S struct{}

var names []string

func here() string {
	pc, _, _, _ := runtime.Caller(1)
	return runtime.FuncForPC(pc).Name()
}

func (S) M[X any]() {
	names = append(names, here())
	func() { names = append(names, here()) }()
}

func caller() { S{}.M[int]() }

func main() {
	var s S
	s.M[string]()
	caller()
	var c dep.Conv
	c.Do(t.U{})
	fmt.Println("gate:", gateReport)
	for _, n := range names {
		fmt.Println("name:", n)
	}
	select {}
}
`,
}

func goMinor(t *testing.T) int {
	t.Helper()
	m := regexp.MustCompile(`^go1\.(\d+)`).FindStringSubmatch(runtime.Version())
	if m == nil {
		t.Skipf("cannot read the Go release from %q", runtime.Version())
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestAGenericMethodOfGo127IsHitCalledAndGivesItsTypeArgumentACreatesEdge(t *testing.T) {
	if goMinor(t) < 27 {
		t.Skip("generic methods need go1.27")
	}
	dir := t.TempDir()
	for name, src := range genMethodFiles {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(filepath.Join(dir, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\nreplace go.otherlode.dev/go => " + repoRoot + "\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + genMethodMod, "OTHERLODE_EXCLUDE_PACKAGES=" + genMethodMod + "/dep"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	out := startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, _, _ := hitsAfterFirstComplete(got)
	obs := readWire(t, got)
	const file, class = genMethodMod + "/main.go", genMethodMod + ".S"
	for _, k := range []probeKey{{class, "M"}, {class, "M.func1"}, {genMethodMod + "/t.U", "Run"}} {
		if hits[k] == 0 {
			t.Errorf("%v has no hits", k)
		}
	}
	for _, caller := range []string{"main", "caller"} {
		var found bool
		for _, e := range obs.edges[probeKey{file, caller}] {
			found = found || (e.class == class && e.method == "M" && !e.virtual)
		}
		if !found {
			t.Errorf("%s sends no edge to S.M: %+v", caller, obs.edges[probeKey{file, caller}])
		}
	}
	if es, want := obs.edges[probeKey{file, "main"}], (sentEdge{genMethodMod + "/t.U", "Run", "func()", false, true}); !slices.Contains(es, want) {
		t.Errorf("main sends no %+v: %+v", want, es)
	}
	text := out.String()
	if g := gateLine(t, text); g != "pass" {
		t.Errorf("gate %q", g)
	}
	var compiler []string
	for _, line := range strings.Split(text, "\n") {
		if n, ok := strings.CutPrefix(line, "name: "); ok {
			compiler = append(compiler, n)
		}
	}
	t.Logf("compiler names %q; probe names M and M.func1 of class %s", compiler, class)
}
