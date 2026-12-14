package otherlodetest

import (
	"bytes"
	"flag"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
)

var updateAPI = flag.Bool("update", false, "record additions to the exported API in testdata/api.golden")

func exprString(fset *token.FileSet, e ast.Expr) string {
	var b bytes.Buffer
	printer.Fprint(&b, fset, e)
	return b.String()
}

func fieldTypes(fset *token.FileSet, fl *ast.FieldList) []string {
	var out []string
	if fl == nil {
		return nil
	}
	for _, f := range fl.List {
		n := max(len(f.Names), 1)
		for i := 0; i < n; i++ {
			out = append(out, exprString(fset, f.Type))
		}
	}
	return out
}

func signature(fset *token.FileSet, ft *ast.FuncType) string {
	s := "(" + strings.Join(fieldTypes(fset, ft.Params), ", ") + ")"
	switch res := fieldTypes(fset, ft.Results); len(res) {
	case 0:
	case 1:
		s += " " + res[0]
	default:
		s += " (" + strings.Join(res, ", ") + ")"
	}
	return s
}

func exportedAPI(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if !d.Name.IsExported() {
						continue
					}
					if d.Recv == nil {
						out = append(out, "func "+d.Name.Name+signature(fset, d.Type))
						continue
					}
					recv := exprString(fset, d.Recv.List[0].Type)
					if ast.IsExported(strings.TrimLeft(recv, "*")) {
						out = append(out, "method ("+recv+") "+d.Name.Name+signature(fset, d.Type))
					}
				case *ast.GenDecl:
					out = append(out, genAPI(fset, d)...)
				}
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

func genAPI(fset *token.FileSet, d *ast.GenDecl) []string {
	var out []string
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if !s.Name.IsExported() {
				continue
			}
			switch u := s.Type.(type) {
			case *ast.StructType:
				out = append(out, "type "+s.Name.Name+" struct")
				for _, f := range u.Fields.List {
					for _, n := range f.Names {
						if n.IsExported() {
							out = append(out, "field "+s.Name.Name+"."+n.Name+" "+exprString(fset, f.Type))
						}
					}
					if len(f.Names) == 0 {
						out = append(out, "embedded "+s.Name.Name+" "+exprString(fset, f.Type))
					}
				}
			case *ast.InterfaceType:
				out = append(out, "type "+s.Name.Name+" interface")
				for _, m := range u.Methods.List {
					for _, n := range m.Names {
						out = append(out, "interface method "+s.Name.Name+"."+n.Name+signature(fset, m.Type.(*ast.FuncType)))
					}
				}
			default:
				out = append(out, "type "+s.Name.Name+" "+exprString(fset, s.Type))
			}
		case *ast.ValueSpec:
			for i, n := range s.Names {
				if !n.IsExported() {
					continue
				}
				line := d.Tok.String() + " " + n.Name
				if s.Type != nil {
					line += " " + exprString(fset, s.Type)
				}
				if i < len(s.Values) {
					line += " = " + exprString(fset, s.Values[i])
				}
				out = append(out, line)
			}
		}
	}
	return out
}

func TestTheExportedAPIOnlyGrows(t *testing.T) {
	got := exportedAPI(t)
	raw, err := os.ReadFile("testdata/api.golden")
	if err != nil && !(os.IsNotExist(err) && *updateAPI) {
		t.Fatal(err)
	}
	var want []string
	for _, l := range strings.Split(string(raw), "\n") {
		if l != "" {
			want = append(want, l)
		}
	}
	var removed, added []string
	for _, l := range want {
		if !slices.Contains(got, l) {
			removed = append(removed, l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			added = append(added, l)
		}
	}
	if len(removed) > 0 {
		t.Fatalf("the exported API lost or changed these declarations, and the API only grows:\n  %s", strings.Join(removed, "\n  "))
	}
	if len(added) == 0 {
		return
	}
	if !*updateAPI {
		t.Fatalf("the exported API gained these declarations. Record them with go test ./otherlodetest -run TestTheExportedAPIOnlyGrows -update:\n  %s", strings.Join(added, "\n  "))
	}
	if err := os.WriteFile("testdata/api.golden", []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheAPIExtractionReadsTheDeclarationsItPins(t *testing.T) {
	got := exportedAPI(t)
	for _, want := range []string{"func Attach() (*Kit, error)", "method (*Kit) HitCount(string, string) (int64, error)", "type Role string", "const RoleThen Role = \"then\"", "field Branch.Line int"} {
		if !slices.Contains(got, want) {
			t.Errorf("the extracted API lacks %q", want)
		}
	}
}
