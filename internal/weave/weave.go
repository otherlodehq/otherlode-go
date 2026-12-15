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
	"maps"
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
	// Assembly is set when the compile takes assembly files.
	Assembly bool
	Fset     *token.FileSet
	Importer types.Importer
	// InRules reports whether an import path is inside the include rules.
	// Nil means no path is.
	InRules func(path string) bool
	// Std reports whether an import path is in the standard library. Nil
	// means no path is.
	Std func(path string) bool
}

// Input is one source file. Name is the path the compiler reports for it.
// Orig, when set, is the source that Src was generated from. The woven text
// and the counters follow Src, and the manifest describes Orig. A //line
// directive that starts Src must be a line Orig lacks.
type Input struct {
	Name string
	Src  []byte
	Orig []byte
	// Entry limits the file to entry probes and edges: it gets no branch
	// sites.
	Entry bool
	// Skip, when non-empty, leaves the file as it is. The weave still
	// type-checks it, and the manifest lists its class as skipped with
	// this reason. It may hold identifiers that start with Prefix.
	Skip string
}

// Result holds the woven files, in input order, and one generated file
// that declares the package's counters and manifest. The entry of a
// skipped file in Files is nil.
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
	res, err := weaveOnce(in, o)
	if err != nil {
		return nil, err
	}
	hasOrig := false
	orig := make([]Input, len(in))
	for i, f := range in {
		orig[i] = f
		if f.Orig != nil {
			hasOrig = true
			orig[i].Src, orig[i].Orig = f.Orig, nil
		}
	}
	if !hasOrig {
		return res, nil
	}
	o.Fset = token.NewFileSet()
	ores, err := weaveOnce(orig, o)
	if err != nil {
		return nil, fmt.Errorf("reading the original source: %w", err)
	}
	if why := differs(res.Manifest, ores.Manifest); why != "" {
		var names []string
		for _, f := range in {
			if f.Orig != nil {
				names = append(names, f.Name)
			}
		}
		return nil, fmt.Errorf("%s: the cover output does not have the shape of the original source (%s)", strings.Join(names, ", "), why)
	}
	res.Manifest, res.Gen = ores.Manifest, ores.Gen
	return res, nil
}

func differs(a, b *manifest.Package) string {
	if a.Counters != b.Counters || len(a.Classes) != len(b.Classes) {
		return fmt.Sprintf("%d counters in %d classes against %d in %d", a.Counters, len(a.Classes), b.Counters, len(b.Classes))
	}
	for ci, ca := range a.Classes {
		cb := b.Classes[ci]
		if ca.Name != cb.Name || len(ca.Probes) != len(cb.Probes) || !slices.Equal(ca.Packages, cb.Packages) || !slices.Equal(ca.References, cb.References) {
			return "class " + ca.Name
		}
		for pi, pa := range ca.Probes {
			pb := cb.Probes[pi]
			if pa.Counter != pb.Counter || pa.Method != pb.Method || pa.Line != pb.Line || pa.Generated != pb.Generated || pa.Descriptor != pb.Descriptor || !slices.Equal(pa.References, pb.References) || len(pa.Sites) != len(pb.Sites) {
				return "function " + pa.Method
			}
			for si, sa := range pa.Sites {
				sb := pb.Sites[si]
				if sa.Line != sb.Line || !slices.Equal(sa.Condition, sb.Condition) || len(sa.Outcomes) != len(sb.Outcomes) {
					return fmt.Sprintf("a branch site in %s", pa.Method)
				}
				for oi, oa := range sa.Outcomes {
					if ob := sb.Outcomes[oi]; oa.Counter != ob.Counter || oa.Role != ob.Role || !slices.Equal(oa.Label, ob.Label) {
						return fmt.Sprintf("a branch site in %s", pa.Method)
					}
				}
			}
		}
	}
	if !slices.EqualFunc(a.FileReferences, b.FileReferences, func(x, y manifest.ClassReferences) bool {
		return x.Class == y.Class && slices.Equal(x.References, y.References)
	}) {
		return "the references of a file with no class"
	}
	return ""
}

