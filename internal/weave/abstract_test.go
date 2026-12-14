package weave

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const abstractSrc = `package p

import (
	"fmt"
	"io"
)

type I4 interface{ fmt.Stringer }
type W4 struct{ I4 }
type W2 struct{ W4 }
type E4 interface {
	error
	Code() int
}
type WE struct{ E4 }
type GW[T any] struct {
	I4
	v T
}

func viaEmbedded(w W4) string            { return w.String() }
func viaPointer(w *W4) string            { return w.String() }
func twoLevels(w W2) string              { return w.String() }
func viaError(w WE) string               { return w.Error() }
func viaCode(w WE) int                   { return w.Code() }
func genericValue[T any](w GW[T]) func() string { return w.String }
func plainOut(s fmt.Stringer) string     { return s.String() }
func readOut(r io.Reader)                { r.Read(nil) }
func anon(x interface{ M() })            { x.M() }
func methodExpr() func(fmt.Stringer) string { return fmt.Stringer.String }
func typeParam[T fmt.Stringer](x T) string { return x.String() }
func inScopeConstraint[T I4](x T) string { return x.String() }
func local() string {
	type L interface{ fmt.Stringer }
	var l L
	return l.String()
}
`

func TestEverySelectionOfAnAbstractMethodGivesAnInterfaceOrUnnamedEdge(t *testing.T) {
	m := edgesOf(t, abstractSrc, Options{InRules: onlyThePackage})
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", abstractSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := conf.Check(edgesPath, fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	file := edgesPath + "/p.go"
	checked := 0
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fd.Name.Name
		if fd.Type.TypeParams != nil {
			name += "[...]"
		}
		pr := probe(t, m, file, name)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			se, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			sel := info.Selections[se]
			if sel == nil {
				return true
			}
			fn, _ := sel.Obj().(*types.Func)
			if fn == nil {
				return true
			}
			if _, abstract := fn.Type().(*types.Signature).Recv().Type().Underlying().(*types.Interface); !abstract {
				return true
			}
			checked++
			found := false
			for _, e := range pr.Edges {
				if e.Name == fn.Name() && (e.Form == manifest.FormInterface || e.Form == manifest.FormUnnamed) {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: no interface or unnamed edge for the abstract method %s: %+v", name, fn.Name(), pr.Edges)
			}
			return true
		})
	}
	if checked < 12 {
		t.Errorf("only %d abstract selections checked", checked)
	}
	for method, want := range map[string]string{
		"viaEmbedded": "example.com/p.I4", "viaPointer": "example.com/p.I4", "twoLevels": "example.com/p.I4",
		"viaError": "example.com/p.E4", "viaCode": "example.com/p.E4", "genericValue[...]": "example.com/p.I4",
		"inScopeConstraint[...]": "example.com/p.I4",
	} {
		pr := probe(t, m, file, method)
		if len(pr.Edges) != 1 || pr.Edges[0].Form != manifest.FormInterface || pr.Edges[0].Owner != want {
			t.Errorf("%s: %+v, want an interface edge to %s", method, pr.Edges, want)
		}
	}
}
