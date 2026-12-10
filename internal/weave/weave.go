// Package weave inserts entry probes into the source of one Go package and
// describes them in a manifest.
package weave

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

// Prefix starts every identifier the weave adds to a package.
const Prefix = "otherlode_"

// Counters, Manifest and Hit name the identifiers the weave adds.
const (
	Counters = Prefix + "c"
	Manifest = Prefix + "m"
	Hit      = Prefix + "h"
)

// Options configures one weave.
type Options struct {
	// Path is the package's import path.
	Path string
	// Race makes each probe call a function the race detector skips.
	Race bool
	// ScopedRanges names closures as go1.27 and later do: the body of a
	// range-over-func loop starts a new naming scope.
	ScopedRanges bool
	// GoVersion is the language version the compile uses, such as "go1.26".
	GoVersion string
	Fset      *token.FileSet
	Importer  types.Importer
}

// Input is one source file. Name is the path the compiler reports for it.
type Input struct {
	Name string
	Src  []byte
}

// Result holds the woven files, in input order, and one generated file
// that declares the package's counters and manifest.
type Result struct {
	Files    [][]byte
	Gen      []byte
	Manifest *manifest.Package
}

// Weave type-checks the files as one package and returns them with a probe
// at the entry of every function, method and closure that has a body. A
// woven file starts with a line directive, so every position stays as it
// was in the input.
func Weave(in []Input, o Options) (*Result, error) {
	files := make([]*ast.File, len(in))
	for i, f := range in {
		af, err := parser.ParseFile(o.Fset, f.Name, f.Src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files[i] = af
	}
	for _, f := range files {
		var clash *ast.Ident
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && clash == nil && strings.HasPrefix(id.Name, Prefix) {
				clash = id
			}
			return clash == nil
		})
		if clash != nil {
			return nil, fmt.Errorf("%s: identifier %s starts with %s, which the weave reserves", o.Fset.Position(clash.Pos()), clash.Name, Prefix)
		}
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: o.Importer, GoVersion: o.GoVersion}
	if _, err := conf.Check(o.Path, o.Fset, files, info); err != nil {
		return nil, fmt.Errorf("type-checking %s: %w", o.Path, err)
	}

	w := &weaver{o: o, info: info, m: &manifest.Package{Path: o.Path}, classes: map[string]int{}, dropped: map[ast.Node]bool{}}
	w.pkgInit = &scope{name: "init", top: true, static: true}
	w.edits = make([][]edit, len(files))
	fileOf := map[*token.File]int{}
	names := make([]string, len(files))
	for i, f := range files {
		fileOf[o.Fset.File(f.Pos())] = i
		names[i] = filepath.Base(in[i].Name)
	}
	at := func(i int) {
		w.cur, w.fileName = i, names[i]
		w.fileClass = o.Path + "/" + names[i]
	}
	for i, f := range files {
		at(i)
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				w.funcDecl(fd)
			}
		}
	}
	for _, init := range info.InitOrder {
		at(fileOf[o.Fset.File(init.Rhs.Pos())])
		w.pkgInit.class, w.pkgInit.kind = w.fileClass, manifest.KindFile
		w.walk(init.Rhs, w.pkgInit)
	}
	res := &Result{Manifest: w.m}
	for i := range files {
		slices.SortStableFunc(w.edits[i], func(a, b edit) int { return a.off - b.off })
		res.Files = append(res.Files, splice(in[i], w.edits[i]))
	}
	w.m.Counters = w.next
	res.Gen = w.gen(files[0].Name.Name)
	return res, nil
}

type edit struct {
	off  int
	text string
}

type scope struct {
	name   string
	top    bool
	static bool
	class  string
	kind   manifest.Kind
	parent *scope
	hidden bool
	funcs  int
	ranges int
}

func (s *scope) host() *scope {
	if s.hidden {
		return s.parent
	}
	return s
}

type weaver struct {
	o         Options
	info      *types.Info
	m         *manifest.Package
	classes   map[string]int
	next      int
	inits     int
	pkgInit   *scope
	edits     [][]edit
	cur       int
	fileClass string
	fileName  string
	dropped   map[ast.Node]bool
}

