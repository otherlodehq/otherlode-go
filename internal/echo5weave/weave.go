// Package echo5weave edits the files of echo v5 that the go command hands
// the compiler, so an echo router declares and counts its routes.
package echo5weave

import (
	"bytes"
	"embed"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/httpweave"
)

// Path is the import path of the package this weave edits.
const Path = "github.com/labstack/echo/v5"

//go:embed golden
var golden embed.FS

//go:embed seam/identity.go glue.go.txt race.go.txt stamp.go.txt
var sources embed.FS

// Input is one compile of echo.
type Input struct {
	// Args are the compiler's arguments, and Files the indexes of its
	// .go arguments.
	Args  []string
	Files []int
	Race  bool
	// Imports reports whether the compile's import configuration lists a package.
	Imports func(path string) bool
	// Dir holds the files the weave writes.
	Dir string
}

// Result is the compile's arguments after the weave. Reason says why echo
// was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

var addedImports = []string{"reflect", "runtime", "strings", "sync"}

var read = []string{
	"type DefaultRouter", "type routeMethod", "type routeMethods", "type node",
	"DefaultRouter.Add", "DefaultRouter.insert", "DefaultRouter.Remove", "DefaultRouter.Route",
	"node.setHandler", "routeMethods.set", "routeMethods.find",
	"Echo.add", "Echo.AddRoute", "Echo.Add", "Echo.RouteNotFound", "Echo.ServeHTTP", "Echo.serveHTTP", "Echo.buildRouterChains",
	"Group.Add", "Group.AddRoute", "Group.Use", "Group.RouteNotFound",
	"func New", "func NewWithConfig", "concurrentRouter.Add", "concurrentRouter.Route", "type concurrentRouter",
	"func parseRoutePath", "func walkRoutePath", "func isEscapedColon", "func isInlineVerb",
}

var registration = map[string]bool{
	"Echo.add": true, "Router.Add": true, "DefaultRouter.Add": true, "DefaultRouter.insert": true, "node.setHandler": true,
	"routeMethods.set": true, "Router.Route": true, "DefaultRouter.Route": true, "concurrentRouter.Add": true, "concurrentRouter.Route": true,
}

type shape struct {
	literal  string
	literals int
	find     string
}

const (
	narrow = "handler:      h,\n"
	wide   = "handler:            h,\n"
)

var shapes = map[string]shape{
	"v5.0.0-v5.0.2": {narrow, 3, "method, false"},
	"v5.0.3-v5.0.4": {narrow, 3, "method, false"},
	"v5.1.0":        {narrow, 3, "method, false"},
	"v5.1.1":        {narrow, 3, "method, false"},
	"v5.2.0":        {narrow, 3, "method, false"},
	"v5.2.1":        {narrow, 3, "method, false"},
	"v5.3.0":        {wide, 3, "method, false, false"},
	"v5.3.1":        {wide, 3, "method, false, false"},
	"v5.4.0":        {wide, 3, "method, false, false"},
	"v5.4.1-v5.4.2": {wide, 1, "method, false, false"},
	"v5.4.3-v5.4.7": {wide, 1, "method, false, false"},
	"v5.5.0":        {wide, 1, "method, false, false"},
}

type edit struct {
	decl, anchor string
	text         string
	count        int
}

