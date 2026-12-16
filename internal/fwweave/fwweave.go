// Package fwweave holds the parts of a framework weave that do not depend
// on the framework: reading declarations out of a source file and
// inserting text into it without moving a line.
package fwweave

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
)

// Declarations maps each top-level declaration of a Go source file to its
// byte span. A function is "func Name", a method is "Recv.Name" with the
// receiver's type name and no pointer, and a type is "type Name".
func Declarations(name string, src []byte) (map[string][2]int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	out := map[string][2]int{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			span := [2]int{off(d.Pos()), off(d.End())}
			if d.Recv == nil {
				out["func "+d.Name.Name] = span
			} else if len(d.Recv.List) == 1 {
				t := d.Recv.List[0].Type
				if st, ok := t.(*ast.StarExpr); ok {
					t = st.X
				}
				if ix, ok := t.(*ast.IndexExpr); ok {
					t = ix.X
				}
				if id, ok := t.(*ast.Ident); ok {
					out[id.Name+"."+d.Name.Name] = span
				}
			}
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, s := range d.Specs {
					ts := s.(*ast.TypeSpec)
					out["type "+ts.Name.Name] = [2]int{off(ts.Pos()), off(ts.End())}
				}
			}
		}
	}
	return out, nil
}

// Insertion replaces Del bytes at Off with Text.
type Insertion struct {
	Off, Del int
	Text     string
}

// Splice applies the insertions to src and puts a //line directive first,
// so the compiler reports the original file name and lines. The insertions
// must not contain a newline.
func Splice(name string, src []byte, ins []Insertion) ([]byte, error) {
	ins = slices.Clone(ins)
	slices.SortFunc(ins, func(a, b Insertion) int { return a.Off - b.Off })
	var b bytes.Buffer
	fmt.Fprintf(&b, "//line %s:1\n", name)
	last := 0
	for _, e := range ins {
		if e.Off < last || e.Off+e.Del > len(src) || bytes.Contains([]byte(e.Text), []byte("\n")) {
			return nil, fmt.Errorf("an edit of %s at %d overlaps another or adds a line", name, e.Off)
		}
		b.Write(src[last:e.Off])
		b.WriteString(e.Text)
		last = e.Off + e.Del
	}
	b.Write(src[last:])
	return b.Bytes(), nil
}
