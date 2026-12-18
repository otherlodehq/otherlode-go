package listing

import (
	"bytes"
	"go/ast"
	"go/token"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

var universe = map[string]bool{}

func init() {
	for _, n := range strings.Fields("any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr") {
		universe[n] = true
	}
}

type printer struct {
	r   *renderer
	f   *fileInfo
	tp  map[string]bool
	set map[string]string
	buf *bytes.Buffer
}

func (p *printer) w(s string) { p.buf.WriteString(s) }

func (p *printer) capture(f func()) string {
	old := p.buf
	p.buf = &bytes.Buffer{}
	f()
	s := p.buf.String()
	p.buf = old
	return s
}

func (p *printer) descriptor(d *ast.FuncDecl) string {
	return p.capture(func() {
		p.w("func")
		if tps := flatten(d.Type.TypeParams); len(tps) > 0 {
			p.w("[")
			for i, tp := range tps {
				if i > 0 {
					p.w(", ")
				}
				p.w(tp.name + " ")
				p.constraint(tp.typ)
			}
			p.w("]")
		}
		p.w("(")
		for i, q := range flatten(d.Type.Params) {
			if i > 0 {
				p.w(", ")
			}
			if q.variadic {
				p.w("...")
			}
			p.typ(q.typ)
		}
		p.w(")")
		res := flatten(d.Type.Results)
		switch len(res) {
		case 0:
		case 1:
			p.w(" ")
			p.typ(res[0].typ)
		default:
			p.w(" (")
			for i, q := range res {
				if i > 0 {
					p.w(", ")
				}
				p.typ(q.typ)
			}
			p.w(")")
		}
	})
}

func (p *printer) constraint(e ast.Expr) {
	p.union(e)
}

func (p *printer) union(e ast.Expr) {
	var terms []ast.Expr
	var flat func(ast.Expr)
	flat = func(x ast.Expr) {
		if b, ok := x.(*ast.BinaryExpr); ok && b.Op == token.OR {
			flat(b.X)
			flat(b.Y)
			return
		}
		terms = append(terms, x)
	}
	flat(e)
	if u, ok := terms[0].(*ast.UnaryExpr); len(terms) == 1 && !(ok && u.Op == token.TILDE) {
		p.typ(terms[0])
		return
	}
	for i, t := range terms {
		if i > 0 {
			p.w(" | ")
		}
		if u, ok := t.(*ast.UnaryExpr); ok && u.Op == token.TILDE {
			p.w("~")
			t = u.X
		}
		p.typ(t)
	}
}

func (p *printer) typ(e ast.Expr) {
	switch e := e.(type) {
	case *ast.ParenExpr:
		p.typ(e.X)
	case *ast.Ident:
		p.ident(e)
	case *ast.StarExpr:
		p.w("*")
		p.typ(e.X)
	case *ast.ArrayType:
		if e.Len == nil {
			p.w("[]")
		} else {
			p.w("[" + p.length(e.Len) + "]")
		}
		p.typ(e.Elt)
	case *ast.MapType:
		p.w("map[")
		p.typ(e.Key)
		p.w("]")
		p.typ(e.Value)
	case *ast.ChanType:
		p.chanType(e)
	case *ast.FuncType:
		p.w("func")
		p.sig(e)
	case *ast.StructType:
		p.structType(e)
	case *ast.InterfaceType:
		p.interfaceType(e)
	case *ast.SelectorExpr:
		p.qualified(e)
	case *ast.IndexExpr:
		p.typ(e.X)
		p.w("[")
		p.typ(e.Index)
		p.w("]")
	case *ast.IndexListExpr:
		p.typ(e.X)
		p.w("[")
		for i, a := range e.Indices {
			if i > 0 {
				p.w(", ")
			}
			p.typ(a)
		}
		p.w("]")
	default:
		fail("a type expression of kind %T", e)
	}
}

func (p *printer) ident(e *ast.Ident) {
	n := e.Name
	switch {
	case n == "_":
		fail("a blank identifier in a type")
	case p.tp[n]:
		p.w(n)
	case p.r.types[n] != nil:
		p.w(p.r.path + "." + n)
	case universe[n]:
		p.w(n)
	default:
		fail("the type %s is not declared in the package", n)
	}
}

func (p *printer) qualified(e *ast.SelectorExpr) {
	id, ok := e.X.(*ast.Ident)
	if !ok || p.tp[id.Name] || id.Obj != nil {
		fail("a qualified type whose qualifier is not an import")
	}
	im, ok := p.f.imports[id.Name]
	if !ok {
		fail("%s is not an import", id.Name)
	}
	if im.path == "unsafe" {
		if e.Sel.Name != "Pointer" {
			fail("unsafe.%s in a type", e.Sel.Name)
		}
	}
	p.w(im.path + "." + e.Sel.Name)
	p.set[im.path] = im.name
}

func (p *printer) length(e ast.Expr) string {
	v := p.constant(e, 0)
	if !v.IsInt64() || v.Sign() < 0 {
		fail("the array length %s is out of range", v)
	}
	return v.String()
}

func (p *printer) constant(e ast.Expr, depth int) *big.Int {
	if depth > 32 {
		fail("an array length that nests too deep")
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return p.constant(e.X, depth+1)
	case *ast.BasicLit:
		v, ok := new(big.Int).SetString(strings.ReplaceAll(e.Value, "_", ""), 0)
		if e.Kind != token.INT || !ok {
			fail("the array length %s is not an integer literal", e.Value)
		}
		return v
	case *ast.Ident:
		x, ok := p.r.consts[e.Name]
		if !ok || x == nil || p.tp[e.Name] || p.r.typed[e.Name] != nil && !p.r.integerType(p.r.typed[e.Name]) {
			fail("the array length %s is not a constant the package defines with a value", e.Name)
		}
		return p.constant(x, depth+1)
	case *ast.CallExpr:
		if id, ok := e.Fun.(*ast.Ident); ok && id.Name == "len" && id.Obj == nil && !p.r.top["len"] && len(e.Args) == 1 {
			if lit, ok := e.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					return big.NewInt(int64(len(s)))
				}
			}
		}
	case *ast.UnaryExpr:
		switch e.Op {
		case token.ADD:
			return p.constant(e.X, depth+1)
		case token.SUB:
			return new(big.Int).Neg(p.constant(e.X, depth+1))
		}
	case *ast.BinaryExpr:
		x, y := p.constant(e.X, depth+1), p.constant(e.Y, depth+1)
		z := new(big.Int)
		switch e.Op {
		case token.ADD:
			return z.Add(x, y)
		case token.SUB:
			return z.Sub(x, y)
		case token.MUL:
			return z.Mul(x, y)
		case token.QUO, token.REM:
			if y.Sign() == 0 {
				fail("an array length that divides by zero")
			}
			if e.Op == token.QUO {
				return z.Quo(x, y)
			}
			return z.Rem(x, y)
		case token.SHL, token.SHR:
			if y.Sign() < 0 || !y.IsUint64() || y.Uint64() > 256 {
				fail("an array length with an unusual shift")
			}
			if e.Op == token.SHL {
				return z.Lsh(x, uint(y.Uint64()))
			}
			return z.Rsh(x, uint(y.Uint64()))
		case token.AND:
			return z.And(x, y)
		case token.OR:
			return z.Or(x, y)
		case token.XOR:
			return z.Xor(x, y)
		case token.AND_NOT:
			return z.AndNot(x, y)
		}
	}
	fail("an array length that is not an integer constant expression")
	return nil
}

