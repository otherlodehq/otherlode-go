package weave

import (
	"go/importer"
	"go/token"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const entrySrc = `package p

import "fmt"

type T struct{}

func (T) Run(x int, v any, c chan int) int {
	if x > 1 {
		func() { fmt.Println("big") }()
	} else if x < 0 {
		return -1
	}
	for i := 0; i < x; i++ {
		defer func() { fmt.Println(i) }()
	}
	for range 3 {
		func() {}()
	}
	switch x {
	case 1:
		func() {}()
	default:
		func() {}()
	}
	switch v.(type) {
	case int:
		func() {}()
	}
	select {
	case <-c:
		func() {}()
	default:
	}
	for range func(yield func(int) bool) { yield(1) } {
		func() {}()
	}
	return x
}

func Dead() {
	if false {
		func() {}()
	}
	return
	func() {}()
}

func Other() { T{}.Run(1, nil, nil) }
`

func probeCount(p *manifest.Package) (probes, sites int) {
	for _, c := range p.Classes {
		for _, pr := range c.Probes {
			probes++
			sites += len(pr.Sites)
		}
	}
	return
}

func TestAnEntryFileGetsEntryProbesAndEdgesAndNoBranchSites(t *testing.T) {
	opts := Options{Path: "example.com/p", ScopedRanges: true}
	full := weaveOne(t, opts, Input{Name: "/p/p_test.go", Src: []byte(entrySrc)})
	entry := weaveOne(t, opts, Input{Name: "/p/p_test.go", Src: []byte(entrySrc), Entry: true})
	if _, sites := probeCount(full.Manifest); sites == 0 {
		t.Fatal("the fixture has no branch sites to leave out")
	}
	probes, sites := probeCount(entry.Manifest)
	if sites != 0 {
		t.Errorf("an entry file has %d branch sites", sites)
	}
	if want, _ := probeCount(full.Manifest); probes != want {
		t.Errorf("%d probes, want the %d a full weave has", probes, want)
	}
	if entry.Manifest.Counters != probes {
		t.Errorf("%d counters for %d probes", entry.Manifest.Counters, probes)
	}
	sameNames(t, entry.Manifest, names(full.Manifest))
	for ci, c := range full.Manifest.Classes {
		for pi, pr := range c.Probes {
			got := entry.Manifest.Classes[ci].Probes[pi]
			if got.Line != pr.Line || !slices.Equal(got.Edges, pr.Edges) || !slices.Equal(got.Converted, pr.Converted) {
				t.Errorf("%s %s: line %d edges %v, want line %d edges %v", c.Name, pr.Method, got.Line, got.Edges, pr.Line, pr.Edges)
			}
		}
	}
	if strings.Contains(string(entry.Files[0]), "else {") {
		t.Errorf("an entry file gained a branch counter:\n%s", entry.Files[0])
	}
}

func TestAnEntryFileKeepsTheNamesOfClosuresInsideBranches(t *testing.T) {
	src := `package p

func F(x int) {
	if x > 0 {
		func() {}()
	}
	for range 2 {
		func() {}()
	}
	switch x {
	case 1:
		func() {}()
	}
	func() {}()
}
`
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "/p/p_test.go", Src: []byte(src), Entry: true}).Manifest
	sameNames(t, m, []probeName{
		{"example.com/p/p_test.go", "F"},
		{"example.com/p/p_test.go", "F.func1"},
		{"example.com/p/p_test.go", "F.func2"},
		{"example.com/p/p_test.go", "F.func3"},
		{"example.com/p/p_test.go", "F.func4"},
	})
}

func TestASkippedFileIsTypeCheckedAndGetsNoProbeEditOrReference(t *testing.T) {
	prod := `package p

func Helper() int { return 1 }
`
	skipped := `package p

import "os"

var otherlode_x = os.Args

type T struct{}

func (T) Extra() int { return Helper() }

func init() { func() {}() }

var V = func() int { return 2 }
`
	user := `package p

func Use() int { return T{}.Extra() }
`
	res := weaveOne(t, Options{Path: "example.com/p"},
		Input{Name: "/p/p.go", Src: []byte(prod)},
		Input{Name: "/p/skip_test.go", Src: []byte(skipped), Skip: "reason given"},
		Input{Name: "/p/user_test.go", Src: []byte(user), Entry: true})
	if res.Files[1] != nil {
		t.Errorf("a skipped file has woven text:\n%s", res.Files[1])
	}
	sameNames(t, res.Manifest, []probeName{
		{"example.com/p/p.go", "Helper"},
		{"example.com/p/user_test.go", "Use"},
	})
	want := []manifest.Skipped{{Class: "example.com/p/skip_test.go", Reason: "reason given"}}
	if !slices.Equal(res.Manifest.Skipped, want) {
		t.Errorf("skipped %v, want %v", res.Manifest.Skipped, want)
	}
	for _, c := range res.Manifest.FileReferences {
		if c.Class == "example.com/p/skip_test.go" {
			t.Errorf("a skipped file has references %v", c)
		}
	}
	if len(res.Manifest.InitRefs) != 0 {
		t.Errorf("a skipped file has initialiser references %v", res.Manifest.InitRefs)
	}
}

func TestAReservedIdentifierInAFileWithoutASkipIsStillRefused(t *testing.T) {
	fset := token.NewFileSet()
	opts := Options{Path: "example.com/p", Fset: fset, Importer: importer.ForCompiler(fset, "gc", nil)}
	_, err := Weave([]Input{{Name: "/p/p.go", Src: []byte("package p\n\nvar otherlode_x int\n")}}, opts)
	if err == nil || !strings.Contains(err.Error(), "otherlode_x") {
		t.Fatalf("err %v", err)
	}
}

func TestReservedIdentifierNamesTheFirstUse(t *testing.T) {
	src := []byte("package p\n\n// otherlode_comment\nvar s = \"otherlode_string\"\n\nfunc F() { otherlode_c[0]++ }\n")
	if got := ReservedIdentifier("p_test.go", src); got != "otherlode_c" {
		t.Errorf("got %q", got)
	}
	if got := ReservedIdentifier("p_test.go", []byte("package p\n\n// otherlode_comment\n")); got != "" {
		t.Errorf("a comment named %q", got)
	}
	if got := ReservedIdentifier("p_test.go", []byte("package p\nfunc (")); got != "" {
		t.Errorf("a file that does not parse named %q", got)
	}
}
