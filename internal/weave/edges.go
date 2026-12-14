package weave

import (
	"go/ast"
	"go/types"

	"go.otherlode.dev/go/internal/manifest"
)

func (w *weaver) edges() {
	for _, t := range w.targets {
		var body *ast.BlockStmt
		var sig *types.Signature
		switch n := t.node.(type) {
		case *ast.FuncDecl:
			body = n.Body
			sig, _ = w.info.Defs[n.Name].Type().(*types.Signature)
		case *ast.FuncLit:
			body = n.Body
			sig, _ = w.info.Types[n].Type.(*types.Signature)
		}
		p := &w.m.Classes[t.class].Probes[t.probe]
		p.Edges, p.Converted = w.edgesIn(body, sig)
	}
}

func (w *weaver) edgesIn(body *ast.BlockStmt, sig *types.Signature) ([]manifest.Edge, []manifest.Converted) {
	conv := &converter{w: w, sig: sig, seen: map[manifest.Converted]bool{}}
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
		case *ast.FuncLit, *ast.CallExpr, *ast.SelectorExpr, *ast.Ident, *ast.AssignStmt, *ast.ReturnStmt, *ast.CompositeLit, *ast.SendStmt, *ast.BinaryExpr, *ast.SwitchStmt, *ast.IndexExpr, *ast.RangeStmt, *ast.ValueSpec:
			if !w.live[n] {
				return false
			}
		}
		conv.node(n)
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
					add(w.callee(f, kind(n), sel.Recv()))
				}
			} else if x, ok := ast.Unparen(n.X).(*ast.Ident); ok {
				if _, ok := w.info.Uses[x].(*types.PkgName); ok {
					if f, ok := w.info.Uses[n.Sel].(*types.Func); ok {
						add(w.callee(f, kind(n), nil))
					}
				}
			}
		case *ast.Ident:
			if f, ok := w.info.Uses[n].(*types.Func); ok && !selector[n] {
				add(w.callee(f, kind(n), nil))
			}
		}
		return true
	})
	return out, conv.out
}

func (w *weaver) callee(f *types.Func, kind manifest.EdgeKind, static types.Type) (manifest.Edge, bool) {
	inst := f
	f = f.Origin()
	pkg := f.Pkg()
	if pkg == nil || !w.inScope(pkg.Path()) {
		if e, ok := w.staticInterfaceEdge(inst, kind, static); ok {
			return e, true
		}
		return w.typeParamEdge(inst, kind, static)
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
		if u, ok := t.Underlying().(*types.Interface); ok {
			e.Form = manifest.FormInterface
			if t.Obj().Parent() != pkg.Scope() || t.TypeParams().Len() > 0 || !u.IsMethodSet() {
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
	if e.Form == manifest.FormUnnamed {
		e.Sig = canonSig(f.Name(), pkg, sig)
	}
	return e, true
}

func isInterfaceMethod(f *types.Func) bool {
	sig := f.Type().(*types.Signature)
	if sig.Recv() == nil {
		return false
	}
	_, ok := sig.Recv().Type().Underlying().(*types.Interface)
	return ok
}

// typeParamEdge gives an unnamed edge for a method called on a value of
// type-parameter type, whatever its constraint.
func (w *weaver) typeParamEdge(f *types.Func, kind manifest.EdgeKind, static types.Type) (manifest.Edge, bool) {
	if static == nil || !isInterfaceMethod(f) {
		return manifest.Edge{}, false
	}
	tp, ok := types.Unalias(static).(*types.TypeParam)
	if !ok {
		return manifest.Edge{}, false
	}
	sig := f.Type().(*types.Signature)
	return manifest.Edge{
		Kind: kind, Form: manifest.FormUnnamed, Name: f.Name(), Arity: sig.Params().Len(),
		Owner:      types.TypeString(tp.Constraint(), func(p *types.Package) string { return p.Path() }),
		Descriptor: descriptor(sig, map[string]string{}),
		Sig:        canonSig(f.Name(), f.Pkg(), sig),
	}, true
}

func (w *weaver) staticInterfaceEdge(f *types.Func, kind manifest.EdgeKind, static types.Type) (manifest.Edge, bool) {
	sig := f.Type().(*types.Signature)
	if static == nil || !isInterfaceMethod(f) {
		return manifest.Edge{}, false
	}
	if tp, ok := types.Unalias(static).(*types.TypeParam); ok {
		static = tp.Constraint()
	}
	static = types.Unalias(static)
	if p, ok := static.(*types.Pointer); ok {
		static = types.Unalias(p.Elem())
	}
	n, ok := static.(*types.Named)
	if !ok || n.TypeParams().Len() > 0 || n.TypeArgs().Len() > 0 {
		return manifest.Edge{}, false
	}
	obj := n.Obj()
	u, ok := n.Underlying().(*types.Interface)
	if !ok || !u.IsMethodSet() || obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() || !w.inScope(obj.Pkg().Path()) {
		return manifest.Edge{}, false
	}
	for i := 0; i < u.NumMethods(); i++ {
		if m := u.Method(i); m.Name() == f.Name() && (m.Exported() || m.Pkg() == f.Pkg()) {
			sig = m.Type().(*types.Signature)
			break
		}
	}
	return manifest.Edge{
		Kind: kind, Form: manifest.FormInterface, Name: f.Name(), Arity: sig.Params().Len(),
		Owner: w.className(obj), Descriptor: descriptor(sig, map[string]string{}),
	}, true
}