func edits(s shape, race bool) []edit {
	hit := "otherlodeHits[matchedRouteMethod.otherlodeSlot]++"
	if race {
		hit = "otherlodeHit(matchedRouteMethod.otherlodeSlot)"
	}
	begin := "; otherlodeS := otherlodeBegin(route.Method, route.Path, route.Handler, otherlodeNone); defer otherlodeEnd(otherlodeTracks(route.Method))"
	return []edit{
		{"type routeMethod", "HandlerFunc\n", "; otherlodeSlot int32", 1},
		{"DefaultRouter.Add", "func (r *DefaultRouter) Add(route Route) (RouteInfo, error) {\n", " otherlodeNone := route.Handler == nil", 1},
		{"DefaultRouter.Add", "h := applyMiddleware(route.Handler, route.Middlewares...)\n", begin, 1},
		{"DefaultRouter.Add", s.literal, " otherlodeSlot: otherlodeS,", s.literals},
		{"node.setHandler", "func (n *node) setHandler(method string, r *routeMethod) {\n", " otherlodeStore(n, method, r)", 1},
		{"DefaultRouter.Route", "if matchedRouteMethod != nil {\n\t\trHandler = matchedRouteMethod.handler\n", "; " + hit, 1},
		{"DefaultRouter.Route", "\t\t\trHandler = matchedRouteMethod.handler\n", "; " + hit, 1},
		{"func NewWithConfig", "e.router = config.Router\n", "; otherlodeRouter(config.Router)", 1},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven echo, or with a stamp file alone and the reason when echo
// cannot be woven.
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
			return "echo was compiled in a cover build, which rewrites its files", "", nil, nil
		}
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "echo does not import " + p + " in this build", "", nil, nil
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
			return "echo " + filepath.Base(name) + " does not parse: " + perr.Error(), "", nil, nil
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
			return "echo declares " + describe(k) + " twice", "", nil, nil
		}
	}
	set, reason = matchSet(srcs, decls)
	if reason != "" {
		return reason, "", nil, nil
	}
	s, ok := shapes[set]
	if !ok {
		return "otherlode-go has no edits for echo " + set, "", nil, nil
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
		p := filepath.Join(in.Dir, "otherlode_echo_"+strconv.Itoa(n)+"_"+filepath.Base(in.Args[i]))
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
			return nil, nil, "echo has no " + describe(e.decl)
		}
		body := string(srcs[l.file][l.span[0]:l.span[1]])
		if strings.Count(body, e.anchor) != e.count {
			return nil, nil, "echo " + describe(e.decl) + " has no single place for the edit"
		}
		for from := 0; ; {
			i := strings.Index(body[from:], e.anchor)
			if i < 0 {
				break
			}
			off := l.span[0] + from + i + len(e.anchor) - 1
			ins[l.file] = append(ins[l.file], fwweave.Insertion{Off: off, Text: e.text})
			planned[l.file] = append(planned[l.file], off)
			from += i + len(e.anchor)
		}
	}
	return ins, planned, ""
}

