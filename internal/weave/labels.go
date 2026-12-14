package weave

import (
	"go/ast"
	"go/types"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

func (w *weaver) initRefs() {
	for _, init := range w.info.InitOrder {
		pre := func(c *converter) {
			if len(init.Lhs) == 1 {
				c.to(init.Rhs, init.Lhs[0].Type())
				return
			}
			c.tuple(init.Rhs, func(i int) types.Type {
				if i < len(init.Lhs) {
					return init.Lhs[i].Type()
				}
				return nil
			})
		}
		edges, converted := w.edgesIn(init.Rhs, nil, pre)
		var named []manifest.Edge
		for _, e := range edges {
			if e.Form == manifest.FormFunction || e.Form == manifest.FormMethod {
				named = append(named, e)
			}
		}
		if len(named) == 0 && len(converted) == 0 {
			continue
		}
		ref := manifest.InitRef{Edges: named, Converted: converted}
		if v := init.Lhs[0]; v.Name() != "_" {
			ref.Var = w.o.Path + "." + v.Name()
		}
		w.m.InitRefs = append(w.m.InitRefs, ref)
	}
}

func (w *weaver) linknames() {
	for _, f := range w.files {
		for _, group := range f.Comments {
			for _, c := range group.List {
				rest, ok := strings.CutPrefix(c.Text, "//go:linkname")
				if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
					continue
				}
				fields := strings.Fields(rest)
				if len(fields) == 0 || len(fields) > 2 {
					continue
				}
				l := manifest.Linkname{Local: w.localFunction(fields[0])}
				if len(fields) == 2 {
					l.Target = fields[1]
				}
				if l.Local != "" || l.Target != "" {
					w.m.Linknames = append(w.m.Linknames, l)
				}
			}
		}
	}
}

func (w *weaver) localFunction(name string) string {
	if fn, ok := w.pkg.Scope().Lookup(name).(*types.Func); !ok || fn == nil {
		return ""
	}
	for _, f := range w.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Name.Name != name || fd.Body == nil {
				continue
			}
			if fd.Type.TypeParams != nil {
				return name + "[...]"
			}
			return name
		}
	}
	return ""
}
