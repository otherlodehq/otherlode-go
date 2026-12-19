// Package listing renders, from syntax alone, the classes and probes the
// weave would make for a package that no binary linked.
package listing

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/weave"
)

// File is one compiled source file. Name is the path the compiler sees.
type File struct {
	Name string
	Src  []byte
}

type reason string

func fail(format string, a ...any) { panic(reason(fmt.Sprintf(format, a...))) }

// Render returns the package's classes with a probe for each function and
// method, none for a closure, or a reason when it cannot name them exactly.
// resolve maps an import path as written to the qualifying path and name.
func Render(path string, files []File, resolve func(importPath string) (path, name string, ok bool)) (pkg *manifest.Package, why string) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case reason:
			pkg, why = nil, string(r)
		default:
			pkg, why = nil, fmt.Sprintf("internal error: %v", r)
		}
	}()
	if !keepsAliases() {
		return nil, "go/types does not keep aliases under GODEBUG=gotypesalias=0"
	}
	r := &renderer{path: path, resolve: resolve, fset: token.NewFileSet(), types: map[string]*typeInfo{}, consts: map[string]ast.Expr{}, typed: map[string]ast.Expr{}, top: map[string]bool{}, classes: map[string]*classInfo{}}
	return r.render(files), ""
}

type imp struct{ path, name string }

type fileInfo struct {
	f       *ast.File
	base    string
	gen     bool
	imports map[string]imp
}

type typeInfo struct {
	file  int
	alias bool
	rhs   ast.Expr
}

type classInfo struct {
	idx  int
	pkgs map[string]string
}

type renderer struct {
	path    string
	name    string
	resolve func(string) (string, string, bool)
	fset    *token.FileSet
	files   []*fileInfo
	types   map[string]*typeInfo
	consts  map[string]ast.Expr
	typed   map[string]ast.Expr
	top     map[string]bool
	classes map[string]*classInfo
	out     *manifest.Package
	inits   int
	counter int
}

func (r *renderer) render(in []File) *manifest.Package {
	files := slices.Clone(in)
	slices.SortStableFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	if len(files) == 0 {
		fail("the package has no files")
	}
	for _, f := range files {
		r.parse(f)
	}
	r.out = &manifest.Package{Path: r.path, Name: r.name}
	for i, fi := range r.files {
		r.declarations(i, fi)
	}
	for _, fi := range r.files {
		r.imported(fi)
	}
	for _, fi := range r.files {
		for _, d := range fi.f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				r.funcDecl(fi, fd)
			}
		}
	}
	for _, fi := range r.files {
		r.varClosures(fi)
	}
	for _, ci := range r.classes {
		own := r.path
		pk := []manifest.GoPackage{{Path: own, Name: ci.pkgs[own]}}
		for _, p := range slices.Sorted(maps.Keys(ci.pkgs)) {
			if p != own {
				pk = append(pk, manifest.GoPackage{Path: p, Name: ci.pkgs[p]})
			}
		}
		r.out.Classes[ci.idx].Packages = pk
	}
	r.out.Counters = r.counter
	return r.out
}

func (r *renderer) parse(f File) {
	base := filepath.Base(f.Name)
	if strings.ContainsAny(base, "\r\n") {
		fail("%s has a line break in its name", base)
	}
	if bytes.HasPrefix(f.Src, []byte("//line ")) && strings.HasSuffix(lineFile(f.Src), ".go") {
		fail("%s starts with a //line directive that names a Go file", base)
	}
	af, err := parser.ParseFile(r.fset, f.Name, f.Src, parser.ParseComments)
	if err != nil {
		msg := err.Error()
		if list, ok := err.(scanner.ErrorList); ok && len(list) > 0 {
			msg = fmt.Sprintf("line %d: %s", list[0].Pos.Line, list[0].Msg)
		}
		fail("%s does not parse: %s", base, msg)
	}
	if r.name == "" {
		r.name = af.Name.Name
	} else if r.name != af.Name.Name {
		fail("the files disagree on the package clause: %s and %s", r.name, af.Name.Name)
	}
	ast.Inspect(af, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if strings.HasPrefix(n.Name, weave.Prefix) {
				fail("%s uses the identifier %s, which the weave reserves", base, n.Name)
			}
		case *ast.IndexExpr:
			spelledArgs(base, n.Index)
		case *ast.IndexListExpr:
			for _, x := range n.Indices {
				spelledArgs(base, x)
			}
		}
		return true
	})
	r.files = append(r.files, &fileInfo{f: af, base: base, gen: weave.IsGenerated(af), imports: map[string]imp{}})
}