func weaveOnce(in []Input, o Options) (*Result, error) {
	files := make([]*ast.File, len(in))
	for i, f := range in {
		af, err := parser.ParseFile(o.Fset, f.Name, f.Src, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files[i] = af
	}
	generated := make([]bool, len(in))
	lead := map[*token.File]int{}
	for i, f := range files {
		if in[i].Orig == nil {
			generated[i] = ast.IsGenerated(f)
			continue
		}
		if bytes.HasPrefix(in[i].Src, []byte("//line ")) {
			lead[o.Fset.File(f.Pos())] = 1
		}
		head, err := parser.ParseFile(token.NewFileSet(), in[i].Name, in[i].Orig, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		generated[i] = ast.IsGenerated(head)
	}
	for i, f := range files {
		if in[i].Skip != "" {
			continue
		}
		if clash := reserved(f); clash != nil {
			return nil, fmt.Errorf("%s: identifier %s starts with %s, which the weave reserves", o.Fset.Position(clash.Pos()), clash.Name, Prefix)
		}
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}}
	conf := types.Config{Importer: o.Importer, GoVersion: o.GoVersion}
	pkg, err := conf.Check(o.Path, o.Fset, files, info)
	if err != nil {
		return nil, fmt.Errorf("type-checking %s: %w", o.Path, err)
	}

	w := &weaver{o: o, pkg: pkg, info: info, m: &manifest.Package{Path: o.Path, Name: files[0].Name.Name}, classes: map[string]int{}, probed: map[*ast.FuncLit]bool{}, lits: map[*ast.FuncLit]refTarget{}, ext: map[string]bool{}, dropped: map[ast.Node]bool{}, live: map[ast.Node]bool{}, place: map[ast.Stmt]place{}}
	w.in, w.files, w.generated, w.lead = in, files, generated, lead
	w.pkgInit = &scope{name: "init", top: true, static: true}
	w.edits = make([][]edit, len(files))
	fileOf := map[*token.File]int{}
	names := make([]string, len(files))
	for i, f := range files {
		fileOf[o.Fset.File(f.Pos())] = i
		names[i] = filepath.Base(in[i].Name)
	}
	w.fileOf = fileOf
	at := func(i int) {
		w.cur, w.fileName, w.src, w.file = i, names[i], in[i].Src, files[i]
		w.fileClass = o.Path + "/" + names[i]
		w.entry = in[i].Entry
	}
	for i, f := range files {
		at(i)
		if in[i].Skip != "" {
			w.m.Skipped = append(w.m.Skipped, manifest.Skipped{Class: w.fileClass, Reason: in[i].Skip})
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
					w.inits++
				}
			}
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				w.funcDecl(fd)
			}
		}
	}
	for _, init := range info.InitOrder {
		i := w.initFile(init)
		if in[i].Skip != "" {
			ast.Inspect(init.Rhs, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					w.pkgInit.funcs++
					return false
				}
				return true
			})
			continue
		}
		at(i)
		w.pkgInit.class, w.pkgInit.kind = w.fileClass, manifest.KindFile
		w.walk(init.Rhs, w.pkgInit)
	}
	w.references(names)
	w.edges()
	w.initRefs()
	w.linknames()
	w.m.Assembly = o.Assembly
	w.typeTables()
	res := &Result{Manifest: w.m}
	for i := range files {
		if in[i].Skip != "" {
			res.Files = append(res.Files, nil)
			continue
		}
		slices.SortStableFunc(w.edits[i], func(a, b edit) int {
			if a.off != b.off {
				return a.off - b.off
			}
			return b.owner - a.owner
		})
		res.Files = append(res.Files, splice(in[i], w.edits[i]))
	}
	w.m.Counters = w.next
	for i, set := range w.pkgs {
		w.m.Classes[i].Packages = packageList(w.o.Path, set)
	}
	w.finishSites()
	res.Gen = w.gen(files[0].Name.Name)
	return res, nil
}

type edit struct {
	off int
	// Edits at one offset go to the statement that starts last first.
	owner int
	text  string
}

type scope struct {
	name   string
	top    bool
	static bool
	class  string
	kind   manifest.Kind
	parent *scope
	fn     *fnRec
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
	pkg       *types.Package
	info      *types.Info
	m         *manifest.Package
	classes   map[string]int
	next      int
	inits     int
	pkgInit   *scope
	held      map[*types.Named][]heldArg
	edits     [][]edit
	cur       int
	fileClass string
	fileName  string
	dropped   map[ast.Node]bool
	live      map[ast.Node]bool
	in        []Input
	files     []*ast.File
	src       []byte
	file      *ast.File
	place     map[ast.Stmt]place
	fns       [][]*fnRec
	pkgs      []map[string]string
	targets   []refTarget
	probed    map[*ast.FuncLit]bool
	lits      map[*ast.FuncLit]refTarget
	ext       map[string]bool
	generated []bool
	lead      map[*token.File]int
	toks      map[int]*fileToks
	fileOf    map[*token.File]int
	entry     bool
}

