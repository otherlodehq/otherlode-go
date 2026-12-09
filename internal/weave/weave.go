// Package weave inserts entry probes into the source of one Go package and
// describes them in a manifest.
package weave

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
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

	w := &weaver{o: o, info: info, m: &manifest.Package{Path: o.Path}, classes: map[string]int{}}
	w.pkgInit = &scope{name: "init", top: true, static: true}
	res := &Result{Manifest: w.m}
	for i, f := range files {
		w.edits = nil
		w.fileClass = o.Path + "/" + filepath.Base(in[i].Name)
		w.fileName = filepath.Base(in[i].Name)
		w.file(f)
		res.Files = append(res.Files, splice(in[i], w.edits))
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
	edits     []edit
	fileClass string
	fileName  string
}

func (w *weaver) file(f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			w.funcDecl(d)
		case *ast.GenDecl:
			if d.Tok != token.VAR {
				continue
			}
			w.pkgInit.class = w.fileClass
			for _, spec := range d.Specs {
				for _, v := range spec.(*ast.ValueSpec).Values {
					w.walk(v, w.pkgInit)
				}
			}
		}
	}
}

func (w *weaver) funcDecl(d *ast.FuncDecl) {
	if d.Name.Name == "_" {
		return
	}
	class, source, static := w.fileClass, w.fileName, true
	if d.Recv != nil {
		static = false
		if named := receiverNamed(w.info.Defs[d.Name]); named != nil {
			class = w.o.Path + "." + named.Obj().Name()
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
	w.probe(class, source, name, d.Pos(), d.Body.Lbrace, sig, false, static)
	w.walk(d.Body, &scope{name: name, top: true, static: static, class: class})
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
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	return named
}

func (w *weaver) walk(n ast.Node, s *scope) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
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
			w.probe(s.class, source, name, n.Pos(), n.Body.Lbrace, sig, true, s.static)
			w.walk(n.Body, &scope{name: name, static: s.static, class: s.class})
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
			body := &scope{static: s.static, class: s.class}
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

func (w *weaver) funcRange(n *ast.RangeStmt) bool {
	t := w.info.TypeOf(n.X)
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Signature)
	return ok
}

func (w *weaver) probe(class, source, method string, pos, lbrace token.Pos, sig *types.Signature, lambda, static bool) {
	ci, ok := w.classes[class]
	if !ok {
		ci = len(w.m.Classes)
		w.classes[class] = ci
		w.m.Classes = append(w.m.Classes, manifest.Class{Name: class, SourceFile: source})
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
	w.edits = append(w.edits, edit{off: w.o.Fset.Position(lbrace).Offset + 1, text: text})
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
