// Package ginweave edits the files of gin that the go command hands the
// compiler, so a gin engine declares and counts its routes.
package ginweave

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
const Path = "github.com/gin-gonic/gin"

//go:embed golden
var golden embed.FS

//go:embed seam/identity.go glue.go.txt race.go.txt stamp.go.txt
var sources embed.FS

// Input is one compile of gin.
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

// Result is the compile's arguments after the weave. Reason says why gin
// was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

var addedImports = []string{"reflect", "runtime", "strings", "sync"}

var read = []string{
	"Engine.addRoute", "Engine.handleHTTPRequest", "Engine.ServeHTTP", "Engine.HandleContext",
	"type node", "type nodeValue", "type skippedNode", "node.addRoute", "node.insertChild", "node.getValue",
	"RouterGroup.handle", "RouterGroup.Handle", "RouterGroup.GET", "RouterGroup.HEAD", "RouterGroup.Any", "RouterGroup.Match",
	"RouterGroup.StaticFile", "RouterGroup.StaticFileFS", "RouterGroup.staticFileHandler", "RouterGroup.Static", "RouterGroup.StaticFS",
	"RouterGroup.combineHandlers",
}

var registration = map[string]bool{"addRoute": true, "handle": true, "insertChild": true, "getValue": true}

type edit struct {
	decl, anchor string
	at           int
	text         string
}

func edits(race bool) []edit {
	hit := "otherlodeHits[value.otherlodeSlot]++"
	if race {
		hit = "otherlodeHit(value.otherlodeSlot)"
	}
	slot := "value.otherlodeSlot = n.otherlodeSlot"
	return []edit{
		{"type node", "\n\thandlers  HandlersChain\n", -1, "; otherlodeSlot int32"},
		{"type nodeValue", "\n\thandlers HandlersChain\n", -1, "; otherlodeSlot int32"},
		{"node.addRoute", "\n\t\t\t\thandlers:  n.handlers,\n", -1, " otherlodeSlot: n.otherlodeSlot,"},
		{"node.addRoute", "\n\t\t\tn.handlers = nil\n", -1, "; n.otherlodeSlot = 0"},
		{"node.addRoute", "\n\t\tn.handlers = handlers\n", -1, "; n.otherlodeSlot = otherlodeCur"},
		{"node.insertChild", "\n\t\t\tn.handlers = handlers\n", -1, "; n.otherlodeSlot = otherlodeCur"},
		{"node.insertChild", "\n\t\t\thandlers: handlers,\n", -1, " otherlodeSlot: otherlodeCur,"},
		{"node.insertChild", "\n\tn.handlers = handlers\n", -1, "; n.otherlodeSlot = otherlodeCur"},
		{"node.getValue", "\n\t\t\t\t\t\t\t\t\thandlers:  n.handlers,\n", -1, " otherlodeSlot: n.otherlodeSlot,"},
		{"node.getValue", "\n\t\t\t\t\tif value.handlers = n.handlers; value.handlers != nil {\n", len("\n\t\t\t\t\t"), slot + "; "},
		{"node.getValue", "\n\t\t\t\t\tvalue.handlers = n.handlers\n", -1, "; " + slot},
		{"node.getValue", "\n\t\t\tif value.handlers = n.handlers; value.handlers != nil {\n", len("\n\t\t\t"), slot + "; "},
		{"Engine.addRoute", "\n\troot.addRoute(path, handlers)\n", len("\n\t"), "otherlodeBegin(method, path, handlers); defer otherlodeEnd(); "},
		{"Engine.addRoute", "\n\troot.addRoute(path, handlers)\n", -1, "; otherlodePublish()"},
		{"Engine.handleHTTPRequest", "\n\t\tif value.handlers != nil {\n", -1, " " + hit},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven gin, or with a stamp file alone when a body the compiler
// received does not match a set otherlode-go read.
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
			return "gin was compiled in a cover build, which rewrites its files", "", nil, nil
		}
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "gin does not import " + p + " in this build", "", nil, nil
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
			return "gin " + filepath.Base(name) + " does not parse: " + perr.Error(), "", nil, nil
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
			return "gin declares " + describe(k) + " twice", "", nil, nil
		}
	}
	for _, e := range edits(in.Race) {
		if twice[e.decl] {
			return "gin declares " + describe(e.decl) + " twice", "", nil, nil
		}
	}
	set, reason = matchSet(srcs, decls)
	if reason != "" {
		return reason, "", nil, nil
	}
	ins := map[int][]fwweave.Insertion{}
	planned := map[int][]int{}
	for _, e := range edits(in.Race) {
		l, ok := decls[e.decl]
		if !ok {
			return "gin has no " + describe(e.decl), "", nil, nil
		}
		body := string(srcs[l.file][l.span[0]:l.span[1]])
		if strings.Count(body, e.anchor) != 1 {
			return "gin " + describe(e.decl) + " has no single place for the edit", "", nil, nil
		}
		off := l.span[0] + strings.Index(body, e.anchor)
		if e.at < 0 {
			off += len(e.anchor) - 1
		} else {
			off += e.at
		}
		ins[l.file] = append(ins[l.file], fwweave.Insertion{Off: off, Text: e.text})
		planned[l.file] = append(planned[l.file], off)
	}
	if reason := check(in, srcs, planned); reason != "" {
		return reason, "", nil, nil
	}
	edited = map[int]string{}
	for n, list := range ins {
		i := in.Files[n]
		out, err := fwweave.Splice(in.Args[i], srcs[n], list)
		if err != nil {
			return "", "", nil, err
		}
		p := filepath.Join(in.Dir, "otherlode_gin_"+strconv.Itoa(n)+"_"+filepath.Base(in.Args[i]))
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", "", nil, err
		}
		edited[i] = p
	}
	return "", set, edited, nil
}

