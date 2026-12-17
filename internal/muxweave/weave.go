// Package muxweave edits the files of gorilla/mux that the go command hands
// the compiler, so a mux router declares and counts its routes.
package muxweave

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

// Path is the import path of gorilla/mux.
const Path = "github.com/gorilla/mux"

const readReleases = "gorilla/mux 1.7.0 to 1.8.1"

//go:embed golden
var golden embed.FS

//go:embed seam_types.go.txt seam_capture.go.txt seam_table.go.txt glue.go.txt race.go.txt stamp.go.txt
var sources embed.FS

// Input is one compile of gorilla/mux.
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

// Result is the compile's arguments after the weave. Reason says why mux
// was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

var addedImports = []string{"net/http", "strings"}

var read = []string{
	"type Route", "type Router", "type RouteMatch", "type routeConf", "type routeRegexp", "type routeRegexpOptions", "type routeRegexpGroup",
	"type regexpType", "const regexpTypePath", "type matcher", "type methodMatcher", "type MatcherFunc",
	"func NewRouter", "func copyRouteConf", "func newRouteRegexp", "func getAllMethodsForRoute",
	"Router.NewRoute", "Router.Match", "Router.ServeHTTP", "Router.Name", "Router.Handle", "Router.HandleFunc", "Router.Headers", "Router.Host",
	"Router.MatcherFunc", "Router.Methods", "Router.Path", "Router.PathPrefix", "Router.Queries", "Router.Schemes", "Router.BuildVarsFunc",
	"Route.Match", "Route.Handler", "Route.HandlerFunc", "Route.addMatcher", "Route.addRegexpMatcher", "Route.Headers", "Route.HeadersRegexp",
	"Route.MatcherFunc", "Route.Methods", "Route.Schemes", "Route.Subrouter",
	"routeRegexpGroup.setMatch",
}

var registration = map[string]bool{
	"Router.NewRoute": true, "Route.Handler": true, "Route.addMatcher": true, "Router.Match": true, "Route.Match": true,
}

var watched = []string{"handler", "matchers", "routes"}

type edit struct {
	decl, anchor string
	text         string
	count        int
}

func edits(race bool) []edit {
	check := " if r.otherlodeGen != otherlodeGen { otherlodeWalk(r) };"
	hit := "; if otherlodeRt := match.Route; otherlodeRt != nil { if otherlodeS := otherlodeRt.otherlodeStrict; otherlodeS == 0 || (len(req.URL.Path) > 0 && req.URL.Path[len(req.URL.Path)-1] == '/') == (otherlodeS == 2) { otherlodeHits[otherlodeRt.otherlodeSlot]++ } }"
	taken := "; if r.handler != nil && match.Route != nil && match.Route != r { otherlodeTaken(r) }"
	if race {
		check = " if otherlodeStale(r) { otherlodeWalk(r) };"
		hit = "; otherlodeCount(match.Route, req)"
	}
	return []edit{
		{"type Route", "handler http.Handler\n", "; otherlodeSlot int32; otherlodeStrict uint8", 1},
		{"type Router", "routes []*Route\n", "; otherlodeGen uint32", 1},
		{"Router.NewRoute", "r.routes = append(r.routes, route)\n", "; otherlodeTouchRouter(r)", 1},
		{"Route.Handler", "r.handler = handler\n", "; otherlodeTouchRoute(r)", 1},
		{"Route.addMatcher", "r.matchers = append(r.matchers, m)\n", "; otherlodeTouchRoute(r)", 1},
		{"Router.ServeHTTP", "func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {\n", check, 1},
		{"Router.ServeHTTP", "handler = match.Handler\n", hit, 1},
		{"Route.Match", "mis-matched handler\n\t\tmatch.Handler = r.handler\n", taken, 1},
		{"Route.Match", "if match.Handler == nil {\n\t\tmatch.Handler = r.handler\n", taken, 1},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven mux, or with a stamp file alone and the reason when mux cannot
// be woven.
func Weave(in Input) (Result, error) {
	reason, _, edited, err := plan(in)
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
	added, err := addedFiles(in)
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
			return "gorilla/mux was compiled in a cover build, which rewrites its files", "", nil, nil
		}
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "gorilla/mux does not import " + p + " in this build", "", nil, nil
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
			return "gorilla/mux " + filepath.Base(name) + " does not parse: " + perr.Error(), "", nil, nil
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
			return "gorilla/mux declares " + k + " twice", "", nil, nil
		}
	}
	set, reason = matchSet(srcs, decls)
	if reason != "" {
		return reason, "", nil, nil
	}
	ins, planned, reason := placeEdits(in.Race, srcs, decls)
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
		p := filepath.Join(in.Dir, "otherlode_mux_"+strconv.Itoa(n)+"_"+filepath.Base(in.Args[i]))
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", "", nil, err
		}
		edited[i] = p
	}
	return "", set, edited, nil
}

func placeEdits(race bool, srcs [][]byte, decls map[string]located) (ins map[int][]fwweave.Insertion, planned map[int][]int, reason string) {
	ins, planned = map[int][]fwweave.Insertion{}, map[int][]int{}
	for _, e := range edits(race) {
		l, ok := decls[e.decl]
		if !ok {
			return nil, nil, "gorilla/mux has no " + e.decl
		}
		at := len(e.anchor) - 1
		body := string(srcs[l.file][l.span[0]:l.span[1]])
		if strings.Count(body, e.anchor) != e.count {
			return nil, nil, "gorilla/mux " + e.decl + " has no single place for the edit"
		}
		i := strings.Index(body, e.anchor)
		off := l.span[0] + i + at
		ins[l.file] = append(ins[l.file], fwweave.Insertion{Off: off, Text: e.text})
		planned[l.file] = append(planned[l.file], off)
	}
	return ins, planned, ""
}

