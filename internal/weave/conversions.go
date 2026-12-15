package weave

import (
	"go/ast"
	"go/token"
	"go/types"

	"go.otherlode.dev/go/internal/manifest"
)

type converter struct {
	w    *weaver
	sig  *types.Signature
	seen map[manifest.Converted]bool
	out  []manifest.Converted
}

func isInterface(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if _, ok := t.(*types.TypeParam); ok {
		return false
	}
	_, ok := t.Underlying().(*types.Interface)
	return ok
}

func (c *converter) add(t types.Type, via string) {
	classes, params := c.w.reachOf(t)
	if params {
		c.w.m.ConvertsTypeParams = true
	}
	for _, class := range classes {
		k := manifest.Converted{Type: class, Via: via}
		if !c.seen[k] {
			c.seen[k] = true
			c.out = append(c.out, k)
		}
	}
}

func (c *converter) held(t types.Type) {
	for _, arg := range c.w.heldArgs(t) {
		if arg.via == c.w.o.Path {
			flag := c.w.m.ConvertsTypeParams
			c.add(arg.t, arg.via)
			c.w.m.ConvertsTypeParams = flag
			continue
		}
		c.add(arg.t, arg.via)
	}
}

func (c *converter) from(src, target types.Type) {
	if src == nil || !isInterface(target) {
		return
	}
	if _, ok := types.Unalias(src).(*types.TypeParam); ok {
		c.w.m.ConvertsTypeParams = true
		return
	}
	if isInterface(src) {
		return
	}
	if _, ok := types.Unalias(src).(*types.Basic); ok {
		return
	}
	c.add(src, "")
}

func (c *converter) to(e ast.Expr, target types.Type) {
	if e == nil || !isInterface(target) {
		return
	}
	c.from(c.w.info.TypeOf(e), target)
}

func (c *converter) tuple(e ast.Expr, targets func(i int) types.Type) bool {
	tup, ok := c.w.info.TypeOf(e).(*types.Tuple)
	if !ok {
		return false
	}
	for i := 0; i < tup.Len(); i++ {
		c.from(tup.At(i).Type(), targets(i))
	}
	return true
}

func (c *converter) node(n ast.Node) {
	info := c.w.info
	switch n := n.(type) {
	case *ast.Ident:
		if inst, ok := info.Instances[n]; ok {
			via := ""
			if obj := info.Uses[n]; obj != nil && obj.Pkg() != nil && c.w.inScope(obj.Pkg().Path()) {
				via = obj.Pkg().Path()
			}
			for i := 0; i < inst.TypeArgs.Len(); i++ {
				c.add(inst.TypeArgs.At(i), via)
			}
		}
	case *ast.SelectorExpr:
		if sel := info.Selections[n]; sel != nil {
			c.held(sel.Recv())
			if _, ok := types.Unalias(sel.Recv()).(*types.TypeParam); ok {
				c.w.m.ConvertsTypeParams = true
			}
		}
	case *ast.AssignStmt:
		if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
			return
		}
		switch {
		case len(n.Lhs) == len(n.Rhs):
			for i, r := range n.Rhs {
				c.to(r, info.TypeOf(n.Lhs[i]))
			}
		case len(n.Rhs) == 1:
			c.tuple(n.Rhs[0], func(i int) types.Type {
				if i < len(n.Lhs) {
					return info.TypeOf(n.Lhs[i])
				}
				return nil
			})
		}
	case *ast.ValueSpec:
		if n.Type == nil {
			return
		}
		target := info.TypeOf(n.Type)
		switch {
		case len(n.Values) == len(n.Names):
			for _, v := range n.Values {
				c.to(v, target)
			}
		case len(n.Values) == 1:
			c.tuple(n.Values[0], func(int) types.Type { return target })
		}
	case *ast.ReturnStmt:
		if c.sig == nil {
			return
		}
		res := c.sig.Results()
		switch {
		case len(n.Results) == res.Len():
			for i, r := range n.Results {
				c.to(r, res.At(i).Type())
			}
		case len(n.Results) == 1:
			c.tuple(n.Results[0], func(i int) types.Type {
				if i < res.Len() {
					return res.At(i).Type()
				}
				return nil
			})
		}
	case *ast.CallExpr:
		c.call(n)
	case *ast.CompositeLit:
		c.literal(n)
	case *ast.SendStmt:
		if ch, ok := typeUnder(info.TypeOf(n.Chan)).(*types.Chan); ok {
			c.to(n.Value, ch.Elem())
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			c.compare(n.X, n.Y)
		}
	case *ast.SwitchStmt:
		if n.Tag == nil {
			return
		}
		for _, st := range n.Body.List {
			if cl, ok := st.(*ast.CaseClause); ok {
				for _, e := range cl.List {
					c.compare(n.Tag, e)
				}
			}
		}
	case *ast.IndexExpr:
		if m, ok := typeUnder(info.TypeOf(n.X)).(*types.Map); ok {
			c.to(n.Index, m.Key())
		}
	case *ast.RangeStmt:
		if n.Tok == token.ASSIGN {
			c.rangeAssign(n)
		}
	}
}