func matchSet(srcs [][]byte, decls map[string]located) (set, reason string) {
	sets, err := golden.ReadDir("golden")
	if err != nil {
		return "", "otherlode-go holds no gin source"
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
			if err != nil || !ok || !bytes.Equal(srcs[l.file][l.span[0]:l.span[1]], want) {
				if miss == 0 {
					if !ok {
						first = "gin has no " + describe(k) + ", which otherlode-go read in gin " + s.Name()
					} else {
						first = fmt.Sprintf("the body of %s in gin does not match the one otherlode-go read for gin %s", describe(k), s.Name())
					}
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

func check(in Input, srcs [][]byte, planned map[int][]int) string {
	fset := token.NewFileSet()
	var files []*ast.File
	for n, i := range in.Files {
		f, err := parser.ParseFile(fset, in.Args[i], srcs[n], parser.SkipObjectResolution)
		if err != nil {
			return "gin " + filepath.Base(in.Args[i]) + " does not parse: " + err.Error()
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: fakeImporter{}, Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check("gin", fset, files, info)
	if pkg == nil {
		return "gin does not type-check"
	}
	named := map[string]*types.TypeName{}
	for _, n := range []string{"node", "nodeValue", "skippedNode", "Engine", "RouterGroup"} {
		tn, ok := pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok {
			return "gin declares no type " + n
		}
		named[n] = tn
	}
	kind := func(t types.Type) string {
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if nt, ok := t.(*types.Named); ok {
			for _, n := range []string{"node", "nodeValue", "skippedNode"} {
				if nt.Obj() == named[n] {
					return n
				}
			}
		}
		return ""
	}
	isValue := func(t types.Type) bool { _, p := t.(*types.Pointer); return !p }
	line := func(file int, from, to int) (int, int) {
		src := srcs[file]
		start := bytes.LastIndexByte(src[:from], '\n') + 1
		end := bytes.IndexByte(src[to:], '\n')
		if end < 0 {
			return start, len(src)
		}
		return start, to + end
	}
	var callers []string
	for n, f := range files {
		off := func(p token.Pos) int { return fset.Position(p).Offset }
		covered := func(from, to token.Pos) bool {
			a, b := line(n, off(from), off(to))
			return slices.ContainsFunc(planned[n], func(o int) bool { return o >= a && o <= b })
		}
		for _, d := range f.Decls {
			where := "a declaration outside a function"
			caller := ""
			if fd, ok := d.(*ast.FuncDecl); ok {
				where = "func " + fd.Name.Name
				caller = "func " + fd.Name.Name
				if fd.Recv != nil && len(fd.Recv.List) == 1 {
					t := fd.Recv.List[0].Type
					if st, ok := t.(*ast.StarExpr); ok {
						t = st.X
					}
					if id, ok := t.(*ast.Ident); ok {
						where = id.Name + "." + fd.Name.Name
						caller = where
					}
				}
			}
			var reason string
			fail := func(what string) {
				if reason == "" {
					reason = fmt.Sprintf("gin %s %s with no edit, so a route could count into no slot", describe(where), what)
				}
			}
			ast.Inspect(d, func(x ast.Node) bool {
				switch x := x.(type) {
				case *ast.Ident:
					if fn, ok := info.Uses[x].(*types.Func); ok && registration[fn.Name()] {
						if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
							rt := sig.Recv().Type()
							if p, ok := rt.(*types.Pointer); ok {
								rt = p.Elem()
							}
							if nt, ok := rt.(*types.Named); ok && named[nt.Obj().Name()] == nt.Obj() {
								callers = append(callers, nt.Obj().Name()+"."+fn.Name()+" <- "+caller)
							}
						}
					}
				case *ast.AssignStmt:
					for _, l := range x.Lhs {
						sel, ok := l.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "handlers" {
							continue
						}
						tv, known := info.Types[sel.X]
						if (!known || tv.Type == nil || tv.Type == types.Typ[types.Invalid] || kind(tv.Type) == "node" || kind(tv.Type) == "nodeValue") && !covered(x.Pos(), x.End()) {
							fail("stores the handlers of a route")
						}
					}
				case *ast.CompositeLit:
					k := kind(info.Types[x].Type)
					if k == "" {
						break
					}
					for _, e := range x.Elts {
						kv, ok := e.(*ast.KeyValueExpr)
						if !ok {
							fail("builds a " + k + " without field names")
							break
						}
						if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "handlers" && k != "skippedNode" && !covered(kv.Pos(), kv.End()) {
							fail("builds a " + k + " with handlers")
						}
					}
				case *ast.StarExpr:
					if tv := info.Types[x]; tv.IsValue() && tv.Type != nil && isValue(tv.Type) && (kind(tv.Type) == "node" || kind(tv.Type) == "nodeValue") {
						fail("copies a " + kind(tv.Type))
					}
				case *ast.IndexExpr:
					if tv := info.Types[x]; tv.IsValue() && tv.Type != nil && isValue(tv.Type) && (kind(tv.Type) == "node" || kind(tv.Type) == "nodeValue") {
						fail("copies a " + kind(tv.Type))
					}
				}
				return true
			})
			if reason != "" {
				return reason
			}
		}
	}
	slices.Sort(callers)
	callers = slices.Compact(callers)
	want, err := golden.ReadFile("golden/callers.txt")
	if err != nil {
		return "otherlode-go holds no list of gin's registration callers"
	}
	known := strings.Split(strings.TrimSpace(string(want)), "\n")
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
	return ""
}

func asGin(file string) ([]byte, error) {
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
	return bytes.Replace(b, []byte("package seam\n"), []byte("package gin\n"), 1), nil
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input, set string) ([]string, error) {
	escaped := !strings.HasPrefix(set, "v1.9.") && !strings.HasPrefix(set, "v1.10.")
	p, err := write(in.Dir, "otherlode_gin_release.go", fmt.Appendf(nil, "package gin\n\nconst otherlodeEscapedColon = %v\n", escaped))
	if err != nil {
		return nil, err
	}
	out := []string{p}
	for _, f := range []struct{ from, to string }{
		{"types.go", "otherlode_gin_types.go"},
		{"table.go", "otherlode_gin_table.go"},
		{"seam/identity.go", "otherlode_gin_identity.go"},
	} {
		b, err := asGin(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	files := []struct{ from, to string }{{"glue.go.txt", "otherlode_gin_glue.go"}}
	if in.Race {
		files = append(files, struct{ from, to string }{"race.go.txt", "otherlode_gin_race.go"})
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
// declares gin's seam data empty and gives the reason.
func Stamp(in Input, reason string) (Result, error) { return stamp(in, reason) }

func stamp(in Input, reason string) (Result, error) {
	src, err := asGin("types.go")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_gin_types.go", src)
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_gin_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
