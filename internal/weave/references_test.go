package weave

import (
	"go/importer"
	"go/token"
	"go/types"
	"reflect"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

func init() {
	depPackages["example.org/dep"] = "package dep\n\ntype T struct{ Field int }\n\nfunc (T) M() {}\n\nfunc F() {}\n\nfunc G[X any](x X) X { return x }\n\nconst C = 1\n\nvar V int\n\ntype Namer interface{ Name() string }\n\ntype Kind int\n"
	depPackages["example.org/zeta"] = "package zeta\n\nfunc Z() {}\n"
	depPackages["example.com/inscope"] = "package inscope\n\nfunc S() {}\n"
	depPackages["go.otherlode.dev/go/otherlode"] = "package otherlode\n\nfunc R() {}\n"
	depPackages["go.otherlode.dev/gopher"] = "package gopher\n\nfunc P() {}\n"
}

func testStd(p string) bool { return !strings.Contains(strings.SplitN(p, "/", 2)[0], ".") }

func refOptions(fset *token.FileSet) Options {
	imp := &fixtureImporter{fset: fset, std: importer.ForCompiler(fset, "gc", nil), made: map[string]*types.Package{}}
	return Options{
		Path: "example.com/m", Fset: fset, Importer: imp,
		InRules: func(p string) bool { return p == "example.com/inscope" },
		Std:     testStd,
	}
}

func weaveRefs(t *testing.T, srcs ...string) *manifest.Package {
	t.Helper()
	fset := token.NewFileSet()
	var in []Input
	for i, s := range srcs {
		in = append(in, Input{Name: "/src/m/" + string(rune('a'+i)) + ".go", Src: []byte(s)})
	}
	res, err := Weave(in, refOptions(fset))
	if err != nil {
		t.Fatal(err)
	}
	return res.Manifest
}

func probeRefs(t *testing.T, m *manifest.Package, method string) []string {
	t.Helper()
	for _, c := range m.Classes {
		for _, p := range c.Probes {
			if p.Method == method {
				return p.References
			}
		}
	}
	t.Fatalf("no probe %s", method)
	return nil
}

func classRefs(t *testing.T, m *manifest.Package, class string) []string {
	t.Helper()
	for _, c := range m.Classes {
		if c.Name == class {
			return c.References
		}
	}
	t.Fatalf("no class %s", class)
	return nil
}

const dep = "example.org/dep"

func TestAFunctionRecordsTheDependencyItUses(t *testing.T) {
	for name, body := range map[string]string{
		"call":           "dep.F()",
		"method":         "var t dep.T\n\tt.M()",
		"field":          "var t dep.T\n\t_ = t.Field",
		"composite":      "_ = dep.T{}",
		"conversion":     "_ = dep.Namer(nil)",
		"assertion":      "var x any\n\t_, _ = x.(dep.T)",
		"instantiation":  "_ = dep.G[int]",
		"constant":       "_ = dep.C",
		"variable":       "_ = dep.V",
		"method on type": "_ = dep.T.M",
	} {
		t.Run(name, func(t *testing.T) {
			m := weaveRefs(t, "package m\n\nimport \"example.org/dep\"\n\nfunc F() {\n\t"+body+"\n}\n")
			if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, []string{dep}) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestAFieldOfAForeignTypeIsAReferenceWithoutAQualifiedName(t *testing.T) {
	m := weaveRefs(t, "package m\n\nimport \"example.org/dep\"\n\nfunc mk() dep.T { return dep.T{} }\n\nfunc F() {\n\tx := mk()\n\t_ = x.Field\n\tx.M()\n}\n")
	if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, []string{dep}) {
		t.Fatalf("got %v", got)
	}
}

func TestASignatureRecordsWhatItNames(t *testing.T) {
	for name, tc := range map[string]struct{ src, method string }{
		"parameter":      {"func F(t dep.T) {}", "F"},
		"result":         {"func F() (r dep.T) { return }", "F"},
		"type parameter": {"func F[X dep.Namer]() {}", "F[...]"},
		"variadic":       {"func F(t ...dep.T) {}", "F"},
		"method":         {"type W struct{}\n\nfunc (W) F(t dep.T) {}", "F"},
		"generic method": {"type W[X any] struct{}\n\nfunc (W[X]) F(t dep.T) {}", "F"},
		"closure":        {"func F() { _ = func(t dep.T) {} }", "F.func1"},
	} {
		t.Run(name, func(t *testing.T) {
			m := weaveRefs(t, "package m\n\nimport \"example.org/dep\"\n\n"+tc.src+"\n")
			if got := probeRefs(t, m, tc.method); !reflect.DeepEqual(got, []string{dep}) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestCodeTheCompilerDropsStillReferences(t *testing.T) {
	for name, body := range map[string]string{
		"dead if":         "if false {\n\t\tdep.F()\n\t}",
		"dead else":       "if true {\n\t} else {\n\t\tdep.F()\n\t}",
		"constant switch": "switch 1 {\n\tcase 1:\n\tcase 2:\n\t\tdep.F()\n\t}",
		"after return":    "return\n\tdep.F()",
		"after panic":     "panic(\"x\")\n\tdep.F()",
		"dead for":        "for false {\n\t\tdep.F()\n\t}",
		"constant":        "const c = dep.C\n\t_ = c",
		"dead closure":    "if false {\n\t\tfunc() { dep.F() }()\n\t}",
		"short circuit":   "if false && dep.C > 0 {\n\t}",
	} {
		t.Run(name, func(t *testing.T) {
			m := weaveRefs(t, "package m\n\nimport \"example.org/dep\"\n\nfunc F() {\n\t"+body+"\n}\n")
			if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, []string{dep}) {
				t.Fatalf("got %v", got)
			}
			for _, c := range m.Classes {
				for _, p := range c.Probes {
					if p.Method != "F" {
						t.Fatalf("unexpected probe %s", p.Method)
					}
				}
			}
		})
	}
}

func TestAClosureKeepsItsOwnReferences(t *testing.T) {
	src := "package m\n\nimport (\n\t\"example.org/dep\"\n\t\"example.org/zeta\"\n)\n\nfunc F() {\n\tzeta.Z()\n\tfunc() {\n\t\tdep.F()\n\t\tfunc(t dep.T) {}(dep.T{})\n\t}()\n}\n"
	m := weaveRefs(t, src)
	for method, want := range map[string][]string{
		"F":         {"example.org/zeta"},
		"F.func1":   {dep},
		"F.func1.1": {dep},
	} {
		if got := probeRefs(t, m, method); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", method, got, want)
		}
	}
}

func TestARangeOverFuncBodyKeepsTheParentsReferences(t *testing.T) {
	src := "package m\n\nimport \"example.org/dep\"\n\nfunc seq(yield func(int) bool) {}\n\nfunc F() {\n\tfor range seq {\n\t\tdep.F()\n\t}\n}\n"
	m := weaveRefs(t, src)
	if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, []string{dep}) {
		t.Fatalf("got %v", got)
	}
}

func TestSomePackagesAreNeverReferences(t *testing.T) {
	src := `package m

import (
	"fmt"
	"net/http"

	"example.com/inscope"
	"go.otherlode.dev/go/otherlode"
	"go.otherlode.dev/gopher"
)

type L struct{ next *L }

func F() {
	fmt.Println(http.StatusOK, len("x"), nil)
	inscope.S()
	otherlode.R()
	var l L
	_ = l.next
	_ = F
}

func G() { gopher.P() }
`
	m := weaveRefs(t, src)
	if got := probeRefs(t, m, "F"); got != nil {
		t.Errorf("F: got %v", got)
	}
	if got := probeRefs(t, m, "G"); !reflect.DeepEqual(got, []string{"go.otherlode.dev/gopher"}) {
		t.Errorf("G: got %v", got)
	}
}

func TestReferencesAreSortedAndHaveNoDuplicates(t *testing.T) {
	src := "package m\n\nimport (\n\t\"example.org/zeta\"\n\t\"example.org/dep\"\n)\n\nfunc F(t dep.T) {\n\tzeta.Z()\n\tdep.F()\n\tzeta.Z()\n}\n"
	m := weaveRefs(t, src)
	want := []string{dep, "example.org/zeta"}
	if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestAFunctionWithoutAProbeRecordsOnTheFileClass(t *testing.T) {
	src := "package m\n\nimport (\n\t\"example.org/dep\"\n\t\"example.org/zeta\"\n)\n\nfunc _() { zeta.Z(); _ = func() { dep.F() } }\n\nfunc ext(dep.T)\n\nfunc F() {}\n"
	m := weaveRefs(t, src)
	if got := probeRefs(t, m, "F"); got != nil {
		t.Fatalf("F: got %v", got)
	}
	if got := classRefs(t, m, "example.com/m/a.go"); !reflect.DeepEqual(got, []string{dep, "example.org/zeta"}) {
		t.Fatalf("class: got %v", got)
	}
}

func TestAFileWithOnlyAFunctionWithoutAProbePutsItsReferencesInTheList(t *testing.T) {
	m := weaveRefs(t, "package m\n\nimport \"example.org/dep\"\n\nfunc _() { dep.F() }\n")
	want := []manifest.ClassReferences{{Class: "example.com/m/a.go", References: []string{dep}}}
	if !reflect.DeepEqual(m.FileReferences, want) {
		t.Fatalf("list: got %+v", m.FileReferences)
	}
}

func TestPackageLevelReferencesBelongToTheFileClass(t *testing.T) {
	for name, src := range map[string]string{
		"struct field":   "type S struct{ F dep.T }",
		"embedded":       "type S struct{ dep.T }",
		"type parameter": "type S[X dep.Namer] struct{}",
		"typed var":      "var v dep.T",
		"var value":      "var v = dep.F",
		"const type":     "const c dep.Kind = 1",
		"const value":    "const c = dep.C",
		"type alias":     "type A = dep.T",
		"grouped":        "var (\n\tv dep.T\n)",
		"var closure":    "var v = func() { _ = 1 }\n\nvar w dep.T",
		"blank import":   "",
	} {
		t.Run(name, func(t *testing.T) {
			imp := "import \"example.org/dep\"\n\n"
			if name == "blank import" {
				imp = "import _ \"example.org/dep\"\n\n"
			}
			m := weaveRefs(t, "package m\n\n"+imp+src+"\n\nfunc F() {}\n")
			if got := classRefs(t, m, "example.com/m/a.go"); !reflect.DeepEqual(got, []string{dep}) {
				t.Fatalf("class: got %v", got)
			}
			if got := probeRefs(t, m, "F"); got != nil {
				t.Fatalf("F: got %v", got)
			}
			if len(m.FileReferences) != 0 {
				t.Fatalf("list: %+v", m.FileReferences)
			}
		})
	}
}

func TestANamedOrDotImportIsNotAClassReferenceByItself(t *testing.T) {
	for imp, use := range map[string]string{"import d \"example.org/dep\"": "d.F()", "import . \"example.org/dep\"": "F()"} {
		m := weaveRefs(t, "package m\n\n"+imp+"\n\nfunc F2() { "+use+" }\n")
		if got := classRefs(t, m, "example.com/m/a.go"); got != nil {
			t.Errorf("%s: class got %v", imp, got)
		}
		if got := probeRefs(t, m, "F2"); !reflect.DeepEqual(got, []string{dep}) {
			t.Errorf("%s: function got %v", imp, got)
		}
	}
}

func TestAVarInitializerReferenceIsNotOnAFunction(t *testing.T) {
	src := "package m\n\nimport \"example.org/dep\"\n\nvar v = dep.G(1)\n\nfunc F() {}\n"
	m := weaveRefs(t, src)
	if got := classRefs(t, m, "example.com/m/a.go"); !reflect.DeepEqual(got, []string{dep}) {
		t.Fatalf("class: got %v", got)
	}
	for _, c := range m.Classes {
		for _, p := range c.Probes {
			if p.References != nil {
				t.Errorf("%s: %v", p.Method, p.References)
			}
		}
	}
}

func TestAClosureInAVarInitializerKeepsItsOwnReferences(t *testing.T) {
	src := "package m\n\nimport (\n\t\"example.org/dep\"\n\t\"example.org/zeta\"\n)\n\nvar v = func() { dep.F() }\n\nvar w = zeta.Z\n"
	m := weaveRefs(t, src)
	if got := probeRefs(t, m, "init.func1"); !reflect.DeepEqual(got, []string{dep}) {
		t.Errorf("closure: got %v", got)
	}
	if got := classRefs(t, m, "example.com/m/a.go"); !reflect.DeepEqual(got, []string{"example.org/zeta"}) {
		t.Errorf("class: got %v", got)
	}
}

func TestAFileWithOnlyMethodsPutsItsReferencesInTheList(t *testing.T) {
	a := "package m\n\nimport \"example.org/dep\"\n\ntype W struct{ t dep.T }\n\nfunc (W) M() {}\n"
	b := "package m\n\nimport \"example.org/zeta\"\n\nfunc F() { zeta.Z() }\n"
	c := "package m\n\nfunc G() {}\n"
	m := weaveRefs(t, a, b, c)
	want := []manifest.ClassReferences{{Class: "example.com/m/a.go", References: []string{dep}}}
	if !reflect.DeepEqual(m.FileReferences, want) {
		t.Fatalf("list: got %+v", m.FileReferences)
	}
	if got := classRefs(t, m, "example.com/m.W"); got != nil {
		t.Errorf("type class: %v", got)
	}
	if got := probeRefs(t, m, "F"); !reflect.DeepEqual(got, []string{"example.org/zeta"}) {
		t.Errorf("F: %v", got)
	}
}

func TestAFileWithNoPackageLevelReferenceAddsNoEntry(t *testing.T) {
	m := weaveRefs(t, "package m\n\ntype W struct{}\n\nfunc (W) M() {}\n")
	if m.FileReferences != nil {
		t.Fatalf("list: %+v", m.FileReferences)
	}
}

func TestReferencesComeFromTheOriginalSourceUnderCover(t *testing.T) {
	src := "package p\n\nimport \"example.org/dep\"\n\nvar v dep.T\n\nfunc F(x int) {\n\tif x > 1 {\n\t\tdep.F()\n\t}\n}\n"
	for _, mode := range []string{"set", "count", "atomic"} {
		t.Run(mode, func(t *testing.T) {
			path, covered := coverModeOf(t, src, mode)
			fset := token.NewFileSet()
			o := refOptions(fset)
			o.Path = "example.com/p"
			plain, err := Weave([]Input{{Name: path, Src: []byte(src)}}, o)
			if err != nil {
				t.Fatal(err)
			}
			fset = token.NewFileSet()
			o = refOptions(fset)
			o.Path = "example.com/p"
			res, err := Weave([]Input{{Name: path, Src: covered, Orig: []byte(src)}}, o)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.Manifest, plain.Manifest) {
				t.Fatalf("cover %+v, plain %+v", res.Manifest, plain.Manifest)
			}
			if got := probeRefs(t, plain.Manifest, "F"); !reflect.DeepEqual(got, []string{dep}) {
				t.Fatalf("F: %v", got)
			}
		})
	}
}

func TestCoverOutputWhoseReferencesDifferFromTheOriginalIsRefused(t *testing.T) {
	mk := func() *manifest.Package {
		return &manifest.Package{Classes: []manifest.Class{{Name: "c", References: []string{"a"}, Probes: []manifest.Probe{{Method: "m", References: []string{"a"}}}}}, FileReferences: []manifest.ClassReferences{{Class: "f", References: []string{"a"}}}}
	}
	if differs(mk(), mk()) != "" {
		t.Fatal("equal manifests differ")
	}
	for name, edit := range map[string]func(*manifest.Package){
		"probe":  func(p *manifest.Package) { p.Classes[0].Probes[0].References = []string{"b"} },
		"class":  func(p *manifest.Package) { p.Classes[0].References = nil },
		"list":   func(p *manifest.Package) { p.FileReferences[0].References = []string{"b"} },
		"absent": func(p *manifest.Package) { p.FileReferences = nil },
	} {
		b := mk()
		edit(b)
		if differs(mk(), b) == "" {
			t.Errorf("%s: a difference is not reported", name)
		}
	}
}
