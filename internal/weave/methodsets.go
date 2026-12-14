package weave

import (
	"go/token"
	"go/types"
	"slices"

	"go.otherlode.dev/go/internal/manifest"
)

func (w *weaver) inScope(path string) bool {
	return path == w.o.Path || (w.o.InRules != nil && w.o.InRules(path))
}

func (w *weaver) className(obj *types.TypeName) string {
	if obj.Pkg() == nil {
		return obj.Name()
	}
	return obj.Pkg().Path() + "." + obj.Name()
}

func (w *weaver) typeTables() {
	w.methodSets()
	w.interfaces()
}

func methodSetCandidate(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Interface, *types.Pointer:
		return false
	}
	return true
}

func (w *weaver) methodSets() {
	type cand struct {
		class string
		t     types.Type
	}
	var cands []cand
	scope := w.pkg.Scope()
	underlying := map[types.Type]bool{}
	for _, name := range scope.Names() {
		obj, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || obj.IsAlias() {
			continue
		}
		if n, ok := obj.Type().(*types.Named); ok {
			underlying[n.Underlying()] = true
			if methodSetCandidate(n) {
				cands = append(cands, cand{w.className(obj), n})
			}
		}
	}
	var locals []*types.TypeName
	for _, obj := range w.info.Defs {
		if tn, ok := obj.(*types.TypeName); ok && !tn.IsAlias() && tn.Parent() != nil && tn.Parent() != scope {
			if n, ok := tn.Type().(*types.Named); ok {
				underlying[n.Underlying()] = true
				if methodSetCandidate(n) {
					locals = append(locals, tn)
				}
			}
		}
	}
	slices.SortFunc(locals, func(a, b *types.TypeName) int { return int(a.Pos()) - int(b.Pos()) })
	for _, tn := range locals {
		cands = append(cands, cand{"", tn.Type()})
	}
	type lit struct {
		pos token.Pos
		t   *types.Struct
	}
	var lits []lit
	for e, tv := range w.info.Types {
		if !tv.IsType() {
			continue
		}
		if s, ok := types.Unalias(tv.Type).(*types.Struct); ok && !underlying[s] && hasEmbedded(s) {
			lits = append(lits, lit{e.Pos(), s})
		}
	}
	slices.SortFunc(lits, func(a, b lit) int { return int(a.pos) - int(b.pos) })
	seen := map[string]bool{}
	for _, l := range lits {
		if k := canonType(l.t); !seen[k] {
			seen[k] = true
			cands = append(cands, cand{"", l.t})
		}
	}
	for _, c := range cands {
		ty := manifest.Type{Class: c.class}
		ms := types.NewMethodSet(types.NewPointer(c.t))
		for i := 0; i < ms.Len(); i++ {
			sel := ms.At(i)
			f, ok := sel.Obj().(*types.Func)
			if !ok {
				continue
			}
			sig, ok := sel.Type().(*types.Signature)
			if !ok {
				continue
			}
			ty.Methods = append(ty.Methods, manifest.Method{Name: f.Name(), Sig: canonSig(f.Name(), f.Pkg(), sig), Decl: w.declClass(f)})
		}
		var under types.Type = c.t
		if n, ok := c.t.(*types.Named); ok {
			under = n.Underlying()
		}
		reach, _ := w.reachOf(under)
		ty.Reach = slices.DeleteFunc(reach, func(s string) bool { return s == c.class })
		if len(ty.Methods) > 0 || len(ty.Reach) > 0 {
			w.m.Types = append(w.m.Types, ty)
		}
	}
}

func hasEmbedded(s *types.Struct) bool {
	for i := 0; i < s.NumFields(); i++ {
		if s.Field(i).Embedded() {
			return true
		}
	}
	return false
}

func (w *weaver) declClass(f *types.Func) string {
	recv := f.Origin().Type().(*types.Signature).Recv()
	if recv == nil {
		return ""
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if _, ok := t.Underlying().(*types.Interface); ok {
		return manifest.DynamicDecl
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || !w.inScope(n.Obj().Pkg().Path()) {
		return ""
	}
	return w.className(n.Obj())
}

type leafWalk struct {
	w      *weaver
	seen   map[types.Type]bool
	out    []string
	have   map[string]bool
	params bool
}

const maxLeafDepth = 40

func (w *weaver) reachOf(t types.Type) ([]string, bool) {
	l := leafWalk{w: w, seen: map[types.Type]bool{}, have: map[string]bool{}}
	l.walk(t, 0)
	return l.out, l.params
}

func (l *leafWalk) walk(t types.Type, depth int) {
	if depth > maxLeafDepth {
		return
	}
	depth++
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		if l.seen[t] {
			return
		}
		l.seen[t] = true
		for i := 0; i < t.TypeArgs().Len(); i++ {
			l.walk(t.TypeArgs().At(i), depth)
		}
		if _, ok := t.Underlying().(*types.Interface); ok {
			return
		}
		obj := t.Obj()
		if p := obj.Pkg(); p != nil && l.w.inScope(p.Path()) && obj.Parent() == p.Scope() {
			if c := l.w.className(obj); !l.have[c] {
				l.have[c] = true
				l.out = append(l.out, c)
			}
			return
		}
		l.walk(t.Underlying(), depth)
	case *types.TypeParam:
		l.params = true
	case *types.Pointer:
		l.walk(t.Elem(), depth)
	case *types.Slice:
		l.walk(t.Elem(), depth)
	case *types.Array:
		l.walk(t.Elem(), depth)
	case *types.Chan:
		l.walk(t.Elem(), depth)
	case *types.Map:
		l.walk(t.Key(), depth)
		l.walk(t.Elem(), depth)
	case *types.Struct:
		for i := 0; i < t.NumFields(); i++ {
			l.walk(t.Field(i).Type(), depth)
		}
	}
}

func (w *weaver) interfaces() {
	found := map[string]*types.Named{}
	add := func(t types.Type) {
		n, ok := types.Unalias(t).(*types.Named)
		if !ok || n.TypeParams().Len() > 0 || n.TypeArgs().Len() > 0 {
			return
		}
		iface, ok := n.Underlying().(*types.Interface)
		if !ok || !iface.IsMethodSet() || iface.NumMethods() == 0 {
			return
		}
		obj := n.Obj()
		if p := obj.Pkg(); p != nil && obj.Parent() != p.Scope() {
			return
		}
		found[w.className(obj)] = n
	}
	for _, obj := range w.info.Uses {
		if tn, ok := obj.(*types.TypeName); ok && !tn.IsAlias() {
			add(tn.Type())
		}
	}
	scope := w.pkg.Scope()
	for _, name := range scope.Names() {
		if tn, ok := scope.Lookup(name).(*types.TypeName); ok && !tn.IsAlias() {
			add(tn.Type())
		}
	}
	for _, sel := range w.info.Selections {
		recv := sel.Recv()
		if p, ok := types.Unalias(recv).(*types.Pointer); ok {
			recv = p.Elem()
		}
		add(recv)
	}
	for _, class := range sortedKeys(found) {
		n := found[class]
		iface := n.Underlying().(*types.Interface)
		in := manifest.Interface{Class: class}
		for i := 0; i < iface.NumMethods(); i++ {
			m := iface.Method(i)
			sig := m.Type().(*types.Signature)
			in.Methods = append(in.Methods, manifest.InterfaceMethod{Name: m.Name(), Sig: canonSig(m.Name(), m.Pkg(), sig), Descriptor: descriptor(sig, map[string]string{})})
		}
		w.m.Interfaces = append(w.m.Interfaces, in)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
