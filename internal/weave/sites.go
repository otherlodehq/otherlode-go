package weave

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"go.otherlode.dev/go/internal/manifest"
)

type place struct {
	list []ast.Stmt
	i    int
}

type fnRec struct {
	class int
	sites []*siteRec
	open  []*outRec
	exts  []ext
}

type ext struct {
	out      *outRec
	from, to int
}

type siteRec struct {
	off   int
	line  int
	fp    string
	cond  []manifest.Part
	guard *outRec
	outs  []*outRec
}

type outRec struct {
	counter int
	role    manifest.Role
	label   []manifest.Part
	routine manifest.Routine
	guarded []manifest.LineRange
	partly  []manifest.LineRange
	start   int
	key     string
	branch  int
}

type region [2]int

type outSpec struct {
	rec     *outRec
	regions []region
	leaves  bool
}

func (w *weaver) off(p token.Pos) int { return w.o.Fset.Position(p).Offset }

func (w *weaver) counter() int {
	w.next++
	return w.next - 1
}

func (fn *fnRec) guardFor(off int) *outRec {
	var best *outRec
	start := -1
	for _, o := range fn.open {
		if o.start >= start {
			best, start = o, o.start
		}
	}
	for _, e := range fn.exts {
		if e.from <= off && off < e.to && e.from > start {
			best, start = e.out, e.from
		}
	}
	return best
}

func (w *weaver) newSite(s *scope, st ast.Stmt, kw token.Pos, fp string, cond []manifest.Part) *siteRec {
	sr := &siteRec{off: w.off(kw), line: w.position(kw).Line, cond: cond}
	prev := ""
	if pl, ok := w.place[st]; ok && pl.i > 0 {
		prev = canon("prev", pl.list[pl.i-1])
	}
	sr.fp = fp + prev
	sr.guard = s.fn.guardFor(sr.off)
	s.fn.sites = append(s.fn.sites, sr)
	return sr
}

func (w *weaver) finishSite(s *scope, st ast.Stmt, sr *siteRec, specs []outSpec, qualifies bool) {
	if qualifies {
		var rest []int
		for i, sp := range specs {
			if !sp.leaves {
				rest = append(rest, i)
			}
		}
		if pl, ok := w.place[st]; ok && len(rest) == 1 {
			list := pl.list[pl.i+1:]
			for j, x := range list {
				if _, ok := x.(*ast.LabeledStmt); ok {
					list = list[:j]
					break
				}
			}
			if len(list) > 0 {
				r := region{w.off(list[0].Pos()), w.off(list[len(list)-1].End())}
				sp := &specs[rest[0]]
				sp.regions = append(sp.regions, r)
				s.fn.exts = append(s.fn.exts, ext{sp.rec, r[0], r[1]})
			}
		}
	}
	for _, sp := range specs {
		sp.rec.guarded, sp.rec.partly = w.lineRanges(sp.regions)
		if len(sp.regions) > 0 {
			sp.rec.start = sp.regions[0][0]
		}
	}
}

func (w *weaver) push(fn *fnRec, o *outRec, f func()) {
	fn.open = append(fn.open, o)
	f()
	fn.open = fn.open[:len(fn.open)-1]
}

func (w *weaver) blockRegion(b *ast.BlockStmt) region {
	return region{w.off(b.Lbrace) + 1, w.off(b.Rbrace)}
}

func (w *weaver) outcome(role manifest.Role, label []manifest.Part) *outRec {
	return &outRec{counter: w.counter(), role: role, label: label}
}

func (w *weaver) ifStmt(n *ast.IfStmt, s *scope) {
	if w.entry {
		w.walk(n.Body, s)
		if n.Else != nil {
			w.walk(n.Else, s)
		}
		return
	}
	sr := w.newSite(s, n, n.If, canon("if", n.Init, "cond", n.Cond), w.parts(n.Cond.Pos(), n.Cond.End(), n.Cond))
	ft := w.outcome(manifest.RoleFallThrough, nil)
	taken := w.outcome(manifest.RoleTaken, nil)
	ft.routine = w.routineOf(n)
	owner := w.off(n.If)
	w.edit(w.off(n.Body.Lbrace)+1, owner, w.inc(ft.counter))
	ftSpec := outSpec{ft, []region{w.blockRegion(n.Body)}, w.leaves(n.Body.List, siteCtx{label: w.labelOf(n)})}
	takenSpec := outSpec{rec: taken}
	switch e := n.Else.(type) {
	case nil:
		w.edit(w.off(n.Body.Rbrace)+1, owner, " else {"+w.inc(taken.counter)+"}")
	case *ast.BlockStmt:
		w.edit(w.off(e.Lbrace)+1, owner, w.inc(taken.counter))
		takenSpec.regions = []region{w.blockRegion(e)}
		takenSpec.leaves = w.leaves(e.List, siteCtx{label: w.labelOf(n)})
	case *ast.IfStmt:
		w.edit(w.off(e.If), owner, "{"+w.inc(taken.counter))
		w.edit(w.off(e.End()), owner, "}")
		takenSpec.regions = []region{{w.off(e.If), w.off(e.End())}}
		takenSpec.leaves = w.leaves([]ast.Stmt{e}, siteCtx{label: w.labelOf(n)})
	}
	sr.outs = []*outRec{taken, ft}
	w.finishSite(s, n, sr, []outSpec{takenSpec, ftSpec}, takenSpec.leaves != ftSpec.leaves)
	w.push(s.fn, ft, func() { w.walk(n.Body, s) })
	if n.Else != nil {
		w.push(s.fn, taken, func() { w.walk(n.Else, s) })
	}
}

func (w *weaver) loop(st ast.Stmt, kw token.Pos, body *ast.BlockStmt, s, bodyScope *scope, cond []manifest.Part, fp string, post func()) {
	if w.entry {
		if post != nil {
			post()
		}
		w.walk(body, bodyScope)
		return
	}
	sr := w.newSite(s, st, kw, fp, cond)
	o := w.outcome(manifest.RoleLoopBody, nil)
	w.edit(w.off(body.Lbrace)+1, w.off(kw), w.inc(o.counter))
	sr.outs = []*outRec{o}
	w.finishSite(s, st, sr, []outSpec{{o, []region{w.blockRegion(body)}, false}}, false)
	if post != nil {
		post()
	}
	w.push(s.fn, o, func() { w.walk(body, bodyScope) })
}

type clauseInfo struct {
	colon token.Pos
	list  []ast.Expr
	body  []ast.Stmt
	deflt bool
}

func (w *weaver) switchStmt(n *ast.SwitchStmt, s *scope) {
	var cond []manifest.Part
	if n.Tag != nil {
		cond = w.parts(n.Tag.Pos(), n.Tag.End(), n.Tag)
	}
	var cl []clauseInfo
	for _, st := range n.Body.List {
		c := st.(*ast.CaseClause)
		cl = append(cl, clauseInfo{c.Colon, c.List, c.Body, c.List == nil})
	}
	w.clauses(n, s, n.Switch, n.Body, cl, canon("switch", n.Init, "tag", n.Tag), cond, false, nil)
}

func (w *weaver) typeSwitch(n *ast.TypeSwitchStmt, s *scope) {
	if n.Init != nil {
		w.walk(n.Init, s)
	}
	w.walk(n.Assign, s)
	var cl []clauseInfo
	for _, st := range n.Body.List {
		c := st.(*ast.CaseClause)
		cl = append(cl, clauseInfo{c.Colon, c.List, c.Body, c.List == nil})
	}
	w.clauses(n, s, n.Switch, n.Body, cl, canon("typeswitch", n.Init, "guard", n.Assign), w.parts(n.Assign.Pos(), n.Assign.End(), n.Assign), false, nil)
}

func (w *weaver) selectStmt(n *ast.SelectStmt, s *scope) {
	if len(n.Body.List) == 0 {
		return
	}
	var cl []clauseInfo
	comms := map[int]ast.Stmt{}
	for i, st := range n.Body.List {
		c := st.(*ast.CommClause)
		comms[i] = c.Comm
		cl = append(cl, clauseInfo{c.Colon, nil, c.Body, c.Comm == nil})
	}
	w.clauses(n, s, n.Select, n.Body, cl, canon("select"), nil, true, comms)
}

func (w *weaver) clauses(st ast.Stmt, s *scope, kw token.Pos, body *ast.BlockStmt, cl []clauseInfo, fp string, cond []manifest.Part, isSelect bool, comms map[int]ast.Stmt) {
	if w.entry {
		for i, c := range cl {
			for _, e := range c.list {
				w.walk(e, s)
			}
			if comm := comms[i]; comm != nil {
				w.walk(comm, s)
			}
			w.stmts(c.body, s)
		}
		return
	}
	sr := w.newSite(s, st, kw, fp, cond)
	owner := w.off(kw)
	var specs []outSpec
	hasDefault := false
	for i, c := range cl {
		role := manifest.RoleCase
		var label []manifest.Part
		switch {
		case c.deflt:
			role = manifest.RoleDefault
			hasDefault = true
		case isSelect:
			comm := comms[i]
			label = w.parts(comm.Pos(), comm.End(), comm)
		default:
			var lists [][]manifest.Part
			for _, e := range c.list {
				lists = append(lists, w.parts(e.Pos(), e.End(), e))
			}
			label = joinParts(lists)
		}
		o := w.outcome(role, label)
		w.edit(w.off(c.colon)+1, w.off(c.colon), w.inc(o.counter))
		sp := outSpec{o, nil, w.leaves(c.body, siteCtx{clause: true, label: w.labelOf(st)})}
		if len(c.body) > 0 {
			sp.regions = []region{{w.off(c.colon) + 1, w.off(c.body[len(c.body)-1].End())}}
		}
		specs = append(specs, sp)
	}
	var deflt *outSpec
	for i := range specs {
		if specs[i].rec.role == manifest.RoleDefault {
			deflt = &specs[i]
		}
	}
	var listed []outSpec
	for _, sp := range specs {
		if sp.rec.role != manifest.RoleDefault {
			listed = append(listed, sp)
		}
	}
	if deflt != nil {
		listed = append(listed, *deflt)
	}
	if !hasDefault && !isSelect {
		o := w.outcome(manifest.RoleDefault, nil)
		sep := ""
		if len(cl) > 0 {
			sep = ";"
		}
		w.edit(w.off(body.Rbrace), owner, sep+"default:"+w.inc(o.counter))
		listed = append(listed, outSpec{rec: o})
	}
	for _, sp := range listed {
		sr.outs = append(sr.outs, sp.rec)
	}
	nonLeaving := 0
	for _, sp := range listed {
		if !sp.leaves {
			nonLeaving++
		}
	}
	w.finishSite(s, st, sr, listed, (hasDefault || isSelect) && len(listed) > 1 && nonLeaving == 1)
	for i, c := range cl {
		rec := specs[i].rec
		for _, e := range c.list {
			w.walk(e, s)
		}
		if comm := comms[i]; comm != nil {
			w.walk(comm, s)
		}
		w.push(s.fn, rec, func() { w.stmts(c.body, s) })
	}
}

func joinParts(lists [][]manifest.Part) []manifest.Part {
	var out []manifest.Part
	for i, l := range lists {
		if i > 0 {
			out = append(out, manifest.Part{Kind: manifest.PartCode, Text: ", "})
		}
		out = append(out, l...)
	}
	return normalize(out)
}

func (w *weaver) leaves(list []ast.Stmt, own siteCtx) bool {
	var last ast.Stmt
	for i := len(list) - 1; i >= 0; i-- {
		if _, ok := list[i].(*ast.EmptyStmt); !ok {
			last = list[i]
			break
		}
	}
	switch st := last.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		return w.isBuiltinCall(st.X, "panic")
	case *ast.BranchStmt:
		switch st.Tok {
		case token.GOTO, token.CONTINUE:
			return true
		case token.BREAK:
			if st.Label != nil {
				return st.Label.Name != own.label
			}
			return !own.clause
		}
	case *ast.IfStmt:
		if st.Else == nil || !w.leaves(st.Body.List, own) {
			return false
		}
		if e, ok := st.Else.(*ast.BlockStmt); ok {
			return w.leaves(e.List, own)
		}
		return w.leaves([]ast.Stmt{st.Else}, own)
	}
	return false
}

type siteCtx struct {
	clause bool
	label  string
}

func (w *weaver) labelOf(st ast.Stmt) string {
	if pl, ok := w.place[st]; ok {
		if l, ok := pl.list[pl.i].(*ast.LabeledStmt); ok {
			return l.Label.Name
		}
	}
	return ""
}

func (w *weaver) isBuiltinCall(e ast.Expr, name string) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	_, ok = w.info.Uses[id].(*types.Builtin)
	return ok
}

func (w *weaver) routineOf(n *ast.IfStmt) manifest.Routine {
	be, ok := ast.Unparen(n.Cond).(*ast.BinaryExpr)
	if !ok || be.Op != token.NEQ {
		return manifest.RoutineNone
	}
	x, y := ast.Unparen(be.X), ast.Unparen(be.Y)
	if w.info.Types[x].IsNil() {
		x, y = y, x
	}
	if !w.info.Types[y].IsNil() {
		return manifest.RoutineNone
	}
	id, ok := x.(*ast.Ident)
	if !ok || !types.Identical(w.info.TypeOf(id), types.Universe.Lookup("error").Type()) {
		return manifest.RoutineNone
	}
	obj := w.objectOf(id)
	if obj == nil || len(n.Body.List) != 1 {
		return manifest.RoutineNone
	}
	switch st := n.Body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(st.Results) == 0 || !w.passes(st.Results[len(st.Results)-1], obj) {
			return manifest.RoutineNone
		}
		for _, r := range st.Results[:len(st.Results)-1] {
			r = ast.Unparen(r)
			tv := w.info.Types[r]
			_, ident := r.(*ast.Ident)
			lit, isLit := r.(*ast.CompositeLit)
			if !(tv.IsNil() || tv.Value != nil || (isLit && len(lit.Elts) == 0) || ident) {
				return manifest.RoutineNone
			}
		}
		return manifest.RoutineErrorReturn
	case *ast.ExprStmt:
		if !w.isBuiltinCall(st.X, "panic") {
			return manifest.RoutineNone
		}
		call := ast.Unparen(st.X).(*ast.CallExpr)
		for _, a := range call.Args {
			if w.passes(a, obj) {
				return manifest.RoutineThrowOnly
			}
		}
	}
	return manifest.RoutineNone
}

func (w *weaver) objectOf(id *ast.Ident) types.Object {
	if o := w.info.Uses[id]; o != nil {
		return o
	}
	return w.info.Defs[id]
}

func (w *weaver) passes(e ast.Expr, obj types.Object) bool {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		return w.objectOf(id) == obj
	}
	if call, ok := e.(*ast.CallExpr); ok {
		for _, a := range call.Args {
			if id, ok := ast.Unparen(a).(*ast.Ident); ok && w.objectOf(id) == obj {
				return true
			}
		}
	}
	return false
}

func canon(items ...any) string {
	var b strings.Builder
	for _, it := range items {
		switch v := it.(type) {
		case string:
			b.WriteString("<" + strconv.Quote(v) + ">")
		case nil:
			b.WriteString("-")
		case ast.Node:
			ast.Inspect(v, func(n ast.Node) bool {
				switch n := n.(type) {
				case nil:
					b.WriteByte(')')
					return true
				case *ast.Comment, *ast.CommentGroup:
					return false
				case *ast.Ident:
					fmt.Fprintf(&b, "(Ident %q", n.Name)
				case *ast.BasicLit:
					fmt.Fprintf(&b, "(BasicLit %s %q", n.Kind, n.Value)
				case *ast.BinaryExpr:
					fmt.Fprintf(&b, "(Binary %s", n.Op)
				case *ast.UnaryExpr:
					fmt.Fprintf(&b, "(Unary %s", n.Op)
				case *ast.AssignStmt:
					fmt.Fprintf(&b, "(Assign %s", n.Tok)
				case *ast.IncDecStmt:
					fmt.Fprintf(&b, "(IncDec %s", n.Tok)
				case *ast.BranchStmt:
					fmt.Fprintf(&b, "(Branch %s", n.Tok)
				case *ast.RangeStmt:
					fmt.Fprintf(&b, "(Range %s", n.Tok)
				case *ast.GenDecl:
					fmt.Fprintf(&b, "(GenDecl %s", n.Tok)
				case *ast.ChanType:
					fmt.Fprintf(&b, "(ChanType %d", n.Dir)
				case *ast.SliceExpr:
					fmt.Fprintf(&b, "(SliceExpr %v", n.Slice3)
				default:
					fmt.Fprintf(&b, "(%T", n)
				}
				return true
			})
		}
	}
	return b.String()
}

func (w *weaver) parts(start, end token.Pos, root ast.Node) []manifest.Part {
	type span struct {
		s, e int
		kind manifest.PartKind
		text string
	}
	var spans []span
	var funcs []span
	ast.Inspect(root, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			sp := span{s: w.off(n.Pos()), e: w.off(n.End()), kind: manifest.PartPlaceholder}
			spans = append(spans, sp)
			funcs = append(funcs, sp)
			return false
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				text, err := strconv.Unquote(n.Value)
				if err != nil {
					return true
				}
				text = strings.ToValidUTF8(text, "\uFFFD")
				spans = append(spans, span{s: w.off(n.Pos()), e: w.off(n.End()), kind: manifest.PartStringLiteral, text: text})
			}
		}
		return true
	})
	lo, hi := w.off(start), w.off(end)
	for _, g := range w.file.Comments {
		for _, c := range g.List {
			cs, ce := w.off(c.Pos()), w.off(c.End())
			if cs < lo || ce > hi {
				continue
			}
			inside := false
			for _, f := range funcs {
				if cs >= f.s && ce <= f.e {
					inside = true
				}
			}
			if !inside {
				spans = append(spans, span{s: cs, e: ce, kind: manifest.PartCode, text: " "})
			}
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return a.s - b.s })
	var out []manifest.Part
	code := func(s string) {
		if s != "" {
			out = append(out, manifest.Part{Kind: manifest.PartCode, Text: s})
		}
	}
	pos := lo
	for _, sp := range spans {
		if sp.s < pos {
			continue
		}
		code(string(w.src[pos:sp.s]))
		if sp.kind == manifest.PartCode {
			code(sp.text)
		} else {
			out = append(out, manifest.Part{Kind: sp.kind, Text: sp.text})
		}
		pos = sp.e
	}
	code(string(w.src[pos:hi]))
	return normalize(out)
}

func normalize(in []manifest.Part) []manifest.Part {
	var out []manifest.Part
	for _, p := range in {
		if n := len(out); n > 0 && p.Kind == manifest.PartCode && out[n-1].Kind == manifest.PartCode {
			out[n-1].Text += p.Text
			continue
		}
		out = append(out, p)
	}
	for i := range out {
		if out[i].Kind == manifest.PartCode {
			out[i].Text = collapse(out[i].Text)
		}
	}
	if len(out) > 0 && out[0].Kind == manifest.PartCode {
		out[0].Text = strings.TrimLeft(out[0].Text, " ")
	}
	if n := len(out); n > 0 && out[n-1].Kind == manifest.PartCode {
		out[n-1].Text = strings.TrimRight(out[n-1].Text, " ")
	}
	out = slices.DeleteFunc(out, func(p manifest.Part) bool { return p.Kind == manifest.PartCode && p.Text == "" })
	if !slices.ContainsFunc(out, func(p manifest.Part) bool { return p.Kind != manifest.PartPlaceholder }) {
		return nil
	}
	return out
}

func collapse(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

type fileLine struct {
	file string
	line int
}

type fileToks struct {
	offs    []int
	lines   []fileLine
	perLine map[fileLine]int
}

func (w *weaver) fileToks() *fileToks {
	if t, ok := w.toks[w.cur]; ok {
		return t
	}
	if w.toks == nil {
		w.toks = map[int]*fileToks{}
	}
	t := &fileToks{perLine: map[fileLine]int{}}
	fs := token.NewFileSet()
	f := fs.AddFile("", -1, len(w.src))
	orig := w.o.Fset.File(w.file.Pos())
	var sc scanner.Scanner
	sc.Init(f, w.src, nil, 0)
	for {
		pos, tok, _ := sc.Scan()
		if tok == token.EOF {
			break
		}
		switch tok {
		case token.LBRACE, token.RBRACE, token.SEMICOLON, token.ELSE:
			continue
		}
		off := f.Offset(pos)
		p := w.position(orig.Pos(off))
		fl := fileLine{filepath.Base(p.Filename), p.Line}
		t.offs = append(t.offs, off)
		t.lines = append(t.lines, fl)
		t.perLine[fl]++
	}
	w.toks[w.cur] = t
	return t
}

func (w *weaver) lineRanges(regions []region) (guarded, partly []manifest.LineRange) {
	if len(regions) == 0 {
		return nil, nil
	}
	t := w.fileToks()
	in := map[fileLine]int{}
	for _, r := range regions {
		i := sort.SearchInts(t.offs, r[0])
		for ; i < len(t.offs) && t.offs[i] < r[1]; i++ {
			in[t.lines[i]]++
		}
	}
	var gl, pl []fileLine
	for line, n := range in {
		if n == t.perLine[line] {
			gl = append(gl, line)
		} else {
			pl = append(pl, line)
		}
	}
	return ranges(gl), ranges(pl)
}

func ranges(lines []fileLine) []manifest.LineRange {
	slices.SortFunc(lines, func(a, b fileLine) int {
		if a.file != b.file {
			return strings.Compare(a.file, b.file)
		}
		return a.line - b.line
	})
	var out []manifest.LineRange
	for _, l := range lines {
		if n := len(out); n > 0 && out[n-1].File == l.file && out[n-1].Last+1 == l.line {
			out[n-1].Last = l.line
			continue
		}
		out = append(out, manifest.LineRange{File: l.file, First: l.line, Last: l.line})
	}
	return out
}

func digest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func partsText(ps []manifest.Part) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "%d:%d:%s;", p.Kind, len(p.Text), p.Text)
	}
	return b.String()
}

func (w *weaver) finishSites() {
	for ci := range w.m.Classes {
		class := &w.m.Classes[ci]
		si, bi := 0, 0
		for _, fn := range w.fns[ci] {
			slices.SortStableFunc(fn.sites, func(a, b *siteRec) int { return a.off - b.off })
			for _, sr := range fn.sites {
				for _, o := range sr.outs {
					o.branch = bi
					bi++
				}
			}
		}
		for pi := range class.Probes {
			pr := &class.Probes[pi]
			fn := w.fns[ci][pi]
			seen := map[string]int{}
			for _, sr := range fn.sites {
				seen[sr.fp]++
			}
			for _, sr := range fn.sites {
				st := manifest.Site{Index: si, Line: sr.line, Guard: -1, Condition: sr.cond}
				si++
				if sr.guard != nil {
					st.Guard = sr.guard.branch
				}
				base := []string{class.Name, pr.Method, pr.Descriptor, sr.fp}
				unique := seen[sr.fp] == 1
				if unique {
					st.Key = digest(base...)
				}
				keys := map[string]int{}
				for _, o := range sr.outs {
					o.key = digest(append(slices.Clone(base), strconv.Itoa(int(o.role)), partsText(o.label))...)
					keys[o.key]++
					if keys[o.key] > 1 {
						unique = false
					}
				}
				if !unique {
					st.Key = ""
				}
				for _, o := range sr.outs {
					key := o.key
					if !unique {
						key = ""
					}
					st.Outcomes = append(st.Outcomes, manifest.Outcome{
						Counter: o.counter, Branch: o.branch, Role: o.role, Key: key, Label: o.label,
						Routine: o.routine, Guarded: o.guarded, Partly: o.partly,
					})
				}
				pr.Sites = append(pr.Sites, st)
			}
		}
	}
}