func (w *weaver) funcDecl(d *ast.FuncDecl) {
	if d.Name.Name == "_" {
		return
	}
	class, source, static, kind := w.fileClass, w.fileName, true, manifest.KindFile
	if d.Recv != nil {
		static = false
		if named := receiverNamed(w.info.Defs[d.Name]); named != nil {
			class, kind = w.o.Path+"."+named.Obj().Name(), manifest.KindType
			source = filepath.Base(w.o.Fset.Position(named.Obj().Pos()).Filename)
		}
	}
	name := d.Name.Name
	switch {
	case d.Recv == nil && name == "init":
		name = "init." + strconv.Itoa(w.inits)
		w.inits++
	case d.Recv == nil && d.Type.TypeParams != nil:
		name += "[...]"
	}
	if d.Body == nil {
		w.m.Skipped = append(w.m.Skipped, manifest.Skipped{Class: class, Reason: "function " + d.Name.Name + " has no Go body"})
		return
	}
	sig, _ := w.info.Defs[d.Name].Type().(*types.Signature)
	w.probe(class, kind, source, name, d.Pos(), d.Body.Lbrace, sig, false, static)
	w.walk(d.Body, &scope{name: name, top: true, static: static, class: class, kind: kind})
}

func receiverNamed(obj types.Object) *types.Named {
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil
	}
	recv := fn.Type().(*types.Signature).Recv()
	if recv == nil {
		return nil
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	return named
}

func (w *weaver) walk(n ast.Node, s *scope) {
	ast.Inspect(n, func(n ast.Node) bool {
		if w.dropped[n] {
			return false
		}
		if e, ok := n.(ast.Expr); ok && w.info.Types[e].Value != nil {
			return false
		}
		switch n := n.(type) {
		case *ast.SwitchStmt:
			if n.Init != nil {
				w.walk(n.Init, s)
			}
			if target, ok := w.switchTarget(n); ok {
				if target != nil {
					w.stmts(target.Body, s)
				}
				return false
			}
			if n.Tag != nil {
				w.walk(n.Tag, s)
			}
			w.walk(n.Body, s)
			return false
		case *ast.BlockStmt:
			w.stmts(n.List, s)
			return false
		case *ast.CaseClause:
			for _, e := range n.List {
				w.walk(e, s)
			}
			w.stmts(n.Body, s)
			return false
		case *ast.CommClause:
			if n.Comm != nil {
				w.walk(n.Comm, s)
			}
			w.stmts(n.Body, s)
			return false
		case *ast.IfStmt:
			cond, _ := w.staticBool(n.Cond)
			if n.Init != nil {
				w.walk(n.Init, s)
			}
			w.walk(n.Cond, s)
			if cond >= 0 {
				w.walk(n.Body, s)
			}
			if cond <= 0 && n.Else != nil {
				w.walk(n.Else, s)
			}
			return false
		case *ast.ForStmt:
			if n.Cond == nil {
				return true
			}
			if cond, _ := w.staticBool(n.Cond); cond >= 0 {
				return true
			}
			if n.Init != nil {
				w.walk(n.Init, s)
			}
			w.walk(n.Cond, s)
			return false
		case *ast.FuncLit:
			h := s.host()
			h.funcs++
			name := h.name + "." + strconv.Itoa(h.funcs)
			if h.top {
				name = h.name + ".func" + strconv.Itoa(h.funcs)
			}
			sig, _ := w.info.Types[n].Type.(*types.Signature)
			source := w.fileName
			if c, ok := w.classes[s.class]; ok {
				source = w.m.Classes[c].SourceFile
			}
			w.probe(s.class, s.kind, source, name, n.Pos(), n.Body.Lbrace, sig, true, s.static)
			w.walk(n.Body, &scope{name: name, static: s.static, class: s.class, kind: s.kind})
			return false
		case *ast.RangeStmt:
			if !w.funcRange(n) {
				return true
			}
			for _, e := range []ast.Node{n.Key, n.Value, n.X} {
				if e != nil {
					w.walk(e, s)
				}
			}
			body := &scope{static: s.static, class: s.class, kind: s.kind}
			if w.o.ScopedRanges {
				s.ranges++
				body.name = s.name + "-range" + strconv.Itoa(s.ranges)
			} else {
				body.hidden, body.parent = true, s.host()
			}
			w.walk(n.Body, body)
			return false
		}
		return true
	})
}

