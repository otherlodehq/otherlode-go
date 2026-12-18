package listing

import "go/ast"

func (r *renderer) literalPackages(n ast.Node, f *fileInfo, tp map[string]bool, set map[string]string) {
	ast.Inspect(n, func(n ast.Node) bool {
		if fl, ok := n.(*ast.FuncLit); ok {
			collect(fl.Type, f, tp, set)
		}
		return true
	})
}

func collect(e ast.Node, f *fileInfo, tp map[string]bool, set map[string]string) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ArrayType:
			if n.Len != nil {
				collect(n.Elt, f, tp, set)
				return false
			}
		case *ast.SelectorExpr:
			id, ok := n.X.(*ast.Ident)
			if !ok || tp[id.Name] || id.Obj != nil {
				fail("a function literal names a type through %s, which is not an import", exprString(n.X))
			}
			im, ok := f.imports[id.Name]
			if !ok {
				fail("a function literal names %s, which is not an import", id.Name)
			}
			set[im.path] = im.name
			return false
		}
		return true
	})
}

func exprString(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return "an expression"
}