func spelledArgs(base string, arg ast.Expr) {
	// go/types shares one instance among identical type arguments, and two
	// function types or interface literals can be identical in different spellings.
	ast.Inspect(arg, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.FuncType, *ast.InterfaceType:
			fail("%s has a type argument that holds a function type or an interface literal", base)
		}
		return true
	})
}

func lineFile(src []byte) string {
	first, _, _ := bytes.Cut(src, []byte("\n"))
	name, ok := strings.CutPrefix(strings.TrimSpace(string(first)), "//line ")
	if !ok {
		return ""
	}
	for range 2 {
		if i := strings.LastIndexByte(name, ':'); i > 0 && strings.Trim(name[i+1:], "0123456789") == "" && i+1 < len(name) {
			name = name[:i]
		}
	}
	return name
}

func (r *renderer) declarations(i int, fi *fileInfo) {
	declare := func(name string) {
		if name != "_" {
			r.top[name] = true
		}
	}
	for _, d := range fi.f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if r.types[s.Name.Name] != nil {
						fail("the type %s is declared twice", s.Name.Name)
					}
					r.types[s.Name.Name] = &typeInfo{file: i, alias: s.Assign.IsValid(), rhs: s.Type}
					if s.Assign.IsValid() && s.TypeParams != nil {
						r.types[s.Name.Name].rhs = nil
					}
					declare(s.Name.Name)
				case *ast.ValueSpec:
					for k, n := range s.Names {
						declare(n.Name)
						if d.Tok == token.VAR {
							continue
						}
						r.consts[n.Name] = nil
						r.typed[n.Name] = s.Type
						if len(s.Values) == len(s.Names) {
							r.consts[n.Name] = s.Values[k]
						}
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name != "init" {
				declare(d.Name.Name)
			}
		}
	}
}

func (r *renderer) imported(fi *fileInfo) {
	for _, s := range fi.f.Imports {
		p, err := strconv.Unquote(s.Path.Value)
		if err != nil {
			fail("the import %s does not parse", s.Path.Value)
		}
		local := ""
		if s.Name != nil {
			local = s.Name.Name
		}
		switch {
		case p == "C":
			fail("%s imports C, so it is a cgo package", fi.base)
		case local == ".":
			fail("%s has a dot import of %s", fi.base, p)
		case local == "_":
			continue
		}
		rp, name := "unsafe", "unsafe"
		if p != "unsafe" {
			var ok bool
			if rp, name, ok = r.resolve(p); !ok {
				fail("the package clause of %s could not be read", p)
			}
		}
		if local == "" {
			local = name
		}
		fi.imports[local] = imp{rp, name}
	}
}

func (r *renderer) class(name, source string, kind manifest.Kind) *classInfo {
	if ci, ok := r.classes[name]; ok {
		return ci
	}
	ci := &classInfo{idx: len(r.out.Classes), pkgs: map[string]string{r.path: r.name}}
	r.classes[name] = ci
	r.out.Classes = append(r.out.Classes, manifest.Class{Name: name, SourceFile: source, Kind: kind})
	return ci
}

type param struct {
	name     string
	typ      ast.Expr
	variadic bool
}

func flatten(fl *ast.FieldList) []param {
	var out []param
	if fl == nil {
		return nil
	}
	for _, f := range fl.List {
		t, variadic := f.Type, false
		if e, ok := t.(*ast.Ellipsis); ok {
			t, variadic = e.Elt, true
		}
		if len(f.Names) == 0 {
			out = append(out, param{"", t, variadic})
		}
		for _, n := range f.Names {
			out = append(out, param{n.Name, t, variadic})
		}
	}
	return out
}