func (w *weaver) stmts(list []ast.Stmt, s *scope) {
	// The compiler's unified IR writer never emits the code these rules drop.
	lastLabel := -1
	for i, st := range list {
		if _, ok := st.(*ast.LabeledStmt); ok {
			lastLabel = i
		}
	}
	dead := false
	for i, st := range list {
		if dead && i > lastLabel {
			continue
		}
		w.walk(st, s)
		dead = w.terminates(st)
	}
}

func (w *weaver) terminates(st ast.Stmt) bool {
	switch st := st.(type) {
	case *ast.BranchStmt:
		return st.Tok == token.GOTO
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		if call, ok := ast.Unparen(st.X).(*ast.CallExpr); ok {
			id, ok := ast.Unparen(call.Fun).(*ast.Ident)
			return ok && id.Name == "panic" && w.info.Types[id].IsBuiltin()
		}
	case *ast.IfStmt:
		cond, _ := w.staticBool(st.Cond)
		return (cond < 0 || w.terminates(st.Body)) && (cond > 0 || w.terminates(st.Else))
	case *ast.BlockStmt:
		for i := len(st.List) - 1; i >= 0; i-- {
			if _, ok := st.List[i].(*ast.EmptyStmt); !ok {
				return w.terminates(st.List[i])
			}
		}
	}
	return false
}

func (w *weaver) switchTarget(n *ast.SwitchStmt) (*ast.CaseClause, bool) {
	tag := constant.MakeBool(true)
	if n.Tag != nil {
		if tag = w.info.Types[n.Tag].Value; tag == nil {
			return nil, false
		}
	}
	var target *ast.CaseClause
outer:
	for _, st := range n.Body.List {
		clause := st.(*ast.CaseClause)
		if clause.List == nil {
			target = clause
		}
		for _, e := range clause.List {
			v := w.info.Types[e].Value
			if v == nil {
				return nil, false
			}
			if constant.Compare(tag, token.EQL, v) {
				target = clause
				break outer
			}
		}
	}
	if target != nil && fallsThrough(target.Body) {
		return nil, false
	}
	return target, true
}

func fallsThrough(list []ast.Stmt) bool {
	for i := len(list) - 1; i >= 0; i-- {
		st := list[i]
		if _, ok := st.(*ast.EmptyStmt); ok {
			continue
		}
		for {
			l, ok := st.(*ast.LabeledStmt)
			if !ok {
				break
			}
			st = l.Stmt
		}
		b, ok := st.(*ast.BranchStmt)
		return ok && b.Tok == token.FALLTHROUGH
	}
	return false
}

func (w *weaver) staticBool(e ast.Expr) (int, ast.Expr) {
	if v := w.info.Types[e].Value; v != nil && v.Kind() == constant.Bool {
		if constant.BoolVal(v) {
			return 1, e
		}
		return -1, e
	}
	switch x := e.(type) {
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			r, _ := w.staticBool(x.X)
			return r, e
		}
	case *ast.BinaryExpr:
		if x.Op != token.LAND && x.Op != token.LOR {
			break
		}
		short := 1
		if x.Op == token.LAND {
			short = -1
		}
		xr, xe := w.staticBool(x.X)
		if xr == short {
			w.dropped[x.Y] = true
			return xr, xe
		}
		yr, ye := w.staticBool(x.Y)
		if xr == -short || yr == short {
			if w.info.Types[xe].Value != nil {
				w.dropped[xe] = true
				return yr, ye
			}
			return yr, e
		}
	}
	return 0, e
}