func matchSet(srcs [][]byte, decls map[string]located) (set, reason string) {
	sets, err := golden.ReadDir("golden")
	if err != nil {
		return "", "otherlode-go holds no echo source"
	}
	best, bestMiss := "", 1<<30
	for _, s := range sets {
		if !s.IsDir() {
			continue
		}
		miss, first := 0, ""
		for _, k := range read {
			want, err := golden.ReadFile("golden/" + s.Name() + "/" + goldenName(k))
			l, ok := decls[k]
			switch {
			case err != nil && ok:
				if miss == 0 {
					first = "echo declares " + describe(k) + ", which echo " + s.Name() + " does not"
				}
				miss++
			case err == nil && !ok:
				if miss == 0 {
					first = "echo has no " + describe(k) + ", which otherlode-go read in echo " + s.Name()
				}
				miss++
			case err == nil && !bytes.Equal(srcs[l.file][l.span[0]:l.span[1]], want):
				if miss == 0 {
					first = fmt.Sprintf("the body of %s in echo does not match the one otherlode-go read for echo %s", describe(k), s.Name())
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
		return "", "otherlode-go holds no echo source"
	}
	return "", best
}

func goldenName(decl string) string {
	if i := strings.IndexByte(decl, '.'); i >= 0 && decl[i+1] >= 'a' && decl[i+1] <= 'z' {
		return decl[:i+1] + "_" + decl[i+1:] + ".txt"
	}
	return decl + ".txt"
}

func describe(decl string) string {
	if strings.HasPrefix(decl, "type ") || strings.HasPrefix(decl, "func ") {
		return decl
	}
	if recv, name, ok := strings.Cut(decl, "."); ok {
		return "(*" + recv + ")." + name
	}
	return decl
}

type fakeImporter struct{}

func (fakeImporter) Import(p string) (*types.Package, error) {
	pkg := types.NewPackage(p, path.Base(p))
	pkg.MarkComplete()
	return pkg, nil
}

var _ types.Importer = fakeImporter{}

func methodName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) != 1 {
		return "func " + fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	if st, ok := t.(*ast.StarExpr); ok {
		t = st.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return "func " + fd.Name.Name
}

func analyze(in Input, srcs [][]byte, planned map[int][]int, set string) (callers, sites []string, reason string) {
	fset := token.NewFileSet()
	var files []*ast.File
	for n, i := range in.Files {
		f, err := parser.ParseFile(fset, in.Args[i], srcs[n], parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, "echo " + filepath.Base(in.Args[i]) + " does not parse: " + err.Error()
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: fakeImporter{}, Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check("echo", fset, files, info)
	if pkg == nil {
		return nil, nil, "echo does not type-check"
	}
	named := map[string]*types.TypeName{}
	for _, n := range []string{"Router", "DefaultRouter", "concurrentRouter", "node", "routeMethod", "routeMethods", "Echo", "Group"} {
		tn, ok := pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok {
			return nil, nil, "echo declares no type " + n
		}
		named[n] = tn
	}
	isRM := func(t types.Type) bool {
		if t == nil {
			return false
		}
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		nt, ok := t.(*types.Named)
		return ok && nt.Obj() == named["routeMethod"]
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
	isEcho := func(t types.Type) bool { return isNamed(t, "Echo") }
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
				where = methodName(fd)
			}
			var failed string
			fail := func(what string) {
				if failed == "" {
					failed = fmt.Sprintf("echo %s %s with no edit, so a route could count into no slot", describe(where), what)
				}
			}
			lhs := map[ast.Expr]bool{}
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
					for _, l := range x.Lhs {
						lhs[l] = true
						sel, ok := l.(*ast.SelectorExpr)
						if !ok {
							continue
						}
						t := info.Types[sel.X].Type
						switch {
						case sel.Sel.Name == "handler" && isRM(t) && !covered(x.Pos(), x.End()):
							fail("stores the handler of a route")
						case sel.Sel.Name == "handler" && unknown(t) && !covered(x.Pos(), x.End()):
							sites = append(sites, "unresolved handler assignment <- "+where)
						case sel.Sel.Name == "router" && (unknown(t) || isEcho(t) || isNamed(t, "concurrentRouter")):
							if !covered(x.Pos(), x.End()) {
								sites = append(sites, "router <- "+where)
							}
						}
					}
				case *ast.SelectorExpr:
					if x.Sel.Name != "handler" || lhs[x] {
						break
					}
					if !isRM(info.Types[x.X].Type) {
						break
					}
					if where == "DefaultRouter.Route" {
						if !covered(x.Pos(), x.End()) {
							fail("reads the handler of a matched route")
						}
					} else {
						sites = append(sites, "read <- "+where)
					}
				case *ast.CompositeLit:
					if isEcho(info.Types[x].Type) {
						for _, e := range x.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok {
								if id, isID := kv.Key.(*ast.Ident); isID && id.Name == "router" {
									sites = append(sites, "router literal <- "+where)
								}
							}
						}
					}
					if !isRM(info.Types[x].Type) {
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
					case !covered(x.Pos(), x.End()):
						fail("builds a routeMethod with fields")
					}
				}
				if e, ok := x.(ast.Expr); ok {
					tv := info.Types[e]
					if _, lit := x.(*ast.CompositeLit); !lit && tv.IsValue() && tv.Type != nil && isRM(tv.Type) && isValue(tv.Type) {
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
		return "otherlode-go holds no list of echo's registration callers"
	}
	for _, c := range callers {
		if !slices.Contains(known, c) {
			callee, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("%s is called from %s, which otherlode-go did not read", describe(callee), describe(from))
		}
	}
	for _, k := range known {
		if !slices.Contains(callers, k) {
			callee, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("%s is no longer called from %s", describe(callee), describe(from))
		}
	}
	listed, ok := lines("sites.txt", set)
	if !ok {
		return "otherlode-go holds no list of echo's routeMethod sites"
	}
	for _, c := range sites {
		if !slices.Contains(listed, c) {
			what, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("echo %s has a routeMethod %s, which otherlode-go did not read", describe(from), what)
		}
	}
	for _, k := range listed {
		if !slices.Contains(sites, k) {
			what, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("echo %s has no routeMethod %s any more", describe(from), what)
		}
	}
	return ""
}

func asEcho(file string) ([]byte, error) {
	var b []byte
	var err error
	if strings.HasPrefix(file, "seam/identity") {
		b, err = sources.ReadFile(file)
	} else {
		b, err = httpweave.SeamSource(file)
	}
	if err != nil {
		return nil, err
	}
	return bytes.Replace(b, []byte("package seam\n"), []byte("package echo\n"), 1), nil
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input, set string) ([]string, error) {
	_, err := golden.ReadFile("golden/" + set + "/" + goldenName("func parseRoutePath"))
	release := fmt.Sprintf("package echo\n\nconst otherlodeInlineVerbs = %v\n\nfunc otherlodeFind(m *routeMethods, method string) *routeMethod { return m.find(%s) }\n", err == nil, shapes[set].find)
	p, err := write(in.Dir, "otherlode_echo_release.go", []byte(release))
	if err != nil {
		return nil, err
	}
	out := []string{p}
	for _, f := range []struct{ from, to string }{
		{"types.go", "otherlode_echo_types.go"},
		{"table.go", "otherlode_echo_table.go"},
		{"seam/identity.go", "otherlode_echo_identity.go"},
	} {
		b, err := asEcho(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	files := []struct{ from, to string }{{"glue.go.txt", "otherlode_echo_glue.go"}}
	if in.Race {
		files = append(files, struct{ from, to string }{"race.go.txt", "otherlode_echo_race.go"})
	}
	for _, f := range files {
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
// declares echo's seam data empty and gives the reason.
func Stamp(in Input, reason string) (Result, error) { return stamp(in, reason) }

func stamp(in Input, reason string) (Result, error) {
	src, err := asEcho("types.go")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_echo_types.go", src)
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_echo_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
