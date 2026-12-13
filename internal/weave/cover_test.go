package weave

import (
	"go/importer"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const coverSrc = `package p

import "errors"

func g() error { return errors.New("x") }

func F(y bool, x int) error {
	err := g()
	if err != nil {
		return err
	}
	a := 1
	if y {
		x++
	} else if x > 2 {
		x--
	}
	switch x {
	case 1:
		x = 2
	}
	for i := 0; i < x; i++ {
		if i > a {
			return nil
		}
		x++
	}
	return nil
}
`

func coverOf(t *testing.T, src string) (path string, covered []byte) {
	t.Helper()
	return coverModeOf(t, src, "set")
}

func coverModeOf(t *testing.T, src, mode string) (path string, covered []byte) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "p.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := goCmd(t, dir, "tool", "cover", "-mode="+mode, "-var=GoCover", "-o", filepath.Join(dir, "out.go"), path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go tool cover: %v\n%s", err, out)
	}
	covered, err := os.ReadFile(filepath.Join(dir, "out.go"))
	if err != nil {
		t.Fatal(err)
	}
	return path, covered
}

func weaveWith(t *testing.T, in Input) (*Result, error) {
	t.Helper()
	fset := token.NewFileSet()
	return Weave([]Input{in}, Options{Path: "example.com/p", Fset: fset, Importer: importer.ForCompiler(fset, "gc", nil), Std: testStd})
}

func TestCoverOutputGetsTheManifestOfTheOriginal(t *testing.T) {
	path, covered := coverOf(t, coverSrc)
	plain, err := weaveWith(t, Input{Name: path, Src: []byte(coverSrc)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(coverSrc)})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Manifest, plain.Manifest) {
		t.Fatalf("manifests differ:\n cover %+v\n plain %+v", res.Manifest, plain.Manifest)
	}
	if string(res.Gen) != string(plain.Gen) {
		t.Fatalf("generated files differ")
	}
	if !strings.Contains(string(res.Files[0]), "GoCover.Count") || string(res.Files[0]) == string(plain.Files[0]) {
		t.Fatalf("the woven text is not the cover output:\n%s", res.Files[0])
	}
	sites := sitesOf(t, res.Manifest, "F")
	if r := byRole(t, sites[0], manifest.RoleFallThrough).Routine; r != manifest.RoutineErrorReturn {
		t.Errorf("routine %d", r)
	}
	for _, st := range sites {
		if st.Key == "" {
			t.Errorf("site at line %d has no key", st.Line)
		}
	}
}

func TestCoverOutputThatDisagreesWithTheOriginalIsRefused(t *testing.T) {
	path, covered := coverOf(t, coverSrc)
	other := strings.Replace(coverSrc, "\tswitch x {\n\tcase 1:\n\t\tx = 2\n\t}\n", "", 1)
	_, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(other)})
	if err == nil || !strings.Contains(err.Error(), "p.go") || !strings.Contains(err.Error(), "cover") {
		t.Fatalf("err = %v", err)
	}
}

func TestCoverOutputWhoseOriginalChangedAConditionOrLabelIsRefused(t *testing.T) {
	path, covered := coverOf(t, coverSrc)
	for name, other := range map[string]string{
		"label":     strings.Replace(coverSrc, "case 1:\n\t\tx = 2", "case 7:\n\t\tx = 2", 1),
		"condition": strings.Replace(coverSrc, "if y {", "if !y {", 1),
	} {
		if other == coverSrc {
			t.Fatalf("%s: the replacement did not apply", name)
		}
		if _, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(other)}); err == nil || !strings.Contains(err.Error(), "cover") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestCoverOutputGetsTheMarkOfTheOriginal(t *testing.T) {
	for _, mode := range []string{"set", "count", "atomic"} {
		t.Run(mode, func(t *testing.T) {
			path, covered := coverModeOf(t, genHeader+coverSrc, mode)
			plain, err := weaveWith(t, Input{Name: path, Src: []byte(genHeader + coverSrc)})
			if err != nil {
				t.Fatal(err)
			}
			res, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(genHeader + coverSrc)})
			if err != nil {
				t.Fatal(err)
			}
			yes, no := markedProbes(plain.Manifest)
			if len(yes) == 0 || len(no) != 0 {
				t.Fatalf("plain weave: marked %v, unmarked %v", yes, no)
			}
			if !reflect.DeepEqual(res.Manifest, plain.Manifest) {
				t.Fatalf("manifests differ:\n cover %+v\n plain %+v", res.Manifest, plain.Manifest)
			}
		})
	}
}

func TestCoverOutputWhoseMarkDiffersFromTheOriginalIsRefused(t *testing.T) {
	a := &manifest.Package{Classes: []manifest.Class{{Name: "c", Probes: []manifest.Probe{{Method: "F", Generated: true}}}}}
	b := &manifest.Package{Classes: []manifest.Class{{Name: "c", Probes: []manifest.Probe{{Method: "F"}}}}}
	if differs(a, b) == "" {
		t.Fatal("a differing mark is not reported")
	}
}

func TestCoverOutputOfAFileWithLineDirectivesGetsRawLines(t *testing.T) {
	path, covered := coverOf(t, yaccSrc)
	plain, err := weaveWith(t, Input{Name: path, Src: []byte(yaccSrc)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(yaccSrc)})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Manifest, plain.Manifest) {
		t.Fatalf("manifests differ:\n cover %+v\n plain %+v", res.Manifest, plain.Manifest)
	}
}

func TestCoverOutputGetsThePackagesOfTheOriginal(t *testing.T) {
	src := "package p\n\nimport \"context\"\n\nfunc F(ctx context.Context, x int) error {\n\tif x > 1 {\n\t\treturn nil\n\t}\n\treturn nil\n}\n"
	for _, mode := range []string{"set", "count", "atomic"} {
		t.Run(mode, func(t *testing.T) {
			path, covered := coverModeOf(t, src, mode)
			plain, err := weaveWith(t, Input{Name: path, Src: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			res, err := weaveWith(t, Input{Name: path, Src: covered, Orig: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			want := []manifest.GoPackage{{Path: "example.com/p", Name: "p"}, {Path: "context", Name: "context"}}
			if got := plain.Manifest.Classes[0].Packages; !reflect.DeepEqual(got, want) {
				t.Fatalf("plain weave: %+v", got)
			}
			if !reflect.DeepEqual(res.Manifest.Classes[0].Packages, plain.Manifest.Classes[0].Packages) {
				t.Fatalf("cover %+v, plain %+v", res.Manifest.Classes[0].Packages, plain.Manifest.Classes[0].Packages)
			}
		})
	}
}

func TestCoverOutputWhosePackagesDifferFromTheOriginalIsRefused(t *testing.T) {
	a := &manifest.Package{Classes: []manifest.Class{{Name: "c", Packages: []manifest.GoPackage{{Path: "a", Name: "a"}}}}}
	b := &manifest.Package{Classes: []manifest.Class{{Name: "c", Packages: []manifest.GoPackage{{Path: "a", Name: "b"}}}}}
	if differs(a, b) == "" {
		t.Fatal("a differing package name is not reported")
	}
	b.Classes[0].Packages = nil
	if differs(a, b) == "" {
		t.Fatal("a missing package is not reported")
	}
}