func (w *weaver) initFile(init *types.Initializer) int {
	return w.fileOf[w.o.Fset.File(init.Rhs.Pos())]
}

func (w *weaver) skipped(i int) bool { return w.in[i].Skip != "" }

func reserved(f *ast.File) *ast.Ident {
	var clash *ast.Ident
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && clash == nil && strings.HasPrefix(id.Name, Prefix) {
			clash = id
		}
		return clash == nil
	})
	return clash
}

// ReservedIdentifier returns the first identifier in src that starts with
// Prefix, or "" when there is none or src does not parse.
func ReservedIdentifier(name string, src []byte) string {
	if !bytes.Contains(src, []byte(Prefix)) {
		return ""
	}
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return ""
	}
	if id := reserved(f); id != nil {
		return id.Name
	}
	return ""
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
			source = filepath.Base(w.position(named.Obj().Pos()).Filename)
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
		w.m.Skipped = append(w.m.Skipped, manifest.Skipped{Class: class, Reason: manifest.BodylessReason(d.Name.Name)})
		return
	}
	sig, _ := w.info.Defs[d.Name].Type().(*types.Signature)
	fn := w.probe(class, kind, source, name, d.Pos(), d.Body.Lbrace, sig, false, static)
	w.track(fn, d)
	w.walk(d.Body, &scope{name: name, top: true, static: static, class: class, kind: kind, fn: fn})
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
		w.reach(n)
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
			w.switchStmt(n, s)
			return false
		case *ast.BlockStmt:
			w.stmts(n.List, s)
			return false
		case *ast.TypeSwitchStmt:
			w.typeSwitch(n, s)
			return false
		case *ast.SelectStmt:
			w.selectStmt(n, s)
			return false
		case *ast.IfStmt:
			cond, _ := w.staticBool(n.Cond)
			if n.Init != nil {
				w.walk(n.Init, s)
			}
			w.walk(n.Cond, s)
			if cond == 0 {
				w.ifStmt(n, s)
				return false
			}
			if cond > 0 {
				w.walk(n.Body, s)
			}
			if cond < 0 && n.Else != nil {
				w.walk(n.Else, s)
			}
			return false
		case *ast.ForStmt:
			if n.Cond == nil {
				if n.Init != nil {
					w.walk(n.Init, s)
				}
				if n.Post != nil {
					w.walk(n.Post, s)
				}
				w.walk(n.Body, s)
				return false
			}
			cond, _ := w.staticBool(n.Cond)
			if n.Init != nil {
				w.walk(n.Init, s)
			}
			w.walk(n.Cond, s)
			if cond < 0 {
				return false
			}
			if cond > 0 {
				if n.Post != nil {
					w.walk(n.Post, s)
				}
				w.walk(n.Body, s)
				return false
			}
			w.loop(n, n.For, n.Body, s, s, w.parts(n.Cond.Pos(), n.Cond.End(), n.Cond), canon("for", n.Init, "cond", n.Cond, "post", n.Post), func() {
				if n.Post != nil {
					w.walk(n.Post, s)
				}
			})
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
			fn := w.probe(s.class, s.kind, source, name, n.Pos(), n.Body.Lbrace, sig, true, s.static)
			w.track(fn, n)
			w.walk(n.Body, &scope{name: name, static: s.static, class: s.class, kind: s.kind, fn: fn})
			return false
		case *ast.RangeStmt:
			for _, e := range []ast.Node{n.Key, n.Value, n.X} {
				if e != nil {
					w.walk(e, s)
				}
			}
			body := s
			if w.funcRange(n) {
				body = &scope{static: s.static, class: s.class, kind: s.kind, fn: s.fn}
				if w.o.ScopedRanges {
					s.ranges++
					body.name = s.name + "-range" + strconv.Itoa(s.ranges)
				} else {
					body.hidden, body.parent = true, s.host()
				}
			}
			w.loop(n, n.For, n.Body, s, body, w.parts(n.Range, n.X.End(), n.X), canon("range", n.Tok.String(), "key", n.Key, "value", n.Value, "x", n.X), nil)
			return false
		}
		return true
	})
}

