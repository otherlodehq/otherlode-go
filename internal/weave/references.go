package weave

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

const runtimeModule = "go.otherlode.dev/go"

type refTarget struct {
	class, probe int
	node         ast.Node
}

func (w *weaver) track(fn *fnRec, node ast.Node) {
	ci := fn.class
	t := refTarget{ci, len(w.m.Classes[ci].Probes) - 1, node}
	w.targets = append(w.targets, t)
	if lit, ok := node.(*ast.FuncLit); ok {
		w.probed[lit] = true
		w.lits[lit] = t
	}
}

func (w *weaver) external(path string) bool {
	if path == w.o.Path || path == runtimeModule || strings.HasPrefix(path, runtimeModule+"/") {
		return false
	}
	v, ok := w.ext[path]
	if !ok {
		v = !(w.o.InRules != nil && w.o.InRules(path)) && !(w.o.Std != nil && w.o.Std(path))
		w.ext[path] = v
	}
	return v
}

func (w *weaver) collect(set map[string]bool, nodes ...ast.Node) {
	for _, root := range nodes {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return n == root || !w.probed[n]
			case *ast.Ident:
				obj := w.info.Uses[n]
				if obj == nil {
					return true
				}
				pkg := obj.Pkg()
				if pn, ok := obj.(*types.PkgName); ok {
					pkg = pn.Imported()
				}
				if pkg != nil && w.external(pkg.Path()) {
					set[pkg.Path()] = true
				}
			}
			return true
		})
	}
}

func sortedPaths(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(set))
}

func (w *weaver) references(names []string) {
	for _, t := range w.targets {
		set := map[string]bool{}
		switch n := t.node.(type) {
		case *ast.FuncDecl:
			w.collect(set, n.Type, n.Body)
			if n.Recv != nil {
				w.collect(set, n.Recv)
			}
		default:
			w.collect(set, n)
		}
		w.m.Classes[t.class].Probes[t.probe].References = sortedPaths(set)
	}
	var order []string
	sets := map[string]map[string]bool{}
	for i, f := range w.files {
		if w.skipped(i) {
			continue
		}
		class := w.o.Path + "/" + names[i]
		set := sets[class]
		if set == nil {
			set = map[string]bool{}
			sets[class] = set
			order = append(order, class)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fd.Name.Name == "_" || fd.Body == nil {
					w.collect(set, fd.Type)
					if fd.Body != nil {
						w.collect(set, fd.Body)
					}
				}
				continue
			}
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				if is, ok := spec.(*ast.ImportSpec); ok {
					if is.Name != nil && is.Name.Name == "_" {
						if p, err := strconv.Unquote(is.Path.Value); err == nil && w.external(p) {
							set[p] = true
						}
					}
					continue
				}
				w.collect(set, spec)
			}
		}
	}
	for _, class := range order {
		refs := sortedPaths(sets[class])
		if refs == nil {
			continue
		}
		if ci, ok := w.classes[class]; ok {
			w.m.Classes[ci].References = refs
			continue
		}
		w.m.FileReferences = append(w.m.FileReferences, manifest.ClassReferences{Class: class, References: refs})
	}
}
