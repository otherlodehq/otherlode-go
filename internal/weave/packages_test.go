package weave

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

var depPackages = map[string]string{
	"example.com/dep/v2":  "package dep\n\ntype T struct{}\n\ntype Namer interface{ Name() string }\n",
	"example.com/yaml.v3": "package yaml\n\ntype Node struct{}\n",
	"example.com/other":   "package other\n\ntype U struct{}\n",
}

type fixtureImporter struct {
	fset *token.FileSet
	std  types.Importer
	made map[string]*types.Package
}

func (f *fixtureImporter) Import(path string) (*types.Package, error) {
	src, ok := depPackages[path]
	if !ok {
		return f.std.Import(path)
	}
	if p := f.made[path]; p != nil {
		return p, nil
	}
	file, err := parser.ParseFile(f.fset, path+".go", src, 0)
	if err != nil {
		return nil, err
	}
	p, err := (&types.Config{}).Check(path, f.fset, []*ast.File{file}, nil)
	if err != nil {
		return nil, err
	}
	f.made[path] = p
	return p, nil
}

func weaveFixture(t *testing.T, src string) *manifest.Package {
	t.Helper()
	fset := token.NewFileSet()
	imp := &fixtureImporter{fset: fset, std: importer.ForCompiler(fset, "gc", nil), made: map[string]*types.Package{}}
	res, err := Weave([]Input{{Name: "/src/m/m.go", Src: []byte(src)}}, Options{Path: "example.com/m", Fset: fset, Importer: imp})
	if err != nil {
		t.Fatal(err)
	}
	return res.Manifest
}

func gp(path, name string) manifest.GoPackage { return manifest.GoPackage{Path: path, Name: name} }

func classPackages(t *testing.T, m *manifest.Package, class string) []manifest.GoPackage {
	t.Helper()
	for _, c := range m.Classes {
		if c.Name == class {
			return c.Packages
		}
	}
	t.Fatalf("no class %s", class)
	return nil
}

const packagesSrc = `package m

import (
	"context"
	"math/rand/v2"
	"net/http"
	"unsafe"

	"example.com/dep/v2"
	"example.com/other"
	"example.com/yaml.v3"
)

type A struct{}

func (A) Dep(d dep.T) {}
func (A) Yaml(n *yaml.Node, r *http.Request) error { return nil }
func (A) Ctx(ctx context.Context, rest ...other.U) {}
func Constrained[T dep.Namer](t T) {}

type B struct{}

func (B) Plain(a int, s string) (bool, error) { return false, nil }

type C struct{}

func (C) Run() {
	f := func(u other.U) {}
	_ = f
}

type D struct{}

func (D) Dup(a dep.T, b dep.T, c []dep.T) {}

type E struct{}

func (E) Rand(r *rand.Rand, p unsafe.Pointer) {}
`

func TestAClassListsItsOwnPackageThenTheOthersByPath(t *testing.T) {
	m := weaveFixture(t, packagesSrc)
	own := gp("example.com/m", "m")
	for class, want := range map[string][]manifest.GoPackage{
		"example.com/m.A":    {own, gp("context", "context"), gp("example.com/dep/v2", "dep"), gp("example.com/other", "other"), gp("example.com/yaml.v3", "yaml"), gp("net/http", "http")},
		"example.com/m.B":    {own},
		"example.com/m.C":    {own, gp("example.com/other", "other")},
		"example.com/m.D":    {own, gp("example.com/dep/v2", "dep")},
		"example.com/m.E":    {own, gp("math/rand/v2", "rand"), gp("unsafe", "unsafe")},
		"example.com/m/m.go": {own, gp("example.com/dep/v2", "dep")},
	} {
		if got := classPackages(t, m, class); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", class, got, want)
		}
	}
}

func TestDescriptorsStillQualifyByFullPath(t *testing.T) {
	m := weaveFixture(t, packagesSrc)
	for _, tc := range []struct{ class, method, want string }{
		{"example.com/m.A", "Yaml", "func(*example.com/yaml.v3.Node, *net/http.Request) error"},
		{"example.com/m.A", "Ctx", "func(context.Context, ...example.com/other.U)"},
		{"example.com/m/m.go", "Constrained[...]", "func[T example.com/dep/v2.Namer](T)"},
		{"example.com/m.E", "Rand", "func(*math/rand/v2.Rand, unsafe.Pointer)"},
	} {
		var got string
		for _, c := range m.Classes {
			if c.Name == tc.class {
				for _, p := range c.Probes {
					if p.Method == tc.method {
						got = p.Descriptor
					}
				}
			}
		}
		if got != tc.want {
			t.Errorf("%s.%s: descriptor %q, want %q", tc.class, tc.method, got, tc.want)
		}
	}
}