func typeUnder(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	if tp, ok := types.Unalias(t).(*types.TypeParam); ok {
		return tp.Underlying()
	}
	return t.Underlying()
}

func (c *converter) compare(x, y ast.Expr) {
	xt, yt := c.w.info.TypeOf(x), c.w.info.TypeOf(y)
	switch {
	case isInterface(xt) && !isInterface(yt):
		c.from(yt, xt)
	case isInterface(yt) && !isInterface(xt):
		c.from(xt, yt)
	}
}

func (c *converter) call(n *ast.CallExpr) {
	info := c.w.info
	tv := info.Types[n.Fun]
	switch {
	case tv.IsType():
		if len(n.Args) == 1 {
			c.to(n.Args[0], tv.Type)
		}
		return
	case tv.IsBuiltin():
		c.builtin(n)
		return
	}
	sig, ok := typeUnder(tv.Type).(*types.Signature)
	if !ok {
		return
	}
	params := sig.Params()
	target := func(i int) types.Type {
		if sig.Variadic() && i >= params.Len()-1 {
			last := params.At(params.Len() - 1).Type()
			if s, ok := last.(*types.Slice); ok && !n.Ellipsis.IsValid() {
				return s.Elem()
			}
			return last
		}
		if i < params.Len() {
			return params.At(i).Type()
		}
		return nil
	}
	if len(n.Args) == 1 && c.tuple(n.Args[0], target) {
		return
	}
	for i, a := range n.Args {
		c.to(a, target(i))
	}
}

func (c *converter) builtin(n *ast.CallExpr) {
	id, ok := ast.Unparen(n.Fun).(*ast.Ident)
	if !ok {
		return
	}
	b, ok := c.w.info.Uses[id].(*types.Builtin)
	if !ok {
		return
	}
	switch b.Name() {
	case "append":
		if len(n.Args) < 2 || n.Ellipsis.IsValid() {
			return
		}
		if s, ok := typeUnder(c.w.info.TypeOf(n.Args[0])).(*types.Slice); ok {
			for _, a := range n.Args[1:] {
				c.to(a, s.Elem())
			}
		}
	case "panic":
		if len(n.Args) == 1 {
			c.to(n.Args[0], types.Universe.Lookup("any").Type())
		}
	case "delete":
		if len(n.Args) == 2 {
			if m, ok := typeUnder(c.w.info.TypeOf(n.Args[0])).(*types.Map); ok {
				c.to(n.Args[1], m.Key())
			}
		}
	}
}

