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
	"go/types"
	"path"
	"slices"
	"strings"
)

// Declarations maps each top-level declaration of a Go source file to its
// byte span, keyed as "func Name", "Recv.Name" with no pointer, "type Name"
// or "var Name". A constant block is "const First", spanning the whole block.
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
			switch d.Tok {
			case token.TYPE:
				for _, s := range d.Specs {
					ts := s.(*ast.TypeSpec)
					out["type "+ts.Name.Name] = [2]int{off(ts.Pos()), off(ts.End())}
				}
			case token.VAR:
				for _, s := range d.Specs {
					vs := s.(*ast.ValueSpec)
					for _, n := range vs.Names {
						out["var "+n.Name] = [2]int{off(vs.Pos()), off(vs.End())}
					}
				}
			case token.CONST:
				if len(d.Specs) > 0 {
					out["const "+d.Specs[0].(*ast.ValueSpec).Names[0].Name] = [2]int{off(d.Pos()), off(d.End())}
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

// GoldenName is the file name that holds the body of a declaration in a
// golden set. A method or function whose name starts in lower case gets an
// underscore before its name.
func GoldenName(decl string) string {
	if i := strings.IndexByte(decl, '.'); i >= 0 && decl[i+1] >= 'a' && decl[i+1] <= 'z' {
		return decl[:i+1] + "_" + decl[i+1:] + ".txt"
	}
	if name, ok := strings.CutPrefix(decl, "func "); ok && name != "" && name[0] >= 'a' && name[0] <= 'z' {
		return "func _" + name + ".txt"
	}
	return decl + ".txt"
}

// MethodName returns the key Declarations gives a function declaration.
func MethodName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) != 1 {
		return "func " + fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	if st, ok := t.(*ast.StarExpr); ok {
		t = st.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return "func " + fd.Name.Name
}

// FakeImporter gives every import an empty complete package, so a framework's
// files type-check as far as their own declarations go.
type FakeImporter struct{}

// Import returns an empty complete package named after the last element of path.
func (FakeImporter) Import(p string) (*types.Package, error) {
	pkg := types.NewPackage(p, path.Base(p))
	pkg.MarkComplete()
	return pkg, nil
}

var _ types.Importer = FakeImporter{}
