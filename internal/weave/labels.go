package weave

import (
	"go/ast"
	"go/types"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

func (w *weaver) initRefs() {
	for _, init := range w.info.InitOrder {
		if w.skipped(w.initFile(init)) {
			continue
		}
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
		edges, converted := w.edgesIn(init.Rhs, nil, pre, w.foreignInterface)
		if len(edges) == 0 && len(converted) == 0 {
			continue
		}
		ref := manifest.InitRef{Edges: edges, Converted: converted}
		if v := init.Lhs[0]; v.Name() != "_" {
			ref.Var = w.o.Path + "." + v.Name()
		}
		w.m.InitRefs = append(w.m.InitRefs, ref)
	}
}

func (w *weaver) linknames() {
	for i, f := range w.files {
		if w.skipped(i) {
			continue
		}
		for _, group := range f.Comments {
			for _, c := range group.List {
				rest, ok := strings.CutPrefix(c.Text, "//go:linkname")
				if std, found := strings.CutPrefix(rest, "std"); ok && found {
					rest = std
				}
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
				if _, isFunc := w.pkg.Scope().Lookup(fields[0]).(*types.Func); l.Local != "" || (isFunc && l.Target != "") {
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
	for i, f := range w.files {
		if w.skipped(i) {
			continue
		}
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