func (c *converter) literal(n *ast.CompositeLit) {
	t := typeUnder(c.w.info.TypeOf(n))
	if p, ok := t.(*types.Pointer); ok {
		t = typeUnder(p.Elem())
	}
	switch u := t.(type) {
	case *types.Struct:
		for i, el := range n.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok {
					for j := 0; j < u.NumFields(); j++ {
						if u.Field(j).Name() == id.Name {
							c.to(kv.Value, u.Field(j).Type())
						}
					}
				}
			} else if i < u.NumFields() {
				c.to(el, u.Field(i).Type())
			}
		}
	case *types.Array:
		c.elements(n, nil, u.Elem())
	case *types.Slice:
		c.elements(n, nil, u.Elem())
	case *types.Map:
		c.elements(n, u.Key(), u.Elem())
	}
}

func (c *converter) elements(n *ast.CompositeLit, key, elem types.Type) {
	for _, el := range n.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if key != nil {
				c.to(kv.Key, key)
			}
			c.to(kv.Value, elem)
			continue
		}
		c.to(el, elem)
	}
}

func (c *converter) rangeAssign(n *ast.RangeStmt) {
	var key, value types.Type
	switch u := typeUnder(c.w.info.TypeOf(n.X)).(type) {
	case *types.Slice:
		key, value = types.Typ[types.Int], u.Elem()
	case *types.Array:
		key, value = types.Typ[types.Int], u.Elem()
	case *types.Pointer:
		if a, ok := typeUnder(u.Elem()).(*types.Array); ok {
			key, value = types.Typ[types.Int], a.Elem()
		}
	case *types.Map:
		key, value = u.Key(), u.Elem()
	case *types.Chan:
		key = u.Elem()
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			key, value = types.Typ[types.Int], types.Typ[types.Int32]
		} else {
			key = c.w.info.TypeOf(n.X)
		}
	case *types.Signature:
		if u.Params().Len() == 1 {
			if y, ok := typeUnder(u.Params().At(0).Type()).(*types.Signature); ok {
				if y.Params().Len() > 0 {
					key = y.Params().At(0).Type()
				}
				if y.Params().Len() > 1 {
					value = y.Params().At(1).Type()
				}
			}
		}
	}
	if n.Key != nil {
		c.from(key, c.w.info.TypeOf(n.Key))
	}
	if n.Value != nil {
		c.from(value, c.w.info.TypeOf(n.Value))
	}
}

type heldArg struct {
	t   types.Type
	via string
}

type heldWalk struct {
	w    *weaver
	seen map[*types.Named]bool
	out  []heldArg
}

func (w *weaver) heldArgs(t types.Type) []heldArg {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, named := t.(*types.Named)
	if named {
		if out, ok := w.held[n]; ok {
			return out
		}
	}
	h := heldWalk{w: w, seen: map[*types.Named]bool{}}
	h.walk(t, 0)
	if named {
		if w.held == nil {
			w.held = map[*types.Named][]heldArg{}
		}
		w.held[n] = h.out
	}
	return h.out
}

func (h *heldWalk) walk(t types.Type, depth int) {
	if depth > maxLeafDepth {
		return
	}
	depth++
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		if h.seen[t] {
			return
		}
		h.seen[t] = true
		obj := t.Obj()
		if obj.Pkg() == nil || !h.w.inScope(obj.Pkg().Path()) {
			for i := 0; i < t.TypeArgs().Len(); i++ {
				h.out = append(h.out, heldArg{t.TypeArgs().At(i), ""})
			}
			return
		}
		for i := 0; i < t.TypeArgs().Len(); i++ {
			h.out = append(h.out, heldArg{t.TypeArgs().At(i), obj.Pkg().Path()})
		}
		h.walk(t.Underlying(), depth)
	case *types.Pointer:
		h.walk(t.Elem(), depth)
	case *types.Slice:
		h.walk(t.Elem(), depth)
	case *types.Array:
		h.walk(t.Elem(), depth)
	case *types.Chan:
		h.walk(t.Elem(), depth)
	case *types.Map:
		h.walk(t.Key(), depth)
		h.walk(t.Elem(), depth)
	case *types.Struct:
		for i := 0; i < t.NumFields(); i++ {
			h.walk(t.Field(i).Type(), depth)
		}
	}
}