func matchSet(srcs [][]byte, decls map[string]located) (set, reason string) {
	sets, err := golden.ReadDir("golden")
	if err != nil {
		return "", "otherlode-go holds no gorilla/mux source"
	}
	best, bestMiss := "", 1<<30
	for _, s := range sets {
		if !s.IsDir() {
			continue
		}
		miss, first := 0, ""
		for _, k := range read {
			want, err := golden.ReadFile("golden/" + s.Name() + "/" + fwweave.GoldenName(k))
			l, ok := decls[k]
			switch {
			case err != nil && ok:
				if miss == 0 {
					first = "gorilla/mux declares " + k + ", which otherlode-go did not read in " + readReleases
				}
				miss++
			case err == nil && !ok:
				if miss == 0 {
					first = "gorilla/mux has no " + k + ", which otherlode-go read in " + readReleases
				}
				miss++
			case err == nil && !bytes.Equal(srcs[l.file][l.span[0]:l.span[1]], want):
				if miss == 0 {
					first = fmt.Sprintf("the body of %s in gorilla/mux does not match the one otherlode-go read for %s", k, readReleases)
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
		return "", "otherlode-go holds no gorilla/mux source"
	}
	return "", best
}

func analyze(in Input, srcs [][]byte, planned map[int][]int, set string) (callers, sites []string, reason string) {
	fset := token.NewFileSet()
	var files []*ast.File
	for n, i := range in.Files {
		f, err := parser.ParseFile(fset, in.Args[i], srcs[n], parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, "gorilla/mux " + filepath.Base(in.Args[i]) + " does not parse: " + err.Error()
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: fwweave.FakeImporter{}, Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check("mux", fset, files, info)
	if pkg == nil {
		return nil, nil, "gorilla/mux does not type-check"
	}
	named := map[string]*types.TypeName{}
	for _, n := range []string{"Router", "Route"} {
		tn, ok := pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok {
			return nil, nil, "gorilla/mux declares no type " + n
		}
		named[n] = tn
	}
	namedOf := func(t types.Type) string {
		if t == nil {
			return ""
		}
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if nt, ok := t.(*types.Named); ok {
			for n, tn := range named {
				if nt.Obj() == tn {
					return n
				}
			}
		}
		return ""
	}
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
			ast.Inspect(d, func(x ast.Node) bool {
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
					if recv := namedOf(sig.Recv().Type()); recv != "" {
						if callee := recv + "." + fn.Name(); registration[callee] {
							callers = append(callers, callee+" <- "+where)
						}
					}
				case *ast.AssignStmt:
					for _, l := range x.Lhs {
						if f := watchedField(l); f != "" && !covered(x.Pos(), x.End()) {
							sites = append(sites, "store "+f+" <- "+where)
						}
					}
				case *ast.CallExpr:
					if fn, ok := x.Fun.(*ast.Ident); ok && (fn.Name == "copy" || fn.Name == "clear") && len(x.Args) > 0 {
						if _, builtin := info.Uses[fn].(*types.Builtin); builtin {
							if f := watchedField(x.Args[0]); f != "" {
								sites = append(sites, "store "+f+" <- "+where)
							}
						}
					}
				case *ast.CompositeLit:
					if t := namedOf(info.Types[x].Type); t != "" {
						sites = append(sites, t+" literal <- "+where)
					}
				}
				return true
			})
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

func watchedField(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.SelectorExpr:
			if slices.Contains(watched, x.Sel.Name) {
				return x.Sel.Name
			}
			return ""
		default:
			return ""
		}
	}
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
		return "otherlode-go holds no list of gorilla/mux's registration and lookup callers"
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
		return "otherlode-go holds no list of gorilla/mux's route sites"
	}
	for _, c := range sites {
		if !slices.Contains(listed, c) {
			what, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("gorilla/mux %s has a route site (%s), which otherlode-go did not read", from, what)
		}
	}
	for _, k := range listed {
		if !slices.Contains(sites, k) {
			what, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("gorilla/mux %s has no route site (%s) any more", from, what)
		}
	}
	return ""
}

func asMux(file string) ([]byte, error) {
	b, err := sources.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return bytes.Replace(b, []byte("package seam\n"), []byte("package mux\n"), 1), nil
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input) ([]string, error) {
	var out []string
	for _, f := range []struct{ from, to string }{
		{"seam_types.go.txt", "otherlode_mux_types.go"},
		{"seam_capture.go.txt", "otherlode_mux_capture.go"},
		{"seam_table.go.txt", "otherlode_mux_table.go"},
	} {
		b, err := asMux(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	glue := []struct{ from, to string }{{"glue.go.txt", "otherlode_mux_glue.go"}}
	if in.Race {
		glue = append(glue, struct{ from, to string }{"race.go.txt", "otherlode_mux_race.go"})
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
// declares mux's seam data empty and gives the reason.
func Stamp(in Input, reason string) (Result, error) { return stamp(in, reason) }

func stamp(in Input, reason string) (Result, error) {
	src, err := asMux("seam_types.go.txt")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_mux_types.go", src)
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_mux_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