func (w *weaver) funcRange(n *ast.RangeStmt) bool {
	t := w.info.TypeOf(n.X)
	if t == nil {
		return false
	}
	if tp, ok := types.Unalias(t).(*types.TypeParam); ok {
		return hasFuncTerm(tp.Constraint())
	}
	_, ok := t.Underlying().(*types.Signature)
	return ok
}

func hasFuncTerm(t types.Type) bool {
	iface, ok := t.Underlying().(*types.Interface)
	if !ok {
		_, ok := t.Underlying().(*types.Signature)
		return ok
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		e := iface.EmbeddedType(i)
		if u, ok := e.(*types.Union); ok {
			for j := 0; j < u.Len(); j++ {
				if _, ok := u.Term(j).Type().Underlying().(*types.Signature); ok {
					return true
				}
			}
			continue
		}
		if hasFuncTerm(e) {
			return true
		}
	}
	return false
}

func (w *weaver) probe(class string, kind manifest.Kind, source, method string, pos, lbrace token.Pos, sig *types.Signature, lambda, static bool) {
	ci, ok := w.classes[class]
	if !ok {
		ci = len(w.m.Classes)
		w.classes[class] = ci
		w.m.Classes = append(w.m.Classes, manifest.Class{Name: class, SourceFile: source, Kind: kind})
	}
	p := manifest.Probe{
		Counter: w.next,
		Method:  method,
		Line:    w.o.Fset.Position(pos).Line,
		Lambda:  lambda,
		Static:  static,
	}
	if sig != nil {
		p.Descriptor = descriptor(sig)
		for i := 0; i < sig.Params().Len(); i++ {
			p.ParamNames = append(p.ParamNames, sig.Params().At(i).Name())
		}
	}
	w.m.Classes[ci].Probes = append(w.m.Classes[ci].Probes, p)
	text := Counters + "[" + strconv.Itoa(w.next) + "]++;"
	if w.o.Race {
		text = Hit + "(" + strconv.Itoa(w.next) + ");"
	}
	w.edits[w.cur] = append(w.edits[w.cur], edit{off: w.o.Fset.Position(lbrace).Offset + 1, text: text})
	w.next++
}

func descriptor(sig *types.Signature) string {
	var b strings.Builder
	b.WriteString("func")
	if tp := sig.TypeParams(); tp.Len() > 0 {
		b.WriteByte('[')
		for i := 0; i < tp.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(tp.At(i).Obj().Name() + " " + types.TypeString(tp.At(i).Constraint(), nil))
		}
		b.WriteByte(']')
	}
	b.WriteByte('(')
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		t := params.At(i).Type()
		if sig.Variadic() && i == params.Len()-1 {
			b.WriteString("..." + types.TypeString(t.(*types.Slice).Elem(), nil))
			continue
		}
		b.WriteString(types.TypeString(t, nil))
	}
	b.WriteByte(')')
	res := sig.Results()
	switch res.Len() {
	case 0:
	case 1:
		b.WriteString(" " + types.TypeString(res.At(0).Type(), nil))
	default:
		b.WriteString(" (")
		for i := 0; i < res.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(types.TypeString(res.At(i).Type(), nil))
		}
		b.WriteByte(')')
	}
	return b.String()
}

func splice(in Input, edits []edit) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "//line %s:1\n", in.Name)
	last := 0
	if bytes.HasPrefix(in.Src, []byte("\xef\xbb\xbf")) {
		last = 3
	}
	for _, e := range edits {
		out.Write(in.Src[last:e.off])
		out.WriteString(e.text)
		last = e.off
	}
	out.Write(in.Src[last:])
	return out.Bytes()
}

func (w *weaver) gen(pkgName string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by otherlode-go. DO NOT EDIT.\n\npackage %s\n\n", pkgName)
	fmt.Fprintf(&b, "var %s [%d]uint64\n\n", Counters, w.next)
	fmt.Fprintf(&b, "var %s = %s\n", Manifest, strconv.Quote(manifest.Encode(w.m)))
	if w.o.Race {
		fmt.Fprintf(&b, "\n//go:norace\n//go:nosplit\nfunc %s(i int) { %s[i]++ }\n", Hit, Counters)
	}
	return b.Bytes()
}