func (w *weaver) reach(n ast.Node) {
	switch n := n.(type) {
	case *ast.FuncLit, *ast.CallExpr, *ast.SelectorExpr, *ast.AssignStmt, *ast.ReturnStmt, *ast.CompositeLit, *ast.SendStmt, *ast.BinaryExpr, *ast.SwitchStmt, *ast.IndexExpr, *ast.RangeStmt, *ast.ValueSpec:
		w.live[n] = true
	case *ast.Ident:
		_, instance := w.info.Instances[n]
		if _, ok := w.info.Uses[n].(*types.Func); ok || instance {
			w.live[n] = true
		}
	}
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
		w.place[st] = place{list, i}
		if l, ok := st.(*ast.LabeledStmt); ok {
			w.place[l.Stmt] = place{list, i}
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

func (w *weaver) probe(class string, kind manifest.Kind, source, method string, pos, lbrace token.Pos, sig *types.Signature, lambda, static bool) *fnRec {
	ci, ok := w.classes[class]
	if !ok {
		ci = len(w.m.Classes)
		w.classes[class] = ci
		w.fns = append(w.fns, nil)
		w.m.Classes = append(w.m.Classes, manifest.Class{Name: class, SourceFile: source, Kind: kind})
		w.pkgs = append(w.pkgs, map[string]string{w.o.Path: w.m.Name})
	}
	p := manifest.Probe{
		Counter:   w.next,
		Method:    method,
		Line:      w.position(pos).Line,
		Lambda:    lambda,
		Static:    static,
		Generated: w.generated[w.cur],
	}
	if sig != nil {
		p.Descriptor = descriptor(sig, w.pkgs[ci])
		for i := 0; i < sig.Params().Len(); i++ {
			p.ParamNames = append(p.ParamNames, sig.Params().At(i).Name())
		}
	}
	w.m.Classes[ci].Probes = append(w.m.Classes[ci].Probes, p)
	fn := &fnRec{class: ci}
	w.fns[ci] = append(w.fns[ci], fn)
	w.edit(w.o.Fset.Position(lbrace).Offset+1, w.o.Fset.Position(lbrace).Offset, w.inc(w.next))
	w.next++
	return fn
}

func (w *weaver) position(p token.Pos) token.Position {
	pos := w.o.Fset.PositionFor(p, false)
	// Cover output starts with a //line directive the original lacks.
	pos.Line -= w.lead[w.o.Fset.File(p)]
	return pos
}

func (w *weaver) edit(off, owner int, text string) {
	w.edits[w.cur] = append(w.edits[w.cur], edit{off: off, owner: owner, text: text})
}

func (w *weaver) inc(counter int) string {
	if w.o.Race {
		return Hit + "(" + strconv.Itoa(counter) + ");"
	}
	return Counters + "[" + strconv.Itoa(counter) + "]++;"
}

func packageList(own string, set map[string]string) []manifest.GoPackage {
	out := []manifest.GoPackage{{Path: own, Name: set[own]}}
	for _, path := range slices.Sorted(maps.Keys(set)) {
		if path != own {
			out = append(out, manifest.GoPackage{Path: path, Name: set[path]})
		}
	}
	return out
}

func descriptor(sig *types.Signature, seen map[string]string) string {
	qf := func(p *types.Package) string {
		seen[p.Path()] = p.Name()
		return p.Path()
	}
	var b strings.Builder
	b.WriteString("func")
	if tp := sig.TypeParams(); tp.Len() > 0 {
		b.WriteByte('[')
		for i := 0; i < tp.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(tp.At(i).Obj().Name() + " " + types.TypeString(tp.At(i).Constraint(), qf))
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
			b.WriteString("..." + types.TypeString(t.(*types.Slice).Elem(), qf))
			continue
		}
		b.WriteString(types.TypeString(t, qf))
	}
	b.WriteByte(')')
	res := sig.Results()
	switch res.Len() {
	case 0:
	case 1:
		b.WriteString(" " + types.TypeString(res.At(0).Type(), qf))
	default:
		b.WriteString(" (")
		for i := 0; i < res.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(types.TypeString(res.At(i).Type(), qf))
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
