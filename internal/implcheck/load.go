package implcheck

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Listed is one package of `go list -deps`.
type Listed struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	CgoFiles   []string
	SFiles     []string
	Export     string
	Standard   bool
	ImportMap  map[string]string
}

// Source is one package type-checked from source.
type Source struct {
	Pkg  *types.Package
	Info *types.Info
}

// Program is a dependency graph type-checked from source in one universe.
type Program struct {
	Listed    []Listed
	Source    map[string]*Source
	GoVersion string
	Errors    int
}

// ToolchainVersion is the language version of the running toolchain, such as
// "go1.27".
func ToolchainVersion() string {
	f := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), ".")
	return "go" + f[0] + "." + f[1]
}

// Load lists the patterns' dependencies in dir, with cgo off, and
// type-checks each from source. A package for which bodies is true has its
// function bodies checked, so that Info records the instances its code
// writes. With export set, go list also builds export data.
func Load(dir string, env []string, export bool, bodies func(listed map[string]Listed) func(path string) bool, patterns ...string) (*Program, func(string) bool, error) {
	fields := "ImportPath,Dir,GoFiles,CgoFiles,SFiles,Standard,ImportMap"
	args := []string{"list", "-deps", "-json=" + fields}
	if export {
		args = []string{"list", "-export", "-deps", "-json=" + fields + ",Export"}
	}
	cmd := exec.Command("go", append(args, patterns...)...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), append([]string{"CGO_ENABLED=0"}, env...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("go list: %w", err)
	}
	p := &Program{Source: map[string]*Source{}, GoVersion: ToolchainVersion()}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	byPath := map[string]Listed{}
	for {
		var lp Listed
		if err := dec.Decode(&lp); err == io.EOF {
			break
		} else if err != nil {
			return nil, nil, err
		}
		p.Listed = append(p.Listed, lp)
		byPath[lp.ImportPath] = lp
	}
	check := bodies(byPath)
	fset := token.NewFileSet()
	for _, lp := range p.Listed {
		if lp.ImportPath == "unsafe" {
			p.Source["unsafe"] = &Source{Pkg: types.Unsafe}
			continue
		}
		var files []*ast.File
		for _, f := range lp.GoFiles {
			af, err := parser.ParseFile(fset, lp.Dir+"/"+f, nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, nil, err
			}
			files = append(files, af)
		}
		info := &types.Info{Instances: map[*ast.Ident]types.Instance{}}
		lp := lp
		conf := types.Config{
			GoVersion:        p.GoVersion,
			IgnoreFuncBodies: !(check(lp.ImportPath) && len(lp.CgoFiles) == 0),
			Error:            func(error) { p.Errors++ },
			Importer: importerFunc(func(path string) (*types.Package, error) {
				if m, ok := lp.ImportMap[path]; ok {
					path = m
				}
				if sp, ok := p.Source[path]; ok {
					return sp.Pkg, nil
				}
				return nil, fmt.Errorf("package %q is not in the dependency graph", path)
			}),
		}
		pkg, _ := conf.Check(lp.ImportPath, fset, files, info)
		p.Source[lp.ImportPath] = &Source{Pkg: pkg, Info: info}
	}
	return p, check, nil
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }
