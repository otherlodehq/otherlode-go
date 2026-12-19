// Package chiweave edits the files of chi that the go command hands the
// compiler, so a chi router declares and counts its routes.
package chiweave

import (
	"bytes"
	"embed"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/fwweave"
)

// Path is the import path of chi v5, and Path1 is the import path of chi
// before v5.
const (
	Path  = "github.com/go-chi/chi/v5"
	Path1 = "github.com/go-chi/chi"
)

const (
	oldSet      = "v5.0.0"
	oldReleases = "1.5.2 to 1.5.5"
)

//go:embed golden
var golden embed.FS

//go:embed seam_types.go.txt seam_capture.go.txt seam_table.go.txt glue.go.txt race.go.txt stamp.go.txt
var sources embed.FS

// Input is one compile of chi.
type Input struct {
	// Args are the compiler's arguments, and Files the indexes of its
	// .go arguments.
	Args  []string
	Files []int
	Race  bool
	// Path is the import path being compiled, Path or Path1. Empty means Path.
	Path string
	// Imports reports whether the compile's import configuration lists a package.
	Imports func(path string) bool
	// Dir holds the files the weave writes.
	Dir string
}

// Result is the compile's arguments after the weave. Reason says why chi
// was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

var addedImports = []string{"net/http", "strings", "sync"}

var read = []string{
	"type Mux", "type node", "type nodes", "type endpoint", "type endpoints", "type Context", "type ChainHandler", "type methodTyp",
	"const mSTUB", "var mALL", "var methodMap",
	"func NewMux", "func NewRouter", "func Chain", "func chain", "func setPathValue", "func setPattern",
	"Middlewares.Handler", "Middlewares.HandlerFunc",
	"Mux.With", "Mux.Group", "Mux.Mount", "Mux.ServeHTTP", "Mux.handle", "Mux.routeHTTP", "Mux.Find", "Mux.Match",
	"Mux.Handle", "Mux.HandleFunc", "Mux.Method", "Mux.MethodFunc", "Mux.Connect", "Mux.Delete", "Mux.Get", "Mux.Head",
	"Mux.Options", "Mux.Patch", "Mux.Post", "Mux.Put", "Mux.Query", "Mux.Trace",
	"node.InsertRoute", "node.setEndpoint", "node.FindRoute", "node.findRoute", "endpoints.Value",
}

var registration = map[string]bool{
	"Mux.handle": true, "node.InsertRoute": true, "node.setEndpoint": true, "endpoints.Value": true,
	"node.FindRoute": true, "node.findRoute": true,
}

type shape struct {
	pool string
}

const (
	anyPool   = "mux.pool.New = func() any {\n"
	emptyPool = "mux.pool.New = func() interface{} {\n"
)

var shapes = map[string]shape{
	"v5.0.0":         {emptyPool},
	"v5.0.1":         {emptyPool},
	"v5.0.2-v5.0.7":  {emptyPool},
	"v5.0.8":         {emptyPool},
	"v5.0.9-v5.0.10": {emptyPool},
	"v5.0.11":        {emptyPool},
	"v5.0.12":        {emptyPool},
	"v5.0.13-v5.1.0": {emptyPool},
	"v5.2.0-v5.2.1":  {emptyPool},
	"v5.2.2":         {emptyPool},
	"v5.2.3":         {emptyPool},
	"v5.2.4-v5.2.5":  {emptyPool},
	"v5.3.0":         {emptyPool},
	"v5.3.1":         {emptyPool},
	"v5.3.2":         {emptyPool},
	"v5.4.0-v5.5.0":  {anyPool},
}

type edit struct {
	decl, anchor string
	text         string
	count        int
}

const mark = "§"

func edits(s shape, race bool) []edit {
	slot := "rctx.otherlodeSlot = h.otherlodeSlot; "
	hit := "otherlodeHits[rctx.otherlodeSlot]++; "
	late := " if mx.otherlodeState == nil { otherlodeLate(mx, rctx) };"
	if race {
		slot = "rctx.otherlodeSlot = otherlodeSlotOf(h); "
		hit = "otherlodeHit(rctx.otherlodeSlot); "
		late = " if otherlodeUnseen(mx) { otherlodeLate(mx, rctx) };"
	}
	return []edit{
		{"type endpoint", "handler http.Handler\n", "; otherlodeSlot int32; otherlodeInfo *otherlodeEp", 1},
		{"type Context", "parentCtx context.Context\n", "; otherlodeSlot int32", 1},
		{"type Mux", "inline bool\n", "; otherlodeState *otherlodeMux; otherlodeMount *otherlodePending; otherlodeTree sync.Mutex", 1},
		{"func NewMux", s.pool, " otherlodeDeclare(mux);", 1},
		{"Mux.ServeHTTP", "if rctx != nil {\n", late, 1},
		{"Mux.Mount", "func (mx *Mux) Mount(pattern string, handler http.Handler) {\n", " defer otherlodeMountEnd(mx);", 1},
		{"Mux.Mount", mark + "mountHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {\n", "otherlodeMountSet(mx, pattern, handler); ", 1},
		{"Mux.Mount", mark + "n.subroutes = subroutes\n", "otherlodeTreeLock(mx); defer otherlodeTreeUnlock(mx); ", 1},
		{"Mux.handle", mark + "return mx.tree.InsertRoute(method, pattern, h)\n", "otherlodeR := otherlodeBegin(mx, method, pattern, handler); defer otherlodeEnd(&otherlodeR); ", 1},
		{"Mux.handle", "return " + mark + "mx.tree.InsertRoute(method, pattern, h)\n", "otherlodeAfter(&otherlodeR, ", 1},
		{"Mux.handle", "return mx.tree.InsertRoute(method, pattern, h)" + mark + "\n", ")", 1},
		{"Mux.routeHTTP", mark + "h.ServeHTTP(w, r)\n", hit, 1},
		{"node.findRoute", mark + "return xn\n", slot, 2},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven chi, or with a stamp file alone and the reason when chi cannot
// be woven.
func Weave(in Input) (Result, error) {
	reason, set, edited, err := plan(in)
	if err != nil {
		return Result{}, err
	}
	if reason != "" {
		return stamp(in, reason)
	}
	out := slices.Clone(in.Args)
	for i, p := range edited {
		out[i] = p
	}
	added, err := addedFiles(in, set)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(out, added...)}, nil
}

type located struct {
	file int
	span [2]int
}

func plan(in Input) (reason, set string, edited map[int]string, err error) {
	for _, i := range in.Files {
		if strings.HasSuffix(in.Args[i], ".cover.go") {
			return "chi was compiled in a cover build, which rewrites its files", "", nil, nil
		}
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "chi does not import " + p + " in this build", "", nil, nil
		}
	}
	srcs := make([][]byte, len(in.Files))
	decls := map[string]located{}
	twice := map[string]bool{}
	for n, i := range in.Files {
		name := in.Args[i]
		if srcs[n], err = os.ReadFile(name); err != nil {
			return "", "", nil, err
		}
		ds, perr := fwweave.Declarations(name, srcs[n])
		if perr != nil {
			return "chi " + filepath.Base(name) + " does not parse: " + perr.Error(), "", nil, nil
		}
		for k, span := range ds {
			if _, dup := decls[k]; dup {
				twice[k] = true
			}
			decls[k] = located{n, span}
		}
	}
	for _, k := range read {
		if twice[k] {
			return "chi declares " + k + " twice", "", nil, nil
		}
	}
	only := ""
	if in.Path == Path1 {
		only = oldSet
	}
	set, reason = matchSet(srcs, decls, only)
	if reason != "" {
		return reason, "", nil, nil
	}
	s, ok := shapes[set]
	if !ok {
		return "otherlode-go has no edits for chi " + set, "", nil, nil
	}
	ins, planned, reason := placeEdits(s, in.Race, srcs, decls)
	if reason != "" {
		return reason, "", nil, nil
	}
	if _, _, reason := analyze(in, srcs, planned, set); reason != "" {
		return reason, "", nil, nil
	}
	edited = map[int]string{}
	for n, list := range ins {
		i := in.Files[n]
		out, err := fwweave.Splice(in.Args[i], srcs[n], list)
		if err != nil {
			return "", "", nil, err
		}
		p := filepath.Join(in.Dir, "otherlode_chi_"+strconv.Itoa(n)+"_"+filepath.Base(in.Args[i]))
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", "", nil, err
		}
		edited[i] = p
	}
	return "", set, edited, nil
}

func placeEdits(s shape, race bool, srcs [][]byte, decls map[string]located) (ins map[int][]fwweave.Insertion, planned map[int][]int, reason string) {
	ins, planned = map[int][]fwweave.Insertion{}, map[int][]int{}
	for _, e := range edits(s, race) {
		l, ok := decls[e.decl]
		if !ok {
			return nil, nil, "chi has no " + e.decl
		}
		anchor, at := e.anchor, len(e.anchor)-1
		if i := strings.Index(anchor, mark); i >= 0 {
			anchor, at = strings.Replace(anchor, mark, "", 1), i
		}
		body := string(srcs[l.file][l.span[0]:l.span[1]])
		if strings.Count(body, anchor) != e.count {
			return nil, nil, "chi " + e.decl + " has no single place for the edit"
		}
		for from := 0; ; {
			i := strings.Index(body[from:], anchor)
			if i < 0 {
				break
			}
			off := l.span[0] + from + i + at
			ins[l.file] = append(ins[l.file], fwweave.Insertion{Off: off, Text: e.text})
			planned[l.file] = append(planned[l.file], off)
			from += i + len(anchor)
		}
	}
	return ins, planned, ""
}

func matchSet(srcs [][]byte, decls map[string]located, only string) (set, reason string) {
	sets, err := golden.ReadDir("golden")
	if err != nil {
		return "", "otherlode-go holds no chi source"
	}
	best, bestMiss := "", 1<<30
	for _, s := range sets {
		if !s.IsDir() || only != "" && s.Name() != only {
			continue
		}
		miss, first, name := 0, "", s.Name()
		if only != "" {
			name = oldReleases
		}
		for _, k := range read {
			want, err := golden.ReadFile("golden/" + s.Name() + "/" + fwweave.GoldenName(k))
			l, ok := decls[k]
			switch {
			case err != nil && ok:
				if miss == 0 {
					first = "chi declares " + k + ", which otherlode-go did not read in chi " + name
				}
				miss++
			case err == nil && !ok:
				if miss == 0 {
					first = "chi has no " + k + ", which otherlode-go read in chi " + name
				}
				miss++
			case err == nil && !bytes.Equal(srcs[l.file][l.span[0]:l.span[1]], want):
				if miss == 0 {
					first = fmt.Sprintf("the body of %s in chi does not match the one otherlode-go read for chi %s", k, name)
				}
				miss++
			}
		}
		if miss == 0 {
			return s.Name(), ""
		}
		if miss < bestMiss {
			best, bestMiss = first, miss
		}
	}
	if best == "" {
		return "", "otherlode-go holds no chi source"
	}
	return "", best
}

func analyze(in Input, srcs [][]byte, planned map[int][]int, set string) (callers, sites []string, reason string) {
	fset := token.NewFileSet()
	var files []*ast.File
	for n, i := range in.Files {
		f, err := parser.ParseFile(fset, in.Args[i], srcs[n], parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, "chi " + filepath.Base(in.Args[i]) + " does not parse: " + err.Error()
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: fwweave.FakeImporter{}, Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check("chi", fset, files, info)
	if pkg == nil {
		return nil, nil, "chi does not type-check"
	}
	named := map[string]*types.TypeName{}
	for _, n := range []string{"Mux", "node", "endpoint", "endpoints"} {
		tn, ok := pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok {
			return nil, nil, "chi declares no type " + n
		}
		named[n] = tn
	}
	isNamed := func(t types.Type, name string) bool {
		if t == nil {
			return false
		}
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		nt, ok := t.(*types.Named)
		return ok && nt.Obj() == named[name]
	}
	isEP := func(t types.Type) bool { return isNamed(t, "endpoint") }
	isValue := func(t types.Type) bool { _, p := t.(*types.Pointer); return !p }
	unknown := func(t types.Type) bool { return t == nil || t == types.Typ[types.Invalid] }
	line := func(file int, from, to int) (int, int) {
		src := srcs[file]
		start := bytes.LastIndexByte(src[:from], '\n') + 1
		end := bytes.IndexByte(src[to:], '\n')
		if end < 0 {
			return start, len(src)
		}
		return start, to + end
	}
	for n, f := range files {
		off := func(p token.Pos) int { return fset.Position(p).Offset }
		covered := func(from, to token.Pos) bool {
			a, b := line(n, off(from), off(to))
			return slices.ContainsFunc(planned[n], func(o int) bool { return o >= a && o <= b })
		}
		for _, d := range f.Decls {
			where := "a declaration outside a function"
			if fd, ok := d.(*ast.FuncDecl); ok {
				where = fwweave.MethodName(fd)
			}
			var failed string
			fail := func(what string) {
				if failed == "" {
					failed = fmt.Sprintf("chi %s %s with no edit, so a route could count into no slot", where, what)
				}
			}
			recursive := map[types.Object]bool{}
			var stack []ast.Node
			ast.Inspect(d, func(x ast.Node) bool {
				if x == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				var parent ast.Node
				if len(stack) > 0 {
					parent = stack[len(stack)-1]
				}
				stack = append(stack, x)
				switch x := x.(type) {
				case *ast.Ident:
					fn, ok := info.Uses[x].(*types.Func)
					if !ok {
						break
					}
					sig, ok := fn.Type().(*types.Signature)
					if !ok || sig.Recv() == nil {
						break
					}
					rt := sig.Recv().Type()
					if p, ok := rt.(*types.Pointer); ok {
						rt = p.Elem()
					}
					if nt, ok := rt.(*types.Named); ok && named[nt.Obj().Name()] == nt.Obj() {
						callee := nt.Obj().Name() + "." + fn.Name()
						if registration[callee] {
							callers = append(callers, callee+" <- "+where)
						}
					}
				case *ast.AssignStmt:
					for i, l := range x.Lhs {
						if id, ok := l.(*ast.Ident); ok && where == "node.findRoute" && x.Tok == token.DEFINE && len(x.Rhs) == len(x.Lhs) && callsFindRoute(x.Rhs[i]) {
							recursive[info.Defs[id]] = true
						}
						sel, ok := l.(*ast.SelectorExpr)
						if !ok {
							continue
						}
						t := info.Types[sel.X].Type
						switch {
						case sel.Sel.Name == "handler" && isEP(t) && !covered(x.Pos(), x.End()):
							switch {
							case stubWrite(sel.X):
								sites = append(sites, "stub write <- "+where)
							case where != "node.setEndpoint":
								fail("stores the handler of an endpoint")
							}
						case sel.Sel.Name == "handler" && unknown(t) && !covered(x.Pos(), x.End()):
							sites = append(sites, "unresolved handler assignment <- "+where)
						case sel.Sel.Name == "New" && isPoolNew(sel) && !covered(x.Pos(), x.End()):
							fail("sets the pool of routing contexts")
						case sel.Sel.Name == "New" && isPoolNew(sel):
							sites = append(sites, "pool <- "+where)
						}
					}
				case *ast.ReturnStmt:
					if where != "node.findRoute" || len(x.Results) != 1 {
						break
					}
					switch r := x.Results[0].(type) {
					case *ast.Ident:
						if r.Name == "nil" || recursive[info.Uses[r]] {
							break
						}
						if !covered(x.Pos(), x.End()) {
							fail("returns a node")
						}
					case *ast.CallExpr:
						if !callsFindRoute(r) && !covered(x.Pos(), x.End()) {
							fail("returns a node")
						}
					default:
						if !covered(x.Pos(), x.End()) {
							fail("returns a node")
						}
					}
				case *ast.CompositeLit:
					t := info.Types[x].Type
					if isNamed(t, "Mux") {
						sites = append(sites, "Mux literal <- "+where)
					}
					if !isEP(t) {
						break
					}
					withHandler := false
					for _, e := range x.Elts {
						kv, ok := e.(*ast.KeyValueExpr)
						if !ok {
							withHandler = true
							continue
						}
						if id, isID := kv.Key.(*ast.Ident); isID && id.Name == "handler" {
							withHandler = true
						}
					}
					switch {
					case len(x.Elts) == 0:
						sites = append(sites, "empty literal <- "+where)
					case !withHandler:
						sites = append(sites, "literal without a handler <- "+where)
					default:
						fail("builds an endpoint with a handler")
					}
				}
				if e, ok := x.(ast.Expr); ok {
					tv := info.Types[e]
					if _, lit := x.(*ast.CompositeLit); !lit && tv.IsValue() && tv.Type != nil && isEP(tv.Type) && isValue(tv.Type) {
						copyHere := true
						switch p := parent.(type) {
						case *ast.SelectorExpr:
							copyHere = p.X != e
						case *ast.UnaryExpr:
							copyHere = p.Op != token.AND
						case *ast.AssignStmt:
							copyHere = !slices.Contains(p.Lhs, e)
						}
						if copyHere {
							sites = append(sites, "copy <- "+where)
						}
					}
				}
				return true
			})
			if failed != "" {
				return nil, nil, failed
			}
		}
	}
	slices.Sort(callers)
	callers = slices.Compact(callers)
	slices.Sort(sites)
	sites = slices.Compact(sites)
	if set == "" {
		return callers, sites, ""
	}
	return callers, sites, compare(set, callers, sites)
}

func callsFindRoute(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "findRoute"
}

func stubWrite(x ast.Expr) bool {
	call, ok := x.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	id, ok := call.Args[0].(*ast.Ident)
	return ok && id.Name == "mSTUB"
}

func isPoolNew(sel *ast.SelectorExpr) bool {
	inner, ok := sel.X.(*ast.SelectorExpr)
	return ok && inner.Sel.Name == "pool"
}

func lines(name, set string) ([]string, bool) {
	b, err := golden.ReadFile("golden/" + set + "/" + name)
	if err != nil {
		return nil, false
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil, true
	}
	return strings.Split(s, "\n"), true
}

func compare(set string, callers, sites []string) string {
	known, ok := lines("callers.txt", set)
	if !ok {
		return "otherlode-go holds no list of chi's registration and lookup callers"
	}
	for _, c := range callers {
		if !slices.Contains(known, c) {
			callee, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("%s is called from %s, which otherlode-go did not read", callee, from)
		}
	}
	for _, k := range known {
		if !slices.Contains(callers, k) {
			callee, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("%s is no longer called from %s", callee, from)
		}
	}
	listed, ok := lines("sites.txt", set)
	if !ok {
		return "otherlode-go holds no list of chi's endpoint sites"
	}
	for _, c := range sites {
		if !slices.Contains(listed, c) {
			what, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("chi %s has an endpoint site (%s), which otherlode-go did not read", from, what)
		}
	}
	for _, k := range listed {
		if !slices.Contains(sites, k) {
			what, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("chi %s has no endpoint site (%s) any more", from, what)
		}
	}
	return ""
}

func asChi(file string) ([]byte, error) {
	b, err := sources.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return bytes.Replace(b, []byte("package seam\n"), []byte("package chi\n"), 1), nil
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input, _ string) ([]string, error) {
	var out []string
	files := []struct{ from, to string }{
		{"seam_types.go.txt", "otherlode_chi_types.go"},
		{"seam_capture.go.txt", "otherlode_chi_capture.go"},
		{"seam_table.go.txt", "otherlode_chi_table.go"},
	}
	for _, f := range files {
		b, err := asChi(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	glue := []struct{ from, to string }{{"glue.go.txt", "otherlode_chi_glue.go"}}
	if in.Race {
		glue = append(glue, struct{ from, to string }{"race.go.txt", "otherlode_chi_race.go"})
	}
	for _, f := range glue {
		b, err := sources.ReadFile(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Stamp returns the compile's arguments with a stamp file alone, which
// declares chi's seam data empty and gives the reason.
func Stamp(in Input, reason string) (Result, error) { return stamp(in, reason) }

func stamp(in Input, reason string) (Result, error) {
	src, err := asChi("seam_types.go.txt")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_chi_types.go", src)
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_chi_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
