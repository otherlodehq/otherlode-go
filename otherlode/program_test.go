package otherlode

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/weave"
)

type listedPackage struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	CgoFiles   []string
	Export     string
	Standard   bool
	ImportMap  map[string]string
	Module     *struct{ GoVersion string }
}

type sourcePackage struct {
	pkg  *types.Package
	info *types.Info
}

type program struct {
	listed []listedPackage
	source map[string]*sourcePackage
	woven  []*manifest.Package
	rules  func(string) bool
	goVer  string
}

func toolchainVersion() string {
	f := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), ".")
	return "go" + f[0] + "." + f[1]
}

// loadProgram type-checks every package of the patterns' dependency graph from
// source, in one universe, and weaves the packages that rules selects.
func loadProgram(t *testing.T, dir string, env []string, rules func(listed map[string]listedPackage) func(string) bool, patterns ...string) *program {
	t.Helper()
	args := append([]string{"list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,CgoFiles,Export,Standard,ImportMap,Module"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), append([]string{"CGO_ENABLED=0"}, env...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	p := &program{source: map[string]*sourcePackage{}, goVer: toolchainVersion()}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	byPath := map[string]listedPackage{}
	for {
		var lp listedPackage
		if err := dec.Decode(&lp); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		p.listed = append(p.listed, lp)
		byPath[lp.ImportPath] = lp
	}
	p.rules = rules(byPath)

	fset := token.NewFileSet()
	typeErrors := 0
	for _, lp := range p.listed {
		if lp.ImportPath == "unsafe" {
			p.source["unsafe"] = &sourcePackage{pkg: types.Unsafe}
			continue
		}
		var files []*ast.File
		for _, f := range lp.GoFiles {
			af, err := parser.ParseFile(fset, lp.Dir+"/"+f, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, af)
		}
		woven := p.rules(lp.ImportPath) && len(lp.CgoFiles) == 0
		info := &types.Info{Instances: map[*ast.Ident]types.Instance{}}
		lp := lp
		conf := types.Config{
			GoVersion:        p.goVer,
			IgnoreFuncBodies: !woven,
			Error:            func(error) { typeErrors++ },
			Importer: importerFunc(func(path string) (*types.Package, error) {
				if m, ok := lp.ImportMap[path]; ok {
					path = m
				}
				if sp, ok := p.source[path]; ok {
					return sp.pkg, nil
				}
				return nil, fmt.Errorf("package %q is not in the dependency graph", path)
			}),
		}
		pkg, _ := conf.Check(lp.ImportPath, fset, files, info)
		p.source[lp.ImportPath] = &sourcePackage{pkg: pkg, info: info}
	}
	t.Logf("%d packages type-checked from source with %d errors", len(p.listed), typeErrors)

	export := map[string]string{}
	std := map[string]bool{}
	for _, lp := range p.listed {
		export[lp.ImportPath], std[lp.ImportPath] = lp.Export, lp.Standard
	}
	failed, cgo := 0, 0
	for _, lp := range p.listed {
		if !p.rules(lp.ImportPath) || len(lp.GoFiles) == 0 {
			continue
		}
		if len(lp.CgoFiles) > 0 {
			cgo++
			continue
		}
		var in []weave.Input
		for _, f := range lp.GoFiles {
			src, err := os.ReadFile(lp.Dir + "/" + f)
			if err != nil {
				t.Fatal(err)
			}
			in = append(in, weave.Input{Name: lp.Dir + "/" + f, Src: src})
		}
		wfset := token.NewFileSet()
		lp := lp
		imp := importer.ForCompiler(wfset, "gc", func(path string) (io.ReadCloser, error) {
			if m, ok := lp.ImportMap[path]; ok {
				path = m
			}
			f, ok := export[path]
			if !ok || f == "" {
				return nil, fmt.Errorf("no export data for %q", path)
			}
			return os.Open(f)
		})
		res, err := weave.Weave(in, weave.Options{Path: lp.ImportPath, ScopedRanges: p.goVer >= "go1.27", GoVersion: p.goVer, Fset: wfset, Importer: imp,
			InRules: p.rules, Std: func(s string) bool { return std[s] }})
		if err != nil {
			failed++
			t.Logf("weave %s: %v", lp.ImportPath, err)
			continue
		}
		p.woven = append(p.woven, res.Manifest)
	}
	t.Logf("%d packages woven, %d failed, %d cgo skipped", len(p.woven), failed, cgo)
	return p
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

func (p *program) table() *linkedTable {
	tbl := &linkedTable{format: tableFormat}
	for _, m := range p.woven {
		s := manifest.Encode(m)
		tbl.entries = append(tbl.entries, tableEntry{path: m.Path, counters: unsafe.Pointer(&make([]uint64, m.Counters+1)[0]), manifest: &s})
	}
	return tbl
}

func (p *program) newRun(warn func(string)) (*run, *fakeSink) {
	sink := &fakeSink{}
	return newRun(p.table(), resource{serviceName: "m", runID: "r"}, sink.send, func() int64 { return 1 }, warn, nil), sink
}

func stdRules(listed map[string]listedPackage) func(string) bool {
	return func(path string) bool {
		lp, ok := listed[path]
		return ok && lp.Standard && !strings.HasPrefix(path, "internal/") && !strings.Contains(path, "/internal/") && path != "runtime" && !strings.HasPrefix(path, "runtime/") && path != "unsafe" && path != "C"
	}
}

func moduleRules(prefix string) func(map[string]listedPackage) func(string) bool {
	return func(map[string]listedPackage) func(string) bool {
		return func(path string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") }
	}
}
