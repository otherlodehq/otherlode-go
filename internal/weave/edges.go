package weave

import (
	"go/ast"
	"go/types"

	"go.otherlode.dev/go/internal/manifest"
)

func (w *weaver) edges() {
	for _, t := range w.targets {
		var body *ast.BlockStmt
		switch n := t.node.(type) {
		case *ast.FuncDecl:
			body = n.Body
		case *ast.FuncLit:
			body = n.Body
		}
		w.m.Classes[t.class].Probes[t.probe].Edges = w.edgesIn(body)
	}
}

func (w *weaver) edgesIn(body *ast.BlockStmt) []manifest.Edge {
	var out []manifest.Edge
	seen := map[manifest.Edge]bool{}
	called := map[ast.Node]bool{}
	selector := map[*ast.Ident]bool{}
	add := func(e manifest.Edge, ok bool) {
		if ok && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	kind := func(n ast.Node) manifest.EdgeKind {
		if called[n] {
			return manifest.EdgeCall
		}
		return manifest.EdgeCreates
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit, *ast.CallExpr, *ast.SelectorExpr, *ast.Ident:
			if !w.live[n] {
				return false
			}
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			if t, ok := w.lits[n]; ok {
				c := &w.m.Classes[t.class]
				p := c.Probes[t.probe]
				add(manifest.Edge{Kind: manifest.EdgeCreates, Form: manifest.FormMethod, Arity: len(p.ParamNames), Owner: c.Name, Name: p.Method, Descriptor: p.Descriptor}, true)
				return false
			}
		case *ast.CallExpr:
			fun := ast.Unparen(n.Fun)
			switch x := fun.(type) {
			case *ast.IndexExpr:
				fun = ast.Unparen(x.X)
			case *ast.IndexListExpr:
				fun = ast.Unparen(x.X)
			}
			called[fun] = true
		case *ast.SelectorExpr:
			selector[n.Sel] = true
			if sel := w.info.Selections[n]; sel != nil {
				if f, ok := sel.Obj().(*types.Func); ok {
					add(w.callee(f, kind(n)))
				}
			} else if x, ok := ast.Unparen(n.X).(*ast.Ident); ok {
				if _, ok := w.info.Uses[x].(*types.PkgName); ok {
					if f, ok := w.info.Uses[n.Sel].(*types.Func); ok {
						add(w.callee(f, kind(n)))
					}
				}
			}
		case *ast.Ident:
			if f, ok := w.info.Uses[n].(*types.Func); ok && !selector[n] {
				add(w.callee(f, kind(n)))
			}
		}
		return true
	})
	return out
}

func (w *weaver) callee(f *types.Func, kind manifest.EdgeKind) (manifest.Edge, bool) {
	f = f.Origin()
	pkg := f.Pkg()
	if pkg == nil || (pkg.Path() != w.o.Path && !(w.o.InRules != nil && w.o.InRules(pkg.Path()))) {
		return manifest.Edge{}, false
	}
	sig := f.Type().(*types.Signature)
	e := manifest.Edge{
		Kind:       kind,
		Name:       f.Name(),
		Arity:      sig.Params().Len(),
		Generic:    sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0,
		Descriptor: descriptor(sig, map[string]string{}),
	}
	recv := sig.Recv()
	if recv == nil {
		e.Form, e.Owner = manifest.FormFunction, pkg.Path()
		if sig.TypeParams().Len() > 0 {
			e.Name += "[...]"
		}
		return e, true
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	switch t := t.(type) {
	case *types.Named:
		e.Owner = pkg.Path() + "." + t.Obj().Name()
		e.Form = manifest.FormMethod
		e.Generic = e.Generic || t.TypeParams().Len() > 0
		if _, ok := t.Underlying().(*types.Interface); ok {
			e.Form = manifest.FormInterface
			if t.Obj().Parent() != pkg.Scope() || t.TypeParams().Len() > 0 {
				e.Form = manifest.FormUnnamed
			}
		}
	case *types.Interface:
		e.Form = manifest.FormUnnamed
		e.Owner = types.TypeString(t, func(p *types.Package) string { return p.Path() })
	default:
		e.Form = manifest.FormUnnamed
		e.Owner = types.TypeString(t, func(p *types.Package) string { return p.Path() })
	}
	return e, true
}