func (p *printer) chanType(e *ast.ChanType) {
	switch e.Dir {
	case ast.SEND:
		p.w("chan<- ")
		p.typ(e.Value)
	case ast.RECV:
		p.w("<-chan ")
		p.typ(e.Value)
	default:
		p.w("chan ")
		if c, ok := ast.Unparen(e.Value).(*ast.ChanType); ok && c.Dir == ast.RECV {
			p.w("(")
			p.typ(e.Value)
			p.w(")")
			return
		}
		p.typ(e.Value)
	}
}

func (p *printer) sig(ft *ast.FuncType) {
	if ft.TypeParams != nil {
		fail("a function type with type parameters")
	}
	p.tuple(flatten(ft.Params))
	res := flatten(ft.Results)
	switch {
	case len(res) == 0:
	case len(res) == 1 && res[0].name == "":
		p.w(" ")
		p.typ(res[0].typ)
	default:
		p.w(" ")
		p.tuple(res)
	}
}

func (p *printer) tuple(list []param) {
	p.w("(")
	for i, q := range list {
		if i > 0 {
			p.w(", ")
		}
		if q.name != "" {
			p.w(q.name + " ")
		}
		if q.variadic {
			p.w("...")
		}
		p.typ(q.typ)
	}
	p.w(")")
}

func (p *printer) structType(st *ast.StructType) {
	p.w("struct{")
	first := true
	for _, f := range st.Fields.List {
		tag := ""
		if f.Tag != nil {
			s, err := strconv.Unquote(f.Tag.Value)
			if err != nil {
				fail("a struct tag that does not parse")
			}
			tag = s
		}
		names := []string{""}
		if len(f.Names) > 0 {
			names = names[:0]
			for _, n := range f.Names {
				names = append(names, n.Name)
			}
		}
		for _, n := range names {
			if !first {
				p.w("; ")
			}
			first = false
			if n != "" {
				p.w(n + " ")
			}
			p.typ(f.Type)
			if tag != "" {
				p.w(" " + strconv.Quote(tag))
			}
		}
	}
	p.w("}")
}

func (p *printer) interfaceType(it *ast.InterfaceType) {
	type method struct{ name, text string }
	var methods []method
	var embedded []string
	for _, f := range it.Methods.List {
		if len(f.Names) == 0 {
			embedded = append(embedded, p.capture(func() { p.union(f.Type) }))
			continue
		}
		ft, ok := f.Type.(*ast.FuncType)
		if !ok || f.Names[0].Name == "_" {
			fail("an interface method that is not a plain signature")
		}
		methods = append(methods, method{f.Names[0].Name, f.Names[0].Name + p.capture(func() { p.sig(ft) })})
	}
	slices.SortFunc(methods, func(a, b method) int {
		if ea, eb := token.IsExported(a.name), token.IsExported(b.name); ea != eb {
			if ea {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	p.w("interface{")
	first := true
	for _, m := range methods {
		if !first {
			p.w("; ")
		}
		first = false
		p.w(m.text)
	}
	for _, e := range embedded {
		if !first {
			p.w("; ")
		}
		first = false
		p.w(e)
	}
	p.w("}")
}
