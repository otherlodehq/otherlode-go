// Package surfacetest compares what a package's source declares before and
// after a weave.
package surfacetest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"
)

type surface struct {
	types   map[string]bool
	names   map[string]bool
	methods []method
	calls   int
	inits   int
}

type method struct{ recv, name string }

// Check fails t when the after files hold an exported name, an exported or
// embedded field, or a method an application could list that the before files
// lack.
// Both lists are the paths of one package's Go files.
func Check(t testing.TB, before, after []string) {
	t.Helper()
	b, a := read(t, before), read(t, after)
	for name := range a.names {
		if !b.names[name] {
			t.Errorf("the weave adds %s", name)
		}
	}
	for _, m := range a.methods {
		if !slices.Contains(b.methods, m) && (token.IsExported(m.name) || b.types[m.recv]) {
			t.Errorf("the weave adds the method %s.%s", m.recv, m.name)
		}
	}
}

// CheckNoInitWork fails t when the after files hold more init functions, or
// more calls in variable initialisers, than the before files.
func CheckNoInitWork(t testing.TB, before, after []string) {
	t.Helper()
	b, a := read(t, before), read(t, after)
	if a.inits != b.inits {
		t.Errorf("the weave takes the package from %d init functions to %d", b.inits, a.inits)
	}
	if a.calls != b.calls {
		t.Errorf("the weave takes the package from %d calls in variable initialisers to %d", b.calls, a.calls)
	}
}

func read(t testing.TB, files []string) surface {
	t.Helper()
	s := surface{types: map[string]bool{}, names: map[string]bool{}}
	add := func(prefix string, id *ast.Ident) {
		if id.IsExported() {
			s.names[prefix+id.Name] = true
		}
	}
	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				switch {
				case d.Recv != nil:
					s.methods = append(s.methods, method{receiver(d.Recv.List[0].Type), d.Name.Name})
				case d.Name.Name == "init":
					s.inits++
				default:
					add("", d.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						s.types[spec.Name.Name] = true
						add("", spec.Name)
						var members *ast.FieldList
						switch typ := spec.Type.(type) {
						case *ast.StructType:
							members = typ.Fields
						case *ast.InterfaceType:
							members = typ.Methods
						default:
							continue
						}
						for _, member := range members.List {
							for _, name := range member.Names {
								add(spec.Name.Name+".", name)
							}
							if len(member.Names) == 0 {
								s.names[spec.Name.Name+" embedding "+types.ExprString(member.Type)] = true
							}
						}
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							add("", name)
						}
						for _, v := range spec.Values {
							ast.Inspect(v, func(n ast.Node) bool {
								if _, ok := n.(*ast.CallExpr); ok {
									s.calls++
								}
								_, lit := n.(*ast.FuncLit)
								return !lit
							})
						}
					}
				}
			}
		}
	}
	return s
}

func receiver(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.StarExpr:
		return receiver(e.X)
	case *ast.IndexExpr:
		return receiver(e.X)
	case *ast.IndexListExpr:
		return receiver(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}