func (r *renderer) funcDecl(fi *fileInfo, d *ast.FuncDecl) {
	if d.Name.Name == "_" {
		return
	}
	class, source, static, kind := r.path+"/"+fi.base, fi.base, true, manifest.KindFile
	tp := map[string]bool{}
	if d.Recv != nil {
		var base string
		base, tp = r.receiver(d)
		class, kind, static = r.path+"."+base, manifest.KindType, false
		source = r.files[r.types[base].file].base
	}
	name := d.Name.Name
	switch {
	case d.Recv == nil && name == "init":
		name = "init." + strconv.Itoa(r.inits)
		r.inits++
	case d.Recv == nil && d.Type.TypeParams != nil:
		name += "[...]"
	}
	if d.Body == nil {
		r.out.Skipped = append(r.out.Skipped, manifest.Skipped{Class: class, Reason: manifest.BodylessReason(d.Name.Name)})
		return
	}
	for _, p := range flatten(d.Type.TypeParams) {
		tp[p.name] = true
	}
	for n := range tp {
		if types.Universe.Lookup(n) != nil {
			fail("%s has a type parameter named %s, which is a predeclared identifier", d.Name.Name, n)
		}
	}
	ci := r.class(class, source, kind)
	pr := &printer{r: r, f: fi, tp: tp, set: ci.pkgs, buf: &bytes.Buffer{}}
	p := manifest.Probe{
		Counter:    r.counter,
		Method:     name,
		Descriptor: pr.descriptor(d),
		Line:       r.fset.PositionFor(d.Pos(), false).Line,
		Static:     static,
		Generated:  fi.gen,
	}
	for _, q := range flatten(d.Type.Params) {
		p.ParamNames = append(p.ParamNames, q.name)
	}
	r.counter++
	c := &r.out.Classes[ci.idx]
	c.Probes = append(c.Probes, p)
	r.literalPackages(d.Body, fi, tp, ci.pkgs)
}

func (r *renderer) receiver(d *ast.FuncDecl) (string, map[string]bool) {
	if len(d.Recv.List) != 1 {
		fail("the method %s has no single receiver", d.Name.Name)
	}
	t := ast.Unparen(d.Recv.List[0].Type)
	if s, ok := t.(*ast.StarExpr); ok {
		t = ast.Unparen(s.X)
	}
	tp := map[string]bool{}
	var idx []ast.Expr
	switch x := t.(type) {
	case *ast.IndexExpr:
		t, idx = x.X, []ast.Expr{x.Index}
	case *ast.IndexListExpr:
		t, idx = x.X, x.Indices
	}
	for _, e := range idx {
		id, ok := e.(*ast.Ident)
		if !ok {
			fail("the receiver of %s has a type parameter that is not a name", d.Name.Name)
		}
		tp[id.Name] = true
	}
	id, ok := ast.Unparen(t).(*ast.Ident)
	if !ok {
		fail("the receiver of %s is not a type name", d.Name.Name)
	}
	name := id.Name
	for range len(r.types) + 1 {
		ti := r.types[name]
		if ti == nil {
			fail("the receiver type %s of %s is not declared in the package", name, d.Name.Name)
		}
		if !ti.alias {
			return name, tp
		}
		next, ok := ast.Unparen(ti.rhs).(*ast.Ident)
		if !ok {
			fail("the receiver type %s of %s is an alias of a type that is not a name", name, d.Name.Name)
		}
		name = next.Name
	}
	fail("the receiver type %s of %s is an alias cycle", id.Name, d.Name.Name)
	return "", nil
}

func (r *renderer) varClosures(fi *fileInfo) {
	cls := r.classes[r.path+"/"+fi.base]
	if cls == nil {
		return
	}
	for _, d := range fi.f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
			r.literalPackages(g, fi, map[string]bool{}, cls.pkgs)
		}
	}
}

func (r *renderer) integerType(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || r.top[id.Name] {
		return false
	}
	switch id.Name {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte", "rune":
		return id.Obj == nil
	}
	return false
}

func keepsAliases() bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", "package p\n\ntype A = int\n", 0)
	if err != nil {
		return false
	}
	pkg, err := new(types.Config).Check("p", fset, []*ast.File{f}, nil)
	if err != nil {
		return false
	}
	_, ok := pkg.Scope().Lookup("A").Type().(*types.Alias)
	return ok
}
