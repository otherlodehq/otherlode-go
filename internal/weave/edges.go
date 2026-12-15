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
		p.Edges, p.Converted = w.edgesIn(body, sig, nil, nil)
	}
}

func (w *weaver) edgesIn(body ast.Node, sig *types.Signature, pre func(*converter), skip func(*types.Func, *types.Selection) bool) ([]manifest.Edge, []manifest.Converted) {
	conv := &converter{w: w, sig: sig, seen: map[manifest.Converted]bool{}}
	if pre != nil {
		pre(conv)
	}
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
				if f, ok := sel.Obj().(*types.Func); ok && (skip == nil || !skip(f, sel)) {
					add(w.callee(f, kind(n), sel))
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

func (w *weaver) callee(f *types.Func, kind manifest.EdgeKind, sel *types.Selection) (manifest.Edge, bool) {
	inst := f
	f = f.Origin()
	pkg := f.Pkg()
	if pkg == nil || !w.inScope(pkg.Path()) {
		return w.abstractEdge(inst, kind, sel)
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

// through returns the type a selection's method is reached through: the
// last embedded field on its path, or the operand when there is none.
func through(sel *types.Selection) types.Type {
	t := sel.Recv()
	idx := sel.Index()
	for _, i := range idx[:len(idx)-1] {
		t = types.Unalias(t)
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			return t
		}
		t = st.Field(i).Type()
	}
	return t
}

// abstractEdge gives the edge for a call of an abstract method whose
// declaring interface is outside the include rules. It is an interface edge
// when the interface the call goes through is a listable named one in scope,
// and an unnamed edge otherwise.
func (w *weaver) abstractEdge(f *types.Func, kind manifest.EdgeKind, sel *types.Selection) (manifest.Edge, bool) {
	if sel == nil || !isInterfaceMethod(f) {
		return manifest.Edge{}, false
	}
	sig := f.Type().(*types.Signature)
	via := types.Unalias(through(sel))
	if tp, ok := via.(*types.TypeParam); ok {
		via = types.Unalias(tp.Constraint())
	}
	if n, ok := via.(*types.Named); ok && n.TypeParams().Len() == 0 && n.TypeArgs().Len() == 0 {
		obj := n.Obj()
		if u, ok := n.Underlying().(*types.Interface); ok && u.IsMethodSet() && obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() && w.inScope(obj.Pkg().Path()) {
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
	}
	return manifest.Edge{
		Kind: kind, Form: manifest.FormUnnamed, Name: f.Name(), Arity: sig.Params().Len(),
		Owner:      types.TypeString(via, func(p *types.Package) string { return p.Path() }),
		Descriptor: descriptor(sig, map[string]string{}),
		Sig:        canonSig(f.Name(), f.Pkg(), sig),
	}, true
}

func (w *weaver) foreignInterface(f *types.Func, sel *types.Selection) bool {
	if sel == nil || !isInterfaceMethod(f) {
		return false
	}
	via := types.Unalias(through(sel))
	if tp, ok := via.(*types.TypeParam); ok {
		via = types.Unalias(tp.Constraint())
	}
	n, ok := via.(*types.Named)
	return ok && (n.Obj().Pkg() == nil || !w.inScope(n.Obj().Pkg().Path()))
}
